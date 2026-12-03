# A colour profile, carried

ICC.1:2010 §7.2 for the header, ISO 32000-1 §8.6.5.5 for what a PDF calls
it. `kin/icc.kin`, `bb icc` — four profiles, **48 of 48**; the carrying is
checked in `bb pngread`, `bb jpeg` and `bb pdfimage`.

A profile is a colour space written down — what the numbers in an image
*mean*, as against what device happens to show them. SPEC §2.3 asks for
*device and ICC-based spaces*, and the difference between the two is this
directory: a device space is a name, and an ICC-based one is a stream of
bytes that came with the picture.

## nome does not interpret a profile and will not

Colour management is transforms, tables, interpolation and rendering
intents, and a document engine that did it would be doing it a second time —
the reader that opens the PDF has a colour engine and is the one displaying
the page. So what `nome.icc` reads is the little that decides whether the
bytes can be carried:

* **Is it a profile.** The header is 128 bytes and its 37th to 40th are
  `acsp`. Anything else is dropped rather than embedded, because a PDF whose
  `/ICCBased` stream is not a profile is a PDF some readers refuse and
  others ignore.
* **How many components.** §8.6.5.5 makes `/N` required and says it *shall
  match the number of components in the ICC profile* — so the one number PDF
  insists on comes from the profile and not from the caller. `/N` *shall be
  1, 3 or 4*, which is a list and not a range.
* **And how long it claims to be**, which is the first field and is not the
  same as how long the bytes are.

### Except one direction, for the press (B13)

An IMAGE is still only carried. What nome does interpret, since B13, is the
other direction a document engine cannot hand to the reader: a PDF/X-1a file
may contain no RGB at all, so the sRGB colour a stylesheet wrote -- a fill, a
stroke, a glyph run, a gradient stop -- is converted to the press's CMYK
before it is written. `kin/cms.kin` (`bb cms`) evaluates an output profile's
B2A table (`mft1`, `mft2`, `mBA `) and A2B table (`mft1`, `mft2`, `mAB `)
the way ICC.1:2010 says and Little CMS does, in fixed point. The four
`cmyk-*.icc` profiles are an invented press built by
`kin/scripts/cmykprofiles.py`, one per table type; what Little CMS's
`transicc` made of each is committed in `test/cms` by
`kin/scripts/cmscorpus.py`. `cmyk-toe.icc` and `cmyk-flat.icc` (D1454) are
presses whose black is L* 16, not nought, so black point compensation (`-b`)
has something to do. nome ships no real press profile (FOGRA, GRACoL
and vendor profiles are their owners'); an embedder supplies one with
`Config.OutputIntent`.

## The fixtures are built, not copied

Every profile on a machine belongs to somebody — Apple's ColorSync set,
Adobe's AdobeRGB1998 — and committing one to a repository is a
redistribution nobody asked for. So `kin/scripts/iccprofile.py` builds them:
a header that says what §7.2 says a header says, and the tags §8.3 requires
of a display profile, with values that are real (the sRGB primaries, D50)
and provenance that is not anybody's.

`big.icc` is **70 kB**, which no profile on this machine reaches — and it
has to exist, because a JPEG segment holds 65,533 bytes and a profile larger
than one is split across several APP2s. That path had nothing to run on.

## Two formats, two ways in

**PNG** puts it in `iCCP`: a name, a null, a compression method, and the
profile *deflated* — the same zlib stream `IDAT` carries, so the same reader
answers it. The name is skipped and not kept: a PDF's `/ICCBased` stream has
no room for one.

**JPEG** puts it in APP2, after `ICC_PROFILE`, a null, a chunk number and a
count. APP2 is a shared marker — anybody may use it — so those twelve bytes
are the only thing that says a segment is a profile and not somebody else's
metadata, and the gate has a file whose APP2 belongs to somebody else.

ImageMagick will not attach a profile without transforming the picture
through it, and the transform is not what is being tested — so both chunks
are written by the corpus generator and **ImageMagick is asked to read them
back**, which is the same division of labour the tRNS fixtures use.

## What a render can and cannot say

A profile *changes what the numbers mean*, which is the whole point of one:
Ghostscript colour-manages through it and ImageMagick's raw decode does not,
so the two legitimately differ. What can be said exactly is said twice
instead — the same page written **without** the profile matches ImageMagick
exactly, and the profiled one does **not**, which together say the profile
arrived and is doing something. The bytes themselves are compared directly:
the `/ICCBased` stream inflates to the profile the file carried, and `/N` is
what the profile says.

## The name that is empty

One mutation survived twice. A chunk with no null in it and a chunk whose
name is *empty* are both refused — but every damaged file the gate had was
refused further down for another reason, so the check itself could say
anything. The shape that tells it apart is an **empty name followed by a
valid compression method and a stream that really does inflate**: without
the check that is a profile, and with it it is not. It is also why the
sentinel is −1 rather than 0 — 0 is where the terminator would be if the
name were empty, and the two have to be told apart before they can be
treated the same.

(D394.)
