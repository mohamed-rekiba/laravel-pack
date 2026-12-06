//! Runs a Laravel for Rust app as one binary with its frontend inside, or as a
//! desktop app with a native window.
//!
//! The `laravel-pack` CLI sets up the app. It writes `src/laravelpack_gen.rs`,
//! which embeds the app's `public/` and `resources/views/` folders, and
//! changes `main` to call [`run`]:
//!
//! ```ignore
//! mod laravelpack_gen;
//!
//! fn main() -> std::process::ExitCode {
//!     laravel_pack::run(app::configure, laravelpack_gen::ASSETS)
//! }
//! ```

mod env;
mod files;
mod key;
#[cfg(feature = "desktop")]
mod launch;
#[cfg(feature = "desktop")]
mod window;

use std::path::{Path, PathBuf};
use std::process::ExitCode;

use laravel::foundation::ApplicationBuilder;

/// What the CLI builds: one binary that serves the app, or a desktop app.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Mode {
    Embed,
    Desktop,
}

/// The window of a desktop app.
#[derive(Clone, Copy, Debug)]
pub struct Window {
    pub title: &'static str,
    pub width: u32,
    pub height: u32,
    /// 0 sets no minimum.
    pub min_width: u32,
    pub min_height: u32,
    pub resizable: bool,
}

/// The config and the embedded files of the app. The CLI writes one in
/// `src/laravelpack_gen.rs`.
#[derive(Clone, Copy, Debug)]
pub struct Assets {
    pub name: &'static str,
    pub slug: &'static str,
    pub identifier: &'static str,
    pub description: &'static str,
    pub mode: Mode,
    /// The env defaults: each applies when neither the process environment
    /// nor `.env` in the data directory sets it.
    pub env: &'static [(&'static str, &'static str)],
    pub window: Window,
    /// The Linux desktop entry categories.
    pub categories: &'static [&'static str],
    /// The app icon, a square PNG.
    pub icon: &'static [u8],
    /// Each embedded file, with its path from the root of the app, such as
    /// `public/build/manifest.json`.
    pub files: &'static [(&'static str, &'static [u8])],
}

/// Runs the app, in place of `app::configure().run()`.
///
/// It writes the embedded files to the data directory, applies the env
/// defaults, and in desktop mode keeps `APP_KEY` in the keychain. Then it runs
/// the app as `run()` does: a console command when the process has arguments,
/// and else the server, or in desktop mode the server and the window.
///
/// It sets environment variables, so call it first in `main`, before any
/// thread starts.
pub fn run<F>(configure: F, assets: Assets) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    let desktop = assets.mode == Mode::Desktop;
    let dir = match prepare(&assets, desktop) {
        Ok(dir) => dir,
        Err(error) => {
            eprintln!("laravel-pack: {error}");
            return ExitCode::FAILURE;
        }
    };
    if !desktop || std::env::args_os().len() > 1 {
        return configure().run();
    }
    desktop_run(configure, assets, &dir)
}

#[cfg(feature = "desktop")]
fn desktop_run<F>(configure: F, assets: Assets, dir: &Path) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    window::run(configure, assets, dir)
}

#[cfg(not(feature = "desktop"))]
fn desktop_run<F>(_: F, _: Assets, _: &Path) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    eprintln!(
        "laravel-pack: the config is in desktop mode, but the app was built without the desktop feature: build it with laravel-pack build"
    );
    ExitCode::FAILURE
}

/// Finds the data directory, writes the embedded files to it, and sets the
/// env defaults and, in desktop mode, `APP_KEY`.
fn prepare(assets: &Assets, desktop: bool) -> std::io::Result<PathBuf> {
    let dir = data_dir(assets.slug, desktop)?;
    if desktop {
        enter(&dir)?;
    }
    files::write(&dir, assets.files)?;
    files::create_storage(&dir)?;

    let dotenv = env::read(&dir)?;
    for (name, value) in assets.env {
        env::set_default(&dotenv, name, value);
    }
    if desktop {
        key::ensure(&dir, assets.identifier, &dotenv)?;
    }
    Ok(dir)
}

/// The data directory: `APP_BASE_PATH` when it is set. Else, in desktop mode,
/// the folder for the slug in the user's config folder, and in embed mode the
/// working directory. A desktop app may start from any folder, such as `/`
/// when a file manager opens it.
fn data_dir(slug: &str, desktop: bool) -> std::io::Result<PathBuf> {
    if let Some(dir) = std::env::var_os("APP_BASE_PATH").filter(|dir| !dir.is_empty()) {
        return std::path::absolute(dir);
    }
    if desktop {
        return Ok(config_dir()?.join(slug));
    }
    std::env::current_dir()
}

/// The user's config folder, as Go's `os.UserConfigDir` finds it, so a Rust
/// app and a Go app use the same data directory.
fn config_dir() -> std::io::Result<PathBuf> {
    let missing = |name: &str| {
        std::io::Error::other(format!(
            "{name} is not set, so the app has no data directory"
        ))
    };
    if cfg!(windows) {
        return std::env::var_os("APPDATA")
            .map(PathBuf::from)
            .ok_or_else(|| missing("APPDATA"));
    }
    let home = std::env::var_os("HOME")
        .map(PathBuf::from)
        .ok_or_else(|| missing("HOME"));
    if cfg!(target_os = "macos") {
        return Ok(home?.join("Library").join("Application Support"));
    }
    match std::env::var_os("XDG_CONFIG_HOME").map(PathBuf::from) {
        Some(dir) if dir.is_absolute() => Ok(dir),
        _ => Ok(home?.join(".config")),
    }
}

/// Makes `dir` the app's root. Laravel reads `APP_BASE_PATH` from the process
/// environment only, because it loads `.env` later, from that root.
fn enter(dir: &Path) -> std::io::Result<()> {
    files::create_private_dir(dir)?;
    std::env::set_current_dir(dir)?;
    env::set("APP_BASE_PATH", dir);
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_data_directory_is_app_base_path_when_it_is_set() {
        env::set("APP_BASE_PATH", "/srv/notes");
        let dir = data_dir("notes", true).unwrap();
        // SAFETY: this test is the only one that reads APP_BASE_PATH.
        unsafe { std::env::remove_var("APP_BASE_PATH") };
        assert_eq!(dir, PathBuf::from("/srv/notes"));
    }
}
