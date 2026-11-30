package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"droidscope/internal/winapi"
)

//go:embed all:dist
var assets embed.FS

// version and build are set at link time by the build script.
var (
	version = "0.3.0"
	build   = "dev"
)

func main() {
	app := NewApp(version, build, winapi.IsElevated())

	err := wails.Run(&options.App{
		Title:     "DroidScope",
		Width:     1440,
		Height:    900,
		MinWidth:  1024,
		MinHeight: 700,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 13, B: 23, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Windows: &windows.Options{
			Theme:      windows.Dark,
			ZoomFactor: 1.0,
		},
		Bind: []any{
			app,
		},
	})
	if err != nil {
		log.Fatalf("DroidScope failed to start: %v", err)
	}
}
