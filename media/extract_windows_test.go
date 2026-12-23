//go:build windows

package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExtractAssetsFromNativeBackend(t *testing.T) {
	source := os.Getenv("GO_VIEW_TEST_VIDEO")
	if source == "" {
		t.Skip("GO_VIEW_TEST_VIDEO is not set")
	}
	probe, err := ProbeFile(source)
	if err != nil {
		t.Skipf("probe sample: %v", err)
	}
	output := os.Getenv("GO_VIEW_TEST_OUTPUT")
	if output == "" {
		output = t.TempDir()
	} else if err := os.MkdirAll(output, 0o755); err != nil {
		t.Fatal(err)
	}
	timeout := 5 * time.Minute
	if value := os.Getenv("GO_VIEW_TEST_TIMEOUT"); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			timeout = parsed
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	result, err := ExtractAssets(ctx, source, output, ExtractionOptions{
		Duration:         probe.Format.Duration,
		MaxKeyframeWidth: 960,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.AudioPath == "" || result.SampleRate != 16000 || result.Channels != 1 {
		t.Fatalf("audio result = %+v", result)
	}
	if info, err := os.Stat(result.AudioPath); err != nil || info.Size() < 44 {
		t.Fatalf("audio file = %v, err=%v", info, err)
	}
	if len(result.Keyframes) == 0 {
		t.Fatal("no keyframes were extracted")
	}
	t.Logf("audio=%s keyframes=%d output=%s", result.AudioPath, len(result.Keyframes), output)
	for _, frame := range result.Keyframes {
		if filepath.Ext(frame.Path) != ".jpg" {
			t.Fatalf("keyframe path = %q", frame.Path)
		}
		if info, err := os.Stat(frame.Path); err != nil || info.Size() == 0 {
			t.Fatalf("keyframe file = %v, err=%v", info, err)
		}
	}
}

func TestExtractAssetsRunsAudioAndKeyframesIndependently(t *testing.T) {
	source := os.Getenv("GO_VIEW_TEST_VIDEO")
	if source == "" {
		t.Skip("GO_VIEW_TEST_VIDEO is not set")
	}
	probe, err := ProbeFile(source)
	if err != nil {
		t.Skipf("probe sample: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	audioDir := t.TempDir()
	audioResult, err := ExtractAssets(ctx, source, audioDir, ExtractionOptions{
		Duration:         probe.Format.Duration,
		ExtractAudio:     true,
		ExtractKeyframes: false,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if audioResult.AudioPath == "" || len(audioResult.Keyframes) != 0 {
		t.Fatalf("audio-only result = %+v", audioResult)
	}

	keyframeDir := t.TempDir()
	keyframeResult, err := ExtractAssets(ctx, source, keyframeDir, ExtractionOptions{
		Duration:         probe.Format.Duration,
		ExtractAudio:     false,
		ExtractKeyframes: true,
		MaxKeyframeWidth: 320,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if keyframeResult.AudioPath != "" || len(keyframeResult.Keyframes) == 0 {
		t.Fatalf("keyframe-only result = %+v", keyframeResult)
	}
}
