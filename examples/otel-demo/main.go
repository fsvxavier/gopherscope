// File main.go is the demonstration of GopherScope with OpenTelemetry (RFC-0017 §5 R9, §10.1): it runs one session per recipe, in sequence,
// with loads that produce the 22 codes of the catalogue, and sends the spans, the metrics and the log records of each session to the
// standard output, or with -otlp to an OTLP/HTTP endpoint (RFC-0017 §5 R8), with the exporters of the OpenTelemetry SDK, as examples/otel
// does. The telemetry code is copied from examples/otel, because an example is a module of its own (RFC-0016 §3).

// Command otel-demo runs the sessions of the demonstration and prints the findings of each one. With -record it runs only the session
// recordSession, sends no telemetry and writes output/report.json (RFC-0016 §5 R5).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutlog"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// telemetry holds the three SDK providers of the example, each one with a standard exporter that writes to the same writer.
type telemetry struct {
	tp *sdktrace.TracerProvider
	mp *sdkmetric.MeterProvider
	lp *sdklog.LoggerProvider
}

// exportTimeout bounds each OTLP export, and the exporters do not retry: the spans and the log records are exported when they end, inside the
// session, so an endpoint that does not answer must cost half a second per export and not the minute of the default retry of the exporters.
const exportTimeout = 500 * time.Millisecond

// exporters returns the exporters of the three signals: OTLP/HTTP without TLS to endpoint when it is not empty (RFC-0017 §5 R8), and the
// standard ones, which write to w, otherwise.
func exporters(endpoint string, w io.Writer) (sdktrace.SpanExporter, sdkmetric.Exporter, sdklog.Exporter, error) {
	if endpoint != "" {
		ctx := context.Background()
		te, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpoint(endpoint), otlptracehttp.WithInsecure(),
			otlptracehttp.WithTimeout(exportTimeout), otlptracehttp.WithRetry(otlptracehttp.RetryConfig{}))
		if err != nil {
			return nil, nil, nil, err
		}
		me, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpoint(endpoint), otlpmetrichttp.WithInsecure(),
			otlpmetrichttp.WithTimeout(exportTimeout), otlpmetrichttp.WithRetry(otlpmetrichttp.RetryConfig{}))
		if err != nil {
			return nil, nil, nil, err
		}
		le, err := otlploghttp.New(ctx, otlploghttp.WithEndpoint(endpoint), otlploghttp.WithInsecure(),
			otlploghttp.WithTimeout(exportTimeout), otlploghttp.WithRetry(otlploghttp.RetryConfig{}))
		if err != nil {
			return nil, nil, nil, err
		}
		return te, me, le, nil
	}
	te, err := stdouttrace.New(stdouttrace.WithWriter(w))
	if err != nil {
		return nil, nil, nil, err
	}
	me, err := stdoutmetric.New(stdoutmetric.WithWriter(w))
	if err != nil {
		return nil, nil, nil, err
	}
	le, err := stdoutlog.New(stdoutlog.WithWriter(w))
	if err != nil {
		return nil, nil, nil, err
	}
	return te, me, le, nil
}

// newTelemetry builds the providers over the exporters of endpoint or w. The metric reader exports only when the providers shut down, so
// the example writes one batch of metrics at the end.
func newTelemetry(endpoint string, w io.Writer) (*telemetry, error) {
	te, me, le, err := exporters(endpoint, w)
	if err != nil {
		return nil, err
	}
	// service.name: without it the SDK sends unknown_service:<binary>, and the job label of the dashboards is that value (RFC-0017 §10.1).
	res := resource.NewSchemaless(attribute.String("service.name", "otel-demo"))
	return &telemetry{
		tp: sdktrace.NewTracerProvider(sdktrace.WithSyncer(te), sdktrace.WithResource(res)),
		mp: sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me, sdkmetric.WithInterval(time.Hour)))),
		lp: sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewSimpleProcessor(le))),
	}, nil
}

// shutdown shuts the three providers down, which flushes what the exporters hold, and joins their errors.
func (t *telemetry) shutdown(ctx context.Context) error {
	return errors.Join(t.tp.Shutdown(ctx), t.mp.Shutdown(ctx), t.lp.Shutdown(ctx))
}

// shutdownTimeout is the wait of the shutdown of each session for the last batch of its telemetry.
const shutdownTimeout = 5 * time.Second

// recordSession is the session that -record runs and writes: one recorded report is the layout of an example (RFC-0016 §3), and the
// sessions are eleven, so the 22 codes are proved by TestDemoCodes and not by the recorded file (RFC-0017 §10.1).
const recordSession = "cpu-hot"

// recordReport runs the session recordSession without telemetry and returns its report.
func recordReport(lang string) (*report.Report, error) {
	for _, sess := range demoSessions() {
		if sess.name == recordSession {
			return runDemoSession(sess, lang, "", io.Discard)
		}
	}
	return nil, fmt.Errorf("no session %q", recordSession)
}

func main() {
	record := flag.String("record", "", "run the session "+recordSession+" only, write report.json into this directory and exit; the telemetry is not written")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	otlp := flag.String("otlp", "", "send the telemetry by OTLP/HTTP without TLS to this host:port, for example 127.0.0.1:4318, instead of the standard output; -record ignores it")
	flag.Parse()
	if *record != "" {
		r, err := recordReport(*lang)
		if err == nil {
			err = exampletest.Record(*record, r)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	reports, err := runDemo(*lang, *otlp, os.Stdout, nil)
	for _, r := range reports {
		for _, f := range r.Findings {
			fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
		}
	}
	if err != nil {
		// The findings come first, and the export error still makes the run fail, as in examples/otel (BE-F5-004).
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
