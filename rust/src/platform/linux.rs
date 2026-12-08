//! Linux, and other Unix systems with a freedesktop.org desktop.

use std::path::PathBuf;

/// The user's config folder, as Go's `os.UserConfigDir` finds it.
pub(crate) fn config_dir() -> std::io::Result<PathBuf> {
    match std::env::var_os("XDG_CONFIG_HOME").map(PathBuf::from) {
        Some(dir) if dir.is_absolute() => Ok(dir),
        _ => std::env::var_os("HOME")
            .map(|home| PathBuf::from(home).join(".config"))
            .ok_or_else(|| {
                std::io::Error::other("HOME is not set, so the app has no data directory")
            }),
    }
}

#[cfg(feature = "desktop")]
pub(crate) use desktop::*;

#[cfg(feature = "desktop")]
mod desktop {
    use std::path::Path;

    use tao::event_loop::EventLoopBuilder;
    use tao::platform::unix::{EventLoopBuilderExtUnix, WindowExtUnix};
    use wry::{WebContext, WebView, WebViewBuilder, WebViewBuilderExtUnix};

    use crate::{Assets, Ports};

    /// WebKitGTK serves the custom scheme on this origin.
    pub(crate) const PAGE_ORIGIN: &str = "laravel-pack://localhost";
    /// The origin of the app's requests through the bridge.
    pub(crate) const APP_ORIGIN: &str = "http://localhost";

    /// Whether the bridge removes If-None-Match and If-Modified-Since. WebKitGTK takes a 304 from the custom scheme.
    pub(crate) const DROP_CONDITIONAL: bool = false;

    pub(crate) fn port(ports: &Ports) -> bool {
        ports.linux
    }

    /// Opens url in the end user's browser.
    pub(crate) fn open_browser(url: &str) -> std::io::Result<()> {
        crate::platform::spawn_detached(std::process::Command::new("xdg-open").arg(url))
    }

    /// Writes the desktop entry, so the Wayland compositor finds the icon of
    /// the window.
    pub(crate) fn prepare(assets: &Assets, _: &Path) {
        if let Err(error) = install_entry(assets) {
            eprintln!("laravel-pack: the app icon is not installed: {error}");
        }
    }

    /// The Wayland app ID must match the file name of the desktop entry, or
    /// the compositor shows no icon. GTK3 takes it from the program name, the
    /// binary's file name by default, so the program name must be the
    /// identifier. GTK reads it on init, so this sets it first.
    pub(crate) fn event_loop<T: 'static>(identifier: &str) -> EventLoopBuilder<T> {
        set_program_name(identifier);
        let mut builder = EventLoopBuilder::<T>::with_user_event();
        builder.with_app_id(identifier);
        builder
    }

    /// The user's data folder: XDG_DATA_HOME, or ~/.local/share.
    fn data_home() -> std::io::Result<std::path::PathBuf> {
        match std::env::var_os("XDG_DATA_HOME").map(std::path::PathBuf::from) {
            Some(dir) if dir.is_absolute() => Ok(dir),
            _ => std::env::var_os("HOME")
                .map(|home| Path::new(&home).join(".local").join("share"))
                .ok_or_else(|| std::io::Error::other("HOME is not set")),
        }
    }

    /// The web context of a port-mode window. Its folder is the one WebKit
    /// uses by default, the program name in the user's data folder, so the
    /// local storage stays where it was. With a folder, WebKit keeps its
    /// cookies in the file "cookies" there, the file that the Go runtime
    /// library uses too. With no folder, it keeps them in memory only, and
    /// the window loses the session of the app on each start.
    /// The folder is private: the cookie file holds the app's session.
    pub(crate) fn web_context(identifier: &str) -> Option<WebContext> {
        let folder = data_home().and_then(|home| {
            let folder = home.join(identifier);
            std::fs::create_dir_all(&folder)?;
            crate::platform::make_private(&folder)?;
            Ok(folder)
        });
        match folder {
            Ok(folder) => Some(WebContext::new(Some(folder))),
            Err(error) => {
                eprintln!("laravel-pack: the window keeps its cookies in memory only: {error}");
                None
            }
        }
    }

    /// The script at the start of each document of a port-mode window.
    /// WebKitGTK's own cookieStore resolves set() and stores nothing, so this
    /// cookieStore reads and writes document.cookie.
    pub(crate) const PORT_SCRIPT: &str = include_str!("../window/cookiestore.js");

    pub(crate) fn build_webview(
        builder: WebViewBuilder,
        window: &tao::window::Window,
    ) -> Result<WebView, Box<dyn std::error::Error>> {
        let vbox = window.default_vbox().ok_or("the window has no GTK box")?;
        Ok(builder.build_gtk(vbox)?)
    }

    /// Sets GLib's program name. GTK links GLib, so the crate calls it without a
    /// dependency of its own.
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

    /// Writes the desktop entry and the icon to the user's data folder, so the
    /// Wayland compositor finds the icon of the window. An OS package installs the
    /// entry for every user, so then it does nothing.
    fn install_entry(assets: &Assets) -> std::io::Result<()> {
        let data_dirs = std::env::var("XDG_DATA_DIRS")
            .unwrap_or_else(|_| "/usr/local/share:/usr/share".to_owned());
        let file = format!("{}.desktop", assets.identifier);
        if data_dirs
            .split(':')
            .any(|dir| Path::new(dir).join("applications").join(&file).exists())
        {
            return Ok(());
        }
        let data_home = data_home()?;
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
    pub(super) fn render_entry(assets: &Assets, exec: &str, icon: &str) -> String {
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
            if assets.deep_link.is_empty() {
                format!("Exec=\"{quoted}\"")
            } else {
                format!("Exec=\"{quoted}\" %u")
            },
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
        if !assets.deep_link.is_empty() {
            lines.push(format!("MimeType=x-scheme-handler/{};", assets.deep_link));
        }
        lines.join("\n") + "\n"
    }
}

#[cfg(all(test, feature = "desktop"))]
mod tests {
    use super::desktop::render_entry;
    use crate::{Assets, Links, Mode, Ports, Window};

    fn assets(deep_link: &'static str) -> Assets {
        Assets {
            name: "Notes",
            slug: "notes",
            identifier: "com.example.notes",
            description: "",
            mode: Mode::Desktop,
            env: &[],
            window: Window {
                title: "Notes",
                width: 800,
                height: 600,
                min_width: 0,
                min_height: 0,
                resizable: true,
                port: Ports {
                    linux: false,
                    macos: false,
                    windows: false,
                },
                external_links: Links::Browser,
            },
            deep_link,
            categories: &["Utility"],
            icon: &[],
            assets_dir: "public",
            embeds_assets: true,
            files: &[],
        }
    }

    #[test]
    fn the_entry_opens_the_deep_link_as_go_writes_it() {
        let entry = render_entry(&assets("notes"), "/opt/notes", "/icon.png");
        assert!(entry.contains("Exec=\"/opt/notes\" %u\n"), "{entry}");
        assert!(
            entry.contains("MimeType=x-scheme-handler/notes;\n"),
            "{entry}"
        );
        let entry = render_entry(&assets(""), "/opt/notes", "/icon.png");
        assert!(
            entry.contains("Exec=\"/opt/notes\"\n") && !entry.contains("MimeType"),
            "{entry}"
        );
    }
}
