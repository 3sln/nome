# The box tree

The tree layout walks. It is built from the **flattened** tree (`nome.flat`) —
a shadow host lays out as its shadow tree, a `<slot>` as what was assigned to
it — and it is not the same shape as either, because `display` moves things.

`bb boxtree` exits non-zero on any failure. 25 cases.

A row is written as `name[child|child]`, terse on purpose: what is under test
is the **shape**, and a notation long enough to read as prose would be long
enough to hide a shape in.

```json
{ "name": "mixed children grow one anonymous block per run",
  "html": "<div>a<span>b</span>c<p>P</p>d</div>", "css": "",
  "want": "html[body[div[anon['a'|span['b']|'c']|p['P']|anon['d']]]]" }
```

## `display` is a pair

CSS Display 3 makes a display value an **outer** type — how the box takes part
in its parent's formatting context — and an **inner** type — what context it
establishes for its own children. `inline-block` is `inline flow-root`;
`flex` is `block flex`. The single keywords are shorthands and the spec says
which pair each is.

That is not pedantry. Every rule here is about one half and almost none is
about both: whether an element needs an anonymous block around its inline
siblings is a question about **outer**; whether its children can be
block-level is a question about **inner**. A parser answering `inline-block`
as one code would make every rule ask about a list of keywords instead of a
field.

`none` and `contents` are neither, and they are the two that change the
**tree** rather than the box. They get a kind of their own, because asking "is
this inline?" of something with no box is a question with no answer.

## The first three rules

| case | what it says |
| --- | --- |
| `display none removes the element` | and `and everything under it` — the subtree is not visited |
| `display contents removes the box and keeps the children` | so a box's parent may be an element's *grandparent* |
| `contents nested twice` | and it composes |
| `mixed children grow one anonymous block per run` | one box per **run**, not per child |
| `a run before a block` / `a run after a block` | either end |
| `an inline child of a block is not wrapped alone` | no block sibling, no anonymous box — a block container whose children are all inline *is* an inline formatting context |
| `a block made inline joins the inline run` | which is the same rule seen from the other side |
| `an inline made block splits the run` | and so is this |
| `contents on an element with mixed children` | the two rules composed: the children take their parent's place and *then* the runs are found |
| `the root is blockified` | CSS Display 3 — there is no formatting context above the root for an inline to take part in |

Four mutations, each killed by named rows: `none` generating a box loses five,
`contents` generating one loses three, `inline-block` being block-outside
loses one, and one anonymous box per child instead of per run loses two.

## HTML's user-agent sheet, which this gate used to stand in for

The initial value of `display` is **`inline`**, so without a user-agent sheet
every element in every one of these documents is an inline box and the whole
corpus tests nothing — which is what the first run of it did. The gate
supplied four rules of its own for a while; `NewConfig` now carries HTML's
rendering section and the gate asks for nothing.

**No row moved when the real sheet replaced the stand-in**, and that is worth
a sentence: the stand-in said `html, body, div, p { display: block }` and
`head { display: none }`, and HTML's sheet says both among four hundred other
things. A row that moved would have meant the stand-in was wrong, not that
the sheet is. See `test/ua/`.

## Block-in-inline, which is the fourth rule

CSS2 §9.2.1.1: *when an inline box contains an in-flow block-level box, the
inline box (and its inline ancestors within the same line box) is broken
around the block-level box (and any block-level siblings that are consecutive
or separated only by collapsible whitespace and/or out-of-flow elements),
splitting the inline box into two boxes (even if either side is empty), one on
each side of the block-level box(es).*

So **one element becomes several boxes**, and the notation has to say so: a
continuation fragment gets a prime. Without it `span[…] p[…] span[…]` reads as
two sibling spans, which is a different tree from one span broken around a
block.

The spec's own example, `<div>a<span>b<p>c</p>d</span>e</div>`:

```
html[body[div[anon['a'|span['b']]|p['c']|anon[span'['d']|'e']]]]
```

| row | what it says |
| --- | --- |
| `CSS2 9.2.1.1's own example` | the shape above |
| `even if either side is empty` | `<span><p>c</p></span>` is two empty fragments with the block between them, which is what the spec asks for in those words |
| `a trailing block still owes a fragment on its far side` | and a leading one on its near side |
| `the inline ANCESTORS break with it` | `<span>a<em>b<p/>d</em>e</span>` breaks both, which falls out of the split being recursive rather than being written twice |
| `consecutive blocks are one group and one break` | a break between two of them would make a fragment nothing asked for |
| `two groups apart are two breaks and three fragments` | so "two boxes" is the rule for one group and not a cap |
| `an inline-block is not broken` | its inner type is `flow-root`, so it **is** a block container and the block is an ordinary child with anonymous siblings |
| `an inline with no block inside is one box` | and gets no anonymous child either — an inline box's children are an inline formatting context by construction |

Five mutations, each killed by named rows: nothing splitting loses eight, an
`inline-block` splitting loses one, no fragment on the far side of a trailing
block loses three, a break between consecutive blocks loses one, and a
fragment that does not record its split loses eight.

**`bf-split` is an index and not a flag.** It holds the first fragment's box
index, so the first fragment holds its own — which answers two questions
layout actually asks. A border on a split inline is open at the end of the
first fragment and open at the start of the second, which needs to know *which
end*; a percentage resolved against the inline needs to know the fragments are
one box. `bf-el` can answer neither, because two sibling `<span>`s share an
element only when the document repeated it.

## What it does not cover

- **Collapsible whitespace between blocks.** §9.2.1.1 says the break spans
  block siblings *separated only by collapsible whitespace*, and nome does
  not collapse whitespace yet — the text box is still there, so
  `<span>a<p/> <p/>b</span>` gets an anonymous block holding one space
  between the two blocks. P3.7 is text segmentation; the row is not in the
  corpus because it would be recording the gap as the answer.
- **Out-of-flow.** §9.2.1.1 says *in-flow* block-level, and the parenthetical
  lets out-of-flow elements separate a group. `bf-outer` does not record
  out-of-flow, because nothing in the box tree reads `float` or `position`
  yet, so every block-level box here is in flow.
- **Tables.** The internal table displays parse and are carried, and nothing
  builds the anonymous table boxes CSS Tables requires.
- **Replaced elements and the unusual-elements list** — `<br>`, `<img>`,
  form controls.
- **Markers.** `list-item` is carried as a flag and generates no marker box.
