//! A check of the window with no port, in a real webview. The page runs its
//! checks through the bridge, then reports to /report, which prints the
//! result and ends the process with 0 when each check passed.
//!
//! Run it with a data directory of its own, which holds a `.env` with
//! `APP_KEY`, so it does not touch the keychain:
//!
//! ```text
//! APP_BASE_PATH=/tmp/window-check XDG_DATA_HOME=/tmp/window-check/share \
//!     cargo run --example window --features desktop
//! ```
//!
//! `WINDOW_CHECK_STAY=1` keeps the window open after the report, to check how
//! the app stops on a signal, or a deep link to the open app: start a second
//! copy with `window-check://linked?from=second`, and the first copy prints
//! the link and ends with 0. A deep link to `window-check://download`
//! downloads a file, which opens the save dialog. `WINDOW_CHECK_PORT=1` runs
//! the window with a port. `WINDOW_CHECK_AGAIN=1` checks that a cookie of an
//! earlier start in the same data directory reaches the app.

use std::process::ExitCode;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

use laravel::Application;
use laravel::axum::extract::Query;
use laravel::axum::http::header;
use laravel::axum::response::{Html, IntoResponse, Redirect};
use laravel::cookie::EncryptCookies;
use laravel::routing::Router;
use laravel::time::ToSpan;
use laravel_pack::{Assets, Links, Mode, Ports, Window};

const PAGE: &str = r#"<!doctype html>
<html><head><meta charset="utf-8"><title>window check</title></head>
<body><pre id="out"></pre><script>
const results = {};
async function check(name, run) {
  try { results[name] = (await run()) === true ? "ok" : "failed"; }
  catch (error) { results[name] = "error: " + error; }
}
(async () => {
  await check("fetch", async () => (await (await fetch("/json")).json()).ok === true);
  await check("a redirect is followed", async () => (await (await fetch("/go")).json()).ok === true);
  await check("a POST body reaches the app", async () =>
    (await (await fetch("/echo", {method: "POST", body: "hello"})).text()) === "hello");
  await check("a cookie of the app is visible to JS", async () => document.cookie.includes("seen=1"));
  await check("document.cookie reaches the app", async () => {
    document.cookie = "theme=dark; path=/";
    return (await (await fetch("/cookies")).text()).includes("theme=dark");
  });
  await check("cookieStore sets and reads a cookie", async () => {
    await cookieStore.set("store", "2");
    const read = await cookieStore.get("store");
    return read?.value === "2" && (await (await fetch("/cookies")).text()).includes("store=2");
  });
  const earlier = await (await fetch("/earlier")).json();
  if (earlier.expect) {
    await check("a cookie of an earlier start reaches the app", async () => earlier.had);
  }
  await check("a streamed fetch arrives in parts", async () => {
    const reader = (await fetch("/slow")).body.getReader();
    const times = [];
    const start = performance.now();
    let text = "";
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      times.push(performance.now() - start);
      text += new TextDecoder().decode(value);
    }
    return text === "ab" && times.length >= 2 && times[times.length - 1] - times[0] > 500;
  });
  await check("an event stream", () => new Promise((done) => {
    const events = new EventSource("/events");
    events.onmessage = (e) => { events.close(); done(e.data === "tick"); };
    setTimeout(() => done(false), 5000);
  }));
  const failed = Object.entries(results).filter(([, r]) => r !== "ok");
  document.getElementById("out").textContent = JSON.stringify(results, null, 2);
  location.href = "/report?ok=" + (failed.length === 0) + "&detail=" + encodeURIComponent(JSON.stringify(results));
})();
</script></body></html>"#;

/// Whether the first page load carried the cookie of an earlier start.
static HAD_SEEN: AtomicBool = AtomicBool::new(false);

fn web(route: &mut Router) {
    route.get("/", |headers: laravel::axum::http::HeaderMap| async move {
        let seen = headers
            .get(header::COOKIE)
            .and_then(|v| v.to_str().ok())
            .is_some_and(|cookies| cookies.contains("seen=1"));
        HAD_SEEN.fetch_or(seen, Ordering::SeqCst);
        (
            [(header::SET_COOKIE, "seen=1; Path=/; Max-Age=600")],
            Html(PAGE),
        )
    });
    // WINDOW_CHECK_AGAIN=1 says that an earlier start ran in the same data
    // directory, so its cookie must reach the app.
    route.get("/earlier", || async {
        (
            [(header::CONTENT_TYPE, "application/json")],
            format!(
                r#"{{"expect":{},"had":{}}}"#,
                std::env::var_os("WINDOW_CHECK_AGAIN").is_some(),
                HAD_SEEN.load(Ordering::SeqCst)
            ),
        )
    });
    route.get("/json", || async {
        (
            [(header::CONTENT_TYPE, "application/json")],
            r#"{"ok":true}"#,
        )
    });
    route.get("/go", || async { Redirect::to("/json") });
    // A body in two parts, a second apart.
    route.get("/slow", || async {
        let parts = futures_util::stream::unfold(0, |part| async move {
            match part {
                0 => Some((Ok::<_, std::io::Error>("a"), 1)),
                1 => {
                    tokio::time::sleep(std::time::Duration::from_secs(1)).await;
                    Some((Ok("b"), 2))
                }
                _ => None,
            }
        });
        laravel::axum::body::Body::from_stream(parts)
    });
    route.post("/echo", |body: String| async move { body });
    route.get(
        "/cookies",
        |headers: laravel::axum::http::HeaderMap| async move {
            headers
                .get(header::COOKIE)
                .and_then(|v| v.to_str().ok())
                .unwrap_or_default()
                .to_owned()
        },
    );
    route.get("/events", || async {
        (
            [(header::CONTENT_TYPE, "text/event-stream")],
            "data: tick\n\n",
        )
            .into_response()
    });
    route.get(
        "/linked",
        |query: Query<std::collections::HashMap<String, String>>| async move {
            eprintln!(
                "window check: the open app took the deep link {:?}",
                query.0
            );
            end(0);
            #[allow(unreachable_code, reason = "the route needs a response type")]
            ""
        },
    );
    // A download: the window asks the end user where to save it.
    route.get("/download", || async {
        (
            [(
                header::CONTENT_DISPOSITION,
                r#"attachment; filename="window-check.txt""#,
            )],
            "saved by the window check\n",
        )
    });
    route.get(
        "/report",
        |Query(query): Query<std::collections::HashMap<String, String>>| async move {
            let ok = query.get("ok").is_some_and(|ok| ok == "true");
            eprintln!(
                "window check: {}",
                query.get("detail").map_or("", String::as_str)
            );
            if std::env::var_os("WINDOW_CHECK_STAY").is_none() {
                // end skips the clean stop, so wait until the jar of a window
                // with no port saves the cookies of this start: it saves 2 s
                // after a change.
                tokio::time::sleep(std::time::Duration::from_millis(2500)).await;
                end(if ok { 0 } else { 1 });
            }
            // A cookie that waits to be saved: the clean stop saves it.
            (
                [(header::SET_COOKIE, "reported=1; Path=/; Max-Age=600")],
                "reported",
            )
        },
    );
}

/// Ends the process from a route. A route runs on the app's thread, and
/// `std::process::exit` there runs the C exit handlers while WebKit loads a
/// page on the main thread, which can crash the process. `_exit` runs none.
fn end(code: i32) -> ! {
    unsafe extern "C" {
        fn _exit(code: i32) -> !;
    }
    // SAFETY: _exit takes any code, and ends the process at once.
    unsafe { _exit(code) }
}

const ASSETS: Assets = Assets {
    name: "Window check",
    slug: "window-check",
    identifier: "dev.laravelpack.windowcheck",
    description: "",
    mode: Mode::Desktop,
    env: &[("APP_ENV", "local"), ("LOG_CHANNEL", "stderr")],
    window: Window {
        title: "Window check",
        width: 800,
        height: 600,
        min_width: 0,
        min_height: 0,
        resizable: true,
        port: Ports {
            linux: false,
            macos: false,
            windows: false,
        },
        external_links: Links::Browser,
    },
    deep_link: "window-check",
    categories: &["Utility"],
    icon: &[],
    assets_dir: "public",
    embeds_assets: true,
    files: &[],
};

fn main() -> ExitCode {
    let mut assets = ASSETS;
    if std::env::var_os("WINDOW_CHECK_PORT").is_some() {
        assets.window.port = Ports {
            linux: true,
            macos: true,
            windows: true,
        };
    }
    laravel_pack::run(
        || {
            Application::configure()
                .with_routing(|routing, _| {
                    routing.web(web);
                })
                .with_ticks(|ticks, _| {
                    let ran = Arc::new(AtomicBool::new(false));
                    ticks.every(1.seconds(), move || {
                        let ran = Arc::clone(&ran);
                        async move {
                            if !ran.swap(true, Ordering::SeqCst) {
                                eprintln!("window check: a tick ran");
                            }
                        }
                    });
                })
                // The page reads and writes these cookies as plain values.
                .with_middleware(|middleware, _| {
                    middleware.replace(EncryptCookies::except(["seen", "theme", "store"]));
                })
        },
        assets,
    )
}
