package window

import (
	"testing"

	"github.com/chuccp/go-view/i18n"
	"github.com/chuccp/go-view/view"
)

func findRole(items []MenuItem, role MenuRole) (MenuItem, bool) {
	for _, item := range items {
		if item.Role == role {
			return item, true
		}
	}
	return MenuItem{}, false
}

func TestExpandMenuRoles(t *testing.T) {
	i18n.SetLocale("en")
	t.Cleanup(func() { i18n.SetLocale("") })

	items := expandMenuItems([]MenuItem{
		{Role: MenuRoleFile},
		{Role: MenuRoleEdit},
		{Role: MenuRoleView},
		{Role: MenuRoleWindow},
		{Role: MenuRoleQuit},
	}, false)
	file, ok := findRole(items, MenuRoleFile)
	if !ok || file.Label != "File" {
		t.Fatalf("file = %+v ok=%v", file, ok)
	}
	if quit, ok := findRole(file.Children, MenuRoleQuit); !ok || quit.Action == nil || quit.Shortcut == "" {
		t.Fatalf("file quit = %+v ok=%v", quit, ok)
	}
	edit, ok := findRole(items, MenuRoleEdit)
	if !ok || edit.Label != "Edit" || len(edit.Children) != 8 {
		t.Fatalf("edit = %+v ok=%v", edit, ok)
	}
	copyItem, ok := findRole(edit.Children, MenuRoleCopy)
	if !ok || copyItem.Label != "Copy" || copyItem.Shortcut != "CmdOrCtrl+C" || copyItem.Action == nil {
		t.Fatalf("copy = %+v ok=%v", copyItem, ok)
	}
	viewMenu, ok := findRole(items, MenuRoleView)
	if !ok || viewMenu.Label != "View" {
		t.Fatalf("view = %+v ok=%v", viewMenu, ok)
	}
	if _, ok := findRole(viewMenu.Children, MenuRoleFullscreen); !ok {
		t.Fatal("view menu has no fullscreen item")
	}
	windowMenu, hasWindow := findRole(items, MenuRoleWindow)
	if !hasWindow || len(windowMenu.Children) != 4 {
		t.Fatalf("window = %+v ok=%v", windowMenu, hasWindow)
	}
	if items := expandMenuItems([]MenuItem{{Role: MenuRoleWindow}}, true); len(items) != 0 {
		t.Fatalf("native Window menu was expanded: %+v", items)
	}
}

func TestMenuRoleLabelsFollowLocale(t *testing.T) {
	i18n.SetLocale("zh-CN")
	t.Cleanup(func() { i18n.SetLocale("") })
	items := expandMenuItems([]MenuItem{{Role: MenuRoleFile}, {Role: MenuRoleEdit}}, false)
	file, _ := findRole(items, MenuRoleFile)
	edit, _ := findRole(items, MenuRoleEdit)
	if file.Label != "文件" || edit.Label != "编辑" {
		t.Fatalf("labels = %q/%q", file.Label, edit.Label)
	}
	copyItem, _ := findRole(edit.Children, MenuRoleCopy)
	if copyItem.Label != "复制" {
		t.Fatalf("copy label = %q", copyItem.Label)
	}
}

func TestMenuRoleTranslationTag(t *testing.T) {
	cases := map[string]string{
		"en-US":    "en",
		"zh-CN":    "zh-hans",
		"zh-HK":    "zh-hant",
		"zh-TW":    "zh-hant",
		"yue-Hant": "zh-hant",
		"fr-FR":    "fr",
		"":         "en",
	}
	for input, want := range cases {
		if got := roleTranslationTag(input); got != want {
			t.Errorf("roleTranslationTag(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMenuRoleCopyDispatchesToFocusedEditor(t *testing.T) {
	i18n.SetLocale("en")
	t.Cleanup(func() { i18n.SetLocale("") })
	var editor *view.EditText
	w := newTestWindow("main", nil)
	w.onCreate = func(ctx *Context, _ *Bundle) {
		editor = view.NewEditText(ctx, "hello")
		ctx.SetContentView(editor)
	}
	root, host, backend := newRootCore(t, w)
	if editor == nil || !editor.RequestFocus() {
		t.Fatal("editor did not take focus")
	}
	editor.SelectAll()

	if err := host.configureMenu(NewMenu(MenuItem{Role: MenuRoleEdit})); err != nil {
		t.Fatal(err)
	}
	if len(backend.menu) != 1 || len(backend.menu[0].Children) != 8 {
		t.Fatalf("native menu = %+v", backend.menu)
	}
	copyID := uintptr(0)
	for _, item := range backend.menu[0].Children {
		if item.Label == "Copy" {
			copyID = uintptr(item.ID)
		}
	}
	if copyID == 0 {
		t.Fatal("copy item has no command ID")
	}
	backend.menuFn(int(copyID))
	if backend.clipboard != "hello" {
		t.Fatalf("clipboard = %q", backend.clipboard)
	}
	_ = root
}
