//go:build windows && (amd64 || arm64)

package win32

import (
	"path/filepath"
	"testing"
	"time"
)

func TestMFMediaLocalPathFromFileURL(t *testing.T) {
	got := mfLocalMediaPath("file:///C:/Users/ada/%E6%AC%A2%E8%BF%8E.mp4")
	want := filepath.FromSlash("C:/Users/ada/欢迎.mp4")
	if got != want {
		t.Fatalf("local media path = %q, want %q", got, want)
	}
}

func TestMFMediaLocalPathLeavesRemoteURLAlone(t *testing.T) {
	if got := mfLocalMediaPath("https://example.com/video.mp4"); got != "" {
		t.Fatalf("remote URL path = %q", got)
	}
	if got := mfLocalMediaPath("file://server/share/video.mp4"); got != "" {
		t.Fatalf("network share path = %q", got)
	}
}

func TestMFMediaDurationUnits(t *testing.T) {
	if got, want := mfDurationFromTicks(30_000_000), 3*time.Second; got != want {
		t.Fatalf("duration = %v, want %v", got, want)
	}
}
