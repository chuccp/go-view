package system

import (
	"runtime"
	"testing"
)

func TestInfoReportsRuntimeAndLocale(t *testing.T) {
	info := Info()
	if info.GOOS != runtime.GOOS || info.GOARCH != runtime.GOARCH {
		t.Fatalf("platform = %s/%s, want %s/%s", info.GOOS, info.GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	if info.GoVersion != runtime.Version() {
		t.Fatalf("GoVersion = %q, want %q", info.GoVersion, runtime.Version())
	}
	if info.CPUCount != runtime.NumCPU() || info.GOMAXPROCS != runtime.GOMAXPROCS(0) {
		t.Fatalf("CPU info = %d/%d, want %d/%d", info.CPUCount, info.GOMAXPROCS, runtime.NumCPU(), runtime.GOMAXPROCS(0))
	}
	if info.PageSize <= 0 {
		t.Fatalf("PageSize = %d", info.PageSize)
	}
	if info.Locale != SystemLocale() {
		t.Fatalf("Locale = %q, want %q", info.Locale, SystemLocale())
	}
}

func TestNetworkReportsConsistentConnectivity(t *testing.T) {
	status := Network()
	if !status.Connected {
		return
	}
	for _, iface := range status.Interfaces {
		if iface.Up && !iface.Loopback {
			return
		}
	}
	t.Fatalf("Connected without an up, non-loopback interface: %+v", status.Interfaces)
}
