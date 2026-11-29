// File suppress.go holds the silencing of problems by configuration: a Suppression matches the code and the prefix of the function
// of a finding, and ApplySuppressions moves the matched findings out of the main list (RFC-0003 §5 R9; PRJ-03 FR-028; BE-F4-002).

package detector

import (
	"fmt"
	"strings"

	"github.com/fsvxavier/gopherscope/report"
)

// Suppression silences the problems with Code in the functions whose full name starts with FunctionPrefix, such as
// "github.com/acme/app/cache.". An empty FunctionPrefix matches every function of the code. Reason is the justification the report
// keeps, and it is required (FR-028): the option that builds a Suppression checks it.
type Suppression struct {
	Code           string
	FunctionPrefix string
	Reason         string
}

// ApplySuppressions splits fs into the findings that stay (kept) and the findings that a rule silenced (suppressed). The first rule of
// ss that matches a finding silences it: the silenced copy has SuppressReason with the reason of that rule and SuppressRule with its
// position and text, for example "regra 1: mem.alloc_churn github.com/acme/app/cache.". Both results keep the order of fs, and fs is
// not changed. It runs after Merge (RFC-0003 §5 R9), so a fused problem is silenced once, with its evidence summed.
//
// Example: with the rule {mem.alloc_churn, "github.com/acme/app/cache.", "cache aquecido"}, the finding of mem.alloc_churn in
// cache.Fill is silenced, and the same code in other.Run stays.
func ApplySuppressions(fs []report.Finding, ss []Suppression) (kept, suppressed []report.Finding) {
	kept = make([]report.Finding, 0, len(fs)) // never nil: the JSON of findings is [] when empty (DER-02 §1)
	for _, f := range fs {
		i := matchSuppression(f, ss)
		if i < 0 {
			kept = append(kept, f)
			continue
		}
		g := f
		g.SuppressReason = ss[i].Reason
		g.SuppressRule = fmt.Sprintf("regra %d: %s %s", i+1, ss[i].Code, ss[i].FunctionPrefix)
		g.SuppressRule = strings.TrimSpace(g.SuppressRule)
		suppressed = append(suppressed, g)
	}
	return kept, suppressed
}

// matchSuppression returns the index of the first rule of ss that silences f, or -1 when none does.
func matchSuppression(f report.Finding, ss []Suppression) int {
	for i, s := range ss {
		if s.Code == f.Code && strings.HasPrefix(f.Location.Function, s.FunctionPrefix) {
			return i
		}
	}
	return -1
}
