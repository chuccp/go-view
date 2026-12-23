package imaging

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	defaultTileWidth  = 320
	defaultTileHeight = 180
	defaultColumns    = 4
	defaultRows       = 4
	defaultGap        = 6
	defaultPadding    = 8
	defaultLabelSize  = 24
)

// Frame is one labeled image that can be placed on a contact sheet.
type Frame struct {
	Image     image.Image
	Timestamp time.Duration
	Label     string
}

// SheetOptions controls contact-sheet rendering.
type SheetOptions struct {
	TileWidth       int
	TileHeight      int
	Columns         int
	Rows            int
	Gap             int
	Padding         int
	LabelHeight     int
	Fit             FitMode
	Background      color.Color
	LabelBackground color.Color
	LabelColor      color.Color
}

// DefaultSheetOptions returns a 4 by 4 contact sheet with 320 by 180 tiles.
// The tile size excludes the timestamp strip.
func DefaultSheetOptions() SheetOptions {
	return SheetOptions{
		TileWidth:       defaultTileWidth,
		TileHeight:      defaultTileHeight,
		Columns:         defaultColumns,
		Rows:            defaultRows,
		Gap:             defaultGap,
		Padding:         defaultPadding,
		LabelHeight:     defaultLabelSize,
		Fit:             FitCover,
		Background:      color.RGBA{R: 13, G: 16, B: 21, A: 255},
		LabelBackground: color.RGBA{R: 0, G: 0, B: 0, A: 214},
		LabelColor:      color.RGBA{R: 242, G: 245, B: 248, A: 255},
	}
}

// Tile records where a frame was placed and the source timestamp associated
// with it. Row and Column are one-based; FrameIndex is the index in the input
// slice.
type Tile struct {
	FrameIndex int
	Timestamp  time.Duration
	Row        int
	Column     int
}

// Sheet is one rendered contact sheet.
type Sheet struct {
	Index int
	Image *image.RGBA
	Tiles []Tile
	Start time.Duration
	End   time.Duration
}

// BuildSheets splits frames into page-sized batches and renders each batch.
func BuildSheets(frames []Frame, options SheetOptions) ([]*Sheet, error) {
	options, err := normalizeSheetOptions(options)
	if err != nil {
		return nil, err
	}
	if len(frames) == 0 {
		return nil, errors.New("imaging: no frames")
	}
	capacity := options.Columns * options.Rows
	sheets := make([]*Sheet, 0, (len(frames)+capacity-1)/capacity)
	for start := 0; start < len(frames); start += capacity {
		end := min(start+capacity, len(frames))
		sheet, err := BuildSheet(frames[start:end], options)
		if err != nil {
			return nil, fmt.Errorf("imaging: build sheet %d: %w", len(sheets)+1, err)
		}
		sheet.Index = len(sheets) + 1
		for index := range sheet.Tiles {
			sheet.Tiles[index].FrameIndex += start
		}
		sheets = append(sheets, sheet)
	}
	return sheets, nil
}

// BuildSheet renders one page. The frame count must not exceed Columns*Rows.
func BuildSheet(frames []Frame, options SheetOptions) (*Sheet, error) {
	options, err := normalizeSheetOptions(options)
	if err != nil {
		return nil, err
	}
	if len(frames) == 0 {
		return nil, errors.New("imaging: no frames")
	}
	capacity := options.Columns * options.Rows
	if len(frames) > capacity {
		return nil, fmt.Errorf("imaging: %d frames exceed sheet capacity %d", len(frames), capacity)
	}
	for index, frame := range frames {
		if frame.Image == nil {
			return nil, fmt.Errorf("imaging: frame %d has no image", index)
		}
	}

	usedRows := (len(frames) + options.Columns - 1) / options.Columns
	width := options.Padding*2 + options.Columns*options.TileWidth + (options.Columns-1)*options.Gap
	height := options.Padding*2 + usedRows*(options.TileHeight+options.LabelHeight) + (usedRows-1)*options.Gap
	if err := validateImageSize(width, height); err != nil {
		return nil, err
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	fillImage(dst, options.Background)

	face, err := newLabelFace()
	if err != nil {
		return nil, err
	}
	defer face.Close()

	sheet := &Sheet{
		Image: dst,
		Tiles: make([]Tile, 0, len(frames)),
	}
	for index, frame := range frames {
		row := index / options.Columns
		column := index % options.Columns
		left := options.Padding + column*(options.TileWidth+options.Gap)
		top := options.Padding + row*(options.TileHeight+options.LabelHeight+options.Gap)
		imageRect := image.Rect(left, top, left+options.TileWidth, top+options.TileHeight)
		labelRect := image.Rect(left, imageRect.Max.Y, imageRect.Max.X, imageRect.Max.Y+options.LabelHeight)
		Draw(dst, imageRect, frame.Image, options.Fit)
		draw.Draw(dst, labelRect, &image.Uniform{C: options.LabelBackground}, image.Point{}, draw.Over)
		label := frame.Label
		if label == "" {
			label = formatDuration(frame.Timestamp)
		}
		drawLabel(dst, labelRect, label, face, options.LabelColor)
		sheet.Tiles = append(sheet.Tiles, Tile{
			FrameIndex: index,
			Timestamp:  frame.Timestamp,
			Row:        row + 1,
			Column:     column + 1,
		})
		if index == 0 || frame.Timestamp < sheet.Start {
			sheet.Start = frame.Timestamp
		}
		if index == 0 || frame.Timestamp > sheet.End {
			sheet.End = frame.Timestamp
		}
	}
	return sheet, nil
}

func normalizeSheetOptions(options SheetOptions) (SheetOptions, error) {
	defaults := DefaultSheetOptions()
	if options.TileWidth <= 0 {
		options.TileWidth = defaults.TileWidth
	}
	if options.TileHeight <= 0 {
		options.TileHeight = defaults.TileHeight
	}
	if options.Columns <= 0 {
		options.Columns = defaults.Columns
	}
	if options.Rows <= 0 {
		options.Rows = defaults.Rows
	}
	if options.Gap < 0 {
		options.Gap = defaults.Gap
	}
	if options.Padding < 0 {
		options.Padding = defaults.Padding
	}
	if options.LabelHeight < 0 {
		options.LabelHeight = defaults.LabelHeight
	}
	if options.Background == nil {
		options.Background = defaults.Background
	}
	if options.LabelBackground == nil {
		options.LabelBackground = defaults.LabelBackground
	}
	if options.LabelColor == nil {
		options.LabelColor = defaults.LabelColor
	}
	if options.TileWidth <= 0 || options.TileHeight <= 0 {
		return options, errors.New("imaging: tile size must be positive")
	}
	if options.Columns <= 0 || options.Rows <= 0 {
		return options, errors.New("imaging: columns and rows must be positive")
	}
	return options, nil
}

func newLabelFace() (font.Face, error) {
	parsed, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(parsed, &opentype.FaceOptions{
		Size:    11,
		DPI:     72,
		Hinting: font.HintingFull,
	})
}

func drawLabel(dst draw.Image, bounds image.Rectangle, label string, face font.Face, textColor color.Color) {
	if dst == nil || bounds.Empty() || face == nil {
		return
	}
	maximum := bounds.Dx() - 12
	display := make([]rune, 0, len(label))
	for _, r := range label {
		candidate := string(append(display, r))
		if font.MeasureString(face, candidate).Ceil() > maximum {
			break
		}
		display = append(display, r)
	}
	if len(display) == 0 {
		return
	}
	drawer := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(textColor),
		Face: face,
		Dot: fixed.P(
			bounds.Min.X+6,
			bounds.Min.Y+(bounds.Dy()+face.Metrics().Ascent.Ceil()-face.Metrics().Descent.Ceil())/2,
		),
	}
	drawer.DrawString(string(display))
}

func formatDuration(value time.Duration) string {
	if value < 0 {
		value = 0
	}
	total := value.Milliseconds()
	hours := total / 3_600_000
	minutes := (total % 3_600_000) / 60_000
	seconds := (total % 60_000) / 1_000
	millis := total % 1_000
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d.%03d", hours, minutes, seconds, millis)
	}
	return fmt.Sprintf("%02d:%02d.%03d", minutes, seconds, millis)
}

func validateImageSize(width, height int) error {
	if width <= 0 || height <= 0 || width > 32_768 || height > 32_768 {
		return fmt.Errorf("imaging: invalid image size %dx%d", width, height)
	}
	return nil
}
