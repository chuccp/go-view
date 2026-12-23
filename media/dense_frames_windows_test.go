//go:build windows

package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExtractFramesAtNativeBackend(t *testing.T) {
	source := os.Getenv("GO_VIEW_TEST_VIDEO")
	if source == "" {
		t.Skip("set GO_VIEW_TEST_VIDEO to run native frame extraction")
	}
	output := t.TempDir()
	var progress []int
	frames, err := ExtractFramesAt(
		context.Background(),
		source,
		output,
		[]time.Duration{43 * time.Minute, 43*time.Minute + 500*time.Millisecond, 43*time.Minute + time.Second},
		FrameExtractionOptions{MaxWidth: 320, FilePrefix: "dense-test"},
		func(completed, total int, _ time.Duration) {
			progress = append(progress, completed)
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 3 || len(progress) != 3 || progress[2] != 3 {
		t.Fatalf("frames=%d progress=%v", len(frames), progress)
	}
	for _, frame := range frames {
		if filepath.Ext(frame.Path) != ".jpg" {
			t.Fatalf("frame path = %q", frame.Path)
		}
		if info, err := os.Stat(frame.Path); err != nil || info.Size() == 0 {
			t.Fatalf("frame file = %v, err=%v", info, err)
		}
	}
}
