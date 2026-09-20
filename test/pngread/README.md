# Reading a PNG

PNG (Third Edition), the same document `nome.png` writes to and vendored at
`test/png/png-3.html`. `kin/pngread.kin`, `bb pngread` — 28 images, 19,320
samples, **238 of 238**, thirty-two mutations with one equivalent.

`nome.png` writes a PNG and this reads one, and they are not each other's
mirror: writing is a choice among filters, reading is whatever the file
chose. What they share is the **predictor** — §9.2's Table 11 gives the
filter and the reconstruction as one function applied two ways — and the
CRC, which this asks `nome.png` for a step at a time.

## Five colour types at five bit depths

That is the fact that makes a reader more than an inflate call. A greyscale
pixel can be one bit; a palette index can be two; a truecolour sample can be
sixteen; and the alpha is either a channel, a chunk, or absent. §11.2.1's
Table 12 gives fifteen legal combinations and the corpus is one small picture
written every way ImageMagick will write it — because a reader that was only
ever shown 8-bit RGBA would have most of itself unreachable.

The expected pixels are ImageMagick's own `-depth 8 RGBA:` output (D244),
four bytes a pixel, which is the one form every colour type can be compared
in. **Go's `image/png` is asked the same question again** while the gate
runs, by a decoder that shares nothing with either.

## What comes out is the scanlines

Not pixels, not RGBA, not premultiplied — §7.2's bytes with the filtering
undone and the filter-type bytes removed. Everything after that is a question
about what the bytes *mean*, and the two callers that will ask have different
answers: a PDF writer wants them packed as they are, and a rasteriser wants
them as colours. So the meaning is a second function over the same buffer
rather than a shape the reader imposes.

Unfiltering happens **in place**, which is possible because every byte a
reconstruction reads has already been reconstructed: the one to its left and
the one above.

And **interlacing is refused by name**. Adam7 is not another filter but
another *layout* — seven reduced images, each with its own scanlines and row
widths — and a reader that guessed would produce a picture that is wrong in a
way that still decompresses.

## Eight mutations survived the first pass, and seven were the corpus

Every one of them was a branch no file reached:

* **No sub-byte image was filtered.** An encoder writes 1- and 4-bit images
  with no filter at all, so `a` — *the byte immediately before x, when the
  bit depth is less than 8* — was never looked at, and how far back it is
  could not be told from any file ImageMagick produces. `sub4.png` and
  `paeth1.png` are refiltered by hand and then read back by ImageMagick,
  which is where the expected pixels still come from.
* **No image needed the modulo.** Reconstruction is `Filt(x) + Pred` *mod
  256*, and a gradient's deltas all lean one way, so every reconstruction
  came out under 256 and the modulo did nothing. `noise.png` overflows 161
  times.
* **No transparent grey was at a depth where it mattered.** At eight bits a
  sample and the value it rescales to are the same number, so comparing the
  wrong one agrees with comparing the right one. `trns-gray4.png` holds level
  2 of fifteen — and the level had to be one the picture actually contains,
  or the chunk says nothing at all.
* **No tRNS colour matched one channel and not the others.** §11.3.1.1 names
  a pixel *value*, so all three samples have to match; the corpus's
  truecolour tRNS matched all three or none. `trns-near.png`'s matches two.
* **Nothing was after IEND.** §5.6 puts it last, so a reader that searched
  the *file* rather than the *datastream* would find whatever an archiver
  appended — `afteriend.png` has a well-formed `tRNS` chunk out there, and
  ImageMagick does not find it either.
* And two depths and a colour type that Table 12 does not pair were only
  ever refused because *another* branch refused them.

## The one that is equivalent

`floor(bits / 8)` with a minimum of one and `ceil(bits / 8)` are the same
function on every legal input: one, two and four bits both give one, and
every other legal product is a whole number of bytes. There is no file that
tells them apart because there is no such file.

(D390.)
