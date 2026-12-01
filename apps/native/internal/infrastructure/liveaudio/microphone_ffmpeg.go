//go:build !darwin

package liveaudio

import (
	"context"
	"time"

	"liberty.local/liberty/internal/domain"
	"liberty.local/liberty/internal/infrastructure/execution"
	"liberty.local/liberty/internal/infrastructure/runner"
)

func (a *Audio) ffmpegMicrophones(ctx context.Context) (execution.Runtime, []device, error) {
	r, err := a.Runtime.Resolve(ctx)
	if err != nil {
		return r, nil, err
	}
	args := deviceListArgs()
	if len(args) == 0 {
		return r, nil, domain.ErrRuntimeUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	output, err := runner.CaptureDeviceOutput(ctx, r.FFmpeg, args, a.Directory)
	if err != nil {
		return r, nil, err
	}
	return r, parseDevices(output), nil
}

func (a *Audio) microphones(ctx context.Context) ([]device, error) {
	_, devices, err := a.ffmpegMicrophones(ctx)
	return devices, err
}

func (a *Audio) captureMicrophone(ctx context.Context, id string, consume func([]byte) error) error {
	r, devices, err := a.ffmpegMicrophones(ctx)
	if err != nil {
		return err
	}
	for _, d := range devices {
		if d.public.ID == id {
			return runner.CapturePCM(ctx, r.FFmpeg, captureArgs(d.input), a.Directory, consume)
		}
	}
	return domain.ErrLiveInput
}
