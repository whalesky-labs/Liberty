package runner

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"liberty.local/liberty/internal/domain"
)

func runLivePCMFixture(mode string) {
	if _, err := os.Stdout.Write(bytes.Repeat([]byte{0x35}, domain.LiveFrameBytes+1600)); err != nil {
		os.Exit(2)
	}
	switch mode {
	case "live_pcm_wait":
		time.Sleep(30 * time.Second)
	case "live_pcm_failure":
		os.Exit(3)
	case "live_pcm_descendant":
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "LIBERTY_RUNNER_TEST_CHILD=descendant")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if child.Start() != nil {
			os.Exit(2)
		}
	}
}

func TestCapturePCMDrainsAfterProcessExit(t *testing.T) {
	for _, mode := range []string{"live_pcm_eof", "live_pcm_descendant"} {
		t.Run(mode, func(t *testing.T) {
			spec := testSpec(t, mode)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var frames [][]byte
			err := CapturePCM(ctx, spec.Python, nil, spec.Directory, func(pcm []byte) error {
				if len(frames) == 0 {
					// The writer can exit before a paced consumer finishes. Exceed
					// WaitDelay, including the race helper's one-second exit wait.
					time.Sleep(2500 * time.Millisecond)
				}
				frames = append(frames, append([]byte(nil), pcm...))
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(frames) != 2 || len(frames[0]) != domain.LiveFrameBytes || len(frames[1]) != 1600 || !bytes.Equal(bytes.Join(frames, nil), bytes.Repeat([]byte{0x35}, 4800)) {
				t.Fatal("capture did not preserve both full frame and tail")
			}
		})
	}
}

func TestCapturePCMReapsOnCancelConsumerFailureAndProcessFailure(t *testing.T) {
	for _, mode := range []string{"cancel", "consumer", "process"} {
		t.Run(mode, func(t *testing.T) {
			child := "live_pcm_wait"
			want := error(context.Canceled)
			if mode == "process" {
				child, want = "live_pcm_failure", domain.ErrLiveCapture
			} else if mode == "consumer" {
				want = domain.ErrLiveBackpressure
			}
			spec := testSpec(t, child)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			calls := 0
			err := CapturePCM(ctx, spec.Python, nil, spec.Directory, func(pcm []byte) error {
				calls++
				if mode == "cancel" {
					cancel()
				} else if mode == "consumer" {
					return want
				}
				return nil
			})
			if !errors.Is(err, want) || calls != 1 {
				t.Fatalf("got %v (%d frames), want %v and one full frame", err, calls, want)
			}
		})
	}
}

func TestLiveThreadBudgetKeepsAppleSiliconStreamingOnOneThread(t *testing.T) {
	for _, tc := range []struct {
		platform, architecture string
		requested, want        uint32
	}{
		{"darwin", "arm64", 2, 1},
		{"darwin", "arm64", 8, 1},
		{"darwin", "amd64", 2, 2},
		{"windows", "amd64", 2, 2},
		{"windows", "amd64", 0, 1},
		{"windows", "amd64", 32, 8},
	} {
		if got := liveInferenceThreads(tc.requested, tc.platform, tc.architecture); got != tc.want {
			t.Errorf("%s/%s budget %d: got %d, want %d", tc.platform, tc.architecture, tc.requested, got, tc.want)
		}
	}
}

func TestLiveProtocolRejectsDuplicatesInvalidTimelineAndUnboundedEvents(t *testing.T) {
	valid := `{"protocol":"liberty-live-asr","version":1,"sequence":2,"type":"final","segmentId":1,"revision":3,"startMs":100,"endMs":800,"text":"synthetic"}`
	if e, err := ParseLiveEvent([]byte(valid)); err != nil || e.Text != "synthetic" {
		t.Fatal(e, err)
	}
	for _, value := range []string{strings.Replace(valid, `"version":1`, `"version":1,"version":1`, 1), strings.Replace(valid, `"endMs":800`, `"endMs":99`, 1), strings.Replace(valid, `"revision":3`, `"revision":0`, 1), strings.Replace(valid, `"version":1`, `"version":true`, 1), strings.Replace(valid, `"synthetic"`, `"`+strings.Repeat("x", 9000)+`"`, 1), strings.Replace(valid, `"final"`, `"unknown"`, 1)} {
		if _, err := ParseLiveEvent([]byte(value)); err == nil {
			t.Fatal("invalid live event accepted")
		}
	}
}

func TestLiveMeterReportsEnhancementFallbackWithStrictType(t *testing.T) {
	raw := []byte(`{"protocol":"liberty-live-asr","version":1,"sequence":1,"type":"meter","endMs":100,"level":0.1,"processingMs":5,"enhancementPaused":true}`)
	event, err := ParseLiveEvent(raw)
	if err != nil || !event.EnhancementPaused {
		t.Fatal("enhancement state missing", err)
	}
	if _, err := ParseLiveEvent(bytes.Replace(raw, []byte(`"enhancementPaused":true`), []byte(`"enhancementPaused":"true"`), 1)); err == nil {
		t.Fatal("untyped enhancement state accepted")
	}
}
