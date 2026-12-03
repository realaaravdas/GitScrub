package main

import (
	"flag"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dir := flag.String("dir", "dist", "Directory to serve")
	flag.Parse()

	_ = mime.AddExtensionType(".wasm", "application/wasm")

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		log.Fatalf("resolve dir: %v", err)
	}

	fs := http.FileServer(http.Dir(absDir))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Ensure WASM files always get the proper Content-Type and no stale caching in dev.
		if strings.HasSuffix(r.URL.Path, ".wasm") {
			w.Header().Set("Content-Type", "application/wasm")
		}
		w.Header().Set("Cache-Control", "no-store")

		// SPA fallback to index.html if file does not exist.
		cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		target := filepath.Join(absDir, cleanPath)
		if info, err := os.Stat(target); err != nil || (info.IsDir() && cleanPath != "." && cleanPath != "") {
			if _, idxErr := os.Stat(filepath.Join(target, "index.html")); idxErr != nil {
				http.ServeFile(w, r, filepath.Join(absDir, "index.html"))
				return
			}
		}

		fs.ServeHTTP(w, r)
	})

	log.Printf("GitScrub dev server listening on http://localhost%s (serving %s)", *addr, absDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
