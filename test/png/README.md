# The pixel buffer as a file

PNG (Third Edition), vendored at `png-3.html`. `bb png` — 17 CRCs, 65
filtered scanlines, **328 of 328**, forty mutations and none surviving.

`nome.surface` holds an image that nothing outside the process can see. This
is the layer that writes it down, and it is what P5.2 exists for: WPT's
comparison model is rendered output, and what the Chromium parity harness
compares is a PNG.

## Almost none of it is a decision

Eight signature bytes; chunks of a length, a type, a body and a CRC; the
pixels as filtered scanlines through one zlib stream. Every one of those
numbers is fixed by the document, which changes what a gate for it looks
like — there is nothing here to pin a corpus against, because the format
*is* the corpus.

What §12 does leave an encoder, and what `nome.png` fixes:

* **Colour type 6 at eight bits**, always — never indexed or greyscale,
  however few colours a page happens to use. A PNG whose colour type
  depended on its content would be a comparison that changed shape with the
  page.
* **One IDAT.** §12.8 says `the encoder may divide the compressed datastream
  into IDAT chunks however it wishes`, which is exactly the freedom SPEC §7
  cannot have.
* **§12.7's heuristic per scanline** — `compute the output scanline using
  all five filters, and select the filter that gives the smallest sum of
  absolute values of outputs` — with **a tie going to the lower-numbered
  type**, which the specification does not say because it is offering advice
  rather than a rule.
* And the pixels are **un-premultiplied** on the way out: §6.2, `the color
  values in a pixel are not premultiplied by the alpha value assigned to the
  pixel`. `nome.surface` holds them the other way because compositing wants
  them that way.

## Four chunks that change no pixel

§6.1: `RGB samples represent calibrated color information if the color space
is indicated (by gAMA and cHRM, sRGB, iCCP, or cICP); or uncalibrated
device-dependent color if not`. A file without them is a file whose colours
are whatever the display makes of them — which is not something a print
engine may leave open, so `nome.png` writes them.

**The surface is sRGB and nothing here decides that.** `nome.surface` holds
eight bits a channel with sRGB's transfer curve because that is what a CSS
colour is; this layer writes down what is already true. The one thing chosen
is §11.3.2.5's rendering intent, and it is chosen from Table 16's own
descriptions: **relative colorimetric**, *for images requiring color
appearance matching … such as logos*, because a document's colours are
specified values and not a photograph's appearance. Perceptual is the answer
for a scanned page and for neither of these.

**The other two carry no decision at all.** §11.3.2.5 recommends that an
encoder writing `sRGB` also write `gAMA` (and optionally `cHRM`) *for
compatibility with decoders that do not use the sRGB chunk*, and then says
**only the following values shall be used** — so 45455, and the eight
chromaticities, are the specification's numbers and not a calibration.

**And `pHYs` is where the medium's resolution is written down.** SPEC §2.2
gives the medium `page geometry, resolution, colour space and the available
font set`; §11.3.4.3 counts in metres and every caller counts in inches, so
`pn-ppm` does the conversion once — 10000/254, **rounded to nearest with
half going up**, which is 3780 at 96 dpi and not the 3779 a truncation
gives. A resolution a hundredth of a percent small is a page that prints a
hundredth of a percent large, and 3780 is what every other encoder writes.
It is computed in 64 bits because 5000 × dpi leaves 32 at 429497 dpi — not a
resolution, but not a bound a file format should acquire by accident either.

**A caller with no medium passes nought and the chunk is left out**, which
is not the same as writing §11.3.4.3's unit specifier of 0: that is a claim
about the *aspect ratio*, and §13.6 says a decoder may act on it. The gate
asserts that file is the other one with the chunk cut out, byte for byte —
which says the resolution reaches nothing else, not the IHDR, not the
filtering, not the compressed stream. The mutation that writes `pHYs`
unconditionally is red on that one case alone.

**The order is fixed here because §5.6 does not fix it.** All four are
*before IDAT* and nothing orders them against each other, which is a freedom
SPEC §7 cannot have: two targets that chose differently would write two
files for one page. So the gate asserts the *sequence* — `IHDR, sRGB, gAMA,
cHRM, pHYs, IDAT, IEND` — and swapping two of them is red at twenty-five.

**And ImageMagick is asked what it read**, because Go's `image/png` ignores
every one of these chunks: `png:sRGB: intent=1`, `gamma=0.45455`, the four
primaries to two decimal places, and the resolution **in another unit** —
37.8 per centimetre, which a reader that divided by something else would not
land on. That is the difference between *nome wrote the bytes it meant to*
and *a decoder gets the picture nome meant*. It is a skip and not a failure
where magick is not installed, because the byte assertions do not depend on
it.

## Other people's programs

There is no corpus of expected files, for the same reason `nome.deflate` has
none: the compressed part is nome's own bytes and a file of them would be
nome agreeing with itself (D367). What there is instead:

* **Go's `image/png` decodes the file** and hands back pixels. That is the
  whole claim in one line — a decoder that has never heard of nome gets the
  image back.
* **Python's `zlib.crc32` wrote `crcs.txt`** and **Go's `hash/crc32`**
  answers the same question again while the gate runs. `nome.png` walks the
  eight steps Annex D's table-builder walks; neither of those does.
* **Go's `compress/zlib` inflates the IDAT**, and a second filter reader in
  the harness rebuilds the scanlines with §9.2's *reconstruction* functions
  — which run the other way from the filter functions and cannot be got
  right by copying them.
* And the container is checked **exactly where the specification is
  exact**: the eight signature bytes, the thirteen bytes of an IHDR, and the
  twelve bytes of an IEND — whose CRC, `ae426082`, is the one number every
  PNG in the world ends with.

`filters.txt` is the exception and it is honest about it: Table 11, Figure 20
and §12.7 written out again in Python. A transcription, and therefore weaker.
What it pins is the **choice**, which is a decision nome makes rather than a
fact it reads. Whether the bytes are right is settled elsewhere and harder.

## A valid file is not a correct one

Two mutations survived the first pass, and they are the same lesson from
opposite ends.

**Paeth's ties.** Turning `pa <= pb and pa <= pc` into `pa < pb and pa < pc`
changes the answer in exactly one shape: `a = c - 2d`, `b = c + d`. There
`pa` and `pc` are equal and `pb` is twice either, so the strict version falls
all the way past `b` to `c`. Every other tie either returns the same value by
another name or has a third distance of zero that decides it anyway. Twenty
Paeth rows did not contain that shape; six were added that are nothing else.

**A forgotten previous scanline.** Dropping the row-to-row copy leaves the
encoder filtering every row against zeroes — and it still writes a **valid
file**, because with a blank predecessor the heuristic picks None or Sub, and
neither of those looks at the previous row. The file decodes; it is just
bigger. Nothing that reads pixels can see this. What sees it is asking a
different question: **the filter type in the file must be the type §12.7's
heuristic gives for that row against its true predecessor.** That is a claim
about the decision and not about the pixels, and it is the only kind of claim
that can catch an encoder whose output is correct and wrong at once.

(D385, D660.)
