package main

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// An exercise is one step towards a full Forth. The same table drives
// two things: TestExercises (the artifact that proves a step is done)
// and the debugger's exercise panel (explanation, diagram, expected vs
// actual, and a "check" button that runs the cases).
//
// You implement each step in asm/interpreter.asm, or, from the prelude
// exercises on, in forth/prelude.fs. An exercise counts as started once
// every word in Words exists in the assembled dictionary or is defined in
// the prelude, every label in Labels is defined, and the prelude has a
// definition for every word in Prelude; until then the test skips it and
// prints the explanation, so
// `go test -run TestExercises -v` always tells you what to build next.
type exercise struct {
	Key     string   // subtest name, also used by the debugger
	Title   string   // word(s) being built
	Worked  bool     // already built: shown as a worked example of the format
	Words   []string // dictionary words that must exist to count as started
	Labels  []string // asm labels that must exist to count as started
	Prelude []string // words the prelude file must define to count as started
	Kernel  bool     // needs the kernel source file forth/kernel.fs to count as started
	Goal    string   // one sentence
	Explain string   // the Forth concept
	Hints   string   // how to do it on SAP3
	Diagram string   // ASCII picture shown up front
	Cases   []exerciseCase
}

type exerciseCase struct {
	Input     string
	WantStack []uint16 // nil: do not check the stack
	WantErr   uint16   // expected ERRFLAG (0 ok, otherwise the number of errors)
	WantOut   string   // expected text on the output tape; "" means do not check
	Check     func(s *Scenario, m *bootedMachine) error
	// Custom replaces the ordinary run altogether: the case passes when it
	// returns nil. Input is then only a description of what is run, and
	// Expect a description of what should come out.
	Custom func(s *Scenario) error
	Expect string
}

// exerciseResult is the outcome of running one case.
type exerciseResult struct {
	Input    string
	Pass     bool
	Message  string
	GotStack []uint16
	GotOut   string
}

const exerciseTickCap = 6_000_000

// started reports whether the kernel image defines everything the
// exercise needs. It inspects the assembled program, not a running machine.
func (e exercise) started(s *Scenario) bool {
	for _, l := range e.Labels {
		if _, ok := s.Labels[l]; !ok {
			return false
		}
	}
	if e.Kernel && s.Kernel == "" {
		return false
	}
	// A word counts as present when the prelude source has a colon
	// definition of it, or when it is in the dictionary once the prelude
	// has loaded. The second covers words made by defining words, and
	// words that live in the assembled kernel. The first keeps an exercise
	// visible while its definition does not load yet.
	present := func(w string) bool {
		return s.Prelude.defines(w) || s.loadedWords()[w]
	}
	for _, w := range e.Prelude {
		if !present(w) {
			return false
		}
	}
	if len(e.Words) == 0 {
		return true
	}
	dict := scenarioDictionary(s)
	for _, w := range e.Words {
		// A word first built in assembly may be moved to the prelude later.
		found := present(w)
		for _, d := range dict {
			if d.Name == w {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// scenarioDictionary walks the dictionary in the assembled image.
func scenarioDictionary(s *Scenario) []dictEntry {
	if s.Forth == nil {
		return nil
	}
	head, ok := s.Labels[s.Forth.HeadLabel]
	if !ok {
		return nil
	}
	return walkDictionary(&s.Program, s.Program[head], s.Labels[s.Forth.DocolLabel])
}

// runCase runs one input to HLT and returns the data stack, ERRFLAG and
// machine. A prelude that loads cleanly is not compiled again for every
// case: the machine starts from the memory image the prelude left behind,
// with only the input on the token tape. See warmStart.
func runCase(s *Scenario, input string) (stack []uint16, errFlag uint16, m *bootedMachine, err error) {
	img, out, ok := s.warmStart()
	if !ok {
		return runCold(s, input)
	}
	local := *s
	local.Program = *img
	local.Prelude = nil
	local.Input = input
	const sentinel = uint16(0xDEAD)
	local.Program[s.Forth.ErrFlag] = sentinel
	stack, errFlag, m, err = runToHalt(s, local.bootLoaded(), sentinel)
	if m != nil && len(out) > 0 {
		m.output.tape = append(append([]uint16{}, out...), m.output.tape...)
	}
	return stack, errFlag, m, err
}

// runCold boots a fresh machine on a copy of the scenario with the given
// input behind the prelude, as a real start-up does, and runs it to HLT.
// ERRFLAG is pre-set to a sentinel so "never halted cleanly" is visible.
func runCold(s *Scenario, input string) (stack []uint16, errFlag uint16, m *bootedMachine, err error) {
	const sentinel = uint16(0xDEAD)
	local := *s
	local.Input = input
	local.Program[s.Forth.ErrFlag] = sentinel
	return runToHalt(s, local.Boot(), sentinel)
}

// safeTick advances the machine by one clock tick. A program that has
// gone astray can run data as code, and some bit patterns are no valid
// instruction: a register number above 9, for one. The simulator panics
// on those. Here that becomes an error that says where the machine was.
func safeTick(m *bootedMachine) (err error) {
	pc := m.cpu.S.Current()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the machine ran into an invalid instruction near %03X (%v): it is executing data, after a jump or a return to the wrong place", pc, r)
		}
	}()
	m.cpu.ClockTick()
	return nil
}

// runToHalt clocks m until it halts and reads off the result.
func runToHalt(s *Scenario, m *bootedMachine, sentinel uint16) (stack []uint16, errFlag uint16, _ *bootedMachine, err error) {
	return runToHaltWatching(s, m, sentinel, nil)
}

// runToHaltWatching is runToHalt with a function that is called after
// every clock tick, for a caller that wants to see when something happens
// and not only how the run ends.
func runToHaltWatching(s *Scenario, m *bootedMachine, sentinel uint16, watch func()) (stack []uint16, errFlag uint16, _ *bootedMachine, err error) {
	for ticks := 0; !m.cpu.Halted(); ticks++ {
		if ticks > exerciseTickCap {
			return nil, sentinel, m, fmt.Errorf("no HLT after %d ticks: infinite loop, or a word never returns", exerciseTickCap)
		}
		if err := safeTick(m); err != nil {
			return nil, sentinel, m, err
		}
		if watch != nil {
			watch()
		}
	}
	mem := &m.cpu.RAM.mem
	errFlag = mem[s.Forth.ErrFlag]
	if errFlag == sentinel {
		return nil, errFlag, m, fmt.Errorf("halted without writing ERRFLAG: HLT reached outside the outer loop")
	}
	sp := m.cpu.X[s.Forth.SPReg].Out()
	if sp < s.Forth.DSBase {
		return nil, errFlag, m, fmt.Errorf("SP=%03X below the stack base %03X: stack underflow", sp, s.Forth.DSBase)
	}
	if sp > s.Forth.DSBase+0x100 {
		return nil, errFlag, m, fmt.Errorf("SP=%03X far above the stack base: runaway pushes", sp)
	}
	stack = make([]uint16, sp-s.Forth.DSBase)
	for i := range stack {
		stack[i] = mem[s.Forth.DSBase+uint16(i)]
	}
	return stack, errFlag, m, nil
}

// evaluate runs one case and judges it.
func (c exerciseCase) evaluate(s *Scenario) exerciseResult {
	r := exerciseResult{Input: c.Input}
	if p := s.preludeProblem(); p != "" {
		r.Message = "the prelude does not load: " + p
		return r
	}
	if c.Custom != nil {
		if err := c.Custom(s); err != nil {
			r.Message = err.Error()
			return r
		}
		r.Pass, r.Message = true, "ok"
		return r
	}
	stack, errFlag, m, err := runCase(s, c.Input)
	r.GotStack = stack
	if m != nil {
		r.GotOut = outputText(m.output.tape)
	}
	if err != nil {
		r.Message = err.Error()
		return r
	}
	if errFlag != c.WantErr {
		r.Message = fmt.Sprintf("ERRFLAG %d, want %d", errFlag, c.WantErr)
		if errFlag == 1 {
			r.Message += " (a token was neither a word nor a number)"
		}
		return r
	}
	if c.WantStack != nil && !reflect.DeepEqual(stack, c.WantStack) {
		r.Message = fmt.Sprintf("stack %v, want %v", stack, c.WantStack)
		return r
	}
	if c.WantOut != "" && r.GotOut != c.WantOut {
		r.Message = fmt.Sprintf("printed %q, want %q", r.GotOut, c.WantOut)
		return r
	}
	if c.Check != nil {
		if err := c.Check(s, m); err != nil {
			r.Message = err.Error()
			return r
		}
	}
	r.Pass = true
	r.Message = "ok"
	return r
}

func (e exercise) evaluate(s *Scenario) []exerciseResult {
	out := make([]exerciseResult, len(e.Cases))
	for i, c := range e.Cases {
		out[i] = c.evaluate(s)
	}
	return out
}

// helpers for Check functions

func findWord(s *Scenario, m *bootedMachine, name string) (dictEntry, error) {
	mem := &m.cpu.RAM.mem
	head := mem[s.Labels[s.Forth.HeadLabel]]
	for _, e := range walkDictionary(mem, head, s.Labels[s.Forth.DocolLabel]) {
		if e.Name == name && !e.Hidden {
			return e, nil
		}
	}
	return dictEntry{}, fmt.Errorf("word %s is not in the dictionary after running", name)
}

// headerOf finds the header of name whether or not FIND can see it yet. A
// definition that is still being compiled may be hidden: either linked in
// with a spoiled length, or not linked in at all. In the second case the
// header is located by scanning the dictionary space below DP, newest first.
func headerOf(s *Scenario, m *bootedMachine, name string) (dictEntry, error) {
	mem := &m.cpu.RAM.mem
	docol := s.Labels[s.Forth.DocolLabel]
	for _, e := range walkDictionary(mem, mem[s.Labels[s.Forth.HeadLabel]], docol) {
		if e.Name == name {
			return e, nil
		}
	}
	limit := 0xB00
	if dp, ok := s.Labels["DP"]; ok {
		limit = int(mem[dp] & 0xFFF)
	}
	packed := packName(name)
	for a := limit - 2 - len(packed); a >= 0; a-- {
		if int(mem[a+1]&0x3FFF) != len(name) {
			continue
		}
		match := true
		for i, w := range packed {
			if mem[a+2+i] != w {
				match = false
				break
			}
		}
		if match {
			cfa := uint16(a + 2 + len(packed))
			return dictEntry{
				Addr: uint16(a), CFA: cfa, Name: name, Len: len(name), Hidden: true,
				Imm:   mem[a+1]&0x8000 != 0,
				Colon: mem[cfa] == uint16(0b0110<<12)|docol&0xFFF,
			}, nil
		}
	}
	return dictEntry{}, fmt.Errorf("no header for %s anywhere in the dictionary", name)
}

// packName packs a name two characters per cell, high byte first, the way
// WORD and the dictionary headers store it.
func packName(name string) []uint16 {
	out := make([]uint16, (len(name)+1)/2)
	for i := 0; i < len(name); i++ {
		if i%2 == 0 {
			out[i/2] = uint16(name[i]) << 8
		} else {
			out[i/2] |= uint16(name[i])
		}
	}
	return out
}

// notFindable passes when FIND would not return name.
func notFindable(s *Scenario, m *bootedMachine, name string) error {
	if e, err := findWord(s, m, name); err == nil {
		return fmt.Errorf("%s is in the dictionary at %03X, but it should not be findable", name, e.Addr)
	}
	return nil
}

// returnStackEmpty passes when the return stack pointer is at its base.
func returnStackEmpty(s *Scenario, m *bootedMachine) error {
	if rsp := m.cpu.X[s.Forth.RSPReg].Out(); rsp != s.Forth.RSBase {
		return fmt.Errorf("return stack pointer is %03X, want its base %03X", rsp, s.Forth.RSBase)
	}
	return nil
}

// printsNothing passes when the output tape is empty.
func printsNothing(s *Scenario, m *bootedMachine) error {
	if len(m.output.tape) != 0 {
		return fmt.Errorf("printed %q, want nothing", outputText(m.output.tape))
	}
	return nil
}

// expectThread checks the cells of colon word name that follow its
// JMP DOCOL. In want, a string stands for the code address of that
// dictionary word and an int for a literal cell.
func expectThread(s *Scenario, m *bootedMachine, name string, want ...any) error {
	e, err := findWord(s, m, name)
	if err != nil {
		return err
	}
	if !e.Colon {
		return fmt.Errorf("%s is not a colon word: its code field at %03X is not JMP DOCOL", name, e.CFA)
	}
	for i, w := range want {
		var cell uint16
		var what string
		switch v := w.(type) {
		case string:
			d, err := findWord(s, m, v)
			if err != nil {
				return err
			}
			cell, what = d.CFA, v
		case int:
			cell, what = uint16(v), fmt.Sprint(v)
		default:
			return fmt.Errorf("expectThread: unsupported cell %v", w)
		}
		addr := e.CFA + 1 + uint16(i)
		if got := m.cpu.RAM.mem[addr&0xFFF]; got != cell {
			return fmt.Errorf("thread of %s, cell %d at %03X: %04X, want %04X (%s)", name, i+1, addr, got, cell, what)
		}
	}
	return nil
}

// expectConstant checks a word made by CONSTANT. Two shapes are right:
// the colon word  LIT value EXIT  that the exercise asks for, and the one
// CREATE , DOES> @  gives once those exist: the code field of a variable,
// a spare cell that points at the shared behaviour, then the value.
func expectConstant(s *Scenario, m *bootedMachine, name string, value int) error {
	e, err := findWord(s, m, name)
	if err != nil {
		return err
	}
	mem := &m.cpu.RAM.mem
	if dovar, ok := s.Labels["DOVAR"]; ok && !e.Colon && mem[e.CFA] == 0x6000|dovar {
		if mem[(e.CFA+1)&0xFFF] == 0 {
			return fmt.Errorf("%s was made by CREATE but its spare cell is 0: it pushes an address, not its value", name)
		}
		if got := mem[(e.CFA+2)&0xFFF]; got != uint16(value) {
			return fmt.Errorf("%s holds %d behind its spare cell, want %d", name, got, value)
		}
		return nil
	}
	return expectThread(s, m, name, "LIT", value, "EXIT")
}

// expectString checks that the top two stack cells are the address and
// length of text, stored one character per cell.
func expectString(s *Scenario, m *bootedMachine, text string) error {
	stack, _, _, err := runCaseStack(s, m)
	if err != nil {
		return err
	}
	if len(stack) < 2 {
		return fmt.Errorf("stack %v, want an address and a length", stack)
	}
	addr, n := stack[len(stack)-2], stack[len(stack)-1]
	if int(n) != len(text) {
		return fmt.Errorf("length on the stack is %d, want %d", n, len(text))
	}
	for i := 0; i < len(text); i++ {
		a := (addr + uint16(i)) & 0xFFF
		if got := m.cpu.RAM.mem[a]; got != uint16(text[i]) {
			return fmt.Errorf("character %d at %03X is %d, want %d (%q)", i+1, a, got, text[i], text[i])
		}
	}
	return nil
}

// returnStackInUse passes when something is still on the return stack at
// the halt. That is the mark of an interpreter written in Forth: it is a
// colon word, so its own frame is there for as long as it runs.
func returnStackInUse(s *Scenario, m *bootedMachine) error {
	if rsp := m.cpu.X[s.Forth.RSPReg].Out(); rsp <= s.Forth.RSBase {
		return fmt.Errorf("the return stack is empty at the end, so the assembly loop was in charge, not a Forth word")
	}
	return nil
}

// topIs checks the top of the data stack against want.
func topIs(s *Scenario, m *bootedMachine, want uint16, what string) error {
	stack, _, _, err := runCaseStack(s, m)
	if err != nil {
		return err
	}
	if len(stack) == 0 {
		return fmt.Errorf("the stack is empty, want %s (%03X) on top", what, want)
	}
	if got := stack[len(stack)-1]; got != want {
		return fmt.Errorf("top of stack is %04X, want %04X (%s)", got, want, what)
	}
	return nil
}

// codeOf returns the code address of a dictionary word after the run.
func codeOf(s *Scenario, m *bootedMachine, name string) (uint16, error) {
	e, err := findWord(s, m, name)
	return e.CFA, err
}

// asmCells assembles lines with the Go assembler, for comparison with
// what an assembler written in Forth produces.
func asmCells(lines ...string) ([]uint16, error) {
	out := make([]uint16, len(lines))
	for i, l := range lines {
		w, err := encodeASM3(l)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", l, err)
		}
		out[i] = w
	}
	return out, nil
}

// expectAssembled is for inputs of the shape "HERE ... HERE OVER -", which
// leave the address and the number of cells they laid down. Those cells
// must be the given instructions.
func expectAssembled(s *Scenario, m *bootedMachine, lines ...string) error {
	want, err := asmCells(lines...)
	if err != nil {
		return err
	}
	stack, _, _, err := runCaseStack(s, m)
	if err != nil {
		return err
	}
	if len(stack) < 2 {
		return fmt.Errorf("stack %v, want an address and a cell count", stack)
	}
	addr, n := stack[len(stack)-2], stack[len(stack)-1]
	if int(n) != len(want) {
		return fmt.Errorf("%d cells were laid down, want %d", n, len(want))
	}
	for i, w := range want {
		a := (addr + uint16(i)) & 0xFFF
		if got := m.cpu.RAM.mem[a]; got != w {
			return fmt.Errorf("cell %d at %03X is %04X, want %04X (%s)", i+1, a, got, w, lines[i])
		}
	}
	return nil
}

// recordsOf returns what the input wrote to the output tape, without
// anything the prelude printed while loading.
func recordsOf(s *Scenario, m *bootedMachine) []uint16 {
	tape := m.output.tape
	if n := len(s.warmOut); n <= len(tape) {
		tape = tape[n:]
	}
	return tape
}

// expectTape checks the output tape word for word.
func expectTape(s *Scenario, m *bootedMachine, want ...uint16) error {
	got := recordsOf(s, m)
	if !reflect.DeepEqual(append([]uint16{}, got...), append([]uint16{}, want...)) {
		return fmt.Errorf("output tape %04X, want %04X", got, want)
	}
	return nil
}

// expectImage applies the records on the output tape in order and checks
// the resulting cells. want maps addresses to values.
func expectImage(s *Scenario, m *bootedMachine, want map[uint16]uint16) error {
	img, err := imageFromTape(recordsOf(s, m))
	if err != nil {
		return err
	}
	addrs := make([]int, 0, len(want))
	for a := range want {
		addrs = append(addrs, int(a))
	}
	sort.Ints(addrs)
	for _, a := range addrs {
		if !img.Written[a] {
			return fmt.Errorf("nothing was written to target address %03X, want %04X", a, want[uint16(a)])
		}
		if img.Cells[a] != want[uint16(a)] {
			return fmt.Errorf("target address %03X holds %04X, want %04X", a, img.Cells[a], want[uint16(a)])
		}
	}
	written := 0
	for _, w := range img.Written {
		if w {
			written++
		}
	}
	if written != len(want) {
		return fmt.Errorf("%d target cells were written, want %d", written, len(want))
	}
	return nil
}

// outputText renders the output tape the way the debugger shows it:
// printable characters as themselves, anything else as \xNN.
func outputText(tape []uint16) string {
	var sb strings.Builder
	for _, w := range tape {
		if w >= 0x20 && w < 0x7F {
			sb.WriteByte(byte(w))
		} else {
			fmt.Fprintf(&sb, "\\x%02X", w)
		}
	}
	return sb.String()
}

// showInput and parseInput convert between a token input and its one-line
// form, in which a newline is written as the two characters \n. The
// debugger's input box, the -input flag and the printed briefs use the
// one-line form.
func showInput(s string) string  { return strings.ReplaceAll(s, "\n", `\n`) }
func parseInput(s string) string { return strings.ReplaceAll(s, `\n`, "\n") }

// wantText describes what a case expects, for the brief and the debugger.
func (c exerciseCase) wantText() string {
	if c.Custom != nil {
		return c.Expect
	}
	var parts []string
	if c.WantStack != nil {
		parts = append(parts, stackString(c.WantStack))
	}
	if c.WantOut != "" {
		parts = append(parts, fmt.Sprintf("prints %q", c.WantOut))
	}
	if c.WantErr != 0 {
		parts = append(parts, fmt.Sprintf("ERRFLAG %d", c.WantErr))
	}
	if len(parts) == 0 {
		return "custom check"
	}
	if c.Check != nil {
		parts = append(parts, "and a check")
	}
	return strings.Join(parts, ", ")
}

func stackString(st []uint16) string {
	parts := make([]string, len(st))
	for i, v := range st {
		if v > 0x7FFF {
			parts[i] = strings.ToUpper(strings.TrimPrefix(hex4(v), "0x")) + "(-" + itoa(int(0x10000-int(v))) + ")"
		} else {
			parts[i] = itoa(int(v))
		}
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func cell(s *Scenario, m *bootedMachine, label string) (uint16, error) {
	a, ok := s.Labels[label]
	if !ok {
		return 0, fmt.Errorf("label %s is not defined", label)
	}
	return m.cpu.RAM.mem[a], nil
}

// scratchFree reports an error when addr, a cell a test writes to through
// Forth, is one the kernel uses itself. Without it a moved system variable
// would make the test fail for a reason that has nothing to do with the
// word under test.
func scratchFree(s *Scenario, addr uint16) error {
	if s.assembled(addr) {
		return fmt.Errorf("this test stores to %03X, which your source now assembles a word into: keep %03X free", addr, addr)
	}
	for _, r := range s.Regions {
		if r.Class != "code" && addr >= r.Start && addr <= r.End {
			return fmt.Errorf("this test stores to %03X, which is inside %s (%03X-%03X): keep %03X free", addr, r.Name, r.Start, r.End, addr)
		}
	}
	return nil
}

func expectCell(m *bootedMachine, addr uint16, want uint16, what string) error {
	if got := m.cpu.RAM.mem[addr&0xFFF]; got != want {
		return fmt.Errorf("%s: mem[%03X] = %04X, want %04X", what, addr, got, want)
	}
	return nil
}

const asmHeaderReminder = `Adding a dictionary entry, in asm/interpreter.asm:

    NAME:
            0x{DOUBLE}        ; LINK: address of the entry that was newest before you
            0x4               ; LEN (set bit 15 for IMMEDIATE words: 0x8004)
            0x4E41  ; NA      ; name packed 2 chars per cell, high byte first
            0x4D45  ; ME      ; odd length: pad the low byte with 00
    NAME_CFA:
            ...               ; code, ends with BRB
    
Splice the entry into the chain: its LINK points at the entry that was
newest before it, and whatever pointed at that entry now points at yours.

Where to put it: the kernel block from DOCOL to HEAD uses page-relative
{:LABEL} references, so it has to sit inside one 256-word page. If the
assembler reports a page-relative error, the dictionary in front of it has
pushed it across a page boundary. Give the block a page of its own with an
origin directive, a line "ORG B00" just before DOCOL, and the dictionary
can grow freely below it.
Look at how each entry links to the one before it, and at HEAD, the cell
that holds the address of the newest entry.`

var exercises = []exercise{
	{
		Key:    "OUTER",
		Title:  "the outer interpreter: numbers and errors",
		Worked: true,
		Labels: []string{"I_LOOP", "I_TRY_NUMBER", "I_ERROR"},
		Goal:   "Read a token, look it up, else parse it as a number, else stop with an error.",
		Explain: `Every Forth has an outer interpreter: a loop that takes the next token
from the input and either executes it as a word or pushes it as a number.
That loop is the whole user interface of the language. Nothing is parsed
ahead of time: each token is handled as soon as WORD delivers it, which
is why Forth can define new words on the fly.

An unknown token is an error. This kernel records it in ERRFLAG and halts;
a full Forth would print a message and go back to reading input.`,
		Hints: `I_LOOP calls WORD, and a zero length means end of input. FIND writes the
CFA to CFAOUT or 0 on a miss. On a hit the CFA goes into X0 and JSN 0
calls it, with X9 pointing at a one-cell sentinel thread so that a colon
word's EXIT returns control to the loop. On a miss, NUMBER tries the
token; NUMOK 0 leads to I_ERROR, otherwise NUMVAL is pushed with
STN 8 / INX 8. WORD, FIND and NUMBER all preserve X8, the stack pointer.`,
		Diagram: `   I_LOOP:  WORD  --len 0-->  I_DONE  (ERRFLAG=0, HLT)
              |
             FIND  --hit-->  X0 = CFA, JSN 0 ... JMP NEXT
              | miss
            NUMBER --ok-->   push NUMVAL, JMP I_LOOP
              | fail
            I_ERROR  (ERRFLAG=1, HLT)`,
		Cases: []exerciseCase{
			{Input: "42", WantStack: []uint16{42}},
			{Input: "1 2 3", WantStack: []uint16{1, 2, 3}},
			{Input: "", WantStack: []uint16{}},
			{Input: "FOO", WantErr: 1},
		},
	},
	{
		Key:    "PLUS",
		Title:  "+  ( a b -- a+b )",
		Worked: true,
		Words:  []string{"+"},
		Goal:   "The first primitive: pop two, push one.",
		Explain: `A primitive is a dictionary entry whose code field is machine code. The
outer loop calls it with JSN and it returns with BRB. Its only contract
is the stack effect: + consumes the top two cells and leaves their sum.
Almost every arithmetic word has this shape, so + is the template.`,
		Hints: `PLUS_CFA, six instructions:
    DEX 8      SP-- : X8 now points at b
    LDN 8      A = b
    DEX 8      SP-- : X8 now points at a
    ADN 8      A = b + a
    STN 8      overwrite a with the sum
    INX 8      SP++ : one result on the stack
    BRB
Note that nothing is cleared: the old b is still in RAM above the stack
pointer, which the debugger's memory page shows in the data stack colour.`,
		Diagram: `   X8 -> [    ]              [ b  ]  (stale, above SP)
         [ b  ]       X8 ->  [    ]
         [ a  ]              [a+b ]`,
		Cases: []exerciseCase{
			{Input: "3 5 +", WantStack: []uint16{8}},
			{Input: "1 2 3 + +", WantStack: []uint16{6}},
			{Input: "0 7 +", WantStack: []uint16{7}},
		},
	},
	{
		Key:    "DUP",
		Title:  "DUP  ( a -- a a )",
		Worked: true,
		Words:  []string{"DUP"},
		Goal:   "Copy the top of the stack.",
		Explain: `DUP is the most used stack word: whenever a value is needed twice, DUP
it first. It also shows that a primitive may read the stack without
popping: peek at X8-1, then push.`,
		Hints: `DUP_CFA:
    DEX 8      look at the top cell
    LDN 8      A = a
    INX 8      back to the free slot
    STN 8      write the copy there
    INX 8      SP++
    BRB
The dictionary entry above it is the pattern for every header: LINK to
the previous entry (PLUS), length 3, then "DU" and "P" padded with 00.`,
		Diagram: `   [ a ]  DUP  ->  [ a a ]`,
		Cases: []exerciseCase{
			{Input: "42 DUP", WantStack: []uint16{42, 42}},
			{Input: "1 2 3 DUP", WantStack: []uint16{1, 2, 3, 3}},
		},
	},
	{
		Key:    "DROP",
		Title:  "DROP  ( a -- )",
		Worked: true,
		Words:  []string{"DROP"},
		Goal:   "Discard the top of the stack.",
		Explain: `The stack pointer is the only state that matters: moving X8 down by one
makes the top cell free. The value stays in RAM until something else
overwrites it, which is harmless and makes DROP a single instruction.`,
		Hints: `DROP_CFA:
    DEX 8
    BRB`,
		Diagram: `   [ 1 2 3 ]  DROP DROP  ->  [ 1 ]`,
		Cases: []exerciseCase{
			{Input: "1 2 3 DROP DROP", WantStack: []uint16{1}},
			{Input: "5 DROP", WantStack: []uint16{}},
		},
	},
	{
		Key:    "COLON_WORDS",
		Title:  "DOCOL, NEXT, EXIT and the hand-compiled DOUBLE",
		Worked: true,
		Words:  []string{"EXIT", "DOUBLE"},
		Labels: []string{"DOCOL", "NEXT"},
		Goal:   "Run a word whose body is a list of other words: the inner interpreter.",
		Explain: `A colon word is not machine code. Its code field holds JMP {DOCOL} and
the cells after it are the CFAs of the words it calls, its thread. Three
pieces make threads run:

  DOCOL  saves the caller's IP on the return stack and points IP (X9)
         at the thread.
  NEXT   fetches the CFA at IP, advances IP, and calls it with JSN 0.
         Primitives return here with BRB; the loop then fetches the next.
  EXIT   pops the saved IP so NEXT continues in the caller's thread.

Because DOCOL and EXIT use the software return stack in X7, the 4-deep
hardware stack of the SAP3 is never nested deeper than a primitive call,
so colon words can nest as deep as RAM allows.

DOUBLE itself is defined in asm/interpreter.asm under the comment
"; : DOUBLE DUP + ;". There is no compiler yet, so the four cells that
definition would produce were written by hand: a normal header, then
JMP {DOCOL} and the three CFAs. The LIT, BRANCH and 0BRANCH exercises
ask you to hand-compile words the same way.`,
		Hints: `When NEXT does JSN 0, X0 holds the CFA. DOCOL uses that: the thread
starts at X0+1.
DOCOL:  XCH 9 / STN 7 / INX 7      save caller's IP on the return stack
        INX 0 / XCH 0 / XCH 9      X9 = CFA + 1
        BRB                        back to NEXT, which now walks the body
NEXT:   LDN 9 / INX 9 / XCH 0 / JSN 0 / JMP {NEXT}
EXIT:   DEX 7 / LDN 7 / XCH 9 / BRB
DOUBLE: JMP {DOCOL}, 0x{DUP_CFA}, 0x{PLUS_CFA}, 0x{EXIT_CFA}
At the top level the outer loop sets X9 to a sentinel thread whose only
cell jumps back to I_LOOP, so EXIT from a top-level word ends up there.
Step "7 DOUBLE" with w and watch X9 and the return stack.`,
		Diagram: `   DOUBLE_CFA:  JMP {DOCOL}       <- JSN 0 lands here, X0 = DOUBLE_CFA
                0x{DUP_CFA}       <- X9 after DOCOL
                0x{PLUS_CFA}
                0x{EXIT_CFA}      <- restores X9 to the caller's thread

   return stack:  [ caller IP ]   pushed by DOCOL, popped by EXIT`,
		Cases: []exerciseCase{
			{Input: "7 DOUBLE", WantStack: []uint16{14}},
			{Input: "3 DOUBLE DOUBLE", WantStack: []uint16{12}},
			{Input: "1 2 DOUBLE +", WantStack: []uint16{5}},
		},
	},
	{
		Key:   "SWAP",
		Title: "SWAP  ( a b -- b a )",
		Words: []string{"SWAP"},
		Goal:  "Your first new primitive: exchange the top two data stack cells.",
		Explain: `Forth words are documented with a stack comment: ( before -- after ),
top of stack on the right. SWAP takes a b and leaves b a.

Everything in this Forth is a dictionary entry. FIND walks the chain of
entries from HEAD following LINK fields, compares lengths and packed
names, and hands the outer loop the CFA (code field address). For a
primitive the CFA is the first instruction of its machine code; the outer
loop calls it with JSN and your code returns with BRB.`,
		Hints: `The data stack lives at 0xD00 and grows up. X8 is the stack pointer and
points at the next free cell, so the top item is at X8-1.
  pop into A : DEX 8 / LDN 8
  push A     : STN 8 / INX 8
Indirect access through an X register is LDN/STN/ADN/SBN n. You will need
a temporary: any of X0..X6 via XCH n, or a scratch cell in your own code
via STA/STM. X7 (return stack), X8 and X9 (IP) must be preserved.

Debugger: select this exercise, press e (to entry), set a breakpoint on
SWAP_CFA in the listing and run. Then step with s and watch page D.

` + asmHeaderReminder,
		Diagram: `   before              after
   X8 -> [    ]        X8 -> [    ]
         [ b  ]              [ a  ]   <- top
         [ a  ]              [ b  ]
  0xD00  ......       0xD00  ......`,
		Cases: []exerciseCase{
			{Input: "1 2 SWAP", WantStack: []uint16{2, 1}},
			{Input: "1 2 3 SWAP", WantStack: []uint16{1, 3, 2}},
		},
	},
	{
		Key:   "OVER",
		Title: "OVER  ( a b -- a b a )",
		Words: []string{"OVER"},
		Goal:  "Copy the second stack item to the top.",
		Explain: `OVER is DUP's sibling: it reaches one cell deeper. Together with SWAP,
DUP and DROP it lets you rearrange the top of the stack without naming
variables, which is the Forth way.

About placement: only LDX, JIZ and JIM are page-relative. Their {:LABEL}
target must be on the same 256-word page as the instruction, and the
assembler refuses anything else. JMP, JMS, JAZ, JAM, LDA and STA take
12-bit absolute addresses and BRB does not care where it is, so a
primitive like this one can live on any page.`,
		Hints: `No temporary is needed. Move X8 down twice, load, move it back up, store,
and remember to leave X8 pointing one past the new top.`,
		Diagram: `   before              after
   X8 -> [    ]              [    ] <- X8
         [ b  ]              [ a  ]  <- top (copy)
         [ a  ]              [ b  ]
  0xD00  ......              [ a  ]`,
		Cases: []exerciseCase{
			{Input: "1 2 OVER", WantStack: []uint16{1, 2, 1}},
			{Input: "7 8 OVER +", WantStack: []uint16{7, 15}},
		},
	},
	{
		Key:   "MINUS",
		Title: "-  ( a b -- a-b )",
		Words: []string{"-"},
		Goal:  "Subtraction, with the operand order every Forth programmer memorises.",
		Explain: `5 3 - leaves 2: the top of stack is subtracted from the item below it.
Arithmetic words consume both operands and push one result, so the stack
shrinks by one, exactly like +.`,
		Hints: `SBN n computes A = A - M[Xn]. Load a into A first, then subtract through
X8 pointing at b. After PLUS-style bookkeeping, X8 must end one above the
result. Numbers are 16-bit two's complement: 3 5 - leaves 0xFFFE (-2), and
the debugger shows the signed value next to A.`,
		Diagram: `   [ a b ]  -  ->  [ a-b ]      5 3 -  ->  2      3 5 -  ->  FFFE (-2)`,
		Cases: []exerciseCase{
			{Input: "5 3 -", WantStack: []uint16{2}},
			{Input: "3 5 -", WantStack: []uint16{0xFFFE}},
			{Input: "10 4 - 1 -", WantStack: []uint16{5}},
		},
	},
	{
		Key:   "STAR",
		Title: "*  ( a b -- a*b )",
		Words: []string{"*"},
		Goal:  "Multiplication in a loop: SAP3 has no multiply instruction.",
		Explain: `A Forth primitive can be as long as it needs to be. Repeated addition is
enough here: add a to an accumulator b times. The two zero cases are the
interesting ones: 0 5 * and 5 0 * must both leave 0 and must not loop
65536 times.`,
		Hints: `DSZ n decrements Xn and skips the next instruction when it reaches zero,
so "DSZ 1 / JMP {LOOP}" is the SAP3 loop idiom, with the caveat that a
count that starts at 0 wraps to 0xFFFF. Test for zero before entering the
loop with JIZ n,{:LABEL}. JIZ is page-relative: the label must be on the
same 256-word page as the JIZ itself, and the assembler tells you if not.
Pop b into an X register with XCH, leave a where it is and ADN 8 it into
A each round, then store the result over a.`,
		Diagram: `   A = 0
   repeat b times:  A = A + a
   [ a b ] -> [ A ]         6 7 * -> 42`,
		Cases: []exerciseCase{
			{Input: "6 7 *", WantStack: []uint16{42}},
			{Input: "0 5 *", WantStack: []uint16{0}},
			{Input: "5 0 *", WantStack: []uint16{0}},
			{Input: "3 4 * 5 *", WantStack: []uint16{60}},
		},
	},
	{
		Key:   "EQUALS",
		Title: "=  ( a b -- flag )",
		Words: []string{"="},
		Goal:  "Comparison and the Forth flag convention.",
		Explain: `Forth has no boolean type. A flag is a cell: 0 is false and -1 (all bits
set, 0xFFFF) is true. Any non-zero value counts as true when tested, but
words that produce flags always produce -1 so that AND/OR/XOR work on
them bit by bit. = compares the top two cells and replaces them with a
flag. It is the first word here that branches.`,
		Hints: `Subtract and test with JAZ addr (jump if A is zero, 12-bit absolute so it
works anywhere). CLA gives 0; CLA then CMA gives 0xFFFF. Store the flag
over a and fix X8.`,
		Diagram: `   3 3 =  ->  FFFF (true)        3 4 =  ->  0000 (false)`,
		Cases: []exerciseCase{
			{Input: "3 3 =", WantStack: []uint16{0xFFFF}},
			{Input: "3 4 =", WantStack: []uint16{0}},
			{Input: "1 2 + 3 =", WantStack: []uint16{0xFFFF}},
		},
	},
	{
		Key:   "LESS",
		Title: "<  ( a b -- flag )",
		Words: []string{"<"},
		Goal:  "Signed comparison via the sign bit.",
		Explain: `a b < is true when a is smaller than b. With two's complement numbers,
a < b when a - b is negative, i.e. bit 15 of the difference is set. The
machine can test that directly. This holds as long as the true difference
fits in 16 signed bits; -30000 30000 < overflows and answers wrong. Many
small Forths accept that, and so does this exercise.`,
		Hints: `JAM addr jumps when A is negative (bit 15 set). Same shape as =, with
JAM instead of JAZ and the subtraction order from -.`,
		Diagram: `   3 5 <  ->  FFFF        5 3 <  ->  0000        4 4 <  ->  0000`,
		Cases: []exerciseCase{
			{Input: "3 5 <", WantStack: []uint16{0xFFFF}},
			{Input: "5 3 <", WantStack: []uint16{0}},
			{Input: "4 4 <", WantStack: []uint16{0}},
		},
	},
	{
		Key:   "FETCH_STORE",
		Title: "@ and !  ( addr -- x )  ( x addr -- )",
		Words: []string{"@", "!"},
		Goal:  "Memory access: Forth's memory is the machine's RAM, one cell per address.",
		Explain: `@ (fetch) replaces an address with the cell stored there. ! (store)
takes a value and an address, in that order, and writes the value. There
is no separate variable space: an address is a number, and 3680 (0xE60)
is an unused cell in the sysvar page. Everything the kernel does, from
HERE to the dictionary itself, is built on these two words.`,
		Hints: `Move the address into an X register with XCH n and use LDN n / STN n.
Note the stack order for !: the address is on top, the value below it.
In the debugger, select page E after running to see the stored cell
highlighted as changed.`,
		Diagram: `   7 3680 !      RAM[0xE60] = 7          stack empty
   3680 @        pushes RAM[0xE60]       ( -- 7 )`,
		Cases: []exerciseCase{
			{Input: "7 3680 ! 3680 @", WantStack: []uint16{7},
				Check: func(s *Scenario, m *bootedMachine) error {
					if err := scratchFree(s, 0xE60); err != nil {
						return err
					}
					return expectCell(m, 0xE60, 7, "after !")
				}},
			{Input: "7 3680 !", WantStack: []uint16{},
				Check: func(s *Scenario, m *bootedMachine) error {
					if err := scratchFree(s, 0xE60); err != nil {
						return err
					}
					return expectCell(m, 0xE60, 7, "after !")
				}},
		},
	},
	{
		Key:   "RSTACK",
		Title: ">R and R>  ( x -- ) (R: -- x )   ( -- x ) (R: x -- )",
		Words: []string{">R", "R>"},
		Goal:  "Use the return stack as a second stack from Forth.",
		Explain: `The return stack is where DOCOL saves the caller's IP and where EXIT
finds it again. Forth also lets programs park values there temporarily:
>R moves the top of the data stack onto the return stack, R> moves it
back. They must be balanced inside a word or EXIT returns to garbage.
At the top level that danger does not exist because the outer loop
does not use the return stack.`,
		Hints: `X7 is the return stack pointer (base 0xC00, grows up, same discipline as
X8). >R is a pop from X8 and a push through X7; R> is the reverse. The
debugger's return stack panel shows the cells appear and disappear.`,
		Diagram: `   data          return            data          return
   [ 1 2 ]  >R   [ 2 ]    ->      [ 1 ]         [ 2 ]
   [ 1 ]    DROP [ 2 ]    ->      [   ]         [ 2 ]
   [   ]    R>   [   ]    ->      [ 2 ]         [   ]`,
		Cases: []exerciseCase{
			{Input: "1 2 >R DROP R>", WantStack: []uint16{2}},
			{Input: "1 2 >R >R R> R>", WantStack: []uint16{1, 2}},
		},
	},
	{
		Key:   "LIT",
		Title: "LIT and a hand-compiled FIVE",
		Words: []string{"LIT", "FIVE"},
		Goal:  "Put a number inside threaded code, and read it through the IP.",
		Explain: `In a colon word the body is a list of CFAs that NEXT walks with X9, the
instruction pointer. A number cannot sit in that list directly, since NEXT
would call it. Instead the compiler emits the CFA of LIT followed by the
number. LIT is a primitive that reads the cell at IP, pushes it, and
advances IP past it, so NEXT never sees the number.

There is no compiler yet, so hand-compile a colon word FIVE that uses it,
the way DOUBLE is written: a header, then JMP {DOCOL}, then the thread.`,
		Hints: `LDN 9 reads the cell IP points at. INX 9 skips it. Then push as usual and
BRB back to NEXT. The FIVE thread is four cells: JMP {DOCOL}, 0x{LIT_CFA},
0x5, 0x{EXIT_CFA}. Step FIVE with w (word step) and watch X9 move.`,
		Diagram: `   FIVE_CFA:  JMP {DOCOL}
              0x{LIT_CFA}    <- X9 after DOCOL; NEXT calls LIT
              0x5            <- LIT pushes this and steps X9 over it
              0x{EXIT_CFA}   <- NEXT calls EXIT`,
		Cases: []exerciseCase{
			{Input: "FIVE", WantStack: []uint16{5}},
			{Input: "FIVE FIVE +", WantStack: []uint16{10}},
			{Input: "FIVE DOUBLE", WantStack: []uint16{10}},
		},
	},
	{
		Key:   "BRANCH",
		Title: "BRANCH and a hand-compiled SKIP",
		Words: []string{"BRANCH", "SKIP"},
		Goal:  "Unconditional jump inside threaded code.",
		Explain: `Control flow in a colon word is not done with machine jumps but with
two primitives the compiler can emit. BRANCH reads the cell after it as
an absolute address and makes it the new IP. IF, ELSE, BEGIN and friends
will later be built entirely from BRANCH and 0BRANCH plus HERE and ,.

Hand-compile SKIP: a colon word whose thread jumps over LIT 10 EXIT and
lands on LIT 20 EXIT, so SKIP leaves 20.`,
		Hints: `The target is a cell in your own thread: give it a label and write
0x{LABEL}. BRANCH itself is tiny: load the cell at IP into X9. XCH 9 does
the exchange in one instruction, and the old IP left in A can be ignored.`,
		Diagram: `   SKIP_CFA:  JMP {DOCOL}
              0x{BRANCH_CFA}
              0x{SKIP_L}      <- new IP
              0x{LIT_CFA}     \
              0xA              > never executed
              0x{EXIT_CFA}    /
   SKIP_L:    0x{LIT_CFA}
              0x14
              0x{EXIT_CFA}`,
		Cases: []exerciseCase{
			{Input: "SKIP", WantStack: []uint16{20}},
		},
	},
	{
		Key:   "ZBRANCH",
		Title: "0BRANCH and a hand-compiled TEN?",
		Words: []string{"0BRANCH", "TEN?"},
		Goal:  "Conditional jump: the primitive behind IF.",
		Explain: `0BRANCH pops a flag. If it is zero the branch is taken exactly like
BRANCH; otherwise IP just steps over the target cell and execution
continues with the next CFA. IF compiles to 0BRANCH plus a target that
THEN fills in later.

Hand-compile TEN? ( flag -- n ): 0BRANCH to a LIT 20 EXIT tail, otherwise
LIT 10 EXIT. Any non-zero flag is true, so 1 TEN? leaves 10.`,
		Hints: `Pop with DEX 8 / LDN 8, then JAZ to the taken path. The not-taken path
is INX 9 / BRB. The taken path is BRANCH's code, so you can even JMP into
BRANCH_CFA and share it.`,
		Diagram: `   flag = 0  :  IP = cell after 0BRANCH        (jump)
   flag != 0 :  IP = IP + 1                      (skip the target)
   0 TEN?  ->  20          1 TEN?  ->  10`,
		Cases: []exerciseCase{
			{Input: "1 TEN?", WantStack: []uint16{10}},
			{Input: "0 TEN?", WantStack: []uint16{20}},
			{Input: "3 3 = TEN?", WantStack: []uint16{10}},
		},
	},
	{
		Key:    "HERE_COMMA",
		Title:  "HERE and ,  ( -- addr )  ( x -- )",
		Words:  []string{"HERE", ","},
		Labels: []string{"DP"},
		Goal:   "The dictionary pointer: where the next cell of the dictionary goes.",
		Explain: `The dictionary grows upward from the end of the kernel. DP is a cell that
holds the address of the first free cell, HERE pushes that address, and
, (comma) pops a value, stores it at HERE, and advances DP by one. Every
compiling word is built from comma: headers, CFAs and threads are all
"comma some cells".

DP must start at the first free cell after the dictionary. A label takes
the address of the next word that would be emitted and needs no cell of
its own, so put one where the dictionary ends: on the line just before
the ORG that places the kernel block, or as the very last line of the
file if there is no ORG. Initialise DP with that label.`,
		Hints: `Give DP its own labelled cell: "DP:" followed by 0x{YOUR_END_LABEL}. HERE is LDA
{DP} pushed. , pops into A, then needs DP in an X register: LDX takes a
page-relative address, so use LDA {DP} / XCH n instead, store through it,
and write back the incremented pointer (or INX n then XCH and STA).
The test checks that the two HEREs differ by one and that 42 landed at
the first one.`,
		Diagram: `   dictionary ... DOUBLE    DICT_END:   <- DP starts here
                            [ 42 ]   HERE 42 ,   stores 42, DP += 1
                            [    ]   HERE        pushes the new DP
   ORG B00 ... DOCOL NEXT ...           kernel block, out of the way`,
		Cases: []exerciseCase{
			{Input: "HERE 42 , HERE", Check: func(s *Scenario, m *bootedMachine) error {
				stack, _, _, _ := runCaseStack(s, m)
				if len(stack) != 2 {
					return fmt.Errorf("stack %v, want two addresses", stack)
				}
				if stack[1] != stack[0]+1 {
					return fmt.Errorf("HERE moved from %03X to %03X, want +1", stack[0], stack[1])
				}
				if s.assembled(stack[0]) {
					return fmt.Errorf("HERE = %03X is inside assembled code: DP should start at the first free cell after the dictionary", stack[0])
				}
				return expectCell(m, stack[0], 42, "after ,")
			}},
		},
	},
	{
		Key:   "CREATE",
		Title: "CREATE  ( \"name\" -- )",
		Words: []string{"CREATE"},
		Goal:  "Build a dictionary header at HERE from the next token in the input.",
		Explain: `CREATE reads the next word from the input (not from the stack) and lays
down a header for it: LINK = current HEAD, then LEN, then the packed
name, then advances DP to where the code field will go. Finally HEAD is
updated so FIND sees the new word first. After CREATE FOO the debugger's
dictionary panel shows FOO as the newest entry, marked primitive because
its code field is still empty.

Words that read the input stream while executing are called parsing
words; : and ' are the other common ones.`,
		Hints: `Call WORD with JMS {WORD}; it leaves length at WORDBUF and the packed
name after it, exactly the header layout minus LINK. So: comma HEAD,
comma the length, then copy ceil(len/2) cells from WORDBUF+1 (see how
FIND computes that with ADM 1 / SHR), then store the header start into
HEAD. Reuse your , code through a JMS if you put a subroutine label on it,
keeping the hardware stack depth in mind (4 deep, you are at 1 inside a
primitive).`,
		Diagram: `   CREATE FOO
   HERE ->  [ old HEAD ]   LINK
            [ 3        ]   LEN
            [ 'F' 'O'  ]   name
            [ 'O'  0   ]
   DP   ->  [          ]   code field, empty for now
   HEAD = address of LINK`,
		Cases: []exerciseCase{
			{Input: "CREATE FOO", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				foo, err := findWord(s, m, "FOO")
				if err != nil {
					return err
				}
				head, _ := cell(s, m, s.Forth.HeadLabel)
				if head != foo.Addr {
					return fmt.Errorf("HEAD = %03X, want FOO's address %03X", head, foo.Addr)
				}
				dp, err := cell(s, m, "DP")
				if err != nil {
					return err
				}
				// The kernel's CREATE stops after the header. Once the prelude
				// has redefined CREATE as the standard one, a code field and a
				// spare cell follow the header.
				mem := &m.cpu.RAM.mem
				standard := dp == foo.CFA+2 && mem[foo.CFA]>>12 == 0x6 && mem[foo.CFA+1] == 0
				if dp != foo.CFA && !standard {
					return fmt.Errorf("DP = %03X, want FOO's code field %03X", dp, foo.CFA)
				}
				return nil
			}},
			{Input: "CREATE FOO CREATE BARBAZ", Check: func(s *Scenario, m *bootedMachine) error {
				foo, err := findWord(s, m, "FOO")
				if err != nil {
					return err
				}
				bar, err := findWord(s, m, "BARBAZ")
				if err != nil {
					return err
				}
				if m.cpu.RAM.mem[bar.Addr] != foo.Addr {
					return fmt.Errorf("BARBAZ LINK = %03X, want FOO at %03X", m.cpu.RAM.mem[bar.Addr], foo.Addr)
				}
				return nil
			}},
		},
	},
	{
		Key:    "COLON",
		Title:  ":  ( \"name\" -- )  and STATE",
		Words:  []string{":"},
		Labels: []string{"STATE"},
		Goal:   "Start a colon definition: header, code field, and switch to compiling.",
		Explain: `: is CREATE plus two things. It commas JMP {DOCOL} into the code field
so the new word will run as a thread, and it sets STATE to non-zero.
STATE is the cell the outer loop will consult (next exercise) to decide
between executing and compiling. Nothing compiles yet, so ": FOO" at the
end of the input is a complete test: the header is there, the code field
holds JMP DOCOL, and STATE is 1.`,
		Hints: `Add a labelled STATE cell initialised to 0. The JMP {DOCOL} encoding is
just a number you can comma: write it as an immediate operand (LDM then
"JMP {DOCOL}" as the next line assembles to the right cell). Let : call
CREATE with JMS if you gave it a subroutine label.`,
		Diagram: `   : FOO
   [ LINK ][ 3 ][ FO ][ O. ][ JMP DOCOL ]        STATE = 1
                               ^ CFA      DP ->  ^ next cell`,
		Cases: []exerciseCase{
			{Input: ": FOO", Check: func(s *Scenario, m *bootedMachine) error {
				foo, err := headerOf(s, m, "FOO")
				if err != nil {
					return err
				}
				if !foo.Colon {
					return fmt.Errorf("FOO's code field holds %04X, want JMP DOCOL", m.cpu.RAM.mem[foo.CFA])
				}
				state, err := cell(s, m, "STATE")
				if err != nil {
					return err
				}
				if state == 0 {
					return fmt.Errorf("STATE is 0 after :, want non-zero (compiling)")
				}
				dp, _ := cell(s, m, "DP")
				if dp != foo.CFA+1 {
					return fmt.Errorf("DP = %03X, want %03X (one past the code field)", dp, foo.CFA+1)
				}
				return nil
			}},
		},
	},
	{
		Key:    "COMPILE",
		Title:  "compile mode in the outer loop",
		Labels: []string{"STATE", "I_COMPILE"},
		Goal:   "When STATE is set, append CFAs and literals to the dictionary instead of running them.",
		Explain: `The outer loop currently does: find, execute or push number. Compile mode
adds one decision. If STATE is non-zero and the word was found and is
not IMMEDIATE, comma its CFA. If STATE is non-zero and the token is a
number, comma LIT's CFA and then the number. IMMEDIATE words (IMMOUT is
non-zero) are executed even while compiling; that is how ; will end a
definition in the next exercise.

Label the compiling branch I_COMPILE so the test can see it exists.`,
		Hints: `The structure after JMS {FIND}: if CFAOUT is 0 go to I_TRY_NUMBER as now.
Otherwise test STATE (LDA {STATE} / JAZ execute-path) and IMMOUT; the
compile path commas CFAOUT and jumps back to I_LOOP. In I_TRY_NUMBER,
after NUMOK, test STATE again: push NUMVAL as now, or comma LIT_CFA and
NUMVAL. You will comma from three places, so a JMS-able comma subroutine
pays off.`,
		Diagram: `   : FOO DUP 5
   [ LINK ][ 3 ][ FO ][ O. ][ JMP DOCOL ][ DUP_CFA ][ LIT_CFA ][ 5 ]
                                                                    ^ DP`,
		Cases: []exerciseCase{
			{Input: ": FOO DUP 5", Check: func(s *Scenario, m *bootedMachine) error {
				foo, err := headerOf(s, m, "FOO")
				if err != nil {
					return err
				}
				dup, err := findWord(s, m, "DUP")
				if err != nil {
					return err
				}
				lit, err := findWord(s, m, "LIT")
				if err != nil {
					return err
				}
				if err := expectCell(m, foo.CFA+1, dup.CFA, "first thread cell"); err != nil {
					return err
				}
				if err := expectCell(m, foo.CFA+2, lit.CFA, "second thread cell"); err != nil {
					return err
				}
				if err := expectCell(m, foo.CFA+3, 5, "literal"); err != nil {
					return err
				}
				dp, _ := cell(s, m, "DP")
				if dp != foo.CFA+4 {
					return fmt.Errorf("DP = %03X, want %03X", dp, foo.CFA+4)
				}
				stack, _, _, _ := runCaseStack(s, m)
				if len(stack) != 0 {
					return fmt.Errorf("stack %v, want empty: DUP and 5 were executed instead of compiled", stack)
				}
				return nil
			}},
		},
	},
	{
		Key:   "SEMICOLON",
		Title: ";  IMMEDIATE",
		Words: []string{";"},
		Goal:  "Finish a definition, and with it the first real Forth compiler.",
		Explain: `; must run while compiling, so it is the first IMMEDIATE word: bit 15 of
its LEN cell is set and the outer loop executes it because IMMOUT is
non-zero. It commas EXIT's CFA and sets STATE back to 0. From here on
": SQ DUP * ;" defines a word you can call, and definitions can use
earlier definitions, so the language grows from inside.`,
		Hints: `The header LEN cell is 0x8001 for a one-character immediate word. The
body is two commas and a store. Check the dictionary panel after running
": SQ DUP * ; 7 SQ" and step SQ with w to watch the thread you compiled
execute.`,
		Diagram: `   : SQ DUP * ;
   [ LINK ][ 2 ][ SQ ][ JMP DOCOL ][ DUP_CFA ][ STAR_CFA ][ EXIT_CFA ]
   7 SQ  ->  49                                            STATE = 0`,
		Cases: []exerciseCase{
			{Input: ": SQ DUP * ; 7 SQ", WantStack: []uint16{49}, Check: func(s *Scenario, m *bootedMachine) error {
				state, err := cell(s, m, "STATE")
				if err != nil {
					return err
				}
				if state != 0 {
					return fmt.Errorf("STATE = %d after ;, want 0", state)
				}
				return nil
			}},
			{Input: ": SQ DUP * ; : QUAD SQ SQ ; 3 QUAD", WantStack: []uint16{81}},
			{Input: ": TWICE 2 * ; 21 TWICE", WantStack: []uint16{42}},
		},
	},
	{
		Key:    "REVEAL",
		Title:  "hide a word until ;",
		Labels: []string{"REVEAL"},
		Goal:   "A definition must not find itself: publish the new word at ; instead of at :.",
		Explain: `Right now CREATE stores the new header in HEAD at once, so while FOO is
being compiled FIND already returns FOO. Two things go wrong. A slip
that mentions the word inside itself compiles silently into endless
recursion. And the standard idiom of redefining a word in terms of its
old self cannot work:

    : X 10 ;   : X X 1 + ;   X        should leave 11

In standard Forth the second X calls the first, because a word stays
invisible until its ; is reached. There are two classic ways to do it.

Reveal: do not link the header into the chain until ;.
Smudge: link it in, but spoil its LEN cell so FIND cannot match it, and
repair the cell at ;.

Either one passes. CREATE used on its own keeps publishing at once; only
: hides.`,
		Hints: `Reveal needs one new cell next to HEAD, say PENDING. In :, right after
the call to CREATE, HEAD holds the new header. Save that in PENDING, then
put HEAD back to what it was. The old value is in the new header's LINK
cell, one LDN away. In ;, copy PENDING to HEAD.

Smudge needs no cell. FIND masks LEN with 0x7FFF before comparing, so
setting bit 14 on the LEN cell at HEAD+1 (ORM 0x4000) gives a length no
token can have. ; clears it again (ANM 0xBFFF).

Put the label REVEAL on the instructions in ; that make the word
visible. The test uses that label to see that you have started.`,
		Diagram: `   : X X 1 + ;
     | |
     | FIND runs here: it must return the old X, not the new one
     the header of the new X is built here

   while compiling:   FIND sees  ... old X ...
   after ;        :   FIND sees  new X, then ... old X ...`,
		Cases: []exerciseCase{
			{Input: ": X 10 ; : X X 1 + ; X", WantStack: []uint16{11}},
			{Input: ": FOO FOO", WantErr: 1},
			{Input: ": SQ DUP * ; 7 SQ", WantStack: []uint16{49}},
			{Input: ": ONE 1 ; : TWO ONE ONE + ; TWO", WantStack: []uint16{2}},
		},
	},
	{
		Key:   "EMIT",
		Title: "EMIT  ( c -- )",
		Words: []string{"EMIT"},
		Goal:  "Send one character to the output tape: the machine's first way to say something.",
		Explain: `So far every result had to be read off the stack in the debugger. EMIT
takes a character code from the stack and writes it to the output
device. Everything a Forth prints, from numbers to error messages, goes
through EMIT.

The machine has an output tape on port 8. The debugger shows it under
Tapes, as text and as raw words. The tests read it back as a string.`,
		Hints: `OUT n sends A to port n, so the whole word is a pop and OUT 8.
Character codes are ASCII: 72 is H, 73 is I, 42 is *, 32 is a space.`,
		Diagram: `   72 EMIT 73 EMIT        out: HI        stack empty`,
		Cases: []exerciseCase{
			{Input: "72 EMIT 73 EMIT", WantStack: []uint16{}, WantOut: "HI"},
			{Input: "42 DUP DUP EMIT EMIT EMIT", WantStack: []uint16{}, WantOut: "***"},
			{Input: ": STAR 42 EMIT ; STAR STAR", WantStack: []uint16{}, WantOut: "**"},
		},
	},
	{
		Key:   "SLASHMOD",
		Title: "/MOD  ( n d -- rem quot )",
		Words: []string{"/MOD"},
		Goal:  "Division with remainder by repeated subtraction: the tool for taking a number apart into digits.",
		Explain: `SAP3 cannot divide, just as it cannot multiply. /MOD divides n by d and
leaves both results: the remainder below, the quotient on top. Printing
a number needs exactly this pair, since n 10 /MOD gives the last digit
and the rest of the number.

Subtract d from n until the result goes negative, counting the rounds.
The count is the quotient. The last subtraction went one too far, so add
d back once to get the remainder.

This version is for n from 0 to 32767 and d above 0. The sign bit is how
the loop notices that it has gone too far, so it cannot also be part of
n. Dividing by zero would never end; treat it as an error instead.`,
		Hints: `Keep the running value in A and the count in an X register: CLA / XCH n
zeroes it, INX n counts. Leave X8 pointing at d, then SBN 8 subtracts and
ADN 8 adds back. JAM leaves the loop. Store the remainder over n and the
quotient over d.
For d = 0, test first and JMP {I_ERROR}, as CREATE does for a missing
name.`,
		Diagram: `   17 5 /MOD
   A:  17 -> 12 -> 7 -> 2 -> -3      three rounds stayed non-negative
                             +5      one step back: remainder 2
   [ 17 5 ]  ->  [ 2 3 ]             rem 2, quot 3`,
		Cases: []exerciseCase{
			{Input: "17 5 /MOD", WantStack: []uint16{2, 3}},
			{Input: "20 5 /MOD", WantStack: []uint16{0, 4}},
			{Input: "3 5 /MOD", WantStack: []uint16{3, 0}},
			{Input: "0 5 /MOD", WantStack: []uint16{0, 0}},
			{Input: "12345 10 /MOD", WantStack: []uint16{5, 1234}},
			{Input: "7 0 /MOD", WantErr: 1},
		},
	},
	{
		Key:   "DOT",
		Title: ".  ( n -- )",
		Words: []string{"."},
		Goal:  "Print a number in decimal, followed by a space.",
		Explain: `. (dot) pops a number and prints it as signed decimal with one space
after it, so that 1 . 2 . prints "1 2 ".

n 10 /MOD produces the digits from the right: 123 gives 3, then 2, then
1. They have to be printed from the left. A stack reverses order for
free: push each remainder, count them, then pop and print that many.
The data stack is right there, and the digits sit safely on top of
whatever the caller left on it.

A digit becomes its character by adding 48, the code of "0". Zero still
prints one digit, which falls out by itself if you divide first and test
afterwards. For a negative number print "-" (45) and carry on with the
magnitude.`,
		Hints: `You can call /MOD from machine code: push the number and 10, then JMS to
the label on your /MOD code. It returns with rem and quot on the stack.
Pop quot. If it is zero the dividing is done; otherwise push it back and
go round again. The remainders pile up underneath by themselves.
Count digits in a register /MOD does not use, and loop the printing with
DSZ. Test the sign with JAM before the first division; CMA then ADM 1
negates A. Mind that LDM overwrites A when you load the "-".
Inside /MOD you are two levels deep on the hardware stack, which is fine.`,
		Diagram: `   123 .
   divide:  [ 123 ] -> [ 3 12 ] -> [ 3 2 1 ] -> [ 3 2 1 0 ]    quot 0: stop
   print :  pop 1, pop 2, pop 3, each + 48          out: 123 and a space`,
		Cases: []exerciseCase{
			{Input: "7 .", WantStack: []uint16{}, WantOut: "7 "},
			{Input: "42 .", WantStack: []uint16{}, WantOut: "42 "},
			{Input: "0 .", WantStack: []uint16{}, WantOut: "0 "},
			{Input: "12345 .", WantStack: []uint16{}, WantOut: "12345 "},
			{Input: "1 2 + . 10 .", WantStack: []uint16{}, WantOut: "3 10 "},
			{Input: "9 42 .", WantStack: []uint16{9}, WantOut: "42 "},
			{Input: "3 5 - .", WantStack: []uint16{}, WantOut: "-2 "},
		},
	},
	{
		Key:   "IMMEDIATE",
		Title: "IMMEDIATE  ( -- )",
		Words: []string{"IMMEDIATE"},
		Goal:  "Let Forth code mark its own words as immediate, so new compiling words can be defined.",
		Explain: `; is immediate because you wrote 0x8001 into its header by hand.
IMMEDIATE does the same to the newest word in the dictionary at run
time: it sets bit 15 of that word's LEN cell. It is used right after the
closing ; of a definition.

An immediate word runs while a definition is being compiled, instead of
being compiled into it. That is the hook for extending the compiler
itself. The next exercises add IF and BEGIN, which are nothing but
immediate words that use HERE and , at compile time.`,
		Hints: `HEAD holds the address of the newest header, and LEN is the cell after
it. Get that address into an X register (LDA {HEAD} / XCH n / INX n),
then LDN, ORM with 0x8000, STN.
The debugger's dictionary panel marks the word IMM afterwards.`,
		Diagram: `   : SEVEN 7 ; IMMEDIATE          LEN of SEVEN: 0005 -> 8005
   : BAR SEVEN ;
         |
         runs right here and pushes 7.   BAR's thread: [ JMP DOCOL ][ EXIT ]`,
		Cases: []exerciseCase{
			{Input: ": SEVEN 7 ; IMMEDIATE : BAR SEVEN ;", WantStack: []uint16{7}, Check: func(s *Scenario, m *bootedMachine) error {
				seven, err := findWord(s, m, "SEVEN")
				if err != nil {
					return err
				}
				if !seven.Imm {
					return fmt.Errorf("LEN cell of SEVEN is %04X, want bit 15 set", m.cpu.RAM.mem[seven.Addr+1])
				}
				bar, err := findWord(s, m, "BAR")
				if err != nil {
					return err
				}
				exit, err := findWord(s, m, "EXIT")
				if err != nil {
					return err
				}
				return expectCell(m, bar.CFA+1, exit.CFA, "BAR's thread should be empty, first cell")
			}},
			{Input: ": SEVEN 7 ; IMMEDIATE : BAR SEVEN ; DROP BAR BAR", WantStack: []uint16{}},
			{Input: ": SEVEN 7 ; : BAR SEVEN ; BAR", WantStack: []uint16{7}},
		},
	},
	{
		Key:   "IF_THEN",
		Title: "IF and THEN",
		Words: []string{"IF", "THEN"},
		Goal:  "Conditional code inside a definition, built from 0BRANCH and a hole that is filled in later.",
		Explain: `flag IF ... THEN runs the part between IF and THEN only when the flag is
non-zero. You hand-compiled this shape for TEN?: 0BRANCH, a target
address, the code. Now the compiler does it.

IF cannot know its target yet, because the code after it has not been
compiled. So it compiles 0BRANCH and a placeholder cell, and leaves the
address of that cell on the data stack. THEN runs later, at the moment
when HERE is exactly the address to jump to, and stores HERE into the
placeholder.

Both are immediate: they run at compile time and their only product is
cells in the dictionary. The data stack is free for them to pass the
address along, because compiling leaves it balanced. Nothing of IF or
THEN exists at run time, only the 0BRANCH they laid down.`,
		Hints: `IF: comma the CFA of 0BRANCH. Load it with LDM followed by the 0x{...}
of its code label, as ; does for EXIT. Then push HERE, which is
LDA {DP}. Then comma a 0 to reserve the cell: the comma pops the 0 and
leaves HERE on the stack.
THEN: pop the address into an X register, load HERE, STN through it.
Both headers need bit 15: LEN is 0x8002 and 0x8004.
After ": T IF 10 THEN 20 ;" find T's thread in the debugger's memory
view. The cell after 0BRANCH holds the address of the LIT before 20.`,
		Diagram: `   : T IF 10 THEN 20 ;

   [ JMP DOCOL ][ 0BRANCH ][ hole ][ LIT ][ 10 ][ LIT ][ 20 ][ EXIT ]
                              |                   ^
                              +-------------------+   stored by THEN
   IF leaves the address of the hole on the stack. THEN pops it.`,
		Cases: []exerciseCase{
			{Input: ": T IF 10 THEN 20 ; 1 T", WantStack: []uint16{10, 20}},
			{Input: ": T IF 10 THEN 20 ; 0 T", WantStack: []uint16{20}},
			{Input: ": T IF 10 THEN ; 0 T 5 T", WantStack: []uint16{10}},
			{Input: ": T IF 10 THEN 20 ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				t, err := findWord(s, m, "T")
				if err != nil {
					return err
				}
				zb, err := findWord(s, m, "0BRANCH")
				if err != nil {
					return err
				}
				if err := expectCell(m, t.CFA+1, zb.CFA, "first thread cell should be 0BRANCH"); err != nil {
					return err
				}
				return expectCell(m, t.CFA+2, t.CFA+5, "the hole should hold the address just past LIT 10")
			}},
			{Input: ": ABS DUP 0 < IF 0 SWAP - THEN ; 3 5 - ABS 7 ABS", WantStack: []uint16{2, 7}},
		},
	},
	{
		Key:   "BRACKET_TICK",
		Title: "[']  ( \"name\" -- )",
		Words: []string{"[']"},
		Goal:  "Get the address of a word into a definition as data: the one tool needed to write compiling words in Forth.",
		Explain: `IF had to comma the CFA of 0BRANCH. In assembly that was easy: you wrote
its label and the assembler filled in the address. A definition written
in Forth has no assembler to ask. It needs a way to say "the address of
that word, as a number".

['] (bracket-tick) is that way. It is immediate and it parses: it reads
the next token from the input, looks it up, and compiles LIT followed by
the word's CFA. When the definition runs later, the CFA is pushed.

    : T ['] DUP ;      T's thread: [ JMP DOCOL ][ LIT ][ DUP_CFA ][ EXIT ]

Notice that DUP is not called, and not compiled as a call either. It is
looked up while T is being compiled, and from then on it is only a
number in T's thread. An unknown name is an error, like any unknown
token.`,
		Hints: `This is CREATE's opening and the number path of compile mode put
together. JMS {WORD}, then JMS {FIND}, then look at CFAOUT: zero means
not found, so JMP {I_ERROR}. Otherwise comma LIT's CFA and then the CFA
you found, the same two commas the outer loop does for a number.
The header: LEN is 0x8003 and the name cells are 0x5B27 and 0x5D00.
The brackets in the name are only a naming habit for immediate words.`,
		Diagram: `   : T ['] DUP ;      T
         |
         runs while T is being compiled: reads "DUP" and finds its CFA

   compile time:  [ LIT ][ DUP_CFA ] goes into T
   run time    :  T pushes DUP_CFA                 stack [ DUP_CFA ]`,
		Cases: []exerciseCase{
			{Input: ": T ['] DUP ; T", Check: func(s *Scenario, m *bootedMachine) error {
				dup, err := findWord(s, m, "DUP")
				if err != nil {
					return err
				}
				stack, _, _, err := runCaseStack(s, m)
				if err != nil {
					return err
				}
				if len(stack) != 1 || stack[0] != dup.CFA {
					return fmt.Errorf("stack %v, want [%d]: the CFA of DUP, %03X", stack, dup.CFA, dup.CFA)
				}
				return nil
			}},
			{Input: ": T ['] DUP ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				t, err := findWord(s, m, "T")
				if err != nil {
					return err
				}
				for i, name := range []string{"LIT", "DUP", "EXIT"} {
					w, err := findWord(s, m, name)
					if err != nil {
						return err
					}
					if err := expectCell(m, t.CFA+1+uint16(i), w.CFA, "thread cell "+itoa(i+1)+" should be the CFA of "+name); err != nil {
						return err
					}
				}
				return nil
			}},
			{Input: ": T ['] + ['] - ; T", Check: func(s *Scenario, m *bootedMachine) error {
				plus, err := findWord(s, m, "+")
				if err != nil {
					return err
				}
				minus, err := findWord(s, m, "-")
				if err != nil {
					return err
				}
				stack, _, _, err := runCaseStack(s, m)
				if err != nil {
					return err
				}
				if len(stack) != 2 || stack[0] != plus.CFA || stack[1] != minus.CFA {
					return fmt.Errorf("stack %v, want [%d %d]: the CFAs of + and -", stack, plus.CFA, minus.CFA)
				}
				return nil
			}},
			{Input: ": T ['] NOSUCH ;", WantErr: 1},
		},
	},
	{
		Key:     "ELSE",
		Title:   "a prelude, and ELSE written in Forth",
		Prelude: []string{"ELSE"},
		Goal:    "Move the rest of the language out of assembly: the first word defined in Forth source that the machine reads at start-up.",
		Explain: `Everything so far lives in interpreter.asm. But the kernel can compile
now, so new words no longer need assembly. They can be Forth source that
the machine reads before anything else. That source is called a prelude.

Create the file forth/prelude.fs. The test runner and the debugger put
its contents on the token tape in front of every input. The kernel does
not know the difference. It just reads tokens, and by the time it gets
to your input, the prelude's words are in the dictionary.

The first word to write there is ELSE.

    flag IF a ELSE b THEN      runs a for a true flag, b for a false one

ELSE sits between the two parts and has two jobs. The true part must
not fall into the false part, so ELSE compiles an unconditional BRANCH
with a new hole, to be filled by THEN. And IF's hole can be filled now:
a false flag has to land right behind that BRANCH, at the start of the
false part. So ELSE takes one hole address off the stack and leaves
another. THEN needs no change.

Three moments are in play, and it helps to keep them apart:
  1. the prelude loads :  ELSE itself is compiled
  2. ELSE runs         :  while some other word T is being compiled
  3. T runs            :  only the BRANCH that ELSE laid down is left
['] BRANCH is resolved at moment 1. The commas happen at moment 2.`,
		Hints: `The file holds ordinary Forth, one definition per line:

    : ELSE ... ; IMMEDIATE

A line that starts with a backslash and a space is a comment. The loader
drops those lines, because the kernel has no comment word yet.

The body, in the order things have to happen, since HERE moves with
every comma:
    ['] BRANCH ,      compile the BRANCH
    HERE 0 ,          the new hole: leave its address, reserve the cell
    SWAP              bring IF's hole address to the top
    HERE SWAP !       point IF's hole at the start of the false part
Write the stack down after each step. It starts as ( hole1 ) and has to
end as ( hole2 ).

Words in a definition are looked up when the definition is compiled, so
everything ELSE uses must already exist: ['] , HERE SWAP ! IMMEDIATE.

In the debugger, "past prelude" (p) runs until the machine has read the
prelude and is about to read your input. To watch the prelude itself
being compiled, use "to entry" (e) and then step by word (w). Press
reassemble (a) after editing the file.`,
		Diagram: `   : T IF 10 ELSE 20 THEN ;

   [ 0BRANCH ][ hole1 ][ LIT ][ 10 ][ BRANCH ][ hole2 ][ LIT ][ 20 ][ EXIT ]
                  |                               |      ^            ^
                  +-------------------------------|------+ by ELSE    |
                                                  +-------------------+ by THEN`,
		Cases: []exerciseCase{
			{Input: ": T IF 10 ELSE 20 THEN ; 1 T 0 T", WantStack: []uint16{10, 20}},
			{Input: ": T IF 1 ELSE 2 THEN 3 ; 0 T", WantStack: []uint16{2, 3}},
			{Input: ": T IF 1 ELSE 2 THEN 3 ; 7 T", WantStack: []uint16{1, 3}},
			{Input: ": T IF 10 ELSE 20 THEN ;", WantStack: []uint16{}},
			{Input: ": SIGN 0 < IF 45 ELSE 43 THEN EMIT ; 3 5 - SIGN 5 SIGN", WantStack: []uint16{}, WantOut: "-+"},
		},
	},
	{
		Key:     "BEGIN_UNTIL",
		Title:   "BEGIN and UNTIL, in Forth",
		Prelude: []string{"BEGIN", "UNTIL"},
		Goal:    "A loop: repeat a stretch of code until a flag comes out true.",
		Explain: `BEGIN ... flag UNTIL repeats the part in between until the flag is true.
It is the backward twin of IF. There is no hole this time, because a
backward target is already known when it is needed.

BEGIN compiles nothing at all. It leaves HERE on the stack: the address
the loop will jump back to. UNTIL compiles 0BRANCH followed by that
address. A false flag jumps back, a true flag falls through.

With this the language can loop. Words like FACT below are written in
Forth, compiled by a compiler that is itself partly written in Forth,
and run by your inner interpreter.`,
		Hints: `Two more lines in forth/prelude.fs, both IMMEDIATE.
BEGIN does at compile time exactly what HERE does, so its body is one
word. UNTIL is two commas: the CFA of 0BRANCH, then the address BEGIN
left. That address is already on the stack when UNTIL starts. Put the
CFA on top of it with ['] and think about which of the two the first
comma takes.
A loop body must leave the stack as it found it, apart from the flag.
Step ": T 0 BEGIN 1 + DUP 3 = UNTIL ; T" with w and watch IP jump back.
Not tested, and one line each once these work: AGAIN, a loop with no
exit test, is UNTIL with the other branch word.`,
		Diagram: `   : COUNT 0 BEGIN 1 + DUP 5 = UNTIL ;

   [ LIT ][ 0 ][ LIT ][ 1 ][ + ][ DUP ][ LIT ][ 5 ][ = ][ 0BRANCH ][ addr ][ EXIT ]
                 ^                                                     |
                 +-----------------------------------------------------+
                 BEGIN left this address on the stack; UNTIL compiled it`,
		Cases: []exerciseCase{
			{Input: ": COUNT 0 BEGIN 1 + DUP 5 = UNTIL ; COUNT", WantStack: []uint16{5}},
			{Input: ": T BEGIN 1 UNTIL ;", WantStack: []uint16{}},
			{Input: ": STARS BEGIN 42 EMIT 1 - DUP 0 = UNTIL DROP ; 3 STARS", WantStack: []uint16{}, WantOut: "***"},
			{Input: ": DOWN BEGIN DUP . 1 - DUP 0 = UNTIL DROP ; 3 DOWN", WantStack: []uint16{}, WantOut: "3 2 1 "},
			{Input: ": FACT 1 SWAP BEGIN SWAP OVER * SWAP 1 - DUP 0 = UNTIL DROP ; 5 FACT .", WantStack: []uint16{}, WantOut: "120 "},
		},
	},
	{
		Key:   "ABORT",
		Title: "ABORT  ( i*x -- )",
		Words: []string{"ABORT"},
		Goal:  "A warm start: throw away both stacks, leave compile state, carry on with the next word of input.",
		Explain: `When something goes wrong in the middle of a program, the stacks are in
an unknown state and there is no sensible place to return to. ABORT is
Forth's answer: do not return at all. Empty the data stack, empty the
return stack, go back to interpreting, and read the next word.

It is a word like any other, so programs can call it. It is also where
every error will end up in the next exercise.

Your kernel already contains almost all of it. OUTER loads both stack
pointers with their start values and falls into the loop.`,
		Hints: `Clear STATE and JMP {OUTER}. There is no BRB. ABORT never goes back to
its caller, which may be several colon words deep. Their return
addresses are on the return stack, and resetting X7 forgets them all.
The JSN that called ABORT leaves one entry on the hardware stack. That
stack wraps around, so the entry is simply overwritten later.`,
		Diagram: `   1 2 3 ABORT 4

   data stack  :  [ 1 2 3 ]  ->  [ ]  ->  [ 4 ]
   return stack:  anything   ->  [ ]
   STATE       :  anything   ->  0
   input       :  carries on with the next token`,
		Cases: []exerciseCase{
			{Input: "1 2 3 ABORT 4", WantStack: []uint16{4}},
			{Input: "1 2 ABORT", WantStack: []uint16{}},
			{Input: ": BAIL 1 2 ABORT 3 ; BAIL 9", WantStack: []uint16{9}, Check: returnStackEmpty},
			{Input: ": DEEP ABORT ; : WRAP 5 DEEP 6 ; 1 WRAP 2", WantStack: []uint16{2}, Check: returnStackEmpty},
		},
	},
	{
		Key:    "ERRORS",
		Title:  "errors abort instead of halting",
		Labels: []string{"ERRORS"},
		Goal:   "An unknown word should cost one error, not the whole session.",
		Explain: `Today the first unknown token stops the machine, and if it happened
inside a definition STATE is left at 1. A Forth at a terminal does not
die on a typing mistake. It rejects the word, aborts, and waits for more.

Make I_ERROR do that: count the error, then go to ABORT. The stacks are
emptied, STATE is 0 again, and the outer loop reads on.

The machine still has to tell the test how it went. Keep the number of
errors in a new cell called ERRORS, and at the clean exit copy it to
ERRFLAG. Zero still means success, and 2 means two errors on the way.

A definition that was being compiled when the error struck is simply
abandoned. If you hid words by the reveal method it was never linked
in; with the smudge method it stays in the chain, unfindable.

The inputs below put each bad word last on its line. A newline is
whitespace to WORD, so nothing depends on that yet. The next exercise
is about why they are written this way.`,
		Hints: `ERRORS is one more cell in your variables block, starting at 0.
I_ERROR: load ERRORS, ADM 1, store it back, JMP to the code of ABORT.
I_DONE: LDA {ERRORS} where it now has CLA.
Every path that used to end in I_ERROR's HLT now carries on, including
CREATE without a name and division by zero.
Optional and not tested: EMIT a "?" (63) in I_ERROR, so the output tape
shows that something was rejected.`,
		Diagram: `   1 FOO          error 1, stack cleared
   2 BAR          error 2, stack cleared
   3              end of input

   stack [ 3 ]       ERRORS = 2       ERRFLAG = 2 at HLT`,
		Cases: []exerciseCase{
			{Input: "1 FOO\n2", WantStack: []uint16{2}, WantErr: 1},
			{Input: "1 FOO\n2 BAR\n3", WantStack: []uint16{3}, WantErr: 2},
			{Input: "42", WantStack: []uint16{42}},
			{Input: ": T 1 NOSUCH", WantStack: []uint16{}, WantErr: 1, Check: func(s *Scenario, m *bootedMachine) error {
				state, err := cell(s, m, "STATE")
				if err != nil {
					return err
				}
				if state != 0 {
					return fmt.Errorf("STATE = %d after the error, want 0", state)
				}
				return notFindable(s, m, "T")
			}},
			{Input: "5 7 0 /MOD\n9", WantStack: []uint16{9}, WantErr: 1},
			{Input: "1 CREATE", WantStack: []uint16{}, WantErr: 1},
		},
	},
	{
		Key:    "SKIPLINE",
		Title:  "after an error, skip the rest of the line",
		Labels: []string{"I_SKIPLINE"},
		Goal:   "Words that follow a failed word on its line were written assuming it worked. Do not run them.",
		Explain: `Take ": T 1 NOSUCH 2 ; 5". After the abort the loop reads on: 2 is
pushed, ; runs outside any definition, 5 is pushed. The rest of the line
was written for a situation that no longer exists.

Forth's rule is that an error discards the remainder of the line it
happened on, and the next line starts fresh. Here a line ends at a
newline character, code 10.

There is a trap. WORD has already consumed the character that ended the
bad token. If that character was the newline, the line is over, and
skipping to the next newline would throw away a whole innocent line. So
the error path has to know which character ended the last token, and
only WORD can tell it.`,
		Hints: `In WORD at W_END, A holds (delimiter - 0x21) when a delimiter ended the
token, and 0 at the end of input. Store that in a new cell before the
XCH that overwrites A.
In I_ERROR, after counting, load the cell. Zero means end of input:
abort. Add 0x17, which is 0x21 - 0x0A. Zero now means the delimiter was
a newline: abort. Otherwise read characters with INP 1 until one is 0
or 10, then abort. Put the label I_SKIPLINE on that reading loop.
INP at the end of the tape keeps returning 0, so the loop cannot hang.`,
		Diagram: `   1 2 FOO 3 4 \n 5 6
           |
           error here: 3 and 4 are read and thrown away,
           the next line runs normally            stack [ 5 6 ]

   1 FOO \n 5 6
          |
          WORD already consumed this newline: skip nothing`,
		Cases: []exerciseCase{
			{Input: "1 2 FOO 3 4\n5 6", WantStack: []uint16{5, 6}, WantErr: 1},
			{Input: "1 FOO\n5 6", WantStack: []uint16{5, 6}, WantErr: 1},
			{Input: "FOO", WantStack: []uint16{}, WantErr: 1},
			{Input: "1 2\n3", WantStack: []uint16{1, 2, 3}},
			{Input: ": T 1 NOSUCH 2 ;\n: U 7 ; U", WantStack: []uint16{7}, WantErr: 1, Check: func(s *Scenario, m *bootedMachine) error {
				return notFindable(s, m, "T")
			}},
			{Input: "FOO BAR\nBAZ\n1", WantStack: []uint16{1}, WantErr: 2},
		},
	},
	{
		Key:     "AGAIN",
		Title:   "AGAIN, and two ways out of an endless loop",
		Prelude: []string{"AGAIN"},
		Goal:    "A loop with no exit test of its own, left from the inside.",
		Explain: `BEGIN ... AGAIN repeats for ever. UNTIL compiled a conditional jump
back to BEGIN. AGAIN compiles an unconditional one.

A loop that cannot end is only useful if something inside can leave it.
You already have two such words.

EXIT returns from the word that contains the loop. It is the same cell
that ; puts at the end of every definition, used in the middle. That is
safe here because the loop keeps nothing on the return stack: the top
entry still belongs to the caller.

ABORT leaves everything at once, however deep.`,
		Hints: `One line in forth/prelude.fs. It is UNTIL with the other branch word.
EXIT is an ordinary dictionary word, so inside a definition it is simply
compiled. Put it inside IF ... THEN to leave on a condition.
In the debugger, step ": T 0 BEGIN 1 + DUP 3 = IF EXIT THEN AGAIN ; T"
by word and watch the return stack: one entry while T runs, and EXIT in
the middle of the thread pops it.
The EXIT that ; adds after AGAIN can never be reached. It is still
there, because ; does not know that.`,
		Diagram: `   : T BEGIN 42 EMIT AGAIN ;

   [ JMP DOCOL ][ LIT ][ 42 ][ EMIT ][ BRANCH ][ addr ][ EXIT ]
                  ^                               |       never reached
                  +-------------------------------+`,
		Cases: []exerciseCase{
			{Input: ": T 0 BEGIN 1 + DUP 5 = IF EXIT THEN AGAIN ; T", WantStack: []uint16{5}, Check: returnStackEmpty},
			{Input: ": T BEGIN 42 EMIT ABORT AGAIN ; T 7", WantStack: []uint16{7}, WantOut: "*"},
			{Input: ": COUNT 0 BEGIN 1 + DUP 3 = IF EXIT THEN AGAIN ; COUNT COUNT +", WantStack: []uint16{6}},
			{Input: ": T BEGIN AGAIN ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				e, err := findWord(s, m, "T")
				if err != nil {
					return err
				}
				// BEGIN compiled nothing, so the loop starts right after JMP DOCOL.
				return expectThread(s, m, "T", "BRANCH", int(e.CFA+1), "EXIT")
			}},
		},
	},
	{
		Key:     "WHILE_REPEAT",
		Title:   "WHILE and REPEAT",
		Prelude: []string{"WHILE", "REPEAT"},
		Goal:    "A loop that tests before the body, so that it can run zero times.",
		Explain: `BEGIN ... UNTIL tests at the end, so its body always runs at least
once. The STARS word from the BEGIN exercise shows the cost: 0 STARS
does not print nothing. It prints a star, wraps to 65535 and carries on.

BEGIN cond WHILE body REPEAT tests first. A false flag at WHILE jumps
past REPEAT. Otherwise the body runs and REPEAT jumps back to BEGIN.

Nothing new is needed at run time. WHILE is what IF does: a 0BRANCH with
a hole. REPEAT is AGAIN followed by THEN: jump back, then fill the hole
with the address after the loop.

What is new is that two addresses are waiting on the stack at compile
time: BEGIN's loop start and WHILE's hole. REPEAT needs the loop start
first, for its BRANCH, and the hole second. One of the two words has to
put them in the right order.

You cannot write IF inside the definition of WHILE to reuse it. IF is
immediate, so it would run on the spot, while WHILE is being compiled.
Spell out what IF does. (Standard Forth has POSTPONE for this. You
build it later, once FIND is a word.)`,
		Hints: `Two lines in the prelude, both IMMEDIATE.
Write the compile-time stack next to each word:
    BEGIN   ( -- start )
    WHILE   ( start -- ? ? )
    REPEAT  ( ? ? -- )
The standard choice is that WHILE leaves the hole underneath and the
loop start on top, so one SWAP in WHILE and none in REPEAT.
Everything else you have written before: the two commas of IF, the two
commas of AGAIN, and the HERE SWAP ! of THEN.`,
		Diagram: `   : DOWN BEGIN DUP WHILE DUP . 1 - REPEAT DROP ;

   [ DUP ][ 0BRANCH ][ hole ][ DUP ][ . ][ LIT ][ 1 ][ - ][ BRANCH ][ start ][ DROP ][ EXIT ]
     ^                  |                                               |       ^
     +------------------|-----------------------------------------------+       |
                        +-------------------------------------------------------+
   start: left by BEGIN, compiled by REPEAT.   hole: left by WHILE, filled by REPEAT.`,
		Cases: []exerciseCase{
			{Input: ": DOWN BEGIN DUP WHILE DUP . 1 - REPEAT DROP ; 3 DOWN", WantStack: []uint16{}, WantOut: "3 2 1 "},
			{Input: ": DOWN BEGIN DUP WHILE DUP . 1 - REPEAT DROP ; 0 DOWN 9", WantStack: []uint16{9}, Check: printsNothing},
			{Input: ": SUM 0 SWAP BEGIN DUP WHILE SWAP OVER + SWAP 1 - REPEAT DROP ; 4 SUM 0 SUM", WantStack: []uint16{10, 0}},
			{Input: ": EVENS BEGIN DUP WHILE DUP 2 /MOD DROP 0 = IF DUP . THEN 1 - REPEAT DROP ; 6 EVENS", WantStack: []uint16{}, WantOut: "6 4 2 "},
			{Input: ": T BEGIN DUP WHILE 1 - REPEAT ;", WantStack: []uint16{}},
		},
	},
	{
		Key:     "CONSTANT",
		Title:   "CONSTANT  ( n \"name\" -- )",
		Prelude: []string{"CONSTANT"},
		Goal:    "A word that makes words: the first defining word written in Forth.",
		Explain: `7 CONSTANT SEVEN creates a word SEVEN that pushes 7.

Until now only : could add a word to the dictionary, and : is assembly.
CONSTANT is a colon word in the prelude that builds another word each
time it runs. It can, because the two tools : is made of are ordinary
words: CREATE lays down a header, and , adds cells after it.

CREATE reads the name itself. It takes the next token of the input at
the moment CONSTANT runs, which is the word that follows CONSTANT.

The body to build is the one ": SEVEN 7 ;" would give:

    [ JMP DOCOL ][ LIT ][ 7 ][ EXIT ]

You assembled exactly that by hand for FIVE. Three of the four cells are
easy now: the address of LIT, the value from the stack, the address of
EXIT. The first one is a machine instruction, and Forth has no assembler
to produce it. But every colon word starts with that same cell, and @
can read a cell out of memory.

Three moments again:
  1. the prelude loads :  CONSTANT is compiled
  2. CONSTANT runs     :  SEVEN is built
  3. SEVEN runs        :  7 is pushed`,
		Hints: `One line in the prelude. CONSTANT is not IMMEDIATE: it is used outside
definitions and runs when the outer loop meets it.
CREATE has to come first. It writes the header at HERE, and the commas
must land right behind it. The value waits on the stack meanwhile.
For the first cell: ['] X pushes the address of X's code, and @ fetches
what is stored there. Take any colon word that exists when CONSTANT is
compiled.
CREATE does not hide the new word, so it is findable at once.
In the debugger run "7 CONSTANT SEVEN" and compare SEVEN with FIVE in
the memory view, cell for cell.
CREATE with no name after it goes to I_ERROR, from inside CONSTANT.
The abort takes care of the return stack.`,
		Diagram: `   7 CONSTANT SEVEN

   start :  stack [ 7 ]        input left: SEVEN
   CREATE:  [ LINK ][ 5 ][ SE ][ VE ][ N  ]        header, at HERE
   commas:  [ JMP DOCOL ][ LIT ][ 7 ][ EXIT ]      code and thread
   end   :  stack [ ]          SEVEN is an ordinary colon word`,
		Cases: []exerciseCase{
			{Input: "7 CONSTANT SEVEN SEVEN", WantStack: []uint16{7}},
			{Input: "7 CONSTANT SEVEN SEVEN SEVEN +", WantStack: []uint16{14}},
			{Input: "3 CONSTANT A 4 CONSTANT B A B * B A -", WantStack: []uint16{12, 1}},
			{Input: "7 CONSTANT SEVEN : T SEVEN 1 + ; T", WantStack: []uint16{8}},
			{Input: "7 CONSTANT SEVEN", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectConstant(s, m, "SEVEN", 7)
			}},
			{Input: "1 CONSTANT", WantStack: []uint16{}, WantErr: 1, Check: returnStackEmpty},
		},
	},
	{
		Key:     "VARIABLE",
		Title:   "VARIABLE  ( \"name\" -- )",
		Prelude: []string{"VARIABLE"},
		Goal:    "Named storage: a word that pushes the address of a cell of its own.",
		Explain: `VARIABLE X creates a word X that pushes an address. The cell at that
address belongs to X:

    5 X !       store 5
    X @         fetch it again

So a variable is a constant whose value is the address of a reserved
cell. Reserving a cell is something you have done already: HERE 0 , is
how IF made its hole. It leaves the address and moves DP past the cell.

CONSTANT is now called from inside another colon word, and it still
reads the name from the input. A parsing word takes whatever comes next
on the tape, no matter how deep in a call chain it sits.

Classic Forths keep the cell behind the header, inside the word, and
give every CREATEd word the behaviour "push my own address". That needs
a second kind of code field next to JMP DOCOL. Here the cell sits in
front of the header and the word is a plain colon word. The use is the
same.`,
		Hints: `One line in the prelude, not IMMEDIATE.
Reserve the cell before calling CONSTANT. CONSTANT builds its header
and thread at HERE, so a cell reserved afterwards would be a different
one, and HERE taken beforehand without a comma would be the address of
the new header itself.
There is no +! yet. X @ 1 + X ! adds one.`,
		Diagram: `   VARIABLE X      5 X !

   [ 5 ][ LINK ][ 1 ][ X  ][ JMP DOCOL ][ LIT ][ addr ][ EXIT ]
     ^                                            |
     +--------------------------------------------+
   the cell      the header                the thread: push addr`,
		Cases: []exerciseCase{
			{Input: "VARIABLE X 5 X ! X @", WantStack: []uint16{5}},
			{Input: "VARIABLE X X @", WantStack: []uint16{0}},
			{Input: "VARIABLE X VARIABLE Y 1 X ! 2 Y ! X @ Y @", WantStack: []uint16{1, 2}},
			{Input: "VARIABLE N 5 N ! : BUMP N @ 1 + N ! ; BUMP BUMP N @", WantStack: []uint16{7}},
			{Input: "VARIABLE TOTAL : ADD TOTAL @ + TOTAL ! ; 3 ADD 4 ADD 5 ADD TOTAL @ .", WantStack: []uint16{}, WantOut: "12 "},
		},
	},
	{
		Key:   "KEY",
		Title: "KEY  ( -- c )",
		Words: []string{"KEY"},
		Goal:  "Read one character of input from Forth, so that words can parse for themselves.",
		Explain: `WORD cuts the input at whitespace. That suits names and numbers. It
does not suit a comment that runs to a closing bracket, or text between
quotes with spaces in it. Words like that have to read the input one
character at a time and decide for themselves where to stop.

KEY is the primitive for it: read one character, push its code. At the
end of the input it pushes 0.

It reads from the same tape as WORD, so it matters where WORD stopped.
WORD consumes the token and the one delimiter that ended it. KEY gets
the character after that.

This is the one piece of assembly in this batch. Everything built on it
goes in the prelude.`,
		Hints: `It is EMIT in the other direction: INP 1, push, BRB.
Header: LEN is 3, the name cells are 0x4B45 and 0x5900.
A digit read by KEY is a character, not a number: "KEY 7" pushes 55.`,
		Diagram: `   input tape:   K E Y _ A _ 1
                       ^ ^
                       | KEY reads this one and pushes 65
                       WORD consumed this delimiter with the token KEY
   the outer loop then carries on with " 1"            stack [ 65 1 ]`,
		Cases: []exerciseCase{
			{Input: "KEY A", WantStack: []uint16{65}},
			{Input: "KEY A 1", WantStack: []uint16{65, 1}},
			{Input: "KEY A KEY B", WantStack: []uint16{65, 66}},
			{Input: "KEY 7", WantStack: []uint16{55}},
			{Input: "KEY", WantStack: []uint16{0}},
			{Input: ": T KEY ; T Z", WantStack: []uint16{90}},
		},
	},
	{
		Key:     "PAREN",
		Title:   "(  comments, the first word that parses for itself",
		Prelude: []string{"("},
		Goal:    "Stack comments inside definitions, written as a Forth word.",
		Explain: `( n -- n*n ) is how Forth code documents what a word does to the stack.

The opening bracket is a word. That is why it needs a space after it.
It reads characters with KEY and throws them away until it has read a
closing bracket, code 41. The outer loop then carries on behind it.

It has to be immediate. Inside a definition it must do its skipping
right away, at compile time, and compile nothing.

From here on the prelude can carry stack comments. The loader that
strips lines starting with a backslash knows nothing about brackets.
They reach the machine, and your word deals with them.

One case needs care: a comment that is never closed. At the end of the
tape KEY returns 0 for ever, so a loop that only waits for 41 never
ends. Stop on 0 as well.`,
		Hints: `One line in the prelude: a BEGIN ... UNTIL around KEY, and IMMEDIATE.
UNTIL needs a flag that is true for 41 and true for 0. There is no OR.
But = gives 0 or -1, and the two tests cannot both be true, so adding
the two flags gives zero exactly when neither holds.
Define ( before the first line that uses it.
Line comments with a backslash are harder on this machine, for the
reason you met in SKIPLINE: when the backslash is the last thing on its
line, WORD has already consumed the newline, and skipping to the next
newline would eat a line too many. They stay with the loader for now.`,
		Diagram: `   : SQ ( n -- n*n ) DUP * ;
        ^           ^
        |           KEY returned 41: stop. WORD carries on with DUP
        ( runs here, while SQ is being compiled, and compiles nothing

   thread of SQ:  [ JMP DOCOL ][ DUP ][ * ][ EXIT ]`,
		Cases: []exerciseCase{
			{Input: "1 ( 2 3 ) 4", WantStack: []uint16{1, 4}},
			{Input: "( 1 2 3 )", WantStack: []uint16{}},
			{Input: ": SQ ( n -- n*n ) DUP * ; 5 SQ", WantStack: []uint16{25}},
			{Input: ": T ( a ) 1 ( b ) 2 ( c ) ; T", WantStack: []uint16{1, 2}},
			{Input: ": SQ ( n -- n*n ) DUP * ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectThread(s, m, "SQ", "DUP", "*", "EXIT")
			}},
			{Input: "1 ( never closed", WantStack: []uint16{1}},
		},
	},
	{
		Key:     "TYPE",
		Title:   "TYPE  ( addr n -- )",
		Prelude: []string{"TYPE"},
		Goal:    "Print a string: a run of characters in memory, given as an address and a length.",
		Explain: `A string in Forth is not a special kind of value. It is two numbers on
the stack: where the characters are and how many there are. TYPE prints
such a pair.

On this machine a string takes one cell per character. Cells are 16
bits wide and @ fetches a whole cell. The name fields of the dictionary
pack two characters into a cell to save room. Strings do not, so that
@ and EMIT work on them without any unpacking.

A length of 0 must print nothing. That makes TYPE the first word that
really wants WHILE and not UNTIL.`,
		Hints: `One line in the prelude, not IMMEDIATE: TYPE runs at run time.
Keep ( addr n ) on the stack through the loop. Each round: fetch and
EMIT the character at addr, add 1 to addr, take 1 off n. The loop ends
when n is 0, and n itself can serve as the flag.
Write the stack as a comment after each step. You can now.
To try it without string literals, lay characters down with comma:
    HERE 72 , 73 , 2 TYPE`,
		Diagram: `   HERE 72 , 73 , 2 TYPE

   memory:  [ 72 ][ 73 ]          stack ( addr 2 )
              ^
   round 1:  EMIT 72 "H"          stack ( addr+1 1 )
   round 2:  EMIT 73 "I"          stack ( addr+2 0 )    n is 0: stop, drop both`,
		Cases: []exerciseCase{
			{Input: "HERE 72 , 73 , 2 TYPE", WantStack: []uint16{}, WantOut: "HI"},
			{Input: "HERE 65 , 0 TYPE 66 EMIT", WantStack: []uint16{}, WantOut: "B"},
			{Input: "9 HERE 79 , 75 , 2 TYPE", WantStack: []uint16{9}, WantOut: "OK"},
			{Input: "HERE 72 , 73 , 33 , DUP 2 TYPE 3 TYPE", WantStack: []uint16{}, WantOut: "HIHI!"},
		},
	},
	{
		Key:     "SQUOTE",
		Title:   "S\"  string literals",
		Prelude: []string{"S\""},
		Goal:    "Text in the source that ends up inside the definition and is found again at run time.",
		Explain: `Inside a definition, S" HELLO" makes the word push the address and
length of that text when it runs.

The characters have to live somewhere. The simplest place is the thread
of the word itself, the way LIT keeps its number there. But NEXT would
run into them and try to execute each character as a word. So S" first
compiles a BRANCH that jumps over the text.

That makes three parts, and you have built each of them before:

  - a BRANCH and a hole, filled in once the text is laid down (ELSE)
  - a loop that reads characters with KEY up to the closing quote,
    code 34, and commas each one (your comment word, with a comma)
  - LIT and the address, LIT and the length, as ['] compiles a literal

S" is immediate and only works inside a definition. The text starts
after the one space that follows S".`,
		Hints: `The order of events, since HERE moves with every comma:
    1. compile BRANCH and a hole            ( hole )
    2. note where the text starts           ( hole start )
    3. read and comma characters up to 34
    4. the length is HERE minus start
    5. fill the hole with HERE
    6. compile LIT start LIT length
Three values are in play: the hole, the start and the length. That is
one more than SWAP and OVER handle comfortably. >R and R> can park a
value on the return stack inside one word, provided everything is taken
back before the word ends.
In the loop, IF ... ELSE ... THEN can leave the flag for UNTIL: one
branch drops the quote and leaves true, the other commas the character
and leaves false.
Stop on 0 as well, as your comment word does. Without that, a missing
closing quote commas zeros until the dictionary runs into the kernel.`,
		Diagram: `   : T S" AB" ;

   [ JMP DOCOL ][ BRANCH ][ hole ][ 65 ][ 66 ][ LIT ][ start ][ LIT ][ 2 ][ EXIT ]
                             |      ^           ^        |
                             |      +-----------|--------+
                             +------------------+
   T runs: BRANCH skips the text, then start and 2 are pushed.`,
		Cases: []exerciseCase{
			{Input: `: T S" AB" ; T`, Check: func(s *Scenario, m *bootedMachine) error {
				return expectString(s, m, "AB")
			}},
			{Input: `: T S" HI" TYPE ; T T`, WantStack: []uint16{}, WantOut: "HIHI"},
			{Input: `: T S" A B  C" TYPE 1 ; T`, WantStack: []uint16{1}, WantOut: "A B  C"},
			{Input: `: T S" " ; T`, Check: func(s *Scenario, m *bootedMachine) error {
				return expectString(s, m, "")
			}},
			{Input: `: T 7 S" X" DROP DROP ; T`, WantStack: []uint16{7}},
			{Input: `: T S" AB" ;`, WantStack: []uint16{}},
			{Input: `: T S" never closed`, WantStack: []uint16{}},
		},
	},
	{
		Key:     "DOTQUOTE",
		Title:   ".\"  print a message",
		Prelude: []string{".\""},
		Goal:    "Print text from a definition, and find out why compiling words need helpers.",
		Explain: `." HELLO" inside a definition prints HELLO when the word runs. It is
S" HELLO" followed by TYPE.

The obvious definition does not work:

    : ." S" ['] TYPE , ; IMMEDIATE

S" is immediate. It runs the moment the compiler meets it, which is
while ." is being compiled, and it starts swallowing the rest of that
line as its text. An immediate word cannot simply be called from
another definition. It is the same wall WHILE ran into with IF.

The way round it with what you have: move the work of S" into an
ordinary word that is not immediate. Then S" is a one-word immediate
wrapper around it, and ." is another wrapper that also compiles TYPE.

Standard Forth has POSTPONE for this: "compile a call to the next word,
even though it is immediate". The helper does the same job by hand,
and POSTPONE itself comes later, once FIND is a word.`,
		Hints: `Three lines in the prelude replace your one line for S":
    the worker, not immediate, under a name of your choice
    S"   the worker, IMMEDIATE
    ."   the worker, then the comma of TYPE's address, IMMEDIATE
The worker still reads its text from the input when it runs. It runs
inside S" or .", which run at compile time of some other word, which is
where the text is.`,
		Diagram: `   : HI ." HELLO" ;

   [ BRANCH ][ . ][ H ][ E ][ L ][ L ][ O ][ LIT ][ start ][ LIT ][ 5 ][ TYPE ][ EXIT ]
   |<------------------- what S" compiles ------------------------->|     ^
                                                                          added by ."`,
		Cases: []exerciseCase{
			{Input: `: HI ." HELLO" ; HI HI`, WantStack: []uint16{}, WantOut: "HELLOHELLO"},
			{Input: `: T ." A B  C" 1 ; T`, WantStack: []uint16{1}, WantOut: "A B  C"},
			{Input: `: GREET ." N=" . ; 42 GREET`, WantStack: []uint16{}, WantOut: "N=42 "},
			{Input: `: T IF ." YES" ELSE ." NO" THEN ; 1 T 0 T`, WantStack: []uint16{}, WantOut: "YESNO"},
			{Input: `: T S" AB" ; T`, Check: func(s *Scenario, m *bootedMachine) error {
				return expectString(s, m, "AB")
			}},
			{Input: `: HI ." HELLO" ;`, WantStack: []uint16{}, Check: printsNothing},
		},
	},
	{
		Key:     "ABORTQUOTE",
		Title:   "ABORT\"  errors that say what went wrong",
		Prelude: []string{"ABORT\""},
		Goal:    "A word can refuse to go on and tell the user why.",
		Explain: `flag ABORT" text" looks at the flag when the word runs. If it is
true, the text is printed and the machine aborts: stacks cleared, back
to the outer loop. If it is false, nothing happens and the word goes on.

This is Forth's classic answer to "which error was it". The kernel's
own errors all end in the same counter. A word written in Forth can
carry its own message, next to the test that triggers it.

It is IF ." text" ABORT THEN compiled by a single word. All the parts
exist: 0BRANCH and a hole, your string worker, TYPE, ABORT, and filling
the hole.

An ABORT" is the program's own decision, not a kernel error. It does
not go through I_ERROR, so ERRORS and ERRFLAG stay as they were.`,
		Hints: `One line in the prelude, IMMEDIATE.
In order: what IF compiles, what ." compiles, the address of ABORT,
what THEN does.
The word ABORT is in the dictionary, so ['] finds it like any other.
Try it on your own /MOD:
    : SAFE/ ( n d -- rem quot ) DUP 0 = ABORT" DIV BY ZERO" /MOD ;`,
		Diagram: `   : CHECK DUP 0 = ABORT" ZERO" ;

   [ DUP ][ LIT ][ 0 ][ = ][ 0BRANCH ][ hole ][ ...text, pushed... ][ TYPE ][ ABORT ][ EXIT ]
                                         |                                             ^
                                         +---------------------------------------------+
   false flag: jump past it all.   true flag: print, then ABORT never returns.`,
		Cases: []exerciseCase{
			{Input: `: CHECK DUP 0 = ABORT" ZERO" ; 5 CHECK 0 CHECK 7`, WantStack: []uint16{7}, WantOut: "ZERO"},
			{Input: `: T 0 ABORT" NO" 1 ; T`, WantStack: []uint16{1}, Check: printsNothing},
			{Input: `: SAFE/ DUP 0 = ABORT" DIV BY ZERO" /MOD ; 7 2 SAFE/`, WantStack: []uint16{1, 3}},
			{Input: `: SAFE/ DUP 0 = ABORT" DIV BY ZERO" /MOD ; 7 0 SAFE/ 9`, WantStack: []uint16{9}, WantOut: "DIV BY ZERO"},
			{Input: `: INNER 1 ABORT" DEEP" ; : OUTER 5 INNER 6 ; OUTER 2`, WantStack: []uint16{2}, WantOut: "DEEP", Check: returnStackEmpty},
		},
	},
}

// runCaseStack reads the data stack of a halted machine (for Check funcs).
func runCaseStack(s *Scenario, m *bootedMachine) ([]uint16, uint16, *bootedMachine, error) {
	sp := m.cpu.X[s.Forth.SPReg].Out()
	if sp < s.Forth.DSBase || sp > s.Forth.DSBase+0x100 {
		return nil, 0, m, fmt.Errorf("SP=%03X out of range", sp)
	}
	stack := make([]uint16, sp-s.Forth.DSBase)
	for i := range stack {
		stack[i] = m.cpu.RAM.mem[s.Forth.DSBase+uint16(i)]
	}
	return stack, m.cpu.RAM.mem[s.Forth.ErrFlag], m, nil
}

func exerciseByKey(key string) *exercise {
	for i := range exercises {
		if exercises[i].Key == key {
			return &exercises[i]
		}
	}
	return nil
}

func hex4(v uint16) string { return fmt.Sprintf("%04X", v) }
func itoa(i int) string    { return fmt.Sprintf("%d", i) }
