package desktop

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// streamedFetch is a fetch of the page p1 that can take a body in lines.
func streamedFetch(b *bridge, target string) *http.Request {
	r := fetch(b, http.MethodGet, target, nil)
	r.Header.Set(streamHeader, "p1")
	return r
}

// serveSoon serves r, and fails when the bridge does not answer in time.
func serveSoon(t *testing.T, b *bridge, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	served := make(chan *httptest.ResponseRecorder, 1)
	go func() { served <- serve(b, r) }()
	select {
	case w := <-served:
		return w
	case <-time.After(5 * time.Second):
		t.Fatal("the bridge did not answer before the body ended")
		return nil
	}
}

// flushThenWait writes first, flushes, waits for release or the end of the
// request, then writes then.
func flushThenWait(first, then string, release <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("X-Test", "yes")
		http.SetCookie(w, &http.Cookie{Name: "seen", Value: "1"})
		_, _ = io.WriteString(w, first)
		_ = http.NewResponseController(w).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, then)
	})
}

func onMessages(o *options) { o.binding = messageBinding{} }

func TestAFlushedBodyComesInLinesOnTheMessageBinding(t *testing.T) {
	release := make(chan struct{})
	b, h := newTestBridge(t, flushThenWait("a", "b", release), onMessages)

	w := serveSoon(t, b, streamedFetch(b, "/stream"))
	id := w.Header().Get(bodyHeader)
	if w.Code != http.StatusOK || id == "" || w.Body.String() != "a" {
		t.Fatalf("answer = %d %q, body header %q: want 200 with the first part, and the id of the rest", w.Code, w.Body, id)
	}
	if w.Header().Get("X-Test") != "yes" || w.Header().Get("Set-Cookie") != "" || w.Header().Get(cookiesHeader) == "" {
		t.Errorf("headers = %v, want the app's headers, the jar's copy, and no Set-Cookie", w.Header())
	}

	close(release)
	lines := deliveries(t, h, 2)
	data, _ := base64.StdEncoding.DecodeString(lines[0]["b"].(string))
	if lines[0]["id"] != id || lines[0]["t"] != "data" || string(data) != "b" {
		t.Errorf("first line = %v, want data b for body %s", lines[0], id)
	}
	if lines[1]["t"] != "close" || lines[1]["code"] != 1000.0 {
		t.Errorf("last line = %v, want close 1000", lines[1])
	}
}

func TestABodyThatDoesNotFlushArrivesWhole(t *testing.T) {
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "a")
		_, _ = io.WriteString(w, "b")
	}), onMessages)

	w := serve(b, streamedFetch(b, "/whole"))
	if w.Body.String() != "ab" || w.Header().Get(bodyHeader) != "" {
		t.Errorf("answer = %q, body header %q: want the whole body", w.Body, w.Header().Get(bodyHeader))
	}
}

func TestOnlyARequestThatCanTakeLinesGetsThem(t *testing.T) {
	release := make(chan struct{})
	close(release)
	for name, c := range map[string]struct {
		binding binding
		marked  bool
	}{
		"no mark":        {messageBinding{}, false},
		"stream binding": {streamBinding{}, true},
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := newTestBridge(t, flushThenWait("a", "b", release), func(o *options) { o.binding = c.binding })
			r := fetch(b, http.MethodGet, "/stream", nil)
			if c.marked {
				r.Header.Set(streamHeader, "p1")
			}
			w := serve(b, r)
			if w.Body.String() != "ab" || w.Header().Get(bodyHeader) != "" {
				t.Errorf("answer = %q, body header %q: want the whole body", w.Body, w.Header().Get(bodyHeader))
			}
		})
	}
}

func TestTheAppDoesNotSeeTheStreamMark(t *testing.T) {
	var mark string
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mark = r.Header.Get(streamHeader)
	}), onMessages)
	serve(b, streamedFetch(b, "/"))
	if mark != "" {
		t.Errorf("the app got %s: %q", streamHeader, mark)
	}
}

func TestABodyInLinesEndsWhenThePageLeavesOrCancels(t *testing.T) {
	for _, end := range []string{"page/leave?page=p1", "body/close?code=1000&id="} {
		t.Run(end, func(t *testing.T) {
			stopped := make(chan struct{})
			b, h := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, "a")
				_ = http.NewResponseController(w).Flush()
				<-r.Context().Done()
				close(stopped)
			}), onMessages)

			id := serveSoon(t, b, streamedFetch(b, "/stream")).Header().Get(bodyHeader)
			target := "/_laravel-pack/" + end
			if end != "page/leave?page=p1" {
				target += id
			}
			serve(b, fetch(b, http.MethodPost, target, nil))
			select {
			case <-stopped:
			case <-time.After(5 * time.Second):
				t.Fatal("the app's request did not end")
			}
			lines := deliveries(t, h, 1)
			if last := lines[len(lines)-1]; last["t"] != "close" {
				t.Errorf("last line = %v, want close", last)
			}
		})
	}
}

func TestShutdownDoesNotWaitForABodyInLines(t *testing.T) {
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "a")
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}), onMessages)
	serveSoon(t, b, streamedFetch(b, "/stream"))

	start := time.Now()
	b.shutdown(30 * time.Second)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("shutdown took %s: it waited for the body", took)
	}
}

func TestAnAppThatFlushesEachWriteStreamsEachWrite(t *testing.T) {
	release := make(chan struct{})
	b, h := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flush := http.NewResponseController(w).Flush
		_, _ = io.WriteString(w, "a")
		_ = flush()
		<-release
		for _, part := range []string{"b", "c"} {
			_, _ = io.WriteString(w, part)
			_ = flush()
		}
	}), onMessages)

	if body := serveSoon(t, b, streamedFetch(b, "/stream")).Body.String(); body != "a" {
		t.Fatalf("answer = %q, want a", body)
	}
	close(release)
	lines := deliveries(t, h, 3)
	if lines[2]["t"] != "close" {
		t.Errorf("lines = %v, want b, c, then close", lines)
	}
}

func TestAMarkedFetchThatTheWebviewCancelsEndsTheAppsRequest(t *testing.T) {
	stopped := make(chan struct{})
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(stopped)
	}), onMessages)

	ctx, cancel := context.WithCancel(context.Background())
	r := streamedFetch(b, "/slow").WithContext(ctx)
	go serve(b, r)
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the app's request did not end when the webview cancelled it")
	}
}

func TestAWriteAfterTheBodyEndedFails(t *testing.T) {
	wrote := make(chan error, 1)
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "a")
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
		_, err := io.WriteString(w, "b")
		wrote <- err
	}), onMessages)

	id := serveSoon(t, b, streamedFetch(b, "/stream")).Header().Get(bodyHeader)
	serve(b, fetch(b, http.MethodPost, "/_laravel-pack/body/close?code=1000&id="+id, nil))
	select {
	case err := <-wrote:
		if err == nil {
			t.Error("a write after the page cancelled the body succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the app's request did not end")
	}
}

func TestAFlushedBodyWithALengthArrivesWhole(t *testing.T) {
	b, _ := newTestBridge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "2")
		_, _ = io.WriteString(w, "a")
		_ = http.NewResponseController(w).Flush()
		_, _ = io.WriteString(w, "b")
	}), onMessages)

	w := serve(b, streamedFetch(b, "/file"))
	if w.Body.String() != "ab" || w.Header().Get(bodyHeader) != "" {
		t.Errorf("answer = %q, body header %q: want the whole body", w.Body, w.Header().Get(bodyHeader))
	}
}
