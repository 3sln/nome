# A JPEG 2000, which goes in whole

ISO 32000-1 §7.4.9 and ISO/IEC 15444-1 Annex I. `kin/jp2.kin`, `bb jp2` —
five pictures, **106 of 106**, seven mutations and none surviving.

**Nothing here decodes a wavelet.** Passing a picture through means never
decoding it, so what nome needs is the same four numbers and a yes-or-no
`nome.jpeg` needs — and every one of them is in the *packaging* rather than
in the compressed data.

## §7.4.9 says why the packaging is what matters

> These packagings contain all the information needed to properly interpret
> the image data, including the colour space, bits per component, and image
> dimensions. In other words, they are complete descriptions of images (as
> opposed to image data that require outside parameters for correct
> interpretation). The JPXDecode filter shall expect to read a full JPX file
> structure.

So **a raw codestream is refused by name**. `bare.j2k` is the compressed data
with no boxes around it — it begins with the SOC marker `FF 4F` — and it is
exactly the *image data that require outside parameters* that sentence rules
out. It is not a corrupt file and the status says so, because a caller handed
one has something useful to say to whoever supplied it.

## The dictionary is shorter than every other image's

Read the same sentence the other way and two keys disappear:

* **No `ColorSpace`.** *ColorSpace shall be optional since JPEG2000 data
  contain colour space specifications*, and *if ColorSpace is not present in
  the image dictionary, the colour space information in the JPEG2000 data
  shall be used*. Writing one would **override** the file — the same passage
  says the data's specifications *shall be ignored* — so a writer that named
  a space would be deciding something the picture had already decided.
* **No `BitsPerComponent`**, because the packaging carries it.
* **`SMaskInData` when the picture has an opacity channel**, which is the one
  thing about a JPX image a reader cannot work out for itself: there is no
  other way to know that the fourth channel of a four-channel picture is an
  alpha rather than a fourth ink. Annex I's `cdef` box is where that is
  written down, and channel types 1 and 2 are opacity.

And the stream is the file, byte for byte, which is what a pass-through
means.

## Height before width

Annex I's `ihdr` box puts **HEIGHT first**, which is the other way round from
every other format here and is the one field order a reader cannot guess.
`BPC` holds the **depth minus one** in its low seven bits, with the high bit
for signed samples — and a value of 255 means the components differ from each
other, which answers −1 rather than a number nobody asked for.

The corpus has three depths because ImageMagick picks the smallest that holds
the picture: the plain files are **four** bits, and the two that say eight
and sixteen were told to.

## Two readers, and one of them is in the harness

A box walker in the gate reads the packaging again — the signature box, the
`jp2h` superbox, `ihdr` and `cdef` — sharing no code with nome, and
ImageMagick is asked the same three numbers. A box's length **counts its own
header**, which is the opposite of a PNG chunk and of a GIF sub-block, and
the mutation that forgets is red at every file.

## And a renderer, where the claim changes shape

Ghostscript draws the page and ImageMagick decodes the same file. For a
three-channel picture the two agree **exactly** — ImageMagick's JP2 encoding
here is lossless and both decoders reconstruct the samples — so RMSE zero is
required and nothing is allowed for.

**A one-channel picture is a different claim, and §7.4.9 says whose it is:**
conforming readers *shall also be responsible for dealing with the
interaction between the colour spaces and the bit depth of samples*.
Ghostscript reads a greyscale JP2's samples through one transfer and
ImageMagick through another — 66 against 51 for the same pixel — and neither
is nome's to settle.

So what is asserted there is that it is **the same picture through a
transfer**: every grey ImageMagick reads maps to one grey Ghostscript drew,
and the map does not go down. A pass-through of the wrong bytes is not a
monotone function of the right ones, and a tolerance would have admitted it.

(D665.)

## The production caller (B6)

Until D1309 nothing outside this harness called `nome.jp2`: a JP2 `<img>`
painted nothing while `docs/css-support.md` claimed JP2 input. Now
`rp-image` takes a file `jx-status` accepts as kind `jp2` at its `ihdr` size,
and `ic-image-row` passes the **whole file** to `pi-jpx` (kind `pd-kind-jpx`;
cell 12 is `jx-opacity`, so `SMaskInData` is written for an opacity channel).
A bare codestream (`bare.j2k`) is refused by name inside `jx-status` and paints
nothing. ISO 19005-1 is PDF 1.4, which has no `JPXDecode`, so a PDF/A-1 claim
refuses the file (`PDF/A-1 forbids JPXDecode`); PDF/A-2 and -3 allow it.
`halves.jp2` (20x10, left red, right blue; `opj_compress -n 2`, lossless) is
the engine rows' picture.
