// File main.go holds the problem-conc-thread-creation example (ADR-0021 item 2, RFC-0016 §3, RFC-0016 §10.1 2026-11-27 item 1): readers
// goroutines that block in raw system calls, so the runtime creates a system thread for each. The corrected version reads through the
// network poller, and runs with -fixed.

// Command problem-conc-thread-creation starts readers goroutines that block in read on a pipe, runs one session of the library on
// them and prints the findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given,
// as RFC-0016 §5 R5 asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"sync"
	"syscall"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// readers is how many goroutines block at once. The library reports when the threads created pass GOMAXPROCS times threads_factor (10)
// and threads_min (100), so the count scales with GOMAXPROCS to keep a margin above the threshold on any machine.
var readers = max(200, 25*runtime.GOMAXPROCS(0))

// block is the defect: a blocking read on a raw file descriptor. Each call holds its system thread until the pipe is written.
func block(fd int) {
	var b [1]byte
	_, _ = syscall.Read(fd, b[:])
}

// wait is the corrected version: the read goes through the network poller of os.File, which parks the goroutine and keeps the thread.
func wait(f *os.File) {
	var b [1]byte
	_, _ = f.Read(b[:])
}

// threadCount returns the number of system threads that the runtime has created so far (the threadcreate profile, RFC-0006 §5 R6).
func threadCount() int {
	return pprof.Lookup("threadcreate").Count()
}

// scenario runs one session of two seconds with the readers of the defect or of the corrected version, and returns its report. The defect's
// readers are blocked in the kernel when the snapshot is taken: the example waits until the runtime has created their threads before the
// session starts. Then the readers are released, so the test and the program end with none of them left (RFC-0016 §5 R4).
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	var release func()
	if fixed {
		r, w, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		for range readers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				wait(r)
			}()
		}
		release = func() {
			_, _ = w.Write(make([]byte, readers))
			wg.Wait()
			_ = r.Close()
			_ = w.Close()
		}
	} else {
		var fds [2]int
		if err := syscall.Pipe(fds[:]); err != nil {
			return nil, err
		}
		before := threadCount()
		for range readers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				block(fds[0])
			}()
		}
		deadline := time.Now().Add(5 * time.Second)
		for threadCount() < before+readers*3/4 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		release = func() {
			_, _ = syscall.Write(fds[1], make([]byte, readers))
			wg.Wait()
			_ = syscall.Close(fds[0])
			_ = syscall.Close(fds[1])
		}
	}
	r, err := s.Run(context.Background(), collector.Recipe{Name: "problem-conc-thread-creation", Window: 2 * time.Second, Kinds: []report.Kind{report.KindThreadCreate}})
	release()
	return r, err
}

func main() {
	fixed := flag.Bool("fixed", false, "run the corrected version")
	record := flag.String("record", "", "write report.json into this directory and exit")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	flag.Parse()
	r, err := scenario(*fixed, *lang)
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
