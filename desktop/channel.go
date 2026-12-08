package desktop

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/websocket"
)

// A channel is one WebSocket or one event stream of a page, through the
// bridge. The webview has neither on a custom scheme, so the shim replaces
// them. See "Channels" in docs/window-protocol.md.

// channel is what the bridge keeps of an open channel.
type channel struct {
	page string
	// end closes the channel with a WebSocket close code.
	end func(code int, reason string)
	// socket is nil for an event stream.
	socket *socket
}

func flush(w http.ResponseWriter) {
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func closeLine(code int, reason string) map[string]any {
	return map[string]any{"t": "close", "code": code, "reason": reason}
}

func (b *bridge) serveChannel(w http.ResponseWriter, r *http.Request, rest string) {
	if debug {
		log.Printf("bridge: channel %s", r.URL.Path)
	}
	query := r.URL.Query()
	switch rest {
	case "ws/open":
		b.openSocket(w, r)
	case "events/open":
		b.openEvents(w, r)
	case "ws/send":
		b.sendSocket(w, r)
	case "ws/close", "events/close", "body/close":
		if c, ok := b.channels.Load(query.Get("id")); ok {
			// The page may send 1000, or a code from 3000 to 4999, as in a
			// browser.
			code, err := strconv.Atoi(query.Get("code"))
			if err != nil || code != 1000 && (code < 3000 || code > 4999) {
				code = 1000
			}
			c.(*channel).end(code, query.Get("reason"))
		}
		w.WriteHeader(http.StatusNoContent)
	case "page/leave":
		page := query.Get("page")
		b.channels.Range(func(_, c any) bool {
			if c.(*channel).page == page {
				c.(*channel).end(1001, "")
			}
			return true
		})
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// start registers a channel and serves it by the bridge's binding.
func (b *bridge) start(w http.ResponseWriter, r *http.Request, c *channel, open map[string]any, run func(sender)) {
	id := strconv.FormatUint(b.nextID.Add(1), 10)
	open["id"] = id
	b.channels.Store(id, c)
	stopApp := context.AfterFunc(b.stopping, func() { c.end(1001, "") })
	w.Header().Set("Cache-Control", "no-store")
	b.opt.binding.serve(b, w, r, c, id, open, run, func() {
		stopApp()
		b.channels.Delete(id)
	})
}

// socket is a WebSocket between the bridge and the app, over an in-memory
// pipe.
type socket struct {
	ws   *websocket.Conn
	pipe net.Conn
	send sync.Mutex
	once sync.Once
}

// close sends a close frame with code and reason, once, and ends the pipe.
// 1005 and 1006 are never sent: they mean no code, and no close frame.
func (s *socket) close(code int, reason string) {
	s.once.Do(func() {
		// A pipe write waits for the reader: don't wait for an app that no
		// longer reads. The deadline also ends a send that holds the lock.
		_ = s.pipe.SetWriteDeadline(time.Now().Add(time.Second))
		s.send.Lock()
		if code != 1005 && code != 1006 {
			payload := binary.BigEndian.AppendUint16(nil, uint16(code))
			_ = frames.Send(s.ws, frame{kind: websocket.CloseFrame, data: append(payload, reason...)})
		}
		s.send.Unlock()
		_ = s.pipe.Close()
	})
}

// frame is one message, with its WebSocket frame type.
type frame struct {
	kind byte
	data []byte
}

var frames = websocket.Codec{
	Marshal: func(v any) ([]byte, byte, error) {
		f := v.(frame)
		return f.data, f.kind, nil
	},
}

func (b *bridge) openSocket(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	target := b.internal(query.Get("path"))
	if target == nil {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}

	// The app gets the upgrade over a pipe, through a real http.Server, so
	// hijacking the connection works as it does on a socket.
	client, server := net.Pipe()
	srv := &http.Server{Handler: b.app, ErrorLog: log.New(io.Discard, "", 0), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(&oneConn{conn: server, done: make(chan struct{})}) }()

	wsURL := *b.base
	wsURL.Scheme = "ws"
	wsURL.Path, wsURL.RawQuery = target.Path, target.RawQuery
	cfg, err := websocket.NewConfig(wsURL.String(), b.opt.appOrigin)
	if err != nil {
		_ = srv.Close()
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg.Header = http.Header{}
	if cookies := b.jar.header(target.Path); cookies != "" {
		cfg.Header.Set("Cookie", cookies)
	}
	if protocols := query.Get("protocols"); protocols != "" {
		cfg.Protocol = strings.Split(protocols, ",")
	}
	ws, err := websocket.NewClient(cfg, client)
	if err != nil {
		_ = srv.Close()
		if debug {
			log.Printf("bridge: socket %s: %v", target.Path, err)
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s := &socket{ws: ws, pipe: client}
	protocol := ""
	if len(cfg.Protocol) == 1 && query.Get("protocols") != "" {
		protocol = cfg.Protocol[0]
	}
	c := &channel{page: query.Get("page"), end: s.close, socket: s}
	b.start(w, r, c, map[string]any{"t": "open", "protocol": protocol}, func(out sender) {
		defer func() { _ = srv.Close() }()
		defer s.close(1000, "")
		for {
			line, closed := receive(ws)
			began := time.Now()
			sendErr := out.send(line)
			if debug {
				d, _ := line["d"].(string)
				log.Printf("bridge: socket line %v of %d bytes to the page: %v in %v", line["t"], len(d), sendErr, time.Since(began))
			}
			if sendErr != nil {
				s.close(1001, "")
				return
			}
			if closed {
				// Answer the app's close frame with its code.
				if code, ok := line["code"].(int); ok {
					s.close(code, "")
				}
				return
			}
		}
	})
}

// receive reads one message from the app, and joins a fragmented message. It
// returns the line for the page, and whether the socket is closed.
func receive(ws *websocket.Conn) (map[string]any, bool) {
	var kind byte
	var data []byte
	for {
		fr, err := ws.NewFrameReader()
		if err != nil {
			return closeLine(1006, ""), true
		}
		if fr.PayloadType() == websocket.CloseFrame {
			// RFC 6455, section 5.5.1: two bytes of status, then the reason.
			payload, _ := io.ReadAll(fr)
			if len(payload) < 2 {
				return closeLine(1005, ""), true
			}
			return closeLine(int(binary.BigEndian.Uint16(payload)), string(payload[2:])), true
		}
		fin := finished(fr.HeaderReader())
		handled, err := ws.HandleFrame(fr)
		if err != nil {
			return closeLine(1006, ""), true
		}
		if handled == nil {
			// A ping or a pong.
			continue
		}
		part, err := io.ReadAll(handled)
		if err != nil {
			return closeLine(1006, ""), true
		}
		if handled.PayloadType() != websocket.ContinuationFrame {
			kind = handled.PayloadType()
		}
		data = append(data, part...)
		if fin {
			break
		}
	}
	if kind == websocket.BinaryFrame {
		return map[string]any{"t": "binary", "d": base64.StdEncoding.EncodeToString(data)}, false
	}
	return map[string]any{"t": "text", "d": string(data)}, false
}

// finished reports whether the FIN bit of a frame's header is set.
func finished(header io.Reader) bool {
	if header == nil {
		return true
	}
	first := make([]byte, 1)
	if _, err := io.ReadFull(header, first); err != nil {
		return true
	}
	return first[0]&0x80 != 0
}

// sendSocket sends the page's messages, JSON lines in the body, to the app.
// The answer says that the bridge has them, so the shim lowers
// bufferedAmount.
func (b *bridge) sendSocket(w http.ResponseWriter, r *http.Request) {
	c, ok := b.channels.Load(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "no such socket", http.StatusGone)
		return
	}
	s := c.(*channel).socket
	if s == nil {
		http.Error(w, "not a socket", http.StatusBadRequest)
		return
	}
	lines := bufio.NewScanner(r.Body)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		var message struct {
			T string `json:"t"`
			D string `json:"d"`
		}
		if err := json.Unmarshal(lines.Bytes(), &message); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f := frame{kind: websocket.TextFrame, data: []byte(message.D)}
		if message.T == "binary" {
			data, err := base64.StdEncoding.DecodeString(message.D)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f = frame{kind: websocket.BinaryFrame, data: data}
		}
		s.send.Lock()
		err := frames.Send(s.ws, f)
		s.send.Unlock()
		if debug {
			log.Printf("bridge: socket sent %d bytes to the app: %v", len(f.data), err)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusGone)
			return
		}
	}
	if err := lines.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// openEvents runs an event stream of the app as a channel. The shim uses it
// for EventSource where the binding is messages, because the webview would
// give the page the stream only when it ends.
func (b *bridge) openEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	target := b.internal(query.Get("path"))
	if target == nil {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	req, err := b.request(r.WithContext(ctx), http.MethodGet, &url.URL{Path: target.Path, RawQuery: target.RawQuery}, nil, true)
	if err != nil {
		cancel()
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")
	if last := query.Get("lastId"); last != "" {
		req.Header.Set("Last-Event-ID", last)
	}

	reader, writer := io.Pipe()
	out := &eventWriter{bridge: b, path: target.Path, header: http.Header{}, pipe: writer, ready: make(chan struct{})}
	go func() {
		b.app.ServeHTTP(out, req)
		out.start(http.StatusOK)
		_ = writer.Close()
	}()
	<-out.ready
	if out.status != http.StatusOK || !strings.HasPrefix(out.header.Get("Content-Type"), "text/event-stream") {
		cancel()
		_ = reader.Close()
		// EventSource fails, and does not try again.
		http.Error(w, "the app answered "+strconv.Itoa(out.status)+" with no event stream", http.StatusBadGateway)
		return
	}

	var ended atomic.Bool
	c := &channel{page: query.Get("page"), end: func(int, string) {
		ended.Store(true)
		cancel()
		_ = reader.Close()
	}}
	b.start(w, r, c, map[string]any{"t": "open"}, func(s sender) {
		defer cancel()
		readEvents(reader, s)
		if !ended.Load() {
			// The app ended the stream: EventSource tries again.
			_ = s.send(closeLine(1000, ""))
		}
	})
}

// readEvents reads an event stream and sends each event as a line.
func readEvents(stream io.Reader, s sender) {
	lines := bufio.NewScanner(stream)
	lines.Buffer(nil, 16<<20)
	var data []string
	name, id := "", ""
	for lines.Scan() {
		line := lines.Text()
		if line == "" {
			if data != nil {
				if s.send(map[string]any{"t": "event", "d": strings.Join(data, "\n"), "event": name, "lastId": id}) != nil {
					return
				}
			}
			data, name = nil, ""
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "data":
			data = append(data, value)
		case "event":
			name = value
		case "id":
			id = value
		case "retry":
			if _, err := strconv.Atoi(value); err == nil {
				_ = s.send(map[string]any{"t": "retry", "d": value})
			}
		}
	}
}

// eventWriter is the app's ResponseWriter for an event stream. It keeps the
// cookies and writes the body into a pipe.
type eventWriter struct {
	bridge *bridge
	path   string
	header http.Header
	pipe   *io.PipeWriter
	status int
	once   sync.Once
	ready  chan struct{}
}

func (e *eventWriter) Header() http.Header { return e.header }

func (e *eventWriter) WriteHeader(status int) { e.start(status) }

func (e *eventWriter) start(status int) {
	e.once.Do(func() {
		e.status = status
		e.bridge.jar.store(e.header.Values("Set-Cookie"), e.path)
		close(e.ready)
	})
}

func (e *eventWriter) Write(p []byte) (int, error) {
	e.start(http.StatusOK)
	return e.pipe.Write(p)
}

func (e *eventWriter) Flush() {}

// oneConn is a listener that gives one connection.
type oneConn struct {
	conn net.Conn
	once sync.Once
	done chan struct{}
	gave bool
}

func (l *oneConn) Accept() (net.Conn, error) {
	if !l.gave {
		l.gave = true
		return l.conn, nil
	}
	<-l.done
	return nil, net.ErrClosed
}

func (l *oneConn) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

func (l *oneConn) Addr() net.Addr { return pipeAddr{} }

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }
