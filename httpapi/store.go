// File store.go keeps the last sessions in memory, under a limit on their number and on their bytes, and makes their random
// identifiers (RFC-0009 §3, RFC-0012 §5 R6). Nothing is written to disk.

package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// randRead is crypto/rand.Read. It is a variable only so a test can make it fail: crypto/rand never fails on this platform,
// so the error path of newID is reachable from tests alone.
var randRead = rand.Read

// Entry is one session as the store keeps it. Once Put, an Entry is never changed: a new state is a new Entry with the same ID,
// so a reader that got an Entry never sees it move while the session goroutine works.
type Entry struct {
	ID         string
	State      report.State
	Recipe     string
	Actor      string
	StartedAt  time.Time
	FinishedAt time.Time
	Report     *report.Report
	Raw        []collector.Raw
	Err        string
	bytes      int64 // memory the entry holds, set by Put
}

// Store keeps sessions by ID. Put replaces an entry with the same ID and may evict finished entries to stay within its limits.
type Store interface {
	Put(e *Entry)
	Get(id string) (*Entry, bool)
	List() []*Entry
	Delete(id string) bool
}

// memStore is the Store of NewMemStore. Its mutex guards every field.
type memStore struct {
	mu          sync.Mutex
	maxSessions int
	maxBytes    int64
	total       int64    // sum of the bytes of the entries
	entries     []*Entry // oldest first
}

// NewMemStore returns an in-memory Store that keeps at most maxSessions entries and at most maxBytes bytes (RFC-0012 §5 R6).
// When a limit is exceeded, the oldest finished entry goes first; a running entry is never evicted.
func NewMemStore(maxSessions int, maxBytes int64) Store {
	return &memStore{maxSessions: maxSessions, maxBytes: maxBytes}
}

// Put stores e, replacing an entry with the same ID in place, then evicts the oldest finished entries while a limit is
// exceeded. Evicting a running entry would leave its session goroutine writing to a result nobody can read, so it is skipped.
// The entry just stored is never evicted by its own Put: a result that alone exceeds the byte limit stays readable until the
// next Put (RFC-0012 §10.1, 2026-11-27).
func (s *memStore) Put(e *Entry) {
	e.bytes = entryBytes(e)
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.indexOf(e.ID); i >= 0 {
		s.total -= s.entries[i].bytes
		s.entries[i] = e
	} else {
		s.entries = append(s.entries, e)
	}
	s.total += e.bytes
	for s.over() {
		i := s.oldestFinished(e.ID)
		if i < 0 {
			break
		}
		s.removeAt(i)
	}
}

// Get returns the entry with id, if the store still keeps it.
func (s *memStore) Get(id string) (*Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.indexOf(id); i >= 0 {
		return s.entries[i], true
	}
	return nil, false
}

// List returns the entries from the newest to the oldest.
func (s *memStore) List() []*Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Entry, 0, len(s.entries))
	for i := len(s.entries) - 1; i >= 0; i-- {
		out = append(out, s.entries[i])
	}
	return out
}

// Delete removes the entry with id and reports whether it existed. It is for finished entries: a session goroutine that is still
// running writes its final entry with Put, which adds it back. A caller that wants to discard a running session cancels it first.
func (s *memStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.indexOf(id)
	if i < 0 {
		return false
	}
	s.removeAt(i)
	return true
}

// over reports whether the store exceeds one of its limits. The caller holds the mutex.
func (s *memStore) over() bool {
	return len(s.entries) > s.maxSessions || s.total > s.maxBytes
}

// indexOf returns the position of id in entries, or -1. The caller holds the mutex.
func (s *memStore) indexOf(id string) int {
	for i, e := range s.entries {
		if e.ID == id {
			return i
		}
	}
	return -1
}

// oldestFinished returns the position of the oldest entry in a final state other than keep, or -1 when there is none. The
// caller holds the mutex.
func (s *memStore) oldestFinished(keep string) int {
	for i, e := range s.entries {
		if e.ID == keep {
			continue
		}
		switch e.State {
		case report.StateDone, report.StateFailed, report.StateCanceled:
			return i
		}
	}
	return -1
}

// removeAt drops the entry at position i and its bytes. The caller holds the mutex.
func (s *memStore) removeAt(i int) {
	s.total -= s.entries[i].bytes
	copy(s.entries[i:], s.entries[i+1:])
	s.entries[len(s.entries)-1] = nil // let the collector free the entry
	s.entries = s.entries[:len(s.entries)-1]
}

// entryBytes estimates the memory an entry holds: its profile bytes and the JSON size of its report.
// shortcut: a report the JSON encoder refuses (a NaN value) counts as zero bytes, so the byte limit is approximate for it;
// upgrade if a report with NaN can reach the store.
func entryBytes(e *Entry) int64 {
	var n int64
	for _, r := range e.Raw {
		n += int64(len(r.Data) + len(r.Text))
	}
	if b, err := json.Marshal(e.Report); err == nil {
		n += int64(len(b))
	}
	return n
}

// newID returns a session identifier: 16 bytes from crypto/rand, in hexadecimal, so 128 random bits (RFC-0009 §3).
func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := randRead(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
