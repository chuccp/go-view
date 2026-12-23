//go:build darwin

package cocoa

import (
	"cmp"
	"runtime"
	"slices"
	"unsafe"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

func (r *metalRenderer) imageTexture(image *view.Image) metalTexture {
	if texture, ok := r.textures[image]; ok {
		r.textureClock++
		texture.lastUse = r.textureClock
		return *texture
	}
	if image == nil || image.Width <= 0 || image.Height <= 0 || len(image.Pix) < image.Width*image.Height*4 {
		return metalTexture{}
	}
	textureID := r.newTexture(uint32(image.Width), uint32(image.Height), mtlPixelFormatRGBA8Unorm, image.Pix)
	if textureID == 0 {
		return metalTexture{}
	}
	texture := &metalTexture{
		texture: textureID,
		width:   float32(image.Width),
		height:  float32(image.Height),
		bytes:   len(image.Pix),
	}
	r.textureClock++
	texture.lastUse = r.textureClock
	r.textures[image] = texture
	r.textureBytes += texture.bytes
	return *texture
}

func (r *metalRenderer) trimTextures() {
	const budget = 64 << 20
	if r == nil || r.textureBytes <= budget {
		return
	}
	type entry struct {
		lastUse  uint64
		texture  *metalTexture
		image    *view.Image
		atlas    *metalTextAtlas
		key      metalTextKey
		fallback bool
	}
	entries := make([]entry, 0, len(r.textAtlases)+len(r.textFallbacks)+len(r.textures))
	for _, atlas := range r.textAtlases {
		entries = append(entries, entry{lastUse: atlas.texture.lastUse, texture: &atlas.texture, atlas: atlas})
	}
	for key, texture := range r.textFallbacks {
		entries = append(entries, entry{lastUse: texture.lastUse, texture: texture, key: key, fallback: true})
	}
	for image, texture := range r.textures {
		entries = append(entries, entry{lastUse: texture.lastUse, texture: texture, image: image})
	}
	slices.SortFunc(entries, func(a, b entry) int {
		return cmp.Compare(a.lastUse, b.lastUse)
	})
	for _, item := range entries {
		if r.textureBytes <= budget {
			break
		}
		releaseTexture(item.texture)
		r.textureBytes -= item.texture.bytes
		if item.atlas != nil {
			for key, text := range r.textMasks {
				if text.atlas == item.atlas {
					delete(r.textMasks, key)
				}
			}
			for key, glyph := range r.textGlyphs {
				if glyph.atlas == item.atlas {
					delete(r.textGlyphs, key)
				}
			}
			clear(r.textLayouts)
			for i, atlas := range r.textAtlases {
				if atlas == item.atlas {
					r.textAtlases = append(r.textAtlases[:i], r.textAtlases[i+1:]...)
					break
				}
			}
		} else if item.fallback {
			delete(r.textFallbacks, item.key)
			delete(r.textMasks, item.key)
		} else if item.image != nil {
			delete(r.textures, item.image)
		}
	}
}

func releaseTexture(texture *metalTexture) {
	if texture != nil && texture.texture != 0 {
		sendID(objc.ID(texture.texture), "release")
		texture.texture = 0
	}
}

func (r *metalRenderer) newTexture(width, height uint32, format uint32, pixels []byte) uintptr {
	return r.newTextureBytes(width, height, format, pixels, 4)
}

func (r *metalRenderer) newTextureBytes(
	width, height uint32,
	format uint32,
	pixels []byte,
	bytesPerPixel int,
) uintptr {
	if width == 0 || height == 0 || bytesPerPixel <= 0 ||
		len(pixels) < int(width)*int(height)*bytesPerPixel {
		return 0
	}
	texture := r.newSharedTexture(width, height, format)
	if texture == 0 {
		return 0
	}
	metalReplaceRegion(
		texture,
		selector("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"),
		metalRegion{W: uint(width), H: uint(height), D: 1},
		0,
		unsafe.Pointer(&pixels[0]),
		uint(int(width)*bytesPerPixel),
	)
	runtime.KeepAlive(pixels)
	return texture
}

func (r *metalRenderer) newSharedTexture(width, height, format uint32) uintptr {
	if r == nil || r.device == 0 || width == 0 || height == 0 {
		return 0
	}
	descriptor := sendID(
		objc.ID(objc.GetClass("MTLTextureDescriptor")),
		"texture2DDescriptorWithPixelFormat:width:height:mipmapped:",
		uintptr(format),
		uintptr(width),
		uintptr(height),
		0,
	)
	if descriptor == 0 {
		return 0
	}
	sendID(objc.ID(descriptor), "setUsage:", mtlTextureUsageShaderRead)
	sendID(objc.ID(descriptor), "setStorageMode:", mtlStorageModeShared)
	return sendID(objc.ID(r.device), "newTextureWithDescriptor:", descriptor)
}

func (r *metalRenderer) newRenderTexture(width, height uint32) uintptr {
	if r == nil || r.device == 0 || width == 0 || height == 0 {
		return 0
	}
	descriptor := sendID(
		objc.ID(objc.GetClass("MTLTextureDescriptor")),
		"texture2DDescriptorWithPixelFormat:width:height:mipmapped:",
		mtlPixelFormatBGRA8Unorm,
		uintptr(width),
		uintptr(height),
		0,
	)
	if descriptor == 0 {
		return 0
	}
	sendID(objc.ID(descriptor), "setUsage:", mtlTextureUsageShaderRead|4)
	sendID(objc.ID(descriptor), "setStorageMode:", 2) // MTLStorageModePrivate
	return sendID(objc.ID(r.device), "newTextureWithDescriptor:", descriptor)
}

func (r *metalRenderer) release() {
	if r == nil {
		return
	}
	r.invalidateFrameSnapshot()
	for _, texture := range r.textures {
		releaseTexture(texture)
	}
	for _, atlas := range r.textAtlases {
		releaseTexture(&atlas.texture)
	}
	for _, texture := range r.textFallbacks {
		releaseTexture(texture)
	}
	for slot := range r.buffers {
		r.waitBufferSlot(slot)
	}
	for _, buffer := range r.buffers {
		if buffer != 0 {
			sendID(objc.ID(buffer), "release")
		}
	}
	r.instanceData = nil
	r.instanceBuf = 0
	r.instanceSlot = 0
	r.pendingLayers = nil
	r.layerInstances = nil
	objects := []uintptr{r.empty, r.pass, r.queue, r.completion, r.layer, r.device}
	if !r.shared {
		objects = append(
			objects,
			r.sampler,
			r.pipeline,
			r.shapePipeline,
			r.imagePipeline,
			r.textPipeline,
			r.library,
		)
	}
	for _, object := range objects {
		if object != 0 {
			sendID(objc.ID(object), "release")
		}
	}
	if r.measure != nil {
		r.measure.dispose()
		r.measure = nil
	}
	r.textures = nil
	r.textMasks = nil
	r.textGlyphs = nil
	r.drawCache = nil
	r.drawCacheBytes = 0
	for _, entry := range r.pathTextures {
		releasePathTextureEntry(entry)
	}
	r.pathTextures = nil
	r.pathTextureBytes = 0
	for _, texture := range r.framePathTextures {
		if texture != 0 {
			sendID(objc.ID(texture), "release")
		}
	}
	r.framePathTextures = nil
	if r.pathSolidPipeline != 0 {
		sendID(objc.ID(r.pathSolidPipeline), "release")
		r.pathSolidPipeline = 0
	}
	if r.pathGradientPipeline != 0 {
		sendID(objc.ID(r.pathGradientPipeline), "release")
		r.pathGradientPipeline = 0
	}
	if r.pathLibrary != 0 {
		sendID(objc.ID(r.pathLibrary), "release")
		r.pathLibrary = 0
	}
	r.textLayouts = nil
	r.textMeasures = nil
	r.textFallbacks = nil
	r.textAtlases = nil
}
