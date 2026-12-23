package imaging

import (
	"errors"
	"image"
	"image/color"
	"testing"
)

func TestPipelineChainsOperations(t *testing.T) {
	source := solid(100, 50, color.White)
	transformed, err := From(source).
		Crop(image.Rect(10, 5, 90, 45)).
		Cover(40, 40, color.Black).
		Map(func(current image.Image) (image.Image, error) {
			return Resize(current, current.Bounds().Dx()/2, current.Bounds().Dy()/2, FitStretch, nil), nil
		}).
		Build()
	if err != nil {
		t.Fatal(err)
	}
	if transformed.Bounds().Dx() != 20 || transformed.Bounds().Dy() != 20 {
		t.Fatalf("bounds = %v, want 20x20", transformed.Bounds())
	}
}

func TestPipelineRetainsFirstError(t *testing.T) {
	expected := errors.New("transform failed")
	called := false
	_, err := From(solid(10, 10, color.White)).
		Map(func(image.Image) (image.Image, error) { return nil, expected }).
		Map(func(current image.Image) (image.Image, error) {
			called = true
			return current, nil
		}).
		Build()
	if !errors.Is(err, expected) {
		t.Fatalf("error = %v, want %v", err, expected)
	}
	if called {
		t.Fatal("operation after an error was executed")
	}
}

func TestPipelineRejectsInvalidCrop(t *testing.T) {
	_, err := From(solid(10, 10, color.White)).
		Crop(image.Rect(20, 20, 30, 30)).
		Build()
	if err == nil {
		t.Fatal("expected crop error")
	}
}
