package cm

func init() {
	Built.ALU = ALU
	Built.NewCell = NewMemCell
	Built.SubtractFlagTable = SubtractFlagTable
}

type MemCell struct {
	flags [16]bit
	// actual cell does not have its own memory!
	mem [4096]bit // 12 bit addressed
}

func NewMemCell() any {
	return &MemCell{}
}

func (c *MemCell) Flag(flag uint8) bit {
	return c.flags[flag]
}

func (c *MemCell) SetFlag(flag uint8, v bit) {
	if !c.flagWrites(flag) {
		return
	}
	c.flags[flag] = v
}

func (c *MemCell) flagWrites(flag uint8) bool {
	/*
	  Only flags 0 to 7 and the router-data flag (10) can be written. A write
	  to any other flag is lost, which is how the zero flag gets its
	  behaviour.
	*/
	if flag > 7 && flag != 10 {
		return false
	}
	return true
}

func (c *MemCell) Peek(addr uint16) bit {
	return c.mem[addr]
}

func (c *MemCell) Poke(addr uint16, v bit) {
	c.mem[addr] = v
}

func (c *MemCell) Step(ins Nano) (flagResult, stored bit) {
	/*
		For one nano-instruction (the type Nano in
		  given.go) the cell:

		    reads the memory bit at address A and the one at address B,
		    reads the flag named Read,
		    looks the three bits up in the tables Mem and Flag (your ALU),
		    writes the memory result back to address A,
		    writes the flag result to the flag named Write.

		  The real cell took three clock cycles for this, one per memory access:
		  load A, load B, store.

		  Step returns two bits that the rest of the machine will want later: the
		  flag result (whether or not it was kept), and whether this cell stored
		  anything.
	*/

	a := c.Peek(ins.A)
	b := c.Peek(ins.B)
	f := c.Flag(ins.Read)
	mem := ALUMux(ins.Mem, a, b, f)
	flag := ALUMux(ins.Flag, a, b, f)
	// todo: as gates (?)
	store := c.Flag(ins.Cond) == ins.Sense
	if store {
		c.Poke(ins.A, mem)
		c.SetFlag(ins.Write, flag)
	}
	return flag, bit(store)
}

func ALUMux(table uint8, a, b, c bit) bit {
	t := toBit8(table)
	return Mux(
		Mux(
			Mux(t[0], t[1], c),
			Mux(t[2], t[3], c), b),
		Mux(
			Mux(t[4], t[5], c),
			Mux(t[6], t[7], c), b), a)
}

func ALU(memTable, flagTable uint8, a, b, f bit) (mem, flag bit) {
	return ALUMux(memTable, a, b, f), ALUMux(flagTable, a, b, f)
}

/*
The MemCell does addition. This is the example Hillis gives in section 4.6.
An 8-bit number at 1000 to 1007 is added to one at 2000 to 2007 by
eight instructions, one per bit, lowest bit first:

	A = 2000+i   B = 1000+i   Write = flag 1
	Mem  = 0x96   "an odd number of the three inputs is 1": the sum bit
	Flag = 0xE8   "two or more of the three inputs are 1":  the carry
	Read = flag 1, except in the first instruction, where it is the
	       zero flag: there is no carry yet

It is your FullAdder from the Hack ALU, with the loop over the bits
moved out of the wiring and into time. The cell does not know it is
adding. A machine word can be as wide as you care to loop.
NOTE: It writes the answer back into A

Mem  = 0x96 = 1001 0110
Flag = 0xE8 = 1110 1000

Now to make it do subtraction:

		In an addition the flag carries "one too many" upwards. In a
	    subtraction it carries "one too few": a borrow. When is there a borrow
	    out of a bit, given a, b and the borrow coming in?

Flag = 0x8E = 1000 1110
*/
const SubtractFlagTable = 0x8E
