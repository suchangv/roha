package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type overlayMode int

const (
	overlayNone overlayMode = iota
	overlayGameSettings
	overlayAppSettings
	overlayAddGame
	overlayCategories
)

const (
	columnModeDynamic   = "dynamic"
	columnModeFixed     = "fixed"
	defaultFixedColumns = 4
	minFixedColumns     = 2
	maxFixedColumns     = 8
	minDynamicColumns   = 2
	maxDynamicColumns   = 10

	// Target poster card width in dynamic mode matches the original 4-column layout at 1360px
	// ((1360 - 324 preview - 56 padding - 3*18 gap) / 4 = 231.5 DIP).
	dynamicTargetCardW = 230.0
	gridCardGap        = 18.0
	gridHorizPadding   = 56.0
	previewPaneWidth   = 324.0
)

type appSettingRow int

const (
	setRowTheme appSettingRow = iota
	setRowLanguage
	setRowFullScreen
	setRowColumnMode
	setRowFixedColumns
	setRowBlurRadius
	setRowSoundEnabled
	setRowSoundVolume
	setRowMinimizeOnLaunch
	setRowTray
	setRowMCP
	setRowCategories
	setRowAddGame
)

type addGameDraft struct {
	title      string
	category   categoryID
	exePath    string
	workDir    string
	launchArgs string
	coverPath  string
	runAsAdmin bool
	favorite   bool
}

type app struct {
	ephemeral        bool   // true in tests: skip disk writes
	dark             bool   // defaults to false (light mode), toggled only inside Settings
	language         string // "en" (default) or "zh"
	fullscreen       bool   // persisted fullscreen mode toggle
	columnMode       string
	fixedColumns     int
	effectiveCols    int
	blurRadius       float64
	minimizeOnLaunch bool
	trayEnabled      bool
	soundEnabled     bool
	soundVolume      float64
	mcpEnabled       bool
	mcpPort          int

	sfx   *soundBank
	procs *procManager
	mcp   *mcpServer

	categories       []categoryDef
	category         categoryID
	search           string
	lastSearch       string
	games            []*game
	selectedID       string
	scrollToSelected bool
	selectionSeq     int

	overlay        overlayMode
	drawerFocusIdx int
	confirmDelete  bool
	draft          addGameDraft
	newCatName     string
	editingCatID   categoryID
	editingCatName string

	maximized    bool
	connectedPad string
	poller       *padPoller

	// Touch / Moonlight drag-to-scroll & gesture states
	gridScroll    *ui.ScrollState
	gridDrag      dragScroller
	previewScroll *ui.ScrollState
	previewDrag   dragScroller
	catScroll     *ui.ScrollState
	catDrag       dragScroller
	drawerScroll  *ui.ScrollState
	drawerDrag    dragScroller
	drawerSwipe   *drawerSwipeState

	toastMsg       string
	toastUntil     time.Time
	toastUntilNano atomic.Int64
	win            *mygo.Window
	tray           *mygo.Tray

	// MyGo 1.0 reactive signals synced with model state
	darkSig          *ui.Signal[bool]
	langSig          *ui.Signal[string]
	fullscreenSig    *ui.Signal[bool]
	maximizedSig     *ui.Signal[bool]
	columnModeSig    *ui.Signal[string]
	fixedColsSig     *ui.Signal[int]
	blurRadiusSig    *ui.Signal[float64]
	soundEnabledSig  *ui.Signal[bool]
	soundVolumeSig   *ui.Signal[float64]
	minimizeSig      *ui.Signal[bool]
	trayEnabledSig   *ui.Signal[bool]
	mcpEnabledSig    *ui.Signal[bool]
	categorySig      *ui.Signal[categoryID]
	searchSig        *ui.Signal[string]
	selectedIDSig    *ui.Signal[string]
	scrollSeqSig     *ui.Signal[int]
	overlaySig       *ui.Signal[overlayMode]
	drawerFocusSig   *ui.Signal[int]
	confirmDeleteSig *ui.Signal[bool]
	connectedPadSig  *ui.Signal[string]
	toastMsgSig      *ui.Signal[string]
	gamesRevSig      *ui.Signal[int]
	catsRevSig       *ui.Signal[int]
	editingCatIDSig  *ui.Signal[categoryID]
	editingCatNameS  *ui.Signal[string]
	newCatNameSig    *ui.Signal[string]

	// Add-game draft signals
	draftTitleSig   *ui.Signal[string]
	draftExeSig     *ui.Signal[string]
	draftWorkDirSig *ui.Signal[string]
	draftArgsSig    *ui.Signal[string]
	draftCoverSig   *ui.Signal[string]
	draftCatSig     *ui.Signal[categoryID]
	draftAdminSig   *ui.Signal[bool]
	draftFavSig     *ui.Signal[bool]
}

func newApp(loadDisk bool) *app {
	games, cats, ps := loadCatalog(loadDisk)
	sel := ""
	if len(games) > 0 {
		sel = games[0].id
	}
	soundOn := true
	if ps.SoundEnabled != nil {
		soundOn = *ps.SoundEnabled
	}
	soundVol := ps.SoundVolume
	if soundVol <= 0 || soundVol > 1 {
		soundVol = 0.78
	}
	trayOn := true
	if ps.TrayEnabled != nil {
		trayOn = *ps.TrayEnabled
	}
	mcpOn := true
	if ps.MCPEnabled != nil {
		mcpOn = *ps.MCPEnabled
	}
	mcpPort := ps.MCPPort
	if mcpPort < 1024 || mcpPort > 65535 {
		mcpPort = 24680
	}

	colMode := ps.ColumnMode
	if colMode != columnModeFixed && colMode != columnModeDynamic {
		colMode = columnModeDynamic
	}
	fixedCols := clampInt(ps.FixedColumns, minFixedColumns, maxFixedColumns)
	if ps.FixedColumns == 0 {
		fixedCols = defaultFixedColumns
	}

	lang := normalizeLanguage(ps.Language)
	a := &app{
		ephemeral:        !loadDisk,
		dark:             ps.Dark,
		language:         lang,
		fullscreen:       ps.FullScreen,
		columnMode:       colMode,
		fixedColumns:     fixedCols,
		effectiveCols:    fixedCols,
		blurRadius:       ps.BlurRadius,
		minimizeOnLaunch: ps.MinimizeOnLaunch,
		trayEnabled:      trayOn,
		soundEnabled:     soundOn,
		soundVolume:      soundVol,
		mcpEnabled:       mcpOn,
		mcpPort:          mcpPort,
		sfx:              newSoundBank(soundOn, soundVol),
		procs:            newProcManager(),
		categories:       cats,
		category:         catAll,
		games:            games,
		selectedID:       sel,
		poller:           newPadPoller(),
		gridScroll:       ui.NewScrollState(),
		previewScroll:    ui.NewScrollState(),
		catScroll:        ui.NewScrollState(),
		drawerScroll:     ui.NewScrollState(),
		catDrag:          dragScroller{axisX: true},
		drawerSwipe:      newDrawerSwipeState(),

		darkSig:          ui.NewSignal(ps.Dark),
		langSig:          ui.NewSignal(lang),
		fullscreenSig:    ui.NewSignal(ps.FullScreen),
		maximizedSig:     ui.NewSignal(false),
		columnModeSig:    ui.NewSignal(colMode),
		fixedColsSig:     ui.NewSignal(fixedCols),
		blurRadiusSig:    ui.NewSignal(ps.BlurRadius),
		soundEnabledSig:  ui.NewSignal(soundOn),
		soundVolumeSig:   ui.NewSignal(soundVol),
		minimizeSig:      ui.NewSignal(ps.MinimizeOnLaunch),
		trayEnabledSig:   ui.NewSignal(trayOn),
		mcpEnabledSig:    ui.NewSignal(mcpOn),
		categorySig:      ui.NewSignal(catAll),
		searchSig:        ui.NewSignal(""),
		selectedIDSig:    ui.NewSignal(sel),
		scrollSeqSig:     ui.NewSignal(0),
		overlaySig:       ui.NewSignal(overlayNone),
		drawerFocusSig:   ui.NewSignal(0),
		confirmDeleteSig: ui.NewSignal(false),
		connectedPadSig:  ui.NewSignal(""),
		toastMsgSig:      ui.NewSignal(""),
		gamesRevSig:      ui.NewSignal(0),
		catsRevSig:       ui.NewSignal(0),
		editingCatIDSig:  ui.NewSignal(categoryID("")),
		editingCatNameS:  ui.NewSignal(""),
		newCatNameSig:    ui.NewSignal(""),

		draftTitleSig:   ui.NewSignal(""),
		draftExeSig:     ui.NewSignal(""),
		draftWorkDirSig: ui.NewSignal(""),
		draftArgsSig:    ui.NewSignal(""),
		draftCoverSig:   ui.NewSignal(""),
		draftCatSig:     ui.NewSignal(categoryID("standalone")),
		draftAdminSig:   ui.NewSignal(false),
		draftFavSig:     ui.NewSignal(false),
	}
	a.mcp = newMCPServer(a)
	if loadDisk {
		if p := configFilePath(); p != "" {
			if _, err := os.Stat(p); err != nil {
				saveState(a)
			}
		}
	}
	return a
}

// syncUI pushes plain model fields into MyGo 1.0 signals so reactive views update.
// Unchanged signals are zero-cost no-ops.
func (a *app) syncUI() {
	a.darkSig.Set(a.dark)
	a.langSig.Set(a.language)
	a.fullscreenSig.Set(a.fullscreen)
	a.maximizedSig.Set(a.maximized)
	a.columnModeSig.Set(a.columnMode)
	a.fixedColsSig.Set(a.fixedColumns)
	a.blurRadiusSig.Set(a.blurRadius)
	a.soundEnabledSig.Set(a.soundEnabled)
	a.soundVolumeSig.Set(a.soundVolume)
	a.minimizeSig.Set(a.minimizeOnLaunch)
	a.trayEnabledSig.Set(a.trayEnabled)
	a.mcpEnabledSig.Set(a.mcpEnabled)
	a.categorySig.Set(a.category)
	a.searchSig.Set(a.search)
	a.selectedIDSig.Set(a.selectedID)
	a.overlaySig.Set(a.overlay)
	a.drawerFocusSig.Set(a.drawerFocusIdx)
	a.confirmDeleteSig.Set(a.confirmDelete)
	a.connectedPadSig.Set(a.connectedPad)
	a.toastMsgSig.Set(a.toastMsg)
	a.editingCatIDSig.Set(a.editingCatID)
	a.editingCatNameS.Set(a.editingCatName)
	a.newCatNameSig.Set(a.newCatName)
	if a.scrollToSelected {
		a.scrollToSelected = false
		a.scrollSeqSig.Set(a.scrollSeqSig.Peek() + 1)
	}
}

func (a *app) bumpGames() {
	a.gamesRevSig.Set(a.gamesRevSig.Peek() + 1)
}

func (a *app) bumpCats() {
	a.catsRevSig.Set(a.catsRevSig.Peek() + 1)
}

// runOnUI safely executes fn on the window's UI thread when a window is attached,
// or directly in headless/test environments, and syncs reactive signals.
func (a *app) runOnUI(fn func()) {
	if a.win != nil {
		done := make(chan struct{})
		a.win.Update(func() {
			defer close(done)
			fn()
			a.bumpGames()
			a.bumpCats()
			a.syncUI()
		})
		<-done
		return
	}
	fn()
	a.bumpGames()
	a.bumpCats()
	a.syncUI()
}

func (a *app) startMCP() {
	if !a.mcpEnabled || a.mcp == nil {
		return
	}
	if err := a.mcp.start(a.mcpPort); err != nil {
		log.Printf("roha: mcp server failed on port %d: %v", a.mcpPort, err)
	}
}

func (a *app) setMCPEnabled(on bool) {
	a.mcpEnabled = on
	if a.mcp != nil {
		if on {
			if err := a.mcp.start(a.mcpPort); err != nil {
				a.notify(a.trNow("MCP failed to start: ", "MCP 启动失败：") + err.Error())
			} else {
				a.notify(fmt.Sprintf(a.trNow("MCP server enabled (127.0.0.1:%d)", "MCP 服务已开启 (127.0.0.1:%d)"), a.mcpPort))
			}
		} else {
			a.mcp.stop()
			a.notify(a.trNow("MCP server disabled", "MCP 服务已关闭"))
		}
	}
	saveState(a)
	a.syncUI()
}

func (a *app) playSFX(kind sfxKind) {
	if a.sfx != nil {
		a.sfx.play(kind)
	}
}

func (a *app) playToggleSFX(on bool) {
	if on {
		a.playSFX(sfxToggleOn)
	} else {
		a.playSFX(sfxToggleOff)
	}
}

func (a *app) notify(msg string) {
	a.toastMsg = msg
	a.toastUntil = time.Now().Add(2500 * time.Millisecond)
	a.toastUntilNano.Store(a.toastUntil.UnixNano())
	a.toastMsgSig.Set(msg)
}

func (a *app) navCategories() []categoryDef {
	out := make([]categoryDef, 0, len(a.categories)+2)
	out = append(out,
		categoryDef{ID: catAll, Label: a.trNow("All", "全部")},
		categoryDef{ID: catFavorites, Label: a.trNow("Favorites", "收藏")},
	)
	out = append(out, a.categories...)
	return out
}

func (a *app) categoryLabel(id categoryID) string {
	switch id {
	case catAll:
		return a.trNow("All", "全部")
	case catFavorites:
		return a.trNow("Favorites", "收藏")
	}
	for _, c := range a.categories {
		if c.ID == id {
			return c.Label
		}
	}
	return a.trNow("Uncategorized", "未分类")
}

func (a *app) defaultUserCat() categoryID {
	if len(a.categories) > 0 {
		return a.categories[0].ID
	}
	return "standalone"
}

func (a *app) visibleGames() []*game {
	q := strings.ToLower(strings.TrimSpace(a.search))
	out := make([]*game, 0, len(a.games))
	for _, g := range a.games {
		switch a.category {
		case catAll:
		case catFavorites:
			if !g.cfg.Favorite {
				continue
			}
		default:
			if g.cfg.Category != a.category {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(g.displayTitle() + " " + g.platform + " " + g.cfg.ExePath + " " + g.cfg.WorkDir)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, g)
	}
	return out
}

func (a *app) categoryCount(cat categoryID) int {
	n := 0
	for _, g := range a.games {
		switch cat {
		case catAll:
			n++
		case catFavorites:
			if g.cfg.Favorite {
				n++
			}
		default:
			if g.cfg.Category == cat {
				n++
			}
		}
	}
	return n
}

func (a *app) selectedGame(list []*game) (*game, int) {
	for i, g := range list {
		if g.id == a.selectedID {
			return g, i
		}
	}
	if len(list) > 0 {
		return list[0], 0
	}
	for _, g := range a.games {
		if g.id == a.selectedID {
			return g, -1
		}
	}
	if len(a.games) > 0 {
		return a.games[0], -1
	}
	return nil, -1
}

func (a *app) selectGame(id string, scroll bool) {
	if a.selectedID != id {
		a.selectedID = id
		a.selectionSeq++
		a.confirmDelete = false
		a.playSFX(sfxMove)
	} else {
		a.playSFX(sfxTick)
	}
	if scroll {
		a.scrollToSelected = true
	}
	a.syncUI()
}

func (a *app) setCategory(cat categoryID) {
	if a.category == cat {
		a.playSFX(sfxTick)
		return
	}
	a.category = cat
	a.playSFX(sfxTab)
	list := a.visibleGames()
	if len(list) > 0 {
		found := false
		for _, g := range list {
			if g.id == a.selectedID {
				found = true
				break
			}
		}
		if !found {
			a.selectedID = list[0].id
			a.selectionSeq++
			a.scrollToSelected = true
		}
	}
	a.syncUI()
}

func (a *app) stepCategory(delta int) {
	cats := a.navCategories()
	if len(cats) == 0 {
		return
	}
	idx := 0
	for i, c := range cats {
		if c.ID == a.category {
			idx = i
			break
		}
	}
	next := (idx + delta + len(cats)) % len(cats)
	a.setCategory(cats[next].ID)
}

func (a *app) launchGame(g *game) error {
	if g == nil {
		a.playSFX(sfxBump)
		return fmt.Errorf("未选中游戏")
	}
	if g.running {
		return nil
	}

	onExit := func() {
		a.runOnUI(func() {
			a.finishGameSession(g)
		})
	}

	proc, err := launchGameProcess(g, onExit)
	if err != nil {
		a.playSFX(sfxBump)
		a.notify(err.Error())
		return err
	}

	a.procs.set(g.id, proc)
	g.running = true
	g.startedAt = time.Now()
	g.cfg.LaunchCount++
	g.cfg.LastPlayed = g.startedAt.Format(time.RFC3339)
	saveState(a)
	a.bumpGames()

	a.playSFX(sfxLaunch)
	a.notify(fmt.Sprintf(a.trNow("Launched %s", "已启动 %s"), g.displayTitle()))
	if a.minimizeOnLaunch && a.win != nil {
		a.win.Minimize()
	}
	a.syncUI()
	return nil
}

func (a *app) finishGameSession(g *game) {
	if !g.running {
		return
	}
	a.procs.remove(g.id)
	g.running = false
	if !g.startedAt.IsZero() {
		elapsed := int64(time.Since(g.startedAt).Seconds())
		if elapsed > 0 {
			g.cfg.PlaySeconds += elapsed
		}
		g.startedAt = time.Time{}
	}
	g.cfg.LastPlayed = time.Now().Format(time.RFC3339)
	saveState(a)
	a.bumpGames()
	a.notify(fmt.Sprintf(a.trNow("%s exited", "%s 已退出"), g.displayTitle()))
	if a.minimizeOnLaunch && a.win != nil {
		a.win.Restore()
	}
	a.syncUI()
}

func (a *app) stopGame(g *game) {
	if g == nil || !g.running {
		a.playSFX(sfxBump)
		return
	}
	if proc := a.procs.get(g.id); proc != nil {
		_ = proc.kill()
	}
	a.procs.remove(g.id)
	g.running = false
	if !g.startedAt.IsZero() {
		elapsed := int64(time.Since(g.startedAt).Seconds())
		if elapsed > 0 {
			g.cfg.PlaySeconds += elapsed
		}
		g.startedAt = time.Time{}
	}
	g.cfg.LastPlayed = time.Now().Format(time.RFC3339)
	saveState(a)
	a.bumpGames()
	a.playSFX(sfxStop)
	a.notify(fmt.Sprintf(a.trNow("Stopped %s", "已停止 %s"), g.displayTitle()))
	a.syncUI()
}

func (a *app) toggleLaunch(g *game) {
	if g == nil {
		a.playSFX(sfxBump)
		return
	}
	if g.running {
		a.stopGame(g)
	} else {
		_ = a.launchGame(g)
	}
}

func (a *app) openGameFolder(g *game) error {
	if g == nil {
		return fmt.Errorf("未选中游戏")
	}
	if err := openFolderNative(g.cfg.ExePath, g.cfg.WorkDir); err != nil {
		a.playSFX(sfxBump)
		a.notify(a.trNow("Failed to open folder: ", "打开目录失败：") + err.Error())
		return err
	}
	a.playSFX(sfxActivate)
	a.notify(a.trNow("Opened folder in file manager", "已在文件管理器中打开目录"))
	return nil
}

func (a *app) toggleFavorite(g *game) {
	if g == nil {
		a.playSFX(sfxBump)
		return
	}
	g.cfg.Favorite = !g.cfg.Favorite
	saveState(a)
	a.bumpGames()
	a.playToggleSFX(g.cfg.Favorite)
	if g.cfg.Favorite {
		a.notify(fmt.Sprintf(a.trNow("Added %s to Favorites", "已收藏 %s"), g.displayTitle()))
	} else {
		a.notify(fmt.Sprintf(a.trNow("Removed %s from Favorites", "已取消收藏 %s"), g.displayTitle()))
	}
	a.syncUI()
}

func (a *app) closeOverlay() {
	if a.overlay != overlayNone {
		a.overlay = overlayNone
		a.confirmDelete = false
		a.editingCatID = ""
		a.drawerSwipe.reset()
		a.drawerScroll.ScrollTo(0, 0)
		a.playSFX(sfxClose)
		a.syncUI()
	}
}

func (a *app) openGameSettings() {
	if a.overlay == overlayGameSettings {
		a.closeOverlay()
		return
	}
	a.overlay = overlayGameSettings
	a.drawerFocusIdx = 0
	a.confirmDelete = false
	a.drawerSwipe.reset()
	a.drawerScroll.ScrollTo(0, 0)
	a.playSFX(sfxOpen)
	a.syncUI()
}

func (a *app) openAppSettings() {
	if a.overlay == overlayAppSettings {
		a.closeOverlay()
		return
	}
	a.overlay = overlayAppSettings
	a.drawerFocusIdx = 0
	a.drawerSwipe.reset()
	a.drawerScroll.ScrollTo(0, 0)
	a.playSFX(sfxOpen)
	a.syncUI()
}

func (a *app) openAddGame() {
	if a.overlay == overlayAddGame {
		a.closeOverlay()
		return
	}
	defaultCat := a.defaultUserCat()
	if a.category != catAll && a.category != catFavorites {
		defaultCat = a.category
	}
	a.draft = addGameDraft{
		category: defaultCat,
	}
	a.syncDraftSignals()
	a.overlay = overlayAddGame
	a.drawerFocusIdx = 0
	a.drawerSwipe.reset()
	a.drawerScroll.ScrollTo(0, 0)
	a.playSFX(sfxOpen)
	a.syncUI()
}

func (a *app) syncDraftSignals() {
	a.draftTitleSig.Set(a.draft.title)
	a.draftExeSig.Set(a.draft.exePath)
	a.draftWorkDirSig.Set(a.draft.workDir)
	a.draftArgsSig.Set(a.draft.launchArgs)
	a.draftCoverSig.Set(a.draft.coverPath)
	a.draftCatSig.Set(a.draft.category)
	a.draftAdminSig.Set(a.draft.runAsAdmin)
	a.draftFavSig.Set(a.draft.favorite)
}

func (a *app) openCategories() {
	if a.overlay == overlayCategories {
		a.closeOverlay()
		return
	}
	a.overlay = overlayCategories
	a.drawerFocusIdx = 0
	a.editingCatID = ""
	a.editingCatName = ""
	a.newCatName = ""
	a.drawerSwipe.reset()
	a.drawerScroll.ScrollTo(0, 0)
	a.playSFX(sfxOpen)
	a.syncUI()
}

func (a *app) createCustomGame(d addGameDraft) *game {
	title := strings.TrimSpace(d.title)
	cat := d.category
	if cat == "" {
		cat = a.defaultUserCat()
	}
	exe := strings.TrimSpace(d.exePath)
	workDir := strings.TrimSpace(d.workDir)
	if workDir == "" && exe != "" {
		workDir = filepath.Dir(exe)
	}
	if exe == "" && workDir != "" {
		exe = detectMainExe(workDir)
	}
	id := fmt.Sprintf("game-%d", time.Now().UnixNano())
	coverRef := strings.TrimSpace(d.coverPath)
	if coverRef != "" && !a.ephemeral {
		coverRef = importCoverToLocal(id, coverRef)
	}
	g := &game{
		id:       id,
		platform: a.categoryLabel(cat),
		size:     "本地",
		cfg: gameRecord{
			ID:         id,
			Title:      title,
			Category:   cat,
			Platform:   a.categoryLabel(cat),
			Size:       "本地",
			ExePath:    exe,
			WorkDir:    workDir,
			LaunchArgs: strings.TrimSpace(d.launchArgs),
			RunAsAdmin: d.runAsAdmin,
			CoverFile:  coverRef,
			Favorite:   d.favorite,
		},
	}
	a.games = append([]*game{g}, a.games...)
	a.selectedID = g.id
	a.selectionSeq++
	a.scrollToSelected = true
	saveState(a)
	a.bumpGames()
	a.syncUI()
	return g
}

func (a *app) submitAddGame() bool {
	a.draft.title = a.draftTitleSig.Peek()
	a.draft.exePath = a.draftExeSig.Peek()
	a.draft.workDir = a.draftWorkDirSig.Peek()
	a.draft.launchArgs = a.draftArgsSig.Peek()
	a.draft.coverPath = a.draftCoverSig.Peek()
	a.draft.category = a.draftCatSig.Peek()
	a.draft.runAsAdmin = a.draftAdminSig.Peek()
	a.draft.favorite = a.draftFavSig.Peek()
	if strings.TrimSpace(a.draft.title) == "" {
		a.playSFX(sfxBump)
		a.notify(a.trNow("Please enter a game title", "请先填写游戏名称"))
		return false
	}
	g := a.createCustomGame(a.draft)
	a.overlay = overlayNone
	a.playSFX(sfxActivate)
	a.notify(fmt.Sprintf(a.trNow("Added game: %s", "已添加游戏：%s"), g.displayTitle()))
	a.syncUI()
	return true
}

func (a *app) deleteGame(g *game) {
	if g == nil {
		return
	}
	if g.running {
		a.stopGame(g)
	}
	idx := -1
	for i, item := range a.games {
		if item.id == g.id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	title := g.displayTitle()
	a.games = append(a.games[:idx], a.games[idx+1:]...)
	a.confirmDelete = false
	a.overlay = overlayNone

	list := a.visibleGames()
	if len(list) > 0 {
		nextIdx := idx
		if nextIdx >= len(list) {
			nextIdx = len(list) - 1
		}
		a.selectedID = list[nextIdx].id
	} else if len(a.games) > 0 {
		a.category = catAll
		a.selectedID = a.games[0].id
	} else {
		a.selectedID = ""
	}
	saveState(a)
	a.bumpGames()
	a.playSFX(sfxStop)
	a.notify(fmt.Sprintf(a.trNow("Removed %s from library", "已从游戏库移除 %s"), title))
	a.syncUI()
}

func (a *app) addCategory(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		a.playSFX(sfxBump)
		a.notify(a.trNow("Please enter a category name", "请输入分类名称"))
		return false
	}
	for _, c := range a.categories {
		if strings.EqualFold(c.Label, name) {
			a.playSFX(sfxBump)
			a.notify(a.trNow("Category name already exists", "该分类名称已存在"))
			return false
		}
	}
	id := makeCategoryID(name, a.categories)
	a.categories = append(a.categories, categoryDef{ID: id, Label: name})
	a.newCatName = ""
	saveState(a)
	a.bumpCats()
	a.playSFX(sfxActivate)
	a.notify(fmt.Sprintf(a.trNow("Created category \"%s\"", "已新建分类「%s」"), name))
	a.syncUI()
	return true
}

func (a *app) renameCategory(id categoryID, newName string) bool {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		a.playSFX(sfxBump)
		return false
	}
	for i := range a.categories {
		if a.categories[i].ID == id {
			a.categories[i].Label = newName
			a.editingCatID = ""
			a.editingCatName = ""
			saveState(a)
			a.bumpCats()
			a.playSFX(sfxActivate)
			a.notify(fmt.Sprintf(a.trNow("Renamed category to \"%s\"", "分类已重命名为「%s」"), newName))
			a.syncUI()
			return true
		}
	}
	return false
}

func (a *app) moveCategory(idx, delta int) {
	target := idx + delta
	if idx < 0 || idx >= len(a.categories) || target < 0 || target >= len(a.categories) {
		a.playSFX(sfxBump)
		return
	}
	a.categories[idx], a.categories[target] = a.categories[target], a.categories[idx]
	saveState(a)
	a.bumpCats()
	a.playSFX(sfxTick)
	a.syncUI()
}

func (a *app) deleteCategory(id categoryID) {
	if len(a.categories) <= 1 {
		a.playSFX(sfxBump)
		a.notify(a.trNow("At least one category must remain", "至少需要保留一个分类"))
		return
	}
	idx := -1
	label := ""
	for i, c := range a.categories {
		if c.ID == id {
			idx = i
			label = c.Label
			break
		}
	}
	if idx < 0 {
		return
	}
	a.categories = append(a.categories[:idx], a.categories[idx+1:]...)
	fallback := a.defaultUserCat()
	for _, g := range a.games {
		if g.cfg.Category == id {
			g.cfg.Category = fallback
		}
	}
	if a.category == id {
		a.category = catAll
	}
	if a.editingCatID == id {
		a.editingCatID = ""
	}
	saveState(a)
	a.bumpCats()
	a.bumpGames()
	a.playSFX(sfxStop)
	a.notify(fmt.Sprintf(a.trNow("Deleted category \"%s\"", "已删除分类「%s」"), label))
	a.syncUI()
}

func (a *app) pickFileAsync(title string, directory bool, filters []mygo.FileFilter, onPick func(path string)) {
	if a.win == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.win,
			Title:     title,
			Directory: directory,
			Filters:   filters,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.win.Update(func() {
			onPick(paths[0])
			a.playSFX(sfxActivate)
			a.bumpGames()
			a.syncUI()
		})
	}()
}

// handleAction dispatches both hardware gamepad input and keyboard navigation.
func (a *app) handleAction(act navAction) bool {
	if act == actNone {
		return false
	}

	switch a.overlay {
	case overlayGameSettings:
		return a.handleGameSettingsAction(act)
	case overlayAppSettings:
		return a.handleAppSettingsAction(act)
	case overlayAddGame, overlayCategories:
		if act == actBack {
			a.closeOverlay()
			return true
		}
		return false
	}

	list := a.visibleGames()
	sel, idx := a.selectedGame(list)

	switch act {
	case actLeft:
		if len(list) > 0 && idx > 0 {
			a.selectGame(list[idx-1].id, true)
		} else {
			a.playSFX(sfxBump)
		}
	case actRight:
		if len(list) > 0 && idx >= 0 && idx+1 < len(list) {
			a.selectGame(list[idx+1].id, true)
		} else {
			a.playSFX(sfxBump)
		}
	case actUp:
		cols := a.currentColumns()
		if len(list) > 0 && idx > 0 {
			next := idx - cols
			if next < 0 {
				next = 0
			}
			a.selectGame(list[next].id, true)
		} else {
			a.playSFX(sfxBump)
		}
	case actDown:
		cols := a.currentColumns()
		if len(list) > 0 && idx >= 0 && idx+1 < len(list) {
			next := idx + cols
			if next >= len(list) {
				next = len(list) - 1
			}
			a.selectGame(list[next].id, true)
		} else {
			a.playSFX(sfxBump)
		}
	case actPrevCat:
		a.stepCategory(-1)
	case actNextCat:
		a.stepCategory(1)
	case actConfirm:
		a.toggleLaunch(sel)
	case actGameSettings:
		if sel != nil {
			a.openGameSettings()
		} else {
			a.playSFX(sfxBump)
		}
	case actFavorite:
		a.toggleFavorite(sel)
	case actAppSettings:
		a.openAppSettings()
	case actBack:
		if a.search != "" {
			a.search = ""
			a.lastSearch = ""
			a.playSFX(sfxClose)
			a.syncUI()
		} else {
			a.playSFX(sfxBump)
		}
	default:
		return false
	}
	return true
}

func (a *app) handleGameSettingsAction(act navAction) bool {
	const itemCount = 5
	sel, _ := a.selectedGame(a.visibleGames())
	if sel == nil {
		a.closeOverlay()
		return true
	}

	switch act {
	case actBack, actGameSettings:
		a.closeOverlay()
	case actAppSettings:
		a.overlay = overlayAppSettings
		a.drawerFocusIdx = 0
		a.playSFX(sfxOpen)
		a.syncUI()
	case actUp:
		a.drawerFocusIdx = (a.drawerFocusIdx - 1 + itemCount) % itemCount
		a.confirmDelete = false
		a.playSFX(sfxTick)
		a.syncUI()
	case actDown:
		a.drawerFocusIdx = (a.drawerFocusIdx + 1) % itemCount
		a.confirmDelete = false
		a.playSFX(sfxTickDown)
		a.syncUI()
	case actLeft, actRight, actConfirm:
		dir := 1
		if act == actLeft {
			dir = -1
		}
		a.adjustGameSetting(sel, a.drawerFocusIdx, dir)
	default:
		return false
	}
	return true
}

func (a *app) adjustGameSetting(g *game, row, dir int) {
	switch row {
	case 0: // Category
		if len(a.categories) > 0 {
			idx := 0
			for i, c := range a.categories {
				if c.ID == g.cfg.Category {
					idx = i
					break
				}
			}
			next := (idx + dir + len(a.categories)) % len(a.categories)
			g.cfg.Category = a.categories[next].ID
			a.playSFX(sfxTab)
		}
	case 1: // Run as admin
		g.cfg.RunAsAdmin = !g.cfg.RunAsAdmin
		a.playToggleSFX(g.cfg.RunAsAdmin)
	case 2: // Favorite
		g.cfg.Favorite = !g.cfg.Favorite
		a.playToggleSFX(g.cfg.Favorite)
	case 3: // Reset launch options
		g.resetLaunchOptions()
		a.confirmDelete = false
		a.playSFX(sfxStop)
		a.notify(a.trNow("Launch options reset", "已重置启动参数与提权选项"))
	case 4: // Delete (2-step)
		if !a.confirmDelete {
			a.confirmDelete = true
			a.playSFX(sfxBump)
			a.notify(a.trNow("Press again to remove from library", "再次确认以从游戏库删除"))
			a.syncUI()
			return
		}
		a.deleteGame(g)
		return
	}
	saveState(a)
	a.bumpGames()
	a.syncUI()
}

func (a *app) computeColumns(winWidth float32, hasPreview bool) int {
	if a.columnMode == columnModeFixed {
		return clampInt(a.fixedColumns, minFixedColumns, maxFixedColumns)
	}
	if winWidth <= 0 {
		return defaultFixedColumns
	}
	avail := winWidth - gridHorizPadding
	if hasPreview {
		avail -= previewPaneWidth
	}
	if avail <= dynamicTargetCardW {
		return minDynamicColumns
	}
	cols := int(math.Round(float64(avail+gridCardGap) / float64(dynamicTargetCardW+gridCardGap)))
	return clampInt(cols, minDynamicColumns, maxDynamicColumns)
}

func (a *app) currentColumns() int {
	if a.columnMode == columnModeFixed {
		return clampInt(a.fixedColumns, minFixedColumns, maxFixedColumns)
	}
	if a.effectiveCols >= minDynamicColumns {
		return a.effectiveCols
	}
	return defaultFixedColumns
}

func (a *app) setColumnMode(mode string) {
	if mode != columnModeDynamic && mode != columnModeFixed {
		return
	}
	if a.columnMode == mode {
		return
	}
	a.columnMode = mode
	if mode == columnModeFixed {
		a.fixedColumns = clampInt(a.fixedColumns, minFixedColumns, maxFixedColumns)
		a.effectiveCols = a.fixedColumns
	}
	a.playToggleSFX(mode == columnModeFixed)
	saveState(a)
	a.syncUI()
}

func (a *app) adjustFixedColumns(delta int) {
	next := clampInt(a.fixedColumns+delta, minFixedColumns, maxFixedColumns)
	if next == a.fixedColumns {
		a.playSFX(sfxBump)
		return
	}
	a.fixedColumns = next
	if a.columnMode == columnModeFixed {
		a.effectiveCols = next
	}
	if delta < 0 {
		a.playSFX(sfxTickDown)
	} else {
		a.playSFX(sfxTick)
	}
	saveState(a)
	a.syncUI()
}

func (a *app) setLanguage(lang string) {
	norm := normalizeLanguage(lang)
	if a.language == norm {
		return
	}
	a.language = norm
	a.playToggleSFX(norm == langZH)
	a.refreshTray()
	a.bumpCats()
	if norm == langZH {
		a.notify("已切换为简体中文")
	} else {
		a.notify("Switched to English")
	}
	saveState(a)
	a.syncUI()
}

func (a *app) setFullScreen(on bool) {
	changed := a.fullscreen != on
	a.fullscreen = on
	if a.win != nil {
		a.win.SetFullScreen(on)
	}
	if changed {
		a.playToggleSFX(on)
		if on {
			a.notify(a.trNow("Fullscreen enabled (F11 to exit)", "已进入全屏模式 (F11 退出)"))
		} else {
			a.notify(a.trNow("Exited fullscreen", "已退出全屏模式"))
		}
		saveState(a)
	}
	a.syncUI()
}

func (a *app) toggleFullScreen() {
	a.setFullScreen(!a.fullscreen)
}

func (a *app) toggleMaximizeWindow() {
	a.playSFX(sfxTick)
	if a.win == nil {
		return
	}
	if a.fullscreen {
		a.setFullScreen(false)
		return
	}
	if a.maximized {
		a.maximized = false
		a.win.Unmaximize()
	} else {
		a.maximized = true
		a.win.Maximize()
	}
	a.syncUI()
}

func (a *app) appSettingsRows() []appSettingRow {
	rows := []appSettingRow{
		setRowTheme,
		setRowLanguage,
		setRowFullScreen,
		setRowColumnMode,
	}
	if a.columnMode == columnModeFixed {
		rows = append(rows, setRowFixedColumns)
	}
	rows = append(rows,
		setRowBlurRadius,
		setRowSoundEnabled,
		setRowSoundVolume,
		setRowMinimizeOnLaunch,
		setRowTray,
		setRowMCP,
		setRowCategories,
		setRowAddGame,
	)
	return rows
}

func (a *app) appSettingRowIndex(target appSettingRow) int {
	for i, r := range a.appSettingsRows() {
		if r == target {
			return i
		}
	}
	return -1
}

func (a *app) handleAppSettingsAction(act navAction) bool {
	rows := a.appSettingsRows()
	itemCount := len(rows)
	if a.drawerFocusIdx >= itemCount {
		a.drawerFocusIdx = itemCount - 1
	}
	switch act {
	case actBack, actAppSettings:
		a.closeOverlay()
	case actUp:
		a.drawerFocusIdx = (a.drawerFocusIdx - 1 + itemCount) % itemCount
		a.playSFX(sfxTick)
		a.syncUI()
	case actDown:
		a.drawerFocusIdx = (a.drawerFocusIdx + 1) % itemCount
		a.playSFX(sfxTickDown)
		a.syncUI()
	case actLeft, actRight, actConfirm:
		dir := 1
		if act == actLeft {
			dir = -1
		}
		switch rows[a.drawerFocusIdx] {
		case setRowTheme:
			a.dark = !a.dark
			a.playToggleSFX(a.dark)
		case setRowLanguage:
			if a.language == langEN {
				a.setLanguage(langZH)
			} else {
				a.setLanguage(langEN)
			}
			return true
		case setRowFullScreen:
			a.toggleFullScreen()
			return true
		case setRowColumnMode:
			if a.columnMode == columnModeDynamic {
				a.setColumnMode(columnModeFixed)
			} else {
				a.setColumnMode(columnModeDynamic)
			}
			return true
		case setRowFixedColumns:
			a.adjustFixedColumns(dir)
			return true
		case setRowBlurRadius:
			prev := a.blurRadius
			a.blurRadius += float64(dir) * 4
			if a.blurRadius < 10 {
				a.blurRadius = 10
			}
			if a.blurRadius > 56 {
				a.blurRadius = 56
			}
			if a.blurRadius == prev {
				a.playSFX(sfxBump)
			} else if dir < 0 {
				a.playSFX(sfxTickDown)
			} else {
				a.playSFX(sfxTick)
			}
		case setRowSoundEnabled:
			a.soundEnabled = !a.soundEnabled
			a.sfx.setEnabled(a.soundEnabled)
			if a.soundEnabled {
				a.playSFX(sfxToggleOn)
			}
		case setRowSoundVolume:
			prev := a.soundVolume
			a.soundVolume += float64(dir) * 0.1
			if a.soundVolume < 0.1 {
				a.soundVolume = 0.1
			}
			if a.soundVolume > 1.0 {
				a.soundVolume = 1.0
			}
			a.sfx.setVolume(a.soundVolume)
			if a.soundVolume == prev {
				a.playSFX(sfxBump)
			} else if dir < 0 {
				a.playSFX(sfxTickDown)
			} else {
				a.playSFX(sfxTick)
			}
		case setRowMinimizeOnLaunch:
			a.minimizeOnLaunch = !a.minimizeOnLaunch
			a.playToggleSFX(a.minimizeOnLaunch)
		case setRowTray:
			a.setTrayEnabled(!a.trayEnabled)
			return true
		case setRowMCP:
			a.setMCPEnabled(!a.mcpEnabled)
			a.playToggleSFX(a.mcpEnabled)
			return true
		case setRowCategories:
			a.openCategories()
			return true
		case setRowAddGame:
			a.openAddGame()
			return true
		}
		saveState(a)
		a.syncUI()
	default:
		return false
	}
	return true
}

func main() {
	// Soft-cap Go heap so transient image/JSON peaks return promptly to Windows,
	// unless the user explicitly configured GOMEMLIMIT.
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(96 << 20)
	}

	// Ensure a single instance runs so launching roha again wakes the tray-resident window.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	loadPreferredFont()
	a := newApp(true)
	a.startMCP()
	defer func() {
		uiLoopActive.Store(false)
		a.destroyTray()
		if a.mcp != nil {
			a.mcp.stop()
		}
	}()

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		if a.win != nil {
			a.win.Update(func() {
				a.showMainWindow()
			})
		}
	})

	mygo.App.WhenReady(func() {
		uiLoopActive.Store(true)
		// Note: VibrancyMica is intentionally omitted because the opaque coverBackdrop
		// fills the entire window; omitting Vibrancy avoids an unused DirectComposition
		// premultiplied swapchain + DWM Mica surface on Windows while keeping GPU D3D11 active.
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:             "Windows 游戏库",
			Width:             1360,
			Height:            850,
			MinWidth:          1040,
			MinHeight:         660,
			StateKey:          "main-v5",
			FullScreen:        a.fullscreen,
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			CornerRadius:      14,
			Content:           ui.View(a.view),
		})
		a.win = w
		a.maximized = w.IsMaximized()
		a.fullscreen = w.IsFullScreen()
		a.syncUI()
		a.applyTray()

		// Hide to system tray on window close when tray residency is enabled (unless app is quitting).
		w.OnClose(func(e *mygo.CloseEvent) {
			if a.trayEnabled && !e.Quitting {
				e.PreventDefault()
				w.Hide()
			}
		})

		w.OnMaximize(func() {
			w.Update(func() {
				a.maximized = true
				a.syncUI()
			})
		})
		w.OnUnmaximize(func() {
			w.Update(func() {
				a.maximized = false
				a.syncUI()
			})
		})
		w.OnEnterFullScreen(func() {
			w.Update(func() {
				if !a.fullscreen {
					a.fullscreen = true
					saveState(a)
				}
				a.syncUI()
			})
		})
		w.OnLeaveFullScreen(func() {
			w.Update(func() {
				if a.fullscreen {
					a.fullscreen = false
					saveState(a)
				}
				a.syncUI()
			})
		})
		// Return idle Go heap and trim Windows working set when hidden or minimized (e.g. on game launch).
		releaseIdleMem := func() {
			go func() {
				debug.FreeOSMemory()
				trimProcessWorkingSet()
			}()
		}
		w.OnHide(releaseIdleMem)
		w.OnMinimize(releaseIdleMem)

		// Adaptive gamepad + toast expiry poller:
		// 500ms when idle, 200ms while waiting for a toast to expire, 16ms (60Hz) when a gamepad is connected.
		go func() {
			const (
				idlePoll   = 500 * time.Millisecond
				toastPoll  = 200 * time.Millisecond
				activePoll = 16 * time.Millisecond
			)
			lastReportedPad := ""
			timer := time.NewTimer(idlePoll)
			defer timer.Stop()
			for now := range timer.C {
				if !uiLoopActive.Load() {
					return
				}
				acts, padName := a.poller.poll(now)
				deadline := a.toastUntilNano.Load()
				toastExpired := deadline > 0 && now.UnixNano() >= deadline
				needUpdate := len(acts) > 0 || padName != lastReportedPad || toastExpired
				if needUpdate {
					lastReportedPad = padName
					w.Update(func() {
						a.connectedPad = padName
						for _, act := range acts {
							a.handleAction(act)
						}
						if a.toastMsg != "" && !now.Before(a.toastUntil) {
							a.toastMsg = ""
							a.toastUntilNano.Store(0)
						}
						a.syncUI()
					})
				}
				switch {
				case padName != "":
					timer.Reset(activePoll)
				case a.toastUntilNano.Load() > 0:
					timer.Reset(toastPoll)
				default:
					timer.Reset(idlePoll)
				}
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
