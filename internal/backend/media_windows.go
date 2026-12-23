//go:build windows

package backend

import (
	"context"
	"time"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/win32"
)

// ExtractMediaAssets uses the native Windows media decoder.
func ExtractMediaAssets(
	ctx context.Context,
	source, outputDir string,
	options system.MediaExtractionOptions,
	progress system.MediaExtractionProgress,
) (*system.MediaExtractionResult, error) {
	return win32.ExtractMediaAssets(ctx, source, outputDir, options, progress)
}

// ExtractFramesAt decodes explicit source timestamps through Media Foundation.
func ExtractFramesAt(
	ctx context.Context,
	source string,
	timestamps []time.Duration,
	options system.MediaFrameExtractionOptions,
	progress system.MediaFrameProgress,
) ([]system.MediaFrame, error) {
	return win32.ExtractFramesAt(ctx, source, timestamps, options, progress)
}
