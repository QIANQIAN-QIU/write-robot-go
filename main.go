package main

import (
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

//go:embed all:frontend
var embedded embed.FS

// findEdgeWebView2Dir locates an installed Microsoft Edge build that ships its
// own EmbeddedBrowserWebView.dll. Some machines have a broken standalone
// WebView2 Runtime while the bundled Edge WebView2 core works fine; passing
// that folder to WebviewBrowserPath lets the app use the healthy core.
func findEdgeWebView2Dir() string {
	roots := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")}
	var dirs []string
	for _, root := range roots {
		if root == "" {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(root, "Microsoft", "Edge", "Application", "*", "EBWebView", runtimeArch(), "EmbeddedBrowserWebView.dll"))
		for _, m := range matches {
			dirs = append(dirs, filepath.Dir(filepath.Dir(filepath.Dir(m))))
		}
	}
	if len(dirs) == 0 {
		return ""
	}
	sort.Strings(dirs)
	return dirs[len(dirs)-1]
}

func runtimeArch() string {
	switch runtime.GOARCH {
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	default:
		return "x64"
	}
}

func main() {
	assets, err := fs.Sub(embedded, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	app := NewApp()
	webviewData := filepath.Join(engine.AppDir(), ".webview2")
	_ = os.MkdirAll(webviewData, 0755)
	err = wails.Run(&options.App{
		Title:            "写字机器人",
		Width:            1280,
		Height:           800,
		MinWidth:         960,
		MinHeight:        640,
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 242, G: 243, B: 245, A: 1},
		Windows: &windows.Options{
			// Disable GPU compositing for virtual-display / remote-desktop compatibility.
			WebviewGpuIsDisabled: true,
			// Keep WebView2 cache inside the exe folder (portable green app).
			WebviewUserDataPath: webviewData,
			// WebviewBrowserPath left empty: use the installed WebView2 Runtime.
		},
		AssetServer: &assetserver.Options{Assets: assets},
		Bind:        []interface{}{app},
		OnStartup:   app.startup,
	})
	if err != nil {
		log.Fatal(err)
	}
}
