package main

import "fmt"

// Exercises 44 onward: the road to a Forth that compiles its own kernel.
//
//	A  words as data          AND OR XOR INVERT, EXECUTE, ', [COMPILE], STATE,
//	                          [ ] LITERAL, LATEST DP, ALLOT, >CFA, RECURSE
//	B  defining words         CREATE, DOES>, DEFER
//	C  the outer loop moves   WORD FIND NUMBER, POSTPONE, INTERPRET, QUIT
//	D  an assembler in Forth  one defining word per instruction shape, CODE
//	E  self-compilation       a target image, headers, labels, the kernel
//
// They are appended to the table in exercises.go.
func init() { exercises = append(exercises, selfExercises...) }

// stackCheck builds a Check from a function of the final data stack.
func stackCheck(f func(s *Scenario, m *bootedMachine, stack []uint16) error) func(*Scenario, *bootedMachine) error {
	return func(s *Scenario, m *bootedMachine) error {
		stack, _, _, err := runCaseStack(s, m)
		if err != nil {
			return err
		}
		return f(s, m, stack)
	}
}

// wordAndFlag checks a ( xt flag ) pair as FIND leaves it.
func wordAndFlag(name string, immediate bool) func(*Scenario, *bootedMachine) error {
	return stackCheck(func(s *Scenario, m *bootedMachine, stack []uint16) error {
		if len(stack) != 2 {
			return fmt.Errorf("stack %v, want a code address and a flag", stack)
		}
		cfa, err := codeOf(s, m, name)
		if err != nil {
			return err
		}
		if stack[0] != cfa {
			return fmt.Errorf("the address is %03X, want %03X, the code of %s", stack[0], cfa, name)
		}
		if (stack[1] != 0) != immediate {
			return fmt.Errorf("the immediate flag is %d for %s", stack[1], name)
		}
		return nil
	})
}

var selfExercises = []exercise{
	// ------------------------------------------------------------ stage A
	{
		Key:   "BITS",
		Title: "AND  OR  XOR  INVERT",
		Words: []string{"AND", "OR", "XOR", "INVERT"},
		Goal:  "Work on the bits of a cell: combine flags, and cut fields out of a word.",
		Explain: `So far every word treats a cell as a number. These four treat it as
sixteen separate bits.

They do two jobs. On flags they are logic: your = and < answer 0 or
65535, all bits clear or all bits set, and that is exactly so that AND,
OR, XOR and INVERT of flags give a flag again. On other cells they are
masks: the LEN cell of a header carries the length in its low bits and
two flags on top, and 16383 AND cuts the length out.

That second use is what the next exercises need, when Forth code starts
reading dictionary headers.`,
		Hints: `Four primitives in assembly.
ANM, ORM and XNM take their second operand from the cell that follows
the instruction. Pop one operand, store it into that cell with STA, pop
the other and let the instruction run into it. WORD does the same with
ORM and W_TEMP.
The three two-operand words differ in one instruction only.
INVERT is CMA between a pop and a push.`,
		Diagram: `   12 10 AND     1100        12 10 OR     1100        12 10 XOR     1100
                 1010                     1010                      1010
                 ----                     ----                      ----
                 1000 = 8                 1110 = 14                 0110 = 6

   0 INVERT      0000000000000000  ->  1111111111111111 = 65535`,
		Cases: []exerciseCase{
			{Input: "12 10 AND", WantStack: []uint16{8}},
			{Input: "12 10 OR", WantStack: []uint16{14}},
			{Input: "12 10 XOR 5 5 XOR 65535 255 XOR", WantStack: []uint16{6, 0, 65280}},
			{Input: "0 INVERT 65535 INVERT", WantStack: []uint16{65535, 0}},
			{Input: "5 0 = 3 3 = AND 5 0 = 3 3 = OR", WantStack: []uint16{0, 65535}},
			{Input: "32773 16383 AND", WantStack: []uint16{5}},
			{Input: "1 2 3 AND 4 8 OR", WantStack: []uint16{1, 2, 12}},
		},
	},
	{
		Key:   "EXECUTE",
		Title: "EXECUTE  ( xt -- )",
		Words: []string{"EXECUTE"},
		Goal:  "Run the word whose address is on the stack: words become values.",
		Explain: `['] puts the address of a word's code into a definition as a number.
Forth calls such a number an execution token, xt for short. Until now
all you could do with one was comma it.

EXECUTE takes an xt from the stack and runs that word. NEXT does the
same thing with the cell IP points at. EXECUTE does it with the top of
the stack.

That makes a word something a program can hold: keep it in a variable,
pass it to another word, pick it from a table. Everything in the next
stages rests on it, from deferred words to the outer interpreter
written in Forth.`,
		Hints: `The word has to be entered exactly as NEXT enters it: X0 holds its
address, because DOCOL reads X0, and its BRB has to land in NEXT.
JSN 0 followed by BRB would work for simple words, but it spends one
more level of the hardware stack, and : under EXECUTE would be four
calls deep. So jump, do not call. The machine has no jump through a
register without a push, but it can make one: OR the address into the
opcode of JMP, which is 0x6000, and store the result in the very next
cell. The program writes its own next instruction.
In order: pop the xt, XCH 0, load the xt again (it is still in the
cell X8 points at), ORM 0x6000, STA into a cell that directly follows.`,
		Diagram: `   : T ['] + EXECUTE ;      3 4 T

   stack [ 3 4 xt ]                 xt = address of the code of +
   EXECUTE:   pop xt, X0 = xt
              store  JMP xt  in the cell that comes next
              [ JMP xt ]  ->  + runs; its BRB returns to NEXT       stack [ 7 ]`,
		Cases: []exerciseCase{
			{Input: ": T ['] + EXECUTE ; 3 4 T", WantStack: []uint16{7}},
			{Input: ": T ['] DOUBLE EXECUTE ; 5 T", WantStack: []uint16{10}},
			{Input: ": T ['] DUP EXECUTE ['] * EXECUTE ; 6 T", WantStack: []uint16{36}},
			{Input: ": APPLY EXECUTE ; : T 3 ['] DOUBLE APPLY 1 + ; T", WantStack: []uint16{7}, Check: returnStackEmpty},
			{Input: ": T ['] : EXECUTE ; T FOO 5 ; FOO", WantStack: []uint16{5}},
		},
	},
	{
		Key:   "TICK",
		Title: "'  ( \"name\" -- xt )",
		Words: []string{"'"},
		Goal:  "Get the xt of a word at the keyboard, not only inside a definition.",
		Explain: `' (tick) reads the next token, looks it up and pushes its xt.

    3 4 ' + EXECUTE

It is ['] without the compiling. The difference is when the name is
read. ['] is immediate: it reads the name while the definition is being
compiled. ' is an ordinary word: it reads the name when it runs.

So inside a definition ' is simply compiled, and reads its name later,
from whatever input follows the word that contains it. That is what a
parsing word like "IS" will be built on.`,
		Hints: `It is the first half of your ['] code: WORD, FIND, a miss goes to
I_ERROR, push the address. No commas.
Your ['] can become a call to this code followed by its two commas, if
you like. The hardware stack is deep enough: NEXT, ['], ', WORD.`,
		Diagram: `   ' DUP              reads DUP now          stack [ xt of DUP ]

   : T ' EXECUTE ;    nothing is read yet
   7 T DUP            T runs: ' reads DUP    stack [ 7 7 ]`,
		Cases: []exerciseCase{
			{Input: "3 4 ' + EXECUTE", WantStack: []uint16{7}},
			{Input: "5 ' DOUBLE EXECUTE", WantStack: []uint16{10}},
			{Input: "' DUP", Check: func(s *Scenario, m *bootedMachine) error {
				cfa, err := codeOf(s, m, "DUP")
				if err != nil {
					return err
				}
				return topIs(s, m, cfa, "the code address of DUP")
			}},
			{Input: ": T ' EXECUTE ; 7 T DUP", WantStack: []uint16{7, 7}},
			{Input: "' NOSUCH", WantStack: []uint16{}, WantErr: 1},
			{Input: "1 '", WantStack: []uint16{}, WantErr: 1},
		},
	},
	{
		Key:     "BRACKET_COMPILE",
		Title:   "[COMPILE]  compile an immediate word",
		Prelude: []string{"[COMPILE]"},
		Goal:    "Call an immediate word from another definition: the way through the wall of exercises 35 and 42.",
		Explain: `WHILE could not reuse IF, and ." could not reuse S", for the same
reason: an immediate word runs the moment the compiler meets it.

[COMPILE] X compiles X into the definition even though X is immediate.

    : MY-IF [COMPILE] IF ; IMMEDIATE

It needs nothing new. It is immediate itself, so it runs at compile
time. There it ticks the next name and commas the xt. Two words.

Modern Forth has POSTPONE, which does this for immediate words and
does "['] X ," for ordinary ones, so that one word covers both. With
[COMPILE] for the first case and ['] X , for the second you have the
same power, and you can see which is which. POSTPONE needs to ask
whether a word is immediate. You build it once FIND is a word.`,
		Hints: `One line in the prelude, IMMEDIATE.
Afterwards two earlier definitions can shrink, if you want to see it
work. The tests for them stay as they are:
    WHILE is  [COMPILE] IF  and a SWAP
    ."    is  [COMPILE] S"  and the comma of TYPE`,
		Diagram: `   : MY-IF [COMPILE] IF ; IMMEDIATE
           |
           runs now: reads IF, commas its xt

   thread of MY-IF:  [ JMP DOCOL ][ IF ][ EXIT ]
   MY-IF is immediate, so later it runs at compile time and so does the IF inside.`,
		Cases: []exerciseCase{
			{Input: ": MY-IF [COMPILE] IF ; IMMEDIATE : T MY-IF 10 THEN 20 ; 1 T 0 T", WantStack: []uint16{10, 20, 20}},
			{Input: ": ENDIF [COMPILE] THEN ; IMMEDIATE : T IF 1 ENDIF 2 ; 0 T", WantStack: []uint16{2}},
			{Input: ": MY-IF [COMPILE] IF ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectThread(s, m, "MY-IF", "IF", "EXIT")
			}},
			{Input: ": T [COMPILE] NOSUCH ;", WantStack: []uint16{}, WantErr: 1},
		},
	},
	{
		Key:    "STATE",
		Title:  "STATE  ( -- addr ), and DOVAR",
		Words:  []string{"STATE"},
		Labels: []string{"DOVAR"},
		Goal:   "Let Forth read and write a cell the kernel uses: a variable, built by hand.",
		Explain: `The kernel keeps its compile flag in a cell labelled STATE. Only
assembly can reach it. In Forth a variable is a word that pushes the
address of its cell, and @ and ! do the rest. So the way to share the
cell is to give it a dictionary header.

You crafted FIVE by hand before : existed. This is the same move for
variables: one hand-made example, before Forth can make its own.

The header needs a code field. JMP DOCOL would treat what follows as a
thread. The new one is JMP DOVAR, where DOVAR is a small routine, a
sibling of DOCOL: it pushes the address of the word's data and returns
to NEXT. It can find the data because NEXT leaves the address of the
code field in X0.

Every word of this kind also carries one spare cell between the code
field and the data. It holds 0 for now. Exercise 55 gives it a job.`,
		Hints: `DOVAR: the data is two cells after the code field. INX 0 twice, XCH 0,
push, BRB. It can live anywhere, since code fields reach it with JMP.
The word: a header for the name STATE, then JMP {DOVAR}, then 0x0, then
the cell. Move the label STATE and its cell out of your variables block
to here. Every LDA {STATE} and STA {STATE} in the kernel keeps working,
because they follow the label.
The header's own label needs another name than STATE.`,
		Diagram: `   [ LINK ][ 5 ][ ST ][ AT ][ E  ][ JMP DOVAR ][ 0 ][ 0 ]
                                    ^             ^    ^
                           the code field     spare    the cell: the label STATE goes here

   DOVAR:  X0 = address of the code field.  Push X0 + 2.`,
		Cases: []exerciseCase{
			{Input: "STATE @", WantStack: []uint16{0}},
			{Input: "STATE", Check: func(s *Scenario, m *bootedMachine) error {
				return topIs(s, m, s.Labels["STATE"], "the address of the label STATE")
			}},
			{Input: ": T STATE @ ; IMMEDIATE : U T ;", WantStack: []uint16{1}},
			{Input: ": SQ DUP * ; 5 SQ STATE @", WantStack: []uint16{25, 0}},
			{Input: "7 STATE STATE =", WantStack: []uint16{7, 65535}},
		},
	},
	{
		Key:     "BRACKETS",
		Title:   "[  ]  LITERAL",
		Prelude: []string{"[", "]", "LITERAL"},
		Goal:    "Stop compiling in the middle of a definition, calculate, and put the result into the definition.",
		Explain: `[ switches to interpreting, ] switches back to compiling. Between
them the outer loop executes words as if no definition were open.

    : SECONDS [ 60 60 * ] LITERAL * ;

The multiplication happens once, while SECONDS is compiled. LITERAL
then takes the 3600 from the stack and compiles it as a number. The
finished word contains LIT 3600 and a *.

So there are two programs in that one line: one that runs now, between
the brackets, and one that is being written. The data stack carries
values from the first into the second.

Now that STATE is a variable, all three words are Forth.`,
		Hints: `Three lines in the prelude.
[ has to be immediate, or it would be compiled instead of run.
] must not be: it is met while interpreting.
LITERAL is what your outer loop does with a number in compile state,
as a word of its own: the address of LIT, comma, the value, comma. It
is immediate, since it is used inside definitions.`,
		Diagram: `   : T [ 3 4 * ] LITERAL ;

   compile  [   interpret          ]   compile
            STATE = 0              STATE = 1
              3 4 *  ->  stack [ 12 ]
                                   LITERAL takes the 12

   thread of T:  [ JMP DOCOL ][ LIT ][ 12 ][ EXIT ]`,
		Cases: []exerciseCase{
			{Input: ": T [ 3 4 * ] LITERAL ; T", WantStack: []uint16{12}},
			{Input: ": T [ 3 4 * ] LITERAL ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectThread(s, m, "T", "LIT", 12, "EXIT")
			}},
			{Input: ": SECONDS [ 60 60 * ] LITERAL * ; 2 SECONDS", WantStack: []uint16{7200}},
			{Input: ": T 1 [ 2 ] 3 ; T", WantStack: []uint16{2, 1, 3}},
			{Input: ": T [ ] 5 ; T", WantStack: []uint16{5}},
		},
	},
	{
		Key:   "LATEST_DP",
		Title: "LATEST and DP as variables",
		Words: []string{"LATEST", "DP"},
		Goal:  "Give Forth the two cells that define the dictionary: where it ends and which word is newest.",
		Explain: `Two more kernel cells get a header, the way STATE did.

DP is the dictionary pointer. HERE gives its value, but could not
change it. With the variable, Forth can move the end of the dictionary
without storing anything, which is how space for arrays and buffers is
set aside.

LATEST is the cell your kernel labels HEAD: the address of the newest
header. With it Forth can find the word that is being defined, read
its header, and change it.

Both are plain variables. The kernel goes on using them through their
labels, and Forth uses them through their names.`,
		Hints: `Two hand-made words exactly like STATE: header, JMP {DOVAR}, 0x0, then
the cell with its label. The labels HEAD and DP move here together with
their start values, 0x{...} of your newest word and of DICT_END.
The Forth name of HEAD's word is LATEST. That is the traditional name.
You may rename the label HEAD to LATEST as well. The tools accept both.`,
		Diagram: `   [ header LATEST ][ JMP DOVAR ][ 0 ][ newest header ]      <- label HEAD
   [ header DP     ][ JMP DOVAR ][ 0 ][ first free cell ]    <- label DP

   HERE        is   DP @
   reserve 3   is   DP @ 3 + DP !`,
		Cases: []exerciseCase{
			{Input: "HERE DP @ =", WantStack: []uint16{65535}},
			{Input: "DP", Check: func(s *Scenario, m *bootedMachine) error {
				return topIs(s, m, s.Labels["DP"], "the address of the label DP")
			}},
			{Input: "LATEST", Check: func(s *Scenario, m *bootedMachine) error {
				return topIs(s, m, s.Labels[s.Forth.HeadLabel], "the address of the label "+s.Forth.HeadLabel)
			}},
			{Input: ": T ; LATEST @", Check: func(s *Scenario, m *bootedMachine) error {
				e, err := headerOf(s, m, "T")
				if err != nil {
					return err
				}
				return topIs(s, m, e.Addr, "the header of T")
			}},
			{Input: "HERE DP @ 3 + DP ! HERE SWAP -", WantStack: []uint16{3}},
			{Input: ": SQ DUP * ; 5 SQ", WantStack: []uint16{25}},
		},
	},
	{
		Key:     "ALLOT",
		Title:   "ALLOT  ( n -- )",
		Prelude: []string{"ALLOT"},
		Goal:    "Reserve a run of cells in the dictionary.",
		Explain: `HERE 0 , reserves one cell and fills it. ALLOT reserves n cells and
fills nothing: it adds n to the dictionary pointer.

It is the word behind every buffer and array. The cells belong to
whatever was defined just before, simply because they come next.`,
		Hints: `One line in the prelude, now that DP is a variable.`,
		Diagram: `   HERE  5 ALLOT  HERE

   [ ............ ][ ? ][ ? ][ ? ][ ? ][ ? ][ free ...
                    ^                        ^
                    first HERE               second HERE, 5 further`,
		Cases: []exerciseCase{
			{Input: "HERE 5 ALLOT HERE SWAP -", WantStack: []uint16{5}},
			{Input: "HERE 0 ALLOT HERE =", WantStack: []uint16{65535}},
			{Input: "HERE 4 ALLOT 7 OVER 3 + ! 3 + @", WantStack: []uint16{7}},
			{Input: "HERE 2 ALLOT 9 , HERE SWAP -", WantStack: []uint16{3}},
		},
	},
	{
		Key:     "TO_CFA",
		Title:   ">CFA  ( header -- xt )",
		Prelude: []string{">CFA"},
		Goal:    "Walk from a header to the code it names: Forth code reading the dictionary's own structure.",
		Explain: `LATEST @ is the address of a header. The word's code starts after
the header, and the header's size depends on the name.

    [ LINK ][ LEN ][ name ... ][ code

The name takes one cell for every two characters, rounded up. LEN
holds the length, but not only that: bit 15 is the immediate flag and
bit 14 hides a word while it is being defined. Both have to be masked
off before the length can be used.

FIND does this arithmetic in assembly every time it matches a name.
>CFA is the same knowledge written down in Forth.`,
		Hints: `One line in the prelude.
The mask for the low 14 bits is 16383.
Halving: 2 /MOD leaves the remainder under the quotient.
A stack comment on this one pays off.`,
		Diagram: `   header of ABC:

   [ LINK ][ 3 ][ AB ][ C  ][ code ...
     h      h+1   h+2  h+3    h+4

   name cells = ( 3 + 1 ) / 2 = 2        xt = h + 2 + 2`,
		Cases: []exerciseCase{
			{Input: ": T ; LATEST @ >CFA ' T =", WantStack: []uint16{65535}},
			{Input: ": AB ; LATEST @ >CFA ' AB =", WantStack: []uint16{65535}},
			{Input: ": ABC ; IMMEDIATE LATEST @ >CFA ' ABC =", WantStack: []uint16{65535}},
			{Input: ": ABCDEFG ; LATEST @ >CFA ' ABCDEFG =", WantStack: []uint16{65535}},
			{Input: ": T [ LATEST @ >CFA ] LITERAL ; T ' T =", WantStack: []uint16{65535}},
		},
	},
	{
		Key:     "RECURSE",
		Title:   "RECURSE",
		Prelude: []string{"RECURSE"},
		Goal:    "Let a word call itself, although its own name is hidden while it is being defined.",
		Explain: `Since exercise 22 a word cannot be found until its ; has run. That
protects redefinitions, and it also means a definition cannot call
itself by name.

RECURSE compiles a call to the word that is being defined. It does not
need the name. The word under construction is the newest header, so
LATEST leads to it, hidden or not.

It is the first word here that needed LATEST and >CFA together.`,
		Hints: `One line in the prelude, IMMEDIATE.
Each call uses one cell of the return stack, and there are 256.`,
		Diagram: `   : FACT DUP 2 < IF DROP 1 ELSE DUP 1 - RECURSE * THEN ;
                                               |
                         compiles the xt of FACT itself, found through LATEST

   3 FACT  ->  3 * ( 2 FACT )  ->  3 * 2 * ( 1 FACT )  ->  3 * 2 * 1`,
		Cases: []exerciseCase{
			{Input: ": FACT DUP 2 < IF DROP 1 ELSE DUP 1 - RECURSE * THEN ; 5 FACT", WantStack: []uint16{120}, Check: returnStackEmpty},
			{Input: ": FACT DUP 2 < IF DROP 1 ELSE DUP 1 - RECURSE * THEN ; 1 FACT 0 FACT", WantStack: []uint16{1, 1}},
			{Input: ": SUMTO DUP IF DUP 1 - RECURSE + THEN ; 10 SUMTO", WantStack: []uint16{55}},
			{Input: ": DOWN DUP . DUP IF 1 - RECURSE ELSE DROP THEN ; 3 DOWN", WantStack: []uint16{}, WantOut: "3 2 1 0 "},
		},
	},
	// ------------------------------------------------------------ stage B
	{
		Key:     "CREATE2",
		Title:   "CREATE, the standard one",
		Prelude: []string{"HEADER", "CREATE"},
		Goal:    "Make words that own data: STATE's shape, produced at run time.",
		Explain: `In standard Forth, CREATE X makes a word X that pushes the address
of whatever is laid down after it.

    CREATE PRIMES 2 , 3 , 5 , 7 ,
    PRIMES 2 + @                      gives 5

Your kernel's CREATE makes a header and stops. That was the right tool
for : and for CONSTANT, which add a thread. The standard one adds the
code field of a variable and the spare cell: what you wrote by hand
for STATE.

Both are needed, so the old one gets a new name first:

    : HEADER CREATE ;

Then CREATE is defined again, in terms of itself:

    : CREATE CREATE ... ;

Inside that definition the name still means the old word. The new one
is hidden until its ; runs. This is how Forth extends a word: define it
again, on top of the previous version.

Nothing that was compiled earlier changes. CONSTANT holds the address
of the old CREATE, not its name, and goes on building colon words.`,
		Hints: `Two lines in the prelude, after CONSTANT and VARIABLE.
The new CREATE: the old one, then comma the code field, then comma a 0
for the spare cell.
Forth cannot assemble JMP DOVAR, but one word already starts with that
cell, and @ can fetch it. You did the same for JMP DOCOL in CONSTANT.
If you redefine VARIABLE afterwards as CREATE and a comma, its cell
moves behind the header. The tests do not mind either way.
Another way to the same place: rename the kernel's word to HEADER in
the assembly, by changing the three name cells of its header. Then
CONSTANT has to say HEADER, and CREATE is an ordinary new definition
built on HEADER. The tests accept that as well.`,
		Diagram: `   CREATE P 1 , 2 , 3 ,

   [ LINK ][ 1 ][ P  ][ JMP DOVAR ][ 0 ][ 1 ][ 2 ][ 3 ]
                                          ^
                       P pushes this address:   P 2 + @   gives 3`,
		Cases: []exerciseCase{
			{Input: "CREATE X 5 , X @", WantStack: []uint16{5}},
			{Input: "CREATE P 1 , 2 , 3 , P 2 + @", WantStack: []uint16{3}},
			{Input: "CREATE A A HERE =", WantStack: []uint16{65535}},
			{Input: "CREATE BUF 4 ALLOT 7 BUF 3 + ! BUF 3 + @", WantStack: []uint16{7}},
			{Input: ": MAKE CREATE 9 , ; MAKE Q Q @", WantStack: []uint16{9}},
			{Input: "HEADER FOO HERE ' FOO =", WantStack: []uint16{65535}},
			{Input: "7 CONSTANT SEVEN SEVEN", WantStack: []uint16{7}},
		},
	},
	{
		Key:     "DOES",
		Title:   "DOES>",
		Prelude: []string{"DOES>"},
		Goal:    "Define a kind of word: what its instances hold, and what they do.",
		Explain: `: KONST CREATE , DOES> @ ;

This defines KONST, a word that makes words. The part before DOES>
runs when KONST runs: it builds a child and lays down its data. The
part after DOES> runs each time a child runs, with the address of that
child's data on the stack.

    7 KONST SEVEN        builds SEVEN, holding 7
    SEVEN                pushes the address of the 7, then runs  @

KONST is not a function and not a macro. It is a new kind of word,
with its own compile-time and run-time behaviour, written in one line.
Most idiomatic Forth is built this way.

The mechanism is the spare cell. In a child of KONST it holds the
address of the thread after DOES>. DOVAR pushes the data address as
before, then looks at the spare cell. Zero: return to NEXT. Otherwise
do what DOCOL does with that address: save IP on the return stack and
continue there.

Who fills the cell? When KONST runs, it reaches a word that DOES>
compiled into it. Call it (DOES>). It has two things to do: store the
address of the code that follows it into the newest word's spare cell,
and stop KONST right there, since the rest belongs to the children.

Both come from one value. The return address of (DOES>) is the address
of the next cell in KONST. Take it off the return stack with R> and
store it: that is the first job. And because it is gone, the EXIT of
(DOES>) returns to whoever called KONST: that is the second.`,
		Hints: `Assembly first. DOVAR grows: after INX 0 read the spare cell with
LDN 0 and keep it in X0 while you push the data address (XCH 0 swaps
the two). Then XCH 0 again and JAZ to the BRB. Otherwise XCH 9, push
the old IP on the return stack as DOCOL does, and BRB.
Then two lines in the prelude:
    (DOES>)   R> , then the spare cell of the newest word, then !
              The spare cell is one past  LATEST @ >CFA
    DOES>     immediate; compiles (DOES>) with ['] and ,
Everything after DOES> in the defining word is compiled as usual, and
its ; supplies the EXIT that ends a child's run.`,
		Diagram: `   : KONST CREATE , DOES> @ ;              7 KONST SEVEN

   KONST:   [ CREATE ][ , ][ (DOES>) ][ @ ][ EXIT ]
                                        ^
   SEVEN:   [ JMP DOVAR ][ ---+--- ][ 7 ]     the spare cell points into KONST
                              +---------^

   SEVEN runs:  DOVAR pushes the address of the 7, then runs  @ EXIT  as a thread.`,
		Cases: []exerciseCase{
			{Input: ": KONST CREATE , DOES> @ ; 7 KONST SEVEN SEVEN SEVEN +", WantStack: []uint16{14}},
			{Input: ": KONST CREATE , DOES> @ ; 1 KONST ONE 2 KONST TWO ONE TWO", WantStack: []uint16{1, 2}},
			{Input: ": ARRAY CREATE ALLOT DOES> + ; 5 ARRAY A 9 2 A ! 2 A @ 1 A 0 A -", WantStack: []uint16{9, 1}},
			{Input: ": ADDER CREATE , DOES> @ + ; 3 ADDER +3 10 +3", WantStack: []uint16{13}},
			{Input: ": KONST CREATE , DOES> @ ; 7 KONST SEVEN : T SEVEN 1 + ; T", WantStack: []uint16{8}, Check: returnStackEmpty},
			{Input: "CREATE X 5 , X @ STATE @", WantStack: []uint16{5, 0}},
		},
	},
	{
		Key:     "DEFER",
		Title:   "DEFER and IS: a word that can change its mind",
		Prelude: []string{">BODY", "DEFER", "IS"},
		Goal:    "Late binding on request: change what a word does after other words were compiled against it.",
		Explain: `A compiled definition holds addresses, so it is frozen. Redefine a
word and everything compiled earlier keeps calling the old one.

Sometimes you want the opposite: one name whose behaviour can be
swapped, and every caller follows.

    DEFER GO
    ' DOUBLE IS GO       GO now does what DOUBLE does
    ' SQ IS GO           and now what SQ does

A deferred word is a CREATE DOES> child that holds one xt and executes
it. IS stores a new xt into it.

It is the first use of everything in this stage at once: a defining
word, a child with data, EXECUTE, and tick. It is also about to be
useful. The assembler of the next stage sends its output through a
deferred word, so that the same assembler can fill the dictionary of
this machine or the image of another.`,
		Hints: `Three lines in the prelude.
>BODY ( xt -- addr ) steps from a code field over the spare cell to
the data: add 2.
DEFER: CREATE, room for one xt, DOES>, fetch it, EXECUTE.
IS ( xt "name" -- ): tick the name, >BODY, store.
IS reads its name when it runs. At the keyboard that is what you want.
Inside a definition use  ['] name >BODY !  instead.`,
		Diagram: `   DEFER GO      ' DOUBLE IS GO

   GO:   [ JMP DOVAR ][ --> @ EXECUTE EXIT ][ xt of DOUBLE ]
                                               ^
                              IS stores here; every caller of GO follows`,
		Cases: []exerciseCase{
			{Input: "DEFER GO ' DOUBLE IS GO 4 GO", WantStack: []uint16{8}},
			{Input: "DEFER GO ' DOUBLE IS GO : T 3 GO ; : SQ DUP * ; ' SQ IS GO T", WantStack: []uint16{9}},
			{Input: "DEFER OP ' + IS OP 3 4 OP ' * IS OP 3 4 OP", WantStack: []uint16{7, 12}},
			{Input: "CREATE X 5 , ' X >BODY @", WantStack: []uint16{5}},
			{Input: "DEFER GO : SET ['] DOUBLE ['] GO >BODY ! ; SET 21 GO", WantStack: []uint16{42}},
		},
	},
	// ------------------------------------------------------------ stage C
	{
		Key:   "KERNEL_WORDS",
		Title: "WORD  FIND  NUMBER  BYE  ERROR",
		Words: []string{"WORD", "FIND", "NUMBER", "BYE", "ERROR"},
		Goal:  "Offer the outer loop's own routines as words, so that an outer loop can be written in Forth.",
		Explain: `Your outer loop is assembly, but all it does is call three routines
and act on what they say. With those routines in the dictionary, the
loop itself can become a Forth definition. That is the next exercise.

    WORD    ( -- addr )          read the next token into the word buffer
                                 and push the buffer's address. The length
                                 is in its first cell: 0 means the input
                                 has ended.
    FIND    ( addr -- xt flag )  look up the token at addr. xt is 0 for a
                                 miss. flag is non-zero for an immediate
                                 word.
    NUMBER  ( addr -- n flag )   read the token at addr as a number. flag
                                 is non-zero if it was one.
    BYE     ( -- )               end the session: go to I_DONE.
    ERROR   ( -- )               reject the current token: go to I_ERROR.

A token is what WORD leaves: a length cell, then the name packed two
characters to a cell. FIND and NUMBER take the address of one, so
WORD FIND looks up the next word of the input. They work on any token,
not only the one in the word buffer.

Standard Forth has the same shape: WORD returns the address of a
counted string and FIND consumes one. Its FIND reports a miss by
handing the address back with a 0, and its flag is 1 or -1. Here a miss
is an xt of 0, which is easier to test.`,
		Hints: `Five small primitives. The first three call the routine with JMS and
push its results: the cell WB_INIT holds the buffer's address, and
CFAOUT, IMMOUT, NUMVAL and NUMOK hold the rest.
Your FIND and NUMBER routines find their input through WB_INIT. To
make them work on the address from the stack, they need to get it some
other way. Two ways: store the address in WB_INIT for the length of the
call and put the buffer's address back afterwards, or give each routine
a second entry point behind its first LDX, for a caller that has set
the register itself. FIND loads the address twice.
BYE and ERROR are a single JMP each.
The header labels need names of their own, since WORD, FIND and NUMBER
are taken by the routines.
At the keyboard these words are awkward, because the assembly loop
uses the same buffer: by the time FIND runs, the loop has read the
token "FIND" into it. Inside one definition they work together, which
is how the cases below use them.`,
		Diagram: `   : T WORD FIND ;        T DUP
                             |
       T runs: WORD reads "DUP" into the buffer and pushes its address
               FIND looks up the token at that address

   the buffer:  [ 3 ][ DU ][ P  ]        stack [ xt of DUP, 0 ]`,
		Cases: []exerciseCase{
			{Input: ": T WORD @ ; T HELLO", WantStack: []uint16{5}},
			{Input: ": T WORD @ ; T", WantStack: []uint16{0}},
			{Input: ": T WORD 1 + @ ; T AB", WantStack: []uint16{0x4142}},
			{Input: ": T WORD FIND ; T DUP", Check: wordAndFlag("DUP", false)},
			{Input: ": T WORD FIND ; T IF", Check: wordAndFlag("IF", true)},
			{Input: ": T WORD FIND ; T NOSUCH", WantStack: []uint16{0, 0}},
			// a token built by hand, away from the word buffer: 3, "DU", "P"
			{Input: "HERE 3 , 17493 , 20480 , FIND", Check: wordAndFlag("DUP", false)},
			{Input: "HERE 3 , 17493 , 20480 , FIND DROP ' DUP = ' SWAP", Check: stackCheck(func(s *Scenario, m *bootedMachine, st []uint16) error {
				cfa, err := codeOf(s, m, "SWAP")
				if err != nil {
					return err
				}
				if len(st) != 2 || st[0] != 65535 || st[1] != cfa {
					return fmt.Errorf("stack %v, want a true flag and the code address of SWAP: after FIND on another address, the word buffer has to work as before", st)
				}
				return nil
			})},
			{Input: ": T WORD NUMBER ; T 123", Check: stackCheck(func(s *Scenario, m *bootedMachine, st []uint16) error {
				if len(st) != 2 || st[0] != 123 || st[1] == 0 {
					return fmt.Errorf("stack %v, want 123 and a true flag", st)
				}
				return nil
			})},
			{Input: ": T WORD NUMBER SWAP DROP ; T 12X", WantStack: []uint16{0}},
			// the token "42" built by hand: 2, "42"
			{Input: "HERE 2 , 13362 , NUMBER", Check: stackCheck(func(s *Scenario, m *bootedMachine, st []uint16) error {
				if len(st) != 2 || st[0] != 42 || st[1] == 0 {
					return fmt.Errorf("stack %v, want 42 and a true flag", st)
				}
				return nil
			})},
			{Input: "1 BYE 2", WantStack: []uint16{1}},
			{Input: "1 ERROR 2\n3", WantStack: []uint16{3}, WantErr: 1},
		},
	},
	{
		Key:     "POSTPONE",
		Title:   "POSTPONE  one word for both kinds",
		Prelude: []string{"POSTPONE"},
		Goal:    "Write the standard word that replaced [COMPILE] and ['] X , by asking FIND which kind of word it has.",
		Explain: `Inside a compiling word you have said the same thing in two ways:
"when I run, do what the compiler would have done with X".

    X is         the compiler would   so you wrote
    immediate    run X                [COMPILE] X
    ordinary     comma X              ['] X ,

You had to know which row X is in. FIND knows: its flag is the
immediate bit. POSTPONE X reads X, asks FIND, and picks the row.

    : WHILE  POSTPONE IF  SWAP ; IMMEDIATE
    : ."     POSTPONE S"  POSTPONE TYPE ; IMMEDIATE

S" is immediate and TYPE is not, and the second line does not show
it. A compiling word written this way reads like the code it lays down.

Row one is a comma, as in [COMPILE]. Row two is the new part. POSTPONE
runs while some word W is being compiled, and it has the xt of X in
its hand. It must add code to W so that W, when it runs later, commas
that xt. So POSTPONE lays down in W what ['] X , lays down:

    [ LIT ][ xt of X ][ , ]

Three moments once more, for an ordinary X:
  1. W is compiled   :  POSTPONE runs and lays down those three cells
  2. W runs          :  the three cells comma X into some word T
  3. T runs          :  X runs`,
		Hints: `One definition in the prelude, IMMEDIATE.
WORD FIND leaves ( xt flag ), as in the previous exercise.
An xt of 0 is a miss: ERROR rejects the token, and the abort tidies up.
OVER tests the xt without losing either value.
For row two, LITERAL already lays down LIT and a value. It is
immediate, so inside POSTPONE it needs [COMPILE] in front. The address
of the comma word is ['] , and it has to be laid down with a comma:
['] , ,
POSTPONE needs only kernel words, ELSE, [COMPILE] and LITERAL. If you
move those to the top of the prelude, the compiling words after them
can use POSTPONE. That is optional: the tests for those words do not
change.`,
		Diagram: `   : W  POSTPONE IF  POSTPONE +  ; IMMEDIATE
             |            |
             |            + is ordinary:  lay down "comma + later"
             IF is immediate:  lay down a call to IF

   thread of W:  [ JMP DOCOL ][ IF ][ LIT ][ xt of + ][ , ][ EXIT ]
                                |    \_________________/
                                |    commas + into the word being
                                |    compiled when W runs
                                runs when W runs`,
		Cases: []exerciseCase{
			{Input: ": MY-IF POSTPONE IF ; IMMEDIATE : T MY-IF 10 THEN 20 ; 1 T 0 T", WantStack: []uint16{10, 20, 20}},
			{Input: ": PLUS, POSTPONE + ; IMMEDIATE : T PLUS, ; 3 4 T", WantStack: []uint16{7}},
			{Input: ": PLUS, POSTPONE + ; IMMEDIATE : T 3 4 PLUS, ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectThread(s, m, "T", "LIT", 3, "LIT", 4, "+", "EXIT")
			}},
			{Input: ": PLUS, POSTPONE + ; : T 3 4 [ PLUS, ] ; T", WantStack: []uint16{7}},
			{Input: ": WHILE2 POSTPONE IF SWAP ; IMMEDIATE : DOWN BEGIN DUP WHILE2 DUP . 1 - REPEAT DROP ; 3 DOWN", WantStack: []uint16{}, WantOut: "3 2 1 "},
			{Input: `: SAY" POSTPONE S" POSTPONE TYPE ; IMMEDIATE : T SAY" HI" 1 ; T`, WantStack: []uint16{1}, WantOut: "HI"},
			{Input: ": MY-IF POSTPONE IF ;", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectThread(s, m, "MY-IF", "IF", "EXIT")
			}},
			{Input: ": T POSTPONE NOSUCH ;", WantStack: []uint16{}, WantErr: 1},
			{Input: ": T POSTPONE", WantStack: []uint16{}, WantErr: 1},
		},
	},
	{
		Key:     "INTERPRET",
		Title:   "INTERPRET: the outer loop in Forth",
		Prelude: []string{"INTERPRET"},
		Goal:    "Rewrite the heart of the system in the language it implements.",
		Explain: `The loop you built in assembly over exercises 1 and 21 is a table of
decisions:

    token found   STATE   immediate    action
    yes           0       any          EXECUTE it
    yes           1       yes          EXECUTE it
    yes           1       no           comma it
    no, a number  0                    leave it on the stack
    no, a number  1                    compile it as a literal
    no, neither                        ERROR
    input ended                        BYE

Every action in the right-hand column is now a word. So is every
question on the left. INTERPRET is that table as a colon definition,
looping for ever.

When it runs, your Forth is being read by a program written in Forth.
The assembly loop only gets things started: it reads the prelude, and
it runs the word INTERPRET like any other. From then on the tokens go
through your definition.`,
		Hints: `One definition in the prelude. It may span several lines.
The frame is BEGIN ... AGAIN, with BYE as the way out.
Write the stack next to each line. After FIND it is ( xt flag ), and
OVER tests the xt without losing either.
The token's address is needed up to three times: for the length, for
FIND, and for NUMBER after a miss. Keep a copy while you need one, and
drop it on every path where you do not, BYE included: the session ends
with whatever is on the stack.
[COMPILE] LITERAL reuses LITERAL for the number in compile state.
A word that INTERPRET executes runs on top of it: INTERPRET's own
return address stays on the return stack the whole time.
After an ERROR or an ABORT the assembly loop is back in charge. The
next exercise changes that.`,
		Diagram: `   INTERPRET 1 2 +
   |         |
   |         from here on, WORD is called by your definition
   the assembly loop reads this one token and executes it

   return stack while your loop runs:  [ back to the assembly loop ]`,
		Cases: []exerciseCase{
			{Input: "INTERPRET 1 2 +", WantStack: []uint16{3}, Check: returnStackInUse},
			{Input: "INTERPRET : SQ DUP * ; 5 SQ", WantStack: []uint16{25}, Check: returnStackInUse},
			{Input: "INTERPRET : T IF 1 ELSE 2 THEN ; 0 T 9 T", WantStack: []uint16{2, 1}, Check: returnStackInUse},
			{Input: `INTERPRET : T ." HI" ; T`, WantStack: []uint16{}, WantOut: "HI", Check: returnStackInUse},
			{Input: "INTERPRET 7 CONSTANT S S S +", WantStack: []uint16{14}, Check: returnStackInUse},
			{Input: "INTERPRET", WantStack: []uint16{}, Check: returnStackInUse},
			{Input: "INTERPRET 5 NOSUCH 6\n7", WantStack: []uint16{7}, WantErr: 1},
		},
	},
	{
		Key:     "QUIT",
		Title:   "QUIT, and a vector for the outer loop",
		Words:   []string{"'QUIT"},
		Prelude: []string{"QUIT"},
		Goal:    "Keep the Forth interpreter in charge after an error.",
		Explain: `ABORT ends in OUTER, and OUTER falls into the assembly loop. So the
first unknown word hands the session back to assembly.

Classic Forth solves this with a vector: one cell that holds the xt of
the interpreter to run. Restarting means "run whatever is in the
vector". Changing interpreters means storing one xt.

The cell is a variable called 'QUIT, pronounced tick-quit. The tick in
front of a name is an old convention for "the cell that holds the xt
of". While it is 0, OUTER goes on to the assembly loop as before.
Otherwise OUTER runs the xt.

QUIT installs your INTERPRET in the vector and restarts through ABORT.
After that, errors still clear the stacks and skip the line, and then
your loop takes the next token again.`,
		Hints: `Assembly: 'QUIT is one more hand-made variable, starting at 0.
In OUTER, after the two stack pointers are loaded: load the cell, JAZ
to I_LOOP, otherwise XCH 0 and JMP to I_EXECUTE. That routine already
runs the word in X0 and comes back to I_LOOP if it should ever return.
It is four instructions, and page B has room for them.
Prelude, one line: QUIT stores the xt of INTERPRET in 'QUIT and
ABORTs.
The name cells of 'QUIT are 0x2751, 0x5549 and 0x5400.`,
		Diagram: `   OUTER:  reset both stacks
           'QUIT is 0 ?   yes ->  the assembly loop
                          no  ->  execute that xt          <- your INTERPRET

   QUIT 1 FOO          error: ABORT -> OUTER -> the vector -> INTERPRET again
   2                   read by your loop`,
		Cases: []exerciseCase{
			{Input: "'QUIT @ 1 2 +", WantStack: []uint16{0, 3}, Check: returnStackEmpty},
			{Input: "QUIT 1 2 +", WantStack: []uint16{3}, Check: returnStackInUse},
			{Input: "QUIT 1 FOO\n2 BAR\n3", WantStack: []uint16{3}, WantErr: 2, Check: returnStackInUse},
			{Input: `QUIT : T 1 ABORT" NO" ; T 5`, WantStack: []uint16{5}, WantOut: "NO", Check: returnStackInUse},
			{Input: "QUIT : SQ DUP * ; 5 SQ 'QUIT @ ' INTERPRET =", WantStack: []uint16{25, 65535}},
		},
	},
	// ------------------------------------------------------------ stage D
	{
		Key:     "ASM_MRI",
		Title:   "an assembler in Forth: LDA, and its eight siblings",
		Prelude: []string{"LDA,", "ADD,", "SUB,", "STA,", "LDB,", "JMP,", "JAM,", "JAZ,", "JMS,"},
		Goal:    "Make each machine instruction a Forth word that lays down its own cell.",
		Explain: `A Forth assembler has no parser and no file format. Every mnemonic
is a word, and assembly source is Forth source. The operand comes
first, because that is how Forth passes arguments:

    291 LDA,         lays down the cell for  LDA 123  (291 is hex 123)

The comma in the name is a convention. It says: this word commas
something into the dictionary.

Nine instructions have the same shape: an opcode in the top four bits
and a 12-bit address below. Nine near-identical definitions would be
dull. One defining word makes all nine:

    0 MRI LDA,     1 MRI ADD,     2 MRI SUB,   ...

MRI stores what differs, the opcode. Its DOES> part holds what is the
same: add the operand, comma the cell. This is the job CREATE DOES>
was invented for.`,
		Hints: `One defining word and nine one-line uses of it, in the prelude. The
name MRI, memory reference instruction, is only a suggestion.
From here on the words are tools more than language. They may live in
a file of their own, forth/assembler.fs, which is read straight after
the prelude. A program that needs no assembler then has that memory
to itself.
The opcode has to be shifted up by 12 bits, which is times 4096. Your
* loops as many times as its top operand, so keep the small number on
top: 4096 SWAP *. Do it once, at defining time, and store the result.
The opcodes:
    LDA 0   ADD 1   SUB 2   STA 3   LDB 4
    JMP 6   JAM 7   JAZ 8   JMS 11
The cases compare with what the Go assembler makes of the same line.`,
		Diagram: `   : MRI   ... CREATE ,   DOES> @ + , ;
               |              |
               at "6 MRI JMP,":   make JMP, and store 6 * 4096 = 24576 in it
                              at "300 JMP,":   24576 + 300, comma

   300 JMP,   lays down   612C      6 = JMP, 12C = 300`,
		Cases: []exerciseCase{
			{Input: "HERE 100 LDA, 200 STA, 300 JMP, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "LDA 064", "STA 0C8", "JMP 12C")
			}},
			{Input: "HERE 1 ADD, 2 SUB, 3 LDB, 4 JAM, 5 JAZ, 6 JMS, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "ADD 001", "SUB 002", "LDB 003", "JAM 004", "JAZ 005", "JMS 006")
			}},
			{Input: "HERE 0 LDA, 4095 JMS, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "LDA 000", "JMS FFF")
			}},
			{Input: "7 100 LDA,", WantStack: []uint16{7}},
		},
	},
	{
		Key:   "ASM_PLAIN",
		Title: "the assembler: instructions without an operand",
		Prelude: []string{"NOP,", "CLA,", "CMA,", "CMB,", "IOR,", "AND,", "NOR,", "NAN,", "XOR,", "BRB,", "HLT,",
			"SHL,", "SHR,", "RAL,", "RAR,", "LDM,", "ADM,", "SBM,", "STM,", "ORM,", "ANM,", "XNM,"},
		Goal: "A second instruction shape, and a second defining word.",
		Explain: `Twenty-two instructions take no operand at all. Each is one fixed
cell. They come from two groups of the machine:

    the operate group:  15 * 4096 + select * 256
    the mixed group  :  14 * 4096 + select * 256

A defining word for this shape stores the finished cell in each child,
and the child's whole behaviour is to comma it.

Some of these, like LDM and ADM, take their operand from the cell that
follows. The assembler does not have to know. You write the operand
as data behind the instruction:

    LDM, 10 ,`,
		Hints: `One more defining word. Give it the group's base and the select code,
so that the same word serves both groups: 61440 for operate, 57344 for
mixed. Two constants with names make the list readable.
Select codes, operate group:
    NOP 0   CLA 1   CMA 5   CMB 6   IOR 7   AND 8
    NOR 9   NAN 10  XOR 11  BRB 12  HLT 15
Select codes, mixed group:
    SHL 0   SHR 1   RAL 2   RAR 3   LDM 4   ADM 5
    SBM 6   STM 7   ORM 8   ANM 9   XNM 10
AND, with a comma is a different name from AND. The two do not clash.`,
		Diagram: `   CLA,          lays down   F100      15 = operate, 1 = CLA
   LDM, 10 ,     lays down   E400      14 = mixed,   4 = LDM
                             000A      its operand, written as plain data`,
		Cases: []exerciseCase{
			{Input: "HERE NOP, CLA, CMA, CMB, IOR, AND, NOR, NAN, XOR, BRB, HLT, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "NOP", "CLA", "CMA", "CMB", "IOR", "AND", "NOR", "NAN", "XOR", "BRB", "HLT")
			}},
			{Input: "HERE SHL, SHR, RAL, RAR, LDM, ADM, SBM, STM, ORM, ANM, XNM, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "SHL", "SHR", "RAL", "RAR", "LDM", "ADM", "SBM", "STM", "ORM", "ANM", "XNM")
			}},
			{Input: "HERE LDM, 10 , HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "LDM", "0xA")
			}},
			{Input: "7 CLA, 12 10 AND", WantStack: []uint16{7, 8}},
		},
	},
	{
		Key:     "ASM_REG",
		Title:   "the assembler: instructions with a register",
		Prelude: []string{"XCH,", "DEX,", "INX,", "INP,", "OUT,", "LDN,", "ADN,", "SBN,", "STN,", "JSN,"},
		Goal:    "The shape your kernel uses most: an instruction and the number of a register or port.",
		Explain: `8 DEX,  and  8 LDN,  are what most of your primitives are made of.

These ten are the instructions of the last exercise with a register
number, or a port number, in bits 4 to 7. So the child's behaviour
changes slightly: take the number from the stack, multiply it by 16,
add the stored cell, comma.`,
		Hints: `A third defining word, the second one with a different DOES> part.
Operate group:  XCH 2   DEX 3   INX 4   INP 13   OUT 14
Mixed group  :  LDN 11  ADN 12  SBN 13  STN 14   JSN 15
For the multiplication keep the 16 on top, so that * loops 16 times
and not once for every unit of the cell's value.`,
		Diagram: `   8 DEX,     lays down   F380      15 = operate, 3 = DEX, 8 = the register
   8 LDN,     lays down   EB80      14 = mixed,  11 = LDN, 8 = the register`,
		Cases: []exerciseCase{
			{Input: "HERE 8 DEX, 8 LDN, 8 STN, 8 INX, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "DEX 8", "LDN 8", "STN 8", "INX 8")
			}},
			{Input: "HERE 1 XCH, 1 INP, 8 OUT, 7 ADN, 9 SBN, 0 JSN, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "XCH 1", "INP 1", "OUT 8", "ADN 7", "SBN 9", "JSN 0")
			}},
			{Input: "7 8 DEX,", WantStack: []uint16{7}},
		},
	},
	{
		Key:     "ASM_PAGE",
		Title:   "the assembler: the page-relative instructions",
		Prelude: []string{"DSZ,", "ISZ,", "LDX,", "JIM,", "JIZ,"},
		Goal:    "Finish the instruction set.",
		Explain: `Five instructions are left, in two shapes.

DSZ and ISZ take a register in bits 8 to 11:

    3 DSZ,

LDX, JIM and JIZ take a register and an address. Only the low eight
bits of the address fit in the cell. The machine supplies the rest
from the page the instruction itself is on, which is why your kernel
keeps certain cells together on page B. In the assembly source you
write {:LABEL} for this. Here you pass the full address and the word
keeps its low byte:

    7 2816 LDX,          register 7, address B00

With these the assembler is complete: every instruction of the machine
is a Forth word.`,
		Hints: `Two more defining words.
Opcodes, each times 4096:   LDX 5   JIM 9   JIZ 10   DSZ 12   ISZ 13
The register goes in bits 8 to 11: times 256, with the register on
top for the multiplication.
The low byte of the address is 255 AND.`,
		Diagram: `   7 2816 LDX,      lays down   5700      5 = LDX, 7 = register, 00 = low byte of B00
   1 3000 JIZ,      lays down   A1B8      10 = JIZ, 1 = register, B8 = low byte of BB8
   3 DSZ,           lays down   C300      12 = DSZ, 3 = register`,
		Cases: []exerciseCase{
			{Input: "HERE 3 DSZ, 2 ISZ, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "DSZ 3", "ISZ 2")
			}},
			{Input: "HERE 7 2816 LDX, 1 3000 JIZ, 4 2900 JIM, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "LDX 7,00", "JIZ 1,B8", "JIM 4,54")
			}},
			{Input: "HERE 0 255 LDX, 9 256 LDX, HERE OVER -", Check: func(s *Scenario, m *bootedMachine) error {
				return expectAssembled(s, m, "LDX 0,FF", "LDX 9,00")
			}},
		},
	},
	{
		Key:     "CODE",
		Title:   "CODE: primitives written in Forth",
		Prelude: []string{"CODE"},
		Goal:    "Define a new machine-code word from the keyboard, with no assembler outside the machine.",
		Explain: `A primitive is a header followed by machine code. HEADER makes the
first, and the assembler now makes the second. CODE is the name Forth
gives to the combination:

    CODE 2DROP   8 DEX,  8 DEX,  BRB,

The new word is usable at once. Nothing was assembled on another
computer and nothing was loaded: the running Forth extended itself in
machine code.

The rules are the ones your kernel's primitives follow. X8 is the data
stack pointer, X7 the return stack pointer, X9 is IP, and BRB returns
to NEXT.`,
		Hints: `One line in the prelude. CODE only has to make the header: for a
primitive, the code field is the code.
There is nothing to switch off at the end, because the assembler words
are ordinary words that run when interpreted. Most Forths end such a
definition with END-CODE, which puts back what their CODE changed:
the search order, the hiding of the new word. Yours changes nothing.
Define END-CODE as a word that does nothing if you like the look of it.`,
		Diagram: `   CODE NIP   8 DEX,  8 LDN,  8 DEX,  8 STN,  8 INX,  BRB,

   [ LINK ][ 3 ][ NI ][ P  ][ DEX 8 ][ LDN 8 ][ DEX 8 ][ STN 8 ][ INX 8 ][ BRB ]
   |<----- CODE NIP ------>||<------------- the assembler words -------------->|`,
		Cases: []exerciseCase{
			{Input: "CODE 2DROP 8 DEX, 8 DEX, BRB, 1 2 3 2DROP", WantStack: []uint16{1}},
			{Input: "CODE NIP 8 DEX, 8 LDN, 8 DEX, 8 STN, 8 INX, BRB, 1 2 3 NIP", WantStack: []uint16{1, 3}},
			{Input: "CODE 1+ 8 DEX, 8 LDN, ADM, 1 , 8 STN, 8 INX, BRB, 5 1+ 1+", WantStack: []uint16{7}},
			{Input: "CODE 2* 8 DEX, 8 LDN, SHL, 8 STN, 8 INX, BRB, : QUAD 2* 2* ; 5 QUAD", WantStack: []uint16{20}, Check: returnStackEmpty},
		},
	},
	// ------------------------------------------------------------ stage E
	{
		Key:     "TARGET",
		Title:   "a target image:  T,  T!  THERE  TORG",
		Prelude: []string{"T,", "T!", "THERE", "TORG"},
		Goal:    "Build the memory of another machine, cell by cell, from inside this one.",
		Explain: `To compile a kernel, the Forth has to fill a memory image that is not
its own. Call the running machine the host and the image the target.

The target needs what the host's dictionary has: a pointer to the next
free cell, a comma, a store. They get a T in front:

    THERE   ( -- taddr )     the target's HERE
    TORG    ( taddr -- )     set it, as ORG does in your assembly
    T,      ( x -- )         the target's comma
    T!      ( x taddr -- )   the target's store

Where does the image live? Not in this machine: 4096 words are not
enough to hold a second copy of itself. But the machine has an output
port. So a target store does not store. It sends a record out through
the port: the address, then the value. Whatever is outside collects
the records into an image.

One rule makes this as good as memory: a later record for an address
replaces an earlier one. A cell whose final value is not known yet can
be sent now and corrected afterwards.`,
		Hints: `A variable for the target's pointer and four short words, in the
prelude.
EMIT sends a whole cell to the port, not only a character. A record is
two EMITs: the address first.
T, is T! at THERE, followed by moving the pointer on.
The target can only be written. Nothing here reads it back.`,
		Diagram: `   100 TORG   7 T,   8 T,

   output tape:   100  7     101  8          two records: address, value
   THERE is now 102, and the host's dictionary has not moved.`,
		Cases: []exerciseCase{
			{Input: "100 TORG 7 T, 8 T, THERE", WantStack: []uint16{102}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectTape(s, m, 100, 7, 101, 8)
			}},
			{Input: "5 200 T!", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectTape(s, m, 200, 5)
			}},
			{Input: "0 TORG 1 T, 2 T, 9 0 T! THERE", WantStack: []uint16{2}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectImage(s, m, map[uint16]uint16{0: 9, 1: 2})
			}},
			{Input: "HERE 0 TORG 1 T, 2 T, HERE =", WantStack: []uint16{65535}},
		},
	},
	{
		Key:     "RETARGET",
		Title:   "TARGET and HOST: one assembler, two destinations",
		Prelude: []string{"TARGET", "HOST"},
		Goal:    "Point the assembler at the target image without rewriting it.",
		Explain: `Your assembler commas into the host's dictionary. For CODE that is
right. For a kernel image the same instructions have to go out through
T, instead.

There are 46 mnemonics, but they were made by five defining words,
and the comma sits in those five. Replace it there with a deferred
word, and all 46 follow.

    TARGET     the assembler's output goes to the target image
    HOST       it goes to this machine's dictionary again

This is what DEFER was for, and it is the pay-off of having used
defining words: the behaviour of a whole family lives in one place.`,
		Hints: `In the prelude: a deferred word for "the assembler's comma", set to
the ordinary comma to begin with. Put it in the DOES> parts in place of
the comma. It has to be defined before the defining words that use it.
TARGET and HOST store an xt into it. They are colon words, so they
cannot use IS, which would read its name from the input when they run.
Use  ['] name >BODY !  as in the DEFER exercise.
Operands written as plain data are your business: behind LDM, write
10 T, when assembling for the target.`,
		Diagram: `   TARGET  256 TORG  100 LDA,  HOST

   LDA,  ->  the deferred comma  ->  T,  ->  record  256, 0064
   and after HOST                ->  ,   ->  the host's dictionary`,
		Cases: []exerciseCase{
			{Input: "TARGET 256 TORG 100 LDA, HOST", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectTape(s, m, 256, 0x0064)
			}},
			{Input: "TARGET 0 TORG CLA, 8 DEX, 7 2816 LDX, 3 DSZ, LDM, 5 T, HOST", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectImage(s, m, map[uint16]uint16{0: 0xF100, 1: 0xF380, 2: 0x5700, 3: 0xC300, 4: 0xE400, 5: 5})
			}},
			{Input: "HERE TARGET 0 TORG CLA, 8 DEX, HOST HERE =", WantStack: []uint16{65535}},
			{Input: "TARGET 0 TORG CLA, HOST HERE CLA, HERE SWAP -", WantStack: []uint16{1}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectTape(s, m, 0, 0xF100)
			}},
			{Input: "TARGET HOST CODE 2DROP 8 DEX, 8 DEX, BRB, 1 2 3 2DROP", WantStack: []uint16{1}, Check: printsNothing},
		},
	},
	{
		Key:     "THEADER",
		Title:   "THEADER and TIMMEDIATE: dictionary headers in the target",
		Prelude: []string{"THEADER", "TIMMEDIATE"},
		Goal:    "Write the target's dictionary: the same three fields your CREATE writes, sent to the image.",
		Explain: `The target kernel is a dictionary, so it needs headers:

    [ LINK ][ LEN ][ name, two characters to a cell ]

THEADER name writes one into the target. It is your kernel's header
code again, in Forth, with T, where the kernel uses its comma.

    LINK   the target address of the previous target header. The host
           has to remember it, in a variable of its own: the target's
           LATEST, kept on the host.
    LEN    the length of the name.
    name   already packed. WORD leaves the token in its buffer in
           exactly this form, so the cells can be copied out one by one.

TIMMEDIATE marks the newest target header as immediate. On the host
that means reading the LEN cell and setting bit 15. The target cannot
be read. So THEADER also remembers the length it wrote, and TIMMEDIATE
sends a second record for the LEN cell with bit 15 added.

With these, the assembly-source labels that only served as link
targets are no longer needed. The links are made for you.`,
		Hints: `Two variables and two words, in the prelude.
The link variable starts at 0. That is right for a kernel whose oldest
header sits at address 0, as yours does: the chain ends there.
The number of name cells is the length plus 1, halved.
A WHILE loop over the buffer does the copying: the first name cell is
one past the address WORD returns.
Bit 15 is 32768.`,
		Diagram: `   16 TORG   THEADER +   8 DEX,   THEADER DUP

   016: 0000   link: nothing before it      target LATEST: 0 -> 016
   017: 0001   length of "+"
   018: 2B00   "+"
   019: F380   DEX 8
   01A: 0016   link: the header of +        target LATEST: 016 -> 01A
   01B: 0003   length of "DUP"
   01C: 4455   "DU"
   01D: 5000   "P"`,
		Cases: []exerciseCase{
			{Input: "TARGET 16 TORG THEADER + 8 DEX, THEADER DUP THERE HOST", WantStack: []uint16{24}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectImage(s, m, map[uint16]uint16{16: 0, 17: 1, 18: 0x2B00, 19: 0xF380, 20: 16, 21: 3, 22: 0x4455, 23: 0x5000})
			}},
			{Input: "16 TORG THEADER ; TIMMEDIATE", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectImage(s, m, map[uint16]uint16{16: 0, 17: 0x8001, 18: 0x3B00})
			}},
			{Input: "16 TORG THEADER IF TIMMEDIATE THEADER ABCDE", WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
				return expectImage(s, m, map[uint16]uint16{16: 0, 17: 0x8002, 18: 0x4946, 19: 16, 20: 5, 21: 0x4142, 22: 0x4344, 23: 0x4500})
			}},
			{Input: "HERE 16 TORG THEADER FOO HERE =", WantStack: []uint16{65535}},
			{Input: "16 TORG THEADER FOO\nFOO", WantStack: []uint16{}, WantErr: 1},
		},
	},
	{
		Key:     "LABELS",
		Title:   "labels, two passes, and a dictionary of their own",
		Prelude: []string{"PASS1", "PASS2", "L:", "{"},
		Goal:    "Refer to target addresses by name, including ones that come later in the source.",
		Explain: `The first cell of your kernel is JMP {OUTER}, and OUTER is 2800
cells further on. An assembler that reads once cannot know that
address in time.

The old answer is to read the source twice. In the first pass nothing
is written. The assembler only advances THERE and notes where each
label lands. In the second pass every label is known, and the image is
written. Early assemblers on paper tape worked exactly like this: you
fed the tape through, rewound it, and fed it through again.

    PASS1          begin the first pass:  THERE and the target LATEST to 0
    PASS2          begin the second pass: the same, and now records go out
    L: NAME        define a label: NAME is the current THERE
    { NAME }       push the address of NAME

The braces copy your assembly's {NAME}. In the first pass a name that
is not known yet gives 0.

Where do the names go? The obvious place is the dictionary, since FIND
already searches it. But kernel labels are called WORD, STATE, DP. As
ordinary host words they would hide the real ones, or be found when a
label was meant. They need a dictionary to themselves.

Your machine can have one almost for free. A dictionary is a chain of
headers, and FIND starts wherever LATEST points. Keep the head of a
second chain in a variable. Point LATEST at it for a moment, and FIND
searches the labels, and HEADER adds to them. Point it back, and the
host's words are all there again. Forth calls such a chain a
vocabulary.

A label needs no code. Its entry is a header and one cell with the
address. FIND returns the address of what follows the name, which is
that cell.`,
		Hints: `In the prelude: a variable for the pass, one for the head of the
label chain and one to keep the host's LATEST in while they are
swapped. Two short words do the swapping, there and back.
Never leave LATEST swapped while something can abort. So look names up
with WORD and FIND, not with tick, which goes to I_ERROR on a miss.
{   swap, WORD, FIND, swap back. Found: fetch the cell. Not found:
    leave the 0. Then one more WORD to step over the closing brace.
L:  pass 1: swap, HEADER, swap back, then comma THERE with the host's
    comma. Pass 2: look the name up and compare its value with THERE.
    A difference means the two passes took different paths: ERROR.
T!  has to send nothing in pass 1. T, still moves the pointer.
The empty label chain starts at 0. FIND then looks at the header at
address 0 and stops, as it does at the end of every chain.
With a pass variable that starts at 2, everything before this exercise
keeps working unchanged.`,
		Diagram: `   pass 1                               pass 2
   { OUTER } JMP,    OUTER unknown: 0   { OUTER } JMP,    B1A: record 000, 6B1A
   ...               nothing sent       ...
   L: OUTER          OUTER = B1A        L: OUTER          B1A again? good

   LATEST -> host words:    ... -> DUP -> ... -> +
   LABELS -> label entries: OUTER -> ... -> the header at address 0`,
		Cases: []exerciseCase{
			{Input: "TARGET PASS1 5 T, L: FOO { FOO } JMP, { BAR } JMP, L: BAR PASS2 5 T, L: FOO { FOO } JMP, { BAR } JMP, L: BAR HOST",
				WantStack: []uint16{}, Check: func(s *Scenario, m *bootedMachine) error {
					return expectTape(s, m, 0, 5, 1, 0x6001, 2, 0x6003)
				}},
			{Input: "PASS1 1 T, 2 T, THERE", WantStack: []uint16{2}, Check: printsNothing},
			{Input: "PASS1 3 T, 4 T, PASS2 THERE", WantStack: []uint16{0}},
			{Input: "PASS1 L: DUP 7 T, L: WORD PASS2 L: DUP 7 T, L: WORD 5 DUP { WORD } { DUP }", WantStack: []uint16{5, 5, 1, 0}},
			{Input: "PASS1 { STATE } { WORD } { NOSUCH } THERE", WantStack: []uint16{0, 0, 0, 0}},
			{Input: "PASS1 L: FOO\nFOO", WantStack: []uint16{}, WantErr: 1},
			{Input: "PASS1 L: A 1 T, L: B PASS2 9 T, L: A", WantStack: []uint16{}, WantErr: 1},
		},
	},
	{
		Key:    "KERNEL",
		Title:  "the kernel, written in Forth",
		Kernel: true,
		Goal:   "Translate interpreter.asm into Forth source that your Forth compiles into the same image, cell for cell.",
		Explain: `Create the file forth/kernel.fs. It is your kernel again, written
for the assembler and the target words you have just built.

The test feeds the machine this input, after the prelude:

    TARGET PASS1
    ...kernel.fs...
    PASS2
    ...kernel.fs...
    HOST

It collects the records from the output port into an image and
compares that with what the Go assembler makes of interpreter.asm.
Every cell has to be the same. The result line tells you how far you
are, and where the first difference is, with the assembly line that
cell came from.

The translation, line by line:

    assembly                    Forth
    DEX 8                       8 DEX,
    LDA {DP}                    { DP } LDA,
    LDX 7,{:RSP_INIT}           7 { RSP_INIT } LDX,
    LDM  and  0xA               LDM, 10 T,
    LDM  and  JMP {DOCOL}       LDM, { DOCOL } JMP,
    0x{LIT_CFA}                 { LIT_CFA } T,
    0x4000                      16384 T,
    LOOP:                       L: LOOP
    ORG B00                     2816 TORG
    a header: link, LEN, name   THEADER name     and TIMMEDIATE if flagged

Numbers are decimal. Headers need no label any more for the link. Keep
a label only where something else refers to the header, such as the
start value of LATEST.

One cell is special. The link of your oldest header is JMP {OUTER},
and THEADER writes a 0 there. Send a correction: remember THERE, go
back to 0 with TORG, assemble the jump, and return.

When this passes, the kernel has two sources that agree, and one of
them is compiled by the kernel itself.`,
		Hints: `Work from the top of interpreter.asm down. The number of reproduced
cells grows as you go, and the first difference moves down the file.
A label you have not reached yet reads as 0 in both passes, so a cell
that refers to it shows up as a difference. That is expected. It
disappears when you get to the label.
Whole-line backslash comments are dropped by the loader, and bracket
comments work as in the prelude.
Names used as labels cannot clash with host words. That is what the
label chain is for.
One run takes about 30 million ticks, some ten seconds.
If a cell differs in a way you cannot explain, assemble the same line
on the host and look at it:  HOST HERE 8 DEX, HERE 1 - @ .`,
		Diagram: `   interpreter.asm --( Go assembler )------------------> image A
                                                            |  must be equal
   kernel.fs --( your Forth, running on image A )------> image B

   PLUS:                          THEADER +
           JMP {OUTER}            THERE  0 TORG  { OUTER } JMP,  TORG
           0x1
           0x2B00
   PLUS_CFA:                      L: PLUS_CFA
           DEX 8                  8 DEX,
           LDN 8                  8 LDN,`,
		Cases: []exerciseCase{
			{Input: "TARGET PASS1 <kernel.fs> PASS2 <kernel.fs> HOST", Expect: "an image equal to the assembled kernel", Custom: kernelReproduced},
		},
	},
	{
		Key:    "FIXED_POINT",
		Title:  "the fixed point",
		Kernel: true,
		Goal:   "Boot the image your Forth compiled, and have it compile itself.",
		Explain: `The last exercise compared two images. This one stops looking at
the assembly altogether.

Take the image that came out of the output port. Load it into a new
machine. It has never seen the Go assembler. Give it the prelude and
the same kernel tape. It reads its own source and writes an image.

If that image is the one it is running on, the system reproduces
itself: source and binary are a closed loop. That is what
self-compilation means, and the image is called a fixed point of the
compiler.

It should pass as soon as the kernel exercise does, because an image
equal to the assembled one behaves like it. It is listed separately
because it is the test that keeps its meaning from here on. Once you
change the kernel in kernel.fs and not in the assembly, the two images
of the last exercise differ on purpose. This one still has to hold:
build the new image, boot it, and it must rebuild itself exactly.

From then on interpreter.asm is only the seed. The kernel grows from
Forth.`,
		Hints: `Nothing to write. If it fails while the kernel exercise passes, the
image is right but something in the run depends on more than the
image, and the message says where the generations part.
The second generation starts cold: it reads the whole prelude through
its own outer loop before it gets to the kernel tape. So this run
takes a little longer than the first.`,
		Diagram: `   interpreter.asm --( Go assembler )--> image A        the seed

   kernel.fs --( image A )--> image B                   generation 1
   kernel.fs --( image B )--> image C                   generation 2

   B = C :  the kernel compiles itself`,
		Cases: []exerciseCase{
			{Input: "the image from <kernel.fs>, booted and fed the same tape", Expect: "the same image again", Custom: fixedPoint},
		},
	},
}
