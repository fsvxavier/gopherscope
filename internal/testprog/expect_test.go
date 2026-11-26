// File expect_test.go tests the marker parser on text, so that the cases with two markers and with a marker without code need no fixture file.

package testprog

import (
	"strings"
	"testing"
)

// TestParseExpectationsOrder checks that two markers in one file come back as two entries, in line order.
func TestParseExpectationsOrder(t *testing.T) {
	src := "package x\n\nfunc a() {\n\tx := 1 // gopherscope:expect cpu.hot_path\n\ty := 2 // gopherscope:expect mem.leak\n}\n"
	got, err := parseExpectations("x/main.go", src)
	if err != nil {
		t.Fatal(err)
	}
	want := []Expect{
		{Code: "cpu.hot_path", File: "x/main.go", Line: 4},
		{Code: "mem.leak", File: "x/main.go", Line: 5},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("parseExpectations = %+v; quer %+v", got, want)
	}
}

// TestParseExpectationsNoCode checks that a marker without a code is an error that names its line.
func TestParseExpectationsNoCode(t *testing.T) {
	_, err := parseExpectations("x/main.go", "package x\n\nvar a = 1 // gopherscope:expect   \n")
	if err == nil || !strings.Contains(err.Error(), "linha 3") {
		t.Fatalf("erro = %v; quer erro citando a linha 3", err)
	}
}
