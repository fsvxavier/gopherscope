// File histogram.go holds the histogram of durations that Summary keeps for the wait between runnable and running (RFC-0008 §4.1).

package tracex

import (
	"math"
	"sort"
	"time"
)

// histBounds are the upper bounds of the buckets: decades from 1 µs to 10 s. They fix the resolution of the quantiles, not a
// threshold of any detector, so they are not declared (ADR-0013 covers the limits only).
var histBounds = []time.Duration{
	time.Microsecond, 10 * time.Microsecond, 100 * time.Microsecond,
	time.Millisecond, 10 * time.Millisecond, 100 * time.Millisecond,
	time.Second, 10 * time.Second,
}

// Histogram counts durations in buckets. Counts[i] holds the durations up to Buckets[i] and above Buckets[i-1]; the last count
// holds the durations above the last bound. N is the number of samples, Total their sum and Max the largest of them.
type Histogram struct {
	Buckets []time.Duration
	Counts  []int64
	Max     time.Duration
	Total   time.Duration
	N       int64
}

// Quantile returns the upper bound of the bucket in which the cumulative count reaches q*N, with q clamped to [0, 1], and never more
// than Max: a bound above the largest sample is the bucket's, not the trace's (BE-F5-013 §10.1). A quantile that falls in the
// overflow bucket returns Max. An empty histogram returns 0. Example: with 50 samples up to 1 ms and 49 up to 10 ms, Quantile(0.5)
// is 1 ms, because the first bucket already holds 50 of the 100 samples; one sample of 1.0017 s gives Quantile(0.99) 1.0017 s.
func (h Histogram) Quantile(q float64) time.Duration {
	if h.N == 0 {
		return 0
	}
	q = min(max(q, 0), 1)
	target := max(int64(math.Ceil(q*float64(h.N))), 1)
	var cum int64
	for i, c := range h.Counts {
		cum += c
		if cum >= target {
			if i < len(h.Buckets) {
				return min(h.Buckets[i], h.Max)
			}
			return h.Max
		}
	}
	return h.Max
}

// add records one duration d in its bucket, and updates the count, the sum and the maximum.
func (h *Histogram) add(d time.Duration) {
	if h.Counts == nil {
		h.Buckets = append([]time.Duration(nil), histBounds...)
		h.Counts = make([]int64, len(histBounds)+1)
	}
	i := sort.Search(len(h.Buckets), func(i int) bool { return d <= h.Buckets[i] })
	h.Counts[i]++
	h.N++
	h.Total += d
	if d > h.Max {
		h.Max = d
	}
}
