# VT raster seam v3: fast and quality rasterisers (2026-12)

Branch `vt-raster`, off `vt`. Decisions VT-100 to VT-108; VT-107 revised and VT-109 added on `vt-vello`. The specification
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

**VT-107 Vello is the fast backend, on the GPU and the CPU.** The owner,
2026-12-31: "Let's go with vello, and support both GPU and CPU. Cli can use
GPU when available." This replaces the Skia plan (skia-safe needs prebuilt
Skia binaries fetched at build time, which the offline builds cannot take).
Vello is pure Rust; its crates and wgpu sit in the offline cargo cache like
any other. `host/raster-vello` (crate `nome-raster-vello`) is one tape
walker over vello_common's scene model and two engines: `vello-cpu`
(vello_cpu 0.5.0, `concurrent`, `threads` workers of its own) and
`vello-gpu` (vello_gpu 0.5.0 on wgpu 30, `serial`, one device for the
process). vello_gpu, not `vello` 0.12: it is the renamed vello_hybrid and
shares vello_common 0.5 with vello_cpu, so one walker drives both and they
agree on geometry; `vello` has its own scene API, needs its own walker, and
Linebender's docs now call it the research renderer. The CLI links the crate
behind default features (`vello`, `vello-gpu`); the library crates and the
Wasm build do not, so the playground's size is unchanged. `--raster-backend
auto` is the CLI's default: the GPU when a hardware adapter answers within
2 s (a probe thread, so a hung driver costs the timeout and nothing else),
else the CPU; a software adapter does not count. The choice is made at the
first raster unit, so a PDF without raster islands never touches the GPU;
`--raster-report` names it once. `vello-gpu` and `vello-cpu` force one; the
reference presets are the built-in's whatever is named (VT-101).

What is declared: `fill`, `fill-evenodd`, `stroke`, `clip`, `transform`,
`group`, `opacity`, `blend`, `gradient-linear`, `gradient-radial`,
`image`, `image-tile`, `picture`, `glyph-font`, `glyph-outline`,
`filter-flood` and `alpha-straight`, the same for both engines. Vello
writes 8-bit samples only (vello_gpu's every texture is `Rgba8Unorm`), so no
deep sample is declared. Three places draw differently from what Vello
would do by itself: curves are flattened here to 0.005 device px before Vello
sees them (Vello flattens at a fixed 0.25 px, and the edge-coverage suite
caught it: circles 0 of 9, round rectangles 0 of 6, text 9 of 24 at
Vello's tolerance, all pass at ours), strokes are outlined by kurbo at the
same tolerance and filled, and glyphs are the font resource's own unhinted
outlines (skrifa), filled; a blend scope is an isolated layer around one
draw (vello_gpu has no non-isolated path for every mode). Resources are kept
per session by id. A damage hint is honoured with the built-in's semantics:
draws whose device box misses every region are left out of the scene, each
region is rasterised alone with the scene's origin offset onto it (the same
strips, so the full redraw's pixels), nothing outside is written.

Bytes are per backend. vello-cpu's are stable across runs and at any thread
count on one machine (checked); SIMD dispatch means another CPU family may
round differently. vello-gpu's depend on the adapter and driver.

VT5b (VT-174): a `vello-gpu` unit with an image past the device's
`max_texture_dimension_2d` is drawn by vello-cpu over the same resources
and reported once (`--raster-report`); VT-173 keeps one session a
sequence and copies a backend's answer whole.

**VT-109 tiny-skia is removed; vello-cpu is the kit's in-tree plugin.** The
owner, 2026-12-31: "We can drop the skia one." The CLI's `tiny-skia`
feature, option value and plugin (`host/cli/src/skia.rs`), its crates and
its D1729 reports are gone, and `bb rasteraa`'s context fill is vello-cpu's
(`kin/scripts/rasteraa-vello`). vello-cpu takes its place in
`bb raster-plugin`, and adds a duty tiny-skia never had: `--identity --chain
--backend vello-cpu` runs every tracked input through the CLI plainly and
as chained frames and requires one set of bytes, so a backend's region
redraw is checked on real documents (the Rust host now honours
`NOME_RASTER_CHAIN`, as Go did). No coverage is lost: everything tiny-skia
drew vello-cpu draws, and it adds `glyph-font` and `alpha-straight`.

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
  rasteraa, reftest and resvg), `bb limits raster` (four hosts), `bb wasm`,
  `bb check`, `bb embedders`, `bb api-diff --write`.

## Vello (VT-107, VT-109)

Branch `vt-vello`, off `vt` c87dfd555, M1 Pro (10 cores, machine load 17-33
throughout), 2026-12-31.

**Conformance** (`bb raster-plugin --backend vello-cpu|vello-gpu`, reports in
`docs/research/data/vt107/`; tiny-skia's D1729 numbers for comparison):

| suite | built-in | vello-cpu | vello-gpu (Metal) | tiny-skia (D1729) |
| --- | --- | --- | --- | --- |
| rasteraa (edge coverage) | 315 / 315 | 315 / 315 | 315 / 315 | 2 / 315 |
| reftest (static, PNG) | 19 / 21 | 18 / 21 | 18 / 21 | 19 / 21 |
| resvg subset (PNG) | 190 / 202 | 190 / 202 | 190 / 202 | 187 / 202 |
| units drawn by the backend | | 3, 50, 355 of 497 | the same | 355 of 390 |

- rasteraa's worst area errors: circle 0.0064, hairline 0.0039, line 0.0037,
  round rectangle 0.0058, text 0.0045 (the built-in's 0.006, 0.0092, 0.0078,
  0.0058, 0.0056). Vello by itself scored circle 0 of 9, round rectangle 0 of
  6 and text 9 of 24: it flattens curves at a fixed 0.25 device px. With
  nome's own flattening at 0.02 px it scored 307 of 315; at 0.005 px it scores
  315 of 315.
- The reftest it loses is `replaced-sizing/basic.html`. One pixel differs: the
  corner of an SVG image scaled from 400x200 to 60x30 is alpha 254, where the
  reference's box is 255. The picture's scale, 60/400, is not exact in binary,
  so the rectangle's edge lands a hair inside the pixel and Vello's analytic
  coverage keeps the difference. The built-in's fixed-point coverage rounds it
  away. The other two reftests fail for the built-in as well.
- resvg: the same 12 fail for every rasteriser (markers, paint-order,
  filter-region cases and turbulence stitching, all above the raster seam).
  Vello gains tiny-skia's 3 losses back. 142 units go to the built-in: linear
  units, patterns, masks and filter primitives other than flood.
- Both engines fail in the same places, so nothing systematic separates GPU from
  CPU at the kit's tolerances. Their bytes differ, though (see identity).
- The GPU's first kit run failed 105 resvg files with "pixmap image sources
  are not supported by Vello GPU". vello_gpu samples only textures it is
  given. The GPU session now uploads each image resource once, as a texture
  keyed by its id, and binds it per render. The crate's `images_by_id` test now
  runs on both engines.

**Identity and the chain** (`bb raster-plugin --identity --chain --backend
B`, every tracked input as PNG, plainly and with `NOME_RASTER_CHAIN=1`):
vello-cpu 1,637 of 1,637 (1,622 renders and 3,472 pages the same, 15 failing
alike, 0 different). vello-gpu (Metal) the same, 1,637 of 1,637. `bb raster-vello` adds more checks:
- three runs give one set of bytes, on each engine;
- vello-cpu gives the same bytes at 0 and 7 threads;
- `auto` with the GPU off gives vello-cpu's bytes;
- the reference presets give the built-in's bytes with Vello named;
- a `--no-default-features` CLI refuses vello-cpu by name, and its `auto` is
  the built-in.

**Speed**: one recorded 1080p/4K chart frame (RQ9's `video_poc.py` at
t = 1.5 s, 19 resources), min of 7 runs at 1080p and of 5 at 4K, u8 sRGB
premultiplied. The times are the raster unit only, not layout:

| | 1920x1080 | 3840x2160 |
| --- | --- | --- |
| built-in (`builtin-tape`) | 339.5 ms | 845.7 ms |
| vello-cpu, calling thread (0) | 6.5 ms (52x) | 19.3 ms (44x) |
| vello-cpu, 1 worker | 8.0 ms (42x) | 24.0 ms (35x) |
| vello-cpu, 8 workers | 4.5 ms (75x) | 11.5 ms (74x) |
| vello-gpu, M1 Pro (Metal) | 9.8 ms (35x) | 24.5 ms (35x) |

- vello-gpu's time includes building the scene, creating the target and
  reading the pixels back on every unit. On an integrated GPU sharing memory
  with the CPU, that trip costs as much as vello-cpu's raster. A discrete GPU,
  or an encoder that takes GPU frames without a readback (not in the seam),
  is where it would pull ahead.
- `auto` still prefers the GPU, as the owner asked, and it leaves the CPU's
  cores to nome's page-parallel executor.
- Before the flattening change the numbers were within 15% of these.

**Mutation tests** (`host/raster-vello`'s tests, one mutant at a time):

| mutant | result |
| --- | --- |
| render the whole frame when there is damage (CPU) | caught by `cpu_honours_damage` |
| render the whole frame when there is damage (GPU) | caught by `gpu_when_present` |
| cache images by width, or by kind | caught by `resources_by_id` |
| cull a draw by its centre, not its box | caught by both damage laws |
| flip the region offset | caught by `cpu_honours_damage` |
| `auto` forcing a GPU when the probe found none | caught by `auto_without_gpu` |
| `auto` taking software or unknown adapters | caught by `auto_takes_hardware_only` |
| ignore straight alpha | caught by `straight_alpha` |
| composite regions over their buffer instead of clearing it | survives |

The last survivor is equivalent: the region buffer is new and zeroed, so
source-over onto it is a clear.

**CI.**
- `bb raster-vello` is registered (`ci/gate-map.edn`: changes to
  `host/raster-vello`, the gate or the kit run it and `bb cli`). On GitHub's
  Linux runners there is no GPU adapter, so the GPU arm prints a SKIP line and
  everything else runs.
- The cargo cache key now hashes every host and helper `Cargo.toml`, so the
  Vello and wgpu crates are cached once fetched.
- `tools/package.py` runs `cargo fetch` before the release CLI's offline
  build.


**Gates** (`vt-vello` on `vt` c87dfd555):
- Local: `bb raster-vello`, `bb cli`, `bb raster-plugin`, `bb api-diff`,
  `bb rasteraa` (315 of 315, vello-cpu as the context fill) all green.
- Remote run 53063860286 passed cli, harnesses, driver, raster-vello and
  raster-plugin. On Linux raster-vello printed the clean SKIP for the GPU
  arm.
- The four-host inventory covered 1,944 inputs with 0 changed (expect
  identical).
- `bb ci --self-test` already fails on `vt` before this branch: "host code
  requests the usual remote set" now includes `vt`. It is not touched here.
