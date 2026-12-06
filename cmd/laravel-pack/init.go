package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/files"
	"github.com/mohamed-rekiba/laravel-pack/internal/generate"
)

// starter is the config that init writes: the required fields, and the mode.
type starter struct {
	Schema     string      `json:"$schema"`
	Name       string      `json:"name"`
	Slug       string      `json:"slug"`
	Version    string      `json:"version"`
	Identifier string      `json:"identifier"`
	Icon       string      `json:"icon"`
	Mode       config.Mode `json:"mode"`
}

// step is one change that init makes to the app.
type step struct {
	verb, path, note string
	// apply makes the change. It is nil for a step that changes nothing.
	apply func() error
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// tidy runs go mod tidy in dir. It is a variable so that tests run without
// the network.
var tidy = func(dir string, stdout, stderr io.Writer) error {
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, stdout, stderr
	return cmd.Run()
}

func initCommand(args []string, dir string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", string(config.Embed), `the mode: "embed" or "desktop"`)
	dryRun := flags.Bool("dry-run", false, "print the changes, and make none")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *mode != string(config.Embed) && *mode != string(config.Desktop) {
		say(stderr, "laravel-pack init: --mode is %q or %q\n", config.Embed, config.Desktop)
		return 2
	}
	modeSet := false
	flags.Visit(func(f *flag.Flag) { modeSet = modeSet || f.Name == "mode" })

	steps, todo, err := plan(dir, config.Mode(*mode), modeSet)
	if err != nil {
		say(stderr, "laravel-pack init: %v\n", err)
		return 1
	}

	goChanged := false
	for _, s := range steps {
		say(stdout, "%-7s %s", s.verb, s.path)
		if s.note != "" {
			say(stdout, ": %s", s.note)
		}
		say(stdout, "\n")
		if s.apply == nil || *dryRun {
			continue
		}
		if err := s.apply(); err != nil {
			say(stderr, "laravel-pack init: %s: %v\n", s.path, err)
			return 1
		}
		goChanged = goChanged || strings.HasSuffix(s.path, ".go")
	}

	switch {
	case *dryRun:
		say(stdout, "Dry run: no file changed.\n")
	case goChanged:
		say(stdout, "run     go mod tidy\n")
		if err := tidy(dir, stdout, stderr); err != nil {
			todo = append(todo, "run go mod tidy: "+err.Error())
		}
	}

	if len(todo) > 0 {
		say(stdout, "\nLeft to do:\n")
		for _, item := range todo {
			say(stdout, "- %s\n", item)
		}
		return 1
	}
	say(stdout, "\nNext: set the name, the identifier, and the app icon in %s, then run %s check\n", config.File, cliCommand(dir))
	return 0
}

// plan lists the changes that make the app in dir ready to build, and what
// is left for the developer to do by hand. It changes nothing.
func plan(dir string, mode config.Mode, modeSet bool) ([]step, []string, error) {
	var steps []step
	var todo []string

	cfg, configStep, err := planConfig(dir, mode, modeSet)
	if err != nil {
		return nil, nil, err
	}
	steps = append(steps, configStep)

	iconPath := filepath.Join(dir, filepath.FromSlash(cfg.Icon))
	if _, err := os.Stat(iconPath); errors.Is(err, fs.ErrNotExist) {
		steps = append(steps, step{"create", cfg.Icon, "a placeholder: replace it with your app icon", func() error {
			return writePlaceholderIcon(iconPath)
		}})
	}

	ignore := []string{cfg.Output}
	if isRust(dir) {
		app, err := readRustApp(dir)
		if err != nil {
			return nil, nil, err
		}
		runtimeStep, left := planRustRuntime(dir, app.runtime)
		if left != "" {
			todo = append(todo, left)
		} else {
			steps = append(steps, runtimeStep)
		}
		mainStep, err := planRustMain(dir)
		if err != nil {
			todo = append(todo, fmt.Sprintf("%s: %v. Add `#[cfg(feature = \"laravel-pack\")] mod laravelpack_gen;`, and with that feature call laravel_pack::run(app::configure, laravelpack_gen::ASSETS) in place of app::configure().run()", rustMain, err))
		} else {
			steps = append(steps, mainStep)
		}
		// Build writes the file again each time, because it lists each
		// file of the frontend build.
		ignore = append(ignore, generate.RustFile)
		steps = append(steps, planGitignore(dir, ignore...))
		return steps, todo, nil
	}

	mainStep, err := planMain(dir)
	if err != nil {
		todo = append(todo, fmt.Sprintf("main.go: %v. Call pack.Run(options) from %s in place of laravel.Run(options)", err, config.Module))
	} else {
		steps = append(steps, mainStep)
	}

	gen, err := generate.Source(cfg)
	if err != nil {
		return nil, nil, err
	}
	genPath := filepath.Join(dir, generate.File)
	if old, err := os.ReadFile(genPath); err == nil && bytes.Equal(old, gen) {
		steps = append(steps, step{"keep", generate.File, "", nil})
	} else {
		steps = append(steps, step{"write", generate.File, "commit it with the app", func() error {
			return files.WriteIfChanged(genPath, gen, 0o644)
		}})
	}

	steps = append(steps, planGitignore(dir, ignore...))
	return steps, todo, nil
}

// planConfig keeps a valid config that is there, or writes a starter config.
func planConfig(dir string, mode config.Mode, modeSet bool) (config.Config, step, error) {
	path := filepath.Join(dir, config.File)
	raw, err := os.ReadFile(path)
	if err == nil {
		cfg, err := config.Parse(raw)
		if err != nil {
			return config.Config{}, step{}, err
		}
		note := ""
		if modeSet && cfg.Mode != mode {
			note = fmt.Sprintf("its mode is %s; change it there to build in %s mode", cfg.Mode, mode)
		}
		return cfg, step{"keep", config.File, note, nil}, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return config.Config{}, step{}, err
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return config.Config{}, step{}, err
	}
	slug := slugOf(filepath.Base(abs))
	data, err := json.MarshalIndent(starter{
		Schema:     config.SchemaURL(moduleVersion()),
		Name:       nameOf(slug),
		Slug:       slug,
		Version:    "0.1.0",
		Identifier: "com.example." + slug,
		Icon:       "resources/images/app-icon.png",
		Mode:       mode,
	}, "", "  ")
	if err != nil {
		return config.Config{}, step{}, err
	}
	data = append(data, '\n')
	cfg, err := config.Parse(data)
	if err != nil {
		return config.Config{}, step{}, err
	}

	schema := "the schema of the latest release"
	if v := moduleVersion(); config.IsRelease(v) {
		schema = "the schema of laravel-pack " + v
	}
	return cfg, step{"create", config.File, schema, func() error {
		return writeNew(path, data)
	}}, nil
}

// planMain changes main.go to import config.Module in place of oldModule,
// and to call pack.Run in place of laravel.Run.
func planMain(dir string) (step, error) {
	path := filepath.Join(dir, "main.go")
	src, err := os.ReadFile(path)
	if err != nil {
		return step{}, err
	}
	changed, moved, err := replaceOldModule(src)
	if err != nil {
		return step{}, err
	}
	var notes []string
	if moved {
		notes = append(notes, "it imports "+config.Module)
	}
	rewritten, err := useRuntime(changed)
	if err != nil && !errors.Is(err, errRunsPack) {
		return step{}, err
	}
	if err == nil {
		changed = rewritten
		notes = append(notes, "it calls pack.Run in place of laravel.Run")
	}
	if len(notes) == 0 {
		return step{"keep", "main.go", "it calls pack.Run", nil}, nil
	}
	return step{"change", "main.go", strings.Join(notes, ", and "), func() error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		return files.WriteIfChanged(path, changed, info.Mode().Perm())
	}}, nil
}

// planGitignore adds each path of paths to .gitignore, such as the output
// folder.
func planGitignore(dir string, paths ...string) step {
	path := filepath.Join(dir, ".gitignore")
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return step{"keep", ".gitignore", err.Error(), nil}
	}
	var missing []string
	for _, p := range paths {
		found := false
		for line := range strings.Lines(string(raw)) {
			found = found || strings.Trim(strings.TrimSpace(line), "/") == p
		}
		if !found {
			missing = append(missing, "/"+p)
		}
	}
	if len(missing) == 0 {
		return step{"keep", ".gitignore", "it ignores " + strings.Join(paths, " and "), nil}
	}
	return step{"change", ".gitignore", "it ignores " + strings.Join(missing, " and "), func() error {
		if len(raw) > 0 && !bytes.HasSuffix(raw, []byte("\n")) {
			raw = append(raw, '\n')
		}
		return files.WriteIfChanged(path, append(raw, strings.Join(missing, "\n")+"\n"...), 0o644)
	}}
}

// writeNew writes a file that must not be there yet.
func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}

// writePlaceholderIcon writes a plain square icon of 1024 pixels, so the
// first build works before the developer adds the real app icon.
func writePlaceholderIcon(path string) error {
	icon := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	draw.Draw(icon, icon.Bounds(), &image.Uniform{color.RGBA{R: 0xF5, G: 0x32, B: 0x06, A: 0xFF}}, image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, icon); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeNew(path, data.Bytes())
}

// slugOf makes a slug from the name of the app's folder, such as notes-app
// from "Notes App".
func slugOf(folder string) string {
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(folder), "-"), "-")
	if slug == "" {
		return "app"
	}
	if slug[0] < 'a' || slug[0] > 'z' {
		return "app-" + slug
	}
	return slug
}

// nameOf makes a name from a slug, such as "Notes App" from notes-app.
func nameOf(slug string) string {
	words := strings.Split(slug, "-")
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}
