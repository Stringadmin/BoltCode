package main

import (
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/Stringadmin/BoltCode/desktop/automation"
	"github.com/Stringadmin/BoltCode/desktop/mobile"
	"github.com/Stringadmin/BoltCode/desktop/updates"
	"github.com/Stringadmin/BoltCode/desktop/workbench"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var frontend embed.FS

//go:embed automation/host/dist/BoltCode.Automation.exe automation/host/dist/BoltCode.Automation.exe.config automation/host/dist/Microsoft.Web.WebView2.Core.dll automation/host/dist/Microsoft.Web.WebView2.WinForms.dll automation/host/dist/WebView2Loader.dll
var desktopAssets embed.FS

// Set by build.ps1. Local builds without a release version cannot self-update.
var appVersion string

func main() {
	assets, err := fs.Sub(frontend, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:        "BoltCode",
		Description: "BoltCode 桌面编程工作台",
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Windows:     application.WindowsOptions{WebviewUserDataPath: filepath.Join(config, "BoltCode.exe")},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.stringadmin.boltcode.desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Show()
					window.Focus()
				}
			},
		},
	})
	choose := func() (string, error) {
		path, err := app.Dialog.OpenFile().
			SetTitle("打开项目文件夹").
			CanChooseFiles(false).
			CanChooseDirectories(true).
			PromptForSingleSelection()
		// Wails' Windows picker reports cancellation with an internal error.
		if err != nil && err.Error() == "cancelled by user" {
			return "", nil
		}
		return path, err
	}
	var phone *mobile.Service
	service, err := workbench.New(filepath.Join(config, "BoltCode", "desktop"), choose, func(event workbench.Event) {
		if phone != nil {
			phone.Observe(event)
		}
		app.Event.Emit("boltcode:turn", event)
	})
	if err != nil {
		log.Fatal(err)
	}
	phone = mobile.New(service, func(request mobile.Request) { app.Event.Emit("boltcode:mobile", request) },
		func() { app.Event.Emit("boltcode:mobile-link") })
	updateService := updates.New(filepath.Join(config, "BoltCode", "desktop", "updates"), appVersion, app.Updater,
		func() (func(), error) { return workbench.ReserveUpdate(service) },
		func(state updates.State) { app.Event.Emit("boltcode:update", state) })
	hostAssets, err := fs.Sub(desktopAssets, "automation/host/dist")
	if err != nil {
		log.Fatal(err)
	}
	var browserHost *automation.Client
	if automation.Available() {
		browserHost = automation.New(hostAssets)
	}
	browserDock := automation.NewBrowserDock(browserHost, func() uintptr {
		if window == nil {
			return 0
		}
		return uintptr(window.NativeWindow())
	})
	if browserDock.Available() {
		workbench.ConfigureDesktop(service, automation.DesktopBridge{Dock: browserDock, Verifier: automation.New(hostAssets)})
	}
	workbench.ConfigureAttachmentPicker(service, func() ([]string, error) {
		paths, err := app.Dialog.OpenFile().SetTitle("添加附件").CanChooseFiles(true).
			AddFilter("图片、文档、表格和视频", "*.png;*.jpg;*.jpeg;*.webp;*.gif;*.txt;*.md;*.csv;*.tsv;*.json;*.docx;*.xlsx;*.pdf;*.mp4").
			PromptForMultipleSelection()
		if err != nil && err.Error() == "cancelled by user" {
			return nil, nil
		}
		return paths, err
	})
	app.RegisterService(application.NewService(service))
	app.RegisterService(application.NewService(browserDock))
	app.RegisterService(application.NewService(phone))
	app.RegisterService(application.NewService(updateService))
	app.OnShutdown(func() {
		updates.Close(updateService)
		phone.Stop()
		workbench.Close(service)
	})
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "BoltCode",
		Width: 1120, Height: 740, MinWidth: 640, MinHeight: 480,
		Frameless:        true,
		Windows:          application.WindowsWindow{NonClientRegionSupport: true},
		BackgroundColour: application.NewRGB(250, 251, 252),
	})
	updates.Start(updateService)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
