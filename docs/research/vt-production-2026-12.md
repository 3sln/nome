# VT production quality: frame formats, colour, image quality, throughput, deliverables (2026-12-31)

**Status: DESIGN, branch `vt-prod` (based on `vt`).** An addendum to the VT
design ([vt-design-2026-12.md](vt-design-2026-12.md), decisions VT-1..VT-20,
plan VT1-VT9). Nothing here is engine code. The draft contract is in
[SPEC-VT.md](../../SPEC-VT.md) §8-§10 (marked DRAFT).

Owner requirements of 2026-12-31, verbatim:

1. "our video renderer, when supplied with a custom codec, or whatever it's
   called, should be able to produce production quality content, suitable
   for high end youtube or holywood commercials, etc. I'm not sure what goes
   into that, but I guess frame rate and resolution need to scale well."
2. "We need these configurable. For example 8K is good for production
   rendering, but for previews/thumbnails, etc; something smaller and faster
   is better."
3. Renders take a **batch of arbitrary time points** (an editor scrubber
   sends thumbnail times in batches). The VT1 worker is adding
   `Scene.render_frames(times, settings)` for this: unsorted times, frames
   streamed back in the caller's order, one forward walk with checkpoints and
   frame reuse, cancellable, state kept across batches. This note does not
   redefine that API. It says which settings and presets apply to it, and
   how much memory and latency a batch may cost (§8.4).

Standing guidance: reuse the existing interfaces and patterns; nome ships no
codec (the encoder is the embedder's `Encoder` port, VT-15/§7.2) and decodes
no media (the `MediaDecoder` port). Decisions continue the design's
numbering at **VT-50** (VT-21..VT-49 are left to the VT1 worker). Engineering
trade-offs are decided here; §15 lists the three owner questions, each with a
default that work proceeds on.

## 0. What "production quality" means, in one paragraph

A commercial or a high-end YouTube master is judged on these points. Exact
frame timing: 23.976 means 24000/1001, cues land on the intended frame, and
timecode reads right. No banding in gradients and dark fades, so the pipeline
carries more than 8 bits and dithers wherever it has to drop bits. Correct,
tagged colour: the file says Rec.709, P3 or Rec.2020, SDR or PQ/HLG, and the
pixels match the tags. Alpha that compositors can use (ProRes 4444). Clean
edges that do not shimmer or jitter when they move slowly. Resampled footage
and photos that neither alias nor go soft. Optional motion blur, so fast
motion does not strobe. Audio at 48 kHz that is sample-locked to picture. A
render time that scales linearly with pixels and frames, in bounded memory,
from 8K masters down to fast thumbnails, with every quality axis a setting.
nome already has much of this: exact rational time (VT-4), exact-area
antialiasing (D1689), Q24 colour conversion and CSS gamut mapping (D1168),
ICC evaluation (`nome.cms`), bounded and parallel raster (D1713, D1714) and
byte identity across hosts. What it lacks is a **deep pixel pipeline**: today
every paint boundary, coverage value, image sample and surface is 8-bit
sRGB. The rest of this note works out the gap.

## 1. What nome has today, and the gap

| area | today (SPEC, kin) | gap for production |
| --- | --- | --- |
| surfaces | `nome.surface`: premultiplied 8-bit RGBA, **one `I32` cell a channel** (16 bytes a pixel), `su-mul` = `a*b/255` | the storage already holds 24+ bits a channel at no extra memory; only the arithmetic is 8-bit |
| coverage | exact area in 1/1024 x 1/256 px units, `ra-full` 262144, **rounded to 0..255** (`nome.raster`) | 256 coverage levels quantise slow-moving edges; deep frames need the area at 16 bits |
| colours | D1168: retained modern colours, Q24 converter, CSS Color 4 gamut map **to sRGB**, then 8-bit straight RGBA | the gamut target must be the working space (P3, Rec.2020), and the result must keep its precision |
| gradients | css-images-4 interpolation in any `color-mix()` space; samples kept where the straight line misses by **a byte** | the tolerance must follow the working depth, and output needs dithering |
| images | PNG/GIF/WebP decoded to 8-bit straight `0xAARRGGBB`; 16-bit PNG reduced to 8 bits; `iCCP` read only for PDF; **raster ignores profiles**; JPEG/JP2 have header readers only, so a JPEG never reaches a PNG page | deep images, input colour management, and JPEG stills through the decoder seam |
| sampling | nearest or bilinear at the device pixel centre | minification aliases; needs a prefilter |
| raster cost | D1713: ops cost their own area; D1714: a page is an executor unit (window 16), `pixels-total` a page; 1080p chart frame 440 ms serial, 108-114 ms at 8 threads; **PNG deflate ~40% of a 1080p frame** | raw frames skip PNG encoding; 8K needs bands (§8.2) |
| raster port | seam v3 (VT-100..VT-108, [vt-raster-seam-2026-12.md](vt-raster-seam-2026-12.md)): sessions, content-hashed resources, the frame format record with a capability word per non-display value, quality routing, changed-region hints | deep units are routed by the format words; the built-in draws them by default once VT-P1a gives it a deep walk |
| output | PNG: 8-bit sRGB RGBA, no colour tags | PNG16 with `cICP`, and frame formats with full colour metadata at both seams |

## 2. Time: frame rates, timecode, frame-accurate cues

### 2.1 Rates (VT-50)

Rates are exact rationals (VT-4). Every rate a deliverable needs is accepted,
with no upper bound below the `frames` limit: 24, 25, 30, 48, 50, 60, 120,
and the NTSC family 24000/1001, 30000/1001, 48000/1001, 60000/1001,
120000/1001. **Decimal aliases**: the strings `23.976`, `29.97`, `47.952`,
`59.94` and `119.88` mean the exact 1001-family rate, not the decimal. ffmpeg
does the same, and nobody who writes 29.97 means 2997/100. An alias gives a
`vt-fps-alias` info diagnostic, and canonical form writes `"30000/1001"`. Any
other decimal is read exactly. The rate is constant: variable-rate output is
out of scope.

### 2.2 Frame times and cue landing (VT-51)

Frame `i` is sampled at its start time `s + i*D/N`, exactly. That is the
design's rule, and the motion-blur shutter (§6.3) centres on it. A cue at
time `T` is visible from the first frame whose time is `>= T`. At 30000/1001
a cue at `1s` lands on frame 30 (1.001 s), not 29. `nome timeline check --fps
R` reports every cue time that is not on a frame boundary at R, with the
frame it lands on (`vt-cue-between-frames`, info). Authors who think in
frames write `75f` or a timecode (§2.3). Media times passed to the decoder
are rationals `(num, den)`, never floats. A 24000/1001 clip in a 24000/1001
timeline therefore asks for presentation time `i*1001/24000`, which equals
the frame's PTS, and the classic off-by-one frame from float seeking cannot
happen. A stock decoder recipe must select by exact PTS or frame index
(VT6).

### 2.3 Timecode (VT-52)

SMPTE ST 12-1 timecode is both a **time syntax** and **output metadata**:

- Timeline key `timecode-start` (default `"00:00:00:00"`) labels frame 0. It
  is metadata: times stay relative to 0.
- A time may be written `"HH:MM:SS:FF"` (non-drop) or `"HH:MM:SS;FF"` (drop
  frame). It is read as a frame label, converted to a frame index relative
  to `timecode-start`, and then to an exact time. A timecode time requires
  `fps` (`vt-fps-required`). Drop frame is valid only at 30000/1001 and
  60000/1001 (`vt-timecode-drop`). It drops labels 00 and 01 (00-03 at
  59.94) at each minute except every tenth. Non-drop at a 1001 rate is
  allowed and counts nominal frames (`FF` < 30).
- `summary()` gives each cue its timecode. The encoder header carries
  `timecode` (the first frame's label, `;` for drop frame), which the ffmpeg
  recipe passes as `-timecode`.
- Laws: label → index → label round-trips for every frame of 24 h at each
  rate, and the known anchors hold (29.97 DF: `00:01:00;02` = frame 1800,
  `00:10:00;00` = 17982).

### 2.4 Preview rates sample the master's times (VT-53)

A preview at a lower rate (the `fps` setting) samples the master timeline at
its own exact frame times. Nothing is resampled. A 12 fps preview of a
30000/1001 scene shows the state at `i/12`, and a cue still lands at its
exact time, so a preview frame at `t` is the master frame at `t` (both are
the state at `t`; §9 says when the bytes agree). A `render_frames(times)`
batch is the general case: any exact times at all.

## 3. Frame formats at the seams

### 3.1 Who converts what (VT-54)

nome hands **RGB(A) with full metadata**. The encoder, or the caller, does
YUV: matrix (BT.709, BT.2020 NCL), range (full or limited), chroma
subsampling and siting, and interlacing (out of scope). nome never produces
YUV, for three reasons. Every encoder has its own fast, correct converter
(swscale/zscale, VideoToolbox, Media Foundation, WebCodecs). The matrix and
siting are codec-container conventions, not rendering. And byte identity is
promised for what nome produces, so it should end where rendering ends. The
**decoder seam mirrors this**: a `MediaDecoder` returns RGB(A) and tags, and
YUV-to-RGB is the decoder's job.

### 3.2 The frame format record

One record describes pixels at both seams (`Encoder.begin`'s header and
`MediaDecoder.frame`'s answer). The kin name is `nome.frameformat`:

| field | values | meaning |
| --- | --- | --- |
| `layout` | `rgba`, `rgb` | channel order, interleaved, rows top to bottom |
| `sample` | `u8`, `u16`, `f16` | container: one byte; two bytes little-endian; IEEE half little-endian |
| `depth` | 8, 10, 12, 16 (u16 only: 10, 12, 16) | significant bits: u16 values lie on the `depth`-bit lattice **scaled to full range** (`v = round(q * 65535 / (2^depth - 1))`). An encoder that narrows to `depth` bits gets back `q` exactly. Bits are not shifted |
| `alpha` | `premultiplied`, `straight`, `none` | `none` iff `layout` is `rgb` |
| `primaries` | `srgb` (= BT.709), `display-p3`, `rec2020` | CIE primaries and white (D65 for all three) |
| `transfer` | `srgb`, `bt709`, `pq`, `hlg`, `linear` | the encoding of the values; `linear` is required for `f16` |
| `reference-white` | nits, default 203 | where CSS white (1.0) sits for `pq`/`hlg` (ITU-R BT.2408) and for `f16` scene values |
| `peak` | nits, for `pq` | the clamp ceiling; the header's mastering peak |

The Encoder port's existing default, premultiplied RGBA8 (the raster port's
contract), is the record `rgba u8 8 premultiplied srgb srgb`, so GIF, APNG
and every VT5 embedder are unchanged. The CLI's `exec:` pipe today writes
straight RGBA8, which is `rgba u8 8 straight srgb srgb`.

**`f16` without floats in kin (VT-55).** Half-float conversion to and from
the Q24 working value (§4.1) is integer bit manipulation: unpack sign,
exponent and mantissa, shift, then round to nearest even. It gives the same
bits on every host and in Wasm, with no float arithmetic in kin (SPEC §7). So
EXR-style scene-linear `f16` is accepted from decoders and offered to
encoders without breaking identity. nome keeps no float intermediates of its
own: Q24 integers cover what float16 is used for (headroom and dark
precision; §4.1).

### 3.3 Alpha (VT-56)

The working surface is premultiplied, as it is today. The frame format says
what leaves. `straight` is the default for exec/ffmpeg and for ProRes 4444,
whose alpha is unassociated. `premultiplied` is for EXR-style and
compositing-package masters. Un-premultiplying happens once, at the output,
from the deep working value. At 16 bits the low-alpha precision loss of the
8-bit path is gone. A pixel with alpha 0 has colour 0 (`su-unpremul`'s rule,
kept). `rgb` (alpha `none`) composites the frame over **nothing**, not over
black: a frame with transparent areas and no background gives
`vt-alpha-dropped` (warning, once a scene). Authors who want black put a
background on the root, as on the web.

### 3.4 Tags in the output

nome's own 16-bit output (the PNG16 sequence, §10) writes PNG 3rd edition's
`cICP` chunk: primaries, transfer, matrix 0 (RGB) and full range. An `iCCP`
chunk is added for readers without `cICP` when the format is SDR (`srgb`,
`display-p3`, `rec2020` with an ICC profile from nome's pinned set). The exec
recipes pass the same record as ffmpeg tags (§10.2). The `bb vt-deliver` gate
checks the tags, and decodes the output back to check that the pixels agree
with them (§12).

## 4. The colour pipeline

### 4.1 Working values: Q24 in the existing cells (VT-57)

A **deep frame** is rasterised in a working value of **Q24** (2^24 = 1.0,
`nome.convert`'s unit, `cm-one`) per channel, premultiplied, stored one `I32`
cell a channel. That is the same memory as today's surface, because today
already spends a whole cell on each 8-bit channel. Products are taken in
`I64` and rounded half away from zero (`nome.lu`'s rule, `su-mul`'s
discipline). The range is [0, 127.99]. That covers HDR headroom
(10000/203 ≈ 49.3 times reference white in linear, ≈ 5.3 in the
extended-sRGB encoding). It also covers the dark precision that linear-light
compositing needs: a 16-bit sRGB step near black is ~1.2e-6 in linear, about
20 Q24 units. Q16 could not hold it, which is why the unit is not Q16.

There are two raster pipelines, selected by the frame format:

- **`display` (8-bit)**: today's walk, byte for byte. It is used for PDF,
  PNG, SVG islands, GIF/APNG, every `u8 srgb` format and the `draft`/
  `thumbnail` presets. None of its bytes move: every existing gate stays as
  it is.
- **`deep`**: every other format. Same tape, same walk, same exact-area
  coverage. Coverage, colours, image samples and surfaces are Q24, and
  quantisation happens only at the output (§4.6).

`nome.surface` and `nome.rasterdl` gain the depth as a walk parameter. They
are not forked, so D1713's bounded work and D1714's units hold for both. A
law ties them together: a deep frame in `srgb`/`srgb`, quantised to 8 bits
**without** dither, is within ±1 of the display pipeline on every channel of
every `bb vt` fixture. The mutant "deep `su-mul` divides by 255" fails it.

### 4.2 Working primaries and the paint boundary (VT-58)

The working primaries are the output's (`srgb`, `display-p3` or `rec2020`).
D1168's paint boundary is reused with two changes. Its gamut map targets the
working gamut instead of sRGB: the same CSS Color 4 binary-search/MINDE
algorithm and the same Q24 converter, with only the destination matrix
changed. And its result stays Q24 instead of being cut to 8-bit RGBA. So
`color(display-p3 1 0 0)` in a P3 frame is exactly P3 red, and in an sRGB
frame it is D1168's mapped value at full precision. Gradient stops go
through the same boundary. A gradient's interpolation space is CSS's
(css-images-4, unchanged), and the sampled-row tolerance follows the depth
(1/2^16 of the range in deep frames, a byte in display frames).

**CSS colours are SDR (VT-59).** CSS white is reference white. Values are
gamut-mapped into [0, 1] of the working primaries, as on an SDR web page.
HDR highlights above reference white come only from HDR media and images
(§4.5). CSS HDR syntax (`rec2100-pq`/`-hlg`/`-linear` spaces,
`dynamic-range-limit`, `color-hdr()`) is deferred until CSS Color HDR
stabilises, because none of it is needed to deliver an HDR master of an SDR
motion graphic over HDR footage.

### 4.3 Compositing space: CSS's by default, linear by option (VT-60)

CSS composites, blends and interpolates in gamma-encoded values (sRGB's
curve, applied to the working primaries; `display-p3` uses the same curve).
That is what a browser preview shows. **The default for every deep format is
the same encoded compositing**, extended above 1.0 by the sRGB curve
mirrored and continued (as extended-sRGB/scRGB-nonlinear), so HDR media keeps
its headroom in the same space. A scene then looks the same in a browser,
in an 8-bit GIF and in a 16-bit HDR master. The setting
**`compositing=linear`** composites, blends and resamples in linear light.
That is physically correct and gives softer edges, brighter blurs and
thinner-looking text, as in Nuke or After Effects' "linear working space". It
is opt-in because it changes the look relative to the web. A scene's look is
the author's, and authors preview in a browser. Filters keep their own
`color-interpolation-filters`. Motion blur always accumulates in linear
light (§6.3).

### 4.4 Output transfer (VT-61)

The working value is converted once per pixel at the output:

- **`srgb`**: the identity in encoded mode. In linear mode, the sRGB OETF.
- **`bt709`**: **the same code values as `srgb`, tagged BT.709.** sRGB and
  BT.709 share primaries. The established practice (browsers decoding web
  video, After Effects' defaults, YouTube) is to pass display-referred
  sRGB-encoded values through and tag them BT.709 / BT.1886. Converting
  through the BT.709 camera OETF would darken the look compared with the
  author's browser preview. `transfer-exact=1` instead maps sRGB display
  light to the BT.1886 (gamma 2.4) inverse, for colourists who want a
  reference-monitor match.
- **`pq`**: decode to linear, take 1.0 = `reference-white` nits (203 by
  default), clamp to `peak`, then apply ST 2084. CSS white becomes PQ 0.580
  (BT.2408's 58%).
- **`hlg`**: decode to linear and scale so that reference white gives
  signal 0.75 (BT.2408), then apply the BT.2100 HLG OETF. The system gamma is
  the display's, not nome's.
- **`linear`** (f16 only): linear relative to reference white.

The transfer functions are kin, Q24, with `nome.convert`'s power (`cv-powr`)
and the same rounding. A law against an independent Python implementation
(the `gamut` gate's method) checks them at 4096 points per curve.

### 4.5 Input colour management (VT-62)

In deep frames every source is converted to the working space once, at
decode, and memoised with the decoded pixels:

- **PNG**: `cICP` wins, then `iCCP`, then `sRGB`, then `gAMA`+`cHRM`. With
  no tag the image is sRGB. 16-bit PNGs stay 16-bit.
- **WebP** ICC, **GIF** (sRGB).
- **ICC profiles**: `nome.cms` already evaluates matrix/TRC and LUT
  profiles in Q24 (it does sRGB↔CMYK for PDF/X). The extension is RGB →
  PCS → working RGB, relative colorimetric, through the same pipeline
  pieces. Display P3, Adobe RGB, ProPhoto and camera-ish matrix profiles
  are all matrix/TRC.
- **Decoder frames** (§5.1) carry the frame format record, so a PQ BT.2020
  clip becomes linear, is scaled by its `reference-white` and is encoded
  into the working space. An SDR clip in an HDR frame sits at reference
  white, which is the BT.2408 placement. HDR footage in an SDR frame is
  tone-mapped with BT.2390's EETF to the SDR peak in kin. It is
  deterministic, and the warning `vt-hdr-to-sdr` says it happened.
- **Display pipeline untouched**: 8-bit frames keep today's unmanaged
  behaviour (samples taken as sRGB). Managing them would change existing
  PNG bytes. A scene that needs managed colour in a GIF renders deep and
  quantises (`--format rgba8-managed` is just a frame format whose depth is
  8 with the deep pipeline). It is documented, not hidden.

### 4.6 Quantisation and dithering (VT-63)

nome dithers wherever it removes precision it computed: deep to 8 bits,
deep to a 10- or 12-bit `depth`. It does not dither for 16-bit output or
`f16` (rounding only), and it never dithers in the display pipeline (byte
identity). The dither is a **fixed 64x64 blue-noise threshold tile**. It is
generated once by a checked-in void-and-cluster script, stored as kin data
(as `brotlidata.kin` is), and regenerated identically by a law. Its amplitude
is ±0.5 LSB of the target depth. It is anchored at the frame origin and
offset per channel by (17, 29) and (37, 11), so channel noise does not
correlate. It is **constant across frames, not temporal**: a static gradient
stays bit-identical from frame to frame, so `repeat_of` and the encoder's
inter-frame prediction keep working, and nothing shimmers. Alpha is rounded,
never dithered. Check: a 3840-wide dark gradient (0 → 0.25) at 8 bits has
no flat run wider than 24 px, against ~60 px undithered. The mutant "dither
off" fails it, and the same gradient at 16 bits has ≥ 3000 distinct values.

## 5. Image quality

### 5.1 The `MediaDecoder` seam, extended (VT-64)

`frame(blob, url, media_time, w, h, want)` gains `want`, the frame format
and size nome would like (the working primaries, `u16` for deep frames, `u8`
for display frames, and the **decode scale** from §7). The answer carries
its own frame format record. nome converts whatever arrives (§4.5), so a
decoder that ignores `want` is still correct. The VT6 API takes the record
from its first version, with only `rgba u8` accepted until VT-P1b, so there
is no second break.

**Stills nome cannot decode go through the same seam (VT-65).** JPEG and
JPEG 2000 reach PDF whole and have no kin pixel decoder, so a PNG page draws
nothing for them today. AVIF, HEIC, TIFF, DPX and EXR have no decoder at
all. In a frame, such an image is asked of the `MediaDecoder` as a
zero-duration medium at `media_time` 0, memoised like any picture. This is
the owner's seam rule (nome decodes no media) applied to photos. The stock
ffmpeg decoder reads all of them. A kin baseline JPEG decoder (deterministic
IDCT) would also serve PNG pages. It is a separate, later item and not
needed here.

### 5.2 Antialiasing and determinism (VT-66)

The exact-area coverage of D1689 stays. In deep frames the area is rounded
to 16 bits (`ra-full` 262144 → 0..65535) instead of 0..255, so an edge
moving at 0.01 px a frame changes its pixels every frame. Rounding is still
integer and identical everywhere. The **`aa` setting** has three values:
`exact` (default), `fast`, which counts coverage on a 4x4 sample grid (about
2x cheaper on glyph-heavy frames; `draft`'s), and `off`, which takes the
pixel centre (`thumbnail` may use it). Each is deterministic. Known
limitation: area coverage has **conflation seams**, a faint line where two
shapes share an edge (the same as browsers and Skia). Motion blur's
supersampling hides it. A fix (exact union coverage across ops) is not
planned.

### 5.3 Subpixel motion: no snapping (VT-67)

Nothing animated is snapped to pixels. Transforms keep Q16 linear parts and
1/1024 CSS px translations. Device points round to 1/256 px after the
transform. Glyph outlines are unhinted and positioned at 1/256 px, so a
slowly zooming or panning title neither wobbles nor steps. Layout-affecting
animated values move in layout units (1/64 CSS px; at a 4x raster scale that
is 1/16 device px, below visibility). The **jitter gate** renders text and a
thin rule panning 0 → 2 px over 60 frames, plus a slow rotation, at 1080p
deep. The rendered alpha's centroid must advance monotonically and stay
within 1/64 px of the analytic path on every frame. The mutant "round
translations to whole device pixels" fails it.

### 5.4 Resampling (VT-68)

Sampling today is nearest or bilinear at the pixel centre, which aliases
under minification. That matters as soon as an 8K plate or a 4K clip is
shown in a 1080p frame or in a thumbnail. The setting **`resample`** has two
values:

- `bilinear`: today's behaviour, and the display pipeline's default (byte
  identity).
- `quality`: the deep default. A **mip pyramid** of exact 2x2 box
  reductions in Q24 is built lazily per decoded image and memoised. Sampling
  picks the level whose footprint is 1-2 texels on the more-shrunk axis
  (the conservative choice: one axis may be slightly soft, but nothing
  aliases). Within it, **Catmull-Rom bicubic** sampling is clamped to the
  neighbourhood's min/max, so there is no ringing overshoot. Magnification
  uses bicubic on level 0. `image-rendering: pixelated`/`crisp-edges` stay
  nearest.

Laws: bicubic equals an independent Python implementation at 1000 random
points. A 3.7x downscale of a 1 px checkerboard leaves energy below 2% of
the source above the new Nyquist, where bilinear leaves 30%; the
"bilinear" mutant fails that. Decoded media frames are requested at the
displayed size (`w, h`), so a decoder that obeys does the big reduction
itself, and nome's filter only handles the remainder.

### 5.5 Text at video scale

Video text is large, so exact-area unhinted outlines are what production
wants. Two conventions follow VT-60. Text weight under `compositing=linear`
looks lighter, as in Nuke. Encoded mode matches the browser. Small text
(≤ 12 px at 1080p) is soft, as in every unhinted renderer. Hinting would
reintroduce the stepping that §5.3 removes, so it is not added.

## 6. Motion blur (VT-69, opt-in)

### 6.1 The model

A camera shutter open for `shutter-angle/360` of a frame interval. Frame `i`
at time `t` (§2.2) is the average of `S` **subframes** at exact rational
times

    t_k = t + phase + (k + 1/2) * (angle/360) * (D/N) / S        k = 0..S-1

with `phase = -(angle/360) * (D/N) / 2` by default, a centred shutter
(After Effects' default phase for 180°). `shutter-phase` overrides it. Each
subframe is the full state at `t_k`: animations, transitions, the media
clock (a decoder asked for `m(t_k)`; 24p footage mostly repeats, as it
should, because footage carries its own blur), and cue events whose time
falls inside the interval apply to the later subframes. The sample times are
stratified midpoints with no random jitter, so the result is a function of
the settings.

### 6.2 Settings

| setting | default | range |
| --- | --- | --- |
| `motion-blur` | `off` | `off`, `on` |
| `shutter-angle` | 180 | 1..360 degrees |
| `shutter-phase` | centred | a signed angle |
| `motion-blur-samples` | 16 | 2..64 (`master` preset 32) |

### 6.3 Accumulation

Subframes are rasterised deep. Their premultiplied values are converted to
linear and summed in `I64`, divided by S with rounding, and converted back
to the working encoding. Linear light is how a shutter integrates, whatever
the compositing space. **Fast paths, gated equal to the slow path:** if all S
subframe fingerprints (§8.2 of the design) are equal, the frame is one
subframe, and the bytes equal the frame without blur. A static hold costs
nothing extra. Subframe fingerprints equal to the previous frame's subframes
are reused. A one-sample blur equals the frame at the shutter's centre.
Checks: a 400 px/s rectangle at 24 fps with 180° has an 8.33 px ramp,
measured against the analytic box convolution to ±0.5 px. `shutter-angle`
360 versus 180 doubles the ramp. A static scene with and without blur gives
identical bytes. The mutant "average in encoded space" fails the ramp's
midpoint value.

Cost: up to S times a frame, which is why it is opt-in and the `draft`,
`preview` and `thumbnail` presets force it off (§7). Frame interpolation
(synthesising in-between frames from neighbours) is out of scope: nome can
render the real in-between state at any rational time, which is better.

## 7. Settings, presets and profiles: every quality axis is configurable

### 7.1 Principle (VT-70)

**Every quality axis is a render setting, not a property of the scene.** The
scene (base document and timeline) says what happens and at what authored
size. Settings say how one particular render samples it. They are ordinary
nome settings (`config.setting(name, value)`, `--setting name=value`, kin
validation, `setting-refused`; docs/settings.md), so every host, Wasm, the
pod and the CLI get them through the existing plumbing, and
`Scene.render_frame(t, settings)` / `render_frames(times, settings)` /
`thumbnails` / `encode` take the same names.

| setting | values | what it controls |
| --- | --- | --- |
| `output-scale` | rational `> 0`, or `WxH` | **raster scale only** (§7.2) |
| `fps` | `N[/D]` or alias | the sequence's sampling rate (§2.4) |
| `range` | `A..B` | the sequence's span (VT5) |
| `frame-format` | a record name (`rgba8`, `rgba16-srgb`, `rgb16-pq2020`, ...) or the record's fields | depth, alpha, primaries, transfer (§3.2), and with it display or deep pipeline |
| `compositing` | `srgb`, `linear` | §4.3 |
| `aa` | `exact`, `fast`, `off` | §5.2 |
| `resample` | `bilinear`, `quality` | §5.4 |
| `dither` | `on`, `off` | §4.6 (on where it applies) |
| `motion-blur`, `shutter-angle`, `shutter-phase`, `motion-blur-samples` | §6.2 | |
| `media-scale` | rational `(0, 1]`, default = `output-scale`'s ratio capped at 1 | the decode size asked of the `MediaDecoder` (§5.1), relative to the displayed size |
| `quality` | a preset name | the bundle below |
| `profile` | a deliverable name | a bundle plus the encoder recipe (§10) |

### 7.2 Output scale: layout stays at the authored size (VT-71)

A scene is laid out at its authored `size` in CSS px. **`output-scale`
changes only the raster scale**: the frame medium's `raster-dpi` becomes
`96 * scale`. A 3840x2160 scene previews at 0.25 as 960x540 with exactly the
same boxes, line breaks and animation values, because layout, cascade and
the timeline never see the scale. A preview is faithful in **geometry**. It
is not a downscaled master in **pixels** (§9). `WxH` must have the scene's
aspect ratio (`vt-aspect-mismatch`, refused; no letterboxing in v1). `96 *
scale` is carried as an exact rational device scale. The tape header's
integer `dpi` is extended by a `dpi-denominator` word in the frame tape (an
internal tape field: external backends get deep units only if they declare
the capability, §7.5), so 1366 → 0.25 is fine. Formats that subsample chroma
need even dimensions, so a profile refuses odd results (`vt-size-odd`), and
a preset rounds the scale down to the nearest even size.

### 7.3 Quality presets (VT-72)

A preset is a **data record** in kin (`nome.vtpresets`, generated from
`kin/scripts/vtpresets.json` like the other tables, and listed in
docs/settings.md by `bb settings`). It sets defaults for the settings above:

| preset | output-scale | frame-format | aa | resample | motion blur | media-scale | dither | use |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `thumbnail` | fit to `max-width` (default 320 px) | `rgba8` (display) | `fast` | `bilinear` | off | output ratio | off | scrubber strips, timeline thumbnails |
| `draft` | 0.5 | `rgba8` (display) | `fast` | `bilinear` | off | output ratio | off | interactive scrubbing, quick review |
| `preview` | 1 | `rgba8` (display) | `exact` | `bilinear` | off | 1 | off | the GIF/APNG/PNG default; today's pipeline |
| `review` | 1 | `rgb16-srgb` (deep) | `exact` | `quality` | as scene settings, samples 8 | 1 | on | client review encodes |
| `master` | 1 | the profile's, else `rgba16-srgb` | `exact` | `quality` | as settings, samples 32 | 1 | on | deliverables |

**Layering**: built-in defaults < `quality` preset < `profile` < explicit
settings. Explicit always wins, so `--profile youtube-4k-hdr --quality draft`
gives a draft-quality frame in the HDR format. A combination the profile's
encoder cannot take (draft's `rgba8` into a 10-bit PQ profile) is resolved
by the profile's format winning over the preset's (`vt-preset-overridden`,
info). With no `quality`, a render is `preview`, which is exactly the VT1-VT9
behaviour, so nothing shifts. Users add presets as JSON files of the same
shape (`--quality FILE.json`; `config.setting("quality", json)` in
libraries), validated by the same kin code.

### 7.4 Profiles (VT-73)

A deliverable profile is the same kind of record with two more parts: an
**output size and rate policy** (fixed resolution, allowed rates) and an
**encoder recipe** (§10). The frame-format part is kin's, so a library
embedder with its own encoder asks for `profile=youtube-4k-hdr` and gets the
right frames and header. The recipe part is the CLI's (`host/cli`), since
only the CLI execs ffmpeg.

### 7.5 Raster backends and deep units

Routing (D1728) is unchanged. A deep frame's unit uses a new capability word
`color-deep` (tape v3 header: Q24 colour directory, deep image kind 4, the
dpi denominator). A backend that does not declare it is never given deep
units, and the built-in draws them. A display-pipeline frame is an ordinary
PNG-page unit, so the CLI's default `--raster-backend auto` (Vello on the
GPU, else on the CPU; VT-107) speeds up drafts and thumbnails, with that
backend's own bytes (docs/raster-backend.md's "identity is per backend").
Vello writes 8-bit samples only, so deep units stay the built-in's.

## 8. Throughput and memory

### 8.1 Raw frames, no PNG

Frames for an encoder are handed over as raw buffers in the frame format.
PNG encoding (deflate), which was ~40% of a 1080p frame after D1713, runs
only for PNG outputs. This is the cheapest speed-up on the list and comes
with VT5's split of the page path (design §1, "expose a page's RGBA
buffer").

### 8.2 Bands: bounded memory at 4K and 8K (VT-74)

A deep or display surface costs 16 bytes a pixel: 133 MB at 4K and 531 MB
at 8K, for the page alone, before groups and masks. With 8 frames in flight,
8K would need more than 17 GB. So a frame larger than **`raster-band-pixels`**
(default 4 Mpx) is rasterised in **horizontal bands** of whole rows. Each
band walks the frame's tape with the band as the surface. D1713's op boxes
skip ops that miss the band, and group, mask and pattern surfaces are cut to
the band. Bands are byte-identical to the whole frame **because coverage is
a function of the row and the op's own column window** (D1713: rows can be
converted in any order; column sub-windows cannot, which is why there are no
column tiles). Bands are also executor units, so a single 8K frame (an
editor scrub at master scale) uses all cores. Filter and backdrop islands
are separate units at their own size, as today, under `pixels-total`. Gates:
banded == whole bytes over every `bb vt` fixture at band heights 1, 7 and 64
rows. The charge per band is ≤ the band budget (D1714's exact-charge
method). The mutant "band surface not cleared" fails it.

### 8.3 Streaming with backpressure (VT-75)

- A sequence is never buffered. `frames()` and `encode()` pull frames
  through a window, and `Encoder.frame` blocking is the backpressure (the
  exec pipe blocks when ffmpeg is busy).
- The window is not D1714's constant 16 for large frames. It is
  `clamp(floor(frame-window-bytes / frame-bytes), 1, 16)`. It is a function
  of the frame size and a limit, never of the thread count, so the merge
  order, failure order and bytes do not depend on `--threads`. The new
  limit `frame-window-bytes` defaults to 1 GiB: 16 frames at 4K u16 RGB (50
  MB each), 4 at 8K RGBA u16 (265 MB).
- Decoded media pictures are memoised in a **bounded** cache (new limit
  `media-bytes`, default 1 GiB, evicted by least-recent frame index, which is
  deterministic). The design's "memoised per render" would hold every frame
  of a 4K clip. Decoded frames are charged to the frame's `pixels-total`
  budget, not cumulatively to the document's.
- `repeat_of` frames are not re-rendered. An exec encoder still receives the
  bytes again, from a single kept buffer.
- Peak memory is therefore about window × frame bytes + threads × band
  working set + `media-bytes` + the scene's decoded images: ≈ 3.5 GB for 4K
  master at 8 threads, ≈ 4.5 GB at 8K.

### 8.4 Batches of arbitrary times: presets, memory and latency (VT-76)

`render_frames(times, settings)` is the API the VT1 worker defines (one
forward walk over the sorted times from the nearest checkpoint, frames
streamed back in the caller's order, cancellable, state kept across
batches). It is not redefined here. Production adds four rules:

- **Settings are per batch.** One batch has one resolved settings record
  (preset, profile and overrides). The scene's checkpoints and expansion
  memo are independent of raster settings, so a `thumbnail` batch and a
  `master` frame share them. Layout and display-list caches are keyed by
  the group and the animated values, so they are also shared: raster scale
  is applied at lowering. Only the raster output depends on the settings.
- **Per-batch memory bound.** A batch holds at most the window of §8.3
  (`frame-window-bytes`) of finished frames that the caller has not taken,
  and no more. A slow consumer stalls the walk, so a 10 000-thumbnail batch
  costs the same memory as a 16-thumbnail one. Cancelling frees the window
  at once, and the scene's checkpoints stay.
- **First-frame latency.** A batch is served in **the caller's order for
  its first frame**. The walk visits the first-requested time first from its
  nearest checkpoint, then proceeds in time order, so the frame the
  scrubber is pointing at returns first. The target is in §8.5.
- **Thumbnails use the same rules.** `thumbnails(times, max_width)` is
  `render_frames(times, {quality: thumbnail, max-width})` with PNG output,
  so it is not a separate code path.

### 8.5 Targets (VT-77)

Measured with a new **`bb bench-vt`**, a measurement and not a gate (it exits
0, as `bb bench-doc` does, and `bb gates` skips it by name). Its scene is
generated by `kin/scripts/benchscene.py`, which grows the D1710 chart scene
(docs/research/data/d1710/video_poc.py's content, now as a base document and
a timeline) to **60 s**: titles, bars, a counter, a lower third, a gradient
background, 40% static holds and one 4K test-decoder clip. It reports per
preset and resolution: frames a second, CPU seconds per megapixel-frame,
peak RSS (`/usr/bin/time -l` / `-v`), and first-frame latency of a batch.
It uses interleaved min-of-3 runs and CPU time, because the dev machine is
busy (memory: busy machine). Rows go to `docs/research/data/vt-prod/`. The
reference machine is the 10-core dev Mac at 8 threads.

| target | after | number |
| --- | --- | --- |
| T1 master | VT-P1a + VT-P5 | 60 s **4K30** (1800 frames), `master` `rgb16-srgb`, no blur: **≤ 10 min** wall, ≤ 0.15 CPU-s a Mpx-frame, peak RSS ≤ 4 GB |
| T2 master | VT9 | the same in **≤ 5 min** (paint-only fast path, holds ~free) |
| T3 scaling | VT-P5 | 8K CPU a Mpx-frame ≤ 1.15 × 4K's; peak RSS ≤ 6 GB |
| T4 draft | VT-P5 | a `draft` frame of the 4K scene (1920x1080 raster, 8-bit, fast aa): ≤ 40 ms wall at 8 threads (bands); a 64-frame batch ≥ 60 frames a second |
| T5 thumbnail | VT-P5 | first thumbnail (320x180) of a batch ≤ **30 ms** from a warm scene (checkpoint ≤ 16 groups back), ≤ 150 ms cold; steady state ≥ 200 thumbnails a second |
| T6 blur | VT-P2 | `motion-blur-samples` S costs ≤ S × the unblurred frame, and static holds ≤ 1.05 × |

The estimate behind T1: D1714's 1080p chart frame is ~430 ms CPU, ~40% of
it PNG encoding, so ~260 ms raw. That is ×4 for 4K, ×1.3 for deep
arithmetic, and ÷ about 7.5 effective cores, ≈ 180 ms a frame, ≈ 5.5 min
for 1800 frames. 10 min leaves room for a heavier scene. **Guards** (in `bb
engine`, deterministic and not timing-flaky): a 4K frame's CPU ≤ 4.6 × the
same frame at 1080p (linear in pixels; the mutant "band walk without op box
skip" fails it), and a `draft` frame of a 4K scene ≤ 0.35 × the same frame at
`preview` (the raster really is at reduced size).

## 9. What is byte-identical, and what is only equivalent (VT-78)

- **Byte-identical across Go, Rust, Java, C# and Wasm: every frame at every
  settings record.** A `thumbnail` frame, a `draft` frame, a deep 16-bit PQ
  frame with motion blur: each is a pure function of (scene, settings,
  time, decoder answers), with integer arithmetic throughout and rational
  times. `bb vt` goldens cover the presets × formats matrix.
- **Byte-identical across thread counts, band heights, batch shapes and
  orders**: the same frame from `render_frame`, from any position in any
  `render_frames` batch, from a sequence, serial or at `--threads 8`, banded
  or not.
- **Not identical, only equivalent, between settings.** A preview is **not
  a downscaled master**. It is the same layout rasterised at a smaller scale
  with possibly different aa/resample/depth, so edges and glyph coverage
  differ at the pixel level. Equivalence is checked, not assumed:
  `draft`/`thumbnail` downscaled from `master` by box filtering agree with
  a direct render within a PSNR bound (≥ 30 dB on every fixture). And deep
  quantised to 8 bits without dither is within ±1 of `preview` (§4.1).
- **Not nome's**: an encoder's or decoder's output bytes (docs say so, as
  for raster backends); a raster backend's bytes.

## 10. Deliverable profiles

### 10.1 Profiles as data (VT-79)

`kin/scripts/vtprofiles.json` defines the frame-format part (kin, every
host). `host/cli/vt-recipes.json` defines the CLI's ffmpeg argv per profile.
Both follow the same schema and are checked together by `bb vt-deliver
--lint`. Users add their own with `--profile FILE.json`. Interlaced and
broadcast-specific profiles (1080i, field order, 29.97 with pulldown) are
**out of scope**.

| profile | size / rate | frame format to the encoder | encoder (CLI recipe) | audio |
| --- | --- | --- | --- | --- |
| `youtube-1080-sdr` | 1920x1080, any listed rate | `rgb u16 16 srgb bt709` | libx264 High, `yuv420p`, crf 16, `-preset slow`, BT.709 tags, `+faststart` | AAC-LC 384k, 48 kHz stereo |
| `youtube-4k-sdr` | 3840x2160 | `rgb u16 16 srgb bt709` | libx265 Main10, `yuv420p10le`, crf 16, BT.709 tags, `hvc1` | AAC-LC 384k, 48 kHz stereo |
| `youtube-4k-hdr` | 3840x2160 | `rgb u16 16 rec2020 pq`, reference white 203, peak 1000 | libx265 Main10, `hdr10=1`, BT.2020 NCL / ST 2084 tags, `master-display` P3-D65 1000/0.0001 nits, `max-cll` (§10.3) | AAC-LC 384k |
| `youtube-4k-hlg` | 3840x2160 | `rgb u16 16 rec2020 hlg` | libx265 Main10, `arib-std-b67` tags | AAC-LC 384k |
| `master-prores-4444` | any (even), any rate | `rgba u16 16 straight srgb bt709` | prores_ks profile 4444, `yuva444p10le`, `-alpha_bits 16`, `-vendor apl0`, BT.709 tags, `.mov` | PCM s24le 48 kHz |
| `master-prores-422hq` | any (even) | `rgb u16 16 srgb bt709` | prores_ks profile 3, `yuv422p10le`, `.mov` | PCM s24le 48 kHz |
| `master-png16` | any | `rgba u16 16 straight` + the scene's primaries/transfer | **native**: 16-bit PNG sequence with `cICP`; no ffmpeg | the segment list as `NAME.audio.json` |
| `review-1080` | 1920x1080 | `rgb u16 10 srgb bt709` (nome dithers to 10) | libx264 High, crf 20 | AAC 192k |

The YouTube profiles are upload masters (YouTube re-encodes), so they are
high-bitrate 10-bit wherever YouTube accepts it. A profile with a fixed
size renders the scene at `output-scale = profile size / scene size`
(§7.2), so a 1920x1080 scene becomes a 4K master at scale 2 with identical
layout.

### 10.2 Recipe shape

The input side is always nome's raw frames on stdin:

    ffmpeg -f rawvideo -pix_fmt {ffmpeg-pix-fmt} -s {width}x{height} -r {fps}
           -i - {audio-inputs} -filter_complex {audio-graph}
           -vf scale=out_color_matrix={matrix}:out_range={range}:flags=accurate_rnd+full_chroma_int,format={pix_fmt}
           -color_primaries {p} -color_trc {t} -colorspace {m} -color_range {r}
           {codec args} -timecode {tc} {output}

`{ffmpeg-pix-fmt}` follows from the frame format (`rgb48le`, `rgba64le`,
`rgb24`, `rgba`). The matrix, range and chroma are the encoder's (VT-54). The
exact argv is pinned against ffmpeg ≥ 6 by the delivery gate (§12), which
also catches flag drift between ffmpeg versions.

### 10.3 HDR metadata (VT-80)

The mastering display and MaxCLL/MaxFALL must be in the stream header, but
nome only knows the true values after the last frame. So the profile
**declares** them, and nome **makes the declaration true**: PQ output is
clamped to the declared `peak` (MaxCLL ≤ peak by construction). nome also
**measures** MaxCLL and MaxFALL exactly (it has every pixel) and passes them
in `finish(stats)`. The CLI prints them. `--hdr-measure` renders the
sequence once at full settings to compute exact values and then encodes with
them (2x cost, opt-in). A reduced-scale measuring pass would not be exact, so
there is none.

## 11. Audio for production (VT-81)

nome still mixes nothing (VT-16). Production fixes the arithmetic around the
segment list:

- **One mapping from time to samples**: sample index `s(t) = floor(t * rate
  + 1/2)`, exact over rationals, applied to **absolute** times only, never
  to durations. Adjacent segments therefore tile with no gap or overlap, and
  29.97 fps (1601.6 samples a frame) never drifts. A segment's `in` maps the
  same way at the source's rate. The total output length is
  `s(frames * D / N)`.
- The encoder header's `audio` gains `rate` (default 48000), `channels`
  and `layout` (`stereo` default, `5.1` and `7.1` allowed by profiles). The
  segment list stays exact rationals, and each segment adds the sample
  indices at the output rate as a convenience, computed by the rule above.
- `MediaDecoder.probe` may report a source's `audio: {rate, channels,
  layout}`. nome uses it only for the summary and the `vt-audio-layout`
  warning (a 5.1 source in a stereo profile is downmixed by the encoder).
- The stock recipe trims and delays in **samples** (`atrim=start_sample=…`,
  `adelay=…S`), not float seconds, then applies `aresample=48000`, `volume`
  (gain) and `amix`, with `aformat` to the profile's layout. Loudness
  normalisation is off by default (YouTube normalises itself), and a
  profile may add `loudnorm` with an EBU R128 target. That is the
  encoder's work, configured as data.

## 12. Checks and gates

| check | what fails it |
| --- | --- |
| `bb vt` goldens gain a `settings` field: each fixture is rendered at `thumbnail`, `draft`, `preview`, `master` (`rgba16-srgb`), and a P3 and a PQ format; SHA-256 of the raw buffer and of PNG16, identical on 4 hosts + Wasm | any host divergence, any unintended byte change |
| deep→8 ±1 law (§4.1); master→draft PSNR equivalence (§9) | deep arithmetic errors; a preview that is not the same layout |
| colour values: P3/Rec.2020 primaries exact, gamut-mapped values, PQ white = 0.580, HLG white = 0.75, f16 bit patterns, against an independent Python implementation | a wrong matrix, curve or reference white |
| input CM: tagged PNGs (cICP, iCCP P3, gAMA) and test-decoder frames in each tagged space | an ignored tag |
| dither: band-width and distinct-level metrics (§4.6) | dither off, temporal dither (frame-to-frame bytes differ on a static gradient) |
| jitter (§5.3), resampling (§5.4), motion blur ramp and identities (§6.3) | snapping, bilinear minification, encoded-space accumulation |
| bands == whole, batch order == sequence, threads == serial (§8, §9) | a band, order or thread dependency |
| timecode and sample-mapping laws (§2.3, §11) | DF arithmetic, drift |
| **`bb vt-deliver`** (skipped without ffmpeg/ffprobe; on the CI Linux runner where ffmpeg is installed): renders a 2 s fixture per profile at a small `output-scale` override (tags unchanged), then `ffprobe -count_frames` checks codec/profile, pix_fmt, size, `r_frame_rate` exactly (`30000/1001`), `nb_read_frames`, `color_primaries`/`color_transfer`/`color_space`/`color_range`, HDR side data (mastering display, content light level), timecode, audio `sample_rate`, `channel_layout` and total `nb_samples` == `s(end)`. It also decodes the first and last frames back to `rgb48le` and compares them with nome's frames (PSNR ≥ 45 dB for ProRes, ≥ 38 for HEVC; alpha exact within 1/1023 for 4444) | a wrong tag or matrix (shows as a colour shift), dropped/duplicated frames, audio drift |
| `bb engine` guards: 4K ≤ 4.6 × 1080p, draft ≤ 0.35 × preview (§8.5) | non-linear scaling; a preset that does not actually reduce work |

Every kin change also runs `bb limits`, raster changes `bb identity`, new
settings `bb settings`, and new surface `bb embedders`/`bb api-diff`/`bb
wasm` (memory: gate selection). Each check above has a named mutant (memory:
mutation-testing norm). None pins a literal without a failure it catches.

## 13. Plan changes

### 13.1 Amendments to existing slices

These are small, so that VT-P slices do not break an API that has already
shipped:

| slice | amendment | size change |
| --- | --- | --- |
| VT1 | none. The decimal fps aliases (§2.1) fit `nome.vtime`'s reader if the VT1 worker has not closed the format; otherwise VT-P0 | — |
| VT5 (**done**) | `Encoder.begin` header carries the frame format record (only `rgba u8` built so far); `finish(stats)`; the window by `frame-window-bytes` (§8.3); raw frames skip PNG (§8.1); `quality` setting with `thumbnail`/`draft`/`preview` (display-pipeline presets only); `output-scale` (§7.2). As built (design VT-160..VT-171): `Open(StreamInfo)` carries the record (`rgba8`, `rgba8-straight`) and the encoder's `Capabilities` choose it; `Finish` answers the bytes written (the repeat count is the pictures' spans); the window is `frame-window-bytes`; a raster render inside the host's frame chain is the raw frame; `quality` scales the raster by `vs-preset-dpi` | M-L, unchanged |
| VT6 | `MediaDecoder.frame` takes `want` and answers a format record (`rgba u8` only); rational media times; bounded `media-bytes` memo; `media-scale`; JPEG/JP2 stills through the decoder (§5.1) | M, unchanged |
| VT7 | audio header `rate/channels/layout`; sample mapping rule and sample-unit recipe (§11) | M, unchanged |
| VT8 | `thumbnails` = `render_frames` with the `thumbnail` preset (§8.4); latency target T5 | M, unchanged |
| VT9 | the paint-only fast path holds for deep formats and motion-blur subframes (the equivalence gate runs over the settings matrix) | L, unchanged |

### 13.2 New slices

| # | slice | contents | needs | gates | size |
| --- | --- | --- | --- | --- | --- |
| VT-P0 | **Rates, timecode, scale** | NTSC aliases, `timecode-start`, timecode times (DF/NDF), `vt-cue-between-frames`, timecode in summary and header; rational device scale (dpi denominator) if not done in VT5 | VT2 | timecode laws, cue-landing fixtures at 30000/1001 | S |
| VT-P1a | **Deep raster** (the raster port already carries the format record and routes by its words, VT-102) | Q24 working walk in `nome.surface`/`rasterdl` (parameter, not fork), 16-bit coverage, deep paint boundary (sRGB primaries), deep gradient sampling, 16-bit PNG decode kept deep, blue-noise dither (+ generator law), frame formats `u16`/`f16` at the Encoder seam, PNG16 writer with `cICP`, `review`/`master` presets, `color-deep` routing | VT5 | deep→8 law, dither metrics, 16-bit goldens on 4 hosts + Wasm, `bb identity` (display unchanged) | L |
| VT-P1b | **Wide gamut + input colour management** | working primaries P3/Rec.2020, gamut map to the working gamut, `compositing=linear`, output transfers `srgb`/`bt709`(+exact)/`linear`, PNG/WebP tags via `nome.cms` RGB profiles, decoder frame records (`u16`, `f16`, tags) | VT-P1a, VT6 | colour value laws, input CM fixtures | M |
| VT-P2 | **Motion blur** | §6 settings, subframes, linear accumulation, fast paths | VT3, VT-P1a | ramp, identities, T6 | M |
| VT-P3 | **HDR** | PQ/HLG output, reference white, peak clamp, HDR media input, BT.2390 tone map to SDR, measured MaxCLL/MaxFALL, `--hdr-measure` | VT-P1b | PQ/HLG value laws; HDR fixtures | M |
| VT-P4 | **Image quality** | mip pyramid + clamped Catmull-Rom (`resample=quality`), `aa=fast/off`, jitter gate | VT-P1a | resampling laws, jitter gate | M |
| VT-P5 | **Throughput** (changed-region redraw landed with seam v3, VT-105: the built-in redraws only a frame's changed regions, byte-identically) | bands (byte-identical, executor units), window by bytes, bounded media memo, batch first-frame ordering and per-batch bound, `bb bench-vt` + `benchscene.py`, `bb engine` guards, targets T1/T3/T4/T5 recorded | VT5 (bands need nothing else; T1 needs VT-P1a) | bands == whole; guards; bench rows | M |
| VT-P6 | **Profiles and delivery** | `vtprofiles.json`/`vt-recipes.json`, `--profile`/`--quality` files, the eight profiles of §10.1, the recipe template, `bb vt-deliver` with ffprobe/decode-back checks | VT7, VT-P1b (HDR profiles: VT-P3) | `bb vt-deliver` green on the CI Linux runner | M |

Order: VT-P0 after VT2. VT-P5 straight after VT5 (it speeds up everything
after it). Then VT-P1a → VT-P1b → VT-P3, with VT-P4 and VT-P2 alongside, and
VT-P6 last (its SDR half can land after VT-P1b). The "production video"
milestone of the design (VT6-VT7) becomes **VT6-VT7 + VT-P0, P1a, P1b, P5,
P6 (SDR)**. HDR (P3) and motion blur (P2) follow.

## 14. Decisions

- **VT-50 Rates**: exact rationals, NTSC decimal aliases mean the 1001
  rates, constant rate only.
- **VT-51 Frame times** are frame starts; a cue shows from the first frame
  `>= T`; media times cross the decoder seam as rationals.
- **VT-52 Timecode** as a time syntax and as header metadata;
  `timecode-start`; DF only at 30000/1001 and 60000/1001.
- **VT-53 Lower rates sample the master's exact times**; no resampling.
- **VT-54 nome hands RGB(A) + metadata**; YUV, matrix, range, chroma and
  siting are the encoder's (and the decoder's, mirrored).
- **VT-55 One frame format record at both seams**; `u8`/`u16`/`f16`, depth
  on a full-range lattice; f16 by integer bit manipulation.
- **VT-56 Alpha**: premultiplied working, straight by default at exec/ProRes,
  `rgb` drops alpha with a warning.
- **VT-57 Q24 deep working values** in the existing `I32` cells; display
  pipeline unchanged; ±1 law ties them.
- **VT-58 Working primaries = output primaries**; D1168's gamut map targets
  them at full precision.
- **VT-59 CSS colours are SDR**; HDR highlights come from media; CSS HDR
  syntax deferred.
- **VT-60 Compositing in CSS's encoded space by default** (extended above 1),
  `compositing=linear` opt-in; motion blur always linear.
- **VT-61 `bt709` output = sRGB code values tagged BT.709**; exact BT.1886
  mapping by option; PQ/HLG via BT.2408 reference white (203 nits).
- **VT-62 Input colour management in deep frames** (cICP > iCCP > sRGB >
  gAMA/cHRM, ICC via `nome.cms`, decoder tags, BT.2390 for HDR in SDR);
  display frames stay unmanaged.
- **VT-63 Deterministic blue-noise dither**, static across frames, only
  where nome drops computed precision.
- **VT-64 `MediaDecoder` gets `want`** and answers a format record, from VT6
  on.
- **VT-65 Stills nome cannot decode go through the decoder seam.**
- **VT-66 Exact-area AA stays**, 16-bit coverage in deep; `aa=fast|off` for
  previews; conflation seams accepted.
- **VT-67 No pixel snapping of animated content**; the jitter gate guards
  it.
- **VT-68 `resample=quality`**: box mip pyramid + clamped Catmull-Rom;
  bilinear stays the display default.
- **VT-69 Motion blur** opt-in: centred shutter, stratified exact subframe
  times, linear accumulation, identities as fast paths.
- **VT-70 Every quality axis is a setting** through the existing settings
  plumbing; the scene holds none of them.
- **VT-71 `output-scale` changes the raster scale only**; layout stays at the
  authored size; aspect must match.
- **VT-72 Quality presets as kin data** (`thumbnail`, `draft`, `preview`,
  `review`, `master`); defaults < preset < profile < explicit; `preview` is
  the default and equals today's behaviour.
- **VT-73 Profiles** = a preset + size/rate policy + CLI encoder recipe; the
  frame-format part is kin's.
- **VT-74 Horizontal bands** for large frames, byte-identical; no column
  tiles.
- **VT-75 Streaming with backpressure**; window by `frame-window-bytes`
  (never by threads); bounded `media-bytes` memo.
- **VT-76 Batches**: settings per batch, raster-independent caches shared,
  bounded by the window, first requested frame first.
- **VT-77 Targets T1-T6**, measured by `bb bench-vt`, guarded by
  deterministic `bb engine` rows.
- **VT-78 Identity**: every frame at every settings record across hosts,
  threads, bands and batches; previews are equivalent, not identical, to
  masters.
- **VT-79 Profiles as data**, with interlaced/broadcast profiles out.
- **VT-80 HDR metadata declared and made true by clamping**; exact
  measurement reported, and a two-pass option.
- **VT-81 Audio**: one absolute time→sample mapping, sample-unit recipes,
  layouts in the header; nome still mixes nothing.
- **VT-100..VT-108** (the raster seam v3: quality routing, format record,
  resource ids, sessions, changed regions, concurrency, Skia, identity) are
  in [vt-raster-seam-2026-12.md](vt-raster-seam-2026-12.md).

## 15. Owner questions (each has a default; work proceeds on it)

1. **HDR in the first production release?** PQ/HLG masters (VT-P3) or SDR
   wide-gamut first? *Default: SDR (Rec.709/P3, 10/16-bit, ProRes 4444)
   first; HDR as the next slice, with CSS-authored HDR colours deferred.*
2. **Speed versus byte identity.** The kin rasteriser meets T1 (60 s 4K30
   in ≤ 10 min on 10 cores) but not real time. Is that enough, or should a
   host or GPU raster backend for deep frames (fast, with its own bytes, as
   Vello is for 8-bit frames since VT-107) be planned? *Default: kin stays the reference
   and the only deep rasteriser; a deep backend capability exists (§7.5) so
   one can be added later without changing the design.*
3. **ffmpeg in CI.** The delivery gate needs ffmpeg/ffprobe on the CI Linux
   runner (installed by the workflow; never shipped or bundled). OK? *Default:
   yes, installed with apt in the gate's workflow step; locally the gate
   skips without it.*
