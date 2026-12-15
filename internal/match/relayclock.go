package match

import (
	"math"
	"slices"
	"sort"
	"time"
)

// relayWindow is how far from a tick's time the /sync answers that time it lie, in seconds.
const relayWindow = 60.0

// relayClock is t_relay(n), when Valve's relay had tick n (AGENTS.md, "Three clocks"): n / tps
// plus the median offset of the pairs (/sync's arrival - rcvage, maxtick / tps) within
// relayWindow of it. It's a port of Get-TRelay in test/measure/relay-clock.ps1, which its tests
// hold it to. A least-squares line through every pair was 0.5 s off mid-match, pulled by answers
// up to 3 s late in a match's first two minutes.
type relayClock struct {
	tps float64
	// t is each pair's time, the answer's arrival less its rcvage, in Unix seconds, sorted, and
	// off is each one's t - maxtick / tps, in t's order.
	t, off []float64
	// global is the median of off.
	global float64
}

func unixSeconds(t time.Time) float64 {
	return float64(t.Unix()) + float64(t.Nanosecond())/1e9
}

func fromUnixSeconds(s float64) time.Time {
	whole := math.Floor(s)
	return time.Unix(int64(whole), int64(math.Round((s-whole)*1e9))).UTC()
}

// add adds the pair of an answer of /sync's, which arrived at received. The first answer's tps
// is the match's.
func (c *relayClock) add(received time.Time, maxTick int64, rcvAge, tps float64) {
	if c.tps == 0 {
		c.tps = tps
	}
	t := unixSeconds(received) - rcvAge
	i := sort.Search(len(c.t), func(i int) bool { return c.t[i] > t })
	c.t = slices.Insert(c.t, i, t)
	c.off = slices.Insert(c.off, i, t-float64(maxTick)/c.tps)
	c.global = median(slices.Clone(c.off))
}

// median is the middle of xs, which it sorts, as relay-clock.ps1 takes it:
// $s[[int](($s.Count - 1) / 2)], whose [int] rounds half to even, so of an even count it's the
// upper middle one where half the count is even, and the lower where it's odd.
func median(xs []float64) float64 {
	slices.Sort(xs)
	return xs[int(math.RoundToEven(float64(len(xs)-1)/2))]
}

// windowMedian is the median offset of the pairs within relayWindow of center, which it holds to
// the pairs' span first, or the median of all where none is.
func (c *relayClock) windowMedian(center float64) float64 {
	center = min(max(center, c.t[0]), c.t[len(c.t)-1])
	lo := sort.SearchFloat64s(c.t, center-relayWindow)
	hi := sort.Search(len(c.t), func(i int) bool { return c.t[i] > center+relayWindow })
	if lo >= hi {
		return c.global
	}
	return median(slices.Clone(c.off[lo:hi]))
}

// at is t_relay(n), in Unix seconds, and whether the clock has a pair yet.
func (c *relayClock) at(n float64) (float64, bool) {
	if len(c.t) == 0 {
		return 0, false
	}
	return c.windowMedian(c.global+n/c.tps) + n/c.tps, true
}

// tick is the tick n whose t_relay(n) is t, in Unix seconds, and whether the clock has a pair yet.
func (c *relayClock) tick(t float64) (float64, bool) {
	if len(c.t) == 0 {
		return 0, false
	}
	return (t - c.windowMedian(t)) * c.tps, true
}
