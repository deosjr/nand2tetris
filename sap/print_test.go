package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The printout must show every emitted word exactly once, in address
// order, and keep the file's section structure.
func TestPrintout(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := buildPrintout(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Header) == 0 {
		t.Error("file header comment block is missing from the front sheet")
	}
	if len(p.Sections) < 2 {
		t.Fatalf("found %d sections, expected the file's banner sections", len(p.Sections))
	}

	next := uint16(0)
	labels := map[string]bool{}
	for _, sec := range p.Sections {
		if sec.Title == "" {
			t.Error("section without a title")
		}
		for _, b := range sec.Blocks {
			for _, r := range b.Rows {
				switch r.Kind {
				case "org":
					next = r.Addr
				case "code":
					if r.Addr != next {
						t.Fatalf("line %d: address %03X, expected %03X (word skipped or repeated)", r.Line, r.Addr, next)
					}
					if r.Val != s.Program[r.Addr] {
						t.Errorf("line %d: word %04X differs from program image %04X", r.Line, r.Val, s.Program[r.Addr])
					}
					next++
				case "label":
					labels[r.Text] = true
					if r.Addr != s.Labels[r.Text] {
						t.Errorf("label %s printed at %03X, assembler says %03X", r.Text, r.Addr, s.Labels[r.Text])
					}
				}
			}
		}
	}
	// printed counts code rows only: comments are the remaining kind
	codeRows := 0
	for _, sec := range p.Sections {
		for _, b := range sec.Blocks {
			for _, r := range b.Rows {
				if r.Kind == "code" {
					codeRows++
				}
			}
		}
	}
	if codeRows != s.codeSize {
		t.Errorf("printed %d words, kernel has %d", codeRows, s.codeSize)
	}
	for name := range s.Labels {
		if !labels[name] {
			t.Errorf("label %s is missing from the printout", name)
		}
	}

	// name cells are decoded; + is the entry at address 0
	roles, notes := printRoles(s)
	if roles[0] != "link" || roles[1] != "len" || roles[2] != "name" || notes[2] != `"+"` {
		t.Errorf("header of + decoded as roles %q %q %q, name note %q", roles[0], roles[1], roles[2], notes[2])
	}

	var buf bytes.Buffer
	if err := writePrintout(&buf, s); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SAP3 instruction reference", "Labels by name", "@page"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("rendered HTML lacks %q", want)
		}
	}
}

// A label line may carry a trailing comment, such as a stack effect. The
// printout keeps the label and shows the comment next to it.
func TestPrintoutLabelWithComment(t *testing.T) {
	src := `; tiny kernel
PLUS:           ; ( a b -- a+b )
        0x0
        0x1
        0x2B00
PLUS_CFA:
        BRB
DOCOL:
        BRB
HEAD:
        0x{PLUS}
`
	path := filepath.Join(t.TempDir(), "k.asm")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := newForthScenario(path, "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := buildPrintout(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range p.Sections {
		for _, b := range sec.Blocks {
			for _, r := range b.Rows {
				if r.Kind == "label" && r.Text == "PLUS" {
					if r.Comment != "( a b -- a+b )" {
						t.Errorf("label comment = %q", r.Comment)
					}
					return
				}
			}
		}
	}
	t.Error("label PLUS missing from the printout")
}
