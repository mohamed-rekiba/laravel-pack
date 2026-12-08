// The lab is a small app that runs the conformance suite of the window with
// no port. See docs/window-protocol.md.
package main

import (
	pack "github.com/mohamed-rekiba/laravel-pack"

	"app/bootstrap"
)

func main() {
	pack.Run(bootstrap.Options())
}
