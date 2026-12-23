package media

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

const (
	probeCacheBlockSize int64 = 64 * 1024
	probeJumpBlockSize  int64 = 4 * 1024
)

type cachedReaderAt struct {
	source io.ReaderAt
	size   int64
	block  int64

	mu     sync.Mutex
	start  int64
	data   []byte
	loaded bool
}

func newCachedReaderAt(source io.ReaderAt, size int64) *cachedReaderAt {
	return &cachedReaderAt{source: source, size: size, block: probeCacheBlockSize}
}

func (r *cachedReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if r == nil || r.source == nil || off < 0 {
		return 0, ErrProbeSource
	}
	if off >= r.size {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	want := int64(len(p))
	if remaining := r.size - off; want > remaining {
		want = remaining
	}
	if want > r.block {
		n, err := r.source.ReadAt(p[:want], off)
		if int64(n) < int64(len(p)) {
			if err != nil {
				return n, err
			}
			return n, io.EOF
		}
		return n, err
	}
	if end := off + int64(len(p)); want == int64(len(p)) &&
		(!r.loaded || off < r.start || end > r.start+int64(len(r.data))) {
		blockSize := r.block
		if !r.loaded || off < r.start || off > r.start+int64(len(r.data)) {
			blockSize = probeJumpBlockSize
		}
		if want > blockSize {
			blockSize = want
		}
		blockStart := off / blockSize * blockSize
		if end > blockStart+blockSize {
			blockStart = off
		}
		blockEnd := min64(blockStart+blockSize, r.size)
		block := make([]byte, blockEnd-blockStart)
		n, err := r.source.ReadAt(block, blockStart)
		if n > 0 {
			block = block[:n]
			r.start, r.data, r.loaded = blockStart, block, true
		}
		if err != nil && err != io.EOF {
			return 0, err
		}
	}
	n := 0
	if r.loaded && off >= r.start && off < r.start+int64(len(r.data)) {
		n = copy(p[:want], r.data[off-r.start:])
	}
	if n == 0 {
		var err error
		n, err = r.source.ReadAt(p[:want], off)
		if err != nil && n == 0 {
			return 0, err
		}
	}
	if int64(n) < int64(len(p)) {
		return n, io.EOF
	}
	return n, nil
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

type httpProbeReaderAt struct {
	ctx     context.Context
	client  *http.Client
	address string
	size    int64
}

func newHTTPProbeReaderAt(ctx context.Context, address string) (*httpProbeReaderAt, error) {
	reader := &httpProbeReaderAt{
		ctx: ctx, client: http.DefaultClient, address: address,
	}
	size, err := reader.resolveSize()
	if err != nil {
		return nil, err
	}
	reader.size = size
	return reader, nil
}

func (r *httpProbeReaderAt) Size() int64 { return r.size }

func (r *httpProbeReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if r == nil || off < 0 || r.size <= 0 {
		return 0, ErrProbeSource
	}
	if off >= r.size {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	end := off + int64(len(p)) - 1
	if end >= r.size {
		end = r.size - 1
	}
	request, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.address, nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, end))
	response, err := r.client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusPartialContent &&
		!(response.StatusCode == http.StatusOK && off == 0) {
		return 0, fmt.Errorf("%w: HTTP %s", ErrProbeRangeUnsupported, response.Status)
	}
	want := int(end - off + 1)
	n, readErr := io.ReadFull(response.Body, p[:want])
	if int64(n) == 0 {
		return 0, readErr
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (r *httpProbeReaderAt) resolveSize() (int64, error) {
	request, err := http.NewRequestWithContext(r.ctx, http.MethodHead, r.address, nil)
	if err == nil {
		if response, headErr := r.client.Do(request); headErr == nil {
			response.Body.Close()
			if response.ContentLength > 0 {
				return response.ContentLength, nil
			}
		}
	}
	request, err = http.NewRequestWithContext(r.ctx, http.MethodGet, r.address, nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Range", "bytes=0-0")
	response, err := r.client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusPartialContent {
		if total, ok := parseContentRangeSize(response.Header.Get("Content-Range")); ok {
			return total, nil
		}
	}
	if response.StatusCode == http.StatusOK && response.ContentLength > 0 {
		return response.ContentLength, nil
	}
	return 0, ErrProbeRangeUnsupported
}

func parseContentRangeSize(value string) (int64, bool) {
	value = strings.TrimSpace(value)
	slash := strings.LastIndexByte(value, '/')
	if slash < 0 || slash+1 >= len(value) || value[slash+1:] == "*" {
		return 0, false
	}
	size, err := strconv.ParseInt(value[slash+1:], 10, 64)
	return size, err == nil && size > 0
}
