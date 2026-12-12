package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Running a Forth source file on the machine from the command line,
// without the debugger and without an exercise around it.
//
// The machine boots the assembled kernel, reads the prelude and then the
// file. With twoPass set the file goes through twice, wrapped exactly as
// the kernel source is for the self-compilation exercises, and what comes
// out of the output port is shown as an image and not as text.

const fileRunTickCap = selfCompileTickCap

// The data stack has one page. What follows it is not stack.
const dataStackCells = 0x100

// runProgress, when set, gets a line every few seconds during a long run.
var runProgress io.Writer

// fileRun is how one run of a source file ended.
type fileRun struct {
	Source   *prelude
	TwoPass  bool
	Ticks    int
	Output   []uint16
	Stack    []uint16
	ErrFlag  uint16
	FirstErr int  // offset in the input of the token behind the first error, -1 for none
	Open     bool // the input ended inside a definition
	Err      error
}

func (s *Scenario) runSource(src *prelude, twoPass bool) *fileRun {
	r := &fileRun{Source: src, TwoPass: twoPass, FirstErr: -1}
	input := src.Text
	if twoPass {
		input = kernelTape(src.Text)
	}
	const sentinel = uint16(0xDEAD)
	local := *s
	local.Input = input
	var m *bootedMachine
	if img, _, ok := s.warmStart(); ok {
		local.Program = *img
		local.Prelude = nil
		local.Program[s.Forth.ErrFlag] = sentinel
		m = local.bootLoaded()
	} else {
		// No prelude at all: a cold machine, straight into the input.
		local.Program[s.Forth.ErrFlag] = sentinel
		m = local.Boot()
	}
	errors, counted := s.Labels["ERRORS"]
	stackEnd := s.Forth.DSBase + dataStackCells
	// The dictionary grows upwards from where the kernel's first part ends,
	// until it meets the next thing the kernel has in memory.
	dp, hasDP := s.Labels["DP"]
	dictEnd := uint16(0)
	if hasDP {
		for _, seg := range s.Segments {
			if seg.Start > local.Program[dp] {
				dictEnd = seg.Start
				break
			}
		}
	}
	spSet := false // the kernel has set SP up; before that it is 0
	started := time.Now()
	told := started
	for !m.cpu.Halted() {
		if r.Ticks >= fileRunTickCap {
			r.Err = fmt.Errorf("no HLT after %d ticks: infinite loop, or a word never returns", fileRunTickCap)
			break
		}
		if r.Err = safeTick(m); r.Err != nil {
			break
		}
		r.Ticks++
		// The tape reader runs one character ahead of the machine.
		at := m.tokens.position() - 2 - m.preludeLen
		if counted && r.FirstErr < 0 && m.cpu.RAM.mem[errors] != 0 {
			r.FirstErr = at
		}
		// A push beyond the last cell of the data stack lands in whatever
		// memory comes next, and from there on nothing can be trusted:
		// the machine is stopped at once.
		sp := m.cpu.X[s.Forth.SPReg].Out()
		switch {
		case sp >= s.Forth.DSBase:
			spSet = true
		case spSet:
			// Below the base there is no stack, only the cells of whatever
			// lives there, and the next push would overwrite them.
			r.Err = fmt.Errorf("the data stack is empty and a word took one more value from it: SP is %03X, below the base at %03X", sp, s.Forth.DSBase)
			r.FirstErr = at
		}
		if r.Err != nil {
			break
		}
		if sp > stackEnd {
			r.Err = fmt.Errorf("the data stack is full: it has room for %d values, from %03X to %03X, and one more was pushed, over the cell at %03X",
				dataStackCells, s.Forth.DSBase, stackEnd-1, stackEnd)
			r.FirstErr = at
			break
		}
		if dictEnd != 0 && m.cpu.RAM.mem[dp] > dictEnd {
			r.Err = fmt.Errorf("the dictionary is full: HERE is %03X, past %03X, where the kernel has cells of its own",
				m.cpu.RAM.mem[dp], dictEnd)
			r.FirstErr = at
			break
		}
		if runProgress != nil && r.Ticks%(1<<20) == 0 && time.Since(told) > 5*time.Second {
			told = time.Now()
			fmt.Fprintf(runProgress, "still running after %ds: %d ticks, reading %s\n",
				int(told.Sub(started).Seconds()), r.Ticks, r.place(at))
		}
	}
	r.Output = m.output.tape
	if r.Err != nil {
		if r.FirstErr < 0 {
			r.FirstErr = m.tokens.position() - 2 - m.preludeLen
		}
		return r
	}
	r.ErrFlag = m.cpu.RAM.mem[s.Forth.ErrFlag]
	if r.ErrFlag == sentinel {
		r.Err = fmt.Errorf("halted without reaching the end of the input: HLT outside the outer loop")
		r.FirstErr = m.tokens.position() - 2 - m.preludeLen
		return r
	}
	r.Stack, _, _, r.Err = runCaseStack(s, m)
	r.Open = s.compiling(m)
	return r
}

// place turns an offset in the input into words a person can use: the line
// of the file, and for a two-pass run which pass it was in.
func (r *fileRun) place(offset int) string {
	if offset < 0 {
		offset = 0
	}
	pass := ""
	if r.TwoPass {
		const head, middle = len("TARGET PASS1\n"), len("PASS2\n")
		body := len(strings.TrimRight(r.Source.Text, "\n")) + 1
		switch {
		case offset < head:
			return "the line TARGET PASS1 that goes in front of the file"
		case offset < head+body:
			offset -= head
			pass = "pass 1, "
		case offset < head+body+middle:
			return "the line PASS2 between the two passes"
		case offset < head+2*body+middle:
			offset -= head + body + middle
			pass = "pass 2, "
		default:
			return "the line HOST that goes after the file"
		}
	}
	end := 0
	for _, l := range r.Source.Lines {
		end += len(l.Text) + 1
		if offset < end {
			file := ""
			if l.File != "" {
				file = l.File + " "
			}
			text := strings.TrimSpace(l.Text)
			if len(text) > 60 {
				text = text[:60] + "..."
			}
			return fmt.Sprintf("%s%sline %d: %s", pass, file, l.Line, text)
		}
	}
	return pass + "the end of the file"
}

func (r *fileRun) report(w io.Writer) {
	lines := "lines"
	if len(r.Source.Lines) == 1 {
		lines = "line"
	}
	fmt.Fprintf(w, "%s: %d %s of source, %d ticks\n", r.Source.Path, len(r.Source.Lines), lines, r.Ticks)
	if r.TwoPass {
		img, err := imageFromTape(r.Output)
		if err != nil {
			fmt.Fprintf(w, "output:  not an image: %v\n", err)
			fmt.Fprintf(w, "         as text: %q\n", outputText(r.Output))
		} else {
			writeImage(w, img, len(r.Output)/2)
		}
	} else {
		fmt.Fprintf(w, "output:  %q\n", outputText(r.Output))
	}
	switch {
	case r.Err != nil:
		fmt.Fprintf(w, "stopped: %v\n", r.Err)
		if r.FirstErr >= 0 {
			fmt.Fprintf(w, "         the machine had read up to %s\n", r.place(r.FirstErr))
		}
		return
	case r.Stack != nil:
		fmt.Fprintf(w, "stack:   %s\n", stackString(r.Stack))
	}
	if r.ErrFlag != 0 {
		fmt.Fprintf(w, "errors:  %d", r.ErrFlag)
		if r.FirstErr >= 0 {
			fmt.Fprintf(w, ", the first in %s", r.place(r.FirstErr))
		}
		fmt.Fprintln(w)
	}
	if r.Open {
		fmt.Fprintln(w, "note:    "+openDefinition)
	}
}

// writeImage prints the cells an image has a value for, eight to a row,
// with dots where a row has a gap.
func writeImage(w io.Writer, img *targetImage, records int) {
	cells := 0
	for _, written := range img.Written {
		if written {
			cells++
		}
	}
	fmt.Fprintf(w, "image:   %d cells, from %d records\n", cells, records)
	for row := 0; row < len(img.Cells); row += 8 {
		any := false
		var sb strings.Builder
		for a := row; a < row+8; a++ {
			if img.Written[a] {
				any = true
				fmt.Fprintf(&sb, " %04X", img.Cells[a])
			} else {
				sb.WriteString(" ....")
			}
		}
		if any {
			fmt.Fprintf(w, "  %03X %s\n", row, sb.String())
		}
	}
}

// gatherSource builds the input for one run from the -input text, if it
// was given, followed by the files in order. Each part starts on a new
// line. Blank lines and whole-line backslash comments are dropped, as for
// the prelude. With more than one part, every line remembers where it came
// from, so that an error can be placed.
func gatherSource(input string, inputGiven bool, paths []string) (*prelude, error) {
	var names []string
	var parts [][]preludeLine
	if inputGiven {
		var lines []preludeLine
		for i, raw := range strings.Split(input, "\n") {
			text := strings.TrimRight(raw, " \t\r")
			if fields := strings.Fields(text); len(fields) == 0 || fields[0] == `\` {
				continue
			}
			lines = append(lines, preludeLine{Line: i + 1, Text: text})
		}
		names, parts = append(names, "input"), append(parts, lines)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return nil, err
		}
		p, err := readPrelude(path)
		if err != nil {
			return nil, err
		}
		names, parts = append(names, path), append(parts, p.Lines)
	}
	src := &prelude{Path: strings.Join(names, " + ")}
	for i, lines := range parts {
		for _, l := range lines {
			if len(parts) > 1 {
				l.File = names[i]
			}
			src.Lines = append(src.Lines, l)
		}
	}
	src.Text = preludeText(src.Lines)
	return src, nil
}

func runForthSource(w io.Writer, asmPath string, src *prelude, twoPass bool) error {
	// A plain run gets the language and nothing else. The assembler is
	// only loaded for a two-pass run, which cannot do without it.
	tools := forthPreludePath
	if twoPass {
		tools = forthToolsPath()
	}
	s, err := newForthScenarioWith(asmPath, tools, "")
	if err != nil {
		return err
	}
	if p := s.preludeProblem(); p != "" {
		return fmt.Errorf("the prelude does not load: %s", p)
	}
	r := s.runSource(src, twoPass)
	r.report(w)
	if r.Err != nil || r.ErrFlag != 0 {
		return fmt.Errorf("%s did not run cleanly", src.Path)
	}
	return nil
}
