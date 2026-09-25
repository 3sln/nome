# Writing a PDF

ISO 32000-1 (PDF 1.7) §7.3 and §7.5. `bb pdfwrite`.

The specification is itself a PDF, which is the one format this project cannot
read as text without help, so the sections the writer answers to are extracted
by `kin/scripts/pdfspec.py` into `iso32000-extract.txt` rather than vendored
whole — 756 pages to quote twenty would make the quotation unfindable. The
extract is a reading aid and is not authoritative; its only job is to put the
normative sentences where a reader of this repository can find them beside the
code.

## This writes bytes and nothing else

It has no idea what a page is. The display list (P5.14) is what a writer
consumes and a later item turns one into a page tree; this is the layer under
that, and it is separate because the file format's rules are **exact** while
the document model's are a matter of taste.

## The cross-reference table is the only part of a PDF with a fixed format

The specification says so outright, and it decides the shape of everything
here:

> Each entry shall be exactly **20 bytes** long, including the end-of-line
> marker. … `nnnnnnnnnn ggggg n eol` … The byte offset … shall be a 10-digit
> number, **padded with leading zeros** if necessary … The generation number
> shall be a 5-digit number, also padded … Thus, the overall length of the
> entry shall always be exactly 20 bytes.

So the writer has to know where every object started, to the byte — and a
writer that buffered its objects and counted afterwards would be counting
something it had already changed. Offsets are recorded **as the bytes are
written**, which is why the output is one growing run and not a tree of
pieces.

**Object zero is always free**, with a generation of 65,535. A table that
began at object one would be twenty bytes short and every offset after it
would be read from the wrong place. And `/Size` is the number of *entries*,
which counts object zero — a writer reporting the objects it wrote would be
one short.

## Three rules for a name, and they are not the same kind of rule

> a) A NUMBER SIGN (23h) in a name **shall** be written by using its 2-digit
> hexadecimal code … b) Any character … that is a **regular** character
> (other than NUMBER SIGN) shall be written **as itself or** by using its
> 2-digit hexadecimal code … c) Any character that is **not** a regular
> character shall be written using its 2-digit hexadecimal code … **only**.

(a) and (c) are requirements and (b) is a choice, which the specification
notes itself: "there is not a unique encoding of names into the PDF file
because regular characters may be coded in either of two ways". Writing a
regular character as itself is the choice taken, because SPEC §7 wants one
spelling and the shortest is the one a reader recognises.

## An octal escape is always three digits

> Three octal digits shall be used, with leading zeros as needed, **if the
> next character of the string is also a digit**.

Writing three every time obeys that without looking ahead — and the
specification's own example is the warning: `(\0053)` is two characters and
`(\053)` is one.

## The newline after `stream` is not any newline

> The keyword `stream` … shall be followed by an end-of-line marker consisting
> of either a CARRIAGE RETURN and a LINE FEED or just a LINE FEED, and **not
> by a CARRIAGE RETURN alone**.

The specification explains why in a note: otherwise a lone carriage return
could not be told from a carriage return that was the stream's own first byte.
And `/Length` counts from *after* that newline to the last byte before
`endstream`, with "an additional EOL marker, preceding `endstream`, that is
not included in the count" — which is the one off-by-one the format invites.

## What the gate does

It **reads the file back from its end**, as §7.5.5 says a conforming reader
should: `%%EOF` is the last line, `startxref` the one before, the offset it
gives lands exactly on the keyword `xref`, every entry is exactly twenty
bytes, and **the offset in entry N lands exactly on the bytes `N 0 obj`**.
That last one is what a reader actually does with the table, and an offset
wrong by one would be found there and almost nowhere else.

The object writers are then read back per §7.3's rules — a string by the
escape table, a name by the `#` rule.

**A round trip through a lenient reader proves less than it looks.** Writing a
delimiter raw inside a name survived every round-trip check, because the
reader only un-escaped `#` and handed back what it was given; a real lexer
stops at the first character that is not *regular*, so `/a(b` is the name `a`
and a leftover `(b`. The written form is now checked for well-formedness
beside the value it decodes to.

## Independent confirmation

The file this gate builds was handed to **pypdf**, which is nothing to do with
this project: it reports one page, finds the catalog through `/Root`, resolves
`/Pages` and `/Contents` through the cross-reference table, and returns the
content stream byte-identical. That exercises every offset in the table by
following it.

## Sixteen mutations

All caught.


---

# A font, as a PDF holds one

ISO 32000-1 §9.6 to §9.10, now in the extract too. `kin/pdffont.kin`,
`bb pdffont` — four fonts embedded, **203 of 203**, forty-four mutations
and none surviving.

`nome.fontsubset` answers what to embed; this answers what to say about it.
Five objects, and one of them is the font:

```
Type0 ---> CIDFontType2 ---> FontDescriptor ---> FontFile2
  |
  +------> ToUnicode
```

## A Type 0 font and never a simple one

That is the decision everything else follows from. A simple font addresses
256 glyphs through an `Encoding` — a character set a page may exceed, and a
second mapping to hold. A Type 0 font with `Identity-H` addresses them by a
two-byte number that **is** the glyph id (§9.7.4.2: *the Identity-H and
Identity-V CMaps may be used to refer to glyphs directly by their CIDs when
showing a text string*). So a text run in the content stream is the glyph
ids the shaper produced, and nothing between here and the shaper has to agree
about anything else.

Which is also why `CIDToGIDMap` is `/Identity` and why the subsetter does not
renumber: the mapping is the identity because the numbers never moved.

And the text comes back out through `ToUnicode`. A glyph id means nothing to
anybody but the font, so a PDF whose text is glyph ids is a PDF nobody can
search, copy or read aloud — §9.10.2 makes the CMap the way back, and a
document engine that skipped it would be producing pictures of words.

## The words are a table

A PDF font is five dictionaries and a CMap and most of what they hold is
literal. In a language with no string literal that is six hundred bytes of
`cells-push`, where a single wrong number is a name no reader recognises and
nothing points at it. `kin/scripts/pdffontwords.py` holds the words **as
words** and generates `kin/pdffontwords.kin`; the module says
`(pf-name out (fw-cid-font-type2))` where it would otherwise say sixteen
numbers.

## What had to be decided

* **The subset tag is a function of the subset.** §9.6.4 wants six uppercase
  letters and says *the choice of letters is arbitrary, but different subsets
  in the same PDF file shall have different tags* — which a random choice
  cannot meet twice and a counter cannot meet across two runs. So it is a
  hash of the embedded bytes: the same subset gives the same six letters on
  every target, and two subsets differ somewhere.
* **`StemV` is not derived from anything**, because there is nothing to
  derive it from: no table states the thickness of a dominant vertical stem,
  every producer guesses, and Table 122 requires it anyway. A reader consults
  it when it has to *synthesise* a substitute, which cannot happen when the
  program is embedded.
* **`Flags` is Symbolic and only Symbolic.** §9.8.2: *any font whose
  character set is not a subset of the Adobe standard character set shall be
  considered to be symbolic* — and a subset addressed by glyph id has no
  character set at all.
* **One `W` group per run of consecutive kept glyphs**, and never §9.7.4.3's
  second form. A run of glyphs that happen to share a width is a coincidence
  in a proportional font, and looking for it would make the array's shape
  depend on the widths in it.
* **Compression is the caller's.** The module is handed the bytes to embed
  and the length they had before — `Length1` is *the length in bytes of the
  clear-text font program*, which is the one of the two numbers it cannot
  work out for itself.

## And a compact program, which answers the charset question

§9.7.4.2 raises one question about a CFF-based CIDFont and then answers it:

> * The "CFF" font program has a Top DICT that uses CIDFont operators: The
>   CIDs shall be used to determine the GID value for the glyph procedure
>   using the charset table in the CFF program.
> * The "CFF" font program has a Top DICT that does not use CIDFont
>   operators: **The CIDs shall be used directly as GID values**, and the
>   glyph procedure shall be retrieved using the CharStrings INDEX.

`nome.cffsubset` refuses a CID-keyed CFF (D662), so every program nome
embeds is the second kind — and the second kind wants exactly the numbering
this font already uses everywhere. **The open question was closed by a
refusal**, and the thing it asked about, a charset that maps CIDs to
something other than glyph ids, is a font nome does not write.

**The kind is not a choice and not an argument.** A `CFF ` table is what
makes a program compact, so `pf-compact` reads the font rather than being
told — a caller that said which kind it was handing over would be a caller
that could say the wrong one. Three things follow:

| | TrueType | compact |
|---|---|---|
| Table 117 `Subtype` | `/CIDFontType2` | `/CIDFontType0` |
| Table 122 font file | `/FontFile2`, with `Length1` | `/FontFile3`, with a stream `/Subtype /CIDFontType0C` |
| `CIDToGIDMap` | `/Identity` | **absent** |

`CIDToGIDMap` is *(CIDFontType2 only)* in Table 117, and a Type 0 CIDFont
does not need one because §9.7.4.2 has already said the CIDs *are* the glyph
ids. Writing `/Identity` there would be saying it in a place the table does
not have. And `Length1` is *the length in bytes of the clear-text font
program* — a Type 1 notion a compact program has no use for, which is why
the `FontFile3` stream carries a subtype instead.

Then Ghostscript is asked to draw it, with `-sDEVICE=bbox` as the vertical
half does: three glyphs at 24 points cover something, and a font whose
CharStrings INDEX a reader could not walk covers nothing at all. Five
mutations, all red — including both directions of the detection, which is
the one place a wrong answer produces a file that is valid for the other
kind of font.

## And the same font sideways

§9.7.4.3: *glyphs from a CIDFont may be shown in vertical writing mode. This
is selected by the WMode entry in the associated CMap dictionary … To be used
in this way, the CIDFont shall define the vertical displacement for each
glyph and the position vector that relates the horizontal and vertical
writing origins.*

**Two vectors and only three numbers.** The displacement's horizontal
component *shall be 0* and is not written; what is left is `w1y`, the
distance to the next glyph's origin, and `v`, from the horizontal origin to
the vertical one. The spec's own `NOTE` says why `w1y` is negative: *vertical
coordinates in a standard coordinate system increase from bottom to top*, so
going down the page is going down the axis.

**The direction is chosen by the encoding and the metrics follow it.** §9.7.5
puts the writing mode in the CMap, so `/Identity-V` on the Type 0 font is
what makes the CIDFont a vertical one — and `DW2` and `W2` are written only
beside it, because §9.7.4.3 says both apply *only to CIDFonts used for
vertical writing*.

**The vertical origin is `yMax + tsb`, which is why this needs
`nome.outline`.** `vmtx` stores a top side *bearing* — a gap above the glyph
— and PDF wants a position. A font-wide value would be wrong for every glyph
that is not as tall as whatever it was taken from, so the glyph's own
bounding box has to be read, and reading `loca` a second time inside
`nome.metrics` would be a second place the format bit in `head` could be got
wrong.

**And `vx` is half the width this same file already gave**, which
§9.7.4.3 makes the implied default and `W2` has to repeat: a reader that
halves the `W` entry gets the number nome wrote, rather than one rounded
differently out of the font.

**A font without `vhea` and `vmtx` is refused.** CSS Writing Modes 4 §4.3
allows a UA to synthesise vertical metrics and `nome.metrics` deliberately
does not, because synthesis needs a rule and SPEC §7 wants that rule in one
named place. Writing a vertical font out of zeroes would put it here instead,
and in the worst form: a file that renders, with every glyph on top of the
last.

Every number is recomputed from `vhea`, `vmtx` and `glyf` by readers in the
harness that share no code with nome — and the corpus font's metrics are
chosen so no two glyphs agree (advances 900 + 7i, bearings −13 − 3i), so a
reader that returned the wrong field returns a number that belongs to nobody.

**Then Ghostscript is asked where the ink went**, which is the claim a
dictionary cannot make: that a reader *uses* the metrics. The same four
glyphs at the same size, once through `Identity-H` and once through
`Identity-V`, with `-sDEVICE=bbox` printing the box it drew into — so the two
answers are compared without an image, a reference file or a tolerance. Set
across they are wider than tall; set down, taller than wide, and at least as
far down as the three advances between their four origins. A `W2` a reader
ignored would stack them in one place and leave a box one glyph tall.

## Independent confirmation

A one-page PDF was built with `nome.pdfwrite`, showing four glyph ids through
the embedded subset. Then:

* **pypdf** — which is nothing to do with this project — opened it, found the
  font through the page's resource dictionary, and `extract_text()` answered
  **`CDEé`**.
* **Ghostscript** rendered the page and drew **CDEé**.

Two unrelated programs agreeing about the same page, one by reading the text
and one by drawing the glyphs. That is the whole claim of a Type 0 font with
a ToUnicode CMap in one line.

## Four mutations survived the first pass

* **Two of them were about the tag**, and both satisfied every property the
  gate was checking: six uppercase letters, the same for the same subset,
  different for the two subsets it compared. One made the tag depend only on
  the subset's *length*; the other made all six letters the same letter. What
  §9.6.4 actually requires is **collision resistance**, so the gate now asks
  for forty subsets at once and requires forty tags — which twenty-six
  possible values cannot answer.
* **One changed the `W` array's shape without changing its meaning**: a group
  per glyph instead of a group per run. Same widths for the same CIDs,
  different file — and SPEC §7 is about the file, so the gate counts the
  groups against the runs.
* **And one wrote the wrong count in front of a `bfchar` block**, which is
  invisible until there are two blocks, and invisible then too if the reader
  counts the rows instead of believing the number. A CMap operator takes its
  count from the stack; the gate now checks what the file *says* against what
  it holds.

(D388.)

---

# The five page boundaries, and the three nome writes

ISO 32000-1 §14.11.2 and §14.11.3, now in the extract too (pages 634–638).
`bb impose`. The module is `nome.impose`; the sheet it computes is P6.6's, and
this section is the part of it with a PDF in it.

> A PDF page may be prepared either for a **finished medium**, such as a sheet
> of paper, or as part of a prepress process in which the content of the page
> is placed on an **intermediate medium** … the intermediate page may often
> include additional production-related content, such as bleeds or printer
> marks, that falls outside the boundaries of the finished page.

A page and a sheet are different nouns, and the five boxes are where the
difference is written down. nome writes three of them.

* **MediaBox is the sheet** — `the boundaries of the physical medium on which
  the page is to be printed`. Always written; it is the only box with no
  default.
* **BleedBox is the sheet less the mark band** — `the region to which the
  contents of the page shall be clipped when output in a production
  environment`. Written only where there is a band, which is where there are
  marks.
* **TrimBox is the finished page** — `the intended dimensions of the finished
  page after trimming`. Written only where the sheet has exactly one trim
  block.

## And two of them are not written, for the section's own reasons

**No CropBox.** `Unlike the other boxes, the crop box has no defined meaning in
terms of physical page geometry or intended use; it merely imposes clipping on
the page contents.` Its default is the media box, so one written equal to the
media box says nothing — and one written tighter would clip the marks off the
sheet, which is the opposite of why they are there.

**No ArtBox.** `The extent of the page's meaningful content (including
potential white space) as intended by the page's creator.` The creator here is
a stylesheet, and no CSS property says where the art stops.

## A key whose value is its default is a key that says nothing

The section states the defaults as a chain rather than leaving them to taste:
the crop box defaults to the **media box**, and the bleed, trim and art boxes
each default to the **crop box**. So a page with no marks and no bleed has one
rectangle, and nome writes one key. This is the same discipline the image
writer follows for `/BitsPerComponent` on a JPX stream and for `CropBox` on a
page (D658, D665) — and here the specification writes the defaults down, so it
is not even a judgement call.

## A multi-up cut sheet has no trim box

`The intended dimensions of the finished page` is singular. A sheet holding six
pages that will be cut apart has six finished pages, and no rectangle is
theirs: the bounding box of the six contains the waste between them, which is
the one thing a trim box promises is gone. A **folded** imposition is the other
case — `the trim box specifies the positioning of the page's content within the
imposition`, and the block is trimmed as one piece before it is folded — so it
has one.

Its bleed box, though, is still a rectangle and still means something. The
imaged area of a cut sheet is the union of its cells' bleed areas, which is not
a rectangle; the smallest one holding them holds the interior waste too, and
therefore the marks drawn in it. That is not a contradiction: §14.11.3 puts
printer's marks in annotations, `logically separate from the content of the
page itself`, and a bleed box clips content.

## Every layout unit is an exact PDF number

A layout unit is 1/64 of a CSS pixel, a pixel is 3/4 of a point, so a unit is
**3/256 of a point** — and 256 is a power of two, so the decimal expansion
stops: 1/256 is 0.00390625, and 10⁸/256 is 390625, which is where the eight
digits come from. `im-number` writes them and trims the trailing zeros. So a
trim box is the size it was computed to be, with no rounding anywhere on the
way to the medium, and the gate asserts it by parsing every number it writes
back as a rational.

## What Ghostscript is for here

There is no corpus. No browser imposes, no test suite covers `marks`, and a
rendering of a crop mark is a rendering of a line somebody chose the length of
— so the gate's oracle is the two specifications' properties. Except for one
thing, which is measured: Ghostscript reads the boxes. `-dUseTrimBox` and
`-dUseBleedBox` make the raster the size of that box, so a PNG measured in
pixels at 72dpi is an independent reading of the numbers nome wrote, through
nome's own decimal writer. Eighteen renders over six configurations.
