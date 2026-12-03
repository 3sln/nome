# Breaking text inside layout (BA10, P6c step 2): design (D1395)

BA10 in [book-architecture.md](book-architecture.md) §8 and step 2 of
[fixpoint.md](fixpoint.md) §6 ask one thing: break a paragraph's lines when
block layout reaches it, against the floats already placed, instead of in a
text pass that runs before layout and is corrected by rounds. This note is
the design. D1395 lands it as a design only, for the reasons in §6.

## 1. Today's order and what it costs

A projection runs text, then layout, then derives each paragraph's float
bands from where the floats landed (`rd-para-bands`, through D1015's line
windows). If the bands moved, the text runs again and so does layout
(SPEC §2.2.1, `rd-bands-next`). A paragraph is broken against the bands of
the previous round, never against the floats of its own.

- **Rounds.** The stock book takes 7 rounds and a free one at 12, 48 and 192
  chapters (book-architecture.md §3.1). Rounds 2–4 carry the knock-on of the
  first banding. Rounds 5–7 are D1066's self-break class: two or three
  paragraphs whose bands depend on their own page break, pinned to the union
  of their rows (D1069).
- **Price.** Without its float the book settles in two rounds, and costs
  22–24% fewer instructions (Go and Rust, D1337's ablation). BA5 (D1347)
  made rounds past the first reuse clean forced-break segments, and D1071
  replays clean paragraphs, so what is left of that price is each round's
  floor: a text pass that replays every paragraph, `tf-line-metrics` for
  every box, the model snapshot and the dirty segments' layout.
- **Bytes.** A cycling paragraph is drawn with its pinned union. A browser
  draws it banded by the floats on its own page, so the two differ.

## 2. What a browser does

CSS 2.1 §9.5 and LayoutNG place a float when layout reaches it and break the
following lines against the exclusion space placed so far. Each line box is
as wide as the space beside the floats at its own block offset. A float
placed later in the source cannot rise above an earlier line box (§9.5.1
rule 6), so a paragraph never waits on a later float. A browser therefore
needs no round for floats. Only page-number feedback (`target-counter()`,
page references) needs one, and nome already feeds that through the round
state (D1113).

## 3. The design

### 3.1 Split `tp-paragraph` at the bands

`tp-paragraph` (kin/textpass.kin) does two kinds of work.

- **Band-free work:** segmentation, bidi, itemisation, shaping, the
  atomics' widths and the intrinsic sizes. This is about 40% of a pass
  (fixpoint.md §6).
- **Banded work:** `pa-lines-band`'s fit, the lines' placement, and the
  runs' slices.

Split it into `tp-prepare`, which runs once a projection (and again where
the shrink loop changed a width, `tdirty`), and `tp-fit`. `tp-prepare` keeps
the shaped buffer, owners and break opportunities per paragraph. `tp-fit`
breaks lines against a band function. The record D1071 keeps for a replay
already has this shape: it is keyed by the paragraph's band rows
(`tc-bands-same`), and its segments of `heights`, `runs`, `uni`, `atomics`
and `links` are relocatable (`tc-replay`). The split makes the key a pair:
the preparation's digest, and the bands `tp-fit` actually read.

This step is byte-identical by construction: the same function, computed in
two halves. It is also worth doing alone. A re-broken paragraph stops
reshaping, and a pass's floor loses the band-free half.

### 3.2 Bands as a query of the exclusion space

Today a paragraph's bands are rows that `rd-para-bands` derives after
layout. Inside layout they become a question that `bl-layout` answers from
the floats it has placed in the current fragmentainer: `ex-band(space, y,
h)` returns the inline-start and inline-end offsets free over `[y, y + h)`.
`shape-outside` answers with the strip set it supplies today. The arena is
the five-cell `nome.floats` rows `pa-lines-band` already reads, filled
during layout instead of after it.

### 3.3 Fitting line by line

`tp-fit` breaks the first line against `ex-band(y0, h0)`, where `h0` is the
line height the prepared buffer predicts for its first opportunity (the
strut, raised by any taller inline on it). If the chosen line is taller than
predicted, it asks again with the real height. A line can only grow, and
the band over a taller range can only narrow, so this ends. Each later line
starts at the previous line's bottom.

That is the greedy fit nome already does. With `text-wrap: pretty` or
`balance`, the total-fit pass first computes widths under the predicted
heights, then verifies each chosen line's real height. A line that grew past
a band edge is re-fitted from that line on.

### 3.4 Fragmentation

When a paragraph breaks across a page, `bl-layout` already carries a
continuation token. Inside layout, the lines after the break are fitted
again on the next fragmentainer, against that page's exclusion space. This
is the case D1066 could not settle: the continuation is banded by its own
page's floats, and there is no feedback to cycle.

`orphans` and `widows` move the break point backwards. That re-fits only the
moved lines, on the next page, in a local loop bounded by `widows`.

### 3.5 What the rounds keep

- Page-number feedback (D1113): references and `target-counter()`.
- The intrinsic-size fold of shrink-to-fit boxes that contain floats.
- `float-defer` and page floats placed on a later page (B10), which band a
  paragraph after the paragraph was placed.

The self-break class goes away. The knock-on rounds 2–4 go away for every
float that precedes, in the source, the paragraphs it bands.

## 4. Which bytes change

- **Every document that cycles today.** That includes the stock books at 12
  chapters and more, and the render document's D1067 tail: their pinned
  unions become the browser order.
- **Documents banded by a float later in the source.** Today rounds let a
  later float band an earlier paragraph when the window rule (D1015) allows
  it. §9.5.1 rule 6 forbids that, so these documents change toward the
  specification.
- **Every other document should keep its bytes.** Its settled round is a
  state in which each paragraph is broken against the floats beside it, and
  those floats precede it. That is "should", not "is": the inventory has to
  show it, as D1069's prototype did for the pin rule.

So BA10 is the one B21 slice that changes bytes. It lands alone, after an
amendment to SPEC §2.2.1, with the inventory rebaselined once. Raster
equality must hold wherever the old bands and the new ones agree.

## 5. Expected effect

On the stock book, rounds past the first would be needed only for the
classes in §3.5, which the book does not use. The ceiling is therefore the
ablation's −22–24% (book-architecture.md §3.1), less what BA5 and D1071
have already recovered of it. Checkpoint 4 (2026-11-26) measured BA9, BA4
and BA5 together at −11 to −24% on the stock books, so the spike's estimate
of what remains is −7 to −9%. On a realistic book (with references) a
round for page numbers stays.

## 6. Why D1395 lands the design and not the slice

- The brief for this slice asks for byte identity on the inventory. Every
  stock book changes bytes under BA10 (§4), so the slice cannot land as a
  byte-identical change.
- Of the groundwork, only the split (§3.1) is byte-identical. It is an L on
  its own: `tp-paragraph` is about 420 lines of kin, it writes segments of
  five arenas plus its `lines`, `texts`, `intr` and `last-base` cells
  (D1071), and the replay laws (`kin/textcachetest.kin`) are written against
  its current record. It is the first slice of the four below.

## 7. The slices

| Slice | What | Bytes | Gate evidence |
|---|---|---|---|
| BA10a | split `tp-paragraph` into `tp-prepare` and `tp-fit`; the cache key is the pair | identical | the four-host inventory; `textcachetest` laws for the pair key; books' instructions |
| BA10b | `ex-band` from the floats layout has placed (§3.2), filled but unread | identical | an `ex-band` law against `rd-para-bands` on the float corpus |
| BA10c | `tp-fit` called from `bl-layout` behind a projection flag; with the flag set, non-cycling documents must render the same bytes as the round loop | identical with the flag off | the inventory with the flag on: every difference is a §4 class |
| BA10d | the flag on by default; SPEC §2.2.1 amended; the round loop keeps only §3.5's feedback | changes once | engine rows for each fixpoint.md §3 case; the inventory rebaselined with raster equality where the bands agree |

## 8. Re-validation (D1460, 2026-12-02)

The owner approved BA10 on one condition: "if it's still correct and offers
significant performance gains". D1460 checked both on main D1458
(`8bbb90dd`). Raw numbers are in [data/d1460/perf.txt](data/d1460/perf.txt).

**Verdict.** The gain is significant: 15% of every stock book and 20–28% of
the realistic books, with much more on the column and grid books. But the
design in §3 cannot be built as written, so no slice landed. §8.3 replaces
§7's slices.

### 8.1 What BA10 can still win

The ceiling is D1337's ablation: the same book with its one float rule
(`.aside`) set to `float: none`. Without the float, every book settles in
the floor of 2 rounds, or 3 with page references. The ablation also drops
the float's own layout, so it slightly overstates the gain. It also has 3–6%
more pages, which understates it.

| Workload | Rounds | Go instructions | Rust instructions |
|---|---|---:|---:|
| book12 | 7 → 2 | −14.7% | |
| book48 | 7 → 2 | −15.2% | −14.7% |
| book192 | 8 → 2 | −15.1% | |
| realistic12 | 5 → 3 | −27.6% | |
| realistic48 | 5 → 3 | −21.1% | −20.4% |
| colbook12 | 7 → 2 | −38.4% | −35.9% |
| gridbook12 | 7 → 2 | −67.1% | −64.6% |
| mixed, invoices | 2 (every document) | 0 | 0 |

§5 estimated −7 to −9% on the stock book. Today's ceiling is higher, because
BA5, BA9, BA4 and checkpoint 6's fixes shrank the rest of the run but not the
rounds.

Where the rounds' price goes (Go `pprof`, `GOGC=off`):

- **book192.** The text passes of rounds 2 and later are 5.0% of all
  samples. Layout over every round is 6.8%, and the band derivation 0.6%.
- **colbook12 and gridbook12.** The book sits in one flex or grid
  container, so BA5's segments never start, and each round lays out the
  whole book again. On colbook12, `rd-printed-break` is 17% of all samples.
  On gridbook12, the six extra layouts are two thirds of the run.
- **realistic books.** A named page or a footnote takes the frame path:
  `fl-run` and `fg-bands`, not `rd-printed-break`. Each of its 5 rounds is a
  whole layout plus a mode-1 text pass that replays every clean paragraph.

### 8.2 What no longer holds

1. **`bl-layout` cannot call `tp-fit`.** `nome.textpass` requires
   `nome.round` (`rd-ib-layout`: the text pass lays out inline-blocks) and
   `nome.blocklayout`. `nome.para`, which holds `pa-lines-band-x`, requires
   `nome.blocklayout` for the model readers (`bm-*`). So fitting inside
   `bl-layout` (§3.3, BA10c) would be an import cycle in all four hosts
   (`gen/go/textpass` imports `nome/round` and `nome/blocklayout`). It needs
   one of two changes:
   - the model readers and the line fitter moved below `blocklayout`, with
     every `:refer` that names them; or
   - the fit driven from a module above all three, which is §8.3.
2. **BA10a alone buys under 1%.** Its gain is that a re-broken paragraph
   stops reshaping. book48 re-breaks only 612 more paragraphs than its
   float-free ablation (14,644 against 14,032). The band-free share of
   those, about 40%, is under 1% of the run. The rounds' cost is the
   **floor**: each later pass walks the whole document (`tf-line-metrics`,
   `lc-plan`, `bl-content-inline`, the bidi rows, the snapshot taint) and
   replays every clean paragraph (80,332 replays on book48, against 9,712
   without the float). The rounds' layouts are the other part of the cost.
   The split saves neither.
3. **A unit of fitting is not always one paragraph.** Since D1428 and
   D1435, `tp-clamp-run` breaks all of a `line-clamp` container's
   paragraphs together, sharing out its N lines. Inline-blocks are laid out
   by the text pass in post-order (D1252, `rd-ib-layout`). Any fit entry
   point has to take a clamp run, and an inline-block's paragraph before
   the paragraph that holds it.
4. **The frame path is not covered.** §3 and §7 name `rd-printed-break`
   only. Realistic books (named pages, footnotes, margin boxes) settle in
   `fl-run`, with bands from `fg-bands` and windows from `fg-windows`.
   Their rounds are the largest share in absolute terms (−21 to −28%).

What still holds:

- §1, §2 and §3.5: the browser's order, and the feedback the rounds keep.
- §4's classes of byte change.
- The floats: D1439 keeps a formatting-context root's border box off the
  floats inside layout. That leaves paragraphs as the only consumers of
  bands that layout does not compute in place.
- D1447's inline containing blocks read the text pass's line pieces after
  the loop (`ir-cb-rects`, `tstat`), so they are unaffected.
- The flex and grid bounds (D1429–D1433) read the same `lines` and
  `heights` arenas as before.

### 8.3 The revised slices

The fit moves to the page, not into `bl-layout`. A new driver in a module
above `textpass`, `round` and `blocklayout`, or in `projloop` itself, runs
the following loop for each page:

1. Lay the page out from its token.
2. Derive the bands of the paragraphs placed on it, from the floats placed
   on it (`rd-para-bands` restricted to the page).
3. Re-fit only the paragraphs whose bands changed.
4. Lay the same page out again from the same token, until the page is
   consistent with its own floats.

The next page then starts from a settled page. A float still bands only the
paragraphs after it on its own page, as §9.5.1 rule 6 and today's box-id
filter require. The self-break class (fixpoint.md §3) becomes a page-local
loop. It keeps D1069's pin rule and a cap.

| Slice | What | Bytes | Expected gain |
|---|---|---|---|
| BA10a′ | **An O(changed) re-fit entry** (`tp-refit`): the projection keeps the pass's per-box rows (`widths`, `lmetrics`, `up`, `bparents`, `ubidi`, `bface`, the clamp plan) from its last whole pass, and re-fits a list of paragraphs, or a whole clamp run, writing geometry only (mode 2). The paint rows stay packed after settling (`tp-pack-text`). The round loop's rounds 2 and later call it in place of `tp-text-pass-inc-changes`. | identical: same rounds, same state | up to the rounds' text floor: about 4–5% of the stock books, more on realistic books (7% of realistic12's samples) |
| BA10b′ | `rd-page-frags-core` split into open, page and close steps, with per-page bands for the paragraphs a page holds; built, then read by nothing | identical | 0 |
| BA10c′ | The page-local loop above, behind a projection flag, on both the `rd-printed-break` path and the `fl-run` path | identical with the flag off; with it on, every changed document is one of §4's classes | the rest of the ablation: the extra rounds' layouts (colbook12, gridbook12, realistic books) |
| BA10d′ | The flag on by default; SPEC §2.2.1 amended; the inventory rebaselined once, with raster equality wherever the bands agree | changes once | as BA10c′ |

BA10a′ is the right first slice. It is byte-identical, it is worth a few
percent by itself, and BA10c′ needs it: re-fitting a page's paragraphs is
only cheap if a re-fit is O(changed). The original BA10a split
(`tp-prepare`/`tp-fit`) can follow inside it if a profile of `tp-refit`
shows reshaping.

A non-cycling document reaches one of the round loop's fixpoints under the
page-local loop as well, but not necessarily the same one where several
exist. So "identical with the flag on" is a claim the inventory has to
test, as §4 says.

### 8.4 BA10a′, first step (D1463): the per-box rows kept across rounds

A round's pass (`reuse` 3: rounds 2 and later on the page path) rebuilt
five whole-document rows on every round:

- the box parents (`tf-box-parents`);
- each box's used content width (`bl-content-inline`);
- the line metrics before any inline-block's are taken (`tf-line-metrics`);
- the metric parents (`pa-metric-parents`);
- the bidi rows.

None of them changes between two round passes. D1463 keeps them in a
projection arena (`tkept`, the `tp-kept-*` functions in `kin/textpass.kin`)
and takes them back in the next round's pass. `projloop` empties the arena
when the page references changed the text (`xchanged`). The frame path, the
first pass and the shrink passes build their own rows, as before.

**Why it is safe.** Inside the flow-0 round loop, only the text pass writes
the model. Layout, the bands, the page references and the intrinsic fold
take the model read-only, and kin's `^:mut` checking holds that. Whether the
text pass's own writes reach what these rows read was checked by running,
not by argument. A build was made in which every kept row is compared cell
for cell with a fresh one, and the model is compared before and after a
fresh `bl-content-inline`; any difference indexes out of range
([data/d1463/verify.diff](data/d1463/verify.diff)). That build was run on
two sets:

- **The inventory's 1,696 inputs:** every tracked `test/` HTML, 200 small
  documents, books 3–192, realistic 12/48, colbook12 and gridbook12. There
  were no mismatches and no failures.
- **`bb engine`:** 5,693 of 5,693 rows passed.

A third build panicked whenever the path was taken, to find which inputs
reach it at all. Eight of the 1,696 do: books 12–192, colbook12, gridbook12
and css-writing-modes-4.html
([data/d1463/kept-path-inputs.txt](data/d1463/kept-path-inputs.txt)).
Books 3 and 6 settle before a third pass.

**Measured** with `compare.py`, native arms, a warm-up and three alternating
rounds, median retired instructions (Go `GOGC=off`). Main 32e9ca2d was
compared against the same tree with the three changed modules swapped in.
The load was 20–34. Every workload's bytes were the same.

| Workload | Go | Rust |
|---|---:|---:|
| book12 | −1.35% | −1.19% |
| book48 | −2.10% | −1.87% |
| book192 | −1.20% | −2.75% |
| realistic12, realistic48 | −0.4%, −0.1% | +0.4%, +0.2% |
| colbook12, gridbook12 | −0.6%, −0.4% | −0.3%, −0.2% |
| mixed, invoices | +0.4%, −0.0% | +0.2%, +0.3% |

The rows that never take the path are inside run-to-run spread.

**What is left of BA10a′.** The rest of the round pass's floor:

- the per-box fills (`intr`, `last-base`, `bface`, `seen`, `owidths`) and
  `tp-init-texts`;
- `lc-plan`;
- `tc-reuse-geometry` for every clean paragraph, which copies its `uni`
  segment, because a re-broken paragraph names glyphs against the earlier
  paragraphs' contributions in traversal order;
- `tp-inline-block-metrics` for every box.

An O(changed) entry needs a way around `uni`'s traversal order first: a
per-paragraph `uni` key, or a re-broken paragraph naming its glyphs after
the last clean one.

### 8.5 BA10b′ (D1469): the page loop as steps, a page's start as a value

`rd-page-frags-core` (kin/round.kin) is now built from three steps, with the
loop's variables kept in an arena `pst` (`rd-pst-*`):

- `rd-pages-open`;
- `rd-pages-step`, which lays out one page, or copies one clean segment's
  pages (BA5);
- `rd-pages-close`.

The core calls them in a loop, so every caller lays its pages out as before.
Three new functions give a caller above `round` what BA10c′ needs:

- **`rd-page-start-state`** keeps the state the next step starts from, as one
  value. It holds where every arena the step appends to stood (fragments,
  links, results, struts, the kid buffer, page fragments), the loop's
  variables, the segment records and the token arena.
- **`rd-page-rewind`** puts a kept start back, so the next step lays that
  page out again.
- **`rd-page-starts-same`** compares two kept starts: the same page, the
  loop still going, and the same tokens. This is the comparable start value
  that D1465's PP6 asks for. On this path no float carries over a page
  (D978), and named pages, counters and footnotes all take the frame path,
  so the tokens are the whole of what a page starts from.

The frame path (`fl-run`) needs the same split, with its carried notes,
frame and named page in the value. That is left for BA10c′.

**Per-page bands.**

- `rd-page-bands` places a page just laid out (`rd-place-page-in`), takes
  its line windows, and derives the bands of the paragraphs on it from the
  floats on it.
- `rd-page-bands-in` does the same from placements already made, through
  `rd-placed-on-page`.

A paragraph continued from an earlier page is banded by its own page's
floats, through that page's windows (§3.4). Nothing reads either function
yet.

**Bytes.** The core is the same loop, so the output should not change. The
remote inventory checks that: every input byte-identical, with
`--expect-identical`.

**What it showed for BA10c′.** The text pass is still a whole-document walk.
After D1463, one round pass costs about 0.1–0.25 G instructions on
book48: 3.9% of its samples over five passes, less what D1463 saved. Round
1's bands touch paragraphs on 173 of its 384 pages. A page-local loop that
re-fits each such page with today's pass would therefore run about 170
passes, 17–40 G. That is half to all of what the whole book costs now
(32 G). So BA10c′ needs
the O(changed) re-fit first: the rest of BA10a′ in §8.4, including a way
around `uni`'s traversal order.

### 8.6 BA10a′ (D1470): a round re-fits only what changed

**A record's glyph table is its own.** `pa-unicode-faced` used to append
only the glyphs that no earlier paragraph had named, so each record's `uni`
segment depended on every paragraph before it. Now:

- `tp-paragraph` builds the paragraph's whole table.
- A pass that knows the table before it (`tp-uni-cut-order`) reorders that
  table into two parts: first the runs nothing before it named, then the
  rest.
- The pass keeps the first part, which is exactly what it appended before.
- The record keeps both parts, plus the first part's length
  (`tc-uni-cut`).
- A replay copies the first part, exactly as before.
- `tp-refit` breaks a paragraph with no table before it. Its record has no
  cut, so its table is cut against the pass's table when it is replayed
  (`tc-uni-replay`, `tp-uni-settle`).

Three earlier forms were wrong, and the inventory caught each one:

- **De-duplicating once each pass ended** merged a glyph that ends one
  paragraph's table with the same glyph starting the next, so a digit was
  mapped to "55". 71 inputs changed.
- **Cutting at every replay** reordered three line-clamp documents'
  ToUnicode entries. A clamp run breaks its paragraphs in tree order and
  replays them in walk order.
- **The same cut** also made every replay scan the table: books cost +0.6%
  to +1.0%, and the realistic books changed bytes.

Replaying the recorded cut avoids all three.

**`tp-refit`** replaces the full pass for rounds 2 and later on the page
path when the last round's full pass allows it.

- **What it re-breaks:** exactly the paragraphs the full pass would. That
  is any paragraph whose bands changed, whose record is gone, or which is
  tainted because a paragraph inside it was broken again. It walks them in
  the same order.
- **What it reuses:** the rows the last full pass left behind:
  - D1463's kept rows;
  - the line metrics with every inline-block's taken (`lmpost`);
  - every box's last baseline (`lbpost`);
  - a text-row arena whose rows are reset after each record.
- **Inline-blocks:** it takes an inline-block's metrics again only above a
  paragraph it broke.
- **What it no longer does per round:** the per-box fills, `lc-plan`, the
  clean paragraphs' `tc-reuse-geometry` and their `uni` copies.
- **When it declines:** it answers −1, and the full pass runs, where the
  document has a line-clamp run, the cursor, math or the post-order walk
  (`tp-refit-ok`). Painted inline boxes are fine: their rectangles ride in
  the records (R2).

**Verification.** A build was made in which every round that re-fits also
runs the full pass on copies of every arena it touches. It then compares:

- the changed list;
- the model, facts, `auto`, `tdirty`, the round's intrinsic rows, `lmpost`
  and `lbpost`;
- each paragraph's line count and line heights;
- the cache's broken and replayed counts;
- every new record's fields and its heights, runs, atomics and links
  segments, and the length of its `uni` segment. The full pass orders
  that segment by its cut, and the re-fit does not.

Any difference indexes out of range ([data/d1470/verify.diff](data/d1470/verify.diff)).
Results:

- The inventory's 1,702 local inputs: 0 mismatches.
- `bb engine`: 5,777 of 5,777 rows passed.
- A build that panics on the path showed it is taken by books 12–192,
  colbook12 and gridbook12 ([data/d1470/refit-path-inputs.txt](data/d1470/refit-path-inputs.txt)).

**Bytes and cost.** The remote inventory, 1,798 inputs on main 1d7604a3,
is byte-identical, and so is every bench workload, the realistic books
included.

In instructions, every workload moved −0.15% to +0.43% in Go and Rust,
which is spread ([perf-checkpoint-2026-12.md §12.3](perf-checkpoint-2026-12.md)).
So BA10a′ alone does not make the books faster. A round's per-box rows were
already kept (D1463). What `tp-refit` saves is the clean paragraphs'
geometry copies and the per-box fills, and its own walk of every box with a
cheap check costs about as much.

What it buys is the property BA10c′ needs: breaking one page's paragraphs
again no longer needs the rest of the document. A re-fit of a few
paragraphs is now a call whose cost is those paragraphs plus one cheap walk
of the boxes. BA10c′ should pass the page's paragraphs and their ancestors
instead of that walk.
