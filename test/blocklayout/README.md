# Block layout

The first thing in nome that **lays something out**. Every part it needs was
built separately, and none of them knew about each other:

| | |
| --- | --- |
| `nome.cspace` | what the parent offers — the input |
| `nome.fragment` | what a box answers — the output |
| `nome.sizing` | §10.3.3's inline equality |
| `nome.strut` | §8.3.1's collapsing arithmetic |
| `nome.adjoin` | §8.3.1's adjoining relation |
| `nome.lu` | the unit |

`bb blocklayout` exits non-zero on any failure. 104 checks.

## The recursion is the algorithm

A parent's block size depends on its children's, so children are laid out
first and the parent's size follows. That is the same bottom-up order that
makes `nome.fragment` immutable (D254), arrived at from the other end —
nothing here patches a fragment after pushing it, because nothing needs to.

## The thing that was missing: the escaping margin

Working out what it was is most of this module's design.

A box's top margin may collapse with its first child's and end up **above** the
box's own border edge. So the box's own layout cannot place it, and its caller
has to know what came out. That is not a fragment field — a fragment holds
what **paint** needs, and an escaping margin is what the **caller's layout**
needs, consumed immediately and never looked at again.

So it lives in a third arena of layout's own, `results`, one row per fragment
in the same order:

| field | |
| --- | --- |
| `br-margin-start` | the collapsed margin above this fragment's block-start border edge |
| `br-margin-end` | the one below its block-end edge |
| `br-through` | whether the two are adjoining to each other |

## Three struts, and the first two are not one

`ostart` holds what escapes above, `oend` what escapes below, `inner` what sits
between two children.

The first version used **one** outer strut for both, and a leaf with
`margin-top: 20px` told its parent it had 20px above *and* below. The gate
caught it as a parent 20px too tall.

## The two margins are always reported separately

Even when the box collapses through and they *are* adjoining to each other.
Merging them loses the top one, and §8.3.1 needs it:

> Otherwise … the position of the element's top border edge is the same as it
> would have been if the element had a non-zero bottom border.

With a non-zero bottom border the box would not collapse through, so its **top
margin alone** separates it from what came before. The second version of this
module merged the two and placed collapsed-through boxes one collapsed margin
too low; the gate caught that too.

**Nothing is lost by not merging**, because a strut's fold is a max and a min:
appending both margins to the caller's strut gives exactly what appending their
collapsed value would. So the caller positions with the start margin and
continues with both, and `br-through` is only what tells it to do that.

## §10.6.3's four cases, in order

> the distance from its top content edge to the **first applicable** of the
> following

First applicable is the rule, not whichever fits. Case 1 is the bottom of the
last line box and is P3.11's; this implements 2, 3 and 4:

| case | when | measures to |
| --- | --- | --- |
| 2 | the last child's bottom margin does **not** collapse with the box's own | that margin's bottom edge |
| 3 | it does | the last child's bottom **border** edge |
| 4 | no in-flow children | zero |

Case 3 is where collapsed-through children are skipped: `lastborder` is set
only by children that did not collapse through, so a box all of whose children
collapsed through leaves it unset, which *is* case 4.

The border box is what a fragment holds, so the two block edges are added back
at the end — §10.6.3 measures the **content** height.

## The fixture that was wrong about the root

Three fixtures marked the box under test as the root element's box and then
expected its child's margin to escape. §8.3.1's very first exception forbids
it: **margins of the root element's box do not collapse.** The implementation
was right and the fixtures were wrong.

A box tree can be walked from anywhere — `af-root` is a field rather than a
comparison against index 0 for exactly that reason — so a fixture testing
collapsing simply has no root in it.

## What the hand-computed numbers are for

Everywhere else in this project a corpus that re-derived the implementation
would be a tautology, so the checks are properties. Here the properties are
not enough on their own: margin collapsing has an answer per document, and the
answers are what browsers agree on, so they are written out.

The properties are still here, over every fixture, and they catch what a
fixture set forgets:

- every fragment's block size is **non-negative** — nothing in §10.6.3 can
  produce a negative one, because every case measures a distance downward;
- no child is placed **above** its parent's border edge — margins collapse
  upward *out* of a box, and never pull a child above where the box begins;
- children are in **document order**;
- every box is laid out **once**;
- and **layout is a pure function** — SPEC §7's claim, checked rather than
  asserted: the same input laid out twice writes the same rows, field for
  field.

## What a mutation pass says

Fourteen mutations, all caught, none survived — after three rounds:

| mutation | checks lost of 104 |
| --- | --- |
| the two escaping margins are merged into one | 7 |
| a box reports no escaping top margin | 6 |
| the first child's margin never escapes | 3 |
| every first child's margin escapes | 3 |
| out-of-flow children are laid out too | 4 |
| the escape does not end at the first placed child | 1 |
| a collapsed-through child ignores the strut above it | 1 |
| the strut is not reset after a child is placed | 2 |
| the last child's bottom margin always escapes | 1 |
| §10.6.3 takes case 3 before case 2 | 1 |
| §10.6.3 case 3 measures to the bottom margin edge | 1 |
| a fragment's size is its content box | 1 |
| an `auto` block margin is itself rather than zero | 1 |
| children are offered the border box | 1 |

Eight of the fourteen cost one or two checks, which is what a gate built from
a specification's clauses looks like: each clause decides one configuration,
and the corpus asks about it there. The risk such a gate carries is a
**missing** clause, which is what the properties and the three rounds of
mutation are for.

## What the mutation pass found

Six of fourteen survived the first run — the highest yield of any pass in this
project, on its most intricate module. Five were real gaps and one was
equivalent, and the gaps have a shape worth naming: **every one of them was a
fixture the corpus did not contain**, not a check written wrongly.

| survivor | the fixture that was missing |
| --- | --- |
| the escape never ends at the first placed child | an escaping parent with **two** children |
| out-of-flow children are laid out too | any fixture with a **float** in it |
| the strut is not reset between children | a first child whose **top margin dominates** |
| the last child's margin always escapes | `br-margin-end` checked on a parent **with a bottom edge** |
| children are offered the border box | any fixture with **inline padding** |

Three of those are one sentence each: with a first child whose top margin is
zero, a strut that was never reset still collapses to the right answer; with no
float in any tree, the in-flow test never fires; with no inline padding
anywhere, the content box and the border box are the same number.

### And the last one found a real bug

Adding a fixture with inline padding did not just catch the mutation — it
failed against the unmutated module. A fragment's **block** size was its border
box, because §10.6.3 measures content and `bl-block-size` adds the edges back;
its **inline** size was §10.3.3's answer unchanged, which is the *content*
width. One fragment whose two axes meant different things.

No fixture without inline padding could see it, and every property held: sizes
were non-negative, children were in order and inside their parent, layout was
pure. It took a mutation aimed at something else.

### And a third kind: dead code

After the five gaps were closed, one mutation still survived — removing a
`st-reset` on the inner strut. Not because the corpus was thin, and not
because the mutation was equivalent in the usual sense: **the line was dead.**

There were two resets, one per branch of the child walk. The one in the
*escaping* branch resets a strut that has never been appended to, because
while the run of margins is still escaping the code appends only to `ostart`.
Resetting an empty strut does nothing, ever.

It is gone now, and its absence is the statement: a reader who wonders whether
`inner` needs clearing there can see that nothing put anything in it. The gate
is still 104 of 104 without it, which is what says it was dead.

Three categories of survivor have now turned up in this project, and they want
different responses:

| | what it means | what to do |
| --- | --- | --- |
| a **gap** | the corpus never asked | add the case |
| an **equivalent mutant** | the mutation changed nothing | test the invariant that makes it so |
| **dead code** | the line changed nothing | delete the line |

### The equivalent one

A collapsed-through child advancing the content offset by its own block size
changes nothing, because that size is provably **zero in every branch** of
`bl-block-size`: `aj-through` requires no edges, a zero `min-height` and a
height of zero or `auto`, and if the box has in-flow children they all
collapsed through too, so `lastborder` was never set and §10.6.3 falls to case
4. Replaced with a mutation that places such a child at the content offset
while ignoring the strut above it, which is caught.

## What it does not do

Stated here rather than discovered:

- **No inline content**, so no line boxes — §10.6.3's first case, and P3.11's.
- **No floats**, so no exclusion space and no clearance arriving from
  anywhere. P3.13.
- **No fragmentation**: every fragment comes back complete. P3.14.
- **No out-of-flow children** beyond skipping them, which is what §10.6.3 says
  to do. P3.16.
## `clear`

CSS 2.1 §9.5.2 asking `nome.floats` where a box may begin, and §8.3.1 saying
its margins do not collapse when the answer moved it. The two are **one
decision**, which is why it is made before either strut is appended to.

**Clearance is conditional**, which is the half a simpler implementation
misses: a box may say `clear: left` and get no clearance at all, because no
float reached it — and then its margins collapse exactly as they always would.
So the code compares against the position the box **would have had** rather
than simply moving it.

**That hypothetical position is where the two rules meet.** It includes the
box's own top margin *collapsed with* the run before it — not added to it.
Adding them puts the hypothetical too low, and a float between the two answers
stops clearing. The row that says so puts a float at 550 where the collapsed
answer is 500 and the added one 600; the bug was invisible until a mutation
asked for that row.

**And clearance absorbs the margin.** §9.5.2 inserts clearance *above* the top
margin, so the border edge ends level with the float's bottom and the margin
sits inside the gap. A cleared box is therefore placed where the clearance put
it rather than by the ordinary path, which would add the margin again.

**A preceding sibling is the only shape that can tell the two paths apart** —
without one there is no collapsed run to consume and nothing for the
hypothetical to include. Three mutations were green until that fixture
existed.

Eight mutations, all red: clear never applied, the side ignored, clearance
when nothing is in the way, the run not consumed, the hypothetical ignoring
the strut, the hypothetical ignoring the box's own margin, a cleared box
placed by the ordinary path, and the run and margin added instead of
collapsed.

## What it still does not cover

- **No speculative BFC-offset resolution.** ALGORITHMS.md §2.1 calls it
  unavoidable, and it is — once there are floats. Without them nothing can
  force a guess to be wrong, so `st-copy` still has no caller.
- **No `min-height` or `max-height`** (§10.7), which is why the box model row
  carries a block size and not a range.
