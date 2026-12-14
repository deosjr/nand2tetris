package cm

import (
	"fmt"
	"strings"
	"time"
)

// An exercise is one step towards the machine. The table below drives
// TestExercises: a step that has not been started is skipped, and the
// first such step is printed in full as what to build next.
type exercise struct {
	Key      string // subtest name
	Set      int
	Title    string
	Optional bool   // skipped over when looking for what is next
	Goal     string // one sentence
	Explain  string // the idea
	Build    string // what the check expects to find
	Examples string // a few cases worked out by hand
	Diagram  string
	Checked  string // what the check does, in words
	Hint     string // shown only when asked for: CM_HINT=1
	Started  func() bool
	Check    func() error
}

// Exercise is the same table entry under a name other packages can use:
// the Forth sets live in ../sap and are written in the same form.
type Exercise = exercise

// Run calls the check and turns a panic in the code under test into an
// ordinary failure.
func (e exercise) Run() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the code under test panicked: %v", r)
		}
	}()
	return e.Check()
}

// RunWithin is Run with a limit on the time it may take, so that a loop
// that never ends in the code under test is an ordinary failure too. The
// check is left running in the background; it has a machine to itself.
func (e exercise) RunWithin(limit time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- e.Run() }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		return fmt.Errorf("the check did not finish within %v: something in what it called probably loops forever", limit)
	}
}

// Begun reports whether the exercise has been started. A panic in the
// code under test counts as started, so that the check runs and reports it.
func (e exercise) Begun() (started bool) {
	defer func() {
		if recover() != nil {
			started = true
		}
	}()
	return e.Started()
}

// Lacking says, for an exercise that has not started although something
// is registered for it, what that something falls short of. It is empty
// when nothing is registered or nothing is known.
func (e exercise) Lacking() string {
	probeNotes = nil
	if e.Begun() {
		return ""
	}
	seen := map[string]bool{}
	var notes []string
	for _, n := range probeNotes {
		if !seen[n] {
			seen[n] = true
			notes = append(notes, n)
		}
	}
	return strings.Join(notes, "\n")
}

// DescribeSet gives a set its title and its goal.
func DescribeSet(set int, title, goal string) {
	setTitles[set], setGoals[set] = title, goal
}

// Brief is the text of an exercise as the test prints it.
func Brief(ex Exercise, hint bool) string {
	var b strings.Builder
	section := func(title, body string) {
		if strings.TrimSpace(body) != "" {
			b.WriteString(title + "\n" + indent(body) + "\n\n")
		}
	}
	b.WriteString(fmt.Sprintf("\nSET %d: %s\n  %s\n\n", ex.Set, setTitles[ex.Set], setGoals[ex.Set]))
	section("GOAL", ex.Goal)
	section("WHAT", ex.Explain)
	section("BUILD", ex.Build)
	section("EXAMPLES", ex.Examples)
	section("PICTURE", ex.Diagram)
	section("CHECKED BY", ex.Checked)
	switch {
	case hint && ex.Hint != "":
		section("HINT", ex.Hint)
	case hint:
		b.WriteString("There is no written hint for this one. Ask.\n")
	case ex.Hint != "":
		b.WriteString("A hint: run the same command with CM_HINT=1 in front.\n")
	}
	return b.String()
}

func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n")
}

// cellSitsOut reports whether the cell is complete: it has every method,
// and a cell whose condition does not hold stores nothing.
func cellSitsOut() bool {
	c, ok := newCell().(fullCell)
	if !ok {
		return false
	}
	// flag 0 is 0 in a new cell, and this instruction asks for 1
	_, stored := c.Step(Nano{Cond: 0, Sense: true})
	return !bool(stored)
}

var setTitles = map[int]string{
	1: "one cell",
	2: "sixty-five thousand cells",
	3: "from bits to numbers",
	4: "neighbours",
}

var setGoals = map[int]string{
	1: "A single cell adds two 8-bit numbers, one bit per instruction.",
	2: "One instruction stream, many cells, and a way for the host to ask \"did anyone?\"",
	3: "A small vocabulary of operations on fields, each one a loop of nano-instructions.",
	4: "Conway's Game of Life, the first program that ran on the real machine.",
}

var exercises = []exercise{
	// ------------------------------------------------------------ set 1
	{
		Key: "ALU", Set: 1, Title: "the ALU: two truth tables",
		Goal: "Three input bits pick one bit out of each of two 8-bit tables.",
		Explain: `A cell has no adder, no AND gate, no instruction decoder. Its whole
"arithmetic and logic unit" is two lookups. The instruction carries two
truth tables of eight bits each. The cell supplies three bits: a and b
from its memory and f from a flag. They select one entry from each
table. One result is on its way back to memory, the other to a flag.

Because the tables arrive with the instruction, every function of three
bits is available: there are 256 of them for each output. Addition is
two particular tables; so is "copy b", so is "do nothing".

The inputs a, b and f select bit number a*4 + b*2 + f of a table.`,
		Build: `A function, registered as Built.ALU:

    func(memTable, flagTable uint8, a, b, f bit) (mem, flag bit)

Write it from gates, in the style of gate.go one folder up. That file
is package main and cannot be imported; copy what you need.`,
		Examples: `Take the tables 0x96 and 0xE8. In binary, with bit 7 on the left
and bit 0 on the right, they are 1001 0110 and 1110 1000.

    a b f   selects bit   that bit of 0x96   that bit of 0xE8
    0 0 0        0                0                  0
    0 0 1        1                1                  0
    0 1 0        2                1                  0
    0 1 1        3                0                  1
    1 0 0        4                1                  0
    1 0 1        5                0                  1
    1 1 0        6                0                  1
    1 1 1        7                1                  1

    ALU(0x96, 0xE8, a=1, b=1, f=0)  ->  mem 0, flag 1
    ALU(0x96, 0xE8, a=1, b=1, f=1)  ->  mem 1, flag 1
    ALU(0x96, 0xE8, a=0, b=1, f=0)  ->  mem 1, flag 0

Read the two columns as arithmetic: 0x96 is 1 when an odd number of
the inputs are 1, 0xE8 when two or more are. They are the sum and the
carry of adding three bits.

Some tables have plain meanings, whatever the other inputs are:

    0xF0  the value of a          0x00  always 0
    0xCC  the value of b          0xFF  always 1
    0xAA  the value of f          0x0F  not a

    ALU(0xF0, 0x00, a=1, b=0, f=1)  ->  mem 1, flag 0
    ALU(0xCC, 0xAA, a=0, b=1, f=0)  ->  mem 1, flag 0
    ALU(0x0F, 0xFF, a=1, b=1, f=1)  ->  mem 0, flag 1`,
		Diagram: `     table (8 bits)        a b f
    7 6 5 4 3 2 1 0        | | |
    | | | | | | | |      __v_v_v__
    +-+-+-+-+-+-+-+----->|  pick  |----> one bit
                         |________|       (twice: once per table)`,
		Checked: "Every combination of a, b and f against a spread of table pairs.",
		Hint: `Picking one of eight wires with three select lines is a multiplexer.
You built Mux and Mux8Way16 for the Hack machine; this is the one-bit
version, used twice with the same select lines.`,
		Started: func() bool { return Built.ALU != nil },
		Check:   checkALU,
	},
	{
		Key: "FLAGS", Set: 1, Title: "sixteen flags",
		Goal: "A cell remembers sixteen single bits, one of which is always 0.",
		Explain: `Besides its memory, a cell has sixteen one-bit registers called flags.
Flags 0 to 7 are general purpose: the carry of an addition lives in
one, the answer to a comparison in another. Flags 8 to 15 have fixed
meanings, listed in given.go. Only one of those matters yet: flag 15,
the zero flag. It always reads 0, and anything written to it is lost.
An instruction that needs no third input reads it; an instruction with
no flag result to keep writes to it.`,
		Build: `A cell type, registered as Built.NewCell (a function that returns a new
one). For this exercise it needs:

    Flag(flag uint8) bit
    SetFlag(flag uint8, v bit)

These two are not hardware. They are the simulator's probes: a hand
reaching into the cell from outside, which the checks use to prepare
a cell and to look at it afterwards. The real machine had nothing like
them. Its flags changed in two ways only: an instruction wrote one
(Step, two exercises on), or a wire from outside the cell drove one
(later sets). So SetFlag may set any flag but the zero flag. The limit
on which flags can be written, which you will meet in Step, is on
instructions only.`,
		Diagram: `    flag:  0 1 2 3 4 5 6 7 | 8    9 10 11 12 13 14 | 15
           general purpose | NEWS      (later)      | zero`,
		Checked: "Flags 0 to 7 hold what is set, independently. Flag 15 reads 0 whatever is written.",
		Hint:    "Sixteen one-bit registers. Reading the zero flag needs no register.",
		Started: func() bool { return has[cellFlags](newCell()) },
		Check:   checkCellFlags,
	},
	{
		Key: "MEMORY", Set: 1, Title: "4,096 bits of memory",
		Goal: "A cell stores 4,096 bits, each with its own address.",
		Explain: `The memory of a cell is one bit wide. A number is spread over as many
addresses as it has bits, least significant first: an 8-bit number at
address 2000 occupies 2000 to 2007. Nothing in the hardware knows where
a number starts or ends. That is decided by whoever sends the
instructions.

On the real machine this memory was not in the cell. It was four
ordinary RAM chips beside each processor chip, shared by the sixteen
cells on it, and it made up nine tenths of the hardware. Here the cell
gets a memory to itself, so that one cell can be tried alone. Set 2
takes it out again and puts it where it was.`,
		Build: `Two more methods on the cell:

    Peek(addr uint16) bit
    Poke(addr uint16, v bit)

A built-in memory is fine here, as it was for the Hack and SAP RAM.`,
		Diagram: `    address:  ... 1999 2000 2001 2002 ... 2007 2008 ...
                      [ b0   b1   b2  ...  b7 ]
                        an 8-bit number, if you say so`,
		Checked: "All 4,096 addresses written with a random pattern, then read back.",
		Started: func() bool { return has[cellMemory](newCell()) },
		Check:   checkCellMemory,
	},
	{
		Key: "STEP", Set: 1, Title: "one nano-instruction",
		Goal: "The cell carries out one instruction: two reads, two lookups, two writes.",
		Explain: `Now the pieces meet. For one nano-instruction (the type Nano in
given.go) the cell:

  reads the memory bit at address A and the one at address B,
  reads the flag named Read,
  looks the three bits up in the tables Mem and Flag (your ALU),
  writes the memory result back to address A,
  writes the flag result to the flag named Write.

The real cell took three clock cycles for this, one per memory access:
load A, load B, store.

An instruction can write only flags 0 to 7 and the router-data flag
(10). If Write names any other flag, the flag result is lost. That is
the use of naming the zero flag there. The other flags are set by the
hardware around the cell: a neighbour, the router. In the simulation
that hardware will use SetFlag, so the limit is not for SetFlag.

Step returns two bits that the rest of the machine will want later: the
flag result (whether or not it was kept), and whether this cell stored
anything. Until the next exercise a cell always stores, so the second
is 1.`,
		Build: `One more method on the cell:

    Step(ins Nano) (flagResult, stored bit)

In this exercise every instruction has Cond set to the zero flag and
Sense 0, which the next exercise will give its meaning. Ignore News.`,
		Examples: `A cell with memory[5] = 1, memory[9] = 0, flag 2 = 1, and

    Nano{A: 5, B: 9, Read: 2, Write: 3,
         Mem: 0xCC, Flag: 0x96, Cond: FlagZero}

    a = memory[5] = 1,  b = memory[9] = 0,  f = flag 2 = 1
    they select bit 1*4 + 0*2 + 1 = 5 of each table
    0xCC = 1100 1100, bit 5 is 0   ->  memory[5] becomes 0
    0x96 = 1001 0110, bit 5 is 0   ->  flag 3 becomes 0
    Step returns 0 (the flag result) and 1 (it stored)

0xCC is "the value of b", so this instruction copied memory[9] into
memory[5]. With Write: FlagZero the flag result would have been
returned all the same, and kept nowhere.`,
		Diagram: `    memory[A] ---a--->+-------+---> memory[A]
    memory[B] ---b--->|  ALU  |
    flag[Read] --f--->+-------+---> flag[Write]
                        ^   ^
                      Mem  Flag   (from the instruction)`,
		Checked: "3,000 random instructions, compared after each one with a model of the cell.",
		Hint: `Choosing the flag to read is another multiplexer, sixteen wide.
Choosing the flag to write is the opposite: every flag keeps its old
value unless it is the one named.`,
		Started: func() bool { return has[fullCell](newCell()) },
		Check:   checkCellStep,
	},
	{
		Key: "CONDITION", Set: 1, Title: "taking part or sitting out",
		Goal: "A cell stores the results only if one of its flags says so.",
		Explain: `Every cell gets the same instruction. What lets cells behave
differently is that an instruction names a condition flag and a sense.
A cell whose condition flag equals the sense carries the instruction
out. Any other cell computes the same results and then stores neither
of them.

This one mechanism replaces branching. There is no "if" in the machine,
only "do this, in the cells where that flag is set".

An instruction for everybody names the zero flag as its condition, with
sense 0: the zero flag is 0 in every cell.`,
		Build: `Step now looks at Cond and Sense. Its second result says whether this
cell stored. The flag result is returned either way.`,
		Examples: `The instruction of the last exercise, with a condition:

    Nano{A: 5, B: 9, Read: 2, Write: 3, Mem: 0xCC, Flag: 0x96,
         Cond: 4, Sense: 1}

    in a cell where flag 4 is 1: as before. memory[5] and flag 3
        change, Step returns 0 and 1.
    in a cell where flag 4 is 0: memory[5] and flag 3 keep what they
        had. Step returns 0 (the flag result is still worked out)
        and 0 (nothing stored).

With Sense: 0 it is the other way round.`,
		Diagram: `    flag[Cond] --+
                 = ? ---> stored
    Sense -------+           |
                             v
      memory[A] and flag[Write] change only if stored`,
		Checked: "3,000 random instructions with random conditions, against the model.",
		Started: cellSitsOut,
		Check:   checkCellCondition,
	},
	{
		Key: "ADD8", Set: 1, Title: "table 4.2: eight instructions add two numbers",
		Goal: "The thesis's own example runs on your cell.",
		Explain: `Nothing new to build. This is the example Hillis gives in section 4.6.
An 8-bit number at 1000 to 1007 is added to one at 2000 to 2007 by
eight instructions, one per bit, lowest bit first:

    A = 2000+i   B = 1000+i   Write = flag 1
    Mem  = 0x96   "an odd number of the three inputs is 1": the sum bit
    Flag = 0xE8   "two or more of the three inputs are 1":  the carry
    Read = flag 1, except in the first instruction, where it is the
           zero flag: there is no carry yet

It is your FullAdder from the Hack ALU, with the loop over the bits
moved out of the wiring and into time. The cell does not know it is
adding. A machine word can be as wide as you care to loop.`,
		Build:   "Nothing. The check runs these eight instructions on your cell.",
		Checked: "All 65,536 pairs of 8-bit numbers.",
		Started: cellSitsOut,
		Check:   checkAdd8,
	},
	{
		Key: "SUBTRACT", Set: 1, Title: "subtraction: one table changed",
		Goal: "The same eight instructions subtract when one truth table is different.",
		Explain: `Keep everything of the addition: the addresses, the flags, the memory
table 0x96. Change only the flag table, so that 2000..2007 ends up
holding itself minus 1000..1007.

Work out what the flag has to carry from one bit to the next, and
write its truth table. Remember which input selects which bit of a
table: a*4 + b*2 + f, where a comes from address A (the number being
subtracted from) and b from address B.`,
		Build:   "A number: Built.SubtractFlagTable.",
		Checked: "All 65,536 pairs, with your table in place of 0xE8.",
		Hint: `In an addition the flag carries "one too many" upwards. In a
subtraction it carries "one too few": a borrow. When is there a borrow
out of a bit, given a, b and the borrow coming in?`,
		Started: func() bool { return Built.SubtractFlagTable != 0 && cellSitsOut() },
		Check:   checkSubtract,
	},

	// ------------------------------------------------------------ set 2
	{
		Key: "CHIP", Set: 2, Title: "the chip: sixteen cells and no memory",
		Goal: "Sixteen cells share one instruction and sixteen memory pins.",
		Explain: `The cell of set 1 had a memory of its own, so that it could be tried
alone. The real one had none. The CM-1 was made of 4,096 identical
units, each a custom chip with four RAM chips beside it:

  the chip   sixteen cells (flags and logic) and a control unit that
             decodes the instruction for all sixteen. Later a router
             too. No memory.
  the RAM    four chips of 4,096 words of four bits each. All four
             get the same address, so side by side they are one
             memory of 4,096 words of sixteen bits: at every address
             one bit for each of the sixteen cells.

The memory is not part of the chip. The two are joined by sixteen
memory pins, one per cell, and the chip never sees an address: the
two addresses of a nano-instruction go to the RAM. That is where the
three clock cycles come from. A memory does one thing at a time.

  cycle 1  the RAM reads address A; each cell keeps the bit on its pin
  cycle 2  the RAM reads address B; each cell keeps that one too
  cycle 3  each cell works out its two results; the chip drives the
           pins, and the RAM writes them as the word at address A

There is one clock for the whole machine, supplied from outside.

A cell that sits out has to leave its bit of the word alone, but the
word is written as a whole. Here such a cell puts back the bit it
loaded in cycle 1. (The thesis does not say how the real chip did it.)

The chip also has a global pin: the OR of what its sixteen cells
assert. Here a cell asserts when it carried out the instruction and its
flag result was 1. (The thesis says only that any cell may assert the
pin; the rule is a choice made here.)`,
		Build: `A chip type, registered as Built.NewChip (a function that returns a
new one). It has one method for each clock cycle:

    LoadA(pins uint16)
    LoadB(pins uint16)
    Store(ins Nano) (pins uint16, global bit)

and the two probes from set 1, which are not hardware:

    Flag(cell int, flag uint8) bit
    SetFlag(cell int, flag uint8, v bit)

SetFlag is not an instruction writing a flag. It is a hand from
outside the chip, and it sets any flag but the zero flag. The checks
use it to prepare a chip. Later it also stands in for wires: the
router's wire to flag 11, which no instruction can write, will be a
call to SetFlag.

Cell k of the chip is bit k of the pins, bit 0 being the least
significant. Store makes no use of the A and B of the instruction:
those are for the memory. It ignores News as well, until set 4.

What is left of your cell when its memory is taken out is what goes on
the chip, sixteen times. Keep the cell of set 1 working too: its
exercises go on checking it. How the two share code is up to you.`,
		Examples: `LoadA and LoadB only hand out bits. Bit k of the word goes to cell
k, which keeps it until Store. Nothing else changes.

    LoadA(0xF0F0)
    LoadB(0xCCCC)

    cell   15 14 13 12  11 10  9  8   7  6  5  4   3  2  1  0
    a       1  1  1  1   0  0  0  0   1  1  1  1   0  0  0  0
    b       1  1  0  0   1  1  0  0   1  1  0  0   1  1  0  0

Cell 0 now holds a = 0 and b = 0, cell 6 holds a = 1 and b = 1. These
are the a and b that Step read from the cell's own memory in set 1.

Example 1. A new chip, so every flag of every cell is 0. After the
two loads above:

    Store(Nano{Mem: 0x3C, Flag: 0xC0, Write: 1, Cond: FlagZero})

Cond is the zero flag and Sense is 0, so every cell takes part. 0x3C
is "a xor b", 0xC0 is "a and b":

    cell   15 14 13 12  11 10  9  8   7  6  5  4   3  2  1  0
    xor     0  0  1  1   1  1  0  0   0  0  1  1   1  1  0  0
    and     1  1  0  0   0  0  0  0   1  1  0  0   0  0  0  0

    pins    0x3C3C: the xor row, each cell driving its own pin
    flag 1  is now 1 in cells 15, 14, 7 and 6: the and row
    global  1: a cell that took part had a flag result of 1

Example 2. Another new chip. This time the host first sets flag 0 in
half of the cells:

    for k := 0; k < 8; k++ {
        chip.SetFlag(k, 0, true)
    }

Then the same two loads, and the same Store but with Cond: 0 and
Sense: true, which says "take part only if your flag 0 is 1". Cells 0
to 7 take part. Cells 8 to 15 sit out: each puts back its a, and
keeps its flags as they were.

    cell   15 14 13 12  11 10  9  8   7  6  5  4   3  2  1  0
    pins    1  1  1  1   0  0  0  0   0  0  1  1   1  1  0  0
           (a, put back)             (a xor b)
    flag 1  0  0  0  0   0  0  0  0   1  1  0  0   0  0  0  0

    pins    0xF03C
    global  1, because of cells 7 and 6

Example 3. Example 2 without the SetFlag loop. Flag 0 is 0 in every
cell, so nobody takes part:

    pins    0xF0F0: every cell puts back its a
    flag 1  stays 0 everywhere
    global  0`,
		Diagram: `                      THE CHIP: what you build here
    the instruction ->+------------------------+-> global pin
    (but not A or B)  | cell 0    ...   cell 15 |
                      +------------------------+
                        |  16 memory pins    |
                      +------------------------+
    address A or B -->| 4,096 words of 16 bits  |
                      +------------------------+
                      THE MEMORY: outside the chip, and not part
                      of this exercise. The check plays its part.`,
		Checked: "The three examples, flag 11, then 2,000 random instructions with random words on the pins, against sixteen model cells.",
		Hint:    "Between cycles the chip remembers two words: two bits per cell.",
		Started: func() bool { return has[chipPins](newChip()) },
		Check:   checkChip,
	},
	{
		Key: "MACHINE", Set: 2, Title: "many cells",
		Goal: "A machine of 2^n chips, each with its memory.",
		Explain: `A machine is a number of units: one of your chips, and beside it a
memory of 4,096 words of sixteen bits. The CM-1 had 4,096 of them:
65,536 cells. The number of chips is a power of two because of
how they will be wired together in set 7, as the corners of a cube of
dimension n. The full machine is n = 12. Most checks use n = 4: 16
chips, 256 cells.

A cell's address is its chip number times 16 plus its number within
the chip. So cell c is cell c mod 16 of chip c / 16, and its bit at
address a is bit c mod 16 of word a in that chip's memory.

The host can read and write the memory of any one cell. This is the
slow way in and out: one bit at a time, one cell at a time. Programs
are loaded and answers collected this way; it is never how work gets
done.`,
		Build: `A machine type, registered as Built.NewMachine (a function from n to a
new machine). For this exercise it needs:

    Cells() int
    Peek(cell int, addr uint16) bit
    Poke(cell int, addr uint16, v bit)

A built-in memory is fine: an array of uint16 for each chip. The check
only uses these methods, so it cannot see how the machine is laid out.
That part is for you.`,
		Checked: "The cell count for n = 2 and n = 4, and that writing one cell leaves the others alone.",
		Started: func() bool {
			m := newMachine(2)
			return has[machSize](m) && has[machMemory](m)
		},
		Check: checkMachineSize,
	},
	{
		Key: "EXEC", Set: 2, Title: "one instruction for everybody",
		Goal: "Every cell carries out the same nano-instruction at the same time.",
		Explain: `This is what "single instruction, multiple data" means. There is one
stream of instructions and it is broadcast: the same instruction pins
on every chip, the same address lines to every memory.

The fields of a Nano add up to 55 bits. The thesis says elsewhere that
the instruction word of the CM-1 was 96 bits wide, and does not list
what the rest was for. The router is one candidate: it is steered by
the same control unit on the chip.

For each unit that is the three cycles of the chip: the word at A goes
to LoadA, the word at B to LoadB, and what Store gives back is written
at A.

Cells do not affect each other within an instruction: each sees only
its own memory and flags. So the order in which you visit them does
not matter. (Set 4 adds the one exception, and it is arranged so that
the order still does not matter.)`,
		Build: `Three more methods on the machine:

    Exec(ins Nano)
    Flag(cell int, flag uint8) bit
    SetFlag(cell int, flag uint8, v bit)`,
		Diagram: `                 one instruction
        ____________|____________ ... ___
       |      |      |      |          |
     cell 0 cell 1 cell 2 cell 3 ... cell 16*2^n - 1`,
		Checked: "Random instructions with random conditions on 64 cells, against a model.",
		Started: func() bool { return has[machRun](newMachine(2)) },
		Check:   checkExec,
	},
	{
		Key: "GLOBAL", Set: 2, Title: "the global line",
		Goal: "One wire tells the host whether any cell said yes.",
		Explain: `The host cannot look at 65,536 cells. What it gets is one wire that
every chip can pull: the OR of the global pins of all the chips.

Here a cell asserts the line when it carried out the instruction and
its flag result was 1. So the global line after an instruction is the
OR, over the cells whose condition held, of their flag results. (The
thesis says only that any cell may assert the line; this rule is a
choice made here.)

With this, a question about all cells costs one instruction and one
read: "is the bit at address 7 set anywhere?"`,
		Build: `One more method on the machine:

    Global() bit

It reports the line as the most recent instruction left it.`,
		Checked: "The global line after each of 400 random instructions, against the model.",
		Started: func() bool { m := newMachine(2); return has[machRun](m) && has[machGlobal](m) },
		Check:   checkGlobal,
	},
	{
		Key: "CYCLES", Set: 2, Title: "counting machine cycles",
		Goal: "The machine keeps count of the time it has used.",
		Explain: `A nano-instruction takes three machine cycles: load A, load B, store.
Counting them gives a clock that does not depend on your computer, so
that later you can say what an addition costs, or a message.

With this the machine has every method of the Machine interface in
given.go except Dim, which returns n. Add that too: from here on the
checks use your machine through that interface.`,
		Build: `Two more methods on the machine:

    Cycles() int
    Dim() int`,
		Checked: "Zero at the start; 15 after five instructions.",
		Started: func() bool { m := newMachine(2); return has[machExec](m) && has[machCycles](m) },
		Check:   checkCycles,
	},
	{
		Key: "ABS", Set: 2, Title: "the same stream, different outcomes",
		Goal: "One stream of instructions makes negative numbers positive and leaves the rest alone.",
		Explain: `Time to write nano-instructions yourself. Every cell holds an 8-bit
number in two's complement. Write the instructions that replace each
number by its absolute value.

A negative number has its top bit set. Negating is "flip every bit,
then add one". Only the cells holding a negative number must do it,
and you cannot address those cells: all you can do is choose a
condition.

The number 128 (minus 128 as a signed number) has no positive
counterpart in 8 bits and stays as it is.`,
		Build: `A function, registered as Built.Abs:

    func(f Field) []Nano

It returns the instructions for a field anywhere in memory, of any
width. Use any of the general flags.`,
		Checked: "64 cells with different numbers. Nine instructions are enough for 8 bits; 40 are allowed.",
		Hint: `First get the sign into a flag, in every cell. Then make every
following instruction conditional on that flag. "Flip and add one" can
be done in one pass over the bits, with a carry that starts at 1.
Compare the addition of set 1 (exercise ADD8, which is table 4.2 of
the thesis): its first instruction differs from the other seven only
in where the carry comes from. To read that exercise again:

    CM_SHOW=ADD8 go test -run TestExercises -v`,
		Started: func() bool { return Built.Abs != nil },
		Check:   checkAbs,
	},
	{
		Key: "ANY", Set: 2, Title: "does any cell hold 42?",
		Goal: "A question about every cell at once, answered without visiting one.",
		Explain: `Every cell holds a number. Is one of them 42? On an ordinary computer
this is a loop over memory. Here it is a handful of instructions and
one look at the global line, and it takes the same time for 256 cells
as for 65,536.

"Holds a number" means: in a field, which is the same run of addresses
in every cell, each cell has bits of its own. A number runs down the
addresses of one cell. A word of the RAM runs across the cells at one
address. It is never a number: it is one bit each of sixteen numbers.

The number 42 is not stored anywhere in the machine. It is known to
whoever writes the instructions, and it can go into the choice of
truth tables.`,
		Build: `A function, registered as Built.AnyEquals:

    func(f Field, value int) []Nano

After the last instruction the global line must say whether any cell's
field equals value. The field itself must be left as it was.`,
		Diagram: `    The field at address 100, 8 bits long, in three of the cells:

                   cell 0   cell 1   cell 2  ...
    address 100       0        0        1      bit 0 of each number
    address 101       1        1        0
    address 102       0        0        0
    address 103       1        1        0
    address 104       0        1        0
    address 105       1        0        0
    address 106       0        0        0
    address 107       0        0        0      bit 7 of each number
                    = 42     = 26     = 1

    Each row is (part of) one word of the RAM. Each column is a number.`,
		Checked: "256 cells without a 42, then with one. Ten instructions for 8 bits is the plain way and eight can do it; 20 are allowed.",
		Hint: `Keep one flag per cell that means "still matches". Start it at 1
everywhere. For each bit of the field, one instruction updates it: the
flag table for a bit that should be 1 is different from the table for
a bit that should be 0. One last instruction puts the flag on the line.

That is ten instructions for 8 bits. Two of them can go, once you ask
what the global line shows after each instruction, and what the first
comparison needs to know.`,
		Started: func() bool { return Built.AnyEquals != nil },
		Check:   checkAnyEquals,
	},
	{
		Key: "FAST", Set: 2, Title: "a faster machine (optional)", Optional: true,
		Goal: "The same machine, simulated 64 cells at a time.",
		Explain: `A machine of gate-level cells is fine for 256 cells and slow for
65,536. There is a way to simulate the big one quickly, and it is the
Connection Machine's own trick turned on itself.

Your memory is already stored by address, sixteen cells to a word.
Take that all the way: for each of the 4,096 addresses one long row of
bits, one bit per cell of the whole machine, and the same for each
flag. Pack the rows into 64-bit words. Then an instruction touches
three rows (address A, address B, one flag), and the AND, OR and NOT
of your computer handle 64 cells with each operation.

A truth table is no longer a lookup but a formula: the OR of up to
eight terms, each an AND of the three inputs or their complements.`,
		Build: `A second machine type, registered as Built.NewFastMachine, with the
same methods as the first.`,
		Checked: "2,000 random instructions on both machines; memory, flags and the global line must agree.",
		Started: func() bool { return Built.NewFastMachine != nil },
		Check:   checkFastMachine,
	},

	// ------------------------------------------------------------ set 3
	{
		Key: "CONTEXT", Set: 3, Title: "a sequencer, constants and the context",
		Goal: "Put a number in every cell, or only in the cells you choose.",
		Explain: `From here on you stop writing instructions one at a time. A sequencer
turns one request about a whole field ("put 1234 here") into the
nano-instructions for it, and sends them to the machine. In the real
machine this was a separate micro-coded computer between the host and
the cells. Here it is a Go type for now; in set 6 it becomes Forth.

Two decisions belong to the sequencer and to no one else.

Which flags mean what. Pick one general flag as the context flag and
keep it for that. Every operation from now on stores only in the cells
where the context flag is 1. Where(b) loads it from a one-bit field;
Everywhere sets it in all cells.

How to put a constant in. Const writes the same number to a field in
every cell of the context. The number never travels to the cells; as
in the last exercise, it decides the truth tables.`,
		Build: `A sequencer type, registered as Built.NewSequencer (a function from a
Machine to a new sequencer for it). For this exercise it needs:

    Everywhere()
    Where(b Field)
    Const(dst Field, n int)

Every operation in this set works in the context only.`,
		Checked: "Constants written under a random context; cells outside it must keep what they had.",
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqConst]() },
		Check:   checkConst,
	},
	{
		Key: "BITWISE", Set: 3, Title: "move, not, and, or, xor",
		Goal: "Copy a field, and combine two fields bit by bit.",
		Explain: `Each of these is one instruction per bit of the field, and each is
nothing more than a choice of memory table. The flag is not involved.

Move(dst, src) copies. Not(dst) flips in place. And, Or and Xor
combine src into dst.`,
		Build: `    Move(dst, src Field)
    Not(dst Field)
    And(dst, src Field)
    Or(dst, src Field)
    Xor(dst, src Field)`,
		Checked: "Each operation on random 12-bit numbers under a random context.",
		Hint: `Write the three tables that mean "a", "b" and "f" as constants.
Every other table is those three combined with Go's own &, | and ^.`,
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqBitwise]() },
		Check:   checkBitwise,
	},
	{
		Key: "ARITH", Set: 3, Title: "add, subtract, negate",
		Goal: "Arithmetic on fields of any width.",
		Explain: `Table 4.2 again, as a loop. Add(dst, src) adds src into dst;
Sub(dst, src) subtracts it; Negate(dst) replaces dst by its two's
complement.

One thing to watch: when an operation starts, the carry flag holds
whatever the last one left in it, and that differs from cell to cell.
Table 4.2 deals with this in its first instruction. Make sure yours
does too, for Negate as well, where the carry has to start at 1.

When src is shorter than dst, treat it as padded with zeros: the carry
still has to run to the top of dst.`,
		Build: `    Add(dst, src Field)
    Sub(dst, src Field)
    Negate(dst Field)`,
		Checked: "Random 12-bit numbers under a random context, and an addition of a 5-bit field into a 12-bit one.",
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqBitwise]() && seqHas[seqArith]() },
		Check:   checkArith,
	},
	{
		Key: "COMPARE", Set: 3, Title: "equal and less-than",
		Goal: "Compare two fields and leave one bit per cell.",
		Explain: `Equal(dst, a, b) sets the one-bit field dst to 1 in the cells where a
and b hold the same number, and to 0 in the others. Less does the same
for a < b, reading both as unsigned numbers.

The result is a field, not a flag, because a flag is the sequencer's
private scratch space and a field is something a program can keep. It
is also exactly what Where takes: compare, then do something only
where the comparison held. That pair is the "if" of this machine.

The comparing itself changes nothing but a scratch flag, so it does
no harm if cells outside the context take part in it. The storing of
the answer is what has to be limited to the context.`,
		Build: `    Equal(dst, a, b Field)
    Less(dst, a, b Field)`,
		Checked: "Random 12-bit numbers, some equal, under a random context.",
		Hint:    "Less is the borrow out of a subtraction that you never store.",
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqConst]() && seqHas[seqCompare]() },
		Check:   checkCompare,
	},
	{
		Key: "SHIFT", Set: 3, Title: "shift left and right",
		Goal: "Double or halve a number in place.",
		Explain: `ShiftLeft moves every bit of a field one address up and puts a 0 in
the lowest; the top bit is lost. ShiftRight moves every bit one down
and puts a 0 in the highest.

Mind the order in which you move the bits: each move overwrites
something.`,
		Build: `    ShiftLeft(f Field)
    ShiftRight(f Field)`,
		Checked: "Random 12-bit numbers under a random context.",
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqBitwise]() && seqHas[seqShift]() },
		Check:   checkShift,
	},
	{
		Key: "MUL", Set: 3, Title: "multiply",
		Goal: "Multiplication by shifting and adding.",
		Explain: `Mul(dst, a, b) puts a times b in dst, cut off at the width of dst.
The three fields need not be equally wide: two 6-bit numbers into a
12-bit dst is how you keep a whole product.

For each bit of b: in the cells where that bit is 1, add a into dst,
moved up by that many places. "In the cells where that bit is 1" is a
condition, and the context is a condition too, so for a moment you
need both at once.

Count the instructions when you are done. An addition costs about its
width; a multiplication costs about its width squared.`,
		Build:   `    Mul(dst, a, b Field)        (dst does not overlap a or b)`,
		Checked: "Random 12-bit numbers under a random context, then fields of unequal width.",
		Hint: `A second flag can hold "context AND this bit of b", made by one
instruction, and the additions can be conditional on that flag
instead.`,
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqMul]() },
		Check:   checkMul,
	},
	{
		Key: "ANYBIT", Set: 3, Title: "asking the context a question",
		Goal: "Is this bit set in any cell of the context?",
		Explain: `The global line through the sequencer. Any(b) says whether the
one-bit field b is 1 in at least one cell of the context.

This is what a host program loops on: "repeat while any cell is not
finished".`,
		Build:   `    Any(b Field) bit`,
		Checked: "A bit set nowhere, then in one cell, then in a cell outside the context.",
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqAny]() },
		Check:   checkAny,
	},
	{
		Key: "MAX", Set: 3, Title: "the largest value, and picking one cell",
		Goal: "Find the largest number in the context by asking one question per bit.",
		Explain: `The global line answers yes or no. A number can be had from it one bit
at a time.

Start with every cell of the context as a candidate. Ask: does any
candidate have the top bit set? If yes, the maximum has that bit, and
the candidates without it drop out. If no, the maximum does not have
it, and nobody drops out. Go on to the next bit down.

Max(f) returns the largest value of f in the context and whether the
context has any cell at all.

PickOne(self) turns a set of cells into one cell. A context is a set:
an instruction reaches all of its cells at once, and the global line
says whether anybody is there, not who. To work through a set one
member at a time, or to grab one free cell out of many, something
has to tell the members apart. The one thing that always differs
between two cells is their address.

So self is a field in which every cell holds its own address; the
check fills it in. PickOne(self) returns the address of one cell of
the context, whichever you like, and whether there was one at all.
With cells 3, 77 and 200 in the context, 200 is a right answer, and
so are 3 and 77. It is the same search as Max.`,
		Build: `    Max(f Field) (value int, found bit)
    PickOne(self Field) (cell int, found bit)`,
		Checked: "A random context of 256 cells; an empty context. Two instructions per bit and a few more are enough.",
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqMax]() },
		Check:   checkMax,
	},
	{
		Key: "COLLATZ", Set: 3, Title: "checkpoint: Collatz in every cell at once",
		Goal: "Every cell runs the 3n+1 problem on its own number until all have reached 1.",
		Explain: `Take a number. If it is odd, triple it and add one. If it is even,
halve it. Repeat until it is 1, and count the steps.

Every cell starts with its own address in the field n (cell 0, which
would never get there, starts with 1) and a zero in the field steps.
Write the program that leaves, in every cell, the number of steps its
number took.

The cells finish at different times. A cell that has reached 1 must
stop counting while the others go on, and the host has to know when
everybody is done. You have all the parts: the context for "only the
odd ones", "only the even ones" and "only those not finished", and the
global line for "is anyone not finished?".

On 256 cells the longest run is 127 steps (cell 231) and no number
needs more than 14 bits.`,
		Build: `A function, registered as Built.Collatz:

    func(m Machine, n, steps Field, free uint16)

n and steps are already loaded. Memory from address free upwards is
yours for scratch fields.

You get a machine, not a sequencer: make your own around it. The
machine is fresh, so every flag is 0 and no context is set when you
start. Afterwards only n and steps are looked at, not the flags.`,
		Checked: "The step count of every cell against an ordinary loop.",
		Hint: `Decide who is odd and who is even before you change anybody: after
3n+1 an odd number is even, and it must not be halved in the same
round.`,
		Started: func() bool { return Built.Collatz != nil },
		Check:   checkCollatz,
	},

	// ------------------------------------------------------------ set 4
	{
		Key: "PINS", Set: 4, Title: "the NEWS pins: four edges of a chip",
		Goal: "Inside a chip a cell hears its neighbour; at the edge it hears a pin.",
		Explain: `Until now cells only talked to the host. The cells are also laid out
as a grid, and each has a wire from its neighbours to the north, east,
west and south. The router of set 7 has no part in this: these are
plain wires from cell to cell.

Start with one chip. Its sixteen cells are a 4 by 4 grid, numbered
row by row. The wires between two cells of the chip never leave it.
The sixteen that stick out, four on each side, end in the chip's NEWS
pins.

Flag 8 is the NEWS flag. An instruction names one direction in its
News field, the same for every cell of the machine. At the end of the
instruction every cell's NEWS flag takes the flag result of its
neighbour in that direction: News = North means "listen to the cell
to your north".

So with News = North everything moves one row south. The top row has
no cell above it on the chip: its four bits come in over the north
pins. The bottom row's results have nowhere to go on the chip: they
leave over the south pins, for the chip below. The east and west pins
do nothing in that instruction.

A cell that sits the instruction out still sends. It stores nothing
and keeps its flags, but its ALU produces a flag result all the same,
and the wire carries it.

An instruction can read the NEWS flag, as Read or Cond. No instruction
can write it.

Why two steps. On the real chip the wires carry the flag results
during the third clock cycle and every NEWS flag latches at its end.
A simulation needs two steps for that, because the outgoing bits of
every chip must exist before any chip takes its incoming ones. It is
still one instruction of three cycles.

Thesis and choices. The thesis (4.1, 4.2) gives the 4 by 4 grid on
the chip, NEWS pins that carry it on to adjacent chips, a two-bit
direction, and a flag holding the flag output of that neighbour.
Chosen here:

  - Sixteen pins, each an input or an output depending on the
    direction. The thesis does not count them. Sixteen is the least
    that works, and it works because the whole machine listens the
    same way in an instruction: no link ever carries both ways at
    once. The package had 68 pins for everything.
  - The numbering of cells and pins.
  - What a direction means. The thesis can also be read the other way
    round, as "data moves north".
  - That a cell which sits out still sends.`,
		Build: `Two more methods on your chip:

    NewsOut() uint8
    NewsIn(pins uint8)

NewsOut comes after Store. It gives the four bits that leave the chip
in this instruction: the flag results, in that Store, of the four
cells on the side facing away from the direction listened to.

NewsIn(pins) ends the instruction. It hands the chip the four bits
that arrive on the side listened to, and every NEWS flag takes its
new value: from a pin for the four cells on that side, from the
neighbour on the chip for the other twelve.

    News     arrives at              leaves from
    North    row 0     0  1  2  3    row 3     12 13 14 15
    South    row 3    12 13 14 15    row 0      0  1  2  3
    East     column 3  3  7 11 15    column 0   0  4  8 12
    West     column 0  0  4  8 12    column 3   3  7 11 15

Bit 0 of the four is the first cell listed, bit 3 the last: along a
row the columns from west to east, along a column the rows from north
to south.

Store itself must leave the NEWS flags alone; they change in NewsIn
and nowhere else.`,
		Examples: `A chip with all flags 0. The flag result of every cell is its own bit
of A (Flag: 0xF0), and nothing is stored that was not there.

    LoadA(0xA5C3)       as a grid:    1 1 0 0     row 0, cells 0-3
    LoadB(0)                          0 0 1 1
                                      1 0 1 0
                                      0 1 0 1     row 3, cells 12-15

1. Listening north:

    Store(Nano{Mem: 0xF0, Flag: 0xF0, Write: FlagZero,
               Cond: FlagZero, News: North})
    NewsOut()        gives 0b1010: row 3 leaves, 0 1 0 1 from west
    NewsIn(0b0110)   and the NEWS flags are

        0 1 1 0      the pins
        1 1 0 0      what row 0 sent
        0 0 1 1      what row 1 sent
        1 0 1 0      what row 2 sent

2. Listening east, on a new chip:

    the same Store with News: East
    NewsOut()        gives 0b0101: column 0 leaves, 1 0 1 0 from north
    NewsIn(0b0011)   and the NEWS flags are

        1 0 0 1      every cell has the bit of the cell to its east;
        0 1 1 1      column 3 has the pins, 1 1 0 0 from north
        0 1 0 0
        1 0 1 0

3. Example 1 again, but with Cond: 0, Sense: true. Flag 0 is 0 in
   every cell, so no cell takes part and Store reports global 0. NewsOut
   and the NEWS flags come out exactly as in example 1.`,
		Diagram: `                    north pins (in when News = North)
                      |    |    |    |
                   +---------------------+
                   |  0    1    2    3   |
     west pins  -- |  4    5    6    7   | --  east pins
                -- |  8    9   10   11   | --
                -- | 12   13   14   15   | --
                   +---------------------+
                      |    |    |    |
                    south pins (out when News = North)

    News = North: 4 hears 0, 8 hears 4, 12 hears 8, and 0 hears the
    first north pin. The result of 12 leaves on the first south pin.`,
		Checked: "The three examples, then 2,000 random instructions that also read the NEWS flag, against sixteen model cells.",
		Hint: `Store has to keep all sixteen flag results until NewsIn, also those
of the cells that sat out. Until now a cell that sat out had no need
to report its flag result to anybody.`,
		Started: func() bool { return has[chipNews](newChip()) },
		Check:   checkChipNews,
	},
	{
		Key: "NEWS", Set: 4, Title: "the NEWS flag across chips",
		Goal: "Connect the pins: one grid out of many chips.",
		Explain: `One chip listens on its pins. Now connect the pins.

The chips sit in a square, numbered row by row like the cells in a
chip (GridCell in given.go). Sixteen chips make one seamless 16 by 16
grid, and a cell cannot tell whether its neighbour is on its own chip.

For every instruction: let every chip do its Store, then carry each
chip's NewsOut to the chip next door and hand it over with NewsIn.
All the Stores come first, because every cell's new NEWS flag depends
on a neighbour's result in the same instruction.

At the outer edge the grid wraps around: the west neighbour of
column 0 is the last column of the same row.

Thesis and choices. The thesis says the grid is carried on across
chips by connecting the NEWS pins of adjacent chips, and that this
does not involve the router. It says no more. Chosen here:

  - The square and its numbering. The square is a matter of wiring,
    not of where a chip stands. The real chips stood 32 to a board,
    16 boards to a backplane, 8 backplanes in 4 racks, and that
    packaging followed the router's cube: 5 of its 12 dimensions
    were wired on a board, 4 on a backplane, 3 by cable. The grid
    had to be laid over the same boards, with its wires crossing
    to another board or backplane wherever two grid neighbours
    stood apart. How, the thesis does not say.
  - The wrap-around. The thesis says the grid was used for input and
    output, so on the real machine the edge probably led to devices.
    A wire from one edge of the grid to the other would also have
    been its longest.`,
		Build: `A change to Exec, so that the NEWS flag of every cell of the machine
is right after every instruction, as seen through Flag(cell, 8).`,
		Diagram: `The north-west corner of the 16 by 16 grid, with cell addresses:

       chip 0         chip 1                 chip 3
     0  1  2  3 | 16 17 18 19 |   ...   | 48 49 50 51
     4  5  6  7 | 20 21 22 23 |         | 52 53 54 55
     8  9 10 11 | 24 25 26 27 |         | 56 57 58 59
    12 13 14 15 | 28 29 30 31 |         | 60 61 62 63
    ------------+-------------+
    64 65 66 67 | 80 81 82 83 |
       chip 4         chip 5

    across a chip edge, pin to pin:   east of 3 is 16
                                      south of 12 is 64
    around the outer edge:            west of 0 is 51
                                      north of 0 is 204`,
		Checked: "A random pattern on a 16 by 16 grid, listening in each of the four directions; then the same while no cell takes part.",
		Started: func() bool {
			m, ok := newMachine(4).(Machine)
			if !ok {
				return false
			}
			// started once a 1 somewhere shows up in some cell's NEWS flag
			m.Poke(0, 0, true)
			m.Exec(Nano{A: 0, Mem: 0xF0, Flag: 0xF0, Write: FlagZero, Cond: FlagZero, News: West})
			for c := 0; c < m.Cells(); c++ {
				if m.Flag(c, FlagNews) {
					return true
				}
			}
			return false
		},
		Check: checkNewsFlag,
	},
	{
		Key: "NEWSMOVE", Set: 4, Title: "moving a field to the neighbour",
		Goal: "Every cell receives a whole field from its neighbour.",
		Explain: `NewsMove(dst, src, dir) makes every cell's dst equal to the src of its
neighbour in direction dir: with dir West, each cell receives from the
cell to its west, so the picture as a whole moves east.

A bit takes two steps to cross: one instruction puts it on the wire
(as a flag result), and the next stores what arrived (reading the NEWS
flag). The second of those can already be sending the next bit.`,
		Build: `One more method on the sequencer:

    NewsMove(dst, src Field, dir uint8)`,
		Checked: "A 5-bit field in each direction on a 16 by 16 grid. One instruction per bit and one more are enough; twice that is allowed.",
		Started: func() bool { return seqHas[seqContext]() && seqHas[seqNews]() },
		Check:   checkNewsMove,
	},
	{
		Key: "LIFE", Set: 4, Title: "one generation of Life",
		Goal: "Conway's Game of Life on the grid.",
		Explain: `Each cell is alive or dead. In the next generation a cell is alive if
exactly three of its eight neighbours are alive now, or if exactly two
are and it is alive itself.

A cell has wires to four neighbours and needs to hear from eight. The
diagonal ones can be reached in two hops, and there is a way to count
that needs no diagonal at all: let each cell add up itself and its two
neighbours in the row, then add up those sums over the three rows.
That is a count of nine cells, itself included, and the rule can be
stated on it.

In April 1985 this was the first program to run on the first
Connection Machine.`,
		Build: `A function, registered as Built.Life:

    func(m Machine, alive Field, free uint16)

alive is one bit wide. One call is one generation. Memory from address
free upwards is yours.`,
		Checked: "Eight generations of a random start on a 16 by 16 and a 32 by 32 grid, against an ordinary Life.",
		Hint:    "On the count of nine: alive next if it is 3, or 4 and alive now.",
		Started: func() bool { return Built.Life != nil },
		Check:   checkLife,
	},
	{
		Key: "GLIDER", Set: 4, Title: "checkpoint: a glider crosses the edge",
		Goal: "A glider travels across the wrapped edge of the grid and stays a glider.",
		Explain: `Nothing new to build. A glider is five cells that reappear, one
column and one row further on, every four generations. This one
starts near the corner of a 16 by 16 grid and has to cross both edges.

Print a few generations for yourself. A count of the nano-instructions
per generation is worth a look too: it does not depend on the size of
the grid.`,
		Build:   "Nothing. The check runs your Life for sixteen generations.",
		Checked: "Sixteen generations, cell by cell.",
		Started: func() bool { return Built.Life != nil },
		Check:   checkGlider,
	},
}
