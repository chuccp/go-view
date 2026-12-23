package window

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestContextRichClipboard(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	clipboard := root.ctx.Clipboard()
	if clipboard == nil || !clipboard.Supported() {
		t.Fatal("clipboard adapter is unavailable")
	}
	file := filepath.Join(t.TempDir(), "a.txt")
	err := clipboard.Write(view.ClipboardData{
		Items: []view.ClipboardItem{
			{MIME: "text/plain", Data: []byte("hello")},
			{MIME: "text/html", Data: []byte("<b>hello</b>")},
			{MIME: "image/png", Data: []byte{1, 2, 3}},
		},
		Files: []string{file},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(backend.clipboardData.Items) != 3 || backend.clipboardData.Files[0] != file {
		t.Fatalf("backend clipboard = %+v", backend.clipboardData)
	}
	data, err := clipboard.Read("text/html", "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Items) != 2 || data.Items[0].MIME != "text/html" ||
		string(data.Items[1].Data) != string([]byte{1, 2, 3}) {
		t.Fatalf("read data = %+v", data)
	}
	files, err := clipboard.ReadFiles()
	if err != nil || !reflect.DeepEqual(files, []string{file}) {
		t.Fatalf("files = %v, %v", files, err)
	}
	if err := clipboard.Clear(); err != nil {
		t.Fatal(err)
	}
	if len(backend.clipboardData.Items) != 0 {
		t.Fatalf("clipboard was not cleared: %+v", backend.clipboardData)
	}
}
