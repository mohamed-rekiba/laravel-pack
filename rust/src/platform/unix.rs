//! File modes on Linux and macOS.

use std::fs::{OpenOptions, Permissions};
use std::os::unix::fs::{OpenOptionsExt, PermissionsExt};
use std::path::Path;

/// Gives `dir` mode 700, because it holds `.env` and the app's data.
pub(crate) fn make_private(dir: &Path) -> std::io::Result<()> {
    std::fs::set_permissions(dir, Permissions::from_mode(0o700))
}

/// Makes a file that `options` creates have mode 600.
pub(crate) fn private_file(options: &mut OpenOptions) {
    options.mode(0o600);
}

/// Starts the app again in this process, with no argument, and the value in
/// the variable name. It returns only when that fails.
pub(crate) fn restart(name: &str, value: &str) -> std::process::ExitCode {
    use std::os::unix::process::CommandExt;
    let error = match std::env::current_exe() {
        Ok(exe) => std::process::Command::new(exe).env(name, value).exec(),
        Err(error) => error,
    };
    eprintln!("laravel-pack: the app did not start again: {error}");
    std::process::ExitCode::FAILURE
}
