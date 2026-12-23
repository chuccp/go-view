package media

import (
	"testing"
	"time"
)

func TestBuildAdaptiveFrameTimestampsFillsLongGaps(t *testing.T) {
	values := BuildAdaptiveFrameTimestamps(
		[]time.Duration{0, 5 * time.Second, 10 * time.Second},
		AdaptiveFrameOptions{
			Duration:       10 * time.Second,
			SampleInterval: time.Second,
			MaxGap:         2 * time.Second,
		},
	)
	if len(values) != 8 {
		t.Fatalf("timestamps = %v", values)
	}
	for index, expected := range []time.Duration{
		time.Second, 2 * time.Second, 3 * time.Second, 4 * time.Second,
		6 * time.Second, 7 * time.Second, 8 * time.Second, 9 * time.Second,
	} {
		if values[index] != expected {
			t.Fatalf("timestamps = %v, want %v", values, expected)
		}
	}
}

func TestBuildAdaptiveFrameTimestampsKeepsDenseGapsUntouched(t *testing.T) {
	values := BuildAdaptiveFrameTimestamps(
		[]time.Duration{0, time.Second, 2 * time.Second},
		AdaptiveFrameOptions{
			Duration:       2 * time.Second,
			SampleInterval: time.Second,
			MaxGap:         2 * time.Second,
		},
	)
	if len(values) != 0 {
		t.Fatalf("unexpected timestamps = %v", values)
	}
}

func TestBuildAdaptiveFrameTimestampsHonorsRangeStart(t *testing.T) {
	values := BuildAdaptiveFrameTimestamps(
		[]time.Duration{100 * time.Second, 105 * time.Second},
		AdaptiveFrameOptions{
			Start:          100 * time.Second,
			Duration:       5 * time.Second,
			SampleInterval: time.Second,
			MaxGap:         2 * time.Second,
		},
	)
	if len(values) != 4 ||
		values[0] != 101*time.Second ||
		values[3] != 104*time.Second {
		t.Fatalf("timestamps = %v", values)
	}
}
