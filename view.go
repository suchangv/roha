package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Shared reusable style bundles (allocated once at startup).
var (
	stFillAbs = s.Of(
		s.Position(s.Absolute),
		s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
	)
	stFill = s.Of(s.Width(s.Percent(100)), s.Height(s.Percent(100)))
	stFlex = s.Of(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MinHeight(0))
	stBtn  = s.Of(
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colChipHover)),
		s.Pressed(s.Background(colFocusRowBg)),
	)
	stChipBtn = s.Of(
		s.Background(colChipBg),
		s.BorderWidth(1),
		s.BorderColor(colHairline),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colChipHover)),
		s.Pressed(s.Background(colFocusRowBg)),
	)
	stCloseBtn = s.Of(
		s.Width(36), s.Height(36), s.Radius(18),
		s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(colChipBg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colChipHover)),
		s.Pressed(s.Background(colFocusRowBg)),
	)
)

func hairlineH() {
	ui.Box().Style(s.Height(1), s.Background(colHairline))
}

func hairlineV(h float32) {
	ui.Box().Style(s.Width(1), s.Height(h), s.Background(colHairline))
}

func (a *app) registerShortcuts(c *ui.Context) {
	ui.Shortcut(0, ui.KeyF11, a.toggleFullScreen)
	ui.Shortcut(ui.Alt, ui.KeyEnter, a.toggleFullScreen)
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.handleAction(actBack)
	})
	nav := func(key ui.Key, act navAction) {
		ui.Shortcut(0, key, func() {
			if c.FocusTakesText() {
				return
			}
			a.handleAction(act)
		})
	}
	nav(ui.KeyLeft, actLeft)
	nav(ui.KeyRight, actRight)
	nav(ui.KeyUp, actUp)
	nav(ui.KeyDown, actDown)
	nav(ui.KeyEnter, actConfirm)
	nav(ui.KeySpace, actConfirm)
	nav(ui.KeyX, actGameSettings)
	nav(ui.KeyY, actFavorite)
	nav(ui.KeyQ, actPrevCat)
	nav(ui.KeyBracketLeft, actPrevCat)
	nav(ui.KeyE, actNextCat)
	nav(ui.KeyBracketRight, actNextCat)
	nav(ui.KeyTab, actAppSettings)
}

func (a *app) view() {
	c := ui.Current()
	a.registerShortcuts(c)

	// Reactive derived memos
	visibleMemo := ui.NewMemoFunc(func() []*game {
		a.categorySig.Get()
		a.searchSig.Get()
		a.gamesRevSig.Get()
		return a.visibleGames()
	}, func(x, y []*game) bool {
		return slices.Equal(x, y)
	})

	selectedMemo := ui.NewMemo(func() *game {
		a.selectedIDSig.Get()
		list := visibleMemo.Get()
		g, _ := a.selectedGame(list)
		return g
	})

	selectedIdxMemo := ui.NewMemo(func() int {
		a.selectedIDSig.Get()
		list := visibleMemo.Get()
		_, idx := a.selectedGame(list)
		return idx
	})

	colsMemo := ui.NewMemo(func() int {
		a.columnModeSig.Get()
		a.fixedColsSig.Get()
		w := c.Size().Get().Width
		hasPrev := selectedMemo.Get() != nil
		return a.computeColumns(w, hasPrev)
	})

	// Keep plain field a.effectiveCols synced for keyboard/gamepad Up/Down & MCP snapshots.
	ui.Effect(func() {
		a.effectiveCols = colsMemo.Get()
	})

	// Mirror live search TextInput edits to plain field + SFX.
	ui.Effect(func() {
		q := a.searchSig.Get()
		if q != a.search {
			a.search = q
			a.lastSearch = q
			a.playSFX(sfxTick)
		}
	})

	isSelected := ui.NewSelector(a.selectedIDSig)

	ui.Themed(func() *ui.Theme {
		return buildUITheme(a.darkSig.Get())
	}).Style(stFill).Children(func() {
		ui.Box().Style(stFill, s.Background(colBgBase)).Children(func() {
			// 1. Pre-blurred low-resolution ambient cover backdrop (no full-screen glass.Blur).
			a.coverBackdrop(selectedMemo)

			// 2. Main shell: portrait cover gallery | right preview pane + unified top bar.
			ui.Box().Style(stFillAbs).Children(func() {
				ui.Row().Style(stFillAbs, s.Align(s.Stretch)).Children(func() {
					// Left/Center: scrollable 2:3 vertical cover gallery
					ui.Box().Style(stFlex).Children(func() {
						gridSc := ui.ScrollView().
							Style(stFillAbs).
							TrackScroll(a.gridScroll)
						a.gridDrag.attach(a.gridScroll, gridSc)
						gridSc.Children(func() {
							ui.Column().Style(s.Padding(78, 28, 86, 28), s.Gap(20)).Children(func() {
								ui.Show(func() bool {
									return len(visibleMemo.Get()) == 0
								}, func() {
									a.emptyLibraryView()
								}, func() {
									a.portraitGrid(visibleMemo, colsMemo, isSelected)
								})
							})
						})
					})

					// Right frosted selected-game preview pane
					ui.Show(func() bool {
						return selectedMemo.Get() != nil
					}, func() {
						a.previewPane(selectedMemo)
					})
				})

				// Unified connected frameless top bar
				a.unifiedTopBar()
			})

			// 3. Slide-in drawers.
			ui.Show(func() bool {
				return a.overlaySig.Get() != overlayNone
			}, func() {
				a.drawerLayer(selectedMemo, colsMemo)
			})

			// 4. Floating bottom gamepad/touch HUD (kept above drawer scrim so touch controls work).
			a.floatingBottomHUD(visibleMemo, selectedMemo, selectedIdxMemo)

			// 5. Floating toast notification.
			ui.Show(func() bool {
				return a.toastMsgSig.Get() != ""
			}, func() {
				ui.Row().Style(
					s.Position(s.Absolute), s.Bottom(72), s.Left(28),
				).PassThrough(true).Children(func() {
					ui.Row().Style(
						s.Padding(8, 16),
						s.Radius(999),
						s.Gap(8),
						s.Align(s.Center),
						s.Background(colToastBg),
						s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: colPanelShadow}),
					).Children(func() {
						ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(colSuccess))
						ui.Text(a.toastMsgSig).Style(s.FontSize(12.5), s.TextColor(colToastText), s.MaxLines(1))
					})
				})
			})
		})
	})
}

func (a *app) emptyLibraryView() {
	ui.Column().Style(
		s.Height(320),
		s.Align(s.Center), s.Justify(s.Center),
		s.Gap(10),
	).Children(func() {
		ui.Text(a.trFn("No games in this category yet", "当前分类下还没有游戏")).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(colText))
		ui.Text(a.trFn("Press LB / RB to switch categories, or click \"+ Add\" to import a game", "按 LB / RB 切换分类，或点击顶栏「+ 添加」导入游戏")).Style(s.FontSize(12.5), s.TextColor(colTextSub))
		ui.Row().Style(
			s.Padding(8, 16), s.Radius(999), s.Gap(6),
			s.Align(s.Center), s.Background(colAccent), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colAccentHover)),
		).OnClick(func() {
			a.openAddGame()
		}).Children(func() {
			ui.Icon(iconPlus).Style(s.Width(14), s.Height(14), s.TextColor(colAccentText))
			ui.Text(a.trFn("Add Game", "添加游戏")).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(colAccentText))
		})
	})
}

func (a *app) coverBackdrop(selectedMemo *ui.Memo[*game]) {
	backdropSrc := ui.NewMemo(func() ui.ImageSource {
		a.gamesRevSig.Get()
		sel := selectedMemo.Get()
		blur := a.blurRadiusSig.Get()
		if sel == nil {
			return nil
		}
		return backdropImage(sel.activeCover(), blur)
	})

	// Keep the backdrop Image mounted and let MyGo 1.0's native ContentTransition
	// crossfade smoothly between covers on the GPU without extra layers or flicker.
	ui.Image(backdropSrc).
		Fit(ui.Cover).
		ContentTransition(ui.ContentTransition{
			Animation: ui.Animation{Duration: 340 * time.Millisecond, Ease: ui.EaseOut},
		}).
		Style(stFillAbs).
		PassThrough(true)

	ui.Box().Style(
		stFillAbs,
		s.Dynamic(func() s.Attr {
			return ui.GradientFill(veilGradient(a.darkSig.Get()))
		}),
	).PassThrough(true)
}

func (a *app) unifiedTopBar() {
	catsMemo := ui.NewMemoFunc(func() []categoryDef {
		a.catsRevSig.Get()
		a.langSig.Get()
		return a.navCategories()
	}, func(x, y []categoryDef) bool {
		return slices.Equal(x, y)
	})

	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(56),
	).Material(blurMat(24)).Children(func() {
		ui.Row().Style(
			stFill,
			s.Background(colIslandTint),
			s.Padding(0, 10, 0, 14),
			s.Gap(8),
			s.Align(s.Center),
		).Children(func() {
			ui.Box().Style(stBtn, s.Padding(4, 6), s.Radius(7)).
				Tooltip(a.trFn("Previous category (LB)", "上一分类 (LB)")).
				OnClick(func() { a.stepCategory(-1) }).
				Children(func() { a.keycap("LB") })

			// Horizontally scrollable category strip (Moonlight touch & drag friendly)
			catSc := ui.Box().
				Style(s.Overflow(s.ScrollX), s.Shrink(1), s.MinWidth(0), s.Height(38)).
				Scrollbars(false).
				TrackScroll(a.catScroll)
			a.catDrag.attach(a.catScroll, catSc)
			catSc.Children(func() {
				ui.Row().Style(s.Gap(4), s.Height(38), s.Align(s.Center)).Children(func() {
					ui.For(catsMemo, func(c categoryDef) categoryID { return c.ID }, func(cat categoryDef) {
						a.categoryPill(cat)
					})
				})
			})

			ui.Box().Style(stBtn, s.Padding(4, 6), s.Radius(7)).
				Tooltip(a.trFn("Next category (RB)", "下一分类 (RB)")).
				OnClick(func() { a.stepCategory(1) }).
				Children(func() { a.keycap("RB") })

			ui.Box().Style(
				stBtn,
				s.Width(34), s.Height(34), s.Radius(9),
				s.Align(s.Center), s.Justify(s.Center),
			).Tooltip(a.trFn("Manage categories", "管理分类")).OnClick(func() {
				a.openCategories()
			}).Children(func() {
				ui.Icon(iconTag).Style(s.Width(15), s.Height(15), s.TextColor(colTextMuted))
			})

			// Dedicated draggable titlebar region (disabled in fullscreen to prevent accidental touch drags)
			ui.Show(a.fullscreenSig, func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(16), s.Height(56))
			}, func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(16), s.Height(56)).
					DragWindow().
					OnWindowDoubleClick(func() {
						if a.win != nil {
							a.toggleMaximizeWindow()
						}
					})
			})

			// Compact search input
			ui.Row().Style(
				s.Width(186), s.Height(36), s.Padding(0, 10), s.Radius(10),
				s.Gap(6), s.Align(s.Center),
				s.Background(colChipBg), s.BorderWidth(1), s.BorderColor(colHairline),
			).Children(func() {
				ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(colTextSub))
				ui.TextInput(a.searchSig).
					Placeholder(a.trFn("Search games...", "搜索游戏…")).
					Label(a.trFn("Search games", "搜索游戏")).
					Style(
						s.Grow(1),
						s.BorderWidth(0), s.BorderColor(s.Transparent),
						s.Background(s.Transparent),
						s.FontSize(12.5),
					)
			})

			// Add Game button
			ui.Row().Style(
				stChipBtn,
				s.Height(36), s.Padding(0, 12), s.Radius(10),
				s.Gap(5), s.Align(s.Center),
			).Tooltip(a.trFn("Add game", "添加游戏")).OnClick(func() {
				a.openAddGame()
			}).Children(func() {
				ui.Icon(iconPlus).Style(s.Width(14), s.Height(14), s.TextColor(colText))
				ui.Text(a.trFn("Add", "添加")).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(colText), s.MaxLines(1))
			})

			// Global Settings button
			ui.Box().Style(
				stChipBtn,
				s.Width(36), s.Height(36), s.Radius(10),
				s.Align(s.Center), s.Justify(s.Center),
			).Tooltip(a.trFn("Global Settings (MENU / Tab)", "全局设置 (MENU / Tab)")).OnClick(func() {
				a.openAppSettings()
			}).Children(func() {
				ui.Icon(iconSettings).Style(s.Width(15.5), s.Height(15.5), s.TextColor(colText))
			})

			hairlineV(18)

			// Window controls: Fullscreen toggle + Minimize + (Maximize/Restore when windowed) + Close
			ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
				a.windowControlBtn(
					func() *ui.SVG {
						if a.fullscreenSig.Get() {
							return iconExitFullScreen
						}
						return iconFullScreen
					},
					func() string {
						if a.fullscreenSig.Get() {
							return a.tr("Exit Fullscreen (F11)", "退出全屏 (F11)")
						}
						return a.tr("Fullscreen (F11)", "全屏模式 (F11)")
					},
					false,
					a.toggleFullScreen,
				)
				a.windowControlBtn(
					func() *ui.SVG { return iconWinMin },
					a.trFn("Minimize", "最小化"),
					false,
					func() {
						a.playSFX(sfxTickDown)
						if a.win != nil {
							a.win.Minimize()
						}
					},
				)
				ui.Show(func() bool { return !a.fullscreenSig.Get() }, func() {
					a.windowControlBtn(
						func() *ui.SVG {
							if a.maximizedSig.Get() {
								return iconWinRestore
							}
							return iconWinMax
						},
						func() string {
							if a.maximizedSig.Get() {
								return a.tr("Restore", "还原窗口")
							}
							return a.tr("Maximize", "最大化")
						},
						false,
						a.toggleMaximizeWindow,
					)
				})
				a.windowControlBtn(
					func() *ui.SVG { return iconClose },
					a.trFn("Close", "关闭"),
					true,
					func() {
						a.playSFX(sfxClose)
						if a.win != nil {
							a.win.Close()
						}
					},
				)
			})
		})

		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1),
			s.Background(colHairline),
		).PassThrough(true)
	})
}

func (a *app) windowControlBtn(icoFn func() *ui.SVG, tipFn func() string, danger bool, onClick func()) {
	hoverStyle := s.Of(
		s.Hover(s.Background(colChipHover), s.TextColor(colText)),
		s.Pressed(s.Background(colFocusRowBg), s.TextColor(colText)),
	)
	if danger {
		hoverStyle = s.Of(
			s.Hover(s.Background(colDanger), s.TextColor(colWhite)),
			s.Pressed(s.Background(colDanger), s.TextColor(colWhite)),
		)
	}
	ui.Box().Style(
		s.Width(36), s.Height(36), s.Radius(9),
		s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(colTextMuted),
		s.Cursor(s.CursorPointer),
		hoverStyle,
	).Tooltip(tipFn).OnClick(onClick).Children(func() {
		ui.Icon(icoFn).Style(s.Width(14), s.Height(14))
	})
}

func (a *app) categoryPill(cat categoryDef) {
	isActive := func() bool { return a.categorySig.Get() == cat.ID }
	countText := func() string {
		a.gamesRevSig.Get()
		return fmt.Sprintf("%d", a.categoryCount(cat.ID))
	}

	pill := ui.Row().Style(
		s.Height(34), s.Padding(0, 13), s.Radius(999),
		s.Gap(5), s.Align(s.Center),
		s.Cursor(s.CursorPointer),
		s.When(isActive, s.Background(colChipActive)),
		s.When(func() bool { return !isActive() }, s.Hover(s.Background(colChipHover)), s.Pressed(s.Background(colFocusRowBg))),
	)
	pill.OnPointer(func(ev ui.PointerEvent) {
		a.catDrag.handle(a.catScroll, ev)
		if ev.Button == 0 && ev.Kind == ui.PointerRelease && !a.catDrag.suppressClick() {
			a.setCategory(cat.ID)
		}
	})
	pill.Children(func() {
		ui.Text(func() string {
			switch cat.ID {
			case catAll:
				return a.tr("All", "全部")
			case catFavorites:
				return a.tr("Favorites", "收藏")
			default:
				a.catsRevSig.Get()
				return a.categoryLabel(cat.ID)
			}
		}).Style(
			s.FontSize(12.5),
			s.FontWeight(func() s.Weight {
				if isActive() {
					return 600
				}
				return 500
			}),
			s.TextColor(func() s.Color {
				if isActive() {
					return colAccentText
				}
				return colTextMuted
			}),
			s.MaxLines(1),
		)
		ui.Text(countText).Style(
			s.FontSize(11),
			s.TextColor(func() s.Color {
				if isActive() {
					return colAccentText
				}
				return colTextSub
			}),
			s.Opacity(0.76),
			s.MaxLines(1),
		)
	})
}

func (a *app) portraitGrid(visibleMemo *ui.Memo[[]*game], colsMemo *ui.Memo[int], isSelected *ui.Selector[string]) {
	ui.Box().Style(
		s.Columns(func() s.TrackList {
			return s.Repeat(colsMemo.Get(), s.Fr(1))
		}),
		s.GapX(gridCardGap),
		s.GapY(20),
		s.Align(s.Start),
	).Children(func() {
		ui.For(visibleMemo, func(g *game) string { return g.id }, func(g *game) {
			a.posterCard(g, isSelected)
		})
	})
}

func (a *app) posterCard(g *game, isSelected *ui.Selector[string]) {
	selected := func() bool { return isSelected.Is(g.id) }
	hoveredSig := ui.NewSignal(false)
	pressedSig := ui.NewSignal(false)

	var tileEl ui.Element
	tile := ui.Column().Ref(&tileEl).Style(
		s.MinWidth(0),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
	)

	// Scroll selected card smoothly into view when navigated via keyboard/gamepad.
	ui.Effect(func() {
		seq := a.scrollSeqSig.Get()
		if seq > 0 && a.selectedIDSig.Peek() == g.id && tileEl.Valid() {
			tileEl.ScrollIntoView(ui.ScrollIntoViewOptions{
				Align:     s.Center,
				Animation: &ui.Smooth,
			})
		}
	})

	tile.OnHover(func(in bool) { hoveredSig.Set(in) })
	tile.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button == 1 && ev.Kind == ui.PointerPress {
			a.selectedID = g.id
			a.openGameSettings()
			return
		}
		a.gridDrag.handle(a.gridScroll, ev)
		if ev.Button == 0 {
			switch ev.Kind {
			case ui.PointerPress:
				pressedSig.Set(true)
			case ui.PointerMove:
				if a.gridDrag.scrolling {
					pressedSig.Set(false)
				}
			case ui.PointerRelease:
				pressedSig.Set(false)
				if !a.gridDrag.suppressClick() {
					if ev.Clicks >= 2 {
						a.selectedID = g.id
						a.toggleLaunch(g)
					} else {
						a.selectGame(g.id, false)
					}
				}
			case ui.PointerCancel:
				pressedSig.Set(false)
			}
		}
	})

	tile.Children(func() {
		// NOTE: Do NOT combine Overflow(Clip) + Radius + Scale on the same element —
		// MyGo evaluates rounded images analytically in the GPU shader when Radius is on
		// the ui.Image directly, avoiding per-frame CPU+GPU clipTexture mask allocations!
		ui.Box().Style(
			s.AspectRatio(2.0/3.0),
			s.Radius(11),
			s.Pose(func() s.Transform {
				sel := selected()
				hov := hoveredSig.Get()
				prs := pressedSig.Get()
				var sc float32 = 1.0
				var ty float32 = 0
				if sel {
					sc = 1.045
					ty = -6
				} else if hov {
					sc = 1.02
					ty = -2.5
				}
				if prs {
					sc -= 0.02
				}
				return s.Transform{ScaleX: sc, ScaleY: sc, Y: ty}
			}),
			s.Shadow(func() s.BoxShadow {
				if selected() {
					return s.BoxShadow{Y: 14, Blur: 32, Color: colFocusShadow}
				}
				if hoveredSig.Get() {
					return s.BoxShadow{Y: 11, Blur: 24, Color: colCoverShadow}
				}
				return s.BoxShadow{Y: 8, Blur: 18, Color: colCoverShadow}
			}),
			s.BorderWidth(func() float32 {
				if selected() {
					return 2.2
				}
				if hoveredSig.Get() {
					return 1.2
				}
				return 0
			}),
			s.BorderColor(func() s.Color {
				if selected() {
					return colAccent
				}
				return colHairlineHard
			}),
			ui.Animate(&ui.Transition{
				Animation: ui.Smooth,
				Pose:      true,
				Shadow:    true,
				Colors:    true,
			}),
		).Children(func() {
			coverSrc := ui.NewMemo(func() ui.ImageSource {
				a.gamesRevSig.Get()
				return coverImage(g.activeCover())
			})

			ui.Show(func() bool { return coverSrc.Get() != nil }, func() {
				ui.Image(coverSrc).
					Fit(ui.Cover).
					Style(stFillAbs, s.Radius(11))
			}, func() {
				ui.Box().Style(
					stFillAbs, s.Radius(11),
					ui.GradientFill(ui.LinearGradient{
						From:  s.RGB(44, 62, 108),
						To:    s.RGB(20, 26, 44),
						Angle: 145,
						Oklab: true,
					}),
				)
				ui.Column().Style(
					stFill, s.Align(s.Center), s.Justify(s.Center), s.Padding(14), s.Gap(6),
				).Children(func() {
					ui.Icon(iconGamepad).Style(s.Width(28), s.Height(28), s.TextColor(s.RGBA(255, 255, 255, 0.72)))
					ui.Text(func() string {
						a.gamesRevSig.Get()
						return g.displayTitle()
					}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colWhite), s.TextAlign(s.Center), s.MaxLines(2))
				})
			})

			// Subtle glass rim highlight
			ui.Box().Style(
				stFillAbs, s.Radius(11), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.20)),
			).PassThrough(true)

			// Favorite star badge
			ui.Show(func() bool {
				a.gamesRevSig.Get()
				return g.cfg.Favorite
			}, func() {
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(7), s.Right(7),
					s.Width(22), s.Height(22), s.Radius(11),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.RGBA(14, 18, 26, 0.56)),
				).PassThrough(true).Children(func() {
					ui.Icon(iconStarFilled).Style(s.Width(11), s.Height(11), s.TextColor(colStarGold))
				})
			})

			// Running status pill
			ui.Show(func() bool {
				a.gamesRevSig.Get()
				return g.running
			}, func() {
				ui.Row().Style(
					s.Position(s.Absolute), s.Top(7), s.Left(7),
					s.Padding(2, 7), s.Radius(999), s.Gap(4), s.Align(s.Center),
					s.Background(s.RGBA(14, 18, 26, 0.72)),
				).PassThrough(true).Children(func() {
					ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(colSuccess))
					ui.Text(a.trFn("Running", "运行中")).Style(s.FontSize(9.5), s.FontWeight(600), s.TextColor(colWhite))
				})
			})
		})

		ui.Text(func() string {
			a.gamesRevSig.Get()
			return g.displayTitle()
		}).Style(
			s.FontSize(12.5),
			s.FontWeight(func() s.Weight {
				if selected() {
					return 600
				}
				return 500
			}),
			s.TextColor(func() s.Color {
				if selected() {
					return colText
				}
				return colTextMuted
			}),
			s.Padding(2, 2, 0, 2),
			s.MaxLines(1),
		)
	})
}

func (a *app) previewPane(selectedMemo *ui.Memo[*game]) {
	ui.Box().Style(s.Width(previewPaneWidth), s.NoShrink(true)).Children(func() {
		prevSc := ui.ScrollView().
			Style(stFill, s.Background(colIslandTint)).
			TrackScroll(a.previewScroll)
		a.previewDrag.attach(a.previewScroll, prevSc)
		prevSc.Children(func() {
			ui.Column().Style(s.Padding(78, 24, 28, 24), s.Gap(15), s.Align(s.Stretch)).Children(func() {
				// Centered 2:3 featured box-art
				ui.Row().Style(s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Box().Style(
						s.Width(196), s.Height(294), s.Radius(13),
						s.Shadow(s.BoxShadow{Y: 18, Blur: 38, Color: colCoverShadow}),
					).Children(func() {
						coverSrc := ui.NewMemo(func() ui.ImageSource {
							a.gamesRevSig.Get()
							g := selectedMemo.Get()
							if g == nil {
								return nil
							}
							return coverImage(g.activeCover())
						})
						ui.Show(func() bool { return coverSrc.Get() != nil }, func() {
							ui.Image(coverSrc).Fit(ui.Cover).Style(stFillAbs, s.Radius(13))
						}, func() {
							ui.Box().Style(
								stFillAbs, s.Radius(13),
								ui.GradientFill(ui.LinearGradient{
									From:  s.RGB(44, 62, 108),
									To:    s.RGB(20, 26, 44),
									Angle: 145,
									Oklab: true,
								}),
							)
							ui.Column().Style(stFill, s.Align(s.Center), s.Justify(s.Center), s.Padding(16), s.Gap(8)).Children(func() {
								ui.Icon(iconGamepad).Style(s.Width(32), s.Height(32), s.TextColor(s.RGBA(255, 255, 255, 0.72)))
								ui.Text(func() string {
									a.gamesRevSig.Get()
									if g := selectedMemo.Get(); g != nil {
										return g.displayTitle()
									}
									return ""
								}).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(colWhite), s.TextAlign(s.Center), s.MaxLines(2))
							})
						})
						ui.Box().Style(stFillAbs, s.Radius(13), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.24))).PassThrough(true)
					})
				})

				// Single clean Chinese title
				ui.Row().Style(s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(func() string {
						a.gamesRevSig.Get()
						if g := selectedMemo.Get(); g != nil {
							return g.displayTitle()
						}
						return ""
					}).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colText), s.TextAlign(s.Center), s.MaxLines(2))
				})

				// Clean metadata tags
				ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
					a.metaTag(func() string {
						a.gamesRevSig.Get()
						a.catsRevSig.Get()
						if g := selectedMemo.Get(); g != nil {
							return a.categoryLabel(g.cfg.Category)
						}
						return ""
					})
					ui.Show(func() bool {
						a.gamesRevSig.Get()
						g := selectedMemo.Get()
						return g != nil && g.size != "" && g.size != "—"
					}, func() {
						a.metaTag(func() string {
							if g := selectedMemo.Get(); g != nil {
								return g.size
							}
							return ""
						})
					})
					ui.Show(func() bool {
						a.gamesRevSig.Get()
						g := selectedMemo.Get()
						return g != nil && g.cfg.RunAsAdmin
					}, func() {
						a.metaTag(a.trFn("Admin", "管理员"))
					})
					ui.Show(func() bool {
						a.gamesRevSig.Get()
						g := selectedMemo.Get()
						return g != nil && g.running
					}, func() {
						ui.Row().Style(s.Padding(3, 9), s.Radius(999), s.Gap(5), s.Align(s.Center), s.Background(colToastBg)).Children(func() {
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(colSuccess))
							ui.Text(a.trFn("Running", "运行中")).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(colToastText))
						})
					})
				})

				// Primary Play / Stop CTA
				isRunning := func() bool {
					a.gamesRevSig.Get()
					g := selectedMemo.Get()
					return g != nil && g.running
				}
				ui.Row().Style(
					s.Height(46), s.Radius(12), s.Gap(8),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(func() s.Color {
						if isRunning() {
							return colDanger
						}
						return colAccent
					}),
					s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: colPanelShadow}),
					s.Cursor(s.CursorPointer),
					s.Pressed(s.Scale(0.98)),
				).OnClick(func() {
					if !a.previewDrag.suppressClick() {
						a.toggleLaunch(selectedMemo.Peek())
					}
				}).Children(func() {
					fg := func() s.Color {
						if isRunning() {
							return colWhite
						}
						return colAccentText
					}
					ui.Icon(func() *ui.SVG {
						if isRunning() {
							return iconStop
						}
						return iconPlay
					}).Style(s.Width(14), s.Height(14), s.TextColor(fg))
					ui.Text(func() string {
						if isRunning() {
							return a.tr("Stop Game", "停止运行")
						}
						return a.tr("Launch Game", "开始游戏")
					}).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(fg), s.MaxLines(1))
					a.faceBadge(colBtnA, "A")
				})

				// Secondary actions: Game Settings (X) + Favorite (Y)
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(
						stChipBtn,
						s.Grow(1), s.Height(40), s.Radius(11), s.Gap(6),
						s.Align(s.Center), s.Justify(s.Center),
					).OnClick(func() {
						if !a.previewDrag.suppressClick() {
							a.openGameSettings()
						}
					}).Children(func() {
						ui.Icon(iconSliders).Style(s.Width(14), s.Height(14), s.TextColor(colText))
						ui.Text(a.trFn("Game Settings", "游戏设置")).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(colText), s.MaxLines(1))
						a.faceBadge(colBtnX, "X")
					})

					ui.Row().Style(
						stChipBtn,
						s.Width(96), s.Height(40), s.Radius(11), s.Gap(6),
						s.Align(s.Center), s.Justify(s.Center),
					).OnClick(func() {
						if !a.previewDrag.suppressClick() {
							a.toggleFavorite(selectedMemo.Peek())
						}
					}).Children(func() {
						isFav := func() bool {
							a.gamesRevSig.Get()
							g := selectedMemo.Get()
							return g != nil && g.cfg.Favorite
						}
						ui.Icon(func() *ui.SVG {
							if isFav() {
								return iconStarFilled
							}
							return iconStar
						}).Style(s.Width(15), s.Height(15), s.TextColor(func() s.Color {
							if isFav() {
								return colStarGold
							}
							return colTextMuted
						}))
						a.faceBadge(colBtnY, "Y")
					})
				})

				hairlineH()

				// Real launcher statistics
				ui.Column().Style(s.Gap(10)).Children(func() {
					ui.Row().Style(s.Gap(12)).Children(func() {
						a.previewStat(a.trFn("Playtime", "游玩时长"), func() string {
							a.gamesRevSig.Get()
							zh := a.isZHReactive()
							if g := selectedMemo.Get(); g != nil {
								return g.formatPlayTime(zh)
							}
							return "—"
						})
						a.previewStat(a.trFn("Last Played", "上次游玩"), func() string {
							a.gamesRevSig.Get()
							zh := a.isZHReactive()
							if g := selectedMemo.Get(); g != nil {
								return g.formatLastPlayed(zh)
							}
							return "—"
						})
					})
					ui.Row().Style(s.Gap(12)).Children(func() {
						a.previewStat(a.trFn("Launches", "启动次数"), func() string {
							a.gamesRevSig.Get()
							zh := a.isZHReactive()
							n := 0
							if g := selectedMemo.Get(); g != nil {
								n = g.cfg.LaunchCount
							}
							if zh {
								return fmt.Sprintf("%d 次", n)
							}
							return fmt.Sprintf("%d", n)
						})
						a.previewStat(a.trFn("Size", "占用空间"), func() string {
							a.gamesRevSig.Get()
							if g := selectedMemo.Get(); g != nil && g.size != "" && g.size != "—" {
								return g.size
							}
							return a.tr("Local", "本地")
						})
					})
				})

				// Single-line clipped path card
				fullPathFn := func() string {
					a.gamesRevSig.Get()
					if g := selectedMemo.Get(); g != nil {
						return g.activePath()
					}
					return ""
				}
				ui.Show(func() bool { return fullPathFn() != "" }, func() {
					hairlineH()
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Icon(iconFolder).Style(s.Width(13), s.Height(13), s.TextColor(colTextSub))
							ui.Text(a.trFn("Launch Path", "启动位置")).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(colTextSub), s.Grow(1))
							ui.Text(a.trFn("Open Folder", "打开目录")).Style(
								s.FontSize(11), s.FontWeight(500), s.TextColor(colTextMuted), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								_ = a.openGameFolder(selectedMemo.Peek())
							})
						})
						ui.Box().Style(
							stChipBtn, s.Padding(8, 10), s.Radius(9),
						).Tooltip(fullPathFn).OnClick(func() {
							if !a.previewDrag.suppressClick() {
								_ = a.openGameFolder(selectedMemo.Peek())
							}
						}).Children(func() {
							ui.Text(fullPathFn).Style(s.FontSize(11), s.TextColor(colTextMuted), s.MaxLines(1))
						})
					})
				})
			})
		})

		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Bottom(0), s.Width(1),
			s.Background(colHairline),
		).PassThrough(true)
	})
}

func (a *app) previewStat(labelFn func() string, valFn func() string) {
	ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
		ui.Text(labelFn).Style(s.FontSize(11), s.TextColor(colTextSub))
		ui.Text(valFn).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(colText), s.MaxLines(1))
	})
}

func (a *app) metaTag(textFn func() string) {
	ui.Box().Style(
		s.Padding(3, 10), s.Radius(999),
		s.Background(colIslandTint), s.BorderWidth(1), s.BorderColor(colHairline),
	).Children(func() {
		ui.Text(textFn).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(colTextMuted), s.MaxLines(1))
	})
}

func (a *app) floatingBottomHUD(visibleMemo *ui.Memo[[]*game], selectedMemo *ui.Memo[*game], selectedIdxMemo *ui.Memo[int]) {
	ui.Row().Style(
		s.Position(s.Absolute), s.Left(0), s.Bottom(16),
		s.Right(func() s.Length {
			if selectedMemo.Get() != nil {
				return previewPaneWidth
			}
			return 0
		}),
		s.Align(s.Center), s.Justify(s.Center),
	).PassThrough(true).Children(func() {
		ui.Box().Style(
			s.Height(42), s.Radius(999), s.Overflow(s.Clip),
			s.BorderWidth(1), s.BorderColor(colHairlineHard),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: colPanelShadow}),
		).Material(blurMat(24)).Children(func() {
			ui.Row().Style(
				stFill, s.Background(colHudTint), s.Padding(0, 10), s.Gap(4), s.Align(s.Center),
			).Children(func() {
				ui.Show(func() bool { return a.overlaySig.Get() == overlayNone }, func() {
					a.faceHintBtn(colBtnA, "A", func() string {
						a.gamesRevSig.Get()
						if sel := selectedMemo.Get(); sel != nil && sel.running {
							return a.tr("Stop", "停止")
						}
						return a.tr("Launch", "开始")
					}, func() {
						a.toggleLaunch(selectedMemo.Peek())
					})
					a.faceHintBtn(colBtnX, "X", a.trFn("Settings", "游戏设置"), func() {
						if selectedMemo.Peek() != nil {
							a.openGameSettings()
						} else {
							a.playSFX(sfxBump)
						}
					})
					a.faceHintBtn(colBtnY, "Y", a.trFn("Favorite", "收藏"), func() {
						a.toggleFavorite(selectedMemo.Peek())
					})
					a.hintPairBtn("LB / RB", a.trFn("Category", "分类"), func() {
						a.stepCategory(1)
					})
					a.hintPairBtn("MENU", a.trFn("Settings", "设置"), func() {
						a.openAppSettings()
					})
				}, func() {
					a.hintPairBtn("↑", a.trFn("Up", "上移"), func() { a.handleAction(actUp) })
					a.hintPairBtn("↓", a.trFn("Down", "下移"), func() { a.handleAction(actDown) })
					a.faceHintBtn(colBtnA, "A", a.trFn("Toggle", "调整"), func() { a.handleAction(actConfirm) })
					a.faceHintBtn(colBtnB, "B", a.trFn("Back", "返回"), func() { a.closeOverlay() })
				})

				// Only show gamepad online badge when a controller is actually connected
				ui.Show(func() bool { return a.connectedPadSig.Get() != "" }, func() {
					hairlineV(14)
					ui.Row().Style(s.Padding(0, 6), s.Gap(5), s.Align(s.Center)).Children(func() {
						ui.Icon(iconGamepad).Style(s.Width(14), s.Height(14), s.TextColor(colSuccess))
						ui.Text(a.connectedPadSig).Style(s.FontSize(11), s.TextColor(colTextMuted), s.MaxLines(1))
					})
				})

				ui.Show(func() bool {
					return len(visibleMemo.Get()) > 0 && selectedIdxMemo.Get() >= 0
				}, func() {
					hairlineV(14)
					ui.Box().Style(s.Padding(0, 8)).Children(func() {
						ui.Text(func() string {
							return fmt.Sprintf("%d / %d", selectedIdxMemo.Get()+1, len(visibleMemo.Get()))
						}).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(colTextSub), s.MaxLines(1))
					})
				})
			})
		})
	})
}

func (a *app) faceBadge(col s.Color, letter string) {
	ui.Box().Style(
		s.Width(18), s.Height(18), s.Radius(9),
		s.Align(s.Center), s.Justify(s.Center), s.Background(col),
	).Children(func() {
		ui.Text(letter).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(colWhite), s.MaxLines(1))
	})
}

func (a *app) faceHintBtn(col s.Color, letter string, descFn func() string, onClick func()) {
	ui.Row().Style(
		stBtn, s.Height(32), s.Padding(0, 9), s.Radius(999), s.Gap(5), s.Align(s.Center),
	).OnClick(onClick).Children(func() {
		a.faceBadge(col, letter)
		ui.Text(descFn).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(colText), s.MaxLines(1))
	})
}

func (a *app) hintPairBtn(key string, descFn func() string, onClick func()) {
	ui.Row().Style(
		stBtn, s.Height(32), s.Padding(0, 9), s.Radius(999), s.Gap(5), s.Align(s.Center),
	).OnClick(onClick).Children(func() {
		a.keycap(key)
		ui.Text(descFn).Style(s.FontSize(11.5), s.TextColor(colTextMuted), s.MaxLines(1))
	})
}

func (a *app) keycap(text string) {
	ui.Box().Style(s.Padding(2, 6), s.Radius(6), s.Background(colKeycapBg)).Children(func() {
		ui.Text(text).Style(s.FontSize(9.5), s.FontWeight(600), s.TextColor(colKeycapText), s.MaxLines(1))
	})
}

func (a *app) drawerLayer(selectedMemo *ui.Memo[*game], colsMemo *ui.Memo[int]) {
	// Backdrop scrim
	ui.Box().Style(stFillAbs, s.Background(colScrim)).OnClick(func() {
		a.closeOverlay()
	})

	drawer := ui.Box().Style(
		s.Position(s.Absolute), s.Top(64), s.Right(16), s.Bottom(16), s.Width(404),
		s.Radius(18), s.Overflow(s.Clip),
		s.BorderWidth(1), s.BorderColor(colHairlineHard),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Color: colPanelShadow}),
		s.Pose(func() s.Transform {
			return s.Transform{X: a.drawerSwipe.offsetX.Get()}
		}),
	)
	drawer.OnPointer(func(ev ui.PointerEvent) {
		a.drawerSwipe.handle(ev, a.closeOverlay)
	})

	drawer.Children(func() {
		ui.Column().Style(stFill, s.Background(colDrawerTint)).Children(func() {
			ui.Dynamic(func() {
				switch a.overlaySig.Get() {
				case overlayGameSettings:
					if sel := selectedMemo.Get(); sel != nil {
						a.gameSettingsDrawer(sel)
					}
				case overlayAppSettings:
					a.appSettingsDrawer(colsMemo)
				case overlayAddGame:
					a.addGameDrawer()
				case overlayCategories:
					a.categoriesDrawer()
				}
			})
		})
	})
}

func (a *app) gameSettingsDrawer(g *game) {
	titleSig := ui.NewSignal(g.cfg.Title)
	exeSig := ui.NewSignal(g.cfg.ExePath)
	workDirSig := ui.NewSignal(g.cfg.WorkDir)
	argsSig := ui.NewSignal(g.cfg.LaunchArgs)
	adminSig := ui.NewSignal(g.cfg.RunAsAdmin)
	favSig := ui.NewSignal(g.cfg.Favorite)

	// Keep local editor signals synced when external actions (gamepad/MCP) update game settings.
	ui.Watch(func() int { return a.gamesRevSig.Get() }, func(_, _ int) {
		titleSig.Set(g.cfg.Title)
		exeSig.Set(g.cfg.ExePath)
		workDirSig.Set(g.cfg.WorkDir)
		argsSig.Set(g.cfg.LaunchArgs)
		adminSig.Set(g.cfg.RunAsAdmin)
		favSig.Set(g.cfg.Favorite)
	})

	// Persist edits from TextInput / Switch widgets back to game config.
	ui.Watch(func() string { return titleSig.Get() }, func(v, _ string) {
		if v != g.cfg.Title {
			g.cfg.Title = v
			saveState(a)
			a.bumpGames()
		}
	})
	ui.Watch(func() string { return exeSig.Get() }, func(v, _ string) {
		if v != g.cfg.ExePath {
			g.cfg.ExePath = v
			saveState(a)
			a.bumpGames()
		}
	})
	ui.Watch(func() string { return workDirSig.Get() }, func(v, _ string) {
		if v != g.cfg.WorkDir {
			g.cfg.WorkDir = v
			saveState(a)
			a.bumpGames()
		}
	})
	ui.Watch(func() string { return argsSig.Get() }, func(v, _ string) {
		if v != g.cfg.LaunchArgs {
			g.cfg.LaunchArgs = v
			saveState(a)
			a.bumpGames()
		}
	})
	ui.Watch(func() bool { return adminSig.Get() }, func(v, _ bool) {
		if v != g.cfg.RunAsAdmin {
			g.cfg.RunAsAdmin = v
			a.playToggleSFX(v)
			saveState(a)
			a.bumpGames()
		}
	})
	ui.Watch(func() bool { return favSig.Get() }, func(v, _ bool) {
		if v != g.cfg.Favorite {
			g.cfg.Favorite = v
			a.playToggleSFX(v)
			saveState(a)
			a.bumpGames()
		}
	})

	// Header
	ui.Row().Style(s.Padding(16, 18, 12, 18), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(38), s.Height(57), s.Radius(6), s.NoShrink(true)).Children(func() {
			cov := ui.NewMemo(func() ui.ImageSource {
				a.gamesRevSig.Get()
				return coverImage(g.activeCover())
			})
			ui.Show(func() bool { return cov.Get() != nil }, func() {
				ui.Image(cov).Fit(ui.Cover).Style(stFillAbs, s.Radius(6))
			}, func() {
				ui.Box().Style(stFill, s.Radius(6), s.Background(colAccent))
			})
		})
		ui.Column().Style(stFlex, s.Gap(2)).Children(func() {
			ui.Text(a.trFn("Game Settings", "游戏设置")).Style(s.FontSize(11), s.TextColor(colTextSub))
			ui.Text(func() string {
				a.gamesRevSig.Get()
				return g.displayTitle()
			}).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colText), s.MaxLines(1))
		})
		ui.Box().Style(stCloseBtn).OnClick(a.closeOverlay).Children(func() {
			ui.Icon(iconClose).Style(s.Width(15), s.Height(15), s.TextColor(colText))
		})
	})
	hairlineH()

	gsSc := ui.ScrollView().Style(stFlex).TrackScroll(a.drawerScroll)
	a.drawerDrag.attach(a.drawerScroll, gsSc)
	gsSc.Children(func() {
		ui.Column().Style(s.Padding(14, 16, 18, 16), s.Gap(10)).Children(func() {
			// Editable game title
			ui.Column().Style(s.Padding(0, 4), s.Gap(6)).Children(func() {
				ui.Text(a.trFn("Game Title", "游戏名称")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted))
				ui.TextInput(titleSig).Placeholder(a.trFn("Enter game title", "输入游戏名称")).Label(a.trFn("Game Title", "游戏名称")).Style(s.FontSize(12.5), s.Radius(8))
			})

			hairlineH()

			// Row 0: Category assignment
			a.drawerRow(func() int { return 0 }, a.trFn("Category", "所属分类"), a.trFn("Assign this game to a category", "自定义该游戏所在分类"), func() {
				ui.Row().Style(stChipBtn, s.Padding(5, 10), s.Radius(8)).OnClick(func() {
					a.adjustGameSetting(g, 0, 1)
				}).Children(func() {
					ui.Text(func() string {
						a.gamesRevSig.Get()
						a.catsRevSig.Get()
						a.langSig.Get()
						return a.categoryLabel(g.cfg.Category)
					}).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(colText))
				})
			})

			// Row 1: Run as admin
			a.drawerRow(func() int { return 1 }, a.trFn("Run as Administrator", "以管理员权限启动"), a.trFn("Launch with Windows UAC elevation", "通过 Windows UAC 提权运行游戏"), func() {
				rohaSwitch(adminSig)
			})

			// Row 2: Favorite
			a.drawerRow(func() int { return 2 }, a.trFn("Favorite", "加入收藏"), a.trFn("Pin this game in the Favorites category", "在收藏分类中快速找到该游戏"), func() {
				rohaSwitch(favSig)
			})

			hairlineH()

			// Executable path
			ui.Column().Style(s.Padding(0, 4), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(a.trFn("Executable (.exe)", "可执行文件 (.exe)")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted), s.Grow(1))
					ui.Text(a.trFn("Auto-detect", "自动探测")).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(colTextMuted), s.Cursor(s.CursorPointer)).OnClick(func() {
						if exe := detectMainExe(g.cfg.WorkDir); exe != "" {
							g.cfg.ExePath = exe
							saveState(a)
							a.bumpGames()
							a.playSFX(sfxActivate)
							a.notify(a.trNow("Detected main executable", "已自动探测主程序"))
						} else {
							a.playSFX(sfxBump)
							a.notify(a.trNow("No executable found in directory", "目录内未探测到主程序"))
						}
					})
					ui.Text(a.trFn("Browse...", "浏览…")).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(colText), s.Cursor(s.CursorPointer)).OnClick(func() {
						a.playSFX(sfxTick)
						a.pickFileAsync(a.trNow("Select Game Executable (.exe)", "选择游戏主程序 (.exe)"), false, []mygo.FileFilter{{Name: a.trNow("Windows Executables", "Windows 程序"), Extensions: []string{"exe", "bat", "lnk"}}}, func(path string) {
							g.cfg.ExePath = path
							if g.cfg.WorkDir == "" {
								g.cfg.WorkDir = filepath.Dir(path)
							}
							saveState(a)
						})
					})
				})
				ui.TextInput(exeSig).Placeholder(`D:\Games\...\game.exe`).Label(a.trFn("Executable", "可执行文件")).Style(s.FontSize(12), s.Radius(8))
			})

			// Working directory
			ui.Column().Style(s.Padding(0, 4), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(a.trFn("Install / Working Dir", "安装 / 工作目录")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted), s.Grow(1))
					ui.Text(a.trFn("Open", "打开")).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(colTextMuted), s.Cursor(s.CursorPointer)).OnClick(func() {
						_ = a.openGameFolder(g)
					})
					ui.Text(a.trFn("Choose Dir...", "选择目录…")).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(colText), s.Cursor(s.CursorPointer)).OnClick(func() {
						a.playSFX(sfxTick)
						a.pickFileAsync(a.trNow("Select Game Install Directory", "选择游戏安装目录"), true, nil, func(path string) {
							g.cfg.WorkDir = path
							saveState(a)
						})
					})
				})
				ui.TextInput(workDirSig).Placeholder(`D:\Games\...`).Label(a.trFn("Install Directory", "安装目录")).Style(s.FontSize(12), s.Radius(8))
			})

			// Launch arguments
			ui.Column().Style(s.Padding(0, 4), s.Gap(6)).Children(func() {
				ui.Text(a.trFn("Launch Arguments", "启动参数")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted))
				ui.TextInput(argsSig).Placeholder(a.trFn("Optional CLI flags, e.g. -dx12", "可选命令行参数，例如：-dx12")).Label(a.trFn("Launch Arguments", "启动参数")).Style(s.FontSize(12), s.Radius(8))
			})

			// Cover picker
			ui.Row().Style(s.Padding(2, 4), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconImage).Style(s.Width(14), s.Height(14), s.TextColor(colTextSub))
				ui.Text(a.trFn("Portrait Cover", "竖版封面图")).Style(s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1))
				ui.Row().Style(stChipBtn, s.Padding(5, 10), s.Radius(8)).OnClick(func() {
					a.playSFX(sfxTick)
					a.pickFileAsync(a.trNow("Select 2:3 Portrait Cover", "选择 2:3 竖版封面图片"), false, []mygo.FileFilter{{Name: a.trNow("Images", "图片"), Extensions: []string{"jpg", "jpeg", "png", "webp"}}}, func(path string) {
						g.cfg.CoverFile = importCoverToLocal(g.id, path)
						saveState(a)
						a.notify(a.trNow("Game cover updated", "已更新游戏封面"))
					})
				}).Children(func() {
					ui.Text(a.trFn("Change Cover", "更换图片")).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(colText))
				})
			})

			hairlineH()

			// Row 3 & Row 4: Reset & Delete actions
			ui.Row().Style(s.Gap(8), s.Padding(2, 0)).Children(func() {
				ui.Row().Style(
					stChipBtn,
					s.Grow(1), s.Height(36), s.Radius(10),
					s.Align(s.Center), s.Justify(s.Center),
					s.When(func() bool { return a.drawerFocusSig.Get() == 3 }, s.BorderWidth(1.5), s.BorderColor(colHairlineHard)),
				).OnClick(func() {
					a.drawerFocusIdx = 3
					a.adjustGameSetting(g, 3, 1)
				}).Children(func() {
					ui.Text(a.trFn("Reset Launch Options", "重置启动选项")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted))
				})

				ui.Row().Style(
					s.Grow(1), s.Height(36), s.Radius(10), s.Gap(5),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					s.Background(func() s.Color {
						if a.confirmDeleteSig.Get() {
							return colDanger
						}
						return colDangerSoft
					}),
					s.When(func() bool { return a.drawerFocusSig.Get() == 4 }, s.BorderWidth(1.5), s.BorderColor(colDanger)),
				).OnClick(func() {
					a.drawerFocusIdx = 4
					a.adjustGameSetting(g, 4, 1)
				}).Children(func() {
					delFg := func() s.Color {
						if a.confirmDeleteSig.Get() {
							return colWhite
						}
						return colDanger
					}
					ui.Icon(iconTrash).Style(s.Width(13), s.Height(13), s.TextColor(delFg))
					ui.Text(func() string {
						if a.confirmDeleteSig.Get() {
							return a.tr("Confirm Delete", "确认删除")
						}
						return a.tr("Delete Game", "删除游戏")
					}).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(delFg))
				})
			})
		})
	})
}

func (a *app) addGameDrawer() {
	ui.Row().Style(s.Padding(16, 18, 12, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(iconPlus).Style(s.Width(17), s.Height(17), s.TextColor(colText))
		ui.Text(a.trFn("Add Game", "添加游戏")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colText), s.Grow(1))
		ui.Box().Style(stCloseBtn).OnClick(a.closeOverlay).Children(func() {
			ui.Icon(iconClose).Style(s.Width(15), s.Height(15), s.TextColor(colText))
		})
	})
	hairlineH()

	addSc := ui.ScrollView().Style(stFlex).TrackScroll(a.drawerScroll)
	a.drawerDrag.attach(a.drawerScroll, addSc)
	addSc.Children(func() {
		ui.Column().Style(s.Padding(16, 18, 20, 18), s.Gap(12)).Children(func() {
			// Live 2:3 cover preview
			ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(74), s.Height(111), s.Radius(9), s.BorderWidth(1), s.BorderColor(colHairline)).Children(func() {
					cov := ui.NewMemo(func() ui.ImageSource {
						return coverImage(a.draftCoverSig.Get())
					})
					ui.Show(func() bool { return cov.Get() != nil }, func() {
						ui.Image(cov).Fit(ui.Cover).Style(stFillAbs, s.Radius(9))
					}, func() {
						ui.Column().Style(stFill, s.Align(s.Center), s.Justify(s.Center), s.Background(colChipBg), s.Radius(9), s.Gap(4)).Children(func() {
							ui.Icon(iconImage).Style(s.Width(20), s.Height(20), s.TextColor(colTextSub))
							ui.Text(a.trFn("2:3 Cover", "2:3 封面")).Style(s.FontSize(10), s.TextColor(colTextSub))
						})
					})
				})
				ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
					ui.Text(a.trFn("Portrait Cover (Optional)", "竖版封面图（可选）")).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(colText))
					ui.Text(a.trFn("2:3 vertical artwork recommended", "建议选择 2:3 竖版海报，未选时使用默认样式")).Style(s.FontSize(11), s.TextColor(colTextSub))
					ui.Row().Style(stChipBtn, s.Padding(6, 12), s.Radius(8), s.Gap(6), s.Align(s.Center)).OnClick(func() {
						a.playSFX(sfxTick)
						a.pickFileAsync(a.trNow("Select Game Cover", "选择游戏封面"), false, []mygo.FileFilter{{Name: a.trNow("Images", "图片"), Extensions: []string{"jpg", "jpeg", "png", "webp"}}}, func(path string) {
							a.draft.coverPath = path
							a.draftCoverSig.Set(path)
						})
					}).Children(func() {
						ui.Icon(iconImage).Style(s.Width(13), s.Height(13), s.TextColor(colText))
						ui.Text(a.trFn("Choose Image", "选择本地图片")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colText))
					})
				})
			})

			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Text(a.trFn("Game Title *", "游戏名称 *")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted))
				ui.TextInput(a.draftTitleSig).Placeholder(a.trFn("e.g. Elden Ring", "例如：艾尔登法环")).Label(a.trFn("Game Title", "游戏名称")).Style(s.FontSize(13), s.Radius(8))
			})

			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					ui.Text(a.trFn("Executable (.exe)", "可执行文件 (.exe)")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted), s.Grow(1))
					ui.Text(a.trFn("Browse...", "浏览文件…")).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(colText), s.Cursor(s.CursorPointer)).OnClick(func() {
						a.playSFX(sfxTick)
						a.pickFileAsync(a.trNow("Select Windows Game Executable", "选择 Windows 游戏主程序"), false, []mygo.FileFilter{{Name: a.trNow("Windows Executables", "Windows 程序"), Extensions: []string{"exe", "bat", "lnk"}}}, func(path string) {
							a.draft.exePath = path
							a.draftExeSig.Set(path)
							if a.draftWorkDirSig.Peek() == "" {
								dir := filepath.Dir(path)
								a.draft.workDir = dir
								a.draftWorkDirSig.Set(dir)
							}
							if strings.TrimSpace(a.draftTitleSig.Peek()) == "" {
								base := filepath.Base(path)
								t := strings.TrimSuffix(base, filepath.Ext(base))
								a.draft.title = t
								a.draftTitleSig.Set(t)
							}
						})
					})
				})
				ui.TextInput(a.draftExeSig).Placeholder(`D:\Games\EldenRing\eldenring.exe`).Label(a.trFn("Executable", "可执行文件")).Style(s.FontSize(12), s.Radius(8))
			})

			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Text(a.trFn("Launch Arguments (Optional)", "启动参数（可选）")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colTextMuted))
				ui.TextInput(a.draftArgsSig).Placeholder(a.trFn("e.g. -dx12", "例如：-dx12")).Label(a.trFn("Launch Arguments", "启动参数")).Style(s.FontSize(12), s.Radius(8))
			})

			ui.Row().Style(s.Padding(8, 10), s.Radius(10), s.Background(colChipBg), s.Align(s.Center)).Children(func() {
				ui.Text(a.trFn("Category", "所属分类")).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(colText), s.Grow(1))
				ui.Row().Style(stChipBtn, s.Padding(5, 10), s.Radius(8), s.Background(colIslandTint)).OnClick(func() {
					if len(a.categories) == 0 {
						return
					}
					cur := a.draftCatSig.Peek()
					idx := 0
					for i, cat := range a.categories {
						if cat.ID == cur {
							idx = i
							break
						}
					}
					next := a.categories[(idx+1)%len(a.categories)].ID
					a.draft.category = next
					a.draftCatSig.Set(next)
					a.playSFX(sfxTab)
				}).Children(func() {
					ui.Text(func() string {
						a.catsRevSig.Get()
						a.langSig.Get()
						return a.categoryLabel(a.draftCatSig.Get())
					}).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(colText))
				})
			})

			ui.Row().Style(s.Padding(8, 10), s.Radius(10), s.Background(colChipBg), s.Align(s.Center)).Children(func() {
				ui.Text(a.trFn("Run as Administrator", "以管理员权限启动")).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(colText), s.Grow(1))
				rohaSwitch(a.draftAdminSig)
			})

			ui.Row().Style(s.Padding(8, 10), s.Radius(10), s.Background(colChipBg), s.Align(s.Center)).Children(func() {
				ui.Text(a.trFn("Favorite", "加入收藏")).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(colText), s.Grow(1))
				rohaSwitch(a.draftFavSig)
			})

			ui.Row().Style(
				s.Height(42), s.Radius(12), s.Gap(7),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(colAccent), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(colAccentHover)),
			).OnClick(func() {
				a.submitAddGame()
			}).Children(func() {
				ui.Icon(iconPlus).Style(s.Width(15), s.Height(15), s.TextColor(colAccentText))
				ui.Text(a.trFn("Add to Library", "添加到游戏库")).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(colAccentText))
			})
		})
	})
}

func (a *app) categoriesDrawer() {
	userCatsMemo := ui.NewMemoFunc(func() []categoryDef {
		a.catsRevSig.Get()
		cp := make([]categoryDef, len(a.categories))
		copy(cp, a.categories)
		return cp
	}, func(x, y []categoryDef) bool {
		return slices.Equal(x, y)
	})

	ui.Row().Style(s.Padding(16, 18, 12, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(iconTag).Style(s.Width(17), s.Height(17), s.TextColor(colText))
		ui.Text(a.trFn("Manage Categories", "分类管理")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colText), s.Grow(1))
		ui.Box().Style(stCloseBtn).OnClick(a.closeOverlay).Children(func() {
			ui.Icon(iconClose).Style(s.Width(15), s.Height(15), s.TextColor(colText))
		})
	})
	hairlineH()

	catDrawerSc := ui.ScrollView().Style(stFlex).TrackScroll(a.drawerScroll)
	a.drawerDrag.attach(a.drawerScroll, catDrawerSc)
	catDrawerSc.Children(func() {
		ui.Column().Style(s.Padding(14, 16, 20, 16), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.newCatNameSig).
					Placeholder(a.trFn("New category name, e.g. Action RPG", "输入新分类名称，例如：动作 RPG")).
					OnSubmit(func() { a.addCategory(a.newCatNameSig.Peek()) }).
					Label(a.trFn("New category name", "新分类名称")).
					Style(s.Grow(1), s.FontSize(12.5), s.Radius(9))
				ui.Row().Style(
					s.Height(34), s.Padding(0, 14), s.Radius(9), s.Gap(4),
					s.Align(s.Center), s.Background(colAccent), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(colAccentHover)),
				).OnClick(func() {
					a.addCategory(a.newCatNameSig.Peek())
				}).Children(func() {
					ui.Icon(iconPlus).Style(s.Width(13), s.Height(13), s.TextColor(colAccentText))
					ui.Text(a.trFn("Create", "新建")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(colAccentText), s.MaxLines(1))
				})
			})

			ui.Text(a.trFn("Built-in \"All\" and \"Favorites\" are fixed; reorder, rename, or remove categories below.", "内置分类「全部」「收藏」固定保留；下方分类支持排序、改名与删除")).Style(s.FontSize(11), s.TextColor(colTextSub))

			ui.For(userCatsMemo, func(c categoryDef) categoryID { return c.ID }, func(cat categoryDef) {
				ui.Column().Style(
					s.Padding(10, 12), s.Radius(11),
					s.Background(colChipBg), s.BorderWidth(1), s.BorderColor(colHairline), s.Gap(8),
				).Children(func() {
					ui.Show(func() bool { return a.editingCatIDSig.Get() == cat.ID }, func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.editingCatNameS).
								OnSubmit(func() { a.renameCategory(cat.ID, a.editingCatNameS.Peek()) }).
								Label(a.trFn("Rename category", "重命名分类")).
								Style(s.Grow(1), s.FontSize(12.5), s.Radius(7))
							ui.Box().Style(
								s.Padding(5, 10), s.Radius(7), s.Background(colAccent), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								a.renameCategory(cat.ID, a.editingCatNameS.Peek())
							}).Children(func() {
								ui.Text(a.trFn("Save", "保存")).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(colAccentText))
							})
						})
					}, func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Column().Style(stFlex, s.Gap(1)).Children(func() {
								ui.Text(func() string {
									a.catsRevSig.Get()
									a.langSig.Get()
									return a.categoryLabel(cat.ID)
								}).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(colText), s.MaxLines(1))
								ui.Text(func() string {
									a.gamesRevSig.Get()
									n := a.categoryCount(cat.ID)
									if a.isZHReactive() {
										return fmt.Sprintf("%d 款游戏", n)
									}
									if n == 1 {
										return "1 game"
									}
									return fmt.Sprintf("%d games", n)
								}).Style(s.FontSize(11), s.TextColor(colTextSub))
							})

							ui.Box().Style(stChipBtn, s.Padding(5, 9), s.Radius(7), s.Background(colIslandTint)).OnClick(func() {
								a.editingCatID = cat.ID
								a.editingCatName = a.categoryLabel(cat.ID)
								a.playSFX(sfxTick)
								a.syncUI()
							}).Children(func() {
								ui.Text(a.trFn("Rename", "改名")).Style(s.FontSize(11), s.TextColor(colTextMuted))
							})

							findIdx := func() int {
								for i, item := range a.categories {
									if item.ID == cat.ID {
										return i
									}
								}
								return -1
							}

							ui.Box().Style(stBtn, s.Width(30), s.Height(30), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Background(colIslandTint)).OnClick(func() {
								a.moveCategory(findIdx(), -1)
							}).Children(func() {
								ui.Icon(iconUp).Style(s.Width(13), s.Height(13), s.TextColor(colTextMuted))
							})

							ui.Box().Style(stBtn, s.Width(30), s.Height(30), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Background(colIslandTint)).OnClick(func() {
								a.moveCategory(findIdx(), 1)
							}).Children(func() {
								ui.Icon(iconDown).Style(s.Width(13), s.Height(13), s.TextColor(colTextMuted))
							})

							ui.Box().Style(s.Width(30), s.Height(30), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Background(colDangerSoft), s.Cursor(s.CursorPointer)).OnClick(func() {
								a.deleteCategory(cat.ID)
							}).Children(func() {
								ui.Icon(iconTrash).Style(s.Width(13), s.Height(13), s.TextColor(colDanger))
							})
						})
					})
				})
			})
		})
	})
}

func (a *app) appSettingsDrawer(colsMemo *ui.Memo[int]) {
	// Side-effects when widgets edit signals directly
	ui.Watch(func() bool { return a.fullscreenSig.Get() }, func(v, _ bool) {
		if v != a.fullscreen {
			a.setFullScreen(v)
		}
	})
	ui.Watch(func() float64 { return a.blurRadiusSig.Get() }, func(v, _ float64) {
		if int(v) != int(a.blurRadius) {
			if int(v) < int(a.blurRadius) {
				a.playSFX(sfxTickDown)
			} else {
				a.playSFX(sfxTick)
			}
			a.blurRadius = v
			saveState(a)
		} else {
			a.blurRadius = v
		}
	})
	ui.Watch(func() bool { return a.soundEnabledSig.Get() }, func(v, _ bool) {
		if v != a.soundEnabled {
			a.soundEnabled = v
			a.sfx.setEnabled(v)
			if v {
				a.playSFX(sfxToggleOn)
			}
			saveState(a)
		}
	})
	ui.Watch(func() float64 { return a.soundVolumeSig.Get() }, func(v, _ float64) {
		if int(v*20) != int(a.soundVolume*20) {
			a.sfx.setVolume(v)
			if int(v*20) < int(a.soundVolume*20) {
				a.playSFX(sfxTickDown)
			} else {
				a.playSFX(sfxTick)
			}
			a.soundVolume = v
			saveState(a)
		} else {
			a.soundVolume = v
		}
	})
	ui.Watch(func() bool { return a.minimizeSig.Get() }, func(v, _ bool) {
		if v != a.minimizeOnLaunch {
			a.minimizeOnLaunch = v
			a.playToggleSFX(v)
			saveState(a)
		}
	})
	ui.Watch(func() bool { return a.trayEnabledSig.Get() }, func(v, _ bool) {
		if v != a.trayEnabled {
			a.setTrayEnabled(v)
		}
	})
	ui.Watch(func() bool { return a.mcpEnabledSig.Get() }, func(v, _ bool) {
		if v != a.mcpEnabled {
			a.setMCPEnabled(v)
			a.playToggleSFX(v)
		}
	})

	rowIdx := func(r appSettingRow) func() int {
		return func() int {
			a.columnModeSig.Get()
			return a.appSettingRowIndex(r)
		}
	}

	ui.Row().Style(s.Padding(16, 18, 12, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(iconSettings).Style(s.Width(17), s.Height(17), s.TextColor(colText))
		ui.Text(a.trFn("Global Settings", "全局设置")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colText), s.Grow(1))
		ui.Box().Style(stCloseBtn).OnClick(a.closeOverlay).Children(func() {
			ui.Icon(iconClose).Style(s.Width(15), s.Height(15), s.TextColor(colText))
		})
	})
	hairlineH()

	appSetSc := ui.ScrollView().Style(stFlex).TrackScroll(a.drawerScroll)
	a.drawerDrag.attach(a.drawerScroll, appSetSc)
	appSetSc.Children(func() {
		ui.Column().Style(s.Padding(14, 16, 18, 16), s.Gap(8)).Children(func() {
			// Theme: Light (Default) / Dark
			a.drawerRow(rowIdx(setRowTheme), a.trFn("Appearance", "外观主题"), a.trFn("Light by default, toggle Light / Dark", "默认亮色，支持亮色 / 暗色切换"), func() {
				ui.Row().Style(s.Padding(3), s.Radius(9), s.Gap(3), s.Background(colKeycapBg)).Children(func() {
					a.themeSegBtn(false, a.trFn("Light", "亮色"), iconSun)
					a.themeSegBtn(true, a.trFn("Dark", "暗色"), iconMoon)
				})
			})

			// Language: English (Default) / Simplified Chinese
			a.drawerRow(rowIdx(setRowLanguage), a.trFn("Language", "界面语言"), a.trFn("Switch between English and Simplified Chinese", "支持英文 / 简体中文实时切换"), func() {
				ui.Row().Style(s.Padding(3), s.Radius(9), s.Gap(3), s.Background(colKeycapBg)).Children(func() {
					a.langSegBtn(langEN, "English")
					a.langSegBtn(langZH, "中文")
				})
			})

			// Fullscreen mode toggle
			a.drawerRow(rowIdx(setRowFullScreen), a.trFn("Fullscreen Mode", "全屏模式"), a.trFn("Ideal for streaming & big screens (F11 / Alt+Enter)", "切换全屏显示，适合串流与大屏 (F11 / Alt+Enter)"), func() {
				rohaSwitch(a.fullscreenSig)
			})

			// Cover grid column mode: Dynamic (default) / Fixed
			a.drawerRow(rowIdx(setRowColumnMode), a.trFn("Cover Columns", "封面列数"), func() string {
				zh := a.isZHReactive()
				if a.columnModeSig.Get() == columnModeFixed {
					if zh {
						return fmt.Sprintf("固定为每行 %d 列显示", a.fixedColsSig.Get())
					}
					return fmt.Sprintf("Locked to %d columns per row", a.fixedColsSig.Get())
				}
				if zh {
					return fmt.Sprintf("按窗口宽度自动排布（当前 %d 列）", colsMemo.Get())
				}
				return fmt.Sprintf("Auto-fit to window width (%d cols)", colsMemo.Get())
			}, func() {
				ui.Row().Style(s.Padding(3), s.Radius(9), s.Gap(3), s.Background(colKeycapBg)).Children(func() {
					a.colModeSegBtn(columnModeDynamic, a.trFn("Dynamic", "动态"))
					a.colModeSegBtn(columnModeFixed, a.trFn("Fixed", "固定"))
				})
			})

			// Fixed column count stepper
			ui.Show(func() bool { return a.columnModeSig.Get() == columnModeFixed }, func() {
				a.drawerRow(rowIdx(setRowFixedColumns), a.trFn("Fixed Columns", "固定列数"), func() string {
					if a.isZHReactive() {
						return fmt.Sprintf("范围 %d ~ %d 列，默认 4 列", minFixedColumns, maxFixedColumns)
					}
					return fmt.Sprintf("Range %d–%d columns, default 4", minFixedColumns, maxFixedColumns)
				}, func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Box().Style(
							stChipBtn, s.Width(32), s.Height(32), s.Radius(8),
							s.Align(s.Center), s.Justify(s.Center),
						).OnClick(func() { a.adjustFixedColumns(-1) }).Children(func() {
							ui.Text("−").Style(s.FontSize(15), s.FontWeight(600), s.TextColor(colText))
						})
						ui.Box().Style(s.Width(48), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(func() string {
								if a.isZHReactive() {
									return fmt.Sprintf("%d 列", a.fixedColsSig.Get())
								}
								return fmt.Sprintf("%d cols", a.fixedColsSig.Get())
							}).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(colText), s.MaxLines(1))
						})
						ui.Box().Style(
							stChipBtn, s.Width(32), s.Height(32), s.Radius(8),
							s.Align(s.Center), s.Justify(s.Center),
						).OnClick(func() { a.adjustFixedColumns(1) }).Children(func() {
							ui.Text("+").Style(s.FontSize(15), s.FontWeight(600), s.TextColor(colText))
						})
					})
				})
			})

			// Backdrop blur intensity
			a.drawerRow(rowIdx(setRowBlurRadius), a.trFn("Backdrop Blur", "背景封面模糊"), func() string {
				if a.isZHReactive() {
					return fmt.Sprintf("当前强度 %d px", int(a.blurRadiusSig.Get()))
				}
				return fmt.Sprintf("Blur radius %d px", int(a.blurRadiusSig.Get()))
			}, func() {
				ui.Slider(a.blurRadiusSig, 10, 56).Style(s.Width(130))
			})

			// Steam UI SFX toggle
			a.drawerRow(rowIdx(setRowSoundEnabled), a.trFn("Steam UI Sounds", "Steam 操作提示音"), a.trFn("Steam Big Picture tactile sound effects", "使用 Steam 大屏原版交互音效"), func() {
				rohaSwitch(a.soundEnabledSig)
			})

			// Volume
			a.drawerRow(rowIdx(setRowSoundVolume), a.trFn("Sound Volume", "提示音量"), func() string {
				if a.isZHReactive() {
					return fmt.Sprintf("当前音量 %d%%", int(a.soundVolumeSig.Get()*100+0.5))
				}
				return fmt.Sprintf("Volume %d%%", int(a.soundVolumeSig.Get()*100+0.5))
			}, func() {
				ui.Slider(a.soundVolumeSig, 0.1, 1.0).Style(s.Width(130))
			})

			// Minimize on launch
			a.drawerRow(rowIdx(setRowMinimizeOnLaunch), a.trFn("Minimize on Launch", "启动游戏后最小化"), a.trFn("Automatically restore when the game exits", "游戏退出后自动恢复启动器窗口"), func() {
				rohaSwitch(a.minimizeSig)
			})

			// System tray residency
			a.drawerRow(rowIdx(setRowTray), a.trFn("System Tray Residency", "系统托盘常驻"), a.trFn("Hide to system tray on close; click tray icon to wake", "关闭窗口时隐藏到系统托盘，点击托盘图标快速唤醒"), func() {
				rohaSwitch(a.trayEnabledSig)
			})

			hairlineH()

			// Built-in MCP server
			a.drawerRow(rowIdx(setRowMCP), a.trFn("Built-in MCP Server", "内置 MCP 服务"), func() string {
				a.mcpEnabledSig.Get()
				zh := a.isZHReactive()
				if a.mcp != nil {
					if running, mcpURL, mcpErr := a.mcp.status(); running {
						return mcpURL
					} else if mcpErr != "" {
						if zh {
							return "启动失败：" + mcpErr
						}
						return "Start failed: " + mcpErr
					}
				}
				if zh {
					return fmt.Sprintf("已关闭 (端口 %d)", a.mcpPort)
				}
				return fmt.Sprintf("Disabled (port %d)", a.mcpPort)
			}, func() {
				rohaSwitch(a.mcpEnabledSig)
			})

			hairlineH()

			// Manage categories shortcut
			a.drawerRow(rowIdx(setRowCategories), a.trFn("Manage Categories", "分类管理"), func() string {
				a.catsRevSig.Get()
				n := len(a.categories)
				if a.isZHReactive() {
					return fmt.Sprintf("已配置 %d 个游戏分类", n)
				}
				return fmt.Sprintf("%d categories configured", n)
			}, func() {
				ui.Row().Style(stChipBtn, s.Padding(6, 12), s.Radius(8)).OnClick(a.openCategories).Children(func() {
					ui.Text(a.trFn("Manage", "管理")).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(colText))
				})
			})

			// Add game shortcut
			a.drawerRow(rowIdx(setRowAddGame), a.trFn("Add Local Game", "添加本地游戏"), a.trFn("Manually import a native Windows game & cover", "手动导入 Windows 原生游戏与封面"), func() {
				ui.Row().Style(
					s.Padding(6, 12), s.Radius(8), s.Background(colAccent), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(colAccentHover)),
				).OnClick(a.openAddGame).Children(func() {
					ui.Text(a.trFn("Add", "添加")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(colAccentText))
				})
			})
		})
	})
}

func (a *app) langSegBtn(lang, label string) {
	isActive := func() bool { return a.langSig.Get() == lang }
	ui.Row().Style(
		s.Padding(5, 11), s.Radius(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.When(isActive, s.Background(colAccent)),
	).OnClick(func() {
		a.setLanguage(lang)
	}).Children(func() {
		ui.Text(label).Style(
			s.FontSize(11.5), s.FontWeight(600),
			s.TextColor(func() s.Color {
				if isActive() {
					return colAccentText
				}
				return colTextMuted
			}),
			s.MaxLines(1),
		)
	})
}

func (a *app) colModeSegBtn(mode string, labelFn func() string) {
	isActive := func() bool { return a.columnModeSig.Get() == mode }
	ui.Row().Style(
		s.Padding(5, 11), s.Radius(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.When(isActive, s.Background(colAccent)),
	).OnClick(func() {
		a.setColumnMode(mode)
	}).Children(func() {
		ui.Text(labelFn).Style(
			s.FontSize(11.5), s.FontWeight(600),
			s.TextColor(func() s.Color {
				if isActive() {
					return colAccentText
				}
				return colTextMuted
			}),
			s.MaxLines(1),
		)
	})
}

func (a *app) themeSegBtn(isDark bool, labelFn func() string, ico *ui.SVG) {
	isActive := func() bool { return a.darkSig.Get() == isDark }
	ui.Row().Style(
		s.Padding(5, 10), s.Radius(7), s.Gap(4), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.When(isActive, s.Background(colAccent)),
	).OnClick(func() {
		if a.dark != isDark {
			a.dark = isDark
			a.drawerFocusIdx = 0
			a.playToggleSFX(a.dark)
			saveState(a)
			a.syncUI()
		}
	}).Children(func() {
		fg := func() s.Color {
			if isActive() {
				return colAccentText
			}
			return colTextMuted
		}
		ui.Icon(ico).Style(s.Width(12), s.Height(12), s.TextColor(fg))
		ui.Text(labelFn).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(fg), s.MaxLines(1))
	})
}

func (a *app) drawerRow(idxFn func() int, titleFn func() string, subFn func() string, control func()) {
	focused := func() bool {
		idx := idxFn()
		return idx >= 0 && a.drawerFocusSig.Get() == idx
	}
	ui.Row().Style(
		s.Padding(10, 12), s.Radius(11), s.Gap(12), s.Align(s.Center),
		s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if focused() {
				return colHairlineHard
			}
			return s.Transparent
		}),
		s.When(focused, s.Background(colFocusRowBg)),
	).OnHover(func(in bool) {
		if in {
			if idx := idxFn(); idx >= 0 {
				a.drawerFocusIdx = idx
				a.drawerFocusSig.Set(idx)
			}
		}
	}).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(titleFn).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(colText))
			ui.Text(subFn).Style(s.FontSize(11), s.TextColor(colTextSub), s.MaxLines(1))
		})
		control()
	})
}

type switchTween struct {
	from, to, shown float32
	start           time.Time
	turned          bool
}

func newSwitchTween(on bool) *switchTween {
	var v float32
	if on {
		v = 1
	}
	return &switchTween{from: v, to: v, shown: v}
}

func (k *switchTween) set(on bool) {
	var to float32
	if on {
		to = 1
	}
	if to == k.to {
		return
	}
	k.from, k.to, k.turned = k.shown, to, true
}

func (k *switchTween) at(p *ui.Painter, d time.Duration) float32 {
	if k.turned {
		k.turned, k.start = false, p.Now()
	}
	el := p.Now().Sub(k.start)
	if k.from == k.to || el >= d || p.ReduceMotion() {
		k.from, k.shown = k.to, k.to
		return k.to
	}
	f := float32(el) / float32(d)
	f = 1 - (1-f)*(1-f)*(1-f)
	p.AnimationFrame()
	k.shown = k.from + (k.to-k.from)*f
	return k.shown
}

// rohaSwitch renders a high-contrast, GPU-painted toggle switch designed for
// both light and dark frosted-glass surfaces (emerald luminous ON track,
// crisp I / O state indicators, smooth ease-out thumb glide & press stretch).
func rohaSwitch(on *ui.Signal[bool]) ui.Element {
	el := ui.SwitchBase(on).Style(
		s.Width(44), s.Height(24), s.Radius(999),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
	)
	tw := newSwitchTween(on.Peek())

	el.Draw(func(p *ui.Painter, r ui.Rect) {
		dark := p.Theme().Dark
		hovered := p.Hovered()
		pressed := p.Pressed()
		pos := tw.at(p, 160*time.Millisecond)
		rad := r.H / 2

		// 1. Subtle emerald outer glow when ON (makes dark-mode active state unmistakable).
		if pos > 0.02 {
			if dark {
				p.Shadow(r, rad, 0, 0, 10, 0, s.RGBA(34, 197, 94, 0.42*pos))
			} else {
				p.Shadow(r, rad, 0, 2, 6, 0, s.RGBA(22, 163, 74, 0.22*pos))
			}
		}

		// 2. Track fill with smooth OFF -> ON color blend + subtle top satin sheen.
		var offFill, onFill, offBorder, onBorder s.Color
		if dark {
			offFill = s.RGBA(255, 255, 255, 0.11)
			if hovered {
				offFill = s.RGBA(255, 255, 255, 0.17)
			}
			onFill = s.RGB(34, 197, 94)
			if hovered {
				onFill = s.RGB(48, 214, 108)
			}
			offBorder = s.RGBA(255, 255, 255, 0.18)
			onBorder = s.RGBA(134, 239, 172, 0.58)
		} else {
			offFill = s.RGBA(18, 24, 40, 0.15)
			if hovered {
				offFill = s.RGBA(18, 24, 40, 0.21)
			}
			onFill = s.RGB(22, 163, 74)
			if hovered {
				onFill = s.RGB(18, 148, 66)
			}
			offBorder = s.RGBA(18, 24, 40, 0.13)
			onBorder = s.RGBA(15, 118, 54, 0.30)
		}

		p.Fill(r, offFill.Mix(onFill, pos), rad)
		if pos > 0.04 {
			p.FillGradient(r, ui.LinearGradient{
				Stops: []ui.GradientStop{
					{Color: s.RGBA(255, 255, 255, 0.18*pos), At: 0},
					{Color: s.RGBA(0, 0, 0, 0.09*pos), At: 1},
				},
				Angle: 180,
			}, rad)
		}
		if pos < 0.96 {
			if dark {
				p.InsetShadow(r, rad, 0, 1, 2.5, 0, s.RGBA(0, 0, 0, 0.34*(1-pos)))
			} else {
				p.InsetShadow(r, rad, 0, 1, 2, 0, s.RGBA(16, 22, 38, 0.10*(1-pos)))
			}
		}
		p.Border(r, offBorder.Mix(onBorder, pos), 1, rad)

		// 3. Tactile state indicators inside track: crisp "I" when ON, subtle "O" when OFF.
		if pos > 0.35 {
			a := (pos - 0.35) / 0.65
			bar := ui.Rect{X: r.X + 10.5, Y: r.Y + (r.H-8)/2, W: 2, H: 8}
			p.Fill(bar, s.RGBA(255, 255, 255, 0.94*a), 1)
		}
		if pos < 0.65 {
			a := (0.65 - pos) / 0.65
			ring := ui.Rect{X: r.X + r.W - 14.5, Y: r.Y + (r.H-7)/2, W: 7, H: 7}
			ringCol := s.RGBA(18, 24, 40, 0.30*a)
			if dark {
				ringCol = s.RGBA(255, 255, 255, 0.36*a)
			}
			p.Border(ring, ringCol, 1.3, 3.5)
		}

		// 4. Sculpted thumb knob with press stretch & high-contrast separation.
		const pad = float32(3)
		d := r.H - 2*pad
		kw := d
		if pressed {
			kw = d + 3.5
		}
		travel := r.W - 2*pad - kw
		knob := ui.Rect{
			X: r.X + pad + pos*travel,
			Y: r.Y + pad,
			W: kw,
			H: d,
		}
		if dark {
			p.Shadow(knob, d/2, 0, 1.5, 4.5, 0, s.RGBA(0, 0, 0, 0.48))
			knobCol := s.RGB(196, 206, 222).Mix(s.RGB(255, 255, 255), pos)
			p.Fill(knob, knobCol, d/2)
			p.Border(knob, s.RGBA(255, 255, 255, 0.14+0.26*pos), 0.75, d/2)
		} else {
			p.Shadow(knob, d/2, 0, 1.5, 3.5, 0, s.RGBA(16, 22, 38, 0.28))
			p.Fill(knob, s.RGB(255, 255, 255), d/2)
			p.Border(knob, s.RGBA(18, 24, 40, 0.08), 0.75, d/2)
		}
	})

	ui.Effect(func() {
		tw.set(on.Get())
		el.Repaint()
	})
	return el
}
