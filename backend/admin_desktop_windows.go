//go:build windows

package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func launchAdminDesktop(ctx context.Context, origin, secret string) {
	root := os.Getenv("SystemRoot")
	if root == "" {
		log.Print("Windows 系統路徑不存在，無法開啟桌面管理台。遊戲後端仍會運行。")
		return
	}
	powershell := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	script, err := filepath.Abs("admin-desktop.ps1")
	if err != nil {
		log.Printf("找不到桌面管理台腳本：%v", err)
		return
	}
	if _, err = os.Stat(script); err != nil {
		log.Printf("找不到桌面管理台腳本：%v。請確認整個分支已更新。", err)
		return
	}
	cmd := exec.CommandContext(ctx, powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA",
		"-ExecutionPolicy", "RemoteSigned", "-File", script, "-BaseAddress", origin, "-BackendPid", strconv.Itoa(os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	cmd.Stdin = strings.NewReader(secret + "\n")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil && ctx.Err() == nil {
		log.Printf("Windows 桌面管理台未正常開啟或已結束：%v。遊戲後端仍會運行。", err)
	}
}
