package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nhomble/bpm/internal/audio"
	"github.com/nhomble/bpm/internal/wav"
)

// A source returns the samples for the next frame. Its error says why there are
// no more, and is io.EOF at the end of a file.
type source func() ([]float32, error)

// listen captures system audio in real time, giving up after timeout unless it is 0.
func listen(fps int, timeout time.Duration) (source, float64, error) {
	rate, err := audio.Start()
	if err != nil {
		return nil, 0, err
	}
	buf := make([]float32, 1<<18)
	tick := time.Tick(time.Second / time.Duration(fps))
	start := time.Now()
	return func() ([]float32, error) {
		if timeout > 0 && time.Since(start) > timeout {
			return nil, fmt.Errorf("no tempo found in %v; is music playing, and may this terminal record system audio?", timeout)
		}
		<-tick
		return buf[:audio.Read(buf)], nil
	}, rate, nil
}

// open reads a WAV file, or stdin if name is "-", as fast as it can be analyzed.
func open(name string, fps int) (source, float64, error) {
	in := os.Stdin
	if name != "-" {
		f, err := os.Open(name)
		if err != nil {
			return nil, 0, err
		}
		defer f.Close()
		in = f
	}
	samples, rate, err := wav.Decode(in)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", name, err)
	}
	perFrame := int(rate) / fps
	return func() ([]float32, error) {
		if len(samples) == 0 {
			return nil, io.EOF
		}
		n := min(perFrame, len(samples))
		frame := samples[:n]
		samples = samples[n:]
		return frame, nil
	}, rate, nil
}
