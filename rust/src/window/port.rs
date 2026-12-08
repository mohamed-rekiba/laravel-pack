//! Desktop mode: the app's server on a free port of 127.0.0.1, and a native
//! window on it.

use std::io::{Read, Write};
use std::net::{TcpListener, TcpStream};
use std::path::Path;
use std::process::ExitCode;
use std::time::{Duration, Instant};

use laravel::foundation::ApplicationBuilder;
use tao::event::{Event, StartCause, WindowEvent};
use tao::event_loop::{ControlFlow, EventLoopProxy, EventLoopWindowTarget};
use wry::WebViewBuilder;

use crate::{Assets, launch, platform};

/// How long the window waits for the server to answer on `/up`.
const START_TIMEOUT: Duration = Duration::from_secs(60);

enum UserEvent {
    /// The server answers on `/up`.
    Ready,
    /// The server did not answer on `/up` in START_TIMEOUT.
    NotUp,
    /// The server stopped, with its exit code.
    Stopped(ExitCode),
    /// Load a path in the window: a deep link.
    Load(String),
    /// Show the window: the end user started the app again.
    Focus,
}

/// Serves the app on a free port and opens the window on it, on path. Closing the window ends the process. When the server stops on its
/// own, the process ends with the server's exit code.
pub(crate) fn run<F>(
    configure: F,
    assets: Assets,
    dir: &Path,
    path: String,
    lock: std::fs::File,
) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    let port = match TcpListener::bind("127.0.0.1:0").and_then(|listener| listener.local_addr()) {
        Ok(address) => address.port(),
        Err(error) => {
            eprintln!("laravel-pack: no free port: {error}");
            return ExitCode::FAILURE;
        }
    };
    let url = format!("http://127.0.0.1:{port}");
    crate::env::set("SERVER_HOST", "127.0.0.1");
    crate::env::set("SERVER_PORT", port.to_string());
    // Laravel answers only the host in APP_URL in production.
    crate::env::set("APP_URL", &url);
    platform::prepare(&assets, dir);

    let secret = launch::new_secret();
    let event_loop = platform::event_loop::<UserEvent>(assets.identifier).build();

    let proxy = event_loop.create_proxy();
    let later = proxy.clone();
    if let Err(error) = super::copies::listen(dir, move |start| {
        let _ = later.send_event(match start {
            super::copies::Start::Focus => UserEvent::Focus,
            super::copies::Start::Load(path) => UserEvent::Load(path),
        });
    }) {
        eprintln!("laravel-pack: a later copy of the app cannot reach this one: {error}");
    }

    // The window opens on the first Init event. A later copy of the app ends
    // before it builds its event loop, so Init comes once. On Linux, GTK sends
    // Init again to the first copy when a later copy gets past that, such as
    // in a race.
    let _lock = lock;
    let mut configure = Some(configure);
    let mut opened: Option<(tao::window::Window, wry::WebView)> = None;
    // The path to load when the server is up, until it is.
    let mut waiting = Some(path);
    event_loop.run(move |event, target, control_flow| {
        *control_flow = ControlFlow::Wait;
        match event {
            Event::NewEvents(StartCause::Init) => {
                let Some(configure) = configure.take() else {
                    let _ = proxy.send_event(UserEvent::Focus);
                    return;
                };
                start(configure, proxy.clone(), port, secret);
                // The window opens at once, and loads the app when the server
                // is up.
                match open_window(target, &assets) {
                    Ok(window) => opened = Some(window),
                    Err(error) => {
                        eprintln!("laravel-pack: the window did not open: {error}");
                        std::process::exit(1);
                    }
                }
            }
            Event::UserEvent(UserEvent::Ready) => {
                let Some((_, webview)) = &opened else { return };
                let path = waiting.take().unwrap_or_else(|| "/".to_owned());
                let open = format!("{url}{}", launch::open_path(secret, &path));
                if let Err(error) = webview.load_url(&open) {
                    eprintln!("laravel-pack: the window did not load the app: {error}");
                    std::process::exit(1);
                }
            }
            Event::UserEvent(UserEvent::NotUp) => {
                eprintln!(
                    "laravel-pack: the server did not answer on /up in {} seconds",
                    START_TIMEOUT.as_secs()
                );
                std::process::exit(1);
            }
            Event::UserEvent(UserEvent::Stopped(code)) => {
                std::process::exit(if code == ExitCode::SUCCESS { 0 } else { 1 });
            }
            Event::UserEvent(UserEvent::Load(path)) => {
                if waiting.is_some() {
                    waiting = Some(path);
                } else if let Some((window, webview)) = &opened {
                    let _ = webview.load_url(&format!("{url}{path}"));
                    super::show(window);
                }
            }
            Event::UserEvent(UserEvent::Focus) => {
                if let Some((window, _)) = &opened {
                    super::show(window);
                }
            }
            Event::WindowEvent {
                event: WindowEvent::CloseRequested,
                ..
            } => {
                *control_flow = ControlFlow::Exit;
            }
            _ => {}
        }
    })
}

/// Starts the server on port, and a thread that tells the event loop when the
/// server answers on `/up`.
fn start<F>(configure: F, proxy: EventLoopProxy<UserEvent>, port: u16, secret: &'static str)
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    let stopped = proxy.clone();
    std::thread::spawn(move || {
        let code = configure()
            .with_middleware(|middleware, _| {
                middleware.prepend(launch::check);
            })
            .run();
        let _ = stopped.send_event(UserEvent::Stopped(code));
    });
    let up = format!("127.0.0.1:{port}");
    std::thread::spawn(move || {
        let event = if wait_until_up(&up, secret) {
            UserEvent::Ready
        } else {
            UserEvent::NotUp
        };
        let _ = proxy.send_event(event);
    });
}

/// Opens the window and its empty webview. The webview lives as long as the
/// window, so the caller keeps both.
fn open_window(
    target: &EventLoopWindowTarget<UserEvent>,
    assets: &Assets,
) -> Result<(tao::window::Window, wry::WebView), Box<dyn std::error::Error>> {
    let window = super::build_window(target, assets)?;
    let webview = platform::build_webview(WebViewBuilder::new(), &window)?;
    Ok((window, webview))
}

/// Waits until the server answers 200 on `/up`, for at most START_TIMEOUT.
/// It sends the secret, so the check works whether or not the app answers
/// `/up` before its middleware.
fn wait_until_up(address: &str, secret: &str) -> bool {
    let deadline = Instant::now() + START_TIMEOUT;
    while Instant::now() < deadline {
        if let Ok(mut stream) = TcpStream::connect(address) {
            let request = format!(
                "GET /up HTTP/1.1\r\nHost: {address}\r\n{}: {secret}\r\nConnection: close\r\n\r\n",
                launch::HEADER
            );
            let mut head = [0; 12];
            if stream.write_all(request.as_bytes()).is_ok()
                && stream.read_exact(&mut head).is_ok()
                && head.ends_with(b" 200")
            {
                return true;
            }
        }
        std::thread::sleep(Duration::from_millis(100));
    }
    false
}
