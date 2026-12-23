//go:build windows

package win32

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestCreateHIconFromRGBA(t *testing.T) {
	icon := view.NewImage(32, 32)
	for i := 0; i < len(icon.Pix); i += 4 {
		icon.Pix[i] = 0x22
		icon.Pix[i+1] = 0xcc
		icon.Pix[i+2] = 0xee
		icon.Pix[i+3] = 0xff
	}
	scaled := scaleIcon(icon, 16)
	hIcon, err := createHIcon(scaled)
	if err != nil {
		t.Fatal(err)
	}
	if hIcon == 0 {
		t.Fatal("CreateIconIndirect returned no handle")
	}
	procDestroyIcon.Call(hIcon)
}
