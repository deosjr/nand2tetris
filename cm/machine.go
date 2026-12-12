package cm

import "math"

func init() {
	Built.NewMachine = NewMachine
	Built.Abs = AbsNano
	Built.AnyEquals = AnyNano
}

type Unit struct {
	chip *Chip
	mem  [4096]uint16 // physically, 4x 4-bit RAM of 4096 words, sharing address
}

func NewUnit() *Unit {
	return &Unit{
		chip: NewChip().(*Chip),
	}
}

func (u *Unit) Exec(ins Nano) bit {
	a := u.mem[ins.A]
	u.chip.LoadA(a)
	b := u.mem[ins.B]
	u.chip.LoadB(b)
	pins, global := u.chip.Store(ins)
	u.mem[ins.A] = pins
	return global
}

type CM1 struct {
	units  []*Unit
	global bool
	dim    int
	cycles int
}

func NewMachine(n int) any {
	num := int(math.Pow(2, float64(n)))
	units := make([]*Unit, num)
	for i := 0; i < num; i++ {
		units[i] = NewUnit()
	}
	return &CM1{
		units: units,
		dim:   n,
	}
}

func (cm *CM1) Cells() int {
	return len(cm.units) * 16
}

//              cell 0   cell 1   ...   cell 15 | cell 16  ...  cell 31 | ...
//address 0       .        .              .     |    .            .     |
//address 1       .        .              .     |    .            .     |
//...
//address 100     .        .              .     |    .       X          |
//...
//address 4095    .        .              .     |    .            .     |
//              \______ unit 0's memory ______/   \__ unit 1's memory _/

func (cm *CM1) Peek(cell int, addr uint16) bit {
	unit := cell / 16
	x := uint16(cell % 16)
	return nthBit16(cm.units[unit].mem[addr], x)
}

func (cm *CM1) Poke(cell int, addr uint16, v bit) {
	unit := cell / 16
	bits := toBit16(cm.units[unit].mem[addr])
	bits[cell%16] = v
	cm.units[unit].mem[addr] = fromBit16(bits)
}

func (cm *CM1) Exec(ins Nano) {
	cm.global = false
	for _, unit := range cm.units {
		global := unit.Exec(ins)
		cm.global = cm.global || bool(global)
	}
	cm.cycles += 3
}

func (cm *CM1) Global() bit {
	return bit(cm.global)
}

func (cm *CM1) Cycles() int {
	return cm.cycles
}

func (cm *CM1) Dim() int {
	return cm.dim
}

func (cm *CM1) Flag(cell int, flag uint8) bit {
	unit := cell / 16
	return cm.units[unit].chip.Flag(cell%16, flag)
}

func (cm *CM1) SetFlag(cell int, flag uint8, v bit) {
	unit := cell / 16
	cm.units[unit].chip.SetFlag(cell%16, flag, v)
}

func AbsNano(f Field) []Nano {
	var instrs []Nano
	signIdx := f.Addr + f.Len - 1
	signInstr := Nano{
		A:     signIdx,
		B:     signIdx,                // irrelevant, idiomatic A
		Read:  FlagZero,               // irrelevant
		Write: 0,                      // store flag bit in flags[0]
		Cond:  FlagZero, Sense: false, // ie always
		Mem:  0b11110000, // value of A, written back unchanged
		Flag: 0b11110000, // value of A, since A is the sign bit
	}
	instrs = append(instrs, signInstr)

	// addition:
	// Mem  = 0x96 = 1001 0110 -> XOR
	// Flag = 0xE8 = 1110 1000 -> 2+
	// same logic but with A flipped (and ignoring B):
	// Mem  = 0xA5 = 1010 0101 -> XOR
	// Flag = 0x0A = 0000 1010 -> 2+
	for i := 0; i < int(f.Len); i++ {
		instr := Nano{
			A:     f.Addr + uint16(i),
			B:     f.Addr + uint16(i),
			Read:  1,
			Write: 1,
			Cond:  0, Sense: true,
			Mem:  0b10100101,
			Flag: 0b00001010,
		}
		if i == 0 {
			instr.Read = 0 // known to be 1 if we run this instr
		}
		instrs = append(instrs, instr)
	}
	return instrs
}

func AnyNano(f Field, value int) []Nano {
	// can be done without this extra instruction
	// by reading the zero flag as 0 and flipping the tables
	// to guarantee a 1 into the first instruction read
	instrs := []Nano{
		{Read: FlagZero, Write: 1, Cond: FlagZero, Mem: 0xF0, Flag: 0x55}, // set flag 1 unconditionally
	}
	var flagBitIsZero uint8 = 0b00001010
	var flagBitIsOne uint8 = 0b10100000
	for i := 0; i < int(f.Len); i++ {
		flagTable := flagBitIsZero
		if value&(1<<i) != 0 {
			flagTable = flagBitIsOne
		}
		instrs = append(instrs, Nano{
			A:    f.Addr + uint16(i),
			B:    f.Addr + uint16(i), // ignore B
			Read: 1, Write: 1,
			Cond: FlagZero, // always
			Mem:  0xF0,     // value of A, unchanged
			Flag: flagTable,
		})
	}
	return instrs
}
