package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// The bridge serves each request of the window to the app's handler, with no
// port. See docs/window-protocol.md. On a custom scheme the webview keeps no
// cookie, does not follow a redirect, sends no Sec-Fetch-Site header, and has
// no WebSocket. The bridge does these parts of a browser:
//
//   - It keeps the cookies (jar.go).
//   - It follows a redirect inside the app. For a page load it sends a small
//     page that loads the target, so the address of the page is the target.
//   - It sets Sec-Fetch-Site: same-origin on a request from a page of the
//     window, so the framework's CSRF check passes.
//   - It puts the shim in each page (inject.go), and worker.js in each worker.
//   - It runs the WebSockets and event streams of a page (channel.go).
//   - It sends a link to another site to the end user's browser, opens a new
//     window, and saves a download, through the host.

const (
	bridgePath = "/_laravel-pack/"
	maxHops    = 10
	// secretHeader carries the page secret.
	secretHeader = "X-Laravel-Pack-Page"
	// cookiesHeader gives the shim the cookies that JS may read, after each
	// response.
	cookiesHeader = "X-Laravel-Pack-Cookies"
	// streamHeader marks a fetch that can take its body in lines, on the
	// message binding. Its value is the page's ID.
	streamHeader = "X-Laravel-Pack-Stream"
	// bodyHeader names the channel that carries the rest of a body that the
	// app flushed.
	bodyHeader = "X-Laravel-Pack-Body"
	// workerMark is the query parameter that the shim adds to the script of a
	// worker, with a token that works once.
	workerMark = "_laravel_pack_worker"
	// replayLimit is how much of a request body the bridge keeps, to send it
	// again after a 307 or 308. The app reads the body as a stream.
	replayLimit = 1 << 20
)

var debug = os.Getenv("LARAVEL_PACK_BRIDGE_DEBUG") != ""

// host is what the bridge needs from the webview library.
type host interface {
	// exec runs js in each window.
	exec(js string)
	// openWindow opens a new window of the app on path.
	openWindow(path string)
	// openBrowser opens url in the end user's browser.
	openBrowser(url string)
	// saveFile asks the end user where to save a file called name. It
	// returns "" when the end user cancels.
	saveFile(name string) (string, error)
}

// options are what differ for each platform and config.
type options struct {
	appOrigin, pageOrigin string
	binding               binding
	// dropConditional removes If-None-Match and If-Modified-Since, so the app
	// sends no 304.
	dropConditional bool
	externalLinks   config.LinkPolicy
}

type bridge struct {
	app  http.Handler
	opt  options
	host host
	// secret is in the shim of each page, and the shim sends it with each
	// fetch and XHR. Inertia sends neither Origin nor Referer, so this is how
	// the bridge knows that a page of the window sent a request.
	secret string
	// hook is the name of the page's object that the host calls. It is new
	// on each start, so a page of another site can't define it.
	hook   string
	jar    *jar
	base   *url.URL // the app origin
	page   *url.URL // the page origin
	tokens tokens
	away   tokens
	// channels holds each open channel, by id.
	channels sync.Map
	nextID   atomic.Uint64

	// stopping ends the channels and event streams when the app stops, as
	// the framework's server ends its event streams. ending ends every request
	// still running at the shutdown deadline.
	stopping, ending context.Context
	stop, end        context.CancelFunc
	running          sync.WaitGroup
}

func newBridge(app http.Handler, jar *jar, h host, opt options) *bridge {
	base, err := url.Parse(opt.appOrigin)
	if err != nil {
		panic(err)
	}
	page, err := url.Parse(opt.pageOrigin)
	if err != nil {
		panic(err)
	}
	b := &bridge{app: app, opt: opt, host: h, jar: jar, base: base, page: page, secret: rand.Text(), hook: "laravelPack" + rand.Text()}
	b.stopping, b.stop = context.WithCancel(context.Background())
	b.ending, b.end = context.WithCancel(context.Background())
	jar.changed = b.cookiesChanged
	return b
}

// shutdown ends the channels and streams at once, then waits for the other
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
		log.Printf("laravel-pack: requests still running after %s are cut off", timeout)
		b.end()
		<-done
	}
	b.jar.close()
}

func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.running.Add(1)
	defer b.running.Done()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(b.ending, cancel)()
	r = r.WithContext(ctx)

	// A service worker can't run on a custom scheme in WebKit. In WebView2 it
	// could, and would serve the page from its cache, past the bridge.
	if r.Header.Get("Service-Worker") != "" {
		http.Error(w, "service workers can't run in this app's window", http.StatusForbidden)
		return
	}
	rest, ours := strings.CutPrefix(r.URL.Path, bridgePath)
	if !ours {
		b.serveApp(w, r, cancel)
		return
	}
	if rest == "shim.js" {
		b.serveShim(w, r)
		return
	}
	if rest == "away" {
		b.serveAway(w, r)
		return
	}
	if r.Method != http.MethodPost || !b.fromPage(r) {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	query := r.URL.Query()
	switch {
	case rest == "cookie":
		b.serveCookie(w, r)
	case strings.HasPrefix(rest, "ws/"), strings.HasPrefix(rest, "events/"), rest == "body/close", rest == "page/leave":
		b.serveChannel(w, r, rest)
	case rest == "window/open":
		if target := b.internal(query.Get("path")); target != nil {
			b.host.openWindow(target.RequestURI())
		}
		w.WriteHeader(http.StatusNoContent)
	case rest == "window/external":
		if web(query.Get("url")) {
			b.host.openBrowser(query.Get("url"))
		}
		w.WriteHeader(http.StatusNoContent)
	case rest == "download":
		b.serveDownload(w, r)
	case rest == "worker":
		// The shim asks for a token before it starts a worker, so the
		// bridge puts worker.js, with the page secret, in that script only.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, b.tokens.issue(workerToken))
	default:
		http.NotFound(w, r)
	}
}

// web reports whether target is an http or https URL, the only kind the
// bridge opens in the end user's browser.
func web(target string) bool {
	u, err := url.Parse(target)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (b *bridge) serveApp(w http.ResponseWriter, r *http.Request, cancel context.CancelFunc) {
	fromPage := b.fromPage(r)
	page := isPageLoad(r)
	query := r.URL.Query()
	worker := b.takeToken(query.Get(workerMark), workerToken)
	query.Del(workerMark)
	if debug {
		log.Printf("bridge: %s %s origin=%q accept=%q page=%v worker=%v", r.Method, r.URL.Path, r.Header.Get("Origin"), r.Header.Get("Accept"), page, worker)
	}

	// A fetch of the page can take the rest of a body that the app flushes
	// in lines, on the message binding: the webview gives the page only a
	// whole response. The app's request then outlives this one.
	pageID := r.Header.Get(streamHeader)
	_, messages := b.opt.binding.(messageBinding)
	lines := pageID != "" && messages && fromPage && !page && !worker
	var unlink func() bool
	if lines {
		ctx, stop := context.WithCancel(context.WithoutCancel(r.Context()))
		stopEnding := context.AfterFunc(b.ending, stop)
		// Until the body goes in lines, the webview's cancel ends the app's
		// request too.
		unlink = context.AfterFunc(r.Context(), stop)
		cancel = func() {
			unlink()
			stopEnding()
			stop()
		}
		r = r.WithContext(ctx)
	}
	inLines := false
	defer func() {
		if lines && !inLines {
			cancel()
		}
	}()

	body := &replay{body: r.Body}
	method, target := r.Method, &url.URL{Path: r.URL.Path, RawQuery: query.Encode()}
	for hop := 0; ; hop++ {
		req, err := b.request(r, method, target, body.reader(), fromPage)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out := &capture{bridge: b, out: w, header: http.Header{}, path: target.Path, page: page, worker: worker, cancel: cancel}
		if lines {
			out.lines = &bodyLines{page: pageID, switched: make(chan struct{}), unlink: unlink}
			if inLines = b.serveInLines(out, req); inLines {
				return
			}
		} else {
			b.app.ServeHTTP(out, req)
		}
		out.finish()
		if debug {
			log.Printf("bridge: %s %s -> %d", method, target.Path, out.status)
		}

		switch {
		case out.leave != "":
			b.leaveApp(w, out.leave)
			return
		case out.redirect == nil:
			return
		}
		if !page && hop == maxHops {
			http.Error(w, "too many redirects", http.StatusBadGateway)
			return
		}
		if page {
			// The page loads the target itself, so its address is the target.
			goTo(w, out.redirect.RequestURI())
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

// leaveApp answers a page load that ends on another site, by the link
// policy: the end user's browser opens it and the window stays, or the window
// goes there.
func (b *bridge) leaveApp(w http.ResponseWriter, target string) {
	// A javascript: URL would run on the page origin. url.Parse lowercases
	// the scheme, and refuses the control bytes that a browser skips.
	if u, err := url.Parse(target); err != nil || u.Scheme == "javascript" {
		http.Error(w, "the app sent the window to a URL that runs a script", http.StatusBadGateway)
		return
	}
	if !b.toBrowser(target) {
		goTo(w, target)
		return
	}
	b.host.openBrowser(target)
	w.WriteHeader(http.StatusNoContent)
}

// toBrowser reports whether target, a URL of another site, opens in the end
// user's browser by the link policy.
func (b *bridge) toBrowser(target string) bool {
	return b.opt.externalLinks.Browser() && web(target)
}

// serveAway opens a URL that the bridge put in X-Inertia-Location. Inertia
// sets location to it, which the shim can't catch.
func (b *bridge) serveAway(w http.ResponseWriter, r *http.Request) {
	target, ok := b.away.take(r.URL.Query().Get("t"))
	if !ok {
		http.Error(w, "this link has expired", http.StatusGone)
		return
	}
	b.leaveApp(w, target)
}

// goTo sends a page that goes to target. JSON escapes <, > and &, so the
// target can't end the script.
func goTo(w http.ResponseWriter, target string) {
	quoted, err := json.Marshal(target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "<!doctype html><script>location.replace(%s)</script>", quoted)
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

// request makes the request that the app gets: on the app origin, with the
// jar's cookies.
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
	req.Header.Del(streamHeader)
	req.Header.Del("Cookie")
	// Compression saves nothing inside one process, and the bridge must read
	// an HTML page to put the shim in it.
	req.Header.Del("Accept-Encoding")
	if b.opt.dropConditional {
		req.Header.Del("If-None-Match")
		req.Header.Del("If-Modified-Since")
	}
	if cookies := b.jar.header(u.Path); cookies != "" {
		req.Header.Set("Cookie", cookies)
	}
	if origin := req.Header.Get("Origin"); origin == b.opt.pageOrigin {
		req.Header.Set("Origin", b.opt.appOrigin)
	}
	if referer := req.Header.Get("Referer"); strings.HasPrefix(referer, b.opt.pageOrigin+"/") {
		req.Header.Set("Referer", b.opt.appOrigin+strings.TrimPrefix(referer, b.opt.pageOrigin))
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
	return r.Header.Get("Origin") == b.opt.pageOrigin
}

// isPageLoad reports whether r loads a page or a frame, and is not fetch or
// XHR. WebView2 sends Sec-Fetch-Mode. WebKit sends none on a custom scheme,
// so then the bridge reads the other headers.
func isPageLoad(r *http.Request) bool {
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" {
		return mode == "navigate"
	}
	if r.Header.Get("X-Inertia") != "" || r.Header.Get("X-Requested-With") != "" || r.Header.Get(secretHeader) != "" {
		return false
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// internal returns the path of a URL of the page origin or the app origin,
// or nil for another origin.
func (b *bridge) internal(location string) *url.URL {
	u, err := b.base.Parse(location)
	if err != nil {
		return nil
	}
	for _, origin := range []*url.URL{b.base, b.page} {
		if strings.EqualFold(u.Scheme, origin.Scheme) && strings.EqualFold(u.Host, origin.Host) {
			return &url.URL{Path: u.Path, RawQuery: u.RawQuery, Fragment: u.Fragment}
		}
	}
	return nil
}

// capture stands between the app and the webview. It takes the cookies, holds
// back a redirect, puts the shim in an HTML page and worker.js in a worker's
// script, and saves a download. Any other response goes straight through, so
// a stream stays a stream.
type capture struct {
	bridge *bridge
	out    http.ResponseWriter
	header http.Header
	path   string
	page   bool
	worker bool
	cancel context.CancelFunc
	// download is the file name when the response is a download to save, and
	// "" when not. forceDownload saves any response.
	download      string
	forceDownload bool

	// lines is set when the rest of a flushed body may go in lines. See
	// body.go.
	lines *bodyLines

	status   int
	wrote    bool
	mode     captureMode
	inject   *injector
	file     *os.File
	redirect *url.URL
	leave    string
	unhook   func() bool
}

type captureMode int

const (
	pass captureMode = iota
	drop
	scan
	save
)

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
			c.redirect, c.mode = target, drop
			return
		}
		if c.page {
			c.leave, c.mode = location, drop
			return
		}
	}
	if value := c.header.Get("Location"); value != "" {
		if target := c.bridge.internal(value); target != nil {
			c.header.Set("Location", target.String())
		}
	}
	if value := c.header.Get("X-Inertia-Location"); value != "" {
		if target := c.bridge.internal(value); target != nil {
			c.header.Set("X-Inertia-Location", target.String())
		} else if c.bridge.toBrowser(value) {
			c.header.Set("X-Inertia-Location", bridgePath+"away?t="+c.bridge.away.issue(value))
		}
	}

	kind := c.header.Get("Content-Type")
	if name := c.downloadName(status); name != "" {
		c.startDownload(name)
		return
	}
	switch {
	case c.page && strings.HasPrefix(kind, "text/html") && c.header.Get("Content-Encoding") == "":
		c.mode = scan
		c.inject = &injector{tag: c.bridge.shimTag(cspNonce(c.header))}
		return
	case c.worker && strings.Contains(kind, "javascript"):
		c.header.Del("Content-Length")
		c.header.Set("Cache-Control", "no-store")
		c.header.Set("Cross-Origin-Resource-Policy", "same-origin")
		c.header.Set("X-Content-Type-Options", "nosniff")
		copyHeader(c.out.Header(), c.header)
		c.out.WriteHeader(status)
		_, _ = io.WriteString(c.out, strings.ReplaceAll(workerShim, "__PAGE_SECRET__", c.bridge.secret)+"\n")
		return
	case strings.HasPrefix(kind, "text/event-stream"):
		// The app stops: the stream ends, as on the framework's server.
		c.unhook = context.AfterFunc(c.bridge.stopping, c.cancel)
	}
	if c.lines != nil {
		// Until the app flushes, the answer may still carry the name of the
		// channel of the rest.
		c.lines.holding = true
		return
	}
	copyHeader(c.out.Header(), c.header)
	c.out.WriteHeader(status)
}

// downloadName returns the file name of a response to save, or "".
func (c *capture) downloadName(status int) string {
	if status < 200 || status > 299 {
		return ""
	}
	disposition, params, _ := mime.ParseMediaType(c.header.Get("Content-Disposition"))
	if c.forceDownload {
		return cmpOr(c.download, params["filename"], path.Base(c.path))
	}
	if c.page && disposition == "attachment" {
		return cmpOr(params["filename"], path.Base(c.path))
	}
	return ""
}

func cmpOr(values ...string) string {
	for _, v := range values {
		if v != "" && v != "/" && v != "." {
			return v
		}
	}
	return "download"
}

// startDownload asks the end user where to save the file, and writes the
// body there. The page stays where it is.
func (c *capture) startDownload(name string) {
	c.mode = drop
	target, err := c.chooseFile(name)
	if err != nil {
		log.Printf("laravel-pack: save %s: %v", name, err)
	}
	if target != "" {
		file, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			log.Printf("laravel-pack: save %s: %v", name, err)
		} else {
			c.file, c.mode = file, save
		}
	}
	c.out.Header().Set(cookiesHeader, c.header.Get(cookiesHeader))
	c.out.WriteHeader(http.StatusNoContent)
}

// chooseFile asks the end user where to save the file. A window that closes
// stops the wait, so the dialog does not hold the shutdown.
func (c *capture) chooseFile(name string) (string, error) {
	type choice struct {
		target string
		err    error
	}
	chosen := make(chan choice, 1)
	go func() {
		target, err := c.bridge.host.saveFile(name)
		chosen <- choice{target, err}
	}()
	select {
	case got := <-chosen:
		return got.target, got.err
	case <-c.bridge.stopping.Done():
		return "", nil
	}
}

func (c *capture) Write(p []byte) (int, error) {
	if !c.wrote {
		c.WriteHeader(http.StatusOK)
	}
	switch c.mode {
	case drop:
		return len(p), nil
	case save:
		return c.file.Write(p)
	case scan:
		if ready := c.inject.add(p, false); ready {
			c.flushScan()
		}
		return len(p), nil
	}
	if c.lines != nil {
		if n, done, err := c.writeLines(p); done {
			return n, err
		}
	}
	return c.out.Write(p)
}

// flushScan puts the shim in the part of the page that the bridge has read,
// sends it, and lets the rest of the page stream.
func (c *capture) flushScan() {
	c.header.Del("Content-Length")
	// The shim's token works once, so the page must not come from a cache.
	c.header.Set("Cache-Control", "no-store")
	copyHeader(c.out.Header(), c.header)
	c.out.WriteHeader(c.status)
	_, _ = c.out.Write(c.inject.page())
	c.mode = pass
}

func (c *capture) Flush() {
	if c.lines != nil && c.lines.holding {
		// A body with a length is finite: it goes whole, as a file does.
		if c.header.Get("Content-Length") != "" {
			c.release()
		} else {
			c.switchToLines()
			return
		}
	}
	if c.lines != nil && c.lines.sender != nil {
		// Each write goes in a line at once, and out is the webview's no
		// more.
		return
	}
	if c.mode == scan {
		// A page that flushes streams: put the shim in now.
		c.flushScan()
	}
	if c.mode == pass && c.wrote {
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
	if c.lines != nil && c.lines.holding {
		c.release()
	}
	switch c.mode {
	case scan:
		c.flushScan()
	case save:
		if err := c.file.Close(); err != nil {
			log.Printf("laravel-pack: save %s: %v", c.file.Name(), err)
		}
	}
}

func copyHeader(dst, src http.Header) {
	for name, values := range src {
		dst[name] = values
	}
}

// callPage returns the script that calls method of the page's hook with args,
// if the page has the hook.
func callPage(hook, method, args string) string {
	return fmt.Sprintf("window[%q]&&window[%q].%s(%s)", hook, hook, method, args)
}

// visibleCookies returns the cookies that JS may read, as URL-escaped JSON,
// so it fits in a header and in a JS string.
func (b *bridge) visibleCookies() string {
	data, _ := json.Marshal(b.jar.visible())
	return url.QueryEscape(string(data))
}

// cookiesChanged gives each window the cookies that JS may read, so a cookie
// that one window sets reaches the others.
func (b *bridge) cookiesChanged() {
	b.host.exec(callPage(b.hook, "cookies", fmt.Sprintf("%q", b.visibleCookies())))
}

// serveCookie keeps a cookie that a page set with document.cookie or
// cookieStore. The query gives the page's path.
func (b *bridge) serveCookie(w http.ResponseWriter, r *http.Request) {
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

// serveDownload saves the answer to a GET of path, for a link with the
// download attribute. The webview would not save it from a custom scheme.
func (b *bridge) serveDownload(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	target := b.internal(query.Get("path"))
	if target == nil {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	req, err := b.request(r, http.MethodGet, &url.URL{Path: target.Path, RawQuery: target.RawQuery}, nil, true)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Header.Set("Accept", "*/*")
	out := &capture{bridge: b, out: w, header: http.Header{}, path: target.Path, download: query.Get("name"), forceDownload: true}
	b.app.ServeHTTP(out, req)
	out.finish()
}
