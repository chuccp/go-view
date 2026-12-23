//go:build windows

package win32

import (
	"errors"
	"image"
	"math"
	"unsafe"

	"github.com/chuccp/go-view/view"
	xdraw "golang.org/x/image/draw"
)

const (
	wmSetIcon = 0x0080
	iconSmall = 0
	iconBig   = 1
)

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

var _ interface{ SetIcon(*view.Image) error } = (*win32Window)(nil)

// SetIcon replaces the title-bar and taskbar icons with the supplied bitmap.
// Windows wants a small (title bar) and a large (Alt+Tab) HICON; both are
// rendered from the source at the window DPI.
func (w *win32Window) SetIcon(icon *view.Image) error {
	if w == nil || w.hwnd == 0 || icon == nil || icon.Width <= 0 || icon.Height <= 0 {
		return errors.New("goview: invalid window icon")
	}
	dpi := w.dpi()
	if dpi <= 0 {
		dpi = 96
	}
	smallSize := clampIconSize(int(math.Round(16 * float64(dpi) / 96)))
	largeSize := clampIconSize(int(math.Round(32 * float64(dpi) / 96)))
	small, smallErr := createIcon(icon, smallSize)
	large, largeErr := createIcon(icon, largeSize)
	if small == 0 && large == 0 {
		if smallErr != nil {
			return smallErr
		}
		return largeErr
	}
	if small != 0 {
		procSendMessageW.Call(w.hwnd, wmSetIcon, iconSmall, small)
		if w.iconSmall != 0 {
			procDestroyIcon.Call(w.iconSmall)
		}
		w.iconSmall = small
	}
	if large != 0 {
		procSendMessageW.Call(w.hwnd, wmSetIcon, iconBig, large)
		if w.iconLarge != 0 {
			procDestroyIcon.Call(w.iconLarge)
		}
		w.iconLarge = large
	}
	return nil
}

func clampIconSize(size int) int {
	if size < 8 {
		return 8
	}
	if size > 256 {
		return 256
	}
	return size
}

func createIcon(source *view.Image, size int) (uintptr, error) {
	scaled := scaleIcon(source, size)
	hIcon, err := createHIcon(scaled)
	if err != nil {
		return 0, err
	}
	return hIcon, nil
}

func scaleIcon(source *view.Image, size int) *image.RGBA {
	src := &image.RGBA{
		Pix:    source.Pix,
		Stride: source.Width * 4,
		Rect:   image.Rect(0, 0, source.Width, source.Height),
	}
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst
}

func createHIcon(img *image.RGBA) (uintptr, error) {
	if img == nil || img.Rect.Dx() <= 0 || img.Rect.Dy() <= 0 {
		return 0, errors.New("goview: empty icon image")
	}
	width := img.Rect.Dx()
	height := img.Rect.Dy()
	bmi := bitmapInfo{header: bitmapInfoHeader{
		biWidth:       int32(width),
		biHeight:      -int32(height),
		biPlanes:      1,
		biBitCount:    32,
		biCompression: biRGB,
	}}
	bmi.header.biSize = uint32(unsafe.Sizeof(bmi.header))
	var bits unsafe.Pointer
	hColor, _, _ := procCreateDIBSection.Call(
		0,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hColor == 0 || bits == nil {
		return 0, errors.New("goview: CreateDIBSection for icon failed")
	}
	pixels := unsafe.Slice((*byte)(bits), width*height*4)
	for y := 0; y < height; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+width*4]
		dst := pixels[y*width*4 : (y+1)*width*4]
		for x := 0; x < width; x++ {
			i := x * 4
			dst[i] = src[i+2]
			dst[i+1] = src[i+1]
			dst[i+2] = src[i]
			dst[i+3] = src[i+3]
		}
	}
	maskStride := ((width + 15) / 16) * 2
	mask := make([]byte, maskStride*height)
	hMask, _, _ := procCreateBitmap.Call(
		uintptr(width),
		uintptr(height),
		1,
		1,
		uintptr(unsafe.Pointer(&mask[0])),
	)
	if hMask == 0 {
		procDeleteObject.Call(hColor)
		return 0, errors.New("goview: CreateBitmap for icon failed")
	}
	info := iconInfo{fIcon: 1, hbmMask: hMask, hbmColor: hColor}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&info)))
	procDeleteObject.Call(hMask)
	procDeleteObject.Call(hColor)
	if hIcon == 0 {
		return 0, errors.New("goview: CreateIconIndirect failed")
	}
	return hIcon, nil
}
