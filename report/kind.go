// File kind.go declares Kind, the pprof profile type shared by every pipeline stage (RFC-0002 §10.1).

package report

// Kind is the pprof profile type a step or a profile summary refers to. Its values are the stable codes
// of PRJ-04 §1 and are never translated.
type Kind string

// The nine profile kinds of PRJ-04 §1.
const (
	KindCPU           Kind = "cpu"
	KindHeap          Kind = "heap"
	KindAllocs        Kind = "allocs"
	KindGoroutine     Kind = "goroutine"
	KindGoroutineLeak Kind = "goroutineleak"
	KindBlock         Kind = "block"
	KindMutex         Kind = "mutex"
	KindThreadCreate  Kind = "threadcreate"
	KindTrace         Kind = "trace"
)

// valid reports whether k is one of the nine kinds above.
func (k Kind) valid() bool {
	switch k {
	case KindCPU, KindHeap, KindAllocs, KindGoroutine, KindGoroutineLeak,
		KindBlock, KindMutex, KindThreadCreate, KindTrace:
		return true
	}
	return false
}
