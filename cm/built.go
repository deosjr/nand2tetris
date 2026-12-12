package cm

// Built is how you tell the exercises what you have built. In a file of
// your own, fill in the entries as you go:
//
//	func init() {
//		Built.ALU = alu
//		Built.NewCell = func() any { return new(cell) }
//	}
//
// An exercise counts as started once the entry it needs is there and, for
// the entries of type any, once the value has the methods the exercise
// asks for. Until then `go test -run TestExercises -v` skips it and tells
// you what to build next. The folder compiles with every entry empty.
var Built struct {
	// Set 1: one cell.
	ALU               func(memTable, flagTable uint8, a, b, f bit) (mem, flag bit)
	NewCell           func() any
	SubtractFlagTable uint8

	// Set 2: the array.
	NewChip        func() any
	NewMachine     func(n int) any
	Abs            func(f Field) []Nano
	AnyEquals      func(f Field, value int) []Nano
	NewFastMachine func(n int) any

	// Set 3: from bits to numbers.
	NewSequencer func(m Machine) any
	Collatz      func(m Machine, n, steps Field, free uint16)

	// Set 4: neighbours.
	Life func(m Machine, alive Field, free uint16)

	// Set 7: the router.
	CubeNeighbour   func(router, wire int) int
	RelativeAddress func(from, to int) uint16
	NewRouter       func(m Machine, buffers int) any
	SendAll         func(m Machine, router any, who, dest, data Field, at uint16, self Field, free uint16)
}
