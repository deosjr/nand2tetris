; SAP3 Forth compiler / interpreter
;
; Memory layout:
;   0x000       : dictionary (grows up; oldest entry LINK = JMP OUTER trampoline)
;   0xB00       : kernel, inner and outer interpreter
;   0xC00       : return stack (grows up; RP lives in X7)
;   0xD00       : data stack   (grows up; SP lives in X8)
;   0xE00       : system variables
;
; Subroutine calling convention:
;   - Called with JMS, return with BRB.
;   - All subroutines MAY clobber A, B, X0..X6.
;   - X7 = return stack pointer; MUST be preserved by all subroutines.
;   - X8 = data stack pointer; MUST be preserved by all subroutines.
;   - X9 = inner interpreter instruction pointer
;
; ============================================================
; Dictionary, with the jump into outer interpreter as root link
; ============================================================
PLUS:
        JMP {OUTER}
        0x1
        0x2B00  ; +
PLUS_CFA:
        DEX 8   ; SP--
        LDN 8   ; A = top of stack
        DEX 8   ; SP--
        ADN 8   ; add
        STN 8   ; store
        INX 8   ; SP++
        BRB

MINUS:
        0x{PLUS}
        0x1
        0x2D00  ; -
MINUS_CFA:
        DEX 8   ; SP--
        DEX 8   ; SP--
        LDN 8   ; A = left operand
        INX 8   ; SP++
        SBN 8   ; A = A - X8
        DEX 8
        STN 8
        INX 8
        BRB

AND:
        0x{MINUS}
        0x3
        0x414E  ; AN
        0x4400  ; D
        DEX 8
        LDN 8
        STA {AND_SCRATCH}
        DEX 8
        LDN 8
        ANM
AND_SCRATCH:
        0x0
        STN 8
        INX 8
        BRB

OR:
        0x{AND}
        0x2
        0x4F52  ; OR
        DEX 8
        LDN 8
        STA {OR_SCRATCH}
        DEX 8
        LDN 8
        ORM
OR_SCRATCH:
        0x0
        STN 8
        INX 8
        BRB
        
XOR:
        0x{OR}
        0x3
        0x584F  ; XO
        0x5200  ; R
        DEX 8
        LDN 8
        STA {XOR_SCRATCH}
        DEX 8
        LDN 8
        XNM
XOR_SCRATCH:
        0x0
        STN 8
        INX 8
        BRB

INVERT:
        0x{XOR}
        0x6
        0x494E  ; IN
        0x5645  ; VE
        0x5254  ; RT
        DEX 8
        LDN 8
        CMA
        STN 8
        INX 8
        BRB

TIMES:
        0x{INVERT}
        0x1
        0x2A00  ; *
TIMES_CFA:
        DEX 8
        LDN 8   
        XCH 1   ; X1 = b
        DEX 8   ; X8 = a
        CLA     ; A = 0
        JIZ 1,{:TIMES_END}
TIMES_LOOP:
        ADN 8   ; A += a
        DSZ 1
        JMP {TIMES_LOOP}
TIMES_END:
        STN 8
        INX 8
        BRB

DIVMOD:
        0x{TIMES}
        0x4
        0x2F4D  ; /M
        0x4F44  ; OD
DIVMOD_CFA:
        CLA
        XCH 1   ; X1 = quot, starting at 0
        DEX 8
        LDN 8
        JAZ {DIV_ZERO}
        DEX 8
        LDN 8   ; A = n
        INX 8   ; X8 points at d
DIV_LOOP:
        JAM {DIV_END}
        SBN 8
        INX 1
        JMP {DIV_LOOP}
DIV_ZERO:
        JMP {I_ERROR}   ; may want another error later
DIV_END:
        DEX 1
        ADN 8   ; now A = rem
        DEX 8
        STN 8
        INX 8
        XCH 1
        STN 8
        INX 8
        BRB

EQUALS:
        0x{DIVMOD}
        0x1
        0x3D00  ; =
EQUALS_CFA:
        DEX 8   ; SP--
        DEX 8   ; SP--
        LDN 8   ; A = left operand
        INX 8   ; SP++
        SBN 8   ; A = A - X8
        DEX 8   ; SP--
        JAZ {EQUALS_FLIP}
        CLA
        CMA     ; CMA CMA is a no-op, which is why this works
EQUALS_FLIP:
        CMA     ; if coming from JAZ=0, CLA is implicit
        STN 8
        INX 8
        BRB

LT:
        0x{EQUALS}
        0x1
        0x3C00  ; <
LT_CFA:
        DEX 8   ; SP--
        DEX 8   ; SP--
        LDN 8   ; A = left operand
        INX 8   ; SP++
        SBN 8   ; A = A - X8
        DEX 8   ; SP--
        JAM {LT_TRUE}
        CLA
        JMP {LT_END}
LT_TRUE:
        CLA
        CMA
LT_END:
        STN 8
        INX 8
        BRB

FETCH:          ; ( addr -- x )
        0x{LT}
        0x1
        0x4000  ; @
FETCH_CFA:
        DEX 8
        LDN 8
        XCH 1
        LDN 1
        STN 8
        INX 8
        BRB

STORE:          ; ( x addr -- ) (RAM[addr] = x)
        0x{FETCH}
        0x1
        0x2100  ; !
STORE_CFA:
        DEX 8
        LDN 8
        XCH 1   ; X1 = addr
        DEX 8
        LDN 8   ; A = x
        STN 1
        BRB

TOR:            ; ( x -- ) (R: -- x )
        0x{STORE}
        0x2
        0x3E52  ; >R
TOR_CFA:
        DEX 8
        LDN 8
        STN 7
        INX 7
        BRB

FROMR:          ; ( -- x ) (R: x -- )
        0x{TOR}
        0x2
        0x523E  ; R>
FROMR_CFA:
        DEX 7
        LDN 7
        STN 8
        INX 8
        BRB

DUP:
        0x{FROMR}
        0x3
        0x4455  ; DU
        0x5000  ; P
DUP_CFA:
        DEX 8
        LDN 8
        INX 8
        STN 8
        INX 8
        BRB
DROP:
        0x{DUP}
        0x4
        0x4452  ; DR
        0x4F50  ; OP
DROP_CFA:
        DEX 8
        BRB

EXIT:
        0x{DROP}
        0x4
        0x4558  ; EX
        0x4954  ; IT
EXIT_CFA:
        DEX 7   ; RSP--
        LDN 7   ; A = saved IP
        XCH 9   ; X9 = saved IP (restore caller's thread pointer)
        BRB     ; return to NEXT loop

SWAP:
        0x{EXIT}
        0x4
        0x5357
        0x4150
SWAP_CFA:
        DEX 8
        LDN 8   ; A = b
        XCH 1   ; X1 = b
        DEX 8
        LDN 8   ; A = a
        XCH 1   ; X1 = a, A = b
        STN 8
        INX 8
        XCH 1   ; A = a
        STN 8
        INX 8
        BRB

OVER:
        0x{SWAP}
        0x4
        0x4F56
        0x4552
OVER_CFA:
        DEX 8
        DEX 8
        LDN 8
        INX 8
        INX 8
        STN 8
        INX 8
        BRB

LIT:
        0x{OVER}
        0x3
        0x4C49  ; LI
        0x5400  ; T
LIT_CFA:
        LDN 9
        INX 9
        STN 8
        INX 8
        BRB

BRANCH:
        0x{LIT}
        0x6
        0x4252  ; BR
        0x414E  ; AN
        0x4348  ; CH
BRANCH_CFA:
        LDN 9
        XCH 9
        BRB

BRANCH0:
        0x{BRANCH}
        0x7
        0x3042  ; 0B
        0x5241  ; RA
        0x4E43  ; NC
        0x4800  ; H
BRANCH0_CFA:
        DEX 8
        LDN 8
        JAZ {BRANCH_CFA}
        INX 9
        BRB

HERE:
        0x{BRANCH0}
        0x4
        0x4845  ; HE
        0x5245  ; RE
HERE_CFA:
        LDA {DP}
        STN 8
        INX 8
        BRB

COMMA:
        0x{HERE}
        0x1
        0x2C00  ; ,
COMMA_CFA:
        LDA {DP}        ; A = HERE
        XCH 1           ; *X1 = HERE
        DEX 8           ; SP--
        LDN 8           ; A = *SP
        STN 1           ; M[HERE] = *SP
        INX 1           ; *X1 = HERE + 1
        XCH 1           ; A = HERE + 1
        STA {DP}        ; DP++
        BRB

HEADER:
        0x{COMMA}
        0x6
        0x4845  ; HE
        0x4144  ; AD
        0x4552  ; ER
HEADER_CFA:
        JMS {WORD}
        LDA {WORDBUF}
        JAZ {I_ERROR}
        STN 8
        INX 8
        LDA {LATEST}
        STN 8
        INX 8
        LDA {DP}
        XCH 2           ; X2 = address of new LATEST
        JMS {COMMA_CFA} ; write LATEST as LINK
        JMS {COMMA_CFA} ; write LEN
        LDA {WORDBUF}   ; A = LEN
        ADM
        0x1
        SHR             ; A = ceil(length/2) = number of name words
        XCH 3           ; X3 = counter
        LDA {WB_INIT}
        XCH 6
H_INNER:
        INX 6 
        LDN 6
        STN 8
        INX 8
        JMS {COMMA_CFA}
        DSZ 3
        JMP {H_INNER}
        XCH 2
        STA {LATEST}      ; update LATEST
        BRB

COLON:
        0x{HEADER}
        0x1
        0x3A00  ; :
COLON_CFA:
        JMS {HEADER_CFA}
        LDM
        JMP {DOCOL}
        STN 8
        INX 8
        JMS {COMMA_CFA} ; write DOCOL after word header
HIDE:
        LDA {LATEST}
        XCH 1
        INX 1
        LDN 1
        ORM
        0x4000
        STN 1           ; smudge length field, setting bit 14=1
        LDM
        0x1
        STA {STATE}     ; set STATE=1
        BRB

SEMICOLON:
        0x{COLON}
        0x8001  ; LEN=1, IMMEDIATE flag set
        0x3B00  ; ;
SEMICOLON_CFA:
        LDM
        0x{EXIT_CFA}
        STN 8
        INX 8
        JMS {COMMA_CFA} ; write EXIT_CFA
REVEAL:
        LDA {LATEST}
        XCH 1
        INX 1
        LDN 1
        ANM
        0xBFFF
        STN 1           ; undo smudge of length field so we can find new word
        CLA
        STA {STATE}     ; set STATE=0
        BRB

IMMEDIATE:
        0x{SEMICOLON}
        0x9
        0x494D  ; IM
        0x4D45  ; ME
        0x4449  ; DI
        0x4154  ; AT
        0x4500  ; E
IMMEDIATE_CFA:
        LDA {LATEST}
        XCH 1
        INX 1
        LDN 1
        ORM
        0x8000
        STN 1
        BRB

TICK:
        0x{IMMEDIATE}
        0x1
        0x2700  ; '
TICK_CFA:
        JMS {WORD}
        JMS {FIND}
        LDA {CFAOUT}
        JAZ {I_ERROR}
        STN 8
        INX 8
        BRB

BTICK:
        0x{TICK}
        0x8003
        0x5B27  ; ['
        0x5D00  ; ]
BTICK_CFA:
        JMS {TICK_CFA}
        LDM
        0x{LIT_CFA}
        STN 8
        INX 8
        JMS {COMMA_CFA}
        JMS {COMMA_CFA}
        BRB

IF:
        0x{BTICK}
        0x8002
        0x4946  ; IF
IF_CFA:
        LDM
        0x{BRANCH0_CFA}
        STN 8
        INX 8
        JMS {COMMA_CFA}
        LDA {DP}        ; HERE
        STN 8
        INX 8
        CLA
        STN 8
        INX 8
        JMS {COMMA_CFA}
        BRB

THEN:
        0x{IF}
        0x8004
        0x5448  ; TH
        0x454E  ; EN
THEN_CFA:
        DEX 8
        LDN 8
        XCH 1
        LDA {DP}        ; HERE
        STN 1
        BRB

ABORT:                  ; note: does not undo hardware stack!
        0x{THEN}
        0x5
        0x4142  ; AB
        0x4F52  ; OR
        0x5400  ; T
ABORT_CFA:
        CLA
        STA {STATE}     ; STATE=0
        JMP {OUTER}     ; resets both stacks to base

EXECUTE:
        0x{ABORT}
        0x7
        0x4558  ; EX
        0x4543  ; EC
        0x5554  ; UT
        0x4500  ; E
EXECUTE_CFA:
        DEX 8
        LDN 8
        XCH 0           ; DOCOL expects CFA in X0
        LDN 8
        ORM
        0x6000          ; JMP instruction to CFA
        STA {EXECUTE_JMP}
EXECUTE_JMP:
        0x0

EMIT:
        0x{EXECUTE}
        0x4
        0x454D  ; EM
        0x4954  ; IT
EMIT_CFA:
        DEX 8
        LDN 8
        OUT 8
        BRB

DOT:
        0x{EMIT}
        0x1
        0x2E00  ; .
DOT_CFA:
        CLA
        XCH 2
        DEX 8
        LDN 8
        JAM {DOT_NEGATIVE}
DOT_POSITIVE:
        INX 8
DOT_FROM_NEG:
        LDM
        0xA     ; 10
        STN 8
        INX 8
        JMS {DIVMOD_CFA}
        INX 2
        DEX 8
        LDN 8
        JAZ {DOT_LOOP}
        JMP {DOT_POSITIVE}
DOT_NEGATIVE:
        CMA
        ADM
        0x1
        STN 8
        INX 8
        LDM
        0x2D    ; -
        STN 8
        INX 8
        JMS {EMIT_CFA}
        JMP {DOT_FROM_NEG}
DOT_LOOP:
        DEX 8
        LDN 8
        ADM
        0x30    ; + 48
        STN 8
        INX 8
        JMS {EMIT_CFA}
        DSZ 2
        JMP {DOT_LOOP}
DOT_END:
        LDM
        0x20    ; space
        STN 8
        INX 8
        JMS {EMIT_CFA}
        BRB

KEY:
        0x{DOT}
        0x3
        0x4B45  ; KE
        0x5900  ; Y
KEY_CFA:
        INP 1
        STN 8
        INX 8
        BRB

; ============================
; Outer loop routines as words
; ============================

WORD_ENTRY:
        0x{KEY}
        0x4
        0x574F  ; WO
        0x5244  ; RD
WORD_CFA:
        JMS {WORD}
        LDA {WB_INIT}
        STN 8
        INX 8
        BRB

FIND_ENTRY:
        0x{WORD_ENTRY}
        0x4
        0x4649  ; FI
        0x4E44  ; ND
FIND_CFA:
        DEX 8
        LDN 8
        XCH 4
        LDA {LATEST}
        JMS {F_LOOP}
        LDA {CFAOUT}
        STN 8
        INX 8
        LDA {IMMOUT}
        STN 8
        INX 8
        BRB

NUMBER_ENTRY:
        0x{FIND_ENTRY}
        0x6
        0x4E55  ; NU
        0x4D42  ; MB
        0x4552  ; ER
NUMBER_CFA:
        DEX 8
        LDN 8
        XCH 0
        JMS {N_ENTRY}
        LDA {NUMVAL}
        STN 8
        INX 8
        LDA {NUMOK}
        STN 8
        INX 8
        BRB

BYE:
        0x{NUMBER_ENTRY}
        0x3
        0x4259  ; BY
        0x4500  ; E
        JMP {I_DONE}

ERROR:
        0x{BYE}
        0x5
        0x4552  ; ER
        0x524F  ; RO
        0x5200  ; R
        JMP {I_ERROR}

; ============================
; Hand-crafted vars available as words
; ============================

STATEVAR:
        0x{ERROR}
        0x5
        0x5354  ; ST
        0x4154  ; AT
        0x4500  ; E
        JMP {DOVAR}
        0x0
STATE:                          ; STATE=0 means we execute, 1 we compile
        0x0
        
LATESTVAR:
        0x{STATEVAR}
        0x6
        0x4C41  ; LA
        0x5445  ; TE
        0x5354  ; ST
        JMP {DOVAR}
        0x0
LATEST:
        0x{DOUBLE}              ; last valid entry in dictionary

DPVAR:
        0x{LATESTVAR}
        0x2
        0x4450  ; DP
        JMP {DOVAR}
        0x0
DP:
        0x{DICT_END}            ; first free cell after dictionary

TQUITVAR:
        0x{DPVAR}
        0x5
        0x2751  ; 'Q
        0x5549  ; UI
        0x5400  ; T
        JMP {DOVAR}
        0x0
TQUIT:
        0x0

; ===========================
; Hand-crafted compiled words
; ===========================

; : FIVE 5 ;
FIVE:
        0x{TQUITVAR}
        0x4
        0x4649  ; FI
        0x5645  ; VE
FIVE_CFA:
        JMP {DOCOL}
        0x{LIT_CFA}
        0x5
        0x{EXIT_CFA}

SKIP:
        0x{FIVE}
        0x4
        0x534B  ; SK
        0x4950  ; IP
SKIP_CFA:
        JMP {DOCOL}
        0x{BRANCH_CFA}
        0x{SKIP_L}      ; <- new IP
        0x{LIT_CFA}     ; \
        0xA             ;  > never executed
        0x{EXIT_CFA}    ; /
SKIP_L:
        0x{LIT_CFA}
        0x14
        0x{EXIT_CFA}

TEN:
        0x{SKIP}
        0x4
        0x5445  ; TE
        0x4E3F  ; N?
TEN_CFA:
        JMP {DOCOL}
        0x{BRANCH0_CFA}
        0x{TWENTY}
        0x{LIT_CFA}
        0xA
        0x{EXIT_CFA}
TWENTY:
        0x{LIT_CFA}
        0x14
        0x{EXIT_CFA}

; : DOUBLE DUP + ;
DOUBLE:
        0x{TEN}
        0x6
        0x444F  ; DO
        0x5542  ; UB
        0x4C45  ; LE
DOUBLE_CFA:
        JMP {DOCOL}
        0x{DUP_CFA}
        0x{PLUS_CFA}
        0x{EXIT_CFA}

DICT_END:
        ; first free cell after dictionary

ORG B00 ; main kernel on page B

; ============================================================
; DOCOL — entered via JMP {DOCOL} in a colon word's CFA slot.
; X0 = CFA address (JMP {DOCOL} lives here; body = X0+1).
; X9 = caller's IP (will be saved on return stack).
; ============================================================
DOCOL:
        XCH 9                   ; A = caller's IP, X9 = old A (garbage)
        STN 7                   ; *RSP = caller's IP
        INX 7                   ; RSP++
        INX 0                   ; X0 = body start (CFA_addr + 1)
        XCH 0                   ; A = body start, X0 = caller's IP
        XCH 9                   ; X9 = body start, A = garbage
        BRB                     ; return to NEXT

DOVAR:
        INX 0
        LDN 0                   ; A = spare cell value
        INX 0
        XCH 0                   ; A = value addr, X0 = spare cell value
        STN 8
        INX 8                   ; push value addr
        XCH 0
        JAZ {DOVAR_END}         ; end if spare cell value = 0
        XCH 9
        STN 7
        INX 7
DOVAR_END:
        BRB

; ============================================================
; NEXT — the inner interpreter dispatch loop.
; Fetches the next CFA from *IP, advances IP, calls the CFA.
; Primitives end with BRB; colon words go through DOCOL/EXIT.
; ============================================================
NEXT:
        LDN 9                   ; A = *IP = next CFA address
        INX 9                   ; IP++
        XCH 0                   ; X0 = CFA
        JSN 0                   ; execute CFA; word returns via BRB
        JMP {NEXT}              ; loop

; Sentinel thread: the outer loop sets IP here before EXECUTE.
; When EXIT pops back to this IP, NEXT fetches EXEC_EXIT and
; jumps to it, returning control to the outer interpret loop.
EXEC_THREAD_PTR:
        0x{EXEC_THREAD}         ; value = address of EXEC_THREAD (loaded by LDX)
EXEC_THREAD:
        0x{EXEC_EXIT}           ; sentinel CFA: one-element thread
EXEC_EXIT:
        JMP {I_LOOP}            ; return to outer loop

; ============================================================
; Outer interpreter loop
; NOTE: WB_INIT and EIGHT need to fit on same page!
; ============================================================
OUTER:
        LDX 7,{:RSP_INIT}       ; X7 = return stack base (RSP)
        LDX 8,{:SP_INIT}        ; X8 = data stack base (DSP)
        LDA {TQUIT}
        JAZ {I_LOOP}
        XCH 0
        JMP {I_EXECUTE}         ; 'QUIT loads an interpreter word

I_LOOP:
        JMS {WORD}              ; tokenise next word into WORDBUF
        LDA {WORDBUF}           ; load length
        JAZ {I_DONE}            ; length=0 → EOF, clean exit

        JMS {FIND}
        LDA {CFAOUT}
        JAZ {I_TRY_NUMBER}      ; miss → try interpreting as a number
        XCH 0                   ; X0 = CFA

        LDA {STATE}
        JAZ {I_EXECUTE}         ; STATE=0 means always execute
        LDA {IMMOUT}
        JAZ {I_COMPILE}         ; STATE=1 and word not immediate: compile

I_EXECUTE:                      ; expects CFA in X0
        LDX 9,{:EXEC_THREAD_PTR} ; X9 = address of EXEC_THREAD (sentinel IP)
        JSN 0                   ; execute CFA; returns to JMP {NEXT}
        JMP {NEXT}              ; dispatch via NEXT loop

I_COMPILE:                      ; expects CFA in X0
        XCH 0
        STN 8
        INX 8
        JMS {COMMA_CFA}
        JMP {I_LOOP}

I_TRY_NUMBER:
        JMS {NUMBER}
        LDA {NUMOK}
        JAZ {I_ERROR}           ; neither word nor number
        LDA {NUMVAL}
        STN 8                   ; *SP = value
        INX 8                   ; SP++
        LDA {STATE}
        JAZ {I_LOOP}
        LDM                     ; if STATE=1, comma LIT <num> instead
        0x{LIT_CFA}
        STN 8
        INX 8
        JMS {COMMA_CFA}
        JMS {COMMA_CFA}
        JMP {I_LOOP}

I_DONE:
        LDA {ERRORS}
        STA {ERRFLAG}           ; ERRFLAG = 0 (success), otherwise number of errors
        HLT

I_ERROR:
        LDA {ERRORS}
        ADM
        0x1
        STA {ERRORS}
        LDA {WORDEND}
        JAZ {ABORT_CFA}
        ADM                     ; delimiter had 0x21 subtracted
        0x17                    ; 0x21 - 0xA (newline)
        JAZ {ABORT_CFA}
I_SKIPLINE:
        INP 1
        JAZ {ABORT_CFA}
        SBM
        0xA
        JAZ {ABORT_CFA}
        JMP {I_SKIPLINE}

; ============================================================
; WORD — reads INP 1, writes WORDBUF
; Preserved: X8 (SP).  Clobbers: X0..X7, A.
; Output: WORDBUF[0] = byte-length (0 = EOF), WORDBUF[1..] = packed name.
; ============================================================

WORD:
        CLA
        XCH 0                   ; X0 = byte length counter
        CLA
        XCH 1                   ; X1 = high/low mode (0=high, -1=low)
        LDX 2,{:WB_INIT}        ; X2 = write cursor (name words)
        LDX 3,{:WB_INIT}        ; X3 = points at WORDBUF[0] (length slot)

W_LEAD:
        INP 1
        JAZ {W_END}             ; input 0 = EOF
        SBM
        0x21
        JAM {W_LEAD}            ; c < 0x21 → skip leading whitespace
        ADM
        0x21                    ; restore A

W_START:
        JAZ {W_END}             ; c == 0 (EOF after leading skip) → done
        SBM
        0x21
        JAM {W_END}             ; c < 0x21 → delimiter ends token (consumed)
        ADM
        0x21                    ; restore A
        INX 0                   ; length++
        JIZ 1,{:W_PREPHIGH}     ; X1==0 → this char goes in high byte

; W_PREPLOW — char goes in low byte; OR into W_TEMP cell
        ORM
W_TEMP:
        0x0                     ; inline immediate cell; STA {W_TEMP} writes high byte here
        DEX 1                   ; X1 = -1 (next char will be high)
        JMP {W_STORE}

W_PREPHIGH:
        LDX 4,{:EIGHT}          ; shift-counter = 8
W_SHIFT:
        SHL
        DSZ 4
        JMP {W_SHIFT}           ; A = char << 8
        STA {W_TEMP}            ; save high-byte-shifted value for OR below
        INX 2                   ; advance word cursor
        INX 1                   ; X1 = 1 (parity: next is low byte, but fall through flips)

W_STORE:
        STN 2                   ; *X2 = A (packed word)
        INP 1                   ; read next char
        JMP {W_START}

W_END:
        STA {WORDEND}           ; store delimiter in WORDEND
        XCH 0                   ; A = length
        STN 3                   ; WORDBUF[0] = length
        BRB

; ============================================================
; FIND — looks up WORDBUF in the dictionary starting from LATEST
; Preserved: X8 (SP).  Clobbers: X3..X6, A.
; Output: CFAOUT = CFA address (0 on miss), IMMOUT = non-zero if IMMEDIATE.
; ============================================================

FIND:
        LDX 4,{:WB_INIT}        ; X4 = WORDBUF address (needle length at *X4)
        LDA {LATEST}            ; A = address of newest entry in dict

F_LOOP:
        STM
F_SCRATCH:
        0x0                     ; scratch cell: current entry address
        LDX 5,{:F_SCRATCH}      ; only way to copy a value is through storing in memory!
        INX 5                   ; X5 → length/flags word

        LDN 5
        ANM
        0x7FFF                  ; mask off IMMEDIATE bit
        SBN 4                   ; compare entry length vs needle length
        JAZ {F_MATCH}

F_FOLLOW:
        LDX 5,{:F_SCRATCH}
        JIZ 5,{:F_FAIL}         ; entry address was 0 → end of chain, not found
        LDN 5                   ; follow LINK field
        JMP {F_LOOP}

F_MATCH:
        XCH 4
        STM
FM_SCRATCH:
        0x0
        XCH 4
        LDX 6,{:FM_SCRATCH}
        LDN 6                   ; A = needle length
        ADM
        0x1
        SHR                     ; A = ceil(length/2) = number of name words to compare
        XCH 3                   ; X3 = comparison counter

F_INNER:
        INX 5                   ; X5 → next name word in dict entry
        INX 6                   ; X6 → next name word in WORDBUF
        LDN 5
        SBN 6
        JAZ {F_CONTINUE}
        JMP {F_FOLLOW}          ; mismatch → this entry fails, keep searching

F_CONTINUE:
        DSZ 3
        JMP {F_INNER}

; F_SUCCESS (fall-through from F_CONTINUE)
        INX 5                   ; X5 → CFA
        XCH 5
        STA {CFAOUT}            ; write CFA
        LDX 5,{:F_SCRATCH}
        INX 5                   ; X5 → length/flags word
        LDN 5
        ANM
        0x8000                  ; extract IMMEDIATE flag
        STA {IMMOUT}
        BRB

F_FAIL:
        CLA
        STA {CFAOUT}
        CLA
        STA {IMMOUT}
        BRB

; ============================================================
; NUMBER — parse WORDBUF as an unsigned decimal integer
; Preserved: X8 (SP).  Clobbers: X0..X4, A.
; Output: NUMVAL = parsed value (0 on failure), NUMOK = non-zero on success.
; ============================================================

NUMBER:
        LDX 0,{:WB_INIT}        ; X0 = WORDBUF pointer
N_ENTRY:
        CLA
        XCH 1                   ; X1 = high/low read mode (0=high, -1=low)
        CLA
        XCH 2                   ; X2 = accumulator
        LDN 0
        XCH 3                   ; X3 = remaining byte count (= WORDBUF[0])

N_LOOP:
        JIZ 3,{:N_SUCCESS}      ; processed all bytes → done
        DEX 3
        JIZ 1,{:N_READHIGH}     ; X1==0 → read high byte of next word

; N_READLOW
        DEX 1                   ; X1 = -1 (next will be high)
        LDN 0
        ANM
        0xFF                    ; isolate low byte

N_LOW:
        SBM
        0x30                    ; subtract '0'
        JAM {N_FAIL}            ; A < 0 → not a digit
        SBM
        0xA
        JAM {N_DIGITFOUND}      ; A < 10 → valid digit
        JMP {N_FAIL}            ; A >= 10 → not a digit

N_DIGITFOUND:
        ADM
        0xA                     ; undo second subtraction: digit = A (0-9)
        XCH 2                   ; swap: new digit in X2, old accumulator in A
        STM
N_TEMP:
        0x0                     ; scratch: save old accumulator
        SHL
        SHL
        SHL                     ; A = old_acc << 3  (= old_acc * 8)
        ADD {N_TEMP}
        ADD {N_TEMP}            ; A = old_acc*8 + old_acc + old_acc = old_acc*10
        XCH 2                   ; A = new digit, X2 = old_acc*10
        STA {N_TEMP}            ; save digit
        XCH 2                   ; A = old_acc*10
        ADD {N_TEMP}            ; A = old_acc*10 + digit
        XCH 2                   ; X2 = new accumulator
        JMP {N_LOOP}

N_READHIGH:
        INX 1                   ; X1 = 1 (parity flip back, next read is low)
        LDX 4,{:EIGHT}
        INX 0                   ; advance word pointer
        LDN 0
N_SHIFT:
        SHR
        DSZ 4
        JMP {N_SHIFT}           ; A = *X0 >> 8 (high byte)
        JMP {N_LOW}

N_SUCCESS:
        XCH 2
        STA {NUMVAL}
        XCH 0
        STA {NUMOK}             ; NUMOK = X0 (non-zero if any bytes processed)
        BRB

N_FAIL:
        CLA
        STA {NUMVAL}
        STA {NUMOK}
        BRB

; ============================================================
; Shared read-only constants (used by WORD, FIND, and NUMBER)
; ============================================================

RSP_INIT:
        0xC00                   ; return stack base (X7 = RSP)
SP_INIT:
        0xD00                   ; data stack base (X8 = DSP)

WB_INIT:
        0x{WORDBUF}             ; WORDBUF base address

EIGHT:
        0x8                     ; shift count (used in WORD and NUMBER)

ORG E00 ; sysvars, ending with room for wordbuf

ERRORS:                         ; counts the number of errors encountered
        0x0

CFAOUT:                         ; FIND output: CFA of found word, or 0 on miss
        0x0
IMMOUT:                         ; FIND output: non-zero if word is IMMEDIATE
        0x0
NUMVAL:                         ; NUMBER output: parsed value
        0x0
NUMOK:                          ; NUMBER output: non-zero on success
        0x0
ERRFLAG:                        ; interpreter output: 0 - ok, 1 = unknown token
        0x0
WORDEND:                        ; delimiter we ended last WORD on
        0x0
WORDBUF:                        ; WORD output / FIND needle / NUMBER input