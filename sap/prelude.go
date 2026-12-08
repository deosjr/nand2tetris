package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The prelude is Forth source that the machine reads ahead of any other
// input. It is how the language grows once the kernel can compile: words
// defined there need no assembly. The kernel does not know the prelude
// exists. Its text is simply the first thing on the token tape.
//
// forthPreludePath is where the prelude lives, relative to the directory
// the program runs in. A missing file means there is no prelude.
var forthPreludePath = "forth/prelude.fs"

// forthAssemblerPath is a second file that is read straight after the
// prelude, for the exercises, the debugger and a two-pass run: the
// assembler and the target words, for a prelude that keeps the language
// itself apart from those tools. A missing file means the prelude holds
// everything. A plain run of a source file does not load it, so that the
// program has the memory to itself.
var forthAssemblerPath = "forth/assembler.fs"

// A list of prelude files is written the way the system writes a list of
// paths: with a colon between them, on anything but Windows.
const pathListSep = string(os.PathListSeparator)

// forthToolsPath is the prelude followed by the assembler, as one list.
func forthToolsPath() string {
	if forthPreludePath == "" || forthAssemblerPath == "" {
		return forthPreludePath
	}
	return forthPreludePath + pathListSep + forthAssemblerPath
}

// preludeLine is one source line that reaches the machine.
type preludeLine struct {
	Line int    // 1-based line number in the file
	Text string // the line, trailing whitespace removed
	File string // which file, when an input is put together from several; else empty
}

// prelude is a loaded prelude file.
type prelude struct {
	Path  string
	Lines []preludeLine
	Text  string // what goes on the token tape: every line followed by a newline
}

// readPrelude loads Forth source from path. Blank lines are dropped, and so
// are lines whose first token is a backslash: those are comments, and the
// kernel has no comment word of its own. Everything else is passed on
// unchanged, one line per line, so that line-based error recovery in the
// kernel sees the same lines as the file has.
func readPrelude(path string) (*prelude, error) {
	if !strings.Contains(path, pathListSep) {
		return readPreludeFile(path)
	}
	// A list of files, read in order as one prelude. Every line remembers
	// its file, so that a problem can be placed.
	all := &prelude{Path: path}
	for _, one := range filepath.SplitList(path) {
		p, err := readPreludeFile(one)
		if err != nil {
			return nil, err
		}
		for _, l := range p.Lines {
			l.File = one
			all.Lines = append(all.Lines, l)
		}
	}
	all.Text = preludeText(all.Lines)
	return all, nil
}

// name is the prelude's file, or files, for a message.
func (p *prelude) name() string {
	var files []string
	for _, l := range p.Lines {
		if l.File != "" && (len(files) == 0 || files[len(files)-1] != l.File) {
			files = append(files, l.File)
		}
	}
	if len(files) == 0 {
		return strings.ReplaceAll(p.Path, pathListSep, " + ")
	}
	return strings.Join(files, " + ")
}

// where names the file and line a prelude line came from.
func (p *prelude) where(l preludeLine) string {
	file := l.File
	if file == "" {
		file = p.Path
	}
	return fmt.Sprintf("%s line %d (%s)", file, l.Line, l.Text)
}

func readPreludeFile(path string) (*prelude, error) {
	p := &prelude{Path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	for i, raw := range strings.Split(string(data), "\n") {
		text := strings.TrimRight(raw, " \t\r")
		fields := strings.Fields(text)
		if len(fields) == 0 || fields[0] == `\` {
			continue
		}
		p.Lines = append(p.Lines, preludeLine{Line: i + 1, Text: text})
	}
	p.Text = preludeText(p.Lines)
	return p, nil
}

func preludeText(lines []preludeLine) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// defines reports whether the prelude contains a colon definition of name.
// It reads the source text, so it is true as soon as the line is written,
// whether or not the definition works. A ": NAME" inside a bracket comment
// does not count. Comments are only skipped once the prelude has defined
// the comment word itself, since before that a bracket is not a comment.
func (p *prelude) defines(name string) bool {
	if p == nil {
		return false
	}
	comments, inComment := false, false
	for _, l := range p.Lines {
		fields := strings.Fields(l.Text)
		for i, f := range fields {
			switch {
			case inComment:
				inComment = !strings.Contains(f, ")")
			case comments && f == "(" && !(i > 0 && fields[i-1] == ":"):
				inComment = true
			case f == ":" && i+1 < len(fields):
				if fields[i+1] == name {
					return true
				}
				if fields[i+1] == "(" {
					comments = true
				}
			}
		}
	}
	return false
}

// preludeProblem runs the prelude on its own and describes what is wrong
// with it, or returns "" when it loads cleanly: no errors, nothing left on
// the stack, no definition left open. The result is cached, since every
// exercise case asks.
func (s *Scenario) preludeProblem() string {
	if s.Prelude == nil || len(s.Prelude.Lines) == 0 || s.Forth == nil {
		return ""
	}
	if !s.preludeChecked {
		s.preludeErr = s.checkPrelude()
		s.preludeChecked = true
	}
	return s.preludeErr
}

// warmStart returns the state a clean prelude leaves behind: the whole of
// memory at the moment the machine has read the prelude and found nothing
// more, and whatever the prelude printed. Loading that image into a fresh
// machine gives the same Forth as compiling the prelude again, because
// everything the prelude built lives in memory and the outer loop sets its
// stack pointers itself. ok is false when there is no prelude or it does
// not load cleanly; callers then boot the ordinary way.
func (s *Scenario) warmStart() (image *[4096]uint16, printed []uint16, ok bool) {
	if s.preludeProblem() != "" || s.warmImage == nil {
		return nil, nil, false
	}
	return s.warmImage, s.warmOut, true
}

func (s *Scenario) checkPrelude() string {
	lines := s.Prelude.Lines
	// run feeds the first n lines and nothing else. strict also demands a
	// clean finish, which only makes sense for the whole file: a definition
	// may span lines.
	run := func(n int, strict bool) (string, *bootedMachine) {
		local := *s
		local.Prelude = &prelude{Path: s.Prelude.Path, Lines: lines[:n], Text: preludeText(lines[:n])}
		stack, errFlag, m, err := runCold(&local, "")
		switch {
		case err != nil:
			return err.Error(), m
		case errFlag != 0:
			return fmt.Sprintf("ERRFLAG %d: a token is neither a known word nor a number", errFlag), m
		case !strict:
			return "", m
		case len(stack) != 0:
			return fmt.Sprintf("it leaves %v on the stack", stack), m
		}
		if s.compiling(m) {
			return openDefinition, m
		}
		return "", m
	}
	whole, m, at := s.runWholePrelude()
	if whole == "" {
		s.warmImage = new([4096]uint16)
		*s.warmImage = m.cpu.RAM.mem
		s.warmOut = append([]uint16{}, m.output.tape...)
		return ""
	}
	if at >= 0 {
		return fmt.Sprintf("%s: %s", s.Prelude.where(lines[at]), whole)
	}
	// The run did not show where it went wrong. Feed the file one line
	// more at a time until the trouble appears. This is slow, and only
	// happens for a kernel without an ERRORS cell.
	if whole != openDefinition && !strings.Contains(whole, "on the stack") {
		for n := 1; n <= len(lines); n++ {
			if p, _ := run(n, false); p != "" {
				return fmt.Sprintf("%s: %s", s.Prelude.where(lines[n-1]), p)
			}
		}
	}
	if whole == openDefinition {
		// No line fails by itself, yet the file ends in compile state. The
		// definition at fault starts on the first line from which every
		// longer prefix also ends in compile state.
		n := len(lines)
		for n > 1 {
			if _, m := run(n-1, false); m == nil || !s.compiling(m) {
				break
			}
			n--
		}
		return fmt.Sprintf("%s: %s, or an immediate word in it read the ; as its own input",
			s.Prelude.where(lines[n-1]), whole)
	}
	return fmt.Sprintf("%s: %s", s.Prelude.name(), whole)
}

// runWholePrelude loads the whole prelude once and judges it as checkPrelude
// needs: "" for a clean load, otherwise what is wrong. While the machine
// runs, it watches for the first sign of trouble and notes how far the
// input tape had been read at that moment. at is the index of the line
// that position falls in, or -1 when the run gave no such moment: a value
// left on the stack or an open definition only show at the very end.
//
// The signs: the kernel's error counter leaves 0, the data stack pointer
// drops below its base, or the run ends without a clean halt, which is a
// hang or a jump into data. One run is enough for all of them, where
// feeding the file line by line would take one run per line.
func (s *Scenario) runWholePrelude() (problem string, m *bootedMachine, at int) {
	const sentinel = uint16(0xDEAD)
	local := *s
	local.Input = ""
	local.Program[s.Forth.ErrFlag] = sentinel
	m = local.Boot()

	first := -1 // tape position at the first sign of trouble
	errors, counted := s.Labels["ERRORS"]
	spSet := false
	watch := func() {
		if first >= 0 {
			return
		}
		if counted && m.cpu.RAM.mem[errors] != 0 {
			first = m.tokens.position()
			return
		}
		sp := m.cpu.X[s.Forth.SPReg].Out()
		switch {
		case sp >= s.Forth.DSBase:
			spSet = true
		case spSet:
			first = m.tokens.position()
		}
	}
	stack, errFlag, _, err := runToHaltWatching(s, m, sentinel, watch)
	lineAt := func(pos int) int {
		if pos < 0 {
			return -1
		}
		// The tape reader runs one character ahead of the machine: it
		// hands the port its next value as soon as the last one is taken.
		// So of pos characters handed over, the machine has read pos-1,
		// and the last of those is at index pos-2. Every line is its text
		// and a newline.
		end := 0
		for i, l := range s.Prelude.Lines {
			end += len(l.Text) + 1
			if pos-2 < end {
				return i
			}
		}
		return len(s.Prelude.Lines) - 1
	}
	switch {
	case err != nil:
		if first < 0 {
			first = m.tokens.position()
		}
		return err.Error(), m, lineAt(first)
	case errFlag != 0:
		return fmt.Sprintf("ERRFLAG %d: a token is neither a known word nor a number", errFlag), m, lineAt(first)
	case len(stack) != 0:
		return fmt.Sprintf("it leaves %v on the stack", stack), m, -1
	case s.compiling(m):
		return openDefinition, m, -1
	}
	return "", m, -1
}

const openDefinition = "it ends inside a definition: a ; is missing"

// compiling reports whether the machine is in compile state.
func (s *Scenario) compiling(m *bootedMachine) bool {
	a, ok := s.Labels["STATE"]
	return ok && m.cpu.RAM.mem[a] != 0
}
