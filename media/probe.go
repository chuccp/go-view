package media

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	// ErrProbeUnsupported reports an unsupported or unrecognized media source.
	ErrProbeUnsupported = errors.New("goview: unsupported media format")
	// ErrProbeSource reports invalid or unavailable probe input.
	ErrProbeSource = errors.New("goview: invalid media probe source")
	// ErrProbeRangeUnsupported reports an HTTP source without byte range
	// support.
	ErrProbeRangeUnsupported = errors.New("goview: media probe URL does not support byte ranges")
)

const (
	maxProbeTableBytes = 64 << 20
	maxProbeTextBytes  = 4 << 20
)

// StreamType identifies the kind of media stream.
type StreamType string

const (
	StreamVideo    StreamType = "video"
	StreamAudio    StreamType = "audio"
	StreamSubtitle StreamType = "subtitle"
	StreamData     StreamType = "data"
)

// FormatInfo describes the probed container.
type FormatInfo struct {
	Name     string            `json:"name"`
	LongName string            `json:"long_name"`
	Duration time.Duration     `json:"duration"`
	Size     int64             `json:"size"`
	BitRate  int64             `json:"bit_rate"`
	Tags     map[string]string `json:"tags,omitempty"`
}

// StreamInfo describes one media stream.
type StreamInfo struct {
	Index      int               `json:"index"`
	Type       StreamType        `json:"type"`
	Codec      string            `json:"codec"`
	Duration   time.Duration     `json:"duration"`
	BitRate    int64             `json:"bit_rate"`
	Width      int               `json:"width,omitempty"`
	Height     int               `json:"height,omitempty"`
	FrameRate  float64           `json:"frame_rate,omitempty"`
	Rotation   int               `json:"rotation,omitempty"`
	SampleRate int               `json:"sample_rate,omitempty"`
	Channels   int               `json:"channels,omitempty"`
	Language   string            `json:"language,omitempty"`
	Tags       map[string]string `json:"tags,omitempty"`
}

// ProbeResult is a pre-playback media summary.
type ProbeResult struct {
	Format  FormatInfo   `json:"format"`
	Streams []StreamInfo `json:"streams"`
}

// ProbeFile inspects a local media file without creating a player or Window.
func ProbeFile(path string) (*ProbeResult, error) {
	if strings.TrimSpace(path) == "" {
		return nil, ErrProbeSource
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, ErrProbeSource
	}
	return probeReaderAt(file, info.Size())
}

// ProbeReaderAt inspects a seekable media source. size is the total byte
// length of the source.
func ProbeReaderAt(r io.ReaderAt, size int64) (*ProbeResult, error) {
	if r == nil || size <= 0 {
		return nil, ErrProbeSource
	}
	return probeReaderAt(r, size)
}

// ProbeURL inspects a local file URL or an HTTP(S) URL. HTTP sources use range
// requests and are never downloaded in full.
func ProbeURL(ctx context.Context, address string) (*ProbeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, ErrProbeSource
	}
	if !strings.Contains(address, "://") {
		return ProbeFile(address)
	}
	parsed, err := parseProbeURL(address)
	if err != nil {
		return nil, err
	}
	switch parsed.Scheme {
	case "file":
		path, err := fileURLPath(parsed)
		if err != nil {
			return nil, err
		}
		return ProbeFile(path)
	case "http", "https":
		source, err := newHTTPProbeReaderAt(ctx, address)
		if err != nil {
			return nil, err
		}
		return probeReaderAt(source, source.Size())
	default:
		return nil, ErrProbeUnsupported
	}
}

func probeReaderAt(r io.ReaderAt, size int64) (*ProbeResult, error) {
	reader := newCachedReaderAt(r, size)
	header := make([]byte, 12)
	n, err := reader.ReadAt(header, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	header = header[:n]
	var (
		result   *ProbeResult
		probeErr error
	)
	switch {
	case len(header) >= 8 && string(header[4:8]) == "ftyp":
		result, probeErr = probeMP4(reader, size)
	case len(header) >= 12 && string(header[0:4]) == "RIFF" && string(header[8:12]) == "WAVE":
		result, probeErr = probeWAV(reader, size)
	case len(header) >= 4 && string(header[0:4]) == "fLaC":
		result, probeErr = probeFLAC(reader, size)
	case isMP3(reader, size):
		result, probeErr = probeMP3(reader, size)
	default:
		return nil, ErrProbeUnsupported
	}
	if probeErr != nil {
		return nil, probeErr
	}
	finalizeProbe(result, size)
	return result, nil
}

func finalizeProbe(result *ProbeResult, size int64) {
	if result == nil {
		return
	}
	result.Format.Size = size
	if result.Format.Duration <= 0 {
		for _, stream := range result.Streams {
			if stream.Duration > result.Format.Duration {
				result.Format.Duration = stream.Duration
			}
		}
	}
	if result.Format.Duration > 0 {
		result.Format.BitRate = int64(float64(size*8) / result.Format.Duration.Seconds())
	}
}

func parseProbeURL(address string) (*url.URL, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme == "" {
		return nil, ErrProbeSource
	}
	return parsed, nil
}

func fileURLPath(source *url.URL) (string, error) {
	if source == nil {
		return "", ErrProbeSource
	}
	path := source.Path
	if len(path) >= 3 && path[0] == '/' && filepath.VolumeName(path[1:]) != "" {
		path = path[1:]
	}
	if path == "" {
		return "", ErrProbeSource
	}
	return filepath.FromSlash(path), nil
}
