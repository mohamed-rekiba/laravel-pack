//! The window with no port: the window loads the custom scheme, and the bridge
//! hands each request to the app's router. See docs/window-protocol.md.
//!
//! The app runs on its own thread, as `run()` runs it. With no argument, Laravel
//! runs the `serve` command, and this module puts its own `serve` command in
//! place: it has ticks, so the app's ticks run while the window is open. The
//! command builds the bridge on the app's router, gives it to the event loop on
//! the main thread, and waits until the last window closes. Then it ends the
//! channels and gives the other requests the shutdown timeout, and Laravel runs
//! the ticks that run on shutdown.

use std::net::SocketAddr;
use std::path::{Path, PathBuf};
use std::process::ExitCode;
use std::sync::{Arc, Mutex, OnceLock};

use laravel::Application;
use laravel::axum::Extension;
use laravel::axum::extract::ConnectInfo;
use laravel::console::Console;
use laravel::foundation::ApplicationBuilder;
use tao::event::{Event, StartCause, WindowEvent};
use tao::event_loop::{ControlFlow, EventLoopProxy, EventLoopWindowTarget};
use tao::window::{Window, WindowId};
use tokio::runtime::Handle;
use tokio::sync::watch;
use wry::{NewWindowResponse, WebView, WebViewBuilder};

use super::bridge::{Bridge, Options, web};
use super::host::{Host, SaveFuture};
use super::jar::Jar;
use crate::{Assets, platform};

/// The name of the custom scheme.
const SCHEME: &str = "laravel-pack";

enum UserEvent {
    /// The app is up, with its bridge, on its async runtime.
    Ready(Arc<Bridge>, Handle),
    /// Run a script in each window.
    Exec(String),
    /// Open a new window on a path.
    OpenWindow(String),
    /// Load a path in the main window: a deep link.
    Load(String),
    /// A window went to a URL of the app origin: load its path there.
    Navigate(WindowId, String),
    /// The app stopped, with its exit code.
    Stopped(ExitCode),
}

/// What the `serve` command needs from the event loop. The command runs on
/// the app's thread, and Laravel makes it, so it finds these here.
struct Started {
    proxy: Mutex<EventLoopProxy<UserEvent>>,
    closed: watch::Receiver<bool>,
    assets: Assets,
    dir: PathBuf,
}

static STARTED: OnceLock<Started> = OnceLock::new();

/// Shows the app in a window with no port. start is the path that the first
/// window loads. Closing the last window stops the app. When the app stops on
/// its own, the process ends with its exit code.
pub(crate) fn run<F>(configure: F, assets: Assets, dir: &Path, start: String) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    // Laravel answers only the host of APP_URL.
    crate::env::set("APP_URL", platform::APP_ORIGIN);
    platform::prepare(&assets, dir);

    let event_loop = platform::event_loop::<UserEvent>(assets.identifier).build();
    let proxy = event_loop.create_proxy();
    let (closed, closed_receiver) = watch::channel(false);
    let _ = STARTED.set(Started {
        proxy: Mutex::new(proxy.clone()),
        closed: closed_receiver,
        assets,
        dir: dir.to_owned(),
    });

    let dir = dir.to_owned();
    let mut configure = Some(configure);
    let mut lock = None;
    let mut start = Some(start);
    let mut ready: Option<(Arc<Bridge>, Handle)> = None;
    // Each open window, the main window first.
    let mut windows: Vec<(Window, WebView)> = Vec::new();
    event_loop.run(move |event, target, control_flow| {
        *control_flow = ControlFlow::Wait;
        let open =
            |windows: &mut Vec<(Window, WebView)>, ready: &(Arc<Bridge>, Handle), path: &str| {
                match open_window(target, &assets, ready, &proxy, path) {
                    Ok(window) => windows.push(window),
                    Err(error) => eprintln!("laravel-pack: the window did not open: {error}"),
                }
            };
        match event {
            // On Linux, GTK sends Init only to the first copy of the app. A
            // second copy forwards its start to the first one, and tao ends it
            // before the loop runs.
            Event::NewEvents(StartCause::Init) => {
                if let Some((window, _)) = windows.first() {
                    window.set_focus();
                    return;
                }
                // The app is up, and its first window is not open yet.
                if lock.is_some() {
                    return;
                }
                // One copy of the app at a time: two would write the same
                // cookie file.
                match one_copy(&dir) {
                    Ok(file) => lock = Some(file),
                    Err(error) => {
                        eprintln!("laravel-pack: the app is open already: {error}");
                        std::process::exit(0);
                    }
                }
                if let Some(configure) = configure.take() {
                    start_app(configure, proxy.clone());
                }
            }
            // macOS gives a deep link as an event, also the one that starts
            // the app.
            Event::Opened { urls } => {
                for url in urls {
                    if let Some(path) = crate::deep_link_path(assets.deep_link, url.as_str()) {
                        let _ = proxy.send_event(UserEvent::Load(path));
                    }
                }
            }
            Event::UserEvent(UserEvent::Ready(bridge, handle)) => {
                let up = (bridge, handle);
                if let Some(path) = start.take() {
                    open(&mut windows, &up, &path);
                }
                ready = Some(up);
            }
            Event::UserEvent(UserEvent::OpenWindow(path)) => {
                if let Some(ready) = &ready {
                    open(&mut windows, ready, &path);
                }
            }
            Event::UserEvent(UserEvent::Load(path)) => match (&ready, windows.first()) {
                (None, _) => start = Some(path),
                (Some(ready), None) => open(&mut windows, ready, &path),
                (Some(_), Some((window, webview))) => {
                    let _ = webview.load_url(&format!("{}{path}", platform::PAGE_ORIGIN));
                    window.set_minimized(false);
                    window.set_visible(true);
                    window.set_focus();
                }
            },
            Event::UserEvent(UserEvent::Navigate(id, path)) => {
                if let Some((_, webview)) = windows.iter().find(|(window, _)| window.id() == id) {
                    let _ = webview.load_url(&format!("{}{path}", platform::PAGE_ORIGIN));
                }
            }
            Event::UserEvent(UserEvent::Exec(js)) => {
                for (_, webview) in &windows {
                    let _ = webview.evaluate_script(&js);
                }
            }
            Event::UserEvent(UserEvent::Stopped(code)) => {
                drop(lock.take());
                std::process::exit(if code == ExitCode::SUCCESS { 0 } else { 1 });
            }
            Event::WindowEvent {
                window_id,
                event: WindowEvent::CloseRequested,
                ..
            } => {
                windows.retain(|(window, _)| window.id() != window_id);
                if windows.is_empty() {
                    // The app stops cleanly, then sends Stopped.
                    closed.send_replace(true);
                }
            }
            _ => {}
        }
    })
}

/// Takes the lock of the app's data directory, which ends with the process.
fn one_copy(dir: &Path) -> std::io::Result<std::fs::File> {
    let file = std::fs::OpenOptions::new()
        .create(true)
        .truncate(false)
        .write(true)
        .open(dir.join("storage").join("window.lock"))?;
    file.try_lock().map_err(std::io::Error::other)?;
    Ok(file)
}

/// Runs the app on its own thread, with the window's `serve` command.
fn start_app<F>(configure: F, proxy: EventLoopProxy<UserEvent>)
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    std::thread::spawn(move || {
        let code = configure()
            .with_commands(|commands, _| {
                commands.add::<serve>();
            })
            .run();
        let _ = proxy.send_event(UserEvent::Stopped(code));
    });
}

/// Show the app in its window.
#[laravel::console::command("serve", with_ticks)]
async fn serve(app: &Application, console: &mut Console) -> laravel::Result<u8> {
    let Some(started) = STARTED.get() else {
        return Err(laravel::Error::msg(
            "the window runs only when the app starts as a desktop app",
        ));
    };
    // The app's handlers may read the address of the client, as on a server.
    let client = SocketAddr::from(([127, 0, 0, 1], 0));
    let router = app
        .clone()
        .into_router()
        .layer(Extension(ConnectInfo(client)));

    // The cookie file is encrypted with the app's key, which laravel-pack
    // keeps in the keychain of the system.
    let sealing = app.encrypter().ok().cloned();
    let opening = sealing.clone();
    let jar = Jar::open(
        started.dir.join("storage").join("window-cookies"),
        move |s| match &sealing {
            Some(encrypter) => encrypter.encrypt_string(s).map_err(|e| e.to_string()),
            None => Err("the app has no key".to_owned()),
        },
        move |s| match &opening {
            Some(encrypter) => encrypter.decrypt_string(s).map_err(|e| e.to_string()),
            None => Err("the app has no key".to_owned()),
        },
    );
    // The app may stop with no clean shutdown, such as on Ctrl+C. The jar
    // still saves.
    let _save = SaveOnDrop(Arc::clone(&jar));

    let proxy = started
        .proxy
        .lock()
        .unwrap_or_else(|e| e.into_inner())
        .clone();
    let host = Arc::new(WryHost {
        proxy: Mutex::new(proxy.clone()),
    });
    let bridge = Bridge::new(
        router,
        jar,
        host,
        Options {
            app_origin: platform::APP_ORIGIN.to_owned(),
            page_origin: platform::PAGE_ORIGIN.to_owned(),
            drop_conditional: platform::DROP_CONDITIONAL,
            external_links: started.assets.window.external_links,
        },
    );
    let _ = proxy.send_event(UserEvent::Ready(Arc::clone(&bridge), Handle::current()));

    // The last window closes, or Ctrl+C or SIGTERM stops the app. Either way
    // the app stops cleanly, and then the process ends.
    let signal = console.shutdown();
    let mut closed = started.closed.clone();
    tokio::select! {
        _ = closed.wait_for(|closed| *closed) => {}
        () = signal => {}
    }
    bridge.shutdown(*app.config().server.shutdown_timeout).await;
    Ok(0)
}

struct SaveOnDrop(Arc<Jar>);

impl Drop for SaveOnDrop {
    fn drop(&mut self) {
        self.0.close();
    }
}

/// Opens a window on path, with a webview that serves the custom scheme
/// through the bridge.
fn open_window(
    target: &EventLoopWindowTarget<UserEvent>,
    assets: &Assets,
    (bridge, handle): &(Arc<Bridge>, Handle),
    proxy: &EventLoopProxy<UserEvent>,
    path: &str,
) -> Result<(Window, WebView), Box<dyn std::error::Error>> {
    let window = super::build_window(target, assets)?;
    let id = window.id();

    let (bridge, handle) = (Arc::clone(bridge), handle.clone());
    let serve = move |_: wry::WebViewId<'_>, request, responder: wry::RequestAsyncResponder| {
        let bridge = Arc::clone(&bridge);
        handle.spawn(async move { responder.respond(bridge.serve(request).await) });
    };
    // A script that sets location to a URL of the app origin leaves the
    // custom scheme: load its path on the page origin.
    let navigate = {
        let proxy = proxy.clone();
        move |url: String| match app_path(&url) {
            Some(path) => {
                let _ = proxy.send_event(UserEvent::Navigate(id, path));
                false
            }
            None => true,
        }
    };
    // A new window that the shim did not catch, such as from a link with
    // target=_blank.
    let new_window = {
        let proxy = proxy.clone();
        move |url: String, _| {
            if let Some(path) = app_path(&url).or_else(|| page_path(&url)) {
                let _ = proxy.send_event(UserEvent::OpenWindow(path));
            } else if web(&url)
                && let Err(error) = platform::open_browser(&url)
            {
                eprintln!("laravel-pack: open {url}: {error}");
            }
            NewWindowResponse::Deny
        }
    };
    let builder = WebViewBuilder::new()
        .with_asynchronous_custom_protocol(SCHEME.to_owned(), serve)
        .with_navigation_handler(navigate)
        .with_new_window_req_handler(new_window)
        .with_url(format!("{}{path}", platform::PAGE_ORIGIN));
    let webview = platform::build_webview(builder, &window)?;
    Ok((window, webview))
}

/// The path of a URL of the app origin, when the app origin is not the page
/// origin.
fn app_path(url: &str) -> Option<String> {
    if platform::APP_ORIGIN == platform::PAGE_ORIGIN {
        return None;
    }
    path_after(url, platform::APP_ORIGIN)
}

fn page_path(url: &str) -> Option<String> {
    path_after(url, platform::PAGE_ORIGIN)
}

fn path_after(url: &str, origin: &str) -> Option<String> {
    let rest = url
        .get(..origin.len())
        .filter(|start| start.eq_ignore_ascii_case(origin))
        .map(|_| &url[origin.len()..])?;
    match rest.chars().next() {
        None => Some("/".to_owned()),
        Some('/' | '?' | '#') if !rest.starts_with('/') => Some(format!("/{rest}")),
        Some('/') => Some(rest.to_owned()),
        _ => None,
    }
}

/// The host of the Rust runtime library: wry. A webview runs scripts only on
/// the main thread, so each call goes through the event loop, in order.
struct WryHost {
    proxy: Mutex<EventLoopProxy<UserEvent>>,
}

impl WryHost {
    fn send(&self, event: UserEvent) {
        let _ = self
            .proxy
            .lock()
            .unwrap_or_else(|e| e.into_inner())
            .send_event(event);
    }
}

impl Host for WryHost {
    fn exec(&self, js: String) {
        self.send(UserEvent::Exec(js));
    }

    fn open_window(&self, path: String) {
        self.send(UserEvent::OpenWindow(path));
    }

    fn open_browser(&self, url: String) {
        if let Err(error) = platform::open_browser(&url) {
            eprintln!("laravel-pack: open {url}: {error}");
        }
    }

    fn save_file(&self, name: String) -> SaveFuture {
        Box::pin(async move {
            rfd::AsyncFileDialog::new()
                .set_file_name(name)
                .save_file()
                .await
                .map(|file| file.path().to_owned())
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_url_of_an_origin_is_a_path() {
        let origin = "laravel-pack://localhost";
        for (url, want) in [
            ("laravel-pack://localhost", Some("/")),
            ("laravel-pack://localhost/notes?x=1", Some("/notes?x=1")),
            ("LARAVEL-PACK://LOCALHOST/a", Some("/a")),
            ("laravel-pack://localhost?x=1", Some("/?x=1")),
            ("laravel-pack://localhost.example.com/", None),
            ("https://example.com/", None),
        ] {
            assert_eq!(path_after(url, origin).as_deref(), want, "{url}");
        }
    }
}
