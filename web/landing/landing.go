// Package landing embeds the templates and static assets of the site (E01).
// The Service renders them server-side; the pages need no JavaScript. The
// pictures of static/img are drawn by art/draw.py, which is not embedded.
package landing

import (
	"embed"
	"io/fs"
)

//go:embed templates/*.html
var templates embed.FS

//go:embed static
var static embed.FS

// Templates returns the HTML templates, at the root of the returned FS.
func Templates() fs.FS {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err) // the embedded directory always exists
	}
	return sub
}

// Static returns the static assets (stylesheet, pictures, fonts), at the root
// of the returned FS.
func Static() fs.FS {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err) // the embedded directory always exists
	}
	return sub
}
