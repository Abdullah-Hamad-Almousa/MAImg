//go:build freebsd || (linux && gtkhost)

package gtkhost

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include "host.h"
*/
import "C"

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"runtime"
	"runtime/cgo"
	"strings"
	"sync"
	"unsafe"

	"modelai.website/maiimg/internal/desktop"
	"modelai.website/maiimg/internal/imaging"
)

//go:embed bridge.js
var bridge []byte

const gtkPolicy = "default-src 'none'; script-src maiimg://app; style-src maiimg://app 'unsafe-inline'; img-src maiimg://app data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type host struct {
	assets  fs.FS
	ctx     context.Context
	native  *C.MaiImgHost
	service *desktop.Service
	workers sync.WaitGroup
}

func Run(assets fs.FS, version string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithCancel(context.Background())
	h := &host{assets: assets, ctx: ctx}
	h.service = desktop.NewService(h, version)
	handle := cgo.NewHandle(h)
	defer handle.Delete()
	h.native = (*C.MaiImgHost)(C.calloc(1, C.size_t(C.sizeof_MaiImgHost)))
	defer C.free(unsafe.Pointer(h.native))
	h.native.handle = C.uintptr_t(handle)
	status := C.maiimg_run(h.native)
	cancel()
	h.workers.Wait()
	if status != 0 {
		return fmt.Errorf("GTK exited with status %d", status)
	}
	return nil
}

//export goGtkAsset
func goGtkAsset(handle C.uintptr_t, request *C.WebKitURISchemeRequest, uri, method *C.char) {
	h := cgo.Handle(handle).Value().(*host)
	name, local := strings.CutPrefix(C.GoString(uri), "maiimg://app/")
	var contents []byte
	contentType := "text/plain; charset=utf-8"
	status := C.uint(404)
	if local && C.GoString(method) == "GET" {
		if name == "" {
			name = "index.html"
		}
		if name == "host.js" {
			contents = bridge
		} else if fs.ValidPath(name) {
			contents, _ = fs.ReadFile(h.assets, name)
		}
		if contents != nil {
			switch path.Ext(name) {
			case ".html":
				contentType = "text/html"
			case ".js":
				contentType = "text/javascript"
			case ".css":
				contentType = "text/css"
			case ".png":
				contentType = "image/png"
			default:
				contentType = "application/octet-stream"
			}
			status = 200
		}
	}
	if status == 404 {
		contents = []byte("Not found")
	}
	mediaType, policy := C.CString(contentType), C.CString(gtkPolicy)
	defer C.free(unsafe.Pointer(mediaType))
	defer C.free(unsafe.Pointer(policy))
	C.maiimg_asset(request, C.CBytes(contents), C.size_t(len(contents)), mediaType, policy, status)
}

//export goGtkMessage
func goGtkMessage(handle C.uintptr_t, raw *C.char, reply *C.MaiImgReply) {
	h := cgo.Handle(handle).Value().(*host)
	request := C.GoString(raw)
	h.workers.Go(func() {
		result, err := h.dispatch(request)
		if err == nil {
			var payload []byte
			payload, err = json.Marshal(result)
			if err == nil {
				C.maiimg_reply(reply, C.CString(string(payload)), 0)
				return
			}
		}
		C.maiimg_reply(reply, C.CString(err.Error()), 1)
	})
}

func (h *host) dispatch(raw string) (any, error) {
	var request struct {
		Method   string          `json:"method"`
		Argument json.RawMessage `json:"argument"`
	}
	if err := json.Unmarshal([]byte(raw), &request); err != nil {
		return nil, errors.New("Invalid editor request.")
	}
	switch request.Method {
	case "open":
		return h.service.Open()
	case "openWebsite":
		return nil, h.service.OpenWebsite()
	case "openFeatureRequest":
		return nil, h.service.OpenFeatureRequest()
	case "checkForUpdates":
		return h.service.CheckForUpdates(h.ctx)
	case "openRelease":
		var link desktop.ReleaseLink
		if err := json.Unmarshal(request.Argument, &link); err != nil {
			return nil, errors.New("Invalid release link.")
		}
		return nil, h.service.OpenRelease(link)
	case "preview":
		var frame int
		if err := json.Unmarshal(request.Argument, &frame); err != nil {
			return nil, errors.New("Invalid preview frame.")
		}
		return h.service.Preview(h.ctx, frame)
	case "exportImage":
		var options imaging.ExportOptions
		if err := json.Unmarshal(request.Argument, &options); err != nil {
			return nil, errors.New("Invalid crop settings.")
		}
		return h.service.ExportImage(h.ctx, options)
	case "cancelExport":
		h.service.CancelExport()
		return nil, nil
	default:
		return nil, errors.New("Unknown editor operation.")
	}
}

func (h *host) OpenURL(url string) error {
	uri := C.CString(url)
	defer C.free(unsafe.Pointer(uri))
	var failure *C.GError
	if C.g_app_info_launch_default_for_uri(uri, nil, &failure) != 0 {
		return nil
	}
	if failure != nil {
		defer C.g_error_free(failure)
		return errors.New(C.GoString(failure.message))
	}
	return errors.New("could not launch the default browser")
}

type choiceResult struct {
	path string
	err  error
}

func (h *host) OpenImage() (string, error) {
	return h.choose(nil, nil)
}

func (h *host) SaveImage(name, format string) (string, error) {
	return h.choose(C.CString(name), C.CString(format))
}

func (h *host) choose(name, format *C.char) (string, error) {
	result := make(chan choiceResult, 1)
	handle := cgo.NewHandle(result)
	defer handle.Delete()
	C.maiimg_choose(h.native, C.uintptr_t(handle), name, format)
	select {
	case answer := <-result:
		return answer.path, answer.err
	case <-h.ctx.Done():
		return "", h.ctx.Err()
	}
}

//export goGtkChoice
func goGtkChoice(handle C.uintptr_t, path, message *C.char) {
	result := choiceResult{path: C.GoString(path)}
	if message != nil {
		result.err = errors.New(C.GoString(message))
	}
	cgo.Handle(handle).Value().(chan choiceResult) <- result
}
