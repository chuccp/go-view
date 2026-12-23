package system

import (
	"errors"
	"path/filepath"
	"testing"

	internalsystem "github.com/chuccp/go-view/internal/system"
)

type fakeRichClipboard struct {
	data       ClipboardData
	formats    []string
	writes     []ClipboardData
	clearCount int
}

func (c *fakeRichClipboard) ReadClipboard(formats []string) (ClipboardData, error) {
	c.formats = append(c.formats, formats...)
	return c.data, nil
}

func (c *fakeRichClipboard) WriteClipboard(data ClipboardData) error {
	c.writes = append(c.writes, data)
	c.data = data
	return nil
}

func (c *fakeRichClipboard) ClearClipboard() error {
	c.clearCount++
	c.data = ClipboardData{}
	return nil
}

type fakeBasicClipboard struct {
	text string
	ok   bool
	sets []string
}

func (c *fakeBasicClipboard) GetClipboardText() (string, bool) { return c.text, c.ok }

func (c *fakeBasicClipboard) SetClipboardText(text string) bool {
	c.sets = append(c.sets, text)
	c.text = text
	c.ok = true
	return true
}

type fakeClipboardBackend struct {
	supported bool
	uiThread  bool
	rich      RichClipboardBackend
	basic     BasicClipboardBackend
}

func (b *fakeClipboardBackend) Supported() bool { return b.supported }

func (b *fakeClipboardBackend) IsUIThread() bool { return b.uiThread }

func (b *fakeClipboardBackend) RichClipboard() RichClipboardBackend { return b.rich }

func (b *fakeClipboardBackend) BasicClipboard() BasicClipboardBackend { return b.basic }

func TestClipboardManagerNilAndUnsupported(t *testing.T) {
	manager := NewClipboardManager(nil)
	if manager.Supported() {
		t.Fatal("nil backend reported support")
	}
	if _, err := manager.Read(); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("Read error = %v", err)
	}
	if err := manager.WriteText("x"); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("WriteText error = %v", err)
	}
	if err := manager.Clear(); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("Clear error = %v", err)
	}
	empty := NewClipboardManager(&fakeClipboardBackend{supported: true, uiThread: true})
	if _, err := empty.Read("text/plain"); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("empty backend Read error = %v", err)
	}
}

func TestClipboardManagerRichDataAndValidation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	rich := &fakeRichClipboard{data: ClipboardData{
		Items: []ClipboardItem{{MIME: "text/plain", Data: []byte("hello")}},
		Files: []string{file},
	}}
	manager := NewClipboardManager(&fakeClipboardBackend{supported: true, uiThread: true, rich: rich})
	if !manager.Supported() {
		t.Fatal("rich clipboard backend was not supported")
	}
	data, err := manager.Read(" text/plain ")
	if err != nil || len(data.Items) != 1 || string(data.Items[0].Data) != "hello" {
		t.Fatalf("Read = %+v, %v", data, err)
	}
	if len(rich.formats) != 1 || rich.formats[0] != "text/plain" {
		t.Fatalf("formats = %v", rich.formats)
	}
	if _, err := manager.Read("bad\x00mime"); err == nil {
		t.Fatal("invalid MIME was accepted")
	}

	image := []byte{1, 2, 3}
	err = manager.Write(ClipboardData{
		Items: []ClipboardItem{
			{MIME: "text/plain", Data: []byte("hello")},
			{MIME: "image/png", Data: image},
		},
		Files: []string{" " + file + " "},
	})
	if err != nil {
		t.Fatal(err)
	}
	image[0] = 99
	if len(rich.writes) != 1 || rich.writes[0].Items[1].Data[0] != 1 {
		t.Fatalf("written data = %+v", rich.writes)
	}
	if rich.writes[0].Files[0] != file {
		t.Fatalf("written file = %q, want %q", rich.writes[0].Files[0], file)
	}
	if err := manager.Write(ClipboardData{Items: []ClipboardItem{
		{MIME: "text/plain", Data: []byte("a")},
		{MIME: "text/plain", Data: []byte("b")},
	}}); err == nil {
		t.Fatal("duplicate MIME was accepted")
	}
	if err := manager.Write(ClipboardData{Files: []string{"relative.txt"}}); err == nil {
		t.Fatal("relative clipboard file was accepted")
	}

	files, err := manager.ReadFiles()
	if err != nil || len(files) != 1 || files[0] != file {
		t.Fatalf("ReadFiles = %v, %v", files, err)
	}
	files[0] = "mutated"
	if rich.data.Files[0] != file {
		t.Fatal("ReadFiles did not return an independent slice")
	}
	if err := manager.Clear(); err != nil || rich.clearCount != 1 {
		t.Fatalf("Clear err=%v count=%d", err, rich.clearCount)
	}
}

func TestClipboardManagerBasicFallback(t *testing.T) {
	basic := &fakeBasicClipboard{text: "hello", ok: true}
	manager := NewClipboardManager(&fakeClipboardBackend{supported: true, uiThread: true, basic: basic})
	data, err := manager.Read()
	if err != nil || len(data.Items) != 1 || data.Items[0].MIME != "text/plain" || string(data.Items[0].Data) != "hello" {
		t.Fatalf("Read = %+v, %v", data, err)
	}
	text, err := manager.ReadText()
	if err != nil || text != "hello" {
		t.Fatalf("ReadText = %q, %v", text, err)
	}
	if err := manager.WriteText("world"); err != nil {
		t.Fatal(err)
	}
	if got := basic.sets; len(got) != 1 || got[0] != "world" {
		t.Fatalf("sets = %v", got)
	}
	if err := manager.Write(ClipboardData{Items: []ClipboardItem{{
		MIME: "text/html",
		Data: []byte("<b>x</b>"),
	}}}); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("HTML write error = %v", err)
	}
	if err := manager.WriteFiles(filepath.Join(t.TempDir(), "a.txt")); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("file write error = %v", err)
	}
	if err := manager.Clear(); err != nil {
		t.Fatal(err)
	}
	if got := basic.sets; len(got) != 2 || got[1] != "" {
		t.Fatalf("clear sets = %v", got)
	}
}

func TestClipboardManagerUIThreadOrdering(t *testing.T) {
	rich := &fakeRichClipboard{}
	manager := NewClipboardManager(&fakeClipboardBackend{supported: true, uiThread: false, rich: rich})
	if _, err := manager.Read("bad\x00mime"); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("Read error = %v", err)
	}
	if err := manager.Write(ClipboardData{Items: []ClipboardItem{
		{MIME: "text/plain", Data: []byte("a")},
		{MIME: "text/plain", Data: []byte("b")},
	}}); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("Write error = %v", err)
	}
	if err := manager.Clear(); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("Clear error = %v", err)
	}
	if len(rich.writes) != 0 || rich.clearCount != 0 {
		t.Fatalf("off-thread calls reached backend: writes=%v clears=%d", rich.writes, rich.clearCount)
	}
}
