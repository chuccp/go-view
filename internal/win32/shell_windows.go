//go:build windows

package win32

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	swShownormal       = 1
	foDelete           = 3
	fofAllowUndo       = 0x0040
	fofWantNukeWarning = 0x4000
)

type shellFileOpW struct {
	hwnd                 uintptr
	function             uint32
	from                 *uint16
	to                   *uint16
	flags                uint16
	anyOperationsAborted int32
	nameMappings         uintptr
	progressTitle        *uint16
}

var (
	procShellExecuteW    = shell32.NewProc("ShellExecuteW")
	procSHFileOperationW = shell32.NewProc("SHFileOperationW")
	procMessageBeepW     = user32.NewProc("MessageBeep")
)

var _ system.ShellBackend = (*Platform)(nil)

// OpenExternal opens a URL with ShellExecuteW.
func (p *Platform) OpenExternal(address string) error {
	return shellOpen(address, "")
}

// OpenPath opens a path with its registered application.
func (p *Platform) OpenPath(path string) error {
	return shellOpen(path, "")
}

// ShowInFolder opens Explorer with the path selected.
func (p *Platform) ShowInFolder(path string) error {
	command := exec.Command("explorer.exe", "/select,"+path)
	if err := command.Start(); err != nil {
		return fmt.Errorf("goview: reveal path: %w", err)
	}
	return command.Process.Release()
}

// Trash moves a file to the Recycle Bin with undo enabled.
func (p *Platform) Trash(path string) error {
	units := append(syscall.StringToUTF16(path), 0)
	operation := shellFileOpW{
		function: foDelete,
		from:     &units[0],
		flags:    fofAllowUndo | fofWantNukeWarning,
	}
	result, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&operation)))
	if result != 0 {
		return fmt.Errorf("goview: move to Recycle Bin failed (0x%x)", result)
	}
	if operation.anyOperationsAborted != 0 {
		return errors.New("goview: move to Recycle Bin canceled")
	}
	return nil
}

// Beep plays the Windows information sound.
func (p *Platform) Beep() error {
	result, _, _ := procMessageBeepW.Call(0x40)
	if result == 0 {
		return errors.New("goview: MessageBeep failed")
	}
	return nil
}

func shellOpen(target, parameters string) error {
	operation, _ := syscall.UTF16PtrFromString("open")
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var parametersPtr *uint16
	if parameters != "" {
		parametersPtr, err = syscall.UTF16PtrFromString(parameters)
		if err != nil {
			return err
		}
	}
	result, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(operation)),
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(unsafe.Pointer(parametersPtr)),
		0,
		swShownormal,
	)
	if result <= 32 {
		return fmt.Errorf("goview: ShellExecuteW failed (%d)", result)
	}
	return nil
}
