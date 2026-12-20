//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func launchGameProcess(g *game, onExit func()) (*runningProc, error) {
	exePath, workDir, err := resolveLaunchTarget(g)
	if err != nil {
		return nil, err
	}

	// If running inside WSL2 with a Windows .exe, launch via Windows interop cmd.exe!
	if isWindowsDrivePath(exePath) && fileExists("/mnt/c/Windows/System32/cmd.exe") {
		if _, err := os.Stat(hostPath(exePath)); err != nil {
			return nil, fmt.Errorf("找不到游戏程序：%s", exePath)
		}
		cmdArgs := []string{"/c", "start", "", "/D", workDir, exePath}
		cmdArgs = append(cmdArgs, splitCommandArgs(g.cfg.LaunchArgs)...)
		cmd := exec.Command("/mnt/c/Windows/System32/cmd.exe", cmdArgs...)
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("WSL 启动 Windows 游戏失败：%w", err)
		}
		go func() {
			_ = cmd.Wait()
			// cmd /c start returns immediately after spawning Windows process; keep running state until user stops or closes.
		}()
		return &runningProc{
			kill: func() error {
				base := filepath.Base(strings.ReplaceAll(exePath, `\`, "/"))
				if base != "" && fileExists("/mnt/c/Windows/System32/taskkill.exe") {
					_ = exec.Command("/mnt/c/Windows/System32/taskkill.exe", "/IM", base, "/F").Run()
				}
				if onExit != nil {
					onExit()
				}
				return nil
			},
		}, nil
	}

	if _, err := os.Stat(exePath); err != nil {
		return nil, fmt.Errorf("找不到可执行文件：%s", exePath)
	}
	cmd := exec.Command(exePath, splitCommandArgs(g.cfg.LaunchArgs)...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	if err := cmd.Start(); err != nil {
		return nil, err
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
	dir := strings.TrimSpace(workDir)
	if dir == "" && target != "" {
		dir = filepath.Dir(strings.ReplaceAll(target, `\`, "/"))
	}

	// WSL2 Windows Explorer interop
	if (isWindowsDrivePath(target) || isWindowsDrivePath(dir)) && fileExists("/mnt/c/Windows/explorer.exe") {
		if target != "" && isWindowsDrivePath(target) {
			if st, err := os.Stat(hostPath(target)); err == nil && !st.IsDir() {
				return exec.Command("/mnt/c/Windows/explorer.exe", "/select,"+target).Start()
			}
		}
		if dir != "" {
			return exec.Command("/mnt/c/Windows/explorer.exe", dir).Start()
		}
	}
	if dir == "" {
		return fmt.Errorf("未配置安装目录")
	}
	return exec.Command("xdg-open", hostPath(dir)).Start()
}

func isWindowsDrivePath(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z'))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
