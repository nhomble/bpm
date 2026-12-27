//go:build !(darwin && cgo) && !(windows && (amd64 || arm64))

// Package audio captures whatever the system is playing.
package audio

import (
	"fmt"
	"runtime"
)

func Start() (sampleRate float64, err error) {
	return 0, fmt.Errorf("cannot capture system audio on %s/%s: bpm supports 64-bit Windows, and macOS 14.2+ when built with cgo", runtime.GOOS, runtime.GOARCH)
}

func Read([]float32) int { return 0 }
