package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFrontendReleasePush(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "build"), 0755); err != nil {
		t.Fatal(err)
	}
	put := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	put("index.html", `<script src="./build/main.js"></script>`)
	put("sw.js", "//worker")
	put("build/main.js", "// old")
	life, stop := context.WithCancel(context.Background())
	defer stop()
	mux := http.NewServeMux()
	frontendReleaseRoutes(mux, root, life)
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/frontend-release/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal(resp.Status)
	}
	scanner := bufio.NewScanner(resp.Body)
	receive := func() string {
		t.Helper()
		for scanner.Scan() {
			if v, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
				return v
			}
		}
		t.Fatalf("no release event: %v", scanner.Err())
		return ""
	}
	before := receive()
	put("build/main.js", "// changed without editing the worker")
	after := receive()
	if len(before) != 24 || len(after) != 24 || before == after {
		t.Fatalf("%q -> %q", before, after)
	}
	result, err := server.Client().Get(server.URL + "/api/frontend-release")
	if err != nil {
		t.Fatal(err)
	}
	defer result.Body.Close()
	var v struct {
		Release string `json:"release"`
	}
	if err = json.NewDecoder(result.Body).Decode(&v); err != nil || v.Release != after {
		t.Fatal(v, err)
	}
}
