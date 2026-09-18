# The box tree

The tree layout walks. It is built from the **flattened** tree (`nome.flat`) —
a shadow host lays out as its shadow tree, a `<slot>` as what was assigned to
it — and it is not the same shape as either, because `display` moves things.

`bb boxtree` exits non-zero on any failure. 16 cases.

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

## The three rules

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

## The gate supplies a user-agent sheet, and that is a gap

The initial value of `display` is **`inline`**. Without a user-agent sheet
every element in every one of these documents is an inline box and the whole
corpus tests nothing — which is what the first run of it did.

So the gate supplies `head{display:none}` and
`html,body,div,p{display:block}`, minimal on purpose: what is under test is
the box tree, and a fuller sheet would put HTML's rendering section under test
as well. **nome has no user-agent sheet of its own**, which is a real gap and
not a decision — it is in the roadmap under P3.1, and until it exists every
embedder supplies one or gets a document where `<head>` renders.

## What it does not cover

- **Block-in-inline splitting.** An inline box containing a block-level one
  has to be *split* around it, which is the hardest rule in box tree
  construction and is not here. Named in the roadmap.
- **Tables.** The internal table displays parse and are carried, and nothing
  builds the anonymous table boxes CSS Tables requires.
- **Replaced elements and the unusual-elements list** — `<br>`, `<img>`,
  form controls.
- **Markers.** `list-item` is carried as a flag and generates no marker box.
