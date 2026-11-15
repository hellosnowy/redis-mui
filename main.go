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
		_ = mygo.App.Dock.SetIcon(app.AppIconPNG)
		application.SetupMenu()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Redis-MUI",
			Width:     1400,
			Height:    880,
			MinWidth:  980,
			MinHeight: 640,
			Content:   ui.View(application.View),
		})
		_ = win.SetIcon(app.AppIconPNG)
		application.Window = win
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
