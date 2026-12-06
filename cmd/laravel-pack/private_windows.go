package main

import "os"

// private reports whether info is of a real folder. Build does not check
// the owner or the access list of the folder on Windows.
func private(info os.FileInfo) bool {
	return info.IsDir()
}
