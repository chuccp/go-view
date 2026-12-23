package main

import (
	"fmt"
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

const refreshInterval = 250 * time.Millisecond

func main() {
	tracks := append([]string(nil), os.Args[1:]...)
	err := goview.New(
		goview.WithTitle("go-view native audio"),
		goview.WithSize(980, 680),
		goview.WithMinSize(720, 500),
		goview.WithRootWindow(func() goview.Window {
			return &audioWindow{tracks: tracks}
		}),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}

type audioWindow struct {
	ctx    *goview.Context
	window *goview.WindowController
	player *media.AudioPlayer

	tracks   []string
	selected int

	table      *view.TableView
	title      *view.TextView
	source     *view.TextView
	status     *view.TextView
	time       *view.TextView
	progress   *material.Slider
	playButton *view.Button
	speed      *view.Button
	mute       *view.Button
	loop       *material.Switch
	volume     *material.Slider
	volumeText *view.TextView

	playing   bool
	muted     bool
	volumeAmt float32
	rate      float32
	position  time.Duration
	lastTick  time.Time

	refreshQueued bool
	refreshCancel func()
	refreshState  *view.DisplayState[uint64]
	closed        bool
}

func (w *audioWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	w.window = ctx.GetWindow()
	w.volumeAmt = 0.8
	w.rate = 1
	w.selected = -1
	w.lastTick = time.Now()

	root := view.NewFlexLayout(ctx).
		SetDirection(view.FlexColumn).
		SetGap(12)
	root.Padding(18)
	root.SetFocusable(true)
	root.OnKeyDown(w.handleKey)

	header := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetAlignItems(view.Center).
		SetJustifyContent(view.JustifySpaceBetween)
	heading := view.NewTextView(ctx, "Audio Library")
	heading.SetTextSize(26)
	heading.SetBold(true)
	open := view.NewPrimaryButton(ctx, "Open audio…")
	open.OnClick(func(*view.Event) { w.openFiles() })
	header.AddView(heading)
	header.AddView(open)
	root.AddView(header, view.LayoutParams{Width: view.MatchParent})

	body := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetAlignItems(view.Stretch).
		SetColumnGap(14)

	listPanel := view.NewFlexLayout(ctx).
		SetDirection(view.FlexColumn).
		SetGap(8)
	listPanel.SetBackgroundColor(ctx.Theme().Colors.SurfaceContainerLow)
	listPanel.SetPadding(12, 12, 12, 12)
	listPanel.SetRadius(14)
	listPanel.AddView(view.NewTextView(ctx, "PLAYLIST"))
	w.table = view.NewTableView(ctx)
	w.table.SetColumns([]view.TableColumn{{
		ID: "track", Title: "Track", Width: 300, MinWidth: 160, Resizable: true,
	}})
	w.table.SetDataSource((*trackTable)(&w.tracks))
	w.table.OnSelectionChanged(func(rows []int) {
		if len(rows) > 0 {
			w.selected = rows[len(rows)-1]
			w.updateTrackText()
		}
	})
	w.table.OnCellDblClick(func(event view.TableCellEvent) {
		if event.Row >= 0 {
			w.playIndex(event.Row)
		}
	})
	listPanel.AddView(w.table, view.LayoutParams{
		Width:  view.MatchParent,
		Height: 0,
		Flex:   view.FlexItemParams(1, 1, 0),
	})
	body.AddView(listPanel, view.LayoutParams{
		Width:  0,
		Height: view.MatchParent,
		Flex:   view.FlexItemParams(1, 1, 0),
	})

	detail := view.NewFlexLayout(ctx).
		SetDirection(view.FlexColumn).
		SetGap(10)
	cover := view.NewFrameLayout(ctx)
	cover.SetBackgroundColor(ctx.Theme().Colors.PrimaryContainer)
	cover.SetRadius(18)
	coverLabel := view.NewTextView(ctx, "♫")
	coverLabel.SetTextSize(72)
	coverLabel.SetBold(true)
	coverLabel.SetTextColor(ctx.Theme().Colors.OnPrimaryContainer)
	coverLabel.SetGravity(view.GravityCenter)
	cover.AddView(coverLabel, view.LayoutParams{
		Width: view.MatchParent, Height: view.MatchParent,
	})
	w.player = media.NewAudioPlayer(ctx)
	detail.AddView(cover, view.LayoutParams{Width: view.MatchParent, Height: 190})

	w.title = view.NewTextView(ctx, "No track selected")
	w.title.SetTextSize(22)
	w.title.SetBold(true)
	detail.AddView(w.title, view.LayoutParams{Width: view.MatchParent})
	w.source = view.NewTextView(ctx, "Open local audio files or pass paths on the command line.")
	w.source.SetTextColor(ctx.Theme().TextMuted)
	detail.AddView(w.source, view.LayoutParams{Width: view.MatchParent})

	progressRow := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetAlignItems(view.Center).
		SetColumnGap(10)
	w.time = view.NewTextView(ctx, "--:-- / --:--")
	w.time.SetMinimumWidth(132)
	w.progress = material.NewSlider(ctx).
		SetRange(0, 1000, 1).
		SetValue(0)
	w.progress.OnChange(func(value float32) { w.seekPercent(value) })
	progressRow.AddView(w.time)
	progressRow.AddView(w.progress, view.LayoutParams{
		Width: 0,
		Flex:  view.FlexItemParams(1, 1, 0),
	})
	detail.AddView(progressRow, view.LayoutParams{Width: view.MatchParent})

	controls := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetWrap(view.FlexWrapOn).
		SetAlignItems(view.Center).
		SetColumnGap(8).
		SetRowGap(8)
	previous := audioButton(ctx, "Previous")
	back := audioButton(ctx, "-10s")
	w.playButton = audioButton(ctx, "Play")
	forward := audioButton(ctx, "+10s")
	next := audioButton(ctx, "Next")
	stop := audioButton(ctx, "Stop")
	w.speed = audioButton(ctx, "1×")
	w.mute = audioButton(ctx, "Mute")
	w.loop = material.NewSwitch(ctx, "Loop")
	controls.AddView(previous)
	controls.AddView(back)
	controls.AddView(w.playButton)
	controls.AddView(forward)
	controls.AddView(next)
	controls.AddView(stop)
	controls.AddView(w.speed)
	controls.AddView(w.mute)
	controls.AddView(w.loop)
	controls.AddView(view.NewTextView(ctx, "Loop"))
	detail.AddView(controls, view.LayoutParams{Width: view.MatchParent})

	volumeRow := view.NewFlexLayout(ctx).
		SetDirection(view.FlexRow).
		SetAlignItems(view.Center).
		SetColumnGap(8)
	volumeRow.AddView(view.NewTextView(ctx, "Volume"))
	w.volume = material.NewSlider(ctx).
		SetRange(0, 100, 1).
		SetValue(80)
	w.volume.SetMinimumWidth(140)
	w.volume.SetWidth(220)
	w.volumeText = view.NewTextView(ctx, "80%")
	w.volumeText.SetMinimumWidth(42)
	volumeRow.AddView(w.volume)
	volumeRow.AddView(w.volumeText)
	detail.AddView(volumeRow)

	w.status = view.NewTextView(ctx, "Ready")
	w.status.SetTextColor(ctx.Theme().TextMuted)
	detail.AddView(w.status, view.LayoutParams{Width: view.MatchParent})
	shortcuts := view.NewTextView(ctx,
		"Keys: Space play/pause · ←/→ 10s · J/L 30s · ↑/↓ volume · N/P track · [ ] speed")
	shortcuts.SetTextColor(ctx.Theme().TextMuted)
	shortcuts.SetTextSize(12)
	detail.AddView(shortcuts, view.LayoutParams{Width: view.MatchParent})

	body.AddView(detail, view.LayoutParams{
		Width:  0,
		Height: view.MatchParent,
		Flex:   view.FlexItemParams(2, 1, 0),
	})
	root.AddView(body, view.LayoutParams{
		Width:  view.MatchParent,
		Height: 0,
		Flex:   view.FlexItemParams(1, 1, 0),
	})

	previous.OnClick(func(*view.Event) { w.previous() })
	back.OnClick(func(*view.Event) { w.seekBy(-10 * time.Second) })
	w.playButton.OnClick(func(*view.Event) { w.togglePlay() })
	forward.OnClick(func(*view.Event) { w.seekBy(10 * time.Second) })
	next.OnClick(func(*view.Event) { w.next() })
	stop.OnClick(func(*view.Event) { w.stop() })
	w.speed.OnClick(func(*view.Event) { w.cycleRate(1) })
	w.mute.OnClick(func(*view.Event) { w.setMuted(!w.muted) })
	w.loop.OnCheckedChange(func(bool) {
		w.setStatus("Loop " + onOff(w.loop.IsChecked()))
	})
	w.volume.OnChange(func(value float32) {
		w.setVolume(value / 100)
	})

	ctx.SetContentView(root)
	w.refreshState = view.NewDisplayState(root.View, func(uint64) {
		w.refreshQueued = false
		if w.closed {
			return
		}
		w.refreshProgress()
		w.scheduleRefresh()
	})
	root.RequestFocus()
	root.RequestFocus()
	w.setControlsEnabled(false)
	w.refreshTracks()
	w.scheduleRefresh()
	if len(w.tracks) > 0 {
		w.playIndex(0)
	}
}

func (w *audioWindow) OnDestroy() {
	w.closed = true
	if w.refreshCancel != nil {
		w.refreshCancel()
	}
	if w.player != nil {
		w.player.Close()
	}
}

type trackTable []string

func (t trackTable) RowCount() int { return len(t) }

func (t trackTable) Cell(row, column int) view.TableCell {
	if row < 0 || row >= len(t) || column != 0 {
		return view.TableCell{}
	}
	return view.TableCell{
		Text:  filepath.Base(t[row]),
		Value: t[row],
	}
}

func audioButton(ctx view.Context, text string) *view.Button {
	button := view.NewButton(ctx, text)
	button.SetMinimumWidth(72)
	button.SetMinimumHeight(32)
	return button
}

func (w *audioWindow) openFiles() {
	paths, err := goview.NewOpenFileDialog(w.ctx,
		goview.WithTitle("Open audio"),
		goview.WithAllowMultiple(true),
		goview.WithFilter(goview.FileFilter{
			Name:       "Audio files",
			Extensions: []string{"mp3", "wav", "m4a", "aac", "flac", "ogg", "opus", "wma"},
		}),
	).Open()
	if err != nil {
		w.setStatus("Open failed: " + err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	w.tracks = append(w.tracks, paths...)
	w.refreshTracks()
	w.playIndex(len(w.tracks) - len(paths))
}

func (w *audioWindow) refreshTracks() {
	w.table.SetDataSource(trackTable(w.tracks))
	w.table.NotifyDataSetChanged()
}

func (w *audioWindow) playIndex(index int) {
	if len(w.tracks) == 0 {
		return
	}
	if index < 0 {
		index = 0
	}
	if index >= len(w.tracks) {
		index = len(w.tracks) - 1
	}
	source := w.tracks[index]
	if !isRemote(source) {
		if info, err := os.Stat(source); err != nil || info.IsDir() {
			if err == nil {
				err = fmt.Errorf("path is a directory")
			}
			w.setStatus("Open failed: " + err.Error())
			return
		}
	}
	w.selected = index
	w.position = 0
	w.playing = true
	if err := w.player.Play(source); err != nil {
		w.playing = false
		w.setStatus("Play failed: " + err.Error())
		return
	}
	w.player.SetVolume(w.volumeAmt).SetMuted(w.muted).SetPlaybackRate(w.rate)
	w.progress.SetValue(0)
	w.time.SetText("--:-- / --:--")
	w.updateTrackText()
	w.updatePlayButton()
	w.setControlsEnabled(true)
	w.window.SetTitle(filepath.Base(source) + " · go-view native audio")
	w.setStatus("Playing · " + filepath.Base(source))
}

func (w *audioWindow) updateTrackText() {
	if w.selected < 0 || w.selected >= len(w.tracks) {
		return
	}
	source := w.tracks[w.selected]
	w.title.SetText(strings.TrimSuffix(filepath.Base(source), filepath.Ext(source)))
	w.source.SetText(source)
}

func (w *audioWindow) togglePlay() {
	if w.selected < 0 {
		return
	}
	if w.playing {
		_ = w.player.Pause()
		w.playing = false
		w.setStatus("Paused")
	} else {
		status, ok := w.player.Status()
		if ok && status.Duration > 0 && status.Position >= status.Duration-250*time.Millisecond {
			_ = w.player.Seek(0)
		}
		_ = w.player.Resume()
		w.playing = true
		w.setStatus("Playing")
	}
	w.updatePlayButton()
}

func (w *audioWindow) stop() {
	if w.selected < 0 {
		return
	}
	_ = w.player.Stop()
	w.playing = false
	w.position = 0
	w.progress.SetValue(0)
	w.setStatus("Stopped")
	w.updatePlayButton()
}

func (w *audioWindow) previous() {
	if len(w.tracks) == 0 {
		return
	}
	index := w.selected - 1
	if index < 0 {
		index = len(w.tracks) - 1
	}
	w.playIndex(index)
}

func (w *audioWindow) next() {
	if len(w.tracks) == 0 {
		return
	}
	index := w.selected + 1
	if index >= len(w.tracks) {
		index = 0
	}
	w.playIndex(index)
}

func (w *audioWindow) seekBy(delta time.Duration) {
	status, ok := w.player.Status()
	if !ok || status.Duration <= 0 {
		return
	}
	position := status.Position + delta
	if position < 0 {
		position = 0
	}
	if position > status.Duration {
		position = status.Duration
	}
	_ = w.player.Seek(position)
	w.position = position
	w.setStatus("Seek " + formatTime(position))
}

func (w *audioWindow) seekPercent(value float32) {
	status, ok := w.player.Status()
	if !ok || status.Duration <= 0 {
		return
	}
	position := time.Duration(float64(status.Duration) * float64(value) / 1000)
	_ = w.player.Seek(position)
	w.position = position
	w.time.SetText(formatTime(position) + " / " + formatTime(status.Duration))
}

func (w *audioWindow) cycleRate(direction int) {
	rates := []float32{0.5, 0.75, 1, 1.25, 1.5, 2, 3}
	index := 0
	for i, rate := range rates {
		if rate == w.rate {
			index = i
			break
		}
	}
	index = (index + direction + len(rates)) % len(rates)
	w.rate = rates[index]
	w.player.SetPlaybackRate(w.rate)
	w.speed.SetText(formatRate(w.rate))
	w.setStatus("Speed " + formatRate(w.rate))
}

func (w *audioWindow) setMuted(muted bool) {
	w.muted = muted
	w.player.SetMuted(muted)
	if muted {
		w.mute.SetText("Unmute")
	} else {
		w.mute.SetText("Mute")
	}
}

func (w *audioWindow) setVolume(value float32) {
	value = min(max(value, 0), 1)
	w.volumeAmt = value
	w.volume.SetValue(value * 100)
	w.volumeText.SetText(fmt.Sprintf("%.0f%%", value*100))
	w.player.SetVolume(value)
	if value > 0 {
		w.setMuted(false)
	}
}

func (w *audioWindow) handleKey(event *view.Event) {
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
		case 'j':
			w.seekBy(-30 * time.Second)
			handled = true
		case 'l':
			w.seekBy(30 * time.Second)
			handled = true
		case 'n':
			w.next()
			handled = true
		case 'p':
			w.previous()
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
}

func (w *audioWindow) scheduleRefresh() {
	if w.closed || w.refreshQueued {
		return
	}
	w.refreshQueued = true
	timer := time.AfterFunc(refreshInterval, func() {
		if w.refreshState != nil {
			w.refreshState.Store(1)
		}
	})
	w.refreshCancel = func() { timer.Stop() }
}

func (w *audioWindow) refreshProgress() {
	now := time.Now()
	status, ok := w.player.Status()
	if ok {
		w.position = status.Position
		w.playing = status.State == media.PlaybackPlaying
		if status.Rate > 0 {
			w.rate = status.Rate
			w.speed.SetText(formatRate(w.rate))
		}
		if status.Duration > 0 {
			w.time.SetText(formatTime(status.Position) + " / " + formatTime(status.Duration))
			w.progress.SetValue(float32(float64(status.Position) / float64(status.Duration) * 1000))
			if w.loop.IsChecked() && status.State == media.PlaybackStopped &&
				status.Position >= status.Duration-500*time.Millisecond {
				_ = w.player.Seek(0)
				_ = w.player.Resume()
				w.playing = true
			}
		} else {
			w.time.SetText(formatTime(status.Position) + " / --:--")
		}
		w.updatePlayButton()
	} else if w.playing {
		w.position += time.Duration(float64(now.Sub(w.lastTick)) * float64(w.rate))
		w.time.SetText(formatTime(w.position) + " / --:--")
	}
	w.lastTick = now
}

func (w *audioWindow) updatePlayButton() {
	if w.playButton == nil {
		return
	}
	if w.playing {
		w.playButton.SetText("Pause")
	} else {
		w.playButton.SetText("Play")
	}
}

func (w *audioWindow) setControlsEnabled(enabled bool) {
	for _, control := range []*view.View{
		w.playButton.View, w.speed.View, w.mute.View, w.loop.View,
		w.progress.View, w.volume.View,
	} {
		control.SetEnabled(enabled)
	}
}

func (w *audioWindow) setStatus(text string) {
	if w.status != nil {
		w.status.SetText(text)
	}
}

func formatTime(value time.Duration) string {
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

func isRemote(source string) bool {
	return strings.Contains(source, "://") || strings.HasPrefix(source, "data:")
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}
