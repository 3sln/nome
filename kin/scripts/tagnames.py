#!/usr/bin/env python3
"""Regenerate kin/tags.kin -- the element names tree construction names.

    kin/scripts/tagnames.py test/ua/rendering.html \
        test/boxtree/css-display-3.html > kin/tags.kin

Every name the WHATWG tree construction algorithm mentions by name, which is
what makes interning worth it: once a name is an id, every one of the spec's
hundred "if the current node is a `td`, `th` or `tr`" checks is an integer
comparison instead of a string one.
"""
import html
import re
import sys

# The special category (spec 13.2.4.2), the formatting elements, and every
# other name the algorithm tests for.
NAMES = """
a abbr address annotation-xml applet area article aside audio
b base basefont bgsound big blockquote body br button
canvas caption center code col colgroup
dd desc details dialog dir div dl dt
em embed
fieldset figcaption figure font footer foreignobject form frame frameset
h1 h2 h3 h4 h5 h6 head header hgroup hr html
i iframe image img input isindex
keygen
li link listing
main malignmark marquee math menu meta mglyph mi mn mo ms mtext
nav nobr noembed noframes noscript
object ol optgroup option output
p param plaintext pre
rb rp rt rtc ruby
s script search section select selectedcontent slot small source span strike strong style sub summary sup svg
table tbody td template textarea tfoot th thead title tr track tt
u ul
var video
wbr
xmp
altglyph altglyphdef altglyphitem animatecolor animatemotion animatetransform
clippath feblend fecolormatrix fecomponenttransfer fecomposite feconvolvematrix
fediffuselighting fedisplacementmap fedistantlight fedropshadow feflood fefunca
fefuncb fefuncg fefuncr fegaussianblur feimage femerge femergenode
femorphology feoffset fepointlight fespecularlighting fespotlight fetile
feturbulence glyphref lineargradient radialgradient textpath
""".split()

# SVG is case-sensitive and HTML tokenizes lowercase, so the parser puts the
# case back. The spec carries this table by name; here it is carried by id.
SVG_CASE = {
    "altglyph": "altGlyph", "altglyphdef": "altGlyphDef",
    "altglyphitem": "altGlyphItem", "animatecolor": "animateColor",
    "animatemotion": "animateMotion", "animatetransform": "animateTransform",
    "clippath": "clipPath", "feblend": "feBlend",
    "fecolormatrix": "feColorMatrix",
    "fecomponenttransfer": "feComponentTransfer",
    "fecomposite": "feComposite", "feconvolvematrix": "feConvolveMatrix",
    "fediffuselighting": "feDiffuseLighting",
    "fedisplacementmap": "feDisplacementMap",
    "fedistantlight": "feDistantLight", "fedropshadow": "feDropShadow",
    "feflood": "feFlood", "fefunca": "feFuncA", "fefuncb": "feFuncB",
    "fefuncg": "feFuncG", "fefuncr": "feFuncR",
    "fegaussianblur": "feGaussianBlur", "feimage": "feImage",
    "femerge": "feMerge", "femergenode": "feMergeNode",
    "femorphology": "feMorphology", "feoffset": "feOffset",
    "fepointlight": "fePointLight",
    "fespecularlighting": "feSpecularLighting", "fespotlight": "feSpotLight",
    "fetile": "feTile", "feturbulence": "feTurbulence",
    "foreignobject": "foreignObject", "glyphref": "glyphRef",
    "lineargradient": "linearGradient", "radialgradient": "radialGradient",
    "textpath": "textPath",
}

names = sorted(set(NAMES))
assert len(names) == len(NAMES), "duplicate in the list"

# The categories the algorithm tests. A name's flags are looked up by the same
# id its name is, so every "is this special?" is one array read.
# The "special" category, the HTML ones ONLY -- like `SCOPE`, and for the same
# reason: the spec's list is namespace-qualified. An HTML `<desc>` is an
# ordinary element and an SVG one is special, and `title` is special in both.
# The MathML and SVG halves are read off `MATHML_TEXT` and `HTML_POINT` by
# `special-el`.
SPECIAL = set("""
address applet area article aside base basefont bgsound blockquote body br
button caption center col colgroup dd details dir div dl dt embed fieldset
figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header
hgroup hr html iframe img input keygen li link listing main marquee menu meta
nav noembed noframes noscript object ol p param plaintext pre script search
section source style summary table tbody td template textarea tfoot th
thead title tr track ul wbr xmp
""".split())

FORMATTING = set("a b big code em font i nobr s small strike strong tt u".split())

# "Has an element in scope" stops at these -- the HTML ones ONLY. The MathML
# and SVG scoping elements are the integration points and are carried by
# `MATHML_TEXT` and `HTML_POINT`, because scope is NAMESPACE-AWARE: an HTML
# `<title>` stops nothing and an SVG one stops everything. The two lists were
# one until the SVG corpus asked for `<svg><tr><td><title><tr>`, where the
# SVG `title` is an HTML integration point and the `tr` inside it has no HTML
# `td` in table scope -- so it is ignored rather than closing a cell.
SCOPE = set("""
applet caption html table td th marquee object template
""".split())

VOID = set("""
area base basefont bgsound br col embed frame hr img input keygen link meta
param source track wbr
""".split())

IMPLIED = set("dd dt li optgroup option p rb rp rt rtc".split())

# NOTE: `select` is deliberately NOT special. The "in select" and "in select
# in table" insertion modes were removed from the spec -- the current list of
# insertion modes has neither -- and with them went select's special status,
# so it no longer stops the adoption agency or an implied-end-tag search.

# THE START TAGS THAT CLOSE AN OPEN PARAGRAPH, which is a much shorter list
# than "special". `<noscript>` is special and does not close one; `<div>` is
# special and does. Reading the two as the same list puts a `<noscript>` after
# the paragraph it was written inside.
CLOSES_P = set("""
address article aside blockquote center details dialog dir div dl fieldset
figcaption figure footer header hgroup main menu nav ol p search section
summary ul h1 h2 h3 h4 h5 h6 pre listing form plaintext table hr xmp
li dd dt
""".split())

# The start tags that BREAK OUT of foreign content: seeing one inside an <svg>
# or a <math> pops back to HTML rather than nesting. `font` is conditional on
# its attributes and is handled in the source.
BREAKOUT = set("""
b big blockquote body br center code dd div dl dt em embed h1 h2 h3 h4 h5 h6
head hr i img li listing menu meta nobr ol p pre ruby s small span strong
strike sub sup table tt u ul var
""".split())

# Where HTML resumes inside foreign content.
MATHML_TEXT = set("mi mo mn ms mtext".split())
HTML_POINT = set("foreignobject desc title annotation-xml".split())

# THE ELEMENTS THAT MAY HOST A SHADOW ROOT, from DOM's attachShadow. Anything
# else throws, and the HTML parser catches that and leaves an ordinary
# `<template>` behind -- which is why `<template shadowrootmode>` at the top of
# a document stays a template: its host would be the `<head>`.
#
# Custom elements may host one too, and are not a closed list: a name with a
# hyphen in it is one, which `nome.tree` checks directly.
SHADOW_HOST = set("""
article aside blockquote body div footer h1 h2 h3 h4 h5 h6 header main nav p
section span
""".split())


def flags(n):
    f = 0
    if n in SPECIAL: f |= 1
    if n in FORMATTING: f |= 2
    if n in SCOPE: f |= 4
    if n in VOID: f |= 8
    if n in IMPLIED: f |= 16
    if n in BREAKOUT: f |= 32
    if n in MATHML_TEXT: f |= 64
    if n in HTML_POINT: f |= 128
    if n in CLOSES_P: f |= 256
    if n in SHADOW_HOST: f |= 512
    return f

for group in (SPECIAL, FORMATTING, SCOPE, VOID, IMPLIED, BREAKOUT,
              MATHML_TEXT, HTML_POINT, CLOSES_P, SHADOW_HOST,
              set(SVG_CASE)):
    missing = group - set(names)
    assert not missing, f"not in the name list: {sorted(missing)}"

blob, rows = [], []
for n in names:
    rows.append((len(blob), len(n)))
    blob.extend(n.encode("ascii"))

svgblob, svgrows = [], []
for n in names:
    adj = SVG_CASE.get(n)
    if adj is None:
        svgrows.append((0, 0))
    else:
        svgrows.append((len(svgblob), len(adj)))
        svgblob.extend(adj.encode("ascii"))
if not svgblob:
    svgblob = [0]


# Foreign attribute names whose case the parser puts back. All of them are
# case-only changes, which is what lets the arena run be rewritten in place --
# the lowercase and the adjusted spelling are always the same length.
ATTR_CASE = """
attributeName attributeType baseFrequency baseProfile calcMode clipPathUnits
diffuseConstant edgeMode filterUnits glyphRef gradientTransform gradientUnits
kernelMatrix kernelUnitLength keyPoints keySplines keyTimes lengthAdjust
limitingConeAngle markerHeight markerUnits markerWidth maskContentUnits
maskUnits numOctaves pathLength patternContentUnits patternTransform
patternUnits pointsAtX pointsAtY pointsAtZ preserveAlpha preserveAspectRatio
primitiveUnits refX refY repeatCount repeatDur requiredExtensions
requiredFeatures specularConstant specularExponent spreadMethod startOffset
stdDeviation stitchTiles surfaceScale systemLanguage tableValues targetX
targetY textLength viewBox viewTarget xChannelSelector yChannelSelector
zoomAndPan definitionURL
""".split()
ATTR_CASE.sort(key=str.lower)
assert all(len(a) == len(a.lower()) for a in ATTR_CASE)

# The declarative shadow root attributes. A literal comparison would be six
# hand-written byte sequences in the parser; a table is six rows here.
SHADOW_ATTRS = [
    "shadowrootmode", "shadowrootdelegatesfocus", "shadowrootserializable",
    "shadowrootclonable", "shadowrootslotassignment",
    "shadowrootcustomelementregistry",
]

# The two attributes HTML's heading level reads. A table for the same reason
# the six above are a table, and for one more: they are 13 and 12 bytes, and
# the literal comparison every other attribute name in this project uses
# takes eight.
HEADING_ATTRS = ["headingoffset", "headingreset"]

shblob, shrows = [], []
for a in SHADOW_ATTRS:
    shrows.append((len(shblob), len(a)))
    shblob.extend(a.encode("ascii"))

hdblob, hdrows = [], []
for a in HEADING_ATTRS:
    hdrows.append((len(hdblob), len(a)))
    hdblob.extend(a.encode("ascii"))

attrblob, attrrows = [], []
for a in ATTR_CASE:
    attrrows.append((len(attrblob), len(a)))
    attrblob.extend(a.encode("ascii"))


# ------------------------------------------------------------ the doctype
#
# QUIRKS MODE IS A TABLE OF DEAD DTDs, and it is in this file because it is
# the same kind of thing as the element names: a closed list of strings the
# parser compares against, which is a table here and an integer comparison
# there. The spec's own list, extracted rather than typed.
#
# Only full quirks changes what the PARSER does -- a `<table>` does not close
# an open `<p>` there, which is why `<p><table></p>` nests in a document with
# no doctype. Limited quirks changes only how a box is measured, so nome
# records it and nothing reads it yet.
#
# The two `HTML 4.01` prefixes are in BOTH lists and the system identifier
# decides between them: missing or empty is full quirks, present is limited.
# That is one row with a kind of its own rather than two rows that disagree.
QUIRKS_PUBLIC_EXACT = [
    '-//W3O//DTD W3 HTML Strict 3.0//EN//',
    '-/W3C/DTD HTML 4.0 Transitional/EN',
    'HTML',
]
QUIRKS_SYSTEM_EXACT = [
    'http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd',
]
QUIRKS_PUBLIC_PREFIX = [
    '+//Silmaril//dtd html Pro v0r11 19970101//',
    '-//AS//DTD HTML 3.0 asWedit + extensions//',
    '-//AdvaSoft Ltd//DTD HTML 3.0 asWedit + extensions//',
    '-//IETF//DTD HTML 2.0 Level 1//',
    '-//IETF//DTD HTML 2.0 Level 2//',
    '-//IETF//DTD HTML 2.0 Strict Level 1//',
    '-//IETF//DTD HTML 2.0 Strict Level 2//',
    '-//IETF//DTD HTML 2.0 Strict//',
    '-//IETF//DTD HTML 2.0//',
    '-//IETF//DTD HTML 2.1E//',
    '-//IETF//DTD HTML 3.0//',
    '-//IETF//DTD HTML 3.2 Final//',
    '-//IETF//DTD HTML 3.2//',
    '-//IETF//DTD HTML 3//',
    '-//IETF//DTD HTML Level 0//',
    '-//IETF//DTD HTML Level 1//',
    '-//IETF//DTD HTML Level 2//',
    '-//IETF//DTD HTML Level 3//',
    '-//IETF//DTD HTML Strict Level 0//',
    '-//IETF//DTD HTML Strict Level 1//',
    '-//IETF//DTD HTML Strict Level 2//',
    '-//IETF//DTD HTML Strict Level 3//',
    '-//IETF//DTD HTML Strict//',
    '-//IETF//DTD HTML//',
    '-//Metrius//DTD Metrius Presentational//',
    '-//Microsoft//DTD Internet Explorer 2.0 HTML Strict//',
    '-//Microsoft//DTD Internet Explorer 2.0 HTML//',
    '-//Microsoft//DTD Internet Explorer 2.0 Tables//',
    '-//Microsoft//DTD Internet Explorer 3.0 HTML Strict//',
    '-//Microsoft//DTD Internet Explorer 3.0 HTML//',
    '-//Microsoft//DTD Internet Explorer 3.0 Tables//',
    '-//Netscape Comm. Corp.//DTD HTML//',
    '-//Netscape Comm. Corp.//DTD Strict HTML//',
    "-//O'Reilly and Associates//DTD HTML 2.0//",
    "-//O'Reilly and Associates//DTD HTML Extended 1.0//",
    "-//O'Reilly and Associates//DTD HTML Extended Relaxed 1.0//",
    '-//SQ//DTD HTML 2.0 HoTMetaL + extensions//',
    '-//SoftQuad Software//DTD HoTMetaL PRO 6.0::19990601::extensions to HTML 4.0//',
    '-//SoftQuad//DTD HoTMetaL PRO 4.0::19971010::extensions to HTML 4.0//',
    '-//Spyglass//DTD HTML 2.0 Extended//',
    '-//Sun Microsystems Corp.//DTD HotJava HTML//',
    '-//Sun Microsystems Corp.//DTD HotJava Strict HTML//',
    '-//W3C//DTD HTML 3 1995-03-24//',
    '-//W3C//DTD HTML 3.2 Draft//',
    '-//W3C//DTD HTML 3.2 Final//',
    '-//W3C//DTD HTML 3.2//',
    '-//W3C//DTD HTML 3.2S Draft//',
    '-//W3C//DTD HTML 4.0 Frameset//',
    '-//W3C//DTD HTML 4.0 Transitional//',
    '-//W3C//DTD HTML Experimental 19960712//',
    '-//W3C//DTD HTML Experimental 970421//',
    '-//W3C//DTD W3 HTML//',
    '-//W3O//DTD W3 HTML 3.0//',
    '-//WebTechs//DTD Mozilla HTML 2.0//',
    '-//WebTechs//DTD Mozilla HTML//',
]
QUIRKS_PUBLIC_PREFIX_NO_SYSTEM = [
    '-//W3C//DTD HTML 4.01 Frameset//',
    '-//W3C//DTD HTML 4.01 Transitional//',
]
LIMITED_PUBLIC_PREFIX = [
    '-//W3C//DTD XHTML 1.0 Frameset//',
    '-//W3C//DTD XHTML 1.0 Transitional//',
]

DT_PREFIX_QUIRKS = 1
DT_EXACT_QUIRKS = 2
DT_PREFIX_QUIRKS_OR_LIMITED = 3
DT_PREFIX_LIMITED = 4
DT_SYSTEM_EXACT_QUIRKS = 5

DT_ROWS = ([(v, DT_EXACT_QUIRKS) for v in QUIRKS_PUBLIC_EXACT]
           + [(v, DT_PREFIX_QUIRKS) for v in QUIRKS_PUBLIC_PREFIX]
           + [(v, DT_PREFIX_QUIRKS_OR_LIMITED)
              for v in QUIRKS_PUBLIC_PREFIX_NO_SYSTEM]
           + [(v, DT_PREFIX_LIMITED) for v in LIMITED_PUBLIC_PREFIX]
           + [(v, DT_SYSTEM_EXACT_QUIRKS) for v in QUIRKS_SYSTEM_EXACT])

dtblob, dtrows = [], []
for v, kind in DT_ROWS:
    low = v.lower()
    assert low.isascii(), v
    dtrows.append((len(dtblob), len(low), kind))
    dtblob.extend(low.encode("ascii"))


# ------------------------------------------- the names a custom element may
#                                              not take
#
# HTML's `valid custom element name` production excludes eight names outright,
# and they are here for D172's reason: this file is where nome keeps a CLOSED
# SET OF ELEMENT NAMES it compares against, and a closed set is a table here
# rather than eight literals somewhere else.
#
# They are NOT parser names and are deliberately not in `NAMES`. Only one of
# them -- `annotation-xml` -- is an element the tree builder tests for; the
# other seven are SVG and MathML names the parser never has to recognise. What
# they are for is `:defined`: `<font-face>` contains a dash and is not a custom
# element, so it is defined and `<x-card>` is not.
RESERVED = """
annotation-xml color-profile font-face font-face-format font-face-name
font-face-src font-face-uri missing-glyph
""".split()
RESERVED.sort()

resblob, resrows = [], []
for n in RESERVED:
    resrows.append((len(resblob), len(n)))
    resblob.extend(n.encode("ascii"))


# ------------------------------------------------- the unusual elements
#
# CSS Display 3 Appendix B lists the HTML elements whose rendering is not
# entirely controlled by CSS, and HTML 15.4 lists the subset that can be
# REPLACED elements. Both are read off the vendored specs, for D229's reason:
# a list typed alongside the implementation is a list that agrees with the
# implementation.
#
# THEY ARE NOT PARSER NAMES, like `RESERVED` above and for the same reason --
# `meter` and `progress` are not names tree construction tests for, so they
# have no id in `NAMES` and a table keyed by id could not hold them. This is
# a table keyed by NAME, and the box tree's host asks it once per element,
# which is the cost `tag-id` already pays while parsing.
UN_NONE, UN_UNUSUAL, UN_REPLACED = 0, 1, 2


def unusual_lists(render_path, display_path):
    render = open(render_path, encoding="utf-8").read()
    display = open(display_path, encoding="utf-8").read()

    def flat_text(s):
        return re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", s)))

    # HTML 15.4: "The following elements can be replaced elements: audio,
    # canvas, embed, iframe, img, input, object, and video."
    t = flat_text(render)
    m = re.search(r"can be replaced elements\s*:\s*([^.]*)\.", t)
    if m is None:
        sys.exit("tagnames: HTML 15.4 does not name the replaced elements")
    replaced = [w for w in re.split(r"[,\s]+", m.group(1))
                if w and w != "and"]

    # Display 3 Appendix B's first row: the element names, then the effect.
    d = flat_text(display[display.index('id="unbox"'):])
    m = re.search(r"HTML Elements\s+(.*?)\s+display: contents computes to", d)
    if m is None:
        sys.exit("tagnames: Display 3 Appendix B has no HTML element row")
    unusual = m.group(1).split()

    if not set(replaced) <= set(unusual):
        sys.exit("tagnames: a replaced element is not in Appendix B's row: "
                 + " ".join(sorted(set(replaced) - set(unusual))))
    return replaced, unusual


REPLACED, UNUSUAL = unusual_lists(sys.argv[1], sys.argv[2])
UN_KIND = {n: UN_UNUSUAL for n in UNUSUAL}
for n in REPLACED:
    UN_KIND[n] = UN_REPLACED

unblob, unrows = [], []
for n in sorted(UN_KIND):
    unrows.append((len(unblob), len(n), UN_KIND[n]))
    unblob.extend(n.encode("ascii"))


def flat(xs, per=16, ind="         "):
    out = [ind + " ".join(str(x) for x in xs[i:i + per])
           for i in range(0, len(xs), per)]
    return "\n".join(out)[len(ind):]


def slug(n):
    return n.replace("-", "-")


print(f''';; The element names tree construction names -- all {len(names)} of them.
;;
;; Generated by `kin/scripts/tagnames.py`. Committed like every other generated
;; file here.
;;
;; INTERNING IS THE WHOLE POINT. The spec tests element names constantly -- "if
;; the current node is a `td`, `th` or `tr`", a hundred times over -- and a
;; parser that compared strings for each would spend its life in `memcmp`. A
;; name resolved ONCE at element creation makes every one of those an integer
;; comparison, and makes the checks readable besides: `(== tag (tag-td))`.
;;
;; A name that is not here is not a mistake, it is a CUSTOM ELEMENT, and gets
;; the id -1. Tree construction treats -1 as "ordinary": not special, not
;; formatting, not scoped. Which is exactly right -- the spec's lists are
;; closed, and anything outside them behaves like a `<span>`.
;;
;; Sorted by name, so the lookup is a binary search.
(ns nome.tags
  (:require [nome.lang :refer [I32 Blob Cells]]
            [nome.port :refer [blob-u8 cells-at]]
            [kin.lang :refer [defn return let set while if comment do defdata
                              bit-and + - * < > <= >= == != quot]]))

(defdata ^:pub tag-name-bytes
  :emitter kin.lang/flat-array
  :data [{flat(blob)}]
  :accessors {{^I32 tag-byte-count [^I32 ignored]
              ^I32 tag-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub tag-rows
  :emitter kin.lang/flat-array
  :stride 2
  :data [{flat([x for r in rows for x in r], per=16)}]
  :accessors {{^I32 tag-count [^I32 ignored]
              ^I32 tag-at [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub tag-flag-bits
  :emitter kin.lang/flat-array
  :data [{flat([flags(n) for n in names], per=24)}]
  :accessors {{^I32 tag-flag-count [^I32 ignored]
              ^I32 tag-flags [^I32 ignored ^I32 i]}})

;; THE CATEGORIES ARE A BITSET, one int per name, read by the same id the name
;; is. Every "is this a special element?" in the algorithm -- and there are a
;; lot of them -- becomes one array read and a mask.
(defn ^:pub ^I32 flag-special [] (return 1))
(defn ^:pub ^I32 flag-formatting [] (return 2))
(defn ^:pub ^I32 flag-scope [] (return 4))
(defn ^:pub ^I32 flag-void [] (return 8))
(defn ^:pub ^I32 flag-implied [] (return 16))
(defn ^:pub ^I32 flag-breakout [] (return 32))
(defn ^:pub ^I32 flag-mathml-text [] (return 64))
(defn ^:pub ^I32 flag-html-point [] (return 128))
(defn ^:pub ^I32 flag-closes-p [] (return 256))
(defn ^:pub ^I32 flag-shadow-host [] (return 512))

(defn ^:pub ^I32 tag-has [^I32 tag ^I32 flag]
  (comment "Is `tag` in the category `flag` names? A tag of -1 -- a custom")
  (comment "element -- is in none of them, which is exactly right: the")
  (comment "spec's lists are closed, and anything outside them behaves like")
  (comment "a `<span>`.")
  (if (< tag 0)
    (return 0))
  (if (== (bit-and (tag-flags 0 tag) flag) 0)
    (return 0))
  (return 1))

(defn ^:pub ^I32 tag-name-len [^I32 tag]
  (comment "Zero for -1, which is a name this table does not have -- a custom")
  (comment "element, or an SVG one like `path`. A fragment can be parsed in")
  (comment "the context of any element at all, so -1 has to be a value that")
  (comment "works rather than one that indexes off the front of the table.")
  (if (< tag 0)
    (return 0))
  (return (tag-at 0 tag 1)))

(defdata ^:pub svg-case-bytes
  :emitter kin.lang/flat-array
  :data [{flat(svgblob)}]
  :accessors {{^I32 svg-case-byte-count [^I32 ignored]
              ^I32 svg-case-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub svg-case-rows
  :emitter kin.lang/flat-array
  :stride 2
  :data [{flat([x for r in svgrows for x in r], per=16)}]
  :accessors {{^I32 svg-case-count [^I32 ignored]
              ^I32 svg-case-at [^I32 ignored ^I32 i ^I32 f]}})

(defn ^:pub ^I32 svg-case-len [^I32 tag]
  (comment "How long `tag`'s SVG spelling is, or 0 where HTML's lowercase is")
  (comment "already right. SVG is case-sensitive and the HTML tokenizer")
  (comment "lowercases, so the parser puts the case back -- `foreignobject`")
  (comment "on the wire is `foreignObject` in the tree.")
  (if (< tag 0)
    (return 0))
  (return (svg-case-at 0 tag 1)))

(defn ^:pub ^I32 svg-case-byte-at [^I32 tag ^I32 k]
  (return (svg-case-byte 0 (+ (svg-case-at 0 tag 0) k))))

(defn ^I32 ascii-lower [^I32 c]
  (comment "ASCII folding only -- HTML says ASCII-lowercase for a tag name,")
  (comment "and folding the Kelvin sign to `k` would make `<K>` and that the")
  (comment "same element, which no browser does.")
  (if (>= c 65)
    (if (<= c 90)
      (return (+ c 32))))
  (return c))

(defn ^I32 blob-cmp [^Blob b ^I32 at ^I32 span ^I32 row]
  (comment "The same comparison against RAW INPUT BYTES, lowercased on the")
  (comment "way past.")
  (comment "")
  (comment "WHY BOTH: a tag name is interned before anyone knows whether an")
  (comment "element will be created for it -- most end tags create nothing,")
  (comment "and a start tag can be ignored outright. Pushing every name into")
  (comment "the text arena to look it up would fill the arena with names of")
  (comment "elements that do not exist, and worse, would break the merging of")
  (comment "adjacent character data, which relies on two runs of text being")
  (comment "CONTIGUOUS in the arena.")
  (comment "")
  (comment "A byte over 127 sorts above every ASCII one, which keeps the")
  (comment "ordering consistent: a name with a multi-byte character in it")
  (comment "matches nothing here, and is a custom element.")
  (let [^I32 off (tag-at 0 row 0)
        ^I32 want (tag-at 0 row 1)
        ^:mut ^I32 k 0]
    (while (< k span)
      (do (if (>= k want)
            (return 1))
          (let [^I32 a (ascii-lower (blob-u8 b (+ at k)))
                ^I32 c (tag-byte 0 (+ off k))]
            (if (< a c)
              (return -1))
            (if (> a c)
              (return 1)))
          (set k (+ k 1))))
    (if (< span want)
      (return -1))
    (return 0)))

(defn ^:pub ^I32 tag-id-blob [^Blob b ^I32 at ^I32 span]
  (comment "The id of the element name spelled at `at` in the input.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi TAGCOUNT]
    (while (< lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))
            ^I32 c (blob-cmp b at span mid)]
        (if (== c 0)
          (return mid))
        (if (< c 0)
          (set hi mid)
          (set lo (+ mid 1)))))
    (return -1)))

(defn ^I32 tag-cmp [^Cells text ^I32 at ^I32 span ^I32 row]
  (comment "The run at `at` against row `row`: -1, 0 or 1. The run is")
  (comment "codepoints and the row is ASCII bytes, which compare directly --")
  (comment "every name here is ASCII, and one that was not could not be an")
  (comment "HTML element name.")
  (let [^I32 off (tag-at 0 row 0)
        ^I32 want (tag-at 0 row 1)
        ^:mut ^I32 k 0]
    (while (< k span)
      (do (if (>= k want)
            (return 1))
          (let [^I32 a (cells-at text (+ at k))
                ^I32 c (tag-byte 0 (+ off k))]
            (if (< a c)
              (return -1))
            (if (> a c)
              (return 1)))
          (set k (+ k 1))))
    (if (< span want)
      (return -1))
    (return 0)))

(defdata ^:pub attr-case-bytes
  :emitter kin.lang/flat-array
  :data [{flat(attrblob)}]
  :accessors {{^I32 attr-case-byte-count [^I32 ignored]
              ^I32 attr-case-raw [^I32 ignored ^I32 i]}})

(defdata ^:pub attr-case-rows
  :emitter kin.lang/flat-array
  :stride 2
  :data [{flat([x for r in attrrows for x in r], per=16)}]
  :accessors {{^I32 attr-case-count [^I32 ignored]
              ^I32 attr-case-at [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub heading-attr-bytes
  :emitter kin.lang/flat-array
  :data [{flat(hdblob)}]
  :accessors {{^I32 heading-attr-byte-count [^I32 ignored]
              ^I32 heading-attr-raw [^I32 ignored ^I32 i]}})

(defdata ^:pub heading-attr-rows
  :emitter kin.lang/flat-array
  :stride 2
  :data [{flat([x for r in hdrows for x in r], per=16)}]
  :accessors {{^I32 heading-attr-count [^I32 ignored]
              ^I32 heading-attr-at [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub shadow-attr-bytes
  :emitter kin.lang/flat-array
  :data [{flat(shblob)}]
  :accessors {{^I32 shadow-attr-byte-count [^I32 ignored]
              ^I32 shadow-attr-raw [^I32 ignored ^I32 i]}})

(defdata ^:pub shadow-attr-rows
  :emitter kin.lang/flat-array
  :stride 2
  :data [{flat([x for r in shrows for x in r], per=16)}]
  :accessors {{^I32 shadow-attr-count [^I32 ignored]
              ^I32 shadow-attr-at [^I32 ignored ^I32 i ^I32 f]}})

(defn ^:pub ^I32 sa-mode [] (return 0))
(defn ^:pub ^I32 sa-delegates-focus [] (return 1))
(defn ^:pub ^I32 sa-serializable [] (return 2))
(defn ^:pub ^I32 sa-clonable [] (return 3))
(defn ^:pub ^I32 sa-slot-assignment [] (return 4))
(defn ^:pub ^I32 sa-registry [] (return 5))

(defn ^:pub ^I32 shadow-attr-id [^Blob b ^I32 at ^I32 span]
  (comment "Which of the six declarative shadow root attributes this name is,")
  (comment "or -1. A linear scan over six rows, which is cheaper than the")
  (comment "binary search it would take to justify sorting them.")
  (let [^:mut ^I32 r 0]
    (while (< r 6)
      (do (if (== (shadow-attr-at 0 r 1) span)
            (let [^I32 off (shadow-attr-at 0 r 0)
                  ^:mut ^I32 k 0
                  ^:mut ^I32 same 1]
              (while (< k span)
                (do (if (!= (ascii-lower (blob-u8 b (+ at k)))
                            (shadow-attr-raw 0 (+ off k)))
                      (set same 0))
                    (set k (+ k 1))))
              (if (== same 1)
                (return r))))
          (set r (+ r 1))))
    (return -1)))

(defn ^:pub ^I32 attr-case-byte [^I32 row ^I32 k]
  (return (attr-case-raw 0 (+ (attr-case-at 0 row 0) k))))

(defn ^I32 attr-case-cmp [^Cells text ^I32 at ^I32 span ^I32 row]
  (comment "The lowercased run at `at` against row `row`, lowercased too.")
  (let [^I32 want (attr-case-at 0 row 1)
        ^:mut ^I32 k 0]
    (while (< k span)
      (do (if (>= k want)
            (return 1))
          (let [^I32 a (cells-at text (+ at k))
                ^I32 c (ascii-lower (attr-case-byte row k))]
            (if (< a c)
              (return -1))
            (if (> a c)
              (return 1)))
          (set k (+ k 1))))
    (if (< span want)
      (return -1))
    (return 0)))

(defn ^:pub ^I32 attr-case-find [^Cells text ^I32 at ^I32 span]
  (comment "The row whose lowercase form is the name at `at`, or -1.")
  (comment "")
  (comment "EVERY ADJUSTMENT IS CASE-ONLY, so the adjusted spelling is always")
  (comment "the same length as the name it replaces -- which is what lets the")
  (comment "caller rewrite the arena run in place instead of pushing a second")
  (comment "copy of every attribute name in the document.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi ATTRCOUNT]
    (while (< lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))
            ^I32 c (attr-case-cmp text at span mid)]
        (if (== c 0)
          (return mid))
        (if (< c 0)
          (set hi mid)
          (set lo (+ mid 1)))))
    (return -1)))

(defdata ^:pub unusual-bytes
  :emitter kin.lang/flat-array
  :data [{flat(unblob)}]
  :accessors {{^I32 unusual-byte-count [^I32 ignored]
              ^I32 unusual-raw [^I32 ignored ^I32 i]}})

(defdata ^:pub unusual-rows
  :emitter kin.lang/flat-array
  :stride 3
  :data [{flat([x for r in unrows for x in r], per=15)}]
  :accessors {{^I32 unusual-count [^I32 ignored]
              ^I32 unusual-at [^I32 ignored ^I32 i ^I32 f]}})

;; ------------------------------------------------- the unusual elements
;;
;; CSS Display 3 Appendix B's list of HTML elements whose rendering is not
;; entirely controlled by CSS, and HTML 15.4's subset of them that can be
;; REPLACED elements. Both are read off the vendored specs by the generator.
;;
;; THREE ANSWERS AND NOT TWO, because the two rules they carry are different:
;; every element in Appendix B's row turns `display: contents` into `none`,
;; and only a replaced one also has its children left out of the box tree and
;; its inner display type ignored. `un-replaced` is greater than `un-unusual`
;; so the weaker question is a `>=` and never a pair of comparisons.
(defn ^:pub ^I32 un-none [] (return 0))
(defn ^:pub ^I32 un-unusual [] (return 1))
(defn ^:pub ^I32 un-replaced [] (return 2))

(defn ^:pub ^I32 unusual-of [^Cells text ^I32 at ^I32 span]
  (comment "Which kind of unusual element this ARENA name is, or `un-none`.")
  (comment "")
  (comment "BY NAME AND NOT BY TAG ID, because two of the names -- `meter`")
  (comment "and `progress` -- are not names tree construction tests for and")
  (comment "so have no id at all. A linear scan over sixteen rows, asked")
  (comment "once per element by the box tree's host, which is the cost")
  (comment "`tag-id` already pays for every element while parsing.")
  (let [^:mut ^I32 r 0
        ^I32 n UNUSUALCOUNT]
    (while (< r n)
      (do (if (== (unusual-at 0 r 1) span)
            (let [^I32 off (unusual-at 0 r 0)
                  ^:mut ^I32 k 0
                  ^:mut ^I32 same 1]
              (while (< k span)
                (do (if (!= (ascii-lower (cells-at text (+ at k)))
                            (unusual-raw 0 (+ off k)))
                      (set same 0))
                    (set k (+ k 1))))
              (if (== same 1)
                (return (unusual-at 0 r 2)))))
          (set r (+ r 1))))
    (return (un-none))))

(defn ^:pub ^I32 ha-offset [] (return 0))
(defn ^:pub ^I32 ha-reset [] (return 1))

(defn ^:pub ^I32 heading-attr-id [^Cells text ^I32 at ^I32 span]
  (comment "Which of HTML's two heading-level attributes this ARENA name is,")
  (comment "or -1. A linear scan over two rows, like `shadow-attr-id` over")
  (comment "six -- but over a `Cells` rather than a `Blob`, because a")
  (comment "selector is asked about a parsed document and not about input.")
  (comment "")
  (comment "LOWERCASED ON BOTH SIDES, as `attr-case-cmp` is: the parser")
  (comment "lowercases an HTML attribute name already, and a comparison that")
  (comment "relied on that would be a comparison that breaks the day")
  (comment "something else puts a name in the arena.")
  (let [^:mut ^I32 r 0]
    (while (< r 2)
      (do (if (== (heading-attr-at 0 r 1) span)
            (let [^I32 off (heading-attr-at 0 r 0)
                  ^:mut ^I32 k 0
                  ^:mut ^I32 same 1]
              (while (< k span)
                (do (if (!= (ascii-lower (cells-at text (+ at k)))
                            (heading-attr-raw 0 (+ off k)))
                      (set same 0))
                    (set k (+ k 1))))
              (if (== same 1)
                (return r))))
          (set r (+ r 1))))
    (return -1)))

(defn ^:pub ^I32 tag-name-at [^I32 tag ^I32 k]
  (comment "Byte `k` of a tag's own name. What it is for is the elements the")
  (comment "PARSER creates rather than the document asking for -- the `html`,")
  (comment "`head` and `body` every document has whether it says so or not,")
  (comment "which have no span of the input to be named by.")
  (return (tag-byte 0 (+ (tag-at 0 tag 0) k))))

(defn ^:pub ^I32 tag-id [^Cells text ^I32 at ^I32 span]
  (comment "The id of the name in `text` at `at`, or -1 for a name that is")
  (comment "not one of the spec's -- a custom element, which behaves like an")
  (comment "ordinary one and needs no id to do it.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi {len(names)}]
    (while (< lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))
            ^I32 c (tag-cmp text at span mid)]
        (if (== c 0)
          (return mid))
        (if (< c 0)
          (set hi mid)
          (set lo (+ mid 1)))))
    (return -1)))
'''.replace("TAGCOUNT", str(len(names))).replace("ATTRCOUNT", str(len(ATTR_CASE)))
      .replace("UNUSUALCOUNT", str(len(unrows))))

for i, n in enumerate(names):
    print(f"(defn ^:pub ^I32 tag-{slug(n)} [] (return {i}))")

print(f'''
;; ---------------------------------------------------------- the doctype
;;
;; QUIRKS MODE, which is {len(DT_ROWS)} dead DTDs and nothing else. The list is the
;; spec's, extracted from it rather than typed, and it is here for the same
;; reason the element names are: a closed set of strings the parser compares
;; against is a table in this file and an integer in that one.
;;
;; Each row is an offset, a length, and which of the five questions it
;; answers. The bytes are lowercased and so is the comparison -- the spec
;; says ASCII case-insensitive for both identifiers.

(defdata ^:pub dt-id-bytes
  :emitter kin.lang/flat-array
  :data [{flat(dtblob)}]
  :accessors {{^I32 dt-byte-count [^I32 ignored]
              ^I32 dt-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub dt-id-rows
  :emitter kin.lang/flat-array
  :stride 3
  :data [{flat([x for r in dtrows for x in r], per=15)}]
  :accessors {{^I32 dt-count [^I32 ignored]
              ^I32 dt-at [^I32 ignored ^I32 i ^I32 f]}})

;; WHAT A ROW ANSWERS. The two `HTML 4.01` prefixes are quirks with no system
;; identifier and limited quirks with one, which is one question and not two.
(defn ^:pub ^I32 dt-prefix-quirks [] (return 1))
(defn ^:pub ^I32 dt-exact-quirks [] (return 2))
(defn ^:pub ^I32 dt-prefix-either [] (return 3))
(defn ^:pub ^I32 dt-prefix-limited [] (return 4))
(defn ^:pub ^I32 dt-system-quirks [] (return 5))

(defn ^I32 dt-matches [^Blob b ^I32 at ^I32 span ^I32 row ^I32 exact]
  (comment "Does the identifier at `at` match row `row`? `exact` asks for the")
  (comment "whole string; otherwise a prefix is enough, which is what most of")
  (comment "the list wants -- the version and the language follow the part")
  (comment "the spec names and are not compared.")
  (let [^I32 off (dt-at 0 row 0)
        ^I32 want (dt-at 0 row 1)
        ^:mut ^I32 k 0]
    (if (< span want)
      (return 0))
    (if (== exact 1)
      (if (!= span want)
        (return 0)))
    (while (< k want)
      (do (if (!= (ascii-lower (blob-u8 b (+ at k))) (dt-byte 0 (+ off k)))
            (return 0))
          (set k (+ k 1))))
    (return 1)))

(defn ^:pub ^I32 doctype-mode [^Blob b ^I32 pub ^I32 plen ^I32 sys ^I32 slen]
  (comment "0 for no quirks, 1 for quirks, 2 for LIMITED quirks -- from the")
  (comment "doctype's two identifiers, as spans of the input. A length of 0")
  (comment "or less is a missing or empty identifier, which the spec treats")
  (comment "as one case and nome therefore does not tell apart.")
  (comment "")
  (comment "THE FORCE-QUIRKS FLAG AND THE NAME ARE NOT ASKED HERE. They are")
  (comment "the caller's, because they come off the token rather than out of")
  (comment "this table, and a table that answered half a question would")
  (comment "invite somebody to believe it answered all of one.")
  (let [^I32 n (dt-count 0)
        ^:mut ^I32 i 0
        ^:mut ^I32 answer 0]
    (if (> slen 0)
      (do (set i 0)
          (while (< i n)
            (do (if (== (dt-at 0 i 2) (dt-system-quirks))
                  (if (== (dt-matches b sys slen i 1) 1)
                    (return 1)))
                (set i (+ i 1))))))
    (if (<= plen 0)
      (return 0))
    (set i 0)
    (while (< i n)
      (do (let [^I32 kind (dt-at 0 i 2)]
            (if (== kind (dt-exact-quirks))
              (if (== (dt-matches b pub plen i 1) 1)
                (return 1)))
            (if (== kind (dt-prefix-quirks))
              (if (== (dt-matches b pub plen i 0) 1)
                (return 1)))
            (if (== kind (dt-prefix-either))
              (if (== (dt-matches b pub plen i 0) 1)
                (do (if (<= slen 0)
                      (return 1))
                    (set answer 2))))
            (if (== kind (dt-prefix-limited))
              (if (== (dt-matches b pub plen i 0) 1)
                (set answer 2))))
          (set i (+ i 1))))
    (return answer)))
''')

print(f'''
;; ------------------------------------ the names a custom element may not take
;;
;; HTML's `valid custom element name` production excludes these eight outright.
;; They are here rather than beside the parser's names because they are not
;; parser names -- only `annotation-xml` is an element tree construction tests
;; for -- and they are here rather than anywhere else because this file is
;; where nome keeps a closed set of element names to compare against.
;;
;; What they are for is `:defined`. A tag name with a dash in it is a CUSTOM
;; ELEMENT NAME and is undefined until something registers it; these eight have
;; dashes and are ordinary SVG and MathML elements, so they are defined and
;; always were.

(defdata ^:pub reserved-name-bytes
  :emitter kin.lang/flat-array
  :data [{flat(resblob)}]
  :accessors {{^I32 reserved-byte-count [^I32 ignored]
              ^I32 reserved-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub reserved-name-rows
  :emitter kin.lang/flat-array
  :stride 2
  :data [{flat([x for r in resrows for x in r], per=16)}]
  :accessors {{^I32 reserved-count [^I32 ignored]
              ^I32 reserved-at [^I32 ignored ^I32 i ^I32 f]}})

(defn ^I32 reserved-cmp [^Cells text ^I32 at ^I32 span ^I32 row]
  (comment "The run at `at` against row `row`: -1, 0 or 1, the same shape")
  (comment "`tag-cmp` answers and for the same reason -- these are sorted so")
  (comment "the lookup is a binary search.")
  (let [^I32 off (reserved-at 0 row 0)
        ^I32 want (reserved-at 0 row 1)
        ^:mut ^I32 k 0]
    (while (< k span)
      (do (if (>= k want)
            (return 1))
          (let [^I32 a (cells-at text (+ at k))
                ^I32 c (reserved-byte 0 (+ off k))]
            (if (< a c) (return -1))
            (if (> a c) (return 1)))
          (set k (+ k 1))))
    (if (< span want)
      (return -1))
    (return 0)))

(defn ^:pub ^I32 reserved-name [^Cells text ^I32 at ^I32 span]
  (comment "Is this name one a custom element may not take?")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi {len(RESERVED)}]
    (while (< lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))
            ^I32 c (reserved-cmp text at span mid)]
        (if (== c 0)
          (return 1))
        (if (< c 0)
          (set hi mid)
          (set lo (+ mid 1)))))
    (return 0)))
''')
