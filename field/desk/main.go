package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {

	mygo.App.WhenReady(func() {
		a := loadWorkspace()
		a.appearance.runningApp = true
		if a.field.Settings.Theme == "light" {
			mygo.Theme.SetSource(mygo.ThemeLight)
		} else {
			mygo.Theme.SetSource(mygo.ThemeDark)
		}
		window := mygo.NewWindow(mygo.WindowOptions{Title: "calx", Width: 1410, Height: 920, Content: ui.View(a.mount)})
		a.guardWindow(window)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
