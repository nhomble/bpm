// Package analysis finds tempo, hits and frequency levels in a stream of samples.
package analysis

import (
	"math"
	"math/cmplx"
	"slices"
)

const (
	fftSize  = 2048
	hopSize  = 512
	numBands = 32
	minFreq  = 40.0
	maxFreq  = 16000.0
)

// Frame is what the music is doing at one moment.
type Frame struct {
	BPM    float64   `json:"bpm"`  // 0 while unknown
	Beat   bool      `json:"beat"` // same as Bass.Hit
	Bass   Group     `json:"bass"`
	Mid    Group     `json:"mid"`
	Treble Group     `json:"treble"`
	Bands  []float64 `json:"bands"` // 0..1 per band, low to high frequency
}

// Group sums up a range of bands.
type Group struct {
	Level float64 `json:"level"` // 0..1, the loudest band
	Hit   bool    `json:"hit"`   // it jumped since the previous frame
}

// Analyzer turns a stream of mono samples into Frames.
type Analyzer struct {
	blockRate float64 // blocks analyzed per second
	window    []float64
	edges     []int // see bandEdges

	pending       []float64
	peakAmplitude float64 // recent maximum, for automatic gain
	prevLevels    []float64
	onsets        []float64 // recent full-range onset strength, for tempo
	blocks        int
	tempos        []float64 // latest estimates, see updateTempo
	bands         []float64

	bass, mid, treble detector
}

// New returns an Analyzer for samples at the given rate in Hz.
func New(sampleRate float64) *Analyzer {
	a := &Analyzer{
		blockRate:  sampleRate / hopSize,
		window:     hannWindow(fftSize),
		edges:      bandEdges(sampleRate),
		prevLevels: make([]float64, numBands),
		bands:      make([]float64, numBands),
		bass:       detector{minGap: 0.25},
		mid:        detector{minGap: 0.1},
		treble:     detector{minGap: 0.1},
	}
	// bandAt returns the first band that starts at or above freq.
	bandAt := func(freq float64) int {
		i, _ := slices.BinarySearch(a.edges, int(math.Ceil(freq*fftSize/sampleRate)))
		return i
	}
	a.bass.end = bandAt(200)
	a.mid.start, a.mid.end = a.bass.end, bandAt(4000)
	a.treble.start, a.treble.end = a.mid.end, numBands
	return a
}

// hannWindow returns n weights that rise smoothly from 0 to 1 and fall back.
// Fading each slice of sound in and out keeps its cut ends from showing up as
// frequencies that are not in the music.
func hannWindow(n int) []float64 {
	w := make([]float64, n)
	for i := range w {
		w[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	return w
}

// bandEdges returns the FFT bin where each band starts, plus the final end.
// Each band is wider than the last by the same ratio, because that is how we
// hear pitch: every octave sounds like an equal step.
func bandEdges(sampleRate float64) []int {
	edges := make([]int, numBands+1)
	bin := 0
	for i := range edges {
		freq := minFreq * math.Pow(maxFreq/minFreq, float64(i)/numBands)
		// low bands are narrower than one bin, so force each to own at least one
		bin = max(bin+1, int(math.Round(freq*fftSize/sampleRate)))
		edges[i] = min(bin, fftSize/2)
	}
	return edges
}

// loudness converts an amplitude to decibels, because we hear ratios: twice the
// signal sounds a bit louder, not twice as loud. An amplitude of 1 gives 1, and
// anything 50 dB or more below that gives 0.
func loudness(amplitude float64) float64 {
	const floor = 50
	decibels := 20 * math.Log10(amplitude+1e-9) // never the log of 0
	return max(0, 1+decibels/floor)
}

// Write analyzes samples, keeping any remainder for the next call.
func (a *Analyzer) Write(samples []float32) {
	for _, s := range samples {
		v := float64(s)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0 // one bad sample would spoil every later frame
		}
		a.pending = append(a.pending, v)
	}
	for len(a.pending) >= fftSize {
		a.analyzeBlock(a.pending[:fftSize])
		a.pending = a.pending[:copy(a.pending, a.pending[hopSize:])]
	}
}

// analyzeBlock updates the levels, hits and tempo from the next fftSize samples.
func (a *Analyzer) analyzeBlock(samples []float64) {
	amplitudes := a.bandAmplitudes(samples)

	// Automatic gain: follow the volume up at once and down over several seconds.
	a.peakAmplitude = max(slices.Max(amplitudes), a.peakAmplitude*math.Exp(-1/(8*a.blockRate)))
	gain := 1 / max(a.peakAmplitude, 1e-4)

	// A beat is not a loud moment but a sudden one, so measure what got louder.
	rises := make([]float64, numBands)
	totalRise := 0.0
	for b, amplitude := range amplitudes {
		level := loudness(amplitude * gain)
		rises[b] = max(0, level-a.prevLevels[b])
		totalRise += rises[b]
		a.prevLevels[b] = level
		// bars jump up and fall smoothly
		a.bands[b] = max(level, a.bands[b]-2.5/a.blockRate)
	}

	a.blocks++
	a.onsets = keep(append(a.onsets, totalRise), int(8*a.blockRate))
	for _, d := range []*detector{&a.bass, &a.mid, &a.treble} {
		d.detectHit(rises, a.blockRate)
	}
	if a.blocks%int(a.blockRate/2) == 0 {
		a.updateTempo()
	}
}

// bandAmplitudes returns the strongest frequency in each band, where a full
// scale tone is about 1.
func (a *Analyzer) bandAmplitudes(samples []float64) []float64 {
	spectrum := make([]complex128, fftSize)
	for i, s := range samples {
		spectrum[i] = complex(s*a.window[i], 0)
	}
	fft(spectrum)

	amplitudes := make([]float64, numBands)
	for b := range amplitudes {
		for _, bin := range spectrum[a.edges[b]:a.edges[b+1]] {
			amplitudes[b] = max(amplitudes[b], cmplx.Abs(bin)/(fftSize/4))
		}
	}
	return amplitudes
}

// updateTempo takes the median of recent estimates, so one bad guess is ignored.
func (a *Analyzer) updateTempo() {
	tempo := estimateTempo(a.onsets, a.blockRate)
	if tempo == 0 {
		a.tempos = nil
		return
	}
	a.tempos = keep(append(a.tempos, tempo), 7)
}

// Settled reports whether recent tempo estimates agree with each other.
func (a *Analyzer) Settled() bool {
	return len(a.tempos) >= 4 && slices.Max(a.tempos)-slices.Min(a.tempos) < 2
}

// Frame returns the current state. Each hit is reported once.
func (a *Analyzer) Frame() Frame {
	f := Frame{Bands: make([]float64, numBands)}
	for i, level := range a.bands {
		f.Bands[i] = math.Round(level*100) / 100
	}
	f.Bass = a.bass.group(f.Bands)
	f.Mid = a.mid.group(f.Bands)
	f.Treble = a.treble.group(f.Bands)
	f.Beat = f.Bass.Hit
	if n := len(a.tempos); n > 0 {
		sorted := slices.Sorted(slices.Values(a.tempos))
		f.BPM = math.Round(sorted[n/2]*10) / 10
	}
	return f
}

// keep drops the oldest values so that at most n remain.
func keep(s []float64, n int) []float64 {
	if len(s) > n {
		s = s[:copy(s, s[len(s)-n:])]
	}
	return s
}
