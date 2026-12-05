# nand2tetris in golang

A golang simulator for the Hack machine described in The Elements of Computing Systems, by Noam Nisan and Shimon Schocken.

## Subfolders

### LISP

A hardware hack on the Hack machine to support lisp instructions at the hardware level. Described in more detail in https://deosjr.github.io/nand2lisp.html

### SAP

From the book Digital Computer Electronics by Albert Paul Malvino, a different set of architectures simulated in a similar way.
This is also the basis for Ben Eater's breadboard computer in his youtube series.

The SAP3 Forth kernel lives in `sap/asm/interpreter.asm`. An HTMX step-through debugger for it runs on localhost:

    cd sap && go run . -web localhost:8093 -input "3 5 + DOUBLE"

It steps by clock tick, instruction, or Forth word, shows the control word, registers, hardware stack, listing with breakpoints, a memory page map, the Forth stacks and dictionary, and can step backwards by replaying from reset.

The Forth is built one word at a time through the exercises in `sap/exercises.go`. `go test -run TestExercises -v` in `sap` prints the next exercise and checks the ones you have done; the debugger's exercise panel shows the same brief with a picture, loads the test input, and checks your implementation after you press reassemble. Exercises 22 to 33 go beyond the first compiler: hidden definitions, output with `EMIT` and `.`, `IF`/`THEN` in assembly, then `[']` and a prelude so that `ELSE`, `BEGIN` and `UNTIL` are written in Forth, and error recovery. The prelude is `sap/forth/prelude.fs`: Forth source that the tests and the debugger put on the token tape ahead of every input (`-prelude` picks another file; whole-line `\` comments are dropped by the loader). Exercises 34 to 43 grow the language in the prelude: `AGAIN`, `WHILE`/`REPEAT`, `CONSTANT` and `VARIABLE` built on `CREATE`, then one assembly primitive `KEY`, and on top of it bracket comments, `TYPE`, `S"`, `."` and `ABORT"`. Exercises 44 to 71 lead to a Forth that compiles its own kernel: words as data (`EXECUTE`, `'`, `[COMPILE]`, kernel variables as words), defining words (`CREATE` `DOES>`, `DEFER`), the outer loop's routines as words and `POSTPONE` on top of them, the outer loop rewritten in Forth (`INTERPRET`, `QUIT`), an assembler written in Forth with `CODE` words, and finally a target image, target headers and two-pass labels. The last two exercises need `sap/forth/kernel.fs` (`-kernel` picks another file): the kernel written for that assembler. The machine reads it twice and writes the image out through the output port as address/value records; the image has to equal the assembled kernel, and then, booted in a fresh machine, compile itself again. `TestExercisesUnderQuit` reruns the earlier exercises with the Forth interpreter in charge. The test cases do not recompile the prelude each time: they start from the memory image a clean prelude leaves behind. In the debugger, `p` runs past the prelude. An input may span lines; in the debugger's input box and the `-input` flag a newline is written as `\n`.

For reading the kernel on paper, `cd sap && go run . -print listing.html` writes an annotated listing (addresses, hex words, decoded data cells, cross-references, an index and an instruction reference) laid out for A4 with a wide margin for notes. Open it in a browser and print.
