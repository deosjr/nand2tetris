package cm

// The checks of set 7. Unlike the cell, the router is not compared with a
// model step by step: which message wins a wire is partly your choice. So
// most of these checks are about what must be true whatever you chose.

import (
	"fmt"
	"math/rand"
)

type routerCore interface {
	Send(router int, msg Message) bit
	Cycle()
	Held(router int) int
	Busy() bit
}
type routerStats interface {
	Peak() int
	Delivered() int
}
type routerOffer interface {
	Offer(f MessageFields)
}

func newRouter(n, buffers int) (Machine, any, error) {
	m, err := fullMachine(n)
	if err != nil {
		return nil, nil, err
	}
	if Built.NewRouter == nil {
		return nil, nil, fmt.Errorf("Built.NewRouter is not set")
	}
	return m, Built.NewRouter(m, buffers), nil
}

func routerHas[T any]() bool {
	_, r, err := newRouter(2, 7)
	return err == nil && has[T](r)
}

func dataBits(v, n int) []bit {
	out := make([]bit, n)
	for i := range out {
		out[i] = v>>i&1 == 1
	}
	return out
}

// message from one cell to another: len(data) bits to be put at address mem
func messageTo(from, to int, mem uint16, v, n int) (router int, msg Message) {
	return from >> 4, Message{Rel: uint16(from>>4 ^ to>>4), Proc: uint8(to & 15), Mem: mem, Data: dataBits(v, n)}
}

func checkCube() error {
	for _, r := range []int{0, 1, 5, 2047, 4095} {
		seen := map[int]bool{}
		for k := 0; k < 12; k++ {
			nb := Built.CubeNeighbour(r, k)
			if nb == r || nb < 0 || nb > 4095 || seen[nb] {
				return fmt.Errorf("CubeNeighbour(%d, %d) = %d: a router has twelve different neighbours, none of them itself", r, k, nb)
			}
			seen[nb] = true
			if back := Built.CubeNeighbour(nb, k); back != r {
				return fmt.Errorf("wire %d leads from router %d to %d, and from %d back to %d: a wire has two ends", k, r, nb, nb, back)
			}
			if rel := Built.RelativeAddress(r, nb); rel != 1<<k {
				return fmt.Errorf("RelativeAddress(%d, %d) = %#b; they are neighbours over wire %d, so it should be %#b", r, nb, rel, k, 1<<k)
			}
		}
	}
	if rel := Built.RelativeAddress(1234, 1234); rel != 0 {
		return fmt.Errorf("RelativeAddress of a router to itself is %#b, want 0", rel)
	}
	// following the wires named by a relative address gets you there
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		from, to := rng.Intn(4096), rng.Intn(4096)
		at := from
		for k := 0; k < 12; k++ {
			if Built.RelativeAddress(from, to)>>k&1 == 1 {
				at = Built.CubeNeighbour(at, k)
			}
		}
		if at != to {
			return fmt.Errorf("crossing the wires in RelativeAddress(%d, %d) from %d ends at %d", from, to, from, at)
		}
	}
	return nil
}

func checkPetit() error {
	const n = 4
	m, rr, err := newRouter(n, 7)
	if err != nil {
		return err
	}
	r := rr.(routerCore)
	cases := []struct{ from, to, mem, v int }{
		{5, 7, 300, 0x15},      // same chip
		{5, 16 + 9, 310, 0x0A}, // one wire
		{3, 255, 320, 0x1F},    // the opposite corner: every wire
		{200, 17, 330, 0x11},
	}
	for _, c := range cases {
		if r.Busy() {
			return fmt.Errorf("the network says it is busy with nothing in it")
		}
		m.Poke(c.to, uint16(c.mem)+7, true) // a bit already there must survive
		router, msg := messageTo(c.from, c.to, uint16(c.mem), c.v, 5)
		if !r.Send(router, msg) {
			return fmt.Errorf("an empty router refused a message")
		}
		if !r.Busy() || r.Held(router) != 1 {
			return fmt.Errorf("after Send: Busy %d and Held(%d) = %d, want 1 and 1", b2i(r.Busy()), router, r.Held(router))
		}
		r.Cycle()
		if r.Busy() {
			return fmt.Errorf("a lone message from cell %d to cell %d (relative address %#b) is still under way after one petit cycle", c.from, c.to, msg.Rel)
		}
		if got := read(m, c.to, Field{uint16(c.mem), 5}); got != c.v {
			return fmt.Errorf("message from cell %d to cell %d: the data at address %d is %#b, want %#b", c.from, c.to, c.mem, got, c.v)
		}
		if !m.Peek(c.to, uint16(c.mem)+7) {
			return fmt.Errorf("delivery wiped a bit that was already in the destination's memory, outside the message")
		}
		for cell := 0; cell < m.Cells(); cell++ {
			if cell != c.to && read(m, cell, Field{uint16(c.mem), 5}) != 0 {
				return fmt.Errorf("the message for cell %d also changed cell %d", c.to, cell)
			}
		}
	}
	return nil
}

func checkCollide() error {
	m, rr, err := newRouter(4, 7)
	if err != nil {
		return err
	}
	r := rr.(routerCore)
	for _, c := range []struct{ from, v int }{{3, 0b0101}, {200, 0b0011}} {
		router, msg := messageTo(c.from, 77, 400, c.v, 4)
		r.Send(router, msg)
	}
	for i := 0; i < 4 && r.Busy(); i++ {
		r.Cycle()
	}
	if got := read(m, 77, Field{400, 4}); got != 0b0111 {
		return fmt.Errorf("two messages for the same address carried 0101 and 0011; the cell holds %04b, want their OR, 0111", got)
	}
	return nil
}

// holdsBack reports whether a router sends only one of two messages that
// need the same wire.
func holdsBack() bool {
	_, rr, err := newRouter(4, 7)
	if err != nil {
		return false
	}
	r, ok := rr.(routerCore)
	if !ok {
		return false
	}
	r.Send(0, Message{Rel: 0b0100, Proc: 1, Mem: 500, Data: dataBits(1, 1)})
	r.Send(0, Message{Rel: 0b0100, Proc: 2, Mem: 500, Data: dataBits(1, 1)})
	r.Cycle()
	return r.Held(0) == 1
}

func checkPriority() error {
	m, rr, err := newRouter(4, 7)
	if err != nil {
		return err
	}
	r := rr.(routerCore)
	at := func(router, proc int) bit { return m.Peek(router<<4|proc, 500) }
	// two messages at router 0, both needing only wire 2
	r.Send(0, Message{Rel: 0b0100, Proc: 1, Mem: 500, Data: dataBits(1, 1)})
	r.Send(0, Message{Rel: 0b0100, Proc: 2, Mem: 500, Data: dataBits(1, 1)})
	r.Cycle()
	if !at(4, 1) || at(4, 2) {
		return fmt.Errorf("two messages needed wire 2 out of router 0. After one petit cycle the older one should have arrived and the newer one not; arrived: older %d, newer %d", b2i(at(4, 1)), b2i(at(4, 2)))
	}
	if r.Held(0) != 1 {
		return fmt.Errorf("the message that lost the wire should be waiting at router 0; Held(0) = %d", r.Held(0))
	}
	r.Cycle()
	if !at(4, 2) || r.Busy() {
		return fmt.Errorf("the message that waited should arrive in the second petit cycle")
	}
	// blocked on one wire, a message still crosses its other wires
	r.Send(0, Message{Rel: 0b0100, Proc: 3, Mem: 500, Data: dataBits(1, 1)})
	r.Send(0, Message{Rel: 0b1100, Proc: 4, Mem: 500, Data: dataBits(1, 1)})
	r.Cycle()
	if r.Held(8) != 1 {
		return fmt.Errorf("a message needing wires 2 and 3 lost wire 2 to an older message. It should still cross wire 3 in the same petit cycle and wait at router 8; Held(8) = %d, Held(0) = %d", r.Held(8), r.Held(0))
	}
	r.Cycle()
	if !at(12, 4) || r.Busy() {
		return fmt.Errorf("the message waiting at router 8 should reach router 12 in the next petit cycle")
	}
	// two messages that part ways do not hold each other up
	r.Send(0, Message{Rel: 0b0100, Proc: 5, Mem: 500, Data: dataBits(1, 1)})
	r.Send(0, Message{Rel: 0b0101, Proc: 6, Mem: 500, Data: dataBits(1, 1)})
	r.Cycle()
	if !at(4, 5) || !at(5, 6) {
		return fmt.Errorf("one message needs wire 2, the other wires 0 and 2. The second leaves over wire 0 first, so they never want the same wire at the same router; both should arrive in one petit cycle")
	}
	return nil
}

// refuses reports whether a full router turns a message away.
func refuses() bool {
	_, rr, err := newRouter(4, 3)
	if err != nil {
		return false
	}
	r, ok := rr.(routerCore)
	if !ok {
		return false
	}
	for i := 0; i < 20; i++ {
		if !r.Send(0, Message{Proc: uint8(i % 16), Mem: 500, Data: dataBits(1, 1)}) {
			return true
		}
	}
	return false
}

func checkBuffers() error {
	for _, buffers := range []int{3, 7} {
		_, rr, err := newRouter(4, buffers)
		if err != nil {
			return err
		}
		r := rr.(routerCore)
		for i := 0; i < buffers; i++ {
			if !r.Send(9, Message{Rel: 0b0010, Proc: uint8(i), Mem: 500, Data: dataBits(1, 1)}) {
				return fmt.Errorf("a router with %d buffers refused message number %d", buffers, i+1)
			}
		}
		if r.Send(9, Message{Rel: 0b0010, Mem: 500, Data: dataBits(1, 1)}) {
			return fmt.Errorf("a router with %d buffers accepted message number %d", buffers, buffers+1)
		}
		if r.Held(9) != buffers {
			return fmt.Errorf("Held(9) = %d, want %d", r.Held(9), buffers)
		}
		for i := 0; i < buffers+2 && r.Busy(); i++ {
			r.Cycle()
		}
		if r.Busy() {
			return fmt.Errorf("%d messages over one wire were not all delivered after %d petit cycles", buffers, buffers+2)
		}
	}
	return nil
}

// flood sends one message from every cell to the cells of chip 0, as fast
// as the routers take them, and reports how the network coped.
func flood(buffers int) error {
	const n = 4
	m, rr, err := newRouter(n, buffers)
	if err != nil {
		return err
	}
	r, st := rr.(routerCore), rr.(routerStats)
	pending := make([]bool, m.Cells())
	for c := range pending {
		pending[c] = true
	}
	left := m.Cells()
	cycles := 0
	for ; (left > 0 || r.Busy()) && cycles < 2000; cycles++ {
		for c := range pending {
			if !pending[c] {
				continue
			}
			// to the same cell number on chip 0, each source chip to a bit of its own
			if r.Send(c>>4, Message{Rel: uint16(c >> 4), Proc: uint8(c & 15), Mem: uint16(600 + c>>4), Data: dataBits(1, 1)}) {
				pending[c] = false
				left--
			}
		}
		r.Cycle()
		if st.Peak() > buffers {
			return fmt.Errorf("%d buffers: after %d petit cycles some router has held %d messages at once", buffers, cycles+1, st.Peak())
		}
	}
	if left > 0 || r.Busy() {
		return fmt.Errorf("%d buffers: after %d petit cycles %d messages are still waiting to get in and the network is busy: %d", buffers, cycles, left, b2i(r.Busy()))
	}
	if st.Delivered() != m.Cells() {
		return fmt.Errorf("%d buffers: %d messages went in and %d were delivered", buffers, m.Cells(), st.Delivered())
	}
	for proc := 0; proc < 16; proc++ {
		for chip := 0; chip < 16; chip++ {
			if !m.Peek(proc, uint16(600+chip)) {
				return fmt.Errorf("%d buffers: the message from cell %d never reached cell %d", buffers, chip<<4|proc, proc)
			}
		}
	}
	return nil
}

func checkReferral() error {
	for _, buffers := range []int{7, 5, 3} {
		if err := flood(buffers); err != nil {
			return err
		}
	}
	return nil
}

func checkOffer() error {
	m, rr, err := newRouter(4, 7)
	if err != nil {
		return err
	}
	r, off := rr.(routerCore), rr.(routerOffer)
	f := MessageFields{Rel: Field{700, 12}, Proc: Field{712, 4}, Mem: Field{716, 12}, Data: Field{728, 6}}
	askers := []int{32, 35, 36, 40, 44, 47} // six cells of chip 2
	asking := map[int]bool{}
	for i, c := range askers {
		to := 16*9 + i // six cells of chip 9
		load(m, c, f.Rel, c>>4^to>>4)
		load(m, c, f.Proc, to&15)
		load(m, c, f.Mem, 800)
		load(m, c, f.Data, 32+i)
		m.SetFlag(c, FlagRouterData, true)
		asking[c] = true
	}
	m.SetFlag(100, FlagRouterAck, true) // a stale answer somewhere else
	arrived := func() (n int) {
		for i := range askers {
			if read(m, 16*9+i, Field{800, 6}) == 32+i {
				n++
			}
		}
		return
	}
	for round, want := range []int{4, 2} {
		before := r.Held(2)
		off.Offer(f)
		acks := 0
		for c := 0; c < m.Cells(); c++ {
			if m.Flag(c, FlagRouterAck) {
				if !asking[c] {
					return fmt.Errorf("round %d: cell %d has its acknowledge flag set and did not offer a message", round+1, c)
				}
				acks++
				asking[c] = false
				m.SetFlag(c, FlagRouterData, false)
			}
		}
		if acks != want {
			return fmt.Errorf("round %d: %d cells of one chip were offering a message and %d were accepted, want %d (at most four per petit cycle)", round+1, want+2*(1-round), acks, want)
		}
		if r.Held(2) != before+want {
			return fmt.Errorf("round %d: router 2 held %d messages, accepted %d, and now holds %d", round+1, before, want, r.Held(2))
		}
		r.Cycle()
	}
	// the six all need the same three wires, so they take a few cycles
	for i := 0; i < 20 && r.Busy(); i++ {
		r.Cycle()
	}
	if got := arrived(); got != len(askers) || r.Busy() {
		return fmt.Errorf("six messages were offered and accepted; %d arrived with the right data", got)
	}
	return nil
}

func checkSendAll() error {
	const n = 4
	m, rr, err := newRouter(n, 7)
	if err != nil {
		return err
	}
	self, dest, data, recv, who := Field{0, 16}, Field{16, 16}, Field{32, 17}, Field{49, 17}, Field{66, 1}
	perm := rand.New(rand.NewSource(9)).Perm(m.Cells())
	for c, d := range perm {
		load(m, c, self, c)
		load(m, c, dest, d)
		load(m, c, data, c|1<<16) // its own address, and a bit that says "something arrived"
		load(m, c, who, 1)
	}
	Built.SendAll(m, rr, who, dest, data, recv.Addr, self, 70)
	for c, d := range perm {
		if got := read(m, d, recv); got != c|1<<16 {
			return fmt.Errorf("cell %d sent its address to cell %d, which received %#x, want %#x", c, d, got, c|1<<16)
		}
	}
	if st, ok := rr.(routerStats); ok {
		if st.Delivered() != m.Cells() {
			return fmt.Errorf("%d cells sent one message each and the router delivered %d", m.Cells(), st.Delivered())
		}
		if st.Peak() > 7 {
			return fmt.Errorf("a router held %d messages in 7 buffers", st.Peak())
		}
	}
	if rr.(routerCore).Busy() {
		return fmt.Errorf("SendAll returned while messages were still under way")
	}
	// sixteen senders on one chip, each to another cell of the same chip:
	// the router takes four per petit cycle and delivers them at once, so
	// only the global line can say that twelve are still waiting
	m3, rr3, _ := newRouter(n, 7)
	for p := 0; p < 16; p++ {
		c := 16*3 + p
		load(m3, c, self, c)
		load(m3, c, dest, 16*3+(p+5)%16)
		load(m3, c, data, c|1<<16)
		load(m3, c, who, 1)
	}
	Built.SendAll(m3, rr3, who, dest, data, recv.Addr, self, 70)
	for p := 0; p < 16; p++ {
		c, d := 16*3+p, 16*3+(p+5)%16
		if got := read(m3, d, recv); got != c|1<<16 {
			return fmt.Errorf("the sixteen cells of chip 3 each sent to another cell of the same chip; cell %d sent to cell %d, which received %#x, want %#x. A router takes at most four messages from its cells in one petit cycle", c, d, got, c|1<<16)
		}
	}
	// only the cells named in who send
	m2, rr2, _ := newRouter(n, 7)
	for c := 0; c < m2.Cells(); c++ {
		load(m2, c, self, c)
		load(m2, c, dest, 5)
		load(m2, c, data, 1<<16)
	}
	load(m2, 99, who, 1)
	load(m2, 99, dest, 123)
	Built.SendAll(m2, rr2, who, dest, data, recv.Addr, self, 70)
	if read(m2, 123, recv) != 1<<16 || read(m2, 5, recv) != 0 {
		return fmt.Errorf("only cell 99 was named as a sender, to cell 123; cell 123 holds %#x and cell 5 (the others' destination) holds %#x", read(m2, 123, recv), read(m2, 5, recv))
	}
	return nil
}
