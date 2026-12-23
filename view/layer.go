package view

import (
	"unsafe"
)

type drawCommandKind uint8

const (
	commandSave drawCommandKind = iota + 1
	commandRestore
	commandTranslate
	commandTransform
	commandAlpha
	commandClip
	commandClipRoundRect
	commandClipRoundRectRadii
	commandClipPath
	commandRect
	commandRoundRect
	commandRoundRectRadii
	commandText
	commandTextLayout
	commandImage
	commandFillPath
	commandStrokePath
	commandLinearGradient
	commandBeginFilter
	commandEndFilter
	commandBackdropFilter
)

type drawCommand struct {
	kind    drawCommandKind
	rect    Rect
	radius  float32
	radii   CornerRadii
	x, y    float32
	alpha   float32
	matrix  Matrix
	text    string
	paint   Paint
	image   *Image
	path    *Path
	filters []Filter
	nodeID  uint64
}

type recordCanvas struct {
	measure  Canvas
	commands []drawCommand
	offsetX  float32
	offsetY  float32
	matrix   Matrix
	alpha    float32
	clip     Rect
	state    []recordCanvasState
	nodeID   uint64
}

type recordCanvasState struct {
	offsetX float32
	offsetY float32
	matrix  Matrix
	alpha   float32
	clip    Rect
}

func (c *recordCanvas) isRecordingCanvas() {}

func (c *recordCanvas) ensureMatrix() {
	if c.matrix == (Matrix{}) {
		c.matrix = IdentityMatrix()
	}
}

func (c *recordCanvas) setSceneNodeID(id uint64) {
	if c != nil {
		c.nodeID = id
	}
}

func (c *recordCanvas) Save() {
	c.ensureMatrix()
	if c.alpha == 0 {
		c.alpha = 1
	}
	c.state = append(c.state, recordCanvasState{
		offsetX: c.offsetX,
		offsetY: c.offsetY,
		matrix:  c.matrix,
		alpha:   c.alpha,
		clip:    c.clip,
	})
	c.commands = append(c.commands, drawCommand{kind: commandSave})
}

func (c *recordCanvas) Restore() {
	if len(c.state) > 0 {
		next := c.state[len(c.state)-1]
		c.state = c.state[:len(c.state)-1]
		c.offsetX, c.offsetY = next.offsetX, next.offsetY
		c.matrix, c.alpha, c.clip = next.matrix, next.alpha, next.clip
	}
	c.commands = append(c.commands, drawCommand{kind: commandRestore})
}

func (c *recordCanvas) Translate(dx, dy float32) {
	c.ensureMatrix()
	c.offsetX += dx
	c.offsetY += dy
	c.matrix = c.matrix.Multiply(TranslationMatrix(dx, dy))
	c.commands = append(c.commands, drawCommand{
		kind: commandTranslate,
		x:    dx,
		y:    dy,
	})
}

func (c *recordCanvas) Transform(matrix Matrix) {
	c.ensureMatrix()
	c.matrix = c.matrix.Multiply(matrix)
	c.commands = append(c.commands, drawCommand{kind: commandTransform, matrix: matrix})
}

func (c *recordCanvas) Alpha(alpha float32) {
	if c.alpha == 0 {
		c.alpha = 1
	}
	c.alpha *= alpha
	c.commands = append(c.commands, drawCommand{kind: commandAlpha, alpha: alpha})
}

func (c *recordCanvas) ClipRect(r Rect) {
	c.ensureMatrix()
	absolute := c.matrix.TransformRect(r)
	c.clip = intersectRect(c.clip, absolute)
	c.commands = append(c.commands, drawCommand{kind: commandClip, rect: r})
}

func (c *recordCanvas) ClipRoundRect(r Rect, radius float32) {
	c.ensureMatrix()
	absolute := c.matrix.TransformRect(r)
	c.clip = intersectRect(c.clip, absolute)
	c.commands = append(c.commands, drawCommand{
		kind: commandClipRoundRect, rect: r, radius: radius,
	})
}

func (c *recordCanvas) ClipRoundRectRadii(r Rect, radii CornerRadii) {
	c.commands = append(c.commands, drawCommand{
		kind: commandClipRoundRectRadii, rect: r, radii: radii, nodeID: c.nodeID,
	})
}

func (c *recordCanvas) ClipPath(path *Path) {
	c.commands = append(c.commands, drawCommand{
		kind: commandClipPath, path: path.Clone(), nodeID: c.nodeID,
	})
}

func (c *recordCanvas) DrawRect(r Rect, p Paint) {
	c.commands = append(c.commands, drawCommand{kind: commandRect, rect: r, paint: clonePaint(p), nodeID: c.nodeID})
}

func (c *recordCanvas) DrawRoundRect(r Rect, radius float32, p Paint) {
	c.commands = append(c.commands, drawCommand{
		kind:   commandRoundRect,
		rect:   r,
		radius: radius,
		paint:  clonePaint(p),
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) DrawRoundRectRadii(r Rect, radii CornerRadii, p Paint) {
	c.commands = append(c.commands, drawCommand{
		kind: commandRoundRectRadii, rect: r, radii: radii,
		paint: clonePaint(p), nodeID: c.nodeID,
	})
}

func (c *recordCanvas) DrawText(text string, x, y float32, p Paint) {
	c.commands = append(c.commands, drawCommand{
		kind:   commandText,
		text:   text,
		x:      x,
		y:      y,
		paint:  clonePaint(p),
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) DrawTextLayout(text string, x, y float32, p Paint) {
	c.commands = append(c.commands, drawCommand{
		kind:   commandTextLayout,
		text:   text,
		x:      x,
		y:      y,
		paint:  clonePaint(p),
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) BackdropFilter(bounds Rect, filters []Filter) {
	c.commands = append(c.commands, drawCommand{
		kind:    commandBackdropFilter,
		rect:    bounds,
		filters: cloneFilters(filters),
		nodeID:  c.nodeID,
	})
}

func (c *recordCanvas) BeginFilter(bounds Rect, filters []Filter) {
	c.commands = append(c.commands, drawCommand{
		kind:    commandBeginFilter,
		rect:    bounds,
		filters: cloneFilters(filters),
		nodeID:  c.nodeID,
	})
}

func (c *recordCanvas) EndFilter() {
	c.commands = append(c.commands, drawCommand{
		kind:   commandEndFilter,
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) DrawImage(image *Image, r Rect, p Paint) {
	c.commands = append(c.commands, drawCommand{
		kind:   commandImage,
		image:  image,
		rect:   r,
		paint:  clonePaint(p),
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) FillPath(path *Path, p Paint) {
	c.commands = append(c.commands, drawCommand{
		kind:   commandFillPath,
		path:   path.Clone(),
		paint:  clonePaint(p),
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) StrokePath(path *Path, p Paint) {
	c.commands = append(c.commands, drawCommand{
		kind:   commandStrokePath,
		path:   path.Clone(),
		paint:  clonePaint(p),
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) DrawLinearGradient(rect Rect, gradient *LinearGradient, alpha float32) {
	cloned := cloneGradient(gradient)
	c.commands = append(c.commands, drawCommand{
		kind:   commandLinearGradient,
		rect:   rect,
		alpha:  alpha,
		paint:  Paint{Gradient: cloned},
		nodeID: c.nodeID,
	})
}

func (c *recordCanvas) MeasureText(s string, p Paint) Size {
	if c.measure == nil {
		return Size{}
	}
	return c.measure.MeasureText(s, p)
}

func (c *recordCanvas) replay(target Canvas) {
	if c == nil || target == nil {
		return
	}
	for _, command := range c.commands {
		if setter, ok := target.(interface{ setSceneNodeID(uint64) }); ok {
			setter.setSceneNodeID(command.nodeID)
		}
		switch command.kind {
		case commandSave:
			target.Save()
		case commandRestore:
			target.Restore()
		case commandTranslate:
			target.Translate(command.x, command.y)
		case commandTransform:
			target.Transform(command.matrix)
		case commandAlpha:
			target.Alpha(command.alpha)
		case commandClip:
			target.ClipRect(command.rect)
		case commandClipRoundRect:
			target.ClipRoundRect(command.rect, command.radius)
		case commandClipRoundRectRadii:
			ClipRoundRectRadii(target, command.rect, command.radii)
		case commandClipPath:
			ClipPath(target, command.path)
		case commandRect:
			target.DrawRect(command.rect, command.paint)
		case commandRoundRect:
			target.DrawRoundRect(command.rect, command.radius, command.paint)
		case commandRoundRectRadii:
			DrawRoundRectRadii(target, command.rect, command.radii, command.paint)
		case commandText:
			target.DrawText(command.text, command.x, command.y, command.paint)
		case commandTextLayout:
			DrawTextLayout(target, command.text, command.x, command.y, command.paint)
		case commandImage:
			target.DrawImage(command.image, command.rect, command.paint)
		case commandFillPath:
			FillPath(target, command.path, command.paint)
		case commandStrokePath:
			StrokePath(target, command.path, command.paint)
		case commandLinearGradient:
			drawLinearGradientAlpha(target, command.rect, command.paint.Gradient, command.alpha)
		case commandBeginFilter:
			if filterCanvas, ok := target.(FilterCanvas); ok {
				filterCanvas.BeginFilter(command.rect, cloneFilters(command.filters))
			}
		case commandEndFilter:
			if filterCanvas, ok := target.(FilterCanvas); ok {
				filterCanvas.EndFilter()
			}
		case commandBackdropFilter:
			ApplyBackdropFilters(target, command.rect, command.filters)
		}
	}
}

func clonePaint(p Paint) Paint {
	p.Gradient = cloneGradient(p.Gradient)
	return p
}

func cloneGradient(gradient *LinearGradient) *LinearGradient {
	if gradient == nil {
		return nil
	}
	clone := *gradient
	clone.Stops = append([]GradientStop(nil), gradient.Stops...)
	return &clone
}

func drawLinearGradientAlpha(target Canvas, rect Rect, gradient *LinearGradient, alpha float32) {
	if target == nil || gradient == nil {
		return
	}
	if native, ok := target.(GradientCanvas); ok {
		native.DrawLinearGradient(rect, gradient, alpha)
		return
	}
	if alpha >= 1 {
		DrawLinearGradient(target, rect, gradient)
		return
	}
	adjusted := cloneGradient(gradient)
	for index := range adjusted.Stops {
		adjusted.Stops[index].Color = adjusted.Stops[index].Color.Alpha(
			float32(adjusted.Stops[index].Color.A) / 255 * alpha,
		)
	}
	DrawLinearGradient(target, rect, adjusted)
}

func commandMemory(commands []drawCommand) int {
	bytes := int(unsafe.Sizeof(drawCommand{})) * cap(commands)
	for i := range commands {
		bytes += len(commands[i].text)
		bytes += len(commands[i].filters) * int(unsafe.Sizeof(Filter{}))
	}
	return bytes
}
