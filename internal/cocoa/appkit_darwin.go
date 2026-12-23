//go:build darwin

// Package cocoa implements the native macOS window backend with AppKit.
package cocoa

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"structs"
	"sync"
	"unicode/utf8"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/cstrings"
	"github.com/ebitengine/purego/objc"
)

type nsPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type nsSize struct {
	_             structs.HostLayout
	Width, Height float64
}

type nsRect struct {
	_      structs.HostLayout
	Origin nsPoint
	Size   nsSize
}

type nsRange struct {
	_        structs.HostLayout
	Location uint64
	Length   uint64
}

const (
	nsNotFound uint64 = ^uint64(0)

	nsApplicationActivationPolicyRegular uint64 = 0
	nsTabbingModeDisallowed              uint64 = 2
	nsBackingStoreBuffered               uint64 = 2
	nsWindowStyleTitled                  uint64 = 1 << 0
	nsWindowStyleClosable                uint64 = 1 << 1
	nsWindowStyleMiniaturizable          uint64 = 1 << 2
	nsWindowStyleResizable               uint64 = 1 << 3
	nsWindowStyleFullSizeContentView     uint64 = 1 << 15
	nsWindowTitleHidden                  uint64 = 1

	nsEventModifierShift   uint64 = 1 << 17
	nsEventModifierControl uint64 = 1 << 18
	nsEventModifierOption  uint64 = 1 << 19
	nsEventModifierCommand uint64 = 1 << 20

	nsTrackingMouseEnteredAndExited uint64 = 0x01
	nsTrackingMouseMoved            uint64 = 0x02
	nsTrackingCursorUpdate          uint64 = 0x04
	nsTrackingActiveInKeyWindow     uint64 = 0x20
	nsTrackingInVisibleRect         uint64 = 0x200

	nsTerminateCancel uint = 0
	nsTerminateNow    uint = 1
)

var (
	graphicsOnce sync.Once
	graphicsErr  error
	appKitOnce   sync.Once
	appKitErr    error

	cocoaFramework            uintptr
	coreGraphicsLib           uintptr
	coreTextLib               uintptr
	coreFoundationLib         uintptr
	appDelegateClass          objc.Class
	windowClass               objc.Class
	viewClass                 objc.Class
	windowDelegateClass       objc.Class
	accessibilityClass        objc.Class
	notificationDelegateClass objc.Class
	applicationDelegate       objc.ID
	notificationDelegate      objc.ID
	mainThreadFn              func() int32
	postAccessibility         func(objc.ID, objc.ID, objc.ID)
	selectorCache             sync.Map
	customMenu                []system.MenuItem
	customMenuHandler         func(int)
	trayStatusItem            objc.ID
	trayHandler               func(int)
	contextMenuHandler        func(int)
)

func ensureGraphicsRuntime() error {
	graphicsOnce.Do(func() {
		var err error
		cocoaFramework, err = purego.Dlopen(
			"/System/Library/Frameworks/Cocoa.framework/Cocoa",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			graphicsErr = fmt.Errorf("goview: load Cocoa: %w", err)
			return
		}
		coreGraphicsLib, err = purego.Dlopen(
			"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			graphicsErr = fmt.Errorf("goview: load CoreGraphics: %w", err)
			return
		}
		coreTextLib, err = purego.Dlopen(
			"/System/Library/Frameworks/CoreText.framework/CoreText",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			graphicsErr = fmt.Errorf("goview: load CoreText: %w", err)
			return
		}
		coreFoundationLib, err = purego.Dlopen(
			"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			graphicsErr = fmt.Errorf("goview: load CoreFoundation: %w", err)
			return
		}
		systemLib, err := purego.Dlopen(
			"/usr/lib/libSystem.B.dylib",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			graphicsErr = fmt.Errorf("goview: load libSystem: %w", err)
			return
		}
		purego.RegisterLibFunc(&mainThreadFn, systemLib, "pthread_main_np")
		symbol, accessibilityErr := purego.Dlsym(cocoaFramework, "NSAccessibilityPostNotificationWithUserInfo")
		if accessibilityErr != nil {
			graphicsErr = accessibilityErr
			return
		}
		purego.RegisterFunc(&postAccessibility, symbol)
		if err := loadGraphicsRuntime(systemLib); err != nil {
			graphicsErr = err
		}
	})
	return graphicsErr
}

func ensureAppKitRuntime() error {
	if err := ensureGraphicsRuntime(); err != nil {
		return err
	}
	appKitOnce.Do(func() {
		if err := registerAppKitClasses(); err != nil {
			appKitErr = err
			return
		}
		applicationDelegate = objc.ID(appDelegateClass).
			Send(selector("alloc")).
			Send(selector("init"))
		retain(applicationDelegate)

		app := application()
		app.Send(selector("setActivationPolicy:"), nsApplicationActivationPolicyRegular)
		app.Send(selector("setDelegate:"), applicationDelegate)
		installMenu(app)
	})
	return appKitErr
}

func registerAppKitClasses() error {
	if objc.GetClass("NSApplication") == 0 || objc.GetClass("NSView") == 0 {
		return errors.New("goview: AppKit classes are unavailable")
	}

	var err error
	windowClass, err = registerAppKitClass(
		"GoUIPureWindow", "NSWindow", "", nil, windowMethods(),
	)
	if err != nil {
		return fmt.Errorf("goview: register NSWindow subclass: %w", err)
	}
	viewClass, err = registerAppKitClass(
		"GoUIPureView", "NSView", "handle", reflect.TypeFor[uintptr](), viewMethods(),
		"NSTextInputClient", "NSDraggingDestination",
	)
	if err != nil {
		return fmt.Errorf("goview: register NSView subclass: %w", err)
	}
	accessibilityClass, err = registerAppKitClass(
		"GoUIPureAccessibilityElement", "NSAccessibilityElement",
		"handle", reflect.TypeFor[uint64](), accessibilityElementMethods(),
		"NSAccessibility",
	)
	if err != nil {
		return fmt.Errorf("goview: register accessibility element: %w", err)
	}
	windowDelegateClass, err = registerAppKitClass(
		"GoUIPureWindowDelegate", "NSObject",
		"handle", reflect.TypeFor[uintptr](), windowDelegateMethods(),
		"NSWindowDelegate",
	)
	if err != nil {
		return fmt.Errorf("goview: register NSWindow delegate: %w", err)
	}
	notificationDelegateClass, err = registerAppKitClass(
		"GoUIPureNotificationDelegate", "NSObject", "", nil, notificationDelegateMethods(),
		"NSUserNotificationCenterDelegate",
	)
	if err != nil {
		return fmt.Errorf("goview: register notification delegate: %w", err)
	}
	appDelegateClass, err = registerAppKitClass(
		"GoUIPureApplicationDelegate", "NSObject", "", nil, applicationDelegateMethods(),
		"NSApplicationDelegate",
	)
	if err != nil {
		return fmt.Errorf("goview: register NSApplication delegate: %w", err)
	}
	return nil
}

func registerAppKitClass(
	name, superName, fieldName string,
	fieldType reflect.Type,
	methods []objc.MethodDef,
	protocolNames ...string,
) (objc.Class, error) {
	var protocols []*objc.Protocol
	for _, name := range protocolNames {
		if protocol := objc.GetProtocol(name); protocol != nil {
			protocols = append(protocols, protocol)
		}
	}
	var fields []objc.FieldDef
	if fieldName != "" {
		fields = []objc.FieldDef{{
			Name:      fieldName,
			Type:      fieldType,
			Attribute: objc.ReadWrite,
		}}
	}
	return objc.RegisterClass(name, objc.GetClass(superName), protocols, fields, methods)
}

func selector(name string) objc.SEL {
	if cached, ok := selectorCache.Load(name); ok {
		return cached.(objc.SEL)
	}
	value := objc.RegisterName(name)
	selectorCache.Store(name, value)
	return value
}

func nsString(value string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).
		Send(selector("stringWithUTF8String:"), value)
}

func retain(value objc.ID) objc.ID {
	if value != 0 {
		value.Send(selector("retain"))
	}
	return value
}

func autorelease(value objc.ID) {
	if value != 0 {
		value.Send(selector("autorelease"))
	}
}

func application() objc.ID {
	return objc.ID(objc.GetClass("NSApplication")).
		Send(selector("sharedApplication"))
}

func isMainThread() bool {
	return ensureGraphicsRuntime() == nil && mainThreadFn() != 0
}

func performOnMainThread(object objc.ID, method string) {
	if object == 0 {
		return
	}
	object.Send(
		selector("performSelectorOnMainThread:withObject:waitUntilDone:"),
		selector(method),
		objc.ID(0),
		false,
	)
}

func makeRect(x, y, width, height float64) nsRect {
	return nsRect{
		Origin: nsPoint{X: x, Y: y},
		Size:   nsSize{Width: width, Height: height},
	}
}

func makeRange(location, length uint64) nsRange {
	return nsRange{Location: location, Length: length}
}

func installMenu(app objc.ID) {
	appName := "go-view"
	processInfo := objc.ID(objc.GetClass("NSProcessInfo")).Send(selector("processInfo"))
	if name := processInfo.Send(selector("processName")); name != 0 {
		if value := stringFromID(name); value != "" {
			appName = value
		}
	}

	mainMenu := objc.ID(objc.GetClass("NSMenu")).
		Send(selector("alloc")).
		Send(selector("initWithTitle:"), nsString(""))
	appItem := menuItem(appName, "", "")
	appMenu := objc.ID(objc.GetClass("NSMenu")).
		Send(selector("alloc")).
		Send(selector("initWithTitle:"), nsString(appName))

	about := addMenuItem(appMenu, "About "+appName, "showAbout:", "")
	about.Send(selector("setTarget:"), applicationDelegate)
	appMenu.Send(selector("addItem:"), separatorItem())
	addMenuItem(appMenu, "Hide "+appName, "hide:", "h")
	hideOthers := addMenuItem(appMenu, "Hide Others", "hideOtherApplications:", "h")
	hideOthers.Send(selector("setKeyEquivalentModifierMask:"), nsEventModifierCommand|nsEventModifierOption)
	addMenuItem(appMenu, "Show All", "unhideAllApplications:", "")
	appMenu.Send(selector("addItem:"), separatorItem())
	quit := menuItem("Quit "+appName, "quitGoUI:", "q")
	quit.Send(selector("setTarget:"), applicationDelegate)
	appMenu.Send(selector("addItem:"), quit)
	appItem.Send(selector("setSubmenu:"), appMenu)
	mainMenu.Send(selector("addItem:"), appItem)

	for _, top := range customMenu {
		if len(top.Children) == 0 {
			continue
		}
		topItem := menuItem(top.Label, "", "")
		topMenu := objc.ID(objc.GetClass("NSMenu")).
			Send(selector("alloc")).
			Send(selector("initWithTitle:"), nsString(top.Label))
		for _, child := range top.Children {
			addPlatformMenuItem(topMenu, child, "menuAction:")
		}
		topItem.Send(selector("setSubmenu:"), topMenu)
		mainMenu.Send(selector("addItem:"), topItem)
	}

	windowItem := menuItem("Window", "", "")
	windowMenu := objc.ID(objc.GetClass("NSMenu")).
		Send(selector("alloc")).
		Send(selector("initWithTitle:"), nsString("Window"))
	closeItem := addMenuItem(windowMenu, "Close", "closeKeyWindow:", "w")
	closeItem.Send(selector("setTarget:"), applicationDelegate)
	addMenuItem(windowMenu, "Minimize", "performMiniaturize:", "m")
	addMenuItem(windowMenu, "Zoom", "performZoom:", "")
	windowMenu.Send(selector("addItem:"), separatorItem())
	addMenuItem(windowMenu, "Bring All to Front", "arrangeInFront:", "")
	windowItem.Send(selector("setSubmenu:"), windowMenu)
	mainMenu.Send(selector("addItem:"), windowItem)

	app.Send(selector("setWindowsMenu:"), windowMenu)
	app.Send(selector("setMainMenu:"), mainMenu)
}

func addPlatformMenuItem(menu objc.ID, item system.MenuItem, actionSelector string) {
	if item.Separator {
		menu.Send(selector("addItem:"), separatorItem())
		return
	}
	if item.Hidden {
		return
	}
	node := menuItem(item.Label, conditionalAction(item.ID, actionSelector), shortcutKey(item.Shortcut))
	if len(item.Children) > 0 {
		submenu := objc.ID(objc.GetClass("NSMenu")).
			Send(selector("alloc")).
			Send(selector("initWithTitle:"), nsString(item.Label))
		for _, child := range item.Children {
			addPlatformMenuItem(submenu, child, actionSelector)
		}
		node.Send(selector("setSubmenu:"), submenu)
	} else if item.ID != 0 {
		node.Send(selector("setTarget:"), applicationDelegate)
		node.Send(selector("setTag:"), int64(item.ID))
	}
	if item.Disabled {
		node.Send(selector("setEnabled:"), false)
	}
	if item.Shortcut.Key != "" {
		node.Send(selector("setKeyEquivalentModifierMask:"), shortcutModifiers(item.Shortcut))
	}
	if item.Type == system.MenuItemCheckbox || item.Type == system.MenuItemRadio {
		state := int64(0)
		if item.Checked {
			state = 1
		}
		node.Send(selector("setState:"), state)
	}
	menu.Send(selector("addItem:"), node)
	autorelease(node)
}

func conditionalAction(id int, actionSelector string) string {
	if id == 0 {
		return ""
	}
	return actionSelector
}

func shortcutKey(shortcut system.Shortcut) string {
	key := strings.ToLower(strings.TrimSpace(shortcut.Key))
	if key == "" {
		return ""
	}
	switch key {
	case "enter":
		return "\r"
	case "tab":
		return "\t"
	case "escape":
		return "\x1b"
	case "space":
		return " "
	case "backspace":
		return "\x08"
	case "delete":
		return string(rune(0xF728))
	case "insert":
		return string(rune(0xF727))
	case "home":
		return string(rune(0xF729))
	case "end":
		return string(rune(0xF72B))
	case "pageup":
		return string(rune(0xF72C))
	case "pagedown":
		return string(rune(0xF72D))
	case "up":
		return string(rune(0xF700))
	case "down":
		return string(rune(0xF701))
	case "left":
		return string(rune(0xF702))
	case "right":
		return string(rune(0xF703))
	}
	if strings.HasPrefix(key, "f") {
		var number int
		for _, r := range key[1:] {
			if r < '0' || r > '9' {
				return shortcut.Key
			}
			number = number*10 + int(r-'0')
		}
		if number >= 1 && number <= 24 {
			return string(rune(0xF704 + number - 1))
		}
	}
	if shortcut.Shift && utf8.RuneCountInString(key) == 1 {
		return strings.ToUpper(key)
	}
	return key
}

func shortcutModifiers(shortcut system.Shortcut) uint64 {
	var flags uint64
	if shortcut.Ctrl || shortcut.Command {
		flags |= nsEventModifierCommand
	}
	if shortcut.Shift {
		flags |= nsEventModifierShift
	}
	if shortcut.Alt {
		flags |= nsEventModifierOption
	}
	return flags
}

// SetMenu installs the configured application menu bar.
func SetMenu(items []system.MenuItem, handler func(int)) {
	customMenu = append([]system.MenuItem(nil), items...)
	customMenuHandler = handler
	if ensureAppKitRuntime() == nil && applicationDelegate != 0 {
		installMenu(application())
	}
}

// SetTray installs or removes the system status item.
func SetTray(tray *system.Tray, handler func(int)) {
	trayHandler = handler
	if err := ensureAppKitRuntime(); err != nil {
		return
	}
	if trayStatusItem != 0 {
		statusBar := objc.ID(objc.GetClass("NSStatusBar")).Send(selector("systemStatusBar"))
		statusBar.Send(selector("removeStatusItem:"), trayStatusItem)
		autorelease(trayStatusItem)
		trayStatusItem = 0
	}
	if tray == nil {
		return
	}
	statusBar := objc.ID(objc.GetClass("NSStatusBar")).Send(selector("systemStatusBar"))
	trayStatusItem = retain(statusBar.Send(selector("statusItemWithLength:"), float64(-1)))
	button := trayStatusItem.Send(selector("button"))
	button.Send(selector("setTitle:"), nsString(tray.Title))
	button.Send(selector("setToolTip:"), nsString(tray.Tooltip))
	trayMenu := objc.ID(objc.GetClass("NSMenu")).
		Send(selector("alloc")).
		Send(selector("initWithTitle:"), nsString(tray.Title))
	for _, item := range tray.Items {
		addPlatformMenuItem(trayMenu, item, "trayAction:")
	}
	trayStatusItem.Send(selector("setMenu:"), trayMenu)
}

func menuItem(title, action, key string) objc.ID {
	var actionValue objc.SEL
	if action != "" {
		actionValue = selector(action)
	}
	return objc.ID(objc.GetClass("NSMenuItem")).
		Send(selector("alloc")).
		Send(
			selector("initWithTitle:action:keyEquivalent:"),
			nsString(title),
			actionValue,
			nsString(key),
		)
}

func addMenuItem(menu objc.ID, title, action, key string) objc.ID {
	item := menuItem(title, action, key)
	menu.Send(selector("addItem:"), item)
	autorelease(item)
	return item
}

func separatorItem() objc.ID {
	return objc.ID(objc.GetClass("NSMenuItem")).Send(selector("separatorItem"))
}

func stringFromID(value objc.ID) string {
	if value == 0 {
		return ""
	}
	return cstrings.NSStringToString(value)
}
