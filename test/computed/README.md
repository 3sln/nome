# The specified value

The cascade answers *which declaration wins*. That is not yet a value, and CSS
Cascade 5 §7 is the two reasons why: the winner may be a **CSS-wide keyword**,
which is an instruction about where the value comes from rather than a value,
and there may be **no winner at all**, in which case the property either
inherits from the parent or takes its initial value — and which one it does is
a fact about the property.

Both of those are walks up the tree, and this corpus is the claim that they are
the *same* walk. A case is a document, a list of stylesheets each with an origin
and a context, one element, and what each named property's specified value
should be.

```json
{ "name": "unset on an inherited property is inherit",
  "html": "<html><body><div id=a><div id=b><p id=c>t</p></div></div></body></html>",
  "sheets": [{ "css": "#a { color: red } #c { color: unset }",
               "origin": "author", "ctx": 0 }],
  "on": "c", "want": { "color": "red" } }
```

`bb computed` exits non-zero on any failure. 28 cases, 28 assertions.

There is nothing vendorable here for the same reason `test/cascade/README.md`
gives: WPT's inheritance tests read a value back out of a live document through
`getComputedStyle`, and nome has neither a CSSOM nor, yet, a computed value.
So these are transcribed from §7, and are weaker evidence than a standards
corpus.

**What is printed is a declaration or an initial value**, whichever the answer
is — the declaration as the author wrote it, the initial value as the property
table spells it. So a row reads as CSS rather than as a row index, and a
harness that lost track of which sheet a winner came from would not pass by
accident.

## The six moves

Every case is one move of a two-part state: which element, and which origin to
look below.

| the winner is | the move |
| --- | --- |
| nothing | the parent, if the property inherits; else the initial value |
| an ordinary value | stop — this is it |
| `inherit` | the parent, whether the property inherits or not |
| `initial` | stop — the initial value |
| `unset` | `inherit` or `initial`, decided by the property |
| `revert` | the *same* element, below this origin |

`an inherited property with no declaration takes the parent's` and
`inherit takes the parent's` are the same branch in the code, deliberately.
§7.1 says the specified value of an inherited property with no cascaded value
*is* the parent's computed value, so writing them separately would have been
two chances to disagree with each other.

## The two rows that say what `inherit` is not

`inherit works for a property that does not inherit` and
`inherit takes the parent's value, not the nearest ancestor's` are one question
from both sides, and the second one is the one worth reading. With
`#a { width: 3px }` and `#c { width: inherit }`, the answer is **`auto`** — the
initial value. `width` does not inherit, so `#b`'s own specified value is the
initial one, and that is what `#c` inherits. The `3px` on `#a` never reaches it.

That row was written expecting `3px` and was wrong; the code was right. It is
kept because an implementation that searched ancestors for a declaration rather
than reading the parent's resolved value would pass every other row here.

## `revert`

Six rows, and they pin the one thing that makes `revert` different from the
other four keywords: it moves *down an origin* rather than *up the tree*.

| case | what it says |
| --- | --- |
| `revert rolls back to the previous origin` | the move |
| `revert skips the origin it was written in` | including a declaration that would otherwise have won |
| `revert past two origins` | it is the previous origin, not always the UA one |
| `revert with nothing below it inherits` | with nothing to revert to it behaves as `unset` |
| `revert with nothing below it and nothing to inherit is initial` | and the rest of `unset` follows |
| `revert in the ua origin has nothing below it` | the bottom of the stack |
| `revert to a declaration that is itself inherit` | what it rolls back to is a declaration like any other, so the walk re-enters |

`revert` is why the style arena holds **two kinds of row**: the cascade's
winner for an element and property, and each origin's *own* winner. The second
kind exists for nothing else. It is also why the candidate arena now carries
its origin as a field rather than leaving it to be unpacked from the rank — the
rank packs origin and importance into one precedence, and inverting a six-way
mapping on every lookup is a thing that can be got wrong.

**The ceiling is exclusive, and that is what makes the loop terminate.** When
that was mutated to inclusive, the gate did not go red — it *hung*, because
`revert` found its own declaration again and set the ceiling to the same value
forever. A gate that hangs says less than one that fails, so the walk now
checks that the ceiling strictly falls instead of assuming it. With the check
in place the same mutation turns three rows red.

## `revert-layer` is not answered

`revert-layer is not resolved here` expects `?unresolved`, and that is the
honest state rather than a placeholder. `revert-layer` rolls back to a previous
cascade **layer**, which needs the winner per layer; the style arena carries
the winner per **origin**. So `cv-specified` answers a distinct code and a
caller that gets it knows it has a `revert-layer` to handle rather than a value
it can trust. It is listed as open in the roadmap under `@layer`.

Treating it as `unset` instead — the tempting shortcut — turns that row red,
which is the point of having the row.

## What it does not cover

- **The computed value.** This is the *specified* value: a declaration, or a
  property's initial value as a string. Resolving a length to pixels, a
  relative colour to an absolute one, or a keyword to its used form is the
  next step and needs the value layer.
- **Shorthands.** `margin: 1px` does not become four longhands here; nothing
  expands a shorthand yet, and the property table has the longhand lists
  waiting. A case that asked for `margin-top` after `margin: 1px` would fail.
- **Custom properties**, whose inheritance is the same walk but whose
  substitution is P2.18's.
- **`@media` conditions**, which the cascade does not evaluate yet, so a rule
  inside `@media print` is collected as if it applied.
