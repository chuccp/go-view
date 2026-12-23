package media

import (
	"context"
	"time"

	"github.com/chuccp/go-view/internal/backend"
	"github.com/chuccp/go-view/internal/system"
)

// ExtractionOptions configures local audio and keyframe extraction.
type ExtractionOptions struct {
	Duration         time.Duration
	MaxKeyframeWidth int
	ExtractAudio     bool
	ExtractKeyframes bool
}

// ExtractedKeyframe describes one encoded video keyframe written as JPEG.
type ExtractedKeyframe struct {
	Path      string
	Timestamp time.Duration
	Source    string
}

// ExtractionResult contains generated local assets.
type ExtractionResult struct {
	AudioPath  string
	Keyframes  []ExtractedKeyframe
	SampleRate int
	Channels   int
}

// ExtractionProgress reports extraction stage progress together with the
// current position in the source video.
type ExtractionProgress func(
	stage string,
	current, total int,
	position, duration time.Duration,
)

// ExtractAssets decodes the source with the platform media backend, writes a
// 16 kHz mono WAV file and emits every encoded video keyframe as JPEG.
func ExtractAssets(
	ctx context.Context,
	source, outputDir string,
	options ExtractionOptions,
	progress ExtractionProgress,
) (*ExtractionResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	result, err := backend.ExtractMediaAssets(ctx, source, outputDir, system.MediaExtractionOptions{
		OutputDir:        outputDir,
		Duration:         options.Duration,
		MaxKeyframeWidth: options.MaxKeyframeWidth,
		ExtractAudio:     options.ExtractAudio,
		ExtractKeyframes: options.ExtractKeyframes,
	}, system.MediaExtractionProgress(progress))
	if err != nil {
		return nil, err
	}
	out := &ExtractionResult{
		AudioPath:  result.AudioPath,
		SampleRate: result.SampleRate,
		Channels:   result.Channels,
		Keyframes:  make([]ExtractedKeyframe, 0, len(result.Keyframes)),
	}
	for _, frame := range result.Keyframes {
		out.Keyframes = append(out.Keyframes, ExtractedKeyframe{
			Path:      frame.Path,
			Timestamp: frame.Timestamp,
			Source:    frame.Source,
		})
	}
	return out, nil
}
