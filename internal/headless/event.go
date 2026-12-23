package headless

import (
	"time"

	"github.com/chuccp/go-view/view"
)

type EventType uint8

const (
	EventMouseMove EventType = iota
	EventMouseLeave
	EventMouseDown
	EventMouseUp
	EventMouseWheel
	EventKeyDown
	EventKeyUp
	EventTextInput
	EventComposition
	EventDragEnter
	EventDragOver
	EventDragLeave
	EventDrop
	EventResize
	EventSettle
	EventWait
)

// Event is one entry in the headless interaction queue. Fields are interpreted
// according to Type.
type Event struct {
	Type EventType

	X, Y           float32
	DeltaX, DeltaY float32
	Button         view.MouseButton

	Key              view.KeyCode
	Rune             rune
	Shift, Ctrl, Alt bool
	Text             string
	Cursor           int

	Paths  []string
	Width  int
	Height int

	Duration time.Duration
}

// Config controls a headless run before Window creation.
type Config struct {
	// Settle pumps delayed work for this duration when the request queue is
	// drained. In live mode it runs after Close.
	Settle time.Duration
	// Density scales virtual windows and their offscreen pixels.
	Density float32
	// FallbackFonts are preferred system font files for glyphs missing from
	// the built-in Go fonts.
	FallbackFonts []string
	// Live carries events and captures posted while Run is active.
	Live *Live
	// LiveMode keeps Run alive until Live is closed.
	LiveMode bool
}

// Configure sets headless-only behavior before Run.
func (b *Backend) Configure(config Config) {
	if b == nil {
		return
	}
	density := config.Density
	if density <= 0 {
		density = 1
	}
	b.mu.Lock()
	b.settleWait = config.Settle
	b.density = density
	b.fallbackFonts = append([]string(nil), config.FallbackFonts...)
	b.live = config.Live
	b.liveMode = config.LiveMode
	b.mu.Unlock()
}

// Session applies the queued event script on the Run caller's goroutine.
