# Raster backends and raster tape

nome draws PNG pages, and the raster islands inside PDF and SVG pages (CSS
`filter` and `backdrop-filter`, SVG filter graphs, SVG output's conic
gradients), with its own rasteriser by default. That rasteriser is
deterministic, written in kin, and gives the same bytes on every host. Every
gate checks it, and it is **the reference**.

An embedder can also supply a **raster backend**: a fast rasteriser that
draws a *raster unit* from a documented, versioned command stream, **raster
tape v3**, into pixels. This page specifies seam v3 (VT-100 to VT-108,
[the decision record](research/vt-raster-seam-2026-12.md)): the quality
routing, the session and its resources, the frame format, the changed-region
hint, the concurrency declaration, the stream, and the port on each host.
Seam v3 replaced v1/v2 outright; nothing of the old interface remains.

**Output identity is per backend.** The built-in's bytes are fixed and
identical on every host. A backend's bytes are its own: nome promises only
that the same units, resources and hints reach it.

## Quality routing

The `quality` setting names the preset a render is made at:
`thumbnail`, `draft`, `preview` (the default), `review` or `master`
(`NOME_SETTING_QUALITY` 1, 2, 0, 3, 4). Today it picks the raster tier:

| preset | tier | who draws a unit |
| --- | --- | --- |
| `thumbnail`, `draft`, `preview` | fast | the installed backend, when it declares everything the unit uses; else the built-in |
| `review`, `master` | reference | always the built-in; the backend's session hears why |

With no backend installed every preset is the built-in, byte for byte.

## The port

A backend makes **sessions**. A session is opened at a render's first raster
unit and closed when the render ends (a scene keeps one across its frames).
It holds the backend's state and every resource defined on it.

| part | meaning |
| --- | --- |
| `name` | the backend's own name, used in diagnostics |
| `capabilities` | the raster tape words it supports: drawing (`fill`, `gradient-mesh`, ...) and frame format (`sample-u16`, `transfer-pq`, ...). A word nome does not know is ignored, so a newer backend runs on an older nome |
| `concurrency` | `concurrent` (the default) or `serial`, below |
| `open()` | starts a session |
| session `define(resource)` | gives the session a resource. Each id is defined once a session, before the first unit that names it |
| session `render(unit, dst)` | draws one unit into `dst`: `width * height * 4` samples in the unit's frame format, rows top to bottom |
| session `notice(sentence)` (optional) | hears one sentence per unit |
| session `close()` | releases the session |

**The unit** carries: `kind` (`png-page`, `filter-island`,
`backdrop-island`, `svg-filter-island`, `conic-island`,
`filter-primitive`), `index` (the page, or -1), `width`, `height`,
`dpi`, the frame `format`, `surface` and `frame` (64-bit ids of a frame
of a sequence; 0 outside one), the optional `damage` hint, and `tape`, the
raster tape v3 stream.

**A resource** carries a 64-bit content `id`, a `kind` and its data:

| kind | data |
| --- | --- |
| `font` | the face's file bytes (TrueType, CFF or OpenType, as embedded) |
| `image` | `width * height` straight-alpha RGBA8 pixels, red first, rows top to bottom, with palette, alpha plane and tint already applied. `flags` bit 0 is the smooth (bilinear) sampling hint |
| `picture` | a nested command list (an SVG image, a pattern's form), as words: its own resource table (count, then kind, id hi, id lo per entry; kinds below) then its commands. `width`, `height` its size; `flags` its variant, 4 or 5 |
| `gradient` | the gradient record of command 17, as words |
| `empty` | an image of nothing, `width` x `height` |

Words cross as little-endian 32-bit values. **An id is a content hash** of
what decides the resource's pixels (`nome.rasterid`); a picture's is taken
over its commands with every reference replaced by the referenced id, so a
resource has the same id in every unit, frame and document that draws it.

### Frame format

Every unit names the pixel format it is drawn and answered in
(`nome.frameformat`, VT-102):

| field | values (the first is the display pipeline's) | capability word for each other value |
| --- | --- | --- |
| `sample` | `u8`, `u16`, `f16` (16-bit samples little-endian) | `sample-u16`, `sample-f16` |
| `alpha` | `premultiplied`, `straight` | `alpha-straight` |
| `primaries` | `srgb`, `display-p3`, `rec2020` | `primaries-display-p3`, `primaries-rec2020` |
| `transfer` | `srgb`, `bt709`, `pq`, `hlg`, `linear` | `transfer-bt709`, `transfer-pq`, `transfer-hlg`, `transfer-linear` |
| `reference white` | nits where CSS white sits for `pq`, `hlg` and `linear` (203) | |
| `compositing` | `srgb`, `linear`: the space blends and filters work in | `compositing-linear` |

A unit in a format the backend does not declare goes to the built-in. Every
PNG page and island is in the display format (`u8 premultiplied srgb srgb
203 srgb`); a `linearRGB` filter primitive has transfer and compositing
`linear`. Deep formats arrive with the video pipeline's frame formats
(SPEC-VT.md §8).

### Changed regions

A frame of a sequence may carry a **damage hint** (VT-105): the previous
frame's id on the same surface, and up to eight rectangles outside which
every pixel is the previous frame's. With a hint, `dst` arrives holding the
previous frame's pixels, and the backend need redraw only the regions; a
backend may ignore the hint and redraw everything. Without one `dst` is
zeroed. A unit outside a sequence (every PDF, PNG and SVG render today)
carries no hint.

nome works the regions out itself. It measures each top-level item of the
unit (a draw, or a group, mask or text scope as a whole) with the device box
it can touch and an id over its words, its references' ids and the
transforms, clips and scopes open around it. The items of the two frames are
matched in order; the boxes of the unmatched items, cut to the surface and
merged to at most eight, are the regions. A frame whose regions would cover
more than three quarters of the surface is redrawn whole.

The built-in does the same for itself: it redraws only the regions, clearing
each and walking the frame with every window cut to it, and the result is
byte-identical to a full redraw. `builtin-tape` honours a hint the same way.

### Concurrency

`concurrent`: a session's `render` and `notice` may run on several threads
at once (PNG pages are executor units, D1714); `open`, `define` and `close`
never overlap each other. `serial`: one session call at a time, in the
order made. A backend bound to one thread (a GPU context) declares
`serial` and forwards its calls to its own thread.

### Hosts

| host | install | interface | reference backend |
| --- | --- | --- | --- |
| Go | `Config.RasterBackend(b)` | `nome.RasterBackend` (`Name`, `Capabilities`, `Concurrency`, `Open`) making a `nome.RasterSession` (`Define`, `Render`, `Close`; optional `RasterNotice`, `nome.RasterNoticer`); `RasterUnit`, `RasterResource`, `RasterFrameFormat`, `RasterDamage`, `RasterRect` | `nome.TapeBackend()`; `nome.RasterCapabilities()` lists the words |
| Rust | `Config::raster_backend(Some(Arc<dyn RasterBackend>))` | `nome::RasterBackend` (`name`, `capabilities`, `concurrency`, `open`) making a `Box<dyn nome::RasterSession>` (`define`, `render`, `notice`, `close`) | `nome::TapeBackend`; `nome::raster_capabilities()` |
| Java | `Engine.Config.rasterBackend(b)` | `RasterBackend` (`name`, `capabilities`, `concurrency`, `open`) making a `RasterSession` (`define`, `render`, default `notice`, `close`) | `RasterBackend.builtinTape()`; `RasterBackend.allCapabilities()` |
| C# | `Engine.Config.RasterBackend(b)` | `Nome.IRasterBackend` (`Name`, `Capabilities`, `Concurrency`, `Open`) making a `Nome.IRasterSession` (`Define`, `Render`, default `Notice`, `Dispose`) | `Nome.RasterBackends.BuiltinTape()`; `RasterBackends.AllCapabilities()` |
| C | `nome_config_raster_backend(cfg, &backend)` with a `nome_raster_backend` table of callbacks (`open`, `define`, `render`, `notice`, `close`) | each returns 0, or nonzero with a reason written to `error` | `nome_config_raster_builtin_tape(cfg)` |
| C++ | `Config::raster_backend(std::shared_ptr<nome::RasterBackend>)`; a throwing call fails the render | `nome::RasterBackend`, `nome::RasterSession` | `Config::raster_builtin_tape()` |
| CLI | `--raster-backend auto\|vello-cpu\|vello-gpu\|builtin\|builtin-tape` (`auto` the default), `--raster-threads N`, `--raster-report` (one stderr line per unit, and `auto`'s choice) | the Vello backends, [below](#the-vello-backends-vt-107) | `builtin-tape`; `vello-cpu` and `vello-gpu` with the default `vello` and `vello-gpu` build features |
| JavaScript/Wasm | `config.rasterBackend(backend)` | `{name, capabilities, concurrency?, open()}`; the session `{define(resource), render(unit, dst), notice?, close?}` runs synchronously on the instantiating JS thread (so `concurrency` changes nothing); the module imports `nome_raster.open`, `define`, `draw`, `notice` and `close` ([below](#wasm-imports)) | |
| Dart | `NomeConfig(rasterBackend: ...)` | `RasterBackend` making a `RasterSession`, synchronous on the calling isolate | |
| pod | `(config-raster-backend cfg name capabilities)` | the raster messages of the [pod guide](guide/pod.md#raster-backends) | |

<a id="wasm-imports"></a>**The Wasm imports.** The module imports five functions of module `nome_raster`;
the JavaScript SDK implements them and numbers the sessions. Pointers are
offsets into the module's memory; the unit and resource headers are UTF-8
JSON text, with 64-bit ids as decimal strings (the SDK hands them on as
`bigint`s). `open`, `define` and `draw` answer `0`, or nonzero for a failure:
a length greater than 0 is the reason's byte count written to `error`, `-1` a
failure with no reason; a failure fails the render with `raster-backend-failed`.

| import | signature | meaning |
| --- | --- | --- |
| `open` | `(session: *i32, error: *u8, error_cap: usize) -> i32` | starts a session; writes its id (1 or more) to `*session` |
| `define` | `(session: i32, resource: *u8, resource_len: usize, data: *u8, data_len: usize, error: *u8, error_cap: usize) -> i32` | `resource` is `{"id","kind","width","height","flags"}`; `data` the resource's bytes |
| `draw` | `(session: i32, unit: *u8, unit_len: usize, tape: *u8, tape_len: usize, dst: *u8, dst_len: usize, error: *u8, error_cap: usize) -> i32` | `unit` is `{"kind","index","width","height","dpi","format":{"sample","alpha","primaries","transfer","referenceWhite","compositing"},"surface","frame","damage":null or {"previous","regions":[[x0,y0,x1,y1],...]}}`; the backend writes `dst_len` bytes (width x height x 4 samples; `dst` holds the previous frame with a damage hint, else zeros) |
| `notice` | `(session: i32, text: *u8, len: usize)` | one sentence a unit |
| `close` | `(session: i32)` | ends the session |

The serial module cannot unwind, so a failing call's reason is kept and the
render carries on with placeholder pixels; the export boundary then fails the
render with the reason. The threaded module imports the same five functions
and runs raster renders on the leader.

`builtin-tape` is the built-in rasteriser behind the port. Its session
stores the resources it is given; it decodes each unit against them and draws
it with the kin rasteriser, so it gives exactly the built-in's bytes. Running
every tracked input through it is how D1727 shows that lowering to raster
tape preserves the output. It declares every drawing capability and the
display format (and `compositing-linear` and `transfer-linear` for
filter primitives). The gates' poke `NOME_RASTER_BACKEND=builtin-tape`
installs it in all four hosts when no config named a backend.

### Failure

When a session call fails (it returns an error, throws or panics), or
`open` gives no session, the render fails with the named error
**`raster-backend-failed`**. This is the SDK's ordinary error value: Go
`*nome.Error`, Rust `nome::Error`, Java/C# `NomeException`, C
`nome_last_error`, JavaScript `Error` with `code`, Dart `NomeException`,
and pod `ex-data`, all of kind `refused`. The message names the backend, the
unit's size and the backend's own reason. nome never panics at its caller.

**nome does not retry on the built-in.** If it did, a document's pixels would
depend on whether a backend happened to fail. A backend that wants the
built-in to draw some units declares fewer capabilities instead.

### Routing

1. With no backend installed, the built-in draws every unit. This costs one
   port call per unit, and the bytes are unchanged.
2. At a reference preset (`review`, `master`) the built-in draws every unit;
   the session hears `...: drawn by the built-in rasteriser; the quality
   preset uses the reference`.
3. Otherwise nome works out which capabilities the unit uses (`rt-needs`),
   including commands inside the pictures and pattern forms it reaches, and
   adds the words of its frame format. Glyph runs, a picture's included,
   count as `glyph-font` when the backend declares that word, as
   `glyph-outline` when it declares only `glyph-outline`, and as
   `glyph-font` otherwise.
4. If the backend lacks any of them, the built-in draws the unit and the
   notice names the missing words.
5. If the unit cannot be lowered (an image that does not decode, a malformed
   tape, a picture that contains itself), the built-in draws it and the
   notice says so.
6. Otherwise nome defines the resources the session does not hold yet and
   hands the unit to `render`. nome charges `pixels-total` for the output
   surface, as it would for the built-in; memory the backend allocates for
   itself is its own.

The **units** are:

- each PNG page (`PNG page N`)
- each CSS `filter` island's source (`filter island`)
- each `backdrop-filter` capture (`backdrop island`)
- each SVG filter graph's SourceGraphic, its fill/stroke paints and feImage
  content (`SVG filter island`)
- SVG output's conic-mesh island (`conic island`)
- each SVG raster filter step and sampled CSS filter stage
  (`filter primitive`)

nome resolves filter inputs and places each result on the existing island
grid. A backend can draw a primitive that it supports even if nome drew its
source or an earlier step. nome applies the primitive subregion and runs the
trial draws that choose the island DPI. A fallback notice reads, for example,
`filter primitive (96x32 px): drawn by the built-in rasteriser; the raster
backend lacks filter-blur, transfer-linear, compositing-linear`. A frame's
sentence ends `, redrawn in N regions` or `, unchanged since the previous
frame`.

## Tape v3

A stream is a sequence of 32-bit little-endian signed **words**.

### Header (18 words)

| word | field |
| --- | --- |
| 0 | magic `0x3354524E` (the bytes `N R T 3`) |
| 1 | version, `3` |
| 2 | header length in words, `18` |
| 3, 4 | device width and height in pixels |
| 5 | dpi (device pixels per inch; a CSS pixel is 1/96 in) |
| 6 | working space: `0` sRGB-encoded, `1` linear (the format's compositing) |
| 7, 8 | the viewport origin in device pixels: device `(0,0)` is user `(x,y)` at this dpi |
| 9 | glyph form: `0` font references, `1` outlines (command 64) |
| 10, 11 | the capability bits the unit uses: bits 0–31, then 32–63 |
| 12, 13 | the commands: word offset and length |
| 14 | word offset of the **resource table** |
| 15 | word offset of the colour directory, or 0 |
| 16, 17 | zero |

**The resource table** is a count, then three words per entry: kind (0
empty, 1 font, 2 image, 3 picture, 4 gradient), id high word, id low word.
A command's reference operand is an index into it; a picture's commands
index the picture's own table. Every id in a unit's tables (a picture's
included) has been defined on the session before the unit is drawn.

### Coordinates

User space is **1/1024 CSS px** (vectorpath units). Polygon rings (commands 1
and 4) and image and tile rectangles are in **layout units, 1/64 px**,
multiplied by 16 to reach user space. A matrix is `a b c d e f` as in PDF:
`x' = a x + c y + e`, `y' = b x + d y + f`. The linear parts are Q16
(65536 = 1) and `e`, `f` are in user units. The base transform maps user
space to device pixels: scale `round(dpi * 65536 / 96) / 65536 / 1024`, then
subtract the origin.

A colour word is straight-alpha sRGB `0xAARRGGBB`. A paint may also carry its source colour (below).

A **path** (`vp`) is `op, count, operands` repeated: 1 move (x, y), 2 line
(x, y), 3 cubic (x1 y1 x2 y2 x y), 4 close. **Rings** are a ring count, then
for each ring a point count followed by x y pairs. Each ring closes itself.

### Commands

A command is an opcode, a length, then *length* operands. A reader skips any
command it does not draw by its length. The opcodes are frozen for v3. A change to nome's internal tape is mapped by
the lowering or becomes a new version. **A reference operand** (a font, an
image, a gradient) **is an index into the command list's own resource
table** (below).

| op | operands | capability |
| --- | --- | --- |
| 1 | fill polygon: rule (0 nonzero, 1 evenodd), space, colour, rings | `fill` (`fill-evenodd` for rule 1) |
| 10 | fill path: rule, space, colour, vp | `fill` (`fill-evenodd`) |
| 11 | stroke: space, colour, width, cap (0 butt 1 round 2 square), join (0 miter 1 round 2 bevel), Q16 miter limit, dash offset, dash count, dashes, vp | `stroke` |
| 17 | gradient: rule (0, 1, or 2 stroke), path length, vp, the **gradient reference**, then (a stroke) the stroke operands of command 11. The gradient resource is the record: kind (2 axial, 3 radial, 4 mesh), spread (0 pad 1 repeat 2 reflect), six coordinates (axial x0 y0 x1 y1; radial x0 y0 r0 x1 y1 r1), a matrix from gradient to user space, stop count, then for each stop a Q16 offset, an opaque `0xRRGGBB` and a Q16 alpha, then two domain words; a mesh appends its triangles | `gradient-linear`, `gradient-radial` or `gradient-mesh`, plus `fill`/`stroke` |
| 4 | clip by polygon: rule, rings. Applies until its 5 | `clip` |
| 12 | clip by path: rule, vp | `clip` |
| 5 | pop clip | `clip` |
| 13 | push transform: six matrix words, composed after the current one | `transform` |
| 14 | pop transform | `transform` |
| 7 | group: `alpha + 256 * blend`. Everything until its 8 is drawn into an isolated transparent surface, which starts with no clip, alpha 255 and normal blend, and is then composited at the alpha with the blend mode under the enclosing clips | `group` (`blend` when blend is not 0) |
| 8 | end group | |
| 18 | alpha scope: alpha (0..255) replaces the current alpha, which multiplies every paint's coverage | `opacity` |
| 19 | end alpha scope | |
| 43 | blend scope: blend mode, 0 normal, then multiply, screen, overlay, darken, lighten, color-dodge, color-burn, hard-light, soft-light, difference, exclusion, hue, saturation, color, luminosity (CSS Compositing 1 and ISO 32000 order) | `blend` when not 0 |
| 44 | end blend scope | |
| 45 | image sampling scope: 1 nearest, 2 smooth, which overrides an image's hint | `image` |
| 46 | end sampling scope | |
| 3 | image: reference, x, y, w, h (LU). A pixel image fills the rectangle, sampled at device pixel centres. A picture draws its commands into it; an empty image draws nothing | `image`, or `picture` |
| 6 | tile lattice: reference, the painting area x y w h, tile w h, step x y, origin x y (LU). A step of 0 is one tile | `image-tile` |
| 32 | cropped tile: command 6's operands, then the source size and crop rectangle | `image-tile` |
| 31 | pattern: rule, path length, vp, then the cell width and height, a cell-to-user matrix, the form's size and the form's reference | `pattern` |
| 21 | masked image: colour image reference, mask image reference, w, h (and a luminance/alpha flag) | `mask` |
| 41 | mask scope: mask image reference, kind (1 luminance, 0 alpha); content until 42 | `mask` |
| 2, 29 | glyph run: font reference, size, space or count, colour, then glyph id, x, y (LU) per glyph (29 adds its ActualText). Fill the outline | `glyph-font` |
| 25 | text mode scope: inside mode 3, glyph runs are not painted | |
| 26 | end text mode | |
| 64 | glyph outline (glyph form 1): rule, colour, edge count, then x0 y0 x1 y1 per edge in user space (1/1024 px, under the transform stack, like a path). Edges come contour by contour and chain end to start, and each contour closes. These are exactly the font edges the built-in maps and fills for the run it replaces, so a picture's glyphs are lowered too | `glyph-outline` |
| 37 | blur scope | `nome-only` |
| 65 | filter primitive (a filter primitive unit's one command, below) | its `filter-*` word |
| other | inert to a rasteriser (an owner mark, an isolation marker, PDF-only data): skip by length | |

Coverage is anti-aliased area coverage. Paint composites source-over (or by
the blend scope) onto a transparent canvas.

### Capabilities

| bit | word | |
| --- | --- | --- |
| 0 | `fill` | commands 1, 10; 17's fill |
| 1 | `fill-evenodd` | a fill or clip with rule 1 |
| 2 | `stroke` | 11; 17 and 31 with rule 2 |
| 3 | `clip` | 4, 12, 5 |
| 4 | `transform` | 13, 14 |
| 5 | `group` | 7, 8 |
| 6 | `opacity` | 18, 19 |
| 7 | `blend` | a non-normal blend in 7 or 43 |
| 8 | `gradient-linear` | 17 kind 2 |
| 9 | `gradient-radial` | 17 kind 3 |
| 10 | `gradient-mesh` | 17 kind 4 (CSS conic gradients) |
| 11 | `image` | a pixel image drawn by 3, 6, 32, 21 or 41 |
| 12 | `image-tile` | 6, 32 |
| 13 | `picture` | a picture (nested commands) |
| 14 | `pattern` | 31 |
| 15 | `mask` | 21, 41 |
| 16 | `glyph-font` | 2, 29 drawn from font resources |
| 17 | `glyph-outline` | 64 |
| 18 | `nome-only` | never declarable: 37, or a raster the built-in alone draws |
| 19, 20 | `color-icc`, `color-device-cmyk` | a paint's source colour (below) |
| 21 | `transfer-linear` | a format with linear transfer (a `linearRGB` primitive) |
| 22–29 | `filter-flood`, `filter-offset`, `filter-blur`, `filter-composite`, `filter-merge`, `filter-color-matrix`, `filter-blend`, `filter-drop-shadow` | filter primitive kinds 1–8 |
| 30–36 | `filter-component-transfer`, `filter-morphology`, `filter-tile`, `filter-turbulence`, `filter-displacement`, `filter-convolve`, `filter-lighting` | kinds 9–16 (17 is `filter-blur`, 18 `filter-color-matrix`) |
| 37, 38 | `sample-u16`, `sample-f16` | frame format |
| 39 | `alpha-straight` | frame format |
| 40, 41 | `primaries-display-p3`, `primaries-rec2020` | frame format |
| 42–44 | `transfer-bt709`, `transfer-pq`, `transfer-hlg` | frame format |
| 45 | `compositing-linear` | frame format |

### Source colours


Paint commands keep their operands above. For outline commands (64), one
optional space word follows the last edge. Space 0 means sRGB.

- An ICC space is `134217728 + color index`. The colour directory starts with
  the profile count and colour count. Each profile entry has four words
  (channel count, ICC rendering intent 0–3, byte length, word offset
  relative to the directory). A zero byte length identifies an empty entry.
  Profile bytes are packed in wire order, four to a word, and shared among
  all colours using that profile entry. Each colour entry has seven words
  (zero-based profile index, channel count, four Q24 channel samples with
  zero padding, resolved low 24 bits of the sRGB paint word). A paint uses
  the source colour when its RGB matches that record. Alpha is always in
  the paint word.
- A device CMYK space is `268435456 + (((C * 201 + M) * 201 + Y) * 201 + K)`,
  with channels 0–200. The paint word retains nome's sRGB approximation
  `round(255 * (200-channel) * (200-K) / 40000)` on each channel.

CSS predefined spaces whose values have already been converted by computed
style, gradient stops and decoded raster images carry their resolved sRGB
samples. The drawing callback always returns pixels in sRGB.


### Filter primitive units

A primitive unit has an empty resource table and exactly one command,
opcode 65. Its operands are `kind x0 y0 x1 y1 parameter-count
input-count`, then the parameters, then `input-count` full surfaces
each containing `width * height` words. Surface words are premultiplied
RGBA8, with red in the low byte and alpha in the high byte. Inputs already
use header word 6's working space. Rectangles are half-open device pixel
rectangles in the surface. The output covers the whole surface. nome
clips it to the primitive subregion. Parameters below use Q16 for unitless
fractions and coefficients and 1/1024 CSS px for resolved user lengths,
except where stated.

| Kind | Operation | Inputs | Parameters |
| --- | --- | --- | --- |
| 1 | Flood | 0 | sRGB paint word, Q16 opacity |
| 2 | Offset | 1 | dx, dy |
| 3 | Gaussian blur | 1 | horizontal and vertical standard deviations, edge mode (0 transparent, 1 duplicate, 2 wrap). The built-in samples transparent edges. Negative values disable blur. A deviation is capped at width plus height device pixels |
| 4 | Composite | 2 | operator (0 over, 1 in, 2 out, 3 atop, 4 xor, 5 arithmetic, 6 lighter), Q16 k1 k2 k3 k4 |
| 5 | Merge | any | None. Source-over inputs in order, first on the bottom |
| 6 | Colour matrix | 1 | twenty Q16 coefficients, row-major RGBA with one bias per row, applied to straight alpha |
| 7 | Blend | 2 | blend mode as in command 43 |
| 8 | Drop shadow | 1 | dx, dy, horizontal and vertical deviations, sRGB paint word, Q16 opacity. Source-over the input over the tinted offset blur of its alpha |
| 9 | Component transfer | 1 | four 256-entry byte lookup tables in RGBA order, applied to straight alpha |
| 10 | Morphology | 1 | 0 erode or 1 dilate, horizontal and vertical radii |
| 11 | Tile | 1 | four device-pixel bounds of the input tile. Empty parameters pass through the input |
| 12 | Turbulence | 0 | Q16 frequency x/y, Q16 octave count and seed, stitch flag, type (0 fractal noise, 1 turbulence, 2 invalid), user origin x/y, primitive units (0 user, 1 object bounding box), bounding box x/y/w/h, then the user subregion x/y/w/h for stitching |
| 13 | Displacement | 2 | horizontal scale, x channel, y channel, vertical scale. Selectors 0–3 are RGBA |
| 14 | Convolution | 1 | order x/y, Q16 divisor and bias, target x/y, edge mode (0 transparent, 1 duplicate, 2 wrap), preserve-alpha flag, validity flag, then row-major Q16 kernel |
| 15, 16 | Diffuse, specular lighting | 1 | Q16 surface scale, constant and exponent, sRGB light paint word, light type (0 none, 1 distant, 2 point, 3 spot), then eight light words. Distant starts with azimuth and elevation in Q16 degrees. Point and spot start with xyz and points-at xyz in user units, then Q16 spot exponent and cone degrees (or `-2147483647` for no limit) |
| 17 | Blur a CSS surface | 1 | standard deviation in 1/64 device px, equal on both axes. A backdrop's input has already been mirrored into its padded surface |
| 18 | CSS colour function chain | 1 | Pairs of function and Q16 amount (0 grayscale, 1 sepia, 2 saturate, 3 hue-rotate in degrees, 4 invert, 5 brightness, 6 contrast). The chain preserves straight alpha |

Offsets are bilinear with transparent extension. Blur samples transparent
black beyond its input. The built-in Gaussian approximation uses three
fractional box passes per axis. Colour matrix, component transfer and
filter space conversion work on unpremultiplied samples. Geometry and the
Filter Effects algorithms follow [the specification](../SPEC.md).

## The Vello backends (VT-107)

`host/raster-vello` (crate `nome-raster-vello`) draws tape v3 with
Linebender's Vello, pure Rust, in two engines behind one walker: both record
the unit onto vello_common's scene model, so they draw the same scene.

| engine | crate | concurrency | |
| --- | --- | --- | --- |
| `vello-cpu` | vello_cpu 0.5.0 (sparse strips, SIMD, its u8 pipeline) | `concurrent` | `threads` workers of its own per render context (0: the calling thread) |
| `vello-gpu` | vello_gpu 0.5.0 (the renamed vello_hybrid: the same architecture, rasterised and composited by wgpu 30) | `serial` | one device, queue and renderer for the process; Metal, Vulkan or DX12, never GL |
| `auto` | | the chosen engine's | vello-gpu when a hardware adapter answers within 2 s, else vello-cpu; chosen once, when nome first asks about a unit |

vello_gpu rather than `vello` (the compute renderer): it shares vello_common
0.5 with vello_cpu, so one walker drives both engines and they agree on
geometry, while `vello` 0.12 has its own scene API and Linebender's docs
now call it the research renderer.

Both declare `fill`, `fill-evenodd`, `stroke`, `clip`, `transform`,
`group`, `opacity`, `blend`, `gradient-linear`, `gradient-radial`,
`image`, `image-tile`, `picture`, `glyph-font`, `glyph-outline`,
`filter-flood` and `alpha-straight`. Patterns, masks, mesh (conic)
gradients, the other filter primitives and the linear formats go to the
built-in. Vello writes 8-bit premultiplied samples only (vello_cpu's
`Rgba8` target, vello_gpu's `Rgba8Unorm` textures), so no deep sample is
declared; straight alpha is converted from premultiplied.

How they draw what Vello would draw differently:

- **Curves are flattened here**, to 0.005 device px, and Vello is handed
  lines: Vello flattens at a fixed 0.25 px, which misses the edge-coverage
  suite's bounds on circles and small text. Strokes are outlined with
  kurbo's stroker (Vello's own) at the same tolerance and filled.
- **Glyphs** are the font resource's own outlines, unhinted (skrifa, cached
  per face and glyph id), filled nonzero: the built-in's outlines.
- **A blend scope** (command 43) is an isolated layer holding one draw, the
  same result as a per-paint blend, which vello_gpu lacks for some modes.
- Groups are isolated layers; clips are clip layers; images are image
  paints (nearest or bilinear, by the hint and the sampling scope); a
  gapless tile lattice is one fill with a repeating image.

A session keeps what it is given by id: images premultiplied once, fonts
with their outlines, pictures with their tables read, gradient records.
**A damage hint is honoured** with the built-in's semantics: the scene
leaves out draws whose device box misses every region, each region is
rasterised alone with the scene's origin offset onto it (the same strips as
the whole frame's, so the full redraw's pixels), and nothing outside the
regions is written. vello-gpu rasterises the regions' bounding box and
copies back only the regions.

**Bytes are per backend.** vello-cpu's are stable across runs and thread
counts on one machine (the crate's tests and `bb raster-vello` check it);
SIMD dispatch picks the machine's instruction set, so another CPU family may
round differently. vello-gpu's depend on the adapter and driver.

The CLI links the crate behind its default `vello` (vello-cpu, `auto`) and
`vello-gpu` features; the library crates and the Wasm build do not. `cargo
build --offline` works once the crates are in the registry (`bb cli`,
`bb raster-vello` and the kit run `cargo fetch` first, D1745).

## The conformance kit (D1729)

`bb raster-plugin --backend X` is the conformance kit, where `X` is
`builtin-tape`, `vello-cpu`, `vello-gpu` or `external:PATH`, a nome CLI built with its own
backend. It runs three suites through `nome --raster-backend X
--raster-report`, each at its own tolerance:

- `bb rasteraa`'s edge-coverage page, against the analytic area
- the pinned resvg subset as PNG, against resvg's PNGs
- the static reftests as PNG, against their references

For each suite it prints the backend's pass count next to the built-in's, the
share of units the backend drew, and which capabilities sent the rest to the
built-in. `builtin-tape` must equal the built-in exactly, and the kit checks
that.

Run `bb raster-plugin --identity` to compare the default and `builtin-tape`
on every tracked HTML input as PNG and PDF, and `bb raster-plugin --identity
--chain` to require that every PNG page drawn as the next frame of the page
before (`NOME_RASTER_CHAIN=1`, the built-in and `builtin-tape` redrawing
only the changed regions) gives the ordinary render's bytes.
`bb raster-plugin --identity --chain --backend vello-cpu` (or `vello-gpu`)
does the same for a backend through the CLI: every tracked input as PNG,
plainly and with the chain poke, must give the same bytes, so the backend's
region redraw is its full redraw. The Rust host honours `NOME_RASTER_CHAIN`
as the Go host does.

vello-cpu is the kit's in-tree plugin (VT-109, replacing tiny-skia): its
reports are in `docs/research/data/vt107/`.
