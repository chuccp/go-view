package system

import (
	"net"
	"os"
	"os/user"
	"runtime"
	"time"

	internaldevice "github.com/chuccp/go-view/internal/device"
	"github.com/chuccp/go-view/internal/locale"
)

// SystemInfo describes the runtime host and current process.
type SystemInfo struct {
	GOOS          string
	GOARCH        string
	GoVersion     string
	Hostname      string
	Username      string
	HomeDir       string
	WorkingDir    string
	Locale        string
	CPUCount      int
	GOMAXPROCS    int
	PageSize      int
	ProcessMemory uint64
	ProcessUptime time.Duration
}

// NetworkInterfaceInfo is a snapshot of one network interface.
type NetworkInterfaceInfo struct {
	Index     int
	Name      string
	MTU       int
	Hardware  string
	Addresses []string
	Up        bool
	Loopback  bool
}

// NetworkStatus summarizes interface connectivity.
type NetworkStatus struct {
	Connected  bool
	Interfaces []NetworkInterfaceInfo
}

// SystemLocale returns the host's preferred UI locale as a BCP 47-like tag,
// such as "en-US" or "zh-CN", or "" when unknown.
func SystemLocale() string {
	return locale.System()
}

// Info reads runtime host and current process information.
func Info() SystemInfo {
	hostname, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	workingDir, _ := os.Getwd()
	username := ""
	if current, err := user.Current(); err == nil {
		username = current.Username
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return SystemInfo{
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
		GoVersion:     runtime.Version(),
		Hostname:      hostname,
		Username:      username,
		HomeDir:       home,
		WorkingDir:    workingDir,
		Locale:        SystemLocale(),
		CPUCount:      runtime.NumCPU(),
		GOMAXPROCS:    runtime.GOMAXPROCS(0),
		PageSize:      os.Getpagesize(),
		ProcessMemory: stats.Alloc,
		ProcessUptime: internaldevice.ProcessUptime(),
	}
}

// Network reads the current network interfaces and connectivity.
func Network() NetworkStatus {
	interfaces, err := net.Interfaces()
	if err != nil {
		return NetworkStatus{}
	}
	status := NetworkStatus{Interfaces: make([]NetworkInterfaceInfo, 0, len(interfaces))}
	for _, iface := range interfaces {
		addresses, _ := iface.Addrs()
		values := make([]string, 0, len(addresses))
		for _, address := range addresses {
			values = append(values, address.String())
		}
		up := iface.Flags&net.FlagUp != 0
		loopback := iface.Flags&net.FlagLoopback != 0
		status.Interfaces = append(status.Interfaces, NetworkInterfaceInfo{
			Index:     iface.Index,
			Name:      iface.Name,
			MTU:       iface.MTU,
			Hardware:  iface.HardwareAddr.String(),
			Addresses: values,
			Up:        up,
			Loopback:  loopback,
		})
		if up && !loopback {
			status.Connected = true
		}
	}
	return status
}
