CREATE ARR 1000 ALLOT

VARIABLE ZERO

: AOC
    BEGIN               ( count occurances in ARR )
        WORD DUP @
    WHILE
        NUMBER DROP     ( assume valid )
        ARR + DUP
        @ 1 + SWAP !    ( *[ARR+N] = *[ARR+N]+1 )
    REPEAT DROP 

    ( using the stack for current max values )
    ZERO ZERO ZERO      ( first- second- third-highest, or M1 M2 M3 )

    1000                ( N )
    BEGIN
        1 - DUP         ( until N=0 )
    WHILE
        DUP >R ARR + @  ( V= *[ARR+N] ) ( N )
        DUP >R          ( M1 M2 M3 V ) ( N V )
        OVER @ SWAP <   ( M1 M2 M3 *M3<V ) ( N V )
        IF
            DROP R>     ( M1 M2 V ) ( N )
            DUP >R      ( M1 M2 V ) ( N V )
            OVER @ SWAP < ( M1 M2 *M2<V ) ( N V )
            IF
                R> SWAP >R      ( M1 V ) ( N M2 )
                DUP >R          ( M1 V ) ( N M2 V )
                OVER @ SWAP <   ( M1 *M1<V ) ( N M2 V )
                IF
                    R> DROP R> R> ( M1 M2 N ) ( )
                    DUP >R        ( M1 M2 N ) ( N )
                    SWAP >R       ( M1 N ) ( N M2 )
                    ARR + SWAP    ( ARR+N M1 ) ( N M2 )
                    R> R>         ( ARR+N M1 M2 N )
                ELSE
                    R> DROP R> R> ( M1 M2 N ) ( )
                    DUP >R        ( M1 M2 N ) ( N )
                    ARR + SWAP R> ( M1 ARR+N M2 N )
                THEN
            ELSE
                R> DROP R> DUP ( M1 M2 N N ) ( )
                ARR + SWAP     ( M1 M2 ARR+N N )
            THEN
        ELSE
            R> DROP R>  ( M1 M2 M3 N ) ( )
        THEN
    REPEAT DROP
    ." ANS=" ARR - . 42 EMIT 32 EMIT ARR - . 42 EMIT 32 EMIT ARR - .
    BYE ;

AOC
