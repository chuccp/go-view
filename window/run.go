package window

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sync/atomic"

	"github.com/chuccp/go-view/internal/locale"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

// RunConfig is the low-level application bootstrap passed by the root goview
// package. Applications normally use goview.New(options...).Run() instead of calling
// Run directly.
type RunConfig struct {
	Resources *view.Resources
	Theme     *view.Theme
	// ThemeSet is true when the application supplied an explicit Theme. When
	// false and the backend exposes a system theme, Go follows the OS dark
	// mode until WindowController.SetTheme is called.
	ThemeSet bool
	// LightTheme and DarkTheme are the pair used by ThemeMode and by the
	// default system-following behavior. Nil entries fall back to the
	// built-in themes.
	LightTheme *view.Theme
	DarkTheme  *view.Theme
	// ThemeStyleLight and ThemeStyleDark select resource Theme Styles used to
	// resolve per-widget defStyleAttr values.
	ThemeStyleLight string
	ThemeStyleDark  string
	// ThemeModeSet reports whether the application chose a fixed mode.
	ThemeModeSet bool
	ThemeMode    ThemeMode
	Locale       string
	Title        string
	Width        int
	Height       int
	Resizable    bool
	MinWidth     int
	MinHeight    int
	MaxWidth     int
	MaxHeight    int
	TitleBar     TitleBarStyle
	// Transparent requests per-pixel alpha for the root window. Backends must
	// implement system.TransparentWindowBackend.
	Transparent bool
	// DebugMode enables the floating runtime XML inspector in each Window.
	DebugMode bool

	ApplicationFactory func() Application
	WindowFactory      func() Window
	Registry           map[string]func() Window
	Dependencies       *DependencyRegistry
	WorkerDefinitions  map[reflect.Type]WorkerDefinition
	WorkerOrder        []reflect.Type
	Menu               *Menu
	Tray               *Tray
	Adapters           *AdapterRegistry
	WindowStateStore   WindowStateStore
	WindowStateKey     string
	Platform           system.Backend
	OnPanic            func(recovered any)
}

// Run creates the Application and root Window and blocks in the platform
// message loop until the root Window closes. The caller owns the UI thread and
// closes the system.
func Run(cfg RunConfig) error {
	return RunWithCtx(context.Background(), cfg)
}

// RunWithCtx is Run with a lifecycle root. Canceling ctx requests the platform
// message loop to stop and propagates cancellation to Application, Window and
// Worker contexts.
func RunWithCtx(ctx context.Context, cfg RunConfig) (retErr error) {
	if ctx == nil {
		return errors.New("goview: nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateRunConfig(&cfg); err != nil {
		return err
	}
	host := newWindowHost(cfg, ctx)
	app, err := bootstrapApplication(host, cfg)
	if err != nil {
		return err
	}
	core, err := startRootWindow(host, cfg)
	if err != nil {
		return err
	}
	var interrupted atomic.Bool
	runDone := make(chan struct{})
	if !core.destroyed {
		go func() {
			select {
			case <-ctx.Done():
				interrupted.Store(true)
				host.quit()
			case <-runDone:
			}
		}()
		retErr = cfg.Platform.Run()
	}
	close(runDone)
	if retErr == nil && interrupted.Load() {
		retErr = ctx.Err()
	}
	shutdown(host, app, cfg, &retErr)
	return retErr
}

func validateRunConfig(cfg *RunConfig) error {
	p := cfg.Platform
	if p == nil {
		return errors.New("goview: nil platform")
	}
	if cfg.WindowFactory == nil {
		return errors.New("goview: Window factory is required")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return fmt.Errorf("goview: invalid window size %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.Locale != "" {
		canonical, err := locale.Canonical(cfg.Locale)
		if err != nil {
			return fmt.Errorf("goview: invalid locale %q: %w", cfg.Locale, err)
		}
		cfg.Locale = canonical
	}
	if cfg.Transparent {
		provider, ok := p.(system.TransparentWindowBackend)
		if !ok || !provider.SupportsTransparentWindows() {
			return errors.New("goview: transparent windows are not supported by this backend")
		}
	}
	return nil
}

func newWindowHost(cfg RunConfig, ctx context.Context) *windowHost {
	registry := make(map[string]func() Window, len(cfg.Registry))
	maps.Copy(registry, cfg.Registry)
	dependencies := cfg.Dependencies
	if dependencies == nil {
		dependencies = NewDependencyRegistry()
	}
	host := &windowHost{
		ctx:              ctx,
		resources:        cfg.Resources,
		theme:            cfg.Theme,
		themeSet:         cfg.ThemeSet,
		lightTheme:       cfg.LightTheme,
		darkTheme:        cfg.DarkTheme,
		themeStyleLight:  cfg.ThemeStyleLight,
		themeStyleDark:   cfg.ThemeStyleDark,
		themeMode:        cfg.ThemeMode,
		themeModeSet:     cfg.ThemeModeSet,
		locale:           cfg.Locale,
		title:            cfg.Title,
		platform:         cfg.Platform,
		debugMode:        cfg.DebugMode,
		onPanic:          cfg.OnPanic,
		registry:         registry,
		dependencies:     dependencies,
		adapters:         cfg.Adapters,
		windowStateStore: cfg.WindowStateStore,
	}
	host.workers = newWorkerManager(host, cfg.WorkerDefinitions, cfg.WorkerOrder)
	return host
}

func bootstrapApplication(host *windowHost, cfg RunConfig) (Application, error) {
	var app Application
	var err error
	if panicValue := safeCall(func() {
		if cfg.ApplicationFactory == nil {
			app = &ApplicationBase{}
		} else {
			app = cfg.ApplicationFactory()
		}
	}); panicValue != nil {
		host.reportPanic(panicValue)
		return nil, fmt.Errorf("goview: Application factory panic: %v", panicValue)
	}
	if app == nil {
		return nil, errors.New("goview: Application factory returned nil")
	}
	host.app = app
	if panicValue := safeCall(func() {
		err = host.dependencies.injectAvailableInto(app)
	}); panicValue != nil {
		host.reportPanic(panicValue)
		return nil, fmt.Errorf("goview: inject Application dependencies: %v", panicValue)
	}
	if err != nil {
		return nil, fmt.Errorf("goview: initialize Application dependencies: %w", err)
	}
	if panicValue := safeCall(app.OnCreate); panicValue != nil {
		host.reportPanic(panicValue)
		return nil, fmt.Errorf("goview: Application.OnCreate panic: %v", panicValue)
	}
	if provider, ok := app.(DependencyProvider); ok {
		if panicValue := safeCall(func() { provider.ProvideDependencies(host.dependencies) }); panicValue != nil {
			host.reportPanic(panicValue)
			return nil, fmt.Errorf("goview: Application dependency provider panic: %v", panicValue)
		}
	}
	if panicValue := safeCall(func() {
		err = host.dependencies.injectAvailableInto(app)
	}); panicValue != nil {
		host.reportPanic(panicValue)
		return nil, fmt.Errorf("goview: inject provided Application dependencies: %v", panicValue)
	}
	if err != nil {
		return nil, fmt.Errorf("goview: initialize provided Application dependencies: %w", err)
	}
	if panicValue := safeCall(func() {
		if resolveErr := host.dependencies.Resolve(app); resolveErr != nil {
			err = resolveErr
			return
		}
		err = host.dependencies.InjectInto(app)
	}); panicValue != nil {
		host.reportPanic(panicValue)
		return nil, fmt.Errorf("goview: resolve Application dependencies: %v", panicValue)
	}
	if err != nil {
		return nil, fmt.Errorf("goview: initialize Application dependencies: %w", err)
	}
	if err := host.workers.Initialize(); err != nil {
		return nil, fmt.Errorf("goview: initialize Workers: %w", err)
	}
	if err := host.configureMenu(cfg.Menu); err != nil {
		return nil, err
	}
	if err := host.configureTray(cfg.Tray); err != nil {
		return nil, err
	}
	return app, nil
}

func startRootWindow(host *windowHost, cfg RunConfig) (*windowCore, error) {
	hideTitleBar, frameless := titleBarOptions(cfg.TitleBar)
	var core *windowCore
	var err error
	if panicValue := safeCall(func() {
		core, err = newWindowCore(host, cfg.WindowFactory, system.Options{
			Title:        cfg.Title,
			Width:        cfg.Width,
			Height:       cfg.Height,
			Resizable:    cfg.Resizable,
			MinWidth:     cfg.MinWidth,
			MinHeight:    cfg.MinHeight,
			MaxWidth:     cfg.MaxWidth,
			MaxHeight:    cfg.MaxHeight,
			StateKey:     cfg.WindowStateKey,
			HideTitleBar: hideTitleBar,
			Frameless:    frameless,
			Transparent:  cfg.Transparent,
		}, true)
	}); panicValue != nil {
		host.reportPanic(panicValue)
		return nil, fmt.Errorf("goview: Window factory panic: %v", panicValue)
	}
	if err != nil {
		return nil, err
	}
	host.addRoot(core)

	if panicValue := safeCall(func() { core.create(nil) }); panicValue != nil {
		host.reportPanic(panicValue)
		if !core.destroyed {
			core.finishing = true
			safeCall(core.closeNow)
		}
		return nil, fmt.Errorf("goview: Window.OnCreate panic: %v", panicValue)
	}
	host.workers.StartOnLaunch()
	if !core.destroyed {
		if panicValue := safeCall(core.show); panicValue != nil {
			host.reportPanic(panicValue)
		}
		core.restoreWindowState()
	}
	return core, nil
}

func shutdown(host *windowHost, app Application, cfg RunConfig, retErr *error) {
	for _, root := range host.rootSnapshot() {
		if root == nil || root.destroyed {
			continue
		}
		root.finishing = true
		safeCall(root.closeNow)
	}
	host.workers.StopAll()
	if err := host.configureTray(nil); err != nil {
		*retErr = err
	}
	if panicValue := safeCall(app.OnTerminate); panicValue != nil {
		host.reportPanic(panicValue)
		if *retErr == nil {
			*retErr = fmt.Errorf("goview: Application.OnTerminate panic: %v", panicValue)
		}
	}
}

func safeCall(f func()) (recovered any) {
	defer func() {
		if r := recover(); r != nil {
			recovered = r
		}
	}()
	f()
	return nil
}
