# Modern colors at the paint boundary (D1168)

The conversion and destination contract is [CSS Color 4](https://www.w3.org/TR/css-color-4/),
particularly the [binary-search/local-MINDE algorithm](https://www.w3.org/TR/css-color-4/#binsearch).
`color-mix()` uses the existing Color 5 interpolation bookkeeping and Color 4
conversion arithmetic; this change does not alter computed-color serialization.

## Runtime path

`paintcolor.kin` reads the parser's retained color-space components through its
existing `mix-src-space` / `mix-src-comp` boundary. `gamut.kin` converts them to
sRGB with the existing Q24 converter, then performs the selected CSS gamut map.
The result becomes the existing four-cell straight RGBA paint representation.
HTML text, decorations, backgrounds, borders, currentColor and column rules use
that boundary through `usedtext.kin`. SVG solid color/fill/stroke and their
separate color-alpha channels use it through `svgstyle.kin`. Existing gradient
interpolation/admission contracts remain separate; stop colors retain their
existing reader. No native host gains policy or changes source.

The computed parser still retains Lab/LCH/Oklab/Oklch, predefined RGB/XYZ spaces,
missing-component information and unbounded intermediate values for later color
calculations. Mapping occurs when a supported solid paint is consumed. Legacy
RGBA values keep their existing path and byte representation.

For an out-of-gamut color, the mapper holds Oklab lightness and hue while
reducing chroma. It compares the clipped candidate to that candidate in Oklab,
using deltaEOK and a .02 JND. Lightness at or above one produces white; at or
below zero produces black. In-gamut sRGB coordinates remain unchanged. Scaling
rectangular a/b by the chroma ratio avoids an additional atan2/sin/cos round trip.
The final clip is the algorithm's local clip, rather than a replacement for its
chroma search. P3 green maps to byte RGB **(0,251,41)**; original-component
clipping would give **(0,255,0)**.

## Numerical contract

- CSS decimal scalars enter through the existing million-scale reader.
- Color conversions and gamut components use **Q24 (2^24)**; conversion matrices
  use the existing **Q28** coefficients. Lab normalization and turn-based hue
  conversion use the parser's existing boundary, with one rounded division.
- JND is **335544 / 2^24 = 0.0199999809265**. Epsilon is
  **1678 / 2^24 = 0.000100016594**. DeltaE's square root is floored, with less
  than one Q24 unit of square-root quantization. Differences already greater
  than one are rejected before squaring, since only the .02 comparison matters.
- Chroma-ratio products and squared distances use signed 64-bit intermediates;
  ratio division rounds half away from zero. The existing converter's admitted
  and saturating domains remain in force (64 whites for its power arithmetic,
  with its separately bounded Lab intermediates). At its maximum represented
  chroma the bracket reaches epsilon in at most 21 halvings.
- Final RGB rounds to **8-bit** channels, adding at most 1/510 per component.
  Alpha retains the existing **100000** scale at this boundary. HTML retains
  its floor to the packed alpha byte, while SVG keeps its separate Q16 alpha
  consumer. Existing packed-color PDF number encoding uses its established
  1/256 grid (255 is encoded as 255/256); this representation is retained for
  byte identity. That grid adds less than 1/256, and HTML alpha packing adds less
  than 1/255. These are additional to conversion and mapping error.

`bb gamut` measures the mapper against independent double arithmetic over a
fixed, quantized-input grid in all fifteen converter spaces. Input coordinates
are quantized before the independent calculation, so the measurement isolates
the runtime arithmetic and search from authored decimal parsing. The grid and
maximum measured errors are retained in the final evidence. It is a measured
domain, not a claim that every real-valued color has the same error bound.
The measured 1807 colors / 5421 components have maximum absolute sRGB error
**0.00010059536**, with at most one rounded byte of difference. The gate admits
at most **0.0002 / one byte** on that grid. The first measurement exposed a
reference round trip of already-Oklab coordinates through XYZ at L=0; preserving
the source Oklab coordinates and the direct Oklch polar conversion fixes that
reference error under Color4's same-space identity rule. All 24 pre-implementation
palette RGB byte results remain unchanged; the original floating rows and
initial measurement are retained separately.


## Independent references and original failures

The 24 palette colors and their numeric sRGB results were captured before the
runtime bridge was implemented. The independent Node oracle imports only Node
utilities and a SHA-pinned CSSWG conversion sample; it imports no nome code.
The data records its source URL and SHA. A second dense oracle exercises the
mapper directly. Six native laws cover in-gamut identity, representable range
and idempotence, lightness endpoints, local-MINDE's P3-green result, straight
alpha and mixed-weight alpha multiplication.

The engine has 28 new feature assertions and three nonempty SVG controls. All
28 feature assertions were RED on the frozen D1167 library. An initial inline
SVG fixture had no font/line placement and its nonempty controls exposed the
vacuous comparison; the recorded fixture control is excluded from feature RED
counts. Fresh engines and block SVG placement make the final comparison real.

Chrome156 print observations retain the original palette, SVG bars and all RGB
regions. They differ from the selected published-spec map, for example:

| Source | Original Chrome print RGB | Selected Color4 oracle RGB |
|---|---:|---:|
| `color(display-p3 1 0 0)` | 255,0,0 | 255,11,12 |
| `color(display-p3 0 1 0)` | 0,255,0 | 0,251,41 |
| `color(srgb 1.3 .2 -.1)` | 255,51,0 | 255,142,118 |
| `oklab(1 .2 .1)` | 255,187,171 | 255,255,255 |
| `oklab(0 .2 .1)` | 12,0,0 | 0,0,0 |

The new document consequently retains both its original browser reference and
an independent numeric-color sheet printed by Chrome. The generator checks
that the sheet differs only in independently calculated color declarations and
its font-relative path: geometry and text cannot drift. No earlier reference,
threshold, contract or manual oracle is regenerated or widened. The new sheet
has 24 background regions, a border region and three SVG solid-paint regions.

The initial white-only background crop produced relative ink difference 1 even
though the absolute channel error was one byte: Chrome's reference has zero
ink, while nome's existing PDF white encoding decodes one byte below white.
`acceptance-initial.json` retains that failure. The final white-card crop includes
its neutral left border below the text (16 × 16 px), giving the same relative metric nonzero reference
ink while still inspecting the white endpoint. All regional thresholds remain
0.012 MAE / 0.08 ink difference; no prior document or bound changes.

The first border-inclusive crop crossed label text and retained an antialiasing
failure (`acceptance-white-crop-control.json`). The final crop excludes that text;
its measured MAE is 0.00482 and relative ink difference 0.06743.

## Verification

The final tree passes **1949 engine assertions** and **1176 unit laws** in each
of Go, Rust and C#. All 31 new engine rows pass, with 28 original feature
failures and three SVG controls. Three compiled mutants independently turn the
new assertions RED; restoration hashes match, followed by full emission and the
exact-tree engine/unit runs. All 62 required/affected precommit gates pass
sequentially, including gamut, check, harnesses, identity, driver, acceptance-check
and acceptance verification. The check harness gains the two new module names;
its first missing-dependency failure is retained in the gate history.

Acceptance is **51/51**. All 50 earlier result records are unchanged as JSON
values, along with their contracts, primary references, thresholds and eight
manual references. The new independent sheet has exact text/pages and whole-page
MAE **0.00236739**; all 28 RGB regions pass. The frozen D1167 driver fails the new
contract on raster, text and regions. No existing engine or unit expectation
changes in this decision.

All **753 prior inputs** retain their PDF bytes across all four hosts: **3012
comparisons**, zero changes and zero host differences. This covers all 446 prior
tracked HTML inputs, 200 generated smalldocs, 100 SVG invoice variants and seven
books through 192 chapters. The inherited 744-input inventory is augmented with
nine tracked fixtures (five D1166 mask inputs and four D1167 variable inputs).
Their baseline is frozen in all four hosts; every inherited source hash is
rechecked and every frozen Go baseline witness repeats. Final snapshot module
bytes equal every current generated runtime module. Intended prior PDF changes:
**none**.

Eleven paired 100-document CPU rounds show no regression:

| Host | Before min / median / max (s) | After min / median / max (s) |
|---|---:|---:|
| Go | 1.333052 / 1.440149 / 1.520390 | 1.296878 / 1.393807 / 1.517406 |
| Rust | 0.630660 / 0.645131 / 0.666740 | 0.630139 / 0.641366 / 0.680943 |

The ranges overlap; no speedup is claimed. Each batch has 107 pages, and before/after
PDF byte totals match in both hosts. The raw samples retain load, wall time and
CPU time. Both standard benchmark entrypoints are recorded separately.
