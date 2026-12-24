package web

import (
	"embed"
	"io/fs"
)

//go:generate npm --prefix ../../ui run build

//go:embed dist
var embedded embed.FS

// Static returns the embedded production React/Vite bundle (index.html,
// favicon.svg and hashed assets). Build it from ui/ with `npm run build`.
func Static() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
