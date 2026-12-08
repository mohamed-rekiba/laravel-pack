//! A desktop app: the app in a native window. The window reaches the app on a
//! port of 127.0.0.1, or with no port through the bridge. The config picks one
//! for each OS, and [`run`] picks it once.

mod bridge;
mod channel;
mod copies;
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
/// a deep link, or None for `/`. When the app is open already, this process
/// hands start to the open copy and ends.
pub(crate) fn run<F>(configure: F, assets: Assets, dir: &Path, start: Option<String>) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    // One copy of the app at a time: two would write the same cookie file.
    let lock = match copies::claim(dir, start.as_deref()) {
        Ok(copies::Copy::First(lock)) => lock,
        Ok(copies::Copy::Later) => return ExitCode::SUCCESS,
        Err(error) => {
            eprintln!("laravel-pack: {error}");
            return ExitCode::FAILURE;
        }
    };
    let start = start.unwrap_or_else(|| "/".to_owned());
    if platform::port(&assets.window.port) {
        port::run(configure, assets, dir, start, lock)
    } else {
        noport::run(configure, assets, dir, start, lock)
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

/// Shows a window in front, also when it is minimized.
fn show(window: &tao::window::Window) {
    window.set_minimized(false);
    window.set_visible(true);
    window.set_focus();
}
