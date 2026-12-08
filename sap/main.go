package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
)

var debug = true

func main() {
	web := flag.String("web", "", "serve the HTMX debugger on this address, e.g. localhost:8080")
	asmPath := flag.String("asm", "asm/interpreter.asm", "Forth kernel source for the debugger")
	input := flag.String("input", "3 5 + DOUBLE", "Forth token input, read before any files named after the flags; with -web it goes to the debugger, without it is run directly")
	printPath := flag.String("print", "", "write a printable HTML listing of the kernel to this file and exit")
	flag.StringVar(&forthPreludePath, "prelude", forthPreludePath, "Forth source the machine reads before the input; a missing file means none")
	flag.StringVar(&forthAssemblerPath, "assembler", forthAssemblerPath, "Forth source read straight after the prelude for the exercises, the debugger and -assemble, but not for a plain run; a missing file means none")
	flag.StringVar(&forthKernelPath, "kernel", forthKernelPath, "the kernel written in Forth, for the self-compilation exercises; a missing file means none")
	runPath := flag.String("run", "", "run this Forth source file on the machine, after the prelude, and show the output and the stack; more files may follow the flags")
	assemblePath := flag.String("assemble", "", "feed this Forth source file through the machine twice, as TARGET PASS1 file PASS2 file HOST, and show the image it writes; more files may follow the flags")
	flag.Parse()

	// Anything after the flags is a list of Forth source files. They are
	// read in order, after the -input text if that was given.
	inputGiven := false
	flag.Visit(func(f *flag.Flag) { inputGiven = inputGiven || f.Name == "input" })
	files := flag.Args()
	twoPass := *assemblePath != ""
	switch {
	case *runPath != "" && twoPass:
		log.Fatal("-run and -assemble do not go together: name the other files after the flags")
	case twoPass:
		files = append([]string{*assemblePath}, files...)
	case *runPath != "":
		files = append([]string{*runPath}, files...)
	}
	debugInput := parseInput(*input)
	if (inputGiven || len(files) > 0) && *printPath == "" {
		src, err := gatherSource(parseInput(*input), inputGiven, files)
		if err != nil {
			log.Fatal(err)
		}
		if *web != "" {
			if len(files) > 0 {
				debugInput = strings.TrimRight(src.Text, "\n")
			}
		} else {
			runProgress = os.Stderr
			if err := runForthSource(os.Stdout, *asmPath, src, twoPass); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}

	if *printPath != "" {
		scenario, err := newForthScenario(*asmPath, "")
		if err != nil {
			log.Fatal(err)
		}
		f, err := os.Create(*printPath)
		if err != nil {
			log.Fatal(err)
		}
		if err := writePrintout(f, scenario); err != nil {
			log.Fatal(err)
		}
		if err := f.Close(); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("wrote %s: open it in a browser and print (A4 portrait, no scaling)\n", *printPath)
		return
	}

	if *web != "" {
		scenario, err := newForthScenario(*asmPath, debugInput)
		if err != nil {
			log.Fatal(err)
		}
		log.Fatal(serveDebugger(newDebugger(scenario), *web))
	}

	computer := NewSAP3()
	computer.LoadProgram(bootloader)

	// Multiplication of 35 and 15 should yield 525
	s := []string{"LDX 1,7", "CLA", "ADD 8", "DSZ 1", "JMP 2", "OUT 8", "HLT", "0x23", "0xF"}
	program, err := assembleSAP3FromStrings(s)
	if err != nil {
		panic(err)
	}

	tapeReader := &TapeReader{tape: program[:]}
	computer.RegisterInputDevice(tapeReader, 0)

	var debugger Debugger
	if debug {
		debugger = &standardDebugger{}
	}
	run(computer, debugger)

	fmt.Println(computer.P[8].Out())
}

func run(computer Computer, debugger Debugger) {
	//computer.SendReset(true)
	//computer.ClockTick()
	//computer.SendReset(false)
	fmt.Println("booting...")

	ticks := 0

	if debugger != nil {
		debugger.BeforeLoop()
	}
	for {
		if debugger != nil {
			debugger.BeforeTick(computer)
		}
		computer.ClockTick()
		ticks++
		if debugger != nil {
			debugger.AfterTick(computer)
		}
		if computer.Halted() {
			break
		}
	}
	fmt.Println("\nticks:", ticks)
}

type Debugger interface {
	BeforeLoop()
	BeforeTick(Computer)
	AfterTick(Computer)
}

type standardDebugger struct {
	i  int
	sp uint16
}

func (*standardDebugger) BeforeLoop() {
}

func (sd *standardDebugger) BeforeTick(c Computer) {
	sd.i++
	//fmt.Println("T:", c.(*SAP2).Ring.T())
}

func (sd *standardDebugger) AfterTick(c Computer) {
	//fmt.Println("IR:", c.IR.Out())
	//fmt.Println("PC:", c.PC.Out())
	//fmt.Println("MAR:", c.MAR.Out())
	//fmt.Println("A:", c.A.Out())
	//fmt.Println("X:", c.(*SAP3).X.Out())
}
