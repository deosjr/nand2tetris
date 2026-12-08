package main

import (
	"os"
	"path/filepath"
	"reflect"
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
	stack, errFlag, _, err := runCold(s, "3 QUAD")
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

// The exercise cases do not compile the prelude again each time. They
// start from the memory it left behind. That shortcut must be invisible:
// for any input, the stack, the error count and the output have to match
// a machine that read the prelude from the tape.
func TestWarmStartMatchesColdBoot(t *testing.T) {
	// The prelude prints while loading, so the output prefix is covered too.
	text := testPrelude + "42 EMIT\n"
	s := preludeScenario(t, text, "")
	if p := s.preludeProblem(); p != "" {
		t.Fatalf("prelude problem: %s", p)
	}
	if _, _, ok := s.warmStart(); !ok {
		t.Fatal("no warm start for a clean prelude")
	}
	inputs := []string{
		"",
		"3 QUAD",
		"3 QUAD .",
		": T QUAD 1 + ; 2 T T",
		"1 NOSUCHWORD\n2",
		"1 2 NOSUCHWORD 3\n4 ANOTHER",
		": T 1 NOSUCHWORD ;\n7",
	}
	for _, in := range inputs {
		ws, we, wm, werr := runCase(s, in)
		cs, ce, cm, cerr := runCold(s, in)
		if (werr == nil) != (cerr == nil) {
			t.Errorf("%q: warm err %v, cold err %v", in, werr, cerr)
			continue
		}
		wout, cout := outputText(wm.output.tape), outputText(cm.output.tape)
		if !reflect.DeepEqual(ws, cs) || we != ce || wout != cout {
			t.Errorf("%q: warm stack %v ERRFLAG %d printed %q; cold stack %v ERRFLAG %d printed %q",
				in, ws, we, wout, cs, ce, cout)
		}
		// Everything the two machines built must be the same as well.
		for _, name := range []string{s.Forth.HeadLabel, "DP", "STATE"} {
			if a, ok := s.Labels[name]; ok && wm.cpu.RAM.mem[a] != cm.cpu.RAM.mem[a] {
				t.Errorf("%q: %s is %03X warm, %03X cold", in, name, wm.cpu.RAM.mem[a], cm.cpu.RAM.mem[a])
			}
		}
	}
}

// A prelude that does not load gets no warm start, so its problem is
// reported and nothing runs on a half-built dictionary.
func TestNoWarmStartForBrokenPrelude(t *testing.T) {
	s := preludeScenario(t, ": BAD NOSUCHWORD ;\n", "")
	if _, _, ok := s.warmStart(); ok {
		t.Error("warm start offered for a prelude with an error")
	}
	bare, err := newForthScenarioWith("asm/interpreter.asm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := bare.warmStart(); ok {
		t.Error("warm start offered without a prelude")
	}
}

// A definition whose ; never takes effect is reported at the line where it
// starts, even though no single line fails by itself.
func TestPreludeOpenDefinitionNamesItsLine(t *testing.T) {
	// Line 3 is compiled into OPEN without complaint, so nothing errors.
	s := preludeScenario(t, ": SQ DUP * ;\n: OPEN 1 2\nSQ SQ\n", "")
	p := s.preludeProblem()
	if !strings.Contains(p, "line 2 (: OPEN 1 2)") || !strings.Contains(p, "inside a definition") {
		t.Errorf("problem = %q, want it to name line 2 as an open definition", p)
	}
	// A definition that spans lines and is closed is fine.
	s = preludeScenario(t, ": SQ\n  DUP *\n;\n", "")
	if p := s.preludeProblem(); p != "" {
		t.Errorf("multi-line definition: %q", p)
	}
}

func TestPreludeDefinesSkipsComments(t *testing.T) {
	write := func(text string) *prelude {
		p, err := readPrelude(writePrelude(t, text))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// Before ( is defined, a bracket is just a token.
	p := write(": A 1 ;\n")
	if !p.defines("A") || p.defines("B") {
		t.Error("plain definition not recognised")
	}
	p = write(": ( BEGIN KEY 41 = UNTIL ; IMMEDIATE\n: A ( like : B does ) 1 ;\n( : C 2 ; )\n: D ( n -- n)DUP ;\n: E 5 ;\n")
	for name, want := range map[string]bool{"(": true, "A": true, "B": false, "C": false, "D": true, "E": true} {
		if got := p.defines(name); got != want {
			t.Errorf("defines(%q) = %v, want %v", name, got, want)
		}
	}
}

// A word that an exercise first asks for in assembly may move to the
// prelude later. Its exercise must keep running.
func TestExerciseWordsMayLiveInThePrelude(t *testing.T) {
	ex := exercise{Words: []string{"NOSUCHWORDINKERNEL"}}
	bare, err := newForthScenarioWith("asm/interpreter.asm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if ex.started(bare) {
		t.Fatal("started without the word anywhere")
	}
	s := preludeScenario(t, ": NOSUCHWORDINKERNEL 1 ;\n", "")
	if !ex.started(s) {
		t.Error("not started although the prelude defines the word")
	}
}

// The line at fault is found in the one run that loads the prelude, also
// when the trouble is a hang or a stack underflow, where there is no
// error count to go by.
func TestPreludeProblemLineFromOneRun(t *testing.T) {
	// BEGIN and UNTIL as in the real prelude, so the cases start at line 3.
	const head = ": BEGIN HERE ; IMMEDIATE\n: UNTIL ['] 0BRANCH , , ; IMMEDIATE\n"
	cases := []struct{ name, text, want string }{
		{"hang", ": SQ DUP * ;\n: SPIN BEGIN 0 UNTIL ;\nSPIN\n: QUAD SQ SQ ;\n", "line 5 (SPIN)"},
		{"underflow", ": SQ DUP * ;\nDROP\n: QUAD SQ SQ ;\n", "line 4 (DROP)"},
		{"unknown word, last on its line", ": SQ DUP * ;\n5 NOSUCHWORD\n: QUAD SQ SQ ;\n", "line 4 (5 NOSUCHWORD)"},
		{"the first of two errors is the one named", "FIRSTBAD\n: SQ DUP * ;\nSECONDBAD\n", "line 3 (FIRSTBAD)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := preludeScenario(t, head+tc.text, "").preludeProblem()
			if !strings.Contains(p, tc.want) {
				t.Errorf("problem %q, want it to mention %q", p, tc.want)
			}
		})
	}
}

// The prelude may be a list of files: the language first, then tools such
// as the assembler. A file that is not there counts as empty.
func TestPreludeFromSeveralFiles(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "prelude.fs"), filepath.Join(dir, "assembler.fs")
	if err := os.WriteFile(first, []byte("\\ the language\n: TWO 2 ;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := readPrelude(first + pathListSep + second)
	if err != nil {
		t.Fatal(err)
	}
	if p.Text != ": TWO 2 ;\n" {
		t.Errorf("with the second file missing: text %q", p.Text)
	}

	if err := os.WriteFile(second, []byte("\n: FOUR TWO TWO + ;\nNOSUCH\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := newForthScenarioWith("asm/interpreter.asm", first+pathListSep+second, "FOUR")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Prelude.defines("TWO") || !s.Prelude.defines("FOUR") {
		t.Error("definitions from both files should count")
	}
	problem := s.preludeProblem()
	if want := second + " line 3 (NOSUCH)"; !strings.HasPrefix(problem, want) {
		t.Errorf("problem %q, want it to start with %q", problem, want)
	}

	if err := os.WriteFile(second, []byte("\n: FOUR TWO TWO + ;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err = newForthScenarioWith("asm/interpreter.asm", first+pathListSep+second, "")
	if err != nil {
		t.Fatal(err)
	}
	if stack, _, _, err := runCase(s, "FOUR"); err != nil || len(stack) != 1 || stack[0] != 4 {
		t.Errorf("FOUR gives %v, %v; want [4]", stack, err)
	}
}
