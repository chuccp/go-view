package goview

import (
	"context"
	"errors"
	"image"
	"io/fs"
	"maps"
	"reflect"
	"runtime"

	"github.com/chuccp/go-view/internal/backend"
	"github.com/chuccp/go-view/internal/headless"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/chuccp/go-view/window"
)

type UI struct {
	title           string
	width           int
	height          int
	resizable       bool
	minWidth        int
	minHeight       int
	maxWidth        int
	maxHeight       int
	titleBar        TitleBarStyle
	transparent     bool
	debugMode       bool
	theme           *view.Theme
	themeSet        bool
	lightTheme      *view.Theme
	darkTheme       *view.Theme
	themeStyleLight string
	themeStyleDark  string
	themeMode       ThemeMode
	themeModeSet    bool
	locale          string

	resDir    string
	resFS     fs.FS
	resources *view.Resources

	appFactory    func() Application
	windowFactory func() Window
	registry      map[string]func() Window
	onPanic       func(recovered any)

	newPlatform      func() (system.Backend, error)
	headless         bool
	headlessScript   *Headless
	screenshot       *ScreenshotOptions
	screenshotTarget *ScreenshotOptions
	dependencies     *window.DependencyRegistry
	workerDefs       map[reflect.Type]window.WorkerDefinition
	workerOrder      []reflect.Type
	menu             *window.Menu
	tray             *window.Tray
	adapters         *window.AdapterRegistry
	windowStateKey   string
	windowStateStore window.WindowStateStore
	configErr        error
	running          bool
}

// New creates an application from immutable construction options.
func New(options ...Option) *UI {
	config := window.ConfigureApp(options...)
	u := &UI{
		title:            config.Title,
		width:            config.Width,
		height:           config.Height,
		resizable:        config.Resizable,
		minWidth:         config.MinWidth,
		minHeight:        config.MinHeight,
		maxWidth:         config.MaxWidth,
		maxHeight:        config.MaxHeight,
		titleBar:         config.TitleBar,
		transparent:      config.Transparent,
		debugMode:        config.DebugMode,
		theme:            config.Theme,
		themeSet:         config.ThemeSet,
		lightTheme:       config.LightTheme,
		darkTheme:        config.DarkTheme,
		themeStyleLight:  config.ThemeStyleLight,
		themeStyleDark:   config.ThemeStyleDark,
		themeMode:        config.ThemeMode,
		themeModeSet:     config.ThemeModeSet,
		locale:           config.Locale,
		resDir:           config.ResourceDir,
		resFS:            config.ResourceFS,
		resources:        config.Resources,
		appFactory:       config.ApplicationFactory,
		windowFactory:    config.RootWindowFactory,
		registry:         config.Registry,
		onPanic:          config.PanicHandler,
		newPlatform:      backend.New,
		headless:         config.Headless,
		dependencies:     config.Dependencies,
		workerDefs:       config.WorkerDefinitions,
		workerOrder:      config.WorkerOrder,
		menu:             config.Menu,
		tray:             config.Tray,
		adapters:         config.Adapters,
		windowStateKey:   config.StateKey,
		windowStateStore: config.StateStore,
		configErr:        config.ConfigError,
	}
	if script, ok := config.HeadlessScript.(*Headless); ok {
		u.headlessScript = script
	} else if config.Headless && config.HeadlessScript != nil {
		u.configErr = errors.New("goview: invalid Headless script")
	}
	if screenshot, ok := config.Screenshot.(*ScreenshotOptions); ok {
		if screenshot != nil {
			snapshot := *screenshot
			u.screenshot = &snapshot
			u.screenshotTarget = screenshot
		}
	} else if config.Screenshot != nil {
		u.configErr = errors.New("goview: invalid Screenshot options")
	}
	return u
}

// Run starts the application with a process-lifetime context.
func (u *UI) Run() error {
	return u.RunWithCtx(context.Background())
}

// RunWithCtx loads resources, creates the Application and root Window, and
// blocks until the root window closes or ctx is canceled.
func (u *UI) RunWithCtx(ctx context.Context) (err error) {
	if u == nil {
		return errors.New("goview: nil UI")
	}
	if ctx == nil {
		return errors.New("goview: nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if u.running {
		return errors.New("goview: UI.Run called more than once")
	}
	if u.configErr != nil {
		return u.configErr
	}
	if u.screenshot != nil && !u.headless {
		return errors.New("goview: Screenshot requires Headless mode")
	}
	u.running = true
	if u.headless && u.headlessScript != nil {
		script := u.headlessScript
		defer func() { script.finish(err) }()
	}

	var backendInstance system.Backend
	if u.headless {
		backendInstance, err = headless.New()
	} else {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		backendInstance, err = u.newPlatform()
	}
	if err != nil {
		return err
	}
	if u.headless {
		if configurable, ok := backendInstance.(interface{ Configure(headless.Config) }); ok {
			config := headless.Config{}
			if script := u.headlessScript; script != nil {
				config = script.backendConfig()
				if config.Density <= 0 {
					config.Density = script.captureScale()
				}
			}
			if u.screenshot != nil && u.screenshot.Density > 0 {
				config.Density = u.screenshot.Density
			}
			configurable.Configure(config)
		}
	}
	return u.runWithContext(ctx, backendInstance)
}

func (u *UI) runWith(p system.Backend) error {
	return u.runWithContext(context.Background(), p)
}

func (u *UI) runWithContext(ctx context.Context, p system.Backend) error {
	if p == nil {
		return errors.New("goview: nil platform")
	}
	defer p.Close()

	resources, err := u.loadResources()
	if err != nil {
		return err
	}
	registry := make(map[string]func() Window, len(u.registry))
	maps.Copy(registry, u.registry)
	runErr := window.RunWithCtx(ctx, window.RunConfig{
		Resources:          resources,
		Theme:              u.theme,
		ThemeSet:           u.themeSet,
		LightTheme:         u.lightTheme,
		DarkTheme:          u.darkTheme,
		ThemeStyleLight:    u.themeStyleLight,
		ThemeStyleDark:     u.themeStyleDark,
		ThemeModeSet:       u.themeModeSet,
		ThemeMode:          u.themeMode,
		Locale:             u.locale,
		Title:              u.title,
		Width:              u.width,
		Height:             u.height,
		Resizable:          u.resizable,
		MinWidth:           u.minWidth,
		MinHeight:          u.minHeight,
		MaxWidth:           u.maxWidth,
		MaxHeight:          u.maxHeight,
		TitleBar:           u.titleBar,
		Transparent:        u.transparent,
		DebugMode:          u.debugMode && !u.headless,
		ApplicationFactory: u.appFactory,
		WindowFactory:      u.windowFactory,
		Registry:           registry,
		Dependencies:       u.dependencies,
		WorkerDefinitions:  u.workerDefs,
		WorkerOrder:        u.workerOrder,
		Menu:               u.menu,
		Tray:               u.tray,
		Adapters:           u.adapters,
		WindowStateStore:   u.windowStateStore,
		WindowStateKey:     u.windowStateKey,
		Platform:           p,
		OnPanic:            u.onPanic,
	})
	if runErr == nil && u.screenshot != nil {
		provider, ok := p.(interface {
			Capture(headless.CaptureOptions) (*image.RGBA, error)
		})
		if !ok {
			return errors.New("goview: backend does not support screenshots")
		}
		frame, err := provider.Capture(headless.CaptureOptions{
			MaxDimension: u.screenshot.MaxDimension,
		})
		if frame != nil {
			u.screenshot.Image = frame
			if u.screenshotTarget != nil {
				u.screenshotTarget.Image = frame
			}
		}
		if err != nil {
			return err
		}
	}
	return runErr
}

func (u *UI) loadResources() (*view.Resources, error) {
	switch {
	case u.resources != nil:
		return u.resources, nil
	case u.resFS != nil:
		return view.LoadResources(u.resFS)
	case u.resDir != "":
		return view.LoadResourcesDir(u.resDir)
	default:
		return nil, nil
	}
}
