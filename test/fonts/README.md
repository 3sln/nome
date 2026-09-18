# Fonts

Bundled, not resolved from the system, and TESTING.md says why: Chromium
resolves fonts through the platform and nome through its own font set closure,
so if the two pick different faces **every glyph differs and the diff is
meaningless** — in a way that looks like a real failure. The same argument
applies to the four-language identity gate: four targets can only be compared
on one answer if they are reading one font.

## LiberationSansBold.ttf

SIL Open Font License 1.1, which permits redistribution — which is the whole
reason it is here rather than one of the system faces, all of which are
proprietary.

Chosen because it carries what the shaping spike needs and little else:

* a `cmap` format 4 for codepoint → glyph (`A`=36, `V`=57, `f`=73, `i`=76);
* real `GPOS` kerning — `AV` advances 1479 unkerned and 1327 kerned, so a
  parser that silently reads no pairs is caught by 152 units rather than by
  looking right;
* `GSUB`, though **not** an `fi` ligature — `f i` stays two glyphs with `liga`
  on. P1.3c needs either another font or another feature, and finding that out
  now is cheaper than assuming it.

`hb-shape` (14.3.1 here) is the oracle for all of the above.

## Metrics

`bb metrics` — 38 rows, and **the oracle is `hb-info`, run rather than
transcribed**. Transcribing its numbers into a fixture would make them a
record of what nome answered the day the file was written; running it makes
the comparison live, and a newer HarfBuzz that disagreed would show up as a
failure rather than as silence.

`hb-info --list-metrics` reports the metrics HarfBuzz *itself would use*, so
`hasc` answers "which ascender" and not "what does `hhea` say" — which is
exactly the question worth checking against another implementation, because a
font carries two sets and they disagree. This one says **1854** in `hhea` and
**1491** in `OS/2`'s `sTypoAscender`.

The fields HarfBuzz does not report — the `head` bounding box,
`numberOfHMetrics`, `OS/2`'s raw fields — are read by a **second reader** in
the harness, written straight from the spec's offsets. That is weaker evidence
and is recorded as such: two readers written by the same hand can be wrong
together. What it does catch is a kin bug a Go transcription of the same
offsets does not share.

### Two branches this font cannot reach

It does not set `USE_TYPO_METRICS`, and it gives every glyph its own `hmtx`
record. So `ascender`'s `sTypo` branch and `advance`'s shared-advance tail are
both unreachable with it as it stands, and the gate says so on every run
rather than leaving it implied.

Seven rows reach them on **edited copies** — one byte for the `fsSelection`
bit, two for `numberOfHMetrics`. That is a synthetic *input*, not a synthetic
oracle: what is under test is still nome reading a font, and the font it reads
is one a foundry could have shipped. Mutation confirms both: ignoring the typo
bit turns three rows red, indexing the tail past the first array turns two.

One row exists only to keep the others honest — if the two ascenders ever
agreed in this font, `ascender-switches-to-typo` would say nothing, and the
gate prints a note instead of passing quietly.
