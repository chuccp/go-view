package device

import (
	"context"

	internaldevice "github.com/chuccp/go-view/internal/device"
)

// Cameras returns available video capture devices.
func Cameras() ([]MediaDevice, error) {
	return mediaDevices(internaldevice.MediaCamera)
}

// Microphones returns available audio input devices.
func Microphones() ([]MediaDevice, error) {
	return mediaDevices(internaldevice.MediaMicrophone)
}

// AudioOutputs returns available audio playback devices.
func AudioOutputs() ([]MediaDevice, error) {
	return mediaDevices(internaldevice.MediaAudioOutput)
}

func mediaDevices(kind internaldevice.MediaKind) ([]MediaDevice, error) {
	readings, err := internaldevice.ProbeMediaDevices(kind)
	if err != nil {
		return nil, err
	}
	if readings == nil {
		return nil, nil
	}
	devices := make([]MediaDevice, len(readings))
	for i, reading := range readings {
		devices[i] = convertMediaDevice(reading)
	}
	return devices, nil
}

// CameraPermission returns camera permission without prompting.
func CameraPermission() (PermissionState, error) {
	return mediaPermission(internaldevice.MediaCamera)
}

// MicrophonePermission returns microphone permission without prompting.
func MicrophonePermission() (PermissionState, error) {
	return mediaPermission(internaldevice.MediaMicrophone)
}

func mediaPermission(kind internaldevice.MediaKind) (PermissionState, error) {
	reading, err := internaldevice.ProbeMediaPermission(kind)
	if err != nil {
		return PermissionUnknown, err
	}
	return convertPermission(reading), nil
}

// RequestCameraPermission prompts when permission has not been determined.
func RequestCameraPermission(ctx context.Context) (PermissionState, error) {
	return requestMediaPermission(ctx, internaldevice.MediaCamera)
}

// RequestMicrophonePermission prompts when permission has not been determined.
func RequestMicrophonePermission(ctx context.Context) (PermissionState, error) {
	return requestMediaPermission(ctx, internaldevice.MediaMicrophone)
}

func requestMediaPermission(ctx context.Context, kind internaldevice.MediaKind) (PermissionState, error) {
	reading, err := internaldevice.ProbeRequestMediaPermission(ctx, kind)
	if err != nil {
		return convertPermission(reading), err
	}
	return convertPermission(reading), nil
}
