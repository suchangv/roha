package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

type runningProc struct {
	kill func() error
}

type procManager struct {
	mu    sync.Mutex
	procs map[string]*runningProc
}

func newProcManager() *procManager {
	return &procManager{procs: make(map[string]*runningProc)}
}

func (m *procManager) set(id string, p *runningProc) {
	m.mu.Lock()
	m.procs[id] = p
	m.mu.Unlock()
}

func (m *procManager) get(id string) *runningProc {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.procs[id]
}

func (m *procManager) remove(id string) {
	m.mu.Lock()
	delete(m.procs, id)
	m.mu.Unlock()
}

// splitCommandArgs splits a Windows-style command-line argument string while respecting quotes.
func splitCommandArgs(s string) []string {
	var args []string
	var cur strings.Builder
	inQuote := false
	var quoteChar rune
	flush := func() {
		if cur.Len() > 0 {
			args = append(args, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case inQuote:
			if r == quoteChar {
				inQuote = false
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			inQuote = true
			quoteChar = r
		case r == ' ' || r == '\t' || r == '\n':
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return args
}

var exeSkipWords = []string{
	"unins", "crash", "redist", "setup", "install", "dxweb", "vcredist",
	"unitycrash", "report", "updater", "cef", "helper", "ue4prereq",
	"easyanticheat", "battleye", "vc_redist", "dotnet", "windowsdesktop-runtime",
	"benchmark", "config", "restarter", "supporttool", "driverversion", "layerschecker",
	"xlate", "bugreport", "minibrowser", "browser", "tinydl", "feedback", "repair",
	"tqm", "taslogin", "tensafe", "ace-", "crossproxy", "liveupdate", "卸载",
}

var dirSkipNames = map[string]bool{
	"_commonredist": true, "redist": true, "support": true, "engine": true,
	"crashpad": true, "logs": true, "cache": true, "dotnetcore": true,
	"tenprotect": true, "qbblink": true, "qbblinktrial": true,
}

// hostPath translates a Windows drive path (e.g. D:\Games\Foo) to WSL (/mnt/d/Games/Foo)
// when running inside Linux/WSL, and leaves it untouched on Windows.
func hostPath(p string) string {
	p = strings.TrimSpace(p)
	if runtime.GOOS == "windows" || len(p) < 2 || p[1] != ':' {
		return p
	}
	drive := strings.ToLower(p[:1])
	rest := strings.TrimLeft(p[2:], `\/`)
	rest = strings.ReplaceAll(rest, `\`, "/")
	return filepath.Join("/mnt", drive, rest)
}

// toWindowsDisplayPath turns a /mnt/x/... path back into X:\... when appropriate.
func toWindowsDisplayPath(p string) string {
	if runtime.GOOS == "windows" {
		return filepath.Clean(p)
	}
	if strings.HasPrefix(p, "/mnt/") && len(p) >= 6 && (len(p) == 6 || p[6] == '/') {
		drive := strings.ToUpper(p[5:6])
		rest := ""
		if len(p) > 7 {
			rest = strings.ReplaceAll(p[7:], "/", `\`)
		}
		if rest == "" {
			return drive + `:\`
		}
		return drive + `:\` + rest
	}
	return p
}

// detectMainExe searches a Windows game installation directory (up to depth 3)
// and returns the most likely main game executable.
func detectMainExe(dirPath string) string {
	dirPath = strings.TrimSpace(dirPath)
	if dirPath == "" {
		return ""
	}
	fsDir := hostPath(dirPath)
	st, err := os.Stat(fsDir)
	if err != nil {
		return ""
	}
	if !st.IsDir() {
		if strings.HasSuffix(strings.ToLower(dirPath), ".exe") {
			return dirPath
		}
		return ""
	}

	type cand struct {
		score float64
		path  string
	}
	var cands []cand
	baseName := strings.ToLower(filepath.Base(fsDir))

	_ = filepath.WalkDir(fsDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(fsDir, path)
		if rel == "." {
			return nil
		}
		depth := strings.Count(rel, string(os.PathSeparator))
		if d.IsDir() {
			if depth >= 3 || dirSkipNames[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		low := strings.ToLower(d.Name())
		if !strings.HasSuffix(low, ".exe") {
			return nil
		}
		for _, bad := range exeSkipWords {
			if strings.Contains(low, bad) {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		sizeMB := float64(info.Size()) / (1024 * 1024)
		score := sizeMB
		relLow := strings.ToLower(rel)
		if strings.Contains(low, "shipping") || strings.Contains(low, "dx12") || strings.Contains(low, "win64") {
			score += 35
		}
		if strings.Contains(relLow, "x64") || strings.Contains(relLow, "win64") || strings.Contains(relLow, "defed") {
			score += 18
		}
		if depth == 0 {
			score += 12
		}
		stem := strings.TrimSuffix(low, ".exe")
		if baseName != "" && (strings.Contains(stem, baseName) || strings.Contains(baseName, stem)) {
			score += 45
		}
		cands = append(cands, cand{score: score, path: toWindowsDisplayPath(path)})
		return nil
	})

	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	return cands[0].path
}

type scannedGame struct {
	Title   string `json:"title"`
	WorkDir string `json:"work_dir"`
	ExePath string `json:"exe_path"`
}

// scanGamesInDirectory inspects immediate subdirectories of rootDir and detects Windows games.
func scanGamesInDirectory(rootDir string) ([]scannedGame, error) {
	fsRoot := hostPath(rootDir)
	entries, err := os.ReadDir(fsRoot)
	if err != nil {
		return nil, err
	}
	var found []scannedGame
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(fsRoot, e.Name())
		exe := detectMainExe(sub)
		if exe == "" {
			continue
		}
		found = append(found, scannedGame{
			Title:   e.Name(),
			WorkDir: toWindowsDisplayPath(sub),
			ExePath: exe,
		})
	}
	return found, nil
}

// resolveLaunchTarget determines the executable path and working directory for a game.
func resolveLaunchTarget(g *game) (exePath, workDir string, err error) {
	exePath = strings.TrimSpace(g.cfg.ExePath)
	workDir = strings.TrimSpace(g.cfg.WorkDir)

	if exePath == "" && workDir != "" {
		if detected := detectMainExe(workDir); detected != "" {
			exePath = detected
		}
	}
	if exePath == "" {
		return "", "", errors.New("未找到可执行文件 (.exe)，请在游戏设置中指定路径")
	}

	// If ExePath points to a directory, try detecting inside it.
	if st, statErr := os.Stat(hostPath(exePath)); statErr == nil && st.IsDir() {
		if detected := detectMainExe(exePath); detected != "" {
			if workDir == "" {
				workDir = exePath
			}
			exePath = detected
		} else {
			return "", "", fmt.Errorf("目录内未检测到可启动的 .exe：%s", exePath)
		}
	}

	if workDir == "" {
		workDir = filepath.Dir(exePath)
	}
	return exePath, workDir, nil
}
