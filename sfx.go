package main

import (
	"sync"

	"github.com/egoist/mygo/audio"
)

type sfxKind int

const (
	sfxMove sfxKind = iota
	sfxBump
	sfxTab
	sfxOpen
	sfxClose
	sfxToggleOn
	sfxToggleOff
	sfxTick
	sfxTickDown
	sfxLaunch
	sfxStop
	sfxActivate
)

var sfxFiles = map[sfxKind]string{
	sfxMove:      "assets/sounds/deck_ui_navigation.wav",
	sfxBump:      "assets/sounds/deck_ui_bumper_end_02.wav",
	sfxTab:       "assets/sounds/deck_ui_tab_transition_01.wav",
	sfxOpen:      "assets/sounds/deck_ui_side_menu_fly_in.wav",
	sfxClose:     "assets/sounds/deck_ui_side_menu_fly_out.wav",
	sfxToggleOn:  "assets/sounds/deck_ui_switch_toggle_on.wav",
	sfxToggleOff: "assets/sounds/deck_ui_switch_toggle_off.wav",
	sfxTick:      "assets/sounds/deck_ui_slider_up.wav",
	sfxTickDown:  "assets/sounds/deck_ui_slider_down.wav",
	sfxLaunch:    "assets/sounds/deck_ui_launch_game.wav",
	sfxStop:      "assets/sounds/deck_ui_hide_modal.wav",
	sfxActivate:  "assets/sounds/deck_ui_default_activation.wav",
}

type soundBank struct {
	mu      sync.Mutex
	enabled bool
	volume  float64
	muted   bool // true in headless tests
	sounds  map[sfxKind]*audio.Sound
	last    sfxKind
	count   int
}

// newSoundBank initializes a lightweight sound bank that decodes Steam WAV assets
// lazily on first playback instead of pinning ~4 MB of float32 PCM at startup.
func newSoundBank(enabled bool, volume float64) *soundBank {
	if volume <= 0 || volume > 1 {
		volume = 0.78
	}
	return &soundBank{
		enabled: enabled,
		volume:  volume,
		sounds:  make(map[sfxKind]*audio.Sound, len(sfxFiles)),
	}
}

func (b *soundBank) soundFor(kind sfxKind) *audio.Sound {
	b.mu.Lock()
	snd, ok := b.sounds[kind]
	b.mu.Unlock()
	if ok {
		return snd
	}

	path, exists := sfxFiles[kind]
	if !exists {
		return nil
	}
	data, err := assetFS.ReadFile(path)
	if err != nil {
		return nil
	}
	decoded, err := audio.DecodeSound(data)
	if err != nil {
		return nil
	}

	b.mu.Lock()
	if existing, exists := b.sounds[kind]; exists {
		b.mu.Unlock()
		return existing
	}
	b.sounds[kind] = decoded
	b.mu.Unlock()
	return decoded
}

func (b *soundBank) play(kind sfxKind) {
	if b == nil {
		return
	}
	b.mu.Lock()
	enabled := b.enabled
	vol := b.volume
	muted := b.muted
	if enabled {
		b.last = kind
		b.count++
	}
	b.mu.Unlock()

	if !enabled || muted {
		return
	}
	snd := b.soundFor(kind)
	if snd == nil {
		return
	}
	p := snd.NewPlayer()
	p.SetVolume(vol)
	p.Play()
}

func (b *soundBank) setEnabled(on bool) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.enabled = on
	b.mu.Unlock()
}

func (b *soundBank) setVolume(vol float64) {
	if b == nil {
		return
	}
	if vol < 0 {
		vol = 0
	}
	if vol > 1 {
		vol = 1
	}
	b.mu.Lock()
	b.volume = vol
	b.mu.Unlock()
}
