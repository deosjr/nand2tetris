package main

import (
	"fmt"
	"reflect"
)

// An exercise is one step towards a full Forth. The same table drives
// two things: TestExercises (the artifact that proves a step is done)
// and the debugger's exercise panel (explanation, diagram, expected vs
// actual, and a "check" button that runs the cases).
//
// You implement each step in asm/interpreter.asm. An exercise counts as
// started once every word in Words exists in the dictionary and every
// label in Labels is defined; until then the test skips it and prints
// the explanation, so `go test -run TestExercises -v` always tells you
// what to build next.
type exercise struct {
	Key     string   // subtest name, also used by the debugger
	Title   string   // word(s) being built
	Worked  bool     // already built: shown as a worked example of the format
	Words   []string // dictionary words that must exist to count as started
	Labels  []string // asm labels that must exist to count as started
	Goal    string   // one sentence
	Explain string   // the Forth concept
	Hints   string   // how to do it on SAP3
	Diagram string   // ASCII picture shown up front
	Cases   []exerciseCase
}

type exerciseCase struct {
	Input     string
	WantStack []uint16 // nil: do not check the stack
	WantErr   uint16   // expected ERRFLAG (0 ok, 1 unknown token)
	Check     func(s *Scenario, m *bootedMachine) error
}

// exerciseResult is the outcome of running one case.
type exerciseResult struct {
	Input    string
	Pass     bool
	Message  string
	GotStack []uint16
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
	if len(e.Words) == 0 {
		return true
	}
	dict := scenarioDictionary(s)
	for _, w := range e.Words {
		found := false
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

// runCase boots a fresh machine on a copy of the scenario with the case's
// input, runs it to HLT, and returns the data stack, ERRFLAG and machine.
// ERRFLAG is pre-set to a sentinel so "never halted cleanly" is visible.
func runCase(s *Scenario, input string) (stack []uint16, errFlag uint16, m *bootedMachine, err error) {
	const sentinel = uint16(0xDEAD)
	local := *s
	local.Input = input
	local.Program[forthErrFlag] = sentinel
	m = local.Boot()
	for ticks := 0; !m.cpu.Halted(); ticks++ {
		if ticks > exerciseTickCap {
			return nil, sentinel, m, fmt.Errorf("no HLT after %d ticks: infinite loop, or a word never returns", exerciseTickCap)
		}
		m.cpu.ClockTick()
	}
	mem := &m.cpu.RAM.mem
	errFlag = mem[forthErrFlag]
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
	stack, errFlag, m, err := runCase(s, c.Input)
	r.GotStack = stack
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
		if e.Name == name {
			return e, nil
		}
	}
	return dictEntry{}, fmt.Errorf("word %s is not in the dictionary after running", name)
}

func cell(s *Scenario, m *bootedMachine, label string) (uint16, error) {
	a, ok := s.Labels[label]
	if !ok {
		return 0, fmt.Errorf("label %s is not defined", label)
	}
	return m.cpu.RAM.mem[a], nil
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
				Check: func(s *Scenario, m *bootedMachine) error { return expectCell(m, 0xE60, 7, "after !") }},
			{Input: "7 3680 !", WantStack: []uint16{},
				Check: func(s *Scenario, m *bootedMachine) error { return expectCell(m, 0xE60, 7, "after !") }},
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
				if dp != foo.CFA {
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
				foo, err := findWord(s, m, "FOO")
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
				foo, err := findWord(s, m, "FOO")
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
	return stack, m.cpu.RAM.mem[forthErrFlag], m, nil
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
