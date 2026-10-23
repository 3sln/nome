# Multiple leaders and float bands (D1165)

Checked on 2026-10-23 against committed D1164. All nine new production rows
were assertion RED before the change; all seven existing leader assertions
passed. Original output is in data/d1165/before-engine.txt. Two leaders each
spent almost the entire gap, pushing a label onto another line; beside a
100px float even a single leader used the whole 300px paragraph width.

[CSS Content3 §2.5.2–2.5.3](https://www.w3.org/TR/css-content-3/#leaders)
requires whole pattern copies, end anchoring where possible, one line per
leader and no line consisting only of a leader. Its current published
procedure describes a single leader. D1165 makes the requested multiple-leader
policy explicit: share each fitted line's available gap equally, freezing any
whole-pattern minimum larger than that share, then share the remaining room
again. Assign indivisible LayoutUnits to eligible leaders from the logical
start. Zero-width patterns take no room; insufficient combined minima refuse
the allocation and use the existing before-content fallback when it can fit
on the following line.

The caller extracts the same float rows used by final line fitting before
expansion. Minimum patterns are fitted against those bands. Multiple leaders
on different fitted lines form separate groups; hard newlines separate entries.
First-line indentation applies only to the first source line. A later line
can regain the full paragraph width below a float. The original single-leader
after-content fallback is retained. Every share repeats complete shaped
patterns and puts its indivisible pattern slack before the first copy.
Clusters, owners, bidi levels and attachments follow the existing copy path.
Synthetic advances invalidate the original glyph-fraction vector before final
fitting. No host logic or public host binding changes.

## Independent arithmetic

The engine rows use 32px Liberation Sans Bold: `a=1139`, `b=1251`,
space/dot `=569`, underscore `=1139` LayoutUnits. The 300px line is 19200 LU.

| Case | Leader room | Shares | Nonleader x positions (LU) |
| --- | --- | --- | --- |
| `a / b / a`, two leaders | 19200−3529=15671 | 7836, 7835 | 0, 8975, 18061 |
| `a / b / a / b`, three | 19200−4780=14420 | 4807, 4807, 4806 | 0, 5946, 12004, 17949 |
| 100px left float | 12800−3529=9271 | 4636, 4635 | 6400, 12175, 18061 |
| 100px right float | 9271 | 4636, 4635 | 0, 5775, 11661 |
| Left float plus 10% indent | 10880−3529=7351 | 3676, 3675 | 8320, 13135, 18061 |

After the 40px float ends, the next line returns to 0/8975/18061, without
repeating the first-line indent. Mixed dot/underscore patterns receive the
same 7836/7835 shares: thirteen dots plus 439 LU slack; six underscores plus
1001 LU slack. A pattern pair of widths 1000/100 in 1150 LU instead freezes
the first whole copy and gives the second 150 LU.

Five new native unit laws cover unequal patterns, frozen whole-copy minima,
three-way remainder conservation, zero/insufficient room and 1728 independent
small-integer conservation/minimum/fairness cases. Production rows also reject
leader-only lines and preserve the earlier single-leader examples.

## Chrome reference

`leaders-dispatch.html` is an actual multi-entry dispatch index with two
leaders per line, three leaders on its final line, and both left/right floats.
The same paragraph has two 320px bands followed by a 400px line after the
left float ends; the right float narrows only its first line. Chrome156 does
not implement `leader()`: its original compact reference and unsupported
rendering scores remain recorded. An independent manual source uses authored
float-free line rectangles and CSS flex `space-between`, with absolute rails
at the independently derived 80px exclusions. It is printed by Chrome156 with
the identical bundled font, text, page size and line heights. No Nome leader
geometry is used to build that reference.

The native self gate also compares production against Nome's independent flex
source. Stored verification compares production against the Chrome flex
reference, including two fixed 288dpi RGB regions. Both original and manual
sources are hashed. All 47 earlier primary references and all six earlier
manual reference records are preserved, as are their thresholds/contracts.
Capture provenance is in data/d1165/reference.json. The first fixture draft
also exposed pre-existing parent-clear and implicit flex-child blockification
gaps. The final source omits redundant `clear:both` from already separated
float containers, and the manual flex source spells out block children.
Chrome's complete primary and manual pixels/words are byte-identical before
and after these equivalent authored adjustments; that independent control is
in data/d1165/fixture-adjustment.json. The final reference pixels are retained unchanged. Only this new document has
a measured raster allowance: whole-page ink <=0.25 (observed0.223673), retaining
default MAE0.012, exact words and page count. Its two fixed RGB regions require
MAE<=0.017 / ink<=0.25 (observed0.015032 /0.227491). Matched word origins differ
by at most0.134772pt x /0.413446pt y; no alignment/registration or text edits
are permitted. The font-baseline residual matches the earlier corpus's known
0.41pt vertical quantization. Region descriptors change only these bounds;
compressed Chrome pixels are unchanged. All earlier limits remain unchanged.
The frozen old leader implementation must still fail the independent oracle.

An added `driverboxtree` check found one stale pre-D1160 fixture: it still
expected a gradient in `content` to be skipped. Frozen D1164 and current
Go/Rust driver streams are byte-identical for the exact input.
[Images3 gradients](https://www.w3.org/TR/css-images-3/#gradients) treats
the gradient as an image, and D1160's existing engine rows already verify
before/after and element-content gradient images. The fixture's supplied
module facts and expected tree now both contain gradient image / text / URL
image; no production behavior or old engine expectation changes. The frozen
control and stream hashes are in data/d1165/boxtree-control.json.

## Final validation

Engine **1854 → 1863/1863**: nine new rows, every one assertion RED before
fixing, with zero historical engine expectation changes. Unit **1145 → 1150**
laws in each of Go, Rust and C#; the five new laws include the 1728-case
conservation/minimum/fairness sweep. Four exclusive-lock source mutations
compiled and failed their intended assertions: room spent twice, missing
float-band handoff, missing whole-copy minimum freeze, and omitted end slack.
One initial minimum mutant left a variable unused and failed compilation;
it is recorded and not counted. Its corrected form compiled and asserted RED.
All production sources were restored in finally, emitted, and full unit and
engine rerun on the exact kin tree.

All **59 required/affected gates** are green sequentially, each exit zero and
no FAIL in its final output. The gate history retains the stale-gradient
fixture and initial acceptance-oracle diagnostics and their resolved reruns.
Acceptance-check and stored Chrome verification each pass **48/48**. All 47
prior primary references, six manual records, thresholds, contracts and
measured result records are unchanged. The new document has exact words and
page count; its bounded font-raster residual is documented above. Frozen D1164
still fails its independent Chrome oracle: MAE0.0125541 / ink0.614198 and
text difference0.185185, plus both RGB regions. The fixed implementation passes
with no text edits or coordinate registration.

All **742 prior inputs / 2968 four-host comparisons** are byte-identical to
the frozen D1164 driver: every tracked HTML, 200 small documents, 100 SVG
invoices and seven books from 3 to 192 chapters. Zero changed PDFs and zero
host differences. The new production/manual pair is separately deterministic
and production agrees in all four hosts through acceptance-check. Native host
sources are unchanged.

Eleven alternating 100-document native API pairs follow one warm-up, with
child user+system CPU, wall time and load recorded. Every batch retains
107 pages / 2,210,652 PDF bytes. CPU seconds, min / median:

| Host | Frozen D1164 | D1165 |
| --- | --- | --- |
| go | 1.174232 / 1.207318 | 1.170624 / 1.197532 |
| rust | 0.584987 / 0.612919 | 0.585543 / 0.609572 |

Ranges overlap: no reproduced cost increase and no speedup claim. Reproduce
with frozen driver trees, `bench/path10x/native.sh`, and `compare.py` using the
commands/repetitions in data/d1165/smalldocs.json. Standard `bench/path10x/smalldocs.sh 100` (including Chrome156) and
`bb bench-doc 48 3` both complete; best book total2088.6ms,18922elements and
2,901,953 PDF bytes. Entrypoint outputs are recorded with the samples.
Post-commit generated-code drift is checked before pushing.

