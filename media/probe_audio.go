package media

import (
	"encoding/binary"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

type mp3FrameHeader struct {
	version         int
	layer           int
	bitrate         int
	sampleRate      int
	channels        int
	samplesPerFrame int
	frameLength     int
	hasCRC          bool
}

func isMP3(r io.ReaderAt, size int64) bool {
	return findMP3Frame(r, size, mp3AudioStart(r, size)) != nil
}

func probeMP3(r io.ReaderAt, size int64) (*ProbeResult, error) {
	start := mp3AudioStart(r, size)
	header := findMP3Frame(r, size, start)
	if header == nil {
		return nil, ErrProbeUnsupported
	}
	tags := parseID3Tags(r, size)
	audioBytes := size - start
	duration := 0.0
	bitRate := int64(header.bitrate * 1000)
	frames := mp3VBRFrameCount(r, start, *header)
	if frames > 0 && header.sampleRate > 0 {
		duration = float64(frames*header.samplesPerFrame) / float64(header.sampleRate)
		if duration > 0 {
			bitRate = int64(float64(audioBytes*8) / duration)
		}
	} else if header.bitrate > 0 {
		duration = float64(audioBytes*8) / float64(header.bitrate*1000)
	}
	stream := StreamInfo{
		Index:      0,
		Type:       StreamAudio,
		Codec:      mp3CodecName(header.layer),
		Duration:   secondsDuration(duration),
		BitRate:    bitRate,
		SampleRate: header.sampleRate,
		Channels:   header.channels,
		Tags:       cloneStringMap(tags),
	}
	return &ProbeResult{
		Format: FormatInfo{
			Name:     "mp3",
			LongName: "MPEG audio",
			Duration: stream.Duration,
			Tags:     tags,
		},
		Streams: []StreamInfo{stream},
	}, nil
}

func mp3AudioStart(r io.ReaderAt, size int64) int64 {
	var header [10]byte
	if size < int64(len(header)) || readFullAt(r, header[:], 0) != nil ||
		string(header[0:3]) != "ID3" {
		return 0
	}
	total := int64(syncSafe32(header[6:10])) + 10
	if header[5]&0x10 != 0 {
		total += 10
	}
	if total < 0 || total >= size {
		return 0
	}
	return total
}

func findMP3Frame(r io.ReaderAt, size, start int64) *mp3FrameHeader {
	if start < 0 || start >= size {
		return nil
	}
	const scanLimit = int64(1024 * 1024)
	end := min64(size, start+scanLimit)
	buf := make([]byte, 4096+3)
	for off := start; off+4 <= end; {
		n, err := r.ReadAt(buf, off)
		if n < 4 {
			if err != nil {
				return nil
			}
			return nil
		}
		for i := 0; i+4 <= n; i++ {
			if buf[i] != 0xff || buf[i+1]&0xe0 != 0xe0 {
				continue
			}
			header, ok := parseMP3FrameHeader(buf[i : i+4])
			if ok {
				return &header
			}
		}
		if err != nil {
			return nil
		}
		off += int64(n - 3)
	}
	return nil
}

func parseMP3FrameHeader(p []byte) (mp3FrameHeader, bool) {
	if len(p) < 4 || p[0] != 0xff || p[1]&0xe0 != 0xe0 {
		return mp3FrameHeader{}, false
	}
	versionID := int((p[1] >> 3) & 0x3)
	layerID := int((p[1] >> 1) & 0x3)
	if versionID == 1 || layerID == 0 {
		return mp3FrameHeader{}, false
	}
	version := 1
	switch versionID {
	case 2:
		version = 2
	case 0:
		version = 25
	}
	layer := 4 - layerID // 1, 2 or 3
	bitrateIndex := int(p[2] >> 4)
	sampleIndex := int((p[2] >> 2) & 0x3)
	padding := int((p[2] >> 1) & 1)
	if bitrateIndex == 0 || bitrateIndex == 15 || sampleIndex == 3 {
		return mp3FrameHeader{}, false
	}
	bitrate := mp3Bitrate(version, layer, bitrateIndex)
	sampleRate := mp3SampleRate(version, sampleIndex)
	if bitrate == 0 || sampleRate == 0 {
		return mp3FrameHeader{}, false
	}
	samples := 1152
	frameLength := 144*bitrate*1000/sampleRate + padding
	switch {
	case layer == 1:
		samples = 384
		frameLength = (12*bitrate*1000/sampleRate + padding) * 4
	case layer == 3 && version != 1:
		samples = 576
		frameLength = 72*bitrate*1000/sampleRate + padding
	}
	channels := 2
	if p[3]>>6 == 3 {
		channels = 1
	}
	return mp3FrameHeader{
		version: version, layer: layer, bitrate: bitrate,
		sampleRate: sampleRate, channels: channels,
		samplesPerFrame: samples, frameLength: frameLength,
		hasCRC: p[1]&1 == 0,
	}, true
}

func mp3Bitrate(version, layer, index int) int {
	tables := map[[2]int][]int{
		{1, 1}: {32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448},
		{1, 2}: {32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},
		{1, 3}: {32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
		{2, 1}: {32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},
		{2, 2}: {8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
		{2, 3}: {8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	}
	keyVersion := version
	if version != 1 {
		keyVersion = 2
	}
	table := tables[[2]int{keyVersion, layer}]
	if index < 1 || index > len(table) {
		return 0
	}
	return table[index-1]
}

func mp3SampleRate(version, index int) int {
	rates := []int{44100, 48000, 32000}
	if index < 0 || index >= len(rates) {
		return 0
	}
	rate := rates[index]
	switch version {
	case 2:
		rate /= 2
	case 25:
		rate /= 4
	}
	return rate
}

func mp3VBRFrameCount(r io.ReaderAt, start int64, header mp3FrameHeader) int {
	offset := start + 4
	if header.hasCRC {
		offset += 2
	}
	if header.version == 1 {
		if header.channels == 1 {
			offset += 17
		} else {
			offset += 32
		}
	} else if header.channels == 1 {
		offset += 9
	} else {
		offset += 17
	}
	var p [20]byte
	if readFullAt(r, p[:], offset) == nil &&
		(string(p[0:4]) == "Xing" || string(p[0:4]) == "Info") {
		flags := be32(p[4:8])
		if flags&1 != 0 {
			return int(be32(p[8:12]))
		}
	}
	if readFullAt(r, p[:], start+36) == nil && string(p[0:4]) == "VBRI" {
		if frames := be32(p[14:18]); frames > 0 {
			return int(frames)
		}
	}
	return 0
}

func mp3CodecName(layer int) string {
	switch layer {
	case 1:
		return "mp1"
	case 2:
		return "mp2"
	default:
		return "mp3"
	}
}

func parseID3Tags(r io.ReaderAt, size int64) map[string]string {
	tags := make(map[string]string)
	var header [10]byte
	if size < 10 || readFullAt(r, header[:], 0) != nil || string(header[0:3]) != "ID3" {
		return tags
	}
	version := header[3]
	payloadSize := int64(syncSafe32(header[6:10]))
	end := min64(size, 10+payloadSize)
	off := int64(10)
	if header[5]&0x40 != 0 && off+4 <= end {
		var extended [4]byte
		if readFullAt(r, extended[:], off) == nil {
			extendedSize := int64(be32(extended[:]))
			if version == 4 {
				off += extendedSize
			} else {
				off += 4 + extendedSize
			}
		}
	}
	for off+10 <= end {
		var frame [10]byte
		if readFullAt(r, frame[:], off) != nil {
			break
		}
		id := string(frame[0:4])
		if !validID3FrameID(id) {
			break
		}
		frameSize := int64(be32(frame[4:8]))
		if version == 4 {
			frameSize = int64(syncSafe32(frame[4:8]))
		}
		if frameSize <= 0 || frameSize > maxProbeTextBytes || off+10+frameSize > end {
			break
		}
		key := id3TagKey(id)
		if key != "" {
			value := make([]byte, frameSize)
			if readFullAt(r, value, off+10) == nil {
				if text := decodeID3Text(value); text != "" {
					tags[key] = text
				}
			}
		}
		off += 10 + frameSize
	}
	return tags
}

func validID3FrameID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func id3TagKey(id string) string {
	switch id {
	case "TIT2":
		return "title"
	case "TPE1":
		return "artist"
	case "TALB":
		return "album"
	case "TDRC", "TYER":
		return "date"
	case "TCON":
		return "genre"
	case "TCOM":
		return "composer"
	case "COMM":
		return "comment"
	default:
		return ""
	}
}

func decodeID3Text(value []byte) string {
	if len(value) == 0 {
		return ""
	}
	encoding := value[0]
	body := value[1:]
	switch encoding {
	case 0:
		return strings.TrimRight(strings.ToValidUTF8(string(body), ""), "\x00")
	case 3:
		return strings.TrimRight(strings.ToValidUTF8(string(body), ""), "\x00")
	case 1, 2:
		if len(body)%2 != 0 {
			body = body[:len(body)-1]
		}
		units := make([]uint16, len(body)/2)
		for i := range units {
			if encoding == 1 {
				units[i] = binary.LittleEndian.Uint16(body[i*2 : i*2+2])
			} else {
				units[i] = binary.BigEndian.Uint16(body[i*2 : i*2+2])
			}
		}
		text := string(utf16.Decode(units))
		text = strings.TrimPrefix(text, "\ufeff")
		return strings.TrimRight(text, "\x00")
	default:
		return ""
	}
}

func probeWAV(r io.ReaderAt, size int64) (*ProbeResult, error) {
	var riff [12]byte
	if err := readFullAt(r, riff[:], 0); err != nil {
		return nil, err
	}
	end := min64(size, int64(le32(riff[4:8]))+8)
	stream := StreamInfo{Type: StreamAudio, Tags: make(map[string]string)}
	tags := make(map[string]string)
	var dataSize uint64
	off := int64(12)
	for off+8 <= end {
		var head [8]byte
		if readFullAt(r, head[:], off) != nil {
			break
		}
		chunkSize := int64(le32(head[4:8]))
		payload := off + 8
		if chunkSize < 0 || payload+chunkSize > end {
			break
		}
		switch string(head[0:4]) {
		case "fmt ":
			parseWAVFormat(r, payload, chunkSize, &stream)
		case "data":
			dataSize = uint64(chunkSize)
		case "LIST":
			parseWAVInfo(r, payload, chunkSize, tags)
		}
		off = payload + chunkSize
		if chunkSize&1 != 0 {
			off++
		}
	}
	if stream.Codec == "" {
		return nil, ErrProbeUnsupported
	}
	if stream.BitRate > 0 && dataSize > 0 {
		stream.Duration = secondsDuration(float64(dataSize*8) / float64(stream.BitRate))
	}
	stream.Index = 0
	return &ProbeResult{
		Format: FormatInfo{
			Name: "wav", LongName: "WAV / WAVE",
			Duration: stream.Duration, Tags: tags,
		},
		Streams: []StreamInfo{stream},
	}, nil
}

func parseWAVFormat(r io.ReaderAt, off, size int64, stream *StreamInfo) {
	if size < 16 || size > 64<<10 {
		return
	}
	p := make([]byte, size)
	if readFullAt(r, p, off) != nil {
		return
	}
	format := le16(p[0:2])
	channels := int(le16(p[2:4]))
	sampleRate := int(le32(p[4:8]))
	byteRate := le32(p[8:12])
	bits := int(le16(p[14:16]))
	if format == 0xfffe && len(p) >= 26 {
		format = le16(p[24:26])
	}
	stream.Codec = wavCodecName(format, bits)
	stream.Channels = channels
	stream.SampleRate = sampleRate
	stream.BitRate = int64(byteRate) * 8
}

func wavCodecName(format uint16, bits int) string {
	switch format {
	case 1:
		return "pcm_s" + strconv.Itoa(bits) + "le"
	case 3:
		return "pcm_f" + strconv.Itoa(bits) + "le"
	case 6:
		return "pcm_alaw"
	case 7:
		return "pcm_mulaw"
	case 0x55:
		return "mp3"
	case 0x2000:
		return "ac3"
	default:
		return "wav_0x" + strconv.FormatUint(uint64(format), 16)
	}
}

func parseWAVInfo(r io.ReaderAt, off, size int64, tags map[string]string) {
	if size < 4 {
		return
	}
	var kind [4]byte
	if readFullAt(r, kind[:], off) != nil || string(kind[:]) != "INFO" {
		return
	}
	end := off + size
	for pos := off + 4; pos+8 <= end; {
		var head [8]byte
		if readFullAt(r, head[:], pos) != nil {
			return
		}
		chunkSize := int64(le32(head[4:8]))
		valueStart := pos + 8
		if chunkSize < 0 || valueStart+chunkSize > end {
			return
		}
		key := ""
		switch string(head[0:4]) {
		case "INAM":
			key = "title"
		case "IART":
			key = "artist"
		case "IPRD":
			key = "album"
		case "ICMT":
			key = "comment"
		case "ICRD":
			key = "date"
		case "IGNR":
			key = "genre"
		}
		if key != "" {
			if chunkSize > maxProbeTextBytes {
				pos = valueStart + chunkSize
				continue
			}
			value := make([]byte, chunkSize)
			if readFullAt(r, value, valueStart) == nil {
				tags[key] = strings.TrimRight(strings.ToValidUTF8(string(value), ""), "\x00")
			}
		}
		pos = valueStart + chunkSize
		if chunkSize&1 != 0 {
			pos++
		}
	}
}

func probeFLAC(r io.ReaderAt, size int64) (*ProbeResult, error) {
	stream := StreamInfo{Type: StreamAudio, Codec: "flac", Tags: make(map[string]string)}
	tags := make(map[string]string)
	off := int64(4)
	last := false
	for !last && off+4 <= size {
		var head [4]byte
		if readFullAt(r, head[:], off) != nil {
			break
		}
		last = head[0]&0x80 != 0
		blockType := head[0] & 0x7f
		blockSize := int64(readBE24(head[1:4]))
		payload := off + 4
		if blockSize < 0 || payload+blockSize > size {
			return nil, ErrProbeUnsupported
		}
		switch blockType {
		case 0:
			parseFLACStreamInfo(r, payload, blockSize, &stream)
		case 4:
			parseFLACVorbisComment(r, payload, blockSize, tags)
		}
		off = payload + blockSize
	}
	if stream.SampleRate <= 0 {
		return nil, ErrProbeUnsupported
	}
	stream.Index = 0
	stream.Tags = cloneStringMap(tags)
	return &ProbeResult{
		Format: FormatInfo{
			Name: "flac", LongName: "FLAC",
			Duration: stream.Duration, Tags: tags,
		},
		Streams: []StreamInfo{stream},
	}, nil
}

func parseFLACStreamInfo(r io.ReaderAt, off, size int64, stream *StreamInfo) {
	if size < 34 {
		return
	}
	var p [18]byte
	if readFullAt(r, p[:], off) != nil {
		return
	}
	packed := be64(p[10:18])
	stream.SampleRate = int((packed >> 44) & 0xfffff)
	stream.Channels = int((packed>>41)&0x7) + 1
	totalSamples := packed & 0xfffffffff
	if stream.SampleRate > 0 {
		stream.Duration = secondsDuration(float64(totalSamples) / float64(stream.SampleRate))
	}
}

func parseFLACVorbisComment(r io.ReaderAt, off, size int64, tags map[string]string) {
	if size > maxProbeTextBytes {
		return
	}
	p := make([]byte, size)
	if readFullAt(r, p, off) != nil || len(p) < 8 {
		return
	}
	vendorSize := int(le32(p[0:4]))
	pos := 4 + vendorSize
	if pos+4 > len(p) {
		return
	}
	count := int(le32(p[pos : pos+4]))
	pos += 4
	for i := 0; i < count && pos+4 <= len(p); i++ {
		length := int(le32(p[pos : pos+4]))
		pos += 4
		if length < 0 || pos+length > len(p) {
			return
		}
		entry := string(p[pos : pos+length])
		pos += length
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "TITLE":
			tags["title"] = value
		case "ARTIST":
			tags["artist"] = value
		case "ALBUM":
			tags["album"] = value
		case "DATE":
			tags["date"] = value
		case "GENRE":
			tags["genre"] = value
		case "COMMENT":
			tags["comment"] = value
		}
	}
}

func cloneStringMap(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func secondsDuration(seconds float64) time.Duration {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0
	}
	maxSeconds := float64(math.MaxInt64) / float64(time.Second)
	if seconds >= maxSeconds {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(seconds * float64(time.Second))
}
