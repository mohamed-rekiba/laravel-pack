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
mod platform;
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
    /// Whether the window reaches the app on a port of 127.0.0.1, for each
    /// desktop OS. With no port, the window loads a custom scheme, and a
    /// bridge in the process hands each request to the app. See
    /// docs/window-protocol.md.
    pub port: Ports,
    /// Where a link to another site opens, in the window with no port.
    pub external_links: Links,
}

/// A value for each desktop OS. The OS that runs the app picks its own.
#[derive(Clone, Copy, Debug)]
pub struct Ports {
    pub linux: bool,
    pub macos: bool,
    pub windows: bool,
}

/// Where a link to another site opens.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Links {
    /// In the end user's browser. The window stays on the app.
    Browser,
    /// In the window.
    Window,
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
    /// The URL scheme of the app's deep links, such as `notes`, or "" for
    /// none.
    pub deep_link: &'static str,
    /// The Linux desktop entry categories.
    pub categories: &'static [&'static str],
    /// The app icon, a square PNG, or empty for a server with none.
    pub icon: &'static [u8],
    /// The assets folder, `assets.dir` of the config, such as `public`.
    pub assets_dir: &'static str,
    /// Whether `files` holds the assets folder. Else the folder is next to
    /// the binary, or where `LARAVEL_PACK_ASSETS` says.
    pub embeds_assets: bool,
    /// Each embedded file, with its path from the root of the app, such as
    /// `public/build/manifest.json`.
    pub files: &'static [(&'static str, &'static [u8])],
}

/// Runs the app, in place of `app::configure().run()`.
///
/// It writes the embedded files to the data directory, applies the env
/// defaults, and in a desktop app keeps `APP_KEY` in the keychain. Then it runs
/// the app as `run()` does: a console command when the process has arguments,
/// and else the server, or in a desktop app the server and the window.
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
    if !desktop || !opens_window(&assets) {
        return configure().run();
    }
    // Laravel would read a deep link argument as the name of a command. So
    // the app starts again with no argument, and the path in START_PATH.
    if let Some(link) = std::env::args().nth(1) {
        let path = deep_link_path(assets.deep_link, &link).unwrap_or_else(|| "/".to_owned());
        return platform::restart(START_PATH, &path);
    }
    let start = take_start_path();
    desktop_run(configure, assets, &dir, start)
}

/// The variable that carries the start path of a deep link to the app's
/// second start.
const START_PATH: &str = "LARAVEL_PACK_START_PATH";

/// The start path that the first start of the app passed, if any. It removes
/// the variable, so the app does not see it.
fn take_start_path() -> Option<String> {
    let path = std::env::var(START_PATH)
        .ok()
        .filter(|path| path.starts_with('/'));
    // SAFETY: `run` calls this before any thread of its own starts, as its
    // docs ask of the caller.
    unsafe { std::env::remove_var(START_PATH) };
    path
}

#[cfg(feature = "desktop")]
fn desktop_run<F>(configure: F, assets: Assets, dir: &Path, start: Option<String>) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    window::run(configure, assets, dir, start)
}

#[cfg(not(feature = "desktop"))]
fn desktop_run<F>(_: F, _: Assets, _: &Path, _: Option<String>) -> ExitCode
where
    F: FnOnce() -> ApplicationBuilder + Send + 'static,
{
    eprintln!(
        "laravel-pack: the config has a window block, but the app was built without the desktop feature: build it with laravel-pack build"
    );
    ExitCode::FAILURE
}

/// Whether the process opens the window: it has no argument, or only a deep
/// link of the app, which the OS passes when the end user opens one. Any other
/// argument runs a console command.
fn opens_window(assets: &Assets) -> bool {
    let mut args = std::env::args().skip(1);
    match (args.next(), args.next()) {
        (None, _) => true,
        (Some(link), None) => deep_link_path(assets.deep_link, &link).is_some(),
        _ => false,
    }
}

/// The path in the app of a URL of the deep link scheme, or None.
/// `notes://auth/callback?code=1` is `/auth/callback?code=1`.
pub(crate) fn deep_link_path(scheme: &str, link: &str) -> Option<String> {
    let (given, rest) = link.split_once(':')?;
    if scheme.is_empty() || !given.eq_ignore_ascii_case(scheme) {
        return None;
    }
    let rest = rest.trim_start_matches('/');
    let (path, query) = match rest.split_once('?') {
        Some((path, query)) => (path, Some(query)),
        None => (rest, None),
    };
    let path = path.split('#').next().unwrap_or_default();
    let mut out = format!("/{path}");
    if let Some(query) = query {
        out.push('?');
        out.push_str(query.split('#').next().unwrap_or_default());
    }
    Some(out)
}

/// Finds the data directory, writes the embedded files and the assets to it,
/// and sets the
/// env defaults and, in a desktop app, `APP_KEY`.
fn prepare(assets: &Assets, desktop: bool) -> std::io::Result<PathBuf> {
    // The folder of assets that the binary does not embed, found before a
    // desktop app enters its data directory.
    let folder = if assets.embeds_assets {
        None
    } else {
        Some(files::assets_folder(
            assets.assets_dir,
            std::env::var_os(files::ASSETS_ENV),
            &std::env::current_exe()?,
        )?)
    };
    let dir = data_dir(assets.slug, desktop)?;
    if desktop {
        enter(&dir)?;
    }
    files::write(&dir, assets.files)?;
    if let Some(folder) = folder {
        files::use_folder(&folder, &dir.join("public"))?;
    }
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

/// The data directory: `APP_BASE_PATH` when it is set. Else, in a desktop app,
/// the folder for the slug in the user's config folder, and for a server the
/// working directory. A desktop app may start from any folder, such as `/`
/// when a file manager opens it.
fn data_dir(slug: &str, desktop: bool) -> std::io::Result<PathBuf> {
    if let Some(dir) = std::env::var_os("APP_BASE_PATH").filter(|dir| !dir.is_empty()) {
        return std::path::absolute(dir);
    }
    if desktop {
        return Ok(platform::config_dir()?.join(slug));
    }
    std::env::current_dir()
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
        // An absolute path on each OS: `/srv/notes` has no drive on Windows.
        let want = std::env::temp_dir().join("notes");
        env::set("APP_BASE_PATH", &want);
        let dir = data_dir("notes", true).unwrap();
        // SAFETY: this test is the only one that reads APP_BASE_PATH.
        unsafe { std::env::remove_var("APP_BASE_PATH") };
        assert_eq!(dir, want);
    }

    #[test]
    fn a_deep_link_is_a_path_of_the_app() {
        for (link, want) in [
            (
                "notes://auth/callback?code=1",
                Some("/auth/callback?code=1"),
            ),
            ("NOTES://auth/callback", Some("/auth/callback")),
            ("notes:auth", Some("/auth")),
            ("notes:///settings", Some("/settings")),
            ("notes://", Some("/")),
            ("notes://a/b?x=1#top", Some("/a/b?x=1")),
            ("other://auth", None),
            ("migrate", None),
        ] {
            assert_eq!(deep_link_path("notes", link).as_deref(), want, "{link}");
        }
        assert_eq!(deep_link_path("", "notes://auth"), None);
    }
}
