# `@color-profile` and `color(--name ...)`: a design (B23, D1397)

Status: BUILT in D1405 (see "As built" at the end). D1397 landed B23's other leftovers (`image-orientation`,
PNG/WebP EXIF, margin-box background images, page images positioned in the padding
box and in the `DisplayList` API, zero-period gradients averaged in their space) and
records this one here because it does not land cleanly as one slice: it crosses five
layers (sheet, resolve, cascade/value parsing, paint, PDF writer) and needs a new
colour transform with its own oracle. This note is what the slice that builds it
starts from.

## What css-color-5 asks

css-color-5 §6 (`@color-profile`) and §5.1 (`color()` with a `<dashed-ident>`):

```css
@color-profile --swop5c {
  src: url("https://example.org/SWOP2006_Coated5v2.icc");
  rendering-intent: relative-colorimetric;   /* optional */
  components: cyan, magenta, yellow, black;  /* optional */
}
.brand { color: color(--swop5c 0% 70% 20% 0%); }
```

* The prelude is a `<dashed-ident>` (or `device-cmyk`, which then redefines what
  `device-cmyk()` converts through: css-color-5 §6.2). Descriptors: `src`
  (required, one `<url>`), `rendering-intent` (`relative-colorimetric` |
  `absolute-colorimetric` | `perceptual` | `saturation`; default: the profile's
  header intent), `components` (names, for relative colour syntax only).
* `color(--name c1 c2 ... [/ alpha])`: as many numbers or percentages as the
  profile's data colour space has channels (a percentage is of the range 0..1).
  An unknown name, a profile that failed to load, or a channel count mismatch makes
  the colour **invalid at computed-value time** ... in practice the declaration
  fails as if unsupported (§6: "If the profile cannot be loaded ... the color is
  invalid"); there is no fallback list in the function (authors use
  `@supports`/cascade order). nome refuses nothing by name here: an unusable
  colour drops the declaration, as an unknown colour does today (SPEC 2.3 forbids
  silent repair, not CSS's own invalidity rules).
* Conversion to the output is the profile's A2B (input) side: data colour → PCS
  (XYZ or Lab, D50) → the destination. For screen output that is sRGB; for nome
  it is sRGB **or the job's output intent when `color-conversion: cmyk`**.

## Where each piece goes

1. **The at-rule (sheet layer).** `nome.sheet` already classifies at-rules
   (`at-is-font-face`, `at-is-import`); add `at-is-color-profile` and a descriptor
   walk like `@font-face`'s (`ds-src`). The cascade keeps a table, by name, of the
   LAST valid rule (css-color-5: later rules win), with `src` resolved against its
   sheet's base (the `bases` blobs `rs-page-plan` already uses).

2. **Fetching (resolve plan).** A profile is a resource like a font: `rp-want` a
   key for each named profile the document USES (scan computed values for
   `color(--`; unused rules fetch nothing). New kind in `rp-image`'s neighbour
   `rp-font`: `icc`, admitted by `nome.icc`'s header reader (already used for the
   output intent: size, `acsp`, class, data colour space, PCS, version). Limits:
   `lk-resource` caps it like any resource; a profile over, say, 4 MB is refused by
   the limit, not parsed.

3. **Parsing with document context.** `parse-color` (`nome.cssvalues`) is
   context-free, and D208 keeps colour decisions in kin. The clean cut is a
   SECOND kind beside `ck-space` (B23's modern colours): `ck-profile`, carrying
   the profile's slot in the document's profile table and up to 4 channels at
   2^24 (the `nome.mix` row layout already has three components, an alpha and a
   mask; a CMYK profile needs a fourth, so the row grows one cell or a profile
   colour is its own row type). `parse-color` itself only checks syntax
   (`--ident` then 1-15 numbers); the channel count is checked where the table is
   known (`pc-parse` with the document's profile table), which is the "document
   context" the parking lot asks for. Until the profile has loaded, the value is
   kept as text, as a `var()` is.

4. **The input transform (`nome.cms`).** D1376 built sRGB → output (`cm-build-intent`:
   sRGB2014 matrix/TRC → PCS → B2A) and evaluates A2B tables (`mft1`, `mft2`,
   `mAB `) for `bb cms`'s round trips. Missing: **PCS → sRGB** (the inverse of the
   pinned sRGB2014 matrix, then the inverse of its TRC), and an RGB/gray input
   profile's matrix/TRC → PCS (the `cm-put-shaper` path with any profile's
   colorants, not only sRGB's). So:

   * `cm-build-input profile intent xform`: data → PCS by the profile's A2B{intent}
     (else A2B0, as lcms2) or its matrix/TRC; then either PCS → sRGB (display
     list word, the default) or, when the job converts, PCS → the output intent's
     B2A (reusing `cm-build-intent`'s second half, so a CMYK colour in the press's
     own profile goes through unchanged up to rounding -- the case a printer
     cares about).
   * The inverse TRC of a sampled `curv` is lcms2's reverse interpolation
     (`cmsReverseToneCurve`, 4096 samples); a parametric one inverts in closed form.
     Matching transicc within `bb cms`'s current tolerance (0.025 % CMYK, 0.0033
     Lab) needs the same reversal, not an approximate power.
   * **Oracle:** extend `kin/scripts/cmscorpus.py` with `transicc -t<intent> -c0 -n
     -i <profile> -o *sRGB` rows over the four built CMYK profiles (A2B side) and a
     built RGB matrix/TRC profile (new in `cmykprofiles.py`, one per TRC kind), and
     `-o <output intent>` rows for the converting case; `bb cms` checks them in all
     four languages as it does today.

5. **Paint and the display list.** The display list word stays naive sRGB (as for
   `device-cmyk()`, D1376: PNG/SVG pages, filters, shadows, blends keep working).
   The exact colour travels beside it in the colour SPACE id, as `nome.cmyk`'s ink
   does (`2^28 + base-201 inks`): a new space range `2^29 + slot*2^20 + n`, with
   the channels in a per-document table the PDF writer can read
   (`pf-colour` memo grows a cell, as D1376 grew it).

6. **The PDF writer.**
   * Not converting: a page that uses profile colours gets `/ColorSpace << /CSn
     [/ICCBased N 0 R] >>` (the profile stream once per file, `/N` its channel
     count, `/Alternate` DeviceCMYK/RGB/Gray) and fills/strokes write `/CSn cs c1
     ... cn scn` instead of `rg` (`pd-colour-ops` already rewrites colour words
     for conversion; this is a third mode). PDF/A: ICCBased is allowed (and with an
     OutputIntent present, required to be consistent); PDF/X-1a refuses ICCBased
     (`pdfx-1a-icc`, D1376) so a profile colour there must convert -- under X-1a the
     writer converts profile colours through the output intent instead.
   * Converting: the colour word is replaced by the input transform's CMYK (step
     4) -- for a profile that IS the output intent (byte-identical `src`), the
     channels pass through untouched, which is what `device-cmyk` + `@color-profile
     device-cmyk` is for.

## Why not now

Each step is ordinary, but five layers change at once and two of them -- a fourth
mix channel and a third colour mode in the PDF writer -- touch every colour path
(text, borders, backgrounds, gradients, SVG fills, decorations). Landing them
without the transicc oracle for step 4 would be the silent drift D1376 avoided.
Recommended order for the slice that builds it: (a) step 4 alone with its `bb cms`
rows (pure kin, testable in isolation); (b) steps 1-3 with engine rows that the
sRGB fallback colour is right; (c) step 6's ICCBased mode with a veraPDF PDF/A-2b
row and the PDF/X-1a conversion row.

## As built (D1405)

The order recommended above held, with four departures, each because the
code said so:

* **The document context is the computed value, not `pc-parse`.** Colour
  text is parsed in a dozen places (paint, shadows, gradients, SVG styles),
  every one context-free; threading a profile table into each would have
  been the invasive change. Instead the computed-text table (`su-fill`,
  where the document IS known) rewrites `color(--name ...)` to
  `-nome-icc(k r g b a)` -- `k` the document's colour row, `r g b` the sRGB
  through the profile -- which `parse-color` reads with no context, so every
  reader gets the right sRGB and the paint paths get the row. Invalid at
  computed-value time is `unset` right there (`su-profiled`). A `calc()`
  channel is invalid.
* **The space range.** `nome.cmyk`'s ids run from 2^28 to about 1.9e9, so
  `2^29 + ...` collided; profile colours are `2^27 + k`, the channels in the
  table, and the PDF writer checks the command's word is the row's sRGB
  before using them (so a repaint in another colour stays sRGB and a
  hand-written `-nome-icc()` can only name a colour the document has).
* **The PDF writer's table rides in `xform`** (`pd-profile-region`), which
  every colour write already takes, and the ICC streams' object numbers in
  `alphas`' tail, which every `/Resources` writer already takes; the
  document's table reaches the writer in the job (`jb-with-profiles`).
* **Little CMS 2.19's black point** for a source is the darkest colorant's
  XYZ as it is, its L clipped (above 95 or below 0 nought, above 50 fifty),
  not made neutral -- found by feeding transicc the PCS values: the neutral
  black was off by 1.8 per cent K under a v4 intent's forced BPC.

`bb cms` checks 17,596 input rows (nine profiles, four intents to sRGB2014,
three output intents) within 0.05 per cent of full scale; the worst sRGB row
(0.117 of 255) is the XYZ-PCS table, where lcms reads a 16-bit CLUT in 16-bit
arithmetic even in a float transform and the sRGB toe multiplies the last
place by 12.92.
