// RačunBox Potpis: čitač srpske elektronske lične karte.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ubavic/bas-celik/v2/document"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed frontend
var frontendFS embed.FS

//go:embed assets/icon.png
var icon []byte

//go:embed fonts/liberationSansRegular.ttf
var fontRegular []byte

//go:embed fonts/liberationSansBold.ttf
var fontBold []byte

//go:embed assets/rfzo.png
var rfzoLogo []byte

const appTitle = "RačunBox Potpis"

// windowsDataPath je folder u kome WebView2 drži svoje podatke na Windows-u.
func windowsDataPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "racunbox-karta", "prozor")
}

func main() {
	demo := flag.Bool("demo", false, "prikaži izmišljene podatke, bez čitača")
	flag.Parse()

	if err := document.Configure(document.DocumentConfig{FontRegular: fontRegular, FontBold: fontBold, RfzoLogo: rfzoLogo}); err != nil {
		log.Fatal(err)
	}

	assets, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	speedUpWebKit()
	service := NewCardService(*demo)
	tokens := &TokenService{cards: service}
	prefs := newSettingsService()
	theme, background := prefs.theme(), application.NewRGB(20, 20, 20)
	if theme == "light" {
		background = application.NewRGB(245, 245, 245)
	}

	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:        appTitle,
		Description: "Lična karta, elektronski potpis i fakture",
		Icon:        icon,
		Services:    []application.Service{application.NewService(service), application.NewService(tokens), application.NewService(prefs)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets), Middleware: tokens.servePDF},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "rs.racunbox.karta",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Show()
					window.Focus()
				}
			},
		},
		Linux:   application.LinuxOptions{ApplicationID: "rs.racunbox.karta"},
		Windows: application.WindowsOptions{WebviewUserDataPath: windowsDataPath()},
		Mac:     application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	service.app = app
	prefs.app = app
	setWindowBackground(background)
	if runtime.GOOS == "darwin" {
		app.Menu.Set(macMenu(app))
	}

	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            appTitle,
		Width:            1180,
		Height:           780,
		MinWidth:         640,
		MinHeight:        600,
		BackgroundColour: background,
		EnableFileDrop:   true,
		URL:              "/?theme=" + theme + "&os=" + runtime.GOOS,
		Linux:            application.LinuxWindow{Icon: icon},
	})

	prefs.window = window

	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		tokens.dropped(e.Context().DroppedFiles())
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
