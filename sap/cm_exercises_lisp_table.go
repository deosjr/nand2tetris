package main

import (
	"fmt"
	"math/rand"
	"strings"

	"github.com/deosjr/nand2tetris/cm"
)

// Sets 10, 11 and 12: a Lisp machine as the front end, parallel values,
// and J as a shorthand.

func init() {
	cm.DescribeSet(10, "a crude Lisp machine", "(define fib ...) typed at a second SAP3 and evaluated there. The Connection Machine is not involved.")
	cm.DescribeSet(11, "parallel values", "The path-length program as a few lines of Scheme on the front end, driving the cells through the sequencer.")
	cm.DescribeSet(12, "J as a shorthand", "+/ (i. 64) < 10 given to the Lisp machine answers 10, and the counting was done in the cells.")
	cmExercises = append(cmExercises, cmLispExercises...)
}

const (
	lispCap  = 150_000_000
	threeCap = 400_000_000
)

func lispOnly() *lispLoaded { return lispLoad([]string{cmLispPath}, nil) }
func lispLink(scheme ...string) *lispLoaded {
	return lispLoad([]string{cmLispPath, cmLinkPath}, scheme)
}

func lispHas(words ...string) bool {
	if CM.AttachPairMemory == nil || !cmFilesExist(cmLispPath) {
		return false
	}
	l := lispOnly()
	for _, w := range words {
		if !l.words[w] {
			return false
		}
	}
	return true
}

// lispProbe: the Lisp exists and a small program prints the right thing.
func lispProbe(program, want string) func() bool {
	return func() bool {
		return lispHas("LISP") && endsWith(lispOnly().lisp(program, lispCap), want)
	}
}

// ---- set 10 ----

func cmCheckPairs() error {
	r := lispOnly().forth("1 2 CONS DUP CAR SWAP CDR 3 4 CONS CAR 5 6 CONS CDR", lispCap)
	if r.err != nil {
		return r.err
	}
	if fmt.Sprint(r.stack) != "[1 2 3 6]" {
		return fmt.Errorf("1 2 CONS DUP CAR SWAP CDR 3 4 CONS CAR 5 6 CONS CDR left %v, want [1 2 3 6]", r.stack)
	}
	return nil
}

func cmCheckRead() error {
	l := lispOnly()
	for _, c := range []struct{ text, want string }{
		{"(a (b 12) c)", "(a(b12)c)"},
		{"42", "42"},
		{"hello", "hello"},
		{"()", "()"},
		{"'x", "(quotex)"},
		{"((1 2) (3 (4)))", "((12)(3(4)))"},
	} {
		r := l.forth("READ "+c.text+"\nPRINT", lispCap)
		if r.err != nil {
			return r.err
		}
		if squeeze(r.out) != c.want {
			return fmt.Errorf("READ %s then PRINT printed %q, want %s (spaces aside)", c.text, r.out, c.want)
		}
	}
	return nil
}

func cmCheckEval() error {
	return lispCases(lispOnly(), lispCap,
		lispCase{"42", "42"},
		lispCase{"(+ 1 2)", "3"},
		lispCase{"(- 10 3)", "7"},
		lispCase{"(+ (+ 1 2) (- 9 4))", "8"},
		lispCase{"(quote a)", "a"},
		lispCase{"'(1 2)", "(12)"},
		lispCase{"(cons 1 '(2 3))", "(123)"},
		lispCase{"(car '(a b))", "a"},
		lispCase{"(cdr '(a b))", "(b)"},
		lispCase{"(car (cdr '(a b c)))", "b"},
	)
}

func cmCheckIf() error {
	return lispCases(lispOnly(), lispCap,
		lispCase{"(if (< 1 2) 5 6)", "5"},
		lispCase{"(if (< 2 1) 5 6)", "6"},
		lispCase{"(if (= 3 3) 'yes 'no)", "yes"},
		lispCase{"(if (null? '()) 1 2)", "1"},
		lispCase{"(if (null? '(a)) 1 2)", "2"},
		lispCase{"(if (pair? '(a)) 1 2)", "1"},
		lispCase{"(if (pair? 7) 1 2)", "2"},
		lispCase{"(define x 5) (+ x 1)", "6"},
		lispCase{"(define x 5) (define x 8) x", "8"},
		lispCase{"(if (< 1 2) 5 (car 7))", "5"},
	)
}

const lispLen = "(define len (lambda (l) (if (null? l) 0 (+ 1 (len (cdr l))))))\n"

func cmCheckLambda() error {
	return lispCases(lispOnly(), lispCap,
		lispCase{"((lambda (x) x) 7)", "7"},
		lispCase{"((lambda (x y) (- x y)) 10 3)", "7"},
		lispCase{"(define add (lambda (n) (lambda (x) (+ x n)))) ((add 3) 4)", "7"},
		lispCase{"(define two (lambda () 2)) (+ (two) (two))", "4"},
		lispCase{lispLen + "(len '(a b c d))", "4"},
		lispCase{"(define fib (lambda (n) (if (< n 2) n (+ (fib (- n 1)) (fib (- n 2))))))\n(fib 7)", "13"},
	)
}

const lispCount = "(define count (lambda (n) (if (= n 0) 'done (count (- n 1)))))\n"

func cmCheckLoop() error {
	return lispCases(lispOnly(), lispCap, lispCase{lispCount + "(count 300)", "done"})
}

func lispSession() lispResult {
	return lispOnly().forth("400 PAIRS ! LISP\n"+lispLen+strings.Repeat("(len '(alpha beta gamma delta epsilon))\n", 30), lispCap)
}

func cmCheckCollect() error {
	r := lispSession()
	if r.err != nil {
		return fmt.Errorf("thirty forms with 400 pairs to work in: %w", r.err)
	}
	if n := strings.Count(r.out, "5"); n != 30 {
		return fmt.Errorf("thirty forms that each answer 5, with 400 pairs to work in: printed %d fives: %q", n, r.out)
	}
	return nil
}

// ---- sets 11 and 12 ----

type threeRun struct {
	r lispResult
	m cm.Machine
}

var threeRuns = map[string]threeRun{}

// three runs a Scheme program on the Lisp machine with the sequencer and
// the cells attached. Every cell's SELF is filled in and the context is
// set to every cell before the program starts.
func three(host *lispLoaded, n int, setup func(m cm.Machine), program string) (lispResult, cm.Machine) {
	key := fmt.Sprintf("%p|%d|%s", host, n, program)
	if t, ok := threeRuns[key]; ok {
		return t.r, t.m
	}
	run := func() (lispResult, cm.Machine) {
		seq := cmSeqLoad("")
		q := seq.run(nil, "SELF")
		if q.err != nil {
			return lispResult{err: q.err}, nil
		}
		m, err := cmMachine(n)
		if err != nil {
			return lispResult{err: err}, nil
		}
		for c := 0; c < m.Cells(); c++ {
			cmPut(m, c, q.stack[0], 16, c)
		}
		if setup != nil {
			setup(m)
		}
		return cmThree(host, seq, m, "(cm 7 0 0 0)\n"+program, threeCap), m
	}
	r, m := run()
	if r.err != nil {
		r.err = fmt.Errorf("%s\n  %w", program, r.err)
	}
	threeRuns[key] = threeRun{r, m}
	return r, m
}

func threeReady(files ...string) bool {
	return CM.AttachHost != nil && lispHas("LISP") && cmFilesExist(append([]string{cmLinkPath}, files...)...) &&
		cmSeqStarted("MACRO>", ">RESULT", "SEQUENCER", "SELF", "CM-SEND")()
}

const linkProgram = "(cm 5 1100 5 8)\n(cm-ask 11 9 1100 8)"

func cmCheckLink() error {
	r, m := three(lispLink(), 2, nil, linkProgram)
	if r.err != nil {
		return r.err
	}
	if !endsWith(r, "5") {
		return fmt.Errorf("%s\n  printed %q; the last thing printed should be 5, read back from cell 9", linkProgram, r.out)
	}
	for c := 0; c < m.Cells(); c++ {
		if got := cmGet(m, c, 1100, 8); got != 5 {
			return fmt.Errorf("(cm 5 1100 5 8) is \"const: field at 1100, 8 bits, the number 5\"; cell %d holds %d", c, got)
		}
	}
	return nil
}

const pvarProgram = `(define a (make-pvar 8)) (define b (make-pvar 8))
(pvar-fill! a 5) (pvar-fill! b 7)
(define c (p+ a b))
(pcopy! (pvar-at 1300 8) c)
(cons (pref c 9) (cons (pref a 3) (cons (pref (pvar-at 1100 8) 37) '())))`

func pvarSetup(m cm.Machine) {
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, 1100, 8, c)
	}
}

func cmCheckPvar() error {
	r, m := three(lispLink(cmPvarPath), 2, pvarSetup, pvarProgram)
	if r.err != nil {
		return r.err
	}
	if !endsWith(r, "(12 5 37)") {
		return fmt.Errorf("%s\n  printed %q; the last thing printed should be (12 5 37): 5 plus 7 in cell 9, the 5 still in a, and cell 37's own number from the field at 1100", pvarProgram, r.out)
	}
	for c := 0; c < m.Cells(); c++ {
		if got := cmGet(m, c, 1300, 8); got != 12 {
			return fmt.Errorf("(pcopy! (pvar-at 1300 8) c) should leave 12 in the field at 1300 of every cell; cell %d holds %d", c, got)
		}
	}
	return nil
}

const contextProgram = `(define b (pvar-at 1200 1)) (define v (make-pvar 8))
(pvar-fill! v 1)
(pwhen b (lambda () (pvar-fill! v 9)))
(define r1 (pref v 3)) (define r2 (pref v 4))
(pvar-fill! v 2)
(define r3 (pref v 4))
(cons r1 (cons r2 (cons r3 (cons (if (pany? b) 1 0) (cons (if (pany? (pvar-at 1300 1)) 1 0) '())))))`

func contextSetup(m cm.Machine) {
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, 1200, 1, c&1)
	}
}

func cmCheckPwhen() error {
	r, _ := three(lispLink(cmPvarPath), 2, contextSetup, contextProgram)
	if r.err != nil {
		return r.err
	}
	if !endsWith(r, "(9 1 2 1 0)") {
		return fmt.Errorf("%s\n  printed %q; the last thing printed should be (9 1 2 1 0). The field at 1200 is 1 in the odd cells: 9 in cell 3, still 1 in cell 4, 2 in cell 4 once the context is everybody again, then \"is the bit set anywhere\" for a field that is and one that is not", contextProgram, r.out)
	}
	return nil
}

const psendProgram = "(psend (pvar-at 1024 16) (pvar-at 1040 17) (pvar-at 1060 17))"

func psendPerm(cells int) []int { return rand.New(rand.NewSource(9)).Perm(cells) }

func psendSetup(m cm.Machine) {
	for c, d := range psendPerm(m.Cells()) {
		cmPut(m, c, 1024, 16, d)
		cmPut(m, c, 1040, 17, c|1<<16)
	}
}

func cmCheckPsend() error {
	r, m := three(lispLink(cmPvarPath), 2, psendSetup, psendProgram)
	if r.err != nil {
		return r.err
	}
	for c, d := range psendPerm(m.Cells()) {
		if got := cmGet(m, d, 1060, 17); got != c|1<<16 {
			return fmt.Errorf("%s\n  every cell sends the field at 1040 to the cell named in its field at 1024, to land at 1060; cell %d sent to cell %d, which holds %#x, want %#x", psendProgram, c, d, got, c|1<<16)
		}
	}
	return nil
}

func waveRun() (lispResult, cm.Machine, cmPathAt, []int) {
	const n = 2
	f := cmPathAt{p1: 1024, p2: 1040, label: 1056, has: 1064, front: 1065}
	e1, e2, dist := cmGraph(16<<n, 5)
	far := 0
	for _, d := range dist {
		if d > far {
			far = d
		}
	}
	program := "(define p1 (pvar-at 1024 16)) (define p2 (pvar-at 1040 16)) (define label (pvar-at 1056 8))\n" +
		"(define has (pvar-at 1064 1)) (define front (pvar-at 1065 1))\n" + strings.Repeat("(wave-step)\n", far+2)
	r, m := three(lispLink(cmPvarPath, cmWavePath), n, func(m cm.Machine) { cmLoadGraph(m, f, e1, e2) }, program)
	return r, m, f, dist
}

func cmCheckWave() error {
	r, m, f, dist := waveRun()
	if r.err != nil {
		return r.err
	}
	if err := cmCheckLabels(m, f, dist); err != nil {
		return err
	}
	cmNote = fmt.Sprintf("three machines: %d ticks of the Lisp machine's clock, %d nano-instructions in the cells", r.ticks, m.Cycles()/3)
	return nil
}

func moreOps() (err error) {
	old := cmTickCap
	cmTickCap = 120_000_000
	defer func() { cmTickCap = old }()
	const n = 2
	l := cmSeqLoad("")
	q := l.run(nil, "SELF")
	if q.err != nil {
		return q.err
	}
	m, err := cmMachine(n)
	if err != nil {
		return err
	}
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, q.stack[0], 16, c)
		cmPut(m, c, 1100, 8, c)
	}
	var total, below uint16
	front, _ := cmFrontEnd(func(ins func(op, a, b, n int), ask func() uint16) {
		ins(cmOpEverywhere, 0, 0, 0)
		ins(cmOpConst, 1110, 20, 8)
		ins(cmOpAt, 1300, 0, 0)
		ins(cmOpLess, 1100, 1110, 8)
		ins(cmOpSum, 1100, 0, 8)
		total = ask()
		ins(cmOpSum, 1300, 0, 1)
		below = ask()
	})
	r := l.runWith(m, fmt.Sprintf("%d CM-BITS ! SEQUENCER", n+4), front)
	if r.err != nil {
		return r.err
	}
	for c := 0; c < m.Cells(); c++ {
		if got := cmGet(m, c, 1300, 1); got != cmB2i(c < 20) {
			return fmt.Errorf("\"less\": every cell holds its own number at 1100 and 20 at 1110, and the result goes to the bit at 1300; cell %d has %d there", c, got)
		}
	}
	if total != 2016 || below != 20 {
		return fmt.Errorf("\"sum\" of the numbers 0 to 63 answered %d (want 2016); \"sum\" of the one-bit field that is 1 in twenty cells answered %d (want 20)", total, below)
	}
	return nil
}

var moreOpsOnce struct {
	done bool
	err  error
}

func cmCheckMoreOps() error {
	if !moreOpsOnce.done {
		moreOpsOnce.done, moreOpsOnce.err = true, moreOps()
	}
	return moreOpsOnce.err
}

func jRun() lispResult {
	seq := cmSeqLoad("")
	q := seq.run(nil, "SELF")
	if q.err != nil {
		return lispResult{err: q.err}
	}
	program := fmt.Sprintf("(define self (pvar-at %d 16))\n", q.stack[0]) +
		"(cons (j '(+/ (i. 64) < 10)) (cons (j '(+/ (i. 64) < 7)) (cons (j '(+/ i. 64)) '())))"
	r, _ := three(lispLink(cmPvarPath, cmJPath), 2, nil, program)
	return r
}

func cmCheckJ() error {
	r := jRun()
	if r.err != nil {
		return r.err
	}
	if !endsWith(r, "(10 7 2016)") {
		return fmt.Errorf("the sentences +/ (i. 64) < 10, +/ (i. 64) < 7 and +/ i. 64 printed %q; the last thing printed should be (10 7 2016)", r.out)
	}
	return nil
}

// Two more macro-instructions, for set 12.
const (
	cmOpLess = 12 // the one-bit field at the "at" address := field a < field b
	cmOpSum  = 13 // answer: the total of field a over all cells
)

var cmLispExercises = []cm.Exercise{
	// ----------------------------------------------------------- set 10
	{
		Key: "PAIRS", Set: 10, Title: "a pair memory",
		Goal: "CONS at the Forth prompt makes a pair that lives outside the SAP3.",
		Explain: `The front end of the real machine was a Lisp machine. This set
builds a crude one: a second SAP3, separate from the sequencer, that
runs a small Lisp written in Forth. Nothing in this set touches the
Connection Machine.

A Lisp needs a heap of pairs, and the SAP3 has about 1,700 words
free. So the pairs go elsewhere: a pair memory, two RAMs of 16-bit
words (one for the cars, one for the cdrs), reached through ports.

How a Lisp value fits in one 16-bit word is the first decision, and
it is yours: which values are numbers, which are pointers to pairs,
later which are symbols and procedures. One caution. Whether your
Forth's < and /MOD treat the top bit as a sign is easy to get wrong;
values that stay below 32,768 never raise the question.

For this exercise only numbers and pairs matter. CONS has to find an
unused pair; any way of doing that will do for now.`,
		Build: `In a Go file of your own, the pair memory, registered as

    CM.AttachPairMemory = func(cpu *SAP3) (car, cdr []uint16)

(see cm_given.go). In forth/lisp.fs, read straight after the prelude:

    CONS ( a d -- p )
    CAR ( p -- a )
    CDR ( p -- d )`,
		Checked: "1 2 CONS DUP CAR SWAP CDR, and two more pairs: the right halves come back.",
		Started: func() bool { return lispHas("CONS", "CAR", "CDR") },
		Check:   cmCheckPairs,
	},
	{
		Key: "READ", Set: 10, Title: "a reader and a printer",
		Goal: "Text becomes pairs, and pairs become text again.",
		Explain: `READ takes one datum from the input: a number, a symbol, or a list
in parentheses, which may contain lists. A quote mark is shorthand:
'x reads as the list (quote x). PRINT writes a value back out.

READ reads from the same tape as Forth does, with KEY. It must take
exactly the datum and the one character after it, so that Forth can
carry on with whatever follows.

Symbols need a home: two readings of the same name must give the
same value, or nothing can ever be looked up. Where the names are
kept is your choice. They take room, and the SAP3 has little.

The empty list prints as (). The check ignores spaces.`,
		Build: `In forth/lisp.fs:

    READ ( -- v )
    PRINT ( v -- )`,
		Checked: "Numbers, symbols, nested lists, the empty list and a quote, each read and printed back.",
		Hint: `A name can be a list of characters in the pair memory, and the
table of all symbols a list of names. A symbol is then just the
address of its entry, and the SAP3 holds no table at all.`,
		Started: func() bool { return lispHas("READ", "PRINT") },
		Check:   cmCheckRead,
	},
	{
		Key: "EVAL", Set: 10, Title: "LISP: an evaluator",
		Goal: "A word that reads forms until the input ends, evaluates each and prints the result.",
		Explain: `LISP takes over the rest of the input. For each form it reads: a
number is itself, (quote x) is x, a symbol is whatever it is bound
to, and any other list is a procedure applied to arguments, each of
which is evaluated first.

The procedures to begin with are built in:

    +  -  =  <  cons  car  cdr  null?  pair?

What = and the others return for "true" is up to you, as long as if,
in the next exercise, agrees. Their names have to be bound to
something before the first form is read, which means symbols have to
be made from Forth as well as from the input.`,
		Build: `In forth/lisp.fs:

    LISP ( -- )      evaluate and print forms until the input ends`,
		Checked: "Ten small forms: arithmetic, nested calls, quote, cons, car and cdr.",
		Started: lispProbe("(+ 1 2)", "3"),
		Check:   cmCheckEval,
	},
	{
		Key: "IF", Set: 10, Title: "if and define",
		Goal: "A choice, and names for things.",
		Explain: `(if test then else) evaluates the test and then only one of the
other two. That is the difference between a special form and a
procedure, whose arguments are all evaluated.

(define name expr) binds a name for every form that follows. A
second define of the same name replaces the first; the later sets
use that in place of assignment.`,
		Build:   "A change to LISP.",
		Checked: "if on each of the predicates, a branch that must not be evaluated, define and redefine.",
		Started: lispProbe("(if (< 1 2) 5 6)", "5"),
		Check:   cmCheckIf,
	},
	{
		Key: "LAMBDA", Set: 10, Title: "lambda",
		Goal: "Procedures written in Lisp, which remember where they were made.",
		Explain: `(lambda (x y) body) makes a procedure. Calling it binds the
parameters to the arguments and evaluates the body. A procedure
keeps the bindings that were in force where the lambda was
evaluated, so that (lambda (n) (lambda (x) (+ x n))) works.

A procedure defined with define can call itself, because its name is
looked up when the call happens, not when the lambda is made.

One body expression is enough.`,
		Build:   "A change to LISP.",
		Checked: "Calls with one, two and no arguments, a procedure that returns a procedure, the length of a list, and (fib 7).",
		Started: lispProbe("((lambda (x) x) 7)", "7"),
		Check:   cmCheckLambda,
	},
	{
		Key: "LOOP", Set: 10, Title: "a loop that does not grow",
		Goal: "A procedure that calls itself three hundred times, on a return stack of 256 cells.",
		Explain: `(define count (lambda (n) (if (= n 0) 'done (count (- n 1)))))

Nothing is left to do in count after it calls itself. Yet if your
evaluator calls itself for the body of every procedure, each of the
three hundred calls leaves something on the Forth return stack, and
that stack is 256 cells.

The cure is for the evaluator not to call itself in those two
places: where if hands over to its chosen branch, and where a call
hands over to the body of a procedure. There it can go round again
with a new expression and new bindings. A Lisp without any loop
construct depends on this.`,
		Build:   "A change to LISP.",
		Checked: "(count 300) prints done.",
		Hint: `The evaluator becomes BEGIN ... AGAIN, and the branches that
produce a value leave with EXIT.`,
		Started: lispProbe(lispCount+"(count 60)", "done"),
		Check:   cmCheckLoop,
	},
	{
		Key: "COLLECT", Set: 10, Title: "a garbage collector",
		Goal: "A session that makes more pairs than there are keeps going.",
		Explain: `Reading and evaluating use up pairs, and most are no longer needed
a moment later. A collector finds the pairs that can still be
reached, and makes the rest available to CONS again.

What can be reached? Start from the things the Lisp itself holds on
to and follow every pointer. Between two forms that is little: the
global bindings and the names. In the middle of an evaluation it
also includes whatever sits on the Forth stacks, which is much
harder to tell apart from ordinary numbers. Collecting only between
forms is enough here.

The variable PAIRS says how many pairs the Lisp may use. The check
sets it to 400 before it starts, so that thirty short forms cannot
be done without collecting.`,
		Build: `In forth/lisp.fs:

    PAIRS            a variable: how many pairs may be used

and a change to LISP.`,
		Checked: "400 PAIRS ! LISP, a definition, and thirty forms that each answer 5.",
		Hint: `Mark, then sweep. The mark needs one bit per pair; there may be a
spare one in every car.`,
		Started: func() bool { return lispHas("LISP", "PAIRS") && lispSession().err == nil },
		Check:   cmCheckCollect,
	},

	// ----------------------------------------------------------- set 11
	{
		Key: "LINK", Set: 11, Title: "the Lisp machine meets the sequencer",
		Goal: "A Lisp form sends a macro-instruction, and another one gets an answer back.",
		Explain: `Three machines now. The Lisp machine is the front end. The SAP3 of
sets 5 to 9 is the sequencer, running SEQUENCER. The cells are the
cells. The two SAP3s share a clock and are joined by the two queues
of set 9, whose far ends were Go functions until now. They become
ports on the Lisp machine.

On the Lisp side two built-in procedures are enough:

    (cm op a b len)        send one macro-instruction
    (cm-ask op a b len)    send one, wait for the answer, return it

The operations are those of set 9. An answer is a 16-bit word and a
Lisp number may be smaller; all that is asked is that zero stays
zero, not-zero stays not-zero, and small numbers come through
unchanged.

The checks of this set send "everywhere" before your program runs.`,
		Build: `In Go, registered as

    CM.AttachHost = func(host *SAP3, put func(uint16),
                         take func() (uint16, bool))

(see cm_given.go). In forth/cmlisp.fs, read after forth/lisp.fs: the
two procedures, bound to the names cm and cm-ask.`,
		Diagram: `    Lisp machine          sequencer            cells
    (cm 5 1100 5 8) --->  four words  --->  8 nano-instructions
    (cm-ask 11 ...) --->  four words  --->  a cell is read
                    <---  one word`,
		Checked: "A constant put in every cell from Lisp, and one cell read back.",
		Started: func() bool {
			if !threeReady() {
				return false
			}
			r, _ := three(lispLink(), 2, nil, linkProgram)
			return endsWith(r, "5")
		},
		Check: cmCheckLink,
	},
	{
		Key: "PVAR", Set: 11, Title: "parallel variables",
		Goal: "A Lisp value that stands for a number in every cell.",
		Explain: `From here on you write Scheme. A parallel variable, or pvar, is a
field seen from the front end: an address and a width. The numbers
themselves are in the cells; the front end holds only the handle,
and hands out the memory. This is the idea *Lisp was built on.

    (pvar-at addr bits)    a pvar for a field that already exists
    (make-pvar bits)       a new one, in memory nobody else uses
    (pvar-fill! p n)       the number n in every cell
    (pcopy! dst src)       copy one pvar's numbers into another
    (p+ a b)               a new pvar: the sums, cell by cell
    (pref p cell)          one cell's number, fetched to the front end

Each is one or two macro-instructions. Hand out new fields from
address 2000 up; the checks use the memory below that.

Your Lisp has no assignment. A define that replaces an earlier one
does the same job, and a procedure of two arguments that returns its
second gives you "do this, then that".

The file is read once, before the check's program, and must only
define things: nothing in it may send a macro-instruction.`,
		Build:   `In lisp/pvar.scm: the six procedures above.`,
		Checked: "Two pvars filled, added, copied to a known field, and read back in three cells.",
		Started: func() bool {
			if !threeReady(cmPvarPath) {
				return false
			}
			r, _ := three(lispLink(cmPvarPath), 2, pvarSetup, pvarProgram)
			return r.err == nil
		},
		Check: cmCheckPvar,
	},
	{
		Key: "PWHEN", Set: 11, Title: "only where, and is there any",
		Goal: "A block of operations for some of the cells, and a question about all of them.",
		Explain: `(pwhen bit thunk) calls the procedure thunk, which takes no
arguments, with the context narrowed to the cells where the one-bit
pvar is set. Afterwards the context is every cell again. This is the
"if" of a parallel program: it does not choose, it restricts.

(pany? bit) asks the global line whether the bit is set in any cell
of the context. It returns something that if takes as true or false.`,
		Build: `In lisp/pvar.scm:

    (pwhen bit thunk)
    (pany? bit)`,
		Checked: "A fill inside pwhen reaches the odd cells only; a fill after it reaches all; pany? on a field that is set somewhere and on one that is not.",
		Started: func() bool {
			if !threeReady(cmPvarPath) {
				return false
			}
			r, _ := three(lispLink(cmPvarPath), 2, contextSetup, contextProgram)
			return r.err == nil
		},
		Check: cmCheckPwhen,
	},
	{
		Key: "PSEND", Set: 11, Title: "sending through the router",
		Goal: "Every cell sends a pvar's number to the cell another pvar points at.",
		Explain: `(psend dest value target): each cell of the context sends its
number in value to the cell whose address is in dest, where it is
OR-ed into target. Two macro-instructions, as in set 9.`,
		Build: `In lisp/pvar.scm:

    (psend dest value target)`,
		Checked: "64 cells each send their address to a cell of a random rearrangement.",
		Started: func() bool {
			if !threeReady(cmPvarPath) {
				return false
			}
			r, _ := three(lispLink(cmPvarPath), 2, psendSetup, psendProgram)
			return r.err == nil
		},
		Check: cmCheckPsend,
	},
	{
		Key: "WAVE", Set: 11, Title: "checkpoint: path length in Scheme",
		Goal: "The wave of set 8, written with parallel variables.",
		Explain: `The path-length program once more, this time in the language of the
front end. The check defines five pvars for the graph it has loaded:

    p1 p2      the two edges of each cell
    label      8 bits
    has front  one bit each

and then evaluates (wave-step) again and again, each time as a form
of its own. One call is one round of the wave: the cells in front
send along both edges, and the cells reached for the first time take
the number of the round as their label and become the new front.
When no cell is in front, a call does nothing.

Why one form per round, and not a loop in Scheme? Your collector
runs between forms. A loop over all the rounds would be one form,
and it makes more pairs than there are.

This check runs two SAP3s side by side and takes a while.`,
		Build: `In lisp/path.scm, read after lisp/pvar.scm:

    (wave-step)

It may define pvars and a round counter of its own. Like pvar.scm,
the file must only define things.`,
		Checked: "A random graph on 64 cells, against an ordinary breadth-first search.",
		Started: func() bool {
			if !threeReady(cmPvarPath, cmWavePath) {
				return false
			}
			r, _, _, _ := waveRun()
			return r.err == nil
		},
		Check: cmCheckWave,
	},

	// ----------------------------------------------------------- set 12
	{
		Key: "MOREOPS", Set: 12, Title: "two more macro-instructions",
		Goal: "The sequencer learns to compare and to add up.",
		Explain: `A new language on the front end wants things the sequencer cannot
do yet. Counting how many numbers are below ten needs a comparison
and a total, and neither is among the eleven operations of set 9.
So the instruction set grows. This is what the micro-coded sequencer
was for: a new macro-instruction is a few lines of micro-code, and
no hardware changes.

    12  less   the one-bit field at the address set by "at"
               := field a < field b    (both len bits)
    13  sum    answer: the total of field a (len bits) over all
               cells

"less" needs three fields and has room for two, so it borrows the
address that operation 10 sets. "sum" is the CM-SUM of set 8; the
checks store the number of address bits in CM-BITS before
SEQUENCER starts.

The dictionary is nearly full by now. If something has to go, the
words of set 6 that no macro-instruction uses are candidates.`,
		Build:   "A change to forth/seq.fs: the table grows by two.",
		Checked: "64 cells holding their own number: which are below 20, the total of all, and the total of the one-bit answers.",
		Started: func() bool {
			return cmSeqStarted("MACRO>", ">RESULT", "SEQUENCER", "SELF", "CM-SEND", "CM-SUM", "CM<")() && cmCheckMoreOps() == nil
		},
		Check: cmCheckMoreOps,
	},
	{
		Key: "J", Set: 12, Title: "checkpoint: J",
		Goal: "+/ (i. 64) < 10 answers 10.",
		Explain: `A second, shorter way to say what set 11 says: a small J, written
in your Scheme, on top of your parallel variables.

A sentence is given as a quoted list, so the Lisp reader has already
split it into words and nested its parentheses:

    (j '(+/ (i. 64) < 10))

J reads from right to left. The leftmost word decides: if it is a
verb, it is applied to the value of everything to its right. If it
is a noun followed by a verb, the verb is applied to that noun and
to the value of everything to the right of the verb. A noun is a
number or a parenthesised sentence.

Three verbs are enough for the check:

    i. n       an array of the numbers 0, 1, 2, ...: every cell's
               own address. The machine has 64 cells and the check
               only asks for 64.
    x < n      an array of bits: where x is below the number n
    +/ x       the total of an array: a number

An array is a pvar. The check defines self, a 16-bit pvar in which
every cell holds its own address.

In the thesis's words, the verbs that work cell by cell are alpha
and +/ is beta.`,
		Build: `In lisp/j.scm, read after lisp/pvar.scm:

    (j sentence)`,
		Checked: "Three sentences, on three machines: +/ (i. 64) < 10, +/ (i. 64) < 7 and +/ i. 64 answer 10, 7 and 2016.",
		Started: func() bool {
			return threeReady(cmPvarPath, cmJPath) && jRun().err == nil
		},
		Check: cmCheckJ,
	},
}
