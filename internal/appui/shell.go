package appui

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
	"github.com/WinterChocolates/Arknights-Gacha/locales"
)

func (a *App) shellView() core.Node {
	cx := a.cx
	mainRow := core.HStack(core.Style{
		Width:    core.Pct(100),
		Height:   core.Pct(100),
		FlexGrow: 1,
	}, a.sidebarRail(), a.mainColumn())

	return core.View{
		Style: core.Style{
			Direction:  core.Column,
			Width:      core.Pct(100),
			Height:     core.Pct(100),
			Background: core.ColorBackground,
		},
		Children: []core.Node{
			mainRow,
			a.addAccountDialog(),
			ui.Toasts{
				Toaster:    a.toaster,
				Placement:  ui.ToastBottomEnd,
				CloseLabel: locales.ToastClose(cx),
				TestID:     "toasts",
			},
		},
	}
}

func (a *App) sidebarRail() core.Node {
	cx := a.cx
	logo := core.View{
		Style: core.Style{
			Width:          core.Pt(40),
			Height:         core.Pt(40),
			CornerRadius:   12,
			Background:     ui.Alpha(core.ColorAccent, 0.14),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Margin:         core.Edges{Bottom: 8},
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: lucide.Sparkles,
				Label:   locales.AppLogoLabel(cx),
				Style:   core.Style{Width: core.Pt(20), Height: core.Pt(20), Color: core.ColorAccent},
			},
		},
	}

	navButton := func(key string, icon func() *core.SVG, label, testID string) ui.IconButton {
		return ui.IconButton{
			Icon:     icon,
			Label:    label,
			Size:     40,
			IconSize: 20,
			Selected: func() bool { return a.page.Get() == key },
			OnPress:  func() { a.page.Set(key) },
			TestID:   testID,
		}
	}

	return core.View{
		Style: core.Style{
			Direction:   core.Column,
			Width:       core.Pt(64),
			Padding:     core.Symmetric(12, 0),
			Gap:         10,
			AlignItems:  core.AlignCenter,
			Background:  core.ColorSurface,
			BorderWidth: 1,
			BorderColor: core.ColorBorder,
		},
		Children: []core.Node{
			logo,
			navButton("stats", lucide.ChartPie, locales.NavStats(cx), "nav-stats"),
			navButton("records", lucide.ScrollText, locales.NavRecords(cx), "nav-records"),
			navButton("settings", lucide.Settings, locales.NavSettings(cx), "nav-settings"),
		},
	}
}

func (a *App) mainColumn() core.Node {
	return core.View{
		Style: core.Style{
			Direction:  core.Column,
			FlexGrow:   1,
			FlexShrink: core.Shrink(1),
			Height:     core.Pct(100),
		},
		Children: []core.Node{
			a.topBar(),
			a.syncSection(),
			a.mainScroll(),
		},
	}
}

func (a *App) topBar() core.Node {
	cx := a.cx

	accountSelect := ui.Select[string]{
		TestID:          "account-select",
		Label:           locales.AccountFieldLabel(cx),
		PlaceholderFunc: func() string { return locales.SelectAccount(cx) },
		OptionsFunc: func() []ui.Option[string] {
			accs := a.accounts.Get()
			opts := make([]ui.Option[string], 0, len(accs))
			for _, acc := range accs {
				nick := acc.NickName
				if acc.Channel == gacha.ChannelBilibili {
					nick += "（" + locales.ChannelBilibili(cx) + "）"
				}
				opts = append(opts, ui.Option[string]{Value: acc.UID, Label: fmt.Sprintf("%s · %s", nick, acc.UID)})
			}
			return opts
		},
		Value:    func() string { return a.currentUID.Get() },
		OnChange: a.SelectAccount,
		Disabled: func() bool { return len(a.accounts.Get()) == 0 },
		Style:    core.Style{Width: core.Pt(256)},
	}

	metaNode := core.Dynamic(func(*core.Scope) core.Node {
		acc := a.currentAccount()
		if acc == nil {
			return core.View{}
		}
		return core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, Wrap: core.Wrap}, channelBadge(cx, acc.Channel),
			core.Text{
				Content: fmt.Sprintf("%d %s · %s %s", acc.RecordCount, locales.RecordCountUnit(cx), locales.LastSyncPrefix(cx), gacha.FormatRelative(acc.LastSyncAt, time.Now())),
				Style:   core.Style{FontSize: 12, Color: core.ColorTextMuted},
			})
	})

	moreMenu := core.Dynamic(func(*core.Scope) core.Node {
		if a.currentUID.Get() == "" {
			return ui.Button{
				Icon:     lucide.ChevronDown,
				Variant:  ui.ButtonSecondary,
				Label:    locales.SyncMoreOptions(cx),
				Disabled: func() bool { return true },
				TestID:   "sync-more-trigger",
			}
		}
		return ui.Menu{
			TestID: "sync-more-menu",
			Label:  locales.SyncMoreOptions(cx),
			Trigger: ui.Button{
				Icon:    lucide.ChevronDown,
				Variant: ui.ButtonSecondary,
				Label:   locales.SyncMoreOptions(cx),
				TestID:  "sync-more-trigger",
			},
			Children: []core.Node{
				ui.MenuItem{
					Text:     locales.SyncFull(cx),
					Icon:     lucide.RefreshCw,
					TestID:   "menu-sync-full",
					OnSelect: func() { a.StartSync(gacha.ModeFull) },
				},
				ui.MenuItem{
					Text:     locales.RefreshAccounts(cx),
					Icon:     lucide.RotateCw,
					TestID:   "menu-refresh-accounts",
					OnSelect: func() { a.RefreshAccounts() },
				},
			},
		}
	})

	cancelBtn := core.Dynamic(func(*core.Scope) core.Node {
		if a.running.Get() {
			return ui.Button{
				Text:    locales.Cancel(cx),
				Variant: ui.ButtonDanger,
				TestID:  "sync-cancel-btn",
				OnPress: a.CancelSync,
			}
		}
		return core.View{}
	})

	row1 := core.HStack(core.Style{Gap: 12, Wrap: core.Wrap, AlignItems: core.AlignCenter},
		accountSelect,
		ui.Button{
			Text:    locales.AddAccount(cx),
			Icon:    lucide.Plus,
			Variant: ui.ButtonSecondary,
			TestID:  "add-account-btn",
			OnPress: a.OpenAddModal,
		},
		metaNode,
		core.Spacer(),
		ui.Button{
			Text:    locales.SyncIncremental(cx),
			Icon:    lucide.Download,
			Variant: ui.ButtonPrimary,
			TestID:  "sync-inc-btn",
			Busy:    func() bool { return a.running.Get() },
			Disabled: func() bool {
				return a.currentUID.Get() == "" || a.running.Get()
			},
			OnPress: func() { a.StartSync(gacha.ModeIncremental) },
		},
		moreMenu,
		cancelBtn,
	)

	return core.View{
		Style: core.Style{
			Direction:   core.Column,
			Padding:     core.Symmetric(10, 16),
			Gap:         8,
			BorderWidth: 1,
			BorderColor: core.ColorBorder,
			Background:  core.ColorSurface,
		},
		Children: []core.Node{row1},
	}
}

func (a *App) syncSection() core.Node {
	cx := a.cx

	return core.Dynamic(func(*core.Scope) core.Node {
		p := a.progress.Get()
		r := a.result.Get()
		se := a.syncErr.Get()
		if p == nil && r == nil && se == "" {
			return core.View{}
		}

		children := make([]core.Node, 0, 4)
		if p != nil {
			children = append(children, ui.Progress{
				Value: func() float32 {
					cur := a.progress.Get()
					if cur == nil {
						return 0
					}
					return float32(gacha.ProgressPercent(*cur))
				},
				Label:  locales.SyncIncremental(cx),
				TestID: "sync-progress",
				Style:  core.Style{Width: core.Pct(100)},
			})

			muted12 := core.Style{FontSize: 12, Color: core.ColorTextMuted}
			rowChildren := []core.Node{
				core.Text{
					Content: fmt.Sprintf("%s · %s", phaseLabel(cx, p.Phase), p.Message),
					TestID:  "sync-message",
					Style:   muted12,
				},
			}
			if p.CategoryName != "" {
				rowChildren = append(rowChildren, core.Text{
					Content: fmt.Sprintf("%s %s（%d/%d）", locales.CatLabel(cx), p.CategoryName, p.CategoryIndex, p.TotalCategories),
					Style:   muted12,
				})
			}
			if p.Page > 0 {
				rowChildren = append(rowChildren, core.Text{
					Content: fmt.Sprintf("%s %d %s", locales.PagePrefix(cx), p.Page, locales.PageUnit(cx)),
					Style:   muted12,
				})
			}
			rowChildren = append(rowChildren, core.Text{
				Content: fmt.Sprintf("%s %d %s", locales.AddedPrefix(cx), p.Added, locales.RecordUnit(cx)),
				Style:   muted12,
			})
			if p.Fetched > 0 {
				rowChildren = append(rowChildren, core.Text{
					Content: fmt.Sprintf("%s %d %s", locales.FetchedPrefix(cx), p.Fetched, locales.RecordUnit(cx)),
					Style:   muted12,
				})
			}
			children = append(children, core.HStack(core.Style{Gap: 8, Wrap: core.Wrap, AlignItems: core.AlignCenter}, rowChildren...))
		}

		if r != nil {
			resChildren := []core.Node{
				statusBadge(cx, r.Status),
				core.Text{
					Content: fmt.Sprintf("%s %d %s · %s %s", locales.ResultAddedPrefix(cx), r.Added, locales.RecordUnit(cx), locales.DurationPrefix(cx), gacha.FormatDuration(r.DurationMS)),
					Style:   core.Style{FontSize: 12, Color: core.ColorTextMuted},
				},
			}
			if len(r.FailedCategories) > 0 {
				resChildren = append(resChildren, core.Text{
					Content: locales.FailedPoolsPrefix(cx) + strings.Join(r.FailedCategories, "、"),
					Style:   core.Style{FontSize: 12, Color: core.ColorTextMuted},
				})
			}
			children = append(children, core.HStack(core.Style{Gap: 8, Wrap: core.Wrap, AlignItems: core.AlignCenter}, resChildren...))
		}

		if se != "" {
			children = append(children, core.Text{
				Content: se,
				TestID:  "sync-error",
				Style:   core.Style{Color: core.ColorDanger, FontSize: 12},
			})
		}

		return core.View{
			Style: core.Style{
				Direction:   core.Column,
				Padding:     core.Symmetric(6, 16),
				Gap:         6,
				Background:  core.ColorSurface,
				BorderWidth: 1,
				BorderColor: core.ColorBorder,
			},
			Children: children,
		}
	})
}

func (a *App) mainScroll() core.Node {
	return ui.ScrollView{
		TestID:       "main-scroll",
		Style:        core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
		ContentStyle: core.Style{Padding: core.All(20), Gap: 16},
		Children: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node {
				var page core.Node
				switch a.page.Get() {
				case "records":
					page = a.recordsPage()
				case "settings":
					page = a.settingsPage()
				default:
					page = a.statsPage()
				}
				return core.View{
					Style: core.Style{
						MaxWidth:  core.Pt(1152),
						Width:     core.Pct(100),
						Direction: core.Column,
						Gap:       16,
					},
					Children: []core.Node{page},
				}
			}),
		},
	}
}
