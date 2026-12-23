//go:build windows

package win32

import (
	"errors"
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const cfHDrop = 15

type dropFiles struct {
	pFiles uint32
	pt     point
	fNC    int32
	fWide  int32
}

var (
	_ system.RichClipboardBackend = (*Platform)(nil)

	procRegisterClipboardFormatW = user32.NewProc("RegisterClipboardFormatW")
	procDragQueryFileW           = shell32.NewProc("DragQueryFileW")
)

// ReadClipboard reads requested MIME representations and files.
func (p *Platform) ReadClipboard(formats []string) (system.ClipboardData, error) {
	if p == nil {
		return system.ClipboardData{}, errors.New("goview: nil Win32 platform")
	}
	owner := clipboardWindow()
	if owner == 0 || !openClipboard(owner) {
		return system.ClipboardData{}, errors.New("goview: could not open clipboard")
	}
	defer procCloseClipboard.Call()

	if len(formats) == 0 {
		formats = []string{"text/plain", "text/html", "image/png", "text/uri-list"}
	}
	result := system.ClipboardData{}
	for _, mime := range formats {
		format := clipboardFormat(mime)
		if format == 0 {
			continue
		}
		if mime == "text/plain" {
			if value, ok := readClipboardText(format); ok {
				result.Items = append(result.Items, system.ClipboardItem{
					MIME: mime, Data: []byte(value),
				})
			}
			continue
		}
		if value, ok := readClipboardBytes(format); ok {
			result.Items = append(result.Items, system.ClipboardItem{MIME: mime, Data: value})
		}
	}
	result.Files = readClipboardFiles()
	return result, nil
}

// WriteClipboard replaces all supported clipboard formats.
func (p *Platform) WriteClipboard(data system.ClipboardData) error {
	if p == nil {
		return errors.New("goview: nil Win32 platform")
	}
	owner := clipboardWindow()
	if owner == 0 || !openClipboard(owner) {
		return errors.New("goview: could not open clipboard")
	}
	defer procCloseClipboard.Call()
	if ret, _, _ := procEmptyClipboard.Call(); ret == 0 {
		return errors.New("goview: EmptyClipboard failed")
	}
	for _, item := range data.Items {
		format := clipboardFormat(item.MIME)
		if format == 0 {
			return fmt.Errorf("goview: unsupported clipboard MIME %q", item.MIME)
		}
		var value []byte
		if item.MIME == "text/plain" {
			units, err := syscall.UTF16FromString(string(item.Data))
			if err != nil {
				return err
			}
			value = unsafe.Slice((*byte)(unsafe.Pointer(&units[0])), len(units)*2)
		} else {
			value = item.Data
		}
		if !writeClipboardBytes(format, value) {
			return fmt.Errorf("goview: clipboard write failed for %s", item.MIME)
		}
	}
	if len(data.Files) > 0 {
		if !writeClipboardFiles(data.Files) {
			return errors.New("goview: clipboard file list write failed")
		}
	}
	return nil
}

// ClearClipboard empties the Win32 clipboard.
func (p *Platform) ClearClipboard() error {
	owner := clipboardWindow()
	if owner == 0 || !openClipboard(owner) {
		return errors.New("goview: could not open clipboard")
	}
	defer procCloseClipboard.Call()
	if ret, _, _ := procEmptyClipboard.Call(); ret == 0 {
		return errors.New("goview: EmptyClipboard failed")
	}
	return nil
}

func clipboardFormat(mime string) uint32 {
	switch mime {
	case "text/plain":
		return cfUnicodeText
	case "text/html":
		return registerClipboardFormat("HTML Format")
	case "image/png":
		return registerClipboardFormat("PNG")
	case "text/uri-list":
		return cfHDrop
	default:
		if mime == "" {
			return 0
		}
		return registerClipboardFormat(mime)
	}
}

func registerClipboardFormat(name string) uint32 {
	value, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	result, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(value)))
	return uint32(result)
}

func readClipboardBytes(format uint32) ([]byte, bool) {
	handle, _, _ := procGetClipboardData.Call(uintptr(format))
	if handle == 0 {
		return nil, false
	}
	pointer, _, _ := procGlobalLock.Call(handle)
	if pointer == 0 {
		return nil, false
	}
	defer procGlobalUnlock.Call(handle)
	size, _, _ := procGlobalSize.Call(handle)
	if size == 0 {
		return nil, true
	}
	bytes := unsafe.Slice((*byte)(clipboardPointer(pointer)), int(size))
	return append([]byte(nil), bytes...), true
}

func readClipboardText(format uint32) (string, bool) {
	handle, _, _ := procGetClipboardData.Call(uintptr(format))
	if handle == 0 {
		return "", false
	}
	pointer, _, _ := procGlobalLock.Call(handle)
	if pointer == 0 {
		return "", false
	}
	defer procGlobalUnlock.Call(handle)
	size, _, _ := procGlobalSize.Call(handle)
	if size < 2 {
		return "", true
	}
	units := unsafe.Slice((*uint16)(clipboardPointer(pointer)), int(size/2))
	end := 0
	for end < len(units) && units[end] != 0 {
		end++
	}
	return string(utf16.Decode(units[:end])), true
}

func readClipboardFiles() []string {
	handle, _, _ := procGetClipboardData.Call(cfHDrop)
	if handle == 0 {
		return nil
	}
	count, _, _ := procDragQueryFileW.Call(handle, 0xffffffff, 0, 0)
	files := make([]string, 0, count)
	for index := uintptr(0); index < count; index++ {
		length, _, _ := procDragQueryFileW.Call(handle, index, 0, 0)
		if length == 0 {
			continue
		}
		buffer := make([]uint16, length+1)
		procDragQueryFileW.Call(
			handle,
			index,
			uintptr(unsafe.Pointer(&buffer[0])),
			length+1,
		)
		files = append(files, syscall.UTF16ToString(buffer))
	}
	return files
}

func writeClipboardBytes(format uint32, data []byte) bool {
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if handle == 0 {
		return false
	}
	pointer, _, _ := procGlobalLock.Call(handle)
	if pointer == 0 {
		procGlobalFree.Call(handle)
		return false
	}
	if len(data) > 0 {
		copy(unsafe.Slice((*byte)(clipboardPointer(pointer)), len(data)), data)
	}
	procGlobalUnlock.Call(handle)
	if result, _, _ := procSetClipboardData.Call(uintptr(format), handle); result == 0 {
		procGlobalFree.Call(handle)
		return false
	}
	return true
}

func writeClipboardFiles(paths []string) bool {
	var units []uint16
	for _, path := range paths {
		value, err := syscall.UTF16FromString(path)
		if err != nil {
			return false
		}
		units = append(units, value...)
	}
	units = append(units, 0)
	header := dropFiles{
		pFiles: uint32(unsafe.Sizeof(dropFiles{})),
		fWide:  1,
	}
	size := int(unsafe.Sizeof(header)) + len(units)*2
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(size))
	if handle == 0 {
		return false
	}
	pointer, _, _ := procGlobalLock.Call(handle)
	if pointer == 0 {
		procGlobalFree.Call(handle)
		return false
	}
	base := clipboardPointer(pointer)
	*(*dropFiles)(base) = header
	target := unsafe.Slice(
		(*uint16)(unsafe.Add(base, unsafe.Sizeof(header))),
		len(units),
	)
	copy(target, units)
	procGlobalUnlock.Call(handle)
	if result, _, _ := procSetClipboardData.Call(cfHDrop, handle); result == 0 {
		procGlobalFree.Call(handle)
		return false
	}
	return true
}
