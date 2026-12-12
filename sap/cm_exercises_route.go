package main

import (
	"fmt"
	"math/rand"

	"github.com/deosjr/nand2tetris/cm"
)

// Sets 8 and 9 of the Connection Machine exercises: messages from Forth,
// and a front end on the other side of two FIFOs.

func init() {
	cm.DescribeSet(8, "pointers", "Shortest paths in a graph, the problem the thesis opens with.")
	cm.DescribeSet(9, "the front end's side of the wire", "The path-length program runs from a stream of macro-instructions; no Forth source is read after the sequencer starts.")
	cmExercises = append(cmExercises, cmRouteExercises...)
}

// ---- set 8 ----

func cmRouteLoad(extra string, more ...string) *cmLoaded {
	return cmLoad(extra, append([]string{cmForthPath, cmRoutePath}, more...)...)
}

func cmRouteStarted(words ...string) func() bool {
	return func() bool { return CM.Attach != nil && cmRouteLoad("").has(words...) }
}

// cmOffering lays a message out in a cell's memory from address 700 on:
// relative address (12 bits), cell at the destination (4), address there
// (12), data (6). It also sets the cell's router-data flag.
func cmOffering(m cm.Machine, from, to int, mem uint16, v int) {
	cmPut(m, from, 700, 12, from>>4^to>>4)
	cmPut(m, from, 712, 4, to&15)
	cmPut(m, from, 716, 12, int(mem))
	cmPut(m, from, 728, 6, v)
	m.SetFlag(from, cm.FlagRouterData, true)
}

func cmCheckPetit() error {
	l := cmRouteLoad("")
	// three cells of chip 2, each to a chip one wire away, and one all the way across
	m, err := cmMachine(4)
	if err != nil {
		return err
	}
	type msg struct{ from, to, v int }
	msgs := []msg{{32, 16*3 + 1, 41}, {35, 16*0 + 2, 42}, {40, 16*6 + 3, 43}, {16*5 + 9, 16*10 + 4, 44}}
	for _, x := range msgs {
		cmOffering(m, x.from, x.to, 800, x.v)
	}
	r := l.run(m, "700 6 CM-PETIT CM-BUSY?")
	if r.err != nil {
		return r.err
	}
	for _, x := range msgs {
		if got := cmGet(m, x.to, 800, 6); got != x.v {
			return fmt.Errorf("cell %d offered %d for cell %d; after one petit cycle cell %d holds %d at address 800", x.from, x.v, x.to, x.to, got)
		}
		if !m.Flag(x.from, cm.FlagRouterAck) {
			return fmt.Errorf("cell %d's message was delivered and its acknowledge flag is not set", x.from)
		}
	}
	if len(r.stack) != 1 || r.stack[0] != 0 {
		return fmt.Errorf("every message was delivered, and CM-BUSY? left %v, want a single zero", r.stack)
	}
	// two cells whose messages need the same single wire: one has to wait
	m, _ = cmMachine(4)
	cmOffering(m, 32, 16*3+1, 800, 41)
	cmOffering(m, 33, 16*3+2, 800, 42)
	r = l.run(m, "700 6 CM-PETIT CM-BUSY?")
	if r.err != nil {
		return r.err
	}
	if len(r.stack) != 1 || r.stack[0] == 0 {
		return fmt.Errorf("two messages need the same wire, so one is still under way after one petit cycle; CM-BUSY? left %v, want a single value that is not zero", r.stack)
	}
	return nil
}

const cmSendFields = "16 FIELD TDEST 17 FIELD TDATA 17 FIELD TRECV 1 FIELD TWHO"

func cmCheckSend() error {
	const n = 4
	l := cmRouteLoad(cmSendFields)
	q := l.run(nil, "SELF TDEST TDATA TRECV TWHO")
	if q.err != nil {
		return q.err
	}
	if len(q.stack) != 10 || q.stack[1] != 16 {
		return fmt.Errorf("SELF should be a 16-bit field; SELF TDEST TDATA TRECV TWHO left %v", q.stack)
	}
	self, dest, data, recv, who := q.stack[0], q.stack[2], q.stack[4], q.stack[6], q.stack[8]
	setup := func() (cm.Machine, error) {
		m, err := cmMachine(n)
		if err != nil {
			return nil, err
		}
		for c := 0; c < m.Cells(); c++ {
			cmPut(m, c, self, 16, c)
		}
		return m, nil
	}
	send := fmt.Sprintf("TWHO CM-WHERE TDEST TDATA %d CM-SEND", recv)

	m, err := setup()
	if err != nil {
		return err
	}
	perm := rand.New(rand.NewSource(9)).Perm(m.Cells())
	for c, d := range perm {
		cmPut(m, c, dest, 16, d)
		cmPut(m, c, data, 17, c|1<<16) // its own address, and a bit that says "something arrived"
		cmPut(m, c, who, 1, 1)
	}
	if r := l.run(m, send); r.err != nil {
		return r.err
	} else if len(r.stack) != 0 {
		return fmt.Errorf("CM-SEND left %v on the stack", r.stack)
	}
	for c, d := range perm {
		if got := cmGet(m, d, recv, 17); got != c|1<<16 {
			return fmt.Errorf("every cell sent its address to another; cell %d sent to cell %d, which received %#x, want %#x", c, d, got, c|1<<16)
		}
	}

	// sixteen senders on one chip, each to another cell of the same chip:
	// the router takes four per petit cycle and delivers them at once, so
	// only the global line can say that twelve are still waiting
	m, err = setup()
	if err != nil {
		return err
	}
	for p := 0; p < 16; p++ {
		c := 16*3 + p
		cmPut(m, c, dest, 16, 16*3+(p+5)%16)
		cmPut(m, c, data, 17, c|1<<16)
		cmPut(m, c, who, 1, 1)
	}
	if r := l.run(m, send); r.err != nil {
		return r.err
	}
	for p := 0; p < 16; p++ {
		c, d := 16*3+p, 16*3+(p+5)%16
		if got := cmGet(m, d, recv, 17); got != c|1<<16 {
			return fmt.Errorf("the sixteen cells of chip 3 each sent to another cell of the same chip; cell %d sent to cell %d, which received %#x, want %#x. A router takes at most four messages from its cells in one petit cycle", c, d, got, c|1<<16)
		}
	}

	// only the context sends
	m, err = setup()
	if err != nil {
		return err
	}
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, dest, 16, 5)
		cmPut(m, c, data, 17, 1<<16)
	}
	cmPut(m, 99, who, 1, 1)
	cmPut(m, 99, dest, 16, 123)
	if r := l.run(m, send); r.err != nil {
		return r.err
	}
	if cmGet(m, 123, recv, 17) != 1<<16 || cmGet(m, 5, recv, 17) != 0 {
		return fmt.Errorf("only cell 99 was in the context, sending to cell 123; cell 123 holds %#x and cell 5 (where the others point) holds %#x", cmGet(m, 123, recv, 17), cmGet(m, 5, recv, 17))
	}
	return nil
}

// cmGraph is a random graph with two edges out of every vertex, and the
// distance of every vertex from vertex 3 (-1 if it cannot be reached).
func cmGraph(cells int, seed int64) (e1, e2, dist []int) {
	rng := rand.New(rand.NewSource(seed))
	e1, e2, dist = make([]int, cells), make([]int, cells), make([]int, cells)
	for i := range e1 {
		e1[i], e2[i], dist[i] = rng.Intn(cells), rng.Intn(cells), -1
	}
	dist[3] = 0
	for q := []int{3}; len(q) > 0; q = q[1:] {
		for _, to := range []int{e1[q[0]], e2[q[0]]} {
			if dist[to] < 0 {
				dist[to] = dist[q[0]] + 1
				q = append(q, to)
			}
		}
	}
	return
}

type cmPathAt struct{ p1, p2, label, has, front uint16 }

func cmLoadGraph(m cm.Machine, f cmPathAt, e1, e2 []int) {
	for c := range e1 {
		cmPut(m, c, f.p1, 16, e1[c])
		cmPut(m, c, f.p2, 16, e2[c])
	}
	cmPut(m, 3, f.has, 1, 1)
	cmPut(m, 3, f.front, 1, 1)
}

func cmCheckLabels(m cm.Machine, f cmPathAt, dist []int) error {
	for c, d := range dist {
		has := cmGet(m, c, f.has, 1) == 1
		switch {
		case has && d < 0:
			return fmt.Errorf("cell %d cannot be reached from cell 3 and is marked as labelled", c)
		case !has && d >= 0:
			return fmt.Errorf("cell %d is %d steps from cell 3 and has no label", c, d)
		case has && cmGet(m, c, f.label, 8) != d:
			return fmt.Errorf("cell %d is labelled %d and is %d steps from cell 3", c, cmGet(m, c, f.label, 8), d)
		}
	}
	return nil
}

func cmCheckPath() error {
	const n = 4
	l := cmRouteLoad("", cmPathPath)
	q := l.run(nil, "SELF P1 P2 LABEL HAS FRONT")
	if q.err != nil {
		return q.err
	}
	if len(q.stack) != 12 || q.stack[3] != 16 || q.stack[5] != 16 || q.stack[7] < 8 || q.stack[9] != 1 || q.stack[11] != 1 {
		return fmt.Errorf("want P1 and P2 16 bits wide, LABEL at least 8, HAS and FRONT one bit; SELF P1 P2 LABEL HAS FRONT left %v", q.stack)
	}
	m, err := cmMachine(n)
	if err != nil {
		return err
	}
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, q.stack[0], 16, c)
	}
	f := cmPathAt{q.stack[2], q.stack[4], q.stack[6], q.stack[8], q.stack[10]}
	e1, e2, dist := cmGraph(m.Cells(), 21)
	cmLoadGraph(m, f, e1, e2)
	before := m.Cycles()
	r := l.run(m, "WAVE")
	if r.err != nil {
		return r.err
	}
	if err := cmCheckLabels(m, f, dist); err != nil {
		return err
	}
	reached, far := 0, 0
	for _, d := range dist {
		if d >= 0 {
			reached++
		}
		if d > far {
			far = d
		}
	}
	cmNote = fmt.Sprintf("%d of %d cells reached, the farthest in %d steps; %d nano-instructions", reached, m.Cells(), far, (m.Cycles()-before)/3)
	return nil
}

func cmCheckSum() error {
	const n = 4
	l := cmRouteLoad("16 FIELD TSUM")
	q := l.run(nil, "SELF TSUM")
	if q.err != nil {
		return q.err
	}
	m, err := cmMachine(n)
	if err != nil {
		return err
	}
	rng := rand.New(rand.NewSource(4))
	want := 0
	for c := 0; c < m.Cells(); c++ {
		v := rng.Intn(200)
		want += v
		cmPut(m, c, q.stack[0], 16, c)
		cmPut(m, c, q.stack[2], 16, v)
	}
	r := l.run(m, fmt.Sprintf("%d CM-BITS ! TSUM CM-SUM", n+4))
	if r.err != nil {
		return r.err
	}
	if len(r.stack) != 1 || int(r.stack[0]) != want {
		return fmt.Errorf("256 cells hold numbers that add up to %d; CM-SUM left %v", want, r.stack)
	}
	return nil
}

// ---- set 9 ----

func cmSeqLoad(extra string) *cmLoaded {
	return cmRouteLoad(extra, cmSeqPath)
}

func cmSeqStarted(words ...string) func() bool {
	return func() bool {
		return CM.Attach != nil && CM.AttachFIFOs != nil && cmSeqLoad("").has(words...)
	}
}

func cmCheckMacro() error {
	l := cmSeqLoad("")
	// three words that arrive late and far apart
	sent, tick := 0, 0
	words := []uint16{11, 2222, 33}
	r := l.runWith(nil, "MACRO> MACRO> MACRO>", func(put func(uint16), take func() (uint16, bool)) func() {
		return func() {
			tick++
			if sent < len(words) && tick == 20000*(sent+1) {
				put(words[sent])
				sent++
			}
		}
	})
	if r.err != nil {
		return r.err
	}
	if fmt.Sprint(r.stack) != fmt.Sprint(words) {
		return fmt.Errorf("the words 11, 2222 and 33 were put in the queue 20,000 ticks apart; three MACRO> left %v", r.stack)
	}
	return nil
}

func cmCheckResult() error {
	l := cmSeqLoad("")
	var got []uint16
	var takeFn func() (uint16, bool)
	r := l.runWith(nil, "1234 >RESULT 77 >RESULT", func(put func(uint16), take func() (uint16, bool)) func() {
		takeFn = take
		return nil
	})
	if r.err != nil {
		return r.err
	}
	for i := 0; i < 5; i++ {
		if w, ok := takeFn(); ok {
			got = append(got, w)
		}
	}
	if fmt.Sprint(got) != "[1234 77]" {
		return fmt.Errorf("1234 >RESULT 77 >RESULT: the far end of the answer queue gave %v, want [1234 77]", got)
	}
	if len(r.stack) != 0 {
		return fmt.Errorf(">RESULT left %v on the stack", r.stack)
	}
	return nil
}

// The macro-instructions of set 9. Each is four words: this number, then
// a, b and len.
const (
	cmOpMove       = iota + 1 // field a := field b
	cmOpAdd                   // field a += field b
	cmOpAnd                   // field a &= field b
	cmOpNot                   // field a := not field a
	cmOpConst                 // field a := the number b
	cmOpWhere                 // context := the one-bit field a
	cmOpEverywhere            // context := every cell
	cmOpAny                   // answer: is the one-bit field a set in the context?
	cmOpSend                  // send field b to the cells whose addresses are in field a
	cmOpAt                    // where a send puts its data: memory address a
	cmOpRead                  // answer: the field at address b, len bits, of cell a
)

// cmFrontEnd runs a front-end program beside the SAP3. The program calls
// ins to queue a macro-instruction and ask to wait for an answer.
func cmFrontEnd(program func(ins func(op, a, b, n int), ask func() uint16)) (front cmFront, macros *int) {
	macros = new(int)
	return func(put func(uint16), take func() (uint16, bool)) func() {
		answers, idle := make(chan uint16), make(chan struct{})
		done := false
		go func() {
			program(func(op, a, b, n int) {
				put(uint16(op))
				put(uint16(a))
				put(uint16(b))
				put(uint16(n))
				*macros++
			}, func() uint16 { idle <- struct{}{}; return <-answers })
			put(0) // stop
			done = true
			idle <- struct{}{}
		}()
		<-idle
		return func() {
			if done {
				return
			}
			if w, ok := take(); ok {
				answers <- w
				<-idle
			}
		}
	}, macros
}

func cmCheckSequencer() error {
	l := cmSeqLoad("")
	m, err := cmMachine(2)
	if err != nil {
		return err
	}
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, 1200, 1, c&1) // odd cells
		cmPut(m, c, 1210, 8, c)
	}
	var sum, any1, any2 uint16
	front, _ := cmFrontEnd(func(ins func(op, a, b, n int), ask func() uint16) {
		ins(cmOpEverywhere, 0, 0, 0)
		ins(cmOpConst, 1100, 5, 8)
		ins(cmOpConst, 1110, 7, 8)
		ins(cmOpAdd, 1100, 1110, 8) // 12 everywhere
		ins(cmOpWhere, 1200, 0, 0)
		ins(cmOpMove, 1100, 1210, 8) // odd cells: their own number
		ins(cmOpAny, 1200, 0, 0)
		any1 = ask()
		ins(cmOpNot, 1200, 0, 1)
		ins(cmOpAnd, 1200, 1100, 1) // in the odd cells: 0; they are the context
		ins(cmOpAny, 1200, 0, 0)
		any2 = ask()
		ins(cmOpRead, 9, 1100, 8)
		sum = ask()
	})
	r := l.runWith(m, "SEQUENCER", front)
	if r.err != nil {
		return r.err
	}
	for c := 0; c < m.Cells(); c++ {
		want := 12
		if c&1 == 1 {
			want = c
		}
		if got := cmGet(m, c, 1100, 8); got != want {
			return fmt.Errorf("after constant, constant, add everywhere and a move in the odd cells, cell %d holds %d, want %d", c, got, want)
		}
	}
	if any1 == 0 || any2 != 0 || sum != 9 {
		return fmt.Errorf("answers: \"any\" on a bit set in the context gave %d (want not zero), \"any\" after clearing it gave %d (want 0), \"read\" of cell 9 gave %d (want 9)", any1, any2, sum)
	}
	return nil
}

func cmCheckFrontEnd() error {
	const n = 4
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
	}
	// the front end hands out memory itself, well away from the sequencer's own fields
	f := cmPathAt{p1: 1024, p2: 1040, label: 1056, has: 1064, front: 1065}
	const got, oneb = 1066, 1067
	e1, e2, dist := cmGraph(m.Cells(), 21)
	cmLoadGraph(m, f, e1, e2)
	rounds := 0
	front, macros := cmFrontEnd(func(ins func(op, a, b, n int), ask func() uint16) {
		ins(cmOpEverywhere, 0, 0, 0)
		ins(cmOpConst, oneb, 1, 1)
		ins(cmOpAt, got, 0, 0)
		for {
			ins(cmOpEverywhere, 0, 0, 0)
			ins(cmOpAny, int(f.front), 0, 0)
			if ask() == 0 {
				return
			}
			rounds++
			ins(cmOpConst, got, 0, 1)
			ins(cmOpWhere, int(f.front), 0, 0)
			ins(cmOpSend, int(f.p1), oneb, 1)
			ins(cmOpSend, int(f.p2), oneb, 1)
			ins(cmOpEverywhere, 0, 0, 0)
			ins(cmOpMove, int(f.front), int(f.has), 1)
			ins(cmOpNot, int(f.front), 0, 1)
			ins(cmOpAnd, int(f.front), got, 1)
			ins(cmOpWhere, int(f.front), 0, 0)
			ins(cmOpConst, int(f.label), rounds, 8)
			ins(cmOpConst, int(f.has), 1, 1)
		}
	})
	before := m.Cycles()
	r := l.runWith(m, "SEQUENCER", front)
	if r.err != nil {
		return r.err
	}
	if err := cmCheckLabels(m, f, dist); err != nil {
		return err
	}
	cmNote = fmt.Sprintf("%d macro-instructions became %d nano-instructions, in %d rounds", *macros, (m.Cycles()-before)/3, rounds)
	return nil
}

var cmRouteExercises = []cm.Exercise{
	// ------------------------------------------------------------ set 8
	{
		Key: "PETIT", Set: 8, Title: "the router joins the device",
		Goal: "Forth runs one petit cycle and can tell whether messages are still under way.",
		Explain: `Set 7 of ../cm built a router network that works on a cell machine.
Now the SAP3 gets to drive it.

Your device makes a router for its machine when it is attached
(cm.Built.NewRouter) and lets Forth do two things: run a petit cycle,
and read whether the network is busy.

A petit cycle here is the Offer of set 7 followed by its Cycle. Offer
needs to know where in the cells' memory the outgoing messages lie.
For the Forth side that is fixed: one run of memory, starting at an
address the program chooses, holding

    12 bits   relative address of the destination router
     4 bits   which cell there
    12 bits   which memory address there
    len bits  the data

so CM-PETIT takes that address and the length of the data.`,
		Build: `More ports on your device, and in forth/route.fs:

    CM-PETIT ( addr len -- )
    CM-BUSY? ( -- flag )

forth/route.fs is read after forth/cm.fs.`,
		Checked: "Four cells with messages ready and their router-data flags set: one petit cycle delivers all four and the network is idle. Then two messages for one wire: after one petit cycle it is busy.",
		Started: cmRouteStarted("CM-PETIT", "CM-BUSY?"),
		Check:   cmCheckPetit,
	},
	{
		Key: "SEND", Set: 8, Title: "CM-SEND: following a pointer",
		Goal: "Every cell of the context sends a field to the cell whose address it holds.",
		Explain: `The SendAll of set 7, in Forth. A cell holds the address of another
cell in a 16-bit field. CM-SEND makes every cell of the context send a
field of data there, to be OR-ed in at a memory address you give.

It has to build the message in each sender's memory, and for the
relative address a cell needs to know its own. That is one more
field, SELF, 16 bits, which the checks fill in for you: cell number c
holds c. (On the real machine the host would do that once, at the
start.)

Then: ask, run a petit cycle, see who was served, and go on until
nobody is waiting and nothing is under way.

The senders are the context. Keep in mind that building the message
uses your own field words, which also look at the context.`,
		Build: `In forth/route.fs:

    SELF ( -- addr 16 )       a field
    CM-SEND ( dest 16 data len at -- )

dest is the field of destination addresses, data the field to send,
at the memory address in the destination where it lands.`,
		Checked: "256 cells each send their own address to a cell of a random rearrangement. Then one sender among cells that all hold a destination.",
		Hint: `Keep a one-bit field "still to send", loaded from the context. Before
each petit cycle copy it to the router-data flag. After it, clear it
where the acknowledge flag is set, and let that same instruction put
it on the global line.`,
		Started: cmRouteStarted("SELF", "CM-SEND"),
		Check:   cmCheckSend,
	},
	{
		Key: "PATH", Set: 8, Title: "checkpoint: path length",
		Goal: "Every cell learns how many steps it is from the start.",
		Explain: `The problem Hillis opens the thesis with. Each cell is a vertex of a
graph and holds the addresses of two others in the fields P1 and P2:
its edges. One cell is the start. Label every cell with the length of
the shortest path from the start to it.

On an ordinary computer this is a breadth-first search with a queue.
Here it is a wave. In round r, the cells that were labelled in the
round before each send one bit along both of their edges. A cell that
receives a bit and has no label yet takes the label r, and is part of
the wave in the next round. When a round labels nobody, it is over.

All the messages of a round say the same thing, "you have been
reached", so it does not matter that the router ORs them together.

The check fills in the graph. HAS marks the cells that have a label
and FRONT the cells labelled in the last round; at the start both are
set in the starting cell only, whose LABEL is 0. Cells that cannot be
reached must end without a label.`,
		Build: `In forth/path.fs, read after forth/route.fs:

    P1 P2 ( -- addr 16 )       the two edges of each cell
    LABEL ( -- addr len )      at least 8 bits
    HAS FRONT ( -- addr 1 )
    WAVE ( -- )`,
		Checked: "A random graph on 256 cells, against an ordinary breadth-first search.",
		Started: func() bool {
			return CM.Attach != nil && cmRouteLoad("", cmPathPath).has("P1", "P2", "LABEL", "HAS", "FRONT", "WAVE")
		},
		Check: cmCheckPath,
	},
	{
		Key: "SUM", Set: 8, Title: "adding up over all cells",
		Goal: "The total of a field over every cell, in as many rounds as an address has bits.",
		Explain: `The global line can say whether any cell has a bit set. It cannot
add. A total needs the cells to pass numbers to each other.

Do it one address bit at a time. In round k, every cell whose address
has bit k set sends its number to the cell whose address is the same
except that bit k is clear; that cell adds what it receives to its
own. After round k, the cells with bit k set have handed their share
on and take no further part. After the last round the whole total is
in cell 0.

256 cells take eight rounds; 65,536 would take sixteen. This is what
the thesis calls beta, a reduction, and within a round no two
messages go to the same cell.

The number of address bits depends on the size of the machine, which
Forth does not know. The check stores it in the variable CM-BITS.

The field you are given may be used up.`,
		Build: `In forth/route.fs:

    CM-BITS                   a variable
    CM-SUM ( addr len -- n )  the total, on the stack`,
		Checked: "256 cells with random numbers below 200 in a 16-bit field.",
		Hint: `Each round needs a destination field: SELF with bit k cleared. It
also needs to know who still takes part.`,
		Started: cmRouteStarted("CM-BITS", "CM-SUM"),
		Check:   cmCheckSum,
	},

	// ------------------------------------------------------------ set 9
	{
		Key: "MACRO", Set: 9, Title: "a queue of words, and waiting for one",
		Goal: "The SAP3 takes words from a queue that someone else fills, and waits when it is empty.",
		Explain: `Until now you were the host: you typed Forth, and Forth was the
sequencer. In the real machine the host was another computer, and it
did not send Forth. It sent macro-instructions, a few numbers each,
through a queue; answers came back through a second queue. The two
machines ran at their own speeds, and the queues were what let them.

This exercise is the queue going in. It has two ends. The far end
puts words in. The SAP3's end is two input ports: one shows the word
at the front and moves on when it is read, the other says whether
there is a word at all.

That second port matters. A read from an empty queue returns
something, and the SAP3 cannot tell that it is not a word. So MACRO>
first waits until the queue says it is not empty.`,
		Build: `In a Go file of your own, the queues, registered as

    CM.AttachFIFOs = func(cpu *SAP3) (put func(uint16),
                                      take func() (uint16, bool))

(see cm_given.go). In forth/seq.fs, read after forth/route.fs:

    MACRO> ( -- w )      wait for a word, take it`,
		Checked: "Three words put in the queue 20,000 clock ticks apart; three MACRO> must leave exactly those.",
		Started: cmSeqStarted("MACRO>"),
		Check:   cmCheckMacro,
	},
	{
		Key: "RESULT", Set: 9, Title: "the queue back",
		Goal: "The SAP3 sends an answer to whoever is at the other end.",
		Explain: `The second queue, in the other direction. An output port on the SAP3
puts a word in; the far end takes words out, and is told when there
is none.`,
		Build: `In forth/seq.fs:

    >RESULT ( w -- )`,
		Checked: "Two words sent; the far end takes exactly those two, in order.",
		Started: cmSeqStarted("MACRO>", ">RESULT"),
		Check:   cmCheckResult,
	},
	{
		Key: "SEQUENCER", Set: 9, Title: "the sequencer loop",
		Goal: "A loop that reads macro-instructions and carries them out, in place of the Forth prompt.",
		Explain: `A macro-instruction is four words: a number that says which
operation, then three operands. The thesis's example is "add, the
field at 2000, the field at 1000, 8 bits". The sequencer reads four
words, finds the Forth word for the operation, runs it, and reads the
next four. Operation 0 means stop.

The operations, with their operands a, b and len:

     1  move        field a := field b            (both len bits)
     2  add         field a += field b
     3  and         field a &= field b
     4  not         field a := not field a
     5  const       field a := the number b
     6  where       context := the one-bit field a
     7  everywhere  context := every cell
     8  any         answer: is the one-bit field a set anywhere
                    in the context? (zero or not zero)
     9  send        send field b (len bits) to the cells whose
                    addresses are in the 16-bit field a
    10  at          where a send puts its data: memory address a
    11  read        answer: the field at address b, len bits,
                    of cell number a

A send needs four operands and a macro-instruction has room for
three, which is why 10 exists.

Fields are plain addresses now. Handing out memory has moved to the
front end, which keeps away from the sequencer's own fields by using
addresses from 1024 up.

A table of execution tokens, indexed by the operation number, keeps
the loop short.`,
		Build: `In forth/seq.fs:

    SEQUENCER ( -- )     until operation 0`,
		Checked: "A short stream on 64 cells that uses const, add, where, move, not, and, any and read, and checks both the cells and the three answers.",
		Hint:    "' gives you a word's execution token and EXECUTE runs it.",
		Started: cmSeqStarted("MACRO>", ">RESULT", "SEQUENCER"),
		Check:   cmCheckSequencer,
	},
	{
		Key: "FRONTEND", Set: 9, Title: "checkpoint: path length from a stream",
		Goal: "The wave of set 8, driven by a front end that sends nothing but macro-instructions.",
		Explain: `Nothing new to build. The check plays front end. It sends the
macro-instructions for the path-length wave, and after each round
asks "any?" and decides from the answer whether to go on. No Forth
source reaches the SAP3 after the word SEQUENCER.

This is the arrangement of the real machine with one box still
missing: the front end is a Go program. Set 10 builds a computer to
take its place.`,
		Build:   "Nothing.",
		Checked: "The same graph as in set 8, the same labels.",
		Started: cmSeqStarted("MACRO>", ">RESULT", "SEQUENCER", "SELF", "CM-SEND"),
		Check:   cmCheckFrontEnd,
	},
}
