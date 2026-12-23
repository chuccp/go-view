package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProbeMP4Reader(t *testing.T) {
	data := makeMP4Fixture()
	result, err := ProbeReaderAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if result.Format.Name != "mp4" || result.Format.Duration != 5*time.Second {
		t.Fatalf("format = %+v", result.Format)
	}
	if len(result.Streams) != 2 {
		t.Fatalf("streams = %d", len(result.Streams))
	}
	if result.Format.Tags["title"] != "Probe Movie" {
		t.Fatalf("format tags = %+v", result.Format.Tags)
	}
	video := result.Streams[0]
	if video.Type != StreamVideo || video.Codec != "h264" ||
		video.Width != 1280 || video.Height != 720 ||
		video.FrameRate != 30 || video.Rotation != -90 {
		t.Fatalf("video = %+v", video)
	}
	audio := result.Streams[1]
	if audio.Type != StreamAudio || audio.Codec != "aac" ||
		audio.SampleRate != 44100 || audio.Channels != 2 {
		t.Fatalf("audio = %+v", audio)
	}
}

func TestProbeAudioFormats(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		codec string
	}{
		{name: "wav", data: makeWAVFixture(), codec: "pcm_s16le"},
		{name: "mp3", data: makeMP3Fixture(), codec: "mp3"},
		{name: "flac", data: makeFLACFixture(), codec: "flac"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ProbeReaderAt(bytes.NewReader(tt.data), int64(len(tt.data)))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Streams) != 1 || result.Streams[0].Type != StreamAudio {
				t.Fatalf("streams = %+v", result.Streams)
			}
			stream := result.Streams[0]
			if stream.Codec != tt.codec || stream.SampleRate <= 0 || stream.Channels <= 0 {
				t.Fatalf("stream = %+v", stream)
			}
			if result.Format.Duration <= 0 || result.Format.BitRate <= 0 {
				t.Fatalf("format = %+v", result.Format)
			}
			if tt.name == "mp3" && result.Format.Tags["title"] != "Probe Song" {
				t.Fatalf("tags = %+v", result.Format.Tags)
			}
		})
	}
}

func TestProbeFileAndURLRange(t *testing.T) {
	data := makeMP4Fixture()
	path := filepath.Join(t.TempDir(), "sample.mp4")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if result, err := ProbeFile(path); err != nil || result.Format.Name != "mp4" {
		t.Fatalf("ProbeFile = %+v, %v", result, err)
	}

	var ranged bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.Header.Get("Range") == "" {
				t.Error("ProbeURL issued a GET without Range")
			} else {
				ranged = true
			}
		}
		http.ServeContent(w, r, "sample.mp4", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := ProbeURL(ctx, server.URL+"/sample.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if !ranged || result.Format.Name != "mp4" || len(result.Streams) != 2 {
		t.Fatalf("ranged=%v result=%+v", ranged, result)
	}
}

func TestProbeUnsupportedAndInvalidSource(t *testing.T) {
	if _, err := ProbeReaderAt(bytes.NewReader([]byte("not media")), 9); err != ErrProbeUnsupported {
		t.Fatalf("unsupported error = %v", err)
	}
	if _, err := ProbeReaderAt(nil, 1); err != ErrProbeSource {
		t.Fatalf("nil source error = %v", err)
	}
}

func TestCachedReaderAtCrossesBlockBoundary(t *testing.T) {
	data := make([]byte, 2*probeCacheBlockSize)
	for i := range data {
		data[i] = byte(i)
	}
	reader := newCachedReaderAt(bytes.NewReader(data), int64(len(data)))
	off := probeCacheBlockSize - 7
	var got [8]byte
	if n, err := reader.ReadAt(got[:], off); err != nil || n != len(got) {
		t.Fatalf("ReadAt = %d, %v", n, err)
	}
	if !bytes.Equal(got[:], data[off:off+8]) {
		t.Fatalf("cross-boundary bytes = %v", got)
	}
	large := make([]byte, probeCacheBlockSize+1024)
	if n, err := reader.ReadAt(large, 0); err != nil || n != len(large) {
		t.Fatalf("large ReadAt = %d, %v", n, err)
	}
	if !bytes.Equal(large, data[:len(large)]) {
		t.Fatal("large read returned wrong bytes")
	}
}

func makeMP4Fixture() []byte {
	ftyp := mp4FixtureBox("ftyp", []byte("isom\x00\x00\x02\x00isom"))
	mvhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mvhd[12:16], 1000)
	binary.BigEndian.PutUint32(mvhd[16:20], 5000)

	videoTkhd := make([]byte, 80)
	binary.BigEndian.PutUint32(videoTkhd[36:40], 0)
	binary.BigEndian.PutUint32(videoTkhd[40:44], 0x10000)
	binary.BigEndian.PutUint32(videoTkhd[44:48], 0)
	binary.BigEndian.PutUint32(videoTkhd[48:52], 0xffff0000)
	binary.BigEndian.PutUint32(videoTkhd[72:76], 1280<<16)
	binary.BigEndian.PutUint32(videoTkhd[76:80], 720<<16)
	videoMdhd := make([]byte, 24)
	binary.BigEndian.PutUint32(videoMdhd[12:16], 90000)
	binary.BigEndian.PutUint32(videoMdhd[16:20], 450000)
	videoHdlr := make([]byte, 12)
	copy(videoHdlr[8:12], "vide")
	videoSample := make([]byte, 36)
	binary.BigEndian.PutUint16(videoSample[24:26], 1280)
	binary.BigEndian.PutUint16(videoSample[26:28], 720)
	videoStsd := append(make([]byte, 8), mp4FixtureBox("avc1", videoSample)...)
	binary.BigEndian.PutUint32(videoStsd[4:8], 1)
	videoStts := make([]byte, 16)
	binary.BigEndian.PutUint32(videoStts[4:8], 1)
	binary.BigEndian.PutUint32(videoStts[8:12], 150)
	binary.BigEndian.PutUint32(videoStts[12:16], 3000)
	videoStsz := make([]byte, 12)
	binary.BigEndian.PutUint32(videoStsz[4:8], 5000)
	binary.BigEndian.PutUint32(videoStsz[8:12], 150)
	videoStbl := mp4FixtureBox("stbl",
		mp4FixtureBox("stsd", videoStsd),
		mp4FixtureBox("stts", videoStts),
		mp4FixtureBox("stsz", videoStsz),
	)
	videoMdia := mp4FixtureBox("mdia",
		mp4FixtureBox("mdhd", videoMdhd),
		mp4FixtureBox("hdlr", videoHdlr),
		mp4FixtureBox("minf", videoStbl),
	)
	videoTrak := mp4FixtureBox("trak",
		mp4FixtureBox("tkhd", videoTkhd),
		videoMdia,
	)

	audioTkhd := make([]byte, 80)
	audioTkhd[36] = 1
	audioTkhd[40] = 0
	audioTkhd[44] = 0
	audioTkhd[48] = 1
	binary.BigEndian.PutUint32(audioTkhd[72:76], 0)
	audioMdhd := make([]byte, 24)
	binary.BigEndian.PutUint32(audioMdhd[12:16], 44100)
	binary.BigEndian.PutUint32(audioMdhd[16:20], 220500)
	audioHdlr := make([]byte, 12)
	copy(audioHdlr[8:12], "soun")
	audioSample := make([]byte, 36)
	binary.BigEndian.PutUint16(audioSample[16:18], 2)
	binary.BigEndian.PutUint32(audioSample[24:28], 44100<<16)
	audioStsd := append(make([]byte, 8), mp4FixtureBox("mp4a", audioSample)...)
	binary.BigEndian.PutUint32(audioStsd[4:8], 1)
	audioStbl := mp4FixtureBox("stbl", mp4FixtureBox("stsd", audioStsd))
	audioMdia := mp4FixtureBox("mdia",
		mp4FixtureBox("mdhd", audioMdhd),
		mp4FixtureBox("hdlr", audioHdlr),
		mp4FixtureBox("minf", audioStbl),
	)
	audioTrak := mp4FixtureBox("trak",
		mp4FixtureBox("tkhd", audioTkhd),
		audioMdia,
	)
	titleData := append([]byte{0, 0, 0, 1, 0, 0, 0, 0}, []byte("Probe Movie")...)
	titleItem := mp4FixtureBox("\xa9nam", mp4FixtureBox("data", titleData))
	meta := mp4FixtureBox("meta", append(make([]byte, 4), mp4FixtureBox("ilst", titleItem)...))
	udta := mp4FixtureBox("udta", meta)

	moov := mp4FixtureBox("moov",
		mp4FixtureBox("mvhd", mvhd),
		videoTrak,
		audioTrak,
		udta,
	)
	return append(ftyp, moov...)
}

func makeWAVFixture() []byte {
	const samples = 44100
	dataSize := samples * 2 * 2
	data := make([]byte, 12+8+16+8+dataSize)
	copy(data[0:4], "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:12], "WAVE")
	copy(data[12:16], "fmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16)
	binary.LittleEndian.PutUint16(data[20:22], 1)
	binary.LittleEndian.PutUint16(data[22:24], 2)
	binary.LittleEndian.PutUint32(data[24:28], 44100)
	binary.LittleEndian.PutUint32(data[28:32], 176400)
	binary.LittleEndian.PutUint16(data[32:34], 4)
	binary.LittleEndian.PutUint16(data[34:36], 16)
	copy(data[36:40], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(dataSize))
	return data
}

func makeMP3Fixture() []byte {
	title := append([]byte{3}, []byte("Probe Song")...)
	frameSize := make([]byte, 4)
	frameSize[0] = byte(len(title) >> 21 & 0x7f)
	frameSize[1] = byte(len(title) >> 14 & 0x7f)
	frameSize[2] = byte(len(title) >> 7 & 0x7f)
	frameSize[3] = byte(len(title) & 0x7f)
	id3Payload := append([]byte("TIT2"), frameSize...)
	id3Payload = append(id3Payload, 0, 0)
	id3Payload = append(id3Payload, title...)
	header := []byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, 0}
	header[6] = byte(len(id3Payload) >> 21 & 0x7f)
	header[7] = byte(len(id3Payload) >> 14 & 0x7f)
	header[8] = byte(len(id3Payload) >> 7 & 0x7f)
	header[9] = byte(len(id3Payload) & 0x7f)
	frame := make([]byte, 417)
	copy(frame[:4], []byte{0xff, 0xfb, 0x90, 0x64})
	return append(append(header, id3Payload...), frame...)
}

func makeFLACFixture() []byte {
	streamInfo := make([]byte, 34)
	packed := uint64(44100)<<44 | uint64(1)<<41 | uint64(15)<<36 | uint64(44100)
	binary.BigEndian.PutUint64(streamInfo[10:18], packed)
	header := []byte{0x80, 0, 0, 34}
	return append(append([]byte("fLaC"), header...), streamInfo...)
}

func mp4FixtureBox(typ string, payloads ...[]byte) []byte {
	payload := bytes.Join(payloads, nil)
	box := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(box[0:4], uint32(len(box)))
	copy(box[4:8], typ)
	copy(box[8:], payload)
	return box
}
