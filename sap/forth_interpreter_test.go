package main

import (
	"reflect"
	"testing"
)

// TestSAP3ForthFromFile is the file-based counterpart to TestSAP3ForthInterpreter.
// It assembles asm/interpreter.asm, loads it via the bootloader, and runs the
// same test cases. The assembly source is the authoritative implementation;
// the Go-side test is purely the harness.
func TestSAP3ForthFromFile(t *testing.T) {
	// Addresses come from the assembled source: a system variable or stack
	// base the kernel defines itself is used where the kernel put it.
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatal(err)
	}
	var (
		code        = s.Program[:]
		errFlagAddr = s.Forth.ErrFlag
		stackBase   = s.Forth.DSBase
		spXReg      = s.Forth.SPReg
	)
	// Only {:LABEL} references are page-relative and the assembler checks
	// those itself. With ORG the image may have gaps between blocks.
	t.Logf("interpreter image: %d words in %d block(s)", s.codeSize, len(s.Segments))

	cases := []struct {
		name      string
		input     string
		wantStack []uint16
		wantErr   uint16
	}{
		{"single push", "42", []uint16{42}, 0},
		{"two pushes", "3 5", []uint16{3, 5}, 0},
		{"simple add", "3 5 +", []uint16{8}, 0},
		{"three pushes", "1 2 3", []uint16{1, 2, 3}, 0},
		{"chained add", "1 2 3 + +", []uint16{6}, 0},
		{"add zero", "0 7 +", []uint16{7}, 0},
		{"unknown token", "FOO", nil, 1}, // neither word nor number → ERRFLAG=1
		{"dup number", "42 DUP", []uint16{42, 42}, 0},
		{"dup latest", "1 2 3 DUP", []uint16{1, 2, 3, 3}, 0},
		{"drop twice", "1 2 3 DROP DROP", []uint16{1}, 0},
		// Hardcoded colon def in dictionary: `: DOUBLE DUP + ;`
		{"colon def DOUBLE", "7 DOUBLE", []uint16{14}, 0},
		{"nested colon", "3 DOUBLE DOUBLE", []uint16{12}, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var program [4096]uint16
			copy(program[:], code)

			// Pre-sentinel ERRFLAG so "never reached HLT" is detectable.
			const errSentinel = uint16(0xDEAD)
			program[errFlagAddr] = errSentinel

			// Port 0: program tape (bootloader reads machine code from here).
			// Port 1: token tape (WORD reads ASCII bytes from here).
			programTape := &TapeReader{tape: program[:]}
			ascii := make([]uint16, len(tc.input))
			for i, c := range []byte(tc.input) {
				ascii[i] = uint16(c)
			}
			tokenTape := &TapeReader{tape: ascii}

			computer := NewSAP3()
			computer.LoadProgram(bootloader)
			computer.RegisterInputDevice(programTape, 0)
			computer.RegisterInputDevice(tokenTape, 1)
			td := &testDebugger{t: t}
			run(computer, td)

			gotErr := computer.RAM.mem[errFlagAddr]
			if gotErr == errSentinel {
				t.Fatalf("ERRFLAG still sentinel 0x%X — outer loop never reached HLT "+
					"(infinite loop, pipeline stall, or all subroutines stubbed out)", gotErr)
			}
			if gotErr != tc.wantErr {
				t.Errorf("ERRFLAG: got %d, want %d", gotErr, tc.wantErr)
			}

			sp := computer.X[spXReg].Out()
			if sp < stackBase {
				t.Fatalf("SP (X%d = 0x%X) below stackBase 0x%X — stack underflow",
					spXReg, sp, stackBase)
			}
			depth := int(sp - stackBase)
			gotStack := make([]uint16, depth)
			for i := 0; i < depth; i++ {
				gotStack[i] = computer.RAM.mem[stackBase+uint16(i)]
			}

			// Stack contents are only defined on the success path.
			if tc.wantErr == 0 {
				if !reflect.DeepEqual(gotStack, tc.wantStack) {
					t.Errorf("stack: got %v (depth %d), want %v (depth %d)",
						gotStack, len(gotStack), tc.wantStack, len(tc.wantStack))
				}
			}
		})
	}
}
