package window

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/chuccp/go-view/internal/debugui"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

// windowCore is the platform-independent Window state machine plus the bridge
// to the native window and the view.ViewHost. All methods are UI-thread only
// unless noted.
type windowCore struct {
	appHost  *windowHost
	platform system.Backend
	native   system.Window

	outer Window
	ctx   *Context
	host  *view.ViewHost
	life  *Lifecycle
	// content remains the application-owned root. In debug mode host.Content
	// is a private wrapper containing both content and the XML inspector.
	content             view.ViewRef
	contentLayout       string
	contentLayoutConfig string
	debugMode           bool
	// debugInspector owns the source-side button and live XML bridge. The
	// optional panel lives in a separate non-modal utility Window.
	debugInspector    *debugui.Inspector
	debugPanel        *windowCore
	debugPanelOpening bool

	theme           *view.Theme
	themeAuto       bool
	lightTheme      *view.Theme
	darkTheme       *view.Theme
	themeStyleLight string
	themeStyleDark  string
	resources       *view.Resources
	density         float32
	width           float32
	height          float32
	mediaContextID  uint64
	x               int
	y               int
	positionKnown   bool
	locale          string

	title               string
	resizable           bool
	titleBar            TitleBarStyle
	rootFlag            bool
	transparent         bool
	factory             func() Window
	intent              *Intent
	stateKey            string
	restoredWindowState *WindowStateData

	configReady   bool
	lastConfig    Configuration
	configPending bool

	savedState        *Bundle
	pendingRestore    *Bundle
	recreateScheduled bool
	recreating        bool

	parent        *windowCore
	children      []*windowCore
	modal         bool
	modalParent   *windowCore
	hideParent    bool
	hideRefs      int
	hiddenByChild bool
	holdResume    int

	result    *Result
	onResult  func(*Result)
	pending   []resultDelivery
	closing   bool
	cascade   bool
	wasActive bool

	created       bool
	visible       bool
	active        bool
	focusNotified bool

	finishing     bool
	destroyed     bool
	inCreate      bool
	tearingDown   bool
	pendingFin    bool
	finishPending atomic.Bool

	transitionDepth int

	wakeMu sync.Mutex
	wakeFn func()

	commitPending  atomic.Bool
	presentationMu sync.Mutex
	presentation   presentationAction
	presentPending bool

	lifecycleContext context.Context
	cancelLifecycle  context.CancelFunc
	messages         *MessageLoop
}

var _ system.AccessibilityProvider = (*windowCore)(nil)

func newWindowCore(host *windowHost, factory func() Window, opts system.Options, root bool) (*windowCore, error) {
	if host == nil {
		return nil, errors.New("goview: nil window host")
	}
	if factory == nil {
		return nil, errors.New("goview: nil Window factory")
	}
	if opts.Width <= 0 || opts.Height <= 0 {
		return nil, fmt.Errorf("goview: invalid window size %dx%d", opts.Width, opts.Height)
	}
	var restoredWindowState *WindowStateData
	if state, ok := host.windowState(opts.StateKey); ok {
		if state.Width > 0 {
			opts.Width = state.Width
		}
		if state.Height > 0 {
			opts.Height = state.Height
		}
		if state.HasPosition && !host.validWindowPosition(state) {
			state.HasPosition = false
		}
		restoredWindowState = &state
	}
	theme, themeAuto, lightTheme, darkTheme := resolveWindowTheme(host)
	lifecycleContext, cancelLifecycle := newWindowLifecycleScope(host.context())
	c := &windowCore{
		appHost:             host,
		platform:            host.platform,
		debugMode:           host.debugMode,
		life:                newLifecycle(),
		theme:               theme,
		themeAuto:           themeAuto,
		lightTheme:          lightTheme,
		darkTheme:           darkTheme,
		themeStyleLight:     host.themeStyleLight,
		themeStyleDark:      host.themeStyleDark,
		resources:           host.resources,
		density:             1,
		width:               float32(opts.Width),
		height:              float32(opts.Height),
		locale:              host.locale,
		title:               opts.Title,
		resizable:           opts.Resizable,
		titleBar:            titleBarFromOptions(opts),
		rootFlag:            root,
		transparent:         opts.Transparent,
		factory:             factory,
		stateKey:            opts.StateKey,
		restoredWindowState: restoredWindowState,
		lifecycleContext:    lifecycleContext,
		cancelLifecycle:     cancelLifecycle,
		messages:            newMessageLoop(),
	}

	w := factory()
	if w == nil {
		c.messages.Close()
		return nil, errors.New("goview: Window factory returned nil")
	}
	if host.dependencies != nil {
		if err := host.dependencies.InjectInto(w); err != nil {
			return nil, fmt.Errorf("goview: inject Window dependencies: %w", err)
		}
	}
	c.outer = w
	c.ctx = &Context{
		ApplicationContext: host.applicationContextFor(lifecycleContext),
		core:               c,
	}
	c.mediaContextID = nextMediaContextID.Add(1)
	c.host = view.NewViewHost(c.ctx, c.width, c.height, nil)
	c.host.SetBackgroundTransparent(c.transparent)
	c.host.SetInvalidationWake(c.invalidate)
	c.host.SetBackHandler(c.handleBackPressed)

	if err := c.createNativeWindow(opts, restoredWindowState); err != nil {
		c.messages.Close()
		return nil, err
	}
	return c, nil
}

func newWindowLifecycleScope(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithCancel(parent)
}

func resolveWindowTheme(host *windowHost) (theme *view.Theme, auto bool, light, dark *view.Theme) {
	light = host.lightTheme
	if light == nil {
		light = view.LightTheme()
	}
	dark = host.darkTheme
	if dark == nil {
		dark = view.DarkTheme()
	}
	theme = host.theme
	auto = !host.themeSet
	if host.themeModeSet && host.themeMode != ThemeSystem {
		auto = false
		if host.themeMode == ThemeDark {
			theme = dark
		} else {
			theme = light
		}
	} else if auto {
		systemDark := false
		if provider, ok := host.platform.(system.SystemThemeProvider); ok {
			systemDark = provider.SystemDarkMode()
		}
		if systemDark {
			theme = dark
		} else {
			theme = light
		}
	}
	if theme == nil {
		theme = light
	}
	return theme, auto, light, dark
}

func (c *windowCore) createNativeWindow(opts system.Options, restored *WindowStateData) error {
	if c.platform == nil {
		return nil
	}
	native, err := c.platform.CreateWindow(c, opts)
	if err != nil {
		return err
	}
	c.native = native
	if native != nil {
		c.setWake(native.Wake)
		c.applyMetrics(native.Metrics())
		if restored != nil && restored.HasPosition {
			native.SetPosition(restored.X, restored.Y)
		}
		if provider, ok := native.(system.WindowBoundsProvider); ok {
			c.x, c.y, _, _ = provider.WindowBounds()
			c.positionKnown = true
		}
	}
	return nil
}

func (c *windowCore) isUIThread() bool {
	if c == nil || c.platform == nil {
		return true
	}
	return c.platform.IsUIThread()
}

func (c *windowCore) wake() {
	if c == nil {
		return
	}
	c.wakeMu.Lock()
	wake := c.wakeFn
	c.wakeMu.Unlock()
	if wake != nil {
		wake()
	}
}

func (c *windowCore) requestCommit() {
	if c == nil {
		return
	}
	c.commitPending.Store(true)
	c.wake()
}

func (c *windowCore) requestFinish() {
	if c == nil || c.destroyed || c.finishing {
		return
	}
	c.finishPending.Store(true)
	c.requestCommit()
}

func (c *windowCore) flushUIState() {
	if c == nil || !c.commitPending.Swap(false) {
		return
	}
	if c.finishPending.Swap(false) {
		c.finish()
		if c.destroyed || c.finishing {
			return
		}
	}
	if c.appHost != nil {
		c.appHost.pumpNavigation()
	}
	if action := c.takePresentation(); action != presentationNone {
		c.applyPresentation(action)
	}
}

func (c *windowCore) invalidate(rect view.Rect, partial bool) {
	if c == nil || c.destroyed || c.native == nil {
		return
	}
	if _, ok := c.native.(system.AnimationDriver); ok {
		c.setAnimationActive(true)
		return
	}
	if partial {
		if invalidator, ok := c.native.(system.RectInvalidator); ok {
			invalidator.InvalidateRect(rect)
			return
		}
	}
	c.native.Invalidate()
}

func (c *windowCore) setAnimationActive(active bool) {
	if c == nil || c.native == nil {
		return
	}
	if driver, ok := c.native.(system.AnimationDriver); ok {
		driver.SetAnimationActive(active)
	}
}

func (c *windowCore) setWake(wake func()) {
	c.wakeMu.Lock()
	c.wakeFn = wake
	c.wakeMu.Unlock()
}
