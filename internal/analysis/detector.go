package analysis

import "slices"

type detector struct {
	start, end    int
	minGapSeconds float64

	rises          []float64
	blocksSinceHit int
	hit            bool
}

// detectHit judges the block before the latest, because a peak only shows once
// the next block is lower.
func (d *detector) detectHit(rises []float64, blocksPerSecond float64) {
	sum := 0.0
	for _, r := range rises[d.start:d.end] {
		sum += r
	}
	d.rises = keepLast(append(d.rises, sum), int(2*blocksPerSecond))
	d.blocksSinceHit++

	n := len(d.rises)
	if n < int(blocksPerSecond/2) || float64(d.blocksSinceHit) <= d.minGapSeconds*blocksPerSecond {
		return
	}
	mean, dev := stats(d.rises)
	// A loud sound leaks faintly into other groups, so a hit must also lift the
	// average band by a minimum.
	floor := 0.025 * float64(d.end-d.start)
	v := d.rises[n-2]
	if v > d.rises[n-3] && v >= d.rises[n-1] && v > mean+1.5*dev && v > floor {
		d.hit = true
		d.blocksSinceHit = 0
	}
}

func (d *detector) group(bands []float64) Group {
	g := Group{Level: slices.Max(bands[d.start:d.end]), Hit: d.hit}
	d.hit = false
	return g
}
