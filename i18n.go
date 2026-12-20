package main

import "strings"

const (
	langEN = "en"
	langZH = "zh"
)

func normalizeLanguage(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "zh", "zh-cn", "zh_cn", "zh-hans", "cn", "chinese":
		return langZH
	default:
		return langEN
	}
}

// tr returns the localized string reactively by reading a.langSig.
// Use inside reactive UI closures (ui.Text, s.Dynamic, ui.NewMemo, etc.).
func (a *app) tr(en, zh string) string {
	if a.langSig != nil && a.langSig.Get() == langZH {
		return zh
	}
	return en
}

// trFn returns a reactive string getter for ui.Text(...) and tooltips.
func (a *app) trFn(en, zh string) func() string {
	return func() string { return a.tr(en, zh) }
}

// trNow returns the localized string from plain model state (non-reactive).
// Use inside event handlers, toasts, tray menus, and MCP responses.
func (a *app) trNow(en, zh string) string {
	if a.language == langZH {
		return zh
	}
	return en
}

func (a *app) isZHReactive() bool {
	return a.langSig != nil && a.langSig.Get() == langZH
}
