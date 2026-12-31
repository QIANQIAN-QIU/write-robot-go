package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"writerobot/internal/engine"
)

//go:embed all:web
var embedded embed.FS

func main() {
	assets, err := fs.Sub(embedded, "web")
	if err != nil {
		log.Fatal(err)
	}
	app := NewBridgeApp()
	webviewData := filepath.Join(engine.AppDir(), ".webview2_bridge")
	_ = os.MkdirAll(webviewData, 0755)
	err = wails.Run(&options.App{
		Title:            "WiFi 转串口桥 · GRBL",
		Width:            780,
		Height:           740,
		MinWidth:         660,
		MinHeight:        580,
		BackgroundColour: &options.RGBA{R: 242, G: 243, B: 245, A: 1},
		Windows: &windows.Options{
			WebviewGpuIsDisabled: true,
			WebviewUserDataPath:  webviewData,
		},
		AssetServer: &assetserver.Options{Assets: assets},
		Bind:        []interface{}{app},
		OnStartup:   app.startup,
		OnShutdown:  func(ctx context.Context) { app.shutdown(ctx) },
	})
	if err != nil {
		log.Fatal(err)
	}
}
