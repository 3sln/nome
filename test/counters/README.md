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

---

# Counter scope

Which counter a `counter()` means. P3.17b, `bb counters`.

| file | sha256 |
| --- | --- |
| `css-lists-3.html` | `f898eb5b58818862a598d23d225da2ca3a58396b7bb32c9515c2cc8e31470ccf` |

## CSS 2.1 stated it as prose; css-lists-3 states it as an algorithm

CSS 2.1 described **scope**: a counter's scope *"starts at the first element
that instantiates it and includes the element's descendants and its following
siblings with their descendants"*. css-lists-3 replaces that with a per-element
algorithm — every element has its own set of counters, inherited three ways —
and the module implements the algorithm, not the prose.

**They do not agree**, and the corpus has the case where they part company:

```
body  counter-reset: x 0
  h1  counter-reset: x 5
  h1  counter-reset: x 9
  p   counter(x)
```

The prose says the second `h1`'s counter is in scope for the `p` that follows
it, so the `p` would read **9**. The algorithm says the `p` copies its
parent's set first, and then appends a sibling's counter only *"if element
counters does not already contain a counter with the same name"* — and it
does, the body's. So the `p` reads **0** and the `h1`'s counter never reaches
it. Three of this corpus's answers were written from the prose and were wrong.
See D316.

Where the parent has **no** counter of the name, the sibling's is inherited,
and that is the half of the scope rule the algorithm keeps — and what lets a
later sibling's reset *obscure* an earlier one.

## The value comes from tree order, not from the parent

> Let value source be the CSS counters set of the element immediately
> preceding element in tree order.

This is the surprise in the algorithm and it is what makes a single counter
run through a document without the author minding the nesting: an element
takes its **counter** from its parent and its counter's **value** from
whatever came immediately before it — which may be a cousin three levels down.
The specification's second worked example is exactly that, and it is the
second case in the corpus.

## One name at a time

A counters set here is a list of `(creator, value)` pairs for **one** name. A
document with three counter names is three runs of the algorithm. That keeps
the arena flat, and it is why "with the same name" never appears in the
module: it is true by construction.

## The specification's own example is the first case

§4.3 writes the nested ordered lists out element by element — *"item 1 is
incremented to 3"*, *"item 2 is created, set to 0, nested in item 1"* — so the
corpus is transcribed from it rather than derived. That is the strongest a
corpus gets when the answer is a tree walk.
