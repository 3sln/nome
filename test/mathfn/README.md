# CSS's math functions

CSS Values 4 §10.4 and §10.5, vendored beside this file: `sin()`, `cos()`,
`tan()`, `asin()`, `acos()`, `atan()`, `atan2()`, `pow()`, `sqrt()`,
`hypot()`, `log()` and `exp()`.

`bb mathfn` — 28 of 28.

## The roadmap said this was "not integer work". It was wrong

The item deferred these functions on the grounds that SPEC §7 had to settle
their evaluation order and rounding first, *because they would need floats*.

They do not. P5.8 and P5.9 built a sine table, an arctangent, a logarithm and
an exponential in fixed point; all four languages agree through `bb check`;
and SPEC §7.1 now states that as the rule rather than promising it. What was
left here is **composition**, and it is two or three lines a function.

## There is no corpus and no browser

What these compute is arithmetic. The reference is `math` **in the harness**,
which SPEC §7.1 allows and explains: the harness is not the engine, so a float
there costs nothing the identity gate cares about, and a bound measured
against one is a contract rather than a hope.

Measured: `sin` within **0.00038** of one, `asin` within **0.00031** rad,
`log` within **0.00056**, `exp` and `pow` within **0.00025** of themselves.

## A quarter turn and a reflection separate the two conventions

`nome.trig`'s `tg-atan2` answers the angle measured **clockwise from north**,
in a frame whose y runs *down* the page. That is what a conic gradient and a
border corner want. Mathematics measures **counterclockwise from the x axis**
with y up, and that is what `atan2()` must answer.

A direction `(x, y)` in the second frame is `(x, -y)` in the first, and an
angle `a` clockwise from north is a quarter turn less `a` counterclockwise
from the x axis. **Both halves are needed.** The first draft had only the
reflection, and every inverse function came out exactly π/2 wrong — `asin`,
`acos`, `atan` and `atan2` all failed together, which is what a shared
boundary looks like when it breaks.

## The obvious way to extend an exponential throws its precision away

`po-exp2` answers only for a negative argument, because a colour weighting
never needed more. The obvious extension is to invert it: `2^v = 1 / 2^-v`.

For `exp(8)` that means taking the reciprocal of `0.000335`, which is **22** at
this scale — and 22 is two per cent wrong before it is inverted. The gate
measured exactly that: 0.02 of itself.

Splitting the whole part off first fixes it. `2^v` is `2^n × 2^f` for a
fraction `f`, and `2^f` is the reciprocal of `po-exp2(-f)`, which lies between
a half and one — between 32768 and 65536, where a reciprocal keeps every bit
it started with. The doubling that follows is exact. **`exp` and `pow` went
from 0.02 to 0.00025.**

`pow()` for a base above one goes the same way — `b^e = 2^(e log2 b)` with a
positive exponent — rather than through a reciprocal of `po-pow`.

## `hypot()` over a list is one root, not a fold

`hypot(a, b, c)` is exactly `hypot(hypot(a, b), c)` in arithmetic, so the
roadmap deferred the many-argument form as "the caller's fold". **That is
wrong in fixed point.** Each intermediate root is rounded to the layout unit
and the next squaring magnifies what the rounding lost.

Summing the squares in sixty-four bits and taking one root is within
**0.00001**; the fold it replaces is within **0.00005**. The gate asserts the
fold is measurably worse — if that stopped being true, the list form would be
a needless second way to ask one question.

The pair version stays, because two is the common case and a caller with two
numbers should not have to build a list for them.

## `tan()`'s error is the angle unit, not the tangent

`nome.trig` holds its own tangent to 0.00067 of itself. Here it is 0.00368,
and the difference is **the boundary**: a radian rounded to a 64th of a degree
moves by up to 0.00027 rad, and near 1.5 rad the tangent's slope is `1 + tan²`
— about 186 — so the quantisation alone is 0.0037 of a tangent of 13.6.

A tighter bound would be a bound on the **unit**, not on the function. The
round trip is held separately: a radian survives the trip to 64ths of a degree
and back within 0.00015, and every trigonometric result inherits it.

## The rounding rule earns its place

SPEC §7.1 requires every division in the engine to round **half away from
zero**, and says it is not cosmetic. Two commits after writing that, this
module broke it: `mt-to-radians` added half the divisor and truncated, which
rounds half *up*. A quarter turn came out at 102942 radian-units and a
**negative** quarter turn at 102941 — one apart.

**No accuracy sweep could see that.** A single unit is far below every
tolerance here. What found it was a *law*: `asin` outside its domain gives the
two ends of the range, and those are supposed to be each other's negation.
They were not.

Folding the sign first fixed it, and the round trip through 64ths of a degree
improved from 0.000441 to **0.000151** — a third of what it was, because the
conversion no longer favours one direction.

The rule is worth having precisely because it is easy to violate without any
measurement noticing.

## What is not here

* **`calc()` itself**, its type checking and its unit algebra, which is
  P2.11's grammar work — this module answers the functions once their
  arguments are numbers.
* **Validity.** §10.9 makes `asin(2)` and `sqrt(-1)` invalid declarations, and
  SPEC §7 agrees — but this module answers arithmetic, so the nearest end of
  the range is returned and the invalidity is decided where the value is
  parsed.
* **`round()`, `mod()`, `rem()`, `abs()`, `sign()`**, which are §10.6 and
  §10.7 and are integer work of a different kind — already partly in
  `test/css-lengths`.

(D423.)
