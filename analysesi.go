package main

import (
	"context"
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     "AnalyseSI — Modélisation Merise",
		Width:     1400,
		Height:    900,
		MinWidth:  1000,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 245, G: 245, B: 250, A: 1},
		OnStartup:        app.startup,
		OnBeforeClose: func(ctx context.Context) bool {
			if app.IsDirty() {
				result, _ := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
					Type:          runtime.QuestionDialog,
					Title:         "Modifications non sauvegardées",
					Message:       "Le modèle a été modifié. Voulez-vous sauvegarder avant de fermer ?",
					Buttons:       []string{"Sauvegarder", "Ne pas sauvegarder", "Annuler"},
					DefaultButton: "Sauvegarder",
					CancelButton:  "Annuler",
				})
				switch result {
				case "Sauvegarder":
					// Call export
					resultJSON := app.ExportASIFile()
					// If export was cancelled or failed, cancel close
					if resultJSON == `{"cancelled":true}` || resultJSON == "" {
						return true // cancel close
					}
					return false // continue closing
				case "Ne pas sauvegarder":
					return false // close without saving
				case "Annuler":
					return true // cancel close
				}
			}
			return false
		},
		Bind: []interface{}{
			app,
		},
		Linux: &linux.Options{
			ProgramName: "analysesi",
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
