package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// freeRun finds n consecutive cells, searching down from the top of page E,
// that the kernel neither assembles into nor uses as a stack or variable.
func freeRun(s *Scenario, n int) (uint16, bool) {
	free := func(a uint16) bool {
		if s.assembled(a) || a == 0xE60 { // E60 is the @ and ! test cell
			return false
		}
		for _, r := range s.Regions {
			if a >= r.Start && a <= r.End {
				return false
			}
		}
		return true
	}
	for start := 0xEFF - n + 1; start >= 0x200; start-- {
		ok := true
		for a := start; a < start+n; a++ {
			if !free(uint16(a)) {
				ok = false
				break
			}
		}
		if ok {
			return uint16(start), true
		}
	}
	return 0, false
}

// literalCell finds a data word in the source written as the bare number
// v, such as "0xE10", rather than as a reference to a label.
func literalCell(s *Scenario, v uint16) (listingLine, bool) {
	for _, l := range s.Listing {
		if strings.EqualFold(l.Text, fmt.Sprintf("0x%X", v)) {
			return l, true
		}
	}
	return listingLine{}, false
}

// The tooling must find system variables where the source puts them. This
// takes the real kernel, defines every system variable it still leaves to
// the defaults as a label at a new address, and checks that the scenario,
// the test runner and the memory view all follow.
func TestSysvarsFollowLabels(t *testing.T) {
	base, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	var move []string // names the source does not define itself
	for _, name := range forthSysvarOrder {
		if _, isDefault := forthSysvarDefaults[name]; !isDefault {
			continue
		}
		if _, defined := base.Labels[name]; defined {
			continue
		}
		// A variable whose address the source also spells out as a number
		// cannot move until that number becomes a {LABEL} reference.
		if l, pinned := literalCell(base, forthSysvarDefaults[name]); pinned {
			t.Logf("%s left at %03X: line %d holds its address as the literal %q; write 0x{%s} there to make it movable",
				name, forthSysvarDefaults[name], l.Line, l.Text, name)
			continue
		}
		move = append(move, name)
	}

	path := "asm/interpreter.asm"
	if len(move) > 0 {
		at, ok := freeRun(base, len(move)+forthWordBufSize)
		if !ok {
			t.Skip("no free block left to relocate the system variables into")
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		b.Write(src)
		fmt.Fprintf(&b, "\nORG %03X\n", at)
		wordbuf := false
		for _, name := range move {
			if name == "WORDBUF" {
				wordbuf = true // goes last: a label with room after it
				continue
			}
			fmt.Fprintf(&b, "%s:\n        0x0\n", name)
		}
		if wordbuf {
			b.WriteString("WORDBUF:\n")
		}
		path = filepath.Join(t.TempDir(), "moved.asm")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s, err := newForthScenario(path, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range move {
		if s.Sysvars[name] == forthSysvarDefaults[name] {
			t.Errorf("%s still at its default %03X after being defined as a label", name, s.Sysvars[name])
		}
	}
	for name, addr := range s.Sysvars {
		if l, ok := s.Labels[name]; ok && l != addr {
			t.Errorf("%s resolved to %03X, label is at %03X", name, addr, l)
		}
	}
	if s.Forth.ErrFlag != s.Sysvars["ERRFLAG"] {
		t.Errorf("ErrFlag %03X, ERRFLAG is at %03X", s.Forth.ErrFlag, s.Sysvars["ERRFLAG"])
	}

	// The runner reads ERRFLAG from the new place: clean exit, then error.
	stack, errFlag, _, err := runCase(s, "3 5 +")
	if err != nil || errFlag != 0 || len(stack) != 1 || stack[0] != 8 {
		t.Errorf(`"3 5 +": stack %v, ERRFLAG %d, err %v`, stack, errFlag, err)
	}
	if _, errFlag, _, err = runCase(s, "NOSUCHWORD"); err != nil || errFlag != 1 {
		t.Errorf(`"NOSUCHWORD": ERRFLAG %d, err %v; want 1`, errFlag, err)
	}

	// Every exercise that passes on the real kernel passes on the moved one.
	// When the source defines every variable itself, nothing was moved and
	// the two kernels are the same: TestExercises covers that already.
	if len(move) == 0 {
		t.Log("the source defines every system variable as a label: nothing to move")
	}
	for _, ex := range exercises {
		if len(move) == 0 || !ex.started(base) {
			continue
		}
		var before []exerciseResult // only worked out when a case fails
		for i, r := range ex.evaluate(s) {
			if r.Pass {
				continue
			}
			if before == nil {
				before = ex.evaluate(base)
			}
			if before[i].Pass {
				t.Errorf("%s case %q passes normally but fails with moved variables: %s", ex.Key, ex.Cases[i].Input, r.Message)
			}
		}
	}

	// The memory view marks each variable where it now lives.
	for name, addr := range s.Sysvars {
		found := false
		for _, r := range s.Regions {
			if r.Name == name && r.Start == addr && r.Class == "sysvar" {
				found = true
			}
		}
		if !found {
			t.Errorf("no sysvar region for %s at %03X", name, addr)
		}
	}
	for _, r := range legendRegions(s.Regions) {
		t.Logf("legend: %-28s %03X-%03X", r.Name, r.Start, r.End)
	}
}

// Stack bases come from the cells the outer loop initialises X7 and X8 from.
func TestStackBasesFollowSource(t *testing.T) {
	src := `PLUS:
        0x0
        0x1
        0x2B00
PLUS_CFA:
        BRB
DOCOL:
        BRB
RSP_INIT:
        0xC40
SP_INIT:
        0xD80
HEAD:
        0x{PLUS}
`
	path := filepath.Join(t.TempDir(), "k.asm")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := newForthScenario(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Forth.DSBase != 0xD80 || s.Forth.RSBase != 0xC40 {
		t.Errorf("stack bases %03X / %03X, want D80 / C40", s.Forth.DSBase, s.Forth.RSBase)
	}
	if s.Sysvars["ERRFLAG"] != forthSysvarDefaults["ERRFLAG"] {
		t.Errorf("ERRFLAG at %03X, want the default when the source has no label", s.Sysvars["ERRFLAG"])
	}
}

// OUT n must hand the output device the port register that was just
// loaded. The program runs from tape like the kernel: load 'H', send it to
// port 8, load 'I', send it, halt.
func TestOutputPortDeliversValue(t *testing.T) {
	src := []string{"LDM", "0x48", "OUT 8", "LDM", "0x49", "OUT 8", "HLT"}
	code, _, err := assembleSAP3Labeled(0, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &Scenario{Name: "out"}
	copy(s.Program[:], code)
	m := s.Boot()
	for ticks := 0; !m.cpu.Halted(); ticks++ {
		if ticks > 1_000_000 {
			t.Fatal("no HLT")
		}
		m.cpu.ClockTick()
	}
	if got := outputText(m.output.tape); got != "HI" {
		t.Errorf("output tape %q, want %q", got, "HI")
	}
}
