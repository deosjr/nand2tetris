: 2DUP OVER OVER ;
: ROT >R SWAP R> SWAP ;
: % /MOD DROP ;

CREATE TABLE 24 ALLOT
4 TABLE !       ( b=4 )
3 TABLE 5 + !   ( g=3 )
1 TABLE 13 + !  ( o=1 )
6 TABLE 16 + !  ( r=6 )
5 TABLE 20 + !  ( v=5 )
2 TABLE 23 + !  ( y=2 )

CREATE PROGRAM 7 ALLOT

: *1+ ( addr -- ) DUP @ 1 + SWAP ! ;
: *1- ( addr -- ) DUP @ 1 - SWAP ! ;

: TRAVEL ( dist curr wp -- newdist wp )
  DUP ROT - 6 %             ( DIST WP D )
  DUP IF ELSE DROP 6 THEN
  ROT + SWAP ;              ( NEWDIST WP )

: AOC
  0 0                       ( DIST CURR )
  BEGIN
    KEY DUP 10 = 0 =
  WHILE                     ( until KEY=10, newline )
    98 - TABLE + @          ( DIST CURR WP )
    DUP PROGRAM + *1+       ( DIST CURR WP )
    TRAVEL
  REPEAT
  DROP
  DROP ." ANS:" .

  0 0 6                     ( DIST CURR N )
  BEGIN
    DUP
  WHILE
    BEGIN
      DUP PROGRAM + DUP @   ( DIST CURR N ADDR VALUE )
    WHILE
      *1- TRAVEL DUP        ( NEWDIST NEWCURR N )
    REPEAT
    DROP 1 -                ( NEWDIST NEWCURR N-1 )
  REPEAT
  DROP
  DROP ." ANS:" .

  BYE ;
AOC
