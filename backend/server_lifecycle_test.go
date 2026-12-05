package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestAdminDesktopStopsServerAfterInFlightRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	requestEntered, requestFinish := make(chan struct{}), make(chan struct{})
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(requestEntered)
		<-requestFinish
		_, _ = io.WriteString(w, "completed")
	})}
	defer s.Close()
	defer func() {
		select {
		case <-requestFinish:
		default:
			close(requestFinish)
		}
	}()
	done := make(chan error, 1)
	go func() { done <- serveGameUntilStopped(ctx, s, func() error { return s.Serve(ln) }) }()
	got := make(chan string, 1)
	go func() {
		client := &http.Client{Timeout: 4 * time.Second}
		r, e := client.Get("http://" + ln.Addr().String())
		if e != nil {
			got <- e.Error()
			return
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		got <- string(body)
	}()
	select {
	case <-requestEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("request never reached handler")
	}

	superviseAdminDesktop(ctx, cancel, func() error { return nil })
	if ctx.Err() == nil {
		t.Fatal("desktop close did not signal backend")
	}
	select {
	case <-done:
		t.Fatal("backend returned before the in-flight request completed")
	case <-time.After(30 * time.Millisecond):
	}
	close(requestFinish)
	if body := <-got; body != "completed" {
		t.Fatalf("in-flight request: %s", body)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("backend did not stop")
	}
}

func TestAdminDesktopExitBothDirections(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	superviseAdminDesktop(ctx, cancel, func() error { return errors.New("desktop startup failed") })
	if ctx.Err() == nil {
		t.Fatal("backend remained live with no desktop")
	}
	stoppedAgain := false
	superviseAdminDesktop(ctx, func() { stoppedAgain = true }, func() error {
		<-ctx.Done()
		return ctx.Err()
	})
	if stoppedAgain {
		t.Fatal("desktop shutdown retriggered a backend stop")
	}
}
