package main

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Adaptive light/dark frosted-glass color tokens resolved automatically by ui.Themed.
var (
	colBgBase  = s.LightDark(s.RGB(238, 241, 247), s.RGB(10, 12, 18))
	colVeilTop = s.LightDark(s.RGBA(248, 250, 253, 0.44), s.RGBA(10, 13, 20, 0.38))
	colVeilMid = s.LightDark(s.RGBA(244, 246, 251, 0.60), s.RGBA(10, 13, 20, 0.58))
	colVeilBot = s.LightDark(s.RGBA(238, 241, 248, 0.78), s.RGBA(9, 11, 17, 0.78))

	colIslandTint = s.LightDark(s.RGBA(255, 255, 255, 0.62), s.RGBA(18, 22, 32, 0.64))
	colHudTint    = s.LightDark(s.RGBA(255, 255, 255, 0.66), s.RGBA(16, 20, 30, 0.68))
	colDrawerTint = s.LightDark(s.RGBA(252, 253, 255, 0.92), s.RGBA(16, 19, 28, 0.92))
	colCardTint   = s.LightDark(s.RGBA(255, 255, 255, 0.64), s.RGBA(22, 26, 36, 0.62))
	colChipBg     = s.LightDark(s.RGBA(18, 22, 34, 0.055), s.RGBA(255, 255, 255, 0.08))
	colChipHover  = s.LightDark(s.RGBA(18, 22, 34, 0.11), s.RGBA(255, 255, 255, 0.16))
	colChipActive = s.LightDark(s.RGB(18, 22, 32), s.RGB(244, 246, 250))
	colFocusRowBg = s.LightDark(s.RGBA(18, 22, 32, 0.085), s.RGBA(255, 255, 255, 0.12))
	colKeycapBg   = s.LightDark(s.RGBA(18, 22, 32, 0.10), s.RGBA(255, 255, 255, 0.15))
	colKeycapText = s.LightDark(s.RGB(24, 30, 44), s.RGB(242, 245, 250))

	colHairline     = s.LightDark(s.RGBA(18, 24, 40, 0.065), s.RGBA(255, 255, 255, 0.075))
	colHairlineHard = s.LightDark(s.RGBA(255, 255, 255, 0.78), s.RGBA(255, 255, 255, 0.20))
	colCoverShadow  = s.LightDark(s.RGBA(16, 22, 38, 0.24), s.RGBA(0, 0, 0, 0.54))
	colFocusShadow  = s.LightDark(s.RGBA(16, 22, 38, 0.38), s.RGBA(0, 0, 0, 0.74))
	colPanelShadow  = s.LightDark(s.RGBA(16, 22, 38, 0.16), s.RGBA(0, 0, 0, 0.48))

	colText      = s.LightDark(s.RGB(16, 20, 30), s.RGB(244, 246, 250))
	colTextMuted = s.LightDark(s.RGBA(24, 30, 44, 0.76), s.RGBA(226, 232, 242, 0.80))
	colTextSub   = s.LightDark(s.RGBA(38, 46, 66, 0.62), s.RGBA(186, 196, 214, 0.66))

	colAccent      = s.LightDark(s.RGB(18, 22, 32), s.RGB(244, 246, 250))
	colAccentHover = s.LightDark(s.RGB(36, 44, 62), s.RGB(220, 226, 236))
	colAccentText  = s.LightDark(s.RGB(255, 255, 255), s.RGB(14, 17, 24))
	colSuccess     = s.LightDark(s.RGB(22, 163, 74), s.RGB(74, 222, 128))
	colWarning     = s.LightDark(s.RGB(217, 119, 6), s.RGB(251, 191, 36))
	colDanger      = s.LightDark(s.RGB(220, 38, 38), s.RGB(248, 113, 113))
	colDangerSoft  = s.LightDark(s.RGBA(220, 38, 38, 0.14), s.RGBA(248, 113, 113, 0.20))
	colStarGold    = s.LightDark(s.RGB(234, 179, 8), s.RGB(250, 204, 21))

	colBtnA = s.LightDark(s.RGB(22, 163, 74), s.RGB(74, 222, 128))
	colBtnB = s.LightDark(s.RGB(220, 38, 38), s.RGB(248, 113, 113))
	colBtnX = s.LightDark(s.RGB(37, 99, 235), s.RGB(96, 165, 250))
	colBtnY = s.LightDark(s.RGB(217, 119, 6), s.RGB(251, 191, 36))

	colToastBg   = s.LightDark(s.RGBA(18, 22, 32, 0.90), s.RGBA(244, 246, 250, 0.94))
	colToastText = s.LightDark(s.RGB(248, 250, 252), s.RGB(14, 17, 24))

	colWhite   = s.RGB(255, 255, 255)
	colGlassHi = s.RGBA(255, 255, 255, 0.22)
	colScrim   = s.RGBA(0, 0, 0, 0.24)
)

var (
	cachedLightTheme *ui.Theme
	cachedDarkTheme  *ui.Theme
)

func buildUITheme(dark bool) *ui.Theme {
	if dark {
		if cachedDarkTheme != nil {
			return cachedDarkTheme
		}
		t := ui.DarkTheme()
		t.Dark = true
		t.Font = loadPreferredFont()
		t.Background = s.RGB(10, 12, 18)
		t.Surface = s.RGBA(22, 26, 36, 0.62)
		t.SurfaceHover = s.RGBA(255, 255, 255, 0.16)
		t.SurfacePressed = s.RGBA(255, 255, 255, 0.12)
		t.Border = s.RGBA(255, 255, 255, 0.075)
		t.Text = s.RGB(244, 246, 250)
		t.TextMuted = s.RGBA(226, 232, 242, 0.80)
		t.Accent = s.RGB(244, 246, 250)
		t.AccentHover = s.RGB(220, 226, 236)
		t.AccentPressed = s.RGB(220, 226, 236)
		t.AccentText = s.RGB(14, 17, 24)
		t.Success = s.RGB(74, 222, 128)
		t.Warning = s.RGB(251, 191, 36)
		t.Danger = s.RGB(248, 113, 113)
		cachedDarkTheme = t
		return t
	}
	if cachedLightTheme != nil {
		return cachedLightTheme
	}
	t := ui.LightTheme()
	t.Dark = false
	t.Font = loadPreferredFont()
	t.Background = s.RGB(238, 241, 247)
	t.Surface = s.RGBA(255, 255, 255, 0.64)
	t.SurfaceHover = s.RGBA(18, 22, 34, 0.11)
	t.SurfacePressed = s.RGBA(18, 22, 32, 0.085)
	t.Border = s.RGBA(18, 24, 40, 0.065)
	t.Text = s.RGB(16, 20, 30)
	t.TextMuted = s.RGBA(24, 30, 44, 0.76)
	t.Accent = s.RGB(18, 22, 32)
	t.AccentHover = s.RGB(36, 44, 62)
	t.AccentPressed = s.RGB(36, 44, 62)
	t.AccentText = s.RGB(255, 255, 255)
	t.Success = s.RGB(22, 163, 74)
	t.Warning = s.RGB(217, 119, 6)
	t.Danger = s.RGB(220, 38, 38)
	cachedLightTheme = t
	return t
}

func veilGradient(dark bool) ui.LinearGradient {
	if dark {
		return ui.LinearGradient{
			Stops: []ui.GradientStop{
				{Color: s.RGBA(10, 13, 20, 0.38), At: 0.0},
				{Color: s.RGBA(10, 13, 20, 0.58), At: 0.42},
				{Color: s.RGBA(9, 11, 17, 0.78), At: 1.0},
			},
			Angle: 180,
			Oklab: true,
		}
	}
	return ui.LinearGradient{
		Stops: []ui.GradientStop{
			{Color: s.RGBA(248, 250, 253, 0.44), At: 0.0},
			{Color: s.RGBA(244, 246, 251, 0.60), At: 0.42},
			{Color: s.RGBA(238, 241, 248, 0.78), At: 1.0},
		},
		Angle: 180,
		Oklab: true,
	}
}

func blurMat(radius float32) glass.Blur {
	return glass.Blur{Radius: radius}
}
