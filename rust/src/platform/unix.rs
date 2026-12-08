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

#[cfg(feature = "desktop")]
pub(crate) use copies::{reach_open_copy, serve_copies};

/// The Unix socket of the first copy of the app, in its private data
/// directory. See `window::copies`.
#[cfg(feature = "desktop")]
mod copies {
    use std::io::{Read, Write};
    use std::os::unix::net::{UnixListener, UnixStream};
    use std::path::Path;
    use std::time::Duration;

    const SOCKET: &str = "storage/window.sock";

    /// How long one message may take.
    const TIMEOUT: Duration = Duration::from_secs(2);

    /// Listens on the socket, and calls handle with each message, of at most
    /// limit bytes and one more. The caller holds the lock, so a socket file
    /// that is there is left from a copy that ended.
    pub(crate) fn serve_copies(
        dir: &Path,
        limit: usize,
        handle: Box<dyn Fn(Vec<u8>) + Send>,
    ) -> std::io::Result<()> {
        let path = dir.join(SOCKET);
        let _ = std::fs::remove_file(&path);
        let listener = UnixListener::bind(&path)?;
        std::thread::spawn(move || {
            for stream in listener.incoming() {
                let Ok(stream) = stream else { continue };
                let _ = stream.set_read_timeout(Some(TIMEOUT));
                let mut message = Vec::new();
                if stream
                    .take(limit as u64 + 1)
                    .read_to_end(&mut message)
                    .is_ok()
                {
                    handle(message);
                }
            }
        });
        Ok(())
    }

    /// Sends message to the first copy.
    pub(crate) fn reach_open_copy(dir: &Path, message: &[u8]) -> std::io::Result<()> {
        let mut stream = UnixStream::connect(dir.join(SOCKET))?;
        stream.set_write_timeout(Some(TIMEOUT))?;
        stream.write_all(message)
    }
}
