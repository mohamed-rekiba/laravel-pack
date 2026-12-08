package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/lab"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", func(*web.Request) *web.Response { return web.Redirect("/lab.html") })

	route.Get("/lab/session/set", lab.SetSession)
	route.Get("/lab/session/get", lab.GetSession)
	route.Get("/lab/remember", lab.Remember)
	route.Get("/lab/redirect", lab.Redirect)
	route.Post("/lab/redirect", lab.Redirect)
	route.Get("/lab/target", lab.Target)
	route.Post("/lab/form", lab.Form)
	route.Get("/lab/stream", lab.Stream)
	route.Get("/lab/events", lab.Events)
	route.Handle("POST /lab/post", lab.Post)
	route.Handle("POST /lab/upload", lab.Upload)
	route.Handle("POST /lab/report", lab.Report)
	route.Handle("/lab/ws", lab.Echo)
	route.Get("/lab/go", lab.Go)
	route.Get("/lab/attacks", lab.Attacks)
	route.Get("/lab/inertia", lab.ShowInertia)
	route.Post("/lab/inertia", lab.StoreInertia)
	route.Get("/lab/header", lab.Header)
	route.Handle("GET /lab/cookie", lab.Cookie)
	route.Get("/lab/cookie/scoped", lab.SetScoped)
	route.Handle("GET /lab/scoped/echo", lab.Cookie)
	route.Get("/lab/cookie/foreign", lab.SetForeign)
	route.Handle("/lab/ws/close", lab.CloseEcho)
	route.Handle("/lab/ws/proto", lab.Proto)
	route.Get("/lab/ws/stats", lab.SocketStats)
	route.Get("/lab/away", lab.Away)
	route.Post("/lab/r307", lab.Redirect307)
	route.Handle("POST /lab/body", lab.Body)
	route.Get("/lab/ticks", lab.Ticks)
	route.Get("/lab/linked", lab.Linked)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
