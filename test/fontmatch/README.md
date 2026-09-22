# Choosing a face

    @font-face { font-family: X; font-weight: 100 900 }
    @font-face { font-family: X; font-weight: 400; font-style: italic }
    p { font-family: X; font-weight: 600; font-style: italic }

`bb fontmatch` exits non-zero on any failure. 29 cases, in `fontmatch.json`.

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

**Filling the rows from descriptors.** `font-weight: 100 900` and
`font-stretch: condensed` still have to be parsed into the numbers this file
sorts.
