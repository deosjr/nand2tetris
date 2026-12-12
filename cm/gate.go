package cm

// primitive, uses builtin go
func Nand(a, b bit) bit {
	return !(a && b)
}

// rest is not primitive, derives from Nand
func Not(in bit) bit {
	return !in //Nand(in, in)
}

func And(a, b bit) bit {
	return a && b //Not(Nand(a, b))
}

func Or(a, b bit) bit {
	return a || b //Nand(Not(a), Not(b))
}

func Xor(a, b bit) bit {
	return (!a && b) || (a && !b)
	// without this declaration we would have to calculate nandab twice
	//nandab := Nand(a, b)
	//return Nand(Nand(a, nandab), Nand(b, nandab))
}

func Mux(a, b, sel bit) bit {
	if sel {
		return b
	}
	return a
	//return Or(And(a, Not(sel)), And(b, sel))
}

func DMux(in, sel bit) (bit, bit) {
	return in && !sel, in && sel
	//return And(in, Not(sel)), And(in, sel)
}

func And8(a, b [8]bit) (out [8]bit) {
	for i := 0; i < 8; i++ {
		out[i] = And(a[i], b[i])
	}
	return out
}

func Or8(a, b [8]bit) (out [8]bit) {
	for i := 0; i < 8; i++ {
		out[i] = Or(a[i], b[i])
	}
	return out
}

func Mux8(a, b [8]bit, sel bit) (out [8]bit) {
	if sel {
		return b
	}
	return a
}

func Not12(in [12]bit) (out [12]bit) {
	for i := 0; i < 12; i++ {
		out[i] = Not(in[i])
	}
	return out
}

func And12(a, b [12]bit) (out [12]bit) {
	for i := 0; i < 12; i++ {
		out[i] = And(a[i], b[i])
	}
	return out
}

func Or12(a, b [12]bit) (out [12]bit) {
	for i := 0; i < 12; i++ {
		out[i] = Or(a[i], b[i])
	}
	return out
}

func Xor12(a, b [12]bit) (out [12]bit) {
	for i := 0; i < 12; i++ {
		out[i] = Xor(a[i], b[i])
	}
	return out
}

func Mux12(a, b [12]bit, sel bit) (out [12]bit) {
	if sel {
		return b
	}
	return a
}

func Or12Way(in [12]bit) bit {
	out := in[0]
	for i := 1; i < 12; i++ {
		out = Or(out, in[i])
	}
	return out
}

func Not16(in [16]bit) (out [16]bit) {
	for i := 0; i < 16; i++ {
		out[i] = Not(in[i])
	}
	return out
}

func And16(a, b [16]bit) (out [16]bit) {
	for i := 0; i < 16; i++ {
		out[i] = And(a[i], b[i])
	}
	return out
}

func Or16(a, b [16]bit) (out [16]bit) {
	for i := 0; i < 16; i++ {
		out[i] = Or(a[i], b[i])
	}
	return out
}

func Xor16(a, b [16]bit) (out [16]bit) {
	for i := 0; i < 16; i++ {
		out[i] = Xor(a[i], b[i])
	}
	return out
}

func Mux16(a, b [16]bit, sel bit) (out [16]bit) {
	if sel {
		return b
	}
	return a
}

func Or16Way(in [16]bit) bit {
	out := in[0]
	for i := 1; i < 16; i++ {
		out = Or(out, in[i])
	}
	return out
}

func nthBit8(in uint8, n uint8) bit {
	if n > 8 {
		panic("expected 0<=n<8")
	}
	b := in & (1 << n)
	return b != 0
}

// note: least significant bit first!
func toBit8(in uint8) (out [8]bit) {
	for i := 0; i < 8; i++ {
		out[i] = nthBit8(in, uint8(i))
	}
	return out
}

func fromBit8(in [8]bit) uint8 {
	var out uint8
	for i := 0; i < 8; i++ {
		if in[i] {
			out += (1 << i)
		}
	}
	return out
}

func nthBit16(in uint16, n uint16) bit {
	if n > 16 {
		panic("expected 0<=n<16")
	}
	b := in & (1 << n)
	return b != 0
}

// note: least significant bit first!
func toBit16(in uint16) (out [16]bit) {
	for i := 0; i < 16; i++ {
		out[i] = nthBit16(in, uint16(i))
	}
	return out
}

func fromBit16(in [16]bit) uint16 {
	var out uint16
	for i := 0; i < 16; i++ {
		if in[i] {
			out += (1 << i)
		}
	}
	return out
}
