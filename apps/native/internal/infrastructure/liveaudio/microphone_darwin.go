package liveaudio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"liberty.local/liberty/internal/domain"
)

// CoreAudio selectors and AVAudioEngine's AudioUnit device property, from the
// macOS SDK. The system-wide default device is never changed.
const (
	audioGlobalScope = uint32(0x676c6f62) // glob
	audioInputScope  = uint32(0x696e7074) // inpt
)

type audioPropertyAddress struct{ Selector, Scope, Element uint32 }
type microphoneAPI struct {
	size    func(uint32, *audioPropertyAddress, uint32, uintptr, *uint32) int32
	get     func(uint32, *audioPropertyAddress, uint32, uintptr, *uint32, unsafe.Pointer) int32
	setUnit func(uintptr, uint32, uint32, uint32, unsafe.Pointer, uint32) int32
	getUnit func(uintptr, uint32, uint32, uint32, unsafe.Pointer, *uint32) int32
	release func(uintptr)
	string  func(uintptr, *byte, int64, uint32) bool
}

var loadMicrophone = sync.OnceValues(func() (microphoneAPI, error) {
	var api microphoneAPI
	for _, name := range []string{"Foundation", "AVFoundation", "AVFAudio", "CoreAudio", "AudioToolbox"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return api, domain.ErrRuntimeUnsupported
		}
	}
	purego.RegisterLibFunc(&api.size, purego.RTLD_DEFAULT, "AudioObjectGetPropertyDataSize")
	purego.RegisterLibFunc(&api.get, purego.RTLD_DEFAULT, "AudioObjectGetPropertyData")
	purego.RegisterLibFunc(&api.setUnit, purego.RTLD_DEFAULT, "AudioUnitSetProperty")
	purego.RegisterLibFunc(&api.getUnit, purego.RTLD_DEFAULT, "AudioUnitGetProperty")
	purego.RegisterLibFunc(&api.release, purego.RTLD_DEFAULT, "CFRelease")
	purego.RegisterLibFunc(&api.string, purego.RTLD_DEFAULT, "CFStringGetCString")
	return api, nil
})

func microphoneID(uid string) string {
	sum := sha256.Sum256([]byte(uid))
	return "coreaudio:" + hex.EncodeToString(sum[:])
}

func (api microphoneAPI) text(device, property uint32) (string, error) {
	address := audioPropertyAddress{property, audioGlobalScope, 0}
	var value uintptr
	size := uint32(unsafe.Sizeof(value))
	if api.get(device, &address, 0, 0, &size, unsafe.Pointer(&value)) != 0 || value == 0 {
		return "", domain.ErrLiveCapture
	}
	defer api.release(value)
	buffer := make([]byte, 1024)
	if !api.string(value, &buffer[0], int64(len(buffer)), 0x08000100) { // UTF-8
		return "", domain.ErrLiveCapture
	}
	valueText := strings.TrimRight(string(buffer), "\x00")
	if valueText == "" || strings.ContainsAny(valueText, "\x00\r\n") {
		return "", domain.ErrLiveCapture
	}
	return valueText, nil
}

func (a *Audio) microphones(ctx context.Context) ([]device, error) {
	api, err := loadMicrophone()
	if err != nil {
		return nil, err
	}
	address := audioPropertyAddress{0x64657623, audioGlobalScope, 0} // dev#
	var size uint32
	if api.size(1, &address, 0, 0, &size) != 0 || size%4 != 0 || size > 512*4 {
		return nil, domain.ErrLiveCapture
	}
	if size == 0 {
		return []device{}, nil
	}
	ids := make([]uint32, size/4)
	if api.get(1, &address, 0, 0, &size, unsafe.Pointer(&ids[0])) != 0 || size > uint32(len(ids)*4) || size%4 != 0 {
		return nil, domain.ErrLiveCapture
	}
	result := []device{}
	for _, id := range ids[:size/4] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		streams := audioPropertyAddress{0x73746d23, audioInputScope, 0} // stm#
		var streamBytes uint32
		if api.size(id, &streams, 0, 0, &streamBytes) != 0 || streamBytes == 0 {
			continue
		}
		uid, err := api.text(id, 0x75696420) // uid
		if err != nil {
			return nil, err
		}
		name, err := api.text(id, 0x6c6e616d) // lnam
		if err != nil {
			return nil, err
		}
		result = append(result, device{domain.AudioDevice{ID: microphoneID(uid), Name: name}, strconv.FormatUint(uint64(id), 10)})
	}
	return result, nil
}

func microphonePermission(ctx context.Context) error {
	media := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "soun")
	class := objc.ID(objc.GetClass("AVCaptureDevice"))
	switch objc.Send[int64](class, objc.RegisterName("authorizationStatusForMediaType:"), media) {
	case 3: // authorized
		return nil
	case 0: // request only after the user starts capture
		reply := make(chan bool, 1)
		block := objc.NewBlock(func(_ objc.Block, granted bool) { reply <- granted })
		class.Send(objc.RegisterName("requestAccessForMediaType:completionHandler:"), media, block)
		block.Release()
		select {
		case granted := <-reply:
			if granted {
				return nil
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return domain.ErrLiveCapture
}

type microphoneSink struct {
	mu           sync.Mutex
	closed       bool
	failed       bool
	failErr      error
	rate         float64
	nextSample   int64
	hasTimestamp bool
	rawSamples   uint64
	frames       chan []byte
	failure      chan error
	pcm          pcmFrames
}

func newMicrophoneSink() *microphoneSink {
	s := &microphoneSink{frames: make(chan []byte, 25), failure: make(chan error, 1)}
	s.pcm.emit = func(frame []byte) error {
		select {
		case s.frames <- frame:
			return nil
		default:
			return domain.ErrLiveBackpressure
		}
	}
	return s
}

// Called under mu, including synthetic tests. The audio callback never waits
// for ASR or disk. Sample-time gaps fail rather than silently compressing time.
func (s *microphoneSink) receive(samples [][]float32, frames, stride int, rate float64, position int64, validTime bool) {
	if s.closed || s.failed {
		return
	}
	fail := func(err error) { s.failed = true; s.failErr = err; s.failure <- err }
	if frames <= 0 || frames > 76800 || len(samples) == 0 || len(samples) > 8 || stride < 1 || stride > 8 || rate < 16000 || rate > 192000 || math.IsNaN(rate) || math.IsInf(rate, 0) || float64(frames) > rate*.4 || !validTime {
		fail(domain.ErrLiveCapture)
		return
	}
	if s.hasTimestamp && (rate != s.rate || position != s.nextSample) {
		fail(domain.ErrLiveCapture)
		return
	}
	for _, channel := range samples {
		if len(channel) < (frames-1)*stride+1 {
			fail(domain.ErrLiveCapture)
			return
		}
	}
	s.rate, s.nextSample, s.hasTimestamp = rate, position+int64(frames), true
	s.rawSamples += uint64(frames)
	for i := 0; i < frames; i++ {
		value := float64(0)
		for _, channel := range samples {
			value += float64(channel[i*stride]) / float64(len(samples))
		}
		if err := s.pcm.sample(value, rate); err != nil {
			fail(err)
			return
		}
	}
}

func (s *microphoneSink) tap(buffer, when objc.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.failed {
		return
	}
	format := buffer.Send(objc.RegisterName("format"))
	frames := objc.Send[uint32](buffer, objc.RegisterName("frameLength"))
	channels := objc.Send[uint32](format, objc.RegisterName("channelCount"))
	stride := objc.Send[uint64](buffer, objc.RegisterName("stride"))
	rate := objc.Send[float64](format, objc.RegisterName("sampleRate"))
	data := objc.Send[**float32](buffer, objc.RegisterName("floatChannelData"))
	if data == nil || frames == 0 || frames > 76800 || channels == 0 || channels > 8 || stride == 0 || stride > 8 {
		s.failed = true
		s.failErr = domain.ErrLiveCapture
		s.failure <- domain.ErrLiveCapture
		return
	}
	samples := make([][]float32, channels)
	for i, pointer := range unsafe.Slice(data, channels) {
		if pointer != nil {
			samples[i] = unsafe.Slice(pointer, (uint64(frames)-1)*stride+1)
		}
	}
	s.receive(samples, int(frames), int(stride), rate,
		objc.Send[int64](when, objc.RegisterName("sampleTime")), objc.Send[bool](when, objc.RegisterName("isSampleTimeValid")))
}

func (a *Audio) captureMicrophone(ctx context.Context, id string, consume func([]byte) error) (captureErr error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	devices, err := a.microphones(ctx)
	if err != nil {
		return err
	}
	var selected uint32
	for _, device := range devices {
		if device.public.ID == id {
			value, err := strconv.ParseUint(device.input, 10, 32)
			if err != nil {
				return domain.ErrLiveInput
			}
			selected = uint32(value)
			break
		}
	}
	if selected == 0 {
		return domain.ErrLiveInput
	}
	api, err := loadMicrophone()
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	if err := microphonePermission(ctx); err != nil {
		return err
	}
	// Revalidate identity after a permission prompt or device hotplug.
	uid, err := api.text(selected, 0x75696420)
	if err != nil || microphoneID(uid) != id {
		return domain.ErrLiveInput
	}
	engine := objc.ID(objc.GetClass("AVAudioEngine")).Send(objc.RegisterName("new"))
	if engine == 0 {
		return domain.ErrLiveCapture
	}
	defer engine.Send(objc.RegisterName("release"))
	input := engine.Send(objc.RegisterName("inputNode"))
	unit := objc.Send[uintptr](input, objc.RegisterName("audioUnit"))
	if unit == 0 || api.setUnit(unit, 2000, 0, 0, unsafe.Pointer(&selected), 4) != 0 {
		return domain.ErrLiveCapture
	}
	var actual uint32
	size := uint32(4)
	if api.getUnit(unit, 2000, 0, 0, unsafe.Pointer(&actual), &size) != 0 || actual != selected {
		return domain.ErrLiveInput
	}
	format := input.Send(objc.RegisterName("outputFormatForBus:"), uint64(0))
	rate := objc.Send[float64](format, objc.RegisterName("sampleRate"))
	channels := objc.Send[uint32](format, objc.RegisterName("channelCount"))
	if rate < 16000 || rate > 192000 || math.IsNaN(rate) || math.IsInf(rate, 0) || channels == 0 || channels > 8 {
		return domain.ErrLiveCapture
	}
	sink := newMicrophoneSink()
	block := objc.NewBlock(func(_ objc.Block, buffer, when objc.ID) { sink.tap(buffer, when) })
	defer block.Release()
	input.Send(objc.RegisterName("installTapOnBus:bufferSize:format:block:"), uint64(0), uint32(rate/10), format, block)
	consumerFailed := false
	defer func() {
		engine.Send(objc.RegisterName("stop"))
		input.Send(objc.RegisterName("removeTapOnBus:"), uint64(0))
		sink.mu.Lock()
		sink.closed = true
		failErr := sink.failErr
		sink.mu.Unlock()
		if !consumerFailed {
			if err := sink.drain(consume); err != nil && !errors.Is(err, context.Canceled) {
				captureErr = err
			}
		}
		if failErr != nil && !consumerFailed {
			captureErr = failErr
		}
	}()
	var failure objc.ID
	if !objc.Send[bool](engine, objc.RegisterName("startAndReturnError:"), &failure) {
		return domain.ErrLiveCapture
	}
	stalled := time.NewTimer(3 * time.Second)
	defer stalled.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-sink.failure:
			return err
		case <-stalled.C:
			return domain.ErrLiveCapture
		case frame := <-sink.frames:
			stalled.Reset(3 * time.Second)
			if err := consume(frame); err != nil {
				consumerFailed = true
				return err
			}
		}
	}
}

// Only called after stop/removeTap and the callback mutex barrier. Full frames
// and the final complete millisecond are delivered before releasing capture.
func (s *microphoneSink) drain(consume func([]byte) error) error {
	for len(s.frames) > 0 {
		if err := consume(<-s.frames); err != nil {
			return err
		}
	}
	if n := len(s.pcm.buffer) / 32 * 32; n > 0 && !s.failed {
		if err := consume(s.pcm.buffer[:n]); err != nil {
			return err
		}
	}
	s.pcm.buffer = nil
	return nil
}
