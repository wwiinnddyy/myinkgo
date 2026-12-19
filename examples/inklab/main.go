package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a, err := newLabApp()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.SetName("Myinkgo Ink Lab")
	mygo.App.WhenReady(func() {
		a.window = mygo.NewWindow(mygo.WindowOptions{
			Title: "Myinkgo Ink Lab — MyGo", Width: 1440, Height: 940,
			MinWidth: 1020, MinHeight: 720, Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
