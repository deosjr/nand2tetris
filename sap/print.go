package main

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/printout.html
var printFS embed.FS

var printTemplate = template.Must(template.New("").Funcs(template.FuncMap{
	"hex3": func(v uint16) string { return fmt.Sprintf("%03X", v) },
	"hex4": func(v uint16) string { return fmt.Sprintf("%04X", v) },
}).ParseFS(printFS, "templates/printout.html"))

// The printout is the assembler listing laid out for paper: address and
// hex word next to every source line, labels with the places that refer
// to them, data cells decoded, and a wide empty margin for pen notes.

type printout struct {
	Source    string
	Generated string
	Words     int
	Header    []string // the file's leading comment block
	Registers []printRegister
	Dict      []dictEntry
	Labels    []printLabel
	Sections  []printSection
	Reference []printRefGroup
}

type printRegister struct{ Name, Role string }

type printLabel struct {
	Name string
	Addr uint16
}

type printSection struct {
	Title    string
	Desc     []string
	From, To uint16
	HasCode  bool
	NewPage  bool
	Blocks   []printBlock
	rowCount int
}

// A block is a run of rows between blank lines; the stylesheet tries to
// keep a block on one page.
type printBlock struct{ Rows []printRow }

type printRow struct {
	Kind    string // "comment", "label", "code", "org"
	Line    int    // 1-based source line
	Addr    uint16
	Val     uint16
	Text    string
	Comment string
	Role    string // link, len, name, imm, data
	Note    string // decoded value for data cells
	Refs    []string
}

type printRefGroup struct {
	Title string
	Note  string
	Rows  []printRef
}

type printRef struct{ Form, Effect string }

var immediateOps = map[string]bool{"LDM": true, "ADM": true, "SBM": true, "STM": true, "ORM": true, "ANM": true, "XNM": true}

// buildPrintout reads the scenario's source file again (the assembler
// drops comment-only and blank lines, the printout wants them) and joins
// it with the listing by source line number.
func buildPrintout(s *Scenario) (*printout, error) {
	data, err := os.ReadFile(s.asmPath)
	if err != nil {
		return nil, err
	}
	byLine := map[int]listingLine{}
	for _, l := range s.Listing {
		byLine[l.Line] = l
	}
	roles, notes := printRoles(s)
	refs := printRefs(s)
	// labels that sit on an emitted word; the others only mark a position
	// (before an ORG, at the end of the file) and get their address printed
	onWord := map[string]bool{}
	for _, l := range s.Listing {
		for _, name := range l.Labels {
			onWord[name] = true
		}
	}

	p := &printout{
		Source:    s.asmPath,
		Generated: time.Now().Format("2006-01-02"),
		Words:     s.codeSize,
		Dict:      scenarioDictionary(s),
		Reference: sap3Reference,
	}
	if f := s.Forth; f != nil {
		p.Registers = []printRegister{
			{"A", "accumulator; clobbered by every subroutine"},
			{"B", "second ALU operand (LDB, memory operands)"},
			{"X0", "CFA of the word being called (set by NEXT and the outer loop)"},
			{"X1 to X6", "scratch; any subroutine may clobber them"},
			{fmt.Sprintf("X%d", f.RSPReg), fmt.Sprintf("RSP, return stack pointer; base %03X, grows up", f.RSBase)},
			{fmt.Sprintf("X%d", f.SPReg), fmt.Sprintf("SP, data stack pointer; base %03X, grows up, points at the next free cell", f.DSBase)},
			{fmt.Sprintf("X%d", f.IPReg), "IP, the inner interpreter's instruction pointer"},
			{"PC, SC1 to SC3", "hardware stack for JMS / JSN / BRB, 4 deep"},
		}
	}
	for name, addr := range s.Labels {
		p.Labels = append(p.Labels, printLabel{name, addr})
	}
	sort.Slice(p.Labels, func(i, j int) bool { return p.Labels[i].Name < p.Labels[j].Name })

	isRule := func(l string) bool { return strings.HasPrefix(l, "; ====") || strings.HasPrefix(l, ";====") }
	stripComment := func(l string) string {
		return strings.TrimPrefix(strings.TrimPrefix(l, ";"), " ")
	}

	lines := strings.Split(string(data), "\n")
	var sec *printSection
	var block *printBlock
	closeBlock := func() {
		if sec != nil && block != nil && len(block.Rows) > 0 {
			sec.Blocks = append(sec.Blocks, *block)
		}
		block = nil
	}
	closeSection := func() {
		closeBlock()
		if sec != nil {
			p.Sections = append(p.Sections, *sec)
		}
		sec = nil
	}
	addRow := func(r printRow) {
		if sec == nil {
			sec = &printSection{Title: "Kernel"}
		}
		if block == nil {
			block = &printBlock{}
		}
		block.Rows = append(block.Rows, r)
		sec.rowCount++
		if r.Kind == "code" {
			if !sec.HasCode {
				sec.From = r.Addr
				sec.HasCode = true
			}
			sec.To = r.Addr
		}
	}

	for i := 0; i < len(lines); i++ {
		raw := strings.TrimRight(lines[i], " \t\r")
		trimmed := strings.TrimSpace(raw)
		switch {
		case isRule(trimmed):
			// banner: rule, comment lines, rule
			var text []string
			j := i + 1
			for ; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if isRule(t) {
					break
				}
				if !strings.HasPrefix(t, ";") {
					break
				}
				text = append(text, stripComment(t))
			}
			if j < len(lines) && isRule(strings.TrimSpace(lines[j])) && len(text) > 0 {
				closeSection()
				sec = &printSection{Title: text[0], Desc: text[1:]}
				i = j
				continue
			}
			// a stray rule: ignore it
		case trimmed == "":
			closeBlock()
		case strings.HasPrefix(trimmed, ";"):
			if sec == nil {
				p.Header = append(p.Header, stripComment(trimmed))
				continue
			}
			addRow(printRow{Kind: "comment", Line: i + 1, Text: stripComment(trimmed)})
		case orgRe.MatchString(strings.TrimSpace(strings.SplitN(trimmed, ";", 2)[0])):
			// an origin directive stands alone, between blocks
			directive := strings.TrimSpace(strings.SplitN(trimmed, ";", 2)[0])
			target, _ := strconv.ParseUint(orgRe.FindStringSubmatch(directive)[1], 16, 12)
			closeBlock()
			addRow(printRow{Kind: "org", Line: i + 1, Text: directive, Addr: uint16(target)})
			closeBlock()
		case labelRe.MatchString(strings.TrimSpace(strings.SplitN(trimmed, ";", 2)[0])):
			// a label may carry a trailing comment, e.g. a stack effect
			parts := strings.SplitN(trimmed, ";", 2)
			name := strings.TrimSuffix(strings.TrimSpace(parts[0]), ":")
			row := printRow{Kind: "label", Line: i + 1, Text: name, Addr: s.Labels[name], Refs: refs[name]}
			if len(parts) == 2 {
				row.Comment = strings.TrimSpace(parts[1])
			}
			if !onWord[name] {
				row.Note = fmt.Sprintf("= %03X, marks a position, emits nothing", row.Addr)
			}
			addRow(row)
		default:
			l, ok := byLine[i+1]
			if !ok {
				return nil, fmt.Errorf("line %d (%q) emitted no word; listing and source disagree", i+1, trimmed)
			}
			comment := l.Comment
			if roles[l.Addr] == "name" && fmt.Sprintf("%q", comment) == notes[l.Addr] {
				comment = "" // the source comment only spells out the name
			}
			addRow(printRow{
				Kind: "code", Line: i + 1, Addr: l.Addr, Val: s.Program[l.Addr],
				Text: l.Text, Comment: comment, Role: roles[l.Addr], Note: notes[l.Addr],
			})
		}
	}
	closeSection()

	// Long sections start on a fresh page so a routine is not split by a
	// page turn; short ones share a page.
	for i := range p.Sections {
		p.Sections[i].NewPage = i == 0 || p.Sections[i].rowCount >= 30
	}
	return p, nil
}

// printRoles classifies cells that are not plain instructions and decodes
// their values: dictionary header fields, immediate operands, data words.
func printRoles(s *Scenario) (roles, notes map[uint16]string) {
	roles, notes = map[uint16]string{}, map[uint16]string{}
	numeric := func(v uint16) string {
		n := fmt.Sprintf("= %d", v)
		if v > 0x20 && v < 0x7F {
			n += fmt.Sprintf(" '%c'", byte(v))
		}
		return n
	}
	for i, l := range s.Listing {
		isLiteral := strings.HasPrefix(l.Text, "0x")
		plain := isLiteral && !strings.Contains(l.Text, "{")
		if i > 0 && immediateOps[s.Listing[i-1].Text] {
			roles[l.Addr] = "imm"
			if plain {
				notes[l.Addr] = numeric(s.Program[l.Addr])
			}
			continue
		}
		if isLiteral {
			roles[l.Addr] = "ptr"
			if plain {
				roles[l.Addr] = "data"
				notes[l.Addr] = numeric(s.Program[l.Addr])
			}
		}
	}
	for _, e := range scenarioDictionary(s) {
		roles[e.Addr] = "link"
		delete(notes, e.Addr)
		roles[e.Addr+1] = "len"
		notes[e.Addr+1] = fmt.Sprintf("length %d", e.Len)
		if e.Imm {
			notes[e.Addr+1] += ", IMMEDIATE"
		}
		for a := e.Addr + 2; a < e.CFA; a++ {
			w := s.Program[a]
			chars := string(rune(w >> 8))
			if w&0xFF != 0 {
				chars += string(rune(w & 0xFF))
			}
			roles[a] = "name"
			notes[a] = fmt.Sprintf("%q", chars)
		}
	}
	return roles, notes
}

// printRefs lists, per label, the instructions that refer to it.
func printRefs(s *Scenario) map[string][]string {
	out := map[string][]string{}
	for _, l := range s.Listing {
		for _, m := range placeholderRe.FindAllStringSubmatch(l.Text, -1) {
			op := strings.Fields(l.Text)[0]
			if strings.HasPrefix(l.Text, "0x") {
				op = "cell"
			}
			out[m[2]] = append(out[m[2]], fmt.Sprintf("%s@%03X", op, l.Addr))
		}
	}
	return out
}

// writePrintout renders the printable listing for a scenario as one
// self-contained HTML file with print CSS (A4 portrait).
func writePrintout(w io.Writer, s *Scenario) error {
	p, err := buildPrintout(s)
	if err != nil {
		return err
	}
	return printTemplate.ExecuteTemplate(w, "printout", p)
}

// sap3Reference is the instruction card on the last page. It describes
// the instructions as this simulator implements them (see sap3Microcode).
var sap3Reference = []printRefGroup{
	{
		Title: "Memory reference",
		Note:  "a is a 12-bit absolute address; works from any page.",
		Rows: []printRef{
			{"LDA a", "A = M[a]"},
			{"ADD a", "A = A + M[a]"},
			{"SUB a", "A = A - M[a]"},
			{"STA a", "M[a] = A"},
			{"LDB a", "B = M[a]"},
		},
	},
	{
		Title: "Jumps and calls",
		Note:  "JMS and JSN push the return address on the 4-deep hardware stack.",
		Rows: []printRef{
			{"JMP a", "PC = a"},
			{"JAZ a", "jump if A = 0"},
			{"JAM a", "jump if A < 0 (bit 15 set)"},
			{"JMS a", "call a"},
			{"JSN n", "call the address in Xn"},
			{"BRB", "return"},
		},
	},
	{
		Title: "Page-relative",
		Note:  "o is an 8-bit offset; the target must be on the same 256-word page. Written {:LABEL}.",
		Rows: []printRef{
			{"LDX n,o", "Xn = M[page:o]"},
			{"JIZ n,o", "jump if Xn = 0"},
			{"JIM n,o", "jump if Xn < 0"},
		},
	},
	{
		Title: "Index registers",
		Note:  "n is 0 to 9.",
		Rows: []printRef{
			{"INX n", "Xn = Xn + 1"},
			{"DEX n", "Xn = Xn - 1"},
			{"XCH n", "swap A and Xn"},
			{"DSZ n", "Xn = Xn - 1, then skip the next word if Xn = 0"},
			{"ISZ n", "Xn = Xn + 1, then skip the next word if Xn = 0"},
			{"LDN n", "A = M[Xn]"},
			{"ADN n", "A = A + M[Xn]"},
			{"SBN n", "A = A - M[Xn]"},
			{"STN n", "M[Xn] = A"},
		},
	},
	{
		Title: "Immediate",
		Note:  "The operand is the next word, which is then skipped. STM writes into that word: a scratch cell inside the code.",
		Rows: []printRef{
			{"LDM / v", "A = v"},
			{"ADM / v", "A = A + v"},
			{"SBM / v", "A = A - v"},
			{"ORM / v", "A = A or v"},
			{"ANM / v", "A = A and v"},
			{"XNM / v", "A = A xor v"},
			{"STM / cell", "cell = A"},
		},
	},
	{
		Title: "Accumulator",
		Note:  "Logic operations combine A with B.",
		Rows: []printRef{
			{"CLA", "A = 0"},
			{"CMA", "A = not A"},
			{"CMB", "B = not B"},
			{"IOR  AND  XOR", "A = A or B, A and B, A xor B"},
			{"NOR  NAN", "A = not (A or B), not (A and B)"},
			{"SHL  SHR", "shift A one bit, zero fill"},
			{"RAL  RAR", "rotate A one bit"},
		},
	},
	{
		Title: "Assembler notation",
		Note:  "Addresses and register numbers are hex. Labels are resolved before anything is encoded, so forward references work.",
		Rows: []printRef{
			{"NAME:", "label: the address of the next word"},
			{"{NAME}", "12-bit address of a label"},
			{"{:NAME}", "8-bit same-page offset of a label"},
			{"0x1F", "a data word"},
			{"ORG B00", "place the next word at B00; the gap is not emitted"},
			{"; text", "comment to end of line"},
		},
	},
	{
		Title: "Input, output, control",
		Note:  "Ports 0 to 7 are inputs, 8 to 15 outputs. Port 0 is the program tape, port 1 the token tape.",
		Rows: []printRef{
			{"INP n", "A = port n, and the tape advances"},
			{"OUT n", "port n = A"},
			{"NOP", "nothing"},
			{"HLT", "stop the clock"},
		},
	},
}
