//go:build darwin

package cocoa

import (
	"errors"
	"fmt"
	"sync"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	avFoundationOnce sync.Once
	avFoundationErr  error
)

func ensureAVFoundationRuntime() error {
	if err := ensureGraphicsRuntime(); err != nil {
		return err
	}
	avFoundationOnce.Do(func() {
		if _, err := purego.Dlopen(
			"/System/Library/Frameworks/AVFoundation.framework/AVFoundation",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		); err != nil {
			avFoundationErr = fmt.Errorf("goview: load AVFoundation: %w", err)
			return
		}
		if _, err := purego.Dlopen(
			"/System/Library/Frameworks/AVKit.framework/AVKit",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		); err != nil {
			avFoundationErr = fmt.Errorf("goview: load AVKit: %w", err)
			return
		}
		if objc.GetClass("AVPlayer") == 0 || objc.GetClass("AVPlayerView") == 0 {
			avFoundationErr = errors.New("goview: AVPlayerView is unavailable")
		}
	})
	return avFoundationErr
}

func (w *cocoaWindow) attachVideoView(id uint64, props map[string]any) bool {
	if w == nil || w.view == 0 || ensureAVFoundationRuntime() != nil {
		return false
	}
	if _, ok := w.nativeViews[id]; ok {
		w.applyVideoProps(id, props)
		return true
	}

	player := objc.ID(objc.GetClass("AVPlayer")).
		Send(selector("alloc")).
		Send(selector("init"))
	if player == 0 {
		return false
	}
	playerView := objc.ID(objc.GetClass("AVPlayerView")).
		Send(selector("alloc")).
		Send(selector("initWithFrame:"), makeRect(0, 0, 1, 1))
	if playerView == 0 {
		player.Send(selector("release"))
		return false
	}
	playerView.Send(selector("setPlayer:"), player)
	playerView.Send(selector("setControlsStyle:"), uint64(1)) // AVPlayerViewControlsStyleInline
	playerView.Send(selector("setVideoGravity:"), nsString("AVLayerVideoGravityResizeAspect"))
	playerView.Send(selector("setHidden:"), true)
	w.view.Send(selector("addSubview:"), playerView)
	autorelease(playerView)

	w.nativeViews[id] = playerView
	w.nativeViewRevisions[id] = 0
	w.nativeVideoPlayers[id] = player
	w.nativeVideoSources[id] = ""
	w.applyVideoProps(id, props)
	return true
}

func (w *cocoaWindow) applyVideoProps(id uint64, props map[string]any) {
	player := w.nativeVideoPlayers[id]
	if player == 0 || len(props) == 0 {
		return
	}
	revision := system.NativeViewRevision(props)
	if revision != 0 {
		if revision == w.nativeViewRevisions[id] {
			return
		}
		w.nativeViewRevisions[id] = revision
	}

	if source, ok := props["url"].(string); ok && source != "" && source != w.nativeVideoSources[id] {
		url := objc.ID(objc.GetClass("NSURL")).Send(selector("URLWithString:"), nsString(source))
		if url == 0 {
			return
		}
		item := objc.ID(objc.GetClass("AVPlayerItem")).Send(selector("playerItemWithURL:"), url)
		if item == 0 {
			return
		}
		player.Send(selector("replaceCurrentItemWithPlayerItem:"), item)
		w.nativeVideoSources[id] = source
	}
	if volume, ok := props["volume"].(float32); ok {
		player.Send(selector("setVolume:"), volume)
	}
	if muted, ok := props["muted"].(bool); ok {
		player.Send(selector("setMuted:"), muted)
	}
	if rate, ok := props["rate"].(float32); ok {
		player.Send(selector("setRate:"), rate)
	}
	if aspect, ok := props["aspect"].(string); ok {
		gravity := "AVLayerVideoGravityResizeAspect"
		switch aspect {
		case "fill":
			gravity = "AVLayerVideoGravityResizeAspectFill"
		case "stretch":
			gravity = "AVLayerVideoGravityResize"
		}
		if playerView := w.nativeViews[id]; playerView != 0 {
			playerView.Send(selector("setVideoGravity:"), nsString(gravity))
		}
	}
	if position, ok := props["position"].(float64); ok {
		seekAVPlayer(player, position)
	}

	command, _ := props["command"].(string)
	switch command {
	case "play":
		player.Send(selector("play"))
	case "pause":
		player.Send(selector("pause"))
	case "stop":
		player.Send(selector("pause"))
		seekAVPlayer(player, 0)
	}
	if autoplay, ok := props["autoplay"].(bool); ok && autoplay {
		player.Send(selector("play"))
	}
}

type cmTime struct {
	value     int64
	timescale int32
	flags     uint32
	epoch     int64
}

func seekAVPlayer(player objc.ID, seconds float64) {
	if player == 0 {
		return
	}
	if seconds < 0 {
		seconds = 0
	}
	const timescale = int32(600)
	player.Send(selector("seekToTime:"), cmTime{
		value:     int64(seconds * float64(timescale)),
		timescale: timescale,
		flags:     1, // kCMTimeFlags_Valid
	})
}

func (w *cocoaWindow) detachVideoView(id uint64) bool {
	player := w.nativeVideoPlayers[id]
	if player == 0 {
		return false
	}
	playerView := w.nativeViews[id]
	delete(w.nativeVideoPlayers, id)
	delete(w.nativeVideoSources, id)
	delete(w.nativeViews, id)
	delete(w.nativeViewRevisions, id)
	if playerView != 0 {
		playerView.Send(selector("setPlayer:"), objc.ID(0))
		playerView.Send(selector("removeFromSuperview"))
	}
	player.Send(selector("pause"))
	player.Send(selector("release"))
	return true
}
