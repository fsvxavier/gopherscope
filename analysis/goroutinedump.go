// File goroutinedump.go reads the goroutine dump in text, the debug=2 form of the goroutine profile: the state and the minutes of each goroutine, its frames and its creator, with the arguments of the functions left out (RFC-0006 §3, §4.1; PRJ-07 §3). The format is not a contract of the runtime, so a line the parser does not know is counted in Unparsed and never stops the reading.

package analysis

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// GoroutineDump is a goroutine dump read by ParseGoroutineDump: its goroutines in the order of the text, and the number of lines
// that were not understood.
type GoroutineDump struct {
	Goroutines []GoroutineInfo
	Unparsed   int
}

// GoroutineInfo is one goroutine of a dump: its ID, its State (the text between the brackets, without the minutes), the minutes it
// has been waiting (0 when the header does not give them), its frames with the innermost first, and the frame that created it,
// which is nil when the dump does not show it.
type GoroutineInfo struct {
	ID          int64
	State       string
	WaitMinutes int
	Stack       []Frame
	CreatedBy   *Frame
}

// GoroutineGroup is the goroutines of a dump that share a State and a Stack (RFC-0006 §3). Count is their number, MaxWaitMinutes the
// longest wait among them, and CreatedBy the creator of the first goroutine of the group.
type GoroutineGroup struct {
	State          string
	Stack          []Frame
	Count          int
	MaxWaitMinutes int
	CreatedBy      *Frame
}

// syncWaits is the closed list of states of synchronization that RFC-0006 §5 R3 counts as stuck. The runtime also prints other
// states, which are not in this list and are therefore not stuck.
var syncWaits = map[string]bool{
	"chan send": true, "chan receive": true, "select": true, "sync.Mutex.Lock": true, "sync.RWMutex.RLock": true,
	"sync.RWMutex.Lock": true, "sync.WaitGroup.Wait": true, "sync.Cond.Wait": true, "semacquire": true,
}

// IsSyncWait reports whether state is one of the synchronization states of RFC-0006 §5 R3, which are the ones that can block a
// goroutine on another. The match is exact: "chan receive (nil chan)" is not in the list.
func IsSyncWait(state string) bool { return syncWaits[state] }

// IsIOWait reports whether state is "IO wait", the state of a goroutine parked in the network poller. R3 excludes it, because a server
// that is idle waits there (RFC-0006 §5 R3).
func IsIOWait(state string) bool { return state == "IO wait" }

// ParseGoroutineDump reads a goroutine dump in text, as pprof writes it with debug=2 (RFC-0006 §4.1). It returns the goroutines and
// counts the lines it does not understand in Unparsed. The content never makes it fail, so the error is always nil; the error is in
// the signature of the port. The arguments of each function are dropped, and each file is reduced with empty Options, so that a
// session reads them again with its own Options through Bundle.Dump. Shortcut: a file name with a space in it is cut at the space;
// the runtime does not print such names for the packages this tool reads, so the cut is not seen yet.
func ParseGoroutineDump(text []byte) (*GoroutineDump, error) {
	d := parseGoroutineDump(text)
	d.attribute(Options{})
	return d, nil
}

// parseGoroutineDump reads the lines of text into a dump whose frames are not attributed. A function line is kept as pending until
// its file line comes; a function line with no file line, or a line that matches no form, is counted in Unparsed.
func parseGoroutineDump(text []byte) *GoroutineDump {
	d := &GoroutineDump{}
	cur := -1
	var pending *Frame
	pendingCreated := false
	drop := func() {
		if pending != nil {
			d.Unparsed++
			pending = nil
		}
	}
	for _, line := range strings.Split(string(text), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "\t") {
			if pending == nil {
				d.Unparsed++
				continue
			}
			file, n, ok := parseLocation(line[1:])
			if !ok {
				drop()
				d.Unparsed++
				continue
			}
			pending.File, pending.Line = file, n
			if pendingCreated {
				c := *pending
				d.Goroutines[cur].CreatedBy = &c
			} else {
				d.Goroutines[cur].Stack = append(d.Goroutines[cur].Stack, *pending)
			}
			pending = nil
			continue
		}
		drop()
		switch {
		case strings.TrimSpace(line) == "", isElision(line):
		case strings.HasPrefix(line, "goroutine "):
			g, ok := parseHeader(line)
			if !ok {
				d.Unparsed++
				cur = -1
				continue
			}
			d.Goroutines = append(d.Goroutines, g)
			cur = len(d.Goroutines) - 1
		case strings.HasPrefix(line, "created by ") && cur >= 0:
			fn, _, _ := strings.Cut(strings.TrimPrefix(line, "created by "), " in goroutine ")
			pending, pendingCreated = &Frame{Function: fn}, true
		default:
			fn, inlined, ok := parseFuncLine(line)
			if !ok || cur < 0 {
				d.Unparsed++
				continue
			}
			pending, pendingCreated = &Frame{Function: fn, Inlined: inlined}, false
		}
	}
	drop()
	return d
}

// parseHeader reads a header "goroutine N [state, M minutes, locked to thread]:" and returns the goroutine with no frames. The ID is
// the number after "goroutine"; the state is the text up to the first comma; the minutes are the number before " minutes"; the other
// fields (locked to thread, synctest bubble, the gp= and m= of debug=2) are ignored. It is false when the ID or the brackets are missing.
func parseHeader(line string) (GoroutineInfo, bool) {
	rest := strings.TrimPrefix(line, "goroutine ")
	idText, _, _ := strings.Cut(rest, " ")
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil {
		return GoroutineInfo{}, false
	}
	open := strings.Index(rest, " [")
	if open < 0 {
		return GoroutineInfo{}, false
	}
	body := rest[open+len(" ["):]
	end := strings.IndexByte(body, ']')
	if end < 0 {
		return GoroutineInfo{}, false
	}
	parts := strings.Split(body[:end], ", ")
	g := GoroutineInfo{ID: id, State: parts[0]}
	if g.State == "" {
		return GoroutineInfo{}, false
	}
	for _, p := range parts[1:] {
		if m, ok := strings.CutSuffix(p, " minutes"); ok {
			if n, err := strconv.Atoi(m); err == nil {
				g.WaitMinutes = n
			}
		}
	}
	return g, true
}

// parseFuncLine reads a function line "pkg.Func(args)" and returns the function without its arguments. The arguments are the last
// parenthesized group, found by counting from the end, so that the receiver "(*T)" stays in the name. Arguments that are "..."
// mark an inlined frame. It is false when the line does not end with a group or the name is empty.
func parseFuncLine(line string) (fn string, inlined, ok bool) {
	if !strings.HasSuffix(line, ")") {
		return "", false, false
	}
	depth := 0
	for i := len(line) - 1; i >= 0; i-- {
		switch line[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				fn = line[:i]
				return fn, line[i+1:len(line)-1] == "...", fn != ""
			}
		}
	}
	return "", false, false
}

// parseLocation reads the file and line of a frame, "/path/file.go:42 +0x1d", and drops the offset and the fp=, sp= and pc= of
// debug=2. It is false when the line number is missing.
func parseLocation(s string) (string, int64, bool) {
	if i := strings.IndexByte(s, ' '); i >= 0 {
		s = s[:i]
	}
	i := strings.LastIndexByte(s, ':')
	if i <= 0 {
		return "", 0, false
	}
	n, err := strconv.ParseInt(s[i+1:], 10, 64)
	if err != nil {
		return "", 0, false
	}
	return s[:i], n, true
}

// isElision reports whether line is the marker the runtime prints when it cuts a long stack: "...additional frames elided..." or
// "...N frames elided...". The marker is known, so it is skipped and not counted as unparsed.
func isElision(line string) bool {
	return strings.HasPrefix(line, "...") && strings.HasSuffix(line, "elided...")
}

// attribute sets the Origin and the reduced File of every frame of the dump with the options o, as ProfileView.attribute does for a
// profile (RFC-0003 §5 R2, R5).
func (d *GoroutineDump) attribute(o Options) {
	for i := range d.Goroutines {
		g := &d.Goroutines[i]
		for j := range g.Stack {
			attributeFrame(&g.Stack[j], o)
		}
		if g.CreatedBy != nil {
			attributeFrame(g.CreatedBy, o)
		}
	}
}

// attributeFrame sets the Origin and the reduced File of one frame: the origin from its package, the file from relPath.
func attributeFrame(f *Frame, o Options) {
	f.Origin = originOf(f.Function, o)
	f.File = relPath(f.File, pkgPath(f.Function), o)
}

// Groups returns the goroutines of the dump grouped by State and Stack (RFC-0006 §3), with the largest count first and, between equal
// counts, the leaf function in alphabetical order, so that the order does not depend on the map. Each group takes its CreatedBy from its
// first goroutine, and its Stack is shared with that goroutine, so the result must not be changed.
func (d *GoroutineDump) Groups() []GoroutineGroup {
	index := make(map[string]int)
	var out []GoroutineGroup
	for _, g := range d.Goroutines {
		key := g.State + "\x00" + stackKey(g.Stack)
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, GoroutineGroup{State: g.State, Stack: g.Stack, CreatedBy: g.CreatedBy})
		}
		out[i].Count++
		out[i].MaxWaitMinutes = max(out[i].MaxWaitMinutes, g.WaitMinutes)
	}
	slices.SortStableFunc(out, func(a, b GoroutineGroup) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), compareLeaf(a.Stack, b.Stack))
	})
	return out
}

// stackKey returns the identity of a stack for Groups: the function, file and line of each frame, in order.
func stackKey(stack []Frame) string {
	var b strings.Builder
	for _, f := range stack {
		b.WriteString(f.Function)
		b.WriteByte(0)
		b.WriteString(f.File)
		b.WriteByte(0)
		b.WriteString(strconv.FormatInt(f.Line, 10))
		b.WriteByte(1)
	}
	return b.String()
}

// compareLeaf orders two stacks by their innermost frame: function, file, line. A stack with no frame comes first.
func compareLeaf(a, b []Frame) int {
	if len(a) == 0 || len(b) == 0 {
		return cmp.Compare(len(a), len(b))
	}
	return cmp.Or(cmp.Compare(a[0].Function, b[0].Function), cmp.Compare(a[0].File, b[0].File), cmp.Compare(a[0].Line, b[0].Line))
}
