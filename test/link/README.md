# Where a link's annotations are

`rects.txt` is sixteen `/Link` annotations from ten pages, and where Chrome
put them when it printed. Written offline by `kin/scripts/linkcorpus.py`; SPEC
§9.3 keeps Chromium out of the runtime, so the file is committed and `bb link`
never looks for a browser. The specification is ISO 32000-1 §12.5.

## A link is an annotation and not paint

It lives in the page's `/Annots` array with a `/Rect` and either an `/A`
action or a `/Dest`. **Nothing about it appears in a content stream** — a
reader takes it out of the file whole, and this is the one part of a page
whose test has nothing to do with what the page looks like.

Which also makes it an exact oracle: the rectangles are numbers, not
measurements of something drawn.

## One link is several annotations

The corpus says this twice, and the second time is the interesting one:

* **`wrapped`** — an `<a>` spanning four lines prints as **four** `/Link`
  entries, not one rectangle round the lot.
* **`nested-inline`** — an `<a>` that does *not* wrap at all, but contains a
  `<b>`, prints as **three**, all on the same line, and they **touch
  exactly** (the first ends where the second begins).

So the rule is not "one per line". It is **one per fragment**, and a nested
element splits the fragment without any wrapping at all. What gets a rectangle
is what layout produced, not what the source said — which is why the module
takes fragments rather than an element, and why it merges nothing. Two
fragments that happen to abut are still two annotations; merging them would be
a guess about what the author meant, and an annotation costs a reader nothing.

## A destination needs the same document *and* somewhere to land

Both halves are needed, and the corpus shows why with two cases that each have
only one of them:

* **`href=""`** resolves to the document's own address — the same document —
  and Chrome writes it as a **URI action**. There is no fragment to go to, and
  following it means loading the page again from the top, which is not what a
  destination does.
* **`https://example.com/i?q=1#frag`** *has* a fragment but is another
  document, so it stays a **URI** with the fragment on the end for whatever
  opens it.

Only `#target` — same document, and somewhere in it — becomes a `/Dest`.

**The document's own URL is not in the committed file.** It is wherever the
page was written, which is a temporary directory on this machine and somewhere
else on the next; the case records `<document>` instead. What matters is that
Chrome makes it a URI action rather than a destination, and that survives the
substitution.

## The file measures y upwards

Everything else in the engine puts the origin at the top left of the page and
counts down, because that is what CSS does. A PDF puts it at the bottom left
and counts up. **The flip is the whole of the arithmetic in this module**, and
it is in one place so that the writer never does it a second time and
differently.

The gate is built so that it actually gets exercised: `rects.txt` holds every
rectangle in *nome's* frame, because the corpus reader flipped Chrome's
`/Rect` on the way in — and the gate flips back through `lk-flip` on the way
out, so the comparison is made in the file's own frame. A gate that compared
the file's numbers directly would never touch the one piece of arithmetic
there is. Sixteen annotations, **zero difference**: it is subtraction, and it
should be exact.

## What a browser cannot be asked

* **A rectangle measured from its far corner.** §12.5.2 wants *"the lower-left
  x, lower-left y, upper-right x, and upper-right y"*, so a fragment with a
  negative width names the same rectangle as one without. No browser will ever
  hand over a negative width, which is exactly why the module has to decide
  what one means.
* **That the flip is its own inverse** — the property that makes it safe for a
  writer to do it once and a reader to undo it.
* **A tape that is not a whole number of fragments**, which is not read past
  its end.

## What the mutations found

Twelve, ten caught. The spread is worth reading: the three that break the flip
take the gate from 30 assertions to 10, because every corpus rectangle depends
on it, while the normalisation and stride mutations take out **exactly one**
assertion each — the laws written for cases no browser will ever produce. Both
kinds are needed, and only a mutation pass shows which assertions carry which
weight.

One survivor was a real gap: the normalisation law exercised the single flip
but not the list form, so a run of fragments could have gone unnormalised.
Fixed by measuring half the fragments in that law from their far corner —
normalising is the same code path's business, not a second one's.

**The other survivor stays, and the law was rewritten to say why.** Swapping
the values of the two target constants is invisible to every law here, because
every law names them symbolically. That is correct: their numeric values are
an arbitrary internal choice that nothing outside the module reads as numbers,
so asserting *"dest is one"* would freeze a decision into the gate rather than
record a fact about the world. What the constants actually promise is that
**the two kinds are two**, and that is what is now asserted.

## What is not here

* **Finding the fragments**, which is layout's: this module takes them.
* **Writing the dictionary**, which is `nome.pdfwrite`'s — `/Subtype /Link`,
  the `/A` or `/Dest`, and the `/Border [0 0 0]` every case in the corpus
  carries.
* **Named destinations and the `/Dests` tree**, which is P5.12's neighbourhood
  and wants the page a target landed on.
* **`/Annots` for anything else** — form fields, popups, media. A print engine
  meets links first.

(D419.)
