//! The bridge against real axum routers and a fake host. The cases follow
//! `desktop/bridge_test.go` and `desktop/channel_test.go`, so both runtime
//! libraries keep the same protocol.

use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use axum::extract::ws::{Message as WsMessage, WebSocketUpgrade};
use axum::extract::{ConnectInfo, Request as AppRequest};
use axum::response::{IntoResponse, Redirect};
use axum::routing::{any, get, post};
use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use serde_json::{Value, json};

use super::*;

/// Records what the bridge asks of the webview.
#[derive(Default)]
struct FakeHost {
    js: Mutex<Vec<String>>,
    windows: Mutex<Vec<String>>,
    browsers: Mutex<Vec<String>>,
    saved: Mutex<Vec<String>>,
    save_to: Mutex<Option<PathBuf>>,
    /// The save dialog stays open: the end user does not answer it.
    dialog_stays: std::sync::atomic::AtomicBool,
}

impl Host for FakeHost {
    fn exec(&self, js: String) {
        self.js.lock().unwrap().push(js);
    }
    fn open_window(&self, path: String) {
        self.windows.lock().unwrap().push(path);
    }
    fn open_browser(&self, url: String) {
        self.browsers.lock().unwrap().push(url);
    }
    fn save_file(&self, name: String) -> super::super::host::SaveFuture {
        self.saved.lock().unwrap().push(name);
        let to = self.save_to.lock().unwrap().clone();
        if self.dialog_stays.load(std::sync::atomic::Ordering::SeqCst) {
            return Box::pin(std::future::pending());
        }
        Box::pin(async move { to })
    }
}

fn temp_dir() -> PathBuf {
    let dir = std::env::temp_dir().join(format!(
        "laravel-pack-bridge-{}-{}",
        std::process::id(),
        SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap()
            .as_nanos()
    ));
    std::fs::create_dir_all(&dir).unwrap();
    dir
}

fn new_bridge(app: Router, links: Links, drop_conditional: bool) -> (Arc<Bridge>, Arc<FakeHost>) {
    let host = Arc::new(FakeHost::default());
    let jar = Jar::open(
        temp_dir().join("cookies"),
        |s| Ok(s.to_owned()),
        |s| Ok(s.to_owned()),
    );
    let client = std::net::SocketAddr::from(([127, 0, 0, 1], 0));
    let bridge = Bridge::new(
        app.layer(axum::Extension(ConnectInfo(client))),
        jar,
        Arc::clone(&host) as Arc<dyn Host>,
        Options {
            app_origin: "http://localhost".to_owned(),
            page_origin: "laravel-pack://localhost".to_owned(),
            drop_conditional,
            external_links: links,
        },
    );
    (bridge, host)
}

fn bridge_of(app: Router) -> (Arc<Bridge>, Arc<FakeHost>) {
    new_bridge(app, Links::Browser, false)
}

/// A request that the shim sent: it carries the page secret.
fn fetch(b: &Bridge, method: Method, target: &str, body: &str) -> Request<Vec<u8>> {
    let mut r = Request::new(body.as_bytes().to_vec());
    *r.method_mut() = method;
    *r.uri_mut() = format!("laravel-pack://localhost{target}").parse().unwrap();
    r.headers_mut()
        .insert(SECRET_HEADER, HeaderValue::from_str(&b.secret).unwrap());
    r
}

/// A page load of WebKit, which sends no Sec-Fetch-Mode.
fn page_load(target: &str) -> Request<Vec<u8>> {
    let mut r = Request::new(Vec::new());
    *r.uri_mut() = format!("laravel-pack://localhost{target}").parse().unwrap();
    r.headers_mut().insert(
        header::ACCEPT,
        HeaderValue::from_static("text/html,application/xhtml+xml"),
    );
    r
}

fn body(r: &Response<Vec<u8>>) -> String {
    String::from_utf8_lossy(r.body()).into_owned()
}

/// The lines that the host gave the page, with their channel ids.
async fn deliveries(host: &FakeHost, n: usize) -> Vec<Value> {
    let deadline = Instant::now() + Duration::from_secs(5);
    loop {
        let lines: Vec<Value> = host
            .js
            .lock()
            .unwrap()
            .iter()
            .filter_map(|js| {
                let args = js.split(".deliver(").nth(1)?.strip_suffix(')')?;
                let (id, line) = args.split_once(',')?;
                let mut line: Value = serde_json::from_str(line).ok()?;
                line["id"] = serde_json::from_str(id).ok()?;
                Some(line)
            })
            .collect();
        if lines.len() >= n {
            return lines;
        }
        assert!(
            Instant::now() < deadline,
            "the host gave the page {} lines, want {n}: {lines:?}",
            lines.len()
        );
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
}

#[tokio::test]
async fn a_fetch_follows_a_redirect() {
    let app = Router::new()
        .route("/a", post(|| async { Redirect::to("http://localhost/b") }))
        .route("/b", get(|| async { "at b" }));
    let (b, _) = bridge_of(app);
    let r = b.serve(fetch(&b, Method::POST, "/a", "x")).await;
    assert_eq!(
        (r.status(), body(&r).as_str()),
        (StatusCode::OK, "at b"),
        "a 303 becomes a GET of the target"
    );
}

#[tokio::test]
async fn a_307_sends_the_body_again() {
    let app = Router::new()
        .route("/a", post(|| async { Redirect::temporary("/b") }))
        .route("/b", post(|body: String| async move { body }));
    let (b, _) = bridge_of(app);
    let r = b.serve(fetch(&b, Method::POST, "/a", "the body")).await;
    assert_eq!(body(&r), "the body");
}

#[tokio::test]
async fn a_page_load_that_redirects_moves_the_page() {
    let (b, _) =
        bridge_of(Router::new().route("/login", get(|| async { Redirect::to("/dashboard") })));
    let r = b.serve(page_load("/login")).await;
    assert!(
        body(&r).contains(r#"location.replace("/dashboard")"#),
        "{}",
        body(&r)
    );
}

#[tokio::test]
async fn a_fetch_stops_after_ten_redirects() {
    let (b, _) = bridge_of(Router::new().route("/loop", get(|| async { Redirect::to("/loop") })));
    let r = b.serve(fetch(&b, Method::GET, "/loop", "")).await;
    assert_eq!(r.status(), StatusCode::BAD_GATEWAY);
}

#[tokio::test]
async fn the_shim_loads_once_for_each_page() {
    let page = || async {
        (
            [
                (header::CONTENT_TYPE, "text/html"),
                (header::CONTENT_SECURITY_POLICY, "script-src 'nonce-n1'"),
            ],
            "<!doctype html><html><head><title>t</title></head></html>",
        )
    };
    let (b, _) = bridge_of(Router::new().route("/", get(page)));
    let r = b.serve(page_load("/")).await;
    let html = body(&r);
    let at = html.find("<head>").unwrap() + "<head>".len();
    assert!(
        html[at..].starts_with(r#"<script src="/_laravel-pack/shim.js?t="#),
        "{html}"
    );
    assert!(html.contains(r#" nonce="n1"></script>"#), "{html}");
    assert_eq!(r.headers()[header::CACHE_CONTROL], "no-store");

    let token = html
        .split("shim.js?t=")
        .nth(1)
        .unwrap()
        .split('"')
        .next()
        .unwrap();
    let shim = format!("{BRIDGE_PATH}shim.js?t={token}");
    let r = b.serve(page_load(&shim)).await;
    assert_eq!(r.status(), StatusCode::OK);
    let script = body(&r);
    assert!(
        script.contains(&b.secret) && script.contains(&b.hook) && script.contains(r#""message""#)
    );
    assert!(!script.contains("__PAGE_"), "each placeholder is filled");
    assert_eq!(
        b.serve(page_load(&shim)).await.status(),
        StatusCode::FORBIDDEN,
        "a token works once"
    );
}

#[tokio::test]
async fn a_worker_gets_worker_js_once_for_its_token() {
    let script = || async {
        (
            [(header::CONTENT_TYPE, "text/javascript")],
            "self.onmessage = null;",
        )
    };
    let (b, _) = bridge_of(Router::new().route("/w.js", get(script)));
    let token = body(
        &b.serve(fetch(&b, Method::POST, "/_laravel-pack/worker", ""))
            .await,
    );
    let target = format!("/w.js?{WORKER_MARK}={token}");
    let r = b.serve(fetch(&b, Method::GET, &target, "")).await;
    assert!(body(&r).contains(&b.secret) && body(&r).ends_with("self.onmessage = null;"));
    let again = b.serve(fetch(&b, Method::GET, &target, "")).await;
    assert_eq!(body(&again), "self.onmessage = null;", "a token works once");
}

#[tokio::test]
async fn the_app_gets_the_request_of_its_own_origin() {
    for drop in [false, true] {
        let seen = Arc::new(Mutex::new(None));
        let saw = Arc::clone(&seen);
        let app = Router::new().route(
            "/notes",
            get(move |ConnectInfo(client): ConnectInfo<std::net::SocketAddr>, r: AppRequest| async move {
                *saw.lock().unwrap() = Some((r.uri().to_string(), r.headers().clone(), client));
            }),
        );
        let (b, _) = new_bridge(app, Links::Browser, drop);
        b.jar.store(["s=1; Path=/"], "/");
        let mut r = fetch(&b, Method::GET, "/notes", "");
        let h = r.headers_mut();
        h.insert(header::ACCEPT_ENCODING, HeaderValue::from_static("gzip"));
        h.insert(header::IF_NONE_MATCH, HeaderValue::from_static("\"v1\""));
        h.insert(
            header::ORIGIN,
            HeaderValue::from_static("laravel-pack://localhost"),
        );
        h.insert(
            header::REFERER,
            HeaderValue::from_static("laravel-pack://localhost/home"),
        );
        b.serve(r).await;

        let (uri, h, client) = seen
            .lock()
            .unwrap()
            .take()
            .expect("the app got the request");
        assert_eq!(uri, "http://localhost/notes");
        assert_eq!(h[header::HOST], "localhost");
        assert!(
            !h.contains_key(header::ACCEPT_ENCODING),
            "the bridge reads the page"
        );
        assert_eq!(h.contains_key(header::IF_NONE_MATCH), !drop);
        assert_eq!(h[header::ORIGIN], "http://localhost");
        assert_eq!(h[header::REFERER], "http://localhost/home");
        assert_eq!(h["sec-fetch-site"], "same-origin");
        assert!(!h.contains_key(SECRET_HEADER));
        assert_eq!(h[header::COOKIE], "s=1");
        assert!(
            client.ip().is_loopback(),
            "the handler reads the client's address"
        );
    }
}

#[tokio::test]
async fn a_request_with_a_wrong_secret_is_not_same_origin() {
    let seen = Arc::new(Mutex::new(None));
    let saw = Arc::clone(&seen);
    let app = Router::new().route(
        "/notes",
        post(move |r: AppRequest| async move {
            *saw.lock().unwrap() = Some(r.headers().get("sec-fetch-site").cloned());
        }),
    );
    let (b, _) = bridge_of(app);
    let mut r = fetch(&b, Method::POST, "/notes", "");
    r.headers_mut()
        .insert(SECRET_HEADER, HeaderValue::from_static("wrong"));
    b.serve(r).await;
    assert_eq!(seen.lock().unwrap().take(), Some(None));
}

#[tokio::test]
async fn an_inertia_visit_to_another_site_opens_the_browser() {
    let away = || async {
        (
            StatusCode::CONFLICT,
            [("x-inertia-location", "https://example.com/docs")],
        )
    };
    let (b, host) = bridge_of(Router::new().route("/docs", get(away)));
    let r = b.serve(fetch(&b, Method::GET, "/docs", "")).await;
    let location = r.headers()["x-inertia-location"]
        .to_str()
        .unwrap()
        .to_owned();
    assert!(location.starts_with("/_laravel-pack/away?t="), "{location}");
    let r = b.serve(page_load(&location)).await;
    assert_eq!(r.status(), StatusCode::NO_CONTENT);
    assert_eq!(*host.browsers.lock().unwrap(), ["https://example.com/docs"]);
}

#[tokio::test]
async fn with_the_window_policy_a_page_leaves_in_the_window() {
    let out = || async { Redirect::to("https://example.com/") };
    let (b, host) = new_bridge(Router::new().route("/out", get(out)), Links::Window, false);
    let r = b.serve(page_load("/out")).await;
    assert!(body(&r).contains(r#"location.replace("https://example.com/")"#));
    assert!(host.browsers.lock().unwrap().is_empty());
}

#[tokio::test]
async fn a_page_load_that_ends_on_another_site_opens_the_browser() {
    let (b, host) = bridge_of(Router::new().route(
        "/out",
        get(|| async { Redirect::to("https://example.com/") }),
    ));
    let r = b.serve(page_load("/out")).await;
    assert_eq!(r.status(), StatusCode::NO_CONTENT);
    assert_eq!(*host.browsers.lock().unwrap(), ["https://example.com/"]);
}

#[tokio::test]
async fn a_redirect_runs_no_script() {
    for target in [
        "javascript:alert(1)",
        "JavaScript:alert(1)",
        "\tjava\nscript:alert(1)",
    ] {
        let to = target.to_owned();
        let app = Router::new().route(
            "/x",
            get(move || {
                let to = to.clone();
                async move { (StatusCode::FOUND, [(header::LOCATION, to)]).into_response() }
            }),
        );
        let (b, _) = new_bridge(app, Links::Window, false);
        let r = b.serve(page_load("/x")).await;
        assert!(
            !body(&r).to_lowercase().contains("script:"),
            "{target}: {}",
            body(&r)
        );
    }
    // < and > can't end the script of the page that moves.
    let (b, _) = new_bridge(
        Router::new().route(
            "/x",
            get(|| async { Redirect::to("https://example.com/</script><b>") }),
        ),
        Links::Window,
        false,
    );
    assert!(!body(&b.serve(page_load("/x")).await).contains("</script><b>"));
}

#[tokio::test]
async fn a_service_worker_is_refused_on_each_route() {
    let (b, _) = bridge_of(Router::new().route("/sw.js", get(|| async { "" })));
    for target in ["/sw.js", "/_laravel-pack/worker", "/_laravel-pack/cookie"] {
        let mut r = fetch(&b, Method::POST, target, "");
        r.headers_mut()
            .insert("service-worker", HeaderValue::from_static("script"));
        assert_eq!(b.serve(r).await.status(), StatusCode::FORBIDDEN, "{target}");
    }
}

#[tokio::test]
async fn an_attachment_is_saved_where_the_end_user_says() {
    let file = || async {
        (
            [(
                header::CONTENT_DISPOSITION,
                "attachment; filename=\"report.csv\"",
            )],
            "a,b\n",
        )
    };
    let (b, host) = bridge_of(Router::new().route("/report", get(file)));
    let to = temp_dir().join("saved.csv");
    *host.save_to.lock().unwrap() = Some(to.clone());
    let r = b.serve(page_load("/report")).await;
    assert_eq!(
        r.status(),
        StatusCode::NO_CONTENT,
        "the page stays where it is"
    );
    assert_eq!(*host.saved.lock().unwrap(), ["report.csv"]);
    assert_eq!(std::fs::read_to_string(to).unwrap(), "a,b\n");
}

#[tokio::test]
async fn shutdown_does_not_wait_for_an_open_save_dialog() {
    let file = || async {
        (
            [(
                header::CONTENT_DISPOSITION,
                "attachment; filename=\"report.csv\"",
            )],
            "a,b\n",
        )
    };
    let (b, host) = bridge_of(Router::new().route("/report", get(file)));
    host.dialog_stays
        .store(true, std::sync::atomic::Ordering::SeqCst);
    let download = tokio::spawn({
        let b = Arc::clone(&b);
        async move { b.serve(page_load("/report")).await }
    });
    let deadline = Instant::now() + Duration::from_secs(5);
    while host.saved.lock().unwrap().is_empty() {
        assert!(Instant::now() < deadline, "the dialog did not open");
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
    tokio::time::timeout(Duration::from_secs(5), b.shutdown(Duration::from_secs(30)))
        .await
        .expect("shutdown ends before its timeout");
    let r = download.await.unwrap();
    assert_eq!(r.status(), StatusCode::NO_CONTENT, "nothing is saved");
}

#[tokio::test]
async fn the_bridge_routes_need_the_page_secret() {
    let (b, host) = bridge_of(Router::new());
    let mut r = page_load("/_laravel-pack/window/open?path=/notes");
    *r.method_mut() = Method::POST;
    assert_eq!(b.serve(r).await.status(), StatusCode::FORBIDDEN);
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/window/open?path=/notes",
            "",
        ))
        .await;
    assert_eq!(r.status(), StatusCode::NO_CONTENT);
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/window/open?path=https://example.com/",
            "",
        ))
        .await;
    assert_eq!(r.status(), StatusCode::NO_CONTENT);
    assert_eq!(
        *host.windows.lock().unwrap(),
        ["/notes"],
        "only a path of the app opens a window"
    );
}

#[tokio::test]
async fn a_cookie_that_a_page_sets_reaches_the_app_and_each_window() {
    let app = Router::new().route(
        "/",
        get(|r: AppRequest| async move {
            r.headers()
                .get(header::COOKIE)
                .cloned()
                .map(|v| v.to_str().unwrap().to_owned())
                .unwrap_or_default()
        }),
    );
    let (b, host) = bridge_of(app);
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/cookie?path=/",
            "theme=dark; path=/",
        ))
        .await;
    assert!(
        r.headers()[COOKIES_HEADER]
            .to_str()
            .unwrap()
            .contains("theme")
    );
    assert_eq!(
        body(&b.serve(fetch(&b, Method::GET, "/", "")).await),
        "theme=dark"
    );
    assert!(
        host.js
            .lock()
            .unwrap()
            .iter()
            .any(|js| js.contains(".cookies(") && js.contains(&b.hook))
    );
}

#[tokio::test]
async fn an_event_stream_ends_with_1000() {
    let seen = Arc::new(Mutex::new(String::new()));
    let saw = Arc::clone(&seen);
    let app = Router::new().route(
        "/feed",
        get(move |r: AppRequest| async move {
            *saw.lock().unwrap() = r
                .headers()
                .get("last-event-id")
                .map(|v| v.to_str().unwrap().to_owned())
                .unwrap_or_default();
            (
                [(header::CONTENT_TYPE, "text/event-stream")],
                "retry: 50\n\nevent: update\nid: 7\ndata: a\ndata: b\n\n",
            )
        }),
    );
    let (b, host) = bridge_of(app);
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/events/open?path=/feed&page=p1&lastId=6",
            "",
        ))
        .await;
    let open: Value = serde_json::from_slice(r.body()).unwrap();
    assert_eq!(open["t"], "open");
    let lines = deliveries(&host, 3).await;
    assert_eq!(*seen.lock().unwrap(), "6");
    assert_eq!(
        (&lines[0]["t"], &lines[0]["d"]),
        (&"retry".into(), &"50".into())
    );
    assert_eq!(lines[1]["event"], "update");
    assert_eq!(lines[1]["lastId"], "7");
    assert_eq!(lines[1]["d"], "a\nb");
    assert_eq!(lines[1]["id"], open["id"]);
    assert_eq!(
        (&lines[2]["t"], &lines[2]["code"]),
        (&"close".into(), &1000.into()),
        "EventSource tries again"
    );
}

#[tokio::test]
async fn an_event_stream_that_the_app_refuses_fails() {
    let (b, _) = bridge_of(Router::new());
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/events/open?path=/feed&page=p1",
            "",
        ))
        .await;
    assert_eq!(r.status(), StatusCode::BAD_GATEWAY);
}

/// A WebSocket route that echoes each message, and closes with 4001 on
/// "bye".
fn echo_app() -> Router {
    Router::new().route(
        "/ws",
        any(|ws: WebSocketUpgrade| async move {
            ws.protocols(["chat"]).on_upgrade(|mut socket| async move {
                while let Some(Ok(message)) = socket.recv().await {
                    match message {
                        WsMessage::Text(text) if text.as_str() == "bye" => {
                            let frame = axum::extract::ws::CloseFrame {
                                code: 4001,
                                reason: "done".into(),
                            };
                            let _ = socket.send(WsMessage::Close(Some(frame))).await;
                            return;
                        }
                        WsMessage::Text(_) | WsMessage::Binary(_) => {
                            let sent = socket.send(message).await;
                            if sent.is_err() {
                                return;
                            }
                        }
                        _ => {}
                    }
                }
            })
        }),
    )
}

#[tokio::test]
async fn a_socket_carries_messages_both_ways() {
    let (b, host) = bridge_of(echo_app());
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/ws/open?path=/ws&page=p1&protocols=chat",
            "",
        ))
        .await;
    let open: Value = serde_json::from_slice(r.body()).unwrap_or_else(|_| panic!("{}", body(&r)));
    assert_eq!(
        (&open["t"], &open["protocol"]),
        (&"open".into(), &"chat".into())
    );
    let id = open["id"].as_str().unwrap();

    let big = "x".repeat(64 * 1024);
    let lines = format!(
        "{}\n{}\n{}\n",
        serde_json::json!({"t": "text", "d": "hi"}),
        serde_json::json!({"t": "binary", "d": "AAEC"}),
        serde_json::json!({"t": "text", "d": big}),
    );
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            &format!("/_laravel-pack/ws/send?id={id}"),
            &lines,
        ))
        .await;
    assert_eq!(r.status(), StatusCode::NO_CONTENT, "{}", body(&r));
    let got = deliveries(&host, 3).await;
    assert_eq!((&got[0]["t"], &got[0]["d"]), (&"text".into(), &"hi".into()));
    assert_eq!(
        (&got[1]["t"], &got[1]["d"]),
        (&"binary".into(), &"AAEC".into())
    );
    assert_eq!(
        got[2]["d"].as_str().map(str::len),
        Some(big.len()),
        "a large message goes through"
    );

    let bye = format!("{}\n", serde_json::json!({"t": "text", "d": "bye"}));
    b.serve(fetch(
        &b,
        Method::POST,
        &format!("/_laravel-pack/ws/send?id={id}"),
        &bye,
    ))
    .await;
    let got = deliveries(&host, 4).await;
    assert_eq!(
        (&got[3]["t"], &got[3]["code"], &got[3]["reason"]),
        (&"close".into(), &4001.into(), &"done".into())
    );
}

#[tokio::test]
async fn the_page_leaving_closes_its_sockets() {
    let (b, host) = bridge_of(echo_app());
    b.serve(fetch(
        &b,
        Method::POST,
        "/_laravel-pack/ws/open?path=/ws&page=p1",
        "",
    ))
    .await;
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/page/leave?page=p1",
            "",
        ))
        .await;
    assert_eq!(r.status(), StatusCode::NO_CONTENT);
    let got = deliveries(&host, 1).await;
    assert_eq!(got[0]["t"], "close");
}

#[tokio::test]
async fn shutdown_ends_the_channels() {
    let (b, host) = bridge_of(echo_app());
    b.serve(fetch(
        &b,
        Method::POST,
        "/_laravel-pack/ws/open?path=/ws&page=p1",
        "",
    ))
    .await;
    tokio::time::timeout(Duration::from_secs(5), b.shutdown(Duration::from_secs(2)))
        .await
        .expect("shutdown ends");
    assert_eq!(deliveries(&host, 1).await[0]["t"], "close");
    assert!(b.channels.lock().unwrap().is_empty());
}

/// A WebSocket route that sends on a timer and never reads, so it never
/// answers a close frame.
fn deaf_app() -> Router {
    Router::new().route(
        "/ws",
        any(|ws: WebSocketUpgrade| async move {
            ws.on_upgrade(|mut socket| async move {
                loop {
                    if socket.send(WsMessage::Text("tick".into())).await.is_err() {
                        return;
                    }
                    tokio::time::sleep(Duration::from_millis(20)).await;
                }
            })
        }),
    )
}

#[tokio::test]
async fn closing_a_socket_does_not_wait_for_an_app_that_stopped_reading() {
    let (b, host) = bridge_of(deaf_app());
    let r = b
        .serve(fetch(
            &b,
            Method::POST,
            "/_laravel-pack/ws/open?path=/ws&page=p1",
            "",
        ))
        .await;
    assert_eq!(r.status(), StatusCode::OK, "{}", body(&r));
    deliveries(&host, 1).await;
    b.serve(fetch(
        &b,
        Method::POST,
        "/_laravel-pack/page/leave?page=p1",
        "",
    ))
    .await;
    let deadline = Instant::now() + Duration::from_secs(5);
    while !b.channels.lock().unwrap().is_empty() {
        assert!(Instant::now() < deadline, "the channel is still open");
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
    let closed = host
        .js
        .lock()
        .unwrap()
        .iter()
        .any(|js| js.contains(r#""t":"close""#));
    assert!(closed, "the page hears that the socket closed");
    tokio::time::timeout(Duration::from_secs(5), b.shutdown(Duration::from_secs(1)))
        .await
        .expect("shutdown ends");
}

#[tokio::test]
async fn shutdown_does_not_wait_for_an_app_that_stopped_reading() {
    let (b, _) = bridge_of(deaf_app());
    b.serve(fetch(
        &b,
        Method::POST,
        "/_laravel-pack/ws/open?path=/ws&page=p1",
        "",
    ))
    .await;
    tokio::time::timeout(Duration::from_secs(5), b.shutdown(Duration::from_secs(1)))
        .await
        .expect("shutdown ends");
}

#[tokio::test]
async fn a_close_code_out_of_range_is_sent_as_1000_and_no_code_is_1005() {
    let seen = Arc::new(Mutex::new(Vec::new()));
    let saw = Arc::clone(&seen);
    let app = Router::new().route(
        "/ws",
        any(move |ws: WebSocketUpgrade| {
            let saw = Arc::clone(&saw);
            async move {
                ws.on_upgrade(move |mut socket| async move {
                    while let Some(Ok(message)) = socket.recv().await {
                        if let WsMessage::Close(frame) = message {
                            saw.lock().unwrap().push(frame.map(|f| f.code));
                            return;
                        }
                    }
                })
            }
        }),
    );
    let (b, _) = bridge_of(app);
    for code in ["70000", "1001", "4000"] {
        let r = b
            .serve(fetch(
                &b,
                Method::POST,
                "/_laravel-pack/ws/open?path=/ws&page=p1",
                "",
            ))
            .await;
        let open: Value = serde_json::from_slice(r.body()).unwrap();
        let id = open["id"].as_str().unwrap();
        b.serve(fetch(
            &b,
            Method::POST,
            &format!("/_laravel-pack/ws/close?id={id}&code={code}"),
            "",
        ))
        .await;
    }
    let deadline = Instant::now() + Duration::from_secs(5);
    while seen.lock().unwrap().len() < 3 {
        assert!(
            Instant::now() < deadline,
            "the app got {:?}",
            seen.lock().unwrap()
        );
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
    let mut codes = seen.lock().unwrap().clone();
    codes.sort();
    assert_eq!(
        codes,
        [Some(1000), Some(1000), Some(4000)],
        "a page may send only 1000 and 3000 to 4999"
    );

    // The app closes with no code: the page gets 1005.
    let app = Router::new().route(
        "/ws",
        any(|ws: WebSocketUpgrade| async move {
            ws.on_upgrade(|mut socket| async move {
                let _ = socket.send(WsMessage::Close(None)).await;
            })
        }),
    );
    let (b, host) = bridge_of(app);
    b.serve(fetch(
        &b,
        Method::POST,
        "/_laravel-pack/ws/open?path=/ws&page=p1",
        "",
    ))
    .await;
    let got = deliveries(&host, 1).await;
    assert_eq!(
        (&got[0]["t"], &got[0]["code"]),
        (&"close".into(), &1005.into())
    );
}

/// An app whose body at /stream sends each chunk that the test sends, and
/// ends when the test drops its sender.
fn streaming_app() -> (Router, tokio::sync::mpsc::Sender<&'static str>) {
    let (send, receive) = tokio::sync::mpsc::channel::<&'static str>(8);
    let receive = Arc::new(tokio::sync::Mutex::new(Some(receive)));
    let app = Router::new().route(
        "/stream",
        get(move || {
            let receive = Arc::clone(&receive);
            async move {
                let receive = receive.lock().await.take().expect("one request");
                let chunks = futures_util::stream::unfold(receive, |mut receive| async move {
                    let chunk = receive.recv().await?;
                    Some((Ok::<_, std::io::Error>(Bytes::from(chunk)), receive))
                });
                (
                    [
                        (header::CONTENT_TYPE, "text/plain"),
                        (HeaderName::from_static("x-test"), "yes"),
                    ],
                    Body::from_stream(chunks),
                )
            }
        }),
    );
    (app, send)
}

/// A fetch of the page p1 that can take a body in lines.
fn streamed_fetch(b: &Bridge, target: &str) -> Request<Vec<u8>> {
    let mut r = fetch(b, Method::GET, target, "");
    r.headers_mut()
        .insert(STREAM_HEADER, HeaderValue::from_static("p1"));
    r
}

async fn serve_soon(b: &Arc<Bridge>, r: Request<Vec<u8>>) -> Response<Vec<u8>> {
    tokio::time::timeout(Duration::from_secs(5), b.serve(r))
        .await
        .expect("the bridge answers before the body ends")
}

#[tokio::test]
async fn a_body_that_is_not_whole_comes_in_lines() {
    let (app, send) = streaming_app();
    let (b, host) = bridge_of(app);
    send.send("a").await.unwrap();
    let r = serve_soon(&b, streamed_fetch(&b, "/stream")).await;
    let id = header_str(r.headers(), BODY_HEADER)
        .expect("the id of the rest")
        .to_owned();
    assert_eq!((r.status(), body(&r).as_str()), (StatusCode::OK, "a"));
    assert_eq!(header_str(r.headers(), "x-test"), Some("yes"));

    send.send("b").await.unwrap();
    drop(send);
    let lines = deliveries(&host, 2).await;
    assert_eq!(lines[0]["id"], id.as_str());
    assert_eq!(lines[0]["t"], "data");
    assert_eq!(
        STANDARD.decode(lines[0]["b"].as_str().unwrap()).unwrap(),
        b"b"
    );
    assert_eq!(
        (&lines[1]["t"], &lines[1]["code"]),
        (&json!("close"), &json!(1000))
    );
}

#[tokio::test]
async fn a_whole_body_arrives_whole() {
    let (b, _) = bridge_of(Router::new().route("/whole", get(|| async { "ab" })));
    let r = b.serve(streamed_fetch(&b, "/whole")).await;
    assert_eq!(body(&r), "ab");
    assert!(header_str(r.headers(), BODY_HEADER).is_none());
}

#[tokio::test]
async fn without_the_mark_a_streamed_body_arrives_whole() {
    let (app, send) = streaming_app();
    let (b, _) = bridge_of(app);
    send.send("a").await.unwrap();
    send.send("b").await.unwrap();
    drop(send);
    let r = b.serve(fetch(&b, Method::GET, "/stream", "")).await;
    assert_eq!(body(&r), "ab");
    assert!(header_str(r.headers(), BODY_HEADER).is_none());
}

#[tokio::test]
async fn the_app_does_not_see_the_stream_mark() {
    let seen = Arc::new(Mutex::new(None));
    let saw = Arc::clone(&seen);
    let app = Router::new().route(
        "/",
        get(move |r: AppRequest| async move {
            *saw.lock().unwrap() = Some(r.headers().contains_key(STREAM_HEADER));
        }),
    );
    let (b, _) = bridge_of(app);
    b.serve(streamed_fetch(&b, "/")).await;
    assert_eq!(*seen.lock().unwrap(), Some(false));
}

#[tokio::test]
async fn a_body_in_lines_ends_when_the_page_leaves_or_cancels() {
    for end in ["page/leave?page=p1", "body/close?code=1000&id="] {
        let (app, send) = streaming_app();
        let (b, host) = bridge_of(app);
        send.send("a").await.unwrap();
        let r = serve_soon(&b, streamed_fetch(&b, "/stream")).await;
        let mut target = format!("/_laravel-pack/{end}");
        if end.starts_with("body/") {
            target += header_str(r.headers(), BODY_HEADER).unwrap();
        }
        b.serve(fetch(&b, Method::POST, &target, "")).await;
        tokio::time::timeout(Duration::from_secs(5), send.closed())
            .await
            .unwrap_or_else(|_| panic!("{end}: the bridge still reads the app's body"));
        let lines = deliveries(&host, 1).await;
        assert_eq!(lines.last().unwrap()["t"], "close", "{end}");
    }
}

#[tokio::test]
async fn shutdown_does_not_wait_for_a_body_in_lines() {
    let (app, send) = streaming_app();
    let (b, _) = bridge_of(app);
    send.send("a").await.unwrap();
    serve_soon(&b, streamed_fetch(&b, "/stream")).await;
    tokio::time::timeout(Duration::from_secs(5), b.shutdown(Duration::from_secs(30)))
        .await
        .expect("shutdown ends before its timeout");
    drop(send);
}

#[tokio::test]
async fn a_streamed_body_with_a_length_arrives_whole() {
    const SIZE: usize = 1 << 20;
    let app = Router::new().route(
        "/file",
        get(|| async {
            let parts = futures_util::stream::unfold(0, |sent| async move {
                if sent == SIZE {
                    return None;
                }
                tokio::time::sleep(Duration::from_millis(1)).await;
                Some((
                    Ok::<_, std::io::Error>(Bytes::from(vec![b'x'; 64 << 10])),
                    sent + (64 << 10),
                ))
            });
            (
                [(header::CONTENT_LENGTH, SIZE.to_string())],
                Body::from_stream(parts),
            )
        }),
    );
    let (b, _) = bridge_of(app);
    let r = b.serve(streamed_fetch(&b, "/file")).await;
    assert!(
        header_str(r.headers(), BODY_HEADER).is_none(),
        "the body went in lines"
    );
    assert_eq!(r.body().len(), SIZE);
}
