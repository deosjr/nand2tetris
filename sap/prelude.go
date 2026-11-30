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
// whether or not the definition works.
func (p *prelude) defines(name string) bool {
	if p == nil {
		return false
	}
	for _, l := range p.Lines {
		fields := strings.Fields(l.Text)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == ":" && fields[i+1] == name {
				return true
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

func (s *Scenario) checkPrelude() string {
	lines := s.Prelude.Lines
	// run feeds the first n lines and nothing else. strict also demands a
	// clean finish, which only makes sense for the whole file: a definition
	// may span lines.
	run := func(n int, strict bool) string {
		local := *s
		local.Prelude = &prelude{Path: s.Prelude.Path, Lines: lines[:n], Text: preludeText(lines[:n])}
		stack, errFlag, m, err := runCase(&local, "")
		switch {
		case err != nil:
			return err.Error()
		case errFlag != 0:
			return fmt.Sprintf("ERRFLAG %d: a token is neither a known word nor a number", errFlag)
		case !strict:
			return ""
		case len(stack) != 0:
			return fmt.Sprintf("it leaves %v on the stack", stack)
		}
		if a, ok := s.Labels["STATE"]; ok && m.cpu.RAM.mem[a] != 0 {
			return "it ends inside a definition: a ; is missing"
		}
		return ""
	}
	whole := run(len(lines), true)
	if whole == "" {
		return ""
	}
	for n := 1; n <= len(lines); n++ {
		if p := run(n, false); p != "" {
			return fmt.Sprintf("%s line %d (%s): %s", s.Prelude.Path, lines[n-1].Line, lines[n-1].Text, p)
		}
	}
	return fmt.Sprintf("%s: %s", s.Prelude.Path, whole)
}
