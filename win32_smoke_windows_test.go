//go:build windows

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type smokeWindow struct {
	ctx       *Context
	destroyed bool
	scheduled bool
}

func (w *smokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.SetGap(8)
	root.AddView(view.NewTextView(ctx, "go-view smoke test"))
	root.AddView(view.NewButton(ctx, "OK"))
	ctx.SetContentView(root)
}

func (w *smokeWindow) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	time.AfterFunc(200*time.Millisecond, func() { w.ctx.Finish() })
}

func (w *smokeWindow) OnDestroy() { w.destroyed = true }

type framelessSmokeWindow struct {
	ctx       *Context
	destroyed bool
}

func (w *framelessSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	header := view.NewFrameLayout(ctx)
	header.SetHeight(36)
	header.SetWindowDrag(true)
	header.AddView(view.NewTextView(ctx, "frameless title"), view.LayoutParams{
		Gravity: view.GravityTop | view.GravityLeft,
		Margins: view.Insets{Left: 10, Top: 8},
	})
	header.AddView(view.NewWindowControls(ctx).SetButtonSize(40, 36), view.LayoutParams{
		Gravity: view.GravityTop | view.GravityRight,
	})
	root.AddView(header, view.LayoutParams{Width: view.MatchParent})
	button := view.NewButton(ctx, "OK")
	button.SetCursor(view.CursorPointer)
	root.AddView(button)
	svg := view.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none">
		<path d="M4 4h16v16H4z" stroke="currentColor" stroke-width="2"/>
	</svg>`))
	icon := view.NewIcon(ctx, svg)
	icon.SetSize(24, 24)
	icon.SetColor(view.Hex("#2563eb"))
	root.AddView(icon)
	gradientIcon := view.NewIcon(ctx, view.MustParseSVG([]byte(`<svg viewBox="0 0 24 24">
		<defs>
			<linearGradient id="g" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="24" y2="0">
				<stop offset="0" stop-color="#22ccee"/>
				<stop offset="1" stop-color="#7c3aed"/>
			</linearGradient>
		</defs>
		<rect width="24" height="24" rx="4" fill="url(#g)"/>
	</svg>`)))
	gradientIcon.SetSize(24, 24)
	root.AddView(gradientIcon)
	ctx.SetContentView(root)

	image := view.NewImage(32, 32)
	for i := 0; i < len(image.Pix); i += 4 {
		image.Pix[i] = 0x22
		image.Pix[i+1] = 0xcc
		image.Pix[i+2] = 0xee
		image.Pix[i+3] = 0xff
	}
	ctx.GetWindow().
		SetIcon(image).
		SetMinimumSize(300, 200)
}

func (w *framelessSmokeWindow) OnActivate() {
	w.ctx.GetWindow().SetCursor(view.CursorPointer)
	w.ctx.GetWindow().SetCursor(view.CursorDefault)
	time.AfterFunc(250*time.Millisecond, func() { w.ctx.Finish() })
}

func (w *framelessSmokeWindow) OnDestroy() { w.destroyed = true }

// TestWin32FramelessSmoke opens a real captionless window with an icon and
// closes itself. It is opt-in for the same reason as TestWin32Smoke.
func TestWin32FramelessSmoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_SMOKE=1 to open a real window")
	}
	menu := NewMenu(
		MenuItem{Role: MenuRoleFile, Children: []MenuItem{
			{Label: "Smoke", Action: func(*Context) {}},
			{Role: MenuRoleQuit},
		}},
		MenuItem{Role: MenuRoleEdit},
		MenuItem{Role: MenuRoleView},
		MenuItem{Role: MenuRoleWindow},
	)
	w := &framelessSmokeWindow{}
	err := New(
		WithTitle("go-view frameless smoke"),
		WithSize(420, 260),
		WithTitleBar(TitleBarFrameless),
		WithMenu(menu),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.destroyed {
		t.Fatal("frameless window was not destroyed")
	}
}

// TestWin32Smoke opens a real window, paints once and closes itself. It is
// opt-in because CI sessions may not have an interactive desktop.
func TestWin32Smoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_SMOKE=1 to open a real window")
	}
	w := &smokeWindow{}
	err := New(
		WithTitle("go-view smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.destroyed {
		t.Fatal("window was not destroyed")
	}
}
