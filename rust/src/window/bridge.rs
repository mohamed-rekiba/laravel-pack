//! The bridge serves each request of the window to the app's router, with no
//! port. See docs/window-protocol.md. On a custom scheme the webview keeps no
//! cookie, does not follow a redirect, sends no Sec-Fetch-Site header, and has
//! no WebSocket. The bridge does these parts of a browser:
//!
//! - It keeps the cookies (`jar.rs`).
//! - It follows a redirect inside the app. For a page load it sends a small
//!   page that loads the target, so the address of the page is the target.
//! - It sets `Sec-Fetch-Site: same-origin` on a request from a page of the
//!   window, so the framework's CSRF check passes.
//! - It puts the shim in each page (`inject.rs`), and worker.js in each worker.
//! - It runs the WebSockets and event streams of a page (`channel.rs`).
//! - It sends a link to another site to the end user's browser, opens a new
//!   window, and saves a download, through the host.
//!
//! wry takes a whole response, so the bridge reads each body to its end, and
//! sends the lines of a channel with a call into the page: the message
//! binding. A fetch of the page can take the rest of a body that is not whole
//! in lines, so a streamed response reaches the page in parts: see "A body in
//! lines" in docs/window-protocol.md.

use std::collections::HashMap;
use std::sync::atomic::{AtomicU64, AtomicUsize, Ordering};
use std::sync::{Arc, Mutex, Weak};
use std::time::Duration;

use futures_util::StreamExt;
use laravel::axum::Router;
use laravel::axum::body::{Body, BodyDataStream, Bytes, HttpBody};
use laravel::axum::http::header::{self, HeaderMap, HeaderName, HeaderValue};
use laravel::axum::http::{Method, Request, Response, StatusCode};
use tokio::sync::{Notify, watch};
use url::Url;

use super::channel::{self, Channel};
use super::host::Host;
use super::inject::{self, SHIM_TOKEN, Tokens, WORKER_TOKEN};
use super::jar::Jar;
use crate::Links;

pub(crate) const BRIDGE_PATH: &str = "/_laravel-pack/";
const MAX_HOPS: usize = 10;
/// Carries the page secret.
pub(crate) const SECRET_HEADER: HeaderName = HeaderName::from_static("x-laravel-pack-page");
/// Gives the shim the cookies that JS may read, after each response.
pub(crate) const COOKIES_HEADER: HeaderName = HeaderName::from_static("x-laravel-pack-cookies");
/// Marks a fetch that can take its body in lines. Its value is the page's ID.
pub(crate) const STREAM_HEADER: HeaderName = HeaderName::from_static("x-laravel-pack-stream");
/// Names the channel that carries the rest of a body that is not whole.
pub(crate) const BODY_HEADER: HeaderName = HeaderName::from_static("x-laravel-pack-body");
/// The query parameter that the shim adds to the script of a worker, with a
/// token that works once.
const WORKER_MARK: &str = "_laravel_pack_worker";

/// What differs for each platform and config.
pub(crate) struct Options {
    pub app_origin: String,
    pub page_origin: String,
    /// Removes If-None-Match and If-Modified-Since, so the app sends no 304.
    pub drop_conditional: bool,
    pub external_links: Links,
}

pub(crate) struct Bridge {
    app: Router,
    pub(crate) opt: Options,
    pub(crate) host: Arc<dyn Host>,
    /// In the shim of each page, and the shim sends it with each fetch and
    /// XHR. Inertia sends neither Origin nor Referer, so this is how the
    /// bridge knows that a page of the window sent a request.
    secret: String,
    /// The name of the page's object that the host calls. It is new on each
    /// start, so a page of another site can't define it.
    pub(crate) hook: String,
    pub(crate) jar: Arc<Jar>,
    base: Url,
    page: Url,
    tokens: Tokens,
    away: Tokens,
    pub(crate) channels: Mutex<HashMap<String, Channel>>,
    next_id: AtomicU64,
    /// Ends the channels and event streams when the app stops.
    pub(crate) stopping: watch::Sender<bool>,
    /// Ends each request still running at the shutdown deadline.
    ending: watch::Sender<bool>,
    running: Running,
}

/// The requests and channels still running.
#[derive(Default)]
pub(crate) struct Running {
    count: AtomicUsize,
    idle: Notify,
}

pub(crate) struct RunningGuard<'a>(&'a Running);

impl Running {
    pub(crate) fn enter(&self) -> RunningGuard<'_> {
        self.count.fetch_add(1, Ordering::SeqCst);
        RunningGuard(self)
    }

    async fn wait(&self) {
        loop {
            let idle = self.idle.notified();
            if self.count.load(Ordering::SeqCst) == 0 {
                return;
            }
            idle.await;
        }
    }
}

impl Drop for RunningGuard<'_> {
    fn drop(&mut self) {
        if self.0.count.fetch_sub(1, Ordering::SeqCst) == 1 {
            self.0.idle.notify_waiters();
        }
    }
}

/// Waits until the value of a signal is true.
pub(crate) async fn signalled(signal: &watch::Sender<bool>) {
    let mut seen = signal.subscribe();
    let _ = seen.wait_for(|on| *on).await;
}

/// What the bridge knows of the request that a response answers.
#[derive(Default)]
struct Context {
    path: String,
    /// The page's ID, when the request is a fetch that can take the rest of
    /// a body that is not whole in lines.
    lines: Option<String>,
    /// The request loads a page or a frame.
    page: bool,
    /// The request loads the script of a worker.
    worker: bool,
    /// Save the response, with this file name or the one the app gives.
    download: Option<String>,
}

/// What the bridge does with the app's response.
enum Captured {
    Done(Response<Vec<u8>>),
    /// A redirect inside the app, with its status and target.
    Redirect(StatusCode, String),
    /// A page load that ends on another site.
    Leave(String),
    /// A body that is not whole: the answer holds its first part, and the
    /// rest goes to the page with this ID in lines.
    Lines(Response<Vec<u8>>, String, BodyDataStream),
}

/// How long the bridge waits for the next part of a body that is not whole,
/// before the rest goes in lines.
const HOLD_WAIT: Duration = Duration::from_millis(50);
/// How much of a body that is not whole the bridge holds, before the rest
/// goes in lines.
const HOLD_LIMIT: usize = 64 * 1024;

/// What the bridge holds of a body that is not whole.
enum Held {
    Whole(Bytes),
    /// The first part, and the rest, which is still to come.
    Lines(Vec<u8>, BodyDataStream),
    Broken,
}

/// Reads a body while its parts come at once. A body that waits longer than
/// HOLD_WAIT, or grows past HOLD_LIMIT, goes on in lines.
async fn hold(body: Body) -> Held {
    let mut chunks = body.into_data_stream();
    let mut data = Vec::new();
    loop {
        if data.len() > HOLD_LIMIT {
            return Held::Lines(data, chunks);
        }
        match tokio::time::timeout(HOLD_WAIT, chunks.next()).await {
            Ok(Some(Ok(chunk))) => data.extend_from_slice(&chunk),
            Ok(Some(Err(_))) => return Held::Broken,
            Ok(None) => return Held::Whole(Bytes::from(data)),
            Err(_) => return Held::Lines(data, chunks),
        }
    }
}

/// A URL of the page origin or the app origin, as a path in the app.
pub(crate) struct Internal {
    path: String,
    query: Option<String>,
    fragment: Option<String>,
}

impl Internal {
    /// The path and the query.
    pub(crate) fn request_uri(&self) -> String {
        match &self.query {
            Some(query) => format!("{}?{query}", self.path),
            None => self.path.clone(),
        }
    }

    pub(crate) fn path(&self) -> &str {
        &self.path
    }

    fn full(&self) -> String {
        match &self.fragment {
            Some(fragment) => format!("{}#{fragment}", self.request_uri()),
            None => self.request_uri(),
        }
    }
}

impl Bridge {
    pub(crate) fn new(app: Router, jar: Arc<Jar>, host: Arc<dyn Host>, opt: Options) -> Arc<Self> {
        let base = Url::parse(&opt.app_origin).expect("the app origin is a URL");
        let page = Url::parse(&opt.page_origin).expect("the page origin is a URL");
        let bridge = Arc::new(Self {
            app,
            opt,
            host,
            secret: inject::random_text(),
            hook: format!("laravelPack{}", inject::random_text()),
            jar,
            base,
            page,
            tokens: Tokens::default(),
            away: Tokens::default(),
            channels: Mutex::new(HashMap::new()),
            next_id: AtomicU64::new(0),
            stopping: watch::Sender::new(false),
            ending: watch::Sender::new(false),
            running: Running::default(),
        });
        let weak: Weak<Self> = Arc::downgrade(&bridge);
        bridge.jar.on_change(move || {
            if let Some(bridge) = weak.upgrade() {
                bridge.cookies_changed();
            }
        });
        bridge
    }

    pub(crate) fn app_router(&self) -> Router {
        self.app.clone()
    }

    pub(crate) fn running(&self) -> RunningGuard<'_> {
        self.running.enter()
    }

    pub(crate) fn next_id(&self) -> String {
        (self.next_id.fetch_add(1, Ordering::SeqCst) + 1).to_string()
    }

    /// Ends the channels and streams at once, then waits for the other
    /// requests until timeout, and ends those still running.
    pub(crate) async fn shutdown(&self, timeout: Duration) {
        self.stopping.send_replace(true);
        if tokio::time::timeout(timeout, self.running.wait())
            .await
            .is_err()
        {
            eprintln!(
                "laravel-pack: requests still running after {} seconds are cut off",
                timeout.as_secs()
            );
            self.ending.send_replace(true);
            // Each request ends at once on ending. A channel gets a moment
            // to tell its page.
            let _ = tokio::time::timeout(Duration::from_secs(2), self.running.wait()).await;
        }
        self.jar.close();
    }

    /// Answers one request of the window.
    pub(crate) async fn serve(self: &Arc<Self>, req: Request<Vec<u8>>) -> Response<Vec<u8>> {
        let _running = self.running.enter();
        tokio::select! {
            response = self.route(req) => response,
            () = signalled(&self.ending) => text(StatusCode::SERVICE_UNAVAILABLE, "the app stopped"),
        }
    }

    async fn route(self: &Arc<Self>, req: Request<Vec<u8>>) -> Response<Vec<u8>> {
        // A service worker can't run on a custom scheme in WebKit. In WebView2
        // it could, and would serve the page from its cache, past the bridge.
        if req.headers().contains_key("service-worker") {
            return text(
                StatusCode::FORBIDDEN,
                "service workers can't run in this app's window",
            );
        }
        let path = req.uri().path().to_owned();
        let Some(rest) = path.strip_prefix(BRIDGE_PATH) else {
            return self.serve_app(req).await;
        };
        match rest {
            "shim.js" => return self.serve_shim(&req),
            "away" => return self.serve_away(&req),
            _ => {}
        }
        if req.method() != Method::POST || !self.sent_by_page(req.headers()) {
            return text(StatusCode::FORBIDDEN, "not allowed");
        }
        let query = Query::of(&req);
        match rest {
            "cookie" => self.serve_cookie(&req),
            _ if rest.starts_with("ws/")
                || rest.starts_with("events/")
                || rest == "body/close"
                || rest == "page/leave" =>
            {
                channel::serve(self, req, rest).await
            }
            "window/open" => {
                if let Some(target) = self.internal(query.get("path")) {
                    self.host.open_window(target.request_uri());
                }
                empty(StatusCode::NO_CONTENT)
            }
            "window/external" => {
                let target = query.get("url");
                if web(target) {
                    self.host.open_browser(target.to_owned());
                }
                empty(StatusCode::NO_CONTENT)
            }
            "download" => self.serve_download(&req).await,
            "worker" => {
                // The shim asks for a token before it starts a worker, so the
                // bridge puts worker.js, with the page secret, in that script
                // only.
                let mut response = text(StatusCode::OK, &self.tokens.issue(WORKER_TOKEN));
                no_store(response.headers_mut());
                response
            }
            _ => text(StatusCode::NOT_FOUND, "not found"),
        }
    }

    async fn serve_app(self: &Arc<Self>, req: Request<Vec<u8>>) -> Response<Vec<u8>> {
        let (parts, body) = req.into_parts();
        let from_page = self.sent_by_page(&parts.headers);
        let page = is_page_load(&parts.headers);
        let raw = parts.uri.query();
        let marked = raw.is_some_and(|q| Query::parse(q).has(WORKER_MARK));
        let worker = marked
            && raw.is_some_and(|q| {
                self.tokens
                    .take_kind(Query::parse(q).get(WORKER_MARK), WORKER_TOKEN)
            });
        let query = match raw {
            Some(q) if marked => Query::parse(q).without(WORKER_MARK),
            Some(q) => Some(q.to_owned()),
            None => None,
        };

        let mut method = parts.method.clone();
        let mut target = match query {
            Some(q) => format!("{}?{q}", parts.uri.path()),
            None => parts.uri.path().to_owned(),
        };
        // A fetch of the page can take the rest of a body that is not whole
        // in lines: wry gives the page only a whole response.
        let lines = header_str(&parts.headers, STREAM_HEADER)
            .filter(|_| from_page && !page && !worker)
            .map(str::to_owned);
        let mut body = Bytes::from(body);
        for hop in 0.. {
            let request = self.request(
                &parts.headers,
                method.clone(),
                &target,
                body.clone(),
                from_page,
            );
            let response = self.call(request).await;
            let context = Context {
                path: path_of(&target).to_owned(),
                lines: lines.clone(),
                page,
                worker,
                download: None,
            };
            match self.capture(response, &context).await {
                Captured::Done(response) => return response,
                Captured::Lines(mut response, page, rest) => {
                    let id = channel::body_lines(self, page, rest);
                    set(response.headers_mut(), BODY_HEADER, &id);
                    return response;
                }
                Captured::Leave(to) => return self.leave_app(&to),
                Captured::Redirect(_, to) if page => {
                    // The page loads the target itself, so its address is the
                    // target.
                    return go_to(&to);
                }
                Captured::Redirect(status, to) => {
                    if hop == MAX_HOPS {
                        return text(StatusCode::BAD_GATEWAY, "too many redirects");
                    }
                    // fetch and XHR follow a redirect, as a browser does. A 307
                    // or 308 sends the body again.
                    if status != StatusCode::TEMPORARY_REDIRECT
                        && status != StatusCode::PERMANENT_REDIRECT
                    {
                        if method != Method::GET && method != Method::HEAD {
                            method = Method::GET;
                        }
                        body = Bytes::new();
                    }
                    target = to;
                }
            }
        }
        unreachable!("the loop returns")
    }

    /// The request that the app gets: on the app origin, with the jar's
    /// cookies.
    pub(crate) fn request(
        &self,
        headers: &HeaderMap,
        method: Method,
        target: &str,
        body: Bytes,
        from_page: bool,
    ) -> Request<Body> {
        let mut headers = headers.clone();
        for name in [
            SECRET_HEADER,
            STREAM_HEADER,
            header::COOKIE,
            header::ACCEPT_ENCODING,
            header::CONTENT_LENGTH,
            header::HOST,
        ] {
            headers.remove(name);
        }
        if self.opt.drop_conditional {
            headers.remove(header::IF_NONE_MATCH);
            headers.remove(header::IF_MODIFIED_SINCE);
        }
        if body.is_empty() {
            if method == Method::GET || method == Method::HEAD {
                headers.remove(header::CONTENT_TYPE);
            }
        } else {
            headers.insert(header::CONTENT_LENGTH, HeaderValue::from(body.len()));
        }
        if let Some(host) = self.base.host_str() {
            let host = match self.base.port() {
                Some(port) => format!("{host}:{port}"),
                None => host.to_owned(),
            };
            set(&mut headers, header::HOST, &host);
        }
        let cookies = self.jar.header(path_of(target));
        if !cookies.is_empty() {
            set(&mut headers, header::COOKIE, &cookies);
        }
        if header_str(&headers, header::ORIGIN) == Some(self.opt.page_origin.as_str()) {
            set(&mut headers, header::ORIGIN, &self.opt.app_origin);
        }
        if let Some(rest) = header_str(&headers, header::REFERER)
            .and_then(|referer| referer.strip_prefix(&self.opt.page_origin))
            .filter(|rest| rest.starts_with('/'))
        {
            let referer = format!("{}{rest}", self.opt.app_origin);
            set(&mut headers, header::REFERER, &referer);
        }
        if from_page {
            set(
                &mut headers,
                HeaderName::from_static("sec-fetch-site"),
                "same-origin",
            );
        } else {
            headers.remove("sec-fetch-site");
        }

        let mut request = Request::new(Body::from(body));
        *request.method_mut() = method;
        *request.uri_mut() = format!("{}{target}", self.opt.app_origin)
            .parse()
            .unwrap_or_else(|_| {
                format!("{}/", self.opt.app_origin)
                    .parse()
                    .expect("the app origin is a URI")
            });
        *request.headers_mut() = headers;
        request
    }

    /// Sends a request to the app's router.
    pub(crate) async fn call(&self, request: Request<Body>) -> Response<Body> {
        use tower_service::Service;
        let mut app = self.app.clone();
        let Ok(()) =
            std::future::poll_fn(|cx| Service::<Request<Body>>::poll_ready(&mut app, cx)).await;
        let Ok(response) = app.call(request).await;
        response
    }

    /// Takes the cookies of the app's response, holds back a redirect, puts
    /// the shim in an HTML page and worker.js in a worker's script, and saves
    /// a download.
    async fn capture(&self, response: Response<Body>, context: &Context) -> Captured {
        let (mut parts, body) = response.into_parts();
        let status = parts.status;
        self.store_cookies(&mut parts.headers, &context.path);

        if status.is_redirection()
            && let Some(location) =
                header_str(&parts.headers, header::LOCATION).filter(|l| !l.is_empty())
        {
            if let Some(target) = self.internal(location) {
                return Captured::Redirect(status, target.request_uri());
            }
            if context.page {
                return Captured::Leave(location.to_owned());
            }
        }
        if let Some(target) =
            header_str(&parts.headers, header::LOCATION).and_then(|l| self.internal(l))
        {
            set(&mut parts.headers, header::LOCATION, &target.full());
        }
        let inertia = HeaderName::from_static("x-inertia-location");
        if let Some(value) = header_str(&parts.headers, inertia.clone()).map(str::to_owned) {
            if let Some(target) = self.internal(&value) {
                set(&mut parts.headers, inertia, &target.full());
            } else if self.to_browser(&value) {
                let away = format!("{BRIDGE_PATH}away?t={}", self.away.issue(&value));
                set(&mut parts.headers, inertia, &away);
            }
        }

        if let Some(name) = download_name(status, &parts.headers, context) {
            return Captured::Done(self.save_download(name, &parts.headers, body).await);
        }
        let kind = header_str(&parts.headers, header::CONTENT_TYPE)
            .unwrap_or_default()
            .to_owned();
        let stream = kind.starts_with("text/event-stream");
        let data = match &context.lines {
            // A body with a length is finite: it goes whole, as a file does.
            Some(page)
                if body.size_hint().exact().is_none()
                    && !parts.headers.contains_key(header::CONTENT_LENGTH) =>
            {
                match hold(body).await {
                    Held::Whole(data) => Some(data),
                    Held::Broken => None,
                    Held::Lines(first, rest) => {
                        let response = Response::from_parts(parts, first);
                        return Captured::Lines(response, page.clone(), rest);
                    }
                }
            }
            _ => self.read_body(body, stream).await,
        };
        let Some(data) = data else {
            return Captured::Done(text(
                StatusCode::BAD_GATEWAY,
                "the app's response broke off",
            ));
        };
        let data = if context.page
            && kind.starts_with("text/html")
            && !parts.headers.contains_key(header::CONTENT_ENCODING)
        {
            let tag = inject::shim_tag(
                &self.tokens.issue(SHIM_TOKEN),
                csp_nonce(&parts.headers).as_deref(),
            );
            parts.headers.remove(header::CONTENT_LENGTH);
            // The shim's token works once, so the page must not come from a
            // cache.
            no_store(&mut parts.headers);
            inject::inject(&data, &tag)
        } else if context.worker && kind.contains("javascript") {
            parts.headers.remove(header::CONTENT_LENGTH);
            no_store(&mut parts.headers);
            set(
                &mut parts.headers,
                HeaderName::from_static("cross-origin-resource-policy"),
                "same-origin",
            );
            set(
                &mut parts.headers,
                HeaderName::from_static("x-content-type-options"),
                "nosniff",
            );
            let mut script = inject::WORKER_SHIM
                .replace("__PAGE_SECRET__", &self.secret)
                .into_bytes();
            script.push(b'\n');
            script.extend_from_slice(&data);
            script
        } else {
            data.to_vec()
        };
        Captured::Done(Response::from_parts(parts, data))
    }

    /// Keeps the cookies of a response, and gives the shim the cookies that
    /// JS may read.
    pub(crate) fn store_cookies(&self, headers: &mut HeaderMap, path: &str) {
        let lines: Vec<String> = headers
            .get_all(header::SET_COOKIE)
            .iter()
            .filter_map(|v| v.to_str().ok())
            .map(str::to_owned)
            .collect();
        // The jar calls back into the bridge only through a weak pointer.
        self.jar_store(&lines, path);
        headers.remove(header::SET_COOKIE);
        set(headers, COOKIES_HEADER, &self.visible_cookies());
    }

    fn jar_store(&self, lines: &[String], path: &str) {
        self.jar.store(lines.iter().map(String::as_str), path);
    }

    /// Reads a body to its end. An event stream also ends when the app stops,
    /// as on the framework's server. None when the body breaks off.
    async fn read_body(&self, body: Body, stream: bool) -> Option<Bytes> {
        let mut chunks = body.into_data_stream();
        let mut data = Vec::new();
        loop {
            let next = if stream {
                tokio::select! {
                    next = chunks.next() => next,
                    () = signalled(&self.stopping) => None,
                }
            } else {
                chunks.next().await
            };
            match next {
                Some(Ok(chunk)) => data.extend_from_slice(&chunk),
                Some(Err(_)) => return None,
                None => return Some(Bytes::from(data)),
            }
        }
    }

    /// Asks the end user where to save the file, and writes the body there.
    /// The page stays where it is.
    async fn save_download(
        &self,
        name: String,
        headers: &HeaderMap,
        body: Body,
    ) -> Response<Vec<u8>> {
        let mut response = empty(StatusCode::NO_CONTENT);
        if let Some(cookies) = headers.get(COOKIES_HEADER) {
            response
                .headers_mut()
                .insert(COOKIES_HEADER, cookies.clone());
        }
        // A window that closes stops the wait: the dialog does not hold the
        // shutdown until its timeout.
        let chosen = tokio::select! {
            file = self.host.save_file(name.clone()) => file,
            () = signalled(&self.stopping) => None,
        };
        let Some(file) = chosen else {
            return response;
        };
        let Some(data) = self.read_body(body, false).await else {
            eprintln!("laravel-pack: save {name}: the app's response broke off");
            return response;
        };
        if let Err(error) = std::fs::write(&file, &data) {
            eprintln!("laravel-pack: save {}: {error}", file.display());
        }
        response
    }

    /// Answers a page load that ends on another site, by the link policy: the
    /// end user's browser opens it and the window stays, or the window goes
    /// there.
    fn leave_app(&self, target: &str) -> Response<Vec<u8>> {
        // A javascript: URL would run on the page origin. The URL parser
        // lowercases the scheme, and skips the control bytes that a browser
        // skips.
        match Url::parse(target) {
            Ok(url) if url.scheme() != "javascript" => {}
            _ => {
                return text(
                    StatusCode::BAD_GATEWAY,
                    "the app sent the window to a URL that runs a script",
                );
            }
        }
        if !self.to_browser(target) {
            return go_to(target);
        }
        self.host.open_browser(target.to_owned());
        empty(StatusCode::NO_CONTENT)
    }

    /// Whether target, a URL of another site, opens in the end user's browser
    /// by the link policy.
    fn to_browser(&self, target: &str) -> bool {
        self.opt.external_links == Links::Browser && web(target)
    }

    /// Opens a URL that the bridge put in X-Inertia-Location. Inertia sets
    /// location to it, which the shim can't catch.
    fn serve_away(&self, req: &Request<Vec<u8>>) -> Response<Vec<u8>> {
        match self.away.take(Query::of(req).get("t")) {
            Some(target) => self.leave_app(&target),
            None => text(StatusCode::GONE, "this link has expired"),
        }
    }

    /// Whether a page of the window sent the request. Only then does the
    /// bridge say same-origin, so a framed page of another origin gets no
    /// pass.
    pub(crate) fn sent_by_page(&self, headers: &HeaderMap) -> bool {
        if let Some(sent) = headers.get(SECRET_HEADER).filter(|v| !v.is_empty()) {
            return same_bytes(sent.as_bytes(), self.secret.as_bytes());
        }
        // A form that a page of the window submits sends this Origin. WebKit
        // sends the Referer even under no-referrer, and a frame of another
        // origin can carry the window's page as its Referer, so the Referer
        // counts for nothing.
        header_str(headers, header::ORIGIN) == Some(self.opt.page_origin.as_str())
    }

    /// The path of a URL of the page origin or the app origin, or None for
    /// another origin.
    pub(crate) fn internal(&self, location: &str) -> Option<Internal> {
        let url = self.base.join(location).ok()?;
        [&self.base, &self.page]
            .into_iter()
            .any(|origin| {
                url.scheme().eq_ignore_ascii_case(origin.scheme())
                    && url
                        .host_str()
                        .unwrap_or_default()
                        .eq_ignore_ascii_case(origin.host_str().unwrap_or_default())
                    && url.port_or_known_default() == origin.port_or_known_default()
            })
            .then(|| Internal {
                path: if url.path().is_empty() {
                    "/".to_owned()
                } else {
                    url.path().to_owned()
                },
                query: url.query().map(str::to_owned),
                fragment: url.fragment().map(str::to_owned),
            })
    }

    /// The shim for a token that the bridge put in a page. A token works
    /// once, and the answer may not go to another origin, so a frame of
    /// another site can't load the shim and read the page secret.
    fn serve_shim(&self, req: &Request<Vec<u8>>) -> Response<Vec<u8>> {
        let token = Query::of(req).get("t").to_owned();
        if !self.tokens.take_kind(&token, SHIM_TOKEN) {
            return text(StatusCode::FORBIDDEN, "// this page's shim has been loaded");
        }
        let links = match self.opt.external_links {
            Links::Browser => "browser",
            Links::Window => "window",
        };
        let script = inject::SHIM
            .replace("__PAGE_SECRET__", &self.secret)
            .replace("__PAGE_HOOK__", &self.hook)
            .replace("__PAGE_COOKIES__", &self.visible_cookies())
            .replace("__PAGE_ID__", &token)
            .replace("__APP_ORIGIN__", &self.opt.app_origin)
            .replace("__BINDING__", "message")
            .replace("__EXTERNAL_LINKS__", links);
        let mut response = Response::new(script.into_bytes());
        let headers = response.headers_mut();
        set(
            headers,
            header::CONTENT_TYPE,
            "text/javascript; charset=utf-8",
        );
        no_store(headers);
        set(
            headers,
            HeaderName::from_static("cross-origin-resource-policy"),
            "same-origin",
        );
        set(
            headers,
            HeaderName::from_static("x-content-type-options"),
            "nosniff",
        );
        response
    }

    /// The cookies that JS may read, as URL-escaped JSON, so they fit in a
    /// header and in a JS string.
    fn visible_cookies(&self) -> String {
        let cookies: Vec<serde_json::Value> = self
            .jar
            .visible()
            .into_iter()
            .map(|c| serde_json::json!({"name": c.name, "value": c.value, "path": c.path}))
            .collect();
        url::form_urlencoded::byte_serialize(
            serde_json::Value::Array(cookies).to_string().as_bytes(),
        )
        .collect()
    }

    /// Gives each window the cookies that JS may read, so a cookie that one
    /// window sets reaches the others.
    fn cookies_changed(&self) {
        let cookies = serde_json::Value::String(self.visible_cookies()).to_string();
        self.host.exec(call_page(&self.hook, "cookies", &cookies));
    }

    /// Keeps a cookie that a page set with document.cookie or cookieStore.
    /// The query gives the page's path.
    fn serve_cookie(&self, req: &Request<Vec<u8>>) -> Response<Vec<u8>> {
        let body = req.body();
        let line = String::from_utf8_lossy(&body[..body.len().min(4096)]);
        let query = Query::of(req);
        let path = Some(query.get("path"))
            .filter(|p| p.starts_with('/'))
            .unwrap_or("/");
        self.jar.store_from_js(&line, path);
        let mut response = empty(StatusCode::NO_CONTENT);
        set(
            response.headers_mut(),
            COOKIES_HEADER,
            &self.visible_cookies(),
        );
        response
    }

    /// Saves the answer to a GET of path, for a link with the download
    /// attribute. The webview would not save it from a custom scheme.
    async fn serve_download(&self, req: &Request<Vec<u8>>) -> Response<Vec<u8>> {
        let query = Query::of(req);
        let Some(target) = self.internal(query.get("path")) else {
            return text(StatusCode::BAD_REQUEST, "bad path");
        };
        let mut request = self.request(
            req.headers(),
            Method::GET,
            &target.request_uri(),
            Bytes::new(),
            true,
        );
        set(request.headers_mut(), header::ACCEPT, "*/*");
        let response = self.call(request).await;
        let context = Context {
            path: target.path().to_owned(),
            download: Some(query.get("name").to_owned()),
            ..Context::default()
        };
        match self.capture(response, &context).await {
            // A download has no page ID, so its body never goes in lines.
            Captured::Done(response) | Captured::Lines(response, ..) => response,
            Captured::Redirect(..) | Captured::Leave(_) => empty(StatusCode::NO_CONTENT),
        }
    }
}

/// The file name of a response to save, or None.
fn download_name(status: StatusCode, headers: &HeaderMap, context: &Context) -> Option<String> {
    if !status.is_success() {
        return None;
    }
    let disposition = header_str(headers, header::CONTENT_DISPOSITION).unwrap_or_default();
    let mut params = disposition.split(';');
    let kind = params
        .next()
        .unwrap_or_default()
        .trim()
        .to_ascii_lowercase();
    let filename = params
        .filter_map(|param| param.split_once('='))
        .find(|(name, _)| name.trim().eq_ignore_ascii_case("filename"))
        .map(|(_, value)| value.trim().trim_matches('"').to_owned())
        .unwrap_or_default();
    let base = context
        .path
        .rsplit('/')
        .next()
        .unwrap_or_default()
        .to_owned();
    if let Some(name) = &context.download {
        return Some(first_name([name.clone(), filename, base]));
    }
    (context.page && kind == "attachment").then(|| first_name([filename, base]))
}

fn first_name<const N: usize>(names: [String; N]) -> String {
    names
        .into_iter()
        .find(|name| !name.is_empty() && name != "/" && name != ".")
        .unwrap_or_else(|| "download".to_owned())
}

/// Whether target is an http or https URL, the only kind the bridge opens in
/// the end user's browser.
pub(crate) fn web(target: &str) -> bool {
    Url::parse(target).is_ok_and(|u| {
        matches!(u.scheme(), "http" | "https") && u.host_str().is_some_and(|h| !h.is_empty())
    })
}

/// Whether the request loads a page or a frame, and is not fetch or XHR.
/// WebView2 sends Sec-Fetch-Mode. WebKit sends none on a custom scheme, so
/// then the bridge reads the other headers.
fn is_page_load(headers: &HeaderMap) -> bool {
    if let Some(mode) =
        header_str(headers, HeaderName::from_static("sec-fetch-mode")).filter(|m| !m.is_empty())
    {
        return mode == "navigate";
    }
    if ["x-inertia", "x-requested-with", "x-laravel-pack-page"]
        .into_iter()
        .any(|name| headers.get(name).is_some_and(|v| !v.is_empty()))
    {
        return false;
    }
    header_str(headers, header::ACCEPT).is_some_and(|accept| accept.contains("text/html"))
}

/// A page that goes to target. The JSON has <, > and & escaped, so the
/// target can't end the script.
fn go_to(target: &str) -> Response<Vec<u8>> {
    let quoted = serde_json::Value::String(target.to_owned())
        .to_string()
        .replace('<', "\\u003c")
        .replace('>', "\\u003e")
        .replace('&', "\\u0026")
        .replace('\u{2028}', "\\u2028")
        .replace('\u{2029}', "\\u2029");
    let mut response = Response::new(
        format!("<!doctype html><script>location.replace({quoted})</script>").into_bytes(),
    );
    set(
        response.headers_mut(),
        header::CONTENT_TYPE,
        "text/html; charset=utf-8",
    );
    no_store(response.headers_mut());
    response
}

/// The script that calls method of the page's hook with args, if the page
/// has the hook.
pub(crate) fn call_page(hook: &str, method: &str, args: &str) -> String {
    let hook = serde_json::Value::String(hook.to_owned()).to_string();
    format!("window[{hook}]&&window[{hook}].{method}({args})")
}

fn csp_nonce(headers: &HeaderMap) -> Option<String> {
    inject::csp_nonce(
        headers
            .get_all(header::CONTENT_SECURITY_POLICY)
            .iter()
            .filter_map(|v| v.to_str().ok()),
    )
}

fn same_bytes(a: &[u8], b: &[u8]) -> bool {
    a.len() == b.len() && a.iter().zip(b).fold(0, |diff, (x, y)| diff | (x ^ y)) == 0
}

/// The path of a target: what comes before its query.
fn path_of(target: &str) -> &str {
    target.split('?').next().unwrap_or(target)
}

pub(crate) fn header_str(headers: &HeaderMap, name: impl header::AsHeaderName) -> Option<&str> {
    headers.get(name).and_then(|v| v.to_str().ok())
}

pub(crate) fn set(headers: &mut HeaderMap, name: HeaderName, value: &str) {
    if let Ok(value) = HeaderValue::from_str(value) {
        headers.insert(name, value);
    }
}

fn no_store(headers: &mut HeaderMap) {
    headers.insert(header::CACHE_CONTROL, HeaderValue::from_static("no-store"));
}

pub(crate) fn empty(status: StatusCode) -> Response<Vec<u8>> {
    let mut response = Response::new(Vec::new());
    *response.status_mut() = status;
    response
}

pub(crate) fn text(status: StatusCode, body: &str) -> Response<Vec<u8>> {
    let mut response = Response::new(body.as_bytes().to_vec());
    *response.status_mut() = status;
    set(
        response.headers_mut(),
        header::CONTENT_TYPE,
        "text/plain; charset=utf-8",
    );
    response
}

pub(crate) fn json(line: &serde_json::Value) -> Response<Vec<u8>> {
    let mut response = Response::new(line.to_string().into_bytes());
    set(
        response.headers_mut(),
        header::CONTENT_TYPE,
        "application/json",
    );
    no_store(response.headers_mut());
    response
}

/// The query of a request, decoded.
pub(crate) struct Query(Vec<(String, String)>);

impl Query {
    pub(crate) fn of<B>(req: &Request<B>) -> Self {
        Self::parse(req.uri().query().unwrap_or_default())
    }

    fn parse(query: &str) -> Self {
        Self(
            url::form_urlencoded::parse(query.as_bytes())
                .into_owned()
                .collect(),
        )
    }

    /// The first value of name, or "".
    pub(crate) fn get(&self, name: &str) -> &str {
        self.0
            .iter()
            .find(|(n, _)| n == name)
            .map_or("", |(_, v)| v)
    }

    fn has(&self, name: &str) -> bool {
        self.0.iter().any(|(n, _)| n == name)
    }

    /// The query with no value of name, or None when nothing is left.
    fn without(self, name: &str) -> Option<String> {
        let mut out = url::form_urlencoded::Serializer::new(String::new());
        let mut any = false;
        for (n, v) in self.0.iter().filter(|(n, _)| n != name) {
            out.append_pair(n, v);
            any = true;
        }
        any.then(|| out.finish())
    }
}

#[cfg(test)]
mod tests;
