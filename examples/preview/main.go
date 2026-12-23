package main

import (
	"context"
	"flag"
	"image"
	"image/jpeg"
	"log"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/chuccp/go-view/preview"
	"github.com/chuccp/go-view/view"
)

func main() {
	dir := flag.String("res", "res", "resource directory containing layout/ and values/")
	layout := flag.String("layout", "main", "layout name")
	output := flag.String("out", "preview.jpg", "output JPEG path")
	width := flag.Int("width", 800, "preview width in DIPs")
	height := flag.Int("height", 600, "preview height in DIPs")
	maxDimension := flag.Int("max", 1200, "maximum output edge in pixels")
	dark := flag.Bool("dark", false, "render with the dark theme")
	once := flag.Bool("once", false, "render once and exit")
	flag.Parse()

	options := preview.Options{
		Dir:          *dir,
		Layout:       *layout,
		Width:        *width,
		Height:       *height,
		MaxDimension: *maxDimension,
	}
	if *dark {
		options.Theme = view.DarkTheme()
	}
	write := func(frame *image.RGBA, err error) error {
		if err != nil {
			log.Printf("preview: %v", err)
			return nil
		}
		if err := writeJPEG(*output, frame); err != nil {
			return err
		}
		log.Printf("preview: %s %dx%d", *output, frame.Bounds().Dx(), frame.Bounds().Dy())
		return nil
	}
	if *once {
		frame, err := preview.Render(options)
		if err := write(frame, err); err != nil {
			log.Fatal(err)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := preview.Watch(ctx, options, write); err != nil {
		log.Fatal(err)
	}
}

func writeJPEG(path string, frame *image.RGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp := path + ".tmp"
	file, err := os.Create(temp)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(file, frame, &jpeg.Options{Quality: 82}); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
