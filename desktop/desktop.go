// Package desktop shows the app in a native window, through Wails. Only the
// generated file of desktop mode imports it, so an app in embed mode does not
// link Wails.
package desktop

import (
	"context"
	"errors"
	"log"
	"os"
	"runtime"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	laravel "go.laravel.com"
	"go.laravel.com/console"

	pack "github.com/mohamed-rekiba/laravel-pack-go"
	"github.com/mohamed-rekiba/laravel-pack-go/internal/native"
)

// Enable makes pack.Run open a window when the app starts with no arguments.
// The generated file calls it.
func Enable() {
	pack.UseWindow(run)
}

// run serves the app on a free port on 127.0.0.1 and shows it in a window.
// Closing the window stops the server, and a server that stops closes the
// window. It returns the exit code.
func run(app *pack.App) int {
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

	// A Windows GUI program has no console, so stderr logs go nowhere.
	if runtime.GOOS == "windows" {
		if err := native.DefaultEnv(app.DataDir, "LOG_CHANNEL", "daily"); err != nil {
			log.Print(err)
			return 1
		}
	}
	if runtime.GOOS == "linux" {
		if err := installEntry(app); err != nil {
			log.Printf("the app icon is not installed: %v", err)
		}
	}

	server, err := laravel.New(app.Options)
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

	cfg := app.Config
	ui := application.New(application.Options{
		Name: cfg.Name,
		Icon: app.Icon,
		// GTK uses the app ID as the Wayland app ID, which must match the file
		// name of the desktop entry.
		Linux: application.LinuxOptions{ApplicationID: cfg.Identifier},
	})
	served := make(chan error, 1)
	// Quit before the event loop runs does nothing, so the server starts only
	// once the loop can take the Quit that follows a server that stops.
	ui.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() {
			served <- server.Run(ctx)
			ui.Quit()
		}()
		go func() {
			if native.WaitUntilUp(ctx, url+"/up") == nil {
				ui.Window.NewWithOptions(application.WebviewWindowOptions{
					Title:         cfg.Window.Title,
					Width:         cfg.Window.Width,
					Height:        cfg.Window.Height,
					MinWidth:      cfg.Window.MinWidth,
					MinHeight:     cfg.Window.MinHeight,
					DisableResize: !cfg.Window.IsResizable(),
					URL:           url,
				})
			}
		}()
	})

	if err := ui.Run(); err != nil {
		log.Print(err)
		return 1
	}
	stop()
	return exitCode(<-served)
}

// installEntry writes a desktop entry for a raw binary, so the window gets its
// icon. An OS package installs the entry for every user, so then it does
// nothing.
func installEntry(app *pack.App) error {
	id := app.Config.Identifier
	if native.Installed(id) {
		return nil
	}
	dataHome, err := native.DataHome()
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	categories := []string{"Utility"}
	if app.Config.Linux != nil && len(app.Config.Linux.Categories) > 0 {
		categories = app.Config.Linux.Categories
	}
	entry := native.Entry{
		ID:         id,
		Name:       app.Config.Name,
		Comment:    app.Config.Description,
		Exec:       executable,
		Categories: categories,
		Icon:       app.Icon,
	}
	return entry.Install(dataHome)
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
