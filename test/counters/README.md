# Counter styles

A number and a list of symbols into a representation. P3.17a.

`bb counterstyle` exits non-zero on any failure. **css-counter-styles-3 is
vendored**, so the six algorithms can be quoted rather than remembered.

| file | sha256 |
| --- | --- |
| `css-counter-styles-3.html` | `7d697581c3eb238c3e8d18bcf0c03aa889380041fa208c8bf06c51dd07be9807` |

## Six systems, and they are six different ideas

| system | what it does | wraps at N |
| --- | --- | --- |
| `cyclic` | repeats the list | `a b c a b c` |
| `fixed` | runs through the list once, then **fails** | `a b c` and no more |
| `symbolic` | repeats the *symbol* on each pass | `a b c aa bb cc` |
| `alphabetic` | bijective base N — no digit for zero | `a b c aa ab ac` |
| `numeric` | ordinary base N — zero is a digit | `a b c ba bb bc` |
| `additive` | sign-value: Roman numerals and their relatives | `MMXXIV` |

The three that wrap look alike in a table and are not: `symbolic` doubles the
symbol, `alphabetic` counts like a spreadsheet column, and `numeric` counts
like a number.

## A style that cannot represent a value says so

`fixed` runs out. `symbolic` and `alphabetic` are *"defined only over strictly
positive counter values"*. And `additive` can fail for a value its weights
cannot reach — the specification's own example is `3 "a", 2 "b"` failing at 4,
where `bb` would obviously work:

> While unfortunate, this is required to maintain the property that the
> algorithm runs in linear time relative to the size of the counter value.

So the module answers **0** and the caller falls back to another style. That
is a decision the specification made on purpose, and an implementation that
quietly searched for `bb` would be slower and wrong.

## The representation is built backwards

Three of the six systems *prepend* symbols, and a symbol is a **string** — a
dice face, a go stone, `"ab"` — not a character. So reversing the output's
code points at the end would spell each symbol backwards. The scratch arena
collects symbol **indices** instead, and the output is written by walking
those in reverse.

## Decimal has a real oracle

Nearly everything in this gate is the specification read twice: once into the
module and once into the harness. One thing is not. The `numeric` system over
the ten digits **is** ordinary base ten, so every value from −5000 to 5000 is
checked against the language's own integer formatting — 10,001 assertions that
did not come from reading the same paragraph.

The rest of the corpus is numbering everyone already knows. `MMXXIV` is not a
matter of opinion.

## The negative sign is not universal

> A counter style uses a negative sign if its system value is `symbolic`,
> `alphabetic`, `numeric`, `additive`.

`cyclic` and `fixed` **ignore** it rather than refusing the value: a bullet is
a bullet on either side of zero. And the sign can be two symbols — `negative:
"(" ")"` gives the financial `(2)`, which the corpus has.
