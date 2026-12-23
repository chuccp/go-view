//go:build windows && (amd64 || arm64)

package win32

import (
	"errors"
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

const (
	d3dDriverHardware = 1
	d3dDriverWARP     = 5
	d3d11SDKVersion   = 7
	d3d11CreateBGRA   = 0x20

	d3d11UsageDefault         = 0
	d3d11BindShaderResource   = 0x8
	d3d11BindRenderTarget     = 0x20
	dxgiUsageRenderTarget     = 0x20
	dxgiSwapEffectDiscard     = 3
	dxgiSwapEffectFlipDiscard = 4
	dxgiScalingStretch        = 0
	dxgiAlphaModeIgnore       = 0
	dxgiSwapChainWaitable     = 64
)

var (
	d3d11DLL                = syscall.NewLazyDLL("d3d11.dll")
	procD3D11CreateDevice   = d3d11DLL.NewProc("D3D11CreateDevice")
	procWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle         = kernel32.NewProc("CloseHandle")

	iidDXGIDevice     = d2dGUID{data1: 0x54ec77fa, data2: 0x1377, data3: 0x44e6, data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidDXGIFactory2   = d2dGUID{data1: 0x50c83a1c, data2: 0xe072, data3: 0x4c48, data4: [8]byte{0x87, 0xb0, 0x36, 0x30, 0xfa, 0x36, 0xa6, 0xd0}}
	iidDXGISurface    = d2dGUID{data1: 0xcafcb56c, data2: 0x6ac3, data3: 0x4889, data4: [8]byte{0xbf, 0x47, 0x9e, 0x23, 0xbb, 0xd2, 0x60, 0xec}}
	iidD3D11Texture2  = d2dGUID{data1: 0x6f15aaf2, data2: 0xd208, data3: 0x4e89, data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	iidDXGISwapChain2 = d2dGUID{data1: 0xa8be2ac4, data2: 0x199f, data3: 0x4946, data4: [8]byte{0xb3, 0x31, 0x79, 0x59, 0x9f, 0xb9, 0x8d, 0xe7}}
)

type dxgiSampleDesc struct {
	count   uint32
	quality uint32
}

type dxgiSwapChainDesc1 struct {
	width       uint32
	height      uint32
	format      uint32
	stereo      int32
	sampleDesc  dxgiSampleDesc
	bufferUsage uint32
	bufferCount uint32
	scaling     uint32
	swapEffect  uint32
	alphaMode   uint32
	flags       uint32
}

type d3d11Texture2DDesc struct {
	width          uint32
	height         uint32
	mipLevels      uint32
	arraySize      uint32
	format         uint32
	sampleDesc     dxgiSampleDesc
	usage          uint32
	bindFlags      uint32
	cpuAccessFlags uint32
	miscFlags      uint32
}

type d3dDeviceCreation struct {
	device       uintptr
	context      uintptr
	dxgiDevice   uintptr
	factory      uintptr
	swapChain    uintptr
	sceneTexture uintptr
	sceneSurface uintptr
	renderTarget uintptr
}

func (d *d3dDeviceCreation) release() {
	if d == nil {
		return
	}
	for _, object := range []uintptr{
		d.renderTarget,
		d.sceneSurface,
		d.sceneTexture,
		d.swapChain,
		d.factory,
		d.dxgiDevice,
		d.context,
		d.device,
	} {
		releaseCOM(object)
	}
	d.renderTarget = 0
	d.sceneSurface = 0
	d.sceneTexture = 0
	d.swapChain = 0
	d.factory = 0
	d.dxgiDevice = 0
	d.context = 0
	d.device = 0
}

type d3d11Canvas struct {
	*d2dCanvas
	hwnd              uintptr
	device            uintptr
	context           uintptr
	dxgiDevice        uintptr
	factory           uintptr
	swapChain         uintptr
	swapChain2        uintptr
	waitable          uintptr
	sceneTexture      uintptr
	sceneSurface      uintptr
	backBuffer        uintptr
	widthDip          float32
	heightDip         float32
	density           float32
	hardware          bool
	swapEffect        uint32
	swapFlags         uint32
	presentSync       uintptr
	composition       bool
	compositionDev    uintptr
	compositionTarget uintptr
	compositionVisual uintptr
}

var _ windowCanvas = (*d3d11Canvas)(nil)

func newD3D11Canvas(hwnd uintptr, widthDip, heightDip, density float32, allowWARP bool) (*d3d11Canvas, error) {
	if hwnd == 0 || widthDip <= 0 || heightDip <= 0 {
		return nil, errors.New("goview: invalid D3D11 canvas")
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
	canvas, err := createD3D11CanvasObjects(created, hwnd, widthDip, heightDip, density, hardware)
	if err != nil {
		created.release()
		return nil, err
	}
	return canvas, nil
}

func createD3DDevice(driver uintptr) (*d3dDeviceCreation, error) {
	if err := procD3D11CreateDevice.Find(); err != nil {
		return nil, fmt.Errorf("goview: load D3D11CreateDevice: %w", err)
	}
	created := &d3dDeviceCreation{}
	var featureLevel uint32
	result, _, _ := procD3D11CreateDevice.Call(
		0,
		driver,
		0,
		d3d11CreateBGRA,
		0,
		0,
		d3d11SDKVersion,
		uintptr(unsafe.Pointer(&created.device)),
		uintptr(unsafe.Pointer(&featureLevel)),
		uintptr(unsafe.Pointer(&created.context)),
	)
	if err := hresultError(result); err != nil {
		created.release()
		return nil, fmt.Errorf("goview: D3D11CreateDevice: %w", err)
	}
	if created.device == 0 || created.context == 0 {
		created.release()
		return nil, errors.New("goview: D3D11CreateDevice returned nil objects")
	}
	if _, err := comCall(created.device, 0, uintptr(unsafe.Pointer(&iidDXGIDevice)), uintptr(unsafe.Pointer(&created.dxgiDevice))); err != nil {
		created.release()
		return nil, fmt.Errorf("goview: query IDXGIDevice: %w", err)
	}
	var adapter uintptr
	if _, err := comCall(created.dxgiDevice, 7, uintptr(unsafe.Pointer(&adapter))); err != nil {
		created.release()
		return nil, fmt.Errorf("goview: IDXGIDevice::GetAdapter: %w", err)
	}
	if _, err := comCall(adapter, 6, uintptr(unsafe.Pointer(&iidDXGIFactory2)), uintptr(unsafe.Pointer(&created.factory))); err != nil {
		releaseCOM(adapter)
		created.release()
		return nil, fmt.Errorf("goview: query IDXGIFactory2: %w", err)
	}
	releaseCOM(adapter)
	return created, nil
}

func createD3D11CanvasObjects(
	created *d3dDeviceCreation,
	hwnd uintptr,
	widthDip, heightDip, density float32,
	hardware bool,
) (*d3d11Canvas, error) {
	widthPx := uint32(math.Ceil(float64(widthDip * density)))
	heightPx := uint32(math.Ceil(float64(heightDip * density)))
	swapDesc := dxgiSwapChainDesc1{
		width:       widthPx,
		height:      heightPx,
		format:      dxgiFormatBGRA,
		sampleDesc:  dxgiSampleDesc{count: 1},
		bufferUsage: dxgiUsageRenderTarget,
		bufferCount: 2,
		scaling:     dxgiScalingStretch,
		swapEffect:  dxgiSwapEffectFlipDiscard,
		alphaMode:   dxgiAlphaModeIgnore,
		flags:       dxgiSwapChainWaitable,
	}
	createSwapChain := func() error {
		_, err := comCall(
			created.factory,
			15,
			created.device,
			hwnd,
			uintptr(unsafe.Pointer(&swapDesc)),
			0,
			0,
			uintptr(unsafe.Pointer(&created.swapChain)),
		)
		return err
	}
	if err := createSwapChain(); err != nil {
		releaseCOM(created.swapChain)
		swapDesc.flags = 0
		created.swapChain = 0
		if retryErr := createSwapChain(); retryErr != nil {
			return nil, fmt.Errorf("goview: CreateSwapChainForHwnd: %w", retryErr)
		}
	}
	if created.swapChain == 0 {
		return nil, errors.New("goview: CreateSwapChainForHwnd returned nil")
	}
	var waitable uintptr
	var swapChain2 uintptr
	presentSync := uintptr(1)
	if swapDesc.flags&dxgiSwapChainWaitable != 0 {
		if _, err := comCall(
			created.swapChain,
			0,
			uintptr(unsafe.Pointer(&iidDXGISwapChain2)),
			uintptr(unsafe.Pointer(&swapChain2)),
		); err != nil {
			return nil, fmt.Errorf("goview: query IDXGISwapChain2: %w", err)
		}
		if _, err := comCall(swapChain2, 31, 1); err != nil {
			releaseCOM(swapChain2)
			return nil, fmt.Errorf("goview: SetMaximumFrameLatency: %w", err)
		}
		waitable = callCOM(swapChain2, 33)
		if waitable == 0 {
			releaseCOM(swapChain2)
			return nil, errors.New("goview: frame latency waitable object unavailable")
		}
		presentSync = 0
	}
	target, sceneTexture, sceneSurface, err := createD3D11SceneTarget(
		created.device, widthPx, heightPx, widthDip, heightDip, density, d2dAlphaModeIgnore,
	)
	if err != nil {
		if waitable != 0 {
			procCloseHandle.Call(waitable)
		}
		releaseCOM(swapChain2)
		return nil, err
	}
	canvas := &d3d11Canvas{
		d2dCanvas:    target,
		hwnd:         hwnd,
		device:       created.device,
		context:      created.context,
		dxgiDevice:   created.dxgiDevice,
		factory:      created.factory,
		swapChain:    created.swapChain,
		swapChain2:   swapChain2,
		waitable:     waitable,
		sceneTexture: sceneTexture,
		sceneSurface: sceneSurface,
		widthDip:     widthDip,
		heightDip:    heightDip,
		density:      density,
		hardware:     hardware,
		swapEffect:   dxgiSwapEffectFlipDiscard,
		swapFlags:    swapDesc.flags,
		presentSync:  presentSync,
	}
	created.renderTarget = 0
	created.sceneSurface = 0
	created.sceneTexture = 0
	created.swapChain = 0
	created.factory = 0
	created.dxgiDevice = 0
	created.context = 0
	created.device = 0
	return canvas, nil
}

func createD3D11SceneTarget(
	device uintptr,
	widthPx, heightPx uint32,
	widthDip, heightDip, density float32,
	alphaMode uint32,
) (*d2dCanvas, uintptr, uintptr, error) {
	textureDesc := d3d11Texture2DDesc{
		width:      widthPx,
		height:     heightPx,
		mipLevels:  1,
		arraySize:  1,
		format:     dxgiFormatBGRA,
		sampleDesc: dxgiSampleDesc{count: 1},
		usage:      d3d11UsageDefault,
		bindFlags:  d3d11BindRenderTarget | d3d11BindShaderResource,
	}
	var sceneTexture uintptr
	if _, err := comCall(
		device,
		5,
		uintptr(unsafe.Pointer(&textureDesc)),
		0,
		uintptr(unsafe.Pointer(&sceneTexture)),
	); err != nil {
		return nil, 0, 0, fmt.Errorf("goview: CreateTexture2D: %w", err)
	}
	var surface uintptr
	if _, err := comCall(
		sceneTexture,
		0,
		uintptr(unsafe.Pointer(&iidDXGISurface)),
		uintptr(unsafe.Pointer(&surface)),
	); err != nil {
		releaseCOM(sceneTexture)
		return nil, 0, 0, fmt.Errorf("goview: query IDXGISurface: %w", err)
	}
	props := d2dRenderTargetProperties{
		renderTargetType: 0,
		pixelFormat:      d2dPixelFormat{format: dxgiFormatBGRA, alphaMode: alphaMode},
		dpiX:             96 * density,
		dpiY:             96 * density,
	}
	var targetHandle uintptr
	if _, err := comCall(
		d2dFactory,
		15,
		surface,
		uintptr(unsafe.Pointer(&props)),
		uintptr(unsafe.Pointer(&targetHandle)),
	); err != nil {
		releaseCOM(surface)
		releaseCOM(sceneTexture)
		return nil, 0, 0, fmt.Errorf("goview: CreateDxgiSurfaceRenderTarget: %w", err)
	}
	target, err := newD2DCanvasForTarget(targetHandle, widthDip, heightDip, density)
	if err != nil {
		releaseCOM(surface)
		releaseCOM(sceneTexture)
		return nil, 0, 0, err
	}
	return target, sceneTexture, surface, nil
}

func (c *d3d11Canvas) SupportsPartialPaint() bool { return true }

func (c *d3d11Canvas) ClipBounds() view.Rect {
	if c == nil || c.d2dCanvas == nil {
		return view.Rect{}
	}
	return c.d2dCanvas.ClipBounds()
}

func (c *d3d11Canvas) metrics() canvasMetrics {
	if c == nil {
		return canvasMetrics{}
	}
	return canvasMetrics{width: c.widthDip, height: c.heightDip, density: c.density}
}

func (c *d3d11Canvas) renderer() canvasRenderer {
	backend := "Win32 D3D11 WARP"
	if c != nil && c.hardware {
		backend = "Win32 D3D11"
	}
	if c != nil && c.composition {
		backend = "Win32 DirectComposition D3D11"
		if !c.hardware {
			backend += " WARP"
		}
	}
	return canvasRenderer{backend: backend, accelerated: c != nil && c.hardware}
}

func (c *d3d11Canvas) needsWindowDC() bool { return false }

func (c *d3d11Canvas) waitFrame(stop <-chan struct{}) bool {
	if c == nil || c.waitable == 0 {
		return true
	}
	for {
		select {
		case <-stop:
			return false
		default:
		}
		result, _, _ := procWaitForSingleObject.Call(c.waitable, 16)
		switch result {
		case 0:
			return true
		case 0x102:
			continue
		default:
			return false
		}
	}
}

func (c *d3d11Canvas) resizeSurface(widthDip, heightDip, density float32) error {
	if c == nil || c.swapChain == 0 || c.device == 0 {
		return errors.New("goview: D3D11 surface is unavailable")
	}
	if widthDip <= 0 || heightDip <= 0 {
		return errors.New("goview: invalid D3D11 surface size")
	}
	if density <= 0 {
		density = 1
	}
	densityChanged := absFloat32(c.density-density) >= 0.001
	shared := d2dSharedCache{}
	if c.d2dCanvas != nil {
		_ = c.d2dCanvas.presentFrame(0)
		if !densityChanged {
			shared = c.d2dCanvas.takeSharedCache()
		}
		c.d2dCanvas.dispose()
		c.d2dCanvas = nil
	}
	releaseCOM(c.backBuffer)
	c.backBuffer = 0
	releaseCOM(c.sceneSurface)
	c.sceneSurface = 0
	releaseCOM(c.sceneTexture)
	c.sceneTexture = 0
	callCOM(c.context, 33, 0, 0, 0)
	callCOM(c.context, 110)
	callCOM(c.context, 111)

	widthPx := uint32(math.Ceil(float64(widthDip * density)))
	heightPx := uint32(math.Ceil(float64(heightDip * density)))
	if _, err := comCall(
		c.swapChain,
		13,
		0,
		uintptr(widthPx),
		uintptr(heightPx),
		dxgiFormatBGRA,
		uintptr(c.swapFlags),
	); err != nil {
		return fmt.Errorf("goview: ResizeBuffers: %w", err)
	}
	target, sceneTexture, sceneSurface, err := createD3D11SceneTarget(
		c.device, widthPx, heightPx, widthDip, heightDip, density,
		func() uint32 {
			if c.composition {
				return d2dAlphaModePremult
			}
			return d2dAlphaModeIgnore
		}(),
	)
	if err != nil {
		return err
	}
	target.adoptSharedCache(shared)
	c.d2dCanvas = target
	c.sceneTexture = sceneTexture
	c.sceneSurface = sceneSurface
	c.widthDip = widthDip
	c.heightDip = heightDip
	c.density = density
	return nil
}

func (c *d3d11Canvas) beginFrame() {
	if c != nil && c.d2dCanvas != nil {
		c.d2dCanvas.beginFrame()
	}
}

func (c *d3d11Canvas) presentFrame(uintptr) bool {
	if c == nil || c.d2dCanvas == nil || c.context == 0 || c.swapChain == 0 {
		return false
	}
	if !c.d2dCanvas.presentFrame(0) {
		return false
	}
	if c.backBuffer == 0 {
		if _, err := comCall(
			c.swapChain,
			9,
			0,
			uintptr(unsafe.Pointer(&iidD3D11Texture2)),
			uintptr(unsafe.Pointer(&c.backBuffer)),
		); err != nil {
			return false
		}
	}
	if _, err := comCall(c.context, 47, c.backBuffer, c.sceneTexture); err != nil {
		releaseCOM(c.backBuffer)
		c.backBuffer = 0
		return false
	}
	if _, err := comCall(c.swapChain, 8, c.presentSync, 0); err != nil {
		releaseCOM(c.backBuffer)
		c.backBuffer = 0
		return false
	}
	releaseCOM(c.backBuffer)
	c.backBuffer = 0
	if c.composition && c.compositionDev != 0 {
		if _, err := comCall(c.compositionDev, 3); err != nil {
			return false
		}
	}
	return true
}

func (c *d3d11Canvas) dispose() {
	if c == nil {
		return
	}
	if c.d2dCanvas != nil {
		c.d2dCanvas.dispose()
		c.d2dCanvas = nil
	}
	releaseCOM(c.backBuffer)
	c.backBuffer = 0
	releaseCOM(c.sceneSurface)
	c.sceneSurface = 0
	releaseCOM(c.sceneTexture)
	c.sceneTexture = 0
	if c.compositionVisual != 0 {
		callCOM(c.compositionVisual, 15, 0)
		if c.compositionDev != 0 {
			callCOM(c.compositionDev, 3)
		}
	}
	releaseCOM(c.compositionVisual)
	c.compositionVisual = 0
	releaseCOM(c.compositionTarget)
	c.compositionTarget = 0
	releaseCOM(c.compositionDev)
	c.compositionDev = 0
	releaseCOM(c.swapChain)
	c.swapChain = 0
	releaseCOM(c.swapChain2)
	c.swapChain2 = 0
	if c.waitable != 0 {
		procCloseHandle.Call(c.waitable)
		c.waitable = 0
	}
	releaseCOM(c.factory)
	c.factory = 0
	releaseCOM(c.dxgiDevice)
	c.dxgiDevice = 0
	releaseCOM(c.context)
	c.context = 0
	releaseCOM(c.device)
	c.device = 0
}
