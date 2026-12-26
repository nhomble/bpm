package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nhomble/bpm/internal/audio"
	"github.com/nhomble/bpm/internal/wav"
)

// A Sampler supplies mono audio, one frame at a time.
type Sampler interface {
	// Rate is the number of samples per second.
	Rate() float64
	// Sample returns the samples for the next frame. The error says why there
	// are no more, and is io.EOF when the audio ends.
	Sample() ([]float32, error)
}

// newSampler reads the WAV file called name, or stdin if it is "-". With no
// name it listens to the system, giving up after timeout unless that is 0.
func newSampler(name string, fps int, timeout time.Duration) (Sampler, error) {
	switch name {
	case "":
		return newDeviceSampler(fps, timeout)
	case "-":
		return newWAVSampler(os.Stdin, fps)
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sampler, err := newWAVSampler(f, fps)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return sampler, nil
}

// deviceSampler captures system audio in real time.
type deviceSampler struct {
	rate    float64
	buf     []float32
	tick    <-chan time.Time
	start   time.Time
	timeout time.Duration
}

func newDeviceSampler(fps int, timeout time.Duration) (*deviceSampler, error) {
	rate, err := audio.Start()
	if err != nil {
		return nil, err
	}
	return &deviceSampler{
		rate:    rate,
		buf:     make([]float32, 1<<18),
		tick:    time.Tick(time.Second / time.Duration(fps)),
		start:   time.Now(),
		timeout: timeout,
	}, nil
}

func (d *deviceSampler) Rate() float64 { return d.rate }

func (d *deviceSampler) Sample() ([]float32, error) {
	if d.timeout > 0 && time.Since(d.start) > d.timeout {
		return nil, fmt.Errorf("no tempo found in %v; is music playing, and may this terminal record system audio?", d.timeout)
	}
	<-d.tick
	return d.buf[:audio.Read(d.buf)], nil
}

// wavSampler hands out a WAV file as fast as it can be analyzed.
type wavSampler struct {
	rate    float64
	samples []float32 // not handed out yet
	frame   int       // samples per frame
}

// newWAVSampler reads all of r.
func newWAVSampler(r io.Reader, fps int) (*wavSampler, error) {
	samples, rate, err := wav.Decode(r)
	if err != nil {
		return nil, err
	}
	return &wavSampler{rate: rate, samples: samples, frame: int(rate) / fps}, nil
}

func (w *wavSampler) Rate() float64 { return w.rate }

func (w *wavSampler) Sample() ([]float32, error) {
	if len(w.samples) == 0 {
		return nil, io.EOF
	}
	n := min(w.frame, len(w.samples))
	frame := w.samples[:n]
	w.samples = w.samples[n:]
	return frame, nil
}
