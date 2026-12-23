//go:build darwin

package cocoa

import (
	"testing"
	"unsafe"

	"github.com/chuccp/go-view/internal/tessellate"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

func TestMetalPathVertexLayout(t *testing.T) {
	if size := unsafe.Sizeof(metalPathVertex{}); size != 32 {
		t.Fatalf("vertex size = %d, want 32", size)
	}
	vertex := metalPathVertex{}
	if offset := unsafe.Offsetof(vertex.R); offset != 16 {
		t.Fatalf("color offset = %d, want 16", offset)
	}
}

func TestMetalPathVertexGeneration(t *testing.T) {
	bounds := view.Rect{Left: 10, Top: 20}
	triangles := []tessellate.Triangle{
		{
			{X: 10, Y: 20},
			{X: 20, Y: 20},
			{X: 20, Y: 30},
		},
	}
	vertices := buildMetalPathVertices(triangles, bounds, 2, view.Paint{Color: view.RGBA(255, 0, 0, 0.5)})
	if len(vertices) != 3 {
		t.Fatalf("vertices = %d", len(vertices))
	}
	if vertices[1].X != 20 || vertices[1].Y != 0 {
		t.Fatalf("pixel position = %+v", vertices[1])
	}
	if vertices[0].R < 0.99 || vertices[0].A < 0.49 || vertices[0].A > 0.51 {
		t.Fatalf("solid color = %+v", vertices[0])
	}
}

func TestMetalPathDrawClassUsesGenericPipeline(t *testing.T) {
	renderer := &metalRenderer{pipeline: 11, pathSolidPipeline: 12}
	groups := renderer.drawGroups(
		[]metalCommand{{texture: 7}},
		[]metalInstance{{params: [2]float32{4, 0}}},
	)
	if len(groups) != 1 || groups[0].class != metalDrawMixed {
		t.Fatalf("groups = %+v", groups)
	}
	if got := renderer.pipelineFor(groups[0].class); got != renderer.pipeline {
		t.Fatalf("path texture pipeline = %d, want generic %d", got, renderer.pipeline)
	}
}

func TestMetalGradientTAndSampling(t *testing.T) {
	gradient := &view.LinearGradient{
		From: view.Point{X: 10, Y: 10},
		To:   view.Point{X: 30, Y: 10},
	}
	if value := metalGradientT(gradient, view.Point{X: 10, Y: 10}); value != 0 {
		t.Fatalf("start t = %v", value)
	}
	if value := metalGradientT(gradient, view.Point{X: 20, Y: 10}); value != 0.5 {
		t.Fatalf("middle t = %v", value)
	}
	if value := metalGradientT(gradient, view.Point{X: 30, Y: 10}); value != 1 {
		t.Fatalf("end t = %v", value)
	}

	stops := []view.GradientStop{
		{Offset: 0, Color: view.RGB(255, 0, 0)},
		{Offset: 1, Color: view.RGB(0, 0, 255)},
	}
	if color := sampleMetalStops(stops, 0); color != view.RGB(255, 0, 0) {
		t.Fatalf("start color = %+v", color)
	}
	if color := sampleMetalStops(stops, 1); color != view.RGB(0, 0, 255) {
		t.Fatalf("end color = %+v", color)
	}
	middle := sampleMetalStops(stops, 0.5)
	if middle.R < 120 || middle.R > 136 || middle.B < 120 || middle.B > 136 {
		t.Fatalf("middle color = %+v", middle)
	}
}

func newMetalTestRenderTexture(device uintptr, width, height uint32) uintptr {
	descriptor := sendID(
		objc.ID(objc.GetClass("MTLTextureDescriptor")),
		"texture2DDescriptorWithPixelFormat:width:height:mipmapped:",
		uintptr(mtlPixelFormatBGRA8Unorm),
		uintptr(width),
		uintptr(height),
		0,
	)
	if descriptor == 0 {
		return 0
	}
	sendID(descriptor, "setUsage:", mtlTextureUsageShaderRead|4)
	sendID(descriptor, "setStorageMode:", mtlStorageModeShared)
	return sendID(objc.ID(device), "newTextureWithDescriptor:", descriptor)
}

func readMetalTestTexture(texture uintptr, width, height int) []byte {
	pixels := make([]byte, width*height*4)
	metalGetBytes(
		texture,
		selector("getBytes:bytesPerRow:fromRegion:mipmapLevel:"),
		unsafe.Pointer(&pixels[0]),
		uint(width*4),
		metalRegion{W: uint(width), H: uint(height), D: 1},
		0,
	)
	return pixels
}

func TestMetalPathGPURender(t *testing.T) {
	if err := ensureMetalRuntime(); err != nil {
		t.Skipf("Metal runtime unavailable: %v", err)
	}
	device := createMetalDevice()
	if device == 0 {
		t.Skip("no Metal device")
	}
	defer sendID(objc.ID(device), "release")
	withMetalPool(func() {
		mainLibrary, err := newMetalLibrarySource(device, metalShaderSource)
		if err != nil {
			t.Fatalf("main Metal shader failed to compile: %v", err)
		}
		defer sendID(objc.ID(mainLibrary), "release")
		pathLibrary, err := newMetalLibrarySource(device, metalPathShaderSource)
		if err != nil {
			t.Fatalf("path Metal shader failed to compile: %v", err)
		}
		if pathLibrary == 0 {
			t.Fatal("path Metal library is nil")
		}
		defer sendID(objc.ID(pathLibrary), "release")
		solid, err := newMetalPathPipeline(device, pathLibrary, "go_ui_path_solid_fragment")
		if err != nil {
			t.Fatalf("solid path pipeline: %v", err)
		}
		defer sendID(objc.ID(solid), "release")
		gradientPipeline, err := newMetalPathPipeline(device, pathLibrary, "go_ui_path_gradient_fragment")
		if err != nil {
			t.Fatalf("gradient path pipeline: %v", err)
		}
		defer sendID(objc.ID(gradientPipeline), "release")
		queue := sendID(objc.ID(device), "newCommandQueue")
		if queue == 0 {
			t.Fatal("Metal command queue unavailable")
		}
		defer sendID(objc.ID(queue), "release")
		sampler, err := newMetalSampler(device)
		if err != nil {
			t.Fatal(err)
		}
		defer sendID(objc.ID(sampler), "release")
		renderer := &metalRenderer{
			device:               device,
			queue:                queue,
			sampler:              sampler,
			pathSolidPipeline:    solid,
			pathGradientPipeline: gradientPipeline,
			pathSynchronous:      true,
		}
		configureMetalSelectors(renderer)

		path := view.NewPath().AddRect(view.Rect{Right: 20, Bottom: 10})
		bounds, _ := path.Bounds()
		triangles := tessellate.Fill(path)
		texture := newMetalTestRenderTexture(device, 20, 10)
		if texture == 0 {
			t.Fatal("path render texture unavailable")
		}
		defer sendID(objc.ID(texture), "release")
		vertices := buildMetalPathVertices(
			triangles,
			bounds,
			1,
			view.Paint{Color: view.RGB(255, 0, 0)},
		)
		if !renderer.renderPathTriangles(texture, 20, 10, vertices, 0) {
			t.Fatal("solid path render failed")
		}
		pixels := readMetalTestTexture(texture, 20, 10)
		center := (5*20 + 10) * 4
		if pixels[center+2] < 250 || pixels[center+3] < 250 {
			t.Fatalf("solid pixel = %v", pixels[center:center+4])
		}

		gradient := &view.LinearGradient{
			From: view.Point{X: 0, Y: 0},
			To:   view.Point{X: 20, Y: 0},
			Stops: []view.GradientStop{
				{Offset: 0, Color: view.RGB(255, 0, 0)},
				{Offset: 1, Color: view.RGB(0, 0, 255)},
			},
		}
		lut := renderer.gradientLUT(gradient)
		if lut == 0 {
			t.Fatal("gradient LUT unavailable")
		}
		defer sendID(objc.ID(lut), "release")
		gradientTexture := newMetalTestRenderTexture(device, 20, 10)
		if gradientTexture == 0 {
			t.Fatal("gradient render texture unavailable")
		}
		defer sendID(objc.ID(gradientTexture), "release")
		gradientVertices := buildMetalPathVertices(
			triangles,
			bounds,
			1,
			view.Paint{Gradient: gradient},
		)
		if !renderer.renderPathTriangles(gradientTexture, 20, 10, gradientVertices, lut) {
			t.Fatal("gradient path render failed")
		}
		gradientPixels := readMetalTestTexture(gradientTexture, 20, 10)
		left := (5*20 + 2) * 4
		right := (5*20 + 17) * 4
		if gradientPixels[left+2] < 200 || gradientPixels[left] > 60 {
			t.Fatalf("gradient start = %v", gradientPixels[left:left+4])
		}
		if gradientPixels[right] < 200 || gradientPixels[right+2] > 60 {
			t.Fatalf("gradient end = %v", gradientPixels[right:right+4])
		}
	})
}
