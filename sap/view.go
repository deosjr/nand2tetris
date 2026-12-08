package main

import (
	"fmt"
	"sort"
	"strings"
)

// view is the template model for the machine panel. It is built under
// the debugger lock from a snapshot of the machine.
type view struct {
	Name    string
	Ticks   int
	Halted  bool
	Running bool
	Stop    string
	History int

	PC      uint16
	PCLabel string
	T       int
	Instr   string // mnemonic of the instruction in IR
	Con     []string
	Regs    []regView
	X       []xView
	HW      []hwView
	Ports   []regView

	Listing     []listRow
	PCInListing bool

	Page        int   // page currently displayed
	FollowPC    bool  // page == -1
	Pages       []int // 0..15
	Rows        []memRow
	Regions     []region
	Breakpoints []uint16

	DStack      []stackCell
	RStack      []stackCell
	CurrentWord string
	Dict        []dictEntry

	Input     string
	InputText string // Input in its one-line form, for the input box
	InputHead int

	Prelude      string // prelude text as fed to the machine
	PreludeHead  int    // how much of it has been read
	PreludePath  string
	PreludeError string // why the prelude does not load cleanly, if it does not
	Output       string
	OutputHex    []string

	AsmError  string
	Exercises []exerciseView
	Current   *exerciseView
}

// exerciseView is one row of the exercise list, plus details for the
// selected one.
type exerciseView struct {
	Key      string
	Title    string
	Goal     string
	Explain  string
	Hints    string
	Diagram  string
	Started  bool
	Selected bool
	Worked   bool
	Status   string // "", "pass", "fail"
	Cases    []exerciseCaseView
}

type exerciseCaseView struct {
	Input    string
	Want     string
	Result   *exerciseResult
	Custom   bool   // not an input for the machine: the case runs its own procedure
	IsLoaded bool   // this case's input is the current machine input
	Live     string // actual stack of the live machine when halted on this input
}

type regView struct {
	Name string
	Val  uint16
	Note string
}

type xView struct {
	Idx  int
	Val  uint16
	Role string
	Note string
}

type hwView struct {
	Idx     int
	Val     uint16
	Current bool
	Label   string
}

type listRow struct {
	Addr    uint16
	Labels  string
	Text    string
	Comment string
	Val     uint16
	Current bool
	BP      bool
}

type memRow struct {
	Base  uint16
	Cells []memCell
}

type memCell struct {
	Addr    uint16
	Val     uint16
	Class   string
	Changed bool
	Marks   string // e.g. "PC SP"
	Title   string
}

type stackCell struct {
	Addr uint16
	Val  uint16
	Note string
}

const listingWindow = 14 // rows above and below the PC

// nearestLabel returns "LABEL" or "LABEL+n" for an address inside
// assembled code, using only labels from the same segment, or "" when
// the address is not assembled code or no label precedes it.
func (d *debugger) nearestLabel(addr uint16) string {
	seg, ok := d.scenario.segmentOf(addr)
	if !ok {
		return ""
	}
	best, bestName := -1, ""
	for name, a := range d.scenario.Labels {
		if a < seg.Start || a > addr {
			continue
		}
		if int(a) > best || (int(a) == best && name < bestName) {
			best, bestName = int(a), name
		}
	}
	if best < 0 {
		return ""
	}
	if off := int(addr) - best; off > 0 {
		return fmt.Sprintf("%s+%d", bestName, off)
	}
	return bestName
}

// containingWord names the colon word whose body contains addr. A body
// runs from the cell after the CFA up to the next dictionary header in
// memory, so addresses in unrelated code are not attributed to a word.
func containingWord(dict []dictEntry, addr uint16) string {
	var best *dictEntry
	for i := range dict {
		e := &dict[i]
		if !e.Colon || e.CFA >= addr {
			continue
		}
		if best == nil || e.CFA > best.CFA {
			best = e
		}
	}
	if best == nil {
		return ""
	}
	for _, e := range dict {
		if e.Addr > best.CFA && e.Addr <= addr {
			return "" // another header lies between the CFA and addr
		}
	}
	return best.Name
}

func (d *debugger) buildView() view {
	d.mu.Lock()
	defer d.mu.Unlock()

	cpu := d.m.cpu
	mem := &cpu.RAM.mem
	pc := d.pc()
	_, con := cpu.controlWord()

	v := view{
		Name:        d.scenario.Name,
		Ticks:       d.ticks,
		Halted:      d.halted(),
		Running:     d.running,
		Stop:        d.stop,
		History:     len(d.history),
		PC:          pc,
		PCLabel:     d.nearestLabel(pc),
		T:           int(cpu.Ring.t),
		Instr:       disasmSAP3(cpu.IR.Out()),
		Con:         con.Active(),
		Regions:     legendRegions(d.scenario.Regions),
		Breakpoints: d.sortedBreakpoints(),
		Input:       d.scenario.Input,
		InputText:   showInput(d.scenario.Input),
	}
	// The token tape is the prelude followed by the input; show each with
	// its own read position.
	v.InputHead = d.m.tokens.position() - d.m.preludeLen
	if v.InputHead < 0 {
		v.InputHead = 0
	}
	if p := d.scenario.Prelude; p != nil && p.Text != "" {
		v.Prelude = p.Text
		v.PreludePath = p.Path
		v.PreludeHead = d.m.tokens.position()
		if v.PreludeHead > d.m.preludeLen {
			v.PreludeHead = d.m.preludeLen
		}
		v.PreludeError = d.scenario.preludeProblem()
	}
	v.Regs = []regView{
		{"A", cpu.A.Out(), fmt.Sprintf("%d", int16(cpu.A.Out()))},
		{"B", cpu.B.Out(), fmt.Sprintf("%d", int16(cpu.B.Out()))},
		{"IR", cpu.IR.Out(), v.Instr},
		{"MAR", cpu.MAR.Out(), d.nearestLabel(cpu.MAR.Out())},
		{"MDR", cpu.MDR.Out(), ""},
		{"I", cpu.I.Out(), ""},
		{"O", cpu.O.Out(), ""},
	}
	v.Ports = []regView{
		{"P1 in", cpu.P[1].Out(), printable(cpu.P[1].Out())},
		{"P8 out", cpu.P[8].Out(), printable(cpu.P[8].Out())},
	}

	// dictionary first, since several views annotate with word names
	var dict []dictEntry
	f := d.scenario.Forth
	if f != nil {
		if headAddr, ok := d.scenario.Labels[f.HeadLabel]; ok {
			docol := d.scenario.Labels[f.DocolLabel]
			dict = walkDictionary(mem, mem[headAddr], docol)
		}
	}
	v.Dict = dict

	roles := map[int]string{}
	if f != nil {
		roles[f.SPReg] = "SP"
		roles[f.RSPReg] = "RSP"
		roles[f.IPReg] = "IP"
	}
	for i, x := range cpu.X {
		xv := xView{Idx: i, Val: x.Out(), Role: roles[i]}
		if roles[i] == "IP" {
			xv.Note = containingWord(dict, x.Out())
		}
		if i == 0 {
			for _, e := range dict {
				if e.CFA == x.Out() {
					xv.Note = e.Name
				}
			}
		}
		v.X = append(v.X, xv)
	}

	ptr := cpu.S.Pointer()
	for i, e := range cpu.S.Entries() {
		v.HW = append(v.HW, hwView{Idx: i, Val: e, Current: i == ptr, Label: d.nearestLabel(e)})
	}

	// listing window around the PC
	idx := -1
	for i, l := range d.scenario.Listing {
		if l.Addr == pc {
			idx = i
			break
		}
	}
	v.PCInListing = idx >= 0
	lo, hi := 0, len(d.scenario.Listing)
	if idx >= 0 {
		lo, hi = idx-listingWindow, idx+listingWindow+1
		if lo < 0 {
			lo = 0
		}
		if hi > len(d.scenario.Listing) {
			hi = len(d.scenario.Listing)
		}
	} else if hi > 2*listingWindow+1 {
		hi = 2*listingWindow + 1
	}
	for _, l := range d.scenario.Listing[lo:hi] {
		v.Listing = append(v.Listing, listRow{
			Addr:    l.Addr,
			Labels:  strings.Join(l.Labels, " "),
			Text:    l.Text,
			Comment: l.Comment,
			Val:     mem[l.Addr],
			Current: l.Addr == pc,
			BP:      d.breakpoints[l.Addr],
		})
	}

	// memory page
	v.FollowPC = d.page < 0
	v.Page = d.page
	if v.FollowPC {
		v.Page = int(pc >> 8)
	}
	for i := 0; i < 16; i++ {
		v.Pages = append(v.Pages, i)
	}
	marks := map[uint16][]string{pc: {"PC"}}
	if f != nil {
		marks[cpu.X[f.SPReg].Out()&0xFFF] = append(marks[cpu.X[f.SPReg].Out()&0xFFF], "SP")
		marks[cpu.X[f.RSPReg].Out()&0xFFF] = append(marks[cpu.X[f.RSPReg].Out()&0xFFF], "RSP")
		marks[cpu.X[f.IPReg].Out()&0xFFF] = append(marks[cpu.X[f.IPReg].Out()&0xFFF], "IP")
	}
	titles := map[uint16]string{}
	for _, l := range d.scenario.Listing {
		t := l.Text
		if len(l.Labels) > 0 {
			t = strings.Join(l.Labels, " ") + ": " + t
		}
		titles[l.Addr] = t
	}
	for _, e := range dict {
		titles[e.Addr] = e.Name + " LINK"
		titles[e.Addr+1] = e.Name + " LEN"
		titles[e.CFA] = e.Name + " CFA"
	}
	base := uint16(v.Page) << 8
	for r := 0; r < 16; r++ {
		row := memRow{Base: base + uint16(r*16)}
		for c := 0; c < 16; c++ {
			a := row.Base + uint16(c)
			cell := memCell{Addr: a, Val: mem[a], Changed: mem[a] != d.prevMem[a], Title: titles[a]}
			for _, reg := range d.scenario.Regions {
				if a >= reg.Start && a <= reg.End {
					cell.Class = reg.Class
					if cell.Title == "" {
						cell.Title = reg.Name
					}
				}
			}
			if m, ok := marks[a]; ok {
				sort.Strings(m)
				cell.Marks = strings.Join(m, " ")
			}
			row.Cells = append(row.Cells, cell)
		}
		v.Rows = append(v.Rows, row)
	}

	// Forth stacks
	if f != nil {
		sp := cpu.X[f.SPReg].Out()
		for a := f.DSBase; a < sp && a < f.DSBase+0x100; a++ {
			v.DStack = append(v.DStack, stackCell{Addr: a, Val: mem[a], Note: fmt.Sprintf("%d", int16(mem[a]))})
		}
		rsp := cpu.X[f.RSPReg].Out()
		for a := f.RSBase; a < rsp && a < f.RSBase+0x100; a++ {
			v.RStack = append(v.RStack, stackCell{Addr: a, Val: mem[a], Note: containingWord(dict, mem[a])})
		}
		v.CurrentWord = containingWord(dict, cpu.X[f.IPReg].Out())
	}

	// output tape
	for _, w := range d.m.output.tape {
		v.OutputHex = append(v.OutputHex, fmt.Sprintf("%04X", w))
	}
	v.Output = outputText(d.m.output.tape)

	// exercises
	v.AsmError = d.asmError
	for _, ex := range exercises {
		ev := exerciseView{
			Key: ex.Key, Title: ex.Title, Goal: ex.Goal, Explain: ex.Explain,
			Hints: ex.Hints, Diagram: ex.Diagram,
			Started: ex.started(d.scenario), Selected: ex.Key == d.exercise, Worked: ex.Worked,
		}
		if res, ok := d.results[ex.Key]; ok {
			ev.Status = "pass"
			for _, r := range res {
				if !r.Pass {
					ev.Status = "fail"
				}
			}
		}
		if ev.Selected {
			for i, c := range ex.Cases {
				cv := exerciseCaseView{Input: showInput(c.Input), IsLoaded: c.Input == d.scenario.Input, Want: c.wantText(), Custom: c.Custom != nil}
				if res, ok := d.results[ex.Key]; ok && i < len(res) {
					r := res[i]
					cv.Result = &r
				}
				if cv.IsLoaded && d.halted() {
					var live []uint16
					for _, sc := range v.DStack {
						live = append(live, sc.Val)
					}
					cv.Live = fmt.Sprintf("%v", live)
					if v.Output != "" {
						cv.Live += fmt.Sprintf(" printed %q", v.Output)
					}
				}
				ev.Cases = append(ev.Cases, cv)
			}
		}
		v.Exercises = append(v.Exercises, ev)
		if ev.Selected {
			cur := ev
			v.Current = &cur
		}
	}
	return v
}

func printable(w uint16) string {
	if w >= 0x20 && w < 0x7F {
		return fmt.Sprintf("'%c'", byte(w))
	}
	return ""
}
