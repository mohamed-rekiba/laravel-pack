//! What the bridge needs from the webview library. The wry host in
//! `noport.rs` is the one real host, and the tests use a fake one.

use std::future::Future;
use std::path::PathBuf;
use std::pin::Pin;

pub(crate) type SaveFuture = Pin<Box<dyn Future<Output = Option<PathBuf>> + Send>>;

pub(crate) trait Host: Send + Sync + 'static {
    /// Runs js in each window.
    fn exec(&self, js: String);
    /// Opens a new window of the app on path.
    fn open_window(&self, path: String);
    /// Opens url in the end user's browser.
    fn open_browser(&self, url: String);
    /// Asks the end user where to save a file called name. None when the end
    /// user cancels.
    fn save_file(&self, name: String) -> SaveFuture;
}
