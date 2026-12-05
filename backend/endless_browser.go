package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func endlessBrowser() (string, error) {
	if explicit := strings.TrimSpace(os.Getenv("RO_TOWER_BROWSER")); explicit != "" {
		if p, e := exec.LookPath(explicit); e == nil {
			return p, nil
		}
		return "", fmt.Errorf("RO_TOWER_BROWSER is not an executable browser: %s", explicit)
	}
	names := []string{"msedge", "chrome", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome-headless-shell", "microsoft-edge"}
	for _, n := range names {
		if p, e := exec.LookPath(n); e == nil {
			return p, nil
		}
	}
	if runtime.GOOS == "windows" {
		for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			if root := os.Getenv(key); root != "" {
				for _, parts := range [][]string{{"Microsoft", "Edge", "Application", "msedge.exe"}, {"Google", "Chrome", "Application", "chrome.exe"}} {
					p := filepath.Join(append([]string{root}, parts...)...)
					if st, e := os.Stat(p); e == nil && st.Mode().IsRegular() {
						return p, nil
					}
				}
			}
		}
	}
	return "", errors.New("no Edge, Chrome or Chromium found; set RO_TOWER_BROWSER")
}
func localReplayBrowser[Payload, Result any](browser, root, route, query string, maxResultBytes ...int64) func(context.Context, Payload) (Result, error) {
	resultLimit := int64(3 << 20)
	if len(maxResultBytes) > 0 {
		resultLimit = maxResultBytes[0]
	}

	return func(ctx context.Context, p Payload) (Result, error) {
		var zero Result
		var key [24]byte
		if _, e := rand.Read(key[:]); e != nil {
			return zero, e
		}
		token := hex.EncodeToString(key[:])
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			return zero, e
		}
		defer ln.Close()
		origin := "http://" + ln.Addr().String()
		mux := http.NewServeMux()
		report := make(chan Result, 1)
		internal := route + token
		mux.HandleFunc("GET "+internal, func(w http.ResponseWriter, r *http.Request) { reply(w, 200, p) })
		mux.HandleFunc("POST "+internal, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Origin") != origin || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				w.WriteHeader(403)
				return
			}
			var out Result
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, resultLimit)).Decode(&out) != nil {
				w.WriteHeader(400)
				return
			}
			select {
			case report <- out:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		})
		files := http.FileServer(http.Dir(root))
		mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws") || strings.HasPrefix(r.URL.Path, "/_tower_replay/") || strings.HasPrefix(r.URL.Path, "/_arena_replay/") {
				http.NotFound(w, r)
				return
			}
			// Only the pinned local game can execute or fetch data in this fresh profile.
			// Local inline startup code and WebAssembly support remain available.
			w.Header().Set("Content-Security-Policy", "default-src 'self' data: blob:; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob:; connect-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; worker-src 'self' blob:; frame-src 'none'; object-src 'none'; base-uri 'self'; form-action 'none'")
			w.Header().Set("Referrer-Policy", "no-referrer")
			files.ServeHTTP(w, r)
		}))
		server := &http.Server{Handler: mux, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 45 * time.Second}
		defer server.Close()
		go func() { _ = server.Serve(ln) }()
		profile, e := os.MkdirTemp("", "ro-game-review-")
		if e != nil {
			return zero, e
		}
		defer os.RemoveAll(profile)
		cmd := exec.CommandContext(ctx, browser, "--headless=new", "--user-data-dir="+profile, "--no-first-run", "--disable-extensions", "--disable-background-networking", "--disable-sync", "--no-default-browser-check", "--disable-dev-shm-usage", "--disable-features=Translate", "--enable-unsafe-swiftshader", "--use-angle=swiftshader", "--window-size=1024,768", "--mute-audio", origin+"/?"+query+"="+token)
		if e = cmd.Start(); e != nil {
			return zero, e
		}
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
		stop := func() { _ = cmd.Process.Kill(); <-exited }
		select {
		case out := <-report:
			stop()
			return out, nil
		case e := <-exited:
			select {
			case out := <-report:
				return out, nil
			default:
			}
			if e == nil {
				e = errors.New("browser closed without replay result")
			}
			return zero, e
		case <-ctx.Done():
			stop()
			return zero, ctx.Err()
		}
	}
}
func browserReplayRunner(browser, root string) towerVerifier {
	shared := localReplayBrowser[rankEnvelope, rankPlayback](browser, root, "/_tower_replay/", "towerVerifier")
	return func(ctx context.Context, p rankEnvelope) (rankPlayback, error) {
		if err := rankSafeSnapshot(p.Char); err != nil {
			return rankPlayback{}, err
		}
		return shared(ctx, p)
	}
}
func startTowerRanking(ctx context.Context, db *sql.DB, root string) {
	browser, e := endlessBrowser()
	if e != nil {
		log.Printf("無盡塔排行榜驗證尚未啟動: %v；結算會保持等候，未驗證分數不會上榜", e)
		return
	}
	log.Printf("無盡塔排行榜重播驗證已啟動: %s", filepath.Base(browser))
	go serveRankQueue(ctx, db, browserReplayRunner(browser, root))
}
