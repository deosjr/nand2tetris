// Package cm is a Connection Machine (W. Daniel Hillis, 1985) built one
// exercise at a time. See README.md for how to work through it and
// OUTLINE.md for where it is going.
//
// This file holds what is given: the types and numbers the exercises
// agree on. Everything else in the machine is yours to write, in files
// of your own in this folder.
package cm

import "fmt"

// Bit is one wire. Inside this package it is written bit, as in the other
// simulators of this repository; other packages say cm.Bit.
type Bit bool
type bit = Bit

// Nano is one nano-instruction: the only kind of instruction a cell
// knows. Every cell receives the same one at the same time.
//
// A cell reads the memory bits at A and B and the flag Read. Those three
// bits pick one entry from each truth table. The entry from Mem goes back
// into memory at A, the entry from Flag goes into the flag Write. Nothing
// is stored unless the flag Cond equals Sense.
//
// A truth table is eight bits. The three inputs a, b and f select bit
// number a*4 + b*2 + f.
type Nano struct {
	A, B  uint16 // memory addresses, 12 bits each
	Read  uint8  // flag that supplies the third input
	Write uint8  // flag that receives the flag result
	Cond  uint8  // flag that decides whether this cell takes part
	Sense bit    // the value Cond must have
	Mem   uint8  // truth table for the memory result
	Flag  uint8  // truth table for the flag result
	News  uint8  // which neighbour the NEWS flag listens to (set 4)
}

// String prints an instruction the way you would write it, with the truth
// tables in hexadecimal.
func (n Nano) String() string {
	return fmt.Sprintf("Nano{A: %d, B: %d, Read: %d, Write: %d, Cond: %d, Sense: %t, Mem: %#02x, Flag: %#02x, News: %d}",
		n.A, n.B, n.Read, n.Write, n.Cond, n.Sense, n.Mem, n.Flag, n.News)
}

// MemoryBits is the size of one cell's memory.
const MemoryBits = 4096

// The sixteen flags of a cell. 0 to 7 are general purpose. The numbering
// of the other eight is a choice made here; the thesis names them without
// numbering them.
const (
	FlagNews       = 8  // flag result of a grid neighbour (set 4)
	FlagCube       = 9  // unused here
	FlagRouterData = 10 // a message offered to the router (set 7)
	FlagRouterAck  = 11 // the router's answer (set 7)
	FlagDaisy      = 12 // unused here
	FlagParity     = 13 // unused here
	FlagInput      = 14 // unused here
	FlagZero       = 15 // always reads 0; what is written to it is lost
)

// Directions for Nano.News.
const (
	North = iota
	East
	West
	South
)

// Field is a run of bits at the same address in every cell, least
// significant bit first.
type Field struct{ Addr, Len uint16 }

// Machine is the whole array of cells as the later sets use it. Set 2
// builds it one method at a time; from set 3 on your machine needs them
// all.
type Machine interface {
	Dim() int   // n: the machine has 2^n chips
	Cells() int // 16 cells per chip
	Exec(Nano)
	Global() bit
	Peek(cell int, addr uint16) bit
	Poke(cell int, addr uint16, v bit)
	Flag(cell int, flag uint8) bit
	SetFlag(cell int, flag uint8, v bit)
	Cycles() int
}

// GridCell is the address of the cell at column x, row y of the grid. A
// chip holds a 4 by 4 block of cells, numbered row by row. The chips
// themselves form a square of side 2^(n/2), also numbered row by row.
// The address of a cell is its chip number times 16 plus its number
// within the chip. Row 0 is the north edge.
func GridCell(n, x, y int) int {
	w := 1 << (n / 2)
	return ((y/4)*w+x/4)<<4 | (y%4)*4 + x%4
}

// GridSide is the number of cells along one edge of the grid.
func GridSide(n int) int { return 4 << (n / 2) }

// Message is a message on its way through the router network (set 7).
type Message struct {
	Rel  uint16 // the wires it still has to cross: bit k set means wire k
	Proc uint8  // which of the 16 cells at the destination router
	Mem  uint16 // where in that cell's memory the data goes
	Data []bit  // least significant bit first
}

// MessageFields says where in a cell's memory an outgoing message lies:
// the same four parts as a Message, each as a field (set 7).
type MessageFields struct{ Rel, Proc, Mem, Data Field }
