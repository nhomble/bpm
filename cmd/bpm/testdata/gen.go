//go:build ignore

// Gen writes the golden WAV files: go run cmd/bpm/testdata/gen.go
//
// Every sound is synthesized, so the files are free to share.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
)

const (
	rate    = 22050
	seconds = 12
)

// An instrument is the sound t seconds after it is struck.
type instrument func(rng *rand.Rand, t float64) float64

func kick(_ *rand.Rand, t float64) float64 {
	return math.Sin(2*math.Pi*55*t) * math.Exp(-t*18)
}
func snare(rng *rand.Rand, t float64) float64 {
	return 0.7 * (rng.Float64()*2 - 1) * math.Exp(-t*25)
}
func hat(rng *rand.Rand, t float64) float64 {
	return 0.2 * (rng.Float64()*2 - 1) * math.Exp(-t*80)
}
func pluck(_ *rand.Rand, t float64) float64 {
	return 0.6 * math.Sin(2*math.Pi*330*t) * math.Exp(-t*8)
}

type hit struct {
	beat  float64 // position in the bar
	sound instrument
}

type rhythm struct {
	name  string
	beats float64 // per bar
	hits  []hit
}

var eighths = []hit{{0, hat}, {0.5, hat}, {1, hat}, {1.5, hat}, {2, hat}, {2.5, hat}, {3, hat}, {3.5, hat}}

var (
	house      = rhythm{"house", 4, append([]hit{{0, kick}, {1, kick}, {2, kick}, {3, kick}}, eighths...)}
	rock       = rhythm{"rock", 4, append([]hit{{0, kick}, {1, snare}, {2, kick}, {3, snare}}, eighths...)}
	syncopated = rhythm{"syncopated", 4, append([]hit{{0, kick}, {1, snare}, {1.75, kick}, {2.5, kick}, {3, snare}}, eighths...)}
	breakbeat  = rhythm{"breakbeat", 4, append([]hit{{0, kick}, {0.5, kick}, {1, snare}, {2.5, kick}, {3, snare}}, eighths...)}
	waltz      = rhythm{"waltz", 3, []hit{{0, kick}, {1, snare}, {2, snare}}}
	plucks     = rhythm{"plucks", 4, []hit{{0, pluck}, {1, pluck}, {2, pluck}, {3, pluck}}}
)

func main() {
	for _, song := range []struct {
		rhythm
		bpm float64
	}{
		{house, 128}, {house, 150},
		{rock, 90}, {rock, 120},
		{syncopated, 100},
		{breakbeat, 90}, {breakbeat, 174},
		{waltz, 140},
		{plucks, 110},
	} {
		rng := rand.New(rand.NewSource(1))
		out := make([]float64, rate*seconds)
		beat := 60 / song.bpm
		for bar := 0.0; bar*song.beats*beat < seconds; bar++ {
			for _, h := range song.hits {
				// nobody plays exactly in time
				strike(out, rng, (bar*song.beats+h.beat)*beat+rng.NormFloat64()*0.004, h.sound)
			}
		}
		save(fmt.Sprintf("%s-%v.wav", song.name, song.bpm), rng, out)
	}

	rng := rand.New(rand.NewSource(1))
	out := make([]float64, rate*seconds)
	for at := 0.0; at < seconds; at += 0.15 + rng.Float64()*0.6 {
		strike(out, rng, at, snare)
	}
	save("irregular.wav", rng, out)
	save("noise.wav", rng, make([]float64, rate*seconds))
}

func strike(out []float64, rng *rand.Rand, at float64, sound instrument) {
	start := int(at * rate)
	for i := range rate / 4 {
		if n := start + i; n >= 0 && n < len(out) {
			out[n] += sound(rng, float64(i)/rate)
		}
	}
}

// save adds a little noise and writes 16 bit mono.
func save(name string, rng *rand.Rand, song []float64) {
	pcm := make([]int16, len(song))
	for i, v := range song {
		pcm[i] = int16(32767 * 0.4 * (v + 0.02*(rng.Float64()*2-1)))
	}
	size := uint32(2 * len(pcm))
	var b bytes.Buffer
	for _, v := range []any{
		[]byte("RIFF"), 36 + size, []byte("WAVEfmt "), uint32(16), uint16(1), uint16(1),
		uint32(rate), uint32(2 * rate), uint16(2), uint16(16), []byte("data"), size, pcm,
	} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	_, self, _, _ := runtime.Caller(0)
	if err := os.WriteFile(filepath.Join(filepath.Dir(self), name), b.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
