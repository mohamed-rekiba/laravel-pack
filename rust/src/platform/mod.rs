//! What differs for each OS, behind the same names: one module for each OS,
//! which the compiler picks, as Go picks `platform_<os>.go`. The code that
//! calls these never tests the OS.

#[cfg(unix)]
mod unix;
#[cfg(unix)]
pub(crate) use unix::{make_private, private_file};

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
