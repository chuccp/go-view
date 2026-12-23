// Package media provides native video and audio players backed by the
// platform media stack.
package media

import "time"

// PlaybackState describes the current native transport state.
type PlaybackState uint8

const (
	PlaybackUnknown PlaybackState = iota
	PlaybackStopped
	PlaybackPaused
	PlaybackPlaying
	PlaybackBuffering
	PlaybackEnded
)

// PlaybackStatus is a snapshot of the player's current state.
type PlaybackStatus struct {
	Position time.Duration
	Duration time.Duration
	State    PlaybackState
	Rate     float32
	Width    int
	Height   int
}

// AspectMode controls how video fills its SurfaceView.
type AspectMode uint8

const (
	AspectFit AspectMode = iota
	AspectFill
	AspectStretch
)
