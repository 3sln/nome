# Which characters the first letter is

css-pseudo-4 §2.2.1, vendored at `css-pseudo-4.html`. `kin/firstletter.kin`,
`bb firstletter` — 1,114,112 code points and 42 runs, **140 of 140**, eight
mutations and none surviving.

The selector parser has recognised `::first-letter` since Phase 2 and nothing
decided what it covers. css-gcpm-3 §1.1.1.1's `content(first-letter)` asks the
same question of a named string, so the answer is one module and two callers —
and neither of them was in the roadmap until this was (D669).

## The section gives it as a regular expression

> `(P (Zs|P)*)? (L|N|S) ((Zs|P−(Ps|Pd))* (P−(Ps|Pd))?`

Three parts, and the prose says what each is for: *all punctuation … that
precedes the first letter, as well as any intervening typographic space*; then
the letter, which *may in fact be a digit, e.g., the "6" in "67 million
dollars is a lot of money"*; then *any punctuation other than opening
punctuation and dashes … that follows the first letter*.

**So it is three functions and not one regular expression**, each answering a
length. §2.2 makes `::first-letter::prefix` and `::suffix` pseudo-elements of
their own — *to allow independent styling of the first letter itself and its
adjacent punctuation* — so a caller wanting one of the three would otherwise
have to find the other two to subtract them.

## The letter is a typographic character unit

§2.2.1's first sentence: *a typographic character unit can include more than
one Unicode codepoint … combining characters must be kept with their base
character*. That is `nome.graphemes`' cluster, which is why `e` plus U+0301 is
one letter rather than a letter and a mark.

**What is not here is the language tailoring.** The section says the UA
*should* tailor the definition *to reflect the first-letter traditions of the
… content language*, and gives Dutch `ij` as the example. It is a *should*
about a property this module is not handed, so it stays the caller's.

## Two exclusions that are the section's own

* **An opening bracket or a dash after the letter is not part of it** —
  `P−(Ps|Pd)`. A bracket after the letter belongs to what comes *next* (`A
  (see below)`), and a dash joins two things rather than closing one.
* **U+3000 IDEOGRAPHIC SPACE is not an intervening space**, which the section
  excludes by name. It is a space with a *width* that matters — a full em —
  and putting it inside a drop cap would drop the cap an em further from the
  text.

And the prose beats the expression on one point: the expression's suffix would
take a **trailing space**, and the sentence it is a rough version of says
*intervening*. A space with no punctuation after it intervenes between
nothing, so the suffix is measured to the last punctuation it reached.

## The table under it

`kin/uctable.kin` is **General_Category for every code point** — the first
table here that is not the property one algorithm needed. Every other Unicode
table in nome arrived with its algorithm (grapheme breaks, word breaks, line
breaks, bidi classes, scripts, East Asian width); GC is the property the
others are defined against, and the specifications that reach for it name the
classes. So the table holds **the thirty classes and not the seven sets** this
section wants: a table that answered one consumer's question would have to be
regenerated for the next, and the UCD's own grouping is in the names.

It is checked against `DerivedGeneralCategory.txt` for **all 1,114,112 code
points**, and so are the four sets the module derives from it — because a set
is where a class number turns into a yes or no, which is one more place to be
off by one.

## The gate is the expression, matched by hand

A prefix loop, a cluster and a suffix loop in the harness, over every case,
with the module's three lengths required to agree. The section's own examples
are cases by name: the `6` of `67 million dollars`, a quoted letter that takes
both quotes, `A(B)`, `A—B`, `A　.` and `A .`.

And the run can be a **slice** of a longer one, which is what a caller asking
about the first formatted line hands over: the paragraph, with a `to` that
says where the line ends.

(D670.)
