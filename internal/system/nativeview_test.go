package system

import "testing"

func TestNativeViewRevision(t *testing.T) {
	tests := []struct {
		name  string
		props map[string]any
		want  uint64
	}{
		{"nil", nil, 0},
		{"missing", map[string]any{}, 0},
		{"uint64", map[string]any{"_revision": uint64(7)}, 7},
		{"uint", map[string]any{"_revision": uint(8)}, 8},
		{"int", map[string]any{"_revision": 9}, 9},
		{"negative int", map[string]any{"_revision": -1}, 0},
		{"int64", map[string]any{"_revision": int64(10)}, 10},
		{"float64", map[string]any{"_revision": float64(11)}, 11},
		{"other type", map[string]any{"_revision": "12"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NativeViewRevision(tt.props); got != tt.want {
				t.Fatalf("NativeViewRevision(%v) = %d, want %d", tt.props, got, tt.want)
			}
		})
	}
}
