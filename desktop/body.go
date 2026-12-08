package desktop

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
)

// A body in lines: WebView2 and WebKit's custom schemes give the page a
// response only when it is whole. On the message binding, a fetch of the page
// says that it can take the rest of a body in lines. When the app flushes,
// the bridge answers at once with what the app wrote, and the name of a
// channel in X-Laravel-Pack-Body. Each later write goes to the page as a line
// {"t":"data","b":<base64>}, and the end as {"t":"close","code":1000}. The
// shim builds the body of the page's Response from them. See "A body in
// lines" in docs/window-protocol.md.

// holdLimit is how much of a body that has not flushed the bridge holds. A
// larger body goes on whole, as the app writes it.
const holdLimit = 64 << 10

// bodyLines is what a capture keeps of a body that may go in lines.
type bodyLines struct {
	page string
	// holding says that the bridge holds the answer until the app flushes,
	// or ends.
	holding bool
	held    bytes.Buffer
	// switched closes when the answer went out, and the rest goes in lines.
	switched chan struct{}
	sender   *messageSender
	// code is the close code of a channel that ended before the body.
	code atomic.Int32
	done func()
	// unlink stops the webview's cancel from ending the app's request: the
	// webview's request ends with the bridge's answer.
	unlink func() bool
}

// errBodyEnded is the error of a write after the page stopped reading.
var errBodyEnded = errors.New("laravel-pack: the page stopped reading the body")

// serveInLines runs the app on req. It reports whether the body went into
// lines: then the app runs on, after the bridge's answer.
func (b *bridge) serveInLines(out *capture, req *http.Request) bool {
	ended := make(chan struct{})
	b.running.Add(1)
	go func() {
		defer b.running.Done()
		defer close(ended)
		b.app.ServeHTTP(out, req)
		select {
		case <-out.lines.switched:
			out.endLines()
		default:
		}
	}()
	select {
	case <-ended:
		return false
	case <-out.lines.switched:
		return true
	}
}

// release sends the held answer as it is.
func (c *capture) release() {
	c.lines.holding = false
	copyHeader(c.out.Header(), c.header)
	c.out.WriteHeader(c.status)
	_, _ = c.out.Write(c.lines.held.Bytes())
	c.lines.held.Reset()
}

// switchToLines answers with what the app wrote, and the channel of the
// rest. The bridge's handler returns then, so the capture does not touch
// out again.
func (c *capture) switchToLines() {
	l := c.lines
	id := strconv.FormatUint(c.bridge.nextID.Add(1), 10)
	ch := &channel{page: l.page, end: func(code int, _ string) {
		l.code.CompareAndSwap(0, int32(code))
		c.cancel()
	}}
	c.bridge.channels.Store(id, ch)
	stopApp := context.AfterFunc(c.bridge.stopping, func() { ch.end(1001, "") })
	l.done = func() {
		stopApp()
		c.bridge.channels.Delete(id)
	}
	l.sender = &messageSender{host: c.bridge.host, hook: c.bridge.hook, id: id}

	c.header.Del("Content-Length")
	c.header.Set(bodyHeader, id)
	c.release()
	l.unlink()
	close(l.switched)
}

// writeLines takes a write of a body that may go in lines. It reports false
// when the write goes on to out.
func (c *capture) writeLines(p []byte) (int, bool, error) {
	l := c.lines
	switch {
	case l.sender != nil:
		if l.code.Load() != 0 {
			return 0, true, errBodyEnded
		}
		_ = l.sender.send(map[string]any{"t": "data", "b": base64.StdEncoding.EncodeToString(p)})
		return len(p), true, nil
	case l.holding:
		l.held.Write(p)
		if l.held.Len() > holdLimit {
			c.release()
		}
		return len(p), true, nil
	}
	return 0, false, nil
}

// endLines sends the end of a body in lines, once the app's handler returns.
func (c *capture) endLines() {
	l := c.lines
	if c.unhook != nil {
		c.unhook()
	}
	l.done()
	code := 1000
	if ended := l.code.Load(); ended != 0 && ended != 1000 {
		code = int(ended)
	}
	_ = l.sender.send(closeLine(code, ""))
	c.cancel()
}
