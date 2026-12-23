//go:build darwin

package cocoa

import (
	"errors"
	"strings"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

var _ system.NativeDialogBackend = (*cocoaWindow)(nil)

// OpenFileDialog shows an application-modal NSOpenPanel.
func (w *cocoaWindow) OpenFileDialog(options system.FileDialogOptions) ([]string, error) {
	if err := w.dialogReady(); err != nil {
		return nil, err
	}
	panel := objc.ID(objc.GetClass("NSOpenPanel")).Send(selector("openPanel"))
	if panel == 0 {
		return nil, errors.New("goview: failed to create NSOpenPanel")
	}
	w.configureFilePanel(panel, options)
	panel.Send(selector("setCanChooseFiles:"), true)
	panel.Send(selector("setCanChooseDirectories:"), options.AllowDirectories)
	panel.Send(selector("setAllowsMultipleSelection:"), options.AllowMultiple)
	panel.Send(selector("setResolvesAliases:"), true)
	if panel.Send(selector("runModal")) != 1 {
		return nil, nil
	}

	urls := panel.Send(selector("URLs"))
	count := objc.Send[uint64](urls, selector("count"))
	paths := make([]string, 0, count)
	for index := uint64(0); index < count; index++ {
		url := urls.Send(selector("objectAtIndex:"), index)
		path := url.Send(selector("path"))
		if path != 0 {
			if value := stringFromID(path); value != "" {
				paths = append(paths, value)
			}
		}
	}
	return paths, nil
}

// SaveFileDialog shows an application-modal NSSavePanel.
func (w *cocoaWindow) SaveFileDialog(options system.FileDialogOptions) (string, error) {
	if err := w.dialogReady(); err != nil {
		return "", err
	}
	panel := objc.ID(objc.GetClass("NSSavePanel")).Send(selector("savePanel"))
	if panel == 0 {
		return "", errors.New("goview: failed to create NSSavePanel")
	}
	w.configureFilePanel(panel, options)
	panel.Send(selector("setCanCreateDirectories:"), true)
	panel.Send(selector("setExtensionHidden:"), false)
	if options.InitialFile != "" {
		panel.Send(selector("setNameFieldStringValue:"), nsString(options.InitialFile))
	}
	if panel.Send(selector("runModal")) != 1 {
		return "", nil
	}
	path := panel.Send(selector("URL")).Send(selector("path"))
	if path == 0 {
		return "", nil
	}
	return stringFromID(path), nil
}

// ConfirmDialog shows an application-modal NSAlert.
func (w *cocoaWindow) ConfirmDialog(options system.ConfirmDialogOptions) (bool, error) {
	if err := w.dialogReady(); err != nil {
		return false, err
	}
	alert := objc.ID(objc.GetClass("NSAlert")).
		Send(selector("alloc")).
		Send(selector("init"))
	if alert == 0 {
		return false, errors.New("goview: failed to create NSAlert")
	}
	defer autorelease(alert)

	title := strings.TrimSpace(options.Title)
	if title == "" {
		title = "Confirm"
	}
	alert.Send(selector("setMessageText:"), nsString(title))
	if options.Message != "" {
		alert.Send(selector("setInformativeText:"), nsString(options.Message))
	}
	style := uint64(1)
	if options.Destructive {
		style = 2
	}
	alert.Send(selector("setAlertStyle:"), style)

	confirmText := strings.TrimSpace(options.ConfirmText)
	if confirmText == "" {
		confirmText = "OK"
	}
	cancelText := strings.TrimSpace(options.CancelText)
	if cancelText == "" {
		cancelText = "Cancel"
	}
	confirmFirst := !options.DefaultNo
	if confirmFirst {
		alert.Send(selector("addButtonWithTitle:"), nsString(confirmText))
		alert.Send(selector("addButtonWithTitle:"), nsString(cancelText))
	} else {
		alert.Send(selector("addButtonWithTitle:"), nsString(cancelText))
		alert.Send(selector("addButtonWithTitle:"), nsString(confirmText))
	}
	response := alert.Send(selector("runModal"))
	if confirmFirst {
		return response == 1000, nil
	}
	return response == 1001, nil
}

func (w *cocoaWindow) dialogReady() error {
	if w == nil || w.window == 0 {
		return errors.New("goview: native window is unavailable")
	}
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	if !isMainThread() {
		return errors.New("goview: Cocoa dialogs must run on the main thread")
	}
	return nil
}

func (w *cocoaWindow) configureFilePanel(panel objc.ID, options system.FileDialogOptions) {
	if title := strings.TrimSpace(options.Title); title != "" {
		panel.Send(selector("setTitle:"), nsString(title))
	}
	if message := strings.TrimSpace(options.Message); message != "" {
		if panel.Send(selector("respondsToSelector:"), selector("setMessage:")) != 0 {
			panel.Send(selector("setMessage:"), nsString(message))
		}
	}
	if options.InitialDirectory != "" {
		url := objc.ID(objc.GetClass("NSURL")).Send(
			selector("fileURLWithPath:"),
			nsString(options.InitialDirectory),
		)
		if url != 0 {
			panel.Send(selector("setDirectoryURL:"), url)
		}
	}
	var extensions []string
	seen := make(map[string]bool)
	for _, filter := range options.Filters {
		for _, extension := range filter.Extensions {
			extension = strings.TrimPrefix(strings.TrimSpace(extension), ".")
			if extension != "" && !seen[extension] {
				seen[extension] = true
				extensions = append(extensions, extension)
			}
		}
	}
	if len(extensions) == 0 {
		return
	}
	array := objc.ID(objc.GetClass("NSMutableArray")).
		Send(selector("arrayWithCapacity:"), uint64(len(extensions)))
	for _, extension := range extensions {
		array.Send(selector("addObject:"), nsString(extension))
	}
	if panel.Send(selector("respondsToSelector:"), selector("setAllowedFileTypes:")) != 0 {
		panel.Send(selector("setAllowedFileTypes:"), array)
	}
}
