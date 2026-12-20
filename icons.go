package main

import "github.com/egoist/mygo/ui"

func mustSVG(src string) *ui.SVG {
	s, err := ui.ParseSVG([]byte(src))
	if err != nil {
		panic(err)
	}
	return s
}

var (
	iconSearch = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<circle cx="11" cy="11" r="6.8"/>
		<path d="m19.5 19.5-3.6-3.6"/>
	</svg>`)

	iconSettings = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<circle cx="12" cy="12" r="3"/>
		<path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/>
	</svg>`)

	iconSliders = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<path d="M4 7h10M18 7h2M4 12h4M12 12h8M4 17h12M20 17h0"/>
		<circle cx="16" cy="7" r="2"/>
		<circle cx="10" cy="12" r="2"/>
		<circle cx="18" cy="17" r="2"/>
	</svg>`)

	iconPlus = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
		<path d="M12 5v14M5 12h14"/>
	</svg>`)

	iconTag = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<path d="M4 6h16M4 12h10M4 18h14"/>
	</svg>`)

	iconTrash = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<path d="M4 7h16M9 7V4.5h6V7M7 7l1 12.5a1.5 1.5 0 0 0 1.5 1.5h5a1.5 1.5 0 0 0 1.5-1.5L17 7"/>
	</svg>`)

	iconUp = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
		<path d="m18 15-6-6-6 6"/>
	</svg>`)

	iconDown = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
		<path d="m6 9 6 6 6-6"/>
	</svg>`)

	iconImage = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/>
		<circle cx="9" cy="9.5" r="1.4"/>
		<path d="m4.5 16.5 4.8-4.5 3.6 3.2 2.6-2.2 4 3.5"/>
	</svg>`)

	iconPlay = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">
		<path d="M7.5 5.2v13.6a1 1 0 0 0 1.52.85l10.9-6.8a1 1 0 0 0 0-1.7L9.02 4.35a1 1 0 0 0-1.52.85Z"/>
	</svg>`)

	iconStop = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">
		<rect x="6" y="6" width="12" height="12" rx="2.4"/>
	</svg>`)

	iconStar = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<path d="m12 3.5 2.55 5.16 5.7.83-4.12 4.02.97 5.68L12 16.5l-5.1 2.69.97-5.68L3.75 9.5l5.7-.83L12 3.5Z"/>
	</svg>`)

	iconStarFilled = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">
		<path d="m12 3.5 2.55 5.16 5.7.83-4.12 4.02.97 5.68L12 16.5l-5.1 2.69.97-5.68L3.75 9.5l5.7-.83L12 3.5Z"/>
	</svg>`)

	iconGamepad = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<path d="M6.5 9.5h11a4 4 0 0 1 3.9 4.8l-.6 2.8a2.3 2.3 0 0 1-4 1l-1.8-2.1h-6l-1.8 2.1a2.3 2.3 0 0 1-4-1l-.6-2.8a4 4 0 0 1 3.9-4.8Z"/>
		<path d="M7.5 13h3M9 11.5v3"/>
		<circle cx="15.5" cy="12.2" r="0.8" fill="currentColor"/>
		<circle cx="17.2" cy="13.8" r="0.8" fill="currentColor"/>
	</svg>`)

	iconClose = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round">
		<path d="M6 6l12 12M18 6 6 18"/>
	</svg>`)

	iconWinMin = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
		<path d="M6 12h12"/>
	</svg>`)

	iconWinMax = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round">
		<rect x="6" y="6" width="12" height="12" rx="2"/>
	</svg>`)

	iconWinRestore = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round">
		<rect x="5.5" y="8" width="10" height="10" rx="1.8"/>
		<path d="M8.5 8V6.8A1.8 1.8 0 0 1 10.3 5h7a1.8 1.8 0 0 1 1.8 1.8v7a1.8 1.8 0 0 1-1.8 1.8H15.5"/>
	</svg>`)

	iconFullScreen = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round">
		<path d="M4.5 9V5.5a1 1 0 0 1 1-1H9"/>
		<path d="M15 4.5h3.5a1 1 0 0 1 1 1V9"/>
		<path d="M19.5 15v3.5a1 1 0 0 1-1 1H15"/>
		<path d="M9 19.5H5.5a1 1 0 0 1-1-1V15"/>
	</svg>`)

	iconExitFullScreen = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round">
		<path d="M9 4.5V8a1 1 0 0 1-1 1H4.5"/>
		<path d="M19.5 9H16a1 1 0 0 1-1-1V4.5"/>
		<path d="M15 19.5V16a1 1 0 0 1 1-1h3.5"/>
		<path d="M4.5 15H8a1 1 0 0 1 1 1v3.5"/>
	</svg>`)

	iconCheck = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
		<path d="m5 12.5 4.5 4.5 9.5-10"/>
	</svg>`)

	iconFolder = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">
		<path d="M3.5 7.5a2 2 0 0 1 2-2h4.2l1.8 2H18.5a2 2 0 0 1 2 2v7.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2V7.5Z"/>
	</svg>`)

	iconSun = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<circle cx="12" cy="12" r="4"/>
		<path d="M12 2.8v2M12 19.2v2M5.2 5.2l1.4 1.4M17.4 17.4l1.4 1.4M2.8 12h2M19.2 12h2M5.2 18.8l1.4-1.4M17.4 6.6l1.4-1.4"/>
	</svg>`)

	iconMoon = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
		<path d="M20.2 14.4A8.2 8.2 0 0 1 9.6 3.8a8.2 8.2 0 1 0 10.6 10.6Z"/>
	</svg>`)
)
