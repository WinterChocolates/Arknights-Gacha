package appui

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo/base/plot"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
	"github.com/WinterChocolates/Arknights-Gacha/locales"
)

func kpiCard(label, value, unit string, valueColor core.Color, testID string) core.Node {
	valueStyle := core.Style{FontSize: 20, FontWeight: core.FontWeightBold, FontVariant: core.FontTabularNums}
	if valueColor != 0 {
		valueStyle.Color = valueColor
	}
	rowChildren := []core.Node{
		core.Text{Content: value, TestID: testID, Style: valueStyle},
	}
	if unit != "" {
		rowChildren = append(rowChildren, core.Text{Content: unit, Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}})
	}
	return core.View{
		Style: core.Style{
			Background:   core.ColorSurface,
			BorderColor:  core.ColorBorder,
			BorderWidth:  1,
			CornerRadius: 12,
			Padding:      core.All(12),
			Direction:    core.Column,
			Gap:          6,
			Width:        core.Pt(140),
		},
		Children: []core.Node{
			core.Text{Content: label, Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
			core.HStack(core.Style{Gap: 4, AlignItems: core.AlignBaseline}, rowChildren...),
		},
	}
}

func (a *App) statsPage() core.Node {
	cx := a.cx
	muted12 := core.Style{FontSize: 12, Color: core.ColorTextMuted}

	subtitle := core.Text{
		ContentFunc: func() string {
			s := a.stats.Get()
			if s != nil && s.LastTS != nil {
				return fmt.Sprintf("%s %s", locales.AsOfPrefix(cx), gacha.FormatDateTime(*s.LastTS))
			}
			return locales.NotSyncedYet(cx)
		},
		Style: muted12,
	}

	header := core.HStack(core.Style{JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter, Wrap: core.Wrap, Gap: 12, Width: core.Pct(100)},
		core.HStack(core.Style{Gap: 12, AlignItems: core.AlignBaseline},
			core.Text{Content: locales.StatsTitle(cx), Style: core.Style{FontSize: 18, FontWeight: core.FontWeightBold}},
			subtitle,
		),
		ui.Select[string]{
			TestID:          "stats-category",
			Label:           locales.CatLabel(cx),
			PlaceholderFunc: func() string { return locales.FilterAllPools(cx) },
			OptionsFunc:     a.categoryOptions,
			Value:           func() string { return a.filterCategory.Get() },
			OnChange:        a.SetFilterCategory,
			Style:           core.Style{Width: core.Pt(224)},
		},
	)

	body := core.Dynamic(func(*core.Scope) core.Node {
		uid := a.currentUID.Get()
		if uid == "" {
			return card(
				core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter},
					core.Icon{SVGFunc: lucide.UserRound, Style: core.Style{Width: core.Pt(20), Height: core.Pt(20), Color: core.ColorTextMuted}},
					core.Text{Content: locales.NoAccountTitle(cx), Style: core.Style{FontSize: 14, FontWeight: core.FontWeightSemibold}},
				),
				core.Text{Content: locales.NoAccountDesc(cx), Style: core.Style{FontSize: 13, Color: core.ColorTextMuted}},
			)
		}

		s := a.stats.Get()
		if s == nil || s.TotalPulls == 0 {
			return core.View{
				TestID: "stats-empty",
				Style: core.Style{
					Background:   core.ColorSurface,
					BorderColor:  core.ColorBorder,
					BorderWidth:  1,
					CornerRadius: 12,
					Padding:      core.All(32),
					Direction:    core.Column,
					Gap:          12,
					AlignItems:   core.AlignCenter,
					Width:        core.Pct(100),
				},
				Children: []core.Node{
					core.Icon{SVGFunc: lucide.Database, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), Color: core.ColorTextMuted}},
					core.Text{Content: locales.EmptyStats(cx), Style: core.Style{FontSize: 13, Color: core.ColorTextMuted}},
				},
			}
		}

		return a.statsBody(s)
	})

	return core.View{
		Style:    core.Style{Direction: core.Column, Gap: 16, Width: core.Pct(100)},
		Children: []core.Node{header, body},
	}
}

func (a *App) statsBody(s *gacha.Stats) core.Node {
	cx := a.cx

	sixRate := 0.0
	if s.TotalPulls > 0 {
		sixRate = float64(s.SixStarCount) / float64(s.TotalPulls)
	}
	avgSix := "—"
	if s.AveragePullsPerSixStar != nil {
		avgSix = strconv.FormatFloat(*s.AveragePullsPerSixStar, 'f', -1, 64)
	}

	kpis := core.HStack(core.Style{Wrap: core.Wrap, Gap: 12, Width: core.Pct(100)},
		kpiCard(locales.KpiTotalPulls(cx), gacha.FormatCount(s.TotalPulls), locales.UnitPulls(cx), 0, "kpi-total-pulls"),
		kpiCard(locales.KpiSixCount(cx), gacha.FormatCount(s.SixStarCount), locales.UnitTimes(cx), core.RGB(0xff8904), "kpi-six-count"),
		kpiCard(locales.KpiSixRate(cx), gacha.FormatPercent(sixRate, 2), "", 0, "kpi-six-rate"),
		kpiCard(locales.KpiAvgSix(cx), avgSix, locales.UnitPulls(cx), 0, "kpi-avg-six"),
		kpiCard(locales.KpiPity(cx), strconv.Itoa(s.PullsSinceLastSixStar), locales.UnitPulls(cx), 0, "kpi-pity"),
		kpiCard(locales.KpiNewChars(cx), gacha.FormatCount(s.NewCharCount), locales.UnitNew(cx), 0, "kpi-new-chars"),
		kpiCard(locales.KpiPools(cx), strconv.Itoa(s.PoolCount), locales.UnitPools(cx), 0, "kpi-pools"),
	)

	buckets := func() []gacha.RarityBucket {
		st := a.stats.Get()
		if st == nil {
			return []gacha.RarityBucket{}
		}
		return st.RarityBuckets
	}
	namesOf := func(bs []gacha.RarityBucket) []string {
		names := make([]string, 0, len(bs))
		for _, b := range bs {
			names = append(names, fmt.Sprintf("%d★", b.Rarity))
		}
		return names
	}
	colorsOf := func(bs []gacha.RarityBucket) []core.Color {
		colors := make([]core.Color, 0, len(bs))
		for _, b := range bs {
			colors = append(colors, rarityColor(b.Rarity))
		}
		return colors
	}

	donut := plot.Plot{
		Count: func() int { return len(buckets()) },
		Y: func() []float64 {
			bs := buckets()
			ys := make([]float64, len(bs))
			for i, b := range bs {
				ys[i] = float64(b.Count)
			}
			return ys
		},
		ColorScale: func() plot.ColorScale {
			bs := buckets()
			names := namesOf(bs)
			if len(names) == 0 {
				return plot.OrdinalColors([]string{"empty"}, core.ColorBorder)
			}
			return plot.OrdinalColors(names, colorsOf(bs)...)
		},
		Label: locales.DonutChartLabel(cx),
		Style: core.Style{Width: core.Pt(220), Height: core.Pt(220)},
		Children: []core.Node{
			plot.Pie{
				InnerRadius:  func() core.Length { return core.Pct(40) },
				OuterRadius:  func() core.Length { return core.Pct(70) },
				PadAngle:     func() float32 { return 0.015 },
				CornerRadius: 4,
				Color: func() []string {
					return namesOf(buckets())
				},
			},
		},
	}

	legend := core.Each(buckets,
		func(b gacha.RarityBucket) string { return strconv.Itoa(b.Rarity) },
		func(_ *core.Scope, item func() gacha.RarityBucket, _ func() int) core.Node {
			b := item()
			return core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter},
				core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 2, Background: rarityColor(b.Rarity)}},
				core.Text{Content: fmt.Sprintf("%d★", b.Rarity), Style: core.Style{FontSize: 13}},
				core.Text{Content: fmt.Sprintf("%d (%s)", b.Count, gacha.FormatPercent(b.Ratio, 2)), Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
			)
		})

	pieCard := core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(380)},
		Children: []core.Node{
			cardSection(
				locales.RarityDistTitle(cx),
				core.Text{Content: fmt.Sprintf("%s %s %s", locales.TotalPrefix(cx), gacha.FormatCount(s.TotalPulls), locales.UnitPulls(cx)), Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
				core.HStack(core.Style{Gap: 16, AlignItems: core.AlignCenter, Wrap: core.Wrap},
					donut,
					core.VStack(core.Style{Gap: 6}, legend),
				),
			),
		},
	}

	recentCard := core.Dynamic(func(*core.Scope) core.Node {
		st := a.stats.Get()
		if st == nil || len(st.SixStars) == 0 {
			return core.View{}
		}
		items := func() []gacha.SixStarEntry {
			cur := a.stats.Get()
			if cur == nil {
				return []gacha.SixStarEntry{}
			}
			list := cur.SixStars
			if len(list) > 12 {
				list = list[:12]
			}
			return list
		}
		rows := core.Each(items,
			func(e gacha.SixStarEntry) string { return e.Record.CategoryID + "|" + e.Record.ID },
			func(_ *core.Scope, item func() gacha.SixStarEntry, _ func() int) core.Node {
				return core.Dynamic(func(*core.Scope) core.Node {
					e := item()
					line1 := []core.Node{
						core.Text{Content: e.Record.CharName, Style: core.Style{Color: rarityColor(6), FontWeight: core.FontWeightSemibold}},
					}
					if e.Record.IsNew {
						line1 = append(line1, ui.Badge{Text: locales.NewBadge(cx), Variant: ui.BadgeSuccess})
					}
					return core.View{
						Style: core.Style{
							BorderWidth:  1,
							BorderColor:  core.ColorBorder,
							CornerRadius: 8,
							Padding:      core.All(10),
							Direction:    core.Column,
							Gap:          4,
							Width:        core.Pct(100),
						},
						Children: []core.Node{
							core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter}, line1...),
							core.Text{
								Content: fmt.Sprintf("%d %s · %s", e.PullsSinceLastSix, locales.UnitPulls(cx), gacha.FormatDateTime(e.Record.GachaTS)),
								Style:   core.Style{FontSize: 12, Color: core.ColorTextMuted},
							},
							core.Text{Content: e.Record.PoolName, MaxLines: 1, Style: core.Style{FontSize: 12, Color: core.ColorTextMuted}},
						},
					}
				})
			})

		return core.View{
			Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(320)},
			Children: []core.Node{
				cardSection(locales.RecentSixTitle(cx), nil, rows),
			},
		}
	})

	twoCol := core.HStack(core.Style{Gap: 16, AlignItems: core.AlignStart, Wrap: core.Wrap, Width: core.Pct(100)}, pieCard, recentCard)

	poolTable := a.poolDetailSection()

	return core.View{
		Style:    core.Style{Direction: core.Column, Gap: 16, Width: core.Pct(100)},
		Children: []core.Node{kpis, twoCol, poolTable},
	}
}

func (a *App) poolDetailSection() core.Node {
	cx := a.cx

	colWidths := []core.Length{core.Pct(30), core.Pct(15), core.Pct(15), core.Pct(20), core.Pct(20)}
	headers := []string{
		locales.ColPool(cx),
		locales.ColCount(cx),
		locales.ColSix(cx),
		locales.ColSixRate(cx),
		locales.ColLastPull(cx),
	}
	headerCells := make([]core.Node, 0, len(headers))
	for i, h := range headers {
		headerCells = append(headerCells, core.Text{
			Content: h,
			Style:   core.Style{Width: colWidths[i], FontSize: 12, FontWeight: core.FontWeightSemibold, Color: core.ColorTextMuted},
		})
	}
	headerRow := core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, Width: core.Pct(100)}, headerCells...)

	items := func() []gacha.PoolStats {
		st := a.stats.Get()
		if st == nil {
			return []gacha.PoolStats{}
		}
		list := st.Pools
		if len(list) > 15 {
			list = list[:15]
		}
		return list
	}
	rows := core.Each(items,
		func(p gacha.PoolStats) string {
			return p.CategoryID + "|" + p.PoolID + "|" + p.PoolName
		},
		func(_ *core.Scope, item func() gacha.PoolStats, _ func() int) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				p := item()
				sixRate := "—"
				if p.Count > 0 {
					sixRate = gacha.FormatPercent(float64(p.RarityCounts[6])/float64(p.Count), 2)
				}
				return core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, Width: core.Pct(100)},
					core.Text{Content: p.PoolName, MaxLines: 1, Style: core.Style{Width: colWidths[0], FontSize: 12}},
					core.Text{Content: strconv.Itoa(p.Count), Style: core.Style{Width: colWidths[1], FontSize: 12}},
					core.Text{Content: strconv.Itoa(p.RarityCounts[6]), Style: core.Style{Width: colWidths[2], FontSize: 12, Color: rarityColor(6)}},
					core.Text{Content: sixRate, Style: core.Style{Width: colWidths[3], FontSize: 12, Color: core.ColorTextMuted}},
					core.Text{Content: gacha.FormatDateTime(p.LastTS), Style: core.Style{Width: colWidths[4], FontSize: 12, Color: core.ColorTextMuted}},
				)
			})
		})

	return cardSection(locales.PoolDetailTitle(cx), nil, headerRow, rows)
}
