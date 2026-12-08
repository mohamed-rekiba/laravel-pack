package desktop

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/crypt"

	pack "github.com/mohamed-rekiba/laravel-pack"
	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// runNoPort shows the app in a window with no port: the window loads the
// custom scheme, and the bridge hands each request to the app's handler. See
// docs/window-protocol.md.
//
// The window runs inside the console command laravel-pack:window, which is
// long-running and has ticks. So the framework runs the app's ticks while the
// window is open. When the window closes, the bridge ends its channels, gives
// its other requests the shutdown timeout, and the framework then waits for
// background work and runs the ticks that run on shutdown.
func runNoPort(app *pack.App) int {
	if err := os.Setenv("APP_URL", appOrigin); err != nil {
		log.Print(err)
		return 1
	}
	window := &windowCommand{}
	appOptions := app.Options
	appOptions.Packages = slices.Concat(appOptions.Packages, []laravel.Package{windowPackage{window}})
	server, err := laravel.New(appOptions)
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
	cookies := openJar(filepath.Join(app.DataDir, "storage", "window-cookies"), seal, open)

	cfg := app.Config
	samePath := func(path string) string { return path }
	h := &wailsHost{cfg: cfg, openURL: samePath, pageURL: samePath}
	b := newBridge(server, cookies, h, options{
		appOrigin:       appOrigin,
		pageOrigin:      pageOrigin,
		binding:         bindingOf(os.Getenv("LARAVEL_PACK_BINDING")),
		dropConditional: dropConditional,
		externalLinks:   cfg.Window.ExternalLinks,
	})
	newUI(app, h, b)
	h.ui.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		h.openFirst()
	})
	pack.UseLoader(h.load)

	window.run = func(ctx context.Context) error {
		// Ctrl+C or SIGTERM closes the window, and the app stops cleanly.
		signalled, release := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer release()
		stopQuit := context.AfterFunc(signalled, h.ui.Quit)
		defer stopQuit()

		stopLocal := func(time.Duration) {}
		if cfg.Window.LocalSocket {
			listener, cleanup, err := listenLocal(app)
			if err != nil {
				return err
			}
			stopLocal = serveLocal(server, hostOf(appOrigin), listener, cleanup)
		}

		err := h.ui.Run()
		timeout := server.Config().Server.ShutdownTimeout
		b.shutdown(timeout)
		stopLocal(timeout)
		return err
	}
	return exitCode(server.Call(context.Background(), console.New(nil, os.Stdout, os.Stderr), window.Name()))
}

// bindingOf returns the binding that LARAVEL_PACK_BINDING names, else the
// platform's. The conformance suite sets it to run each binding.
func bindingOf(name string) binding {
	switch name {
	case "stream":
		return streamBinding{}
	case "message":
		return messageBinding{}
	}
	return defaultBinding
}

func hostOf(origin string) string {
	u, err := url.Parse(origin)
	if err != nil {
		return "localhost"
	}
	return u.Host
}

// deepLinkPath returns the path in the app of a URL of the app's deep link
// scheme, or "". notes://auth/callback?code=1 is /auth/callback?code=1.
func deepLinkPath(cfg config.Config, link string) string {
	if cfg.DeepLink == nil {
		return ""
	}
	u, err := url.Parse(link)
	if err != nil || !strings.EqualFold(u.Scheme, cfg.DeepLink.Scheme) {
		return ""
	}
	path := "/" + strings.TrimPrefix(u.Host+u.Path, "/")
	if u.Opaque != "" {
		path = "/" + strings.TrimPrefix(u.Opaque, "/")
	}
	target := &url.URL{Path: path, RawQuery: u.RawQuery}
	return target.RequestURI()
}

// newUI makes the Wails app of the window, for each mode. One copy of the
// app runs at a time: a later start gives its deep link to the first copy,
// or brings its window to the front. The first window opens on the path of
// the deep link that started the app, else on /.
func newUI(app *pack.App, h *wailsHost, assets http.Handler) *application.App {
	cfg := app.Config
	h.start = "/"
	if len(os.Args) == 2 {
		if path := deepLinkPath(cfg, os.Args[1]); path != "" {
			h.start, h.startLink = path, os.Args[1]
		}
	}
	h.ui = application.New(application.Options{
		Name: cfg.Name,
		Icon: app.Icon,
		// GTK uses the app ID as the Wayland app ID, which must match the file
		// name of the desktop entry.
		Linux:  application.LinuxOptions{ApplicationID: cfg.Identifier},
		Assets: application.AssetOptions{Handler: assets, DisableLogging: !debug},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               cfg.Identifier,
			OnSecondInstanceLaunch: h.secondLaunch,
		},
	})
	// On macOS a deep link comes as an event, also the one that starts the
	// app.
	h.ui.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(event *application.ApplicationEvent) {
		h.deepLink(event.Context().URL())
	})
	return h.ui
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

// wailsHost is the host of the Go runtime library: Wails.
type wailsHost struct {
	ui  *application.App
	cfg config.Config
	// openURL is the URL of a new window on a path of the app, and pageURL
	// the URL of the path in an open window. With a port, a new window first
	// gets the launch secret.
	openURL, pageURL func(path string) string
	// port says that the window loads the app over HTTP, on a port.
	port bool

	mu    sync.Mutex
	first application.Window
	// opened says that the first window opened. Until then, a deep link
	// changes start, the path that the first window opens on.
	opened bool
	start  string
	// startLink is the deep link that started the app. Wails also sends it
	// as an event on Linux and Windows, and the window loads it only once:
	// an OAuth code works once.
	startLink string
}

func (h *wailsHost) exec(js string) {
	for _, window := range h.ui.Window.GetAll() {
		window.ExecJS(js)
	}
}

// openFirst opens the first window, on start.
func (h *wailsHost) openFirst() {
	h.mu.Lock()
	h.opened = true
	start := h.start
	h.mu.Unlock()
	if h.port {
		preparePort(h.cfg.Identifier)
	}
	if h.main() == nil {
		h.openWindow(start)
	}
}

func (h *wailsHost) openWindow(path string) {
	window := h.ui.Window.NewWithOptions(windowOptions(h.cfg, h.openURL(path)))
	h.mu.Lock()
	if h.first == nil {
		h.first = window
	}
	h.mu.Unlock()
}

func (h *wailsHost) openBrowser(target string) {
	if err := h.ui.Browser.OpenURL(target); err != nil {
		log.Printf("laravel-pack: open %s: %v", target, err)
	}
}

func (h *wailsHost) saveFile(name string) (string, error) {
	return h.ui.Dialog.SaveFile().SetFilename(name).PromptForSingleSelection()
}

// main returns the first window that is still open, or nil.
func (h *wailsHost) main() application.Window {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.first != nil {
		if _, open := h.ui.Window.GetByID(h.first.ID()); open {
			return h.first
		}
	}
	windows := h.ui.Window.GetAll()
	if len(windows) == 0 {
		return nil
	}
	h.first = windows[0]
	return h.first
}

// deepLink loads the path of a deep link in the main window.
func (h *wailsHost) deepLink(link string) {
	h.mu.Lock()
	started := link == h.startLink
	if started {
		h.startLink = ""
	}
	h.mu.Unlock()
	if started {
		return
	}
	if path := deepLinkPath(h.cfg, link); path != "" {
		h.load(path)
	}
}

// load loads a path of the app in the main window, and brings the window
// forward. A deep link and a loopback sign-in end here.
func (h *wailsHost) load(path string) {
	h.mu.Lock()
	if !h.opened {
		h.start = path
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()
	window := h.main()
	if window == nil {
		h.openWindow(path)
		return
	}
	window.SetURL(h.pageURL(path))
	window.UnMinimise()
	window.Show()
	window.Focus()
}

// secondLaunch takes the start of a second copy of the app: it brings the
// window forward, and loads the deep link that the OS passed to the copy.
func (h *wailsHost) secondLaunch(data application.SecondInstanceData) {
	for _, arg := range data.Args {
		if deepLinkPath(h.cfg, arg) != "" {
			h.deepLink(arg)
			return
		}
	}
	if window := h.main(); window != nil {
		window.UnMinimise()
		window.Show()
		window.Focus()
	}
}
