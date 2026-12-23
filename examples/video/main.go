package main

import (
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/material"
	"github.com/chuccp/go-view/media"
	"github.com/chuccp/go-view/view"
)

const progressRefresh = 250 * time.Millisecond

func main() {
	source := ""
	if len(os.Args) > 1 {
		source = os.Args[1]
	}
	err := goview.New(
		goview.WithTitle("go-view native video"),
		goview.WithSize(1040, 680),
		goview.WithMinSize(640, 420),
		goview.WithRootWindow(func() goview.Window {
			return &videoWindow{source: source}
		}),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}

type videoWindow struct {
	ctx    *goview.Context
	window *goview.WindowController
	source string

	player   *media.VideoPlayer
	surface  *view.SurfaceView
	root     *view.FlexLayout
	status   *view.TextView
	time     *view.TextView
	progress *material.Slider
	play     *view.Button
	speed    *view.Button
	aspect   *view.Button
	mute     *view.Button
	full     *view.Button
	snapshot *view.Button
	loop     *material.Switch

	volume      *material.Slider
	volumeValue *view.TextView

	playing    bool
	loaded     bool
	muted      bool
	fullscreen bool
	volumeAmt  float32
	rate       float32
	aspectMode media.AspectMode

	position      time.Duration
	lastPosition  time.Duration
	lastRefresh   time.Time
	lastDebug     time.Time
	scrubUntil    time.Time
	refreshCancel func()
	refreshQueued bool
	refreshState  *view.DisplayState[uint64]
	layoutState   *view.DisplayState[uint64]
	closed        bool
}

func (w *videoWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	w.window = ctx.GetWindow()
	w.volumeAmt = 0.8
	w.rate = 1
	w.lastRefresh = time.Now()

	root := view.NewFlexLayout(ctx).
		SetDirection(view.FlexColumn).
		SetGap(10)
	root.Padding(12)
	root.SetFocusable(true)
	w.root = root

	w.surface = view.NewSurfaceView(ctx)
	root.AddView(w.surface, view.LayoutParams{
		Width: view.MatchParent,
		Flex:  view.FlexItemParams(1, 1, 0),
	})
	w.player = media.NewVideoPlayer(ctx)
	if err := w.player.BindSurface(w.surface); err != nil {
		panic(err)
	}

	progressRow := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetAlignItems(view.Center).
		SetColumnGap(10)
	w.time = view.NewTextView(ctx, "--:-- / --:--")
	w.time.SetMinimumWidth(132)
	w.progress = material.NewSlider(ctx).
		SetRange(0, 1000, 1).
		SetValue(0)
	w.progress.SetMinimumWidth(180)
	w.progress.OnChange(func(value float32) {
		w.scrubUntil = time.Now().Add(400 * time.Millisecond)
		w.seekPercent(value)
	})
	progressRow.AddView(w.time)
	progressRow.AddView(w.progress, view.LayoutParams{
		Width: 0,
		Flex:  view.FlexItemParams(1, 1, 0),
	})
	root.AddView(progressRow, view.LayoutParams{Width: view.MatchParent})

	controls := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetWrap(view.FlexWrapOn).
		SetAlignItems(view.Center).
		SetColumnGap(8).
		SetRowGap(8)
	open := compactButton(ctx, "Open…")
	back := compactButton(ctx, "-10s")
	w.play = compactButton(ctx, "Play")
	forward := compactButton(ctx, "+10s")
	stop := compactButton(ctx, "Stop")
	w.speed = compactButton(ctx, "1×")
	w.aspect = compactButton(ctx, "Fit")
	w.mute = compactButton(ctx, "Mute")
	w.loop = material.NewSwitch(ctx, "Loop playback")
	w.loop.SetMinimumWidth(48)
	w.snapshot = compactButton(ctx, "Screenshot")
	w.full = compactButton(ctx, "Fullscreen")

	controls.AddView(open)
	controls.AddView(back)
	controls.AddView(w.play)
	controls.AddView(forward)
	controls.AddView(stop)
	controls.AddView(w.speed)
	controls.AddView(w.aspect)
	controls.AddView(w.mute)
	controls.AddView(w.loop)
	controls.AddView(view.NewTextView(ctx, "Loop"))
	controls.AddView(w.snapshot)
	controls.AddView(w.full)
	root.AddView(controls, view.LayoutParams{Width: view.MatchParent})

	volumeRow := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetAlignItems(view.Center).
		SetColumnGap(8)
	volumeRow.AddView(view.NewTextView(ctx, "Volume"))
	w.volume = material.NewSlider(ctx).
		SetRange(0, 100, 1).
		SetValue(80)
	w.volume.SetMinimumWidth(140)
	w.volume.SetWidth(180)
	volumeRow.AddView(w.volume)
	w.volumeValue = view.NewTextView(ctx, "80%")
	w.volumeValue.SetMinimumWidth(42)
	volumeRow.AddView(w.volumeValue)
	root.AddView(volumeRow, view.LayoutParams{Width: view.MatchParent})

	w.status = view.NewTextView(ctx, "Open a video or pass a local path / URL on the command line.")
	w.status.SetTextColor(ctx.Theme().TextMuted)
	root.AddView(w.status, view.LayoutParams{Width: view.MatchParent})

	shortcuts := view.NewTextView(ctx,
		"Keys: Space play/pause · ←/→ 10s · J/L 30s · ↑/↓ volume · A aspect · S screenshot · F fullscreen · [ ] speed")
	shortcuts.SetTextColor(ctx.Theme().TextMuted)
	shortcuts.SetTextSize(12)
	root.AddView(shortcuts, view.LayoutParams{Width: view.MatchParent})

	open.OnClick(func(*view.Event) { w.openDialog() })
	back.OnClick(func(*view.Event) { w.seekBy(-10 * time.Second) })
	w.play.OnClick(func(*view.Event) { w.togglePlay() })
	forward.OnClick(func(*view.Event) { w.seekBy(10 * time.Second) })
	stop.OnClick(func(*view.Event) { w.stop() })
	w.speed.OnClick(func(*view.Event) { w.cycleRate(1) })
	w.aspect.OnClick(func(*view.Event) { w.cycleAspect() })
	w.mute.OnClick(func(*view.Event) { w.toggleMute() })
	w.loop.OnCheckedChange(func(bool) {
		w.show("Loop " + onOff(w.loop.IsChecked()))
	})
	w.snapshot.OnClick(func(*view.Event) { w.capture() })
	w.full.OnClick(func(*view.Event) { w.toggleFullscreen() })

	w.volume.OnChange(func(value float32) {
		w.volumeAmt = value / 100
		w.player.SetVolume(w.volumeAmt)
		w.volumeValue.SetText(fmt.Sprintf("%.0f%%", value))
		if value > 0 && w.muted {
			w.setMuted(false)
		}
	})
	root.OnKeyDown(w.handleKey)

	ctx.SetContentView(root)
	w.refreshState = view.NewDisplayState(root.View, func(uint64) {
		w.refreshQueued = false
		if w.closed {
			return
		}
		w.refreshProgress()
		w.scheduleRefresh()
	})
	w.layoutState = view.NewDisplayState(root.View, func(uint64) {
		w.logLayout()
	})
	root.RequestFocus()
	w.setControlsEnabled(false)
	w.scheduleRefresh()
	if w.source != "" {
		w.open(w.source)
	}
	if os.Getenv("GO_VIEW_VIDEO_DEBUG") != "" {
		time.AfterFunc(time.Second, func() {
			if w.layoutState != nil {
				w.layoutState.Store(1)
			}
		})
	}
}

func compactButton(ctx view.Context, text string) *view.Button {
	button := view.NewButton(ctx, text)
	button.SetMinimumWidth(68)
	button.SetMinimumHeight(32)
	return button
}

func (w *videoWindow) OnDestroy() {
	w.closed = true
	if w.refreshCancel != nil {
		w.refreshCancel()
	}
	if w.player != nil {
		w.player.Close()
	}
}

func (w *videoWindow) openDialog() {
	paths, err := goview.NewOpenFileDialog(w.ctx,
		goview.WithTitle("Open video"),
		goview.WithFilter(goview.FileFilter{
			Name:       "Video files",
			Extensions: []string{"mp4", "mov", "m4v", "avi", "wmv", "mkv"},
		}),
	).Open()
	if err != nil {
		w.show("Open failed: " + err.Error())
		return
	}
	if len(paths) > 0 {
		w.open(paths[0])
	}
}

func (w *videoWindow) open(source string) {
	source = strings.TrimSpace(source)
	if source == "" {
		return
	}
	if !isRemoteSource(source) {
		if info, err := os.Stat(source); err != nil || info.IsDir() {
			if err == nil {
				err = fmt.Errorf("path is a directory")
			}
			w.show("Open failed: " + err.Error())
			return
		}
	}
	w.source = source
	w.position = 0
	w.lastPosition = 0
	w.loaded = false
	w.lastRefresh = time.Now()
	w.scrubUntil = time.Time{}
	w.progress.SetValue(0)
	if err := w.player.Play(source); err != nil {
		w.show("Open failed: " + err.Error())
		return
	}
	w.player.SetVolume(w.volumeAmt).SetMuted(w.muted).SetPlaybackRate(w.rate)
	w.playing = true
	w.setControlsEnabled(true)
	w.window.SetTitle(filepath.Base(source) + " · go-view native video")
	w.show("Loading " + filepath.Base(source))
	w.updatePlayLabel()
}

func (w *videoWindow) togglePlay() {
	if w.source == "" {
		return
	}
	status, ok := w.player.Status()
	playing := w.playing
	position := w.lastPosition
	if ok {
		playing = status.State == media.PlaybackPlaying
		position = status.Position
	}
	if playing {
		_ = w.player.Pause()
		w.playing = false
		w.show("Paused")
	} else {
		if ok && status.Duration > 0 && position >= status.Duration-250*time.Millisecond {
			_ = w.player.Seek(0)
			w.lastPosition = 0
		}
		_ = w.player.Resume()
		w.playing = true
		w.show("Playing")
	}
	w.lastRefresh = time.Now()
	w.updatePlayLabel()
}

func (w *videoWindow) stop() {
	if w.source == "" {
		return
	}
	_ = w.player.Stop()
	w.playing = false
	w.position = 0
	w.lastPosition = 0
	w.progress.SetValue(0)
	w.show("Stopped")
	w.updatePlayLabel()
}

func (w *videoWindow) seekBy(delta time.Duration) {
	if w.source == "" {
		return
	}
	position := w.lastPosition
	duration := time.Duration(0)
	if status, ok := w.player.Status(); ok {
		position = status.Position
		duration = status.Duration
	}
	target := position + delta
	if target < 0 {
		target = 0
	}
	if duration > 0 && target > duration {
		target = duration
	}
	_ = w.player.Seek(target)
	w.position, w.lastPosition = target, target
	w.scrubUntil = time.Now().Add(400 * time.Millisecond)
	w.show("Seek " + formatDuration(target))
}

func (w *videoWindow) seekPercent(value float32) {
	if w.source == "" {
		return
	}
	status, ok := w.player.Status()
	if !ok || status.Duration <= 0 {
		return
	}
	position := time.Duration(float64(status.Duration) * float64(value) / 1000)
	_ = w.player.Seek(position)
	w.position, w.lastPosition = position, position
	w.time.SetText(formatDuration(position) + " / " + formatDuration(status.Duration))
}

func (w *videoWindow) cycleRate(direction int) {
	rates := []float32{0.5, 0.75, 1, 1.25, 1.5, 2, 3}
	index := 0
	for i, rate := range rates {
		if w.rate == rate {
			index = i
			break
		}
	}
	index = (index + direction + len(rates)) % len(rates)
	w.rate = rates[index]
	w.player.SetPlaybackRate(w.rate)
	w.speed.SetText(formatRate(w.rate))
	w.show("Playback speed " + formatRate(w.rate))
}

func (w *videoWindow) cycleAspect() {
	switch w.aspectMode {
	case media.AspectFit:
		w.aspectMode = media.AspectFill
	case media.AspectFill:
		w.aspectMode = media.AspectStretch
	default:
		w.aspectMode = media.AspectFit
	}
	w.player.SetAspectMode(w.aspectMode)
	w.aspect.SetText(videoAspectLabel(w.aspectMode))
	w.show("Video fit " + videoAspectLabel(w.aspectMode))
}

func (w *videoWindow) toggleMute() {
	w.setMuted(!w.muted)
	w.show("Muted " + onOff(w.muted))
}

func (w *videoWindow) setMuted(muted bool) {
	w.muted = muted
	w.player.SetMuted(muted)
	if muted {
		w.mute.SetText("Unmute")
	} else {
		w.mute.SetText("Mute")
	}
}

func (w *videoWindow) toggleFullscreen() {
	w.fullscreen = !w.fullscreen
	w.window.SetFullscreen(w.fullscreen)
	if w.fullscreen {
		w.full.SetText("Exit full")
	} else {
		w.full.SetText("Fullscreen")
	}
}

func (w *videoWindow) setVolume(value float32) {
	value = min(max(value, 0), 1)
	w.volumeAmt = value
	w.volume.SetValue(value * 100)
	w.volumeValue.SetText(fmt.Sprintf("%.0f%%", value*100))
	w.player.SetVolume(value)
	if value > 0 && w.muted {
		w.setMuted(false)
	}
}

func (w *videoWindow) capture() {
	if w.source == "" {
		w.show("Open a video before taking a screenshot")
		return
	}
	path, err := snapshotPath(w.source)
	if err != nil {
		w.show("Screenshot failed: " + err.Error())
		return
	}
	frame, err := w.ctx.GetWindow().CaptureView(w.surface)
	if err != nil {
		w.show("Screenshot failed: " + err.Error())
		return
	}
	file, err := os.Create(path)
	if err == nil {
		err = png.Encode(file, frame)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		w.show("Screenshot failed: " + err.Error())
		return
	}
	if clipboard := w.ctx.Clipboard(); clipboard != nil {
		_ = clipboard.WriteFiles(path)
	}
	w.show("Screenshot saved: " + path)
}

func (w *videoWindow) handleKey(event *view.Event) {
	if event == nil {
		return
	}
	handled := true
	switch event.Key {
	case view.KeySpace:
		w.togglePlay()
	case view.KeyLeft:
		w.seekBy(-10 * time.Second)
	case view.KeyRight:
		w.seekBy(10 * time.Second)
	case view.KeyUp:
		w.setVolume(w.volumeAmt + 0.05)
	case view.KeyDown:
		w.setVolume(w.volumeAmt - 0.05)
	default:
		handled = false
	}
	if !handled {
		switch unicode.ToLower(event.Rune) {
		case 'f':
			w.toggleFullscreen()
			handled = true
		case 'a':
			w.cycleAspect()
			handled = true
		case 's':
			w.capture()
			handled = true
		case 'l':
			w.seekBy(30 * time.Second)
			handled = true
		case 'j':
			w.seekBy(-30 * time.Second)
			handled = true
		case '[':
			w.cycleRate(-1)
			handled = true
		case ']':
			w.cycleRate(1)
			handled = true
		}
	}
	if handled {
		event.PreventDefault()
	}
	w.root.RequestFocus()
}

func (w *videoWindow) scheduleRefresh() {
	if w.closed || w.refreshQueued {
		return
	}
	w.refreshQueued = true
	timer := time.AfterFunc(progressRefresh, func() {
		if w.refreshState != nil {
			w.refreshState.Store(1)
		}
	})
	w.refreshCancel = func() { timer.Stop() }
}

func (w *videoWindow) refreshProgress() {
	now := time.Now()
	status, ok := w.player.Status()
	if ok {
		w.position = status.Position
		w.lastPosition = status.Position
		w.playing = status.State == media.PlaybackPlaying
		if status.Rate > 0 && status.Rate != w.rate {
			w.rate = status.Rate
			w.speed.SetText(formatRate(w.rate))
		}
		if status.Duration > 0 {
			if !w.loaded {
				w.loaded = true
				state := "Ready"
				if status.State == media.PlaybackPlaying {
					state = "Playing"
				} else if status.State == media.PlaybackPaused {
					state = "Paused"
				}
				w.show(state + " · " + filepath.Base(w.source))
			}
			duration := formatDuration(status.Duration)
			w.time.SetText(formatDuration(status.Position) + " / " + duration)
			if now.After(w.scrubUntil) {
				w.progress.SetValue(float32(float64(status.Position) / float64(status.Duration) * 1000))
			}
			if w.loop.IsChecked() && status.State == media.PlaybackStopped &&
				status.Position >= status.Duration-500*time.Millisecond {
				_ = w.player.Seek(0)
				_ = w.player.Resume()
				w.playing = true
			}
		} else {
			w.time.SetText(formatDuration(status.Position) + " / --:--")
		}
		w.updatePlayLabel()
		if os.Getenv("GO_VIEW_VIDEO_DEBUG") != "" && time.Since(w.lastDebug) >= 2*time.Second {
			log.Printf("video status: %+v", status)
			w.lastDebug = now
		}
	} else if w.playing {
		w.position += time.Duration(float64(now.Sub(w.lastRefresh)) * float64(w.rate))
		w.lastPosition = w.position
		w.time.SetText(formatDuration(w.position) + " / --:--")
	}
	w.lastRefresh = now
}

func (w *videoWindow) updatePlayLabel() {
	if w.play == nil {
		return
	}
	if w.playing {
		w.play.SetText("Pause")
	} else {
		w.play.SetText("Play")
	}
}

func (w *videoWindow) setControlsEnabled(enabled bool) {
	for _, control := range []*view.View{
		w.play.View,
		w.speed.View,
		w.aspect.View,
		w.mute.View,
		w.full.View,
		w.progress.View,
		w.loop.View,
	} {
		control.SetEnabled(enabled)
	}
}

func (w *videoWindow) show(message string) {
	if w.status != nil {
		w.status.SetText(message)
	}
}

func (w *videoWindow) logLayout() {
	if w == nil || w.root == nil || w.closed {
		return
	}
	log.Printf("video layout: root=%v surface=%v", w.root.BoundsInWindow(), w.surface.BoundsInWindow())
	for i := 0; i < w.root.GetChildCount(); i++ {
		child := w.root.GetChildAt(i)
		log.Printf("video layout child %d: %v measured=%.1fx%.1f", i, child.BoundsInWindow(), child.GetWidth(), child.GetHeight())
	}
	log.Printf("video buttons: play=%v speed=%v mute=%v screenshot=%v fullscreen=%v",
		w.play.BoundsInWindow(), w.speed.BoundsInWindow(), w.mute.BoundsInWindow(),
		w.snapshot.BoundsInWindow(), w.full.BoundsInWindow())
}

func formatDuration(value time.Duration) string {
	if value < 0 {
		value = 0
	}
	total := int64(value / time.Second)
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}

func formatRate(rate float32) string {
	return fmt.Sprintf("%.2g×", rate)
}

func videoAspectLabel(mode media.AspectMode) string {
	switch mode {
	case media.AspectFill:
		return "Fill"
	case media.AspectStretch:
		return "Stretch"
	default:
		return "Fit"
	}
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}

func isRemoteSource(source string) bool {
	return strings.Contains(source, "://") || strings.HasPrefix(source, "data:")
}

func snapshotPath(source string) (string, error) {
	dir := ""
	name := "video"
	if !isRemoteSource(source) {
		dir = filepath.Dir(source)
		name = strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	}
	if dir == "" || dir == "." {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, "Pictures")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				dir = os.TempDir()
			}
		} else {
			dir = os.TempDir()
		}
	}
	name = safeFileName(name)
	if name == "" {
		name = "video"
	}
	stamp := time.Now().Format("20060102-150405.000")
	return filepath.Join(dir, name+"-snapshot-"+stamp+".png"), nil
}

func safeFileName(value string) string {
	return strings.Trim(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			return r
		case unicode.IsSpace(r):
			return '-'
		default:
			return -1
		}
	}, value), "-_")
}
