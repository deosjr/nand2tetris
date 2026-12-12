package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sourceFile(t *testing.T, text string) *prelude {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.fs")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := readPrelude(path)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestRunSourceFile(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	if p := s.preludeProblem(); p != "" {
		t.Skipf("the prelude does not load: %s", p)
	}

	r := s.runSource(sourceFile(t, "\\ a comment\n3 5 +\n\n65 EMIT\n"), false)
	if r.Err != nil || r.ErrFlag != 0 {
		t.Fatalf("clean file: err %v, ERRFLAG %d", r.Err, r.ErrFlag)
	}
	if len(r.Stack) != 1 || r.Stack[0] != 8 || outputText(r.Output) != "A" {
		t.Errorf("clean file: stack %v, output %q; want [8] and \"A\"", r.Stack, outputText(r.Output))
	}

	// The line number is the one in the file, comment and blank lines included.
	r = s.runSource(sourceFile(t, "\\ a comment\n1 2\n\n3 NOSUCH 4\nALSO-NOT\n"), false)
	if r.ErrFlag != 2 {
		t.Errorf("two unknown words: ERRFLAG %d, want 2", r.ErrFlag)
	}
	if got := r.place(r.FirstErr); got != "line 4: 3 NOSUCH 4" {
		t.Errorf("first error placed at %q, want line 4", got)
	}
	r = s.runSource(sourceFile(t, "1\nNOSUCH\n2\n"), false)
	if got := r.place(r.FirstErr); got != "line 2: NOSUCH" {
		t.Errorf("unknown word last on its line placed at %q, want line 2", got)
	}

	var sb strings.Builder
	s.runSource(sourceFile(t, ": X 1\n"), false).report(&sb)
	if !strings.Contains(sb.String(), openDefinition) {
		t.Errorf("an unfinished definition is not mentioned:\n%s", sb.String())
	}
}

func TestRunSourcePlaceTwoPass(t *testing.T) {
	src := &prelude{Lines: []preludeLine{{Line: 2, Text: "AB"}, {Line: 5, Text: "CDE"}}}
	src.Text = preludeText(src.Lines)
	r := &fileRun{Source: src, TwoPass: true}
	tape := kernelTape(src.Text)
	want := map[string]string{
		"TARGET": "the line TARGET PASS1 that goes in front of the file",
		"PASS2":  "the line PASS2 between the two passes",
		"HOST":   "the line HOST that goes after the file",
	}
	for token, place := range want {
		if got := r.place(strings.Index(tape, token)); got != place {
			t.Errorf("%s placed at %q, want %q", token, got, place)
		}
	}
	first, second := strings.Index(tape, "CDE"), strings.LastIndex(tape, "CDE")
	if got := r.place(first + 2); got != "pass 1, line 5: CDE" {
		t.Errorf("first CDE placed at %q", got)
	}
	if got := r.place(second); got != "pass 2, line 5: CDE" {
		t.Errorf("second CDE placed at %q", got)
	}
	if got := r.place(strings.LastIndex(tape, "AB")); got != "pass 2, line 2: AB" {
		t.Errorf("second AB placed at %q", got)
	}
}

func TestGatherSource(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.fs"), filepath.Join(dir, "b.fs")
	os.WriteFile(a, []byte("\\ comment\n1 2\n"), 0o644)
	os.WriteFile(b, []byte("\n\n3 NOSUCH\n"), 0o644)

	src, err := gatherSource(": T 9 ; T", true, []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if want := ": T 9 ; T\n1 2\n3 NOSUCH\n"; src.Text != want {
		t.Errorf("text %q, want %q", src.Text, want)
	}
	r := &fileRun{Source: src}
	if got, want := r.place(strings.Index(src.Text, "NOSUCH")), b+" line 3: 3 NOSUCH"; got != want {
		t.Errorf("placed at %q, want %q", got, want)
	}
	if got := r.place(0); got != "input line 1: : T 9 ; T" {
		t.Errorf("placed at %q", got)
	}

	// One part alone needs no file name on its lines.
	src, _ = gatherSource("", false, []string{a})
	if got := (&fileRun{Source: src}).place(0); got != "line 2: 1 2" {
		t.Errorf("single file placed at %q", got)
	}
	if _, err := gatherSource("", false, []string{filepath.Join(dir, "none.fs")}); err == nil {
		t.Error("a missing file is not reported")
	}
}

func TestRunSourceStopsWhenTheStackIsFull(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	if p := s.preludeProblem(); p != "" {
		t.Skipf("the prelude does not load: %s", p)
	}
	numbers := func(n int) string {
		var sb strings.Builder
		for i := 1; i <= n; i++ {
			sb.WriteString(itoa(i) + "\n")
		}
		return sb.String()
	}
	if r := s.runSource(sourceFile(t, numbers(dataStackCells)), false); r.Err != nil || len(r.Stack) != dataStackCells {
		t.Errorf("a full stack is still fine: err %v, %d values", r.Err, len(r.Stack))
	}
	r := s.runSource(sourceFile(t, numbers(dataStackCells+40)), false)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "the data stack is full") {
		t.Fatalf("one push too many: err %v", r.Err)
	}
	if got, want := r.place(r.FirstErr), "line 257: 257"; got != want {
		t.Errorf("placed at %q, want %q", got, want)
	}
}

func TestRunSourceStopsWhenTheStackIsEmpty(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	if p := s.preludeProblem(); p != "" {
		t.Skipf("the prelude does not load: %s", p)
	}
	r := s.runSource(sourceFile(t, "1 2 +\n: EAT DROP DROP ;\n7\nEAT EAT\n9\n"), false)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "the data stack is empty") {
		t.Fatalf("a drop too many: err %v", r.Err)
	}
	if got, want := r.place(r.FirstErr), "line 4: EAT EAT"; got != want {
		t.Errorf("placed at %q, want %q", got, want)
	}
}
