package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestExercises is the artifact for the Forth exercises: each exercise
// in `exercises` becomes a subtest. Exercises you have not started are
// skipped, and the first one prints its explanation, so
//
//	go test -run TestExercises -v
//
// always shows what to build next and whether what you built works.
func TestExercises(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatalf("assembling kernel: %v", err)
	}
	t.Logf("kernel: %d words, dictionary: %s", s.codeSize, dictionaryNames(s))
	if n := len(s.Prelude.Lines); n > 0 {
		t.Logf("prelude: %d lines from %s", n, s.Prelude.name())
		if p := s.preludeProblem(); p != "" {
			t.Errorf("the prelude does not load, so every exercise below fails: %s", p)
		}
	}

	shown := false
	for _, ex := range exercises {
		ex := ex
		t.Run(ex.Key, func(t *testing.T) {
			if !ex.started(s) {
				if !shown {
					shown = true
					t.Skipf("NEXT UP: %s\n%s\n", ex.Title, exerciseText(ex))
				}
				t.Skipf("not started: %s (needs %s)", ex.Title, needs(ex))
			}
			if ex.Worked {
				t.Logf("worked example: %s", ex.Title)
			}
			for _, r := range ex.evaluate(s) {
				if r.Pass {
					line := fmt.Sprintf("%-40q ok  stack %v", r.Input, r.GotStack)
					if r.GotOut != "" {
						line += fmt.Sprintf("  printed %q", r.GotOut)
					}
					t.Log(line)
					continue
				}
				t.Errorf("%-40q %s", r.Input, r.Message)
			}
		})
	}
}

func exerciseText(ex exercise) string {
	var b strings.Builder
	b.WriteString("\nGOAL\n  " + ex.Goal + "\n\n")
	b.WriteString("WHAT\n" + indent(ex.Explain) + "\n\n")
	b.WriteString("HOW ON SAP3\n" + indent(ex.Hints) + "\n\n")
	b.WriteString("PICTURE\n" + indent(ex.Diagram) + "\n\n")
	b.WriteString("CASES (input -> expected; \\n in an input is a newline)\n")
	for _, c := range ex.Cases {
		b.WriteString("  " + showInput(c.Input) + "  ->  " + c.wantText() + "\n")
	}
	b.WriteString("\nIn the debugger: go run . -web localhost:8093 and pick this exercise.\n")
	return b.String()
}

func needs(ex exercise) string {
	parts := []string{}
	if len(ex.Words) > 0 {
		parts = append(parts, "words "+strings.Join(ex.Words, " "))
	}
	if len(ex.Labels) > 0 {
		parts = append(parts, "labels "+strings.Join(ex.Labels, " "))
	}
	if len(ex.Prelude) > 0 {
		parts = append(parts, "definitions in "+strings.ReplaceAll(forthToolsPath(), pathListSep, " or ")+" of "+strings.Join(ex.Prelude, " "))
	}
	if ex.Kernel {
		parts = append(parts, "the file "+forthKernelPath)
	}
	return strings.Join(parts, ", ")
}

func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n")
}

func dictionaryNames(s *Scenario) string {
	var names []string
	for _, e := range scenarioDictionary(s) {
		if e.Name != "" {
			names = append(names, e.Name)
		}
	}
	return strings.Join(names, " ")
}

// Every exercise must be able to tell "not started" from "started", or it
// would run and fail before any work has been done on it.
func TestExerciseTable(t *testing.T) {
	seen := map[string]bool{}
	for i, ex := range exercises {
		if ex.Key == "" || seen[ex.Key] {
			t.Errorf("exercise %d: key %q is empty or used twice", i+1, ex.Key)
		}
		seen[ex.Key] = true
		if len(ex.Words) == 0 && len(ex.Labels) == 0 && len(ex.Prelude) == 0 && !ex.Kernel {
			t.Errorf("%s: no Words, Labels, Prelude or Kernel, so it always counts as started", ex.Key)
		}
		if ex.Goal == "" || ex.Explain == "" || ex.Hints == "" || ex.Diagram == "" || len(ex.Cases) == 0 {
			t.Errorf("%s: goal, explanation, hints, picture and cases are all required", ex.Key)
		}
		for _, c := range ex.Cases {
			if c.Custom != nil && c.Expect == "" {
				t.Errorf("%s: custom case %q does not say what it expects", ex.Key, c.Input)
			}
			if c.WantStack == nil && c.WantOut == "" && c.WantErr == 0 && c.Check == nil && c.Custom == nil {
				t.Errorf("%s: case %q checks nothing", ex.Key, c.Input)
			}
		}
	}
}

func TestInputOneLineForm(t *testing.T) {
	in := "1 FOO\n2 BAR\n3"
	if got := showInput(in); got != `1 FOO\n2 BAR\n3` {
		t.Errorf("showInput = %q", got)
	}
	if got := parseInput(showInput(in)); got != in {
		t.Errorf("round trip = %q", got)
	}
	c := exerciseCase{WantStack: []uint16{9}, WantOut: "42 ", WantErr: 1}
	if got, want := c.wantText(), `[9], prints "42 ", ERRFLAG 1`; got != want {
		t.Errorf("wantText = %q, want %q", got, want)
	}
}

// A definition in progress may be hidden in two ways, and the checks for
// the : and compile-mode exercises have to find its header in both.
func TestHeaderOfFindsHiddenWords(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	head, dp := s.Labels[s.Forth.HeadLabel], s.Labels["DP"]
	build := func(link uint16, smudge bool) (*bootedMachine, uint16) {
		m := s.Boot()
		mem := &m.cpu.RAM.mem
		copy(mem[:], s.Program[:])
		at := mem[dp]
		mem[at] = mem[head]
		mem[at+1] = 3
		if smudge {
			mem[at+1] |= 0x4000
		}
		copy(mem[at+2:], packName("FOO"))
		mem[dp] = at + 5
		if link != 0 {
			mem[head] = at
		}
		return m, at
	}

	// smudge: linked in, bit 14 of LEN set
	m, at := build(1, true)
	if _, err := findWord(s, m, "FOO"); err == nil {
		t.Error("a smudged word should not count as findable")
	}
	if e, err := headerOf(s, m, "FOO"); err != nil || e.Addr != at || !e.Hidden {
		t.Errorf("smudged: headerOf = %+v, %v; want the header at %03X", e, err, at)
	}
	if _, err := findWord(s, m, "DUP"); err != nil {
		t.Errorf("the chain behind a smudged word must still be walked: %v", err)
	}

	// reveal: built below DP, not linked in
	m, at = build(0, false)
	if _, err := findWord(s, m, "FOO"); err == nil {
		t.Error("an unlinked word should not count as findable")
	}
	if e, err := headerOf(s, m, "FOO"); err != nil || e.Addr != at || e.CFA != at+4 {
		t.Errorf("unlinked: headerOf = %+v, %v; want the header at %03X", e, err, at)
	}
	if _, err := headerOf(s, m, "NOPE"); err == nil {
		t.Error("headerOf should fail for a name with no header")
	}
}

// Once QUIT exists, the session can be handed to the interpreter written
// in Forth. This runs the cases of every earlier exercise that way: the
// same inputs with QUIT in front. Stack, output and error count have to
// come out as they do under the assembly loop.
func TestExercisesUnderQuit(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatalf("assembling kernel: %v", err)
	}
	failed, ran := exercisesUnderQuit(s)
	if ran == 0 {
		t.Skipf("not started: needs QUIT (exercise %d)", exerciseNumber("QUIT"))
	}
	for _, f := range failed {
		t.Error(f)
	}
	t.Logf("%d cases of the earlier exercises pass with the Forth interpreter in charge", ran-len(failed))
}

// exercisesUnderQuit returns a line for every case that comes out
// differently with QUIT in front, and the number of cases it ran.
// exerciseNumber is the position of an exercise in the table, counting
// from 1, or 0 if there is none with that key.
func exerciseNumber(key string) int {
	for i := range exercises {
		if exercises[i].Key == key {
			return i + 1
		}
	}
	return 0
}

func exercisesUnderQuit(s *Scenario) (failed []string, ran int) {
	quit := exerciseByKey("QUIT")
	if quit == nil || !quit.started(s) || s.preludeProblem() != "" {
		return nil, 0
	}
	for _, ex := range exercises {
		if ex.Key == "QUIT" {
			break
		}
		if !ex.started(s) {
			continue
		}
		for _, c := range ex.Cases {
			if c.Custom != nil {
				continue
			}
			ran++
			in := "QUIT " + c.Input
			stack, errFlag, m, err := runCase(s, in)
			var problem string
			switch {
			case err != nil:
				problem = err.Error()
			case errFlag != c.WantErr:
				problem = fmt.Sprintf("ERRFLAG %d, want %d", errFlag, c.WantErr)
			case c.WantStack != nil && fmt.Sprint(stack) != fmt.Sprint(c.WantStack):
				problem = fmt.Sprintf("stack %v, want %v", stack, c.WantStack)
			case c.WantOut != "" && outputText(m.output.tape) != c.WantOut:
				problem = fmt.Sprintf("printed %q, want %q", outputText(m.output.tape), c.WantOut)
			}
			if problem != "" {
				failed = append(failed, fmt.Sprintf("%s %q: %s", ex.Key, showInput(in), problem))
			}
		}
	}
	return failed, ran
}

// A program that runs data as code can meet a bit pattern the simulator
// has no instruction for. That has to come out as a failing case with a
// message, not as a crash of the test run.
func TestInvalidInstructionIsReported(t *testing.T) {
	s, err := newForthScenarioWith("asm/interpreter.asm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	local := *s
	local.Program[s.Labels[s.Forth.EntryLabel]] = 0xF2A0 // XCH 10: there is no X10
	_, _, _, err = runToHalt(s, local.Boot(), 0xDEAD)
	if err == nil || !strings.Contains(err.Error(), "invalid instruction") {
		t.Errorf("err = %v, want a report of an invalid instruction", err)
	}
}
