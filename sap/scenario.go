package main

import (
	"fmt"
	"os"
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
// disassembly, since it preserves names and comments.
func assembleSAP3File(base uint16, path string, externals map[string]uint16) ([]uint16, map[string]uint16, []listingLine, error) {
	src, err := readAsmSource(path)
	if err != nil {
		return nil, nil, nil, err
	}
	lines := make([]string, len(src))
	var listing []listingLine
	var pending []string
	for i, l := range src {
		lines[i] = l.Text
		if labelRe.MatchString(l.Text) {
			pending = append(pending, strings.TrimSuffix(l.Text, ":"))
			continue
		}
		listing = append(listing, listingLine{
			Addr:    base + uint16(len(listing)),
			Labels:  pending,
			Text:    l.Text,
			Comment: l.Comment,
			Line:    l.Line,
		})
		pending = nil
	}
	code, labels, err := assembleSAP3Labeled(base, lines, externals)
	if err != nil {
		return nil, labels, nil, err
	}
	if len(code) != len(listing) {
		return nil, labels, nil, fmt.Errorf("listing has %d entries but %d words were emitted", len(listing), len(code))
	}
	return code, labels, listing, nil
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
	codeSize int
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
	code, labels, listing, err := assembleSAP3File(0, asmPath, forthExternals)
	if err != nil {
		return nil, fmt.Errorf("assembling %s: %w", asmPath, err)
	}
	s := &Scenario{
		Name:     "forth",
		Input:    input,
		Labels:   labels,
		Listing:  listing,
		codeSize: len(code),
		Forth: &forthConventions{
			SPReg: forthSPReg, RSPReg: forthRSPReg, IPReg: forthIPReg,
			DSBase: forthDSBase, RSBase: forthRSBase,
			HeadLabel: "HEAD", DocolLabel: "DOCOL", EntryLabel: "OUTER",
			WordStepLabels: []string{"NEXT", "I_LOOP"},
		},
	}
	copy(s.Program[:], code)
	s.Regions = []region{
		{"kernel", 0, uint16(len(code) - 1), "code"},
		{"return stack", forthRSBase, forthRSBase + 0xFF, "rstack"},
		{"data stack", forthDSBase, forthDSBase + 0xFF, "dstack"},
		{"FIND out", forthCFAOut, forthImmOut, "sysvar"},
		{"WORDBUF", forthWordBuf, forthWordBuf + 0x1F, "sysvar"},
		{"NUMBER out", forthNumVal, forthNumOk, "sysvar"},
		{"ERRFLAG", forthErrFlag, forthErrFlag, "sysvar"},
		{"bootloader", 0xFE0, 0xFF9, "boot"},
	}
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
