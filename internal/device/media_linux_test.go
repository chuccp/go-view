//go:build linux

package device

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseLinuxPCM(t *testing.T) {
	text := "00-00: ALC295 Analog : playback 1 : capture 1\n" +
		"00-03: HDMI 0 : playback 1\n" +
		"01-00: USB Audio : playback 1 : capture 1\n" +
		"invalid line\n"
	readings := parseLinuxPCM(text)
	want := []MediaReading{
		{ID: "linux:alsa:00-00:playback", Name: "ALC295 Analog", Kind: MediaAudioOutput},
		{ID: "linux:alsa:00-00:capture", Name: "ALC295 Analog", Kind: MediaMicrophone},
		{ID: "linux:alsa:00-03:playback", Name: "HDMI 0", Kind: MediaAudioOutput},
		{ID: "linux:alsa:01-00:playback", Name: "USB Audio", Kind: MediaAudioOutput},
		{ID: "linux:alsa:01-00:capture", Name: "USB Audio", Kind: MediaMicrophone},
	}
	if !reflect.DeepEqual(readings, want) {
		t.Fatalf("parseLinuxPCM = %+v, want %+v", readings, want)
	}
	outputs := filterMediaKind(readings, MediaAudioOutput)
	if len(outputs) != 3 {
		t.Fatalf("audio outputs = %+v", outputs)
	}
	microphones := filterMediaKind(readings, MediaMicrophone)
	if len(microphones) != 2 {
		t.Fatalf("microphones = %+v", microphones)
	}
}

func TestLinuxAudioReadingsMissingFile(t *testing.T) {
	readings, err := linuxAudioReadings(filepath.Join(t.TempDir(), "missing"))
	if err != nil || readings != nil {
		t.Fatalf("readings = %+v, err = %v", readings, err)
	}
}

func TestLinuxCameraReadings(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "usb-device")
	if err := os.Mkdir(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"video0", "video1", "video2"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		deviceName := "Integrated Camera"
		if name == "video2" {
			deviceName = "Virtual Camera"
		}
		if err := os.WriteFile(filepath.Join(dir, "name"), []byte(deviceName+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if name != "video2" {
			if err := os.Symlink(shared, filepath.Join(dir, "device")); err != nil {
				t.Fatal(err)
			}
		}
	}
	readings, err := linuxCameraReadings(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []MediaReading{
		{ID: "linux:video0", Name: "Integrated Camera", Kind: MediaCamera},
		{ID: "linux:video2", Name: "Virtual Camera", Kind: MediaCamera},
	}
	if !reflect.DeepEqual(readings, want) {
		t.Fatalf("readings = %+v, want %+v", readings, want)
	}
}

func TestLinuxMediaPermissions(t *testing.T) {
	for _, kind := range []MediaKind{MediaCamera, MediaMicrophone} {
		state, err := ProbeMediaPermission(kind)
		if err != nil || state != PermissionGranted {
			t.Fatalf("ProbeMediaPermission(%q) = %q, %v", kind, state, err)
		}
		state, err = ProbeRequestMediaPermission(context.Background(), kind)
		if err != nil || state != PermissionGranted {
			t.Fatalf("ProbeRequestMediaPermission(%q) = %q, %v", kind, state, err)
		}
	}
	if _, err := ProbeMediaPermission(MediaAudioOutput); err == nil {
		t.Fatal("audio output permission was accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ProbeRequestMediaPermission(ctx, MediaCamera); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request error = %v", err)
	}
}
