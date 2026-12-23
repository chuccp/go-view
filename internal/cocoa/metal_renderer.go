//go:build darwin

package cocoa

import (
	"bytes"
	"math"
	"unsafe"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

func (r *metalRenderer) flushLayerRenders() bool {
	if r == nil || len(r.pendingLayers) == 0 {
		return true
	}
	totalInstances := 0
	for i := range r.pendingLayers {
		r.pendingLayers[i].base = uintptr(totalInstances)
		totalInstances += len(r.pendingLayers[i].instances)
	}
	combined := r.layerInstances[:0]
	if cap(combined) < totalInstances {
		combined = make([]metalInstance, 0, totalInstances)
	}
	for _, layer := range r.pendingLayers {
		combined = append(combined, layer.instances...)
	}
	r.layerInstances = combined
	instanceBytes := unsafe.Slice(
		(*byte)(unsafe.Pointer(&combined[0])),
		len(combined)*int(unsafe.Sizeof(metalInstance{})),
	)
	pass := r.pass
	if pass == 0 {
		r.clearPendingLayers()
		return false
	}
	commandBuffer := sendRet0(r.queue, r.selCommandBuffer)
	if commandBuffer == 0 {
		r.clearPendingLayers()
		return false
	}
	completionValue := r.nextCompletionValue()
	buffer := r.instanceBuffer(instanceBytes, completionValue)
	if buffer == 0 {
		r.clearPendingLayers()
		return false
	}
	layerCount := len(r.pendingLayers)
	for _, layer := range r.pendingLayers {
		attachment := r.attachment
		send1(attachment, r.selTarget, layer.target)
		send1(attachment, r.selLoad, mtlLoadActionClear)
		encoder := sendRet1(commandBuffer, r.selEncoder, pass)
		if encoder == 0 {
			r.signalCompletion(commandBuffer, completionValue)
			send0(commandBuffer, r.selCommit)
			r.clearPendingLayers()
			return false
		}
		send2(encoder, r.selSampler, r.sampler, 0)
		size := metalFloat2{Width: float32(layer.width), Height: float32(layer.height)}
		send3(encoder, r.selVertexBytes, uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size), 1)
		send3(encoder, r.selVertexBuf, buffer, 0, 0)
		send3(encoder, r.selFragBuf, buffer, 0, 0)
		activePipeline := uintptr(0)
		for _, group := range r.drawGroups(layer.commands, layer.instances) {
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
				layer.base+group.start,
			)
		}
		send0(encoder, r.selEnd)
	}
	r.signalCompletion(commandBuffer, completionValue)
	send0(commandBuffer, r.selCommit)
	r.layerBatches++
	metalDebug("layer batch layers=%d instances=%d", layerCount, totalInstances)
	r.clearPendingLayers()
	return true
}

func (r *metalRenderer) clearPendingLayers() {
	if r == nil {
		return
	}
	clear(r.pendingLayers)
	r.pendingLayers = r.pendingLayers[:0]
}

func (r *metalRenderer) instanceBuffer(source []byte, completion uintptr) uintptr {
	if r == nil || r.device == 0 || len(source) == 0 {
		return 0
	}
	if r.instanceBuf != 0 && bytes.Equal(source, r.instanceData) {
		r.instanceReuse++
		if r.instanceSlot >= 0 && r.instanceSlot < len(r.bufferSignals) {
			r.bufferSignals[r.instanceSlot] = uint64(completion)
		}
		return r.instanceBuf
	}
	slot := r.bufferSlot
	r.bufferSlot = (r.bufferSlot + 1) % len(r.buffers)
	if !r.waitBufferSlot(slot) {
		return 0
	}
	if r.buffers[slot] == 0 || r.bufferSizes[slot] < len(source) {
		if r.buffers[slot] != 0 {
			if r.instanceBuf == r.buffers[slot] {
				r.instanceBuf = 0
				r.instanceData = r.instanceData[:0]
			}
			sendID(objc.ID(r.buffers[slot]), "release")
		}
		size := 1
		for size < len(source) {
			size <<= 1
		}
		buffer := sendID(objc.ID(r.device), "newBufferWithLength:options:", uintptr(size), mtlStorageModeShared)
		if buffer == 0 {
			return 0
		}
		r.buffers[slot] = buffer
		r.bufferSizes[slot] = size
	}
	contents := metalContents(r.buffers[slot], selector("contents"))
	if contents == nil {
		r.instanceBuf = 0
		r.instanceData = r.instanceData[:0]
		return 0
	}
	copy(unsafe.Slice((*byte)(contents), len(source)), source)
	r.instanceData = append(r.instanceData[:0], source...)
	r.instanceBuf = r.buffers[slot]
	r.instanceSlot = slot
	r.bufferSignals[slot] = uint64(completion)
	return r.buffers[slot]
}

func (r *metalRenderer) drawGroups(commands []metalCommand, instances []metalInstance) []metalDrawGroup {
	if r == nil {
		return nil
	}
	r.groups = r.groups[:0]
	for start := 0; start < len(commands); {
		end := start + 1
		texture := commands[start].texture
		class := metalDrawClassOf(instances[start])
		for end < len(commands) && commands[end].texture == texture {
			if current := metalDrawClassOf(instances[end]); current != class {
				class = metalDrawMixed
			}
			end++
		}
		r.groups = append(r.groups, metalDrawGroup{
			texture: texture,
			start:   uintptr(start),
			count:   uintptr(end - start),
			class:   class,
		})
		start = end
	}
	return r.groups
}

func metalDrawClassOf(inst metalInstance) metalDrawClass {
	switch mode := inst.params[0]; {
	case mode >= 3.5:
		return metalDrawMixed
	case mode > 2.5:
		return metalDrawText
	case mode < 1.5:
		return metalDrawShape
	case mode <= 2.5:
		return metalDrawImage
	default:
		return metalDrawMixed
	}
}

func (r *metalRenderer) pipelineFor(class metalDrawClass) uintptr {
	var pipeline uintptr
	switch class {
	case metalDrawShape:
		pipeline = r.shapePipeline
	case metalDrawImage:
		pipeline = r.imagePipeline
	case metalDrawText:
		pipeline = r.textPipeline
	}
	if pipeline != 0 {
		return pipeline
	}
	return r.pipeline
}

func (r *metalRenderer) refreshSpecializedPipelines() {
	if r == nil {
		return
	}
	metalObjectCacheMu.Lock()
	cached, ok := metalObjectCache[r.device]
	metalObjectCacheMu.Unlock()
	if !ok || cached.library != r.library {
		return
	}
	if cached.shapePipeline != 0 {
		r.shapePipeline = cached.shapePipeline
	}
	if cached.imagePipeline != 0 {
		r.imagePipeline = cached.imagePipeline
	}
	if cached.textPipeline != 0 {
		r.textPipeline = cached.textPipeline
	}
}

func (r *metalRenderer) cullFrame(
	commands []metalCommand,
	instances []metalInstance,
) ([]metalCommand, []metalInstance) {
	if r == nil || len(commands) == 0 || len(commands) != len(instances) {
		return commands, instances
	}
	r.markOccluded(commands, instances)
	write := 0
	for i := range commands {
		if !r.cullFlags[i] {
			continue
		}
		commands[write] = commands[i]
		instances[write] = instances[i]
		write++
	}
	return commands[:write], instances[:write]
}

func (r *metalRenderer) reorderFrame(
	commands []metalCommand,
	instances []metalInstance,
) ([]metalCommand, []metalInstance) {
	if r == nil || len(commands) == 0 || len(commands) != len(instances) {
		return commands, instances
	}
	for key := range r.boundsBuckets {
		r.boundsBuckets[key] = r.boundsBuckets[key][:0]
	}
	r.keepOrder = r.keepOrder[:0]
	r.deferOrder = r.deferOrder[:0]
	for i := len(commands) - 1; i >= 0; i-- {
		visible := metalInstanceVisibleBounds(instances[i])
		if metalRectEmpty(visible) {
			continue
		}
		if commands[i].texture != 0 && !r.boundsOverlap(visible) {
			r.deferOrder = append(r.deferOrder, i)
		} else {
			r.keepOrder = append(r.keepOrder, i)
			r.addBounds(visible)
		}
	}
	if len(r.deferOrder) == 0 {
		return commands, instances
	}
	outCommands := r.reorderedCommands[:0]
	outInstances := r.reorderedInstances[:0]
	if cap(outCommands) < len(commands) {
		outCommands = make([]metalCommand, 0, len(commands))
	}
	if cap(outInstances) < len(instances) {
		outInstances = make([]metalInstance, 0, len(instances))
	}
	for i := len(r.keepOrder) - 1; i >= 0; i-- {
		index := r.keepOrder[i]
		outCommands = append(outCommands, commands[index])
		outInstances = append(outInstances, instances[index])
	}
	for i := len(r.deferOrder) - 1; i >= 0; i-- {
		index := r.deferOrder[i]
		outCommands = append(outCommands, commands[index])
		outInstances = append(outInstances, instances[index])
	}
	r.reorderedCommands = outCommands
	r.reorderedInstances = outInstances
	return outCommands, outInstances
}

const metalBoundsCell = 64

func metalBoundsKey(x, y int) int64 {
	return int64(x)<<32 | int64(uint32(y))
}

func (r *metalRenderer) addBounds(rect view.Rect) {
	left := int(math.Floor(float64(rect.Left) / metalBoundsCell))
	top := int(math.Floor(float64(rect.Top) / metalBoundsCell))
	right := int(math.Floor(float64(rect.Right-0.001) / metalBoundsCell))
	bottom := int(math.Floor(float64(rect.Bottom-0.001) / metalBoundsCell))
	for x := left; x <= right; x++ {
		for y := top; y <= bottom; y++ {
			key := metalBoundsKey(x, y)
			r.boundsBuckets[key] = append(r.boundsBuckets[key], rect)
		}
	}
}

func (r *metalRenderer) boundsOverlap(rect view.Rect) bool {
	left := int(math.Floor(float64(rect.Left) / metalBoundsCell))
	top := int(math.Floor(float64(rect.Top) / metalBoundsCell))
	right := int(math.Floor(float64(rect.Right-0.001) / metalBoundsCell))
	bottom := int(math.Floor(float64(rect.Bottom-0.001) / metalBoundsCell))
	for x := left; x <= right; x++ {
		for y := top; y <= bottom; y++ {
			for _, later := range r.boundsBuckets[metalBoundsKey(x, y)] {
				if rect.Left < later.Right && later.Left < rect.Right &&
					rect.Top < later.Bottom && later.Top < rect.Bottom {
					return true
				}
			}
		}
	}
	return false
}

func (r *metalRenderer) markOccluded(commands []metalCommand, instances []metalInstance) {
	if cap(r.cullFlags) < len(commands) {
		r.cullFlags = make([]bool, len(commands))
	} else {
		r.cullFlags = r.cullFlags[:len(commands)]
		for i := range r.cullFlags {
			r.cullFlags[i] = false
		}
	}
	r.occluders = r.occluders[:0]
	for i := len(commands) - 1; i >= 0; i-- {
		visible := metalInstanceVisibleBounds(instances[i])
		if metalRectEmpty(visible) {
			continue
		}
		occluded := false
		for _, occluder := range r.occluders {
			if metalRectContains(occluder.rect, visible) {
				occluded = true
				break
			}
		}
		if occluded {
			r.culledDraws++
			continue
		}
		r.cullFlags[i] = true
		if occluder, ok := metalOccluderBounds(instances[i]); ok {
			r.addOccluder(occluder, i)
		}
	}
}

const maxMetalOccluders = 8

const (
	maxMetalOcclusionParts = 8
	metalSplitMinArea      = 128 * 128
)

func (r *metalRenderer) splitOccludedFrame(
	commands []metalCommand,
	instances []metalInstance,
	scale float32,
) ([]metalCommand, []metalInstance) {
	if r == nil || len(commands) == 0 || len(commands) != len(instances) {
		return commands, instances
	}
	r.markOccluded(commands, instances)
	outCommands := r.splitCommands[:0]
	outInstances := r.splitInstances[:0]
	if cap(outCommands) < len(commands) {
		outCommands = make([]metalCommand, 0, len(commands))
	}
	if cap(outInstances) < len(instances) {
		outInstances = make([]metalInstance, 0, len(instances))
	}
	if scale <= 0 {
		scale = 1
	}
	for i := range commands {
		if !r.cullFlags[i] {
			continue
		}
		visible := metalInstanceVisibleBounds(instances[i])
		if metalRectArea(visible) < metalSplitMinArea || len(r.occluders) == 0 {
			outCommands = append(outCommands, commands[i])
			outInstances = append(outInstances, instances[i])
			continue
		}
		parts := r.subtractOccluders(visible, i, maxMetalOcclusionParts)
		if len(parts) == 0 {
			r.culledDraws++
			continue
		}
		if len(parts) == 1 && metalRectsEqual(parts[0], visible) {
			outCommands = append(outCommands, commands[i])
			outInstances = append(outInstances, instances[i])
			continue
		}
		r.splitDraws++
		for _, part := range parts {
			if metalRectEmpty(part) {
				continue
			}
			inst := instances[i]
			inst.clip = metalRectPixels(part, scale)
			outCommands = append(outCommands, commands[i])
			outInstances = append(outInstances, inst)
		}
	}
	r.splitCommands = outCommands
	r.splitInstances = outInstances
	return outCommands, outInstances
}

func (r *metalRenderer) subtractOccluders(visible view.Rect, index, limit int) []view.Rect {
	current := append(r.fragmentA[:0], visible)
	next := r.fragmentB[:0]
	for _, occluder := range r.occluders {
		if occluder.index <= index {
			continue
		}
		next = next[:0]
		changed := false
		for _, part := range current {
			if metalRectContains(occluder.rect, part) {
				changed = true
				continue
			}
			pieces, count := splitMetalRect(part, occluder.rect)
			if count == 0 {
				next = append(next, part)
				continue
			}
			changed = true
			if len(next)+count > limit {
				next = append(next, part)
				continue
			}
			for j := 0; j < count; j++ {
				next = append(next, pieces[j])
			}
		}
		if !changed {
			continue
		}
		current, next = next, current
	}
	r.fragmentA = current
	r.fragmentB = next
	return current
}

func splitMetalRect(rect, occluder view.Rect) ([4]view.Rect, int) {
	var parts [4]view.Rect
	cut := intersectMetalRect(rect, occluder)
	if metalRectEmpty(cut) {
		return parts, 0
	}
	count := 0
	if cut.Top > rect.Top {
		parts[count] = view.Rect{Left: rect.Left, Top: rect.Top, Right: rect.Right, Bottom: cut.Top}
		count++
	}
	if cut.Bottom < rect.Bottom {
		parts[count] = view.Rect{Left: rect.Left, Top: cut.Bottom, Right: rect.Right, Bottom: rect.Bottom}
		count++
	}
	midTop, midBottom := max(rect.Top, cut.Top), min(rect.Bottom, cut.Bottom)
	if midBottom <= midTop {
		return parts, count
	}
	if cut.Left > rect.Left {
		parts[count] = view.Rect{Left: rect.Left, Top: midTop, Right: cut.Left, Bottom: midBottom}
		count++
	}
	if cut.Right < rect.Right {
		parts[count] = view.Rect{Left: cut.Right, Top: midTop, Right: rect.Right, Bottom: midBottom}
		count++
	}
	return parts, count
}

func metalRectsEqual(a, b view.Rect) bool {
	return a.Left == b.Left && a.Top == b.Top && a.Right == b.Right && a.Bottom == b.Bottom
}

func (r *metalRenderer) addOccluder(rect view.Rect, index int) {
	r.occluders = append(r.occluders, metalOccluder{rect: rect, index: index})
	if len(r.occluders) <= maxMetalOccluders {
		return
	}
	smallest := 0
	for i := 1; i < len(r.occluders); i++ {
		if metalRectArea(r.occluders[i].rect) < metalRectArea(r.occluders[smallest].rect) {
			smallest = i
		}
	}
	copy(r.occluders[smallest:], r.occluders[smallest+1:])
	r.occluders = r.occluders[:len(r.occluders)-1]
}

func metalOccluderBounds(inst metalInstance) (view.Rect, bool) {
	if inst.params[0] != 0 || inst.params[1] != 0 || inst.radius > 0.01 || inst.color[3] < 0.999 {
		return view.Rect{}, false
	}
	rect := metalInstanceRect(inst)
	clip := metalClipRect(inst)
	visible := intersectMetalRect(rect, clip)
	if metalRectEmpty(visible) {
		return view.Rect{}, false
	}
	return visible, true
}

func metalInstanceVisibleBounds(inst metalInstance) view.Rect {
	rect := metalInstanceRect(inst)
	if inst.params[0] > 0.5 && inst.params[1] > 0 {
		reach := inst.params[1]*0.5 + 1
		rect.Left -= reach
		rect.Top -= reach
		rect.Right += reach
		rect.Bottom += reach
	}
	return intersectMetalRect(rect, metalClipRect(inst))
}

func metalInstanceRect(inst metalInstance) view.Rect {
	return view.Rect{
		Left:   inst.rect[0],
		Top:    inst.rect[1],
		Right:  inst.rect[0] + inst.rect[2],
		Bottom: inst.rect[1] + inst.rect[3],
	}
}

func metalClipRect(inst metalInstance) view.Rect {
	return view.Rect{
		Left:   inst.clip[0],
		Top:    inst.clip[1],
		Right:  inst.clip[2],
		Bottom: inst.clip[3],
	}
}

func metalRectContains(outer, inner view.Rect) bool {
	return outer.Left <= inner.Left && outer.Top <= inner.Top &&
		outer.Right >= inner.Right && outer.Bottom >= inner.Bottom
}

func compareMetalFrames(
	previousCommands []metalCommand,
	previousInstances []metalInstance,
	commands []metalCommand,
	instances []metalInstance,
	scale float32,
) ([]view.Rect, bool) {
	if len(commands) != len(instances) || len(previousCommands) != len(previousInstances) {
		return nil, false
	}
	common := min(len(commands), len(previousCommands))
	prefix := 0
	for prefix < common &&
		commands[prefix] == previousCommands[prefix] &&
		instances[prefix] == previousInstances[prefix] {
		prefix++
	}
	if prefix == len(commands) && prefix == len(previousCommands) {
		return nil, true
	}
	oldEnd, newEnd := len(previousCommands), len(commands)
	for oldEnd > prefix && newEnd > prefix &&
		commands[newEnd-1] == previousCommands[oldEnd-1] &&
		instances[newEnd-1] == previousInstances[oldEnd-1] {
		oldEnd--
		newEnd--
	}
	var damage []view.Rect
	for i := prefix; i < oldEnd; i++ {
		damage = append(damage, metalVisibleBoundsDIP(previousInstances[i], scale))
	}
	for i := prefix; i < newEnd; i++ {
		damage = append(damage, metalVisibleBoundsDIP(instances[i], scale))
	}
	damage = mergeMetalRects(damage, 8)
	return damage, len(damage) == 0
}

func metalVisibleBoundsDIP(inst metalInstance, scale float32) view.Rect {
	if scale <= 0 {
		scale = 1
	}
	rect := metalInstanceVisibleBounds(inst)
	rect.Left /= scale
	rect.Top /= scale
	rect.Right /= scale
	rect.Bottom /= scale
	return rect
}
