//go:build gui

package gui

import (
	"context"
	"embed"
	"io"
	"log/slog"
	"runtime"
	"sync"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/avatar"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/turn"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func init() {
	// GTK must own the process main thread before Wails starts.
	runtime.LockOSThread()
}

//go:embed assets/*
var assets embed.FS

var (
	appMu      sync.Mutex
	currentApp *application.App
)

// Available reports whether this binary includes the Wails window.
func Available() bool {
	return true
}

// Quit stops the Wails application if it is running.
func Quit() {
	appMu.Lock()
	app := currentApp
	appMu.Unlock()
	if app != nil {
		app.Quit()
	}
}

// Run shows the avatar window until it is closed or ctx is cancelled.
// It must be called from the main goroutine.
func Run(ctx context.Context, hub *avatar.Hub, name string) error {
	bundled := application.BundledAssetFileServer(assets)
	assetsHandler := avatarFramesHandler(hub, bundled)

	app := application.New(application.Options{
		Name:        name,
		Description: "Arona PNGtuber",
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Assets: application.AssetOptions{
			Handler: assetsHandler,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	appMu.Lock()
	currentApp = app
	appMu.Unlock()
	defer func() {
		appMu.Lock()
		if currentApp == app {
			currentApp = nil
		}
		appMu.Unlock()
	}()

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     name,
		URL:       "/",
		Width:     480,
		Height:    840,
		MinWidth:  320,
		MinHeight: 480,
	})

	hub.SetEmitter(func(state turn.State) {
		go win.EmitEvent("avatar:frame", string(state))
	})
	hub.SetReplyEmitter(func(text string) {
		go win.EmitEvent("avatar:reply", text)
	})

	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		hub.Notify()
	})

	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		go app.Quit()
	})

	go func() {
		<-ctx.Done()
		app.Quit()
	}()

	return app.Run()
}