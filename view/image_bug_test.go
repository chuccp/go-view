package view

import "testing"

func TestImageDimensionsRejectIntegerOverflow(t *testing.T) {
	maximumInt := int(^uint(0) >> 1)
	if image := NewImage(maximumInt, 2); image == nil || image.Width != 0 || image.Height != 0 {
		t.Fatalf("overflowing NewImage = %+v, want empty image", image)
	}
	if image := NewImageFromRGBA(maximumInt, 2, nil); image != nil {
		t.Fatalf("overflowing NewImageFromRGBA = %+v, want nil", image)
	}
}
