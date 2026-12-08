//go:build linux && !android && (!cgo || purego)

package desktop

import "log"

// persistCookies can't reach WebKitGTK with no cgo, so the window keeps its
// cookies in memory only. laravel-pack builds Linux with cgo.
func persistCookies(string) {
	log.Print("laravel-pack: a build with no cgo keeps the window's cookies in memory only")
}

// addCookieStore can't reach WebKitGTK with no cgo.
func addCookieStore(string) {}
