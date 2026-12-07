package desktop

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

// PROTOTYPE: a WebSocket of the page runs through the bridge, with no port.
// The webview has no WebSocket on a custom scheme, so shim.js replaces it:
//
//   - POST /_laravel-pack/ws/open?path=... opens the socket. The bridge serves
//     the app over one end of an in-memory pipe, and speaks WebSocket to it
//     from the other end. The answer is a stream with one JSON line for each
//     message from the app, and a last line with the close code and reason.
//   - POST /_laravel-pack/ws/send?id=...&type=text|binary sends one message.
//   - POST /_laravel-pack/ws/close?id=...&code=...&reason=... closes the
//     socket with the page's code.
//
// A socket closes when its page leaves, because the webview then cancels
// the open request, and when the app stops.

type socket struct {
	ws   *websocket.Conn
	pipe net.Conn
	send sync.Mutex
	once sync.Once
}

// close sends a close frame with code, once, and ends the pipe.
func (s *socket) close(code int) {
	s.once.Do(func() {
		s.send.Lock()
		// A pipe write waits for the reader: don't wait for an app that no
		// longer reads.
		_ = s.pipe.SetWriteDeadline(time.Now().Add(time.Second))
		_ = s.ws.WriteClose(code)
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

func (b *bridge) serveSocket(w http.ResponseWriter, r *http.Request) {
	if debug {
		log.Printf("bridge: socket %s %s", r.Method, r.URL.RequestURI())
	}
	if r.Method != http.MethodPost || !b.fromPage(r) {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	query := r.URL.Query()
	switch r.URL.Path {
	case bridgePath + "ws/open":
		b.openSocket(w, r)
	case bridgePath + "ws/send":
		b.sendSocket(w, r)
	case bridgePath + "ws/close":
		if s, ok := b.sockets.Load(query.Get("id")); ok {
			code, err := strconv.Atoi(query.Get("code"))
			if err != nil {
				code = 1000
			}
			s.(*socket).close(code)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func (b *bridge) openSocket(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" || path[0] != '/' {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}

	// The app gets the upgrade over a pipe, through a real http.Server, so
	// hijacking the connection works as it does on a socket.
	client, server := net.Pipe()
	srv := &http.Server{Handler: b.app, ErrorLog: log.New(io.Discard, "", 0)}
	go func() { _ = srv.Serve(&oneConn{conn: server, done: make(chan struct{})}) }()
	defer func() { _ = srv.Close() }()

	cfg, err := websocket.NewConfig("ws://localhost"+path, appOrigin)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg.Header = http.Header{}
	if cookies := b.jar.header(cfg.Location.Path); cookies != "" {
		cfg.Header.Set("Cookie", cookies)
	}
	ws, err := websocket.NewClient(cfg, client)
	if err != nil {
		if debug {
			log.Printf("bridge: socket %s: %v", path, err)
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s := &socket{ws: ws, pipe: client}
	defer s.close(1000)

	id := strconv.FormatUint(b.nextID.Add(1), 10)
	b.sockets.Store(id, s)
	defer b.sockets.Delete(id)

	// The page leaves: the socket closes with 1001, going away. The app
	// stops: the same.
	stopLeave := context.AfterFunc(r.Context(), func() { s.close(1001) })
	defer stopLeave()
	stopApp := context.AfterFunc(b.stopping, func() { s.close(1001) })
	defer stopApp()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	if debug {
		log.Printf("bridge: socket %s open as %s", path, id)
	}
	// WebKit gives the page the response only when the first bytes come, so
	// the first line says that the socket is open.
	out := json.NewEncoder(w)
	if err := out.Encode(map[string]any{"t": "open", "id": id}); err != nil {
		return
	}
	flush(w)
	for {
		line, closed := receive(ws)
		if line == nil {
			continue
		}
		if err := out.Encode(line); err != nil {
			return
		}
		flush(w)
		if closed {
			if debug {
				log.Printf("bridge: socket %s closed: %v", id, line)
			}
			// Answer the app's close frame with its code.
			if code, ok := line["code"].(int); ok && code != 1005 {
				s.close(code)
			}
			return
		}
	}
}

// receive reads one frame from the app. It returns the JSON line for the
// page, and whether the socket is closed. A ping or pong gives no line.
func receive(ws *websocket.Conn) (map[string]any, bool) {
	fr, err := ws.NewFrameReader()
	if err != nil {
		return map[string]any{"t": "close", "code": 1006, "reason": ""}, true
	}
	if fr.PayloadType() == websocket.CloseFrame {
		// RFC 6455, section 5.5.1: two bytes of status, then the reason.
		payload, _ := io.ReadAll(fr)
		code, reason := 1005, ""
		if len(payload) >= 2 {
			code, reason = int(binary.BigEndian.Uint16(payload)), string(payload[2:])
		}
		return map[string]any{"t": "close", "code": code, "reason": reason}, true
	}
	handled, err := ws.HandleFrame(fr)
	if err != nil {
		return map[string]any{"t": "close", "code": 1006, "reason": ""}, true
	}
	if handled == nil {
		return nil, false
	}
	data, err := io.ReadAll(handled)
	if err != nil {
		return map[string]any{"t": "close", "code": 1006, "reason": ""}, true
	}
	if handled.PayloadType() == websocket.BinaryFrame {
		return map[string]any{"t": "binary", "d": base64.StdEncoding.EncodeToString(data)}, false
	}
	return map[string]any{"t": "text", "d": string(data)}, false
}

func (b *bridge) sendSocket(w http.ResponseWriter, r *http.Request) {
	s, ok := b.sockets.Load(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "no such socket", http.StatusGone)
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	kind := byte(websocket.TextFrame)
	if r.URL.Query().Get("type") == "binary" {
		kind = websocket.BinaryFrame
	}
	sock := s.(*socket)
	sock.send.Lock()
	err = frames.Send(sock.ws, frame{kind: kind, data: data})
	sock.send.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusGone)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func flush(w http.ResponseWriter) {
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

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
