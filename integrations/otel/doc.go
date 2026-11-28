// File doc.go holds the package comment of the OpenTelemetry integration (RFC-0014, ADR-0016). It is a satellite module (ADR-0017 §5), so
// the OpenTelemetry API is a dependency of this module only and not of the library.

// Package otelscope turns the events of a GopherScope session into OpenTelemetry spans, metrics and log records (Observer, RFC-0014
// Parte A), and correlates the CPU and goroutine profiles with the traces through the pprof labels of the spans (NewTracerProvider,
// Parte B). The module uses the OpenTelemetry API only: the SDK and the exporters belong to the application.
package otelscope
