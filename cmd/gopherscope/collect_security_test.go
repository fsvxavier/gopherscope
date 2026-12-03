// File collect_security_test.go holds the review checks of BE-F4-004 on what collect leaks: to the report, to stderr and to a second
// host, and on the goroutine pair (proto and debug=2 dump) not duplicating findings (RFC-0013 §5 R3, §7; ADR-0011, PRJ-07).

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestReportHasNoTargetData: the report of collect carries no URL, host, port, header value, token, output directory or machine name,
// and its instance is empty (BE-F3-008: the CLI does not know the instance of the profiled process).
func TestReportHasNoTargetData(t *testing.T) {
	setPairGap(t, 10*time.Millisecond)
	tg := newTarget(t, false)
	dir := t.TempDir()
	base := strings.Replace(tg.base(), "http://", "http://usr-7Kq:pw-3Zx@", 1)
	code, out, errs := exec(t, "collect", "--recipe", "full", "--window", "1s", "--out-dir", dir,
		"--header", "Authorization: Bearer tk-9Q2z", "--header", "Cookie: sid=ck-4Lm", "--verbose", base)
	if code == exitUsage {
		t.Fatalf("collect: código %d, stderr %q", code, errs)
	}
	host, _ := os.Hostname()
	hostport := strings.TrimPrefix(tg.srv.URL, "http://")
	secrets := []string{"usr-7Kq", "pw-3Zx", "tk-9Q2z", "ck-4Lm", hostport, "/debug/pprof", dir}
	if host != "" {
		secrets = append(secrets, host)
	}
	for _, s := range secrets {
		if strings.Contains(out, s) {
			t.Errorf("o relatório traz %q", s)
		}
	}
	// stderr may name the directory (RFC-0013 §8) and the profile paths, but never the credentials.
	for _, s := range []string{"usr-7Kq", "pw-3Zx", "tk-9Q2z", "ck-4Lm"} {
		if strings.Contains(errs, s) {
			t.Errorf("stderr traz %q: %q", s, errs)
		}
	}
	if rep := decodeReport(t, out); rep.Session.Instance != "" {
		t.Errorf("session.instance = %q; quer vazio", rep.Session.Instance)
	}
}

// TestOutDirPermissions: the profiles are files 0600 and an out-dir that collect creates is not readable by others (profiles carry
// function names, labels and goroutine dumps).
func TestOutDirPermissions(t *testing.T) {
	tg := newTarget(t, true)
	dir := filepath.Join(t.TempDir(), "novo", "perfis")
	if code, _, errs := exec(t, "collect", "--recipe", "stuck", "--out-dir", dir, tg.base()); code == exitUsage {
		t.Fatalf("collect: código %d, stderr %q", code, errs)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("out-dir criado com %v; quer 0700", fi.Mode().Perm())
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) == 0 {
		t.Fatal("nenhum arquivo gravado")
	}
	for _, f := range files {
		if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
			t.Errorf("%s com %v; quer 0600", f, st.Mode().Perm())
		}
	}
}

// TestStderrHasNoCredentials: a failing target, with userinfo in the URL and headers, prints none of them.
func TestStderrHasNoCredentials(t *testing.T) {
	tg := newTarget(t, true)
	base := strings.Replace(tg.base(), "http://", "http://tok-7Kq:pw-3Zx@", 1)
	tg.srv.Close()
	code, out, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--verbose", "--header", "Authorization: Bearer tk-9Q2z", base)
	if code != exitNoInput {
		t.Errorf("alvo fora do ar: código %d, quer 2", code)
	}
	for _, s := range []string{"tok-7Kq", "pw-3Zx", "tk-9Q2z"} {
		if strings.Contains(out+errs, s) {
			t.Errorf("a saída traz %q: %q", s, errs)
		}
	}
}

// TestCtrlCLeavesNoPartialFile: an interrupt in the middle of a request writes nothing for it; every file in the directory is a whole
// response (a profile is written only after its body was read in full).
func TestCtrlCLeavesNoPartialFile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tg := newTarget(t, true)
	tg.onHit = func() {
		if tg.hitCount() == 2 {
			cancel()
		}
	}
	dir := t.TempDir()
	var out, errb strings.Builder
	collectWith(ctx, []string{"--recipe", "stuck", "--out-dir", dir, tg.base()}, &out, &errb)
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range files {
		if b, _ := os.ReadFile(f); string(b) != "stub" {
			t.Errorf("%s parcial: %q", f, b)
		}
	}
}

// TestGoroutineProtoAndDumpDoNotDuplicate: the recorded goroutine pair of a cobaia, analysed with the protos only and with the protos
// plus the debug=2 dumps of the same instants (what collect hands over), yields the same findings: no conc.* finding is counted twice.
func TestGoroutineProtoAndDumpDoNotDuplicate(t *testing.T) {
	const d = "../../detector/conc/testdata/goleak-chan.goroutine"
	conc := func(files ...string) []string {
		_, out, errs := exec(t, append([]string{"analyze"}, files...)...)
		var got []string
		for _, c := range codes(decodeReport(t, out)) {
			if strings.HasPrefix(c, "conc.") {
				got = append(got, c)
			}
		}
		if len(got) == 0 {
			t.Fatalf("sem conc.* para %v; stderr %q", files, errs)
		}
		return got
	}
	protoOnly := conc(d+".first.go1.27.pprof", d+".go1.27.pprof")
	both := conc(d+".first.go1.27.pprof", d+".first.go1.27.dump.txt", d+".go1.27.pprof", d+".go1.27.dump.txt")
	if strings.Join(protoOnly, ",") != strings.Join(both, ",") {
		t.Errorf("conc.* com proto %v; com proto e dump %v", protoOnly, both)
	}
}
