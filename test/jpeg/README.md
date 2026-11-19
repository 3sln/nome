# A JPEG, and the PDF it goes into whole

ITU-T T.81 for the file, ISO 32000-1 §8.9.5 for the XObject.
`kin/jpeg.kin` + `bb jpeg` — 10 images, **166 of 166**, twenty-nine
mutations and none surviving. `kin/pdfimage.kin` + `bb pdfimage` — nine of
them rendered, **137 of 137**, fifteen mutations and none surviving.

SPEC §2.3: *JPEG and JPEG 2000 pass through as `DCTDecode` / `JPXDecode`
**without re-encoding**; everything else is decoded and re-encoded.* Passing
a JPEG through means never decoding it, so the whole of what nome needs from
one is four numbers and a yes or no: how wide, how tall, how many
components, how many bits a component, and whether a PDF reader can take it
as it stands.

## The frame header is not at a fixed place

A JPEG is a sequence of marker segments, and the four numbers are in the last
one before the scan. A JFIF file puts an APP0 in front of it, an Adobe one an
APP14, a camera's an APP1 holding tens of kilobytes of EXIF. All three are
ordinary segments, which is why there is a walk at all rather than a read at
offset 20 — and why the corpus has a file with two kilobytes of nothing in
front of the frame.

Three things the walk has to get right and one it does not:

* **A length counts itself.** Two is the smallest number that says anything;
  one says the segment ends inside its own length, and a walk that believed
  it would resume in the middle of a segment.
* **Three markers in the `SOF` range are not frames.** `C4` is a Huffman
  table, `C8` is reserved, `CC` is an arithmetic conditioning table — and in
  every file here the Huffman table is the segment *immediately after* the
  frame, so a reader that took the range whole reads a table's first bytes as
  a picture's size.
* **The walk stops at the scan.** After `SOS` comes entropy-coded data in
  which `FF` is followed by `00` to say it is data, and restart markers
  appear inline. Nothing after `SOS` is a segment.
* And *restart markers are parameterless* is a fact this reader never uses,
  because they live inside the scan. It is written in a sentence rather than
  in a branch nothing can reach.

## What cannot pass through

`DCTDecode` is Huffman-coded baseline JPEG, and in practice every reader also
takes a progressive frame. So: `SOF0`, `SOF1`, `SOF2`, eight bits, one, three
or four components. Arithmetic coding, lossless and differential frames, and
twelve-bit samples are refused by name — each of them reached by **damaging a
file that works**, because a refusal you cannot reach is not a check (D370).

## The ugliest fact in the format

A four-component JPEG written by Adobe holds **complemented** samples, and
the only thing that says so is the presence of the APP14 marker: there is no
flag for it. A PDF that embedded such a file without
`/Decode [1 0 1 0 1 0 1 0]` comes out as a photographic negative — which is
the kind of wrong that no test which only reads back what it wrote can see.

So the gate renders. Ghostscript draws the page nome wrote; ImageMagick
decodes the original JPEG; the two are compared pixel for pixel, and for a
real pass-through the answer is **exactly zero difference**, because both
programs are running the same decoder over the same bytes. All nine
supported images match exactly. The same CMYK file written *without* the
`Decode` array comes back at RMSE 0.82 — the negative — which is what says
the array is doing something rather than being decoration.

## Six mutations survived the first pass, and five were the same shape

The corpus had no file that reached the code: no TEM marker, no APP14 that
was not Adobe's, no four-component file *without* an APP14, no segment
claiming an impossible length. Each is now built by editing a file that
works, which is the only way those branches exist for anything but the
compiler.

The sixth was a check that could not change an answer — a segment's length
being validated in two places, where the second one already caught it. What
replaced it is a test of what `jg-next` *promises*: an offset where a marker
really is, or −1. A contract, rather than a second guard.

(D389.)


---

# And a PNG, which goes in whole too

`bb pdfimage` again — 42 PNGs through five routes and 15 GIFs through one,
**791 of 791** with the JPEGs, thirty-one mutations across
`nome.pdfimage`, `nome.pngread` and `nome.jpeg`, and none surviving.

**SPEC §2.3 was amended for this.** It said JPEG and JPEG 2000 pass through
and everything else is decoded and re-encoded. But ISO 32000-1 §7.4.4.4's
`/Predictor 15` **is** PNG's filtering — *if the value of Predictor is
greater than or equal to 10, the PNG predictors are assumed* — so a
non-interlaced PNG's `IDAT` is already a `FlateDecode` stream a reader
reconstructs byte for byte. There is nothing to decode and nothing to
re-encode.

**There are two reasons a picture cannot pass through and they are
unrelated**, so the route is named by its cause rather than by what it
does. `/Predictor 15` describes *one* picture of a stated width, so an
**interlaced** file has to be laid out first; and PDF keeps the alpha in a
separate object, so an interleaved alpha **channel** has to be unwoven. A
file can need both, and the gate requires each cause to be reached alone:

| route | when | what goes in |
|---|---|---|
| **through** | no transparency, not interlaced | the `IDAT`, byte for byte |
| **through + mask** | `tRNS` | the `IDAT`, and the alpha as a second image |
| **unweave + mask** | an alpha *channel* | colour and alpha re-encoded apart |
| **deinterlace** | Adam7, no channel | the laid-out scanlines, re-encoded |
| **deinterlace + unweave + mask** | both | the same, with the alpha lifted out |

A `tRNS` chunk is not a channel, so the colour data is untouched and only
the mask is built.

**A corpus that only ever met the two causes together would not show that
either is enough on its own**, which is why the five buckets are counted
and not four: six files are interlaced and opaque, eight have a channel and
are not interlaced, and one is both. Before they were named apart, `split`
held two questions and the gate could not say whether either had been
asked.

The de-interlacing itself is `pr-read`'s and happens before any of this —
what this gate adds is that **the bytes in the PDF are the laid-out ones**.
Swapping the two pass origins in `pr-scatter` is red here at eleven
assertions, and it is red through Ghostscript: the picture a reader draws
is the picture in the file, pass structure and all. And the branch of
`pr-passable` that refuses an interlaced file is asserted **here** rather
than in `bb pngread`, because the reader has no opinion about PDF and said
so — removing it is red at twelve.

## Two claims, checked two ways

**Ghostscript draws the page and ImageMagick decodes the file**, and for
every picture with an opaque or eight-bit alpha the difference is exactly
zero. Where the alpha is sixteen bits the two renderers disagree by about a
third of an eight-bit level — flattening onto white is arithmetic the
renderer does, and that part is not nome's to settle.

So the second check is the one no renderer is involved in: **the stream
itself**. A picture that passed through has the file's own `IDAT` in it,
byte for byte. One that was taken apart has its samples inflated and
compared against ImageMagick's reading of the same file — the colour
channels, and then the alpha. That is what says a sixteen-bit mask carries
sixteen bits.

## And the dictionary says which route it took

Two streams can decode to the same samples and be different files.
`/DecodeParms` belongs to a stream that *has* a predictor and to no other,
and the value is **15** — the one that means *the filter type is in the
row*, which is the only thing a PNG's own data can be read as. Both are
checked, because a mutation that wrote the parameters on every stream, and
one that wrote `10` instead of `15`, both decode correctly and neither is
the file nome means to write.

## And a profile, which the picture may not be in

A JPEG carries its ICC profile in **APP2**, split across segments because a
segment holds 65533 bytes at most, and `jg-icc` puts it back together. What
this gate adds is that it goes into the PDF: §8.6.5.5's `[ /ICCBased n 0 R
]` in place of §8.6.4's device name, with `/N` read out of the profile and
the stream holding the profile's own bytes.

**A profile that does not fit the picture is not the picture's colour
space.** `icc-big.jpg` is a one-component image carrying a three-component
RGB profile — something the file happens to hold, not the colour its
samples are in — and it goes in with `/DeviceGray`. Dropping that test is
red at two.

**And the expectation is read from the file, not asked of nome.** A walk
over the markers in the harness concatenates the `ICC_PROFILE` pieces in
sequence order and checks the size the profile claims against the size that
arrived; the component count comes from §7.2.6's data colour space in the
header. That is not fussiness: **a truncated profile and no profile at all
are different answers, and `nome.icc` gives the same one for both.** A
mutation that took only the first APP2 segment was GREEN while the gate
asked nome whether the file had a profile — `ic-status` refused the half
that arrived, so a file whose profile had been lost looked exactly like a
file that never had one. Read independently it is red at three. (D605 said
it in another module: *refused* and *matched nothing* are different
answers.)

**A profiled picture is not expected to match the raw decode**, which is
the whole point of a profile: Ghostscript colour-manages through it and
ImageMagick does not. So the exact claim is made twice instead — the same
page written *without* the profile matches, and the profiled one does not,
which together say the profile arrived and is doing something. The PNG half
of this gate already worked that way; the JPEG half does now.

And **four languages agree on those bytes**. `pi-colour-space` is one
function because the colour space is one report: a JPEG and a page of
samples are two streams naming the same key in the same two forms, and a
profile named one way here and another way there would be two readings of
§8.6.5.5 in one file. `bb check`'s probe writes both, which is the only
place all four arms are asked.

## And a palette's profile is one level in

An indexed image's samples are **indices**, which no profile describes.
What the entries are in is §8.6.6.3's **base** space — `[ /Indexed base
hival lookup ]`, where the base is *any device or CIE-based colour space* —
so a palette does not beat a profile and a profile does not beat a palette:
the profile goes one level in, and `pi-colour-space` writes it there
because it is the same report again.

**And the base is three components whatever the samples are.** A `PLTE`
entry is red, green and blue, so `icc-palette-gray.png` — a one-component
profile on a palette — goes in with `/DeviceRGB` as its base and the
profile nowhere in the file. The rule is a count and not a presence, and
the picture that proves it is the one the corpus grew for it.

Four mutations, all red: the base ignoring the profile (three), the profile
written as the outer space so the indices are read as colours (three), the
base taking the profile's own component count instead of three (five), and
`entry` stopping at the first `]` — because an array can hold an array, and
reading half of an indexed colour space and calling it the value is how the
lookup table stops being compared (two). **`hival` is the largest index and
not the count**, and the lookup is `PLTE` end to end, both read out of the
chunk rather than out of what nome wrote.

## And a GIF, which needed no new route at all

§2.3 decodes everything that is not a JPEG and re-encodes it, and a GIF is
**indexed** — so the palette path exists already. What goes in is
`nome.gif`'s indices, `FlateDecode`d, with the colour table as §8.6.6.3's
lookup; the only arithmetic anywhere is turning §23's one transparent
**index** into a plane of 0 and 255, which is what a `tRNS` chunk needs one
level of indirection away.

Nothing in `nome.pdfimage` knows about GIF and nothing had to.

**There is no second claim to make here.** Whether the indices are right is
`bb gif`'s question, and it asks Go's `image/gif` index for index; whether an
indexed XObject is right is this gate's, and the PNGs ask it. What is new is
only that the two compose — so the check is the render, and all fifteen
pictures come back at RMSE zero.

## What the corpus did not have

Four mutations survived until the pictures existed to catch them. **No PNG
had a varying alpha** — ImageMagick's gradients are opaque everywhere, so a
reader that ignored the alpha channel agreed with one that read it. And **no
sixteen-bit sample had two different halves**: a 16-bit PNG made from an
8-bit source holds `v × 257`, whose bytes are equal, so swapping them
changes nothing. Both are now written sample by sample, and ImageMagick is
asked what they hold.

(D391.)

## EXIF orientation (B6)

css-images-3's `image-orientation` is `from-image` initially, so a phone photo
whose camera wrote Orientation 6 must print upright. `jg-orientation` walks to
the first APP1 that begins `Exif\0\0`, reads its TIFF header in either byte
order, and finds tag 274 in IFD0 (a SHORT, 1 to 8; anything else is 1). The
JPEG still passes through whole: the picture's XObject is wrapped in a Form
(`pi-oriented`) whose matrix turns or flips it inside the unit square, so an
`img`, a background tile and a border image are all turned, and 5 to 8 swap
the natural size (`rp-image`). `image-orientation: none` is not implemented.
The engine rows `exif orientation: ...` insert a hand-built EXIF segment into
a Go-encoded JPEG, both byte orders.
