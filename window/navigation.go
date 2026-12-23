package window

// rootWindowOptions configures an independent root Window. Zero values keep
// application defaults:
// empty Title uses the Application title, non-positive Width or Height uses
// the source Window's client size, TitleBar zero is TitleBarNative, and
// Resizable, Transparent, AlwaysOnTop and NoActivate default to false.
// StateKey persists the window's bounds and presentation state like
// WindowStateKey does for the root Window.
type rootWindowOptions struct {
	Title       string
	Width       int
	Height      int
	Resizable   bool
	TitleBar    TitleBarStyle
	Transparent bool
	AlwaysOnTop bool
	// Utility creates an owned tool window instead of an independent
	// taskbar-visible application window.
	Utility bool
	// Popup creates the native window with popup-window semantics.
	Popup bool
	// Shadow requests the platform's native drop shadow.
	Shadow bool
	// ImmediatePaint bypasses the asynchronous scene renderer.
	ImmediatePaint bool
	// NoActivate shows the new root without moving keyboard focus. Backends
	// without WindowInactiveShower fall back to an activating show.
	NoActivate bool
	StateKey   string
}

// startOptions controls how a child Window is opened.
type startOptions struct {
	// HideParent hides the parent Window after the child has started. The
	// parent is restored when the last HideParent child closes.
	HideParent bool
	// Title overrides the inherited application title.
	Title string
	// Width and Height override the inherited parent client size when
	// positive.
	Width  int
	Height int
	// Resizable overrides inherited resizing when ResizableSet is true.
	Resizable    bool
	ResizableSet bool
	// FixedSize forces a non-resizable child. By default a child inherits the
	// parent's resizable setting.
	FixedSize bool
	// CenterParent centers the child over its parent instead of cascading.
	CenterParent bool
	// UseNativeTitleBar restores native title-bar chrome even when the parent
	// uses a hidden or custom title bar.
	UseNativeTitleBar bool
	// NoMenu prevents the application menu bar from appearing on the child.
	NoMenu bool
	// NoIcon clears the native title-bar icon on the child.
	NoIcon bool
	// StateKey persists the child window's bounds and presentation state.
	StateKey string
	// Modal blocks interaction with the parent until the child closes.
	Modal bool
}

// Result is delivered to a parent Window after a child started with
// StartWindowForResult is destroyed.
type Result struct {
	Code int
	Data *Intent // never nil; an empty Intent when the child sent no data
}

const (
	// ResultCanceled is the default code when the child never called SetResult.
	ResultCanceled = 0
	// ResultOK is the conventional success code.
	ResultOK = -1
	// ResultFirstUser is the first code available to applications.
	ResultFirstUser = 1
)
