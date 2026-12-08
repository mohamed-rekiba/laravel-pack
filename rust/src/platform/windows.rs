//! Windows.

use std::fs::OpenOptions;
use std::path::{Path, PathBuf};

/// The user's config folder, as Go's `os.UserConfigDir` finds it.
pub(crate) fn config_dir() -> std::io::Result<PathBuf> {
    std::env::var_os("APPDATA")
        .map(PathBuf::from)
        .ok_or_else(|| {
            std::io::Error::other("APPDATA is not set, so the app has no data directory")
        })
}

/// Windows has no file modes: the folder in the user's profile is private.
pub(crate) fn make_private(_: &Path) -> std::io::Result<()> {
    Ok(())
}

/// Windows has no file modes.
pub(crate) fn private_file(_: &mut OpenOptions) {}

/// Starts the app again, with no argument, and the value in the variable
/// name. Windows has no exec, so a new process starts and this one ends.
pub(crate) fn restart(name: &str, value: &str) -> std::process::ExitCode {
    let started = std::env::current_exe()
        .and_then(|exe| std::process::Command::new(exe).env(name, value).spawn());
    match started {
        Ok(_) => std::process::ExitCode::SUCCESS,
        Err(error) => {
            eprintln!("laravel-pack: the app did not start again: {error}");
            std::process::ExitCode::FAILURE
        }
    }
}

#[cfg(feature = "desktop")]
pub(crate) use desktop::*;

#[cfg(feature = "desktop")]
mod desktop {
    use std::path::Path;

    use tao::event_loop::EventLoopBuilder;
    use wry::{WebView, WebViewBuilder};

    use std::os::windows::process::CommandExt;
    use std::process::Command;

    /// CREATE_NO_WINDOW: a GUI program starts a console program with no
    /// console window.
    const NO_WINDOW: u32 = 0x0800_0000;

    use crate::{Assets, Ports};

    /// WebView2 serves the custom scheme on this origin, so the app origin is
    /// the page origin.
    pub(crate) const PAGE_ORIGIN: &str = "http://laravel-pack.localhost";
    pub(crate) const APP_ORIGIN: &str = "http://laravel-pack.localhost";

    /// Whether the bridge removes If-None-Match and If-Modified-Since. WebView2 hangs on a 304 from a custom scheme. With no conditional
    /// header, the app sends no 304.
    pub(crate) const DROP_CONDITIONAL: bool = true;

    pub(crate) fn port(ports: &Ports) -> bool {
        ports.windows
    }

    /// Opens url in the end user's browser. The bridge passes only http and
    /// https URLs, as one argument with no shell.
    pub(crate) fn open_browser(url: &str) -> std::io::Result<()> {
        crate::platform::spawn_detached(
            Command::new("rundll32.exe")
                .arg("url.dll,FileProtocolHandler")
                .arg(url)
                .creation_flags(NO_WINDOW),
        )
    }

    /// Sends the logs to daily files, because a Windows GUI program has no
    /// console, and registers the deep link scheme for the user.
    pub(crate) fn prepare(assets: &Assets, dir: &Path) {
        let dotenv = crate::env::read(dir).unwrap_or_default();
        crate::env::set_default(&dotenv, "LOG_CHANNEL", "daily");
        if !assets.deep_link.is_empty()
            && let Err(error) = register_scheme(assets.deep_link, assets.name)
        {
            eprintln!("laravel-pack: the deep link scheme is not registered: {error}");
        }
    }

    /// Makes Windows open this program for a URL of scheme, for the user. The
    /// app has no installer, so it writes the keys on each start, and a moved
    /// .exe stays registered.
    fn register_scheme(scheme: &str, name: &str) -> std::io::Result<()> {
        let exe = std::env::current_exe()?;
        let root = format!(r"HKCU\Software\Classes\{scheme}");
        let command = format!(r"{root}\shell\open\command");
        let label = format!("URL:{name}");
        let open = format!("\"{}\" \"%1\"", exe.display());
        let keys: [&[&str]; 3] = [
            &["add", &root, "/ve", "/d", &label, "/f"],
            &["add", &root, "/v", "URL Protocol", "/d", "", "/f"],
            &["add", &command, "/ve", "/d", &open, "/f"],
        ];
        for args in keys {
            let status = Command::new("reg.exe")
                .args(args)
                .creation_flags(NO_WINDOW)
                .status()?;
            if !status.success() {
                return Err(std::io::Error::other(format!(
                    "reg.exe {args:?} failed: {status}"
                )));
            }
        }
        Ok(())
    }

    /// The file in the data directory that holds the name of the first
    /// copy's pipe. The name is random, so no other program can take it
    /// first. The pipe's default access list lets only this user, the
    /// administrators, and the system write to it.
    const PIPE_FILE: &str = "storage/window.pipe";

    /// How long one message may take.
    const TIMEOUT: std::time::Duration = std::time::Duration::from_secs(2);

    /// Listens on a named pipe, and calls handle with each message, of at
    /// most limit bytes and one more. See `window::copies`.
    pub(crate) fn serve_copies(
        dir: &Path,
        limit: usize,
        handle: Box<dyn Fn(Vec<u8>) + Send>,
    ) -> std::io::Result<()> {
        use tokio::io::AsyncReadExt;
        use tokio::net::windows::named_pipe::ServerOptions;

        let name = format!(r"\\.\pipe\laravel-pack-{:032x}", rand::random::<u128>());
        let runtime = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()?;
        let pipe = name.clone();
        let create = move |first: bool| {
            ServerOptions::new()
                .first_pipe_instance(first)
                .reject_remote_clients(true)
                .access_outbound(false)
                .create(&pipe)
        };
        let first = {
            let _runtime = runtime.enter();
            create(true)?
        };
        std::fs::write(dir.join(PIPE_FILE), &name)?;
        std::thread::spawn(move || {
            runtime.block_on(async move {
                let mut server = first;
                loop {
                    let connected = server.connect().await;
                    let next = match create(false) {
                        Ok(next) => next,
                        Err(error) => {
                            eprintln!("laravel-pack: a later copy cannot reach this copy: {error}");
                            return;
                        }
                    };
                    let mut client = std::mem::replace(&mut server, next);
                    if connected.is_err() {
                        continue;
                    }
                    let mut message = Vec::new();
                    let mut limited = (&mut client).take(limit as u64 + 1);
                    let read = limited.read_to_end(&mut message);
                    if let Ok(Ok(_)) = tokio::time::timeout(TIMEOUT, read).await {
                        handle(message);
                    }
                }
            });
        });
        Ok(())
    }

    /// Sends message to the first copy, on the pipe that its file names.
    pub(crate) fn reach_open_copy(dir: &Path, message: &[u8]) -> std::io::Result<()> {
        use std::io::Write;
        let name = std::fs::read_to_string(dir.join(PIPE_FILE))?;
        if !name.starts_with(r"\\.\pipe\laravel-pack-") {
            return Err(std::io::Error::other("the pipe file holds no pipe name"));
        }
        let mut pipe = std::fs::OpenOptions::new().write(true).open(name)?;
        pipe.write_all(message)
    }

    pub(crate) fn event_loop<T: 'static>(_: &str) -> EventLoopBuilder<T> {
        EventLoopBuilder::<T>::with_user_event()
    }

    /// The web context of a port-mode window: the default one. WebView2 keeps its cookies on disk, and its cookieStore works.
    pub(crate) fn web_context(_: &str) -> Option<wry::WebContext> {
        None
    }

    /// No script: wry adds no empty script.
    pub(crate) const PORT_SCRIPT: &str = "";

    pub(crate) fn build_webview(
        builder: WebViewBuilder,
        window: &tao::window::Window,
    ) -> Result<WebView, Box<dyn std::error::Error>> {
        Ok(builder.build(window)?)
    }
}
