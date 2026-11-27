// File store_test.go checks the in-memory session store: its limits and eviction order, the random identifiers and its use
// by concurrent goroutines (RFC-0012 §5 R6, RFC-0009 §3, BE-F2-001).

package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// doneEntry returns a finished entry whose only profile holds size bytes.
func doneEntry(id string, size int) *Entry {
	return &Entry{ID: id, State: report.StateDone, Raw: []collector.Raw{{Data: make([]byte, size)}}}
}

// TestEvictCount (RFC-0012 T6): the sixth session removes the first one.
func TestEvictCount(t *testing.T) {
	s := NewMemStore(5, 64<<20)
	for i := 1; i <= 6; i++ {
		s.Put(doneEntry(fmt.Sprint(i), 0))
	}
	if got := len(s.List()); got != 5 {
		t.Fatalf("List() has %d entries, want 5", got)
	}
	if _, ok := s.Get("1"); ok {
		t.Fatal("Get(\"1\") found the oldest entry after the sixth Put, want it evicted")
	}
}

// TestEvictBytes (RFC-0012 T6): the byte limit holds, and the oldest entry goes first.
func TestEvictBytes(t *testing.T) {
	const limit = 1 << 20
	s := NewMemStore(100, limit)
	for i := 1; i <= 3; i++ {
		s.Put(doneEntry(fmt.Sprint(i), 400<<10))
	}
	var total int64
	for _, e := range s.List() {
		total += e.bytes
	}
	if total > limit {
		t.Fatalf("bytes held = %d, want <= %d", total, limit)
	}
	if _, ok := s.Get("1"); ok {
		t.Fatal("Get(\"1\") found the oldest entry after the third Put, want it evicted")
	}
}

// TestEvictSkipsRunning: a running entry is kept even when it is the oldest; the oldest finished one goes instead.
func TestEvictSkipsRunning(t *testing.T) {
	s := NewMemStore(2, 64<<20)
	s.Put(&Entry{ID: "run", State: report.StateCollecting})
	s.Put(doneEntry("a", 0))
	s.Put(doneEntry("b", 0))
	if _, ok := s.Get("run"); !ok {
		t.Fatal("the running entry was evicted")
	}
	if _, ok := s.Get("a"); ok {
		t.Fatal("the oldest finished entry was kept, want it evicted")
	}
}

// TestEvictKeepsNewest: a finished entry that alone exceeds the byte limit evicts the older finished ones but stays, so the
// session that just ended can still be read (RFC-0012 §10.1, 2026-11-27).
func TestEvictKeepsNewest(t *testing.T) {
	s := NewMemStore(100, 1<<20)
	s.Put(doneEntry("old", 10))
	s.Put(doneEntry("big", 2<<20))
	if _, ok := s.Get("big"); !ok {
		t.Fatal("the entry just stored was evicted by its own Put, want it kept")
	}
	if _, ok := s.Get("old"); ok {
		t.Fatal("the older finished entry was kept, want it evicted")
	}
}

// TestEvictNothingFinished: when every entry runs, nothing is evicted, even over the limit.
func TestEvictNothingFinished(t *testing.T) {
	s := NewMemStore(1, 64<<20)
	s.Put(&Entry{ID: "r1", State: report.StateCollecting})
	s.Put(&Entry{ID: "r2", State: report.StateCollecting})
	if got := len(s.List()); got != 2 {
		t.Fatalf("List() has %d entries, want 2 running entries kept", got)
	}
}

// validReport returns a report that passes report.Validate, so MarshalJSON accepts it.
func validReport() *report.Report {
	return &report.Report{SchemaVersion: report.SchemaVersion, Session: validSession()}
}

// validSession returns a finished session with the enum values Validate accepts.
func validSession() report.Session {
	return report.Session{State: report.StateDone, Trigger: "manual"}
}

// TestEntryBytes: bytes is the profile bytes plus the JSON size of the report.
func TestEntryBytes(t *testing.T) {
	e := &Entry{ID: "x", Raw: []collector.Raw{{Data: make([]byte, 10), Text: make([]byte, 5)}}, Report: validReport()}
	s := NewMemStore(5, 1<<20)
	s.Put(e)
	js, err := json.Marshal(validReport())
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(15 + len(js)); e.bytes != want {
		t.Fatalf("bytes = %d, want %d", e.bytes, want)
	}
}

// TestEntryBytesNaN: a report the JSON encoder refuses counts only its profile bytes (the shortcut in entryBytes).
func TestEntryBytesNaN(t *testing.T) {
	e := &Entry{ID: "x", Raw: []collector.Raw{{Data: make([]byte, 10)}},
		Report: &report.Report{Session: validSession(), SchemaVersion: report.SchemaVersion, Thresholds: map[string]float64{"x": math.NaN()}}}
	NewMemStore(5, 1<<20).Put(e)
	if e.bytes != 10 {
		t.Fatalf("bytes = %d, want 10", e.bytes)
	}
}

// TestPutReplaces: a Put with an existing ID replaces the entry in place and keeps the byte count right.
func TestPutReplaces(t *testing.T) {
	s := NewMemStore(5, 1<<20)
	s.Put(&Entry{ID: "a", State: report.StateCollecting})
	s.Put(&Entry{ID: "b", State: report.StateCollecting})
	s.Put(doneEntry("a", 100))
	got, ok := s.Get("a")
	if !ok || got.State != report.StateDone {
		t.Fatalf("Get(\"a\") = %v, %v; want the done entry", got, ok)
	}
	if n := len(s.List()); n != 2 {
		t.Fatalf("List() has %d entries, want 2", n)
	}
	s.Delete("a")
	s.Delete("b")
	if s.(*memStore).total != 0 {
		t.Fatalf("total bytes = %d after deleting all entries, want 0", s.(*memStore).total)
	}
}

// TestListOrder: List returns the newest entry first.
func TestListOrder(t *testing.T) {
	s := NewMemStore(5, 1<<20)
	for _, id := range []string{"1", "2", "3"} {
		s.Put(doneEntry(id, 0))
	}
	var ids []string
	for _, e := range s.List() {
		ids = append(ids, e.ID)
	}
	if got := strings.Join(ids, ","); got != "3,2,1" {
		t.Fatalf("List() ids = %s, want 3,2,1", got)
	}
}

// TestDelete: Delete removes an existing entry and reports false for a missing one.
func TestDelete(t *testing.T) {
	s := NewMemStore(5, 1<<20)
	s.Put(doneEntry("a", 0))
	if !s.Delete("a") {
		t.Fatal("Delete(\"a\") = false for an existing entry")
	}
	if _, ok := s.Get("a"); ok {
		t.Fatal("Get(\"a\") found the entry after Delete")
	}
	if s.Delete("a") {
		t.Fatal("Delete(\"a\") = true for a missing entry")
	}
}

// TestIDRandom: 1000 identifiers are distinct, and each has 32 hexadecimal characters (128 bits, RFC-0009 §3).
func TestIDRandom(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id, err := newID()
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" {
			t.Fatalf("newID() = %q, want 32 lowercase hexadecimal characters", id)
		}
		if seen[id] {
			t.Fatalf("newID() repeated %q", id)
		}
		seen[id] = true
	}
}

// TestNewIDError: a failing random source is reported, not turned into an empty identifier.
func TestNewIDError(t *testing.T) {
	saved := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("no entropy") }
	defer func() { randRead = saved }()
	if id, err := newID(); err == nil || id != "" {
		t.Fatalf("newID() = %q, %v; want an error and no identifier", id, err)
	}
}

// TestStoreConcurrent: 50 goroutines use the store at once; the race detector finds no conflict (-race).
func TestStoreConcurrent(t *testing.T) {
	s := NewMemStore(10, 1<<20)
	var wg sync.WaitGroup
	for g := 0; g < 50; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			id := fmt.Sprint(g)
			s.Put(doneEntry(id, 1024))
			s.Get(id)
			s.List()
			s.Delete(id)
		}(g)
	}
	wg.Wait()
}
