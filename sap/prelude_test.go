package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePrelude(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "prelude.fs")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func preludeScenario(t *testing.T, text, input string) *Scenario {
	t.Helper()
	s, err := newForthScenarioWith("asm/interpreter.asm", writePrelude(t, text), input)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const testPrelude = `\ squares

: SQ DUP * ;
   \ an indented comment
: QUAD SQ SQ ;
`

func TestPreludeLoader(t *testing.T) {
	p, err := readPrelude(writePrelude(t, testPrelude))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Lines) != 2 || p.Lines[0].Line != 3 || p.Lines[1].Line != 5 {
		t.Fatalf("lines %+v, want the two definitions from file lines 3 and 5", p.Lines)
	}
	if want := ": SQ DUP * ;\n: QUAD SQ SQ ;\n"; p.Text != want {
		t.Errorf("tape text %q, want %q", p.Text, want)
	}
	if !p.defines("SQ") || !p.defines("QUAD") || p.defines("DUP") {
		t.Error("defines should be true for SQ and QUAD only")
	}

	missing, err := readPrelude(filepath.Join(t.TempDir(), "none.fs"))
	if err != nil || missing.Text != "" {
		t.Errorf("a missing file should be an empty prelude, got %q, %v", missing.Text, err)
	}
}

// Words defined in the prelude are in the dictionary by the time the
// machine reaches the input.
func TestPreludeRunsBeforeInput(t *testing.T) {
	s := preludeScenario(t, testPrelude, "")
	if p := s.preludeProblem(); p != "" {
		t.Fatalf("prelude problem: %s", p)
	}
	stack, errFlag, _, err := runCase(s, "3 QUAD")
	if err != nil || errFlag != 0 || len(stack) != 1 || stack[0] != 81 {
		t.Errorf(`"3 QUAD": stack %v, ERRFLAG %d, err %v; want [81]`, stack, errFlag, err)
	}
	// and without the prelude the same word is unknown
	bare, err := newForthScenarioWith("asm/interpreter.asm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, errFlag, _, _ := runCase(bare, "3 QUAD"); errFlag == 0 {
		t.Error("QUAD should be unknown without the prelude")
	}
}

func TestPreludeProblems(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"unknown word", ": SQ DUP * ;\n\\ comment\n: BAD NOSUCHWORD ;\n: QUAD SQ SQ ;\n", "line 3 (: BAD NOSUCHWORD ;)"},
		{"leaves a value", ": SQ DUP * ;\n5\n", "leaves [5] on the stack"},
		{"unfinished", ": SQ DUP *\n", "a ; is missing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := preludeScenario(t, tc.text, "")
			p := s.preludeProblem()
			if !strings.Contains(p, tc.want) {
				t.Errorf("problem %q, want it to mention %q", p, tc.want)
			}
			// every exercise case reports the prelude, not a confusing symptom
			r := exerciseCase{Input: "1 2 +", WantStack: []uint16{3}}.evaluate(s)
			if r.Pass || !strings.Contains(r.Message, "the prelude does not load") {
				t.Errorf("case result %+v, want a prelude message", r)
			}
		})
	}
}

// An exercise that names prelude words is started once the file defines them.
func TestExerciseStartedByPrelude(t *testing.T) {
	ex := exercise{Key: "X", Prelude: []string{"QUAD"}}
	if !ex.started(preludeScenario(t, testPrelude, "")) {
		t.Error("QUAD is defined in the prelude, the exercise should count as started")
	}
	if ex.started(preludeScenario(t, ": SQ DUP * ;\n", "")) {
		t.Error("QUAD is not defined, the exercise should not count as started")
	}
}

// "past prelude" stops with the prelude read, its words defined, and the
// first token of the input still unread.
func TestDebuggerPastPrelude(t *testing.T) {
	s := preludeScenario(t, testPrelude, "3 QUAD")
	d := newDebugger(s)
	d.cmdPrelude()
	if d.stop != "" {
		t.Fatalf("past prelude stopped: %s", d.stop)
	}
	if got, want := d.pc(), s.Labels["I_LOOP"]; got != want {
		t.Fatalf("pc %03X, want I_LOOP %03X", got, want)
	}
	v := d.buildView()
	if v.PreludeHead != len(s.Prelude.Text) {
		t.Errorf("prelude read up to %d of %d", v.PreludeHead, len(s.Prelude.Text))
	}
	if v.InputHead > 1 {
		t.Errorf("input head %d: tokens of the input were already read", v.InputHead)
	}
	if len(v.DStack) != 0 {
		t.Errorf("stack %v, want empty before the input runs", v.DStack)
	}
	found := false
	for _, e := range v.Dict {
		found = found || e.Name == "QUAD"
	}
	if !found {
		t.Error("QUAD is not in the dictionary after the prelude")
	}

	// from here the input runs as usual
	for i := 0; i < 50 && !d.halted(); i++ {
		d.cmdWord()
	}
	v = d.buildView()
	if !d.halted() || len(v.DStack) != 1 || v.DStack[0].Val != 81 {
		t.Errorf("after running the input: halted %v, stack %v; want [81]", d.halted(), v.DStack)
	}

	// without a prelude the command stops the first time the loop is reached
	bare, err := newForthScenarioWith("asm/interpreter.asm", "", "7")
	if err != nil {
		t.Fatal(err)
	}
	d = newDebugger(bare)
	d.cmdPrelude()
	if d.pc() != bare.Labels["I_LOOP"] || len(d.buildView().DStack) != 0 {
		t.Errorf("no prelude: pc %03X, want I_LOOP with an empty stack", d.pc())
	}
}
