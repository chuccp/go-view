//go:build windows && (amd64 || arm64)

package win32

import (
	"fmt"
	"maps"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	mediaSurface "github.com/chuccp/go-view/media/surface"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego"
)

const (
	ssBlackRect = 0x00000004

	mfVersion           = 0x00020070
	mfStartupFull       = 0
	mfPlayerPlay        = 3
	mfPlayerPause       = 4
	mfPlayerStop        = 5
	mfPlayerSetPosition = 7
	mfPlayerGetPosition = 8
	mfPlayerGetDuration = 9
	mfPlayerGetRate     = 11
	mfPlayerGetState    = 13
	mfPlayerCreateItem  = 14
	mfPlayerSetItem     = 16
	mfPlayerSetVolume   = 20
	mfPlayerSetMute     = 24
	mfPlayerNativeSize  = 25
	mfPlayerSourceRect  = 27
	mfPlayerSetAspect   = 29
	mfPlayerUpdateVideo = 32
	mfPlayerSetBorder   = 33
	mfPlayerShutdown    = 38

	mfAspectPreservePicture = 1
	variantTypeInt64        = 20
	variantTypeUint64       = 21

	mfMediaPlayerEmpty    = 0
	mfMediaPlayerStopped  = 1
	mfMediaPlayerPlaying  = 2
	mfMediaPlayerPaused   = 3
	mfMediaPlayerShutdown = 4

	mfTimeDurationScale = 100 // GUID_NULL returns 100 µs ticks.
)

type videoAspectMode uint8

const (
	videoAspectFit videoAspectMode = iota
	videoAspectFill
	videoAspectStretch
)

const rgnDiff = 4

var (
	mfplatDLL = syscall.NewLazyDLL("mfplat.dll")
	mfplayDLL = syscall.NewLazyDLL("mfplay.dll")

	procMFStartup            = mfplatDLL.NewProc("MFStartup")
	procMFShutdown           = mfplatDLL.NewProc("MFShutdown")
	procMFPCreateMediaPlayer = mfplayDLL.NewProc("MFPCreateMediaPlayer")
)

type mfVideoSurface struct {
	owner  *win32Window
	id     uint64
	hwnd   uintptr
	player uintptr

	rect         view.Rect
	visible      bool
	ready        atomic.Bool
	failed       atomic.Bool
	source       string
	aspect       videoAspectMode
	overlayRects []mediaSurface.Rect

	queuedRevision  uint64
	appliedRevision uint64
	pending         []map[string]any
	destroyed       atomic.Bool
}

var (
	videoSurfacesMu sync.Mutex
	videoSurfaces   = map[uint64]*mfVideoSurface{}

	mfRuntimeMu      sync.Mutex
	mfRuntimeStarted bool
	mfRuntimeRefs    int
	mfRuntimeErr     error
	mfSimdOnce       sync.Once
	mfRateOnce       sync.Once
	mfSetVolumeFunc  func(uintptr, float32) uintptr
	mfSetRateFunc    func(uintptr, float32) uintptr
	mfGetRateFunc    func(uintptr, *float32) uintptr
)

func retainMediaFoundation() error {
	if err := ensureNativeViewCOM(); err != nil {
		return err
	}

	mfRuntimeMu.Lock()
	defer mfRuntimeMu.Unlock()
	if mfRuntimeStarted {
		mfRuntimeRefs++
		return nil
	}
	if mfRuntimeErr != nil {
		return mfRuntimeErr
	}
	if err := procMFStartup.Find(); err != nil {
		mfRuntimeErr = fmt.Errorf("goview: load MFStartup: %w", err)
		return mfRuntimeErr
	}
	if err := procMFPCreateMediaPlayer.Find(); err != nil {
		mfRuntimeErr = fmt.Errorf("goview: load MFPCreateMediaPlayer: %w", err)
		return mfRuntimeErr
	}
	hr, _, _ := procMFStartup.Call(mfVersion, mfStartupFull)
	if webView2Failed(hr) {
		mfRuntimeErr = webView2Error("MFStartup", hr)
		return mfRuntimeErr
	}
	mfRuntimeStarted = true
	mfRuntimeRefs = 1
	return nil
}

func releaseMediaFoundation() {
	mfRuntimeMu.Lock()
	if mfRuntimeRefs > 0 {
		mfRuntimeRefs--
	}
	if mfRuntimeRefs == 0 && mfRuntimeStarted {
		procMFShutdown.Call()
		mfRuntimeStarted = false
	}
	mfRuntimeMu.Unlock()
}

func (s *mfVideoSurface) start() bool {
	if s == nil || s.owner == nil || s.hwnd == 0 {
		return false
	}
	if err := retainMediaFoundation(); err != nil {
		return false
	}
	var player uintptr
	hr, _, _ := procMFPCreateMediaPlayer.Call(
		0,
		0,
		0,
		0,
		s.hwnd,
		uintptr(unsafe.Pointer(&player)),
	)
	if webView2Failed(hr) || player == 0 {
		releaseMediaFoundation()
		return false
	}
	s.player = player
	comCall(player, mfPlayerSetAspect, mfAspectPreservePicture)
	comCall(player, mfPlayerSetBorder, 0)
	s.aspect = videoAspectFit
	s.ready.Store(true)
	s.applyFrame()
	s.flushProps()
	return true
}

func (s *mfVideoSurface) queueProps(props map[string]any) {
	if s == nil || len(props) == 0 || s.destroyed.Load() {
		return
	}
	revision := system.NativeViewRevision(props)
	if revision != 0 {
		if revision == s.queuedRevision {
			return
		}
		s.queuedRevision = revision
	}
	s.pending = append(s.pending, maps.Clone(props))
}

func (s *mfVideoSurface) flushProps() {
	if s == nil || !s.ready.Load() || len(s.pending) == 0 || s.destroyed.Load() {
		return
	}
	pending := s.pending
	s.pending = nil
	for _, props := range pending {
		s.applyProps(props)
	}
}

func (s *mfVideoSurface) applyProps(props map[string]any) {
	if s == nil || s.player == 0 || s.destroyed.Load() || len(props) == 0 {
		return
	}
	revision := system.NativeViewRevision(props)
	if revision != 0 {
		if revision == s.appliedRevision {
			return
		}
		s.appliedRevision = revision
	}

	autoplay := false
	if value, ok := props["url"].(string); ok && value != "" && value != s.source {
		if s.setMedia(value) {
			s.source = value
			s.failed.Store(false)
		} else {
			s.failed.Store(true)
			return
		}
	}
	if value, ok := props["volume"].(float32); ok {
		s.setVolume(value)
	}
	if value, ok := props["muted"].(bool); ok {
		mute := uintptr(0)
		if value {
			mute = 1
		}
		comCall(s.player, mfPlayerSetMute, mute)
	}
	if value, ok := props["rate"].(float32); ok {
		s.setRate(value)
	}
	if value, ok := props["position"].(float64); ok {
		s.setPosition(value)
	}
	if value, ok := props["aspect"].(string); ok {
		switch value {
		case "fill":
			s.setAspect(videoAspectFill)
		case "stretch":
			s.setAspect(videoAspectStretch)
		default:
			s.setAspect(videoAspectFit)
		}
	}
	if value, ok := props["autoplay"].(bool); ok {
		autoplay = value
	}
	if command, ok := props["command"].(string); ok {
		switch command {
		case "play":
			comCall(s.player, mfPlayerPlay)
		case "pause":
			comCall(s.player, mfPlayerPause)
		case "stop":
			comCall(s.player, mfPlayerStop)
		}
	}
	if autoplay {
		comCall(s.player, mfPlayerPlay)
	}
	if value, ok := props["_surface_overlays"].([]mediaSurface.Rect); ok {
		s.overlayRects = append([]mediaSurface.Rect(nil), value...)
		s.applyWindowRegion()
	}
	comCall(s.player, mfPlayerUpdateVideo)
}

func (s *mfVideoSurface) setMedia(source string) bool {
	candidates := []string{source}
	if local := mfLocalMediaPath(source); local != "" && local != source {
		candidates = append(candidates, local)
	}
	for _, candidate := range candidates {
		if s.setMediaAddress(candidate) {
			return true
		}
	}
	return false
}

func (s *mfVideoSurface) setMediaAddress(source string) bool {
	address, err := syscall.UTF16PtrFromString(source)
	if err != nil || s.player == 0 {
		return false
	}
	var item uintptr
	hr, _ := comCall(
		s.player,
		mfPlayerCreateItem,
		uintptr(unsafe.Pointer(address)),
		1,
		0,
		uintptr(unsafe.Pointer(&item)),
	)
	if webView2Failed(hr) || item == 0 {
		return false
	}
	defer releaseCOM(item)
	hr, _ = comCall(s.player, mfPlayerSetItem, item)
	return !webView2Failed(hr)
}

func mfLocalMediaPath(source string) string {
	if !strings.HasPrefix(strings.ToLower(source), "file:") {
		return ""
	}
	parsed, err := url.Parse(source)
	if err != nil || parsed.Scheme == "" {
		return ""
	}
	if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
		return ""
	}
	path := parsed.Path
	if len(path) >= 3 && path[0] == '/' && filepath.VolumeName(path[1:]) != "" {
		path = path[1:]
	}
	if path == "" {
		return ""
	}
	return filepath.FromSlash(path)
}

func (s *mfVideoSurface) setVolume(volume float32) {
	if s == nil || s.player == 0 {
		return
	}
	mfSimdOnce.Do(func() {
		purego.RegisterFunc(&mfSetVolumeFunc, comMethod(s.player, mfPlayerSetVolume))
		purego.RegisterFunc(&mfSetRateFunc, comMethod(s.player, 10))
	})
	if mfSetVolumeFunc != nil {
		mfSetVolumeFunc(s.player, min(max(volume, 0), 1))
	}
}

func (s *mfVideoSurface) setRate(rate float32) {
	if s == nil || s.player == 0 {
		return
	}
	mfSimdOnce.Do(func() {
		purego.RegisterFunc(&mfSetVolumeFunc, comMethod(s.player, mfPlayerSetVolume))
		purego.RegisterFunc(&mfSetRateFunc, comMethod(s.player, 10))
	})
	if mfSetRateFunc != nil {
		mfSetRateFunc(s.player, min(max(rate, 0.05), 8))
	}
}

type mfPropVariant struct {
	vt        uint16
	reserved1 uint16
	reserved2 uint16
	reserved3 uint16
	value     [2]uint64
}

func (s *mfVideoSurface) setPosition(seconds float64) {
	if s == nil || s.player == 0 {
		return
	}
	if seconds < 0 {
		seconds = 0
	}
	value := mfPropVariant{
		vt:    variantTypeInt64,
		value: [2]uint64{uint64(math.Round(seconds * 10_000_000))},
	}
	positionType := webView2GUID{}
	comCall(
		s.player,
		mfPlayerSetPosition,
		uintptr(unsafe.Pointer(&positionType)),
		uintptr(unsafe.Pointer(&value)),
	)
}

func (s *mfVideoSurface) playbackStatus() (system.NativeMediaStatus, bool) {
	if s == nil || s.player == 0 || s.destroyed.Load() || s.failed.Load() {
		return system.NativeMediaStatus{}, false
	}
	var state int32
	hr, _ := comCall(s.player, mfPlayerGetState, uintptr(unsafe.Pointer(&state)))
	if webView2Failed(hr) {
		return system.NativeMediaStatus{}, false
	}
	position := s.getPosition()
	duration := s.getDuration()
	width, height := s.getNativeVideoSize()
	result := system.NativeMediaStatus{
		Position: position,
		Duration: duration,
		State:    0,
		Rate:     s.getRate(),
		Width:    width,
		Height:   height,
	}
	switch state {
	case mfMediaPlayerStopped:
		result.State = 1
	case mfMediaPlayerPaused:
		result.State = 2
	case mfMediaPlayerPlaying:
		result.State = 3
	case mfMediaPlayerEmpty, mfMediaPlayerShutdown:
		result.State = 0
	}
	return result, true
}

func (s *mfVideoSurface) getNativeVideoSize() (int, int) {
	if s == nil || s.player == 0 {
		return 0, 0
	}
	var size mfVideoSize
	hr, _ := comCall(
		s.player,
		mfPlayerNativeSize,
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if webView2Failed(hr) || size.width <= 0 || size.height <= 0 {
		return 0, 0
	}
	return int(size.width), int(size.height)
}

func (s *mfVideoSurface) getRate() float32 {
	if s == nil || s.player == 0 {
		return 0
	}
	mfRateOnce.Do(func() {
		purego.RegisterFunc(&mfGetRateFunc, comMethod(s.player, mfPlayerGetRate))
	})
	var rate float32
	if mfGetRateFunc == nil {
		return 0
	}
	hr := mfGetRateFunc(s.player, &rate)
	if webView2Failed(hr) {
		return 0
	}
	return rate
}

func (s *mfVideoSurface) getPosition() time.Duration {
	return s.getTime(mfPlayerGetPosition)
}

func (s *mfVideoSurface) getDuration() time.Duration {
	return s.getTime(mfPlayerGetDuration)
}

func (s *mfVideoSurface) getTime(method int) time.Duration {
	if s == nil || s.player == 0 {
		return 0
	}
	var positionType webView2GUID
	var value mfPropVariant
	hr, _ := comCall(
		s.player,
		method,
		uintptr(unsafe.Pointer(&positionType)),
		uintptr(unsafe.Pointer(&value)),
	)
	if webView2Failed(hr) || (value.vt != variantTypeInt64 && value.vt != variantTypeUint64) {
		return 0
	}
	duration := mfDurationFromTicks(value.value[0])
	if duration < 0 {
		return 0
	}
	return duration
}

func mfDurationFromTicks(ticks uint64) time.Duration {
	if ticks > uint64(math.MaxInt64/mfTimeDurationScale) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(ticks * mfTimeDurationScale)
}

func (s *mfVideoSurface) applyFrame() {
	if s == nil || s.hwnd == 0 || s.owner == nil {
		return
	}
	dpi := s.owner.dpi()
	scale := float64(dpi) / 96
	left := int32(math.Round(float64(s.rect.Left) * scale))
	top := int32(math.Round(float64(s.rect.Top) * scale))
	width := int32(math.Round(float64(s.rect.Width()) * scale))
	height := int32(math.Round(float64(s.rect.Height()) * scale))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	procSetWindowPos.Call(
		s.hwnd,
		0,
		uintptr(left),
		uintptr(top),
		uintptr(width),
		uintptr(height),
		swpNoZOrder|swpNoActivate,
	)
	s.applyWindowRegion()
	s.applyAspect()
	if s.ready.Load() && s.visible && width > 0 && height > 0 && !s.destroyed.Load() {
		procShowWindow.Call(s.hwnd, swShow)
		if s.player != 0 {
			comCall(s.player, mfPlayerUpdateVideo)
		}
		return
	}
	procShowWindow.Call(s.hwnd, swHide)
}

// applyWindowRegion limits the native video child window to its rectangle
// minus the requested overlay holes. The parent Go-UI window then paints the
// regular control in the hole, which also receives pointer input normally.
func (s *mfVideoSurface) applyWindowRegion() {
	if s == nil || s.hwnd == 0 {
		return
	}
	if len(s.overlayRects) == 0 {
		procSetWindowRgn.Call(s.hwnd, 0, 1)
		return
	}
	scale := float64(s.owner.dpi()) / 96
	width := int32(math.Round(float64(s.rect.Width()) * scale))
	height := int32(math.Round(float64(s.rect.Height()) * scale))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	region, _, _ := procCreateRectRgn.Call(0, 0, uintptr(width), uintptr(height))
	if region == 0 {
		return
	}
	for _, rect := range s.overlayRects {
		// Overlay rectangles are absolute window-client coordinates; the child
		// window region uses coordinates local to the clipped video rectangle.
		left := int32(math.Round(float64(rect.Left-s.rect.Left) * scale))
		top := int32(math.Round(float64(rect.Top-s.rect.Top) * scale))
		right := int32(math.Round(float64(rect.Right-s.rect.Left) * scale))
		bottom := int32(math.Round(float64(rect.Bottom-s.rect.Top) * scale))
		left = max(left, 0)
		top = max(top, 0)
		right = min(right, width)
		bottom = min(bottom, height)
		if right <= left || bottom <= top {
			continue
		}
		hole, _, _ := procCreateRectRgn.Call(uintptr(left), uintptr(top), uintptr(right), uintptr(bottom))
		if hole == 0 {
			continue
		}
		procCombineRgn.Call(region, region, hole, rgnDiff)
		procDeleteObject.Call(hole)
	}
	if result, _, _ := procSetWindowRgn.Call(s.hwnd, region, 1); result == 0 {
		procDeleteObject.Call(region)
	}
}

type mfVideoSize struct {
	width, height int32
}

type mfVideoRect struct {
	left, top, right, bottom float32
}

func (s *mfVideoSurface) setAspect(mode videoAspectMode) {
	if s == nil {
		return
	}
	s.aspect = mode
	s.applyAspect()
}

func (s *mfVideoSurface) applyAspect() {
	if s == nil || s.player == 0 || s.destroyed.Load() {
		return
	}
	rect := mfVideoRect{right: 1, bottom: 1}
	aspectMode := uintptr(mfAspectPreservePicture)
	switch s.aspect {
	case videoAspectStretch:
		aspectMode = 0
	case videoAspectFill:
		var native mfVideoSize
		hr, _ := comCall(
			s.player,
			mfPlayerNativeSize,
			uintptr(unsafe.Pointer(&native)),
			0,
		)
		viewWidth := s.rect.Width()
		viewHeight := s.rect.Height()
		if !webView2Failed(hr) && native.width > 0 && native.height > 0 && viewWidth > 0 && viewHeight > 0 {
			videoAspect := float64(native.width) / float64(native.height)
			viewAspect := float64(viewWidth) / float64(viewHeight)
			switch {
			case videoAspect > viewAspect:
				visible := float32(viewAspect / videoAspect)
				rect.left = (1 - visible) / 2
				rect.right = 1 - rect.left
			case videoAspect < viewAspect:
				visible := float32(videoAspect / viewAspect)
				rect.top = (1 - visible) / 2
				rect.bottom = 1 - rect.top
			}
		}
	}
	comCall(s.player, mfPlayerSetAspect, aspectMode)
	comCall(s.player, mfPlayerSourceRect, uintptr(unsafe.Pointer(&rect)))
}

func (s *mfVideoSurface) close() {
	if s == nil {
		return
	}
	s.destroyed.Store(true)
	s.ready.Store(false)
	s.failed.Store(false)
	if s.player != 0 {
		comCall(s.player, mfPlayerStop)
		comCall(s.player, mfPlayerShutdown)
		releaseCOM(s.player)
		s.player = 0
		releaseMediaFoundation()
	}
	if s.hwnd != 0 {
		procDestroyWindow.Call(s.hwnd)
		s.hwnd = 0
	}
}
