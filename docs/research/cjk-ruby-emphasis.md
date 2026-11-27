# Ruby and emphasis marks: where nome stands and the plan (B14, D1367)

**D1369 landed ruby** along the plan below (section "What D1369 did",
which amends it where the code went another way); emphasis marks are
still to do, and the section on them now has the current Editor's Draft's
lists.

D1367 landed B14's break fitting with the `text-spacing-trim` edges and CJK
justification. Ruby (css-ruby-1) and emphasis marks (css-text-decor-3 §3)
were next on the list and were NOT started. This note records what is there
today, what each needs, and the order the work should go in, so the next
slice starts from the code and not from a survey.

## What is there today

- **Parsing.** `ruby-position`, `ruby-align`, `ruby-overhang` are longhands
  (`kin/props.kin`, rows 378-380) with css-ruby-1's grammars and initial
  values; `ruby-merge` is not. `text-emphasis`, `-style`, `-color` and
  `-position` parse (rows 449-452). None is read by layout or paint
  (docs/css-support.md: "recognized; rendering unverified").
- **The tree.** The HTML parser closes `<rb>`, `<rt>`, `<rp>`, `<rtc>` by
  the HTML rules (`kin/tree.kin` `ruby-part`). The UA sheet's
  `ruby { display: ruby }` and `rt { display: ruby-text }` reach the cascade
  (`bb ua`'s `ruby` case reads `ruby=ruby rt=ruby-text`), and `rp` is
  `display: none`.
- **The box tree.** `nome.display`'s `dp-parse` knows no ruby keyword, so
  `ruby`, `ruby-base`, `ruby-text`, `ruby-base-container` and
  `ruby-text-container` give no outer/inner pair and the box is built as
  `inline` -- `<ruby>漢<rt>かん</rt></ruby>` prints `漢かん` on one baseline
  at one size. That is the RED a first ruby row will show.
- **Tagged PDF.** `kin/roles.kin` already maps `ruby`, `rb`, `rt` to the
  standard structure types `Ruby`, `RB`, `RT` (ISO 32000-1 14.8.4.3.4), so
  a tagged document already has the structure; only the geometry is wrong.

## Ruby: the pieces, in order

1. **Display types** (css-ruby-1 §2.1, css-display-3): `ruby` (outer inline,
   inner ruby), `ruby-base`, `ruby-text`, `ruby-base-container`,
   `ruby-text-container` as inner types in `nome.display`; `block ruby` and
   `inline ruby` pairs. Out-of-flow and `display: contents` children are
   §2.2's exceptions.
2. **Box fixup** (§2.2, in `nome.boxtree`): wrap misparented content in
   anonymous `ruby` containers; wrap runs of non-annotation children in
   anonymous `ruby-base`s and consecutive `ruby-text`s in an anonymous
   `ruby-text-container`; drop inter-level white space (§2.2.2). Then
   PAIRING (§2.3): the n-th base with the n-th annotation of each level,
   spanning annotations over the remaining bases; an `<rtc>` is a second
   level (`ruby-position` of its own). Unpaired annotations span all bases.
3. **Layout: the segment as an atomic pair.** The cheapest architecture that
   fits nome's one-buffer-a-paragraph text pass is a RUBY SEGMENT (one
   pairing's bases and annotations) laid out as an atomic inline object
   (U+FFFC, as inline-blocks already are, `pa-object-widths`): inside it,
   the annotation line(s) above (`over`) or below (`under`) the base line,
   each line its own little paragraph shaped at the annotation's computed
   size (HTML's rendering section, `test/ua/rendering.html`, has only
   `ruby { display: ruby }` and `rt { display: ruby-text }`; the 50%
   annotation size is css-ruby-1's sample UA sheet, so it goes in
   `uasheet.py`'s nome supplement as `rt { font-size: 50% }`), the segment
   as wide as the
   wider of base and annotation, the narrower distributed by `ruby-align`
   (`space-around` default: JIS X 4051's 1:2:1 for a mono-ruby; `start`,
   `center`, `space-between`). The object's baseline is the base line's,
   so the line box accommodates the annotation by CSS 2.1 10.8 as it does
   an inline-block (css-ruby §4.4's line-height rule, without the
   `ruby-position`-side half-leading refinement).
   - What that costs: no break INSIDE a ruby base (css-ruby §3.5 allows one
     between base units of a group ruby only where the annotation can be
     split, which Level 1 leaves to `ruby-merge` -- so a segment is
     unbreakable in the common cases); breaks BETWEEN segments are an
     object's ordinary opportunities, tailored by UAX #14 as ID (§3.5 says
     a ruby container's break behaviour is its bases' text's).
   - `ruby-overhang: auto` (§4.3 informative; JLREQ 3.3.10): the annotation
     may overhang an adjacent kana, punctuation or (JLREQ) up to half its
     size onto an adjacent character of a different class. With an atomic
     segment this is a negative inline margin on the object computed after
     shaping from the neighbours' classes (`nome.cjkspace`'s classes and
     `cj-auto-class`), never more than the annotation's excess over the
     base.
   - `inter-character` (§3.1): annotations set vertically to the right of
     each base unit (Taiwanese bopomofo); needs the vertical text pieces of
     B9 inside the segment -- last.
   - `alternate` (the initial value in the CR) alternates over/under for
     successive levels; the second level is the `rtc`.
   - JUKUGO (JLREQ 3.3.9's mixed mono/group): css-ruby-1 leaves it to
     `ruby-merge: auto`, which nome does not parse; mono (one base per
     annotation) and group (one annotation over many) fall out of pairing.
4. **Text extraction.** The PDF text order must be base then annotation (or
   the base alone): the segment is painted annotation-first by line order,
   so the annotation's run gets an `ActualText` of the empty string, or the
   base's run an `ActualText` of base + annotation in parentheses (HTML's
   `rp` fallback), and in a tagged PDF the `Ruby`/`RB`/`RT` structure
   elements already exist (above) and order the content. `bb textcomplete`
   needs to learn that an annotation's words are reached through the tag.
5. **Tests.** RED rows in `bb engine` with `NotoSansCJKjpVertical.otf`
   (its subset has ideographs such as 漢 gid 88, 字 80, 語 92 but NO kana --
   hb-shape gives .notdef for かな -- so an annotation in kana needs a
   second test font, or ideographic annotations), the segment's
   width and both baselines; `bb ua` for the anonymous boxes; a `bb boxtree`
   fixture for the pairing; a chromediff document (Chrome draws ruby with
   `ruby-align: space-around` and an overhang of up to half the annotation
   font size onto kana).

## What D1369 did (and where it amends the plan)

- **Display and the box tree as planned**, with one shape choice: the five
  ruby types are inner types (`it-ruby` .. `it-ruby-text-container`) that
  only the box tree's fixup reads (`raw-inner`); `inner-of` answers `flow`
  for all of them, so nothing else in layout learns about them. The column
  is a sixth, box-only inner type, `it-ruby-segment`, which every
  `!= flow` test already treats as atomic. The base block is the column's
  one anonymous `flow` child; an anonymous annotation block (several
  annotations spanning, the group fallback) is a `flow-root`, which is how
  `nome.ruby` tells them apart without a field. An annotation's side
  (`ruby-position`) reaches the box tree in `nome.display`'s caption-side
  cell (`dp-ruby-position`), written by `nome.layoutfill`.
- **The column is an inline-block** for every stage after the box tree:
  shrink-to-fit gives its width (min-content forced to max-content, in
  `nome.intrinsic` and `rd-shrink-inline-blocks`), `tp-inline-block-metrics`
  its line metrics -- its baseline taken from the base block, not the last
  line -- and the text pass's post-order walk is forced for a document with
  a column (its blocks are numbered before it).
- **Alignment** is `ruby-align` mapped to `nome.para`'s plan
  (`rb-align-plan`), with one new plan bit (128, `pa-align-around`) for
  space-around's end half-gaps; `text-align` is not consulted on a column's
  lines.
- **Breaking**: the paragraph's line index is rebuilt (`rb-break-tailor`)
  with each column's object character read as U+6F22 (ID) -- what matters
  is the classes UAX #14 treats differently after CB and after ID: an NS
  character (々, ー, small kana under strict/normal) no longer starts a
  line after a column.
- **Overhang** is negative inline margins on the column, written by the
  paragraph's text pass before it measures its objects (`rb-overhangs`);
  the current draft's grammar is `auto | spaces` (not `none`).
- **Extraction**: an annotation's glyph runs carry an empty ActualText
  (the feature-run path with zero characters a cluster), not `/Artifact`
  -- in a tagged PDF they are the `RT`'s content and its text `Span`'s
  structure ActualText says them.
- **Vertical**: an inline-block in a vertical line was placed as if the
  line were horizontal (one column over, at the line's top); it is now
  turned onto the page as `db-vertical-text` turns glyphs
  (`rd-atomic-x`/`-y`), which is what puts a vertical column's base in its
  line and its annotation to the right. A picture's row in vertical text is
  not turned (`rd-place-atomics`; parking lot).
- **Not done**: `inter-character` (drawn over), `ruby-merge`/jukugo, an
  `RB` structure element for an anonymous base, overhang suppressed at a
  line's start or end, 4.4's half-leading refinement (a line always grows
  by its annotations' full height), misparented internal ruby boxes
  wrapped in an anonymous ruby (they are plain inlines).

## Emphasis marks: the pieces

css-text-decor-4 §3 (Editor's Draft, 2026-08): `text-emphasis-style`
(`none | [ [ filled | open ] || [ dot | circle | double-circle | triangle |
sesame ] ] | <string>`; a shape alone is filled; a fill alone is `circle`
in horizontal and `sesame` in vertical typographic modes), `-color`
(initial `currentcolor`), `-position` (nome's grammar, from mdn: `auto |
[ over | under ] && [ right | left ]?`, `auto` being `over right`, and
`under right` for Chinese -- the draft's own UA sheet says `:root:lang(zh),
[lang|=zh] { text-emphasis-position: under right }`). Marks stay upright in
vertical modes; they are the element's font at 50% with its `ruby`
feature, placed as if each character had the mark as its ruby annotation,
outside any ruby on that side, and they grow the line as ruby does.
`rt { text-emphasis: none }` is already in nome's UA sheet (D1369).

1. **Which characters** (§3.1, verbatim in the 2026-08 draft): every
   typographic character unit except separators (Z*; but a space with
   combining characters is marked), control, format and unassigned
   characters (Cc, Cf, Cn), and punctuation (P*) except what NFKD-normalizes
   to one of `# % ‰ ‱ ٪ ؉ ؊ & ⁊ @ § ¶ ⁋ ⁓ 〽` -- a kin predicate beside
   `cj-auto-class` over `nome.uctable`'s general categories.
2. **The mark glyph**: U+2022/U+25E6 (dot, filled/open), U+25CF/U+25CB
   (circle), U+25C9/U+25CE (double circle), U+25B2/U+25B3 (triangle),
   U+FE45/U+FE46 (sesame), at 50% of the element's font size, shaped in the
   element's font with fallback (`nome.fallback`) like any other text, so it
   is a SECOND glyph run per line in `nome.dlbuild`, coloured by
   `text-emphasis-color`.
3. **Placement**: centred over (or under) each character's advance, outside
   the line's text (css-text-decor §3.5: like ruby, the mark is placed
   outside the base text and `line-height` accommodation follows ruby's
   rule when there is no ruby on that side).
4. **Extraction**: the mark run is `/Artifact` (not content), so
   `pdftotext` and `bb textcomplete` see only the base text.

Both features touch `bb identity`, `bb paint` and `bb ua` besides the usual
set, and each is a decision row of its own.

## What B14's fourth slice did (emphasis marks, hanging punctuation, Thai)

- **Emphasis marks** went along the pieces above, with these choices
  (`nome.emphasis`, SPEC "Emphasis marks"): the marks are GLYPHS IN THE TEXT
  BOX'S OWN RUN ROW, appended after each line's glyphs, each with three
  cells of feature-run metadata `-2 -1 colour` -- code -2 is drawn at half
  the row's size (`db-meta-size`), a character count of -1 means "the
  colour follows, no ActualText" -- so `nome.dlbuild` draws them as an
  empty-ActualText text run in `text-emphasis-color`, and nothing about the
  texts arena's twelve cells changed. Not `/Artifact`: an empty ActualText
  is what ruby annotations already use, and both keep the extracted text
  clean. The placement uses the element's PRIMARY face's half-size ascent
  and descent even when the mark's glyph falls back to another face, so the
  line's growth and the drawing agree exactly. THE LINE GROWS through a
  line-box row per marked run, appended after every chain (so no other
  box's row index moves; `ir-baseline` and `tp-line-table` count chains),
  hanging from the run's own row on its baseline; the reach is two more
  cells of the per-box metrics row (`pa-metric-stride` 9, `nome.linebox`'s
  rows stay seven). `text-emphasis-*`'s sparse slots (200-202) are past the
  presence table's 63, so `ut-sparse-any` walks the sparse rows once a pass.
- **Hanging punctuation** (`nome.hang`) reuses D1367's edge columns for the
  fit and mutates the shaped buffer after the break, like `cj-lines`: a
  hanging glyph keeps its place relative to the pen but loses its advance,
  which is all `text-align`, justification and every glyph walk need.
- **Thai** (`nome.segment`, `nome.segthai`): a dictionary DP over ICU's
  word list, matching `Intl.Segmenter('th')` on all 130 boundaries of the
  eight-sentence sample used while writing it. hyph-utf8's Thai patterns
  (thailatex) were tried first as a segmenter, since they register today:
  they split syllables (ภา|ษา) and miss word joins (ไทยมีชื่ออย่าง), so they
  are not one.
