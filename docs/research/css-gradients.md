# CSS gradients as production images (D1160)

CSS Images [Level 3](https://www.w3.org/TR/css-images-3/#gradients) is the
interpolation contract. [Level 4](https://www.w3.org/TR/css-images-4/#conic-gradients)
supplies conics, two-position stops and explicit `in srgb`. Other interpolation
spaces/methods are deliberately not admitted by the gradient renderer in this
slice. They are not silently interpreted as sRGB.

## Pipeline and consumers

`gradientname.kin` recognizes the six functions through CSS token/name decoding.
The cascade records image-bearing declarations, and resource plans assign one
image slot to each gradient, just as to each URL or image-set. The old fixture
that skipped a gradient consequently moves its subsequent URL from slot 2 to 3;
its expected layer number remains 4. The generated-content mock likewise expects an image before its text and URL,
where it previously skipped the unsupported gradient. Generated content uses the same numbering. `image-set()` selects gradient
candidates through the existing density chooser before creating their identities.

Kin creates internal percent-encoded data-image identities; the existing resource
registry transports their bytes. No native host parses a gradient. The parsed
asset has absent natural lengths and no aspect ratio. A negative ratio marker
(-1160, zero) distinguishes these assets in the existing sparse intrinsic tail;
it never represents a geometric ratio. Projection resolves each asset at its
used image viewport and reuses the existing vector Forms and tiling lattice.

The consumers are background-image/shorthand layers (size, position, repeat,
origin and clip), list-style-image, and generated/replacement content images.
Single pseudo-image dimension bytes stay in a gradient-only extension of the
existing generated-image metadata, separate from alternative-text fields. Layout
receives DOM text alongside its existing grid-name text so it can read them.
Intrinsic-free markers use CSS2.2's 1em square default; Chrome156 instead paints a
7px square for the 16px test font, an independently observed browser discrepancy.
Element content replacements retain explicit author dimensions. Pseudo dimension
expressions use the inherited font/root and a known author containing size;
unknown percentage bases retain the existing automatic fallback.

There is no production border-image paint consumer (D1151). This change does not
invent one. Likewise it adds no mask-image or shape-image renderer.

`gradientcontext.kin` freezes currentColor and relative lengths through the
cascade, including pseudo values, before identifying an image. Ancestor font-size
resolution uses the shared CSS math reader, and percentages stay dependent on the
used image geometry. Stop and position calculations accept length/percentage
math. In `<angle-percentage>` math, parsed percentage literals become angles
with a one-turn basis before evaluation; ordinary angle consumers retain their
existing type checks. Wide intermediate scaling avoids overflow in large stop
positions. Direction/from angles reduce modulo a turn in the evaluator’s
wide representation before narrowing; conic stops retain authored turns.
All runtime policy remains kin. The four hosts only pass existing config
values and the DOM-text arena; their line counts do not grow.

## Geometry, stops and numerical contract

Linear directions use the existing gradient-line construction:
L = |W sin A| + |H cos A|, direction (sin A,-cos A), endpoints centered on the
image. A corner direction is atan2(signX*H, signY*W), perpendicular to the
opposite diagonal, not the vector towards the corner. On 200x100px,
`to top right` is 26.565 degrees (1700 units at 1/64 degree).

Radials reuse circle/ellipse, closest/farthest side/corner and explicit-radius
geometry. Percent radii use their respective axes. Centers use position grouping,
including reordered keywords, offsets, outside positions and calc expressions.
Negative stops are retained until clipping to the nonnegative radial domain.
Zero-width ellipses with nonzero height become mirrored axial shadings with
percentage stops resolved to zero. Zero circles use an infinitesimal positive radius: percentage stops resolve to
zero while authored absolute stops remain radial. Zero-height ellipses use the last color,
or the premultiplied average for a repeating image.

Two-position stops expand first. Missing endpoint positions default to 0/100%;
then given positions (including hints) are clamped monotonically; only then are
unpositioned runs distributed. Equal positions remain separate color records,
so a hard edge never becomes a positive-width transition. Hints use the existing
power-law weighting. Repetition uses the difference between the fixed last and
first stops, with floor-modulo wrapping on both sides of zero. The finite table
covers the image's complete projected/radial extent. A table requiring more than
32768 repeated rows takes the CSS repeating-average fallback. Authored stop/hint
rows are bounded at 256 and source bytes at 65536.

Interpolation is premultiplied sRGB, then unpremultiplied for PDF color. Alpha
stays Q16 for the shading mask. Fully transparent endpoints borrow the neighboring
visible chroma; hidden blue never darkens an opaque-red-to-transparent fade.
Opaque unhindered intervals remain exact axial/radial stitching functions.
Alpha/hint intervals are sampled at 1/256 weighting increments, with bisection
in the original position space. Endpoints, hard stops and hints remain explicit.

The approximation bounds below are relative to the shared fixed-point hint and
geometry calculations; their existing power/trig approximation error is additional
(D411/D403). The position grid is 1/64 CSS px, or 1/64 degree for conic stops. In intervals
where this grid does not collapse samples, each true premultiplied component and
alpha changes by at most 1/256. The product of linear unpremultiplied color and
alpha adds at most 1/1024 between samples; byte color rounding adds at most
1/510. Thus component error is bounded by 5/1024 + 1/510 plus Q16 rounding
(<0.0069). If a steep hint or hard transition collapses into a grid cell, its
larger error is confined to that one position cell; it is not claimed to obey
the smooth-interval bound. Geometry uses nome's existing LU/trig rounding.

## Conics: native Type 4 meshes

Separate filled triangles initially produced antialias seams (matrix region RGB
MAE 0.0326–0.0483). The final representation is one native PDF Type 4 triangle
mesh per image. No raster image is created. Each angular sector is constant in
premultiplied color, split at all stops and repeat seams, at most one degree
wide, and further divided so adjacent RGB and alpha components differ by at
most one byte. All three vertices of a triangle receive the sector's midpoint
color, avoiding spurious radial interpolation at the singular center. A matching
gray mesh supplies the alpha soft mask through D1152's resource/mask machinery.

For an interval not capped by the angular grid, the sector midpoint error is
at most half a color byte and half an alpha byte; packing adds another half byte.
Composited component error is conservatively at most 4/510 plus Q16 rounding,
in addition to the stop interpolation bound above (one byte for color and one
for alpha, including midpoint and mask quantization). Capped intervals are confined to a 1/64-degree cell. The center itself
has no unique angular value. The outer radius is twice the L1 bound on distances
to image corners, so every outer chord stays outside the rectangular image even
at the maximum one-degree step. The mesh is clipped to that rectangle. Coordinates
are quantized to 32 bits over the enclosing radius box; the additional coordinate
error is less than its decoded extent divided by 2^32-1, plus PDF-number rounding.
The admitted outer radius is at most 536870911 path units, checked in wide
arithmetic before triangle allocation. RGB/gray meshes share the same quantized triangles, with deterministic object order.

## Independent references

Three new acceptance documents cover an invoice header, annual-report cover and
striped parcel label. Their Chrome156 print references are appended without
regenerating any of the previous 36 records or changing any earlier threshold,
manual oracle or exception. The corpus's original Chrome155 pin remains attached
to those original records; each new record separately identifies Chrome156.

The supplementary matrix has 24 RGB regions at 288dpi, and a content-consumer
sheet compares element and pseudo-image viewports. All sources and independent
reference records are committed. Chrome's zero-period repeating linear/conic
print output is last blue, contrary to CSS Images 3's explicitly specified
trapezoidal premultiplied average. The checker reports those original scores and
also compares against independent uniform RGB references calculated from the
spec: red/white/blue = (191,128,191), red/blue = (128,0,128). It does not alter
Chrome's stored pixels, enlarge a threshold or fit geometry to nome's output.
The zero-width ellipse with absolute 10px/50px stops similarly retains the
original Chrome-blue result and uses a direct mirrored-distance RGB oracle
from CSS Images 3's degenerate-radial rule.

## Verification record

The final suite has 1,779 engine checks (46 gradient rows) and 1,108 laws
in each of Go, Rust and C#. Four compiled assertion-RED mutants cover corner
geometry, premultiplication, repeat periods and premature angle narrowing.
Acceptance-check and offline verification pass 39/39, retaining all previous 36
passes. Five gradient documents agree byte-for-byte across four hosts, contain
no raster image objects, and pass 29 RGB regions; worst regional MAE is
0.010343 against the unchanged 0.015 bound.

All 726 unaffected inputs (419 tracked HTML sources, 200 smalldocs, 100 SVG
invoice variants and seven generated books) match the frozen D1159 Go driver in
all four hosts: 2,904 comparisons with zero changes. Seventy-two precommit gates
and an explicit four-host build pass; post-commit drift is the final check before
push. Native hosts shrink by 70 bytes and five lines in total.

Eleven alternating before/after API CPU pairs measure 200 smalldocs and a
48-chapter book. Smalldocs min/median are 2.224198/2.241346s before and
2.221363/2.232332s after (-0.127%/-0.402%). Book min/median are
2.113970/2.139909s and 2.108048/2.143153s (-0.280%/+0.152%). These are effectively
unchanged. The requested `smalldocs.sh 200` entry point also completes: one-process
Rust CPU is 1.1595s; Go process CPU is 2.210s. Its per-process Rust arm is below
timer resolution, so that arm supports no throughput claim. Chrome full-job CPU
is 14.980s across the 200 interleaved documents. `bb bench-doc 12 3` completes
with 4,740 elements, 705,026 PDF bytes and 525.5ms best wall time.

Final gate counts, mutations, PDF hashes and performance samples are recorded in
`data/d1160/`. All gates are run sequentially in the foreground under the brief's
900-second cap, with exit zero and no FAIL required. Post-mutation source
restoration, emission and complete unit/engine checks precede the commit;
post-commit drift precedes push. Temporary builds and logs belong to this task
and are removed after their evidence is recorded. The 10GiB disk floor applies
to every stage.


D1163 adds the border-image consumer left open by D1160. Gradient slices keep
the full resolved source viewport and reuse its vector Form/shadings through
cropped PDF lattices. See [border-images.md](border-images.md).

## B23: interpolation methods

css-images-4 3.1 adds `<color-interpolation-method>` to all six functions,
anywhere in the first argument: `in <space> [<hue-method> hue]?`. `cg-paint`
takes it out of the tokens at the function's own nesting level (a stop's own
`color-mix(in ...)` keeps its method), refuses a second one, an unknown space
and a hue method on a space without a hue (css-color-4 12.4), and otherwise
interpolates in that space:

* Every stop is parsed once into a `nome.mix` row in its own space
  (`cg-color`, with `mix-src-*`), so an out-of-gamut `oklch()` stop keeps its
  chroma, and the row is converted into the interpolation space by `mx-into`
  -- the same conversion, missing-component carry and powerless-hue rule
  `color-mix()` uses. Its painted sRGB bytes (gamut-mapped by D1168's
  `gm-srgb`) are kept for the paths that need one colour.
* A sample between two stops is one css-color-4 12.3-12.4 step (`mx-step`) at
  the hint-adjusted weight, gamut-mapped to bytes. A sample whose alpha is
  nought keeps the visible neighbour's colour, as the sRGB path does, so the
  native shading's colour and its gray mask stay independent.
* Samples are candidates at every 1/256 of weight (the existing bisection in
  position); `cg-prune` keeps one only where the straight line a PDF stitching
  function, an SVG stop list or the raster shading draws between the kept rows
  -- linear in position, in sRGB bytes -- would miss a dropped candidate by
  more than one byte, or an alpha by more than 1/256, with at most 64
  candidates spanned by one line. An OKLab red-to-blue strip keeps about a
  dozen rows (the 256 candidates would make a 40 KB PDF per gradient).
* With no method, stops that are all legacy sRGB colours (named, hex, `rgb()`,
  `hsl()`, `hwb()`, `device-cmyk()`'s naive sRGB) interpolate in sRGB on the
  original exact path, byte-identical to before; anything else interpolates in
  OKLab, css-color-4 12.1's default. Before B23 a modern stop colour made the
  gradient paint nothing.
* Conic meshes read the same rows. Repeating gradients wrap the same rows. A
  zero-period repeating gradient still paints the sRGB average of its stops
  (css-images-3's average is not restated for other spaces).

Engine rows `b23 gradient: ...` check the OKLab midpoint of red and blue
(OKLab (0.53998, 0.0962, -0.09284), sRGB (140, 83, 162)), srgb-linear's
(188, 0, 188), hsl's shorter and longer arcs, oklch longer through green,
radial and conic midpoints, premultiplied red to transparent, the three
refusals, a nested `color-mix()` method, and the same midpoint in PNG output
and in the SVG output's stop list.
