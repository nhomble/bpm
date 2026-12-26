package analysis

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

// song synthesizes a kick on each beat, off-beat hats, a pad and noise.
func song(bpm, rate, seconds, volume float64) []float32 {
	rng := rand.New(rand.NewSource(1))
	out := make([]float32, int(rate*seconds))
	period := 60 / bpm
	for i := range out {
		t := float64(i) / rate
		sinceKick := math.Mod(t, period)
		sinceHat := math.Mod(t+period/2, period)
		v := math.Sin(2*math.Pi*60*sinceKick) * math.Exp(-sinceKick*18)
		v += 0.25 * (rng.Float64()*2 - 1) * math.Exp(-sinceHat*60)
		v += 0.1*math.Sin(2*math.Pi*440*t) + 0.01*(rng.Float64()*2-1)
		out[i] = float32(v * volume)
	}
	return out
}

func TestTempoAndBeats(t *testing.T) {
	for _, rate := range []float64{44100, 48000} {
		for _, bpm := range []float64{80, 97, 120, 128, 140, 160} {
			for _, volume := range []float64{0.5, 0.01} {
				t.Run(fmt.Sprintf("%v/%v/%v", rate, bpm, volume), func(t *testing.T) {
					const seconds = 12
					a, beats := New(rate), 0
					var last Frame
					for samples := range slices.Chunk(song(bpm, rate, seconds, volume), 1470) {
						a.Update(samples)
						last = a.Frame()
						if last.Beat {
							beats++
						}
					}
					if got := last.BPM; math.Abs(got-bpm) > 1 || !a.Settled() {
						t.Errorf("bpm = %v (settled %v), want %v", got, a.Settled(), bpm)
					}
					if want := bpm * seconds / 60; math.Abs(float64(beats)-want) > 3 {
						t.Errorf("beats = %d, want about %.0f", beats, want)
					}
				})
			}
		}
	}
}

func TestToneLandsInItsBand(t *testing.T) {
	const rate = 44100.0
	for _, freq := range []float64{100, 1000, 8000} {
		a := New(rate)
		tone := make([]float32, 8192)
		for i := range tone {
			tone[i] = float32(0.5 * math.Sin(2*math.Pi*freq*float64(i)/rate))
		}
		a.Update(tone)
		loudest := 0
		for b, level := range a.bands {
			if level > a.bands[loudest] {
				loudest = b
			}
		}
		bin := int(math.Round(freq * fftSize / rate))
		if bin < a.edges[loudest] || bin >= a.edges[loudest+1] {
			t.Errorf("%v Hz landed in band %d (bins %d-%d), want bin %d",
				freq, loudest, a.edges[loudest], a.edges[loudest+1], bin)
		}
	}
}

func TestHitsLandInTheirGroup(t *testing.T) {
	const rate, seconds, perSecond = 44100.0, 8, 2
	for _, tt := range []struct {
		name string
		freq float64
	}{{"bass", 60}, {"mid", 1000}, {"treble", 9000}} {
		t.Run(tt.name, func(t *testing.T) {
			a := New(rate)
			hits := map[string]int{}
			samples := make([]float32, rate*seconds)
			for i := range samples {
				at := float64(i) / rate
				since := math.Mod(at, 1.0/perSecond)
				// a soft attack, because a click would hit every group
				envelope := min(1, since/0.01) * math.Exp(-since*18)
				samples[i] = float32(0.5 * envelope * math.Sin(2*math.Pi*tt.freq*at))
			}
			for chunk := range slices.Chunk(samples, 1470) {
				a.Update(chunk)
				f := a.Frame()
				for name, g := range map[string]Group{"bass": f.Bass, "mid": f.Mid, "treble": f.Treble} {
					if g.Hit {
						hits[name]++
					}
				}
			}
			for _, name := range []string{"bass", "mid", "treble"} {
				want := 0
				if name == tt.name {
					want = seconds * perSecond
				}
				if got := hits[name]; got < want-2 || got > want {
					t.Errorf("%s hits = %d, want about %d", name, got, want)
				}
			}
		})
	}
}

func TestIrregularSoundHasNoTempo(t *testing.T) {
	const rate, seconds = 44100.0, 20
	settled := 0
	for seed := range int64(10) {
		rng := rand.New(rand.NewSource(seed))
		samples := make([]float32, rate*seconds)
		for at := 0.0; at < seconds-1; at += 0.15 + rng.Float64()*0.6 {
			for i := range int(0.1 * rate) {
				samples[int(at*rate)+i] = float32((rng.Float64() - 0.5) * math.Exp(-float64(i)/rate*30))
			}
		}
		a := New(rate)
		a.Update(samples)
		if a.Settled() {
			settled++
		}
	}
	if settled > 2 {
		t.Errorf("%d of 10 random rhythms got a tempo", settled)
	}
}

func TestSilenceAfterSong(t *testing.T) {
	a := New(44100)
	a.Update(song(120, 44100, 10, 0.5))
	if !a.Settled() {
		t.Fatal("no tempo during the song")
	}
	a.Update(make([]float32, 44100*12))
	f := a.Frame()
	if f.BPM != 0 || slices.Max(f.Bands) != 0 || a.Settled() {
		t.Errorf("after the song: %+v, settled %v", f, a.Settled())
	}
}

func TestBadSampleIsIgnored(t *testing.T) {
	samples := song(120, 44100, 12, 0.5)
	samples[44100] = float32(math.NaN())
	samples[44200] = float32(math.Inf(1))
	a := New(44100)
	a.Update(samples)
	f := a.Frame()
	if math.Abs(f.BPM-120) > 1 {
		t.Errorf("bpm = %v, want 120", f.BPM)
	}
}

func TestFrameChangesNothing(t *testing.T) {
	a := New(44100)
	hits := 0
	for samples := range slices.Chunk(song(120, 44100, 4, 0.5), 1470) {
		a.Update(samples)
		first, second := a.Frame(), a.Frame()
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("first %+v, then %+v", first, second)
		}
		if first.Beat {
			hits++
		}
	}
	if hits == 0 {
		t.Error("no hits, so this proved nothing")
	}
}

func TestSilence(t *testing.T) {
	a := New(44100)
	a.Update(make([]float32, 44100*6))
	f := a.Frame()
	if f.BPM != 0 || f.Beat || f.Mid.Hit || f.Treble.Hit || slices.Max(f.Bands) != 0 || a.Settled() {
		t.Errorf("silence gave %+v, settled %v", f, a.Settled())
	}
}
