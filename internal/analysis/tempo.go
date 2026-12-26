package analysis

import "math"

const (
	minBPM = 70.0
	maxBPM = 180.0
)

// estimateTempo returns 0 if the onsets have no steady beat.
func estimateTempo(onsets []float64, onsetsPerSecond float64) float64 {
	onsetsPerMinute := 60 * onsetsPerSecond
	mean, dev := stats(onsets)
	if float64(len(onsets)) < 4*onsetsPerSecond || dev < 1e-3 {
		return 0
	}
	signal := standardize(onsets, mean, dev)
	period := beatPeriod(signal, onsetsPerMinute)
	if period == 0 {
		return 0
	}
	return onsetsPerMinute / refinePeriod(signal, period)
}

// beatPeriod returns how many onsets apart the beats are, or 0 if nothing repeats.
func beatPeriod(signal []float64, onsetsPerMinute float64) int {
	best, bestScore := 0, 0.3 // speech and noise score below this
	for lag := int(onsetsPerMinute / maxBPM); lag <= int(onsetsPerMinute/minBPM)+1; lag++ {
		score := autocorrelation(signal, lag) + 0.5*autocorrelation(signal, 2*lag)
		score *= tempoPreference(onsetsPerMinute / float64(lag))
		if score > bestScore {
			best, bestScore = lag, score
		}
	}
	return best
}

// tempoPreference breaks ties, because half and double the tempo match nearly as
// well as the tempo itself.
func tempoPreference(bpm float64) float64 {
	const typicalBPM = 120
	octaves := math.Log2(bpm / typicalBPM)
	return math.Exp(-0.5 * octaves * octaves)
}

// refinePeriod finds the fraction of an onset, because whole ones are about 3 BPM
// apart. Measuring across 2 and then 4 beats divides the error, and a parabola
// through the peak refines it.
func refinePeriod(signal []float64, wholePeriod int) float64 {
	period := float64(wholePeriod)
	for _, beats := range []float64{1, 2, 4} {
		center := int(math.Round(period * beats))
		peak := center
		for lag := center - 2; lag <= center+2; lag++ {
			if autocorrelation(signal, lag) > autocorrelation(signal, peak) {
				peak = lag
			}
		}
		l, m, r := autocorrelation(signal, peak-1), autocorrelation(signal, peak), autocorrelation(signal, peak+1)
		offset := 0.0
		if curve := l - 2*m + r; curve < 0 {
			offset = max(-0.5, min(0.5, 0.5*(l-r)/curve))
		}
		period = (float64(peak) + offset) / beats
	}
	return period
}

// autocorrelation compares each value with the one lag places earlier. Near 1
// means the signal repeats every lag places, and near 0 means it does not.
func autocorrelation(signal []float64, lag int) float64 {
	sum := 0.0
	for i := lag; i < len(signal); i++ {
		sum += signal[i] * signal[i-lag]
	}
	return sum / float64(len(signal)-lag)
}

// standardize centers a signal on 0 and evens out its size, so that quiet and loud
// signals of the same shape become equal.
func standardize(s []float64, mean, dev float64) []float64 {
	out := make([]float64, len(s))
	for i, v := range s {
		out[i] = (v - mean) / dev
	}
	return out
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
