package liveaudio

import (
	"encoding/binary"
	"errors"
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"liberty.local/liberty/internal/domain"
)

// Loading APIs does not enumerate content or request recording permission.
func TestScreenAudioLoadsNativeInterfacesWithoutStartingCapture(t *testing.T) {
	api, err := loadScreenAudio()
	if err != nil {
		t.Skip("ScreenCaptureKit audio requires macOS 13 or later")
	}
	if api.output == 0 || api.buffers == nil || api.description == nil {
		t.Fatal("native audio interfaces incomplete")
	}
}

// Exercise the real CoreMedia ABI with synthetic audio, without requesting
// permission or recording a device. An oversized AudioBufferList fails on macOS
// even when it has more capacity than the mono stream needs.
func TestScreenAudioReadsCoreMediaMonoBuffer(t *testing.T) {
	api, err := loadScreenAudio()
	if err != nil {
		t.Skip("ScreenCaptureKit audio requires macOS 13 or later")
	}
	cm, err := purego.Dlopen("/System/Library/Frameworks/CoreMedia.framework/CoreMedia", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(cm)
	var createFormat func(uintptr, *audioDescription, uintptr, uintptr, uintptr, uintptr, uintptr, *uintptr) int32
	var createBlock func(uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uint32, *uintptr) int32
	var replaceBytes func(unsafe.Pointer, uintptr, uintptr, uintptr) int32
	var createSample func(uintptr, uintptr, uintptr, int64, int64, uintptr, int64, uintptr, *uintptr) int32
	purego.RegisterLibFunc(&createFormat, cm, "CMAudioFormatDescriptionCreate")
	purego.RegisterLibFunc(&createBlock, cm, "CMBlockBufferCreateWithMemoryBlock")
	purego.RegisterLibFunc(&replaceBytes, cm, "CMBlockBufferReplaceDataBytes")
	purego.RegisterLibFunc(&createSample, cm, "CMSampleBufferCreateReady")
	d := audioDescription{Rate: 16000, Format: 0x6c70636d, Flags: 41, BytesPerPacket: 4, FramesPerPacket: 1, BytesPerFrame: 4, Channels: 1, Bits: 32}
	var format, block, sample uintptr
	if status := createFormat(0, &d, 0, 0, 0, 0, 0, &format); status != 0 {
		t.Fatal("create audio format", status)
	}
	defer api.release(format)
	values := make([]float32, domain.LiveFrameBytes/2)
	for i := range values {
		values[i] = .25
	}
	bytes := uintptr(len(values) * 4)
	if status := createBlock(0, 0, bytes, 0, 0, 0, bytes, 0, &block); status != 0 {
		t.Fatal("create audio block", status)
	}
	defer api.release(block)
	if status := replaceBytes(unsafe.Pointer(&values[0]), block, 0, bytes); status != 0 {
		t.Fatal("fill synthetic audio", status)
	}
	runtime.KeepAlive(values)
	if status := createSample(0, block, format, int64(len(values)), 0, 0, 0, 0, &sample); status != 0 {
		t.Fatal("create audio sample", status)
	}
	defer api.release(sample)
	sink := screenAudioSink{api: api, failure: make(chan error, 1)}
	var frames [][]byte
	sink.pcm.emit = func(frame []byte) error { frames = append(frames, frame); return nil }
	sink.receive(sample)
	select {
	case err := <-sink.failure:
		t.Fatal("valid mono audio was rejected", err)
	default:
	}
	if len(frames) != 1 || len(frames[0]) != domain.LiveFrameBytes {
		t.Fatal("synthetic audio did not yield one 100 ms frame")
	}
	for i := 0; i < len(frames[0]); i += 2 {
		if int16(binary.LittleEndian.Uint16(frames[0][i:])) != 8192 {
			t.Fatal("synthetic PCM sample changed")
		}
	}
}

func TestScreenAudioPermissionFailureIsDistinct(t *testing.T) {
	if !errors.Is(screenAudioFailure(-3801), domain.ErrLiveSystemPermission) {
		t.Fatal("system recording denial was hidden as a generic capture failure")
	}
	for _, code := range []int64{0, -3802, -3818, -1} {
		if !errors.Is(screenAudioFailure(code), domain.ErrLiveCapture) {
			t.Fatal("non-permission capture failure was misreported", code)
		}
	}
}
