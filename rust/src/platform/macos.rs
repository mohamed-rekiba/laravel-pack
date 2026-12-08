//! macOS.

use std::path::PathBuf;

/// The user's config folder, as Go's `os.UserConfigDir` finds it.
pub(crate) fn config_dir() -> std::io::Result<PathBuf> {
    std::env::var_os("HOME")
        .map(|home| {
            PathBuf::from(home)
                .join("Library")
                .join("Application Support")
        })
        .ok_or_else(|| std::io::Error::other("HOME is not set, so the app has no data directory"))
}

#[cfg(feature = "desktop")]
pub(crate) use desktop::*;

#[cfg(feature = "desktop")]
mod desktop {
    use std::path::Path;

    use tao::event_loop::EventLoopBuilder;
    use wry::{WebView, WebViewBuilder};

    use crate::{Assets, Ports};

    /// WKWebView serves the custom scheme on this origin.
    pub(crate) const PAGE_ORIGIN: &str = "laravel-pack://localhost";
    /// The origin of the app's requests through the bridge.
    pub(crate) const APP_ORIGIN: &str = "http://localhost";

    /// Whether the bridge removes If-None-Match and If-Modified-Since. WKWebView takes a 304 from the custom scheme.
    pub(crate) const DROP_CONDITIONAL: bool = false;

    pub(crate) fn port(ports: &Ports) -> bool {
        ports.macos
    }

    /// Opens url in the end user's browser.
    pub(crate) fn open_browser(url: &str) -> std::io::Result<()> {
        crate::platform::spawn_detached(std::process::Command::new("open").arg(url))
    }

    /// Nothing to prepare: the app bundle holds the icon, and its Info.plist
    /// registers the deep link scheme.
    pub(crate) fn prepare(_: &Assets, _: &Path) {}

    pub(crate) fn event_loop<T: 'static>(_: &str) -> EventLoopBuilder<T> {
        EventLoopBuilder::<T>::with_user_event()
    }

    /// The web context of a port-mode window: the default one. WKWebView keeps its cookies on disk, and its cookieStore works.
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
