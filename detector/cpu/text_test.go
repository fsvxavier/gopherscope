// File text_test.go checks that the findings of the cpu rules render in both languages of the catalog (RFC-0015 §9 T1): the
// percentage of the evidence is written in the title, and the runbook is the guide of the code (Arch/Runbooks/Backend).

package cpu

import (
	"testing"

	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

// TestTextRender renders one finding of each rule in pt-BR and en-US from a real synthetic profile: the flat rule at 42 %, the
// data_structure subtype at 35 %, and the busy loop at 97 % of a core, with the window of the package.
func TestTextRender(t *testing.T) {
	hot := run(t, hotPath{}, bundle(t, smp(4.2e9, fr("main.hot", 10)), stdJSON(5.8e9)))
	busy := run(t, busyLoop{}, bundle(t, smp(9.7e9, fr("main.spin", 10), fr("main.worker", 4))))
	mapAccess := analysistest.Frame{Function: "runtime.mapaccess1_faststr", File: "map.go", Line: 1}
	dataStructure := run(t, hotPath{}, bundle(t, smp(3.5e9, mapAccess, fr("main.lookup", 20), fr("main.main", 5)), stdJSON(6.5e9)))
	if len(hot) != 1 || len(busy) != 1 || len(dataStructure) != 1 || dataStructure[0].Subtype != "data_structure" {
		t.Fatalf("hot = %d, busy = %d, data_structure = %d; quer 1 em cada", len(hot), len(busy), len(dataStructure))
	}
	cases := []struct {
		f     report.Finding
		lang  string
		title string
		run   string
	}{
		{hot[0], "pt-BR", "Função consome 42% da CPU", "cpu-hot-path"},
		{hot[0], "en-US", "Function uses 42% of the CPU", "cpu-hot-path"},
		{dataStructure[0], "pt-BR", "Estrutura de dados consome 35% da CPU", "cpu-hot-path"},
		{dataStructure[0], "en-US", "Data structure work uses 35% of the CPU", "cpu-hot-path"},
		{busy[0], "pt-BR", "Laço sem bloqueio ocupa 97% da CPU", "cpu-busy-loop"},
		{busy[0], "en-US", "Busy loop with no blocking uses 97% of the CPU", "cpu-busy-loop"},
	}
	for _, c := range cases {
		txt, err := report.RenderText(c.f, c.lang)
		if err != nil {
			t.Fatalf("%s %s: %v", c.f.Code, c.lang, err)
		}
		if txt.Title != c.title || txt.Runbook != c.run {
			t.Fatalf("%s %s: título %q, guia %q; quer %q, %q", c.f.Code, c.lang, txt.Title, txt.Runbook, c.title, c.run)
		}
	}
}
