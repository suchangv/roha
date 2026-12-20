package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// touchDragSlop matches standard mobile/MyGo touch slop (8 DIPs) so quick taps
	// register cleanly as clicks while finger drags smoothly scroll content.
	touchDragSlop = 8.0

	// touchClickSuppress guards against stray OnClick events right after releasing
	// a touch/mouse drag-scroll gesture.
	touchClickSuppress = 90 * time.Millisecond

	// touchFlingMinVel is the minimum release velocity (DIP/s) to trigger inertial fling.
	touchFlingMinVel = 140.0

	// drawerSwipeDismissDist is how far right a user drags a drawer before it dismisses.
	drawerSwipeDismissDist = 90.0
	drawerSwipeDismissVel  = 450.0
)

// dragScroller turns primary-button / touch-mouse drags on either a scroll container
// or its clickable children into smooth 1:1 scrolling with inertial fling.
// This ensures Moonlight streaming works smoothly in both Native Touch (WM_POINTER)
// and Mouse/Touchscreen Emulation (WM_LBUTTONDOWN + drag) modes.
type dragScroller struct {
	axisX         bool
	active        bool
	startWin      ui.Point
	lastWin       ui.Point
	lastTime      time.Time
	velX, velY    float32
	scrolling     bool
	suppressUntil time.Time
}

// handle processes a PointerEvent for el and scrolls sc when dragged past touchDragSlop.
func (d *dragScroller) handle(sc *ui.ScrollState, ev ui.PointerEvent) {
	if sc == nil || ev.Button != 0 {
		return
	}
	now := time.Now()
	switch ev.Kind {
	case ui.PointerPress:
		d.active = true
		d.startWin = ev.Window
		d.lastWin = ev.Window
		d.lastTime = now
		d.velX, d.velY = 0, 0
		d.scrolling = false
	case ui.PointerMove:
		if !d.active {
			return
		}
		dx := ev.Window.X - d.lastWin.X
		dy := ev.Window.Y - d.lastWin.Y
		dt := float32(now.Sub(d.lastTime).Seconds())
		if dt > 0.001 && dt < 0.25 {
			d.velX = d.velX*0.4 + (dx/dt)*0.6
			d.velY = d.velY*0.4 + (dy/dt)*0.6
		}
		d.lastWin = ev.Window
		d.lastTime = now

		totalX := ev.Window.X - d.startWin.X
		totalY := ev.Window.Y - d.startWin.Y
		if !d.scrolling {
			dist := float32(math.Hypot(float64(totalX), float64(totalY)))
			if dist >= touchDragSlop {
				if d.axisX && abs32(totalX) >= abs32(totalY)*0.75 {
					d.scrolling = true
				} else if !d.axisX && abs32(totalY) >= abs32(totalX)*0.75 {
					d.scrolling = true
				}
			}
		}
		if d.scrolling {
			curX, curY := ui.Untrack(sc.X), ui.Untrack(sc.Y)
			maxX, maxY := ui.Untrack(sc.MaxX), ui.Untrack(sc.MaxY)
			if d.axisX {
				sc.ScrollTo(clampFloat32(curX-dx, 0, maxX), curY)
			} else {
				sc.ScrollTo(curX, clampFloat32(curY-dy, 0, maxY))
			}
			d.suppressUntil = now.Add(touchClickSuppress)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !d.active {
			return
		}
		if d.scrolling {
			d.suppressUntil = now.Add(touchClickSuppress)
			if ev.Kind == ui.PointerRelease {
				curX, curY := ui.Untrack(sc.X), ui.Untrack(sc.Y)
				maxX, maxY := ui.Untrack(sc.MaxX), ui.Untrack(sc.MaxY)
				if d.axisX && abs32(d.velX) >= touchFlingMinVel {
					sc.ScrollTo(clampFloat32(curX-d.velX*0.22, 0, maxX), curY, ui.Smooth)
				} else if !d.axisX && abs32(d.velY) >= touchFlingMinVel {
					sc.ScrollTo(curX, clampFloat32(curY-d.velY*0.22, 0, maxY), ui.Smooth)
				}
			}
		}
		d.active = false
		d.scrolling = false
	}
}

// attach binds primary-button drag-to-scroll on el.
func (d *dragScroller) attach(sc *ui.ScrollState, el ui.Element) {
	el.OnPointer(func(ev ui.PointerEvent) {
		d.handle(sc, ev)
	})
}

// suppressClick reports whether a recent drag-scroll should suppress tap/click activation.
func (d *dragScroller) suppressClick() bool {
	return d.scrolling || time.Now().Before(d.suppressUntil)
}

// drawerSwipeState tracks a horizontal swipe-right gesture on side drawers to dismiss them.
type drawerSwipeState struct {
	active   bool
	startWin ui.Point
	lastWin  ui.Point
	lastTime time.Time
	velX     float32
	swiping  bool
	offsetX  *ui.Signal[float32]
}

func newDrawerSwipeState() *drawerSwipeState {
	return &drawerSwipeState{
		offsetX: ui.NewSignal(float32(0)),
	}
}

func (s *drawerSwipeState) reset() {
	s.active = false
	s.swiping = false
	s.velX = 0
	if s.offsetX != nil {
		s.offsetX.Set(0)
	}
}

// handle processes pointer events on the drawer root and calls onDismiss when swiped right.
func (s *drawerSwipeState) handle(ev ui.PointerEvent, onDismiss func()) {
	if ev.Button != 0 {
		return
	}
	now := time.Now()
	switch ev.Kind {
	case ui.PointerPress:
		s.active = true
		s.startWin = ev.Window
		s.lastWin = ev.Window
		s.lastTime = now
		s.velX = 0
		s.swiping = false
		s.offsetX.Set(0)
	case ui.PointerMove:
		if !s.active {
			return
		}
		dx := ev.Window.X - s.lastWin.X
		dt := float32(now.Sub(s.lastTime).Seconds())
		if dt > 0.001 && dt < 0.25 {
			s.velX = s.velX*0.4 + (dx/dt)*0.6
		}
		s.lastWin = ev.Window
		s.lastTime = now

		totalX := ev.Window.X - s.startWin.X
		totalY := ev.Window.Y - s.startWin.Y
		if !s.swiping && totalX >= touchDragSlop*1.5 && totalX > abs32(totalY)*1.3 {
			s.swiping = true
		}
		if s.swiping {
			s.offsetX.Set(max(float32(0), totalX))
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !s.active {
			return
		}
		shouldDismiss := ev.Kind == ui.PointerRelease && s.swiping &&
			(s.offsetX.Peek() >= drawerSwipeDismissDist || s.velX >= drawerSwipeDismissVel)
		s.reset()
		if shouldDismiss && onDismiss != nil {
			onDismiss()
		}
	}
}

func clampFloat32(v, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
