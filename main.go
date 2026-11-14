package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/app"
)

// main 是 Redis-MUI 纯原生桌面应用程序的启动入口
func main() {
	application := app.NewApplication()

	mygo.App.WhenReady(func() {
		application.SetupMenu()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Redis-MUI — Another Redis Desktop Manager (Pure Go + MyGo UI)",
			Width:     1400,
			Height:    880,
			MinWidth:  980,
			MinHeight: 640,
			Content:   ui.View(application.View),
		})
		application.Window = win
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
