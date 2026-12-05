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

func launchAdminDesktop(ctx context.Context, requestStop context.CancelFunc, origin, secret string) {
	superviseAdminDesktop(ctx, requestStop, func() error { return runAdminDesktop(ctx, origin, secret) })
}

func runAdminDesktop(ctx context.Context, origin, secret string) error {
	root := os.Getenv("SystemRoot")
	if root == "" {
		return os.ErrNotExist
	}
	powershell := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	script, err := filepath.Abs("admin-desktop.ps1")
	if err != nil {
		log.Printf("找不到桌面管理台腳本：%v", err)
		return err
	}
	if _, err = os.Stat(script); err != nil {
		log.Printf("找不到桌面管理台腳本：%v。請確認整個分支已更新。", err)
		return err
	}
	cmd := exec.CommandContext(ctx, powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA",
		"-ExecutionPolicy", "RemoteSigned", "-File", script, "-BaseAddress", origin, "-BackendPid", strconv.Itoa(os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	cmd.Stdin = strings.NewReader(secret + "\n")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
