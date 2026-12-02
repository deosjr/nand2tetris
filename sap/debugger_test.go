package main

import (
	"testing"
)

// newTestDebugger boots the kernel without the prelude. These tests are
// about the debugger and count steps from the entry point, so they must not
// change as forth/prelude.fs grows. prelude_test.go covers the debugger with
// a prelude loaded.
func newTestDebugger(t *testing.T, input string) *debugger {
	t.Helper()
	s, err := newForthScenarioWith("asm/interpreter.asm", "", input)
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
	byAddr := map[uint16]listingLine{}
	for _, l := range s.Listing {
		if _, dup := byAddr[l.Addr]; dup {
			t.Fatalf("address %03X appears twice in the listing", l.Addr)
		}
		if !s.assembled(l.Addr) {
			t.Errorf("listing address %03X is outside every segment %v", l.Addr, s.Segments)
		}
		byAddr[l.Addr] = l
	}
	// A label on assembled code appears on the listing line at its address.
	// Labels that only mark a position (end of a block, before an ORG) have
	// no line of their own.
	for name, addr := range s.Labels {
		l, ok := byAddr[addr]
		if !ok {
			continue
		}
		found := false
		for _, n := range l.Labels {
			if n == name {
				found = true
			}
		}
		if !found && s.assembled(addr) && len(l.Labels) > 0 {
			t.Errorf("label %s at %03X not on its listing line %v", name, addr, l.Labels)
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
	// The dictionary grows as exercises are completed, so check its shape
	// rather than an exact word list: + is the oldest entry at address 0
	// and every entry is named. The one exception is an empty sentinel
	// entry at the head of the chain, which the kernel may or may not have.
	if len(v.Dict) < 3 {
		t.Fatalf("dictionary has %d entries", len(v.Dict))
	}
	if last := v.Dict[len(v.Dict)-1]; last.Name != "+" || last.Addr != 0 {
		t.Errorf("oldest entry should be + at address 0, got %q at %03X", last.Name, last.Addr)
	}
	for _, e := range v.Dict[1:] {
		if e.Name == "" {
			t.Errorf("unnamed entry at %03X in the middle of the chain", e.Addr)
		}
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
