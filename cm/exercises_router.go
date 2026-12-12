package cm

// Set 7, the router. It needs only set 2, so it can be done before the
// Forth sets 5 and 6, which live in ../sap.

func init() {
	setTitles[7] = "the router"
	setGoals[7] = "Every cell sends one message to some other cell, and every message arrives exactly once."
	exercises = append(exercises, routerExercises...)
}

var routerExercises = []exercise{
	{
		Key: "CUBE", Set: 7, Title: "a cube of routers, and addresses that are directions",
		Goal: "Say which routers are wired together, and which wires lead from one router to another.",
		Explain: `So far a cell can talk to the host and to its four neighbours on the
grid. It cannot follow a pointer. If cell 9 holds the number 40,000
and wants to put a value into cell 40,000, there is no wire for that.
The router is the hardware that delivers such a message.

There is one router on every chip, so 4,096 of them on the full
machine, numbered like the chips. Each is wired to twelve others:
router i is connected by wire k to the router whose number differs
from i in bit k only. That is a cube in twelve dimensions, with a
router at every corner. No two routers are more than twelve wires
apart.

A message does not carry the number of the router it is going to. It
carries the wires it still has to cross: bit k set means "wire k".
This is its relative address. Crossing wire k clears bit k. When no
bits are left, the message has arrived.

Why a cube? It is the cheapest wiring in which every bit of an address
can be fixed by one hop.`,
		Build: `Two functions, registered as Built.CubeNeighbour and
Built.RelativeAddress:

    func(router, wire int) int        the router at the other end
    func(from, to int) uint16         the wires to cross, as bits

Both take router numbers, not cell numbers. A cell's router is its
address divided by 16.`,
		Diagram: `    router 5 = 0101        wire 0 -> 0100 = 4
                           wire 1 -> 0111 = 7
                           wire 2 -> 0001 = 1
                           wire 3 -> 1101 = 13`,
		Checked: "Twelve different neighbours, every wire with two ends, and that following a relative address gets you there.",
		Started: func() bool { return Built.CubeNeighbour != nil && Built.RelativeAddress != nil },
		Check:   checkCube,
	},
	{
		Key: "PETIT", Set: 7, Title: "one message, one petit cycle",
		Goal: "A lone message reaches any cell within one pass over the wires.",
		Explain: `The routers work in rounds called petit cycles. In one petit cycle
they go through the wires in order, wire 0 first. On wire k, a message
whose relative address has bit k set crosses to the neighbour and has
that bit cleared. A message that crossed wire 3 can cross wire 7 a
moment later, in the same petit cycle, from the router it is at by
then. So a message that nothing gets in the way of always arrives
within one petit cycle, however far it goes.

At the end of the petit cycle, a message with no bits left is at its
router. It is delivered: its data is written into the memory of one of
that router's sixteen cells (Proc says which), starting at the address
Mem.

Written how? The data is OR-ed into what is there. A 1 in the message
sets the bit; a 0 leaves it alone.

For now, messages get into the network through Send, which hands one
to a router directly. Cells offering messages themselves comes later
in this set.`,
		Build: `A router network type, registered as Built.NewRouter (a function from
a Machine and a number of buffers to a new network for that machine).
For this exercise it needs:

    Send(router int, msg Message) bit    put a message in; 1 if taken
    Cycle()                              one petit cycle, then delivery
    Held(router int) int                 messages waiting at a router
    Busy() bit                           any message anywhere?

Message is in given.go. The number of wires is the machine's Dim().
Ignore the number of buffers for now, and accept every message.`,
		Diagram: `    Rel 1010 at router 0000:
      wire 0: stay            wire 2: stay
      wire 1: cross to 0010   wire 3: cross to 1010      arrived`,
		Checked: "Messages within a chip, over one wire and to the opposite corner; one petit cycle each; data OR-ed in and no other cell touched.",
		Started: func() bool { return routerHas[routerCore]() },
		Check:   checkPetit,
	},
	{
		Key: "COLLIDE", Set: 7, Title: "two messages for one address",
		Goal: "Messages that land on the same bits are combined, not lost.",
		Explain: `Nothing new to build if delivery ORs. Two cells may send to the same
address of the same cell in the same petit cycle. Neither message is
dropped and neither overwrites the other: the cell ends up with the OR
of both.

That sounds like a poor way to combine numbers, and for numbers it is.
But it is exactly right for a one-bit message that means "someone
reached you", and it lets a router deliver several messages at once
without deciding on an order. Set 8 is built on it.`,
		Build:   "Nothing. The check sends 0101 and 0011 to the same four bits.",
		Checked: "The destination holds 0111.",
		Started: func() bool { return routerHas[routerCore]() },
		Check:   checkCollide,
	},
	{
		Key: "PRIORITY", Set: 7, Title: "one wire, two messages",
		Goal: "When two messages at a router want the same wire, the older one goes and the other waits.",
		Explain: `A wire carries one message per petit cycle in each direction. When
several messages at one router need wire k, the one that has been at
that router longest crosses. The others stay.

Staying on wire k does not stop a message from crossing its other
wires in the same petit cycle. But it will not get another try at
wire k until the next petit cycle, so a message that loses a wire is
delayed by at least one whole cycle.

Messages that are still under way at the end of a petit cycle stay
where they are, in order of arrival, and carry on in the next one.

All routers decide about wire k at the same moment, from what they
hold just before anything crosses it. A message arriving over wire k
is not a candidate for wire k again.`,
		Build: `A change to Cycle. Held now matters: it is how the check sees where a
delayed message is waiting.`,
		Checked: "Two messages for one wire: the older arrives first. A message that loses one wire still crosses another. Two messages that part ways do not delay each other.",
		Hint: `Keep a router's messages in the order they arrived there. For wire k,
take the first one in that order with bit k set.`,
		Started: holdsBack,
		Check:   checkPriority,
	},
	{
		Key: "BUFFERS", Set: 7, Title: "a router has room for seven",
		Goal: "A router holds a fixed number of messages and refuses one more.",
		Explain: `Waiting messages have to be kept somewhere, and the room is small.
The thesis gives each router seven buffers. The chip came out too
large; Richard Feynman, who worked on the router, had calculated that
five would do, and five is what was built. Here the number is the
second argument of NewRouter.

A router that is full does not take a new message from its cells.
Send says so by returning 0, and the sender has to try again in a
later petit cycle.

That takes care of messages coming in from the cells. It does not
take care of messages coming in over the wires: a full router can
still be sent one by a neighbour. That is the next exercise.`,
		Build: `Send returns 0, and takes nothing, when the router already holds as
many messages as it has buffers.`,
		Checked: "Routers with 3 and with 7 buffers: that many messages are taken, one more is refused, and all are delivered.",
		Started: refuses,
		Check:   checkBuffers,
	},
	{
		Key: "REFERRAL", Set: 7, Title: "a full router passes a message on",
		Goal: "No router ever holds more than its buffers, however hard the network is pushed.",
		Explain: `A router with all its buffers full may receive a message over the
next wire. It cannot refuse: the neighbour has already let go of it.
So before that can happen, the full router makes room. If none of its
messages wants the wire that is up, it sends one across anyway: the
one that arrived last. Hillis calls this referral.

A referred message has gone the wrong way. Crossing a wire flips that
bit of its relative address, so the bit is now 1 where it was 0, and
the message has one more wire to cross than before. It will come back
later. Nothing is lost; the network is only using its neighbours as
overflow.

Why is there always room on the other side? Because the neighbour
follows the same rule: if it was full it sent something away too, over
the same wire, at the same moment.

One caution. The thesis words this rule as a worst-case count: assume
a message arrives on every remaining wire. Taken literally that
version pushes messages out of routers that are nowhere near full,
and they never settle. The rule above (full means full) is the one in
Hillis's patent.

Two counters let the check see what happened.`,
		Build: `A change to Cycle, and two more methods:

    Peak() int         the most messages any router has held at once
    Delivered() int    messages delivered so far`,
		Diagram: `    router with 3 buffers, all full, wire 2 is up:

      [1001] [0001] [1000]     nobody wants wire 2
                      |
                      +--> crosses wire 2 anyway, becomes [1100]`,
		Checked: "Every cell sends to the same chip at once, with 7, 5 and 3 buffers. Peak never exceeds the buffers, and every message is delivered exactly once.",
		Hint: `Decide for every router what it sends over wire k before moving
anything. "Full" is counted at that moment. Count Peak after the
messages that crossed have been put down.`,
		Started: func() bool { return routerHas[routerStats]() },
		Check:   checkReferral,
	},
	{
		Key: "OFFER", Set: 7, Title: "cells offer messages",
		Goal: "Cells hand their own messages to the router, and learn whether it took them.",
		Explain: `Now the cells do the sending. A cell that wants to send has its
message lying in its own memory, in four fields: the relative address
of the destination router, the cell number there, the memory address
there, and the data. Where those fields are is up to the program, and
Offer is told (MessageFields in given.go). A cell asks by having its
router-data flag (flag 10) set.

At the start of a petit cycle each router looks at its sixteen cells.
It accepts messages from those that are asking, but no more than four
in one petit cycle, and no more than it has room for. Then it answers
every one of its cells through the acknowledge flag (flag 11): 1 for a
cell whose message was taken, 0 for every other cell.

A cell that was not acknowledged still has its message and can ask
again. Clearing the router-data flag of the cells that were served is
the program's job, not the router's.

Which four, if more are asking? Your choice.`,
		Build: `One more method:

    Offer(f MessageFields)

It reads the cells' flags and memory through the Machine, and sets
their acknowledge flags. A petit cycle is now Offer, then Cycle.`,
		Checked: "Six cells of one chip ask: four are acknowledged, then the other two. A stale acknowledge flag elsewhere is cleared. All six messages arrive.",
		Started: func() bool { return routerHas[routerOffer]() },
		Check:   checkOffer,
	},
	{
		Key: "SENDALL", Set: 7, Title: "checkpoint: everybody sends",
		Goal: "Every chosen cell sends a field to the cell whose address it holds, and the program knows when all have arrived.",
		Explain: `The micro-code that makes the router usable. Each cell holds the
address of another cell in the field dest and something to send in
the field data. The cells named by the one-bit field who each send
their data to the address at in the memory of their destination.

What the program has to do:

  Build the message in each sender's memory. The destination is an
  ordinary cell address; the router wants a relative address, and for
  that a cell must know its own. The field self holds each cell's
  address.

  Ask, run a petit cycle, and see who was served. Repeat with those
  who were not.

  Know when to stop. "Nobody is still asking" comes from the global
  line. "Nothing is still under way" is the router's Busy. (The thesis
  does not say how the real sequencer knew the second; a busy line is
  a choice made here.)

The check has every cell send its own address to a cell chosen so
that no two share a destination.`,
		Build: `A function, registered as Built.SendAll:

    func(m Machine, router any, who, dest, data Field, at uint16,
         self Field, free uint16)

router is what your Built.NewRouter returned. dest and self are 16
bits wide. Memory from address free upwards is yours.`,
		Checked: "256 cells, one message each, to a random rearrangement: every cell receives the right address. Then a single sender among cells that all have a destination.",
		Hint: `Keep a one-bit field "still to send". Before each petit cycle copy it
to the router-data flag. After it, clear it in the cells whose
acknowledge flag is set, and let that same instruction put "still to
send" on the global line.`,
		Started: func() bool { return Built.SendAll != nil },
		Check:   checkSendAll,
	},
}
