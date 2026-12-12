package main

import "github.com/deosjr/nand2tetris/cm"

// Sets 5 and 6 of the Connection Machine exercises (see ../cm) are built
// here: the SAP3 running Forth becomes the machine's sequencer.
//
//	go test -run TestCM -v
//
// prints what to build next. You write three things:
//
//   - a device that sits on ports of the SAP3 and drives a cm.Machine,
//     in a Go file of your own in this folder, registered below;
//   - Forth, in forth/cm.fs, read straight after the prelude;
//   - for set 6, two programs in forth/life.fs and forth/collatz.fs;
//   - for set 8, forth/route.fs (read after cm.fs) and forth/path.fs;
//   - for set 9, forth/seq.fs (read after route.fs);
//   - for set 10, forth/lisp.fs, read straight after the prelude on a
//     second SAP3 that has nothing to do with the files above;
//   - for set 11, forth/cmlisp.fs (read after lisp.fs), and Scheme in
//     lisp/pvar.scm and lisp/path.scm;
//   - for set 12, Scheme in lisp/j.scm.
//
// The assembler in forth/assembler.fs is not loaded for these exercises:
// the memory is needed. Put the few instruction words you need for CODE
// definitions in forth/cm.fs itself.
var CM struct {
	// Attach puts your device on the SAP3's ports and connects it to m.
	// Which ports, and what goes over them, is yours to decide.
	Attach func(cpu *SAP3, m cm.Machine)

	// AttachFIFOs (set 9) puts two queues on the SAP3's ports: one that
	// the SAP3 reads macro-instructions from, with a way for it to see
	// whether a word is waiting, and one that it writes answers to. It
	// returns the other ends: put adds a word to the first queue, take
	// removes a word from the second and says whether there was one.
	AttachFIFOs func(cpu *SAP3) (put func(uint16), take func() (uint16, bool))

	// AttachPairMemory (set 10) puts a pair memory on the ports of the
	// SAP3 that will run the Lisp: a car RAM and a cdr RAM of 16-bit
	// words. It returns the two memories themselves, so that a check
	// can save what the Lisp built and put it back.
	AttachPairMemory func(cpu *SAP3) (car, cdr []uint16)

	// AttachHost (set 11) gives the Lisp machine the far ends of the two
	// queues of set 9, on ports of its own: one to write
	// macro-instruction words to, one to read an answer from, and one
	// that says whether an answer is waiting.
	AttachHost func(host *SAP3, put func(uint16), take func() (uint16, bool))
}

var (
	cmForthPath   = "forth/cm.fs"
	cmLifePath    = "forth/life.fs"
	cmCollatzPath = "forth/collatz.fs"
	cmRoutePath   = "forth/route.fs"
	cmPathPath    = "forth/path.fs"
	cmSeqPath     = "forth/seq.fs"
	cmLispPath    = "forth/lisp.fs"
	cmLinkPath    = "forth/cmlisp.fs"
	cmPvarPath    = "lisp/pvar.scm"
	cmWavePath    = "lisp/path.scm"
	cmJPath       = "lisp/j.scm"
	cmTickCap     = 400_000_000
	cmNote        string // something a check wants said even when it passes
	_             = cm.MemoryBits
)
