//go:build windows

package win32

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	ofnReadOnly        = 0x00000001
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnAllowMulti      = 0x00000200
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnExplorer        = 0x00080000

	mbOKCancel     = 0x00000001
	mbYesNo        = 0x00000004
	mbIconWarning  = 0x00000030
	mbIconQuestion = 0x00000020
	mbDefault2     = 0x00000100
	idOK           = 1
	idYes          = 6
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

var (
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")
	procCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
	procMessageBoxW          = user32.NewProc("MessageBoxW")
)

var _ system.NativeDialogBackend = (*win32Window)(nil)

// OpenFileDialog shows the native Common Item Dialog-backed file picker.
func (w *win32Window) OpenFileDialog(options system.FileDialogOptions) ([]string, error) {
	if w == nil || w.hwnd == 0 {
		return nil, errors.New("goview: native window is unavailable")
	}
	if options.AllowDirectories {
		return nil, errors.New("goview: directory selection is not supported on Windows")
	}

	flags := uint32(ofnExplorer | ofnNoChangeDir | ofnPathMustExist | ofnFileMustExist)
	if options.AllowMultiple {
		flags |= ofnAllowMulti
	}
	buffer := make([]uint16, 32768)
	if options.InitialFile != "" {
		copyUTF16(buffer, options.InitialFile)
	}
	dialog := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:   w.hwnd,
		lpstrFile:   &buffer[0],
		nMaxFile:    uint32(len(buffer)),
		flags:       flags,
	}
	title, titlePtr := optionalUTF16(options.Title)
	defer keepAlive(title)
	dialog.lpstrTitle = titlePtr
	initialDir, initialDirPtr := optionalUTF16(options.InitialDirectory)
	defer keepAlive(initialDir)
	dialog.lpstrInitialDir = initialDirPtr
	filter := filterUTF16(options.Filters)
	if len(filter) > 0 {
		dialog.lpstrFilter = &filter[0]
	}
	result, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&dialog)))
	if result == 0 {
		if code := commonDialogError(); code != 0 {
			return nil, fmt.Errorf("goview: GetOpenFileNameW failed (0x%x)", code)
		}
		return nil, nil
	}
	return parseOpenFileNames(buffer), nil
}

// SaveFileDialog shows the native save dialog.
func (w *win32Window) SaveFileDialog(options system.FileDialogOptions) (string, error) {
	if w == nil || w.hwnd == 0 {
		return "", errors.New("goview: native window is unavailable")
	}
	buffer := make([]uint16, 32768)
	if options.InitialFile != "" {
		copyUTF16(buffer, options.InitialFile)
	}
	dialog := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:   w.hwnd,
		lpstrFile:   &buffer[0],
		nMaxFile:    uint32(len(buffer)),
		flags:       ofnExplorer | ofnNoChangeDir | ofnPathMustExist | ofnOverwritePrompt,
	}
	title, titlePtr := optionalUTF16(options.Title)
	defer keepAlive(title)
	dialog.lpstrTitle = titlePtr
	initialDir, initialDirPtr := optionalUTF16(options.InitialDirectory)
	defer keepAlive(initialDir)
	dialog.lpstrInitialDir = initialDirPtr
	filter := filterUTF16(options.Filters)
	if len(filter) > 0 {
		dialog.lpstrFilter = &filter[0]
	}
	if extension := firstExtension(options.Filters); extension != "" {
		defaultExtension, defaultPtr := optionalUTF16(extension)
		defer keepAlive(defaultExtension)
		dialog.lpstrDefExt = defaultPtr
	}
	result, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&dialog)))
	if result == 0 {
		if code := commonDialogError(); code != 0 {
			return "", fmt.Errorf("goview: GetSaveFileNameW failed (0x%x)", code)
		}
		return "", nil
	}
	return syscall.UTF16ToString(buffer), nil
}

// ConfirmDialog shows a native MessageBoxW prompt.
func (w *win32Window) ConfirmDialog(options system.ConfirmDialogOptions) (bool, error) {
	if w == nil || w.hwnd == 0 {
		return false, errors.New("goview: native window is unavailable")
	}
	title := strings.TrimSpace(options.Title)
	if title == "" {
		title = "Confirm"
	}
	message := options.Message
	if message == "" {
		message = title
	}
	titleValue, titlePtr := optionalUTF16(title)
	defer keepAlive(titleValue)
	messageValue, messagePtr := optionalUTF16(message)
	defer keepAlive(messageValue)
	buttons := uint32(mbOKCancel)
	if options.ConfirmText != "" && options.CancelText != "" {
		// MessageBox uses standard button labels; custom labels stay available
		// on backends that expose a richer alert API.
		buttons = mbOKCancel
	}
	if options.Destructive {
		buttons |= mbIconWarning
	} else {
		buttons |= mbIconQuestion
	}
	if options.DefaultNo {
		buttons |= mbDefault2
	}
	result, _, _ := procMessageBoxW.Call(
		w.hwnd,
		uintptr(unsafe.Pointer(messagePtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(buttons),
	)
	return result == idOK || result == idYes, nil
}

func optionalUTF16(value string) ([]uint16, *uint16) {
	if value == "" {
		return nil, nil
	}
	units := append(utf16.Encode([]rune(value)), 0)
	return units, &units[0]
}

func keepAlive(_ []uint16) {}

func copyUTF16(dst []uint16, value string) {
	units := utf16.Encode([]rune(value))
	if len(units) >= len(dst) {
		units = units[:len(dst)-1]
	}
	copy(dst, units)
}

func filterUTF16(filters []system.FileFilter) []uint16 {
	var out []uint16
	for _, filter := range filters {
		extensions := make([]string, 0, len(filter.Extensions))
		for _, extension := range filter.Extensions {
			extension = strings.TrimPrefix(strings.TrimSpace(extension), ".")
			if extension != "" {
				extensions = append(extensions, "*."+extension)
			}
		}
		if len(extensions) == 0 {
			continue
		}
		name := strings.TrimSpace(filter.Name)
		if name == "" {
			name = strings.Join(extensions, ", ")
		}
		out = append(out, utf16.Encode([]rune(name))...)
		out = append(out, 0)
		out = append(out, utf16.Encode([]rune(strings.Join(extensions, ";:")))...)
		out = append(out, 0)
	}
	if len(out) > 0 {
		out = append(out, 0)
	}
	return out
}

func firstExtension(filters []system.FileFilter) string {
	for _, filter := range filters {
		for _, extension := range filter.Extensions {
			extension = strings.TrimPrefix(strings.TrimSpace(extension), ".")
			if extension != "" {
				return extension
			}
		}
	}
	return ""
}

func commonDialogError() uintptr {
	code, _, _ := procCommDlgExtendedError.Call()
	return code
}

func parseOpenFileNames(buffer []uint16) []string {
	firstEnd := indexUTF16Zero(buffer, 0)
	if firstEnd < 0 {
		return nil
	}
	first := syscall.UTF16ToString(buffer[:firstEnd])
	secondStart := firstEnd + 1
	if secondStart >= len(buffer) || buffer[secondStart] == 0 {
		if first == "" {
			return nil
		}
		return []string{first}
	}
	paths := make([]string, 0, 4)
	for position := secondStart; position < len(buffer) && buffer[position] != 0; {
		end := indexUTF16Zero(buffer, position)
		if end < 0 {
			break
		}
		name := syscall.UTF16ToString(buffer[position:end])
		if name != "" {
			paths = append(paths, filepath.Join(first, name))
		}
		position = end + 1
	}
	return paths
}

func indexUTF16Zero(buffer []uint16, start int) int {
	for index := max(start, 0); index < len(buffer); index++ {
		if buffer[index] == 0 {
			return index
		}
	}
	return -1
}
