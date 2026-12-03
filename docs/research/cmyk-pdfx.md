# CMYK and PDF/X (B13's colour slice)

ROADMAP B13 and P5.7; SPEC "CMYK and PDF/X". What landed, why it is shaped
the way it is, what was measured, and what is left.

## The ink is the display list's space

`nome.displaylist` already carried a colour as a SPACE and a WORD, with one
space (sRGB) and a comment saying it would be revisited when another arrived.
A device CMYK colour needs four inks and an alpha -- forty bits -- and the
word is thirty-two. The word stays what it was: css-color-5 §6.2's naive
sRGB, with the authored alpha. So every consumer that reads a word (PNG and
SVG pages, filters, shadows, `/ca`) is unchanged and shows what a screen
shows. The space carries the ink: `nome.cmyk` packs c, m, y, k in
two-hundredths into `2^28 + ((c*201+m)*201+y)*201+k`, a positive i32 that is
never 0 (sRGB), never the stray `1` two producers write, and never a negative
glyph count of opcode 29. A whole per cent is exact; the PDF writer writes the
ink in thousandths (`0.1 0.5 0 0.25 k`).

`parse-color` answers device-cmyk() as `ck-rgba` with four more cells after a
negative marker (`dc-mark`), so a caller that reads four cells reads the naive
colour, and `push-missing`'s nine cells (whose fifth is a mask, never
negative) are never mistaken for inks. `pf-colour` puts the ink in its second
cell and the colour memo keeps it (stride 3 to 4). Text, backgrounds and
borders take it; a decoration or text shadow repainted in another colour does
not (`cy-keep`: the ink follows a command only where the word IS the ink's
naive colour).

Not carried yet: SVG `fill`/`stroke`, gradient stops, decorations given their
own device-cmyk() colour, `@color-profile` + `color()`. Each paints the
naive sRGB, which is the right failure.

## The CMM

`nome.cms` is ICC.1:2010 relative colorimetric without black point
compensation, sRGB2014 (the pinned PDF/A profile, matrix/TRC) through the
output profile's B2A1 (else B2A0): `mft1`, `mft2`, `mBA `; and A2B (`mft1`,
`mft2`, `mAB `) back to the PCS, which the writer does not need yet. Integer
arithmetic at 2^24, `nome.convert`'s scale. Where ICC leaves a choice, it does
what Little CMS does, because press profiles are proofed on it: trilinear
interpolation for a Lab-indexed output table (lcms2's
`ChangeInterpolationToTrilinear`), tetrahedral otherwise, a four-input table
linear in its first input between two tetrahedral ones; legacy 16-bit Lab
(L 100 at 0xFF00) for `mft2` only, v4 encoding for `mft1` and `mAB`/`mBA`;
the `mft` matrix whenever three inputs and not the identity.

`bb cms`: four built profiles, 921 rows each (729 sRGB colours to CMYK, 192
CMYK colours to the PCS), against `transicc -t1 -c0 -n` committed in
`test/cms`. Worst differences: CMYK 0.025 per cent (`mft1`), PCS 0.0033 L/a/b
units -- the gate allows 0.05 per cent and 0.01. A wrong encoding, table width
or interpolation is off by whole per cent (the first run, with an inverted
table width, was off by 99).

## Licences: nome ships no press profile

FOGRA (via ECI and Adobe), GRACoL/SWOP (IDEAlliance) and vendor profiles each
come with their owner's terms; this slice did not verify any as freely
redistributable with nome, so none is shipped and the embedder supplies the
bytes (`Config.OutputIntent`, every binding and the CLI). The fixtures are an
invented press built by `kin/scripts/cmykprofiles.py` (test/icc/README.md's
rule: every real profile belongs to somebody). Revisit if a profile's licence
is confirmed; the hash-and-terms pattern of `test/icc/sRGB2014-LICENSE.txt`
is how one would be pinned.

**D1488: a press profile as a pack.** The licences were read in D1485
(press-profile-pack.md). nome still ships none; it now records where the
publishers serve four and what they hash to (`release/press-profiles.tsv`:
FOGRA51 from the ICC registry with ECI's zip as the fallback, and
CGATS21-2-CRPC6, CGATS21-2-CRPC5, JCS2011), and a job with no output intent
asks the config's `Packs` for its condition's (pack-requests.md section 10).
Step 1 of that note, run: `nome.cms` on the four real profiles against
`transicc` on the fixtures' sample tables (`cmscorpus.py --press DIR`,
`NOME_PRESS_PROFILES=DIR bb cms`): relative colorimetric, perceptual and
saturation within 0.0427 per cent of Little CMS's CMYK at worst (SWOP 2013),
the PCS within 0.0039; black point compensation within 0.0714 (FOGRA51's
deepest shadows), above the fixtures' 0.05, so the press rows with it are
held to 0.08 (docs/research/data/d1488/cms-press.txt).

## PDF/X, and validating it

veraPDF has flavours 1a..4e, ua1, ua2, wt1r, wt1a -- PDF/A and PDF/UA, no
PDF/X (checked on this machine). No free PDF/X validator was found to pin.
So two checks: inside the writer, `nome.pdfxcheck` reads the finished file
(bytes outside streams, inflated content/form/object streams) and refuses a
file that names `/DeviceRGB`/`/CalRGB` (but an ICC stream's `/Alternate`), an
`rg`/`RG`, or under X-1a any `/ICCBased`; and in `bb engine`,
`kin/scripts/pdfxcheck.py` -- qpdf's JSON object tree and filtered streams
against the rules nome claims (header version, PDF 1.4's file structure,
one `/GTS_PDFX` intent with a four-component profile, Info and XMP
identification, `Trapped`, dates, TrimBox inside MediaBox, no annotation but
PrinterMark/TrapNet, embedded fonts, no interpolation, no JPX or transparency
in X-1a/X-3, no RGB). It passes nome's three claims and fails an ordinary
file. It is a checklist, not a certification; an Acrobat or callas preflight
would be the next oracle.

## What is left

* PDF/X combined with PDF/A or PDF/UA (refused by name), PDF/X-4p/5,
  PDF/X-4 with an RGB output intent, PDF/X with bleed or imposition (the
  imposition worker's TrimBox/BleedBox).
* Overprint (`-nome-overprint`, OPM): not written; SPEC has no proposal.
* ~~Perceptual/saturation intents and black point compensation~~ (D1380;
  BPC on request D1454, `black-point-compensation: on`); `mpet` float tables
  are not read by decision (D1454, SPEC); `/TR` is not written by decision
  (D1454); ~~a press profile to ship~~ (D1488: a pack the user's handler
  fetches; nome ships none).
* device-cmyk() through SVG paint, gradient stops and decorations with their
  own colour; `@color-profile` with `color()`.
* RGB image conversion (an image keeps its own space, by design; X-1a
  refuses an RGB image).
* SVG mask groups (`ps-group`) convert their blending space; luminosity
  soft masks of converted content are the reader's CMYK luminosity.
