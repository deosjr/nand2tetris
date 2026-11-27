package main

import (
	"strings"
	"testing"
)

func TestORGPlacesWordsAndLabels(t *testing.T) {
	src := []string{
		"JMP {FAR}", // 000
		"0x{BACK}",  // 001: forward reference across the ORG
		"LOW_END:",  // 002, marks the first free low cell
		"ORG B00",
		"FAR:",
		"LDA {LOW_END}", // B00
		"BACK:",
		"JMP 0", // B01
		"END:",  // B02
	}
	words, labels, err := assembleSAP3Words(0, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantLabels := map[string]uint16{"LOW_END": 0x002, "FAR": 0xB00, "BACK": 0xB01, "END": 0xB02}
	for name, want := range wantLabels {
		if got := labels[name]; got != want {
			t.Errorf("label %s = %03X, want %03X", name, got, want)
		}
	}
	want := []struct{ addr, word uint16 }{
		{0x000, 0x6B00}, // JMP B00
		{0x001, 0x0B01}, // address of BACK
		{0xB00, 0x0002}, // LDA 002
		{0xB01, 0x6000}, // JMP 0
	}
	if len(words) != len(want) {
		t.Fatalf("emitted %d words, want %d", len(words), len(want))
	}
	for i, w := range want {
		if words[i].Addr != w.addr || words[i].Word != w.word {
			t.Errorf("word %d: %03X=%04X, want %03X=%04X", i, words[i].Addr, words[i].Word, w.addr, w.word)
		}
	}
	// LOW_END sits before the ORG, so it must not be attached to the word at B00.
	if got := words[2].Labels; len(got) != 1 || got[0] != "FAR" {
		t.Errorf("labels on the word at B00: %v, want [FAR]", got)
	}

	// The dense form zero-fills the gap and ends at the highest address.
	code, _, err := assembleSAP3Labeled(0, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 0xB02 {
		t.Fatalf("dense image is %d words, want %d", len(code), 0xB02)
	}
	for a := 2; a < 0xB00; a++ {
		if code[a] != 0 {
			t.Fatalf("gap cell %03X = %04X, want 0", a, code[a])
		}
	}
	if code[0xB00] != 0x0002 || code[0xB01] != 0x6000 {
		t.Errorf("high block wrong: %04X %04X", code[0xB00], code[0xB01])
	}
}

func TestORGSyntaxAndErrors(t *testing.T) {
	cases := []struct {
		name    string
		base    uint16
		src     []string
		wantErr string // substring; "" means it must assemble
	}{
		{"0x prefix accepted", 0, []string{"ORG 0xB00", "HLT"}, ""},
		{"stepping back into free space is fine", 0, []string{"ORG 10", "NOP", "ORG 0", "HLT"}, ""},
		{"low block grows into the high one", 0, []string{"ORG 2", "HLT", "ORG 0", "NOP", "NOP", "NOP"}, "overlap"},
		{"ORG onto existing code", 0, []string{"NOP", "NOP", "ORG 1", "HLT"}, "overlap"},
		{"ORG below the base of a dense block", 0x100, []string{"ORG 0", "NOP"}, "below the base"},
		{"more than three hex digits is not an address", 0, []string{"ORG 1000", "NOP"}, "invalid opcode"},
		{"page-relative across an ORG is rejected", 0, []string{"LDX 1,{:K}", "ORG 100", "K:", "0x5"}, "different page"},
		{"page-relative within the ORG page works", 0, []string{"ORG B00", "LDX 1,{:K}", "K:", "0x5"}, ""},
		{"running off the end of memory", 0, []string{"ORG FFF", "NOP", "NOP"}, "past the end of memory"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := assembleSAP3Labeled(tc.base, tc.src, nil)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != "" && err == nil:
				t.Fatalf("assembled, want error containing %q", tc.wantErr)
			case tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr):
				t.Fatalf("error %q does not mention %q", err, tc.wantErr)
			}
		})
	}

	// The page-relative offset is taken within the ORG page.
	code, _, err := assembleSAP3Labeled(0, []string{"ORG B00", "LDX 1,{:K}", "K:", "0x5"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := code[0xB00]; got != 0x5101 {
		t.Errorf("LDX 1,{:K} at B00 = %04X, want 5101", got)
	}
}
