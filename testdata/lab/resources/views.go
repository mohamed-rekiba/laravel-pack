package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

// Views holds the root view of Inertia, app.html.
var Views, _ = fs.Sub(files, "views")
