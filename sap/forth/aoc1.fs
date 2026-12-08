CREATE ARR 1000 ALLOT

VARIABLE MAXK
VARIABLE MAXV

: AOC
    BEGIN               ( count occurances in ARR )
        WORD DUP @
    WHILE
        NUMBER DROP     ( assume valid )
        ARR + DUP
        @ 1 + SWAP !    ( *[ARR+N] = *[ARR+N]+1 )
    REPEAT DROP 

    1000
    BEGIN
        1 - DUP
    WHILE
        DUP DUP ARR + @ ( N *[ARR+N] )
        DUP MAXV @ SWAP <
        IF
            MAXV ! MAXK !
        ELSE
            DROP DROP
        THEN
    REPEAT DROP

    MAXK @ . MAXV @ .

    BYE ;

AOC
