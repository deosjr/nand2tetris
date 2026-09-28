package main

import (
	"fmt"
	"reflect"
)

var sap3Mnemonics = [...]string{
	LDA: "LDA", ADD: "ADD", SUB: "SUB", STA: "STA", LDB: "LDB", LDX: "LDX",
	JMP: "JMP", JAM: "JAM", JAZ: "JAZ", JIM: "JIM", JIZ: "JIZ", JMS: "JMS",
	DSZ: "DSZ", ISZ: "ISZ", SHL: "SHL", SHR: "SHR", RAL: "RAL", RAR: "RAR",
	LDM: "LDM", ADM: "ADM", SBM: "SBM", STM: "STM", ORM: "ORM", ANM: "ANM",
	XNM: "XNM", LDN: "LDN", ADN: "ADN", SBN: "SBN", STN: "STN", JSN: "JSN",
	NOP: "NOP", CLA: "CLA", XCH: "XCH", DEX: "DEX", INX: "INX", CMA: "CMA",
	CMB: "CMB", IOR: "IOR", AND: "AND", NOR: "NOR", NAN: "NAN", XOR: "XOR",
	BRB: "BRB", INP: "INP", OUT: "OUT", HLT: "HLT",
}

func (i sap3instr) String() string {
	if int(i) < len(sap3Mnemonics) {
		return sap3Mnemonics[i]
	}
	return fmt.Sprintf("instr(%d)", int(i))
}

// disasmSAP3 renders a single 16-bit word as the SAP3 instruction it
// would decode to. Every word decodes to something, so the caller must
// decide whether a cell is code or data; this is only meant for the IR.
func disasmSAP3(w uint16) string {
	instr := decodeSAP3instr(w)
	switch instr {
	case LDA, ADD, SUB, STA, LDB, JMP, JAM, JAZ, JMS:
		return fmt.Sprintf("%s %03X", instr, w&0xFFF)
	case LDX, JIM, JIZ:
		return fmt.Sprintf("%s %X,%02X", instr, (w>>8)&0xF, w&0xFF)
	case DSZ, ISZ:
		return fmt.Sprintf("%s %X", instr, (w>>8)&0xF)
	case XCH, DEX, INX, INP, OUT, LDN, ADN, SBN, STN, JSN:
		return fmt.Sprintf("%s %X", instr, (w>>4)&0xF)
	}
	return instr.String()
}

// Active lists the names of the control signals that are set, in
// struct field order. Used by the debugger to show the CON word.
func (c conWord) Active() []string {
	v := reflect.ValueOf(c)
	t := v.Type()
	var out []string
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).Bool() {
			out = append(out, t.Field(i).Name)
		}
	}
	return out
}
