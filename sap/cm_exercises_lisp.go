package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/deosjr/nand2tetris/cm"
)

// Running a Lisp on a SAP3 with a pair memory, alone (set 10) or joined
// to a sequencer SAP3 and its cells (sets 11 and 12).

type lispLoaded struct {
	s        *Scenario
	image    [4096]uint16
	car, cdr []uint16
	words    map[string]bool
	problem  string
}

var lispLoads = map[string]*lispLoaded{}

func cmReadFiles(paths ...string) (text string, missing string) {
	var b strings.Builder
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return "", p
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "\\") {
				b.WriteString(line + "\n")
			}
		}
	}
	return b.String(), ""
}

func cmFilesExist(paths ...string) bool {
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// lispLoad boots a SAP3 with the prelude and a pair memory, feeds it the
// Forth files and then, after the word LISP, the Scheme files, and keeps
// what is left behind: the SAP3's memory and the pair memory.
func lispLoad(forth []string, scheme []string) *lispLoaded {
	key := strings.Join(forth, "+") + "|" + strings.Join(scheme, "+")
	if l, ok := lispLoads[key]; ok {
		return l
	}
	l := &lispLoaded{words: map[string]bool{}}
	lispLoads[key] = l
	if CM.AttachPairMemory == nil {
		l.problem = "CM.AttachPairMemory is not set"
		return l
	}
	text, missing := cmReadFiles(forth...)
	if missing != "" {
		l.problem = "there is no file " + missing
		return l
	}
	if len(scheme) > 0 {
		defs, missing := cmReadFiles(scheme...)
		if missing != "" {
			l.problem = "there is no file " + missing
			return l
		}
		text += "LISP\n" + defs
	}
	s, err := newForthScenarioWith("asm/interpreter.asm", forthPreludePath, "")
	if err != nil {
		l.problem = err.Error()
		return l
	}
	img, _, ok := s.warmStart()
	if !ok {
		l.problem = "the prelude does not load: " + s.preludeProblem()
		return l
	}
	l.s = s
	r := lispBoot(s, *img, nil, nil, text, 100_000_000, nil)
	if r.err != nil {
		l.problem = strings.Join(append(append([]string{}, forth...), scheme...), " and ") + " did not load cleanly: " + r.err.Error()
	}
	l.image, l.car, l.cdr = r.mem, r.car, r.cdr
	head := s.Labels[s.Forth.HeadLabel]
	for _, d := range walkDictionary(&l.image, l.image[head], s.Labels[s.Forth.DocolLabel]) {
		l.words[d.Name] = true
	}
	return l
}

type lispResult struct {
	stack    []uint16
	out      string
	ticks    int
	mem      [4096]uint16
	car, cdr []uint16
	err      error
}

// printed is what a machine has printed so far, cut down to its end if it
// is long: a Lisp that has lost its way can print for ever.
func printed(bm *bootedMachine) string {
	out := outputText(bm.output.tape)
	if len(out) > 300 {
		return "... " + out[len(out)-300:]
	}
	return out
}

func cmHalted(s *Scenario, bm *bootedMachine, what string) error {
	switch ef := bm.cpu.RAM.mem[s.Forth.ErrFlag]; {
	case ef == 0xDEAD:
		return fmt.Errorf("%s halted somewhere other than the end of its input (it printed %q)", what, printed(bm))
	case ef != 0:
		return fmt.Errorf("on %s, Forth reported %d error(s) (it printed %q)", what, ef, printed(bm))
	}
	return nil
}

// lispBoot starts the Lisp SAP3 from a memory image, with a pair memory
// holding car and cdr, and runs it until it halts. other, if given, is
// called on every clock tick: the sequencer's SAP3 ticking alongside.
func lispBoot(s *Scenario, image [4096]uint16, car, cdr []uint16, input string, tickCap int, attach func(host *SAP3) (other func() error)) (r lispResult) {
	local := *s
	local.Program = image
	local.Prelude = nil
	local.Input = input
	local.Program[s.Forth.ErrFlag] = 0xDEAD
	bm := local.bootLoaded()
	r.car, r.cdr = CM.AttachPairMemory(bm.cpu)
	copy(r.car, car)
	copy(r.cdr, cdr)
	var other func() error
	if attach != nil {
		other = attach(bm.cpu)
	}
	for !bm.cpu.Halted() {
		if r.ticks++; r.ticks > tickCap {
			r.err = fmt.Errorf("no halt after %d ticks: unbalanced parentheses, or a loop that does not end? So far it printed %q", tickCap, printed(bm))
			break
		}
		if err := safeTick(bm); err != nil {
			r.err = fmt.Errorf("%w; so far it printed %q", err, printed(bm))
			break
		}
		if other != nil {
			if err := other(); err != nil {
				r.err = err
				break
			}
		}
	}
	r.mem = bm.cpu.RAM.mem
	r.out = outputText(bm.output.tape)
	if r.err == nil {
		r.err = cmHalted(s, bm, "the Lisp machine")
	}
	sp := bm.cpu.X[s.Forth.SPReg].Out()
	if sp >= s.Forth.DSBase && sp <= s.Forth.DSBase+0x100 {
		r.stack = append(r.stack, r.mem[s.Forth.DSBase:sp]...)
	}
	return r
}

var lispRuns = map[string]lispResult{}

// forth runs Forth source on the loaded Lisp machine.
func (l *lispLoaded) forth(input string, tickCap int) lispResult {
	if l.problem != "" {
		return lispResult{err: fmt.Errorf("%s", l.problem)}
	}
	key := fmt.Sprintf("%p|%s", l, input)
	if r, ok := lispRuns[key]; ok {
		return r
	}
	r := lispBoot(l.s, l.image, l.car, l.cdr, input+"\n", tickCap, nil)
	if r.err != nil {
		r.err = fmt.Errorf("running %q: %w", input, r.err)
	}
	lispRuns[key] = r
	return r
}

// lisp runs Scheme source: everything after the word LISP.
func (l *lispLoaded) lisp(program string, tickCap int) lispResult {
	return l.forth("LISP\n"+program, tickCap)
}

func squeeze(s string) string { return strings.Join(strings.Fields(s), "") }

// endsWith reports whether what a program printed ends with want, spaces
// aside.
func endsWith(r lispResult, want string) bool {
	return r.err == nil && strings.HasSuffix(squeeze(r.out), squeeze(want))
}

type lispCase struct{ program, want string }

func lispCases(l *lispLoaded, tickCap int, cases ...lispCase) error {
	for _, c := range cases {
		r := l.lisp(c.program, tickCap)
		if r.err != nil {
			return r.err
		}
		if !endsWith(r, c.want) {
			return fmt.Errorf("%s\n  printed %q; the last thing printed should be %s (spaces aside)", c.program, r.out, c.want)
		}
	}
	return nil
}

// ---- three machines ----

// cmThree runs Scheme on the Lisp machine while a sequencer SAP3 runs
// SEQUENCER beside it on the same clock, driving the cells of m.
func cmThree(host *lispLoaded, seq *cmLoaded, m cm.Machine, program string, tickCap int) lispResult {
	if host.problem != "" {
		return lispResult{err: fmt.Errorf("%s", host.problem)}
	}
	if seq.problem != "" {
		return lispResult{err: fmt.Errorf("%s", seq.problem)}
	}
	if CM.Attach == nil || CM.AttachFIFOs == nil || CM.AttachHost == nil {
		return lispResult{err: fmt.Errorf("CM.Attach, CM.AttachFIFOs and CM.AttachHost all have to be set")}
	}
	local := *seq.s
	local.Program = seq.image
	local.Prelude = nil
	local.Input = fmt.Sprintf("%d CM-BITS ! SEQUENCER\n", m.Dim()+4)
	local.Program[seq.s.Forth.ErrFlag] = 0xDEAD
	sm := local.bootLoaded()
	CM.Attach(sm.cpu, m)
	put, take := CM.AttachFIFOs(sm.cpu)
	r := lispBoot(host.s, host.image, host.car, host.cdr, "LISP\n"+program+"\n", tickCap, func(hostCPU *SAP3) func() error {
		CM.AttachHost(hostCPU, put, take)
		return func() error {
			if sm.cpu.Halted() {
				return fmt.Errorf("the sequencer halted while the Lisp machine was still running (it printed %q)", printed(sm))
			}
			if err := safeTick(sm); err != nil {
				return fmt.Errorf("the sequencer: %w", err)
			}
			return nil
		}
	})
	if r.err != nil {
		return r
	}
	put(0) // the front end is done: stop the sequencer
	for ticks := 0; !sm.cpu.Halted(); ticks++ {
		if ticks > tickCap {
			r.err = fmt.Errorf("the sequencer did not stop after the Lisp machine finished")
			return r
		}
		if err := safeTick(sm); err != nil {
			r.err = fmt.Errorf("the sequencer: %w", err)
			return r
		}
	}
	r.err = cmHalted(seq.s, sm, "the sequencer")
	return r
}
