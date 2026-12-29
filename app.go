// Command Arknights Gacha is an NSGo app.
package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"

	appui "github.com/WinterChocolates/Arknights-Gacha/internal/appui"
)

// Root is the app's first screen.
func Root(cx *core.Scope) core.Node { return appui.Root(cx) }

func main() {
	nsgo.Run(Root,
		nsgo.WindowSize(1180, 820),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 960, MinHeight: 640}),
		nsgo.Appearance(core.AppearanceLight),
	)
}
