package appui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
	"github.com/WinterChocolates/Arknights-Gacha/locales"
)

func (a *App) recordsPage() core.Node {
	cx := a.cx

	subtitle := core.Text{
		TestID: "records-subtitle",
		ContentFunc: func() string {
			rp := a.records.Get()
			ps := rp.PageSize
			if ps <= 0 {
				ps = gacha.PageSize
			}
			tp := max(1, (rp.Total+ps-1)/ps)
			return fmt.Sprintf("%s %s %s · %s %d / %d %s",
				locales.TotalPrefix(cx), gacha.FormatCount(rp.Total), locales.RecordUnit(cx),
				locales.PagePrefix(cx), rp.Page, tp, locales.PageUnit(cx))
		},
		Style: core.Style{FontSize: 12, Color: core.ColorTextMuted},
	}

	exportCSV := ui.Button{
		Text:    locales.ExportCsv(cx),
		Variant: ui.ButtonSecondary,
		TestID:  "records-export-csv",
		Busy:    func() bool { return a.exporting.Get() == "csv" },
		Disabled: func() bool {
			return a.currentUID.Get() == "" || a.exporting.Get() != ""
		},
		OnPress: func() { a.Export("csv") },
	}
	exportJSON := ui.Button{
		Text:    locales.ExportJson(cx),
		Variant: ui.ButtonSecondary,
		TestID:  "records-export-json",
		Busy:    func() bool { return a.exporting.Get() == "json" },
		Disabled: func() bool {
			return a.currentUID.Get() == "" || a.exporting.Get() != ""
		},
		OnPress: func() { a.Export("json") },
	}

	header := core.HStack(core.Style{JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter, Wrap: core.Wrap, Gap: 12, Width: core.Pct(100)},
		core.HStack(core.Style{Gap: 12, AlignItems: core.AlignBaseline},
			core.Text{Content: locales.RecordsTitle(cx), Style: core.Style{FontSize: 18, FontWeight: core.FontWeightBold}},
			subtitle,
		),
		core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter}, exportCSV, exportJSON),
	)

	rarityOptions := func() []ui.Option[int] {
		return []ui.Option[int]{
			{Value: 0, Label: locales.FilterAllRarity(cx)},
			{Value: 6, Label: "6★"},
			{Value: 5, Label: "5★"},
			{Value: 4, Label: "4★"},
			{Value: 3, Label: "3★"},
			{Value: 2, Label: "2★"},
			{Value: 1, Label: "1★"},
		}
	}

	filters := core.HStack(core.Style{Gap: 8, Wrap: core.Wrap, AlignItems: core.AlignCenter},
		ui.Select[string]{
			TestID:          "records-category",
			Label:           locales.CatLabel(cx),
			PlaceholderFunc: func() string { return locales.FilterAllPools(cx) },
			OptionsFunc:     a.categoryOptions,
			Value:           func() string { return a.filterCategory.Get() },
			OnChange:        a.SetFilterCategory,
			Style:           core.Style{Width: core.Pt(192)},
		},
		ui.Select[int]{
			TestID:          "records-rarity",
			Label:           locales.ColRarity(cx),
			PlaceholderFunc: func() string { return locales.FilterAllRarity(cx) },
			OptionsFunc:     rarityOptions,
			Value:           func() int { return a.filterRarity.Get() },
			OnChange:        a.SetFilterRarity,
			Style:           core.Style{Width: core.Pt(144)},
		},
		ui.Input{
			TestID:      "records-search",
			Placeholder: locales.SearchPlaceholder(cx),
			Value:       func() string { return a.filterSearch.Get() },
			OnChange:    a.QueueSearch,
			Label:       locales.SearchPlaceholder(cx),
			Style:       core.Style{Width: core.Pt(256)},
		},
	)

	colWidths := []core.Length{core.Pct(20), core.Pct(28), core.Pct(22), core.Pct(14), core.Pct(16)}
	headers := []string{
		locales.ColTime(cx),
		locales.ColPool(cx),
		locales.ColChar(cx),
		locales.ColRarity(cx),
		locales.ColIsNew(cx),
	}
	headerCells := make([]core.Node, 0, len(headers))
	for i, h := range headers {
		headerCells = append(headerCells, core.Text{
			Content: h,
			Style:   core.Style{Width: colWidths[i], FontSize: 12, FontWeight: core.FontWeightSemibold, Color: core.ColorTextMuted},
		})
	}
	headerRow := core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, Width: core.Pct(100)}, headerCells...)

	rows := core.Each(
		func() []gacha.Record { return a.records.Get().Items },
		func(r gacha.Record) string { return r.CategoryID + "|" + r.ID },
		func(_ *core.Scope, item func() gacha.Record, _ func() int) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				r := item()
				charStyle := core.Style{Width: colWidths[2], FontSize: 12}
				if r.Rarity >= 6 {
					charStyle.Color = rarityColor(6)
					charStyle.FontWeight = core.FontWeightSemibold
				}
				var isNewCell core.Node = core.Text{Content: "—", Style: core.Style{Color: core.ColorTextMuted, FontSize: 12}}
				if r.IsNew {
					isNewCell = ui.Badge{Text: locales.NewBadge(cx), Variant: ui.BadgeSuccess}
				}
				return core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, Width: core.Pct(100)},
					core.Text{Content: gacha.FormatDateTime(r.GachaTS), Style: core.Style{Width: colWidths[0], FontSize: 12, Color: core.ColorTextMuted}},
					core.Text{Content: r.PoolName, MaxLines: 1, Style: core.Style{Width: colWidths[1], FontSize: 12}},
					core.Text{Content: r.CharName, MaxLines: 1, Style: charStyle},
					core.View{Style: core.Style{Width: colWidths[3]}, Children: []core.Node{
						ui.Badge{Text: fmt.Sprintf("%d★", r.Rarity), Variant: ui.BadgeNeutral, Style: core.Style{Color: rarityColor(r.Rarity)}},
					}},
					core.View{Style: core.Style{Width: colWidths[4]}, Children: []core.Node{isNewCell}},
				)
			})
		})

	emptyBlock := core.Dynamic(func(*core.Scope) core.Node {
		if len(a.records.Get().Items) > 0 {
			return core.View{}
		}
		return core.VStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, Padding: core.All(24), Width: core.Pct(100)},
			core.Icon{SVGFunc: lucide.SearchX, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), Color: core.ColorTextMuted}},
			core.Text{Content: locales.EmptyRecords(cx), Style: core.Style{Color: core.ColorTextMuted}},
		)
	})

	listCard := card(headerRow, rows, emptyBlock)

	pagination := core.HStack(core.Style{JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter, Width: core.Pct(100), Wrap: core.Wrap},
		core.Text{
			ContentFunc: func() string {
				return fmt.Sprintf("%s %d %s", locales.PageSizePrefix(cx), gacha.PageSize, locales.RecordUnit(cx))
			},
			Style: core.Style{FontSize: 12, Color: core.ColorTextMuted},
		},
		ui.Pagination{
			Page:          func() int { return a.pageNum.Get() },
			TotalPages:    func() int { return max(1, (a.records.Get().Total+gacha.PageSize-1)/gacha.PageSize) },
			OnChange:      a.GoPage,
			Label:         locales.PaginationLabel(cx),
			PreviousLabel: locales.PrevPage(cx),
			NextLabel:     locales.NextPage(cx),
			TestID:        "records-pagination",
		},
	)

	return core.View{
		Style:    core.Style{Direction: core.Column, Gap: 16, Width: core.Pct(100)},
		Children: []core.Node{header, filters, listCard, pagination},
	}
}
