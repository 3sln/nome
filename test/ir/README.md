# The box model IR, committed

`layout-100.ir` is what `nome.ir/emit-layout` produces for page height 100.
It is checked in because it is the **cross-target identity gate** (SPEC 9.1):
four languages generated from one source must produce this file byte for
byte, and a file nobody committed cannot be compared against.

## Reading it

Integers, space separated. A version, a page height, then four numbers per
fragment: **page, index, y within the page, height**.

    1 100   0 0 0 30   0 1 30 40   1 1 0 40   ...
    ^ ^     ^^^^^^^^   ^^^^^^^^^   ^^^^^^^^
    | page  fragment   fragment    fragment
    version  height

## Why an index appears twice

`1` shows up on page 0 and again on page 1, and that is the fragmentation
retreat rather than a bug. When a break turns out to be illegal the engine
retreats to the last legal one and lays the range out again -- and a STREAM
cannot take back what it already emitted. So a later fragment for an index
REPLACES an earlier one, which is a property of the format rather than of
this document, and is stated in `kin/ir.kin` where the emission happens.

A structure would have let the engine overwrite in place. A stream is what
kin can produce without allocating, and it is what the gate compares anyway.
