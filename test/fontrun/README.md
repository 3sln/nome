# Where does a run of text change face?

    bb fontrun

`bb script` ends a run where the **script** changes (P3.8a). That is not
enough to hand a shaper: two characters of one script may still need two
different faces, because CSS Fonts 4 walks the `font-family` list **per
character**, and the first family whose face can draw one may not be the first
whose face can draw the next. A run spanning both is a run no single font can
shape.

`bb fontpick` asks which face *one* character gets. This asks where the answer
**changes** along a string, which is the only thing a shaper needs that a
per-character answer does not already say.

14 cases, in `fontrun.json`. A case is a string; the answer is a list of runs
written as `end:face` pairs, so a wrong boundary and a wrong face read
differently.

## A stretch nothing covers is a run too

It carries `-1`. Dropping it would drop the text: a caller has to put
something there — a last-resort face, or the notdef glyph — and it can only do
that if it is told where. An itemizer that emitted only the runs it could draw
would silently shorten the line.

## A combining mark stays with its base

Splitting `e` from U+0301 into two runs splits the one glyph `eacute` into
two, which is exactly what P3.8d's normalization exists to avoid. So a mark
whose base's face can draw it keeps that face, even where the family list
would have chosen another — and the row that says the rule is doing something
puts the mark's **own** family first, where a per-character choice would
split.

Three things bound the rule, and each has a row:

- the base's face must actually cover the mark;
- a mark with nothing before it is chosen like any other character;
- and a mark after a stretch **nothing** covers is chosen fresh rather than
  joining a run with no face. That last row does more than it looks: without
  the guard, `fm-covers` is asked about face `-1` and indexes the coverage
  table at a negative row. The mutation that removes it does not redden the
  gate, it crashes it.

**`nz-ccc-of` is a narrowing and not the rule.** The rule is the
General_Category: Mn, Mc and Me are all marks. A non-zero canonical combining
class catches Mn and the reordering ones and **misses Mc** — Devanagari's
spacing matras are marks with a class of zero. Those split a run today, which
is a wrong run rather than a wrong glyph, and lifting it wants a category
table this engine does not have.

## The face is asked for per character

Which is what CSS Fonts 4 says, not an implementation choice: a face that drew
the last character has no standing for the next. Carrying the previous answer
forward would be wrong wherever an earlier family covers a character a later
one also covers — which is most of a mixed-script line, and the mutation that
does it takes the gate from 14 to 6.

It is also why this is O(characters × faces), which the module says rather
than hides. Blink keeps a per-script bitmap to skip the repeated work; P3.8a
declined the same optimisation for the same reason — it cannot change an
answer, and it wants a benchmark before it earns its complexity.

## The mutations

Six, all fatal: a mark never joining its base (12 of 14), a mark always
joining it (12), a mark joining a face that cannot draw it (a crash), the face
carried forward rather than re-asked (6), an uncovered stretch not made a run
(1), and the last run never closed (1).
