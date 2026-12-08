//! Desktop mode: the app in a native window. The window reaches the app on a
//! port of 127.0.0.1, or with no port through the bridge. The config picks one
//! for each OS, and [`run`] picks it once.

mod bridge;
mod channel;
mod host;
mod inject;
mod jar;
mod noport;
mod port;

use std::path::Path;
use std::process::ExitCode;

use laravel::foundation::ApplicationBuilder;
use tao::dpi::LogicalSize;
use tao::event_loop::EventLoopWindowTarget;
use tao::window::WindowBuilder;

use crate::{Assets, platform};

/// start is the path in the app that the window opens on, such as the path of
/// a deep link.
pub(crate) fn run<F>(configure: F, assets: Assets, dir: &Path, start: String) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    if platform::port(&assets.window.port) {
        port::run(configure, assets, dir)
    } else {
        noport::run(configure, assets, dir, start)
    }
}

/// Builds a window by the config, with no webview yet.
fn build_window<T: 'static>(
    target: &EventLoopWindowTarget<T>,
    assets: &Assets,
) -> Result<tao::window::Window, tao::error::OsError> {
    let w = assets.window;
    let mut builder = WindowBuilder::new()
        .with_title(w.title)
        .with_inner_size(LogicalSize::new(w.width, w.height))
        .with_resizable(w.resizable);
    if w.min_width > 0 || w.min_height > 0 {
        builder = builder.with_min_inner_size(LogicalSize::new(w.min_width, w.min_height));
    }
    builder.build(target)
}
