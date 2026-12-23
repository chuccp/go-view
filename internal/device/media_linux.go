//go:build linux

package device

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	linuxVideoClass = "/sys/class/video4linux"
	linuxPCMProc    = "/proc/asound/pcm"
)

func ProbeMediaDevices(kind MediaKind) ([]MediaReading, error) {
	switch kind {
	case MediaCamera:
		return linuxCameraReadings(linuxVideoClass)
	case MediaMicrophone, MediaAudioOutput:
		readings, err := linuxAudioReadings(linuxPCMProc)
		if err != nil {
			return nil, err
		}
		return filterMediaKind(readings, kind), nil
	default:
		return nil, fmt.Errorf("device: unsupported media kind %q", kind)
	}
}

func ProbeMediaPermission(kind MediaKind) (PermissionReading, error) {
	switch kind {
	case MediaCamera, MediaMicrophone:
		return PermissionGranted, nil
	default:
		return PermissionUnknown, fmt.Errorf("device: unsupported media kind %q", kind)
	}
}

func ProbeRequestMediaPermission(ctx context.Context, kind MediaKind) (PermissionReading, error) {
	if err := ctx.Err(); err != nil {
		return PermissionUnknown, err
	}
	return ProbeMediaPermission(kind)
}

func linuxCameraReadings(root string) ([]MediaReading, error) {
	paths, err := filepath.Glob(filepath.Join(root, "video*"))
	if err != nil {
		return nil, err
	}
	slices.Sort(paths)
	readings := make([]MediaReading, 0, len(paths))
	seen := make(map[string]bool)
	for _, path := range paths {
		name := readText(filepath.Join(path, "name"))
		if name == "" {
			continue
		}
		device, err := filepath.EvalSymlinks(filepath.Join(path, "device"))
		if err != nil || device == "" {
			device = path
		}
		if seen[device] {
			continue
		}
		seen[device] = true
		readings = append(readings, MediaReading{
			ID:   "linux:" + filepath.Base(path),
			Name: name,
			Kind: MediaCamera,
		})
	}
	return readings, nil
}

func linuxAudioReadings(path string) ([]MediaReading, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseLinuxPCM(string(data)), nil
}

func parseLinuxPCM(text string) []MediaReading {
	readings := make([]MediaReading, 0)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, " : ")
		if len(fields) < 2 {
			continue
		}
		head := strings.SplitN(fields[0], ": ", 2)
		if len(head) != 2 {
			continue
		}
		address := strings.TrimSpace(head[0])
		name := strings.TrimSpace(head[1])
		if address == "" || name == "" {
			continue
		}
		baseID := "linux:alsa:" + address
		for _, direction := range fields[1:] {
			direction = strings.TrimSpace(direction)
			switch {
			case strings.HasPrefix(direction, "playback"):
				readings = append(readings, MediaReading{
					ID:   baseID + ":playback",
					Name: name,
					Kind: MediaAudioOutput,
				})
			case strings.HasPrefix(direction, "capture"):
				readings = append(readings, MediaReading{
					ID:   baseID + ":capture",
					Name: name,
					Kind: MediaMicrophone,
				})
			}
		}
	}
	return readings
}

func filterMediaKind(readings []MediaReading, kind MediaKind) []MediaReading {
	return slices.DeleteFunc(slices.Clone(readings), func(reading MediaReading) bool {
		return reading.Kind != kind
	})
}
