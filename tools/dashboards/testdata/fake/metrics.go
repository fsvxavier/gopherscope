package otelscope

// Only the instrument of the fixture is created: the names must come from this file.
func newMetrics(m metric.Meter) {
	helper(metricBogus)
	_, _ = m.Int64Counter(metricBogus, metric.WithUnit("{bogus}"))
	_, _ = m.Int64Counter("literal", metric.WithUnit("{bogus}"))
	_, _ = m.Foo(metricBogus, metric.WithUnit("{bogus}"))
}
