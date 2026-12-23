//go:build windows && (amd64 || arm64)

package win32

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"syscall"
	"unsafe"
)

const (
	dxgiSwapEffectFlipSequential = 3
	dxgiAlphaModePremultiplied   = 1
)

var (
	dcompDLL                     = syscall.NewLazyDLL("dcomp.dll")
	procDCompositionCreateDevice = dcompDLL.NewProc("DCompositionCreateDevice")

	iidIDCompositionDevice = d2dGUID{
		data1: 0xc37ea93a, data2: 0xe7aa, data3: 0x450d,
		data4: [8]byte{0xb1, 0x6f, 0x97, 0x46, 0xcb, 0x04, 0x07, 0xf3},
	}
	dcompositionProbeOnce sync.Once
	dcompositionProbeOK   bool
)

func dcompositionAvailable() bool {
	dcompositionProbeOnce.Do(func() {
		if loadD2DRuntime() != nil {
			return
		}
		for _, driver := range []uintptr{d3dDriverHardware, d3dDriverWARP} {
			created, err := createD3DDevice(driver)
			if err != nil {
				continue
			}
			desc := dxgiSwapChainDesc1{
				width:       1,
				height:      1,
				format:      dxgiFormatBGRA,
				sampleDesc:  dxgiSampleDesc{count: 1},
				bufferUsage: dxgiUsageRenderTarget,
				bufferCount: 2,
				scaling:     dxgiScalingStretch,
				swapEffect:  dxgiSwapEffectFlipSequential,
				alphaMode:   dxgiAlphaModePremultiplied,
			}
			var swapChain uintptr
			_, swapErr := comCall(
				created.factory,
				24,
				created.device,
				uintptr(unsafe.Pointer(&desc)),
				0,
				uintptr(unsafe.Pointer(&swapChain)),
			)
			var compositionDevice uintptr
			if swapErr == nil {
				hr, _, _ := procDCompositionCreateDevice.Call(
					created.dxgiDevice,
					uintptr(unsafe.Pointer(&iidIDCompositionDevice)),
					uintptr(unsafe.Pointer(&compositionDevice)),
				)
				swapErr = hresultError(hr)
			}
			releaseCOM(compositionDevice)
			releaseCOM(swapChain)
			created.release()
			if swapErr == nil {
				dcompositionProbeOK = true
				return
			}
		}
	})
	return dcompositionProbeOK
}

func newDCompositionCanvas(
	hwnd uintptr,
	widthDip, heightDip, density float32,
	allowWARP bool,
) (*d3d11Canvas, error) {
	if hwnd == 0 || widthDip <= 0 || heightDip <= 0 {
		return nil, errors.New("goview: invalid DirectComposition canvas")
	}
	if err := loadD2DRuntime(); err != nil {
		return nil, err
	}
	if density <= 0 {
		density = 1
	}
	driver := uintptr(d3dDriverHardware)
	hardware := true
	created, err := createD3DDevice(driver)
	if err != nil && allowWARP {
		driver = d3dDriverWARP
		hardware = false
		created, err = createD3DDevice(driver)
	}
	if err != nil {
		return nil, err
	}
	defer created.release()

	widthPx := uint32(math.Ceil(float64(widthDip * density)))
	heightPx := uint32(math.Ceil(float64(heightDip * density)))
	desc := dxgiSwapChainDesc1{
		width:       widthPx,
		height:      heightPx,
		format:      dxgiFormatBGRA,
		sampleDesc:  dxgiSampleDesc{count: 1},
		bufferUsage: dxgiUsageRenderTarget,
		bufferCount: 2,
		scaling:     dxgiScalingStretch,
		swapEffect:  dxgiSwapEffectFlipSequential,
		alphaMode:   dxgiAlphaModePremultiplied,
	}
	var swapChain uintptr
	if _, err := comCall(
		created.factory,
		24,
		created.device,
		uintptr(unsafe.Pointer(&desc)),
		0,
		uintptr(unsafe.Pointer(&swapChain)),
	); err != nil {
		return nil, fmt.Errorf("goview: CreateSwapChainForComposition: %w", err)
	}
	target, sceneTexture, sceneSurface, err := createD3D11SceneTarget(
		created.device, widthPx, heightPx, widthDip, heightDip, density,
		d2dAlphaModePremult,
	)
	if err != nil {
		releaseCOM(swapChain)
		return nil, err
	}
	var compositionDevice uintptr
	hr, _, _ := procDCompositionCreateDevice.Call(
		created.dxgiDevice,
		uintptr(unsafe.Pointer(&iidIDCompositionDevice)),
		uintptr(unsafe.Pointer(&compositionDevice)),
	)
	if err := hresultError(hr); err != nil {
		releaseCOM(sceneSurface)
		releaseCOM(sceneTexture)
		releaseCOM(swapChain)
		return nil, fmt.Errorf("goview: DCompositionCreateDevice: %w", err)
	}
	var compositionTarget uintptr
	if _, err := comCall(compositionDevice, 6, hwnd, 0, uintptr(unsafe.Pointer(&compositionTarget))); err != nil {
		releaseCOM(compositionDevice)
		releaseCOM(sceneSurface)
		releaseCOM(sceneTexture)
		releaseCOM(swapChain)
		return nil, fmt.Errorf("goview: CreateTargetForHwnd: %w", err)
	}
	var visual uintptr
	if _, err := comCall(compositionDevice, 7, uintptr(unsafe.Pointer(&visual))); err != nil {
		releaseCOM(compositionTarget)
		releaseCOM(compositionDevice)
		releaseCOM(sceneSurface)
		releaseCOM(sceneTexture)
		releaseCOM(swapChain)
		return nil, fmt.Errorf("goview: CreateVisual: %w", err)
	}
	if _, err := comCall(compositionTarget, 3, visual); err != nil {
		releaseCOM(visual)
		releaseCOM(compositionTarget)
		releaseCOM(compositionDevice)
		releaseCOM(sceneSurface)
		releaseCOM(sceneTexture)
		releaseCOM(swapChain)
		return nil, fmt.Errorf("goview: SetRoot: %w", err)
	}
	if _, err := comCall(visual, 15, swapChain); err != nil {
		releaseCOM(visual)
		releaseCOM(compositionTarget)
		releaseCOM(compositionDevice)
		releaseCOM(sceneSurface)
		releaseCOM(sceneTexture)
		releaseCOM(swapChain)
		return nil, fmt.Errorf("goview: SetContent: %w", err)
	}
	if _, err := comCall(compositionDevice, 3); err != nil {
		releaseCOM(visual)
		releaseCOM(compositionTarget)
		releaseCOM(compositionDevice)
		releaseCOM(sceneSurface)
		releaseCOM(sceneTexture)
		releaseCOM(swapChain)
		return nil, fmt.Errorf("goview: Commit: %w", err)
	}
	canvas := &d3d11Canvas{
		d2dCanvas:         target,
		hwnd:              hwnd,
		device:            created.device,
		context:           created.context,
		dxgiDevice:        created.dxgiDevice,
		factory:           created.factory,
		swapChain:         swapChain,
		sceneTexture:      sceneTexture,
		sceneSurface:      sceneSurface,
		widthDip:          widthDip,
		heightDip:         heightDip,
		density:           density,
		hardware:          hardware,
		swapEffect:        dxgiSwapEffectFlipSequential,
		presentSync:       0,
		composition:       true,
		compositionDev:    compositionDevice,
		compositionTarget: compositionTarget,
		compositionVisual: visual,
	}
	created.device = 0
	created.context = 0
	created.dxgiDevice = 0
	created.factory = 0
	created.swapChain = 0
	return canvas, nil
}
