// Package lab holds the routes of the no-port window prototype. Throwaway.
package lab

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"golang.org/x/net/websocket"
)

func SetSession(r *web.Request) *web.Response {
	r.Session().Put("lab", r.URL.Query().Get("v"))
	return web.JSON(map[string]any{"ok": true})
}

func GetSession(r *web.Request) *web.Response {
	return web.JSON(map[string]any{"value": r.Session().Get("lab"), "first": r.Session().Get("first-start")})
}

func Remember(r *web.Request) *web.Response {
	if r.Session().Get("first-start") == nil {
		r.Session().Put("first-start", r.URL.Query().Get("v"))
	}
	return web.JSON(map[string]any{"first": r.Session().Get("first-start")})
}

func Redirect(*web.Request) *web.Response { return web.Redirect("/lab/target") }

func Target(*web.Request) *web.Response { return web.Text("target") }

func Form(*web.Request) *web.Response { return web.Redirect("/lab.html?after=form") }

func Stream(*web.Request) *web.Response {
	return web.Stream(func(w io.Writer) error {
		for i := range 3 {
			if _, err := fmt.Fprintf(w, "chunk %d\n", i); err != nil {
				return err
			}
			time.Sleep(300 * time.Millisecond)
		}
		return nil
	})
}

func Events(*web.Request) *web.Response {
	return web.StreamEvents(func(send func(web.Event) error) error {
		for i := range 3 {
			if err := send(web.Event{Data: i}); err != nil {
				return err
			}
			time.Sleep(200 * time.Millisecond)
		}
		return nil
	})
}

var attacks atomic.Int64

// Attacks counts the requests of the attack frame that reached a handler.
func Attacks(*web.Request) *web.Response { return web.JSON(map[string]any{"reached": attacks.Load()}) }

// Post is a standard handler, so only Sec-Fetch-Site can pass the CSRF check.
var Post = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if strings.HasPrefix(string(body), "attack") || r.FormValue("attack") != "" {
		attacks.Add(1)
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"got":%q}`, body)
})

var Upload = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n, _ := io.Copy(io.Discard, file)
	fmt.Fprintf(w, "%d", n)
})

var Report = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f, err := os.OpenFile("storage/logs/lab.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.TimeOnly), body)
		f.Close()
	}
	w.WriteHeader(http.StatusNoContent)
})

type frame struct {
	kind byte
	data []byte
}

var frames = websocket.Codec{
	Marshal: func(v any) ([]byte, byte, error) { f := v.(frame); return f.data, f.kind, nil },
	Unmarshal: func(data []byte, kind byte, v any) error {
		f := v.(*frame)
		f.kind, f.data = kind, data
		return nil
	},
}

// Echo sends each message back with its frame type. The framework lets a
// handler hijack only through http.ResponseController, and x/net/websocket
// asks the writer itself, so hijackable passes it on.
var Echo = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	websocket.Handler(echo).ServeHTTP(hijackable{w}, r)
})

type hijackable struct{ http.ResponseWriter }

func (h hijackable) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(h.ResponseWriter).Hijack()
}

func echo(ws *websocket.Conn) {
	for {
		var f frame
		if err := frames.Receive(ws, &f); err != nil {
			return
		}
		if err := frames.Send(ws, f); err != nil {
			return
		}
	}
}

func Go(*web.Request) *web.Response { return web.Redirect("/lab/inertia") }

func ShowInertia(r *web.Request) *web.Response {
	return inertia.Render("Lab", inertia.Props{"n": r.URL.Query().Get("n")})
}

func StoreInertia(r *web.Request) *web.Response {
	r.Session().Flash("status", "saved")
	return web.Redirect("/lab/inertia")
}

func Header(*web.Request) *web.Response {
	res := web.Text("header")
	res.Header.Set("X-Lab", "yes")
	return res
}

// Cookie shows the raw Cookie header, to see whether a cookie set from JS
// reaches the app.
var Cookie = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, r.Header.Get("Cookie"))
})

// SetScoped sets a cookie for /lab/scoped only, and one with a foreign Domain.
func SetScoped(*web.Request) *web.Response {
	res := web.Text("set")
	res.Header.Add("Set-Cookie", "scoped=1; Path=/lab/scoped; Max-Age=600")
	return res
}

// SetForeign sets a cookie for another site, which a browser refuses.
func SetForeign(*web.Request) *web.Response {
	res := web.Text("set")
	res.Header.Add("Set-Cookie", "foreign=1; Domain=example.com; Path=/")
	return res
}

var (
	socketsOpen atomic.Int64
	lastCode    atomic.Int64
)

func SocketStats(*web.Request) *web.Response {
	return web.JSON(map[string]any{"open": socketsOpen.Load(), "code": lastCode.Load()})
}

// CloseEcho answers "bye" with a close frame of code 4001, and records the
// code of a close frame from the page.
var CloseEcho = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	websocket.Handler(closeEcho).ServeHTTP(hijackable{w}, r)
})

func closeEcho(ws *websocket.Conn) {
	socketsOpen.Add(1)
	defer socketsOpen.Add(-1)
	for {
		fr, err := ws.NewFrameReader()
		if err != nil {
			lastCode.Store(-1)
			return
		}
		if fr.PayloadType() == websocket.CloseFrame {
			payload, _ := io.ReadAll(fr)
			if len(payload) >= 2 {
				lastCode.Store(int64(payload[0])<<8 | int64(payload[1]))
			}
			return
		}
		handled, err := ws.HandleFrame(fr)
		if err != nil || handled == nil {
			continue
		}
		data, _ := io.ReadAll(handled)
		if string(data) == "bye" {
			ws.WriteClose(4001)
			return
		}
	}
}

// Away redirects to another origin.
// Away redirects to about:blank, or to the URL in "to". A port-mode window
// refuses an HTTP redirect to about:, as a browser does, so its check sends
// a URL of another origin.
func Away(r *web.Request) *web.Response {
	if to := r.URL.Query().Get("to"); to != "" {
		return web.Redirect(to)
	}
	return web.Redirect("about:blank#away")
}

func Redirect307(*web.Request) *web.Response {
	res := web.Redirect("/lab/body")
	res.Status = http.StatusTemporaryRedirect
	return res
}

// Body answers the size and the start of the request body.
var Body = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	head := data[:min(len(data), 16)]
	fmt.Fprintf(w, "%d %s", len(data), head)
})

var ticks atomic.Int64

// Tick counts each second, and writes to the lab log when the app stops.
var Tick = laravel.Tick{
	Name:          "lab-tick",
	Every:         time.Second,
	RunOnShutdown: true,
	Run: func(ctx context.Context) error {
		n := ticks.Add(1)
		host, _ := laravel.CurrentHost(ctx)
		line := fmt.Sprintf("tick %d at %s, host kind %d, command %s\n", n, time.Now().Format(time.TimeOnly), host.Kind, host.Command)
		return os.WriteFile("storage/logs/ticks.log", []byte(line), 0o600)
	},
}

// Linked is the target of the lab's deep links. It writes where the link
// came from: the start of the app, or a later copy.
func Linked(r *web.Request) *web.Response {
	lab(`{"name":"deep link","from":` + strconv.Quote(r.URL.Query().Get("from")) + `}`)
	return web.Text("linked")
}

func Ticks(*web.Request) *web.Response { return web.JSON(map[string]any{"ticks": ticks.Load()}) }

func lab(line string) {
	f, err := os.OpenFile("storage/logs/lab.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.TimeOnly), line)
		f.Close()
	}
}

// Proto echoes each message, and picks the last subprotocol that the page
// offers.
var Proto = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	websocket.Server{
		Handshake: func(cfg *websocket.Config, _ *http.Request) error {
			if n := len(cfg.Protocol); n > 0 {
				cfg.Protocol = cfg.Protocol[n-1:]
			}
			return nil
		},
		Handler: echo,
	}.ServeHTTP(hijackable{w}, r)
})
