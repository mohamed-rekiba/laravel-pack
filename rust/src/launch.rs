//! The launch secret: only the window may use the app's server.

use std::sync::OnceLock;

use laravel::cookie::{Cookie, SameSite};
use laravel::http::{Next, middleware};
use laravel::prelude::*;

pub(crate) const COOKIE: &str = "laravel_pack_launch";
pub(crate) const HEADER: &str = "x-laravel-pack-secret";
const OPEN_PATH: &str = "/_laravel-pack/open";

/// The secret of this start of the app. The window sets it once, before the
/// server starts.
static SECRET: OnceLock<String> = OnceLock::new();

/// Makes the secret of this start, and returns it.
pub(crate) fn new_secret() -> &'static str {
    SECRET.get_or_init(|| laravel::str::random(64))
}

/// The path that the window opens first. It gives the window the secret in a
/// cookie.
pub(crate) fn open_path(secret: &str) -> String {
    format!("{OPEN_PATH}?secret={secret}")
}

/// Answers 403 to each request that carries neither the secret header nor the
/// secret cookie. The open path sets the cookie and redirects to `/`.
#[middleware]
pub(crate) async fn check(request: Request, next: Next) -> Response {
    let Some(secret) = SECRET.get() else {
        return Response::new(StatusCode::FORBIDDEN);
    };
    if request.path() == OPEN_PATH {
        let given = request
            .uri()
            .query()
            .and_then(|query| query_value(query, "secret"));
        if given.is_some_and(|given| same(given, secret)) {
            let cookie = Cookie::new(COOKIE, secret.as_str())
                .path("/")
                .http_only(true)
                .same_site(SameSite::Strict);
            return Response::new(Redirect::to("/").with_cookie(cookie));
        }
        return Response::new(StatusCode::FORBIDDEN);
    }
    let header = request
        .header(HEADER)
        .is_some_and(|given| same(given, secret));
    let cookie = request
        .cookie(COOKIE)
        .is_some_and(|given| same(&given, secret));
    if header || cookie {
        next.run(request).await
    } else {
        Response::new(StatusCode::FORBIDDEN)
    }
}

/// The value of `name` in a query string.
fn query_value<'a>(query: &'a str, name: &str) -> Option<&'a str> {
    query
        .split('&')
        .find_map(|pair| pair.strip_prefix(name)?.strip_prefix('='))
}

/// Compares two secrets in a time that does not depend on where they differ.
fn same(a: &str, b: &str) -> bool {
    a.len() == b.len()
        && a.bytes()
            .zip(b.bytes())
            .fold(0, |diff, (x, y)| diff | (x ^ y))
            == 0
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn query_value_finds_the_secret() {
        assert_eq!(query_value("a=1&secret=abc", "secret"), Some("abc"));
        assert_eq!(query_value("secretx=abc", "secret"), None);
    }

    #[test]
    fn same_compares_the_whole_value() {
        assert!(same("abc", "abc"));
        assert!(!same("abc", "abd"));
        assert!(!same("abc", "ab"));
    }
}
