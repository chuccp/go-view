//go:build darwin

package cocoa

import (
	"errors"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

var _ system.ShellBackend = (*Platform)(nil)

// OpenExternal opens a URL with the default system handler.
func (p *Platform) OpenExternal(address string) error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	url := objc.ID(objc.GetClass("NSURL")).Send(selector("URLWithString:"), nsString(address))
	if url == 0 {
		return errors.New("goview: invalid URL")
	}
	if objc.ID(objc.GetClass("NSWorkspace")).
		Send(selector("sharedWorkspace")).
		Send(selector("openURL:"), url) == 0 {
		return errors.New("goview: NSWorkspace could not open URL")
	}
	return nil
}

// OpenPath opens a file or directory with its default application.
func (p *Platform) OpenPath(path string) error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	url := objc.ID(objc.GetClass("NSURL")).Send(selector("fileURLWithPath:"), nsString(path))
	if url == 0 || objc.ID(objc.GetClass("NSWorkspace")).
		Send(selector("sharedWorkspace")).
		Send(selector("openURL:"), url) == 0 {
		return errors.New("goview: could not open path")
	}
	return nil
}

// ShowInFolder selects the path in Finder.
func (p *Platform) ShowInFolder(path string) error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(selector("sharedWorkspace"))
	if workspace.Send(
		selector("selectFile:inFileViewerRootedAtPath:"),
		nsString(path),
		nsString(""),
	) == 0 {
		return errors.New("goview: could not reveal path in Finder")
	}
	return nil
}

// Trash moves the path to the macOS Trash.
func (p *Platform) Trash(path string) error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	url := objc.ID(objc.GetClass("NSURL")).Send(selector("fileURLWithPath:"), nsString(path))
	manager := objc.ID(objc.GetClass("NSFileManager")).Send(selector("defaultManager"))
	if url == 0 || objc.Send[bool](
		manager,
		selector("trashItemAtURL:resultingItemURL:error:"),
		url,
		objc.ID(0),
		objc.ID(0),
	) == false {
		return errors.New("goview: could not move path to Trash")
	}
	return nil
}

// Beep plays the system alert sound.
func (p *Platform) Beep() error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	objc.ID(objc.GetClass("NSSound")).Send(selector("beep"))
	return nil
}
