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
