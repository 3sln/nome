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

## SubsetLatin.ttf

Built from `LiberationSansBold.ttf` by `kin/scripts/subset`, which is the only
thing that should ever write it, and covered by the same SIL Open Font License
as its parent.

**A font that does not have everything**, which is the only way to test the
half of shaping that asks the font what it has. LiberationSansBold's Latin,
Greek, Cyrillic and Hebrew coverage is complete — every composite Unicode can
form in those scripts, it has — so two rules are unfalsifiable against it and
two mutations walked straight through the corpus (D296):

* decompose a character only when the font has no glyph for it;
* recompose a pair only when the font has a glyph for the composite.

So this keeps ASCII, a handful of combining marks, and **exactly one**
precomposed letter, `eacute`. Then

    e + U+0301   composes,        because the font has U+00E9
    a + U+0300   does not,        because it has no U+00E0
    U+00E0       decomposes,      because it has `a` and the grave separately
    U+05D0       is glyph 0,      because it has neither the letter nor parts

— four rules, four different answers, where the parent font gives one.

| file | sha256 |
| --- | --- |
| `SubsetLatin.ttf` | `bc64c02dcc057cdd95b35963b7b92560c7091df53001e614ae8edf7997e5b9f6` |

Rebuilt with `hb-subset` 14.3.1. It is committed rather than generated at gate
time because a corpus that depends on a tool's version is a corpus that fails
on someone else's machine for a reason that has nothing to do with nome.

## NotoSansArabicSubset.ttf

Noto Sans Arabic Regular, SIL Open Font License 1.1, subset with `hb-subset`
to the Arabic block plus ASCII and the two zero-width joiners:

    hb-subset --layout-features='*' \
      --unicodes="0020-007E,0600-065F,0670-06FF,200C,200D" \
      --output-file=test/fonts/NotoSansArabicSubset.ttf NotoSansArabic-Regular.ttf

**A JOINING SCRIPT IS THE ONLY WAY TO TEST A JOINING SHAPER**, and no font
nome could otherwise commit has one: every Arabic face on this machine is
Apple's or Microsoft's. This one carries exactly the features the Arabic
shaper reaches for — `ccmp`, `locl`, `init`, `medi`, `fina`, `rlig`, and
`kern`, `mark` and `mkmk` on the GPOS side — and it decomposes its letters
into skeleton plus dots through `ccmp`, so a run of three letters is six or
seven glyphs and a mistake in the joining shows up as the wrong skeleton
rather than a missing dot.

It also brought the class-based pair kerning (GPOS 2.2) that Liberation does
not have, which closed a mutation that had survived since P3.9b.

| file | sha256 |
| --- | --- |
| `NotoSansArabicSubset.ttf` | `2b567b6812766f95cb824b44e5db904cdc0c925c58e490b3e2e4a62ee9bd3193` |

## JoinOrderArabic.ttf

`NotoSansArabicSubset.ttf` with its GSUB lookup list **permuted** by
`kin/scripts/joinorder.py`, which is the only thing that should ever write it,
and under the same licence as its parent.

**A PLAN IS (STAGE, LOOKUP, MASK) AND THE STAGE IS A BARRIER** -- `rlig` runs
after the seven joining features because HarfBuzz pauses between them, not
because its lookups happen to come later in the font. In every real font they
do come later, so a shaper that sorted its plan by lookup index alone gives
the same answer and nothing in the corpus can tell the two apart.

So this font moves the ten `rlig` lookups in front of the joining ones and
remaps every reference to them -- the feature records and the nested
`SubstLookupRecord`s inside the chaining subtables. **HarfBuzz does not
notice**: its answers are identical to the parent font's, which is why the 35
cases are repeated verbatim rather than re-recorded. A shaper that ordered by
index runs `rlig` over letters that have not taken their joined forms yet, and
35 cases go red.

| file | sha256 |
| --- | --- |
| `JoinOrderArabic.ttf` | `2f9c6c352315acf5e883220d0da2b97bf3def742c3b96a7211e2c3c0b3b64750` |

## LiberationSansBold.woff2

Google `woff2_compress` 1.0.2's WOFF2 encoding of `LiberationSansBold.ttf`,
under the same OFL. Identical to `test/woff2/LiberationSansBold.woff2`; copied
here so acceptance documents use the existing pinned `fonts/` resource path.
Source checksum and regeneration command are in `test/woff2/sources.json` and
`kin/scripts/woff2font.py`.

## MirrorControls.ttf

B16's UAX #9 L4 fixture for `bb shape`. Rebuilt by `kin/scripts/mirrorfont.py`
with fontTools 4.69.1 from Liberation Sans Bold under its OFL: sixteen
characters, `≥`'s glyph kept but unmapped, and an `rtlm` feature that maps
`summation`, `lessequal`, `slash` and `greater` -- so HarfBuzz's two halves of
mirroring (the Bidi_Mirroring_Glyph where the font has it, `rtlm` on every
other glyph and not on one substitution put there) give different glyphs.

## TextControls.ttf

D1170 semantic CJK line-break probes. Rebuilt by `kin/scripts/textcontrolfont.py`
with fontTools 4.55.3 from Liberation Sans Bold under its OFL. Ten CJK/punctuation
code points map to the A outline and its advance; this deliberately artificial
font isolates Unicode break classes and CSS controls from fallback fonts.
It is used only in supplemental browser and engine probes.

D1171 adds **InvoiceSerif.ttf** (CSS family `Invoice`), derived from Adobe
Source Serif 4.005 at upstream commit
`80d3f8894c09c937bebfa9011247d2e1c79fd6f4`, file
`TTF/SourceSerif4-Regular.ttf` (SHA256
`e5a4ee6a3d87bb9024796be390c6771e2a0eb1883dae25effaf57ca01668e24b`).
The deterministic `kin/scripts/invoicefont.py` recipe (fontTools4.55.3)
maps digit cmap entries to the font's existing proportional glyphs, so default
figures are proportional and `tnum` selects the designed equal-width figures.
It changes no outlines, metrics or feature lookups, and renames the reserved
family. The SIL OFL copyright and terms are in `SourceSerif-OFL.md`.

The same recipe derives **FeatureControls.ttf**, **LegacyControls.ttf** and **LegacyClassControls.ttf**
from the existing OFL Liberation Sans Bold. ASCII plus sharp-s, semantic CJK
cmap aliases and explicit FEA substitutions make feature values, required
ligatures, partial position coverage, caps synthesis and East Asian switches
independently inspectable. The first includes GPOS kern=-128 plus a distinct
legacy kern=-256; the second omits GPOS and uses legacy kern=-128. Font names
are renamed. LegacyClassControls replaces the pair subtable with a version-0 format-2
class table (left A row offset 30, right V column 2, value -128).
Manifest SHA256 pins all four derived outputs. The independent
`kin/scripts/fontfeature-cases.py` records HB14.3.1 glyphs and LayoutUnit
arithmetic in `test/fontfeatures/cases.json`.

## InterVariable.ttf and RobotoFlexVariable.ttf

The variable-font corpus (D1299), SIL Open Font License 1.1
(`InterVariable-OFL.txt`, `RobotoFlexVariable-OFL.txt`), both subset with
HarfBuzz's `hb-subset` (14.3.1) from google/fonts' `ofl/` files -- no
fontTools here, and HarfBuzz's subsetter keeps the variation tables:

* `InterVariable.ttf`: `Inter[opsz,wght].ttf` (Inter 4.001, SHA-256
  29160a80…9031), `hb-subset --unicodes=20-7E`. Axes opsz 14..32 and wght
  100..900 with `avar`, `gvar`, `HVAR`, `MVAR`, and `GPOS` kerning with
  variation devices in `GDEF`. Its `.notdef` has no outline (the subsetter
  drops it), which is what the missing-glyph rows need.
* `RobotoFlexVariable.ttf`: `RobotoFlex[GRAD,XOPQ,…,wdth,wght].ttf` (SHA-256
  9b523f7d…8281), `hb-subset --text=" AHIOVWaeilnostvwx"
  --instance=XOPQ=drop,YOPQ=drop,XTRA=drop,YTUC=drop,YTLC=drop,YTAS=drop,YTDE=drop,YTFI=drop,GRAD=drop,opsz=drop`:
  wght 100..1000, wdth 25..151, slnt -10..0.

The oracle is HarfBuzz, run: `hb-shape --variations=…` for advances and
kerning, `hb-subset --instance=…` for every instanced outline and metric
(nome's instance agrees to within one font unit).

### Noto Sans Indic fixtures

The three unmodified Noto Sans faces use the SIL Open Font License 1.1
in `NotoSansIndic-OFL.txt`. Devanagari and Bengali are the D1324
font-pack faces. Tamil comes from the same upstream `noto-fonts` revision,
`ffebf8c1ee449e544955a7e813c54f9b73848eac`.

| File | SHA-256 |
| --- | --- |
| `NotoSansDevanagari-Regular.ttf` | `385e78e6359a9d88a0f243d53b1209d7548361ba2194e2b9ec779bcaa7e8949d` |
| `NotoSansBengali-Regular.ttf` | `6300c5370cd688b0641343de4c786de6d412bb6c578d129dae75e93a0322dcab` |
| `NotoSansTamil-Regular.ttf` | `6532db33b8b264abe3a098a40619feb489b5ddf5ab1d2b46e72b51eeb548001b` |

The shaping and engine gates use them to exercise Indic syllables,
OpenType script selection, and contextual substitutions and positioning.

### Noto USE and mark-order fixtures (B9)

Subsets of unmodified Noto faces from the same upstream `noto-fonts`
revision, `ffebf8c1ee449e544955a7e813c54f9b73848eac` (`hinted/ttf/`), under
the SIL Open Font License 1.1 in `NotoSansIndic-OFL.txt` (that revision's
licence), made with HarfBuzz 14.3.1's `hb-subset --unicodes=…`, which keeps
every GSUB/GPOS lookup the kept characters reach:

| File | Upstream face (SHA-256) | Kept | SHA-256 |
| --- | --- | --- | --- |
| `NotoSansJavaneseSubset.ttf` | `NotoSansJavanese-Regular.ttf` (`58aea15b…4c6a`) | U+0020, U+00A0, U+200B–200D, U+2060, U+25CC, U+A980–A9DF | `6807e0b3fdcebddc9e03a779b65a4ef17212a3ec0eae2909830a22f0928561d1` |
| `NotoSansBalineseSubset.ttf` | `NotoSansBalinese-Regular.ttf` (`9b82c9de…9577`) | the same and U+1B00–1B7F | `2bdef1d645aa996735849db239668dcc384c905f21a465d5c731a9632d1fac7f` |
| `NotoSansSinhalaSubset.ttf` | `NotoSansSinhala-Regular.ttf` (`a9665493…f7c`) | the same and the common Sinhala letters and signs | `7f6b8da31596956d288d0460938836a714714f3496665e9f1ca812beb9e674a6` |
| `NotoSerifTibetanSubset.ttf` | `NotoSerifTibetan-Regular.ttf` (`3dd3876c…fd7c`) | eight consonants, their subjoined forms, the vowels and signs | `f64decf26ea91243235f22750197f644e15979d4f823c6ff52c88a5f6bc0e125` |
| `NotoSansChamSubset.ttf` | `NotoSansCham-Regular.ttf` (`eac19ce3…c2f`) | U+AA00–AA5F | `a891db9079c90218477a67172046cff62b9c2341f04f380b6e5e7f317aa84e0b` |
| `NotoSansTeluguMarks.ttf` | `NotoSansTelugu-Regular.ttf` (`2c05072e…f7d`) | U+0C15–0C17, U+0C3E–0C56 | `44d1713d7fb28e40d38513f0dd2a7ea1c8f57abaf3d18bfca96efacc053e922b` |
| `NotoSansThaiMarks.ttf` | `NotoSansThai-Regular.ttf` (`404ddfb5…acc`) | U+0E01–0E03, U+0E31–0E3A, U+0E47–0E4E | `ba26b9adcd05084cb679c33b2703864b8750dbf6004555de588502e5965d41d9` |

The first five carry the Universal Shaping Engine's features in `java`,
`bali`, `sinh`, `tibt` and `cham` (`pref`, `rphf`, `blwf`, `pstf`, `vatu`,
`abvs`, `blws`, `pres`, `psts`); the Telugu and Thai ones draw the marks
whose modified combining classes `sh-ccc` permutes, shaped as Latin so only
normalization is under test. The oracle is `hb-shape`, run (`bb shape`, `bb
engine` "B9 complex scripts").

### Noto Indic, Khmer, Myanmar, Thai, Lao and Mongolian subsets (D1358)

Subsets of unmodified Noto Sans faces from the same `noto-fonts` revision
(`ffebf8c1ee449e544955a7e813c54f9b73848eac`, `hinted/ttf/`), under the SIL
Open Font License 1.1 in `NotoSansIndic-OFL.txt`, made with HarfBuzz
14.3.1's

    hb-subset --layout-features='*' --unicodes=KEPT --output-file=OUT IN

(`--drop-tables+=GPOS` for Mongolian, whose upstream GPOS has a lookup
offset past the table's end -- HarfBuzz's sanitizer drops it, and the
fixture is about GSUB joining). KEPT is always U+0020, U+00A0,
U+200B–200D, U+2060 and U+25CC, and then:

* for the six Indic scripts, the block's offsets 00–17 (signs and
  independent vowels), the consonants at 15, 16, 17, 1C, 1F, 24, 26, 28,
  2A, 2C, 2E, 2F, 30, 32, 33, 35, 37, 38, 39 (ka kha ga ja tta ta da na pa
  ba ma ya ra la lla va ssa sa ha), 3C–57 (nukta, vowel signs, virama,
  length marks), 5C–63 and 70–7F -- every conjunct and form those
  consonants reach, at a third to a half of each face;
* Khmer U+1780–17FF, Myanmar U+1000–104F, Thai U+0E00–0E7F, Lao
  U+0E80–0EFF, Mongolian U+1800–1842 and U+202F.

| File | Upstream face (SHA-256) | SHA-256 |
| --- | --- | --- |
| `NotoSansGujaratiSubset.ttf` | `NotoSansGujarati-Regular.ttf` (`8d5c22d7…e01fd6`) | `49005225475fe6a939e5ebc8649c793e60fd5077759a61db8d1a493944517c56` |
| `NotoSansGurmukhiSubset.ttf` | `NotoSansGurmukhi-Regular.ttf` (`bbde4d85…f596da`) | `d2a2ecd1f59cdee2ae589c1dc41f19458d17133b2ba493699c20b465c677a233` |
| `NotoSansKannadaSubset.ttf` | `NotoSansKannada-Regular.ttf` (`5c804033…168aea`) | `f7bf953d2d956bccfc035ffe2d1cdff2fcc1ced6ce8b98eb299cdd4657dee802` |
| `NotoSansMalayalamSubset.ttf` | `NotoSansMalayalam-Regular.ttf` (`42eb462f…6b513c`) | `5f4b01c15b260a38426c256e036c4a3723a953ff144c5731069430245ab56bae` |
| `NotoSansOriyaSubset.ttf` | `NotoSansOriya-Regular.ttf` (`b8d8bd78…28a0e0`) | `22e54061bb9dc41392934b65b59b83b774f635c5cd69b9d8adfb9c720ca8d3d1` |
| `NotoSansTeluguSubset.ttf` | `NotoSansTelugu-Regular.ttf` (`2c05072e…411f7f`) | `6343e6cdb9bd7f619e3fa05df6ce25f0d3cb751261e40afccb0860e0b8fc6146` |
| `NotoSansKhmerSubset.ttf` | `NotoSansKhmer-Regular.ttf` (`5c1ec068…c3c259`) | `cebec99125eedfd6e2e8bc9336e6976f0ede7095ee1eed826ff96955c1fe4941` |
| `NotoSansMyanmarSubset.ttf` | `NotoSansMyanmar-Regular.ttf` (`9dd2bc76…513a7d`) | `249005b9c3c245d0f07cf809a34a41a4a4e2e079c4b3dac7eb0e830794e2e56d` |
| `NotoSansThaiSubset.ttf` | `NotoSansThai-Regular.ttf` (`404ddfb5…9a4acc`) | `1bfd9d99c54da3980ec99ef214bf7201550777d5f7edd6b1df229d538ec3f59f` |
| `NotoSansLaoSubset.ttf` | `NotoSansLao-Regular.ttf` (`4a64d408…c57aa2`) | `52920f1af5c5569f8ce41f901b207683c5db75966e71fa42bc073de741b12311` |
| `NotoSansMongolianSubset.ttf` | `NotoSansMongolian-Regular.ttf` (`f82ad19e…6136d4`) | `d1ac337a4e6ec01b5161e63a6fcd0e888feb2a2254a80a657a4d668af5eee941` |

The Indic faces name the `*2` tags (`gjr2`, `gur2`, `knd2`, `mlm2`,
`ory2`, `tel2`; Gujarati and Malayalam the old tags too), Myanmar `mym2`,
Khmer `khmr`; between them they reach mark filtering sets (Kannada `akhn`),
mark attachment classes through coverage-format chains (Oriya `pres`),
Malayalam's pre-base Ra and dot reph, Telugu's ZWJ reph and Khmer's `cfar`.
The oracle is `hb-shape` (`bb shape`, `bb engine` "B9 complex scripts").

### Legacy Indic and pre-OpenType Thai faces (B9, D1363)

Made from the faces above with fontTools 4.55.3 (`pip install
fonttools==4.55.3` in a scratch venv; SIL OFL 1.1 like their sources,
`NotoSansIndic-OFL.txt`), by two scripts here, deterministically:

    venv/bin/python -I test/fonts/legacy-indic.py test/fonts test/shape/runs.txt
    venv/bin/python -I test/fonts/thai-pua.py test/fonts/NotoSansThaiSubset.ttf \
        test/fonts/NotoSansThaiPUA.ttf

`legacy-indic.py` subsets each Indic face to its script's `bb shape`
characters and renames its GSUB and GPOS `*2` script to the pre-2005 tag
(`dev2` to `deva`...), so HarfBuzz and nome shape it by the old
specification's rules (`is_old_spec`); no OFL face pinned here ships only the
old tags. 42 of its 206 cases shape differently from the same subset under
the `*2` tag. `thai-pua.py` drops the Thai face's GSUB and maps the
private-use code points HarfBuzz's `do_thai_pua_shaping` uses (Windows
U+F700-F71A, Mac U+F88C-F898 for the shifted-down-left tones) to the
face's own shifted and descender-less glyphs, as pre-OpenType Thai fonts did.

| File | Source | SHA-256 |
| --- | --- | --- |
| `NotoSansDevanagariLegacy.ttf` | `NotoSansDevanagari-Regular.ttf` | `c3d96683a2bcf1c9049a4f309e10f4b1c77dd15290f09022a040642408367db8` |
| `NotoSansBengaliLegacy.ttf` | `NotoSansBengali-Regular.ttf` | `08075f250839b906c5c3095c8f4945277fb96aaacdaff0fe140c6d30333eeab2` |
| `NotoSansGujaratiLegacy.ttf` | `NotoSansGujaratiSubset.ttf` | `47d8c17b167a2da1ad49441ab8b1b9ef5caf566d337b7788f27a18bb770cd2ef` |
| `NotoSansGurmukhiLegacy.ttf` | `NotoSansGurmukhiSubset.ttf` | `fd73cae947dcc8ffd5ecce291134248e9f84f24ff859e587ffa2f0ea4c9ad464` |
| `NotoSansOriyaLegacy.ttf` | `NotoSansOriyaSubset.ttf` | `40881b561345167450fccd84e0ab40cdbf9e89fa80933cde09ea17413ce2388d` |
| `NotoSansTamilLegacy.ttf` | `NotoSansTamil-Regular.ttf` | `1873bfbdd1f8af55b824a52077020fae97cdfa2f0f9459fb4445dc84dd28442f` |
| `NotoSansTeluguLegacy.ttf` | `NotoSansTeluguSubset.ttf` | `7f4c90654d9ebfbd4211f75907d4c440031c2ff163b89ff22e456da25c47181a` |
| `NotoSansKannadaLegacy.ttf` | `NotoSansKannadaSubset.ttf` | `ce2fc125ed4747b1f4dd886ac853b1a84c30a33b0a052b9765f2088ba60ba6f2` |
| `NotoSansMalayalamLegacy.ttf` | `NotoSansMalayalamSubset.ttf` | `661cda9ee5c2c496de8a26d3c71fff309fbe29b4cb61afe849f39fdd353f348d` |
| `NotoSansThaiPUA.ttf` | `NotoSansThaiSubset.ttf` | `ffa92813a33023ae152a308c48aa6c031bd6dc4f13e2839ba69a5c26ff7a2424` |

### Syriac and the context positioning formats (D1455)

`NotoSansSyriacSubset.ttf` is the unmodified `NotoSansSyriac-Regular.ttf`
from the same `noto-fonts` revision (`ffebf8c1…`, `hinted/ttf/`, SHA-256
`7e05622602dd5333006807f61b30452a94cca0a0791047a120edff00cf189082`; SIL Open
Font License 1.1, copyright Google Inc. in its own `name` table, the licence
text in `NotoSansIndic-OFL.txt`), made with HarfBuzz 14.3.1's

    hb-subset --layout-features='*' \
      --unicodes="0020,00A0,0300-036F,0640,0700-074F,0860-086A,200B-200D,2060,25CC" \
      --output-file=test/fonts/NotoSansSyriacSubset.ttf NotoSansSyriac-Regular.ttf

It names `syrc`, so HarfBuzz's Arabic shaper takes its text, and it has the
three features no Arabic face has -- `fin2` (an alaph after a letter that
does not join it), `fin3` (after dalath or rish) and `med2`. It is a test
fixture only; nothing in the default build or the packs bundles it.

Two more are BUILT, with fontTools 4.55.3 as above, deterministically:

    venv/bin/python -I kin/scripts/contextposfont.py
    venv/bin/python -I kin/scripts/joinstage.py

`ContextPosLatin.ttf` is Liberation Sans Bold's ASCII letters with nothing
but GPOS 7.1 and 7.2 lookups (and four single adjustments only they reach),
because no shipped face has plain contextual positioning by glyph or class.
`JoinStageSyriac.ttf` keeps six characters of the Syriac subset and appends
to `fina` a chained context reading `init`'s output, which HarfBuzz's pause
between the two features keeps from matching (`bb shape` survivor A7). Both
are under the SIL OFL 1.1 of their sources.

| File | Source | SHA-256 |
| --- | --- | --- |
| `NotoSansSyriacSubset.ttf` | `NotoSansSyriac-Regular.ttf` | `0493918859f89cb234eb4248ea6a22f16727d56d0a71b7f728f01e0fa81bbd66` |
| `ContextPosLatin.ttf` | `LiberationSansBold.ttf` | `61611db54a17a1ce97c1d55ace446007665ee9b391b3ee371eb4a35df716fffa` |
| `JoinStageSyriac.ttf` | `NotoSansSyriacSubset.ttf` | `c1fb54fa03420ddd294f3caed4c57a6aa19f94841698088a1621fb68ea0671af` |

### NotoSansCJKjpVertical.otf (B9)

A subset of the D1324 font pack's pinned Noto Sans CJK JP Regular
(`68a3fc98…75b5`, `noto-cjk` revision `f8d15753…`), SIL Open Font License 1.1
in `NotoSansCJK-OFL.txt` (the pack's pinned licence, `6a73f954…2bf2`), made
with HarfBuzz 14.3.1:

    hb-subset NotoSansCJKjp-Regular.otf --layout-features='*' \
      --text="日本語縦書きテスト漢字永「」『』（）、。ー〜…㎝ⅠABCabcxyz0123456789 ()!?：；"

SHA-256 `05a0f56f212069515f5f4a594954fa7281410022a4dd14ed0c6d8e9f5b401384`,
28,256 bytes. It is the vertical-text fixture because it carries everything
`nome.vertical` reads: a CFF outline with `VORG` (vertical origins), `vhea`
and `vmtx` (vertical advances), and `GSUB` `vert`/`vrt2` (the brackets,
the ideographic comma and full stop and the prolonged sound mark have
vertical alternates; `㎝` and `Ⅰ` have `VORG` origins of their own, 772 and
866 against the default 880). The oracle is `hb-shape --direction=ttb`, run.

### NotoSansCJKjpEmphasis.otf (B14, D1371)

A second subset of the same pinned Noto Sans CJK JP Regular (licence as
above), made with HarfBuzz 14.3.1 for the emphasis-mark and hanging
punctuation rows (`bb engine`'s `B14 emphasis` and `B14 hanging`): the
vertical fixture's text plus the marks css-text-decor-4 3.1 names, some kana
and the punctuation 3.1 keeps:

    hb-subset NotoSansCJKjp-Regular.otf --layout-features='*' \
      --text="日本語縦書きテスト漢字永「」『』（）、。ー〜…㎝ⅠABCabcxyz0123456789 ()!?：；•◦●○◉◎▲△﹅﹆かなひらがカタ！？#%&@§　"

SHA-256 `8ecf34759ebf66a72a598de2e20fca7c70b09252edb9254c4297d36808af91e1`,
34,400 bytes. Its glyph ids are its own (語 113, ● 45, ﹅ 129, • 33 at 340
units); the oracle is `hb-shape`, run.
