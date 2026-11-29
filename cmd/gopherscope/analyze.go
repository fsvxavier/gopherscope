// File analyze.go holds the subcommand analyze: it reads the profile files, classifies each one, runs the analysis of the library
// and writes the report in the format asked (RFC-0013 §4, §5 R1, R2, R5). The CLI does not serve HTTP and does not collect.

package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/exporters/pdf"
	"github.com/fsvxavier/gopherscope/render/csv"
	"github.com/fsvxavier/gopherscope/render/docx"
	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// listFlag is a flag that may repeat, such as --user-pkg.
type listFlag []string

// String returns the values joined by commas, as flag.Value requires.
func (l *listFlag) String() string { return strings.Join(*l, ",") }

// Set appends one value, as flag.Value requires.
func (l *listFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// analyze parses the flags of the subcommand, reads the profiles, runs the analysis and writes the report. It returns the exit code.
func analyze(args []string, stdout, stderr io.Writer) int {
	return analyzeWith(args, stdout, stderr, nil)
}

// analyzeWith is analyze with notes that the caller adds to the report's warnings: collect says that the target did not enable block
// or mutex (RFC-0013 §5 R3). The notes come from the caller, not from the profiles, so the analysis does not see them.
func analyzeWith(args []string, stdout, stderr io.Writer, notes []string) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "json", "formato do relatório: json, html, csv, docx ou pdf")
	out := fs.String("out", "", "arquivo de saída; sem ele, json e csv vão para a saída padrão e os demais para gopherscope-report.<formato>")
	var userPkgs listFlag
	fs.Var(&userPkgs, "user-pkg", "prefixo de import do código do usuário; pode repetir")
	lang := fs.String("lang", "pt-BR", "idioma do texto: pt-BR, en-US ou es-ES")
	thresholds := fs.String("thresholds", "", "arquivo JSON com os limiares pelo nome, como {\"cpu.hot_flat_share\": 0.4}")
	suppress := fs.String("suppress", "", "arquivo JSON com as regras de silenciamento, como [{\"code\":\"mem.alloc_churn\",\"function_prefix\":\"github.com/acme/app/cache.\",\"reason\":\"cache aquecido\"}]")
	failOn := fs.String("fail-on", "", "sai com 3 quando houver problema nesta severidade ou acima: critical, high, medium, low ou info")
	verbose := fs.Bool("verbose", false, "lista cada passo e a sua duração em stderr")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	files := fs.Args()
	if len(files) == 0 {
		say(stderr, "gopherscope analyze: nenhum arquivo de perfil\n")
		return exitUsage
	}
	if !slices.Contains([]string{"json", "html", "csv", "docx", "pdf"}, *format) {
		say(stderr, "gopherscope analyze: formato %q desconhecido\n", *format)
		return exitUsage
	}
	if !slices.Contains(report.Langs(), *lang) {
		say(stderr, "gopherscope analyze: idioma %q desconhecido\n", *lang)
		return exitUsage
	}
	if *failOn != "" && report.Severity(*failOn).Rank() == 0 {
		say(stderr, "gopherscope analyze: severidade %q desconhecida\n", *failOn)
		return exitUsage
	}
	if code := checkOutNotInput(*out, files, stderr); code != exitOK {
		return code
	}
	th := detector.DefaultThresholds()
	if *thresholds != "" {
		loaded, err := loadThresholds(*thresholds)
		if err != nil {
			say(stderr, "gopherscope analyze: %v\n", err)
			return exitUsage
		}
		th = loaded
	}

	var rules []suppressRule
	if *suppress != "" {
		loaded, err := loadSuppressions(*suppress)
		if err != nil {
			say(stderr, "gopherscope analyze: %v\n", err)
			return exitUsage
		}
		rules = loaded
	}

	start := time.Now()
	inputs, code := readInputs(files, stderr)
	step(*verbose, stderr, "leitura", start)
	if code != exitOK {
		return code
	}
	if len(userPkgs) == 0 {
		if p, ok := inferUserPkg(inputs); ok {
			say(stderr, "prefixo de código do usuário inferido: %s\n", p)
			userPkgs = listFlag{p}
		} else {
			say(stderr, "aviso: não foi possível inferir o prefixo de código do usuário; a atribuição usa o quadro mais próximo\n")
		}
	}
	opts := []gopherscope.Option{
		gopherscope.WithInsecureNoAuth(),
		gopherscope.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		gopherscope.WithUserPackages(userPkgs...),
		gopherscope.WithThresholds(th),
		gopherscope.WithExporter(pdf.New()),
	}
	for _, r := range rules {
		opts = append(opts, gopherscope.WithSuppression(r.Code, r.FunctionPrefix, r.Reason))
	}
	sc, err := gopherscope.New(opts...)
	if err != nil {
		say(stderr, "gopherscope analyze: %v\n", err)
		return exitUsage
	}
	start = time.Now()
	rep, err := sc.Analyze(context.Background(), inputs)
	step(*verbose, stderr, "analise", start)
	if err != nil {
		say(stderr, "gopherscope analyze: %v\n", err)
		return exitNoInput
	}
	// The library fixes the trigger of Analyze to manual; the CLI is the caller that runs this analysis, so it says so (RFC-0013 §10.1).
	rep.Session.Trigger = report.TriggerCLI
	// The instance the library fills is the host and pid of the machine that runs the CLI, not of the profiled process: offline it is
	// wrong and it leaks a host name (ADR-0011, PRJ-07 §3).
	rep.Session.Instance = ""
	rep.Warnings = append(rep.Warnings, notes...)
	for _, w := range rep.Warnings {
		say(stderr, "aviso: %s\n", w)
	}

	start = time.Now()
	if err := writeReport(*out, *format, *lang, rep, stdout); err != nil {
		say(stderr, "gopherscope analyze: %v\n", err)
		return exitNoInput
	}
	step(*verbose, stderr, "render", start)
	if *failOn != "" && worst(rep) >= report.Severity(*failOn).Rank() {
		return exitFailOn
	}
	return exitOK
}

// step prints the duration of one step to stderr when verbose is set; stdout never changes.
func step(verbose bool, stderr io.Writer, name string, start time.Time) {
	if verbose {
		say(stderr, "passo %s: %s\n", name, time.Since(start).Round(time.Microsecond))
	}
}

// checkOutNotInput refuses an --out that is one of the input files, so an analysis never overwrites a profile (RFC-0013 §9 T4).
func checkOutNotInput(out string, files []string, stderr io.Writer) int {
	if out == "" {
		return exitOK
	}
	oi, err := os.Stat(out)
	if err != nil {
		return exitOK
	}
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && os.SameFile(oi, fi) {
			say(stderr, "gopherscope analyze: --out %s é um dos arquivos de entrada\n", filepath.Base(out))
			return exitUsage
		}
	}
	return exitOK
}

// readInputs reads and classifies each file. A file that cannot be read or classified is named on stderr and left out, so the
// others are still analysed (RFC-0013 §6). It returns exitNoInput when no file is left.
func readInputs(files []string, stderr io.Writer) ([]analysis.Input, int) {
	var inputs []analysis.Input
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			say(stderr, "%s: %v\n", filepath.Base(path), err)
			continue
		}
		in, err := classify(path, data)
		if err != nil {
			say(stderr, "%s: %v\n", filepath.Base(path), err)
			continue
		}
		inputs = append(inputs, in)
	}
	if len(inputs) == 0 {
		return nil, exitNoInput
	}
	// analysis.Load keeps the first and the last portrait of a kind; the caller is told when more were given.
	count := map[report.Kind]int{}
	for _, in := range inputs {
		count[in.Kind]++
	}
	for _, k := range []report.Kind{report.KindHeap, report.KindCPU} {
		if count[k] > 2 {
			say(stderr, "aviso: %d perfis de %s; usados o mais antigo e o mais novo\n", count[k], k)
		}
	}
	return inputs, exitOK
}

// classify turns the bytes of one file into an analysis.Input. A gzip file is opened first. A text goroutine dump becomes a
// goroutine Input with Text, and an execution trace is recognised by its header. Any other profile is validated by analysis.Load,
// which also gives its kind from the sample types (RFC-0003 §3); the kind is not inferred here because analysis does it.
func classify(path string, data []byte) (analysis.Input, error) {
	name := filepath.Base(path)
	if bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return analysis.Input{}, fmt.Errorf("gzip: %w", err)
		}
		plain, err := io.ReadAll(zr)
		if err != nil {
			return analysis.Input{}, fmt.Errorf("gzip: %w", err)
		}
		data = plain
	}
	switch {
	case bytes.HasPrefix(data, []byte("goroutine ")):
		return analysis.Input{Kind: report.KindGoroutine, Name: name, Text: data}, nil
	case isTrace(data):
		return analysis.Input{Kind: report.KindTrace, Name: name, Data: data}, nil
	}
	b, err := analysis.Load([]analysis.Input{{Name: name, Data: data}}, analysis.Meta{}, analysis.Options{})
	if err != nil {
		return analysis.Input{}, err
	}
	kinds := b.Kinds()
	if len(kinds) == 0 {
		return analysis.Input{}, errors.New("perfil sem tipo reconhecido")
	}
	return analysis.Input{Kind: kinds[0], Name: name, Data: data}, nil
}

// isTrace reports whether data starts with the header of a Go execution trace: "go 1.NN trace" in its first 16 bytes.
func isTrace(data []byte) bool {
	return bytes.HasPrefix(data, []byte("go 1.")) && len(data) >= 16 && bytes.Contains(data[:16], []byte("trace"))
}

// inferUserPkg takes the user prefix from the profiles when the caller gave none: the package of the most frequent frame whose
// import path is not in the standard library (its first element has a dot). It reports false when no such frame exists.
func inferUserPkg(in []analysis.Input) (string, bool) {
	b, err := analysis.Load(in, analysis.Meta{}, analysis.Options{})
	if err != nil {
		return "", false
	}
	count := map[string]int{}
	for _, k := range b.Kinds() {
		v, _ := b.View(k) // Kinds lists only the kinds that have a View
		for _, s := range v.Match(func(analysis.StackSample) bool { return true }) {
			for _, f := range s.Stack {
				pkg := analysis.PackageOf(f.Function)
				if first, _, _ := strings.Cut(pkg, "/"); !strings.Contains(first, ".") {
					continue
				}
				count[pkg]++
			}
		}
	}
	best, bestN := "", 0
	for pkg, n := range count {
		if n > bestN || (n == bestN && pkg < best) {
			best, bestN = pkg, n
		}
	}
	return best, best != ""
}

// loadThresholds reads the JSON object of thresholds by name. A name that is not declared is a usage error, and a value out of its
// domain fails later, in gopherscope.WithThresholds (RFC-0013 §10.1).
func loadThresholds(path string) (detector.Thresholds, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]float64
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	def := detector.DefaultThresholds()
	for name := range raw {
		if _, ok := def[name]; !ok {
			return nil, fmt.Errorf("limiar desconhecido %q", name)
		}
	}
	return detector.Thresholds(raw), nil
}

// suppressRule is one rule of the file of --suppress: the code, the prefix of the function (empty for every function) and the reason.
type suppressRule struct {
	Code           string `json:"code"`
	FunctionPrefix string `json:"function_prefix"`
	Reason         string `json:"reason"`
}

// loadSuppressions reads the rules of --suppress, a JSON array. The rules are checked by gopherscope.New, which refuses an empty code
// or reason, so a file with a bad rule fails there with its message (BE-F4-002, FR-028).
func loadSuppressions(path string) ([]suppressRule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rules []suppressRule
	if err := json.Unmarshal(data, &rules); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return rules, nil
}

// worst returns the rank of the most severe finding of r, or 0 when there is none.
func worst(r *report.Report) int {
	w := 0
	for _, f := range r.Findings {
		w = max(w, f.Severity.Rank())
	}
	return w
}

// writeReport writes r in format. The output is the file of --out; without it, json and csv go to stdout and the other formats go
// to gopherscope-report.<format> in the current directory (RFC-0013 §4).
func writeReport(out, format, lang string, r *report.Report, stdout io.Writer) (err error) {
	path := out
	if path == "" && format != "json" && format != "csv" {
		path = "gopherscope-report." + format
	}
	w := stdout
	if path != "" {
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		// A failed close can mean a report cut short on disk, so it is returned unless the write already failed.
		defer func() {
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}()
		w = f
	}
	ctx := context.Background()
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	case "html":
		return html.Render(w, r, html.Options{Lang: lang})
	case "csv":
		return csv.New().Export(ctx, w, r, report.ExportOptions{Lang: lang})
	case "docx":
		return docx.New().Export(ctx, w, r, report.ExportOptions{Lang: lang})
	case "pdf":
		return pdf.New().Export(ctx, w, r, report.ExportOptions{Lang: lang})
	}
	return fmt.Errorf("formato %q desconhecido", format)
}
