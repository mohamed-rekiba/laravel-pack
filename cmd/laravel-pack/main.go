// Command laravel-pack builds a Laravel for Go app with laravel-pack.
//
// Install it as a tool of the app, and run it from the root of the app:
//
//	go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack
//	go tool laravel-pack init
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// moduleVersion is a variable so that tests can set the version of the CLI.
var moduleVersion = config.ModuleVersion

const usage = `laravel-pack builds a Laravel for Go app into a binary, a desktop app, or OS packages.

Usage:
  laravel-pack <command> [flags]
  laravel-pack init [--mode embed|desktop] [--dry-run]
  laravel-pack build [--platform linux|windows|macos] [--skip-assets]

Commands:
  init      Set up the app: the config, main.go, and the generated file
  check     Check laravel-pack.json and the app icon
  doctor    Check the app and this computer for a build, and build nothing
  build     Build the frontend and each binary target into the output folder
  version   Print the version of laravel-pack
`

func main() {
	os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr))
}

// run runs the command in args against the app in dir, and returns the exit
// code.
func run(args []string, dir string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		say(stderr, "%s", usage)
		return 2
	}
	switch args[0] {
	case "init":
		return initCommand(args[1:], dir, stdout, stderr)
	case "check":
		return checkCommand(args[1:], dir, stdout, stderr)
	case "doctor":
		return doctorCommand(args[1:], dir, stdout, stderr)
	case "build":
		return buildCommand(args[1:], dir, stdout, stderr)
	case "version":
		say(stdout, "laravel-pack %s\n", version())
		return 0
	case "help", "-h", "--help":
		say(stdout, "%s", usage)
		return 0
	default:
		say(stderr, "laravel-pack: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// version is the version of the CLI, or (devel) for a build from source.
func version() string {
	if v := moduleVersion(); v != "" {
		return v
	}
	return "(devel)"
}

// say writes a message for the developer. A terminal that fails to take it
// leaves the CLI no better place to report that, so say drops the error.
func say(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
