package analysis

import "math"

const (
	minBPM = 70.0
	maxBPM = 180.0
)

// estimateTempo finds the delay at which the onset signal best repeats itself,
// and returns it in beats per minute, or 0 if nothing repeats. rate is the
// number of onset values per second.
func estimateTempo(onsets []float64, rate float64) float64 {
	n := len(onsets)
	mean, dev := stats(onsets)
	if float64(n) < 4*rate || dev < 1e-3 {
		return 0
	}
	// match says how well the signal lines up with itself lag steps ago.
	match := func(lag int) float64 {
		sum := 0.0
		for i := lag; i < n; i++ {
			sum += (onsets[i] - mean) * (onsets[i-lag] - mean)
		}
		return sum / float64(n-lag) / (dev * dev)
	}

	best, bestScore := 0, 0.15 // below this it is not music with a beat
	for lag := int(60 * rate / maxBPM); lag <= int(60*rate/minBPM)+1; lag++ {
		// Half and double tempo match nearly as well; prefer the one nearer 120.
		octaves := math.Log2(60 * rate / float64(lag) / 120)
		score := (match(lag) + 0.5*match(2*lag)) * math.Exp(-0.5*octaves*octaves)
		if score > bestScore {
			best, bestScore = lag, score
		}
	}
	if best == 0 {
		return 0
	}

	// One step of lag is about 3 BPM, too coarse. Measuring across 2 and then 4
	// beats divides the error, and a parabola through the peak refines it.
	period := float64(best)
	for _, beats := range []float64{1, 2, 4} {
		center := int(math.Round(period * beats))
		peak := center
		for lag := center - 2; lag <= center+2; lag++ {
			if match(lag) > match(peak) {
				peak = lag
			}
		}
		l, m, r := match(peak-1), match(peak), match(peak+1)
		offset := 0.0
		if curve := l - 2*m + r; curve < 0 {
			offset = max(-0.5, min(0.5, 0.5*(l-r)/curve))
		}
		period = (float64(peak) + offset) / beats
	}
	return 60 * rate / period
}

func stats(s []float64) (mean, dev float64) {
	for _, v := range s {
		mean += v
	}
	mean /= float64(len(s))
	for _, v := range s {
		dev += (v - mean) * (v - mean)
	}
	return mean, math.Sqrt(dev / float64(len(s)))
}
