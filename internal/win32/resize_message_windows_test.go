//go:build windows

package win32

import (
	"testing"

	"github.com/chuccp/go-view/internal/system"
)

type resizeSettleHost struct {
	system.Host
	fullRedraws int
}

func (h *resizeSettleHost) RequestFullRedraw() {
	h.fullRedraws++
}

func TestExitSizeMoveRequestsFinalFullRedraw(t *testing.T) {
	host := &resizeSettleHost{}
	window := &win32Window{host: host}
	if handled, _ := window.handleChromeMessage(wmEnterSizeMove, 0, 0); !handled {
		t.Fatal("WM_ENTERSIZEMOVE was not handled")
	}
	if host.fullRedraws != 0 {
		t.Fatalf("entering size/move requested redraw: %d", host.fullRedraws)
	}
	if handled, _ := window.handleChromeMessage(wmExitSizeMove, 0, 0); !handled {
		t.Fatal("WM_EXITSIZEMOVE was not handled")
	}
	if host.fullRedraws != 1 {
		t.Fatalf("exiting size/move full redraws = %d, want 1", host.fullRedraws)
	}
	// A plain move also uses the size/move loop; it must not leave a persistent
	// animation or stale frame by failing to invalidate when the loop ends.
	if handled, _ := window.handleChromeMessage(wmExitSizeMove, 0, 0); !handled || host.fullRedraws != 2 {
		t.Fatalf("second exit handled=%v redraws=%d", handled, host.fullRedraws)
	}
}
