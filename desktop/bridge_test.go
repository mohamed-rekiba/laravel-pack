package desktop

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// fakeHost records what the bridge asks of the webview.
type fakeHost struct {
	mu       sync.Mutex
	js       []string
	windows  []string
	browsers []string
	saveTo   string
	saved    []string
	// dialog, when set, keeps the save dialog open until it closes: the end
	// user does not answer.
	dialog chan struct{}
}

func (h *fakeHost) exec(js string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.js = append(h.js, js)
}

func (h *fakeHost) openWindow(path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.windows = append(h.windows, path)
}

func (h *fakeHost) openBrowser(url string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.browsers = append(h.browsers, url)
}

func (h *fakeHost) saveFile(name string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.saved = append(h.saved, name)
	dialog := h.dialog
	h.mu.Unlock()
	if dialog != nil {
		<-dialog
	}
	h.mu.Lock()
	return h.saveTo, nil
}

func (h *fakeHost) calls() (js, windows, browsers []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.js...), append([]string(nil), h.windows...), append([]string(nil), h.browsers...)
}

func newTestBridge(t testing.TB, app http.Handler, change ...func(*options)) (*bridge, *fakeHost) {
	t.Helper()
	h := &fakeHost{}
	opt := options{
		appOrigin:     "http://localhost",
		pageOrigin:    "wails://localhost",
		binding:       streamBinding{},
		externalLinks: config.LinksInBrowser,
	}
	for _, c := range change {
		c(&opt)
	}
	b := newBridge(app, newJar(t), h, opt)
	t.Cleanup(func() { b.shutdown(time.Second) })
	return b, h
}

// fetch is a request that the shim sent: it carries the page secret.
func fetch(b *bridge, method, target string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, "wails://localhost"+target, body)
	r.Header.Set(secretHeader, b.secret)
	return r
}

// pageLoad is a page load of WebKit, which sends no Sec-Fetch-Mode.
func pageLoad(target string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "wails://localhost"+target, nil)
	r.Header.Set("Accept", "text/html,application/xhtml+xml")
	return r
}

func serve(b *bridge, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	return w
}

func TestAFetchFollowsARedirect(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /a", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://localhost/b", http.StatusFound)
	})
	mux.HandleFunc("GET /b", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "at b")
	})
	b, _ := newTestBridge(t, mux)

	w := serve(b, fetch(b, http.MethodPost, "/a", strings.NewReader("x")))
	if w.Code != http.StatusOK || w.Body.String() != "at b" {
		t.Errorf("POST /a = %d %q, want 200 at b: a 302 becomes a GET of the target", w.Code, w.Body)
	}
}

func TestA307SendsTheBodyAgain(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /a", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/b", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("POST /b", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = w.Write(body)
	})
	b, _ := newTestBridge(t, mux)

	w := serve(b, fetch(b, http.MethodPost, "/a", strings.NewReader("the body")))
	if w.Body.String() != "the body" {
		t.Errorf("POST /a = %d %q, want the body sent again to /b", w.Code, w.Body)
	}
}

func TestAPageLoadThatRedirectsMovesThePage(t *testing.T) {
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard", http.StatusFound)
	}))

	w := serve(b, pageLoad("/login"))
	if !strings.Contains(w.Body.String(), `location.replace("/dashboard")`) {
		t.Errorf("body = %q, want a page that moves to /dashboard", w.Body)
	}
}

var shimAt = regexp.MustCompile(`<script src="/_laravel-pack/shim\.js\?t=[A-Z0-9]+"(?: nonce="([^"]*)")?></script>`)

func TestTheShimGoesFirstInHeadElseAfterHtmlElseAfterTheDoctype(t *testing.T) {
	for _, c := range []struct{ page, before string }{
		{"<!doctype html><html><head><title>t</title>", "<!doctype html><html><head>"},
		{`<!doctype html><html lang="en"><head data-x="1"><title>t</title>`, `<!doctype html><html lang="en"><head data-x="1">`},
		{"<!doctype html><html><body><header>h</header>", "<!doctype html><html>"},
		{"<!DOCTYPE html><p>x", "<!DOCTYPE html>"},
		{"<p>x", ""},
	} {
		b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, c.page)
		}))
		body := serve(b, pageLoad("/")).Body.String()
		at := shimAt.FindStringIndex(body)
		if at == nil {
			t.Errorf("page %.40q: no shim in %.80q", c.page, body)
			continue
		}
		if body[:at[0]] != c.before {
			t.Errorf("page %.40q: shim after %.60q, want after %q", c.page, body[:at[0]], c.before)
		}
		if strings.Replace(body, body[at[0]:at[1]], "", 1) != c.page {
			t.Errorf("page %.40q: the page changed apart from the shim", c.page)
		}
	}
}

func TestTheBridgeHoldsBackAtMost4KiBOfAStreamedPage(t *testing.T) {
	start := "<!doctype html><html><!--" + strings.Repeat("x", scanLimit) + "-->"
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, start)
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "<head></head>")
	}))
	body := serve(b, pageLoad("/")).Body.String()
	at := shimAt.FindStringIndex(body)
	if at == nil || body[:at[0]] != "<!doctype html><html>" {
		t.Errorf("shim at %v, want after <html>: the bridge does not wait past 4 KiB for <head>", at)
	}
}

func TestTheShimTagCarriesTheNonceOfTheCSP(t *testing.T) {
	for policy, want := range map[string]string{
		"script-src 'self' 'nonce-abc'":                            "abc",
		"default-src 'nonce-def'":                                  "def",
		"script-src-elem 'nonce-elem'; script-src 'nonce-general'": "elem",
		"script-src 'self'; default-src 'nonce-unused'":            "",
		"img-src 'self'":                                           "",
	} {
		b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Security-Policy", policy)
			_, _ = io.WriteString(w, "<html><head></head></html>")
		}))
		m := shimAt.FindStringSubmatch(serve(b, pageLoad("/")).Body.String())
		if m == nil || m[1] != want {
			t.Errorf("policy %q: tag %q, want nonce %q", policy, m, want)
		}
	}
}

func pageShimToken(t *testing.T, b *bridge) string {
	t.Helper()
	tag := shimAt.FindString(serve(b, pageLoad("/")).Body.String())
	_, token, ok := strings.Cut(tag, "?t=")
	if !ok {
		t.Fatalf("no shim tag")
	}
	return token[:strings.IndexByte(token, '"')]
}

// A page of another site in the window can't take the calls into the page:
// they use a name that only the shim of this start carries.
func TestTheHostCallsThePageByANameOnlyItsShimKnows(t *testing.T) {
	names := map[string]bool{}
	for range 2 {
		b, h := newTestBridge(t, htmlApp())
		b.cookiesChanged()
		js, _, _ := h.calls()
		if len(js) != 1 {
			t.Fatalf("calls = %q, want one", js)
		}
		name, _, ok := strings.Cut(strings.TrimPrefix(js[0], `window["`), `"]`)
		if !ok || !strings.HasPrefix(js[0], `window["`) || strings.Contains(js[0], "__laravelPack") {
			t.Fatalf("call = %q, want window[\"<name of this start>\"]", js[0])
		}
		shim := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost/_laravel-pack/shim.js?t="+pageShimToken(t, b), nil)).Body.String()
		if !strings.Contains(shim, `"`+name+`"`) {
			t.Errorf("the shim does not carry the name %q", name)
		}
		names[name] = true
	}
	if len(names) != 2 {
		t.Errorf("two starts used the same name: %v", names)
	}
}

func htmlApp() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><head></head></html>")
	})
}

func TestTheShimLoadsOnceForEachPageAndOnlyForItsOrigin(t *testing.T) {
	b, _ := newTestBridge(t, htmlApp())
	token := pageShimToken(t, b)

	w := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost/_laravel-pack/shim.js?t="+token, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("shim = %d, want 200", w.Code)
	}
	if got := w.Header().Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
		t.Errorf("Cross-Origin-Resource-Policy = %q, want same-origin", got)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	script := w.Body.String()
	if !strings.Contains(script, `"`+b.secret+`"`) || strings.Contains(script, "__PAGE_SECRET__") {
		t.Errorf("the shim does not carry the page secret")
	}

	again := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost/_laravel-pack/shim.js?t="+token, nil))
	if again.Code != http.StatusForbidden {
		t.Errorf("the same token again = %d, want 403", again.Code)
	}
}

func TestAWorkerGetsWorkerJSOnceForItsToken(t *testing.T) {
	var seen string
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.RequestURI()
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = io.WriteString(w, "postMessage(1)")
	}))
	token := serve(b, fetch(b, http.MethodPost, "/_laravel-pack/worker", nil)).Body.String()

	w := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost/worker.js?v=2&_laravel_pack_worker="+token, nil))
	if !strings.HasPrefix(w.Body.String(), "// The bridge puts this script first") || !strings.Contains(w.Body.String(), b.secret) {
		t.Errorf("worker script = %.80q, want worker.js with the page secret first", w.Body)
	}
	if got := w.Header().Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
		t.Errorf("Cross-Origin-Resource-Policy = %q, want same-origin", got)
	}
	if seen != "/worker.js?v=2" {
		t.Errorf("the app got %q, want /worker.js?v=2: the mark is the bridge's", seen)
	}

	again := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost/worker.js?_laravel_pack_worker="+token, nil))
	if strings.Contains(again.Body.String(), b.secret) {
		t.Errorf("the same token loaded worker.js again")
	}
}

func TestATokenOfOneKindDoesNotLoadTheOther(t *testing.T) {
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = io.WriteString(w, "x")
	}))
	worker := serve(b, fetch(b, http.MethodPost, "/_laravel-pack/worker", nil)).Body.String()
	if w := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost/_laravel-pack/shim.js?t="+worker, nil)); w.Code != http.StatusForbidden {
		t.Errorf("shim with a worker token = %d, want 403", w.Code)
	}
	if w := serve(b, httptest.NewRequest(http.MethodPost, "wails://localhost/_laravel-pack/worker", nil)); w.Code != http.StatusForbidden {
		t.Errorf("a worker token with no page secret = %d, want 403", w.Code)
	}
}

func TestTheAppGetsTheRequestOfItsOwnOrigin(t *testing.T) {
	var got *http.Request
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r })
	for _, drop := range []bool{false, true} {
		b, _ := newTestBridge(t, app, func(o *options) { o.dropConditional = drop })
		r := fetch(b, http.MethodGet, "/notes", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		r.Header.Set("If-None-Match", `"v1"`)
		r.Header.Set("Origin", "wails://localhost")
		r.Header.Set("Referer", "wails://localhost/home")
		serve(b, r)

		if got.Host != "localhost" || got.URL.String() != "http://localhost/notes" {
			t.Errorf("app URL = %s on host %s, want http://localhost/notes", got.URL, got.Host)
		}
		if got.Header.Get("Accept-Encoding") != "" {
			t.Errorf("Accept-Encoding = %q, want none: the bridge reads the page", got.Header.Get("Accept-Encoding"))
		}
		if has := got.Header.Get("If-None-Match") != ""; has == drop {
			t.Errorf("dropConditional %v: If-None-Match is there: %v", drop, has)
		}
		if got.Header.Get("Origin") != "http://localhost" || got.Header.Get("Referer") != "http://localhost/home" {
			t.Errorf("Origin %q, Referer %q, want the app origin", got.Header.Get("Origin"), got.Header.Get("Referer"))
		}
		if got.Header.Get("Sec-Fetch-Site") != "same-origin" || got.Header.Get(secretHeader) != "" {
			t.Errorf("Sec-Fetch-Site %q, secret %q: want same-origin, and no secret", got.Header.Get("Sec-Fetch-Site"), got.Header.Get(secretHeader))
		}
	}
}

func TestARequestWithAWrongSecretIsNotSameOrigin(t *testing.T) {
	var got *http.Request
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r }))
	r := httptest.NewRequest(http.MethodPost, "wails://localhost/notes", nil)
	r.Header.Set(secretHeader, "guess")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	serve(b, r)
	if got.Header.Get("Sec-Fetch-Site") != "" {
		t.Errorf("Sec-Fetch-Site = %q, want none", got.Header.Get("Sec-Fetch-Site"))
	}
}

func TestIsPageLoad(t *testing.T) {
	for _, c := range []struct {
		headers map[string]string
		want    bool
	}{
		{map[string]string{"Sec-Fetch-Mode": "navigate"}, true},
		{map[string]string{"Sec-Fetch-Mode": "cors", "Accept": "text/html"}, false},
		{map[string]string{"Accept": "text/html"}, true},
		{map[string]string{"Accept": "text/html", "X-Inertia": "true"}, false},
		{map[string]string{"Accept": "text/html", "X-Requested-With": "XMLHttpRequest"}, false},
		{map[string]string{"Accept": "text/html", secretHeader: "s"}, false},
		{map[string]string{"Accept": "application/json"}, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for k, v := range c.headers {
			r.Header.Set(k, v)
		}
		if got := isPageLoad(r); got != c.want {
			t.Errorf("isPageLoad(%v) = %v, want %v", c.headers, got, c.want)
		}
	}
}

func inertiaAway(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Inertia-Location", "https://github.com/login")
	w.WriteHeader(http.StatusConflict)
}

func TestAnInertiaVisitToAnotherSiteOpensTheBrowser(t *testing.T) {
	b, h := newTestBridge(t, http.HandlerFunc(inertiaAway))
	location := serve(b, fetch(b, http.MethodGet, "/login/github", nil)).Header().Get("X-Inertia-Location")
	if !strings.HasPrefix(location, "/_laravel-pack/away?t=") {
		t.Fatalf("X-Inertia-Location = %q, want the bridge's away link", location)
	}
	if w := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost"+location, nil)); w.Code != http.StatusNoContent {
		t.Errorf("away = %d, want 204: the window stays", w.Code)
	}
	if _, _, browsers := h.calls(); len(browsers) != 1 || browsers[0] != "https://github.com/login" {
		t.Errorf("browser opened %v, want https://github.com/login", browsers)
	}
	if w := serve(b, httptest.NewRequest(http.MethodGet, "wails://localhost"+location, nil)); w.Code != http.StatusGone {
		t.Errorf("away again = %d, want 410", w.Code)
	}
}

func TestWithTheWindowPolicyAnInertiaVisitLeavesInTheWindow(t *testing.T) {
	b, _ := newTestBridge(t, http.HandlerFunc(inertiaAway), func(o *options) { o.externalLinks = config.LinksInWindow })
	if got := serve(b, fetch(b, http.MethodGet, "/login/github", nil)).Header().Get("X-Inertia-Location"); got != "https://github.com/login" {
		t.Errorf("X-Inertia-Location = %q, want it as the app sent it", got)
	}
}

func TestAPageLoadThatEndsOnAnotherSiteOpensTheBrowser(t *testing.T) {
	b, h := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/docs", http.StatusFound)
	}))
	if w := serve(b, pageLoad("/docs")); w.Code != http.StatusNoContent {
		t.Errorf("page load = %d, want 204", w.Code)
	}
	if _, _, browsers := h.calls(); len(browsers) != 1 || browsers[0] != "https://example.com/docs" {
		t.Errorf("browser opened %v", browsers)
	}
}

// An open redirect of the app must not run a script on the page origin.
func TestARedirectRunsNoScript(t *testing.T) {
	for _, policy := range []config.LinkPolicy{config.LinksInBrowser, config.LinksInWindow} {
		for _, target := range []string{
			"javascript:alert(1)",
			"JavaScript:alert(1)",
			"java\tscript:alert(1)",
			"https://example.com/</script><script>alert(1)</script>",
			"/notes?q=</script><script>alert(1)</script>",
		} {
			b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", target)
				w.WriteHeader(http.StatusFound)
			}), func(o *options) { o.externalLinks = policy })
			w := serve(b, pageLoad("/go"))
			body := w.Body.String()
			if strings.Contains(strings.ToLower(body), "script:") || strings.Count(strings.ToLower(body), "<script") > 1 || strings.Contains(strings.ToLower(body), "</script><") {
				t.Errorf("%s, Location %q: page %d %q runs the target as script", policy, target, w.Code, body)
			}
		}
	}
}

func TestAServiceWorkerIsRefused(t *testing.T) {
	called := false
	b, _ := newTestBridge(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	r := httptest.NewRequest(http.MethodGet, "wails://localhost/sw.js", nil)
	r.Header.Set("Service-Worker", "script")
	if w := serve(b, r); w.Code != http.StatusForbidden || called {
		t.Errorf("service worker script = %d, app called %v: want 403 and no call", w.Code, called)
	}
}

func TestAnAttachmentIsSavedWhereTheEndUserSays(t *testing.T) {
	b, h := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="report.csv"`)
		_, _ = io.WriteString(w, "a,b\n")
	}))
	h.saveTo = filepath.Join(t.TempDir(), "saved.csv")

	if w := serve(b, pageLoad("/report")); w.Code != http.StatusNoContent {
		t.Errorf("page load = %d, want 204: the page stays", w.Code)
	}
	if len(h.saved) != 1 || h.saved[0] != "report.csv" {
		t.Errorf("save dialog for %v, want report.csv", h.saved)
	}
	if data, err := os.ReadFile(h.saveTo); err != nil || string(data) != "a,b\n" {
		t.Errorf("saved file = %q, %v", data, err)
	}
}

func TestShutdownDoesNotWaitForAnOpenSaveDialog(t *testing.T) {
	b, h := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="report.csv"`)
		_, _ = io.WriteString(w, "a,b\n")
	}))
	h.dialog = make(chan struct{})
	t.Cleanup(func() { close(h.dialog) })

	served := make(chan int, 1)
	go func() { served <- serve(b, pageLoad("/report")).Code }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.mu.Lock()
		opened := len(h.saved) == 1
		h.mu.Unlock()
		if opened {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the save dialog did not open")
		}
		time.Sleep(10 * time.Millisecond)
	}

	start := time.Now()
	b.shutdown(30 * time.Second)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("shutdown took %s: it waited for the dialog", took)
	}
	if code := <-served; code != http.StatusNoContent {
		t.Errorf("page load = %d, want 204 with nothing saved", code)
	}
}

func TestALinkOfThePageOpensANewWindowOfTheApp(t *testing.T) {
	b, h := newTestBridge(t, http.NotFoundHandler())
	serve(b, fetch(b, http.MethodPost, "/_laravel-pack/window/open?path="+"%2Fnotes%3Fpage%3D2", nil))
	serve(b, fetch(b, http.MethodPost, "/_laravel-pack/window/open?path=https%3A%2F%2Fexample.com%2F", nil))
	if _, windows, _ := h.calls(); len(windows) != 1 || windows[0] != "/notes?page=2" {
		t.Errorf("windows %v, want only /notes?page=2", windows)
	}
}

func TestTheBridgeRoutesNeedThePageSecret(t *testing.T) {
	b, h := newTestBridge(t, http.NotFoundHandler())
	for _, route := range []string{"cookie", "ws/open?path=/x", "events/open?path=/x", "window/open?path=/x", "window/external?url=https%3A%2F%2Fexample.com", "download?path=/x", "worker"} {
		r := httptest.NewRequest(http.MethodPost, "wails://localhost/_laravel-pack/"+route, nil)
		if w := serve(b, r); w.Code != http.StatusForbidden {
			t.Errorf("%s with no secret = %d, want 403", route, w.Code)
		}
	}
	if _, windows, browsers := h.calls(); len(windows)+len(browsers) != 0 {
		t.Errorf("the host was called: %v %v", windows, browsers)
	}
}

func BenchmarkAFetchThroughTheBridge(b *testing.B) {
	br, _ := newTestBridge(b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	for b.Loop() {
		serve(br, fetch(br, http.MethodGet, "/notes", nil))
	}
}

func BenchmarkAPageWithTheShimThroughTheBridge(b *testing.B) {
	page := "<!doctype html><html><head><title>t</title></head><body>" + strings.Repeat("<p>line of the page</p>", 2000) + "</body></html>"
	br, _ := newTestBridge(b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, page)
	}))
	b.SetBytes(int64(len(page)))
	for b.Loop() {
		serve(br, pageLoad("/"))
	}
}

func TestAFetchStopsAfterTenRedirects(t *testing.T) {
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	if w := serve(b, fetch(b, http.MethodGet, "/loop", nil)); w.Code != http.StatusBadGateway {
		t.Errorf("fetch of a redirect loop = %d %q, want 502", w.Code, w.Body)
	}
}

func TestAServiceWorkerCannotReachTheBridgeRoutes(t *testing.T) {
	b, _ := newTestBridge(t, htmlApp())
	r := httptest.NewRequest(http.MethodPost, "wails://localhost/_laravel-pack/worker", nil)
	r.Header.Set(secretHeader, b.secret)
	r.Header.Set("Service-Worker", "script")
	if w := serve(b, r); w.Code != http.StatusForbidden {
		t.Errorf("worker route from a service worker = %d, want 403", w.Code)
	}
}
