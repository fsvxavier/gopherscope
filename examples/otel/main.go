// File main.go is the OpenTelemetry example (ADR-0016, RFC-0014 §4.1, RFC-0016 §4.1): it runs one CPU session of GopherScope with the observer
// of the otelscope module, under a request span, and sends the spans, the metrics and the log records to the standard output, or with -otlp
// to an OTLP/HTTP endpoint (RFC-0017 §5 R8), with the exporters of the OpenTelemetry SDK. The SDK is a dependency of this example and not
// of the module (ADR-0016).

// Command otel runs one CPU session of GopherScope on a busy loop planted in this package, with the OpenTelemetry observer, and prints the
// findings. The telemetry of the session goes to the standard output as JSON, or to the endpoint of -otlp. With -record it writes
// output/report.json and sends no telemetry (RFC-0016 §5 R5).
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

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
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
	return runScenario(lang, "", w)
}

// scenarioWindow is the length of the session and shutdownTimeout the wait of the shutdown for the last batch. They are variables only so
// that the tests of an endpoint that does not answer can shorten them; the example runs two seconds and waits five.
var (
	scenarioWindow  = 2 * time.Second
	shutdownTimeout = 5 * time.Second
)

// runScenario is scenario with the OTLP endpoint of -otlp: when endpoint is not empty the telemetry goes to it, and w gets none of it. The
// report is returned even when an export fails, with the error of the export: the caller prints the findings and then reports the error.
func runScenario(lang, endpoint string, w io.Writer) (*report.Report, error) {
	tel, err := newTelemetry(endpoint, w)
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
	r, runErr := s.Run(context.Background(), collector.Recipe{Name: "otel", Window: scenarioWindow, Kinds: []report.Kind{report.KindCPU}})
	cancel()
	span.End()
	// The deadline keeps an endpoint that does not answer from holding the exit: the last batch is lost, and the error says so.
	sctx, stop := context.WithTimeout(context.Background(), shutdownTimeout)
	defer stop()
	return r, errors.Join(runErr, tel.shutdown(sctx))
}

// checkFlags rejects -demo with -record: the demonstration writes its telemetry, and -record writes none (RFC-0017 §5 R9, item 4).
func checkFlags(demo bool, record string) error {
	if demo && record != "" {
		return errors.New("-demo cannot be combined with -record: -demo writes its telemetry, -record writes none")
	}
	return nil
}

func main() {
	record := flag.String("record", "", "write report.json into this directory and exit; the telemetry is not written")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	otlp := flag.String("otlp", "", "send the telemetry by OTLP/HTTP without TLS to this host:port, for example 127.0.0.1:4318, instead of the standard output; -record ignores it")
	demo := flag.Bool("demo", false, "run the demonstration: one session per recipe, with loads that produce the 22 codes of the catalogue (RFC-0017 §5 R9); not with -record")
	flag.Parse()
	if err := checkFlags(*demo, *record); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	endpoint := *otlp
	var w io.Writer = os.Stdout
	if *record != "" {
		w, endpoint = io.Discard, ""
	}
	if *demo {
		reports, err := runDemo(*lang, endpoint, w, nil)
		for _, r := range reports {
			for _, f := range r.Findings {
				fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
			}
		}
		if err != nil {
			// As in the standard run: the findings come first, and the export error still makes the run fail.
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	r, err := runScenario(*lang, endpoint, w)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if r == nil || *record != "" {
			os.Exit(1)
		}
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
	if err != nil {
		// The findings are printed first; the export error still makes the run fail (owner decision on PR 91, B1).
		os.Exit(1)
	}
}
