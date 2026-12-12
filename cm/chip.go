package cm

func init() {
	Built.NewChip = NewChip
}

type Cell [16]bit // ie flag bits
// only 0-7 are actual one-bit registers, the rest are wired connections

func (c *Cell) Flag(flag uint8) bit {
	return c[flag]
}

func (c *Cell) SetFlag(flag uint8, v bit) {
	if !c.flagWrites(flag) {
		return
	}
	c[flag] = v
}

func (c *Cell) flagWrites(flag uint8) bool {
	if flag > 7 && flag != 10 {
		return false
	}
	return true
}

func (c *Cell) Step(ins Nano, a, b bit) (flagResult, memResult bit) {
	f := c.Flag(ins.Read)
	flag := ALUMux(ins.Flag, a, b, f)
	mem := ALUMux(ins.Mem, a, b, f)
	store := c.Flag(ins.Cond) == ins.Sense
	if store {
		c.SetFlag(ins.Write, flag)
		return flag, mem
	}
	return false, a
}

type Chip struct {
	cells [16]*Cell
	A, B  uint16
}

func NewChip() any {
	cells := [16]*Cell{}
	for i := 0; i < 16; i++ {
		cells[i] = &Cell{}
	}
	return &Chip{cells: cells}
}

// pins is the result of looking up address A in the connected RAM
// these are stored per cell, but equivalently we keep the word in the chip
func (c *Chip) LoadA(pins uint16) {
	c.A = pins
}

func (c *Chip) LoadB(pins uint16) {
	c.B = pins
}

func (c *Chip) Flag(cell int, flag uint8) bit {
	return c.cells[cell].Flag(flag)
}

func (c *Chip) SetFlag(cell int, flag uint8, v bit) {
	if flag == 15 {
		return
	}
	// override normal flag restrictions (?)
	c.cells[cell][flag] = v
}

func (c *Chip) Store(ins Nano) (pins uint16, global bit) {
	a := toBit16(c.A)
	b := toBit16(c.B)
	p := [16]bit{}
	flagSet := false
	for i := 0; i < 16; i++ {
		flag, mem := c.cells[i].Step(ins, a[i], b[i])
		p[i] = mem
		flagSet = flagSet || bool(flag)
	}
	return fromBit16(p), bit(flagSet)
}
