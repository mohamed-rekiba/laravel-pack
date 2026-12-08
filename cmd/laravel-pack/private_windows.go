package main

import (
	"os"
	"path/filepath"
)

// private reports whether info is of a real folder. Build does not check
// the owner or the access list of the folder on Windows.
func private(info os.FileInfo) bool {
	return info.IsDir()
}

// defaultCargoLinkFolder is on the system drive, outside the home folder.
func defaultCargoLinkFolder() string {
	return filepath.Join(os.Getenv("SystemDrive")+`\`, "laravel-pack")
}
