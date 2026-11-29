package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails embeds the built frontend (frontend/dist) into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	appSvc := NewApp()

	app := application.New(application.Options{
		Name:        "Lantern",
		Description: "Local-first web proxy & request-testing toolkit",
		Services: []application.Service{
			application.NewService(appSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Forward batched core traffic events to the frontend. The core stays
	// Wails-free; these goroutines are the only bridge.
	go func() {
		for ev := range appSvc.core().TrafficEvents() {
			app.Event.Emit("traffic", ev)
		}
	}()
	go func() {
		for ev := range appSvc.core().InterceptEvents() {
			app.Event.Emit("intercept", ev)
		}
	}()
	go func() {
		for ev := range appSvc.core().AutomateEvents() {
			app.Event.Emit("automate", ev)
		}
	}()

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Lantern",
		Width:  1280,
		Height: 800,
		MinWidth:  900,
		MinHeight: 600,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 0,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(17, 19, 24),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}