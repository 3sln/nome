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
