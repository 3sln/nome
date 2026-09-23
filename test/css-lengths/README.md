# CSS length corpora

Two files from [web-platform-tests](https://github.com/web-platform-tests/wpt),
`css/css-values/`, vendored verbatim, with WPT's licence beside them.

| file | what it asserts |
| --- | --- |
| `viewport-units-compute.html` | what a viewport-relative value computes to in a 200×100 viewport, as `test_computed_value('100vw', '200px')` |
| `absolute-length-units-001.html` | that seven pairs of absolute lengths are equal, chaining `px`, `cm`, `mm`, `Q`, `in`, `pc` and `pt` |
| `minmax-length-computed.html` | that eighty pairs have the same used value, covering `min()`, `max()`, nesting, and `calc()` over both |
| `round-mod-rem-computed.html` | `round()` with all four strategies, `mod()` and `rem()`, over numbers, lengths and percentages |
| `signs-abs-computed.html` | `abs()` and `sign()`, including which zero a zero is |

`extract.py` reads what each one asserts and writes `lengths.json`, which is
what the harness scores. Each file becomes a **suite** with its own context,
because each declares its own font size and its own containing block — and
three of the five change the font size partway down with a line of script, so
rows are read in order and each carries the size in force where it was
written. The files stay third-party and unedited; what nome is
measured against is derived by a script somebody can read — the same
arrangement `test/selectors/extract.mjs` makes, for the same reason.

## What the harness normalises, stated rather than assumed

* **The expected side of a computed row is parsed by the harness's own
  language, not by nome.** Scoring nome's parse against nome's parse would let
  a bug in it cancel itself out.
* **The font metrics are the harness's, not the corpus's**, and they have to
  be: `min(1ex, 2ex)` says nothing about what an ex is. They are set to
  plausible fractions of the font size. Every row that uses them compares like
  with like, so no choice of value can make a row pass or fail — only a choice
  of *zero* could, by making both sides zero, which is why they are not zero.
  The font size itself is the corpus's own: it is declared in the markup and
  changed twice by a line of script, and each row carries the size in force
  where it was written.
* **`vi` and `vb` are resolved as though `writing-mode` were `horizontal-tb`**,
  which is what the corpus's own document is. The kin function takes the
  writing mode as an argument; the harness passes the corpus's.
* **A row that is right to within one 64th of a pixel passes, and the number
  of such rows is printed.** `round(10cm,6cm) == 12cm` asks whether two
  spellings of the same physical length agree. In a float engine they agree
  exactly; in nome each literal is rounded to 1/64 of a pixel before the
  arithmetic, so they can land a 64th apart. That is the documented cost of
  SPEC §7's integer arithmetic rather than a defect — but it is also exactly
  how a defect would start, so the count is on every run and two is the number
  it should be.
* **Rows the corpus labels with a type nome has no value for are skipped and
  counted.** The label is the corpus's own (`{type:'time'}`, `{type:'angle'}`),
  which is what makes this a filter rather than an excuse.
* **Assertions built inside a JavaScript loop are not extracted**, because the
  extractor does not run JavaScript. Every file reports how many it skipped and
  the harness prints the total, so the gap is a number rather than a silence.
* **The equality rows are scored as equalities**, because that is all the file
  claims. It never says what `2.54cm` is — only that it is whatever `96px` is.
  That is still the only oracle here that pins the physical units to the pixel,
  and it pins them as a chain rather than one at a time.

`exclusions.txt` names the rows this harness cannot answer and why: the
infinity and NaN rows, which SPEC §7 says nome does not have, and the `sign()`
rows whose argument is an angle or a time, which nome has no value type for.

## Why not more of WPT's css-values

Nearly everything else in that directory asserts through `getComputedStyle`,
which needs the cascade and a layout — neither of which exists yet. Those tests
become available as evidence at P2.17, not before, and vendoring them now would
mean vendoring a corpus that could only be excluded.

## The evaluator's stack is an i64, and these rows are nome's own

Transcribed, not extracted: the five vendored files ask for answers, and what
these rows pin is a **width**. Answers only diverge once an intermediate has
grown past an `i32`, and no WPT file is written to make one.

`sin(l * (50rad / 50))` is the sine of fifty radians. Fifty radians is 2864.79
degrees, an angle is carried in degrees at a million, and 2.86e9 is not an
`i32` — so the product used to clamp at 1200 degrees and the sine answered a
different angle. SPEC §7.1 rule 2 already said where the narrowing belongs:

> Every intermediate that can exceed an `i32` is taken in an `i64`, and the
> module says where.

So a stack entry is three cells now — the sort, and the value split across two
— and the clamp runs **once**, where the answer is read off. That is CSS's own
division of labour and not an optimisation: §10.11 checks a range against the
*target context*, not against every step on the way to it.

### What each row is holding up

* **`calc(1000deg * 5)` is 1200 degrees and `calc(100000px * 1000 * 1000)` is
  the pixel limit** — the exit still clamps, and clamps *by sort*.
* **`calc(50rad / 50rad)` is one** and `calc(10px / 2px)` is five. §10.9 says
  a `/` inverts the right type and multiplies, and notes that earlier versions
  restricted division to a number and that *this version now relaxes those
  restrictions*. What nome takes is the **cancelling** case — both sides the
  same sort — because a sort here is a flat name and not a map of exponents.
  `1px / 1deg` and `1px * 1px` are sorts nome has no cell for, and the three
  refusal rows say so.
* **`calc(1.5 * 1.000001)` is 1.500002**, which is a half exactly at a
  million: the widened multiply rounds half away from zero like everything
  else.
* **`calc(1000 * 1000 * 9.9 / (1000 * 1000 * 10))` is 0.99.** A remainder past
  nine million million cannot be scaled up inside an `i64`, so the divisor is
  scaled down instead. Take that guard away and 9.9e12 × a million wraps
  **negative** — the shape SPEC §7.1 warns no identity gate can catch, because
  four arms wrap alike. Here the sign is visible.
* **Two saturations.** `calc(1000 * 3)` is three thousand, which at a million
  is 3e9 and is not an `i32`, so the exit saturates rather than wrapping to
  minus one. And `calc(1000 * 1000 * 1000 * 1000 * (2000 * 5))` reaches the
  guard on a product's *whole part*: `ah*bh` is the answer's whole part, and a
  mutation that trusts it flips the sign instead of enlarging the number.
* **Ten turns past a right angle is a right angle**, exactly, and twenty turns
  is nothing.

### The literal was the same ceiling one layer down

A dimension's value was read into an `i32` cell of the math *program*, so
`3000deg` capped at 2000 before the angle conversion saw it while
`1000deg * 3` did not — **two answers for one angle**, which is the shape a
half-finished widening takes: the first fix looked complete because the corpus
reached the half that was fixed. A `pg-dim` record is four cells now, and the
value sits in the same two the stack uses, so a literal needs no conversion on
its way onto the stack.

* **Two thousand degrees and not three thousand.** The row that catches a
  clamp has to be one the clamp can change: 3000° and the old 1200° ceiling
  are the *same angle* mod a turn (both 120°), so a row written with three
  thousand cannot tell a clamp from no clamp. 2000° is 200°, which can.
* **A five-million-pixel literal is read whole**, where the narrow reader
  stopped at two hundred thousand.
* **A radian is the one unit whose input still has a bound**, because it is
  the one conversion that is not a ratio of small integers: 180 million over
  π at a million, so past fifty thousand million radians the product would
  leave an `i64` — and an `i64` that overflows is a bug and not a wrap. That
  is eight thousand million turns, so the bound costs nothing a stylesheet can
  spend, and a row reaches it because a guard nothing reaches is a guard
  nothing is holding.
* **The exit is still an `i32`, and that is not the same ceiling.** A value
  that has *left* a calculation is an `i32` at a million like every other
  value in the engine, so `calc(123456.789)` saturates on the way out while
  `calc(123456.789 / 1000)` is exact — the literal reached the division whole.
  Both are asserted, so the two ceilings cannot be confused for each other
  again.
* **A percentage with no basis stays a percentage**, which is the one place a
  percentage literal's own rounding is visible: with a basis it becomes a
  length first, and one unit of it is worth a hundred-and-fiftieth of a
  sixty-fourth of a pixel.
* **A length outside a calculation is already a value**, so `parse-length`
  clamps to the pixel limit where `calc()` carries the number on and clamps at
  the end.

### The two ways into a sine, which now agree

§10.4 reads a **number** as radians and an **angle** as itself, so `sin(50rad)`
and `sin(50)` are one value. They were a thousandth apart, because the radian
boundary was the rounded integer 3667 where a radian is 3666.93 sixty-fourths
of a degree — and **that error is proportional to the angle**, so fifty radians
drifted three and a half of them and a sixty-fourth of a degree moves a sine by
2.7e−4. It is a ratio now: 17578125 over 314159265, which is 11520/π with both
halves' 2^16 divided out. A sine's measured error fell from 0.00038 to 0.00014.

Both rows assert −0.262512, and the true sine of fifty radians is −0.2623749 —
so what is left is the sine table's own error and nothing else.

**And the round trip was hiding a wrap.** A CSS angle used to be converted to
radians so `mt-sin` could convert it straight back, and radians are *seventeen
times smaller* than 64ths of a degree at `mt-one` — so the intermediate is
seventeen times larger than the value on either side of it, and past 1.88
million degrees it left an `i32`. `sin(10000000deg)` answered **+0.28** where
the sine of two hundred and eighty degrees is −0.98, and nothing in any corpus
asked.

The fix is that **the turn comes off first**: `tg-sin` wraps its argument
anyway and says it is the only place that does, so taking the residue before
narrowing is the same answer with a smaller number — and a smaller number
always fits. `cos(1000000turn)` is the row that holds it.

Sending the angle straight to the sine, rather than through radians, is a
**simplification and not a second fix**, and `bb mathfn` proves it: over a
whole turn — all 46081 angles — radians and back is the identity. Mutating it
away turns nothing red, which is recorded here rather than hidden. What it
removes is a conversion pair, not an error.

The angle's own ceiling is now the stack's — a thousand million degrees — so
two and three quarter million turns is the largest angle nome can tell apart,
and `cos(1000000000turn)` answering what `cos(1000000000deg)` answers is how
the gate says so.

