//! The shim in each page, and worker.js in each worker's script. See
//! "The shim" in docs/window-protocol.md.

use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant};

use rand::Rng;

/// The one shim of both runtime libraries.
pub(crate) const SHIM: &str = include_str!("shim.js");
/// The script that the bridge puts before a worker's script.
pub(crate) const WORKER_SHIM: &str = include_str!("worker.js");

/// How much of a page the bridge reads to find `<head>`. With no `<head>` in
/// it, the shim goes after `<html>` or the doctype.
const SCAN_LIMIT: usize = 4096;

/// How long a token waits to be used.
const TOKEN_LIFE: Duration = Duration::from_secs(60);

/// The values of the tokens that load the shim and the script of a worker. A
/// token of one kind does not load the other.
pub(crate) const SHIM_TOKEN: &str = "shim";
pub(crate) const WORKER_TOKEN: &str = "worker";

/// A random value of 26 letters and digits, as Go's `rand.Text`.
pub(crate) fn random_text() -> String {
    const LETTERS: &[u8] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
    let mut rng = rand::rng();
    (0..26)
        .map(|_| LETTERS[rng.random_range(0..LETTERS.len())] as char)
        .collect()
}

/// Random values that work once, each for one value.
#[derive(Default)]
pub(crate) struct Tokens {
    open: Mutex<HashMap<String, (String, Instant)>>,
}

impl Tokens {
    pub(crate) fn issue(&self, value: &str) -> String {
        let mut open = self.open.lock().unwrap_or_else(|e| e.into_inner());
        let now = Instant::now();
        open.retain(|_, (_, expires)| *expires > now);
        let key = random_text();
        open.insert(key.clone(), (value.to_owned(), now + TOKEN_LIFE));
        key
    }

    /// The value of key, which ends the token.
    pub(crate) fn take(&self, key: &str) -> Option<String> {
        let mut open = self.open.lock().unwrap_or_else(|e| e.into_inner());
        let (value, expires) = open.remove(key)?;
        (Instant::now() <= expires).then_some(value)
    }

    /// Whether key is a token of kind. It ends the token.
    pub(crate) fn take_kind(&self, key: &str, kind: &str) -> bool {
        self.take(key).is_some_and(|value| value == kind)
    }
}

/// The script tag that loads the shim with token, with the page's CSP nonce
/// when it has one. The shim is a file and not an inline script, so a policy
/// of `script-src 'self'` allows it.
pub(crate) fn shim_tag(token: &str, nonce: Option<&str>) -> String {
    let mut tag = format!(
        r#"<script src="{}shim.js?t={token}""#,
        super::bridge::BRIDGE_PATH
    );
    if let Some(nonce) = nonce {
        tag.push_str(&format!(r#" nonce="{}""#, escape_html(nonce)));
    }
    tag + "></script>"
}

fn escape_html(s: &str) -> String {
    s.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&#34;")
        .replace('\'', "&#39;")
}

/// The nonce of the page's Content-Security-Policy for scripts. The first of
/// script-src-elem, script-src, and default-src that a policy has is the one
/// that applies to a script tag.
pub(crate) fn csp_nonce<'a>(policies: impl IntoIterator<Item = &'a str>) -> Option<String> {
    for policy in policies {
        let directives: HashMap<String, &str> = policy
            .split(';')
            .map(|directive| {
                let directive = directive.trim();
                let (name, value) = directive.split_once(' ').unwrap_or((directive, ""));
                (name.to_ascii_lowercase(), value)
            })
            .collect();
        for name in ["script-src-elem", "script-src", "default-src"] {
            if let Some(value) = directives.get(name) {
                if let Some(nonce) = nonce_in(value) {
                    return Some(nonce);
                }
                break;
            }
        }
    }
    None
}

/// The value of the first `'nonce-…'` source in a directive.
fn nonce_in(value: &str) -> Option<String> {
    value.split_ascii_whitespace().find_map(|source| {
        let nonce = source.strip_prefix("'nonce-")?.strip_suffix('\'')?;
        let valid = !nonce.is_empty()
            && nonce
                .bytes()
                .all(|b| b.is_ascii_alphanumeric() || b"+/=_-".contains(&b));
        valid.then(|| nonce.to_owned())
    })
}

/// Puts tag in a whole page: after `<head>`, else after `<html>`, else after
/// the doctype, else first. So the page never leaves standards mode. Only the
/// first [`SCAN_LIMIT`] bytes count for `<html>` and the doctype.
pub(crate) fn inject(page: &[u8], tag: &str) -> Vec<u8> {
    let at = place(page);
    let mut out = Vec::with_capacity(page.len() + tag.len());
    out.extend_from_slice(&page[..at]);
    out.extend_from_slice(tag.as_bytes());
    out.extend_from_slice(&page[at..]);
    out
}

fn place(page: &[u8]) -> usize {
    let lower = page.to_ascii_lowercase();
    if let Some(at) = after_tag(&lower, b"<head") {
        return at;
    }
    let start = &lower[..lower.len().min(SCAN_LIMIT)];
    [b"<html".as_slice(), b"<!doctype"]
        .into_iter()
        .find_map(|name| after_tag(start, name))
        .unwrap_or(0)
}

/// The index after the `>` of the first tag called name. name is a prefix
/// such as `<head`, which must not match `<header`.
fn after_tag(lower: &[u8], name: &[u8]) -> Option<usize> {
    let mut from = 0;
    loop {
        let i = from + lower[from..].windows(name.len()).position(|w| w == name)?;
        let end = i + name.len();
        if let Some(b'>' | b' ' | b'\t' | b'\n' | b'\r' | b'/') = lower.get(end) {
            return lower[end..]
                .iter()
                .position(|&b| b == b'>')
                .map(|j| end + j + 1);
        }
        from = end;
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_shim_goes_after_head_else_html_else_the_doctype() {
        let tag = "<s>";
        for (page, want) in [
            (
                "<!doctype html><html><header></header><head lang=x><title>",
                "<!doctype html><html><header></header><head lang=x><s><title>",
            ),
            (
                "<!DOCTYPE html><HTML><body>",
                "<!DOCTYPE html><HTML><s><body>",
            ),
            ("<!doctype html><body>", "<!doctype html><s><body>"),
            ("plain", "<s>plain"),
        ] {
            assert_eq!(
                String::from_utf8(inject(page.as_bytes(), tag)).unwrap(),
                want
            );
        }
    }

    #[test]
    fn the_shim_takes_the_nonce_of_the_policy_for_scripts() {
        assert_eq!(
            csp_nonce(["default-src 'self'; script-src 'nonce-abc+/='"]).as_deref(),
            Some("abc+/=")
        );
        assert_eq!(
            csp_nonce(["script-src-elem 'self'; script-src 'nonce-other'"]),
            None,
            "script-src-elem applies to a script tag, and has no nonce"
        );
        assert_eq!(csp_nonce(["default-src 'nonce-a\"b'"]), None);
    }

    #[test]
    fn a_token_works_once_and_for_its_kind_only() {
        let tokens = Tokens::default();
        let shim = tokens.issue(SHIM_TOKEN);
        assert!(!tokens.take_kind(&shim, WORKER_TOKEN));
        assert!(
            !tokens.take_kind(&shim, SHIM_TOKEN),
            "the token ended on the first take"
        );
        let shim = tokens.issue(SHIM_TOKEN);
        assert!(tokens.take_kind(&shim, SHIM_TOKEN));
    }
}
