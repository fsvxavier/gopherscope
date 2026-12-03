// File trigger_metrics.go reads the runtime metrics of the automatic trigger (RFC-0012 §5 R8): the names it uses, their values in a
// MetricsSnapshot, and the check that each name exists in the Go version in use (RFC-0012 §10.1, PRJ-12 §2 V13).

package gopherscope

import (
	"runtime/metrics"
	"sync"
)

// metricNames are the runtime/metrics names that readMetrics reads, in the order of its samples. They were checked with metrics.All in
// Go 1.26.0 and 1.27.4 (RFC-0012 §10.1).
var metricNames = []string{
	"/memory/classes/heap/objects:bytes", // HeapInuseBytes
	"/sched/goroutines:goroutines",       // Goroutines
	"/cpu/classes/gc/total:cpu-seconds",  // GCCPUFraction: the part spent in the GC
	"/cpu/classes/total:cpu-seconds",     // GCCPUFraction: the whole
}

// sampleMu guards samples. The samples are built once, from metricNames, so a read allocates nothing; the index of each sample is the index
// of its name.
var (
	sampleMu sync.Mutex
	samples  = newSamples(metricNames)
)

// readMetrics reads the metrics of the samples into a snapshot, without its Time and History. A metric that this Go version lacks, or that
// has another kind, reads as zero.
func readMetrics() MetricsSnapshot {
	sampleMu.Lock()
	defer sampleMu.Unlock()
	metrics.Read(samples)
	var gcFrac float64
	if total := sampleFloat(samples[3].Value); total > 0 {
		gcFrac = sampleFloat(samples[2].Value) / total
	}
	return MetricsSnapshot{
		HeapInuseBytes: sampleUint(samples[0].Value),
		Goroutines:     int(sampleUint(samples[1].Value)),
		GCCPUFraction:  gcFrac,
	}
}

// newSamples returns one sample for each name, with the name set and no value yet.
func newSamples(names []string) []metrics.Sample {
	out := make([]metrics.Sample, len(names))
	for i, name := range names {
		out[i].Name = name
	}
	return out
}

// sampleUint returns the value of v when it is a uint64, and zero otherwise.
func sampleUint(v metrics.Value) uint64 {
	if v.Kind() != metrics.KindUint64 {
		return 0
	}
	return v.Uint64()
}

// sampleFloat returns the value of v when it is a float64, and zero otherwise.
func sampleFloat(v metrics.Value) float64 {
	if v.Kind() != metrics.KindFloat64 {
		return 0
	}
	return v.Float64()
}

// missingMetrics returns the names among names that metrics.All does not list in this Go version.
func missingMetrics(names []string) []string {
	have := map[string]bool{}
	for _, d := range metrics.All() {
		have[d.Name] = true
	}
	var out []string
	for _, name := range names {
		if !have[name] {
			out = append(out, name)
		}
	}
	return out
}
