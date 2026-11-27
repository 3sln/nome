# Ruby and emphasis marks: where nome stands and the plan (B14, D1367)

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

## Emphasis marks: the pieces

css-text-decor-3 §3: `text-emphasis-style` (`dot`, `circle`,
`double-circle`, `triangle`, `sesame`, `filled`/`open`, or a string),
`-color` (initial `currentcolor`), `-position` (`over right` initial;
`under` for Chinese by the spec's language note).

1. **Which characters** (§3.1): every typographic character unit but those
   the section excludes (word separators and other spaces, control
   characters, and most punctuation -- take the list from the current
   Editor's Draft, it has changed between drafts) -- a kin predicate beside
   `cj-auto-class`.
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
