// File contention_subtype_test.go checks the catalog entries of conc.mutex_contention and conc.channel_block (RFC-0006 §5 R4, R5; RFC-0015
// §10.1, 2026-11-26, BE-F1-013): the subtypes runtime_lock, send, recv and select have their own text in both languages, the base text of
// the mutex says that the line shown is the Unlock (review M2 of PR #25), and the goldens of each subtype are reviewed by hand.

package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mutexFinding is a conc.mutex_contention finding of the given subtype: 8 s of delay in a window of 10 s, on the Unlock of the place.
// The runtime_lock subtype is an info finding with a high confidence, as the rule emits it (RFC-0006 §5 R4).
func mutexFinding(subtype string, conf Confidence) Finding {
	sev := SeverityMedium
	if subtype == "runtime_lock" {
		sev = SeverityInfo
	}
	return Finding{
		Code:        "conc.mutex_contention",
		Subtype:     subtype,
		Severity:    sev,
		Confidence:  conf,
		Attribution: AttributionUser,
		Evidence: []Evidence{
			{Metric: "delay", Value: 8e9, Unit: "nanoseconds", WindowNS: 10e9},
			{Metric: "wait_ratio", Value: 0.8, Unit: "ratio", Threshold: 0.5},
		},
	}
}

// channelFinding is a conc.channel_block finding of the given subtype: a side blocked 15 s in a window of 10 s (ratio 1,5), with
// the severity and confidence the rule gives it (RFC-0006 §5 R5).
func channelFinding(subtype string, conf Confidence) Finding {
	sev := SeverityLow
	if subtype == "send" {
		sev = SeverityMedium
	}
	return Finding{
		Code:        "conc.channel_block",
		Subtype:     subtype,
		Severity:    sev,
		Confidence:  conf,
		Attribution: AttributionUser,
		Evidence: []Evidence{
			{Metric: "delay", Value: 15e9, Unit: "nanoseconds", WindowNS: 10e9},
			{Metric: "wait_ratio", Value: 1.5, Unit: "ratio", Threshold: 1.0},
		},
	}
}

// contentionCase is one subtype with the finding that gives its text.
type contentionCase struct {
	name    string
	finding func(conf Confidence) Finding
}

// contentionCases are the subtypes that have their own entries, plus the base text of the mutex (the one with no subtype).
var contentionCases = []contentionCase{
	{"conc.mutex_contention.base", func(c Confidence) Finding { return mutexFinding("", c) }},
	{"conc.mutex_contention.runtime_lock", func(c Confidence) Finding { return mutexFinding("runtime_lock", c) }},
	{"conc.channel_block.send", func(c Confidence) Finding { return channelFinding("send", c) }},
	{"conc.channel_block.recv", func(c Confidence) Finding { return channelFinding("recv", c) }},
	{"conc.channel_block.select", func(c Confidence) Finding { return channelFinding("select", c) }},
}

// TestContentionSubtypeGolden compares the full text of each case with testdata/text/subtypes in both languages and the three
// confidences. Run with -update to rewrite the files, and review them by hand before committing.
func TestContentionSubtypeGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text", "subtypes")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range contentionCases {
		for _, lang := range langs {
			for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
				tx, err := RenderText(c.finding(conf), lang)
				if err != nil {
					t.Fatalf("%s %s %s: %v", c.name, lang, conf, err)
				}
				text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
				path := filepath.Join(dir, c.name+"."+lang+"."+string(conf)+".golden")
				if *update {
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Errorf("read golden %s: %v", path, err)
					continue
				}
				if string(want) != text {
					t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
				}
			}
		}
	}
}

// TestUnlockSaysTheLine checks that the mutex text, in both languages and the three confidences, says the line shown is the one of the
// Unlock, where the critical section ends (RFC-0006 §5 R4, ADR-0005 §8). The note of the evidence alone is not read by any renderer.
func TestUnlockSaysTheLine(t *testing.T) {
	for _, lang := range langs {
		for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
			tx, err := RenderText(mutexFinding("", conf), lang)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(tx.Why, "Unlock") {
				t.Errorf("%s %s: why %q does not name the Unlock", lang, conf, tx.Why)
			}
		}
	}
}

// TestContentionNoGrowthWords checks that the texts of the subtypes do not say that the wait grows between two portraits: the window of
// a channel or a mutex is a delta or an uptime, and a single portrait never shows growth (PRJ-04 §6 rule 2).
func TestContentionNoGrowthWords(t *testing.T) {
	for _, c := range contentionCases {
		// The base text says that throughput "does not grow with more cores": that is about cores, not about two portraits, so it is left out.
		if strings.HasSuffix(c.name, ".base") {
			continue
		}
		for _, lang := range langs {
			for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
				tx, err := RenderText(c.finding(conf), lang)
				if err != nil {
					t.Fatal(err)
				}
				all := tx.Title + " " + tx.Why + " " + tx.Fix
				for _, w := range growthWords {
					if strings.Contains(all, w) {
						t.Errorf("%s %s %s: text contains %q", c.name, lang, conf, w)
					}
				}
			}
		}
	}
}
