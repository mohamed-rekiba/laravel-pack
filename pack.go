// Package pack runs a Laravel for Go app that laravel-pack built: with its
// assets folder, and for a desktop app with a native window.
//
// The app's main calls Run in place of laravel.Run:
//
//	func main() { pack.Run(bootstrap.Options()) }
//
// The generated file that the laravel-pack CLI writes calls Embed, and for
// a desktop app desktop.Enable, before main runs. Without it, Run is
// laravel.Run.
package pack

import (
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	laravel "go.laravel.com"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/native"
)

// App is what the window of a desktop app needs to run the app.
type App struct {
	Options laravel.Options
	Config  config.Config
	// Icon is the app icon, a PNG.
	Icon []byte
	// DataDir is the absolute path of the data directory.
	DataDir string
}

var (
	embedded fs.FS
	window   func(*App) int
)

// Embed hands the files of the generated file to Run: the assets folder, the
// config, and the app icon. Only the generated file calls it.
func Embed(files fs.FS) {
	embedded = files
}

// UseWindow makes Run open a window when the app starts with no arguments,
// or with a URL of its deep link scheme.
// Only desktop.Enable calls it.
func UseWindow(run func(*App) int) {
	window = run
}

// Run starts the app. With arguments, such as migrate, it runs that console
// command. It does not return.
func Run(options laravel.Options) {
	if embedded == nil {
		laravel.Run(options)
		return
	}

	app, err := prepare(options, embedded, window != nil)
	if err != nil {
		log.Fatal(err)
	}
	if window != nil && opensWindow(app.Config, os.Args) {
		os.Exit(window(app))
	}
	laravel.Run(options)
}

// opensWindow reports whether the app opens its window: with no arguments, or
// with a URL of its deep link scheme, which the OS passes when it opens the
// app for such a URL.
func opensWindow(cfg config.Config, args []string) bool {
	if len(args) == 1 {
		return true
	}
	return len(args) == 2 && cfg.DeepLink != nil && strings.HasPrefix(strings.ToLower(args[1]), cfg.DeepLink.Scheme+":")
}

// prepare reads the config, makes the data directory the app's root, puts
// the assets in its public folder, sets the env defaults, and for a desktop
// app makes sure of an APP_KEY.
func prepare(options laravel.Options, files fs.FS, desktop bool) (*App, error) {
	raw, err := fs.ReadFile(files, config.File)
	if err != nil {
		return nil, fmt.Errorf("the generated file embeds no %s: %w", config.File, err)
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		return nil, err
	}
	icon, err := fs.ReadFile(files, cfg.Icon)
	if err != nil && desktop {
		return nil, fmt.Errorf("the generated file embeds no app icon at %s: %w", cfg.Icon, err)
	}

	// The folder of assets that the binary does not embed, found before a
	// desktop app enters its data directory.
	var folder string
	if !cfg.Assets.Embed {
		if folder, err = assetsFolder(cfg.Assets.Dir); err != nil {
			return nil, err
		}
	}

	dir, err := dataDir(cfg.Slug, desktop)
	if err != nil {
		return nil, err
	}
	if desktop {
		if err := enter(dir); err != nil {
			return nil, err
		}
	}

	if err := usePublic(cfg, files, folder, filepath.Join(dir, "public")); err != nil {
		return nil, err
	}
	// The framework writes into these folders, such as a SQLite file or a
	// log, but does not make them, and a new data directory has none.
	for _, folder := range []string{"app", "logs"} {
		if err := os.MkdirAll(filepath.Join(dir, "storage", folder), 0o755); err != nil {
			return nil, err
		}
	}

	// The process environment and dir/.env win over the env defaults.
	env, err := cfg.EnvDefaults(func(name string) ([]byte, error) { return fs.ReadFile(files, name) })
	if err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(env)) {
		if err := native.DefaultEnv(dir, name, env[name]); err != nil {
			return nil, fmt.Errorf("env.%s: %w", name, err)
		}
	}

	if desktop {
		if err := ensureKey(dir, cfg.Identifier); err != nil {
			return nil, err
		}
	}
	return &App{Options: options, Config: cfg, Icon: icon, DataDir: dir}, nil
}

// dataDir is APP_BASE_PATH when it is set. Else, in a desktop app, it is the
// folder for the slug in the user's config folder, and for a server the
// working directory. A desktop app may start from any folder, such as / when
// a file manager opens it.
func dataDir(slug string, desktop bool) (string, error) {
	dir := os.Getenv("APP_BASE_PATH")
	if dir == "" && desktop {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(configDir, slug)
	}
	if dir == "" {
		dir = "."
	}
	return filepath.Abs(dir)
}

// enter makes dir the app's root. The framework reads APP_BASE_PATH from the
// process environment only, because it loads .env later, from that root.
func enter(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return os.Setenv("APP_BASE_PATH", dir)
}
