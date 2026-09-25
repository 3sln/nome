#!/usr/bin/env python3
"""Vendor the parts of ISO 32000-1 that the PDF writer answers to.

THE SPECIFICATION IS A PDF, which is the one format this project cannot read
as text without help, so the sections are extracted rather than downloaded.
Only the pages the writer is built against are kept -- 7.2 lexical
conventions, 7.3 objects, 7.5 file structure, 9.6 to 9.10 for what a font
looks like in a PDF, and 14.11.2 for the five page boundaries a sheet has --
because vendoring 756 pages to quote twenty would make the quotation
unfindable.

    kin/scripts/pdfspec.py <path to PDF32000_2008.pdf>

Needs pypdf. The extraction is not the specification and is not authoritative:
it is a reading aid whose only job is to put the normative sentences where a
reader of this repository can find them beside the code.
"""
import sys
import os
import logging
import warnings

RANGES = [(17, 33, "7.2 Lexical conventions and 7.3 Objects"),
          (33, 45, "7.4 Filters"),
          (45, 53, "7.5 File structure"),
          (77, 87, "7.7.2 Document catalog and 7.7.3 Page tree"),
          (261, 305, "9.6 Simple fonts, 9.7 Composite fonts, 9.8 Font "
                     "descriptors, 9.9 Embedded font programs, 9.10 "
                     "Extraction of text content"),
          # Table 150 runs over onto page 372, where 12.3 also begins, so
          # that page belongs to both ranges and is extracted twice. The
          # alternative is a vendored table with its last three rows missing.
          (369, 372, "12.2 Viewer preferences"),
          (372, 378, "12.3.2 Destinations and 12.3.3 Document outline"),
          (385, 392, "12.5 Annotations"),
          (589, 606, "14.8.4 Standard structure types"),
          (634, 638, "14.11.2 Page Boundaries and 14.11.3 Printer's Marks")]
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "..", "..", "test", "pdf", "iso32000-extract.txt")


def main(argv):
    if len(argv) != 2:
        print("usage: pdfspec.py <PDF32000_2008.pdf>")
        return 2
    logging.disable(logging.CRITICAL)
    warnings.filterwarnings("ignore")
    import pypdf
    r = pypdf.PdfReader(argv[1])
    out = ["ISO 32000-1 (PDF 1.7), extracted pages -- see kin/scripts/"
           "pdfspec.py.", "Not authoritative; a reading aid for the sections "
           "nome's writer answers to.", ""]
    for lo, hi, what in RANGES:
        out.append("=" * 70)
        out.append(what + "  (pages %d-%d of the PDF)" % (lo, hi))
        out.append("=" * 70)
        for i in range(lo, hi + 1):
            out.append("")
            out.append("--- page %d ---" % i)
            out.append(r.pages[i].extract_text() or "")
    with open(OUT, "w") as f:
        f.write("\n".join(out))
    print("  %d pages, %d bytes" % (sum(h - l + 1 for l, h, _ in RANGES),
                                    os.path.getsize(OUT)))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
