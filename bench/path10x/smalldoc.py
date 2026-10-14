#!/usr/bin/env python3
"""smalldoc.py <seed> -- ONE small document: `docs/research/path-to-10x.md`'s
"many small documents" case (SPEC §1.3) -- an invoice or a one-page letter,
the shape of the bulk of a PDF service's jobs, where nome is already ~10x
Chrome per CPU-second because Chrome's fixed per-job cost (a renderer
process, IPC, a paint-ready compositor) dominates a short job the way it
never dominates a book (`chrome-baseline.md` §0).

DETERMINISTIC (a fixed LCG keyed on `seed`, no `random`), same discipline as
`benchbook.py`: two documents with the same seed are the same bytes. Two
kinds, picked by `seed % 2` so a batch of N is a mix of both: an INVOICE (a
letterhead, a bill-to block, a line-item table, a total) and a LETTER (an
address block, a dateline, four to seven paragraphs, a signature). Each is
one or two printed pages at the bench book's own page box (637.5 x 825 CSS
px, `chromebench`'s `@page` rule) -- an invoice with 6-20 line items, a
letter with 4-7 paragraphs.
"""
import sys

SEED = int(sys.argv[1]) if len(sys.argv) > 1 else 0

WORDS = ("the of and a to in is was that for on with as by at from this "
         "order account balance service product unit price quantity total "
         "due date invoice number reference client address street city "
         "state zip phone email thank you please remit payment terms net "
         "please find enclosed regards sincerely hope well following up "
         "matter request proposal meeting schedule confirm attached report "
         "project team update summary details question concern").split()

state = (SEED * 2654435761 + 1) & 0x7fffffff


def rnd(n):
    global state
    state = (state * 1103515245 + 12345) & 0x7fffffff
    return (state >> 8) % n


def words(n):
    return " ".join(WORDS[rnd(len(WORDS))] for _ in range(n))


def cap(s):
    return s[:1].upper() + s[1:] if s else s


SHEET = """
@font-face { font-family: B; src: url(fonts/LiberationSansBold.ttf) }
body { font-family: B, serif; font-size: 11pt; line-height: 1.4; margin: 0 }
header { display: flex; justify-content: space-between; margin-bottom: 18pt }
h1 { font-size: 20pt; margin: 0 }
.meta { font-size: 9pt; color: #444; text-align: right }
.billto { margin: 12pt 0; font-size: 10pt }
table.items { border-collapse: collapse; width: 100%; margin: 10pt 0 }
table.items th, table.items td { border: 0.5pt solid #888; padding: 3pt 5pt;
  text-align: left }
table.items th { background: #eee; font-weight: bold }
table.items td.num { text-align: right }
.total { text-align: right; font-weight: bold; margin-top: 6pt }
.terms { font-size: 9pt; color: #555; margin-top: 18pt;
  border-top: 0.5pt solid #ccc; padding-top: 6pt }
.dateline { margin-bottom: 12pt }
.addr { margin-bottom: 12pt }
p { margin: 0 0 8pt }
.sig { margin-top: 24pt }
"""


def invoice():
    n = 6 + rnd(15)
    rows = []
    total = 0
    for i in range(n):
        qty = 1 + rnd(12)
        price = 500 + rnd(9500)
        line = qty * price
        total += line
        rows.append(
            "<tr><td>%s</td><td class=\"num\">%d</td>"
            "<td class=\"num\">%d.%02d</td><td class=\"num\">%d.%02d</td></tr>"
            % (cap(words(2 + rnd(3))), qty, price // 100, price % 100,
               line // 100, line % 100))
    out = ["<!DOCTYPE html><html lang=en><head><meta charset=utf-8>",
           "<title>Invoice</title><style>", SHEET, "</style></head><body>",
           "<header><h1>Invoice</h1><div class=\"meta\">",
           "No. INV-%05d<br>Date: 2026-%02d-%02d</div></header>"
           % (1000 + SEED, 1 + rnd(12), 1 + rnd(28)),
           "<div class=\"billto\">Bill to:<br><strong>%s</strong><br>%s %s<br>"
           "%s, %s %05d</div>"
           % (cap(words(2)), 100 + rnd(9000), cap(words(1)), cap(words(1)),
              cap(words(1)), 10000 + rnd(89999)),
           "<table class=\"items\"><thead><tr><th>Description</th>"
           "<th>Qty</th><th>Unit price</th><th>Amount</th></tr></thead>",
           "<tbody>%s</tbody></table>" % "".join(rows),
           "<p class=\"total\">Total due: %d.%02d</p>"
           % (total // 100, total % 100),
           "<p class=\"terms\">%s</p>" % cap(words(16)),
           "</body></html>"]
    return "\n".join(out)


def letter():
    paras = 4 + rnd(4)
    body = "".join("<p>%s.</p>" % cap(words(18 + rnd(20)))
                    for _ in range(paras))
    out = ["<!DOCTYPE html><html lang=en><head><meta charset=utf-8>",
           "<title>Letter</title><style>", SHEET, "</style></head><body>",
           "<div class=\"addr\">%s<br>%s %s<br>%s, %s %05d</div>"
           % (cap(words(2)), 100 + rnd(9000), cap(words(1)), cap(words(1)),
              cap(words(1)), 10000 + rnd(89999)),
           "<div class=\"dateline\">2026-%02d-%02d</div>"
           % (1 + rnd(12), 1 + rnd(28)),
           "<p>Dear %s,</p>" % cap(words(2)),
           body,
           "<div class=\"sig\">Sincerely,<br><strong>%s</strong></div>"
           % cap(words(2)),
           "</body></html>"]
    return "\n".join(out)


sys.stdout.write(invoice() if SEED % 2 == 0 else letter())
