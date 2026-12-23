package media

import (
	"time"

	"github.com/chuccp/go-view/event"
)

// AudioPlayer is a native audio player. It is not a View and must not be
// passed to ViewGroup.AddView.
type AudioPlayer struct {
	player *VideoPlayer
}

// NewAudioPlayer creates a Window-scoped native audio player.
//
// The context is accepted as mediaContext so the caller can pass the Window
// Context directly while playback remains decoupled from a concrete Window
// implementation.
func NewAudioPlayer(ctx mediaContext) *AudioPlayer {
	return newAudioPlayer(ctx)
}

func newAudioPlayer(ctx mediaContext) *AudioPlayer {
	return &AudioPlayer{player: newVideoPlayer(ctx)}
}

// Play opens source and starts audio playback.
func (p *AudioPlayer) Play(source string) error {
	if p == nil || p.player == nil {
		return ErrClosed
	}
	return p.player.Play(source)
}

// Load opens source without starting playback.
func (p *AudioPlayer) Load(source string) error {
	if p == nil || p.player == nil {
		return ErrClosed
	}
	return p.player.Load(source)
}

// Pause pauses playback.
func (p *AudioPlayer) Pause() error {
	if p == nil || p.player == nil {
		return ErrClosed
	}
	return p.player.Pause()
}

// Resume continues playback.
func (p *AudioPlayer) Resume() error {
	if p == nil || p.player == nil {
		return ErrClosed
	}
	return p.player.Resume()
}

// Stop pauses playback and returns to the beginning.
func (p *AudioPlayer) Stop() error {
	if p == nil || p.player == nil {
		return ErrClosed
	}
	return p.player.Stop()
}

// Seek moves playback to position.
func (p *AudioPlayer) Seek(position time.Duration) error {
	if p == nil || p.player == nil {
		return ErrClosed
	}
	return p.player.Seek(position)
}

// SetVolume sets output volume in the range 0..1.
func (p *AudioPlayer) SetVolume(volume float32) *AudioPlayer {
	if p != nil && p.player != nil {
		p.player.SetVolume(volume)
	}
	return p
}

// SetMuted enables or disables audio output.
func (p *AudioPlayer) SetMuted(muted bool) *AudioPlayer {
	if p != nil && p.player != nil {
		p.player.SetMuted(muted)
	}
	return p
}

// SetPlaybackRate changes playback speed.
func (p *AudioPlayer) SetPlaybackRate(rate float32) *AudioPlayer {
	if p != nil && p.player != nil {
		p.player.SetPlaybackRate(rate)
	}
	return p
}

// Status returns live native playback state.
func (p *AudioPlayer) Status() (PlaybackStatus, bool) {
	if p == nil || p.player == nil {
		return PlaybackStatus{}, false
	}
	return p.player.Status()
}

// OnStateChanged subscribes to playback transport changes.
func (p *AudioPlayer) OnStateChanged(fn func(PlaybackState)) event.Subscription {
	if p == nil || p.player == nil {
		return closedPlaybackSubscription()
	}
	return p.player.OnStateChanged(fn)
}

// OnCompleted subscribes to natural playback completion.
func (p *AudioPlayer) OnCompleted(fn func()) event.Subscription {
	if p == nil || p.player == nil {
		return closedPlaybackSubscription()
	}
	return p.player.OnCompleted(fn)
}

// OnError subscribes to player command and backend errors.
func (p *AudioPlayer) OnError(fn func(error)) event.Subscription {
	if p == nil || p.player == nil {
		return closedPlaybackSubscription()
	}
	return p.player.OnError(fn)
}

// Position returns the current playback position when supported.
func (p *AudioPlayer) Position() (time.Duration, bool) {
	if p == nil || p.player == nil {
		return 0, false
	}
	return p.player.Position()
}

// Duration returns the loaded media duration.
func (p *AudioPlayer) Duration() (time.Duration, bool) {
	if p == nil || p.player == nil {
		return 0, false
	}
	return p.player.Duration()
}

// Source returns the latest source.
func (p *AudioPlayer) Source() string {
	if p == nil || p.player == nil {
		return ""
	}
	return p.player.Source()
}

// Close releases the native media session.
func (p *AudioPlayer) Close() {
	if p != nil && p.player != nil {
		p.player.Close()
	}
}
