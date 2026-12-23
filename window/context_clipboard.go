package window

import (
	publicsystem "github.com/chuccp/go-view/system"
	"github.com/chuccp/go-view/view"
)

type windowViewClipboard struct {
	adapter publicsystem.ClipboardAdapter
}

// Clipboard returns the multi-format window clipboard used by view widgets.
// Applications should load adapters directly with GetAdapter; this narrow
// bridge exists so EditText and RichTextEditor work automatically.
func (c *Context) Clipboard() view.Clipboard {
	if c == nil || c.core == nil || c.core.appHost == nil {
		return nil
	}
	adapter, ok := c.GetAdapter[publicsystem.ClipboardAdapter]()
	if !ok || adapter == nil {
		return nil
	}
	return windowViewClipboard{adapter: adapter}
}

func (c windowViewClipboard) Supported() bool { return c.adapter.Supported() }

func (c windowViewClipboard) Read(formats ...string) (view.ClipboardData, error) {
	data, err := c.adapter.Read(formats...)
	if err != nil {
		return view.ClipboardData{}, err
	}
	return toViewClipboardData(data), nil
}

func (c windowViewClipboard) Write(data view.ClipboardData) error {
	return c.adapter.Write(toSystemClipboardData(data))
}

func (c windowViewClipboard) ReadText() (string, error) { return c.adapter.ReadText() }

func (c windowViewClipboard) WriteText(text string) error { return c.adapter.WriteText(text) }

func (c windowViewClipboard) ReadFiles() ([]string, error) {
	files, err := c.adapter.ReadFiles()
	if err != nil {
		return nil, err
	}
	return append([]string(nil), files...), nil
}

func (c windowViewClipboard) WriteFiles(paths ...string) error {
	return c.adapter.WriteFiles(paths...)
}

func (c windowViewClipboard) Clear() error { return c.adapter.Clear() }

func toViewClipboardData(data publicsystem.ClipboardData) view.ClipboardData {
	out := view.ClipboardData{
		Items: make([]view.ClipboardItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		out.Items = append(out.Items, view.ClipboardItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
	}
	return out
}

func toSystemClipboardData(data view.ClipboardData) publicsystem.ClipboardData {
	out := publicsystem.ClipboardData{
		Items: make([]publicsystem.ClipboardItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		out.Items = append(out.Items, publicsystem.ClipboardItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
	}
	return out
}
