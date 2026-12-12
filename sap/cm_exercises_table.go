package main

import "github.com/deosjr/nand2tetris/cm"

func init() {
	cm.DescribeSet(5, "the SAP3 meets the machine", "Type the thesis's addition at the Forth prompt and read the sum back.")
	cm.DescribeSet(6, "Forth as the sequencer", "The Game of Life as a dozen lines of Forth.")
}

func cmFileHas(words []string, paths ...string) func() bool {
	return func() bool {
		return CM.Attach != nil && cmLoad("", append([]string{cmForthPath}, paths...)...).has(words...)
	}
}

var cmExercises = []cm.Exercise{
	// ------------------------------------------------------------ set 5
	{
		Key: "NANO", Set: 5, Title: "a device on the ports, and NANO",
		Goal: "A Forth word sends one nano-instruction to every cell.",
		Explain: `The cells have no program of their own. In the real machine their
instructions came from a sequencer: a small computer that sat between
the host and the cells and produced nano-instructions at full speed.
Your SAP3 takes that seat. In this set it only passes on instructions
that you type; in the next it makes them up.

Two things are needed.

A device. It sits on ports of the SAP3 and holds the cell machine you
built in ../cm. The Forth side writes numbers to a port; the device
puts them together into a Nano and calls Exec. A nano-instruction is
55 bits and a SAP3 word is 16, so it takes four words. The exercises
fix how the Forth word packs them, so that they can speak to it:

    a        the address A
    b        the address B
    flags    Read + 16*Write + 256*Cond + 4096*Sense + 8192*News
    tables   Mem + 256*Flag

A word NANO that takes those four numbers from the stack and sends
them.

A device is a Port (peripherals.go): it sees what is written to it on
SendIn and SendLoad, and acts on ClockTick.`,
		Build: `In a Go file of your own in this folder, a device, registered as

    CM.Attach = func(cpu *SAP3, m cm.Machine) { ... }

which puts it on whichever ports you choose (RegisterOutputDevice).

In forth/cm.fs:

    NANO ( a b flags tables -- )

The assembler is not loaded here. Define the instruction words you
need for CODE words (OUT, and a few to reach the stack) in cm.fs.`,
		Diagram: `    Forth        SAP3 port        your device        ../cm
    NANO  --->  four words  --->  one Nano  --->  Exec, in every cell`,
		Checked: "The eight instructions of table 4.2, typed as eight NANO lines, add two numbers in each of 64 cells.",
		Hint: `OUT wants its value in the A register. Look at how EMIT in the kernel
gets the top of the stack there, and at CODE 2DROP in your exercises.
Port 8 is taken; any of 9 to 15 is free.`,
		Started: cmStarted("NANO"),
		Check:   cmCheckNano,
	},
	{
		Key: "GLOBAL", Set: 5, Title: "the global line, from Forth",
		Goal: "Forth can ask whether any cell said yes.",
		Explain: `The way back. The global line of the cell machine becomes an input
port, and a word reads it.

An input port is read when the processor asks, and shows what the
device says at that moment. The global line is simply the machine's
Global() at the time of the read.

GLOBAL? leaves a flag in the way your Forth does: zero for no,
anything else for yes.`,
		Build: `An input port on your device (RegisterInputDevice), and in
forth/cm.fs:

    GLOBAL? ( -- flag )`,
		Checked: "An instruction whose flag result is 1 in every cell, then one whose flag result is 0.",
		Started: cmStarted("NANO", "GLOBAL?"),
		Check:   cmCheckGlobal,
	},
	{
		Key: "CELL", Set: 5, Title: "one cell's memory, from Forth",
		Goal: "Forth reads and writes a number in one chosen cell.",
		Explain: `The host's slow path, through the SAP3. It is how a program is given
its data and how an answer comes out.

A number is a field: so many bits from an address on, lowest first.
Your device will need to be told which cell and which address, and
then to pass bits one at a time in either direction. How you split
that over ports is up to you.

Your Forth has no shift. Halving with /MOD and doubling with * do the
same job.`,
		Build: `In forth/cm.fs:

    CELL@ ( cell addr len -- n )
    CELL! ( n cell addr len -- )`,
		Checked: "Two numbers read from two cells, one written to a third, and nothing written anywhere else.",
		Hint: `A read strobe is useful here: a device that is told it has been read
(SendRead) can move on to the next bit by itself.`,
		Started: cmStarted("CELL@", "CELL!"),
		Check:   cmCheckCell,
	},
	{
		Key: "ADD", Set: 5, Title: "checkpoint: the addition, typed and read back",
		Goal: "Table 4.2 at the Forth prompt, with the sum of two cells left on the stack.",
		Explain: `Nothing new to build. Eight NANO lines add 100 to a number in every
cell, and CELL@ fetches the result from two of them.

This is the whole original arrangement in small: a host (you), a
sequencer (the SAP3) and the cells.`,
		Build:   "Nothing.",
		Checked: "64 cells; the sums of cells 7 and 60 on the stack.",
		Started: cmStarted("NANO", "CELL@"),
		Check:   cmCheckAddForth,
	},

	// ------------------------------------------------------------ set 6
	{
		Key: "FIELD", Set: 6, Title: "FIELD: naming a place in every cell",
		Goal: "A defining word hands out memory in the cells.",
		Explain: `From here on the SAP3 makes the nano-instructions up. The micro-code
you wrote in Go for set 3 of ../cm comes back as Forth words, and the
Forth dictionary is the micro-code store.

First, somewhere to keep things. 8 FIELD X makes a word X that leaves
the address and the length of eight bits of cell memory, the same
eight bits in every cell. The next field starts where this one ends.

Every word of this set takes its fields as address and length, so a
word with two fields takes four numbers. Your Forth has no ROT; a few
variables to park arguments in will do.`,
		Build: `In forth/cm.fs:

    FIELD ( len -- )     defines a word:  ( -- addr len )`,
		Checked: "Three fields in a row: each starts where the one before ended.",
		Hint:    "CREATE and DOES>, as in CONSTANT, with two numbers kept.",
		Started: cmStarted("FIELD"),
		Check:   cmCheckField,
	},
	{
		Key: "CONTEXT", Set: 6, Title: "the context and constants",
		Goal: "Put a number in every cell, or only in the cells you choose.",
		Explain: `Set 3 of ../cm, exercise 1, in Forth. Choose a context flag and keep
to it. CM-WHERE loads it from a one-bit field, CM-EVERYWHERE sets it
in every cell, and every other word of this set stores only where it
is 1.

CM-CONST puts a number in a field. The number goes into the choice of
truth tables, one bit of it per instruction.`,
		Build: `In forth/cm.fs:

    CM-EVERYWHERE ( -- )
    CM-WHERE ( addr len -- )          len is 1
    CM-CONST ( addr len n -- )`,
		Checked: "Constants under a random context of 64 cells; cells outside it keep what they had.",
		Started: cmStarted("CM-EVERYWHERE", "CM-WHERE", "CM-CONST"),
		Check:   cmCheckContext,
	},
	{
		Key: "BITWISE", Set: 6, Title: "move, not, and, or, xor",
		Goal: "Copy a field and combine two fields, from Forth.",
		Explain: `One instruction per bit, and each word is a loop with a different
memory table. One word that does the loop, given a table, and five
that call it, is all it takes.`,
		Build: `In forth/cm.fs:

    CM-MOVE ( dst dlen src slen -- )
    CM-NOT  ( addr len -- )
    CM-AND  CM-OR  CM-XOR  ( dst dlen src slen -- )`,
		Checked: "Each on random 12-bit numbers under a random context.",
		Started: cmStarted("CM-WHERE", "CM-MOVE", "CM-NOT", "CM-AND", "CM-OR", "CM-XOR"),
		Check:   cmCheckBitwise,
	},
	{
		Key: "ARITH", Set: 6, Title: "add and subtract",
		Goal: "Table 4.2 as a Forth word.",
		Explain: `CM+ adds the second field into the first, CM- subtracts it. The carry
flag has to start clean in every cell, and a source that is shorter
than the destination counts as padded with zeros.`,
		Build: `In forth/cm.fs:

    CM+ ( dst dlen src slen -- )
    CM- ( dst dlen src slen -- )`,
		Checked: "Random 12-bit numbers under a random context, and a 5-bit field added into a 12-bit one.",
		Started: cmStarted("CM-WHERE", "CM-MOVE", "CM+", "CM-"),
		Check:   cmCheckArith,
	},
	{
		Key: "COMPARE", Set: 6, Title: "equal and less-than",
		Goal: "Compare two fields and leave one bit per cell.",
		Explain: `CM= sets a one-bit field where two fields hold the same number, and
clears it elsewhere; CM< does the same for less-than, unsigned. The
answer is stored in the context only. Three fields make six numbers
on the stack.`,
		Build: `In forth/cm.fs:

    CM= ( dst 1 a alen b blen -- )
    CM< ( dst 1 a alen b blen -- )`,
		Checked: "Random 12-bit numbers, some equal, under a random context.",
		Started: cmStarted("CM-WHERE", "CM-CONST", "CM=", "CM<"),
		Check:   cmCheckCompare,
	},
	{
		Key: "SHIFT", Set: 6, Title: "double and halve",
		Goal: "Shift a field by one bit in place.",
		Explain: `CM-SHL moves every bit of a field one address up and clears the
lowest. CM-SHR moves every bit one down and clears the highest.`,
		Build: `In forth/cm.fs:

    CM-SHL ( addr len -- )
    CM-SHR ( addr len -- )`,
		Checked: "Random 12-bit numbers under a random context.",
		Started: cmStarted("CM-WHERE", "CM-MOVE", "CM-SHL", "CM-SHR"),
		Check:   cmCheckShift,
	},
	{
		Key: "ANY", Set: 6, Title: "asking the context a question",
		Goal: "A Forth loop can run until no cell has anything left to do.",
		Explain: `CM-ANY? says whether a one-bit field is 1 in any cell of the context.
It is one instruction and one GLOBAL?. With it a program can say
BEGIN ... CM-ANY? WHILE ... REPEAT.`,
		Build: `In forth/cm.fs:

    CM-ANY? ( addr len -- flag )      len is 1`,
		Checked: "A bit set nowhere, then in one cell, then in a cell outside the context.",
		Started: cmStarted("CM-EVERYWHERE", "CM-WHERE", "CM-ANY?"),
		Check:   cmCheckAny,
	},
	{
		Key: "NEWS", Set: 6, Title: "moving a field to the neighbour",
		Goal: "Every cell receives a field from its neighbour on the grid.",
		Explain: `Set 4 of ../cm, exercise 2, in Forth. CM-SHIFT makes every cell's
first field equal to the second field of its neighbour in the given
direction: 0 north, 1 east, 2 west, 3 south. With 2, each cell
receives from the west.`,
		Build: `In forth/cm.fs:

    CM-SHIFT ( dst dlen src slen dir -- )`,
		Checked: "A 5-bit field in each of the four directions on a 16 by 16 grid.",
		Started: cmStarted("CM-EVERYWHERE", "CM-SHIFT"),
		Check:   cmCheckNewsShift,
	},
	{
		Key: "LIFE", Set: 6, Title: "checkpoint: Life from Forth",
		Goal: "The Game of Life as a Forth program.",
		Explain: `Your Life of set 4, written with the words of this set. It goes in a
file of its own, read after cm.fs.

The check loads a pattern into the field ALIVE of a fresh machine and
then runs GEN. So GEN must not rely on anything done to the cells
while the file was being read: if it needs a constant in a field, it
has to put it there itself.

When it passes, the test tells you how many SAP3 clock ticks went by
for each nano-instruction. The cells need three machine cycles for
one. That gap is the thesis's argument for a sequencer built for the
job [sections 3.6 and 4.5].`,
		Build: `In forth/life.fs:

    ALIVE ( -- addr 1 )     a field
    GEN ( -- )              one generation`,
		Checked: "Three generations of a random start on a 16 by 16 grid, against an ordinary Life.",
		Started: cmFileHas([]string{"ALIVE", "GEN"}, cmLifePath),
		Check:   cmCheckLife,
	},
	{
		Key: "COLLATZ", Set: 6, Title: "checkpoint: Collatz from Forth",
		Goal: "A Forth loop that ends when the cells say they are done.",
		Explain: `Your Collatz of set 3, in Forth, in a file of its own. The fields N
and STEPS are loaded by the check: every cell gets a number from 1 to
9 in N and zero in STEPS. COLLATZ leaves the number of steps in STEPS.

As with Life, COLLATZ has to set up whatever it needs itself.`,
		Build: `In forth/collatz.fs:

    N ( -- addr len )        at least 6 bits
    STEPS ( -- addr len )    at least 5 bits
    COLLATZ ( -- )`,
		Checked: "64 cells; the step count of every one.",
		Started: cmFileHas([]string{"N", "STEPS", "COLLATZ"}, cmCollatzPath),
		Check:   cmCheckCollatz,
	},
}
