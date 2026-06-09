package server

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

// Console static assets (populated by: make web-build-embed).
//
//go:embed all:console-dist
var consoleDist embed.FS

// ConsoleEnabled reports whether embedded frontend assets are present.
func ConsoleEnabled() bool {
	entries, err := consoleDist.ReadDir("console-dist")
	return err == nil && len(entries) > 0
}

// ConsoleHandler serves the React SPA (index.html fallback for client routes).
func ConsoleHandler() http.Handler {
	if !ConsoleEnabled() {
		return nil
	}
	sub, err := fs.Sub(consoleDist, "console-dist")
	if err != nil {
		return nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := sub.Open(path); err != nil {
			path = "index.html"
		}
		data, err := fs.ReadFile(sub, path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if ct := mime.TypeByExtension(filepath.Ext(path)); ct != "" {
			w.Header().Set("Content-Type", ct)
		} else if strings.HasSuffix(path, ".html") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			return
		}
		_, _ = w.Write(data)
	})
}
