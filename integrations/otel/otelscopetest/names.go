// File names.go holds Names, which joins the names a test collected from the spans, the metrics and the log records of a run, so that the
// catalogue test compares them with the table of RFC-0014 §3.

package otelscopetest

import "sort"

// Names returns the distinct names of spans, metrics and log events, sorted. A name that appears in more than one group is returned once.
// Example: Names([]string{"b", "a"}, []string{"a"}, nil) is ["a" "b"].
func Names(spans, metrics, logs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, group := range [][]string{spans, metrics, logs} {
		for _, n := range group {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}
