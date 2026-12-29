package appui

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
	"github.com/WinterChocolates/Arknights-Gacha/locales"
)

func (a *App) resetModalSignals() {
	a.modalToken.Set("")
	a.modalStage.Set("token")
	a.modalBindings.Set([]gacha.BindingOption{})
	a.modalSelectedUID.Set("")
	a.modalBusy.Set(false)
	a.modalErr.Set("")
}

func (a *App) OpenAddModal() {
	a.mu.Lock()
	if a.probeCancel != nil {
		a.probeCancel()
		a.probeCancel = nil
	}
	if a.addCancel != nil {
		a.addCancel()
		a.addCancel = nil
	}
	a.mu.Unlock()
	a.resetModalSignals()
	a.addOpen.Set(true)
}

func (a *App) CloseAddModal() {
	a.mu.Lock()
	if a.probeCancel != nil {
		a.probeCancel()
		a.probeCancel = nil
	}
	if a.addCancel != nil {
		a.addCancel()
		a.addCancel = nil
	}
	a.mu.Unlock()
	a.modalBusy.Set(false)
	a.addOpen.Set(false)
}

func (a *App) addAccountDialog() core.Node {
	cx := a.cx

	stageBody := core.Dynamic(func(*core.Scope) core.Node {
		if a.modalStage.Get() == "pick" {
			bindings := a.modalBindings.Get()
			radios := make([]core.Node, 0, len(bindings))
			for _, b := range bindings {
				b := b
				label := b.NickName + " · UID " + b.UID + " · " + channelName(cx, b.Channel)
				if b.IsDefault {
					label += " · " + locales.DefaultBadge(cx)
				}
				radios = append(radios, ui.Radio{
					Text: label,
					Checked: func() bool {
						return a.modalSelectedUID.Get() == b.UID
					},
					OnChange: func(checked bool) {
						if checked {
							a.modalSelectedUID.Set(b.UID)
						}
					},
					TestID: "binding-" + b.UID,
				})
			}
			return core.VStack(core.Style{Gap: 8, Width: core.Pct(100)},
				core.Text{Content: locales.PickRolePrompt(cx), Style: core.Style{FontSize: 13}},
				ui.RadioGroup{Children: radios, Label: locales.PickRolePrompt(cx)},
			)
		}

		linkStyle := core.Style{FontSize: 12}
		textStyle := core.Style{FontSize: 12, Color: core.ColorTextMuted}
		infoBox := core.View{
			Style: core.Style{
				Background:   ui.Alpha(core.ColorAccent, 0.06),
				BorderColor:  core.ColorBorder,
				BorderWidth:  1,
				CornerRadius: 8,
				Padding:      core.All(12),
				Direction:    core.Column,
				Gap:          6,
				Width:        core.Pct(100),
			},
			Children: []core.Node{
				core.HStack(core.Style{Wrap: core.Wrap, Gap: 6, AlignItems: core.AlignCenter},
					core.Text{Content: locales.TokenStep1a(cx), Style: textStyle},
					ui.Link{
						Text:  "web-api.hypergryph.com/account/info/hg",
						Href:  "https://web-api.hypergryph.com/account/info/hg",
						Style: linkStyle,
					},
				),
				core.Text{Content: locales.TokenStep2(cx), Style: textStyle},
				core.HStack(core.Style{Wrap: core.Wrap, Gap: 6, AlignItems: core.AlignCenter},
					core.Text{Content: locales.TokenStep3a(cx), Style: textStyle},
					ui.Link{
						Text:  "user.hypergryph.com/bindCharacters",
						Href:  "https://user.hypergryph.com/bindCharacters",
						Style: linkStyle,
					},
				),
			},
		}

		return core.VStack(core.Style{Gap: 8, Width: core.Pct(100)},
			infoBox,
			core.Text{Content: locales.FieldTokenLabel(cx), Style: core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold}},
			ui.Input{
				TestID:        "token-input",
				Multiline:     true,
				Value:         func() string { return a.modalToken.Get() },
				OnChange:      func(s string) { a.modalToken.Set(s) },
				Placeholder:   locales.TokenPlaceholder(cx),
				NoAutoCorrect: true,
				Label:         locales.FieldTokenLabel(cx),
				Style: core.Style{
					MinHeight:  core.Pt(96),
					FontFamily: ui.Mono,
					FontSize:   12,
					Width:      core.Pct(100),
				},
			},
		)
	})

	errBox := core.Dynamic(func(*core.Scope) core.Node {
		msg := a.modalErr.Get()
		if msg == "" {
			return core.View{}
		}
		return core.View{
			TestID: "add-account-error",
			Style: core.Style{
				Background:   ui.Alpha(core.ColorDanger, 0.08),
				BorderColor:  ui.Alpha(core.ColorDanger, 0.3),
				BorderWidth:  1,
				CornerRadius: 8,
				Padding:      core.All(10),
				Width:        core.Pct(100),
			},
			Children: []core.Node{
				core.Text{ContentFunc: a.modalErr.Get, Style: core.Style{Color: core.ColorDanger, FontSize: 12}},
			},
		}
	})

	dynCancel := core.Dynamic(func(*core.Scope) core.Node {
		if a.modalStage.Get() == "token" {
			return ui.Button{
				Text:    locales.Cancel(cx),
				Variant: ui.ButtonGhost,
				TestID:  "modal-cancel-btn",
				OnPress: a.CloseAddModal,
			}
		}
		return core.View{}
	})

	dynVerify := core.Dynamic(func(*core.Scope) core.Node {
		if a.modalStage.Get() == "token" {
			return ui.Button{
				TextFunc: func() string {
					if a.modalBusy.Get() {
						return locales.VerifyingText(cx)
					}
					return locales.VerifyBtn(cx)
				},
				Variant: ui.ButtonPrimary,
				TestID:  "probe-token-btn",
				Busy:    func() bool { return a.modalBusy.Get() },
				Disabled: func() bool {
					return strings.TrimSpace(a.modalToken.Get()) == "" || a.modalBusy.Get()
				},
				OnPress: a.ProbeModalToken,
			}
		}
		return core.View{}
	})

	dynBack := core.Dynamic(func(*core.Scope) core.Node {
		if a.modalStage.Get() == "pick" {
			return ui.Button{
				Text:    locales.PrevStep(cx),
				Variant: ui.ButtonGhost,
				TestID:  "modal-back-btn",
				OnPress: func() {
					a.modalStage.Set("token")
					a.modalErr.Set("")
				},
			}
		}
		return core.View{}
	})

	dynConfirm := core.Dynamic(func(*core.Scope) core.Node {
		if a.modalStage.Get() == "pick" {
			return ui.Button{
				TextFunc: func() string {
					if a.modalBusy.Get() {
						return locales.AddingText(cx)
					}
					return locales.ConfirmAddBtn(cx)
				},
				Variant: ui.ButtonPrimary,
				TestID:  "confirm-add-btn",
				Busy:    func() bool { return a.modalBusy.Get() },
				Disabled: func() bool {
					return a.modalSelectedUID.Get() == "" || a.modalBusy.Get()
				},
				OnPress: a.ConfirmAddAccount,
			}
		}
		return core.View{}
	})

	return ui.Dialog{
		TestID: "add-account-dialog",
		Open:   a.addOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				a.CloseAddModal()
			}
		},
		Title:       locales.AddAccountTitle(cx),
		Description: locales.TokenPrivacyNote(cx),
		Style:       core.Style{Width: core.Pt(480)},
		Children:    []core.Node{stageBody, errBox},
		Footer:      []core.Node{dynCancel, dynVerify, dynBack, dynConfirm},
	}
}

func (a *App) ProbeModalToken() {
	t := strings.TrimSpace(a.modalToken.GetUntracked())
	if t == "" {
		a.modalErr.Set(locales.EmptyTokenError(a.cx))
		return
	}
	a.modalBusy.Set(true)
	a.modalErr.Set("")

	a.mu.Lock()
	if a.probeCancel != nil {
		a.probeCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.probeCancel = cancel
	a.mu.Unlock()

	client := a.newAPIClient()
	go func() {
		opts, err := client.ListBindings(ctx, t)
		a.cx.Post(func() {
			if ctx.Err() != nil || !a.addOpen.GetUntracked() {
				return
			}
			a.modalBusy.Set(false)
			if err != nil {
				a.modalErr.Set(err.Error())
				return
			}
			if len(opts) == 0 {
				a.modalErr.Set(locales.ChooseRoleError(a.cx))
				return
			}
			chosen := opts[0].UID
			for _, o := range opts {
				if o.IsDefault {
					chosen = o.UID
					break
				}
			}
			a.modalBindings.Set(opts)
			a.modalSelectedUID.Set(chosen)
			a.modalStage.Set("pick")
		})
	}()
}

func (a *App) ConfirmAddAccount() {
	selectedUID := a.modalSelectedUID.GetUntracked()
	if selectedUID == "" {
		a.modalErr.Set(locales.ChooseRoleError(a.cx))
		return
	}
	token := strings.TrimSpace(a.modalToken.GetUntracked())
	a.modalBusy.Set(true)
	a.modalErr.Set("")

	a.mu.Lock()
	if a.addCancel != nil {
		a.addCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.addCancel = cancel
	a.mu.Unlock()

	client := a.newAPIClient()
	go func() {
		var account gacha.StoredAccount
		bindings, err := client.ListBindings(ctx, token)
		if err == nil {
			var chosen *gacha.BindingOption
			for i := range bindings {
				if bindings[i].UID == selectedUID {
					chosen = &bindings[i]
					break
				}
			}
			if chosen == nil {
				for i := range bindings {
					if bindings[i].IsDefault {
						chosen = &bindings[i]
						break
					}
				}
			}
			if chosen == nil && len(bindings) > 0 {
				chosen = &bindings[0]
			}
			if chosen == nil {
				err = errNoBinding
			} else {
				account, err = a.store.UpsertAccount(chosen.UID, chosen.NickName, chosen.Channel, token)
			}
		}

		a.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			a.modalBusy.Set(false)
			if err != nil {
				a.modalErr.Set(err.Error())
				return
			}
			a.addOpen.Set(false)
			a.modalToken.Set("")
			a.modalStage.Set("token")
			a.modalBindings.Set([]gacha.BindingOption{})
			a.modalSelectedUID.Set("")
			a.RefreshAccounts()
			a.currentUID.Set(account.UID)
			a.RefreshStats()
			a.RefreshRecords(1)
			a.RefreshSyncState()
			a.toaster.Show(ui.ToastContent{Type: ui.ToastSuccess, Title: locales.AccountAdded(a.cx)})
			a.StartSync(gacha.ModeIncremental)
		})
	}()
}
