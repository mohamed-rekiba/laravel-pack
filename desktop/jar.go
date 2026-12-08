package desktop

import (
	"cmp"
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// jar is the cookie jar for the one origin of the window. The webview keeps
// no cookie that a custom scheme sets, so the bridge keeps them here, by the
// rules of RFC 6265 for one host:
//
//   - A cookie is keyed by its name and path. Its path defaults to the
//     directory of the request's path, and a request gets only the cookies
//     whose path matches its own.
//   - A Domain other than localhost is refused, as a browser refuses a
//     cookie for another site. The window has one host, so each cookie is
//     host-only.
//   - The __Secure- and __Host- prefixes are checked. The origin is
//     localhost, which browsers treat as secure, so Secure is allowed.
//
// A cookie with an expiry is saved to a file, as a browser keeps it on disk.
// The file is encrypted with the app's key. The app may set a cookie on each
// response, so the jar saves at most once in saveDelay, and once on close. A
// cookie without an expiry lives until the app ends.
type jar struct {
	mu      sync.Mutex
	file    string
	seal    func(string) (string, error)
	cookies map[string]*stored
	dirty   bool
	timer   *time.Timer
	// changed is called, without the lock, when the cookies that JS may read
	// change.
	changed func()
}

// saveDelay is the longest time a changed cookie waits to be saved.
const saveDelay = 2 * time.Second

type stored struct {
	*http.Cookie
	Created time.Time
}

func openJar(file string, seal, open func(string) (string, error)) *jar {
	j := &jar{file: file, seal: seal, cookies: map[string]*stored{}}
	data, err := os.ReadFile(file)
	if err != nil {
		return j
	}
	plain, err := open(string(data))
	if err != nil {
		log.Printf("bridge: the cookie file can't be read, so the window starts with no cookies: %v", err)
		return j
	}
	var saved []*stored
	if err := json.Unmarshal([]byte(plain), &saved); err != nil {
		log.Printf("bridge: cookie file: %v", err)
		return j
	}
	for _, c := range saved {
		if c.Expires.After(time.Now()) {
			j.cookies[key(c.Name, c.Path)] = c
		}
	}
	return j
}

func key(name, path string) string { return name + "\x00" + path }

// store keeps the cookies of the Set-Cookie lines of a response to a request
// for path.
func (j *jar) store(lines []string, path string) {
	if len(lines) == 0 {
		return
	}
	j.update(func() bool {
		changed := false
		for _, line := range lines {
			changed = j.keep(line, path, false) || changed
		}
		return changed
	})
}

// update runs change with the lock, and when it reports a change, saves the
// jar later and calls changed if the cookies that JS may read are not the
// same.
func (j *jar) update(change func() bool) {
	j.mu.Lock()
	before := j.visibleLocked()
	if !change() {
		j.mu.Unlock()
		return
	}
	j.dirty = true
	if j.timer == nil {
		j.timer = time.AfterFunc(saveDelay, j.flush)
	}
	same := slices.EqualFunc(before, j.visibleLocked(), maps.Equal)
	j.mu.Unlock()
	if !same && j.changed != nil {
		j.changed()
	}
}

// flush saves the jar when it changed.
func (j *jar) flush() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.timer = nil
	if j.dirty {
		j.save()
		j.dirty = false
	}
}

// close saves what waits to be saved.
func (j *jar) close() {
	j.mu.Lock()
	if j.timer != nil {
		j.timer.Stop()
	}
	j.mu.Unlock()
	j.flush()
}

// storeFromJS keeps a cookie that a page at path set with document.cookie or
// cookieStore. As in a browser, JS cannot set HttpOnly, and cannot replace an
// HttpOnly cookie.
func (j *jar) storeFromJS(line, path string) {
	j.update(func() bool { return j.keep(line, path, true) })
}

// keep parses one Set-Cookie line and stores, replaces or deletes the cookie.
// It reports whether the jar changed. The caller holds the lock.
func (j *jar) keep(line, path string, fromJS bool) bool {
	c, err := http.ParseSetCookie(line)
	if err != nil {
		log.Printf("bridge: Set-Cookie %q: %v", line, err)
		return false
	}
	if fromJS && c.HttpOnly {
		return false
	}
	if c.Domain != "" && !strings.EqualFold(strings.TrimPrefix(c.Domain, "."), "localhost") {
		return false
	}
	if c.Path == "" || c.Path[0] != '/' {
		c.Path = defaultPath(path)
	}
	if strings.HasPrefix(c.Name, "__Secure-") && !c.Secure ||
		strings.HasPrefix(c.Name, "__Host-") && (!c.Secure || c.Path != "/" || c.Domain != "") {
		return false
	}
	c.Domain = ""

	k := key(c.Name, c.Path)
	old := j.cookies[k]
	if fromJS && old != nil && old.HttpOnly {
		return false
	}
	now := time.Now()
	switch {
	case c.MaxAge < 0, !c.Expires.IsZero() && !c.Expires.After(now):
		delete(j.cookies, k)
		return true
	case c.MaxAge > 0:
		c.Expires = now.Add(time.Duration(c.MaxAge) * time.Second)
		c.MaxAge = 0
	}
	created := now
	if old != nil {
		created = old.Created
	}
	j.cookies[k] = &stored{Cookie: c, Created: created}
	return true
}

// defaultPath is the default path of RFC 6265, section 5.1.4: the directory
// of the request's path.
func defaultPath(path string) string {
	i := strings.LastIndexByte(path, '/')
	if i <= 0 {
		return "/"
	}
	return path[:i]
}

// pathMatch is the path match of RFC 6265, section 5.1.4.
func pathMatch(request, cookie string) bool {
	if !strings.HasPrefix(request, cookie) {
		return false
	}
	return len(request) == len(cookie) || strings.HasSuffix(cookie, "/") || request[len(cookie)] == '/'
}

// live returns the cookies that have not expired, the longest path first, as
// RFC 6265 orders them. The caller holds the lock.
func (j *jar) live() []*stored {
	now := time.Now()
	var out []*stored
	for k, c := range j.cookies {
		if !c.Expires.IsZero() && !c.Expires.After(now) {
			delete(j.cookies, k)
			continue
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b *stored) int {
		return cmp.Or(len(b.Path)-len(a.Path), a.Created.Compare(b.Created))
	})
	return out
}

// header returns the Cookie header of a request for path.
func (j *jar) header(path string) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	r := http.Request{Header: http.Header{}}
	for _, c := range j.live() {
		if pathMatch(path, c.Path) {
			r.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
	}
	return r.Header.Get("Cookie")
}

// visible returns the cookies that JS may read, with their paths: none with
// HttpOnly. The shim keeps those that match the page's path.
func (j *jar) visible() []map[string]string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.visibleLocked()
}

func (j *jar) visibleLocked() []map[string]string {
	out := []map[string]string{}
	for _, c := range j.live() {
		if !c.HttpOnly {
			out = append(out, map[string]string{"name": c.Name, "value": c.Value, "path": c.Path})
		}
	}
	return out
}

// save writes the cookies that have an expiry, encrypted. The caller holds
// the lock. With no key, the cookies are not saved, and live until the app
// ends.
func (j *jar) save() {
	var saved []*stored
	for _, c := range j.cookies {
		if !c.Expires.IsZero() {
			saved = append(saved, c)
		}
	}
	data, err := json.Marshal(saved)
	if err != nil {
		log.Printf("bridge: save cookies: %v", err)
		return
	}
	sealed, err := j.seal(string(data))
	if err != nil {
		log.Printf("bridge: the cookies are not saved: %v", err)
		return
	}
	if err := os.WriteFile(j.file, []byte(sealed), 0o600); err != nil {
		log.Printf("bridge: save cookies: %v", err)
	}
}
