//go:build (linux && !gtkhost) || darwin || windows

package main

import (
	_ "embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"modelai.website/maiimg/internal/desktop"
)

//go:embed host_wails.js
var wailsBridge []byte

type wailsHost struct {
	app    *application.App
	window *application.WebviewWindow
}

func (h *wailsHost) OpenURL(url string) error {
	return h.app.Browser.OpenURL(url)
}

func (h *wailsHost) OpenImage() (string, error) {
	return h.app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:          "Open image",
		CanChooseFiles: true,
		Window:         h.window,
		Filters: []application.FileFilter{{
			DisplayName: "Images (JPEG, PNG, GIF)",
			Pattern:     "*.jpg;*.jpeg;*.png;*.gif;*.JPG;*.JPEG;*.PNG;*.GIF",
		}},
	}).PromptForSingleSelection()
}

func (h *wailsHost) SaveImage(name, format string) (string, error) {
	pattern := "*." + format
	if format == "jpeg" {
		pattern = "*.jpg;*.jpeg"
	}
	return h.app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:                "Export copy",
		Filename:             name,
		CanCreateDirectories: true,
		Window:               h.window,
		Filters: []application.FileFilter{{
			DisplayName: strings.ToUpper(format) + " image",
			Pattern:     pattern,
		}},
	}).PromptForSingleSelection()
}

func run(assets fs.FS, version string) error {
	logo, err := fs.ReadFile(assets, "maiimg-logo.png")
	if err != nil {
		return err
	}
	host := &wailsHost{}
	service := desktop.NewService(host, version)
	app := application.New(application.Options{
		Name:        "MAImg",
		Description: "Offline GIF and image editor",
		Icon:        logo,
		Services:    []application.Service{application.NewService(service)},
		Linux:       application.LinuxOptions{ApplicationID: "website.modelai.MAImg"},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Assets: application.AssetOptions{
			Handler:        application.BundledAssetFileServer(assets),
			DisableLogging: true,
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					w.Header().Set("Content-Security-Policy", desktop.ContentSecurityPolicy)
					w.Header().Set("X-Content-Type-Options", "nosniff")
					if req.URL.Path == "/wails/runtime" && !editorRuntimeRequest(req) {
						http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
						return
					}
					if req.URL.Path == "/host.js" && req.Method == http.MethodGet {
						w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
						_, _ = w.Write(wailsBridge)
						return
					}
					next.ServeHTTP(w, req)
				})
			},
		},
	})
	host.app = app
	host.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "editor",
		Title:                      "MAImg",
		URL:                        "/",
		Width:                      1200,
		Height:                     800,
		MinWidth:                   740,
		MinHeight:                  570,
		BackgroundColour:           application.NewRGB(16, 18, 21),
		DefaultContextMenuDisabled: true,
	})
	return app.Run()
}

func editorRuntimeRequest(req *http.Request) bool {
	if req.Method != http.MethodPost || req.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	switch req.Header.Get("Origin") {
	case "", "wails://localhost", "http://wails.localhost":
		return true
	default:
		return false
	}
}
