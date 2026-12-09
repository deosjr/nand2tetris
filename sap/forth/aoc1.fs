CREATE ARR 1000 ALLOT

VARIABLE EMPTY ( = 0 )
VARIABLE FULL 999 FULL !
VARIABLE M1
VARIABLE M2
VARIABLE M3

DEFER COMP   ( COMP is either < or >= )

: >= < 0 = ; ( invert truthiness of < )

: TEST3
    1000                ( N )
    BEGIN
        1 - DUP         ( until N=0 )
    WHILE
        DUP ARR + @     ( N V= *[ARR+N] )
        DUP IF          ( skip V=0 )
        DUP M3 @ @ SWAP COMP ( N V *M3<V )
        IF
            DUP M2 @ @ SWAP COMP     ( N V *M2<V )
            IF
                M1 @ @ SWAP COMP     ( N *M1<V )
                IF
                    DUP ARR +     ( N ARR+N )
                    M2 @ M3 !
                    M1 @ M2 !
                    M1 !
                ELSE
                    DUP ARR +     ( N ARR+N )
                    M2 @ M3 !
                    M2 !
                THEN
            ELSE
                DROP 
                DUP ARR +
                M3 !
            THEN
        ELSE
            DROP
        THEN
        ELSE DROP THEN ( matches skip V=0 )
    REPEAT DROP
    ." ANS="
    M1 @ ARR - .
    42 EMIT 32 EMIT
    M2 @ ARR - .
    42 EMIT 32 EMIT
    M3 @ ARR - . ;

: TEST< ['] < [ ' COMP >BODY ] LITERAL !
  EMPTY M1 !
  EMPTY M2 !
  EMPTY M3 !
  TEST3 ;

: TEST> ['] >= [ ' COMP >BODY ] LITERAL !
  FULL M1 !
  FULL M2 !
  FULL M3 !
  TEST3 ;

: AOC
    BEGIN               ( count occurances in ARR )
        WORD DUP @
    WHILE
        NUMBER DROP     ( assume valid )
        ARR + DUP
        @ 1 + SWAP !    ( *[ARR+N] = *[ARR+N]+1 )
    REPEAT DROP 

    TEST<
    10 EMIT
    TEST>

    BYE ;

AOC
