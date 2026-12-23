// Package debugui implements the opt-in runtime view inspector used by debug
// applications.
package debugui

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/chuccp/go-view/view"
)

const (
	panelEdgeMargin float32 = 8
)

// FrameObserver registers a callback after each completed frame and returns a
// function that removes it.
type FrameObserver func(owner view.ViewRef, fn func()) func()

// Inspector owns the source-window button and the state bridge to an optional
// inspector panel. The panel is hosted by a separate native Window.
type Inspector struct {
	content   view.ViewRef
	root      *view.FrameLayout
	button    *view.View
	openPanel func()
	panel     *inspectorPanel
}

type inspectorPanel struct {
	ctx    view.Context
	code   *view.CodeEditor
	status *view.TextView
}

// Wrap mounts the translucent floating button above content. openPanel asks
// the Window layer to show or focus the separate native inspector panel.
func Wrap(
	ctx view.Context,
	content view.ViewRef,
	openPanel func(),
	observe FrameObserver,
) (view.ViewRef, *Inspector) {
	if ctx == nil || content == nil || content.BaseView() == nil {
		return content, nil
	}
	root := view.NewFrameLayout(ctx)
	root.SetTag("DebugInspectorHost")
	root.AddView(content, view.LayoutParams{
		Width:  view.MatchParent,
		Height: view.MatchParent,
	})

	inspector := &Inspector{
		content:   content,
		root:      root,
		openPanel: openPanel,
	}
	inspector.button = newGlassButton(ctx, "Debug", inspector.requestPanel, inspector.moveButton)
	root.AddView(inspector.button, view.LayoutParams{
		Width:   glassButtonWidth,
		Height:  glassButtonHeight,
		Gravity: view.GravityBottom | view.GravityRight,
		Margins: view.Insets{
			Right:  glassButtonMargin,
			Bottom: glassButtonMargin,
		},
	})
	if observe != nil {
		observe(root, inspector.refreshIfChanged)
	}
	return root, inspector
}

// MountPanel creates the opaque content for the separate native inspector
// Window. closePanel is invoked by the panel's Close button.
func (i *Inspector) MountPanel(ctx view.Context, closePanel func()) view.ViewRef {
	if i == nil || ctx == nil {
		return nil
	}
	theme := ctx.Theme()
	if theme == nil {
		theme = view.LightTheme()
	}

	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetTag("DebugInspectorWindow")
	root.SetBackgroundColor(opaqueColor(theme.Background))
	root.SetPadding(0, 0, 0, 0)

	header := view.NewLinearLayout(ctx, view.Horizontal)
	header.SetTag("DebugInspectorHeader")
	header.SetGravity(view.GravityCenterVertical)
	header.SetGap(8)
	header.SetPadding(14, 10, 10, 10)
	header.SetBackgroundColor(opaqueColor(theme.Surface))

	title := view.NewTextView(ctx, "运行时视图检查器")
	title.SetTag("DebugInspectorTitle")
	title.SetBold(true)
	title.SetTextSize(14)
	title.SetTextColor(theme.Text)
	header.AddView(title, view.LayoutParams{
		Width:  view.MatchParent,
		Height: view.WrapContent,
		Weight: 1,
	})

	refreshButton := view.NewButton(ctx, "刷新")
	refreshButton.SetTag("DebugInspectorRefresh")
	refreshButton.SetContentDescription("刷新当前运行时视图树")
	header.AddView(refreshButton, view.LayoutParams{
		Width:  view.WrapContent,
		Height: view.WrapContent,
	})

	closeButton := view.NewButton(ctx, "关闭")
	closeButton.SetTag("DebugInspectorClose")
	closeButton.SetContentDescription("关闭运行时视图检查器")
	header.AddView(closeButton, view.LayoutParams{
		Width:  view.WrapContent,
		Height: view.WrapContent,
	})
	root.AddView(header, view.LayoutParams{
		Width:  view.MatchParent,
		Height: view.WrapContent,
	})

	status := view.NewTextView(ctx, "")
	status.SetTag("DebugInspectorStatus")
	status.SetTextSize(11)
	status.SetTextColor(theme.TextMuted)
	status.SetPadding(14, 7, 14, 7)
	root.AddView(status, view.LayoutParams{
		Width:  view.MatchParent,
		Height: view.WrapContent,
	})

	code := view.NewCodeEditor(ctx)
	code.SetTag("DebugInspectorXML")
	code.SetReadOnly(true)
	code.SetLanguage("xml")
	code.SetContentDescription("当前界面的运行时 Debug 视图树")
	code.SetBackgroundColor(view.Transparent)
	code.SetTextColor(theme.Text)
	root.AddView(code, view.LayoutParams{
		Width:  view.MatchParent,
		Height: 0,
		Weight: 1,
	})

	i.panel = &inspectorPanel{
		ctx:    ctx,
		code:   code,
		status: status,
	}
	i.SetPanelOpen(true)
	refreshButton.OnClick(func(*view.Event) {
		i.refresh()
	})
	closeButton.OnClick(func(*view.Event) {
		if closePanel != nil {
			closePanel()
		}
	})
	i.refresh()
	return root
}

// UnmountPanel detaches the current panel state when its native Window is
// destroyed. Passing ctx prevents a stale close callback from clearing a newer
// panel opened from the same source Window.
func (i *Inspector) UnmountPanel(ctx view.Context) bool {
	if i != nil && i.panel != nil && (ctx == nil || i.panel.ctx == ctx) {
		i.panel = nil
		i.SetPanelOpen(false)
		return true
	}
	return false
}

// SetPanelOpen hides the source-window Debug button while a separate panel is
// open and restores it after the panel closes.
func (i *Inspector) SetPanelOpen(open bool) {
	if i == nil || i.button == nil {
		return
	}
	if open {
		i.button.SetVisibility(view.Gone)
	} else {
		i.button.SetVisibility(view.Visible)
	}
}

func (i *Inspector) requestPanel() {
	if i != nil && i.openPanel != nil {
		i.openPanel()
	}
}

func (i *Inspector) moveButton(x, y float32) {
	if i == nil || i.button == nil {
		return
	}
	root := i.root.BoundsInWindow()
	if root.Width() <= 0 || root.Height() <= 0 {
		i.button.SetTranslation(x, y)
		return
	}
	baseLeft := root.Right - glassButtonMargin - glassButtonWidth
	baseTop := root.Bottom - glassButtonMargin - glassButtonHeight
	x = clampAxis(
		x,
		root.Left+panelEdgeMargin-baseLeft,
		root.Right-panelEdgeMargin-glassButtonWidth-baseLeft,
	)
	y = clampAxis(
		y,
		root.Top+panelEdgeMargin-baseTop,
		root.Bottom-panelEdgeMargin-glassButtonHeight-baseTop,
	)
	i.button.SetTranslation(x, y)
}

func (i *Inspector) refreshIfChanged() {
	if i == nil {
		return
	}
	if i.panel == nil || i.panel.code == nil {
		return
	}
	xml := view.TreeXML(i.content)
	if xml == i.panel.code.GetText() {
		return
	}
	i.setXML(xml)
}

func (i *Inspector) refresh() {
	if i == nil || i.panel == nil || i.panel.code == nil || i.panel.status == nil {
		return
	}
	i.setXML(view.TreeXML(i.content))
}

func (i *Inspector) setXML(xml string) {
	selectionStart, selectionEnd := i.panel.code.Selection()
	i.panel.code.SetText(xml)
	length := utf8.RuneCountInString(xml)
	selectionStart = min(selectionStart, length)
	selectionEnd = min(selectionEnd, length)
	i.panel.code.SetSelection(selectionStart, selectionEnd)
	lineCount := 1
	for _, rune := range xml {
		if rune == '\n' {
			lineCount++
		}
	}
	i.panel.status.SetText(fmt.Sprintf(
		"实时视图树 · %d 行 · %s · 独立非模态窗口，可拖出主窗口，右下角可调整大小",
		lineCount-1,
		time.Now().Format("15:04:05"),
	))
}

func opaqueColor(color view.Color) view.Color {
	color.A = 255
	return color
}
