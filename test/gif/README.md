# Reading a GIF

The Graphics Interchange Format, Version 89a, vendored at `gif89a.txt`.
`kin/gif.kin`, `bb gif` — 15 pictures, 36,288 pixels, **222 of 222**, eight
mutations and none surviving.

SPEC §2.3 decodes and re-encodes everything that is not a JPEG, and this is
the first of those decoders. A GIF is **an indexed picture and an LZW
stream**, and the two fail in different places: one is a walk over blocks
whose lengths are written down, and the other is a compressor whose code
width changes underneath the reader.

## It is indexed, which is why it fits

What comes out is one byte per pixel — an index — and `nome.pdfimage`
already writes §8.6.6.3's `[/Indexed base hival lookup]` for a palette PNG
(D659). So the picture goes into a PDF through a path that exists, and the
transparent index becomes an `/SMask` the same way a `tRNS` chunk does.

**Indices and not colours**, for the reason `nome.pngread` answers scanlines:
a PDF image wants the indices and the table, a rasteriser wants colours, and
a reader that picked one would be answering half the callers.

## The numbers are little-endian

Every other file this project reads is big-endian — PNG, JPEG, TrueType,
PDF's cross-reference table — and a GIF's `Logical Screen Width` is
`Unsigned` with the low byte first. It is the one thing in the format that
catches a reader used to the others.

And **three numbers sound the same**: the logical screen is the canvas, the
image descriptor's width and height are the picture's, and the LZW minimum
code size is one less than the width of the first code — §22's *starting at
&lt;code size&gt;+1 bits per code*.

## A table of three colours holds four

§18 packs a colour table's size as three bits meaning `2^(n+1)`, so the sizes
are the powers of two from 2 to 256 and nothing between. A picture reduced to
three colours is stored in a table of four, and the fourth entry is padding:
nothing indexes it, and a reader that trimmed the table would be wrong about
where the next block starts. `colours3.gif` is that picture.

## What the corpus is for

ImageMagick writes the ordinary shapes; the LZW edge cases are written by an
encoder in `kin/scripts/gifcorpus.py`, because those are what a decoder
actually gets wrong.

| file | what it is there for |
|---|---|
| `colours2/3/4/16/200` | every table size, and one that is padded |
| `interlaced` | §20's flag: **four passes, not seven** — a GIF interlaces by row only |
| `transparent` | §23's index, which is a rule and not a channel |
| `old` | GIF87a, which has no extension blocks at all |
| `widening` | a stream whose code width climbs from 4 bits to 8 |
| `full` | 16,900 pixels: the table reaches **4096 entries** and 1,130 codes are sent after it stopped growing |
| `cleared` | the same pixels, with a **Clear** at 4096 instead |
| `kwkwk` | a code that refers to the entry being defined |
| `one` | one pixel, where the table never grows |
| `notrailer` | §27's trailer, missing |
| `farindex` | a transparent index past the end of the table |

## Two oracles, and they disagree about one file

Go's `image/gif` hands back a **paletted** image, which is the same shape
`nome.gif` answers — so the comparison is index for index across 19,388
pixels rather than through a rendering. That is the strongest form it can
take: two decoders agreeing about every byte an LZW stream produced.
ImageMagick is asked the same question again through the colour table, which
is the only form the two programs can be compared in.

**And §27 requires a trailer, which `notrailer.gif` has not got.** Go calls
it `unexpected EOF`; ImageMagick decodes it. nome follows ImageMagick: the
picture arrived, and a page that refused it would lose what came through —
the same reading `nome.pngread` gives a palette index past `PLTE`. So the
divergence is a **decision**, and the gate asserts that Go refuses exactly
one file, so that a Go which started accepting it would report the corpus
case had stopped being one.

## The deferred clear is on the specification's own cover sheet

The document's first page is about this and nothing else:

> There has been confusion about where clear codes can be found in the data
> stream. As the specification says, they may appear at anytime. There is
> not a requirement to send a clear code when the string table is full. …
> when the decoder's table is full, it must not change the table until a
> clear code is received. The Code Size is that of the maximum Code Size.

So an encoder has **two choices at 4096** and a decoder has none: it has to
survive both. `full.gif` and `cleared.gif` hold the same 16,900 pixels and
differ only in which choice was taken — one keeps sending twelve-bit codes
against a frozen table, the other sends a Clear and starts again at four
bits. The mutation that resets the table without resetting the width was
**green until `cleared.gif` existed**, which is the corpus lesson again: a
green mutation is a fact about the inputs.

A fully transparent pixel is compared on its **alpha alone**: what a GIF
holds under the transparency is not defined by anything, so the colour there
is not a claim either program is making.

(D664.)

## The production caller (B6)

Until D1309 a GIF in a document painted nothing: `rp-image` did not recognise
it and `ic-image-row` had no row for it. Now a GIF's natural size is its
**logical screen** (§18, what browsers report), and what prints is its
**first frame on that canvas** (`gf-first-frame`): the first image descriptor's
pixels at its left/top, and every pixel no image covers left transparent, as
every browser leaves it. The page gets one palette index a pixel, deflated,
under `[/Indexed /DeviceRGB hival lookup]` (`gf-palette`: as many entries as
the table has *and* as the largest index used asks for, black past the
table), and an 8-bit `/SMask` only when some pixel is the transparent index
or uncovered canvas. Later frames, delays and disposal are not played. The
engine rows `gif: ...` build their pictures with Go's `image/gif` and read the
printed page back through `pdftoppm`.
