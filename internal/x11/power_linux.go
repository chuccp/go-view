//go:build linux

package x11

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chuccp/go-view/internal/system"
)

var _ system.PowerBackend = (*Platform)(nil)

// KeepAwake starts a systemd inhibitor until the returned release is called.
func (p *Platform) KeepAwake(reason string, keepDisplayOn bool) (func(), error) {
	if p == nil {
		return nil, errors.New("goview: nil X11 platform")
	}
	if reason == "" {
		reason = "go-view background work"
	}
	what := "sleep"
	if keepDisplayOn {
		what = "idle:sleep"
	}
	command := exec.Command(
		"systemd-inhibit",
		"--what="+what,
		"--mode=block",
		"--why="+reason,
		"sleep",
		"infinity",
	)
	if err := command.Start(); err != nil {
		return nil, err
	}
	p.powerMu.Lock()
	if p.inhibitors == nil {
		p.inhibitors = make(map[int]*exec.Cmd)
	}
	p.nextInhibitor++
	id := p.nextInhibitor
	p.inhibitors[id] = command
	p.powerMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.powerMu.Lock()
			delete(p.inhibitors, id)
			p.powerMu.Unlock()
			stopProcess(command)
		})
	}, nil
}

// IsOnBattery scans Linux power supplies for a discharging battery.
func (p *Platform) IsOnBattery() bool {
	directories, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, directory := range directories {
		kind := strings.TrimSpace(readPowerFile(filepath.Join(directory, "type")))
		status := strings.TrimSpace(readPowerFile(filepath.Join(directory, "status")))
		if strings.EqualFold(kind, "battery") &&
			(strings.EqualFold(status, "discharging") || strings.EqualFold(status, "not charging")) {
			return true
		}
	}
	return false
}

// IdleTime is unavailable without an XScreenSaver extension.
func (p *Platform) IdleTime() time.Duration { return 0 }

// SetPowerEventHandler is not implemented by the X11 backend yet.
func (p *Platform) SetPowerEventHandler(func(system.PowerEvent)) bool { return false }

func (p *Platform) releaseInhibitors() {
	if p == nil {
		return
	}
	p.powerMu.Lock()
	commands := slices.Collect(maps.Values(p.inhibitors))
	p.inhibitors = nil
	p.powerMu.Unlock()
	for _, command := range commands {
		stopProcess(command)
	}
}

func stopProcess(command *exec.Cmd) {
	if command == nil || command.Process == nil {
		return
	}
	_ = command.Process.Kill()
	_ = command.Wait()
}

func readPowerFile(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}
