package media

import (
	"context"
	"sort"
	"time"
)

type AdaptiveFrameOptions struct {
	Start          time.Duration
	Duration       time.Duration
	MaxWidth       int
	SampleInterval time.Duration
	MaxGap         time.Duration
	FilePrefix     string
}

// BuildAdaptiveFrameTimestamps fills long encoded-keyframe gaps with decoded
// analysis timestamps. Encoded keyframe timestamps themselves are not repeated.
func BuildAdaptiveFrameTimestamps(
	encoded []time.Duration,
	options AdaptiveFrameOptions,
) []time.Duration {
	sample := options.SampleInterval
	if sample <= 0 {
		sample = time.Second
	}
	maxGap := options.MaxGap
	if maxGap <= 0 {
		maxGap = 2 * time.Second
	}
	if maxGap < sample {
		maxGap = sample
	}
	rangeStart := max(options.Start, 0)
	rangeEnd := rangeStart + options.Duration
	if options.Duration <= 0 && len(encoded) > 0 {
		rangeEnd = encoded[len(encoded)-1]
	}
	if rangeEnd < rangeStart {
		rangeEnd = rangeStart
	}
	anchors := make([]time.Duration, 0, len(encoded)+2)
	for _, timestamp := range encoded {
		if timestamp < rangeStart || timestamp > rangeEnd {
			continue
		}
		anchors = append(anchors, timestamp)
	}
	sort.Slice(anchors, func(i, j int) bool { return anchors[i] < anchors[j] })
	anchors = uniqueDurations(anchors)
	if rangeEnd > rangeStart && (len(anchors) == 0 || anchors[0] > rangeStart) {
		anchors = append([]time.Duration{rangeStart}, anchors...)
	}
	if rangeEnd > rangeStart && (len(anchors) == 0 || anchors[len(anchors)-1] < rangeEnd) {
		anchors = append(anchors, rangeEnd)
	}
	known := make(map[time.Duration]struct{}, len(anchors))
	for _, timestamp := range anchors {
		known[timestamp] = struct{}{}
	}
	var out []time.Duration
	for index := 1; index < len(anchors); index++ {
		left, right := anchors[index-1], anchors[index]
		if right-left <= maxGap {
			continue
		}
		for timestamp := left + sample; timestamp < right-sample/2; timestamp += sample {
			if _, exists := known[timestamp]; exists {
				continue
			}
			out = append(out, timestamp)
		}
	}
	return uniqueDurations(out)
}

func ExtractAdaptiveFrames(
	ctx context.Context,
	source, outputDir string,
	encoded []ExtractedKeyframe,
	options AdaptiveFrameOptions,
	progress FrameExtractionProgress,
) ([]ExtractedFrame, error) {
	encodedTimes := make([]time.Duration, 0, len(encoded))
	for _, frame := range encoded {
		encodedTimes = append(encodedTimes, frame.Timestamp)
	}
	timestamps := BuildAdaptiveFrameTimestamps(encodedTimes, options)
	if len(timestamps) == 0 {
		return nil, nil
	}
	frames, err := ExtractFramesAt(
		ctx,
		source,
		outputDir,
		timestamps,
		FrameExtractionOptions{
			MaxWidth:   options.MaxWidth,
			FilePrefix: firstNonEmpty(options.FilePrefix, "analysis"),
		},
		progress,
	)
	if err != nil {
		return nil, err
	}
	for index := range frames {
		frames[index].Source = "adaptive-sample"
	}
	return frames, nil
}

func uniqueDurations(values []time.Duration) []time.Duration {
	if len(values) == 0 {
		return nil
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	out := values[:0]
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
