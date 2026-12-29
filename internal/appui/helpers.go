package appui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
	"github.com/WinterChocolates/Arknights-Gacha/locales"
)

func card(children ...core.Node) core.Node {
	return core.View{
		Style: core.Style{
			Background:   core.ColorSurface,
			BorderColor:  core.ColorBorder,
			BorderWidth:  1,
			CornerRadius: 12,
			Padding:      core.All(16),
			Direction:    core.Column,
			Gap:          12,
			Width:        core.Pct(100),
		},
		Children: children,
	}
}

func cardSection(title string, trailing core.Node, body ...core.Node) core.Node {
	headerChildren := []core.Node{
		core.Text{Content: title, Style: core.Style{FontSize: 14, FontWeight: core.FontWeightSemibold}},
	}
	if trailing != nil {
		headerChildren = append(headerChildren, trailing)
	}
	header := core.HStack(core.Style{
		JustifyContent: core.JustifySpaceBetween,
		AlignItems:     core.AlignCenter,
		Gap:            8,
		Width:          core.Pct(100),
	}, headerChildren...)

	children := make([]core.Node, 0, 1+len(body))
	children = append(children, header)
	children = append(children, body...)
	return card(children...)
}

func rarityColor(r int) core.Color {
	switch r {
	case 6:
		return core.RGB(0xff8904)
	case 5:
		return core.RGB(0xfdc700)
	case 4:
		return core.RGB(0xad46ff)
	case 3:
		return core.RGB(0x51a2ff)
	case 2:
		return core.RGB(0x05df72)
	default:
		return core.RGB(0x71717b)
	}
}

func statusBadge(cx *core.Scope, s gacha.Status) ui.Badge {
	switch s {
	case gacha.StatusSuccess:
		return ui.Badge{Text: locales.StatusSuccess(cx), Variant: ui.BadgeSuccess}
	case gacha.StatusPartial:
		return ui.Badge{Text: locales.StatusPartial(cx), Variant: ui.BadgeWarn}
	default:
		return ui.Badge{Text: locales.StatusFailed(cx), Variant: ui.BadgeDanger}
	}
}

func channelBadge(cx *core.Scope, ch gacha.Channel) ui.Badge {
	if ch == gacha.ChannelBilibili {
		return ui.Badge{Text: locales.ChannelBilibili(cx), Variant: ui.BadgeWarn}
	}
	return ui.Badge{Text: locales.ChannelOfficial(cx), Variant: ui.BadgeAccent}
}

func channelName(cx *core.Scope, ch gacha.Channel) string {
	if ch == gacha.ChannelBilibili {
		return locales.ChannelBilibili(cx)
	}
	return locales.ChannelOfficial(cx)
}

func phaseLabel(cx *core.Scope, p gacha.Phase) string {
	switch p {
	case gacha.PhaseQueued:
		return locales.PhaseQueued(cx)
	case gacha.PhaseAuth:
		return locales.PhaseAuth(cx)
	case gacha.PhaseCategories:
		return locales.PhaseCategories(cx)
	case gacha.PhaseHistory:
		return locales.PhaseHistory(cx)
	case gacha.PhaseSaving:
		return locales.PhaseSaving(cx)
	case gacha.PhaseDone:
		return locales.PhaseDone(cx)
	case gacha.PhaseError:
		return locales.PhaseError(cx)
	default:
		return string(p)
	}
}
