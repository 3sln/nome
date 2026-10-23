# WebP images (D1162)

The WebP [RIFF container](https://developers.google.com/speed/webp/docs/riff_container),
[lossless bitstream](https://developers.google.com/speed/webp/docs/webp_lossless_bitstream_specification)
and [RFC 6386](https://www.rfc-editor.org/rfc/rfc6386) were checked on **2026-10-23**.
The implementation and all decoding decisions are kin sources. Native hosts
have no new code. Go Authors' BSD VP8/VP8L algorithms and fixed tables supply
cross-checks; libwebp 1.6.0 is the independent pixel oracle. Notices and vector
provenance are in `test/webp/README.md`.

## Decoder

`webpbits` provides a bounded LSB reader and complete canonical prefix trees.
`webplossless` reads simple/complex trees, repeated lengths, entropy groups,
color caches and overlapping LZ77 copies, including the two-dimensional distance
map. Predictor, color, subtract-green and color-indexing transforms are inverted
in reverse order. Palette packing restarts at each row; unused entries are
transparent. Border predictors, all fourteen modes, signed color multipliers,
per-channel modulo arithmetic and the select predictor's tie are explicit.
Cache multiplication/reduction uses wide arithmetic, including the divisor
2^31 that cannot be represented as positive I32.

`webpvp8` implements key-frame headers, segmentation, independent Boolean
partitions, token probability updates, quantization, Y16/Y4/chroma prediction,
coefficient contexts, inverse DCT/WHT and simple/normal loop filtering.
The scratch layout is documented at the source. YUV conversion uses libwebp's
six-fractional-bit BT.601 arithmetic, including separate truncated products.
Chroma reconstruction selects the nearest 4:2:0 sample, matching the explicit
`dwebp -nofancy` reference mode **exactly**. Default fancy chroma interpolation
is a different reconstruction policy; no equivalence to that mode is claimed.

`webp` checks RIFF framing and padded chunk bounds, reads simple and extended
VP8X dimensions, and decodes ALPH's raw or VP8L-compressed green plane followed
by none/horizontal/vertical/gradient filtering. Informative preprocessing and
reserved fields are ignored as specified. ICCP/EXIF/XMP and unknown metadata
chunks do not alter raw pixel samples; no additional color-profile transform
is introduced by this decoder.

An animated image exposes its **first frame only**. The canvas starts transparent,
matching libwebp's animation decoder; ANMF offsets are doubled and the first
rectangle is copied at that offset. The ANIM background hint and animation flag
are retained in decoder metadata. Subsequent frames, duration, loop count and
disposal do not affect print output. This is a still-image policy, not an
animation player.

Every public decode clears pixels before starting and leaves no partial pixel
output on refusal. Faults distinguish invalid/unsupported data, truncation and
resource limits. Canvas/output and nested images are capped at 4,194,304 pixels;
VP8 additionally bounds its padded workspace to 16,384 macroblocks. Lossless
entropy groups are capped at 4096 and prefix storage at 4,194,304 cells. Metadata
walking is linear in framed input. These admission limits are deliberate and
are smaller than the format's theoretical maximum dimensions. Cells hold
individual samples, so storage is four bytes per sample. No native decoder,
external executable or platform color conversion is called at runtime.

## Shared image pipeline and the discovered background error

Resource sniffing provides natural dimensions and admits `image/webp` source/
image-set candidates. Successful decoding produces straight RGB plus an alpha
plane. The existing kin deflater and decoded-image row emit `/FlateDecode`
image XObjects; nonopaque alpha gets a separate eight-bit `/SMask`. Opaque
images have no mask. Existing object fitting, background lattices and Figure
alternatives consume the same rows. No new host resource policy or painter is
added.

Today’s engine rows first reproduced all nine missing WebP intrinsic/XObject/
mask assertions. Seventeen by eleven is read from the encoded headers. In a
100px square, contain gives floor(6400*11/17)=4141 LU high and a bottom-aligned
offset 6400-4141=2259 LU. The extended animation canvas is 23 by 19 pixels.
Tagged output keeps the authored `/Alt`.

The new acceptance sheets exposed a shared raster-background bug. A PDF tiling
pattern's `/Matrix` maps to default page coordinates (ISO 32000-1 §8.7.3.1), while
the page-area stream shifts its ordinary operations by the left margin.
`pd-tile` omitted that offset. A 100px box with a 68px tile at right and a 32px page
margin needs (100-68+32)*.75=48pt; pre-fix engine rows produced 24pt for **both
WebP and PNG**. The existing `left` parameter now reaches pattern collection.
Vertical positioning already uses the page height less the top margin. A new
law pins both the shifted and zero-margin cases. This is the one intentional
behavior change for pre-existing raster backgrounds with a nonzero page margin.

## Independent verification

The 69-image corpus covers odd sizes, transparent RGB, palettes, transforms,
cache/backreferences, photographs, low/high quality, simple/normal/no filter,
eight ALPH filter/compression combinations, and four full/offset animation
canvases. Every straight RGBA sample, including invisible RGB, is compared with
libwebp. The corpus contains 1,691,533 pixels. All encoded vectors and independent
animation canvases regenerate byte-identically from their pinned tools/source.
Reserved fields, padded unknown chunks, truncation, output atomicity and canvas
budgets have separate controls. There is no tolerance in the pixel gate.

The complete atlas passes qpdf and produces four byte-identical PDFs. Its 56
unique RGB/mask planes match the independent reference bytes exactly. Three new
Chrome 156 acceptance sheets cover lossless fitting, lossy alpha/backgrounds,
and animated first-frame positioning. The prior40 Chrome records, manifest
entries, thresholds and manual references stay unchanged.

Chrome's animation PDF keeps the exact alpha plane but changes 578 straight RGB
samples after premultiplication. At very low alpha the unassociated RGB error
reaches 239; opaque RGB is exact. Nome's embedded RGB and mask remain exact to
libwebp. All 71 word origins agree within 0.138pt x / 0.414pt y. This sheet therefore
uses a narrowly bounded 0.18 ink allowance with the default 0.012 MAE and exact
page/text checks. The actual pre-fix background error scores 0.2529 and still
fails that bound. The final decoder planes require no exception.
`chrome-alpha.json` and `acceptance-control.json` retain the evidence.

## Final gates, mutation and measurements

Final records are under `docs/research/data/d1162/`. Four compiling mutations
remove subtract-green, change an inverse-DCT constant, corrupt the ALPH gradient
predictor, and omit the pattern's page offset. Each compiled and made its foreground
gate assertion RED. Sources were restored in `finally`, regenerated, and full
unit/engine gates passed again on the exact committed tree. No mutant, lock,
build directory or temporary PDF is committed.

The final sequential suite has 32 required/affected gates green; separate
acceptance verification, the WebP PDF proof and the timed codec gate bring the
precommit total to 35 successful foreground executions. Engine is 1806/1806;
unit is 1124 laws in each of Go/Rust/C#. Acceptance self-check and stored Chrome
verification are 43/43, retaining all 40 previous passes. Post-commit drift runs
before pushing.

Eleven rotated decode rounds after a warmup measure the public Go decoder
(including scratch allocation and byte copying, excluding file I/O):

| input | wall min / median (ms) | CPU min / median (ms) |
| --- | ---: | ---: |
| lossless-ref-yellow_rose.lossless.webp | 14.841 / 15.113 | 15.945 / 16.225 |
| lossless.webp | 0.046 / 0.053 | 0.046 / 0.052 |
| lossy-opaque-q80.webp | 0.386 / 0.403 | 0.386 / 0.403 |
| lossy-ref-blue-purple-pink-large.normal-filter.lossy.webp | 21.698 / 22.244 | 23.451 / 23.912 |

Eleven alternating before/after API pairs each render 100 distinct small
invoices/letters per host. All 100 PDFs also agree with the frozen driver in
four hosts. Whole child-process user+system CPU seconds per batch:

| host | before min / median | after min / median |
| --- | ---: | ---: |
| go | 1.101331 / 1.126297 | 1.104164 / 1.149571 |
| rust | 0.569939 / 0.579359 | 0.572935 / 0.582100 |

Go median changes +2.1%, Rust +0.5%; observed ranges overlap. Raw wall/CPU
samples and load observations are retained, rather than a throughput ratio.
Both frozen Go and Rust trees have all 396 generated modules verified against
pre-change HEAD, and the Rust host/driver sources also match that commit.


The complete frozen-driver audit checks 733 inputs (426 pre-existing tracked
HTML files, 200 generated small documents, 100 SVG invoice variants and seven
books from 3 to 192 chapters) in all four hosts: **2932 comparisons, zero changed
PDFs and zero host differences**. Resolver roots, source hashes and per-host
integer-stream hashes are recorded for every input. The background-coordinate
fix therefore changes none of this pre-existing corpus; its intended change
is pinned by the new WebP/PNG engine rows and the new acceptance sheets.

`bb bench-doc 12 3` and `bench/path10x/smalldocs.sh 30` both complete. The latter
also retains its raw interleaved Chrome measurements; tiny per-process Rust
CPU samples hit timer quantization and support no ratio claim. Disk stayed
above 10GiB throughout, with about 169GiB available before cleanup.
