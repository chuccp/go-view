package debugui

import "github.com/chuccp/go-view/view"

const (
	glassButtonWidth  float32 = 76
	glassButtonHeight float32 = 46
	glassButtonMargin float32 = 16
)

type glassButton struct {
	label        string
	activate     func()
	moveTo       func(x, y float32)
	hovered      bool
	dragging     bool
	moved        bool
	startClientX float32
	startClientY float32
	startX       float32
	startY       float32
}

func newGlassButton(
	ctx view.Context,
	label string,
	activate func(),
	moveTo func(x, y float32),
) *view.View {
	content := &glassButton{
		label:    label,
		activate: activate,
		moveTo:   moveTo,
	}
	button := view.NewCustomView(ctx, content)
	button.SetTag("DebugInspectorButton")
	button.SetContentDescription("打开实时 Debug 检查器，可按住拖动")
	button.SetTooltip("点击打开 Debug · 按住拖动")
	button.SetClickable(true)
	button.SetFocusable(true)
	button.SetCursor(view.CursorPointer)
	button.SetRadius(glassButtonHeight / 2)
	transform := button.Transform()
	transform.Elevation = 5
	button.SetTransform(transform)
	return button
}

func (g *glassButton) MeasureContent(_ *view.View, _ view.Canvas, _, _ view.MeasureSpec) view.Size {
	return view.Size{Width: glassButtonWidth, Height: glassButtonHeight}
}

func (g *glassButton) DrawContent(v *view.View, canvas view.Canvas, bounds view.Rect) {
	if g == nil || v == nil || canvas == nil {
		return
	}
	theme := v.Theme()
	if theme == nil {
		theme = view.LightTheme()
	}
	radius := min(bounds.Height()/2, glassButtonHeight/2)
	fillAlpha := float32(0.70)
	if g.hovered {
		fillAlpha = 0.78
	}
	if g.dragging {
		fillAlpha = 0.82
	}
	fill := theme.Surface
	if theme.Dark {
		fill = view.RGB(40, 43, 52)
	} else {
		fill = view.RGB(250, 250, 253)
	}
	canvas.DrawRoundRect(bounds, radius, view.Paint{Color: fill.Alpha(fillAlpha)})

	highlight := bounds
	highlight.Left += 3
	highlight.Right -= 3
	highlight.Top += 3
	highlight.Bottom = bounds.Top + bounds.Height()*0.48
	highlightRadius := max(radius-3, 2)
	highlightAlpha := float32(0.24)
	if theme.Dark {
		highlightAlpha = 0.12
	}
	canvas.DrawRoundRect(highlight, highlightRadius, view.Paint{
		Color: view.RGBA(255, 255, 255, highlightAlpha),
	})
	canvas.DrawRoundRect(bounds.Inflate(-0.5), max(radius-0.5, 0), view.Paint{
		Color:       view.RGBA(255, 255, 255, 0.68),
		StrokeWidth: 1,
	})

	paint := view.Paint{
		Color:    theme.Text,
		TextSize: 12,
		Bold:     true,
		Align:    view.Center,
	}
	textSize := canvas.MeasureText(g.label, paint)
	canvas.DrawText(
		g.label,
		bounds.Left+bounds.Width()/2,
		bounds.Top+(bounds.Height()-textSize.Height)/2+textSize.Height*0.8,
		paint,
	)
}

func (g *glassButton) HandleClick(v *view.View, _ *view.Event) {
	if g == nil || v == nil || !v.IsEnabled() {
		return
	}
	if g.activate != nil {
		g.activate()
	}
}

func (g *glassButton) HandleMouseDown(v *view.View, event *view.Event) {
	if g == nil || event == nil || event.Button != view.MouseLeft {
		return
	}
	g.dragging = true
	g.moved = false
	g.startClientX = event.ClientX
	g.startClientY = event.ClientY
	g.startX, g.startY = v.Translation()
	if v != nil {
		v.SetCursor(view.CursorMove)
		v.Invalidate()
	}
	event.PreventDefault()
}

func (g *glassButton) HandleMouseMove(v *view.View, event *view.Event) {
	if g == nil || !g.dragging || event == nil {
		return
	}
	dx := event.ClientX - g.startClientX
	dy := event.ClientY - g.startClientY
	if !g.moved && dx*dx+dy*dy >= 9 {
		g.moved = true
	}
	if g.moved && g.moveTo != nil {
		g.moveTo(g.startX+dx, g.startY+dy)
	}
	if v != nil {
		v.Invalidate()
	}
	event.PreventDefault()
}

func (g *glassButton) HandleMouseUp(v *view.View, event *view.Event) {
	if g == nil || !g.dragging || event == nil || event.Button != view.MouseLeft {
		return
	}
	moved := g.moved
	g.dragging = false
	g.moved = false
	if v != nil {
		v.SetCursor(view.CursorPointer)
		v.Invalidate()
	}
	event.PreventDefault()
	if !moved && g.activate != nil {
		g.activate()
	}
}

func (g *glassButton) HandleMouseEnter(v *view.View, _ *view.Event) {
	if g == nil || v == nil {
		return
	}
	g.hovered = true
	v.Invalidate()
}

func (g *glassButton) HandleMouseLeave(v *view.View, _ *view.Event) {
	if g == nil || v == nil {
		return
	}
	g.hovered = false
	v.Invalidate()
}

func clampAxis(value, low, high float32) float32 {
	if low > high {
		mid := (low + high) / 2
		low, high = mid, mid
	}
	return min(max(value, low), high)
}
