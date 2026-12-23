package system

import "time"

// MediaExtractionOptions configures native media asset extraction.
type MediaExtractionOptions struct {
	OutputDir        string
	Duration         time.Duration
	MaxKeyframeWidth int
	ExtractAudio     bool
	ExtractKeyframes bool
}

// MediaKeyframe describes one encoded video keyframe.
type MediaKeyframe struct {
	Path      string
	Timestamp time.Duration
	Source    string
}

// MediaExtractionResult is the output of audio and keyframe extraction.
type MediaExtractionResult struct {
	AudioPath  string
	Keyframes  []MediaKeyframe
	SampleRate int
	Channels   int
}

// MediaExtractionProgress reports one extraction stage and its position in the
// source media.
type MediaExtractionProgress func(
	stage string,
	current, total int,
	position, duration time.Duration,
)

// MediaFrameExtractionOptions configures decoding frames at explicit source
// timestamps.
type MediaFrameExtractionOptions struct {
	OutputDir  string
	MaxWidth   int
	FilePrefix string
}

// MediaFrameProgress reports completed explicit-timestamp frame extraction.
type MediaFrameProgress func(completed, total int, position time.Duration)

// MediaFrame is one frame decoded at a requested source timestamp.
type MediaFrame struct {
	Path      string
	Timestamp time.Duration
}
