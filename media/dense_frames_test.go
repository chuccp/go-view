package media

import (
	"testing"
	"time"
)

func TestNormalizeFrameTimestampsSortsAndDeduplicates(t *testing.T) {
	got := normalizeFrameTimestamps([]time.Duration{
		3 * time.Second,
		-1,
		time.Second,
		3 * time.Second,
		2 * time.Second,
	})
	want := []time.Duration{0, time.Second, 2 * time.Second, 3 * time.Second}
	if len(got) != len(want) {
		t.Fatalf("timestamps = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("timestamps = %v, want %v", got, want)
		}
	}
}
