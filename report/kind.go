// File kind.go declares Kind, the pprof profile type shared by every pipeline stage (RFC-0002 §10.1).

package report

// Kind is the pprof profile type a step or a profile summary refers to. Its values are the stable codes
// of PRJ-04 §1 and are never translated.
type Kind string

// The nine profile kinds of PRJ-04 §1.
const (
	// KindCPU is the value "cpu" of Kind.
	KindCPU Kind = "cpu"
	// KindHeap is the value "heap" of Kind.
	KindHeap Kind = "heap"
	// KindAllocs is the value "allocs" of Kind.
	KindAllocs Kind = "allocs"
	// KindGoroutine is the value "goroutine" of Kind.
	KindGoroutine Kind = "goroutine"
	// KindGoroutineLeak is the value "goroutineleak" of Kind.
	KindGoroutineLeak Kind = "goroutineleak"
	// KindBlock is the value "block" of Kind.
	KindBlock Kind = "block"
	// KindMutex is the value "mutex" of Kind.
	KindMutex Kind = "mutex"
	// KindThreadCreate is the value "threadcreate" of Kind.
	KindThreadCreate Kind = "threadcreate"
	// KindTrace is the value "trace" of Kind.
	KindTrace Kind = "trace"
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
