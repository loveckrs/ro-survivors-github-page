package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Static files are loaded from disk, so later pulls don't need a server restart.
var frontendVersionedPath = regexp.MustCompile(`^/__ro/[a-f0-9]{24}/`)

func frontendReleaseRoutes(mux *http.ServeMux, root string, lifecycle ...context.Context) {
	files := http.FileServer(http.Dir(root))
	hub := &frontendReleaseHub{root: root, clients: make(map[chan string]struct{})}
	if len(lifecycle) > 0 {
		hub.stop = lifecycle[0].Done()
	}
	release := hub.snapshot
	mux.HandleFunc("GET /api/frontend-release", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		_, version, err := release()
		if err != nil {
			failure(w, 503, "unavailable")
			return
		}
		reply(w, 200, map[string]string{"release": version})
	})
	mux.HandleFunc("GET /api/frontend-release/events", hub.stream)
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

const frontendReleaseScanInterval = 750 * time.Millisecond

type frontendReleaseStamp struct {
	name     string
	size     int64
	modified int64
}

type frontendReleaseHub struct {
	root     string
	mu       sync.Mutex
	next     time.Time
	stamps   []frontendReleaseStamp
	index    []byte
	version  string
	err      error
	clients  map[chan string]struct{}
	watching bool
	stop     <-chan struct{}
}

// All clients share the same scan. File contents are hashed only when metadata
// changes, including single-file frontend fixes that don't touch sw.js.
func (h *frontendReleaseHub) snapshot() ([]byte, string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if now.Before(h.next) {
		return h.index, h.version, h.err
	}
	h.next = now.Add(frontendReleaseScanInterval)
	stamps, index, version, err := h.read()
	h.err = err
	if err == nil && version != h.version {
		for c := range h.clients {
			select {
			case <-c:
			default:
			}
			c <- version
		}
	}
	if err == nil {
		h.stamps, h.index, h.version = stamps, index, version
	}
	return h.index, h.version, h.err
}

func (h *frontendReleaseHub) read() ([]frontendReleaseStamp, []byte, string, error) {
	names := []string{"index.html", "sw.js"}
	entries, err := os.ReadDir(filepath.Join(h.root, "build"))
	if err != nil {
		return nil, nil, "", err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && (strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".css")) {
			names = append(names, filepath.Join("build", name))
		}
	}
	stamps := make([]frontendReleaseStamp, 0, len(names))
	for _, name := range names {
		info, err := os.Stat(filepath.Join(h.root, name))
		if err != nil {
			return nil, nil, "", err
		}
		stamps = append(stamps, frontendReleaseStamp{name, info.Size(), info.ModTime().UnixNano()})
	}
	if h.version != "" && slices.Equal(stamps, h.stamps) {
		return h.stamps, h.index, h.version, nil
	}
	index, err := os.ReadFile(filepath.Join(h.root, "index.html"))
	if err != nil {
		return nil, nil, "", err
	}
	sum := sha256.New()
	for _, stamp := range stamps {
		fmt.Fprintf(sum, "%s\x00%d\x00", filepath.ToSlash(stamp.name), stamp.size)
		if stamp.name == "index.html" {
			sum.Write(index)
			continue
		}
		f, err := os.Open(filepath.Join(h.root, stamp.name))
		if err != nil {
			return nil, nil, "", err
		}
		_, err = io.Copy(sum, f)
		f.Close()
		if err != nil {
			return nil, nil, "", err
		}
	}
	return stamps, index, hex.EncodeToString(sum.Sum(nil)[:12]), nil
}

func (h *frontendReleaseHub) subscribe() (chan string, func()) {
	c := make(chan string, 1)
	h.mu.Lock()
	h.clients[c] = struct{}{}
	if h.version != "" {
		c <- h.version
	}
	if !h.watching {
		h.watching = true
		go h.watch()
	}
	h.mu.Unlock()
	return c, func() { h.mu.Lock(); delete(h.clients, c); h.mu.Unlock() }
}

func (h *frontendReleaseHub) watch() {
	timer := time.NewTicker(frontendReleaseScanInterval)
	defer timer.Stop()
	for {
		select {
		case <-h.stop:
			return
		case <-timer.C:
		}
		h.mu.Lock()
		if len(h.clients) == 0 {
			h.watching = false
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()
		_, _, _ = h.snapshot()
	}
}

func (h *frontendReleaseHub) stream(w http.ResponseWriter, r *http.Request) {
	if _, _, err := h.snapshot(); err != nil {
		failure(w, 503, "unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	out := http.NewResponseController(w)
	write := func(s string) bool {
		_ = out.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err := io.WriteString(w, s)
		if err == nil {
			err = out.Flush()
		}
		_ = out.SetWriteDeadline(time.Time{})
		return err == nil
	}
	events, done := h.subscribe()
	defer done()
	if !write("retry: 1000\n\n") {
		return
	}
	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-h.stop:
			return
		case v := <-events:
			if !write("data: " + v + "\n\n") {
				return
			}
		case <-keepalive.C:
			if !write(": keepalive\n\n") {
				return
			}
		}
	}
}
