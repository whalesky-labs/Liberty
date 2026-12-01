package liveaudio

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"liberty.local/liberty/internal/domain"
)

func TestMicrophoneIdentityUsesStableUIDWithoutExposingIt(t *testing.T) {
	first := microphoneID("synthetic-device-uid")
	if first != microphoneID("synthetic-device-uid") || first == microphoneID("replacement-device") || strings.Contains(first, "synthetic") {
		t.Fatal("microphone identity is unstable or exposes the device UID")
	}
	// Legacy ffmpeg indices cannot silently select a different native device.
	if err := (&Audio{}).Capture(context.Background(), deviceID(0, "synthetic"), func([]byte) error {
		t.Fatal("unrecognized device opened capture")
		return nil
	}); !errors.Is(err, domain.ErrLiveInput) {
		t.Fatal("legacy device must be explicitly reselected", err)
	}
}

func TestMicrophoneContinuousFramesPreserveDurationAndStereoMix(t *testing.T) {
	for _, rate := range []int{16000, 44100, 48000, 96000} {
		s := newMicrophoneSink()
		var total int
		s.pcm.emit = func(frame []byte) error {
			if len(frame) != domain.LiveFrameBytes {
				t.Fatal("frame size changed")
			}
			for i := 0; i < len(frame); i += 2 {
				if got := int16(binary.LittleEndian.Uint16(frame[i:])); got < 8191 || got > 8192 {
					t.Fatal("stereo downmix changed constant input", got)
				}
			}
			total += len(frame)
			return nil
		}
		for offset := 0; offset < rate*3; {
			n := min(1024, rate*3-offset)
			interleaved := make([]float32, n*2)
			for i := 0; i < n; i++ {
				interleaved[i*2], interleaved[i*2+1] = .75, -.25
			}
			s.receive([][]float32{interleaved, interleaved[1:]}, n, 2, float64(rate), int64(offset), true)
			offset += n
		}
		if s.failed || total != 3*32000 || len(s.pcm.buffer) != 0 || s.rawSamples != uint64(rate*3) {
			t.Fatal("native frame routing lost samples", rate, total)
		}
	}
}

func TestMicrophoneRejectsTimestampGapsReplaysAndRateChanges(t *testing.T) {
	for _, tc := range []struct {
		position int64
		rate     float64
		valid    bool
	}{{2048, 48000, true}, {0, 48000, true}, {1024, 44100, true}, {1024, 48000, false}} {
		s := newMicrophoneSink()
		pcm := [][]float32{make([]float32, 1024)}
		s.receive(pcm, 1024, 1, 48000, 0, true)
		s.receive(pcm, 1024, 1, tc.rate, tc.position, tc.valid)
		if !s.failed || !errors.Is(<-s.failure, domain.ErrLiveCapture) || s.rawSamples != 1024 {
			t.Fatal("audio discontinuity silently compressed the timeline")
		}
		// A failed capture never accepts later samples or blocks the callback.
		s.receive(pcm, 1024, 1, 48000, 1024, true)
		if s.rawSamples != 1024 || len(s.failure) != 0 {
			t.Fatal("failed capture resumed")
		}
	}
}

func TestMicrophoneSlowConsumerFailsWithoutDroppingOldFrames(t *testing.T) {
	s := newMicrophoneSink()
	for i := 0; i < 26; i++ {
		s.receive([][]float32{make([]float32, 1600)}, 1600, 1, 16000, int64(i*1600), true)
	}
	if len(s.frames) != 25 || !s.failed || !errors.Is(<-s.failure, domain.ErrLiveBackpressure) {
		t.Fatal("microphone queue was unbounded or silently dropped a frame")
	}
}

func TestMicrophoneNativeBufferABIAndClosedCallback(t *testing.T) {
	if _, err := loadMicrophone(); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	format := objc.ID(objc.GetClass("AVAudioFormat")).Send(objc.RegisterName("alloc")).Send(
		objc.RegisterName("initWithCommonFormat:sampleRate:channels:interleaved:"), uint64(1), float64(48000), uint32(1), false)
	defer format.Send(objc.RegisterName("release"))
	buffer := objc.ID(objc.GetClass("AVAudioPCMBuffer")).Send(objc.RegisterName("alloc")).Send(
		objc.RegisterName("initWithPCMFormat:frameCapacity:"), format, uint32(4800))
	defer buffer.Send(objc.RegisterName("release"))
	buffer.Send(objc.RegisterName("setFrameLength:"), uint32(4800))
	channels := objc.Send[**float32](buffer, objc.RegisterName("floatChannelData"))
	for i := range unsafe.Slice(*channels, 4800) {
		unsafe.Slice(*channels, 4800)[i] = .25
	}
	when := objc.ID(objc.GetClass("AVAudioTime")).Send(objc.RegisterName("timeWithSampleTime:atRate:"), int64(0), float64(48000))
	s := newMicrophoneSink()
	s.tap(buffer, when)
	if s.failed || s.rawSamples != 4800 || len(s.frames) != 1 {
		t.Fatal("native AVAudioPCMBuffer did not produce one complete frame")
	}
	s.closed = true
	s.tap(buffer, when)
	if s.failed || s.rawSamples != 4800 {
		t.Fatal("closed tap processed a late callback")
	}
}

func TestMicrophoneMalformedSamplesFailClosed(t *testing.T) {
	for _, samples := range [][][]float32{nil, {nil}, {{float32(math.NaN())}}, {{float32(math.Inf(1))}}} {
		s := newMicrophoneSink()
		s.receive(samples, 1, 1, 16000, 0, true)
		if !s.failed || !errors.Is(<-s.failure, domain.ErrLiveCapture) {
			t.Fatal("malformed microphone samples accepted")
		}
	}
}

func TestMicrophoneStopDrainsFullFramesAndFinalMillisecond(t *testing.T) {
	s := newMicrophoneSink()
	// 150 ms plus a fractional millisecond; complete milliseconds must survive.
	s.receive([][]float32{make([]float32, 2407)}, 2407, 1, 16000, 0, true)
	s.closed = true
	var lengths []int
	if err := s.drain(func(frame []byte) error { lengths = append(lengths, len(frame)); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(lengths) != 2 || lengths[0] != 3200 || lengths[1] != 1600 || len(s.frames) != 0 || s.pcm.buffer != nil {
		t.Fatal("stop lost or repeated captured tail", lengths)
	}
	if err := s.drain(func([]byte) error { t.Fatal("tail replayed"); return nil }); err != nil {
		t.Fatal(err)
	}
}
