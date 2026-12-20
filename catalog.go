package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type categoryID string

const (
	catAll       categoryID = "all"
	catFavorites categoryID = "favorites"
)

type categoryDef struct {
	ID    categoryID `json:"id"`
	Label string     `json:"label"`
}

func defaultUserCategories() []categoryDef {
	return []categoryDef{
		{ID: "steam", Label: "Steam"},
		{ID: "wegame", Label: "WeGame"},
		{ID: "standalone", Label: "Standalone"},
	}
}

// gameRecord is the portable JSON representation stored directly inside data.json.
type gameRecord struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Category    categoryID `json:"category"`
	Platform    string     `json:"platform,omitempty"`
	Size        string     `json:"size,omitempty"`
	ExePath     string     `json:"exe_path"`
	WorkDir     string     `json:"work_dir"`
	LaunchArgs  string     `json:"launch_args,omitempty"`
	RunAsAdmin  bool       `json:"run_as_admin,omitempty"`
	CoverFile   string     `json:"cover_file"`
	Favorite    bool       `json:"favorite,omitempty"`
	PlaySeconds int64      `json:"play_seconds,omitempty"`
	LaunchCount int        `json:"launch_count,omitempty"`
	LastPlayed  string     `json:"last_played,omitempty"` // RFC3339
}

type game struct {
	id        string
	platform  string
	size      string
	running   bool
	startedAt time.Time
	cfg       gameRecord
}

func (g *game) displayTitle() string {
	if s := strings.TrimSpace(g.cfg.Title); s != "" {
		return s
	}
	return g.id
}

func (g *game) activeCover() string {
	return strings.TrimSpace(g.cfg.CoverFile)
}

func (g *game) activePath() string {
	if strings.TrimSpace(g.cfg.ExePath) != "" {
		return g.cfg.ExePath
	}
	return g.cfg.WorkDir
}

func (g *game) formatPlayTime(zh bool) string {
	sec := g.cfg.PlaySeconds
	if g.running && !g.startedAt.IsZero() {
		sec += int64(time.Since(g.startedAt).Seconds())
	}
	if sec < 60 {
		if sec == 0 {
			if zh {
				return "未游玩"
			}
			return "Not played"
		}
		if zh {
			return "< 1 分钟"
		}
		return "< 1 min"
	}
	mins := sec / 60
	if mins < 60 {
		if zh {
			return fmt.Sprintf("%d 分钟", mins)
		}
		return fmt.Sprintf("%d min", mins)
	}
	if zh {
		return fmt.Sprintf("%.1f 小时", float64(sec)/3600.0)
	}
	return fmt.Sprintf("%.1f hrs", float64(sec)/3600.0)
}

func (g *game) formatLastPlayed(zh bool) string {
	if g.running {
		if zh {
			return "正在运行"
		}
		return "Running"
	}
	if g.cfg.LastPlayed == "" {
		if zh {
			return "从未"
		}
		return "Never"
	}
	t, err := time.Parse(time.RFC3339, g.cfg.LastPlayed)
	if err != nil {
		return g.cfg.LastPlayed
	}
	now := time.Now()
	diff := now.Sub(t)
	if diff < 2*time.Minute {
		if zh {
			return "刚刚"
		}
		return "Just now"
	}
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		if zh {
			return t.Format("今天 15:04")
		}
		return t.Format("Today 15:04")
	}
	if t.Year() == now.Year() && t.YearDay() == now.YearDay()-1 {
		if zh {
			return t.Format("昨天 15:04")
		}
		return t.Format("Yesterday 15:04")
	}
	return t.Format("2006-01-02")
}

func (g *game) resetLaunchOptions() {
	g.cfg.LaunchArgs = ""
	g.cfg.RunAsAdmin = false
}

type persistedState struct {
	Dark             bool            `json:"dark"`
	Language         string          `json:"language,omitempty"`
	FullScreen       bool            `json:"fullscreen,omitempty"`
	ColumnMode       string          `json:"column_mode,omitempty"`
	FixedColumns     int             `json:"fixed_columns,omitempty"`
	BlurRadius       float64         `json:"blur_radius"`
	MinimizeOnLaunch bool            `json:"minimize_on_launch"`
	TrayEnabled      *bool           `json:"tray_enabled,omitempty"`
	SoundEnabled     *bool           `json:"sound_enabled,omitempty"`
	SoundVolume      float64         `json:"sound_volume,omitempty"`
	MCPEnabled       *bool           `json:"mcp_enabled,omitempty"`
	MCPPort          int             `json:"mcp_port,omitempty"`
	Categories       []categoryDef   `json:"categories"`
	Games            json.RawMessage `json:"games"`
}

type savedStateDisk struct {
	Dark             bool          `json:"dark"`
	Language         string        `json:"language,omitempty"`
	FullScreen       bool          `json:"fullscreen,omitempty"`
	ColumnMode       string        `json:"column_mode,omitempty"`
	FixedColumns     int           `json:"fixed_columns,omitempty"`
	BlurRadius       float64       `json:"blur_radius"`
	MinimizeOnLaunch bool          `json:"minimize_on_launch"`
	TrayEnabled      bool          `json:"tray_enabled"`
	SoundEnabled     bool          `json:"sound_enabled"`
	SoundVolume      float64       `json:"sound_volume"`
	MCPEnabled       bool          `json:"mcp_enabled"`
	MCPPort          int           `json:"mcp_port"`
	Categories       []categoryDef `json:"categories"`
	Games            []gameRecord  `json:"games"`
}

// dataDirOverride lets tests point portable storage at a temp directory.
var dataDirOverride string

// appDataDir returns the directory next to the roha executable (portable mode).
func appDataDir() string {
	if dataDirOverride != "" {
		return dataDirOverride
	}
	exe, err := os.Executable()
	if err == nil && exe != "" {
		if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			exe = resolved
		}
		dir := filepath.Dir(exe)
		tmp := filepath.Clean(os.TempDir())
		if !strings.HasPrefix(filepath.Clean(dir), tmp) && !strings.Contains(dir, "go-build") {
			return dir
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "."
}

func configFilePath() string {
	return filepath.Join(appDataDir(), "data.json")
}

func loadCatalog(loadDisk bool) ([]*game, []categoryDef, persistedState) {
	cats := defaultUserCategories()
	defaultTrue := true
	defaultTray := true
	defaultMCP := true
	ps := persistedState{
		Dark:             false,  // light mode default
		Language:         langEN, // English default
		ColumnMode:       columnModeDynamic,
		FixedColumns:     defaultFixedColumns,
		BlurRadius:       32,
		MinimizeOnLaunch: true,
		TrayEnabled:      &defaultTray,
		SoundEnabled:     &defaultTrue,
		SoundVolume:      0.78,
		MCPEnabled:       &defaultMCP,
		MCPPort:          24680,
		Categories:       cats,
	}
	if !loadDisk {
		return nil, cats, ps
	}

	p := configFilePath()
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, cats, ps
	}
	var loaded persistedState
	if err := json.Unmarshal(data, &loaded); err != nil {
		return nil, cats, ps
	}

	ps.Dark = loaded.Dark
	if strings.TrimSpace(loaded.Language) != "" {
		ps.Language = normalizeLanguage(loaded.Language)
	}
	ps.FullScreen = loaded.FullScreen
	if loaded.ColumnMode == columnModeFixed || loaded.ColumnMode == columnModeDynamic {
		ps.ColumnMode = loaded.ColumnMode
	}
	if loaded.FixedColumns >= minFixedColumns && loaded.FixedColumns <= maxFixedColumns {
		ps.FixedColumns = loaded.FixedColumns
	}
	if loaded.BlurRadius >= 8 && loaded.BlurRadius <= 64 {
		ps.BlurRadius = loaded.BlurRadius
	}
	ps.MinimizeOnLaunch = loaded.MinimizeOnLaunch
	if loaded.TrayEnabled != nil {
		v := *loaded.TrayEnabled
		ps.TrayEnabled = &v
	}
	if loaded.SoundEnabled != nil {
		v := *loaded.SoundEnabled
		ps.SoundEnabled = &v
	}
	if loaded.SoundVolume > 0 && loaded.SoundVolume <= 1 {
		ps.SoundVolume = loaded.SoundVolume
	}
	if loaded.MCPEnabled != nil {
		v := *loaded.MCPEnabled
		ps.MCPEnabled = &v
	}
	if loaded.MCPPort >= 1024 && loaded.MCPPort <= 65535 {
		ps.MCPPort = loaded.MCPPort
	}
	if len(loaded.Categories) > 0 {
		cats = loaded.Categories
	}

	records := decodeGamesField(loaded.Games)
	games := make([]*game, 0, len(records))
	for _, rec := range records {
		if rec.ID == "" {
			continue
		}
		if rec.Category == "" && len(cats) > 0 {
			rec.Category = cats[0].ID
		}
		games = append(games, &game{
			id:       rec.ID,
			platform: rec.Platform,
			size:     rec.Size,
			cfg:      rec,
		})
	}
	return games, cats, ps
}

// decodeGamesField supports both the clean array format ([]gameRecord) and legacy map format (map[id]gameRecord).
func decodeGamesField(raw json.RawMessage) []gameRecord {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []gameRecord
		if err := json.Unmarshal(raw, &list); err == nil {
			return list
		}
		return nil
	}
	if strings.HasPrefix(trimmed, "{") {
		var m map[string]gameRecord
		if err := json.Unmarshal(raw, &m); err == nil {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			out := make([]gameRecord, 0, len(keys))
			for _, k := range keys {
				rec := m[k]
				if rec.ID == "" {
					rec.ID = k
				}
				out = append(out, rec)
			}
			return out
		}
	}
	return nil
}

func saveState(a *app) {
	if a.ephemeral {
		return
	}
	p := configFilePath()
	if p == "" {
		return
	}
	recs := make([]gameRecord, 0, len(a.games))
	for _, g := range a.games {
		rec := g.cfg
		rec.ID = g.id
		if rec.Platform == "" {
			rec.Platform = g.platform
		}
		if rec.Size == "" {
			rec.Size = g.size
		}
		recs = append(recs, rec)
	}
	out := savedStateDisk{
		Dark:             a.dark,
		Language:         a.language,
		FullScreen:       a.fullscreen,
		ColumnMode:       a.columnMode,
		FixedColumns:     a.fixedColumns,
		BlurRadius:       a.blurRadius,
		MinimizeOnLaunch: a.minimizeOnLaunch,
		TrayEnabled:      a.trayEnabled,
		SoundEnabled:     a.soundEnabled,
		SoundVolume:      a.soundVolume,
		MCPEnabled:       a.mcpEnabled,
		MCPPort:          a.mcpPort,
		Categories:       a.categories,
		Games:            recs,
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(p, data, 0o644)
}

func makeCategoryID(name string, existing []categoryDef) categoryID {
	slug := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	base := b.String()
	if base == "" {
		base = "cat"
	}
	for n := 1; ; n++ {
		cand := categoryID(base)
		if n > 1 || cand == catAll || cand == catFavorites {
			cand = categoryID(fmt.Sprintf("%s-%d", base, n))
		}
		taken := false
		for _, c := range existing {
			if c.ID == cand {
				taken = true
				break
			}
		}
		if !taken {
			return cand
		}
	}
}
