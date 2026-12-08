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
        if !assets.deep_link.is_empty() {
            if let Err(error) = register_scheme(assets.deep_link, assets.name) {
                eprintln!("laravel-pack: the deep link scheme is not registered: {error}");
            }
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

    pub(crate) fn event_loop<T: 'static>(_: &str) -> EventLoopBuilder<T> {
        EventLoopBuilder::<T>::with_user_event()
    }

    pub(crate) fn build_webview(
        builder: WebViewBuilder,
        window: &tao::window::Window,
    ) -> Result<WebView, Box<dyn std::error::Error>> {
        Ok(builder.build(window)?)
    }
}
