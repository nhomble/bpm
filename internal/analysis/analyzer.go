// Package analysis finds tempo, hits and frequency levels in a stream of mono samples.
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

	bandFallPerSecond = 2.5
)

// Frame is what the music is doing at one moment.
type Frame struct {
	BPM    float64   `json:"bpm"` // 0 while unknown
	Beat   bool      `json:"beat"`
	Bass   Group     `json:"bass"`
	Mid    Group     `json:"mid"`
	Treble Group     `json:"treble"`
	Bands  []float64 `json:"bands"` // 0..1 per band, low to high frequency
}

type Group struct {
	Level float64 `json:"level"` // 0..1
	Hit   bool    `json:"hit"`
}

type Analyzer struct {
	blocksPerSecond float64
	window          []float64
	edges           []int

	pending       []float64
	peakAmplitude float64
	prevLevels    []float64
	totalRises    []float64
	blocks        int
	tempos        []float64
	bands         []float64

	bass, mid, treble detector
}

func New(sampleRate float64) *Analyzer {
	a := &Analyzer{
		blocksPerSecond: sampleRate / hopSize,
		window:          hannWindow(fftSize),
		edges:           bandEdges(sampleRate),
		prevLevels:      make([]float64, numBands),
		bands:           make([]float64, numBands),
		bass:            detector{minGapSeconds: 0.25},
		mid:             detector{minGapSeconds: 0.1},
		treble:          detector{minGapSeconds: 0.1},
	}
	firstBandFrom := func(freq float64) int {
		i, _ := slices.BinarySearch(a.edges, int(math.Ceil(freq*fftSize/sampleRate)))
		return i
	}
	a.bass.end = firstBandFrom(200)
	a.mid.start, a.mid.end = a.bass.end, firstBandFrom(4000)
	a.treble.start, a.treble.end = a.mid.end, numBands
	return a
}

// hannWindow fades each block in and out, because its cut ends would show up as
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
// signal sounds a bit louder, not twice as loud.
func loudness(amplitude float64) float64 {
	const audibleRange = 50                     // decibels
	decibels := 20 * math.Log10(amplitude+1e-9) // never the log of 0
	return max(0, 1+decibels/audibleRange)
}

// Update takes the samples that follow the previous call's. Hits last until the
// next Update.
func (a *Analyzer) Update(samples []float32) {
	a.bass.hit, a.mid.hit, a.treble.hit = false, false, false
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

func (a *Analyzer) analyzeBlock(samples []float64) {
	amplitudes := a.bandAmplitudes(samples)

	// Automatic gain, so quiet and loud playback measure the same.
	a.peakAmplitude = max(slices.Max(amplitudes), a.peakAmplitude*math.Exp(-1/(8*a.blocksPerSecond)))
	gain := 1 / max(a.peakAmplitude, 1e-4)

	// A beat is not a loud moment but a sudden one, so measure what got louder.
	rises := make([]float64, numBands)
	totalRise := 0.0
	for b, amplitude := range amplitudes {
		level := loudness(amplitude * gain)
		rises[b] = max(0, level-a.prevLevels[b])
		totalRise += rises[b]
		a.prevLevels[b] = level
		a.bands[b] = max(level, a.bands[b]-bandFallPerSecond/a.blocksPerSecond)
	}

	a.blocks++
	a.totalRises = keepLast(append(a.totalRises, totalRise), int(8*a.blocksPerSecond))
	for _, d := range []*detector{&a.bass, &a.mid, &a.treble} {
		d.detectHit(rises, a.blocksPerSecond)
	}
	if a.blocks%int(a.blocksPerSecond/2) == 0 {
		a.updateTempo()
	}
}

func (a *Analyzer) bandAmplitudes(samples []float64) []float64 {
	spectrum := make([]complex128, fftSize)
	for i, s := range samples {
		spectrum[i] = complex(s*a.window[i], 0)
	}
	fft(spectrum)

	amplitudes := make([]float64, numBands)
	for b := range amplitudes {
		amplitudes[b] = maxAmplitude(spectrum[a.edges[b]:a.edges[b+1]])
	}
	return amplitudes
}

func maxAmplitude(bins []complex128) float64 {
	const fullScale = fftSize / 4 // what the loudest possible tone measures after the window
	longest := 0.0
	for _, bin := range bins {
		longest = max(longest, cmplx.Abs(bin))
	}
	return longest / fullScale
}

func (a *Analyzer) updateTempo() {
	tempo := estimateTempo(a.totalRises, a.blocksPerSecond)
	if tempo == 0 {
		a.tempos = nil
		return
	}
	a.tempos = keepLast(append(a.tempos, tempo), 7)
}

func (a *Analyzer) Settled() bool {
	return len(a.tempos) >= 4 && slices.Max(a.tempos)-slices.Min(a.tempos) < 2
}

func (a *Analyzer) Frame() Frame {
	f := Frame{Bands: make([]float64, numBands)}
	for i, level := range a.bands {
		f.Bands[i] = math.Round(level*100) / 100
	}
	f.Bass = a.bass.group(f.Bands)
	f.Mid = a.mid.group(f.Bands)
	f.Treble = a.treble.group(f.Bands)
	f.Beat = f.Bass.Hit
	if len(a.tempos) > 0 {
		f.BPM = math.Round(median(a.tempos)*10) / 10
	}
	return f
}

func keepLast(s []float64, n int) []float64 {
	if len(s) > n {
		s = s[:copy(s, s[len(s)-n:])]
	}
	return s
}

func median(s []float64) float64 {
	sorted := slices.Sorted(slices.Values(s))
	return sorted[len(sorted)/2]
}
