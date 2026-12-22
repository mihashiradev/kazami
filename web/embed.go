// Package web embeds the built UI and serves it as a single-page application.
package web

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// dist holds only .gitkeep until the UI is built with "make ui".
//
//go:embed all:dist
var dist embed.FS

// Handler serves the embedded UI.
func Handler() http.Handler {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // impossible: the directory is embedded
	}
	return handler(files)
}

// handler serves files and falls back to index.html for unknown paths, because
// the UI router owns them. Host and container names may contain dots, so a file
// extension does not mean that a path is a file.
func handler(files fs.FS) http.Handler {
	static := http.FileServerFS(files)
	index, indexErr := fs.ReadFile(files, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if info, err := fs.Stat(files, name); err == nil && !info.IsDir() && name != "index.html" && name != ".gitkeep" {
			switch {
			case strings.HasPrefix(name, "assets/"):
				// Vite puts a content hash into these names.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case name == "sw.js" || name == "manifest.webmanifest":
				// An installed application learns about a new version from them.
				w.Header().Set("Cache-Control", "no-cache")
			default:
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			if name == "manifest.webmanifest" {
				w.Header().Set("Content-Type", "application/manifest+json") // the table of types does not have it
			}
			static.ServeHTTP(w, r)
			return
		}
		// A missing asset must be an error: HTML in place of a script would only confuse.
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		if indexErr != nil {
			http.Error(w, "The UI is not built into this binary. Run \"make ui\" and build the hub again.", http.StatusServiceUnavailable)
			return
		}
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
	})
}
