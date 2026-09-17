# The cascade

CSS Cascading and Inheritance 4 §6.1 is a six-step sort, and the whole of this
corpus is the claim that nome's single forward pass over a candidate arena
answers what that sort would. There is no vendorable corpus for it — the WPT
cascade tests are written against `getComputedStyle`, which needs the computed
value machinery this item does not have yet — so these are transcribed from the
specification's own steps, one case per step and one per way a step can be got
wrong. Weaker evidence than a standards corpus, and meant to read as such.

A case is a document, a list of stylesheets each with an origin and an
encapsulation context, one element named by `id`, and what each named property
should end up as.

```json
{ "name": "important beats specificity",
  "html": "<p id=t class=c>",
  "sheets": [{ "css": "p.c { color: red } p { color: blue !important }",
               "origin": "author", "ctx": 0 }],
  "on": "t", "want": { "color": "blue" } }
```

`bb cascade` exits non-zero on any failure. 23 cases, 24 assertions.

**What it prints is the winning declaration's value**, read back out of the
sheet the winner names. A winner reported as a row index would be a test of the
harness's bookkeeping; a value is a test of the cascade.

## The steps, and which case is each one

The first four steps of §6.1 — origin and importance, context, specificity and
order of appearance — pack into an integer, and the corpus is mostly the claim
that packing them did not lose an ordering.

| step | the case |
| --- | --- |
| origin | `author beats user`, `normal author beats normal ua` |
| importance **reverses** the origins | `important user beats important author`, `important ua beats important author` |
| importance outranks everything below it | `important author beats normal author however specific` |
| encapsulation context | `a normal outer context wins`, `an important inner context wins` |
| specificity | `specificity beats order`, and `…the other way round` |
| order of appearance | `order breaks a specificity tie`, `the last of two identical wins`, `later in the same block wins` |

The two origin rows are written twice over, `author beats user` and
`author beats user whatever the order`, because an implementation that sorted
by nothing but the row index would pass the first one and fail the second.

`a normal outer context wins` and `an important inner context wins` are the
pair: SPEC follows §6.1 in reversing the context comparison for important
declarations, exactly as importance reverses the origins, so a single
comparison that did not flip would answer one of those two rows wrongly. Both
were seen red against a rank that omits the flip.

## Specificity is the *matching* member's

`a selector list takes the matching member's specificity` and
`and not the other member's` are one question asked from both sides. A rule
written `#other, p { … }` applies to a `<p>` with the specificity of `p`, not
of `#other` — §6.1 is about the selector that matched, and a rule is a list of
selectors, so an implementation that takes the whole rule's highest
specificity gets one of those two rows wrong whichever way it leans.

## What is not a candidate

`an invalid declaration never applies` and
`a declaration for an unknown property never applies` are the boundary with
D175: validity is decided by a pass over the parsed sheet, before anything is
cascaded, so a declaration whose value its property cannot take is not a
candidate at all. The harness therefore prunes each sheet with `values/check-sheet`
before collecting from it — and the invalid-declaration case is what says the
pruning is load-bearing rather than decoration, because without it the invalid
declaration is the later one and wins.

## Ties

`the last of two identical wins` is the tie rule, and it is the one mutation
that has to be written by hand to defeat: every question the forward walk asks
has the later candidate on the left, so the answer on an exact tie is what
decides. Making the comparison answer "no" on a tie turns that row red and
nothing else, which is how it was checked.

## What it does not cover

- **`@layer`**, which is step 5 and sits between specificity and order. Nothing
  parses `@layer` yet; the rank has no room reserved for it and will need
  widening rather than extending.
- **The inline `style` attribute**, which §6.1 treats as its own tier above
  every author rule. The rank carries the bit; nothing yet supplies it, because
  no code path parses a `style` attribute into declarations.
- **Transitions and animations**, which are origins in their own right.
- **`inherit`, `initial`, `unset` and `revert`**, which are the step *after*
  this one: the cascade names a winning declaration, and turning that into a
  value is P2.18's.
- **Multi-sheet order**, in the sense of where a `<link>`'s sheet sits relative
  to a `<style>`'s. The corpus fixes it by listing the sheets in an order; what
  a document's order actually is belongs to the resolve stage.
