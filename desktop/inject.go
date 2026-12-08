package desktop

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"html"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	//go:embed shim.js
	shim string
	//go:embed worker.js
	workerShim string
)

// scanLimit is how much of a page the bridge reads to find <head>. With no
// <head> in it, the shim goes after <html> or the doctype.
const scanLimit = 4096

// tokenLife is how long a token waits to be used.
const tokenLife = time.Minute

// The values of the tokens that load the shim and the script of a worker. A
// token of one kind does not load the other.
const (
	shimToken   = "shim"
	workerToken = "worker"
)

// tokens are random values that work once, each for one value.
type tokens struct {
	mu   sync.Mutex
	open map[string]token
}

type token struct {
	value   string
	expires time.Time
}

func (t *tokens) issue(value string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if t.open == nil {
		t.open = map[string]token{}
	}
	for key, old := range t.open {
		if now.After(old.expires) {
			delete(t.open, key)
		}
	}
	key := rand.Text()
	t.open[key] = token{value: value, expires: now.Add(tokenLife)}
	return key
}

// takeToken reports whether key is a token of kind, and ends it.
func (b *bridge) takeToken(key, kind string) bool {
	value, ok := b.tokens.take(key)
	return ok && value == kind
}

// take returns the value of key and ends the token.
func (t *tokens) take(key string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	found, ok := t.open[key]
	delete(t.open, key)
	if !ok || time.Now().After(found.expires) {
		return "", false
	}
	return found.value, true
}

// shimTag returns the script tag that loads the shim, with the page's CSP
// nonce when it has one. The shim is a file and not an inline script, so a
// policy of script-src 'self' allows it.
func (b *bridge) shimTag(nonce string) []byte {
	tag := `<script src="` + bridgePath + `shim.js?t=` + b.tokens.issue(shimToken) + `"`
	if nonce != "" {
		tag += ` nonce="` + html.EscapeString(nonce) + `"`
	}
	return []byte(tag + `></script>`)
}

var noncePattern = regexp.MustCompile(`'nonce-([A-Za-z0-9+/=_-]+)'`)

// cspNonce returns the nonce of the page's Content-Security-Policy for
// scripts, or "". The first of script-src-elem, script-src, and default-src
// that the policy has is the one that applies to a script tag.
func cspNonce(header http.Header) string {
	for _, policy := range header.Values("Content-Security-Policy") {
		directives := map[string]string{}
		for directive := range strings.SplitSeq(policy, ";") {
			name, value, _ := strings.Cut(strings.TrimSpace(directive), " ")
			directives[strings.ToLower(name)] = value
		}
		for _, name := range []string{"script-src-elem", "script-src", "default-src"} {
			if value, ok := directives[name]; ok {
				if m := noncePattern.FindStringSubmatch(value); m != nil {
					return m[1]
				}
				break
			}
		}
	}
	return ""
}

// serveShim answers the shim for a token that the bridge put in a page. A
// token works once, and the answer may not go to another origin, so a frame
// of another site can't load the shim and read the page secret.
func (b *bridge) serveShim(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("t")
	if !b.takeToken(token, shimToken) {
		http.Error(w, "// this page's shim has been loaded", http.StatusForbidden)
		return
	}
	script := strings.NewReplacer(
		"__PAGE_SECRET__", b.secret,
		"__PAGE_HOOK__", b.hook,
		"__PAGE_COOKIES__", b.visibleCookies(),
		"__PAGE_ID__", token,
		"__APP_ORIGIN__", b.opt.appOrigin,
		"__BINDING__", b.opt.binding.String(),
		"__EXTERNAL_LINKS__", string(b.opt.externalLinks),
	).Replace(shim)
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write([]byte(script))
}

// injector holds the start of a page until it knows where the shim goes.
type injector struct {
	tag    []byte
	buffer bytes.Buffer
}

// add keeps p, and reports whether the place of the shim is known.
func (in *injector) add(p []byte, final bool) bool {
	in.buffer.Write(p)
	_, known := place(in.buffer.Bytes(), final || in.buffer.Len() >= scanLimit)
	return known
}

// page returns what the injector holds, with the shim in its place.
func (in *injector) page() []byte {
	held := in.buffer.Bytes()
	at, _ := place(held, true)
	out := make([]byte, 0, len(held)+len(in.tag))
	out = append(out, held[:at]...)
	out = append(out, in.tag...)
	out = append(out, held[at:]...)
	in.buffer.Reset()
	return out
}

// place returns where the shim goes in the start of a page: after <head>,
// else after <html>, else after the doctype, else first. So the page never
// leaves standards mode. Until done, only <head> settles it, because it may
// come later.
func place(page []byte, done bool) (int, bool) {
	lower := bytes.ToLower(page)
	if at := afterTag(lower, "<head"); at >= 0 {
		return at, true
	}
	if !done {
		return 0, false
	}
	for _, name := range []string{"<html", "<!doctype"} {
		if at := afterTag(lower, name); at >= 0 {
			return at, true
		}
	}
	return 0, true
}

// afterTag returns the index after the > of the first tag called name, or -1.
// name is a prefix such as "<head", which must not match "<header".
func afterTag(lower []byte, name string) int {
	from := 0
	for {
		i := bytes.Index(lower[from:], []byte(name))
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(name)
		if end < len(lower) {
			switch lower[end] {
			case '>', ' ', '\t', '\n', '\r', '/':
				if j := bytes.IndexByte(lower[end:], '>'); j >= 0 {
					return end + j + 1
				}
				return -1
			}
		}
		from = end
	}
}
