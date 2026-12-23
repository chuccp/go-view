//go:build windows

package win32

import (
	"net/url"
	"strings"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const wmDropFiles = 0x0233

var (
	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryPoint  = shell32.NewProc("DragQueryPoint")
	procDragFinish      = shell32.NewProc("DragFinish")
)

func acceptDroppedFiles(hwnd uintptr, accept bool) {
	value := uintptr(0)
	if accept {
		value = 1
	}
	procDragAcceptFiles.Call(hwnd, value)
}

func (w *win32Window) handleDroppedFiles(drop uintptr) {
	if w == nil || w.host == nil || drop == 0 {
		return
	}
	defer procDragFinish.Call(drop)
	host, ok := w.host.(system.DragDropHost)
	if !ok {
		return
	}
	files := droppedFiles(drop)
	data := system.ClipboardData{Files: files}
	if len(files) > 0 {
		var uris strings.Builder
		for _, path := range files {
			uris.WriteString(fileURI(path))
			uris.WriteByte('\n')
		}
		data.Items = append(data.Items, system.ClipboardItem{
			MIME: "text/uri-list",
			Data: []byte(uris.String()),
		})
	}
	var point point
	procDragQueryPoint.Call(drop, uintptr(unsafe.Pointer(&point)))
	scale := float64(w.dpi()) / 96
	if scale <= 0 {
		scale = 1
	}
	host.Drop(data, float32(point.x)/float32(scale), float32(point.y)/float32(scale))
}

func droppedFiles(drop uintptr) []string {
	count, _, _ := procDragQueryFileW.Call(drop, 0xffffffff, 0, 0)
	files := make([]string, 0, count)
	for index := uintptr(0); index < count; index++ {
		length, _, _ := procDragQueryFileW.Call(drop, index, 0, 0)
		if length == 0 {
			continue
		}
		buffer := make([]uint16, length+1)
		procDragQueryFileW.Call(
			drop,
			index,
			uintptr(unsafe.Pointer(&buffer[0])),
			length+1,
		)
		files = append(files, syscall.UTF16ToString(buffer))
	}
	return files
}

func fileURI(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}
