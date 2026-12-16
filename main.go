// ghm is the desktop app. Build scripts live in scripts/; see README.md.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"ghmanager/internal/assets"
	"ghmanager/internal/core"
)

// The Windows exe icon and version info come from rsrc_windows_*.syso
// (regenerate with scripts/gen-icons.sh). macOS takes its icon from the .app bundle.

//go:embed all:frontend/dist
var frontend embed.FS

func main() {
	app := NewApp()
	// Paint the window in the theme's colour before the page loads (no flash).
	bg := &options.RGBA{R: 245, G: 246, B: 248, A: 255}
	if core.LoadPrefs().Theme == "dark" {
		bg = &options.RGBA{R: 21, G: 26, B: 34, A: 255}
	}
	err := wails.Run(&options.App{
		Title:            "ghm · GitHub accounts",
		Width:            1180,
		Height:           780,
		MinWidth:         920,
		MinHeight:        600,
		BackgroundColour: bg,
		AssetServer:      &assetserver.Options{Assets: frontend},
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
		Windows:          &windows.Options{Theme: windows.SystemDefault},
		Linux: &linux.Options{
			Icon:        assets.IconPNG,
			ProgramName: "ghm",
		},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "ghm",
				Message: "One GitHub account per folder.",
				Icon:    assets.IconPNG,
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
