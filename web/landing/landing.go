// Package landing embeds the templates and static assets of the landing page
// (E01). The Service renders them server-side; the page needs no JavaScript.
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

// Static returns the static assets (CSS), at the root of the returned FS.
func Static() fs.FS {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err) // the embedded directory always exists
	}
	return sub
}
