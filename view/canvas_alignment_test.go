package view

import "testing"

func TestAlignedTextX(t *testing.T) {
	for _, test := range []struct {
		name  string
		align Align
		want  float32
	}{
		{name: "start", align: Start, want: 100},
		{name: "center", align: Center, want: 70},
		{name: "end", align: End, want: 40},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := AlignedTextX(100, 60, test.align); got != test.want {
				t.Fatalf("AlignedTextX = %v, want %v", got, test.want)
			}
		})
	}
}
