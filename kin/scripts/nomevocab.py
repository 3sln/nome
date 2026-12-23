#!/usr/bin/env python3
"""Regenerate kin/xntable.kin -- nome's own vocabulary, SPEC §12.2's.

    kin/scripts/nomevocab.py > kin/xntable.kin

THE TABLE IS HAND-WRITTEN HERE AND NOT SOMEWHERE ELSE, which is the one way
this generator differs from every other in this directory: `category.py` reads
the UCD and `properties.py` reads mdn/data, because those tables belong to
somebody else. This table is nome's OWN vocabulary -- the names it is adding to
CSS -- so there is no data file to read and the authority is SPEC §12.2. What
the generator buys is the arithmetic: a name written here as a string becomes
an offset, a length and a run of bytes, and a hand-typed offset is a hand-typed
mistake.

THE PDF SPELLINGS ARE CHECKED AGAINST THE SPECIFICATION BY THE GATE. Every
name in the right-hand column below is a key or a value from ISO 32000-1's
Table 28 (the document catalogue) or Table 150 (the viewer preferences
dictionary), both extracted into test/pdf/iso32000-extract.txt -- and
`bb extension` asserts that each one appears there. So a typo in a PDF name is
a gate failure rather than a PDF that one reader ignores.
"""
import sys

# --------------------------------------------------------------- the names
#
# Top-level names, each with what kind of thing it is. SPEC §12.2's list, plus
# the two the ROADMAP names.
AT_RULE, PROPERTY, VALUE = 0, 1, 2
NAMES = [
    ("-nome-pdf", AT_RULE,
     "viewer preferences and the catalogue entries that carry them"),
    ("-nome-inset-inside", PROPERTY,
     "a margin relative to the binding edge"),
    ("-nome-inset-outside", PROPERTY,
     "a margin relative to the edge away from the binding"),
    ("-nome-pdf-role", PROPERTY,
     "the PDF structure type an element is tagged as"),
    ("-nome-caption-page", PROPERTY,
     "which fragments of a broken table draw its caption"),
    ("-nome-hyphenate-patterns", PROPERTY,
     "where the hyphenation patterns for a language come from"),
    ("-nome-column-footnote", VALUE,
     "a `float` value: a footnote at the foot of its column"),
]

# Admission metadata; layout policies for the candidate properties remain separate.
PROPERTIES = {
    "-nome-inset-inside": ("auto", "auto | <length-percentage>"),
    "-nome-inset-outside": ("auto", "auto | <length-percentage>"),
    "-nome-pdf-role": ("auto", "auto | <custom-ident>"),
    # Prince's `caption-page: first | following | all`, plus `auto` (CSS's
    # one caption) as the initial value (B12, SPEC 12.2).
    "-nome-caption-page": ("auto", "auto | first | following | all"),
    "-nome-hyphenate-patterns": ("none", "none | <url>"),
}

# LEGACY -webkit- PROPERTIES nome reads (D1321), after the extensions in the
# table and looked up only by a `-webkit-` name. css-overflow-4 13.2 gives
# `-webkit-line-clamp` its grammar and the Compatibility Standard defines
# `-webkit-box-orient` without publishing one to webref, so its value list is
# the Standard's prose (https://compat.spec.whatwg.org/#propdef--webkit-box-orient).
# Both only act together with `display: -webkit-box`: the Tailwind/Bootstrap
# `line-clamp-N` idiom.
# D1841: `-webkit-box-ordinal-group`, the Standard's mapping to `order` for
# a legacy box's items (https://compat.spec.whatwg.org/#propdef--webkit-box-ordinal-group),
# again with no grammar in webref: CSS Flexible Box Layout's 2009 Working Draft
# section 5 gives `<integer>` with initial 1, and engines take only positive
# ones (Blink parses a positive integer; 0 and negatives are dropped).
LEGACY = {
    "-webkit-box-ordinal-group": ("1", "<integer [1,∞]>"),
    "-webkit-box-orient": ("inline-axis",
                           "horizontal | vertical | inline-axis | block-axis"),
    "-webkit-line-clamp": ("none", "none | <integer>"),
}

# --------------------------------------------- @-nome-pdf and its descriptors
#
# DESCRIPTORS ARE NOT PREFIXED, because the at-rule already is -- the same
# reason `@font-face`'s descriptor is `src` and not `-font-face-src`. A name
# inside a prefixed at-rule cannot collide with anything.
#
# The type is the type ISO 32000-1 gives the entry: a name, a boolean or an
# integer. `catalog` says which dictionary the entry belongs to -- the document
# catalogue (Table 28) or the viewer preferences dictionary (Table 150) -- and
# is a fact about where the writer puts it, not about the value.
NAME, BOOLEAN, INTEGER = 0, 1, 2
CATALOG, VIEWER = 1, 0
DESCRIPTORS = [
    ("page-layout", "PageLayout", NAME, CATALOG, [
        ("single-page", "SinglePage"),
        ("one-column", "OneColumn"),
        ("two-column-left", "TwoColumnLeft"),
        ("two-column-right", "TwoColumnRight"),
        ("two-page-left", "TwoPageLeft"),
        ("two-page-right", "TwoPageRight")]),
    ("page-mode", "PageMode", NAME, CATALOG, [
        ("use-none", "UseNone"),
        ("use-outlines", "UseOutlines"),
        ("use-thumbs", "UseThumbs"),
        ("full-screen", "FullScreen"),
        ("use-oc", "UseOC"),
        ("use-attachments", "UseAttachments")]),
    # Table 150's own list for this one is FOUR values and not PageMode's six:
    # a page mode to return to out of full screen cannot be full screen, and
    # the attachments panel is not offered.
    ("non-full-screen-page-mode", "NonFullScreenPageMode", NAME, VIEWER, [
        ("use-none", "UseNone"),
        ("use-outlines", "UseOutlines"),
        ("use-thumbs", "UseThumbs"),
        ("use-oc", "UseOC")]),
    ("direction", "Direction", NAME, VIEWER, [
        ("ltr", "L2R"),
        ("rtl", "R2L")]),
    ("display-doc-title", "DisplayDocTitle", BOOLEAN, VIEWER, []),
    ("duplex", "Duplex", NAME, VIEWER, [
        ("simplex", "Simplex"),
        ("flip-short-edge", "DuplexFlipShortEdge"),
        ("flip-long-edge", "DuplexFlipLongEdge")]),
    ("print-scaling", "PrintScaling", NAME, VIEWER, [
        ("none", "None"),
        ("app-default", "AppDefault")]),
    ("pick-tray-by-size", "PickTrayByPDFSize", BOOLEAN, VIEWER, []),
    ("num-copies", "NumCopies", INTEGER, VIEWER, []),
    ("hide-toolbar", "HideToolbar", BOOLEAN, VIEWER, []),
    ("hide-menubar", "HideMenubar", BOOLEAN, VIEWER, []),
    ("hide-window-ui", "HideWindowUI", BOOLEAN, VIEWER, []),
    ("fit-window", "FitWindow", BOOLEAN, VIEWER, []),
    ("center-window", "CenterWindow", BOOLEAN, VIEWER, []),
]


class Arena:
    """One run of bytes for every string in the file, interned."""

    def __init__(self):
        self.bytes = []
        self.at = {}

    def add(self, s):
        if s in self.at:
            return self.at[s], len(s)
        off = len(self.bytes)
        self.bytes.extend(s.encode("ascii"))
        self.at[s] = off
        return off, len(s)


def rows(arena):
    names = [(arena.add(n), kind, note) for n, kind, note in NAMES]
    descr, values = [], []
    for css, pdf, typ, cat, vs in DESCRIPTORS:
        first = len(values)
        for vcss, vpdf in vs:
            values.append((arena.add(vcss), arena.add(vpdf), vcss, vpdf))
        descr.append((arena.add(css), arena.add(pdf), typ, cat, first,
                      len(vs), css, pdf))
    return names, descr, values


def main():
    arena = Arena()
    names, descr, values = rows(arena)
    out = []
    w = out.append
    w(";; nome's own vocabulary -- the names SPEC §12.2 adds to CSS, and the")
    w(";; ISO 32000-1 entries `@-nome-pdf` writes.")
    w(";;")
    w(";; Generated by `kin/scripts/nomevocab.py` and committed. The table is")
    w(";; hand-written IN THE GENERATOR, which is where this differs from")
    w(";; `uctable` and `props`: those read somebody else's data file, and this")
    w(";; is nome's own vocabulary, so the authority is SPEC §12.2 and what the")
    w(";; generator buys is the arithmetic -- a name written as a string")
    w(";; becomes an offset and a length, and a hand-typed offset is a")
    w(";; hand-typed mistake.")
    w(";;")
    w(";; THE LOGIC IS `nome.extension`'s. This is four flat arrays: the bytes")
    w(";; of every name, the top-level names, `@-nome-pdf`'s descriptors, and")
    w(";; their values.")
    w("(ns nome.xntable")
    w("  (:require [nome.lang :refer [I32]]")
    w("            [kin.lang :refer [defdata]]))")
    w("")
    w(";; Every name in the file, back to back and interned.")
    w("(defdata ^:pub arena")
    w("  :emitter kin.lang/flat-array")
    w("  :stride 1")
    w("  :data [" + "\n         ".join(
        " ".join(str(b) for b in arena.bytes[i:i + 16])
        for i in range(0, len(arena.bytes), 16)) + "]")
    w("  :accessors {^I32 xt-arena-len [^I32 ignored]")
    w("              ^I32 xt-arena-at [^I32 ignored ^I32 i ^I32 f]})")
    w("")
    w(";; The top-level names: offset, length, kind. Kind 0 is an at-rule, 1 a")
    w(";; property, 2 a value.")
    w("(defdata ^:pub names")
    w("  :emitter kin.lang/flat-array")
    w("  :stride 3")
    data = []
    for (off, span), kind, note in names:
        data.append("         %d %d %d  ;; %s -- %s" % (
            off, span, kind, arena_text(arena, off, span), note))
    w("  :data [" + "\n".join(data).lstrip() + "\n         ]")
    w("  :accessors {^I32 xt-names [^I32 ignored]")
    w("              ^I32 xt-name [^I32 ignored ^I32 i ^I32 f]})")
    w("")
    w(";; `@-nome-pdf`'s descriptors: the CSS name's offset and length, the PDF")
    w(";; key's offset and length, the type (0 a name, 1 a boolean, 2 an")
    w(";; integer), the dictionary (1 the catalogue, 0 the viewer preferences),")
    w(";; and the first value row and how many.")
    w("(defdata ^:pub descriptors")
    w("  :emitter kin.lang/flat-array")
    w("  :stride 8")
    data = []
    for (coff, cspan), (poff, pspan), typ, cat, first, count, css, pdf in descr:
        data.append("         %d %d %d %d %d %d %d %d  ;; %s -> /%s" % (
            coff, cspan, poff, pspan, typ, cat, first, count, css, pdf))
    w("  :data [" + "\n".join(data).lstrip() + "\n         ]")
    w("  :accessors {^I32 xt-descriptors [^I32 ignored]")
    w("              ^I32 xt-descriptor [^I32 ignored ^I32 i ^I32 f]})")
    w("")
    w(";; Their values: the CSS name's offset and length, the PDF name's.")
    w("(defdata ^:pub values")
    w("  :emitter kin.lang/flat-array")
    w("  :stride 4")
    data = []
    for (coff, cspan), (poff, pspan), css, pdf in values:
        data.append("         %d %d %d %d  ;; %s -> /%s" % (
            coff, cspan, poff, pspan, css, pdf))
    w("  :data [" + "\n".join(data).lstrip() + "\n         ]")
    w("  :accessors {^I32 xt-values [^I32 ignored]")
    w("              ^I32 xt-value [^I32 ignored ^I32 i ^I32 f]})")
    print("\n".join(out))
    return 0


def arena_text(arena, off, span):
    return bytes(arena.bytes[off:off + span]).decode("ascii")


if __name__ == "__main__":
    sys.exit(main())
