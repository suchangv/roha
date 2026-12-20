package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func setupPortableTestApp(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	prev := dataDirOverride
	dataDirOverride = dir
	t.Cleanup(func() { dataDirOverride = prev })

	// Create a real cover PNG inside covers/ to verify external cover loading.
	covDir := filepath.Join(dir, "covers")
	if err := os.MkdirAll(covDir, 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 20, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.RGBA{40, 120, 220, 255})
		}
	}
	f, err := os.Create(filepath.Join(covDir, "game-01.png"))
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, img)
	f.Close()

	seed := savedStateDisk{
		Dark:             false,
		BlurRadius:       32,
		MinimizeOnLaunch: true,
		TrayEnabled:      true,
		SoundEnabled:     true,
		SoundVolume:      0.78,
		MCPEnabled:       true,
		MCPPort:          24680,
		Categories:       defaultUserCategories(),
		Games: []gameRecord{
			{
				ID:        "game-01",
				Title:     "巫师3：狂猎",
				Category:  "steam",
				Platform:  "Steam",
				Size:      "~70 GB",
				ExePath:   `C:\Games\Witcher3\witcher3.exe`,
				WorkDir:   `C:\Games\Witcher3`,
				CoverFile: "covers/game-01.png",
				Favorite:  true,
			},
			{
				ID:        "game-02",
				Title:     "赛博朋克 2077",
				Category:  "standalone",
				Platform:  "独立版",
				Size:      "~91 GB",
				ExePath:   `D:\Games\Cyberpunk 2077\Cyberpunk2077.exe`,
				WorkDir:   `D:\Games\Cyberpunk 2077`,
				CoverFile: "covers/game-01.png",
			},
		},
	}
	raw, _ := json.MarshalIndent(seed, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "data.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(true)
	a.sfx.muted = true
	return a
}

func TestSteamSoundsDecoded(t *testing.T) {
	bank := newSoundBank(true, 0.78)
	if len(bank.sounds) != 0 {
		t.Fatalf("expected lazy sound bank to decode 0 sounds at startup, got %d", len(bank.sounds))
	}
	for _, k := range []sfxKind{
		sfxMove, sfxBump, sfxTab, sfxOpen, sfxClose,
		sfxToggleOn, sfxToggleOff, sfxTick, sfxTickDown,
		sfxLaunch, sfxStop, sfxActivate,
	} {
		if bank.soundFor(k) == nil {
			t.Fatalf("expected Steam WAV decoded lazily for sfxKind %d", k)
		}
	}
}

func TestCoverDownscaleAndPreBlurredBackdrop(t *testing.T) {
	clearAllAssetCaches()
	t.Cleanup(clearAllAssetCaches)

	dir := t.TempDir()
	prev := dataDirOverride
	dataDirOverride = dir
	t.Cleanup(func() { dataDirOverride = prev })

	covDir := filepath.Join(dir, "covers")
	if err := os.MkdirAll(covDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Create an oversized 1200x800 image to verify downscaling and pre-blurred backdrop sizing.
	big := image.NewRGBA(image.Rect(0, 0, 1200, 800))
	for y := range 800 {
		for x := range 1200 {
			big.SetRGBA(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 180, 255})
		}
	}
	bigPath := filepath.Join(covDir, "huge.png")
	f, err := os.Create(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, big); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	src := coverImage("covers/huge.png")
	if src == nil {
		t.Fatalf("expected oversized cover to load")
	}
	w, h := ui.ImageSize(src)
	if w > coverMaxSide || h > coverMaxSide {
		t.Fatalf("expected downscaled cover <= %dpx, got %.0fx%.0f", coverMaxSide, w, h)
	}

	bg := backdropImage("covers/huge.png", 32)
	if bg == nil {
		t.Fatalf("expected pre-blurred backdrop to load")
	}
	bw, bh := ui.ImageSize(bg)
	if bw > backdropMaxSide || bh > backdropMaxSide {
		t.Fatalf("expected pre-blurred backdrop <= %dpx, got %.0fx%.0f", backdropMaxSide, bw, bh)
	}
	if bg2 := backdropImage("covers/huge.png", 32); bg2 != bg {
		t.Fatalf("expected cached pre-blurred backdrop hit")
	}
	if bg3 := backdropImage("covers/huge.png", 56); bg3 == nil || bg3 == bg {
		t.Fatalf("expected different blur radius to produce distinct cached backdrop")
	}

	invalidateCover("covers/huge.png")
	if bg4 := backdropImage("covers/huge.png", 32); bg4 == nil || bg4 == bg {
		t.Fatalf("expected invalidateCover to evict cached backdrop")
	}
}

func TestExternalDataAndCoverLoading(t *testing.T) {
	a := setupPortableTestApp(t)
	if a.dark {
		t.Fatalf("expected default light mode")
	}
	if !a.mcpEnabled {
		t.Fatalf("expected built-in MCP enabled by default")
	}
	if len(a.games) != 2 {
		t.Fatalf("expected 2 games loaded from portable data.json, got %d", len(a.games))
	}
	if a.games[0].cfg.CoverFile != "covers/game-01.png" {
		t.Fatalf("expected cover_file preserved in data.json")
	}
	if src := coverImage(a.games[0].activeCover()); src == nil {
		t.Fatalf("expected external cover file in covers/ to load")
	}

	tt := ui.NewTester(a.view, 1360, 850)
	for _, forbidden := range []string{"roha", "下载队列", "亮色", "暗色", "显示模式", "手柄映射", "跳过开场动画", "独立存档", "性能监测", "模拟器", "手柄就绪", "游戏主题鼠标指针"} {
		if tt.HasText(forbidden) {
			t.Fatalf("main view must not show %q", forbidden)
		}
	}
	if !tt.HasText("巫师3：狂猎") || !tt.HasText("赛博朋克 2077") {
		t.Fatalf("expected Chinese game titles from data.json")
	}
}

func TestMCPFullControl(t *testing.T) {
	a := setupPortableTestApp(t)
	if err := a.mcp.start(34680); err != nil {
		t.Fatalf("start mcp: %v", err)
	}
	defer a.mcp.stop()

	running, url, _ := a.mcp.status()
	if !running || url == "" {
		t.Fatalf("expected MCP running")
	}

	rpcCall := func(method string, params any) rpcResponse {
		t.Helper()
		payload := map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  method,
			"params":  params,
		}
		raw, _ := json.Marshal(payload)
		resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("POST %s: %v", method, err)
		}
		defer resp.Body.Close()
		var out rpcResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode %s: %v", method, err)
		}
		if out.Error != nil {
			t.Fatalf("rpc %s error: %+v", method, out.Error)
		}
		return out
	}

	rpcCall("initialize", map[string]any{"protocolVersion": mcpProtocolVersion})
	toolsResp := rpcCall("tools/list", nil)
	tools := toolsResp.Result.(map[string]any)["tools"].([]any)
	if len(tools) < 20 {
		t.Fatalf("expected >= 20 MCP tools, got %d", len(tools))
	}

	rpcCall("tools/call", map[string]any{
		"name":      "select_game",
		"arguments": map[string]any{"id": "game-02"},
	})
	if a.selectedID != "game-02" {
		t.Fatalf("expected select_game -> game-02, got %s", a.selectedID)
	}

	rpcCall("tools/call", map[string]any{
		"name":      "add_category",
		"arguments": map[string]any{"name": "RPG"},
	})
	newCatID := string(a.categories[len(a.categories)-1].ID)

	beforeGames := len(a.games)
	rpcCall("tools/call", map[string]any{
		"name": "add_game",
		"arguments": map[string]any{
			"title":       "艾尔登法环",
			"category":    newCatID,
			"exe_path":    `D:\Games\EldenRing\eldenring.exe`,
			"cover_file":  "covers/game-01.png",
			"launch_args": "-dx12",
			"favorite":    true,
		},
	})
	if len(a.games) != beforeGames+1 || a.games[0].displayTitle() != "艾尔登法环" {
		t.Fatalf("expected add_game to add 艾尔登法环")
	}
	newGameID := a.games[0].id

	rpcCall("tools/call", map[string]any{
		"name": "update_game",
		"arguments": map[string]any{
			"id":           newGameID,
			"run_as_admin": true,
			"launch_args":  "-dx12 -nologo",
		},
	})
	if !a.games[0].cfg.RunAsAdmin || a.games[0].cfg.LaunchArgs != "-dx12 -nologo" {
		t.Fatalf("expected update_game to persist")
	}

	rpcCall("tools/call", map[string]any{
		"name":      "update_settings",
		"arguments": map[string]any{"dark": true, "blur_radius": 28, "fullscreen": true, "tray_enabled": false, "language": "zh", "column_mode": "fixed", "fixed_columns": 6},
	})
	if !a.dark || a.blurRadius != 28 || !a.fullscreen || a.trayEnabled || a.language != langZH || a.columnMode != columnModeFixed || a.fixedColumns != 6 {
		t.Fatalf("expected update_settings to apply dark/blur/fullscreen/tray/language/columns")
	}

	rpcCall("tools/call", map[string]any{
		"name":      "window_control",
		"arguments": map[string]any{"action": "toggle_fullscreen"},
	})
	if a.fullscreen {
		t.Fatalf("expected window_control toggle_fullscreen to turn off fullscreen")
	}

	rpcCall("tools/call", map[string]any{
		"name":      "delete_game",
		"arguments": map[string]any{"id": newGameID},
	})
	if len(a.games) != beforeGames {
		t.Fatalf("expected delete_game to remove 艾尔登法环")
	}
	rpcCall("tools/call", map[string]any{
		"name":      "delete_category",
		"arguments": map[string]any{"id": newCatID},
	})

	rpcCall("resources/read", map[string]any{"uri": "roha://state"})
}

func TestSplitCommandArgs(t *testing.T) {
	got := splitCommandArgs(`-dx12 --profile "My Save" -fps`)
	want := []string{"-dx12", "--profile", "My Save", "-fps"}
	if len(got) != len(want) {
		t.Fatalf("got %q want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg %d: got %q want %q", i, got[i], want[i])
		}
	}
}

func TestFullScreenPersistenceAndTouchInteractions(t *testing.T) {
	a := setupPortableTestApp(t)
	// Add enough games to ensure the cover grid overflows vertically for touch drag-scroll testing.
	for i := 3; i <= 16; i++ {
		id := "game-extra-" + string(rune('a'+i-3))
		a.games = append(a.games, &game{
			id:       id,
			platform: "Steam",
			size:     "~20 GB",
			cfg: gameRecord{
				ID:        id,
				Title:     "测试游戏 " + id,
				Category:  "steam",
				ExePath:   `C:\Games\Test\game.exe`,
				WorkDir:   `C:\Games\Test`,
				CoverFile: "covers/game-01.png",
			},
		})
	}

	// 1. Verify fullscreen toggle persists to data.json and reloads cleanly.
	a.setFullScreen(true)
	if !a.fullscreen {
		t.Fatalf("expected fullscreen enabled")
	}
	reloaded := newApp(true)
	reloaded.sfx.muted = true
	if !reloaded.fullscreen {
		t.Fatalf("expected fullscreen=true to persist in data.json")
	}
	a.setFullScreen(false)

	// 2. Verify touch drag-to-scroll (Moonlight mouse-emulated touch drag) scrolls the grid without misfiring click.
	tt := ui.NewTester(a.view, 1360, 850)
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("unexpected static effects: %v", se)
	}
	if a.gridScroll.MaxY() <= 0 {
		t.Fatalf("expected scrollable grid with 16 games, got MaxY=%v", a.gridScroll.MaxY())
	}
	initialSel := a.selectedID
	// Drag upward over the second card area to scroll downward.
	tt.Press(ui.Point{X: 380, Y: 420}, 0)
	tt.MoveTo(ui.Point{X: 380, Y: 390})
	tt.MoveTo(ui.Point{X: 380, Y: 320})
	tt.MoveTo(ui.Point{X: 380, Y: 220})
	tt.Release(ui.Point{X: 380, Y: 220})
	if a.gridScroll.Y() <= 0 {
		t.Fatalf("expected touch drag on grid to scroll Y > 0, got %v", a.gridScroll.Y())
	}
	if a.selectedID != initialSel {
		t.Fatalf("expected drag-scroll to suppress accidental card click; selected changed from %s to %s", initialSel, a.selectedID)
	}

	// 3. Verify right-click / native touch long-press on a cover opens game settings drawer.
	a.gridScroll.ScrollTo(0, 0)
	tt.Frame()
	if err := tt.RightClick("赛博朋克 2077"); err != nil {
		t.Fatalf("right-click cover failed: %v", err)
	}
	if a.overlay != overlayGameSettings || a.selectedID != "game-02" {
		t.Fatalf("expected right-click/long-press to select game-02 and open game settings, got overlay=%v sel=%s", a.overlay, a.selectedID)
	}

	// 4. Verify bottom HUD touch button closes drawer.
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("click bottom HUD Back failed: %v", err)
	}
	if a.overlay != overlayNone {
		t.Fatalf("expected clicking bottom HUD 返回 to close drawer")
	}
}

func TestDynamicAndFixedGridColumns(t *testing.T) {
	a := setupPortableTestApp(t)
	if a.columnMode != columnModeDynamic {
		t.Fatalf("expected default columnMode=dynamic, got %q", a.columnMode)
	}
	if a.fixedColumns != defaultFixedColumns {
		t.Fatalf("expected default fixedColumns=%d, got %d", defaultFixedColumns, a.fixedColumns)
	}

	// Dynamic column count preserves current card width (~230px):
	// 1360px -> 4 cols, 1040px -> 3 cols, 1920px -> 6 cols, 2560px -> 9 cols.
	if got := a.computeColumns(1360, true); got != 4 {
		t.Fatalf("expected 4 dynamic cols at 1360px, got %d", got)
	}
	if got := a.computeColumns(1040, true); got != 3 {
		t.Fatalf("expected 3 dynamic cols at 1040px, got %d", got)
	}
	if got := a.computeColumns(1920, true); got != 6 {
		t.Fatalf("expected 6 dynamic cols at 1920px, got %d", got)
	}
	if got := a.computeColumns(2560, true); got != 9 {
		t.Fatalf("expected 9 dynamic cols at 2560px, got %d", got)
	}

	// Render at 1920x1080 in dynamic mode and verify actDown steps by 6 columns.
	for i := 3; i <= 10; i++ {
		id := "game-col-" + string(rune('a'+i-3))
		a.games = append(a.games, &game{
			id:  id,
			cfg: gameRecord{ID: id, Title: id, Category: "steam", CoverFile: "covers/game-01.png"},
		})
	}
	tt := ui.NewTester(a.view, 1920, 1080)
	if a.currentColumns() != 6 {
		t.Fatalf("expected 6 effective cols at 1920px viewport, got %d", a.currentColumns())
	}
	a.selectedID = a.games[0].id
	a.handleAction(actDown)
	if a.selectedID != a.games[6].id {
		t.Fatalf("expected actDown to step by 6 cols to %s, got %s", a.games[6].id, a.selectedID)
	}

	// Switch to fixed mode (5 cols), verify persistence and viewport invariance.
	a.setColumnMode(columnModeFixed)
	a.adjustFixedColumns(1) // 4 -> 5
	tt.Resize(1920, 1080)
	tt.Frame()
	if a.currentColumns() != 5 {
		t.Fatalf("expected fixed 5 cols at 1920px, got %d", a.currentColumns())
	}
	reloaded := newApp(true)
	reloaded.sfx.muted = true
	if reloaded.columnMode != columnModeFixed || reloaded.fixedColumns != 5 {
		t.Fatalf("expected fixed 5 cols persisted in data.json, got mode=%s cols=%d", reloaded.columnMode, reloaded.fixedColumns)
	}
}

func TestTrayResidencyDefaultAndPersistence(t *testing.T) {
	dir := t.TempDir()
	prev := dataDirOverride
	dataDirOverride = dir
	t.Cleanup(func() { dataDirOverride = prev })

	// Legacy data.json without tray_enabled field should default to enabled (true).
	legacy := `{"dark":false,"blur_radius":32,"minimize_on_launch":true,"sound_enabled":true,"sound_volume":0.78,"mcp_enabled":true,"mcp_port":24680,"categories":[{"id":"steam","label":"Steam"}],"games":[]}`
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(true)
	a.sfx.muted = true
	if !a.trayEnabled {
		t.Fatalf("expected trayEnabled to default to true when omitted from data.json")
	}

	// Disabling tray persists tray_enabled=false and reloads cleanly.
	a.setTrayEnabled(false)
	if a.trayEnabled {
		t.Fatalf("expected trayEnabled=false after setTrayEnabled(false)")
	}
	reloaded := newApp(true)
	reloaded.sfx.muted = true
	if reloaded.trayEnabled {
		t.Fatalf("expected tray_enabled=false to persist in data.json")
	}

	// Re-enabling tray persists tray_enabled=true.
	reloaded.setTrayEnabled(true)
	reloaded2 := newApp(true)
	reloaded2.sfx.muted = true
	if !reloaded2.trayEnabled {
		t.Fatalf("expected tray_enabled=true to persist in data.json")
	}
}

func TestBackdropCrossfadeTransition(t *testing.T) {
	a := setupPortableTestApp(t)

	// Create a distinct second cover PNG for game-02 so switching triggers a real backdrop crossfade.
	covDir := filepath.Join(dataDirOverride, "covers")
	img2 := image.NewRGBA(image.Rect(0, 0, 20, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 20; x++ {
			img2.Set(x, y, color.RGBA{220, 90, 60, 255})
		}
	}
	f, err := os.Create(filepath.Join(covDir, "game-02.png"))
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, img2)
	f.Close()

	a.games[1].cfg.CoverFile = "covers/game-02.png"
	a.bumpGames()
	a.syncUI()

	tt := ui.NewTester(a.view, 1360, 850)
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads on initial backdrop: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("unexpected static effects on initial backdrop: %v", se)
	}

	// Switch selection to game-02 and advance through mid-fade and completion.
	a.selectGame("game-02", false)
	tt.Advance(120 * time.Millisecond)
	tt.Advance(260 * time.Millisecond)

	// Transition to empty selection (nil backdrop source) and back.
	a.search = "no-such-game-xyz"
	a.syncUI()
	tt.Advance(150 * time.Millisecond)
	tt.Advance(250 * time.Millisecond)

	a.search = ""
	a.syncUI()
	tt.Advance(400 * time.Millisecond)

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads after backdrop crossfade: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("unexpected static effects after backdrop crossfade: %v", se)
	}
}

func TestCustomSwitchLightAndDarkRendering(t *testing.T) {
	a := setupPortableTestApp(t)
	tt := ui.NewTester(a.view, 1360, 850)

	// Open global settings drawer in light mode and toggle tray switch.
	a.openAppSettings()
	tt.Frame()
	a.setTrayEnabled(false)
	tt.Advance(80 * time.Millisecond)
	tt.Advance(120 * time.Millisecond)

	// Switch to dark mode and toggle switches ON to exercise dark-mode active state.
	a.dark = true
	a.syncUI()
	tt.Frame()
	a.setTrayEnabled(true)
	tt.Advance(80 * time.Millisecond)
	tt.Advance(120 * time.Millisecond)

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in custom switch: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("unexpected static effects in custom switch: %v", se)
	}
}

func TestLanguageSwitchDefaultAndPersistence(t *testing.T) {
	a := setupPortableTestApp(t)
	if a.language != langEN {
		t.Fatalf("expected default language %q, got %q", langEN, a.language)
	}

	tt := ui.NewTester(a.view, 1360, 850)
	if !tt.HasText("All") || !tt.HasText("Launch Game") {
		t.Fatalf("expected default English UI labels")
	}

	// Open settings and switch live to Simplified Chinese.
	a.openAppSettings()
	tt.Frame()
	if !tt.HasText("Global Settings") || !tt.HasText("Language") {
		t.Fatalf("expected English settings labels before switch")
	}

	a.setLanguage(langZH)
	tt.Frame()
	if !tt.HasText("全局设置") || !tt.HasText("界面语言") || !tt.HasText("全部") {
		t.Fatalf("expected live reactive switch to Simplified Chinese labels")
	}

	// Verify persistence in data.json.
	reloaded := newApp(true)
	reloaded.sfx.muted = true
	if reloaded.language != langZH {
		t.Fatalf("expected language=%q persisted in data.json, got %q", langZH, reloaded.language)
	}

	// Switch back to English and verify clean reactivity.
	a.setLanguage(langEN)
	tt.Frame()
	if !tt.HasText("Global Settings") || !tt.HasText("All") {
		t.Fatalf("expected live switch back to English")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads after language switch: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("unexpected static effects after language switch: %v", se)
	}
}
