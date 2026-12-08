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
	ErrFlag              uint16 // cell the outer loop writes before HLT
	HeadLabel            string // label of the cell holding the newest entry
	DocolLabel           string // label of DOCOL, to recognise colon words
	EntryLabel           string // where the kernel starts after the bootloader
	LoopLabel            string // top of the outer loop: about to read a token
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
	Segments []segment         // where assembled words live, low to high
	Sysvars  map[string]uint16 // resolved address of each system variable
	Prelude  *prelude          // Forth source fed through port 1 ahead of Input

	preludeChecked bool
	preludeErr     string
	warmImage      *[4096]uint16   // memory after a clean prelude, see warmStart
	warmOut        []uint16        // what the prelude printed while loading
	loaded         map[string]bool // dictionary names once the prelude has loaded

	Kernel     string    // the kernel written in Forth, see selfcompile.go
	kernelPath string    // where Kernel was read from
	firstGen   *compiled // Kernel compiled by the assembled kernel
	secondGen  *compiled // Kernel compiled by the image of firstGen
	codeSize   int       // number of assembled words
	asmPath    string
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

	preludeLen int // leading characters of the token tape that are prelude
}

// Boot builds a new machine loaded with the bootloader and attaches the
// program tape (port 0), the token tape (port 1) and an output tape
// (port 8). The token tape holds the prelude, if any, followed by the
// input. Nothing has been clocked yet.
func (s *Scenario) Boot() *bootedMachine {
	cpu := NewSAP3()
	cpu.LoadProgram(bootloader)
	program := &TapeReader{tape: s.Program[:]}
	text := s.Input
	preludeLen := 0
	if s.Prelude != nil {
		preludeLen = len(s.Prelude.Text)
		text = s.Prelude.Text + s.Input
	}
	ascii := make([]uint16, len(text))
	for i, c := range []byte(text) {
		ascii[i] = uint16(c)
	}
	tokens := &TapeReader{tape: ascii}
	output := &TapeWriter{}
	cpu.RegisterInputDevice(program, 0)
	cpu.RegisterInputDevice(tokens, 1)
	cpu.RegisterOutputDevice(output, 8)
	return &bootedMachine{cpu: cpu, program: program, tokens: tokens, output: output, preludeLen: preludeLen}
}

// bootLoaded builds a machine whose memory already holds the scenario's
// program, with only the input on the token tape. It is Boot without the
// bootloader's work of reading the program in through port 0, which
// costs more ticks than most test inputs do. The machine starts at
// address 0, where the bootloader would have jumped.
func (s *Scenario) bootLoaded() *bootedMachine {
	cpu := NewSAP3()
	cpu.LoadProgram(s.Program)
	ascii := make([]uint16, len(s.Input))
	for i, c := range []byte(s.Input) {
		ascii[i] = uint16(c)
	}
	tokens := &TapeReader{tape: ascii}
	output := &TapeWriter{}
	cpu.RegisterInputDevice(tokens, 1)
	cpu.RegisterOutputDevice(output, 8)
	return &bootedMachine{cpu: cpu, program: &TapeReader{}, tokens: tokens, output: output}
}

// Forth kernel memory layout. The source file is the authority: a system
// variable that the source defines as a label lives wherever that label
// is. The addresses below are only defaults, handed to the assembler as
// externals for names the source uses without defining.
const (
	forthRSBase = uint16(0xC00)
	forthDSBase = uint16(0xD00)
	forthSPReg  = 8
	forthRSPReg = 7
	forthIPReg  = 9

	forthWordBufSize = 0x20 // cells shown as WORDBUF in the memory view
)

var forthSysvarDefaults = map[string]uint16{
	"CFAOUT":  0xE01,
	"IMMOUT":  0xE02,
	"WORDBUF": 0xE10,
	"NUMVAL":  0xE30,
	"NUMOK":   0xE31,
	"ERRFLAG": 0xE50,
}

// forthSysvarOrder fixes the order system variables are listed in. The
// second group has no default: those cells exist only as labels.
var forthSysvarOrder = []string{
	"CFAOUT", "IMMOUT", "WORDBUF", "NUMVAL", "NUMOK", "ERRFLAG",
	"HEAD", "LATEST", "DP", "STATE", "ERRORS", "WORDEND",
}

// forthHeadLabels are the names the kernel has used for the cell that
// holds the newest dictionary entry. The traditional Forth name for it is
// LATEST, and a kernel may label the cell that way once it is a word.
var forthHeadLabels = []string{"HEAD", "LATEST"}

// The cells the outer loop loads its stack pointers from, under the names
// the kernel has used for them. When the source has one, its value is the
// stack base; otherwise the defaults above apply.
var (
	forthSPInitLabels  = []string{"SP_INIT", "I_SP_INIT"}
	forthRSPInitLabels = []string{"RSP_INIT", "I_RSP_INIT"}
)

// newForthScenario assembles the Forth kernel from asmPath and pairs it
// with the given token input and the prelude at forthPreludePath, followed
// by the assembler at forthAssemblerPath if there is such a file.
func newForthScenario(asmPath, input string) (*Scenario, error) {
	return newForthScenarioWith(asmPath, forthToolsPath(), input)
}

// newForthScenarioWith is newForthScenario with an explicit prelude file.
// An empty path, or a file that does not exist, means no prelude.
func newForthScenarioWith(asmPath, preludePath, input string) (*Scenario, error) {
	words, labels, listing, err := assembleSAP3File(0, asmPath, forthSysvarDefaults)
	if err != nil {
		return nil, fmt.Errorf("assembling %s: %w", asmPath, err)
	}
	pre := &prelude{}
	if preludePath != "" {
		if pre, err = readPrelude(preludePath); err != nil {
			return nil, fmt.Errorf("reading prelude %s: %w", preludePath, err)
		}
	}
	s := &Scenario{
		Prelude:  pre,
		Name:     "forth",
		Input:    input,
		asmPath:  asmPath,
		Labels:   labels,
		Listing:  listing,
		Segments: segmentsOf(words),
		Sysvars:  map[string]uint16{},
		codeSize: len(words),
	}
	for _, w := range words {
		s.Program[w.Addr] = w.Word
	}
	if err := s.loadKernel(forthKernelPath); err != nil {
		return nil, err
	}

	// Where each system variable lives: the source's label if it has one,
	// else the default address.
	for _, name := range forthSysvarOrder {
		if a, ok := labels[name]; ok {
			s.Sysvars[name] = a
		} else if a, ok := forthSysvarDefaults[name]; ok {
			s.Sysvars[name] = a
		}
	}
	stackBase := func(names []string, def uint16) uint16 {
		for _, label := range names {
			if a, ok := labels[label]; ok {
				return s.Program[a] & 0xFFF
			}
		}
		return def
	}
	headLabel := forthHeadLabels[0]
	for _, name := range forthHeadLabels {
		if _, ok := labels[name]; ok {
			headLabel = name
			break
		}
	}
	s.Forth = &forthConventions{
		SPReg: forthSPReg, RSPReg: forthRSPReg, IPReg: forthIPReg,
		DSBase:    stackBase(forthSPInitLabels, forthDSBase),
		RSBase:    stackBase(forthRSPInitLabels, forthRSBase),
		ErrFlag:   s.Sysvars["ERRFLAG"],
		HeadLabel: headLabel, DocolLabel: "DOCOL", EntryLabel: "OUTER", LoopLabel: "I_LOOP",
		WordStepLabels: []string{"NEXT", "I_LOOP"},
	}

	// Regions for the memory view. A later region wins where two overlap,
	// so system variables are listed after the code they may sit inside.
	var sysRegions []region
	isSysvar := map[uint16]bool{}
	for _, name := range forthSysvarOrder {
		a, ok := s.Sysvars[name]
		if !ok {
			continue
		}
		end := a
		if name == "WORDBUF" {
			end = a + forthWordBufSize - 1
		}
		sysRegions = append(sysRegions, region{name, a, end, "sysvar"})
		for c := a; c <= end; c++ {
			isSysvar[c] = true
		}
	}
	var code []asmWord
	for _, w := range words {
		if !isSysvar[w.Addr] {
			code = append(code, w)
		}
	}
	for _, seg := range segmentsOf(code) {
		s.Regions = append(s.Regions, region{"kernel", seg.Start, seg.End, "code"})
	}
	s.Regions = append(s.Regions,
		region{"return stack", s.Forth.RSBase, s.Forth.RSBase + 0xFF, "rstack"},
		region{"data stack", s.Forth.DSBase, s.Forth.DSBase + 0xFF, "dstack"},
	)
	s.Regions = append(s.Regions, sysRegions...)
	s.Regions = append(s.Regions, region{"bootloader", 0xFE0, 0xFF9, "boot"})
	return s, nil
}

// legendRegions merges neighbouring regions of the same class into one
// entry, so the memory view's legend stays short: "CFAOUT IMMOUT E01-E02"
// rather than one entry per cell.
func legendRegions(regions []region) []region {
	sorted := append([]region(nil), regions...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start < sorted[j].Start })
	var out []region
	for _, r := range sorted {
		if n := len(out); n > 0 && out[n-1].Class == r.Class && r.Class == "sysvar" && out[n-1].End+1 == r.Start {
			out[n-1].Name += " " + r.Name
			out[n-1].End = r.End
			continue
		}
		out = append(out, r)
	}
	return out
}

// dictEntry is one word in the Forth dictionary as found in RAM.
type dictEntry struct {
	Addr   uint16 // address of the LINK word
	CFA    uint16
	Name   string
	Len    int
	Imm    bool
	Colon  bool // CFA holds JMP DOCOL
	Hidden bool // bit 14 of LEN set: linked in, but FIND cannot match it
}

// walkDictionary follows the chain of headers starting at head (the
// address of the newest entry). Header layout: [LINK][IMM|LEN][name...][CFA].
// Bit 15 of LEN is the IMMEDIATE flag. Bit 14, if the kernel uses it, hides
// a word that is still being compiled.
// The chain ends after the entry at address 0, mirroring FIND. docol is
// the address of DOCOL; entries whose CFA is a JMP there are colon words.
func walkDictionary(mem *[4096]uint16, head, docol uint16) []dictEntry {
	var out []dictEntry
	jmpDocol := uint16(0b0110<<12) | docol&0xFFF
	addr := head & 0xFFF
	for steps := 0; steps < 512; steps++ {
		lenWord := mem[(addr+1)&0xFFF]
		n := int(lenWord & 0x3FFF)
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
			Addr:   addr,
			CFA:    cfa,
			Name:   name.String(),
			Len:    n,
			Imm:    lenWord&0x8000 != 0,
			Colon:  mem[cfa] == jmpDocol,
			Hidden: lenWord&0x4000 != 0,
		})
		if addr == 0 {
			break
		}
		addr = mem[addr] & 0xFFF
	}
	return out
}

// loadKernel reads the kernel's Forth source from path. A missing file
// leaves the scenario without one.
func (s *Scenario) loadKernel(path string) error {
	text, err := readKernel(path)
	if err != nil {
		return fmt.Errorf("reading kernel source %s: %w", path, err)
	}
	s.Kernel, s.kernelPath = text, path
	s.firstGen, s.secondGen = nil, nil
	return nil
}

// loadedWords returns the names FIND can see once the prelude has loaded.
// That includes words made by defining words, which no scan of the source
// text would recognise. It is nil when the prelude does not load cleanly.
func (s *Scenario) loadedWords() map[string]bool {
	if s.loaded != nil {
		return s.loaded
	}
	img, _, ok := s.warmStart()
	if !ok || s.Forth == nil {
		return nil
	}
	s.loaded = map[string]bool{}
	head, ok := s.Labels[s.Forth.HeadLabel]
	if !ok {
		return s.loaded
	}
	for _, e := range walkDictionary(img, img[head], s.Labels[s.Forth.DocolLabel]) {
		if !e.Hidden {
			s.loaded[e.Name] = true
		}
	}
	return s.loaded
}
