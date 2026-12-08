package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// binding says how the bridge sends the lines of a channel to the page. Each
// platform picks one in platform_<os>.go. See docs/window-protocol.md.
type binding interface {
	// String is the name of the binding that the shim gets.
	String() string
	// serve answers the open request of channel id with the open line, and
	// runs the channel with a sender of its later lines. serve calls done
	// when run returns.
	serve(b *bridge, w http.ResponseWriter, r *http.Request, c *channel, id string, open map[string]any, run func(sender), done func())
}

// sender sends the lines of one channel to the page.
type sender interface {
	send(line map[string]any) error
}

// streamBinding answers the open request with a stream of the lines. The
// request stays open while the channel is open.
type streamBinding struct{}

func (streamBinding) String() string { return "stream" }

func (streamBinding) serve(_ *bridge, w http.ResponseWriter, r *http.Request, c *channel, _ string, open map[string]any, run func(sender), done func()) {
	defer done()
	// The page leaves: the webview cancels the open request.
	defer context.AfterFunc(r.Context(), func() { c.end(1001, "") })()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	s := &streamSender{out: w, lines: json.NewEncoder(w)}
	// WebKit gives the page the response only when the first bytes come, so
	// the first line says that the channel is open.
	if s.send(open) != nil {
		c.end(1006, "")
		return
	}
	run(s)
}

type streamSender struct {
	mu    sync.Mutex
	out   http.ResponseWriter
	lines *json.Encoder
}

func (s *streamSender) send(line map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.lines.Encode(line); err != nil {
		return err
	}
	flush(s.out)
	return nil
}

// messageBinding answers the open line alone, and sends each later line with
// a call into the page. The channel runs on after the request ends, so the
// bridge waits for it on shutdown.
type messageBinding struct{}

func (messageBinding) String() string { return "message" }

func (messageBinding) serve(b *bridge, w http.ResponseWriter, _ *http.Request, c *channel, id string, open map[string]any, run func(sender), done func()) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(open); err != nil {
		done()
		c.end(1006, "")
		return
	}
	b.running.Add(1)
	go func() {
		defer b.running.Done()
		defer done()
		run(&messageSender{host: b.host, hook: b.hook, id: id})
	}()
}

type messageSender struct {
	mu   sync.Mutex
	host host
	hook string
	id   string
}

func (s *messageSender) send(line map[string]any) error {
	data, err := json.Marshal(line)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.host.exec(callPage(s.hook, "deliver", fmt.Sprintf("%q,%s", s.id, data)))
	return nil
}
