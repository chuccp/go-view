//go:build darwin

package cocoa

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ebitengine/purego/objc"
)

func rendererPreference() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("GOUI_RENDERER")))
}

func metalDebug(format string, args ...any) {
	if os.Getenv("GOUI_METAL_DEBUG") != "" {
		fmt.Fprintf(os.Stderr, "goview metal: "+format+"\n", args...)
	}
}

func parseMetalFrameStats(value string) metalFrameStatsConfig {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "0", "false", "off", "no":
		return metalFrameStatsConfig{}
	case "1", "true", "on", "yes":
		return metalFrameStatsConfig{enabled: true, threshold: 8 * time.Millisecond}
	case "all":
		return metalFrameStatsConfig{enabled: true}
	}
	ms, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || ms < 0 {
		return metalFrameStatsConfig{enabled: true, threshold: 8 * time.Millisecond}
	}
	return metalFrameStatsConfig{
		enabled:   true,
		threshold: time.Duration(ms * float64(time.Millisecond)),
	}
}

func (r *metalRenderer) logFrame(sample metalFrameSample) {
	if r == nil || !r.frameStats.enabled {
		return
	}
	sample.total = time.Since(sample.started)
	if sample.total < r.frameStats.threshold {
		return
	}
	ms := func(value time.Duration) string {
		return strconv.FormatFloat(value.Seconds()*1000, 'f', 3, 64)
	}
	path := "view"
	if sample.presentReused {
		path = "present"
	} else if sample.snapshotReused {
		path = "snapshot"
	}
	fmt.Fprintf(
		os.Stderr,
		"goview: frame %d %.3f ms: layout %s, view %s, drawable %s, cull/diff %s, encode %s, other %s; path=%s groups=%d changed=%v culled=%d split=%d\n",
		sample.frame,
		sample.total.Seconds()*1000,
		ms(sample.layout),
		ms(sample.view),
		ms(sample.drawable),
		ms(sample.cull),
		ms(sample.encode),
		ms(sample.total-sample.layout-sample.view-sample.drawable-sample.cull-sample.encode),
		path,
		sample.groups,
		sample.changed,
		sample.culled,
		sample.split,
	)
}

func tryMetalRenderer(
	view objc.ID,
	width, height int,
	scale float64,
	transparent bool,
) (*metalRenderer, error) {
	mode := rendererPreference()
	if mode == "cpu" || mode == "gdi" || mode == "software" {
		return nil, nil
	}
	renderer, err := newMetalRenderer(view, width, height, scale, transparent)
	if err != nil && mode == "gpu" {
		return nil, fmt.Errorf("goview: Metal renderer unavailable: %w", err)
	}
	return renderer, err
}

func newMetalRenderer(
	nativeView objc.ID,
	width, height int,
	scale float64,
	transparent bool,
) (renderer *metalRenderer, err error) {
	if nativeView == 0 || width <= 0 || height <= 0 {
		return nil, errors.New("goview: invalid Metal view")
	}
	if err := ensureMetalRuntime(); err != nil {
		return nil, err
	}
	if scale <= 0 {
		scale = 1
	}
	renderer = newMetalRendererState(width, height, scale, transparent)
	defer func() {
		if err != nil {
			renderer.release()
			renderer = nil
		}
	}()
	if err = renderer.initializeDevice(); err != nil {
		return nil, err
	}
	if err = renderer.initializeRenderPass(scale); err != nil {
		return nil, err
	}
	if err = renderer.initializeLayer(nativeView, float32(width), float32(height), float32(scale)); err != nil {
		return nil, err
	}
	return renderer, nil
}
