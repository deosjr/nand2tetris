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
