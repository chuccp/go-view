//go:build darwin

package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/cstrings"
	"github.com/ebitengine/purego/objc"
)

var (
	avOnce sync.Once
	avErr  error
)

func ensureAVFoundation() error {
	avOnce.Do(func() {
		_, avErr = purego.Dlopen(
			"/System/Library/Frameworks/AVFoundation.framework/AVFoundation",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
	})
	return avErr
}

func ProbeMediaDevices(kind MediaKind) ([]MediaReading, error) {
	if kind == MediaAudioOutput {
		return macAudioOutputs()
	}
	if err := ensureAVFoundation(); err != nil {
		return nil, fmt.Errorf("device: load AVFoundation: %w", err)
	}
	mediaType := "vide"
	if kind == MediaMicrophone {
		mediaType = "soun"
	}
	class := objc.GetClass("AVCaptureDevice")
	if class == 0 {
		return nil, errors.New("device: AVCaptureDevice is unavailable")
	}
	array := objc.ID(class).Send(avSelector("devicesWithMediaType:"), avString(mediaType))
	if array == 0 {
		return nil, nil
	}
	defaultDevice := objc.ID(class).Send(avSelector("defaultDeviceWithMediaType:"), avString(mediaType))
	count := objc.Send[uint64](array, avSelector("count"))
	devices := make([]MediaReading, 0, count)
	for i := uint64(0); i < count; i++ {
		device := array.Send(avSelector("objectAtIndex:"), i)
		if device == 0 {
			continue
		}
		id := avNSString(device.Send(avSelector("uniqueID")))
		name := avNSString(device.Send(avSelector("localizedName")))
		if id == "" {
			id = name
		}
		devices = append(devices, MediaReading{
			ID:      id,
			Name:    name,
			Kind:    kind,
			Default: defaultDevice != 0 && device == defaultDevice,
		})
	}
	return devices, nil
}

func ProbeMediaPermission(kind MediaKind) (PermissionReading, error) {
	if err := ensureAVFoundation(); err != nil {
		return PermissionUnknown, err
	}
	mediaType := "vide"
	if kind == MediaMicrophone {
		mediaType = "soun"
	}
	status := objc.Send[int64](
		objc.ID(objc.GetClass("AVCaptureDevice")),
		avSelector("authorizationStatusForMediaType:"),
		avString(mediaType),
	)
	return avPermissionReading(status), nil
}

func ProbeRequestMediaPermission(ctx context.Context, kind MediaKind) (PermissionReading, error) {
	state, err := ProbeMediaPermission(kind)
	if err != nil || state != PermissionNotDetermined {
		return state, err
	}
	mediaType := "vide"
	if kind == MediaMicrophone {
		mediaType = "soun"
	}
	result := make(chan bool, 1)
	block := objc.NewBlock(func(_ objc.Block, granted bool) {
		result <- granted
	})
	objc.ID(objc.GetClass("AVCaptureDevice")).Send(
		avSelector("requestAccessForMediaType:completionHandler:"),
		avString(mediaType),
		block,
	)
	block.Release()
	select {
	case granted := <-result:
		if granted {
			return PermissionGranted, nil
		}
		return PermissionDenied, nil
	case <-ctx.Done():
		return PermissionNotDetermined, ctx.Err()
	}
}

func avPermissionReading(status int64) PermissionReading {
	switch status {
	case 0:
		return PermissionNotDetermined
	case 1:
		return PermissionRestricted
	case 2:
		return PermissionDenied
	case 3:
		return PermissionGranted
	default:
		return PermissionUnknown
	}
}

func avString(value string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(avSelector("stringWithUTF8String:"), value)
}

func avNSString(value objc.ID) string {
	if value == 0 {
		return ""
	}
	return cstrings.NSStringToString(value)
}

var avSelectorCache sync.Map

func avSelector(name string) objc.SEL {
	if value, ok := avSelectorCache.Load(name); ok {
		return value.(objc.SEL)
	}
	selector := objc.RegisterName(name)
	avSelectorCache.Store(name, selector)
	return selector
}

func macAudioOutputs() ([]MediaReading, error) {
	output, err := exec.Command("system_profiler", "SPAudioDataType", "-json").Output()
	if err != nil {
		return nil, fmt.Errorf("device: enumerate CoreAudio outputs: %w", err)
	}
	var document struct {
		Items []struct {
			Devices []map[string]any `json:"_items"`
		} `json:"SPAudioDataType"`
	}
	if err := json.Unmarshal(output, &document); err != nil {
		return nil, err
	}
	var result []MediaReading
	for _, group := range document.Items {
		for _, item := range group.Devices {
			if !jsonHasNumber(item["coreaudio_device_output"]) &&
				item["coreaudio_output_source"] == nil {
				continue
			}
			name, _ := item["_name"].(string)
			manufacturer, _ := item["coreaudio_device_manufacturer"].(string)
			defaultDevice := item["coreaudio_default_audio_output_device"] == "spaudio_yes" ||
				item["coreaudio_default_audio_system_device"] == "spaudio_yes"
			result = append(result, MediaReading{
				ID:           "coreaudio:" + name,
				Name:         name,
				Manufacturer: manufacturer,
				Kind:         MediaAudioOutput,
				Default:      defaultDevice,
			})
		}
	}
	return result, nil
}

func jsonHasNumber(value any) bool {
	_, ok := value.(float64)
	return ok
}
