package system

// Clipboard is optionally implemented by a Backend that can access the system
// text clipboard.
type Clipboard interface {
	GetClipboardText() (string, bool)
	SetClipboardText(text string) bool
}

// ClipboardItem is one MIME representation of clipboard data.
type ClipboardItem struct {
	MIME string
	Data []byte
}

// ClipboardData contains MIME representations and file paths.
type ClipboardData struct {
	Items []ClipboardItem
	Files []string
}

// RichClipboardBackend reads and writes multi-format clipboard data.
type RichClipboardBackend interface {
	ReadClipboard(formats []string) (ClipboardData, error)
	WriteClipboard(data ClipboardData) error
	ClearClipboard() error
}
