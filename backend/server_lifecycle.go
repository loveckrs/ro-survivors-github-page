package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"
)

func superviseAdminDesktop(ctx context.Context, requestStop context.CancelFunc, run func() error) {
	err := run()
	if ctx.Err() != nil {
		// The backend initiated shutdown; CommandContext is already closing the child.
		return
	}
	if err != nil {
		log.Printf("Windows 桌面控制台未能啟動或異常退出：%v。正在停止遊戲後端。", err)
	} else {
		log.Print("桌面控制台已關閉，正在停止遊戲後端。")
	}
	requestStop()
}

// ListenAndServe returns as soon as the listener closes, which can be before
// Shutdown has drained requests. Wait here so the database remains open.
func serveGameUntilStopped(stop context.Context, server *http.Server, serve func() error) error {
	done := make(chan error, 1)
	go func() { done <- serve() }()

	var err error
	select {
	case err = <-done:
	case <-stop.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if shutdownErr := server.Shutdown(ctx); shutdownErr != nil {
			log.Printf("遊戲後端停止等待：%v", shutdownErr)
			_ = server.Close()
		}
		cancel()
		err = <-done
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
