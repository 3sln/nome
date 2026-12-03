#!/usr/bin/env python3
"""Regenerate kin/uasheet.kin from HTML's rendering section.

    kin/scripts/uasheet.py test/ua/rendering.html > kin/uasheet.kin

THE SHEET COMES FROM THE SPEC, not from a list typed here, which is the
argument every other table in this project makes -- and it is a sharper
argument for this one than for most, because a user-agent sheet is the
difference between an unstyled document that looks like a document and one
where `<head>` renders. A sheet written alongside the implementation is a
sheet that agrees with it.

The source is HTML's rendering section as published, vendored verbatim under
`test/ua/`. Its CSS lives in `<pre><code class=css>` blocks and nowhere else,
so extraction is one regex; what is NOT one regex is deciding which blocks
belong in a user-agent sheet, because the section holds six kinds of CSS and
only one of them is that sheet.

WHICH BLOCKS: a LOCKSTEP TABLE, one row per block in document order, each
row a phrase that must appear in the prose introducing that block and the
category that phrase establishes. Walking the table and the blocks together
means a block inserted, removed or reworded ANYWHERE fails the generator by
name and line, which is the only failure mode worth having: the alternative
is a default, and a default is what silently swept the ISO-8859-8 rules --
`unicode-bidi: bidi-override` on `*|*` -- into a sheet meant for every
document. A conditional sheet that loses its condition is worse than a
missing one.
"""
import html
import re
import sys

# --- the lockstep table ----------------------------------------------------
#
# `ua` is the sheet. Every other category names a CONDITION nome cannot ask,
# and the cause is readable off the code in each case -- see `test/ua/README.md`
# for which, and the roadmap for the items that would lift them.
#
#   hints     presentational hints. A THIRD SHEET, at the AUTHOR origin
#             with every selector wrapped in `:where()`, which is HTML's
#             own sentence -- "the author-level zero-specificity
#             presentational hints part of the CSS cascade" -- said in
#             CSS rather than in a mechanism
#   quirks    the document's quirks mode. A SECOND SHEET, not a declined
#             one: the blocks are ordinary CSS and the condition is one
#             bit, so they go out beside the first and a host adds them
#             when `nome.tree` says the document is in quirks mode
#   encoding  A FOURTH SHEET, conditional on the document's character
#             encoding being ISO-8859-8. nome is handed text that is
#             already decoded, so the encoding is a fact only the
#             embedder has, and it says so on the config
#   shadow    a user-agent shadow tree's scoped sheet; nome attaches no
#             user-agent shadow trees -- `nome.slots` serves author roots
#   select    the same, plus `appearance`, whose values name platform widgets
#
BLOCKS = [
    ("ua",       "15.3.1 Hidden elements"),
    ("ua",       "15.3.2 The page"),
    ("ua",       "15.3.3 Flow content"),
    ("hints",    "expected to apply, as presentational hints:"),
    ("quirks",   "In quirks mode, the following rules are also expected to apply:"),
    ("ua",       "15.3.4 Phrasing content"),
    ("hints",    "expected to apply, as presentational hints:"),
    ("ua",       "15.3.5 Bidirectional text"),
    ("encoding", "additionally expected to apply, following those above: [ENCODING]"),
    ("ua",       "15.3.6 Sections and headings"),
    ("ua",       "15.3.7 Lists"),
    ("hints",    "expected to apply, as presentational hints:"),
    ("quirks",   "In quirks mode, the following rules are also expected to apply:"),
    ("ua",       "15.3.8 Tables"),
    ("hints",    "expected to apply, as presentational hints:"),
    ("quirks",   "In quirks mode, the following rules are also expected to apply:"),
    ("ua",       "In HTML documents, the following rules are also expected to apply:"),
    ("ua",       "15.3.10 Form controls"),
    ("quirks",   "In quirks mode, the following rules are also expected to apply:"),
    ("ua",       "15.3.11 The hr element"),
    ("hints",    "expected to apply, as presentational hints:"),
    ("ua",       "15.3.12 The fieldset and legend elements"),
    ("ua",       "The following CSS rules are expected to apply:"),
    ("ua",       "The following CSS rules are expected to apply:"),
    ("quirks",   "expected to apply when the Document is in quirks mode:"),
    ("hints",    "expected to apply as presentational hints:"),
    ("ua",       "15.5.5 The details and summary elements"),
    ("shadow",   "with the following styles for the default summary:"),
    ("ua",       "15.5.13 The marquee element"),
    ("ua",       "15.5.14 The meter element"),
    ("ua",       "15.5.15 The progress element"),
    ("ua",       "Need to detail the native appearance and primitive appearance."),
    ("select",   "being rendered as a drop-down box:"),
    ("select",   "being rendered with native appearance or primitive appearance:"),
    ("select",   "drop-down box with native appearance or primitive appearance:"),
    ("select",   "being rendered with base appearance:"),
    ("select",   "drop-down box with base appearance:"),
    ("select",   "list box with base appearance:"),
]

# The prose that introduces a block is the text immediately before it. Six
# hundred characters is enough for the longest lead here, and it is a belt to
# the lockstep table's braces rather than a guarantee of its own: widening it
# to the whole document changes nothing, which mutation testing says outright.
# The first version of this script read the last `<p>` ANYWHERE before a
# block instead, and classified five blocks by a sentence that belonged to
# one of them -- so what a narrow window buys is that a wrong row is caught
# by its own phrase and not by a neighbour's.
LEAD = 600

NS = '@namespace "http://www.w3.org/1999/xhtml";'


def zero_specificity(css):
    """Every rule's selector wrapped in `:where()`.

    HTML asks for these at "the author-level ZERO-SPECIFICITY presentational
    hints part of the CSS cascade", and CSS already has a way to say zero
    specificity: `:where()` takes nothing, which is the whole point of it.
    So the condition needs no cascade machinery -- the sheet goes in at the
    author origin before any author sheet, and every author rule beats it
    because zero is the smallest specificity there is and order settles a tie
    with another zero.

    WRAPPING THE WHOLE LIST IS THE SAME SELECTOR: `:where(a, b)` matches what
    `a, b` matches. Only the specificity differs, which is the point.
    """
    out, i, n = [], 0, len(css)
    while i < n:
        brace = css.find("{", i)
        if brace < 0:
            out.append(css[i:])
            break
        sel = css[i:brace].strip()
        depth, j = 1, brace + 1
        while j < n and depth:
            if css[j] == "{":
                depth += 1
            elif css[j] == "}":
                depth -= 1
            j += 1
        body = css[brace:j]
        lead = "\n" if out else ""
        if sel:
            out.append(f"{lead}:where({' '.join(sel.split())}) {body}")
        else:
            out.append(lead + body)
        i = j
    return "".join(out)


def flatten(fragment):
    """Spec markup to text: drop the syntax-highlight spans, unescape."""
    return html.unescape(re.sub(r"<[^>]+>", "", fragment))


def main():
    src = open(sys.argv[1], encoding="utf-8").read()
    blocks = list(re.finditer(r"<pre><code class='css'>(.*?)</code></pre>", src, re.S))
    if len(blocks) != len(BLOCKS):
        sys.exit(f"uasheet: {len(blocks)} css blocks against {len(BLOCKS)} table rows")

    counts = {}
    taken = []
    quirks = []
    hints = []
    encoding = []
    for (cat, phrase), m in zip(BLOCKS, blocks):
        line = src[: m.start()].count("\n") + 1
        lead = re.sub(r"\s+", " ", flatten(src[max(0, m.start() - LEAD):m.start()]))
        if phrase not in lead:
            sys.exit(f"uasheet: line {line} does not say {phrase!r}\n  lead: ...{lead[-160:]!r}")
        counts[cat] = counts.get(cat, 0) + 1
        if cat == "ua":
            taken.append(flatten(m.group(1)))
        if cat == "quirks":
            quirks.append(flatten(m.group(1)))
        if cat == "hints":
            hints.append(flatten(m.group(1)))
        if cat == "encoding":
            encoding.append(flatten(m.group(1)))

    # EVERY BLOCK REPEATS THE NAMESPACE PROLOGUE, because every block in the
    # spec has to stand alone. One sheet needs it once. Keeping all nineteen
    # would report eighteen dropped at-rules that the spec never wrote.
    body = "\n".join(l for l in "\n".join(taken).splitlines() if l.strip() != NS)

    # BODY_MARGIN (D1464) is 15.3.2's PROSE default, which no `<pre><code>`
    # block carries: for `margin-top`/`margin-bottom` and
    # `margin-left`/`margin-right`, "if none of the attributes for a property
    # are found, or if the value of the attribute that was found cannot be
    # parsed successfully, then a default value of 8px is expected to be used
    # for that property instead." Every browser says it as a user-agent rule,
    # `body { margin: 8px }`, and so does nome: placed
    # right after the 15.3.2 block it belongs to, at the user-agent origin, so
    # an author's `body { margin: 0 }` or `* { margin: 0 }` beats it and the
    # attributes the table names (`marginheight`, `topmargin`, `marginwidth`,
    # `leftmargin`) arrive as presentational hints above it -- written per
    # document beside `cellspacing` (`kin/counters.kin`, `bm-append`).
    # The anchor is checked, so a reworded 15.3.2 fails here by name.
    PAGE_RULE = "html, body { display: block; }\n"
    if body.count(PAGE_RULE) != 1:
        sys.exit("uasheet: 15.3.2's `html, body { display: block; }` not found once")
    body = body.replace(PAGE_RULE, PAGE_RULE + "body { margin: 8px; }\n")

    # DIR_SUPPLEMENT is the one piece of this sheet NOT extracted from the
    # spec: 15.3.5's own rules for the `dir` attribute --
    #   [dir]:dir(ltr), bdi:dir(ltr), input[type=tel i]:dir(ltr) { direction: ltr; }
    #   [dir]:dir(rtl), bdi:dir(rtl) { direction: rtl; }
    # -- use `:dir()`, which nome does not parse (nome computes no element's
    # directionality; see `test/ua/ua.json`'s `unparsed` entries for both,
    # kept there on purpose), so the whole rule is invalid and `direction`
    # never moves for a `dir` attribute at all -- `<p dir=rtl>` stays `ltr`.
    # What IS expressible without `:dir()` is the literal attribute value:
    # an explicit `dir=ltr`/`dir=rtl` sets `direction` exactly the way
    # `:dir(ltr)`/`:dir(rtl)` would have resolved for THAT explicit value.
    # (An auto-detected or inherited `bdi`/`input[type=tel]` direction is
    # not covered -- that needs the directionality algorithm `:dir()`
    # itself is parked on.) `dir=auto` has no literal value to copy, so it
    # takes HTML's own documented approximation instead: the directionality
    # algorithm's strong-character scan (UAX #9 P2/P3) is exactly what
    # `unicode-bidi: plaintext` already runs per paragraph (D1020/D1022),
    # so mapping `auto` to it reproduces the auto-detected TEXT order. It
    # does not set `direction` itself, so block-level placement (float
    # side, `af-dir`, D1007) still defaults to `ltr` for a `dir=auto`
    # element carrying no OTHER literal `dir`. Appended last, so a tie in
    # specificity against the isolate rule above (`[dir=auto i]` is in
    # both) goes to this one, which is what makes `plaintext` win over the
    # bare `isolate` for an auto element.
    DIR_SUPPLEMENT = (
        "[dir=ltr i] { direction: ltr; }\n"
        "[dir=rtl i] { direction: rtl; }\n"
        "[dir=auto i] { unicode-bidi: plaintext; }\n"
    )
    # GCPM 3 2.6/2.7: a superscripted call and an inside numeric marker.
    FOOTNOTE_SUPPLEMENT = (
        '::footnote-call { content: counter(footnote); vertical-align: super; font-size: 75%; line-height: inherit; }\n'
        '::footnote-marker { content: counter(footnote) ". "; }\n'
    )
    # RUBY_SUPPLEMENT (B14) is css-ruby-1 Appendix A's sample style sheet
    # less what the rendering section already says (`ruby { display: ruby }`,
    # `rt { display: ruby-text }`, `rp { display: none }`): `rb` and `rtc`
    # get their display types, an annotation is set at half its parent's
    # size, unbroken and without emphasis marks, a Chinese one centred over
    # its base. The annotation's `line-height: 1` is not the sample sheet's:
    # it is what JIS X 4051 and JLREQ 3.3 set ruby at (solid, the line's
    # extent its font size), and Chrome's sheet resets `line-height` for
    # `rt` likewise (to `normal`), so a fixed body line height does not make
    # each annotation line as tall as a base line.
    RUBY_SUPPLEMENT = (
        "rb { display: ruby-base; white-space: nowrap; }\n"
        "rtc { display: ruby-text-container; }\n"
        "rtc, rt { white-space: nowrap; font-size: 50%; line-height: 1; text-emphasis: none; }\n"
        "rtc > rt { font-size: 100%; }\n"
        "rtc:lang(zh), rt:lang(zh) { ruby-align: center; }\n"
    )
    css = NS + "\n" + body.strip() + "\n" + DIR_SUPPLEMENT + FOOTNOTE_SUPPLEMENT + RUBY_SUPPLEMENT

    qbody = "\n".join(l for l in "\n".join(quirks).splitlines()
                      if l.strip() != NS)
    qcss = NS + "\n" + qbody.strip() + "\n"

    # TABLE_ALIGN_SUPPLEMENT (D1250, P8.9 CD27) is 15.3.8's PROSE hints, which
    # no `<pre><code>` block carries: thead, tbody, tfoot, tr, td and th "when
    # they have an align attribute whose value is an ASCII case-insensitive
    # match for" center or middle / left / right / justify "are expected to
    # center (left-align, right-align, full-justify) text within themselves,
    # as if they had their 'text-align' property set to" that value "in a
    # presentational hint". Written as the hints the prose names, appended
    # after the extracted ones. Its other half, "and to align descendants"
    # (the legacy block alignment HTML also asks of `div[align]`), is not CSS
    # and is not done.
    TABLE_ALIGN_SUPPLEMENT = "".join(
        ", ".join(f"{t}[align={v} i]" for v in values for t in
                  ("thead", "tbody", "tfoot", "tr", "td", "th"))
        + f" {{ text-align: {align}; }}\n"
        for values, align in ((("center", "middle"), "center"), (("left",), "left"),
                              (("right",), "right"), (("justify",), "justify")))
    hbody = "\n".join(l for l in "\n".join(hints).splitlines()
                      if l.strip() != NS) + "\n" + TABLE_ALIGN_SUPPLEMENT
    hcss = NS + "\n" + zero_specificity(hbody.strip()) + "\n"

    ebody = "\n".join(l for l in "\n".join(encoding).splitlines()
                      if l.strip() != NS)
    ecss = NS + "\n" + ebody.strip() + "\n"

    bs = css.encode("utf-8")
    qs = qcss.encode("utf-8")
    hs = hcss.encode("utf-8")
    es = ecss.encode("utf-8")
    order = " ".join(f"{k} {counts[k]}" for k in sorted(counts))
    print(f"uasheet: {len(bs)} bytes from {counts['ua']} blocks, "
          f"{len(qs)} from {counts['quirks']} quirks, "
          f"{len(hs)} from {counts['hints']} hints, "
          f"{len(es)} from {counts['encoding']} encoding; {order}",
          file=sys.stderr)

    out = sys.stdout
    out.write(f""";; HTML's user-agent stylesheet -- {len(bs)} bytes from {counts['ua']} of the
;; {len(BLOCKS)} CSS blocks in the rendering section.
;;
;; Generated by `kin/scripts/uasheet.py` from `test/ua/rendering.html`, and
;; committed. The generator's docstring says which blocks and why; the short
;; version is that the section holds six kinds of CSS -- the sheet,
;; presentational hints, two conditional sheets and two scoped ones -- and
;; only the first is a sheet every document gets.
;;
;; The bytes are UTF-8 and are handed to `sheet/build` like any other sheet,
;; at origin 0. Nothing here is interpreted: a selector nome cannot parse
;; invalidates its rule and a property nome does not know is dropped, both by
;; the rules CSS already states for a sheet from anywhere. `bb ua` counts
;; what survives, so the gap is a number and not a belief.
;;
;; One rule is 15.3.2's prose default rather than a block: `body {{ margin:
;; 8px; }}`, the value HTML expects when no `marginheight`/`marginwidth`
;; attribute gives one (D1464; see `uasheet.py`'s `BODY_MARGIN`).
;; The final rules supplement HTML with GCPM footnote defaults and a
;; nome-authored supplement for the `dir` attribute, appended because the
;; spec's own rules for it use `:dir()`, which nome does not parse (see
;; `uasheet.py`'s `DIR_SUPPLEMENT` for why, and `test/ua/ua.json`'s
;; `unparsed` entries for the two rules it replaces), then css-ruby-1's sample
;; ruby rules (`RUBY_SUPPLEMENT`).
(ns nome.uasheet
  (:require [nome.lang :refer [I32]]
            [kin.lang :refer [defdata]]))

(defdata ^:pub ua-sheet-bytes
  :emitter kin.lang/flat-array
  :data [""")
    for i in range(0, len(bs), 16):
        pad = "" if i == 0 else "         "
        out.write(pad + " ".join(str(b) for b in bs[i:i + 16]))
        out.write("]" if i + 16 >= len(bs) else "\n")
    out.write("""
  :accessors {^I32 ua-sheet-len [^I32 ignored]
              ^I32 ua-sheet-byte [^I32 ignored ^I32 i]})

;; AND THE QUIRKS BLOCKS, a sheet of their own. They are ordinary CSS and
;; the condition is one bit -- `nome.tree` decides it into `st-doc-quirks`
;; while parsing -- so they travel beside the first sheet and a host adds
;; them at the same origin when the document is in quirks mode. A second
;; sheet rather than a flag on the first, because that is what a condition
;; on a whole block IS, and because a host that never asks gets exactly the
;; standards-mode cascade.
(defdata ^:pub quirks-sheet-bytes
  :emitter kin.lang/flat-array
  :data [""")
    for i in range(0, len(qs), 16):
        pad = "" if i == 0 else "         "
        out.write(pad + " ".join(str(b) for b in qs[i:i + 16]))
        out.write("]" if i + 16 >= len(qs) else "\n")
    out.write("""
  :accessors {^I32 quirks-sheet-len [^I32 ignored]
              ^I32 quirks-sheet-byte [^I32 ignored ^I32 i]})

;; AND THE PRESENTATIONAL HINTS, every selector wrapped in `:where()`. HTML
;; asks for these at "the author-level ZERO-SPECIFICITY presentational hints
;; part of the CSS cascade", and `:where()` is how CSS says zero specificity
;; -- so the condition is expressible in the sheet itself and needs no
;; cascade machinery. A host adds them at the AUTHOR origin before any author
;; sheet, and every author rule beats them: zero is the smallest specificity
;; there is, and order settles a tie with another zero.
(defdata ^:pub hints-sheet-bytes
  :emitter kin.lang/flat-array
  :data [""")
    for i in range(0, len(hs), 16):
        pad = "" if i == 0 else "         "
        out.write(pad + " ".join(str(b) for b in hs[i:i + 16]))
        out.write("]" if i + 16 >= len(hs) else "\n")
    out.write("""
  :accessors {^I32 hints-sheet-len [^I32 ignored]
              ^I32 hints-sheet-byte [^I32 ignored ^I32 i]})

;; AND THE ISO-8859-8 BLOCK, which HTML makes conditional on the document's
;; CHARACTER ENCODING and which follows the bidi rules above it. That encoding
;; is visual-order Hebrew: the bytes are already in display order, so the bidi
;; algorithm must not reorder them again, and the block says so by overriding
;; it everywhere. nome is handed text that is already decoded, so the encoding
;; is a fact only the embedder has -- it names it on the config and the host
;; adds this sheet at the user-agent origin after the sheet it follows.
(defdata ^:pub encoding-sheet-bytes
  :emitter kin.lang/flat-array
  :data [""")
    for i in range(0, len(es), 16):
        pad = "" if i == 0 else "         "
        out.write(pad + " ".join(str(b) for b in es[i:i + 16]))
        out.write("]" if i + 16 >= len(es) else "\n")
    out.write("""
  :accessors {^I32 encoding-sheet-len [^I32 ignored]
              ^I32 encoding-sheet-byte [^I32 ignored ^I32 i]})
""")


main()
