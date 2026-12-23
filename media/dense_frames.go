package media

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/chuccp/go-view/internal/backend"
	"github.com/chuccp/go-view/internal/system"
)

// FrameExtractionOptions configures decoding frames at explicit timestamps.
// FilePrefix defaults to "frame".
type FrameExtractionOptions struct {
	MaxWidth   int
	FilePrefix string
}

// ExtractedFrame is one frame decoded at a requested source timestamp.
type ExtractedFrame struct {
	Path      string
	Timestamp time.Duration
	Source    string
}

// FrameExtractionProgress reports completed explicit-timestamp frame decoding.
type FrameExtractionProgress func(completed, total int, position time.Duration)

// ExtractFramesAt decodes source frames at the requested timestamps and writes
// JPEG files into outputDir. Duplicate timestamps are decoded once.
func ExtractFramesAt(
	ctx context.Context,
	source, outputDir string,
	timestamps []time.Duration,
	options FrameExtractionOptions,
	progress FrameExtractionProgress,
) ([]ExtractedFrame, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	timestamps = normalizeFrameTimestamps(timestamps)
	if len(timestamps) == 0 {
		return nil, errors.New("没有可提取的帧时间点")
	}
	prefix := options.FilePrefix
	frames, err := backend.ExtractFramesAt(
		ctx,
		source,
		timestamps,
		system.MediaFrameExtractionOptions{
			OutputDir:  outputDir,
			MaxWidth:   options.MaxWidth,
			FilePrefix: prefix,
		},
		system.MediaFrameProgress(progress),
	)
	if err != nil {
		return nil, err
	}
	out := make([]ExtractedFrame, 0, len(frames))
	for _, frame := range frames {
		out = append(out, ExtractedFrame{
			Path:      frame.Path,
			Timestamp: frame.Timestamp,
			Source:    "decoded-frame",
		})
	}
	return out, nil
}

func normalizeFrameTimestamps(values []time.Duration) []time.Duration {
	seen := make(map[time.Duration]struct{}, len(values))
	out := make([]time.Duration, 0, len(values))
	for _, value := range values {
		if value < 0 {
			value = 0
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
