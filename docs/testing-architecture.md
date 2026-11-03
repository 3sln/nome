# nome — TESTING ARCHITECTURE

What the gates are now, measured; what a driver-shaped harness would change;
what it would not; and the order to do it in so that nothing is red in between.

`TESTING.md` designs the *acceptance* corpus — reftests, the Chromium
differential, the perceptual thresholds. **This document is about the other
thing**: the 139 `bb` gates that exist today, what they cost, and whether the
proposed driver-plus-script shape is better than what they are.

Every number below names the command that produced it. Where a claim in the
proposal turned out to be wrong, it says so.

**Five things this found, before any of the argument:**

1. **`bb identity` is red and has been.** Its Rust arm does not compile —
   `host/rust/src/nome.rs` calls `url::parse` with 7 arguments against kin's
   12 — and with that repaired it still differs from the Go arm by twelve
   whole bundle sections. §1.9.
2. **6,207 lines of hand-written embedder API are guarded by one hard-coded
   HTML document**, and `bb hosts` cannot see them: it reads `@kin:link:`
   annotations and those files carry zero. §1.6.
3. **About 70 % of the 56,926 lines of harness Go is an oracle**, not
   plumbing — a second implementation of the spec, in `math/big` and
   `float64`. A driver removes the other 25 %, not this. §1.4.
4. **`emit` is the cost, not the compilers.** 83–142 s per gate invocation
   against 5.0 s to build every module in Go and 23.4 s in Rust. §4.4.
5. **The engine never applies a `style` attribute.** `cascade.CcInline` is
   proved eleven times by `bb cascade` and called from no host layer. §1.7.

---

## 1. The current system, verified

### 1.1 The shape

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
bb tasks | tail -n +3 | grep -c .                      # 141
ls kin/scripts | grep -v '\.' | wc -l                  # 144
ls kin/scripts/*.go | wc -l                            # 128
```

**141 `bb` tasks** (before this document's own two). Two (`gen`, `emit`) are
tooling, so **139 gates**. On disk
that is 144 extensionless shell scripts (the three extra are `emit`, `gen`,
`destinations`); 6 of the 141 are meta-gates about the build rather than the
engine (`bench`, `drift`, `harnesses`, `hosts`, `scores`, and `rustc-arm`),
leaving **135 engine gates**. 127 of them have a paired `kin/scripts/<name>.go`;
the rest (`check`, `identity`, `tableends`, `throwcost`, `shaping`, `subset`,
`seams`) embed their program in a heredoc or are Python.

Each gate is, almost without exception:

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
./kin/scripts/emit                 # regenerate gen/{rust,go,java,csharp}
mktemp -d
for m in <a hand-written list>; do cp gen/go/$m/$m.go $work/$m/; done
printf 'module nome\n' > $work/go.mod
cp kin/scripts/<name>.go $work/main.go
cd $work && go run .
```

### 1.2 The module lists

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
# the same regex kin/scripts/harnesses:86 uses
grep -l 'for m in' kin/scripts/* | …
```

| | n |
| --- | --- |
| gates with a **hand-written literal** module list | **116** |
| gates with a **dynamic** list (`for m in $(ls gen/go)`) | 13 |
| gates with no copy loop at all | 6 |
| **total module-name mentions across the hand-written lists** | **1,095** |
| median list length | 4 |
| longest list | 92 (`check`, which keeps *three* parallel rosters in three spellings — `check:946` Go, `check:1661` Java `cp`, `check:2205` `javac`) |

Half the hand-written lists (58 of 116) are three or four names — `<self> cells
limits` — but the top five gates carry 274 of the 1,095 mentions.

**This is a verified bug source, and D561 is its record:** folding
`nome.logical` into the cascade added one `:require` and turned `bb cascade`,
`bb computed`, `bb ua` and `bb adjoin` red at once. `bb harnesses` structurally
could not see it, because it copies *every* emitted module before compiling.

**But the concern as I received it is now out of date.** D561 also fixed it:
`kin/scripts/harnesses` has a second section that reads each gate's literal
list out of the script, computes the transitive import closure of the
harness's *own* imports, and fails if the list is short. It reports:

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
  ok   every gate's module list is closed under what it imports
```

So the *hand-written list* problem is caught today — at the cost of a Python
block in `harnesses` that has to know each script's `for m in …; do` spelling,
skip `check`'s three-times-over shape, and skip dynamic lists. D487 said the
right thing at the time: **"the fix is to delete the lists rather than to
update them."** 13 gates have done that. 116 have not.

**And the bookkeeping has its own bug, found by adding one gate.**
`kin/scripts/harnesses` decides *whether* a `.go` file is a harness with an
**unanchored** `grep -q "cp kin/scripts/$name\.go …"`, and then reads *which*
files to copy with an **anchored** `sed -n 's|^cp kin/scripts/\(.*\.go\) .*|\1|p'`.
A `cp` line indented by two spaces — which is what it is when it sits inside
a `case` block — passes the first test and fails the second, and the gate
dies with `mv: … No such file or directory` rather than naming the script.
Two places that have to agree about one fact, and only one of them anchored:
which is this document's subject in miniature.

### 1.3 Languages per gate

Over the 141 tasks:

| arms | n | which |
| --- | --- | --- |
| **Go only** | **129** | everything not named below |
| Rust + Go + Java + C# | **3** | `check`, `limits`, `resources` |
| Rust + Go | 1 | `identity` |
| Rust only | 2 | `bench`, `rustc-arm` |
| no compiler | 6 | `drift`, `hosts`, `scores`, `seams`, `subset`, `tables` |

The brief's guess was close but not exact: `hosts` runs no compiler at all
(it is babashka reading annotations), `bundle` and `tableends` are Go-only.

So of 135 engine gates, **131 are single-language**. "One source, four
languages" is asserted by four gates.

### 1.4 What the harnesses are made of

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
wc -l kin/scripts/*.go            # 56926 total over 128 files, median 373.5
```

**56,926 lines of Go** — for scale, `kin/*.kin` is 131,718 lines and
`gen/go` is 145,328. The harnesses are **43 % the size of the kin sources
they test**, and any proposal has to account for them. Classified line by line
over the ten largest (12,011 lines, 9,571 of them code):

| | lines | share of code |
| --- | --- | --- |
| JSON / corpus parsing | 61 | **0.6 %** |
| string formatting, serialisation | 580 | **6 %** |
| arena / `Cells` plumbing and calls into `nome/*` | 1,783 | **19 %** |
| assertion and compare logic | 381 | **4 %** |
| **everything else** | **6,766** | **71 %** |

**The 71 % is the finding, and it changes the proposal's arithmetic.** It is
not boilerplate. It is a *second, independent implementation of the
specification*, written in Go on purpose, plus the invariants that exercise
it:

* `gridtrack.go` — `spanningFlex` 229 lines, `spanning` 223, `size` 205: a
  re-implementation of css-grid-2 §12.4–§12.7. Its own header says so.
* `convert.go` — 2,066 of its 2,164 lines are one `main` running colour
  conversions against an **arbitrary-precision oracle** (`math/big`), 89
  assertions over 207 module calls and 10 lines of plumbing.
* `surface.go` — a **float64** oracle for compositing, 1,306 lines of `main`.

A driver removes plumbing, formatting and corpus parsing. That is about
**25 %** of harness code. It does not remove the oracle, and an oracle is the
part that cannot be moved into kin without first giving kin arbitrary
precision and floating point (§4.3).

### 1.5 The corpora

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
du -sh test | tail -1             # 61M
ls test | wc -l                   # 109
```

Classifying the 135 engine gates by what they read:

| class | n |
| --- | --- |
| **document-shaped** (input is HTML or a document) | **13** |
| **corpus-row-shaped** (a table of rows) | **93** |
| **constructed-in-harness** (no corpus file; `main` builds the inputs) | **29** |

The 13 document-shaped gates are `absolute annot boxtree bundle cascade
computed conformance docurl engine identity selectors treeconf ua`.

Row counts for the large corpora:

| corpus | rows |
| --- | --- |
| `bidi` (`BidiTest` + `BidiCharacterTest`) | **582,552** |
| `normalize` (`NormalizationTest`) | 20,171 |
| `linebreak` (`LineBreakTest`) | 19,346 |
| `color4` | 8,132 |
| `conformance` (html5lib) | 6,810 |
| `treeconf` (`#data` blocks) | 1,885 |
| `words` | 1,944 |
| `cssparse` | 1,277 |
| `urls` (WPT `urltestdata.json`) | **893** |
| `graphemes` | 853 |
| `selectors` | 393 |
| `csstokens` | 185 case directories |

Two corpora are 91 % of every row in the repository.

### 1.6 The hand-written host layer, and what checks it

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
wc -l host/rust/src/*.rs host/go/nome/*.go host/go/port/*.go \
      host/go/resources/*.go host/java/nome/*.java host/csharp/Nome/*.cs
grep -c '@kin:link' host/*/*/*.*
```

| tree | lines | what checks it |
| --- | --- | --- |
| `host/rust/src/port.rs` + the three siblings | 816 | `bb hosts` (17 linked forms, four-way arity and agreement) and `bb check` |
| `host/*/resources` (four copies) | 835 | `bb resources` — one scenario, four arms, one answer line |
| **`host/rust/src/nome.rs`** | **2,547** | `bb identity` |
| **`host/go/nome/*.go`** | **3,660** | `bb identity`, `bb engine` |
| `host/java`, `host/csharp` embedder API | **0 — it does not exist** | — |

**6,207 lines of hand-written embedder API, and the only thing that compares
the two halves is one hard-coded HTML document in a heredoc at
`kin/scripts/identity:30`.** `bb hosts` cannot see them: it reads
`@kin:link:` annotations, and `host/rust/src/nome.rs`, `host/go/nome/*.go`
and every `resources` file carry **zero**.

It has already drifted, and I found two instances by reading:

* `Document.attr` and `Document.tag_name` are `pub` in Rust
  (`host/rust/src/nome.rs:413,422`) and **unexported** in Go
  (`host/go/nome/document.go:430,585`).
* Go exposes `Document.AddSheet(e, src, origin)`; Rust exposes a free
  `nome::add_sheet(d, src, origin, ctx)` — **different arity, different
  return, and only Rust can supply an encapsulation context.**

SPEC §8 says the API is "the same shape in all four languages, allowing for
spelling." Nothing measures that sentence.

### 1.7 One more thing nothing measures

`cascade.CcInline` — the kin function that puts a `style` attribute into the
cascade — is called from exactly one place in the repository:

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
grep -rn 'CcInline\|cc_inline' host/ kin/scripts/*.go
# kin/scripts/cascade.go:220
```

`host/go/nome/document.go:554`'s `case "style":` is the `<style>` **element**.
**The engine never applies a `style` attribute.** Eleven cases in
`test/cascade/cascade.json` prove that the kin is right; nothing notices that
the host never calls it. This is D560's finding — "a gate over a module is not
a gate over its use" — in a second place.

### 1.8 What it costs

Serialised on an M1 Pro, nothing else running, each command timed with
`python3 -c 'import time;print(time.time())'` either side
(`scratchpad/baseline.sh`):

| command | wall clock | result |
| --- | --- | --- |
| `kin/scripts/emit` | **142.5 s** | 169 namespaces × 4 targets |
| `bb harnesses` | 213.5 s | 127 harnesses compile |
| `bb drift` | 188.4 s | ok |
| `bb cascade` | 86.0 s | 405 of 405 |
| `bb identity` | 106.8 s | **FAIL — see §1.9** |
| `bb resources` | 131.4 s | 4 of 4 registries agree |
| `bb check` | 168.7 s | one source, four languages, one answer |
| `bb limits` | 138.3 s | ok |
| **one emit plus seven gates, serialised** | **1,175.6 s ≈ 19.6 min** | |

**All seven gates ran `emit` again, each for itself.** A cold emit is 142.5 s
and a warm one 83.2 s, so of those 19.6 minutes roughly **ten are emit** —
eight identical regenerations of a tree `bb drift` had already proved
current. The emit is the largest single item in every gate and *nothing about
it depends on which gate is running*. That is what a build cache is aimed at,
not the compiler: the compiler is 5.0 s (Go) and 23.4 s (Rust) for **every
module there is** (§4.4).

### 1.9 `bb identity` is red, and was red before any of this

The baseline run found it. The failure is in two layers:

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
  FAIL rust refused the host layer:
    error[E0061]: this function takes 12 arguments but 7 arguments were supplied
        --> nome_api.rs:2276:23   cfg_rec = url::parse(&mut out, …, -1);
    error[E0061]: this function takes 14 arguments but 9 arguments were supplied
        --> nome_api.rs:2281:17   docurl::document_base(…)
```

`kin/url.kin` gained five scratch arenas for UTS #46's `domain to ASCII`
(commit `5a518b6`). `host/go/nome/document.go:baseURL` was updated.
`host/rust/src/resources.rs` was updated. **`host/rust/src/nome.rs` was
not**, and *nothing compiles it*: `bb harnesses` builds Go only, `bb hosts`
reads `@kin:link:` annotations and that file has none, and `bb identity` is
the one gate that would notice.

I fixed those two call sites (five arenas, mirroring the Go half) because the
prototype's Rust arm cannot exist otherwise. **With them fixed the gate still
fails, on content:**

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
  FAIL the two Documents differ
    go   189923 bytes        rust 116119 bytes
    first difference at integer 4
      go   … resolved 12 7699109 1 41 0 416 0 0 0 -1
      rust … resolved 12 7699109 1 29 0 416 0 0 0 -1
```

41 sections against 29, and decoding both says exactly what the twelve are:

| | Go | Rust | sections |
| --- | --- | --- | --- |
| the presentational-hint sheet (`:where(pre[wrap])…`) | present | **absent** — `HintsSheet` exists only in the Go half | 5 |
| `sc-face` + `sc-font` | 1 face | **0** | 2 |
| `sc-image` + `sc-imagebytes` | 2 images | **0** | 4 |
| `sc-imageat` | present | **absent** | 1 |
| | | | **12** |

`host/rust/src/nome.rs:2523` computes `let sections = 4 + 5 * self.sheets.len()`
under a comment that reads:

> THE SECTIONS AND THEIR ORDER ARE THE GO HALF'S EXACTLY, because the gate
> compares the two byte for byte — a different order here would report a
> difference that is not one.

The Go half writes `4 + 5*sheets + 2*faces + 2*images + 1`. **The comment is
an assertion with nothing behind it, which is the thing this project's whole
gate discipline exists to prevent.** I have not fixed this; it is the resolve
phase's Rust half and is a real piece of work, not a call-site repair.

The prototype found the same divergence independently, from outside the
process, through a filesystem resolver instead of a hard-coded one (§3.2).

---

## 2. The proposal, evaluated concern by concern

### (a) "The driver removes the hand-written module lists entirely." — **Agree, but it is no longer the strongest argument.**

Verified: 116 gates keep a literal list, 1,095 names in total, and D561
records four gates going red at once from one `:require`. **But D561 also
added the closure check to `bb harnesses`, which catches exactly that**, so
the failure mode is now *noisy* rather than silent.

What remains true and is the better form of the argument: a driver needs
**one** module list, it is `$(ls gen/go)`, and it is closed by construction —
so `bb harnesses`' Python block, which must know each script's `for m in`
spelling and special-case `check`, stops being needed for every gate it
replaces. The prototype's list is `for m in $(ls gen/go)`, which the closure
check skips by design.

### (b) "Four native test suites are weaker than the identity gate; a four-language driver makes 'same subcommand, diff the bytes' total and cheap." — **Agree, strongly, and this is the biggest available prize — but for a reason the brief did not state.**

The brief's reason (expectations get written four times and drift) is right
and is not the main one. The main one is §1.6: **6,207 lines of hand-written
host code are compared by one document.** Four native test suites would add a
fifth, sixth, seventh and eighth place where an expectation is written. A
driver adds none: its entire output is SPEC §9.1's integer stream, and two
builds of it are compared with `cmp`.

The mechanism already exists and is proven — it is what `bb identity` does.
The prototype (§3) is that gate with the document taken off the command line
instead of out of a heredoc, and with `--stage`.

**Three things make this cheap that are easy to miss:**

1. `Sink`'s only writer is `sink-i32` (`kin/src/nome/lang.cljc`). A kin
   program *cannot* emit anything but integers, so a driver whose output goes
   through a `Sink` is byte-identical across targets **by construction**, not
   by discipline.
2. `nome.bundle` is already a complete self-describing container with a
   reader (`bn-count`, `bn-span`, `bn-load`) that skips unknown kinds. Stage
   selection is a filter over it, written once in kin.
3. SPEC §1 places command-line I/O over the library. D1197 also ships a thin
   Rust CLI; the integer-stage drivers described here remain test harnesses
   over the same library and Kin logic.

**One correction to the proposal.** SPEC §9.1 says the identity corpus is
**"serialized `Document`s, not HTML"** — precisely so the gate takes no
filesystem, no network and no agreement between four resolvers. A driver that
takes an HTML path and resolves resources is the *opposite* of that. The
resolution is that these are **two roles, not one**:

* **`driver produce`** — HTML + resources → a serialized `Document` (the
  bundle). Needs a filesystem and a resolver. Runs in **one** language; its
  output is committed as the corpus.
* **`driver consume`** — a serialized `Document` → stage output. Opens
  nothing, reads nothing, and is the thing run in four languages and diffed.

The prototype implements the first and the `--stage` filtering of the second;
it does **not** yet take a bundle as input, because no host layer has a
`Document::unmarshal` (§5, "what this does not solve").

### (c) "Many gates are not document-shaped." — **Agree, and the numbers are worse than the brief said, but this is an argument *for* the driver, not against it.**

Measured: **93 of 135** gates are corpus-row-shaped and **29** build their
inputs in code. Only **13** are document-shaped.

Two corrections to the brief's list: `bb logical` and `bb mathfn` have **no
corpus at all** — `test/logical/` and `test/mathfn/` hold only a `README.md`
and a vendored spec document; both build their cases as Go literals
(`logical.go:31,111`, `mathfn.go`'s `[][]int32` sweeps). So they are in the
29, not the 93.

The important observation is that **a row corpus is the easiest thing a
driver can serve, not the hardest.** `bb urls`'s 893 rows are a pure function
from (input, base) to components; `bb bidi`'s 582,552 rows are a pure
function from a class sequence to levels. The answer for each is a small
tuple of integers — which is exactly what a `Sink` writes. A subcommand
`driver rows --kind=url < rows` emitting one integer record per row is
*simpler* than the document path, because there is no resolver, no base URL
and no cache.

And it is where the four-language coverage gap is widest: today `bb bidi`,
`bb urls`, `bb linebreak`, `bb normalize` and `bb color` run in Go only. The
same corpora through a four-arm driver would be the largest single increase
in cross-target coverage available anywhere in this repository.

What a row driver does **not** solve is §1.4's 71 %: `bb convert`'s
arbitrary-precision oracle and `bb surface`'s float oracle are not rows and
do not become rows.

### (d) "kin can only express I32/Cells — no strings, floats or collections." — **The premise is wrong, and the corrected version changes the answer.**

What is *used* today:

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
for t in I32 U32 I64 F64 Bool Str Blob Sink Cells LayoutUnit; do
  printf "%-11s files=%-4s occurrences=%s\n" "$t" \
    "$(grep -lw $t kin/*.kin | wc -l)" "$(grep -ow $t kin/*.kin | wc -l)"; done
```

| tag | files | occurrences |
| --- | --- | --- |
| `I32` | 169 | 19,243 |
| `Cells` | 124 | 4,712 |
| `Blob` | 53 | 833 |
| `I64` | 20 | 335 |
| `Sink` | 6 | 18 |
| `LayoutUnit` | 2 | 3 |
| `Str`, `Bool`, `F64`, `U32` | **0** | **0** |

So the *observation* is right — 169 kin modules use integers, byte blobs and
integer arenas and nothing else. But `Str`, `Bool` and `F64` **already exist
as tags** in `kin/src/nome/lang.cljc`, with all four spellings; they are
simply unused. And the ceiling is not kin's: `nome.lang` declares its own
`i64`/`i32` cast forms with a four-target template each, and `nome.port`'s
forms are *annotations in the host files*. A vocabulary is 30 lines of
Clojure per form.

So the question is not "can kin express a test" but **"what vocabulary would
a test need, and what does each form cost."** §4.3 costs it.

**The part of the observation that survives and matters:** an oracle written
in kin is an oracle *in the same language as the thing it checks*, generated
from the same vocabulary, into the same four targets. For `bb convert`'s
`math/big` oracle that is a feature only if kin gains arbitrary precision;
for a *law* ("converting there and back is within 1 ulp"; "a track's base
never exceeds its growth limit") it is a feature already, because a law is
integer arithmetic and the four arms check each other.

### (e) "Resource resolution must stay behind the injected port; a `--root` registry should be one implementation, not a bypass." — **Agree without reservation, and the prototype is built that way.**

Two places count resolver calls, and the concern understates how load-bearing
they are:

1. **`kin/scripts/engine.go` — six distinct counters** closing over the
   embedder's resolver, asserting things like *"and the resolver was called
   once"* (`engine.go:157`), *"two images at one URL are read once"*, and a
   per-URL map proving an `image-set()` fetches **only the candidate it
   picks** (`engine.go:470–552`). These are SPEC §5.3 rule 7 — the *parsed*
   form is cached — and they are the sharpest tests in the repository.
2. **`Resources.Calls` is a field of the host registry in all four
   languages** (`resources.go:57`, `resources.rs:72`, `Resources.java:52`,
   `Resources.cs:48`), and `kin/scripts/resources.go:68` appends
   `calls:%d` to the answer line that all four arms must match byte for byte.
   **How many times the resolver was entered is already a cross-language
   conformance fact.**

The prototype's `--root=DIR` is `cfg.Resolver(scheme, …)` — one resolver
registered for one scheme, going through `resources.Resources`, so the cache
(rule 4), the parsed-form cache (rule 7) and the byte limits (§5.5) all still
apply. `--calls` prints the resolve count into the stream so it stays
observable from outside the process. A `--root` that read files directly
would have been a bypass and would have silently deleted rule 4 from every
gate built on it.

### (f) "Four-language-per-change would cost too much." — **The objection is real but it is aimed at the wrong thing, and the owner's correction is right: the fix is two modes.**

The cost is not the four compilers. Building **every module there is** takes
5.0 s in Go and 23.4 s in Rust (§4.4). The cost is **`emit`, at 142.5 s cold,
paid once per gate invocation** — seven times across the eight gates I timed,
for identical bytes each time.

So the owner's correction is right and the measurements make it sharper than
a workflow preference. Two modes:

* **§4.1 — the fast loop.** One target, selected by `NOME_TARGET` (default
  Go), with the build cached on a hash of `gen/`. A developer who has not
  changed a `.kin` file pays **zero** build and 16 ms per corpus case.
* **§4.2 — the bulk loop.** Every target, run periodically, asserting three
  separate things: that the arms are byte-identical, that the bytes match
  what is committed, and that every module builds everywhere.

What makes four-language identity affordable is therefore *not* four fast
compilers and *not* running it rarely — it is **not re-emitting**. That is
the change that pays for the rest.

---

## 3. The prototype

Committed:

| file | what |
| --- | --- |
| `kin/scripts/driver.go` | the Go arm — 441 lines |
| `kin/scripts/driver.rs` | the Rust arm — 415 lines, same subcommands |
| `kin/scripts/driver` | build both, compare their bytes; `build <dir>` caches |
| `kin/scripts/drivercascade` | a babashka runner over `test/cascade/cascade.json` |
| `test/driver/identity/` | `bb identity`'s document, laid out as a filesystem root |
| `bb.edn` | `bb driver` and `bb drivercascade` |
| `host/rust/src/nome.rs` | two call sites repaired so the Rust arm compiles (§1.9) |

### 3.0 Running it

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
bb driver                       # build both arms, compare their bytes  (~110 s)
bb driver go                    # the Go arm alone                       (~90 s)
bb driver build /tmp/d          # build only, leave the binaries behind
bb drivercascade /tmp/d         # 196 cascade cases through both arms    (~7 s)
bb drivercascade /tmp/d go      # through the Go arm alone               (~5 s)
```

Without a directory, `bb drivercascade` builds one for itself. With one, it
skips the emit entirely, which is the whole point of §4.1.

### 3.1 What it is

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
driver --stage=<parse|cascade|winner|bundle>
       [--base=URL] [--root=DIR] [--no-ua] [--calls]
       [--vw=N] [--vh=N] [--sheet=<origin>=<path>]…
       [--on=<id>] [--prop=<name>]…
       <input.html>
```

Its entire stdout is SPEC §9.1's integer stream. It formats no number, no
percentage and no string. Everything it does goes through the API SPEC §8
already exposes — `Config`, `Engine::expand`, `Document::resolve`,
`Document::marshal` — and then reads the bundle back with `nome.bundle`,
which is kin and therefore the same code in every target. The only
host-written parts are argument parsing, reading a file, and splitting a
string of decimals into a `Cells` — which `nome.bundle`'s own header already
says is the host's job.

Stages:

* `parse` — the DOM: `sc-nodes`, `sc-attrs`, `sc-text`.
* `cascade` — `sc-style` plus every sheet's five sections, because a style
  row names a sheet and a declaration and would otherwise index into nothing.
* `winner` — one section per `--prop`, holding the **bytes of the declaration
  that won** for `--on`. An empty section means nothing won, which is a
  different answer from a section that is absent.
* `bundle` — `Document::marshal()` verbatim.

### 3.2 What it proves

**1. One CLI, built in two languages, byte-identical — over a corpus, not one
document.**

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
kin/scripts/drivercascade <build-dir>
```
```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
  corpus      196 cases, 405 assertions
  answered    395 of 405 as the corpus says (97.5%)
  arms        go rust
  identical   196 of 196 cases byte-identical across arms
  cost        6.7s for 196 cases over 2 arm(s), 17ms/case/arm
```

`bb cascade` runs the same 196 cases in **one** language in **86.0 s**. The
driver runs them in **two** in **6.2 s**, because the build is not repeated
per gate.

**2. It reproduces an existing gate's corpus, and every gap is named.**

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
  10 disagreements, by cause: 6 inline, 3 medium, 1 context
```

Each of the three causes is a **host-layer gap the existing gate cannot
see**, because `kin/scripts/cascade.go` wires the stages itself and so never
calls the engine at all:

* **inline (6)** — `cascade.CcInline` is called from `cascade.go:220` and
  nowhere else. The engine's cascade collects `<style>` *elements* and never
  the `style` *attribute* (§1.7).
* **medium (3)** — `document.go:medium` sets `media.McPrint()`; the harness's
  `medium()` sets `media.McScreen()`. `@media print` and `@media screen`
  swap. nome is a print engine, so the *harness* is the odd one here.
* **context (1)** — Go's `Document.AddSheet(e, src, origin)` has no
  encapsulation-context parameter; Rust's free `nome::add_sheet(d, src,
  origin, ctx)` does.

`drivercascade` fails on any disagreement outside those three classes, so the
number is a floor rather than a note.

**3. The existing gate and the new path produce the same bytes — exactly.**

`kin/scripts/identity` builds its document from a heredoc and answers its five
resources from a `switch` written twice, once per language. The driver reads
the same document off disk and the same five resources out of
`test/driver/identity/` through `cfg.Resolver(scheme, …)`. Comparing the
gate's own `d.Marshal()` against `driver --stage=bundle`
(`scratchpad/compare-identity.py`):

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
identity's first line:      'resolved 12'
identity's bundle:          185714 bytes, 55670 integers
driver --stage=bundle:      185714 bytes, 55670 integers
IDENTICAL -- byte for byte
```

**The resource path is a different one and the document is the same one.**
That is the claim `--root` has to make to be a port implementation rather than
a bypass: it goes through `resources.Resources`, so rule 4's cache, rule 7's
parsed-form cache and §5.5's byte limits all still apply, and both arms report
the same `resolved 12` the gate's in-memory resolver does. `--calls` puts that
count in the stream so it stays observable from outside the process.

*And the fixture itself is generated from the gate script rather than
transcribed*, because the first attempt was transcribed and put six extra
zeros in the font — a difference the comparison found 55,444 integers in. A
fixture copied by hand from the thing it is supposed to reproduce is a second
copy of a fact, which is this document's subject for the third time.

**4. It found `bb identity`'s content divergence independently.**

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
kin/scripts/driver
```
```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
  ok   --stage=parse : go and rust agree on 1405 integers
  ok   --stage=winner: go and rust agree on 14 integers
  ..   --stage=cascade: DIVERGES -- go 54029 vs rust 31944 integers
      first difference at integer 2
        go   … 7699109 1 31 9 752 2 165 0 1
        rust … 7699109 1 26 9 752 2 165 0 1
  ..   --stage=bundle : DIVERGES -- go 55670 vs rust 33346 integers
      first difference at integer 2
        go   … 7699109 1 41 0 416 0 0 0 -1
        rust … 7699109 1 29 0 416 0 0 0 -1
  ok   one CLI, built twice, answers the same bytes where the hosts agree
```

Same document, same twelve missing sections, reached through a different
resource path. And the split is informative in a way the existing gate's one
number is not: **`--stage=winner` agrees across the two arms even though
`--stage=cascade` does not**, because a winning declaration is a projection
the missing hint sheet does not reach. A gate that compares only whole
documents cannot say that.

### 3.3 What it does not prove

* **It is not four languages.** Java and C# have no embedder API at all
  (§1.6), so a *document* driver cannot be built there today. The blocker is
  named and measured: 2,547 lines of Rust and 3,660 of Go, twice more.
* **It does not consume a serialized `Document`.** SPEC §9.1 wants the corpus
  to *be* bundles; the driver produces one and nothing reads one back
  (§5.3).
* **`--stage=bundle` and `--stage=cascade` are diagnostics, not assertions**,
  and will stay so until the Rust half writes the resolve sections and adds
  the hint sheet. They are printed on every run so the number cannot quietly
  get worse.
* **It reproduces one gate's corpus, not 139.** The row corpora (§2c) and the
  constructed-in-harness gates (§4.3) are argued for, not demonstrated.
* **`--stage=winner` cannot ask about a custom property.** A custom
  property's key is assigned per document by `custom/cp-register` into the
  document's own `cnames` arena, and `propname/property-row` alone does not
  know it — so `--prop=--k` always answers empty rather than answering
  wrongly. `test/cascade` declares no custom property, so nothing in §3.2's
  numbers depends on this; it is the same negative-key trap D559 records,
  and closing it means carrying `cnames` in the bundle.
* **It does not measure a four-language run's cost**, for the same reason as
  the first bullet. §4.4's four-arm figure is an extrapolation from the
  measured Rust and Go compiles plus `bb limits`' and `bb check`'s Java and
  C# arms, and it says so.

---

## 4. The proposed end state

### 4.1 The fast loop: one target, and the developer picks it

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
bb t <gate>…            run these gates on $NOME_TARGET (default: go)
NOME_TARGET=rust bb t cascade
```

A gate becomes a **corpus plus a script**, and the script runs the driver.
The driver is built **once per emit**, not once per gate, into a cache keyed
by the hash of `gen/`:

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
.cache/driver/<hash-of-gen>/driver-go
```

`kin/scripts/driver build <dir>` already does this; what the end state adds
is the keying, so that a developer who has not changed a `.kin` file pays
**nothing** — no emit, no compile — and a run of twenty gates is twenty
corpus walks over one binary. Today twenty gates is twenty emits.

Selecting the target is one environment variable because that is the only
thing a developer changes while iterating. The default is Go, because it
compiles fastest — 5.0 s against Rust's 23.4 s for the same 169 modules.

**The prototype already has the selection, if not the cache.**
`kin/scripts/driver go` builds and compares the Go arm alone, and
`kin/scripts/drivercascade <dir> go` runs the corpus through it alone. With a
pre-built directory that is **4.6 s for 196 cases in one arm** and **6.2 s in
two**, against `bb cascade`'s **86.0 s** for the same cases in one — and the
two figures being so close is itself the point: at 16–23 ms a case the run is
dominated by process startup, not by the engine, so a second arm is nearly
free. What is missing is only the keying of the build directory on `gen/`,
which is `shasum` over `git ls-files gen/` — the line `kin/scripts/drift`
already uses.

### 4.2 The bulk loop: every target, and what it asserts

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
bb bulk                 every corpus, every target, diff the bytes
bb bulk --arms=rust,go
```

Three claims, and they are different:

1. **Identity.** For every corpus row and every stage, the four arms' bytes
   are equal. This subsumes `bb identity` and generalises it from one
   document to every corpus in `test/`. It needs no expectations at all — a
   difference *is* the failure.
2. **Correctness.** The bytes match what is committed. This is the
   expectation, written **once**, in one file, in the format the driver
   writes. It is what today's `%d of %d` lines are, made comparable.
3. **Buildability.** Every module compiles in every target — which is
   `bb limits`' question and stays its own gate, because a driver that does
   not link a module says nothing about it (D517).

The owner's framing is right and it changes the economics: identity is a
*periodic bulk validation*, not a per-change tax. §4.4 has the measured
numbers for both modes.

### 4.3 Unit tests in kin, and the vocabulary each needs

This is proposal item 1, costed. A `nome.test` vocabulary beside `nome.lang`
and `nome.port`, with the same shape: a `:tags` map, a `:forms` map, and
`kin.lang/call` templates for anything that is one expression per target.

| form | what it emits | cost |
| --- | --- | --- |
| `Str` tag | exists already in `nome/lang.cljc`, unused | **0** |
| string literals | a `:literal-tag` arm returning `Str`, plus one render; all four spell a double-quoted string alike, so escapes are the only work | ~20 lines |
| `deftest` | `func TestX(t *testing.T)` / `#[test] fn x()` / `@Test public void x()` / `[Fact] public void X()` — a shape form with a four-arm `case`, modelled on `kin.lang`'s `go-defn`/`defn-form` pair | **~120 lines** of Clojure, plus ~15 in `nome/targets.cljc` for a second `:path` so a test namespace lands beside its module |
| `assert-eq`, `assert-true`, `fail` | `kin.lang/call` templates over **host port functions** (`port.AssertEq(t, …)`, `assert_eq!`, `assertEquals`, `Assert.Equal`) | ~10 lines of Clojure each, plus **~30 lines per language × 4** for the port halves, once |
| test discovery / a runner | `go test ./…`, `cargo test`, `mvn test`, `dotnet test` — four invocations in one script | ~60 lines of shell, once |

That is a **real** and **bounded** cost: roughly 300 lines of Clojure and 120
of host code, one time, to get `bb test` running four native suites.

**What it buys, and what it does not.** It buys the thing a driver cannot:
a failing *unit* names a function, not an integer offset in a 40,000-integer
stream. It buys running the same assertion on four runtimes, which catches
the C# shadowing and Java signedness classes the gate-selection note records.

It does **not** buy an oracle. §1.4's 71 % is `math/big` and `float64`, and
moving `bb convert` into kin means a bignum vocabulary — a `Big` tag over
four host bignum types plus ~8 port forms — before a line of the oracle can
be written. That is a bigger project than the test vocabulary and it should
be costed separately if it is ever wanted.

**So the recommendation is a split, not a replacement:**

* **kin unit tests** for *laws and invariants* over kin functions — the
  things `bb lu`, `bb geom`, `bb adjoin`, `bb logical`, `bb wm`, `bb mathfn`,
  `bb cspace`, `bb strut` already assert by constructing cases in Go. That is
  **29 constructed-in-harness gates**, and every one of them is a kin
  function fed literal integers and checked against literal integers.
  They are the cheapest possible migration and they gain four arms.
* **the driver** for everything corpus-shaped: 93 row gates and 13 document
  gates.
* **the existing Go harness** for the oracle-heavy ones, until and unless kin
  gains the arithmetic. `convert`, `surface`, `gridtrack`, `mix`, `gradient`,
  `transform`, `blur`, `pow`, `raster` — 9 gates, and they are the biggest
  files.

### 4.4 What it costs

Measured, on an M1 Pro, serialised:

| | measured | how |
| --- | --- | --- |
| `kin/scripts/emit`, cold | **142.5 s** | timed around it |
| `kin/scripts/emit`, warm | **83.2 s** | timed around a later run |
| the Go arm: copy 169 modules + `go build` | **5.0 s** | `scratchpad/build-noemit.sh … go` |
| the Rust arm: copy 169 modules + `rustc -O` | **23.4 s** | `scratchpad/build-noemit.sh … rust` |
| **`kin/scripts/driver`: emit + both arms + the comparison** | **104.5 s**, of which **80 % is emit** | timed around it |
| 196 cascade cases, **one** arm | **4.6 s** (23 ms/case/arm) | `drivercascade <dir> go` |
| 196 cascade cases, **two** arms | **6.2 s** (16 ms/case/arm) | `drivercascade <dir>` |
| `bb cascade`: the same 196 cases, **one** arm | **86.0 s** | baseline |
| one emit plus the seven gates I ran, serialised | **1,175.6 s** | baseline |

**The compiler is not the cost. `emit` is.** Building *every* module in Rust
— all 169, `-O` — is 23.4 s, and in Go 5.0 s. Running 196 real documents
through both binaries afterwards is 6.2 s. What costs 83–142 s is regenerating
`gen/` from the kin sources, and **every one of the 139 gates does it, every
time**, to produce bytes that `bb drift` has already proved are the bytes in
the working tree.

So the two modes fall out of the arithmetic rather than being a compromise:

**The fast loop** — one target, build cached on the hash of `gen/`:

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
gen/ unchanged       0 s build  +  0.016 s × cases
gen/ changed        83 s emit   +  5 s go build  +  0.016 s × cases
```

A developer iterating on a `.kin` file pays the emit once and then runs every
affected corpus for free. Today they pay it per gate: the seven gates above
ran `emit` seven times, for identical bytes.

**The bulk loop** — all four arms. The four-arm build cost is not measured
here (there is no Java or C# driver to build), but `bb limits` compiles every
module in all four in **138.3 s including its own emit**, so the four
compiles together are on the order of **70 s**, once. Extrapolating the
measured 16 ms/case/arm, a four-arm run of all 196 cascade cases is ~13 s.

That is the shape the owner's correction describes, and the numbers support
it: **cross-target identity is a periodic bulk validation that costs about a
minute of compiling plus seconds of running, not a per-change tax.** What
makes it affordable is not four fast compilers; it is not re-emitting.

---

## 5. What this does **not** solve

Stated so it is not mistaken for coverage.

1. **It does not remove 71 % of the harness code.** The oracle stays. A
   driver removes plumbing, corpus parsing and formatting — about a quarter
   of `kin/scripts/*.go`.

2. **It does not give Java or C# an embedder API.** `host/java` and
   `host/csharp` hold a `Port` and a `Resources` and nothing else. A
   four-language *document* driver is blocked on 2,547 + 3,660 lines of
   hand-written host code being written twice more. A four-language *row*
   driver is not blocked on anything — it needs only the port, which all four
   have. **That is why the row corpora should be migrated first.**

3. **It does not make SPEC §9.1's corpus.** §9.1 wants *serialized
   `Document`s* as the corpus, so the gate takes no filesystem and no
   resolver. The driver produces a bundle; nothing reads one back. A
   `Document::unmarshal` in each host layer is a separate, prior piece of
   work, and until it exists every document gate still depends on four
   resolvers agreeing.

4. **It does not check that the four host layers have the same shape.**
   SPEC §8 says they do; `bb hosts` reads only `@kin:link:` annotations, of
   which the embedder API has zero; and the two implemented halves have
   already drifted (§1.6). A driver makes the drift *visible* — the same
   subcommand has to compile against both — but it does not enumerate it. A
   `bb api` that compared exported signatures is a separate small gate and
   would be worth more than it costs.

5. **It does not notice a kin function nothing calls.** `cascade.CcInline` is
   proved 11 times by `bb cascade` and called by no host (§1.7). D560 named
   this class. Neither a driver nor a unit test finds it; a reachability
   check over `gen/` and `host/` would.

6. **It does not replace `bb limits` or `bb drift`.** D517's distinction
   holds: a driver asks whether four languages *agree on an answer* and
   compiles what the answer needs; `bb limits` asks whether four languages
   can *build what kin emits*, and only `$(ls gen/go)` over four compilers
   answers that. `bb drift` is a post-commit git question and is unrelated.

7. **It does not make the corpora faster.** `bb bidi`'s 582,552 rows are
   582,552 rows through whichever arm runs them. What changes is that they
   can be run through four.

8. **It does not address mutation testing.** Every mutation pass is still a
   script written fresh (parking lot, entry 6), and the process-group kill it
   needs is unrelated to any of this.

---

## 6. The migration, staged so nothing is red in between

Each stage is independently committable and leaves every existing gate
untouched until its own last step.

**Stage 0 — the driver exists beside the gates.** `kin/scripts/driver{,.go,.rs}`
and `kin/scripts/drivercascade`, added, with a `bb driver` task. Nothing is
deleted. This is what the prototype is.

**Stage 1 — the build cache.** `kin/scripts/driver build` keys its output on
a hash of `gen/`, so a gate run that changes no `.kin` file skips the
83–142 s emit and both compiles. *This is the single largest wall-clock win available
and it is independent of everything else.* It can be applied to the existing
gates too, by making `kin/scripts/emit` a no-op when `gen/` already matches
the sources.

Below `driver build`'s own cache sits Go's: every OTHER gate builds its own
generated code in a fresh `mktemp -d`, a new absolute path each time, and Go's
action id folds that path in — so without help, the SAME gate run twice on
the SAME tree misses its own cache from a moment ago. D1080 gives nome's
gates a GOCACHE of their own (`.cache/go-build`, instead of the machine-wide
`~/Library/Caches/go-build`) built with `GOFLAGS=-trimpath`, which normalises
the recorded path and turns that miss into a hit (measured on `bb engine`: a
second run on an unchanged tree added zero new cache files where it had
added hundreds before), and bounds both it and `kin/scripts/driver`'s own
`.cache/driver` by age and by total size — all set once in `bb.edn`'s
`:init` for every `shell` a task runs; see `bb.edn` and `kin/scripts/driver`
for the thresholds and their env var overrides.

**Stage 2 — the row driver, and Java and C# arms for it.** A
`driver rows --kind=<gate>` subcommand reading a corpus on stdin and writing
one integer record per row. It needs only the `Port`, which all four
languages have, so this is where four-arm coverage arrives first. Migrate
in this order, largest coverage gain first: `urls` (893), `graphemes` (853),
`words` (1,944), `normalize` (20,171), `linebreak` (19,346), `bidi`
(582,552). Each migration is: add the subcommand, add the expectation file,
run old and new side by side until they agree, then replace the `bb` task.

**Stage 3 — the kin unit vocabulary.** `nome.test` per §4.3, applied first
to the 29 constructed-in-harness gates, which are laws over integers and need
no oracle. Old gate and new suite run together for one commit each.

**Stage 4 — the document driver.** Only after `Document::unmarshal` exists in
Rust and Go, so that §9.1's "serialized `Document`s, not HTML" is honoured:
`driver produce` writes the corpus, `driver consume` reads it. The 13
document gates move one at a time.

**Stage 5 — delete.** A gate is deleted only when its replacement has been
green in the same commits for a while and the numbers match. The module list
closure check in `bb harnesses` shrinks as the scripts it reads disappear.

**Not on the path:** rewriting the oracle-heavy gates, and any host-layer
work beyond `unmarshal`. Those are separate decisions with their own costs.

---

## 7. Where this document disagrees with the proposal

Collected, so the disagreements are not buried.

1. **"Most end-to-end testing via the driver CLI + a bb script" overstates
   the reachable fraction.** 29 gates build their inputs in code and are
   better served by kin unit tests; 9 of the largest carry an oracle that
   would need a bignum and a float vocabulary before it could move. The
   driver's natural territory is 93 row gates and 13 document gates — which
   is most of them *by count*, and about a quarter of them *by harness line*.

2. **"A black-box driver taking an input HTML path" is the wrong shape for
   the identity gate**, by SPEC §9.1's own reasoning. It is the right shape
   for *producing* that gate's corpus. Two subcommands, not one.

3. **The hand-written module lists are already guarded** (D561). Deleting
   them is still right; it is a simplification, not a bug fix.

4. **`bb logical` and `bb mathfn` are not corpus gates.** They have no
   corpus.

5. **kin's expressiveness is not the constraint the brief assumed** — but the
   *oracle* is, and that is a harder problem than a vocabulary.

6. **The four-language identity gate is not a thing to build; it is a thing
   to repair.** `bb identity` already claims it, for two of the four, on one
   document — and it is red in two independent ways that nothing else could
   have reported. Whatever is decided about the rest of this document, the
   cheapest available improvement in coverage is to make that gate green and
   to run it.
