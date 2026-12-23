//go:build darwin

package cocoa

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

func (r *metalRenderer) resize(width, height, scale float32) {
	if r == nil || r.layer == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if scale <= 0 {
		scale = 1
	}
	changed := r.width > 0 && r.height > 0 &&
		(r.width != width || r.height != height || r.scale != scale)
	if changed {
		if r.prefetcher != nil {
			r.prefetcher.stopAndDrain()
		}
		r.invalidateFrameSnapshot()
		r.drawables = make(map[uintptr]*metalDrawableState)
		r.damage = nil
		r.generation = 0
		r.paintedFrames = 0
	}
	r.width = width
	r.height = height
	r.scale = scale
	// The layer exists before NSView is attached to its NSWindow. Keep syncing
	// geometry on every draw; skipping when dimensions match can leave the
	// detached layer without a drawable after attachment.
	metalSetFloat(r.layer, selector("setContentsScale:"), float64(scale))
	metalSetSize(r.layer, selector("setDrawableSize:"), nsSize{
		Width:  float64(width * scale),
		Height: float64(height * scale),
	})
	metalSetRect(r.layer, selector("setFrame:"), nsRect{
		Size: nsSize{Width: float64(width), Height: float64(height)},
	})
	if changed && r.prefetcher != nil {
		r.prefetcher.start()
	}
	frame := objc.Send[nsRect](objc.ID(r.layer), selector("frame"))
	drawableSize := objc.Send[nsSize](objc.ID(r.layer), selector("drawableSize"))
	metalDebug(
		"layer frame=%vx%v drawable=%vx%v superlayer=%x",
		frame.Size.Width,
		frame.Size.Height,
		drawableSize.Width,
		drawableSize.Height,
		r.superlayer,
	)
}

func (r *metalRenderer) Render(host system.Host) {
	if r == nil || r.queue == 0 {
		return
	}
	withMetalPool(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		defer r.releaseFramePathTextures()
		sample := metalFrameSample{
			culled:  r.culledDraws,
			split:   r.splitDraws,
			started: time.Now(),
		}
		if r.frameStats.enabled {
			r.renderFrame++
			sample.frame = r.renderFrame
			defer func() {
				sample.culled = r.culledDraws - sample.culled
				sample.split = r.splitDraws - sample.split
				r.logFrame(sample)
			}()
		}
		r.refreshSpecializedPipelines()
		drawable := r.acquireDrawable()
		metalDebug("render layer=%x drawable=%x size=%vx%v scale=%v", r.layer, drawable, r.width, r.height, r.scale)
		if drawable == 0 {
			return
		}
		sample.drawable = time.Since(sample.started)
		r.renderDrawable(host, drawable, &sample)
	})
}

func (r *metalRenderer) acquireDrawable() uintptr {
	if r.prefetcher != nil {
		return r.prefetcher.take()
	}
	return sendObject(r.layer, "nextDrawable")
}

func (r *metalRenderer) renderDrawable(host system.Host, drawable uintptr, sample *metalFrameSample) {
	defer r.prefetcher.prefetch()
	if r.prefetcher != nil {
		defer sendID(objc.ID(drawable), "release")
	}
	target := sendRet0(drawable, r.selDrawableTexture)
	if target == 0 {
		return
	}
	drawableState := r.drawables[target]
	known := drawableState != nil
	pending, pendingFull, hasPending := r.pendingDamage(drawableState)
	needsContent := !r.paintedFramesSet()
	if provider, ok := host.(system.PaintStateProvider); ok {
		needsContent = needsContent || provider.NeedsPaint()
	} else {
		needsContent = true
	}
	if !needsContent && known && !hasPending {
		if r.present(drawable) {
			r.presentReuse++
			sample.presentReused = true
			metalDebug("present reused drawable=%x generation=%d", target, r.generation)
		}
		return
	}
	if !needsContent && r.snapshot.valid {
		r.renderSnapshotReuse(drawable, target, drawableState, sample)
		return
	}
	r.renderContent(host, drawable, target, known, pending, pendingFull, hasPending, needsContent, sample)
}

func (r *metalRenderer) renderSnapshotReuse(
	drawable, target uintptr,
	drawableState *metalDrawableState,
	sample *metalFrameSample,
) {
	encodeStarted := time.Now()
	r.encode(drawable, target, true, r.snapshot.commands, r.snapshot.instances)
	sample.encode = time.Since(encodeStarted)
	sample.groups = r.lastFrameGroups
	if drawableState == nil {
		drawableState = &metalDrawableState{}
		r.drawables[target] = drawableState
	}
	drawableState.appliedGeneration = r.generation
	r.snapshotReuse++
	sample.snapshotReused = true
	r.compactDamage()
	metalDebug("frame snapshot reused drawable=%x commands=%d generation=%d", target, len(r.snapshot.commands), r.generation)
}

func (r *metalRenderer) renderContent(
	host system.Host,
	drawable, target uintptr,
	known bool,
	pending []view.Rect,
	pendingFull, hasPending, needsContent bool,
	sample *metalFrameSample,
) {
	canvas := r.paintFrameContent(host, known, needsContent, pending, pendingFull, hasPending, sample)
	if len(canvas.commands) == 0 {
		r.clearEmptyFrame(drawable, target, known)
		return
	}
	r.encodePaintedFrame(drawable, target, known, canvas, needsContent, sample)
	r.compactDamage()
	r.trimTextures()
	r.debugFrameStats()
}

func (r *metalRenderer) paintFrameContent(
	host system.Host,
	known, needsContent bool,
	pending []view.Rect,
	pendingFull, hasPending bool,
	sample *metalFrameSample,
) *metalWindowCanvas {
	r.frameCanvas = metalWindowCanvas{
		renderer:     r,
		state:        metalCanvasState{clip: view.Rect{Right: r.width, Bottom: r.height}},
		allowPartial: known && needsContent && !r.transparent,
		pending:      pending,
		pendingFull:  pendingFull,
		hasPending:   hasPending,
		commands:     r.frameCanvas.commands[:0],
		instances:    r.frameCanvas.instances[:0],
	}
	canvas := &r.frameCanvas
	viewStarted := time.Now()
	host.Paint(canvas)
	viewWall := time.Since(viewStarted)
	sample.view = viewWall
	if provider, ok := host.(system.PaintTimingProvider); ok {
		timing := provider.LastPaintTiming()
		sample.layout = timing.Layout
		sample.view = timing.Draw
	}
	if provider, ok := host.(system.FrameTelemetryProvider); ok {
		telemetry := provider.LastFrameTelemetry()
		metalDebug(
			"telemetry layout=%s record=%s assemble=%s replay=%s nodes=%d/%d damage=%.2f%% jank=%v",
			telemetry.Layout,
			telemetry.Record,
			telemetry.Assemble,
			telemetry.Replay,
			telemetry.RecordedNodes,
			telemetry.ReusedNodes,
			telemetry.DamageRatio*100,
			telemetry.Jank,
		)
	}
	r.paintedFrames++
	r.flushLayerRenders()
	metalDebug("paint commands=%d", len(canvas.commands))
	return canvas
}

func (r *metalRenderer) clearEmptyFrame(drawable, target uintptr, known bool) {
	if !r.transparent || !r.clearDrawable(drawable, target) {
		return
	}
	r.generation++
	r.damage = append(r.damage, metalDamage{
		generation: r.generation,
		full:       true,
	})
	var drawableState *metalDrawableState
	if !known {
		drawableState = &metalDrawableState{}
		r.drawables[target] = drawableState
	} else {
		drawableState = r.drawables[target]
	}
	drawableState.appliedGeneration = r.generation
	r.invalidateFrameSnapshot()
	r.compactDamage()
}

func (r *metalRenderer) encodePaintedFrame(
	drawable, target uintptr,
	known bool,
	canvas *metalWindowCanvas,
	needsContent bool,
	sample *metalFrameSample,
) {
	cullStarted := time.Now()
	commands, instances := r.reorderFrame(canvas.commands, canvas.instances)
	commands, instances = r.splitOccludedFrame(commands, instances, r.scale)
	damage, full := canvas.frameDamage()
	paintFull := full
	changed := needsContent
	if r.transparent {
		damage, full = nil, true
	}
	if needsContent && full && r.snapshot.valid && !canvas.explicitDirty && !r.transparent {
		diff, same := compareMetalFrames(
			r.snapshot.commands,
			r.snapshot.instances,
			commands,
			instances,
			r.scale,
		)
		if same {
			changed = false
		} else {
			damage, full = diff, false
		}
	}
	sample.cull = time.Since(cullStarted)
	sample.changed = changed
	encodeStarted := time.Now()
	r.encode(drawable, target, !known || paintFull || r.transparent, commands, instances)
	sample.encode = time.Since(encodeStarted)
	sample.groups = r.lastFrameGroups
	metalDebug("frame damage regions=%d full=%v changed=%v", len(damage), full, changed)
	if changed {
		r.generation++
		r.damage = append(r.damage, metalDamage{
			generation: r.generation,
			rects:      append([]view.Rect(nil), damage...),
			full:       full,
		})
	}
	var drawableState *metalDrawableState
	if !known {
		drawableState = &metalDrawableState{}
		r.drawables[target] = drawableState
	} else {
		drawableState = r.drawables[target]
	}
	drawableState.appliedGeneration = r.generation
	if paintFull {
		r.captureFrameSnapshot(commands, instances)
	} else {
		r.invalidateFrameSnapshot()
	}
}

func (r *metalRenderer) debugFrameStats() {
	metalDebug(
		"cache stats textures=%d atlases=%d glyphs=%d layouts=%d masks=%d bytes=%d instanceReuse=%d snapshotReuse=%d presentReuse=%d layerBatches=%d culled=%d split=%d painted=%d",
		len(r.textures),
		len(r.textAtlases),
		len(r.textGlyphs),
		len(r.textLayouts),
		len(r.textMasks),
		r.textureBytes,
		r.instanceReuse,
		r.snapshotReuse,
		r.presentReuse,
		r.layerBatches,
		r.culledDraws,
		r.splitDraws,
		r.paintedFrames,
	)
	if os.Getenv("GOUI_METAL_DEBUG") != "" {
		r.debugTextAtlases()
	}
}

func (r *metalRenderer) paintedFramesSet() bool {
	return r != nil && r.paintedFrames > 0
}

// clearDrawable presents a fully transparent frame when the view tree emits no
// drawing commands. Normal encode requires at least one instance.
func (r *metalRenderer) clearDrawable(drawable, target uintptr) bool {
	if r == nil || r.queue == 0 || r.pass == 0 || r.attachment == 0 || drawable == 0 || target == 0 {
		return false
	}
	send1(r.attachment, r.selTarget, target)
	send1(r.attachment, r.selLoad, mtlLoadActionClear)
	commandBuffer := sendRet0(r.queue, r.selCommandBuffer)
	if commandBuffer == 0 {
		return false
	}
	encoder := sendRet1(commandBuffer, r.selEncoder, r.pass)
	if encoder == 0 {
		return false
	}
	send0(encoder, r.selEnd)
	send1(commandBuffer, r.selPresent, drawable)
	send0(commandBuffer, r.selCommit)
	return true
}

func (r *metalRenderer) present(drawable uintptr) bool {
	commandBuffer := sendRet0(r.queue, r.selCommandBuffer)
	if commandBuffer == 0 {
		return false
	}
	send1(commandBuffer, r.selPresent, drawable)
	send0(commandBuffer, r.selCommit)
	return true
}

func (r *metalRenderer) nextCompletionValue() uintptr {
	r.completionSeq++
	return uintptr(r.completionSeq)
}

func (r *metalRenderer) waitBufferSlot(slot int) bool {
	if r == nil || r.completion == 0 || slot < 0 || slot >= len(r.bufferSignals) {
		return true
	}
	value := r.bufferSignals[slot]
	if value == 0 {
		return true
	}
	waited := sendObject(
		r.completion,
		"waitUntilSignaledValue:timeoutMS:",
		uintptr(value),
		5000,
	)
	if waited == 0 {
		metalDebug("buffer slot %d timed out waiting for completion %d", slot, value)
	}
	return waited != 0
}

func (r *metalRenderer) signalCompletion(commandBuffer, value uintptr) {
	if r == nil || r.completion == 0 || commandBuffer == 0 || value == 0 {
		return
	}
	send2(commandBuffer, r.selSignal, r.completion, value)
}

func (r *metalRenderer) captureFrameSnapshot(commands []metalCommand, instances []metalInstance) {
	if r == nil {
		return
	}
	if r.prefetcher != nil {
		r.prefetcher.stopAndDrain()
		r.prefetcher = nil
	}
	r.invalidateFrameSnapshot()
	r.snapshot.commands = append(r.snapshot.commands[:0], commands...)
	r.snapshot.instances = append(r.snapshot.instances[:0], instances...)
	seen := make(map[uintptr]struct{}, len(r.snapshot.textures))
	for _, command := range commands {
		if command.texture == 0 {
			continue
		}
		if _, ok := seen[command.texture]; ok {
			continue
		}
		seen[command.texture] = struct{}{}
		sendID(objc.ID(command.texture), "retain")
		r.snapshot.textures = append(r.snapshot.textures, command.texture)
	}
	r.snapshot.valid = true
}

func (r *metalRenderer) invalidateFrameSnapshot() {
	if r == nil {
		return
	}
	for _, texture := range r.snapshot.textures {
		if texture != 0 {
			sendID(objc.ID(texture), "release")
		}
	}
	r.snapshot.textures = r.snapshot.textures[:0]
	r.snapshot.commands = r.snapshot.commands[:0]
	r.snapshot.instances = r.snapshot.instances[:0]
	r.snapshot.valid = false
}

func (r *metalRenderer) debugTextAtlases() {
	for index, atlas := range r.textAtlases {
		pixels := make([]byte, textAtlasWidth*textAtlasHeight)
		metalGetBytes(
			atlas.texture.texture,
			selector("getBytes:bytesPerRow:fromRegion:mipmapLevel:"),
			unsafe.Pointer(&pixels[0]),
			textAtlasWidth,
			metalRegion{W: textAtlasWidth, H: textAtlasHeight, D: 1},
			0,
		)
		img := &image.Gray{Pix: pixels, Stride: textAtlasWidth, Rect: image.Rect(0, 0, textAtlasWidth, textAtlasHeight)}
		file, err := os.Create(fmt.Sprintf("/tmp/go-view-text-atlas-%d.png", index))
		if err == nil {
			_ = png.Encode(file, img)
			_ = file.Close()
		}
	}
}

func (r *metalRenderer) encode(
	drawable, target uintptr,
	clear bool,
	commands []metalCommand,
	instances []metalInstance,
) {
	if len(commands) == 0 {
		metalDebug("encode skipped: no commands")
		return
	}
	metalDebug("encode target=%x commands=%d", target, len(commands))
	pass := r.pass
	if pass == 0 {
		return
	}
	attachment := r.attachment
	send1(attachment, r.selTarget, target)
	loadAction := uintptr(1)
	if clear {
		loadAction = mtlLoadActionClear
	}
	send1(attachment, r.selLoad, loadAction)

	commandBuffer := sendRet0(r.queue, r.selCommandBuffer)
	if commandBuffer == 0 {
		return
	}
	encoder := sendRet1(commandBuffer, r.selEncoder, pass)
	if encoder == 0 {
		return
	}
	send2(encoder, r.selSampler, r.sampler, 0)
	size := metalFloat2{Width: r.width * r.scale, Height: r.height * r.scale}
	send3(encoder, r.selVertexBytes, uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size), 1)
	instanceBytes := unsafe.Slice((*byte)(unsafe.Pointer(&instances[0])), len(instances)*int(unsafe.Sizeof(metalInstance{})))
	completionValue := r.nextCompletionValue()
	buffer := r.instanceBuffer(instanceBytes, completionValue)
	if buffer == 0 {
		send0(encoder, r.selEnd)
		return
	}
	send3(encoder, r.selVertexBuf, buffer, 0, 0)
	send3(encoder, r.selFragBuf, buffer, 0, 0)
	r.encodeDrawGroups(encoder, commands, instances)
	send0(encoder, r.selEnd)
	r.signalCompletion(commandBuffer, completionValue)
	send1(commandBuffer, r.selPresent, drawable)
	send0(commandBuffer, r.selCommit)
	if os.Getenv("GOUI_METAL_DEBUG") != "" {
		r.debugCommandBuffer(target, commandBuffer)
	}
}

func (r *metalRenderer) encodeDrawGroups(
	encoder uintptr,
	commands []metalCommand,
	instances []metalInstance,
) {
	activePipeline := uintptr(0)
	groups := r.drawGroups(commands, instances)
	r.lastFrameGroups = len(groups)
	for _, group := range groups {
		pipeline := r.pipelineFor(group.class)
		if pipeline != activePipeline {
			send1(encoder, r.selPipeline, pipeline)
			activePipeline = pipeline
		}
		texture := group.texture
		if texture == 0 {
			texture = r.empty
		}
		send2(encoder, r.selTexture, texture, 0)
		send5(
			encoder,
			r.selDraw,
			mtlPrimitiveTriangleStrip,
			0,
			4,
			group.count,
			group.start,
		)
	}
}

func (r *metalRenderer) debugCommandBuffer(target, commandBuffer uintptr) {
	sendObject(commandBuffer, "waitUntilCompleted")
	status := sendObject(commandBuffer, "status")
	commandError := sendObject(commandBuffer, "error")
	metalDebug("command buffer status=%d error=%s", status, nsErrorDescription(commandError))
	width := uint(r.width * r.scale)
	height := uint(r.height * r.scale)
	pixels := make([]byte, width*height*4)
	metalGetBytes(
		target,
		selector("getBytes:bytesPerRow:fromRegion:mipmapLevel:"),
		unsafe.Pointer(&pixels[0]),
		width*4,
		metalRegion{W: width, H: height, D: 1},
		0,
	)
	nonZero := 0
	for i := 3; i < len(pixels); i += 4 {
		if pixels[i] != 0 {
			nonZero++
		}
	}
	center := (height/2*width + width/2) * 4
	metalDebug("target alpha pixels=%d center=%v", nonZero, pixels[center:center+4])
}

func (r *metalRenderer) queueLayerTexture(
	target uintptr,
	width, height uint32,
	commands []metalCommand,
	instances []metalInstance,
) bool {
	if r == nil || target == 0 || len(commands) == 0 || len(instances) == 0 {
		return false
	}
	r.pendingLayers = append(r.pendingLayers, metalLayerRender{
		target:    target,
		width:     width,
		height:    height,
		commands:  commands,
		instances: instances,
	})
	return true
}
