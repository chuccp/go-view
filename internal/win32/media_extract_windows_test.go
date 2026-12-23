//go:build windows

package win32

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/chuccp/go-view/internal/system"
)

func TestExtractionTargets(t *testing.T) {
	audio, keyframes := extractionTargets(system.MediaExtractionOptions{})
	if !audio || !keyframes {
		t.Fatalf("zero options = audio:%v keyframes:%v", audio, keyframes)
	}
	audio, keyframes = extractionTargets(system.MediaExtractionOptions{ExtractAudio: true})
	if !audio || keyframes {
		t.Fatalf("audio only = audio:%v keyframes:%v", audio, keyframes)
	}
	audio, keyframes = extractionTargets(system.MediaExtractionOptions{ExtractKeyframes: true})
	if audio || !keyframes {
		t.Fatalf("keyframes only = audio:%v keyframes:%v", audio, keyframes)
	}
}

func TestSanitizeFramePrefix(t *testing.T) {
	if got := sanitizeFramePrefix(`..\review:帧`); got != "review" {
		t.Fatalf("prefix = %q", got)
	}
	if got := sanitizeFramePrefix(""); got != "frame" {
		t.Fatalf("empty prefix = %q", got)
	}
}

func TestMonoWAVWriterConvertsToASRFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "asr.wav")
	writer, err := newMonoWAVWriter(path, 44100, 2, 16, 4)
	if err != nil {
		t.Fatal(err)
	}
	const frames = 44100
	raw := make([]byte, frames*4)
	for frame := 0; frame < frames; frame++ {
		value := int16(12000 * math.Sin(2*math.Pi*440*float64(frame)/44100))
		binary.LittleEndian.PutUint16(raw[frame*4:frame*4+2], uint16(value))
		binary.LittleEndian.PutUint16(raw[frame*4+2:frame*4+4], uint16(value))
	}
	if err := writer.write(raw, 4); err != nil {
		t.Fatal(err)
	}
	if err := writer.finalize(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" ||
		string(data[12:16]) != "fmt " {
		t.Fatalf("invalid WAV output: %d bytes", len(data))
	}
	if got := binary.LittleEndian.Uint32(data[24:28]); got != 16000 {
		t.Fatalf("WAV sample rate = %d", got)
	}
	if got := binary.LittleEndian.Uint16(data[22:24]); got != 1 {
		t.Fatalf("WAV channels = %d", got)
	}
	if size := binary.LittleEndian.Uint32(data[40:44]); size < 31500 || size > 33000 {
		t.Fatalf("resampled audio data size = %d", size)
	}
}
