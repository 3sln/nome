# Which mode a dead DTD chooses

HTML's tree construction picks **quirks**, **limited-quirks** or **no-quirks**
from a doctype's force-quirks flag, its name, and a list of public and system
identifiers from the 1990s. The flag and the name are the parser's; this is
the list.

`bb doctype` — 10 of 10, over all 63 rows.

## It was written and unchecked

The roadmap asked for this list in a line that said nome decides quirks from
the flag and the name alone, and that the identifier list was *"unwritten
rather than written and unchecked"*.

By the time anyone looked, it was **written and unchecked** — `tagnames.py`
extracts it from the spec's own text into `kin/tags.kin`, `tree.kin` calls it,
and nothing tested it. That is precisely the state the line existed to avoid.

**html5lib's tests cannot help.** Their format records the resulting tree and
not the mode, so a document that reaches the table proves nothing about what
the table answered. The corpus does contain `<!DOCTYPE html PUBLIC "html">` —
whose public identifier is on the exact-match quirks list — and scores it
without ever asking which mode it chose.

## The table is its own corpus

Every row's bytes are reachable through the generated arrays, so the gate
rebuilds each identifier from the table and asks `doctype-mode` whether it
agrees with the row's own declared kind.

A hand-written fixture would have been a second copy of the spec's list, and
**two copies of a list is one copy and one liability**. This way the gate
tests the code against the data rather than against a transcription, and a
row added by a future extraction is tested the moment it appears.

## What it checks

* **Every row answers its own kind** — the whole of the table's meaning.
* **A prefix is a prefix and an exact match is not.** Every prefix row still
  answers with text appended; every exact row stops.
* **A row one byte short stops answering**, unless it nests inside another
  row — several of the spec's entries do, `-//IETF//DTD HTML 2.0//` sitting
  inside `-//IETF//DTD HTML 2.0 Level 1//` — so the check allows exactly that
  and nothing else. Otherwise a prefix test could be matching on length.
* **The comparison folds ASCII case**, which the spec says of both
  identifiers. The table holds them lowercased, so upper case is the side
  that has to be folded.
* **The two `HTML 4.01` rows turn on the system identifier**: full quirks with
  none, limited quirks with one. One row with a kind of its own rather than
  two rows that disagree.
* **Identifiers on no list are no-quirks**, including the two the spec leaves
  in standards mode on purpose — `-//W3C//DTD HTML 4.01//EN` (Strict) and
  `-//W3C//DTD XHTML 1.0 Strict//EN`.
* **All five kinds have rows.** A kind with none would mean the extractor had
  stopped finding one of the spec's lists.

## What is not here

* **The force-quirks flag and the name**, which come off the token rather than
  out of this table — `doctype-mode` deliberately does not ask about them,
  because a table that answered half a question would invite someone to
  believe it answered all of one.
* **What limited quirks does**, which is a measurement rule rather than a
  parsing one: nome records the mode and nothing reads it yet.

(D425.)
