//! Desktop mode: the app's server on a free port of 127.0.0.1, and a native
//! window on it.

use std::io::{Read, Write};
use std::net::{TcpListener, TcpStream};
use std::path::Path;
use std::process::ExitCode;
use std::time::{Duration, Instant};

use laravel::foundation::ApplicationBuilder;
use tao::dpi::LogicalSize;
use tao::event::{Event, StartCause, WindowEvent};
use tao::event_loop::{ControlFlow, EventLoopBuilder, EventLoopProxy, EventLoopWindowTarget};
use tao::window::WindowBuilder;
use wry::WebViewBuilder;

use crate::{Assets, launch};

/// How long the window waits for the server to answer on `/up`.
const START_TIMEOUT: Duration = Duration::from_secs(60);

enum UserEvent {
    /// The server answers on `/up`.
    Ready,
    /// The server did not answer on `/up` in START_TIMEOUT.
    NotUp,
    /// The server stopped, with its exit code.
    Stopped(ExitCode),
}

/// Serves the app on a free port and opens the window on it. Closing the
/// window ends the process. When the server stops on its own, the process
/// ends with the server's exit code.
pub(crate) fn run<F>(configure: F, assets: Assets, dir: &Path) -> ExitCode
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
    // A Windows GUI program has no console, so stderr logs go nowhere.
    if cfg!(windows) {
        let dotenv = crate::env::read(dir).unwrap_or_default();
        crate::env::set_default(&dotenv, "LOG_CHANNEL", "daily");
    }
    #[cfg(target_os = "linux")]
    if let Err(error) = install_entry(&assets) {
        eprintln!("laravel-pack: the app icon is not installed: {error}");
    }

    let secret = launch::new_secret();
    let mut builder = EventLoopBuilder::<UserEvent>::with_user_event();
    #[cfg(target_os = "linux")]
    {
        // The Wayland app ID must match the file name of the desktop entry,
        // or the compositor shows no icon. GTK3 takes it from the program
        // name, the binary's file name by default, so the program name must
        // be the identifier. GTK reads it on init, so set it first.
        set_program_name(assets.identifier);
        use tao::platform::unix::EventLoopBuilderExtUnix;
        builder.with_app_id(assets.identifier);
    }
    let event_loop = builder.build();

    // The window opens on the first Init event. On Linux, GTK sends Init only
    // to the first copy of the app. A second copy forwards its start to the
    // first one over D-Bus, and tao ends it before the loop runs. A window
    // opened before the loop would crash the second copy in GTK.
    let open = format!("{url}{}", launch::open_path(secret));
    let proxy = event_loop.create_proxy();
    let mut configure = Some(configure);
    let mut opened: Option<(tao::window::Window, wry::WebView)> = None;
    event_loop.run(move |event, target, control_flow| {
        *control_flow = ControlFlow::Wait;
        match event {
            Event::NewEvents(StartCause::Init) => {
                if let Some((window, _)) = &opened {
                    // The end user started the app again: show the open window.
                    window.set_focus();
                    return;
                }
                if let Some(configure) = configure.take() {
                    start(configure, proxy.clone(), port, secret);
                }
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

/// Sets GLib's program name. GTK links GLib, so the crate calls it without a
/// dependency of its own.
#[cfg(target_os = "linux")]
fn set_program_name(name: &str) {
    unsafe extern "C" {
        fn g_set_prgname(prgname: *const std::ffi::c_char);
    }
    let Ok(name) = std::ffi::CString::new(name) else {
        return;
    };
    // SAFETY: name is a valid C string for the call, and GLib copies it.
    unsafe { g_set_prgname(name.as_ptr()) };
}

/// Opens the window and its empty webview. The webview lives as long as the
/// window, so the caller keeps both.
fn open_window(
    target: &EventLoopWindowTarget<UserEvent>,
    assets: &Assets,
) -> Result<(tao::window::Window, wry::WebView), Box<dyn std::error::Error>> {
    let w = assets.window;
    let mut builder = WindowBuilder::new()
        .with_title(w.title)
        .with_inner_size(LogicalSize::new(w.width, w.height))
        .with_resizable(w.resizable);
    if w.min_width > 0 || w.min_height > 0 {
        builder = builder.with_min_inner_size(LogicalSize::new(w.min_width, w.min_height));
    }
    let window = builder.build(target)?;
    let webview = WebViewBuilder::new();

    #[cfg(not(target_os = "linux"))]
    let webview = webview.build(&window)?;
    #[cfg(target_os = "linux")]
    let webview = {
        use tao::platform::unix::WindowExtUnix;
        use wry::WebViewBuilderExtUnix;
        let vbox = window.default_vbox().ok_or("the window has no GTK box")?;
        webview.build_gtk(vbox)?
    };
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

/// Writes the desktop entry and the icon to the user's data folder, so the
/// Wayland compositor finds the icon of the window. An OS package installs the
/// entry for every user, so then it does nothing.
#[cfg(target_os = "linux")]
fn install_entry(assets: &Assets) -> std::io::Result<()> {
    let data_dirs =
        std::env::var("XDG_DATA_DIRS").unwrap_or_else(|_| "/usr/local/share:/usr/share".to_owned());
    let file = format!("{}.desktop", assets.identifier);
    if data_dirs
        .split(':')
        .any(|dir| Path::new(dir).join("applications").join(&file).exists())
    {
        return Ok(());
    }
    let data_home = match std::env::var_os("XDG_DATA_HOME").map(std::path::PathBuf::from) {
        Some(dir) if dir.is_absolute() => dir,
        _ => std::env::var_os("HOME")
            .map(|home| Path::new(&home).join(".local").join("share"))
            .ok_or_else(|| std::io::Error::other("HOME is not set"))?,
    };
    let icon = data_home
        .join("icons/hicolor/512x512/apps")
        .join(format!("{}.png", assets.identifier));
    std::fs::create_dir_all(icon.parent().unwrap_or(Path::new(".")))?;
    std::fs::write(&icon, assets.icon)?;
    let exec = std::env::current_exe()?;
    let entry = render_entry(assets, &exec.to_string_lossy(), &icon.to_string_lossy());
    let applications = data_home.join("applications");
    std::fs::create_dir_all(&applications)?;
    std::fs::write(applications.join(file), entry)
}

/// The desktop entry, in the same form as the Go runtime library writes.
#[cfg(target_os = "linux")]
fn render_entry(assets: &Assets, exec: &str, icon: &str) -> String {
    let quoted = exec
        .replace('\\', "\\\\")
        .replace('"', "\\\"")
        .replace('`', "\\`")
        .replace('$', "\\$")
        .replace('%', "%%");
    let mut lines = vec![
        "[Desktop Entry]".to_owned(),
        "Type=Application".to_owned(),
        format!("Name={}", assets.name),
        format!("Exec=\"{quoted}\""),
        format!("Icon={icon}"),
        format!("StartupWMClass={}", assets.identifier),
        "Terminal=false".to_owned(),
    ];
    if !assets.description.is_empty() {
        lines.push(format!("Comment={}", assets.description));
    }
    if !assets.categories.is_empty() {
        lines.push(format!("Categories={};", assets.categories.join(";")));
    }
    lines.join("\n") + "\n"
}
