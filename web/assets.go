// Package web serves Auditproof's dependency-free, same-origin console.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed public/index.html public/styles.css public/app.js public/helpers.mjs public/finance.mjs public/finance-helpers.mjs public/reports.mjs public/mfa.mjs
var assets embed.FS

// Handler returns a handler for the console's explicit public asset paths.
// API authentication and security headers belong to the server middleware.
func Handler() http.Handler {
	root, err := fs.Sub(assets, "public")
	if err != nil {
		panic(err) // Static embed layout is fixed at compile time.
	}
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/", "/styles.css", "/app.js", "/helpers.mjs", "/finance.mjs", "/finance-helpers.mjs", "/reports.mjs", "/mfa.mjs":
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			files.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}
