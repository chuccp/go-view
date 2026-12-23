package view

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Resources holds the values and layout templates loaded from a resource
// directory (or an fs.FS such as embed.FS). It is read-only after loading.
type Resources struct {
	fsys           fs.FS
	strings        map[string]string
	colors         map[string]Color
	dimens         map[string]float32
	layouts        map[string]*xmlNode
	drawables      map[string]*Image
	backgrounds    map[string][]BackgroundLayer
	surfaces       map[string]SurfaceResource
	filters        map[string][]Filter
	styles         map[string]*styleResource
	attributes     map[string]attributeResource
	colorLists     map[string]*colorStateList
	animators      map[string]*xmlNode
	containerRules map[string]*ContainerResponsiveRuleSet

	nightStrings map[string]string
	nightColors  map[string]Color
	nightDimens  map[string]float32
	nightStyles  map[string]*styleResource

	valueVariants  []qualifiedValueVariant
	layoutVariants []qualifiedLayoutVariant
}

type resourceQualifier struct {
	minWidth  int
	minHeight int
	dark      bool
	locale    string
}

type qualifiedValueVariant struct {
	qualifier resourceQualifier
	resources *Resources
	source    string
}

type qualifiedLayoutVariant struct {
	qualifier resourceQualifier
	name      string
	node      *xmlNode
	source    string
}

// WindowSizeProvider exposes the current Window client size in DIPs so
// resource inflation can select width and height qualified directories.
type WindowSizeProvider interface {
	WindowSize() (width, height float32)
}

// LoadResourcesDir loads resources from a directory containing layout/ and
// values/.
func LoadResourcesDir(dir string) (*Resources, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("view: resources: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("view: resources: %s is not a directory", dir)
	}
	return LoadResources(os.DirFS(dir))
}

// LoadResources loads resources from an fs.FS. The root must contain layout/
// and/or values/.
func LoadResources(fsys fs.FS) (*Resources, error) {
	if fsys == nil {
		return nil, errors.New("view: resources: nil fs.FS")
	}
	r := &Resources{
		fsys:           fsys,
		strings:        make(map[string]string),
		colors:         make(map[string]Color),
		dimens:         make(map[string]float32),
		layouts:        make(map[string]*xmlNode),
		drawables:      make(map[string]*Image),
		backgrounds:    make(map[string][]BackgroundLayer),
		surfaces:       make(map[string]SurfaceResource),
		filters:        make(map[string][]Filter),
		styles:         make(map[string]*styleResource),
		attributes:     make(map[string]attributeResource),
		colorLists:     make(map[string]*colorStateList),
		animators:      make(map[string]*xmlNode),
		containerRules: make(map[string]*ContainerResponsiveRuleSet),
		nightStrings:   make(map[string]string),
		nightColors:    make(map[string]Color),
		nightDimens:    make(map[string]float32),
		nightStyles:    make(map[string]*styleResource),
	}
	if err := r.loadValues(); err != nil {
		return nil, err
	}
	if err := r.loadLayouts(); err != nil {
		return nil, err
	}
	if err := r.loadResponsiveValues(); err != nil {
		return nil, err
	}
	if err := r.loadResponsiveLayouts(); err != nil {
		return nil, err
	}
	if err := r.loadContainerRules(); err != nil {
		return nil, err
	}
	if err := r.loadColorStateLists(); err != nil {
		return nil, err
	}
	if err := r.loadDrawables(); err != nil {
		return nil, err
	}
	if err := r.loadAnimators(); err != nil {
		return nil, err
	}
	if err := r.validateStyleReferences(false); err != nil {
		return nil, err
	}
	if err := r.validateStyleReferences(true); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Resources) loadValues() error {
	if err := r.loadValuesFrom("values"); err != nil {
		return err
	}
	night, err := r.loadValueVariant("values-night")
	if err != nil {
		return err
	}
	if night != nil {
		if len(night.filters) > 0 {
			return errors.New("view: resources: values-night cannot define filter resources")
		}
		r.nightStrings = night.strings
		r.nightColors = night.colors
		r.nightDimens = night.dimens
		r.nightStyles = night.styles
	}
	return r.validateStyles()
}

func (r *Resources) loadValuesFrom(dir string) error {
	files, err := xmlFiles(r.fsys, dir)
	if err != nil {
		return err
	}
	for _, path := range files {
		data, err := fs.ReadFile(r.fsys, path)
		if err != nil {
			return fmt.Errorf("view: resources: %s: %w", path, err)
		}
		root, err := parseXMLTree(data, path)
		if err != nil {
			return err
		}
		if root.tag != "resources" {
			return root.errorf("values root must be <resources>, got <%s>", root.tag)
		}
		if len(root.attrs) != 0 {
			return root.errorf("<resources> does not accept attributes")
		}
		if strings.TrimSpace(root.text) != "" {
			return root.errorf("<resources> cannot contain text")
		}
		for _, child := range root.children {
			if err := r.addValue(child); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Resources) loadValueVariant(dir string) (*Resources, error) {
	files, err := xmlFiles(r.fsys, dir)
	if err != nil || len(files) == 0 {
		return nil, err
	}
	variant := &Resources{
		fsys: r.fsys, strings: make(map[string]string),
		colors: make(map[string]Color), dimens: make(map[string]float32),
		filters: make(map[string][]Filter),
		styles:  make(map[string]*styleResource), attributes: make(map[string]attributeResource),
	}
	if err := variant.loadValuesFrom(dir); err != nil {
		return nil, err
	}
	return variant, nil
}

func (r *Resources) addValue(n *xmlNode) error {
	switch n.tag {
	case "style", "attr", "declare-styleable":
		return r.addConfigValue(n)
	case "filter":
		return r.addFilterValue(n)
	}
	if strings.TrimSpace(n.text) != n.text {
		n.text = strings.TrimSpace(n.text)
	}
	if len(n.children) != 0 {
		return n.errorf("<%s> cannot contain child elements", n.tag)
	}
	if len(n.attrs) != 1 {
		return n.errorf("<%s> needs exactly one name attribute", n.tag)
	}
	name, ok := n.attr("name")
	if !ok || strings.TrimSpace(name) == "" {
		return n.errorf("<%s> needs a non-empty name attribute", n.tag)
	}
	name = strings.TrimSpace(name)
	if !validResourceName(name) {
		return n.errorf("invalid resource name %q", name)
	}
	value := strings.TrimSpace(n.text)
	switch n.tag {
	case "string":
		if _, exists := r.strings[name]; exists {
			return n.errorf("duplicate string resource %q", name)
		}
		r.strings[name] = value
	case "color":
		c, err := parseHex(value)
		if err != nil {
			return n.errorf("color %q: %v", name, err)
		}
		if _, exists := r.colors[name]; exists {
			return n.errorf("duplicate color resource %q", name)
		}
		r.colors[name] = c
	case "dimen":
		d, err := parseValueDimen(value)
		if err != nil {
			return n.errorf("dimen %q: %v", name, err)
		}
		if _, exists := r.dimens[name]; exists {
			return n.errorf("duplicate dimen resource %q", name)
		}
		r.dimens[name] = d
	default:
		return n.errorf("unknown values element <%s>", n.tag)
	}
	return nil
}

func (r *Resources) loadLayouts() error {
	files, err := xmlFiles(r.fsys, "layout")
	if err != nil {
		return err
	}
	for _, path := range files {
		name := strings.TrimSuffix(pathBase(path), ".xml")
		if !validLayoutName(name) {
			return fmt.Errorf("view: resources: invalid layout name %q", name)
		}
		data, err := fs.ReadFile(r.fsys, path)
		if err != nil {
			return fmt.Errorf("view: resources: %s: %w", path, err)
		}
		node, err := parseXMLTree(data, path)
		if err != nil {
			return err
		}
		if _, exists := r.layouts[name]; exists {
			return fmt.Errorf("view: resources: duplicate layout %q", name)
		}
		r.layouts[name] = node
	}
	return nil
}

func xmlFiles(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("view: resources: %s: %w", dir, err)
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".xml") {
			continue
		}
		out = append(out, dir+"/"+entry.Name())
	}
	slices.Sort(out)
	return out, nil
}

func pathBase(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

func validResourceName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z':
		case c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9':
		case c == '_' || c == '-' || c == '.':
		default:
			return false
		}
	}
	return true
}

func validLayoutName(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return false
	}
	return validResourceName(name)
}

func parseValueDimen(value string) (float32, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("empty dimension")
	}
	lower := strings.ToLower(value)
	if !strings.HasSuffix(lower, "dp") && !strings.HasSuffix(lower, "dip") {
		return 0, fmt.Errorf("dimension %q must end in dp", value)
	}
	number := strings.TrimSpace(value[:len(value)-2])
	if strings.HasSuffix(lower, "dip") {
		number = strings.TrimSpace(value[:len(value)-3])
	}
	n, err := strconv.ParseFloat(number, 32)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("invalid dimension %q", value)
	}
	if n < 0 {
		return 0, fmt.Errorf("negative dimension %q", value)
	}
	return float32(n), nil
}

// String returns a string resource.
func (r *Resources) String(name string) (string, bool) {
	if r == nil {
		return "", false
	}
	v, ok := r.strings[name]
	return v, ok
}

func (r *Resources) stringFor(name string, dark bool) (string, bool) {
	if dark {
		if value, ok := r.nightStrings[name]; ok {
			return value, true
		}
	}
	return r.String(name)
}

// Color returns a color resource.
func (r *Resources) Color(name string) (Color, bool) {
	if r == nil {
		return Color{}, false
	}
	v, ok := r.colors[name]
	return v, ok
}

func (r *Resources) colorFor(name string, dark bool) (Color, bool) {
	if dark {
		if value, ok := r.nightColors[name]; ok {
			return value, true
		}
	}
	return r.Color(name)
}

// Dimen returns a dimension resource in DIPs.
func (r *Resources) Dimen(name string) (float32, bool) {
	if r == nil {
		return 0, false
	}
	v, ok := r.dimens[name]
	return v, ok
}

func (r *Resources) dimenFor(name string, dark bool) (float32, bool) {
	if dark {
		if value, ok := r.nightDimens[name]; ok {
			return value, true
		}
	}
	return r.Dimen(name)
}

// LayoutNames returns the loaded layout names in sorted order.
func (r *Resources) LayoutNames() []string {
	if r == nil {
		return nil
	}
	names := make([]string, 0, len(r.layouts))
	for name := range r.layouts {
		names = append(names, name)
	}
	for _, variant := range r.layoutVariants {
		if !slices.Contains(names, variant.name) {
			names = append(names, variant.name)
		}
	}
	slices.Sort(names)
	return names
}

// Inflate parses layout name into a fresh view tree. The returned root is not
// attached to a window; add it to a ViewGroup or a view root.
func (r *Resources) Inflate(ctx Context, name string) (*View, error) {
	if r == nil {
		return nil, errors.New("view: resources: nil Resources")
	}
	if !validLayoutName(name) {
		return nil, fmt.Errorf("view: resources: invalid layout name %q", name)
	}
	configured, err := r.forConfiguration(ctx)
	if err != nil {
		return nil, err
	}
	root, ok := configured.layouts[name]
	if !ok {
		return nil, fmt.Errorf("view: resources: layout %q not found", name)
	}
	inf := &inflater{
		res: configured,
		ctx: resourceContextFor(ctx, configured),
		ids: make(map[int]string),
	}
	return inf.buildLayout(name, root)
}

// baseContext is the fallback when a caller inflates without a window context.
type baseContext struct{}

func (baseContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (baseContext) Done() <-chan struct{}       { return nil }
func (baseContext) Err() error                  { return nil }
func (baseContext) Value(any) any               { return nil }
func (baseContext) Theme() *Theme               { return fallbackTheme }
func (baseContext) Density() float32            { return 1 }
func (baseContext) Resources() *Resources       { return nil }
func (baseContext) IsUIThread() bool            { return true }

// resourceContext adds Resources while preserving every other Context method
// of the underlying window context.
type resourceContext struct {
	Context
	res *Resources
}

func (c *resourceContext) ToastHost() ToastHost {
	if provider, ok := c.Context.(ToastHostProvider); ok {
		return provider.ToastHost()
	}
	return nil
}

var (
	_ OverlayHostProvider    = (*resourceContext)(nil)
	_ ToastHostProvider      = (*resourceContext)(nil)
	_ ClipboardHost          = (*resourceContext)(nil)
	_ WindowHostProvider     = (*resourceContext)(nil)
	_ AccessibilityAnnouncer = (*resourceContext)(nil)
	_ PanicReporter          = (*resourceContext)(nil)
	_ NativeViewHostProvider = (*resourceContext)(nil)
	_ ViewActionProvider     = (*resourceContext)(nil)
	_ ThemeStyleProvider     = (*resourceContext)(nil)
)

func (c *resourceContext) Resources() *Resources { return c.res }

func (c *resourceContext) ResolveViewAction(id string) (ViewAction, bool) {
	if provider, ok := c.Context.(ViewActionProvider); ok {
		return provider.ResolveViewAction(id)
	}
	return nil, false
}

func (c *resourceContext) ThemeStyleName() string {
	if provider, ok := c.Context.(ThemeStyleProvider); ok {
		return provider.ThemeStyleName()
	}
	return ""
}

func (c *resourceContext) Clipboard() Clipboard {
	if host, ok := c.Context.(ClipboardHost); ok {
		return host.Clipboard()
	}
	return nil
}

func (c *resourceContext) OverlayHost() OverlayHost {
	if provider, ok := c.Context.(OverlayHostProvider); ok {
		return provider.OverlayHost()
	}
	return nil
}

func (c *resourceContext) WindowHost() WindowHost {
	if provider, ok := c.Context.(WindowHostProvider); ok {
		return provider.WindowHost()
	}
	host, _ := c.Context.(WindowHost)
	return host
}

func (c *resourceContext) Announce(
	text string,
	priority AccessibilityAnnouncementPriority,
) bool {
	if host, ok := c.Context.(AccessibilityAnnouncer); ok {
		return host.Announce(text, priority)
	}
	return false
}

func (c *resourceContext) ReportPanic(recovered any) {
	if reporter, ok := c.Context.(PanicReporter); ok {
		reporter.ReportPanic(recovered)
	}
}

func (c *resourceContext) NativeViewHost() NativeViewHost {
	if provider, ok := c.Context.(NativeViewHostProvider); ok {
		return provider.NativeViewHost()
	}
	return nil
}

func resourceContextFor(ctx Context, r *Resources) Context {
	if ctx == nil {
		ctx = baseContext{}
	}
	if ctx.Resources() == r {
		return ctx
	}
	return &resourceContext{Context: ctx, res: r}
}
