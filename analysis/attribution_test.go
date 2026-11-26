// File attribution_test.go tests the origin of the frames, the user frame of each sample, the nearest frame, the paths of the files and the sites of ProfileView (RFC-0003 §5 R2 to R5, §9 T1, T2).

package analysis

import (
	"errors"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// sampleOf builds a cpu sample with the frames given, leaf first, and value v. Each frame is in f.go at line 1,
// and UserFrame is -1 as in newView, so attribute has to set it.
func sampleOf(v int64, fns ...string) StackSample {
	s := StackSample{Values: []int64{v}, UserFrame: -1}
	for _, fn := range fns {
		s.Stack = append(s.Stack, Frame{Function: fn, File: "f.go", Line: 1})
	}
	return s
}

// viewOf builds a ProfileView with one cpu value per sample, the samples given, in the order given.
func viewOf(samples ...StackSample) *ProfileView {
	return &ProfileView{
		kind:    report.KindCPU,
		values:  []ValueType{{Name: "cpu", Unit: "nanoseconds"}},
		index:   map[string]int{"cpu": 0},
		samples: samples,
	}
}

// TestOrigin checks the four rules of RFC-0003 §5 R2 on the table of T1. The rules are applied in order: runtime first,
// user second, stdlib third, dependency last.
func TestOrigin(t *testing.T) {
	o := Options{MainModule: "example.com/app"}
	cases := []struct {
		fn   string
		want report.Origin
	}{
		{"runtime.mallocgc", report.OriginRuntime},
		{"runtime/pprof.StartCPUProfile", report.OriginRuntime},
		{"internal/runtime/maps.x", report.OriginRuntime},
		{"encoding/json.Marshal", report.OriginStdlib},
		{"net/http.(*conn).serve", report.OriginStdlib},
		{"internal/poll.(*FD).Read", report.OriginStdlib},
		{"github.com/x/y.F", report.OriginDependency},
		{"github.com/x/y.(*T).M", report.OriginDependency},
		{"example.com/app/pkg.F", report.OriginUser},
		{"example.com/app/pkg.(*T).M", report.OriginUser},
		{"example.com/app/pkg.F[go.shape.int]", report.OriginUser},
		{"main.main", report.OriginUser},
	}
	for _, c := range cases {
		t.Run(c.fn, func(t *testing.T) {
			if got := originOf(c.fn, o); got != c.want {
				t.Errorf("originOf(%q) = %q, quer %q", c.fn, got, c.want)
			}
		})
	}
	t.Run("github.com/x/y.F com UserPackages", func(t *testing.T) {
		got := originOf("github.com/x/y.F", Options{MainModule: "example.com/app", UserPackages: []string{"github.com/x"}})
		if got != report.OriginUser {
			t.Errorf("quer user, veio %q", got)
		}
	})
	t.Run("prefixo sem fronteira de caminho", func(t *testing.T) {
		if got := originOf("example.com/app2/pkg.F", o); got != report.OriginDependency {
			t.Errorf("quer dependency, veio %q", got)
		}
	})
	t.Run("sem módulo principal", func(t *testing.T) {
		if got := originOf("example.com/app/pkg.F", Options{}); got != report.OriginDependency {
			t.Errorf("quer dependency sem módulo, veio %q", got)
		}
	})
}

// TestOriginExternalTest checks M1: the external test package <pkg>_test has the origin of <pkg>, for a module and for the stdlib.
func TestOriginExternalTest(t *testing.T) {
	o := Options{MainModule: "example.com/gopherscope-examples/leak"}
	cases := []struct {
		fn   string
		want report.Origin
	}{
		{"example.com/gopherscope-examples/leak_test.TestX", report.OriginUser},
		{"example.com/gopherscope-examples/leak.f", report.OriginUser},
		{"example.com/gopherscope-examples/leak2_test.F", report.OriginDependency},
		{"encoding/json_test.X", report.OriginStdlib},
	}
	for _, c := range cases {
		t.Run(c.fn, func(t *testing.T) {
			if got := originOf(c.fn, o); got != c.want {
				t.Errorf("originOf(%q) = %q, quer %q", c.fn, got, c.want)
			}
		})
	}
}

// TestPkgPath checks that the import path is cut before the receiver, the type arguments and the function name.
func TestPkgPath(t *testing.T) {
	cases := map[string]string{
		"main.main":                           "main",
		"main":                                "main",
		"example.com/app/pkg.F":               "example.com/app/pkg",
		"github.com/x/y.(*T).M":               "github.com/x/y",
		"example.com/app/pkg.F[go.shape.int]": "example.com/app/pkg",
		"pkg.(*T[int]).M":                     "pkg",
	}
	for fn, want := range cases {
		if got := pkgPath(fn); got != want {
			t.Errorf("pkgPath(%q) = %q, quer %q", fn, got, want)
		}
	}
}

// TestUserFrame checks T2: the user frame is the first user frame from the leaf, and a dependency between runtime and
// user is skipped.
func TestUserFrame(t *testing.T) {
	o := Options{MainModule: "example.com/app"}
	v := viewOf(
		sampleOf(1, "runtime.mallocgc", "runtime.newobject", "example.com/app/pkg.F", "main.main"),
		sampleOf(1, "runtime.memmove", "github.com/x/y.F", "example.com/app/pkg.G"),
	)
	v.attribute(o)
	if got := v.samples[0].UserFrame; got != 2 {
		t.Errorf("amostra 0: UserFrame = %d, quer 2", got)
	}
	if got := v.samples[1].UserFrame; got != 2 {
		t.Errorf("amostra 1: UserFrame = %d, quer 2 (a dependência é pulada)", got)
	}
	loc, att, ok := v.samples[0].Site()
	if !ok || att != report.AttributionUser || loc.Function != "example.com/app/pkg.F" || loc.Package != "example.com/app/pkg" {
		t.Errorf("Site() = %+v, %q, %v; quer pkg.F com attribution user", loc, att, ok)
	}
}

// TestNearest checks T2 for a stack without a user frame: the nearest frame that is not runtime is the site,
// and a stack of runtime only has no site.
func TestNearest(t *testing.T) {
	o := Options{MainModule: "example.com/app"}
	v := viewOf(
		sampleOf(1, "runtime.gopark", "github.com/x/y.F", "net/http.(*conn).serve"),
		sampleOf(1, "runtime.gopark", "runtime.goexit"),
	)
	v.attribute(o)
	if got := v.samples[0].UserFrame; got != -1 {
		t.Errorf("UserFrame = %d, quer -1 sem quadro do usuário", got)
	}
	loc, att, ok := v.samples[0].Site()
	if !ok || att != report.AttributionNearest || loc.Function != "github.com/x/y.F" {
		t.Errorf("Site() = %+v, %q, %v; quer github.com/x/y.F com attribution nearest", loc, att, ok)
	}
	if _, _, ok := v.samples[1].Site(); ok {
		t.Errorf("pilha só de runtime: Site() ok = true, quer false")
	}
}

// TestRelPath checks R5: the path is relative to the module, the module cache, or GOROOT; an absolute path with no
// match keeps only its base name; a relative path is kept; with no module, only the other rules apply.
func TestRelPath(t *testing.T) {
	o := Options{MainModule: "example.com/app"}
	cases := []struct {
		name string
		file string
		pkg  string
		o    Options
		want string
	}{
		{"módulo principal", "/home/ci/build/app/pkg/a.go", "example.com/app/pkg", o, "pkg/a.go"},
		{"diretório de build com o nome do módulo", "/home/app/build/app/pkg/a.go", "example.com/app/pkg", o, "pkg/a.go"},
		{"subdiretório com o nome do módulo", "/src/app/app/x.go", "example.com/app/app", o, "app/x.go"},
		{"raiz do módulo", "/home/ci/build/app/main.go", "example.com/app", o, "main.go"},
		{"pacote main sem diretório conhecido", "/home/app/build/app/main.go", "main", o, "main.go"},
		{"cache de módulos", "/root/go/pkg/mod/github.com/x/y@v1.2.3/z.go", "github.com/x/y", o, "github.com/x/y@v1.2.3/z.go"},
		{"GOROOT", "/usr/local/go/src/net/http/server.go", "net/http", o, "net/http/server.go"},
		{"absoluto sem correspondência", "/home/ci/elsewhere/z.go", "example.com/app/other", o, "z.go"},
		{"relativo fica como está", "pkg/a.go", "example.com/app/pkg", o, "pkg/a.go"},
		{"sem módulo principal", "/home/ci/build/app/pkg/a.go", "example.com/app/pkg", Options{}, "a.go"},
		{"checkout com nome diferente", "/x/gopherscope-wt/BE-F1-005/internal/testprog/hotpath/main.go", "github.com/fsvxavier/gopherscope/internal/testprog/hotpath", Options{MainModule: "github.com/fsvxavier/gopherscope"}, "internal/testprog/hotpath/main.go"},
		{"caminho relativo do -trimpath", "github.com/fsvxavier/gopherscope/internal/testprog/hotpath/main.go", "github.com/fsvxavier/gopherscope/internal/testprog/hotpath", Options{MainModule: "github.com/fsvxavier/gopherscope"}, "internal/testprog/hotpath/main.go"},
		{"pacote de teste externo", "/x/wt/BE-F1-005/pkg/x_test.go", "example.com/app/pkg_test", o, "pkg/x_test.go"},
		{"main com MainPackage", "/ci/work/cmd/server/main.go", "main", Options{MainModule: "github.com/x/app", MainPackage: "github.com/x/app/cmd/server"}, "cmd/server/main.go"},
		{"dependência sem diretório conhecido", "/x/wt/vendor/github.com/x/y/z.go", "github.com/x/y", o, "z.go"},
		{"dependência com caminho de Windows", "E:/build/a.go", "github.com/x/y", o, "a.go"},
		{"caminho de Windows do módulo", "E:\\build\\app\\pkg\\a.go", "example.com/app/pkg", o, "a.go"},
		{"main sem MainPackage num checkout em GOPATH/src", "/mnt/e/go/src/github.com/me/wt/cmd/main.go", "main", Options{MainModule: "example.com/app"}, "main.go"},
		{"pacote do módulo sem correspondência em GOPATH/src", "/home/u/src/proj/other/a.go", "example.com/app/pkg", o, "a.go"},
		{"GOROOT sem módulo principal", "/usr/local/go/src/net/http/server.go", "net/http", Options{}, "net/http/server.go"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := relPath(c.file, c.pkg, c.o)
			if got != c.want {
				t.Errorf("relPath(%q) = %q, quer %q", c.file, got, c.want)
			}
			if strings.HasPrefix(got, "/") || strings.Contains(got, ":\\") {
				t.Errorf("relPath(%q) = %q: caminho absoluto vazou da máquina de build", c.file, got)
			}
		})
	}
}

// TestByUserFrame checks the aggregation by site: three leaves with the same user frame are one SiteStat with the sum,
// the order is by value, then by function and line, a sample without a site is left out, and an unknown value gives an error wrapping ErrUnknownValue.
func TestByUserFrame(t *testing.T) {
	o := Options{MainModule: "example.com/app"}
	v := viewOf(
		sampleOf(3, "runtime.mallocgc", "runtime.newobject", "example.com/app/pkg.F"),
		sampleOf(5, "runtime.memmove", "example.com/app/pkg.F"),
		sampleOf(2, "runtime.gopark", "example.com/app/pkg.F"),
		sampleOf(2, "example.com/app/pkg.G"),
		sampleOf(4, "runtime.gopark", "github.com/x/y.H"),
		sampleOf(4, "example.com/app/pkg.A"),
		sampleOf(9, "runtime.goexit"),
	)
	v.attribute(o)
	got := ok(v.ByUserFrame("cpu", v.samples))
	want := []struct {
		fn      string
		value   int64
		samples int
	}{
		{"example.com/app/pkg.F", 10, 3},
		{"example.com/app/pkg.A", 4, 1},
		{"github.com/x/y.H", 4, 1},
		{"example.com/app/pkg.G", 2, 1},
	}
	if len(got) != len(want) {
		t.Fatalf("ByUserFrame: %d sítios, quer %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Location.Function != w.fn || got[i].Value != w.value || got[i].Samples != w.samples {
			t.Errorf("sítio %d = %s valor %d amostras %d, quer %s valor %d amostras %d",
				i, got[i].Location.Function, got[i].Value, got[i].Samples, w.fn, w.value, w.samples)
		}
	}
	if got[2].Attribution != report.AttributionNearest {
		t.Errorf("sítio nearest sem marca: %q", got[2].Attribution)
	}
	if _, err := v.ByUserFrame("nope", v.samples); !errors.Is(err, ErrUnknownValue) {
		t.Errorf("valor desconhecido: err = %v; quer ErrUnknownValue", err)
	}
}

// TestUserAttributedRatio checks the value-weighted share of the value that has a user frame, the zero total and the unknown value name.
func TestUserAttributedRatio(t *testing.T) {
	o := Options{MainModule: "example.com/app"}
	v := viewOf(
		sampleOf(3, "runtime.mallocgc", "example.com/app/pkg.F"),
		sampleOf(1, "runtime.gopark", "runtime.goexit"),
	)
	v.attribute(o)
	if got := ok(v.UserAttributedRatio("cpu")); got != 0.75 {
		t.Errorf("razão = %v, quer 0.75", got)
	}
	if _, err := v.UserAttributedRatio("nope"); !errors.Is(err, ErrUnknownValue) {
		t.Errorf("valor desconhecido: err = %v; quer ErrUnknownValue", err)
	}
	z := viewOf(sampleOf(0, "example.com/app/pkg.F"))
	z.attribute(o)
	if got := ok(z.UserAttributedRatio("cpu")); got != 0 {
		t.Errorf("total zero: razão = %v, quer 0", got)
	}
	// B1: with a negative value the raw share leaves [0,1]; it is clamped.
	hi := viewOf(sampleOf(10, "example.com/app/pkg.F"), sampleOf(-5, "runtime.gopark"))
	hi.attribute(o)
	if got := ok(hi.UserAttributedRatio("cpu")); got != 1 {
		t.Errorf("razão 10/5 = %v, quer 1 (limitada a [0,1])", got)
	}
	lo := viewOf(sampleOf(-5, "example.com/app/pkg.F"), sampleOf(10, "runtime.gopark"))
	lo.attribute(o)
	if got := ok(lo.UserAttributedRatio("cpu")); got != 0 {
		t.Errorf("razão -5/5 = %v, quer 0 (limitada a [0,1])", got)
	}
}

// TestMainModuleFromBuildInfo checks the module path read from the build information, with the reader stubbed.
func TestMainModuleFromBuildInfo(t *testing.T) {
	defer func(f func() (*debug.BuildInfo, bool)) { readBuildInfo = f }(readBuildInfo)
	readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
	if got := MainModuleFromBuildInfo(); got != "" {
		t.Errorf("sem informação de build: %q, quer vazio", got)
	}
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Path: "example.com/app"}}, true
	}
	if got := MainModuleFromBuildInfo(); got != "example.com/app" {
		t.Errorf("MainModuleFromBuildInfo() = %q, quer example.com/app", got)
	}
}

// TestMainPackageFromBuildInfo checks the import path of the main package read from the build information, with the reader stubbed.
func TestMainPackageFromBuildInfo(t *testing.T) {
	defer func(f func() (*debug.BuildInfo, bool)) { readBuildInfo = f }(readBuildInfo)
	readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
	if got := MainPackageFromBuildInfo(); got != "" {
		t.Errorf("sem informação de build: %q, quer vazio", got)
	}
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Path: "example.com/app/cmd/server", Main: debug.Module{Path: "example.com/app"}}, true
	}
	if got := MainPackageFromBuildInfo(); got != "example.com/app/cmd/server" {
		t.Errorf("MainPackageFromBuildInfo() = %q, quer example.com/app/cmd/server", got)
	}
}
