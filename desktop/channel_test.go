package desktop

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// rawSocket is an app that answers a WebSocket upgrade, and sends frames as
// they are. done closes when the bridge ends the socket.
func rawSocket(frames []byte, done chan<- struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
		_, _ = buf.Write(frames)
		_ = buf.Flush()
		_, _ = io.Copy(io.Discard, conn)
		if done != nil {
			close(done)
		}
	})
}

// frameOf is a frame of the server: not masked, with a payload under 126
// bytes.
func frameOf(fin bool, opcode byte, payload string) []byte {
	first := opcode
	if fin {
		first |= 0x80
	}
	return append([]byte{first, byte(len(payload))}, payload...)
}

func echoSocket(done chan<- struct{}) http.Handler {
	return websocket.Server{
		Handshake: func(cfg *websocket.Config, _ *http.Request) error {
			if len(cfg.Protocol) > 1 {
				cfg.Protocol = cfg.Protocol[1:2]
			}
			return nil
		},
		Handler: func(ws *websocket.Conn) {
			_, _ = io.Copy(ws, ws)
			if done != nil {
				close(done)
			}
		},
	}
}

// streamChannel opens a channel on the stream binding through a real server,
// and returns its lines.
func streamChannel(t *testing.T, b *bridge, route string) (*bufio.Scanner, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(b)
	t.Cleanup(server.Close)
	r, err := http.NewRequest(http.MethodPost, server.URL+"/_laravel-pack/"+route, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set(secretHeader, b.secret)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("open = %d %s, want a stream of lines", res.StatusCode, res.Header.Get("Content-Type"))
	}
	return bufio.NewScanner(res.Body), server
}

func next(t *testing.T, lines *bufio.Scanner) map[string]any {
	t.Helper()
	if !lines.Scan() {
		t.Fatalf("the stream ended: %v", lines.Err())
	}
	var line map[string]any
	if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	return line
}

func post(t *testing.T, server *httptest.Server, b *bridge, route, body string) int {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, server.URL+"/_laravel-pack/"+route, strings.NewReader(body))
	r.Header.Set(secretHeader, b.secret)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func TestASocketOnTheStreamBindingCarriesMessagesBothWays(t *testing.T) {
	b, _ := newTestBridge(t, echoSocket(nil))
	lines, server := streamChannel(t, b, "ws/open?path=/chat&protocols=v1,v2&page=p1")

	open := next(t, lines)
	if open["t"] != "open" || open["protocol"] != "v2" {
		t.Fatalf("first line = %v, want open with the protocol that the app chose", open)
	}
	id := open["id"].(string)
	if code := post(t, server, b, "ws/send?id="+id, `{"t":"text","d":"one"}`+"\n"+`{"t":"text","d":"two"}`+"\n"); code != http.StatusNoContent {
		t.Fatalf("send = %d, want 204", code)
	}
	var got string
	for len(got) < len("onetwo") {
		line := next(t, lines)
		got += line["d"].(string)
	}
	if got != "onetwo" {
		t.Errorf("echo = %q, want onetwo", got)
	}
}

func TestASocketJoinsAFragmentedMessageAndKeepsTheCloseCode(t *testing.T) {
	frames := append(frameOf(false, 0x1, "hel"), frameOf(true, 0x0, "lo")...)
	frames = append(frames, frameOf(true, 0x2, "\x01\x02")...)
	frames = append(frames, frameOf(true, 0x8, "\x0f\xa1bye")...)
	b, _ := newTestBridge(t, rawSocket(frames, nil))
	lines, _ := streamChannel(t, b, "ws/open?path=/raw&page=p1")

	next(t, lines)
	if line := next(t, lines); line["t"] != "text" || line["d"] != "hello" {
		t.Errorf("line = %v, want the text hello, joined", line)
	}
	if line := next(t, lines); line["t"] != "binary" || line["d"] != "AQI=" {
		t.Errorf("line = %v, want the binary 01 02", line)
	}
	if line := next(t, lines); line["t"] != "close" || line["code"] != 4001.0 || line["reason"] != "bye" {
		t.Errorf("line = %v, want close 4001 bye", line)
	}
}

func TestACloseFrameWithNoCodeIs1005(t *testing.T) {
	b, _ := newTestBridge(t, rawSocket(frameOf(true, 0x8, ""), nil))
	lines, _ := streamChannel(t, b, "ws/open?path=/raw&page=p1")
	next(t, lines)
	if line := next(t, lines); line["code"] != 1005.0 {
		t.Errorf("line = %v, want close 1005", line)
	}
}

func TestThePageLeavingClosesItsSockets(t *testing.T) {
	done := make(chan struct{})
	b, _ := newTestBridge(t, echoSocket(done))
	lines, server := streamChannel(t, b, "ws/open?path=/chat&page=p1")
	next(t, lines)

	post(t, server, b, "page/leave?page=other", "")
	select {
	case <-done:
		t.Fatal("another page's leave closed the socket")
	case <-time.After(100 * time.Millisecond):
	}
	post(t, server, b, "page/leave?page=p1", "")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the app's socket is still open after the page left")
	}
}

var delivered = regexp.MustCompile(`^window\["\w+"\]&&window\["\w+"\]\.deliver\("(\d+)",(.*)\)$`)

// deliveries waits for n lines that the host gave the page.
func deliveries(t *testing.T, h *fakeHost, n int) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		js, _, _ := h.calls()
		var lines []map[string]any
		for _, call := range js {
			m := delivered.FindStringSubmatch(call)
			if m == nil {
				continue
			}
			var line map[string]any
			if err := json.Unmarshal([]byte(m[2]), &line); err != nil {
				t.Fatal(err)
			}
			line["id"] = m[1]
			lines = append(lines, line)
		}
		if len(lines) >= n {
			return lines
		}
		if time.Now().After(deadline) {
			t.Fatalf("the host gave the page %d lines, want %d: %v", len(lines), n, js)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestOnTheMessageBindingTheHostDeliversEachLine(t *testing.T) {
	frames := append(frameOf(true, 0x1, "hi"), frameOf(true, 0x8, "\x03\xe8")...)
	b, h := newTestBridge(t, rawSocket(frames, nil), func(o *options) { o.binding = messageBinding{} })

	w := serve(b, fetch(b, http.MethodPost, "/_laravel-pack/ws/open?path=/raw&page=p1", nil))
	var open map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &open); err != nil || open["t"] != "open" {
		t.Fatalf("open = %q, want the open line alone", w.Body)
	}
	lines := deliveries(t, h, 2)
	if lines[0]["id"] != open["id"] || lines[0]["d"] != "hi" || lines[1]["t"] != "close" || lines[1]["code"] != 1000.0 {
		t.Errorf("lines = %v, want hi, then close 1000, for channel %v", lines, open["id"])
	}
}

func TestAnEventStreamOnTheMessageBindingEndsWith1000(t *testing.T) {
	var lastID string
	b, h := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastID = r.Header.Get("Last-Event-ID")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "retry: 50\n\nevent: update\nid: 7\ndata: a\ndata: b\n\n")
	}), func(o *options) { o.binding = messageBinding{} })

	serve(b, fetch(b, http.MethodPost, "/_laravel-pack/events/open?path=/feed&page=p1&lastId=6", nil))
	lines := deliveries(t, h, 3)
	if lastID != "6" {
		t.Errorf("Last-Event-ID = %q, want 6", lastID)
	}
	if lines[0]["t"] != "retry" || lines[0]["d"] != "50" {
		t.Errorf("line 1 = %v, want retry 50", lines[0])
	}
	if l := lines[1]; l["t"] != "event" || l["event"] != "update" || l["lastId"] != "7" || l["d"] != "a\nb" {
		t.Errorf("line 2 = %v, want the event", l)
	}
	if l := lines[2]; l["t"] != "close" || l["code"] != 1000.0 {
		t.Errorf("line 3 = %v, want close 1000: EventSource tries again", l)
	}
}

func TestAnEventStreamThatTheAppRefusesFails(t *testing.T) {
	b, _ := newTestBridge(t, http.NotFoundHandler(), func(o *options) { o.binding = messageBinding{} })
	if w := serve(b, fetch(b, http.MethodPost, "/_laravel-pack/events/open?path=/feed&page=p1", nil)); w.Code != http.StatusBadGateway {
		t.Errorf("open = %d, want 502", w.Code)
	}
}

func TestALargeMessageGoesThroughOnBothBindings(t *testing.T) {
	for _, size := range []int{16000, 32000, 100000} {
		message := strings.Repeat("x", size)
		send := `{"t":"text","d":"` + message + `"}` + "\n"

		b, _ := newTestBridge(t, echoSocket(nil))
		lines, server := streamChannel(t, b, "ws/open?path=/chat&page=p1")
		id := next(t, lines)["id"].(string)
		if code := post(t, server, b, "ws/send?id="+id, send); code != http.StatusNoContent {
			t.Fatalf("stream, %d bytes: send = %d", size, code)
		}
		var got string
		for len(got) < size {
			got += next(t, lines)["d"].(string)
		}
		if got != message {
			t.Errorf("stream, %d bytes: echo of %d bytes", size, len(got))
		}

		mb, h := newTestBridge(t, echoSocket(nil), func(o *options) { o.binding = messageBinding{} })
		mserver := httptest.NewServer(mb)
		t.Cleanup(mserver.Close)
		w := serve(mb, fetch(mb, http.MethodPost, "/_laravel-pack/ws/open?path=/chat&page=p1", nil))
		var open map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &open)
		if code := post(t, mserver, mb, "ws/send?id="+open["id"].(string), send); code != http.StatusNoContent {
			t.Fatalf("message, %d bytes: send = %d", size, code)
		}
		deadline := time.Now().Add(5 * time.Second)
		for got = ""; len(got) < size && time.Now().Before(deadline); {
			got = ""
			js, _, _ := h.calls()
			for _, line := range deliveries(t, h, len(js)) {
				got += line["d"].(string)
			}
		}
		if got != message {
			t.Errorf("message, %d bytes: echo of %d bytes", size, len(got))
		}
	}
}

// stalledSocket accepts a socket, then reads nothing until stop closes. It
// gives the code of the first close frame that the bridge sends, if any.
func stalledSocket(stop <-chan struct{}, codes chan<- int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
		_ = buf.Flush()
		<-stop
		if codes == nil {
			return
		}
		// A client frame is masked: 2 bytes, an extended length when the
		// length byte is 126 or 127, a 4-byte mask, then the payload.
		for {
			head := make([]byte, 2)
			if _, err := io.ReadFull(buf, head); err != nil {
				return
			}
			n := int(head[1] & 0x7f)
			switch n {
			case 126:
				ext := make([]byte, 2)
				_, _ = io.ReadFull(buf, ext)
				n = int(binary.BigEndian.Uint16(ext))
			case 127:
				ext := make([]byte, 8)
				_, _ = io.ReadFull(buf, ext)
				n = int(binary.BigEndian.Uint64(ext))
			}
			mask := make([]byte, 4)
			payload := make([]byte, n)
			_, _ = io.ReadFull(buf, mask)
			if _, err := io.ReadFull(buf, payload); err != nil {
				return
			}
			if head[0]&0x0f == 0x8 {
				for i := range payload {
					payload[i] ^= mask[i%4]
				}
				codes <- int(binary.BigEndian.Uint16(payload))
				return
			}
		}
	})
}

func TestClosingASocketDoesNotWaitForAnAppThatStoppedReading(t *testing.T) {
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	b, _ := newTestBridge(t, stalledSocket(stop, nil))
	lines, server := streamChannel(t, b, "ws/open?path=/stalled&page=p1")
	id := next(t, lines)["id"].(string)

	// A send that the app never reads blocks in the pipe.
	big := `{"t":"text","d":"` + strings.Repeat("x", 1<<20) + `"}` + "\n"
	go func() { post(t, server, b, "ws/send?id="+id, big) }()
	time.Sleep(200 * time.Millisecond)

	closed := make(chan struct{})
	go func() {
		post(t, server, b, "ws/close?id="+id+"&code=1000", "")
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("ws/close still waits for the blocked send")
	}
}

func TestACloseCodeOutOfRangeIsSentAs1000(t *testing.T) {
	stop := make(chan struct{})
	codes := make(chan int, 1)
	b, _ := newTestBridge(t, stalledSocket(stop, codes))
	lines, server := streamChannel(t, b, "ws/open?path=/stalled&page=p1")
	id := next(t, lines)["id"].(string)
	close(stop)

	post(t, server, b, "ws/close?id="+id+"&code=69536", "")
	select {
	case code := <-codes:
		if code != 1000 {
			t.Errorf("close code = %d, want 1000", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the app got no close frame")
	}
}
