package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Static files are loaded from disk, so later pulls don't need a server restart.
var frontendVersionedPath = regexp.MustCompile(`^/__ro/[a-f0-9]{24}/`)

func frontendReleaseRoutes(mux *http.ServeMux, root string) {
	files := http.FileServer(http.Dir(root))
	release := func() ([]byte, string, error) {
		index, err := os.ReadFile(filepath.Join(root, "index.html"))
		if err != nil {
			return nil, "", err
		}
		worker, err := os.ReadFile(filepath.Join(root, "sw.js"))
		if err != nil {
			return nil, "", err
		}
		h := sha256.New()
		h.Write(index)
		h.Write(worker)
		return index, hex.EncodeToString(h.Sum(nil)[:12]), nil
	}
	mux.HandleFunc("GET /api/frontend-release", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		_, version, err := release()
		if err != nil {
			failure(w, 503, "unavailable")
			return
		}
		reply(w, 200, map[string]string{"release": version})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if prefix := frontendVersionedPath.FindString(r.URL.Path); prefix != "" {
			request := r.Clone(r.Context())
			request.URL.Path = "/" + strings.TrimPrefix(r.URL.Path, prefix)
			request.URL.RawPath = ""
			files.ServeHTTP(w, request)
			return
		}
		if r.URL.Path == "/sw.js" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || (r.URL.Path != "/" && r.URL.Path != "/index.html") {
			files.ServeHTTP(w, r)
			return
		}
		index, version, err := release()
		if err != nil {
			http.Error(w, "Game files unavailable", 503)
			return
		}
		index = bytes.ReplaceAll(index, []byte(`="./build/`), []byte(`="./__ro/`+version+`/build/`))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method != http.MethodHead {
			_, _ = w.Write(index)
		}
	})
}
