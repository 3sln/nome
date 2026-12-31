# VT raster seam v3: fast and quality rasterisers (2026-12)

Branch `vt-raster`, off `vt`. Decisions VT-100 to VT-108. The specification
is [docs/raster-backend.md](../raster-backend.md); SPEC-VT.md §9 points at it.

## The ask

The owner, 2026-12-31: previews and thumbnails want something smaller and
faster than the production render, and re-rasterising only the changed
regions of a frame is a sound optimisation. "Sounds like we need to change
the rasterizer seam to support fast/quality rasterizers." And: "Don't try to
preserve backwards compatibility with our old seams if it makes for a
sloppier interface."

Seam v1/v2 (D1727-D1729, D1781-D1782) handed a backend one self-contained
stream per unit, in one fixed pixel format, with every font file and image
inside it. It had nowhere to say what quality was wanted, which format to
answer in, what the backend already held, or what changed since the last
frame. Bolting those onto `render(stream, w, h, dpi, colorSpace)` would
have given a six-argument function with optional extras. v3 replaces it
outright, in every host, with no shim.

## Decisions

**VT-100 Seam v3 replaces v1/v2.** A backend makes sessions; a session takes
resources once and draws units. The interface per host is in
docs/raster-backend.md. Tape v3 (`NRT3`, an 18-word header) is v2's command
set with references made table indices. v1/v2 decoders, the tile base, the
inline font and image directories and the `colorSpace` string are removed.
`color-linear-srgb` is renamed `transfer-linear` (bit 21), because it is now
the format word.

**VT-101 Quality routing by preset.** A `quality` setting (kind 16, the
presets of VT-72): `thumbnail`, `draft` and `preview` (the default) are the
fast tier, where an installed backend draws what it can; `review` and
`master` are the reference tier, always the built-in. The tier is the whole
of the rule. There is no per-backend quality flag, because the owner's
distinction is between "fast" and "the reference", and the reference is by
definition the built-in. With no backend every preset is today's bytes.
VT-72's other preset fields (scale, format, aa) are VT-P1a/VT-P4/VT-P5
work; this setting is where they will hang.

**VT-102 The frame format record crosses the seam.** Every unit carries
`nome.frameformat`'s six fields (sample, alpha, primaries, transfer,
reference white, compositing), the VT-55 record minus the encoder's
narrowing (layout, depth, peak). Every value except a field's first is a
capability word (`sample-u16` ... `compositing-linear`, bits 37-45 and 21),
so a backend declares formats with the same list it declares drawing with,
and routing needs no second mechanism. Samples cross as `u8`, or as 16-bit
little-endian for `u16`/`f16`. Today every unit is in the display format
except `linearRGB` filter primitives (transfer and compositing linear). The
deep formats are reachable when VT-P1a gives the built-in a deep walk; until
then a unit can only be asked for in a format the built-in itself draws.

**VT-103 Stable resource identities.** Fonts, images, pictures (SVG images,
pattern forms) and gradients are named by a 64-bit content hash
(`nome.rasterid`: two 32-bit FNV/murmur-style lanes, products below 2^63 so
every host computes them in signed 64-bit). An image's id hashes its source
(row fields, compressed data, palette, alpha plane, tint program), not its
decoded pixels, so it is cheap. A picture's id hashes its lowered words with
each reference replaced by the referenced id, so it is the same wherever its
fonts and images sit. A unit's commands index the unit's resource table (a
picture's, its own table). The engine asks the session whether it holds an
id before defining it, under a lock, so each id is defined once a session.

**VT-104 Session lifetime.** A session opens lazily at a render's first
raster unit and closes when the top-level execution ends: Go's frame entry,
Rust's `EngineInstall`, Java's and C#'s emit stage. Worker threads share the
caller's session. A scene (VT1's) keeps one across its frames; that is the
hook the VT1 worker's `render_frames` will hold.

**VT-105 Changed-region hints, and the built-in honours them.** A frame of a
sequence carries its surface and frame ids, and, when nome can prove it,
the previous frame's id and at most eight regions outside which nothing
changed. `dst` arrives holding the previous frame's pixels.

How nome proves it: a measure pass (`rdl-measure`, a walk that draws nothing
and allocates no surface) records each depth-0 item of the page with the
device box its coverage can touch and the context in force (the ids of the
open transforms, clips, alpha, blend, sampling and text-mode scopes).
`rt-item-keys` makes each item's key: a hash of the context, its lowered
words and its references' ids, then the box. `rdl-damage` matches the two
frames' keys in order (common prefix and suffix, then a greedy walk with a
32-item look-ahead). A pixel outside every unmatched item's box is drawn by
the same matched items in the same order, in the same context, in both
frames, so it is unchanged. Unmatched boxes are cut to the surface and merged
(overlapping or touching first, then the cheapest pair by added area) until
at most eight remain. Over three quarters of the surface is a full redraw.

The built-in's region redraw (`rdl-render-regions`) starts from the previous
pixels and, for each region, clears it and walks the page with every
window cut to it (`rdl-cut` grows a reach and then cuts to the region),
skipping depth-0 items whose measured box misses it. Coverage is still
computed over each op's own box, so inside the region the bytes are the
full redraw's exactly, and outside it nothing is touched. The history a
frame leaves (`rr-history-put`) is its keys and pixels, valid only for the
same drawer, geometry and format.

A measuring walk keeps each clip's whole box (a region walk cuts clips to
its region, and the measuring walk's region is empty), so an item under a
clip measures where it could touch. The first version cut it, every
clipped item measured nothing, and a changed clipped item was never
redrawn: the chain identity gate found it on 43 of 1,609 inputs, and the
damage law now has a box moved under a clip, put under one and taken out
of one.

The budget charges the work the region redraw does, not the full redraw's.
A render at the edge of a work limit can therefore pass as a sequence where
the same page alone would not; the limit is a bound on work done, and that
is what it bounds.

**VT-106 Concurrency is declared.** `concurrent`: `render` and `notice`
may overlap; `open`, `define` and `close` never overlap each other.
`serial`: one call at a time, in order, on every host (a mutex, not a
dedicated thread: Go's goroutines are not threads, and a thread-affine
backend owns its own thread). The limits gate renders four pages on four
workers through a serial fake and requires it never saw two calls at once;
the same fake declared concurrent sees four.

**VT-107 Skia is designed for, not built.** `skia-safe` 0.159.0 (crate
0.66 MB) needs `skia-bindings` 0.159.0 (0.45 MB), which downloads prebuilt
Skia binaries from GitHub at build time (about 3.2 MB for
aarch64-apple-darwin CPU-only; 5 to 24 MB for the Linux variants) or builds
Skia from source with its own toolchain. Neither crate is in the offline
cargo cache, and an optional dependency still enters `Cargo.lock`, which
breaks `cargo build --offline` for every CLI build, not only Skia's. Per
the owner's instruction this stopped at the report: the CLI's backend list
takes a Skia session the way it takes `tiny-skia`'s, CPU raster first; GPU
would be a `serial` backend owning its context's thread.

**VT-108 Identity.** Bytes are per backend; the built-in is the reference
and identical on every host; `builtin-tape` gives exactly the built-in's
bytes through the whole route (lower, define, serialise, draw, copy back).
`bb raster-plugin --identity` checks that over every tracked input, and
`--identity --chain` (`NOME_RASTER_CHAIN=1`, `ef-raster-chain-job`) draws
every PNG page after the first as the next frame of the page before, by the
built-in and through `builtin-tape`, and requires the ordinary render's
bytes. The chain poke is a gate's, never a render's.

## Measured

A scratch harness over the Go host (`rr-render-frame` against `rdl-render` on the page tapes of a real render), the machine at load ~75 (so wall times are
noisy; ratios held across runs). A two-page Letter report whose pages differ
in one table cell and the page-number footer: 111 items a page, 2 regions,
under 0.1% of the page.

| dpi | full redraw | as the next frame | of which measure + keys |
| --- | --- | --- | --- |
| 96 (816x1056) | 450-555 ms | 230-285 ms | 120-250 ms |
| 300 (2550x3300) | 1.29 s | 0.31 s | 0.33 s |

The saving grows with resolution, because the measure pass and the keys
are mostly resolution-independent and the region draw is tiny. At 96 dpi
the measure pass is now the cost; it walks every op through the same
handlers as a draw with header-only surfaces, and a cheaper bounds-only
pass is the obvious next step if previews at screen resolution need it.

## Checks

- `nome.rastertapetest`: the v3 round trip of seven scenes, the reference
  backend honouring a region hint, the region law (inside every region the
  full render's bytes, outside them the previous pixels, over 14 scenes and
  frames and three regions cutting through items, missing them and touching
  the edges), the damage law (frames redrawn in their damage equal the full
  frame for a moved box, a recoloured curve, an added and a removed box, a
  transform that alone changed, a box newly under a transform), damage
  values (none for an unchanged frame; one region spanning a moved box),
  ids following content not slots, format words as capabilities, and a
  sequence through `rr-render-frame`'s history.
- `bb limits` raster scenario, four hosts: sessions opened and closed once,
  `master` routes nothing to the backend, an image on four pages is defined
  once, a serial backend sees one call at a time, failures are named.
- Mutants, each RED: skipping the items that meet a region; drawing only
  the first region; not clearing a region; not cutting to the region;
  dropping a damage box; adding no damage boxes; a serial backend made
  concurrent (the limits scenario sees four at once).

## Gates (rebased on `vt` 4f52ae99a, VT1)

- Remote run 53039285339: engine, unit, identity, limits, driver, cli,
  harnesses, rasteraa, raster, paint, png, capi, wasm, pod, dart,
  go-context, fragassert, ua, driverua, boxtree, repeat, fuzz-replay, vt
  and `bb ci reach`'s list PASS; the four-host inventory 1,933 inputs, 0
  changed, expect identical. check, settings, embedders and fonts failed
  there on two things fixed after: `bb check` did not compile
  `nome.rasterid` and pinned the old settings probe (and VT1's
  `cssvalues.CtxProbe`), and the Java/C# port adapters' methods read as
  Config methods to `bb embedders` (they now live outside the scanned
  Engine files). Rerun 53047806587: check, settings, embedders, fonts and
  unit PASS.
- Local: `bb raster-plugin --identity --chain` 3,252 of 3,252 (1,626
  inputs), `bb raster-plugin` (builtin-tape gives the built-in's bytes in
  rasteraa, reftest and resvg), `bb raster-plugin --backend tiny-skia` the
  D1729 numbers, `bb limits raster` (four hosts), `bb wasm`, `bb check`,
  `bb embedders`, `bb api-diff --write`.
- tiny-skia now draws 355 of 497 resvg units (D1729: 355 of 390): filter
  primitive units are counted now, and the linearRGB ones need
  `transfer-linear` and `compositing-linear`, which it does not declare.
