//go:build windows && (amd64 || arm64)

package win32

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	mfSourceReaderFirstVideoStream = 0xFFFFFFFC
	mfSourceReaderFirstAudioStream = 0xFFFFFFFD
	mfSourceReaderEndOfStream      = 0x00000002

	mfAttributeGetUINT32 = 7
	mfAttributeGetUINT64 = 8
	mfAttributeSetUINT32 = 21
	mfAttributeSetGUID   = 24

	mfSourceReaderSetStreamSelection  = 4
	mfSourceReaderGetNativeMediaType  = 5
	mfSourceReaderGetCurrentMediaType = 6
	mfSourceReaderSetCurrentMediaType = 7
	mfSourceReaderSetCurrentPosition  = 8
	mfSourceReaderReadSample          = 9

	mfSampleGetSampleTime     = 35
	mfSampleGetBufferByIndex  = 40
	mfSampleConvertContiguous = 41

	mfBufferLock             = 3
	mfBufferUnlock           = 4
	mfBufferGetCurrentLength = 5
)

var (
	mfreadwriteDLL                      = syscall.NewLazyDLL("mfreadwrite.dll")
	procMFReadCreateSourceReaderFromURL = mfreadwriteDLL.NewProc("MFCreateSourceReaderFromURL")
	procMFCreateMediaType               = mfplatDLL.NewProc("MFCreateMediaType")
	procMFCreateAttributes              = mfplatDLL.NewProc("MFCreateAttributes")
	procCoUninitialize                  = ole32.NewProc("CoUninitialize")

	mfMTMajorType  = mediaGUID(0x48eba18e, 0xf8c9, 0x4687, 0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f)
	mfMTSubtype    = mediaGUID(0xf7e34c9a, 0x42e8, 0x4714, 0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5)
	mfMTFrameSize  = mediaGUID(0x1652c33d, 0xd6b2, 0x4012, 0xb8, 0x34, 0x72, 0x03, 0x08, 0x49, 0xa3, 0x7d)
	mfMTDefStride  = mediaGUID(0x644b4e48, 0x1e02, 0x4516, 0xb0, 0xeb, 0xc0, 0x1c, 0xa9, 0xd4, 0x9a, 0xc6)
	mfMTAudioChans = mediaGUID(0x37e48bf5, 0x645e, 0x4c5b, 0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a)
	mfMTAudioRate  = mediaGUID(0x5faeeae7, 0x0290, 0x4c31, 0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba)
	mfMTAudioBits  = mediaGUID(0xf2deb57f, 0x40fa, 0x4764, 0xaa, 0x33, 0xed, 0x4f, 0x2d, 0x1f, 0xf6, 0x69)
	mfMTAudioBlock = mediaGUID(0x322de230, 0x9eeb, 0x43bd, 0xab, 0x7a, 0xff, 0x41, 0x22, 0x51, 0x54, 0x1d)
	mfMTAudioAvg   = mediaGUID(0x1aab75c8, 0xcfef, 0x451c, 0xab, 0x95, 0xac, 0x03, 0x4b, 0x8e, 0x17, 0x31)

	mfSampleExtensionCleanPoint = mediaGUID(0x9cdf01d8, 0xa0f0, 0x43ba, 0xb0, 0x77, 0xea, 0xa0, 0x6c, 0xbd, 0x72, 0x8a)

	mfMediaTypeAudio = mediaGUID(0x73647561, 0x0000, 0x0010, 0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71)
	mfMediaTypeVideo = mediaGUID(0x73646976, 0x0000, 0x0010, 0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71)
	mfAudioPCM       = mediaGUID(0x00000001, 0x0000, 0x0010, 0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71)
	mfVideoRGB32     = mediaGUID(0x00000016, 0x0000, 0x0010, 0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71)
	mfReaderAdvanced = mediaGUID(0x0f81da2c, 0xb537, 0x4672, 0xa8, 0xb2, 0xa6, 0x81, 0xb1, 0x73, 0x07, 0xa3)
)

func mediaGUID(data1 uint32, data2, data3 uint16, tail ...byte) webView2GUID {
	guid := webView2GUID{Data1: data1, Data2: data2, Data3: data3}
	copy(guid.Data4[:], tail)
	return guid
}

// ExtractMediaAssets uses Media Foundation to write ASR audio and keyframes.
func ExtractMediaAssets(
	ctx context.Context,
	source, outputDir string,
	options system.MediaExtractionOptions,
	progress system.MediaExtractionProgress,
) (*system.MediaExtractionResult, error) {
	if ctx == nil {
		return nil, errors.New("goview: media extraction context is required")
	}
	source = strings.TrimSpace(source)
	if source == "" {
		return nil, errors.New("goview: media source is required")
	}
	if outputDir == "" {
		return nil, errors.New("goview: extraction output directory is required")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, uintptr(webView2CoinitApartmentThreaded))
	if webView2Failed(hr) && uint32(hr) != 0x80010106 {
		return nil, webView2Error("CoInitializeEx(media extraction)", hr)
	}
	if !webView2Failed(hr) {
		defer procCoUninitialize.Call()
	}
	extractAudio, extractKeyframes := extractionTargets(options)
	if extractKeyframes {
		keyframeDir := filepath.Join(outputDir, "keyframes")
		if err := os.MkdirAll(keyframeDir, 0o755); err != nil {
			return nil, err
		}
		if err := clearGeneratedKeyframes(keyframeDir); err != nil {
			return nil, err
		}
	}
	if err := retainMediaFoundation(); err != nil {
		return nil, err
	}
	defer releaseMediaFoundation()

	result := &system.MediaExtractionResult{}
	if extractAudio {
		audioPath, sampleRate, channels, err := extractAudioMF(ctx, source, outputDir, options.Duration, progress)
		if err != nil {
			return nil, err
		}
		result.AudioPath = audioPath
		result.SampleRate = sampleRate
		result.Channels = channels
	}
	if extractKeyframes {
		keyframes, err := extractKeyframesMF(ctx, source, outputDir, options, progress)
		if err != nil {
			return nil, err
		}
		result.Keyframes = keyframes
	}
	return result, nil
}

func extractionTargets(options system.MediaExtractionOptions) (audio, keyframes bool) {
	if !options.ExtractAudio && !options.ExtractKeyframes {
		return true, true
	}
	return options.ExtractAudio, options.ExtractKeyframes
}

// ExtractFramesAt decodes frames at explicit timestamps through Media
// Foundation and writes each result as a JPEG.
func ExtractFramesAt(
	ctx context.Context,
	source string,
	timestamps []time.Duration,
	options system.MediaFrameExtractionOptions,
	progress system.MediaFrameProgress,
) ([]system.MediaFrame, error) {
	if ctx == nil {
		return nil, errors.New("goview: frame extraction context is required")
	}
	source = strings.TrimSpace(source)
	if source == "" {
		return nil, errors.New("goview: media source is required")
	}
	if options.OutputDir == "" {
		return nil, errors.New("goview: frame output directory is required")
	}
	if len(timestamps) == 0 {
		return nil, errors.New("goview: frame timestamps are required")
	}
	if err := os.MkdirAll(options.OutputDir, 0o755); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, uintptr(webView2CoinitApartmentThreaded))
	if webView2Failed(hr) && uint32(hr) != 0x80010106 {
		return nil, webView2Error("CoInitializeEx(frame extraction)", hr)
	}
	if !webView2Failed(hr) {
		defer procCoUninitialize.Call()
	}
	if err := retainMediaFoundation(); err != nil {
		return nil, err
	}
	defer releaseMediaFoundation()

	reader, err := createSourceReader(source, true)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(reader)
	comCall(reader, mfSourceReaderSetStreamSelection, mfSourceReaderFirstVideoStream, 1)
	mediaType, err := createMediaType(mfMediaTypeVideo, mfVideoRGB32)
	if err != nil {
		return nil, err
	}
	hr, _ = comCall(reader, mfSourceReaderSetCurrentMediaType, mfSourceReaderFirstVideoStream, 0, mediaType)
	releaseCOM(mediaType)
	if webView2Failed(hr) {
		return nil, webView2Error("SetCurrentMediaType(frame extraction)", hr)
	}
	current, err := currentMediaType(reader, mfSourceReaderFirstVideoStream)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(current)
	frameSize := mediaTypeUint64(current, mfMTFrameSize)
	width := int(frameSize >> 32)
	height := int(frameSize & 0xffffffff)
	stride := int(int32(mediaTypeUint32(current, mfMTDefStride)))
	if width <= 0 || height <= 0 {
		return nil, errors.New("goview: decoded video frame size is unavailable")
	}
	if stride == 0 {
		stride = width * 4
	}
	targetWidth := options.MaxWidth
	if targetWidth <= 0 {
		targetWidth = 768
	}
	prefix := sanitizeFramePrefix(options.FilePrefix)
	frames := make([]system.MediaFrame, 0, len(timestamps))
	for index, requestedTime := range timestamps {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sample, flags, timestamp, err := readSourceSampleAt(
			reader,
			mfSourceReaderFirstVideoStream,
			max(requestedTime, 0),
		)
		if err != nil {
			return nil, err
		}
		if flags&mfSourceReaderEndOfStream != 0 {
			break
		}
		if sample == 0 {
			continue
		}
		if timestamp < 0 {
			timestamp = requestedTime
		}
		data, err := sampleBytes(sample)
		releaseCOM(sample)
		if err != nil {
			return nil, err
		}
		frame, err := decodedRGBFrame(data, width, height, stride)
		if err != nil {
			return nil, err
		}
		scaled := resizeRGBA(frame, targetWidth)
		path := filepath.Join(
			options.OutputDir,
			fmt.Sprintf("%s-%04d_%010d.jpg", prefix, index+1, timestamp/time.Millisecond),
		)
		if err := writeJPEG(path, scaled); err != nil {
			return nil, err
		}
		frames = append(frames, system.MediaFrame{Path: path, Timestamp: timestamp})
		if progress != nil {
			progress(index+1, len(timestamps), timestamp)
		}
	}
	if len(frames) == 0 {
		return nil, errors.New("goview: requested frames could not be decoded")
	}
	return frames, nil
}

func sanitizeFramePrefix(value string) string {
	value = strings.TrimSpace(value)
	var builder strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '-', r == '_':
			builder.WriteRune(r)
		}
		if builder.Len() >= 48 {
			break
		}
	}
	if builder.Len() == 0 {
		return "frame"
	}
	return builder.String()
}

func clearGeneratedKeyframes(dir string) error {
	patterns := []string{"shot-*.jpg", "keyframe-*.jpg"}
	for _, pattern := range patterns {
		paths, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return err
		}
		for _, path := range paths {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func createSourceReader(source string, advancedVideo bool) (uintptr, error) {
	if err := procMFReadCreateSourceReaderFromURL.Find(); err != nil {
		return 0, fmt.Errorf("goview: load MFCreateSourceReaderFromURL: %w", err)
	}
	address, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return 0, err
	}
	var attributes uintptr
	if advancedVideo {
		if err := procMFCreateAttributes.Find(); err != nil {
			return 0, fmt.Errorf("goview: load MFCreateAttributes: %w", err)
		}
		hr, _, _ := procMFCreateAttributes.Call(uintptr(unsafe.Pointer(&attributes)), 4)
		if webView2Failed(hr) || attributes == 0 {
			return 0, webView2Error("MFCreateAttributes", hr)
		}
		defer releaseCOM(attributes)
		comCall(attributes, mfAttributeSetUINT32, uintptr(unsafe.Pointer(&mfReaderAdvanced)), 1)
	}
	var reader uintptr
	hr, _, _ := procMFReadCreateSourceReaderFromURL.Call(
		uintptr(unsafe.Pointer(address)),
		attributes,
		uintptr(unsafe.Pointer(&reader)),
	)
	if webView2Failed(hr) || reader == 0 {
		return 0, webView2Error("MFCreateSourceReaderFromURL", hr)
	}
	return reader, nil
}

func createMediaType(major, subtype webView2GUID) (uintptr, error) {
	if err := procMFCreateMediaType.Find(); err != nil {
		return 0, fmt.Errorf("goview: load MFCreateMediaType: %w", err)
	}
	var mediaType uintptr
	hr, _, _ := procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mediaType)))
	if webView2Failed(hr) || mediaType == 0 {
		return 0, webView2Error("MFCreateMediaType", hr)
	}
	if _, err := comCall(mediaType, mfAttributeSetGUID, uintptr(unsafe.Pointer(&mfMTMajorType)), uintptr(unsafe.Pointer(&major))); err != nil {
		releaseCOM(mediaType)
		return 0, err
	}
	if _, err := comCall(mediaType, mfAttributeSetGUID, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&subtype))); err != nil {
		releaseCOM(mediaType)
		return 0, err
	}
	return mediaType, nil
}

func extractAudioMF(
	ctx context.Context,
	source, outputDir string,
	duration time.Duration,
	progress system.MediaExtractionProgress,
) (string, int, int, error) {
	reader, err := createSourceReader(source, false)
	if err != nil {
		return "", 0, 0, err
	}
	defer releaseCOM(reader)
	comCall(reader, mfSourceReaderSetStreamSelection, mfSourceReaderFirstAudioStream, 1)
	if !streamAvailable(reader, mfSourceReaderFirstAudioStream) {
		audioPath := filepath.Join(outputDir, "asr-16k-mono.wav")
		writer, err := newMonoWAVWriter(audioPath, 16000, 1, 16, 2)
		if err != nil {
			return "", 0, 0, err
		}
		if err := writer.finalize(); err != nil {
			return "", 0, 0, err
		}
		if progress != nil {
			progress("audio", 1, 1, duration, duration)
		}
		return audioPath, 16000, 1, nil
	}
	mediaType, err := createMediaType(mfMediaTypeAudio, mfAudioPCM)
	if err != nil {
		return "", 0, 0, err
	}
	mediaTypeSetUint32(mediaType, mfMTAudioChans, 1)
	mediaTypeSetUint32(mediaType, mfMTAudioRate, 16000)
	mediaTypeSetUint32(mediaType, mfMTAudioBits, 16)
	mediaTypeSetUint32(mediaType, mfMTAudioBlock, 2)
	mediaTypeSetUint32(mediaType, mfMTAudioAvg, 32000)
	hr, _ := comCall(reader, mfSourceReaderSetCurrentMediaType, mfSourceReaderFirstAudioStream, 0, mediaType)
	releaseCOM(mediaType)
	if webView2Failed(hr) {
		return "", 0, 0, webView2Error("SetCurrentMediaType(audio)", hr)
	}
	current, err := currentMediaType(reader, mfSourceReaderFirstAudioStream)
	if err != nil {
		return "", 0, 0, err
	}
	defer releaseCOM(current)
	sampleRate := int(mediaTypeUint32(current, mfMTAudioRate))
	channels := int(mediaTypeUint32(current, mfMTAudioChans))
	bits := int(mediaTypeUint32(current, mfMTAudioBits))
	blockAlign := int(mediaTypeUint32(current, mfMTAudioBlock))
	if sampleRate <= 0 || channels <= 0 || bits <= 0 {
		return "", 0, 0, errors.New("goview: unsupported decoded audio format")
	}
	if blockAlign <= 0 {
		blockAlign = channels * ((bits + 7) / 8)
	}
	audioPath := filepath.Join(outputDir, "asr-16k-mono.wav")
	writer, err := newMonoWAVWriter(audioPath, sampleRate, channels, bits, blockAlign)
	if err != nil {
		return "", 0, 0, err
	}
	defer writer.close()

	lastProgress := time.Time{}
	for {
		if err := ctx.Err(); err != nil {
			writer.abort()
			return "", 0, 0, err
		}
		sample, flags, timestamp, err := readSourceSample(reader, mfSourceReaderFirstAudioStream)
		if err != nil {
			writer.abort()
			return "", 0, 0, err
		}
		if flags&mfSourceReaderEndOfStream != 0 {
			break
		}
		if sample == 0 {
			continue
		}
		data, err := sampleBytes(sample)
		releaseCOM(sample)
		if err != nil {
			writer.abort()
			return "", 0, 0, err
		}
		if err := writer.write(data, blockAlign); err != nil {
			writer.abort()
			return "", 0, 0, err
		}
		if progress != nil && (lastProgress.IsZero() || time.Since(lastProgress) >= 200*time.Millisecond) {
			current := int(timestamp / time.Second)
			total := int(duration / time.Second)
			progress("audio", current, total, timestamp, duration)
			lastProgress = time.Now()
		}
	}
	if err := writer.finalize(); err != nil {
		return "", 0, 0, err
	}
	if progress != nil {
		progress("audio", 1, 1, duration, duration)
	}
	return audioPath, 16000, 1, nil
}

func streamAvailable(reader uintptr, stream uint32) bool {
	mediaType, err := nativeMediaType(reader, stream)
	releaseCOM(mediaType)
	return err == nil
}

func extractKeyframesMF(
	ctx context.Context,
	source, outputDir string,
	options system.MediaExtractionOptions,
	progress system.MediaExtractionProgress,
) ([]system.MediaKeyframe, error) {
	totalDuration := options.Duration
	lastScanProgress := time.Time{}
	timestamps, err := listSourceKeyframesMF(ctx, source, func(position time.Duration) {
		if progress != nil && (lastScanProgress.IsZero() ||
			time.Since(lastScanProgress) >= 200*time.Millisecond) {
			progress("video-scan", 0, 0, position, totalDuration)
			lastScanProgress = time.Now()
		}
	})
	if err != nil {
		return nil, err
	}
	if len(timestamps) == 0 {
		return nil, errors.New("goview: video stream has no encoded keyframes")
	}
	if totalDuration <= 0 {
		totalDuration = timestamps[len(timestamps)-1]
	}

	reader, err := createSourceReader(source, true)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(reader)
	comCall(reader, mfSourceReaderSetStreamSelection, mfSourceReaderFirstVideoStream, 1)
	mediaType, err := createMediaType(mfMediaTypeVideo, mfVideoRGB32)
	if err != nil {
		return nil, err
	}
	hr, _ := comCall(reader, mfSourceReaderSetCurrentMediaType, mfSourceReaderFirstVideoStream, 0, mediaType)
	releaseCOM(mediaType)
	if webView2Failed(hr) {
		return nil, webView2Error("SetCurrentMediaType(video)", hr)
	}
	current, err := currentMediaType(reader, mfSourceReaderFirstVideoStream)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(current)
	frameSize := mediaTypeUint64(current, mfMTFrameSize)
	width := int(frameSize >> 32)
	height := int(frameSize & 0xffffffff)
	stride := int(int32(mediaTypeUint32(current, mfMTDefStride)))
	if width <= 0 || height <= 0 {
		return nil, errors.New("goview: decoded video frame size is unavailable")
	}
	if stride == 0 {
		stride = width * 4
	}
	targetWidth := options.MaxKeyframeWidth
	if targetWidth <= 0 {
		targetWidth = 1280
	}

	frames := make([]system.MediaKeyframe, 0, len(timestamps))
	for index, requestedTime := range timestamps {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sample, flags, timestamp, err := readSourceSampleAt(reader, mfSourceReaderFirstVideoStream, requestedTime)
		if err != nil {
			return nil, err
		}
		if flags&mfSourceReaderEndOfStream != 0 {
			break
		}
		if sample == 0 {
			continue
		}
		if timestamp <= 0 {
			timestamp = requestedTime
		}
		data, err := sampleBytes(sample)
		releaseCOM(sample)
		if err != nil {
			return nil, err
		}
		frame, err := decodedRGBFrame(data, width, height, stride)
		if err != nil {
			return nil, err
		}
		scaled := resizeRGBA(frame, targetWidth)
		path := filepath.Join(outputDir, "keyframes", fmt.Sprintf("keyframe-%04d_%010d.jpg", len(frames)+1, timestamp/time.Millisecond))
		if err := writeJPEG(path, scaled); err != nil {
			return nil, err
		}
		frames = append(frames, system.MediaKeyframe{
			Path:      path,
			Timestamp: timestamp,
			Source:    "encoded-keyframe",
		})
		if progress != nil {
			progress("video", index+1, len(timestamps), timestamp, totalDuration)
		}
	}
	if len(frames) == 0 {
		return nil, errors.New("goview: encoded keyframes could not be decoded")
	}
	return frames, nil
}

func listSourceKeyframesMF(
	ctx context.Context,
	source string,
	onPosition func(time.Duration),
) ([]time.Duration, error) {
	reader, err := createSourceReader(source, false)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(reader)
	comCall(reader, mfSourceReaderSetStreamSelection, mfSourceReaderFirstVideoStream, 1)
	native, err := nativeMediaType(reader, mfSourceReaderFirstVideoStream)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(native)
	hr, _ := comCall(reader, mfSourceReaderSetCurrentMediaType, mfSourceReaderFirstVideoStream, 0, native)
	if webView2Failed(hr) {
		return nil, webView2Error("SetCurrentMediaType(compressed video)", hr)
	}

	var timestamps []time.Duration
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sample, flags, timestamp, err := readSourceSample(reader, mfSourceReaderFirstVideoStream)
		if err != nil {
			return nil, err
		}
		if sample != 0 {
			if sampleAttributeUint32(sample, mfSampleExtensionCleanPoint) != 0 {
				timestamps = append(timestamps, timestamp)
			}
			releaseCOM(sample)
		}
		if flags&mfSourceReaderEndOfStream != 0 {
			break
		}
		if onPosition != nil {
			onPosition(timestamp)
		}
	}
	return timestamps, nil
}

func nativeMediaType(reader uintptr, stream uint32) (uintptr, error) {
	var mediaType uintptr
	hr, _ := comCall(reader, mfSourceReaderGetNativeMediaType, uintptr(stream), 0, uintptr(unsafe.Pointer(&mediaType)))
	if webView2Failed(hr) || mediaType == 0 {
		return 0, webView2Error("GetNativeMediaType", hr)
	}
	return mediaType, nil
}

func sampleAttributeUint32(sample uintptr, key webView2GUID) uint32 {
	var value uint32
	comCall(sample, mfAttributeGetUINT32, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value)))
	return value
}

func currentMediaType(reader uintptr, stream uint32) (uintptr, error) {
	var mediaType uintptr
	hr, _ := comCall(reader, mfSourceReaderGetCurrentMediaType, uintptr(stream), uintptr(unsafe.Pointer(&mediaType)))
	if webView2Failed(hr) || mediaType == 0 {
		return 0, webView2Error("GetCurrentMediaType", hr)
	}
	return mediaType, nil
}

func mediaTypeUint32(mediaType uintptr, key webView2GUID) uint32 {
	var value uint32
	comCall(mediaType, mfAttributeGetUINT32, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value)))
	return value
}

func mediaTypeUint64(mediaType uintptr, key webView2GUID) uint64 {
	var value uint64
	comCall(mediaType, mfAttributeGetUINT64, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value)))
	return value
}

func mediaTypeSetUint32(mediaType uintptr, key webView2GUID, value uint32) {
	comCall(mediaType, mfAttributeSetUINT32, uintptr(unsafe.Pointer(&key)), uintptr(value))
}

func readSourceSample(reader uintptr, stream uint32) (uintptr, uint32, time.Duration, error) {
	var actual uint32
	var flags uint32
	var timestamp int64
	var sample uintptr
	hr, _ := comCall(
		reader,
		mfSourceReaderReadSample,
		uintptr(stream),
		0,
		uintptr(unsafe.Pointer(&actual)),
		uintptr(unsafe.Pointer(&flags)),
		uintptr(unsafe.Pointer(&timestamp)),
		uintptr(unsafe.Pointer(&sample)),
	)
	if webView2Failed(hr) {
		return 0, 0, 0, webView2Error("ReadSample", hr)
	}
	return sample, flags, mfDurationFromTicks(uint64(max(timestamp, 0))), nil
}

func readSourceSampleAt(reader uintptr, stream uint32, position time.Duration) (uintptr, uint32, time.Duration, error) {
	positionType := webView2GUID{}
	position = max(position, 0)
	value := mfPropVariant{
		vt:    variantTypeInt64,
		value: [2]uint64{uint64(position / 100)},
	}
	hr, _ := comCall(reader, mfSourceReaderSetCurrentPosition, uintptr(unsafe.Pointer(&positionType)), uintptr(unsafe.Pointer(&value)))
	if webView2Failed(hr) {
		return 0, 0, 0, webView2Error("SetCurrentPosition", hr)
	}
	for {
		sample, flags, timestamp, err := readSourceSample(reader, stream)
		if err != nil {
			return 0, 0, 0, err
		}
		if flags&mfSourceReaderEndOfStream != 0 {
			return sample, flags, timestamp, nil
		}
		if sample == 0 {
			continue
		}
		// SourceReader may return the keyframe at the start of the GOP after
		// seeking. Keep decoding until the sample reaches the requested time,
		// otherwise multiple nearby timestamps collapse into one image.
		if timestamp+20*time.Millisecond < position {
			releaseCOM(sample)
			continue
		}
		return sample, flags, timestamp, nil
	}
}

func sampleBytes(sample uintptr) ([]byte, error) {
	var buffer uintptr
	hr, _ := comCall(sample, mfSampleConvertContiguous, uintptr(unsafe.Pointer(&buffer)))
	if webView2Failed(hr) || buffer == 0 {
		hr, _ = comCall(sample, mfSampleGetBufferByIndex, 0, uintptr(unsafe.Pointer(&buffer)))
	}
	if webView2Failed(hr) || buffer == 0 {
		return nil, webView2Error("IMFSample buffer", hr)
	}
	defer releaseCOM(buffer)
	var pointer uintptr
	var maximum uint32
	var current uint32
	hr, _ = comCall(
		buffer,
		mfBufferLock,
		uintptr(unsafe.Pointer(&pointer)),
		uintptr(unsafe.Pointer(&maximum)),
		uintptr(unsafe.Pointer(&current)),
	)
	if webView2Failed(hr) || pointer == 0 {
		return nil, webView2Error("IMFMediaBuffer::Lock", hr)
	}
	defer comCall(buffer, mfBufferUnlock)
	data := append([]byte(nil), unsafe.Slice((*byte)(pointerFromAddress(pointer)), current)...)
	return data, nil
}

type monoWAVWriter struct {
	file       *os.File
	buf        *bufio.Writer
	path       string
	sourceRate int
	channels   int
	bits       int
	blockAlign int
	ratio      float64
	nextOut    float64
	index      int64
	havePrev   bool
	previous   float64
	samples    int64
	failed     bool
}

func newMonoWAVWriter(path string, sourceRate, channels, bits, blockAlign int) (*monoWAVWriter, error) {
	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	if _, err := file.Write(make([]byte, 44)); err != nil {
		file.Close()
		return nil, err
	}
	return &monoWAVWriter{
		file: file, buf: bufio.NewWriterSize(file, 128*1024),
		path: path, sourceRate: sourceRate, channels: channels,
		bits: bits, blockAlign: blockAlign, ratio: float64(sourceRate) / 16000,
	}, nil
}

func (w *monoWAVWriter) write(data []byte, blockAlign int) error {
	if w == nil || w.failed || w.file == nil {
		return errors.New("goview: WAV writer is closed")
	}
	if blockAlign <= 0 {
		blockAlign = w.blockAlign
	}
	frameBytes := w.channels * ((w.bits + 7) / 8)
	if frameBytes <= 0 || blockAlign < frameBytes {
		return errors.New("goview: invalid decoded audio layout")
	}
	for offset := 0; offset+frameBytes <= len(data); offset += blockAlign {
		sum := 0.0
		for channel := 0; channel < w.channels; channel++ {
			sample := decodePCMSample(data[offset+channel*((w.bits+7)/8):], w.bits)
			sum += sample
		}
		w.processMono(sum / float64(w.channels))
	}
	return nil
}

func (w *monoWAVWriter) processMono(value float64) {
	if !w.havePrev {
		w.previous = value
		w.havePrev = true
		w.writeSample(value)
		w.nextOut = w.ratio
		w.index = 1
		return
	}
	for w.nextOut <= float64(w.index) {
		t := w.nextOut - float64(w.index-1)
		w.writeSample(w.previous + (value-w.previous)*t)
		w.nextOut += w.ratio
	}
	w.previous = value
	w.index++
}

func (w *monoWAVWriter) writeSample(value float64) {
	if value > 1 {
		value = 1
	} else if value < -1 {
		value = -1
	}
	var sample int16
	if value >= 0 {
		sample = int16(value*32767 + 0.5)
	} else {
		sample = int16(value*32768 - 0.5)
	}
	var bytes [2]byte
	binary.LittleEndian.PutUint16(bytes[:], uint16(sample))
	if _, err := w.buf.Write(bytes[:]); err != nil {
		w.failed = true
		return
	}
	w.samples++
}

func (w *monoWAVWriter) finalize() error {
	if w == nil || w.file == nil || w.failed {
		return errors.New("goview: WAV writing failed")
	}
	dataSize := uint32(min(w.samples*2, int64(math.MaxUint32-36)))
	if w.buf != nil {
		if err := w.buf.Flush(); err != nil {
			w.failed = true
			return err
		}
	}
	header := make([]byte, 44)
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], dataSize+36)
	copy(header[8:12], "WAVE")
	copy(header[12:16], "fmt ")
	binary.LittleEndian.PutUint32(header[16:20], 16)
	binary.LittleEndian.PutUint16(header[20:22], 1)
	binary.LittleEndian.PutUint16(header[22:24], 1)
	binary.LittleEndian.PutUint32(header[24:28], 16000)
	binary.LittleEndian.PutUint32(header[28:32], 32000)
	binary.LittleEndian.PutUint16(header[32:34], 2)
	binary.LittleEndian.PutUint16(header[34:36], 16)
	copy(header[36:40], "data")
	binary.LittleEndian.PutUint32(header[40:44], dataSize)
	if _, err := w.file.WriteAt(header, 0); err != nil {
		return err
	}
	return w.file.Close()
}

func (w *monoWAVWriter) abort() {
	if w != nil && w.file != nil {
		w.file.Close()
		_ = os.Remove(w.path)
		w.file = nil
	}
}

func (w *monoWAVWriter) close() {
	if w != nil && w.file != nil {
		w.file.Close()
		w.file = nil
	}
}

func decodePCMSample(data []byte, bits int) float64 {
	switch bits {
	case 8:
		if len(data) < 1 {
			return 0
		}
		return (float64(data[0]) - 128) / 128
	case 16:
		if len(data) < 2 {
			return 0
		}
		return float64(int16(binary.LittleEndian.Uint16(data))) / 32768
	case 24:
		if len(data) < 3 {
			return 0
		}
		value := int32(data[0]) | int32(data[1])<<8 | int32(data[2])<<16
		if value&0x800000 != 0 {
			value |= ^0xFFFFFF
		}
		return float64(value) / 8388608
	case 32:
		if len(data) < 4 {
			return 0
		}
		return float64(int32(binary.LittleEndian.Uint32(data))) / 2147483648
	default:
		return 0
	}
}

func decodedRGBFrame(data []byte, width, height, stride int) (*image.RGBA, error) {
	absStride := stride
	if absStride < 0 {
		absStride = -absStride
	}
	if width <= 0 || height <= 0 || absStride < width*4 || len(data) < absStride*height {
		return nil, errors.New("goview: decoded RGB frame buffer is incomplete")
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		sourceY := y
		if stride < 0 {
			sourceY = height - 1 - y
		}
		source := data[sourceY*absStride:]
		target := dst.Pix[y*dst.Stride:]
		for x := 0; x < width; x++ {
			s := source[x*4:]
			t := target[x*4:]
			t[0], t[1], t[2], t[3] = s[2], s[1], s[0], 255
		}
	}
	return dst, nil
}

func resizeRGBA(source *image.RGBA, maximumWidth int) *image.RGBA {
	if source == nil || maximumWidth <= 0 || source.Bounds().Dx() <= maximumWidth {
		return source
	}
	scale := float64(maximumWidth) / float64(source.Bounds().Dx())
	width := maximumWidth
	height := max(int(math.Round(float64(source.Bounds().Dy())*scale)), 1)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		sy := min(int(float64(y)/scale), source.Bounds().Dy()-1)
		for x := 0; x < width; x++ {
			sx := min(int(float64(x)/scale), source.Bounds().Dx()-1)
			copy(dst.Pix[y*dst.Stride+x*4:y*dst.Stride+(x+1)*4], source.Pix[sy*source.Stride+sx*4:sy*source.Stride+(sx+1)*4])
		}
	}
	return dst
}

func writeJPEG(path string, frame *image.RGBA) error {
	if frame == nil {
		return errors.New("goview: empty keyframe image")
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	encodeErr := jpeg.Encode(file, frame, &jpeg.Options{Quality: 86})
	closeErr := file.Close()
	if encodeErr != nil {
		return encodeErr
	}
	return closeErr
}
