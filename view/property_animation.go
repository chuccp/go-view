package view

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Interpolator maps normalized animation time to normalized progress.
type Interpolator func(float32) float32

// CubicBezierInterpolator returns a deterministic unit-time Bezier curve.
// Control-point x coordinates are clamped to 0..1; y may overshoot.
func CubicBezierInterpolator(x1, y1, x2, y2 float32) Interpolator {
	x1, x2 = clampUnit(x1), clampUnit(x2)
	return func(t float32) float32 {
		t = clampUnit(t)
		if t == 0 || t == 1 {
			return t
		}
		u, v := t, t
		for range 24 {
			x := bezierValue(u, x1, x2)
			dx := bezierDerivative(u, x1, x2)
			if absf(x-t) < 0.00001 || absf(dx) < 0.00001 {
				break
			}
			u = clampUnit(u - (x-t)/dx)
		}
		v = bezierValue(u, y1, y2)
		return v
	}
}

func bezierValue(t, p1, p2 float32) float32 {
	u := 1 - t
	return 3*u*u*t*p1 + 3*u*t*t*p2 + t*t*t
}

func bezierDerivative(t, p1, p2 float32) float32 {
	u := 1 - t
	return 3*u*u*p1 + 6*u*t*(p2-p1) + 3*t*t*(1-p2)
}

// SpringInterpolator returns a damped spring response scaled to settle by the
// end of unit time. Under-damped configurations intentionally overshoot.
func SpringInterpolator(stiffness, damping, mass float32) Interpolator {
	if stiffness <= 0 {
		stiffness = 180
	}
	if damping <= 0 {
		damping = 18
	}
	if mass <= 0 {
		mass = 1
	}
	omega := sqrtf(stiffness / mass)
	zeta := damping / (2 * sqrtf(stiffness*mass))
	if zeta < 0.0001 {
		zeta = 0.0001
	}
	var settle float32
	under := zeta < 0.999
	omegaD := float32(0)
	if under {
		omegaD = omega * sqrtf(1-zeta*zeta)
		settle = 6.907755 / (zeta * omega)
	} else {
		root := sqrtf(zeta*zeta - 1)
		slow := omega * (zeta - root)
		if slow <= 0.0001 {
			slow = omega
		}
		settle = 6.907755 / slow
	}
	return func(t float32) float32 {
		t = clampUnit(t)
		if t <= 0 {
			return 0
		}
		if t >= 1 {
			return 1
		}
		elapsed := t * settle
		if under {
			decay := mathExp(-zeta * omega * elapsed)
			angle := omegaD * elapsed
			return 1 - decay*(mathCos(angle)+(zeta*omega/omegaD)*mathSin(angle))
		}
		root := sqrtf(zeta*zeta - 1)
		r1 := -omega * (zeta - root)
		r2 := -omega * (zeta + root)
		denominator := r1 - r2
		if absf(denominator) < 0.0001 {
			return 1 - mathExp(r1*elapsed)*(1-r1*elapsed)
		}
		a := r2 / denominator
		b := -r1 / denominator
		return 1 + a*mathExp(r1*elapsed) + b*mathExp(r2*elapsed)
	}
}

func mathExp(value float32) float32 {
	return float32(math.Exp(float64(value)))
}

func mathSin(value float32) float32 {
	return float32(math.Sin(float64(value)))
}

var (
	LinearInterpolator     Interpolator = func(t float32) float32 { return clampUnit(t) }
	FastOutSlowIn          Interpolator = fastOutSlowInInterpolator
	FastOutLinearIn        Interpolator = fastOutLinearInInterpolator
	LinearOutSlowIn        Interpolator = linearOutSlowInInterpolator
	DecelerateInterpolator Interpolator = func(t float32) float32 {
		t = clampUnit(t)
		return 1 - (1-t)*(1-t)
	}
	AccelerateInterpolator Interpolator = func(t float32) float32 {
		t = clampUnit(t)
		return t * t
	}
	AccelerateDecelerateInterpolator Interpolator = func(t float32) float32 {
		t = clampUnit(t)
		return float32((float64(1-mathCos(float32Pi*t)) / 2))
	}
)

const float32Pi float32 = 3.14159265358979323846

func mathCos(value float32) float32 {
	// The animation values are low precision display values. The polynomial is
	// deterministic across platforms and avoids platform libm differences in
	// headless golden tests.
	x2 := value * value
	x4 := x2 * x2
	x6 := x4 * x2
	return 1 - x2/2 + x4/24 - x6/720
}

func fastOutSlowInInterpolator(t float32) float32 {
	t = clampUnit(t)
	return t * t * t * (t*(t*6-15) + 10)
}

func fastOutLinearInInterpolator(t float32) float32 {
	t = clampUnit(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

func linearOutSlowInInterpolator(t float32) float32 {
	t = clampUnit(t)
	return t * t * t
}

// AnimatorInterpolator resolves the stable names accepted by animator
// resources.
func AnimatorInterpolator(name string) (Interpolator, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasPrefix(normalized, "spring(") && strings.HasSuffix(normalized, ")"):
		values, err := parseInterpolatorArguments(normalized, 3)
		if err != nil {
			return nil, err
		}
		return SpringInterpolator(values[0], values[1], values[2]), nil
	case strings.HasPrefix(normalized, "cubic(") && strings.HasSuffix(normalized, ")"):
		values, err := parseInterpolatorArguments(normalized, 4)
		if err != nil {
			return nil, err
		}
		return CubicBezierInterpolator(values[0], values[1], values[2], values[3]), nil
	}
	switch normalized {
	case "", "linear", "lineartinterpolator":
		return LinearInterpolator, nil
	case "fastoutslowin":
		return FastOutSlowIn, nil
	case "fastoutlinearin":
		return FastOutLinearIn, nil
	case "linearoutslowin":
		return LinearOutSlowIn, nil
	case "decelerate":
		return DecelerateInterpolator, nil
	case "accelerate":
		return AccelerateInterpolator, nil
	case "acceleratedecelerate":
		return AccelerateDecelerateInterpolator, nil
	default:
		return nil, fmt.Errorf("view: unknown interpolator %q", name)
	}
}

func parseInterpolatorArguments(name string, count int) ([]float32, error) {
	open := strings.IndexByte(name, '(')
	inside := strings.TrimSpace(name[open+1 : len(name)-1])
	parts := strings.Split(inside, ",")
	if len(parts) != count {
		return nil, fmt.Errorf("view: interpolator %q needs %d arguments", name, count)
	}
	values := make([]float32, count)
	for index, part := range parts {
		value, err := parseFloat(part)
		if err != nil {
			return nil, fmt.Errorf("view: interpolator %q: %w", name, err)
		}
		values[index] = value
	}
	return values, nil
}

// Property identifies a stable Android-style transform property.
type Property uint8

const (
	PropertyAlpha Property = iota
	PropertyTranslationX
	PropertyTranslationY
	PropertyScaleX
	PropertyScaleY
	PropertyRotation
	PropertyElevation
	PropertySkewX
	PropertySkewY
	PropertyRotateX
	PropertyRotateY
	PropertyPerspective
)

// AutoTransition explicitly enables animation when a retained View transform
// property changes. A zero Duration uses the current Theme.Motion.Medium and a
// nil Interpolator uses FastOutSlowIn.
type AutoTransition struct {
	Enabled      bool
	Duration     time.Duration
	StartDelay   time.Duration
	Interpolator Interpolator
	Surface      bool
	Layout       bool
}

// SetAutoTransition configures transitions for Alpha, translations, scales,
// rotation and elevation. Surface enables solid background/text/border colors,
// border width and radius. Numeric filter and shadow parameters animate when
// the list shape is unchanged. Layout explicitly permits DIP width/height,
// margins and padding to relayout on every animation frame. Transform origin
// changes remain immediate because animating a pivot has no consistent visual
// meaning.
func (v *View) SetAutoTransition(config AutoTransition) *View {
	if v == nil {
		return nil
	}
	config.Duration = max(config.Duration, 0)
	config.StartDelay = max(config.StartDelay, 0)
	if config.Interpolator == nil {
		config.Interpolator = FastOutSlowIn
	}
	v.autoTransition = config
	if !config.Enabled {
		v.cancelAutoTransition()
	}
	return v
}

// AutoTransition returns the current explicit transition configuration.
func (v *View) AutoTransition() AutoTransition {
	if v == nil {
		return AutoTransition{}
	}
	return v.autoTransition
}

// PropertyName returns the canonical name used by animator resources.
func (p Property) Name() string {
	switch p {
	case PropertyAlpha:
		return "alpha"
	case PropertyTranslationX:
		return "translationX"
	case PropertyTranslationY:
		return "translationY"
	case PropertyScaleX:
		return "scaleX"
	case PropertyScaleY:
		return "scaleY"
	case PropertyRotation:
		return "rotation"
	case PropertyElevation:
		return "elevation"
	case PropertySkewX:
		return "skewX"
	case PropertySkewY:
		return "skewY"
	case PropertyRotateX:
		return "rotateX"
	case PropertyRotateY:
		return "rotateY"
	case PropertyPerspective:
		return "perspective"
	default:
		return ""
	}
}

// PropertyByName parses a canonical animator property name.
func PropertyByName(name string) (Property, error) {
	switch strings.TrimSpace(name) {
	case "alpha":
		return PropertyAlpha, nil
	case "translationX":
		return PropertyTranslationX, nil
	case "translationY":
		return PropertyTranslationY, nil
	case "scaleX":
		return PropertyScaleX, nil
	case "scaleY":
		return PropertyScaleY, nil
	case "rotation":
		return PropertyRotation, nil
	case "elevation":
		return PropertyElevation, nil
	case "skewX":
		return PropertySkewX, nil
	case "skewY":
		return PropertySkewY, nil
	case "rotateX":
		return PropertyRotateX, nil
	case "rotateY":
		return PropertyRotateY, nil
	case "perspective":
		return PropertyPerspective, nil
	default:
		return 0, fmt.Errorf("view: unsupported animator property %q", name)
	}
}

func propertyValue(v *View, property Property) float32 {
	if v == nil {
		return 0
	}
	t := v.transformSnapshot()
	switch property {
	case PropertyAlpha:
		return t.Alpha
	case PropertyTranslationX:
		return t.TranslationX
	case PropertyTranslationY:
		return t.TranslationY
	case PropertyScaleX:
		return t.ScaleX
	case PropertyScaleY:
		return t.ScaleY
	case PropertyRotation:
		return t.Rotation
	case PropertyElevation:
		return t.Elevation
	case PropertySkewX:
		return t.SkewX
	case PropertySkewY:
		return t.SkewY
	case PropertyRotateX:
		return t.RotateX
	case PropertyRotateY:
		return t.RotateY
	case PropertyPerspective:
		return t.Perspective
	default:
		return 0
	}
}

func setPropertyValue(v *View, property Property, value float32) {
	if v == nil {
		return
	}
	v.autoTransitionDepth++
	defer func() {
		if v.autoTransitionDepth > 0 {
			v.autoTransitionDepth--
		}
	}()
	t := v.transformSnapshot()
	switch property {
	case PropertyAlpha:
		t.Alpha = clampUnit(value)
	case PropertyTranslationX:
		t.TranslationX = value
	case PropertyTranslationY:
		t.TranslationY = value
	case PropertyScaleX:
		t.ScaleX = value
	case PropertyScaleY:
		t.ScaleY = value
	case PropertyRotation:
		t.Rotation = value
	case PropertyElevation:
		t.Elevation = max(value, 0)
	case PropertySkewX:
		t.SkewX = value
	case PropertySkewY:
		t.SkewY = value
	case PropertyRotateX:
		t.RotateX = value
	case PropertyRotateY:
		t.RotateY = value
	case PropertyPerspective:
		t.Perspective = max(value, 0)
	}
	v.SetTransform(t)
}

// Animator is the common lifecycle for property animators.
type Animator interface {
	Start() bool
	Cancel()
	IsRunning() bool
}

// AnimationRepeatMode selects how subsequent repetitions begin.
type AnimationRepeatMode uint8

const (
	AnimationRepeatRestart AnimationRepeatMode = iota
	AnimationRepeatReverse
)

// AnimationFillMode controls values outside the active track interval.
type AnimationFillMode uint8

const (
	// AnimationFillForwards preserves the final value, matching the original
	// animator behavior.
	AnimationFillForwards AnimationFillMode = iota
	AnimationFillNone
	AnimationFillBackwards
	AnimationFillBoth
)

// Keyframe selects one normalized time and value in an animation track.
type Keyframe struct {
	Fraction     float32
	Value        float32
	Interpolator Interpolator
}

func normalizeAnimationKeyframes(
	frames []Keyframe,
	startValue, endValue float32,
) []Keyframe {
	if len(frames) == 0 {
		return nil
	}
	normalized := append([]Keyframe(nil), frames...)
	for index := range normalized {
		normalized[index].Fraction = clampUnit(normalized[index].Fraction)
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		return normalized[i].Fraction < normalized[j].Fraction
	})
	if len(normalized) == 0 || normalized[0].Fraction > 0 {
		normalized = append([]Keyframe{{Fraction: 0, Value: startValue}}, normalized...)
	}
	if normalized[len(normalized)-1].Fraction < 1 {
		normalized = append(normalized, Keyframe{Fraction: 1, Value: endValue})
	}
	return normalized
}

type propertyTrack struct {
	target       *View
	property     Property
	apply        func(*View, float32)
	from         float32
	to           float32
	duration     time.Duration
	startDelay   time.Duration
	repeatCount  int
	repeatMode   AnimationRepeatMode
	fillMode     AnimationFillMode
	interpolator Interpolator
	keyframes    []Keyframe
}

func setTrackValue(track *propertyTrack, value float32) {
	if track == nil || track.target == nil {
		return
	}
	if track.apply != nil {
		track.apply(track.target, value)
		return
	}
	setPropertyValue(track.target, track.property, value)
}

type propertyAnimationState struct {
	handle   *AnimationHandle
	tracks   []*propertyTrack
	onEnd    func()
	onCancel func()
	finished bool
}

func (a *propertyAnimationState) clearTargetAnimators() {
	if a == nil {
		return
	}
	for _, track := range a.tracks {
		if track != nil && track.target != nil && track.target.frameAnimator == a {
			track.target.frameAnimator = nil
		}
	}
}

func (a *propertyAnimationState) AdvanceFrame(_ *View, frame FrameTime) bool {
	if a == nil || len(a.tracks) == 0 {
		return false
	}
	if a.handle != nil && a.handle.stopped.Load() {
		return false
	}
	maxEnd := time.Duration(0)
	infinite := false
	active := false
	for _, track := range a.tracks {
		if track == nil || track.target == nil {
			continue
		}
		active = true
		elapsed := frame.Elapsed - track.startDelay
		if elapsed < 0 {
			if track.fillMode == AnimationFillBackwards || track.fillMode == AnimationFillBoth {
				setTrackValue(track, propertyTrackStart(track))
			}
			end := propertyTrackEnd(track)
			if end < 0 {
				infinite = true
			} else if end > maxEnd {
				maxEnd = end
			}
			continue
		}
		if track.duration <= 0 {
			setTrackValue(track, propertyTrackEndValue(track))
			continue
		}
		end := propertyTrackEnd(track)
		if end < 0 {
			infinite = true
		} else if end > maxEnd {
			maxEnd = end
		}
		if end >= 0 && elapsed >= end-track.startDelay {
			setTrackValue(track, propertyTrackFinalValue(track))
			continue
		}
		iteration := elapsed / track.duration
		local := elapsed - iteration*track.duration
		t := clampUnit(float32(local) / float32(track.duration))
		if track.repeatMode == AnimationRepeatReverse && iteration%2 == 1 {
			t = 1 - t
		}
		setTrackValue(track, samplePropertyTrack(track, t))
	}
	if active && !infinite && frame.Elapsed >= maxEnd {
		for _, track := range a.tracks {
			if track != nil && track.target != nil {
				setTrackValue(track, propertyTrackFinalValue(track))
			}
		}
		a.finished = true
		a.clearTargetAnimators()
		if a.onEnd != nil {
			a.onEnd()
		}
		return false
	}
	return true
}

func propertyTrackStart(track *propertyTrack) float32 {
	if track == nil {
		return 0
	}
	if len(track.keyframes) > 0 {
		return samplePropertyTrack(track, 0)
	}
	return track.from
}

func propertyTrackEndValue(track *propertyTrack) float32 {
	if track == nil {
		return 0
	}
	if len(track.keyframes) > 0 {
		return samplePropertyTrack(track, 1)
	}
	return track.to
}

func propertyTrackEnd(track *propertyTrack) time.Duration {
	if track == nil {
		return 0
	}
	if track.repeatCount < 0 {
		return -1
	}
	iterations := time.Duration(track.repeatCount + 1)
	return track.startDelay + track.duration*iterations
}

func propertyTrackFinalValue(track *propertyTrack) float32 {
	if track == nil {
		return 0
	}
	reverseLast := track.repeatMode == AnimationRepeatReverse &&
		track.repeatCount >= 0 && track.repeatCount%2 == 1
	final := propertyTrackEndValue(track)
	if reverseLast {
		final = propertyTrackStart(track)
	}
	if track.fillMode == AnimationFillNone || track.fillMode == AnimationFillBackwards {
		return propertyTrackStart(track)
	}
	return final
}

func samplePropertyTrack(track *propertyTrack, progress float32) float32 {
	progress = clampUnit(progress)
	if track == nil || len(track.keyframes) == 0 {
		if track.interpolator != nil {
			progress = track.interpolator(progress)
		}
		if track == nil {
			return 0
		}
		return track.from + (track.to-track.from)*progress
	}
	frames := track.keyframes
	if progress <= frames[0].Fraction {
		return frames[0].Value
	}
	for index := 1; index < len(frames); index++ {
		if progress > frames[index].Fraction {
			continue
		}
		from := frames[index-1]
		to := frames[index]
		span := to.Fraction - from.Fraction
		local := float32(1)
		if span > 0 {
			local = (progress - from.Fraction) / span
		}
		interpolator := to.Interpolator
		if interpolator == nil {
			interpolator = track.interpolator
		}
		if interpolator != nil {
			local = interpolator(local)
		}
		return from.Value + (to.Value-from.Value)*local
	}
	return frames[len(frames)-1].Value
}

func (a *propertyAnimationState) FinishFrameAnimation(_ *View, _ AnimationFinishReason) {
	if a == nil || a.finished {
		return
	}
	for _, track := range a.tracks {
		if track != nil && track.target != nil {
			setTrackValue(track, propertyTrackEndValue(track))
		}
	}
	a.finished = true
	a.clearTargetAnimators()
	if a.onEnd != nil {
		a.onEnd()
	}
}

func startPropertyAnimation(tracks []*propertyTrack, onEnd, onCancel func()) *propertyAnimationState {
	state := &propertyAnimationState{
		handle:   &AnimationHandle{},
		tracks:   tracks,
		onEnd:    onEnd,
		onCancel: onCancel,
	}
	targets := make(map[*View]struct{})
	for _, track := range tracks {
		if track == nil || track.target == nil {
			continue
		}
		targets[track.target] = struct{}{}
	}
	for target := range targets {
		if target.Theme().Motion.Reduced {
			for _, track := range tracks {
				if track.target == target {
					setTrackValue(track, propertyTrackEndValue(track))
				}
			}
			state.finished = true
		}
	}
	if state.finished {
		for target := range targets {
			if previous, ok := target.frameAnimator.(*propertyAnimationState); ok && previous != nil {
				previous.handle.Stop()
				previous.finished = true
				previous.clearTargetAnimators()
				if previous.onCancel != nil {
					previous.onCancel()
				}
				if target.root != nil {
					target.root.stopAnimation(target, nil)
				}
			}
		}
		if onEnd != nil {
			onEnd()
		}
		return state
	}
	for target := range targets {
		if previous, ok := target.frameAnimator.(*propertyAnimationState); ok && previous != nil && previous != state {
			previous.handle.Stop()
			previous.finished = true
			previous.clearTargetAnimators()
			if previous.onCancel != nil {
				previous.onCancel()
			}
			if target.root != nil {
				target.root.stopAnimation(target, nil)
			}
		}
		target.frameAnimator = state
		if target.root == nil {
			target.animationPending = true
		} else if !target.root.startAnimation(target) {
			target.finishSkippedAnimation(false)
		}
	}
	return state
}

// PropertyValuesHolder holds one property value pair for ObjectAnimator.
type PropertyValuesHolder struct {
	Property Property
	From     float32
	To       float32
}

// ObjectAnimator animates one transform property on a View.
type ObjectAnimator struct {
	target       *View
	property     Property
	from, to     float32
	duration     time.Duration
	startDelay   time.Duration
	repeatCount  int
	repeatMode   AnimationRepeatMode
	fillMode     AnimationFillMode
	interpolator Interpolator
	keyframes    []Keyframe
	onEnd        func()
	onCancel     func()
	state        *propertyAnimationState
}

// NewObjectAnimator creates a property animation from the current value.
func NewObjectAnimator(target *View, property Property, to ...float32) *ObjectAnimator {
	animator := &ObjectAnimator{
		target: target, property: property, repeatCount: 0,
		interpolator: FastOutSlowIn,
	}
	if target != nil {
		animator.from = propertyValue(target, property)
		animator.duration = target.Theme().Motion.Medium
	}
	if len(to) > 0 {
		animator.to = to[0]
	}
	if len(to) > 1 {
		// Overload used by the documented API: NewObjectAnimator(v, prop, from, to).
		animator.from, animator.to = to[0], to[1]
	}
	return animator
}

func (a *ObjectAnimator) SetDuration(duration time.Duration) *ObjectAnimator {
	if a != nil {
		a.duration = max(duration, 0)
	}
	return a
}

func (a *ObjectAnimator) SetStartDelay(delay time.Duration) *ObjectAnimator {
	if a != nil {
		a.startDelay = max(delay, 0)
	}
	return a
}

func (a *ObjectAnimator) SetRepeatCount(count int) *ObjectAnimator {
	if a != nil {
		a.repeatCount = max(count, -1)
	}
	return a
}

// SetRepeatMode selects restart or reverse for each subsequent repetition.
func (a *ObjectAnimator) SetRepeatMode(mode AnimationRepeatMode) *ObjectAnimator {
	if a != nil {
		a.repeatMode = mode
	}
	return a
}

// SetFillMode controls whether delayed/start and completed values are held.
func (a *ObjectAnimator) SetFillMode(mode AnimationFillMode) *ObjectAnimator {
	if a != nil {
		a.fillMode = mode
	}
	return a
}

// SetKeyframes replaces the value curve. Fractions are normalized to 0..1 and
// missing endpoints inherit the current and final keyed values.
func (a *ObjectAnimator) SetKeyframes(frames ...Keyframe) *ObjectAnimator {
	if a == nil {
		return nil
	}
	if len(frames) == 0 {
		a.keyframes = nil
		return a
	}
	endValue := frames[0].Value
	endFraction := clampUnit(frames[0].Fraction)
	for _, frame := range frames[1:] {
		fraction := clampUnit(frame.Fraction)
		if fraction >= endFraction {
			endFraction = fraction
			endValue = frame.Value
		}
	}
	normalized := normalizeAnimationKeyframes(frames, a.from, endValue)
	a.keyframes = normalized
	a.to = endValue
	return a
}

// Keyframes returns a copied value curve.
func (a *ObjectAnimator) Keyframes() []Keyframe {
	if a == nil {
		return nil
	}
	return append([]Keyframe(nil), a.keyframes...)
}

func (a *ObjectAnimator) SetInterpolator(interpolator Interpolator) *ObjectAnimator {
	if a != nil {
		a.interpolator = interpolator
	}
	return a
}

func (a *ObjectAnimator) OnEnd(fn func()) *ObjectAnimator {
	if a != nil {
		a.onEnd = fn
	}
	return a
}

func (a *ObjectAnimator) OnCancel(fn func()) *ObjectAnimator {
	if a != nil {
		a.onCancel = fn
	}
	return a
}

func (a *ObjectAnimator) Duration() time.Duration {
	if a == nil {
		return 0
	}
	return a.duration
}

func (a *ObjectAnimator) Start() bool {
	if a == nil || a.target == nil {
		return false
	}
	if a.state != nil && a.IsRunning() {
		a.Cancel()
	}
	a.state = startPropertyAnimation([]*propertyTrack{{
		target: a.target, property: a.property,
		from: a.from, to: a.to, duration: a.duration,
		startDelay: a.startDelay, repeatCount: a.repeatCount,
		repeatMode: a.repeatMode, fillMode: a.fillMode,
		interpolator: a.interpolator,
		keyframes:    append([]Keyframe(nil), a.keyframes...),
	}}, a.onEnd, a.onCancel)
	return true
}

func (a *ObjectAnimator) Cancel() {
	if a == nil || a.state == nil {
		return
	}
	a.state.handle.Stop()
	if a.target != nil && a.target.root != nil {
		a.target.root.stopAnimation(a.target, nil)
	}
	a.state.clearTargetAnimators()
	if a.onCancel != nil {
		a.onCancel()
	}
	a.state.finished = true
}

func (a *ObjectAnimator) IsRunning() bool {
	return a != nil && a.state != nil && !a.state.finished && (a.target == nil || a.target.IsAnimating())
}

// ViewPropertyAnimator batches transform properties for one View.
type ViewPropertyAnimator struct {
	target       *View
	properties   map[Property]float32
	duration     time.Duration
	startDelay   time.Duration
	repeatCount  int
	repeatMode   AnimationRepeatMode
	fillMode     AnimationFillMode
	interpolator Interpolator
	onEnd        func()
	state        *propertyAnimationState
}

// Animate starts a ViewPropertyAnimator chain.
func (v *View) Animate() *ViewPropertyAnimator {
	animator := &ViewPropertyAnimator{
		target: v, properties: make(map[Property]float32),
		interpolator: FastOutSlowIn,
	}
	if v != nil {
		animator.duration = v.Theme().Motion.Medium
	}
	return animator
}

func (a *ViewPropertyAnimator) Alpha(value float32) *ViewPropertyAnimator {
	if a != nil {
		a.properties[PropertyAlpha] = value
	}
	return a
}

func (a *ViewPropertyAnimator) TranslationX(value float32) *ViewPropertyAnimator {
	if a != nil {
		a.properties[PropertyTranslationX] = value
	}
	return a
}

func (a *ViewPropertyAnimator) TranslationY(value float32) *ViewPropertyAnimator {
	if a != nil {
		a.properties[PropertyTranslationY] = value
	}
	return a
}

func (a *ViewPropertyAnimator) ScaleX(value float32) *ViewPropertyAnimator {
	if a != nil {
		a.properties[PropertyScaleX] = value
	}
	return a
}

func (a *ViewPropertyAnimator) ScaleY(value float32) *ViewPropertyAnimator {
	if a != nil {
		a.properties[PropertyScaleY] = value
	}
	return a
}

func (a *ViewPropertyAnimator) Rotation(value float32) *ViewPropertyAnimator {
	if a != nil {
		a.properties[PropertyRotation] = value
	}
	return a
}

func (a *ViewPropertyAnimator) Elevation(value float32) *ViewPropertyAnimator {
	if a != nil {
		a.properties[PropertyElevation] = value
	}
	return a
}

func (a *ViewPropertyAnimator) SetDuration(duration time.Duration) *ViewPropertyAnimator {
	if a != nil {
		a.duration = max(duration, 0)
	}
	return a
}

func (a *ViewPropertyAnimator) SetStartDelay(delay time.Duration) *ViewPropertyAnimator {
	if a != nil {
		a.startDelay = max(delay, 0)
	}
	return a
}

// SetRepeatCount sets additional repetitions; -1 repeats until cancelled.
func (a *ViewPropertyAnimator) SetRepeatCount(count int) *ViewPropertyAnimator {
	if a != nil {
		a.repeatCount = max(count, -1)
	}
	return a
}

// SetRepeatMode selects restart or reverse for subsequent repetitions.
func (a *ViewPropertyAnimator) SetRepeatMode(mode AnimationRepeatMode) *ViewPropertyAnimator {
	if a != nil {
		a.repeatMode = mode
	}
	return a
}

// SetFillMode controls values before and after the active interval.
func (a *ViewPropertyAnimator) SetFillMode(mode AnimationFillMode) *ViewPropertyAnimator {
	if a != nil {
		a.fillMode = mode
	}
	return a
}

func (a *ViewPropertyAnimator) SetInterpolator(interpolator Interpolator) *ViewPropertyAnimator {
	if a != nil {
		a.interpolator = interpolator
	}
	return a
}

func (a *ViewPropertyAnimator) WithEndAction(fn func()) *ViewPropertyAnimator {
	if a != nil {
		a.onEnd = fn
	}
	return a
}

func (a *ViewPropertyAnimator) Start() bool {
	if a == nil || a.target == nil || len(a.properties) == 0 {
		return false
	}
	tracks := make([]*propertyTrack, 0, len(a.properties))
	for property, to := range a.properties {
		tracks = append(tracks, &propertyTrack{
			target: a.target, property: property,
			from: propertyValue(a.target, property), to: to,
			duration: a.duration, startDelay: a.startDelay,
			repeatCount: a.repeatCount, repeatMode: a.repeatMode,
			fillMode:     a.fillMode,
			interpolator: a.interpolator,
		})
	}
	a.state = startPropertyAnimation(tracks, a.onEnd, nil)
	return true
}

func (a *ViewPropertyAnimator) Cancel() {
	if a == nil || a.state == nil || a.target == nil {
		return
	}
	a.state.handle.Stop()
	if a.target.root != nil {
		a.target.root.stopAnimation(a.target, nil)
	}
	a.state.clearTargetAnimators()
	a.state.finished = true
}

// AnimatorSet plays object animators together or sequentially.
type AnimatorSet struct {
	animators    []Animator
	sequential   bool
	duration     time.Duration
	interpolator Interpolator
	current      int
	running      bool
}

func NewAnimatorSet() *AnimatorSet { return &AnimatorSet{} }

func (s *AnimatorSet) PlayTogether(animators ...Animator) *AnimatorSet {
	if s != nil {
		s.animators = append(s.animators[:0], animators...)
		s.sequential = false
	}
	return s
}

func (s *AnimatorSet) PlaySequentially(animators ...Animator) *AnimatorSet {
	if s != nil {
		s.animators = append(s.animators[:0], animators...)
		s.sequential = true
	}
	return s
}

func (s *AnimatorSet) SetDuration(duration time.Duration) *AnimatorSet {
	if s == nil {
		return nil
	}
	s.duration = max(duration, 0)
	for _, animator := range s.animators {
		if object, ok := animator.(*ObjectAnimator); ok {
			object.SetDuration(duration)
		}
	}
	return s
}

func (s *AnimatorSet) SetInterpolator(interpolator Interpolator) *AnimatorSet {
	if s != nil {
		s.interpolator = interpolator
		for _, animator := range s.animators {
			if object, ok := animator.(*ObjectAnimator); ok {
				object.SetInterpolator(interpolator)
			}
		}
	}
	return s
}

func (s *AnimatorSet) Start() bool {
	if s == nil || len(s.animators) == 0 {
		return false
	}
	s.running = true
	s.current = 0
	if !s.sequential {
		for _, animator := range s.animators {
			animator.Start()
		}
		s.running = false
		return true
	}
	return s.startNext()
}

func (s *AnimatorSet) startNext() bool {
	if s == nil || s.current >= len(s.animators) {
		s.running = false
		return false
	}
	animator := s.animators[s.current]
	if object, ok := animator.(*ObjectAnimator); ok {
		previousEnd := object.onEnd
		object.OnEnd(func() {
			if previousEnd != nil {
				previousEnd()
			}
			s.current++
			s.startNext()
		})
	}
	return animator.Start()
}

func (s *AnimatorSet) Cancel() {
	if s == nil {
		return
	}
	for _, animator := range s.animators {
		animator.Cancel()
	}
	s.running = false
}

func (s *AnimatorSet) IsRunning() bool {
	return s != nil && s.running
}

// ValueAnimator drives a numeric value on display frames.
type ValueAnimator struct {
	target       *View
	from, to     float32
	duration     time.Duration
	startDelay   time.Duration
	interpolator Interpolator
	onUpdate     func(float32)
	onEnd        func()
	handle       *AnimationHandle
}

func NewValueAnimator(target *View, from, to float32) *ValueAnimator {
	animator := &ValueAnimator{target: target, from: from, to: to, interpolator: FastOutSlowIn}
	if target != nil {
		animator.duration = target.Theme().Motion.Medium
	}
	return animator
}

func (a *ValueAnimator) SetDuration(duration time.Duration) *ValueAnimator {
	if a != nil {
		a.duration = max(duration, 0)
	}
	return a
}

func (a *ValueAnimator) SetStartDelay(delay time.Duration) *ValueAnimator {
	if a != nil {
		a.startDelay = max(delay, 0)
	}
	return a
}

func (a *ValueAnimator) SetInterpolator(interpolator Interpolator) *ValueAnimator {
	if a != nil {
		a.interpolator = interpolator
	}
	return a
}

func (a *ValueAnimator) OnUpdate(fn func(float32)) *ValueAnimator {
	if a != nil {
		a.onUpdate = fn
	}
	return a
}

func (a *ValueAnimator) OnEnd(fn func()) *ValueAnimator {
	if a != nil {
		a.onEnd = fn
	}
	return a
}

func (a *ValueAnimator) Start() bool {
	if a == nil || a.target == nil {
		return false
	}
	a.handle = &AnimationHandle{}
	update := func(progress float32) {
		if a.handle != nil && a.handle.stopped.Load() {
			return
		}
		progress = clampUnit(a.interpolator(clampUnit(progress)))
		if a.onUpdate != nil {
			a.onUpdate(a.from + (a.to-a.from)*progress)
		}
	}
	finish := func() {
		update(1)
		if a.onEnd != nil {
			a.onEnd()
		}
	}
	if a.startDelay > 0 {
		// Delay is part of the same frame sequence so cancellation and pause
		// behavior match every other animator.
		a.target.frameAnimator = &delayedValueAnimator{
			handle: a.handle, delay: a.startDelay, duration: a.duration,
			update: update, finish: finish,
		}
	} else {
		a.target.frameAnimator = &frameSequence{
			handle: a.handle, duration: a.duration, update: update, finish: finish,
		}
	}
	if a.target.root == nil {
		a.target.animationPending = true
		return true
	}
	return a.target.root.startAnimation(a.target)
}

func (a *ValueAnimator) Cancel() {
	if a == nil {
		return
	}
	if a.handle != nil {
		a.handle.Stop()
	}
	if a.target != nil && a.target.root != nil {
		a.target.root.stopAnimation(a.target, nil)
	}
}

func (a *ValueAnimator) IsRunning() bool {
	return a != nil && a.target != nil && a.target.IsAnimating()
}

type delayedValueAnimator struct {
	handle   *AnimationHandle
	delay    time.Duration
	duration time.Duration
	update   func(float32)
	finish   func()
}

func (a *delayedValueAnimator) AdvanceFrame(_ *View, frame FrameTime) bool {
	if a == nil || a.handle != nil && a.handle.stopped.Load() {
		return false
	}
	if frame.Elapsed < a.delay {
		return true
	}
	if a.duration <= 0 || frame.Elapsed-a.delay >= a.duration {
		a.finish()
		return false
	}
	a.update(float32(frame.Elapsed-a.delay) / float32(a.duration))
	return true
}

func (a *delayedValueAnimator) FinishFrameAnimation(_ *View, _ AnimationFinishReason) {
	if a != nil {
		a.finish()
	}
}

// StateListAnimator selects one animator set from the current View state.
type StateListAnimator struct {
	items []stateAnimatorItem
}

type stateAnimatorItem struct {
	states map[string]bool
	tracks []animatorSpec
}

type animatorSpec struct {
	property     Property
	from, to     float32
	hasFrom      bool
	duration     time.Duration
	startDelay   time.Duration
	repeatCount  int
	repeatMode   AnimationRepeatMode
	fillMode     AnimationFillMode
	interpolator Interpolator
	keyframes    []Keyframe
}

func (a *StateListAnimator) AnimatorFor(v *View) animatorSetSpec {
	if a == nil || v == nil {
		return animatorSetSpec{}
	}
	states := map[string]bool{
		"enabled":   v.IsEnabled(),
		"hovered":   v.IsHovered(),
		"focused":   v.HasFocus(),
		"pressed":   v.IsPressed(),
		"selected":  v.IsSelected(),
		"invalid":   v.IsInvalid(),
		"read_only": v.IsReadOnly(),
		"loading":   v.IsLoading(),
	}
	for _, item := range a.items {
		match := true
		for name, want := range item.states {
			if states[name] != want {
				match = false
				break
			}
		}
		if match {
			return animatorSetSpec{tracks: item.tracks}
		}
	}
	return animatorSetSpec{}
}

type animatorSetSpec struct {
	tracks []animatorSpec
}

func (s animatorSetSpec) start(v *View) *propertyAnimationState {
	if v == nil || len(s.tracks) == 0 {
		return nil
	}
	tracks := make([]*propertyTrack, 0, len(s.tracks))
	for _, spec := range s.tracks {
		from := propertyValue(v, spec.property)
		if spec.hasFrom {
			from = spec.from
		}
		tracks = append(tracks, &propertyTrack{
			target: v, property: spec.property,
			from: from, to: spec.to, duration: spec.duration,
			startDelay: spec.startDelay, repeatCount: spec.repeatCount,
			repeatMode: spec.repeatMode, fillMode: spec.fillMode,
			interpolator: spec.interpolator,
			keyframes: normalizeAnimationKeyframes(
				spec.keyframes,
				from,
				spec.to,
			),
		})
	}
	return startPropertyAnimation(tracks, nil, nil)
}

// SetStateListAnimator installs a state-driven animator.
func (v *View) SetStateListAnimator(animator *StateListAnimator) *View {
	if v == nil {
		return nil
	}
	v.stateListAnimator = animator
	v.updateStateListAnimator()
	return v
}

func (v *View) updateStateListAnimator() {
	if v == nil || v.stateListAnimator == nil {
		return
	}
	v.stateListAnimator.AnimatorFor(v).start(v)
}

func (r *Resources) LoadStateListAnimator(name string) (*StateListAnimator, error) {
	return r.LoadStateListAnimatorFor(baseContext{}, name)
}

func (r *Resources) LoadStateListAnimatorFor(ctx Context, name string) (*StateListAnimator, error) {
	if r == nil {
		return nil, errors.New("view: resources are unavailable")
	}
	if ctx == nil {
		ctx = baseContext{}
	}
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "@animator/")
	root := r.animators["animator/"+name]
	if root == nil {
		return nil, fmt.Errorf("view: animator resource %q not found", name)
	}
	if root.tag != "selector" {
		return nil, fmt.Errorf("view: animator %q must use <selector>", name)
	}
	animator := &StateListAnimator{}
	for _, item := range root.children {
		if item.tag != "item" {
			return nil, fmt.Errorf("view: animator %q selector can only contain <item>", name)
		}
		states := make(map[string]bool)
		for _, attr := range item.attrs {
			if strings.HasPrefix(attr.name, "state_") {
				value, err := parseBool(attr.value)
				if err != nil {
					return nil, err
				}
				states[strings.TrimPrefix(attr.name, "state_")] = value
			}
		}
		specs, err := r.parseAnimatorNode(ctx, item)
		if err != nil {
			return nil, err
		}
		animator.items = append(animator.items, stateAnimatorItem{states: states, tracks: specs})
	}
	if len(animator.items) == 0 {
		return nil, fmt.Errorf("view: animator %q selector is empty", name)
	}
	if len(animator.items[len(animator.items)-1].states) != 0 {
		return nil, fmt.Errorf("view: animator %q selector needs a default item", name)
	}
	return animator, nil
}

func (r *Resources) parseAnimatorNode(ctx Context, node *xmlNode) ([]animatorSpec, error) {
	var specs []animatorSpec
	if node.tag == "set" || node.tag == "item" {
		for _, child := range node.children {
			childSpecs, err := r.parseAnimatorNode(ctx, child)
			if err != nil {
				return nil, err
			}
			specs = append(specs, childSpecs...)
		}
		return specs, nil
	}
	if node.tag != "objectAnimator" {
		return nil, fmt.Errorf("view: unsupported animator node <%s>", node.tag)
	}
	propertyName, ok := node.attr("propertyName")
	if !ok {
		return nil, errors.New("view: objectAnimator needs propertyName")
	}
	property, err := PropertyByName(propertyName)
	if err != nil {
		return nil, err
	}
	spec := animatorSpec{property: property, interpolator: FastOutSlowIn}
	if value, ok := node.attr("valueFrom"); ok {
		spec.from, err = parseAnimatorValue(value)
		if err != nil {
			return nil, err
		}
		spec.hasFrom = true
	}
	to, hasTo := node.attr("valueTo")
	if hasTo {
		spec.to, err = parseAnimatorValue(to)
		if err != nil {
			return nil, err
		}
	}
	if value, ok := node.attr("duration"); ok {
		spec.duration, err = r.animatorDurationFor(ctx, value)
		if err != nil {
			return nil, err
		}
	}
	if spec.duration <= 0 {
		spec.duration = defaultMotionScale().Medium
	}
	if value, ok := node.attr("startDelay"); ok {
		ms, err := parseFloat(value)
		if err != nil || ms < 0 {
			return nil, fmt.Errorf("invalid animator startDelay %q", value)
		}
		spec.startDelay = time.Duration(ms) * time.Millisecond
	}
	if value, ok := node.attr("repeatCount"); ok {
		if strings.EqualFold(strings.TrimSpace(value), "infinite") {
			spec.repeatCount = -1
		} else {
			count, err := parseFloat(value)
			if err != nil || count < -1 {
				return nil, fmt.Errorf("invalid animator repeatCount %q", value)
			}
			spec.repeatCount = max(int(count), -1)
		}
	}
	if value, ok := node.attr("repeatMode"); ok {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "restart":
			spec.repeatMode = AnimationRepeatRestart
		case "reverse":
			spec.repeatMode = AnimationRepeatReverse
		default:
			return nil, fmt.Errorf("invalid animator repeatMode %q", value)
		}
	}
	if value, ok := node.attr("fillMode"); ok {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "forwards":
			spec.fillMode = AnimationFillForwards
		case "none":
			spec.fillMode = AnimationFillNone
		case "backwards":
			spec.fillMode = AnimationFillBackwards
		case "both":
			spec.fillMode = AnimationFillBoth
		default:
			return nil, fmt.Errorf("invalid animator fillMode %q", value)
		}
	}
	if value, ok := node.attr("interpolator"); ok {
		spec.interpolator, err = AnimatorInterpolator(value)
		if err != nil {
			return nil, err
		}
	}
	for _, child := range node.children {
		if child.tag != "keyframe" {
			return nil, fmt.Errorf("objectAnimator cannot contain <%s>", child.tag)
		}
		fractionValue, ok := child.attr("fraction")
		if !ok {
			return nil, errors.New("keyframe needs fraction")
		}
		fractionValue = strings.TrimSpace(fractionValue)
		fraction, err := parseFloat(strings.TrimSuffix(fractionValue, "%"))
		if strings.HasSuffix(fractionValue, "%") {
			fraction /= 100
		}
		if err != nil || fraction < 0 || fraction > 1 {
			return nil, fmt.Errorf("invalid keyframe fraction %q", fractionValue)
		}
		value, ok := child.attr("value")
		if !ok {
			return nil, errors.New("keyframe needs value")
		}
		keyframeValue, err := parseAnimatorValue(value)
		if err != nil {
			return nil, err
		}
		keyframe := Keyframe{Fraction: fraction, Value: keyframeValue}
		if name, ok := child.attr("interpolator"); ok {
			keyframe.Interpolator, err = AnimatorInterpolator(name)
			if err != nil {
				return nil, err
			}
		}
		spec.keyframes = append(spec.keyframes, keyframe)
	}
	if !hasTo {
		if len(spec.keyframes) == 0 {
			return nil, errors.New("view: objectAnimator needs valueTo or keyframes")
		}
		spec.to = spec.keyframes[0].Value
		endFraction := spec.keyframes[0].Fraction
		for _, frame := range spec.keyframes[1:] {
			if frame.Fraction >= endFraction {
				endFraction = frame.Fraction
				spec.to = frame.Value
			}
		}
	}
	specs = append(specs, spec)
	return specs, nil
}

func (r *Resources) animatorDuration(value string) (time.Duration, error) {
	return r.animatorDurationFor(baseContext{}, value)
}

func (r *Resources) animatorDurationFor(ctx Context, value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if name, ok := parseThemeRef(value); ok {
		if ctx == nil {
			ctx = baseContext{}
		}
		ms, found := themeDurationMillis(resourceContextFor(ctx, r), name)
		if !found {
			return 0, fmt.Errorf("view: theme attr %q is not a duration", name)
		}
		return time.Duration(ms) * time.Millisecond, nil
	}
	ms, err := parseFloat(value)
	if err != nil || ms < 0 {
		return 0, fmt.Errorf("invalid animator duration %q", value)
	}
	return time.Duration(ms) * time.Millisecond, nil
}

func parseAnimatorValue(value string) (float32, error) {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	if strings.HasSuffix(lower, "dp") || strings.HasSuffix(lower, "dip") {
		value = value[:len(value)-2]
		if strings.HasSuffix(lower, "dip") {
			value = value[:len(value)-1]
		}
	}
	return parseFloat(value)
}
