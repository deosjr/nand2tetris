# A Connection Machine, exercise by exercise

A simulated CM-1 (W. Daniel Hillis, *The Connection Machine*, 1985), built
the way the Forth in `../sap` was: a table of exercises, each with a goal,
an explanation and a check, and a test run that always says what to build
next.

    cd cm && go test -run TestExercises -v

It checks every exercise you have started. The first one that fails, or
failing that the first one you have not started, is where you are: it is
printed in full and named again on the last lines of the output. Nothing
further on is offered as next while something you started fails.

## How to work

1. Read the exercise the test prints.
2. Build it in a file of your own in this folder: `cell.go`, `machine.go`,
   whatever you like. The exercises do not care how your code is
   organised, only that it can be found.
3. Tell the exercises where it is, by filling in an entry of `Built`
   (see `built.go`) in an `init` function:

       func init() {
           Built.ALU = alu
           Built.NewCell = func() any { return new(cell) }
       }

4. Run the test again. The exercise is now checked. If it passes, the
   next one is printed. If it fails, the last lines say `FIX FIRST` with
   what was found, and the exercise is printed once more.

An exercise counts as started once its entry is there and, where the
entry is a value of your own type, once that type has the methods the
exercise asks for. So a cell with only `Flag` and `SetFlag` passes the
flags exercise and leaves the memory exercise as next. The folder
compiles with nothing built.

A check that runs for more than a minute is reported as a failure:
something it called probably loops forever.

For a written hint, where there is one:

    CM_HINT=1 go test -run TestExercises -v

To read an exercise again after it is done, by the name it has in the
test output (`set1/ADD8`):

    CM_SHOW=ADD8 go test -run TestExercises -v

For more than that, ask.

## What is here

| File | What it is |
|---|---|
| `given.go` | What is given: `bit`, `Nano`, the flag numbers, `Field`, the `Machine` interface, the grid layout |
| `built.go` | `Built`: where you register what you have built |
| `exercises.go`, `exercises_router.go` | The exercises: text, and when each counts as started |
| `checks.go`, `checks_router.go` | The checks. `checks.go` contains a plain model of a cell, which gives away the rules of sets 1, 2 and 4 but not how to build them |
| `exercises_test.go` | The test that walks the table |
| `OUTLINE.md` | The whole plan, twelve sets, and what is known about each |

Everything else in this folder is yours.

## Which sets are where

| Set | Where | Command |
|---|---|---|
| 1. One cell | here | `go test -run TestExercises -v` |
| 2. The array | here | same |
| 3. From bits to numbers | here | same |
| 4. Neighbours | here | same |
| 5. The SAP3 meets the machine | `../sap` | `cd ../sap && go test -run TestCM -v` |
| 6. Forth as the sequencer | `../sap` | same |
| 7. The router | here | `go test -run TestExercises -v` |
| 8. Pointers | `../sap` | `cd ../sap && go test -run TestCM -v` |
| 9. The front end's side of the wire | `../sap` | same |
| 10. A crude Lisp machine | `../sap` | same |
| 11. Parallel values | `../sap` | same |
| 12. J as a shorthand | `../sap` | same |

Sets 1 to 4 are Go only and are a project in themselves, ending with the
Game of Life.

Set 7 needs only set 2, so it can be done at any point after that. The
test offers it once set 4 is done; to be shown its next exercise sooner:

    CM_SET=7 go test -run TestExercises -v

Sets 5 and 6 turn the SAP3 into the machine's sequencer. You write a
device in Go and the rest in Forth: `../sap/forth/cm.fs`, and two programs
in `../sap/forth/life.fs` and `../sap/forth/collatz.fs`. What to register
is described in `../sap/cm_given.go`.

Set 8 puts the router of set 7 behind that device and uses it from Forth
(`../sap/forth/route.fs`, `../sap/forth/path.fs`). Set 9 replaces you at
the Forth prompt with a queue of macro-instructions
(`../sap/forth/seq.fs`). They need sets 6 and 7.

Set 10 is a Lisp written in Forth on a second SAP3 with a pair memory
(`../sap/forth/lisp.fs`). It needs nothing from the Connection Machine
and can be done at any time. Set 11 joins that machine to the sequencer
(`../sap/forth/cmlisp.fs`) and is otherwise Scheme
(`../sap/lisp/pvar.scm`, `../sap/lisp/path.scm`). Set 12 is a small J in
that Scheme (`../sap/lisp/j.scm`).

The Lisp sets are slow to check: a complete solution of everything in
`../sap` takes about four minutes. To run one set, name it:

    cd ../sap && go test -run 'TestCM/set10' -v

## The answer key

A solution to every set exists on the branch `cm1-reference`, under
`cm/reference`. It spoils the exercises.

## A note on gates

`gate.go` one folder up is `package main` and cannot be imported from
here. Copy the gates you want. `bit` here is the same `type bit bool`.
