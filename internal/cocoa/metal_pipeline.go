//go:build darwin

package cocoa

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

func newMetalLibrary(device uintptr) (uintptr, error) {
	return newMetalLibrarySource(device, metalShaderSource)
}

func newMetalLibrarySource(device uintptr, sourceText string) (uintptr, error) {
	var nsError uintptr
	source := append([]byte(sourceText), 0)
	stringObject := sendID(
		objc.ID(objc.GetClass("NSString")),
		"stringWithUTF8String:",
		uintptr(unsafe.Pointer(&source[0])),
	)
	library := sendID(
		objc.ID(device),
		"newLibraryWithSource:options:error:",
		stringObject,
		0,
		uintptr(unsafe.Pointer(&nsError)),
	)
	runtime.KeepAlive(source)
	if library == 0 {
		return 0, fmt.Errorf("goview: compile Metal shader: %s", nsErrorDescription(nsError))
	}
	return library, nil
}

func newMetalPipeline(device, library uintptr, fragmentName string) (uintptr, error) {
	vertex := sendID(objc.ID(library), "newFunctionWithName:", sendString("go_ui_vertex"))
	fragment := sendID(objc.ID(library), "newFunctionWithName:", sendString(fragmentName))
	if vertex == 0 || fragment == 0 {
		return 0, errors.New("goview: Metal shader functions unavailable")
	}
	defer sendID(objc.ID(vertex), "release")
	defer sendID(objc.ID(fragment), "release")
	descriptor := sendID(sendID(objc.ID(objc.GetClass("MTLRenderPipelineDescriptor")), "alloc"), "init")
	if descriptor == 0 {
		return 0, errors.New("goview: Metal pipeline descriptor unavailable")
	}
	defer sendID(objc.ID(descriptor), "release")
	sendID(objc.ID(descriptor), "setVertexFunction:", vertex)
	sendID(objc.ID(descriptor), "setFragmentFunction:", fragment)
	attachment := sendID(sendID(objc.ID(descriptor), "colorAttachments"), "objectAtIndexedSubscript:", 0)
	sendID(objc.ID(attachment), "setPixelFormat:", mtlPixelFormatBGRA8Unorm)
	sendID(objc.ID(attachment), "setBlendingEnabled:", 1)
	sendID(objc.ID(attachment), "setSourceRGBBlendFactor:", mtlBlendFactorOne)
	sendID(objc.ID(attachment), "setDestinationRGBBlendFactor:", mtlBlendFactorOneMinusSrcAlpha)
	sendID(objc.ID(attachment), "setSourceAlphaBlendFactor:", mtlBlendFactorOne)
	sendID(objc.ID(attachment), "setDestinationAlphaBlendFactor:", mtlBlendFactorOneMinusSrcAlpha)
	var nsError uintptr
	pipeline := sendID(
		objc.ID(device),
		"newRenderPipelineStateWithDescriptor:error:",
		descriptor,
		uintptr(unsafe.Pointer(&nsError)),
	)
	if pipeline == 0 {
		return 0, fmt.Errorf("goview: create Metal pipeline: %s", nsErrorDescription(nsError))
	}
	return pipeline, nil
}

func newMetalPathPipeline(device, library uintptr, fragmentName string) (uintptr, error) {
	vertex := sendID(objc.ID(library), "newFunctionWithName:", sendString("go_ui_path_vertex"))
	fragment := sendID(objc.ID(library), "newFunctionWithName:", sendString(fragmentName))
	if vertex == 0 || fragment == 0 {
		return 0, errors.New("goview: Metal path shader functions unavailable")
	}
	defer sendID(objc.ID(vertex), "release")
	defer sendID(objc.ID(fragment), "release")
	descriptor := sendID(sendID(objc.ID(objc.GetClass("MTLRenderPipelineDescriptor")), "alloc"), "init")
	if descriptor == 0 {
		return 0, errors.New("goview: Metal path pipeline descriptor unavailable")
	}
	defer sendID(objc.ID(descriptor), "release")
	sendID(objc.ID(descriptor), "setVertexFunction:", vertex)
	sendID(objc.ID(descriptor), "setFragmentFunction:", fragment)
	attachment := sendID(sendID(objc.ID(descriptor), "colorAttachments"), "objectAtIndexedSubscript:", 0)
	sendID(objc.ID(attachment), "setPixelFormat:", mtlPixelFormatBGRA8Unorm)
	// Path triangles render into a transparent layer. Disabling blending keeps
	// overlapping stroke joins from accumulating alpha; the composited path
	// quad is blended once in the main pipeline.
	sendID(objc.ID(attachment), "setBlendingEnabled:", 0)
	var nsError uintptr
	pipeline := sendID(
		objc.ID(device),
		"newRenderPipelineStateWithDescriptor:error:",
		descriptor,
		uintptr(unsafe.Pointer(&nsError)),
	)
	if pipeline == 0 {
		return 0, fmt.Errorf("goview: create Metal path pipeline: %s", nsErrorDescription(nsError))
	}
	return pipeline, nil
}

func newMetalSampler(device uintptr) (uintptr, error) {
	descriptor := sendID(sendID(objc.ID(objc.GetClass("MTLSamplerDescriptor")), "alloc"), "init")
	if descriptor == 0 {
		return 0, errors.New("goview: Metal sampler descriptor unavailable")
	}
	defer sendID(objc.ID(descriptor), "release")
	sendID(objc.ID(descriptor), "setMinFilter:", 1)
	sendID(objc.ID(descriptor), "setMagFilter:", 1)
	sendID(objc.ID(descriptor), "setSAddressMode:", 0)
	sendID(objc.ID(descriptor), "setTAddressMode:", 0)
	sampler := sendID(objc.ID(device), "newSamplerStateWithDescriptor:", descriptor)
	if sampler == 0 {
		return 0, errors.New("goview: Metal sampler unavailable")
	}
	return sampler, nil
}

func sharedMetalObjects(
	device uintptr,
) (
	library, pipeline, shapePipeline, imagePipeline, textPipeline, sampler uintptr,
	err error,
) {
	metalObjectCacheMu.Lock()
	defer metalObjectCacheMu.Unlock()
	if cached, ok := metalObjectCache[device]; ok {
		return cached.library,
			cached.pipeline,
			cached.shapePipeline,
			cached.imagePipeline,
			cached.textPipeline,
			cached.sampler,
			nil
	}
	library, err = newMetalLibrary(device)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, err
	}
	pipeline, err = newMetalPipeline(device, library, "go_ui_fragment")
	if err != nil {
		sendID(objc.ID(library), "release")
		return 0, 0, 0, 0, 0, 0, err
	}
	sampler, err = newMetalSampler(device)
	if err != nil {
		sendID(objc.ID(pipeline), "release")
		sendID(objc.ID(library), "release")
		return 0, 0, 0, 0, 0, 0, err
	}
	metalObjectCache[device] = metalSharedObjects{
		library:  library,
		pipeline: pipeline,
		sampler:  sampler,
	}
	return library, pipeline, 0, 0, 0, sampler, nil
}
