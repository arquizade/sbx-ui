// Package resources embeds the templates the framework renders.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

// Views is the embedded resources/views directory.
var Views, _ = fs.Sub(files, "views")
