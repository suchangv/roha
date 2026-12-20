package main

import (
	"time"

	"github.com/egoist/mygo/plugins/game/gamepad"
)

type navAction int

const (
	actNone navAction = iota
	actUp
	actDown
	actLeft
	actRight
	actConfirm      // A / Enter / Space
	actBack         // B / Escape
	actGameSettings // X
	actFavorite     // Y
	actPrevCat      // LB / Q
	actNextCat      // RB / E
	actAppSettings  // Start / Menu / Tab
)

type padPoller struct {
	lastState    map[*gamepad.Pad]gamepad.State
	lastDir      navAction
	dirNextAt    time.Time
	connectedPad string
}

func newPadPoller() *padPoller {
	return &padPoller{
		lastState: make(map[*gamepad.Pad]gamepad.State),
	}
}

// poll samples connected gamepads (XInput on Windows, evdev on Linux, GCController on macOS)
// and returns semantic navigation actions plus the connected controller name if any.
func (p *padPoller) poll(now time.Time) ([]navAction, string) {
	pads := gamepad.Pads()
	if len(pads) == 0 {
		if len(p.lastState) > 0 {
			clear(p.lastState)
		}
		p.lastDir = actNone
		p.connectedPad = ""
		return nil, ""
	}
	activeName := ""
	var actions []navAction

	seen := make(map[*gamepad.Pad]bool, len(pads))
	var heldDir navAction

	for _, pad := range pads {
		if !pad.Connected() {
			continue
		}
		seen[pad] = true
		if activeName == "" {
			activeName = pad.Name()
			if activeName == "" {
				activeName = "手柄已连接"
			}
		}

		cur := pad.State()
		prev := p.lastState[pad]
		p.lastState[pad] = cur

		// Face & shoulder buttons (edge-triggered)
		if cur.JustPressed(prev, gamepad.South) {
			actions = append(actions, actConfirm)
		}
		if cur.JustPressed(prev, gamepad.East) {
			actions = append(actions, actBack)
		}
		if cur.JustPressed(prev, gamepad.West) {
			actions = append(actions, actGameSettings)
		}
		if cur.JustPressed(prev, gamepad.North) {
			actions = append(actions, actFavorite)
		}
		if cur.JustPressed(prev, gamepad.LeftShoulder) {
			actions = append(actions, actPrevCat)
		}
		if cur.JustPressed(prev, gamepad.RightShoulder) {
			actions = append(actions, actNextCat)
		}
		if cur.JustPressed(prev, gamepad.Start) || cur.JustPressed(prev, gamepad.Back) {
			actions = append(actions, actAppSettings)
		}

		// D-Pad + Left Stick directional input with comfortable repeat cadence
		dir := readDirection(cur)
		if dir != actNone && heldDir == actNone {
			heldDir = dir
		}
	}

	// Clean up disconnected pads
	for pad := range p.lastState {
		if !seen[pad] {
			delete(p.lastState, pad)
		}
	}

	if heldDir == actNone {
		p.lastDir = actNone
	} else if heldDir != p.lastDir {
		p.lastDir = heldDir
		p.dirNextAt = now.Add(300 * time.Millisecond)
		actions = append(actions, heldDir)
	} else if !now.Before(p.dirNextAt) {
		p.dirNextAt = now.Add(125 * time.Millisecond)
		actions = append(actions, heldDir)
	}

	p.connectedPad = activeName
	return actions, activeName
}

func readDirection(s gamepad.State) navAction {
	if s.Pressed(gamepad.Up) {
		return actUp
	}
	if s.Pressed(gamepad.Down) {
		return actDown
	}
	if s.Pressed(gamepad.Left) {
		return actLeft
	}
	if s.Pressed(gamepad.Right) {
		return actRight
	}
	lx, ly := s.LeftStick()
	const threshold = 0.52
	if abs32(lx) > abs32(ly) {
		if lx <= -threshold {
			return actLeft
		}
		if lx >= threshold {
			return actRight
		}
	} else {
		if ly <= -threshold {
			return actUp
		}
		if ly >= threshold {
			return actDown
		}
	}
	return actNone
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
