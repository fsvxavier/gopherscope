// File index.go builds the pages that are not a report: the home page of GET / (RFC-0009 §4.2, RFC-0010 §9), with the recipes
// to choose from and the recent sessions, and the waiting page of a session that has not ended (RFC-0009 §5 R4). Both are
// written without script (RFC-0010 §5 R2): the form posts to POST /sessions, and the waiting page refreshes itself.

package html

import (
	"io"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// goroutineWarn is the count of goroutines above which the home page warns that the goroutine profile is costly (PRJ-09 §2).
// It is read when the page is rendered, from runtime.NumGoroutine.
const goroutineWarn = 100_000

// IndexData is what the home page shows: the recipes of PRJ-04 §4 in their order, the recent sessions, whether a session is
// running (Busy) and the limits in force (RFC-0012 §5).
type IndexData struct {
	Recipes  []RecipeInfo
	Sessions []SessionRow
	Busy     bool
	Limits   LimitsInfo
}

// RecipeInfo is one recipe of the home page: its name, the profiles it collects, its default window, and whether it carries
// a cost warning (PRJ-09 §2).
type RecipeInfo struct {
	Name        string
	Kinds       []string
	Window      time.Duration
	CostWarning bool
}

// SessionRow is one session of the home page: its state, recipe and start, its duration, the number of problems and the
// highest severity among them (empty when there is no report).
type SessionRow struct {
	ID          string
	State       string
	Recipe      string
	Started     time.Time
	Duration    time.Duration
	Problems    int
	MaxSeverity string
	// CompareWith is the ID of the session that ended before this one, the reference of the "compare" link; empty when there is none
	// (RFC-0009 §10.1, BE-F4-001).
	CompareWith string
}

// LimitsInfo holds the limits the home page shows: the time between two sessions and the largest windows (RFC-0012 §5 R2, R3).
type LimitsInfo struct {
	MinInterval    time.Duration
	MaxCPUWindow   time.Duration
	MaxTraceWindow time.Duration
}

// labelValue is one line of a list of pairs, with the label and the value already formatted.
type labelValue struct{ Label, Value string }

// recipeView is one recipe row, ready for index.tmpl.
type recipeView struct {
	Name, Kinds, Window string
	CostWarning         bool
}

// sessionView is one session row, ready for index.tmpl.
type sessionView struct {
	ID, State, Recipe, Started, Duration, Problems, MaxSeverity string
	CompareWith                                                 string
}

// indexPage is the data of index.tmpl.
type indexPage struct {
	Lang       string
	T          func(string) string
	Busy       bool
	Goroutines bool
	Recipes    []recipeView
	Sessions   []sessionView
	Limits     []labelValue
}

// waitPage is the data of waiting.tmpl.
type waitPage struct {
	Lang, ID, State string
	T               func(string) string
}

// RenderIndex writes the home page to w in opts.Lang (pt-BR when unknown). The sessions are listed from the newest to the
// oldest. It returns an error when the page cannot be written.
func RenderIndex(w io.Writer, d IndexData, opts Options) error {
	lang := resolve(opts.Lang)
	p := indexPage{
		Lang:       lang,
		T:          func(key string) string { return T(lang, key) },
		Busy:       d.Busy,
		Goroutines: runtime.NumGoroutine() > goroutineWarn,
	}
	for _, rc := range d.Recipes {
		p.Recipes = append(p.Recipes, recipeView{
			Name:        rc.Name,
			Kinds:       strings.Join(rc.Kinds, ", "),
			Window:      report.FormatDuration(lang, rc.Window.Nanoseconds()),
			CostWarning: rc.CostWarning,
		})
	}
	sessions := slices.Clone(d.Sessions)
	slices.SortStableFunc(sessions, func(a, b SessionRow) int { return b.Started.Compare(a.Started) })
	for _, s := range sessions {
		sev := ""
		if s.MaxSeverity != "" {
			sev = T(lang, "severity."+s.MaxSeverity)
		}
		p.Sessions = append(p.Sessions, sessionView{
			ID:          s.ID,
			State:       s.State,
			Recipe:      s.Recipe,
			Started:     s.Started.UTC().Format(time.RFC3339),
			Duration:    report.FormatDuration(lang, s.Duration.Nanoseconds()),
			Problems:    report.FormatCount(lang, int64(s.Problems)),
			MaxSeverity: sev,
			CompareWith: s.CompareWith,
		})
	}
	p.Limits = []labelValue{
		{T(lang, "index.min_interval"), report.FormatDuration(lang, d.Limits.MinInterval.Nanoseconds())},
		{T(lang, "index.max_cpu"), report.FormatDuration(lang, d.Limits.MaxCPUWindow.Nanoseconds())},
		{T(lang, "index.max_trace"), report.FormatDuration(lang, d.Limits.MaxTraceWindow.Nanoseconds())},
	}
	return pageTemplates.ExecuteTemplate(w, "index.tmpl", p)
}

// RenderWaiting writes the page of the session id, which is in state and has not ended (RFC-0009 §5 R4). It refreshes itself
// every two seconds with a meta element, so it works without script (RFC-0010 §5 R2).
func RenderWaiting(w io.Writer, id string, state report.State, opts Options) error {
	lang := resolve(opts.Lang)
	return pageTemplates.ExecuteTemplate(w, "waiting.tmpl", waitPage{
		Lang:  lang,
		ID:    id,
		State: string(state),
		T:     func(key string) string { return T(lang, key) },
	})
}
