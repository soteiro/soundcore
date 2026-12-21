package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const appID = "local.q30control.SoundcoreQ30"

// version se reemplaza al compilar: -ldflags "-X main.version=v1.2.3"
var version = "dev"

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	headphones := &HeadphonesService{}
	app := application.New(application.Options{
		Name:        "Soundcore Q30",
		Description: "Estado y configuración de audífonos Soundcore Life Q30",
		Services: []application.Service{
			application.NewService(headphones),
			application.NewService(NewUpdateService(headphones)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			// Debe coincidir con el nombre del .desktop para que el escritorio
			// asocie la ventana con su ícono.
			ApplicationID: appID,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Soundcore Q30",
		Width:            980,
		Height:           700,
		MinWidth:         760,
		MinHeight:        560,
		BackgroundColour: application.NewRGB(14, 16, 20),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
