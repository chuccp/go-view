package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
	"unicode/utf16"
)

type mp4Box struct {
	typ    string
	start  int64
	size   int64
	header int64
}

func (b mp4Box) payload() int64 { return b.start + b.header }
func (b mp4Box) end() int64     { return b.start + b.size }

func probeMP4(r io.ReaderAt, size int64) (*ProbeResult, error) {
	boxes, err := scanMP4Boxes(r, 0, size)
	if err != nil {
		return nil, fmt.Errorf("probe mp4 top-level boxes: %w", err)
	}
	moov := findMP4Box(boxes, "moov")
	if moov == nil {
		return nil, ErrProbeUnsupported
	}
	result := &ProbeResult{Format: FormatInfo{
		Name:     "mp4",
		LongName: "MPEG-4 / QuickTime",
		Tags:     make(map[string]string),
	}}
	if mvhd := findMP4Child(r, *moov, "mvhd"); mvhd != nil {
		result.Format.Duration = parseMP4Duration(r, *mvhd)
	}
	result.Format.Tags = parseMP4Tags(r, *moov)

	tracks, err := scanMP4Boxes(r, moov.payload(), moov.end())
	if err != nil {
		return nil, fmt.Errorf("probe mp4 moov children: %w", err)
	}
	for _, trackBox := range tracks {
		if trackBox.typ != "trak" {
			continue
		}
		stream, err := parseMP4Track(r, trackBox)
		if err == nil {
			stream.Index = len(result.Streams)
			result.Streams = append(result.Streams, stream)
		} else if !errors.Is(err, ErrProbeUnsupported) {
			return nil, fmt.Errorf("probe mp4 track at %d: %w", trackBox.start, err)
		}
	}
	if len(result.Streams) == 0 {
		return nil, ErrProbeUnsupported
	}
	return result, nil
}

func scanMP4Boxes(r io.ReaderAt, start, end int64) ([]mp4Box, error) {
	if start < 0 || end < start {
		return nil, ErrProbeSource
	}
	var boxes []mp4Box
	for off := start; off+8 <= end; {
		var head [16]byte
		if err := readFullAt(r, head[:8], off); err != nil {
			return boxes, fmt.Errorf("read box header at %d: %w", off, err)
		}
		size := int64(be32(head[0:4]))
		header := int64(8)
		switch size {
		case 0:
			size = end - off
		case 1:
			if off+16 > end {
				return boxes, io.ErrUnexpectedEOF
			}
			if err := readFullAt(r, head[8:16], off+8); err != nil {
				return boxes, fmt.Errorf("read extended box header at %d: %w", off, err)
			}
			extended := be64(head[8:16])
			if extended > math.MaxInt64 {
				return boxes, ErrProbeUnsupported
			}
			size = int64(extended)
			header = 16
		}
		if size < header || off+size > end {
			return boxes, ErrProbeUnsupported
		}
		boxes = append(boxes, mp4Box{
			typ: string(head[4:8]), start: off, size: size, header: header,
		})
		off += size
	}
	return boxes, nil
}

func findMP4Box(boxes []mp4Box, typ string) *mp4Box {
	for i := range boxes {
		if boxes[i].typ == typ {
			return &boxes[i]
		}
	}
	return nil
}

func findMP4Child(r io.ReaderAt, parent mp4Box, typ string) *mp4Box {
	children, err := scanMP4Boxes(r, parent.payload(), parent.end())
	if err != nil {
		return nil
	}
	return findMP4Box(children, typ)
}

func parseMP4Duration(r io.ReaderAt, box mp4Box) time.Duration {
	var p [32]byte
	n, err := r.ReadAt(p[:], box.payload())
	if err != nil && !errors.Is(err, io.EOF) || n < 20 {
		return 0
	}
	version := p[0]
	var timescale uint32
	var units uint64
	if version == 1 {
		if n < 32 {
			return 0
		}
		timescale = be32(p[20:24])
		units = be64(p[24:32])
	} else {
		timescale = be32(p[12:16])
		units = uint64(be32(p[16:20]))
	}
	return durationFromUnits(units, timescale)
}

func parseMP4Track(r io.ReaderAt, track mp4Box) (StreamInfo, error) {
	children, err := scanMP4Boxes(r, track.payload(), track.end())
	if err != nil {
		return StreamInfo{}, err
	}
	mdia := findMP4Box(children, "mdia")
	if mdia == nil {
		return StreamInfo{}, ErrProbeUnsupported
	}
	stream := StreamInfo{Tags: make(map[string]string)}
	mediaTimescale := 0
	if tkhd := findMP4Box(children, "tkhd"); tkhd != nil {
		stream.Rotation, stream.Width, stream.Height = parseMP4TrackHeader(r, *tkhd)
	}

	mdiaChildren, err := scanMP4Boxes(r, mdia.payload(), mdia.end())
	if err != nil {
		return StreamInfo{}, err
	}
	if mdhd := findMP4Box(mdiaChildren, "mdhd"); mdhd != nil {
		stream.Duration, stream.Language, mediaTimescale = parseMP4MediaHeader(r, *mdhd)
	}
	if hdlr := findMP4Box(mdiaChildren, "hdlr"); hdlr != nil {
		stream.Type = parseMP4Handler(r, *hdlr)
	}
	minf := findMP4Box(mdiaChildren, "minf")
	if minf == nil {
		return StreamInfo{}, ErrProbeUnsupported
	}
	minfChildren, err := scanMP4Boxes(r, minf.payload(), minf.end())
	if err != nil {
		return StreamInfo{}, err
	}
	stbl := findMP4Box(minfChildren, "stbl")
	if stbl == nil {
		return StreamInfo{}, ErrProbeUnsupported
	}
	stblChildren, err := scanMP4Boxes(r, stbl.payload(), stbl.end())
	if err != nil {
		return StreamInfo{}, err
	}
	if stsd := findMP4Box(stblChildren, "stsd"); stsd != nil {
		codec, width, height, sampleRate, channels := parseMP4SampleDescription(r, *stsd)
		stream.Codec = codec
		if width > 0 {
			stream.Width, stream.Height = width, height
		}
		if sampleRate > 0 {
			stream.SampleRate = sampleRate
		}
		stream.Channels = channels
	}
	if stream.Type == "" {
		if stream.Width > 0 || stream.Height > 0 {
			stream.Type = StreamVideo
		} else if stream.Channels > 0 || stream.SampleRate > 0 {
			stream.Type = StreamAudio
		}
	}
	if stream.Type == StreamVideo {
		if stts := findMP4Box(stblChildren, "stts"); stts != nil {
			stream.FrameRate, stream.Duration = parseMP4TimeToSample(
				r, *stts, mediaTimescale, stream.Duration,
			)
		}
	}
	if stsz := findMP4Box(stblChildren, "stsz"); stsz != nil {
		bytes := parseMP4SampleSizes(r, *stsz)
		if bytes > 0 && stream.Duration > 0 {
			stream.BitRate = int64(float64(bytes*8) / stream.Duration.Seconds())
		}
	}
	if stream.Type == "" {
		return StreamInfo{}, ErrProbeUnsupported
	}
	return stream, nil
}

func parseMP4TrackHeader(r io.ReaderAt, box mp4Box) (rotation, width, height int) {
	var p [96]byte
	n, err := r.ReadAt(p[:], box.payload())
	if err != nil && !errors.Is(err, io.EOF) || n < 80 {
		return 0, 0, 0
	}
	version := p[0]
	matrixOffset := 36
	sizeOffset := 72
	if version == 1 {
		matrixOffset = 52
		sizeOffset = 88
	}
	if matrixOffset+8 <= n {
		a := float64(int32(be32(p[matrixOffset:matrixOffset+4]))) / 65536
		b := float64(int32(be32(p[matrixOffset+4:matrixOffset+8]))) / 65536
		if a != 0 || b != 0 {
			rotation = int(math.Round(-math.Atan2(b, a) * 180 / math.Pi))
			for rotation > 180 {
				rotation -= 360
			}
			for rotation < -180 {
				rotation += 360
			}
			if rotation == -180 {
				rotation = 180
			}
		}
	}
	if sizeOffset+8 <= n {
		width = int(math.Round(float64(be32(p[sizeOffset:sizeOffset+4])) / 65536))
		height = int(math.Round(float64(be32(p[sizeOffset+4:sizeOffset+8])) / 65536))
	}
	return rotation, width, height
}

func parseMP4MediaHeader(r io.ReaderAt, box mp4Box) (time.Duration, string, int) {
	var p [36]byte
	n, err := r.ReadAt(p[:], box.payload())
	if err != nil && !errors.Is(err, io.EOF) || n < 24 {
		return 0, "", 0
	}
	version := p[0]
	var timescale uint32
	var units uint64
	languageOffset := 20
	if version == 1 {
		if n < 32 {
			return 0, "", 0
		}
		timescale = be32(p[20:24])
		units = be64(p[24:32])
		languageOffset = 32
	} else {
		timescale = be32(p[12:16])
		units = uint64(be32(p[16:20]))
	}
	language := ""
	if languageOffset+2 <= n {
		language = decodeMP4Language(p[languageOffset : languageOffset+2])
	}
	return durationFromUnits(units, timescale), language, int(timescale)
}

func parseMP4Handler(r io.ReaderAt, box mp4Box) StreamType {
	var p [12]byte
	if err := readFullAt(r, p[:], box.payload()); err != nil {
		return ""
	}
	switch string(p[8:12]) {
	case "vide":
		return StreamVideo
	case "soun":
		return StreamAudio
	case "text", "sbtl", "subt", "clcp":
		return StreamSubtitle
	case "meta", "tmcd":
		return StreamData
	default:
		return ""
	}
}

func parseMP4SampleDescription(r io.ReaderAt, box mp4Box) (
	codec string, width, height, sampleRate, channels int,
) {
	var head [8]byte
	if err := readFullAt(r, head[:], box.payload()); err != nil {
		return "", 0, 0, 0, 0
	}
	entriesStart := box.payload() + 8
	entries, err := scanMP4Boxes(r, entriesStart, box.end())
	if err != nil || len(entries) == 0 {
		return "", 0, 0, 0, 0
	}
	entry := entries[0]
	codec = mp4CodecName(entry.typ)
	payload := entry.payload()
	switch entry.typ {
	case "avc1", "avc3", "hev1", "hvc1", "mp4v", "av01", "vp09":
		var p [36]byte
		if err := readFullAt(r, p[:], payload); err == nil {
			width = int(be16(p[24:26]))
			height = int(be16(p[26:28]))
		}
	case "mp4a", "alac", "ac-3", "ec-3", "Opus", "fLaC":
		var p [36]byte
		if err := readFullAt(r, p[:], payload); err == nil {
			channels = int(be16(p[16:18]))
			sampleRate = int(be32(p[24:28]) >> 16)
		}
	default:
		if codec == "" {
			codec = entry.typ
		}
	}
	return codec, width, height, sampleRate, channels
}

func parseMP4TimeToSample(
	r io.ReaderAt,
	box mp4Box,
	timescale int,
	fallback time.Duration,
) (float64, time.Duration) {
	var head [8]byte
	if err := readFullAt(r, head[:], box.payload()); err != nil {
		return 0, fallback
	}
	count := int(be32(head[4:8]))
	if count <= 0 || int64(count)*8 > maxProbeTableBytes ||
		int64(count) > (box.size-box.header-8)/8 {
		return 0, fallback
	}
	table := make([]byte, count*8)
	if err := readFullAt(r, table, box.payload()+8); err != nil {
		return 0, fallback
	}
	var samples, units uint64
	for i := 0; i < count; i++ {
		sampleCount := uint64(be32(table[i*8 : i*8+4]))
		delta := uint64(be32(table[i*8+4 : i*8+8]))
		samples += sampleCount
		units += sampleCount * delta
	}
	if samples == 0 || units == 0 {
		return 0, fallback
	}
	duration := fallback
	if timescale > 0 {
		duration = durationFromUnits(units, uint32(timescale))
	}
	if duration <= 0 {
		return 0, 0
	}
	return float64(samples) / duration.Seconds(), duration
}

func parseMP4SampleSizes(r io.ReaderAt, box mp4Box) uint64 {
	var head [12]byte
	if err := readFullAt(r, head[:], box.payload()); err != nil {
		return 0
	}
	constant := uint64(be32(head[4:8]))
	count := uint64(be32(head[8:12]))
	if constant > 0 {
		return constant * count
	}
	if count == 0 || count > uint64(maxProbeTableBytes/4) ||
		count > uint64((box.size-box.header-12)/4) {
		return 0
	}
	table := make([]byte, count*4)
	if err := readFullAt(r, table, box.payload()+12); err != nil {
		return 0
	}
	var total uint64
	for i := uint64(0); i < count; i++ {
		total += uint64(be32(table[i*4 : i*4+4]))
	}
	return total
}

func parseMP4Tags(r io.ReaderAt, moov mp4Box) map[string]string {
	tags := make(map[string]string)
	children, err := scanMP4Boxes(r, moov.payload(), moov.end())
	if err != nil {
		return tags
	}
	udta := findMP4Box(children, "udta")
	if udta == nil {
		return tags
	}
	parseMP4TagContainer(r, *udta, tags)
	if meta := findMP4Child(r, *udta, "meta"); meta != nil {
		metaChildren, err := scanMP4Boxes(r, meta.payload()+4, meta.end())
		if err == nil {
			if ilst := findMP4Box(metaChildren, "ilst"); ilst != nil {
				parseMP4TagContainer(r, *ilst, tags)
			}
		}
	}
	return tags
}

func parseMP4TagContainer(r io.ReaderAt, parent mp4Box, tags map[string]string) {
	children, err := scanMP4Boxes(r, parent.payload(), parent.end())
	if err != nil {
		return
	}
	for _, item := range children {
		key := mp4TagKey(item.typ)
		if key == "" {
			continue
		}
		data := findMP4Child(r, item, "data")
		if data == nil || data.size < data.header+8 {
			continue
		}
		payloadSize := data.end() - data.payload()
		if payloadSize <= 8 || payloadSize > maxProbeTextBytes {
			continue
		}
		buf := make([]byte, payloadSize)
		if err := readFullAt(r, buf, data.payload()); err != nil {
			continue
		}
		value := decodeMP4MetadataValue(be32(buf[0:4]), buf[8:])
		if value != "" {
			tags[key] = value
		}
	}
}

func decodeMP4MetadataValue(dataType uint32, value []byte) string {
	switch dataType {
	case 2:
		if len(value)%2 != 0 {
			return ""
		}
		units := make([]uint16, len(value)/2)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(value[i*2 : i*2+2])
		}
		return strings.TrimSpace(string(utf16.Decode(units)))
	default:
		return strings.TrimSpace(strings.ToValidUTF8(string(value), ""))
	}
}

func mp4TagKey(key string) string {
	switch key {
	case "\xa9nam":
		return "title"
	case "\xa9ART", "aART":
		return "artist"
	case "\xa9alb":
		return "album"
	case "\xa9day":
		return "date"
	case "\xa9cmt", "desc", "ldes":
		return "comment"
	case "\xa9gen":
		return "genre"
	case "\xa9too":
		return "encoder"
	default:
		return ""
	}
}

func mp4CodecName(fourcc string) string {
	switch fourcc {
	case "avc1", "avc3":
		return "h264"
	case "hev1", "hvc1":
		return "hevc"
	case "mp4v":
		return "mpeg4"
	case "av01":
		return "av1"
	case "vp09":
		return "vp9"
	case "mp4a":
		return "aac"
	case "alac":
		return "alac"
	case "ac-3":
		return "ac3"
	case "ec-3":
		return "eac3"
	case "Opus":
		return "opus"
	case "fLaC":
		return "flac"
	default:
		return fourcc
	}
}

func decodeMP4Language(p []byte) string {
	if len(p) < 2 {
		return ""
	}
	value := be16(p)
	if value == 0 || value == 0x7fff {
		return "und"
	}
	a := rune((value>>10)&0x1f) + 0x60
	b := rune((value>>5)&0x1f) + 0x60
	c := rune(value&0x1f) + 0x60
	if a < 'a' || a > 'z' || b < 'a' || b > 'z' || c < 'a' || c > 'z' {
		return "und"
	}
	return string([]rune{a, b, c})
}

func durationFromUnits(units uint64, timescale uint32) time.Duration {
	if units == 0 || timescale == 0 {
		return 0
	}
	seconds := float64(units) / float64(timescale)
	if seconds > float64(math.MaxInt64)/float64(time.Second) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(seconds * float64(time.Second))
}
