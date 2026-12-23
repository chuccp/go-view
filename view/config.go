package view

// LayoutConfig contains layout properties applied through View.ApplyConfig.
type LayoutConfig struct {
	Width              float32
	Height             float32
	WidthLength        Length
	HeightLength       Length
	MinWidth           float32
	MinHeight          float32
	MinWidthLength     Length
	MinHeightLength    Length
	MaxWidth           float32
	MaxHeight          float32
	MaxWidthLength     Length
	MaxHeightLength    Length
	AspectRatio        float32
	Weight             float32
	Gravity            Gravity
	Margins            Insets
	Position           PositionMode
	PositionOffsets    PositionOffsets
	LayerOrder         int
	ArrangementOrder   int
	PositionArea       bool
	OverflowX          OverflowMode
	OverflowY          OverflowMode
	Flex               *FlexItem
	Grid               *GridItem
	HasWidth           bool
	HasHeight          bool
	HasMinWidth        bool
	HasMinHeight       bool
	HasWidthLength     bool
	HasHeightLength    bool
	HasMinWidthLength  bool
	HasMinHeightLength bool
	HasMaxWidth        bool
	HasMaxHeight       bool
	HasMaxWidthLength  bool
	HasMaxHeightLength bool
	HasAspectRatio     bool
}

// Attributes maps canonical attribute names to resource or literal values.
// Layout attributes are configured through ViewConfig.Layout instead.
type Attributes map[string]string

// EventAction represents a semantic event handler bound directly or through a
// Window action ID.
type EventAction struct {
	ID      string
	Handler EventListener
}

// Action references a Window-scoped action ID.
func Action(id string) EventAction { return EventAction{ID: id} }

// Handler binds a semantic event directly to a function.
func Handler(fn EventListener) EventAction { return EventAction{Handler: fn} }

// EventConfig configures high-level semantic events. Low-level pointer, key
// and IME handlers remain Go-only APIs on View.
type EventConfig struct {
	Click        EventAction
	LongClick    EventAction
	DoubleClick  EventAction
	ContextMenu  EventAction
	ValueChanged EventAction
	Submit       EventAction
	FocusChanged EventAction
}

// ViewConfig is the normalized declarative configuration for one View.
type ViewConfig struct {
	Style      string
	Layout     LayoutConfig
	Attributes Attributes
	Events     EventConfig
}

// ViewAction is a Window-scoped action invoked by an XML or ViewConfig event.
type ViewAction func(ctx Context, event *Event)

// ViewActionBinder registers Window-scoped actions.
type ViewActionBinder interface {
	BindViewAction(id string, action ViewAction) error
}

// ViewActionProvider resolves Window-scoped actions during configuration.
type ViewActionProvider interface {
	ResolveViewAction(id string) (ViewAction, bool)
}

// ThemeStyleProvider reports the resource Theme Style selected by the Window.
type ThemeStyleProvider interface {
	ThemeStyleName() string
}
