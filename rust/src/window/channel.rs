//! A channel is one WebSocket or one event stream of a page, through the
//! bridge. The webview has neither on a custom scheme, so the shim replaces
//! them. See "Channels" in docs/window-protocol.md.
//!
//! wry takes a whole response, so each channel uses the message binding: the
//! open request gets the open line alone, and each later line goes to the page
//! with a call into it.

use std::net::SocketAddr;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, AtomicU16, Ordering};
use std::time::Duration;

use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use futures_util::stream::SplitSink;
use futures_util::{SinkExt, StreamExt};
use laravel::axum::body::{BodyDataStream, Bytes};
use laravel::axum::http::header;
use laravel::axum::http::{Method, Request, Response, StatusCode};
use serde_json::{Value, json};
use tokio::io::DuplexStream;
use tokio::sync::Notify;
use tokio_tungstenite::WebSocketStream;
use tokio_tungstenite::tungstenite::Message;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::protocol::CloseFrame;
use tokio_tungstenite::tungstenite::protocol::frame::coding::CloseCode;

use super::bridge::{Bridge, Query, call_page, empty, header_str, json, set, signalled, text};

/// Ends a channel with a WebSocket close code and a reason.
type End = Arc<dyn Fn(u16, String) + Send + Sync>;

/// What the bridge keeps of an open channel.
pub(crate) struct Channel {
    page: String,
    end: End,
    /// None for an event stream.
    socket: Option<Arc<Socket>>,
}

fn close_line(code: u16, reason: &str) -> Value {
    json!({"t": "close", "code": code, "reason": reason})
}

pub(crate) async fn serve(
    bridge: &Arc<Bridge>,
    req: Request<Vec<u8>>,
    rest: &str,
) -> Response<Vec<u8>> {
    let query = Query::of(&req);
    match rest {
        "ws/open" => open_socket(bridge, &req).await,
        "events/open" => open_events(bridge, &req).await,
        "ws/send" => send_socket(bridge, &req).await,
        "ws/close" | "events/close" | "body/close" => {
            if let Some(end) = channel_end(bridge, query.get("id")) {
                // The page may send 1000, or a code from 3000 to 4999, as in
                // a browser.
                let code = query
                    .get("code")
                    .parse::<u16>()
                    .ok()
                    .filter(|code| *code == 1000 || (3000..=4999).contains(code))
                    .unwrap_or(1000);
                end(code, query.get("reason").to_owned());
            }
            empty(StatusCode::NO_CONTENT)
        }
        "page/leave" => {
            let page = query.get("page");
            let ends: Vec<End> = lock(bridge)
                .values()
                .filter(|c| c.page == page)
                .map(|c| Arc::clone(&c.end))
                .collect();
            for end in ends {
                end(1001, String::new());
            }
            empty(StatusCode::NO_CONTENT)
        }
        _ => text(StatusCode::NOT_FOUND, "not found"),
    }
}

fn lock(bridge: &Bridge) -> std::sync::MutexGuard<'_, std::collections::HashMap<String, Channel>> {
    bridge.channels.lock().unwrap_or_else(|e| e.into_inner())
}

fn channel_end(bridge: &Bridge, id: &str) -> Option<End> {
    lock(bridge).get(id).map(|c| Arc::clone(&c.end))
}

/// Registers a channel, answers the open line, and runs the channel. Each
/// line that run sends goes to the page with a call into it.
fn start<F, Fut>(
    bridge: &Arc<Bridge>,
    page: String,
    end: End,
    socket: Option<Arc<Socket>>,
    mut open: Value,
    run: F,
) -> Response<Vec<u8>>
where
    F: FnOnce(Sender) -> Fut + Send + 'static,
    Fut: Future<Output = ()> + Send + 'static,
{
    let id = run_channel(bridge, page, end, socket, run);
    open["id"] = Value::String(id);
    json(&open)
}

/// Registers a channel and runs it, until run returns or the app stops. It
/// returns the channel's id.
fn run_channel<F, Fut>(
    bridge: &Arc<Bridge>,
    page: String,
    end: End,
    socket: Option<Arc<Socket>>,
    run: F,
) -> String
where
    F: FnOnce(Sender) -> Fut + Send + 'static,
    Fut: Future<Output = ()> + Send + 'static,
{
    let id = bridge.next_id();
    lock(bridge).insert(
        id.clone(),
        Channel {
            page,
            end: Arc::clone(&end),
            socket,
        },
    );
    let sender = Sender {
        bridge: Arc::clone(bridge),
        id: id.clone(),
    };
    let channel_id = id.clone();
    let bridge = Arc::clone(bridge);
    tokio::spawn(async move {
        let _running = bridge.running();
        let mut run = std::pin::pin!(run(sender));
        tokio::select! {
            () = &mut run => {}
            () = signalled(&bridge.stopping) => {
                end(1001, String::new());
                run.await;
            }
        }
        lock(&bridge).remove(&id);
    });
    channel_id
}

/// Sends the lines of one channel to the page.
pub(crate) struct Sender {
    bridge: Arc<Bridge>,
    id: String,
}

impl Sender {
    fn send(&self, line: &Value) {
        let id = Value::String(self.id.clone());
        self.bridge.host.exec(call_page(
            &self.bridge.hook,
            "deliver",
            &format!("{id},{line}"),
        ));
    }
}

/// A WebSocket between the bridge and the app, over an in-memory pipe.
struct Socket {
    sink: tokio::sync::Mutex<SplitSink<WebSocketStream<DuplexStream>, Message>>,
    closed: AtomicBool,
    /// Wakes the reader when the bridge closes the socket: an app that no
    /// longer reads never answers the close frame.
    ended: Notify,
}

impl Socket {
    /// Sends a close frame with code and reason, once, and ends the pipe.
    /// 1005 and 1006 are never sent: they mean no code, and no close frame.
    /// It does not wait more than a second for an app that no longer reads.
    async fn close(&self, code: u16, reason: String) {
        if self.closed.swap(true, Ordering::SeqCst) {
            return;
        }
        self.ended.notify_one();
        let _ = tokio::time::timeout(Duration::from_secs(1), async {
            let mut sink = self.sink.lock().await;
            if code != 1005 && code != 1006 {
                let frame = CloseFrame {
                    code: CloseCode::from(code),
                    reason: reason.into(),
                };
                let _ = sink.send(Message::Close(Some(frame))).await;
            }
            let _ = sink.close().await;
        })
        .await;
    }
}

/// A listener that gives the app's server one connection: the pipe of a
/// WebSocket.
struct OneConn(Option<DuplexStream>);

impl laravel::axum::serve::Listener for OneConn {
    type Io = DuplexStream;
    type Addr = SocketAddr;

    async fn accept(&mut self) -> (Self::Io, Self::Addr) {
        match self.0.take() {
            Some(io) => (io, SocketAddr::from(([127, 0, 0, 1], 0))),
            None => std::future::pending().await,
        }
    }

    fn local_addr(&self) -> std::io::Result<Self::Addr> {
        Ok(SocketAddr::from(([127, 0, 0, 1], 0)))
    }
}

async fn open_socket(bridge: &Arc<Bridge>, req: &Request<Vec<u8>>) -> Response<Vec<u8>> {
    let query = Query::of(req);
    let Some(target) = bridge.internal(query.get("path")) else {
        return text(StatusCode::BAD_REQUEST, "bad path");
    };

    // The app gets the upgrade over a pipe, through axum's server, so the
    // upgrade works as it does on a socket.
    let (client, server) = tokio::io::duplex(64 * 1024);
    let app = bridge.app_router();
    let served = tokio::spawn(async move {
        let _ = laravel::axum::serve(OneConn(Some(server)), app).await;
    });

    let host = url::Url::parse(&bridge.opt.app_origin)
        .ok()
        .and_then(|u| u.host_str().map(str::to_owned))
        .unwrap_or_else(|| "localhost".to_owned());
    let Ok(mut request) = format!("ws://{host}{}", target.request_uri()).into_client_request()
    else {
        served.abort();
        return text(StatusCode::BAD_REQUEST, "bad path");
    };
    let headers = request.headers_mut();
    set(headers, header::ORIGIN, &bridge.opt.app_origin);
    let cookies = bridge.jar.header(target.path());
    if !cookies.is_empty() {
        set(headers, header::COOKIE, &cookies);
    }
    let protocols = query.get("protocols");
    if !protocols.is_empty() {
        set(headers, header::SEC_WEBSOCKET_PROTOCOL, protocols);
    }
    let (ws, answer) = match tokio_tungstenite::client_async(request, client).await {
        Ok(opened) => opened,
        Err(error) => {
            served.abort();
            return text(StatusCode::BAD_GATEWAY, &error.to_string());
        }
    };
    let protocol = answer
        .headers()
        .get(header::SEC_WEBSOCKET_PROTOCOL)
        .and_then(|v| v.to_str().ok())
        .unwrap_or_default()
        .to_owned();

    let (sink, mut stream) = ws.split();
    let socket = Arc::new(Socket {
        sink: tokio::sync::Mutex::new(sink),
        closed: AtomicBool::new(false),
        ended: Notify::new(),
    });
    let closing = Arc::clone(&socket);
    let end: End = Arc::new(move |code, reason| {
        let socket = Arc::clone(&closing);
        tokio::spawn(async move { socket.close(code, reason).await });
    });
    let running = Arc::clone(&socket);
    start(
        bridge,
        query.get("page").to_owned(),
        end,
        Some(socket),
        json!({"t": "open", "protocol": protocol}),
        move |out| async move {
            loop {
                let next = tokio::select! {
                    next = stream.next() => next,
                    () = running.ended.notified() => {
                        out.send(&close_line(1006, ""));
                        break;
                    }
                };
                let line = match next {
                    Some(Ok(Message::Text(data))) => json!({"t": "text", "d": data.as_str()}),
                    Some(Ok(Message::Binary(data))) => {
                        json!({"t": "binary", "d": STANDARD.encode(&data)})
                    }
                    Some(Ok(Message::Ping(_) | Message::Pong(_) | Message::Frame(_))) => continue,
                    Some(Ok(Message::Close(frame))) => {
                        // Answer the app's close frame with its code.
                        let (code, reason) = frame.map_or((1005, String::new()), |f| {
                            (u16::from(f.code), f.reason.to_string())
                        });
                        out.send(&close_line(code, &reason));
                        running.close(code, String::new()).await;
                        break;
                    }
                    Some(Err(_)) | None => {
                        out.send(&close_line(1006, ""));
                        break;
                    }
                };
                out.send(&line);
            }
            running.close(1000, String::new()).await;
            served.abort();
        },
    )
}

/// Sends the page's messages, JSON lines in the body, to the app. The answer
/// says that the bridge has them, so the shim lowers bufferedAmount.
async fn send_socket(bridge: &Arc<Bridge>, req: &Request<Vec<u8>>) -> Response<Vec<u8>> {
    let socket = {
        let channels = lock(bridge);
        match channels.get(Query::of(req).get("id")) {
            None => return text(StatusCode::GONE, "no such socket"),
            Some(Channel { socket: None, .. }) => {
                return text(StatusCode::BAD_REQUEST, "not a socket");
            }
            Some(Channel {
                socket: Some(socket),
                ..
            }) => Arc::clone(socket),
        }
    };
    for line in req
        .body()
        .split(|b| *b == b'\n')
        .filter(|line| !line.is_empty())
    {
        let Ok(message) = serde_json::from_slice::<Value>(line) else {
            return text(StatusCode::BAD_REQUEST, "a line is not JSON");
        };
        let data = message["d"].as_str().unwrap_or_default();
        let frame = if message["t"] == "binary" {
            match STANDARD.decode(data) {
                Ok(bytes) => Message::binary(bytes),
                Err(error) => return text(StatusCode::BAD_REQUEST, &error.to_string()),
            }
        } else {
            Message::text(data)
        };
        if let Err(error) = socket.sink.lock().await.send(frame).await {
            return text(StatusCode::GONE, &error.to_string());
        }
    }
    empty(StatusCode::NO_CONTENT)
}

/// Runs an event stream of the app as a channel, because the webview would
/// give the page the stream only when it ends.
async fn open_events(bridge: &Arc<Bridge>, req: &Request<Vec<u8>>) -> Response<Vec<u8>> {
    let query = Query::of(req);
    let Some(target) = bridge.internal(query.get("path")) else {
        return text(StatusCode::BAD_REQUEST, "bad path");
    };
    let mut request = bridge.request(
        req.headers(),
        Method::GET,
        &target.request_uri(),
        Bytes::new(),
        true,
    );
    let headers = request.headers_mut();
    set(headers, header::ACCEPT, "text/event-stream");
    set(headers, header::CACHE_CONTROL, "no-cache");
    let last = query.get("lastId");
    if !last.is_empty() {
        set(
            headers,
            laravel::axum::http::HeaderName::from_static("last-event-id"),
            last,
        );
    }

    let response = bridge.call(request).await;
    let (mut parts, body) = response.into_parts();
    bridge.store_cookies(&mut parts.headers, target.path());
    let kind = header_str(&parts.headers, header::CONTENT_TYPE).unwrap_or_default();
    if parts.status != StatusCode::OK || !kind.starts_with("text/event-stream") {
        // EventSource fails, and does not try again.
        let message = format!(
            "the app answered {} with no event stream",
            parts.status.as_u16()
        );
        return text(StatusCode::BAD_GATEWAY, &message);
    }

    let ended = Arc::new((AtomicBool::new(false), Notify::new()));
    let ending = Arc::clone(&ended);
    let end: End = Arc::new(move |_, _| {
        ending.0.store(true, Ordering::SeqCst);
        ending.1.notify_one();
    });
    start(
        bridge,
        query.get("page").to_owned(),
        end,
        None,
        json!({"t": "open"}),
        move |out| async move {
            let mut chunks = body.into_data_stream();
            let mut events = Events::default();
            loop {
                if ended.0.load(Ordering::SeqCst) {
                    return;
                }
                let next = tokio::select! {
                    next = chunks.next() => next,
                    () = ended.1.notified() => return,
                };
                match next {
                    Some(Ok(chunk)) => events.read(&chunk, &out),
                    Some(Err(_)) | None => break,
                }
            }
            // The app ended the stream: EventSource tries again.
            out.send(&close_line(1000, ""));
        },
    )
}

/// Reads an event stream and sends each event as a line.
#[derive(Default)]
struct Events {
    partial: Vec<u8>,
    data: Option<Vec<String>>,
    name: String,
    id: String,
}

impl Events {
    fn read(&mut self, chunk: &[u8], out: &Sender) {
        self.partial.extend_from_slice(chunk);
        while let Some(at) = self.partial.iter().position(|b| *b == b'\n') {
            let mut line: Vec<u8> = self.partial.drain(..=at).collect();
            line.pop();
            if line.last() == Some(&b'\r') {
                line.pop();
            }
            if let Some(event) = self.line(&String::from_utf8_lossy(&line)) {
                out.send(&event);
            }
        }
    }

    /// Takes one line of the stream, and returns the line for the page that
    /// it ends, if any.
    fn line(&mut self, line: &str) -> Option<Value> {
        if line.is_empty() {
            let data = self.data.take();
            let name = std::mem::take(&mut self.name);
            return data.map(|data| json!({"t": "event", "d": data.join("\n"), "event": name, "lastId": self.id}));
        }
        let (field, value) = line.split_once(':').unwrap_or((line, ""));
        let value = value.strip_prefix(' ').unwrap_or(value);
        match field {
            "data" => self.data.get_or_insert_default().push(value.to_owned()),
            "event" => value.clone_into(&mut self.name),
            "id" => value.clone_into(&mut self.id),
            "retry" if value.parse::<u64>().is_ok() => {
                return Some(json!({"t": "retry", "d": value}));
            }
            _ => {}
        }
        None
    }
}

/// Sends the rest of a body that is not whole to the page, in lines: each
/// chunk as {"t":"data","b":<base64>}, and the end as a close line. See "A
/// body in lines" in docs/window-protocol.md. It returns the channel's id.
pub(crate) fn body_lines(bridge: &Arc<Bridge>, page: String, mut chunks: BodyDataStream) -> String {
    // The close code of a channel that ended before the body, or 0.
    let ended = Arc::new((AtomicU16::new(0), Notify::new()));
    let ending = Arc::clone(&ended);
    let end: End = Arc::new(move |code, _| {
        let _ = ending
            .0
            .compare_exchange(0, code, Ordering::SeqCst, Ordering::SeqCst);
        ending.1.notify_one();
    });
    run_channel(bridge, page, end, None, move |out| async move {
        loop {
            let code = ended.0.load(Ordering::SeqCst);
            if code != 0 {
                out.send(&close_line(code, ""));
                return;
            }
            let next = tokio::select! {
                next = chunks.next() => next,
                () = ended.1.notified() => continue,
            };
            match next {
                Some(Ok(chunk)) => out.send(&json!({"t": "data", "b": STANDARD.encode(&chunk)})),
                Some(Err(_)) => {
                    out.send(&close_line(1006, ""));
                    return;
                }
                None => {
                    out.send(&close_line(1000, ""));
                    return;
                }
            }
        }
    })
}
