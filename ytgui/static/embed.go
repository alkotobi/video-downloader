// Package static embeds the frontend assets (HTML/CSS/JS) so the app needs no
// external files at runtime.
package static

import (
	"embed"
	"io/fs"
)

//go:embed index.html css js
var files embed.FS

// FS returns the embedded frontend assets, rooted at the static/ directory.
func FS() fs.FS { return files }
