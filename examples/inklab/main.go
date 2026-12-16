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
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Myinkgo Ink Lab — MyGo", Width: 1360, Height: 900,
			MinWidth: 960, MinHeight: 680, Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
