#!/usr/bin/env python3
"""Write kin/pdfwords.kin -- the fixed text PDF objects are made of.

A PDF font is five dictionaries and a CMap, an image is one more, and
most of what they hold is LITERAL: `/Subtype /CIDFontType2`,
`/Encoding /Identity-H`, `/Filter /DCTDecode`, and fifteen lines of
PostScript that every ToUnicode CMap starts with. In a language with no
string literal that is six hundred bytes of `cells-push`, written out
once per character, where a single wrong number is a name no reader
recognises and nothing points at it.

So the text lives in a table instead, beside the name it is known by. The
table is generated from the list below, which reads as what it is -- and
`nome.pdffont` says `(pf-name out (fw-cid-font-type2))` where it would
otherwise say sixteen numbers.

    kin/scripts/pdfwords.py
"""
import os

# Every name a font object writes after a `/`, then the strings, then the
# CMap's own boilerplate. ISO 32000-1 Tables 110, 117, 122 and 126 for the
# names; 9.10.3's EXAMPLE 2 for the CMap.
WORDS = [
    ("type", "Type"),
    ("font", "Font"),
    ("subtype", "Subtype"),
    ("type0", "Type0"),
    ("base-font", "BaseFont"),
    ("encoding", "Encoding"),
    ("identity-h", "Identity-H"),
    # And its vertical twin, whose CMap carries `WMode 1` -- §9.7.5:
    # `a CMap shall specify the writing mode ... for any CIDFont with
    # which the CMap is used`, so the encoding is where vertical
    # writing is chosen and not the CIDFont.
    ("identity-v", "Identity-V"),
    ("descendant-fonts", "DescendantFonts"),
    ("to-unicode", "ToUnicode"),
    ("cid-font-type2", "CIDFontType2"),
    ("cid-system-info", "CIDSystemInfo"),
    ("registry", "Registry"),
    ("ordering", "Ordering"),
    ("supplement", "Supplement"),
    ("font-descriptor", "FontDescriptor"),
    ("dw", "DW"),
    ("w", "W"),
    # §9.7.4.3's vertical pair, which `applies only to CIDFonts used
    # for vertical writing`.
    ("dw2", "DW2"),
    ("w2", "W2"),
    ("cid-to-gid-map", "CIDToGIDMap"),
    ("identity", "Identity"),
    ("font-name", "FontName"),
    ("flags", "Flags"),
    ("font-bbox", "FontBBox"),
    ("italic-angle", "ItalicAngle"),
    ("ascent", "Ascent"),
    ("descent", "Descent"),
    ("cap-height", "CapHeight"),
    ("stem-v", "StemV"),
    ("font-file2", "FontFile2"),
    # AND ITS CFF TWIN. Table 126 gives `FontFile3` a stream of its own
    # whose `Subtype` says which compact format it holds -- §9.9's
    # `CIDFontType0C for Type 0 compact CIDFonts` -- where `FontFile2`
    # needs a `Length1` and no subtype at all.
    ("font-file3", "FontFile3"),
    ("cid-font-type0", "CIDFontType0"),
    ("cid-font-type0c", "CIDFontType0C"),
    ("length", "Length"),
    ("length1", "Length1"),
    ("filter", "Filter"),
    ("flate-decode", "FlateDecode"),
    # §7.4.9's filter, and the one key a JPX image needs that no other
    # image dictionary has.
    ("jpx-decode", "JPXDecode"),
    ("smask-in-data", "SMaskInData"),
    # The two strings a CIDSystemInfo holds, written as strings and not as
    # names: `(Adobe)`, not `/Adobe`.
    ("adobe", "Adobe"),
    ("ucs", "UCS"),
    # And the CMap, which is a PostScript program that every ToUnicode
    # stream begins and ends with unchanged. 9.10.3: `it shall use the
    # beginbfchar, endbfchar, beginbfrange, and endbfrange operators to
    # define the mapping from character codes to Unicode character
    # sequences expressed in UTF-16BE encoding.`
    ("cmap-head",
     "/CIDInit /ProcSet findresource begin\n"
     "12 dict begin\n"
     "begincmap\n"
     "/CIDSystemInfo\n"
     "<< /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n"
     "/CMapName /Adobe-Identity-UCS def\n"
     "/CMapType 2 def\n"
     "1 begincodespacerange\n"
     "<0000> <FFFF>\n"
     "endcodespacerange\n"),
    ("cmap-tail",
     "endcmap\n"
     "CMapName currentdict /CMap defineresource pop\n"
     "end\n"
     "end\n"),
    ("begin-bfchar", " beginbfchar\n"),
    ("end-bfchar", "endbfchar\n"),
    # And an image XObject: Table 89's entries, plus the three device
    # colour spaces §8.6.4 defines and the filter §7.4.8 names.
    ("xobject", "XObject"),
    ("image", "Image"),
    ("width", "Width"),
    ("height", "Height"),
    ("color-space", "ColorSpace"),
    ("bits-per-component", "BitsPerComponent"),
    ("device-gray", "DeviceGray"),
    ("device-rgb", "DeviceRGB"),
    ("device-cmyk", "DeviceCMYK"),
    ("dct-decode", "DCTDecode"),
    ("decode", "Decode"),
    # And what a stream that keeps PNG's own filtering has to say about
    # itself: §7.4.4.4's predictor parameters, plus the two entries an
    # image with transparency needs.
    ("decode-parms", "DecodeParms"),
    ("predictor", "Predictor"),
    ("colors", "Colors"),
    ("columns", "Columns"),
    ("indexed", "Indexed"),
    ("smask", "SMask"),
    # And the colour space an image brings with it, §8.6.5.5.
    ("icc-based", "ICCBased"),
    ("n", "N"),
]

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "..", "pdfwords.kin")


def rows(values, per):
    out, line = [], []
    for v in values:
        line.append(str(v))
        if len(line) == per:
            out.append(" ".join(line))
            line = []
    if line:
        out.append(" ".join(line))
    return out


def main():
    data, index = [], []
    for _, text in WORDS:
        b = text.encode("ascii")
        index += [len(data), len(b)]
        data += list(b)

    w = []
    w.append(";; The fixed text PDF objects are made of.")
    w.append(";;")
    w.append(";; Generated by `kin/scripts/pdfwords.py`, which holds the")
    w.append(";; words as words. A PDF font is five dictionaries and a CMap,")
    w.append(";; an image is one more, and most of what they hold is literal;")
    w.append(";; in a language with no string literal that is six hundred")
    w.append(";; bytes of `cells-push`, where one wrong number is a name no")
    w.append(";; reader recognises and nothing points at it.")
    w.append(";;")
    w.append(";; ISO 32000-1 Tables 110, 117, 122, 126 and 89 for the names;")
    w.append(";; 9.10.3's EXAMPLE 2 for the CMap.")
    w.append("(ns nome.pdfwords")
    w.append("  (:require [nome.lang :refer [I32 Cells]]")
    w.append("            [nome.port :refer [cells-push]]")
    w.append("            [kin.lang :refer [defdata defn return let set while")
    w.append("                              comment do + <]]))")
    w.append("")
    w.append("(defdata ^:pub fw-text")
    w.append("  :emitter kin.lang/flat-array")
    w.append("  :data [" + ("\n         ".join(rows(data, 16))) + "]")
    w.append("  :accessors {^I32 fw-text-len [^I32 ignored]")
    w.append("              ^I32 fw-byte [^I32 ignored ^I32 i]})")
    w.append("")
    w.append("(defdata ^:pub fw-index")
    w.append("  :emitter kin.lang/flat-array")
    w.append("  :stride 2")
    w.append("  :data [" + ("\n         ".join(rows(index, 16))) + "]")
    w.append("  :accessors {^I32 fw-words [^I32 ignored]")
    w.append("              ^I32 fw-at [^I32 ignored ^I32 word ^I32 f]})")
    w.append("")
    w.append(";; WRITING ONE, which lives here rather than beside either")
    w.append(";; caller: the table and the three ways to spell one of its")
    w.append(";; entries are one thing, and two copies of `push these bytes`")
    w.append(";; would be two places for an off-by-one.")
    w.append("(defn ^:pub ^I32 fw-write [^:mut ^Cells out ^I32 w]")
    w.append("  (let [^I32 from (fw-at 0 w 0)")
    w.append("        ^I32 n (fw-at 0 w 1)")
    w.append("        ^:mut ^I32 i 0]")
    w.append("    (while (< i n)")
    w.append("      (do (cells-push out (fw-byte 0 (+ from i)))")
    w.append("          (set i (+ i 1)))))")
    w.append("  (return 0))")
    w.append("")
    w.append("(defn ^:pub ^I32 fw-name [^:mut ^Cells out ^I32 w]")
    w.append('  (comment "A name: §7.3.5\'s solidus and the word. These names")')
    w.append('  (comment "are the writer\'s own and hold nothing that needs")')
    w.append('  (comment "escaping -- `pw-name` is for a name that came from a")')
    w.append('  (comment "font or a document.")')
    w.append("  (cells-push out 47)")
    w.append("  (fw-write out w)")
    w.append("  (return 0))")
    w.append("")
    w.append("(defn ^:pub ^I32 fw-key [^:mut ^Cells out ^I32 w]")
    w.append('  (comment "A name in a dictionary: the name and the space before")')
    w.append('  (comment "whatever answers it.")')
    w.append("  (fw-name out w)")
    w.append("  (cells-push out 32)")
    w.append("  (return 0))")
    w.append("")
    w.append(";; Where each word is, by the name it is known by.")
    for i, (name, text) in enumerate(WORDS):
        shown = text if len(text) < 30 else text.split("\n")[0] + " ..."
        w.append("(defn ^:pub ^I32 fw-%s []" % name)
        w.append('  (comment "%s")' % shown.replace("\n", "").replace('"', "'"))
        w.append("  (return %d))" % i)
    with open(OUT, "w") as f:
        f.write("\n".join(w) + "\n")
    print("  wrote kin/pdfwords.kin -- %d words, %d bytes of text"
          % (len(WORDS), len(data)))


main()
