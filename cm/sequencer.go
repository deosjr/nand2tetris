package cm

func init() {
	Built.NewSequencer = NewSequencer
	Built.Collatz = Collatz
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
	s.add(dst, src, FlagContext)
}

func (s *Sequencer) add(dst, src Field, cond uint8) {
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
			Cond: cond, Sense: true, // if flag[cond] == 1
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

func (s *Sequencer) Mul(dst, a, b Field) {
	s.machine.Exec(Nano{
		Cond: FlagContext, Sense: true,
		A: b.Addr, B: b.Addr,
		Mem:  0xF0, // keep A
		Flag: 0xCC, // least-valued bit of B
		Read: FlagZero, Write: 2,
	})

	// if least-value bit is 0, zero dst out
	// otherwise copy A into the destination
	for i := 0; i < int(dst.Len); i++ {
		// padding zeroes if len(a) < len(dst)
		if i >= int(a.Len) {
			s.machine.Exec(Nano{
				Cond: FlagContext, Sense: true,
				A:   dst.Addr + uint16(i),
				B:   dst.Addr + uint16(i),
				Mem: 0x0, Write: FlagZero,
			})
			continue
		}
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true, // if flag[context] == 1
			A:    dst.Addr + uint16(i),
			B:    a.Addr + uint16(i),
			Mem:  0x88,
			Read: 2, Write: FlagZero,
		})
	}

	// for the remaining bits of B that fit into dst,
	// check and AND them with the context flag.
	for i := 1; i < int(dst.Len); i++ {
		if i >= int(b.Len) {
			return
		}
		i16 := uint16(i)
		s.machine.Exec(Nano{
			Cond: FlagZero, // always/everyone
			A:    b.Addr + i16,
			B:    b.Addr + i16,
			Mem:  0xF0, // keep A
			Flag: 0x88, // next bit of B AND context
			Read: FlagContext, Write: 2,
		})
		// we don't need to shift, we can read A at an offset
		dstField := Field{dst.Addr + i16, dst.Len - i16}
		aLen := a.Len
		if aLen > dstField.Len {
			aLen = dstField.Len
		}
		aField := Field{a.Addr, aLen}
		s.add(dstField, aField, 2)
	}
}

func (s *Sequencer) Any(b Field) bit {
	s.machine.Exec(Nano{
		Cond: FlagContext, Sense: true,
		A: b.Addr, B: b.Addr,
		Mem: 0xF0, Flag: 0xF0,
		Read: FlagZero, Write: FlagZero,
	})
	return s.machine.Global()
}

func (s *Sequencer) Max(f Field) (value int, found bit) {
	for i := int(f.Len) - 1; i >= 0; i-- {
		addr := f.Addr + uint16(i)
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true,
			A: addr, B: addr,
			Mem: 0xF0, Flag: 0xF0,
			Read: FlagZero, Write: FlagZero,
		})
		// if _any_ cell has this bit set, max has it
		// so drop all cells that do not have it set
		// if not, no cells drop out of context here
		if !s.machine.Global() {
			continue
		}
		value = value | (1 << i)
		s.machine.Exec(Nano{
			Cond: FlagContext, Sense: true,
			A: addr, B: addr,
			Mem: 0xF0, Flag: 0xF0,
			Read: FlagZero, Write: FlagContext,
		})
		if s.machine.Global() == false {
			// candidate set is empty, give up early
			found = false
			break
		}
		found = true
	}
	return value, found
}

func (s *Sequencer) PickOne(self Field) (cell int, found bit) {
	// pick a 'random' cell out of context, given that each cell
	// stores its own address in the 'self' Field
	return s.Max(self)
}

// Collatz runs 3n+1 (odd) or n/2 (even) until 1
// each cell starts loaded with its own address in n
// and the answer field steps starts at 0, counting iterations
// Memory from free and upward is available as scratch
// TODO: this can be made way more efficient!
func Collatz(m Machine, n, steps Field, free uint16) {
	s := NewSequencer(m).(*Sequencer)
	oneConstField := Field{Addr: free, Len: n.Len} // has to be n.Len for Equal
	threeConstField := Field{Addr: free + n.Len, Len: 2}
	equalField := Field{Addr: free + n.Len + 2, Len: 1}
	lowBitField := Field{Addr: free + n.Len + 3, Len: 1}
	ctxField := Field{Addr: free + n.Len + 4, Len: 1}
	s.Everywhere()
	s.Const(oneConstField, 1) // store 1 to compare to
	s.Const(threeConstField, 3)
	for {
		s.Everywhere()
		s.Equal(equalField, n, oneConstField)
		s.Not(equalField)
		s.Where(equalField)
		if !s.machine.Global() {
			// everything left in context = 1
			break
		}
		s.Add(steps, Field{oneConstField.Addr, 1}) // steps++

		s.Move(lowBitField, Field{n.Addr, 1}) // low bit of n = 0 (even) or 1 (odd)
		s.Move(ctxField, lowBitField)
		s.Where(ctxField)
		if s.machine.Global() {
			// odd numbers
			s.Move(oneConstField, n)
			s.Mul(n, oneConstField, threeConstField)
			s.Const(oneConstField, 1)
			s.Add(n, Field{oneConstField.Addr, 1})
			s.Not(ctxField)
		}
		s.Where(equalField)
		s.Not(lowBitField)
		s.Where(lowBitField)
		if s.machine.Global() {
			// even numbers
			s.ShiftRight(n)
			s.Not(lowBitField)
		}
	}
}
