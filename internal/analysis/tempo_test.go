package analysis

import (
	"math"
	"testing"
)

func TestAutocorrelation(t *testing.T) {
	everyFourth := []float64{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}
	mean, dev := stats(everyFourth)
	signal := standardize(everyFourth, mean, dev)
	for lag, want := range map[int]float64{0: 1, 3: -0.41, 4: 1, 8: 1} {
		if got := autocorrelation(signal, lag); math.Abs(got-want) > 0.01 {
			t.Errorf("lag %d: got %.2f, want %.2f", lag, got, want)
		}
	}
}

func TestEstimateTempo(t *testing.T) {
	const onsetsPerSecond = 86
	onsets := make([]float64, 8*onsetsPerSecond)
	for i := 0; i < len(onsets); i += 43 {
		onsets[i] = 1
	}
	if got := estimateTempo(onsets, onsetsPerSecond); math.Abs(got-120) > 0.1 {
		t.Errorf("a spike every 43 onsets: got %v, want 120", got)
	}
	if got := estimateTempo(make([]float64, len(onsets)), onsetsPerSecond); got != 0 {
		t.Errorf("silence: got %v, want 0", got)
	}
}
