//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modShell32       = syscall.NewLazyDLL("shell32.dll")
	procShellExecute = modShell32.NewProc("ShellExecuteW")
)

func launchGameProcess(g *game, onExit func()) (*runningProc, error) {
	exePath, workDir, err := resolveLaunchTarget(g)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(exePath); err != nil {
		return nil, fmt.Errorf("找不到游戏程序：%s", exePath)
	}

	// Admin elevation via Win32 ShellExecuteW("runas")
	if g.cfg.RunAsAdmin {
		verb, _ := syscall.UTF16PtrFromString("runas")
		file, _ := syscall.UTF16PtrFromString(exePath)
		params, _ := syscall.UTF16PtrFromString(strings.TrimSpace(g.cfg.LaunchArgs))
		dir, _ := syscall.UTF16PtrFromString(workDir)
		ret, _, callErr := procShellExecute.Call(
			0,
			uintptr(unsafe.Pointer(verb)),
			uintptr(unsafe.Pointer(file)),
			uintptr(unsafe.Pointer(params)),
			uintptr(unsafe.Pointer(dir)),
			1, // SW_SHOWNORMAL
		)
		if ret <= 32 {
			return nil, fmt.Errorf("管理员启动失败 (code %d): %v", ret, callErr)
		}
		// Elevated processes launched via ShellExecuteW cannot be directly awaited without a job handle;
		// allow manual stop/reset from UI.
		return &runningProc{kill: func() error { return nil }}, nil
	}

	args := splitCommandArgs(g.cfg.LaunchArgs)
	cmd := exec.Command(exePath, args...)
	cmd.Dir = workDir
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动失败：%w", err)
	}

	proc := cmd.Process
	go func() {
		_ = cmd.Wait()
		if onExit != nil {
			onExit()
		}
	}()

	return &runningProc{
		kill: func() error {
			if proc == nil {
				return nil
			}
			return proc.Kill()
		},
	}, nil
}

func openFolderNative(exePath, workDir string) error {
	target := strings.TrimSpace(exePath)
	if target != "" {
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			return exec.Command("explorer.exe", "/select,"+filepath.Clean(target)).Start()
		}
	}
	dir := strings.TrimSpace(workDir)
	if dir == "" && target != "" {
		dir = filepath.Dir(target)
	}
	if dir == "" {
		return fmt.Errorf("未配置安装目录")
	}
	return exec.Command("explorer.exe", filepath.Clean(dir)).Start()
}
