# WOFF2 web fonts (D1161)

The [W3C WOFF 2.0 Recommendation](https://www.w3.org/TR/WOFF2/) and
[RFC 7932](https://www.rfc-editor.org/rfc/rfc7932) are vendored with the fixtures.
All decoding and reconstruction is kin code. No native host changed.

## Boundary and resolver

The ROADMAP blocker was an unimplemented Brotli host port, not a missing I/O
primitive. SPEC §5.6 already gives kin byte buffers and scratch arenas. D1161
removes the old §5.2 Compression port plan and implements RFC 7932 in kin.

`rf-fonts` now admits `format("woff2")`; unknown hints still prune before I/O.
`rp-font` sniffs WOFF2 even without a hint. Invalid bytes fall through the same
ordered source list as other font formats. `w2-primary` returns an sfnt program
for the existing face table: matching, shaping, subsetting, ToUnicode and tagged/
profile emission all consume that program without host changes. `w2-unwrap`
returns a full TTC for collection inputs; the existing one-face-per-source
resolver selects the first collection member. Other member selection through
URL fragments is not implemented by the face interface.

## Decoder and bounds

The Brotli decoder implements simple/complex canonical prefix codes, repeated
code lengths, all three block categories, context-map zero runs and MTF, the
four literal context modes, explicit/direct/short distances, overlapping copies,
metadata/uncompressed meta-blocks, and all 121 dictionary transforms. RFC window
sizes 10–24 are accepted. Non-RFC large-window extensions are refused.

`br-decode` clears output before starting and after every refusal. Both input
and output are capped at 64 MiB; the caller supplies the output budget. WOFF2
uses the checked sum of directory encoded lengths as that budget and requires
exact consumption/production. Decompressed data, reconstructed output and scratch
arenas are bounded independently. Canonical trees have at most 256 contexts per
category and at most 704 symbols per tree; context maps have at most 16384 cells.
The output doubles as the bounded history buffer, so no window-sized allocation
is driven by WBITS. Empty-output command runs have a finite work budget.

WOFF2 separately limits final output to 64 MiB, directories to 4095 entries,
collections to 4096 members and one million directory-reference cells, and
simple glyphs to 65536 points. Glyph scratch is reused. Tables and offsets are
range checked before reads; no malformed header directly reserves its declared
size. Cells hold reconstructed bytes (four bytes of storage per byte), so the
memory ceiling is larger than the encoded-font ceiling. No streaming API or
constant-memory output sink is claimed.

Static data is generated from pinned Google Brotli commit
`2e2bcf17ae7115d84ef6588d9a3651cc987d73e7`. MIT license is included. Four dictionary
modules keep Java initializer indices below 32768, avoiding its constant-pool
limit without changing the code generator or native hosts.

## Container rules and conformance

The container decodes UIntBase128 and 255UInt16, sorts output sfnt directories,
reconstructs checksums/search fields, and handles null transforms and CFF.
Transformed glyf reconstructs contour endpoints, triplet coordinates and their
signs, compressed flags, instructions, component records, optional overlap
bitmaps, explicit/derived bounds and loca. hmtx supports flags 1/2/3 and derives
omitted sidebearings from glyph xMin with either raw or transformed glyf. TTC
v1/v2 directories preserve member order; v2 DSIG fields are zero. Pair indices
are checked; output tables may be duplicated rather than shared.

WOFF2 differs from WOFF1: its reserved header and totalSfntSize are advisory to
decoders. W3C §3.2 forbids rejecting a font merely because the reserved value
is nonzero or the reconstructed size differs. Tests set every byte of those
fields to 255 and require identical output. Actual decoded/output lengths are
bounded independently. Metadata/private blocks are range checked and their
contents cannot change the font program.

`bb woff2` compares source hashes and independently parses both source and
reconstructed sfnts. Non-transformed tables are byte-identical, including null
glyf/loca. `head` permits the encoder's flags bit 11 and reconstructed checksum
adjustment; DSIG is removed by encoders. Transformed glyph comparison includes
points, contours, on/off-curve and overlap flags, instructions, composites and
bounds. Whole-font checksums are verified. Fixtures cover Latin, Arabic,
vertical metrics, STIX Math, CFF, null transforms, all three hmtx flags, optional
blocks and two-member TTC v1/v2. Source hashes, derivation recipes and fixture
hashes are committed. Regeneration uses Google woff2 1.0.2, fontTools 4.67.0 and
Brotli; no fixture generation runs during a gate.

`bb brotli` checks all 45 official compressed streams (including the alternate
empty/x encodings), RFC dictionary/context/transform CRC values, 5082 dictionary
transform cases against Google C, output caps, truncations, trailing data and
malformed input. The RFC supplies checksum vectors and encoding rules rather
than a standalone compressed-vector corpus. The official MIT corpus is vendored
at the same pinned upstream commit, with SHA-256s and license. Seven new kin
laws cover decoder atomicity and dictionary examples, variable integers and
triplet range/sign boundaries.

## Independent acceptance

`letter-woff2.html` uses the same bundled Liberation font as the existing business
letter, encoded with Google woff2. Its independent Chrome156 record is appended;
the preceding 39 records and thresholds are preserved. TTF and WOFF2 controls
have identical page counts, words and page rasters in both engines. The new
letter therefore inherits the existing business letter's 0.32 ink allowance;
its measured ink difference is 0.2980, MAE 0.00959, with exact text.
The font pin is the exact
WOFF2 fixture. Engine rows additionally check hint/sniff/fallback behavior, TTC
selection, FontFile2 subsetting, ToUnicode and combined PDF/A-2a + PDF/UA output.

## Validation and measurements

Final gate, mutation, acceptance and performance records are in
`docs/research/data/d1161/`. Mutants alter distance history, vertical signs,
omitted hmtx sidebearings and resolver eligibility; each compiled and made an
assertion RED, then was restored before regeneration and exact-tree gates.

The 11-round decode measurements (Go, milliseconds; public decoder plus byte copying):
| font | wall min / median | CPU min / median |
| --- | ---: | ---: |
| SubsetLatin.woff2 | 1.429 / 1.562 | 1.429 / 1.696 |
| LiberationSansBold.woff2 | 17.166 / 17.373 | 17.921 / 18.105 |
| STIXTwoMath-Regular.woff2 | 66.310 / 67.073 | 69.219 / 69.925 |

Eleven alternating before/after API batches render 100 distinct invoices/letters
each. All 100 integer PDF streams match the frozen D1160 Go driver in Go,
Rust, Java and C#. Whole-process user+system CPU seconds per batch:

| host | before min / median | after min / median |
| --- | ---: | ---: |
| go | 1.103862 / 1.159648 | 1.089349 / 1.131633 |
| rust | 0.571271 / 0.583624 | 0.572553 / 0.591328 |

The small differences support no material throughput change. Wall, CPU, load
and individual samples are retained. `bb bench-doc 12 3` completes at 525.8 ms
best total for the 12-chapter book. `bench/path10x/smalldocs.sh 30` completes
through both native API batches and interleaved Chrome full jobs. Its short
per-process Rust CPU samples hit timer quantization and support no ratio claim.

Final required/module gates: 27 green before commit, including acceptance-check
40/40 and acceptance --verify 40/40; unit 1115 per Go/Rust/C#, engine 1788/1788,
Brotli 5600/5600 and WOFF2 14783/14783. Post-commit drift runs before push.
An inherited C/C.UTF-8 locale made Java stdout ASCII in identity; the installed
en_US.UTF-8 locale passes without a host change. The preliminary overlapping
acceptance/driver probes were both rerun sequentially; final verification gates
ran one at a time in the foreground.
