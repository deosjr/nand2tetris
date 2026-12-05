package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImageFromTape(t *testing.T) {
	img, err := imageFromTape([]uint16{0x100, 7, 0x101, 8, 0x100, 9})
	if err != nil {
		t.Fatal(err)
	}
	if img.Cells[0x100] != 9 || img.Cells[0x101] != 8 {
		t.Errorf("cells %04X %04X, want the later record to win: 0009 0008", img.Cells[0x100], img.Cells[0x101])
	}
	if !img.Written[0x100] || !img.Written[0x101] || img.Written[0x102] {
		t.Error("the written marks are wrong")
	}
	if _, err := imageFromTape([]uint16{1, 2, 3}); err == nil {
		t.Error("an odd number of words should be refused")
	}
	if _, err := imageFromTape([]uint16{0x1000, 2}); err == nil {
		t.Error("an address past the end of memory should be refused")
	}
}

func TestKernelTapeFeedsTheSourceTwice(t *testing.T) {
	tape := kernelTape("8 DEX,\nBRB,")
	want := "TARGET PASS1\n8 DEX,\nBRB,\nPASS2\n8 DEX,\nBRB,\nHOST\n"
	if tape != want {
		t.Errorf("tape = %q, want %q", tape, want)
	}
}

// The two kernel exercises start when the kernel source file exists, and
// not before.
func TestKernelExercisesNeedTheFile(t *testing.T) {
	s, err := newForthScenarioWith("asm/interpreter.asm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"KERNEL", "FIXED_POINT"} {
		ex := exerciseByKey(key)
		if ex == nil {
			t.Fatalf("no exercise %s", key)
		}
		if err := s.loadKernel(filepath.Join(t.TempDir(), "missing.fs")); err != nil {
			t.Fatal(err)
		}
		if ex.started(s) {
			t.Errorf("%s started without a kernel file", key)
		}
		path := filepath.Join(t.TempDir(), "kernel.fs")
		if err := os.WriteFile(path, []byte("\\ nothing yet\n\n8 DEX,\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := s.loadKernel(path); err != nil {
			t.Fatal(err)
		}
		if s.Kernel != "8 DEX,\n" {
			t.Errorf("kernel text %q: comment and blank lines should be dropped", s.Kernel)
		}
		if !ex.started(s) {
			t.Errorf("%s not started although the kernel file exists", key)
		}
	}
}

// Without a prelude there is nothing that could compile the kernel, and
// the case says so instead of running.
func TestKernelCaseWithoutPrelude(t *testing.T) {
	s, err := newForthScenarioWith("asm/interpreter.asm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "kernel.fs")
	if err := os.WriteFile(path, []byte("8 DEX,\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.loadKernel(path); err != nil {
		t.Fatal(err)
	}
	err = kernelReproduced(s)
	if err == nil || !strings.Contains(err.Error(), "prelude") {
		t.Errorf("err = %v, want it to mention the prelude", err)
	}
}

// diffKernel counts and locates differences against the assembled kernel.
func TestDiffKernel(t *testing.T) {
	s, err := newForthScenarioWith("asm/interpreter.asm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	img := &targetImage{}
	for a := range s.Program {
		if s.assembled(uint16(a)) {
			img.Cells[a], img.Written[a] = s.Program[a], true
		}
	}
	if d := s.diffKernel(img); d.Matched != d.Total || d.Extra != 0 || d.First != "" || d.Total != s.codeSize {
		t.Errorf("identical image: %+v, code size %d", d, s.codeSize)
	}
	img.Cells[5] ^= 1
	d := s.diffKernel(img)
	if d.Matched != d.Total-1 || !strings.Contains(d.First, "first difference at 005") || !strings.Contains(d.First, "line") {
		t.Errorf("one wrong cell: %+v", d)
	}
	img.Cells[5] ^= 1
	img.Written[0xA00] = true
	if d := s.diffKernel(img); d.Extra != 1 || !strings.Contains(d.First, "A00") {
		t.Errorf("one extra cell: %+v", d)
	}
}

// A custom case passes or fails on what its function returns, and a word
// made by a defining word counts as present once the prelude has loaded.
func TestCustomCaseAndLoadedWords(t *testing.T) {
	// MAKER uses : and not CREATE, so that the test does not depend on
	// what the kernel's header-making word is called.
	s := preludeScenario(t, ": MAKER : ;\nMAKER MADE 7 ;\n", "")
	ok := exerciseCase{Input: "x", Expect: "y", Custom: func(*Scenario) error { return nil }}
	if r := ok.evaluate(s); !r.Pass {
		t.Errorf("custom case returning nil: %+v", r)
	}
	bad := exerciseCase{Input: "x", Expect: "y", Custom: func(*Scenario) error { return os.ErrInvalid }}
	if r := bad.evaluate(s); r.Pass || r.Message == "" {
		t.Errorf("custom case returning an error: %+v", r)
	}
	if ok.wantText() != "y" {
		t.Errorf("wantText = %q", ok.wantText())
	}
	// MADE was created by a defining word: no ": MADE" in the source.
	if s.Prelude.defines("MADE") {
		t.Fatal("the source scan should not see MADE")
	}
	made := exercise{Prelude: []string{"MADE"}}
	if !made.started(s) {
		t.Error("MADE is in the dictionary after the prelude, so the exercise should count as started")
	}
	missing := exercise{Prelude: []string{"NOTMADE"}}
	if missing.started(s) {
		t.Error("an exercise for a word that does not exist counts as started")
	}
}
