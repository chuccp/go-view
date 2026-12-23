package material

import "github.com/chuccp/go-view/view"

// Divider is a one DIP semantic separator.
type Divider struct {
	*view.View
}

// NewDivider creates a horizontal Material divider.
func NewDivider(ctx view.Context) *Divider {
	d := &Divider{}
	d.View = view.NewCustomView(ctx, d)
	d.SetHeight(1)
	d.SetAccessible(false)
	return d
}

// DrawContent draws the divider using the current outline role.
func (d *Divider) DrawContent(v *view.View, c view.Canvas, bounds view.Rect) {
	if v == nil || c == nil {
		return
	}
	height := max(bounds.Height(), 1)
	c.DrawRect(view.Rect{
		Left: bounds.Left, Top: bounds.Top,
		Right: bounds.Right, Bottom: bounds.Top + height,
	}, view.Paint{Color: colorsOf(v.Theme()).OutlineVariant})
}

// OnThemeChanged invalidates the semantic divider color.
func (d *Divider) OnThemeChanged(v *view.View, _ *view.Theme) {
	if v != nil {
		v.Invalidate()
	}
}

// ListItem is a Material row with title, optional supporting text and
// leading/trailing slots.
type ListItem struct {
	*view.LinearLayout

	Leading      view.ViewRef
	Trailing     view.ViewRef
	Title        *view.TextView
	Subtitle     *view.TextView
	Body         *view.LinearLayout
	LeadingSlot  *view.FrameLayout
	TrailingSlot *view.FrameLayout
}

type listItemStyleProvider struct{}

// NewListItem creates a padded Material list row.
func NewListItem(ctx view.Context, title, subtitle string) *ListItem {
	item := &ListItem{}
	item.LinearLayout = view.NewLinearLayout(ctx, view.Horizontal)
	item.SetGap(16)
	item.SetPadding(16, 10, 16, 10)
	item.SetMinimumHeight(56)
	item.SetStateStyleProvider(listItemStyleProvider{})

	item.LeadingSlot = view.NewFrameLayout(ctx)
	item.LeadingSlot.SetVisibility(view.Gone)
	item.LeadingSlot.SetAccessible(false)
	item.LinearLayout.AddView(item.LeadingSlot)

	item.Body = view.NewLinearLayout(ctx, view.Vertical)
	item.Body.SetGap(2)
	item.Title = NewText(ctx, title, TitleMedium)
	item.Title.SetPointerTransparent(true)
	item.Subtitle = NewText(ctx, subtitle, BodyMedium)
	item.Subtitle.SetPointerTransparent(true)
	item.Subtitle.SetVisibility(visibilityForText(subtitle))
	item.Body.AddView(item.Title)
	item.Body.AddView(item.Subtitle)
	item.LinearLayout.AddView(item.Body, view.LayoutParams{
		Width: view.MatchParent, Weight: 1, Gravity: view.GravityCenterVertical,
	})
	item.TrailingSlot = view.NewFrameLayout(ctx)
	item.TrailingSlot.SetVisibility(view.Gone)
	item.TrailingSlot.SetAccessible(false)
	item.LinearLayout.AddView(item.TrailingSlot)
	return item
}

// SetLeading slots a view at the start of the row.
func (i *ListItem) SetLeading(v view.ViewRef) *ListItem {
	if i == nil {
		return nil
	}
	if i.Leading != nil {
		i.LeadingSlot.RemoveView(i.Leading)
	}
	i.Leading = v
	if v != nil {
		v.BaseView().SetPointerTransparent(true)
		i.LeadingSlot.AddView(v)
		i.LeadingSlot.SetVisibility(view.Visible)
	} else {
		i.LeadingSlot.SetVisibility(view.Gone)
	}
	return i
}

// SetTrailing slots a view at the end of the row.
func (i *ListItem) SetTrailing(v view.ViewRef) *ListItem {
	if i == nil {
		return nil
	}
	if i.Trailing != nil {
		i.TrailingSlot.RemoveView(i.Trailing)
	}
	i.Trailing = v
	if v != nil {
		i.TrailingSlot.AddView(v)
		i.TrailingSlot.SetVisibility(view.Visible)
	} else {
		i.TrailingSlot.SetVisibility(view.Gone)
	}
	return i
}

// SetSubtitle changes the supporting line.
func (i *ListItem) SetSubtitle(text string) *ListItem {
	if i == nil {
		return nil
	}
	i.Subtitle.SetText(text)
	i.Subtitle.SetVisibility(visibilityForText(text))
	return i
}

func (listItemStyleProvider) ResolveStateStyle(_ *view.View, theme *view.Theme) *view.StateStyleSet {
	colors := colorsOf(theme)
	shape := view.SurfaceStyle{
		Fill:   view.Transparent,
		Text:   colors.OnSurface,
		Radius: shapesOf(theme).M,
	}
	return &view.StateStyleSet{
		Normal:     shape,
		Hover:      shape,
		Focused:    shape,
		Pressed:    shape,
		Disabled:   shape,
		Layer:      colors.Primary,
		Opacity:    opacitiesOf(theme),
		Transition: motionDuration(theme),
	}
}
