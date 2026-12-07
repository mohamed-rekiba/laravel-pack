package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// PROTOTYPE: the bridge serves each request of the window straight to the
// app's handler, with no port. The webview loads the app from the custom
// scheme wails://localhost. On that scheme the webview keeps no cookie, does
// not follow a redirect, sends no Sec-Fetch-Site header, and has no
// WebSocket. The bridge does these parts of a browser:
//
//   - It keeps the cookies (jar.go).
//   - It follows a redirect inside the window's origin. For a page load it
//     sends a small page that loads the target, so the address of the page is
//     the target. A page load that redirects to another origin gets the same
//     small page.
//   - It sets Sec-Fetch-Site: same-origin when the request comes from a page
//     of the window, so the framework's CSRF check passes.
//   - It puts a script first in each HTML page (shim.js), and in each worker
//     of the window's origin (worker.js).
//   - It runs a WebSocket of the page through itself (socket.go).
//
// The app sees the origin appOrigin, so APP_URL is appOrigin.

const (
	appOrigin  = "http://localhost"
	pageOrigin = "wails://localhost"
	bridgePath = "/_laravel-pack/"
	maxHops    = 10
	// secretHeader carries the bridge's page secret.
	secretHeader = "X-Laravel-Pack-Page"
	// cookiesHeader gives the shim the cookies that JS may read, after each
	// response.
	cookiesHeader = "X-Laravel-Pack-Cookies"
	// workerMark is the query parameter that the shim adds to the script of a
	// worker.
	workerMark = "_laravel_pack_worker"
	// replayLimit is how much of a request body the bridge keeps, to send it
	// again after a 307 or 308. The app reads the body as a stream.
	replayLimit = 1 << 20
)

var (
	//go:embed shim.js
	shim string
	//go:embed worker.js
	workerShim string
)

var debug = os.Getenv("LARAVEL_PACK_BRIDGE_DEBUG") != ""

type bridge struct {
	app http.Handler
	// secret is in the shim of each page, and the shim sends it with each
	// fetch and XHR. Inertia sends neither Origin nor Referer, so this is how
	// the bridge knows that a page of the window sent a request.
	secret  string
	jar     *jar
	base    *url.URL
	sockets sync.Map // id -> *socket
	nextID  atomic.Uint64

	// stopping ends the streams and sockets when the app stops, as the
	// framework's server ends its event streams. ending ends every request
	// still running at the shutdown deadline.
	stopping, ending context.Context
	stop, end        context.CancelFunc
	running          sync.WaitGroup
}

func newBridge(app http.Handler, jar *jar) *bridge {
	base, _ := url.Parse(appOrigin)
	b := &bridge{app: app, jar: jar, base: base, secret: rand.Text()}
	b.stopping, b.stop = context.WithCancel(context.Background())
	b.ending, b.end = context.WithCancel(context.Background())
	return b
}

// shutdown ends the streams and sockets at once, then waits for the other
// requests until timeout, and ends those still running.
func (b *bridge) shutdown(timeout time.Duration) {
	b.stop()
	done := make(chan struct{})
	go func() {
		b.running.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		log.Printf("bridge: requests still running after %s are cut off", timeout)
		b.end()
		<-done
	}
}

func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.running.Add(1)
	defer b.running.Done()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(b.ending, cancel)()
	r = r.WithContext(ctx)

	switch {
	case r.URL.Path == bridgePath+"cookie":
		b.serveCookie(w, r)
	case strings.HasPrefix(r.URL.Path, bridgePath+"ws/"):
		b.serveSocket(w, r)
	default:
		b.serveApp(w, r, cancel)
	}
}

func (b *bridge) serveApp(w http.ResponseWriter, r *http.Request, cancel context.CancelFunc) {
	fromPage := b.fromPage(r)
	page := isPageLoad(r)
	query := r.URL.Query()
	worker := query.Has(workerMark)
	query.Del(workerMark)
	if debug {
		log.Printf("bridge: %s %s origin=%q referer=%q accept=%q page=%v worker=%v", r.Method, r.URL.RequestURI(), r.Header.Get("Origin"), r.Header.Get("Referer"), r.Header.Get("Accept"), page, worker)
	}

	body := &replay{body: r.Body}
	method, target := r.Method, &url.URL{Path: r.URL.Path, RawQuery: query.Encode()}
	for hop := 0; ; hop++ {
		req, err := b.request(r, method, target, body.reader(), fromPage)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out := &capture{bridge: b, out: w, header: http.Header{}, path: target.Path, page: page, worker: worker, cancel: cancel}
		b.app.ServeHTTP(out, req)
		out.finish()
		if debug {
			log.Printf("bridge: %s %s -> %d", method, target.RequestURI(), out.status)
		}

		switch {
		case out.leave != "":
			// A page load that ends on another origin: the page goes there.
			leave(w, out.leave)
			return
		case out.redirect == nil:
			return
		}
		if debug {
			log.Printf("bridge: %d %s -> %s", out.status, target.RequestURI(), out.redirect.RequestURI())
		}
		if page || hop == maxHops {
			// The page loads the target itself, so its address is the target.
			leave(w, out.redirect.RequestURI())
			return
		}
		// fetch and XHR follow a redirect, as a browser does. A 307 or 308
		// sends the body again.
		if out.status != http.StatusTemporaryRedirect && out.status != http.StatusPermanentRedirect {
			if method != http.MethodGet && method != http.MethodHead {
				method = http.MethodGet
			}
			body = &replay{}
		} else if !body.again() {
			http.Error(w, "the request body is too large to send again after a redirect", http.StatusBadGateway)
			return
		}
		target = out.redirect
	}
}

// leave sends a page that goes to target.
func leave(w http.ResponseWriter, target string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "<!doctype html><script>location.replace(%q)</script>", target)
}

// replay gives the app the request body as a stream, and keeps the first
// replayLimit bytes so a 307 or 308 can send it again.
type replay struct {
	body io.Reader
	kept bytes.Buffer
	over bool
	used bool
}

func (p *replay) reader() io.Reader {
	if p.body == nil {
		return nil
	}
	p.used = true
	return p
}

func (p *replay) Read(b []byte) (int, error) {
	n, err := p.body.Read(b)
	if !p.over {
		if p.kept.Len()+n > replayLimit {
			p.over = true
			p.kept.Reset()
		} else {
			p.kept.Write(b[:n])
		}
	}
	return n, err
}

// again makes the body ready to send once more. It reports false when the
// body was too large to keep.
func (p *replay) again() bool {
	if p.body == nil || !p.used {
		return true
	}
	// The app may not have read the whole body: read the rest first.
	if _, err := io.Copy(io.Discard, p); err != nil || p.over {
		return false
	}
	p.body, p.used = bytes.NewReader(slices.Clone(p.kept.Bytes())), false
	p.kept.Reset()
	return true
}

// request makes the request that the app gets: on appOrigin, with the jar's
// cookies.
func (b *bridge) request(r *http.Request, method string, target *url.URL, body io.Reader, fromPage bool) (*http.Request, error) {
	u := b.base.ResolveReference(target)
	req, err := http.NewRequestWithContext(r.Context(), method, u.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header = r.Header.Clone()
	if body == nil {
		req.Header.Del("Content-Type")
		req.Header.Del("Content-Length")
		req.ContentLength = 0
	} else {
		req.ContentLength = r.ContentLength
	}
	req.Host = b.base.Host
	req.RequestURI = u.RequestURI()
	req.RemoteAddr = "127.0.0.1:0"
	req.Header.Del(secretHeader)
	req.Header.Del("Cookie")
	if cookies := b.jar.header(u.Path); cookies != "" {
		req.Header.Set("Cookie", cookies)
	}
	if origin := req.Header.Get("Origin"); origin == pageOrigin {
		req.Header.Set("Origin", appOrigin)
	}
	if referer := req.Header.Get("Referer"); strings.HasPrefix(referer, pageOrigin+"/") {
		req.Header.Set("Referer", appOrigin+strings.TrimPrefix(referer, pageOrigin))
	}
	if fromPage {
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	} else {
		req.Header.Del("Sec-Fetch-Site")
	}
	return req, nil
}

// fromPage reports whether a page of the window sent r. Only then does the
// bridge say same-origin, so a framed page of another origin gets no pass.
func (b *bridge) fromPage(r *http.Request) bool {
	if sent := r.Header.Get(secretHeader); sent != "" {
		return subtle.ConstantTimeCompare([]byte(sent), []byte(b.secret)) == 1
	}
	// A form that a page of the window submits sends this Origin. WebKit
	// sends the Referer even under no-referrer, and a frame of another origin
	// can carry the window's page as its Referer, so the Referer counts for
	// nothing.
	return r.Header.Get("Origin") == pageOrigin
}

// isPageLoad reports whether r loads a page, and is not fetch or XHR. The
// webview sends no Sec-Fetch-Mode, so the bridge reads the other headers.
func isPageLoad(r *http.Request) bool {
	if r.Header.Get("X-Inertia") != "" || r.Header.Get("X-Requested-With") != "" || r.Header.Get(secretHeader) != "" {
		return false
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// internal returns the path of a Location in the window's origin, or nil for
// another origin.
func (b *bridge) internal(location string) *url.URL {
	u, err := b.base.Parse(location)
	if err != nil {
		return nil
	}
	if (u.Scheme == "http" && u.Host == b.base.Host) || (u.Scheme == "wails" && u.Host == "localhost") {
		return &url.URL{Path: u.Path, RawQuery: u.RawQuery, Fragment: u.Fragment}
	}
	return nil
}

// capture stands between the app and the webview. It takes the cookies, holds
// back a redirect, and puts the shim in an HTML page or a worker's script.
// Any other response goes straight through, so a stream stays a stream.
type capture struct {
	bridge *bridge
	out    http.ResponseWriter
	header http.Header
	path   string
	page   bool
	worker bool
	cancel context.CancelFunc

	status   int
	wrote    bool
	mode     int // 0 pass, 1 drop (redirect), 2 buffer (HTML or worker)
	buffer   bytes.Buffer
	redirect *url.URL
	leave    string
	unhook   func() bool
}

func (c *capture) Header() http.Header { return c.header }

func (c *capture) WriteHeader(status int) {
	if c.wrote {
		return
	}
	c.wrote, c.status = true, status
	c.bridge.jar.store(c.header.Values("Set-Cookie"), c.path)
	c.header.Del("Set-Cookie")
	c.header.Set(cookiesHeader, c.bridge.visibleCookies())

	if location := c.header.Get("Location"); status >= 300 && status < 400 && location != "" {
		if target := c.bridge.internal(location); target != nil {
			c.redirect, c.mode = target, 1
			return
		}
		if c.page {
			c.leave, c.mode = location, 1
			return
		}
	}
	for _, name := range []string{"Location", "X-Inertia-Location"} {
		if value := c.header.Get(name); value != "" {
			if target := c.bridge.internal(value); target != nil {
				c.header.Set(name, target.String())
			}
		}
	}
	kind := c.header.Get("Content-Type")
	if strings.HasPrefix(kind, "text/html") || c.worker && strings.Contains(kind, "javascript") {
		c.mode = 2
		return
	}
	if strings.HasPrefix(kind, "text/event-stream") {
		// The app stops: the stream ends, as on the framework's server.
		c.unhook = context.AfterFunc(c.bridge.stopping, c.cancel)
	}
	copyHeader(c.out.Header(), c.header)
	c.out.WriteHeader(status)
}

func (c *capture) Write(p []byte) (int, error) {
	if !c.wrote {
		c.WriteHeader(http.StatusOK)
	}
	switch c.mode {
	case 1:
		return len(p), nil
	case 2:
		return c.buffer.Write(p)
	}
	return c.out.Write(p)
}

func (c *capture) Flush() {
	if c.mode == 0 && c.wrote {
		if f, ok := c.out.(http.Flusher); ok {
			f.Flush()
		}
	}
}

func (c *capture) finish() {
	if c.unhook != nil {
		c.unhook()
	}
	if !c.wrote {
		c.WriteHeader(http.StatusOK)
	}
	if c.mode != 2 {
		return
	}
	var body []byte
	if c.worker {
		body = slices.Concat([]byte(strings.ReplaceAll(workerShim, "__PAGE_SECRET__", c.bridge.secret)+"\n"), c.buffer.Bytes())
	} else {
		body = withShim(c.buffer.Bytes(), c.bridge.secret, c.bridge.visibleCookies())
	}
	c.header.Del("Content-Length")
	copyHeader(c.out.Header(), c.header)
	c.out.WriteHeader(c.status)
	_, _ = c.out.Write(body)
}

// withShim puts the shim first in the page's head, so it runs before the
// page's own scripts.
func withShim(page []byte, secret, cookies string) []byte {
	script := strings.NewReplacer("__PAGE_SECRET__", secret, "__PAGE_COOKIES__", cookies).Replace(shim)
	tag := []byte("<script>" + script + "</script>")
	at := 0
	if i := bytes.Index(bytes.ToLower(page), []byte("<head")); i >= 0 {
		if j := bytes.IndexByte(page[i:], '>'); j >= 0 {
			at = i + j + 1
		}
	}
	return slices.Concat(page[:at], tag, page[at:])
}

func copyHeader(dst, src http.Header) {
	for name, values := range src {
		dst[name] = values
	}
}

// visibleCookies returns the cookies that JS may read, as URL-escaped JSON,
// so it fits in a header and in a JS string.
func (b *bridge) visibleCookies() string {
	data, _ := json.Marshal(b.jar.visible())
	return url.QueryEscape(string(data))
}

// serveCookie keeps a cookie that a page set with document.cookie or
// cookieStore. The query gives the page's path.
func (b *bridge) serveCookie(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !b.fromPage(r) {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	line, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	path := r.URL.Query().Get("path")
	if !strings.HasPrefix(path, "/") {
		path = "/"
	}
	b.jar.storeFromJS(string(line), path)
	w.Header().Set(cookiesHeader, b.visibleCookies())
	w.WriteHeader(http.StatusNoContent)
}
