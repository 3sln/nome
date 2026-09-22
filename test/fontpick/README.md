# Which face does an element get?

    @font-face { font-family: Acme; font-weight: 100 900 }
    p { font-family: "Acme", Helvetica, sans-serif }

`bb fontmatch` asks which of a set of candidates answers a request. This asks
the question in front of that one: which candidates there *are*, given what
the element's `font-family` names and what the document declared.

`bb fontpick` exits non-zero on any failure. 24 cases, in `fontpick.json`.

## A family list is a fallback, not a pool

The list is tried **in order**, and the first family that yields a face wins —
however bad that face is. `Helvetica` at weight 900 beats nothing in `Acme`,
but an `Acme` at weight 100 beats `Helvetica` at 900, because the three sorts
run *inside* one family and never across two.

This is the one rule where a plausible wrong implementation gives the right
answer nearly always. Pool every family's faces and sort once and you get the
same answer whenever the first family happens to hold the best face — which is
most documents. It differs exactly where the author wrote a fallback, which is
the only place the list means anything. Two rows in the corpus are built so
the two disagree: the perfect weight match sits in the *second* family, and a
pool answers with it.

## Coverage joins the family in choosing the set

Fonts 4 §5.2 asks for the faces in that family whose `unicode-range` contains
the character being rendered, so the candidate set is narrowed by **both** at
once. A family every one of whose faces lacks the character is a family this
falls *through*, exactly as if it had not been declared — which is what makes
a fallback list work for a document that mixes scripts.

Inside a family it is the same predicate `bb fontmatch` gates: a face that
cannot draw the character is not a candidate, so the sorts never compare it
against one that can.

## A name is code points, not bytes

Compared **decoded**, so `\41 cme` is `Acme`, and **ASCII-folded**, because
CSS family names are ASCII case-insensitive and nothing wider. A face
canonicalises its name *once*, when the font set is built; an element's entry
is canonicalised per lookup. It is the same `fp-canon` both times, so the two
sides cannot disagree about what a name is.

**Two spellings, and they do not mix.** A single string, or a run of
identifiers joined by one space however many were written between them —
`Times  New   Roman` and `Times New Roman` are the same family, and a
comparison over raw bytes would say they are not. A string beside an
identifier is neither spelling and is refused; that is the grammar, not a
convenience.

## `serif` and `"serif"` are not the same thing

Unquoted, it is a **generic family** — a request for whatever the system calls
a serif face — and nome has no system font source, so it names nothing here.
Quoted, it is an ordinary family name, and a `@font-face` may well have
declared it.

Recognising the thirteen generics is therefore not decoration. Without it an
unquoted `serif` would be compared against face names and would match a face a
page had declared under that name — a face the author never asked for. They
are told apart by length and first four code points, `fontface/spelled`'s
trick, because `ui-serif` and `ui-sans-serif` share four code points and
differ in length while `serif` and `emoji` share a length and differ in the
first.

A generic is **skipped**, not failed: the family after it is still tried. And
a generic keyword with a word after it is a two-word family name, not a
generic — `sans-serif x` names a family.

**Two guards keep a quoted name from being read as a generic**, and which one
carries the weight was measured rather than assumed. `generic-is` reads the
*raw* span, so a string arrives with its quotes on and cannot spell a generic;
`only-ident` separately refuses anything that is not a bare identifier.
Dropping the quotes costs two rows, dropping the identifier check costs
*none*, and dropping both costs three. So the identifier check is worth
exactly the one row it catches after the other guard has gone — which is what
a second guard is for, and why it stays rather than being deleted as dead. A
later `generic-is` that stripped quotes to match `push-text` would make it the
only guard.

## The mutations

Nine against the module, eight red: the list read as a pool rather than a
fallback (22 of 24), a generic treated as an ordinary name (7), names compared
with case (22), identifiers run together with no space (23), a string beside
an identifier accepted (22), a string keeping its quotes (22), coverage not
asked about (21), and a comma not ending an entry (19).

The ninth is the guard above. The mutation written for it — making
`only-ident` return its sentinel one step later — turned out not to express
the fault at all: it made the function read a token index of −1, which spells
no generic either, so the engine behaved as before. A green row there was the
*mutation* being weak, not the corpus being thin, which is why it was replaced
by the two that isolate each guard.

## What it does not cover

- **Anything that supplies a generic family.** nome has no system font source,
  so every generic resolves to no face. The same stated gap `local()` has, for
  the same reason.
- **`\` followed by a newline inside a quoted name**, which is a string-only
  continuation that `name-cp` does not know about. Every other escape decodes.
- **The tie-break between two faces of one family that the sorts cannot
  separate.** Fonts 4 says the last `@font-face` wins; `fm-pick` takes the
  first of equals and says so, and arranging the order is the caller's — see
  `test/fontmatch/README.md`.
- **The host.** Nothing yet asks this question per element while laying a line
  out; that is stage 2's, and the face a `Document` hands back waits for it.
