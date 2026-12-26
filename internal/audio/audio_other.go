//go:build !darwin || !cgo

// Package audio captures whatever the system is playing.
package audio

import (
	"fmt"
	"runtime"
)

func Start() (sampleRate float64, err error) {
	return 0, fmt.Errorf("cannot capture system audio on %s: this build supports only macOS 14.2+ with cgo", runtime.GOOS)
}

func Read([]float32) int { return 0 }
