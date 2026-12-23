package main

import (
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

const startPage = `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>New Tab</title>
<style>
  :root { color-scheme: light; }
  html, body { height: 100%; }
  body {
    margin: 0; display: grid; place-items: center;
    font: 15px/1.5 system-ui, -apple-system, "Segoe UI", sans-serif;
    background: #fff; color: #202124;
  }
  main { width: min(680px, 86vw); text-align: center; }
  .logo {
    width: 64px; height: 64px; margin: 0 auto 18px;
    display: grid; place-items: center; border-radius: 50%;
    background: #1a73e8; color: #fff; font-size: 26px; font-weight: 700;
  }
  h1 { margin: 0 0 8px; font-size: 28px; font-weight: 500; }
  p { margin: 0 0 26px; color: #5f6368; }
  .links { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
  a {
    display: block; padding: 16px; border: 1px solid #dadce0; border-radius: 12px;
    color: #1a73e8; text-decoration: none; background: #fff; font-weight: 600;
  }
  a span { display: block; margin-top: 4px; color: #5f6368; font: 12px system-ui; font-weight: 400; }
  a:hover { background: #f8faff; border-color: #c6dafc; }
  footer { margin-top: 24px; color: #80868b; font-size: 12px; }
</style>
</head>
<body>
<main>
  <div class="logo">G</div>
  <h1>go-view browser</h1>
  <p>Type an address above, or start with one of these.</p>
  <div class="links">
    <a href="https://go.dev">Go<span>go.dev</span></a>
    <a href="https://github.com/chuccp/go-view">go-view<span>GitHub repository</span></a>
    <a href="https://developer.mozilla.org">MDN<span>Web documentation</span></a>
  </div>
  <footer>WebView2 on Windows · WKWebView on macOS</footer>
</main>
</body>
</html>`

var (
	colorToolbar = view.Hex("#f1f3f4")
	colorTabBar  = view.Hex("#dee1e6")
	colorText    = view.Hex("#202124")
	colorMuted   = view.Hex("#5f6368")
	colorBorder  = view.Hex("#dadce0")
	colorAccent  = view.Hex("#1a73e8")
	colorWhite   = view.Hex("#ffffff")
)

type browserTab struct {
	web   *view.WebView
	item  *view.LinearLayout
	label *view.TextView
	close *view.TextView
	addr  string
}

type browserWindow struct {
	ctx      *goview.Context
	tabBar   *view.LinearLayout
	tabsHost *view.LinearLayout
	pages    *view.FrameLayout
	address  *view.EditText
	tabs     []*browserTab
	active   int
}

func (w *browserWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	w.active = -1

	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetBackgroundColor(colorWhite)

	w.tabBar = view.NewLinearLayout(ctx, view.Horizontal)
	w.tabBar.SetBackgroundColor(colorTabBar)
	w.tabBar.SetPadding(8, 5, 8, 0)
	w.tabBar.SetGap(4)
	w.tabsHost = view.NewLinearLayout(ctx, view.Horizontal)
	w.tabsHost.SetGap(4)
	w.tabsHost.SetGravity(view.GravityCenterVertical)
	w.tabBar.AddView(w.tabsHost, view.LayoutParams{Width: 0, Height: 32, Weight: 1})
	plus := compactButton(ctx, "+", "New tab (up to 8)")
	plus.OnClick(func(*view.Event) { w.addTab(true) })
	w.tabBar.AddView(plus, view.LayoutParams{Width: 32, Height: 32})
	root.AddView(w.tabBar, view.LayoutParams{Width: view.MatchParent, Height: 37})

	toolbar := view.NewLinearLayout(ctx, view.Horizontal)
	toolbar.SetBackgroundColor(colorToolbar)
	toolbar.SetPadding(8, 7, 8, 7)
	toolbar.SetGap(4)

	back := compactButton(ctx, "←", "Back")
	back.OnClick(func(*view.Event) {
		if web := w.activeWeb(); web != nil {
			web.GoBack()
		}
	})
	forward := compactButton(ctx, "→", "Forward")
	forward.OnClick(func(*view.Event) {
		if web := w.activeWeb(); web != nil {
			web.GoForward()
		}
	})
	reload := compactButton(ctx, "⟳", "Reload")
	reload.OnClick(func(*view.Event) {
		if tab := w.activeTab(); tab != nil {
			if tab.addr == "" {
				tab.web.LoadHTML(startPage)
			} else {
				tab.web.Reload()
			}
		}
	})
	home := compactButton(ctx, "⌂", "Home")
	home.OnClick(func(*view.Event) { w.goHome() })
	nav := view.NewLinearLayout(ctx, view.Horizontal)
	nav.SetGap(4)
	for _, button := range []*view.TextView{back, forward, reload, home} {
		nav.AddView(button, view.LayoutParams{Width: 34, Height: 34})
	}
	toolbar.AddView(nav, view.LayoutParams{Height: 34})

	w.address = view.NewEditText(ctx)
	w.address.SetHint("Search Google or type a URL")
	w.address.SetHeight(34)
	w.address.SetPadding(12, 0, 12, 0)
	w.address.SetTextColor(colorText)
	w.address.SetBackgroundColor(colorWhite)
	w.address.SetBorder(1, colorBorder)
	w.address.SetRadius(17)
	w.address.OnSubmit(func(value string) { w.navigate(value) })
	addressHost := view.NewLinearLayout(ctx, view.Horizontal)
	addressHost.AddView(w.address, view.LayoutParams{Width: view.MatchParent, Height: 34})
	toolbar.AddView(addressHost, view.LayoutParams{Width: 0, Height: 34, Weight: 1})

	right := view.NewLinearLayout(ctx, view.Horizontal)
	right.SetGap(4)
	goButton := compactButton(ctx, "Go", "Open address")
	goButton.SetTextColor(colorAccent)
	goButton.SetBold(true)
	goButton.OnClick(func(*view.Event) { w.navigate(w.address.GetText()) })
	right.AddView(goButton, view.LayoutParams{Width: 42, Height: 34})
	menu := compactButton(ctx, "⋮", "About go-view Browser")
	menu.OnClick(func(*view.Event) { w.showAbout() })
	right.AddView(menu, view.LayoutParams{Width: 34, Height: 34})
	toolbar.AddView(right, view.LayoutParams{Width: 80, Height: 34})
	root.AddView(toolbar, view.LayoutParams{Width: view.MatchParent, Height: 48})

	w.pages = view.NewFrameLayout(ctx)
	w.pages.SetBackgroundColor(colorWhite)
	root.AddView(w.pages, view.LayoutParams{Width: view.MatchParent, Height: 0, Weight: 1})

	ctx.SetContentView(root)
	w.addTab(true)
	w.address.RequestFocus()
}

func (w *browserWindow) showAbout() {
	content := view.NewLinearLayout(w.ctx, view.Vertical)
	content.SetGap(10)
	title := view.NewTextView(w.ctx, "go-view Browser")
	title.SetTextSize(20)
	title.SetBold(true)
	content.AddView(title)
	content.AddView(view.NewTextView(w.ctx, "A small Chrome-style browser built with go-view."))
	content.AddView(view.NewTextView(w.ctx, "Windows uses WebView2; macOS uses WKWebView."))
	closeButton := view.NewPrimaryButton(w.ctx, "Close")
	content.AddView(closeButton)
	dialog := view.NewDialog(w.ctx, view.WithContent(content))
	closeButton.OnClick(func(*view.Event) { dialog.Dismiss() })
	dialog.Show()
}

func (w *browserWindow) addTab(loadStartPage bool) {
	if w == nil || len(w.tabs) >= 8 {
		return
	}
	web := view.NewWebView(w.ctx)
	web.SetBackgroundColor(colorWhite)
	w.pages.AddView(web, view.LayoutParams{Width: view.MatchParent, Height: view.MatchParent})
	web.SetVisibility(view.Invisible)
	if loadStartPage {
		web.LoadHTML(startPage)
	}

	item := view.NewLinearLayout(w.ctx, view.Horizontal)
	item.SetGap(0)
	item.SetHeight(32)
	item.SetGravity(view.GravityCenterVertical)
	item.SetRadius(8)
	label := view.NewTextView(w.ctx, "New Tab")
	label.SetTextSize(13)
	label.SetPadding(12, 0, 4, 0)
	label.SetGravity(view.GravityCenter)
	label.SetClickable(true)
	label.SetFocusable(true)
	label.SetTooltip("Switch tab")
	closeButton := view.NewTextView(w.ctx, "×")
	closeButton.SetTextSize(15)
	closeButton.SetPadding(4, 0, 10, 0)
	closeButton.SetGravity(view.GravityCenter)
	closeButton.SetClickable(true)
	closeButton.SetFocusable(true)
	closeButton.SetTooltip("Close tab")
	item.AddView(label)
	item.AddView(closeButton)
	w.tabsHost.AddView(item)

	tab := &browserTab{web: web, item: item, label: label, close: closeButton}
	w.tabs = append(w.tabs, tab)
	label.OnClick(func(*view.Event) {
		if index := w.indexTab(tab); index >= 0 {
			w.selectTab(index)
		}
	})
	closeButton.OnClick(func(event *view.Event) {
		event.StopPropagation()
		if index := w.indexTab(tab); index >= 0 {
			w.closeTab(index)
		}
	})
	w.selectTab(len(w.tabs) - 1)
}

func (w *browserWindow) indexTab(tab *browserTab) int {
	return slices.Index(w.tabs, tab)
}

func (w *browserWindow) closeTab(index int) {
	if index < 0 || index >= len(w.tabs) || len(w.tabs) == 1 {
		return
	}
	tab := w.tabs[index]
	w.pages.RemoveView(tab.web)
	w.tabsHost.RemoveView(tab.item)
	w.tabs = append(w.tabs[:index], w.tabs[index+1:]...)
	if w.active > index {
		w.active--
	} else if w.active >= len(w.tabs) {
		w.active = len(w.tabs) - 1
	}
	w.selectTab(w.active)
}

func (w *browserWindow) selectTab(index int) {
	if index < 0 || index >= len(w.tabs) {
		return
	}
	w.active = index
	for i, tab := range w.tabs {
		if i == index {
			tab.web.SetVisibility(view.Visible)
		} else {
			tab.web.SetVisibility(view.Invisible)
		}
		selected := i == index
		tab.item.SetBackgroundColor(colorTabBar)
		if selected {
			tab.item.SetBackgroundColor(colorWhite)
		}
		textColor := colorMuted
		if selected {
			textColor = colorText
		}
		tab.label.SetTextColor(textColor)
		tab.close.SetTextColor(textColor)
	}
	tab := w.tabs[index]
	w.address.SetText(tab.addr)
	w.updateTitle(tab)
}

func (w *browserWindow) activeTab() *browserTab {
	if w == nil || w.active < 0 || w.active >= len(w.tabs) {
		return nil
	}
	return w.tabs[w.active]
}

func (w *browserWindow) activeWeb() *view.WebView {
	if tab := w.activeTab(); tab != nil {
		return tab.web
	}
	return nil
}

func (w *browserWindow) goHome() {
	tab := w.activeTab()
	if tab == nil {
		return
	}
	tab.addr = ""
	tab.web.LoadHTML(startPage)
	w.address.SetText("")
	w.updateTabTitle(tab, "New Tab")
}

func (w *browserWindow) navigate(value string) {
	tab := w.activeTab()
	if tab == nil {
		return
	}
	address := browserAddress(value)
	if address == "" {
		w.goHome()
		return
	}
	tab.addr = address
	tab.web.LoadURL(address)
	w.address.SetText(address)
	w.updateTabTitle(tab, tabTitle(address))
}

func (w *browserWindow) updateTitle(tab *browserTab) {
	if tab == nil {
		return
	}
	w.ctx.GetWindow().SetTitle(tabTitle(tab.addr) + " — go-view Browser")
}

func (w *browserWindow) updateTabTitle(tab *browserTab, title string) {
	if tab == nil {
		return
	}
	label := truncateTabTitle(title)
	tab.label.SetText(label)
	if tab == w.activeTab() {
		w.ctx.GetWindow().SetTitle(label + " — go-view Browser")
	}
}

func compactButton(ctx view.Context, glyph, tooltip string) *view.TextView {
	button := view.NewTextView(ctx, glyph)
	button.SetTextSize(17)
	button.SetTextColor(colorMuted)
	button.SetGravity(view.GravityCenter)
	button.SetClickable(true)
	button.SetFocusable(true)
	button.SetRadius(17)
	button.SetTooltip(tooltip)
	return button
}

func browserAddress(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	lower := strings.ToLower(value)
	if strings.Contains(lower, "://") ||
		strings.HasPrefix(lower, "about:") ||
		strings.HasPrefix(lower, "data:") {
		return value
	}
	if filepath.IsAbs(value) || strings.HasPrefix(value, "/") {
		return value
	}
	if !strings.ContainsAny(value, " \t\n") {
		if strings.Contains(value, ".") || strings.HasPrefix(lower, "localhost") {
			return "https://" + value
		}
	}
	return "https://www.google.com/search?q=" + url.QueryEscape(value)
}

func tabTitle(address string) string {
	if address == "" {
		return "New Tab"
	}
	if parsed, err := url.Parse(address); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	if strings.HasPrefix(address, "/") || filepath.IsAbs(address) {
		return "Local file"
	}
	return address
}

func truncateTabTitle(title string) string {
	const maxRunes = 22
	runes := []rune(title)
	if len(runes) <= maxRunes {
		return title
	}
	return string(runes[:maxRunes-1]) + "…"
}

func main() {
	err := goview.New(
		goview.WithTitle("go-view Browser"),
		goview.WithTheme(view.LightTheme()),
		goview.WithSize(1120, 760),
		goview.WithRootWindow(func() goview.Window { return &browserWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("browser closed")
}
