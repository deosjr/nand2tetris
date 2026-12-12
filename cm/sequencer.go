package cm

func init() {
	Built.NewSequencer = NewSequencer
}

type Sequencer struct {
	machine Machine
}

const FlagContext = 7

func NewSequencer(m Machine) any {
	return &Sequencer{m}
}

func (s *Sequencer) Everywhere() {
	// set context flag unconditionally
	s.machine.Exec(Nano{
		Cond:  FlagZero,                // always
		Mem:   0xF0,                    // keep A
		Write: FlagContext, Flag: 0xFF, // set flag[context] = 1
	})
}

func (s *Sequencer) Where(b Field) {
	if b.Len != 1 {
		panic("incorrect where")
	}
	s.machine.Exec(Nano{
		Cond:  FlagZero, // always
		A:     b.Addr,
		Mem:   0xF0, // keep A
		Write: FlagContext,
		Flag:  0xF0, // set flag[context] = A
	})
}

func (s *Sequencer) Const(dst Field, n int) {
	for i := 0; i < int(dst.Len); i++ {
		var bitValue uint8
		if n&(1<<i) != 0 {
			bitValue = 0xFF
		}
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     dst.Addr + uint16(i),
			B:     dst.Addr + uint16(i), // ignored
			Mem:   bitValue,
			Write: FlagZero, // ignored
		})
	}
}

func (s *Sequencer) Move(dst, src Field) {
	if src.Len != dst.Len {
		panic("invalid move")
	}
	for i := 0; i < int(dst.Len); i++ {
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     dst.Addr + uint16(i),
			B:     src.Addr + uint16(i),
			Mem:   0xCC,     // value of B
			Write: FlagZero, // ignored
		})
	}
}

func (s *Sequencer) Not(dst Field) {
	for i := 0; i < int(dst.Len); i++ {
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     dst.Addr + uint16(i),
			Mem:   0x0F,     // flipped value of A
			Write: FlagZero, // ignored
		})
	}
}

func (s *Sequencer) And(dst, src Field) {
	if src.Len != dst.Len {
		panic("invalid and")
	}
	for i := 0; i < int(dst.Len); i++ {
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     dst.Addr + uint16(i),
			B:     src.Addr + uint16(i),
			Mem:   0xC0,     // A & B
			Write: FlagZero, // ignored
		})
	}
}

func (s *Sequencer) Or(dst, src Field) {
	if src.Len != dst.Len {
		panic("invalid or")
	}
	for i := 0; i < int(dst.Len); i++ {
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     dst.Addr + uint16(i),
			B:     src.Addr + uint16(i),
			Mem:   0xFC,     // A | B
			Write: FlagZero, // ignored
		})
	}
}

func (s *Sequencer) Xor(dst, src Field) {
	if src.Len != dst.Len {
		panic("invalid xor")
	}
	for i := 0; i < int(dst.Len); i++ {
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     dst.Addr + uint16(i),
			B:     src.Addr + uint16(i),
			Mem:   0x3C,     // A ^ B
			Write: FlagZero, // ignored
		})
	}
}

func (s *Sequencer) Add(dst, src Field) {
	if dst.Len < src.Len {
		panic("invalid add")
	}
	for i := 0; i < int(dst.Len); i++ {
		var carry uint8 = 1
		if i == 0 {
			carry = FlagZero
		}
		a := dst.Addr + uint16(i)
		b := src.Addr + uint16(i)
		var mem uint8 = 0x96  // odd number of 1s
		var flag uint8 = 0xE8 // two or more 1s
		if i >= int(src.Len) {
			// ignoring B
			mem = 0x5A
			flag = 0xA0
			b = a
		}
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     a,
			B:     b,
			Mem:   mem,
			Flag:  flag,
			Read:  carry,
			Write: 1, // carry
		})
	}
}

func (s *Sequencer) Sub(dst, src Field) {
	if dst.Len < src.Len {
		panic("invalid sub")
	}
	for i := 0; i < int(dst.Len); i++ {
		var carry uint8 = 1
		if i == 0 {
			carry = FlagZero
		}
		a := dst.Addr + uint16(i)
		b := src.Addr + uint16(i)
		var mem uint8 = 0x96  // odd number of 1s
		var flag uint8 = 0x8E // borrow
		if i >= int(src.Len) {
			// ignoring B
			mem = 0x5A
			flag = 0xA0
			b = a
		}
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:     a,
			B:     b,
			Mem:   mem,
			Flag:  flag,
			Read:  carry,
			Write: 1, // carry
		})
	}
}

func (s *Sequencer) Negate(dst Field) {
	for i := 0; i < int(dst.Len); i++ {
		var carry uint8 = 1
		if i == 0 {
			carry = FlagContext // start with carry=1
		}
		a := dst.Addr + uint16(i)
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A: a, B: a,
			// same logic as for AbsNano, flip(x) + x = all ones = -1
			// so flip(x) = -x-1 and negate(x) is therefore flip(x)+1
			Mem:   0b10100101,
			Flag:  0b00001010,
			Read:  carry,
			Write: 1, // carry
		})
	}
}

func (s *Sequencer) Equal(dst, a, b Field) {
	if dst.Len != 1 {
		panic("incorrect equal")
	}
	if a.Len != b.Len {
		panic("incorrect equal")
	}
	for i := 0; i < int(a.Len); i++ {
		var read uint8 = 1
		if i == 0 {
			read = FlagContext // 1 in the cells that matter
		}
		s.machine.Exec(Nano{
			Cond:  FlagZero, // always
			A:     a.Addr + uint16(i),
			B:     b.Addr + uint16(i),
			Mem:   0xF0,       // keep A
			Flag:  0b10000010, // flag=1, A=B
			Read:  read,
			Write: 1,
		})
	}
	s.machine.Exec(Nano{
		Cond: FlagContext, Sense: true, // all cells in context
		A:    dst.Addr,
		B:    dst.Addr,
		Mem:  0xAA, // flag=1
		Read: 1, Write: FlagZero,
	})
}

func (s *Sequencer) Less(dst, a, b Field) {
	if dst.Len != 1 {
		panic("incorrect less")
	}
	if a.Len != b.Len {
		panic("incorrect less")
	}
	for i := 0; i < int(a.Len); i++ {
		var read uint8 = 1
		if i == 0 {
			read = FlagZero // guarantee borrow=0 at start
		}
		s.machine.Exec(Nano{
			Cond:  FlagZero, // always
			A:     a.Addr + uint16(i),
			B:     b.Addr + uint16(i),
			Mem:   0xF0, // keep A
			Flag:  0x8E, // borrow
			Read:  read,
			Write: 1,
		})
	}
	s.machine.Exec(Nano{
		Cond: FlagContext, Sense: true, // all cells in context
		A:    dst.Addr,
		B:    dst.Addr,
		Mem:  0xAA, // flag=1
		Read: 1, Write: FlagZero,
	})
}

func (s *Sequencer) ShiftLeft(f Field) {
	for i := 0; i < int(f.Len); i++ {
		var read uint8 = 1
		if i == 0 {
			read = FlagZero // overwrite first bit with 0
		}
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // all cells in context
			A:     f.Addr + uint16(i),
			B:     f.Addr + uint16(i),
			Mem:   0xAA, // flag=1
			Flag:  0xF0, // value of A
			Read:  read,
			Write: 1,
		})
	}
}

func (s *Sequencer) ShiftRight(f Field) {
	for i := int(f.Len) - 1; i >= 0; i-- {
		var read uint8 = 1
		if i == int(f.Len)-1 {
			read = FlagZero // overwrite last bit with 0
		}
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // all cells in context
			A:     f.Addr + uint16(i),
			B:     f.Addr + uint16(i),
			Mem:   0xAA, // flag=1
			Flag:  0xF0, // value of A
			Read:  read,
			Write: 1,
		})
	}
}
