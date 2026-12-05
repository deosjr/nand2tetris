package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// Self-compilation: the Forth running on the machine reads the source of
// its own kernel, written for an assembler that is itself Forth, and
// writes the kernel image out through the output port.
//
// forthKernelPath is where that kernel source lives, relative to the
// directory the program runs in. A missing file means there is none yet.
var forthKernelPath = "forth/kernel.fs"

// The image leaves the machine as a stream of records on the output tape:
// an address, then the value for that address. A later record for the
// same address replaces an earlier one, which is how a cell that had to
// be written before its final value was known gets corrected.
type targetImage struct {
	Cells   [4096]uint16
	Written [4096]bool
}

func imageFromTape(tape []uint16) (*targetImage, error) {
	if len(tape)%2 != 0 {
		return nil, fmt.Errorf("the output tape holds %d words, an odd number: every record is an address followed by a value", len(tape))
	}
	img := &targetImage{}
	for i := 0; i < len(tape); i += 2 {
		addr := tape[i]
		if addr > 0xFFF {
			return nil, fmt.Errorf("record %d has address %04X, which is outside the 4096 words of memory", i/2+1, addr)
		}
		img.Cells[addr] = tape[i+1]
		img.Written[addr] = true
	}
	return img, nil
}

// kernelTape is the input that drives one self-compilation. The kernel
// source goes through the machine twice, as a two-pass assembler on paper
// tape would have it fed: the first pass only finds out where every label
// ends up, the second writes the image.
func kernelTape(kernel string) string {
	kernel = strings.TrimRight(kernel, "\n") + "\n"
	return "TARGET PASS1\n" + kernel + "PASS2\n" + kernel + "HOST\n"
}

// readKernel loads the kernel source. Blank lines and whole-line backslash
// comments are dropped, exactly as for the prelude.
func readKernel(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	p, err := readPrelude(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return p.Text, nil
}

func kernelExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

const selfCompileTickCap = 400_000_000

// A second generation does the same work as the first, plus reading the
// prelude. If it needs much more than that, it has gone astray.
const secondGenAllowance = 40_000_000

// compiled is the outcome of running kernelTape on some machine.
type compiled struct {
	Image   *targetImage
	ErrFlag uint16
	Ticks   int
	Err     error
}

// compileKernel boots program, lets it read the prelude if withPrelude is
// set, feeds it the kernel tape and collects the image it writes.
func (s *Scenario) compileKernel(program [4096]uint16, withPrelude bool) *compiled {
	return s.compileKernelWithin(program, withPrelude, selfCompileTickCap)
}

func (s *Scenario) compileKernelWithin(program [4096]uint16, withPrelude bool, tickCap int) *compiled {
	local := *s
	local.Program = program
	local.Input = kernelTape(s.Kernel)
	skip := 0
	if withPrelude {
		skip = len(s.warmOut) // what the prelude itself prints comes first
	} else {
		local.Prelude = nil
	}
	const sentinel = uint16(0xDEAD)
	local.Program[s.Forth.ErrFlag] = sentinel
	m := local.Boot()
	c := &compiled{}
	for !m.cpu.Halted() {
		if c.Ticks > tickCap {
			c.Err = fmt.Errorf("no HLT after %d ticks while compiling the kernel", tickCap)
			return c
		}
		if c.Err = safeTick(m); c.Err != nil {
			return c
		}
		c.Ticks++
	}
	c.ErrFlag = m.cpu.RAM.mem[s.Forth.ErrFlag]
	if c.ErrFlag == sentinel {
		c.Err = fmt.Errorf("the machine halted without reaching the end of the input: HLT outside the outer loop")
		return c
	}
	tape := m.output.tape
	if skip > len(tape) {
		skip = len(tape)
	}
	c.Image, c.Err = imageFromTape(tape[skip:])
	return c
}

// selfCompile runs the kernel source on the assembled kernel, once per
// scenario. It starts from the memory a clean prelude leaves behind.
func (s *Scenario) selfCompile() *compiled {
	if s.firstGen != nil {
		return s.firstGen
	}
	img, _, ok := s.warmStart()
	switch {
	case s.Kernel == "":
		s.firstGen = &compiled{Err: fmt.Errorf("there is no kernel source at %s", s.kernelPath)}
	case !ok:
		s.firstGen = &compiled{Err: fmt.Errorf("the prelude does not load: %s", s.preludeProblem())}
	default:
		s.firstGen = s.compileKernel(*img, false)
	}
	return s.firstGen
}

// secondGen boots the image the first generation wrote, as a cold machine
// that has to read the prelude for itself, and lets it compile the kernel
// again.
func (s *Scenario) selfCompileAgain() *compiled {
	if s.secondGen != nil {
		return s.secondGen
	}
	first := s.selfCompile()
	if first.Err != nil {
		s.secondGen = &compiled{Err: first.Err}
		return s.secondGen
	}
	s.secondGen = s.compileKernelWithin(first.Image.Cells, true, 2*first.Ticks+secondGenAllowance)
	return s.secondGen
}

// kernelDiff compares an image with the kernel the Go assembler produced
// from the assembly source.
type kernelDiff struct {
	Total   int // cells the assembled kernel has
	Written int // of those, how many the image has a value for at all
	Matched int // of those, how many the image reproduces
	Extra   int // cells the image writes where the assembled kernel has none
	First   string
}

func (s *Scenario) diffKernel(img *targetImage) kernelDiff {
	var d kernelDiff
	source := map[uint16]listingLine{}
	for _, l := range s.Listing {
		source[l.Addr] = l
	}
	note := func(text string) {
		if d.First == "" {
			d.First = text
		}
	}
	for a := 0; a < len(img.Cells); a++ {
		addr := uint16(a)
		want, got := s.Program[a], img.Cells[a]
		switch {
		case s.assembled(addr) && img.Written[a] && got == want:
			d.Total++
			d.Written++
			d.Matched++
		case s.assembled(addr):
			d.Total++
			if img.Written[a] {
				d.Written++
			}
			l := source[addr]
			where := fmt.Sprintf("%s line %d: %s", s.asmPath, l.Line, strings.TrimSpace(l.Text))
			if len(l.Labels) > 0 {
				where += " (at " + strings.Join(l.Labels, ", ") + ")"
			}
			if img.Written[a] {
				note(fmt.Sprintf("first difference at %03X: the image has %04X, the assembled kernel has %04X, from %s", addr, got, want, where))
			} else {
				note(fmt.Sprintf("first difference at %03X: the image has nothing there, the assembled kernel has %04X, from %s", addr, want, where))
			}
		case img.Written[a]:
			d.Extra++
			note(fmt.Sprintf("first difference at %03X: the image has %04X there, the assembled kernel has no cell at that address", addr, got))
		}
	}
	return d
}

// kernelReproduced is the check for the kernel exercise.
func kernelReproduced(s *Scenario) error {
	c := s.selfCompile()
	if c.Err != nil {
		return c.Err
	}
	d := s.diffKernel(c.Image)
	if d.Matched == d.Total && d.Extra == 0 {
		if c.ErrFlag != 0 {
			return fmt.Errorf("the image is right, but ERRFLAG is %d: errors happened along the way", c.ErrFlag)
		}
		return nil
	}
	msg := fmt.Sprintf("%d of %d cells reproduced", d.Matched, d.Total)
	if d.Extra > 0 {
		msg += fmt.Sprintf(", %d cells too many", d.Extra)
	}
	if c.ErrFlag != 0 {
		msg += fmt.Sprintf(", ERRFLAG %d", c.ErrFlag)
	}
	return fmt.Errorf("%s; %s", msg, d.First)
}

// fixedPoint is the check for the last exercise: the image compiles the
// kernel source into the same image.
func fixedPoint(s *Scenario) error {
	first := s.selfCompile()
	if first.Err != nil {
		return first.Err
	}
	// An image with large parts missing cannot run, and a machine that
	// boots it wanders until the tick limit. Wait until the kernel is
	// nearly whole. A kernel changed on purpose still passes this bar.
	if d := s.diffKernel(first.Image); d.Written*10 < d.Total*9 {
		return fmt.Errorf("the image has %d of the kernel's %d cells so far; it is booted once the kernel exercise is nearly complete", d.Written, d.Total)
	}
	second := s.selfCompileAgain()
	if second.Err != nil {
		return fmt.Errorf("the image the kernel source compiled to does not get through the same job: %w", second.Err)
	}
	if second.ErrFlag != 0 {
		return fmt.Errorf("the second generation ends with ERRFLAG %d", second.ErrFlag)
	}
	for a := range first.Image.Cells {
		if first.Image.Written[a] != second.Image.Written[a] || first.Image.Cells[a] != second.Image.Cells[a] {
			return fmt.Errorf("the second generation differs from the first at %03X: %04X, where the first has %04X",
				a, second.Image.Cells[a], first.Image.Cells[a])
		}
	}
	return nil
}
