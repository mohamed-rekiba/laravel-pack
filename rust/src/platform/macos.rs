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

    use crate::Assets;

    /// Nothing to prepare: the app bundle holds the icon.
    pub(crate) fn prepare(_: &Assets, _: &Path) {}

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
