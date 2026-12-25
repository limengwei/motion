package main

import (
	"context"
	"embed"
	"flag"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	headless := flag.Bool("headless", false, "只运行本机 MCP 服务")
	root := flag.String("data", "", "应用数据目录")
	flag.Parse()
	if *root == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		*root = filepath.Join(base, "Motion")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	studio, err := openStudio(ctx, *root)
	if err != nil {
		log.Fatal(err)
	}
	if err = studio.serve(ctx); err != nil {
		log.Fatal(err)
	}
	workerDone := make(chan struct{})
	stillsDone := make(chan struct{})
	go func() {
		defer close(stillsDone)
		studio.prepareStills(ctx)
	}()
	go func() {
		defer close(workerDone)
		studio.worker(ctx)
	}()
	defer func() {
		stop()
		<-workerDone
		<-stillsDone
		studio.db.Close()
	}()
	if *headless {
		log.Print(studio.Endpoint)
		<-ctx.Done()
		return
	}
	app := application.New(application.Options{Name: "Motion", Description: "本地动效素材管理器", Services: []application.Service{application.NewService(studio)}, Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets), Middleware: previewFonts}})
	if !webview2Installed(app.Env.Info()) {
		alertMissingWebview2()
		return
	}
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "Motion · 动效素材库", Width: 1240, Height: 820, BackgroundColour: application.NewRGB(20, 21, 25), URL: "/"})
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if ctx.Err() == nil {
			e.Cancel()
			window.Hide()
		}
	})
	tray := app.SystemTray.New()
	if icon, err := assets.ReadFile("frontend/dist/motion/icon.png"); err == nil {
		tray.SetIcon(icon)
	}
	tray.SetTooltip("Motion · 动效素材库")
	tray.OnClick(func() { window.Show(); window.Focus() })
	menu := app.NewMenu()
	menu.Add("打开素材库").OnClick(func(*application.Context) { window.Show(); window.Focus() })
	menu.Add("退出 Motion").OnClick(func(*application.Context) {
		if overview, err := studio.RenderQueue(); err == nil && overview.Occupied+overview.Queued > 0 {
			dialog := app.Dialog.Question().
				SetTitle("仍有渲染任务未完成").
				SetMessage(fmt.Sprintf("正在运行 %d 项、排队 %d 项。退出后未完成任务将在下次启动时自动恢复。", overview.Occupied, overview.Queued))
			dialog.AddButton("查看任务").OnClick(func() { window.Show(); window.Focus(); window.EmitEvent("openHistory") })
			dialog.AddButton("仍要退出").SetAsDefault().OnClick(func() { stop(); app.Quit() })
			dialog.AddButton("取消").SetAsCancel()
			dialog.Show()
			return
		}
		stop()
		app.Quit()
	})
	tray.SetMenu(menu)
	if err = app.Run(); err != nil {
		log.Fatal(err)
	}
}

func previewFonts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A sandboxed preview iframe has an opaque origin. Only fonts are shared with it.
		if strings.HasPrefix(r.URL.Path, "/motion/fonts/") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		next.ServeHTTP(w, r)
	})
}
