//go:build darwin

package cocoa

import (
	"fmt"

	"github.com/ebitengine/purego"
)

func configureMetalSelectors(renderer *metalRenderer) {
	if renderer == nil {
		return
	}
	renderer.selPipeline = selector("setRenderPipelineState:")
	renderer.selTexture = selector("setFragmentTexture:atIndex:")
	renderer.selDraw = selector("drawPrimitives:vertexStart:vertexCount:instanceCount:baseInstance:")
	renderer.selTarget = selector("setTexture:")
	renderer.selLoad = selector("setLoadAction:")
	renderer.selStore = selector("setStoreAction:")
	renderer.selSampler = selector("setFragmentSamplerState:atIndex:")
	renderer.selVertexBytes = selector("setVertexBytes:length:atIndex:")
	renderer.selVertexBuf = selector("setVertexBuffer:offset:atIndex:")
	renderer.selFragBuf = selector("setFragmentBuffer:offset:atIndex:")
	renderer.selEnd = selector("endEncoding")
	renderer.selEncoder = selector("renderCommandEncoderWithDescriptor:")
	renderer.selCommandBuffer = selector("commandBuffer")
	renderer.selPresent = selector("presentDrawable:")
	renderer.selCommit = selector("commit")
	renderer.selSignal = selector("encodeSignalEvent:value:")
	renderer.selDrawableTexture = selector("texture")
}

func ensureMetalRuntime() error {
	metalRuntimeOnce.Do(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				metalRuntimeErr = fmt.Errorf("goview: load Metal: %v", recovered)
			}
		}()
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			metalRuntimeErr = err
			return
		}
		metalLib, err := purego.Dlopen(
			"/System/Library/Frameworks/Metal.framework/Metal",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			metalRuntimeErr = err
			return
		}
		if _, err := purego.Dlopen(
			"/System/Library/Frameworks/QuartzCore.framework/QuartzCore",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		); err != nil {
			metalRuntimeErr = err
			return
		}
		symbol := func(lib uintptr, name string) uintptr {
			value, err := purego.Dlsym(lib, name)
			if err != nil && metalRuntimeErr == nil {
				metalRuntimeErr = err
			}
			return value
		}
		metalMsgSend = symbol(objcLib, "objc_msgSend")
		metalPoolPush = symbol(objcLib, "objc_autoreleasePoolPush")
		metalPoolPop = symbol(objcLib, "objc_autoreleasePoolPop")
		purego.RegisterFunc(&createMetalDevice, symbol(metalLib, "MTLCreateSystemDefaultDevice"))
		purego.RegisterFunc(&metalSetSize, metalMsgSend)
		purego.RegisterFunc(&metalSetRect, metalMsgSend)
		purego.RegisterFunc(&metalSetFloat, metalMsgSend)
		purego.RegisterFunc(&metalSetClearColor, metalMsgSend)
		purego.RegisterFunc(&metalReplaceRegion, metalMsgSend)
		purego.RegisterFunc(&metalGetBytes, metalMsgSend)
		purego.RegisterFunc(&metalContents, metalMsgSend)
	})
	return metalRuntimeErr
}
