package main

// A Port is one of the sixteen I/O ports of the SAP-3: 0 to 7 are inputs,
// 8 to 15 are outputs. A port is a component like any other in this
// simulator: during a clock cycle the processor sends it signals, and it
// acts on them when the clock ticks.
//
// An input port drives the I/O bus with Out while the processor reads it,
// and SendRead tells it that this is happening. An output port sees the
// I/O bus on SendIn and latches it on the tick where SendLoad is high.
type Port interface {
	SendIn(uint16)
	SendLoad(bool)
	SendRead(bool)
	Out() uint16
	ClockTick()
}

// latchPort is a port with nothing attached to it: a plain register.
type latchPort struct{ *BuiltinRegister16 }

func (latchPort) SendRead(bool) {}

// TapeReader is an input port: a reel of 16-bit frames under a read head.
// Out is the frame under the head. A read moves the head on by one when
// the clock ticks, so the register that takes the frame and the head that
// leaves it change on the same clock edge. Past its end the tape reads as
// zero.
type TapeReader struct {
	tape []uint16
	head int // index of the frame under the head: the number of reads so far
	read bool
}

func (tr *TapeReader) SendIn(uint16) {}
func (tr *TapeReader) SendLoad(bool) {}

func (tr *TapeReader) SendRead(read bool) {
	tr.read = read
}

func (tr *TapeReader) Out() uint16 {
	if tr.head >= len(tr.tape) {
		return 0
	}
	return tr.tape[tr.head]
}

func (tr *TapeReader) ClockTick() {
	if tr.read {
		tr.head++
	}
}

// position is one past the frame under the head, and never past the end
// of the tape. The tooling's arithmetic on the token tape (where an error
// was, how far the prelude has been read) was written when the frame
// waiting to be read counted as already taken, and still counts that way.
func (tr *TapeReader) position() int {
	if tr.head+1 > len(tr.tape) {
		return len(tr.tape)
	}
	return tr.head + 1
}

// TapeWriter is an output port: a latch that also punches every value it
// latches onto a tape. Out is the value written last.
type TapeWriter struct {
	tape []uint16
	in   uint16
	last uint16
	load bool
}

func (tw *TapeWriter) SendIn(in uint16) {
	tw.in = in
}

func (tw *TapeWriter) SendLoad(load bool) {
	tw.load = load
}

func (tw *TapeWriter) SendRead(bool) {}

func (tw *TapeWriter) Out() uint16 {
	return tw.last
}

func (tw *TapeWriter) ClockTick() {
	if tw.load {
		tw.last = tw.in
		tw.tape = append(tw.tape, tw.in)
	}
}
