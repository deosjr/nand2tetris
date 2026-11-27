package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// sourceLine is one meaningful line of a SAP3 assembly file, with the
// comment kept so the debugger can show it next to the emitted word.
type sourceLine struct {
	Line    int    // 1-based line number in the source file
	Text    string // instruction / data / label text, comment stripped
	Comment string // text after ';', trimmed (may be empty)
}

// readAsmSource reads a SAP3 assembly file into sourceLines. Blank and
// comment-only lines are dropped, matching readAsmFile.
func readAsmSource(path string) ([]sourceLine, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []sourceLine
	for n, raw := range strings.Split(string(data), "\n") {
		text, comment := raw, ""
		if i := strings.Index(raw, ";"); i >= 0 {
			text, comment = raw[:i], strings.TrimSpace(raw[i+1:])
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		out = append(out, sourceLine{Line: n + 1, Text: text, Comment: comment})
	}
	return out, nil
}

// readAsmFile reads a SAP3 assembly source file and returns a []string
// compatible with assembleSAP3Labeled: one element per non-empty,
// non-comment line, whitespace trimmed.
func readAsmFile(path string) ([]string, error) {
	src, err := readAsmSource(path)
	if err != nil {
		return nil, err
	}
	lines := make([]string, len(src))
	for i, l := range src {
		lines[i] = l.Text
	}
	return lines, nil
}

// listingLine ties an emitted word back to the source it came from.
type listingLine struct {
	Addr    uint16
	Labels  []string // labels declared immediately before this word
	Text    string   // source text with {PLACEHOLDERS} unresolved
	Comment string
	Line    int
}

// assembleSAP3File assembles a labeled source file at base and also
// returns a listing: for each emitted word, its address, labels, source
// text and comment. The listing is what a debugger shows instead of a
// disassembly, since it preserves names and comments. Words and listing
// are in source order, which with ORG need not be address order.
func assembleSAP3File(base uint16, path string, externals map[string]uint16) ([]asmWord, map[string]uint16, []listingLine, error) {
	src, err := readAsmSource(path)
	if err != nil {
		return nil, nil, nil, err
	}
	lines := make([]string, len(src))
	for i, l := range src {
		lines[i] = l.Text
	}
	words, labels, err := assembleSAP3Words(base, lines, externals)
	if err != nil {
		return nil, labels, nil, err
	}
	listing := make([]listingLine, len(words))
	for i, w := range words {
		listing[i] = listingLine{
			Addr:    w.Addr,
			Labels:  w.Labels,
			Text:    src[w.Src].Text,
			Comment: src[w.Src].Comment,
			Line:    src[w.Src].Line,
		}
	}
	return words, labels, listing, nil
}

// segment is a contiguous run of assembled words, inclusive at both ends.
// A source without ORG has one; each ORG that leaves a gap starts another.
type segment struct{ Start, End uint16 }

// segmentsOf groups emitted addresses into contiguous runs, low to high.
func segmentsOf(words []asmWord) []segment {
	addrs := make([]int, len(words))
	for i, w := range words {
		addrs[i] = int(w.Addr)
	}
	sort.Ints(addrs)
	var out []segment
	for _, a := range addrs {
		if n := len(out); n > 0 && int(out[n-1].End)+1 == a {
			out[n-1].End = uint16(a)
			continue
		}
		out = append(out, segment{uint16(a), uint16(a)})
	}
	return out
}

// region names a range of memory for display purposes.
type region struct {
	Name       string
	Start, End uint16 // inclusive
	Class      string // CSS class in the debugger
}

// forthConventions describes how the Forth kernel uses the machine, so
// the debugger can render Forth-level views without hardcoding them.
type forthConventions struct {
	SPReg, RSPReg, IPReg int    // X register indices
	DSBase, RSBase       uint16 // stack bases (stacks grow up)
	HeadLabel            string // label of the cell holding the newest entry
	DocolLabel           string // label of DOCOL, to recognise colon words
	EntryLabel           string // where the kernel starts after the bootloader
	WordStepLabels       []string
}

// Scenario is everything needed to (re)build a machine deterministically:
// the program tape, the token input, and the symbols to interpret memory.
type Scenario struct {
	Name     string
	Program  [4096]uint16 // fed through port 0 by the bootloader
	Input    string       // fed through port 1, one ASCII char per read
	Labels   map[string]uint16
	Listing  []listingLine
	Regions  []region
	Forth    *forthConventions
	Segments []segment // where assembled words live, low to high
	codeSize int       // number of assembled words
	asmPath  string
}

// segmentOf returns the assembled segment containing addr.
func (s *Scenario) segmentOf(addr uint16) (segment, bool) {
	for _, seg := range s.Segments {
		if addr >= seg.Start && addr <= seg.End {
			return seg, true
		}
	}
	return segment{}, false
}

// assembled reports whether addr holds a word the assembler emitted.
func (s *Scenario) assembled(addr uint16) bool {
	_, ok := s.segmentOf(addr)
	return ok
}

// bootedMachine bundles a fresh SAP3 with its attached peripherals.
type bootedMachine struct {
	cpu     *SAP3
	program *TapeReader
	tokens  *TapeReader
	output  *TapeWriter
}

// Boot builds a new machine loaded with the bootloader and attaches the
// program tape (port 0), the token tape (port 1) and an output tape
// (port 8). Nothing has been clocked yet.
func (s *Scenario) Boot() *bootedMachine {
	cpu := NewSAP3()
	cpu.LoadProgram(bootloader)
	program := &TapeReader{tape: s.Program[:]}
	ascii := make([]uint16, len(s.Input))
	for i, c := range []byte(s.Input) {
		ascii[i] = uint16(c)
	}
	tokens := &TapeReader{tape: ascii}
	output := &TapeWriter{}
	cpu.RegisterInputDevice(program, 0)
	cpu.RegisterInputDevice(tokens, 1)
	cpu.RegisterOutputDevice(output, 8)
	return &bootedMachine{cpu: cpu, program: program, tokens: tokens, output: output}
}

// Forth kernel memory layout; see the header of asm/interpreter.asm.
const (
	forthWordBuf = uint16(0xE10)
	forthCFAOut  = uint16(0xE01)
	forthImmOut  = uint16(0xE02)
	forthNumVal  = uint16(0xE30)
	forthNumOk   = uint16(0xE31)
	forthErrFlag = uint16(0xE50)
	forthRSBase  = uint16(0xC00)
	forthDSBase  = uint16(0xD00)
	forthSPReg   = 8
	forthRSPReg  = 7
	forthIPReg   = 9
)

var forthExternals = map[string]uint16{
	"WORDBUF": forthWordBuf,
	"CFAOUT":  forthCFAOut,
	"IMMOUT":  forthImmOut,
	"NUMVAL":  forthNumVal,
	"NUMOK":   forthNumOk,
	"ERRFLAG": forthErrFlag,
}

// newForthScenario assembles the Forth kernel from asmPath and pairs it
// with the given token input.
func newForthScenario(asmPath, input string) (*Scenario, error) {
	words, labels, listing, err := assembleSAP3File(0, asmPath, forthExternals)
	if err != nil {
		return nil, fmt.Errorf("assembling %s: %w", asmPath, err)
	}
	s := &Scenario{
		Name:     "forth",
		Input:    input,
		asmPath:  asmPath,
		Labels:   labels,
		Listing:  listing,
		Segments: segmentsOf(words),
		codeSize: len(words),
		Forth: &forthConventions{
			SPReg: forthSPReg, RSPReg: forthRSPReg, IPReg: forthIPReg,
			DSBase: forthDSBase, RSBase: forthRSBase,
			HeadLabel: "HEAD", DocolLabel: "DOCOL", EntryLabel: "OUTER",
			WordStepLabels: []string{"NEXT", "I_LOOP"},
		},
	}
	for _, w := range words {
		s.Program[w.Addr] = w.Word
	}
	for _, seg := range s.Segments {
		s.Regions = append(s.Regions, region{"kernel", seg.Start, seg.End, "code"})
	}
	s.Regions = append(s.Regions, []region{
		{"return stack", forthRSBase, forthRSBase + 0xFF, "rstack"},
		{"data stack", forthDSBase, forthDSBase + 0xFF, "dstack"},
		{"FIND out", forthCFAOut, forthImmOut, "sysvar"},
		{"WORDBUF", forthWordBuf, forthWordBuf + 0x1F, "sysvar"},
		{"NUMBER out", forthNumVal, forthNumOk, "sysvar"},
		{"ERRFLAG", forthErrFlag, forthErrFlag, "sysvar"},
		{"bootloader", 0xFE0, 0xFF9, "boot"},
	}...)
	return s, nil
}

// dictEntry is one word in the Forth dictionary as found in RAM.
type dictEntry struct {
	Addr  uint16 // address of the LINK word
	CFA   uint16
	Name  string
	Len   int
	Imm   bool
	Colon bool // CFA holds JMP DOCOL
}

// walkDictionary follows the chain of headers starting at head (the
// address of the newest entry). Header layout: [LINK][IMM|LEN][name...][CFA].
// The chain ends after the entry at address 0, mirroring FIND. docol is
// the address of DOCOL; entries whose CFA is a JMP there are colon words.
func walkDictionary(mem *[4096]uint16, head, docol uint16) []dictEntry {
	var out []dictEntry
	jmpDocol := uint16(0b0110<<12) | docol&0xFFF
	addr := head & 0xFFF
	for steps := 0; steps < 512; steps++ {
		lenWord := mem[(addr+1)&0xFFF]
		n := int(lenWord & 0x7FFF)
		if n > 31 {
			break // not a plausible header
		}
		words := (n + 1) / 2
		var name strings.Builder
		for i := 0; i < words; i++ {
			w := mem[(addr+2+uint16(i))&0xFFF]
			name.WriteByte(byte(w >> 8))
			if 2*i+1 < n {
				name.WriteByte(byte(w))
			}
		}
		cfa := (addr + 2 + uint16(words)) & 0xFFF
		out = append(out, dictEntry{
			Addr:  addr,
			CFA:   cfa,
			Name:  name.String(),
			Len:   n,
			Imm:   lenWord&0x8000 != 0,
			Colon: mem[cfa] == jmpDocol,
		})
		if addr == 0 {
			break
		}
		addr = mem[addr] & 0xFFF
	}
	return out
}
