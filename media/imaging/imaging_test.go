package imaging

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBuildSheetLayoutAndTileMapping(t *testing.T) {
	frames := []Frame{
		{Image: solid(20, 10, color.RGBA{R: 255, A: 255}), Timestamp: 1500 * time.Millisecond},
		{Image: solid(10, 20, color.RGBA{G: 255, A: 255}), Timestamp: 2500 * time.Millisecond},
		{Image: solid(12, 12, color.RGBA{B: 255, A: 255}), Timestamp: 3500 * time.Millisecond},
	}
	options := SheetOptions{
		TileWidth:   40,
		TileHeight:  30,
		Columns:     2,
		Rows:        2,
		Gap:         2,
		Padding:     3,
		LabelHeight: 8,
	}
	sheet, err := BuildSheet(frames, options)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := sheet.Image.Bounds().Dx(), 88; got != want {
		t.Fatalf("width = %d, want %d", got, want)
	}
	if got, want := sheet.Image.Bounds().Dy(), 84; got != want {
		t.Fatalf("height = %d, want %d", got, want)
	}
	if len(sheet.Tiles) != 3 {
		t.Fatalf("tiles = %d, want 3", len(sheet.Tiles))
	}
	last := sheet.Tiles[2]
	if last.FrameIndex != 2 || last.Row != 2 || last.Column != 1 {
		t.Fatalf("last tile = %+v", last)
	}
	if sheet.Start != 1500*time.Millisecond || sheet.End != 3500*time.Millisecond {
		t.Fatalf("sheet range = %s..%s", sheet.Start, sheet.End)
	}
}

func TestBuildSheetsPaginatesAndPreservesGlobalIndexes(t *testing.T) {
	frames := make([]Frame, 5)
	for index := range frames {
		frames[index] = Frame{
			Image:     solid(8, 8, color.White),
			Timestamp: time.Duration(index) * time.Second,
		}
	}
	sheets, err := BuildSheets(frames, SheetOptions{
		TileWidth: 20, TileHeight: 10, Columns: 2, Rows: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 2 {
		t.Fatalf("sheets = %d, want 2", len(sheets))
	}
	if got := sheets[1].Tiles[0].FrameIndex; got != 4 {
		t.Fatalf("second page first frame index = %d, want 4", got)
	}
}

func TestResizeCoverAndJPEG(t *testing.T) {
	src := solid(100, 50, color.RGBA{R: 200, G: 100, A: 255})
	rendered := Resize(src, 40, 40, FitCover, color.Black)
	if rendered == nil || rendered.Bounds().Dx() != 40 || rendered.Bounds().Dy() != 40 {
		t.Fatalf("cover resize = %v", rendered)
	}
	path := filepath.Join(t.TempDir(), "sheet.jpg")
	if err := SaveJPEG(path, rendered, 80); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("JPEG is empty")
	}
	decoded, err := DecodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Empty() {
		t.Fatal("decoded JPEG is empty")
	}
}

func TestBuildSheetRejectsOverflow(t *testing.T) {
	_, err := BuildSheet([]Frame{
		{Image: solid(1, 1, color.White)},
		{Image: solid(1, 1, color.White)},
	}, SheetOptions{Columns: 1, Rows: 1})
	if err == nil {
		t.Fatal("expected capacity error")
	}
}

func solid(width, height int, value color.Color) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dst.Set(x, y, value)
		}
	}
	return dst
}
