# The embedder-facing API

SPEC §8, in Go:

```go
eng := nome.New(cfg)
doc := eng.Expand(source)     // stage 0 + stage 1 -- no I/O
doc.Resolve(eng)              // the resolve phase -- every URL fetched
doc.Value(el, "color")        // what the cascade decided
text := doc.Marshal()         // SPEC §9.1's bundle
```

`bb engine` exits non-zero on any failure. 152 checks.

## The resolve phase

`Expand` may not fetch — SPEC §2.1 says stage 1 opens nothing and reads
nothing — so a `<link rel=stylesheet>` cannot become a stylesheet while the
document is being expanded. But **the order it takes in the cascade is stage
1's** and cannot be recovered later: a `<link>` before a `<style>` beats it on
order of appearance, and once expansion is over there is nothing left that
says where it would have gone. So the walk puts an *empty sheet* in the
`<link>`'s place and `Resolve` fills it.

| case | what it says |
| --- | --- |
| `Expand does not fetch, so a linked sheet is not there yet` | stage 1 did no I/O |
| `and the inline sheet still applies` | the placeholder contributes nothing |
| `the resolve phase loads it` | and answers how many |
| `and what it declared is in the cascade` | the cascade runs again |
| `and the \`<style>\` after it still wins on order` | the order is the document's |
| `and a \`<link>\` after a \`<style>\` wins for the same reason` | the other way round |
| `two links to one URL are two sheets` | and |
| `and the resolver was called once` | SPEC §5.3 rule 7, counted rather than trusted |
| `a link that does not resolve loads nothing` | and |
| `and the document renders without it` | which is the safe direction for a print engine |
| `a \`<base href>\` is what a link resolves against` | the other half of `bb docurl` |
| `a link that is not a stylesheet is not one` | `rel` is a case-insensitive list |

### `@import`

The other way a stylesheet names a stylesheet, and two things about it are
decided by where the rules *go*. CSS says an `@import`'s rules act as though
written where the `@import` is, and an `@import` may only precede its sheet's
other rules — so the imported sheet comes **before** the sheet that named it,
and the importing sheet therefore wins every tie. Order of appearance is the
position in the sheet list, so "before" is a splice and not a rule.

| case | what it says |
| --- | --- |
| `an @import is followed` | three sheets from one `<link>` |
| `and the importing sheet's own rules win the tie` | because the import goes first |
| `what an import declares and the importer does not is there` | |
| `and so is what an import's import declares` | an import may import |
| `a cycle of imports terminates` | `a.css` importing itself is legal CSS to *write* |
| `and the resolver saw the URL once` | rule 7's cache is what terminates it |

All three spellings are read — `@import "a.css"`, `@import url(a.css)` and
`@import url("a.css")`, the last being a *function* token with a string inside
it, because a quoted url is not a url token at all.

**A cycle is ignored, not bounded.** A sheet carries the chain of resolved
URLs it was reached through, and an `@import` naming one already in it is not
performed — which is CSS's own rule. A limit on how many sheets a document may
have would stop `a.css` importing itself at the wrong place, for the wrong
reason, and with a number somebody had to choose.

### `supports()` and a media list, which are opposite kinds of condition

A `supports()` is **static** — what an engine supports does not change between
renders — so a false one means the import is never *performed*: nothing is
fetched and nothing is kept. A media list is **not** static, so it **marks**
rather than prunes, which is D216's rule one level up: the medium is no more a
property of a sheet than of a rule. A sheet whose media list does not match is
fetched, parsed, in the list, in the cascade's order — and applies nothing.

| case | what it says |
| --- | --- |
| `a supports() an engine satisfies performs the import` | |
| `one it does not is never performed` | and |
| `and nothing was fetched for it` | which is the half that makes it different from a media list |
| `a media list that matches lets the import apply` | |
| `one that does not is still LOADED` | and |
| `and applies nothing` | but |
| `but it was fetched, because the medium is not a property of a sheet` | D216 |

**The medium is `print`**, and the gate is what said so: these rows were
written the obvious way round, with `screen` as the one that matches, and the
gate answered the other way. nome is a print engine and its default config
says `print`.

**`supports()` has two grammars.** css-cascade writes it
`supports( [ <supports-condition> | <declaration> ] )`, so
`supports(display: flex)` is a *bare declaration* where
`@supports (display: flex)` is a parenthesised condition. The condition parser
refuses the bare form — correctly, it is not one — so "does not parse" is what
selects the other.

### `@import … layer(name)`

Brings a whole stylesheet into a layer the *importing* sheet declares, which
is one parameter: `ly-scan` gained an `outer`, the layer every top-level rule
of a sheet belongs to. Everything else falls out of it.

| case | what it says |
| --- | --- |
| `an import into a layer loses to the unlayered sheet that named it` | a layer loses to the unlayered, so the import's `red` is behind the importer's `blue` |
| `and the import names the same layer a @layer block does` | one layer, two places |
| `a layer inside an imported sheet is a sub-layer of it` | `@layer inner` inside a sheet imported into `outer` is `outer.inner`, because a layer name is a path |
| `and the rest of the imported sheet is still there` | |
| `layer() with no name is a malformed import and is dropped` | not imported unlayered |

**The cascade runs again at the end**, which is the opposite of what
`AddSheet` does and is right for the same reason `AddSheet` is: a *stage* ends
with the document consistent, and a lone sheet handed to a finished document
does not. Resolving is a stage; adding a sheet is an edit.

**And that found a worse bug than the feature.** Running the cascade twice
appended into the style arena without emptying it, and `sv-find` answers the
*first* row it matches — so a linked sheet could add a property nothing had
declared and be seen, while losing every property the first run had already
decided and be invisible. The gate caught it as
`a <link> after a <style> wins for the same reason` answering `green`: the
linked sheet's `width` had arrived and its `color` had not. That is the worst
shape a staleness bug has, because it half works.

**This is the first thing that looks like a library.** Every other gate reaches
into kin directly and wires the stages itself; this one calls `nome.New` and
`engine.Expand` the way an embedder would — which is the only way to find out
whether the pieces compose. The first two things it found were that they did
not.

## What is in the host layer, and why each thing is there

| | why it cannot be in kin |
| --- | --- |
| the expansion loop | D190 — an expander's answer is HTML and `nome.lang` cannot build a `Blob` from an arena |
| the expander registry | an expander is a func, and a kin tag names one host type per target with no generics |
| the stylesheet walk | per-sheet arenas, which kin cannot hold a collection of (D208) |
| the ports | SPEC §5.2 |

The *order* is still kin's. `xd-next` names the element and `xd-apply` applies
the answer and counts it; this layer never decides which element comes next,
because SPEC §7 depends on that order and four hosts deciding it would be four
chances to differ.

## The two bugs it found

**The registry must be interned into the document's text arena.** A registry
row is a *run in the caller's text arena* — the same one the DOM interns tag
names into — so that comparing a registration against an element compares two
runs and copies nothing. The engine built its registry at construction, into an
arena of its own, where it compared against nothing: every expander was
registered and none was ever reached. It is built per document now.

**The registry comment has to go into the document.** SPEC §2.0.1 makes
staleness a comparison between the registry a document *was* expanded under and
the one in force now, and a document carrying `nome:expanded` annotations with
no registry comment reads as stale — correctly, because nothing says what it
was expanded under. So an engine that annotated without recording re-offered
every element it had just expanded, for ever.

The expansions limit is what caught it: *the expansions limit is 100000 and
this document reached 100001*. That is SPEC §5.5 doing exactly what it is for,
and it is why the mutation that removes the comment fails loudly rather than
hanging — the fourth mutation this session to hit that distinction, and the
first where the bound was already in place.

The comment is **prepended to the source** rather than spliced into the tree,
because a comment is a node and the parser already builds one correctly — and
because it then travels with the document, which is the whole reason it is a
comment and not a field.

## The checks

| check | what it says |
| --- | --- |
| `a document cascades an inline style sheet` | the stages compose |
| `and answers the initial value for what nothing declared` | |
| `an inherited property reaches down the tree` | |
| `an expander is reached and sees its attributes` | the loop, the registry, and `Context` |
| `a declining expander runs exactly once` | a declined answer is still an expansion (SPEC §2.0.2), which is what stops the fixpoint |
| `a sheet added after the cascade does not retroactively apply` | a `Document` is a value; this is written down rather than hidden |
| `a document round trips` / `…keeps the cascade's answers` | the bundle through the public API |
| `a bundle this build cannot read is refused` | |
| `an engine holds the config it was built from` | and `an expander added after it is not in it` |
| `the recorded token is the one the engine was built with` | the one thing a shared config slice would corrupt — the func is shielded by the engine's own map, the token is not, and it reaches the document through the registry comment |

### Images

SPEC §2.1 asks the resolve phase to leave stage 2 with everything it needs,
and the temptation is to read that as "decode every image". Stage 2 does not
need the pixels — a replaced element is *sized* from its intrinsic dimensions,
and the decode is the painter's. So a fetched image becomes a width, a height
and a kind.

| case | what it says |
| --- | --- |
| `the resolve phase reads an image's header` | two `<img>`s, two headers |
| `a PNG's intrinsic size` | out of the IHDR |
| `and a JPEG's` | out of the frame header — **height before width**, which §B.2.2 says and nobody remembers |
| `two images at one URL are read once` | SPEC §5.3 rule 7, counted |
| `and both know their size` | |
| `bytes that are not an image are not a size` | a different answer from never fetched |
| `and an image that does not resolve is not fetched twice` | |

The fixtures are the smallest PNG and JPEG with a readable header — a
signature and an IHDR, a SOI and a frame — because what is under test is the
reader's arithmetic and a real picture would only add bytes nothing looks at.

### An image travels with it too

SPEC §9.1 names them in the same breath as the faces — "a bundle carrying
parsed faces and encoded images" — and its first promise requires it: a
`Document` opens nothing and reads nothing, so one that kept only the
intrinsic size would have to *fetch* again to paint. D493 still holds — the
resolve phase reads the header and not the pixels, and nothing here decodes —
but reading the header is not a reason to throw the bytes away.

| case | what it says |
| --- | --- |
| `an image survives the round trip` | two `<img>`s at one URL |
| `and it was a real answer to survive` | |
| `and two elements at one URL are still one image` | SPEC §5.3 rule 7, through the bundle |
| `a value's image survives too` | a `background-image`, the other map |
| `and that was a real answer as well` | |
| `and the encoded bytes came with it` | |
| `and there were bytes to come` | |

**The sharing is the row worth having.** Rule 7 makes two elements at one URL
one `Image`, and a round trip that handed each its own copy would undo it
*invisibly* — both copies hold the same numbers, so no comparison of sizes can
tell the two apart. `SameImage` exists for that row and asks about identity
rather than equality.

So the images are written once each and the places point at them, rather than
being inlined per place. The places are six-cell rows — which kind of place,
the element, the property and index for a value, the image, the density —
emitted in a **sorted** order, because a map has none and a bundle that
changed between two marshals of one document would fail the round trip for a
reason that had nothing to do with images.

Unlike `sc-metrics`, the intrinsic size *is* carried even though it is
derivable from the bytes: it is two integers beside a hundred kilobytes, and
re-deriving it would mean running the header readers at load time to answer a
question the writer had already answered.

Five mutations, all red: the images not travelling (which the reader catches
as an inconsistent bundle rather than as a missing one), each place given its
own copy, the bytes left behind, a value's image not written, and the
intrinsic size dropped.

### A face travels with the document

SPEC §5 asks for it so that a serialized document renders on a machine that
does not have the font — and re-deriving a face would mean fetching its `src`
again, which is exactly what that machine may not be able to do. So the bytes
are restored rather than re-derived, and beside them travels what the **rule**
said: the family it was declared under and the container it arrived in.
Neither half is in the other. A font names itself in `name` and a page may
declare it under any family it likes; the container is unwrapped by the time
the bytes are here and is unrecoverable from them.

`sc-metrics` is deliberately *not* written. Every number in it is derivable
from the bytes beside it, and a bundle that carried both could contradict
itself.

| case | what it says |
| --- | --- |
| `a face survives the round trip` | family, units-per-em and container |
| `and so do its bytes` | length and a rolling sum |
| `and there were two of them to survive` | |

The face list is compared against the **original's**, not against a
re-serialization: two bundles that both dropped every face would agree with
each other perfectly. The third row is there for the same reason — an engine
that made no faces at all would satisfy the first two by agreeing with itself
about nothing. Dropping the face sections from `Marshal` reddens all three.

### `font-display`, which is inert

All five values name points on a **timeline** — a block period, a swap
period, a failure period — and nome has no timeline: every source is fetched
before the resolve phase ends, and nothing paints until it has. So the
descriptor is read by nothing, and these three rows are what "degenerate"
means stated as something that can be *measured* rather than asserted.

| case | what it says |
| --- | --- |
| `a `font-display` changes neither the face nor the fetch` | before the `src` and after it |
| `the five `font-display` values are one answer` | inert against *absent* is not the same claim as inert against every other spelling |
| `a `block` face that never arrives still falls back` | and one that does arrive is still a face |

The hazard an unread descriptor carries is not that it is read wrongly but
that a walk **stops** at it — a reader that gave up on the first name it did
not know would lose the `src` that came after — which is why the first row
puts it on both sides of the `src`.

Each row writes its answer **out**. Comparing a rule that has the descriptor
against the same rule without it would compare two runs of one engine, and
two runs of one engine agree with each other whatever the engine does: the
first draft of that row did exactly this, and it stayed green under the very
mutation — making `descriptorOf` stop at the first name it does not match —
that reddens the other seven font rows. Written out, all three redden.

## `ctx.acquire` and the Provider

SPEC §2.0.2's dependency injection for expanders: what lets a component expand
itself from something it could not otherwise reach — a data source, a
configuration value, a translation catalogue. `key` is a string; `options` and
the thing handed back are **opaque to nome**, which carries them and never
looks inside.

SPEC §2.0.3 makes this continuation-passing in the binding an expander is
written against, because JavaScript cannot block on a promise. In Go the host
blocks on its own future and the core never knows, so `k` is invoked inline and
it reads as an ordinary call — which is what §2.0.3 says the Rust, Go, Java and
C# bindings do.

| case | what it says |
| --- | --- |
| `an expander reaches the provider` | |
| `and the key and options arrive as given` | opaque, and unchanged |
| `every acquisition is released in reverse order` | |
| `a released thing is not released again by the sweep` | a second release is a no-op, not an error |
| `with no provider an acquire answers nothing, and is not an error` | |
| `a run that ends in an error still releases` | |

**Reverse order is the row that needed care.** Two acquisitions released in the
order they were made would pass any test that only counted them, so the
provider *records what it was asked* and the row compares the whole sequence.
Reverse because an acquisition made while another was held may depend on it,
exactly as a stack of defers does.

**Release-on-error is the half that makes it a lifecycle** rather than a
convention, so the sweep is deferred rather than called after the loop. An
expander that panics is the only error a run has here.

Six mutations, all red: releasing in acquisition order, a second release
reaching the provider, an early release being swept again, nothing released at
all, the sweep skipped on an error, and the options not passed through.

`Release` compares things with an equality that **cannot panic**: a thing is
opaque, so it may be of a type Go refuses to compare — a slice or a map — and
`==` on two of those is a runtime panic rather than a false. For those the
identity of the underlying object is the only answer there is. That is not the
address-dependent behaviour SPEC §7 forbids: that rule is about nome's
*output*, and which release call matches which acquisition changes nothing
emitted. The end-of-run sweep is ordered by acquisition, never by address.

## `ctx.expand`, `ctx.live` and the disconnection result

SPEC §2.0.2 hands `ctx.expand`'s continuation a **result, not a value**:
`{ outcome, state, live }`. The interesting answer is often that the *caller*
is gone.

| case | what it says |
| --- | --- |
| `` `ctx.expand` forces a sibling and answers its state `` | run to completion before the requester resumes |
| `the outcomes tell already-expanded, no-expander and not-custom apart` | |
| `an element its parent orphaned never runs` | |
| `and one the parent kept does run` | so the row above is not passing vacuously |
| `` `ctx.live` is true for an element still in the tree `` | |
| `a cycle is refused and names the path` | |

**Absent is not empty** in the state, which the annotation is already careful
about: an expander that recorded nothing and one that recorded the empty
string are different facts, so `HasState` is the first and the string alone
cannot say.

**A cycle is not an outcome.** SPEC lists four and stops there, and the
section above it says why — a cycle "is refused with an error naming every
element on the path", not broken and not quietly answered. A fifth outcome
would have made it a value an expander could ignore, and letting it answer
`already-expanded` would be precisely the "absent" SPEC rules out: either
makes the output depend on which element the traversal reached first. So it
raises, carrying the path, the way a limit breach does. kin detects and the
host words it.

### Two guards that cannot be killed, and why that is the design working

Eight mutations, six red: a cycle not refused, `not-custom` not told apart,
`no-expander` reading as `already-expanded`, the callee not forced, the state
not read back, and the parent's rewrite not detaching (that last one in kin,
which is what proves the orphan row is not vacuous).

Two stayed green, and for one structural reason: **`live: false` is
unreachable**. An expander can only be orphaned by an ancestor rewriting its
children, the walk always takes the outermost pending element first, and it
restarts from the root — so by the time a descendant is reached, every pending
ancestor has already run, and a descendant an ancestor dropped is no longer
anywhere the walk can go. No expander ever runs while disconnected.

That is not a gap in the corpus. It is what SPEC designed the ordering to
achieve, in its own words: "outermost-first makes that nearly unreachable,
which is most of why the order is specified." So discarding a disconnected
expander's answer, and re-asking `live` after an expansion rather than before,
are guards against a state the ordering rules out — kept because SPEC states
the rule independently of the ordering that makes it moot, and because an
ordering is a thing that can change. They are recorded as unkillable rather
than deleted or claimed as covered.

## `ctx.state` and `ctx.resource`

The last two of SPEC §2.0.2's ten context operations.

| case | what it says |
| --- | --- |
| `` `ctx.state` forces the callee and answers what it recorded `` | |
| `and a callee that recorded nothing is not one that recorded ""` | |
| `` `ctx.resource` resolves against the document's base `` | and a missing one answers nothing |
| `and the resolver saw the resolved URL` | |

**`ctx.state` forces**, which is what makes it different from reading the
annotation: a component asking a sibling what it decided wants the decision,
not whichever of the two the walk happened to reach first. The asker is
written *before* the callee in the corpus, so a read that did not force would
find nothing.

**An expander performs no I/O of its own**, which is SPEC §2.0.2's fourth
point: anything it needs comes through the context "so that caching and
determinism hold". An expander that opened a file itself would be outside
both. `Get` takes a reference and resolves it against the base the registry
was built with, so `Resource` hands it the reference rather than resolving
first — the same work done twice would be a second place that could disagree
with the registry about what rule 3 means.

### Absent is not empty, and the length could not say so

`write-expanded` is careful that an expander which recorded **nothing** and
one which recorded the **empty string** are different facts: the first writes
the marker alone, the second writes the marker, a space and nothing. The
reader could not recover that. `payload-len` answers 0 to both — correctly,
because a payload of length zero is exactly what the second one has — so the
length was never able to carry the difference, and the host read every
state-less annotation as an empty state.

The span is where it lives: one more than the marker is the space, and a space
is only written when there is something to separate. `annot/has-payload` is
that question, and the row is what found the gap.

Five mutations, four red: absent and empty made one answer, `has-payload`
answering the length instead, `ctx.state` reading without forcing, and a
failed fetch answering bytes anyway. The fifth — not resolving a reference
against the base — stayed green and was right to: it showed the resolution was
being done *twice*, once here and once in `Get`, so the call here is gone and
the registry owns rule 3 alone.

## `:defined` and the registry comment

| case | what it says |
| --- | --- |
| `a registered custom element is `:defined`` | |
| `and one nothing registered is not` | absence is meaningful |
| `a plain element is defined whatever is registered` | and presence is too |
| `a tag the document records is `:defined` to an engine that has none` | the union |
| `and one neither of them names is still not` | |
| `two registry comments are refused, naming both` | not a silent first-wins |

**The cascade used to be handed an empty registry.** Every custom element
answered undefined however it was registered, so
`x-card:not(:defined) { visibility: hidden }` hid a card the engine had just
expanded — the exact opposite of what SPEC §2.0.1 calls the whole point of the
idiom. Nothing gated it because nothing asked; the rows above are the asking.
Putting the empty arena back reddens two of them.

**The list is unioned with what the reading engine has registered**, and both
halves matter in opposite directions. Without the engine's, a tag it
registered and expanded reads undefined. Without the document's, a tag some
earlier pass defined stops being defined when a second engine that has no
expander for it reads the document — and since absence is meaningful, that is
a visible change in rendering rather than a detail.

**The union is not what decides whether to expand.** SPEC §2.0.1: where
nothing is registered for a tag there is nothing to compare against, so the
element is *skipped* and the document is trusted. A union feeding that
decision would have nome claim to expand tags it holds no expander for, so the
staleness comparison is handed the two registries separately.

That is also why one guard inside `reg-union` cannot be killed: it skips a
name already present so that a recorded token cannot overwrite a registered
one, and the only caller asks for `:defined`, which reads names and never
tokens. It is kept because a union is the obvious thing to reach for the day
something else needs one, and a union that silently aged every expansion would
be a bad thing to discover then.

**Two registry comments is an error naming both.** `annot/count-registry` was
written for this, with a comment saying so, and nothing called it — a
first-wins rule would make such a document mean whichever comment was written
earlier, silently. Two of them is two engines disagreeing about what the
document was expanded under, and there is no answer to pick.

## Staleness, end to end

SPEC §2.0.1 is entirely about this, and nothing had ever asked the assembled
engine.

| case | what it says |
| --- | --- |
| `a document whose recorded token matches is not re-expanded` | |
| `and one whose token differs is` | |
| `a recorded no-token against a registered token is stale` | no token is a token value |
| `and a recorded token against a registered no-token is too` | both directions |
| `the engine's record replaces the document's, and there is one` | |

**It had never fired.** `Expand` prepends the engine's own registry comment to
the source, and the driver read `was` — "what the document says it was
expanded under" — back out of the *first* registry comment, which is the one
it had just prepended. So `was` equalled `reg`, every token matched itself,
and no element was ever stale. `bb annot` gates `decide`'s table against
registries it builds itself and is right about every row; the engine gate had
no row at the seam.

So the document's own record is read *before* the engine's replaces it, and
the engine's comment is the only one left. Leaving both would make every
re-expansion produce a document SPEC calls an error — which this engine did
for exactly one commit.

**And the run rewrites the record as it goes.** Without that the fixpoint
never ends: `decide` compares the document's recorded token against the
registered one, the token is document-global rather than per element (SPEC
says why), and an element this run has just expanded is indistinguishable from
one an older run left. The expansion budget is what says so — 100001
expansions of one element, which is D225's symptom exactly.

Four mutations, all fatal, and three of them by *panic* rather than a red row:
reading `was` from the engine's comment, not rewriting the record, and
recording a tag without its token all end in the expansion budget or the
two-comment refusal. That is worth noticing — this mechanism is load-bearing
enough that breaking it does not change an answer, it stops termination. The
fourth, leaving the document's record in place, reddens one row cleanly.

## The medium the engine describes

`nome.media` knows thirty-eight features. The host was describing **four** —
width, height, device-width, device-height — and filling the rest with zero.

**Zero is a value, and absent is −1.** `media/feature-truth` says so in as many
words: *a medium with no value for a feature answers −1, and every test against
it is false rather than unknown.* Filling with zero gave a different wrong
answer per kind — a keyword feature answered the spec's **first alternative**,
so `(orientation: portrait)` was true on a landscape page; a boolean answered
false, so `(color)` said a colour engine was monochrome; a length answered a
zero-width device.

| case | what it says |
| --- | --- |
| `the medium's width and height are the config's` | |
| `and nome is a print medium` | |
| `orientation follows the viewport` | derived, not defaulted |
| `and so does the aspect ratio` | |
| `the resolution is the config's device pixel ratio` | |
| `a colour engine is not monochrome` | |
| `and it runs no script` | |
| `a page is paged` | `overflow-block` |
| `a feature nome cannot answer is absent rather than zero` | |

**One config value, one answer.** `DevicePixelRatio` is what `srcset` and
`image-set()` choose against, and `(resolution)` had disagreed with them: a
two-times config picked the 2× image *and* answered false to
`(min-resolution: 2dppx)` — one number contradicting itself in one document.

**And the two count it differently**, which is the part to get right. `srcset`
holds a density at a millionth; `media/res-dppx` reads one in 1024ths of a dot
per pixel. Handing `srcset`'s across unchanged makes a two-times device answer
two *thousand* dots per pixel and every `min-resolution` query true — which is
what the first fix did, and what the `3dppx` half of that row caught.

**A ratio is a quotient, not a pair**, for the reason `ratio-at` gives:
cross-multiplying two ratios at any useful scale does not fit an i32. Computed
in int64 and narrowed once, because 800px at a sixty-fourth times a million is
eleven digits.

**A keyword is named, not numbered.** A medium supplies a keyword by its
position in the spec's own list, which is what keeps the word from being
spelled on both sides — but a position typed in the host would drift the moment
webref reordered an alternative, silently. `media/keyword-code` takes the name.

`scan` and `display-mode` are left **absent** deliberately: `scan` applies to
tv and nome is not one, `display-mode` is a web app manifest's answer. Absent
is the right answer for both, and it is the example `feature-truth`'s own
comment uses.

Six mutations, all red: absent made zero again, the density not converted,
orientation fixed at portrait, the ratio stored as a pair, a colour engine
claiming monochrome, and `scripting` left absent.

## Quirks mode

HTML's rendering section makes five blocks of CSS conditional on the
document's quirks mode, and `kin/scripts/uasheet.py` had been classifying and
declining them because "nothing downstream can ask it". `nome.tree` decides
quirks mode while parsing and writes it into `st-doc-quirks` — **a cell in the
parser state arena**, which every caller handed `Build` fresh and then dropped
on the floor. Keeping the arena is the whole of what was missing; no node
field was needed.

| case | what it says |
| --- | --- |
| `a doctype-less document is in quirks mode and a doctype is not` | |
| `the quirks sheet gives a form its bottom margin` | |
| `and a bare list item its inside marker` | |
| `and stops a table inheriting its parent's weight` | the biggest block, seven declarations |
| `and an aligned image its margin` | |

Each row is **the same document twice**, differing only by the doctype, so
what it measures is the sheet and not the markup.

**A second sheet rather than a flag on the first**, because a condition on a
whole block is what a second sheet is: a standards-mode document never sees
these at all, and a quirks-mode one gets them at the same origin after the
sheet they qualify.

**Whether "after" matters is unobservable today**, and that was measured
rather than assumed — moving the quirks sheet above the config's sheets
changes no row, because the five blocks and the sheet they qualify never
declare one property on one element at one specificity. It is written this way
because the quirks blocks are the qualification and order of appearance is
what would decide a collision; the day one collides, a row will have to say
which wins.

Four mutations, three red: the parser state thrown away again, the sheet never
added, the sheet always added. The fourth is the ordering above.

## Presentational hints

Six more blocks the generator had declined, as "an attribute-to-declaration
mapping per element and not a stylesheet at all". **Every one of them is a
stylesheet** — `pre[wrap]`, `br[clear=left i]`, `table[align=right i]`,
ordinary attribute selectors nome's matcher already handles. What made them
different was the **cascade position**, not the mechanism.

HTML says where: *"the author-level zero-specificity presentational hints part
of the CSS cascade"*. Both halves are expressible in CSS. Author-level is an
origin the cascade already has; zero-specificity is `:where()`, which takes
nothing — that being the whole point of it. So the generator wraps every hint
selector in `:where(…)` and the host adds the sheet at the author origin
*before* any author sheet. No cascade machinery.

| case | what it says |
| --- | --- |
| `an attribute that is a presentational hint applies` | four of the six blocks |
| `and an author rule beats it` | |
| `and so does an author rule of specificity zero` | losing on order, not only on specificity |
| `a hint outranks a user sheet, which a UA-origin one would not` | |
| `and an element without the attribute is untouched` | |

**The user-sheet row is what pins the origin.** An author rule beats a hint
whether the hint is author-level-zero or sits at the UA origin, so that row
alone does not say which. Normal author beats normal user and normal user
beats normal UA — so a user sheet is the one place the two models disagree,
and it is where the row goes.

**`*{float:none}` is specificity zero too**, which is what makes that row
about *order*: the hint sheet goes in before any author sheet, so a tie
between two zeros falls to the author's.

Four mutations, all red: the sheet never added, the sheet at the UA origin,
the sheet added after the author's, and the selectors left unwrapped.

## The ISO-8859-8 sheet

One block, conditional on the document's character encoding. That encoding is
**visual-order Hebrew**: the bytes are already in display order, so the bidi
algorithm must not reorder them a second time, and the block says so by
overriding it everywhere except in the form controls a user types into.

| case | what it says |
| --- | --- |
| `an ISO-8859-8 document overrides the bidi algorithm` | |
| `and a UTF-8 one keeps the sheet's isolate` | |
| `and a textarea is left alone even there` | not a blanket override |
| `the encoding name is compared without case` | and `visual` is not a match |

**The encoding is the embedder's to state.** By the time a document reaches
`Expand` it is already text — nome never sees the bytes, so it cannot sniff a
`<meta charset>` or a BOM. `Config.Encoding` is where the embedder says what
it decoded from, and nothing else reads it.

**The canonical name and not a label.** The Encoding Standard gives this
encoding half a dozen labels — `visual`, `iso-ir-138`, `csiso88598e` — and
resolving one to another is a table that belongs with whoever decoded the
bytes. So `visual` is deliberately *not* a match, and a row says so.

**And the order here is load-bearing**, unlike the quirks sheet's. `p` is
`unicode-bidi: isolate` in the UA sheet and `bidi-override` in this block, at
equal specificity in one origin — so order is what decides, and moving this
sheet before the one HTML says it follows reddens two rows. The quirks sheet's
position could not be measured because nothing collided; this one collides on
the first element in the corpus.

## What it does not cover

- **`project` and `emit`.** Phases 3–6. `Engine` has `Expand` and nothing
  else yet.
- **Ports on the config.** The struct has the medium and the root font size;
  the resource, clock and entropy ports are still package-level in
  `nome/port`, and moving them onto the config is what the remaining P2.23
  work is.
- **`ctx.acquire`** (SPEC §2.0, P2.3's `Provider`), and the disconnection
  result shape.

## Preferred aspect ratios (D1177)

`aspect ratio:` rows read the spec-derived cases in
`test/acceptance/aspectinput/cases.json`. They compare production background
geometry in LayoutUnits, including replaced PNGs, natural/authored ratio
selection, automatic minimums and percentage/flex sizing. The acceptance CDP
observer cross-checks the same authored fixtures against Chrome. Arithmetic,
original failures and verification receipts are in
`docs/research/css-aspect-ratio.md`.
