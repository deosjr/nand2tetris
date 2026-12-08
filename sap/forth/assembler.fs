\ From here on out we are writing an assembler
\ then cross-compiling against a target machine

\ T is the target machine we compile for
\ output does not fit in memory so we stream it out as (addr value)
VARIABLE TDP
: THERE TDP @ ;
: TORG TDP ! ;
: T, TDP @ DUP EMIT 1 + TDP ! EMIT ;
: T! EMIT EMIT ;

\ COMMA either assembles into HOST or TARGET
DEFER COMMA ' , IS COMMA
: HOST   [']  , [ ' COMMA >BODY ] LITERAL ! ;
: TARGET ['] T, [ ' COMMA >BODY ] LITERAL ! ;

\ memory reference instructions
\ assembler in Forth. x y * loops y times, so we swap the 4096
\ each MRI word adds an opcode (op << 12, or op * 4096 ) + value
: MRI 4096 SWAP * CREATE , DOES> @ + COMMA ;

 0 MRI LDA,
 1 MRI ADD,
 2 MRI SUB,
 3 MRI STA,
 4 MRI LDB,
 6 MRI JMP,
 7 MRI JAM,
 8 MRI JAZ,
11 MRI JMS,

\ assembly instructions without an operand
\ 61440 = 0xF000, 57344 = 0xE000
: OP0 256 SWAP * + CREATE , DOES> @ COMMA ;

\ operate group
61440  0 OP0 NOP,
61440  1 OP0 CLA,
61440  5 OP0 CMA,
61440  6 OP0 CMB,
61440  7 OP0 IOR,
61440  8 OP0 AND,
61440  9 OP0 NOR,
61440 10 OP0 NAN,
61440 11 OP0 XOR,
61440 12 OP0 BRB,
61440 15 OP0 HLT,

\ mixed group
57344  0 OP0 SHL,
57344  1 OP0 SHR,
57344  2 OP0 RAL,
57344  3 OP0 RAR,
57344  4 OP0 LDM,
57344  5 OP0 ADM,
57344  6 OP0 SBM,
57344  7 OP0 STM,
57344  8 OP0 ORM,
57344  9 OP0 ANM,
57344 10 OP0 XNM,

\ instructions with register argument
: RAI 256 SWAP * + CREATE , DOES> @ SWAP 16 * + COMMA ;

61440  2 RAI XCH,
61440  3 RAI DEX,
61440  4 RAI INX,
61440 13 RAI INP,
61440 14 RAI OUT,

57344 11 RAI LDN,
57344 12 RAI ADN,
57344 13 RAI SBN,
57344 14 RAI STN,
57344 15 RAI JSN,

: OPX 4096 SWAP * CREATE , DOES> @ SWAP 256 SWAP * + COMMA ;
12 OPX DSZ,
13 OPX ISZ,

: IRA 4096 SWAP * CREATE , DOES> @ SWAP 255 AND + SWAP 256 SWAP * + COMMA ;
 5 IRA LDX,
 9 IRA JIM,
10 IRA JIZ,

: CODE HEADER ; ( todo: END-CODE ends assembly, not needed right now )

VARIABLE LINK
VARIABLE LEN
: THEADER WORD        ( waddr )
  DUP @ DUP DUP LEN ! ( waddr len len )
  LINK @
  THERE LINK !
  T, T,               ( waddr len )
  2 /MOD +            ( waddr #name-cells )
  BEGIN
    DUP
  WHILE 
    SWAP 1 +          ( n waddr+1 )
    DUP @ T,
    SWAP 1 -          ( waddr n-1 )
  REPEAT DROP DROP ;

: TIMMEDIATE
  LEN @ 32768 OR  ( set bit 15 on last len )
  LINK @ 1 + T! ; ( store value back into last len addr )