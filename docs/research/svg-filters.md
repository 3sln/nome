# SVG filter graphs (B19)

Source: [Filter Effects 1](https://www.w3.org/TR/filter-effects-1/), vendored at
`test/clip/filter-effects-1.html`, sections 5 and 7-15. Implementation:
`kin/svgfilter.kin` (compile and resolve), `kin/filtergraph.kin` (vector
lowering and the raster island), `kin/filterpaint.kin` (the `filter` scope,
op 47, now carries kind-10 instructions whose resolved graphs follow the
five-cell instructions in the same command).

## Two stages

A `<filter>` compiles to an unresolved program where region and subregion
values are Q16 fractions (objectBoundingBox) or 1/1024 px lengths
(userSpaceOnUse), and lengths inside primitives are Q16 numbers in
primitiveUnits. It is resolved against the element's bounding box when the box
is known: at once for SVG (`sg-filter`, the geometry bounds, or the content's
bounds for a container), at paint time for HTML (`fv-push-box`, the fragment's
border box, whose top left is the user-space origin). HTML programs ride in
the radii table as effect-11 records, five cells each, after the element's
effect-4 instructions, so no host arena changed.

Defaults follow §8 and §9.4: the filter region is -10%/-10%/120%/120% of the box
(computed exactly from the box, not through a Q16 fraction: 0.1 in Q16 put the
region's edge 0.002 px inside a pixel boundary and added a column), and a
primitive subregion is the union of its inputs' subregions, or the filter
region when an input is a standard one, when there is no input, and for
feTile. Every intermediate result is clipped to the filter region.

## Vector where exact

`fq-native` evaluates the graph symbolically: each result is a list of items,
the SourceGraphic translated by an offset or a flood, each clipped to a
rectangle. Floods, offsets, merges, `over` composites, pass-throughs (a zero
or negative blur deviation, a zero radius, an identity matrix or transfer) and
unsupported primitives (empty) have item lists. The page then gets the
SourceGraphic's own paint under a translation and a rectangular clip, and the
floods as fills (a translucent one as an opaque fill in an alpha group). A
stack in linearRGB is admitted only when every layer above the lowest is opaque:
there the two colour spaces agree, and antialiased edges are coverage, not a
filter value.

## The raster island

Everything else runs on the D1343 surface: premultiplied RGBA8, integer
arithmetic, one grid over the filter region. The grid is 96 dpi of the space
the island is placed in times the square root of the CTM's determinant, so an
SVG drawn at 1.5x samples at 144 dpi. `fc-tape-budget` now tracks transforms
(op 13/14) and a picture placed by `dl-image` passes its placement scale into
its own tape. Limits: 2400 dpi, 4,194,304 pixels (the dpi steps down by tenths),
never below 12 dpi (the paint stays unfiltered then), and the region is clamped
to the page or picture box plus half its size on each side, under a
scale-and-translate CTM.

The island is drawn under a 96/dpi scale with integer pixel coordinates, so its
pixels sit on device pixels. Poppler's Splash rounds an image's far edge
outward (`floor(x) + 1`), which stretched a 289-pixel island over 290 device
pixels and leaked a 90% column at the far edge of every sharp result (485 to
1,641 differing pixels on resvg's 240 px squares). The image box is inset by one
layout unit (1/64 of an island pixel) on each side; Splash then maps it one to
one, and any other viewer draws it 1/32 of a pixel smaller overall.

Colour spaces: one 256-entry table each way through `cv-srgb-to-linear` and
`cv-srgb-from-linear`, applied to unpremultiplied bytes; each primitive converts
its inputs to its own color-interpolation-filters space (initial linearRGB,
`auto` is linearRGB) and the last result goes back to sRGB.

Primitives: feFlood; feOffset (rounded to whole island pixels, half away from
zero); feGaussianBlur (`nome.blur`'s three fractional boxes, a new
`bu-blur-axes` for two deviations, a deviation past the grid capped at it);
feComposite (every operator; arithmetic on premultiplied bytes, clamped, colour
clamped to alpha); feMerge; feColorMatrix (matrix, saturate, hueRotate through
`nome.filter`'s matrices, luminanceToAlpha with §9.6's 0.2126/0.7152/0.0722; an
invalid type is matrix); feBlend (`nome.blend`'s sixteen B functions in §9.5's
premultiplied formula); feDropShadow; feComponentTransfer (four 256-byte
tables built at compile time, gamma through `po-pow`); feMorphology (separable
min/max); feTile; feTurbulence (§9.21's code in Q16: the Park-Miller lattice and
gradients are exact, the normalisation, s-curve and interpolation round);
feDisplacementMap (nearest sample). feImage, feConvolveMatrix and the lighting
primitives are transparent black.

## resvg

`bb resvg` gains 71 filter cases of the 407 self-contained ones in resvg's
`tests/filters`: 60 matches and 11 recorded differences, each with its reason in
the manifest. A Go-only sweep of all 407 (scratch harness, same tolerance)
matched 103 before B19 and 275 after. The remaining differences by class:
feImage (not evaluated), the lighting primitives and feConvolveMatrix (not
evaluated), `<filter href>` (not in Filter Effects 1), FillPaint/StrokePaint
(resvg paints the SourceGraphic), BackgroundImage (not captured), a missing
reference (§5 ignores the chain, resvg drops the element), §9.4's union
subregion versus resvg's filter region, whole-pixel offsets on the island
(feTile after a half-pixel offset), exact vector offsets versus resvg's snapped
ones, stitched turbulence in Q16, and the 1.5 px frame's antialiasing that B17
already recorded.

## D1396: convolution, lighting, sub-pixel offsets

feConvolveMatrix (§9.9), feDiffuseLighting and feSpecularLighting (§9.12,
§9.19) with feDistantLight, fePointLight and feSpotLight run on the island
(types 14-16). Lighting is integer-only: §9.12's Sobel normals (the edge
kernels are the interior one with the missing neighbour dropped, factor
2/(weights x span), which reproduces every row of the spec's table), unit
vectors in Q16 through an integer square root after scaling the largest
component to 2^20, powers through `po-pow`. Light positions in primitiveUnits
become 1/1024 px at resolve time (z under objectBoundingBox by the box's
normalised diagonal) and island pixels at evaluation (x dpi x 2/3 for Q16).
feOffset (and feDropShadow's offset) no longer rounds to whole island pixels:
a fractional offset samples bilinearly.

A Go-only sweep of resvg's lighting, light-source, convolve, offset and tile
directories (118 cases): every feDiffuseLighting case matches, and all but
four lighting/light-source cases (resvg reads objectBoundingBox light
positions as user units, and treats specularExponent outside 1-128
differently). No feConvolveMatrix case matches, and not for the convolution:
each fills the filtered element with a `<pattern>`, whose resolved Form
(op 31) the island cannot rasterise, so the element keeps its unfiltered
paint; the same graphs over a plain fill match. Twenty lighting and two
radial `fr` cases joined `bb resvg`.

## D1401: feImage, paint-server paints, pattern sources, backdrop url(), native `<filter>`

**Tapes in a graph.** A resolved graph can now carry display-list tapes the
island renders on its own grid: a feImage primitive's params are
`[element n tape...]`, and a header fill or stroke cell of 1 (a paint server)
means the server's tape follows the last primitive (`sf-tapes` lists them,
`sf-retape` rewrites them). The SVG painter (`sg-filter`) draws them after
resolution, `si-expand` expands them like the scope's content (groups to
Forms, patterns to `dl-pattern-form`, embedded rasters to rows), and
`fc-tape-budget` lowers them (nested filters, picture variants) before the
island runs. HTML graphs (`fv-push-box`) have no painter: their feImage stays
transparent.

**feImage** (§9.15). An element href is drawn as a `<use>` would draw it
(inheriting from the feImage), moved to the primitive subregion's x and y --
resvg's 21 element-reference cases fix that: `with-x-y` moves by the given x,
`link-to-an-element` and `on-group-with-child-outside-of-canvas` by the default
subregion's origin, which is the filter region's. Any other href is bound as an
`<image>`'s (`sr-image-like`: fetched through the resolver for an inline SVG,
only `data:` for an image's SVG, secure static) and fills the subregion with
its preserveAspectRatio. An image-rendering scope (45/46, now honoured by
`rdl-walk`) makes the samples bilinear, §9.15's recommendation; resvg's
`embedded-png` differs by 35,181 pixels under nearest sampling and 4 under
bilinear. A self-reference, a reference loop through other filters, and a
missing element are transparent black (resvg draws the element unfiltered;
two cases recorded).

**FillPaint/StrokePaint** (§9.2): a gradient or pattern over the filter region,
its objectBoundingBox the filtered element's. resvg paints the SourceGraphic
for all of these (its cases say "UB"); nome follows the spec and the existing
`in=FillPaint` row keeps its reason.

**Pattern sources.** `rdl-pattern-form` rasterises `dl-pattern-form`: the path
(or its stroke outline) as a clip over the pattern's Form drawn at every cell
the clip's device box reaches (at most 4,096 cells, else refused as before).
Every resvg feConvolveMatrix case fills with a pattern; 12 of 25 now match
(the rest are the recorded convolve differences: an order, kernel or target in
error is a pass-through in nome, nothing in resvg).

**backdrop-filter: url(#f)** compiles like `filter`'s, rides in the radii table
as effect-12 records, is resolved against the border box in `fv-put-backdrop`
and follows the instructions in op 49 (`[49 len x y w h count program graphs
path]`); `fc-backdrop-budget` runs it over the captured backdrop at 96 dpi.

**Unused Forms.** `si-drop-unused` (after every page is lowered) empties each
row only a filter scope reaches -- the scope's SourceGraphic group, its tapes'
pictures, and every picture above a scope (each was lowered into a variant) --
unless a lowered page, a pattern row, or a row outside that set names it. A
blurred rect in an inline SVG wrote four Forms and now writes two (the lowered
SVG and the lowered group).

**Native `<filter>` in SVG output.** When `sf-exportable` admits a graph (no
tapes; inputs SourceGraphic, SourceAlpha or results; feFlood through
feDisplacementMap except `lighter`, turbulence only in user units about the
origin, displacement with one scale), `fc-graph-budget` also carries it as op
53 `[size graph source...]` before the lowered paint and 54 after; PDF and
raster ignore the pair and draw what is between, `so-walk` writes the graph as
`<filter>` (user-space units, explicit subregions, `rN` results, transfer
functions as 256-entry tables) over the source and skips the lowered paint.
feImage, FillPaint/StrokePaint, BackgroundImage, lighting and
feConvolveMatrix keep the island image.

**BackgroundImage** was still transparent black after D1401 (see D1409).

## D1409: BackgroundImage, resvg's loop rule, feImage on HTML graphs

**BackgroundImage and BackgroundAlpha** (§9.2: `the back drop defined by the
current isolation group behind the filter region at the time that the filter
element was invoked`). The paint before the filtered element is the prefix of
the tape the scope is lowered in (`fc-tape-budget`'s `out`), now passed to
`fq-run`, which captures it on the island's own grid (`bt-group-capture`,
`nome.backdroptape`) only when a primitive reads -3/-4
(`sf-reads-backdrop`); the colour and its alpha follow the FillPaint and
StrokePaint planes, so `fq-input` and `fq-primitive` kept their signatures.
The capture starts after the innermost open group that isolates (alpha below
255, a blend mode or `bv-pack`'s isolated bit, which HTML sets for stacking
contexts) or an open mask, else at the tape's start; a group opened by the
last command is the filtered element's own (dlbuild writes it just before the
scope) and is skipped. Only the transforms opened after the start are
inverted, so the backdrop lands in the filtered element's user space.

Two structural facts made the earlier attempt impossible and are now handled.
Every SVG `<g>` that needs a group is a Form of its own, so a group's tape
starts at the group: that is exactly the isolation boundary, and an SVG
document's backdrop never reaches the HTML behind it. But the filter's own
alpha-255 wrapper was a Form too, which put the scope alone in a tape with an
empty prefix; `si-backdrop-scope` now keeps that wrapper inline when its graph
reads the backdrop (no other document's bytes change). Left: an SVG element
whose own opacity, blend or mask group wraps its filter still has that group
as a Form, so it sees an empty backdrop (parking lot).

Browsers and resvg: Chrome treats both inputs as transparent black, and resvg
v0.50 maps them to SourceGraphic (`parse_in` warns they are unsupported).
nome follows Filter Effects 1. resvg's `in=BackgroundImage` therefore matches
(its backdrop and SourceGraphic are the same square); `in=BackgroundAlpha`
and `enable-background/filter-on-shape` are recorded differences. Of the 21
`enable-background` cases (SVG 1.1's property, not read), 17 matched before
only because nome drew nothing where resvg drew nothing (an empty `<g
filter>` reading the backdrop), and 4 match now: nome draws the root's
backdrop there, as Filter Effects 1 says.

**Reference loops** (`sg-loops`). Filter Effects 1 does not define a loop;
Chrome draws nothing. resvg (usvg's `CycleSearch`) walks references depth
first from each resource in document order -- a filter to its feImage
targets, an element to its own and its content's `filter` (a `<use>` stands
for its target) -- and ignores the reference that reaches a node still being
walked. nome walks the same graph (filters, masks, patterns and markers as
roots) when a filtered element's filter has an element feImage, ignores the
element's `filter` it finds (drawn unfiltered everywhere) or the feImage href
(transparent). resvg's `self-recursive` and `recursive-links-1` flip to
matches and `recursive-links-2`/`-3` join the subset as matches.

**feImage on an HTML element's graph** (`nome.htmlfilter`). After `fv-build`,
`hl-build` walks the radii table's effect-11/12 graph records and draws each
feImage with `sg-html-fe-image` -- the SVG painter over the HTML document's
own tree and SVG cascade, without fonts, as `sg-css-mask` does -- into the
unresolved graph, rewriting the box's instruction sizes. `fv-push-box`
(`sf-place-images`) moves each tape by its resolved subregion's x and y (the
painter's curves and transform translations are 1/1024 px in the page tape
too; a 1/16 scale here drew nothing). An image href is drawn only for a
`data:` PNG or JPEG (`hl-image`: the raster at its natural size, its
preserveAspectRatio carried as -2 less the aspect in the element cell, fitted
at resolve time like `sg-image-at`); another URL has no resolve want and stays
transparent. Before the page is lowered `si-page-filter-tapes-budget` expands
the tapes as `si-filter-scope` does for SVG (groups, masks, patterns, embedded
rasters).

## D1432: the element's own group, fetched and lettered feImages on HTML graphs, profile colours in SVG

**The element's own group.** `nome.svgimage` makes an SVG element's opacity
or blend group, and the content of its mask, a picture of its own (op 3 under
18/43, or op 21's child), so a filter inside it started a tape of its own
and BackgroundImage was empty there. That group composites the filter's
result -- Filter Effects 1 orders filter, clipping, masking, opacity -- so the
isolation group the filter reads is the parent's. `fc-own-backdrop`
(nome.filterpaint) recognises such a picture structurally: before its first
paint (past the group marker 22, clips 4/12, alpha 18, blend 43 and sampling
45) it opens a scope that reads the backdrop, or places another such picture
(opacity around a mask). An element's transform is written before its group
(`sg-walk`), so a parent `<g>`'s picture starts with the child's op 13 and
never qualifies: a `<g opacity>` still isolates. `fc-references-budget` then
lowers that picture (`fc-picture-outer`, `fc-tape-outer`) with an outer
prefix: the parent's lowered paint before the placing command and the
placement as a transform (`fc-own-outer`), so `bt-group-capture` sees the
parent's groups (18 and 43 are not isolating; the parent's own isolation
group starts the backdrop as before). Only these pictures are lowered
differently; no other byte moves. The Form structure is unchanged (the island
image is the variant's paint, as before), so PDF, PNG and SVG agree (checked
against Poppler by hand: opacity and mask together, 127 255 127 over white).

Considered, not done: keeping the own group inline in the parent's tape as
D1409 keeps the alpha-255 wrapper. An inline mask would be op 41 with a
page-space mask Form, and `bt-group-start` would have to tell the element's
own groups from an HTML parent's stacking-context group opened just before
it (no paint between), which the tape does not say.

**Fetched feImage on an HTML graph.** The `<filter>` an HTML element names
lives in an inline SVG, whose discovery (`sr-discover`, mode 1) already
wants every feImage href as it wants an `<image>`'s, through the
embedder's resolver and its policy; the linked asset's catalog keeps the
raster by URL. What was missing was the way from `hl-build` (paint inputs)
to it: the hosts now pass the inline SVGs' assets (`filterAssets`, only when
`hl-wants-assets` finds a feImage naming neither an element nor `data:`),
and `hl-fetched` resolves the href against an inline asset's base without its
fragment (`hl-url`, `ef-resolve-url`'s parse) and draws the catalog's raster
as `hl-image` draws a `data:` one. An SVG href stays transparent. A
`display:none` defining SVG is still an inline root and still fetched.

**Text in an HTML graph's feImage.** The hosts pass the face table too;
`hl-build` packs it as `ef-svg-project` does (`tf-face-set`, `st-font-pack`)
and `sg-html-fe-image` draws with it. `uni`, `wc` and `pd` are scratch: the
feImage is rasterised on the island, so no glyph reaches a PDF font subset.
HTML local masks (`sg-css-mask`) are still drawn without fonts.

**color(--name) in SVG content.** D1405 rewrote a profile colour in the
computed table; the SVG style record parses its own text. `ss-candidate`
used to drop `color(--p3 ...)` as unparseable; it now keeps a fill, stroke,
stop-color or ink text holding `color(` and `--` as written
(`ss-profile-colour`), `sl-styled` keeps it where the computed value has
none yet (the profiles load after the inline copy is made), and
`si-profile-colours` -- given the document's profile table by
`ef-svg-project` -- rewrites each such text through `cp-rewrite` before the
inline SVG is painted: `-nome-icc(k r g b a)`, which the colour parse reads
with no context (the sRGB, and the ink slot's space 2^27 + k), or `unset`
when invalid. `cp-plan` also fetches a profile an SVG attribute names
(`cp-svg-mentioned`). Left: a document sheet's `stop-color` on an inline
SVG's stop (the computed value is read when the inline copy is made).

**enable-background.** Not read, as SPEC already said: SVG 2 removed it and
Filter Effects 1 defines BackgroundImage by isolation groups. resvg's 21
enable-background cases remain recorded differences or non-subset cases.
