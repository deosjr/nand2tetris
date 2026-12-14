# A Connection Machine, exercise by exercise

An outline for building a simulated CM-1 (W. Daniel Hillis, *The Connection
Machine*, 1985) in this repository, in the same style as the SAP3 Forth: a
table of exercises, each with a goal, an explanation, hints, a picture and
test cases, and a test run that always prints what to build next.

This file is the plan the exercises were written from. All twelve sets
are now written out as exercises (1 to 4 and 7 in this folder, the rest
in `../sap`); where the two differ in detail, the exercises are the
authority. See `README.md` for how to work.

Status: every set has been solved once, outside the repository, to check
that it can be done in this order and that its checkpoint is true. The
Forth ran on the SAP3 simulator with the prelude as it stood on
2026-12-08, after the SAP3's ports became components. The numbers quoted
come from that solution. Not solved: exercise 10 of set 7, exercises 2
and 3 of set 8, exercise 8 of set 10, and exercises 9 and 10 of set 12.

## The machine in one paragraph

65,536 cells. Each cell is 4,096 bits of memory, 16 one-bit flags, and an
"ALU" that is two 8-entry truth tables. Every cell receives the same
instruction at the same time; a cell either carries it out or sits it out,
depending on one of its own flags. Cells talk to their four grid neighbours
directly, and to any other cell through a network of 4,096 routers wired as
a 12-dimensional cube. A conventional computer, the host, tells the whole
thing what to do. The original host was a Lisp machine. Here you play
the host yourself at first, typing Forth at a SAP3 that stands between
you and the cells; the last sets build a crude Lisp machine to take your
place.

## Levels of code

The thesis names four instruction sets (table 4.1). The sets below climb
them one at a time.

| Level | Who runs it | In this build | Sets |
|---|---|---|---|
| nano-instruction | every cell, at once | a Go struct: two addresses, three flag numbers, two truth tables | 1, 2 |
| micro-code | the sequencer | first Go functions, then Forth colon words on the SAP3 | 3, 4, 6 |
| macro-instruction | handed to the sequencer by the host | first a Forth word such as `CM+`, then four words in a FIFO | 6, 8, 9 |
| host code | the host | at first you, typing Forth; from set 10, a small Scheme on a second machine | 6, 8, 10, 11 |

## Ground rules

- **Who writes what.** You write the hardware (Go), the micro-code and the
  Forth. The exercise table, the checks and this spec are tooling.
- **Target.** The CM-1 as the thesis describes it, with two departures that
  are marked where they occur: the referral rule comes from the patent, and
  the buffer count is a parameter (thesis: seven; machine as built: five).
- **Size is a parameter.** A cube of dimension *n* has 2^n chips of 16
  cells. Tests run on n = 4: 16 chips, 256 cells, a 16 x 16 grid. The real
  machine is n = 12.
- **Three boxes, as in the original.** Host, sequencer, cells. The SAP3
  running Forth is the sequencer. Lisp runs on the host and never in the
  cells. Nothing from `lispmachine` is reused.
- **Package layout.** `sap` is `package main` and cannot be imported. So
  the machine is an ordinary package, `cm`, which `sap` attaches as a
  device.
- **Checking.** `go test -run TestExercises -v ./cm` prints the next
  exercise and checks the finished ones. The package has to compile with
  nothing built, so the tests probe for what exists instead of calling it
  directly.
- **Sources.** Every rule in an exercise names where it comes from:
  **[T 4.2]** thesis section, **[P]** patent US 4,598,400, **[C2]** CM-2
  Technical Summary, **[ours]** a choice made here because no source
  settles it.

## Order

```
  1 -> 2 -> 3 -> 4 -> 5 -> 6 ----> 8 -> 9 ----> 11 -> (12)
            2 -----------> 7 --/         10 --/
```

- **Sets 1 to 4 are a project in themselves.** They are Go only and end
  with the Game of Life. Nothing has to come before them.
- **Set 7, the router, needs only set 2.** It can be tried early, on a
  cube of dimension 4, to find out whether the network is the part worth
  the effort. It is where most of what is new sits.
- **Set 10, the Lisp, needs nothing from the Connection Machine.** It can
  be done at any time, or left out; sets 1 to 9 are complete without it.
- **Set 12, J, is an optional extra** on top of the Lisp.

Before set 5:

- The SAP3's ports: a device is a port. It drives the bus when read, is
  told when it is being read, and acts on the clock tick. All sixteen
  can be used.
- Forth: nothing is missing. The reference solution uses only the kernel
  and the prelude, plus six instruction words (`DEX,` `INX,` `LDN,`
  `STN,` `INP,` `OUT,`), `BRB,` and `CODE`; the rest of `assembler.fs` is
  not needed and would cost memory. `ROT`, `2DUP`, shifts and a counted
  loop would be pleasant. Shifting is done with `*` and `/MOD`, and words
  that take two fields put their four arguments in variables.
- The Forth's own last three exercises (labels, the kernel in Forth, the
  fixed point) are still open. Nothing here depends on them: the
  micro-code needs `CODE` words, which already work.

Two warm-ups that are smaller than any set and reused later:

- **A device on a port.** A panel of lights as a Go device on a SAP3
  output port, with a Forth word that sets one. This is set 5 without the
  Connection Machine, and the panel becomes the machine's display.
- **Two SAP3s on a wire.** One Forth sends numbers through a FIFO, the
  other prints them. This is set 9 without the Connection Machine.

---

## Set 1: one cell

**Goal: a single cell adds two 8-bit numbers, one bit per instruction.**

You write: Go, gate level, in the style of `gate.go` and `sap/alu.go`.

1. The ALU: three input bits (A, B, F) select one entry from each of two
   8-bit truth tables. One result goes to memory, one to a flag. [T 4.2]
2. Flags: sixteen one-bit registers. Eight are general purpose. The zero
   flag always reads 0. [T 4.2]
3. Flag selection: read-flag picks the F input, write-flag picks where the
   flag result lands.
4. Memory: 4,096 bits. Read at address A, read at address B, write back at
   address A. [T 4.2]
5. One nano-instruction as three sub-cycles: load A, load B, store. [C2 10.2]
6. Condition: a condition flag and a sense bit. If they disagree, nothing
   is stored. [T 4.2]
7. Worked example: table 4.2 of the thesis. Eight nano-instructions, memory
   table "odd number of ones", flag table "two or more ones", carry in
   flag 1. [T 4.6]
8. Subtraction: the same eight instructions with one truth table
   changed. Which one, and to what?

Checkpoint: `1000..1007` plus `2000..2007` gives the sum in `2000..2007`,
for every pair of 8-bit values.

## Set 2: sixty-five thousand cells

**Goal: one instruction stream, many cells, and a way for the host to ask
"did anyone?"**

You write: Go.

1. A chip: sixteen cells sharing one instruction and sixteen memory
   pins, with no memory of its own. The memory is beside it: 4,096 words
   of sixteen bits, one bit per cell. One method per clock cycle: load A,
   load B, store. [T 4.1, 4.2] A cell that sits out puts back the bit it
   loaded from A; that is [ours], the thesis does not say.
2. The global line: the OR, over the cells whose condition held, of the
   flag result of the instruction. That definition is [ours]; the thesis
   says only that any cell may assert the line.
3. A machine: 2^n units of one chip and its memory. The checks see the
   machine only through its methods, so the layout is the builder's.
4. The host's slow path: read and write one cell's memory. [T 1.5]
5. Divergence: the same stream gives different results in different cells,
   through the condition flag. Absolute value is the test.
6. Every cell learns its own address (written by the host, the slow way).
7. Optional: a second implementation that stores one machine word per 64
   cells, checked against the first instruction for instruction. This is
   what makes n = 12 fast.
8. A cycle counter: a nano-instruction costs three machine cycles.
   [T 4.2] Later sets use it to compare costs.

Checkpoint: load a different number into every cell, broadcast one
comparison, and read from the global line whether any cell holds 42.
No loop over cells anywhere, and ten nano-instructions for an 8-bit
field. The number 42 is never stored: it is in the choice of truth
tables.

## Set 3: from bits to numbers

**Goal: a small vocabulary of operations on fields, each one a loop of
nano-instructions. This is the micro-code, prototyped in Go.**

A field is a run of bits at the same address in every cell. [C2 9.1]

You write: Go functions that take fields and produce nano-instructions.

1. Move, complement.
2. And, or, exclusive-or.
3. Add, subtract, negate.
4. Equal and less-than, leaving one bit per cell.
5. Constant: put the same number in every cell.
6. Context: load the condition flag from a one-bit field, so that what
   follows only happens in the cells where it is set. [C2 9.1]
7. Shift a field left or right by one bit within the cell.
8. Multiply, by shifting and adding.
9. Read a field out of one cell.
10. The largest value held by any cell, found by asking the global line
    one question per bit of the field. Then the address of one cell that
    holds it.

Checkpoint: Collatz, everywhere at once. Every cell starts with its own
address (cell 0, which would never get there, starts with 1). Where the
number is odd it becomes 3n+1, elsewhere n/2, and each cell counts its
steps, until the global line says every cell has reached 1. On 256 cells
the longest run is 127 steps (cell 231) and 14 bits are enough; on the
full machine it is 339 steps (cell 52,527) and 30 bits, in about 70,000
nano-instructions.

## Set 4: neighbours

**Goal: Conway's Game of Life, the first program that ran on the real
machine (April 1985).**

You write: Go for the wiring, then micro-code on top of set 3.

1. The NEWS flag: after every instruction it holds the flag result of the
   neighbour to the north, east, west or south, as that instruction
   selected. [T 4.2] That it is latched whether or not the neighbour's
   condition held is [ours]. First on one chip: twelve cells hear a cell
   of the chip, the four on the edge hear a NEWS pin, and the far edge
   drives its pins. The thesis names the pins [T 4.1] without counting
   them; sixteen, each in or out according to the direction, is [ours].
2. The grid: 4 x 4 cells inside a chip, chips joined edge to edge through
   their NEWS pins, without the router. [T 4.1] Three things are [ours]:
   the numbering (row by row, `GridCell`); that a direction names the
   neighbour a cell listens to, where the thesis can also be read as the
   way the data moves; and that the outer edge wraps, where the thesis
   says the path was used for input and output.
3. Move a field to the neighbouring cell. One instruction per bit and one
   more: each instruction stores the bit that arrived and sends the next.
4. Count: each cell adds itself and its two neighbours in the row, then
   adds the rows above and below. Nine cells, with set 3's addition.
5. The rule, on that count of nine: alive next if it is 3, or if it is 4
   and the cell is alive now.
6. A way to see it: print the grid.

Checkpoint: a glider on the 16 x 16 grid, placed so that it crosses the
wrapped edge, is the same shape one cell down and across after four
generations. A generation is 56 nano-instructions whatever the size of
the grid.

## Set 5: the SAP3 meets the machine

**Goal: type table 4.2 at the Forth prompt and read the sum back.**

You write: one Go device, a few Forth words.

1. The device: an output port that collects four 16-bit words into one
   nano-instruction and runs it. 12 + 12 bits of address, 15 bits of flag
   numbers, sense and direction, 16 bits of truth tables: 55 in all, the
   same count as the thesis. The packing is [ours].
2. The way back: an input port for the global line and for one cell's
   memory. A port's output is whatever the device says at the moment it
   is read, so a status line is simply its current state.
3. Forth: a `CODE` word around `OUT,` and one around `INP,`.
4. `NANO ( a b flags tables -- )`.
5. Truth tables as named constants.
6. `GLOBAL? ( -- f )`.
7. Reading and writing one cell from Forth.

Checkpoint: set 1's addition, driven from Forth source, and the sum of
one cell read back and printed.

## Set 6: Forth as the sequencer

**Goal: the Game of Life as a dozen lines of Forth.**

You write: Forth. The micro-code of sets 3 and 4, now as colon words. The Forth
dictionary is the micro-code store, and you at the prompt are the host.

1. `FIELD`: a defining word. `8 FIELD X` makes `X`, which leaves an
   address and a length.
2. `CM-MOVE`, `CM-NOT`, `CM-AND`, `CM-OR`, `CM-XOR`.
3. `CM+`, `CM-`.
4. `CM=`, `CM<`.
5. `CM-CONST`.
6. `CM-WHERE` and `CM-EVERYWHERE`: the context.
7. `CM-SHIFT`, along the grid.
8. Life.
9. Collatz, looping on `GLOBAL?`.
10. Measure: how many SAP3 clock ticks go by per nano-instruction? This
    is the thesis's argument for putting a sequencer between host and
    cells. [T 3.6, 4.5] (About 3,000 in the reference solution, against
    3 machine cycles in the cells.)

Checkpoint: Life and Collatz from a `.fs` file, with the same results as
sets 3 and 4, and the same number of nano-instructions: 56 for a
generation, 14,004 for Collatz on 256 cells. The words of sets 5 and 6
take about 900 cells of the dictionary; Collatz takes 43 million SAP3
ticks.

---

## What the router is

Sets 1 to 6 give cells two ways to communicate: with the host, and with
their four grid neighbours. Neither lets a cell follow a pointer. If cell
9 holds the number 40,000 and wants to put a value into cell 40,000, it
has no wire to it.

The router is the hardware that delivers such a message. There is one
router per chip, so 4,096 of them. Each is wired to 12 others: router *i*
to router *i* with one bit of its 12-bit address flipped. A message
carries the address of its destination, written as "which bits still
differ from where I am now". Crossing wire *k* flips bit *k*. When no bits
differ, the message has arrived and is written into the destination cell's
memory.

All messages move at once. Time is divided into petit cycles; in each one,
the routers go through the 12 wires in order, and on each wire a router
may send one message. So a lone message always arrives within one petit
cycle. When two messages at one router want the same wire, the older one
goes and the other waits in a buffer for the next petit cycle. When the
buffers are full and another message might come in, the router pushes its
newest message out over the current wire even though that takes it a step
further away. The thesis calls this referral.

That is all of it. It is the hard part of the machine because everything
happens at once and the buffers are small, not because any single rule is
complicated.

## Set 7: the router

**Goal: every cell sends one message to some other cell, and every message
arrives exactly once.**

You write: Go. Behaviour first; bit-level timing is the optional last
exercise.

1. Wiring: who is connected to whom. Each router has 12 neighbours and the
   relation is symmetric. [T 4.3]
2. Relative addresses: destination exclusive-or current position.
3. One wire, one step: the oldest message that needs wire *k* crosses it
   and has bit *k* flipped. [T 4.3]
4. A petit cycle: the 12 wires in order. A message that arrives on wire 3
   can leave on wire 7 in the same petit cycle.
5. Delivery: a message with no bits left is written into its cell.
6. Waiting: a fixed number of buffers, kept from one petit cycle to the
   next, oldest first. [T 4.3]
7. Injection: cells offer messages through the router-data flag; the
   router takes at most four per petit cycle and never more than it has
   room for, and answers through the acknowledge flag. [T 4.2, 4.3]
   Where in a cell's memory the outgoing message lies is [ours]. A cell
   must know its own address to work out the relative one. And the
   sequencer needs to hear when the network is empty: a "busy" line,
   [ours], which no source confirms.
8. Referral: when the buffers are full, the newest message is forced out.
   [P]. The thesis states this rule in terms of a worst-case count, and
   taken literally that version never settles.
9. Collisions at the destination: two messages for the same address are
   combined with OR. [T 4.3]
10. Optional: messages as streams of bits, one bit per machine cycle, in
    the format of figure 4.2.

Checkpoints: a message to the opposite corner of the cube arrives in one
petit cycle. A burst of one message per cell, to a random rearrangement of
the cells, is delivered completely, no router ever holds more than its
buffers, and on the full machine it takes between 12 and 18 petit cycles
(about 10 on the 16-chip cube). The small cube is a weak test of
referral: without it a router there only just overflows, 8 messages in 7
buffers, where the full machine reaches 13.

## Set 8: pointers

**Goal: shortest paths in a graph, the problem the thesis opens with.**

You write: Forth.

1. `CM-SEND`: every cell in the context sends a field to the cell whose
   address is in another field. It repeats petit cycles until the global
   line says nothing is left to send.
2. `CM-GET`: the reverse. A cell asks, the other end answers.
3. A graph: each cell is a vertex and holds the addresses of a few others.
   Vertices with many edges are spread over a small tree of cells. [T 1.4]
4. Path length: the start is 0. In round *r*, the cells labelled in the
   round before send one bit along each of their edges; a cell that
   receives one and has no label yet takes *r*. Repeat until no cell is
   newly labelled. All messages of a round say the same thing, so the
   router's OR is all the combining this needs. [T 1.4, 2.5]
5. Reduce: the sum of a field over all cells. Each cell adds in the
   value of its partner across one wire of the cube, one wire per round,
   so the whole machine is summed in as many rounds as there are address
   bits. [T 2.3, 4.4]
6. Costs: with an addition as 1, the published figures are 4 for a move
   to a grid neighbour, 25 for a move through a pointer and 32 for a
   multiplication. [Kahle and Hillis] How close is the cycle counter?
   (Multiplication can be made to agree. The neighbour move comes out at
   1, not 4. The pointer move cannot be compared until the router counts
   bits, exercise 10 of set 7.)

Checkpoint: the labels equal those of an ordinary breadth-first search
written in Go, on a random graph, and cells that cannot be reached stay
unlabelled. On 256 cells with two edges each, the reference run took 16
rounds, 1,792 nano-instructions and 62 petit cycles. The sum of exercise
5 took 940 nano-instructions and 9 petit cycles.

---

## Where the Lisp ran

Not on the Connection Machine. A cell has no program counter and cannot
run a program in any language.

The original setup had three boxes [T 4.5; Kahle and Hillis]:

```
  front end                 sequencer                  cells
  (Symbolics 3600      -->  (micro-coded          -->  (65,536 of them)
   Lisp machine, or         controller)
   a VAX)
        macro-instructions        nano-instructions
        through a FIFO            broadcast to all
  <--   results through      <--  global line,
        a second FIFO             one cell's memory
```

- The **front end** ran the user's \*Lisp program: ordinary Lisp, with the
  evaluator, the heap, the compiler and the editor all on that machine.
  Only the parallel data lived in the cells.
- The **sequencer** took one macro-instruction, such as "add the 8-bit
  field at 1000 into the field at 2000", and played out the
  nano-instructions for it. [T 4.6]
- The **cells** did what sets 1, 2 and 4 build.

Seen this way, the SAP3 running Forth is not the front end. It is the
sequencer: a small programmable machine whose programs (Forth words) turn
short requests into streams of nano-instructions. In sets 5 to 8 you sit
at its prompt and play the front end yourself. Sets 9 to 11 replace you
with a machine.

Not in reach: \*Lisp itself, which extends all of Common Lisp, and the
thesis's CmLisp. In reach: a small Scheme with one extra kind of value.

## Set 9: the front end's side of the wire

**Goal: the path-length program of set 8 runs from a tape of
macro-instructions. No Forth source is read after the sequencer boots.**

You write: Forth for the sequencer, Go for the two FIFOs.

1. A macro-instruction is four 16-bit words: an opcode, two field
   addresses and a length. [T 4.6] That is one operand short for a send,
   which needs a destination, the data, its length and where to put it;
   the reference solution sets the last with an instruction of its own.
2. The instruction FIFO: a Go device on a SAP3 input port. [T 4.5]
3. The opcode table: opcode to Forth word.
4. The sequencer loop: read four words, look up the word, `EXECUTE` it,
   repeat. This replaces the Forth prompt.
5. The result FIFO: answers back to the front end, on an output port.
   Which macro-instructions answer? [T 4.5]
6. An empty FIFO: what does the sequencer do when the front end has
   nothing ready? A second port that says "not empty", and a loop that
   waits on it.
7. Field allocation moves to the front end: the sequencer is only told
   addresses.

Checkpoint: a Go test plays front end. It writes the macro-instructions
for path length into the FIFO and reads the labels out of the other one.
In the reference run, 214 macro-instructions became the same 1,792
nano-instructions as in set 8.

## Set 10: a crude Lisp machine

**Goal: `(define (fib n) ...)` typed at the front end and evaluated there.
The Connection Machine is not involved.**

This is a second machine, separate from the sequencer. Forth brings it
up: the evaluator is written in Forth, and once its prompt answers, Lisp
is the only language typed at it.

The machine is a second SAP3 with a pair memory: a car RAM and a cdr RAM
of 16-bit words on its ports, so the heap does not use the SAP3's own
4,096 words. The SAP3 is chosen over the Hack machine because Forth is
already there to write the evaluator in, because devices attach to its
ports without changing the processor, and because a Hack with a pair
memory is what `lispmachine` already is.

You write: Forth, and the pair memory in Go.

0. The pair memory: give it an address, read or write car or cdr.

1. Tagged values: a word is a number, a symbol or a pointer to a pair.
2. `CONS`, `CAR`, `CDR` and a free list.
3. The reader: text to pairs.
4. The printer.
5. `EVAL` for numbers, symbols and `quote`.
6. `if`, `define`, `set!`, `begin`.
7. Environments as association lists.
8. `lambda`, closures and `APPLY`.
9. Primitives: `cons car cdr + - = < eq? null?`.
10. A garbage collector.

Checkpoint: `(fib 10)` is 55, a loop of 300 steps runs without the stack
growing, and a session of 120 forms keeps going because the collector
runs between them.

What the reference solution chose, none of it forced:

- A value is tag times 4,096 plus payload and stays below 32,768, so no
  word ever depends on how the SAP3 treats the sign bit. Numbers are
  therefore 0 to 4,095.
- A symbol is the address of its entry in a list of names, and a name is
  a list of characters, all in the pair memory. The SAP3 holds no symbol
  table.
- The evaluator is a loop: `if` and calling a closure go round again
  instead of calling the evaluator. With a return stack of 256 cells
  this is not optional.
- `define` always binds globally and a second `define` hides the first,
  which is all the assignment the later sets need.
- The mark bit is the top bit of a pair's car.
- The collector runs only between top-level forms, where the global
  bindings and the names are the only roots. Exercise 8 is what it takes
  to collect in the middle of an evaluation, and it is not solved: one
  form that conses more than is free still fails.

It takes 1,350 dictionary cells of the 1,700 free, and it is slow:
`(fib 10)` is about a hundred million SAP3 ticks.

## Set 11: parallel values

**Goal: the path-length program as ten lines of Scheme on the front end,
driving the cells through the sequencer.**

You write: ten lines of Forth on the front end, and Scheme.

A parallel variable is one more type of Lisp value. On the front end it is
just a field address and a length. The numbers themselves are in the
cells. Each procedure below puts one macro-instruction into the FIFO. This
is the core of what \*Lisp offered.

Two primitives are enough: `(cm op a b len)` sends a macro-instruction,
and `(cm-ask op a b len)` sends one and waits for the answer. Everything
in the table can then be written in Scheme.

| Procedure | Meaning | Macro-instruction |
|---|---|---|
| `(make-pvar bits)` | allocate a field | none: the front end keeps the map |
| `(pvar-fill! p n)` | the same number everywhere | constant |
| `(p+ a b)`, `(p- a b)` | cell by cell | add, subtract |
| `(p= a b)`, `(p< a b)` | one bit per cell | equal, less |
| `(pwhen bit thunk)` | run with the context narrowed | set context, restore |
| `(pshift p direction)` | along the grid | shift |
| `(psend dest value)` | through the router | send |
| `(pany? bit)` | is it set anywhere? | global, with an answer |
| `(psum p)` | the total over all cells | reduce, with an answer |
| `(pref p address)` | one cell's value | read, with an answer |

1. The pvar type and `make-pvar`.
2. The front end's output port to the instruction FIFO.
3. The arithmetic and comparison procedures.
4. `pwhen`.
5. `psend`, `pany?`, `pref`, and the result FIFO.
6. `alpha` and `beta`, the two operators the thesis builds everything on,
   written in Scheme on top of the table. [T 2.2, 2.3]
7. Path length. [T 2.5]

Checkpoint: three machines in one test. The front end evaluates Scheme,
the sequencer runs Forth, the cells run nano-instructions, and the labels
equal those of set 8. In the reference run the two SAP3s share a clock
and are joined by two FIFOs; 215 macro-instructions became 1,794
nano-instructions, and the collector ran once on the way.

## Set 12 (optional): J as a shorthand

**Goal: `+/ (i. 256) < 100` given to the Lisp host answers 100, and the
counting was done in the cells.**

A second, shorter way to say what set 11 says. It is written in the
Scheme of set 10, runs on the Lisp host, and does nothing but call the
procedures of set 11. The structure follows the J interpreter in
`github.com/deosjr/claudeIoJ`, with one difference: an array's numbers
are in the cells, and only its length stays on the host.

You write: Scheme.

1. A sentence as a list: `(j '(+/ (i. 256) < 100))`. The Lisp reader has
   already split it into words and nested the parentheses, so there is
   no tokeniser to write.
2. Nouns: a number, or an array. An array of *n* items is a parallel
   variable in cells 0 to *n*-1, and every operation on it runs in the
   context "address less than *n*".
3. Right to left: the leftmost verb divides the sentence, and what is to
   its right is evaluated first.
4. One verb, two meanings: with a noun on its left it takes two
   arguments, without one it takes one.
5. The arithmetic and comparison verbs, as a table from symbol to the
   procedure of set 11. A number next to an array becomes a constant in
   every cell. This is the thesis's alpha. [T 2.2]
6. `i.`: every cell already knows its own address.
7. `+/`: the reduce of set 8. This is the thesis's beta. [T 2.3]
8. `=:`: names for nouns.
9. `{`: `x { y` fetches, for every item of `x`, the item of `y` it
   points at. The J spelling of following a pointer, through the router.
10. Repetition: apply a sentence until its result stops changing. The
    interpreter in `claudeIoJ` has nothing like it yet; without it J can
    state a parallel expression but not a parallel algorithm.

Checkpoint: the sentence in the goal, and path length as a few J
sentences with the same labels as set 8.

Solved so far: exercises 1 to 7, in about a dozen lines of Scheme. The
sentence in the goal answers 100, and `+/ (i. 256) < 7` answers 7. It
needed two more macro-instructions in the sequencer, less-than and sum.
`+/ i. 256` shows the host's limit: the cells compute 32,640 and the
12-bit Lisp prints 3,968. Arrays shorter than the machine, `{` and
repetition are not solved, so neither is path length in J.

Left out: rank and arrays of more than one dimension (they would map onto
the grid), boxes, and numbers that are not integers.

---

## What is new here, and what is not

Measured against what this repository already contains: the Hack machine
from gates to compiler, the Lisp machine built on it, SAP-1 to SAP-3, and
a Forth that compiles its own kernel.

New:

- **One control unit, many datapaths.** Every machine so far has one of
  each. Here the control word is broadcast, and the question "what if
  cells need to do different things?" has to be answered without a branch.
  (Sets 1, 2)
- **Selection instead of branching.** A condition is a bit per cell that
  masks the next instructions. An if-else runs both arms, each where it
  applies. (Sets 2, 3, 6)
- **Arithmetic in time instead of space.** The loop inside `Add16`
  becomes a loop of instructions. Word length stops being a property of
  the machine: a field is as wide as you say, addition costs its width
  and multiplication its width squared. (Sets 1, 3)
- **A general logic element.** The ALU is a lookup table, not a set of
  wired-up functions. This is the building block of an FPGA. (Set 1)
- **Asking a question of memory.** "Does any cell hold 42?" is one
  instruction and one wire. Finding a maximum or picking one cell out of
  many is a short conversation over that wire. (Sets 2, 3)
- **More than one machine.** Three machines with different speeds, joined
  by queues. Why the queues are there, what limits the whole, and what
  each side may assume about the other. (Sets 5, 6, 9, 11)
- **A network.** This is the largest new area; nothing so far has had two
  things happening at once that could get in each other's way. A
  topology and why this one; addresses that are directions; contention,
  buffering, refusing and retrying; a rule that can go round in circles
  and one that cannot; throughput, delay and saturation as things you
  measure. (Set 7)
- **Testing what has no single right answer.** Which message wins a wire
  is a choice, so the checks are properties: everything arrives once,
  nothing overflows, it takes about this long. (Set 7)
- **Algorithms counted in rounds.** A graph search as a wave, a sum in a
  number of steps equal to the depth of a tree, a cost that depends on
  how far data has to travel. (Sets 4, 8)
- **A language whose values are elsewhere.** A parallel variable on the
  host is a handle; the numbers are in another machine. Map and reduce
  (the thesis's alpha and beta) as the only two ways to touch them. The
  same shape as array languages and graphics-processor programming today.
  (Set 11)
- **Simulating many small things at once.** Storing one bit of 64 cells
  in a machine word, so the simulator does to the cells what the
  Connection Machine does to its data. (Set 2, optional)
- **Forth as a controller.** Words that drive hardware through ports, and
  an interpreter loop that reads numbered requests instead of text.
  (Sets 5, 6, 9)
- **Building from sources that disagree.** A thesis, a patent for an
  earlier design, and manuals for a later machine. Deciding what to
  trust, and writing down where each rule came from.

Not new, only in new clothes:

- Gates, flip-flops, registers, and a datapath steered by a control word.
- Micro-code as a table of steps (SAP-3), here written as Forth words.
- Threaded code, defining words, an assembler in Forth.
- A reader, an evaluator, closures and a garbage collector. Set 10 is the
  Lisp machine's software again, in Forth this time and with a host
  protocol at the end of it. It is there to complete the picture, not
  because it teaches the most.

## A separate project, if wanted

No Symbolics processor is close in size to the SAP3. The 3600's processor
was five boards of ordinary logic chips with 36-bit tagged words; its
single-chip successor, the Ivory, has over a hundred thousand transistors.
The earliest Symbolics machine, the LM-2, was MIT's CADR in a new cabinet.

The small one is not from Symbolics: the SCHEME-79 chip (Sussman, Holloway,
Steele and Bell, MIT AI Memo 559, 1980), a single-chip processor that
interprets Scheme directly, with typed pointers and its own storage
allocation. It would be a processor to build for its own sake, and could
later take the front end's place here.

## Not settled

- Memory is nearly used up on both SAP3s. Of the 1,700 free dictionary
  cells, the sequencer with every macro-instruction of sets 9 to 12 uses
  1,560 and the Lisp host 1,420. Anything more needs either a leaner
  solution or more room.
- Speed. One J sentence takes about 65 million host ticks, some 40
  seconds of simulation; path length in Scheme takes 120 million. Usable
  for a test, slow for play.
- The real sequencer was a micro-coded controller built for the job, not
  a general computer running an interpreter. A SAP3 in that seat is
  slower in proportion; exercise 10 of set 6 measures by how much.
- The CMIS and Paris reference manuals describe the layers of sets 4 to 6
  on the real CM-2. Their server refused connections; they are unread.
- How a cell and its router shake hands (set 7, exercise 7) is described
  in the patent only for an earlier design with 32 cells per chip.
- The daisy-chain flag, which joins the 16 cells of a chip into one 16-bit
  cell, is left out.
- Parity, error correction and defective cells are left out.
- How a petit cycle sits inside the stream of nano-instructions. The
  CM-2 summary describes each cell step followed by a route step; set 7
  gives the router its own clock until its last exercise.
- Left out, each a possible later set: the fast input and output channel
  [T 1.5], the data structures of chapter 5 (sets, trees, butterflies,
  sorting), parallel storage allocation (chapter 6) and virtual cells
  [T 6.9].
- Tooling that does not exist: running two SAP3s in one test, and a way
  to watch the machine (lights per chip, messages moving through the
  cube). The second matters from set 7 on.

## Sources

- W. D. Hillis, *The Connection Machine*, MIT, 1985.
  https://worrydream.com/refs/Hillis_1985_-_The_Connection_Machine.pdf
- W. D. Hillis, US patent 4,598,400, *Method and apparatus for routing
  message packets*. https://patents.google.com/patent/US4598400A/en
- Thinking Machines, *Connection Machine Model CM-2 Technical Summary*.
  https://people.csail.mit.edu/bradley/cm5docs/nov06/ConnectionMachineModelCM-2TechnicalSummary.pdf
- B. Kahle and W. D. Hillis, *The Connection Machine Model CM-1
  Architecture*, 1989. https://archive.org/details/06Kahle001169
- *Resurrecting Extinct Computers: The Connection Machine*, Oxford
  third-year project.
  https://www.cs.ox.ac.uk/teaching/courses/projects/sample/3rdYear/Resurrecting%20Extinct%20Computers%20-%20The%20Connection%20Machine.pdf
- W. D. Hillis, *Richard Feynman and the Connection Machine*.
  https://longnow.org/essays/richard-feynman-and-connection-machine/
