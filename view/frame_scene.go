package view

import "sync"

type FrameKind uint8

const (
	FrameStructural FrameKind = iota + 1
	FramePaint
	FramePresent
)

// FrameCapabilities reports optional renderer composition features required by
// a scene or unavailable from the Canvas that rendered it.
type FrameCapabilities struct {
	ContentFilters       bool
	BackdropFilters      bool
	NativeSurfaceFilters bool
	BlendModes           bool
	PathMasks            bool
	LuminanceMasks       bool
	CustomShaders        bool
	ProjectiveTransforms bool
}

// Empty reports whether no composition feature is requested.
func (c FrameCapabilities) Empty() bool {
	return !c.ContentFilters && !c.BackdropFilters && !c.NativeSurfaceFilters &&
		!c.BlendModes && !c.PathMasks && !c.LuminanceMasks &&
		!c.CustomShaders && !c.ProjectiveTransforms
}

// FrameScene is an immutable scene snapshot produced by the UI thread.
// Renderers replay it without accessing the View tree or mutable scene state.
type FrameScene struct {
	Width      float32
	Height     float32
	Scale      float32
	Generation uint64
	Kind       FrameKind
	Partial    bool
	Damage     Rect

	snapshot         *frameSnapshot
	required         FrameCapabilities
	unsupported      FrameCapabilities
	requiresFullDraw bool
}

// Replay renders the scene into a compatible Canvas.
func (s *FrameScene) Replay(canvas Canvas) {
	s.replay(canvas, false)
}

// ReplayFull renders the complete scene even when the frame only carries
// partial damage. Renderers use it after surface creation or recreation,
// where pixels outside the damage region do not exist yet.
func (s *FrameScene) ReplayFull(canvas Canvas) {
	s.replay(canvas, true)
}

func (s *FrameScene) replay(canvas Canvas, full bool) {
	if s == nil || canvas == nil || s.snapshot == nil {
		return
	}
	if s.requiresFullDraw {
		full = true
	}
	if !full && s.Partial &&
		s.Damage.Right > s.Damage.Left && s.Damage.Bottom > s.Damage.Top {
		canvas.Save()
		canvas.ClipRect(s.Damage)
		s.snapshot.replay(canvas)
		canvas.Restore()
		return
	}
	s.snapshot.replay(canvas)
}

// RequiredCapabilities reports composition features encoded by this scene.
func (s *FrameScene) RequiredCapabilities() FrameCapabilities {
	if s == nil {
		return FrameCapabilities{}
	}
	return s.required
}

// UnsupportedCapabilities reports required features that the Canvas used to
// produce this frame could not execute. Callers must not treat such a frame as
// a faithful rendering of those effects.
func (s *FrameScene) UnsupportedCapabilities() FrameCapabilities {
	if s == nil {
		return FrameCapabilities{}
	}
	return s.unsupported
}

// UnsupportedCapabilitiesFor reports required scene features that a replay
// target cannot execute. Renderers can call it before Replay to decide whether
// to use their software path or surface a clear limitation.
func (s *FrameScene) UnsupportedCapabilitiesFor(canvas Canvas) FrameCapabilities {
	if s == nil {
		return FrameCapabilities{}
	}
	required := s.required
	missing := FrameCapabilities{
		ContentFilters:       required.ContentFilters && !SupportsContentFilters(canvas),
		BackdropFilters:      required.BackdropFilters && !SupportsBackdropFilters(canvas),
		NativeSurfaceFilters: required.NativeSurfaceFilters,
		BlendModes:           required.BlendModes && !SupportsBlendModes(canvas),
		PathMasks:            required.PathMasks && !SupportsMasks(canvas),
		LuminanceMasks:       required.LuminanceMasks && !SupportsMasks(canvas),
		CustomShaders:        required.CustomShaders && !SupportsCustomShaders(canvas),
		ProjectiveTransforms: required.ProjectiveTransforms && !SupportsProjectiveTransforms(canvas),
	}
	return missing
}

// CommandCount reports the number of retained draw commands in the snapshot.
func (s *FrameScene) CommandCount() int {
	if s == nil {
		return 0
	}
	return s.snapshot.commandCount()
}

// NodeCount reports the number of retained scene nodes in the snapshot.
func (s *FrameScene) NodeCount() int {
	if s == nil {
		return 0
	}
	return s.snapshot.nodeCount()
}

// SceneMailbox retains only the latest published FrameScene. Publish never
// blocks the UI thread and replaces any scene not yet consumed.
type SceneMailbox struct {
	mu       sync.Mutex
	latest   *FrameScene
	notify   chan struct{}
	closed   bool
	replaced uint64
}

// NewSceneMailbox creates an empty latest-wins scene mailbox.
func NewSceneMailbox() *SceneMailbox {
	return &SceneMailbox{notify: make(chan struct{}, 1)}
}

// Publish replaces the pending scene and signals the consumer without waiting.
func (m *SceneMailbox) Publish(scene *FrameScene) bool {
	if m == nil || scene == nil {
		return false
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return false
	}
	if m.latest != nil {
		m.replaced++
	}
	m.latest = scene
	m.mu.Unlock()
	select {
	case m.notify <- struct{}{}:
	default:
	}
	return true
}

// Take consumes the latest scene, if any.
func (m *SceneMailbox) Take() *FrameScene {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	scene := m.latest
	m.latest = nil
	m.mu.Unlock()
	return scene
}

// Notify returns the coalesced wake channel.
func (m *SceneMailbox) Notify() <-chan struct{} {
	if m == nil {
		return nil
	}
	return m.notify
}

// Replaced reports how many unconsumed scenes were superseded.
func (m *SceneMailbox) Replaced() uint64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.replaced
}

// Close drops the pending scene and prevents future publication.
func (m *SceneMailbox) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.closed = true
	m.latest = nil
	m.mu.Unlock()
	select {
	case m.notify <- struct{}{}:
	default:
	}
}
