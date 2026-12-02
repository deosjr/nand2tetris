package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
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

// preludeLine is one source line that reaches the machine.
type preludeLine struct {
	Line int    // 1-based line number in the file
	Text string // the line, trailing whitespace removed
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
	whole, m := run(len(lines), true)
	if whole == "" {
		s.warmImage = new([4096]uint16)
		*s.warmImage = m.cpu.RAM.mem
		s.warmOut = append([]uint16{}, m.output.tape...)
		return ""
	}
	for n := 1; n <= len(lines); n++ {
		if p, _ := run(n, false); p != "" {
			return fmt.Sprintf("%s line %d (%s): %s", s.Prelude.Path, lines[n-1].Line, lines[n-1].Text, p)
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
		return fmt.Sprintf("%s line %d (%s): %s, or an immediate word in it read the ; as its own input",
			s.Prelude.Path, lines[n-1].Line, lines[n-1].Text, whole)
	}
	return fmt.Sprintf("%s: %s", s.Prelude.Path, whole)
}

const openDefinition = "it ends inside a definition: a ; is missing"

// compiling reports whether the machine is in compile state.
func (s *Scenario) compiling(m *bootedMachine) bool {
	a, ok := s.Labels["STATE"]
	return ok && m.cpu.RAM.mem[a] != 0
}
