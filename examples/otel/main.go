// File main.go is the OpenTelemetry example (ADR-0016, RFC-0014 §4.1, RFC-0016 §4.1): it runs one CPU session of GopherScope with the observer
// of the otelscope module, under a request span, and sends the spans, the metrics and the log records to the standard output with the
// exporters of the OpenTelemetry SDK. The SDK is a dependency of this example and not of the module (ADR-0016).

// Command otel runs one CPU session of GopherScope on a busy loop planted in this package, with the OpenTelemetry observer, and prints the
// findings. The telemetry of the session goes to the standard output as JSON. With -record it writes output/report.json and sends no
// telemetry (RFC-0016 §5 R5).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"go.opentelemetry.io/otel/exporters/stdout/stdoutlog"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	otelscope "github.com/fsvxavier/gopherscope/integrations/otel"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// telemetry holds the three SDK providers of the example, each one with a standard exporter that writes to the same writer.
type telemetry struct {
	tp *sdktrace.TracerProvider
	mp *sdkmetric.MeterProvider
	lp *sdklog.LoggerProvider
}

// newTelemetry builds the providers. The metric reader exports only when the providers shut down, so the example writes one batch of
// metrics at the end.
func newTelemetry(w io.Writer) (*telemetry, error) {
	te, err := stdouttrace.New(stdouttrace.WithWriter(w))
	if err != nil {
		return nil, err
	}
	me, err := stdoutmetric.New(stdoutmetric.WithWriter(w))
	if err != nil {
		return nil, err
	}
	le, err := stdoutlog.New(stdoutlog.WithWriter(w))
	if err != nil {
		return nil, err
	}
	return &telemetry{
		tp: sdktrace.NewTracerProvider(sdktrace.WithSyncer(te)),
		mp: sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me, sdkmetric.WithInterval(time.Hour)))),
		lp: sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewSimpleProcessor(le))),
	}, nil
}

// shutdown shuts the three providers down, which flushes what the exporters hold, and joins their errors.
func (t *telemetry) shutdown(ctx context.Context) error {
	return errors.Join(t.tp.Shutdown(ctx), t.mp.Shutdown(ctx), t.lp.Shutdown(ctx))
}

// spin is the defect: it keeps one core busy until ctx ends, without waiting.
func spin(ctx context.Context) uint64 {
	var n uint64
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			n = n*6364136223846793005 + 1442695040888963407
		}
	}
	return n
}

// scenario runs one session of two seconds on spin and returns its report. The request span is open while the session runs: the goroutines
// that spin starts inherit its labels, so the samples of the loop carry its trace_id, and the finding lists that trace as an exemplar. The
// telemetry of the session goes to w.
func scenario(lang string, w io.Writer) (*report.Report, error) {
	tel, err := newTelemetry(w)
	if err != nil {
		return nil, err
	}
	s, err := gopherscope.New(
		gopherscope.WithLang(lang),
		gopherscope.WithObserver(otelscope.Observer(
			otelscope.WithTracerProvider(tel.tp), otelscope.WithMeterProvider(tel.mp), otelscope.WithLoggerProvider(tel.lp))),
	)
	if err != nil {
		return nil, err
	}
	ctx, span := otelscope.NewTracerProvider(tel.tp).Tracer("example").Start(context.Background(), "GET /spin")
	ctx, cancel := context.WithCancel(ctx)
	// One spinner per core, as in the library example: cpu.busy_loop needs 0.9 of a core in the samples of spin, summed over the spinners.
	for range runtime.GOMAXPROCS(0) {
		go spin(ctx)
	}
	r, runErr := s.Run(context.Background(), collector.Recipe{Name: "otel", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
	cancel()
	span.End()
	if err := tel.shutdown(context.Background()); err != nil && runErr == nil {
		return nil, err
	}
	return r, runErr
}

func main() {
	record := flag.String("record", "", "write report.json into this directory and exit; the telemetry is not written")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	flag.Parse()
	var w io.Writer = os.Stdout
	if *record != "" {
		w = io.Discard
	}
	r, err := scenario(*lang, w)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *record != "" {
		if err := exampletest.Record(*record, r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	for _, f := range r.Findings {
		fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
	}
}
