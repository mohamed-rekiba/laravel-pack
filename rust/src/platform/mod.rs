//! What differs for each OS, behind the same names: one module for each OS,
//! which the compiler picks, as Go picks `platform_<os>.go`. The code that
//! calls these never tests the OS.

#[cfg(unix)]
mod unix;
#[cfg(unix)]
pub(crate) use unix::{make_private, private_file, restart};
#[cfg(all(unix, feature = "desktop"))]
pub(crate) use unix::{reach_open_copy, serve_copies};

#[cfg(all(unix, not(target_os = "macos")))]
mod linux;
#[cfg(all(unix, not(target_os = "macos")))]
pub(crate) use linux::*;

#[cfg(target_os = "macos")]
mod macos;
#[cfg(target_os = "macos")]
pub(crate) use macos::*;

#[cfg(windows)]
mod windows;
#[cfg(windows)]
pub(crate) use windows::*;

/// Starts a program that opens something for the end user, and reaps it in a
/// thread, so it leaves no zombie process.
#[cfg(feature = "desktop")]
pub(crate) fn spawn_detached(command: &mut std::process::Command) -> std::io::Result<()> {
    let mut child = command
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::null())
        .spawn()?;
    std::thread::spawn(move || child.wait());
    Ok(())
}
