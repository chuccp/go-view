package goview

import (
	"io/fs"
	"time"

	"github.com/chuccp/go-view/device"
	"github.com/chuccp/go-view/event"
	internalsystem "github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/system"
	"github.com/chuccp/go-view/view"
	"github.com/chuccp/go-view/window"
)

// The public application layer is implemented in the window package. These
// aliases keep the user-facing import path stable: applications import goview,
// while the implementation lives behind it.
type (
	// ThemeMode selects between following the system appearance and a fixed
	// light/dark appearance.
	ThemeMode = window.ThemeMode
	// TitleBarStyle selects the native window chrome.
	TitleBarStyle = window.TitleBarStyle

	// Window is one page and one native top-level window. Implement OnCreate;
	// other lifecycle callbacks are optional interfaces.
	Window = window.Window

	// Context is the per-Window API object passed to OnCreate.
	Context = window.Context
	// ApplicationContext is the process-wide, non-UI dependency context.
	ApplicationContext = window.ApplicationContext
	// Option configures an application, Window or dialog at construction.
	Option = window.Option
	// WindowController groups native window presentation controls.
	WindowController = window.WindowController
	// ContextMenuDialog is a reusable in-Window modal context menu.
	ContextMenuDialog = window.ContextMenuDialog
	// ContextMenuResult reports context-menu selection or dismissal.
	ContextMenuResult = window.ContextMenuResult
	// WindowEventType identifies one WindowController event.
	WindowEventType = window.WindowEventType
	// WindowEvent is delivered to WindowController event listeners.
	WindowEvent = window.WindowEvent
	// WindowEventListener receives WindowController events on the UI thread.
	WindowEventListener = window.WindowEventListener
	// EventSubscription controls one Window or View event listener.
	EventSubscription = event.Subscription
	// SubscriptionState is the effective state of an EventSubscription.
	SubscriptionState = event.SubscriptionState
	// WindowState is one native window presentation state.
	WindowState = window.WindowState
	// RendererInfo describes the active window renderer.
	RendererInfo = window.RendererInfo
	// RenderTelemetry describes the latest presentation-thread frame.
	RenderTelemetry = window.RenderTelemetry
	// FrameTelemetry describes retained UI frame phases and cache counters.
	FrameTelemetry = view.FrameTelemetry
	// SceneCacheStats describes retained immutable scene fragments.
	SceneCacheStats = view.SceneCacheStats
	// TextMeasureCacheStats describes text shaping cache activity.
	TextMeasureCacheStats = view.TextMeasureCacheStats
	// State is a concurrent latest-value store with explicit UI readers.
	State[T any] = view.State[T]
	// StateBinding connects a State to a View phase.
	StateBinding[T any] = view.StateBinding[T]
	// ContentRegion renders one View region from a state value.
	ContentRegion[T any] = view.ContentRegion[T]
	// StateReadKind selects the UI phase consuming a State.
	StateReadKind = view.StateReadKind
	// ViewConfig is the normalized declarative configuration for one View.
	ViewConfig = view.ViewConfig
	// LayoutConfig configures layout properties through ApplyConfig.
	LayoutConfig = view.LayoutConfig
	// Attributes maps canonical non-layout attributes to values.
	Attributes = view.Attributes
	// EventConfig configures semantic View events.
	EventConfig = view.EventConfig
	// EventAction is a direct or Window-scoped semantic event action.
	EventAction = view.EventAction
	// ViewAction is a Window-scoped XML/ViewConfig action.
	ViewAction = view.ViewAction
	// PrefetchDirection identifies speculative list scroll direction.
	PrefetchDirection = view.PrefetchDirection
	// PrefetchRequest describes speculative list data/resource work.
	PrefetchRequest = view.PrefetchRequest
	// PrefetchAdapter optionally prepares off-screen list content.
	PrefetchAdapter = view.PrefetchAdapter
	// PrefetchStats reports submitted and cancelled speculative work.
	PrefetchStats = view.PrefetchStats
	// WindowStateData is the persisted portion of one window.
	WindowStateData = window.WindowStateData
	// WindowStateStore loads and saves window states by StateKey.
	WindowStateStore = window.WindowStateStore
	// JSONWindowStateStore stores window states in one JSON file.
	JSONWindowStateStore = window.JSONWindowStateStore
	// ScreenManager enumerates connected displays.
	ScreenManager = system.ScreenManager
	// Display describes one connected display.
	Display = system.Display
	// NotificationOptions describes one system notification.
	NotificationOptions = system.NotificationOptions
	// NotificationEvent is delivered when a notification is clicked.
	NotificationEvent = system.NotificationEvent
	// NotificationManager presents system notifications.
	NotificationManager = system.NotificationManager
	// ShellManager opens paths, URLs and desktop locations.
	ShellManager = system.ShellManager
	// PowerManager exposes sleep inhibition and power state.
	PowerManager = system.PowerManager
	// PowerEvent identifies a system power/session transition.
	PowerEvent = system.PowerEvent
	// Power is the system power adapter interface.
	Power = system.PowerAdapter
	// Notifications is the system notification adapter interface.
	Notifications = system.NotificationAdapter
	// Shell is the system shell adapter interface.
	Shell = system.ShellAdapter
	// Screens is the display enumeration adapter interface.
	Screens = system.ScreenAdapter
	// WiFi is the system Wi-Fi adapter interface.
	WiFi = device.WiFiAdapter
	// Bluetooth is the system Bluetooth adapter interface.
	Bluetooth = device.BluetoothAdapter
	// Camera is the system camera adapter interface.
	Camera = device.CameraAdapter
	// Microphone is the system microphone adapter interface.
	Microphone = device.MicrophoneAdapter
	// AudioOutput is the system audio output adapter interface.
	AudioOutput = device.AudioOutputAdapter
	// GlobalShortcut describes one system-wide keyboard shortcut.
	GlobalShortcut = system.GlobalShortcut
	// ShortcutHandle releases a global shortcut registration.
	ShortcutHandle = system.ShortcutHandle
	// GlobalShortcuts is the system-wide shortcut adapter interface.
	GlobalShortcuts = system.GlobalShortcutAdapter
	// ClipboardItem is one MIME representation of clipboard data.
	ClipboardItem = system.ClipboardItem
	// ClipboardData contains clipboard MIME items and files.
	ClipboardData = system.ClipboardData
	// Clipboard is the multi-format clipboard adapter.
	Clipboard = system.ClipboardAdapter
	// AdapterRegistry stores explicit adapter factories.
	AdapterRegistry = window.AdapterRegistry

	// Application is the process-wide application object.
	Application = window.Application
	// ApplicationBase supplies no-op Application callbacks.
	ApplicationBase = window.ApplicationBase

	// Bundle is a typed key/value bag for Intent extras and saved state.
	Bundle = window.Bundle
	// Intent selects a Window to open and carries extras.
	Intent = window.Intent
	// Result is delivered to a parent Window when a child closes.
	Result = window.Result
	// DependencyRegistry stores application-scoped dependencies by type.
	DependencyRegistry = window.DependencyRegistry
	// DependencyProvider lets an Application register dependencies during startup.
	DependencyProvider = window.DependencyProvider
	// Worker is a lifecycle unit managed by the framework.
	Worker = window.Worker
	// WorkerBase supplies no-op callbacks and Worker helper methods.
	WorkerBase = window.WorkerBase
	// WorkerDefinition describes a configured Worker.
	WorkerDefinition = window.WorkerDefinition
	// Menu is the native application menu bar.
	Menu = window.Menu
	// PopupMenu displays native context menus for one Window context.
	PopupMenu = window.PopupMenu
	// MenuItem describes one native menu entry.
	MenuItem = window.MenuItem
	// MenuRole expands an item into a standard native menu.
	MenuRole = window.MenuRole
	// MenuItemType controls native menu item behavior.
	MenuItemType = window.MenuItemType
	// MenuAction receives the active Window Context.
	MenuAction = window.MenuAction

	// Tray describes a system tray/status item.
	Tray = window.Tray
	// FileFilter describes one selectable type in a native file dialog.
	FileFilter = window.FileFilter
	// OpenFileDialog is a reusable native open-file panel.
	OpenFileDialog = window.OpenFileDialog
	// SaveFileDialog is a reusable native save-file panel.
	SaveFileDialog = window.SaveFileDialog
	// ConfirmDialog is a reusable native confirmation prompt.
	ConfirmDialog = window.ConfirmDialog
	// SystemDialogButton describes one action in a native modal dialog Window.
	SystemDialogButton = window.SystemDialogButton
	// SystemDialog is a reusable native modal dialog Window builder.
	SystemDialog = window.SystemDialog
	// FormDialog is a native modal form-dialog instance.
	FormDialog = window.FormDialog
	// MessageBoxDialog is a reusable native modal message box.
	MessageBoxDialog = window.MessageBoxDialog
	// DeviceManager is the application-scoped device facade.
	DeviceManager = device.Manager
	// MediaDevice describes a camera, microphone or audio output.
	MediaDevice = device.MediaDevice
	// MediaDeviceKind identifies a media device category.
	MediaDeviceKind = device.MediaDeviceKind
	// BatteryStatus is a battery snapshot.
	BatteryStatus = device.BatteryStatus
	// WiFiStatus is a Wi-Fi snapshot.
	WiFiStatus = device.WiFiStatus
	// BluetoothStatus is a Bluetooth snapshot.
	BluetoothStatus = device.BluetoothStatus
	// SystemInfo describes runtime host and process information.
	SystemInfo = system.SystemInfo
	// SystemSnapshot aggregates system and device status.
	SystemSnapshot = device.SystemSnapshot
	// PermissionState is a privacy permission state.
	PermissionState = device.PermissionState
	// NetworkStatus summarizes interface connectivity.
	NetworkStatus = system.NetworkStatus
	// NetworkInterfaceInfo describes one network interface.
	NetworkInterfaceInfo = system.NetworkInterfaceInfo

	// Configuration describes the environment of one Window.
	Configuration = window.Configuration

	// LifecycleState is the coarse lifecycle state of a Window.
	LifecycleState = window.LifecycleState
	// LifecycleEvent is delivered to lifecycle observers.
	LifecycleEvent = window.LifecycleEvent
	// Lifecycle exposes a Window's state and observer registry.
	Lifecycle = window.Lifecycle
	// LifecycleObserver receives lifecycle changes.
	LifecycleObserver = window.LifecycleObserver
	// LifecycleObserverFunc adapts a function to LifecycleObserver.
	LifecycleObserverFunc = window.LifecycleObserverFunc

	// Optional Window lifecycle and event callbacks.
	ShowListener          = window.ShowListener
	ActivateListener      = window.ActivateListener
	DeactivateListener    = window.DeactivateListener
	HideListener          = window.HideListener
	DestroyListener       = window.DestroyListener
	SaveStateListener     = window.SaveStateListener
	RestoreStateListener  = window.RestoreStateListener
	ConfigurationListener = window.ConfigurationListener
	FocusListener         = window.FocusListener
	NewIntentListener     = window.NewIntentListener
	BackListener          = window.BackListener
	CloseRequester        = window.CloseRequester
)

const (
	// StateReadDraw binds state reads to local command recording.
	StateReadDraw = view.StateReadDraw
	// StateReadProperty binds state reads to render-property updates.
	StateReadProperty = view.StateReadProperty
	// StateReadLayout binds state reads to measure/layout.
	StateReadLayout = view.StateReadLayout
	// StateReadComposition binds state reads to composition rebuilds.
	StateReadComposition = view.StateReadComposition
	// PrefetchForward prepares items after the viewport.
	PrefetchForward = view.PrefetchForward
	// PrefetchBackward prepares items before the viewport.
	PrefetchBackward = view.PrefetchBackward
)

// NewState creates a concurrent latest-value state.
func NewState[T any](initial T, equal ...func(T, T) bool) *State[T] {
	return view.NewState(initial, equal...)
}

// NewContentRegion creates a state-driven retained content region.
func NewContentRegion[T any](
	host *view.FrameLayout,
	initial T,
	render func(T) view.ViewRef,
	equal ...func(T, T) bool,
) *ContentRegion[T] {
	return view.NewContentRegion(host, initial, render, equal...)
}

// Action references a Window-scoped action ID.
func Action(id string) EventAction { return view.Action(id) }

// Handler binds a semantic View event directly to a function.
func Handler(fn view.EventListener) EventAction { return view.Handler(fn) }

var (
	// ErrDialogUnsupported reports that the current backend has no native
	// file/confirmation dialog implementation.
	ErrDialogUnsupported = window.ErrDialogUnsupported
	// ErrDialogUIThread reports that a modal dialog was invoked off-thread.
	ErrDialogUIThread = window.ErrDialogUIThread
	// ErrCaptureUnsupported reports a backend without live view capture.
	ErrCaptureUnsupported = window.ErrCaptureUnsupported
	// ErrCaptureUIThread reports a capture requested outside the UI thread.
	ErrCaptureUIThread = window.ErrCaptureUIThread
	// ErrAdapterUnsupported reports a missing native adapter.
	ErrAdapterUnsupported = internalsystem.ErrAdapterUnsupported
	// ErrAdapterUIThread reports an off-thread adapter call.
	ErrAdapterUIThread = internalsystem.ErrAdapterUIThread
)

const (
	// Menu item types.
	MenuItemNormal   = window.MenuItemNormal
	MenuItemCheckbox = window.MenuItemCheckbox
	MenuItemRadio    = window.MenuItemRadio

	// Standard menu roles.
	MenuRoleNone       = window.MenuRoleNone
	MenuRoleFile       = window.MenuRoleFile
	MenuRoleEdit       = window.MenuRoleEdit
	MenuRoleView       = window.MenuRoleView
	MenuRoleWindow     = window.MenuRoleWindow
	MenuRoleQuit       = window.MenuRoleQuit
	MenuRoleUndo       = window.MenuRoleUndo
	MenuRoleRedo       = window.MenuRoleRedo
	MenuRoleCut        = window.MenuRoleCut
	MenuRoleCopy       = window.MenuRoleCopy
	MenuRolePaste      = window.MenuRolePaste
	MenuRoleSelectAll  = window.MenuRoleSelectAll
	MenuRoleMinimize   = window.MenuRoleMinimize
	MenuRoleMaximize   = window.MenuRoleMaximize
	MenuRoleClose      = window.MenuRoleClose
	MenuRoleFullscreen = window.MenuRoleFullscreen

	// Media device kinds.
	MediaDeviceCamera      = device.MediaDeviceCamera
	MediaDeviceMicrophone  = device.MediaDeviceMicrophone
	MediaDeviceAudioOutput = device.MediaDeviceAudioOutput

	// Permission states.
	PermissionUnknown       = device.PermissionUnknown
	PermissionNotDetermined = device.PermissionNotDetermined
	PermissionRestricted    = device.PermissionRestricted
	PermissionDenied        = device.PermissionDenied
	PermissionGranted       = device.PermissionGranted

	// Lifecycle states.
	StateInitialized = window.StateInitialized
	StateCreated     = window.StateCreated
	StateShown       = window.StateShown
	StateActive      = window.StateActive
	StateDestroyed   = window.StateDestroyed

	// Theme modes.
	ThemeSystem = window.ThemeSystem
	ThemeLight  = window.ThemeLight
	ThemeDark   = window.ThemeDark

	// Title bar styles.
	TitleBarNative    = window.TitleBarNative
	TitleBarHidden    = window.TitleBarHidden
	TitleBarFrameless = window.TitleBarFrameless

	// Native window states.
	WindowNormal     = window.WindowNormal
	WindowMaximized  = window.WindowMaximized
	WindowMinimized  = window.WindowMinimized
	WindowFullscreen = window.WindowFullscreen

	// Power/session events.
	PowerSuspend = system.PowerSuspend
	PowerResume  = system.PowerResume
	PowerLock    = system.PowerLock
	PowerUnlock  = system.PowerUnlock

	// Lifecycle events.
	EventCreate     = window.EventCreate
	EventShow       = window.EventShow
	EventActivate   = window.EventActivate
	EventDeactivate = window.EventDeactivate
	EventHide       = window.EventHide
	EventDestroy    = window.EventDestroy

	// WindowController events.
	SubscriptionActive              = event.SubscriptionActive
	SubscriptionPaused              = event.SubscriptionPaused
	SubscriptionClosed              = event.SubscriptionClosed
	WindowEventAny                  = window.WindowEventAny
	WindowEventCreated              = window.WindowEventCreated
	WindowEventShown                = window.WindowEventShown
	WindowEventHidden               = window.WindowEventHidden
	WindowEventFocused              = window.WindowEventFocused
	WindowEventBlurred              = window.WindowEventBlurred
	WindowEventMoved                = window.WindowEventMoved
	WindowEventResized              = window.WindowEventResized
	WindowEventMinimized            = window.WindowEventMinimized
	WindowEventMaximized            = window.WindowEventMaximized
	WindowEventUnmaximized          = window.WindowEventUnmaximized
	WindowEventRestored             = window.WindowEventRestored
	WindowEventEnteredFullscreen    = window.WindowEventEnteredFullscreen
	WindowEventLeftFullscreen       = window.WindowEventLeftFullscreen
	WindowEventStateChanged         = window.WindowEventStateChanged
	WindowEventTitleChanged         = window.WindowEventTitleChanged
	WindowEventThemeChanged         = window.WindowEventThemeChanged
	WindowEventLocaleChanged        = window.WindowEventLocaleChanged
	WindowEventConfigurationChanged = window.WindowEventConfigurationChanged
	WindowEventCloseRequested       = window.WindowEventCloseRequested
	WindowEventClosed               = window.WindowEventClosed

	// Result codes.
	ResultCanceled  = window.ResultCanceled
	ResultOK        = window.ResultOK
	ResultFirstUser = window.ResultFirstUser
)

// NewBundle returns an empty Bundle.
func NewBundle() *Bundle { return window.NewBundle() }

// NewIntent creates an Intent with a Window factory.
func NewIntent(factory func() Window) *Intent { return window.NewIntent(factory) }

// NewTargetIntent creates an Intent that targets a registered Window name.
func NewTargetIntent(target string) *Intent { return window.NewTargetIntent(target) }

// NewIntentFor is an alias for NewTargetIntent.
func NewIntentFor(target string) *Intent { return window.NewIntentFor(target) }

// NewMenu creates a native menu bar.
func NewMenu(items ...MenuItem) *Menu { return window.NewMenu(items...) }

func WithTitle(title string) Option                { return window.WithTitle(title) }
func WithMessage(message string) Option            { return window.WithMessage(message) }
func WithSize(width, height int) Option            { return window.WithSize(width, height) }
func WithResizable(resizable bool) Option          { return window.WithResizable(resizable) }
func WithMinSize(width, height int) Option         { return window.WithMinSize(width, height) }
func WithMaxSize(width, height int) Option         { return window.WithMaxSize(width, height) }
func WithTitleBar(style TitleBarStyle) Option      { return window.WithTitleBar(style) }
func WithTransparent(transparent bool) Option      { return window.WithTransparent(transparent) }
func WithDebugMode(enabled bool) Option            { return window.WithDebugMode(enabled) }
func WithStateKey(key string) Option               { return window.WithStateKey(key) }
func WithStateStore(store WindowStateStore) Option { return window.WithStateStore(store) }
func WithOverlay(overlay bool) Option              { return window.WithOverlay(overlay) }
func WithIcon(icon *view.Image) Option             { return window.WithIcon(icon) }
func WithContent(factory func(*Context) view.ViewRef) Option {
	return window.WithContent(factory)
}
func WithButton(button SystemDialogButton) Option { return window.WithButton(button) }
func WithButtons(buttons ...SystemDialogButton) Option {
	return window.WithButtons(buttons...)
}
func WithDefaultButton(index int) Option { return window.WithDefaultButton(index) }
func WithCancelButton(index int) Option  { return window.WithCancelButton(index) }
func WithSubmitText(text string) Option  { return window.WithSubmitText(text) }
func WithCancelText(text string) Option  { return window.WithCancelText(text) }
func WithCollect(collect func(*Context, *Bundle) bool) Option {
	return window.WithCollect(collect)
}
func WithConfirmText(text string) Option       { return window.WithConfirmText(text) }
func WithDefaultNo(defaultNo bool) Option      { return window.WithDefaultNo(defaultNo) }
func WithDestructive(destructive bool) Option  { return window.WithDestructive(destructive) }
func WithInitialDirectory(path string) Option  { return window.WithInitialDirectory(path) }
func WithInitialFile(name string) Option       { return window.WithInitialFile(name) }
func WithFilter(filter FileFilter) Option      { return window.WithFilter(filter) }
func WithFilters(filters ...FileFilter) Option { return window.WithFilters(filters...) }
func WithAllowMultiple(allow bool) Option      { return window.WithAllowMultiple(allow) }
func WithAllowDirectories(allow bool) Option   { return window.WithAllowDirectories(allow) }
func WithMenuWidth(width float32) Option       { return window.WithMenuWidth(width) }
func WithOptions(options ...Option) Option     { return window.WithOptions(options...) }
func WithApplication(factory func() Application) Option {
	return window.WithApplication(factory)
}
func WithRootWindow(factory func() Window) Option { return window.WithRootWindow(factory) }
func WithRegisteredWindow(name string, factory func() Window) Option {
	return window.WithRegisteredWindow(name, factory)
}
func WithPanicHandler(handler func(any)) Option { return window.WithPanicHandler(handler) }
func WithMenu(menu *Menu) Option                { return window.WithMenu(menu) }
func WithTray(tray *Tray) Option                { return window.WithTray(tray) }
func WithTheme(theme *view.Theme) Option        { return window.WithTheme(theme) }
func WithThemes(light, dark *view.Theme) Option { return window.WithThemes(light, dark) }
func WithThemeMode(mode ThemeMode) Option       { return window.WithThemeMode(mode) }
func WithThemeStyles(light, dark string) Option { return window.WithThemeStyles(light, dark) }
func WithLocale(locale string) Option           { return window.WithLocale(locale) }
func WithSystemLocale() Option                  { return window.WithSystemLocale() }
func WithResources(resources *view.Resources) Option {
	return window.WithResources(resources)
}
func WithResourceDir(dir string) Option { return window.WithResourceDir(dir) }
func WithResourceFS(fsys fs.FS) Option  { return window.WithResourceFS(fsys) }
func WithDependency(value any) Option   { return window.WithDependency(value) }
func WithDependencyFactory[T any](factory func(Application) T) Option {
	return window.WithDependencyFactory(factory)
}
func WithAdapter[T any](factory func(*Context) T) Option {
	return window.WithAdapter(factory)
}
func WithWorker[T Worker](factory func() T) Option { return window.WithWorker(factory) }
func WithLaunchWorker[T Worker](factory func() T) Option {
	return window.WithLaunchWorker(factory)
}
func WithHeadless(script *Headless) Option { return window.WithHeadless(script) }
func WithScreenshot(options *ScreenshotOptions) Option {
	return window.WithScreenshot(options)
}
func WithLive() Option                         { return window.WithLive() }
func WithSettle(duration time.Duration) Option { return window.WithSettle(duration) }
func WithDensity(density float32) Option       { return window.WithDensity(density) }
func WithFallbackFonts(paths ...string) Option {
	return window.WithFallbackFonts(paths...)
}
func WithHideParent(hide bool) Option       { return window.WithHideParent(hide) }
func WithFixedSize(fixed bool) Option       { return window.WithFixedSize(fixed) }
func WithCenterParent(center bool) Option   { return window.WithCenterParent(center) }
func WithNativeTitleBar(native bool) Option { return window.WithNativeTitleBar(native) }
func WithNoMenu(noMenu bool) Option         { return window.WithNoMenu(noMenu) }
func WithNoIcon(noIcon bool) Option         { return window.WithNoIcon(noIcon) }
func WithModal(modal bool) Option           { return window.WithModal(modal) }
func WithAlwaysOnTop(always bool) Option    { return window.WithAlwaysOnTop(always) }
func WithUtility(utility bool) Option       { return window.WithUtility(utility) }
func WithPopup(popup bool) Option           { return window.WithPopup(popup) }
func WithShadow(shadow bool) Option         { return window.WithShadow(shadow) }
func WithNoActivate(noActivate bool) Option { return window.WithNoActivate(noActivate) }

// NewPopupMenu creates a native context-menu component initialized with ctx.
func NewPopupMenu(ctx *Context) *PopupMenu {
	return window.NewPopupMenu(ctx)
}

// NewOpenFileDialog creates a native open-file panel initialized with ctx.
func NewOpenFileDialog(ctx *Context, options ...Option) *OpenFileDialog {
	return window.NewOpenFileDialog(ctx, options...)
}

// NewSaveFileDialog creates a native save-file panel initialized with ctx.
func NewSaveFileDialog(ctx *Context, options ...Option) *SaveFileDialog {
	return window.NewSaveFileDialog(ctx, options...)
}

// NewConfirmDialog creates a native confirmation prompt initialized with ctx.
func NewConfirmDialog(ctx *Context, options ...Option) *ConfirmDialog {
	return window.NewConfirmDialog(ctx, options...)
}

// NewSystemDialog creates a native modal dialog Window builder.
func NewSystemDialog(ctx *Context, options ...Option) *SystemDialog {
	return window.NewSystemDialog(ctx, options...)
}

// MessageBox creates a native modal message box.
func MessageBox(ctx *Context, options ...Option) *MessageBoxDialog {
	return window.MessageBox(ctx, options...)
}

// SystemFormDialog creates a native modal form dialog.
func SystemFormDialog(ctx *Context, options ...Option) *FormDialog {
	return window.SystemFormDialog(ctx, options...)
}

// ContextMenu creates a reusable in-Window modal context menu.
func ContextMenu(ctx *Context, items []view.ContextMenuItem, options ...Option) *ContextMenuDialog {
	return window.ContextMenu(ctx, items, options...)
}

// StartWorker starts a configured application Worker.
func StartWorker(ctx *Context, worker Worker, intent *Intent) bool {
	return window.StartWorker(ctx, worker, intent)
}

// StopWorker stops a running application Worker.
func StopWorker(ctx *Context, worker Worker) bool {
	return window.StopWorker(ctx, worker)
}

// Quit stops the application that owns ctx.
func Quit(ctx *Context) { window.Quit(ctx) }

// MenuSeparator creates a native separator item.
func MenuSeparator() MenuItem { return window.MenuSeparator() }
