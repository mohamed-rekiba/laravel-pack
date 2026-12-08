// Package desktop shows the app in a native window, through Wails. Only the
// generated file of desktop mode imports it, so an app in embed mode does not
// link Wails.
package desktop

import (
	"context"
	"errors"
	"log"
	"os"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	laravel "go.laravel.com"
	"go.laravel.com/console"

	pack "github.com/mohamed-rekiba/laravel-pack"
	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/native"
)

// Enable makes pack.Run open a window when the app starts with no arguments.
// The generated file calls it.
func Enable() {
	pack.UseWindow(run)
}

// run shows the app in a window, in the mode that the config sets for this
// platform. It returns the exit code.
func run(app *pack.App) int {
	if err := prepare(app); err != nil {
		log.Print(err)
		return 1
	}
	if app.Config.Port(thisPlatform) {
		return runPort(app)
	}
	return runNoPort(app)
}

// runPort serves the app on a free port on 127.0.0.1 and shows it in a
// window. The server answers only requests that carry the launch secret,
// which only the window gets.
// Closing the window stops the server, and a server that stops closes the
// window.
func runPort(app *pack.App) int {
	port, err := native.FreePort()
	if err != nil {
		log.Print(err)
		return 1
	}
	url := "http://127.0.0.1:" + strconv.Itoa(port)
	// The framework answers only the host in APP_URL in production.
	for name, value := range map[string]string{"SERVER_HOST": "127.0.0.1", "SERVER_PORT": strconv.Itoa(port), "APP_URL": url} {
		if err := os.Setenv(name, value); err != nil {
			log.Print(err)
			return 1
		}
	}

	launch, err := native.NewLaunchSecret()
	if err != nil {
		log.Print(err)
		return 1
	}
	options := app.Options
	options.Packages = slices.Concat(options.Packages, []laravel.Package{launchPackage{launch}})
	server, err := laravel.New(options)
	if err != nil {
		log.Print(err)
		return 1
	}
	defer func() {
		if err := server.Close(); err != nil {
			log.Print(err)
		}
	}()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	h := &wailsHost{
		cfg:     app.Config,
		openURL: func(path string) string { return url + launch.OpenPath(path) },
		pageURL: func(path string) string { return url + path },
		port:    true,
	}
	ui := newUI(app, h, nil)
	// server.Run reads os.Args, and would take a deep link for the name of a
	// command. newUI has taken the link already.
	os.Args = os.Args[:1]
	served := make(chan error, 1)
	var notUp atomic.Bool
	// Quit before the event loop runs does nothing, so the server starts only
	// once the loop can take the Quit that follows a server that stops.
	ui.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() {
			served <- server.Run(ctx)
			ui.Quit()
		}()
		go func() {
			if err := native.WaitUntilUp(ctx, url+native.ReadyPath, launch); err != nil {
				if ctx.Err() == nil {
					log.Print(err)
					notUp.Store(true)
					ui.Quit()
				}
				return
			}
			h.openFirst()
		}()
	})

	if err := ui.Run(); err != nil {
		log.Print(err)
		return 1
	}
	stop()
	code := exitCode(<-served)
	if notUp.Load() {
		return 1
	}
	return code
}

// windowOptions are the options of a window of the app on url.
func windowOptions(cfg config.Config, url string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:         cfg.Window.Title,
		Width:         cfg.Window.Width,
		Height:        cfg.Window.Height,
		MinWidth:      cfg.Window.MinWidth,
		MinHeight:     cfg.Window.MinHeight,
		DisableResize: !cfg.Window.IsResizable(),
		URL:           url,
	}
}

// launchPackage puts the launch secret first in the global middleware, so
// the app's server answers only the window.
type launchPackage struct{ launch native.LaunchSecret }

func (p launchPackage) Register(app *laravel.Registrar) error {
	app.Middleware(func(m *laravel.Middleware) { m.Global.Prepend(p.launch) })
	return nil
}

func exitCode(err error) int {
	if exit, ok := errors.AsType[*console.ExitError](err); ok {
		if exit.Err != nil {
			log.Print(exit.Err)
		}
		return exit.Code
	}
	if err != nil {
		log.Print(err)
		return 1
	}
	return 0
}
