//go:build audio_acceptance

package liveaudio

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"liberty.local/liberty/internal/domain"
)

// Explicit opt-in only. Records counts/timing, never PCM, device IDs or names.
func TestNativeMicrophoneContinuityAndRestartAcceptance(t *testing.T) {
	if os.Getenv("LIBERTY_NATIVE_MICROPHONE_ACCEPTANCE") != "1" {
		t.Skip("explicit microphone acceptance opt-in required")
	}
	seconds := 8
	if value := os.Getenv("LIBERTY_NATIVE_MICROPHONE_SECONDS"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 8 || parsed > 300 {
			t.Fatal("microphone duration must be 8..300 seconds")
		}
		seconds = parsed
	}
	audio := &Audio{}
	devices, err := audio.Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	id := os.Getenv("LIBERTY_NATIVE_MICROPHONE_DEVICE")
	if id == "" {
		// Physical built-in test input only; no arbitrary first-device fallback.
		for _, device := range devices {
			if strings.HasPrefix(device.ID, "coreaudio:") && strings.Contains(device.Name, "MacBook") {
				if id != "" {
					t.Fatal("explicit device required for ambiguous built-in inputs")
				}
				id = device.ID
			}
		}
	}
	if id == "" {
		t.Fatal("explicit physical microphone required")
	}
	for attempt := 0; attempt < 2; attempt++ {
		duration := time.Duration(seconds) * time.Second
		if attempt == 1 {
			duration = 2 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), duration+10*time.Second)
		var first, last time.Time
		var bytes int
		err := audio.Capture(ctx, id, func(frame []byte) error {
			if len(frame) == 0 || len(frame) > domain.LiveFrameBytes || len(frame)%32 != 0 {
				t.Error("invalid PCM frame")
			}
			if first.IsZero() {
				first = time.Now()
			}
			last = time.Now()
			bytes += len(frame)
			if last.Sub(first) >= duration {
				cancel()
			}
			return nil
		})
		cancel()
		wall := last.Sub(first).Seconds()
		pcm := float64(bytes) / 32000
		// Includes the first frame and at most a bounded tap tail. The capture
		// implementation separately rejects any sample-time gap, even <100 ms.
		if !errors.Is(err, context.Canceled) || wall < duration.Seconds() || pcm < wall-.1 || pcm > wall+.5 {
			t.Fatal("microphone continuity or cancellation failed", err, pcm, wall)
		}
		t.Logf("attempt=%d PCM=%.3fs wall=%.3fs; continuous sample timestamps and clean stop", attempt+1, pcm, wall)
	}
}
