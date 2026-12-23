package view

import "time"

// FrameTelemetry describes one retained UI frame. Durations are measured on
// the UI thread; renderer phases can be filled by platform implementations.
type FrameTelemetry struct {
	StateCommit time.Duration
	Measure     time.Duration
	Layout      time.Duration
	Record      time.Duration
	Assemble    time.Duration
	Replay      time.Duration
	Total       time.Duration
	Deadline    time.Duration

	LayoutCount           int
	LayoutAnimationFrames int
	CompositionCount      int
	RecordedNodes         int
	ReusedNodes           int
	SceneNodes            int
	SceneCommands         int
	DamageArea            float32
	DamageRatio           float32
	FullRedraw            bool
	FullRedrawReason      string
	Jank                  bool
}

func (t FrameTelemetry) Clone() FrameTelemetry { return t }
