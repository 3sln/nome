# Choosing a face

    @font-face { font-family: X; font-weight: 100 900 }
    @font-face { font-family: X; font-weight: 400; font-style: italic }
    p { font-family: X; font-weight: 600; font-style: italic }

`bb fontmatch` exits non-zero on any failure. 73 cases, in `fontmatch.json`.

The corpus has two halves. A case with `faces` and `want` is about **choosing**
between candidates; a case with `css` is about **reading** one `@font-face`
descriptor into the numbers the choice sorts. The second half is what gave the
first its callers. A choosing case that also carries a `cp` asks which face can
**draw** that character, which is the coverage question in front of the sorts.

## Three sorts in a fixed order, and not one score

CSS Fonts 4 §5.2 narrows the candidates by **stretch**, then what is left by
**style**, then what is left by **weight**. That ordering is the whole
algorithm: a face that is perfect on weight and wrong on stretch loses to one
that is right on stretch and wrong on weight. A single weighted score would
let the three trade against each other, which is exactly what the staged rule
exists to prevent — so `fm-pick` makes three passes, and each one *drops*
every face that did not reach the best rank it found. The next sort only ever
sees faces the previous one could not tell apart.

Three of the cases are about only that: `stretch is decided before weight`,
`and style before weight`, and `a perfect weight does not rescue a wrong
stretch`.

## Every descriptor is a range

Which is the Fonts 4 form, and is why a variable font needs no special case:
`font-weight: 100 900` is one face that answers every weight, and
`font-weight: 400` is the same range with its ends equal. A matcher written
for single values would need a second path for variable fonts; this one does
not.

## The famous rule is the weight one

A request **between 400 and 500 inclusive looks up first**, as far as 500,
and only then down. It is not a distance and no tidying will make it one:
500 is the last weight a reader would call "regular", so a page asking for
450 would rather be handed 500 than 300 even though 300 is nearer. Below 400
and above 500 the rule *is* a distance, with the preferred side pointing away
from the middle — `below 400 it looks down first, however far down` is the
case that says a nearer face on the wrong side still loses.

## And two rules that turn on a direction

**Stretch**: a request at or below `normal` prefers a *narrower* face to a
wider one at the same distance, and a request above `normal` prefers a wider
one. A plain nearest would pick whichever side rounded better and look right
most of the time.

**Oblique**: the preferred side flips with the sign of the requested angle,
for the same reason.

**`italic` is not `oblique` at some angle**, even though it looks like one: a
font says which it is and the matcher believes it. So the style rank is nine
cases — three requests against three kinds of face — and not a scale.

## Two conventions in one record

Everything is at the value layer's `one`, but **a stretch is a percentage**
and `cssvalues` stores one with its hundred already divided out — so 100% is
`1000000` while a weight of 400 is `400000000`. The gate found that: a
harness that scaled the stretch like a number put every request above
`normal`, which made the direction rule pick the wider face every time and
look almost right.

## Not done here

**Which faces are candidates at all.** This file does not know what a family
is, and it does not read `unicode-range`: the caller builds the set. Fonts 4
says the *last* `@font-face` with a given family wins a tie, and that is the
caller's to arrange by the order it fills the arena — putting the tie-break
here would put it in the wrong file to be audited.

## Which faces are candidates at all

Fonts 4 §5.2 settles this **before** the three sorts run: the candidate set is
the faces in the family whose `unicode-range` contains the character being
rendered. So coverage is not a fourth sort — it is the **initial condition of
the first**, which is why `fm-sift` was split out of `fm-pick` and why a
covering face and a non-covering one are never compared.

Putting it before matters, and the corpus says so in one row. Applied
*after*, the sorts would pick the best face, find it cannot draw the
character, and answer nothing; applied before, the face was never a candidate
and the answer is the next best face that can.

**It is also the one step that can answer "none".** The three sorts always
return a face, because each keeps the *best* rank it found and a best always
exists. Coverage is a predicate, and a family in which nothing covers the
character is a family the renderer moves past. A matcher that folded coverage
into a distance would hand back the least-bad face and draw the wrong glyph
rather than falling through to the next family.

**No ranges means every character**, which is the opposite of what an empty
arena means to `ur-covers` and is right here: the descriptor's initial value
is `U+0-10FFFF`, so a face that did not write one covers everything. A face
that wrote a *bad* one arrives the same way, because D222 drops the whole
descriptor and a dropped descriptor is an absent one. There is no third state
meaning "covers nothing" — a face that covered nothing could never be chosen,
so it need not exist.

**Every face's ranges live in one arena** and a face names its own by two
integers (`cv-first`, `cv-n`), which is what lets the sort see coverage
without an arena per face — `ur-covers-in` is `ur-covers` over a run. Two
rows pin the offsets, with the character in face 1's range and then in face
0's, so a reader that started every face at row 0 is wrong in *both*
directions rather than accidentally right in one.

The coverage in a case is written as CSS writes it and parsed by the real
`unicode-range` reader, so what is under test is the whole wiring and not a
hand-built arena that agrees with itself.

Five mutations against this step, all red: no ranges meaning *covers nothing*
(69 of 73), every face starting at row 0 of the shared arena (66), only a
face's first range checked (72), coverage not consulted at all (63), and a
range's last bound made exclusive (72).

A sixth was **not** red, and it was not a gap in the corpus — it was dead
code. `fm-pick-cp` first scanned the seeded flags for a live one and answered
−1 if it found none; every mutation of that scan left the gate green, because
`fm-sift` over an all-dead `work` already ends at its final scan with nothing
to return. The guard was a second spelling of an answer the sort already
gives, so it is gone and the reason is in the file.

The boundary rows came out of the same round. A coverage case that never puts
the character *on* a bound left "the last code point of a range is inside it"
unmeasured — which matters more here than in `bb urange`, because a bound read
wrongly and an offset read wrongly can cancel. They sit on face 1 rather than
face 0 for that reason.

## Reading the descriptors

Every one of `font-weight`, `font-stretch` and `font-style` is **one value or
two, never three**, and the second is the end of a range rather than a second
declaration. That is the whole of the Fonts 4 grammar for the three of them,
which is why one shape of reader serves all of them — and why a third value
is a *mistake* that costs the descriptor rather than an extra that is
ignored. A range written backwards is the same range.

**The nine stretch keywords are a prefix and a stem**: `condensed` and
`expanded` with nothing, `semi-`, `extra-` or `ultra-` in front, plus
`normal` for the middle. Writing nine independent words would hide that they
are two scales walking outward from 100%. They are told apart by length and
first four code points — `fontface/spelled`'s trick — because
`semi-condensed` and `semi-expanded` share four letters and differ in length,
while `extra-` and `ultra-condensed` share a length and differ in the first.

**`bolder` and `lighter` are not weights a face can have.** They are relative
to an inherited value, and a face has no parent to be relative to, which is
why Fonts 4 leaves them out of the descriptor.

**`oblique` with no angle is 14 degrees**, which Fonts 4 states outright — so
the bare keyword is a range with both ends there and the sort needs no case
for an absent one. A bare `0` is not an angle: `oblique 0deg` is valid and
`oblique 0` is not.

The six mutations run against this half all redden: a note token read as a
value (49 of 60), `semi-` pointing the wrong way (58), nothing spelled as an
angle (55), a third weight accepted (59), any number accepted as a weight
(59), and a backwards range left in the order it was written (58).

And the reader skips **kind 25 and up** the same way the value walks do:
`100 900` is two numbers and four tokens, because each number carries an
integer flag behind it, and a walk that counted tokens would read the flag as
the range's end.
