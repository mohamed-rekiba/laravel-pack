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

#[cfg(feature = "desktop")]
pub(crate) use desktop::*;

#[cfg(feature = "desktop")]
mod desktop {
    use std::path::Path;

    use tao::event_loop::EventLoopBuilder;
    use wry::{WebView, WebViewBuilder};

    use crate::Assets;

    /// Sends the logs to daily files, because a Windows GUI program has no
    /// console.
    pub(crate) fn prepare(_: &Assets, dir: &Path) {
        let dotenv = crate::env::read(dir).unwrap_or_default();
        crate::env::set_default(&dotenv, "LOG_CHANNEL", "daily");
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
