package cm

// The checks behind the exercises. They compare what you build against a
// plain model of a cell, further down in this file. Reading the model
// tells you the rules of sets 1, 2 and 4 in ordinary Go; it does not tell
// you how to build them out of gates.

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
)

// ---- what the exercises ask your types to be able to do ----

type cellFlags interface {
	Flag(flag uint8) bit
	SetFlag(flag uint8, v bit)
}
type cellMemory interface {
	Peek(addr uint16) bit
	Poke(addr uint16, v bit)
}
type cellStep interface {
	Step(ins Nano) (flagResult, stored bit)
}
type fullCell interface {
	cellFlags
	cellMemory
	cellStep
}

// chipPins is the chip of set 2: one method per clock cycle, and the
// host's way to the flags.
type chipPins interface {
	LoadA(pins uint16)
	LoadB(pins uint16)
	Store(ins Nano) (pins uint16, global bit)
	Flag(cell int, flag uint8) bit
	SetFlag(cell int, flag uint8, v bit)
}

// chipNews is a chip with its NEWS pins (set 4).
type chipNews interface {
	chipPins
	NewsOut() uint8
	NewsIn(pins uint8)
}

type machSize interface{ Cells() int }
type machMemory interface {
	Peek(cell int, addr uint16) bit
	Poke(cell int, addr uint16, v bit)
}
type machFlags interface {
	Flag(cell int, flag uint8) bit
	SetFlag(cell int, flag uint8, v bit)
}
type machExec interface{ Exec(Nano) }
type machGlobal interface{ Global() bit }
type machCycles interface{ Cycles() int }
type machRun interface {
	machSize
	machMemory
	machFlags
	machExec
}

type seqContext interface {
	Everywhere()
	Where(b Field)
}
type seqConst interface{ Const(dst Field, n int) }
type seqBitwise interface {
	Move(dst, src Field)
	Not(dst Field)
	And(dst, src Field)
	Or(dst, src Field)
	Xor(dst, src Field)
}
type seqArith interface {
	Add(dst, src Field)
	Sub(dst, src Field)
	Negate(dst Field)
}
type seqCompare interface {
	Equal(dst, a, b Field)
	Less(dst, a, b Field)
}
type seqShift interface {
	ShiftLeft(f Field)
	ShiftRight(f Field)
}
type seqMul interface{ Mul(dst, a, b Field) }
type seqAny interface{ Any(b Field) bit }
type seqMax interface {
	Max(f Field) (value int, found bit)
	PickOne(self Field) (cell int, found bit)
}
type seqNews interface {
	NewsMove(dst, src Field, dir uint8)
}

// has reports whether v has the methods of T. When something is there
// but falls short, it leaves a note saying how, for the test to print:
// otherwise a method with the wrong receiver or the wrong signature only
// shows as an exercise that will not start.
func has[T any](v any) bool {
	if _, ok := v.(T); ok {
		return true
	}
	if v != nil {
		if note := lacking(reflect.TypeOf(v), reflect.TypeOf((*T)(nil)).Elem()); note != "" {
			probeNotes = append(probeNotes, note)
		}
	}
	return false
}

var probeNotes []string

// lacking says in words what the type got is missing of the interface want.
func lacking(got, want reflect.Type) string {
	short := func(t reflect.Type) string { return strings.ReplaceAll(t.String(), "cm.", "") }
	var missing, differ []string
	for i := 0; i < want.NumMethod(); i++ {
		w := want.Method(i)
		g, ok := got.MethodByName(w.Name)
		if !ok {
			missing = append(missing, w.Name)
			continue
		}
		// a method of a concrete type lists its receiver first
		gt, skip := g.Type, 0
		if got.Kind() != reflect.Interface {
			skip = 1
		}
		same := gt.NumIn()-skip == w.Type.NumIn() && gt.NumOut() == w.Type.NumOut()
		for j := 0; same && j < w.Type.NumIn(); j++ {
			same = gt.In(j+skip) == w.Type.In(j)
		}
		for j := 0; same && j < w.Type.NumOut(); j++ {
			same = gt.Out(j) == w.Type.Out(j)
		}
		if !same {
			differ = append(differ, fmt.Sprintf("%s is there, but not as %s%s", w.Name, w.Name, strings.TrimPrefix(short(w.Type), "func")))
		}
	}
	if len(missing) == 0 && len(differ) == 0 {
		return ""
	}
	var parts []string
	if len(missing) > 0 {
		parts = append(parts, "it has no "+strings.Join(missing, ", "))
	}
	parts = append(parts, differ...)
	note := fmt.Sprintf("what is registered is a %s: %s.", short(got), strings.Join(parts, "; "))
	if got.Kind() != reflect.Pointer && reflect.PointerTo(got).Implements(want) {
		note += fmt.Sprintf("\nA *%s does have them. The methods have pointer receivers, so the\nfunction you registered has to return a pointer: &%s{...}.", short(got), short(got))
	}
	return note
}

func newCell() any {
	if Built.NewCell == nil {
		return nil
	}
	return Built.NewCell()
}
func newChip() any {
	if Built.NewChip == nil {
		return nil
	}
	return Built.NewChip()
}
func newMachine(n int) any {
	if Built.NewMachine == nil {
		return nil
	}
	return Built.NewMachine(n)
}
func fullMachine(n int) (Machine, error) {
	m, ok := newMachine(n).(Machine)
	if !ok {
		return nil, fmt.Errorf("what Built.NewMachine returns does not have every method of Machine (see given.go); set 2 builds them")
	}
	return m, nil
}
func newSequencer(n int) (Machine, any, error) {
	m, err := fullMachine(n)
	if err != nil {
		return nil, nil, err
	}
	if Built.NewSequencer == nil {
		return nil, nil, fmt.Errorf("Built.NewSequencer is not set")
	}
	return m, Built.NewSequencer(m), nil
}
func seqHas[T any]() bool {
	if Built.NewSequencer == nil {
		return false
	}
	m, ok := newMachine(2).(Machine)
	return ok && has[T](Built.NewSequencer(m))
}

// ---- the model ----

func b2i(b bit) int {
	if b {
		return 1
	}
	return 0
}

func writableFlag(f uint8) bool { return f < 8 || f == FlagRouterData }

type modelCell struct {
	mem   map[uint16]bit
	flags [16]bit
}

func newModelCell() *modelCell { return &modelCell{mem: map[uint16]bit{}} }

func (c *modelCell) flag(f uint8) bit { return f != FlagZero && c.flags[f] }

func (c *modelCell) step(ins Nano) (g, stored bit) {
	a, b, f := c.mem[ins.A], c.mem[ins.B], c.flag(ins.Read)
	idx := b2i(a)*4 + b2i(b)*2 + b2i(f)
	m := bit(ins.Mem>>idx&1 == 1)
	g = bit(ins.Flag>>idx&1 == 1)
	stored = c.flag(ins.Cond) == ins.Sense
	if stored {
		c.mem[ins.A] = m
		if writableFlag(ins.Write) {
			c.flags[ins.Write] = g
		}
	}
	return g, stored
}

func modelNeighbour(n, cell int, dir uint8) int {
	side := GridSide(n)
	chip, p := cell>>4, cell&15
	w := 1 << (n / 2)
	x, y := (chip%w)*4+p&3, (chip/w)*4+p>>2
	switch dir {
	case North:
		y = (y + side - 1) % side
	case South:
		y = (y + 1) % side
	case East:
		x = (x + 1) % side
	case West:
		x = (x + side - 1) % side
	}
	return GridCell(n, x, y)
}

type modelMachine struct {
	n      int
	cells  []*modelCell
	global bit
}

func newModelMachine(n int) *modelMachine {
	m := &modelMachine{n: n}
	for i := 0; i < 16<<n; i++ {
		m.cells = append(m.cells, newModelCell())
	}
	return m
}

func (m *modelMachine) exec(ins Nano) {
	gs := make([]bit, len(m.cells))
	m.global = false
	for i, c := range m.cells {
		g, stored := c.step(ins)
		gs[i] = g
		m.global = m.global || (g && stored)
	}
	for i, c := range m.cells {
		c.flags[FlagNews] = gs[modelNeighbour(m.n, i, ins.News)]
	}
}

// ---- helpers ----

func load(m machMemory, cell int, f Field, v int) {
	for i := uint16(0); i < f.Len; i++ {
		m.Poke(cell, f.Addr+i, v>>i&1 == 1)
	}
}
func read(m machMemory, cell int, f Field) (v int) {
	for i := uint16(0); i < f.Len; i++ {
		if m.Peek(cell, f.Addr+i) {
			v |= 1 << i
		}
	}
	return
}

var generalFlags = []uint8{0, 1, 2, 3, 4, 5, 6, 7, FlagZero}

func randomNano(rng *rand.Rand, addrs int, conditional bool) Nano {
	pick := func() uint8 { return generalFlags[rng.Intn(len(generalFlags))] }
	ins := Nano{A: uint16(rng.Intn(addrs)), B: uint16(rng.Intn(addrs)), Read: pick(), Write: pick(),
		Cond: FlagZero, Sense: false, Mem: uint8(rng.Intn(256)), Flag: uint8(rng.Intn(256)), News: uint8(rng.Intn(4))}
	if conditional {
		ins.Cond, ins.Sense = pick(), rng.Intn(2) == 1
	}
	return ins
}

// ---- set 1 ----

func checkALU() error {
	for mem := 0; mem < 256; mem += 5 {
		for flg := 0; flg < 256; flg += 3 {
			for idx := 0; idx < 8; idx++ {
				a, b, f := bit(idx&4 != 0), bit(idx&2 != 0), bit(idx&1 != 0)
				m, g := Built.ALU(uint8(mem), uint8(flg), a, b, f)
				if wm, wg := bit(mem>>idx&1 == 1), bit(flg>>idx&1 == 1); m != wm || g != wg {
					return fmt.Errorf("ALU(mem table %#02x, flag table %#02x, a=%d b=%d f=%d) = %d, %d; want %d, %d",
						mem, flg, b2i(a), b2i(b), b2i(f), b2i(m), b2i(g), b2i(wm), b2i(wg))
				}
			}
		}
	}
	return nil
}

func checkCellFlags() error {
	c := newCell().(cellFlags)
	for f := uint8(0); f < 8; f++ {
		if c.Flag(f) {
			return fmt.Errorf("flag %d of a new cell reads 1", f)
		}
	}
	for f := uint8(0); f < 8; f++ {
		c.SetFlag(f, true)
		for g := uint8(0); g < 8; g++ {
			switch {
			case c.Flag(g) == (g <= f):
			case g == f:
				return fmt.Errorf("Flag(%d) gives 0 right after SetFlag(%d, 1)", g, f)
			case g < f:
				return fmt.Errorf("Flag(%d) gives 0 after SetFlag(%d, 1): setting one flag cleared another", g, f)
			default:
				return fmt.Errorf("Flag(%d) gives 1 after SetFlag(%d, 1), and flag %d was never set", g, f, g)
			}
		}
	}
	c.SetFlag(3, false)
	if c.Flag(3) || !c.Flag(2) || !c.Flag(4) {
		return fmt.Errorf("clearing flag 3 should leave flags 2 and 4 alone")
	}
	c.SetFlag(FlagZero, true)
	if c.Flag(FlagZero) {
		return fmt.Errorf("the zero flag (%d) reads 1 after being set; it always reads 0", FlagZero)
	}
	return nil
}

func checkCellMemory() error {
	c := newCell().(cellMemory)
	rng := rand.New(rand.NewSource(1))
	want := make([]bit, MemoryBits)
	for i := range want {
		want[i] = rng.Intn(2) == 1
		c.Poke(uint16(i), want[i])
	}
	for i := range want {
		if c.Peek(uint16(i)) != want[i] {
			return fmt.Errorf("Peek(%d) gives %d after Poke(%d, %d). (All %d addresses were poked first, then all were read.)", i, b2i(c.Peek(uint16(i))), i, b2i(want[i]), MemoryBits)
		}
	}
	return nil
}

// compareCell runs instructions on your cell and on the model.
func compareCell(conditional bool) error {
	c, ok := newCell().(fullCell)
	if !ok {
		return fmt.Errorf("the cell needs Flag, SetFlag, Peek and Poke as well as Step")
	}
	model := newModelCell()
	rng := rand.New(rand.NewSource(2))
	const addrs = 12
	for a := uint16(0); a < addrs; a++ {
		v := bit(rng.Intn(2) == 1)
		c.Poke(a, v)
		model.mem[a] = v
	}
	for step := 0; step < 3000; step++ {
		ins := randomNano(rng, addrs, conditional)
		g, stored := c.Step(ins)
		wg, wstored := model.step(ins)
		if g != wg || stored != wstored {
			return fmt.Errorf("instruction %d, %+v: Step returned flag result %d, stored %d; want %d, %d", step, ins, b2i(g), b2i(stored), b2i(wg), b2i(wstored))
		}
		for a := uint16(0); a < addrs; a++ {
			if c.Peek(a) != model.mem[a] {
				return fmt.Errorf("after instruction %d, %+v: memory address %d holds %d, want %d", step, ins, a, b2i(c.Peek(a)), b2i(model.mem[a]))
			}
		}
		for f := uint8(0); f < 16; f++ {
			if c.Flag(f) != model.flag(f) {
				return fmt.Errorf("after instruction %d, %+v: flag %d is %d, want %d", step, ins, f, b2i(c.Flag(f)), b2i(model.flag(f)))
			}
		}
	}
	return nil
}

func checkCellStep() error      { return compareCell(false) }
func checkCellCondition() error { return compareCell(true) }

// serial runs the eight instructions of table 4.2 on one cell.
func serial(flagTable uint8, want func(a, b int) int, name string) error {
	for a := 0; a < 256; a++ {
		for b := 0; b < 256; b++ {
			c, ok := newCell().(fullCell)
			if !ok {
				return fmt.Errorf("the cell needs Flag, SetFlag, Peek, Poke and Step")
			}
			for i := 0; i < 8; i++ {
				c.Poke(uint16(2000+i), a>>i&1 == 1)
				c.Poke(uint16(1000+i), b>>i&1 == 1)
			}
			for i := 0; i < 8; i++ {
				rd := uint8(1)
				if i == 0 {
					rd = FlagZero
				}
				c.Step(Nano{A: uint16(2000 + i), B: uint16(1000 + i), Read: rd, Write: 1, Cond: FlagZero, Mem: 0x96, Flag: flagTable})
			}
			got := 0
			for i := 0; i < 8; i++ {
				got |= b2i(c.Peek(uint16(2000+i))) << i
			}
			if got != want(a, b) {
				return fmt.Errorf("%d %s %d = %d, want %d", a, name, b, got, want(a, b))
			}
		}
	}
	return nil
}

func checkAdd8() error {
	return serial(0xE8, func(a, b int) int { return (a + b) & 255 }, "plus")
}
func checkSubtract() error {
	return serial(Built.SubtractFlagTable, func(a, b int) int { return (a - b) & 255 }, "minus")
}

// ---- set 2 ----

// chipFlags gives one flag of all sixteen cells as a word, cell 0 in bit 0.
func chipFlags(c chipPins, flag uint8) (w uint16) {
	for k := 0; k < 16; k++ {
		if c.Flag(k, flag) {
			w |= 1 << k
		}
	}
	return w
}

func checkChip() error {
	// the two examples of the exercise
	for _, ex := range []struct {
		name   string
		set    int // SetFlag(k, 0, 1) for the cells k below this
		ins    Nano
		pins   uint16
		flag1  uint16
		global bit
	}{
		{"example 1, in which every cell takes part", 0, Nano{Mem: 0x3C, Flag: 0xC0, Write: 1, Cond: FlagZero}, 0x3C3C, 0xC0C0, true},
		{"example 2, in which only cells 0 to 7 take part", 8, Nano{Mem: 0x3C, Flag: 0xC0, Write: 1, Cond: 0, Sense: true}, 0xF03C, 0x00C0, true},
		{"example 3, in which no cell takes part", 0, Nano{Mem: 0x3C, Flag: 0xC0, Write: 1, Cond: 0, Sense: true}, 0xF0F0, 0x0000, false},
	} {
		c := newChip().(chipPins)
		for k := 0; k < 16; k++ {
			if c.Flag(k, 0) || c.Flag(k, 1) {
				return fmt.Errorf("a new chip has a flag set in cell %d", k)
			}
		}
		for k := 0; k < ex.set; k++ {
			c.SetFlag(k, 0, true)
		}
		if got, want := chipFlags(c, 0), uint16(1)<<ex.set-1; got != want {
			return fmt.Errorf("after SetFlag(k, 0, 1) for the %d cells k below %d, flag 0 of the sixteen cells reads %016b (cell 0 on the right), want %016b", ex.set, ex.set, got, want)
		}
		c.LoadA(0xF0F0)
		c.LoadB(0xCCCC)
		pins, global := c.Store(ex.ins)
		what := fmt.Sprintf("%s: LoadA(0xF0F0), LoadB(0xCCCC), Store(%v)", ex.name, ex.ins)
		if pins != ex.pins {
			return fmt.Errorf("%s\n  gives pins %#04x, want %#04x", what, pins, ex.pins)
		}
		if global != ex.global {
			return fmt.Errorf("%s\n  gives global %d, want %d", what, b2i(global), b2i(ex.global))
		}
		if got := chipFlags(c, 1); got != ex.flag1 {
			return fmt.Errorf("%s\n  leaves flag 1 as %016b (cell 0 on the right), want %016b", what, got, ex.flag1)
		}
		c.LoadA(0xF0F0)
		c.LoadB(0x0000)
		if _, global := c.Store(ex.ins); global {
			return fmt.Errorf("%s, and then the same with LoadB(0x0000)\n  gives global 1, want 0: no cell that took part had a flag result of 1", what)
		}
	}

	// SetFlag is the hardware's way in, an instruction's Write is not
	{
		c := newChip().(chipPins)
		c.SetFlag(5, FlagRouterAck, true)
		if !c.Flag(5, FlagRouterAck) {
			return fmt.Errorf("Flag(5, %d) gives 0 right after SetFlag(5, %d, 1). No instruction can write flag %d, the router-acknowledge flag, but SetFlag has to: it is how the router will set it", FlagRouterAck, FlagRouterAck, FlagRouterAck)
		}
		ins := Nano{Mem: 0xF0, Flag: 0x00, Write: FlagRouterAck, Cond: FlagZero}
		c.LoadA(0)
		c.LoadB(0)
		c.Store(ins)
		if !c.Flag(5, FlagRouterAck) {
			return fmt.Errorf("flag %d of cell 5 was 1, and Store(%v) cleared it. An instruction can write only flags 0 to 7 and %d", FlagRouterAck, ins, FlagRouterData)
		}
		c.SetFlag(5, FlagZero, true)
		if c.Flag(5, FlagZero) {
			return fmt.Errorf("the zero flag of cell 5 reads 1 after SetFlag(5, %d, 1); it always reads 0", FlagZero)
		}
	}

	// random instructions against sixteen model cells
	c := newChip().(chipPins)
	rng := rand.New(rand.NewSource(11))
	var model [16]*modelCell
	for k := range model {
		model[k] = newModelCell()
		for f := uint8(0); f < 8; f++ {
			v := bit(rng.Intn(2) == 1)
			c.SetFlag(k, f, v)
			model[k].flags[f] = v
		}
	}
	for step := 0; step < 2000; step++ {
		a, b := uint16(rng.Intn(1<<16)), uint16(rng.Intn(1<<16))
		ins := randomNano(rng, MemoryBits, true)
		c.LoadA(a)
		c.LoadB(b)
		pins, global := c.Store(ins)
		// The model cell has a memory of its own: give it the two bits
		// at addresses 0 and 1, whatever addresses the instruction named.
		at := ins
		at.A, at.B = 0, 1
		var wantPins uint16
		wantGlobal := bit(false)
		for k, m := range model {
			m.mem[0], m.mem[1] = a>>k&1 == 1, b>>k&1 == 1
			g, stored := m.step(at)
			wantGlobal = wantGlobal || (g && stored)
			if m.mem[0] {
				wantPins |= 1 << k
			}
		}
		what := fmt.Sprintf("instruction %d: LoadA(%#04x), LoadB(%#04x), Store(%v)", step, a, b, ins)
		if pins != wantPins {
			return fmt.Errorf("%s\n  gives pins %016b\n         want %016b (cell 0 on the right)", what, pins, wantPins)
		}
		if global != wantGlobal {
			return fmt.Errorf("%s\n  gives global %d, want %d", what, b2i(global), b2i(wantGlobal))
		}
		for k, m := range model {
			for f := uint8(0); f < 8; f++ {
				if c.Flag(k, f) != m.flags[f] {
					return fmt.Errorf("%s\n  leaves flag %d of cell %d as %d, want %d", what, f, k, b2i(c.Flag(k, f)), b2i(m.flags[f]))
				}
			}
			if c.Flag(k, FlagZero) {
				return fmt.Errorf("%s\n  leaves the zero flag of cell %d reading 1", what, k)
			}
		}
	}
	return nil
}

func checkMachineSize() error {
	for _, n := range []int{2, 4} {
		m := newMachine(n)
		if got := m.(machSize).Cells(); got != 16<<n {
			return fmt.Errorf("NewMachine(%d) has %d cells, want %d", n, got, 16<<n)
		}
		mm := m.(machMemory)
		cells := 16 << n
		for _, c := range []int{0, 1, 17, cells - 1} {
			mm.Poke(c, 100, true)
			for d := 0; d < cells; d++ {
				if mm.Peek(d, 100) != (d == c) {
					return fmt.Errorf("n=%d: wrote a 1 into cell %d only, and cell %d reads %d", n, c, d, b2i(mm.Peek(d, 100)))
				}
			}
			mm.Poke(c, 100, false)
		}
	}
	return nil
}

// compareMachine runs random instructions on your machine of dimension n
// and on the model, and reports the first difference.
func compareMachine(m any, n int, checkGlobal bool, seed int64) error {
	mr, ok := m.(machRun)
	if !ok {
		return fmt.Errorf("the machine needs Cells, Peek, Poke, Flag and SetFlag as well as Exec")
	}
	model := newModelMachine(n)
	rng := rand.New(rand.NewSource(seed))
	const addrs = 10
	for c := range model.cells {
		for a := uint16(0); a < addrs; a++ {
			v := bit(rng.Intn(2) == 1)
			mr.Poke(c, a, v)
			model.cells[c].mem[a] = v
		}
		for f := uint8(0); f < 8; f++ {
			v := bit(rng.Intn(2) == 1)
			mr.SetFlag(c, f, v)
			model.cells[c].flags[f] = v
		}
	}
	for step := 0; step < 400; step++ {
		ins := randomNano(rng, addrs, true)
		mr.Exec(ins)
		model.exec(ins)
		if checkGlobal {
			if g := m.(machGlobal).Global(); g != model.global {
				return fmt.Errorf("after instruction %d, %+v: the global line is %d, want %d", step, ins, b2i(g), b2i(model.global))
			}
		}
		if step%7 != 0 {
			continue
		}
		for c := range model.cells {
			for a := uint16(0); a < addrs; a++ {
				if mr.Peek(c, a) != model.cells[c].mem[a] {
					return fmt.Errorf("after instruction %d, %+v: cell %d address %d holds %d, want %d", step, ins, c, a, b2i(mr.Peek(c, a)), b2i(model.cells[c].mem[a]))
				}
			}
			for f := uint8(0); f < 8; f++ {
				if mr.Flag(c, f) != model.cells[c].flags[f] {
					return fmt.Errorf("after instruction %d, %+v: cell %d flag %d is %d, want %d", step, ins, c, f, b2i(mr.Flag(c, f)), b2i(model.cells[c].flags[f]))
				}
			}
		}
	}
	return nil
}

func checkExec() error   { return compareMachine(newMachine(2), 2, false, 3) }
func checkGlobal() error { return compareMachine(newMachine(2), 2, true, 4) }

func checkCycles() error {
	m := newMachine(2)
	c := m.(machCycles)
	if c.Cycles() != 0 {
		return fmt.Errorf("a new machine has run %d cycles, want 0", c.Cycles())
	}
	for i := 0; i < 5; i++ {
		m.(machExec).Exec(Nano{Cond: FlagZero})
	}
	if c.Cycles() != 15 {
		return fmt.Errorf("after 5 nano-instructions the counter says %d, want 15", c.Cycles())
	}
	return nil
}

func checkAbs() error {
	m, err := fullMachine(2)
	if err != nil {
		return err
	}
	f := Field{Addr: 40, Len: 8}
	vals := make([]int, m.Cells())
	for c := range vals {
		vals[c] = (c*37 + 200) & 255
		load(m, c, f, vals[c])
	}
	prog := Built.Abs(f)
	if len(prog) > 40 {
		return fmt.Errorf("Abs for an 8-bit field came to %d nano-instructions; it can be done in 9", len(prog))
	}
	for _, ins := range prog {
		m.Exec(ins)
	}
	for c, v := range vals {
		want := v
		if v >= 128 {
			want = (256 - v) & 255
		}
		if got := read(m, c, f); got != want {
			return fmt.Errorf("cell %d held %d (%d as a signed number) and now holds %d, want %d", c, v, int(int8(v)), got, want)
		}
	}
	return nil
}

func checkAnyEquals() error {
	m, err := fullMachine(4)
	if err != nil {
		return err
	}
	f := Field{Addr: 100, Len: 8}
	rng := rand.New(rand.NewSource(7))
	for c := 0; c < m.Cells(); c++ {
		v := rng.Intn(256)
		if v == 42 {
			v = 43
		}
		load(m, c, f, v)
	}
	prog := Built.AnyEquals(f, 42)
	if len(prog) > 20 {
		return fmt.Errorf("AnyEquals for an 8-bit field came to %d nano-instructions; ten are enough", len(prog))
	}
	ask := func() bit {
		for _, ins := range prog {
			m.Exec(ins)
		}
		return m.Global()
	}
	if ask() {
		return fmt.Errorf("no cell holds 42, and the global line says one does")
	}
	hit := rng.Intn(m.Cells())
	load(m, hit, f, 42)
	if !ask() {
		return fmt.Errorf("cell %d holds 42, and the global line says no cell does", hit)
	}
	return nil
}

func checkFastMachine() error {
	const n = 4
	slow, ok := newMachine(n).(machRun)
	fast, ok2 := Built.NewFastMachine(n).(machRun)
	if !ok || !ok2 {
		return fmt.Errorf("both machines need Cells, Peek, Poke, Flag, SetFlag and Exec")
	}
	rng := rand.New(rand.NewSource(5))
	const addrs = 10
	for c := 0; c < slow.Cells(); c++ {
		for a := uint16(0); a < addrs; a++ {
			v := bit(rng.Intn(2) == 1)
			slow.Poke(c, a, v)
			fast.Poke(c, a, v)
		}
	}
	for step := 0; step < 2000; step++ {
		ins := randomNano(rng, addrs, true)
		slow.Exec(ins)
		fast.Exec(ins)
		if sg, fg := slow.(machGlobal).Global(), fast.(machGlobal).Global(); sg != fg {
			return fmt.Errorf("after instruction %d, %+v: global line %d on the machine of cells, %d on the fast one", step, ins, b2i(sg), b2i(fg))
		}
		if step%61 != 0 {
			continue
		}
		for c := 0; c < slow.Cells(); c++ {
			for a := uint16(0); a < addrs; a++ {
				if slow.Peek(c, a) != fast.Peek(c, a) {
					return fmt.Errorf("after instruction %d, %+v: cell %d address %d differs", step, ins, c, a)
				}
			}
			for f := uint8(0); f < 8; f++ {
				if slow.Flag(c, f) != fast.Flag(c, f) {
					return fmt.Errorf("after instruction %d, %+v: cell %d flag %d differs", step, ins, c, f)
				}
			}
		}
	}
	return nil
}

// ---- set 3 ----

type opCase struct {
	name string
	run  func()
	want func(x, y int) int
}

// checkOps loads two 12-bit fields a and b with random numbers, runs each
// operation into a third field d in the cells of a random context, and
// expects d untouched everywhere else.
func checkOps(build func(s any, a, b, d Field) []opCase) error {
	const w = 12
	mask := 1<<w - 1
	m, s, err := newSequencer(4)
	if err != nil {
		return err
	}
	ctxOps, ok := s.(seqContext)
	if !ok {
		return fmt.Errorf("the sequencer needs Everywhere and Where (exercise 1 of this set)")
	}
	a, b, d, ctx := Field{0, w}, Field{w, w}, Field{2 * w, w}, Field{3 * w, 1}
	rng := rand.New(rand.NewSource(3))
	for _, op := range build(s, a, b, d) {
		xs, ys, in := make([]int, m.Cells()), make([]int, m.Cells()), make([]bool, m.Cells())
		for c := range xs {
			xs[c], ys[c], in[c] = rng.Intn(mask+1), rng.Intn(mask+1), rng.Intn(4) != 0
			if rng.Intn(8) == 0 {
				ys[c] = xs[c]
			}
			load(m, c, a, xs[c])
			load(m, c, b, ys[c])
			load(m, c, d, 0xABC)
			load(m, c, ctx, b2i(bit(in[c])))
		}
		ctxOps.Where(ctx)
		op.run()
		for c := range xs {
			want := 0xABC
			if in[c] {
				want = op.want(xs[c], ys[c]) & mask
			}
			if got := read(m, c, d); got != want {
				where := "is in the context"
				if !in[c] {
					where = "is outside the context, so the result field should be untouched"
				}
				return fmt.Errorf("%s: cell %d (%s) has a=%d, b=%d and ended with %d, want %d", op.name, c, where, xs[c], ys[c], got, want)
			}
			if read(m, c, a) != xs[c] || read(m, c, b) != ys[c] {
				return fmt.Errorf("%s changed one of its operands in cell %d", op.name, c)
			}
		}
	}
	return nil
}

func checkConst() error {
	return checkOps(func(s any, a, b, d Field) []opCase {
		k := s.(seqConst)
		return []opCase{
			{"Const 1234", func() { k.Const(d, 1234) }, func(x, y int) int { return 1234 }},
			{"Const 0", func() { k.Const(d, 0) }, func(x, y int) int { return 0 }},
			{"Const 4095", func() { k.Const(d, 4095) }, func(x, y int) int { return 4095 }},
		}
	})
}

func checkBitwise() error {
	return checkOps(func(s any, a, b, d Field) []opCase {
		k := s.(seqBitwise)
		return []opCase{
			{"Move", func() { k.Move(d, a) }, func(x, y int) int { return x }},
			{"Move then Not", func() { k.Move(d, a); k.Not(d) }, func(x, y int) int { return ^x }},
			{"Move then And", func() { k.Move(d, a); k.And(d, b) }, func(x, y int) int { return x & y }},
			{"Move then Or", func() { k.Move(d, a); k.Or(d, b) }, func(x, y int) int { return x | y }},
			{"Move then Xor", func() { k.Move(d, a); k.Xor(d, b) }, func(x, y int) int { return x ^ y }},
		}
	})
}

func checkArith() error {
	return checkOps(func(s any, a, b, d Field) []opCase {
		k, mv := s.(seqArith), s.(seqBitwise)
		return []opCase{
			{"Move then Add", func() { mv.Move(d, a); k.Add(d, b) }, func(x, y int) int { return x + y }},
			{"Move then Sub", func() { mv.Move(d, a); k.Sub(d, b) }, func(x, y int) int { return x - y }},
			{"Move then Negate", func() { mv.Move(d, a); k.Negate(d) }, func(x, y int) int { return -x }},
			{"Add of a shorter field", func() { mv.Move(d, a); k.Add(d, Field{b.Addr, 5}) }, func(x, y int) int { return x + y&31 }},
		}
	})
}

func checkCompare() error {
	return checkOps(func(s any, a, b, d Field) []opCase {
		k, c := s.(seqCompare), s.(seqConst)
		one := Field{d.Addr, 1}
		return []opCase{
			{"Equal", func() { c.Const(d, 0); k.Equal(one, a, b) }, func(x, y int) int { return b2i(x == y) }},
			{"Less", func() { c.Const(d, 0); k.Less(one, a, b) }, func(x, y int) int { return b2i(x < y) }},
		}
	})
}

func checkShift() error {
	return checkOps(func(s any, a, b, d Field) []opCase {
		k, mv := s.(seqShift), s.(seqBitwise)
		return []opCase{
			{"Move then ShiftLeft", func() { mv.Move(d, a); k.ShiftLeft(d) }, func(x, y int) int { return x << 1 }},
			{"Move then ShiftRight", func() { mv.Move(d, a); k.ShiftRight(d) }, func(x, y int) int { return x >> 1 }},
		}
	})
}

func checkMul() error {
	err := checkOps(func(s any, a, b, d Field) []opCase {
		k := s.(seqMul)
		return []opCase{{"Mul", func() { k.Mul(d, a, b) }, func(x, y int) int { return x * y }}}
	})
	if err != nil {
		return err
	}
	for _, w := range [][3]uint16{{6, 6, 12}, {4, 8, 6}, {8, 5, 6}} {
		if err := checkMulWidths(w[0], w[1], w[2]); err != nil {
			return err
		}
	}
	return nil
}

// checkMulWidths multiplies fields of unequal width under a random
// context. Every bit around the three fields is 1, so that a Mul that
// reads past the end of a or b gets a wrong answer rather than a lucky 0.
func checkMulWidths(aLen, bLen, dLen uint16) (err error) {
	name := fmt.Sprintf("Mul with a of %d bits, b of %d bits and dst of %d bits", aLen, bLen, dLen)
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s panicked: %v", name, r)
		}
	}()
	m, s, err := newSequencer(4)
	if err != nil {
		return err
	}
	a, b, d, ctx := Field{0, aLen}, Field{20, bLen}, Field{40, dLen}, Field{60, 1}
	dmask := 1<<dLen - 1
	before := 0xABC & dmask
	rng := rand.New(rand.NewSource(11))
	xs, ys, in := make([]int, m.Cells()), make([]int, m.Cells()), make([]bool, m.Cells())
	for c := range xs {
		for addr := uint16(0); addr < 60; addr++ {
			m.Poke(c, addr, true)
		}
		xs[c], ys[c], in[c] = rng.Intn(1<<aLen), rng.Intn(1<<bLen), rng.Intn(4) != 0
		load(m, c, a, xs[c])
		load(m, c, b, ys[c])
		load(m, c, d, before)
		load(m, c, ctx, b2i(bit(in[c])))
	}
	s.(seqContext).Where(ctx)
	s.(seqMul).Mul(d, a, b)
	for c := range xs {
		want, where := before, "is outside the context, so the result field should be untouched"
		if in[c] {
			want, where = xs[c]*ys[c]&dmask, "is in the context"
		}
		if got := read(m, c, d); got != want {
			return fmt.Errorf("%s: cell %d (%s) has a=%d, b=%d and ended with %d, want %d", name, c, where, xs[c], ys[c], got, want)
		}
		if read(m, c, a) != xs[c] || read(m, c, b) != ys[c] {
			return fmt.Errorf("%s changed one of its operands in cell %d", name, c)
		}
	}
	return nil
}

func checkAny() error {
	m, s, err := newSequencer(4)
	if err != nil {
		return err
	}
	b, ctx := Field{5, 1}, Field{6, 1}
	k, c := s.(seqAny), s.(seqContext)
	c.Everywhere()
	if k.Any(b) {
		return fmt.Errorf("Any says a bit is set when the field is 0 in every cell")
	}
	load(m, 77, b, 1)
	if !k.Any(b) {
		return fmt.Errorf("Any says no when cell 77 has the bit set")
	}
	load(m, 3, ctx, 1)
	c.Where(ctx)
	if k.Any(b) {
		return fmt.Errorf("Any says yes for a context of cell 3 only, where the bit is 0 (it is 1 in cell 77, outside the context)")
	}
	return nil
}

func checkMax() error {
	m, s, err := newSequencer(4)
	if err != nil {
		return err
	}
	v, self, ctx := Field{0, 10}, Field{10, 12}, Field{22, 1}
	k, c := s.(seqMax), s.(seqContext)
	rng := rand.New(rand.NewSource(5))
	best, members := -1, map[int]bool{}
	for cell := 0; cell < m.Cells(); cell++ {
		x, in := rng.Intn(1000), rng.Intn(3) == 0
		load(m, cell, v, x)
		load(m, cell, self, cell)
		load(m, cell, ctx, b2i(bit(in)))
		if in {
			members[cell] = true
			if x > best {
				best = x
			}
		}
	}
	c.Where(ctx)
	before := m.Cycles()
	got, found := k.Max(v)
	if !found || got != best {
		return fmt.Errorf("Max = %d (found %d), want %d", got, b2i(found), best)
	}
	if used := (m.Cycles() - before) / 3; used > 4*int(v.Len) {
		return fmt.Errorf("Max of a %d-bit field took %d nano-instructions; two per bit and a few more are enough", v.Len, used)
	}
	c.Where(ctx)
	cell, found := k.PickOne(self)
	if !bool(found) || !members[cell] {
		return fmt.Errorf("PickOne = cell %d (found %d), which is not in the context", cell, b2i(found))
	}
	for cell := 0; cell < m.Cells(); cell++ {
		load(m, cell, ctx, 0)
	}
	c.Where(ctx)
	if _, found := k.Max(v); found {
		return fmt.Errorf("Max of an empty context says it found something")
	}
	return nil
}

func collatzSteps(x int) (steps int) {
	for ; x != 1; steps++ {
		if x&1 == 1 {
			x = 3*x + 1
		} else {
			x >>= 1
		}
	}
	return
}

func checkCollatz() error {
	m, err := fullMachine(4)
	if err != nil {
		return err
	}
	n, steps := Field{0, 14}, Field{14, 10}
	for c := 0; c < m.Cells(); c++ {
		start := c
		if c == 0 {
			start = 1
		}
		load(m, c, n, start)
	}
	Built.Collatz(m, n, steps, 24)
	for c := 1; c < m.Cells(); c++ {
		if got, want := read(m, c, steps), collatzSteps(c); got != want {
			return fmt.Errorf("cell %d: counted %d steps, want %d", c, got, want)
		}
		if got := read(m, c, n); got != 1 {
			return fmt.Errorf("cell %d ends with %d, want 1", c, got)
		}
	}
	return nil
}

// ---- set 4 ----

var compass = []struct {
	dir    uint8
	name   string
	dx, dy int
}{{North, "north", 0, -1}, {East, "east", 1, 0}, {West, "west", -1, 0}, {South, "south", 0, 1}}

var newsName = map[uint8]string{North: "North", East: "East", West: "West", South: "South"}

// chipHears says whom cell k of a chip listens to in direction dir: a
// cell of the same chip, or (cell -1) one of the four pins on that side.
func chipHears(k int, dir uint8) (cell, pin int) {
	row, col := k/4, k%4
	switch dir {
	case North:
		if row == 0 {
			return -1, col
		}
		return k - 4, 0
	case South:
		if row == 3 {
			return -1, col
		}
		return k + 4, 0
	case East:
		if col == 3 {
			return -1, row
		}
		return k + 1, 0
	default: // West
		if col == 0 {
			return -1, row
		}
		return k - 1, 0
	}
}

// chipSends lists, in the order of the pins, the four cells whose flag
// results leave the chip when everybody listens in direction dir: the
// side facing away from dir.
func chipSends(dir uint8) [4]int {
	switch dir {
	case North:
		return [4]int{12, 13, 14, 15}
	case South:
		return [4]int{0, 1, 2, 3}
	case East:
		return [4]int{0, 4, 8, 12}
	default: // West
		return [4]int{3, 7, 11, 15}
	}
}

// chipGrid draws one bit of each of the sixteen cells as the 4 by 4 grid.
func chipGrid(w uint16) string {
	var sb strings.Builder
	for row := 0; row < 4; row++ {
		sb.WriteString("\n      ")
		for col := 0; col < 4; col++ {
			fmt.Fprintf(&sb, " %d", w>>(row*4+col)&1)
		}
	}
	return sb.String()
}

func checkChipNews() error {
	// the examples of the exercise
	for _, ex := range []struct {
		name   string
		ins    Nano
		global bit
		out    uint8
		in     uint8
		news   uint16
	}{
		{"example 1, listening north", Nano{Mem: 0xF0, Flag: 0xF0, Write: FlagZero, Cond: FlagZero, News: North}, true, 0b1010, 0b0110, 0x5C36},
		{"example 2, listening east", Nano{Mem: 0xF0, Flag: 0xF0, Write: FlagZero, Cond: FlagZero, News: East}, true, 0b0101, 0b0011, 0x52E9},
		{"example 3, listening north while no cell takes part", Nano{Mem: 0xF0, Flag: 0xF0, Write: FlagZero, Cond: 0, Sense: true, News: North}, false, 0b1010, 0b0110, 0x5C36},
	} {
		c := newChip().(chipNews)
		c.LoadA(0xA5C3)
		c.LoadB(0)
		pins, global := c.Store(ex.ins)
		what := fmt.Sprintf("%s: LoadA(0xA5C3), LoadB(0), Store(%v)", ex.name, ex.ins)
		if pins != 0xA5C3 || global != ex.global {
			return fmt.Errorf("%s\n  gives pins %#04x and global %d, want 0xa5c3 and %d", what, pins, b2i(global), b2i(ex.global))
		}
		if got := chipFlags(c, FlagNews); got != 0 {
			return fmt.Errorf("%s\n  has changed the NEWS flags already:%s\n  They change in NewsIn and nowhere else", what, chipGrid(got))
		}
		if got := c.NewsOut(); got != ex.out {
			return fmt.Errorf("%s\n  then NewsOut() gives %04b, want %04b (pin 0 on the right)", what, got, ex.out)
		}
		c.NewsIn(ex.in)
		if got := chipFlags(c, FlagNews); got != ex.news {
			return fmt.Errorf("%s\n  then NewsIn(%04b) leaves the NEWS flags as%s\n  want%s", what, ex.in, chipGrid(got), chipGrid(ex.news))
		}
	}

	// random instructions against sixteen model cells
	c := newChip().(chipNews)
	rng := rand.New(rand.NewSource(12))
	var model [16]*modelCell
	for k := range model {
		model[k] = newModelCell()
		for f := uint8(0); f < 8; f++ {
			v := bit(rng.Intn(2) == 1)
			c.SetFlag(k, f, v)
			model[k].flags[f] = v
		}
	}
	inputs := append([]uint8{FlagNews, FlagNews, FlagZero}, generalFlags...)
	same := func(what, when string) error {
		for k, m := range model {
			for f := uint8(0); f <= FlagNews; f++ {
				if c.Flag(k, f) != m.flags[f] {
					return fmt.Errorf("%s\n  %s flag %d of cell %d is %d, want %d", what, when, f, k, b2i(c.Flag(k, f)), b2i(m.flags[f]))
				}
			}
		}
		return nil
	}
	for step := 0; step < 2000; step++ {
		a, b := uint16(rng.Intn(1<<16)), uint16(rng.Intn(1<<16))
		ins := randomNano(rng, MemoryBits, true)
		ins.Read, ins.Write = inputs[rng.Intn(len(inputs))], uint8(rng.Intn(16))
		if rng.Intn(2) == 0 {
			ins.Cond = inputs[rng.Intn(len(inputs))]
		}
		c.LoadA(a)
		c.LoadB(b)
		pins, global := c.Store(ins)
		at := ins
		at.A, at.B = 0, 1
		var wantPins uint16
		var result, took [16]bit
		wantGlobal := bit(false)
		for k, m := range model {
			m.mem[0], m.mem[1] = a>>k&1 == 1, b>>k&1 == 1
			result[k], took[k] = m.step(at)
			wantGlobal = wantGlobal || (result[k] && took[k])
			if m.mem[0] {
				wantPins |= 1 << k
			}
		}
		what := fmt.Sprintf("instruction %d: LoadA(%#04x), LoadB(%#04x), Store(%v)", step, a, b, ins)
		if pins != wantPins {
			return fmt.Errorf("%s\n  gives pins %016b\n         want %016b (cell 0 on the right)", what, pins, wantPins)
		}
		if global != wantGlobal {
			return fmt.Errorf("%s\n  gives global %d, want %d", what, b2i(global), b2i(wantGlobal))
		}
		if err := same(what, "after Store"); err != nil {
			return err
		}
		var wantOut uint8
		for pin, k := range chipSends(ins.News) {
			wantOut |= uint8(b2i(result[k])) << pin
		}
		if got := c.NewsOut(); got != wantOut {
			return fmt.Errorf("%s\n  then NewsOut() gives %04b, want %04b (pin 0 on the right): listening %s, the flag results of cells %v leave the chip, whether or not those cells took part",
				what, got, wantOut, newsName[ins.News], chipSends(ins.News))
		}
		in := uint8(rng.Intn(16))
		c.NewsIn(in)
		for k, m := range model {
			from, pin := chipHears(k, ins.News)
			want, why := bit(in>>pin&1 == 1), fmt.Sprintf("pin %d", pin)
			if from >= 0 {
				want, why = result[from], fmt.Sprintf("cell %d, whose flag result was %d", from, b2i(result[from]))
				if !took[from] {
					why += " (it sat the instruction out and still sends)"
				}
			}
			m.flags[FlagNews] = want
			if got := c.Flag(k, FlagNews); got != want {
				return fmt.Errorf("%s\n  then NewsIn(%04b) leaves the NEWS flag of cell %d as %d, want %d: listening %s, it hears %s",
					what, in, k, b2i(got), b2i(want), newsName[ins.News], why)
			}
		}
		if err := same(what, fmt.Sprintf("after NewsIn(%04b)", in)); err != nil {
			return err
		}
	}
	return nil
}

func checkNewsFlag() error {
	const n = 4
	m, err := fullMachine(n)
	if err != nil {
		return err
	}
	side := GridSide(n)
	rng := rand.New(rand.NewSource(8))
	pat := make([][]bit, side)
	for y := range pat {
		pat[y] = make([]bit, side)
		for x := range pat[y] {
			pat[y][x] = rng.Intn(2) == 1
			m.Poke(GridCell(n, x, y), 0, pat[y][x])
		}
	}
	for _, d := range compass {
		// every cell's flag result is its own bit at address 0; nothing is stored
		m.Exec(Nano{A: 0, Mem: 0xF0, Flag: 0xF0, Write: FlagZero, Cond: FlagZero, News: d.dir})
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				nx, ny := (x+d.dx+side)%side, (y+d.dy+side)%side
				if got := m.Flag(GridCell(n, x, y), FlagNews); got != pat[ny][nx] {
					return fmt.Errorf("listening %s: the cell at column %d, row %d has NEWS flag %d; its neighbour at column %d, row %d sent %d", d.name, x, y, b2i(got), nx, ny, b2i(pat[ny][nx]))
				}
			}
		}
	}
	// A neighbour that sits the instruction out still sends. Flag 0 is 0
	// everywhere, so no cell takes part; the flag result is the opposite
	// of the bit at address 0.
	for _, d := range compass {
		m.Exec(Nano{A: 0, Mem: 0xF0, Flag: 0x0F, Write: FlagZero, Cond: 0, Sense: true, News: d.dir})
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				nx, ny := (x+d.dx+side)%side, (y+d.dy+side)%side
				if got := m.Flag(GridCell(n, x, y), FlagNews); got != !pat[ny][nx] {
					return fmt.Errorf("listening %s during an instruction that no cell takes part in: the cell at column %d, row %d has NEWS flag %d; its neighbour at column %d, row %d had flag result %d, and a cell that sits out still sends", d.name, x, y, b2i(got), nx, ny, b2i(!pat[ny][nx]))
				}
			}
		}
	}
	return nil
}

func checkNewsMove() error {
	const n = 4
	m, s, err := newSequencer(n)
	if err != nil {
		return err
	}
	side := GridSide(n)
	src, dst := Field{0, 5}, Field{5, 5}
	rng := rand.New(rand.NewSource(9))
	vals := make([][]int, side)
	for y := range vals {
		vals[y] = make([]int, side)
		for x := range vals[y] {
			vals[y][x] = rng.Intn(32)
			load(m, GridCell(n, x, y), src, vals[y][x])
		}
	}
	s.(seqContext).Everywhere()
	for _, d := range compass {
		before := m.Cycles()
		s.(seqNews).NewsMove(dst, src, d.dir)
		if used := (m.Cycles() - before) / 3; used > 2*int(src.Len)+2 {
			return fmt.Errorf("NewsMove of a %d-bit field took %d nano-instructions; %d are enough", src.Len, used, src.Len+1)
		}
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				nx, ny := (x+d.dx+side)%side, (y+d.dy+side)%side
				if got := read(m, GridCell(n, x, y), dst); got != vals[ny][nx] {
					return fmt.Errorf("NewsMove from the %s: the cell at column %d, row %d received %d, and its neighbour at column %d, row %d holds %d", d.name, x, y, got, nx, ny, vals[ny][nx])
				}
				if read(m, GridCell(n, x, y), src) != vals[y][x] {
					return fmt.Errorf("NewsMove changed the source field")
				}
			}
		}
	}
	return nil
}

func lifeNext(g [][]bit) [][]bit {
	side := len(g)
	out := make([][]bit, side)
	for y := range g {
		out[y] = make([]bit, side)
		for x := range g[y] {
			c := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if (dx != 0 || dy != 0) && g[(y+dy+side)%side][(x+dx+side)%side] {
						c++
					}
				}
			}
			out[y][x] = bit(c == 3 || c == 2 && bool(g[y][x]))
		}
	}
	return out
}

func runLife(n, generations int, g [][]bit) error {
	m, err := fullMachine(n)
	if err != nil {
		return err
	}
	alive := Field{0, 1}
	for y := range g {
		for x := range g[y] {
			m.Poke(GridCell(n, x, y), 0, g[y][x])
		}
	}
	for gen := 1; gen <= generations; gen++ {
		Built.Life(m, alive, 1)
		g = lifeNext(g)
		for y := range g {
			for x := range g[y] {
				if got := m.Peek(GridCell(n, x, y), 0); got != g[y][x] {
					return fmt.Errorf("%d by %d grid, generation %d: the cell at column %d, row %d is %d, want %d", len(g), len(g), gen, x, y, b2i(got), b2i(g[y][x]))
				}
			}
		}
	}
	return nil
}

func checkLife() error {
	for _, n := range []int{4, 6} {
		side := GridSide(n)
		rng := rand.New(rand.NewSource(11))
		g := make([][]bit, side)
		for y := range g {
			g[y] = make([]bit, side)
			for x := range g[y] {
				g[y][x] = rng.Intn(3) == 0
			}
		}
		if err := runLife(n, 8, g); err != nil {
			return err
		}
	}
	return nil
}

func checkGlider() error {
	const n = 4
	side := GridSide(n)
	g := make([][]bit, side)
	for y := range g {
		g[y] = make([]bit, side)
	}
	// placed so that it crosses the wrapped edge on its way
	for _, p := range [][2]int{{1, 0}, {2, 1}, {0, 2}, {1, 2}, {2, 2}} {
		g[(p[1]+12)%side][(p[0]+12)%side] = true
	}
	return runLife(n, 16, g)
}
