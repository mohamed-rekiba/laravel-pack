package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/lab"
	"app/resources"
	"app/routes"
)

func Options() laravel.Options {
	return laravel.Options{
		// The window with a port opens when /up answers.
		Routes: laravel.Routes{Web: routes.Web, Health: "/up"},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(inertia.Middleware{Share: share})
		},
		Views: resources.Views,
		Ticks: []laravel.Tick{lab.Tick},
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{"status": r.Session().Get("status")}, nil
}
