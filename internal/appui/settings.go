package appui

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
	"github.com/WinterChocolates/Arknights-Gacha/locales"
)

func settingField(title, hint string, sig *core.Signal[string], testID string) core.Node {
	return core.View{
		Style: core.Style{
			Direction:  core.Column,
			Gap:        4,
			FlexGrow:   1,
			FlexShrink: core.Shrink(1),
			FlexBasis:  core.Pt(0),
		},
		Children: []core.Node{
			core.Text{Content: title, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold}},
			ui.Input{
				Value:        sig.Get,
				OnChange:     sig.Set,
				KeyboardType: core.KeyboardNumber,
				TestID:       testID,
				Style:        core.Style{Width: core.Pct(100)},
			},
			core.Text{Content: hint, Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
		},
	}
}

func (a *App) settingsPage() core.Node {
	cx := a.cx

	paramsCard := cardSection(
		locales.SyncParamsTitle(cx),
		ui.Button{
			Text:    locales.SaveSettings(cx),
			Variant: ui.ButtonPrimary,
			Size:    ui.SizeSmall,
			TestID:  "settings-save-btn",
			OnPress: a.SaveSettingsFromForm,
		},
		core.HStack(core.Style{Gap: 16, Width: core.Pct(100)},
			settingField(locales.FieldPageSize(cx), locales.HintPageSize(cx), a.formPageSize, "input-page-size"),
			settingField(locales.FieldMaxRetries(cx), locales.HintMaxRetries(cx), a.formMaxRetries, "input-max-retries"),
		),
		core.HStack(core.Style{Gap: 16, Width: core.Pct(100)},
			settingField(locales.FieldDelayMin(cx), locales.HintDelayMin(cx), a.formDelayMin, "input-delay-min"),
			settingField(locales.FieldDelayMax(cx), locales.HintDelayMax(cx), a.formDelayMax, "input-delay-max"),
		),
		core.HStack(core.Style{Gap: 16, Width: core.Pct(100)},
			settingField(locales.FieldTimeout(cx), locales.HintTimeout(cx), a.formTimeout, "input-timeout"),
			settingField(locales.FieldMaxPages(cx), locales.HintMaxPages(cx), a.formMaxPages, "input-max-pages"),
		),
	)

	accountsList := core.Each(
		func() []gacha.Account { return a.accounts.Get() },
		func(acc gacha.Account) string { return acc.UID },
		func(_ *core.Scope, item func() gacha.Account, _ func() int) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				acc := item()
				uid := acc.UID
				confirming := a.confirmingUID.Get() == uid
				isCurrent := a.currentUID.Get() == uid

				line1 := []core.Node{
					core.Text{Content: acc.NickName, Style: core.Style{FontWeight: core.FontWeightSemibold}},
					channelBadge(cx, acc.Channel),
				}
				if isCurrent {
					line1 = append(line1, ui.Badge{Text: locales.CurrentBadge(cx), Variant: ui.BadgeNeutral})
				}

				variant := ui.ButtonSecondary
				btnText := locales.DeleteBtn(cx)
				if confirming {
					variant = ui.ButtonDanger
					btnText = locales.ConfirmDeleteBtn(cx)
				}

				return core.HStack(core.Style{
					JustifyContent: core.JustifySpaceBetween,
					AlignItems:     core.AlignCenter,
					Gap:            12,
					Width:          core.Pct(100),
					Padding:        core.Symmetric(6, 0),
				},
					core.VStack(core.Style{Gap: 4},
						core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter}, line1...),
						core.Text{
							Content: fmt.Sprintf("UID %s · %d %s · %s %s", uid, acc.RecordCount, locales.RecordCountUnit(cx), locales.LastSyncPrefix(cx), gacha.FormatRelative(acc.LastSyncAt, time.Now())),
							Style:   core.Style{FontSize: 12, Color: core.ColorTextMuted},
						},
					),
					ui.Button{
						Text:    btnText,
						Variant: variant,
						Size:    ui.SizeSmall,
						TestID:  "delete-" + uid,
						OnPress: func() {
							if a.confirmingUID.GetUntracked() == uid {
								a.confirmingUID.Set("")
								a.RemoveAccount(uid)
							} else {
								a.confirmingUID.Set(uid)
							}
						},
					},
				)
			})
		})

	emptyAccounts := core.Dynamic(func(*core.Scope) core.Node {
		if len(a.accounts.Get()) == 0 {
			return core.Text{Content: locales.NoAccountsYet(cx), Style: core.Style{Color: core.ColorTextMuted}}
		}
		return core.View{}
	})

	localAccountsCard := cardSection(
		locales.LocalAccountsTitle(cx),
		core.Text{
			ContentFunc: func() string { return fmt.Sprintf("%d %s", len(a.accounts.Get()), locales.UnitPools(cx)) },
			Style:       core.Style{FontSize: 12, Color: core.ColorTextMuted},
		},
		emptyAccounts,
		accountsList,
	)

	exportCSV := ui.Button{
		Text:    locales.ExportCsv(cx),
		Variant: ui.ButtonSecondary,
		TestID:  "settings-export-csv",
		Busy:    func() bool { return a.exporting.Get() == "csv" },
		Disabled: func() bool {
			return a.currentUID.Get() == "" || a.exporting.Get() != ""
		},
		OnPress: func() { a.Export("csv") },
	}
	exportJSON := ui.Button{
		Text:    locales.ExportJson(cx),
		Variant: ui.ButtonSecondary,
		TestID:  "settings-export-json",
		Busy:    func() bool { return a.exporting.Get() == "json" },
		Disabled: func() bool {
			return a.currentUID.Get() == "" || a.exporting.Get() != ""
		},
		OnPress: func() { a.Export("json") },
	}

	exportCard := cardSection(
		locales.ExportDataTitle(cx),
		nil,
		core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, Wrap: core.Wrap}, exportCSV, exportJSON),
		core.Text{Content: locales.DataDirNote(cx), Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
		core.Text{Content: a.dataDir, TestID: "data-dir-text", Style: core.Style{FontFamily: ui.Mono, FontSize: 12}},
		core.Text{Content: locales.ConfigFileNote(cx), Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
		core.Text{Content: locales.RecordsFileNote(cx), Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
	)

	return core.VStack(core.Style{Gap: 16, Width: core.Pct(100), MaxWidth: core.Pt(900)},
		core.VStack(core.Style{Gap: 4, Width: core.Pct(100)},
			core.Text{Content: locales.SettingsTitle(cx), Style: core.Style{FontSize: 18, FontWeight: core.FontWeightBold}},
			core.Text{Content: locales.SettingsSubtitle(cx), Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
		),
		paramsCard,
		localAccountsCard,
		exportCard,
	)
}
