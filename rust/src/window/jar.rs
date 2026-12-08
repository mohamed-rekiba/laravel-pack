//! The cookie jar for the one origin of the window. The webview keeps no
//! cookie that a custom scheme sets, so the bridge keeps them here, by the
//! rules of RFC 6265 for one host:
//!
//! - A cookie is keyed by its name and path. Its path defaults to the
//!   directory of the request's path, and a request gets only the cookies
//!   whose path matches its own.
//! - A Domain other than localhost is refused, as a browser refuses a cookie
//!   for another site. The window has one host, so each cookie is host-only.
//! - The `__Secure-` and `__Host-` prefixes are checked. The origin is
//!   localhost, which browsers treat as secure, so Secure is allowed.
//!
//! A cookie with an expiry is saved to a file, as a browser keeps it on disk.
//! The file is encrypted with the app's key. The app may set a cookie on each
//! response, so the jar saves at most once in [`SAVE_DELAY`], and once on
//! close. A cookie without an expiry lives until the app ends.

use std::collections::HashMap;
use std::io::Write;
use std::path::PathBuf;
use std::sync::{Arc, Mutex, MutexGuard};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use cookie::Cookie;
use serde_json::{Value, json};

/// The longest time a changed cookie waits to be saved.
const SAVE_DELAY: Duration = Duration::from_secs(2);

type Seal = Box<dyn Fn(&str) -> Result<String, String> + Send + Sync>;

pub(crate) struct Jar {
    file: PathBuf,
    seal: Seal,
    state: Mutex<State>,
    /// Called, without the lock, when the cookies that JS may read change.
    changed: Mutex<Option<Box<dyn Fn() + Send + Sync>>>,
}

#[derive(Default)]
struct State {
    cookies: HashMap<(String, String), Stored>,
    dirty: bool,
    timer: bool,
    /// The order in which the cookies were made, for cookies of the same
    /// path length.
    next: u64,
}

#[derive(Clone, Debug, PartialEq)]
struct Stored {
    name: String,
    value: String,
    path: String,
    http_only: bool,
    secure: bool,
    /// None for a cookie that ends with the app.
    expires: Option<SystemTime>,
    created: u64,
}

/// A cookie that JS may read, with its path.
#[derive(Clone, Debug, PartialEq, Eq)]
pub(crate) struct Visible {
    pub name: String,
    pub value: String,
    pub path: String,
}

impl Jar {
    /// Opens the jar saved in file. open decrypts it. A file that can't be
    /// read leaves the jar empty.
    pub(crate) fn open(
        file: PathBuf,
        seal: impl Fn(&str) -> Result<String, String> + Send + Sync + 'static,
        open: impl Fn(&str) -> Result<String, String>,
    ) -> Arc<Self> {
        let jar = Arc::new(Self {
            file,
            seal: Box::new(seal),
            state: Mutex::new(State::default()),
            changed: Mutex::new(None),
        });
        let Ok(data) = std::fs::read_to_string(&jar.file) else {
            return jar;
        };
        let plain = match open(&data) {
            Ok(plain) => plain,
            Err(error) => {
                eprintln!(
                    "laravel-pack: the cookie file can't be read, so the window starts with no cookies: {error}"
                );
                return jar;
            }
        };
        let Ok(Value::Array(saved)) = serde_json::from_str(&plain) else {
            eprintln!("laravel-pack: the cookie file is not a list of cookies");
            return jar;
        };
        let now = SystemTime::now();
        let mut state = jar.lock();
        for c in saved {
            let text = |name: &str| c[name].as_str().unwrap_or_default().to_owned();
            let Some(expires) = c["expires"].as_u64() else {
                continue;
            };
            let expires = UNIX_EPOCH + Duration::from_secs(expires);
            if expires <= now {
                continue;
            }
            let created = state.next;
            state.next += 1;
            let stored = Stored {
                name: text("name"),
                value: text("value"),
                path: text("path"),
                http_only: c["httpOnly"].as_bool().unwrap_or_default(),
                secure: c["secure"].as_bool().unwrap_or_default(),
                expires: Some(expires),
                created,
            };
            state
                .cookies
                .insert((stored.name.clone(), stored.path.clone()), stored);
        }
        drop(state);
        jar
    }

    /// Calls changed when the cookies that JS may read change.
    pub(crate) fn on_change(&self, changed: impl Fn() + Send + Sync + 'static) {
        *self.changed.lock().unwrap_or_else(|e| e.into_inner()) = Some(Box::new(changed));
    }

    fn lock(&self) -> MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(|e| e.into_inner())
    }

    /// Keeps the cookies of the Set-Cookie lines of a response to a request
    /// for path.
    pub(crate) fn store<'a>(
        self: &Arc<Self>,
        lines: impl IntoIterator<Item = &'a str>,
        path: &str,
    ) {
        let lines: Vec<&str> = lines.into_iter().collect();
        if lines.is_empty() {
            return;
        }
        self.update(|state| {
            let mut changed = false;
            for line in &lines {
                changed |= keep(state, line, path, false);
            }
            changed
        });
    }

    /// Keeps a cookie that a page at path set with document.cookie or
    /// cookieStore. As in a browser, JS cannot set HttpOnly, and cannot
    /// replace an HttpOnly cookie.
    pub(crate) fn store_from_js(self: &Arc<Self>, line: &str, path: &str) {
        self.update(|state| keep(state, line, path, true));
    }

    /// Runs change with the lock. When it reports a change, it saves the jar
    /// later, and calls changed if the cookies that JS may read are not the
    /// same.
    fn update(self: &Arc<Self>, change: impl FnOnce(&mut State) -> bool) {
        let mut state = self.lock();
        let before = visible(&mut state);
        if !change(&mut state) {
            return;
        }
        state.dirty = true;
        if !state.timer {
            state.timer = true;
            let jar = Arc::downgrade(self);
            std::thread::spawn(move || {
                std::thread::sleep(SAVE_DELAY);
                if let Some(jar) = jar.upgrade() {
                    jar.flush();
                }
            });
        }
        let same = before == visible(&mut state);
        drop(state);
        if !same && let Some(changed) = &*self.changed.lock().unwrap_or_else(|e| e.into_inner()) {
            changed();
        }
    }

    /// Saves the jar when it changed.
    fn flush(&self) {
        let mut state = self.lock();
        state.timer = false;
        if state.dirty {
            self.save(&state);
            state.dirty = false;
        }
    }

    /// Saves what waits to be saved.
    pub(crate) fn close(&self) {
        self.flush();
    }

    /// The Cookie header of a request for path, or "".
    pub(crate) fn header(&self, path: &str) -> String {
        let mut state = self.lock();
        live(&mut state)
            .into_iter()
            .filter(|c| path_match(path, &c.path))
            .map(|c| format!("{}={}", c.name, c.value))
            .collect::<Vec<_>>()
            .join("; ")
    }

    /// The cookies that JS may read, with their paths: none with HttpOnly.
    /// The shim keeps those that match the page's path.
    pub(crate) fn visible(&self) -> Vec<Visible> {
        visible(&mut self.lock())
    }

    /// Writes the cookies that have an expiry, encrypted. With no key, the
    /// cookies are not saved, and live until the app ends.
    fn save(&self, state: &State) {
        let saved: Vec<Value> = state
            .cookies
            .values()
            .filter_map(|c| {
                let expires = c.expires?.duration_since(UNIX_EPOCH).ok()?.as_secs();
                Some(json!({
                    "name": c.name,
                    "value": c.value,
                    "path": c.path,
                    "httpOnly": c.http_only,
                    "secure": c.secure,
                    "expires": expires,
                }))
            })
            .collect();
        let sealed = match (self.seal)(&Value::Array(saved).to_string()) {
            Ok(sealed) => sealed,
            Err(error) => {
                eprintln!("laravel-pack: the cookies are not saved: {error}");
                return;
            }
        };
        if let Err(error) = write_private(&self.file, sealed.as_bytes()) {
            eprintln!("laravel-pack: save cookies: {error}");
        }
    }
}

fn write_private(file: &std::path::Path, data: &[u8]) -> std::io::Result<()> {
    let mut options = std::fs::OpenOptions::new();
    options.write(true).create(true).truncate(true);
    crate::platform::private_file(&mut options);
    options.open(file)?.write_all(data)
}

/// Parses one Set-Cookie line and stores, replaces or deletes the cookie. It
/// reports whether the jar changed.
fn keep(state: &mut State, line: &str, path: &str, from_js: bool) -> bool {
    let c = match Cookie::parse(line) {
        Ok(c) => c,
        Err(error) => {
            eprintln!("laravel-pack: Set-Cookie {line:?}: {error}");
            return false;
        }
    };
    let http_only = c.http_only().unwrap_or(false);
    let secure = c.secure().unwrap_or(false);
    if from_js && http_only {
        return false;
    }
    let domain = c.domain().unwrap_or_default();
    if !domain.is_empty()
        && !domain
            .trim_start_matches('.')
            .eq_ignore_ascii_case("localhost")
    {
        return false;
    }
    let cookie_path = match c.path() {
        Some(p) if p.starts_with('/') => p.to_owned(),
        _ => default_path(path).to_owned(),
    };
    let name = c.name();
    if name.starts_with("__Secure-") && !secure
        || name.starts_with("__Host-") && (!secure || cookie_path != "/" || !domain.is_empty())
    {
        return false;
    }

    let key = (name.to_owned(), cookie_path.clone());
    let old = state.cookies.get(&key);
    if from_js && old.is_some_and(|old| old.http_only) {
        return false;
    }
    let now = SystemTime::now();
    let expires = match (c.max_age(), c.expires_datetime()) {
        (Some(age), _) if age.is_positive() => {
            Some(now + Duration::from_secs(age.whole_seconds().unsigned_abs()))
        }
        (Some(_), _) => {
            state.cookies.remove(&key);
            return true;
        }
        (None, Some(at)) => {
            let at = SystemTime::from(at);
            if at <= now {
                state.cookies.remove(&key);
                return true;
            }
            Some(at)
        }
        (None, None) => None,
    };
    let created = match old {
        Some(old) => old.created,
        None => {
            state.next += 1;
            state.next
        }
    };
    let stored = Stored {
        name: name.to_owned(),
        value: c.value().to_owned(),
        path: cookie_path,
        http_only,
        secure,
        expires,
        created,
    };
    state.cookies.insert(key, stored);
    true
}

/// The default path of RFC 6265, section 5.1.4: the directory of the
/// request's path.
fn default_path(path: &str) -> &str {
    match path.rfind('/') {
        Some(i) if i > 0 => &path[..i],
        _ => "/",
    }
}

/// The path match of RFC 6265, section 5.1.4.
fn path_match(request: &str, cookie: &str) -> bool {
    request.starts_with(cookie)
        && (request.len() == cookie.len()
            || cookie.ends_with('/')
            || request.as_bytes()[cookie.len()] == b'/')
}

/// The cookies that have not expired, the longest path first, as RFC 6265
/// orders them.
fn live(state: &mut State) -> Vec<Stored> {
    let now = SystemTime::now();
    state
        .cookies
        .retain(|_, c| c.expires.is_none_or(|at| at > now));
    let mut out: Vec<Stored> = state.cookies.values().cloned().collect();
    out.sort_by(|a, b| {
        b.path
            .len()
            .cmp(&a.path.len())
            .then(a.created.cmp(&b.created))
    });
    out
}

fn visible(state: &mut State) -> Vec<Visible> {
    live(state)
        .into_iter()
        .filter(|c| !c.http_only)
        .map(|c| Visible {
            name: c.name,
            value: c.value,
            path: c.path,
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicUsize, Ordering};

    use super::*;

    fn plain(s: &str) -> Result<String, String> {
        Ok(s.to_owned())
    }

    fn new_jar() -> (Arc<Jar>, PathBuf) {
        let dir = std::env::temp_dir().join(format!(
            "laravel-pack-jar-{}-{}",
            std::process::id(),
            SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap()
                .as_nanos()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let file = dir.join("cookies");
        (Jar::open(file.clone(), plain, plain), file)
    }

    #[test]
    fn the_jar_sends_a_cookie_only_to_its_path() {
        let (j, _) = new_jar();
        j.store(["a=1; Path=/admin", "b=2"], "/admin/users");
        assert_eq!(
            j.header("/admin/users"),
            "a=1; b=2",
            "the longest path first"
        );
        assert_eq!(j.header("/administrator"), "", "/admin does not match it");
        // b has no Path, so its path is the folder of the request: /admin.
        assert_eq!(j.header("/"), "");
    }

    #[test]
    fn the_jar_refuses_what_a_browser_refuses() {
        let (j, _) = new_jar();
        j.store(
            [
                "foreign=1; Domain=example.com; Path=/",
                "__Host-a=1; Path=/admin; Secure",
                "__Secure-b=1; Path=/",
                "__Host-c=1; Domain=localhost; Path=/; Secure",
                "local=1; Domain=localhost; Path=/",
            ],
            "/",
        );
        assert_eq!(j.header("/admin"), "local=1");
    }

    #[test]
    fn scripts_cannot_touch_an_http_only_cookie() {
        let (j, _) = new_jar();
        j.store(["session=s; Path=/; HttpOnly"], "/");
        j.store_from_js("session=stolen; path=/", "/");
        j.store_from_js("mine=1; path=/; httponly", "/");
        assert_eq!(j.header("/"), "session=s");
        assert!(j.visible().is_empty(), "JS can't read an HttpOnly cookie");
    }

    #[test]
    fn an_expired_cookie_is_deleted() {
        let (j, _) = new_jar();
        j.store(["a=1; Path=/; Max-Age=60"], "/");
        j.store(["a=; Path=/; Max-Age=0"], "/");
        assert_eq!(j.header("/"), "");
        j.store(["b=1; Path=/"], "/");
        j.store(["b=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"], "/");
        assert_eq!(j.header("/"), "");
    }

    #[test]
    fn the_jar_saves_on_close_and_opens_again() {
        let (j, file) = new_jar();
        j.store(["kept=1; Path=/; Max-Age=600", "gone=1; Path=/"], "/");
        assert!(!file.exists(), "the jar saved at once, want it to wait");
        j.close();
        let again = Jar::open(file, plain, plain);
        assert_eq!(
            again.header("/"),
            "kept=1",
            "a cookie with no expiry ends with the app"
        );
    }

    #[test]
    fn the_jar_saves_the_cookies_sealed() {
        let (_, file) = new_jar();
        let j = Jar::open(file.clone(), |s| Ok(format!("sealed:{s}")), plain);
        j.store(["a=1; Path=/; Max-Age=600"], "/");
        j.close();
        let data = std::fs::read_to_string(&file).unwrap();
        assert!(data.starts_with("sealed:"), "file = {data}");
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = std::fs::metadata(&file).unwrap().permissions().mode() & 0o777;
            assert_eq!(mode, 0o600, "only the user reads the cookie file");
        }
    }

    #[test]
    fn the_jar_says_when_the_visible_cookies_change() {
        let (j, _) = new_jar();
        let calls = Arc::new(AtomicUsize::new(0));
        let counted = Arc::clone(&calls);
        j.on_change(move || {
            counted.fetch_add(1, Ordering::SeqCst);
        });
        j.store(["XSRF-TOKEN=t; Path=/"], "/");
        j.store(["XSRF-TOKEN=t; Path=/"], "/");
        j.store(["session=s; Path=/; HttpOnly"], "/");
        assert_eq!(
            calls.load(Ordering::SeqCst),
            1,
            "only the first line changes what JS sees"
        );
    }
}
