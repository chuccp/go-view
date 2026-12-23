package system

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	internalsystem "github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/util"
)

// ClipboardItem is one MIME representation of clipboard data.
type ClipboardItem struct {
	MIME string
	Data []byte
}

// ClipboardData contains MIME representations and files.
type ClipboardData struct {
	Items []ClipboardItem
	Files []string
}

// ClipboardAdapter is the multi-format clipboard adapter.
type ClipboardAdapter interface {
	Supported() bool
	Read(formats ...string) (ClipboardData, error)
	Write(data ClipboardData) error
	ReadText() (string, error)
	WriteText(text string) error
	ReadFiles() ([]string, error)
	WriteFiles(paths ...string) error
	Clear() error
}

// RichClipboardBackend reads and writes multi-format clipboard data.
type RichClipboardBackend interface {
	ReadClipboard(formats []string) (ClipboardData, error)
	WriteClipboard(data ClipboardData) error
	ClearClipboard() error
}

// BasicClipboardBackend reads and writes plain text.
type BasicClipboardBackend interface {
	GetClipboardText() (string, bool)
	SetClipboardText(text string) bool
}

// ClipboardBackend is the platform contract consumed by ClipboardManager.
type ClipboardBackend interface {
	Supported() bool
	IsUIThread() bool
	RichClipboard() RichClipboardBackend
	BasicClipboard() BasicClipboardBackend
}

var _ ClipboardAdapter = (*ClipboardManager)(nil)

// ClipboardManager implements multi-format clipboard access.
type ClipboardManager struct {
	backend ClipboardBackend
}

// NewClipboardManager creates a clipboard manager backed by backend. A nil
// backend yields an unsupported manager.
func NewClipboardManager(backend ClipboardBackend) *ClipboardManager {
	return &ClipboardManager{backend: backend}
}

// Supported reports whether the backend has a clipboard implementation.
func (c *ClipboardManager) Supported() bool {
	return c != nil && c.backend != nil && c.backend.Supported()
}

// Read reads requested MIME formats. With no formats, all available known
// formats are returned.
func (c *ClipboardManager) Read(formats ...string) (ClipboardData, error) {
	if err := c.requireUIThread(); err != nil {
		return ClipboardData{}, err
	}
	normalized := make([]string, 0, len(formats))
	for _, format := range formats {
		format = strings.TrimSpace(format)
		if util.IsBlank(format) || util.HasControl(format) {
			return ClipboardData{}, errors.New("goview: invalid clipboard MIME type")
		}
		normalized = append(normalized, format)
	}
	if backend := c.backend.RichClipboard(); backend != nil {
		data, err := backend.ReadClipboard(normalized)
		if err != nil {
			return ClipboardData{}, err
		}
		return data, nil
	}
	if basic := c.backend.BasicClipboard(); basic != nil &&
		(len(normalized) == 0 || util.Contains(normalized, "text/plain")) {
		text, ok := basic.GetClipboardText()
		if !ok {
			return ClipboardData{}, nil
		}
		return ClipboardData{Items: []ClipboardItem{{
			MIME: "text/plain",
			Data: []byte(text),
		}}}, nil
	}
	return ClipboardData{}, internalsystem.ErrAdapterUnsupported
}

// Write replaces the clipboard with the provided representations and files.
func (c *ClipboardManager) Write(data ClipboardData) error {
	if err := c.requireUIThread(); err != nil {
		return err
	}
	normalized, err := normalizeClipboardData(data)
	if err != nil {
		return err
	}
	if backend := c.backend.RichClipboard(); backend != nil {
		return backend.WriteClipboard(normalized)
	}
	basic := c.backend.BasicClipboard()
	if basic == nil || len(normalized.Files) > 0 || len(normalized.Items) != 1 ||
		normalized.Items[0].MIME != "text/plain" {
		return internalsystem.ErrAdapterUnsupported
	}
	if !basic.SetClipboardText(string(normalized.Items[0].Data)) {
		return errors.New("goview: clipboard write failed")
	}
	return nil
}

// ReadText reads text/plain.
func (c *ClipboardManager) ReadText() (string, error) {
	data, err := c.Read("text/plain")
	if err != nil {
		return "", err
	}
	for _, item := range data.Items {
		if item.MIME == "text/plain" {
			return string(item.Data), nil
		}
	}
	return "", nil
}

// WriteText replaces the clipboard with text/plain.
func (c *ClipboardManager) WriteText(text string) error {
	return c.Write(ClipboardData{Items: []ClipboardItem{{
		MIME: "text/plain",
		Data: []byte(text),
	}}})
}

// ReadFiles reads the clipboard file list.
func (c *ClipboardManager) ReadFiles() ([]string, error) {
	data, err := c.Read("text/uri-list")
	if err != nil {
		return nil, err
	}
	return append([]string(nil), data.Files...), nil
}

// WriteFiles replaces the clipboard with file paths.
func (c *ClipboardManager) WriteFiles(paths ...string) error {
	return c.Write(ClipboardData{Files: paths})
}

// Clear empties the clipboard.
func (c *ClipboardManager) Clear() error {
	if err := c.requireUIThread(); err != nil {
		return err
	}
	if backend := c.backend.RichClipboard(); backend != nil {
		return backend.ClearClipboard()
	}
	if basic := c.backend.BasicClipboard(); basic != nil {
		if basic.SetClipboardText("") {
			return nil
		}
	}
	return internalsystem.ErrAdapterUnsupported
}

func (c *ClipboardManager) requireUIThread() error {
	if c == nil || c.backend == nil {
		return internalsystem.ErrAdapterUnsupported
	}
	if !c.backend.IsUIThread() {
		return internalsystem.ErrAdapterUIThread
	}
	return nil
}

func normalizeClipboardData(data ClipboardData) (ClipboardData, error) {
	out := ClipboardData{
		Items: make([]ClipboardItem, 0, len(data.Items)),
		Files: make([]string, 0, len(data.Files)),
	}
	seen := make(map[string]bool)
	for _, item := range data.Items {
		mime := strings.TrimSpace(item.MIME)
		if util.IsBlank(mime) || util.HasControl(mime) {
			return ClipboardData{}, errors.New("goview: invalid clipboard MIME type")
		}
		if seen[mime] {
			return ClipboardData{}, fmt.Errorf("goview: duplicate clipboard MIME type %q", mime)
		}
		seen[mime] = true
		out.Items = append(out.Items, ClipboardItem{
			MIME: mime,
			Data: append([]byte(nil), item.Data...),
		})
	}
	for _, path := range data.Files {
		path = strings.TrimSpace(path)
		if util.IsBlank(path) || !filepath.IsAbs(path) || util.HasControl(path) {
			return ClipboardData{}, errors.New("goview: clipboard file paths must be absolute")
		}
		out.Files = append(out.Files, filepath.Clean(path))
	}
	return out, nil
}
