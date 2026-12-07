package desktop

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/crypt"

	pack "github.com/mohamed-rekiba/laravel-pack"
)

// PROTOTYPE: runScheme shows the app in a window with no port. The window
// loads wails://localhost, and the bridge hands each request to the app's
// handler. LARAVEL_PACK_WINDOW=scheme turns it on.
//
// The window runs inside the console command laravel-pack:window, which is
// long-running and has ticks. So the framework runs the app's ticks while
// the window is open. When the window closes, the bridge ends its streams,
// gives its other requests the shutdown timeout, and the framework then
// waits for background work and runs the ticks that run on shutdown. The
// ticks see a command as their host, not the server.
//
// LARAVEL_PACK_SOCKET=1 also serves the app on a Unix socket in the data
// folder, so a local program can call it with no port.
func runScheme(app *pack.App) int {
	if err := os.Setenv("APP_URL", appOrigin); err != nil {
		log.Print(err)
		return 1
	}
	start := os.Getenv("LARAVEL_PACK_START")
	if start == "" {
		start = "/"
	}

	window := &windowCommand{}
	options := app.Options
	options.Packages = slices.Concat(options.Packages, []laravel.Package{windowPackage{window}})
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

	// The cookie file is encrypted with the app's key, which laravel-pack
	// keeps in the keychain of the system.
	keyed := server.Context(context.Background())
	seal := func(s string) (string, error) { return crypt.EncryptString(keyed, s) }
	open := func(s string) (string, error) { return crypt.DecryptString(keyed, s) }
	b := newBridge(server, openJar(filepath.Join(app.DataDir, "storage", "window-cookies"), seal, open))

	cfg := app.Config
	ui := application.New(application.Options{
		Name:   cfg.Name,
		Icon:   app.Icon,
		Linux:  application.LinuxOptions{ApplicationID: cfg.Identifier},
		Assets: application.AssetOptions{Handler: b, DisableLogging: !debug},
	})
	ui.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		ui.Window.NewWithOptions(application.WebviewWindowOptions{
			Title:         cfg.Window.Title,
			Width:         cfg.Window.Width,
			Height:        cfg.Window.Height,
			MinWidth:      cfg.Window.MinWidth,
			MinHeight:     cfg.Window.MinHeight,
			DisableResize: !cfg.Window.IsResizable(),
			URL:           start,
		})
	})

	window.run = func(ctx context.Context) error {
		// Ctrl+C or SIGTERM closes the window, and the app stops cleanly.
		signalled, release := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer release()
		stopQuit := context.AfterFunc(signalled, ui.Quit)
		defer stopQuit()

		stopSocket := func(time.Duration) {}
		if os.Getenv("LARAVEL_PACK_SOCKET") != "" {
			stop, err := serveUnix(server, filepath.Join(app.DataDir, "run", "app.sock"))
			if err != nil {
				return err
			}
			stopSocket = stop
		}

		err := ui.Run()
		timeout := server.Config().Server.ShutdownTimeout
		stopSocket(timeout)
		b.shutdown(timeout)
		return err
	}
	if err := server.Call(context.Background(), console.New(nil, os.Stdout, os.Stderr), window.Name()); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

// windowCommand runs the window. It is long-running and has ticks, so the
// framework runs the app's ticks while the window is open.
type windowCommand struct {
	run func(ctx context.Context) error
}

func (*windowCommand) Name() string        { return "laravel-pack:window" }
func (*windowCommand) Description() string { return "Show the app in its window" }
func (*windowCommand) LongRunning() bool   { return true }
func (*windowCommand) WithTicks() bool     { return true }

func (w *windowCommand) Run(ctx context.Context, _ *console.Console) error {
	if w.run == nil {
		return errors.New("the window runs only when the app starts as a desktop app")
	}
	return w.run(ctx)
}

type windowPackage struct{ window *windowCommand }

func (p windowPackage) Register(app *laravel.Registrar) error {
	app.Commands(p.window)
	return nil
}

// serveUnix serves the app on a Unix socket at path, for local programs. The
// folder is the user's alone, so only the user's programs reach the socket.
// It returns a function that stops the server, and gives the requests still
// running a timeout to finish.
func serveUnix(app http.Handler, path string) (func(time.Duration), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// A socket left by an app that crashed blocks the listen.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		return nil, err
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The framework answers only the host of APP_URL.
		r.Host = "localhost"
		r.RemoteAddr = "127.0.0.1:0"
		app.ServeHTTP(w, r)
	})}
	go func() { _ = srv.Serve(listener) }()
	return func(timeout time.Duration) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if srv.Shutdown(ctx) != nil {
			_ = srv.Close()
		}
		_ = os.Remove(path)
	}, nil
}
