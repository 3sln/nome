# Breaking rules

Where a fragmented flow may break, and where it must. P3.14a.

`bb breaks` exits non-zero on any failure. **css-break-3 is vendored**, so the
rules can be quoted rather than remembered.

| file | sha256 |
| --- | --- |
| `css-break-3.html` | `4d47d4b2dd36a28e2b0275833b9734b1d5a0b18299a3f278e238bed8e2ecd509` |

## The four rules are a ladder, not a set

> If the above doesn't provide enough break points to keep content from
> overflowing the fragmentainer, then rule 3 is dropped to provide more break
> points. If that still does not lead to sufficient break points, then rules
> 1, 2 and 4 are dropped.

That sentence is the whole reason the relaxation level is a **parameter** here
and not an afterthought. A paragraph of three lines in a page with room for
two has to break somewhere; an implementation that treats the rules as a fixed
set loses the content off the bottom of the page rather than setting an ugly
line. Orphans and widows go first, the avoids go second, and after that the
user agent may break anywhere at all.

## A forced page break is also a column break

> A forced break … forces ensuing content into the next fragmentainer of the
> type associated with the break, breaking through as many fragmentation
> contexts as necessary.

Leaving the page necessarily leaves the column that was on it. The converse is
not true, which is why `bk-forces` is a table and not a comparison.

## The gate is exhaustive, because it can be

The module has no state and no arena: every answer is a function of its
arguments, and there are twelve values, three fragmentainer kinds and three
relaxation levels. So the gate does not sample — it runs **every** combination
against a second implementation written from the specification's own
sentences, which are quoted beside each function.

53,256 assertions. That is available here only because the answer space is
small; it is not available for line breaking, where the input is every string,
and `test/lines/README.md` says what is done instead.

Three invariants ride on top, because an exhaustive table can be exhaustively
wrong in the same way twice:

* a forced break is never refused, whatever avoids are in effect;
* relaxing never takes a break point away — the ladder only ever loosens;
* monolithic content has no break points at any level, which is §4.1's *"such
  content … contains no possible break points"* and is the last word on every
  other answer.

## Ten mutations, none surviving

Unusually, none of them needed a new case — which is what an exhaustive gate
buys. Every mutation that changes any answer changes one of the 53,256 the
gate already asks about, so there is no corpus to be thin.

## What this module does not do

It decides **nothing about where the page ends**. It answers "may the flow
break here" and "must it"; finding the place is layout's, and backtracking to
an earlier candidate when the natural one turns out to be illegal is P3.14b —
the thing ALGORITHMS.md §2.8 calls the reason fragmentation is not a single
forward pass.
