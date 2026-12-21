// RX SSH — professional SSH & SFTP client for Windows.
package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"rxssh/internal/app"
	"rxssh/internal/config"
	"rxssh/internal/core"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/windows/icon.ico
var trayIcon []byte

func main() {
	defer func() {
		if r := recover(); r != nil {
			writeCrash(fmt.Sprintf("panic: %v\n\n%s", r, debug.Stack()))
			os.Exit(2)
		}
	}()

	c, err := core.New()
	if err != nil {
		writeCrash("startup failed: " + err.Error())
		os.Exit(1)
	}

	a := app.NewApp(c, trayIcon)
	life := app.NewLifecycle(a)
	s := c.Settings.Get()
	bg := &options.RGBA{R: 5, G: 5, B: 5, A: 255}
	theme := windows.Dark
	if s.Theme == "light" {
		bg = &options.RGBA{R: 250, G: 250, B: 249, A: 255}
		theme = windows.Light
	} else if s.Theme == "system" {
		theme = windows.SystemDefault
	}

	err = wails.Run(&options.App{
		Title:            "RX SSH",
		Width:            1360,
		Height:           860,
		MinWidth:         960,
		MinHeight:        600,
		Frameless:        true,
		BackgroundColour: bg,
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        life.Startup,
		OnShutdown:       life.Shutdown,
		OnBeforeClose:    life.BeforeClose,
		Bind: []interface{}{
			a,
			app.NewCloud(c),
			app.NewServers(c),
			app.NewTerminal(c),
			app.NewFiles(c),
			app.NewTransfers(c),
			app.NewArchive(c),
			app.NewEditor(c),
			app.NewCommands(c),
			app.NewMonitor(c),
			app.NewServices(c),
			app.NewTunnels(c),
			app.NewLocal(c),
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
			CSSDropProperty:    "--wails-drop-target",
			CSSDropValue:       "drop",
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: config.AppID,
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				life.SecondInstance()
			},
		},
		EnableDefaultContextMenu: false,
		Windows: &windows.Options{
			WebviewIsTransparent:              false,
			WindowIsTranslucent:               false,
			DisableWindowIcon:                 false,
			DisableFramelessWindowDecorations: false,
			WebviewUserDataPath:               c.Paths.WebView,
			Theme:                             theme,
			ZoomFactor:                        1.0,
			IsZoomControlEnabled:              false,
		},
	})
	if err != nil {
		writeCrash("window error: " + err.Error())
		c.Shutdown()
		os.Exit(1)
	}
}

// writeCrash records fatal startup errors next to the data folder, since a
// GUI subsystem binary has no console.
func writeCrash(msg string) {
	dir := os.TempDir()
	if p, err := config.Resolve(); err == nil {
		dir = p.Logs
	}
	_ = os.WriteFile(filepath.Join(dir, "rxssh-crash.log"), []byte(msg), 0o600)
}
