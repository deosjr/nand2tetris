package main

import (
	"fmt"
	"math/rand"
	"os"
	"strings"

	"github.com/deosjr/nand2tetris/cm"
)

// ---- running Forth against a cell machine ----

type cmLoaded struct {
	s       *Scenario
	image   [4096]uint16
	words   map[string]bool
	problem string
}

var cmLoads = map[string]*cmLoaded{}

// cmLoad boots a SAP3 with the prelude, feeds it the files and the extra
// text, and keeps the memory it leaves behind, so that every check can
// start from there instead of compiling the Forth again.
func cmLoad(extra string, paths ...string) *cmLoaded {
	key := strings.Join(paths, "+") + "|" + extra
	if l, ok := cmLoads[key]; ok {
		return l
	}
	l := &cmLoaded{words: map[string]bool{}}
	cmLoads[key] = l
	var text strings.Builder
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			l.problem = "there is no file " + p
			return l
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "\\") {
				text.WriteString(line + "\n")
			}
		}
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
	var m cm.Machine
	if cm.Built.NewMachine != nil {
		m, _ = cm.Built.NewMachine(2).(cm.Machine)
	}
	run := cmBoot(s, *img, text.String()+extra+"\n", m, nil)
	if run.err != nil {
		l.problem = strings.Join(paths, " and ") + " did not load cleanly: " + run.err.Error()
	}
	l.image = run.mem
	head := s.Labels[s.Forth.HeadLabel]
	for _, d := range walkDictionary(&l.image, l.image[head], s.Labels[s.Forth.DocolLabel]) {
		l.words[d.Name] = true
	}
	return l
}

func (l *cmLoaded) has(words ...string) bool {
	for _, w := range words {
		if !l.words[w] {
			return false
		}
	}
	return true
}

type cmRunResult struct {
	stack []uint16
	out   string
	ticks int
	mem   [4096]uint16
	err   error
}

// cmFront is the other side of the two FIFOs of set 9: given their far
// ends, it returns something to do on every clock tick.
type cmFront func(put func(uint16), take func() (uint16, bool)) (each func())

// cmBoot starts a SAP3 from a memory image with input on its token tape
// and your device attached to m, and runs it until it halts.
func cmBoot(s *Scenario, image [4096]uint16, input string, m cm.Machine, front cmFront) (r cmRunResult) {
	local := *s
	local.Program = image
	local.Prelude = nil
	local.Input = input
	const sentinel = uint16(0xDEAD)
	local.Program[s.Forth.ErrFlag] = sentinel
	bm := local.bootLoaded()
	if m != nil && CM.Attach != nil {
		CM.Attach(bm.cpu, m)
	}
	var each func()
	if front != nil && CM.AttachFIFOs != nil {
		each = front(CM.AttachFIFOs(bm.cpu))
	}
	for !bm.cpu.Halted() {
		if each != nil {
			each()
		}
		if r.ticks++; r.ticks > cmTickCap {
			r.err = fmt.Errorf("no halt after %d ticks: a loop that does not end?", cmTickCap)
			break
		}
		if err := safeTick(bm); err != nil {
			r.err = err
			break
		}
	}
	r.mem = bm.cpu.RAM.mem
	r.out = outputText(bm.output.tape)
	if r.err != nil {
		return r
	}
	switch ef := r.mem[s.Forth.ErrFlag]; {
	case ef == sentinel:
		r.err = fmt.Errorf("the SAP3 halted somewhere other than the end of the input")
	case ef != 0:
		r.err = fmt.Errorf("Forth reported %d error(s), such as a word it does not know (it printed %q)", ef, r.out)
	}
	sp := bm.cpu.X[s.Forth.SPReg].Out()
	if sp >= s.Forth.DSBase && sp <= s.Forth.DSBase+0x100 {
		r.stack = append(r.stack, r.mem[s.Forth.DSBase:sp]...)
	}
	return r
}

func (l *cmLoaded) run(m cm.Machine, input string) cmRunResult {
	return l.runWith(m, input, nil)
}

func (l *cmLoaded) runWith(m cm.Machine, input string, front cmFront) cmRunResult {
	if l.problem != "" {
		return cmRunResult{err: fmt.Errorf("%s", l.problem)}
	}
	r := cmBoot(l.s, l.image, input+"\n", m, front)
	if r.err != nil {
		r.err = fmt.Errorf("running %q: %w", input, r.err)
	}
	return r
}

func cmMachine(n int) (cm.Machine, error) {
	if cm.Built.NewMachine == nil {
		return nil, fmt.Errorf("there is no machine yet: sets 1 and 2 in ../cm come first")
	}
	m, ok := cm.Built.NewMachine(n).(cm.Machine)
	if !ok {
		return nil, fmt.Errorf("the machine in ../cm does not have every method of cm.Machine yet (set 2)")
	}
	return m, nil
}

func cmPut(m cm.Machine, cell int, addr, n uint16, v int) {
	for i := uint16(0); i < n; i++ {
		m.Poke(cell, addr+i, v>>i&1 == 1)
	}
}
func cmGet(m cm.Machine, cell int, addr, n uint16) (v int) {
	for i := uint16(0); i < n; i++ {
		if m.Peek(cell, addr+i) {
			v |= 1 << i
		}
	}
	return
}

func cmStarted(words ...string) func() bool {
	return func() bool { return CM.Attach != nil && cmLoad("", cmForthPath).has(words...) }
}

// ---- set 5 ----

// the eight instructions of table 4.2, as Forth
func table42() string {
	var b strings.Builder
	for i := 0; i < 8; i++ {
		flags := 1 + 16*1 + 256*15 // read flag 1, write flag 1, condition: the zero flag is 0
		if i == 0 {
			flags = 15 + 16*1 + 256*15 // no carry yet: read the zero flag
		}
		b.WriteString(fmt.Sprintf("%d %d %d %d NANO\n", 2000+i, 1000+i, flags, 0x96+256*0xE8))
	}
	return b.String()
}

func cmCheckNano() error {
	m, err := cmMachine(2)
	if err != nil {
		return err
	}
	rng := rand.New(rand.NewSource(1))
	as, bs := make([]int, m.Cells()), make([]int, m.Cells())
	for c := range as {
		as[c], bs[c] = rng.Intn(256), rng.Intn(256)
		cmPut(m, c, 2000, 8, as[c])
		cmPut(m, c, 1000, 8, bs[c])
	}
	before := m.Cycles()
	if r := cmLoad("", cmForthPath).run(m, table42()); r.err != nil {
		return r.err
	}
	if n := (m.Cycles() - before) / 3; n != 8 {
		return fmt.Errorf("eight NANO lines made the machine run %d nano-instructions", n)
	}
	for c := range as {
		if got := cmGet(m, c, 2000, 8); got != (as[c]+bs[c])&255 {
			return fmt.Errorf("cell %d: %d + %d gave %d", c, as[c], bs[c], got)
		}
	}
	return nil
}

func cmCheckGlobal() error {
	m, err := cmMachine(2)
	if err != nil {
		return err
	}
	l := cmLoad("", cmForthPath)
	// for everybody, nothing stored; flag table all ones, then all zeros
	for _, c := range []struct {
		tables int
		want   bool
	}{{0xF0 + 256*0xFF, true}, {0xF0, false}} {
		r := l.run(m, fmt.Sprintf("0 0 4095 %d NANO GLOBAL?", c.tables))
		if r.err != nil {
			return r.err
		}
		if len(r.stack) != 1 || (r.stack[0] != 0) != c.want {
			return fmt.Errorf("after an instruction whose flag result is %v in every cell, GLOBAL? left %v on the stack; want one value, %s", c.want, r.stack, map[bool]string{true: "not zero", false: "zero"}[c.want])
		}
	}
	return nil
}

func cmCheckCell() error {
	m, err := cmMachine(2)
	if err != nil {
		return err
	}
	l := cmLoad("", cmForthPath)
	cmPut(m, 5, 100, 8, 77)
	cmPut(m, 6, 100, 8, 255)
	cmPut(m, 40, 3000, 12, 2749)
	r := l.run(m, "5 100 8 CELL@ 40 3000 12 CELL@ 200 9 300 10 CELL!")
	if r.err != nil {
		return r.err
	}
	if len(r.stack) != 2 || r.stack[0] != 77 || r.stack[1] != 2749 {
		return fmt.Errorf("cell 5 holds 77 in 8 bits at 100 and cell 40 holds 2749 in 12 bits at 3000; the two CELL@ left %v", r.stack)
	}
	if got := cmGet(m, 9, 300, 10); got != 200 {
		return fmt.Errorf("200 9 300 10 CELL! left %d in cell 9", got)
	}
	if cmGet(m, 8, 300, 10) != 0 || cmGet(m, 10, 300, 10) != 0 || cmGet(m, 9, 310, 4) != 0 {
		return fmt.Errorf("CELL! wrote outside the field of the one cell it was given")
	}
	return nil
}

func cmCheckAddForth() error {
	m, err := cmMachine(2)
	if err != nil {
		return err
	}
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, 2000, 8, c*3)
		cmPut(m, c, 1000, 8, 100)
	}
	r := cmLoad("", cmForthPath).run(m, table42()+"7 2000 8 CELL@ 60 2000 8 CELL@")
	if r.err != nil {
		return r.err
	}
	if len(r.stack) != 2 || r.stack[0] != 121 || r.stack[1] != (180+100)&255 {
		return fmt.Errorf("cells 7 and 60 held 21 and 180, and 100 was added to each; read back: %v, want [121 24]", r.stack)
	}
	return nil
}

// ---- set 6 ----

const cmOpFields = "12 FIELD OPA 12 FIELD OPB 12 FIELD OPD 1 FIELD OPC"

type cmOp struct {
	forth string
	want  func(x, y int) int
}

// cmCheckOps is the Forth twin of the check in ../cm: two 12-bit fields
// with random numbers, an operation into a third, a random context.
func cmCheckOps(ops ...cmOp) error {
	l := cmLoad(cmOpFields, cmForthPath)
	q := l.run(nil, "OPA OPB OPD OPC")
	if q.err != nil {
		return q.err
	}
	if len(q.stack) != 8 {
		return fmt.Errorf("four fields should leave eight numbers (address and length each), not %v", q.stack)
	}
	a, b, d, ctx := q.stack[0], q.stack[2], q.stack[4], q.stack[6]
	const mask = 4095
	rng := rand.New(rand.NewSource(3))
	for _, op := range ops {
		m, err := cmMachine(2)
		if err != nil {
			return err
		}
		xs, ys, in := make([]int, m.Cells()), make([]int, m.Cells()), make([]bool, m.Cells())
		for c := range xs {
			xs[c], ys[c], in[c] = rng.Intn(mask+1), rng.Intn(mask+1), rng.Intn(4) != 0
			if rng.Intn(8) == 0 {
				ys[c] = xs[c]
			}
			cmPut(m, c, a, 12, xs[c])
			cmPut(m, c, b, 12, ys[c])
			cmPut(m, c, d, 12, 0xABC)
			if in[c] {
				cmPut(m, c, ctx, 1, 1)
			}
		}
		if r := l.run(m, "OPC CM-WHERE "+op.forth); r.err != nil {
			return r.err
		} else if len(r.stack) != 0 {
			return fmt.Errorf("%q left %v on the stack", op.forth, r.stack)
		}
		for c := range xs {
			want := 0xABC
			if in[c] {
				want = op.want(xs[c], ys[c]) & mask
			}
			if got := cmGet(m, c, d, 12); got != want {
				where := "in the context"
				if !in[c] {
					where = "outside the context, so OPD should be untouched"
				}
				return fmt.Errorf("%q with OPA, OPB, OPD three 12-bit fields: cell %d (%s) has OPA=%d, OPB=%d and ended with OPD=%d, want %d", op.forth, c, where, xs[c], ys[c], got, want)
			}
			if cmGet(m, c, a, 12) != xs[c] || cmGet(m, c, b, 12) != ys[c] {
				return fmt.Errorf("%q changed one of its operands in cell %d", op.forth, c)
			}
		}
	}
	return nil
}

func cmB2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func cmCheckField() error {
	l := cmLoad("", cmForthPath)
	base := l.run(nil, "1 FIELD PROBE PROBE")
	if base.err != nil {
		return base.err
	}
	if len(base.stack) != 2 || base.stack[1] != 1 {
		return fmt.Errorf("1 FIELD PROBE PROBE left %v, want an address and the length 1", base.stack)
	}
	at := base.stack[0]
	r := l.run(nil, "8 FIELD FX 4 FIELD FY 1 FIELD FZ FX FY FZ")
	if r.err != nil {
		return r.err
	}
	want := []uint16{at, 8, at + 8, 4, at + 12, 1}
	if fmt.Sprint(r.stack) != fmt.Sprint(want) {
		return fmt.Errorf("8 FIELD FX 4 FIELD FY 1 FIELD FZ FX FY FZ left %v, want %v: each field starts where the one before ended", r.stack, want)
	}
	return nil
}

func cmCheckContext() error {
	return cmCheckOps(
		cmOp{"OPD 1234 CM-CONST", func(x, y int) int { return 1234 }},
		cmOp{"OPD 0 CM-CONST", func(x, y int) int { return 0 }},
		cmOp{"CM-EVERYWHERE OPC CM-WHERE OPD 4095 CM-CONST", func(x, y int) int { return 4095 }},
	)
}

func cmCheckBitwise() error {
	return cmCheckOps(
		cmOp{"OPD OPA CM-MOVE", func(x, y int) int { return x }},
		cmOp{"OPD OPA CM-MOVE OPD CM-NOT", func(x, y int) int { return ^x }},
		cmOp{"OPD OPA CM-MOVE OPD OPB CM-AND", func(x, y int) int { return x & y }},
		cmOp{"OPD OPA CM-MOVE OPD OPB CM-OR", func(x, y int) int { return x | y }},
		cmOp{"OPD OPA CM-MOVE OPD OPB CM-XOR", func(x, y int) int { return x ^ y }},
	)
}

func cmCheckArith() error {
	return cmCheckOps(
		cmOp{"OPD OPA CM-MOVE OPD OPB CM+", func(x, y int) int { return x + y }},
		cmOp{"OPD OPA CM-MOVE OPD OPB CM-", func(x, y int) int { return x - y }},
		cmOp{"OPD OPA CM-MOVE OPD OPB DROP 5 CM+", func(x, y int) int { return x + y&31 }},
	)
}

func cmCheckCompare() error {
	return cmCheckOps(
		cmOp{"OPD 0 CM-CONST OPD DROP 1 OPA OPB CM=", func(x, y int) int { return cmB2i(x == y) }},
		cmOp{"OPD 0 CM-CONST OPD DROP 1 OPA OPB CM<", func(x, y int) int { return cmB2i(x < y) }},
	)
}

func cmCheckShift() error {
	return cmCheckOps(
		cmOp{"OPD OPA CM-MOVE OPD CM-SHL", func(x, y int) int { return x << 1 }},
		cmOp{"OPD OPA CM-MOVE OPD CM-SHR", func(x, y int) int { return x >> 1 }},
	)
}

func cmCheckAny() error {
	l := cmLoad(cmOpFields, cmForthPath)
	q := l.run(nil, "OPC OPA")
	if q.err != nil {
		return q.err
	}
	ctx, bitAt := q.stack[0], q.stack[2]
	m, err := cmMachine(2)
	if err != nil {
		return err
	}
	ask := func(input string, want bool, what string) error {
		r := l.run(m, input)
		if r.err != nil {
			return r.err
		}
		if len(r.stack) != 1 || (r.stack[0] != 0) != want {
			return fmt.Errorf("%s: %q left %v, want one value, %s", what, input, r.stack, map[bool]string{true: "not zero", false: "zero"}[want])
		}
		return nil
	}
	one := "OPA DROP 1 CM-ANY?"
	if err := ask("CM-EVERYWHERE "+one, false, "the bit is 0 in every cell"); err != nil {
		return err
	}
	m.Poke(50, bitAt, true)
	if err := ask("CM-EVERYWHERE "+one, true, "the bit is 1 in cell 50"); err != nil {
		return err
	}
	m.Poke(3, ctx, true)
	return ask("OPC CM-WHERE "+one, false, "the bit is 1 in cell 50 only, and the context is cell 3 only")
}

var cmCompass = []struct {
	dir    int
	name   string
	dx, dy int
}{{cm.North, "north", 0, -1}, {cm.East, "east", 1, 0}, {cm.West, "west", -1, 0}, {cm.South, "south", 0, 1}}

func cmCheckNewsShift() error {
	const n = 4
	l := cmLoad("5 FIELD NSRC 5 FIELD NDST", cmForthPath)
	q := l.run(nil, "NSRC NDST")
	if q.err != nil {
		return q.err
	}
	src, dst := q.stack[0], q.stack[2]
	side := cm.GridSide(n)
	rng := rand.New(rand.NewSource(9))
	for _, d := range cmCompass {
		m, err := cmMachine(n)
		if err != nil {
			return err
		}
		vals := make([][]int, side)
		for y := range vals {
			vals[y] = make([]int, side)
			for x := range vals[y] {
				vals[y][x] = rng.Intn(32)
				cmPut(m, cm.GridCell(n, x, y), src, 5, vals[y][x])
			}
		}
		input := fmt.Sprintf("CM-EVERYWHERE NDST NSRC %d CM-SHIFT", d.dir)
		if r := l.run(m, input); r.err != nil {
			return r.err
		}
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				nx, ny := (x+d.dx+side)%side, (y+d.dy+side)%side
				if got := cmGet(m, cm.GridCell(n, x, y), dst, 5); got != vals[ny][nx] {
					return fmt.Errorf("%q (from the %s): the cell at column %d, row %d received %d, and its neighbour at column %d, row %d holds %d", input, d.name, x, y, got, nx, ny, vals[ny][nx])
				}
			}
		}
	}
	return nil
}

func cmCheckLife() error {
	const n = 4
	l := cmLoad("", cmForthPath, cmLifePath)
	q := l.run(nil, "ALIVE")
	if q.err != nil {
		return q.err
	}
	if len(q.stack) != 2 || q.stack[1] != 1 {
		return fmt.Errorf("ALIVE left %v, want the address of a one-bit field and the length 1", q.stack)
	}
	alive := q.stack[0]
	m, err := cmMachine(n)
	if err != nil {
		return err
	}
	side := cm.GridSide(n)
	rng := rand.New(rand.NewSource(11))
	g := make([][]bool, side)
	for y := range g {
		g[y] = make([]bool, side)
		for x := range g[y] {
			g[y][x] = rng.Intn(3) == 0
			if g[y][x] {
				m.Poke(cm.GridCell(n, x, y), alive, true)
			}
		}
	}
	const generations = 3
	before := m.Cycles()
	r := l.run(m, strings.Repeat("GEN ", generations))
	if r.err != nil {
		return r.err
	}
	for gen := 0; gen < generations; gen++ {
		next := make([][]bool, side)
		for y := range g {
			next[y] = make([]bool, side)
			for x := range g[y] {
				c := 0
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if (dx != 0 || dy != 0) && g[(y+dy+side)%side][(x+dx+side)%side] {
							c++
						}
					}
				}
				next[y][x] = c == 3 || c == 2 && g[y][x]
			}
		}
		g = next
	}
	for y := range g {
		for x := range g[y] {
			if got := cmGet(m, cm.GridCell(n, x, y), alive, 1) == 1; got != g[y][x] {
				return fmt.Errorf("after %d generations the cell at column %d, row %d is %d, want %d", generations, x, y, cmB2i(got), cmB2i(g[y][x]))
			}
		}
	}
	nanos := (m.Cycles() - before) / 3
	cmNote = fmt.Sprintf("%d nano-instructions per generation; the SAP3 ran %d ticks for each nano-instruction", nanos/generations, r.ticks/nanos)
	return nil
}

func cmCheckCollatz() error {
	l := cmLoad("", cmForthPath, cmCollatzPath)
	q := l.run(nil, "N STEPS")
	if q.err != nil {
		return q.err
	}
	if len(q.stack) != 4 || q.stack[1] < 6 || q.stack[3] < 5 {
		return fmt.Errorf("N STEPS left %v, want two fields: N at least 6 bits wide, STEPS at least 5", q.stack)
	}
	nAt, nLen, sAt, sLen := q.stack[0], q.stack[1], q.stack[2], q.stack[3]
	m, err := cmMachine(2)
	if err != nil {
		return err
	}
	for c := 0; c < m.Cells(); c++ {
		cmPut(m, c, nAt, nLen, c%9+1) // 1 to 9: at most 19 steps, never above 52
	}
	before := m.Cycles()
	r := l.run(m, "COLLATZ")
	if r.err != nil {
		return r.err
	}
	for c := 0; c < m.Cells(); c++ {
		want := 0
		for x := c%9 + 1; x != 1; want++ {
			if x&1 == 1 {
				x = 3*x + 1
			} else {
				x >>= 1
			}
		}
		if got := cmGet(m, c, sAt, sLen); got != want {
			return fmt.Errorf("cell %d started at %d and counted %d steps, want %d", c, c%9+1, got, want)
		}
	}
	nanos := (m.Cycles() - before) / 3
	cmNote = fmt.Sprintf("%d nano-instructions; the SAP3 ran %d ticks for each, against 3 machine cycles in the cells", nanos, r.ticks/nanos)
	return nil
}
