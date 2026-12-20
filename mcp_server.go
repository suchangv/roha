package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const mcpProtocolVersion = "2024-11-05"

type mcpServer struct {
	app *app

	mu       sync.Mutex
	srv      *http.Server
	ln       net.Listener
	addr     string
	running  bool
	lastErr  string
	sessions map[string]chan []byte
}

func newMCPServer(a *app) *mcpServer {
	return &mcpServer{
		app:      a,
		sessions: make(map[string]chan []byte),
	}
}

func (m *mcpServer) start(port int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}
	if port < 1024 || port > 65535 {
		port = 24680
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		m.lastErr = err.Error()
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", m.handleHealth)
	mux.HandleFunc("/mcp", m.handleMCP)
	mux.HandleFunc("/sse", m.handleSSE)
	mux.HandleFunc("/message", m.handleSSEMessage)

	srv := &http.Server{
		Handler:           withCORS(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	m.ln = ln
	m.srv = srv
	m.addr = ln.Addr().String()
	m.running = true
	m.lastErr = ""

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			m.mu.Lock()
			m.running = false
			m.lastErr = err.Error()
			m.mu.Unlock()
		}
	}()
	return nil
}

func (m *mcpServer) stop() {
	m.mu.Lock()
	srv := m.srv
	m.srv = nil
	m.ln = nil
	m.running = false
	for id, ch := range m.sessions {
		close(ch)
		delete(m.sessions, id)
	}
	m.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

func (m *mcpServer) status() (running bool, url, errText string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running && m.addr != "" {
		return true, "http://" + m.addr + "/mcp", ""
	}
	return false, "", m.lastErr
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Mcp-Session-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *mcpServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	running, url, _ := m.status()
	var snap map[string]any
	m.app.runOnUI(func() {
		snap = m.app.stateSnapshot()
	})
	snap["mcp_running"] = running
	snap["mcp_url"] = url
	writeJSON(w, http.StatusOK, snap)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (m *mcpServer) handleMCP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet:
		m.handleHealth(w, r)
		return
	case http.MethodPost:
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "invalid JSON: " + err.Error()},
		})
		return
	}

	resp, hasResp := m.dispatchRPC(req)
	if !hasResp {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (m *mcpServer) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	sessionID := fmt.Sprintf("s-%d", time.Now().UnixNano())
	ch := make(chan []byte, 32)
	m.mu.Lock()
	m.sessions[sessionID] = ch
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.sessions, sessionID)
		m.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	fmt.Fprintf(w, "event: endpoint\ndata: /message?sessionId=%s\n\n", sessionID)
	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", msg)
			flusher.Flush()
		}
	}
}

func (m *mcpServer) handleSSEMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sid := r.URL.Query().Get("sessionId")
	m.mu.Lock()
	ch := m.sessions[sid]
	m.mu.Unlock()
	if ch == nil {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resp, hasResp := m.dispatchRPC(req)
	if hasResp {
		if raw, err := json.Marshal(resp); err == nil {
			select {
			case ch <- raw:
			default:
			}
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

func (m *mcpServer) dispatchRPC(req rpcRequest) (rpcResponse, bool) {
	// Notifications have no ID and expect no JSON-RPC response body.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return rpcResponse{}, false
	}
	res := rpcResponse{JSONRPC: "2.0", ID: req.ID}

	switch req.Method {
	case "initialize":
		res.Result = map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"subscribe": false, "listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "roha",
				"version": "1.0.0",
			},
		}
	case "ping":
		res.Result = map[string]any{}
	case "tools/list":
		res.Result = map[string]any{"tools": mcpToolDefinitions()}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			res.Error = &rpcError{Code: -32602, Message: "invalid params: " + err.Error()}
			return res, true
		}
		out, isErr := m.callTool(params.Name, params.Arguments)
		raw, _ := json.MarshalIndent(out, "", "  ")
		res.Result = map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": string(raw)},
			},
			"isError": isErr,
		}
	case "resources/list":
		res.Result = map[string]any{
			"resources": []map[string]any{
				{"uri": "roha://state", "name": "Launcher State", "mimeType": "application/json"},
				{"uri": "roha://games", "name": "Games Catalog", "mimeType": "application/json"},
				{"uri": "roha://categories", "name": "Categories", "mimeType": "application/json"},
			},
		}
	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			res.Error = &rpcError{Code: -32602, Message: err.Error()}
			return res, true
		}
		var payload any
		m.app.runOnUI(func() {
			switch params.URI {
			case "roha://state":
				payload = m.app.stateSnapshot()
			case "roha://games":
				payload = m.app.gamesSnapshot("", false, "", false)
			case "roha://categories":
				payload = m.app.categoriesSnapshot()
			}
		})
		if payload == nil {
			res.Error = &rpcError{Code: -32602, Message: "unknown resource: " + params.URI}
			return res, true
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		res.Result = map[string]any{
			"contents": []map[string]any{
				{"uri": params.URI, "mimeType": "application/json", "text": string(raw)},
			},
		}
	default:
		res.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return res, true
}

func (m *mcpServer) callTool(name string, args map[string]any) (any, bool) {
	if args == nil {
		args = map[string]any{}
	}
	var (
		result any
		toolErr error
	)

	// Directory scanning does disk I/O outside UI lock first if requested.
	if name == "scan_directory" {
		dir := strArg(args, "path")
		if dir == "" {
			return map[string]any{"error": "path is required"}, true
		}
		found, err := scanGamesInDirectory(dir)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		autoAdd := boolArg(args, "import", false)
		cat := categoryID(strArg(args, "category"))
		if !autoAdd {
			return map[string]any{"scanned": len(found), "games": found}, false
		}
		var imported []map[string]any
		m.app.runOnUI(func() {
			if cat == "" {
				cat = m.app.defaultUserCat()
			}
			for _, item := range found {
				if m.app.hasGameWithPath(item.ExePath, item.WorkDir) {
					continue
				}
				g := m.app.createCustomGame(addGameDraft{
					title:      item.Title,
					category:   cat,
					exePath:    item.ExePath,
					workDir:    item.WorkDir,
				})
				imported = append(imported, m.app.gameSnapshot(g))
			}
		})
		return map[string]any{"scanned": len(found), "imported": len(imported), "games": imported}, false
	}

	m.app.runOnUI(func() {
		a := m.app
		switch name {
		case "get_state":
			result = a.stateSnapshot()

		case "list_games":
			cat := strArg(args, "category")
			favOnly := boolArg(args, "favorite_only", false)
			query := strArg(args, "query")
			runningOnly := boolArg(args, "running_only", false)
			result = map[string]any{"games": a.gamesSnapshot(cat, favOnly, query, runningOnly)}

		case "get_game":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			result = a.gameSnapshot(g)

		case "select_game":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			a.selectGame(g.id, true)
			result = a.gameSnapshot(g)

		case "launch_game":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			if err := a.launchGame(g); err != nil {
				toolErr = err
				return
			}
			result = map[string]any{"launched": true, "game": a.gameSnapshot(g)}

		case "stop_game":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			a.stopGame(g)
			result = map[string]any{"stopped": true, "game": a.gameSnapshot(g)}

		case "add_game":
			title := strings.TrimSpace(strArg(args, "title"))
			if title == "" {
				toolErr = fmt.Errorf("title is required")
				return
			}
			cat := categoryID(strArg(args, "category"))
			if cat == "" {
				cat = a.defaultUserCat()
			}
			g := a.createCustomGame(addGameDraft{
				title:      title,
				category:   cat,
				exePath:    strArg(args, "exe_path"),
				workDir:    strArg(args, "work_dir"),
				launchArgs: strArg(args, "launch_args"),
				coverPath:  strArg(args, "cover_file"),
				runAsAdmin: boolArg(args, "run_as_admin", false),
				favorite:   boolArg(args, "favorite", false),
			})
			result = a.gameSnapshot(g)

		case "update_game":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			if boolArg(args, "reset", false) {
				g.resetLaunchOptions()
				a.playSFX(sfxStop)
				saveState(a)
				result = a.gameSnapshot(g)
				return
			}
			if v, ok := hasStrArg(args, "title"); ok {
				g.cfg.Title = v
			}
			if v, ok := hasStrArg(args, "category"); ok && v != "" {
				g.cfg.Category = categoryID(v)
			}
			if v, ok := hasStrArg(args, "exe_path"); ok {
				g.cfg.ExePath = v
			}
			if v, ok := hasStrArg(args, "work_dir"); ok {
				g.cfg.WorkDir = v
			}
			if v, ok := hasStrArg(args, "launch_args"); ok {
				g.cfg.LaunchArgs = v
			}
			if v, ok := hasStrArg(args, "cover_file"); ok {
				if v != "" && !a.ephemeral {
					v = importCoverToLocal(g.id, v)
				}
				invalidateCover(g.cfg.CoverFile)
				g.cfg.CoverFile = v
				invalidateCover(v)
			}
			if v, ok := hasBoolArg(args, "run_as_admin"); ok {
				g.cfg.RunAsAdmin = v
			}
			if v, ok := hasBoolArg(args, "favorite"); ok {
				g.cfg.Favorite = v
			}
			a.playSFX(sfxActivate)
			saveState(a)
			result = a.gameSnapshot(g)

		case "delete_game":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			id := g.id
			title := g.displayTitle()
			a.deleteGame(g)
			result = map[string]any{"deleted": true, "id": id, "title": title}

		case "toggle_favorite":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			if v, ok := hasBoolArg(args, "favorite"); ok {
				g.cfg.Favorite = v
				saveState(a)
				a.playToggleSFX(v)
			} else {
				a.toggleFavorite(g)
			}
			result = a.gameSnapshot(g)

		case "open_game_folder":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			if err := a.openGameFolder(g); err != nil {
				toolErr = err
				return
			}
			result = map[string]any{"opened": true, "id": g.id, "path": g.activePath()}

		case "detect_game_exe":
			g := a.resolveGameByArg(args)
			if g == nil {
				toolErr = fmt.Errorf("game not found")
				return
			}
			exe := detectMainExe(g.cfg.WorkDir)
			if exe == "" {
				toolErr = fmt.Errorf("no executable detected in %s", g.cfg.WorkDir)
				return
			}
			g.cfg.ExePath = exe
			saveState(a)
			a.playSFX(sfxActivate)
			result = a.gameSnapshot(g)

		case "list_categories":
			result = map[string]any{"categories": a.categoriesSnapshot(), "active": a.category}

		case "select_category":
			cat := categoryID(strArg(args, "category"))
			if cat == "" {
				toolErr = fmt.Errorf("category is required")
				return
			}
			a.setCategory(cat)
			result = map[string]any{"active": a.category, "visible_games": len(a.visibleGames())}

		case "add_category":
			name := strArg(args, "name")
			if !a.addCategory(name) {
				toolErr = fmt.Errorf("failed to add category %q", name)
				return
			}
			result = map[string]any{"categories": a.categoriesSnapshot()}

		case "rename_category":
			id := categoryID(strArg(args, "id"))
			newName := strArg(args, "name")
			if !a.renameCategory(id, newName) {
				toolErr = fmt.Errorf("failed to rename category %q", id)
				return
			}
			result = map[string]any{"categories": a.categoriesSnapshot()}

		case "move_category":
			id := categoryID(strArg(args, "id"))
			delta := intArg(args, "delta", 0)
			idx := -1
			for i, c := range a.categories {
				if c.ID == id {
					idx = i
					break
				}
			}
			if idx < 0 {
				toolErr = fmt.Errorf("category %q not found", id)
				return
			}
			a.moveCategory(idx, delta)
			result = map[string]any{"categories": a.categoriesSnapshot()}

		case "delete_category":
			id := categoryID(strArg(args, "id"))
			before := len(a.categories)
			a.deleteCategory(id)
			if len(a.categories) == before {
				toolErr = fmt.Errorf("could not delete category %q", id)
				return
			}
			result = map[string]any{"categories": a.categoriesSnapshot()}

		case "set_search":
			a.search = strArg(args, "query")
			a.lastSearch = a.search
			a.playSFX(sfxTick)
			result = map[string]any{"query": a.search, "visible_games": len(a.visibleGames())}

		case "get_settings":
			result = a.settingsSnapshot()

		case "update_settings":
			if v, ok := hasBoolArg(args, "dark"); ok && a.dark != v {
				a.dark = v
				a.playToggleSFX(v)
			}
			if v, ok := hasBoolArg(args, "fullscreen"); ok && a.fullscreen != v {
				a.setFullScreen(v)
			}
			if v, ok := hasStrArg(args, "column_mode"); ok {
				mode := strings.ToLower(strings.TrimSpace(v))
				if mode == columnModeDynamic || mode == columnModeFixed {
					a.columnMode = mode
					a.effectiveCols = a.currentColumns()
				}
			}
			if v, ok := hasIntArg(args, "fixed_columns"); ok {
				a.fixedColumns = clampInt(v, minFixedColumns, maxFixedColumns)
				a.effectiveCols = a.currentColumns()
			}
			if v, ok := hasFloatArg(args, "blur_radius"); ok {
				if v < 10 {
					v = 10
				}
				if v > 56 {
					v = 56
				}
				a.blurRadius = v
			}
			if v, ok := hasBoolArg(args, "sound_enabled"); ok {
				a.soundEnabled = v
				a.sfx.setEnabled(v)
			}
			if v, ok := hasFloatArg(args, "sound_volume"); ok {
				if v < 0.1 {
					v = 0.1
				}
				if v > 1.0 {
					v = 1.0
				}
				a.soundVolume = v
				a.sfx.setVolume(v)
			}
			if v, ok := hasBoolArg(args, "minimize_on_launch"); ok {
				a.minimizeOnLaunch = v
			}
			if v, ok := hasBoolArg(args, "tray_enabled"); ok && a.trayEnabled != v {
				a.setTrayEnabled(v)
			}
			if v, ok := hasStrArg(args, "language"); ok {
				a.setLanguage(v)
			}
			saveState(a)
			result = a.settingsSnapshot()

		case "set_drawer":
			mode := strings.ToLower(strings.TrimSpace(strArg(args, "drawer")))
			switch mode {
			case "", "none", "close":
				a.closeOverlay()
			case "game_settings":
				a.overlay = overlayGameSettings
				a.drawerFocusIdx = 0
				a.confirmDelete = false
				a.playSFX(sfxOpen)
			case "app_settings", "settings":
				a.overlay = overlayAppSettings
				a.drawerFocusIdx = 0
				a.playSFX(sfxOpen)
			case "add_game":
				a.openAddGame()
			case "categories":
				a.openCategories()
			default:
				toolErr = fmt.Errorf("unknown drawer: %s", mode)
				return
			}
			result = map[string]any{"drawer": a.drawerName()}

		case "navigate":
			act := parseNavAction(strArg(args, "action"))
			if act == actNone {
				toolErr = fmt.Errorf("unknown action: %s", strArg(args, "action"))
				return
			}
			a.handleAction(act)
			result = a.stateSnapshot()

		case "window_control":
			op := strings.ToLower(strings.TrimSpace(strArg(args, "action")))
			switch op {
			case "minimize":
				a.playSFX(sfxTickDown)
				if a.win != nil {
					a.win.Minimize()
				}
			case "maximize":
				a.playSFX(sfxTick)
				a.maximized = true
				if a.win != nil {
					a.win.Maximize()
				}
			case "unmaximize", "restore":
				a.playSFX(sfxTick)
				a.maximized = false
				if a.win != nil {
					a.win.Unmaximize()
					a.win.Restore()
				}
			case "toggle_maximize":
				a.toggleMaximizeWindow()
			case "fullscreen":
				a.setFullScreen(true)
			case "exit_fullscreen":
				a.setFullScreen(false)
			case "toggle_fullscreen":
				a.toggleFullScreen()
			case "focus":
				if a.win != nil {
					a.win.Focus()
				}
			case "show":
				a.showMainWindow()
			case "hide":
				if a.win != nil {
					a.win.Hide()
				}
			case "close":
				a.playSFX(sfxClose)
				if a.win != nil {
					go func() {
						time.Sleep(100 * time.Millisecond)
						a.win.Close()
					}()
				}
			case "quit":
				a.playSFX(sfxClose)
				go func() {
					time.Sleep(100 * time.Millisecond)
					mygo.App.Quit()
				}()
			default:
				toolErr = fmt.Errorf("unknown window action: %s", op)
				return
			}
			result = map[string]any{"ok": true, "action": op, "maximized": a.maximized, "fullscreen": a.fullscreen}

		case "play_sound":
			k := parseSFXKind(strArg(args, "sound"))
			a.playSFX(k)
			result = map[string]any{"played": strArg(args, "sound")}

		default:
			toolErr = fmt.Errorf("unknown tool: %s", name)
		}
	})

	if toolErr != nil {
		return map[string]any{"error": toolErr.Error()}, true
	}
	return result, false
}

func (a *app) resolveGameByArg(args map[string]any) *game {
	id := strings.TrimSpace(strArg(args, "id"))
	title := strings.TrimSpace(strArg(args, "title"))
	if id != "" {
		for _, g := range a.games {
			if g.id == id {
				return g
			}
		}
		return nil
	}
	if title != "" {
		low := strings.ToLower(title)
		for _, g := range a.games {
			if strings.ToLower(g.displayTitle()) == low {
				return g
			}
		}
		for _, g := range a.games {
			if strings.Contains(strings.ToLower(g.displayTitle()), low) {
				return g
			}
		}
		return nil
	}
	sel, _ := a.selectedGame(a.visibleGames())
	return sel
}

func (a *app) hasGameWithPath(exePath, workDir string) bool {
	e := strings.ToLower(strings.TrimSpace(exePath))
	w := strings.ToLower(strings.TrimSpace(workDir))
	for _, g := range a.games {
		if e != "" && strings.ToLower(strings.TrimSpace(g.cfg.ExePath)) == e {
			return true
		}
		if w != "" && strings.ToLower(strings.TrimSpace(g.cfg.WorkDir)) == w {
			return true
		}
	}
	return false
}

func (a *app) drawerName() string {
	switch a.overlay {
	case overlayGameSettings:
		return "game_settings"
	case overlayAppSettings:
		return "app_settings"
	case overlayAddGame:
		return "add_game"
	case overlayCategories:
		return "categories"
	default:
		return "none"
	}
}

func (a *app) gameSnapshot(g *game) map[string]any {
	return map[string]any{
		"id":           g.id,
		"title":        g.displayTitle(),
		"category":     g.cfg.Category,
		"category_lbl": a.categoryLabel(g.cfg.Category),
		"platform":     g.platform,
		"size":         g.size,
		"exe_path":     g.cfg.ExePath,
		"work_dir":     g.cfg.WorkDir,
		"launch_args":  g.cfg.LaunchArgs,
		"run_as_admin": g.cfg.RunAsAdmin,
		"cover_file":   g.activeCover(),
		"favorite":     g.cfg.Favorite,
		"running":      g.running,
		"play_seconds": g.cfg.PlaySeconds,
		"play_time":    g.formatPlayTime(a.language == langZH),
		"launch_count": g.cfg.LaunchCount,
		"last_played":  g.cfg.LastPlayed,
	}
}

func (a *app) gamesSnapshot(cat string, favOnly bool, query string, runningOnly bool) []map[string]any {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]map[string]any, 0, len(a.games))
	for _, g := range a.games {
		if cat != "" && cat != string(catAll) {
			if cat == string(catFavorites) {
				if !g.cfg.Favorite {
					continue
				}
			} else if string(g.cfg.Category) != cat {
				continue
			}
		}
		if favOnly && !g.cfg.Favorite {
			continue
		}
		if runningOnly && !g.running {
			continue
		}
		if q != "" {
			hay := strings.ToLower(g.displayTitle() + " " + g.cfg.ExePath + " " + g.cfg.WorkDir)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, a.gameSnapshot(g))
	}
	return out
}

func (a *app) categoriesSnapshot() []map[string]any {
	cats := a.navCategories()
	out := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		out = append(out, map[string]any{
			"id":      c.ID,
			"label":   c.Label,
			"count":   a.categoryCount(c.ID),
			"builtin": c.ID == catAll || c.ID == catFavorites,
		})
	}
	return out
}

func (a *app) settingsSnapshot() map[string]any {
	mcpRunning, mcpURL, mcpErr := false, "", ""
	if a.mcp != nil {
		mcpRunning, mcpURL, mcpErr = a.mcp.status()
	}
	return map[string]any{
		"dark":               a.dark,
		"fullscreen":         a.fullscreen,
		"column_mode":        a.columnMode,
		"fixed_columns":      a.fixedColumns,
		"effective_columns":  a.currentColumns(),
		"blur_radius":        a.blurRadius,
		"sound_enabled":      a.soundEnabled,
		"sound_volume":       a.soundVolume,
		"minimize_on_launch": a.minimizeOnLaunch,
		"tray_enabled":       a.trayEnabled,
		"language":           a.language,
		"mcp_enabled":        a.mcpEnabled,
		"mcp_port":           a.mcpPort,
		"mcp_running":        mcpRunning,
		"mcp_url":            mcpURL,
		"mcp_error":          mcpErr,
	}
}

func (a *app) stateSnapshot() map[string]any {
	list := a.visibleGames()
	sel, idx := a.selectedGame(list)
	var selSnap any
	if sel != nil {
		selSnap = a.gameSnapshot(sel)
	}
	runningCount := 0
	for _, g := range a.games {
		if g.running {
			runningCount++
		}
	}
	return map[string]any{
		"selected_game":  selSnap,
		"selected_index": idx,
		"visible_count":  len(list),
		"total_games":    len(a.games),
		"running_games":  runningCount,
		"active_cat":     a.category,
		"search":         a.search,
		"drawer":         a.drawerName(),
		"connected_pad":  a.connectedPad,
		"maximized":      a.maximized,
		"fullscreen":     a.fullscreen,
		"settings":       a.settingsSnapshot(),
	}
}

func parseNavAction(s string) navAction {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "up":
		return actUp
	case "down":
		return actDown
	case "left":
		return actLeft
	case "right":
		return actRight
	case "confirm", "a", "enter":
		return actConfirm
	case "back", "b", "esc":
		return actBack
	case "game_settings", "x":
		return actGameSettings
	case "favorite", "y":
		return actFavorite
	case "prev_cat", "lb":
		return actPrevCat
	case "next_cat", "rb":
		return actNextCat
	case "app_settings", "menu", "start":
		return actAppSettings
	default:
		return actNone
	}
}

func parseSFXKind(s string) sfxKind {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "move":
		return sfxMove
	case "bump":
		return sfxBump
	case "tab":
		return sfxTab
	case "open":
		return sfxOpen
	case "close":
		return sfxClose
	case "toggle_on":
		return sfxToggleOn
	case "toggle_off":
		return sfxToggleOff
	case "tick_down":
		return sfxTickDown
	case "launch":
		return sfxLaunch
	case "stop":
		return sfxStop
	case "activate":
		return sfxActivate
	default:
		return sfxTick
	}
}

func mcpToolDefinitions() []map[string]any {
	obj := func(props map[string]any, req ...string) map[string]any {
		s := map[string]any{"type": "object", "properties": props}
		if len(req) > 0 {
			s["required"] = req
		}
		return s
	}
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	boo := func(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }
	num := func(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
	integer := func(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }

	gameTarget := map[string]any{
		"id":    str("Game ID (omit to target currently selected game)"),
		"title": str("Game title or subtitle (partial match supported)"),
	}

	return []map[string]any{
		{"name": "get_state", "description": "Get full live launcher state including selected game, category, search, drawer, and settings.", "inputSchema": obj(map[string]any{})},
		{"name": "list_games", "description": "List games in the library with optional filters.", "inputSchema": obj(map[string]any{
			"category":      str("Filter by category ID (all, favorites, steam, wegame, standalone, or custom ID)"),
			"favorite_only": boo("Only return favorited games"),
			"running_only":  boo("Only return currently running games"),
			"query":         str("Search substring matched against title, subtitle, or path"),
		})},
		{"name": "get_game", "description": "Get complete details and settings of a game (defaults to selected game).", "inputSchema": obj(gameTarget)},
		{"name": "select_game", "description": "Select a game in the UI with spring animation, blurred cover backdrop, and Steam sound.", "inputSchema": obj(gameTarget)},
		{"name": "launch_game", "description": "Launch a Windows native game executable and track play time.", "inputSchema": obj(gameTarget)},
		{"name": "stop_game", "description": "Terminate a currently running game process.", "inputSchema": obj(gameTarget)},
		{"name": "add_game", "description": "Add a new Windows native game to the library.", "inputSchema": obj(map[string]any{
			"title":        str("Game display title"),
			"category":     str("Category ID"),
			"exe_path":     str("Full path to game .exe"),
			"work_dir":     str("Game installation/working directory"),
			"launch_args":  str("Command-line arguments passed on launch"),
			"cover_file":   str("Path to a 2:3 vertical cover image"),
			"run_as_admin": boo("Launch elevated via UAC"),
			"favorite":     boo("Mark as favorite"),
		}, "title")},
		{"name": "update_game", "description": "Update per-game settings or reset them to defaults.", "inputSchema": obj(map[string]any{
			"id":           str("Game ID (defaults to selected game)"),
			"title":        str("New display title"),
			"category":     str("New category ID"),
			"exe_path":     str("Executable .exe path"),
			"work_dir":     str("Working directory"),
			"launch_args":  str("Launch arguments"),
			"cover_file":   str("Local cover image path"),
			"run_as_admin": boo("Run elevated as administrator"),
			"favorite":     boo("Favorite flag"),
			"reset":        boo("Reset this game's settings back to defaults"),
		})},
		{"name": "delete_game", "description": "Remove a game from the library.", "inputSchema": obj(gameTarget)},
		{"name": "toggle_favorite", "description": "Toggle or explicitly set favorite state for a game.", "inputSchema": obj(map[string]any{
			"id":       str("Game ID (defaults to selected game)"),
			"title":    str("Game title"),
			"favorite": boo("Optional explicit favorite boolean"),
		})},
		{"name": "open_game_folder", "description": "Open the game's folder in Windows Explorer (selecting the executable if present).", "inputSchema": obj(gameTarget)},
		{"name": "detect_game_exe", "description": "Auto-detect the main Windows .exe inside a game's installation directory.", "inputSchema": obj(gameTarget)},
		{"name": "scan_directory", "description": "Scan a directory for installed Windows games and optionally import them.", "inputSchema": obj(map[string]any{
			"path":     str("Root folder path to scan, e.g. D:\\Games"),
			"import":   boo("If true, automatically add newly discovered games to library"),
			"category": str("Target category ID when importing"),
		}, "path")},
		{"name": "list_categories", "description": "List all categories with game counts.", "inputSchema": obj(map[string]any{})},
		{"name": "select_category", "description": "Switch active category filter in the UI.", "inputSchema": obj(map[string]any{"category": str("Category ID")}, "category")},
		{"name": "add_category", "description": "Create a new custom category.", "inputSchema": obj(map[string]any{"name": str("Category display name")}, "name")},
		{"name": "rename_category", "description": "Rename an existing user category.", "inputSchema": obj(map[string]any{"id": str("Category ID"), "name": str("New display name")}, "id", "name")},
		{"name": "move_category", "description": "Reorder a user category by delta (-1 up, +1 down).", "inputSchema": obj(map[string]any{"id": str("Category ID"), "delta": integer("Offset, e.g. -1 or 1")}, "id", "delta")},
		{"name": "delete_category", "description": "Delete a user category (games are safely reassigned).", "inputSchema": obj(map[string]any{"id": str("Category ID")}, "id")},
		{"name": "set_search", "description": "Set or clear the live search filter.", "inputSchema": obj(map[string]any{"query": str("Search text; empty string clears search")})},
		{"name": "get_settings", "description": "Get global launcher settings and MCP status.", "inputSchema": obj(map[string]any{})},
		{"name": "update_settings", "description": "Update global launcher settings (theme, fullscreen, columns, blur, sound, minimize on launch).", "inputSchema": obj(map[string]any{
			"dark":               boo("Enable dark mode (false = light mode)"),
			"fullscreen":         boo("Enable fullscreen mode"),
			"column_mode":        str("Cover grid column mode: dynamic (default) or fixed"),
			"fixed_columns":      integer("Fixed column count when column_mode is fixed (2-8)"),
			"blur_radius":        num("Backdrop cover blur radius (10-56)"),
			"sound_enabled":      boo("Enable Steam UI sounds"),
			"sound_volume":       num("Sound volume (0.1-1.0)"),
			"minimize_on_launch": boo("Minimize launcher window when starting a game"),
			"tray_enabled":       boo("Keep launcher resident in system tray on window close"),
			"language":           str("UI language: 'en' (English, default) or 'zh' (Simplified Chinese)"),
		})},
		{"name": "set_drawer", "description": "Open or close a side drawer (none, game_settings, app_settings, add_game, categories).", "inputSchema": obj(map[string]any{"drawer": str("Drawer name")}, "drawer")},
		{"name": "navigate", "description": "Send a gamepad/keyboard navigation action (up, down, left, right, confirm, back, game_settings, favorite, prev_cat, next_cat, app_settings).", "inputSchema": obj(map[string]any{"action": str("Action name")}, "action")},
		{"name": "window_control", "description": "Control launcher window (minimize, maximize, unmaximize, toggle_maximize, fullscreen, exit_fullscreen, toggle_fullscreen, restore, show, hide, focus, close, quit).", "inputSchema": obj(map[string]any{"action": str("Window action")}, "action")},
		{"name": "play_sound", "description": "Play a Steam UI sound effect (move, bump, tab, open, close, toggle_on, toggle_off, tick, tick_down, launch, stop, activate).", "inputSchema": obj(map[string]any{"sound": str("Sound name")}, "sound")},
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func strArg(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return v
}

func hasStrArg(args map[string]any, key string) (string, bool) {
	v, ok := args[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func boolArg(args map[string]any, key string, def bool) bool {
	if v, ok := args[key].(bool); ok {
		return v
	}
	return def
}

func hasBoolArg(args map[string]any, key string) (bool, bool) {
	v, ok := args[key]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func hasFloatArg(args map[string]any, key string) (float64, bool) {
	v, ok := args[key]
	if !ok {
		return 0, false
	}
	f, ok := v.(float64)
	return f, ok
}

func intArg(args map[string]any, key string, def int) int {
	if f, ok := args[key].(float64); ok {
		return int(f)
	}
	return def
}

func hasIntArg(args map[string]any, key string) (int, bool) {
	v, ok := args[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	default:
		return 0, false
	}
}
