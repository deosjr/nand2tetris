package main

import (
	"fmt"
	"sort"
	"sync"
)

// debugger drives a scenario's machine tick by tick. It is the
// transport-independent core of the web debugger: every command
// records the tick count it started at so "back" can replay.
//
// The machine is deterministic and all input comes from tapes, so
// stepping backwards is implemented by rebooting and replaying.
type debugger struct {
	mu          sync.Mutex
	scenario    *Scenario
	m           *bootedMachine
	ticks       int
	history     []int // tick count before each command
	prevMem     [4096]uint16
	breakpoints map[uint16]bool
	running     bool
	page        int // memory page shown; -1 follows the PC
	stop        string
	asmError    string // last reassemble failure, if any
	exercise    string // selected exercise key
	results     map[string][]exerciseResult
}

const (
	runChunkTicks = 60_000    // ticks per poll while running
	stepCapTicks  = 4_000_000 // safety cap for word/entry steps
)

func newDebugger(s *Scenario) *debugger {
	d := &debugger{scenario: s, breakpoints: map[uint16]bool{}, page: -1, results: map[string][]exerciseResult{}}
	d.reboot()
	return d
}

func (d *debugger) reboot() {
	d.m = d.scenario.Boot()
	d.ticks = 0
	d.history = nil
	d.running = false
	d.stop = ""
	d.prevMem = d.m.cpu.RAM.mem
}

// begin records the state before a command, for diffing and for back.
func (d *debugger) begin() {
	d.history = append(d.history, d.ticks)
	d.prevMem = d.m.cpu.RAM.mem
	d.stop = ""
}

func (d *debugger) halted() bool { return d.m.cpu.Halted() }
func (d *debugger) pc() uint16   { return d.m.cpu.S.Current() }

// atBoundary reports whether the next tick starts a new instruction (T0).
func (d *debugger) atBoundary() bool { return d.m.cpu.Ring.t == 0 }

func (d *debugger) tick() {
	if d.halted() {
		return
	}
	if err := safeTick(d.m); err != nil {
		d.m.cpu.Halt = true
		d.stop = err.Error()
		return
	}
	d.ticks++
}

// instruction advances to the next instruction boundary.
func (d *debugger) instruction() {
	for {
		d.tick()
		if d.atBoundary() || d.halted() {
			return
		}
	}
}

// runUntil executes instructions until stop returns true (checked at
// every boundary after at least one instruction), the machine halts,
// or maxTicks have elapsed. It reports why it stopped.
func (d *debugger) runUntil(stop func() bool, maxTicks int) string {
	start := d.ticks
	for {
		d.instruction()
		switch {
		case d.halted():
			return "halted"
		case d.atBoundary() && stop():
			return ""
		case d.ticks-start >= maxTicks:
			return fmt.Sprintf("stopped after %d ticks", d.ticks-start)
		}
	}
}

func (d *debugger) labelAddrs(names []string) map[uint16]bool {
	out := map[uint16]bool{}
	for _, n := range names {
		if a, ok := d.scenario.Labels[n]; ok {
			out[a] = true
		}
	}
	return out
}

// Commands. Each takes the lock and records history.

func (d *debugger) cmdTick() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.begin()
	if d.halted() {
		d.stop = "halted"
		return
	}
	d.tick()
}

func (d *debugger) cmdStep() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.begin()
	if d.halted() {
		d.stop = "halted"
		return
	}
	d.instruction()
}

// cmdWord runs until the kernel is about to dispatch the next Forth
// word, i.e. the PC reaches one of the scenario's word-step labels.
func (d *debugger) cmdWord() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.begin()
	var targets map[uint16]bool
	if d.scenario.Forth != nil {
		targets = d.labelAddrs(d.scenario.Forth.WordStepLabels)
	}
	if len(targets) == 0 {
		d.instruction()
		return
	}
	d.stop = d.runUntil(func() bool { return targets[d.pc()] }, stepCapTicks)
}

// cmdEntry runs past the bootloader to the kernel's entry label.
func (d *debugger) cmdEntry() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.begin()
	if d.scenario.Forth == nil {
		return
	}
	entry, ok := d.scenario.Labels[d.scenario.Forth.EntryLabel]
	if !ok {
		d.stop = "no entry label"
		return
	}
	d.stop = d.runUntil(func() bool { return d.pc() == entry }, stepCapTicks)
}

// cmdPrelude runs until the machine has read the whole prelude and is at
// the top of the outer loop, about to read the first token of the input.
// Without a prelude that is the first time the outer loop is reached.
func (d *debugger) cmdPrelude() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.begin()
	if d.scenario.Forth == nil {
		return
	}
	loop, ok := d.scenario.Labels[d.scenario.Forth.LoopLabel]
	if !ok {
		d.stop = "no outer loop label"
		return
	}
	// The tape reader runs one character ahead of the machine, so once the
	// last prelude character has been consumed its head is past the prelude.
	d.stop = d.runUntil(func() bool {
		return d.pc() == loop && d.m.tokens.position() > d.m.preludeLen
	}, stepCapTicks)
}

func (d *debugger) cmdRun() {
	d.mu.Lock()
	d.begin()
	d.running = !d.halted()
	d.mu.Unlock()
	d.poll()
}

func (d *debugger) cmdPause() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.running = false
	d.stop = "paused"
}

// poll advances a running machine by one chunk, stopping at a
// breakpoint or halt. It is a no-op when not running.
func (d *debugger) poll() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.running {
		return
	}
	d.prevMem = d.m.cpu.RAM.mem
	why := d.runUntil(func() bool { return d.breakpoints[d.pc()] }, runChunkTicks)
	switch why {
	case "":
		d.running = false
		d.stop = fmt.Sprintf("breakpoint at %03X", d.pc())
	case "halted":
		d.running = false
		d.stop = why
	default:
		// chunk exhausted, keep running
	}
}

func (d *debugger) cmdReset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reboot()
}

// cmdBack undoes the last command by replaying from a fresh boot.
func (d *debugger) cmdBack() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.history) == 0 {
		return
	}
	target := d.history[len(d.history)-1]
	history := d.history[:len(d.history)-1]
	d.reboot()
	for d.ticks < target && !d.halted() {
		d.tick()
	}
	d.history = history
	d.prevMem = d.m.cpu.RAM.mem
	d.stop = fmt.Sprintf("replayed to tick %d", target)
}

func (d *debugger) cmdToggleBreakpoint(addr uint16) {
	d.mu.Lock()
	defer d.mu.Unlock()
	addr &= 0xFFF
	if d.breakpoints[addr] {
		delete(d.breakpoints, addr)
	} else {
		d.breakpoints[addr] = true
	}
}

func (d *debugger) cmdPage(page int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if page < -1 || page > 15 {
		page = -1
	}
	d.page = page
}

// cmdInput replaces the token input and reboots.
func (d *debugger) cmdInput(input string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.scenario.Input = input
	d.reboot()
}

// cmdReassemble re-reads the kernel source and the prelude, keeps the
// current input and breakpoints, and reboots. On an assembly error the old
// kernel stays.
func (d *debugger) cmdReassemble() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.scenario.asmPath == "" {
		d.asmError = "scenario has no source file"
		return
	}
	preludePath := ""
	if d.scenario.Prelude != nil {
		preludePath = d.scenario.Prelude.Path
	}
	s, err := newForthScenarioWith(d.scenario.asmPath, preludePath, d.scenario.Input)
	if err != nil {
		d.asmError = err.Error()
		return
	}
	if err := s.loadKernel(d.scenario.kernelPath); err != nil {
		d.asmError = err.Error()
		return
	}
	d.asmError = ""
	d.scenario = s
	d.results = map[string][]exerciseResult{}
	d.reboot()
	d.stop = fmt.Sprintf("reassembled: %d words", s.codeSize)
	if n := len(s.Prelude.Lines); n > 0 {
		d.stop += fmt.Sprintf(", prelude: %d lines", n)
	}
}

// cmdExercise selects an exercise and loads its first case as input.
func (d *debugger) cmdExercise(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	ex := exerciseByKey(key)
	if ex == nil {
		d.exercise = ""
		return
	}
	d.exercise = key
	if len(ex.Cases) > 0 && ex.Cases[0].Custom == nil {
		d.scenario.Input = ex.Cases[0].Input
	}
	d.reboot()
}

// cmdCheck runs the cases of the selected exercise (or all exercises)
// on fresh machines and caches the results.
func (d *debugger) cmdCheck(all bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, ex := range exercises {
		if !all && ex.Key != d.exercise {
			continue
		}
		if !ex.started(d.scenario) {
			delete(d.results, ex.Key)
			continue
		}
		d.results[ex.Key] = ex.evaluate(d.scenario)
	}
}

func (d *debugger) sortedBreakpoints() []uint16 {
	out := make([]uint16, 0, len(d.breakpoints))
	for a := range d.breakpoints {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
