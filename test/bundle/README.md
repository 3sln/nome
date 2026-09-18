# The `Document` bundle

SPEC §5 promises that `project(doc, medium)` **opens nothing and reads
nothing**, and SPEC §9.1 wants to ship one serialized document to four targets
and compare what comes out. Both need a bundle: the DOM, the stylesheets, the
computed styles and the parsed faces in a single value that can be written down
and read back.

`bb bundle` exits non-zero on any failure. 17 checks.

There is no corpus file. The gate parses a real document and a real stylesheet,
writes them as a bundle, reads them back, and compares **cell for cell** — which
is the only comparison worth making, because SPEC §7 says identical inputs give
identical output, and an arena that came back different is a different
document.

## The format is the one the engine already uses

Space-separated decimal integers, which is what `cells/dump` writes and what
every `.ir` fixture holds:

```
7699109 1 8  0 143 0 0 -1 …  1 24 …  2 51 …
^magic  ^v ^n ^kind ^len ^cells…
```

A binary container would be smaller and would need a **second** agreement
between four languages about byte order and signedness. This needs none:
`sink-i32` is the only writer and it already agrees.

**The length comes before the cells**, so a reader that does not know a kind
can step over it without understanding it. That is the whole of forward
compatibility here and it costs one integer per section —
`an unknown kind is stepped over` is the row.

**The reader takes a `Cells`, not a `Blob`.** Turning `7699109 1 8 …` into
integers is the host's, for the reason D190 gives about the expansion loop and
D215 about `var()`: splitting on whitespace is trivial in every target, and
knowing what the integers *mean* is not.

## What travels

Every section is an arena kin owns. `sc-source` is a stylesheet's bytes, one
cell each, because a sheet's arenas hold token *ranges* into them — without the
bytes every declaration is an offset into nothing. `sc-font` is the same
argument for a face, and it is SPEC §5's: a parsed face travels so that a
serialized document renders on a machine that does not have the font installed.

A decoded image surface is **not** a section, and that is SPEC §5's line
unredrawn: a surface is host-native and is re-derived. Its encoded bytes travel.

## The rules a reader has to get right

| check | what it says |
| --- | --- |
| `a missing section is -1, not empty` | and `an empty section is 0, not missing` — a caller that conflated them would read a document with no stylesheets as one whose stylesheet is blank |
| `two sections of one kind are told apart by order` | three stylesheets means three of every sheet section |
| `an unknown kind is stepped over` | forward compatibility |
| `a wrong magic is refused` | it guards against reading an `.ir` fragment as a bundle, which is the mistake a person makes and not the one a disk does |
| `a wrong version is refused` | a future version may reuse a kind, and a reader that skipped unknown kinds would then read a known one *wrongly* — worse than refusing, because it answers rather than stopping |
| `a truncated header is refused` | three integers before anything |

Four mutations, each killed by a named check: ignoring `nth` loses the
order row, a missing section reading as empty loses one, dropping the version
check loses one, and ignoring an unknown kind's length loses six round trips.

**`bn-count` walks once rather than calling `section-at` with a rising `nth`.**
The obvious shape is wrong twice over: it is quadratic, and it *terminates only
if* `section-at` honours `nth` — so the mutation that broke `nth` did not turn
the gate red, it hung it. Progress should not depend on the thing being tested.

## What it does not cover

- **The computed styles and the parsed faces as sections.** The kinds are
  defined and the round trip is exercised for the DOM and a stylesheet; what
  a `Document` *contains* is P2.22's remaining half and needs the resolve
  phase to have produced it.
- **A version-2 reader.** There is one version and nothing to be compatible
  with yet; the skip rule is what makes that possible later.
- **Size.** A text format of decimal integers is several times the size of a
  packed one. That is a deliberate trade for having no second byte-order
  agreement, and it is worth revisiting when there is something big enough
  to measure.
