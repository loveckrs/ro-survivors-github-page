//go:build !windows

package main

import (
	"context"
	"log"
)

func launchAdminDesktop(_ context.Context, _ context.CancelFunc, _, _ string) {
	log.Print("此系統不支援 Windows 桌面管理台；遊戲後端照常運行。")
}
