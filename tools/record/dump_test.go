// File dump_test.go checks the filter of the goroutine dumps that the recorder writes for the I/O samples (RFC-0007 §9; M3 of the
// review of PR #29): a dump keeps the goroutines whose stack has a frame of its own sample, and the result still parses.

package main

import (
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
)

// ownGoroutine is a goroutine of the sample slowhttp: its closure is in the stack, below the HTTP frames.
const ownGoroutine = `goroutine 7 [IO wait, 2 minutes]:
internal/poll.runtime_pollWait(0x1)
	/usr/local/go/src/internal/poll/fd_poll_runtime.go:305 +0x1
net/http.(*persistConn).roundTrip(0x1)
	/usr/local/go/src/net/http/transport.go:1600 +0x1
github.com/fsvxavier/gopherscope/internal/testprog/slowhttp.run.func1()
	github.com/fsvxavier/gopherscope/internal/testprog/slowhttp/main.go:47 +0x1
created by github.com/fsvxavier/gopherscope/internal/testprog/slowhttp.run in goroutine 1
	github.com/fsvxavier/gopherscope/internal/testprog/slowhttp/main.go:40 +0x1
`

// otherGoroutine is a goroutine of another sample, goleakhttp: it has no frame of slowhttp.
const otherGoroutine = `goroutine 8 [chan receive]:
github.com/fsvxavier/gopherscope/internal/testprog/goleakhttp.run.func1()
	github.com/fsvxavier/gopherscope/internal/testprog/goleakhttp/main.go:42 +0x1
created by github.com/fsvxavier/gopherscope/internal/testprog/goleakhttp.run in goroutine 1
	github.com/fsvxavier/gopherscope/internal/testprog/goleakhttp/main.go:30 +0x1
`

// transportGoroutine is a goroutine of the standard library with no sample frame: it is dropped too.
const transportGoroutine = `goroutine 9 [IO wait]:
internal/poll.runtime_pollWait(0x1)
	/usr/local/go/src/internal/poll/fd_poll_runtime.go:305 +0x1
net/http.(*persistConn).readLoop(0x1)
	/usr/local/go/src/net/http/transport.go:2300 +0x1
`

// TestOwnDumpKeepsOwnGoroutines is the filter: the dump of slowhttp keeps only the goroutine whose stack has its own package, not the
// goroutines of goleakhttp or the transport, and the prefix of the package name does not match a longer name.
func TestOwnDumpKeepsOwnGoroutines(t *testing.T) {
	in := []byte(ownGoroutine + "\n" + otherGoroutine + "\n" + transportGoroutine + "\n" +
		"goroutine 10 [running]:\ngithub.com/fsvxavier/gopherscope/internal/testprog/slowhttpx.run()\n\t/x/main.go:1 +0x1\n")
	out := string(ownDump(in, "slowhttp"))
	if !strings.Contains(out, "goroutine 7 [IO wait, 2 minutes]:") {
		t.Fatalf("own goroutine dropped:\n%s", out)
	}
	for _, drop := range []string{"goroutine 8", "goroutine 9", "goroutine 10"} {
		if strings.Contains(out, drop) {
			t.Errorf("%q kept, want dropped:\n%s", drop, out)
		}
	}
}

// TestOwnDumpParses is the format: the filtered dump still parses as a debug=2 dump, with the same count and minutes of the kept goroutine.
func TestOwnDumpParses(t *testing.T) {
	in := []byte(otherGoroutine + "\n" + ownGoroutine + "\n" + transportGoroutine)
	d, err := analysis.ParseGoroutineDump(ownDump(in, "slowhttp"))
	if err != nil {
		t.Fatalf("ParseGoroutineDump: %v", err)
	}
	groups := d.Groups()
	if len(groups) != 1 || groups[0].Count != 1 {
		t.Fatalf("groups = %+v, want one group of one goroutine", groups)
	}
	if groups[0].MaxWaitMinutes != 2 {
		t.Errorf("kept goroutine waits %d minutes, want 2", groups[0].MaxWaitMinutes)
	}
	if d.Unparsed != 0 {
		t.Errorf("unparsed lines = %d, want 0", d.Unparsed)
	}
}
