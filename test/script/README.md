# Script itemization

A shaper shapes one script at a time and a font is chosen per script, so text
has to be cut into runs before anything can be shaped — and where the cuts fall
decides which glyphs come out.

`bb script` exits non-zero on any failure. **3,342,444 assertions**: the three
tables against the UCD files they were generated from, for every one of the
1,114,112 code points, and 107 run cases.

Unicode 18.0.0 and ICU, fetched 2026-09-18:

| file | sha256 |
| --- | --- |
| `Scripts.txt` | `0071fd81b6aeae25f6e8bce8efec3066a6476a91b49bdb2f52dc76e817862a6a` |
| `ScriptExtensions.txt` | `5c9d34a922f687726f2a8bcf57d49f905987e51f1b21b58c95a00fbe255cec23` |
| `PropertyValueAliases.txt` | `06c4c8eaf7b0bf34abe73b113da1215bd784ac254d4c223600b90267caa4bbbd` |
| `EastAsianWidth.txt` | `a0cf29eacd00cfcaec4381c6b7c281685f18dbb4e7ff82b4076ccb342ca839aa` |
| `uscript.h` | `f9c56142c7ddd79ea73e90b06d2549bcfe8c257556204ea625d0e7276e7cee52` |

## UAX #24 does not give an algorithm

It defines Script and Script_Extensions, and then, of the characters whose
script is Common or Inherited, says only that

> programs must resolve any of the special Script property values … based on
> the context of the surrounding characters

and that

> paired punctuation … belongs to the enclosing or outer level of the text.

That is guidance, not a procedure. There is no conformance file and there is
nothing to be conformant to.

So the procedure here is **Blink's**, ported rule for rule from
`third_party/blink/renderer/platform/fonts/script_run_iterator.cc`, and its
tests are the corpus — `runs.txt` is `script_run_iterator_test.cc` as data.
nome's goal is parity with Chromium, and this is one of the places where a
defensible algorithm of our own would give different glyphs for the same text.

## The script numbers are ICU's, and that is load-bearing

The rule that picks between two candidate scripts compares them **as
integers**:

    if (dst.at(0) == USCRIPT_LATIN || dst.at(i) < dst.at(0))
      std::swap(dst.at(0), dst.at(i));

— lowest number wins, except that Latin always loses. ICU's `UScriptCode` is a
historical ordering: Arabic is 2 because it was early, Bengali is 4, Devanagari
is 10, Latin is 25, Syriac is 34. So *Bengali beats Devanagari* for a character
shared between them, and Blink's own test says so in as many words:

> At the moment, getScripts() treats the script with the lowest script code as
> 'true' primary, and BENG comes before DEVA in the script enum so that we get
> BENGALI. Taking into account a Unicode block and returning DEVANAGARI would
> be slightly better.

A numbering of our own — alphabetical by script code, say — would change that
answer. `kin/sctable.kin` therefore reads the numbers out of a vendored
`uscript.h` rather than inventing them, and `kin/scripts/script.go` reads them
a second time to check the table.

It also means `sc-ranges` is the one generated table that does **not** use the
`class 0 is the default` convention the others share (D281): its default is
Unknown, which ICU numbers 103, and renumbering to make the convention fit
would change what the text says.

## Three things the tables must say, and one Blink patches afterwards

`Script` is one value per code point. `Script_Extensions` is a *set*, and its
default is the set containing just the Script value — which is what lets one
lookup answer both. The sets are stored sorted by script number, once each, in
a pool.

The third is `East_Asian_Width`, and it is there for one rule. Most CJK
punctuation carries the Han scripts in its Script_Extensions, but the halfwidth
and fullwidth forms must have the same properties as their canonical
equivalents, which are not East Asian — so they arrive as plain Common and
split a run of CJK punctuation down the middle. Blink patches that at the
opening bracket, from the East_Asian_Width property, with a TODO asking Unicode
to change the data instead (crbug.com/1273998).

Only open brackets reach that rule and they are all assigned, so the block
defaults `EastAsianWidth.txt` states **in prose** — unassigned CJK code points
are `W` — are not folded in. The `# @missing:` line says `N` for everything and
that is what both readers honour. A later consumer that cares (CJK line
breaking, `text-combine-upright`) will have to.

## Neither the fixtures nor any corpus covers the tables

`bb bidi` learned this the hard way and the lesson was recorded rather than
fixed in one place (D282, D286): a corpus exercises the code points it happens
to contain, which is a few thousand, and a table can be truncated or shifted by
a row everywhere else — which is most of Unicode.

So this gate checks all three tables against the UCD for every code point
before it runs a single case, and the parse is a second, independent one: the
generator is Python and the harness is Go, so a mistake has to be made twice in
two languages to pass.

## The brackets are fixed up backwards

A bracket belongs to the text around it, and what that text is is not known
until the run ends. So an opening bracket is pushed onto a stack with no script
and given one retroactively when the run resolves — with one exception that
reads oddly and is deliberate: an opening bracket that *ended* the run belongs
to the next run, not the one that just finished.

Two more details of Blink's that are ported rather than tidied:

* **The matched opening bracket stays on the stack.** Closing pops everything
  *above* the match and leaves the match itself. It is not obviously intended,
  but it is what Chromium does.
* **The common preferred script outlives the run.** It is set the first time a
  Common character says what it prefers and read by every later run that
  resolves to Common — including runs several boundaries later.

## The lookahead is not for convenience

A combining mark whose Script_Extensions do not contain the current script must
be able to stop the character *before* it from joining the run. Blink's own
example: a run of Latin, then a digit (Common, so it would join anything), then
a mark that is only valid for Indic scripts — the digit belongs with the mark,
not with the Latin. So the iterator holds one character of lookahead and pushes
an Inherited character's scripts back onto a Common one.

## What is not ported

**The fast path.** Blink keeps a per-script bitmap of code points that cannot
end a run, so it can skip the set arithmetic for long stretches of one script.
Its own comment says it has no effect on the answer, and the subtlety it
carries — a bitmap of "inherited but not common" characters, to back up one
character when the skip went too far — exists only because of the skipping.
What is here is the slow path, which is the definition.

**Font fallback.** Itemization also splits a run when no face covers a
character, and that needs the font set closure (SPEC §2.1), which does not
exist yet. P3.8b.

## Twenty-four mutations, and what Chromium's own suite does not cover

Each mutation is a single edit to `kin/script.kin` or `kin/sctable.kin`, run
against the whole gate; the sources are restored and compared byte for byte
afterwards. Six survived the first pass, and none of them was an equivalent
mutant — **every one was a rule Blink's tests do not exercise**, which is what
you would expect of a suite written alongside the rules rather than against
them.

| # | mutation | closed by |
| --- | --- | --- |
| M2 | a real primary script is not moved to the front | `PrimaryScriptGoesToTheFront`, U+0375 |
| M3 | a Common primary with one extension does not keep Common in front | `CommonWithOneExtensionStillMatchesAnything`, U+16EB |
| M4 | Latin is not demoted when several scripts remain | `LatinIsTheLastResort`, U+02CD |
| M11 | the intersection keeps every member of the current set | a mock case |
| M15 | a closer matches the oldest opener rather than the newest | a mock case |
| M16 | closing pops the matched opener too | a mock case |

The other eighteen were caught: the Katakana normalisation, the
lowest-number promotion, the Inherited ordering, the common preferred script
and its use in resolution, the Common-run takeover, the singleton test, the
fallback to the next character's priority, the East Asian bracket patch, the
bracket depth limit, the Han relaxation at a closer, the closer taking its
opener's script, both halves of the fixup, the lookahead push-back, the
priming with Common, and a wrong row at the head of either table.

The three mock cases are the ones that could not be written with real text:

* **M11** wants a run whose candidate set is over-broad to make a *later*
  decision differently — `<lhg><gh><lg>h` keeps Greek and Han where the
  intersection is right and Greek, Han and Greek where it is not, and the
  trailing `h` then continues a run it should have ended.
* **M15** wants two open brackets of the same character that resolved to
  different scripts, so that matching the oldest rather than the newest shows.
* **M16** wants one opener matched by two closers, which is only observable
  when the run between them has moved on.

Two of the real-text cases are worth reading for the numbering alone. U+0375
is Greek with Script_Extensions Coptic and Greek, and Coptic is 7 against
Greek's 14 — so without the primary-to-front rule a Greek numeral sign starts
a Coptic run. U+02CD is Common with Latin and Lisu, and Latin is 25 against
Lisu's 131 — so without the Latin demotion it starts a Latin run.

## The mock data

Twelve of the cases use Blink's `MockScriptData` rather than real text, because
the cases that pin the set arithmetic down cannot be written with real
characters — `crbug.com/527329` is Chromium's own note to itself about that.
In the mock language a character is `l`, `h` or `g` for Latin, Han or Greek,
`c` for Common, `i` for Inherited, `?` for Unknown, `(`, `)`, `[`, `]` for
brackets, and `<…>` for a character with several scripts: `<lh>` is Latin then
Han, `<(lg>` an open bracket that is Latin then Greek.

`sc-itemize` takes the script data as an **input** — the bracket kinds, the
paired code points, the East Asian flags and the script sets — and `sc-runs` is
the thin layer that fills them from the tables. That is what lets the gate
drive the algorithm with sets of its own, and it is the same seam Blink has as
a `ScriptData` interface.
