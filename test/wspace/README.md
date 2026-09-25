# White space, collapsed

css-text-3 §4.1, vendored at `css-text-3.html`. `kin/wspace.kin`,
`bb wspace` — 32 runs through six values and both phases, **1,179 of 1,179**,
eight mutations and none surviving.

Between the parser and everything that measures text there was a
transformation nothing in this engine was doing. A document's source has line
breaks and runs of spaces in it that the author put there to read the markup
by, and CSS says which of them are text. **It was not a roadmap item either**
— P3.10 had line breaking and P3.11 had line layout, and the step between
them was missing from the tracker.

## Two phases, two callers

§4.1.1's Phase I is per **inline** and happens *prior to line breaking and
bidi reordering*, which makes it this module's. §4.1.2's Phase II happens *as
each line is laid out*, which makes the trimming line layout's. Both are here
because the trimming rule is two sentences and a second implementation of
them would be a second chance to disagree — but `ws-trim` takes a line's
worth of text and says so.

**A string is one line**, which is what makes both phases usable by a caller
that is not laying anything out: css-gcpm-3 §1.1.1.1 asks for *the string
value of the element, determined as if `white-space: normal` had been set*,
and `ws-string` is Phase I followed by Phase II over the whole run.

## The output carries a map back to the input

One cell per output cell, holding the index it came from, because the two
callers want different things of the same answer. A string wants the text;
line layout wants to know **where** each surviving character came from, since
§4.1.1's collapsed space *is invisible, but retains its soft wrap
opportunity* — and an opportunity is at a source position. The gate asserts
the map is the same length as the text, points into the input, and **does not
go backwards**: collapsing removes characters and never reorders them, which
is what lets a caller binary-search it.

## `pre-line` is in both lists

That is the whole reason there are two questions and not one. Its spaces
collapse (§4.1.1 names it with `normal` and `nowrap`) and its breaks do not
(§4.1.3 names it with `pre` and `pre-wrap`), so a module with one flag could
not hold it. **Two blank lines under `pre-line` are two line feeds**, because
§4.1.3 says its breaks *are not collapsible* and nothing removes the second
one — where `normal` answers the same source with a single space.

## The segment break is a written decision, and the section says so

> Then any remaining segment break is either transformed into a space
> (U+0020) or removed depending on the context before and after the break.
> **The rules for this operation are UA-defined in this level.**

What the section does give is the purpose: *in languages that use word
separators, such as English and Korean, "unbreaking" a line requires joining
the two lines with a space*, and *in languages that have no word separators,
such as Chinese, "unbreaking" a line requires eliminating any intervening
white space*.

**nome's decision is East Asian Width on both sides, except Hangul.** A break
is removed when the character before it and the character after it are both
East Asian W, F or H — the property that separates the writing systems with
no word separator from the ones with it — and becomes a space otherwise.

* **Hangul is named** because it is the counterexample the property alone
  gets wrong: a Hangul syllable is Wide and Korean is written *with* spaces,
  which is why §4.1.3's own sentence lists Korean beside English.
* **It is East Asian Width and not script**, and the specification's own
  Chinese example is why: the first break there follows `，`, which is
  **Common** by script and **Wide** by width. A rule keyed on script would
  put a space after it.
* **And it is conservative**, which the section asks for — *UA heuristics
  need to be conservative about where they discard segment breaks*. Both
  sides must be East Asian; a break beside a Latin letter, a digit, or the
  edge of the text becomes a space, because there is nothing to join.

## The gate is a second reading, not a corpus

§4.1.1's four steps and §4.1.2's two trims are checked against a reading of
them written in the harness — **four steps in four passes**, where nome does
them in one walk, so the two implementations do not even have the same shape.
Every one of 32 runs is asked of all six values.

And §4.1.3's two examples are in the specification's own text, so they are
built by name: the English paragraph broken across source lines that reads as
one line with spaces at the joins, and the Chinese one that reads as one line
with nothing at them.

**Chrome is not consulted**, which is D375's rule doing its work twice over:
for the UA-defined half its answer is evidence about Chrome, and for the
normative half a printed page measures the text after shaping and line
breaking have been at it. A second reading buys what a corpus cannot.

(D668.)
