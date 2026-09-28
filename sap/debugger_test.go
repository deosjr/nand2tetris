package main

import (
	"strings"
	"testing"
)

func newTestDebugger(t *testing.T, input string) *debugger {
	t.Helper()
	s, err := newForthScenario("asm/interpreter.asm", input)
	if err != nil {
		t.Fatal(err)
	}
	return newDebugger(s)
}

func TestScenarioListingMatchesCode(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Listing) != s.codeSize {
		t.Fatalf("listing %d entries, code %d words", len(s.Listing), s.codeSize)
	}
	// every label must appear on the listing line at its address
	for name, addr := range s.Labels {
		if int(addr) >= s.codeSize {
			continue // trailing label
		}
		found := false
		for _, l := range s.Listing[addr].Labels {
			if l == name {
				found = true
			}
		}
		if !found {
			t.Errorf("label %s at %03X not on its listing line %v", name, addr, s.Listing[addr].Labels)
		}
	}
}

func TestDebuggerEntryAndDictionary(t *testing.T) {
	d := newTestDebugger(t, "7 DOUBLE")
	d.cmdEntry()
	if d.stop != "" {
		t.Fatalf("to entry stopped: %s", d.stop)
	}
	if got, want := d.pc(), d.scenario.Labels["OUTER"]; got != want {
		t.Fatalf("pc %03X, want OUTER %03X", got, want)
	}
	if !d.atBoundary() {
		t.Fatal("entry not at instruction boundary")
	}
	v := d.buildView()
	var names []string
	for _, e := range v.Dict {
		names = append(names, e.Name)
	}
	if got := strings.Join(names, " "); got != " DOUBLE EXIT DROP DUP +" {
		t.Errorf("dictionary order: %q", got)
	}
	for _, e := range v.Dict {
		if e.Name == "DOUBLE" && !e.Colon {
			t.Error("DOUBLE should be a colon word")
		}
		if e.Name == "DUP" && e.Colon {
			t.Error("DUP should be a primitive")
		}
	}
}

func TestDebuggerWordStepAndStacks(t *testing.T) {
	d := newTestDebugger(t, "7 DOUBLE")
	d.cmdEntry()
	// Each word step lands on I_LOOP or NEXT. Keep stepping until the
	// data stack holds 14, which means DOUBLE ran to completion.
	for i := 0; i < 20; i++ {
		d.cmdWord()
		v := d.buildView()
		if len(v.DStack) == 1 && v.DStack[0].Val == 14 {
			return
		}
		if d.halted() {
			t.Fatalf("halted after %d word steps, stack %v", i+1, v.DStack)
		}
	}
	t.Fatal("never saw 14 on the data stack")
}

func TestDebuggerBreakpointRunAndBack(t *testing.T) {
	d := newTestDebugger(t, "1 2 +")
	plus := d.scenario.Labels["PLUS_CFA"]
	d.cmdToggleBreakpoint(plus)
	d.cmdEntry()
	ticksAtEntry := d.ticks

	d.cmdRun()
	for d.running {
		d.poll()
	}
	if d.pc() != plus {
		t.Fatalf("stopped at %03X (%s), want breakpoint at %03X", d.pc(), d.stop, plus)
	}
	v := d.buildView()
	if len(v.DStack) != 2 || v.DStack[0].Val != 1 || v.DStack[1].Val != 2 {
		t.Fatalf("stack at breakpoint: %+v", v.DStack)
	}

	d.cmdBack()
	if d.ticks != ticksAtEntry {
		t.Fatalf("back replayed to %d, want %d", d.ticks, ticksAtEntry)
	}
	if d.pc() != d.scenario.Labels["OUTER"] {
		t.Fatalf("after back pc %03X", d.pc())
	}

	// run to completion: breakpoint again, then halt
	d.cmdToggleBreakpoint(plus)
	d.cmdRun()
	for d.running {
		d.poll()
	}
	if !d.halted() {
		t.Fatalf("not halted: %s", d.stop)
	}
	v = d.buildView()
	if len(v.DStack) != 1 || v.DStack[0].Val != 3 {
		t.Fatalf("final stack %+v", v.DStack)
	}
}

func TestDebuggerTickAndInstruction(t *testing.T) {
	d := newTestDebugger(t, "")
	d.cmdTick()
	if d.ticks != 1 || d.atBoundary() {
		t.Fatalf("after one tick: ticks=%d boundary=%v", d.ticks, d.atBoundary())
	}
	d.cmdStep()
	if d.ticks != 6 || !d.atBoundary() {
		t.Fatalf("after step: ticks=%d boundary=%v", d.ticks, d.atBoundary())
	}
	d.cmdBack()
	d.cmdBack()
	if d.ticks != 0 || len(d.history) != 0 {
		t.Fatalf("after two backs: ticks=%d history=%d", d.ticks, len(d.history))
	}
}
