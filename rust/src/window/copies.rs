//! One copy of the app at a time. The first copy takes the lock of its data
//! directory and listens for the copies that start after it. A later copy
//! sends its start path to the first copy, which shows its window and loads
//! the path, and then the later copy ends. So a deep link reaches the open
//! app. The OS module carries the message: a Unix socket in the data
//! directory, or a named pipe on Windows.

use std::fs::File;
use std::io;
use std::path::Path;
use std::time::{Duration, Instant};

use crate::platform;

/// The longest message: a start path.
const LIMIT: usize = 8 * 1024;

/// How long a later copy tries to reach the first copy, which may still be
/// starting.
const REACH_TIMEOUT: Duration = Duration::from_secs(2);

/// What a later copy asks of the first copy.
#[derive(Debug, PartialEq)]
pub(crate) enum Start {
    /// Show the window.
    Focus,
    /// Show the window, and load this path of the app in it.
    Load(String),
}

/// Which copy of the app this process is.
pub(crate) enum Copy {
    /// The first copy, with the lock, which ends with the process.
    First(File),
    /// A later copy: the first copy took its start.
    Later,
}

/// Takes the lock, or, when another copy holds it, sends start to that copy.
/// start is the path of a deep link, or None for a plain start.
pub(crate) fn claim(dir: &Path, start: Option<&str>) -> io::Result<Copy> {
    let file = std::fs::OpenOptions::new()
        .create(true)
        .truncate(false)
        .write(true)
        .open(dir.join("storage").join("window.lock"))?;
    match file.try_lock() {
        Ok(()) => return Ok(Copy::First(file)),
        Err(std::fs::TryLockError::WouldBlock) => {}
        Err(std::fs::TryLockError::Error(error)) => return Err(error),
    }
    let message = start.unwrap_or_default().as_bytes();
    let deadline = Instant::now() + REACH_TIMEOUT;
    loop {
        match platform::reach_open_copy(dir, message) {
            Ok(()) => return Ok(Copy::Later),
            Err(error) if Instant::now() >= deadline => {
                return Err(io::Error::other(format!(
                    "the app is open already, and did not take the start: {error}"
                )));
            }
            Err(_) => std::thread::sleep(Duration::from_millis(100)),
        }
    }
}

/// Calls on with the start of each later copy. The first copy calls it once,
/// with the lock.
pub(crate) fn listen(dir: &Path, on: impl Fn(Start) + Send + 'static) -> io::Result<()> {
    platform::serve_copies(
        dir,
        LIMIT,
        Box::new(move |message: Vec<u8>| {
            if let Some(start) = decode(&message) {
                on(start);
            }
        }),
    )
}

/// The start in a message: empty for a plain start, else a path of the app.
fn decode(message: &[u8]) -> Option<Start> {
    if message.len() > LIMIT {
        return None;
    }
    let text = std::str::from_utf8(message).ok()?;
    if text.is_empty() {
        return Some(Start::Focus);
    }
    let path = text.starts_with('/')
        && !text.starts_with("//")
        && !text.starts_with("/\\")
        && !text.contains(['\r', '\n']);
    path.then(|| Start::Load(text.to_owned()))
}

#[cfg(test)]
mod tests {
    use std::sync::mpsc;

    use super::*;

    #[test]
    fn a_message_is_empty_or_a_path_of_the_app() {
        assert_eq!(decode(b""), Some(Start::Focus));
        assert_eq!(
            decode(b"/auth/callback?code=1"),
            Some(Start::Load("/auth/callback?code=1".to_owned()))
        );
        for message in [
            &b"https://example.com/"[..],
            b"//example.com/",
            b"/\\example.com",
            b"/a\nb",
            b"\xff",
        ] {
            assert_eq!(decode(message), None, "{message:?}");
        }
        assert_eq!(decode(format!("/{}", "a".repeat(LIMIT)).as_bytes()), None);
    }

    #[test]
    fn a_later_copy_passes_its_start_to_the_first_copy() {
        let dir = std::env::temp_dir().join(format!("laravel-pack-copies-{}", std::process::id()));
        std::fs::create_dir_all(dir.join("storage")).unwrap();

        let Copy::First(_lock) = claim(&dir, None).unwrap() else {
            panic!("the first claim takes the lock");
        };
        let (sent, received) = mpsc::channel();
        listen(&dir, move |start| {
            let _ = sent.send(start);
        })
        .unwrap();

        assert!(matches!(
            claim(&dir, Some("/auth/callback?code=1")).unwrap(),
            Copy::Later
        ));
        assert_eq!(
            received.recv_timeout(Duration::from_secs(5)).unwrap(),
            Start::Load("/auth/callback?code=1".to_owned())
        );
        assert!(matches!(claim(&dir, None).unwrap(), Copy::Later));
        assert_eq!(
            received.recv_timeout(Duration::from_secs(5)).unwrap(),
            Start::Focus
        );
        let _ = std::fs::remove_dir_all(&dir);
    }
}
