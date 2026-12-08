\ IF and THEN are implemented in assembly
\ but this is what they would look like in Forth
\ : IF    ['] 0BRANCH , HERE 0 , ; IMMEDIATE
\ : THEN  HERE SWAP ! ; IMMEDIATE

\ ELSE is the first word we compile instead of hand-craft
: ELSE ['] BRANCH , HERE 0 , SWAP HERE SWAP ! ; IMMEDIATE

: BEGIN HERE ; IMMEDIATE
: UNTIL ['] 0BRANCH , , ; IMMEDIATE
: AGAIN ['] BRANCH , , ; IMMEDIATE

: WHILE ['] 0BRANCH , HERE SWAP 0 , ; IMMEDIATE
: REPEAT ['] BRANCH , , HERE SWAP ! ; IMMEDIATE

\ ELSE is in there as just any colon word, so we can lookup JMP {DOCOL}
\ we can improve that once we have more words defined
\ : CONSTANT HEADER ['] ELSE @ , ['] LIT , , ['] EXIT , ;
\ : VARIABLE HERE 0 , CONSTANT ; 

\ using the fact that = returns either 0 or -1, and we want 0 for both
: ( BEGIN KEY DUP 0 = SWAP 41 = + UNTIL ; IMMEDIATE

\ assumes strings are a series of memory cells with one ASCII char each
: TYPE ( addr n -- )
  BEGIN
  DUP  ( addr n n )
  WHILE
  SWAP ( n addr )
  DUP  ( n addr addr )
  @    ( n addr v )
  EMIT ( n addr )
  1 +  ( n addr+1 )
  SWAP ( addr+1 n )
  1 -  ( addr+1 n-1 )
  REPEAT DROP DROP ;

: SWORKER ( string literals )
  ['] BRANCH ,       ( compile branch )
  HERE 0 , HERE SWAP ( start hole )
  BEGIN KEY DUP DUP  ( two checks on key )
  0 = SWAP           ( check for zero eof )
  34 = +             ( check for closing quote )
  0 =                ( reverse the truthiness )
  WHILE ,            ( write another char )
  REPEAT DROP        ( clean remaining char )
  HERE SWAP !        ( fill branch hole )
  DUP HERE SWAP -    ( length = here - start )
  SWAP               ( length start )
  ['] LIT , ,        ( lit start )
  ['] LIT , , ;      ( lit length )

: S" SWORKER ; IMMEDIATE
: ." SWORKER ['] TYPE , ; IMMEDIATE

\ : ABORT" POSTPONE IF POSTPONE ." POSTPONE ABORT POSTPONE THEN ; IMMEDIATE
: ABORT" ['] 0BRANCH , HERE 0 , SWORKER ['] TYPE , ['] ABORT , HERE SWAP ! ; IMMEDIATE

: [COMPILE] ' , ; IMMEDIATE
\ : WHILE [COMPILE] IF SWAP ; IMMEDIATE
\ : ." [COMPILE] S" ['] TYPE , ; IMMEDIATE ( no SWORKER needed anymore )

\ STATE is now a word, pushes address of STATE var
: [ 0 STATE ! ; IMMEDIATE
: ] 1 STATE ! ;
: LITERAL ['] LIT , , ; IMMEDIATE

\ same for LATEST (previously: HEAD) and DP
\ : HERE DP @ ;
: ALLOT DP @ + DP ! ;

: >CFA
  1 + DUP @         ( LEN length )
  16383 AND         ( LEN length 0x3FFF AND )
  2 /MOD            ( LEN rem quot )
  + + 1 + ;         ( CFA )

: RECURSE LATEST @ >CFA , ; IMMEDIATE

\ ' STATE @ is the value of JMP {DOVAR}
: CREATE HEADER [ ' STATE @ ] LITERAL , 0 , ;

\ DOES> compiles code once, reused for each instance of a CREATE
: (DOES>) R>         ( take return IP after DOES> )
  LATEST @ >CFA 1 +  ( spare cell of newest word )
  ! ;                ( fill cell with address )
: DOES> ['] (DOES>) , ; IMMEDIATE

: CONSTANT CREATE , DOES> @ ;
: VARIABLE CREATE 0 , ;

: >BODY ( xt -- addr ) 2 + ;
: DEFER ( "name" --  ) CREATE 0 , DOES> @ EXECUTE ;
: IS ( xt "name" --  ) ' >BODY ! ;

: POSTPONE WORD FIND ( xt flag )
  OVER IF            ( xt=nonzero )
  IF , ELSE [COMPILE] LITERAL ['] , , THEN
  ELSE ERROR         ( xt=0 )
  THEN
; IMMEDIATE

: INTERPRET BEGIN
  WORD
  DUP @ 0 = IF DROP BYE THEN ( length word = 0 -> EOF ) 
  DUP FIND                   ( waddr xt flag )
  OVER IF                    ( word=found )
    >R SWAP DROP R>          ( clean up waddr )
    STATE @ 0 = IF
      DROP EXECUTE
    ELSE
      IF EXECUTE ELSE , THEN
    THEN
  ELSE
    DROP DROP NUMBER        ( n flag )
    IF
      STATE @ IF            ( STATE=1 )
        POSTPONE LITERAL    ( else leave n on stack )
      THEN
    ELSE
      ERROR
    THEN
  THEN 
  AGAIN ;

\ install the INTERPRET word as the interpreter loop
: QUIT ['] INTERPRET 'QUIT ! ABORT ;