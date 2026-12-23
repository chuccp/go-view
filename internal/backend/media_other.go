//go:build !windows

package backend

import (
	"context"
	"errors"
	"time"

	"github.com/chuccp/go-view/internal/system"
)

// ExtractMediaAssets reports that native extraction is unavailable.
func ExtractMediaAssets(
	context.Context,
	string,
	string,
	system.MediaExtractionOptions,
	system.MediaExtractionProgress,
) (*system.MediaExtractionResult, error) {
	return nil, errors.New("goview: native media extraction is unavailable on this platform")
}

// ExtractFramesAt reports that native frame extraction is unavailable.
func ExtractFramesAt(
	context.Context,
	string,
	[]time.Duration,
	system.MediaFrameExtractionOptions,
	system.MediaFrameProgress,
) ([]system.MediaFrame, error) {
	return nil, errors.New("goview: native frame extraction is unavailable on this platform")
}
