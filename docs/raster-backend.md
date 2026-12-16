# Raster backends and tape v1

nome draws PNG pages, and the raster islands inside PDF and SVG pages (CSS
`filter` and `backdrop-filter`, SVG filter graphs, SVG output's conic
gradients), with its own rasteriser by default. That rasteriser is
deterministic, written in kin, and gives the same bytes on every host. Every
gate checks it, and it is the reference.

An embedder can also supply a **raster backend**: a function that draws a
*raster unit* from a documented, versioned command stream, **tape v1**, into
pixels. nome hands a unit to the backend when the backend declares every
capability the unit uses. Any other unit goes to the built-in rasteriser, and
the backend is told which way each unit went and why. This page specifies
the stream, the capabilities, the port on each host and the routing rules
(B27 RQ8; D1727, D1728, D1729).

**Output identity is per backend.** The built-in's bytes are fixed and
identical on every host. A backend's bytes are its own: nome promises only
that the same stream reaches it.

## The port

A backend has three parts:

| part | meaning |
| --- | --- |
| `name` | the backend's own name, used in diagnostics |
| `capabilities` | the tape v1 capability words it draws (below). A word nome does not know is ignored, so a newer backend runs on an older nome |
| `render(stream, width, height, dpi, colorSpace)` | draws one unit and answers `width * height * 4` bytes of **premultiplied 8-bit sRGB RGBA**, rows top to bottom. `stream` is a tape v1 stream; `width`, `height` and `dpi` repeat its header; `colorSpace` is `"srgb"` |
| `notice(sentence)` (optional) | hears one sentence per unit |

`render` may be called from several threads at once, because PNG pages are
executor units (D1714). With the serial executor, the default, all calls run
on the rendering thread. Notices can come in any order.

| host | install | interface | reference backend |
| --- | --- | --- | --- |
| Go | `Config.RasterBackend(b)` | `nome.RasterBackend` (`Name`, `Capabilities`, `Render`); optional `RasterNotice(string)` (`nome.RasterNoticer`) | `nome.TapeBackend()`; `nome.RasterCapabilities()` lists the words |
| Rust | `Config::raster_backend(Some(Arc<dyn RasterBackend>))` | `nome::RasterBackend` (`name`, `capabilities`, `render`, `notice`) | `nome::TapeBackend`; `nome::raster_capabilities()` |
| Java | `Engine.Config.rasterBackend(b)` | `RasterBackend` (`name`, `capabilities`, `render`, default `notice`) | `RasterBackend.builtinTape()`; `RasterBackend.allCapabilities()` |
| C# | `Engine.Config.RasterBackend(b)` | `Nome.IRasterBackend` (`Name`, `Capabilities`, `Render`, default `Notice`) | `Nome.RasterBackends.BuiltinTape()`; `RasterBackends.AllCapabilities()` |
| C | `nome_config_raster_backend(cfg, name, n, capabilities, n, render, notice, user)` | `nome_raster_render`: returns 0, or nonzero with a reason written to `error`; `nome_raster_notice` | `render` NULL with `name` `"builtin-tape"` |
| C++ | `Config::raster_backend(name, capabilities, render, notice)`; a throwing `render` fails the render | | `Config::raster_builtin_tape()` |
| CLI | `--raster-backend builtin\|builtin-tape\|tiny-skia`, `--raster-report` (one stderr line per unit) | | `builtin-tape`; `tiny-skia` with the `tiny-skia` build feature |
| JavaScript/Wasm, Dart, pod | built-in only in this release: they have no synchronous callback into the embedder while a document is emitted (see "Not in v1") | | |

`builtin-tape` is the built-in rasteriser behind the port. It decodes the v1
stream it receives and draws it with the kin rasteriser, so it gives exactly
the built-in's bytes. Running every tracked input through it is how D1727
shows that lowering to tape v1 loses nothing. It is also the baseline a
conformance run compares a backend against. The gates' environment poke
`NOME_RASTER_BACKEND=builtin-tape` installs it in all four hosts when no
config named a backend.

### Failure

When `render` fails (it returns an error, throws or panics) or answers the
wrong number of bytes, the render fails with the named error
**`raster-backend-failed`**. This is the SDK's ordinary error value: Go
`*nome.Error`, Rust `nome::Error`, Java/C# `NomeException`, C
`nome_last_error`, all of kind `refused`. The message names the backend, the
unit's size and the backend's own reason. nome never panics at its caller.

**nome does not retry on the built-in.** If it did, a document's pixels would
depend on whether a backend happened to fail, and the document would have no
fixed output. A backend that wants the built-in to draw some units declares
fewer capabilities instead.

### Routing (D1728)

1. With no backend installed, the built-in draws every unit. This costs one
   port call per unit, and the bytes are unchanged.
2. Otherwise nome works out which capabilities the unit uses (`rt-needs`).
   That includes commands inside the pictures and pattern forms it reaches.
   Glyph runs, a picture's included, count as `glyph-font` when the backend
   declares that word, as `glyph-outline` when it declares only
   `glyph-outline`, and as `glyph-font` otherwise.
3. If the backend lacks any of them, the built-in draws the unit and the
   notice names the missing words.
4. If the unit cannot be lowered (an image that does not decode, a malformed
   tape), the built-in draws it and the notice says so.
5. Otherwise the unit goes to `render`. nome charges `pixels-total` for the
   output surface, as it would for the built-in; memory the backend allocates
   for itself is its own.

The **units** are:

- each PNG page (`PNG page N`)
- each CSS `filter` island's source (`filter island`)
- each `backdrop-filter` capture (`backdrop island`)
- each SVG filter graph's SourceGraphic, its fill/stroke paints and feImage
  content (`SVG filter island`)
- SVG output's conic-mesh island (`conic island`)

Filter primitives (blur, colour matrices, compositing) stay nome's, and so
does `nome.island`'s trial render, which measures what an island costs. A
sentence reads, for example, `PNG page 2 (816x1056 px): drawn by the built-in
rasteriser; the raster backend lacks gradient-mesh, mask`.

## Tape v1

A stream is a sequence of 32-bit little-endian signed **words**.

### Header (16 words)

| word | field |
| --- | --- |
| 0 | magic `0x3154524E` (the bytes `N R T 1`) |
| 1 | version, `1` |
| 2 | header length in words, `16` |
| 3, 4 | device width and height in pixels |
| 5 | dpi (device pixels per inch; a CSS pixel is 1/96 in) |
| 6 | colour space: `0` sRGB (the only one in v1) |
| 7, 8 | the viewport origin in device pixels: device `(0,0)` is user `(x,y)` at this dpi |
| 9 | tile base: commands 6 and 32 name image `id + tile base` |
| 10 | glyph form: `0` font bytes, `1` outlines (command 64) |
| 11 | the capability bits the unit uses |
| 12, 13 | the commands: word offset and length |
| 14 | word offset of the font directory |
| 15 | word offset of the image directory |

**Fonts.** The directory starts with a count, then has two words per face: its
byte length and its word offset. The face's bytes are packed four to a word,
the first byte in the low byte, so on the wire they are the font file
verbatim. The format is TrueType, CFF or OpenType, as embedded in the
document. A face no glyph command names has length 0. A glyph command's font
operand indexes this directory.

**Images.** The directory starts with a count, then has six words per image:
kind, width, height, flags, word offset, word length. A command names an
image by its index.

| kind | data |
| --- | --- |
| 0 | none. Nothing is drawn, but the width and height still apply where a command reads them |
| 1 | pixels: `width * height` words, rows top to bottom, each **straight-alpha** `0xAARRGGBB`, with the palette, alpha plane and any tint already applied. Flags bit 0 is the smooth (bilinear) sampling hint; nearest-neighbour otherwise |
| 2 | picture: a nested command list (an SVG image, a pattern's form). Flags holds its variant, 4 or 5 |
| 3 | a raster the built-in does not draw. A unit that uses one needs `nome-only` |

### Coordinates

User space is **1/1024 CSS px** (vectorpath units). Polygon rings (commands 1
and 4) and image and tile rectangles are in **layout units, 1/64 px**,
multiplied by 16 to reach user space. A matrix is `a b c d e f` as in PDF:
`x' = a x + c y + e`, `y' = b x + d y + f`. The linear parts are Q16
(65536 = 1) and `e`, `f` are in user units. The base transform maps user
space to device pixels: scale `round(dpi * 65536 / 96) / 65536 / 1024`, then
subtract the origin.

A colour is a word `0xAARRGGBB`, straight alpha, in the colour space of
header word 6.

A **path** (`vp`) is `op, count, operands` repeated: 1 move (x, y), 2 line
(x, y), 3 cubic (x1 y1 x2 y2 x y), 4 close. **Rings** are a ring count, then
for each ring a point count followed by x y pairs. Each ring closes itself.

### Commands

A command is an opcode, a length, then *length* operands. A reader skips any
command it does not draw by its length. The opcodes are frozen for v1. A
change to nome's internal tape is mapped by the lowering or becomes v2.

| op | operands | capability |
| --- | --- | --- |
| 1 | fill polygon: rule (0 nonzero, 1 evenodd), space, colour, rings | `fill` (`fill-evenodd` for rule 1) |
| 10 | fill path: rule, space, colour, vp | `fill` (`fill-evenodd`) |
| 11 | stroke: space, colour, width, cap (0 butt 1 round 2 square), join (0 miter 1 round 2 bevel), Q16 miter limit, dash offset, dash count, dashes, vp | `stroke` |
| 17 | gradient: rule (0, 1, or 2 stroke), path length, vp, then the record: kind (2 axial, 3 radial, 4 mesh), spread (0 pad 1 repeat 2 reflect), six coordinates (axial x0 y0 x1 y1; radial x0 y0 r0 x1 y1 r1), a matrix from gradient to user space, stop count, then for each stop a Q16 offset, an opaque `0xRRGGBB` and a Q16 alpha, then two domain words. A mesh appends its triangles. A stroke appends the stroke operands of command 11 | `gradient-linear`, `gradient-radial` or `gradient-mesh`, plus `fill`/`stroke` |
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
| 3 | image: id, x, y, w, h (LU). A pixel image fills the rectangle, sampled at device pixel centres. A picture draws its commands into it | `image`, or `picture` |
| 6 | tile lattice: id, the painting area x y w h, tile w h, step x y, origin x y (LU). A step of 0 is one tile | `image-tile` |
| 32 | cropped tile: command 6's operands, then the source size and crop rectangle | `image-tile` |
| 31 | pattern: rule, path length, vp, then the cell width and height, a cell-to-user matrix, the form's size and the form's image id | `pattern` |
| 21 | masked image: colour image id, mask image id, w, h (and a luminance/alpha flag) | `mask` |
| 41 | mask scope: mask image id, kind (1 luminance, 0 alpha); content until 42 | `mask` |
| 2, 29 | glyph run: font, size, space or count, colour, then glyph id, x, y (LU) per glyph (29 adds its ActualText). Fill the outline | `glyph-font` |
| 25 | text mode scope: inside mode 3, glyph runs are not painted | |
| 26 | end text mode | |
| 64 | glyph outline (glyph form 1): rule, colour, edge count, then x0 y0 x1 y1 per edge in user space (1/1024 px, under the transform stack, like a path). Edges come contour by contour and chain end to start, and each contour closes. These are exactly the font edges the built-in maps and fills for the run it replaces, so a picture's glyphs are lowered too | `glyph-outline` |
| 37 | blur scope | `nome-only` |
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
| 13 | `picture` | a picture image (nested commands) |
| 14 | `pattern` | 31 |
| 15 | `mask` | 21, 41 |
| 16 | `glyph-font` | 2, 29 drawn from font bytes |
| 17 | `glyph-outline` | 64 |
| 18 | `nome-only` | never declarable: 37, or a raster kind 3 |

## The reference plugin and the conformance kit (D1729)

`host/cli/src/skia.rs` draws tape v1 with tiny-skia 0.11.4 (BSD-3-Clause; see
THIRD_PARTY_NOTICES.md). It is built only with the CLI's optional `tiny-skia`
feature and is never a default dependency. It declares `fill`,
`fill-evenodd`, `stroke`, `clip`, `transform`, `group`, `opacity`, `blend`,
`gradient-linear`, `gradient-radial`, `image`, `image-tile`, `picture` and `glyph-outline`. It was
written only from this page.

`bb raster-plugin --backend X` is the conformance kit, where `X` is
`builtin-tape`, `tiny-skia` or `external:PATH`, a nome CLI built with its own
backend. It runs three suites through `nome --raster-backend X
--raster-report`, each at its own tolerance:

- `bb rasteraa`'s edge-coverage page, against the analytic area
- the pinned resvg subset as PNG, against resvg's PNGs
- the static reftests as PNG, against their references

For each suite it prints the backend's pass count next to the built-in's, the
share of units the backend drew, and which capabilities sent the rest to the
built-in. `builtin-tape` must equal the built-in exactly, and the kit checks
that.

## Not in v1

- **Other colour spaces and ICC profiles.** Every colour reaching a raster
  unit is already sRGB: nome converts first. Header word 6 is where a later
  version names another space.
- **Native filter primitives.** Islands send their *content* to a backend;
  the filter graph stays nome's.
- **Callbacks from JavaScript/Wasm, Dart and the pod.** The Wasm SDK drives
  embedder callbacks as resumable protocols that run between stages, and the
  pod is a separate process. A backend that must be called while a page is
  emitted needs a synchronous import, which is future work. These hosts render
  with the built-in.
