package window

import (
	"errors"
	"io/fs"
	"maps"
	"reflect"
	"time"

	publicsystem "github.com/chuccp/go-view/system"
	"github.com/chuccp/go-view/view"
)

// Option configures one application, Window or modal dialog at construction.
type Option func(*optionConfig)

type optionConfig struct {
	app      AppConfig
	dialog   dialogConfig
	launch   windowLaunchConfig
	headless HeadlessConfig
	err      error
}

// AppConfig is the frozen application and main-Window configuration.
type AppConfig struct {
	Title           string
	Width           int
	Height          int
	Resizable       bool
	MinWidth        int
	MinHeight       int
	MaxWidth        int
	MaxHeight       int
	TitleBar        TitleBarStyle
	Transparent     bool
	DebugMode       bool
	Theme           *view.Theme
	ThemeSet        bool
	LightTheme      *view.Theme
	DarkTheme       *view.Theme
	ThemeStyleLight string
	ThemeStyleDark  string
	ThemeMode       ThemeMode
	ThemeModeSet    bool
	Locale          string

	Resources   *view.Resources
	ResourceDir string
	ResourceFS  fs.FS

	ApplicationFactory func() Application
	RootWindowFactory  func() Window
	Registry           map[string]func() Window
	PanicHandler       func(any)
	Dependencies       *DependencyRegistry
	WorkerDefinitions  map[reflect.Type]WorkerDefinition
	WorkerOrder        []reflect.Type
	Menu               *Menu
	Tray               *Tray
	Adapters           *AdapterRegistry
	StateKey           string
	StateStore         WindowStateStore

	Headless       bool
	HeadlessScript any
	Screenshot     any
	ConfigError    error
}

type dialogConfig struct {
	title      string
	message    string
	width      int
	height     int
	resizable  bool
	overlay    bool
	icon       *view.Image
	content    func(*Context) view.ViewRef
	buttons    []SystemDialogButton
	defaultIdx int
	cancelIdx  int

	submitText string
	cancelText string
	collect    func(*Context, *Bundle) bool

	confirmText string
	defaultNo   bool
	destructive bool

	initialDirectory string
	initialFile      string
	filters          []FileFilter
	allowMultiple    bool
	allowDirectories bool

	menuWidth float32

	onOpen    func(*Context)
	onControl func(func())
}

type windowLaunchConfig struct {
	title          string
	width          int
	height         int
	resizable      bool
	resizableSet   bool
	titleBar       TitleBarStyle
	transparent    bool
	stateKey       string
	hideParent     bool
	fixedSize      bool
	centerParent   bool
	useNativeTitle bool
	noMenu         bool
	noIcon         bool
	modal          bool
	alwaysOnTop    bool
	utility        bool
	popup          bool
	shadow         bool
	immediatePaint bool
	noActivate     bool
}

// HeadlessConfig is the frozen script configuration for one headless run.
type HeadlessConfig struct {
	Live          bool
	Settle        time.Duration
	Density       float32
	FallbackFonts []string
}

func defaultOptionConfig() *optionConfig {
	return &optionConfig{
		app: AppConfig{
			Title:             "go-view",
			Width:             800,
			Height:            600,
			Resizable:         true,
			Locale:            publicsystem.SystemLocale(),
			Theme:             view.LightTheme(),
			Registry:          make(map[string]func() Window),
			Dependencies:      NewDependencyRegistry(),
			WorkerDefinitions: make(map[reflect.Type]WorkerDefinition),
			Adapters:          NewAdapterRegistry(),
		},
		dialog: dialogConfig{
			width:     420,
			height:    220,
			cancelIdx: -1,
			menuWidth: 264,
		},
	}
}

// ConfigureApp applies options once and returns a frozen application config.
func ConfigureApp(options ...Option) AppConfig {
	cfg := defaultOptionConfig()
	applyOptions(cfg, options...)
	if cfg.err != nil {
		cfg.app.ConfigError = cfg.err
	}
	cfg.app.Registry = maps.Clone(cfg.app.Registry)
	if cfg.app.Registry == nil {
		cfg.app.Registry = make(map[string]func() Window)
	}
	cfg.app.WorkerDefinitions = maps.Clone(cfg.app.WorkerDefinitions)
	cfg.app.WorkerOrder = append([]reflect.Type(nil), cfg.app.WorkerOrder...)
	return cfg.app
}

// ConfigureHeadless applies options once and returns frozen headless settings.
func ConfigureHeadless(options ...Option) HeadlessConfig {
	cfg := defaultOptionConfig()
	applyOptions(cfg, options...)
	cfg.headless.FallbackFonts = append([]string(nil), cfg.headless.FallbackFonts...)
	return cfg.headless
}

func configureDialog(options ...Option) dialogConfig {
	cfg := defaultOptionConfig()
	applyOptions(cfg, options...)
	cfg.dialog.buttons = append([]SystemDialogButton(nil), cfg.dialog.buttons...)
	cfg.dialog.filters = cloneFileFilters(cfg.dialog.filters)
	return cfg.dialog
}

func configureLaunch(options ...Option) (windowLaunchConfig, error) {
	cfg := defaultOptionConfig()
	applyOptions(cfg, options...)
	return cfg.launch, cfg.err
}

func applyOptions(cfg *optionConfig, options ...Option) {
	if cfg == nil {
		return
	}
	for _, option := range options {
		if option != nil {
			option(cfg)
		}
	}
}

func setConfigError(cfg *optionConfig, err error) {
	if cfg != nil && cfg.err == nil && err != nil {
		cfg.err = err
	}
}

func WithTitle(title string) Option {
	return func(c *optionConfig) {
		c.app.Title = title
		c.dialog.title = title
		c.launch.title = title
	}
}

func WithMessage(message string) Option {
	return func(c *optionConfig) { c.dialog.message = message }
}

func WithSize(width, height int) Option {
	return func(c *optionConfig) {
		c.app.Width, c.app.Height = width, height
		c.dialog.width, c.dialog.height = width, height
		c.launch.width, c.launch.height = width, height
	}
}

func WithResizable(resizable bool) Option {
	return func(c *optionConfig) {
		c.app.Resizable = resizable
		c.dialog.resizable = resizable
		c.launch.resizable = resizable
		c.launch.resizableSet = true
	}
}

func WithMinSize(width, height int) Option {
	return func(c *optionConfig) {
		c.app.MinWidth, c.app.MinHeight = max(width, 0), max(height, 0)
	}
}

func WithMaxSize(width, height int) Option {
	return func(c *optionConfig) {
		c.app.MaxWidth, c.app.MaxHeight = max(width, 0), max(height, 0)
	}
}

func WithTitleBar(style TitleBarStyle) Option {
	return func(c *optionConfig) {
		c.app.TitleBar = style
		c.launch.titleBar = style
	}
}

func WithTransparent(transparent bool) Option {
	return func(c *optionConfig) {
		c.app.Transparent = transparent
		c.launch.transparent = transparent
	}
}

// WithDebugMode enables the floating runtime XML inspector on every Window.
// It should normally be enabled only in debug builds or debug application
// configurations.
func WithDebugMode(enabled bool) Option {
	return func(c *optionConfig) { c.app.DebugMode = enabled }
}

func WithStateKey(key string) Option {
	return func(c *optionConfig) {
		c.app.StateKey = key
		c.launch.stateKey = key
	}
}

func WithStateStore(store WindowStateStore) Option {
	return func(c *optionConfig) { c.app.StateStore = store }
}

func WithOverlay(overlay bool) Option {
	return func(c *optionConfig) { c.dialog.overlay = overlay }
}

func WithIcon(icon *view.Image) Option {
	return func(c *optionConfig) { c.dialog.icon = icon }
}

func WithContent(factory func(*Context) view.ViewRef) Option {
	return func(c *optionConfig) { c.dialog.content = factory }
}

func WithButton(button SystemDialogButton) Option {
	return func(c *optionConfig) {
		c.dialog.buttons = append(c.dialog.buttons, button)
	}
}

func WithButtons(buttons ...SystemDialogButton) Option {
	return func(c *optionConfig) {
		c.dialog.buttons = append([]SystemDialogButton(nil), buttons...)
	}
}

func WithDefaultButton(index int) Option {
	return func(c *optionConfig) { c.dialog.defaultIdx = index }
}

func WithCancelButton(index int) Option {
	return func(c *optionConfig) { c.dialog.cancelIdx = index }
}

func WithSubmitText(text string) Option {
	return func(c *optionConfig) { c.dialog.submitText = text }
}

func WithCancelText(text string) Option {
	return func(c *optionConfig) { c.dialog.cancelText = text }
}

func WithCollect(collect func(*Context, *Bundle) bool) Option {
	return func(c *optionConfig) { c.dialog.collect = collect }
}

func WithConfirmText(text string) Option {
	return func(c *optionConfig) { c.dialog.confirmText = text }
}

func WithDefaultNo(defaultNo bool) Option {
	return func(c *optionConfig) { c.dialog.defaultNo = defaultNo }
}

func WithDestructive(destructive bool) Option {
	return func(c *optionConfig) { c.dialog.destructive = destructive }
}

func WithInitialDirectory(path string) Option {
	return func(c *optionConfig) { c.dialog.initialDirectory = path }
}

func WithInitialFile(name string) Option {
	return func(c *optionConfig) { c.dialog.initialFile = name }
}

func WithFilter(filter FileFilter) Option {
	return func(c *optionConfig) {
		c.dialog.filters = append(c.dialog.filters, cloneFileFilter(filter))
	}
}

func WithFilters(filters ...FileFilter) Option {
	return func(c *optionConfig) {
		c.dialog.filters = make([]FileFilter, 0, len(filters))
		for _, filter := range filters {
			c.dialog.filters = append(c.dialog.filters, cloneFileFilter(filter))
		}
	}
}

func WithAllowMultiple(allow bool) Option {
	return func(c *optionConfig) { c.dialog.allowMultiple = allow }
}

func WithAllowDirectories(allow bool) Option {
	return func(c *optionConfig) { c.dialog.allowDirectories = allow }
}

func WithMenuWidth(width float32) Option {
	return func(c *optionConfig) { c.dialog.menuWidth = max(width, 0) }
}

func defaultIfNonPositiveFloat(value, fallback float32) float32 {
	if value <= 0 {
		return fallback
	}
	return value
}

func WithOptions(options ...Option) Option {
	return func(c *optionConfig) { applyOptions(c, options...) }
}

func cloneFileFilter(filter FileFilter) FileFilter {
	filter.Extensions = append([]string(nil), filter.Extensions...)
	return filter
}

func cloneFileFilters(filters []FileFilter) []FileFilter {
	if filters == nil {
		return nil
	}
	out := make([]FileFilter, 0, len(filters))
	for _, filter := range filters {
		out = append(out, cloneFileFilter(filter))
	}
	return out
}

func WithApplication(factory func() Application) Option {
	return func(c *optionConfig) { c.app.ApplicationFactory = factory }
}

func WithRootWindow(factory func() Window) Option {
	return func(c *optionConfig) {
		c.app.RootWindowFactory = factory
		if factory == nil {
			setConfigError(c, errors.New("goview: root Window factory is nil"))
		}
	}
}

func WithRegisteredWindow(name string, factory func() Window) Option {
	return func(c *optionConfig) {
		if c.app.Registry == nil {
			c.app.Registry = make(map[string]func() Window)
		}
		c.app.Registry[name] = factory
	}
}

func WithPanicHandler(handler func(any)) Option {
	return func(c *optionConfig) { c.app.PanicHandler = handler }
}

func WithMenu(menu *Menu) Option {
	return func(c *optionConfig) { c.app.Menu = menu }
}

func WithTray(tray *Tray) Option {
	return func(c *optionConfig) { c.app.Tray = tray }
}

func WithTheme(theme *view.Theme) Option {
	return func(c *optionConfig) {
		c.app.Theme = theme
		c.app.ThemeSet = true
	}
}

func WithThemes(light, dark *view.Theme) Option {
	return func(c *optionConfig) {
		c.app.LightTheme, c.app.DarkTheme = light, dark
	}
}

func WithThemeMode(mode ThemeMode) Option {
	return func(c *optionConfig) {
		c.app.ThemeMode = mode
		c.app.ThemeModeSet = true
	}
}

func WithThemeStyles(light, dark string) Option {
	return func(c *optionConfig) {
		c.app.ThemeStyleLight, c.app.ThemeStyleDark = light, dark
	}
}

func WithLocale(locale string) Option {
	return func(c *optionConfig) { c.app.Locale = locale }
}

func WithSystemLocale() Option {
	return func(c *optionConfig) { c.app.Locale = publicsystem.SystemLocale() }
}

func WithResources(resources *view.Resources) Option {
	return func(c *optionConfig) {
		c.app.Resources = resources
		c.app.ResourceDir = ""
		c.app.ResourceFS = nil
	}
}

func WithResourceDir(dir string) Option {
	return func(c *optionConfig) {
		c.app.Resources = nil
		c.app.ResourceDir = dir
		c.app.ResourceFS = nil
	}
}

func WithResourceFS(fsys fs.FS) Option {
	return func(c *optionConfig) {
		c.app.Resources = nil
		c.app.ResourceDir = ""
		c.app.ResourceFS = fsys
	}
}

func WithDependency(value any) Option {
	return func(c *optionConfig) {
		if c.app.Dependencies == nil {
			c.app.Dependencies = NewDependencyRegistry()
		}
		setConfigError(c, c.app.Dependencies.Inject(value))
	}
}

func WithDependencyFactory[T any](factory func(Application) T) Option {
	return func(c *optionConfig) {
		if c.app.Dependencies == nil {
			c.app.Dependencies = NewDependencyRegistry()
		}
		setConfigError(c, c.app.Dependencies.InjectFactory(factory))
	}
}

func WithAdapter[T any](factory func(*Context) T) Option {
	return func(c *optionConfig) {
		if c.app.Adapters == nil {
			c.app.Adapters = NewAdapterRegistry()
		}
		setConfigError(c, c.app.Adapters.Register(factory))
	}
}

func WithWorker[T Worker](factory func() T) Option {
	return withWorker(factory, false)
}

func WithLaunchWorker[T Worker](factory func() T) Option {
	return withWorker(factory, true)
}

func withWorker[T Worker](factory func() T, startOnLaunch bool) Option {
	return func(c *optionConfig) {
		if factory == nil {
			setConfigError(c, errors.New("goview: Worker factory is required"))
			return
		}
		if c.app.WorkerDefinitions == nil {
			c.app.WorkerDefinitions = make(map[reflect.Type]WorkerDefinition)
		}
		typ := reflect.TypeFor[T]()
		if _, exists := c.app.WorkerDefinitions[typ]; !exists {
			c.app.WorkerOrder = append(c.app.WorkerOrder, typ)
		}
		c.app.WorkerDefinitions[typ] = WorkerDefinition{
			Factory:       func() Worker { return factory() },
			StartOnLaunch: startOnLaunch,
		}
	}
}

func WithHeadless(script any) Option {
	return func(c *optionConfig) {
		c.app.Headless = true
		c.app.HeadlessScript = script
	}
}

func WithScreenshot(options any) Option {
	return func(c *optionConfig) { c.app.Screenshot = options }
}

func WithLive() Option {
	return func(c *optionConfig) { c.headless.Live = true }
}

func WithSettle(duration time.Duration) Option {
	return func(c *optionConfig) { c.headless.Settle = duration }
}

func WithDensity(density float32) Option {
	return func(c *optionConfig) { c.headless.Density = density }
}

func WithFallbackFonts(paths ...string) Option {
	return func(c *optionConfig) {
		c.headless.FallbackFonts = append([]string(nil), paths...)
	}
}

func WithHideParent(hide bool) Option {
	return func(c *optionConfig) { c.launch.hideParent = hide }
}

func WithFixedSize(fixed bool) Option {
	return func(c *optionConfig) { c.launch.fixedSize = fixed }
}

func WithCenterParent(center bool) Option {
	return func(c *optionConfig) { c.launch.centerParent = center }
}

func WithNativeTitleBar(native bool) Option {
	return func(c *optionConfig) { c.launch.useNativeTitle = native }
}

func WithNoMenu(noMenu bool) Option {
	return func(c *optionConfig) { c.launch.noMenu = noMenu }
}

func WithNoIcon(noIcon bool) Option {
	return func(c *optionConfig) { c.launch.noIcon = noIcon }
}

func WithModal(modal bool) Option {
	return func(c *optionConfig) { c.launch.modal = modal }
}

func WithAlwaysOnTop(always bool) Option {
	return func(c *optionConfig) { c.launch.alwaysOnTop = always }
}

func WithUtility(utility bool) Option {
	return func(c *optionConfig) { c.launch.utility = utility }
}

func WithPopup(popup bool) Option {
	return func(c *optionConfig) { c.launch.popup = popup }
}

func WithShadow(shadow bool) Option {
	return func(c *optionConfig) { c.launch.shadow = shadow }
}

func withImmediatePaint() Option {
	return func(c *optionConfig) { c.launch.immediatePaint = true }
}

func WithNoActivate(noActivate bool) Option {
	return func(c *optionConfig) { c.launch.noActivate = noActivate }
}
