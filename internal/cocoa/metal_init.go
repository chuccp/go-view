//go:build darwin

package cocoa

import (
	"errors"
	"os"
	"time"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

func newMetalRendererState(width, height int, scale float64, transparent bool) *metalRenderer {
	renderer := &metalRenderer{
		width:         float32(width),
		height:        float32(height),
		scale:         float32(scale),
		transparent:   transparent,
		textures:      make(map[*view.Image]*metalTexture),
		textMasks:     make(map[metalTextKey]*metalTextEntry),
		textGlyphs:    make(map[metalTextGlyphKey]*metalTextGlyph),
		textLayouts:   make(map[metalTextKey]*metalTextGlyphLayout),
		textMeasures:  make(map[metalTextKey]view.Size),
		textFallbacks: make(map[metalTextKey]*metalTexture),
		drawables:     make(map[uintptr]*metalDrawableState),
		boundsBuckets: make(map[int64][]view.Rect),
		frameStats:    parseMetalFrameStats(os.Getenv("GOUI_FRAME_STATS")),
	}
	renderer.frameCanvas.renderer = renderer
	return renderer
}

func (r *metalRenderer) initializeDevice() error {
	r.device = createMetalDevice()
	if r.device == 0 {
		return errors.New("goview: no Metal device")
	}
	r.queue = sendID(r.device, "newCommandQueue")
	if r.queue == 0 {
		return errors.New("goview: Metal command queue unavailable")
	}
	r.completion = sendObject(r.device, "newSharedEvent")
	if r.completion == 0 {
		return errors.New("goview: Metal shared completion event unavailable")
	}
	configureMetalSelectors(r)
	pipelineStart := time.Now()
	var err error
	if r.library,
		r.pipeline,
		r.shapePipeline,
		r.imagePipeline,
		r.textPipeline,
		r.sampler,
		err = sharedMetalObjects(r.device); err != nil {
		return err
	}
	metalDebug("shared Metal shaders ready in %s", time.Since(pipelineStart))
	r.shared = true
	r.initializePathPipelines()
	return nil
}

func (r *metalRenderer) initializePathPipelines() {
	pathLibrary, pathErr := newMetalLibrarySource(r.device, metalPathShaderSource)
	if pathErr != nil {
		metalDebug("Metal path shader unavailable: %v", pathErr)
		return
	}
	solid, solidErr := newMetalPathPipeline(r.device, pathLibrary, "go_ui_path_solid_fragment")
	gradient, gradientErr := newMetalPathPipeline(r.device, pathLibrary, "go_ui_path_gradient_fragment")
	if solidErr == nil && gradientErr == nil {
		r.pathLibrary = pathLibrary
		r.pathSolidPipeline = solid
		r.pathGradientPipeline = gradient
		return
	}
	if solid != 0 {
		sendID(objc.ID(solid), "release")
	}
	if gradient != 0 {
		sendID(objc.ID(gradient), "release")
	}
	sendID(objc.ID(pathLibrary), "release")
	metalDebug("Metal path pipelines unavailable: %v / %v", solidErr, gradientErr)
}

func (r *metalRenderer) initializeRenderPass(scale float64) error {
	r.pass = sendObject(uintptr(objc.ID(objc.GetClass("MTLRenderPassDescriptor"))), "renderPassDescriptor")
	if r.pass == 0 {
		return errors.New("goview: Metal render pass descriptor unavailable")
	}
	sendID(objc.ID(r.pass), "retain")
	r.attachment = sendID(sendObject(r.pass, "colorAttachments"), "objectAtIndexedSubscript:", 0)
	if r.attachment == 0 {
		return errors.New("goview: Metal color attachment unavailable")
	}
	metalSetClearColor(r.attachment, selector("setClearColor:"), metalClearColor{})
	sendID(objc.ID(r.attachment), "setStoreAction:", mtlStoreActionStore)
	r.empty = r.newTexture(1, 1, mtlPixelFormatRGBA8Unorm, []byte{0, 0, 0, 0})
	if r.empty == 0 {
		return errors.New("goview: Metal empty texture unavailable")
	}
	r.measure = newBitmapCanvas(1, 1, scale)
	if r.measure == nil {
		return errors.New("goview: CoreGraphics text measurement unavailable")
	}
	return nil
}

func (r *metalRenderer) initializeLayer(nativeView objc.ID, width, height, scale float32) error {
	r.layer = sendID(sendID(objc.ID(objc.GetClass("CAMetalLayer")), "alloc"), "init")
	if r.layer == 0 {
		return errors.New("goview: CAMetalLayer unavailable")
	}
	sendID(r.layer, "setDevice:", r.device)
	sendID(r.layer, "setPixelFormat:", mtlPixelFormatBGRA8Unorm)
	if sendID(r.layer, "respondsToSelector:", uintptr(selector("setMaximumDrawableCount:"))) != 0 {
		sendID(r.layer, "setMaximumDrawableCount:", 3)
	}
	framebufferOnly := uintptr(1)
	if os.Getenv("GOUI_METAL_DEBUG") != "" {
		framebufferOnly = 0
	}
	sendID(r.layer, "setFramebufferOnly:", framebufferOnly)
	sendID(r.layer, "setOpaque:", 0)
	sendID(r.layer, "setAutoresizingMask:", nsViewWidthSizable|nsViewHeightSizable)
	r.resize(width, height, scale)

	sendID(nativeView, "setWantsLayer:", 1)
	r.superlayer = sendID(nativeView, "layer")
	if r.superlayer == 0 {
		return errors.New("goview: NSView backing layer unavailable")
	}
	sendID(r.superlayer, "addSublayer:", r.layer)
	r.prefetcher = newMetalDrawablePrefetcher(r.layer)
	return nil
}
