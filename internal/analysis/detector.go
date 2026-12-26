package analysis

import "slices"

// detector spots sudden jumps in loudness within bands start to end.
type detector struct {
	start, end int
	minGap     float64 // seconds between hits

	rises []float64 // the last 2 seconds
	since int       // blocks since the last hit
	hit   bool
}

// detectHit takes how much each band rose in the latest block. It looks one block
// back so it can tell a peak from a rising edge.
func (d *detector) detectHit(rises []float64, blockRate float64) {
	sum := 0.0
	for _, r := range rises[d.start:d.end] {
		sum += r
	}
	d.rises = keep(append(d.rises, sum), int(2*blockRate))
	d.since++

	n := len(d.rises)
	if n < int(blockRate/2) || float64(d.since) <= d.minGap*blockRate {
		return
	}
	mean, dev := stats(d.rises)
	// A loud sound leaks faintly into other groups, so a hit must also lift the
	// average band by a minimum.
	floor := 0.025 * float64(d.end-d.start)
	v := d.rises[n-2]
	if v > d.rises[n-3] && v >= d.rises[n-1] && v > mean+1.5*dev && v > floor {
		d.hit = true
		d.since = 0
	}
}

// group reports the current state and clears the hit.
func (d *detector) group(bands []float64) Group {
	g := Group{Level: slices.Max(bands[d.start:d.end]), Hit: d.hit}
	d.hit = false
	return g
}
