#!/usr/bin/env python3
"""Regenerate kin/tags.kin -- the element names tree construction names.

    kin/scripts/tagnames.py > kin/tags.kin

Every name the WHATWG tree construction algorithm mentions by name, which is
what makes interning worth it: once a name is an id, every one of the spec's
hundred "if the current node is a `td`, `th` or `tr`" checks is an integer
comparison instead of a string one.
"""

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
s script search section select slot small source span strike strong style sub summary sup svg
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

shblob, shrows = [], []
for a in SHADOW_ATTRS:
    shrows.append((len(shblob), len(a)))
    shblob.extend(a.encode("ascii"))

attrblob, attrrows = [], []
for a in ATTR_CASE:
    attrrows.append((len(attrblob), len(a)))
    attrblob.extend(a.encode("ascii"))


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
'''.replace("TAGCOUNT", str(len(names))).replace("ATTRCOUNT", str(len(ATTR_CASE))))

for i, n in enumerate(names):
    print(f"(defn ^:pub ^I32 tag-{slug(n)} [] (return {i}))")
