# nome — ROADMAP

The live tracker. `SPEC.md` says what nome is and changes only when a decision
changes; this file says what is being built, in what order, and why that order.
Steps, ideas and decisions get added here as work happens.

**Status keys:** `[ ]` not started · `[~]` in progress · `[x]` done ·
`[!]` blocked · `[?]` open question, must be answered before the item starts.

---

## The ordering principle

**Every target exists from day one; every *host layer* does not.**

kin makes a fourth target nearly free once the vocabularies speak it — the cost
is the vocabulary arms, paid once. What is *not* free is the hand-written host
layer per language: ports, build, bindings. So the core generates into Rust, Go,
Java and C# from the first commit, and the host layers arrive in order: Rust,
then Go, then Java and C#.

The reason Go comes second rather than last is that it is the **proof the kin
arrangement works at all**. Rust alone proves nothing about portability; Java and
C# are close enough to each other that a third of the same family would not
either. Go is the different one — different error model, different generics
story, no exceptions — so if the design survives Go it survives.

And the corollary, which decides Phase 1: **the cross-target identity gate must
exist before the second host layer does.** Adding a target after four stages are
written is how a project finds out in month six that shaping does not port.

---

## Phase 0 — Foundations

No layout. The goal is one trivial `.kin` source becoming four modules that
compile, run, and agree.

- [x] **P0.1 — kin namespace-grouped vocabularies.** Several maps share a
  `:namespace`; resolution walks the group for one that speaks the current
  target. **Landed** in kin at `2f4812c`..`a42628d`. `bb test` 252 assertions,
  flint `check-kin` byte-identical across 94 sources, and `examples/go` now takes
  its Java shape forms from `kin.lang` while contributing only Go arms — which is
  exactly the shape P0.3 needs.
> **Ordering correction (found while starting work).** P0.3 comes *before* P0.2:
> `^:throws` changes `defn`'s signature and every call site, so a Go `defn`,
> `return` and call have to exist before they can be given `(T, error)`. P0.2 is
> written first below because it was decided first, which is not the same thing.

- [x] **P0.2 — The Go error model.** **Decided** (SPEC §3.2): Go follows Rust —
  and **P0.2e is answered**: kin never constructs a failure, because every one
  originates at a port and kin only propagates. None of its three options had
  to be picked; what had to be built was the piece the fourth answer needed,
  which is a way for a host-linked form to say it can fail (D138, D139).
  *Depends on P0.3a.*
  `^:throws` gives `(T, error)`, and what Rust's `?` expands to is generated.
  No source change; `^:throws` already means what is needed. Sub-tasks:
  - [x] **P0.2a** — `(T, error)` / `error` signatures for `^:throws`. kin `fb7ad95`.
  - [x] **P0.2b** — statement-position expansion. kin `fb7ad95` + `b8e1d61`.
  - [x] **P0.2c** — expression-position hoisting through `kin/before!`, with
    per-function temp numbering. kin `b8e1d61`. `(+ (f a) (g b))` hoists both
    calls in order and the expression becomes `t1 + t2`.
  - [x] **P0.2d** — `:zero` on the tag, for `:go`. kin `fb7ad95`, and it refuses
    by name when absent. Demanded only of functions that can FAIL — the first
    version asked every function with a return type, which refused tags that
    never needed the data. A tag belongs to the project,
    so kin.lang's Go arm *reads* it and cannot supply it — so it must **fail by
    name when a tag lacks one**, never emit nothing (the silent-empty-string
    class kin keeps removing). nome supplies `:zero` on every tag it defines, as
    ordinary practice: a tag without one cannot be the return of a fallible
    function, which makes it incomplete rather than merely unannotated.
  - [x] **P0.2e** — error construction. **ANSWERED, and the answer is that
    the question was misplaced: kin never constructs one and does not need
    to.** It is the fourth possibility below, and it now has a case that tests
    it rather than an argument that predicts it — `resource-get` returns
    `Result<Vec<u8>, String>` in Rust and `([]byte, error)` in Go, throws in
    Java and C#, and kin generates the propagation at every call site from
    `:throws true` in the annotation. The HOST built the failure; kin carried
    it. See P2.2 and kin `8a4a0cb`.

    None of the three options below was picked, and none has to be. The one
    thing that had to be built was the missing piece the fourth answer needed:
    **a host-linked form had nowhere to say it can fail**, because it
    registers a template and a template describes a spelling. It says it in
    the ANSWER now, beside the template, which is also where kin can compare
    it across the four host trees.

    The original reasoning, kept because it is what the answer was chosen
    against: `kin.lang` constructs no error for ANY target: `^:throws` gives
    Rust `Result<T,String>` and Go `(T, error)`, and `return` fills the success
    slot, but nothing anywhere builds a failure. flint originates one through
    its own vocabulary — `'throw-str (core/call {:rust "{0}.throw_str({1}, &{2})"
    …})`, a host function the subject declares.

    So the obvious move is "nome supplies `fail` in P0.5". **That does not work
    as stated**: Go's `fail` must emit `return <zero>, errors.New(msg)`, and the
    zero is `:go-zero`, which `go-defn` scopes as a kin.lang INTERNAL. A nome
    form reading it would couple to an undocumented key.

    Three ways out, none obviously right, so not guessed:
    - **kin.lang provides `fail`**, with the throw expression coming from the
      TARGET descriptor where kin cannot know it — as `:forward-declaration` and
      `:data-emitters` already do. Rust and Go get defaults, since `^:throws`
      determines both; Java and C# must say, because kin choosing an exception
      class is kin inventing a project's API. Cleanest, and it widens kin.
    - **kin.lang exposes the zero** (a documented accessor) and nome supplies
      `fail`. Smaller change to kin, but publishes a key that only exists for
      one target.
    - **nome's `fail` never returns** — it calls a host function that panics or
      longjmps per target, sidestepping the zero. Matches flint's shape, and
      costs Go a `panic` where the language wants a return.

    **A fourth possibility appeared while starting Phase 2, and it may dissolve
    the question.** A PORT can originate an error, because a port is host code:
    `resource-get` marked `^:throws` returns `(Blob, error)` in Go and
    `Result<Blob, String>` in Rust, and the HOST builds the failure. kin then
    only ever PROPAGATES one, which it already does. If every failure in nome
    originates at a port — a resource that will not load, a font that will not
    parse, a limit exceeded — then `fail` is never needed and none of the three
    options above has to be chosen. Worth testing against a case where kin
    itself must originate a failure with no port involved; none has appeared
    yet.

    Rust's arm needs care whichever is picked: `Err(msg.to_string())` is right
    for a literal and wrong for a `String` already in hand, which is why flint's
    template takes `&{2}`.
  - [x] **P0.2f** — **short-circuit operators**. kin `2669305`. Refused by
    name for a while (kin `b8e1d61`), verified wrong first: `(and (> a 0)
    (ok? a))` hoisted the call above the `if`, so an operand `&&` would have
    skipped ran unconditionally.

    A hoisting operand is a GUARDED ASSIGNMENT now. The expression's value is
    a boolean temporary and every later operand that hoists gets an `if` of
    its own, so it runs exactly when `&&` would have run it:

        b1 := (a > 0)
        if b1 {
            t1, e1 := F(a)
            if e1 != nil { return 0, e1 }
            b1 = t1
        }

    `or` is the same statement with the sense flipped. The first operand
    always runs, so it hoists normally; a run of later operands that hoist
    nothing still rides along with `&&`.
  - [x] **P0.2g** — **loop conditions**. kin `2669305`. Same history: refused
    (kin `b8e1d61`) after `(while (ok? a) …)` hoisted the test above the loop,
    so it ran once and `for t1 {` span forever on a stale answer.

    The test moves INSIDE an unconditional loop and breaks:

        for {
            t1, e1 := F(a)
            if e1 != nil { return 0, e1 }
            if !(t1) { break }
            …
        }

    and `continue` still re-runs it, because the test is the top of the body.
  - [x] **What made both possible.** `go-invoke` did not change — the form
    that makes a position CONDITIONAL is the form that knows where its
    condition belongs, and a call has no business knowing it is in one. Each
    of the two arms hands its sub-expression a PRIVATE anchor and asks
    afterwards whether anything landed in it; when nothing did, the old path
    runs and the output is byte-identical. nome re-emits unchanged, which
    `bb drift` checks over all four targets.

    `kin/anchor-text` is new for it: an anchor was write-only, and reading one
    is how a caller asks "did anything hoist?" instead of guessing.

    Two temporary counters per function now, `t`/`e` and `b`, because the
    boolean is allocated after its operands render — one counter would print
    `b2` beside the only `t1` in the function, which reads as a bug.
  - [x] **P0.2h** — kin `test/gothrows.clj`, 24 assertions, wired into `bb test`
    (now 295 over thirteen files). Each guard broken deliberately and seen red.
    First for the refusals: removing the `and`/`or` entries → 1 failure,
    defeating `:go-no-hoist` → 2. Then again for what replaced them (kin
    `2669305`): forcing the loop arm to keep its old shape → 3 failures,
    forcing the short-circuit arm to → 5, both restoring to green.

    And the Go was **compiled**, which a string assertion cannot do: nine
    functions covering `and`, `or`, three operands, a loop test, a loop test
    that is itself a short-circuit, and one with a `return` in the body,
    through `go vet`, `go build` and `gofmt -l`, all clean.
- [x] **P0.3 — `kin.lang` speaks Go. *In kin, not here.*** The shape forms'
  Go arms — `defn`, `let`, `if`, `case`, `for`, `while`, `return`, `set`, the
  operators, `comment`/`doc`, `break`/`continue` — belong in kin, where every
  consumer gets them and where flint's gate and kin's own suite test them. nome
  keeps only what is nome's: its tags, its layout forms, its host linkage (P0.5).
  - [x] **P0.3a** — land the Go arms **as a second map** under
    `:namespace 'kin.lang`, using the grouping mechanism from P0.1. This is
    scaffolding with a defined end: it lets arms land form by form, and a form
    with no Go arm yet gives `group-miss` naming the symbol and the target,
    rather than a `case` falling through at render.

    **The second map lives inside `lang.cljc`**, with `kin.lang/vocabulary`
    answering a vector of two — not in a namespace of its own. Found while
    starting: `declared-call`, `qualifier`, `ty-of`, `home-unit` and `cons*` are
    **private** to that file, and a Go `defn` needs `declared-call` to register a
    call emitter carrying the cross-unit import logic. A separate namespace would
    have to either reimplement that (the duplication this whole change deletes)
    or force kin to widen its public API for an internal need. Neither is worth
    it, and the incremental benefit survives intact: `:targets` stays split, so a
    form with no Go arm still gives `group-miss`.

    It also makes P0.3b nearly free — folding in becomes merging two maps in one
    file rather than moving code between namespaces.

    **First tranche landed** (kin `7dcfa1d`): `defn`, `let`, `local`, `return`,
    `set`, `if`, `while`, `forever`, `break`, `continue`, plus `comment`, `doc`,
    `do` and every operator reusing the base map's own functions, since those do
    not branch on target. 30 forms. `bb test` 252, flint `check-kin` 95 sources
    byte-identical, `examples/go` prints `6 21` on both with its generated Go
    unchanged to the byte — and the example shed its own Go arms entirely,
    dropping to three tags and one form.
    **Second tranche landed** (kin `20f1c0f`): `case` (Go's `switch` — no
    parens, comma labels, no fallthrough), `for`, and `declarefn`/`declaretag`/
    `declarename`, which needed **no arm at all** because `declaring` asks the
    target whether it hoists. Also `base-compound` gained `:go`, so
    `(set acc (+ acc i))` emits `acc += i` rather than `acc = acc + i` — the
    not-worse rule, in the first loop anyone generates. 35 forms.
    - [x] **Test debt paid** (kin `b3fa146`). `examples/go/kin/loops.kin` is a
      second source exercising exactly the two forms that diverge most, and
      `./check` now compiles and RUNS both languages, requiring `6 21 10 200`
      from each. Confirmed able to fail: Go's loop bound `<` → `<=` gives
      `6 21 15 200` and the check reports both the disagreement and the wrong
      answer before exiting non-zero.
    **Third tranche landed** (kin `acab7b8`): `defconst`. Go pascalises a
    constant like C# rather than screaming it like Rust and Java — Effective Go
    and `golint` both say `MixedCaps` — and `^:pub` picks the first letter,
    since Go spells visibility in the name. `const-spellings` gained `:go`, the
    same shape of gap as `base-compound`. 36 forms. The example now declares a
    constant **and references it**, compiled and run in both languages.
    **Fourth tranche landed** (kin `d303099`): `defstruct` (`type Pt struct`,
    fields through the same namer `.` reads them with) and `.`, which needed no
    arm at all. 38 forms.
    **COMPLETE** (kin `b5845de`). `defdata` was the last one, and like the
    others it was mostly target-independent — one line, how a target spells a
    module-level binding — so Go got an arm in that `case` and the Go map holds
    the base function. `flat-array` and `data-name` learned Go the same way.

    **39 forms in each map, nothing missing.** Thirteen Go entries are the base
    map's own functions rather than copies: every operator, `.`, `comment`,
    `doc`, `do`, the three `declare*`, and `defdata`.

    A defect in the gate was found and fixed on the way: `examples/go/check`
    was **failing silently** — under `set -e` a failing `go run` aborted at the
    command substitution, capturing the compiler's message and discarding it, so
    a broken generator exited 1 having printed nothing. It now reports what the
    compiler said, and `javac`/`java` are wrapped the same way.
  - [—] **P0.3b — CANCELLED, and the premise was wrong.** The plan was to fold
    the two maps into one declaring `#{:rust :go :java :csharp}`, on the grounds
    that "a consumer should not have to configure Go separately". **They don't.**
    `load-vocabulary` splices a vector, so a project lists `kin.lang` once and
    gets both maps — verified: `examples/go` names it once in `:vocabularies`
    and generates Go. There is no configuration burden to remove.

    And folding has a real cost. Dropping `while` from the Go map today gives

        kin.lang/while is declared for csharp java rust and not for :go.
        2 maps declare kin.lang and none of the ones holding `while` speaks :go.

    Folded, the same gap is `No matching clause: :go` from a `case` in the
    middle of a render, naming nothing. So the split stays: it costs nothing and
    it buys the error. The "scaffolding with a defined end" framing was right
    about the mechanism and wrong about this being scaffolding — it is the
    shape, not a stage on the way to one.
  - [ ] **P0.3c** — the `^:throws` Go expansion (P0.2) lands here too, so the
    hoisting hazards get kin's test discipline rather than nome's alone.
- [x] **P0.4 — Target descriptors.** Four maps: `:local-name`, `:fn-name`,
  `:reserved`, `:indent-unit`, `:vfs`, `:path`, `:emit`, `:unit`, `:hoists?`.

  **Three of the four already ship.** `kin.target` has `rust`, `java`, `csharp`
  — reserved words, namers, and a `module-emitter` per language — and omits
  `:vfs`/`:path`, which are the project's. nome takes them as-is.

  **Go does not, and belongs in kin** for D17's reason: reserved words, namers
  and file shape are language facts every consumer needs. Scoped as:
  - [x] **P0.4a** — `kin.target/go`, kin `3c0a32f`. `go-reserved` carries the
    keywords AND the predeclared identifiers, since a generated `func Len`
    shadowing the builtin is what the not-worse rule refuses. No raw-identifier
    escape exists in Go, so a collision is refused by name, as Java's is.
  - [x] **P0.4b** — done in `3c0a32f`. `go-namer` takes `locals?`: a local or
    parameter is never exported and is always lower camel; only a top-level name
    asks about `^:pub`. Verified — `^:pub sum-to` → `SumTo`, `helper` → `helper`.
    Superseded note: `:fn-name` must read `^:pub` off the symbol's metadata,
    because Go spells visibility in the NAME. kin's namers take `(ctx sym)` and
    `sym` carries its metadata, so this needs no kin change — but kin's three
    shipped namers ignore it, so Go's is the first that must not.
  - [x] **P0.4c** — the unit model. **SOLVED, and kin needed no change**
    (nome `31016ab`). The question was real — `unit-import` answers one string
    and Go needs two — but a unit is already a MAP: `unit-import` reads
    `:qualified` for the header and `default-cross-unit` reads `unit-label`,
    the `:name`, writing `name.Thing`, which is Go's spelling exactly. The whole
    of it is a `:unit` function on the Go target. **I called this blocked for
    three iterations without reading `qualifier`.**

    `nome.gsub` now calls `nome.cmap`. Two things it broke, both layout: `emit`
    emitted one source at a time and so could not see a sibling's exports (it
    calls `emit-all!` now, which walks the DAG); and the Rust harness copied
    files flat when kin puts them at `gen/rust/nome/<name>.rs`.

  - [x] **P0.4d** — `go-file`, kin `3c0a32f`. `gofmt -l` silent and `go build`
    clean on a generated two-function module. Original note: banner, `package <last
    segment>`, the import block against an anchor, then the body. No wrapper,
    so it is nearer `rust-file` than `java-file` — but Rust's wraps methods in
    `impl` runs and Go's would use receivers on each `func`, which `go-defn`
    already emits.
- [x] **P0.5 — `nome.lang` vocabulary.** `f2f5e45`. Seven tags — `I32`, `U32`,
  `I64`, `F64`, `Bool`, `Str`, `LayoutUnit` — each with a type for all four
  targets and a `:zero` for Go. Every integer names its WIDTH where the
  language allows one: `int` is platform-sized in Go and 32 bits in Java, so a
  tag spelling both `int` would mean two different things. No forms yet.
- [x] **P0.6 — Scripts.** `f2f5e45`. `gen`, `emit`, `destinations`, `check`.
- [x] **P0.7 — The four-language hello.** `f2f5e45`. `kin/hello.kin` → a Rust
  module, a Go package, a Java class and a C# class, all printing `6 21`.
  `kin/scripts/check` makes TWO checks: that they agree, and that they are
  right. Breaking the final `return` gives `0 0` from all four — perfect
  agreement on something wrong, which is why it is two checks.
- [x] **P0.8 — Drift gate.** `kin/scripts/drift`, nome `8b25aef`. Four
  questions, each confirmed able to fail: a hand edit, a stale commit, an
  emitted-but-unadded file, and a claimed destination that is not committed.
  Uses git as the comparison, which flint's equivalent cannot — `gen/` is kin's
  outright, so there is nothing to snapshot and restore.

  **Two false greens found while building it**, both the failure this project
  keeps naming:
  - it re-emitted *before* diffing, so it could not see a hand edit — emitting
    overwrites one. The gate reported `ok` having silently discarded the edit.
    Now it hashes first, then emits, then asks two questions of two diffs.
  - checks 2 and 3 compared `destinations` against git, and `destinations` was
    erroring to stderr because the project had no `:sources` vfs — so both
    passed by comparing nothing against nothing. It now counts the list first
    and refuses an empty one.
- [x] **P0.9 — Host linkage skeleton.** nome `915a24e`. One port, `utf8-len`,
  annotated in all four host trees; `kin/scripts/hosts` runs `disagreements`
  and `usage-problems`. Both halves confirmed able to fail — deleting the C#
  annotation names the three that declare it and the one that does not, with
  file and line; calling with two arguments reports `:expected 1 :actual 2`.
  All four targets answer `6 21 6`.

  **`:import` is Go's alone**, and it is why a payload must be opaque to kin.
  Rust reaches a sibling module by path, Java and C# take a fully qualified
  name; Go must name the package in a header, so its payload carries one and
  the link fn registers it with `need!`. That also **sidesteps P0.4c for
  linkage**: an import a form ASKS for needs no `:unit`.
  - [x] **`destinations` answers for the whole project.** It analysed each
    source alone, so every source that requires a sibling threw and was
    silently dropped -- 61 of 133, a list of 244 against a tree of 532 --
    and `drift`'s two "which files should exist" questions compared halves
    and said `ok`. Fixed in kin (`destination-report`, exports resolved
    first, omissions NAMED); `kin/scripts/destinations` refuses a short
    answer, and `drift`'s orphan check is real for the first time. See
    D386.
  - [ ] **A recursive vfs will be needed.** `kin.vfs/disk-vfs` lists one
    directory level, deliberately ("a recursive listing is a thing to add when
    something needs it"). Each scan is therefore rooted where its files are,
    which holds while a language has one port file and will not once
    `host/rust` has a module per port. A kin item when it bites.

---

## Phase 1 — Spikes

Five questions whose wrong answers are expensive later. Each is a prototype that
answers one, and each may be thrown away. **Nothing in Phase 2 starts until
these are answered**, because four of the five change interfaces that everything
else is written against.

- [x] **P1.1 — Fragmentation with backtracking**, on block layout alone.
  **ANSWERS YES** — nome `e5bf028`. `kin/pagespike.kin`: atomic boxes, some
  saying keep-with-next, laid into pages with retreat to the last legal break.
  All four targets answer **88**, and so does an independent Python
  implementation of the same algorithm — two claims, checked separately.
  The shape ported without kin growing a feature: integers, a `while`, an `if`
  and a `defdata` table.

  **It found four bugs no existing test could have**, all in Go and all
  invisible until something compiled the output: a missing trailing comma in a
  wrapped array literal (a syntax error); `go-let` emitting `:=` for a declared
  tag, so `^I32` over a literal became `int` rather than `int32`; `gofmt`
  wanting a blank line between a multi-line `var` and a `func`, and tight
  binding inside an index; and `array-literal` hardcoding four spaces where
  the target indents with tabs. Fixed in kin `534f32d` and `02c0827`.
  Original note:
  `break-inside: avoid`, orphans and widows are discovered *after* a break is
  taken, so this is not a forward pass. Prototype the early-break-candidate
  mechanism and confirm it is expressible in kin. **Highest risk in the
  project**; every later algorithm inherits its shape.
- [x] **P1.2 — The multi-pass fixpoint.** **ANSWERS YES** — nome `77c15e8`.
  All four targets settle in 2 rounds, matching an independent implementation.
  The cap is a named answer (a negated round count), proved by lowering it.
  Original note: `target-counter()` forces layout to
  iterate (SPEC §2.2). Prototype with a page counter: cheap, and it settles the
  `project()` signature before ten subsystems are written against it.
- [x] **P1.3 — Shaping in kin.** **The portability question is ANSWERED YES**,
  and so is the cost question: `cmap` format 4,
  GSUB LigatureSubst and GPOS PairPos all parse in kin, in four languages, and
  agree with HarfBuzz. Scoped into five, because it is the largest
  spike and "does shaping port" is not one question:
  - [x] **P1.3a** — the `Blob` port and big-endian readers. nome `3c79e57`.
    All four answer 99577; removing Java's `& 0xFF` gives 99065, short by
    exactly the `0xFF` term read as -1 and doubled. Original note: Every sfnt table is
    big-endian, and the four languages disagree about byte signedness — Java's
    `byte` is signed, so `b[i] & 0xFF` there and not elsewhere. The port is
    where that disappears.
  - [x] **P1.3b** — `cmap` format 4: codepoint → glyph id, in kin. nome
    `08b1758`. All four read a real 397K font and answer A=36, V=57, f=73,
    i=76 — which is what `hb-shape` says, so the claim is not merely that the
    four agree with each other.
  - [x] **P1.3c** — `GSUB` LigatureSubst (type 4). nome `1e6b075`. All four
    answer 2296, matching `hb-shape --features=+dlig`. **Not `liga`**: the font
    has none, and exactly one `dlig` ligature, which is Hebrew — U+05D0 +
    U+05DC → U+FB4F. A spike needing LigatureSubst does not care which pair.
    Both coverage formats implemented, because a font picks whichever is
    smaller.
  - [x] **P1.3d** — `GPOS` PairPos (type 2). nome commit below. All four answer
    **-152** for `A` before `V`, which is `hb-shape`'s 1479 unkerned minus 1327
    kerned. Two things the font taught rather than the spec: a feature has
    **many lookups and the pair may be in any of them** — this font's `kern`
    has two and `AV` is in the second, so a parser stopping at the first
    reports `no kerning`, indistinguishable from a font that does not kern; and
    `valueFormat` is a bitmask whose fields appear in bit order, so where
    `XAdvance` sits depends on how many lower bits are set. This font's two
    `kern` lookups disagree about exactly that (`0x0005` and `0x0004`), so a
    hardcoded offset reads the right number from one and a placement from the
    other.
  - [x] **P1.3e** — **correctness** (`kin/scripts/shaping`, nome `c57cc7f`):
    95 codepoints through `cmap` and 26 kerning pairs through `GPOS`, every
    answer matching HarfBuzz. Pairs chosen from the font's own PairPos spanning
    eight distinct kern values — the first list was 24 plausible pairs of which
    23 kerned by the same number.
    - [x] **The benchmark half** (`kin/scripts/bench`, `bb bench`). The
      decision it was waiting on was between writing a hand-written comparator
      and restating the rule for greenfield code, and the answer is **both, and
      neither as stated**. kin's rule — "not worse than the hand-written code
      it replaces" — is about MIGRATION, and read literally it exempts the
      whole of nome, which replaces nothing. That is a contradiction in SPEC
      rather than in the implementation, so **SPEC §10 gains a third rule**: a
      bet is SAMPLED, one representative function per bet written by hand in
      Rust and kept as a comparator. HarfBuzz was not made the baseline: it
      does full shaping where this does a table lookup, so the ratio would have
      been a number about two different programs.

      `cmap` format 4 is that function — the smallest complete table parse in
      the shaper, and the one every other table's shape is modelled on. The
      comparator implements the SAME ALGORITHM, written the way a Rust
      programmer would write it, because holding the algorithm constant is what
      makes the number mean "what does going through kin cost".

      **It found something on the first run**, which is the whole argument for
      writing it:

          glyph_in_format4 (the lookup)   generated  4.5 ns   hand  5.0 ns   ratio 0.89
          glyph_for (directory and all)   generated 35.5 ns   hand 24.6 ns   ratio 1.44

      The inner loop was already faster than hand-written and the whole path
      was not — and a ratio does not say why. The plausible guess, that the
      `Blob` port costs something, was **wrong**: the comparator gained a
      second directory scan that does not return early, and against that one
      the generated code measured 0.97. Identical work, identical speed.

      The 1.44 was one missing early return in `kin/cmap.kin`, which read all
      18 records of the table directory to find `cmap` at number 5. With it:

          glyph_for (directory and all)   generated 24.1 ns   hand 26.1 ns   ratio 0.92

      The attribution row stays in the driver. Without it the honest report
      would have been "1.44x, cause unknown", and the guess would have been
      believed.
  - [x] **A font is chosen and committed**: `test/fonts/LiberationSansBold.ttf`,
    SIL OFL. Real GPOS kerning (`AV` 1479 unkerned, 1327 kerned) for P1.3d, and
    **no `fi` ligature** — so P1.3c needs another font or another feature.
    Original note: `hb-shape` 14.3.1 is on the
    box and is the oracle. The system fonts are proprietary and cannot be
    committed; an OFL font (Noto, DejaVu) can. TESTING.md already requires the
    corpus to bundle its fonts, for the same reason.

  Original note: One script, GSUB + GPOS, against real font
  tables. Measured for correctness against HarfBuzz and for speed against the
  "not worse than hand-written" rule. **The largest bet in SPEC §5.1** and the
  worst to reverse — if it fails, per-target shaping means per-target pagination
  and the project's central claim goes with it.
- [x] **P1.4 — Fragment tree + serialization + identity harness.** nome
  `81f3432`. **The IR is a STREAM, not a structure**, and two constraints
  decided that between them: `kin.lang` cannot allocate, so layout written in
  it cannot build a tree and hand it back; and SPEC 9.1's gate compares
  serialized IR anyway, so there is nothing in the middle for four languages to
  disagree about. Every host owes one function — append a decimal and a space
  — and the format is the ORDER of the emitting calls.
  `test/ir/layout-100.ir` is committed; all four reproduce it; changing one
  digit turns the gate red. Original note: The IR, its
  wire format, and the harness that runs one input through N targets and diffs.
  Nothing is verifiable across languages until this exists, so it gates Phase 2's
  Go work.
- [x] **P1.5 — Grid track sizing**, as a pure function with no layout around it.
  **ANSWERS YES** — nome commit below. All four resolve `100px auto 1fr 3fr auto`
  in 600 to `100 30 105 315 50`, summing to exactly 600, matching an independent
  implementation. Includes `find the size of an fr`, the sub-algorithm that is a
  LOOP rather than a formula — a flexible track whose share falls below its base
  freezes there and the rest are re-divided. Original note:
  Self-contained, testable in isolation, and the best early measure of whether
  the kin vocabulary can express a real algorithm.

**Exit criteria:** P1.1 and P1.3 answered yes, or the design changes before
Phase 2 rather than during Phase 4.

---

## Phase 2 — Stage 0 and Stage 1 (Document)

Rust host layer first; Go host layer lands mid-phase and the identity gate goes
live with it.

### Ports
- [x] **P2.1 — `Blob`.** Done in P1.3a (nome `3c79e57`): the tag, big-endian
  readers in four languages, and the Java signedness trap demonstrated.
- [x] **P2.2 — `Resource`, scheme-dispatched** (SPEC §5.3). Port landed in four
  languages: `file:` and a `test:` scheme, an **unregistered scheme refused by
  name** rather than answering an empty blob, and no network scheme registered.
  - [x] **The port is reached from the HOST side, not from kin**, and that is a
    correction. The first version had a kin source calling `resource-get` and
    returning the bytes — which Rust refused, because `Blob` is `&[u8]`
    (borrowed, right for a parameter) and a resolver must return an owned
    `Vec<u8>`. SPEC §2.1 already settles it: the **resolve phase is host-side**
    and the `Document` carries the resources, so kin code RECEIVES blobs and
    never fetches one. Ownership made a design error visible that reading had
    not.
  - [x] **Base-URL resolution: the URL Standard's parser, in kin.**
    `kin/url.kin`, **880 of 880** against WPT's `url/resources/urltestdata.json`
    (vendored verbatim), with 13 further rows needing IDNA and named on every
    run. In the identity gate as `37629` — four languages resolving
    `../.././d/../e/.//f?x=1&y=2#z` against
    `http://User:Pw@Example.COM:80/a/b/c?q#f` and agreeing, and agreeing with
    a browser: `http://User:Pw@example.com/e//f?x=1&y=2#z`.

    **In kin because four hand-written resolvers would disagree**, and about
    things nobody would think to test: `..` past the root, a drive letter after
    `file:`, whether `http://a@b@c/` has a username. SPEC §5.3 rule 3 names the
    URL standard, and a document engine resolves URLs constantly — `src`,
    `href`, `url()`, `@import`, `@font-face src`.

    Three of the standard's states BUFFER — scheme, authority, host — and an
    append-only arena cannot un-append, so each is written as "find the
    delimiter first, then read the run once, knowing what it is". The
    authority is the case that proves the restructuring is faithful: the
    standard processes each `@` as it arrives, prepending `%40` to the buffer
    for every one after the first, and reading to the LAST `@` and encoding
    once gives the same answer — `http://a:b@c:d@e/` is username `a`, password
    `b%40c%3Ad` either way.

    The path is the arena: `/` then segment, `/` then segment, exactly as the
    standard serializes it, so *shorten the path* is a truncation to the
    previous slash and needs no list.

    An IPv4 part may be any 32-bit number, which does not fit an `I32`, so a
    value is carried as (hi, lo) sixteen bits each — and OVERFLOW SATURATES
    rather than failing, because `0x100000000` is a perfectly good number whose
    address is refused for not fitting. Failing in the number parser instead
    made it a domain name.

    - [ ] **IDNA** — 13 rows. A non-ASCII domain needs Unicode normalisation
      and punycode, which is a table and an algorithm nome does not have.
      `uf-reason` says `rs-idna` when the parser refuses at the one place IDNA
      would have been used, so the harness counts them from what the parser
      said rather than from a list of names.
  - [x] **`data:`, which is a DECODING and not a fetch.** SPEC §5.3 dispatches
    by scheme, and `data:` is the one scheme with nothing to dispatch to — the
    bytes are already there. So it sits in kin with the rest of the decoding:
    an image inlined in a document is decoded by every target, and a decoder
    that disagreed about `W%20A` would produce four different pictures.

    **152 of 152** across WPT's two corpora, vendored verbatim: `base64.json`
    (80 rows, the Infra standard's *forgiving-base64 decode* alone) and
    `data-urls.json` (72 rows, Fetch's *data: URL processor* end to end). In
    the identity gate as `2320` — four languages taking
    `data:image/png ; CHARSET=x ;base64,iVBORw0KGgoAAAANSUhEUg==` through URL
    parse, base64 decode, MIME parse and MIME serialize and agreeing, and
    agreeing with a browser: `image/png;charset=x` and the PNG signature.

    Three pieces, and the middle one is the one nobody expects:
    - `kin/base64.kin` — *forgiving* is the standard's word and it is precise:
      padding is stripped only when the length says it could be padding, so
      `abcd===` is a failure.
    - `kin/mime.kin` — the MIME Sniffing standard's parser AND serializer.
      The `data:` rows are mostly a test of this: a parameter name is
      lower-cased and its value is not, an empty value drops the parameter
      unless it was quoted, a value needing quotes gets them back, and the
      first of two same-named parameters wins.
    - `kin/dataurl.kin` — the processor, which runs on a PARSED URL because
      the standard says so and because it matters: `data:,X#X` carries one
      byte and not three.
  - [x] **The registry, the cache, and deny distinct from absent.** Host-side
    in four languages — a registry is a map of closures, a cache is owned
    storage and a denial is a policy, and none of the three survives a
    vocabulary with no allocation and no closures. So this is the one part of
    nome deliberately written four times, and `bb resources` is what replaces
    the protection that not writing it four times would have given: **one
    scenario, four implementations, one answer line.**

    `config.resolver("org", …)` is SPEC §5.3's own spelling and is the API.
    `get(reference)` resolves against the base **through kin's URL parser**,
    dispatches on the resolved URL's scheme, and caches by that URL.

    **An `Outcome` and not an `Option`**, which is rule 5: `Found`, `Absent`,
    `Denied`, `Failed`, `NoResolver`, `BadUrl`. "This exists and you may not
    have it" and "there is nothing here" are different facts about a document,
    and a pipeline that conflated them could not tell a permissions bug from a
    typo. Go's is a struct rather than an interface for the same reason — a
    nil interface would make a resolver that forgot to answer look like one
    that found nothing.

    **Every outcome is cached, not only the bytes.** "The same URL asked twice
    answers the same bytes" is the same rule as "asked twice and denied twice";
    a cache that only remembered successes would make a denial depend on how
    many times it was asked. The scenario counts the resolver's calls, so the
    gate sees the cache working rather than taking its word for it.

    `data:` has no resolver and is not cached: the bytes are already in the
    URL, so a second copy would double what a large inline image costs (D145).
    The BYTES limit of SPEC §5.5 is charged in `get`, which is where every byte
    enters — the spec says so in those words.

    Both guards were defeated deliberately and seen red: removing Go's cache
    lookup made its call count 8 against everyone else's 6, and making Rust's
    `Denied` answer `Absent` put it against the other three.
    - [x] **Rule 6 is documented and not coded**, which is the right place for
      it. Whether `org://thing` is the same bytes tomorrow is the embedder's to
      promise; nome guarantees that identical inputs give identical output and
      says so rather than implying more.
    - [x] **SPEC §5.3 rule 4 amended.** It said results are cached by resolved
      URL, full stop. Two things were missing: that EVERY outcome is cached and
      not only the successes, and that `data:` is an exception — its bytes are
      in the URL, so the cache would hold a second copy of something already
      held. Said in SPEC rather than diverged from silently.
  - [x] **A port originates its failure the way its language does.** The ports
    used to fail by UNWINDING — a panic in Rust and Go, an exception in Java
    and C#. Java and C# would do that anyway; it was wrong for the other two,
    and the reason was precise: `^:throws` generates propagation for a call to
    a kin `defn`, because `defn` registers a call emitter that knows the
    function can fail. **A host-linked form registers a template, and a
    template has nowhere to say so** — so `port.ResourceGet(url)` came out
    assigned to one variable while the Go function returned two.

    kin `8a4a0cb` gave it somewhere: `(call tmpls {:throws true})`, and
    `:throws` as a third thing a target's `:link` may answer, next to
    `:link-fn` and `:arity`. `resource-get` returns `Result<Vec<u8>, String>`
    in Rust and `([]byte, error)` in Go now, and still throws in Java and C#,
    which is what `:throws true` asks of those two.

    **And it is the fact most worth comparing across the four trees**, which
    `bb hosts` now does. A port made fallible in two languages and not in the
    other two compiles everywhere — each target's code is internally
    consistent — and means something different in half of it. Nothing but the
    comparison can see that; defeating one tree's `:throws` was checked to
    turn the gate red, naming all four sites.
  - [ ] **`limit-breach` still unwinds**, and that is a separate decision. It
    is a port, so kin still constructs nothing — but it is called from
    `kin/fixpoint.kin`, and marking it `:throws true` would make every caller
    of the fixpoint fallible and cascade from there. Worth doing when the
    limits are wired (P2.5) and worth measuring first: a `(T, error)` return
    threaded through layout is not free in Go.
- [—] **P2.3 — `Provider`. NOT A KIN PORT**, which follows from who calls it.
  `acquire` is reached only through `ctx` by an **expander**, and SPEC §2.0
  says an expander is supplied by the embedder — host code. kin never calls it.
  So it belongs to the embedder-facing API alongside the rest of the expansion
  context, not to `nome.port`, and it is not blocked on anything here.

  It could not have been a kin port anyway: `acquire` answers an OPAQUE thing
  whose type differs per key, and a kin tag has one type per target with no
  generics and no casts. That it does not need to be one is the reason that
  never became a problem.
- [x] **P2.4 — `Clock`, `Entropy`.** nome `da5397b`. Injectable, pinned in the
  gate, and the injection confirmed load-bearing. These ARE kin ports, unlike
  the two above: emission writes `/CreationDate` and `/ID`, and emission is kin
  code. `entropy-u32` takes an INDEX rather than being a generator — state in a
  port is state kin would thread through every caller.

  The first mixing function was useless and the gate said so: `(seed * K + i)
  >> 16` shifts a small index out, so `entropy(0)` and `entropy(1)` were equal
  and all four agreed on a checksum of 0. Four languages agreeing on a wrong
  answer is what the checksum is for.
- [~] **P2.5 — Limits** (SPEC §5.5). Every bound configurable, every breach a
  named error. Port landed in four languages with four kinds (rounds, depth,
  nodes, bytes), each overridable by `NOME_LIMIT_*`, and **`limit-breach` does
  not return** — so kin writes the test in one line and nothing downstream can
  forget it. The fixpoint cap now uses it, replacing P1.2's negated-round-count
  sentinel, which required every caller to know that -8 meant `never
  converged`. Demonstrated by setting `NOME_LIMIT_ROUNDS=1`: all four breach
  with the same sentence.
  - [x] **Seven of SPEC §5.5's eight bounds count something**, and `bb limits`
    is what says so. Each is wired at THE ONE PLACE the thing it bounds can
    grow, which is the only way a counter is not a second answer to a question
    something else already knows:

    | bound | counted in | because |
    | --- | --- | --- |
    | layout iterations | `fixpoint/settle` | P2.5's first half |
    | document nodes | `dom/new-node` | every node in every tree comes through it |
    | pages | `pagespike/paginate` | a page ends in exactly one place |
    | expansion depth | `expand/xd-push` | the one place the expansion path gets longer |
    | expansion count | `expand/xd-apply` | the one place the number of expansions grows |
    | run total bytes | the registry's `charge` | resolution is where every byte enters |
    | per-resource bytes | the same | a hundred-megabyte font inside a sixty-four-megabyte budget should say which RESOURCE was too big, not that the document was |

    **The kind numbers moved into `kin/limits.kin`.** `limit-rounds` was a
    local constant in `fixpoint.kin`, which made two statements of one number —
    kin's and the host's table — with nothing between them. Now kin says it
    once, and the gate checks the agreement from the outside: it sets
    `NOME_LIMIT_<NAME>` low and requires the breach to happen, so a kind number
    and a host's name for it that disagreed would name a bound nothing reads.

    `bb limits` makes four claims and each needs the others: the bound is
    WIRED (setting it low breaches, so there is a counter and not a constant),
    it is CONFIGURABLE (the variable is what moves it), the four targets say
    the SAME SENTENCE, and — the one that stops the first three passing
    vacuously — at the DEFAULT bound the same scenario does NOT breach.

    Both halves were defeated deliberately and seen red: renaming the JVM's
    `PAGES` to `SHEETS` made it the only target that did not breach, and
    removing the counter from `paginate` made every target quiet where the
    gate wanted a name.
    **Depth and count are both needed and neither implies the other**, which
    is why SPEC §2.0 asks for both: depth alone does not bound a document
    whose expanders each answer two more elements at the same depth, and a
    budget alone does not bound one that nests forever while the tree stays
    small.
  - [ ] **One bound still counts nothing**, and the gate prints that on every
    run rather than reporting only the seven: the **wall-clock budget per
    stage** needs stage boundaries, and there is no stage to bound until
    P2.20.

### Parsing

> **UNBLOCKED.** This section waited on P0.4c — a parser is namespaces calling
> namespaces, and Go could not spell that. It can now, and `nome.gsub` calling
> `nome.cmap` is the proof.

- [x] **P2.6 — HTML tokenizer**, to the WHATWG spec. **7032 of 7032 html5lib
  tokenizer tests pass.** Scoped into six, because eighty states is not one
  item:
  - [x] **P2.6a** — the structural core: text, start and end tags, all four
    attribute forms, self-closing. Tokens are `kind start span` triples into a
    sink — offsets, not strings, because kin cannot allocate and a zero-copy
    tokenizer is what a fast one is anyway. `test/ir/tokens.ir` is in the
    identity gate.
  - [x] **P2.6b** — character references, all 2231 of them. `nome.entities`
    holds the WHATWG list, generated by `kin/scripts/entities.py` and committed;
    the lookup is a narrowing binary search over sorted rows, because the
    question is not "is this a name" but "what is the LONGEST name here" —
    `&notin` is `&not` plus `in` unless it is `&notin`. Legacy no-semicolon
    forms, the attribute rule that suppresses them (`?a=b&copy=c` keeps its
    parameter), the two-codepoint references, the C1 → Windows-1252 table and
    the surrogate/overflow replacements are all in.
  - [x] **P2.6c** — comments, doctype and the bogus comment. The doctype is
    parsed into name, public identifier, system identifier and force-quirks
    rather than kept raw — half the suite is doctypes, and quirks mode is
    decided by comparing those identifiers. The comment end states earn their
    keep too: `<!-->` is EMPTY, `<!-----` holds one dash, and `--!>` closes.
  - [x] **P2.6d** — RAWTEXT, RCDATA, PLAINTEXT and the script escape states.
    Eleven spec states collapse to three — script data, escaped, double
    escaped — because the extra eight only buy a position inside a partly
    matched `<!--` across a chunk boundary, and nothing here reads in chunks.
  - [x] **P2.6e** — html5lib-tests as a conformance corpus, and now a gate:
    `bb conformance`. Fourteen files, 7032 tests, vendored verbatim. It found
    every one of the defects listed in the decisions log from D44 on.
  - [x] **P2.6f** — `tokenize-in`, the fragment entry point: a caller says
    which state and which tag name closes it. That is how the suite drives
    RCDATA and how the tree builder will reach CDATA, which is only a CDATA
    section inside foreign content — a fact about the tree, not the input.
- [x] **P2.7 — HTML tree construction**, including error recovery. The recovery
  rules *are* the compatibility story. Scoped into six, for the reason P2.6
  was — twenty-three insertion modes is not one item:
  - [x] **P2.7a** — `Cells`, the storage tree construction runs on: a growable
    run of i32 that is read *and* written, where `Blob` is read-only and `Sink`
    is write-only. One primitive serves the node arena, the stack of open
    elements and the list of active formatting elements, because all three are
    a growable run of integers and SPEC §4 already says the DOM is arenas of
    indices. `kin/cells.kin` is in the identity gate; four languages answer
    `315`.
  - [x] **P2.7b** — the node arena and the insertion primitives. `nome.dom`:
    three runs of integers — `nodes` (stride 13), `attrs` (stride 6) and
    `text`, one codepoint per cell. Every string in the DOM is a run in `text`
    and not a span of the input, because a tag name has to be ASCII-lowercased
    and an attribute value has its references decoded, so neither is a span of
    the input any more. Child lists are doubly linked: the adoption agency
    algorithm removes from the middle, and walking to find a predecessor would
    make a pathological document quadratic. Four languages answer `952767`.
    - [x] "The appropriate place for inserting a node", which is not always
      the current node — `<table>` foster parenting sends text to the table's
      parent instead. Done under P2.7c with the table modes, and the last
      step of it — *if the adjusted insertion location is inside a template
      element, use its contents* — closed here.
  - [x] **P2.7c** — every insertion mode the spec now has. That is **21**,
    not 23: "in select" and "in select in table" were REMOVED, and the current
    enumerated list in the spec has neither. Their rules live in `in body`.
    **1960 of 1960 WPT tree-construction tests pass (100%)**, fragments
    included; `bb treeconf`. A further 14 are `#script-on`, which asks what a
    parser does when it runs script — not applicable rather than failing, by
    SPEC §4.
    Four languages build the same tree (`328805632`).
    - [x] `<table>` and its six modes, and with them **foster parenting** —
      "the appropriate place for inserting a node", which is now two probes
      over the stack, one answering which parent and one which sibling to go
      in front of. `<table>x</table>` puts the `x` *before* the table.
    - [x] `<select>` and `<select>`-in-table.
    - [x] `<template>`, the frameset modes, `in head noscript`. A template is
      INERT: its children hang off a content fragment and are not in the
      document, so nothing in one is styled, laid out or matched by a selector
      until it is cloned somewhere that is. It also needs a STACK of insertion
      modes, because a template inside a table returns to a different mode
      than one inside a body — kept above the fixed header in the same state
      cells rather than as a tenth threaded parameter.
      `in head noscript` is reachable rather than dead code precisely because
      nome never has scripting (SPEC §4).
    - [x] **The processing-instruction question is RESOLVED**, against the
      spec rather than by picking a corpus: **whatwg/html#12118, merged
      2026-06-25**, makes `<?target data?>` a ProcessingInstruction node and
      gives the tokenizer a token of its own for it. WPT is written against
      the new behaviour; html5lib-tests is not yet. nome follows the spec, and
      the eleven stale tokenizer tests are named in
      `test/html5lib/exclusions.txt` with the PR and its date.
      `processing-instructions.dat` is 124 of 124.
  - [x] **P2.7d** — the list of active formatting elements and the **adoption
    agency algorithm**. The one part of the spec that reshapes a tree already
    built, and the reason the arena holds indices rather than pointers:
    `<b>1<p>2</b>3</p>` has to end with the `<p>` holding a `<b>` holding the
    `2`, which means moving nodes that are already parented, already have
    siblings, and are still on the stack.
    - [x] The list, with markers, the Noah's Ark clause and reconstruction.
    - [x] The algorithm proper — eight rounds, the inner loop, the bookmark.
      `adoption01.dat` is **18 of 18**.
    - [x] The six that were formatting *inside a table*, where the rebuilt
      subtree is fostered out as it is reparented. THIS LINE SAID TWELVE OF
      EIGHTEEN AND SIX REMAINING, AND IT WAS STALE: `bb treeconf` is 1960 of
      1960, and taking `adoption01.dat` out of the corpus drops it by
      exactly eighteen, so all eighteen are read and all eighteen pass.
      Whichever change fixed them did not come back to this line. See D426.
    - [x] And the rebuilt subtree goes inside a TEMPLATE's content when the
      common ancestor is one. The spec reaches it by saying "the appropriate
      place for inserting a node, using commonAncestor as the override
      target", and the template step is the last one in that algorithm —
      `<template><i><menu>Foo</i>` put the rebuilt `menu` on the template
      element, beside its content rather than in it.
  - [x] **Thirty-nine systematic bugs, found by reading the biggest failing
    bucket rather than the first failing test.** Together they were worth 150
    tests, and almost none was in the mode it showed up in. Five more, after
    the thirty-four below, and three of them are the same mistake in three
    tables:
    - **"SPECIAL" IS NAMESPACE-QUALIFIED**, like scope. An HTML `<desc>` is an
      ordinary element and an SVG one is special, and `title` is special in
      both — so `<svg><em><desc></em>` had the adoption agency take the `desc`
      for the furthest block, which only a special element can be, and
      reparent it out of the `em`.
    - **And the SVG scoping set is SVG's.** Reading `flag-html-point` without
      asking the namespace had made an HTML `<desc>` or `<title>` a scoping
      element, which neither is.
    - **A `<template>` on the stack means an HTML one.** Every rule that asks
      about templates — where a fostered node goes, whether `<body>` merges
      its attributes, what an EOF pops — means the HTML element, and an
      `<svg><template>` answered yes to all of them. Popping "through a
      template" had the same bug and left the real one open with its insertion
      mode already gone.
    - **`<dd>` and `<dt>` close each other**, which the spec writes as two
      steps of one loop rather than one step per tag.
    - **A non-hidden `<input>` rules out a frameset** — the same question the
      table modes ask of it, and the same answer: a hidden input puts nothing
      on the page.
    - **`<a>` REMOVES THE OPEN `<a>` EVEN WHEN THE ADOPTION AGENCY COULD NOT.**
      The spec says "if the adoption agency algorithm didn't already remove
      it", and the algorithm returns having done nothing when the formatting
      element is on the stack but not in SCOPE. `<a><table><a>` is exactly
      that, because a table stops a default-scope walk — and without the
      removal the first `<a>` stayed open and everything after the table
      nested inside it. Four of `tests1`'s seven.
    - **`<image>` is renamed to `img`, name and all.** nome carries a tag id
      beside the source span, so changing the id alone left an element still
      called `image`.
    - **A caption pushes a marker** onto the formatting list, as a cell does.
    - **An EOF in `in column group` is `in body`'s**, which is where the
      template rule lives.
    - **A `<select>` that is only the fragment CONTEXT has nothing to close**,
      and the token is dropped rather than inserted: `innerHTML` on a
      `<select>` given `<input><option>` keeps the option and not the input.
      `in-scope` sees the context and the stack does not, which is exactly the
      difference being asked about.
    - **NEWLINE NORMALISATION.** The spec does it to the INPUT STREAM before
      anything looks at it: a CR becomes an LF and an LF after a CR is
      dropped. A `Blob` is read-only, so it happens in `text-span`, which
      every character that reaches the tree comes through — and the rule that
      eats a newline after `<pre>` had to learn that a CR is one too, and that
      `\r\n` is one newline and two bytes.
    - **`annotation-xml` is an HTML integration point when its `encoding`
      says so** — `text/html` or `application/xhtml+xml`, ASCII
      case-insensitively. The one dispatcher decision that reads an attribute
      VALUE, which is why the comment saying so was there before the code was.
    - **The frameset modes FILTER a run rather than splitting it.** The spec
      ignores every non-whitespace character one at a time, so
      `<frameset> te st` holds two spaces and no letters — where the modes
      around the head split at the first one, because there it changes the
      mode and here nothing does.
    - **Not every void element rules out a frameset.** The spec's list is
      `area`, `br`, `embed`, `img`, `keygen` and `wbr` — the ones that put
      something on the page — so `<param><frameset>` is still a frameset
      document.
    - **`<input>`, `<keygen>` and `<textarea>` close an open `<select>`**, a
      rule that outlived the `in select` mode it used to live in. It has to be
      asked before the void branch, or the input is inserted before anybody
      asks.
    - **SCOPE IS NAMESPACE-AWARE**, which the tag-name table could not express.
      The spec's scope lists name ELEMENTS and not tag names: an HTML `<title>`
      stops nothing and an SVG one stops everything, and the two are spelt the
      same. The foreign scoping elements turn out to be exactly the
      integration points — not a coincidence, they are the places HTML
      resumes. The target of a scope question is always an HTML element too,
      which is what keeps `<svg><tr><td><title><tr>` from closing a cell that
      was never open.
    - **`<font>` breaks out of foreign content only when it carries `color`,
      `face` or `size`** — the spec's own oddity. A bare `<font>` inside an
      `<svg>` is an SVG font element and one with a colour is a document that
      meant HTML, so the test is on the TOKEN's attributes and cannot be a
      flag on the tag.
    - **`</br>` and `</p>` break OUT of foreign content**, which is the one
      place an end tag does. They are in the spec's list beside the start tags
      that do, and for the same reason.
    - **TWO CHARACTER TOKENS IN A ROW ARE ONE TEXT NODE**, however many tokens
      the tokenizer split them into. The arena made the usual case free — the
      runs are contiguous, so extending is changing a length — and the first
      version stopped there, which was wrong: an element's NAME goes into the
      same arena, so a fostered `<table>` between two runs separated them and
      `hello` and `excite!` stayed two nodes. Both runs are copied to the
      arena's end when that happens, which costs the older run's length once
      per interruption rather than once per character.
    - **A cell pushes a MARKER onto the list of active formatting elements**,
      so formatting does not leak into it: `<b>me!<th><i>` must not
      reconstruct the `<b>` inside the header.
    - **`</br>` is a `<br>`**, attributes and all dropped — one of the few end
      tags that CREATES an element.
    - **Whitespace in `after body` is processed BY `in body` and the mode does
      not change**, which the spec draws as "using the rules for" rather than
      "switch to". Switching put a comment after `<body></body>\n  <!--x-->`
      inside the body instead of beside it.
    - **A character run is SPLIT at its first non-whitespace character** in
      the modes around the head, because that character is what changes the
      mode. The spec processes characters one at a time and nome hands over
      runs; the two agree everywhere else. `<html> a <frameset>` ignores the
      space, opens the body, and inserts `a `.
    - **`<xmp>` and `<iframe>` rule out a frameset**, and so does a second
      `<body>` — `frameset-ok` is what says a document has become a body
      document, and three of its clears were missing.
    - **A `<html>` start tag merges its attributes from the frameset tail
      modes too.** The spec sends it to `in body` from every mode that has run
      out of document.
    - **An EOF with a template still open belongs to `in template`**, which
      pops it and resets the mode — so a document ending inside a `<template>`
      still gets its `<body>`. It arrives in `in body` rather than in
      `in template` because a template's own mode is switched away the moment
      its first child is not a table part, and the stack of template insertion
      modes is the only record that one is open. An EOF in a TABLE is
      `in body`'s too, which the spec says in those words and which is what
      makes `<template><template><table>` pop both.
    - **`<hr>` is a void element with one extra rule**, so it has to come
      before the void branch or it never gets it: it closes an open `option`
      and an open `optgroup` first, which puts `<select><option><hr>` with the
      `hr` beside the option rather than inside it.
    - **A `<table>` does not close an open `<p>` in QUIRKS MODE**, so
      `<p><table></p>` nests. The document's quirks mode is a new state cell
      and is not the doctype token's force-quirks flag, which is reset per
      token.
    - **The form element pointer**, which exists so a document can have only
      one form open at a time — HTML has no nested forms and the parser is
      where that is enforced. A `<template>` on the stack suspends the rule,
      because a template is a document of its own.
    - **A `<form>` in a table is not fostered out.** It is inserted where it
      stands and popped again immediately, so the table holds it and nothing
      is inside it.
    - **`</form>` closes what the POINTER names, not what is on top** — the
      form may have been left behind by a table, where there is nothing on the
      stack to pop and the pointer is the only record that one was opened.
  - [x] **Five systematic bugs**, the first batch:
    - **Fostering escaped a template.** *The appropriate place for inserting
      a node* prefers the innermost TEMPLATE over the innermost table when the
      template is lower in the stack, and that step was missing — so
      `<table><template><tr><div>` put the `div` outside the table instead of
      inside the template.
    - **`reset-mode`'s `html` step had a `last` guard the spec does not
      give it.** The `head` step above it says "and last is false" in so many
      words and this one says nothing, so a stack of just `html` fell through
      to the catch-all and answered `in body` — and `<template></template><p>`
      put the `p` straight in the `html` element with no `body` at all.
    - **`synth-element` appended to the current node directly**, which is the
      same thing everywhere except inside a `<template>`.
    - **A NUL is ignored in HTML content and REPLACED in foreign content**,
      and the driver was dropping every NUL before any mode could see it. It
      is still decided in the driver — there are twenty-one modes — but after
      `st-kind` is set, because `use-foreign` reads the token it is asked
      about.
    - **`<html>` and `<body>` start tags merge their attributes into the
      first**, unless a template is on the stack, where the spec says to
      ignore the token outright.
  - [x] **P2.7e** — foreign content: MathML and SVG. Nearly a different
    parser — no implied end tags, no formatting list, no insertion modes —
    and chosen by looking at the CURRENT NODE rather than at a mode, so it
    turns on and off as the tree moves. INTEGRATION POINTS put HTML back
    inside it (`<foreignObject>` in SVG, `<mtext>` in MathML), so the two
    nest arbitrarily deep. SVG's case table is carried by tag id rather than
    by name. The whole corpus passes; `tests10` and `tests9`, the two files
    that are nearly all foreign content, are 54/54 and 27/27.
    - [x] Attribute case adjustment: `viewbox` on the wire is `viewBox` in the
      tree, `definitionurl` is `definitionURL`. Rewritten IN PLACE in the text
      arena, because every adjustment is case-only and the two spellings are
      therefore always the same length — pushing a second copy would grow the
      arena by every attribute name in the document to change a handful.
    - [x] **The `xlink:`/`xml:`/`xmlns:` attribute namespaces**, which are a
      different thing from case: the name LOSES its prefix and the record
      gains a namespace, so `af-ns` is a field and the attribute stride is 6.
      A field rather than part of the name because the two spellings are
      different lengths, and because a selector asking `[href]` must not match
      an `xlink:href`.

      **A fixed LIST and not a rule about prefixes** — `xml:baaah` is not on
      it and stays a name with a colon in it, which is what the corpus asks
      and what a rule would have got wrong.

      And the two case tables turned out to be one: `definitionurl` is
      MathML's only adjustment and the other forty-odd are SVG's, so
      `<svg definitionurl>` kept its case and `<math definitionurl>` did not.
    - [x] CDATA. `<![CDATA[…]]>` is now a token carrying its SOURCE TEXT,
      brackets and all, and the tree builder decides: character data inside an
      `<svg>` or a `<math>`, and a comment spelled `[CDATA[…]]` anywhere else.
      The tokenizer cannot decide it — whether we are in foreign content is a
      fact about the tree — and a comment token alone could not carry it,
      because `<!--[CDATA[x]]-->` produces the same data.
    - [x] Fragment parsing. `build-fragment` takes a context element and
      parses as if inside it; the token loop is shared with a document parse,
      which is the whole reason the spec's fragment algorithm is short. The
      context is NOT on the stack — "the adjusted current node" is what asks
      about it — and at the bottom of the stack `reset-mode` substitutes it,
      which is what makes `innerHTML` on a `<td>` parse its content as a
      cell's. All 1958 tests now run; `foreign-fragment` 59/66,
      `tests_innerHTML_1` 72/80.
    - [x] **The tree builder now DRIVES the tokenizer.** `data-step` is one
      step of the data state and does not switch the content model; `feed`
      runs a step, parses what it produced, and only then asks the tree
      whether that start tag opened raw text — which depends on the namespace
      of the element just inserted, and so on the tree. `<svg><title>x</title>`
      reads the `x` as markup now, as the spec has it: a tokenizer changes
      state because tree construction told it to, never on its own.
  - [x] **Quirks mode from the doctype's IDENTIFIERS.** `doctype-mode` in
    `kin/tags.kin`, generated from the spec's own text by
    `kin/scripts/tagnames.py`; `bb doctype` — **10 of 10** over all 63
    rows. THIS LINE ASKED FOR THE LIST TO BE `unwritten rather than
    written and unchecked` AND BY THE TIME ANYONE LOOKED IT WAS WRITTEN
    AND UNCHECKED, which is the state it existed to avoid. html5lib's
    tests cannot help: their format records the resulting tree and not the
    mode, so a document that reaches the table -- and one does, `<!DOCTYPE
    html PUBLIC "html">` -- proves nothing about what the table answered.
    THE TABLE IS ITS OWN CORPUS: every row's bytes are reachable, so the
    gate rebuilds each identifier and asks whether the code agrees with
    the row's declared kind, because two copies of a list is one copy and
    one liability. See D425.
    - [x] **The adoption agency's bookmark moves when the list shortens.**
      `<a><b><big><em><strong><div>X</a>` CRASHED — the one crash the parser
      has had — because the inner loop removes an entry from the list of
      active formatting elements after three rounds and the bookmark, an
      index into that list, was left pointing past its new end. `insert-at`
      now clamps as well, so a malformed document can be got wrong but not
      fall over. See D165.
    - [x] **A `<html>` start tag merges attributes from every mode**, not
      only from `in body`. `before head`, `in head`, `after head`, `in
      column group` and `in frameset` were dropping it — and `before head`
      was worse than dropping, since falling through to `anything else`
      implied a `head` that the document's real `<head>` then had to fight
      with. See D166.
    - [x] **An empty character token makes no text node.** `<svg><![CDATA[]]>`
      is the token that carries one. See D167.
    - [x] **The form and select rules ask about the FRAGMENT CONTEXT**, not
      only about the stack. `parsing template contents` is "a template on
      the stack **or** the fragment context element is a template", and
      `<input>`/`<select>` have a "fragment context element is a select"
      case of their own. See D168 and D169.
    - [x] **`span-is` read a sixth byte for a five-byte name**, comparing it
      to the -1 padding, so `color` was the one name in the table that could
      never be found — and `<svg><font color=red>` stayed inside the `<svg>`
      instead of breaking out of it. Every other caller asks for four bytes
      or six, which is why it went unseen.
    - [x] **A column group splits its text run** at the first non-whitespace
      character, the way `after head` does: `<colgroup> foo</colgroup>`
      keeps the space inside the group and fosters `foo` out.
    - [x] **A stray `<col>` in body is dropped**, which needed the check
      moved above the void branch — `col` is a void element, so the generic
      branch was inserting it before the drop list was ever reached. The
      same comment already stood over `<frame>`.
    - [x] **The foreign-content end-tag walk stops at the first HTML
      element** and hands the token to HTML content. See D170.
    - [x] **An unknown element name is compared as text.** See D171.
    - [x] **Quirks mode is a real table now**, generated into `nome.tags`
      from the spec's own list. See D172 — and the bug that made it
      necessary was `text-len`, which measures from a start to the END of
      the arena: the doctype's name length was taken after the identifiers
      had been pushed into it, so every doctype that carried one was "not
      named html" and every one of them was quirks.
    - [x] **`</dialog>` closes a dialog.** It is the one name on the spec's
      block end-tag list that is not in the special category, and the branch
      that stands in for that list keys off `flag-special` — so the generic
      rule got it instead and gave up at the `<p>` inside.
    - [x] **`in head noscript` ignores any other end tag** rather than
      popping the noscript, which put the comment in
      `<noscript></p><!--foo--></noscript>` beside it instead of inside.
    - [x] **`pop-through` pops to an HTML element**, the qualification
      `in-scope` already made. Without it the two disagreed:
      `<td><svg><td><foreignObject><span></td>` found the HTML cell by
      scope and then popped to the SVG one. See D164, which this finishes.
    - [x] **A synthesised void element honours foster parenting.** `</br>`
      inside a `<tr>` is a `<br>` in front of the table, not in the row.
    - [x] **A line-feed CHARACTER REFERENCE after `<pre>` is dropped** like
      a literal one — `<pre>&#x0a;&#x0a;A` has one blank line, not two. A
      `&#x0d;` is not, because newline normalisation happens to the input
      stream and a reference is not part of it.
    - [x] **`</html>` in `after body` is ignored in a fragment**, the
      spec's own fragment case: there is no Document to move on to, so the
      comment in `</html><!--abc-->` lands on the `html` element.
    - [x] **A visible void element reconstructs the formatting elements
      first** — `area`, `br`, `embed`, `img`, `keygen`, `wbr` and `input`,
      which is the frameset list plus the input. Missing it left an `<img>`
      outside the `<font>` that a `</center>` had put back on the list.
    - [x] **A fragment parse has no appropriate end tag**, so nothing closes
      a raw or RCDATA run started by the context element. See D173.
    - [x] **`<selectedcontent>`**, the last four. See D174.
    - [x] **The `shaping` gate re-emitted the whole project once per source
      file** — `emit` ignores an argument and always writes everything — so
      a gate with ten seconds of work in it took six minutes. One emit now.
  - [x] **P2.7f** — WPT's `tree-construction` corpus **is a gate**, on the
    same terms P2.6e settled: vendored verbatim, and a gate only once green.
    `bb treeconf` exits non-zero on any failure, and on an unfiltered run
    that finds no tests at all — a corpus that went missing would otherwise
    be zero failures out of zero tests. The 14 `#script-on` tests are
    counted as not applicable rather than failing, and the count prints on
    every run, so the exemption is never invisible.
- [~] **P2.8 — Declarative shadow roots**, `<template shadowrootmode>`.
  - [x] The parser rule, from inside the spec's `in head` template rule rather
    than beside it. A shadow root is a node kind that hangs off its HOST by
    `nf-shadow` — a second edge out of an element, and the only field that is
    not tree structure — so the host's children and the shadow root's children
    are different trees, which is the whole of Shadow DOM. The template
    element is created **onto the stack only** and leaves nothing in the
    document.
  - [x] Three refusals, all the spec's: the parse must allow them, the host
    must not be the topmost element, and the host must not already have one.
  - [x] **"Allow declarative shadow roots" is a flag on the PARSE.** A document
    parse has it; `innerHTML` does not. Verified against WPT's
    `declarative-shadow-dom-opt-in.html` — "Non-fragment parsing needs no
    opt-in" — and SPEC §2.0 now says nome must opt in for expansion output,
    since an expander's HTML is parsed as a fragment.
  - [x] The valid-shadow-host list, because `attachShadow` throws for anything
    else and the parser catches that and leaves an ordinary template. It is
    what makes `<template shadowrootmode>` at the top of a document stay a
    template: its host would be the `<head>`.
  - [x] **Slot assignment.** `kin/slots.kin`: the DOM standard's *find a
    slot* and *assign slottables*. ONE CELL PER NODE — the slot a node was
    assigned to, or -1 — and everything else derives, because a slot's
    assignment list is the host's children whose assignment is that slot, in
    tree order, and two copies of a fact are a chance for them to disagree.

    One pass over the arena rather than a walk from the root: a shadow root is
    not reachable through `first-child` by design (D80), so a tree walk would
    never see one.

    Six fixtures in `test/shadow/slots.dat`, transcribed with citations —
    first-in-tree-order wins, the default slot, an exact (case-sensitive)
    name match, a slot nested inside the shadow tree, and a comment that is
    not a slottable. The serializer prints the assignment by reference under
    an `assigned` line; the nodes are still the host's children and are still
    printed there, because an assignment is not tree structure.
  - [x] **The flattened tree.** `kin/flat.kin`: what layout walks, where a
    host is replaced by its shadow tree and a slot by what was assigned to
    it, or by its own children when nothing was.

    **Children at a time, not an iterator.** A flattened `next sibling` would
    have to know how the node was REACHED — as a slot's assignment or as a
    plain child — and there is nowhere to keep that. A node's flattened
    children need no such memory, and it is what a box tree wants anyway:
    layout walks a node's children, not a node's successor.

    A stack rather than a recursion, because a slot's fallback may hold
    another slot and how deeply a document nests shadow trees is the
    document's to choose (D83).

    The `.dat` format gains a `#flat` section — an extra assertion on the
    same parse. Three more fixtures: a slot inside an element, fallback
    content shown, and fallback content hidden by an assignment.
  - [x] `<slot>` matching in a SELECTOR, which is P2.8's other half and
    belongs with the cascade rather than the parser — done under P2.10's
    shadow-crossing entry, since it is the matcher that had to learn to carry
    the slot map.
  - [ ] `shadowrootcustomelementregistry`, which needs the registry (P2.12).
- [x] **P2.9 — CSS tokenizer and parser**, Syntax L3.
  - [x] **The tokenizer. 185 of 185**, and a gate; `bb csstokens`, and in the
    identity gate (`1624994248`). Corpus vendored from
    [romainmenke/css-tokenizer-tests](https://github.com/romainmenke/css-tokenizer-tests),
    MIT — WPT's `css/css-syntax/` is browser-driven and has nothing to vendor.
    It fits because its expectations carry **offsets**, so it compares against
    what nome emits rather than a rendering of it.

    CSS is easier than HTML here: no content model, so `consume a token` is a
    pure function of the input and the position and nothing above can change
    it. What it has instead is ESCAPES, which appear inside every name and
    string, and NUMBERS, where telling `1e5` from `1em` needs two characters
    of lookahead past the `e`.

    **Every token spans its SOURCE**, delimiters and all — a string covers its
    quotes, a url its `url(` and `)`. Not its value, because a value cannot be
    a span: `\41` is three bytes standing for one character, exactly as with
    HTML's character references.
    Four things the corpus caught that reasoning did not:
    - CSS's **non-ASCII ident code points are a LIST**, not "anything above
      0x7F". `-§` is two delim tokens; `-é` is an identifier.
    - **NUL is U+FFFD**, done lazily at the one place a code point is read,
      because doing it as a preprocessing pass would move every offset.
    - **A backslash at the very end of the input is a valid escape** — the
      spec's test is "a backslash and not a newline", and EOF is not one.
    - **`url` is compared DECODED**: `\75 rl(` is a url token. Comparing the
      raw span is the obvious reading and wrong, and a stylesheet that could
      escape its way past a url check would be a way past a resource policy.
  - [x] **The parser. 61 of 61, and a gate**, with 8 excluded and each
    naming a reason; `bb cssparse`. Corpus from
    [servo/rust-cssparser](https://github.com/servo/rust-cssparser/tree/main/src/css-parsing-tests),
    CC0 — the canonical one for Syntax L3, by the author of `cssparser`.

    Tokens in, a **nested event stream** out: opens, closes and token
    references. An event refers to a token BY INDEX and never copies it,
    because a selector parser wants the token range of a prelude and a value
    parser wants the range of a declaration's value — neither wants a copy.

    **`consume a component value` is not recursive here.** A recursive descent
    over `((((…` a million deep is a stack overflow in every language kin
    targets and CSS Syntax puts no bound on nesting, so the depth lives in a
    `Cells` of the closers still expected — the same primitive the tree
    builder's stack of open elements is.
    **Nested rules are in**: CSS Nesting put qualified rules inside
    declaration blocks, so `consume a block's contents` tries a declaration
    and falls back to a rule — and the fallback stops at a `;`, which is what
    keeps `z;a:b` from losing the `a:b` when `z` turns out not to be a
    declaration.

    The 8 exclusions are all corpus-predates-spec or reference-implementation
    choice, and each says which: the `~=` family were **tokens** in the 2013
    draft and are not tokens now; `@charset` is the encoding layer's, not the
    parser's; an unmatched closer is a **preserved token** and `cssparser`
    calls it an error; and two are its handling of the C1 range.
  - [x] **An+B, 128 of 128** — the corpus tests it on its own, and it found
    six things the selector corpus never exercised. An+B takes **integers
    only** (`3.1n` is not one); a sign must be **adjacent** (`+n` is An+B,
    `+ n` is not); and the tokenizer folds hyphens into the unit three
    different ways — `3n-1` has unit `n-1`, `3n- 1` has unit `n-`, and the
    signless integer after the second is negated. All three are productions
    the spec names, and all three read as bugs until you look.
  - [x] **The `one_*` entry points. 234 of 234**, with 9 excluded. CSS
    Syntax 5.3's singular entries — `parse a component value`, `parse a
    declaration`, `parse a rule` — which the CSSOM needs (`setProperty` is
    one, `insertRule` is another). What makes them different is not the
    parsing but the REFUSAL: each consumes exactly one thing and then
    requires the input to be over, so `4px 4px` is not a component value.

    Their corpus found three defects in `!important` that the declaration-list
    corpus never asked about: it was found INSIDE blocks, so
    `foo: 9000 @bar{ !important` was important; the delim and the ident were
    checked for being *a* delim and *an* ident and not for being `!` and
    `important`; and the value was trimmed by the harness rather than by the
    parser, which only worked when nothing lay between the two. All three are
    fixed and the parser now truncates its own events at the `!`.
  - [x] **`@media`. 212 of 212**, and a gate; `bb media`, and in the identity
    gate (`67276608`). `kin/media.kin` compiles a media query list to a
    postfix program and evaluates it against a description of the medium —
    two halves, for the reason the math functions have two: a `Document`
    projected onto two media is two answers from one parse.

    **Three-valued logic is not optional.** Media Queries 4 gives an
    unrecognised feature the value UNKNOWN, and `not unknown` is unknown
    rather than true. That is exactly what `(e), not all and (e)` tests — the
    corpus's way of asking whether a feature exists at all — and collapsing it
    to false would make every unknown feature's negation true.

    The feature table is **generated from w3c/webref's Media Queries 5 data**,
    which carries each descriptor's value grammar: that says what is a range
    feature (so `min-grid` is not one, because `<mq-boolean>` is discrete) and
    which keywords each accepts, and whether `none` is among them — which is
    the whole of "false in a boolean context".

    Four things the corpus caught that reasoning did not:
    - **A ratio is compared as a QUOTIENT**, not by cross multiplication:
      `5900` times `8000` at a millionth each is fourteen digits.
    - **The colon form needs no range feature.** Only `min-`/`max-` and
      `<`/`>` do — requiring it for the colon made `(orientation: portrait)`
      unknown.
    - **A function begins a `<media-in-parens>`**, so
      `(unknown(width) and (height))` is a condition whose first operand is a
      general-enclosed, not one big general-enclosed.
    - **A medium may have no value for a feature**, which is not the same as
      zero: `scan` on a screen is a feature that exists and does not apply.
  - [x] **`@supports`. 35 of 35**, and a gate; `bb supports`, and in the
    identity gate. `kin/supports.kin` — the same condition grammar `@media`
    has, answering a different question.

    **Two truth values here, not three.** A media query's unknown feature is
    UNKNOWN, so that `not (unknown)` is unknown too and a stylesheet can ask
    whether a feature exists at all. CSS Conditional says a general-enclosed
    evaluates to FALSE, so `not (foobar)` is true. Same shape, different
    question.

    **And it is evaluated as it parses**, where a media query compiles to a
    program: a media query is asked once per projection and a support query
    has one answer for the life of the engine.

    The leaves: `( <declaration> )` runs the declaration through the parser
    and then through P2.11's grammar matcher — by the parser, because
    `!important` is allowed in a support query and is not part of the value,
    and the declaration parser is the one place that knows where a value
    ends. `selector( … )` asks the selector parser, and rejects a LIST:
    `selector(div, div)` is not supported and the grammar says why.

    Nine rows excluded, all `font-format()`/`font-tech()`, which ask the font
    layer — P2.21. Seven of them already pass, which is why they are
    excluded rather than counted: they pass by a rule that is not the one
    being tested.
  - [x] **A stylesheet the rest of the pipeline can hold.** `kin/sheet.kin`:
    three arenas — fixed-stride rule records, fixed-stride declaration
    records, and one selector program arena every style rule points into with
    an offset and a length. Nothing is copied that the token stream already
    holds: a declaration is a name token and a token range.

    **The nesting is a worklist, not recursion.** CSS Syntax hands back a rule
    whose body is raw component values and leaves the consumer to decide what
    they are — `@media` holds rules, `@font-face` holds declarations, and a
    style rule holds declarations and, since CSS Nesting, more style rules.
    Each body becomes a job and the jobs are worked through in order, so how
    deeply a document nests never reaches a call stack (D83 again).

    **Specificity lives with the selector**, not with the rule: a list has
    none, only its members do, so `selector-at` walks the list and
    `specificity` answers one member. Packed ten bits at a time, saturating,
    so the cascade compares with `<`.

    Gate: the arena is dumped and compared against `test/ir/sheet.ir` in all
    four languages. That is a REGRESSION gate, not a conformance one — it
    proves the four agree and that the shape has not moved, and it proves
    nothing about whether the shape is right. The conformance evidence for
    this arrives with the cascade, which is the first thing that can be
    scored against a browser's answer.
- [x] **P2.10 — Selector parsing** and matching.
  - [x] **Specificity, from Selectors 4 §17** — `test/selectors/specificity.json`,
    generated from the vendored draft by `kin/scripts/specificity.py`;
    `bb selectors` — 24 of 24, one of §17's rows deferred with its cause.
    See D232, D233. Two bugs, both found by HTML's user-agent sheet:
    - A **functional pseudo in a non-rightmost compound overcounted** by one
      for every compound to its right — `:is(table) > form` was 0,0,3 and
      `:is(a) > b > c > d` was 0,0,7 — because a pseudo's argument is
      compiled inline after its LENGTH and `specificity` stopped at an
      `op-end`. It was a wrong cascade, not a wrong number: HTML's
      `:is(table, thead, tbody, tfoot, tr) > form` beat an author's
      `table > form` whichever order the two were written in.
    - **`:nth-child(even of li, .item)` parsed as `:nth-child(even)`**, the
      `of` clause dropped — a wrong MATCH. `odd` and `even` were the only
      An+B branches that did not check for a tail. They refuse one now, so
      the selector is invalid and its rule is lost, which is what Selectors
      asks of an unsupported argument. `An+B of S` itself is a deferral:
      `op-nth` is `[code a b]` with nowhere to put a selector list.
  - [x] **The parser. 241 of 241**, and a gate — every valid selector parses
    and every invalid one is refused; `bb selectors`, and in the
    identity gate (`-1728246378`). Corpus is WPT's `dom/nodes/selectors.js`,
    evaluated once by `extract.mjs` and committed as JSON — a gate that needed
    `node` to run would break on a machine without it.

    A selector is **compiled**, not interpreted: the cascade runs it once per
    element per rule, so resolving `[lang|="en"]` into an operator code and
    two token ranges happens at parse time and not a million times at match
    time. The compiled form is a flat run of integers, and a functional
    pseudo's argument is written INLINE after its length, so the matcher walks
    one run and never follows a pointer.

    `declarefn` earns its keep here: the parser is genuinely mutually
    recursive — a compound holds `:not(…)`, whose argument is a selector list,
    whose compounds hold `:not(…)` — and depth is bounded because the grammar
    bounds it nowhere.
    Four shapes closed it, and two were the tokenizer being right rather
    than a gap: `4n-1` is ONE dimension token whose unit is `n-1`, because a
    name may hold digits and hyphens — the An+B grammar has a production for
    exactly that. And an unclosed `[` or `(` is valid, since CSS Syntax closes
    an open block at end of input.

    The others: namespace prefixes (`*|a`, `|a`, and `ns|a` refused because a
    selector API has no declared prefixes), `:lang()`, the pseudo-elements —
    which **parse and select nothing**, since `::before` generates content a
    print engine needs but is not an element selector — and whitespace before
    a comma, which is not a descendant combinator.
  - [x] **Matching. 307 of 307**, and a gate. Nine rows are for another
    context or another API and five are excluded with a reason; 80 of the
    total are nome's own fixtures, which the harness says out loud.

    RIGHT TO LEFT, which is the whole reason a browser can style a large
    document: `div p` asks "is this a `p`?" first and looks for a `div`
    ancestor only if it is. The program is emitted left to right, so the
    matcher scans the compound boundaries once into a `Cells` and walks that
    backwards — a variable-width instruction stream cannot be read backwards
    without knowing where the instructions start.

    `:has()` is the one selector that looks DOWN, and the reason it was
    resisted for twenty years: a matcher that is right-to-left everywhere
    else has to walk a subtree for it.
  - [x] Shadow-crossing selectors.
    - [x] **`:host` and `:host(x)` match.** The matcher carries a SCOPING
      ROOT now — the shadow tree a rule came from — and `:host` is true only
      from inside it, which is the rule rather than a limitation: a
      document-level rule saying `:host` matches nothing. `:host` is also the
      only pseudo-class here that is valid both bare and with an argument, so
      "takes a selector" and "needs a selector" became two questions.

      Nine transcribed fixtures in `test/selectors/shadow.json`, cited to
      Selectors 4 — weaker evidence than the vendored corpus and marked as
      such in the harness output.
    - [x] **`::slotted(…)` matches.** It is a pseudo-ELEMENT, so the
      compound carrying it describes TWO elements: in `slot[name=a]::slotted(b)`
      the `slot[name=a]` is about the slot and the `b` is about the node
      assigned to it, and the element selected is the assigned node.
      Everything else in the matcher tests one element against one compound.

      Three things follow, and each is a fixture. The compound's other simple
      selectors are matched against the SLOT. The argument is matched against
      the element. And **the combinator chain continues from the slot** —
      `section > slot::slotted(b)` asks for a slot in a `section`, not for an
      assigned node in one — which is `chain-anchor`, the one place in the
      matcher where the element the chain walks from is not the element the
      compound just matched.

      Two refusals as well, both the spec's: `::slotted()` from a
      document-level rule matches nothing, since a rule outside a shadow tree
      has no slots to speak of, and a rule in one shadow tree says nothing
      about another's.
    - [x] **`::part(…)` matches**, including `exportparts`. The mirror of
      `::slotted()`, and the other compound that describes two elements: in
      `my-card::part(title)` the `my-card` is about the HOST and the element
      selected is one inside its shadow tree carrying `part="title"`.

      **Its argument is a list of NAMES, not a selector.** The first version
      stored it as a selector list because the shapes agree, which would have
      made `::part(foo)` select `<foo>` elements. `op-part` holds a count and
      that many name tokens now, and `::part()`, `::part(.a)` and `::part(a, b)`
      are all refusals — `<ident>+` is the whole grammar.

      **`exportparts` is what makes it more than an attribute test.** A part
      belongs to the tree it is written in; a host inside a shadow tree
      forwards a part of its own tree outward under a new name, and a rule two
      trees up names it by the forwarded name. So "does this element carry
      that part, as seen from here" is a walk out through the host chain,
      renaming at every boundary — carrying a SET, because one mapping may
      rename a part twice and an element may carry several. A level at a time
      into a scratch `Cells`, nothing recursive (D83).

      The host the rest of the compound describes is never in doubt even so:
      the name may map several ways, but the host chain is fixed by where the
      element stands, so there is exactly one host in the rule's own tree.
  - [x] **A nested program has no `op-end` of its own.** `:not(a)` writes its
    argument INLINE after a length, so the cell after the argument belongs to
    the enclosing compound — and the matcher walked to `op-end`, which meant a
    nested match read the OUTER selector as part of the inner one.
    `:not(p) > b` matched `b` inside a `p`; `:is(p) > b` and `:has(b) > p`
    matched nothing at all.

    Found while adding `::slotted()`, because `::slotted()` is the first thing
    that makes the over-read change an answer rather than cancel out: for
    `:not(x)` the extra instruction usually makes the inner match fail and the
    negation flips it back to true, which is the right answer for the wrong
    reason. `stop` is threaded through `match-complex`, `scan-compounds`,
    `match-from` and `match-compound` now.

    **The WPT corpus could not see it.** `dom/nodes/selectors.js` asks about
    documents through `querySelectorAll`, and its cases put the functional
    pseudo last in its compound and last in its complex selector, where there
    is nothing after it to read. Eight fixtures in `test/selectors/nested.json`
    — nome's own, and each verified to fail against the unbounded walk.
  - [x] **A pseudo-element ends the compound, and ends the selector.** Found
    by writing `::part(a)::part(b)` into an exclusions list and discovering
    nome accepted it — and then that it accepted `::before::after`,
    `::before.x` and `a::before b` as well. Three rules, all Selectors 4's:
    at most one pseudo-element to a compound; nothing after it but a
    user-action pseudo-class; and no combinator after the compound that holds
    it.

    The exceptions are the two that name an element in ANOTHER tree.
    `::slotted(x)::before` and `::part(x)::before` are legal — that element's
    generated content — while `::part(a)::part(b)` asks for a part of a part
    and is not.

    `:hover`, `:focus` and `:active` needed a code of their own
    (`ps-user-action`) to say this. They are as untrue in print as `:visited`
    and `:target`, which is why they shared one, but they are the only
    pseudo-classes a pseudo-element may be followed by. Twelve refusals and
    eight acceptances in `test/selectors/pseudoelements.json`.
  - [x] **Namespace prefixes.** `*|div` is a TYPE selector, and the first
    version read the `*` as a universal and then ate the `|div` — so `*|div`
    matched every element rather than every `div`. The prefix rides in the
    compiled instruction now: `div` matches any namespace (Selectors 4's rule
    where no default has been declared, and none can be until `@namespace`),
    `*|div` any, `|div` none — which parsing HTML never produces, so it
    matches nothing and that is an answer rather than a gap. An undeclared
    named prefix is a refusal, which is what the spec asks for.

    **The corpus could not see the bug.** WPT builds the namespaced elements
    with `createElementNS` and nome does not run script, so those four rows
    are excluded and the bug sat under them. The evidence here is the
    identity gate, which now carries `*|r, |s`.
- [~] **P2.11 — Value parsing** per property grammar.
  - [x] Numbers as fixed point. `number-value` reads a CSS number at a scale of
    a million, accumulating the fraction *at scale* so `0.1` is exactly 100000,
    and clamping the whole part so no document can overflow an i32.
  - [x] Colour. `kin/cssvalues.kin` answers a kind and four channels for every
    Color 3 colour: the 421 named ones (table generated from the corpus into
    `kin/colornames.kin`), `currentcolor`, `transparent`, `#rgb`/`#rgba`/
    `#rrggbb`/`#rrggbbaa`, `rgb()`/`rgba()` and `hsl()`/`hsla()` in both the
    comma and the space syntax, with `deg`/`grad`/`rad`/`turn` hues.
    Gate: `bb color` — 1034 of 1034, no exclusions. In the identity gate.
  - [x] Lengths. `parse-length` answers a kind and one number for any single
    dimension: absolute units resolved to pixels at 1/64 (SPEC §7's
    LayoutUnit), everything else keeping its unit for the cascade to resolve
    — `%`, `em`/`rem`/`ex`/`rex`/`ch`/`rch`/`cap`/`rcap`/`ic`/`ric`/`lh`/`rlh`,
    and the viewport family, where small, large and dynamic collapse onto one
    box (SPEC §2.2, amended this iteration).
    In the identity gate.
  - [x] The math functions. `calc()`, `min()`, `max()` and `clamp()`, in two
    phases: `parse-math` compiles a value to a postfix program over unit-
    tagged literals; `eval-math` runs that program against a context (font
    metrics, page box, percentage basis). Neither half collapses into the
    other — `min(15px, 1em)` cannot be folded without a font size, and the
    cascade runs one declaration against many elements.
  - [x] `round()` with all four strategies, `mod()`, `rem()`, `abs()` and
    `sign()`. The strategy rides in the opcode, which keeps the operator
    stack two cells wide and keeps the argument count counting arguments.
    Gate: `bb lengths` — 340 of 340 over five vendored WPT files.
  - [~] **New sorts in the math layer.** It had two, `ev-number` and
    `ev-length`, and a CSS value is not always one of those. Adding two
    brought 32 vendored colour rows back — `bb color` 5185 → 5217 — and left
    no deferral category about a math function's type.
    - [x] **`ev-percent`**, a percentage that stayed one because there was no
      basis to resolve it against. With a basis it resolves to a length
      exactly as before, so the basis is what chooses between the two sorts
      and nothing else changed. 9 more vendored rows. See D212.
    - [x] **`ev-angle`**, in DEGREES AT `one` — the scale `angle-degrees`
      already answers a bare hue at, so a hue off a token and a hue out of a
      `calc()` are the same number in the same unit. Four new dimension
      kinds, a `unit-is4` because `grad` and `turn` are four code points, and
      `hue-degrees` beside `angle-degrees`: the math layer must NOT wrap,
      because `calc(2turn + 50deg)` needs both terms whole, and a hue must,
      because a hue is an angle modulo a turn. See D213.
      - [x] The conversions were **verified once by hand** against
        `400grad = 360deg`, `1turn = 360deg`, `pi rad = 180deg` and their
        negatives — eleven rows, all exact. (`1.570796rad` answers
        `89.999971deg`, which is right: six decimals of pi/2 is not pi/2,
        and the expectation was what was wrong.) **No vendored row puts
        `grad`, `rad` or `turn` inside a `calc()`**, and both colour corpora
        are vendored, so the identity probe is what stands over them —
        four languages, one answer — and this entry is the record of the
        value check. A non-vendored value corpus would be the place for it.
      - [ ] **A large rotation**, WHICH THE COLOUR CORPUS NOW REACHES:
        `sin(l * (50rad / 50))` is `sin(50rad)`, and fifty radians is
        2864.79 degrees — so the multiplication clamps at 1200 before the
        sine sees it. Two rows of `bb color` are excluded by name for it.
        The range is about ±1200 degrees: a turn
        at `one` times 360 is most of an i32, so `turn` clamps its input at
        5.9 and `rad` at 11.9. Every hue is inside that because a hue wraps;
        a transform beyond three turns would be flattened, and P5's
        transforms are where that has to be paid for rather than assumed
        away.
    - [ ] **A percentage MIXED with a length**, which CSS allows
      (`<length-percentage>`) and resolves at used-value time by carrying a
      length and a percentage side by side. nome refuses the mixture, which
      is a narrowing rather than a wrong answer, and P2.20's stage boundary
      is where it would be paid for.
  - [x] `sqrt()`, `pow()`, `hypot()`, `exp()`, `log()` and the
    trigonometric functions. `kin/mathfn.kin`, `bb mathfn` — **30 of 30**,
    nineteen mutations. THIS LINE SAID IT WAS `NOT INTEGER WORK` AND IT WAS
    WRONG (D422): `nome.pow`, `nome.trig` and `nome.lu` already had the
    arithmetic, so what was left was composition, two or three lines a
    function. Measured: `sin` within 0.00038 of one, `asin` within 0.00031
    rad, `log` within 0.00056, `exp` and `pow` within 0.00025 of
    themselves. A QUARTER TURN AND A REFLECTION SEPARATE THE TWO ANGLE
    CONVENTIONS, and the first draft had only the reflection -- every
    inverse function came out exactly a quarter turn wrong, together, which
    is what a shared boundary looks like when it breaks. AND THE OBVIOUS
    WAY TO EXTEND AN EXPONENTIAL THROWS ITS PRECISION AWAY. See D423.
    - [x] **`hypot()` of more than two arguments.** `mt-hypot` over a
      `Cells`, `bb mathfn` — **35 of 35**. THIS LINE SAID IT WAS THE
      CALLER'S FOLD AND THAT WAS WRONG ON PRECISION: `hypot(a, b, c)` and
      `hypot(hypot(a, b), c)` are the same in arithmetic and NOT in fixed
      point, because each intermediate root is rounded to the layout unit
      and the next squaring magnifies what the rounding lost. Summing the
      squares in sixty-four bits and taking ONE root is within 0.00001
      where the fold it replaces is within 0.00005, and the gate asserts
      the fold is measurably worse -- if it stopped being so, the list
      form would be a needless second way to ask one question.
    - [x] **Validity**, decided where the value is parsed, which is what
      this line has always said it would be: `nome.mathfn` answers the
      nearest end of the range, which is the right answer to the
      ARITHMETIC and the wrong answer to the DECLARATION, so the five
      evaluators in `nome.cssvalues` refuse and the two questions stay
      apart. `asin(2)`, `acos(-3)`, `sqrt(-1)`, `log(-1)`, `log(x, 1)`,
      `log(x, 0)` and `pow(-8, 0.5)` are refusals; `pow(-8, 3)` is not,
      because a WHOLE exponent of a negative base is a real number, and
      at a million that is a remainder. `log(0)` is not either: it is
      minus infinity, which SPEC §7 saturates rather than refusing, and
      which is the answer `calc(-infinity)` already gives. D469.
    - [x] **AND THE SHUNTING YARD DID NOT CALL ANY OF THEM**, which is a
      PARSER gap and not an arithmetic one: `nome.mathfn` had all twelve
      and `math-name` knew nine other names — `calc`, `min`, `max`,
      `clamp`, `round`, `mod`, `rem`, `abs`, `sign` — and stopped, so
      `calc(sin(pi / 4) * 100)` was refused by the parser. Twelve opcodes,
      twelve names, five evaluators. `bb color` — **9034 of 9034**,
      `bb lengths` — **340 of 340**. D469.
      - **THE SCALE IS THE BOUNDARY AND IT IS NOT THE LIMIT.**
        `nome.mathfn` works at **65536** because `nome.trig` and
        `nome.pow` do; the value layer works at **a million**. 65536
        resolves 1.5e-5 where a million resolves 1e-6 — and mathfn's own
        measured error is 3.8e-4 for a sine and 5.6e-4 for a logarithm,
        TWENTY TIMES the crossing. Four functions, one rounding each,
        stated in one place.
      - **AND THE SORTS ARE THE OTHER HALF.** §10.4: a trigonometric
        function reads a NUMBER as radians and an ANGLE as itself, which
        is the only place in the file where a sort chooses a CONVERSION
        rather than a result; §10.5's inverses take a number and answer
        an angle. `acos(1) + 5` is invalid for the right reason — an
        angle plus a number — and was, first time.
      - [x] **A length or a percentage through `hypot()` and `atan2()`**,
        AND THE ANSWER WAS THAT NEITHER NEEDS A CROSSING AT ALL. This
        line said a length is carried at a sixty-fourth of a pixel so
        crossing THAT to 65536 is a different boundary — and the
        boundary is not there: `hypot()` is homogeneous of degree one
        and `atan2()` reads an angle off a RATIO, `tg-atan2` bisecting
        against the sine table on the sign of a cross product, which
        does not care how large its arguments are. So both take their
        arguments in whatever scale they arrived in. `pow()` cannot,
        because an exponent has no unit to be homogeneous in.
        `bb lengths` — **351 of 351**.
        - **§10.7's OWN EXAMPLE IS NOW EXACT**: `hypot(30px, 40px)` is
          3200 sixty-fourths and not 3199 or 3201. And it is FIFTEEN
          TIMES more accurate for a plain number too, the crossing to
          65536 and back having been pure loss.
        - **A MIXTURE OF SORTS IS A REFUSAL**, which is the other half:
          a ratio of a length to a number is not an angle, and a length
          and a number have no common square.
      - [x] **`hypot()` of more than two arguments**, and the way in was
        an ACCUMULATOR rather than an arena. `mt-hypot` answers over a
        `Cells` and `eval-math` holds its arguments on a stack of
        sort-and-value PAIRS, with nowhere to unpack them; so
        `nome.mathfn` gained `mt-hypot-add` and `mt-hypot-root`, a
        running sum of squares in an i64 and the one root at the end of
        it — and `mt-hypot` is now written in terms of the same pair, so
        the two forms are ONE arithmetic and `bb mathfn` asserts they
        agree. A second way to ask one question is worth having only when
        it is the same question, and the way to be sure is to have one
        answer. The sum SATURATES rather than wrapping: a value at the
        top of an i32 squares to 4.6e18 and two of them are past an i64.
        `bb mathfn` — **37 of 37**.
  - [~] **The property grammars.** In stages, because the whole is a compiler
    for CSS's value definition syntax and its terminals.
    - [x] **The property table. 495 properties, 79 shorthands**, generated by
      `kin/scripts/properties.py` from mdn/data's `css/properties.json` and
      committed. Name, whether it inherits, its initial value, and its DIRECT
      longhands — a shorthand may name another, so expanding the whole way is
      a worklist walk in `kin/propname.kin`.

      mdn/data rather than webref for one reason: webref is generated from the
      specs and is the better authority on a grammar, but it does not record
      which longhands a shorthand expands into. See `test/props/README.md`.

      The stylesheet arena now records each declaration's property row, looked
      up once where there is one declaration rather than once per element.

      Gate: `bb props` — 2403 assertions over 495 names. **Not conformance
      evidence**: it scores the READING of the table (the search, the case
      folding, the escapes, the expansion terminating in longhands), not the
      table. Whether `color` inherits is a question the cascade's corpus asks.
    - [x] **The value definition syntax compiler.** `kin/scripts/valuegrammar.py`
      parses the notation CSS Values §2.6 defines — `|`, `||`, `&&`,
      juxtaposition, `[ ]`, `( )`, functions, `?`, `*`, `+`, `{A,B}`, `#`,
      `!`, and `<type [min,max]>` — and emits a flat program: 495 property
      grammars and 252 named syntaxes in 16 649 cells. A reference is
      indirected through an entry table, which is what lets `<calc-sum>`
      reach itself.

      **The output is checked by round trip.** The generator prints each
      compiled grammar back out of the FLAT ARRAY — not out of the parse tree
      — and refuses to emit if it does not match what was written. All 495
      round-trip.

      Seven of the 25 terminals are marked **unchecked** (`attr-name`,
      `attr-unit`, `autospace`, `intrinsic-size-keyword`, `syntax`, `x`, `y`),
      so a consumer can tell "this value is wrong" from "nome cannot say".
    - [x] **The matcher and the terminals.** `kin/values.kin` maps a SET of
      input positions to the set each node can reach — an NFA simulation over
      the grammar — so `||` and `&&` are a search over states rather than a
      backtrack over orderings, and there is nothing to undo. Recursion walks
      the grammar, whose depth a generated table fixes; the loop walks the
      component values, whose number a document chooses.

      18 of the 25 terminals are decided. A math function stands wherever its
      TYPE does, which the math layer answers, and a `<type [min,max]>` bound
      travels down from the reference that carries it to the number three
      nodes deeper.

      Corpus: `bb values` — 294 WPT parsing files.
    - [x] **The grammars come from w3c/webref**, which is generated from the
      specs, falling back to mdn/data where webref publishes no definition —
      815 from webref, 18 from mdn. mdn keeps the two jobs webref cannot do:
      which properties exist, and which longhands a shorthand expands into.

      Two things the merge needed that reading the data did not suggest: the
      **CSS 2 snapshot is published too**, and taking the first definition
      gave a hundred and fifty properties their 1998 grammar — `display` was
      `inline | block | … | inherit`; and webref lists every **keyword** a
      property accepts as an entry beside the type definitions, one of which
      is `mix-blend-mode`'s `color`, so `<color>` was defined as the word
      `color` and every colour in the corpus became invalid.

    - [x] **`bb values` is green: 1688 of 1688**, with 143 rows answered
      `cannot say` and 42 excluded. Six defects between the engine and the
      corpus reader, each of which had been quietly wrong:
      - **The omittable comma.** CSS Values says a comma beside an omitted
        optional is omitted too, which is why `rgb(0, 0, 255)` is a colour:
        its grammar writes the comma outside the optional alpha. Both
        directions — `, X?` and `X? ,` — and not before a `#?` list, which
        would have made `linear-gradient(red)` a gradient.
      - **A primitive is always a terminal**, whatever a data file says: mdn
        defines `<integer>` as `<number-token>`, which accepts `1.2`.
      - **`default` is not a CSS-wide keyword.** It is reserved and excluded
        from `<custom-ident>`, which is a different list — with it among the
        wide keywords, `page: default` was valid for every property.
        `revert-layer` was missing from that list and is one.
      - **A math function's type is three answers, not two.** `calc(40% +
        50px)` is a length and `tab-size` takes a length and the declaration
        is still invalid, because what it takes is a length that resolves
        without a basis.
      - **End of input closes a block and leaves no closer to step over**, so
        `ornaments(one historical-forms` was reading as `ornaments(one`.
      - **The corpus comments assertions out**, and the extractor was scoring
        them — `// test_valid_value("height", "available")` beneath a note
        that the value left the spec.

      The 42 exclusions are all one kind: the vendored spec data is older than
      the test. Re-vendoring `test/props/webref` moves them and nothing in the
      engine does, which is why each heading names the grammar.
    - [x] **Declaration validity**, which is what the two above are for.
      `nome.values/check-sheet` walks a built stylesheet and `nome.sheet/
      prune` unlinks the declarations that fail — the record stays in the
      arena and stops being reachable, which is what "dropped at parse time"
      means when there is no CSSOM to watch a half-built sheet.

      **Three questions, in the order `@supports` asks them**, and that is
      the definition rather than a coincidence: `@supports (p: v)` is true
      exactly when a stylesheet that wrote `p: v` would keep it. A custom
      property is kept whatever its value says; an unknown property is
      dropped, because the table has all 495 of them; and `cannot say` is
      kept, because dropping a declaration nome cannot fault would be nome
      deciding it by silence. See D175.

      Gate: `bb values` runs all 1831 corpus rows a second time through the
      stylesheet — built, checked, pruned — and requires the two paths to
      agree. Verified to FAIL against the un-fixed code: with `prune` a
      no-op, 895 of the 1831 disagree. And the identity gate's stylesheet
      now carries an invalid value, an unknown property and a custom
      property, so `test/ir/sheet.ir` is the PRUNED arena and four
      languages have to agree on which declarations are left and in what
      order — which also fails with `prune` a no-op.
  - [x] **Color 4.** Split, because it is four things and only the first is
    arithmetic nome already has. All four are done: the corpus, the other
    colour spaces, the conversions and the two Color 5 functions.
    **`bb color` — 9024 of 9024**, twelve WPT files, of which 970 rows are
    scored with the corpus's own epsilon and the rest exactly. What is
    still deferred belongs to other phases — `var()` to P2.18, a container
    unit to P2.19, `currentcolor` and `light-dark()` to the cascade — and
    to one item of its own, CSS Values 4 §10's exponential and
    trigonometric functions, which are in the parking lot below.
    - [x] **The corpus first.** Six of WPT's `css/css-color/parsing/
      color-computed*.html`, vendored verbatim into `test/color4/`, 4159
      rows. The PARSING tests are not here and are not needed: `<color>`'s
      grammar comes from webref and is Color 4's, so `lab()`, `oklch()` and
      `color-mix()` are already valid declarations — what they do not do is
      produce a colour, which is what these rows ask.

      `bb color` scores both halves with one serialiser and **gates both**:
      **5185 of 5185**, the Color 3 rows and 4151 Color 4 ones. It gated
      the Color 3 half alone while the other was not green, which is
      P2.6e's rule — a corpus becomes a gate once it passes, because the
      way to make it pass early is to vendor only the rows that already do.

      Eight rows are excluded by name, and they are the one place nome
      answers differently ON PURPOSE: `rgb(calc(NaN), 0, 0)` and
      `rgb(calc(0 / 0), 0, 0)` are `rgb(0, 0, 0)` in CSS and are not
      colours at all under SPEC §7, which has no NaN to clamp. The same
      divergence already costs `test/css-lengths/exclusions.txt` its
      `abs(NaN)` rows.
    - [x] **`hwb()`**, which needs nothing `hsl()` did not: the pure hue is
      `hsl(H 100% 50%)`, scaled by what the white and the black leave and
      offset by the white. Two things the spec says that a reading might
      not: with `W + B >= 1` there is no hue left and the answer is the grey
      `W / (W + B)`, and the amounts are **not clamped first** — clamping
      throws away the ratio, which is the difference between
      `hwb(0 200% 100%)` being the grey two thirds up and being the grey
      halfway up. In the identity gate as a second colour probe, because
      `hwb()` shares no arithmetic with `hsl()` past the pure hue.
    - [x] **A math function as a colour component.** `rgb(calc(…), 0, 0)`
      and the rest. Three parts:

      **CSS Values 4's math constants** — `e`, `pi`, `infinity`,
      `-infinity` and `NaN`. `-infinity` is one ident and not a negated
      one, because the tokenizer takes `-` before a name-start character as
      the start of a name. An infinity **saturates at the engine's limit**,
      which is `px-limit`, the one `div-one` already saturates at — so an
      infinity written out and an infinity arrived at by dividing agree. A
      NaN is **not a value but a refusal**, per SPEC §7, and that is the
      answer `eval-over` has always given a division by zero.

      **`parse-color` takes the math layer's four scratch arenas**, and the
      colour half of `kin/cssvalues.kin` moved below the math half to do
      it: kin wants a function defined before a use it cannot defer, and
      the two halves' six shared helpers were hoisted above both. A pure
      move — `bb color`'s Color 3 rows are the proof it changed nothing.

      **A math function counted as a NUMBER in a channel and only as a
      number**, when the math layer had two sorts and a percentage inside
      a `calc()` had no basis a channel could give it. So
      `rgb(calc(50%), 0%, 0%)` was refused rather than guessed at, and a
      `calc()` hue was refused for want of an angle type. See D178.
      - [x] **A percentage inside a `calc()` in a colour channel**, which
        wants the channel's own range as the basis — and an angle in one,
        which wants the hue's. **Both already work**, and this line said
        they were refused and that nothing in the corpus reached them.
        Neither was true any more: the math layer grew a percentage and an
        angle sort (D424's widening), and the corpus has sixteen rows that
        exercise them — `rgb(calc(50% + (sign(1em - 10px) * 10%)), 0%,
        0%, 50%)` is `rgba(153, 0, 0, 0.5)` and
        `hsl(calc(50deg + (sign(1em - 10px) * 10deg)), …)` is hue 60,
        both scored and both passing. Probed directly as well:
        `rgb(calc(50%), 0%, 0%)` is `rgb(128, 0, 0)`,
        `hsl(120, calc(50%), 50%)` is `rgb(64, 191, 64)`,
        `hwb(120 calc(50%) 0%)` is `rgb(128, 255, 128)`. See D429.
    - [x] **`none`, the missing component.** `bb color` — **5268 of
      5268**, the 32 rows scored, the deferral gone, and thirteen
      refusals the corpus has no place for written as laws. Color 4 carries
      "this channel was not given" through computation; nome carries a
      mask, a space and the components that space is written from. The
      analysis it was built to, which held:
      - **The 32 split in half and the halves serialise differently.**
        Sixteen are `hsl()`/`hwb()` and keep their OWN form with their own
        units — `hsl(120 80% none)` computes to `hsl(120 80% none)`, the
        `%` surviving. Sixteen are `rgb()`/`rgba()` and become
        `color(srgb …)` — `rgb(128 none none)` to
        `color(srgb 0.50196078 none none)`. A legacy colour cannot express
        a missing component, and each space's modern form is different.
      - **rgb needs no original units after all.** `0.50196078` is 128/255
        and `rgb(20% none none)` gives `color(srgb 0.2 …)`, which is 51/255
        exactly — so the serialiser prints BYTE/255 to eight decimals with
        trailing zeros stripped, and the byte nome already stores is
        enough. Only `hsl`/`hwb` need their components kept.
      - **The output can extend rather than change.** Every colour path
        funnels through `push-rgba`, and `parse-color-range` has ONE
        consumer. So cells 0..3 keep meaning r, g, b, alpha and cells 4..8
        can carry a mask, a space tag and the three origin components,
        leaving every existing reader untouched.
      - **`none` is modern-syntax only**, like the bare numbers D424 added:
        the legacy comma form does not take it, so the test is on the
        SEPARATOR exactly as `polar-kind` already does it.
      - **Missing components convert as zero**, which is what lets r, g and
        b still be computed for a colour that will not serialise from them.

      And two things the analysis did not see, both caught by the corpus
      the moment the rows were scored:
      - **An alpha is not an rgb channel.** Running an absent one through
        the channel conversion turned it into `/ 0`.
      - **A polar component is stored as a fraction and written as a per
        cent.** The conversion divides by a hundred to get a fraction of
        one, and `hsl(120 80% none)` computes to itself rather than to
        `hsl(120 0.8% none)` — so the hundred goes back on at the push.

      And scoring them showed sixteen more had been deferred for a reason
      that was not true: an expectation reading `color(srgb …)` is not
      another colour space, it is how Color 4 writes an sRGB colour whose
      component is missing, because the legacy form cannot. nome answers
      those exactly. **No colour-space deferral is left** — eleven rows
      are held back in total, for a container unit, `var()`, and
      `currentcolor`.

      **The mutation pass found what the corpus structurally cannot.**
      WPT's computed-value files carry only values that ARE colours, so
      nothing in them shows that the legacy comma syntax refuses `none` —
      a mutation accepting it passed all 5239 rows. Nine refusals are
      written as laws beside the corpus now, and scoring them caught a
      case the analysis had missed entirely: `hsl(none, 100%, 50%)` was
      accepted, because the hue is read BEFORE the separators are known
      and only the saturation and lightness were being guarded.

      **And then one mutation still survived, and that was the real
      find.** Deleting the legacy form's `none` test changed no score —
      because `rgb()` read its FIRST channel with `chan-kind`, which has
      no answer for `none`, so `rgb(none 0 0)` was refused outright and a
      `-2` never reached the kind-agreement test to be caught by it. The
      corpus could not say so: it has no row whose red alone is missing.
      Reading the first channel like the other two fixes both — and the
      mutation STILL survived, for a second reason the first had hidden:
      `rgb(none, 0, 0)` is refused by the rule that the legacy form's
      kinds must AGREE, whether or not `none` is tested for, while
      `rgb(none, none, none)` agrees with itself. Four all-missing
      refusals are laws now too. `bb color` — **5268 of 5268**, eleven
      deferred, eight excluded by name.

      **One mutation survives on purpose.** A missing component
      converting as its own value rather than as zero cannot be seen,
      because `chan-value` on an identifier already answers nothing. The
      explicit `-2 → 0` stays: it states Color 4's sentence instead of
      leaning on what another function happens to return for input it was
      never designed to take — the coupling D424 flagged in `polar-kind`.
    - [x] **The other colour spaces**: `lab()`, `lch()`, `oklab()`,
      `oklch()`, `color()`, `color-mix()`, and relative colour syntax.
      All seven, plus `contrast-color()`.

      **This line used to say they need a cube root and the sRGB transfer
      function's 2.4 power specified float-free, "which is SPEC §10 work
      before it is code". Both halves were wrong.** SPEC §10 is
      *Performance*; the rule for arithmetic that is not a ratio of
      polynomials is **§7.1**, which D422 already wrote — fixed point at a
      stated scale, integer operations only, a table generated and
      committed or no table, rounding half away from zero, accuracy
      measured against `math` in the harness. And `nome.pow` already has
      the logarithm, the exponential and the power those two need, to
      0.000024, 0.000238 and 0.000301. **There is no SPEC work left in
      front of this.** See D430.

      **What is actually in front of it is the corpus, and it is
      vendored-for nothing yet.** The six files here are hex, hsl, hwb,
      named, rgb and the general one; `lab(`, `lch(`, `oklab(`, `oklch(`
      and `color-mix(` appear in none of them, and the only `color()` is
      the sixteen `color(srgb …)` the `none` work now scores. WPT has the
      rest, surveyed:

      | file | bytes | what it is |
      | --- | --- | --- |
      | `color-computed-lab.html` | 9.8K | the Lab/LCH/OKLab/OKLCH four |
      | `color-computed-color-function.html` | 34K | `color()`'s other keywords |
      | `color-computed-color-mix-function.html` | 71K | `color-mix()` |
      | `color-computed-relative-color.html` | 84K | Color 5's `from` |
      | `color-computed-none.html` | 80K | **not what its name says** |
      | `color-computed-powerless.html` | 67K | powerless components |
      | `color-computed-contrast-color-function.html` | 3.0K | `contrast-color()` |

      `color-computed-none.html` was vendored on the strength of its name,
      on the theory that the `none` work above had been graded by only the
      32 incidental rows in the general files. **It does not test `none`
      parsing at all**: all 678 of its rows are relative colour syntax or
      `color-mix()`, so it belongs to this item and not that one, and it
      was removed again rather than left sitting in `wpt/` contributing
      nothing. The 32 rows really were all there was.

      **And these files are a ±0.01 oracle, not an exact one.** They state
      their rows with `fuzzy_test_computed_color`, which strips the numbers
      out of both serialisations, compares the remaining skeleton exactly,
      and compares the numbers with an epsilon defaulting to **0.01** —
      because, in WPT's own words, `color-mix` and relative colour syntax
      "perform float arithmetic on color channels". So this corpus cannot
      settle nome's last digits, and must not be allowed to look as though
      it has. It bounds the error; §7.1 rule 5 states it. That split is
      D375's, one step further on: a corpus whose authority is another
      implementation cannot settle what that implementation is itself
      approximating — but it can say how far off is too far.

      Note also that the epsilon is on the SERIALISED number, whose scale
      differs per column: 0.01 of an sRGB component is a part in a hundred,
      0.01 of Lab's `L` is a part in ten thousand, and 0.01 of a hue in
      degrees is a part in thirty-six thousand. One epsilon, three
      accuracies.
      - [x] **Vendor them.** `color-computed-lab.html` is in, 128 rows,
        deferred by name — and reading it removed the last of this item's
        blockers. **The Lab and OKLab families compute to THEMSELVES.**
        Every one of the 128 has its expectation in the same space as its
        input: `lab(50 -20 0)` computes to `lab(50 -20 0)`, `oklch(0.1 0.2
        1.28rad)` to `oklch(0.1 0.2 73.3386)`. Not one needs a conversion,
        a cube root or the transfer function. What they need is a colour
        CARRIED in a space that is not sRGB — which is exactly the
        nine-cell answer the `none` work built, with four more space tags.
        The rules the corpus states, all of them arithmetic nome has:
        - `L` is a number or a percentage and **clamps to [0, 100]**
          (lab/lch) or **[0, 1]** (oklab/oklch); `100%` is the top of that
          range.
        - `a` and `b` are numbers or percentages against **125** (lab) and
          **0.4** (oklab), and are **not clamped** — `lab(50 -200 200)`
          stays.
        - `C` is against **150** (lch) and **0.4** (oklch), clamps at
          **zero below only** — `lch(20 -20 0)` is `lch(20 0 0)`,
          `oklch(1 2.3 0)` keeps its 2.3.
        - `H` is an angle or a number, **normalised into [0, 360)** —
          380, -340, 740 and -700 all serialise as 20.
        - Alpha clamps to [0, 1] and is **omitted when it is one**.
        - The percentage references differ per space and per component,
          which is five numbers to get right and the likeliest place to be
          wrong.
      - [x] **`lab()`, `lch()`, `oklab()` and `oklch()`.** `bb color` —
        **5382 of 5382**, all 128 rows answered: 110 scored, 18 excluded
        by name. Four functions and one body, because the corpus says they
        differ in three numbers and nothing else.

        **A COLOUR THAT IS NOT sRGB GETS ITS OWN KIND.** `ck-space`, and
        the alternative was silent: `lab(50 -20 0)` has no r, g and b
        until there is a conversion, so answering `ck-rgba` with zeros
        would have made it paint BLACK with nothing anywhere saying so. A
        kind a caller has to handle is a caller that cannot get it wrong
        by doing nothing. The cells are the `none` work's nine, with 0..2
        holding nothing meaningful — which is the whole difference.

        **SIX SIGNIFICANT DIGITS, AND THE CORPUS COULD NOT SETTLE IT.**
        Its one revealing row, `lch(10 20 1.28rad)` → `73.3386`, reads
        equally well as six significant digits or as four decimal places.
        Chrome was asked directly — `--headless --dump-dom` over a page
        that sets a colour and reads `getComputedStyle` back — and
        `lch(50 123.456789 12.3456789)` computes to `lch(50 123.457
        12.3457)`. Six significant digits.

        **AND THE SCALE DIVERGES BELOW A MILLIONTH.** A component is
        carried at `one`, so its resolution is ABSOLUTE where Chrome's is
        relative: Chrome serialises `lch(10 20 0.001rad)` as `0.0572958`
        and nome has only `0.057296` to serialise. No row goes near it.
        Stated in `sixSig` so the first one that does is recognised
        rather than puzzled over.

        **EIGHTEEN ROWS ARE THE NaN AND INFINITY DIVERGENCE**, twelve of
        the first and six of the second — and the second is new. SPEC §7's
        infinity rule was free while every channel was an sRGB one, which
        clamps to 255 and agrees with CSS. A CHROMA HAS NO CEILING:
        `lch(50 calc(infinity) 0)` keeps its `calc(infinity)` unresolved
        in Chrome and saturates at `lu-limit` in nome, which is 1200. AND
        A HUE WRAPS RATHER THAN CLAMPS: `lch(50 10 calc(infinity))` is
        hue 0 in Chrome and 120 in nome, `lu-limit` modulo a turn. A wrap
        has no way to agree with a clamp about a value that is not a
        number. Both are visible and neither is silent, which is what
        SPEC §7 asks — but they are not the same string.

        **THE MUTATION PASS: thirteen, twelve caught.** The five
        percentage references are each held by one row and die
        separately; so do the clamps, the hue-versus-`b` split, the
        comma refusal and the missing-component bit. Two apparent
        survivors were MY OWN BROKEN PATTERNS — a template copied
        without its third header, so the mutant body was inserted under
        a fresh name and the real function never changed. A driver whose
        mutation does nothing reports a survivor and looks exactly like
        a gap in the corpus. See D432.

        **ONE REAL SURVIVOR BECAME A LAW.** Every percentage in the
        corpus scales EXACTLY — `lab(20% -50% 90%)` is -50 times five
        quarters, no remainder anywhere in the file — so truncating
        instead of rounding half away from zero changed no score. And
        Chrome cannot settle it either: `lab(0 0.720002% 0)` is
        0.9000025 exactly, a tie, and Chrome answers 0.900002 because its
        arithmetic is binary floating point. SPEC §7.1 rule 4 says half
        away from zero, so four ties are scored AGAINST THE SPEC and the
        divergence from Chrome is stated rather than inherited — D375
        again.

        **ONE SURVIVES ON PURPOSE**, the same shape as the `none` work's:
        `lab-zero` returning the value instead of zero for a missing
        third component is invisible, because both paths that feed it
        already answer zero. It stays, so the rule is stated here rather
        than resting on what `hue-or-zero` happens to return for input it
        was not designed to take.

        **AND IT IS IN THE IDENTITY GATE.** `oklch(60% 80% 1.28rad /
        40%)` is a fifth colour probe, chosen because every component
        needs converting and because the i64 multiply that scales a
        percentage against a range with no clamp is the one arithmetic
        here where four languages could plausibly part company. They do
        not.
      - [x] **`color()`, which is the next one and is NOT fuzzy.** This
        line used to say the remaining six files were the fuzzy ones;
        two of them are not. The survey, by counting each file's own
        assertion helper:

        | file | exact | fuzzy | loops |
        | --- | --- | --- | --- |
        | `-color-function` | **179** | 0 | 2 |
        | `-color-mix-function` | 0 | 511 | 2 |
        | `-relative-color` | 0 | 618 | 3 |
        | `-powerless` | 0 | 570 | 0 |
        | `-none` | 0 | 678 | 0 |
        | `-contrast-color-function` | 0 | 0 | 0 |

        **`color()` COMPUTES TO ITSELF TOO.** All 57 distinct rows keep
        the space they were written in, so it is the same carry-and-
        serialise job the Lab family turned out to be, with a percentage
        reference of ONE and **no clamp** — `color(srgb 400% 0 10/50%)`
        is `color(srgb 4 0 10 / 0.5)`.

        **AND IT IS 468 ROWS, NOT 179**, because two JavaScript loops
        generate the rest: seven RGB-ish spaces × 31 rows and three XYZ
        spaces × 24. That is the extractor's one named blind spot —
        `extract.py` already reports "N assertions are built by a
        JavaScript loop and are not extracted" — so expanding
        `for (const X of [ … ]) { … }` with `${X}` substitution is the
        first step. **A row whose `${…}` cannot be resolved must be
        DROPPED AND COUNTED, never emitted literally**: the second loop
        carries `const resultColorSpace = colorSpace == "xyz" ?
        "xyz-d65" : colorSpace`, which is a ternary and not a
        substitution, and a corpus that silently scored
        `color(${resultColorSpace} …)` as a string would be worse than
        one that skipped it.

        The kin side needs one thing the Lab family did not: a NAME
        TABLE. Ten space keywords of seven different lengths, so
        `name-eq4` and `name-eq5` do not reach and something like
        `color-keyword`'s lookup does.
        - [x] **The extractor unrolls `for (const X of [ … ])`**, which
          it had walked straight past since it was written — the note
          it prints every run, `N assertions are built by a JavaScript
          loop and are not extracted`, was that. **446 `color()` rows are
          vendored and deferred by name**; `bb color` holds at **5382 of
          5382** and the `another colour space` deferral is now empty.
          Three things this turned up:
          - **The ternary was load-bearing.** `const resultColorSpace =
            colorSpace == "xyz" ? "xyz-d65" : colorSpace` is where the
            corpus says `color(xyz …)` SERIALISES AS `color(xyz-d65 …)`,
            the `xyz` keyword being an alias. Skipping the loop would
            have dropped the only statement of that rule along with 72
            rows, so the one form present is evaluated and every other
            form is left unsubstituted.
          - **An unresolved `${…}` is dropped and COUNTED**, never
            emitted literally. A corpus holding `color(${x} 0 0 0)` as a
            string would score nome on whatever it did with nonsense.
            The count is zero today, which is the point of printing it.
          - **The deferral had to ask about the INPUT, not the row.**
            `OTHER_SPACE` tests input and expectation together, and
            `color(srgb …)` as an EXPECTATION has been answered since the
            `none` work — it is how an sRGB colour with a missing
            component is written. As an INPUT it is the function itself.
            Deferring on the joined string would have hidden 56 rows that
            already pass; deferring on neither failed them.
        - [x] **The kin side.** `bb color` — **5786 of 5786**, up from
          5382: all 446 rows answered, 396 scored and 50 excluded as the
          NaN divergence. Only **21 rows are deferred in the whole
          corpus** now — three `currentcolor`, two `var()`, sixteen a
          container unit — and both colour-space deferrals are retired.
          - **The ten keywords are a packed table**, three code points
            to seventeen, so `name-eq4` and `name-eq5` reach neither
            end. `cs-at` and `cs-byte` are PUBLIC and the serialiser
            spells a space out of the same table the parser matched it
            in — a second list of the ten names is a second thing to
            keep right.
          - A component is a percentage against **one** and is **not
            clamped**: `color(srgb 400% 0 10)` is `color(srgb 4 0 10)`.
            The range belongs to the space, not to the syntax.
          - The **`xyz` alias** is mapped at the parse, so the table
            never holds it twice.
          - The infinity half of SPEC §7 costs **nothing** here, unlike
            in `lch()`: a `color()` component has no range to clamp into
            and no turn to wrap around, so a saturated one stays
            saturated and that is what CSS does too.
          - **Mutation pass: five, five caught** — but one only after it
            was given something to catch it with. Dropping the keyword
            table's LENGTH test passed all 5778 rows, because a corpus
            of valid values never spells half a keyword. Eight refusals
            are laws now, in both directions: `color(srg …)` is short of
            an entry and `color(srgbb …)` is past one. Third time this
            file has needed that device (D428, D432) and the same
            sentence each time: **a corpus of valid values cannot show
            what is refused.**
      - [x] **The conversions**, which everything below now waits on:
        Lab↔XYZ↔sRGB and the OKLab pair, needing a cube root and the
        transfer function's 2.4 power. SPEC §7.1 governs. This is the
        first colour work in the phase that is arithmetic rather than
        parsing.

        **`nome.pow` CANNOT SUPPLY THE CUBE ROOT, and the reason is the
        domain rather than the accuracy.** This line used to say it had
        both to 0.000301. It has the *power* to 0.000301, but `po-pow`
        takes a base **at most one** — `kin/pow.kin:166` returns one for
        any base at or above it, which §3.4.2's gradient hint is all it
        was ever written for. Both cube roots here go past that: Lab's
        `f(t)` takes `t = X/Xn`, which exceeds one for anything brighter
        than the white point, and OKLab's takes an LMS value that
        routinely does. `po-sqrt` has no such limit — it is `lu-root` of
        `v * one` in an i64 — so the restriction is `po-pow`'s alone.
        - [x] **`po-cbrt`, on `po-sqrt`'s pattern rather than
          `po-pow`'s** — `kin/pow.kin`, `bb pow` — **27 of 27**, the
          cube root within **0.000008 of one over the whole i32** and
          leaning 0.0000001. An integer root by bisection in an i64 on
          `v * one * one`, with `po-root3` beside it for the same reason
          `lu-root` is its own function: `cbrt` is a floating-point
          function and four languages round it four ways at the last bit.
          **ITS DOMAIN IS THE WHOLE OF THE TYPE AND BOTH SIGNS**, stated
          beside the bound per §7.1 rule 6 and measured there — the sweep
          walks the whole i32 rather than the fractions of one the rest
          of the file walks. A CUBE ROOT IS ODD AND A SQUARE ROOT IS NOT,
          so a negative is answered rather than held at nothing the way
          `po-sqrt` holds it: OKLab's LMS goes negative for a colour
          outside the gamut, and nothing there would be a wrong answer
          and not an absent one. The one value that is not in the domain
          is the bottom of the i32, whose magnitude is one past what
          `m * one * one` holds in an i64; it saturates, which is rule
          6's other half, and the gate walks both ends. AND IT ROUNDS
          RATHER THAN FLOORS, which is §7.1 rule 4 and is *not* what
          `po-sqrt` does — see D438. Wired into the identity probe with
          both signs and both ends, so `check`'s expected literal moved
          in one field and all four arms moved with it. **FOURTEEN
          MUTATIONS, FIVE SURVIVORS, ALL FIVE WITH A REASON** — see D441,
          and D442 for the SPEC gap the first of them found. **AND IT IS
          NOT THE CUBE ROOT THE CONVERSIONS WILL CALL**, which D446 found
          afterwards: 65536 is `nome.pow`'s scale and a colour needs
          fifteen times finer. It is the module's own completion and the
          identity probe's, and the line below is where the conversions'
          cube root goes.
        - [x] **The matrices and the white points**, generated and
          committed per §7.1 rule 3 — `kin/scripts/cxtable.py` writes
          `kin/cxtable.kin`, `bb tables` proves the committed file is
          what the script says, and `bb cxtable` — **10 of 10** — proves
          that what the script says is a set of matrices rather than a
          set of numbers. **SIXTEEN MATRICES AND TWO WHITE POINTS AT
          2^28**, three bits of headroom over the largest entry (3.2410,
          XYZ to linear sRGB) and a power of two so the division after a
          multiply is exact. **DERIVED FROM CHROMATICITIES, NOT COPIED
          FROM SAMPLE CODE** — §10's primaries and white points are the
          normative part and §14's matrices are a convenience, so the
          generator works in exact rationals and rounds once, half away
          from zero. D375 again: a number copied out of sample code is a
          number nobody here could check. THE ONE INDEPENDENT LAW IS THE
          LUMINANCE ROW — the middle row of a linear-to-XYZ matrix is the
          space's luminance coefficients, published in standards that
          never mention a matrix, and the only right answer in the gate
          that did not come from this repository. See D443 and D444.
          - [x] `nome.cxtable` joined `kin/scripts/check`'s module
            lists when `nome.convert` did, which is when it acquired a
            caller — an unreferenced module in four languages is four
            warnings rather than a proof.
        - [x] **A SCALE FOR THE CONVERSIONS, WHICH IS NOT 65536** — the
          thing D436 missed. **2^24**, with the Lab family in units of
          white (D457) and a hue as a fraction of a turn (D456), and
          three chains carried at 2^30 because a chain rounded at its
          own scale leans (D449).
          `nome.pow` works at 65536 because `nome.trig` does, so a
          gradient mixing them needs no conversion. **A COLOUR NEEDS
          FIFTEEN TIMES FINER**, and Chrome says so rather than anyone
          here guessing: asked for `color-mix(in lab, red, blue)` it
          answers `lab(41.9277 74.5607 -21.0676)` and for
          `color-mix(in display-p3, red, blue)`
          `color(display-p3 0.458734 0.100055 0.549017)` — **six
          significant digits**, so a component's last printed place is
          1e-6 and L's is 1e-4. At 65536 a component resolves to 1.5e-5
          and `L = 116·cbrt(t) − 16` resolves to 1.8e-3: fifteen times
          and seventeen times too coarse, BEFORE any accumulated error.
          See D446. The same bound governs painting, which is the caller
          that is not going away: a 16-bit PDF sample is 1.5e-5.
          - [x] **`cv-cbrt`, a cube root at that scale** —
            `kin/convert.kin`, `bb convert` — **9 of 9**, within **one
            unit of the exact nearest** over the whole domain and
            **0.000000033 of one** against `math`, leaning 4e-10. That is
            230 times finer than `po-cbrt`, which is the point.
            `po-root3`'s bisection compares `r^3` against `v · one · one`
            — exact, and it costs the scale, since an i64 holds `one^3`
            and no more: 2^20 leaves a domain of 8 and 2^24 leaves one of
            0.002. SO THE CUBE IS NEVER FORMED. The comparison is made a
            factor of `one` down — `q · r` against `v · one`, with `q`
            kept EIGHT BITS FINER than the scale — and the one rounding
            that costs is `one / (6·256·r)` of a unit, largest where the
            value is smallest, which is why the gate's sweep and the
            identity probe are both GEOMETRIC. The domain is **sixty-four
            of one**, stated beside the error per rule 6, saturating
            rather than refusing; and those eight bits and that domain
            are the same budget spent twice, which is why it is not
            larger. Wired into the identity probe — `check`'s expected
            literal gained a field and all four arms agree on it. See
            D447. **FOURTEEN MUTATIONS, SIX SURVIVORS, ALL SIX
            MEASURED** — and the one real gap was that a bound of a unit
            cannot see a wrong rounding POINT, since a unit is all a
            wrong rounding point is worth. The gate scores the COUNT of
            answers that are not exactly nearest as well as the width.
            See D448.
          - [x] **`cv-powr`, a power at that scale** — `kin/convert.kin`,
            `bb convert` — **23 of 23**. A logarithm by squaring and an
            exponential by roots, as `nome.pow` does it, with one
            difference that is the whole design: **THE CHAINS ARE
            CARRIED AT 2^30 AND ANSWER AT 2^24**. Twenty-four squarings
            and twenty-four roots rounded at the answer's own scale
            would lose half a unit at every link in the same direction —
            which is what `bb pow` had to measure a bias for — and six
            bits of headroom cost nothing, since a product of two values
            at 2^30 is 2^60. MEASURED: the logarithm within **6.0e-8 of
            one**, the exponential within **6e-9 relative** leaning
            -2.6e-9, the power within **1.23e-7 relative**, and a power
            through its own inverse returns the base within 42 units of
            2^24. Against `nome.pow`'s 0.000238 that is a factor of
            forty thousand. THE ERRORS ARE SCORED NET OF HALF A UNIT and
            relatively, because an exponential's answer spans a unit of
            2^24 to sixty-four of one: an absolute bound is met by
            everything at the bottom and nothing at the top, and a plain
            relative bound by nothing at the bottom. See D449. The
            domain is every non-negative base an i32 holds and every
            exponent to `cv-max`; a NEGATIVE BASE IS NOTHING rather than
            an error, because css-color-4's transfer functions take the
            absolute value and restore the sign themselves.
          - [x] **The transfer functions** — `kin/convert.kin`,
            `bb convert` — **34 of 34**. Four shapes covering six spaces
            (sRGB and Display P3 share theirs; `srgb-linear` and the
            three `xyz` spaces have none), each sign-symmetric, within
            **0.0000021 of one** of css-color-4's own formula in
            floating point. **ALMOST EVERY CONSTANT IS AN EXACT
            RATIONAL** and is never rounded before it is used: 12.92 is
            323/25, 1.055 is 211/200, 0.04045 is 809/20000, 0.0031308 is
            31308/10^7, and the eight exponents are 12/5, 5/12, 563/256,
            256/563, 9/5, 5/9, 20/9 and 9/20 — which is why `cv-powq`
            takes a RATIO rather than a value. The two exceptions are
            Rec.2020's alpha and beta, which the specification prints as
            decimals because they are defined by the curve being
            continuous rather than by a ratio — so the gate checks THE
            JOIN, where a constant mistyped in its last digit shows up
            and almost nowhere else. See D450.
            - **AND a98-rgb LOSES A DARK COLOUR**, which is the finding
              rather than the bug: it is the one space with NO LINEAR
              FOOT, so a component under **6350 units of 2^24 (0.000378
              of one)** raises to under half a unit of linear light and
              is gone. sRGB, ProPhoto and Rec.2020 all meet a straight
              segment near nothing and that is exactly what a foot is
              for. The round trip is therefore scored in the direction
              that can hold it — **1.6e-7 relative** — and a98's floor is
              measured and printed rather than tolerated silently. D451.
            - **SIXTEEN MUTATIONS, FOUR SURVIVORS, AND ALL FOUR ARE THE
              SAME SURVIVOR**: a join moved by one unit of argument.
              Twelve were caught, including every exponent, every slope
              and the sign restore. The four that were not are
              unobservable BY CONSTRUCTION — the two pieces of each
              curve meet, so moving the join by a unit changes the answer
              by at most a unit, which is the property alpha and beta
              exist to provide. Measured rather than argued: at sRGB's
              join the foot and the shoulder differ by **nought or one
              unit** across the whole band a one-unit shift moves. The
              joins are walked 1200 units either side against the
              specification's formula at a tolerance of four units
              anyway, which catches a threshold that is wrong by
              anything that matters — ProPhoto's 1/512 read as 1/256 is
              caught there. D452.
          - [x] **And the gate bounds rather than settles** — done,
            and the bound is **2.7e-4 of white for ten spaces and
            8.7e-3 for the two with a steep foot**, with the evidence
            that the remainder is Chrome's rather than nome's. Chrome's
            six digits come out of binary floating point, and matching
            them exactly would be matching a float's rounding — the trap
            D375 names and the one the four `lab()` rounding laws
            already refused. See D458.
      - [x] **The four fuzzy files, measured before they are vendored**
        — and "fuzzy" turns out to be WPT's own word rather than this
        roadmap's judgement. **2376 ROWS IN FOUR FILES**, none of which
        the extractor can see today:

        | file | rows | `color-mix` | relative (`from`) | non-sRGB space |
        |---|---:|---:|---:|---:|
        | `color-computed-color-mix-function.html` | 511 | 511 | 0 | 258 |
        | `color-computed-none.html` | 678 | 452 | 226 | 561 |
        | `color-computed-powerless.html` | 570 | 352 | 222 | 428 |
        | `color-computed-relative-color.html` | 617 | 7 | 615 | 271 |

        - **EVERY ROW CALLS `fuzzy_test_computed_color`**, not
          `test_computed_value`, which is why `extract.py` sees none of
          them — it looks for the latter. That is the concrete first
          step and it is small.
        - **AND WPT'S OWN EPSILON IS 0.01.**
          `css/support/color-testcommon.js` compares these rows with
          `assert_array_approx_equals(..., epsilon)` defaulting to 0.01.
          So the decision that the conversions gate should BOUND rather
          than settle (D446, D458) is not nome's concession — it is the
          corpus's own comparison rule — and nome's measured bound,
          **2.7e-4 of white for ten spaces and 8.7e-3 for the two with a
          steep foot**, is already inside it with room. D462.
        - What is left is therefore two features and not four files:
          **`color-mix()`** (1315 rows across three files) and
          **relative colour syntax** (1063 rows across three). The
          conversions they both stand on are done.
        - [x] `color-mix()`: the interpolation rules — premultiplied
          alpha, the hue shorthand (`shorter`/`longer`/`increasing`/
          `decreasing`), percentage normalisation, and `none` carried
          through as a powerless component.
          - [x] **`hsl` and `hwb` as interpolation spaces**, which is the
            first thing this needs and belongs to `nome.convert` rather
            than to the mixing — see the conversions item below. D463.
          - [x] **The interpolation itself**, which is its own module —
            `kin/mix.kin`, `bb mix` — **12 of 12**. css-color-5 §3.3 says
            how a mix is CALCULATED and css-color-4 §13 says what one step
            of it MEANS, and `nome.mix` is the two together and adds no
            colour science at all: what it adds is bookkeeping, and the
            bookkeeping is where the rules are. D464.
            - **IT IS A FOLD AND NOT AN AVERAGE**, which the specification
              says and the corpus proves: `color-mix(in srgb, red, green,
              blue)` is a third each and `color-mix(in srgb, red 0%,
              green 0%, blue 0%)` is **a quarter, a quarter and a half**,
              because a pair whose percentages sum to nothing mixes at a
              half and the result carries the pair's whole weight into the
              next step. An implementation that averaged would answer the
              first row and not the second.
            - **THE ALPHA MULTIPLIER IS `min(total, one)`**, which makes
              two rules one: a mix whose percentages sum to less than a
              hundred is transparent in proportion, and a mix whose
              percentages are all nothing is transparent entirely. Twenty
              percentage lists from the corpus are scored against
              css-values-5 §6.1, and **each of them adds up to one
              exactly** — the shares telescope rather than dividing,
              because a third of 2^24 is not a number and three rounded
              thirds would leave a mix of a colour with itself a unit
              short of that colour.
            - **THE ANALOGOUS SET IS THE RULE WITH TEETH.** A missing
              component crosses a conversion when its CATEGORY does; when
              it does not, what crosses is the whole set of components
              with no category in common. `oklab(0.1 none none)` in OKLCH
              is `oklch(0.1 none none)` and not `oklch(0.1 0 0)`;
              `hwb(none none none)` is `hsl(none none none)`, whiteness
              and blackness having no category at all; and half a set is
              not a set.
            - **AN i64 OVERFLOWED AND `decreasing` TOOK A COLOUR HALF A
              TURN AWAY.** `mx-div` tested the sign of its answer by the
              product of numerator and divisor, which for a value at 2^24
              divided by 2^24 is 1.4e21 — so a hue interpolated with
              itself came back a unit light, three steps of that made
              `h1 < h2` true, and the fix-up added a whole turn. The law
              that caught it is the one that says a colour mixed with
              itself is that colour EXACTLY. SPEC §7.1 rule 2 already
              says an i64 that overflows is a bug and not a wrap, and
              `bb check overflow` is the tool that would have found it.
            - **AND `longer hue` IS THE EXCEPTION THAT IS NOT ONE**: a
              colour mixed with itself the long way round is the OPPOSITE
              hue, because the arc of at least half a turn between a hue
              and itself is the whole circle. css-color-4's rule says so
              in as many words and the corpus states it as a row.
          - [x] **The boundary between the two scales** — `mix-down`,
            `mix-up`, `mix-tag`, `mix-untag` and `mix-byte-down` in
            `nome.cssvalues`, `bb mix` — **18 of 18**. The value layer
            keeps a million in the units CSS writes; `nome.mix` and
            `nome.convert` keep 2^24 in units of white. **THREE
            DENOMINATORS COVER EVERY COMPONENT OF EVERY SPACE** — a turn
            of 360, a hundredth, and one — and the crossing is one
            multiplication and one division in an i64, once, which is
            what SPEC §7.1 rule 1 asks of a module that mixes scales.
            - **THE ROUND TRIP IS ELEVEN UNITS OF A MILLION FOR A HUE AND
              ONE FOR EVERYTHING ELSE**, derived rather than measured:
              half a unit of 2^24 is 0.0298 of a millionth, and coming
              back multiplies it by the denominator.
            - **AND THE DOMAIN IS THE CONVERTER'S**, a hundred and
              twenty-seven of white, past which it saturates. A lab `a`
              cannot reach it from a stylesheet and an OKLab one can,
              which is the reference ranges talking: lab's `a` is carried
              in hundredths, so the largest an i32 at a million holds —
              2147 — is twenty-one of white, where OKLab's same 2147 is
              2147 of them.
            - **sRGB CROSSES AS A BYTE AND NOT AS A COMPONENT**, because
              a legacy colour is carried as three of them: 128 is
              0.50196078, which 2^24 holds to within half its last place
              and a million does not.
          - [x] **The parser** — `color-mix-function` in
            `nome.cssvalues`, which reads the optional interpolation
            method, splits each item into its whitespace-separated
            PIECES so that `red 10%` and `10% red` are the same thing,
            parses each colour by calling `parse-color-range` on its own
            range, and builds the rows in the caller's own arena so that
            a nested `color-mix()` costs nothing.
            - **AND IT FORCED A REPRESENTATION CHANGE.** `parse-color`
              resolved `hsl(120deg 10% 20%)` to the three BYTES it
              computes to and forgot the components, which is the
              computed value and is not enough: a mix happens in the
              space the colour was WRITTEN in, so `hsl(180 0% 50%)`
              mixed in hsl keeps the hue 180 its author wrote, and a
              grey read back off three bytes has no hue at all. The
              corpus's own expectations come from the exact components:
              `color-mix(in hsl, hsl(120deg 10% 20%), hsl(30deg 30%
              40%))` is `color(srgb 0.33 0.36 0.24)`, which is
              `hsl(75 20% 30%)` to the last digit. `hsl()` and `hwb()`
              answer the long nine-cell form now whether or not anything
              is missing, and the flag that says "this colour has a
              missing component" moved from the LENGTH of the answer to
              the MASK — which is what it always meant.
          - [x] **And it is not two colours but N:**
            `color-mix(in srgb, red, green, blue)` is 3 of the 1000 rows
            and `color-mix(in srgb, red)` is 1, and **the interpolation
            method is OPTIONAL and defaults to OKLab** —
            `color-mix(white, blue)` is `oklab(0.726 -0.016 -0.156)`.
            The file's own comment says so: *"Absence of colorspace means
            OKLab."*
          - [x] **The serialisation**, which the corpus settles and prose
            would not: a mix in `hsl` or `hwb` comes out
            `color(srgb …)` — NOT `rgb(…)` — unless a component of the
            result is missing, and then it stays in the interpolation
            space. `color-mix(in hsl, hsl(120deg 10% 20%), hsl(30deg 30%
            40%))` is `color(srgb 0.33 0.36 0.24)` and
            `color-mix(in hsl, hsl(120deg 40% 40% / none), hsl(0deg 40%
            40% / none))` is `hsl(60 40% 40% / none)`.
          - [x] **And the extractor, whose loop splitter is wrong.**
            `expand_loops` splits a `for (const X of [ … ])` on commas
            with `str.split`, and `["", "in oklab, "]` has one INSIDE a
            string: the two rows it makes are `color-mix(in oklaboklab(…)`
            and a `color-mix(` with no method at all. It has to read the
            array with `Scan` like everything else here does. Unrolled,
            `-color-mix-function.html` states **1000** rows and not 511,
            and `-relative-color.html` **1148** and not 617.
          - [x] **And the three files are vendored** —
            `-color-mix-function`, `-none` and `-powerless`, which are
            **1741 of `bb color`'s rows**. `-relative-color` is NOT, and
            will not be until the syntax is: all but one of its 1148
            rows are relative colour syntax, so it would contribute
            nothing, which was D430's rule at the time. `bb color` —
            **8884 of 8884** now that it is, of which **933 are scored
            with the corpus's own epsilon** and the widest of those uses
            89% of what its own row allows.
          - [x] **Seventeen rows are excluded by name**, and they are one
            question: what is the HUE of a colour whose colourfulness is
            a part in a hundred thousand of nothing? Every one is
            written to sit just OUTSIDE its space's powerless epsilon,
            so the corpus is asking for a hue at the limit of what an
            arithmetic can resolve and then comparing it at a hundredth
            of a degree. A chroma of 0.0015 in Lab is 251 units of 2^24
            and the chain that computes it rounds about twenty; twenty
            of 251 is a degree and a quarter. **THE SIGNAL IS SMALL, NOT
            THE ERROR** — the same arithmetic is within 4.6e-6 of a
            component everywhere else — and `exclusions.txt` says so
            with the measurement. An eighteenth row is excluded for the
            corpus's own comparison: `oklch(… 359.99999992)` and
            `oklch(… 0)` are the same angle and
            `assert_array_approx_equals` subtracts them.
        - [x] Relative colour syntax: `from` binds the origin colour's
          components as keywords inside the function, which is a parser
          change rather than an arithmetic one. `relative-function` in
          `nome.cssvalues`, `-relative-color.html` vendored, `bb color`
          — **8884 of 8884**. D466.
          - **THE ANSWER SHAPE IS `color-mix()`'s AND IS ALREADY BUILT.**
            `rgb(from color(xyz-d50 none 0.5 none) r g b)` is
            `color(srgb none 0.98136351 none)` and
            `hsl(from color(display-p3 0.50000333 0.49999445 0.49999517)
            h s l)` is `color(srgb 0.50000533 0.49999408 0.49999507)`: a
            relative colour in a LEGACY space computes to a non-legacy
            sRGB one at full precision — it does NOT round to bytes —
            and stays in its own space when a component of the result is
            missing. That is `mix-answer`'s rule, to the letter.
          - **AND SO IS THE CONVERSION.** The origin is converted to the
            function's own space with the analogous carry-forward and
            the powerless rule: `hwb(from hsl(180 50% none) h w b)` is
            `hwb(none 0% 100%)`, because the missing lightness converts
            as nothing, which is black, whose whiteness and blackness
            leave the hue no room. That is `mx-carry` and `mx-into` and
            nothing else.
          - [x] **What is new is the BINDING**, and the place it went is
            `mctx`: the arena that already carries the context a
            value is resolved in — a font size, a viewport, a percentage
            basis — and is already threaded through every channel reader
            and through `eval-math`. Four values and four missing flags
            on the end of it, saved and restored around the nested
            parse, and `chan-slot` answers a keyword the way it answers
            a number. THE ALTERNATIVE is a new parameter on five colour
            functions and on `parse-color-range`, which is public and
            has callers.
            - **AND `chan-is-none` IS WHERE IT PAYS.** A keyword bound to
              a MISSING component answers that one question the way the
              literal `none` does, so `chan-slot`, `hue-slot` and
              `hue-or-zero` all handle a missing origin component
              without knowing that relative colours exist.
          - [x] **And `-relative-color.html` is vendored**, all 1148 rows
            of it. `bb color` — **9020 of 9020**.
          - [x] **It found a missing named colour.** `rebeccapurple` is a
            COLOR 4 ADDITION, so the Color 3 keyword corpus every other
            name comes from cannot state it, and WPT's own
            `color-computed-named-color.html` does not test it either.
            What states it is this file, sideways: `rgb(from
            rebeccapurple r g b)` is `color(srgb 0.4 0.2 0.6)`, and 0.4,
            0.2 and 0.6 of 255 are 102, 51 and 153. 422 names now.
          - [x] **And it found Rec.2020's transfer function**, which
            css-color-4 §14 has replaced and this engine had not. D466.
          - [x] **Forty-six rows are excluded and the corpus says why.**
            Each one follows `// FIXME: Clarify with spec editors if
            'none' should pass through to the constants.` — and the same
            question asked of `rgb()` twenty lines earlier gets the
            OTHER answer, with no FIXME. D375 as plainly as it ever
            comes up.
          - [x] **The keywords inside `calc()`** — 155 rows, and the
            design held: **`run-math` DOES NOT HAVE `mctx`**, so the
            keyword travels as a KIND and not as a value. The yard
            pushes a `pg-dim` whose kind is `lk-rel` and whose value is
            the LETTER; `eval-math` resolves letter-and-space to a slot,
            which is what `dim-resolvable` already does for a length the
            context cannot resolve. `bb color` — **9020 of 9020**. D467.
            - **AND IT FOUND AN OVERFLOW IN THE MATH LAYER.** `mul-one`
              splits both operands at a thousand and its own paragraph
              states the domain — a product below two thousand million
              million — and did not enforce it: `ah·bh` IS the answer's
              whole part, so a product past that WRAPPED.
              `lch(from blue calc((49.44 - l) * infinity) 0 0)` is what
              got there, and it came back NOTHING where the corpus asks
              for a hundred. It saturates now. SPEC §7.1 rule 2.
            - **AND A PERCENTAGE PAST 2147 PER CENT IS REFUSED**, which
              is the same rule from the other side. The math layer
              carries a percentage as a FRACTION and the value layer at
              ONE PER CENT, so the crossing multiplies by a hundred —
              and `calc(x * 100%)` where `x` is a hundred asks for ten
              thousand per cent. Three rows are excluded by name.
      - [x] `contrast-color()` — the function, in `nome.cssvalues`;
        **NOT** the corpus. `bb color` — **9024 of 9024**. D468.
        - **css-color-5 §8 SPECIFIES TWO SENTENCES**: the answer is white
          or black, whichever contrasts more with the argument as a
          background, and WHITE when they contrast equally. Everything
          else is UA-defined in as many words.
        - **SO THE ALGORITHM IS CHOSEN AND NAMED**: WCAG 2.1 §1.4.3's
          contrast ratio, which §8 advises against in the same breath as
          requiring that the answer still MEET it. It is the only
          algorithm anyone has written down that the specification also
          names as the floor.
        - **AND THE COMPARISON IS EXACT.** White wins when
          `(20L + one)² ≤ 21·one²` — integers, no square root, and the
          tie falls to white because the inequality is not strict. The
          luminance is the **Y of CIE XYZ**, which needs no arithmetic of
          its own: WCAG's 0.2126, 0.7152 and 0.0722 ARE the middle row of
          sRGB-to-XYZ.
        - **WHAT IS SCORED IS WHAT IS CONSTRAINED**, over the corpus's own
          seventeen inputs: black or white, the tie, and the WCAG floor —
          **at worst 5.32 to one**, where AA large text is 3. Two of the
          seventeen are named rather than dropped: `currentcolor` is the
          cascade's question and `buttonface` is a system colour this
          build does not have.
        - **THE FILE IS NOT VENDORED**, and the reason is the one this
          item has always given: *"As the algorithm for
        determining contrast is not defined, all computed values can
        validly be either `rgb(0, 0, 0)` or `rgb(255, 255, 255)`."* Every
          one of its seventeen expectations is that two-element list, so
          a coin flip scores 17 of 17, and a corpus that cannot be failed
          is not a gate. It also asks about `background-color` rather
          than `color`, which is why `rows_of` would not see it anyway.
          D375 again, stated this time by WPT itself — and D430's rule
          that a file yielding nothing does not belong in `wpt/`.
      - [x] **The conversions themselves** — needed for `color-mix()`,
        relative colour syntax and painting, and **not** for the 128 or
        the 468. `kin/convert.kin`, `bb convert` — **92 of 92**.
        - [x] **The matrix application, Lab and OKLab.** `cv-mat` dots
          one row of a `nome.cxtable` matrix with three components —
          coefficients at 2^28 and components at 2^24, which is the right
          way round, so the matrix contributes nothing the components do
          not already have. `cv-xyz-to-lab` and `cv-xyz-to-oklab` with
          their inverses, within **0.0000445 of an L** of css-color-4's
          own algorithm — half the last place Chrome prints — and
          returning XYZ within **5.3e-7**. **D50 WHITE IS
          Lab 100 0 0 EXACTLY** and D65 white is OKLab 1 0 0.00000006 —
          the six-parts-in-a-hundred-million being Ottosson's printed
          constants and not this arithmetic (D445). Lab is relative to
          **D50** and OKLab to **D65**, which is the pair of facts about
          these spaces that is easiest to get wrong and invisible
          afterwards; white is the law that catches it.
          - **A GRID OF XYZ IS NOT A GRID OF COLOURS**, which the first
            draft of the gate assumed: `X = 1.15, Y = 0` has a Lab `a`
            of 461, past `cv-lab-max` and past what a value at 2^24 can
            be in an i32 at all. 6165 of 29700 grid points are like
            that; they are checked for SATURATION and the other 23535
            for accuracy. D453.
          - **BLACK NEEDED ITS OWN FUNCTION.** `f(0)` is 16/116, which
            at 2^24 rounds to 2314097 where the exact value is
            2314097.2, so `116·f - 16` came out at MINUS 204 UNITS.
            Below epsilon the algebra collapses — 116/3132 is exactly
            1/27 — so `cv-lab-light` computes `116·f(t) - 16` in one
            step as `kappa·t`, and the sixteen that had to be added and
            taken away again is simply absent. D454.
          - [x] **The cube root takes its LMS four bits finer**, and
            the measurement that led there was half the harness's own.
            OKLab's `a` read 1.1e-5 for a dark colour where everything
            else was a part in a million. A cube root's slope at an LMS
            of a ten-thousandth is **155**, and OKLab's second row
            multiplies by 2.4, so any rounding before the root is worth
            370 times itself after it. TWO ROUNDINGS WERE HAPPENING
            THERE AND ONLY ONE WAS nome's: LMS was rounded to 2^24
            before the root (fixed — `cv-mat-fine` answers at the
            matrix's own 2^28 and `cv-cbrt-fine` takes it, which is a
            different `rhs` for the same bisection rather than a second
            bisection), and **the harness was asking the reference about
            a different colour** — `int32(X·one)` quantises the input,
            and a unit there is 1.8e-5 in `a`. Asking the reference
            about the colour nome was actually given is the honest
            comparison, since a component arrives at 2^24 already.
            Together: **0.001 → 0.0000445**, which is half the last
            place Chrome prints. D455.
        - [x] **LCH and OKLCH**, which are Lab and OKLab in polar form.
          - [x] **`cv-atan2` and `cv-hypot`** — `bb convert` — **50 of
            50**, the angle within **0.0000127 of a degree** over 5760
            directions at eight magnitudes, the magnitude within half a
            unit. `nome.trig` has both AT 64THS OF A DEGREE, which is
            D446 a third time: a hue prints as `326.643`, whose last
            place is a thousandth of a degree, and a sixty-fourth is
            fifteen times coarser. **A HUE IS A FRACTION OF A TURN HERE
            AND NOT A COUNT OF DEGREES**, because 360 degrees at 2^24 is
            6.04e9 and an i32 stops at 2.15e9 — a turn resolves to
            2.1e-5 of a degree, forty-six times finer than anyone
            prints. BY A SERIES AND NOT BY A TABLE, which is
            `nome.pow`'s argument again: an arctangent table would have
            to agree with `nome.trigtable`'s sines at every quarter
            turn, and two tables that must agree are one table and a
            bug. Gregory's series reduced twice — to the first octant by
            swapping the components and then by 45 degrees — so its
            argument never passes 0.4143. AND IT IS NOT `nome.trig`'s
            CONVENTION: that one has zero pointing up and turning
            clockwise, which is CSS's *other* one, so a hue read with a
            gradient's convention is off by ninety degrees and mirrored.
            See D456.
          - [x] **`cv-sin` and `cv-cos`** — within **0.000000032 of
            one**, with `sin² + cos²` one to 8.1e-8 and every quarter
            turn exact. The same argument as the arctangent, from the
            other side: `nome.trigtable` is sampled every quarter degree
            and interpolated, which is 2e-6 of a sine and would do — but
            `tg-sin` takes its angle in 64ths of a degree, so THE INPUT
            cannot express the hue. A series again, reduced to a quarter
            turn by the two symmetries every sine has, carried at 2^30.
            The argument is taken modulo a turn, because an
            interpolation between two hues produces one that has
            wrapped.
          - [x] **`cv-to-polar` and `cv-from-polar`** — ONE PAIR FOR
            BOTH SPACES, because the polar step knows nothing about
            which space it is in. A colour returns through polar within
            **1.9e-5 of a component**, which is the hue's own
            quantisation at a chroma of 120 and not the arithmetic.
            `bb convert` — **57 of 57**.
            - **`cv-hypot`'s domain is the tightest in the file and the
              only one set arithmetically rather than by a colour**: at
              127 of one each square is 4.5399e18 and the sum is
              9.0798e18 where an i64 stops at 9.2234e18 — a margin of
              one and a half per cent. The first draft clamped at 64 and
              the round-trip law found it, at 56 units.
            - The **achromatic rule** is recorded and not baked in:
              css-color-4 makes the hue powerless when the chroma is
              nothing, and `none` is not a number a kin function can
              return. The angle of the origin is nothing here and a
              caller that cares asks the chroma.
        - [x] **The space graph** — `cv-to-xyz`, `cv-from-xyz` and
          `cv-convert`, `bb convert` — **63 of 63**. Thirteen spaces
          through a hub: a hundred and fifty-six pairs become
          twenty-six edges, and every edge is a function above. **THE
          HUB IS XYZ RELATIVE TO D65** and not D50, which is the cheaper
          choice — five of the six RGB spaces are D65 natives and so is
          OKLab, so a D50 hub would put a Bradford adaptation on the
          common path. Every one of the twelve spaces returns an sRGB
          colour within **4.6e-6**, white is white in every RGB space
          within 6e-8, Lab L 1 and OKLab L 1 exactly. A space to itself
          returns the component EXACTLY, which is css-color-4's rule and
          not an optimisation.
          - **AND IT FOUND THE SCALE WAS WRONG FOR Lab.** A saturated
            blue is `lab(29.57 68.29 -112.03)`, whose chroma is **131**
            — and 131 at 2^24 is 2.2e9 where an i32 stops at 2.147e9.
            The round-trip law caught it at 0.074 of a component. **THE
            Lab FAMILY IS NOW CARRIED IN UNITS OF WHITE**, the way
            css-color-4 already carries OKLab and did not carry Lab, so
            both spaces are one scale, one domain and one tolerance —
            and the arithmetic is *more* accurate, because the
            multipliers shrink with it: `a` is five times a difference
            of two `f`s rather than five hundred times one. **0.0000445
            → 0.0000004**, and the 6165 grid points that were past the
            domain (D453) are all inside it. D457.
          - **`cv-hypot`'s answer saturates too, not only its
            arguments**: `hypot(127, 127)` is 179.6 of one, which is
            3.01e9 and past an i32, so the first draft returned a
            negative chroma for a colour that has none.
          - [x] **The `color()` keywords checked against it** —
            `nome.cssvalues` has its own tags for the same spaces,
            written for a parser and ordered for one, so they are
            mapped BY NAME and not by number: a shared index between two
            modules with different reasons for their order is a
            coincidence waiting to break. `bb convert` — **92 of 92**.
            - **AND IT FOUND A MISSING SPACE.** `display-p3-linear` is
              predefined — WPT tests it seventeen times, Chrome answers
              for it, and `rec2020-linear` is not one, so it is not a
              pattern either — and `nome.convert` had twelve spaces
              rather than thirteen. The law was written to catch drift
              and caught an absence on its first run. D461.
          - [x] **And `hsl` and `hwb` are spaces too, which css-color-5
            is what says so** — either may be the INTERPOLATION space of
            a `color-mix()`, so every other space has to be able to
            become one and to come back. `cv-hsl-to-srgb`,
            `cv-srgb-to-hsl`, `cv-hwb-to-srgb`, `cv-srgb-to-hwb` and two
            tags; fifteen spaces now, joining the graph AT sRGB and not
            at the hub, because neither has primaries or a white point
            of its own. `bb convert` — **92 of 92**. D463.
            - **css-color-4 §7 AND §8 TAKEN LITERALLY, INCLUDING THE
              PARTS THAT ONLY MATTER OUT OF GAMUT.** A saturation comes
              out NEGATIVE for a colour outside sRGB and the
              specification turns it around by adding half a turn to the
              hue; a whiteness and a blackness that leave no room give
              the grey `w/(w + b)` rather than a division by nothing.
              Neither is hypothetical — `color-mix(in hsl, lab(50 -20 0),
              …)` reaches the first — so the grid goes out of gamut on
              purpose and 199 of its 540 triples are outside.
            - **THE SATURATION'S ERROR IS SCORED WITH ITS CONDITIONING
              PUT BACK.** `s = (max − l)/min(l, 1 − l)`, so the error is
              `(1 + s)·half a unit / min(l, 1 − l)` and neither factor is
              this arithmetic's doing: a lightness a thousandth from an
              end divides by a thousandth, and a colour far outside sRGB
              has an `s` of three. Divided by both it is **a unit of
              2^24**, which is the two roundings the function actually
              does. An absolute bound there would have been a bound on
              the lightness.
            - **AND A SIXTH OF A TURN IS NOT A NUMBER**, which is the one
              place this module's convention is worse than CSS's: the six
              pure hues are the six corners of the sRGB cube exactly at
              nothing and half a turn, and within **2 units** at the
              other four, because 2^24 divides by six with 2796202.67
              left over. `60deg` is exact at the value layer's million.
            - **THE READING IS CHECKED AGAINST THE PARSER AND AGAINST AN
              EXACT RATIONAL.** `nome.cssvalues` has written `hsl()` and
              `hwb()` out of `m1` and `m2` since Color 3 — the other
              formulation of the same rule — so the two are independent
              transcriptions, and a `big.Rat` third party says which is
              right where they differ. Over 2592 colours every byte of
              both is within one of the exact answer and **all 64
              disagreements are ties at a half byte**: `hwb(350deg 40%
              40%)` is 13/30 of blue, which is 110.5 of 255 exactly, and
              no scale settles that.
        - [x] **The gate against Chrome**, bounding rather than
          settling — `test/color4/chromeconv.json`, 324 rows written by
          `chromeconv.py`, `bb convert` — **66 of 66**. The question is
          `color-mix(in <space>, C 100%, C 0%)`, which is the only way
          CSS has of asking for a conversion. **TEN OF THE TWELVE SPACES
          AGREE TO 2.7e-4 OF WHITE AND TWO AGREE TO 8.7e-3**, and the
          two are `a98-rgb` and `prophoto-rgb` — the spaces whose
          transfer function is steep near nothing, where a linear error
          of 3e-5 becomes an encoded error of 0.0087 (D451 from the
          other side).
          - **AND WHERE THEY DIVERGE THE EVIDENCE POINTS AT THE
            BROWSER**, which is what makes those two numbers a bound
            rather than an excuse. White in Lab has `a = 0` exactly here
            and 0.0001881 there. sRGB blue has exactly no green in
            `a98-rgb` here — the two spaces share a blue primary, so
            their blue columns are parallel — and -0.0086929 there. And
            sRGB white is the D65 white point exactly here where
            Chrome's Y for it is 0.999965. None of those is a rounding.
            D458.
          - **Nine rows have a `none` hue**, which is css-color-4's
            powerless rule and the corpus's own statement of something
            the arithmetic cannot make: nought is a number and `none` is
            not. The gate checks the CHROMA there instead, which is the
            same statement with a number in it.
        - [x] **Sixteen mutations on the conversion layer, sixteen
          caught** — but three only after the gate was given something
          to catch them with, and all three were in **Lab's STRAIGHT
          FOOT**, which the XYZ grid never reaches: epsilon is 0.008856
          and the grid steps by 0.043, so the only point below it is
          black, where everything is nothing anyway. The foot is swept
          on its own now and its join is walked a unit at a time, which
          is D452's device for exactly this. AND THE BOUND THERE IS
          TIGHTER THAN ANYWHERE ELSE IN THE FILE ON PURPOSE: epsilon and
          kappa are chosen by the CIE so the two pieces meet in VALUE
          AND IN SLOPE — at epsilon both are 7.787037 — so a threshold
          widened by one part in 24389 diverges by only 4.9e-7 across
          the whole band it wrongly covers, and a millionth would let it
          through. `bb convert` — **67 of 67**. D459.
    - [x] Color 4's wider `hsl()`, and `rgb()`'s with it.
      - [x] **Bare numbers for saturation and lightness in the space
        syntax.** `bb color` — **5223 of 5223**, six rows that had been
        deferred now scored. THIS LINE USED TO SAY `nothing in the corpus
        reaches either yet` AND THAT WAS FALSE: `extract.py` was counting
        six rows it deferred and recording only the COUNT, so there was no
        way to see them without editing the extractor. It records the rows
        now. THE WIDENING IS CONDITIONAL ON THE SEPARATOR, which is the
        part that is easy to get wrong: Color 4 gives the legacy
        `hsl(H, S%, L%)` Color 3's grammar, where `hsl(0, 0, 0)` is
        INVALID, and the modern `hsl(H S L)` takes `<percentage> |
        <number> | none`. The same corpus proves both halves. See D424.
      - [x] **Mixed numbers and percentages in `rgb()`'s** space syntax,
        which is the other half. This line said nothing in the corpus
        reached it. One row does — `rgba(0% 0 0% / calc(0.75 + (sign(1em
        - 10px) * 0.1)))` is `rgba(0, 0, 0, 0.85)`, and it is the row
        `rgb-function`'s own comment credits with finding the bug. One row
        is thin, so it was mutated rather than trusted: applying the
        kind-agreement rule to BOTH syntaxes instead of the comma one
        costs **18 of 5268**, because every `none` row is mixed-kind too.
        The rule is held from both sides. See D429.

### Expansion (stage 0)
- [~] **P2.12 — Expander registration** with optional version token.
  `kin/registry.kin`: one row per registered tag name, holding the name and
  the optional token, both as runs in the same `text` arena the DOM interns
  names into.
  - [x] **The expander itself is not in the core.** It is host code — a
    closure, a service, or a pre-processor that ran before nome was
    involved — and the core names it BY A KEY and reaches it through the
    port rather than holding it, which is a choice and not a limit (D185).
    Two facts cross the
    line and they are all the core can use: the NAME, because `:defined` is
    a question about names, and the TOKEN, because an expansion recorded
    under a different one is stale.
  - [x] **No token is itself a token value**, carried as a length of -1 and
    never as an empty run. SPEC §2.0.1 makes that one sentence and this is
    what it costs: adding a token to an expander that had none has to
    invalidate what it expanded before, and an empty token is a token
    somebody chose. `token-matches` has two absences matching each other
    and nothing else, and there is no third state.
  - [x] **Registering a name twice replaces its token.** An embedder that
    re-registers `x-card` has said what the current expander is; two rows
    would let `:defined` and the staleness test disagree about which.
  - [x] **`:defined`**, which is the observable half of registration and the
    only pseudo-class whose answer comes from outside the document. The
    registry is threaded through the matcher beside `slotof`, which is the
    same kind of thing — a document-wide side table the selector engine
    reads and does not own.

    **Everything is defined except an unregistered custom element**, and
    that is the rule rather than a shortcut around one: `<foo>` is an
    `HTMLUnknownElement`, which is a defined element and always was. So
    there is no table of known element names to keep — only HTML's
    `valid custom element name` production, written out in full including
    the `PCENChar` ranges, and the eight names the spec reserves, which
    live in `nome.tags` for D172's reason. `<font-face>` has a dash and is
    an SVG element; `<x-✓>` has a dash and a character the production does
    not allow; both are defined. See D179.

    Gate: `bb selectors`, 16 rows in `test/selectors/defined.json`,
    transcribed rather than vendored because WPT defines its elements with
    `customElements.define()` and nome runs no script. Verified to FAIL
    against the un-fixed code. Four languages agree through the identity
    gate, which registers two names, replaces a token and asks both sides
    of the staleness rule.
  - [ ] **The registration API an embedder calls**, `config.expander(name,
    expander, token?)`. There is no host config layer yet — `host/` is
    ports and the resource registry — so it waits on P2.23.
  - [ ] **The registry comment**, `<!--nome:registry …-->`: emitted, read
    back, unioned with what the reading engine has registered, and two of
    them in one document an error naming both. That is P2.15's, which owns
    both annotations.
- [~] **P2.13 — The expansion context**: `attr`, `children`, `ancestors`,
  `closest`, `query`, `live`.
  - [x] **The six questions about a tree that is already there**,
    `kin/expand.kin`, plus `root-of` — `getRootNode()`, which the other four
    turn out to need. They are in kin and not in each host because the
    answers have to be the same in four languages and because two of them
    have an ORDER that SPEC §7 depends on; a host walking the tree itself
    would be a fifth implementation of document order, and the first to
    disagree would do it silently.

    **`ancestors` crosses a shadow boundary and `root-of` stops at one**,
    and that is not a contradiction: a shadow root's parent is its host, so
    an element inside expanded output is still inside the element that
    produced it — but the tree it is rooted in is the shadow root its
    expander wrote. `live` walks past a shadow root for the same reason
    `ancestors` does. See D180.

    Gate: `bb selectors`, 25 rows in `test/selectors/expand.json`, and both
    directions verified to fail — a `root-of` that does not stop at a
    shadow root, and an `ancestors` built furthest-first. In the identity
    gate, which asks all three walks of EVERY element in the arena rather
    than of one the gate picked: an index into an arena is the kind of
    constant that goes stale quietly.
  - [ ] `state`, `expand`, `resource` and `acquire`, which may have to WAIT
    and are continuation-passing for it — P2.14 and P2.16.
  - [ ] `attr` reaching an expander: `attr-named` answers the attribute
    record and the host reads the value off it, which is the shape, but
    nothing calls it until there is an expander to call it from.
  - [x] **SPEC §2.0.2 amended: an element is never expanded before its
    ancestors are.** Pre-order gave that for the base walk and
    `ctx.expand(X)` did not — it forced `X` where it sat. Forcing now
    expands every unexpanded custom element above `X`, outermost first, so
    an expansion never lands inside a parent that has not run and no
    expander is handed children a later expansion is about to replace. It
    is also what makes the disconnection case exotic rather than common,
    since the only mutation an expander can make outside itself is to
    replace its own children. "Demand-driven, not a top-down sweep" is now
    "demand-driven WITHIN a top-down order". See D181.
  - [x] **SPEC §2.0's optional shadow root is load-bearing for that**, and
    §2.0.2 now says so where the order is stated: an element whose expander
    declined a shadow root is expanded and counts as expanded, or top-down
    would stall on every component that is a pure content normaliser.
- [x] **P2.14 — Continuations** (SPEC §2.0.3), **and there are none in the
  core.** Taken after P2.15 and P2.16, and what building those found is that
  the item's premise was wrong: §2.0.3's continuation-passing was designed
  for a loop kin runs, and kin does not run it (D190). An expander's answer
  is HTML, the parser reads a `Blob`, `nome.lang` cannot build one from an
  arena — so the answer is passed IN and the loop belongs to the host. A
  host that cannot block awaits between naming an element and applying its
  answer, and kin is not on the stack while it does.

  SPEC §2.0.3 is amended to say so: continuation-passing stays as the shape
  of the **binding an expander is written against**, which is where it was
  always useful, and the **core interface is the state machine**.
  - [x] **What did survive is the CONCURRENCY sentence**, and it needed
    code: "several things needed at once are requested as a set and resumed
    once, so a slow data source is not serialised behind a slow file". With
    one element at a time that is one await at a time, so `expand/xd-batch`
    names the set — **every element waiting that has no waiting ancestor.**

    That condition is what makes a set safe rather than convenient: an
    element whose ancestor is waiting is not in it, so no two members are
    related, and since an expander can only replace its own children,
    expanding one cannot disconnect another. Prepared in any order, applied
    in document order. And the set is not the host's to choose — SPEC now
    says the driver names it. See D191.
  - [ ] Resumption ORDER across a batch is applied order, which is document
    order; what is still open is the cycle path when several members are
    in flight at once, since the path is per element and there is one. A
    host that expands a batch one member at a time is unaffected, which is
    every host until there is a WASM binding. `state`, `expand`, `resource`,
  `acquire` are continuation-passing; blocking hosts invoke `k` inline.
- [~] **P2.15 — Annotations.** `<!--nome:registry-->` and `<!--nome:expanded-->`,
  the `--` escaping rule, state round-trip, staleness by token.
  `kin/annot.kin`; gate `bb annot`, 96 assertions, and in the identity gate as
  a ROUND TRIP rather than a spelling — a checksum of the written form alone
  would pass while the decode was broken in all four the same way.
  - [x] **The escaping rule, and it is a closed list.** A payload is written
    verbatim when it legally can be and base64 behind a `b64:` marker when it
    cannot, and what forces the encoding is: it contains `--`, or ends with
    `-`, or begins with `>` or `->`, or **begins with `b64:`** — that last
    because a payload saying so verbatim would be decoded by a reader, and a
    round trip that changes the payload is not one. See D184.
  - [x] **SPEC §2.0.1 amended: the STANDARD alphabet, not base64url.**
    base64url spends `-` and `_` to buy back `+` and `/`, because a URL and a
    filename are what it is made safe for. What this has to be safe in is a
    comment, where the forbidden sequence is `--` — so base64url is the one
    alphabet that can produce exactly the thing being escaped. The standard
    alphabet has no `-` in it, so the property is met by construction rather
    than by checking. See D183. `nome.base64` gained `encode` for it.
  - [x] **A version token adds one rule and it is about the container**: no
    ASCII whitespace, because the token sits in a space-separated list. Not a
    second rule about payloads.
  - [x] **Reading a document back**: the registry comments counted rather
    than taken first-wins — two is an error naming both (SPEC §2.0.1) and a
    first-wins rule would make a document with two of them mean whichever was
    written earlier, silently. And `nome:expanded` looked for as the FIRST
    child, because an expander's own output may contain comments that a
    looser search would mistake for nome's.
  - [ ] **Emitting them into a document**, which needs a serializer (P2.22).
    What is written now is the comment DATA — what goes between `<!--` and
    `-->` — which is the half that carries the rule.
  - [x] **The registry comment read back**, `annot/read-registry`, into a
    registry of its own — with the token decoded, the name lowercased, and
    the entries taken as a space-separated list whose `@` is the FIRST one,
    because a token is opaque and may hold one while it may not hold
    whitespace.
  - [x] **The decision**, `annot/decide`, and SPEC §2.0.1 is why it lives
    here rather than in the driver: "the three cases are decided by the
    annotation alone". Four answers — untouched, run, stale, skip — and
    SHADOW-ROOT PRESENCE HAS NOTHING TO DO WITH ANY OF THEM, which is what
    lets an expander decline a shadow root and what keeps the annotation
    honest when one does. It takes TWO registries, because the staleness
    rule compares them: what the embedder has registered now, and what the
    document's registry comment recorded. See D186.
  - [ ] **Acting on the answer**, which is the fixpoint (P2.16).
- [~] **P2.16 — The fixpoint**: document order, forced expansion, cycle detection
  naming the path, disconnection results, depth and budget limits.
  - [x] **The walk**, `expand/next-pending` and `expand/outermost-pending`.
    A repeated scan for the FIRST element still waiting, which is what SPEC
    §2.0.2's sentence says — "walk in document order, expand each unexpanded
    custom element, and repeat until none remains, since an expansion can
    introduce new ones". Pre-order IS the top-down rule: taking the first
    pending element in document order takes an ancestor before a descendant
    without anything else arranging it.

    **And the walk goes into shadow roots**, because an expansion introduces
    custom elements there and nowhere else — an expander's output *is* a
    shadow root. Where they sit in document order is a question SPEC does
    not ask directly: a shadow root is visited after its host and BEFORE the
    host's light children, because that is the order of the document nome
    would write. See D187.

    `outermost-pending` is the amended forcing rule in one function: the
    highest ancestor still waiting, or the element itself when none is.

    Gate: `bb annot`, 96 assertions, and the walk is in the identity gate as
    `expand/walk-probe` — the decision over every element of a document plus
    the walk over the whole of it, against a registry saying `v9` where the
    document's comment says `v3`, so all four answers are in one number.
    The shadow-root branch was defeated deliberately and seen red.
  - [x] **The driver, and there is no expander port after all.** The call
    that would have needed one goes the other way: an expander's answer is
    HTML, the parser reads a `Blob`, and `nome.lang` has no way to build one
    from an arena — so the host passes the three parts IN, to `xd-apply`,
    as blobs it owns.

    So the host owns the loop and kin owns the ORDER, which is the division
    SPEC §2.0.3 already describes as "a host that can block never sees a
    continuation": the host holds the stack, so an expander that waits waits
    in host code. What the host cannot be trusted with is the order, because
    SPEC §7 depends on it and four loops would be four chances to get it
    wrong — so it is a STATE MACHINE and not a pair of helpers. `xd-next`,
    run whatever it names, `xd-apply`. The host cannot expand out of turn,
    skip the cycle check or forget to count, because none of those is its to
    do. See D190.
  - [x] **Cycle detection naming the path.** The expansion path IS the
    stack, so `xd-force` answers `xd-cycle` when the element it would run is
    already on it, and leaves the path in place for the host to read with
    `xd-depth` and `xd-at`. kin detects and the host words it, which is
    where the wording lives for `limit-breach` too. A cycle is REFUSED and
    not broken: breaking one arbitrarily, or letting the element answer
    "absent", would make the output depend on which element the traversal
    reached first.
  - [x] **Depth and budget limits**, counted at the two places those things
    grow (D150) — `xd-push` and `xd-apply`. Both are in `bb limits` now,
    with all four targets saying the same sentence, and both quiet at their
    defaults.
  - [x] **Applying the answer**, `expand/apply-answer`. The three parts are
    independent and each optional, and ABSENT IS NOT EMPTY for the shadow:
    empty markup attaches an empty shadow root and the element renders
    nothing, because there is no `<slot>` to project into, while absent
    attaches none and the element renders its light children unchanged. A
    flag per part is how that difference survives a port.

    The markup is parsed as a fragment **in the element's own context**, so
    a `<td>` an expander writes inside an `<x-row>` parses the way the same
    markup would have by hand — and **with declarative shadow roots
    allowed**, which SPEC §2.0.1 requires in a subsection of its own: the
    flag is a property of a PARSE, so without it every shadow root an
    expander wrote would come back an inert `<template>`.

    Children first, then the shadow root, then the annotation, and the order
    is not free: the annotation has to end up the FIRST child, so it is
    written after the children it precedes. An author's shadow root and an
    older annotation are both replaced. See D188.
  - [x] **`build` and `build-fragment` empty their scratch**, which is a
    contract change and a bug fix. See D189 — the row that found it is the
    only fixture with TWO parts in one answer.
  - [ ] **Disconnection results.** `ctx.expand` answers an outcome, a state
    and a `live` flag (SPEC §2.0.2); `expand/live` answers the third and the
    first two want the host's answer shape, which is P2.23's.
  - [ ] **The embedder-facing registration API**, `config.expander(name,
    expander, token?)` — the host half, which is P2.23's host layer.

### Cascade and resolve
- [~] **P2.17 — Cascade**: origin, importance, specificity, order, inheritance,
  computed values. `kin/cascade.kin`, `kin/layers.kin`, `kin/computed.kin`,
  `kin/shorthand.kin`, `bb cascade` — 70 of 70, `bb computed` — 172 of 172,
  `bb absolute` — 107 of 107.
  - [x] **A candidate arena, and one forward pass rather than a sort.** Every
    applying declaration is appended as a five-cell row
    `(prop, sheet, decl, rank, spec)` and `cc-winner` walks it once. A sort
    would need a comparator over rows kin cannot swap without a scratch cell
    per row, and the winner is all anything wants — nothing in nome asks for
    second place. See D192.
  - [x] **The first four steps of §6.1 pack into one integer**, `cc-rank`:
    origin-and-importance, then the encapsulation context, then the inline
    `style` bit. Specificity stays a separate cell because it is 30 bits of
    its own. **Importance reverses the origin order and the context order
    both**, which is one flip written once. See D193.
  - [x] **Specificity is the MATCHING selector list member's**, not the
    rule's highest. See D194.
  - [x] **Order of appearance is the row index**, which holds because the
    caller adds sheets in the document's order and a sheet's declarations are
    already in written order. A tie on everything else therefore goes to the
    later row, and that is the only place the tie rule lives. See D196.
  - [x] **An invalid declaration is not a candidate**, because validity is
    decided by a pass over the parsed sheet before anything is cascaded
    (D175). The harness prunes with `values/check-sheet` before collecting,
    and the corpus has the case that says so. See D195.
  - [x] **Document order is the rule TREE, not the arena** — a bug, found by
    asking the corpus a question it had not been asked. `sheet/build` works
    through a worklist, so an at-rule's body becomes a later job and its
    rules are numbered after rules that come later in the source;
    `@media all { p { color: red } } p { color: blue }` answered `red`.
    `cc-collect` now descends `rf-first-kid` / `rf-next` and climbs
    `rf-parent`, which needs no stack because the tree has parent pointers.
    See D198.
  - [x] **SPEC §2 amended: the cascade list names all six steps.** It read
    "origin and importance ordering, specificity, document order", which
    omitted the encapsulation context, element-attached styles and cascade
    layers — three of §6.1's six steps, all three now implemented. The list
    reads as exhaustive, so it was understating what nome does rather than
    describing something else. The amendment also says, once, that
    transitions and animations are ABSENT rather than unimplemented: they are
    origins in §6.1 and §4 has no script, so no code path could produce such
    a declaration.
  - [x] **`@layer`**, step 5. `kin/layers.kin`: a registry of layer names,
    per ORIGIN rather than per sheet, because two author sheets that both say
    `@layer a` mean the same layer. §6.4.2's order is a POST-ORDER walk of
    the name tree, which `ly-order` hands out as one slot per layer; the
    unlayered slot is the top one, and `layer-term` reverses it with
    importance the way `ctx-term` reverses the context — in the opposite
    direction, for the same reason. See D199, D200, D201.
    - [x] The statement form `@layer a, b;`, which is what lets a sheet fix
      its layer order up front.
    - [x] Dotted names and nested blocks as the same tree — `@layer a.c` and
      `@layer a { @layer c }` are one layer.
    - [x] Anonymous layers, `@layer { }`, which are never merged with
      anything: a name length of -1 rather than an empty run. Finding the
      bug behind this is what the `!important` in that fixture is for.
    - [x] A layer name is a `<custom-ident>` and so case SENSITIVE, unlike
      the at-keyword above it.
    - [ ] **`@import … layer(name)`**, which declares a layer from the
      importing sheet. Nothing follows an `@import` yet, so there is no
      imported sheet to put in one — P2.20's.
    - [x] **`revert-layer`**, which is a value rather than an ordering and
      so is answered with `revert`, below. What the cascade owes it is
      `cc-winner-at` — the winner among the candidates of one RANK, which
      is one layer's own winner the way `cc-winner-in` is one origin's —
      and `cc-rank-layer`/`cc-rank-above`, which unpack a rank WHERE IT IS
      PACKED so the multiplier cannot drift between the two.
  - [x] **The inline `style` attribute as a candidate source.**
    `sheet/build-style` parses an attribute value as a DECLARATION LIST into
    one selectorless rule, and `cc-inline` collects it with the style bit set
    and no specificity — element-attached styles are a tier, and specificity
    never gets asked. See D197. Six rows pin the tier from above and below,
    and `a brace in a style attribute is a bad declaration` is what says the
    attribute is a declaration list rather than a stylesheet.
  - [x] **`sheet/build` empties its three scratch arenas**, extending D189's
    contract from the tree builder to the sheet builder, because
    `build-style` is the first caller that will be invoked once per element
    and a host reusing one set of arenas would otherwise re-run the previous
    sheet's jobs against the new sheet's tokens.
  - [~] **Inheritance and the SPECIFIED value.** `kin/computed.kin`,
    `bb computed`, `test/computed/` — 172 of 172. The cascade names a winning
    declaration; §7 turns that into a specified value, and it is one walk
    with a two-part state — which element, and which origin to look below.
    See D202, D203, D204.
    - [x] **An inherited property with no declaration is the same case as
      `inherit`**, and shares its branch: §7.1 says the specified value of an
      inherited property with no cascaded value IS the parent's computed
      value, so writing them separately would have been two chances to
      disagree.
    - [x] `inherit`, `initial`, `unset` — and `unset` reading the property
      table's inherited flag rather than having its own list.
    - [x] **`revert`**, which moves DOWN AN ORIGIN rather than up the tree.
      It is why the style arena holds two kinds of row (the cascade's winner,
      and each origin's own winner) and why the candidate arena now carries
      its origin as a field — see D204.
    - [x] **The ceiling is exclusive, and it is CHECKED rather than
      assumed.** Mutating it to inclusive did not turn the gate red, it made
      it HANG, because `revert` found its own declaration again forever. A
      gate that hangs says less than one that fails.
    - [x] **`revert-layer`**, AND IT IS `revert` WITH ONE DIMENSION
      SWAPPED. CSS Cascading 5 says it "rolls back the cascade similar to
      `revert`, except it works by cascade layer rather than by cascade
      origin", and that sentence is the implementation: the walk gained a
      SECOND CEILING, on the layer rather than on the origin, and the two
      moves are the same move. `cv-unresolved` is gone — nothing answers
      it any more. `bb computed` — **172 of 172**, nine new rows.
      - **A LAYER IS NOT A NUMBER THE CASCADE KEEPS.** It is the bottom
        thousand of the RANK, so "the winner of one layer" is the winner
        of one rank, and the style arena keeps a third kind of row — one
        per distinct rank — exactly as it already keeps one per origin.
      - **AND THE KEYWORD NEEDED NO SPECIAL CASE FOR EITHER OF THE TWO
        THINGS THAT LOOK LIKE ONE.** Unlayered styles are the TOP layer
        slot and `cc-rank` REVERSES the slot for an important
        declaration — both already there for the cascade's own ordering —
        so "the previous layer" is `<` on the rank's bottom slice, and an
        unlayered `revert-layer` rolls back to the last layer while an
        important one rolls back to the LATER-written layer, with nothing
        in the walk knowing that unlayered styles or `!important` exist.
      - **VERIFIED BY TWO MUTATIONS**: answering it as `revert` — the
        plausible shortcut, and what the code did before — turns six of
        the nine red and leaves the three that genuinely are a `revert`;
        answering it as `unset` turns eight red.
    - [~] **The COMPUTED value.** `bb absolute`, `test/absolute/` — 107 of
      107, and **the first gate that goes end to end**: a document and
      stylesheets in, a number of pixels out. See D208, D209.
      - [x] **`cssvalues/ctx-fill`**, which derives the three font-relative
        units CSS Values 4 gives a stated fallback for — `ex` and `ch` are
        half an em, `ic` is one em — and takes `cap` and `lh` as parameters,
        because the spec's fallback for `cap` is the font's ASCENT and `lh`
        is a cascade answer. A caller with neither passes zero and gets a
        visibly wrong answer rather than an invisibly guessed one.
      - [x] **`cssvalues/abs-length`**, one declaration's value against a
        context. It takes a TOKEN RANGE rather than a declaration index,
        because the cascade's winner names a sheet and kin cannot hold a
        collection of sheets — the same split D190 made for the expansion
        loop.
      - [x] **A declaration is computed WHERE IT WAS WRITTEN**, not where it
        is asked about — a design error the corpus caught. See D209.
      - [x] The font-size chain, top-down, for lengths and percentages.
      - [x] **`font-size` KEYWORDS**: `medium`, `larger`, `smaller`,
        `xx-small` through `xxx-large`. `cssvalues/abs-font-size`, asked
        before `abs-length` and answering -1 for everything that is not one
        of the ten — so the fall-through IS the other case. `bb absolute`
        — **107 of 107**, fourteen new rows.
        - **THE DECISION THIS LINE ASKED FOR WAS: TYPE IT.** mdn/data and
          webref both publish the GRAMMAR — that `<absolute-size>` is one
          of eight words — and neither publishes what the eight words
          MEAN. There is no file to generate from. Eight rationals out of
          CSS Fonts 4 §3.1 (3/5, 3/4, 8/9, 1, 6/5, 3/2, 2, 3 of the user's
          medium), with a corpus row apiece, is a table nobody has to
          maintain.
        - **AND THE SPEC'S FACTORS ARE NOT WHAT A BROWSER ANSWERS**: every
          engine carries its own integer table instead — 13px for `small`
          at a medium of 16, where 8/9 is 14.22 — and §3.1 says in as many
          words that a user agent MAY compute differently to accommodate a
          minimum font size. The browsers are choosing and the spec is
          stating, which is D375's rule.
        - **EIGHT KEYWORDS ARE TWO WORDS AND A COUNT OF `x`s**, so the
          decoder spells five names and not ten — and the count is what
          refuses the words that are not there: `xxx-` only ever precedes
          `large` and `medium` takes no prefix, so `xxx-small` and
          `x-medium` are refused without a list of refusals.
      - [x] **A colour value reached through the cascade can be resolved
        against a context.** `cssvalues/parse-color-range` takes a token
        range and the CALLER'S context, and `parse-color` — the bare-value
        door — is what empties it. A bare colour has no element and so no
        font; one reached through the cascade has both. That un-deferred 38
        vendored WPT rows, 9 of which pass; the other 29 are waiting on the
        math layer's missing sorts, named under P2.11. See D210.
      - [x] **Keyword and colour computed values joined to `bb absolute`.**
        `bb absolute` — **107 of 107**, eleven new rows. A keyword computes
        to itself, a colour goes through `parse-color-range` with THE
        ELEMENT'S OWN CONTEXT, and `?initial` became the property table's
        actual initial value — `height` is `auto` and `color` is
        `canvastext`.
        - **THE POINT IS THE CONTEXT, NOT THE COLOUR.** `bb color` asks
          the value layer about a bare string at a fixed sixteen pixels;
          only a document has an element with a font size of its own, so
          only here can the context a colour resolves against be WRONG.
          `color: rgb(calc(sign(1em - 10px) * 255), 0, 0)` is red at 20px
          and black at 5px, and those two rows are what the joining buys.
        - **ONE SERIALISER, NOT TWO.** `kin/scripts/valuefmt.go` is shared
          by `bb color`, `bb computed` and `bb absolute`; two copies would
          be a difference in the harness able to look like a difference in
          the engine.
        - **AND IT WIDENS WHAT THE GATE CAN SAY WITHOUT WIDENING WHAT IT
          WILL ACCEPT**: a value that is neither a length, a number, a
          colour nor a LONE IDENT is still `?no length`, so a row cannot
          pass by echoing what was written.
      - [x] **`currentcolor`**, and **COLOR 4 IS THE READING**, which the
        vendored spec data settles rather than a guess: css-color-4's own
        prose says "its used value is determined by resolving color
        values", so it computes to ITSELF and is resolved at used-value
        time. Color 3 made the computed value the computed `color`, which
        would freeze an ancestor's colour into an inheriting child.
        `values/which-wide-on`. `bb absolute` — **107 of 107**, four rows.
        - **ON `color` ITSELF IT IS `inherit`**, which BOTH specs say and
          which is the one case they agree on: `currentcolor` is the value
          of `color` on the same element, so on `color` it would be a
          definition of itself. Answered as `wk-inherit` rather than as a
          sixth keyword code — the same sentence said once, so nothing
          downstream learns a rule it could then get wrong.
        - **THE THREE WPT ROWS STAY DEFERRED IN `test/color4`, AND THAT IS
          THE RIGHT PLACE FOR THEM.** The value layer has no document, so
          resolving them there would be the HARNESS applying the rule
          rather than the engine; `bb absolute` transcribes the row into
          a document instead, and the deferral now says where it went.
      - [ ] **A percentage that STAYS a percentage.** A computed
        `width: 50%` is `50%` in CSS; resolving it is the USED value's job.
        `bb absolute` resolves one when a basis is supplied, which is the
        right number at the wrong stage — the stage boundary is P2.20's.
    - [~] **Shorthand expansion.** `kin/shorthand.kin`, run after the
      validity pass and before anything is collected: a shorthand has no
      cascaded value of its own, so `margin: 1px 2px` becomes four
      declarations and `margin` stops being one. See D205, D206, D207.
      - [x] **The 1-to-4-value box rule and the pair rule**, which between
        them cover 8 box shorthands and 25 pairs.
      - [x] **`sheet/insert-decl` and `sheet/drop-decl`**, because the
        longhands have to land WHERE THE SHORTHAND WAS — order of appearance
        is the row index (D196), so appending them to the rule makes
        `margin: 1px; margin-top: 9px` answer wrongly.
      - [x] **The longhand ORDER is derived, because mdn does not have it.**
        Its array is alphabetical for `margin` and something else again for
        `inset`. `properties.py` derives the order from a stated, asserted
        rule and emits it in value order for recognised shapes; reading
        mdn's array instead turns 13 assertions red. See D205.
      - [~] **The irregular shorthands**, shape 0 and left alone. A
        shorthand left unexpanded is a MISSING style rather than a wrong
        one, which is the right way round.
        - [x] **THE `||` FAMILY, AND IT NEEDED NO PER-PROPERTY EXPANDER.**
          Eleven shorthands to begin with — `border`, the four
          `border-<side>`s, `caret`, `column-rule`, `flex-flow`,
          `list-style`, `outline`, `text-emphasis` — whose whole grammar
          is `A || B || ...`, one operand per longhand. `text-decoration`
          is the twelfth and the six logical borders the rest, both
          below: **eighteen**. Fifteen new assertions.
          - **WHICH COMPONENT IS WHOSE IS A QUESTION ABOUT THE LONGHANDS'
            OWN GRAMMARS**, and `nome.values` had already compiled those
            and could already answer it: `match-node` replaces a SET of
            input positions with the set reachable from it, so starting
            it somewhere other than nought asks "how far can
            `border-style` get from here". `nome.shorthand` searches the
            orderings and the matcher decides each one — there is no
            second opinion about what a `<line-style>` is.
          - **AN OMITTED LONGHAND IS A DECLARATION, NOT AN ABSENCE**,
            because `border: solid` has to BEAT an earlier
            `border-width: 5px`. It carries an EMPTY VALUE RANGE, which
            `values/decl-wide` reads as `initial` — and the same empty
            range is INVALID to the validity pass, which does not
            conflict because the two run in that order.
          - **AN AMBIGUOUS VALUE IS LEFT ALONE.** `list-style: none` is
            two readings that differ in what the OTHER longhand gets, so
            `solve` counts the partitions and expands only when there is
            exactly one. Taking the first instead turns a row red.
        - [x] **`list-style: none`**, the first per-property rule and so
          far the only one. css-lists says a value of `none` sets BOTH
          `list-style-type` and `list-style-image` to `none`; the grammar
          cannot say, because `none` matches both and the two readings
          differ in what the OTHER longhand gets — under one of them the
          type is left at `disc`. `bb computed` — **172 of 172**.
          - **WRITTEN AS THE SPEC'S SENTENCE, NOT AS A TIE-BREAK.** The
            search is re-run with `list-style-image` RULED OUT, which
            forces the `none` onto the type, and the image is then given
            the same run back ONLY IF ITS OWN GRAMMAR ACCEPTS IT — so
            `list-style: square` leaves the image alone and only a value
            both could have taken goes to both. Turning the rule off
            turns three rows red.
          - **AND KIN CAN NAME A PROPERTY NOW.** A row index is not a
            constant anyone writes, so `properties.py` emits the handful
            of rows kin's per-property rules are ABOUT — `color`,
            `list-style`, `list-style-image` — and `nome.propname`
            re-exports them. That also took the `color` row back out of
            three hosts, which had each been looking it up to pass in.
          - **A "CANNOT SAY" FROM THE MATCHER REFUSES THE WHOLE
            EXPANSION**, because an unchecked terminal means nome does
            not know how many readings there are and how many readings
            there are is the thing being counted. No row reaches it
            today and swapping the two tests turns nothing red; it is
            written that way round because the other way is wrong the
            moment one does.
        - [x] **`text-decoration`**, AND THE SAME FILE ALREADY SAID IT.
          mdn's `initial` array lists three longhands and its own `syntax`
          field names four — `<'text-decoration-line'> ||
          <'text-decoration-style'> || <'text-decoration-color'> ||
          <'text-decoration-thickness'>` — so the array had gone stale
          where the syntax had not. A `||` syntax whose operands name
          PROPERTIES is a longhand list stated outright, and
          `properties.py` now prefers it, but ONLY WHEN IT IS A SUPERSET
          of the array: the rule can add a longhand the array forgot and
          can never contradict one it has. One property is affected and
          the assertion is what says so. The twelfth `||` shorthand.
        - [x] **The six LOGICAL borders**, `border-block`,
          `border-inline` and their four one-sided forms, WHOSE SYNTAX IS
          AN ALIAS: `border-block` is `<'border-top'>` and nothing else,
          so its grammar IS `border-top`'s. `properties.py` follows the
          alias (bounded at four steps, because a data file can say
          `a: <'b'>` and `b: <'a'>`) and the `||` rule applies unchanged
          — the type-tail match names `border-block-width` from
          `<line-width>` exactly as it names `border-top-width`, the rule
          being about the longhand's LAST word. Six shorthands, no new
          machinery, three rows.
        - [ ] **A VALUE THAT IS NOT A RANGE OF THE SHEET'S OWN TOKENS**,
          which is what four of the rest turn on and is one decision
          rather than four. An empty range already means `initial`; but
          `flex: 1` needs `flex-basis: 0%`, which is NOT that longhand's
          initial value and appears nowhere in the stylesheet, and
          `border-radius: 1px / 2px` needs `border-top-left-radius` to
          carry TWO ranges that are not adjacent. `background` and `mask`
          need a comma-joined list per longhand, which is the same
          problem again. Until there is a way to say those, those four
          cannot be expanded — which is a missing style rather than a
          wrong one, and is why it is a tolerable place to stop.
        - [ ] **A GRAMMAR-DIRECTED EXPANDER**, the other half and the
          larger one: `columns`, `container`, `grid-row`, `grid-column`,
          `grid-area`, `grid-template`, `border-image`, `mask-border`,
          `offset` and `font` all separate segments with a top-level `/`,
          and which segment is whose is a question about the SHORTHAND'S
          grammar where `||` was a question about the longhands'.
          `match-node` answers reachability and not which operand
          consumed what, so this wants a second walker over the compiled
          grammar that records the `<'longhand'>` references it passes
          through. The link it needs is already there: `gram-entry` says
          which entries are property grammars and `prop-grammar-at`
          gives each longhand's, so the two match on the ENTRY INDEX
          with no reverse table to build.
        - [ ] **The genuinely per-property rest**: `grid` (several
          grammars in one), `marker` (one value to all three, which is
          css-markers' sentence), `stroke` (whose mdn longhand list is
          `<paint>` over seven properties and is not to be believed),
          the `corner-*-shape` pairs whose left/right order is spec
          prose, `animation` and `transition` (comma lists), and
          `timeline-trigger`.
    - [x] **An index on the style arena**, and it was added without any
      caller noticing in the sense that mattered: AN EMPTY INDEX ARENA IS
      THE SCAN. `sv-index` builds a chain per (element, property), which is
      the only key any reader has; `sv-first` and `sv-step` are the whole
      difference between the two traversals, so both go through one loop.
      - **THE SCAN IS THE DEFINITION AND `sv-agree` SAYS SO.** It asks
        every key the arena holds both ways and requires the same answer;
        the harness calls it on every case and the identity probe mixes it
        in, so four languages agree on the bucket arithmetic as well as on
        the walk. That arithmetic is the one part that could differ — a
        custom property's key is NEGATIVE, so the hash is masked against a
        power of two less one, which keeps the low bits of a
        two's-complement integer the same way in all four.
      - **IT FOUND A DUPLICATE THE SCAN HAD BEEN HIDING.** `bb computed`
        collected every custom property twice — once because the case asked
        and once because every one is collected for `var()` — so two rows
        shared a key, the walk took the first and the index took the other.
        Caught on the first run.
      - **AND A PROBE THAT HAD BEEN MIXING A MISALIGNED ARENA.**
        `cells-drop` takes a CELL count and `sv-count` answers ROWS, so the
        identity probe restored the arena to an eighth of its length and
        every row after the first straddled two. Four languages agreed on
        the resulting number, which is all a probe is asked, so nothing was
        red; `sv-agree` walks row by row, read a rank where a property
        goes, and indexed off the end of the property table in all four.
  - [ ] **Transitions and animations as origins.** Named here so the rank's
    origin field is known to be short, not because nome runs either.
- [~] **P2.18 — Custom properties** and substitution. `kin/custom.kin`,
  covered by `bb computed` — 172 of 172. See D214, D215.
  - [x] **A custom property cascades BY NAME.** `propname/property-row`
    answers -1 for a name with no row, which is right for `colr` and wrong
    for `--a`: every custom property would share the key -1. The names are
    interned per DOCUMENT — `--a` in two sheets is one property, D199's
    reason again — and each gets a key of `-2 - index`, which leaves `>= 0`
    meaning a property the table knows and `-1` meaning a name CSS has not
    got. `shorthand` and `values` keep working without being told.
  - [x] **A custom property name is case SENSITIVE**, unlike every other
    property name in CSS.
  - [x] **Every custom property inherits**, which `computed/inherited` says
    in one comparison rather than a second table — and which has to be said
    before `propname/inherits` is asked, because a negative key would read
    off the front of the property table. kin does not bounds check an arena
    read, by design.
  - [x] **`var()` located and taken apart**: which one, what it names, where
    its fallback begins and ends. The fallback is everything after the FIRST
    comma, commas and all.
  - [x] **The substitution itself is the HOST'S text surgery**, for the
    D190 reason: a `var()` in one sheet may name a custom property declared
    in another, so the replacement tokens come from a different `Blob`, and
    a token record is an offset into one. See D215.
  - [~] **`@property`**, which registers a custom property with a syntax, an
    initial value and whether it inherits. `custom/cp-register`, read in
    document order before the validity pass. `bb computed` — **172 of 172**,
    `bb absolute` — **107 of 107**, twenty-four new rows.
    - [x] **The `inherits` DESCRIPTOR**, which reaches the specified-value
      walk: `computed/inherited` asks `custom/cn-inherits`, whose -1 for an
      unregistered name is not "unknown" but the complete answer YES — which
      is why that line was correct for as long as there was nothing to look
      up.
    - [x] **The `initial-value` DESCRIPTOR**, which is what a `var()` reads
      when nothing declared the property. Without a registration the initial
      value is the guaranteed-invalid one, so the `var()` takes its fallback
      or the declaration is invalid at computed-value time — the state CSS
      Variables describes and the state this had before.
    - [x] **The validity of the rule itself.** `syntax` and `inherits` are
      required, `initial-value` is required unless the syntax is the
      universal `*`, the prelude is ONE dashed ident, and `inherits` takes
      `true` or `false` and nothing else. An invalid `@property` registers
      NOTHING rather than registering what it can, which is why the test
      comes before anything is written down. Five rows are refusals.
    - [x] **Read BEFORE the validity pass**, which is the one thing in the
      sheet pipeline that does not come after it: a descriptor is not a
      property, so the prune drops `syntax`, `initial-value` and `inherits`
      as unknown properties — right for a style rule, and it would leave
      nothing to register. In the production hosts too.
    - [x] **The `syntax` DESCRIPTOR**, by the second of the two ways this
      line named: the string is resolved to a grammar NODE and
      `values/check-node` asks the same matcher every property grammar
      goes through. A declaration that does not match is invalid at
      computed-value time, which is `unset` — and for a registered
      property the initial value is the one `@property` gave it. Eight
      rows here, two in `bb absolute`.
      - **`@property`'S TYPE LIST IS A CLOSED SET OF FIFTEEN**, and most
        of them compile to a TERMINAL rather than to a named-syntax entry
        — `<length>` is a type `nome.values` decides directly — so
        looking one up in the entry table finds nothing, which is what
        the first draft did. `valuegrammar.py` emits their nodes BY NAME
        instead, compiled from the notation, so a registered `<length>`
        is the same grammar any property's `<length>` is rather than a
        second opinion about what a length is.
      - **A SYNTAX THAT IS NOT ONE OF THEM IS A CANNOT SAY**, not a
        refusal: the API's `<syntax>` is a `|` list of components each
        able to carry a `+` or a `#`, and compiling THAT at runtime is a
        value-definition compiler, which nome has at build time and
        nowhere else. So `"<length> | auto"` registers and its
        declarations are checked the way an unregistered property's are.
        Making every syntax undecidable turns five rows red.
      - **AND IT IS CHECKED WITH NO `var()` IN SIGHT**, which is where it
        differs from a property's grammar: `nome.values` keeps every
        custom property whatever its value says, so a registered
        property has no grammar at parse time at all and this is the only
        place the syntax can be asked.
      - **THE `var()` A CUSTOM PROPERTY READS IS ITS COMPUTED VALUE**, and
        the first draft read the declaration's text straight out of the
        sheet — skipping both the syntax and the `unset` rule. The two
        halves are now mutually recursive, and THE DEPTH TRAVELS: a
        substitution that started its own count at nought went round a
        cycle for ever.
    - [~] **Computed-value-time type coercion**, which is the other half of
      a registered syntax: a `<length>` custom property's computed value is
      an ABSOLUTE length, not the text that was written. `bb absolute` —
      **107 of 107**, six rows.
      - **THE TWO ROWS THAT MATTER ARE THE SAME STYLESHEET WITH AND
        WITHOUT ONE `@property` RULE.** `#a { font-size: 10px; --w: 2em }`
        read by `#c` at 20px is TWENTY pixels when `--w` is registered
        `<length>` and FORTY when it is not — because inheritance and
        `var()` pass the COMPUTED value, and without a registration there
        is nothing to compute so the text travels. D209's principle — a
        declaration is computed where it was WRITTEN — reaches custom
        properties only through the registration.
      - **IT NEEDS A LENGTH CONTEXT, WHICH IS WHY IT LIVES HERE.**
        `bb computed` is the SPECIFIED-value gate and has no font-size
        chain, so it passes no coercion and sees the value as written.
        The one gate that can compute a length is the one that checks
        this.
      - [x] **`<angle>`**, which took a fix in the VALIDITY pass to make
        reachable at all — see below. `bb absolute` prints an angle now,
        for the same reason it prints a number, and that is what makes a
        registered `<angle>` observable: `hsl()` cannot take a `calc()`
        hue, so a colour is no use for looking at one.
      - [ ] **Eight of the fifteen types are left as specified**, which
        is CORRECT for `<custom-ident>` and `<string>` and a gap for
        `<time>`, `<resolution>`, `<image>`, `<url>` and the two
        transform types. `<time>` and `<resolution>` want a SORT in the
        math layer (P2.11's item); `<image>` and `<url>` want URL
        resolution (P2.20); the transforms want P5. `<length>`,
        `<length-percentage>`, `<number>`, `<integer>`, `<angle>` and
        `<color>` are coerced.
  - [x] **A substituted value re-checked against its property's grammar**,
    through `values/check-value` — the same pass the stylesheet went
    through, asked again with the text the substitution produced. CSS
    Variables asks for exactly this: a declaration containing a `var()` has
    its grammar ASSUMED valid at parse time, because what the `var()` stands
    for is not known yet. `bb computed` — **172 of 172**, `bb absolute` —
    **107 of 107**.
    - **AND AN INVALID ONE IS `unset`**, in the spec's own terms: the
      property's inherited value if it inherits, its initial value
      otherwise. That is the observable part and it is what makes the rule
      checkable rather than a diagnostic — so the resolver recurses on the
      PARENT rather than answering a code, and the three ways in (a cycle, a
      `var()` naming nothing with no fallback, a substitution the grammar
      refuses) all end in the same place. Two rows show it against an
      inherited property, where `unset` and `initial` differ.
    - **ONLY A DECLARATION THAT HAD A `var()` IS RE-CHECKED**, every other
      having been checked at parse time by the same function — and whether
      it had one is asked through `custom/var-at` rather than by looking for
      three letters. A function name is case-INSENSITIVE, so `VAR(--a)` is a
      `var()`, and the row that already said so caught exactly that mistake
      the first time this ran.
    - **A `cannot say` KEEPS THE VALUE**, which is D175's rule one step
      later: dropping a declaration nome cannot fault would be nome deciding
      it by silence.
  - [x] **Substitution in the PRODUCTION hosts.** `Document.Value` had been
    answering the declaration's text, so `width: var(--w)` came back as
    `var(--w)` — the one thing a caller cannot use. It answers the COMPUTED
    value now, in both hosts, with the fallback, the cycle, the re-check
    against the property's grammar, the registered syntax and `unset` all
    behind it.
    - **AND THE SURGERY MOVED OUT OF THE HARNESS.** It was
      `kin/scripts/substitute.go`, a test file, which is the wrong home for
      something D190 and D215 argue is the HOST'S work. It is
      `host/go/nome/substitute.go` now, and `bb computed` and `bb absolute`
      copy that one file and call the same functions — one Go
      implementation, three callers, differing only in how to read a
      declaration's text and whether they can coerce a length.
    - **THE RUST HALF IS A SECOND IMPLEMENTATION BY DESIGN**, the host layer
      being written per language — so `bb identity` now compares
      `Document.Value` and not only the bundle. The bundle agreeing says the
      kin agreed; the values agreeing says the two HAND-WRITTEN halves agree
      about substitution. Verified by making the Go half answer the raw text:
      the gate goes red.
    - **NO LENGTH COERCION IN EITHER**, for the reason `bb computed` gives: a
      registered `<length>` computes to an absolute length, which wants a
      font-size chain the host layer does not build. A caller with a context
      resolves the text it gets; one without would have got `var(--w)`.
  - [x] **The substitution joined to `bb absolute`**, so that
    `width: var(--a)` computes to a number rather than to text — which is
    the half that can be WRONG, `bb computed` having only printed the
    substituted string. Ten rows; `bb absolute` — **107 of 107**.
    - **EVERYTHING THE LENGTH PATH KNOWS APPLIES TO THE RESULT**, which is
      the point of joining them: a substituted `em` is the element's own
      em, a substitution inside a `calc()` is arithmetic, a substituted
      `font-size` feeds the top-down chain every other `em` depends on,
      and a substituted colour goes through the same door a written one
      does.
    - **A CYCLE IS A DIFFERENT ANSWER FROM "NOT A LENGTH"**, and the gate
      prints it: `--a: var(--b); --b: var(--a)` is invalid at
      computed-value time, as is a `var()` with no fallback naming nothing.
    - **ONE COPY OF THE SURGERY**, `kin/scripts/substitute.go`, shared by
      both gates: they ask the same question of the same arenas and the
      only thing they differ in is how to read a declaration's text, so
      that is the parameter. A second copy would be a second set of rules
      about cycles and fallbacks.
- [~] **P2.19 — `@media`, `@supports`, `@container`.** `kin/conds.kin`,
  covered by `bb cascade` — 70 of 70. The walk D198 built is what made it
  expressible: a false condition drops a SUBTREE, which a walk over arena
  indices had no way to say. See D216.
  - [x] **`@media`**, through `media/parse-media` and `media/matches`, which
    `bb media` already stood over — what was missing was only the wiring.
  - [x] **`@supports`**, through `supports/supports-condition`. A malformed
    condition makes the rule INVALID rather than false (CSS Conditional),
    and an invalid rule contributes nothing, which is the same mark.
  - [x] **A false ancestor loses everything under it**, which the
    document-order walk makes one comparison rather than a walk up the tree
    per rule.
  - [x] **A MARK, NOT A PRUNE.** Unlinking a false at-rule's subtree would
    need nothing downstream told and is wrong for one reason: SPEC §5.3 rule
    7 caches the PARSED sheet, and a medium is not a property of a sheet —
    the same parsed stylesheet is asked about a page and a screen.
  - [ ] **`@container`**, whose condition is NOT evaluated and whose
    contents keep applying. A container query asks about an element's
    container, which needs layout — phase 5. Answering `false` is the other
    choice and it is worse: it would silently drop content that belongs on
    the page, where leaving it in shows too much rather than too little.
    Six vendored colour rows also wait on container UNITS.
  - [ ] **The medium is the harness's**, hard-coded to a screen at the
    corpus's viewport. Where a real one comes from is P2.20's config and
    P2.23's host layer.
- [~] **P2.20 — The resolve phase.** Every referenced URL fetched; every image's
  intrinsic metadata; **the font set closure** (SPEC §2.1) so stage 2 never needs
  a font it does not hold. The registry it fetches through is P2.2's.
  - [~] **THE PHASE EXISTS**, `Document.Resolve`, and the first thing it
    resolves is a `<link rel=stylesheet>`. `bb engine` — **24 of 24**,
    twelve new rows. See D488.
    - [x] **`Expand` STILL DOES NO I/O**, which SPEC §2.1 requires — but the
      ORDER is stage 1's, because a `<link>` before a `<style>` beats it on
      order of appearance and nothing later can work out where it would have
      been. So the walk puts an EMPTY SHEET in the right place and the
      resolve phase fills it. An unfetched one contributes nothing, which is
      also the right answer when the fetch fails.
    - [x] **A `<base href>` is what a link resolves against**, which is the
      other half of the `bb docurl` item below: that one produces the base,
      and this is something resolving against it.
    - [x] **The cascade runs again at the end**, which is the opposite of
      what `AddSheet` does and is right for the same reason: a STAGE ends
      with the document consistent, and a lone sheet handed to a finished
      document does not. Resolving is a stage; adding a sheet is an edit.
    - [x] **In the RUST host too**, and `bb identity` compares it: the
      document it runs on gained a `<link rel=stylesheet>` and both
      drivers register a resolver, so the two hand-written phases are held
      to one answer. Verified by stubbing the Rust one out — the gate goes
      red.
      - **RULE 7 COSTS RUST A COPY AND GO A POINTER.** Two `<link>`s to
        one URL are two positions in the cascade over one parsed sheet;
        Go aliases the `*Sheet` and Rust cannot have two owners of the
        arenas, so it clones them. WHAT THE RULE IS ABOUT IS SAVED EITHER
        WAY: nothing is tokenized, built, pruned, expanded or marked a
        second time. `port::Cells` gained a `Clone` for it, which is a
        derive and not a port function — so the four host trees still
        agree about what they expose.
    - [~] **`@import`**, which is the other way a stylesheet names a
      stylesheet. In both hosts, and `bb identity` compares it. `bb engine`
      — **30 of 30**.
      - [x] **ALL THREE SPELLINGS**: `@import "a.css"`, `@import url(a.css)`
        and `@import url("a.css")` — the last being a FUNCTION token with a
        string inside it, because a quoted url is not a url token at all,
        which `csstokens/url-token` says in its own comment.
      - [x] **WHAT IT IMPORTS GOES BEFORE IT.** CSS says an `@import`'s
        rules act as though written where the `@import` is, and an
        `@import` may only precede the sheet's other rules — so the
        imported sheet comes before the sheet that named it, which in this
        model is a POSITION IN THE LIST. The importing sheet wins the tie,
        and a row says so.
      - [x] **AN IMPORT MAY IMPORT**, and it needs no rounds: an import is
        spliced in FRONT of the sheet that named it, so the walk has not
        reached those positions yet and meets them next. The nesting
        unwinds on the way through.
      - [x] **A CYCLE IS IGNORED AND NOT FOLLOWED**, which is CSS's own
        rule and replaced a bound: a sheet carries the CHAIN of resolved
        URLs it was reached through, and an `@import` naming one already
        in it is not performed. `a.css` importing itself is legal CSS to
        WRITE, and a limit on how many sheets a document may have would
        have stopped it at the wrong place and for the wrong reason.
      - [x] **`layer` and `layer(name)`**, which declares a layer from the
        IMPORTING sheet — the item P2.17 deferred. `ly-scan` gained an
        `outer`: the layer every top-level rule of a sheet belongs to,
        which is -1 for a sheet that is nobody's import. A nested
        `@layer b` inside an imported sheet is then `a.b` and not `b`,
        because a layer name is a PATH and the parent is what `ly-intern`
        is given. `layer()` with nothing in it is a malformed `@import`
        and the whole rule is dropped rather than imported unlayered.
        Six rows.
      - [x] **`supports()` AND A MEDIA QUERY LIST, and they are opposite
        kinds of condition.** A `supports()` is STATIC, so a false one
        means the import is never PERFORMED: nothing is fetched and
        nothing is kept. A media list is not static, so it MARKS rather
        than prunes — D216's rule one level up, the medium being no more a
        property of a sheet than of a rule — and a sheet whose list does
        not match is fetched, parsed, in the list, in the cascade's order,
        and applies nothing. The gate asks for the difference directly: a
        row counts the resolver's calls on each side.
        - **`supports()` HAS TWO GRAMMARS AND NOT ONE.** css-cascade
          writes it `supports( [ <supports-condition> | <declaration> ] )`,
          so `supports(display: flex)` is a BARE declaration where
          `@supports (display: flex)` is a parenthesised condition. The
          condition parser refuses the bare form, correctly, so the
          condition is tried first and `does not parse` is what selects
          the other.
        - **AND THE MEDIUM IS `print`**, which the gate is what said so:
          the rows were written the obvious way round and `screen` was the
          one that did not match. nome is a print engine and its default
          config says so.
      - [ ] **A CSS ESCAPE INSIDE A URL IS NOT DECODED**, so
        `url(a\.css)` answers the bytes as written. Decoding one there
        would be a second decoder beside `name-cp`'s over a string the URL
        parser then percent-decodes again, and two decodings of one string
        is how a URL ends up wrong in a way nobody can read off the source.
    - [~] **Images.** Every `<img src>` fetched and its header read —
      `Document.ImageOf` answers an intrinsic size. `bb engine` —
      **60 of 60**, eighteen rows.
      - **THE HEADER AND NOT THE PIXELS**, which is what SPEC §2.1 asks
        for: the resolve phase leaves stage 2 with everything it needs, and
        stage 2 does not need the pixels — a replaced element is SIZED from
        its intrinsic dimensions and the decode is the painter's (P5.6). So
        a fetched image is two numbers and a kind.
      - **BYTES THAT ARE NOT AN IMAGE ARE NOT A SIZE**, which is a
        different answer from one that was never fetched: the kind is empty
        and `ImageOf` says no.
      - **AND RULE 7 AGAIN**: two `<img>`s at one URL read the header once,
        which the gate checks by counting the resolver's calls.
      - [x] **A CSS image**, `background-image: url(…)` and the rest —
        `Document.ImageIn(el, property, n)`. Walking every computed VALUE
        rather than every element, which is the same phase and a different
        walk. In both hosts, and `bb identity` compares it. See D494.
        - **TWO PASSES, BECAUSE THE SECOND IS OVER EVERY ELEMENT.** The
          set of properties that could name an image is tiny and the
          DOCUMENT decides it: a declaration whose text holds no `url()`
          and no `var()` can name no image, whoever inherits it. So the
          first pass reads the declarations and collects the properties,
          and the second asks the resolver for those on every element —
          which is what makes an inherited `list-style-image` an answer
          and not a gap.
        - **NOT RESTRICTED TO THE PROPERTIES THAT TAKE `<image>`**, which
          would be a second hand-kept table of what the grammar already
          says, and three gates have already rotted that way (D487). The
          phase's job is every REFERENCED url, so a `url()` anywhere is
          fetched and the header decides what it is.
        - **AND A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET**
          (css-values §4.2), which the `@import`s had been getting wrong
          too. See D495.
        - **`url("a.png")` HAD NEVER BEEN A `<url>`.** See D496.
      - [~] **`srcset`, `<picture>` and an image's resolution**, which
        decide WHICH image before any of this starts. `nome.srcset`,
        `bb srcset` — **37 of 37**, eight mutations; and `bb engine` —
        **70 of 70**, ten new rows. In both hosts, and `bb identity`
        compares it. See D497 and D498.
        - [x] **PARSING ONE**, which HTML writes out character by
          character because a URL may hold a comma and may not hold a
          space: `srcset="a.png,b.png"` is ONE candidate and
          `srcset="a.png, b.png"` is two. `w`, `x` and `h`, and an error
          drops the CANDIDATE and not the attribute.
        - [x] **CHOOSING ONE, WHICH IS NOT THE SPEC'S** — HTML says "in
          an implementation-defined manner", so `ss-pick` is nome's rule
          and D375's distinction applies. The smallest candidate that
          reaches the device, and the densest there is when none does.
        - [x] **`<picture>`**: the first `<source>` before the `<img>`
          whose `media` matches and whose `type` this build reads
          provides the source set, and the `<img>` is the fallback. A
          `type` it cannot read is skipped WITHOUT fetching, which is
          how a page says "skip me".
        - [x] **AND `sizes` COMES FROM WHICHEVER ELEMENT PROVIDED THE
          SOURCE SET**, because the two are one statement: a `<source>`
          that offers different pictures offers them at a different
          width too.
        - [x] **AND THE DENSITY DIVIDES THE INTRINSIC SIZE**, which is
          what a `2x` descriptor MEANS. `Config.DevicePixelRatio` is
          what it is measured against; a print engine has one, and it is
          the embedder's because it is a render's property rather than a
          device's.
        - [x] **`sizes`**, which is what a `w` descriptor is really
          divided by. A list of (condition, length) where the first
          match wins and the last entry has no condition; a `calc()`
          goes through the same door as a plain length, because
          `abs-length` is what resolves both. `bb engine` — **77 of
          77**, seven new rows. See D499.
        - [x] **`image-set()`**, which is the same choice in a CSS
          value. `nome.imageset`, `bb imageset` — **24 of 24**; and
          `bb engine` — **82 of 82**, five new rows. In both hosts, and
          `bb identity` compares it. See D500.
          - [x] **THE CANDIDATES COME OUT IN `nome.srcset`'s ROW
            SHAPE**, so `ss-pick` chooses among them and there is ONE
            rule about which picture a device gets.
          - [x] **A FUNCTION IS ONE IMAGE AND CHOOSES ITSELF**, so the
            options it did not take are never fetched — which is the
            whole reason a page writes one. `nome.sheet` gained
            `url-here` beside `url-ref` for it.
          - [x] **`type()` IS THE HOST'S**, because which MIME types
            can be read is a property of the BUILD. The host drops
            what it cannot read before choosing.
          - [x] **AND `-webkit-image-set` IS THE SAME FUNCTION.**
          - [ ] **A nested `image-set()`** and **`calc()` in a
            resolution**, both named in `test/imageset/README.md`:
            legal, unwritten, and refused rather than guessed at.
    - [x] **Fonts**, which is the rest of the phase: the font set closure
      (SPEC §2.1) so stage 2 never needs a face it does not hold.
      `Document.FaceCount` / `FaceAt` / `FaceBytes`. `bb engine` —
      **89 of 89**, seven new rows. In both hosts, and `bb identity`
      compares it. See D501.
      - **A FONT IS ITS BYTES AND AN IMAGE IS TWO NUMBERS**, which is
        the one place the two walks differ: stage 2 can size a replaced
        element from an intrinsic width, and it cannot lay a line out
        without `hmtx`. So the closure is the sfnt, plus the one number
        nothing about a font means anything without — `unitsPerEm`.
      - **THE `src` LIST IS A PREFERENCE ORDER** and the first source
        that works wins. A `format()` this build cannot decode costs no
        fetch at all, and a source that IS fetched and turns out not to
        be a font does not end the list either.
      - **WOFF ARRIVES UNWRAPPED**, through `nome.woff`, so `Kind` says
        which container it came in and the bytes are always an sfnt.
      - **AND A `local()` IS SKIPPED**, which is a stated gap: it names
        a face the SYSTEM has and nome has no system font source
        (P2.23). A page that writes `local(X), url(y)` gets `y`.
  - [x] **The PARSED form is cached, not only the bytes** — SPEC §5.3 rule 7.
    A component vocabulary links its stylesheet from every instance, so a
    document with four hundred `<x-card>`s reaches the same sheet four
    hundred times; caching only the bytes makes that four hundred parses of
    identical bytes producing four hundred identical arenas. Keyed by the
    RESOLVED URL, the same key rule 4 already uses, so the two caches cannot
    disagree about what the same resource is. Two `<link>`s to one URL are
    two positions in the cascade over ONE parsed sheet, and the gate counts
    the resolver's calls rather than taking the cache's word for it.
    - [ ] **A decoded image and a parsed font**, which have nothing to cache
      until the phase fetches one. See D182.
  - [x] **`<base href>` overrides the config's base URL** — SPEC §5.3 rule
    3's second half. `kin/docurl.kin`, `bb docurl`, `test/docurl/` — 12 of
    12. See D217.
    - [x] **The FIRST `<base>` that HAS an `href`, in tree order.** Both
      halves of HTML's sentence are separately load-bearing: a
      `<base target=_blank>` sets no base AND does not stop a later one, and
      a `<base>` the parser put in the body still counts.
    - [x] **Shadow trees are not searched**, because the element would be in
      a different tree and HTML's rule is about the document.
    - [x] **An unparsable `<base href>` is ignored**, which is a branch that
      is nearly unreachable — once there is a base, almost any string parses
      as a relative path, and the corpus needed a malformed HOST to reach
      it. Kept because of what the failure would otherwise be: one bad
      attribute turning every URL in the document wrong.
    - [x] **Anything actually resolving against the answer**, which is now
      a `<link rel=stylesheet href>`: `Document.Resolve` asks
      `docurl/document-base` for the base and the registry for the bytes.
- [~] **P2.21 — Font parsing in kin.** `sfnt`, `cmap`, `glyf`, `CFF`, metrics.
  Produces the portable `Font` the resource table carries.
  - [x] **`sfnt` table directory and `cmap` format 4**, from P1.3b.
  - [x] **`GSUB` LigatureSubst and `GPOS` PairPos**, from P1.3c and P1.3d.
  - [x] **METRICS**: `head`, `hhea`, `hmtx`, `OS/2`, `post`, `maxp`.
    `kin/metrics.kin`, `bb metrics` — 38 rows against `hb-info` run live.
    See D218.
    - [x] **Which ascender is a real question**, answered by `fsSelection`
      bit 7. A font carries two sets and they disagree — this one says 1854
      in `hhea` and 1491 in `sTypoAscender` — so a parser that picked one
      unconditionally would be right about half the fonts in the world and
      would not know which half.
    - [x] **`hmtx`'s shared-advance tail**, which is how a monospaced font
      stores one number once and where a parser that indexes past the first
      array reads a bearing as a width.
    - [x] **Everything stays in FONT UNITS.** Converting here would mean
      choosing a rounding, and SPEC §7 says rounding happens in one named
      place — which is the consumer that has the font size, not this.
    - [x] **`glyf` and `loca`**, the outlines. `kin/outline.kin`,
      `bb outline` — **8,038 of 8,038** over 3,803 glyphs and 115,642
      points in six fonts, thirty-three mutations and none surviving. THE
      POINTS COME FROM fontTools: `glyf` is delta-coded and
      run-length-flagged and its composites refer to other glyphs, so a
      corpus written by the reader under test would prove only that it
      agrees with itself. TWO BITS MEAN FOUR THINGS — a sign in two cases,
      a repeat-the-previous-coordinate in one, and a signed word in the
      last — and a reader that took the second bit for a sign throughout
      would be right three times in four. See D373, D374.
      - [x] **`test/outline/Composites.ttf` is not a real font, and that is
        the point.** Five real fonts and 2,817 composite components and
        every one a plain offset: nothing scaled, nothing sheared, nothing
        point-matched, nothing nested. The code for those forms had no
        corpus, so `kin/scripts/compositefont.py` builds one — and it found
        a bug on its first run (D373).
      - [ ] **Scaled, sheared and point-matched components** are refused
        with a named code rather than implemented. Scaling means choosing a
        rounding for an F2Dot14 multiply and SPEC §7 says rounding happens
        in one named place; naming it against no real font would be
        inventing an answer. The synthetic font pins the refusal so the
        decision is visible.
      - [ ] **Curve expansion** — two consecutive off-curve points imply an
        on-curve point halfway between them, and nothing here expands that.
        It belongs to whatever draws the outline (P5.2's rasteriser), and
        doing it here would be a second thing to be wrong about on top of a
        first.
    - [x] **`CFF`**, the other outline format. `kin/cff.kin`, `bb cff` —
      **204 of 204** over 155 glyphs and 1,897 segments, forty-four
      mutations and one surviving, which is unreachable and recorded as
      such. `glyf` stores a glyph as POINTS and `CFF ` stores it as a
      PROGRAM: an operand stack, subroutine calls into two INDEXes with two
      biases, an advance width carried as an optional number in front of
      the first operator with no flag to say it is there, and a hint mask
      whose length depends on how many stems were declared earlier. THE
      WIDTH IS THE TRAP and is settled once, before any operator runs,
      rather than in the ten places that could otherwise ask. See D375.
      - [x] **`test/cff/Operators.otf` is written as charstrings rather
        than outlines** — every operator, the odd forms included, because
        a CFF a tool writes uses about half the language (D373 again).
      - [ ] **`seac` and 16.16 operands** are refused with a named code.
        `seac` is deprecated and needs a StandardEncoding table this does
        not read; a 16.16 operand is a fraction and SPEC §7 has no room
        for one.
      - [ ] **CID-keyed fonts** (`ROS`, `FDArray`, `FDSelect`), where the
        Private DICT and its subroutines are chosen per glyph. No font in
        the corpus is one, and the branch would be written against
        nothing.
      - [ ] **The arithmetic and storage operators** (`add`, `random`,
        `put`, `get` and the rest), which would make this an interpreter
        rather than a reader and which no font here uses.
    - [x] **Vertical metrics** (`vhea`, `vmtx`). In `kin/metrics.kin`
      rather than a module of its own, because they are the same two
      tables turned ninety degrees and the specification kept them the
      same shape — `numOfLongVerMetrics` sits at offset 34 in `vhea`
      exactly as `numberOfHMetrics` does in `hhea`. `bb metrics` — **69 of
      69**, fifteen mutations and none surviving. MOST FONTS DO NOT HAVE
      THEM AND THAT IS NOT AN ERROR, so `has-vertical` answers the
      question separately: zero from a font that HAS the table is a
      different fact from zero from a font that does not, and CSS Writing
      Modes 4 §4.3 lets a UA synthesise the second case. The synthesis is
      the caller's, because it needs a choice of rule and SPEC §7 wants
      that choice in one named place. See D376.
      - [x] **`test/fonts/VerticalLatin.ttf`** carries them, because no
        font this project had a reason for did (D373). Its
        `numOfLongVerMetrics` is smaller than its glyph count, so the tail
        of `vmtx` — where a run of glyphs share one advance and carry only
        their own bearings — is reached by the corpus rather than only by
        an edited copy.
      - [ ] **`VORG`**, the vertical origin table a CFF font uses instead
        of `vmtx`'s top side bearings. No font here has one.
    - [ ] **The portable `Font` record** the resource table carries — this is
      the reading, not yet the thing that travels. P2.22's serialization is
      where its shape gets decided.
  - [x] **Joining the metrics to the length context.** `kin/fontctx.kin`,
    covered by `bb absolute` — 41 of 41. A separate module because it is the
    only edge between `nome.metrics` and `nome.cssvalues`, and making either
    require the other would drag a table directory into the value layer or
    the whole grammar into the font layer. See D219.
    - [x] **Every fallback is keyed off a metric of ZERO**, so "no font" is
      not a special case in the code — it is the same rule with nothing to
      read, and a font with `sCapHeight` but no `sxHeight` gets the real
      number for one and the ratio for the other. Which is what the spec
      describes: per metric, not per font.
    - [x] **`fc-fill` takes TWO fonts**, the element's and the root's,
      because `rex` is the root's x-height measured in the ROOT'S FACE and
      not the element's metrics at the root's size.
    - [x] **Glyph 0 reads as ABSENT** — a bug the corpus caught. `cmap`
      answers 0 for a character the font lacks, and 0 is `.notdef`, which
      has a real advance; taking it made `ic` in a Latin font 15px where CSS
      says 20px.
    - [ ] **Choosing** a font. One face is loaded for every element in
      `bb absolute`; `font-family` matching and the font set closure are
      P2.20's and P2.21a's, and the gate says it is a placeholder.
- [~] **P2.21a — `@font-face` and webfont loading.** `src` descriptor lists with
  fallback, `format()`/`tech()` pruning before fetch, `local()` to `FontSource`
  and `url()` to `Resource` — so a webfont may use **any registered scheme**
  (`org://fonts/acme.woff2`) and `data:` URLs work by the same path.
  - [x] **A DESCRIPTOR IS NOT A PROPERTY, and every one was being dropped.**
    `values/decl-keeps` read `src` as an unknown property because the
    property table has no row for it — nor for `unicode-range`,
    `ascent-override`, `size-adjust`, `system` or `inherits` — so **every
    `@font-face` in every stylesheet nome had ever parsed was empty.** The
    rule is now the owner rule's kind: a declaration inside an at-rule is a
    descriptor. See D220. The identity gate caught the change —
    `test/ir/sheet.ir` moved by two cells, because the fixture had recorded
    the bug.
  - [x] **The `src` list parsed.** `kin/fontface.kin`, `bb fontface` — 18 of
    18. One row per source in written order, which IS the preference order,
    so nothing records it separately (D196's trick again).
    - [x] Both `format()` spellings — the Fonts 3 string and the Fonts 4
      bare keyword — and both foldings.
    - [x] **An unrecognised format is RECORDED, not dropped**, because
      "unrecognised" is the caller's word and it changes: P2.21b is where
      WOFF2 arrives. See D221.
    - [x] **`text-at` / `text-span`**, because a `ct-url` token's span
      includes `url(` and `)` and a string's includes its quotes — a caller
      that read the span raw would fetch `url(a.ttf)` as a relative URL,
      which is a real path and would not obviously be wrong.
    - [x] Errors per source, not per descriptor, which CSS Fonts 4 asks for.
  - [~] **`local()` to a `FontSource` and `url()` to a `Resource`**, which is
    the fetch — P2.20's registry and P2.23's host layer.
    - [x] **`url()` to a `Resource`**, which the resolve phase does: any
      registered scheme, the sheet's own base (D495), and rule 7 by
      resolved URL. See D501.
    - [ ] **`local()` to a `FontSource`**, which needs one — P2.23. It is
      SKIPPED rather than guessed at, and a gate row says so.
  - [x] **The pruning itself**, which needed a caller that knows what it can
    decode. `format-code` answers a code and the resolve phase's `decodes`
    is what matches it — truetype, opentype, woff and an absent `format()`;
    not woff2, because nothing decodes Brotli yet (P2.21b). D221 named this
    caller before it existed.
- [~] **P2.21b — WOFF and WOFF2 unwrapping.**
  - [x] **WOFF 1.0** (W3C Recommendation, vendored at `test/woff/woff1.html`).
    `kin/woff.kin`, `bb woff` — **104 of 104** over five fonts, 310 KB of
    WOFF back into 591 KB of sfnt; thirty-one mutations and six surviving,
    four equivalent and two a mutually-masking pair. THE SPECIFICATION HANDS
    THE GATE ITS ASSERTION: `the result of creating a WOFF file and then
    decoding this to regenerate an sfnt font MUST result in a final font
    that is BITWISE-IDENTICAL to the well-formed input font`. The corpus is
    pairs written by fontTools — the WOFF and the sfnt it must decode to,
    from the same font object — so the relationship between them is a
    program nome had no hand in. THE DIRECTORY IS IN TAG ORDER AND THE
    TABLES ARE NOT, which nothing short of a byte comparison notices. The
    zlib is `nome.inflate`'s `iz-zlib`, not a port. See D371, D372.
  - [ ] **WOFF2**, which is a different container: a Brotli-compressed body
    and a reversible transform on `glyf` and `loca`. The transform is pure
    table manipulation and is kin's; the Brotli decode stays a host port
    (SPEC §5.2), and nothing decodes Brotli yet.
- [~] **P2.21c — `@font-face` descriptors** that affect matching:
  `unicode-range`, `font-weight`/`style`/`stretch` ranges, `font-display`
  (degenerate here — there is no progressive paint), and variable-font axes.
  - [x] **`unicode-range`.** `kin/urange.kin`, `bb urange` — 27 of 27. See
    D222.
    - [x] **It scans BYTES, and it is the only thing in the engine that
      does.** CSS Syntax defines `<urange>` over the REPRESENTATIONS of a
      run of tokens because the tokenizer cuts them wrong — `U+0-7F` comes
      out as an ident, a number and a dimension whose unit is `F`. Safe here
      and nowhere else: a `unicode-range` has no strings, no functions and
      no nested blocks, so a comma in the source IS a separator.
    - [x] **One bad range drops the WHOLE descriptor**, which is the
      opposite of `src` and the difference is real: a missing source has
      another to fall back on, a wrong coverage claim has nothing.
    - [x] The wildcards must be trailing, the total is one to six, and an
      end value above the last code point is a failure rather than a clamp.
  - [ ] **`font-weight` / `font-style` / `font-stretch` as RANGES**, which
    is the Fonts 4 form: `font-weight: 100 900` on a face, matched against a
    used value. Parsing is small; what it needs first is something that
    matches, which is the font set closure.
  - [ ] **`font-display`**, degenerate here — there is no progressive paint,
    so every value behaves as `block` with an infinite block period. Worth
    writing down rather than ignoring, because a stylesheet that says `swap`
    is not wrong, it is just not observable.
  - [ ] **Variable-font axes** (`font-variation-settings`, `@font-face`
    `font-weight` driving `wght`), which need the `fvar` table — P2.21's
    outline half.
  - [ ] **Anything USING `ur-covers`.** It exists and nothing calls it:
    choosing a face by coverage is font matching, which wants the closure.
- [~] **P2.22 — `Document` serialization.** The bundle: DOM, stylesheets,
  computed values, parsed faces, encoded images. What kin owns travels; what a
  host port owns is re-derived.
  - [x] **The container.** `kin/bundle.kin`, `bb bundle` — 17 checks, a real
    document and stylesheet round-tripped cell for cell. See D223.
    - [x] **The format is the engine's existing one** — space-separated
      decimal integers, what `cells/dump` writes and every `.ir` fixture
      holds. A binary container would be smaller and would need a SECOND
      agreement between four languages about byte order and signedness.
    - [x] **A length before every section**, so a reader steps over a kind
      it does not know. Forward compatibility for one integer per section.
    - [x] **A missing section and an empty one are different answers**, -1
      and 0 — a caller that conflated them would read a document with no
      stylesheets as one whose stylesheet is blank.
    - [x] **The reader takes a `Cells`, not a `Blob`**, for D190's reason.
    - [x] **`bn-count` walks once** rather than calling `section-at` with a
      rising `nth`: the obvious shape is quadratic AND terminates only if
      `section-at` honours `nth`, so a bug there hung the gate instead of
      reddening it. Progress should not depend on the thing being tested.
  - [ ] **The computed styles and parsed faces as sections.** The kinds are
    defined and the DOM and a stylesheet round-trip; what a `Document`
    actually CONTAINS wants the resolve phase to have produced it (P2.20).
  - [ ] **Size.** A text format of decimal integers is several times a packed
    one. A deliberate trade for having no second byte-order agreement, worth
    revisiting when there is something big enough to measure.
- [~] **P2.23 — Go host layer.** Ports 2.1–2.5 in Go — which were already
  there — plus the embedder-facing API SPEC §8 names. `host/go/nome/`,
  `bb engine` — 12 checks. See D224, D225.
  - [x] **`Engine`, `Config`, `Expander`, `Document`**, and `Expand(source)`
    = stage 0 + stage 1. THE FIRST THING THAT LOOKS LIKE A LIBRARY, and
    composing the pieces is what found two bugs no gate had.
  - [x] **The registry is interned into the DOCUMENT'S text arena**, not the
    engine's. A registry row is a run in the caller's arena — the same one
    the DOM interns tag names into — so an engine-owned one compared against
    nothing and no expander was ever reached. See D224.
  - [x] **The registry comment goes into the document**, or every element the
    engine annotates reads as stale and is re-offered for ever. The
    EXPANSIONS limit is what caught it. See D225.
  - [x] **A config is copied into the engine.** The expander map shields the
    func; the TOKEN is not shielded and reaches the document through the
    registry comment, which is what SPEC §2.0.1 compares.
  - [ ] **Ports on the config.** SPEC §8 says ports are supplied there with a
    default set per language; they are still package-level in `nome/port`.
    Moving them is mechanical and wants the Rust arm done at the same time,
    so the two agree about what a config IS.
  - [ ] **`project` and `emit`**, which are phases 3–6.
  - [ ] **`<link rel=stylesheet>`**, which names a resource — and an engine
    that fetched in `Expand` would make stage 1 do I/O, which SPEC §2.1 says
    it must not. The resolve phase's.
  - [ ] **`ctx.acquire`** (P2.3's `Provider`) and the disconnection result
    shape, which P2.12/P2.13/P2.16 have been waiting on. The context exists
    now; these are the parts of it that are still empty.
- [~] **P2.24 — Identity gate live.** Rust and Go produce byte-identical
  `Document`s from the same input. `host/rust/src/nome.rs`, `bb identity` —
  **5044 bytes, agreed**. See D226.
  - [x] **The Rust host layer**, the same shape as the Go one allowing for
    spelling — which is not a nicety: the gate is only a test of nome if the
    two do the same things in the same order.
  - [x] **The gate prints the first differing INTEGER**, with its index and
    six either side. A byte offset into a stream of decimal integers says
    nothing a person can act on.
  - [ ] **Java and C#**, which have no host layer. The gate is written so
    that adding one is adding a block.
  - [ ] **A corpus of documents** rather than one. SPEC §9.1 wants serialized
    `Document`s as the corpus; this has one HTML string, which is enough to
    find a difference in the stages and not enough to find one in a feature
    nothing exercises.
  - [ ] **The IR and the PDF**, which are what §9.1 actually names. Phases
    3–6.

---

## Phase 3 — Projection: text, block, fragmentation

The core of the engine, and the part that must be right before anything visual
is worth looking at.

- [x] **P3.1 — Box tree construction.** `kin/display.kin`, `kin/boxtree.kin`,
  `kin/ua.kin`, `kin/uasheet.kin`, `bb boxtree` — 64 of 64, `bb ua` — 22 of
  22, and `bb check`'s box-tree probe builds a whole tree in four languages.
  See D227–D231, D234–D242.

  **Every rule CSS Display 3, CSS2 §9.2 and CSS Tables 3 §2.2 state about box
  generation is here**, and what is not is named under the item it belongs
  to with a cause readable off the code: `list-style-position: inside`,
  what is IN a marker, whether an element actually is replaced, `<br>` as a
  line break, the quirks-mode and presentational-hint halves of HTML's
  sheet, and the user-agent shadow trees. Nine of those are chained to a
  thing nome has not built yet rather than to a decision.
  - [x] **`display` as a PAIR**, outer and inner, plus the `list-item` flag —
    CSS Display 3's own model, and both syntaxes (`block flow` beside
    `block`). Every rule in box tree construction is about one half and
    almost none about both. See D227.
  - [x] **`display: none`** removes the element and everything under it, and
    **`display: contents`** removes one box and keeps its children — so a
    box's parent may be an element's grandparent, and the box tree loses it
    while the structure tree does not.
  - [x] **Anonymous blocks, one per RUN** of inline children, and only when
    some sibling is block-level. See D228.
  - [x] **The root is blockified**, because there is no formatting context
    above it for an inline to take part in.
  - [x] **A USER-AGENT SHEET** — HTML's rendering section, vendored verbatim
    into `test/ua/rendering.html`, generated into `kin/uasheet.kin` by
    `kin/scripts/uasheet.py`, and carried by `NewConfig` at origin 0.
    `kin/ua.kin`, `bb ua` — 22 of 22, 10 accounted deferrals. See D229–D231,
    D234. The initial value of `display` is `inline`, so before this every
    element was an inline box and nothing below it meant anything.
    - [x] **`:heading` and `:heading(<level>#)`** — Selectors 5 §8, with
      HTML's computed heading level and offset. `bb ua` — 22 of 22, `bb
      selectors` — 35 of 35 specificity rows. See D234. It was the one
      unparsed selector that changed an ordinary document: it appears in
      `article, aside, :heading, hgroup, nav, section { display: block }`,
      and an invalid selector in a list invalidates the whole list, so
      `<section>`, `<article>`, `<aside>`, `<nav>`, `<hgroup>` and every
      heading were inline boxes. The sheet's unparsed count went 19 to 10.
    - [ ] **The QUIRKS-MODE sheet**, five blocks the generator classifies and
      declines: `nome.tree` decides quirks mode into `st-doc-quirks`, a
      PARSER state cell that no node field preserves, so nothing downstream
      can ask it. A node field and the blocks go in together.
    - [ ] **Presentational hints**, six blocks — an attribute-to-declaration
      mapping per element and not a stylesheet, with an origin of its own in
      CSS Cascade. There is no such mechanism anywhere in `kin/`.
    - [ ] **The user-agent SHADOW sheets**, seven blocks: `<details>`'s
      default summary and `<select>`'s six appearance-conditional ones. nome
      attaches no user-agent shadow trees and has no `appearance`.
    - [ ] **The ISO-8859-8 sheet**, one block, conditional on a document
      character encoding nome records nowhere.
  - [x] **Block-in-inline splitting** — CSS2 §9.2.1.1. An inline box
    containing an in-flow block-level one is broken around it, so ONE
    ELEMENT BECOMES SEVERAL BOXES and the block becomes their sibling;
    `bf-split` says which fragments are one element. `bb boxtree` — 25 of
    25. See D235, D236.
  - [x] **The anonymous TABLE boxes** CSS Tables 3 §2.2.1 requires, in the
    three stages it names — irrelevant boxes removed, missing child wrappers
    generated, missing parents generated — plus the table wrapper box and
    the captions that live in it. `bb boxtree` — 39 of 39. See D237, D238.
  - [x] **Replaced elements and the unusual-elements list** — HTML §15.4's
    eight and CSS Display 3 Appendix B's sixteen, both read off the vendored
    specs into `nome.tags`. A replaced element's children are not visited,
    its inner display type is ignored, a layout-internal one is used as
    `inline`, and `display: contents` computes to `none` for every element
    in Appendix B's row. `bb boxtree` — 52 of 52. See D239, D240.
    - [ ] **Whether an element actually IS replaced**, which HTML makes a
      question about a RESOURCE: an `<img>` is replaced when it represents
      an image, a `<canvas>` when it represents embedded content, an
      `<object>` when it is not showing its fallback. nome answers from the
      element name alone, so `<object>` never shows its fallback and an
      `<img>` with no `src` is an empty replaced box. The resource table is
      SPEC §5's and exists; what is missing is the question being asked.
    - [ ] **`<br>` and `<wbr>` as line breaks.** HTML's sheet gives them
      `display-outside: newline` and `break-opportunity`, a property nome
      does not have, and a forced line break is P3.9's rather than the box
      tree's.
  - [x] **Markers** — CSS Lists 3 §3.1. A list item's marker box is its
    first child and is outside the content the anonymous-block pass groups;
    a split inline list item has one marker, on its first fragment.
    `bb boxtree` — 60 of 60. See D241.
    - [ ] **`list-style-position: inside`**, which §3.5 makes an inline box
      at the start of the contents — part of the content the anonymous pass
      groups, which an `outside` marker is not. Every list item here is
      `outside`: the initial value is `outside` and the only rule that sets
      `inside` is in HTML's QUIRKS-MODE block, which the sheet declines
      because the quirks flag does not survive parsing. One deferral chained
      to another.
    - [ ] **What is IN the marker.** §3.2 fills it from `list-style-image`,
      `list-style-type` and `content`, and the ordinal comes from the
      implicit `list-item` counter. The box is here; its contents are the
      counters item's.
  - [—] **The flex/grid passthrough for `display: contents`** — **NOT A
    RULE, and this entry had it wrong.** It said `contents` on a flex item
    is ignored because a flex container's children are its items and one
    that vanished would change the item list. That was the January 2017
    Working Draft and was REMOVED: the current spec has no such exception,
    and `contents` on a flex or grid item lifts its children into the
    container where they become the items — the spec's own stylesheet does
    it, `.wpt-test { display: contents }` inside a `display: grid` list.
    `kids-of` already lifts, so the corpus row passed the day it was
    written. There was nothing to implement; what the item needed was a
    reader who checked. See D242.
  - [x] **The root element's principal box** — CSS Display 3 §2.8's three
    rules, which the entry above is what found: the display type is
    blockified, the box always establishes an INDEPENDENT formatting
    context, and `display: contents` computes to `block`. `bb boxtree` —
    64 of 64. See D242.
- [x] **P3.2 — Logical/physical geometry** and writing modes — done now, as
  the entry asked, rather than retrofitted into everything later.
  `kin/wm.kin`, `kin/wmtable.kin`, `bb wm` — 204 of 204. See D243, D244.

  CSS Writing Modes 4 §6's three sets of terms — physical, flow-relative and
  line-relative — and §6.4's table mapping the last two onto the first, plus
  the used-direction rule its note states. A layout written in physical terms
  and then made abstract is a layout rewritten: every `top` in it is either a
  block-start that should move with the writing mode or a line-over that
  should not, and the difference is not recoverable from the code afterwards.
  - [x] **The logical PROPERTIES** — `kin/logical.kin`,
    `kin/logicaltable.kin`, `bb logical` — 2350 of 2350. 44 longhands,
    each with the four physical properties it could be. See D265, D266.

    What was missing was the pairing, not a rule: `mdn/data` has the 70
    standard logical names and records nothing about which physical property
    each is. `kin/scripts/logical.py` derives it from the naming convention
    the spec uses and ASSERTS every physical name it produces against mdn's
    standard-property list, so the rule is checkable at generation time.
    Four families break the pattern and are listed rather than guessed.
    `nome.geom` stays out of it: `nome.wm` knows which side `block-start`
    is, the table knows which family and side each name is, and
    `nome.logical` is the one line that puts them together.
    - [ ] **The corner properties** — `corner-block-start-shape` and its
      three siblings. A flow-relative corner is two sides at once and needs
      §6.5's line-relative mapping as well, which is a different question
      from §6.4's. Deferred rather than mis-paired; the generated table
      prints the reason.
    - [ ] **Which wins when both are set.** CSS Logical says the cascade
      decides between `margin-top` and `margin-block-start` by declaration
      order after the logical one is resolved. That is a cascade change and
      belongs in `nome.cascade`.
    - [ ] **Logical VALUES** — `float: inline-start`, `text-align: start`,
      `caption-side: block-end`. Values rather than property names; they map
      through the same table and nothing yet reads them.
  - [x] **§7, abstract box layout** — orthogonal flows and the dimensional
    mapping, done in P3.4d as `kin/ortho.kin`. `bb ortho` — 316 of 316.
    - [ ] **What a percentage resolves against in a vertical mode.** §7.2's
      dimensional mapping says which of the container's extents a percentage
      is of; `nome.cspace` already carries both percentage resolution sizes
      for it, and resolving one needs a value parser talking to a layout.
      P3.5.
- [x] **P3.3 — Fixed-point `LayoutUnit`** — 1/64 px, `i32`, the determinism
  foundation. `kin/lu.kin`, `bb lu` — **55 of 55**: the nine beyond the
  original forty-six are `lu-root` and `lu-hypot`, which P5.8's gradients
  and P5.9's transforms wanted and which D411 factored apart so that one
  integer square root serves both. See D245, D246.

  SPEC §7's unit, given a home of its own. It had lived in
  `nome.cssvalues` since P2.11 — the scale, the limit and the rounding rule
  — which was right while the only caller was the value parser and wrong the
  moment layout was about to add two lengths, because a layout module that
  required the CSS value parser to do it would have the dependency
  backwards. One definition of 64, one of the limit, one rounding rule.
  - [ ] **Device pixels.** `lu-px` answers the whole CSS pixel a length is
    nearest, which is not the question of which DEVICE pixel it lands on at
    a scale factor other than one. That belongs with the PDF's coordinate
    space, in phase 5.
- [x] **P3.4 — Constraint space and fragment**, per LayoutNG's model.
  - [x] **The geometry above the unit** — `kin/geom.kin`, `bb geom` — 170 of
    170. A size is an inline and a block extent, an offset is measured from
    the block-start and inline-start sides, and both convert to physical
    through §6.4's table. See D247, D248.
  - [x] **The constraint space** — `kin/cspace.kin`, `bb cspace` — 49 of 49.
    Available inline and block size, the percentage resolution sizes, the
    writing mode and direction, and the flags a layout algorithm reads.
    LayoutNG's point is that layout is a PURE FUNCTION of (node, constraint
    space), which is the same property SPEC §7 wants for the whole engine,
    so the space holds everything the algorithm may read and nothing it may
    not. See D249, D250.

    A nine-field row in a caller's arena, which grows with the DEPTH of the
    layout tree and not with its size: `cs-push` on the way down,
    `cs-drop-to` on the way back up. Both sizes are fields because a
    percentage inside an `auto`-height block resolves against the block's
    own basis and not against the space it was given.
    - [ ] **The fragmentation fields** — the block fragmentation type, the
      fragmentainer's block size and the offset into it. P3.14, where
      something reads them.
    - [ ] **The BFC offset and the margin strut** — P3.5, where margin
      collapsing is and the strut is the mechanism it needs.
    - [ ] **The exclusion space** — the floats a line has to avoid. P3.13.
  - [x] **The fragment** — `kin/fragment.kin`, `bb fragment` — 69 of 69. The
    immutable output: a size, the children with their offsets, the baselines
    and the break token. An arena of rows like the box tree, because a
    fragment tree is built once and walked many times. See D254, D255, D256.

    THERE IS NO SETTER IN THE MODULE, which is a consequence of the model
    rather than restraint: layout runs bottom-up, so every child is complete
    before its parent exists and nothing needs patching. And the arena is an
    output rather than a stack — it grows with the tree's SIZE and is
    emptied only between documents, where a constraint space's grows with
    its DEPTH and is given back on the way up.
    - [ ] **Out-of-flow descendants** — LayoutNG's fragment carries the
      absolutely positioned descendants whose containing block is further
      up, so an ancestor can place them once it knows its own size. P3.16.
    - [ ] **The break token beyond a resume point** — the appeal to a better
      earlier break, the monolithic-overflow flag, the per-child tokens a
      nested fragmentation context needs. P3.14.
    - [ ] **Ink overflow**, which is not the size: a glyph, a shadow or an
      outline can paint outside the fragment. Paint is phase 5.
  - [x] **Orthogonal flows** — `kin/ortho.kin`, `bb ortho` — 316 of 316.
    §7.3, where a box's writing mode is perpendicular to its container's, so
    a conversion needs two modes and not one. See D258, D259.

    `nome.geom` STAYS SINGLE-MODE on purpose: each of its conversions takes
    exactly the one mode its phase uses, and `nome.ortho` decides which.
    §7.3 divides layout into a SIZING phase in the box's own writing mode
    and a POSITIONING phase in its container's, and the mistake the section
    exists to prevent is using one mode for both — which is what you get by
    writing the obvious thing, so the two-mode conversions take both and use
    each once.
    - [ ] **Auto-sizing an orthogonal flow root** — §7.3.2 and §7.3.3's
      `min(max-content, max(min-content, constraint))`, and the requirement
      that a block container with infinite available inline space triggers
      multi-column layout so documents do not come out T-shaped. Needs
      min-content and max-content (P3.5) and columns (P4).
    - [ ] **The dependency inversion §7.3 requires** — when a shrink-to-fit
      box's child establishes an orthogonal flow, the child's sizing phase
      runs FIRST and its used block size becomes an input to the parent's
      inline-size formula. That is a change to the order layout runs in, so
      it belongs with the layout that runs.
- [x] **P3.5 — Block layout** and margin collapsing, with the margin strut and
  late BFC-offset resolution.

  DONE TO THE EDGE OF WHAT EXISTS. Five modules, five gates, and every
  remaining sub-item is parked on something a later phase supplies: inline
  content for line boxes (P3.11), floats for clearance and for the
  speculative BFC offset (P3.13), min-content and max-content for
  shrink-to-fit (P3.13, P3.16), the cascade for the facts the host fills.
  Nothing here is waiting on itself.
  - [x] **The margin strut** — `kin/strut.kin`, `bb strut` — 2032 of 2032.
    CSS 2.1 §8.3.1's three cases as one sum over two running maxima. See
    D262, D263.

    ALGORITHMS.md §2.1 says to carry a strut "rather than a number", and
    the gate found out WHY in its own test rather than in the code:
    collapsing is defined over the whole SET of adjoining margins, and
    folding a two-margin rule pairwise gives a different answer. A number
    cannot hold a positive and a negative maximum at once, so it cannot be
    folded into.
  - [x] **Which margins are adjoining** — `kin/adjoin.kin`, `bb adjoin` —
    100 of 100. §8.3.1's three conditions and four vertically-adjacent pairs.
    See D267, D268.

    §8.3.1 IS A DEFINITION AND THEN ITS CONSEQUENCES: three conditions, four
    pairs, and then seven rules it says those imply. The module implements
    only the definition and the gate checks the seven — because a consequence
    checked against an independent implementation of itself is a tautology,
    and one checked against the definition is a test. The spec vendored at
    `test/adjoin/css2-box.html` with its sha256.

    The FACTS ARE THE HOST'S, eleven per box, the same argument
    `nome.boxtree` makes for `disp`: whether a box has a top border, what its
    computed `min-height` is and whether it has clearance are answers from
    the cascade and from float resolution.
    - [ ] **Deriving those facts** — each of the eleven is a question for the
      cascade, for the box tree plus computed style, or for float resolution
      (P3.13). This module reads them.
    - [x] **Where the collapsed margin then goes** — P3.5d. §8.3.1's last
      paragraphs are positions rather than relations, so they belong to the
      layout that places things, and `bl-layout` implements both: a box
      whose margins collapsed with its parent's top sits at the parent's own
      border edge, and one that did not sits where it would have been with a
      non-zero bottom border.
    - [ ] **Zero-height line boxes.** §9.4.2 says certain ones are ignored
      for this purpose, so `af-line-box` means "contains a line box that
      counts" and which ones count is a judgement made with the inline
      content in hand.
  - [x] **Self-collapsing blocks** — answered by P3.5b's `aj-through`, which
    implements §8.3.1's recursive rule rather than its fourth pair: a box
    collapses through itself when its `min-height` is zero, it has no top or
    bottom border or padding, its height is zero or `auto`, it contains no
    line box, and all of its in-flow children collapse through.

    WHAT REMAINS IS THE CONSEQUENCE, not the predicate. §8.3.1's last
    paragraphs say where such a box's top border edge sits — the same as its
    parent's when its margins collapsed with the parent's top, and otherwise
    where it would have been with a non-zero bottom border — and that is a
    position, so it belongs to block layout below.
  - [x] **Resolving the inline size** — `kin/sizing.kin`, `bb sizing` —
    3945 of 3945. CSS 2.1 §10.3.3's equality and its five rules, in the
    order the spec states them. See D270, D271.

    ONE FUNCTION, THREE ANSWERS, chosen by a `which` argument — the same
    shape `cs-avail` takes for its axis — because three implementations of
    an ORDERED rule set is three places for the order to drift. The equality
    §10.3.3 opens with is checked as a property over the whole input space
    rather than in cases: 3456 of the checks are that one statement.
    - [ ] **`min-width` and `max-width`** (§10.4). An `auto` size can come
      out negative here and is deliberately not floored, because §10.3.3
      does not floor it — `min-width`, initial value 0, does.
    - [ ] **Percentages**, which resolve against the containing block's
      inline size — an argument here, so the resolution belongs to whoever
      turns a computed value into a used one.
    - [ ] **Floats and replaced elements** (§10.3.4, §10.3.5). A float's
      `auto` margins are zero and its `auto` size is shrink-to-fit, which
      needs min-content and max-content. A replaced element's size comes
      from its intrinsic dimensions and then these rules apply to its
      margins, so this is already half of that algorithm.
  - [x] **Block layout itself** — `kin/blocklayout.kin`, `bb blocklayout` —
    104 of 104. The walk that carries a strut down, asks `nome.adjoin` which
    margins collapse, places each child, and answers a fragment. THE FIRST
    THING IN NOME THAT LAYS SOMETHING OUT. See D273, D274.

    The part that was missing turned out to be the ESCAPING MARGIN: a box's
    top margin may collapse with its first child's and end up above the
    box's own border edge, so its caller has to know what came out. That is
    not a fragment field — a fragment holds what PAINT needs — so it lives
    in a third arena of layout's own, one row per fragment.
    - [ ] **The BFC block offset and its late resolution**, including the
      speculative re-layout ALGORITHMS.md §2.1 calls unavoidable. `st-copy`
      exists for it and `st-empty` is the question it turns on; it needs a
      layout to speculate.
    - [x] **Where a collapsed-through box's top border edge sits** — both of
      §8.3.1's last two paragraphs, implemented and checked. The positions
      of collapsed-through elements affect only the layout of their own
      descendants, which is why they are placed at all.
  - [ ] **Quirks-mode margin collapsing.** LayoutNG's strut carries extra
    fields for it. nome has no quirks mode for margins, and a field nothing
    writes is a field that can disagree with itself.
- [~] **P3.6 — Text segmentation** (UAX #29) and Unicode tables in kin.
  - [x] **Grapheme cluster boundaries** — `kin/graphemes.kin`,
    `kin/gbtable.kin`, `bb graphemes` — 3972 of 3972, including all 853 of
    Unicode's own conformance cases. Unicode 18.0.0, vendored with sha256s.
    See D277, D278.

    THE CORPUS IS UNICODE'S OWN: `GraphemeBreakTest.txt` was written by the
    people who wrote the rules and contains the cases they knew were hard.
    It caught GB9c being written in its Unicode 15.1 form.
  - [x] **Word boundaries** — `kin/words.kin`, `kin/wbtable.kin`,
    `bb words` — 10484 of 10484, including all 1944 of Unicode's own
    conformance cases, passing on the first run. See D280.

    WB4 IS WHY THIS IS NOT THE GRAPHEME ALGORITHM AGAIN: `X (Extend |
    Format | ZWJ)* -> X` is not a break rule, it says every later rule sees
    a stream with those removed. So the rules read the adjacent
    NON-IGNORABLE code points, and several look two of those away in either
    direction.
  - [ ] **Sentence boundaries**, which nothing in CSS asks for. Named so the
    omission is deliberate rather than forgotten.
  - [~] **A shared Unicode table discipline.** Two tables now, and they
    share the REPRESENTATION and the GENERATOR's shape — `first, last,
    class`, stride 3, `Other` as class 0, combinations listed and not
    derived, and the generator refusing one it does not know.

    THE LOOKUP CANNOT BE SHARED, and that is a kin fact rather than a
    choice: a `defdata` accessor is inlined at its call site rather than
    emitted as a function, so nothing outside `nome.wbtable` can be handed
    the table to search. See D281.
    - [x] **Factored** when the third table arrived — `kin/scripts/ucd.py`.
      Bidi was the third, and the grapheme and word generators were rewritten
      on it with their tables byte-identical, which is what says the
      extraction changed nothing.
    - [ ] **Carry the table's OWN checks forward**, not just its shape: both
      ends of the range table reachable, and a code point outside Unicode
      answering the default. `bb graphemes` found that gap, fixed it, wrote
      it up as D279 — and `bb words` shipped with the same gap anyway,
      because the lesson lived in the first gate's checks rather than
      anywhere the second would inherit it. See D282.
- [x] **P3.7 — Bidi** (UAX #9) — `kin/bidi.kin`, `kin/bctable.kin`,
  `kin/bptable.kin`, `bb bidi` — **4,043,829 of 4,043,829**. 1,815,603 of
  them are Unicode's own conformance data (770241 cases from `BidiTest.txt`
  and 91707 from `BidiCharacterTest.txt`); the rest are the two TABLES,
  checked against the UCD files they were generated from for every one of
  the 1114112 code points. Twenty-two mutations, one survivor, and it is an
  equivalent mutant with the invariant that makes it so under test.
  See D283, D284, D285, D286.

  The largest algorithm in nome and the one with the most conformance data
  behind it. Six phases: P2/P3, X1–X10, W1–W7, N0–N2, I1/I2, L1/L2.
  EVERYTHING AFTER X RUNS INSIDE AN ISOLATING RUN SEQUENCE, which is the
  structural fact a reader most often misses.
  - [ ] **L3 and L4** — combining marks joined to their bases, and
    mirroring. Both are glyph choices rather than level ones, so they belong
    with the shaper; L3 is explicitly optional in UAX #9 and L4 needs
    `Bidi_Mirroring_Glyph`.
  - [ ] **P1, paragraph splitting.** `bd-resolve` takes one paragraph and X8
    resets at a B within it; whoever divides the text owns P1.
  - [ ] **The higher-level protocol.** UAX #9 allows one in place of P2/P3,
    and CSS `direction` and `unicode-bidi` are it — so block layout will
    pass the paragraph level in rather than have it inferred.
- [x] **P3.8a — Script itemization** (UAX #24) — `kin/script.kin`,
  `kin/sctable.kin`, `bb script` — **3,342,444 of 3,342,444**: three tables
  against the UCD files they came from for every one of the 1114112 code
  points, and 107 run cases. Twenty-four mutations, none survived — six did
  at first, and every one of them was a rule Chromium's own suite does not
  exercise rather than an equivalent mutant. See D288, D289, D290.

  UAX #24 GIVES NO ALGORITHM. It defines Script and Script_Extensions and then
  says only that a program must resolve Common and Inherited "based on the
  context of the surrounding characters" and that paired punctuation "belongs
  to the enclosing or outer level". There is no conformance file and nothing
  to be conformant to, so the procedure is Blink's, ported rule for rule, and
  its own tests are the corpus.
  - [ ] **The fast path**, deliberately not ported: a per-script bitmap of
    code points that cannot end a run, so long stretches of one script skip
    the set arithmetic. Blink's own comment says it cannot change an answer.
    Worth revisiting with a benchmark, not before.
- [x] **P3.8d — Normalization** (UAX #15) — `kin/normalize.kin`,
  `kin/nztable.kin`, `bb normalize` — **2,613,407 of 2,613,407**: the three
  tables compared row for row against a second parse of the UCD, every line of
  Unicode's own `NormalizationTest.txt` with its twenty equalities each, and
  the Part 1 rule over the other 1094910 code points. Nineteen mutations, one
  survivor, and it is an equivalent mutant with the invariant that makes it so
  under test. See D293, D294.

  IT WAS NOT ON THE ROADMAP and it is a prerequisite for P3.9: HarfBuzz
  normalizes the buffer before it applies a single lookup, so `e` followed by
  U+0301 shapes as the one glyph `eacute`. Shaping parity is normalization
  parity.
- [ ] **P3.8b — Font fallback from the closure.** The other half of
  itemization: a run also ends where no face covers the next character.
  Blocked on the font set closure (SPEC §2.1), which P2.21 leaves unbuilt.
- [~] **P3.9 — Shaping** (from P1.3), with paragraph-level caching. The spike
  answered "does shaping port"; this is the shaper. `hb-shape` is the oracle
  and `test/fonts/LiberationSansBold.ttf` is the font, which between them
  cover more than they look: GSUB lookup types 4 and 6, and GPOS 1, 2, 4
  (mark-to-base), 6 (mark-to-mark) and 8 (chaining), with GDEF beside them.
  - [x] **P3.9a — the buffer, the plan and the glyphs.** `kin/shape.kin`,
    `kin/igtable.kin`, `bb shape`. See D295, D296.
    - [x] **Normalization is font-aware and is not NFC.** HarfBuzz decomposes
      only what the font has no glyph for and recomposes only what it has one
      for. `nome.normalize` (P3.8d) is the substrate rather than the answer.
    - [x] **The combining class a shaper sorts by is not Unicode's.**
      HarfBuzz permutes the fixed-position classes -- Hebrew into the SBL
      manual's order, and Arabic, Syriac, Telugu, Thai, Lao and Tibetan
      likewise -- and canonical ordering separates a shin from its dot, so
      the font's `ccmp` never sees them together.
    - [x] **A default-ignorable character is hidden behind the space glyph**,
      not drawn and not removed, so the glyph count still matches the text.
    - [ ] **A subset font, so the font-aware half can be tested.** Liberation
      Sans has every composite Unicode can form in the scripts it covers, so
      two mutations that break the font test survive. P3.9c.
  - [x] **P3.9b — GPOS, and the positions with it.** Types 1, 2, 4
    (mark-to-base), 6 (mark-to-mark), 8 (chaining) and 9 (extension), with
    GDEF's glyph classes and mark attachment classes behind the lookup flags.
    See D297.
    - [x] **A mark has no advance whatever `hmtx` says**, and Liberation
      gives one Hebrew point 682 units of it.
    - [x] **The attachment offsets are summed at the END**, in ascending
      order, so a mark on a mark on a base inherits both -- and the advances
      in between come off the total, on the side the direction says.
    - [x] **Clusters**, which are P3.9c's first half. See D298.
  - [x] **P3.9c — clusters, a subset font, and the rest of the lookup
    types.** `bb shape` — **1,115,094 of 1,115,094**: both columns of the
    shaper's property table against the UCD for every code point, and 949
    cases whose glyphs, CLUSTERS, advances and offsets must all match
    `hb-shape`, five numbers a glyph. Fifty-eight mutations, seven survivors,
    every one a limit of the fonts rather than a bug.
    - [x] **Clusters.** A mark joins the cluster of the character before it,
      the zero-width joiner joins what it sits between and no other format
      character does, and merging a range grows it forwards over anything
      that already shared the last cluster in it. See D298.
    - [x] **A subset font**, `test/fonts/SubsetLatin.ttf`, built by
      `kin/scripts/subset`. It keeps ASCII, a handful of marks and EXACTLY
      ONE precomposed letter, so `e + U+0301` composes, `a + U+0300` does
      not, `U+00E0` decomposes and `U+05D0` is glyph 0 -- four rules, four
      answers, where the parent font gives one. The two mutations D296 named
      are now caught. See D299.
    - [x] **GSUB 1, 2, 3, 5 and 8 and GPOS 3, 5 and 7** -- every lookup
      type, and every subtable format the corpus fonts contain. The font that
      uses them is BUILT, because every real one that does is either
      proprietary or Arabic. See D300.
    - [ ] **The class-based context formats** (GSUB 5.1, 5.2, 6.2 and
      GPOS 7.1, 7.2, 8.2). No corpus font has one, and the gate now asserts
      that -- so the day one arrives it is a failure rather than a silent
      wrong answer.
  - [~] **P3.9d — the complex shapers**, which were not on this roadmap and
    had to be. A document engine cannot claim Chromium parity without them,
    and the fonts that use the rarer lookup types are exactly the fonts that
    need them, which is how it was noticed (D300).
    - [x] **Arabic, and the plan shape it needed.** `kin/jntable.kin`,
      `kin/scripts/joining.py`, `test/fonts/NotoSansArabicSubset.ttf`,
      `test/fonts/JoinOrderArabic.ttf`. `bb shape` — **1,115,164 of
      1,115,164** over 1019 cases and five fonts. A plan stopped being a list
      of lookups and became a list of (STAGE, LOOKUP, MASK): the mask is which
      glyphs a lookup may touch, the stage is a barrier, and for every other
      script every mask is 1 and nothing moved. Ten mutations on top of the
      shaper's forty-five, one surviving. See D301, D302.
    - [ ] **Syriac**, which the state machine already has the two columns for
      -- ALAPH and DALATH RISH -- but whose feature set (`fin2`, `fin3`,
      `med2`, `stch`) nothing exercises. It wants a Syriac font. It would also
      close the one surviving Arabic mutation (A7, the seven joining features
      share one stage): Noto's joining features never feed each other, so the
      pauses between them are unfalsifiable against it.
    - [ ] **The Arabic mark reordering.** HarfBuzz moves a shadda in front of
      a vowel before positioning; nothing in the corpus has both yet.
    - [ ] **The Indic and USE shapers**, which need syllable segmentation and
      reordering on top of masks and stages -- a bigger piece than Arabic and
      the one that decides whether Devanagari, Bengali, Tamil, Khmer and Thai
      set at all.
  - [~] **P3.9e — paragraph-level caching.** Shape once, slice per line. SPEC
    §2's text bullet now says so — it did not before, and the roadmap cited §7,
    which is about determinism and says nothing about lines (D303).
    - [x] **The unsafe-to-break flag**, which is what makes a slice legal: a
      kern, a ligature or a joining form that spans a boundary means the two
      halves reshaped are not the whole. HarfBuzz reports it per glyph
      (`hb-shape --show-flags`, `#1`) and nome now agrees on all 1019 cases —
      six numbers a glyph rather than five. A boundary is between CLUSTERS,
      not between glyphs, which is most of the difficulty. See D304.
    - [x] **The slice itself**: `sh-cut-safe`, `sh-slice-first`,
      `sh-slice-last`, `sh-slice-width`. **785 safe cuts are taken** — both
      halves shaped and compared with the slice — against 1164 the flag held
      back. `bb shape` — **1,116,734 of 1,116,734**.
    - [ ] **The cache itself**: a shaped paragraph held across lines, keyed by
      (text, font, features, script, language). The pieces above are what it
      would store and slice; the storage wants the `Projection` caching unit
      (SPEC §13.6) rather than a shaper-local map, so it waits for P3.18.
- [x] **P3.10a — Line breaking** (UAX #14) — `kin/linebreak.kin`,
  `kin/lbtable.kin`, `bb linebreak` — **1,133,464 of 1,133,464**: the table
  against the UCD for every one of the 1114112 code points, all 19346 cases of
  Unicode's own `LineBreakTest.txt`, and four of nome's own. Thirty
  mutations, none survived. See D291, D292.

  What it produces is BREAK OPPORTUNITIES, not lines -- choosing among them is
  line layout's, because only line layout knows the width. LB1 to LB8a read
  the raw classes; LB9 collapses a combining mark onto its base and LB10 makes
  an orphaned one a letter; LB11 to LB31 see the collapsed stream. The order
  is the algorithm.
  - [ ] **CSS tailoring**: `line-break: loose | normal | strict`,
    `word-break`, `overflow-wrap`, `hyphens`. The seam is already there -- the
    table holds the UNRESOLVED class, so LB1's fold of AI, SG, XX, SA and CJ
    happens at runtime and `line-break: loose` can make CJ an ID rather than
    an NS. P3.10b, and it wants the computed values it tailors from.
- [~] **P3.11 — Line layout**: baselines, `vertical-align`, atomic inlines,
  `text-align` including justification.

  DONE TO THE EDGE OF WHAT EXISTS, like P3.5 before it. Three modules, two
  gates, and every remaining sub-item is parked on something a later phase
  supplies: the computed values for the tailoring properties, inline-block
  layout for an atomic inline's baseline, and an inline box TREE for the
  aligned subtree that `top` and `bottom` walk. Nothing here waits on itself.
  - [x] **P3.11a — choosing among the break opportunities.** `kin/lines.kin`,
    `bb lines` — **73 of 73** over 17 paragraphs, nine mutations, none
    surviving. UAX #14 says where a line
    MAY break and knows nothing about width; this adds the width and nothing
    else, which is why it could not live in `nome.linebreak`. Greedy first
    fit, because that is what a browser does; Knuth–Plass total fit sets
    better paragraphs and disagrees with a browser on nearly every one of
    them, so ALGORITHMS.md §2.2 keeps it as an opt-in mode. A trailing space
    hangs (CSS Text §6.2) and a line feed is consumed by the break it forced.
    See D306, D307.
    - [ ] **The CSS tailoring that changes the opportunities** —
      `overflow-wrap: break-word` and `word-break: break-all` turn a word
      longer than the column from an overflow into a break. That is P3.10b's
      table tailoring, and it wants the computed values.
    - [x] **P3.11b — `text-align`**, where a line's width becomes a
      position. `ln-offset` for start, end and center — measured from the
      column's START edge, so the answer is logical and the direction is not
      a parameter — and `ln-opportunities` and `ln-expansion` for `justify`,
      which is not a position at all but a stretch. **A justified line
      reaches the far margin exactly**: the remainder of the division is
      given away in whole units rather than dropped, which SPEC §7's
      determinism asks for and the gate checks as a sum. `bb lines` — **322
      of 322** over 20 paragraphs, ten mutations, none surviving. See D309.
    - [ ] **`text-align-last` and `text-justify`**, which decide whether the
      last line of a paragraph is justified and what a justified line
      stretches at in a script that does not put spaces between words —
      inter-character for CJK, kashida for Arabic. Both want the computed
      values, and the second wants the script itemization P3.8a already has.
    - [x] **P3.11c — the line box itself.** `kin/linebox.kin`,
      `bb linebox` — **104 of 104** over 18 line boxes, thirteen mutations,
      none surviving. CSS 2.1 §10.8 with the chapter vendored at
      `test/linebox/css2-visudet.html`: the leading and its two halves, the
      strut, all nine `vertical-align` values, and the line box height, which
      is the distance from the uppermost top to the lowermost bottom and NOT
      the tallest box. See D310.
      - [ ] **Atomic inlines** — a replaced element or an inline-block
        contributes its MARGIN box and its own baseline, which is its last
        line box's unless `overflow` is not `visible`. The arithmetic here
        takes it as an (ascent, descent) pair already; what is missing is the
        part that computes the pair, and that wants inline-block layout.
      - [ ] **The aligned subtree.** `top` and `bottom` align the bounds of a
        box AND its non-top/bottom descendants, which is a tree walk this
        module does not have a tree for. Flat lines are right until an inline
        box nests inside another one with a `vertical-align` of its own.
- [~] **P3.12 — Hyphenation.** Liang patterns. Not optional for narrow columns.
  `kin/hyphen.kin`, `kin/hyphtable.kin`, `bb hyphen` — **1077 of 1077** over
  359 words, with `pyphen` as the oracle, RUN over the same dictionary rather
  than transcribed. Ten mutations, one survivor, and the survivor was worth
  more than the nine: it said the caller's bounds check was load-bearing, and
  the bound now belongs to the read. See D311.
  - [ ] **The other languages.** The dictionary is `hyph_en_US.dic` and the
    reader folds case in ASCII, which is a lie for Turkish and for German.
    `nome.lu` has the general case; a second dictionary is what would make it
    necessary.
  - [ ] **Non-standard hyphenation** — the `/` patterns, where breaking
    changes the letters (German `ck` becoming `k-k` before the 1996 reform,
    Hungarian `ssz` becoming `sz-sz`). The generator refuses them loudly
    rather than dropping them, and `hyph_en_US.dic` has none.
  - [ ] **`hyphens: manual`** and U+00AD, which is a break opportunity the
    author put there rather than one the patterns found. UAX #14 already
    classes the soft hyphen as BA and `nome.shape` already hides it; what is
    missing is the property that says to use it and not the patterns.
  - [ ] **Hyphenating the line breaker's candidates**, which is where this
    becomes visible: `nome.lines` asks for break opportunities and the
    hyphenator supplies more of them, at a cost (a hyphen's own width) that
    the fit loop has to add to the line it ends.
- [~] **P3.13 — Floats and exclusion space.** `kin/floats.kin`, `bb floats` —
  **510 of 510** over 15 containers, ten mutations, none surviving, with CSS
  2.1 §9.5 vendored at
  `test/floats/css2-visuren.html`. The section is two ordering rules and seven
  legality rules; the module implements the ordering and the gate checks the
  seven as assertions over every placement, which is the division `bb adjoin`
  makes for §8.3.1. See D312.
  - [ ] **Floats in the line breaker.** `nome.lines` measures against a fixed
    available width; with floats the width depends on the block offset, which
    the fit loop has to ask for line by line. That is the join between P3.11a
    and this, and it wants the line's height before the line exists.
  - [ ] **`clear` in block layout.** `fl-clear` answers where a cleared box
    may begin; `bl-layout` is what has to ask it, and that is a change to the
    block layout that already exists rather than to this module.
  - [ ] **The speculative BFC offset.** A block formatting context that would
    overlap a float is moved past it, which P3.5 parked as needing floats.
    The question this module can now answer is `is the band at this offset
    wide enough`; what is missing is the caller that asks it twice.
  - [ ] **Exclusions proper** (css-round-display, `shape-outside`), where the
    excluded area is not a rectangle. The band API is the seam: a shape
    answers the same two questions per block offset, and nothing above cares
    which kind of exclusion answered.
- [~] **P3.14 — Fragmentation** (from P1.1): break classes, forced breaks,
  `avoid`, orphans and widows, monolithic content, break propagation.
  - [x] **P3.14a — the breaking rules.** `kin/breaks.kin`, `bb breaks` —
    **53,256 of 53,256**, EXHAUSTIVE over the value space rather than a
    corpus: the module has no state, so every combination of two break values,
    a `break-inside`, a fragmentainer kind and a relaxation level is checked
    against a second implementation written from the specification's
    sentences. Ten mutations, none surviving, and none of them needed a new
    case -- which is what an exhaustive gate buys. css-break-3 vendored at
    `test/breaks/css-break-3.html`. See D313.
  - [x] **P3.14b — the backtracking.** `kin/earlybreak.kin`, `bb earlybreak`
    — **81 of 81** over 20 retreats, plus an EXHAUSTIVE monotonicity sweep of
    the ladder. It answers which candidates are legal and which to retreat
    to, which is what Chromium's early-break search needs and not the search
    itself. AND IT NEEDS NO APPEAL ENUM: css-break-3 §4 already orders the
    ways a break can be bad, normatively, as a ladder of rules to drop, and
    `nome.breaks` has taken that ladder as a parameter since P3.14a. The two
    orderings agree, which is worth knowing about Chromium's enum rather than
    about this module. Twelve mutations, none surviving. See D328.
  - [x] **Break propagation.** `kin/breakprop.kin`, `bb breakprop` — **60 of
    60** over 15 trees. css-break-3 §3.1.1: breaks are only allowed BETWEEN
    SIBLINGS, so a value on a first or last in-flow child travels outward
    until it reaches a gap, and stops before it breaks through the nearest
    matching fragmentation context. THE STOP RULE IS ABOUT THE VALUE'S OWN
    KIND and not about what it could break through, since `bk-forces` makes
    a page break a column break too. Twelve mutations, one surviving and
    equivalent. See D329.
  - [x] **Nested fragmentation contexts.** `pc-nested` in `kin/pagecol.kin`,
    `bb pagecol` — **118 of 118**, 10 of the cases nested. The caller that
    asks twice is here: a block's BREAK VALUE rather than a flag, asked once
    with the inner kind to get the flag the columns are filled with and once
    with the outer kind to cap the page. `break-before: column` starts a
    column; `break-before: page` ends the page and takes the row of columns
    with it. Deeper nesting is the same function with the pair moved out a
    level, which is why they are parameters. Ten mutations, one
    non-terminating and two equivalent with proofs. See D330.
  - [~] **Flex and grid fragmentation**, which SPEC §13.3 calls the largest
    unknown in the project.
    - [x] **The rules that ARE defined.** `kin/linefrag.kin`, `bb linefrag` —
      **60 of 60** over 12 containers and 9 sums. Both specs say the exact
      LAYOUT is undefined and then give normative rules anyway: eight for
      flex, five for grid, nearly the same rules. Break values travel item →
      LINE → container; Class A between siblings and Class C at the content
      edges; the next fragment's room is reduced by what earlier ones spent
      and clamped at zero; a first fragment that is not at the top of a page
      and holds nothing that fits moves whole. THIS IS THE RULE §3.1.1
      DEFERRED TO when it exempted layout modes that reorder. Fourteen
      mutations, none surviving. See D331.
    - [ ] **The layout.** How a fragmented container's tracks resize, which
      css-grid-2 §13.1 sketches in a section calling itself non-normative and
      "a rough draft" that "still needs to be severely cross-checked with the
      CSS-FLEXBOX-1 algorithm". A written decision against observed behaviour
      per SPEC §13.3 — and now the only thing left unmade in this area.
- [~] **P3.15 — `@page`**, page selectors, named pages, the 16 margin boxes and
  their sizing algorithm.
  - [x] **P3.15a — the margin box sizing algorithm.** `kin/pagebox.kin`,
    `bb pagebox` — **65 of 65** over 13 page edges, ten mutations, none
    surviving. css-page-3 §5.3.2 vendored at
    `test/pagebox/css-page-3.html`: three boxes share an edge, the middle one
    is centred by being resolved against an imaginary box twice the larger of
    its neighbours, and the space goes to the sides by max-content, by the
    difference between max and min, or by min-content, in that order. Sixteen
    boxes, one algorithm, eight runs of it. See D314.
    - [x] **`min-width` and `max-width`** (§5.3.2.3). `bb pagebox` —
      **117 of 117** over 23 page edges, fourteen mutations and four
      surviving, all equivalent. IT IS A LADDER AND NOT A CLAMP: the three
      boxes share one edge, so a box held back by its ceiling leaves space
      the other two are entitled to, and they only get it if the whole
      distribution runs again with that box's width FIXED. And the second
      pass feeds the third — `the rules above` in the third sentence
      includes the second — so a box pinned to its `max-width` stays
      pinned while the `min-width` pass runs. See D377.
    - [x] **The fixed dimension** (§5.3.3) **and with it the corner
      boxes.** `bb pagebox` — **162 of 162** over 23 page edges and 15
      fixed dimensions, fifteen more mutations and one surviving, which is
      equivalent. A CORNER BOX IS NOTHING BUT THE EQUALITY, TWICE: §5.3.1
      makes its containing block the intersection of the two margins that
      meet there, so it has two fixed dimensions and no variable one. THE
      FIVE RUNGS ARE IN ORDER and rungs four and five are ALTERNATIVES —
      the test that tells them apart is whether the size is auto, which
      rung four then stops it being, so writing them as two tests makes
      both fire. The corpus caught that on its first run. See D378.
  - [x] **The page selectors** — `:first`, `:left`, `:right`, `:blank`, and
    named pages. `kin/pagesel.kin`, `bb pagesel` — **158 of 158** over 43
    preludes, twenty-five mutations and two surviving, both equivalent.
    css-page-3 §4.2 to §4.4. THE TYPE NAME IS CASE-SENSITIVE AND THE
    PSEUDO-CLASSES ARE NOT, two sentences apart. `:blank` COUNTS WITH
    `:first` and not with the other spread pseudo-class, which is the whole
    of §4.2.3's example. And `auto` IS A NAME THAT NEVER MATCHES — not an
    error and not a wildcard. See D379.
    - [ ] **What the used margins then are.** This says which rules match
      and how they rank; applying them is the page context's cascade, and
      the cascade wants a page box to apply them to.
  - [x] **The page box itself** — `size`, the page area, and the margins
    that the sixteen boxes live in. `kin/pagesize.kin`, `bb pagesize` —
    **107 of 107**, twenty-four mutations and two surviving, both
    equivalent. css-page-3 §3 and §7.1. `size` IS THE CONTAINING BLOCK AND
    NOT THE PAGE BOX, and the page box's own width and margins resolve
    against it `exactly as for a non-replaced block element in normal
    flow` — with ONE RUNG REVERSED: an over-constrained element loses a
    margin and an over-constrained page MOVES THE SHEET, which is why the
    answer carries four numbers and not three. See D380.
    - [ ] **Parsing the `size` value.** The grammar is
      `<length>{1,2} | auto | [ <page-size> || [portrait | landscape] ]`
      and `values in units of em and ex refer to the page context's font`,
      so it wants the value layer and a page context to resolve against.
      This module holds the ten media names and the geometry; the grammar
      belongs with `nome.cssvalues`.
    - [ ] **`page-orientation`, `marks` and `bleed`** (§7.1.2, §7.2,
      §7.3), which are about the sheet rather than the page box.
- [~] **P3.16 — `position: fixed`** as per-page content. CSS 2.1 §9.6.1:
  `in the case of ... print ... the box is rendered on EVERY PAGE, and is
  fixed with respect to the page box`. Two things, and only the second is
  about pages: the containing block is the page area (`nome.pagesize`
  answers it now), and the box repeats.
  - [x] **The two ladders** — CSS 2.1 §10.3.7 and §10.6.4.
    `kin/positioned.kin`, `bb positioned` — **159 of 159** over 24 inline
    and 14 block boxes, twenty-six mutations and none surviving. A module
    of its own because `position: absolute` needs the same arithmetic and
    writing it twice would be two places for the six rules to be counted
    wrongly. THE TWO AXES ARE NOT THE SAME LADDER: the inline one shrinks
    to fit and the block one takes the content height; an over-constrained
    inline box ignores `right` (or `left` when the containing block is
    right-to-left) and a block box ALWAYS ignores `bottom`; and two auto
    inline margins that would come out negative are not split while two
    auto block margins are. See D381.
  - [ ] **The page half**, which is the part that is actually about pages:
    the containing block of a fixed box in paged media is the page area
    (`nome.pagesize` answers it), and the box is drawn on EVERY page. That
    wants a fragment tree to repeat into, which is P3.14's.
- [~] **P3.17 — Counters**, `@counter-style`, page counters.
  - [x] **P3.17a — the counter styles.** `kin/counterstyle.kin`,
    `bb counterstyle` — **10,223 of 10,223** over 12 styles and 74 values,
    ten mutations, none surviving. css-counter-styles-3 §3 vendored at
    `test/counters/css-counter-styles-3.html`: six systems that are six
    different numbering ideas, and a style that cannot represent a value says
    so rather than inventing one. `decimal` is checked against the language's
    own integer formatting over 10,001 values, which is the one oracle here
    that did not come from reading the same paragraph twice. See D315.
    - [x] **The decorations** — `pad`, `range` and `fallback`, in
      `kin/counterstyle.kin`, `bb counterstyle` — **10,292 of 10,292**, the
      new part being 19 sums, 7 range lists and 8 fallback chains.
      §§3.5–3.7. `prefix` and `suffix` are concatenation and are not here;
      what is worth saying about them is the ORDER, which §3.9 fixes and a
      reader guesses wrong — the negative sign goes INSIDE them, so `(-5)`
      and never `-(5)`. See D332.
      - [x] **`extends`** — §3.1.7, in `kin/counterstyle.kin` —
        **10,339 of 10,339**, the new part being 10 extends tables. A CYCLE
        HERE IS AN ERROR AND `fallback`'S IS NOT, two sections apart in one
        specification, because `extends` is resolved once when the rules are
        read while `fallback` is walked per value. Ten mutations, none
        surviving. See D333.
    - [x] **The predefined styles.**
      - [x] **§6's forty-four and §7.1's five.** `kin/csdefs.kin`, generated
        by `kin/scripts/predefined.py`; `bb csdefs` — **52 of 52** over 49
        styles, 838 symbols, 2100 formatted values and §7.1's own 50 worked
        examples, and `bb tables` regenerates it. THE SPECIFICATION WRITES
        EVERY SYMBOL TWICE, as CSS escapes and as a comment listing the
        characters, so the generator asserts the two agree — D244's second
        program, found inside the source. `Complex` in §7's title means `not
        in §6's list`: the Japanese and Korean longhand styles are plain
        `additive` rules. See D335.
      - [x] **The genuinely algorithmic ones.**
        - [x] **The four Chinese longhand styles.** `kin/cjknum.kin`,
          `bb cjknum` — §7.1.3's five steps, checked against the
          specification's own answers in both shapes it gives them: §7.1's
          table of ten worked values a style, and §7.1.3's list of the FIRST
          120 VALUES of `simp-chinese-informal` in full. Plus three
          invariants over every value in range. `cjk-ideographic` is an alias
          for `trad-chinese-informal` and not a fifth style. Fourteen
          mutations, one surviving and unreachable within the specified
          range. See D336.
        - [x] **`ethiopic-numeric`** (§7.2). `kin/ethiopic.kin`,
          `bb ethiopic` — 18 corpus values, both of the specification's
          worked examples that fit in an i32 counter, and 300,000 values
          against a second implementation. ITS TWO SEPARATOR RULES DISAGREE
          ON PURPOSE: step 6 spares a zero group and step 7 does not, which
          is why 100000092 is ፼፼፺፪. The third worked example, 780100000092,
          needs a counter past i32 and the gate REPORTS that it skipped it.
          Fourteen mutations, one surviving and equivalent. See D337.
      - [x] **The two with no symbols.** `cs-disclosure` in
        `kin/counterstyle.kin`. §6 leaves `disclosure-open` and
        `disclosure-closed` to the user agent (`must be suitable`, `might
        use`) and makes closed DIRECTION-SENSITIVE, so they cannot come out
        of a table generated from the specification. THE DECISION IS TAKEN
        IN KIN AND NOT LEFT TO THE HOST — four host layers choosing would be
        four chances to choose differently for a question with one answer.
        See D338.
  - [x] **P3.17b — the counters themselves**: `counter-reset`,
    `counter-increment`, `counter-set`, and the scope rules that decide which
    counter a `counter()` refers to. `kin/counters.kin`, `bb counters` —
    **198 of 198** over 9 documents. css-lists-3 §4.4 vendored at
    `test/counters/css-lists-3.html`, and its own worked examples are the
    first two cases. CSS 2.1 STATED THIS AS SCOPE AND css-lists-3 STATES IT
    AS AN ALGORITHM, and the two do not agree — see D316.
    - [x] **The implicit `list-item` counter** (§4.6) — `bb counters`
      **358 of 358** over 20 documents. Appended, BUT NOT
      UNCONDITIONALLY: an item naming the counter itself gets what it asked
      for, so `list-item 2` is two and not three, and `list-item 0` is the
      only way to turn it off. Naming a DIFFERENT counter does not suppress
      it — and since this module runs once per name, `has-increment` already
      means `mentions this counter`, so the two are told apart for free.
      Eight mutations, three surviving until the corpus grew the shape it
      was missing entirely: a list item with NO counter in scope. See D334.
  - [ ] **Page counters** — `counter(page)` and `counter(pages)`, which need
    the page model and cannot be resolved until the document is paginated:
    the total page count is not known while the pages are being made.
- [~] **P3.18 — The projection fixpoint** (from P1.2) with specified iteration
  order, a cap that errors, and a documented tie-break.
  - [x] **P3.18a — the tie-break, which P1.2 could not test.** `kin/settle.kin`,
    `bb settle` — **55 of 55**, ten mutations, eight caught and two
    equivalent ON PURPOSE: the round that closes a cycle holds a state that
    is already in it, so an off-by-one at that end cannot give a wrong
    answer. The spike found
    two of SPEC §2.2's three requirements and said plainly that its model
    could not oscillate, so the third had nothing to test. A general
    projection can: a running header that grows REMOVES a line. A cycle is an
    answer rather than an error -- the document is ambiguous, not runaway --
    and the winner is the smallest state in the cycle under a stated order,
    because the one property a tie-break must have is that THE ANSWER DOES
    NOT DEPEND ON WHERE THE CYCLE WAS NOTICED. See D317.
  - [ ] **The projection itself**, which is the loop this drives and does not
    exist yet: `project(document) -> document` over the whole pipeline. Every
    piece it iterates is being built; the loop is the last thing to write, not
    the first.
  - [ ] **What actually oscillates.** The suspects P1.2 named are footnotes
    and running headers. Until the projection exists there is nothing to
    watch, and a real oscillation found in a real document is worth a case
    here.

---

## Phase 4 — Projection: the other formatting contexts

- [~] **P4.1 — Flexbox**, including `min-*: auto` automatic minimum size.
  - [x] **P4.1a — resolving flexible lengths.** `kin/flexline.kin`,
    `bb flexline` — **48 of 48** over 16 lines, ten mutations: nine turn the
    gate red and the tenth makes the loop NON-TERMINATING, which is the
    specification's own note about freezing read backwards. css-flexbox-1 §9.7 vendored
    at `test/flex/css-flexbox-1.html`. IT IS A FREEZE LOOP AND NOT A
    DIVISION, because `min-width` can push an item off its proportional
    share; shrinking is weighted by the base size so that the same factor
    takes the same FRACTION from each item rather than the same number of
    pixels. The factors are in thousandths, this engine having no floats.
    See D318.
  - [x] **`min-*: auto`, the automatic minimum size** (§4.5).
    `kin/automin.kin`, `bb automin` — **16 of 16** over 15 items and 112,500
    swept shapes. REPLACED AND NON-REPLACED CONTENT DISAGREE about which
    suggestion to take — smaller for one and larger for the other — because
    an image scales when squeezed and a paragraph does not. And the two
    clamps run in opposite orders. The min-content size it starts from is
    still layout's to supply; this is everything §4.5 does with it. Twelve
    mutations, the twelfth of which deleted a line. See D339.
  - [x] **Collecting items into lines** (§9.3). `fx-collect` in
    `kin/flexline.kin`, `bb flexline` — **57 of 57**, 9 containers
    collected. IT IS `nome.fragmentainer`'S FILL and the specification is
    what says so: its parenthesis points at §10 for the forced breaks. What
    flex adds is `nowrap`, and that the comparison is `would not fit` rather
    than `would fill` — which is why a zero-sized item joins a line that is
    already exactly full. See D340.
  - [x] **The cross axis** — §9.4 and §9.6. `kin/flexcross.kin`,
    `bb flexcross` — **36 of 36** over 13 lines and 9 containers of lines.
    A LINE CAN BE TALLER THAN ITS TALLEST ITEM, because the baseline group
    is measured from the baseline OUTWARD in both directions and the two
    largest distances are summed. An auto cross margin takes an item out of
    that group and out of `align-self` both. See D341. Sixteen mutations,
    two survivors: the zero clamp was the initialiser's rule written twice
    and is gone, the definite-size guard says a different thing that the
    sentinel's sign happens to cover and stays. See D342. TWO OF THE SIX
    `align-content` VALUES ARE NOT SAFE: reading §8.2 beside §8.4 for the
    main axis found `ca-content-offset` returning zero for every value once
    the slack went negative, which is right for four of them and wrong for
    `flex-end` and `center`. Fixed, and the sweep no longer skips the
    overflow side. See D343.
  - [ ] **`visibility: collapse`** (§9.4 step 10) — a second layout round
    with strut sizes rather than arithmetic: `note the cross size of the
    line they're in as the item's strut size, and RESTART LAYOUT FROM THE
    BEGINNING`. Blocked on having a layout to restart, so it is not part of
    the cross axis above.
  - [x] **`justify-content`** and the main-axis free space (§9.5, values in
    §8.2). `kin/flexmain.kin`, `bb flexmain` — **21 of 21** over 20 cases
    and 3,420 swept shapes, seventeen mutations and no survivors. THE TWO
    STEPS RUN IN ORDER AND THE FIRST ONE WINS OUTRIGHT: an auto margin eats
    the free space, so `justify-content` has nothing left to distribute and
    no visible effect -- which is why `margin-left: auto` pushes a toolbar
    over and adding `justify-content: center` to it does nothing. And
    `OTHERWISE` covers zero, so an overflowing line collapses its auto
    margins and hands the negative space to the author's value. The same
    `safe` split as the cross axis. See D344.
- [x] **P4.2 — Grid placement**, sparse and dense. `kin/gridplace.kin`,
  `bb gridplace` — **60 of 60** over 15 grids. css-grid-2 §8.5 vendored at
  `test/grid/css-grid-2.html`: four passes and a cursor, written for
  `grid-auto-flow: row` because the specification says to swap the axes for
  `column` and a caller therefore transposes. A mutation found a real bug --
  STEP 2 HAS NO RIGHT-HAND EDGE, because step 3 counts what step 2 did -- and
  two others are a mutually-masking pair that is documented rather than
  deleted. See D319.
  - [x] **Named lines and areas**, and **negative line numbers** — the same
    question, and it has its own module. `kin/gridline.kin`, `bb gridline`
    — **33 of 33** over 32 cases and 6,209 swept, seventeen mutations and
    no survivors. css-grid-2 §8.3 and §8.3.1. THE NAMES BELONG TO THE
    CASCADE AND THE COUNTING BELONGS HERE: turning `foo` into a search for
    `foo-start` is string work, and what is left is arithmetic over a table
    of named lines. THE SEARCH CANNOT FAIL, because `all implicit grid
    lines are assumed to have that name`, so it runs off both ends of the
    explicit grid and no answer is `not found`. A SPAN MAY ONLY REACH THE
    IMPLICIT LINES ON THE SIDE IT TRAVELS TOWARDS, which the specification
    spends a worked example on. And §8.3.1's SWAP IS NOT THE SAME
    OPERATION AS ITS REMOVE -- a bug this module shipped with for an hour.
    See D345.
  - [ ] **`grid-auto-flow: column`**, which is this algorithm with the axes
    swapped: the transposition belongs to the caller and the caller does not
    exist yet.
- [~] **P4.3 — Grid track sizing** (from P1.5). `kin/gridtrack.kin`,
  `bb gridtrack` — **177 of 177** over 32 track lists, thirty-eight
  mutations across three passes, two equivalent. css-grid-2 §12.4 to §12.8 over a track list the caller supplies,
  where the spike left a hard-coded one. EVERY TRACK IS A PAIR OF SIZING
  FUNCTIONS, which is what keeps `minmax()` from doubling the algorithm, and
  the corpus caught two missing rules before any mutation did. See D320.
  - [x] **Items that span several tracks** (§12.5's second half, with
    §12.5.1 underneath it) — **128 of 128** over 24 track lists, eighteen
    mutations and two equivalent. The specification's own note says there
    is `NO SINGLE WAY to satisfy intrinsic sizing constraints when items
    span across multiple tracks` and that the algorithm `embodies a number
    of heuristics`, so it is transcribed and the gate's second opinion is a
    second transcription. Tracing the specification's `why does the
    infinitely growable flag exist?` example found THREE further defects in
    what was already committed: an `auto` minimum was taking the
    max-content contribution instead of the MINIMUM one, §12.5's last
    sentence was running in its first half where the spanning steps need
    the infinite growth limits left alone, and a track with no item of its
    own was being sized to zero rather than keeping an infinite limit. See
    D346.
    - [x] **Items spanning a FLEXIBLE track**, the step §12.5 puts straight
      after that one: `repeat the previous step instead considering
      (TOGETHER, rather than grouped by span size) all items that DO span a
      track with a flexible sizing function`, distributing only to the
      flexible tracks and BY FLEX RATIO rather than equally -- and where
      the factors sum to less than one, THAT PROPORTION by ratio and THE
      REST EQUALLY, because a factor below one is a track asking for less
      than a full share. THERE IS NO SPAN FLOOR OF TWO HERE: §12.5's first
      half is `for each track with an intrinsic track sizing function AND
      NOT A FLEXIBLE SIZING FUNCTION`, so an item inside a single `1fr`
      track has not been looked at by anything until this step -- which the
      module had wrong, sizing flexible tracks in the first half. Ten
      mutations, five surviving the first pass and FOUR OF THE FIVE gaps
      rather than equivalences. See D348.
  - [x] **Gutters** — `row-gap`, `column-gap` and the `gap` shorthand.
    `kin/gridgap.kin`, `bb gridgap` — **28 of 28** over 9 grids and 1,287
    swept, twelve mutations. css-grid-2 §11.1 is ONE SENTENCE AND A
    TRANSFORMATION: `each gutter is treated as AN EXTRA, EMPTY, FIXED-SIZE
    TRACK of the specified size, which is spanned by any grid items that
    span across its corresponding grid line`. So `nome.gridtrack` never
    learns about gaps -- n tracks become 2n-1, spans widen, and the answer
    is read back off the even positions. Three rules fall out for nothing,
    including that A SPANNING ITEM'S CONTRIBUTION IS PARTLY ABSORBED BY THE
    GUTTERS UNDER IT. See D351.
  - [ ] **Percentages and `fit-content()`**, which resolve against the
    container and so need it to be definite first.
  - [x] **The min-content and max-content CONSTRAINTS** a grid is sized
    under when its own size is intrinsic. `bb gridtrack` — **223 of 223**
    over 46 track lists, eighteen more mutations and none surviving.
    MAX-CONTENT IS `INFINITE` IN §12.6 AND `INDEFINITE` IN §12.7 and those
    are not the same word: infinite free space means every track reaches
    its growth limit, indefinite free space means the flex fraction is a
    MAXIMUM rather than a share. §12.8's stretch does not run under either
    constraint, because it wants `remaining positive, DEFINITE free
    space`. See D382.
- [~] **P4.4 — Subgrid.** `kin/subgrid.kin`, `bb subgrid` — **31 of 31**
  over 10 parents, eight mutations, none surviving. css-grid-2 §9: a
  subgridded axis has no track sizing functions of its own, so the module is
  a TRANSLATION from the subgrid's track numbering into the parent's, and the
  gate sizes the PARENT because that is the only place the answer is visible.
  Nesting is applying it twice, which is what the specification means by the
  edge margins accumulating. See D321.
  - [x] **Line names through a subgrid** (§9.4). `kin/subline.kin`,
    `bb subline` — **10 of 10** over 9 subgrids and 147 swept, twelve
    mutations, none surviving. TWO KINDS OF NAME AND THEY DO NOT TRAVEL THE
    SAME WAY: an EXPLICITLY-assigned name is carried across unchanged,
    while an area's IMPLICITLY-assigned names are RECOMPUTED from the part
    of the area the subgrid can see -- `the line name assignments of the
    subgrid might not always correspond exactly to the line name
    assignments of the parent grid`. TOUCHING AN AREA IS NOT OVERLAPPING
    IT, which the specification's own example turns on. See D353.
  - [ ] **A subgrid in one axis only**, which is the common case in practice
    and needs the two axes to be sized separately before it means anything.
  - [x] **The gutter difference** (§9.3's half-difference between the
    subgrid's gaps and its parent's) — **58 of 58** over 19 parents,
    eighteen mutations. IT IS THE COMPLEMENT OF THE EDGE LAYER, edge for
    edge: the subgrid's own edges take the margin-border-padding layer and
    every other side of every item faces a gutter and takes half the
    difference, so between them they cover each item's two sides exactly
    once. HALF, because `the subgrid's gutters will visually center-align
    with the parent grid's gutters` -- and THE TWO HALVES ARE NOT THE SAME
    HALF, the leading side taking the larger piece so the pair still adds
    up across every gutter. The item row also grew to the five cells
    `nome.gridtrack` now takes, and spans are clamped to the subgrid's own
    grid. See D349.
- [x] **P4.5 — Tables**: fixed and auto layout, spanning cells.
  - [x] **P4.5a — Fixed table layout.** `kin/tablefix.kin`, `bb tablefix` —
    **60 of 60** over 15 tables, twelve mutations, none surviving. CSS 2.1
    §17.5.2.1: three sources in order — a column element, then a cell in the
    FIRST ROW, then an equal share of what is left — and a table wider than
    its columns spreads the extra over them while columns wider than the table
    overflow it. The algorithm is named for what it refuses to look at, so
    later rows are not an input and there is nowhere to pass one. See D322.
  - [x] **P4.5b — Auto table layout.** `kin/tableauto.kin`, `bb tableauto` —
    **72 of 72** over 18 tables, fourteen mutations, one of them equivalent.
    CSS 2.1 §17.5.2.2 disowns itself three times over, so this is A DECISION
    AND NOT A READING per SPEC §13.3: a minimum and a maximum for every
    column, spanning cells flooring what they cross and widening it equally,
    SHRINK-TO-FIT for the used width because the prose's own sentence
    discards the containing block for any table without a caption, and the
    extra shared in proportion to how much room each column still wants. The
    remainder is one unit each rather than all of it to the first column, and
    that is a bound rather than a preference. See D323.
- [x] **P4.6 — `border-collapse` conflict resolution.** `kin/tableborder.kin`,
  `bb tableborder` — **128 of 128** over 25 edges, sixteen mutations, six
  surviving the first pass and all six the gate's fault rather than the
  module's. CSS 2.1 §17.6.2.1's four rules are ONE COMPARISON once the
  styles are numbered in the order the specification lists them, with `none`
  under and `hidden` over: rules 2 and 3 become the same `>`. Rules 1 and 2
  stop the comparison, which leaves two `hidden` candidates incomparable and
  makes the answer depend on arrival order, so both fall through when the two
  sides are the same kind and `bc-beats` is a total order. See D324.
- [x] **P4.7 — Repeating table headers and footers across pages.**
  `kin/tablepage.kin`, `bb tablepage` — **112 of 112** over 14 tables. CSS 2.1
  says only that a print user agent MAY repeat them, twice, with no
  algorithm, so this is a written decision per SPEC §13.3: the frame comes off
  EVERY page, a row is atomic, every fragment takes at least one row even
  where it overflows, and a forced break from `nome.breaks` starts a
  fragment. Twelve mutations, none surviving — and the twelfth could not be
  run the usual way, because removing the progress guarantee makes
  `tp-fragments` allocate without bound rather than merely spin. See D325.
- [x] **P4.8 — Multi-column.** `kin/multicol.kin`, `bb multicol` — **62 of
  62** over 10 containers and 8 balanced flows. css-multicol-1 §3.4 is
  eleven numbered lines and is transcribed; §7's balancing is a `should` and
  a sentence, so it is a written decision per SPEC §13.3: the balanced height
  is the SMALLEST at which the content still fits in the columns it is
  allowed, never shorter than the tallest block, found by halving the
  interval rather than iterating. Twelve mutations, one surviving and
  equivalent. See D326.
  - [x] **`kin/fragmentainer.kin`, `bb fragmentainer`** — **84 of 84** over
    14 flows. Extracted from `nome.tablepage` when this item needed the same
    loop: css-break-3 calls a page box and a column box both a
    FRAGMENTAINER, and what happens inside them is the same thing.
- [x] **P4.9 — Nested fragmentation contexts — columns inside pages.**
  `kin/pagecol.kin`, `bb pagecol` — **78 of 78** over 13 containers.
  css-multicol-1 §8.2 moves the columns that do not fit to the next page, so
  a multicol container in a paged context is a row of columns PER PAGE; and
  §7.1's `in fragmented contexts, only the last fragment is balanced` decides
  the whole shape, since a fragment that is not the last has more content
  waiting and shortening it only pushes that content along. Fourteen
  mutations, none surviving. See D327.
- [~] **P4.10 — Page floats** (css-page-floats-3, now vendored at
  `test/pagefloats/css-page-floats-3.html`). `kin/pagefloat.kin`,
  `bb pagefloat` — **18 of 18** over 17 documents and 1,080 swept, thirteen
  mutations, none surviving. §5.1's `float-defer` and §8's placement: THE
  SEARCH GOES FORWARD AND NEVER BACKWARD, one float finishes entirely before
  the next begins, and ALL the page floats are placed before any column or
  region one -- which is observable, a page float only ever landing earlier
  and every other float only later than document order would give. A
  NEGATIVE `float-defer` THAT RUNS OFF THE FRONT FALLS BACK TO THE ANCHOR
  rather than clamping to the first container, which is the asymmetry a
  reader is likely to miss. See D355.
  - [ ] **Adding a fragmentation container** when the context allows one
    (§8's third step). This module reports `overset`; deciding whether
    another page can be made belongs to the caller that owns the page model,
    and that caller does not exist yet.
  - [ ] **`wrap-flow` around a page float** (§6) and `float-offset` in the
    inline axis (§7), which need the line-box machinery rather than the
    container arithmetic.
- [~] **P4.11 — Flex and grid fragmentation.** The same item as P3.14's last
  sub-entry, tracked there: the defined rules are done (`kin/linefrag.kin`,
  D331) and what remains is the layout, which is a written decision against
  observed behaviour.

---

## Phase 5 — Emission

- [~] **P5.1 — Paint order.** Stacking contexts, `z-index`, CSS 2.1 Appendix E,
  now vendored at `test/paint/css2-zindex.html`. `kin/paint.kin`, `bb paint`
  — **18 of 18** over 17 trees and 2,187 swept, fifteen mutations, one
  equivalent. A STACKING CONTEXT IS NOT A BOX TREE: three of the ten steps
  interleave descendants from all over the subtree, so a block's background
  and its text are never adjacent. THE HARD PART IS THE PSEUDO STACKING
  CONTEXT -- a float, a `z-index: auto` positioned box, an inline-block --
  which paints its own content as a unit while its positioned descendants
  ESCAPE to the enclosing real context. See D357, D358.
  - [ ] **The display list itself** (P5.14), which this produces the order
    for. The phases here are names; turning them into drawing commands
    needs the geometry, which is the projection's output and not built yet.
  - [ ] **Later stacking-context triggers** — opacity, transforms, filters,
    isolation, containment. None of them changes the ORDER, only which
    boxes are subject to it, so each is a line in whatever computes
    `pa-makes-context`'s input rather than a change here.
- [x] **P5.2 — Raster backend.** *Early on purpose*: WPT's comparison model is
  rendered output, so without this the CSS suites cannot run at all, and the
  Chromium parity harness has nothing to compare. Five pieces, all done: the
  widening cast, the scanline rasteriser, the pixel buffer, the glyph
  outlines that feed it, and the PNG the comparison actually reads. What is
  left under it is other phases' work -- colour spaces are P5.7's, blend
  modes want an operator §5.1 does not have, hinting is an interpreter, and
  a PNG READER is P5.6's.
  - [x] **The widening cast**, which was this item's blocker and is now in
    `kin/src/nome/lang.cljc`: `i64` and `i32`, one template per target,
    because a cast is the one arithmetic thing the four spell four ways.
    See D361.
  - [x] **The scanline rasteriser.** `kin/raster.kin`, `bb raster` —
    **19 of 19** over 17 rows, 45 exact rectangles and 240 swept,
    seventeen mutations and one equivalent. A written decision per SPEC
    §13.3: 1/256 of a pixel, four sample rows at their centres, horizontal
    coverage exact and vertical sampled, full coverage 1024. See D362.
  - [x] **Blitting and colour** — coverage into a pixel buffer.
    `kin/surface.kin`, `bb surface` — **43 of 43**, twenty-four mutations
    and none surviving. CSS Compositing and Blending 1 §5.1, vendored at
    `test/surface/compositing-1.html`, so the compositing rule is a
    SPECIFICATION and not a written decision; what is written down is the
    buffer around it — PREMULTIPLIED, eight bits a channel, because
    source-over in that form needs no division and the division the other
    form needs has no answer when the alpha is zero. See D384.
    - [ ] **Colour spaces beyond sRGB**, which is P5.7's: this holds three
      channels and an alpha and says nothing about what they mean.
    - [ ] **Blend modes and the general formula** (§6, §10), which need a
      compositing operator and a mixing function beside the two lines
      §5.1 has.
  - [x] **The image as a file** — `kin/png.kin`, `bb png` — 17 CRCs, 65
    filtered scanlines, **279 of 279**, thirty-five mutations and none
    surviving. PNG (Third Edition), vendored at `test/png/png-3.html`.
    ALMOST NONE OF IT IS A DECISION, which changes what a gate looks like:
    there is no corpus of expected files, because the compressed part
    would be nome's own bytes -- so the checks are Go's `image/png`
    decoding it, Python's `zlib.crc32` and Go's `hash/crc32` answering the
    CRCs, Go's `compress/zlib` inflating the IDAT, and §9.2's
    RECONSTRUCTION functions rebuilding the scanlines in the harness. What
    IS decided is colour type 6 at eight bits, one IDAT, and §12.7's
    filter heuristic with ties to the lower-numbered type. AND A VALID
    FILE IS NOT A CORRECT ONE: an encoder that forgets the previous
    scanline still writes a file every decoder opens, because with a blank
    predecessor the heuristic picks a filter that does not use it -- so
    the gate checks the TYPE each row was filtered with, which is a claim
    about the decision rather than about the pixels. See D385.
    - [ ] **A PNG READER.** This writes and does not read; P5.6's images
      need the other direction, and so would a gate that compared two
      files pixel for pixel rather than decoding one of them.
    - [ ] **Ancillary chunks** — `pHYs` for a page's real size, `sRGB` and
      `iCCP` for what the three channels mean (P5.7), `tEXt` for anything
      a harness wants to carry. None of them changes a pixel.
  - [x] **Glyph outlines**, which turn `glyf` and `CFF ` into the edges
    this takes. `kin/glyphpath.kin`, `bb glyphpath` — **1,644 of 1,644**
    over 138 glyphs at three sizes, 84,485 edges; twenty-seven mutations,
    none surviving. THE ONE PLACE IN THE FONT STACK WHERE AN EXACT ANSWER
    STOPS BEING AVAILABLE, so the flattening rule is a written decision
    (SPEC §13.3) and the tolerance that checks it is DERIVED rather than
    chosen. fontTools' `AreaPen` integrates the Béziers and `BoundsPen`
    solves for the extrema, so neither is a fine polygon pretending to be
    a curve — but neither can see a contour retraced or a midpoint rounded
    the other way, which is what the second reader is for. See D383.
    - [ ] **Hinting**, which `cvt`, `fpgm` and `prep` carry and which
      nothing here runs. At the sizes a print engine works at it changes
      little, and it is an interpreter rather than a reader.
- [~] **P5.3 — PDF object model and writer.** `kin/pdfwrite.kin`,
  `bb pdfwrite` — **35 of 35**, sixteen mutations, none surviving. ISO
  32000-1 §7.3 and §7.5 (and §7.4, added for P5.4's filters), extracted to
  `test/pdf/iso32000-extract.txt` by `kin/scripts/pdfspec.py` because the
  specification is itself a PDF. THE
  CROSS-REFERENCE TABLE IS THE ONLY PART OF A PDF WITH A FIXED FORMAT --
  twenty bytes an entry, padded -- so offsets are recorded AS THE BYTES ARE
  WRITTEN and the gate checks that the offset in entry N lands exactly on
  `N 0 obj`. The file it builds is parsed by pypdf, which finds the catalog
  through `/Root` and returns the content stream byte-identical. See D365.
  - [ ] **The document model** — a page tree, resources, and the
    `Projection`-to-objects step. This writes bytes; what a page IS belongs
    with the display-list producer, which needs geometry that does not
    exist yet.
  - [ ] **Real numbers.** §7.3.3's reals are not written: SPEC §7 carries
    layout in integers, and where a PDF needs a fraction (a transform, a
    dash array) the scale is the caller's to choose. It becomes a real item
    when P5.9's transforms arrive.
  - [ ] **Cross-reference streams and object streams** (§7.5.7, §7.5.8),
    which PDF 1.5 added and which a large document wants. The table above
    is what every reader accepts.
  - [ ] **Encryption** (§7.6), and the conformance profiles SPEC §2.3 names
    — PDF/A and PDF/UA constrain what the writer may emit and are selected
    on the medium.
- [~] **P5.4 — Compression** and PDF stream compression. Shared with P2.21b,
  which needs inflate and Brotli for webfonts. SPEC §5.2's `Compression`
  port was amended here: DEFLATE moved out of it and into kin, because
  **compression is not decompression** — every zlib decompresses a stream to
  the same bytes, but two zlibs compress the same input to different bytes,
  and a PDF whose content streams differ by target is what SPEC §7 forbids.
  Brotli stays a port: nome decodes it and never encodes it.
  - [x] **Inflate** (RFC 1951, vendored at `test/inflate/rfc1951.txt`).
    `kin/inflate.kin`, `bb inflate` — **26 of 26** over 14 streams, 2.5 KB
    in and 208 KB out, eighteen mutations and one equivalent. THE STREAMS
    COME FROM zlib and the plaintext is the input, so the expected answer
    was never nome's to choose. THREE RULES ABOUT BITS AND THEY ARE NOT THE
    SAME RULE: everything is read least-significant bit first EXCEPT a
    Huffman code, which is read most-significant bit first. And A HUFFMAN
    TABLE IS ITS CODE LENGTHS AND NOTHING ELSE, which is why decoding needs
    no tree. See D359, D360.
    - [x] **RFC 1950's wrapper** (`iz-zlib`), which is what PDF and WOFF
      actually carry — thirteen mutations, none surviving. §2.3's three
      checks (CMF, FLG, ADLER32) are each reached by DAMAGING A STREAM
      THAT WORKS rather than by inventing one, which is what makes them
      tests of the check named rather than of any check at all. See
      D370.
  - [x] **Deflate** (RFC 1951) **and the zlib wrapper** (RFC 1950, vendored
    at `test/inflate/rfc1950.txt`). `kin/deflate.kin`, `bb deflate` — **112
    of 112**, thirty-one mutations and two surviving, both analysed below.
    THERE IS NO CORPUS AND THERE CANNOT BE ONE: §4 says `a compressor need
    not follow it in order to be compliant`, so a file of expected bytes
    would be a file of nome's own bytes. What replaces it is other people's
    programs — Go's `compress/flate` reader, Go's `compress/zlib` reader,
    Go's `hash/adler32`, `nome.inflate`, and pypdf on a real `/FlateDecode`
    content stream — plus §1.1's expansion bound and the fact that it
    compresses at all. THE STRATEGY IS A WRITTEN DECISION (SPEC §13.3):
    fixed Huffman codes, a chained hash table at depth 32, and every block
    priced in bits before it is written so the stored fallback is taken
    when it is cheaper. AND `/FlateDecode` IS RFC 1950, NOT RFC 1951 — a
    raw deflate stream is rejected by a PDF reader for an unknown
    compression method. See D367, D368, D369.
  - [ ] **`/FlateDecode` in the writer.** `nome.pdfwrite`'s `pw-stream`
    writes a stream's brackets and its caller writes the dictionary, so
    compressing one is a caller's decision and there is no caller yet. It
    belongs with P5.3's document model: the gate has already shown the two
    compose (a `/FlateDecode` content stream nome wrote, read back by
    pypdf) but nothing in kin puts them together.
  - [ ] **Brotli** (RFC 7932), for WOFF2. A larger format with a static
    dictionary, and P2.21b's dependency rather than PDF's.
- [x] **P5.5 — Font embedding and subsetting**, `CIDFontType2`/`0`,
  `ToUnicode`. Both halves done: the subsetter and the PDF objects around
  it. What is left under it is `CIDFontType0` (CFF), which is a different
  container, and a caller that knows which glyphs a page used.
  - [x] **The TrueType subsetter.** `kin/fontsubset.kin`, `bb fontsubset` —
    34 subsets, **770 of 770**, thirty-six mutations and none surviving.
    ISO 32000-1 §9.9.1's nine tables; `loca` and `glyf` rebuilt, two fields
    of `head` rewritten, everything else copied byte for byte. GLYPH IDS
    ARE NOT RENUMBERED, because `/CIDToGIDMap /Identity` addresses glyphs
    by their number in the font program and a renumbering is a second
    mapping to be wrong about -- so a dropped glyph is EMPTIED. TWO JOBS
    THAT FAIL DIFFERENTLY: choosing the set is an algorithm (a composite
    drags its components in, transitively) and is checked against
    hb-subset; writing the file is a copy and is checked byte for byte by
    a reader in the harness that shares no code with nome. See D387.
    - [ ] **CFF subsetting**, which `CIDFontType0` needs: charstrings,
      subrs and the private dictionaries are a different container with a
      different closure (a charstring calls a subr as a composite calls a
      glyph).
    - [ ] **A simple-font subset**, which keeps `cmap` -- §9.9.1 requires
      it when the font is not used through a CID keyed encoding.
    - [ ] **Compacting the glyph ids**, if a document ever holds enough
      faces that two bytes a glyph matters.
  - [x] **The PDF font objects and `ToUnicode`.** `kin/pdffont.kin`,
    `bb pdffont` — four fonts embedded, **177 of 177**, thirty-three
    mutations and none surviving. ISO 32000-1 §9.6 to §9.10, now in
    `test/pdf/iso32000-extract.txt`. A TYPE 0 FONT AND NEVER A SIMPLE ONE:
    `Identity-H` addresses glyphs by a two-byte number that IS the glyph
    id, so a text run is what the shaper produced and nothing between here
    and the shaper has to agree about anything else -- which is also why
    `CIDToGIDMap` is `/Identity` and why the subsetter does not renumber.
    The literal text lives in a generated table (`kin/pdffontwords.kin`)
    rather than six hundred `cells-push` calls. Confirmed by pypdf, whose
    `extract_text()` answers `CDEé`, and by Ghostscript, which draws the
    same four glyphs. See D388.
    - [ ] **`CIDFontType0`** for CFF outlines, which needs `FontFile3`,
      a CFF subsetter, and the CID-keyed charset question §9.7.4.2 raises.
    - [ ] **A caller.** This writes five objects into a file; what decides
      WHICH glyphs and which characters is the projection, and the pairs
      are handed in.
    - [ ] **`W2` and `DW2`** for vertical writing, which §9.7.4.3 defines
      and nothing produces yet.
- [~] **P5.6 — Images.** JPEG and JPEG 2000 pass through unre-encoded; everything
  else decoded and re-encoded.
  - [x] **The JPEG reader.** `kin/jpeg.kin`, `bb jpeg` — 10 images,
    **166 of 166**, twenty-nine mutations and none surviving. Passing a
    JPEG through means never decoding it, so what nome needs is four
    numbers and a yes or no -- and every one of them is behind a walk over
    marker segments. THE FRAME HEADER IS NOT AT A FIXED PLACE: a JFIF file
    puts an APP0 in front of it, an Adobe one an APP14, a camera's an APP1
    holding tens of kilobytes of EXIF. Three markers in the SOF range are
    NOT frames, and in every file here the Huffman table is the segment
    right after the frame. See D389.
  - [x] **The image XObject.** `kin/pdfimage.kin`, `bb pdfimage` — nine
    images rendered, **137 of 137**, fifteen mutations and none surviving.
    ISO 32000-1 §8.9.5 and Table 89, and the stream's bytes are the file's.
    THE GATE RENDERS: Ghostscript draws the page and ImageMagick decodes
    the JPEG, and a real pass-through is EXACTLY zero difference. Which is
    what settles the CMYK question -- a four-component JPEG with an Adobe
    marker holds complemented samples and nothing but the marker says so,
    and the difference between writing `/Decode [1 0 1 0 1 0 1 0]` and not
    is the difference between an exact match and a negative.
    - [x] **The PNG reader.** `kin/pngread.kin`, `bb pngread` — 28
      images, 19,320 samples, **238 of 238**, thirty-two mutations with
      one equivalent. PNG IS FIVE COLOUR TYPES AT FIVE BIT DEPTHS and
      the alpha is a channel, a chunk or absent -- fifteen legal
      combinations, each a different arithmetic on the same
      reconstructed bytes. What comes out is §7.2's SCANLINES with the
      filtering undone and nothing else, because the two callers that
      will ask what they mean want different answers. Interlacing is
      refused by name. See D390.
      - [x] **Adam7.** `bb pngread` — 37 images, 24,952 samples,
        **316 of 316**, twenty-one further mutations and none
        surviving. SEVEN REDUCED IMAGES END TO END, each with its own
        width, row bytes and filtering, and NOTHING IN THE STREAM SAYS
        WHERE ONE STOPS -- the sizes come from the picture's, so the
        only thing that catches a stream disagreeing with its picture
        is that the passes have to add up to it. An empty pass takes NO
        BYTES, not even a filter byte; a pass's first row has no row
        above it even though the previous pass's last row is sitting
        right there; and an interlaced file CANNOT pass through into a
        PDF whatever its colour type, because `/Predictor 15` describes
        one picture of a stated width. See D392.
    - [ ] **A self-assignment is a C# warning ON STDOUT**, and the
      identity gate read the first five lines of each target's output.
      One `warning CS1717` shifted every line and `bb check` reported
      four differences in modules nothing had touched. The gate now
      takes the LAST five lines -- the program prints five and anything
      in front of them belongs to whoever built it -- which is the
      robustness that lets a warning be a warning.
      - [ ] **GIF and the rest**, which SPEC §2.3 says are decoded and
        re-encoded. A decoder per format, and none of them is this one.
      - [x] **A PNG into a PDF image.** `bb pdfimage` — 27 PNGs
        through three routes, **462 of 462** with the JPEGs, twenty-one
        mutations and none surviving. SPEC §2.3 WAS AMENDED: §7.4.4.4's
        `/Predictor 15` IS PNG's filtering, so a non-interlaced PNG's
        IDAT is already a `FlateDecode` stream a reader reconstructs
        byte for byte -- nothing to decode, nothing to re-encode. An
        alpha CHANNEL is the one case that cannot pass through, because
        PNG interleaves it and PDF keeps it in a separate `/SMask`; a
        `tRNS` chunk is not a channel, so the colour data is untouched
        and only the mask is built. See D391.
        - [ ] **A caller.** This writes an XObject; what decides which
          picture and where it goes is the projection.
        - [ ] **Interlaced PNGs**, which have to be de-interlaced
          before any of this applies.
    - [ ] **JPEG 2000** (`JPXDecode`), which passes through the same way
      and needs a reader for a different container.
    - [ ] **`/SMask`**, the alpha channel a PNG brings and a JPEG does
      not, which is a second image beside the first.
    - [ ] **ICC profiles** carried in APP2, which are P5.7's colour
      question rather than this one's: the image goes in with a device
      space until there is somewhere for a profile to live.
    - [ ] **A caller.** This writes an XObject; what decides WHICH image
      and where it goes on the page is the projection.
- [~] **P5.7 — Colour**: device and ICC spaces, transparency groups, blend modes.
  - [x] **The sixteen blend modes.** `kin/blend.kin`, `bb blend` — 6,912
    cells over sixteen modes, **76 of 76**, thirty mutations with one
    equivalent. CSS Compositing and Blending 1 §10, and ISO 32000-1
    §11.3.5 defines THE SAME SIXTEEN FUNCTIONS -- so the oracle is a
    RENDERER: one page per mode, a backdrop image and a source image
    drawn over it with `/BM` in an ExtGState, and Ghostscript says what
    came out. Exact for the separable twelve but for two of them, and
    two levels for the non-separable four, which is measured rather
    than allowed for. §6's general formula lands in `nome.surface` as
    `su-blend`. See D393.
    - [x] **The Porter-Duff operators** (§9.1). `su-composite` in
      `kin/surface.kin`, `bb surface` — 1,280 cells against cairo,
      **76 of 76**, eighteen further mutations and none surviving. THE
      OPERATORS ARE A TABLE AND NOT THIRTEEN FUNCTIONS: every line of
      §9.1 that looks like arithmetic is one equation with `Fa` and
      `Fb` substituted. IMAGEMAGICK IS NOT AN ORACLE HERE -- half its
      operators answer premultiplied and half do not -- so five come
      from Inkscape (SVG's `feComposite`, rendered through cairo) and
      the other eight from laws a wrong table would break: swapping
      the pixels turns each `source-X` into its `destination-X`, and
      xor, the two atops and lighter are each two regions added. See
      D395.
    - [x] **Transparency groups** (§8). `su-group` in `kin/surface.kin`,
      `bb surface` — group invariance over 12,288 pictures, 160 group
      cells against cairo, **85 of 85**, fifteen further mutations and
      none surviving. A GROUP IS A SURFACE AND THERE IS NOTHING ELSE TO
      IT: the elements composite into a buffer of their own and the
      buffer composites onto another one, with the group's own alpha,
      mode and operator. §8.2's isolated group needs no flag -- `su-new`
      already makes a surface that is `black and fully transparent`.
      THE ALPHA IS THE GROUP'S AND NOT THE ELEMENTS', which is what
      `a single element` means and what the gate checks both ways.
      §8.1's invariance -- `A + B + C = A + (B + C) = (A + B) + C` --
      over every backdrop against every ordered triple of eight
      sources, worst difference two levels, which is the cost of
      un-premultiplying a pixel to hand it on as a colour. And SVG's
      `<g opacity>` IS the same construct, so cairo answers for it.
      See D396.
    - [ ] **Non-isolated groups**, whose initial backdrop is the page
      itself and whose contribution therefore has to be REMOVED from
      the result before the group goes back onto it -- §8 says only
      that `steps shall be taken`; ISO 32000-1 §11.4.6 gives the
      arithmetic. Waits on a caller that has a backdrop to remove.
    - [ ] **Knock-out groups** (§10.3), where each element composites
      against the group's *initial* backdrop rather than against what
      the elements before it left -- which is about what the display
      list hands a group rather than about a pixel.
  - [x] **ICC profiles.** `kin/icc.kin`, `bb icc` — four profiles,
    **48 of 48**, and the carrying is checked in `bb pngread`, `bb jpeg`
    and `bb pdfimage`. NOME DOES NOT INTERPRET A PROFILE AND WILL NOT:
    colour management is the reader's, and a document engine that did it
    would be doing it a second time. What is read is the little that
    decides whether the bytes can be carried -- `acsp`, the data colour
    space (for §8.6.5.5's `/N`, which `shall be 1, 3 or 4`) and the size
    it claims. PNG puts it in `iCCP` DEFLATED and JPEG in APP2 split
    across segments; the fixtures are BUILT rather than copied, because
    every profile on a machine belongs to somebody. See D394.
    - [ ] **`/ColorSpace` for a page's own drawing**, as opposed to an
      image's: a fill colour in an ICC space needs the space named in
      the resource dictionary and a caller that knows which.
    - [ ] **A profile on an INDEXED image**, which belongs to the base
      space rather than to the samples.
    - [ ] **Rendering intents** (`/Intent`), which a profile has a
      default for and a caller may override.
  - [x] **Soft masks** (`/SMask` in an ExtGState, as opposed to on an
    image), which is a mask made of a whole rendered group. ISO 32000-1
    §11.5 and §11.6.5; `su-luminosity`, `su-fill`, `su-mask-at` and
    `su-through` in `kin/surface.kin`, `bb softmask` — 1,440 masked
    cells against Ghostscript, **35 of 35**, seventeen mutations with
    one equivalent. THE MASK IS A READING OF A GROUP'S SURFACE, which
    is why it lands beside `su-group` rather than in a module of its
    own. THE SENTENCE ABOUT WHAT LIES OUTSIDE THE GROUP'S BOUNDING BOX
    NEEDS NO CODE: the mask surface is filled first -- with nothing for
    §11.5.2, with `/BC` for §11.5.3 -- and what lies outside is what the
    fill left, which half the rendered pages exist to prove. AND
    GHOSTSCRIPT HAS TO BE TOLD NOT TO COLOUR-MANAGE: §11.5.3's formula
    is in a NOTE and its normative sentence says `implementation-defined
    means`, so the default ICC path puts pure red seven levels away from
    the note's answer and `-dUseFastColor=true` is what asks the right
    question. See D397.
    - [ ] **`/TR`, the transfer function**, whose default is `Identity`
      and whose other values are PDF function objects -- which needs a
      function evaluator this engine does not have.
- [~] **P5.8 — Backgrounds, borders, shadows, gradients**, `border-radius`
  clipping, `object-fit`.
  - [x] **Where a background image's tiles go.** `kin/background.kin`,
    `bb background` — 32 layers printed and 21 drawn against Chrome,
    **72 of 72**, twenty-eight mutations and none surviving. css-backgrounds-3 §2.4, §2.6 and §2.9
    and css-images-3 §4.3. THE ANSWER IS THREE NUMBERS AN AXIS -- a tile
    size, a step and where the first tile starts -- because a background
    is a lattice and every consumer (a PDF tiling pattern, an SVG
    `<pattern>`, a blitting loop) wants the lattice rather than a list of
    rectangles. THE ORACLE IS CHROME'S PRINTED PDF AND NOT A SCREENSHOT:
    a rasterised background is snapped to device pixels, and a printed
    one is a tiling pattern whose matrix is in 64ths of a pixel, which is
    Blink's LayoutUnit and SPEC §7's layout unit, the same number. Run
    offline by `kin/scripts/backgroundcorpus.py` per SPEC §9.3 and
    committed. See D398.
    - [x] **An image with no natural size** -- css-images-3 §4.3.1's
      later branches. 21 cases in `test/background/svg.txt`, built out of
      SVG data URIs: a `viewBox` alone (a ratio and no size), a `width`
      alone (one natural dimension and no ratio), a bare `<svg>`
      (nothing). THE PRINTED PAGE CANNOT ANSWER THIS ONE -- Chrome
      rasterises an SVG background into one bitmap and leaves no pattern
      -- so these are measured off a SCREENSHOT and allowed a pixel and
      a half, which is what a doubled block measurement costs. The
      order of §4.3.1's three answers is a rule and not a preference:
      the RATIO first, then the natural dimension, then the default
      object size. See D399.
    - [ ] **`background-clip`**, the painting area as against the
      positioning area, which is the display list's business.
    - [ ] **Layering** (§2.1's comma-separated lists). One layer is one
      call; what walks the list is the producer.
  - [x] **`object-fit` and `object-position`** (css-images-3 §4.5, §4.6).
    `kin/objectfit.kin`, `bb objectfit` — 22 elements against Chrome,
    **29 of 29**, ten mutations and none surviving. FIVE LINES OF
    ARITHMETIC AND A TABLE OF NAMES: every value is defined by pointing
    at §4.3, which `nome.background` already holds, and §4.6's position
    is §2.6's said again -- so the gate requires `object-position` and
    `background-position` to be THE SAME FUNCTION rather than merely to
    agree. An `<img>` prints as one image draw whose `cm` is the
    content's rectangle, rounded by Chrome to whole CSS px; a draw that
    CROPS has no origin in it, and those cases are dropped by name.
    See D400.
  - [~] **Borders, `border-radius` and its corner clipping**
    (css-backgrounds-3 §3 and §4).
    - [x] **The eight radii.** `kin/radius.kin`, `bb radius` — 22 boxes
      against Chrome, **30 of 30** with a worst difference of ZERO,
      thirteen mutations of which two found dead code. §4.5's reduction
      is ONE FACTOR OVER ALL EIGHT, including the corners that had room;
      §4.2 steps inwards by subtraction, and EITHER RADIUS AT NOTHING
      SQUARES THE WHOLE CORNER, because a pair with a zero in it is a
      line and not an ellipse quarter. A radius is read off a printed
      path at its STRAIGHT EDGES -- the extremes of a flattened arc lie
      about where the tangent is by as much as 7px -- and the inner
      curve comes from an `overflow: hidden` CLIP, because
      `background-clip: padding-box` makes Chrome rasterise. See D401.
      - [~] **The margin-box radius** (§4.2's last paragraph), where a
        radius smaller than the margin grows by `1 + (r-1)^3` rather
        than by the margin. THE ARITHMETIC IS WRITTEN and checked --
        `rd-grow`, which §6.1.1 states in the same words for a shadow's
        spread and `bb shadow` pins against Chrome -- but nothing calls
        it for a margin yet, because nothing needs a margin box's shape
        until `shape-outside` does.
    - [x] **The four bands and the mitre between two of them** (§3,
      §4.4). `kin/border.kin`, `bb border` — 14 bands against Chrome,
      **14 of 14**, eight mutations and none surviving. THE CORNER IS
      SPLIT BY A LINE FROM THE OUTER CORNER TO THE INNER ONE, so the
      SPLIT IS NOT A DIAGONAL: forty-five degrees is what EQUAL widths
      get and nothing else. ONLY TWO OF THE FOUR BANDS ARE IN THE FILE
      -- Chrome paints the top and bottom as full-width rectangles and
      covers their corners with the left and right -- and they are
      enough, because the transition they name is the line the other two
      are cut by. THE FOUR BANDS TILE THE FRAME EXACTLY, by the shoelace
      formula over four box shapes. See D406.
    - [x] **The styles' geometry** -- `double`'s three parts,
      `groove`/`ridge`/`inset`/`outset`'s two halves, and the runs of
      dots and dashes. `bb border` — 14 bands and 8 runs against Chrome,
      **29 of 29**, eighteen mutations of which two found dead
      code. §3.2 LEAVES
      THE SPACING UNDEFINED and encourages `a spacing that makes the
      corners symmetrical`, so the rule is chosen for that: a mark at
      each end and the rest spread between them, with each mark PLACED
      rather than a single gap floored -- which is what pins both
      corners in a fixed-point unit. The dashes agree with Chrome
      exactly and are recorded as corroboration; the dots and a hairline
      border differ and are recorded as divergences, per D375. See D407.
      - [ ] **The colours** of `groove`, `ridge`, `inset` and `outset`,
        which §3.2 leaves as `two colors that are slightly lighter and
        darker` -- a decision that waits for something to paint.
    - [x] **A corner with a radius** (§4.4). `bd-turn` in
      `kin/border.kin`, `bb border` — **40 of 40**, 17280 transitions on
      the corner's own ellipse within 0.64 layout units, twelve
      mutations. NO CORPUS AT ALL, and that is §4.4's doing: its last
      sentence is `however it is not defined what these transitions look
      like or what function maps from this ratio to a point on the
      curve`, so by D375 what Chrome puts there is not evidence. THIS
      ROADMAP AND `test/border/README.md` BOTH QUOTED A SENTENCE THE
      SPECIFICATION DOES NOT CONTAIN -- `at an angle proportional to the
      ratio of the border widths`, which is a paraphrase of the undefined
      part stated as though it were the defined part -- and both are
      corrected. What §4.4 does decide is gated: the region (two maxima,
      which covers its case D without a branch), the zero-width sentence
      exactly, and that the point is on the curve and monotonic in the
      ratio. See D412.
    - [x] **The curve as a path.** `rd-corner` and `rd-kappa` in
      `kin/radius.kin`; `bb radius` **34 of 34**, eight further
      mutations. §4.2's corner is `a quarter of an ellipse` and a cubic
      is not one, so the closest cubic is used -- control points
      `4/3 x (sqrt(2) - 1)` along -- and WHAT THAT COSTS IS MEASURED:
      every arc is sampled at 65 points and asked whether it is on the
      ellipse, against a bound that is the constant's PLUS THE UNIT'S,
      because on a one-pixel corner the rounding of the control points
      is the larger error. The ends and the tangents are exact. See
      D408.
  - [~] **`box-shadow`** (§6.1).
    - [x] **The shape, the spread and the corners** (§6.1.1).
      `kin/shadow.kin`, `bb shadow` — 19 shadows against Chrome, **27 of
      27** within a layout unit, eleven mutations of which one found
      dead code. TWO SHADOWS THAT ARE NOT MIRRORS: an outer one is cast
      from the BORDER box and clipped inside it, an inner one from the
      PADDING box and clipped outside it. The spread moves the straight
      edges and the corners follow by §6.1.1's cubic -- which lives in
      `nome.radius` because §4.2 states the same rule in the same words
      for a margin box. FOUR CASES THAT ARE TWO: the cubic is for the
      two where the shape GROWS and a floored subtraction for the two
      where it shrinks. Chrome does not follow the parenthesis about a
      negative spread on an inner shadow -- it squares the corner where
      §6.1.1 gives 23.68px -- which the corpus records as a divergence.
      See D402.
    - [x] **§6.1.2's blur.** `kin/blur.kin`, `bb blur` — 37,008 pixels
      against an EXACT GAUSSIAN, **44 of 44**, ten mutations of which one found
      dead code. The algorithm is a decision and THE ERROR IS NOT: five
      per cent of the Gaussian is a number, so the gate computes the
      Gaussian rather than asking a browser, which would only be a
      second approximation. THREE BOXES, because their variances add,
      and THE WINDOW IS SOLVED FOR RATHER THAN ROUNDED TO -- the SVG
      recipe matches the AREA and its variance is out by a tenth either
      way, where two fractional end taps land it within 0.48%. The one
      place the five per cent is not met is a shape ONE PIXEL ACROSS
      blurred by less than a pixel, which reaches 5.8% and is recorded.
      See D409.
    - [ ] **§6.1.3's layering and knockout** -- `shadows are painted in
      reverse order` and a shadow stays out of its own box. Both are the
      display list's.
  - [~] **Gradients** (css-images-3 §3).
    - [x] **The linear gradient's line and its stops** (§3.1, §3.4.3).
      `kin/gradient.kin` with `kin/trig.kin` and the generated
      `kin/trigtable.kin`, `bb gradient` — 22 gradients against Chrome,
      **31 of 31** within two layout units, sixteen mutations and none
      surviving. A GRADIENT PRINTS AS A PDF AXIAL SHADING, which is the
      best oracle in this repository: `/Coords` is the line's endpoints
      exactly and the stitching function's `/Bounds` are the stops along
      it. TWO LINES ARE THE SAME GRADIENT WHEN THEY DIFFER
      PERPENDICULARLY, which is how Chrome's edge-hugging line for `to
      right` is compared with §3.1's centred one. SINE IS A TABLE: a
      quarter turn sampled every quarter degree, scaled by 65536, wrong
      by two parts in a million. See D403.
    - [x] **The radial gradient's ending shape** (§3.2). `gd-radial`,
      with `lu-hypot` in `nome.lu`; **51 of 51** including 15 ending
      shapes against Chrome, twelve further mutations. A RADIAL GRADIENT
      PRINTS AS A TYPE 3 SHADING, and since PDF has no elliptical one
      Chrome writes a circle and squashes it with the pattern matrix. A
      CORNER ELLIPSE IS ITS SIDE ELLIPSE TIMES THE SQUARE ROOT OF TWO --
      the ratio is a:b and the corner is at (a, b), so the general case
      never arises -- and A CIRCLE'S CLOSEST SIDE IS THE NEAREST OF ALL
      FOUR rather than one per axis. See D404.
    - [x] **Conic gradients** (css-images-4 §3.3, now vendored at
      `test/gradient/css-images-4.html`). `gd-conic-at`, with
      `tg-atan2` in `nome.trig`; **81 of 81** including 8 cones and 16
      sector boundaries against Chrome, ten further mutations. A CONE IS
      AN ARCTANGENT AND THEN THE SAME STOP LIST, with a turn where a
      line's length would be -- and the centre only translates the
      picture, which the specification says outright. THE ARCTANGENT IS
      THE SINE TABLE READ BACKWARDS: the cross product falls through
      zero once in any half turn, so the quadrant is two signs and
      thirteen halvings settle the rest. See D410.
    - [x] **Repeating gradients** (§3.3). `gd-period`, `gd-wrap` and
      `gd-average`; **67 of 67** including 7 repetitions and 536 colour
      changes against Chrome, eleven further mutations. THE PERIOD IS
      THE LAST STOP'S POSITION LESS THE FIRST'S, and `in both
      directions` is why the remainder is taken towards negative
      infinity. A REPEATING GRADIENT DOES NOT PRINT AS GEOMETRY --
      Chrome writes a PostScript function whose tiling is `dup truncate
      sub` -- so that corpus is DRAWN, with hard-edged stops. AND §3.3's
      DEGENERATE RULES ARE TWO DIVERGENCES: where the specification
      averages the stops into a solid colour, Chrome paints the last
      stop in one case and nothing at all in the other. See D405.
    - [x] **Transition hints** (§3.4.2), which bend the interpolation
      between two stops rather than moving either. `gd-hint` in
      `kin/gradient.kin` over a new `kin/pow.kin`, `bb gradient` — **95 of
      95** including 8 hint curves and 72 points against Chrome, worst 14
      in 65536; `bb pow` — **20 of 20**. A HINT IS RECORDED IN THE COLOUR
      AND NOT IN THE GEOMETRY: a hinted gradient prints as a type-3
      stitching function whose pieces are straight, so with red at one
      stop and blue at the other the blue component of a piece's endpoint
      IS §3.4.2's weighting, read off the PDF with nothing rendered. The
      hint at the midpoint is dropped from the corpus because Chrome
      writes one straight piece there -- which is the specification's own
      note, and the gate checks that case against the line instead.
      Twenty-four mutations, three surviving and all three recorded: two
      guards the arithmetic below already satisfies, and a rounding
      smaller than the module's own noise. See D411.
- [~] **P5.9 — Transforms**, 2D and flattened 3D. css-transforms-1 and -2
  vendored at `test/transform/`.
  - [x] **2D transforms** (css-transforms-1 §3, §9, §14).
    `kin/transform.kin`, `bb transform` — 26 transformed boxes against
    Chrome within **one layout unit**, **40 of 40**, fifteen mutations.
    SIX NUMBERS, AND THE SAME SIX IN THE SAME ORDER AS PDF'S `cm`: PDF
    multiplies a row vector on the left and CSS a column vector on the
    right, the two disagreements cancel, and `a b c d e f` means the same
    mapping in both -- so a writer hands them straight to the page. Two
    scales in one tape: the four ratios at 65536 and the two distances in
    layout units, which shows up only in the compose. WHAT IS RECORDED IS
    WHERE THE CORNERS WENT and not the matrix Chrome wrote, because §3's
    model is a statement about POINTS -- and Chrome puts a scaled box in a
    FORM XOBJECT whose own `/Matrix` carries the scaling, which the corpus
    reader follows. See D413.
  - [x] **3D and flattened 3D** (css-transforms-2 §4.1, §11, §14).
    `tf-identity3` through `tf-project` in `kin/transform.kin`,
    `bb transform` — 42 boxes against Chrome (26 flat, 16 in three
    dimensions) within **one layout unit**, **71 of 71**, thirty
    mutations. WHETHER A 4x4 FLATTENS IS A TWO-CELL TEST: content sits on
    z=0, so its w is `m14 x + m24 y + m44`, and unless the first two are
    nothing the division is not linear -- which is exactly when a
    rectangle stops being a parallelogram, and exactly when Chrome prints
    a four-sided path instead of a `cm`, because the matrix does not
    exist. THREE SCALES IN ONE TAPE AND THEY COMPOSE UNIFORMLY: the 3x3
    is ratios at 65536, the translation row is distances, and the fourth
    column is RECIPROCAL lengths at 65536 squared, since a perspective of
    500px is 1/32000 per layout unit and rounds to nothing at 65536. AND
    A PERSPECTIVE ONLY BITES IN ONE ORDER. The reciprocal is
    ROUNDED, which is what makes a point in the viewer's own plane come
    out as no point rather than as a point very far away -- exact to a
    perspective of 1024px, and the bound is recorded. See D414.
    - [ ] **`transform-style: preserve-3d`** and 3D rendering contexts
      (§4.1.3), where descendants share one space and can intersect --
      and `backface-visibility` (§4.1.5), which decides whether to paint
      at all rather than where. Both want the box tree, not a matrix.
    - [ ] **`perspective` and `perspective-origin` as properties** (§5),
      which give a shared perspective to CHILDREN: §4.1.4's accumulated
      matrix walks the ancestor chain, so it waits on the box tree too.
  - [ ] **`transform-box`**, which picks the reference box a percentage
    origin resolves against. A question about used values, like the
    percentages themselves, and it waits on the same place they do.
- [~] **P5.10 — Filters, `clip-path`, masks.** NOTE, from D397: CSS's
  luminance (`0.2126/0.7152/0.0722`, css-masking-1) is not PDF's
  (`0.30/0.59/0.11`, ISO 32000-1 §11.5.3), so a CSS luminance mask is NOT
  expressible as `/S /Luminosity` -- it has to be computed here and emitted
  as `/S /Alpha` or as an `/SMask` image, or the file renders one way in
  nome and another in a viewer. css-masking-1, css-shapes-1 and
  filter-effects-1 vendored at `test/clip/`.
  - [x] **`clip-path`'s basic shapes** (css-masking-1 §5.1, css-shapes-1
    §3.1). `kin/clip.kin`, `bb clip` — 35 shapes against Chrome within
    **one layout unit**, **42 of 42**, eighteen mutations. A CLIP IS A
    PATH AND THE PRINTED FILE HAS IT (`W n`), so this is an exact oracle
    rather than a screenshot: a polygon is compared point for point, and
    a circle, an ellipse and a rounded inset -- which Chrome flattens
    into dozens of cubics -- are asked whether every endpoint LIES ON the
    shape nome computes, which pins the centre and the radii without
    either side agreeing about how an arc is drawn. THE SHAPES ARE NOT
    NEW ARITHMETIC: §3.1 defines `circle()` and `ellipse()` by pointing
    at css-images-3's `<radial-size>`, which `gd-radial` already is, and
    `inset()`'s corners are `border-radius`, which `nome.radius` already
    is. See D416.
  - [ ] **`clip-rule`, `path()` and `shape()`** -- a fill rule changes
    what INSIDE means rather than where the vertices are, and the other
    two are a path grammar rather than a shape: parsing, not geometry.
  - [ ] **`mask-*`** (css-masking-1 §4), which D397's note is about.
  - [x] **The colour filters** (filter-effects-1 §13.1).
    `kin/filter.kin`, `bb filter` — 296 colours through 8 filters against
    Chrome, worst **one byte in 255**, **302 of 302**, twenty mutations. ALL BUT TWO ARE ONE
    AFFINE MAP OF A COLOUR -- four rows of five, the fifth an offset --
    which is why they share a module rather than getting eight; the two
    that are not are `blur()` and `drop-shadow()`, already `nome.blur`'s
    and `nome.shadow`'s. A FILTER MAKES CHROME RASTERISE, every one of
    them, and that is the good news: a solid box through a colour filter
    is a SOLID BITMAP, so one pixel of it is the filtered colour exactly,
    and it is the only oracle available because a filtered element has no
    geometry left. IN sRGB AND NOT IN LINEAR LIGHT, confirmed to the unit.
    See D417.
  - [ ] **The SVG filter primitives** proper -- `feTurbulence`,
    `feDisplacementMap`, `feImage` and the rest of §7. The CSS shorthands
    are the subset a print engine meets; these are the rest.
  - [ ] **`backdrop-filter`**, which filters what is behind rather than
    what is there: a compositing question, and the display list's.
- [~] **P5.11 — Link annotations** from `<a href>`.
  - [x] **The rectangles and the target.** `kin/link.kin`, `bb link` — 16
    annotations against Chrome with **zero difference**, **30 of 30**,
    twelve mutations. A LINK IS AN ANNOTATION AND NOT PAINT: it is in
    `/Annots` with a `/Rect` and either an `/A` action or a `/Dest`, and
    nothing about it reaches a content stream -- so this is the one part
    of a page whose test has nothing to do with what the page looks like.
    ONE LINK IS SEVERAL ANNOTATIONS, AND NOT ONE PER LINE: an `<a>` across
    four lines gives four, and an `<a>` containing a `<b>` gives THREE ON
    ONE LINE, touching exactly -- the rule follows the FRAGMENTS. AND A
    DESTINATION NEEDS THE SAME DOCUMENT *AND* SOMEWHERE TO LAND: `href=""`
    is the same document with no fragment and Chrome writes a URI action.
    See D419.
  - [ ] **The dictionary**, which is `nome.pdfwrite`'s: `/Subtype /Link`,
    the action or destination, and the `/Border [0 0 0]` every case in
    the corpus carries.
  - [ ] **Finding the fragments**, which is layout's -- this module takes
    them, and the producer (P5.14) is what will hand them over.
- [~] **P5.12 — Outlines** from `bookmark-*`. css-content-3 and
  css-gcpm-3 vendored at `test/bookmark/`; ISO 32000-1 §12.3.2 and §12.3.3
  added to `test/pdf/iso32000-extract.txt`.
  - [x] **The tree and the counts.** `kin/bookmark.kin`, `bb bookmark` —
    **47 of 47** over thirteen shapes of outline, twenty mutations. NO
    CORPUS AND NO BROWSER: nothing that prints implements `bookmark-*`, so
    this is laws all the way down, and what keeps that from being circular
    is that the harness computes every answer A SECOND WAY -- the module
    walks runs forward because the input is in document order, the check
    recurses over a tree it builds from the specification's wording, and
    the two have to meet. `/Count` IS NOT A COUNT OF CHILDREN: §12.3.3
    recurses only into children `whose Count is positive and non-zero`, so
    a closed child counts as ONE and its descendants do not. AND SIBLINGS
    SHARE A PARENT, NOT A LEVEL, which is invisible until a level skips.
    See D420.
  - [ ] **`bookmark-label`**, which is a string and `nome.counters`'
    content machinery -- this module answers structure.
  - [ ] **Where a bookmark points**, which wants the page a target landed
    on, and the destination machinery P5.11 leaves to the writer.
- [~] **P5.13 — Tagged PDF** from the structure tree. ISO 32000-1 §14.8.4
  extracted into `test/pdf/iso32000-extract.txt`.
  - [x] **The role map.** `kin/roles.kin`, `bb roles` — **18 of 18**,
    sixteen mutations, and **21 of 44 elements agreeing with Chrome with
    23 divergences counted**. THE VOCABULARY IS NORMATIVE AND THE MAPPING
    IS NOT: §14.8.4's enumeration is transcribed and checked, and nothing
    in ISO 32000-1 says what an `<article>` becomes, so the mapping is
    nome's decision argued from what HTML says each element MEANS. AND
    CHROME'S ANSWER IS NOT EVIDENCE: its structure tree comes from its
    ACCESSIBILITY tree and applies heuristics no specification states --
    a two-by-two table with no `th` gets NO `Table` element at all. D375
    governs and the corpus is corroboration. See D421.
  - [ ] **Building the tree**, which walks the box tree and is the
    producer's -- this module answers one element at a time.
  - [ ] **`/Alt` text** from `alt` and `aria-label`, which is content
    rather than structure.
  - [ ] **Artifacts** (§14.8.2): running heads, page numbers and rules,
    which sit OUTSIDE the structure tree.
  - [ ] **Elements the parser does not intern.** `nome.tags` holds the
    names tree construction needs, so `<q>`, `<dfn>`, `<cite>` and
    `<abbr>` arrive as the custom-element id and cannot be told apart --
    §14.8.4's `Quote` has no element to map from yet. Widening the intern
    table changes what `nome.tags` MEANS, so it is recorded here rather
    than done quietly.
- [~] **P5.14 — Display list** as an explicit artefact between paint and the
  writers (SPEC §2.3). Done *before* the PDF writer, which is what the
  instruction asked. `kin/displaylist.kin`, `bb displaylist` — **19 of 19**,
  fifteen mutations with a mutually-masking pair. A written decision per
  SPEC §13.3: A FLAT TAPE OF INTEGERS and not a tree, since every backend
  named in §2.3 streams and a clip is therefore a PAIR OF COMMANDS rather
  than a container; EVERY COMMAND CARRIES ITS OWN LENGTH, so a pass can walk
  past what it does not understand and copy it through; and the colour space
  travels with the colour, because a tape whose meaning depended on what
  came before it could not be cut in half. See D363.
  - [ ] **The producer** — turning `nome.paint`'s order plus the
    projection's geometry into a tape. The contract exists; what fills it
    does not, because the geometry is the projection's output and the
    projection's loop (P3.18) is not written.
  - [ ] **Stroking**, which P5.8 may need where a border style is not a
    fill of a path.
  - [ ] **A display-list-to-display-list pass**, which SPEC §2.3 names as
    the shape a backend's flattening takes. The length field exists for it;
    no pass does yet.
- [ ] **P5.15 — SVG backend.** One SVG per page over the display list.
- [ ] **P5.16 — Slides as pages.** `@page` at 16:9, verified end to end: no new
  backend, just a corpus test proving the claim.

---

## Phase 6 — What print adds

The part where borrowing from Chromium stops helping, because Chromium does not
have it.

- [ ] **P6.1 — Running elements**: `position: running()`, `content: element()`.
- [ ] **P6.2 — `string-set` / `string()`.**
- [ ] **P6.3 — Footnotes**: `float: footnote`, `@footnote`, `::footnote-call`,
  `::footnote-marker`, `footnote-display`, `footnote-policy`. They change
  available page height, so they feed back into P3.14.
- [ ] **P6.4 — Cross-references**: `target-counter()`, `target-text()`. Drives
  P3.18.
- [ ] **P6.5 — Leaders**: `leader()`.
- [ ] **P6.6 — Sheeting**: imposition, duplex, N-up, crop and registration marks,
  bleed and trim, and the PDF boxes that express them.
- [ ] **P6.7 — Conformance profiles**: PDF/A-1,2,3 and PDF/UA.
- [ ] **P6.8 — `-nome-` extensions** behind the `extensions` flag (SPEC §12.2):
  `@-nome-pdf` viewer preferences, tagged-PDF role mapping, binding-relative
  insets, column-scoped footnotes, `caption-page`, `hyphenate-patterns`.

---

## Phase 7 — The remaining host layers

- [ ] **P7.1 — Java host layer** and bindings.
- [ ] **P7.2 — C# host layer** and bindings.
- [ ] **P7.3 — Identity gate across all four.**
- [ ] **P7.4 — WASM build** and the JS/TS SDK, including the continuation path
  (SPEC §2.0.3), which is the only binding that exercises it.
- [ ] **P7.5 — C and C++ SDKs** over the Rust build.
- [ ] **P7.6 — Babashka pod** over the Rust build.

---

## Phase 8 — Conformance, performance, parallelism

- [ ] **P8.1 — The acceptance harness.** See `TESTING.md`.
- [ ] **P8.2 — WPT subset**, vendored with a manifest saying which suites and why.
- [ ] **P8.3 — Chromium differential**, expectations generated offline and
  committed.
- [ ] **P8.4 — Determinism gates**: serial vs parallel, run vs run.
- [ ] **P8.5 — Property testing** — generate documents, assert the four agree.
- [ ] **P8.6 — Benchmarks**, stated against Rust, on named committed documents.
- [~] **P8.8 — The memory model is an arena, and the question is how long each
  one lives.** Raised 2026-09-16.

  Half of this is already true rather than planned: `Cells` *is* a pool. Nothing
  in the kin layer allocates per node — the DOM is three integer arrays, the
  token stream is a fourth, and the IR is a stream into a sink. Four languages
  agree on the same tree because they share one memory model, not because four
  object graphs happened to agree, and **that is the strongest argument for the
  approach: a pool is a model all four targets implement identically.** Go's
  `append`, Java's `int[]` doubling, Rust's `Vec` and C#'s array growth are one
  amortised allocation each, not one per node.

  What is NOT settled is **lifetime**, and that is the real question:
  - The `Document` arena must survive the whole projection — every iteration
    reads it — so pooling it wins nothing. It is already one allocation.
  - The **per-iteration** structures are the ones that should be reset: the
    fragment tree, the constraint spaces, the layout scratch. `cells-drop` back
    to a mark already *is* that reset, and costs nothing.
  - For a 50 000-page document the failure mode is a pool that holds a whole
    document's fragments because nothing told it the iteration ended. A reset
    per projection iteration is the answer, and it needs SPEC §2.2's loop to
    name where the boundary is.

  **The hazard to design against**: an index handed out of a pool that is later
  reset is a dangling pointer with extra steps, and integer indices make it
  silent rather than a crash. Anything that outlives an iteration has to live
  in the `Document` arena, and the two must not be the same `Cells`.

  - [ ] Name the arena boundary in SPEC §2.2, where the projection loop is.
  - [ ] Measure it (P8.6): peak RSS and allocation count for a 50 000-page
    document, with and without a per-iteration reset. Argument does not settle
    this; SPEC §10 says a benchmark does.
  - [ ] Only then decide whether anything beyond `Cells` + `cells-drop` is
    wanted. A `MemPool` abstraction invented before the number is an
    abstraction invented before the problem.
- [ ] **P8.7 — `Task` port and parallel runners.** Serial runner first as the
  correctness reference; a parallel runner per target only where a benchmark
  shows a win, with the number recorded here.

---

## Decisions log

Append-only. Each entry says what was decided and why, so a later reader does
not reopen it by accident.

**Every one of these was taken autonomously, and the SIGNED column is the
project owner's.** An unticked box is not a complaint -- it is a decision that
has not been read yet. Rejecting one means striking it through with a line
saying what replaces it, so the reasoning survives the reversal.

The three most expensive to reverse, if you read nothing else: **D4**
(fixed-point layout arithmetic, which every geometry type depends on), **D3**
(the shared/host line, which decides whether shaping ports at all), and
**D17** (nome's work changes kin, a SHARED library -- untick this one if you
would rather kin stayed still).

| Signed | # | Decision | Why |
| --- | --- | --- | --- |
| [ ] | D1 | Targets are Rust, Go, Java, C#; JS/C/C++/babashka are bindings over the Rust build | A binding costs nothing per feature; a target costs a vocabulary arm |
| [ ] | D2 | Rust is the reference target | It is what the bindings are built from, and the benchmark baseline |
| [ ] | D3 | Hybrid shared/host line; kin code never names a library type | Identical layout across languages, without porting codecs |
| [ ] | D4 | Fixed-point `LayoutUnit`, 1/64 px | Four languages do not agree on floating point |
| [ ] | D5 | `Task` is structured fork/join, not a DAG scheduler | Layout's parallelism is tree-shaped |
| [ ] | D6 | Expansion records two comment annotations, registry and per-element | A global registry fact and a per-element fact are different in kind |
| [ ] | D7 | Expanders answer an option; declining ≠ rendering nothing | Shadow roots are optional for custom elements |
| [ ] | D8 | Asynchrony by continuation, not suspend-and-replay | Nothing is re-run, and expanders need not be replayable |
| [ ] | D9 | Async stops at the end of stage 1 | CPS works where the host holds the stack; layout does not |
| [ ] | D10 | `Document` carries parsed resources, not blobs | Parse once per document, not once per projection |
| [ ] | D11 | Extensions are prefixed *and* flagged | The prefix stops name squatting; the flag allows a purity check |
| [ ] | D12 | PDF-embedded JavaScript is refused | It contradicts §4's no-code-execution claim |
| [ ] | D13 | **No PostScript backend** | Transparency flattening is a real algorithm, not a fallback; PS loses tags, outlines and links entirely; and `pdftops` already exists for the few consumers that want it |
| [ ] | D14 | The display list is the backend contract | A second page backend becomes a writer rather than a project, and a flattening pass becomes a display-list transform |
| [ ] | D15 | **Go follows Rust for errors**: `^:throws` → `(T, error)`, with `?`'s expansion generated | Go has no exceptions either, so Rust's model already fits; only the postfix operator is missing. `panic`/`recover` was rejected as un-idiomatic and slower, and a uniform `(T, error)` on every function as worse than hand-written |
| [ ] | D16 | Tags carry `:zero` for `:go` as ordinary practice; kin.lang's Go arm fails by name when one is absent | `return zero, err` must name a value, and it cannot be derived — named types zero differently from their spelling. A tag without one is *incomplete*, not merely unannotated: it cannot be a fallible return. Named results plus a naked `return` were rejected — see SPEC §3.2 |
| [ ] | D32 | `emit` runs `gofmt -w` on the Go output | gofmt spaces a binary operator by the DEPTH of the expression holding it, and reproducing go/printer's heuristic in a generator is a formatter's job. Deterministic and idempotent, so the committed output is still a pure function of the sources — and the not-worse rule gets stronger: the output IS what gofmt would have written |
| [ ] | D30 | **D19 is reversed**: Go's `let` emits `var n T = e` when the source declared a tag | Untyped constants. `var used int32 = 0` is legal because `0` converts; `used := 0` pins it to `int`. The original argument — "no implicit conversion, so a mismatch fails either way" — ignored that, and `examples/go` could not catch it because it spells `I32` as `int` |
| [ ] | D31 | An example whose types agree with the language's defaults cannot test a rule about declared types | D30 survived two commits because `I32` was `int` in the only project generating Go. The first project whose `I32` is `int32` found it immediately |
| [ ] | D29 | Host payloads carry `:template` and, for Go only, `:import` | kin never reads either — the shape is nome's invention, which is what lets Go need a header line the other three do not without kin learning what an import is |
| [ ] | D27 | A gate must hash before it regenerates | Regenerating overwrites the hand edit the gate exists to find. Found by breaking it: the gate reported `ok` and discarded the edit |
| [ ] | D28 | A gate whose input is empty fails rather than passes | Two of the drift checks passed by comparing nothing against nothing when their input command errored to stderr. "It said ok" and "it checked something" are different claims |
| [ ] | D26 | nome is a git repository, and `gen/` is committed | The roadmap's own workflow commits by explicit path, and P0.8's drift gate compares generated output against what is committed. A runtime build must not need babashka (SPEC 3.1) |
| [ ] | D25 | kin's generated code puts no blank line between top-level functions, and Go follows | Checked rather than assumed: flint's generated Rust does the same, and both `gofmt` and `rustfmt` accept it. Making Go the one target that differs would be a worse inconsistency than the missing line |
| [ ] | D24 | A hoist that would change WHAT RUNS is refused by name, not emitted | Verified wrong first in both cases. A named error beats output that compiles and means something else — and refusing now does not foreclose the rewrite later |
| [ ] | D23 | **The two maps stay separate; P0.3b is cancelled** | Its premise was false — `load-vocabulary` splices a vector, so a consumer lists `kin.lang` once and needs no extra config. And the split buys a named error (`declared for csharp java rust and not for :go`) that a folded `case` would replace with `No matching clause` mid-render |
| [ ] | D22 | Where a form differs from the other three by one line, Go gets an arm in the existing `case` and the Go map holds the base function | A second copy of forty lines is two things to keep in step. The split exists to report missing COVERAGE, not to force code apart — which is why 13 of 39 Go entries are the base map's own functions |
| [ ] | D21 | Go constants are `MixedCaps`, and `^:pub` picks the first letter | Effective Go and `golint` both reject `SCREAMING_SNAKE`, so emitting it verbatim would be a name no Go programmer writes — the not-worse rule. Go has no visibility keyword, so the name carries it |
| [ ] | D20 | Compound assignment fixed in the shared `base-compound`, not behind a Go branch | Adding a `:go` key cannot change what the other three emit, so the shared table is the honest place; a Go-only branch would imply a disagreement that does not exist |
| [ ] | D19 | Go's `let` is always `n := e`, never `var n T = e` | Go has no implicit conversion, so a tag disagreeing with the initialiser fails to compile under either spelling — the annotation protects against nothing and only adds noise. Found by the generated file changing, not by any compiler |
| [ ] | D18 | The Go map lives *inside* `lang.cljc`, as a second map in a vector, not in its own namespace | `declared-call` and four other helpers a Go `defn` needs are private to that file; a separate namespace means duplicating them or widening kin's API for an internal need |
| [ ] | D17 | **The Go shape vocabulary lives in kin, not nome** | Every kin consumer gets it, and it earns flint's gate and kin's suite as test consumers instead of nome's alone. Only project-specific vocabulary stays here |

---
| [ ] | D43 | A row index carries no memory of which table it came from | The RCDATA branch read a named entity's length out of `special-at` rather than `entity-at`. Different strides, so it would have taken the wrong bytes silently. Caught by reading rather than by a gate — the kind of mistake that argues for distinct accessors per table rather than a bare integer |
| [ ] | D42 | A probe that decides whether to emit must not itself emit | `a&amp;b` came out `charref, "a", "b"`: deciding whether to flush the pending text requires knowing whether this is a reference, and finding that out had already emitted one. The parse functions are pure and the caller emits |
| [ ] | D40 | Go's unit is `{:name <package> :qualified <import path>}` on the target, not a kin change | kin already carries both: `unit-import` reads `:qualified` for a header, `default-cross-unit` reads `:name` for a reference. The target describes its own language, as `:reserved` and `:local-name` do |
| [ ] | D41 | `emit` always emits every source, never one | A namespace resolves a reference against what another EXPORTS, and a generated namespace's exports exist only once it is analysed. `emit-all!` walks the DAG and is atomic over the batch |
| [ ] | D127 | `::slotted()` was implemented, found to be a different selector, and taken out | It is a pseudo-ELEMENT: the compound's other parts describe the SLOT and the element selected is the node assigned to it, so one compound has to be matched against two elements. The version that applied the argument to the element agreed on `::slotted(b)` and would have disagreed on `slot[name=a]::slotted(b)`, which is the shape anybody would actually write |
| [ ] | D128 | `::slotted()` is matched by taking it OUT of the compound: the rest of the compound tests the slot, the argument tests the element, and the combinator chain continues from the slot | It is a pseudo-element, so one compound describes two elements — D127 is why the obvious reading is a different selector. `chain-anchor` is the only place where the element the chain walks from is not the element the compound just matched, and `section > slot::slotted(b)` is the case that proves it must be |
| [ ] | D129 | A nested selector program is walked to an explicit `stop`, never to `op-end` | `:not(a)` writes its argument inline after a length, so the cell after it belongs to the ENCLOSING compound; walking to `op-end` read the outer selector as part of the inner one. `:not(p) > b` matched a `b` inside a `p` and `:has(b) > p` matched nothing. It survived because `:not` usually flips a wrong `false` back to a right `true`, and because WPT's corpus puts the functional pseudo last, where there is nothing after it to read |
| [ ] | D130 | `::part()`'s argument is a list of NAMES, held as a count and that many tokens, not as a selector list | The two have the same shape, so the parser could store one as the other — and then `::part(foo)` selects `<foo>` elements. `<ident>+` is the whole grammar, so `::part()`, `::part(.a)` and `::part(a, b)` are refusals |
| [ ] | D131 | `::part()` resolves `exportparts` by walking OUT through the host chain carrying a set of names, a level at a time in a scratch `Cells` | A part belongs to the tree it is written in, and a host renames it on the way out; the set is needed because one mapping may rename a part twice and an element may carry several. The host is not in doubt even so — the chain is fixed by where the element stands, so exactly one host stands in the rule's own tree, which is what the rest of the compound describes |
| [ ] | D132 | A compound holds at most one pseudo-element, only a user-action pseudo-class may follow it, and no combinator may follow the compound | Selectors 4, and nome accepted `::before::after`, `::before.x` and `a::before b` until `::part(a)::part(b)` made it look. `::slotted(x)::before` and `::part(x)::before` are the exceptions, because those two name an element in another tree and `::before` is that element's generated content |
| [ ] | D133 | `:hover`, `:focus` and `:active` get a code of their own, `ps-user-action`, though they answer the same as `:visited` and `:target` | They are as untrue in print as the others, which is why they shared a code — but they are the only pseudo-classes a pseudo-element may be followed by, and a rule cannot be written about a set the code cannot name |
| [ ] | D134 | Where a Go hoist would change what runs, the CONDITIONAL form moves it rather than the call refusing | `go-invoke` cannot know it is inside a short-circuit operand or a loop test, and the form that made the position conditional can. Each hands its sub-expression a private anchor and places what lands in it where the operand actually runs; when nothing lands, the old path runs and the output is byte-identical (kin `2669305`, and nome re-emits unchanged) |
| [ ] | D135 | SPEC §10 gains a third rule: where there is nothing to replace, a BET is sampled — one representative function per bet, written by hand in Rust and kept as a comparator | The first rule is about migration, and nome migrates nothing, so read literally it exempts the whole project. A comparator per function would cost more than the code it checks; a comparator per bet is what makes the bet falsifiable. The comparator holds the ALGORITHM constant, so the number means "what does going through kin cost" and not "is this the best algorithm" |
| [ ] | D136 | Materially worse is MORE THAN TWICE the comparator, and the ratio prints on every run whatever it is | A loop on a developer's machine cannot resolve twenty per cent, and a threshold it cannot resolve fails at random. Printing the number every run is what makes a drift from 1.0 to 1.9 visible long before it trips anything — the same discipline the corpora use |
| [ ] | D137 | A benchmark that reports a ratio must also be able to ATTRIBUTE it | The first run said the whole `cmap` path was 1.44x hand-written, and the plausible cause — the `Blob` port — was wrong. A second comparator doing identical work measured 0.97, which located the gap in one missing early return in nome's own source. Without the attribution row the report would have been "1.44x, cause unknown" and the guess would have been believed |
| [ ] | D138 | A host-linked form declares whether it can FAIL, in the target's ANSWER beside the template rather than in it | `^:throws` on a kin `defn` reaches every call site through the emitter `defn` registers; a host form registers a template, and a template describes a spelling — it cannot describe a return convention. So `port.ResourceGet(url)` came out assigned to one variable while the Go function returned two. Rust appends `?`, Go hoists and checks, Java and C# unwind (kin `8a4a0cb`) |
| [ ] | D139 | **kin never constructs a failure**, and P0.2e's question does not have to be answered | Every failure in nome originates at a PORT — a resource that will not load, a font that will not parse, a limit exceeded — and the host builds it in its own language's terms. kin only ever propagates, which it already did. This was the fourth possibility P0.2e recorded, and `resource-get` is the first case that tests it rather than predicting it: none of the three options that would have widened kin or published one target's internals was taken |
| [ ] | D140 | Whether a port can fail is compared across the four host trees, like its arity | A port made fallible in two languages and not in the other two COMPILES EVERYWHERE, because each target's code is internally consistent, and means something different in half of it. No generated call fails to build, so nothing but the comparison can see it — defeating one tree's `:throws` was checked to turn `bb hosts` red, naming all four sites |
| [ ] | D141 | URL parsing and base resolution are in KIN, not in each host | SPEC §5.3 rule 3 names the URL Standard, and a document engine resolves URLs constantly. Four hand-written resolvers would disagree about `..` past the root, a drive letter after `file:`, and whether `http://a@b@c/` has a username — and nothing would say so. 880 of 880 against WPT's corpus, and in the identity gate |
| [ ] | D142 | The three BUFFERING states of the URL parser are rewritten as scans | Scheme, authority and host all accumulate text and decide what it was at a delimiter, and an append-only arena cannot un-append. Reading to the delimiter first and then reading the run once gives the same answer — the authority is the proof, where the standard's per-`@` `%40` prepending and one encode-to-the-last-`@` agree on `http://a:b@c:d@e/` |
| [ ] | D143 | The path is stored as the standard SERIALIZES it — `/` then segment — rather than as a list of segments | *Shorten the path* becomes a truncation to the previous slash, and the serializer becomes a copy. A list would need allocation, which kin does not have, and a parallel array of offsets would be a second copy of a fact the text already carries |
| [ ] | D144 | An IPv4 number that OVERFLOWS saturates; it does not fail | `0x100000000` is a perfectly good number, and the reason the address is refused is that it does not fit in four bytes. Failing in the number parser made `ends in a number` answer false, which made it a domain name — accepted, where the standard refuses it |
| [ ] | D145 | `data:` is a DECODING and not a fetch, so it lives in kin and not in the registry | SPEC §5.3 dispatches by scheme and `data:` is the one scheme with nothing to dispatch to — the bytes are already in the URL. Putting it behind a resolver would mean four hand-written base64 decoders, and an image inlined in a document is decoded by every target |
| [ ] | D146 | MIME type parsing and serialization are their own kin module, not part of the `data:` processor | A `Content-Type` header carries one too, and P2.20's resolve phase will want it. The `data:` corpus is mostly a test of it already: 72 rows, and the ones that fail first are about parameter quoting rather than about `data:` |
| [ ] | D147 | The resource registry is written FOUR TIMES on purpose, and `bb resources` is what replaces the protection that costs | A registry is a map of closures, a cache is owned storage and a denial is a policy; none survives a vocabulary with no allocation and no closures. One scenario, four implementations, one answer line — and every line of the scenario is one of SPEC §5.3's rules being asked a question it could get wrong |
| [ ] | D148 | A resolver answers an OUTCOME, not an option: found, absent, denied, failed, no-resolver, bad-URL | SPEC §5.3 rule 5 — denial is distinct from absence, and a policy hook that conflates them cannot be audited. Go's is a struct rather than an interface for a second reason: a nil interface would make a resolver that forgot to answer look like one that found nothing |
| [ ] | D149 | EVERY outcome is cached, not only the bytes | "The same URL asked twice answers the same bytes" (rule 4) is the same rule as "asked twice and denied twice". A cache that remembered only successes would make a denial depend on how many times it was asked — and the scenario counts resolver calls, so the gate sees the cache working rather than taking its word for it |
| [ ] | D150 | A limit is counted at THE ONE PLACE the thing it bounds can grow | `dom/new-node` for nodes, `paginate` for pages, the registry for bytes. A counter kept anywhere else is a second answer to a question that function already knows, and the two drift the first time a caller forgets |
| [ ] | D151 | The limit KIND NUMBERS live in `kin/limits.kin`; the bound and its name stay in the host | The bound reads an environment variable and has a default, which is host work; which bound is a number kin and the host must agree about, and a number written twice drifts. `bb limits` checks the agreement from OUTSIDE — it sets `NOME_LIMIT_<NAME>` low and requires the breach, so a disagreement names a bound nothing reads |
| [ ] | D152 | A limits gate must prove the bound is quiet at its DEFAULT, not only that it fires when set low | A check that always fires measures nothing. And the bounds that count NOTHING print on every run, because a gate reporting only the wired ones would read as though the section were finished |
| [ ] | D153 | An attribute record carries a NAMESPACE (`af-ns`), and the stride is 6 | `xlink:href` on an SVG element is `href` in the XLink namespace: the name loses its prefix, so the two spellings are different lengths and the fact cannot live in the name. It also has to be separable for selectors — `[href]` must not match an `xlink:href` |
| [ ] | D154 | *Adjust foreign attributes* is a fixed LIST of names, not a rule about prefixes | `xml:lang` becomes namespaced and `xml:baaah` stays a name with a colon in it. A rule about prefixes would have got the second one wrong, and the corpus asks about exactly that |
| [ ] | D155 | A NUL is dropped in the DRIVER rather than in every mode — but after the token's kind is set, because foreign content REPLACES it where HTML ignores it | Twenty-one modes would each have to say the same thing, and `use-foreign` is the only thing that can tell the two rules apart. Deciding it before the kind was set meant the driver could not ask |
| [ ] | D156 | The document's QUIRKS MODE is its own state cell, not the doctype token's force-quirks flag | The token's flag is reset for every token; the document's answer outlives the doctype and tree construction asks it later — a `<table>` does not close an open `<p>` in quirks mode, which is why `<p><table></p>` nests. nome decides it from the force-quirks flag and the doctype's name only; the spec's list of 1999 public identifiers is an open item and saying so beats a table nobody checked |
| [ ] | D157 | The form element pointer is parser state, and `</form>` closes what it names rather than what is on top | HTML has no nested forms and the parser is where that is enforced. A `<table><form>` inserts the form and pops it in one step, so there is nothing on the stack to close and the pointer is the only record that one was opened. A `<template>` on the stack suspends the rule, because a template is a document of its own |
| [ ] | D158 | Two character tokens in a row are ONE text node, and the arena copies when it has to | The spec appends to the preceding Text node's data. Contiguous runs extend for free, which is the usual case — but an element's NAME goes into the same arena, so anything between two runs separates them. Copying both to the arena's end costs the older run's length once per interruption, where skipping the merge cost correctness |
| [ ] | D159 | A character RUN is split at its first non-whitespace character in the modes around the head | The spec processes characters one at a time and nome hands over runs. The two agree everywhere except where a non-whitespace character CHANGES THE MODE — `<html> a <frameset>` has to ignore the space, open the body, and then insert `a ` |
| [ ] | D160 | "Has an element in scope" is NAMESPACE-AWARE, and the foreign scoping elements are the integration points | The spec's lists name elements, not tag names: an HTML `<title>` stops nothing and an SVG one stops everything. The generator's scope list held both until the SVG corpus asked for `<svg><tr><td><title><tr>`, where the SVG `title` is an integration point and the `tr` inside it has no HTML `td` in table scope — so it is ignored rather than closing a cell |
| [ ] | D161 | Newline normalisation happens in `text-span`, not in the tokenizer | The spec normalises the input STREAM before tokenizing, and a `Blob` is read-only — but every character that reaches the tree comes through one function, so doing it there is the same answer. The `<pre>` newline rule then has to read a CR as a newline itself, and `\r\n` as one newline of two bytes |
| [ ] | D162 | A character run is SPLIT where the mode changes and FILTERED where it does not | Around the head the first non-whitespace character switches the mode, so the run is cut at it. In the frameset modes nothing changes, so every whitespace character is kept and every other dropped — `<frameset> te st` holds two spaces. Both come from the same mismatch: the spec reads characters one at a time and nome hands over runs |
| [ ] | D163 | The `<a>` start tag removes the open `<a>` from the list and the stack even when the adoption agency did nothing | The spec says "if the adoption agency algorithm didn't already remove it", and the algorithm returns having done nothing when the formatting element is on the stack but NOT IN SCOPE. `<a><table><a>` is that case — a table stops a default-scope walk — and without the removal everything after the table nests inside the first `<a>` |
| [ ] | D164 | Every element CATEGORY the parser tests — special, scope, template — is namespace-qualified, and the generated tables hold the HTML half only | The spec's lists name elements, not tag names. The foreign halves are the integration points and are read off the flags that already name them. Three tables had the same bug and each showed up as a different symptom: a `desc` reparented out of an `em`, an HTML `<title>` stopping a scope walk, and an `<svg><template>` answering every question the HTML one should |
| [ ] | D165 | The adoption agency's bookmark is a MARKER BETWEEN TWO ENTRIES, not an index into a fixed list, so removing an entry below it shifts it down — and `insert-at` clamps a position past the end besides | The spec describes the bookmark positionally and nome stores it as an index, which is only the same thing while the list does not change length. The inner loop removes an entry after three rounds, and `<a><b><big><em><strong><div>X</a>` then inserted one past the end and panicked. The clamp in `Cells` is a GUARD and not a rule: the bookmark is always inside the list when the algorithm is right, and a parser that gets a malformed document wrong is bad where one that crashes on it is worse |
| [ ] | D166 | A `<html>` START TAG IS AN ATTRIBUTE MERGE FROM EVERY INSERTION MODE, and each mode that sees one hands it to `in body` rather than answering itself | The spec writes "process the token using the rules for the in body insertion mode" in mode after mode, and that is not a convenience — the merge has to consult the template stack and the root element, which only `in body` knows. Five modes were dropping it, and `before head` was not even dropping it: it fell through to `anything else` and implied a `head` |
| [ ] | D167 | A RUN OF NO CHARACTERS IS NO NODE, guarded in `insert-run` rather than at the caller | An empty `<![CDATA[]]>` is the only token that carries an empty run today, and both halves are right about it: the tokenizer saw a CDATA section and says so, and the tree has nothing to show for it, because a text node holding no text is not a thing the DOM has. Put at the insertion primitive so no future token can make one either |
| [ ] | D168 | "Parsing template contents" and "the fragment context element is a select" are questions about the FRAGMENT CONTEXT, not about the stack, and nome asks them with `context-is` rather than with a scope walk | The context element is deliberately not on the stack of open elements, so every walk misses it — and the spec's wording in these five rules ("the parser is parsing template contents", "if the parser's fragment context element is a select element (fragment case)") is the rule and not a paraphrase of one. It is the whole difference between `<form><form>` in a document, where the second is dropped, and the same markup set on a template, where it is not |
| [ ] | D169 | `<input>` is the ONLY start tag that still closes an open `<select>`; `<keygen>` and `<textarea>` no longer do | They did, in the `in select` insertion mode the spec removed. When those rules moved into `in body` the `input` entry kept the select clause and the other two did not, and nome had carried all three across. Following the spec as written rather than the mode it came from |
| [ ] | D170 | An "any other end tag" in foreign content walks down only to the FIRST HTML ELEMENT and then hands the token to HTML content, rather than searching the whole stack for the name | The spec's loop ends at an HTML element deliberately: an HTML `<table>` under an `<svg>` is not what a `</table>` written inside the SVG means. Walking past it had three faces — `<table><caption><svg><g>foo</g></table>` popped the table out from under its caption, `<div><svg><path><foreignObject><math></div>a` popped the div where `in body` ignores the `</div>` because a `foreignObject` blocks the scope walk, and `<g></path>X` on an `svg path` context popped the `g` |
| [ ] | D171 | An element name the tag table does not have is compared as TEXT, not as an id | Every unknown name interns to -1, so the ids say `<asdf>` and `<menuitem>` are the same element: `<menuitem><asdf></menuitem>x` popped the `asdf` as though it were the menuitem and left the menuitem open. The token's name goes into the arena for the comparison and comes straight back out, which is the same trick `add-attrs` uses for a repeated attribute. The adoption agency keeps the id-only path, because its subject is always a formatting element and always has one |
| [ ] | D172 | Quirks mode is a GENERATED TABLE of sixty-three dead DTDs, extracted from the spec into `kin/scripts/tagnames.py` and emitted into `nome.tags` beside the element names | It is the same kind of thing as the element names — a closed set of strings the parser compares against — so it belongs in the same file and is a table there rather than sixty-three literals in the parser. Extracted rather than typed. The two `-//W3C//DTD HTML 4.01` prefixes are one row with a kind of their own, because the system identifier decides between quirks and limited quirks and two rows would have to disagree. LIMITED quirks changes nothing the parser does, and is recorded anyway: the doctype is the only place it can be decided |
| [ ] | D173 | A FRAGMENT PARSE HAS NO APPROPRIATE END TAG, so a raw-text or RCDATA run started by the context element is never closed — and `build-fragment` no longer takes the context element's name at all | The "appropriate end tag" is the one matching the LAST START TAG THE TOKENIZER EMITTED, and the spec's fragment algorithm sets the tokenizer's state without ever setting that tag. Passing the context element's name invents a start tag the document never wrote: `innerHTML` on a `<script>` given `<!-- inside </script> -->` has to keep the whole thing as script text. Dropping the parameter rather than passing a zero length is the honest form — a dead argument invites somebody to pass something |
| [ ] | D174 | `<selectedcontent>` is filled ONCE, when the parse is over, rather than on every `option` pop, `selectedcontent` connection and selection change the spec hangs it off | The three hooks exist because the DOM can change between them and a script can watch it happen. nome runs no script (SPEC §4), so the only observable is the finished tree — and all three establish the same invariant, that the enabled `selectedcontent` holds a copy of the selected option's children. Each clone replaces all, so the last wins and the last is the option that is finally selected. It also keeps the pop path alone: `pop-node` is called from forty places and has no arena to clone into. The selectedness setting algorithm reduces to one question asked of the finished list — the last option carrying `selected`, or the first that is not disabled |
| [ ] | D175 | A declaration is dropped for failing its property's grammar in a SECOND PASS over the built stylesheet, not inside `build` — and the rule is `@supports`'s, exactly | CSS drops an invalid declaration at parse time and nothing nome builds can tell the difference: there is no CSSOM here to watch a half-built sheet. What the split buys is that `nome.sheet` does not depend on the grammar, the matcher, the property table and the colour table to read a stylesheet — four modules and a hundred thousand cells of tables that a tokenizer test has no use for. The rule is the same one `@supports` answers because that IS the definition: `@supports (p: v)` is true exactly when a stylesheet that wrote `p: v` would keep it. The three cases that are not the grammar: a custom property is kept whatever it says, an unknown property is dropped, and `cannot say` is kept |
| [ ] | D176 | A colour corpus is VENDORED FROM THE COMPUTED-VALUE TESTS, not the parsing ones, and `bb color` gates the Color 3 half of it only | `<color>`'s grammar comes from webref and is already Color 4's, so `lab()`, `oklch()` and `color-mix()` parse today and a parsing corpus would score them green while nome cannot produce a single channel of one. The computed tests ask the open question. And the new half does not gate until it is green, on P2.6e's terms: a corpus that becomes a gate before it passes is a corpus chosen to agree with the implementation |
| [ ] | D177 | `hwb()`'s white and black are NOT clamped before the grey is taken | The spec's algorithm divides the white by the white plus the black, and clamping each to 100% first throws the RATIO away: `hwb(0 200% 100%)` is the grey two thirds of the way up, and clamped it is the grey halfway up. The clamp belongs at the end, where every channel is clamped to the sRGB range anyway |
| [ ] | D178 | A math function standing in a colour channel is a NUMBER and only a number, and the colour half of `nome.cssvalues` moved below the math half so it could call it | The math layer has two sorts, number and length. A percentage inside a `calc()` resolves against a BASIS, and a colour channel's basis is its own range, which nothing has told the math layer about — so `rgb(calc(50%), 0%, 0%)` is refused rather than guessed at. A `calc()` hue is refused for the same shape of reason: an angle is a type nome has not got. The move is kin's rule showing through — a function must be defined before a use that cannot defer — and it cost six shared helpers being hoisted above both halves; `bb color`'s Color 3 rows are the proof the move changed nothing |
| [ ] | D179 | `:defined` is decided by ONE test — is this a valid custom element name that nothing registered — and nome keeps no list of known element names | `:defined` matches an element that is not an undefined custom element, and a name that cannot be a custom element name can never be one: `<foo>` is an `HTMLUnknownElement`, which is defined and always was. A list of known HTML, SVG and MathML elements would be a list to get wrong, and the parser's tag table is not one — it holds the 166 names tree construction tests for, not every element there is. What the rule does need is HTML's `valid custom element name` production written out, `PCENChar` ranges and all, and the eight names the spec reserves — `font-face`, `missing-glyph` and the rest, which have dashes and are ordinary SVG and MathML elements |
| [ ] | D180 | `ancestors` CROSSES a shadow boundary and `root-of` STOPS at one, and `live` crosses it too | A shadow root's parent is its host, so an element inside expanded output is genuinely inside the element that produced it — an `<x-figref>` written by an `<x-figure>`'s expander is still inside that figure, and a contextual expander that could not see that would be useless. But the TREE it is rooted in is the shadow root, which is what makes it a tree of its own and what `:host` and `::slotted()` are about. Two questions, two answers, and naming them separately is cheaper than one function with a flag |
| [ ] | D181 | An element is NEVER EXPANDED BEFORE ITS ANCESTORS ARE, and `ctx.expand(X)` expands the chain above `X` outermost-first rather than reaching under it | SPEC §2.0.2 gave pre-order for the base walk and left a forced expansion to run "wherever it sits", which lets a child's expansion land inside a parent that has not run — and then be replaced when the parent does. Outermost-first removes that, and it nearly removes the disconnection case with it: the only mutation an expander can make outside itself is to replace its own children, so a requester can only be orphaned by an ancestor, and under this order an ancestor has already run by the time the requester is reached. It needs §2.0's optional shadow root to count as expanded, or a component that declines one would stall the order |
| [ ] | D182 | What a resource cache holds is the PARSED FORM and not only the bytes, keyed by the resolved URL | §2.0 makes it ordinary for a component vocabulary to link its stylesheet from every instance, so the same sheet is reached once per element rather than once per document. Caching bytes alone turns four hundred `<x-card>`s into four hundred parses of identical bytes and four hundred identical arenas. The key is the one rule 4 already uses, so the two caches answer the same question at two depths and cannot disagree about what "the same resource" means |
| [ ] | D183 | The annotation escape uses the STANDARD base64 alphabet and not base64url, amending SPEC §2.0.1 | base64url exists to be safe in a URL and a filename, and spends `-` and `_` to buy back `+` and `/`. What this has to be safe in is an HTML comment, where `+` and `/` are unremarkable and the forbidden sequence is `--` — so base64url is the one alphabet that can produce exactly the thing the escape exists to avoid. The standard alphabet contains no `-`, so an encoded payload can never contain `--`, never begin `->` and never end `-`: met by construction rather than by a check that could be forgotten |
| [ ] | D184 | What forces an encoding is a CLOSED LIST, and `b64:` is on it | A payload that begins with `b64:` is encoded even though it is otherwise legal in a comment, because writing it verbatim would have a reader decode it — and a round trip that changes the payload is not one. The rest of the list is HTML's: contains `--`, ends with `-`, begins with `>` or `->`. It has to be closed and it has to be forced rather than free, because two runs given the same state must write the same comment (SPEC §7), and any latitude is somewhere they could differ |
| [ ] | D185 | "kin holds no closures" was WRONG TWICE, and SPEC §2.0.3 now says the core holds none BY CHOICE | The first claim was that kin forbids closures. It does not — `kin.lang` ships no lambda form, but a vocabulary is a map of forms a user writes. The second was that `nome.lang`'s tags settle it. They do not either: a tag names a HOST TYPE per target — `Cells` is `*port.Cells` in Go and `&mut crate::port::Cells` in Rust — and `@kin:link:form:` annotations in the host source make that type's operations kin forms, so an `Expander` tag over a Go `func` or a Rust `Box<dyn Fn>` would work, with the type in the target and the algorithm in kin. What nome actually does is name the embedder's thing by a KEY and reach it through the port — a resource by its URL, an expander by its tag name — so the host owns the table and the core never holds a LIFETIME, which is what four targets disagree about most. flint is not a counterexample: its `TY_CLOSURE` is a Clojure closure held as an object in flint's own heap, an interpreter managing closures as data |
| [ ] | D186 | The expansion decision takes TWO registries — what is registered now and what the document recorded — and a tag the document's registry never listed is STALE rather than skipped | SPEC §2.0.1's staleness rule is "the token recorded must equal the token registered", and the recorded token is per TAG, in the registry comment, not per element — one expander expands every instance of its tag in a pass, so repeating it per element would be bulk with no extra information. That makes it a comparison between two registries rather than a lookup in one. An element annotated as expanded whose tag the document's registry never listed has no recorded token at all, and no token is a token VALUE rather than an absence, so it cannot equal one: re-expand. The case that does skip is the other way round — nothing registered NOW, where there is nothing to compare against and SPEC says the document is trusted |
| [ ] | D187 | The expansion walk ENTERS SHADOW ROOTS, and a shadow root is visited after its host and BEFORE the host's light children | An expansion introduces custom elements into a shadow root and nowhere else — an expander's output is a shadow root — so a walk over child lists alone would reach the fixpoint with work left to do. Where the shadow content sits in document order is a question SPEC §2.0.2 does not ask, and any fixed order would be deterministic; this one is the order of the document nome would WRITE, since SPEC §2.0's own example serializes the `<template shadowrootmode>` before the light `<p>body</p>`. So "document order" means one thing whether it is asked of the tree or of the text, which is the property worth having |
| [ ] | D188 | An expander's answer is applied CHILDREN FIRST, then the shadow root, then the annotation — and the order is not free | The annotation has to end up the FIRST child (SPEC §2.0.1), so it is written after the children it precedes rather than before them. The shadow root sits between the two in the serialized form but is not a child at all — it hangs off `nf-shadow` — so replacing the children cannot disturb it and the two steps are independent. Both an author's shadow root and an older annotation are replaced, which SPEC says of the first in those words: the expander is the authority on what this element's shadow should be |
| [ ] | D189 | `build` and `build-fragment` EMPTY their scratch arenas rather than requiring them to arrive empty | An entry point whose contract is "hand me something you have not used" is a trap, and it sprang the moment expansion parsed two fragments in a row with one set of scratch: the second parse began with the first one's stack of open elements still on it, and answered `<slot></slot>` with a whole `<head>` and `<body>` wrapped around it. `state-init` now empties `st` too, because a second init that only pushed a second header would leave `tms-count` measuring the first one. The arenas that OUTLIVE a parse — nodes, attrs, text — are deliberately not cleared, because a caller parsing a second fragment into the same tree means to keep the first |
| [ ] | D190 | There is NO EXPANDER PORT: the host owns the expansion loop and kin owns the order, as a state machine the host steps | The call that would have needed a port goes the other way. An expander's answer is HTML, the parser reads a `Blob`, and `nome.lang` has no way to build one from an arena — so the host passes the three parts in to `xd-apply` rather than kin fetching them out. That also puts the stack where SPEC §2.0.3 wants it: a host that can block never sees a continuation because it holds the stack itself. What the host cannot be trusted with is the ORDER, since SPEC §7 depends on it and four loops would be four chances to get it wrong — so `xd-next` / `xd-force` / `xd-apply` is a state machine rather than a pair of helpers, and the host cannot expand out of turn, skip the cycle check or forget to count, because none of those is its to do |
| [ ] | D191 | The set of expansions that may be prepared at once is named BY THE DRIVER, not chosen by the host: every element waiting that has no waiting ancestor | SPEC §2.0.3 promises that a slow data source is not serialised behind a slow file, and with one element at a time that promise is empty — a host that cannot block awaits once per element. So the driver hands out a set. The condition is what makes it safe: an element whose ancestor is waiting is excluded because the ancestor goes first, so no two members are related, and an expander can only replace its own children — expanding one member therefore cannot disconnect another. Letting the host pick the set would have made that property its problem, and it is exactly the property SPEC §7 rests on here |
| [ ] | D192 | The cascade is a CANDIDATE ARENA and one forward pass, not a sort | Every declaration that applies to the element is appended as a five-cell row and `cc-winner` walks the rows once, keeping the best. A sort is what §6.1 describes and what a language with a comparator would write, but kin has no allocation and no swap: sorting rows in place needs a scratch row, and sorting indices needs a second arena the size of the first. The forward pass needs neither, and it answers the only question anything asks — nothing in nome wants second place, and a declaration that lost is a declaration that does not exist. The cost is that the arena holds every candidate rather than one per property, which is bounded by the sheets and so is already bounded by SPEC §5.5 |
| [ ] | D193 | The first four steps of §6.1 pack into ONE INTEGER, and importance reverses both the origins and the contexts | `cc-rank` is `(precedence * 2048) + (context term * 2) + style bit`, with specificity kept as its own cell because it is 30 bits wide. Packing is what makes the forward pass a pair of integer comparisons instead of a four-way cascade of branches, and four-way branches are where an ordering gets lost. The flip is the part worth naming: §6.1 orders the origins UA → user → author for normal declarations and author → user → UA for important ones, and it orders encapsulation contexts outer-first normally and inner-first for important. Those are the same rule said twice, so `cc-precedence` and `if-flip` each write it once and no comparison anywhere else has to know about importance |
| [ ] | D194 | Specificity is the MATCHING selector list member's, not the rule's highest | A rule is a list of selectors and §6.1 is about the selector that matched, so `#other, p { color: red }` applies to a `<p>` with the specificity of `p`. `best-spec` therefore walks the rule's list, runs the matcher on each member, and takes the highest specificity among those that MATCH — not the highest in the list. The corpus asks it from both sides, because an implementation that takes the whole rule's highest and one that takes the first member's each get exactly one of those two rows wrong |
| [ ] | D195 | An invalid declaration is not a candidate at all, rather than a candidate that loses | D175 settled that validity is a pass over the parsed sheet; this is what that buys. The cascade never asks whether a declaration is valid, because by the time it sees the sheet the invalid rows are gone — which matters because an invalid declaration is often the LATER one, and a cascade that had to reject it would be re-deciding validity at every candidate. The corpus's `an invalid declaration never applies` case is the one that fails if the pruning is skipped, so the harness pruning before collecting is part of the test rather than a convenience |
| [ ] | D196 | Order of appearance is the ROW INDEX, and the tie goes to the later row | §6.1 step 6 needs a document order over declarations, and the arena already has one: the caller adds sheets in the document's order, a sheet's declarations are in written order, so a candidate's index IS its order of appearance. Nothing has to be recorded for it. The consequence is that the tie rule lives in exactly one place — `cc-beats` answering yes when rank and specificity are equal — and mutation testing confirmed it: the forward walk only ever asks with the later candidate on the left, so a comparison that answered no on a tie is the single change that turns `the last of two identical wins` red and nothing else |
| [ ] | D197 | An inline `style` attribute is parsed as a DECLARATION LIST into one selectorless rule, and collected through its own door with no specificity | CSS Style Attributes makes the attribute a declaration list, not a stylesheet, which `sheet/build` already has a mode for -- so `build-style` is `build` with a different job mode and a `rk-style` root, and a `{` in the attribute is a bad declaration rather than a rule. The root is left WITHOUT A SELECTOR deliberately: `cc-collect` skips a rule whose `rf-sel` is -1, so handing a parsed attribute to the wrong collector gathers nothing instead of gathering it at the wrong tier. And `cc-inline` is a separate function rather than a flag, because §6.1 step 3 is a TIER -- an inline declaration beats every author rule of the same importance however specific, so specificity is not zero by coincidence, it is never asked. The origin is always author: a UA sheet has no element to attach to |
| [ ] | D198 | The cascade walks the rule TREE in document order, not the rule arena in index order | `sheet/build` is a worklist (D83), so a rule's ARENA INDEX is the order it was BUILT and not the order it was written: an at-rule's body becomes a later job, so `@media all { p { color: red } } p { color: blue }` numbers the red declaration second and an index walk gave it the later row. Order of appearance is D196's row index, so getting the walk wrong got the sixth step of §6.1 wrong -- silently, and for every stylesheet with an at-rule in it. The walk descends `rf-first-kid` and `rf-next` and climbs `rf-parent`, which costs no arena and has no depth limit to get wrong, because rule 0 has neither a parent nor a sibling and so stops the climb on its own. It is also the only walk that can express an at-rule CONDITION: a false `@media` prunes a subtree, which an index walk cannot say |
| [ ] | D199 | A CASCADE LAYER BELONGS TO AN ORIGIN, not to the sheet that named it | Two author stylesheets that both say `@layer a` mean the same layer, so the registry has to outlive the sheet: `ly-scan` is called once per sheet and accumulates, `ly-order` once after all of them. That ordering is also why nothing can be collected until every sheet has been read -- a layer's slot is not known until the last sheet that might name it has been seen, which turns the harness's one loop into three. And it is why a layer name is COPIED into a text arena rather than kept as a token range: the sheet whose bytes held the name is not the sheet asking about it |
| [ ] | D200 | §6.4.2's layer order is a POST-ORDER walk of the name tree, and it is computed rather than stored | "Sorted by the order in which they first are declared, with nested layers grouped within their parent layers before any unlayered styles of the parent" is exactly post-order: a layer's sublayers get slots before the layer does. Declaration order is NOT the answer and differs whenever a sublayer is declared after a sibling of its parent -- `@layer a; @layer b; @layer a.c { }` declares `c` last and sorts it FIRST. So a row's index is declaration order and `ly-order`'s slot is cascade order, and the two are kept as separate things rather than one field that means both. The walk needs no stack: a layer holds its parent, `first-child` and `next-sibling` are scans, and layers are few enough that the scan is worth more than the asymptotics |
| [ ] | D201 | UNLAYERED IS THE TOP SLOT rather than a special case, so the importance flip handles it for free | A declaration outside every layer sorts after every layer, which is a fact about a number once unlayered is given the largest slot there is. Then `layer-term` reversing with importance -- later wins normally, earlier wins when important -- also makes an important unlayered declaration lose to every important layered one, with nothing written for it. The ceiling is a clamp and not a wrap: a document with more layers than slots has its last ones tie at the top and fall through to specificity, where a wrap would let one of them beat the author's own unlayered rule, which is a wrong answer rather than a coarse one. `layer-term` and `ctx-term` flip in OPPOSITE directions and that is not an inconsistency -- importance hands the decision to whoever is further from the element's own author, and "later" and "inner" point opposite ways along that |
| [ ] | D202 | The cascade's winner and the SPECIFIED value are separate files, and what the resolver answers is a ROW rather than a value | `cv-specified` hands back the style arena row whose declaration is the specified value, or `cv-initial`. Deciding WHICH declaration needs only the tree and the property table; turning a declaration into a computed value needs the value layer -- so they are two files and the boundary between them is a row index. That also keeps `nome.computed` free of any `Blob`: the CSS-wide keyword is decoded once by whoever adds the row, and the walk is arena work and nothing else. The cost is that the caller has to fill the arena for every element before asking about any one of them, which is the shape a real engine has anyway -- cascade top-down, then resolve |
| [ ] | D203 | An inherited property with no declaration SHARES ITS BRANCH with `inherit` | §7.1 says the specified value of an inherited property with no cascaded value is the parent's computed value, which is what `inherit` says explicitly -- so they are one branch rather than two. Written separately they would have been two chances to disagree, and the disagreement would have been invisible: every ordinary document exercises the first and almost none exercises the second. The same reading is why `unset` reads the property table's inherited flag instead of carrying a list of which properties inherit |
| [ ] | D204 | `revert` moves DOWN AN ORIGIN, not up the tree, and the style arena holds a second kind of row for nothing else | §7.2 rolls a declaration back to the cascaded value of the earlier origin, which is the cascade re-run with the later origins removed. Because the rank orders importance, context and layer INSIDE an origin exactly as it does across them, that re-run is `cc-winner`'s own walk with a filter on it -- `cc-winner-in` -- rather than a second set of rules. The style arena therefore holds the cascade's winner AND each origin's own winner, told apart by a field, and the candidate arena carries its origin as a field rather than leaving it to be unpacked from the rank, because the rank packs origin and importance into one precedence and inverting a six-way mapping per lookup is a thing that can be got wrong. THE CEILING IS EXCLUSIVE AND CHECKED: mutating it to inclusive did not turn the gate red, it made it hang, so the walk tests that the ceiling strictly falls rather than assuming it |
| [ ] | D205 | The ORDER of a shorthand's longhands is DERIVED FROM A STATED RULE, because mdn records which longhands a shorthand has and not in what order it assigns to them | The generator's own header credited mdn with recording the expansion, and it records half of it: `margin` comes back bottom, left, right, top -- ALPHABETICAL -- and `inset` comes back top, bottom, left, right, which is neither alphabetical nor the value order. A cascade that walked that array would put `margin: 1px 2px`'s second value on the left. So `properties.py` derives the order and emits the list in VALUE order for the shapes it recognises, from two rules it states and asserts: a BOX is `{1,4}` over four longhands whose names each carry exactly one of top/right/bottom/left, ordered TRBL, which CSS Box uses uniformly; a PAIR is either a syntax that NAMES its two longhands and so states their order, or `{1,2}` over two longhands differing in one word that is `start` in one and `end` in the other. 8 and 25 properties. Everything else is shape 0 and is not expanded, because the order would be a guess -- and reading mdn's array directly turns 13 assertions red, which is what says the rule is load-bearing rather than tidy |
| [ ] | D206 | A shorthand's longhands are spliced in WHERE THE SHORTHAND WAS, and the shorthand is unlinked | Order of appearance is the row index (D196), so `margin: 1px; margin-top: 9px` and `margin-top: 9px; margin: 1px` answer differently -- and appending the four longhands to the end of the rule makes the first of those wrong. `sheet/insert-decl` therefore splices into the declaration list while the RECORD still goes to the end of the arena, which is the difference between an arena and an array, and `drop-decl` unlinks the shorthand the way `prune` drops a declaration: the record stays and stops being reachable. Their order among THEMSELVES is not observable -- they are different properties, so no cascade comparison ever puts two of them against each other -- which mutation testing established and the comment now says, having first claimed the opposite |
| [ ] | D207 | Two harnesses had the property row's WIDTH TYPED INTO THEM, and adding a field is what found it | `kin/scripts/tables` divided the cell count by 7 and `kin/scripts/props.go` did the same in three places. Taking the row to 8 made the first report 565 rows against 495 -- a failure with the right cause and entirely the wrong number -- and made the second walk 565 rows of a 495-row table and panic. Both now derive the width: the gate reads the `:stride` declared next to the data, and the harness uses the last field's index plus one, which `nome.propname` declares. A number that exists in two places is a number that will eventually exist in two versions, and a GATE holding the second copy is the worst place for it -- it was reporting a real disagreement between two tables that did agree |
| [ ] | D208 | The FONT-SIZE CHAIN is the host's loop, and `abs-length` takes a TOKEN RANGE rather than a declaration | `font-size: 2em` is twice the PARENT's computed size, so an element's own size is not knowable until its ancestors' are -- and the cascade's winner names a SHEET, which kin has no way to index into because each sheet is its own set of arenas. So the split is D190's again: the host walks the document in order and knows which sheet a winner came from, kin knows what to do with the tokens. `ctx-fill` is the other half of the same boundary -- the three fallbacks CSS Values 4 states (`ex` and `ch` at half an em, `ic` at one em) are derived once in kin so that four hosts cannot derive them four ways, and `cap` and `lh` stay parameters because the spec's fallback for one is a font metric and the other is a cascade answer |
| [ ] | D209 | A declaration is computed in the context of THE ELEMENT IT WAS WRITTEN ON, not the element asking -- a design error the corpus caught before it shipped | Inheritance passes the COMPUTED value, so with `#a { font-size: 10px; letter-spacing: 1em }` an inheriting child whose font size is 20px has letter-spacing 10px: the `1em` was resolved where it was written. The obvious implementation resolves the winning declaration in the ASKING element's context and answers 20px, and every other row in the corpus passes against it. The fix needed nothing remembered -- the style arena row already names the element the declaration was found on, so the context is looked up by that. It is the kind of error that would have surfaced as a layout bug three phases later, and what found it was writing the row for the case that distinguishes them |
| [ ] | D210 | A BARE colour value has no context and one reached through the CASCADE has one, and the bare-value door is what empties the context | `parse-color` used to zero the math context with a comment saying a colour has no font and no containing block. That is true of a colour value on its own and false of one the cascade found on an element -- and the WPT computed-value tests are built on the difference: 38 rows put `sign(1em - 10px)` inside a channel precisely to make a colour depend on a font size. So the zeroing moved to `parse-color`, the whole-list door, and `parse-color-range` takes a token range and whatever context the caller holds. The range is what a declaration is, for the reason D208 gives. The 16px the colour gate supplies is not a convenience either: it is READ BACK OFF THE EXPECTATIONS -- a hue of 60 from `calc(50deg + sign(1em - 10px) * 10deg)` says the sign is +1, so `1em` exceeds `10px` |
| [ ] | D211 | The LEGACY comma syntax of `rgb()` requires its three components to agree about number or percentage and THE MODERN SPACE SYNTAX DOES NOT | Color 4's grammar is `[<number> | <percentage> | none]{3}`, one choice per component, so `rgb(0% 0 0%)` is a colour and `rgb(0%, 0, 0%)` is not. nome required agreement in both, under a comment that said the spec requires it -- which is true of the comma form and was applied to the space form as well, so a correct reading of half the rule was generalised to the whole of it. A vendored row asking for `rgb(0% 0 0% / …)` is what found it, and the commas are where the distinction already lived: `sep1` says which form it is. Mutation testing pins it from both sides -- requiring agreement everywhere loses that row, requiring it nowhere loses four |
| [ ] | D212 | A PERCENTAGE IS A SORT IN THE MATH LAYER, not a length waiting for a basis | `eval-math` resolved a percentage against `cx-basis` and refused it when there was none, which is right for `width: calc(50% + 10px)` and wrong for `rgb(calc(50% + 10%), 0, 0)`: a colour channel HAS a basis -- its own range -- and that basis is not a LENGTH, so telling the math layer about it through `cx-basis` would be telling it something false. So a percentage with no basis now stays a percentage, and its consumer converts it. The basis is what chooses between the two sorts and nothing else, so every caller that had one behaves exactly as before -- which is what let the change land without moving `bb lengths`, `bb values` or `bb absolute`. Two scales meet at `chan-value`: the math layer carries a percentage as a FRACTION, because that is what multiplying by a basis wants, and a channel wants it PER CENT, so the hundred is applied there -- in the layer whose scale has no arithmetic reason to be what it is |
| [ ] | D213 | An angle in the math layer is DEGREES AT `one`, the math layer does NOT WRAP, and the hue is what wraps | The scale is the one `angle-degrees` already answers a bare hue at, so a hue read off a token and a hue computed by a `calc()` are the same number in the same unit -- no conversion at the consumer and no second scale to get wrong. Millidegrees would have bought range and cost that. What the choice does cost IS range: a turn at `one` times 360 is most of an i32, so `turn` clamps its input at 5.9 and `rad` at 11.9, and the result clamps at 1200 degrees. Every hue is inside that because a hue wraps. AND THE WRAP IS THE DIVISION OF LABOUR: `angle-of` must not wrap, because `calc(2turn + 50deg)` needs both terms whole and wrapping mid-sum turns two additions into a wrong answer rather than a large one; `hue-degrees` must, because a hue is an angle modulo a turn. So `angle-degrees` keeps wrapping FIRST for a bare token, where it is exact for any magnitude, and the calc path clamps instead -- two behaviours for two situations rather than one compromise for both |
| [ ] | D214 | A custom property's cascade key is NEGATIVE, `-2 - index`, so that every existing test of a property key keeps meaning what it meant | A custom property has to cascade by name -- `propname/property-row` answers -1 for any name with no row, so `--a` and `--b` would share one key and fight over one winner. Numbering them ABOVE the table would have been the obvious choice and would have broken every `< 0` in the engine into a bug: `shorthand/one-decl` refuses to expand a negative property and `values/decl-keeps` refuses to grammar check one, and both are right about a custom property for the same reason they are right about an unknown one. Numbering them below -1 keeps `>= 0` meaning a property the table knows and `-1` meaning a name CSS has not got, and neither file had to be told anything. What it does cost is that `propname/inherits` must not be asked -- kin does not bounds check an arena read -- so `computed/inherited` answers for a custom property first, which is also where the rule that every custom property inherits belongs |
| [ ] | D215 | `var()` SUBSTITUTION IS TEXT SURGERY AND IT IS THE HOST'S; kin says which `var()`, what it names, and where its fallback is | A `var()` in one sheet may name a custom property declared in another, so the replacement tokens come from a different `Blob` -- and a token record is a byte offset into ONE blob, so a spliced stream would have to carry a blob tag on every token. `nome.lang` cannot build a blob from an arena either (D190). So the split is D190's and D208's: kin owns the analysis and the ORDER, the host owns the splice and re-tokenizes. THE DEPTH IS BOUNDED BY THE HOST because `--a: var(--b)` with `--b: var(--a)` is legal CSS to write and an engine that followed it would not stop -- CSS Variables calls that invalid at computed-value time, which is a third answer beside valid and dropped |
| [ ] | D216 | An at-rule condition MARKS its subtree rather than pruning it, because SPEC §5.3 rule 7 caches the PARSED sheet and a medium is not a property of a sheet | Unlinking a false at-rule's subtree from the rule tree is the obvious implementation and needs nothing downstream told. It bakes one medium's answer into an arena that rule 7 says is shared -- the same parsed stylesheet is asked about a page and a screen, and a print engine renders both. So `cd-mark` writes one cell per rule and `cc-collect` reads it, which costs a cell per rule per medium and keeps the sheet a sheet. THE MARK PROPAGATES DOWN IN ONE COMPARISON because the walk is in document order: a parent is always marked before its children, so a child reads its parent's answer instead of walking up. And `@container` is deliberately NOT evaluated -- its condition needs layout, and answering `false` would silently drop content that belongs on the page, where leaving it in shows too much rather than too little. An unmarked rule applies, so a caller that passes an empty arena gets everything, which is the same direction |
| [ ] | D217 | The document base is LOCATED in kin and RESOLVED through the URL parser, and an unparsable `<base href>` is ignored | HTML's rule is one sentence with two halves that are each easy to drop: the FIRST `<base>` element THAT HAS an `href`. Dropping the first half makes a later `<base>` win; dropping the second makes `<base target=_blank>` set an empty base and block the real one. Both are single rows in the corpus and both mutations were seen red. The walk is the LIGHT TREE ONLY -- a `<base>` in a shadow root is in a different tree, which is why this is not `expand`'s boundary-crossing walk. AND AN UNPARSABLE HREF IS IGNORED rather than used: the branch is nearly unreachable, because once there is a base almost any string parses as a relative path and the corpus needed a malformed host to reach it at all -- but what it guards against is one bad attribute turning EVERY url in the document wrong, which is not a failure a print engine may have |
| [ ] | D218 | Font metrics stay in FONT UNITS, and WHICH ASCENDER is a bit in `OS/2` rather than a choice | Converting to pixels in the font layer would mean choosing a rounding, and SPEC §7 says rounding happens in one named place -- the consumer that has the font size is the only one that can name it, so `metrics` answers the table's own numbers and nothing else. AND THE ASCENDER IS NOT ONE NUMBER: a font carries `hhea`'s and `OS/2`'s `sTypo*`, and Liberation Sans Bold says 1854 in one and 1491 in the other. `fsSelection` bit 7, `USE_TYPO_METRICS`, is the designer saying which they meant; HarfBuzz and every browser read it, and a parser that picked one unconditionally would be right about half the fonts in the world without knowing which half. THE ORACLE IS RUN, NOT TRANSCRIBED -- `hb-info` is invoked by the gate, so the comparison is live and a HarfBuzz that disagreed would fail rather than go unnoticed; the fields it does not report are checked against a second reader in the harness, which is weaker and is recorded as weaker |
| [ ] | D219 | The font-to-length-context join is ITS OWN MODULE, and every CSS fallback is keyed off a metric of ZERO | `nome.metrics` reads sfnt tables and `nome.cssvalues` reads CSS values; neither has any other reason to know the other exists, and making one require the other would drag a font's table directory into the value layer or the whole grammar into the font layer. `nome.fontctx` is the edge, and it is forty lines. WHAT IT BUYS BESIDES SEPARATION is that CSS Values 4's fallbacks stay in one place and apply PER METRIC: the spec states half an em for `ex` and `ch` and one em for `ic` for exactly the case where the metric cannot be determined, so keying off zero means a font missing `sxHeight` but carrying `sCapHeight` gets the ratio for one and the real number for the other, and a caller with no font at all passes an unfilled arena and gets the old behaviour without any branch saying so. `cap` and `lh` have no ratio to fall back to -- the spec gives `cap` the font's ASCENT and `lh` is a cascade answer -- so with no font they are zero, which is visibly wrong rather than invisibly guessed |
| [ ] | D220 | A DECLARATION INSIDE AN AT-RULE IS A DESCRIPTOR, and every one of them was being dropped | `values/decl-keeps` kept a custom property, dropped a name with no row in the property table, and grammar-checked the rest. `src` has no row -- it is not a property -- so it was read as an unknown property and dropped, and so were `unicode-range`, `ascent-override`, `size-adjust`, `system` and `inherits`. EVERY `@font-face` IN EVERY STYLESHEET NOME HAD EVER PARSED WAS EMPTY, and nothing noticed because nothing had yet asked one for anything. The rule is the owner rule's KIND and nothing finer: every at-rule in CSS whose body is declarations carries descriptors, and a style rule nested inside `@media` is still `rk-style`, so its declarations are still properties. Which descriptor grammar applies is the at-rule's own question and nome does not ask it yet -- so this is the same `cannot say is kept` rule the file already had, reached one step earlier. THE IDENTITY GATE CAUGHT THE CHANGE: `test/ir/sheet.ir` moved by two cells, the `@font-face` rule's last declaration going 5 to 6, because the committed fixture had recorded the bug |
| [ ] | D221 | An unrecognised `format()` is RECORDED rather than dropped, because `unrecognised` is the caller's word and it changes | CSS Fonts says a `format()` naming something the engine does not know makes that source invalid, and the whole point of the hint is PRUNING BEFORE THE FETCH -- a `url(a.woff2) format("woff2")` may be skipped without downloading it. But what nome can decode is a fact about nome and it moves: P2.21b is where WOFF2 arrives. A parser that decided it here would have to be edited every time the engine learned a format, and the decision would be in the wrong file to be audited. So `format-code` answers a CODE and the caller matches it against what it can decode. The same reasoning makes `tech()` recorded as present rather than as which technology: nothing decides anything by it yet, and inventing a taxonomy nothing consumes is inventing something to get wrong |
| [ ] | D222 | `<urange>` is parsed from the SOURCE BYTES, which nothing else in the engine does, and one bad range drops the whole descriptor | CSS Syntax defines `<urange>` as a procedure over the REPRESENTATIONS of a run of tokens, and the reason is visible the moment you tokenize one: `U+0-7F` comes out as an ident `U`, a number `+0` and a dimension `-7F` whose unit is `F`, and `U+30A0-30FF` as an ident and a dimension whose unit is `A0-30FF`. Reassembling those would be a second hexadecimal parser written in terms of a first one that got it wrong. A byte scan is safe HERE and nowhere else, because a `unicode-range` has no strings, no functions and no nested blocks -- so a comma in the source is a separator and nothing can quote one -- and the exception is written into the file rather than left to be noticed. AND ONE BAD RANGE IS FATAL TO THE DESCRIPTOR, which is the opposite of `src`, where a bad component is skipped: a missing source has another to fall back on, and a wrong coverage claim has nothing -- a face that says it covers Latin when it does not will be chosen for Latin and render boxes |
| [ ] | D223 | A `Document` bundle is SPACE-SEPARATED DECIMAL INTEGERS, the format the engine already writes, and every section carries its length | SPEC §5 promises a `Document` is self-contained and offline and §9.1 wants one shipped to four targets, so it has to be written down and read back exactly. A binary container would be smaller and would need a SECOND agreement between four languages about byte order and signedness -- which is the agreement `sink-i32` already is, and having two of them is how they come to disagree. THE LENGTH BEFORE THE CELLS is what makes a reader able to step over a kind it does not know, which is the whole of forward compatibility here and costs one integer per section; the VERSION is checked anyway, because a later version may REUSE a kind and a reader that skipped unknowns would then read a known one wrongly -- which is worse than refusing, since it answers rather than stopping. AND A MISSING SECTION IS NOT AN EMPTY ONE: -1 and 0, because a caller that conflated them would read a document with no stylesheets as one whose stylesheet is blank |
| [ ] | D224 | The expander registry is interned into the DOCUMENT'S text arena, not the engine's, so it cannot be built at construction | `nome.registry` says a row is a RUN IN THE CALLER'S TEXT ARENA -- the same one the DOM interns tag names into -- so that comparing a registration against an element is comparing two runs and nothing is copied twice. An `Engine` is built before any document exists, so a registry built there has an arena of its own and compares against NOTHING: every expander was registered and none was ever reached, silently, because an unregistered tag is simply not pending. It is built per document now, which costs one intern per expander per document and is the price of the arena model's one real rule -- a run means nothing without the arena it is a run in |
| [ ] | D225 | An engine MUST write the registry comment into the document, or the fixpoint never terminates | SPEC §2.0.1 makes staleness a comparison between the registry a document WAS expanded under and the one in force now, and a document carrying `nome:expanded` annotations with no registry comment reads as STALE -- correctly, because nothing says what it was expanded under. So an engine that annotates without recording re-offers every element it has just expanded, for ever. THE EXPANSIONS LIMIT IS WHAT CAUGHT IT, at 100001 expansions of one `<x-card>`, which is SPEC §5.5 doing exactly what it exists for -- and it is why removing the comment fails loudly instead of hanging, unlike the four earlier cases this session where no bound was in place. The comment is PREPENDED TO THE SOURCE rather than spliced into the tree, because a comment is a node and the parser already builds one correctly, and because it then travels with the document -- which is the whole reason it is a comment and not a field |
| [ ] | D226 | The live identity gate compares a WHOLE SERIALIZED DOCUMENT, not a hash, and prints the first differing INTEGER | `bb check` already compares four languages on a hash of many small probes, and that is a different question from this one: a probe agrees because the FUNCTION agrees, and a document agrees only if every stage agreed IN THE SAME ORDER. A hash also tells you only that something differs -- so this prints the first differing integer with its index and six either side, because a byte offset into a stream of decimal integers says nothing a person can act on. WRITING THE RUST HALF IS WHAT MADE THE COMPARISON WORTH ANYTHING, and it taught one thing three times: kin emits `&mut Cells` for a read-only parameter too, so every accessor takes `&mut self`, no two arena reads nest in one call, and a sheet has to be destructured into disjoint field borrows before six of its arenas can be passed at once. None of that is a Rust complaint -- it is ownership making the arena model visible, the same way it made a design error visible in P2.2, and a `&mut` that is only read is a lie the other three languages let pass |
| [ ] | D227 | `display` is parsed as a PAIR -- outer and inner -- plus a `list-item` flag, and the keywords are read ONE AT A TIME | CSS Display 3 makes a display value an OUTER type, how the box takes part in its parent's formatting context, and an INNER type, what context it establishes for its children: `inline-block` is `inline flow-root` and `flex` is `block flex`. Answering it as one code would make every rule in box tree construction ask about a LIST OF KEYWORDS instead of a field -- and every one of those rules is about one half and almost none about both: whether an anonymous block is needed is a question about outer, whether children may be block-level is a question about inner. READING THE KEYWORDS ONE AT A TIME is what makes both syntaxes one parser: `block flow` and `block` differ only in how many words contribute, and `flow-root list-item` and `list-item flow-root` are the same value without a rule saying so. `none` and `contents` are neither type, because asking whether something with no box is inline is a question with no answer |
| [ ] | D234 | `:heading` IS A LEVEL AND NOT A TAG, so the level is HTML's algorithm and the pseudo-class is a class in both forms | Selectors 5 8 matches an element that HAS a heading level and states the specificity of a CLASS for the bare form and the functional one separately -- so `:heading(6, 7, 8, 9)` is 0,1,0 and the four levels it lists add nothing, the way `::part()`'s names do not. HTML gives a level to `h1`-`h6` and to nothing else, but the level an element HAS need not be its digit: `getting an element's computed heading level` adds `getting an element's computed heading offset`, a walk of the inclusive ancestors summing `headingoffset` and stopping at the first `headingreset`, and clamps the result to nine. `h1:heading(3)` is the spec's own example of the two halves being independent. AN ELEMENT WITH NO LEVEL ANSWERS 0, which makes `:heading` and `:heading(n)` both false for it with no case of their own, because a level is never 0. THE SHADOW BOUNDARY NEEDS NO CASE EITHER: HTML says to step from a node whose parent is a shadow root to that root's HOST, and in this arena a shadow root's parent IS its host, so a plain parent walk crosses it already and the root contributes nothing because it is not an element. The levels are written INLINE after a count, the shape `op-part` has, and `:heading(1 2)` is a refusal because 8's list is comma-separated where `::part(a b)`'s is not -- two identical arena shapes with different grammars, and reading either with the other's separator accepts what the spec refuses. The corpus reads the level back as a `font-size`, through the sheet's own `:heading(1)` through `:heading(6, 7, 8, 9)` rules, so a level of fourteen clamped to nine comes back as `0.67em` and an unclamped one would come back `medium` |
| [ ] | D247 | THE OFFSET CONVERSION IS ONE RULE OVER 6.4's TABLE, not four cases per writing mode | Chromium writes it as a switch with a branch per mode and the offsets spelled out in each. The rule underneath is that a block offset is measured from whichever physical side `block-start` maps to and an inline offset from whichever side `inline-start` maps to -- so asking the table which side it is and then measuring from it produces every one of those branches without any of them being written. Two sides measure forward and two measure back, which is all `gm-from-side` needs to know: `top` and `left` are the origins of their axes so an offset from them IS the coordinate, and `bottom` and `right` are the far ends so the coordinate is what is left after the offset and the box itself are taken off. EXACTLY ONE OF THE TWO LOGICAL AXES IS HORIZONTAL in every writing mode, which is what makes the question well posed: asking whether `block-start` lands on a horizontal side decides which offset is the x. AND THERE ARE NO SIZE OR OFFSET RECORDS: a kin function answers one integer, so a pair lives in an arena or is passed as two arguments, and an arena row per intermediate size would be an allocation per layout step in an engine that allocates nothing |
| [ ] | D248 | A CORPUS THAT RE-DERIVES THE RULE IS THE IMPLEMENTATION RESTATED, so the geometry gate is properties and one anchor | Re-deriving 6.4's mapping in Go would catch a typo and nothing else. What is checked instead: the ANCHOR that `horizontal-tb ltr` is the case CSS2.1 states in prose everywhere, x being the inline offset and y the block; the ROUND TRIP, logical to physical to logical, in all ten mode-and-direction combinations, which an off-by-one in either direction of `outer - offset - inner` breaks; and the two CORNERS. AND THE CORNER PROPERTY WAS WRONG THE FIRST TIME: it asserted the far logical corner is the far PHYSICAL corner, `(width - w, height - h)`, which fails nine of twenty rows -- a box at the largest offsets from the START sides touches the block-end and inline-end sides, which in `horizontal-tb rtl` is the container's LEFT. Asserting the bottom right is what a reader whose intuition is `horizontal-tb ltr` writes, and that intuition is exactly what a writing-mode-aware engine exists to stop being load-bearing. The property as it now reads is stronger than the one intended: the far corner is OPPOSITE logical zero, which is what makes the conversion a bijection over the box's range rather than merely correct at one end |
| [ ] | D249 | THE CONSTRAINT SPACE IS A RECORD WITH NO BEHAVIOUR, and a nine-field row in the caller's arena | LayoutNG's central claim is that layout is a PURE FUNCTION of a node and a constraint space, which is the property SPEC 7 wants for the whole engine arrived at from the other direction: it is what makes a result cacheable, what makes two runs agree, and what makes a layout algorithm testable without a document around it. The claim only holds if the space holds EVERYTHING the algorithm may read and NOTHING it may not, so `nome.cspace` is named fields and no behaviour beyond the two questions a field cannot answer. A ROW IN AN ARENA because a kin function answers one integer and nine fields cannot be nine arguments down a layout tree -- and the arena grows with the DEPTH of that tree and not with its size, `cs-push` on the way down and `cs-drop-to` on the way back up, the discipline `nome.boxtree`'s `scratch` already keeps. BOTH SIZES ARE FIELDS: a percentage inside a block whose height is `auto` resolves against the block's own percentage basis and not against the space it was given, so an algorithm using the available size for both would be right whenever they agreed and silently wrong when they did not. What is deliberately absent is absent on a named reader: the fragmentation type and fragmentainer offset wait for P3.14, the BFC offset and margin strut for P3.5, the exclusion space for P3.13, and a cache slot for a cache nome does not have |
| [ ] | D250 | AN INDEFINITE SIZE IS NOT A NUMBER, so the sentinel is ONE PAST THE ENGINE'S LIMIT; and THE USED DIRECTION IS ASKED, NEVER STORED | A block container given no height offers its children a block dimension that is not yet decided, and CSS has no number for that. The limit earns its keep twice: every real length is clamped into plus or minus the limit, so a value one further out cannot be a length. Both obvious candidates fail -- `-1` is what an over-constrained box's available inline size legitimately is, and `0` is what an empty box has. That makes `cs-push` the one place the two must be told apart: it clamps sizes and leaves the sentinel alone, because clamping an indefinite size would turn it into minus the limit, a real length, and the space would then offer a child a definite size nobody chose. The cost is stated rather than hidden: a caller who computes `-limit - 1` by hand and means a length gets an indefinite size. THE OTHER QUESTION is the used direction: a vertical writing mode with `text-orientation: upright` uses `ltr` whatever `direction` said (6.4's note) and every mapping in `nome.wm` is indexed by the USED value, so `cs-used-dir` derives it from the three stored fields. A stored used-direction is a field that can disagree with what it derives from, and an algorithm reaching for `cf-dir` would read the computed value and be wrong for every upright box -- there is nothing to reach for. AND THE FIRST GATE FAILURE WAS THE TEST'S, not the clamp's: `want 1200000000, got -1200000000` on the out-of-range input `limit * 2`, which overflows an int32 IN THE CHECK and arrives negative, so the clamp did the right thing with the wrong number -- the same trap `lu-add`'s first version fell into, one layer up. It passes `limit + 1000` now |
| [ ] | D251 | THE SENTINEL'S MUTATIONS ARE THE NARROWEST MARGIN IN THE CONSTRAINT-SPACE GATE | Eight mutations, all caught, no survivors -- but the two that attack the file's central invariant (the clamp swallowing the sentinel, and the sentinel moving to `-1`) each cost only TWO of 49 checks, against four for the used direction and four for `cs-definite`. They are caught because `cs-push` is asked for an indefinite block size in the arena checks and `cs-definite` is asked of what comes back, which is a thin path for the thing the whole design turns on. Recorded rather than fixed because the checks that would widen it are checks about a second and third indefinite size, and there are only two sizes; it is the first place to add rows when the space grows one |
| [ ] | D252 | `bb drift` IS A POST-COMMIT GATE, and the constraint-space commit is why that is written down | Three of drift's five checks ask what `git` tracks, so a new module fails them until the commit that adds it exists -- which means drift is the one gate that cannot be run before a commit and must be run after. The 38-gate sweep on the constraint space caught what nothing else could: `gen/` IS COMMITTED, and the four generated arms of `nome.cspace` were never `git add`ed, so the commit built perfectly in the working tree and not at all in a fresh clone. Every other gate was green on it. The commit was amended rather than followed up, so no commit in history fails a gate; TESTING.md 6 now says drift runs after a commit and that a commit adding a module is not done until it has. The related trap in the same fix: `git mv` had STAGED the spike rename, so the amend swept it into the constraint-space commit and produced a commit with a renamed module and nothing repointed at it -- one that would fail `bb check`. `git reset HEAD~1 -- <both paths>` before the amend backed it out |
| [ ] | D253 | THE P1.1 SPIKE IS RENAMED `nome.pagespike`, because SPEC 7's fragment needs the name | The spike is not a fragment: it is the throwaway that asked whether the BACKTRACKING SHAPE was expressible in kin, and SPEC 7's fragment is the immutable output of laying a box out. Kept rather than deleted because its answer is still checked twice -- a field of the identity line, and the one thing that breaches `lk-pages` for the limits gate -- and deleting it would quietly remove both. The real pagination is P3.14 and will not be this code, which the file's header now says. THE IDENTITY LINE IS UNCHANGED by the rename, same arithmetic and different spelling, which is the check that the rename moved nothing |
| [ ] | D254 | THERE IS NO SETTER IN `nome.fragment`, and that is a consequence of the model rather than restraint | SPEC 7 states `layout(node, constraint-space, break-token) -> fragment`. Layout runs BOTTOM-UP, because a parent's size depends on its children's, so every child is complete before its parent exists -- which means `fr-push` can write every field final and nothing ever needs patching. `nome.boxtree` needs `bx-set` to fix up `bf-first` and `bf-count` after building children into scratch; a fragment does not, and that is what makes immutability affordable instead of a rule to enforce. `cells-set` is deliberately not imported. Immutability is a claim about the module's surface, so the gate checks it from OUTSIDE: pushing a parent must not disturb the children it names, and neither may pushing anything after it. AND THE ARENA IS AN OUTPUT, NOT A STACK, which is the difference from `nome.cspace` that the two files' similarity hides: a constraint space is dropped on the way back up so its arena grows with the layout tree's DEPTH, while a fragment tree is walked after it is built -- by paint, by `target-counter()`, by the projection fixpoint -- so it grows with the tree's SIZE and has no `fr-drop-to` at all, only `fr-reset` between documents |
| [ ] | D255 | THE NOT-A-LENGTH MOVED INTO `nome.lu`, one encoding under two names | Layout needs a value that cannot be a length twice over: a constraint space's available block size when the parent has no height, and a fragment with no baseline to align on. Those are different concepts and each keeps its own name -- `cs-indefinite` and `fr-no-baseline` -- because an algorithm asking whether it has a baseline should not be asking a question about sizes. What they share is the ENCODING, and the encoding belongs in the unit because the unit owns the limit: `lu-none` is one past the limit and it works BECAUSE `lu-clamp` IS TOTAL, so every length that reaches layout is inside plus or minus the limit and a value one further out is unreachable by any arithmetic there. A second literal `-limit - 1` would have been a second place to get it wrong. NEITHER 0 NOR -1 COULD SERVE for either concept, which is the reason both exist: 0 is what an empty box measures and -1 is a real length, which is what a box pulled up by a negative margin has. `bb lu` now says so in nine checks, including that a clamp of the not-a-length is minus the limit -- a real length -- which is why nothing may clamp one |
| [ ] | D256 | A BREAK TOKEN IS -1 OR A CHILD INDEX, and two baselines are not one | `ff-break` cannot be a flag for the reason `nome.boxtree`'s `bf-split` cannot: `finished` and `resume at child 0` are different answers and a flag has one bit. -1 serves because child indices are non-negative, which is also why it did NOT need to be an out-of-range sentinel the way the baseline did. It is the OUTGOING token: SPEC 7 passes one back IN to produce the next fragment, which is the whole of how fragmentation stays a pure function rather than becoming a resumable coroutine. A clean break resumes past the children the fragment held, so `break == count`; a child that is itself split is held by BOTH fragments and named by the break, so `break == count - 1`. Both are legal, so the gate asserts the shape -- the break is a valid child index -- and not the equation. TWO BASELINES AND NOT ONE because CSS asks for both: an inline-block aligns on its last line's baseline when it is in flow and its first when it is not, so a fragment answering one would be wrong for one of the two callers. AND ONLY `fr-child` CAN REFUSE AN INDEX: -1 is not a fragment so it can mean no child, while 0 and every negative number ARE legal offsets, so neither offset accessor has a value left to answer with -- a walk asks `fr-child` first and asks for offsets only inside the range it answered |
| [ ] | D257 | THREE OF THE FRAGMENT'S TWELVE MUTATIONS PANIC RATHER THAN FAIL, which is the price of spans over a flat arena | A wrong link-row index -- `fr-attach` answering the row after its own pushes, `fr-child` taking the span start from the count, the bounds check off by one -- is an OUT-OF-RANGE READ into the arena and not a wrong answer. Go's bounds check catches all three, so the gate catches them, but they are caught by the HOST rather than by a check: a language whose arena did not bounds-check would read a neighbouring fragment's cell instead and answer something plausible. That is the standing cost of `first`/`count` spans over a flat arena and `nome.boxtree` already pays it; it is recorded here rather than fixed because the alternative -- a bounds check in every accessor -- is a branch per cell read in the hottest walk in the engine. NO MUTATION SURVIVED, and the narrowest margin is `fr-reset` leaving the links behind at ONE check, because only the reset check reads the link count afterwards |
| [ ] | D258 | 7.3's TWO PHASES TAKE ONE MODE EACH, and `nome.geom` STAYS SINGLE-MODE so that stays true | CSS Writing Modes 4 7.3 divides layout in two and the whole of the section is which mode governs which: SIZING -- the width and height -- uses the writing mode of THE BOX establishing the orthogonal flow, so a vertical child in a horizontal parent takes the parent's physical HEIGHT as its available INLINE size; POSITIONING -- the offsets, margins, borders and padding -- uses the writing mode of THE CONTAINING BLOCK (7.4 says it again for the box properties), so that same child's vertical margins collapse with its horizontal parent's even though they are in the child's inline axis. THE MISTAKE THE SECTION EXISTS TO PREVENT is using one mode for both, and it is not a careless mistake -- it is what you get by writing the obvious thing. So `nome.geom`'s conversions were left taking ONE mode, each the one its phase uses, and `nome.ortho` is where two meet: `or-place-x` and `or-place-y` take both and use each exactly once, which makes a call site that got it wrong wrong AT THE CALL SITE. AND WHEN THE TWO MODES ARE EQUAL `or-place-x` IS EXACTLY `gm-x`, checked for every mode and both directions -- which makes the orthogonal case the general one and the old one a special case of it, rather than two code paths that have to be kept in agreement |
| [ ] | D259 | PUTTING A BOX IN AN ORTHOGONAL FLOW INVERTS WHICH AXIS IS INDEFINITE, which is 7.3.1's point and what the not-a-length was for | The usual case in CSS is a containing block with a definite inline size and an indefinite block size -- an `auto` height, whose block size depends on its contents. A perpendicular box in that same container gets THE OPPOSITE: a definite available BLOCK space and an indefinite available INLINE one, so a percentage in its inline axis cannot be resolved. That is why the swap is a function and not a comment: `nome.lu`'s not-a-length travels through `or-avail` untouched, so definiteness swaps WITH the axes. THE SWAP IS ITS OWN INVERSE and the gate says so over all twenty-five mode pairs -- the two axes together always account for both of the container's sizes and are never equal -- because a version that swapped one axis and forgot the other passes every named check and fails only those. AND THE FALLBACK IS TOTAL: 7.3.1's smallest-of-three takes `lu-none` for any candidate that is not fixed, except the initial containing block, WHICH NEVER IS -- so an orthogonal box does not fail to lay out, it lays out against a stated fallback, and the answer is never the not-a-length even when two of three candidates are missing. Zero and negative candidates are candidates, because both are sizes, which is the same reason the sentinel is neither |
| [ ] | D260 | THE FIRST VERSION OF THE SQUARE-BOX CHECK WAS VACUOUS, and the fix names what makes a placement check discriminate | It compared two placements of a square box in a `horizontal-tb` LTR container, asserting that the box's own writing mode does not change where a square lands. In an ltr container the x IS the inline offset and the box's size never enters the answer -- so the check passed for any size conversion at all, including none, and would have passed with `or-place-x` ignoring the size entirely. MEASURING BACK FROM THE FAR SIDE IS WHAT PUTS THE SIZE IN THE ARITHMETIC, so the container is `rtl` now and the answer is `1280 - 64 - width`. The companion check is the one that discriminates: a non-square box's width is its BLOCK size when its own mode is vertical and its INLINE size when it is horizontal, so the two differ, and a placement that took the size in the container's mode gets both wrong. The general lesson is the one the geometry corpus already learned from the corner property: a check written in the `horizontal-tb ltr` case is the one a reader's intuition writes, and it is exactly the case where a writing-mode bug cannot show |
| [ ] | D261 | A CHECK COUNT MEASURES HOW OFTEN A CORPUS ASKS, NOT HOW MUCH THE ANSWER MATTERS -- the orthogonal-flow gate started with a ONE-CHECK margin on 7.3's central rule | At 216 checks the three mutations that attack the two-phase division cost 6, 10 and ONE: `or-place-y` offsetting in the box's own mode was caught by a single check, 7.3's worked example, in the one container where the two answers differ. Meanwhile the mutations that break the parallel/perpendicular classification cost 47 and 26 -- not because classification matters more, but because twenty-five mode pairs times two answers is simply a lot of rows. A gate can pass for the right reason once and by luck everywhere else, and the count will not say so. THE REPAIR WAS A PROPERTY AND NOT MORE HAND-COMPUTED PLACEMENTS, which would have been the implementation restated in Go -- the thing the geometry corpus already refused: the box's own writing mode enters a placement ONLY through the size conversion and never through the offset, so a box is placed where a box of the same PHYSICAL size, written in the container's own mode, would be. The left side converts size in the box's mode and offset in the container's; the right side describes the same physical box in the container's mode, so its size conversion is the identity, and the two agree exactly when the offset ignored the box's mode. 100 checks over all pairs and both directions, and the three central mutations went from 6, 10 and 1 to 14, 42 and 29. The standing rule this leaves: after a mutation pass, ask whether the CENTRAL rule is carried by more than a handful of rows, because a high total hides a thin one |
| [ ] | D262 | MARGIN COLLAPSING IS N-ARY AND NOT A BINARY RULE FOLDED, which is the whole argument for carrying a strut | CSS 2.1 8.3.1 says "when two or more margins collapse" and then gives ONE computation over the whole SET of adjoining margins: the maximum of the absolute values of the negative ones deducted from the maximum of the positive ones. The first version of the corpus computed its expectation by folding the two-margin rule pairwise, which is a DIFFERENT OPERATION -- and the gate failed 400 of 1840 checks, in the test rather than in the code. The smallest case that tells them apart is {-320, +320, -320}: over the set it is 0 (max positive 320, max negative -320) and folded it is -320, because collapsing -320 with +320 to 0 LOSES the fact that a positive of 320 was ever seen. That loss is exactly what ALGORITHMS.md 2.1 means by "carry a margin strut rather than a number": once it is one number the information the next collapse needs is gone. Two numbers can hold it, and the fold OVER THE PAIR is associative and commutative because a max and a min separately are. So `st-collapse` is 8.3.1's two-margin case and nothing more -- it exists because that is how the prose reads and a corpus should be able to ask the specification's own question, the module says in as many words that it must not be folded over a run, and the gate keeps a check pinning the disagreement so nobody re-derives the wrong expectation |
| [ ] | D263 | A STRUT WORTH ZERO IS NOT AN EMPTY STRUT, and the third member of a family | Three states a value cannot tell apart: nothing contributed, a single margin of 0, and +10 with -10. All are worth zero and only the first is empty. Emptiness decides whether a block's own position is still open -- LayoutNG resolves a BFC offset on the first thing that cannot collapse through, and "has anything been contributed yet" IS that question -- so it is a field and not a comparison against the value. Same shape as `cs-indefinite` and `fr-no-baseline`: a state a plausible sentinel would collide with. THE ANSWER HERE IS A COUNT AND NOT A SENTINEL, because a count answers a second question: one contribution means a block gave its own margin, two means a top and a bottom collapsed together, which is how a self-collapsing block will be told apart -- and a flag answers the first and not the second, the same reason `nome.boxtree`'s `bf-split` is an index. AND THE MAXIMA KEEPING THEIR SIGNS IS 8.3.1's OWN SPECIAL CASE: a strut given only negative margins has a positive maximum of zero, which is not a missing value but "if there are no positive margins, the maximum of the absolute values of the adjoining margins is deducted from zero" -- the spec's special case is the identity element. It also means the sum cannot overflow, since each margin is clamped into plus or minus the limit on the way in |
| [ ] | D264 | A SURVIVING MUTANT IS A CLAIM ABOUT THE CORPUS AND IS WORTH ONE STEP OF CHECKING -- the strut's two survivors were EQUIVALENT MUTANTS | Removing the inner clamp in `st-append`, so `max(p, max(m, 0))` becomes `max(p, m)`, survived, and so did the negative analogue. They are not gaps: `sr-positive` is 0 after a push or a reset and is only ever assigned `max(p, ...)`, which is at least p, so p >= 0 at EVERY REACHABLE STATE -- and for every such p the two expressions are equal. Checked exhaustively over the range rather than argued, with zero counterexamples, and the equality fails only where p could be negative (p = -5, m = -3 gives -3 against 0). NO CORPUS CAN CATCH THE REMOVAL OF A CLAMP THAT DOES NOTHING. The clamp stays because it makes the field's sign a LOCAL property of `st-append` rather than a consequence of reading the whole module -- but that argument is only as good as the invariant, so the invariant is now checked directly at every reachable state, after an append, after a join and after a reset, and the mutation pass carries a replacement that breaks the INVARIANT rather than the redundancy: a fresh strut whose positive field starts below zero, which is the one state where the clamp stops being redundant. That one is caught. The standing rule: before believing a survivor, ask whether the mutation changed anything at all, and if it did not, say so and test the reason it did not |
| [ ] | D264a | TWO EQUIVALENT MUTANTS IN TWO MODULES, BOTH REDUNDANT GUARDS WHOSE REDUNDANCY DEPENDED ON AN UNTESTED INVARIANT | `nome.strut`'s inner clamp is redundant because `sr-positive` is never negative, and `nome.logical`'s `found == -1` guard -- kin has no `break`, so that is how a linear search stops looking -- is redundant because the table's 44 names are distinct, which makes the first match and the last match the same row. Neither removal changes behaviour, so no corpus can catch either, and both were reported as survivors. THE MUTATION PASS WAS RIGHT AND THE CORPUS WAS THIN: what it surfaced in both cases was a missing check ONE LEVEL UP FROM THE CODE -- the invariant the redundancy rests on. Both invariants are now checked directly (the strut's sign at every reachable state, the table's names pairwise over all 946 pairs), both guards stay because each says what the code MEANS rather than merely what it does, and both mutations were replaced with ones that break the invariant instead of the redundancy. The standing rule from D264 generalises: a survivor is a claim about the corpus, and when the mutation turns out to change nothing, the thing to add is the test of WHY it changes nothing |
| [ ] | D265 | THE LOGICAL-TO-PHYSICAL PAIRING IS DERIVED FROM THE SPEC'S NAMING CONVENTION AND ASSERTED AGAINST `mdn/data`, which is how a table nobody publishes gets an authority | `mdn/data` has the 70 standard logical property names and records NOTHING about which physical property each one is -- CSS Logical Properties states it in prose. So `kin/scripts/logical.py` derives it from the naming convention the specification itself uses (`<family>-<flow-relative side>[-<part>]` onto `<family>-<physical side>[-<part>]`, and `[min-|max-]<axis>-size` onto the physical extent) and then REFUSES TO RUN if any physical name it produces is not one mdn calls standard. That makes the rule checkable at generation time rather than trusted, which is the argument `properties.py` already makes for shorthand longhand order. FOUR FAMILIES BREAK THE PATTERN and are listed rather than guessed, because a rule covering three would get the fourth wrong: `inset-block-start` is the BARE `top` (what CSS 2.1 called them before an `inset` shorthand existed), `border-block-start-width` puts the side in the MIDDLE, `overflow-block` is `overflow-y` (an AXIS mapping whose physical names are x and y rather than extents), and `contain-intrinsic-inline-size` has the family as a prefix and the axis word as a suffix. A LOGICAL SHORTHAND IS NOT IN THE TABLE: `margin-block` sets two longhands and the cascade expands it before anything asks which physical property it is, so pairing it with one would be pairing it with two -- 44 longhands in, 12 shorthands and 4 corners out, each for a reason the generated file prints |
| [ ] | D266 | THREE FILES THAT KNOW NOTHING ABOUT EACH OTHER, and the checks that catch the drift between them | `nome.wm` knows which physical side `block-start` is in a given writing mode and is checked over 204 cases; `kin/logicaltable.kin` knows which family and side each logical name is and is checked by its generator against mdn; `nome.logical` knows neither and is the one line that puts them together. Nothing in `lg-physical-slot` knows which side `block-start` maps to, which is the point of 6.4's table living in one place. What a gate has to add is what neither generator can see. THE TWO ENUMERATIONS MUST AGREE: the table's side codes and `nome.wm`'s `lg-*` are separate numberings written by different generators in different files, so the gate resolves `margin-<side>` through `nome.logical` and separately through `wm-physical(lg-<side>, ...)` and requires the same answer in every mode and direction -- a drift there would be read wrongly, silently, in every writing mode at once. A SIDE DEPENDS ON DIRECTION AND AN AXIS DOES NOT, checked for EVERY row: an axis mapping answers the same in `ltr` and `rtl` because a direction reverses an axis and does not rotate one, a BLOCK side also ignores it because 6.4 only reverses the inline axis, and an inline side must differ. AND THE MAPPING IS A BIJECTION over the four sides in every mode and direction -- four logical sides onto four DIFFERENT physical properties and between them all four -- which is the mistake a hand-typed table would most plausibly contain and the only check that would catch it |
| [ ] | D267 | A SPEC THAT STATES ITS OWN CONSEQUENCES HANDS OVER THE CORPUS, so `nome.adjoin` implements only 8.3.1's definition | CSS 2.1 8.3.1 has a shape worth naming: a DEFINITION -- two margins are adjoining if and only if three things hold, one of which is forming one of four vertically-adjacent pairs -- and then a list of SEVEN RULES it says "the above rules imply". The module implements the definition and nothing else; the gate checks the seven. That division is the whole design, because a consequence checked against an independent implementation of ITSELF is a tautology and one checked against the DEFINITION is a test -- the same argument the geometry corpus made when it refused to re-derive 6.4's table, except that here the specification supplied the properties. ONE FIELD CARRIES FOUR OF THE SEVEN: floats, new block formatting contexts, absolutely positioned boxes and inline-blocks are all "does not collapse with its in-flow children", and all four fall out of `af-bfc` with `af-flow` or `af-block`. That NO EXTRA FIELD WAS NEEDED for any of them is the check. AND "ALWAYS" IS A WORD WORTH CHECKING EXHAUSTIVELY: rule 5 says sibling margins ALWAYS collapse unless the second has clearance, so the gate tries all sixteen combinations of the fields that could plausibly separate two siblings and requires yes in every one |
| [ ] | D268 | `auto` AND ZERO ARE DIFFERENT FIELDS, because 8.3.1 asks for different ones in different places | A parent's bottom margin adjoins its last in-flow child's only if the parent's computed height is `auto`; a box collapses THROUGH itself if its height is `auto` OR zero. So a box with `height: 0` collapses through itself and does NOT let its child's bottom margin reach its own -- the height is decided, so the bottom edge is where the height puts it. A single `height-is-auto-or-zero` field passes one of those checks and fails the other, and there is no third case to notice, which is why they sit side by side in the gate. THE SAME ASYMMETRY RUNS THROUGH THE PAIRS: for a parent and its first child it is the PARENT's top border or padding that separates the two margins -- the child's own top edge is inside the child and is not between them -- and the gate checks both directions of that. AND 8.3.1 IS STRONGER THAN ITSELF in one place: its fourth pair says a box's own margins adjoin if it "has no in-flow children", while its note list says the same box collapses if "all of its in-flow children's margins (if any) collapse". The second contains the first, so `aj-through` implements the second and recurses -- terminating because a box tree is finite and acyclic, `bt-build` having built it by walking a document. THE SECOND EXCEPTION IS NOT A CONDITION: a cleared box whose margins adjoin DOES collapse through, and the collapsed margin still does not reach the parent's bottom -- 8.3.1 words it as a restriction on the RESULT, so it is a separate question and folding it into `aj-through` would answer the wrong one |
| [ ] | D269 | A SURVIVOR CAN BE ONE WRONG ANSWER MASKED BY ANOTHER, which is a different failure from an equivalent mutant | Making an out-of-range box read as 1 in EVERY field -- claiming a box nobody said anything about is in flow, block-level and everything else -- survived, and the gate already had two checks aimed at exactly that: `aj-eligible` of box 99 and of box -1, both expecting 0. They pass under the mutation, and not by luck: reading 1 in every field also sets `af-root`, and 8.3.1's first exception rejects the root's margins. `aj-eligible` gave the RIGHT ANSWER FOR THE WRONG REASON and asking it was never going to find out. This is not D264a's shape: there the mutation changed nothing and the corpus was right to be silent, and here the mutation changed something real while the question the corpus asked happened not to move. THE RULE IT LEAVES: a documented default is asked for DIRECTLY, field by field, and not through a predicate that reads several fields and collapses them to one bit -- a predicate can be right for a reason the default has nothing to do with. Twenty-three checks later the mutation is caught. AND A SECOND LESSON FROM THE SAME PASS: one mutation reported itself as a survivor and had never been APPLIED, because its pattern did not match the source -- the harness prints `PATTERN MATCHED 0 TIMES` and counts it as a survivor on purpose, which is what stopped it being read as a pass |
| [ ] | D270 | 10.3.3 IS FIVE RULES IN AN ORDER, and the order is the whole difficulty | A block-level box in normal flow has one equality to satisfy and up to three of its seven terms are `auto`. CSS 2.1 10.3.3 resolves it with five rules the spec states in sequence, and they OVERLAP -- applying them in another order gives different answers for cases that occur constantly. TWO ORDERINGS CARRY IT. Rule one protects rule five: a box wider than its container with two `auto` margins would otherwise be centred on NEGATIVE free space and get two equal negative margins, which is not what an overflowing box does -- rule one zeroes the margins first, the box over-constrains, and the overflow lands on the end margin in `ltr`. The gate states the value rule one exists to avoid, so dropping rule one fails a check rather than passing a different one. And rule four precedes rule five, because rule five is worded for a box whose size is known. RULE ONE FIRES ON STRICTLY LARGER, so a box that exactly fills its container still centres, on zero free space -- which is also why free space is never negative by the time centring runs. AND RULE TWO IS UNCONDITIONAL: 10.3.3 describes over-constraint as a case, and the implementation has no such test, because by the last rule nothing is `auto` and recomputing the ignored margin answers the value it already had whenever the equality holds. There is no predicate to get wrong and no box that is over-constrained without anything noticing |
| [ ] | D271 | THE ODD UNIT GOES TO THE START MARGIN, because `lu-div` is the project's one rounding rule | Centring splits free space in two, free space is a whole number of 64ths, and half of an odd one is not -- so something takes the remainder. The first version of the gate asserted the END margin, on the reasoning that Chromium's truncating division puts it there; nome ROUNDS, so the check was wrong and the code was right. Choosing by the unit's own rule rather than by taste is what D245 argued for: a second rounding rule here would be exactly the drift that argument exists to stop. `margin-end` is then computed as the REMAINDER rather than by a second halving, so the sum is exact whatever the rounding did -- which is what SPEC 7 needs across four targets. AND THE EQUALITY IS A PROPERTY, NOT A CASE: 10.3.3 opens with it and every rule is a way of satisfying it, so it holds for every input INCLUDING the over-constrained ones, where the ignored margin is recomputed to make it hold. That is what lets the gate check it over the whole input space -- six values for each of three `auto`-able terms, two edge widths each side, both directions, two container sizes -- rather than in chosen cases. `auto` IS THE NOT-A-LENGTH FOR THE THIRD TIME, after `cs-indefinite` and `fr-no-baseline`: a margin of 0 satisfies the equality and a margin of `auto` is solved for, and a negative margin is ordinary, so no in-range value could mean it |
| [ ] | D272 | THE SIZING PASS FOUND TWO REAL GAPS BY EXACT COINCIDENCE AND BY DIRECTIONAL DEAD-ENDS, the best yield of any mutation pass so far | Six of fourteen survived; three were equivalent, one was a harness error, and TWO WERE GAPS. THE FIRST: 10.3.3's rule one says "plus any of `margin-left` or `margin-right` that are not `auto`", and dropping that clause survived every check -- because every over-constraint case in the gate put the `auto` margin on the side rule two IGNORES, and there zeroing an auto margin then solving for the ignored one gives the SAME NUMBER as solving for the auto one directly. The distinguishing case is the other way round -- `margin-left: auto` with a definite `margin-right` on an overflowing box in `ltr`, where correct is (start 0, end 400) and the mutant is (start -600, end 1000). That is what `margin-left: auto; margin-right: 10px` IS, and the gate had no case for it. THE SECOND: rule two is unconditional and runs LAST, recomputing one margin from the other -- the end margin in `ltr` and the start margin in `rtl` -- so each of rule five's two assignments is live in exactly ONE direction. A mutation replacing `margin-end = free - ms` with a second halving survived because the only odd-free-space check was in `ltr`, where that line is dead. Not dead code, but code each half of which is reachable only in one direction, which is harder to notice than dead code. AND THE THREE EQUIVALENT MUTANTS WERE PROVEN RATHER THAN ARGUED, exhaustively against an independent model over 16384 inputs each with zero differing results: rule one's boundary is unobservable because an auto value at an exact fit resolves to zero anyway; rule one cannot fire for an auto size at all, because `lu-clamp` of the not-a-length is minus the limit, so the spec's guard documents an impossibility here; and rule four's zeroing is indistinguishable from rule three's solving, which uses the same equality |
| [ ] | D273 | THE ESCAPING MARGIN IS NOT A FRAGMENT FIELD, and working out what was missing is most of block layout's design | A box's top margin may collapse with its first child's and end up ABOVE the box's own border edge, so the box's own layout cannot place it and its caller has to know what came out. The obvious home is a fragment field and that is the wrong one: a FRAGMENT HOLDS WHAT PAINT NEEDS, and an escaping margin is what the CALLER'S LAYOUT needs -- consumed immediately and never looked at again. So it lives in `results`, an arena of layout's own, one row per fragment in the same order. THREE STRUTS AND THE FIRST TWO ARE NOT ONE: `ostart` holds what escapes above and `oend` what escapes below, and the first version used a single outer strut for both -- so a leaf with `margin-top: 20px` told its parent it had 20px above AND below, and the gate caught it as a parent 20px too tall. AND THE TWO ARE REPORTED SEPARATELY EVEN WHEN THEY ARE ADJOINING to each other: merging them loses the top one, which 8.3.1 needs, because a collapsed-through box sits where it "would have been if the element had a non-zero bottom border" -- below its top margin ALONE. The second version merged them and placed such boxes one collapsed margin too low. Nothing is lost by not merging, because a strut's fold is a max and a min: appending both to the caller's strut gives exactly what appending their collapsed value would |
| [ ] | D274 | THE FIXTURES WERE WRONG ABOUT THE ROOT, and the layout gate is the first that needs hand-computed numbers | Three fixtures marked the box under test as the root element's box and then expected its child's margin to escape. 8.3.1's FIRST exception forbids it -- margins of the root element's box do not collapse -- so the implementation was right and the fixtures were wrong. A box tree can be walked from anywhere, which is why `af-root` is a field rather than a comparison against index 0, so a fixture testing collapsing simply has no root in it. AND THIS IS THE FIRST GATE WHERE PROPERTIES ARE NOT ENOUGH. Everywhere else a corpus that re-derived the implementation would be a tautology; margin collapsing has an ANSWER PER DOCUMENT and the answers are what browsers agree on, so they are written out. The properties still carry what a fixture set forgets: every fragment's block size is non-negative because every 10.6.3 case measures downward, no child is placed above its parent's border edge because margins collapse upward OUT of a box, children are in document order, every box is laid out once, and LAYOUT IS A PURE FUNCTION -- SPEC 7's claim checked rather than asserted, by laying the same input out twice and comparing field for field. The probe then broke D256's own rule, asking `fr-child-block` past the end where only `fr-child` can refuse an index; Go's bounds check caught it, which is the documented asymmetry demonstrated on its own author |
| [ ] | D275 | EVERY GAP THE BLOCK-LAYOUT PASS FOUND WAS A MISSING FIXTURE, not a check written wrongly -- and one of them found a real bug | Six of fourteen mutations survived the first run, the highest yield of any pass in this project and on its most intricate module. Five were gaps and each is one sentence: the escape never ending needed an escaping parent with TWO children; out-of-flow children being laid out needed any fixture with a FLOAT in it; the strut never being reset needed a first child whose TOP MARGIN DOMINATES, because with it at zero a strut that was never reset still collapses to the right answer; the last margin always escaping needed `br-margin-end` checked on a parent WITH a bottom edge; and children being offered the border box needed any fixture with INLINE PADDING, because without it the content box and the border box are the same number. THE LAST ONE FOUND A REAL BUG: adding a fixture with inline padding failed against the UNMUTATED module. A fragment's block size was its border box, because 10.6.3 measures content and the edges are added back, while its inline size was 10.3.3's answer unchanged -- which is the CONTENT width. One fragment whose two axes meant different things, invisible to every fixture without inline padding and to every property the gate had, and it took a mutation aimed at something else to surface it. THE EQUIVALENT ONE was a collapsed-through child advancing the content offset by its own block size, which is provably ZERO in every branch of `bl-block-size` -- `aj-through` requires no edges, a zero `min-height` and a height of zero or `auto`, and any in-flow children collapsed through too, so `lastborder` is unset and 10.6.3 falls to case four |
| [ ] | D276 | A SURVIVING MUTANT MEANS ONE OF THREE THINGS, and the block-layout pass produced all three | After the five gaps of D275 were closed, one mutation still survived -- removing an `st-reset` on the inner strut -- and it was neither a gap nor an equivalent mutant in the usual sense: THE LINE WAS DEAD. There were two resets, one per branch of the child walk, and the one in the ESCAPING branch resets a strut that has never been appended to, because while the run of margins is still escaping the code appends only to `ostart`. Resetting an empty strut does nothing, ever. It is deleted, and its absence is now the statement -- a reader who wonders whether `inner` needs clearing there can see that nothing put anything in it -- and the gate is still 104 of 104 without it, which is what says it was dead. THE THREE CATEGORIES AND THEIR RESPONSES: a GAP means the corpus never asked, so add the case; an EQUIVALENT MUTANT means the mutation changed nothing, so test the invariant that makes it so (D264a); DEAD CODE means the LINE changed nothing, so delete the line. They look identical in the report -- exit 0 -- and telling them apart is a judgement the pass cannot make, which is the standing argument for reading survivors one at a time rather than counting them |
| [ ] | D277 | UNICODE'S OWN CONFORMANCE FILE CAUGHT GB9c WRITTEN FROM MEMORY, in twenty cases out of 853 | `GraphemeBreakTest.txt` ships with the Character Database and is what every implementation is checked against. On the first run it failed twenty lines, all the same shape: a bare `Linker x Consonant` with no preceding consonant. UAX #29 STATED GB9c AS `Consonant [Extend Linker]* Linker [Extend Linker]* x Consonant` THROUGH UNICODE 15.1 and states it now as `InCB=Linker InCB=Extend* x InCB=Consonant` -- no leading consonant at all. The older form was written here from memory, and EVERY CASE WITH A CONSONANT BEFORE THE LINKER PASSES UNDER EITHER READING, which is why only twenty lines separated them and why all twenty involve code points Unicode 18 added to InCB. That is the whole argument for vendoring the corpus rather than writing one: the cases that separate a remembered rule from the current one are exactly the cases nobody thinks to invent. The gate also prints the case count every run and fails below 800, because a conformance file that shrank when the parse stopped matching would otherwise look like a pass |
| [ ] | D278 | THE GRAPHEME CLASS IS A COMBINATION OF THREE PROPERTIES, LISTED AND NOT DERIVED | The rules need `Grapheme_Cluster_Break`, `Extended_Pictographic` (GB11) and `InCB` (GB9c), and those three co-occur in only twenty ways -- so one class per OBSERVED COMBINATION is one integer per range instead of three tables, and `nome.graphemes` projects a class back onto whichever property a rule asks for. THE GENERATOR REFUSES TO RUN ON A COMBINATION IT DOES NOT KNOW, which is how Unicode 18's three Zanabazar Square `InCB=Linker` letters with `GCB=Other` were found: the rule that an `InCB=Linker` is always `GCB=Extend` held through Unicode 15 and does not hold now, and folding them onto Extend would have changed how they break under every rule except GB9c -- silently, and in a way no property check would notice. AND TWO RULES NEED MORE THAN THE ADJACENT PAIR, which is why `gr-break-between` takes a whole string: GB12/GB13 count the Regional_Indicators behind the boundary (odd joins, even breaks, so three RIs is two clusters) and GB9c reaches back past any number of `InCB=Extend` to find its Linker. A pairwise table cannot express either, which is why UAX #29 stopped being one in Unicode 15.1 |
| [ ] | D279 | A BORROWED CONFORMANCE CORPUS TESTS THE RULES AND NOT YOUR TABLE OR YOUR SEARCH | 853 lines written by the people who wrote UAX #29, and a mutation pass still found two gaps -- both the same hazard, and it is specific to using someone else's corpus. FIRST: the string `200D 200D` does not occur anywhere in `GraphemeBreakTest.txt`, so a `gc-is-extend` that counted ZWJ as an Extend -- which is how UAX #29 read before Unicode 11 -- passes all 853 lines. GB11 needs EXACTLY ONE ZWJ, and two do not match because the first is neither an Extend nor a pictograph. SECOND: the class table's last range is `U+E01F0..U+E0FFF`, unassigned tag characters, and the conformance file's highest code point is nowhere near it -- so a binary search with `hi = count - 2`, never examining its last range, also passes all 853 lines. Both ends of the table are now checked explicitly, and so is the range BELOW the last one, because an off-by-one in the other direction would otherwise answer the same. THE STANDING RULE: a borrowed corpus discharges the rules and nothing else, so the lookup that feeds it and the data structure under that still need checks of their own -- and a mutation pass is what finds which |
| [ ] | D280 | WB4 IS NOT A BREAK RULE, which is why word boundaries are not the grapheme algorithm again | UAX #29's WB4 reads `X (Extend | Format | ZWJ)* -> X`, and that is a statement about what every LATER rule sees: a stream with Extend, Format and ZWJ removed. So the rules do not look at the two adjacent code points, they look at the two adjacent NON-IGNORABLE ones, and WB6, WB7b and WB12 look one further ahead while WB7, WB7c and WB11 look one further back. That is the whole shape of `nome.words`: `wb-before` and `wb-after` skip ignorables and every rule from WB5 on is written over them. TWO RULES ARE DELIBERATELY BEFORE WB4. WB3c (`ZWJ x Extended_Pictographic`) must run first or WB4 looks straight through the ZWJ and the rule is lost entirely; WB3a and WB3b must run first because WB4's `X` EXCLUDES Newline, CR and LF -- a Format after a newline starts a new word, the one case where an ignorable is not ignored. AND A CLASS OUTSIDE THE TEXT READS AS `Other`, which is what makes a rule that looks two away safe at the edges without every rule testing for it. All 1944 conformance cases passed on the first run, which is what having just built the grapheme algorithm buys |
| [ ] | D281 | TWO UNICODE TABLES SHARE THEIR REPRESENTATION AND THEIR GENERATOR'S SHAPE, AND CANNOT SHARE THEIR LOOKUP | `nome.graphemes` and `nome.words` each have their own binary search over their own range table, and that is a kin fact rather than a choice: a `defdata` accessor is INLINED AT ITS CALL SITE rather than emitted as a function, so nothing outside `nome.wbtable` can be handed the table to search. What the two DO share is where the duplication would have cost something -- the representation (`first, last, class`, stride 3, `Other` as class 0) and the generator's discipline: combinations LISTED and not derived, and the generator refusing to run on one it does not know, which is what caught Unicode 18's Zanabazar Square linkers and the six code points that are both `ALetter` and `Extended_Pictographic`. TWO COPIES IS A SHAPE AND THREE IS DUPLICATION, so the generators are worth factoring when the third table arrives -- line breaking (P3.10) or bidi (P3.7) |
| [ ] | D282 | A LESSON RECORDED ONLY AS A FIX IS A LESSON THAT APPLIES TO ONE FILE -- the range-end gap shipped twice | D279 recorded that a borrowed conformance corpus never reaches the class table's last range, so a binary search that skipped it passed all 853 grapheme lines. It was fixed there and written up. THE WORD TABLE THEN SHIPPED WITH THE SAME GAP, and the mutation pass found it again one module later. What made it recur is that the two gates are SIBLINGS BY CONSTRUCTION -- the second was written from the first -- and the checks added AFTER the first was written are exactly the ones a copy does not pick up. Both ends of both tables are checked now, and the roadmap carries it as something the THIRD table must do rather than something to rediscover. AND THE SAME MUTATION HAD OPPOSITE SEVERITY ON THE TWO TABLES: inserting a `U+0000 -> Other` row costs 853 checks on `kin/gbtable.kin`, where U+0000 is `Control`, and NOTHING on `kin/wbtable.kin`, where it is already `Other`. A mutation's severity is a fact about the data, not about the code it edits |
| [ ] | D283 | TWO CONFORMANCE FILES AND NEITHER SUBSUMES THE OTHER -- N0 WAS ENTIRELY UNIMPLEMENTED WHEN THE FIRST REACHED EVERY ONE OF ITS CASES | `BidiTest.txt` gives sequences of CLASS NAMES with a bitset of paragraph directions, and covers class combinations no real text contains. `BidiCharacterTest.txt` gives actual CODE POINTS. The first cannot reach N0 AT ALL, because brackets are code points and it never names one -- so nome passed all 770241 of its cases with the paired-bracket rule simply absent, and the second file failed 14551 assertions the moment it was added. It also covers the class table, which the first never touches. THE LESSON IS D279's ONE LEVEL UP: a borrowed corpus discharges what it was written to test, and what it was written to test is a fact about the corpus that has to be read rather than assumed. Two corpora from the same standard, and one of them could not see a whole rule |
| [ ] | D284 | `removed IS NOT deleted`, AND THREE OF THE FIVE BIDI BUGS WERE FAILURES TO HONOUR THAT | X9 removes the embedding initiators, overrides, PDFs and BNs, and UAX #9 offers two ways to satisfy it. nome takes the second -- the characters STAY IN THE ARRAYS and are treated as BN -- because every index a caller holds then still means the same character, and both conformance files report levels per ORIGINAL index. Deleting them would renumber the text. That choice has consequences UAX #9 spells out in 5.2 and each was a bug until the files found it: a removed character must take the level of the PRECEDING character, not the stack's, or it SPLITS A LEVEL RUN (`R LRE PDF NSM` put the PDF at level 2 between two characters at level 0, so the NSM became its own sequence and W1 took sos instead of the R); the ENDS of an isolating run sequence mean the ends after removal, or X10's exception for a sequence ending in an unmatched isolate initiator never fires; and N0's "immediately follow" for its NSM note skips them too. THE LEVELS OF REMOVED CHARACTERS ARE NEVER REPORTED, which is exactly why getting them wrong is invisible until it moves a boundary |
| [ ] | D285 | THE SEQUENCE WALK READ THE ARRAY IT WAS WRITING, and N0 RESOLVED PAIRS IN THE WRONG ORDER | Two bugs of the same family -- an order of operations that looks arbitrary and is not. FIRST: `bd-implicit` RAISES levels, and the loop finding isolating run sequences walked the same array, so a character whose level went up started a new level run and was processed a second time, raising it again. `L AN` came out (0, 4) instead of (0, 2) and 62682 assertions objected. The sequences are found against a SNAPSHOT of the explicit levels now. SECOND: N0 says "in the logical order of the OPENING brackets" and means it. Resolving a pair when its closer arrives gets the inner pair first, and `a ( ( b ) DIE ALEF )` at an RTL paragraph level then resolves the inner pair against the plain `a` instead of against the outer bracket the strong R had already made R. So BD16 RECORDS pairs and N0 sorts them. AND THE OVERRIDE IS NOT APPLIED TO THE FORMATTING CHARACTERS: X2 to X5 say nothing about resetting an LRE or RLO's type and X6 excludes them explicitly, while X5a to X5c say in as many words to reset an isolate initiator -- applying it to both turned an RLE inside an RLO into an R, after which X9 no longer recognised it as removed |
| [ ] | D286 | A MILLION AND A HALF ASSERTIONS DID NOT COVER THE TABLE THEY LOOK THINGS UP IN | A mutation that prepended a bogus row to `kin/bctable.kin`, and another that did the same to `kin/bptable.kin`, both survived the entire bidi corpus. The reason is structural rather than an oversight in the corpus: `BidiTest.txt` names bidi classes directly and never looks a code point up at all, and `BidiCharacterTest.txt` is real text, which touches a few thousand of the 1114112 code points -- so a table can be truncated, shifted by a row or missing a range everywhere the corpus does not look, which is most of Unicode. THE GENERATOR IS NOT THE CHECK EITHER: asking it to confirm its own output proves nothing. `kin/scripts/bidi.go` now reads `DerivedBidiClass.txt` and `BidiBrackets.txt` a SECOND time, in Go rather than Python, and holds every code point's class, bracket kind, fold and pair against the table -- so a mistake has to be made twice in two languages to pass. THE SAME HOLE IS OPEN IN `bb graphemes` AND `bb words`, whose tables no test verifies directly either; parked rather than fixed blind, because the fix there is the same twenty lines and the tables have their own conformance files for the algorithm |
| [ ] | D287 | A SURVIVOR THAT IS TRULY EQUIVALENT STILL OWES AN INVARIANT UNDER TEST | W1 turns an NSM that follows an isolate initiator or a PDI into ON, and disabling that clause outright changed no answer in 1815603 assertions -- twice over. The initiator half is UNREACHABLE: BD13 puts an isolate initiator either last in its isolating run sequence or immediately before its matching PDI, so no NSM ever follows one within a sequence, and made to write a strong R instead it moved nothing. The PDI half is INVISIBLE: ON and PDI are both `NI`, and after W1 nothing distinguishes the members of that set. Neither observation is licence to delete the rule -- the resolved types are an output in their own right and a shaper should see what UAX #9 describes -- but D276's taxonomy asks for the invariant to be tested rather than asserted, so a mutation that drops the isolates from `NI` was added and the conformance files object to it at once. THE OTHER SURVIVOR WAS DEAD CODE and was deleted: W5 converted the whole ET run at once, which its caller already does one character at a time |
| [ ] | D288 | AN ALGORITHM WITH NO SPECIFICATION TAKES ITS SPECIFICATION FROM THE ENGINE IT MUST AGREE WITH | UAX #24 defines the Script and Script_Extensions properties and then leaves itemization to the implementation -- "programs must resolve any of the special Script property values ... based on the context of the surrounding characters" is the whole of the guidance, and there is no conformance file. So `nome.script` is a port of Blink's `ScriptRunIterator`, rule for rule, and `test/script/runs.txt` is Chromium's own `script_run_iterator_test.cc` as data. THE SCRIPT NUMBERS ARE ICU'S AND THAT IS LOAD-BEARING: the rule that picks between two candidate scripts compares them as integers, lowest wins except that Latin always loses, and ICU's `UScriptCode` is a historical ordering -- Bengali is 4 and Devanagari is 10, so a character shared between them comes out Bengali, which Blink's own test calls out as not ideal and nome reproduces. A numbering of our own would change the glyphs. `kin/sctable.kin` reads the numbers out of a vendored `uscript.h`, and is the one generated table that does not use the `class 0 is the default` convention (D281), because its default is Unknown at 103 |
| [ ] | D289 | THE SCRIPT DATA IS AN INPUT TO THE ITEMIZER, NOT A LOOKUP INSIDE IT | `sc-itemize` takes the bracket kinds, the paired code points, the East Asian flags and the script sets as arrays, and `sc-runs` is the thin layer that fills them from the tables. That is the same seam Blink has as its `ScriptData` interface, and it is there for the same reason: TWELVE OF THE CASES THAT PIN THE SET ARITHMETIC DOWN CANNOT BE WRITTEN WITH REAL CHARACTERS -- Chromium says so itself in crbug.com/527329 -- so the gate drives the algorithm with sets of its own. kin has no closures and no interfaces, so where Blink injects a vtable nome passes data, which costs one fill per call and buys the same testability |
| [ ] | D290 | A PORTED ALGORITHM'S OWN TEST SUITE COVERS THE RULES IT WAS WRITTEN BESIDE, NOT THE RULES THAT EXIST | Twenty-four mutations against `nome.script`, six survivors, and NOT ONE was an equivalent mutant -- every one was a rule Chromium's `script_run_iterator_test.cc` does not exercise. Three needed real characters nobody had thought to use: U+0375 is Greek with Script_Extensions Coptic and Greek, and Coptic is 7 against Greek's 14, so without the primary-to-front rule a Greek numeral sign starts a Coptic run; U+02CD is Common with Latin and Lisu, so without the Latin demotion it starts a Latin one; U+16EB is Common with one extension, and dropping the Common that keeps it matching anything splits a Latin word in three. Three needed the mock language, because the set arithmetic they pin down has no real spelling (D289). THE LESSON IS ABOUT INHERITED CORPORA: a suite written alongside an implementation tests the cases its author had in mind, and porting the implementation ports that blind spot with it -- so a mutation pass is not optional for a port, it is how the port finds out what it did not inherit |
| [ ] | D291 | THE SAME DEFAULT STATED TWICE IN TWO FILES, AND THE PROSE ONE IS WRONG | `LineBreak.txt` says in English that unassigned code points in U+1F000..U+1FAFF default to ID. `DerivedLineBreak.txt` says the same thing in `# @missing:` lines as U+1F000..U+1F7FF and U+1F900..U+1FAFF -- leaving Supplemental Arrows-C out -- and `LineBreakTest.txt` sides with the machine-readable one, calling U+1F8FF `XX_ExtPictUnassigned`. Believing the prose fails 71 of Unicode's own cases, all about that one code point, which is how this was found. THE MACHINE-READABLE STATEMENT WINS AND THE PROSE GETS A CROSS-CHECK: the generator reads `DerivedLineBreak.txt` and then requires `LineBreak.txt` to agree on every one of the 358578 code points it lists outright, so a version mismatch between the two vendored copies cannot pass. Third in the family, after the `@missing` lines of `DerivedBidiClass.txt` (D283) and the table no corpus covers (D286) |
| [ ] | D292 | A CORPUS GENERATED FROM n-GRAMS TESTS RULES OF LENGTH n | Thirty mutations against `nome.linebreak`, one survivor, and it was LB25's `PO x OP IS NU` -- the only rule in UAX #14 that looks TWO characters past the boundary. `LineBreakTest.txt` is generated from pairs, and from triples with a combining mark inserted, so a four-character pattern has no case in it at all and deleting the lookahead passes all 19346 of them. `test/linebreak/extra.txt` closes it with `$(.5`, which is what the rule is for. This is the same shape as D290 and generalises past it: Chromium's suite has the blind spots of the person who wrote it, and Unicode's has the blind spots of the program that generated it. NEITHER IS A REASON TO DISTRUST THE CORPUS -- both found real bugs first -- but a mutation pass is what tells you where the corpus stops |
| [ ] | D293 | SHAPING PARITY IS NORMALIZATION PARITY, AND THAT IS HOW A MISSING ROADMAP ITEM WAS FOUND | P3.9 began by asking what HarfBuzz does to a buffer before it applies a lookup, and the answer is that it NORMALIZES it: `hb-shape` on `e` followed by U+0301 answers the one glyph `eacute`, which a shaper that did not normalize could never reach. nome had no normalizer and neither SPEC nor ROADMAP mentioned one, so P3.9 as written could not have matched HarfBuzz on any text with a combining mark in it -- which is most text. UAX #15 is now P3.8d and done. TWO OTHER CONSUMERS WERE ALREADY WAITING and neither had asked either: CSS matches an identifier and a `font-family` name after normalization, and a search over the document tree has to compare the strings a reader considers equal. THE LESSON IS ABOUT ORDER OF WORK rather than about Unicode: an item's real prerequisites show up when you start it, and a roadmap that is only revised at the end of an item revises it too late |
| [ ] | D294 | A CONFORMANCE FILE THAT COVERS THE ALGORITHM STILL DOES NOT COVER THE TABLE, IN A THIRD SHAPE | `NormalizationTest.txt` is the strongest corpus nome has -- twenty equalities per line and a rule that pins every code point NOT in it -- and two mutations walked through it: a bogus row at the head of the combining-class table and another at the head of the primary-composites table. The reason is structural: Part 1's rule covers the DECOMPOSITIONS, because a code point with a mapping it should not have normalizes to something else, but a combining class is invisible in a one-character string and a composite needs a PAIR to be reached. The fix is the strongest form of the D286 answer yet: the generated arrays are compared ROW FOR ROW against a second parse of the same UCD files, which is possible here because `defdata` emits a plain array the harness can import. THE OTHER SURVIVOR IS EQUIVALENT: composition sets a leading combining mark's class to a value no real class can reach, and setting it to the mark's own changes nothing, because a decomposition whose first character is a non-starter is always a composition exclusion -- so the gate checks that invariant against the UCD and the line stays |
| [ ] | D295 | A SHAPER DOES NOT NORMALIZE THE WAY UNICODE DOES, IN TWO SEPARATE WAYS | First, it is FONT-AWARE: HarfBuzz decomposes a character only when the font has no glyph for it and recomposes a pair only when the font has one for the composite, so the same text is one glyph in a font with the precomposed form and two in a font without. Second, THE COMBINING CLASS IT SORTS BY IS NOT UNICODE'S: `_hb_modified_combining_class` permutes the fixed-position classes, Hebrew into the order the SBL Hebrew manual gives and Arabic, Syriac, Telugu, Thai, Lao and Tibetan likewise. It is not cosmetic. `SHIN, SHIN DOT, QAMATS` canonically orders to `SHIN, QAMATS, SHIN DOT`, because the qamats is class 18 and the shin dot is 24 -- and then the font's `ccmp` cannot see the shin beside its dot, the presentation form never forms, and the word is drawn with three glyphs where every other engine draws two. UAX #15 is the substrate and the shaper is the authority |
| [ ] | D296 | A MUTATION THAT SURVIVES CAN BE A FACT ABOUT THE CORPUS'S FONT | Twenty-four mutations against `nome.shape`, seven survivors, and not one of them is a bug or an equivalent mutant: each names something `LiberationSansBold.ttf` cannot express. The font has no `DFLT` script, makes no feature required, has no lookup two enabled features share, and has no Extension subtable -- so four rules have nothing to bite on. THE OTHER TWO ARE THE INTERESTING ONES: the font-aware half of normalization cannot be tested with a font that has EVERYTHING, and this one's Latin, Greek, Cyrillic and Hebrew coverage is complete, so `decompose only what the font lacks` and `compose only what it has` are both unfalsifiable here. The rule is written from HarfBuzz's source rather than from a passing test, which is worth saying out loud; closing it needs a subset font built for the purpose (P3.9c). Two more survivors WERE closed by adding cases -- composition blocking and lookup index order -- which is the difference between a limit and an omission |
| [ ] | D297 | THREE RULES ABOUT POSITIONS THAT ARE IN NEITHER THE FONT NOR THE SPECIFICATION | A MARK HAS NO ADVANCE whatever `hmtx` says -- Liberation gives one Hebrew point 682 units of width, and a shaper that believed it pushes the rest of the word along; HarfBuzz zeroes the advance of every glyph GDEF calls a mark, and leaves the offset alone, which is the variant the default shaper uses and not the one its own source reaches for first. A MARK'S OFFSET IS SUMMED AT THE END: the lookup records the anchor difference and which glyph the mark hangs on, and the offsets are added up afterwards in ascending order, so a mark on a mark on a base inherits both. AND `IN BETWEEN` DEPENDS ON THE DIRECTION -- going forwards the pen is past the base by everything from the base up to the glyph before, going backwards it is short by everything from the glyph after the base up to the mark. Getting the last one wrong puts a Hebrew point a whole letter to the left, which is how it was found |
| [ ] | D298 | A CLUSTER IS NOT A GRAPHEME, AND THE ZERO-WIDTH JOINER IS THE ONE FORMAT CHARACTER THAT JOINS | A cluster says which part of the text a glyph came from, and HarfBuzz's default level merges each mark into the cluster of the character before it -- so a letter and its accent report ONE position whether or not they compose. Two rules were derived by asking `hb-shape` one character at a time rather than by reading anything. EVERY COMBINING MARK CONTINUES A CLUSTER, INCLUDING THE IGNORABLE ONES: a variation selector and the combining grapheme joiner are both `Mn` and both `Default_Ignorable`, and being hidden is about what is DRAWN. AND U+200D CONTINUES ONE, ALONE AMONG THE `Cf` CHARACTERS -- U+200B, U+200C, U+00AD, U+2060, U+180E and U+FEFF all stand alone, and the zero-width joiner joins what it sits between, because an emoji sequence is one cluster. MERGING A RANGE ALSO GROWS IT: if the glyph after already shares the cluster of the last glyph in it, it comes along, or a Hebrew ligature of two letters with a point on the second leaves the point pointing at a letter that is no longer there. HarfBuzz's backward half is bounded by the buffer's read cursor, which for every caller here IS the start of the range, so it cannot run and is absent rather than unreachable |
| [ ] | D299 | A CORPUS THAT CANNOT FAIL NEEDS A FONT BUILT TO MAKE IT FAIL | D296 found two rules that no test could falsify: decompose only what the font lacks, and recompose only what it has. Neither can be tested against a font whose repertoire is COMPLETE, and `LiberationSansBold.ttf` has every composite Unicode can form in the scripts it covers -- so the rules were written from HarfBuzz's source and believed. The answer is not a better test, it is a different FONT: `kin/scripts/subset` builds `SubsetLatin.ttf` with `hb-subset`, keeping ASCII, a handful of marks and exactly one precomposed letter, and the four cases that were one answer become four. The corpus switches fonts with an `@font` line, because a font is part of a case rather than a property of the gate. IT IS COMMITTED RATHER THAN BUILT AT GATE TIME: a corpus that depends on a tool's version fails on someone else's machine for a reason that has nothing to do with nome |
| [ ] | D300 | THE FONT THAT USES A LOOKUP TYPE IS THE FONT THAT NEEDS A COMPLEX SHAPER, SO THE FONT WAS BUILT | Eight lookup types were left after P3.9b, and every real font that uses them is either proprietary -- Apple's SF and Microsoft's Arial both do, and neither can be committed -- or Arabic, which needs a joining state machine and a per-glyph feature mask before `hb-shape` and nome would agree about anything at all. So `kin/scripts/lookupsfont.py` BUILDS one out of Liberation's outlines and a feature file, with every lookup under a feature the default shaper turns on and glyphs that are deliberate nonsense. TWO OF ITS RULES EXIST TO REACH HALVES OF THE ALGORITHM NOTHING ELSE DOES: its ligature ignores marks, so `f acute i` ligates and the accent becomes component 1 -- the only way to reach the half of mark-to-ligature positioning that uses a component index -- and plain context, which chaining replaced and no feature file can ask for, is written by hand in the builder. IT ALSO TAUGHT A RULE ABOUT FEATURE LISTS: a language system lists feature INDICES and a shaper takes the FIRST whose tag matches, so a second `ccmp` appended to the list is never reached |
| [ ] | D301 | A JOINING SCRIPT IS A DIFFERENT SHAPE OF PLAN, NOT MORE FEATURES | Arabic is the default shaper's opposite: a letter's form depends on its neighbours, so `init` must reach the first letter of a word and `fina` the last, and a plan that runs every lookup over every glyph cannot say that. So a plan stopped being a list of lookups and became a list of (STAGE, LOOKUP, MASK). THE MASK is which glyphs a lookup may touch -- each of the seven joining features gets a bit, the state machine gives each letter exactly one of them, and a lookup runs at a glyph only where the two meet. THE STAGE is a barrier: HarfBuzz pauses after each of the seven, so the order is by stage first and by lookup index only within one -- sorting every lookup together is right for a font whose lookups happen to be in feature order and wrong for any other. FOR EVERY OTHER SCRIPT EVERY MASK IS 1 AND NOTHING MOVED, which is how a cross-cutting change to the plan, the buffer row and every lookup landed without altering one existing answer -- 949 cases before, 949 identical after. And the joining types' default is in the prose again and is not a range: unlisted Mn, Me and Cf are transparent, 2251 code points of them, and a shaper that forgot it would let a combining mark break a join |
| [ ] | D302 | AN UNFALSIFIABLE RULE NEEDS A FONT THAT CONTRADICTS IT, NOT A CASE | The plan sorts by stage and then by lookup index, and a mutation that dropped the stage and sorted by index alone shaped 984 cases correctly -- because every real font lays its lookups out in feature order, so the two orders agree and no amount of text can tell them apart. `JoinOrderArabic.ttf` is `NotoSansArabicSubset.ttf` with its ten `rlig` lookups moved IN FRONT of the joining ones and every reference remapped, feature records and the nested `SubstLookupRecord`s alike. HARFBUZZ DOES NOT NOTICE -- it goes by stages -- so the 35 cases are repeated verbatim rather than re-recorded, and the assertion is that the answer does NOT change; the mutation now turns all 35 red. This is the third time the fix for a survivor was a better input rather than a better test (D296 `SubsetLatin.ttf`, D300 `LookupsLatin.ttf`), and the first where the built font differs from its parent in nothing an answer can see. One mutation still survives: with all seven joining features at one stage the answers hold, because no joining feature in this font feeds another -- that is what Syriac's `fin2` and `fin3` are for, and it waits on a Syriac font |
| [ ] | D303 | SHAPE ONCE PER PARAGRAPH, AND THE ROADMAP CITED THE WRONG SECTION | P3.9e said "SPEC §7 says shaping must not be done per line". §7 is DETERMINISM and says nothing of the sort; no section did. The rule is real and worth stating, so it is now in §2's text bullet rather than assumed: a line breaker that reshaped each candidate line would shape the same text once per break it tried, and would be WRONG as well as slow, because a shaped run is not the concatenation of its halves -- a kern, a ligature or a joining form spans the boundary. So the paragraph is shaped once, a line takes a slice, and the boundaries where a slice is not allowed are the ones HarfBuzz marks `unsafe-to-break`. Amending the spec rather than quietly implementing the sentence it did not contain is the rule the loop is run under |
| [ ] | D304 | A BREAK IS BETWEEN CLUSTERS, WHICH IS WHY THE FLAG IS NOT "DID A LOOKUP MATCH HERE" | The unsafe-to-break flag marks a boundary the text may not be split at, and the obvious implementation -- flag every glyph inside a lookup's matched range -- disagrees with HarfBuzz on most Latin text with an accent in it. A mark lookup matches a base and its mark and they are ONE cluster: there is no boundary between them to make unsafe. A kern matches two letters, which are two clusters, and the second one's glyphs are flagged -- all of them, because the flag is per cluster and a decomposed letter is several glyphs of one. Three more things fell out of getting it right: the flag has to be swapped by the RTL reversal, where the mask and the attachment do not because they are spent by then; the Arabic state machine has to record it when it reaches back to rewrite the previous letter, which it carries in the action cell as +8; and A CHAIN MUST ADVANCE BY WHAT IT LEAVES, not by what it matched -- Liberation's Hebrew `ccmp` chain runs a ligature that shortens the buffer, nome's cursor landed one glyph past the next letter, and every glyph still came out right because that letter's chain had no ligature to run. THE FLAG IS WHAT NOTICED, which is the argument for comparing an extra number rather than an extra case |
| [ ] | D305 | A SAFE CUT IS CHECKED BY TAKING IT | A flag that is only recorded is a flag nothing tests. So for every cut `sh-cut-safe` allows, the gate shapes BOTH HALVES and compares them with the slice of the whole -- 785 of them, against 1164 the flag held back, and the comparison is the glyphs, the clusters, the advances and the offsets, with the flag itself excluded because the lookup that set it is exactly the one the cut removed. The width is checked the same way: `sh-slice-first`, `sh-slice-last` and `sh-slice-width` against the same glyphs added up by other code. This is the second oracle the shaper has -- HarfBuzz says what the flag IS, and reshaping says what it MEANS |
| [ ] | D306 | WITH NO ORACLE, STATE THE RULE THREE TIMES | Every gate before this one had something to ask: the UCD for the property tables, `hb-shape` for the glyphs, Unicode's own test files for the segmentation. Which break a line TAKES has no such answer -- it is a browser's, and there is no browser here. So `bb lines` states the rule three ways and checks that all three agree: the corpus records the lines as readable text (a regression test, and the only one a human can check by eye); a SECOND IMPLEMENTATION in the harness re-derives them from the same shaped widths, written straight from the CSS rule in Go (which catches a kin bug a Go transcription does not share -- the same admission `test/fonts/README.md` makes about the metrics gate); and SIX INVARIANTS say what greedy first fit means for any text at all, which is the only one of the three that is a specification. The marginal cases were checked against `hb-shape` advances by hand -- `long word` is 9783 units and the column was 9000 -- so the recorded lines are measured rather than believed |
| [ ] | D307 | AN EMPTY PARAGRAPH IS ORDINARY, AND IT CRASHED THE SHAPER | The line corpus has a paragraph with nothing in it, because a blank line between two paragraphs is one and a line breaker will meet them. It panicked: `sh-propagate`'s left-to-right walk starts at the LAST glyph, and last of nothing is -1, which is a read before the start of the arena. Nothing in 1,116,734 shaping assertions had found it, because every case in the shape corpus has at least one character in it -- the hole was in the corpus, not in the reasoning. The fix is four lines; the lesson is that the boundary a gate cannot express is the boundary the next gate walks straight into |
| [ ] | D308 | THE GATE THAT COST HALF AN HOUR WAS DOING THE SAME WORK EIGHTY TIMES | `bb drift` took about 35 minutes and was twice killed by the machine for memory. The cause was one line: `for src in kin/*.kin; do kin/scripts/emit "$src"; done`. `kin/scripts/emit` IGNORES ITS ARGUMENT AND EMITS EVERYTHING -- it has to, because a namespace resolves against what its siblings export, so the emitter walks the whole dependency DAG or none of it, and its own first line says so. So the loop ran the full four-language emission once per source file: eighty times, for one answer. It now runs once and the gate takes 24 SECONDS. Two things worth keeping: a cost that looks structural is worth reading the code for before it is designed around -- the parking lot had already acquired an entry proposing a content-addressed emit cache, which would have been real work in service of a typo -- and a script whose contract is stated in its own header is still only as good as its callers' reading of it |
| [ ] | D309 | THE NO-BREAK SPACE IS THE ONLY THING A TOO-LONG LINE CAN STRETCH AT | `ln-expansion` has a rule that a line with no room does not stretch, and nothing could make it fail: a line only overflows when no break opportunity fitted, and every word separator is a break opportunity -- so an overflowing line has nothing inside it to widen. EXCEPT A NO-BREAK SPACE, which CSS Text §8 puts in the word-separator set (the same set `word-spacing` applies to) and UAX #14 refuses to break at. That is the case the corpus was missing, and adding it turned the rule from unfalsifiable into checked. Two more of the same shape came out of the same pass: a tab INSIDE a line rather than at the end of one, where it is trimmed and proves nothing, and a line holding the five separators past the Basic Multilingual Plane. And one mutation was right -- the guard said `slack <= 0` where zero divides into zero perfectly well, so only a NEGATIVE slack ever needed turning away |
| [ ] | D310 | THE LINE BOX HEIGHT IS NOT THE TALLEST BOX, AND AN ODD LEADING CANNOT BE HALVED TWICE | CSS 2.1 §10.8 says the height is `the distance between the uppermost box top and the lowermost box bottom`, which is easy to read as `the tallest box` and is not: two boxes of the SAME height at different offsets make a taller line than either. And §10.8.1 says an inline box is EXACTLY `line-height` tall, which decides an arithmetic question the prose does not raise -- `D'` has to be `line-height - A'` rather than `D + L/2`, because two independent halves of an odd leading do not add up to it and a line box one unit short of its own line-height drifts down the page. A mutation found that one, having survived a corpus whose every leading happened to be even; another found that every `text-top` box had zero leading, which is the one case where the parent's CONTENT area and the box's LINE-HEIGHT box coincide. Both were holes in the corpus rather than in the code. The specification also declines to place the baseline when a `top` or `bottom` box is tall enough for there to be a choice, so the choice is stated: `top` takes its room from below and `bottom` from above, in that order, which is what browsers do and is at least a function of the input (SPEC §7) |
| [ ] | D311 | THE BOUND BELONGS TO THE READ, NOT TO THE CALLER | Ten mutations over the hyphenator; nine died. The tenth removed the caller's guard against asking for a substring longer than the word that is left, and nothing noticed -- not because the guard is useless but because `hy-compare` would have read one cell past the end of the arena and the word list never lined up a pattern long enough to make it. That is a survivor worth more than the nine: the answer was not a case that catches it but a reader that cannot be misused, so the bound moved INTO `hy-compare`, which now answers `less than` for a substring that runs off the end. The mutation now survives on purpose and the comment says so. Two other things this module settles: the oracle is `pyphen` RUN over the same dictionary at gate time rather than a list of answers, which is the `hb-shape` argument again; and the limits are parameters rather than constants, because `hyphenate-limit-chars` is a CSS property and the dictionary's own header is a suggestion both implementations ignore |
| [ ] | D312 | A FLOAT CAN ONLY START ON A SHELF | CSS 2.1 §9.5 gives nine rules and two of them are the algorithm -- as high as possible, then as far to its own side, with height preferred. The other seven say which positions are legal. The implementation follows from one observation: a float can only begin at the flow position it arrived at or at the BOTTOM EDGE of a float already placed, because between two such edges nothing about the available width changes. So there are at most n+1 candidates, they are already in order, and the answer is the first that fits. The gate then checks the seven legality rules as assertions over every placement rather than as prose, which is what `bb adjoin` does with §8.3.1 -- and it caught two cases that were wrong when they were written: a float needing the whole width clears BOTH floats above it rather than the first, and two end-side floats fit beside each other when the band is exactly wide enough, because `as high as possible` is about room and not about how crowded the shelf looks |
| [ ] | D313 | THE FOUR BREAKING RULES ARE A LADDER, AND AN EXHAUSTIVE GATE IS AFFORDABLE HERE | css-break-3 §4.4 gives four rules and then says that if they do not leave enough break points, rule 3 is dropped, and then rules 1, 2 and 4, and then the user agent may break anywhere. So the relaxation level is a PARAMETER of every rule rather than an afterthought: a paragraph of three lines in a page with room for two has to break somewhere, and an implementation that treats the rules as a fixed set loses the content off the bottom of the page rather than setting an ugly line. Two things followed. A forced page break is also a column break -- §4.3's `breaking through as many fragmentation contexts as necessary`, because leaving the page leaves the column that was on it -- and the converse is not true, so `bk-forces` is a table rather than a comparison. And THE GATE IS EXHAUSTIVE: the module has no state, twelve values, three kinds and three levels, so every combination is checked against a second implementation rather than a sample. 53,256 assertions. That is available because the answer space is small and is not available for line breaking, where the input is every string |
| [ ] | D314 | THE MIDDLE MARGIN BOX IS CENTRED BY BEING SIZED AGAINST A BOX THAT DOES NOT EXIST | css-page-3 §5.3.2 states its priorities in order -- centre the middle box, minimise overflow, distribute in proportion to content -- and the first one decides the shape of the algorithm. B is resolved against an IMAGINARY box twice the larger of A and C, because that is the only way to keep it centred while the sides take what they need: whatever they take, B sees it as symmetric. Then A and C halve what B left. The side distribution is three cases of one piece of arithmetic -- by max-content when it fits, by the DIFFERENCE between max and min content when only the min widths fit, by min-content when nothing fits -- and two of the corpus's hand-worked answers were wrong until the harness's second implementation disagreed. Two cross-language rules also came out of this module and neither is about page margins: Rust will not lend the same arena twice in one call, and C# refuses a local a sibling scope already named. The first now has its own thirty-second script, `kin/scripts/rustc-arm`, so it is found before the four-arm gate |
| [ ] | D315 | A COUNTER STYLE THAT CANNOT REPRESENT A VALUE SAYS SO, AND THAT IS DELIBERATE | css-counter-styles-3 gives six systems and three of them can fail: `fixed` runs out of symbols, `symbolic` and `alphabetic` are defined only over strictly positive values, and `additive` can fail for a value its weights cannot reach. The specification's own example is `3 "a", 2 "b"` failing at 4 where `bb` would obviously work, and it says why it keeps the failure: `this is required to maintain the property that the algorithm runs in linear time relative to the size of the counter value`. So the module answers 0 and the caller falls back, rather than searching. Two implementation notes worth keeping: THE REPRESENTATION IS BUILT BACKWARDS -- three systems prepend, and a symbol is a STRING (a dice face, a go stone) rather than a character, so reversing code points at the end would spell each symbol backwards; the scratch arena collects symbol INDICES instead. And `decimal` gave the gate a real oracle: the numeric system over ten digits IS base ten, so 10,001 values are checked against the language's own integer formatting, which is the only thing here that did not come from reading the same paragraph twice |
| [ ] | D316 | CSS 2.1's COUNTER SCOPE AND css-lists-3's COUNTER ALGORITHM DISAGREE, AND THE ALGORITHM WINS | CSS 2.1 says a counter's scope `includes the element's descendants and its following siblings with their descendants`. css-lists-3 replaces that prose with a per-element algorithm: copy the parent's set, then append a preceding sibling's counter only `if element counters does not already contain a counter with the same name`, then take VALUES from the element immediately preceding in tree order. When the parent has a counter of the same name -- the common case -- the second step appends nothing, so a preceding sibling's counter is INVISIBLE to the elements after it, which the prose reads as including them. Three of the corpus's answers were written from the prose and were wrong; the module and the harness's independent implementation both follow the algorithm, which is the newer specification and the one browsers were re-aligned to. The other surprise is worth keeping in mind: an element takes its COUNTER from its parent and its counter's VALUE from whatever came immediately before it in tree order, which may be a cousin three levels down -- that is what lets one counter run through a document without the author minding the nesting |
| [ ] | D317 | AN OSCILLATING PROJECTION IS AMBIGUOUS, NOT RUNAWAY, AND THE TIE-BREAK MUST NOT DEPEND ON WHERE THE LOOP NOTICED | SPEC §2.2 requires a documented tie-break and does not choose one; P1.2 built the iteration order and the cap and recorded that its model could not oscillate, so the third requirement had nothing to test. A general projection can oscillate -- a running header that grows REMOVES a line rather than adding one, so a round can undo the round before it. Answering that with the cap's named error would be right for a runaway document and wrong for one that is merely ambiguous: it has two consistent answers and no reason to prefer either. So a cycling loop does NOT breach, and the winner is the smallest state in the cycle under a lexicographic order over its cells. The order is arbitrary and the PROPERTY is not: `keep whatever the loop was holding when it noticed` is not a function of the input, because it depends on where the loop started, and SPEC §7 requires the answer to be one. So the gate checks rotation invariance -- every cycle entered at each of its members must give the same winning state -- rather than checking the answer against an authority, there being none |
| [ ] | D318 | RESOLVING FLEXIBLE LENGTHS IS A FREEZE LOOP, AND SHRINKING IS WEIGHTED BY THE BASE SIZE | css-flexbox-1 §9.7 looks like a division of free space by flex factors and is not: the moment an item has a `min-width`, its proportional share may be below its minimum, and clamping it there leaves the others short. So the algorithm distributes, clamps, and FREEZES the items whose clamping went the same way as the total violation, then repeats with what is left -- which freezes at least one item per pass and so terminates. Two details are easy to get wrong and both are stated rather than derived. SHRINKING MULTIPLIES THE FACTOR BY THE BASE SIZE first, because taking the same proportion of each item's factor would take the same number of PIXELS from a small item and a large one and the small one would vanish; scaling by the base takes the same FRACTION from each. And a factor under one shares less than all the free space, which is what stops `flex-grow: 0.5` from taking the lot. The factors are carried in THOUSANDTHS because a flex factor is a CSS <number> and SPEC §7 forbids floats -- the specification's one comparison against 1 is a comparison against 1000 here and reads the same |
| [ ] | D319 | GRID PLACEMENT'S STEP 2 HAS NO RIGHT-HAND EDGE, AND TWO GUARDS HID EACH OTHER | css-grid-2 §8.5 places items locked to a row (step 2) BEFORE it decides how many columns the implicit grid has (step 3) -- and step 3's list of what widens the grid includes `items positioned in the previous step`. The first implementation here computed the column count first, because the occupancy array needs a stride, which made step 2 search inside a grid not yet wide enough to be searched in: a row-locked item in a full row would have looked for a column for ever. A surviving mutation found it. The fix is that the array's STRIDE and the grid's EDGE are two different numbers and only the cursor step has an edge. The same pass turned up a MUTUALLY-MASKING PAIR: the edge check inside `gp-fits` and the cursor's wrap each make the other unobservable, so each survives alone -- and weakening BOTH places a two-column item off the edge of a three-column grid, which is how it was shown that neither is dead code. They are kept and the pair is documented, which is the third time a survivor has been an equivalent mutant worth a paragraph rather than a deletion (D311, D317) |
| [ ] | D320 | ONE SENTENCE AT THE END OF §12.5 IS WHAT MAKES THE TWO STEPS AFTER IT MEAN ANYTHING | css-grid-2's track sizing ends §12.5 with `if any track still has an infinite growth limit (because, for example, it had no items placed in it or it is a flexible track), set its growth limit to its base size`. Without it §12.6 grows the flexible tracks -- their limit is infinite, so nothing stops it -- and §12.7 has nothing left to do: a grid of `1fr 3fr` comes out half and half instead of a quarter and three quarters. The corpus caught that before any mutation did, along with §12.8 (stretch auto tracks), which is the ORDINARY case rather than the exception because `normal` is `align-content`'s initial value. And §12.8 divides the FREE SPACE equally, not the container: two auto tracks holding 30 and 50 in a container of 600 come out at 240 and 260, not 250 each -- this corpus was written from the second reading and was wrong. Two mutations survived and both were the mutation's fault rather than the gate's: a smaller equal share converges to the same answer because maximise loops until nothing moves, and a guard against an infinite growth limit is unreachable through the whole pipeline because the sentence above makes every limit finite first -- so the gate now calls `gt-init` and `gt-maximise` on their own, where that state exists |
| [ ] | D321 | A SUBGRID IS A TRANSLATION, AND A LATER STEP CAN HIDE THE ONE BEFORE IT | css-grid-2 §9 says a subgrid `acts as if it was completely empty for track sizing purposes in the subgridded dimension` while `the subgrid's own grid items participate in the sizing of its parent grid`. So there is nothing to size and the module is a translation: the subgrid's items, in its own track numbering, become the same items in the parent's -- and the gate sizes the PARENT, because that is the only place the answer shows. The subgrid's own edges become an extra margin on the items against them, and nesting is applying the translation twice, which the gate checks as an equality against one subgrid whose edges are the sum. FOUR OF EIGHT MUTATIONS SURVIVED THE FIRST PASS for one reason: every corpus case used tracks with an `auto` maximum, and §12.8 stretches those to fill the container whatever the items asked for -- so the edge margins and the clamping were invisible behind it and the answers were right for the wrong module. A track whose maximum is `max-content` does not stretch, so its size IS the contribution. A later step that normalises the answer hides the step before it, and a corpus has to reach past it |
| [ ] | D322 | FIXED TABLE LAYOUT IS NAMED FOR WHAT IT REFUSES TO LOOK AT, and what 17.5.2.1 leaves open has to be decided in the module | `The horizontal layout of the table does not depend on the contents of the cells; it only depends on the table's width, the width of the columns, and borders or cell spacing` -- so a renderer can start drawing as soon as the FIRST ROW has arrived, and a cell in a later row that is wider than its column overflows rather than widening it. Later rows are therefore not an input to `tf-layout` and there is nowhere to pass one. Three sources in order: a column element, then a first-row cell divided over the columns it spans, then an equal share of what is left -- and a table wider than its columns spreads the extra over them, while columns wider than the table OVERFLOW it and the returned width exceeds the width asked for. THE SPANNING RULE IS ELEVEN WORDS (`the width is divided over the columns it spans`) and three things it does not say are decided here: a spanning cell covers the SPACING between its columns as well as the columns, so that comes off first or the cell ends up a gap wider than it asked; a column element has already spoken, so its width comes off too and only the still-automatic columns divide the rest, since the reading that ignores it makes a cell of 150 over a fixed 100 come to 250; and what is left divides equally with the remainder at the front, a cell narrower than what is fixed leaving nothing rather than going negative. THE REMAINDER GOES TO THE FIRST AUTOMATIC COLUMN AND NOT THE FIRST COLUMN -- a mutation that handed it to column 0 survived the first pass because every case until then had column 0 automatic, and handing it to a column a column element had already fixed makes that element's width a lie. Two of twelve mutations were first `caught` only by a Go compile error, the dropped remainder leaving its variable unused, which is not a catch: re-run in a compiling form, one of the two survived and the corpus grew a fifteenth table. The second implementation divides by CUMULATIVE BOUNDARIES rather than equal-share-plus-remainder, so the two agree exactly on the table and on the sum of the columns and column by column to within the number of columns -- which is exactly the freedom the specification leaves and no more |
| [ ] | D323 | AUTOMATIC TABLE LAYOUT IS A DECISION AND NOT A READING, and its one normative sentence is the one that shapes the interface | CSS 2.1 §17.5.2.2 disowns itself three times -- it `reflects the behavior of several popular HTML user agents`, `UAs are not required to implement this algorithm [...] they can use any other algorithm even if it results in different behavior`, and `the remainder of this section is non-normative`. So the shape is the specification's and every place the prose stops short is answered in the module beside the code, per SPEC §13.3. WHAT IS NORMATIVE is that the input `must only include the width of the containing block and the content of, and any CSS properties set on, the table and any of its descendants` -- so a cell arrives as the two numbers its content decides and nothing here asks what the content was: measuring is the caller's, choosing is the module's. THE SENTENCE THAT DOES NOT WORK AS WRITTEN is the one for a table with `width: auto`: `if EITHER CAPMIN or [...] MAX is less than that of the containing block, use max(MAX, CAPMIN)`. CAPMIN is zero for the great majority of tables, which have no caption, so almost every table satisfies `either` and takes max(MAX, CAPMIN) whatever MAX is -- a table with wide content OVERFLOWS ITS CONTAINING BLOCK though its columns would have fitted, and the containing block is discarded by the sentence meant to respect it. `ta-used` is SHRINK-TO-FIT instead, min(MAX, containing block) floored at MIN and CAPMIN, which is the shape the rest of CSS 2.1 calls by that name. FOUR MORE DECISIONS: a cell's maximum is never below its minimum, which is what makes the rest arithmetic rather than case analysis; a spanning cell widens the columns it crosses by EQUAL amounts, which is what `widen all spanned columns by approximately the same amount` says and is not what browsers mostly do; the spacing a spanning cell crosses counts toward holding it, as in fixed layout (D322); and the extra is shared IN PROPORTION to how much room each column still wants, since equal shares would pad a column holding one word while the column beside it was still wrapping. AND THE REMAINDER IS ONE UNIT EACH rather than all of it to the first column that wanted any -- a bound and not a preference, because a column that wants anything wants at least one unit more than its truncated share and the remainder is smaller than the number of such columns, so no column is pushed past its own maximum. The first version handed it to the front and did push one past; a mutation and an invariant said so together. ONE SURVIVOR IS EQUIVALENT AND IS RECORDED RATHER THAN FIXED: a column element's width is pushed into both the minimum and the maximum, and removing it from the maximum changes no answer, because the maximum is lifted to the minimum at the end of `ta-columns` anyway -- it stays because the specification states the floor for both, and leaving it to a normalising step would make a stated rule an accident of a different one |
| [ ] | D324 | THE FOUR BORDER-CONFLICT RULES ARE ONE COMPARISON, and a rule that STOPS the comparison is a rule that leaves the answer to arrival order | CSS 2.1 §17.6.2.1 lists the styles `double, solid, dashed, dotted, ridge, outset, groove, and the lowest: inset`, so numbering them in that order with `none` under them and `hidden` over them makes rules 2 and 3 the same `>` and leaves rule 1 the only special case. Nothing about the numbering is a choice; it is the list. RULE 4 READS AS THOUGH IT WERE ABOUT COLOUR -- `if border styles differ only in color` -- and means `where everything the earlier rules compare is equal`; colour is not modelled here at all, because the winning ELEMENT is the answer and its colour comes with it. So rule 4 is implemented as what it does: nearest element first, then further up, then further toward the start. THE WRITING DIRECTION APPEARS EXACTLY ONCE, in that last clause, because the rule is about which element came first and not about which side of the page it is on -- and two elements of the same kind meeting at one edge can differ in only one coordinate, so whether the row or the column is compared first is unobservable and is not a decision worth inventing. THE BUG THE GATE FOUND ON ITS FIRST RUN: rules 1 and 2 stop the comparison, so two `hidden` candidates -- or two `none` candidates, which is the ordinary case for most edges of most tables -- came out INCOMPARABLE, and the resolution then depended on the order the box tree happened to hand the six candidates over. Nothing is drawn either way so no picture changes, and that is exactly what makes it the kind of thing a corpus of pictures never catches: the gate asserts the ORDER instead, from both sides and under a reversal and a rotation. Both rules now fall through when the two sides are the same kind. AND AN ODD BORDER HAS NO HALVES: §17.6.2 centres it on the grid line, CSS 2.1 does no integer arithmetic, and the extra unit goes to the END side so a table's own border is not systematically thicker at the top and left than at the bottom and right (SPEC §7). SIX OF SIXTEEN MUTATIONS SURVIVED THE FIRST PASS and none of them was about the module. THREE MUTATED A CONSTANT THE HARNESS HAD COPIED: the Go side held its own style and element numbering written out again, so moving `solid` down a rank or swapping `ridge` and `outset` changed the module and left the corpus reading the old numbering. Taking the codes from the module fixes the drift but cannot catch a SWAP, because swapping two constants moves the corpus with them -- what catches a swap is naming both rankings in the specification's own order and asserting the module's codes run strictly down them. THE OTHER THREE NEEDED A CANDIDATE CSS ITSELF WOULD NEVER BUILD, a `hidden` or a `none` carrying a non-zero width: CSS computes both widths to zero, so rule 2 and both guards in `bc-used-width` were invisible behind that -- and the module says in as many words that it does not depend on the caller having zeroed them, so the corpus has to contain what the module claims to survive. The first of the three is the trap the specification flags itself, `but note that none is the default value for the border style`: `border-width: 10px` alone is a WIDE NONE, and an implementation comparing only widths draws it |
| [ ] | D325 | A TABLE'S HEADER AND FOOTER COST EVERY PAGE, and a fragment that takes no rows is a loop that does not end | CSS 2.1 §17.2 says only that a print user agent MAY repeat header rows and MAY repeat footer rows on each page a table spans -- a permission twice over, no algorithm, and nothing about what repeating costs. So this is a written decision against what print engines do (SPEC §13.3), and there are four. THE FRAME COMES OFF EVERY PAGE: a reader who turns the page mid-table needs to know what the columns are, which is the whole reason the feature exists, and a footer that appeared only at the end would leave the first page's last row sitting on nothing. The visible consequence is that five rows of thirty on pages of a hundred with a ten-and-ten frame come out two, two and one -- not two and then three, which is what a table that paid for its frame once would give. A ROW IS ATOMIC HERE, because splitting one is a question about its cells and belongs with P4.9. EVERY FRAGMENT TAKES AT LEAST ONE ROW even where the frame and that row overflow the page, since a fragment with no rows makes no progress and a table that never ends is not a document -- so the overflow is reported in the fragment's height and the table advances, which is the one place this module answers something a page cannot hold. AND A FORCED BREAK STARTS A FRAGMENT, the flag coming from `nome.breaks` where break values are read, so the two compose instead of each knowing half of the other's rules. THE FIRST PAGE IS USUALLY SHORTER and `tp-fragments` takes both numbers; a caller that passed one would silently assume every table began at the top of a page. AND A REPEATED HEADER IS NOT THE SAME BOX -- it cannot be a link target, is not counted again by `counter-increment`, and is not the row a reader means by `the` header -- so `tp-repeated` exists to be the place that says so, the distinction having nowhere else to live once the fragments are a list of row ranges. THE MUTATION THAT COULD NOT BE RUN THE USUAL WAY is the guarantee itself: remove the line that gives a fragment its one row and `tp-fragments` does not terminate -- and it does not merely spin, it pushes three cells per fragment into the output arena on every turn, so it allocates without bound. Left to run it took 1.8GB in eight minutes and the machine ran out of memory before the gate's own timeout could fire. So it is run alone under a hundred-second bound and reported for what it is, NON-TERMINATION AND NOT A CATCH, which is the strongest evidence any pass in this project has produced that a guard is load-bearing; and the ordinary pass carries a version of the same mutation that gives the fragment TWO rows instead of one, which terminates and is caught by the corpus, so the guard's other half is checked the usual way |
| [ ] | D326 | A PAGE AND A COLUMN ARE THE SAME BOX, and a balanced column is never shorter than its tallest block | css-break-3 calls both a FRAGMENTAINER -- `a box such as a page box, column box, or region that contains a portion (or all) of a fragmented flow` -- and they differ in what surrounds them and in how their size is decided, not in what happens inside them. So the filling is `nome.fragmentainer`, written once, and the two callers add what is theirs: `nome.tablepage` takes a header and footer off every box and puts them back on every height, `nome.multicol` makes them all one height and then searches for the height. It was extracted from `nome.tablepage` the moment P4.8 needed the same loop, the alternative being two copies of the three rules that make it an algorithm -- atomic blocks, at least one block a box, and a forced break starting one. CSS-MULTICOL-1 §3.4 IS WRITTEN OUT AS A PROGRAM in eleven numbered lines and is transcribed; §7 says only that a user agent SHOULD `try to minimize variations in column height`, so balancing is a written decision (SPEC §13.3): THE BALANCED HEIGHT IS THE SMALLEST AT WHICH THE CONTENT STILL FITS IN THE COLUMNS IT IS ALLOWED, since columns hold atomic blocks and their heights are whatever the blocks make them, while a shorter box makes every column shorter. AND NEVER SHORTER THAN THE TALLEST BLOCK, which is the correction the corpus forced and the commonest case there is: filling always makes progress by overflowing a box rather than leaving it empty, so `does it fit in n columns` is TRUE AT A HEIGHT OF ZERO -- two blocks in five columns `fit` in two columns of no height, each hanging out of its own. A column shorter than its own content has not been balanced, it has overflowed, and a search that cannot tell the difference always answers nothing. The height is found by HALVING THE INTERVAL, which is exact and terminates because more room never needs more columns -- the property `bb fragmentainer` asserts over every room there is, and the reason this is a search rather than an iteration with a rule for giving up. TWELVE MUTATIONS AND ONE SURVIVOR, which is equivalent and is recorded rather than removed: delete the early exit that hands back the whole flow when no height fits and the answer does not change, because the search then runs over an interval where nothing satisfies the predicate and `lo` climbs to `hi`, which IS the whole flow. It stays for D322's reason -- the early exit states the rule, and leaving it to be derived from where a binary search happens to land would make a stated rule an accident of a different one. The one real gap the pass found is a container NARROWER THAN ITS OWN GAPS, where W comes out negative and the clamp that stops it had nothing in the corpus to stop. AND ONE MUTATION WAS CAUGHT BY A CRASH rather than an assertion: a box claiming more blocks than remain made the gate index past the end of its own list, so the partition check now bounds-checks before it sums -- a broken filling rule produces exactly that, and a gate that crashes says less than one that names it |
| [ ] | D327 | THERE IS NOTHING TO BALANCE UNTIL THE CONTENT RUNS OUT, and one question answers the whole of nested fragmentation | css-multicol-1 §8.2: a multicol container with more columns than it has room for because of `the size of the page` has `additional column boxes moved to the next page(s)`. So the columns do not grow taller -- the container is A ROW OF COLUMNS PER PAGE, each no taller than the room that page has, fragmented like anything else; `columns` comes from `nome.multicol`'s §3.4 arithmetic and is not decided here, because how many columns a container has depends on its width and fragmenting it down the page does not change its width. AND §7.1 DECIDES THE REST IN ONE CLAUSE: `in fragmented contexts, only the last fragment is balanced`, which is the opposite of what a reader expects and obviously right once stated -- a fragment that is not the last has more content waiting, so shortening its columns only pushes that content further along. Every fragment but the last fills its page; the last, the only one with slack in it, is balanced. `balance-all` NEEDS A READING, since `even in fragmented contexts` does not say what a fragment with content after it is balanced AROUND: it takes whatever fills its page and is then as short as it can be while still taking that, because shortening it further would move content to the next page, which is a different fragmentation and not a balancing of this one. ONE FUNCTION IS THE WHOLE MODULE: `pc-covered` -- how many blocks do the first n columns hold at height h starting from block k -- and whether a page is the last, how much it takes if not, and how short it can be while still taking that are that question asked with different arguments. It does not decrease as h grows, because filling does not, so the search halves an interval rather than stepping. AND A BLOCK TALLER THAN THE PAGE OVERFLOWS ITS COLUMN: the search is floored at the tallest block in the range (D326) and capped at the page, and where the floor is above the cap the cap wins -- §8.1's visible overflow, the alternative being a column taller than its own page, which is not a page |
| [ ] | D328 | THE BACKTRACKING NEEDS NO APPEAL ENUM, because css-break-3 ALREADY ORDERS THE WAYS A BREAK CAN BE BAD | ALGORITHMS.md §2.8 says to adopt Chromium's early break candidates, and Chromium ranks them with an enumeration of its own invention -- perfect, violating orphans and widows, violating `break-inside: avoid`, last resort. §4's four rules are A LADDER rather than a set: rule 3 (orphans and widows) is dropped first, then rules 1, 2 and 4 (the avoids), and then a user agent may break anywhere. `nome.breaks` has taken that ladder as a parameter since P3.14a (D313), so the ordering here is READ FROM THE SPECIFICATION rather than borrowed -- and the two agree, which is worth knowing about Chromium's enum rather than about this module. Retreating is then: ask for a legal break at the strictest rung, and if there is none drop a rung and ask again. Three rungs and a last resort, ONE BACKWARD SCAN EACH, which is what collecting candidates during layout buys and the reason the alternative is exponential and this is not. THE LAST LEGAL BREAK AND NOT THE FIRST, because retreating further than you have to wastes the page -- but a LESS-VIOLATING BREAK FURTHER BACK STILL BEATS A WORSE ONE NEARER, because the rung is chosen before the candidate: a line break thirty units back that only breaks orphans is taken over a sibling break at the limit that breaks an avoid. A FORCED BREAK IS NOT A CANDIDATE BUT A CERTAINTY, asked for first and separately, and the EARLIEST one at or before the limit, since a fragmentainer that ran past it would contain a break it was told not to contain; a forced break inside monolithic content is not a break at all. THE RUNG IS PART OF THE ANSWER: a caller told it got a break at rung 2 has been told the page it is about to set violates a `break-inside: avoid` somebody wrote, which is invisible in the offset. AND THE LADDER IS MONOTONE, checked exhaustively over every break value against every break value in every kind of fragmentainer -- not a nicety: a ladder that took away a break it had already offered would let the retreat go backwards and forwards for ever, which is precisely what this module exists to prevent. ONE MUTATION SURVIVED THE FIRST PASS -- swapping `orphans` and `widows` on the way into `nome.breaks` -- because EVERY CLASS B CASE IN THE CORPUS HAD THE TWO SET TO THE SAME NUMBER, and a corpus that uses one value for two different things cannot tell them apart. Two cases where they differ, one line before the break and three after and the mirror of it, make the swap visible |
| [ ] | D329 | A BREAK VALUE TRAVELS TO WHERE A BREAK IS ALLOWED, and it stops at the context IT IS ASKING FOR rather than the first one it could break | css-break-3 §3.1.1 exists because `breaks are only allowed between siblings, not between a box and its container`, so `<div><p style="break-before: page">` asks for a break in a place where none is allowed and the value has to travel outward until it reaches a gap: a `break-before` on a FIRST in-flow child goes to its container, a `break-after` on a LAST one likewise, and `this propagation stops before it breaks through the nearest matching fragmentation context`. THE TRAP IS IN `MATCHING`: `bk-forces` says a forced page break is also a column break, which is true and is the wrong question -- a `break-before: page` inside a multi-column container must travel PAST the container to the page, and stopping it at the first context it could break would leave it inside the columns, setting a column break and losing the page. So `pr-target` answers what kind of fragmentainer a value is ASKING FOR, and propagation stops at a context of that kind and no other; `left`, `right`, `recto` and `verso` all target a page, the side being a constraint on the page rather than a different kind of break. FORCED VALUES ONLY, AND NOT AS A SIMPLIFICATION: the avoids reach a break point by the other road, since §4's rules ask each class whether any ANCESTOR says `break-inside: avoid` -- an avoid is read downward from the break point rather than carried upward from the box, so a module that propagated both would say the same thing twice, and `bk-combine`, which §3.1.1 points at for combining, is defined for forced values only. FLEX AND GRID ARE EXEMPT BY NAME (`except in layout modes which define more specific rules to account for reordering and parallel layout`), so a box that reorders its children takes nothing from them here rather than taking the wrong thing -- what those rules are is P4.11's. ONE BACKWARD PASS IS ENOUGH because the boxes are in document order, and the gate is mostly about that claim: a second implementation walks DOWNWARD from each box in turn, per box rather than per tree and in the other direction, so agreement means the single sweep really does carry every value the whole way. TWELVE MUTATIONS, ONE GAP AND ONE EQUIVALENT. The gap was the MIRROR of a case already there: a `break-before` on a child that is not the first had a tree, a `break-after` on a child that is not the last did not, and a corpus with only one of the pair cannot tell `first` from `last`. The equivalent is `pr-stops`'s first line, that a box establishing no context stops nothing -- remove it and no answer changes, because `pr-no-context` and `this value targets no kind of fragmentainer` are the same integer and a value with no target contributes nothing to `bk-combine` anyway. It stays because those are TWO DIFFERENT FACTS THAT HAPPEN TO SHARE A SENTINEL, one about a box and one about a value, and leaving the first to fall out of the second would make a stated rule an accident of an encoding -- D322's reason and the same call made there |
| [ ] | D330 | A BLOCK'S BREAK VALUE IS NOT A FLAG, and that is the whole of what nesting adds | `fg-fill` takes a boolean -- does a break happen here -- which is enough with ONE fragmentation context to break. Inside a multi-column container on a page there are two, and `break-before: column` and `break-before: page` are not the same instruction: the first starts a new column, the second ENDS THE PAGE and takes the whole row of columns with it. So the value is asked TWICE, WITH A DIFFERENT KIND EACH TIME -- which is what `bk-forces` has taken a kind for since P3.14a, and what was missing was anybody asking it twice: the inner answer becomes the flag the columns are filled with, the outer answer caps the page. THE TWO DIRECTIONS ARE NOT SYMMETRIC, because a forced page break is also a column break -- leaving the page necessarily leaves the column that was on it -- so a block forcing a page also forces a column and `bk-forces` says so without this module arranging it; the converse is false, which is why the cap is a separate question. A PAGE ENDED BY A FORCED BREAK IS NOT THE LAST PAGE, so under `balance` it keeps its height with the slack showing: §7.1 means it when it says only the last fragment is balanced, since the content has not run out but been INTERRUPTED, and there is still nothing to balance. AND THE FAR END BECAME A PARAMETER: `nome.fragmentainer` grew `fg-fit-to` and `fg-fill-range`, because a flow can be cut short by something outside it as well as begun part way along, and a multicol container whose content forces a page break part way down is filling its columns only as far as that break. Deeper nesting is `pc-nested` again with the pair of kinds moved out a level, which is why they are parameters and not assumptions. TEN MUTATIONS, ONE HANG AND TWO EQUIVALENTS WITH PROOFS. Taking the `+ 1` out of `pc-page-end` makes a page whose own first block forces an outer break cap at itself -- no progress, and the loop pushes four cells a fragment until the machine stops; it reached 3.8GB before being killed, so the process-group kill added after P4.7's hang works but a two-hundred-second window is long enough for an unbounded allocator to do real damage. The two survivors are equivalent and provably so: `pc-covered-to`'s boxes are the unbounded ones TRUNCATED AT THE CAP, so its count is exactly `min(what the columns would hold, what the cap allows)` and the branch reading it cannot tell the difference -- which also condemned the clamp that sat beside it, arithmetic restating a bound that held by construction; and `fg-fill-range` never STARTS a box past its far end, so a box may over-claim but the NUMBER of boxes is the same, and the bound stays because filling a range is that function's contract even where no present caller can see the difference. AND THE TWO QUESTIONS CAN DISAGREE COMPLETELY: with a region chain inside a page a `page` value ends the page and does NOT force a region break, so the inner flag stays clear and the page is capped by the outer question alone -- with a multicol container the two answers travel together, which is why asking twice is the design and not a formality |
| [ ] | D331 | THE LARGEST UNKNOWN IS NARROWER THAN ITS NAME: both specs decline to define the LAYOUT and then give normative rules anyway | css-flexbox-1 §10 and css-grid-2 §13 each say `the exact layout of a fragmented [...] container is not defined in this level` and each continues `however, breaks inside a [...] container are subject to the following rules` -- eight for flex, five for grid, and nearly the same rules, grid's list being flex's with the column cases removed. So what is undefined is how the tracks resize and where the content lands; WHERE THE BREAK OPPORTUNITIES ARE, HOW BREAK VALUES TRAVEL AND HOW MUCH ROOM THE NEXT FRAGMENT GETS are all decided, and implementing them makes the unknown a smaller question asked in one place rather than a fog over the whole of both layouts. `ROW` AND `COLUMN` DO NOT MEAN WHAT THEY USUALLY MEAN and the spec says so before anything else: they are the container's orientation WITH RESPECT TO THE BLOCK FLOW DIRECTION OF THE FRAGMENTATION CONTEXT, so a `row` container is one whose LINES stack the way the pages break and a `column` container one whose ITEMS do -- and a grid is always the first, which is exactly why its rule list is shorter. AND THIS IS THE RULE §3.1.1 DEFERRED TO when it exempted `layout modes which define more specific rules to account for reordering and parallel layout`: a flex item's break value does not go to its parent the way a block's does (D329), it goes to its LINE, because a line is what a break can happen between -- and then the first line's `break-before` and the last line's `break-after` go to the container, which is §3.1.1's shape again with the line standing in the middle. EVERY ITEM ON THE LINE AND NOT JUST THE FIRST, because the items on a line sit BESIDE one another and there is no break opportunity between them to carry a value; across ITEMS it is the other way, only the first and last reaching the container, since `forced breaks on other items are applied to the item itself`. A FORCED BREAK INSIDE AN ITEM REACHES NO SIBLING -- items on a line are laid out in parallel, so a break inside one is not a position in the others, and a reader expecting a page break in the first column of a row to cut the second would be reasoning about a block container. THE ROOM LEFT IS CLAMPED AT ZERO in the specification's own words, because the container's height is a number an author wrote and a container that has already spent more than it has would be given it back. AND MOVING A WHOLE FRAGMENT NEEDS BOTH ITS CONDITIONS, the first being what makes it terminate: a fragment already at the top of a page has nowhere better to go. THE ONE GAP FOURTEEN MUTATIONS FOUND was the rule nothing tested: folding EVERY item's `break-before` into an across-items container survived, because no case had a LATER item asking for a break the first one did not -- which is `forced breaks on other items are applied to the item itself` going unchecked |
| [ ] | D332 | A FALLBACK LOOP IS DETECTED PER VALUE AND NOT IN THE GRAPH, and one backwards range throws away the whole descriptor | css-counter-styles-3 §3.7 says `if a loop in the specified fallbacks is detected, the decimal style must be used instead` and then spends a paragraph saying the opposite of what a reader takes from that: `IT IS NOT NECESSARILY AN ERROR TO SPECIFY FALLBACK LOOPS [...] if an author desires a counter style with significantly different representations for even and odd counter values, they may find it easiest to define one style that can only represent odd values and one that can only represent even values, and specify each as the fallback for the other one. Though the fallback graph is circular, at no point do you encounter a loop while following these fallbacks.` So a checker that refused a circular fallback GRAPH would refuse a technique the specification recommends: the walk marks what it has visited FOR THIS VALUE and gives up only when it arrives somewhere twice. §3.5's `If the lower bound of any range is higher than the upper bound, THE ENTIRE DESCRIPTOR is invalid and must be ignored` is the other trap -- the entire descriptor and not the offending range, so one backwards pair in a list of five throws away the other four and the style falls back to `auto`; a reader who dropped only the bad pair would give the style a range the author never wrote and never sees a diagnostic for. AND `auto` IS A PREDICATE HERE AND NOT A PAIR OF BOUNDS, because two of its three answers have an infinity in them and this engine has no number for one -- asking `is this value in range` needs no such number, answering `what is the range` would need two. §3.6's PAD COUNTS THE SIGN: `if the counter value is negative and the counter style uses a negative sign, further reduce difference by the number of grapheme clusters in the negative descriptor's symbols`, which is the half a reader drops -- the specification's own example has `pad: 3 "0"` giving `-05` for -5, three wide counting the minus, and a pad that ignored the sign would give `-005` and the column would not line up, which is the entire point of the descriptor |
| [ ] | D333 | ONE SPECIFICATION, TWO CHAINS, OPPOSITE CYCLE RULES -- and the difference is WHEN each is resolved | css-counter-styles-3 §3.1.7: `if one or more @counter-style rules form a cycle with their extends values, ALL of the counter styles participating in the cycle must be treated as if they were extending the decimal counter style`. §3.7, two sections later: `note that it is not necessarily an error to specify fallback loops` (D332). Both are chains of style-to-style references and their cycle rules are opposite, which is not an inconsistency: `extends` IS RESOLVED ONCE, when the rules are read, so a cycle means no style in it has an algorithm at all and every member is broken together; `fallback` IS WALKED PER VALUE, so a cycle in the graph only matters if some value goes round it, and the specification recommends a pair that never does. One is a question about the rules and the other about a number. So the cycle is marked for EVERY MEMBER rather than merely detected on the walk that found it -- and a style extending INTO a cycle from outside is fine: it extends a member, the member extends decimal, and the chain stops there, so the style beyond the cycle is never reached. NO VISITED SET IS NEEDED because every style has at most ONE outgoing edge: the walk either stops or runs into a cycle, and a style is in that cycle exactly when the walk returns to it, which at most n steps settles. AND BOTH ALGORITHMS AT ONCE IS NEITHER: `it must not contain a symbols or additive-symbols descriptor, or else the @counter-style rule is invalid` -- the whole rule and not the descriptor, because a style asking for two algorithms has no reading that is obviously what its author meant |
| [ ] | D334 | `APPENDED` READ LITERALLY GIVES THE WRONG ANSWER, and the one-name-per-run shape is what tells the two suppressions apart | css-lists-3 §4.6 says a list item is incremented `exactly as if the list item had list-item 1 APPENDED to their counter-increment value`, and then spends a note undoing the obvious reading: `since the automatic list-item increment does not happen if the list item's counter-increment explicitly mentions the list-item counter, li { counter-increment: list-item 2 } will increment list-item by 2 as specified, NOT BY 3 as would happen if list-item 1 were unconditionally appended`. So mentioning the counter AT ALL suppresses the append, whatever is mentioned -- which is also the only way to turn the automatic increment off, with `list-item 0`. AND MENTIONING A DIFFERENT COUNTER DOES NOT SUPPRESS IT: `counter-increment: itemnumber`, or even `counter-increment: none`, leaves the item counting, since `this protects the automatic list-item counter from inadvertently being overridden by declarations intended to address other counters`. THIS MODULE RUNS ONCE PER NAME (D316), so `has-increment` already means `this element's counter-increment mentions THIS counter` and the two cases are told apart for free -- the one place the one-name-per-run shape pays for itself rather than costing. §4.5 still comes first: a list item generating no box increments nothing, implicitly or otherwise; and a `counter-set` on a list item increments FIRST and is then set, because the automatic increment happens `at the same time that counters are normally incremented`. AND THREE OF EIGHT MUTATIONS SURVIVED UNTIL THE CORPUS GREW THE SHAPE IT WAS MISSING ENTIRELY -- a list item with NO counter in scope. §4.6's increment carries `side-effects such as possibly INSTANTIATING A NEW COUNTER`, so a list with no `counter-reset` anywhere still numbers its items; and with a counter already in scope nothing can tell an increment of zero from no increment at all, which is what the three survivors were each doing differently and invisibly |
| [ ] | D335 | THE SPECIFICATION WRITES EVERY SYMBOL TWICE, so the second program D244 asks for is already in the source -- and the filter between them had been eating seventeen of the checks | css-counter-styles-3 §6 gives all forty-four simple predefined counter styles as complete `@counter-style` rules, and each `symbols` descriptor carries CSS escapes with A COMMENT BESIDE IT listing the characters themselves: `"\\3B1" "\\3B2" "\\3B3"` and `/* α β γ */`. Two independent encodings of one answer, so `kin/scripts/predefined.py` asserts they agree and refuses to emit otherwise -- which satisfies D244 (a generated table's corpus comes through a second program) INSIDE THE SOURCE, the second program being the comment. AND SEVENTEEN OF THOSE CHECKS WERE QUIETLY DOING NOTHING: the generator filters the additive WEIGHTS out of a comment before comparing, since `armenian`'s reads `/* 9000 Ք, 8000 Փ */`, and the filter was `\\d+` -- which in Python matches ٠ and १ as readily as 0 and 1. Every rule whose symbols ARE digits in another script had its entire list filtered away, leaving nothing to compare and a check that silently passed; the fix is `[0-9]+`, and a comment that exists but does not line up is now a HARD ERROR rather than a skip. AGREEING ON THE EXTRACTION IS NOT THE SAME AS BEING RIGHT, so `bb csdefs` reads the specification again in another language with its own parser and then formats the styles that have an INDEPENDENT ORACLE -- decimal against the language's integer formatting, the alpha and latin styles against bijective base-26, the roman ones against an ordinary numeral routine, and `decimal-leading-zero`, the only rule in §6 using `extends` or `pad`, against both at once. AND TWO STYLES HAVE NO SYMBOLS AT ALL: `disclosure-open` and `disclosure-closed` are left to the user agent and are DIRECTION-SENSITIVE (closed points right in LTR and left in RTL), so they cannot live in a static table keyed by nothing but the style. AND §7.1'S FIVE LONGHAND EAST ASIAN STYLES ARE IN THE SAME TABLE, because `complex` in §7's title means `not in §6's list`: they are plain `additive` rules with a `negative` and a `fallback`, and nothing a reader of §3 has not met. §7.1 also opens with a table giving ten worked values for each of them, which is the specification stating the ANSWERS rather than the data -- a third source, and fifty more checks. WHAT IS GENUINELY ALGORITHMIC THERE has no rule to read: the Chinese styles need an internal zero (`一百零一` for 101) that no additive list can express. AND THE TWO PARSERS EARNED THEIR KEEP A SECOND TIME: `korean-hangul-formal`'s negative sign ends in a literal space -- `"\\B9C8\\C774\\B108\\C2A4  "`, two spaces, the first ending the escape and the second part of the symbol, which the specification flags in a comment -- and the generator was stripping quoted strings before unescaping and losing it silently |
| [ ] | D336 | ONE CHARACTER STOPS THE CHINESE STYLES BEING AN ADDITIVE LIST, and the specification states their answers twice in two different shapes | css-counter-styles-3 §7.1.3: `simp-chinese-informal` spells 100 as 一百 and 101 as 一百零一. An `additive` system subtracts weights and appends symbols, so it can spell `one hundred` and `one hundred one` but not `one hundred ZERO one` -- the 零 is not a weight, it is a mark that a place was SKIPPED, and nothing in §3's six systems has a notion of a skipped place. So §7.1.3 gives five numbered steps and `nome.cjknum` is them, with STEPS 3 AND 4 THE ENTIRE DIFFERENCE from a place-value transcription: the informal styles drop the DIGIT of a leading ten and keep its marker, which is why 11 is 十一 and not 一十一; and trailing zeros go while a run of zeros becomes one, which is why 1001 is 一千零一 rather than 一千零零一 and 100 is 一百 rather than 一百零零. THE SPECIFICATION STATES THE ANSWERS TWICE IN TWO SHAPES and the gate reads both out of the vendored source: §7.1's table works ten values a style, chosen to show where the styles DIFFER, and §7.1.3 prints THE FIRST 120 VALUES of `simp-chinese-informal` in full, which is consecutive rather than selected and so catches what a selection cannot. THE RANGE IS A DECISION AND NOT A LIMIT: `because opinions differ on how best to represent numbers 10k or greater [...] all of the counter styles defined in this section are defined to have a range of -9999 to 9999, but implementations may support a larger range` -- so a larger range is permitted and is not guessed at. AND `cjk-ideographic` IS AN ALIAS, `identical to trad-chinese-informal [...] for legacy reasons`, so the table has four columns and not five. FOURTEEN MUTATIONS AND THREE INSTRUCTIVE SURVIVORS. Two said the same thing twice -- the ones place's `no marker` rule was encoded when the tokens were built AND enforced when they were emitted, so either could be broken while the other gave the right answer, and it is said once now. One was THE HARNESS CONFLATING REFUSAL WITH SILENCE: widen the range to 10000 and the module accepts a value whose four digits are all zero, answering SUCCESS with an empty string, which a reader looking only at the string cannot tell from the refusal it should have been. And one is UNREACHABLE WITHIN THIS RANGE AND STAYS: a non-zero digit ends a run of zeros, and removing that changes nothing because a four-digit number cannot hold two SEPARATE runs of zeros each followed by something -- its first digit is never zero, so there is no room -- but §7.1.3 permits a larger range and at five digits 10101 needs it |
| [ ] | D337 | TWO RULES THAT LOOK LIKE ONE RULE DISAGREE ON PURPOSE, and a gate that cannot check an example should say so rather than pass quietly | css-counter-styles-3 §7.2 marks the GROUPS of an Ethiopic numeral rather than its digits -- pairs of decimal digits, indexed from the least significant as zero -- and the two marking rules are nearly the same sentence: `for each group with an ODD index [...] EXCEPT GROUPS WHICH ORIGINALLY HAD A VALUE OF ZERO, append ፻` and `for each group with an EVEN index [...] except the group with index 0, append ፼`. STEP 6 SPARES A ZERO GROUP AND STEP 7 DOES NOT, so a run of zero groups contributes nothing at its odd indices and a ፼ at each of its even ones -- which is why 100000092 is ፼፼፺፪, two separators with nothing between them, and why a reader who made the rules agree would lose one. A GROUP CAN LOSE ITS DIGITS AND KEEP ITS PLACE (`but leave the group, so it still has a separator appended below`), which is why 100 is ፻ and not ፩፻ -- the leading one is implied by the separator after it. AND ONE OF THE SPECIFICATION'S THREE WORKED EXAMPLES DOES NOT FIT: 780100000092 needs six groups and so a counter value past i32, which SPEC §7 does not have. The gate reads all three out of the vendored source, checks the two that fit and REPORTS THAT IT SKIPPED ONE, so the day counters grow wider the third stops being skipped silently rather than staying invisible; the shape it demonstrates is reached by 100000092, which does fit. Finally this is the one style in the specification that REFUSES rather than signs: `defined for all positive non-zero numbers`, so zero and below get no representation at all |
| [ ] | D338 | A USER-AGENT DECISION BELONGS IN KIN, because leaving it to the host is four decisions and not one | css-counter-styles-3 §6.3 gives `disclosure-open` and `disclosure-closed` no symbols at all -- the rules carry `/* for symbols, see normative text below */` and the text declines to fix them: `the marker MUST BE an image or character SUITABLE FOR indicating the open and closed states [...] the disclosure-closed style MIGHT use the characters U+25B8 (▸) and U+25C2 (◂), while the disclosure-open style MIGHT use U+25BE (▾)`. `Must be suitable` and `might use`, so the characters are a user agent's decision and cannot come out of `nome.csdefs`, which is generated from the specification and holds only what the specification fixes. THE DECISION IS TAKEN IN KIN: leaving it to the host layer would mean four of them each choosing, and four chances to choose differently, for a question whose answer is the same everywhere -- SPEC §13.3 asks for A written decision, not for four unwritten ones. The characters chosen are the specification's own examples, which is the least surprising answer available. AND CLOSED IS DIRECTIONAL WHILE OPEN IS NOT: a closed marker points the way reading goes, an open one points down, and down is down in every writing mode this engine has -- an asymmetry already visible in the specification's example, two characters for closed and one for open, and the only reason the function takes a direction at all |
| [ ] | D339 | SMALLER FOR ONE AND LARGER FOR THE OTHER, because an image scales when it is squeezed and a paragraph does not | css-flexbox-1 §4.5 is the initial value of `min-width` and `min-height`, so it is what EVERY flex item does unless an author says otherwise, and its two rules are the same sentence with one word changed: `for REPLACED elements, use the SMALLER of the content size suggestion and the transferred size suggestion (if one exists), capped by the specified size suggestion` and `for NON-REPLACED elements, use the LARGER of` the same two. The asymmetry is about what the content can do when squeezed: an image scales, so the smaller suggestion is still a size it can be shown at; a paragraph cannot be narrower than its longest word, so the larger suggestion is the one that keeps the line whole. AN IMPLEMENTATION THAT USED ONE RULE FOR BOTH WOULD EITHER CRUSH IMAGES OR REFUSE TO WRAP TEXT, and the corpus carries the pair both ways up so the asymmetry cannot be mistaken for a coincidence of which number happened to be bigger. TWO CLAMPS RUN IN OPPOSITE ORDERS: the transferred suggestion is CLAMPED IN THE CROSS AXIS AND CONVERTED AFTER, while the content suggestion is already in the main axis so it is the BOUNDS that get converted -- two sentences, two orders, and doing either the other way gives a different number whenever the ratio is not one. AND A SCROLL CONTAINER IS ZERO, which is not an exception: something that scrolls has already been told what to do when it does not fit, so there is nothing for a minimum to protect. The ratio arrives ALREADY ORIENTED, main to cross, so the module never asks which axis is which -- the same shape `nome.flexline` takes. AND THE TWELFTH MUTATION DELETED A LINE: a floor at zero changed nothing, because every size here is a USED CSS SIZE and so is not negative -- a min-content size, a preferred size, a minimum or a maximum, and a ratio of two lengths -- so the guard never fired and defended a caller that cannot exist. §4.5 asks for no such clamp either; the only zero it names is the scroll container's. The gate still asserts the answer is never negative, which now holds by the contract rather than by a clamp |
| [ ] | D340 | THE SPECIFICATION JOINS LINE COLLECTION TO FRAGMENTATION ITSELF, and `would not fit` is not `would fill` | css-flexbox-1 §9.3 step 5: `collect consecutive items one by one until the first time that the next collected item would not fit into the flex container's inner main size (OR UNTIL A FORCED BREAK IS ENCOUNTERED, SEE §10 FRAGMENTING FLEX LAYOUT). If the very first uncollected item wouldn't fit, collect just it into the line.` Greedy, atomic items, at least one a line, and a forced break ending one -- the same four rules `nome.fragmentainer` was written for (D326), and the parenthesis is the SPECIFICATION making the connection rather than this implementation inventing it. What flex adds is two things: `nowrap` takes everything onto one line however little room there is, and the sizes are outer hypothetical main sizes rather than block heights. AND THE COMPARISON IS `WOULD NOT FIT` RATHER THAN `WOULD FILL`, which the specification spends a note on: `the collect as many line will collect ZERO-SIZED flex items onto the end of the previous line even if the last non-zero item exactly filled up the line`. An item of no size fits in no space, which `used + h > room` says and `>=` would not. AN ITEM'S SIZE CAN BE NEGATIVE -- noted in parentheses, because an outer hypothetical main size includes margins -- and nothing in the fill treats a size as a magnitude, so a negative one leaves more room for the next item, which is what a negative margin is for. `wrap` AND `wrap-reverse` COLLECT THE SAME ITEMS, differing only in the order of the lines in the cross axis, so the function takes a single-line flag and not a `flex-wrap` value. And `nowrap` takes no notice of a forced break, because §10's Class A opportunities are BETWEEN lines and one line has no such gap -- the value propagates outward instead (D331) |
| [ ] | D341 | A FLEX LINE CAN BE TALLER THAN ITS TALLEST ITEM, and an auto cross margin takes an item out of two rules at once | css-flexbox-1 §9.4 step 8 measures the baseline group FROM THE BASELINE OUTWARD: `find the largest of the distances between each item's baseline and its hypothetical outer CROSS-START edge, and the largest of the distances between each item's baseline and its hypothetical outer CROSS-END edge, and SUM THESE TWO VALUES`. So a line holding one item 20 tall with its baseline in the middle and another 20 tall with its baseline at the top is 30 tall and not 20, because the baselines have to meet -- the case a reader does not expect. Everything else is measured whole, and the line is the larger of the two numbers AND ZERO, which is not defensive since negative margins make negative outer cross sizes possible and a line is a region of the page -- spelled as the running maximum's STARTING VALUE, since that is what taking a maximum with zero is, and a clamp as well would be one rule written twice (a mutation survived to say so). AN AUTO CROSS MARGIN TAKES AN ITEM OUT OF THE BASELINE GROUP (step 8's third condition, the one that gets missed) AND OUT OF `align-self` (§9.6 step 2's `if neither of the item's cross-axis margins are auto`) -- because the margin is going to absorb whatever is left over, so the item cannot also be pinned somewhere; that would be asking for two positions at once. STRETCHING HAS THREE CONDITIONS, not one: `align-self: stretch` on an item whose cross size is a LENGTH stretches nothing, because the author said how tall it is -- and where the clamps cross the MINIMUM WINS, a minimum being applied last. `EQUAL AMOUNTS` AND `EXACTLY EQUALS` CANNOT BOTH HOLD IN INTEGERS: three lines sharing ten units get four, three and three, the remainder going to the first lines so the sum is exact and the amounts differ by at most one (SPEC §7). AND `space-around` PUTS HALF A SHARE AT EACH END where `space-between` puts none, which is the difference between the two and what a reader most often gets backwards -- a single line therefore makes `space-between` start-aligned and `space-around` CENTRED, since its one share still has two halves |
| [ ] | D342 | A SURVIVING MUTANT IS DELETED WHEN THE STATEMENT THAT COVERS IT SAYS THE SAME THING, AND KEPT WHEN IT SAYS A DIFFERENT THING THAT CURRENTLY AGREES | flexcross's sixteen mutations left two survivors that look alike and are not. `ca-line-cross`'s zero clamp is unreachable because the running maximum STARTS at zero and the baseline distances are non-negative -- the clamp restated, four lines later in the same function, what the initialiser had already said, so it went and the initialiser took a comment naming it as §9.4's `and zero`. `ca-item-cross`'s `if the flex container has a DEFINITE cross size` is equally unreachable, because `ca-none` is -1 and so makes the slack negative, which the `slack <= 0` test already refuses -- but that is a fact about THE SENTINEL'S SIGN and not about the specification, and a sentinel chosen as a large positive number would turn the coincidence into a bug with nothing in the stretch rule having changed. So it stays, with a comment saying why a mutation survives there. The test is not `is it reachable` but `does the covering statement say the same thing or a different one`; the first is duplication and the second is two facts that happen to agree, and only the first is safe to remove. This also settles the earlier automin deletion (D-numbered there) as the same call, not a different one |
| [ ] | D343 | `safe` IS A REAL KEYWORD IN THE FALLBACK PROSE AND DECIDES WHAT HAPPENS WHEN THE CONTENT OVERFLOWS | css-flexbox-1 §8.4 and §8.2 both say `space-between` falls back to SAFE flex-start and `space-around` to SAFE center, and css-align-3 defines `safe` as `if the size of the alignment subject overflows the alignment container, the alignment subject is instead aligned as if the alignment mode were START`. Plain `center` carries no such word and says the opposite in its own sentence: `IF THE LEFTOVER FREE-SPACE IS NEGATIVE, THE LINES WILL OVERFLOW EQUALLY IN BOTH DIRECTIONS`. So with the content overflowing, `space-around` packs to the start while `center` still straddles -- two values that look like near neighbours behaving oppositely, and the distinction is one word in a fallback clause. `flex-end` likewise keeps placing the LAST line's edge flush with the container's, so the content hangs off the start. `nome.flexcross` had all six returning zero below the line, which is right for four of them; the corpus never asked and THE SWEEP SKIPPED THE OVERFLOW SIDE ENTIRELY (`if total > container { continue }`), which is the gate weakness that let it through -- a sweep that declines a half of its input space is not a sweep, and the fix was falsified by putting the old line back and watching three corpus cases and the sweep go red. An odd overflow cannot be halved and truncation toward zero puts the extra unit at the cross-end (SPEC §7) |
| [ ] | D344 | AN AUTO MARGIN AND `justify-content` DO NOT COMPETE: THE FIRST STEP TO RUN WINS OUTRIGHT | css-flexbox-1 §9.5 is two steps in order. Step 12: `if the remaining free space is POSITIVE and at least one main-axis margin on this line is auto, DISTRIBUTE THE FREE SPACE EQUALLY AMONG THESE MARGINS. OTHERWISE, SET ALL AUTO MARGINS TO ZERO.` Step 13: `align the items along the main-axis per justify-content.` So an auto margin takes ALL of the free space before step 13 is reached, and `justify-content` is then distributing nothing and has no visible effect whatever -- which is the mechanism behind `margin-left: auto` pushing the rest of a toolbar over, and the reason adding `justify-content: center` to that toolbar changes nothing. The two properties are not weighed against each other; they are sequenced, and the sequence is the answer. AND THE `OTHERWISE` COVERS ZERO as well as negative: free space of exactly none is not positive, so the margins collapse rather than each taking nothing -- the same answer by a different route, but it also means a line that OVERFLOWS zeroes its auto margins and hands the negative space to `justify-content`, so the author's value decides where an overflowing line with an auto margin goes. The five values split on `safe` exactly as the six `align-content` ones do (D343), and the shares are cumulative so the last item lands exactly on the main-end edge (SPEC §7) |
| [ ] | D345 | A GRID LINE SEARCH CANNOT FAIL, AND §8.3.1's SWAP IS NOT ITS REMOVE | css-grid-2 §8.3: `if not enough lines with that name exist, ALL IMPLICIT GRID LINES ARE ASSUMED TO HAVE THAT NAME for the purpose of finding this position.` So the sequence of lines called `foo` does not stop at the last one -- it runs past the explicit end into lines that do not exist yet, and backwards past the start into lines numbered zero and below. Nothing returns a `not found` sentinel because there is no such answer, and asking for the fourth `C` in a grid with three gives a line one past the explicit end. THIS RESTS ON A PRECONDITION WORTH STATING: every named line lies WITHIN the explicit grid, names coming from the track list and `grid-template-areas`, both of which DEFINE that grid; if one lay outside, the continuation past the end would double back on itself, and the gate asserts it of every grid it builds -- which is how the sweep caught itself generating grids that cannot exist. A NEGATIVE INTEGER COUNTS FROM THE END EDGE OF THE EXPLICIT GRID and so needs the track count rather than a count of what exists, the implicit grid not being the thing counted from. A SPAN SEARCHES IN A DIRECTION and may only reach the implicit lines on that side, which the specification spends a worked example on: `line 3 is not a candidate, BECAUSE IT'S ON THE ENDWARD SIDE of the explicit grid, while the grid-column-start span forces it to search startward`, and the answer is line 0. AND §8.3.1's TWO LINE RULES ARE DIFFERENT OPERATIONS: `SWAP the two lines` keeps both, so `grid-column: 7 / 3` is lines 3 to 7 and the end is the LARGER of the pair; `REMOVE the end line` applies only to equal lines and makes a span of one, which is the specification's own `grid-column: 8 / 8` giving `Error: line 8 to line 9`. This module shipped its first hour returning `start + 1` for a swapped pair as though it were an equal one, and the corpus case that found it was one of the eight written beyond the specification's own list |
| [ ] | D346 | §12.5 NAMES THREE CONTRIBUTIONS AND USES ALL THREE, AND ITS LAST SENTENCE IS THE LAST SENTENCE | css-grid-2 §12.5 distinguishes the MINIMUM CONTRIBUTION -- `the smallest outer size it can have`, which for an item with `min-width: auto` comes from §6.6 and not from its content -- from the min-content contribution, and states the order in a note: `minimum contribution <= min-content contribution <= max-content contribution`. Then it uses each in a different place: `for AUTO minimums ... the maximum of its items' MINIMUM contributions`, `for MIN-CONTENT minimums ... the MIN-CONTENT contributions`, `for MAX-CONTENT minimums ... the MAX-CONTENT contributions`. An item model with two contributions has to guess what `auto` means and either guess is wrong somewhere; this module guessed max-content, which makes an `auto` track refuse to shrink below its content's widest form under pressure -- the opposite of what the word means. It stayed invisible because with room to spare §12.6 grows the track to its growth limit anyway and the final answer coincides; the corpus case that pins it has no room at all. TWO MORE DEFECTS CAME OUT OF THE SAME READING. `If any track still has an infinite growth limit ... set its growth limit to its base size` is §12.5's LAST sentence, not part of its first half: the spanning steps run in between and are built around growth limits still being infinite, the `infinitely growable` flag existing precisely to tell a limit that was just made finite from one that always was. And A TRACK WITH NO ITEM OF ITS OWN IS NOT SIZED TO ZERO, every clause beginning `consider the items in it with a span of 1` and there being nothing to take a maximum of when there are none. All three were invisible while §12.5 was one step and became load-bearing the moment it became three |
| [ ] | D347 | THE SPANNING ALGORITHM IS TRANSCRIBED, NOT DERIVED, AND THE SPECIFICATION SAYS SO | css-grid-2 §12.5's note: `there is NO SINGLE WAY to satisfy intrinsic sizing constraints when items span across multiple tracks. This algorithm embodies a number of HEURISTICS which have been seen to deliver good results on real-world use-cases ... this algorithm may be updated in the future.` So agreement between two independent transcriptions is the only check available, and the corpus leads with the worked example the specification stops to explain in its aside `why does the infinitely growable flag exist?`, which gives every intermediate value: growth limits of `[10, 90]` rather than `[45, 55]`, `which we considered a better result BECAUSE THE FIRST TRACK REMAINS SIZED EXACTLY TO THE FIRST ITEM`. Three parts of §12.5.1 are load-bearing and each has a corpus case built for it. THE SPAN ORDER IS ASCENDING, so a wider item adds only what is still missing -- and the obvious corpus case gives the same answer either way, so one has to be built on purpose. THE PLANNED INCREASE IS A MAXIMUM AND NOT A SUM, `this prevents the size increases from becoming order-dependent`. AND SPACE HANDED TO A NON-AFFECTED TRACK IS THROWN AWAY: only affected tracks are updated at the end, so that round is a SINK whose whole purpose is that the space stops somewhere other than the affected tracks. A FIXED MAXIMUM IS ALSO NOT A WALL -- when everything has frozen and space is still owed the tracks unfreeze, because an item's minimum contribution cannot be refused, so a track can finish above the length its `minmax()` named and §12.4 then raises the growth limit to match |
| [ ] | D348 | THE TWO SPANNING STEPS PARTITION THE ITEMS, AND A FLEX FACTOR UNDER ONE DECLINES THE REST | css-grid-2 §12.5's first half is `for each track with an intrinsic track sizing function AND NOT A FLEXIBLE SIZING FUNCTION, consider the items in it with a span of 1`, and its last step is `repeat the previous step instead considering (TOGETHER, rather than grouped by span size) ALL ITEMS THAT DO SPAN A TRACK WITH A FLEXIBLE SIZING FUNCTION`. So the three steps partition every item exactly once, and THE LAST ONE HAS NO SPAN FLOOR: an item sitting inside a single `1fr` track is skipped by the first half -- the track is flexible -- and arrives at the last step unaccounted for. This module had the first half sizing flexible tracks, which is invisible for a lone item (the same contribution by a different route) and wrong the moment a second item spans the same track, because the planned increase is a maximum taken over items that have all seen the same starting sizes. Grouping by span would be meaningless here anyway: ascending order exists so a wide item can see what narrow ones established, and one pass gives every item the same view. THE SHARE RULE HAS TWO HALVES and the second is the surprise: `if the sum of the flexible sizing functions ... IS GREATER THAN OR EQUAL TO ONE, distributing space to such tracks ACCORDING TO THE RATIOS ... AND IF THE SUM IS LESS THAN ONE, DISTRIBUTING THAT PROPORTION OF SPACE according to the ratios AND THE REST EQUALLY.` `0.5fr 0.25fr` does not split everything two-to-one; three quarters of the space goes by ratio and the last quarter is halved, because a factor below one is a track asking for LESS THAN A FULL SHARE and the shortfall has to land somewhere -- the same reading as §12.7's `if the sum is less than one, the tracks take that fraction of the free space`. A `0fr` span has no ratio to divide by and falls back to equal shares, which is not defensive: a span whose TAKERS all have a zero factor arises whenever a flexible track with a length minimum sits alongside one with an auto minimum, the former being unaffected in phase 0 while its factor still counts towards the sum that chooses the rule |
| [ ] | D349 | THE GUTTER DIFFERENCE AND THE EDGE LAYER DIVIDE EACH ITEM'S TWO SIDES BETWEEN THEM | css-grid-2 §9.3 applies `the sum of the subgrid's margin, padding, scrollbar gutter, and border at each edge ... as an extra layer of (potentially negative) margin TO THE ITEMS AT THOSE EDGES`, and then `HALF THE SIZE OF THE DIFFERENCE between the subgrid's gutters and its parent grid's gutters ... TO THE ITEMS NOT AT THOSE EDGES`. Read together they are complementary rather than cumulative: the subgrid's own edges take the first layer and every OTHER side of every item faces a gutter and takes the second, so each item's two sides are covered exactly once and an item in the middle of the subgrid takes the whole difference while one at an edge takes half. It is HALF because the note says what it is for -- `the subgrid's gutters will VISUALLY CENTER-ALIGN with the parent grid's gutters` -- one half pushing the item before the gutter and one half the item after it. AND THE TWO HALVES ARE NOT THE SAME HALF: an odd difference cannot be halved, so the leading side takes the larger piece and the trailing the smaller, and the pair still adds up to the difference across every gutter (SPEC §7); giving both sides the truncated half leaves every gutter a unit short of centred. AN ITEM'S TRAILING SIDE IS AT ITS LAST TRACK AND NOT ITS FIRST, which every single-track case hides -- the mutation needed an item that starts in the middle and reaches the subgrid's last track. And the span is clamped to the subgrid's explicit grid but has NO FLOOR OF ONE: the grammar is `span <integer [1,∞]>` and placement has already refused zero, so an unreachable floor was deleted and the gate asserts the precondition instead |
| [ ] | D350 | NOTHING COMPILED THE GATES' OWN HARNESSES, SO A SIGNATURE CHANGE BROKE ONE SILENTLY | `bb check` runs the four arms against each other but only through the PROBES, which are written in kin and re-emitted with everything else; `bb drift` compares what is committed against what the sources say. Neither reads `kin/scripts/*.go`. So widening `nome.gridtrack`'s item row from three cells to five left `kin/scripts/subgrid.go` calling `GtSize` with the old arity, and the only thing that would have noticed was running `bb subgrid` -- which a targeted test run, by design, does not do. The breakage was committed and found an iteration later while reading the module for other reasons. `bb harnesses` is the cheap guard: build all seventy-five, run none of them; it takes seconds and it names the file and the line. IT ALSO SAYS SOMETHING ABOUT WHICH GATES A CHANGE REACHES -- the rule `run the gates a change can reach` is only as good as one's idea of reach, and a module's public signature reaches every harness that imports it, which is not visible from the module. A gate that computes the answer beats a rule that asks for it |
| [ ] | D351 | A GUTTER IS A TRACK, AND SAYING SO IS THE WHOLE IMPLEMENTATION | css-grid-2 §11.1: `for the purpose of track sizing, each gutter is treated as AN EXTRA, EMPTY, FIXED-SIZE TRACK of the specified size, which is spanned by any grid items that span across its corresponding grid line`, and §12.2 repeats it as an instruction -- `tracks with their min and max sizing functions BOTH set to the gutter's used size ... their widths need to be INCORPORATED INTO the track sizing algorithm's calculations accordingly`. So gaps are a TRANSFORMATION of the input and not a change to the algorithm: n tracks become 2n-1 with a fixed track between each pair, every item's span widens from `s` to `2s-1` to cross the gutters inside it, and the answer is read off the even positions. `nome.gridtrack` needed not a line. THREE RULES THEN COME OUT FOR NOTHING, each of which would have been separate code in an implementation carrying the gap alongside the track list: §12.5's `subtract the affected size of EVERY SPANNED TRACK -- not just the affected tracks` already counts the gutters an item crosses, so A SPANNING ITEM'S CONTRIBUTION IS PARTLY ABSORBED BY THE GUTTERS UNDER IT (an item wanting fifty across two tracks with ten between them leaves twenty each, not twenty-five); §12.6's free space already has them out of it; and §12.7 already subtracts them before dividing among the flexible tracks. A gutter can take space from nothing, both its sizing functions being fixed, so it is not intrinsic in §12.5, not growable in §12.6, not flexible in §12.7 and not `auto` in §12.8. THE GATE'S SPINE IS THAT A GAP OF ZERO IS A NO-OP -- expanding with no gap gives exactly what not expanding gives, track for track and limit for limit -- and its companion is narrower than it looks: only WHERE NOTHING SPANS does a gap of g in a container of a match no gap in a container of a-(n-1)g. AND WIDENING A GAP CAN MAKE A TRACK ONE UNIT BIGGER, not from more room but because §12.7's truncating division rounds differently on a narrower leftover and the unit that used to vanish reaches §12.8's stretch; the gate asserts that bound rather than monotonicity, which is false |
| [ ] | D352 | AN INDEX A CALLER CANNOT SEE IS ONE THE GATE CANNOT CHECK | Two of `nome.gridgap`'s twelve mutations were caught by an index running past the arena rather than by an assertion -- a CRASH, which the taxonomy does not count, because a gate that dies cannot name what was wrong. The harness now bounds-checks the expanded track count, the widened spans and every readback position before reading any of them, so a wrong expansion is REPORTED. But one of the two could not be reached that way: `gu-gutter` computed its own index inline, so the harness had no way to ask where it was about to read, and a mutation moving that index still took the process down. The fix was to give it a NAMED INDEX FUNCTION the way `gu-at` already had one, and have `gu-gutter` be nothing but a read at it. That is a general shape worth keeping: where a module indexes an arena, the index belongs in a function the gate can call, because a bounds check can only guard an index it can compute |
| [ ] | D353 | AN EXPLICIT LINE NAME INHERITS AND AN AREA'S NAMES ARE RECOMPUTED | css-grid-2 §9.4 carries two kinds of name into a subgrid and they do not travel the same way. `The subgridded lines automatically receive the EXPLICITLY-ASSIGNED line names specified on the corresponding lines of the parent grid` -- a name on a line, and the line is still there. But `when a subgrid overlaps a named grid area in its parent ... IMPLICITLY-ASSIGNED line names are assigned to represent the parent's named grid area WITHIN THE SUBGRID ... if a named grid area only PARTIALLY overlaps the subgrid, its implicitly-assigned line names will be assigned to the FIRST AND/OR LAST LINE OF THE SUBGRID such that a named grid area exists representing that partially overlapped area`, and the specification states the consequence itself: `the line name assignments of the subgrid MIGHT NOT ALWAYS CORRESPOND EXACTLY to the line name assignments of the parent grid`. Only areas from `grid-template-areas` are recomputed -- an implicitly-NAMED area, one that exists because an author wrote `foo-start` and `foo-end` lines (§7.3.3), is made of explicit line names and inherits straight through. TOUCHING AN AREA IS NOT OVERLAPPING IT: the clipped range must hold at least one track, because the names have to `represent a named grid area` and an area of no tracks is not one -- the specification's three-level example turns on it, `.middle` beginning exactly where the `gutter` area ends and getting neither of its names. THE CLIPPING COMPOSES, intersection being associative, so nesting needs no rule -- which is also why a missing outer clip can hide, a nested subgrid lying inside its parent so that the inner clip subsumes the outer one; it is caught by the contract that the areas handed on name lines THIS subgrid has |
| [ ] | D354 | A LINE MAY CARRY THE SAME NAME TWICE, AND §8.3 COUNTS LINES RATHER THAN MENTIONS | `[a a] 1fr` is legal CSS, and §9.4 makes the situation routine rather than exotic: a subgrid receives its parent's line names and they are `IN ADDITION TO any line names specified locally on the subgrid`, so a name declared in both lands twice on one line. `nome.subline` merges three sources onto a line and has no business deduplicating them -- which is what exposed `nome.gridline` counting name ENTRIES where §8.3 says `if a name is given as a <custom-ident>, ONLY LINES WITH THAT NAME ARE COUNTED`. With a doubled line, `x 2` resolved to the same line as `x 1` instead of moving on to the next line carrying the name, and a span stood still on it. Fixed in all four places that walk the table -- forwards, backwards, and both directions of a span search -- by treating a match whose line equals the previous match's as the same line, which the ascending order makes a one-comparison change. THE DEFECT WAS INVISIBLE UNTIL A PRODUCER EXISTED that could make such a table: every corpus until now wrote its named lines by hand and never thought to write one twice |
| [ ] | D355 | A PAGE FLOAT SEARCHES FORWARD ONLY, AND A NEGATIVE `float-defer` FALLS BACK TO THE ANCHOR RATHER THAN CLAMPING | css-page-floats-3 §8: `if this is not the case, and the float reference is not the last fragmentation container ... then make THE FOLLOWING fragmentation container ... the float reference. Repeat this step until the float reference can be expanded enough to host the page float or it is the last`. So a float that does not fit moves ON and never back, whatever room is going spare behind it, and one that fits nowhere is OVERSET rather than forced somewhere. `THE PLACEMENT OF A SINGLE PAGE FLOAT IS A PROCESS THAT HAS TO BE TERMINATED ENTIRELY BEFORE the placement of a subsequent page float can be initiated`, which is what makes this a fold over the floats in order rather than a constraint system. AND ALL THE PAGE FLOATS GO FIRST: `all page floats with float-reference set to page are placed, in document order, BEFORE those with float-reference set to region and column`. That rule is observable rather than decorative -- against the same document placed purely in document order, a PAGE float can only land EARLIER and every other float only LATER, which the gate checks in both directions. §5.1's `float-defer` is clamped in one direction and not the other: a positive integer past the end becomes `the order number of the last`, but `IF THE VALUE ... WOULD CAUSE THE INITIAL FLOAT REFERENCE TO BE AN INEXISTENT FRAGMENTATION CONTAINER, THE PROPERTY IS INTERPRETED AS IF IT WERE ZERO`, and zero is `none`, which is THE ANCHOR'S container. So `-9` in a three-container flow lands at the anchor and not at the first container, and the two coincide only when the anchor is first. AND THE `float-offset` IS CHARGED ONCE PER FLOAT, §8.2 naming both distances -- to the reference's padding edge and to the previous float's margin edge -- in one sentence with one value |
| [ ] | D356 | A GATE CAN RECOVER A PANIC AND NAME IT, WHICH IS WHAT TURNS A CRASH INTO A CATCH | The taxonomy says a mutation caught by a crash is not caught, because a gate that dies cannot say what was wrong, and the usual fix is to bounds-check before indexing (D352). That fix has a limit: `pf-run` decides for itself which container to write into, so no check in the harness can come first -- the index happens inside the module, several calls down. Removing the guard that stops an unplaceable float being written into container -1 is a legitimate mutation whose consequence is a memory error rather than a wrong answer, and the alternatives were both bad: bounds-check inside the module, which is defensive code the specification does not ask for and D342 would flag, or accept the crash as a catch, which the taxonomy refuses. THE THIRD OPTION IS TO CATCH THE PANIC IN THE HARNESS and report it as a named failure -- `placing the floats went outside the containers` -- which costs one `recover` and makes the gate say what happened. Bounds-checking first is still better where it is possible, because it names the index rather than the wreckage; recovering is what to do when the indexing is not reachable from outside |
| [ ] | D357 | A PSEUDO STACKING CONTEXT IS HALF A STACKING CONTEXT, AND THE MISSING HALF IS THE HALF THAT SORTS | CSS 2.1 Appendix E says the same sentence three times -- of floats, of `z-index: auto` positioned boxes, and of inline-blocks: `treat the element as if it created a new stacking context, BUT ANY POSITIONED DESCENDANTS AND DESCENDANTS WHICH ACTUALLY CREATE A NEW STACKING CONTEXT SHOULD BE CONSIDERED PART OF THE PARENT STACKING CONTEXT, NOT THIS NEW ONE.` So a float paints its own in-flow content as a unit and nothing slides between its background and its text, while a positioned box inside it ESCAPES to the float's own stacking context and is painted at step 8 or 9, over everything the float drew. The sharpest case is a `z-index: -1` box written inside a `position: relative` parent: it paints BENEATH THAT PARENT, because `z-index: auto` cannot contain it, and giving the parent `z-index: 0` instead changes the answer entirely. That one keyword is step 8's two halves -- `z-index: 0` makes a real stacking context and `auto` does not, which is also why the first has a step 10 of its own and the second's outline waits for its enclosing context's. AND MEMBERSHIP IS TWO DIFFERENT QUESTIONS THAT LOOK LIKE ONE: step 4 asks which unit PAINTS a box and stops at the first pseudo boundary, while step 10 asks which STACKING CONTEXT a box belongs to and walks up through every pseudo boundary, because `outlines from this stacking context` cannot mean a thing that is not one |
| [ ] | D358 | A BLOCK HAS NO CONTENT PHASE OF ITS OWN, AND AN INLINE BOX'S BACKGROUND IS PAINTED IN THE LINE | Appendix E's step 6 paints `each box that is A CHILD of that element, IN THAT LINE BOX, in tree order` -- the line boxes, not the block. So a block with only block children paints nothing at step 6 at all; what paints is a run of text, a replaced element, or an inline box's own background and border, which step 6 lists explicitly and step 4 therefore does not. That is the difference between an inline box and a block one, and it decides where a float goes: step 5 puts the float after step 4's block backgrounds and before step 6, so a float slides OVER a block's background and UNDER an inline box's. Collapsing a block's line boxes into a single `content` phase -- which this module did at first -- loses the inline-block entirely, because an inline-block is painted INSIDE the line and there was no inside to paint it in. The three shapes are ONE FUNCTION WITH A MODE rather than three functions, kin having no mutual recursion and step 6 needing to paint a unit that itself contains a step 6 |
| [ ] | D359 | THREE RULES ABOUT BITS AND THEY ARE NOT THE SAME RULE, AND A HUFFMAN TABLE IS ITS CODE LENGTHS | RFC 1951 §3.1.1 states three packing rules and a reader who merges them writes a decoder that works on some streams and not others. `Data elements are packed into bytes in order of increasing bit number within the byte, i.e. STARTING WITH THE LEAST-SIGNIFICANT BIT of the byte`; `data elements OTHER THAN HUFFMAN CODES are packed starting with the LEAST-SIGNIFICANT BIT of the data element`; `HUFFMAN CODES ARE PACKED STARTING WITH THE MOST-SIGNIFICANT BIT of the code`. So the bits leave the bytes in one order and enter the values in two, and a Huffman code accumulates by doubling where a header field accumulates by weighting. §3.2.2 then gives two rules -- `all codes of a given bit length have lexicographically consecutive values, IN THE SAME ORDER AS THE SYMBOLS they represent` and `SHORTER CODES lexicographically PRECEDE LONGER codes` -- and concludes `we can define the Huffman code for an alphabet JUST BY GIVING THE BIT LENGTHS`. That is why decoding needs no tree: three running numbers suffice, and `first` advancing as `(first + count) << 1` is the specification's own step-2 recurrence read forwards. NOTHING IS COUNTED AT LENGTH ZERO -- `a code length of 0 ... SHOULD NOT PARTICIPATE in the Huffman code construction algorithm` -- and the decoder starts at length one and would never read that count, so a table counting its absent symbols decodes every stream correctly and is still wrong; the gate asserts the count is zero, which is the only way the mistake becomes visible. AND THE ALPHABETS ARE LONGER THAN THE SYMBOLS THAT OCCUR: the fixed literal alphabet runs to 287 because `literal/length values 286-287 WILL NEVER ACTUALLY OCCUR ... BUT PARTICIPATE IN THE CODE CONSTRUCTION`, and leaving them out changes every code from 280 up |
| [ ] | D360 | AN OVERLAPPING COPY NEEDS NO CARE, AND CORRUPT INPUT IS INPUT | DEFLATE spells a run as a match whose distance is less than its length -- distance one and length ten repeats one byte ten times -- and it looks as though the copy needs guarding. It does not. Copying ONE BYTE AT A TIME, the read index advances in lockstep with the write index, so reading `out[len - back]` afresh each iteration and reading `out[base + k]` from a base taken once ARE THE SAME INDEX; a mutation swapping one for the other survives and should. What would be wrong is a BLOCK copy of the source range, which reads the bytes that were there before the copy began, and the per-byte loop cannot express that mistake. SEPARATELY, THE BOUNDS CHECKS IN THE DECODER ARE NOT DEFENSIVE PADDING: RFC 1951 says a decompressor must accept any CONFORMING stream and says nothing about what a non-conforming one may do to it, and these streams arrive from outside. An over-subscribed table runs the symbol offset PAST the symbols; a table whose codes do not grow monotonically runs it BELOW them; both are real and both now report `bad code` rather than reading past an arena. That is the line D342 draws from the other side -- a guard against a state the specification forbids is a claim to check, while a guard against data the specification does not control is the specification's own requirement |
| [ ] | D361 | A CAST IS THE ONE ARITHMETIC THING THE FOUR TARGETS SPELL FOUR WAYS | Everything in `kin.lang`'s arithmetic is generic over the tags -- `(* a b)` is `a * b` on all four and the TYPES decide what it means -- which is why nome got as far as it did with no arithmetic forms of its own. Widening has no such spelling: `as i64`, `int64(x)`, `(long) x`. So it needs a template per target, and a template per target is exactly what a vocabulary is for; `nome.lang` gained `i64` and `i32` built on `kin.lang/call`, the mechanism that was already there for precisely this. WHY A 32-BIT ENGINE NEEDS 64 BITS AT ALL is worth recording, because SPEC §7 carries layout in integers on purpose and `I32` had been enough for every module before this one. It stops being enough where an INTERMEDIATE is the square of a coordinate: a rasteriser's edge intersection `x0 + (y - y0) * (x1 - x0) / (y1 - y0)` needs twice the bits of its operands however small the answer is, and bounding the coordinates instead would bound the page. NARROWING TRUNCATES AND IS NOT CHECKED -- Rust's `as`, Go's conversion, Java's and C#'s casts all keep the low bits, and C#'s default UNCHECKED context is what makes its cast agree with the other three rather than throwing. A caller that needs to know whether a value fits must ask before narrowing |
| [ ] | D362 | TRUNCATION IS NOT SYMMETRIC, AND A CLAMPED COORDINATE CAN STILL BE NEGATIVE | Two faults in the same rasteriser, both from integer division and both invisible to the identity gate because ALL FOUR TARGETS WOULD HAVE BEEN WRONG TOGETHER. First: `x0 + (sy-y0)*(x1-x0)/(y1-y0)` and the same expression with the endpoints swapped can differ by a subpixel, so an edge and its reverse crossed the sample line in two different places -- nothing about a path's WINDING should move its geometry, so the edge is normalised to its lower end before the division. Second: the window may begin at a NEGATIVE pixel -- a glyph hanging left of its origin, a shape straddling the page edge -- and a coordinate clamped to that window is still negative, so `from / 256` truncated TOWARDS ZERO where the pixel it belongs to is the one below; measuring from the window's own left edge puts everything at or above zero and the division means what it looks like. Both were found by a sweep rather than a corpus, which is the argument for sweeping at all: neither shape is one anybody writes down. AND THE HALF-OPEN CROSSING TEST NEEDS TWO RINGS TO SHOW ITSELF -- closing it changes only the DOWNWARD branch, so a single rectangle gains one unpaired crossing at its right-hand edge and a span beginning after the last crossing is no span at all; it takes a second ring further right for the spurious crossing to land where it opens a span |
| [ ] | D363 | THE DISPLAY LIST IS A FLAT TAPE THAT CAN BE WALKED WITHOUT BEING UNDERSTOOD | SPEC §2.3 makes the display list the backend contract -- `an ordered sequence of drawing commands with everything resolved ... THAT, NOT THE FRAGMENT TREE, is what a format writer consumes` -- and the roadmap says to write it BEFORE the PDF writer so the writer answers to it rather than defining it. There is no specification, so it is a written decision per SPEC §13.3 and three choices carry it. IT IS FLAT AND NOT A TREE: the ordering question was answered by `nome.paint`, and every backend §2.3 names streams, so a clip is a PAIR OF COMMANDS rather than a container. EVERY COMMAND CARRIES ITS OWN LENGTH immediately after the opcode, which is what lets §2.3's display-list-to-display-list passes walk a tape holding commands they have never heard of and copy them through untouched -- the gate puts a command from the future on a tape and checks that everything after it is still reached intact. AND THE COLOUR SPACE TRAVELS WITH THE COLOUR rather than being set by an earlier command, because a tape whose meaning depended on what came before it could not be CUT IN HALF, and cutting one in half is exactly what such a pass does. A glyph is three cells and not two, a run being not a line: a writer that assumed a shared baseline could carry neither vertical writing nor baseline shift. And `dl-edges` is where this module and `nome.raster` meet -- a ring closed by joining its last point to its first, the closing edge NOT stored, because a ring that had to carry it could be given one that did not close |
| [ ] | D364 | A MUTUALLY-MASKING PAIR OF GUARDS, WHERE REMOVING EITHER CHANGES NOTHING AND REMOVING BOTH HANGS | `dl-walkable` carries two tests that look redundant and are not: `a length is a count and counts are not negative`, and `a command must advance the cursor`. A length of -2 puts the next command exactly where this one began, so the negative test refuses it and the progress test never fires; a length of -1 misaligns the walk onto something that is not an opcode and is refused a step later, so the negative test never fires either. Each mutation therefore SURVIVES alone. Removing BOTH makes the walk non-terminating, which the gate demonstrates rather than asserts -- a hang is reported as a hang and never as a catch (D325's rule). Neither may be deleted, and the reason is not that the survivors are equivalent: they say DIFFERENT THINGS, one about what the field means and one about termination, and termination should not rest on a test of a field's meaning because the next reader to relax that test inherits a hang rather than a wrong answer. Same shape as D319's pair in `nome.gridplace`, and the same resolution: document rather than delete |
| [ ] | D365 | THE CROSS-REFERENCE TABLE IS THE ONLY PART OF A PDF WITH A FIXED FORMAT, AND IT DECIDES THE WRITER'S SHAPE | ISO 32000-1 §7.5.4 says it in a note and then spends a page on it: `each entry shall be EXACTLY 20 BYTES long, including the end-of-line marker ... nnnnnnnnnn ggggg n eol ... the byte offset ... shall be a 10-digit number, PADDED WITH LEADING ZEROS if necessary ... the generation number shall be a 5-digit number, also padded`. So a writer must know where every object began TO THE BYTE, and one that buffered its objects and counted afterwards would be counting something it had already changed -- which is why the output here is one growing run of bytes and not a tree of pieces, and why the offset is taken before a byte of the object is written. OBJECT ZERO IS ALWAYS FREE with a generation of 65,535, and a table that began at object one would be twenty bytes short with every later offset read from the wrong place; `/Size` counts ENTRIES and therefore counts object zero, so a writer reporting the objects it wrote is one short. §7.3.5's THREE RULES FOR A NAME are not the same kind of rule -- (a) and (c) are requirements and (b) is a choice the specification acknowledges, `there is not a unique encoding of names into the PDF file` -- and an octal escape is ALWAYS three digits because `three octal digits shall be used ... IF THE NEXT CHARACTER OF THE STRING IS ALSO A DIGIT`, which writing three every time obeys without looking ahead. AND THE NEWLINE AFTER `stream` IS NOT ANY NEWLINE: `not by a CARRIAGE RETURN alone`, because otherwise a lone return could not be told from one that was the stream's own first byte |
| [ ] | D366 | A ROUND TRIP THROUGH A LENIENT READER PROVES LESS THAN IT LOOKS | Writing a delimiter raw inside a PDF name -- `/a(b` -- survived every round-trip check in the gate, because the reader the gate used only un-escaped `#` and handed back the bytes it was given. A REAL LEXER STOPS AT THE FIRST CHARACTER THAT IS NOT REGULAR (§7.2's white space and delimiters), so `/a(b` is the name `a` with `(b` left for the next token, and the two readings agree on nothing. The round trip was not wrong; it was answering a different question from the one that mattered. The fix is to check the WRITTEN FORM for well-formedness beside the value it decodes to -- every byte after the solidus either regular or part of a `#xx` -- which is the check a lexer makes and a permissive reader does not. This generalises past PDF: wherever a gate reads back what it wrote with a reader it also wrote, the reader's leniency is a hole in the gate, and the repair is to assert the SHAPE of the output rather than only what it parses to |
| [ ] | D367 | A COMPRESSOR CANNOT BE CHECKED AGAINST A CORPUS, AND `/FlateDecode` IS NOT THE FORMAT IT LOOKS LIKE | RFC 1951 §4 disclaims the whole of the compressor's strategy: `the material in this section is not part of the definition of the specification per se, and A COMPRESSOR NEED NOT FOLLOW IT in order to be compliant`. So a file of expected bytes for `nome.deflate` would be a file of NOME'S bytes, and a gate comparing nome to nome proves nothing (D244). What replaces the corpus is other people's programs: Go's `compress/flate` reader, Go's `compress/zlib` reader (which per RFC 1950 §2.3 `must check CMF, FLG, and ADLER32`), Go's `hash/adler32` on the checksum alone so a trailer that is self-consistently wrong in both directions has nowhere to hide, `nome.inflate`, and pypdf on a real `/FlateDecode` content stream -- plus two claims that ARE in the specification, §1.1's `worst case expansion is 5 bytes per 32K-byte block` and the fact that it compresses at all. THE STRATEGY IS THEREFORE A WRITTEN DECISION (SPEC §13.3): fixed Huffman codes because §3.2.6 gives the tables outright and a tree that is never built is never built wrongly; a chained hash table on three-byte sequences searched most-recent-first `to favor small distances`, truncated at depth 32 because §4 says `very long hash chains are arbitrarily truncated`; and EVERY BLOCK PRICED IN BITS BEFORE IT IS WRITTEN, because a fixed-Huffman block can be LARGER than its input -- incompressible bytes have no matches and pay nine bits for every value above 143 -- and the stored fallback is what keeps §1.1's promise. THE DEPTH AND THE BLOCK SIZE ARE FIXED IN THE SOURCE rather than passed in, because SPEC §7 wants one output for one input on four languages and a knob is a way for two callers to disagree. AND PDF'S `/FlateDecode` IS THE ZLIB FORMAT, NOT RAW DEFLATE: ISO 32000-1 §7.4.4 calls it `the public-domain zlib/deflate compression method` and says it is `fully defined in Internet RFCs 1950 ... and 1951`, both. A raw stream handed to a reader is rejected for an unknown compression method, because the reader is looking at CMF's low nibble and finding the first byte of a deflate block there; pypdf's way of saying this is to decompress the stream to ZERO BYTES AND REPORT NO ERROR. FCHECK is not a choice -- §2.2 requires `CMF*256 + FLG` to be a multiple of 31 -- so it is derived rather than written down, and the derivation lands on 156, which is why every zlib stream in the world starts `78 9C`. This also amends SPEC §5.2: DEFLATE leaves the `Compression` port for kin, because compression is not decompression -- every zlib decompresses alike and no two compress alike, and a PDF whose content streams differ by target is what §7 forbids |
| [ ] | D368 | THE PRICE IS THE ONE NUMBER NOTHING ELSE CHECKS, SO THE PRICE IS MADE CHECKABLE | A block priced wrongly still decompresses. The price only decides WHICH OF TWO CORRECT ENCODINGS gets written, so every reader in the world accepts the result, every round trip holds, and the corpus would have to contain a sample where the fixed-versus-stored decision is close before the error showed at all. A mutation that dropped the five distance bits from the cost of every match survived the first pass for exactly that reason: it under-priced fixed blocks by hundreds of bits and not one sample in the corpus was near enough to the boundary to flip. Hunting for a boundary sample is the wrong repair -- it is fitting the corpus to the bug. THE RIGHT REPAIR IS TO MAKE THE PREDICTION OBSERVABLE: `dz-price` says what a fixed block would cost IN BITS and `dz-force-fixed` writes exactly that block, and the gate asserts `ceil(bits/8) == len(bytes)`, which pins the price to within the seven bits of padding between them. GENERALLY: where a program computes a number that only influences a choice between correct outputs, no output check can see that number, and the fix is to expose the number beside the thing it predicts rather than to search for an input where the choice is close. Same family as D366 -- assert the SHAPE of what was produced, not only that something accepts it |
| [ ] | D369 | VERIFYING EVERY CANDIDATE MAKES THE HASH TABLE A HINT AND NOT A FACT, WHICH SWALLOWS TWO MUTATIONS | Two of thirty-one survive `nome.deflate`'s pass and both survive for the same underlying reason: §4's match finder COMPARES THE ACTUAL BYTES before it uses a candidate, so nothing the hash table says can make the output wrong -- only slower, or differently-chosen. (a) LOWERING THE MINIMUM MATCH FROM THREE TO TWO changes nothing, and that is a property of the hash rather than dead code. A candidate comes only from the chain for the three bytes at the current position, and the hash is `(a*1024 + b*32 + c) & 32767`; a two-byte match needs `a` and `b` equal and `c` different, and with `a` and `b` equal the two hashes differ by `c1 - c2`, which is never zero modulo 32768 for bytes -- so the candidate is never on the chain to begin with. The bound is load-bearing for a DIFFERENT hash and is kept. (b) NOT CLEARING THE CHAIN TABLE BETWEEN STREAMS survives even when the gate reuses one arena across every sample and re-compresses each sample after decoys, and even in the four-arm probe. The reason is the guard `at - cand <= 0`: a long stream leaves the LATEST position for each hash behind, and every such entry is at or after the next stream's early positions and rejects itself; a short stream leaves small positions behind, but a later stream only queries hashes it has not yet inserted, which are hashes the short stream almost never populated. So stale state here is a DETERMINISM hazard rather than a correctness one, and one the corpus cannot provoke. The clearing stays, the gate gained a determinism check it could not have been given by this mutant (compress each sample, compress a decoy, compress it again, demand the same bytes), and the survivor is recorded rather than engineered away |
| [ ] | D370 | A NEGATIVE TEST MUST BREAK ONE THING, OR IT PROVES ONLY THAT SOMETHING IS CHECKED | RFC 1950 §2.3 requires three checks -- `a compliant decompressor must check CMF, FLG, and ADLER32` -- and `iz-zlib` makes four (CM, CINFO, the FCHECK sum, FDICT) plus the checksum and two truncation cases. The first attempt provoked `CM is not 8` by setting CMF to 0x79 and leaving FLG alone, which ALSO breaks `CMF*256 + FLG` as a multiple of 31: deleting the CM check entirely still failed the test, because the FCHECK check caught it instead. The repair is arithmetic rather than more cases -- 121*256 + 24 is 31 * 1000, so a CM of 9 with FLG set to 24 is well-formed in every way except the one under test. Same for FDICT, where setting bit 5 changes the sum and FCHECK must be recomputed to put it back. AND `NOT OK` IS NOT A VERDICT: two mutations survived because the truncation tests accepted any non-zero code, and a reader that fell off the end of the arena returns the harness's own `read outside an arena` -- which is not-ok, and is a crash. Checking the code EXACTLY (`IzTruncated`, not `!= IzOk`) is what turns a panic back into a failure, which is D325's rule applied to the assertion rather than to the exit status. Thirteen mutations, none surviving, after both repairs |
| [ ] | D371 | THE DIRECTORY IS IN TAG ORDER AND THE TABLES ARE NOT, AND ONLY A BYTE COMPARISON NOTICES | WOFF states the rule in two places and neither one alone is enough. `WOFF-producing tools MUST produce a table directory with entries in ASCENDING TAG VALUE ORDER ... user agents MUST likewise assure that the sfnt table directory is recreated in ascending tag order` -- and then, separately, `the ORDERING OF THE FONT TABLES THEMSELVES IS INDEPENDENT of the order of directory entries ... font tables in WOFF files MUST be stored in the same order as the well-formed input font. The table order is IMPLIED BY OFFSET VALUES in the table directory.` So the sfnt directory is sorted by tag and the sfnt BODY is sorted by the WOFF's offsets, and in a real font those are never the same order, because sfnt tools lay tables out in a recommended order (head, hhea, maxp, OS/2, hmtx, ... glyf, loca) that has nothing to do with the alphabet. `nome.woff` was first written to lay the body out in directory order and the result LOADS PERFECTLY: every table is present, every offset in the directory points at it, every checksum matches. It is simply not the input font. Nothing but the specification's own test finds this -- `the result of creating a WOFF file and then decoding this to regenerate an sfnt font MUST result in a final font that is BITWISE-IDENTICAL to the well-formed input font` -- and the byte it first differs at is inside an offset field in the directory, which is a diagnosis nobody would reach from `the font renders`. The general rule: WHERE A SPECIFICATION OFFERS AN EXACT EQUALITY, TAKE IT, even when a weaker check would pass everything you have; an exact answer is the only kind that catches a decision you did not know you were making |
| [ ] | D372 | A GAP AND AN OVERLAP ARE ONE QUESTION, AND THE GUARDS THAT ANSWER IT MASK EACH OTHER | WOFF forbids two things in two places -- `the file MUST also be rejected as invalid if the offsets and lengths of any data blocks or font tables indicate OVERLAPPING BYTE RANGES of the file, or ranges that would extend beyond the end of the file`, and `there MUST NOT be any EXTRANEOUS DATA between the data blocks or font data tables ... or beyond the last such block or table` -- and they are the same question asked twice: does every byte after the directory belong to exactly one range? So `wo-account` answers it once: walk the ranges in order of their starts, and each must begin exactly where the previous one ended, at the 4-byte boundary the padding rules put it on. THE CONSEQUENCE IS A PAIR OF GUARDS THAT MASK EACH OTHER, D364's shape again: `a range may not end past the file` and `the file may not end past the last range` are different sentences, and removing either alone still gives `wo-overlap` because the other one fires. Removing BOTH reads outside an arena -- which the harness reports as a crash and never as a catch (D325). Both stay, and the reason is written here rather than discovered again. FOUR MORE SURVIVORS ARE GENUINELY EQUIVALENT and are kept as documentation: `totalSfntSize` being a multiple of four is implied by its being equal to `12 + 16n + the padded lengths`; a table starting inside the directory is caught by the accounting with the same code; a UInt32 with its top bit set wraps to a negative number in all four arms (rustc runs with -O, so it wraps rather than panicking) and every caller already tests for negative; and the bounds test inside `wo-u8` cannot fire, because nothing is read before the header and directory are known to fit. THE REPAIRS THAT DID WORK were all the same repair: check the error code EXACTLY. Five mutations survived only because a truncation test accepted `not ok`, and `not ok` is satisfied by a different check firing, or by a panic |
| [ ] | D373 | A SYNTHETIC FIXTURE IS NOT A WEAKER TEST THAN A REAL ONE WHEN THE REAL ONES ALL AGREE | `test/fonts` holds five real fonts with 2,817 composite components between them and EVERY ONE IS A PLAIN OFFSET: nothing scaled, nothing sheared, nothing positioned by matching a point to a point, nothing nested. So four branches of `nome.outline` had no corpus at all, and the first mutation pass said so -- seven survivors, five of them nothing but `the corpus never reaches this`. The repair is not to weaken the code to match the corpus and not to leave the branches untested: it is to BUILD A FONT THAT REACHES THEM. `kin/scripts/compositefont.py` takes outlines out of `SubsetLatin` and composes them in the ways no real font here does, so the OUTLINES are a real font's and what is synthetic is the composition, which is the thing under test; fontTools then says what each one decodes to exactly as it does for the real fonts, so the expected answer is still not nome's. IT FOUND A BUG ON ITS FIRST RUN. Components are expanded DEPTH-FIRST, and the first version used a work queue, which is breadth-first. For a single-level composite the two are the same order, which is why 2,817 components could not tell them apart; for a two-level one they are not, because A CONTOUR IS DELIMITED BY THE INDEX OF ITS LAST POINT and so the order points arrive in is part of the answer. The breadth-first version produced the same points, the same count, and the same number of contours, with the contour boundaries in the wrong places. The four-arm identity gate could not have caught it either: all four arms were breadth-first together |
| [ ] | D374 | TWO BITS THAT MEAN FOUR THINGS, AND A GUARD PUT WHERE EVERY PATH PASSES THROUGH IT | `glyf` spends its second flag bit differently depending on the first: `X_SHORT_VECTOR ... this bit describes the SIGN of the value, with 1 equalling positive and 0 negative. If X_SHORT_VECTOR is not set and this bit is set, then the current x-coordinate is THE SAME AS THE PREVIOUS x-coordinate. If X_SHORT_VECTOR is not set and this bit is also not set, the current x-coordinate is a SIGNED 16-BIT DELTA.` A reader that took it for a sign in all four cases would be right three times in four and would decode most of most fonts, which is the worst possible score for a bug. THE PORT'S BLOB READERS DO NOT BOUNDS-CHECK -- they are the fast path under `cmap`, which validates a subtable once and then walks it -- and a glyph is not that: `loca` is written by the font and points wherever it says, so every read in this module is against a hostile number and is checked against `blob-len`, and the table directory is measured before any offset out of it is believed. AND THE GLYPH-INDEX GUARD SITS WHERE THE ROOT AND EVERY COMPONENT PASS THROUGH IT, which is inside the recursion and not at the entry point. The first version tested it in both places; the mutation pass showed the pair masking each other, either one deletable without a failure. One test on the path everything takes is not a smaller version of two tests -- it is the difference between a guard and a pair of guards neither of which is load-bearing |
| [ ] | D375 | A CORPUS WHOSE AUTHORITY IS ANOTHER IMPLEMENTATION CANNOT SETTLE UNDEFINED BEHAVIOUR | `nome.cff` guards against taking a charstring's width twice, and forty-three of forty-four mutations die against the corpus; the one that lives removes that guard. Reaching it needs a charstring whose FIRST stack-clearing operator carries a width and whose SECOND has a spare argument too -- and such a charstring is MALFORMED. TN 5177 says the width is `the first number in the charstring` and says nothing about a second one; fontTools then reads the first two arguments of that second `rmoveto` and `nome.cff` reads the last two, and both are defensible. A test was written, it failed, and the right response was to DELETE THE TEST rather than to change either program: the corpus's authority is fontTools, fontTools has no authority here, and a passing test would have recorded a coin toss as a rule. The guard stays -- it costs one comparison and it makes a malformed font answer deterministically -- and the survivor is recorded as unreachable rather than engineered away. THE OTHER TWELVE SURVIVORS OF THE FIRST PASS WERE ALL THE SAME GAP: `SubsetLatinCFF.otf` is a real font's outlines in a CFF container and, like most CFFs a tool writes, uses about half the charstring language. Writing `Operators.otf` AS CHARSTRINGS RATHER THAN OUTLINES -- one glyph per corner of TN 5177, fontTools running each and saying what it drew -- closed eleven of them, and the last two were closed by checking the INDEX and DICT primitives against hand-built bytes transcribed from TN 5176, because no font contains an empty INDEX or all five operand encodings. THE SHAPE OF THE TEST HAD TO MATCH THE SHAPE OF THE BUG: a hint mask read one byte short leaves a stray operand on the stack, and `rmoveto` takes its arguments from the TOP and never notices -- so the glyph that catches it puts an `rlineto`, which reads from the bottom, after the mask |
| [ ] | D376 | ABSENT IS NOT ZERO, AND A PAIR OF TABLES HAS TO BE TESTED AS A PAIR | `vhea` and `vmtx` are `hhea` and `hmtx` turned ninety degrees and the specification kept them the same shape, down to `numOfLongVerMetrics` sitting at the offset `numberOfHMetrics` has. Most fonts do not carry them, and that is not an error: a Latin font has no vertical metrics because it was never meant to be set vertically, and CSS Writing Modes 4 §4.3 says `in the absence of vertical font metrics, the UA may synthesize them`. So the reader answers ZERO and `has-vertical` says WHY -- because zero from a font that has the table is a different fact from zero from a font that does not, and a caller that could not tell them apart would synthesise over a real number. The synthesis itself is the caller's: it needs the em and a choice of rule, and SPEC §7 wants that choice in one named place. TWO THINGS THE MUTATION PASS SAID. First, EITHER TABLE ALONE IS USELESS -- `vhea` says how many long metrics `vmtx` has and `vmtx` says nothing about itself -- so `has-vertical` tests for both, and a corpus of fonts that have both or neither cannot tell the two tests apart; the repair is an edited copy with each tag scrambled in turn. Second, A MISSING TABLE IS NOT OFFSET ZERO AND NOT OFFSET MINUS ONE: `table-offset` answers -1, and a guard written `< -1` instead of `< 0` reads four bytes into the SFNT HEADER -- which in a TrueType font is two zero bytes and looks like a right answer. The test that catches it is a twelve-byte hand-built header beginning `OTTO`, where the same read is 20224 |
| [ ] | D377 | RE-RUNNING AN ALGORITHM WITH A BOX PINNED TO THE WIDTH IT ALREADY HAD IS A FIXED POINT, WHICH IS WHY FOUR MUTATIONS CANNOT BE CAUGHT | css-page-3 §5.3.2.3 says `min-width` and `max-width` are handled by RE-APPLYING the distribution rather than by clamping the answer -- `the rules above are applied again, but this time using the computed value of max-width as the computed value for width` -- and the difference is real: three boxes share one edge, so a box held back by its ceiling leaves space the other two are entitled to, and trimming the number afterwards leaves that space nowhere. THE SECOND PASS ALSO FEEDS THE THIRD, because `the rules above` in the third sentence includes the second; the corpus has the case that proves it, where a `min-width` pass run against the original boxes instead of the pinned ones gives A 100 where it should give 200. FOUR OF FOURTEEN MUTATIONS SURVIVE AND ALL FOUR ARE EQUIVALENT, for one underlying reason: when one of two boxes is fixed the other takes exactly what is left, and what is left is exactly what it had -- so PINNING A BOX TO ITS OWN TENTATIVE WIDTH REPRODUCES THE DISTRIBUTION. That makes `>` and `>=` at either bound indistinguishable. The other two are spelling: `auto` and `no bound` are both -1, so pinning to `no bound` pins to `auto`, which is the width the box already had; and an ungenerated box's width never reaches the output, so pinning it changes nothing readable. Recorded rather than engineered away -- the only way to make the boundary observable would be to change what `auto` is spelled as, which would be changing the program to suit the test |
| [ ] | D378 | A LADDER WHOSE RUNG SETS THE THING THE NEXT RUNG TESTS HAS TO BE WRITTEN AS ONE CHOICE | css-page-3 §5.3.3 solves a page-margin box's fixed dimension -- a top box's height, a left box's width -- from `margin-top + border-top-width + padding-top + height + padding-bottom + border-bottom-width + margin-bottom = top page margin`, in five rungs, and the order is the whole difficulty. An auto margin is ZEROED if the box already overflows (`for the following rules, treated as zero`, so it stops being auto); THEN the over-constrained case is decided, which is why a margin that was auto and got zeroed can make a box over-constrained and be turned back into an auto; then exactly one auto follows from the equality; then an auto size sets any other auto to zero and takes the rest; then two auto margins are equal. RUNGS FOUR AND FIVE ARE ALTERNATIVES AND THE TEST THAT TELLS THEM APART IS WHETHER THE SIZE IS AUTO -- which rung four then stops it being. Written as two `if`s they both fire, because the first assigns the very thing the second asks about, and a box with an auto size and one auto margin comes out centred instead of filling. One `if` with two arms is not a style choice here; it is the difference between reading the specification and reading it twice. AND A CORNER BOX IS NOTHING BUT THIS, TWICE: §5.3.1 makes its containing block `the rectangle defined by the intersection of the two page margins meeting at that corner`, so it has two fixed dimensions and no variable one and needs no distribution at all -- which is why the corner boxes cost nothing once the equality exists. The one surviving mutation tests the overflow with `>=` and is equivalent: when the box exactly fills its margin the equality is already satisfied, so zeroing an auto margin gives it the number the equality would have |
| [ ] | D379 | THE CASE THAT EARNS ITS PLACE IS THE ONE TOKEN WITH NOTHING BEHIND IT | css-page-3 §4.2's page selector is a compound with no combinators -- `[ <ident-token>? <pseudo-page>* ]!` -- and three of its rules are stated rather than derivable. THE TYPE NAME IS CASE-SENSITIVE AND THE PSEUDO-CLASSES ARE NOT, two sentences apart, so `@page Chapter` misses a page called `chapter` and `@page :FIRST` hits the first page. `:blank` COUNTS WITH `:first` IN THE SPECIFICITY and not with `:left` and `:right`, which is what makes `@page :blank` beat `@page :right` on a blank right page -- §4.2.3 spends a whole example on that being the point. And `auto` IS A NAME THAT NEVER MATCHES: `does not make the rule invalid, but must never match`, so it is parsed, cascaded and never used. THE MUTATION THAT NEARLY ESCAPED was reading the first component as `anything but a colon` instead of `an ident`. A prelude of `3` or `(x)` refuses it anyway, for reasons that have nothing to do with the rule: a number carries its integer flag in the token AFTER it and a paren has its contents behind it, so either way the next thing is not a comma and the selector list fails there instead. A DELIM DOES NOT -- `@page *` is one token and then the end -- so it is the only input in the corpus that tells the two readings apart, and without it a real misreading passes. The general shape: when a wrong rule is masked by a later check, the input that unmasks it is the SHORTEST one, because a longer input gives the later check something to fail on |
| [ ] | D380 | THE PAGE IS THE ONE BOX WHOSE CONTAINING BLOCK MOVES, AND THE MEASUREMENTS STAY IN THE UNITS THE SPECIFICATION GAVE THEM | css-page-3 §3 resolves a page box the way CSS 2.1 §10.3.3 resolves a block, with one rung replaced: `if the values are over-constrained, INSTEAD OF IGNORING ANY MARGINS, the containing block is resized to coincide with the margin edges of the page box`. An element that is over-constrained loses a margin; a page keeps both and moves the sheet, because there is no parent to be inconsistent with -- the sheet is whatever the page needs. So the answer carries FOUR numbers and not three: the containing block is an output as well as an input, and a caller that assumed it got back what it passed in would place the margin boxes against the wrong rectangle. AND `size` IS THAT CONTAINING BLOCK RATHER THAN THE PAGE BOX'S WIDTH, which §3 says in one sentence: `the containing block of the page box is specified using the size property ... the width and horizontal margins of the page box are THEN CALCULATED`. `@page { size: A4; width: 100mm }` is a hundred-millimetre page on an A4 sheet. THE TEN MEDIA NAMES ARE KEPT IN THE UNITS §7.1 GIVES THEM -- seven in millimetres and three in inches, because `the definition of the media names comes from Media Standardized Names` and that standard does -- and converted through `nome.lu`'s `lu-scale` at the point of use. A table of pre-converted layout units would be a table of this file's rounding rather than of the specification's measurements, and a millimetre is 96/25.4 pixels, which lands on no whole unit at all. TWO GUARDS WERE DELETED rather than documented: an index the table does not have already answers zero IN THE TABLE, so a bounds test in the accessor was a second place answering the same question and either could go unnoticed (D374 again) |
| [ ] | D381 | TWO LADDERS THAT LOOK LIKE ONE, AND THE CASE THAT CAN TELL THEM APART IS THE ONE THAT DOES NOT CLAMP | CSS 2.1 §10.3.7 and §10.6.4 resolve an absolutely positioned box's two axes from one constraint with nine terms, four of which may be `auto`, in a ladder the specification numbers six rules deep. THE SIX ARE A PARTITION on which of the three is missing and not a cascade of fallbacks, so exactly one applies -- and the claim independent of all six is the CONSTRAINT ITSELF, which the gate checks on every answer whatever rung produced it. THE TWO AXES DIFFER IN THREE SENTENCES and a reader who wrote one and copied it has three bugs: the inline axis shrinks to fit where the block axis takes the content height; an over-constrained inline box ignores `right` (or `left` when the containing block is right-to-left) while a block box ALWAYS ignores `bottom`, there being no vertical writing direction in CSS 2.1 to depend on; and two auto inline margins that would come out negative are not split -- the start one goes to zero and the end one takes the whole deficit -- while two auto block margins are split whatever their sign, §10.6.4 having no such clause. THE AVAILABLE WIDTH IS NOT THE CONTAINING BLOCK: `found by solving for width after setting left (in case 1) or right (in case 3) to 0`, so the margins, the frame AND THE OTHER OFFSET are already out of it. Two mutations that dropped the other offset survived every case in the first corpus, because every one of them clamped to the max-content width and agreed either way; the case that separates them is the one where the shrink-to-fit lands BETWEEN the two content widths, and it has to be built on purpose. AND `auto` IS NOT -1 HERE, because `left: -1` is an ordinary declaration: the sentinel is `lu-none`, outside the engine's range in a way -1 is not |
| [ ] | D382 | `INFINITE` AND `INDEFINITE` ARE TWO WORDS ONE PARAGRAPH APART, AND A BRANCH NO INPUT CAN REACH IS NOT DILIGENCE | css-grid-2 §12.6 and §12.7 both branch on whether the grid is being FITTED to a space or MEASURED, and the max-content case is spelled differently in each. §12.6: `if sizing the grid container under a max-content constraint, the free space is INFINITE` -- which is every track at its growth limit, all of them finite by then because §12.5's last sentence has run. §12.7: `if the free space is an INDEFINITE length, the used flex fraction is the MAXIMUM of` the flexible tracks' own needs and the needs of the items crossing them -- a maximum and not a share, so a `2fr` track whose item wants 200 sets the fr to 100 and the `1fr` beside it takes 100. A reader who carried one word into the other paragraph gets a grid that measures as a share of nothing. AND §12.8 DOES NOT RUN AT ALL under either constraint, because it asks for `remaining positive, DEFINITE free space`. THREE CASES HAD TO BE BUILT ON PURPOSE because the obvious ones cannot separate the readings: infinite free space and six hundred spare units reach the same growth limits, so only a container SMALLER than the limits tells them apart; a flex factor below one is NOT divided by (`otherwise, the track's base size`) and only a second flexible track beside it makes that visible; and an item crossing no flexible track is not measured at all, which needs an item in a fixed track with a large max-content contribution. AND ONE SENTENCE WAS DELETED RATHER THAN IMPLEMENTED: `if the free space is zero ... the used flex fraction is zero` cannot change an answer, because a zero free space leaves `find the size of an fr` a leftover equal to the flexible tracks' own bases and every share then lands at or below the base it already had. Writing it would have been a branch no input could distinguish -- an unkillable mutation, added in the name of completeness |
| [ ] | D383 | THREE ORACLES THAT AGREE ON THE AREA AND THE BOUNDS AND CANNOT SEE A CONTOUR RETRACED | Turning a glyph's Béziers into the rasteriser's edges is the one step in the font stack with no exact answer, so the rule is a written decision: a curve is cut by the MANHATTAN LENGTH OF ITS CONTROL POLYGON divided by one pixel (the polygon is never shorter than the curve and never much longer, so this bounds the error rather than guessing it, and a Euclidean length would need a square root four languages do not agree about), never fewer than one segment and never more than thirty-two, with every point computed from `t = k/N` in the Bernstein form rather than by repeated subdivision -- because subdivision accumulates rounding and one division of one exact integer product does not. THE TOLERANCE IS DERIVED AND NOT CHOSEN: a chord across a sub-arc whose control polygon is one step long falls short by at most step/8, the sliver has area at most two thirds of chord times sagitta, so the error in twice the area is bounded by perimeter * step / 6 -- and the worst glyph in the corpus uses 38% of that, which is what says the bound is a bound and not a shrug. AND THE ORACLES STILL COULD NOT SEE ENOUGH. fontTools' `AreaPen` integrates the curves exactly and `BoundsPen` solves for the extrema, and closure is checked as an equality -- and NINE OF TWENTY-SEVEN MUTATIONS SURVIVED ANYWAY, because a contour retraced, a midpoint rounded towards zero, and a start point taken from the last on-curve point rather than the first all leave the area and the bounds exactly where they were. The repair was the walk written out a second time in Go and compared edge for edge. THE BRANCH NO FONT REACHES had to be built by hand: a contour with no on-curve point at all, where the start is the midpoint of the last and first points -- 27 of SubsetLatin's contours START off-curve and none is entirely so, and a reader that assumed point zero was on the curve draws a diamond |
| [ ] | D384 | A WRONG STRIDE THAT THE READER SHARES IS INVISIBLE, AND SO IS AN OPAQUE SOURCE | CSS Compositing and Blending 1 §5.1 gives source-over outright, so the arithmetic is a specification and not a decision; what had to be decided is the buffer around it. PREMULTIPLIED, EIGHT BITS A CHANNEL: source-over in that form is one multiply and one add per channel with NO DIVISION, and the division the non-premultiplied form needs (`Co = co / ao`) has no answer at all when the alpha is zero -- a fully transparent pixel has no colour, and a representation that insists on one has to invent it. Eight bits because the comparison this whole phase exists for is a PNG. ONE ROUNDING RULE, half away from zero, pinned by its own table in the corpus, because §5.1 works in fractions of one and says nothing about how to hold them -- and the rows that matter are the ones where `a * b` is not a multiple of 255, since every other row agrees with truncation and says nothing. AND A PREMULTIPLIED CHANNEL NEVER EXCEEDS ITS ALPHA, preserved exactly rather than approximately: `round(255 * as / 255)` is `as`, so the composite of two valid pixels is valid without a clamp. THREE MUTATIONS SURVIVED ON THE SAME BLINDNESS. A row addressed by the buffer's HEIGHT instead of its width is invisible to a write-then-read, because the value comes back from wherever it went, and invisible to a square buffer because the two are the same number; what it cannot hide is TWO COORDINATES LANDING ON ONE CELL, so every pixel of a 16x2 buffer is given its own number and they are all asked for afterwards. A row that ignored where it was told to start looks right when it always starts at zero. And coverage used AS the source alpha rather than multiplied into it looks right whenever the source is opaque, because `a * 255 / 255` is `a` -- so the end-to-end test paints in a half-transparent colour, and the glyph at the margin begins off the edge of the page |
| [ ] | D385 | A VALID PNG IS NOT A CORRECT ONE, AND A FORMAT WITH NO CHOICES NEEDS A DIFFERENT KIND OF GATE | PNG (Third Edition) fixes almost everything: eight signature bytes, chunks of a length, a type, a body and a CRC, the pixels as filtered scanlines through one zlib stream. That leaves no corpus to write, because the compressed part of a PNG is nome's own bytes and a file of them would be nome agreeing with itself (D367) -- so the gate is OTHER PEOPLE'S PROGRAMS: Go's `image/png` decodes the file and hands the pixels back, Python's `zlib.crc32` wrote the CRC table and Go's `hash/crc32` answers it again while the gate runs, Go's `compress/zlib` inflates the IDAT, and §9.2's RECONSTRUCTION functions -- which run the other way from the filter functions and cannot be got right by copying them -- rebuild the scanlines in the harness. WHAT IS DECIDED, from the small space §12 leaves an encoder: COLOUR TYPE 6 AT EIGHT BITS and never an indexed or greyscale image, because a PNG whose colour type depended on its content would be a comparison that changed shape with the page; ONE IDAT, since §12.8's `however it wishes` is exactly the freedom SPEC §7 cannot have; §12.7's filter heuristic per scanline WITH TIES TO THE LOWER-NUMBERED TYPE, which the specification does not say because it is offering advice rather than a rule; and UN-PREMULTIPLIED PIXELS on the way out, which is §6.2 and not a choice. TWO MUTATIONS SURVIVED THE FIRST PASS AND THEY ARE THE SAME LESSON FROM OPPOSITE ENDS. Paeth's `pa <= pb and pa <= pc` differs from `pa < pb and pa < pc` in exactly one shape -- `a = c - 2d`, `b = c + d`, where pa and pc are equal and pb is twice either -- and twenty Paeth rows did not contain it; six were added that are nothing else. And an encoder that FORGETS THE PREVIOUS SCANLINE still writes a file every decoder opens, because against a blank predecessor the heuristic picks None or Sub and neither looks at the previous row: the file is correct and larger. Nothing that reads pixels can see that. What sees it is a claim about the DECISION rather than about the pixels -- the filter type in the file must be the type §12.7 gives for that row against its TRUE predecessor |
| [ ] | D386 | THE DRIFT GATE WAS CHECKING A THIRD OF THE TREE AND SAYING `ok` | `kp/destinations` answers every `[target path]` a project would write, and it analysed each source against the BARE project -- so a source that requires a sibling threw `no vocabulary nome.lu`, and the throw was swallowed by a `catch` whose whole effect was to drop it from the answer. Sixty-one of nome's 133 sources are self-contained; the other seventy-two were simply absent. The list said 244 where the committed tree holds 532, and `drift` compared its half against the whole and reported `ok` on both of the questions it asks about which files should exist. NOTHING WAS ACTUALLY WRONG, which is the part worth writing down: the gate was not hiding a fault, it was incapable of seeing one, and that is invisible from a green run. The fix is in kin -- `resolve-exports` first, which is the same dependency walk `emit-all!` does, plus a `destination-report` that NAMES what it still cannot analyse, because a list of what will be written says nothing about what is missing from it. nome's `kin/scripts/destinations` refuses a short answer outright. AND THE ORPHAN CHECK IS REAL FOR THE FIRST TIME: `drift` has claimed since it was written to ask whether a file under `gen/` is produced by no source -- a namespace renamed or deleted with its output left behind -- and did not, because in that direction the old list would have called 288 good files orphans. Written, and then made to fail once on purpose before being believed |
| [ ] | D387 | A SUBSETTER HAS TWO JOBS AND THEY FAIL DIFFERENTLY | Choosing the glyph set is an ALGORITHM -- a composite refers to other glyphs, transitively, and Composites.ttf has a chain six deep -- and getting it wrong writes a font that parses, passes every structural check, and draws nothing where the accent was. Writing the file is a COPY, and getting that wrong writes something no reader will open. So they are checked by two different things: the set against hb-subset's answer (`--retain-gids`, because nome does not renumber either; `--no-layout-closure`, because HarfBuzz otherwise pulls in whatever GSUB could substitute, which is a question about shaping), and the file by a reader in the harness that shares no code with nome -- the directory, the checksums, the padding, and EVERY KEPT GLYPH'S BYTES COMPARED AGAINST THE ORIGINAL'S, because a subsetter that is copying has nothing to be creative about. Then HarfBuzz is handed nome's output and asked to subset it again. WHAT IS DECIDED: glyph ids are NOT renumbered, because `/CIDToGIDMap /Identity` addresses glyphs by their number in the font program and a renumbering is a second mapping to hold, to serialize, and to be wrong about -- so a dropped glyph is EMPTIED rather than removed; nine tables, which is §9.9.1's list (`cmap` is on it only for a SIMPLE font); `loca` in the long form always, because the short form cannot reach past 128K of outlines and choosing it means knowing in advance whether what you are about to write fits; and an empty `glyf` is ONE BYTE, because HarfBuzz refuses a zero-length one outright. TWO FONTS HAD TO BE BUILT. A component's optional transform has a LENGTH a subsetter must know -- two bytes, four or eight -- and every composite in every real font here is a plain offset, so all three were unreachable (D373). The fixture only worked once the transform sat on a composite with TWO components (on one component the skip length cannot matter: the component is already marked and the loop is about to end) whose SECOND component nothing else pulls in (115's are 114 and 113, and 114 names 113 itself, so losing the second entirely still gave the right set). And every font in test/fonts has `cvt `, `fpgm` and `prep`, so a directory sized for nine tables regardless was indistinguishable from one that counted -- hence an unhinted font, which is HarfBuzz's own output. AND TWO LINES WERE DELETED: a rounding of a table's length up to a four-byte boundary inside the checksum, which two mutations proved could say anything, because a byte is added multiplied by its place in its word and the padding bytes are zero |
| [ ] | D388 | A TYPE 0 FONT AND NEVER A SIMPLE ONE, AND A TAG THAT HAS TO COLLIDE WITH NOTHING | ISO 32000-1 §9.6 to §9.10. A simple font addresses 256 glyphs through an `Encoding`, which is a character set a page may exceed and a second mapping to hold; a Type 0 font with `Identity-H` addresses them by a two-byte number that IS the glyph id (§9.7.4.2), so a text run in the content stream is the glyph ids the shaper produced and nothing between here and the shaper has to agree about anything else. That is also why `CIDToGIDMap` is `/Identity` and why the subsetter does not renumber: the mapping is the identity because the numbers never moved. AND THE TEXT COMES BACK OUT THROUGH `ToUnicode`, because a glyph id means nothing to anybody but the font -- a PDF whose text is glyph ids is a PDF nobody can search, copy or read aloud. WHAT HAD TO BE DECIDED: the subset tag is a HASH OF THE EMBEDDED BYTES, because §9.6.4 wants six uppercase letters that differ between subsets, which a random choice cannot meet twice and a counter cannot meet across two runs; `StemV` is not derived from anything, because no table states it, every producer guesses, and a reader consults it only when it has to SYNTHESISE a substitute -- which cannot happen when the program is embedded; `Flags` is Symbolic and only Symbolic, since a subset addressed by glyph id has no character set at all; one `W` group per RUN of consecutive kept glyphs and never §9.7.4.3's second form, because a run of glyphs that share a width is a coincidence in a proportional font; and compression stays the caller's, since `Length1` is the clear-text length and is the one number this cannot work out for itself. THE LITERAL TEXT IS A GENERATED TABLE: a PDF font is five dictionaries and a CMap and most of what they hold is literal, which in a language with no string literal is six hundred `cells-push` calls where one wrong number is a name no reader recognises. FOUR MUTATIONS SURVIVED THE FIRST PASS AND TWO WERE THE SAME LESSON: a tag that depended only on the subset's LENGTH, and a tag whose six letters were all the same letter, both satisfied every property the gate checked -- six uppercase letters, stable for one subset, different for the two it compared -- because what §9.6.4 requires is COLLISION RESISTANCE, so forty subsets are now asked for at once and twenty-six values cannot answer. A third changed the `W` array's shape without changing its meaning, which SPEC §7 cares about because the file is the artefact. And the fourth wrote the wrong count in front of a `bfchar` block, which is invisible until there are two blocks and invisible then too if the reader counts rows instead of believing the number. CONFIRMED BY TWO PROGRAMS THAT ARE NOT THIS ONE: pypdf's `extract_text()` answers `CDEé` and Ghostscript draws `CDEé` |
| [ ] | D389 | A PASS-THROUGH IS EXACT OR IT IS NOT A PASS-THROUGH | SPEC §2.3 says JPEG passes through `without re-encoding`, which means nome never decodes one: the whole of what it needs is four numbers and a yes or no, and every one of them is behind a walk over marker segments. THE FRAME HEADER IS NOT AT A FIXED PLACE -- a JFIF file puts an APP0 in front of it, an Adobe one an APP14, a camera's an APP1 holding tens of kilobytes of EXIF -- and THREE MARKERS IN THE SOF RANGE ARE NOT FRAMES (C4 is a Huffman table, C8 reserved, CC an arithmetic conditioning table), which matters because in every file here the Huffman table is the segment immediately after the frame. A LENGTH COUNTS ITSELF, so two is the smallest number that says anything and one says a segment ends inside its own length. AND THE WALK STOPS AT THE SCAN, after which FF 00 is data and restart markers appear inline -- so `restart markers are parameterless` is a fact this reader never uses, and it is written in a sentence rather than in a branch nothing can reach. WHAT CANNOT PASS THROUGH: arithmetic coding, lossless and differential frames, twelve-bit samples, and any component count PDF has no device space for -- each reached by DAMAGING A FILE THAT WORKS. THE UGLIEST FACT IN THE FORMAT is that a four-component JPEG written by Adobe holds COMPLEMENTED samples and nothing but the presence of the APP14 marker says so; a PDF that embedded one without `/Decode [1 0 1 0 1 0 1 0]` comes out a photographic negative, which no test that reads back what it wrote can see. SO THE GATE RENDERS: Ghostscript draws the page and ImageMagick decodes the original, and for a real pass-through the difference is EXACTLY ZERO because both are running the same decoder over the same bytes -- while the same file without the Decode array comes back at RMSE 0.82. SIX MUTATIONS SURVIVED A FIRST PASS AND FIVE WERE THE SAME SHAPE: the corpus had no file that reached the code -- no TEM marker, no APP14 that was not Adobe's, no four-component file WITHOUT one, no impossible length -- and each is now built by editing a file that works. The sixth was a check that could not change an answer, replaced by a test of what `jg-next` PROMISES: an offset where a marker really is, or -1 |
| [ ] | D390 | EVERY BRANCH A READER HAS IS A FILE SOMEBODY HAS TO WRITE | PNG is five colour types at five bit depths and the alpha is a channel, a chunk or absent: §11.2.1's Table 12 gives fifteen legal combinations and each is a different arithmetic on the same reconstructed bytes, so a reader that was only ever shown eight-bit RGBA has most of itself unreachable. The corpus is one small picture written every way ImageMagick will write it, the expected pixels are ImageMagick's own `-depth 8 RGBA:` output, and Go's image/png is asked the same question again while the gate runs. WHAT COMES OUT IS §7.2's SCANLINES -- not pixels, not RGBA, not premultiplied -- with the filtering undone and the filter bytes removed, because the two callers that will ask what the bytes MEAN want different answers: a PDF writer wants them packed as they are and a rasteriser wants them as colours. Unfiltering is IN PLACE, which works because every byte a reconstruction reads has already been reconstructed. INTERLACING IS REFUSED BY NAME: Adam7 is another LAYOUT and not another filter, and a reader that guessed would produce a picture wrong in a way that still decompresses. EIGHT MUTATIONS SURVIVED THE FIRST PASS AND SEVEN WERE THE CORPUS, each of them a branch no file reached. No sub-byte image was FILTERED, because an encoder writes 1- and 4-bit images with no filter at all, so `the byte immediately before x, when the bit depth is less than 8` was never looked at; two are refiltered by hand and read back by ImageMagick. No image needed the MODULO, because a gradient's deltas all lean one way and every reconstruction came out under 256; noise overflows 161 times. No transparent grey was at a depth where the raw level and the rescaled one differ -- and the level had to be one the picture actually CONTAINS, or the chunk says nothing. No tRNS colour matched one channel and not the others, which is what §11.3.1.1's `pixel value` means. Nothing was after IEND, where an archiver's leftovers can spell a chunk a reader would otherwise find. AND THE ONE THAT SURVIVES IS EQUIVALENT: `floor(bits/8)` with a minimum of one and `ceil(bits/8)` are the same function on every legal input, and there is no file that tells them apart because there is no such file |
| [ ] | D391 | A PNG GOES INTO A PDF WITHOUT BEING RE-ENCODED, AND SPEC §2.3 NOW SAYS SO | SPEC said JPEG and JPEG 2000 pass through and everything else is decoded and re-encoded. But ISO 32000-1 §7.4.4.4's `/Predictor 15` IS PNG's filtering -- `if the value of Predictor is greater than or equal to 10, the PNG predictors are assumed` -- so a non-interlaced PNG's IDAT is already a `FlateDecode` stream a reader reconstructs byte for byte. It was tried before it was believed: eleven PNGs covering every colour type and bit depth, embedded by hand with `/Predictor 15`, rendered by Ghostscript and compared against ImageMagick's decode -- RMSE zero, every one. SPEC §2.3 is amended rather than diverged from. THREE ROUTES AND THE GATE REQUIRES ALL THREE: straight through (no transparency), straight through with a mask beside it (`tRNS`, which is a rule and not a channel, so the colour data is untouched), and taken apart (an alpha CHANNEL, which PNG interleaves with the colour and PDF keeps in a separate `/SMask` image). TWO CLAIMS CHECKED TWO WAYS. The render is exact for every opaque picture and every eight-bit mask; where the alpha is sixteen bits Ghostscript and ImageMagick disagree by about a third of an eight-bit level, because flattening onto white is arithmetic the RENDERER does. So the second check is the stream itself, which no renderer is involved in: a picture that passed through has the file's own IDAT in it byte for byte, and one that was taken apart has its samples inflated and compared against ImageMagick's reading of the same file. AND THE DICTIONARY SAYS WHICH ROUTE IT TOOK, because two streams can decode to the same samples and be different files: `/DecodeParms` belongs to a stream that HAS a predictor and to no other, and the value is 15 -- a mutation that wrote the parameters on every stream and one that wrote 10 both decode correctly and neither is the file nome means to write. FOUR MUTATIONS SURVIVED UNTIL THE PICTURES EXISTED: no PNG had a VARYING alpha, because ImageMagick's gradients are opaque everywhere, and no sixteen-bit sample had two different halves, because one made from an eight-bit source is `v * 257` |
| [ ] | D392 | AN INTERLACED PNG IS SEVEN PICTURES AND THE STREAM DOES NOT SAY SO | §8.1's Adam7 is not another filter but another LAYOUT: seven reduced images laid end to end in one zlib stream, each with its own width, its own row bytes and its own filtering. Nothing in the stream says where one stops -- the sizes are worked out from the picture's -- so THE ONLY THING THAT CATCHES A STREAM DISAGREEING WITH ITS PICTURE IS THAT THE PASSES HAVE TO ADD UP TO IT, and a file nine bytes too long is the only shape that reaches that check. THREE SENTENCES DO MOST OF THE WORK. `No filter type bytes are present in an empty pass`: a picture narrower than the pattern leaves passes with no columns and a three-row picture leaves passes with no rows, and those take NO BYTES rather than a filter byte and an empty row -- so the corpus holds a 5x3 and a single pixel, where only the first pass exists. A PASS'S FIRST ROW HAS NO ROW ABOVE IT even though there are bytes there, because the previous pass's last row is sitting right before it already reconstructed; an encoder picks None for most of these little rows and the mistake never shows, so one fixture filters every row of every pass against the one above. AND AN INTERLACED FILE CANNOT PASS THROUGH INTO A PDF whatever its colour type, because `/Predictor 15` describes ONE picture of a stated width -- the bytes would decode and what came out would be seven pictures' worth of rows read as one. TWO OF THE MUTATIONS BELONGED TO A DIFFERENT GATE: whether an interlaced file may pass through, and how many colour samples a greyscale-with-alpha pixel has, are decisions `bb pdfimage` makes and `bb pngread` cannot see -- which is the answer to `where does a mutation get run`, and it is not always the module's own gate |
| [ ] | D393 | THE SECOND IMPLEMENTATION OF A BLEND MODE IS ON EVERY MACHINE THAT OPENS A PDF | CSS Compositing and Blending 1 §10 and ISO 32000-1 §11.3.5 define the same sixteen mixing functions, so there is no need for a corpus and no need to trust a transcription: the gate writes one page per mode -- a backdrop image, a source image drawn over it with `/BM` in an ExtGState -- and asks Ghostscript what colour came out. ONE PIXEL A CELL AND NO SCALING, with the colours going in as IMAGE SAMPLES rather than as `rg` operands, because a PDF real is a decimal and 128/255 is not one; and the source fully opaque, because with both alphas at one §6's general formula collapses to `Co = B(Cb, Cs)` and the mixing function is all that is left. THE TOLERANCE IS MEASURED AND NOT ALLOWED FOR: zero for ten of the separable twelve, one for soft-light and exclusion, two for the non-separable four -- Ghostscript blends in floating point and quantises at the end while this blends in bytes the whole way. TWO PLACES BYTES ARE NOT ENOUGH. Soft-light takes a SQUARE ROOT, the only irrational number in compositing, and it is computed by bisection as a floor rather than called from a library that four languages round four ways (SPEC §7). And the four non-separable modes work in HUNDREDTHS OF A LEVEL: §10.2's weights are exact hundredths and the modes chain three or four steps, so rounding to a byte between them lost two to three levels -- a red backdrop under a brown source came out 238 where the answer is 241. AND A CLAMP WAS DELETED. `bl-clamp` sat on the way out and a mutation proved it could say anything: every mode answers inside the range for every pair of colours inside it, the separable twelve by their arithmetic and the non-separable four because `ClipColor` is already a clamp whose rounding only pulls towards the luminosity. A line no input can reach is not a safety net; the guarantee lives at the door, where `nome.surface` clamps what it is handed, and THAT is tested with a source of 4000. The one surviving mutation is equivalent: `SetSat`'s subtraction of the minimum shifts all three channels alike, and `SetLum` -- which always follows it -- removes any constant offset because luminosity is affine with weights summing to one |
| [ ] | D394 | A PROFILE IS CARRIED, NOT UNDERSTOOD | SPEC §2.3 asks for `device and ICC-based spaces`, and the difference between them is a stream of bytes that came with the picture. NOME DOES NOT INTERPRET A PROFILE AND WILL NOT: colour management is transforms, tables, interpolation and rendering intents, and the reader that opens the PDF has a colour engine and is the one displaying the page -- doing it here would be doing it twice. So `nome.icc` reads the little that decides whether the bytes can be carried: `acsp` at offset 36 (anything else is not a profile and is dropped rather than embedded), the data colour space -- which gives ISO 32000-1 §8.6.5.5's `/N`, required and `shall be 1, 3 or 4`, A LIST AND NOT A RANGE -- and the size the profile claims, which is not the same as the bytes that arrived. PNG carries it in `iCCP`, DEFLATED, which is the same zlib stream IDAT carries and the same reader answers; JPEG carries it in APP2 after `ICC_PROFILE`, a null, a chunk number and a count, and APP2 is a SHARED marker so those twelve bytes are the only thing that says a segment is a profile at all. THE FIXTURES ARE BUILT AND NOT COPIED, because every profile on a machine belongs to somebody -- and one of them is 70 kB, larger than any profile on this machine, because a JPEG segment holds 65533 bytes and the split path had nothing to run on. ImageMagick will not attach a profile without transforming the picture through it, so the chunks are written by the corpus generator and ImageMagick is asked to READ THEM BACK. AND A RENDER CANNOT SAY WHAT THE BYTES CAN: a profile changes what the numbers mean, so Ghostscript colour-manages through it while ImageMagick's raw decode does not -- what is checked instead is that the same page WITHOUT the profile matches exactly and the profiled one does not, plus the stream inflating to the profile the file carried. ONE MUTATION SURVIVED TWICE: a chunk with no null and a chunk whose name is EMPTY are both refused, but every damaged file was refused further down for another reason, so the check could say anything. The shape that tells it apart is an empty name followed by a VALID compression method and a stream that really inflates -- which is also why the sentinel is -1 rather than 0, since 0 is where the terminator would be if the name were empty |
| [ ] | D395 | A SECOND IMPLEMENTATION THAT DISAGREES WITH ITSELF CANNOT SETTLE ANYTHING | §9.1's twelve operators are the same equation as source-over with two fractions filled in -- `co = as x Fa x Cs + ab x Fb x Cb` -- so they are A TABLE AND NOT THIRTEEN FUNCTIONS, and writing each out separately would be writing the equation thirteen times for thirteen chances to get it wrong. The premultiplied buffer makes the backdrop's half simpler rather than harder: `ab x Fb x Cb` is `Fb x cb`. IMAGEMAGICK WAS TRIED FIRST AND WAS NOT AN ORACLE: its `Over`, `DstOver`, `Atop` and `DstOut` come back un-premultiplied and its `Src`, `In`, `DstAtop` and `Xor` come back premultiplied, the same command answering in two conventions depending on the operator. INKSCAPE CAN, because five of the twelve are SVG's `feComposite` operators and Inkscape composites through cairo -- one SVG per operator, sixty-four cells apiece, each a filtered 1x1 rect with two feFloods, worst difference ONE LEVEL. AND THE COMPARISON IS PREMULTIPLIED, because a renderer writes a PNG and dividing a small contribution by a small alpha turns a rounding into twenty levels: at an output alpha of 4, one step of the premultiplied value is sixty-four steps of the colour. THE EIGHT NOBODY WILL RENDER are reached by what they ARE: every `destination-X` is `source-X` with the two pixels swapped (the definition of the pair, and what ties four unrendered operators to four rendered ones); clear leaves nothing; copy does not look at the backdrop; destination leaves it alone; and xor, the two atops and lighter are each TWO REGIONS ADDED, because the operators are regions and the regions do not overlap. AND THE BLEND HAPPENS FIRST: §6 orders the two steps, the `normal` mode makes the first one the identity, and a table of operators tested with `normal` cannot see whether it happened at all -- one mutation dropped the blend entirely and changed nothing, so `su-composite` with source-over is now required to equal `su-blend` for all sixteen modes |
| [ ] | D396 | A GROUP IS A SURFACE, and §8.2's isolated group therefore needs no flag | §8: `a compositing group is rendered by first compositing the elements of the group onto the initial backdrop. The result of this is a single element containing color and alpha information. This element is then composited onto the group backdrop.` So `su-group` is the second sentence -- one surface onto another at an offset with the group's own alpha, mode and operator -- and the first sentence is the caller painting into a buffer. §8.2's `the initial backdrop shall be black and fully transparent` is what `su-new` already makes, so ISOLATION IS NOT AN ATTRIBUTE OF THE COMPOSITING STEP: it is a statement about which buffer the elements went into, and a second constructor or an `isolate` flag would be a name for something that already exists. THE ALPHA IS THE GROUP'S AND NOT THE ELEMENTS': `opacity: 0.5` does not halve each glyph and composite them, it composites them and halves the result, and the two differ wherever the elements overlap -- so the gate requires both that a group at an alpha is its own picture scaled exactly and that pushing the alpha into each element gives a DIFFERENT picture, because a law that holds vacuously proves nothing. §8.1's INVARIANCE is the law worth having -- `A + B + C = A + (B + C) = (A + B) + C` over every backdrop against every ordered triple of eight sources, 12,288 pictures painted four ways, worst difference TWO LEVELS AND MEASURED: a group hands its pixel on as a colour, so it un-premultiplies and the composite multiplies back, which costs a level each way at a small alpha. AND SVG's `<g opacity>` IS §8's group, so cairo answers for it through Inkscape, premultiplied, worst difference two. THE SQUARE HID TWO MUTATIONS: a 3x3 group at (2,1) let `su-height` stand in for `su-width` and let the pixels be addressed by (y,x), both invisible when the two numbers are the same number -- and 3x2 was not enough either, because the far column then landed off the page and a loop that never reached it was still invisible. It takes a non-square group placed once well inside the page and once hanging off two edges |
| [ ] | D397 | THE SENTENCE ABOUT WHAT LIES OUTSIDE THE GROUP NEEDS NO CODE, AND THE RENDERER HAS TO BE TOLD NOT TO COLOUR-MANAGE | ISO 32000-1 11.5.1: a soft mask `may be defined by creating a transparency group and painting objects into it`, so 8's group is what a mask is MADE OF and the two derivations are two READINGS of one surface -- which is why `su-mask-at` and `su-through` land beside `su-group` rather than in a module of their own: the second is the first with one more multiply. 11.5.2 and 11.5.3 each end with a special case about the group's BOUNDING BOX -- zero outside for an alpha mask, the luminosity of `/BC` outside for a luminosity one -- and NEITHER IS WRITTEN: the mask surface is filled BEFORE the group lands on it, and what lies outside the group is then what the fill left. Half the rendered pages exist to prove it, with a form XObject whose `/BBox` covers eight of twelve columns. THE COLOUR IS READ AS IT IS HELD, premultiplied: 11.5.3 composites `with a fully opaque backdrop`, so the division would be by 255, and where a caller hands a surface that is not opaque the premultiplied contribution IS that colour over black -- which is what NOTE 4 calls the backdrop `most likely to be useful` and what `/BC` defaults to. The mutation that removed the division survived until that was understood, and the answer was to DELETE THE DIVISION rather than defend it and to require that a mask with no backdrop is a black-backdrop mask. AND GHOSTSCRIPT HAD TO BE TOLD NOT TO COLOUR-MANAGE. 11.5.3's normative sentence is `for device colour spaces, convert the colour to DeviceGray BY IMPLEMENTATION-DEFINED MEANS` and the formula `Y = 0.30 x R + 0.59 x G + 0.11 x B` is in a NOTE, so two conforming implementations may disagree -- and these two do: asked plainly, Ghostscript runs DeviceRGB through ICC profiles and puts pure red at 79 where this puts it at 77, with mixed colours as much as SEVEN levels apart. `-dUseFastColor=true` turns the management off and it then computes the note's formula to the byte, worst difference ONE level over 1,440 cells. AND THESE ARE NOT CSS's COEFFICIENTS: css-masking-1's luminance is 0.2126/0.7152/0.0722, so a CSS luminance mask is NOT expressible as `/S /Luminosity` and P5.10 has to compute it here and emit `/S /Alpha`, or the file renders one way in nome and another in a reader. THE MASK DOES NOT TRAVEL WITH THE OBJECT, by 11.6.5.2's rule that its coordinate system is the one in force when the mask was ESTABLISHED -- the same group at two offsets takes the mask value of wherever each pixel LANDS, and a mask sampled in the object's coordinates would be a texture. The one equivalent mutant swaps the two subtype constants, which are names and not numbers: nothing outside this module reads them as values |
| [ ] | D398 | A SCREENSHOT IS THE WRONG QUESTION TO ASK A BROWSER ABOUT GEOMETRY, AND A PRINTED PAGE IS THE RIGHT ONE | Chrome snaps background tiles to device pixels when it rasterises, so a tile of 33.4px and a spec-exact one of 33.375px land on the same screen and a screenshot cannot tell them apart. PRINTED, the same page comes out as a PDF TILING PATTERN whose `/Matrix`, `/XStep` and `/YStep` are the unrounded numbers -- and they are in 64ths of a CSS pixel, which is Blink's LayoutUnit and SPEC §7's layout unit, THE SAME NUMBER -- so the corpus is written in layout units and read back exactly. Three things had to be right to read it: THE PAGE IS 496x296, both multiples of eight, because Chrome's print path rounds the page box to whole units of 0.32px and a 300px page comes out 0.16px short, which then lands in every number on it; A PATTERN CELL HOLDS MORE THAN THE TILE, since Chrome pads it with one-pixel strips of the image stretched along each edge so no seam shows, and the draw whose XObject is the image at its NATURAL SIZE is the tile; and A STEP IS ONLY A STEP WHERE THE TILE REPEATS, because where one tile covers the axis Chrome still writes a pattern, padded and with a step wider than the area so no second copy can land, and that number is not a tiling period. THE TOLERANCE IS TWO LAYOUT UNITS: Blink TRUNCATES where SPEC §7 rounds half away from zero, and `background-size: auto 23px` with `round` puts three of those in a row. CHROME ROUNDS `contain` AND `cover` AND NOME DOES NOT -- a 2:1 image in a 301x203 area is 301x150.5 by the arithmetic and 301x151 by Chrome, from a single draw and from a pattern alike, while a 6x6 image in the same area gives 203x203 from both -- and §4.3.2 says a contain constraint is `the largest rectangle that has the object's NATURAL ASPECT RATIO`, which 301x151 does not have. So it is a divergence in TESTING.md §4's sense: those cases are dropped from the corpus with the reason written into it, and the sentence checks them instead. AND §2.9's THIRD STEP SAYS `ONE DIMENSION ONLY`, which is load-bearing: a mutation that dropped the word survived the first corpus, because every case with both axes rounding also gave both a length -- with both rounding and the height `auto`, the height is the ROUNDED 203/11 and not the ratio's 18.8125, and the case that says so had to be written |
| [ ] | D399 | A RATIO IS A PAIR, AND A ROUNDING HAS TO MOVE THE TILE FAR ENOUGH TO SEE | css-images-3 §4.3.1's later branches are about an object with no natural width, no natural height or neither, and EVERY IMAGE NOME CAN DECODE HAS BOTH -- so an SVG is the only way to ask a browser what they mean: a `viewBox` alone gives a ratio and no size, a `width` alone one natural dimension and no ratio, a bare `<svg>` nothing at all. AND THE PRINTED PAGE CANNOT ANSWER IT: with an SVG background Chrome rasterises the whole page into one bitmap and there is no tiling pattern left to read, so these cases are measured off a SCREENSHOT and allowed A PIXEL AND A HALF -- where only one tile fits an axis its size is read as twice the painted block, which doubles the half-pixel an antialiased edge is good to, and Chrome's rounding of `contain` adds another half. That is affordable because the cases are about WHICH RULE APPLIES and the rules differ by tens of pixels: the wrong branch gives 203 where the right one gives 150.5. THE ORDER OF THE THREE ANSWERS IS A RULE: the ratio first, then the natural dimension, then the default object size -- a ratio and a natural size that disagree can only come from an SVG that states both, and an engine that reached for the natural dimension first would be right about every raster image and wrong about that one. THE FIXTURES HAD THREE TRAPS. A solid tile repeated over an area is a SOLID AREA with no lattice in it, so the image paints a quarter of itself; the step is read from the FIRST AND LAST block rather than from one gap, so a tile of 18.5px comes back as 18.5 and not as an alternation of 18 and 19; and A RATIO IMAGE IS NEVER GIVEN BOTH AXES, because a viewBox is LETTERBOXED inside a viewport of a different shape and a 37x23 tile from an 8x4 viewBox paints its corner 2.25px down -- while `preserveAspectRatio=none`, which would stop that, is also what tells a browser the image HAS no ratio. TWO MUTATIONS TAUGHT THE REST. The two guards that asked whether a ratio was present, one per number, each survived the other's removal: a ratio is a pair, half a ratio is not something a caller can have, and the answer is ONE test on the path everything takes. And the third step's guard could be moved from the ratio to the natural size unseen, because `background-size: 37px` rounds to 37.625 and the restored height lands 0.3px from where it started -- 120px rounds DOWN to 100.33 and moves it ten pixels, which is the case that kills it |
| [ ] | D400 | A VALUE DEFINED BY POINTING AT ANOTHER SECTION IS IMPLEMENTED BY POINTING AT THE SAME FUNCTION | css-images-3 §4.5 defines all five of `object-fit` by reference: `fill` is `the element's used width and height`, contain and cover are `resolved as a contain constraint` and `as a cover constraint` against those, `none` is `the default sizing algorithm with NO SPECIFIED SIZE and a default object size equal to the replaced element's used width and height`, and `scale-down` is `as if none or contain were specified, whichever would result in a SMALLER concrete object size`. Every one of those already exists in `nome.background`, because a background asks §4.3 the same questions -- so this module is five lines and a table of names, and §4.6's `the <position> value type (WHICH IS ALSO USED FOR background-position) ... is resolved using the concrete object size as the object area and the content box as the positioning area` is checked by requiring `of-place` to equal `bg-offset` rather than by writing the arithmetic again. AN `<img>` PRINTS AS ONE IMAGE DRAW and its `cm` matrix is the content's rectangle, which is simpler than a background's tiling pattern and one step coarser: Chrome ROUNDS a replaced element's paint rectangle to whole CSS px, so a contain of 150.5 comes back 151 and the gate allows a pixel -- nothing next to what the five values differ by, 8x4 against 301x203 against 406x203. AND A CROPPED DRAW HAS NO ORIGIN IN IT: where the content overflows, Chrome re-encodes only the part that shows, cropped to whole SOURCE pixels, and how many columns it dropped off the NEAR edge is not in the file -- the full size is recoverable from the scale, the corner is not, and two cases are dropped by name rather than guessed. THE MUTATION THAT TAUGHT SOMETHING was deleting `scale-down`'s second comparison. With a ratio, `none` and `contain` are the same shape and either axis answers for both -- which is the specification's own argument that `smaller` is well-defined -- so a sweep of ordinary images cannot tell a one-axis test from a two-axis one. A content 300 TALL WITH NO WIDTH AND NO RATIO can: it is the box's width either way, and only its height says which is smaller |
| [ ] | D401 | A FLATTENED ARC LIES ABOUT WHERE IT LEFT THE EDGE, SO A RADIUS IS READ AT THE STRAIGHT PART | Chrome prints a rounded background as a filled path with each arc flattened into a chain of small beziers, and the radii are recoverable -- but ONLY AT THE STRAIGHT EDGES, where the end of the straight top edge is the tangent the top-left arc begins at. THE EXTREMES OF THE CURVE WILL NOT DO: where a corner is much wider than it is tall the flattened arc runs within a hundredth of a pixel of the edge for several pixels either side of the tangent, and a 290x30 corner put its apparent tangent 7.4px from the real one -- which read as a wrong reduction until the cause was found. Where two arcs MEET and no straight segment is left, the path cannot say how the side was divided between them, so both radii are recorded as -1 and the gate skips them. AND THE INNER CURVE IS A CLIP AND NOT A FILL: asked for `background-clip: padding-box` Chrome clips to the OUTER curve and rasterises the inset background into a form, leaving the inner radii nowhere in the file, while `overflow: hidden` -- which §4.3 says clips `to the curved padding edge` -- writes that curve out as a clip path. Worst difference over every readable radius: ZERO. §4.5's REDUCTION IS ONE FACTOR OVER ALL EIGHT RADII, including corners that had room (`it may reduce corners that were ALREADY SMALL ENOUGH`), because fixing each side on its own would stop a quarter circle being one -- a 10px corner opposite a 250px one comes back 6.02px. §4.2's STEP INWARDS IS A SUBTRACTION, and EITHER RADIUS AT NOTHING SQUARES THE WHOLE CORNER: applied per number the rule leaves pairs like (9px, 0), which is a line and not an ellipse quarter, and the case that says so had to be built on purpose because every other corner in the corpus loses its HORIZONTAL radius first. Each radius loses ITS OWN SIDE's thickness -- a top-left horizontal radius loses the LEFT border -- which every box with even borders hides. AND TWO MUTATIONS FOUND DEAD CODE: a guard against a side with no radii, unreachable because the tighter-side test is only asked about a side whose radii overran it, and a floor under a negative radius, unreachable because §4.1's `negative values are invalid` means the cascade refused it first. Both deleted rather than defended, and the identity probe's answer did not move |
| [ ] | D402 | A RULE STATED TWICE IN THE SAME WORDS IS WRITTEN ONCE, AND THE FOUR CASES ARE TWO | css-backgrounds-3 gives the same sharpening cubic in §4.2, for a margin box's corners, and in §6.1.1, for a shadow's spread: `in order to create a sharper corner when the border radius is small (and thus ensure continuity between round and sharp corners), when the border radius is LESS THAN the spread distance, the spread distance is first multiplied by the proportion 1 + (r-1)^3` -- with its own worked example, `if the border radius is 10px and the spread distance is 20px (r = .5), the corner radius of the shadow shape will be 10px + 20px x (1 + (.5 - 1)^3) = 27.5px`, which Chrome draws to the unit. So it lives in `nome.radius` and `nome.shadow` calls it, because two copies of a cubic are two things that can drift. A SQUARE CORNER STAYS SQUARE, which is what the rule is for -- at a radius of nothing the proportion is 1 + (-1)^3 = 0 -- and at a radius equal to the spread the proportion is 1, which is the continuity the sentence claims. AND THE CUBE IS TAKEN A THIRD AT A TIME: `d^3 / amount^2` overflows an i32 at any realistic size if multiplied out, while `d/amount` twice through `lu-scale` never leaves the range its operands were in. FOUR CASES THAT ARE TWO: the cubic is stated for a positive spread on an outer shadow and again in a parenthesis for the absolute value of a NEGATIVE spread on an inner one, and those are the two where the shape GROWS; the other two shrink, and shrinking is a plain subtraction floored at nothing. So `sh-radius` takes one number, how far the shape moved OUTWARD, and the sign is the whole of the difference. CHROME DOES NOT FOLLOW THE PARENTHESIS -- an inner shadow with a spread of -20px on an 8px corner should be 23.68px and it squares the corner -- recorded in the corpus as a divergence per TESTING.md §4, with the sentence held in place by requiring that growing a corner is the same function whichever side asked. AND READING A SHADOW OFF A PRINTED PAGE NEEDS TWO THINGS: every shadow has a BLUR OF ZERO, because a blurred one prints as a bitmap with no geometry in it, and an inner shadow is TWO SUBPATHS filled even-odd -- a rectangle covering everything it touches, and the hole the light still reaches, which is the shape and is the smaller of the two |
| [ ] | D403 | A GRADIENT PRINTS AS AN AXIAL SHADING, AND TWO GRADIENT LINES THAT DIFFER PERPENDICULARLY ARE THE SAME GRADIENT | Chrome prints a linear gradient as a PDF ShadingType 2 whose `/Coords` are the gradient line's two endpoints as exact numbers and whose stitching function's `/Bounds` are the stops' positions along it as fractions of one -- nothing rasterised, nothing rounded to a pixel, §3.1's `|W sin A| + |H cos A|` back to seven digits. The best oracle in this repository. BUT THE LINE IS NOT ALWAYS THE SAME LINE: §3.1's runs through the CENTRE of the box and Chrome writes that one for an angle, while for a gradient along a side it puts the line on the EDGE -- `to right` on 301x203 comes back (0,0)->(301,0) -- which paints the same picture because every point of a perpendicular has the same colour. So the gate compares the line's VECTOR, carrying direction and length, and then that the two lines lie on top of each other: the offset between their midpoints has no component along the direction. Centring is checked as a law instead. AND THE SENTENCE IS CHECKED AS WELL AS THE FORMULA: `the ending point is the point on the gradient line where a line drawn PERPENDICULAR to the gradient line would intersect the CORNER of the gradient box`, so the corner in the line's direction, projected onto that direction, is half the line's length -- a formula that happened to be right for square boxes would still fail. SINE IS A TABLE AND AN INTERPOLATION: a quarter turn sampled every quarter degree and scaled by 65536, because linear interpolation of sine is wrong by at most h^2/8 in radians (two parts in a million at that step) and a gradient line the length of a page is twenty thousand layout units, so the error cannot reach one of them -- measured against Chrome, TWO. A quarter turn is the whole table because the other three quadrants are its numbers read backwards or negated. AND THE ANGLE WRAPS IN THE CONSUMER, not in `angle-of`, which deliberately does not wrap so that `calc(2turn + 50deg)` stays 770 degrees. §3.4.3's THREE STEPS RUN IN ORDER AND THE ORDER IS THE RULE -- a backwards stop is dragged forward BEFORE the runs without positions are spread, so it moves where its neighbours land -- and A PERCENTAGE IS OF THE GRADIENT LINE AND NOT THE BOX, which is invisible while the line runs along a side. CHROME NUDGES TWO COINCIDENT STOPS APART BY A UNIT to keep the transition hard, and MERGES stops that land on the same point, which is why one case is recorded as unreadable rather than as an expectation |
| [ ] | D404 | A CORNER ELLIPSE IS ITS SIDE ELLIPSE TIMES THE SQUARE ROOT OF TWO, AND THAT IS NOT AN APPROXIMATION | css-images-3 §3.2 sizes a `closest-corner` or `farthest-corner` shape so that it `exactly meets the specified corner`, and adds that an ellipse `has the same aspect ratio as it would if closest-side were specified`. Those two sentences together are the whole of the arithmetic: the ratio is a:b, the corner it must pass through is at exactly (a, b), and an ellipse of ratio a:b through (a, b) has radii a*sqrt(2) and b*sqrt(2). The general case -- an ellipse of one ratio through some other point -- never arises, because the corner and the ratio are the same two numbers. A CIRCLE THROUGH A CORNER IS THE ONE THAT NEEDS THE DIAGONAL, and gets it from `lu-hypot`: a FLOOR, the largest integer whose square does not exceed the sum, by bisection in SIXTY-FOUR BITS -- SPEC §7's reason, that `sqrt` is a floating-point function and four languages round it four ways at the last bit. Two lengths at the limit square to 1.4 x 10^18, which an i32 cannot hold and an i64 can with room to spare, and scaling the smaller by the larger first would put a rounding INSIDE the square root instead of after it. AND A CIRCLE'S CLOSEST SIDE IS THE NEAREST OF ALL FOUR, not one per axis: an ellipse takes the nearest side in EACH axis and a circle takes one number, which is the difference between the shapes and the mistake a reader makes -- 60.9px where the ellipse is 120.4 by 60.9. THE ORACLE NEEDED UNSQUASHING: PDF has no elliptical shading, so Chrome writes a type 3 CIRCLE and squashes it with the pattern's matrix, and the y radius is the circle's times what the matrix does to y while the centre has to come back through the same matrix to be in pixels again |
| [ ] | D405 | WHERE A SPECIFICATION AVERAGES AND A BROWSER GIVES UP, THE AVERAGE IS WHAT GETS WRITTEN | css-images-3 §3.3 repeats a gradient's stops `infinitely in both directions, with their positions shifted by multiples of the difference between the LAST specified color-stop's position and the FIRST` -- so the period is that difference, not the line's length and not what the fixup left; and `in both directions` is the whole of why the remainder is taken towards negative infinity, since a point before the first stop is in the PREVIOUS copy rather than in a mirror of the next. A REPEATING GRADIENT DOES NOT PRINT AS GEOMETRY: Chrome writes a function-based shading whose function is a PostScript program, with the tiling inside `dup truncate sub` and the period buried in the shading's matrix and domain -- so that corpus is DRAWN instead, with stops that make HARD EDGES, and 536 colour changes across seven gradients land exactly where the module puts them. AND §3.3's DEGENERATE RULES ARE TWO DIVERGENCES. The specification says that a period of zero renders as `a solid-color image equal to the average color` and works one out -- `repeating-linear-gradient(red 0px, white 0px, blue 0px)` is `a solid light-purple image (equal to rgb(75%,50%,75%))` -- and Chrome renders it PURE BLUE, the last stop, while `repeating-linear-gradient(red 13px, blue 13px)` it renders as NOTHING AT ALL. `gd-average` follows the sentence and the gate pins the worked example by name. The algorithm is the trapezium rule under another name: every stop counted once for the gap on each side of it at half the weight, so the two ends count half as much as an even sampling would. AND A PERIOD OF NOTHING IS NOT A DIVISION BY NOTHING -- `the remaining color-stops equally spaced between them` makes every gap the same, the arbitrary distance cancels, and the weights are one over the number of gaps, which is what counting gaps of ONE instead of gaps of nothing comes to |
| [ ] | D406 | THE MITRE IS NOT A DIAGONAL, AND TWO OF THE FOUR BANDS ARE ENOUGH TO SAY SO | css-backgrounds-3 §4.4 calls the split at a corner the `color and style transition`, and for a corner with no radius it is the straight line from the box's OUTER corner to its INNER one -- so each band is a trapezium whose parallel edges are its own side's outer and inner edges and whose slanted ends are those transitions. WHICH MEANS THE SPLIT IS NOT A DIAGONAL: forty-five degrees is what a corner gets when the two widths are EQUAL and nothing else, and a 20px top against a 27px left is split by a line that runs 27 across for 20 down. An engine that mitred at a constant angle would be right about the common case and wrong wherever a border is thicker on one side, so the gate requires that the transition runs the two widths and that it is diagonal exactly when they match. ONLY TWO OF THE FOUR BANDS ARE IN THE PRINTED FILE: Chrome paints the top and bottom as FULL-WIDTH RECTANGLES and then covers their corners with the left and right ones, which go down last as trapezia -- and those two are enough, because the transition they name is the same line the top and bottom are cut by. AND THE FOUR BANDS TILE THE FRAME EXACTLY: twice the sum of their areas, by the shoelace formula, is twice the border box less the padding box, over four box shapes and forty frames each, which is what makes the transition a LINE rather than a seam. A side of no width has no area, and two adjoining bands share the whole of their transition -- the top band's near end and the left band's far end are the same two points |
| [ ] | D407 | WHERE A SPECIFICATION SAYS THERE IS NO CONTROL, THE GUIDANCE IS THE RULE AND THE BROWSER IS A WITNESS | css-backgrounds-3 §3.2: `there is no control over the spacing of the dots and dashes, nor over the length of the dashes. Implementations are ENCOURAGED TO CHOOSE A SPACING THAT MAKES THE CORNERS SYMMETRICAL.` So the decision is made for the sentence that follows the silence: a mark at each END of the side and the rest spread between them, which makes every corner the same whichever two sides meet there. A dash is twice the width, a dot is as wide as it is round, the gap wanted is one width, and the count is whatever fits nearest. AND THE POSITION IS COMPUTED, NOT THE GAP: what is left over after the marks rarely divides evenly, and one floored gap would leave the last mark SHORT OF THE CORNER -- exactly the asymmetry the sentence asks to avoid -- so each mark is placed, both ends are pinned, and the gaps differ by at most one unit. `double` is the one pattern with a constraint -- `the thickness of the lines is not specified, but the SUM of the lines and the space must equal border-width` -- so each line is as close to a third as a unit allows and THE REMAINDER GOES TO THE SPACE, which keeps the two lines equal; and a carved border is one band cut in half with the OUTER half taking the odd unit, so a one-unit border is a single line of the outer colour. THE CORPUS IS CORROBORATION AND NOT AUTHORITY, which is D375's rule applied to a spec that says so itself: the DASHES agree with Chrome exactly, over eight sides and 47 marks, and recording that keeps the agreement from being lost by accident. TWO THINGS ARE LOOKED AT AND NOT RECORDED -- Chrome spreads a dot run's leftover at the START rather than evenly, and gives a HAIRLINE border a gap of three where every other width gets about its own -- and neither is wrong because neither is defined |
| [ ] | D408 | A CUBIC IS NOT A QUARTER ELLIPSE, SO THE BOUND IS CHECKED AND NOT QUOTED | css-backgrounds-3 §4.2 says a corner is `a quarter of an ellipse`, and no polynomial is one. What a cubic CAN do is match the two ends and the two tangents and be wrong in between by a bounded amount, and the closest such cubic puts its control points `4/3 x (sqrt(2) - 1)` of the way along -- 0.5522847498, written at the same 65536 the sine table uses. WHAT THE APPROXIMATION COSTS IS MEASURED AND NOT QUOTED: the gate samples every arc at 65 points and asks each whether it is ON THE ELLIPSE, by the ellipse's own equation, against a bound that is THE CONSTANT'S PLUS THE UNIT'S -- about 0.00055 in that measure, which moves twice as fast as the radius, and four units over the smaller radius on top, because the control points are rounded into whole layout units and ON A ONE-PIXEL CORNER THAT ROUNDING IS THE LARGER ERROR BY FAR. Worst seen across six shapes and four corners: 0.0057, which is the one-pixel corner and not the arithmetic. AND TWO THINGS HOLD EXACTLY RATHER THAN NEARLY: the ends are on the ellipse's axes, and the tangents are axis-aligned -- the first control point shares a coordinate with the start and the second with the end -- so the curve leaves each straight edge along it and a border meets it without a kink. THE ARC RUNS CLOCKWISE in a coordinate system whose y runs down the page, which is the direction a border walks its own box in; a corner that ran the other way would reverse the winding of the path it belongs to. AND A RADIUS OF NOTHING IS A CORNER AND NOT A CURVE: both ends and both controls collapse onto the box's corner, so a caller emits the cubic without first asking whether there is one |
| [ ] | D409 | WHERE THE ALGORITHM IS A DECISION AND THE ERROR IS NOT, THE SPECIFICATION'S OWN NUMBER IS THE ORACLE | css-backgrounds-3 §6.1.2: `the exact algorithm is not defined; however the resulting shadow must approximate (WITH EACH PIXEL BEING WITHIN 5% of its expected value) the image that would be generated by applying to the shadow a Gaussian blur with a standard deviation equal to HALF the blur radius`. So no browser is asked -- a browser is a second approximation and the sentence names the first -- and the gate computes the EXACT GAUSSIAN in floating point, in the harness where determinism does not matter, over 37,008 pixels of four shapes. THREE BOXES, BECAUSE THEIR VARIANCES ADD: a box convolved with itself twice is a piecewise-quadratic bell within a few per cent of a Gaussian and costs four additions a pixel however wide, and the blur is separable so six one-dimensional passes do the work of a square kernel. AND THE WINDOW IS SOLVED FOR, NOT ROUNDED TO. The usual recipe is the SVG filter specification's `d = floor(s * 3 * sqrt(2 * pi) / 4 + 0.5)`, which matches the Gaussian's AREA and then rounds to a whole pixel -- and its variance is out by a tenth either way, nine per cent too wide at a sigma of three pixels and twelve too narrow at eight, where §6.1.2 asks for five per cent of the Gaussian itself. So the window keeps two FRACTIONAL END TAPS and the fraction is whatever makes `(2S + 2f(r+1)^2) / (2r + 1 + 2f)` equal a third of sigma squared -- a third because three passes add -- which lands the variance within 0.48% everywhere. It is solved in SIXTY-FOUR BITS, because sigma squared at the layout unit's scale is 1.6 x 10^9 for a page-sized blur before the numerator multiplies it. AND A FRACTIONAL WINDOW IS SYMMETRIC BY CONSTRUCTION, which whole-pixel boxes are not: an even box has no middle and the usual answer shifts two of them half a pixel in opposite directions, where the end taps carry that half pixel instead. THE ONE PLACE THE FIVE PER CENT IS NOT MET is a shape ONE PIXEL ACROSS blurred by less than a pixel, at its own centre: three boxes make a piecewise quadratic and a Gaussian is not one, and at the peak of a single spike they differ by 5.8% of a full channel. Recorded rather than tuned away |
| [ ] | D410 | AN ARCTANGENT IS THE SINE TABLE READ BACKWARDS, AND TWO HALF-PIXELS WERE MOST OF THE MEASUREMENT | css-images-4 §3.3: `rays are then drawn emerging from the center and pointing in all directions, with the color of each ray equal to the color of the gradient-line where they intersect it` -- so a conic gradient is an ARCTANGENT and then the same stop list every other gradient has, with a turn where a line's length would be. And the centre does not change the picture, only where it is: `since color stop positions always resolve to angles, the ONLY EFFECT of the at is a 2D TRANSLATION`, which is why the function takes an offset and not a centre. THE ARCTANGENT NEEDS NO TABLE OF ITS OWN: the cross product of a candidate angle's direction with the vector falls through zero exactly once in any half turn, so the quadrant is read off two signs and thirteen halvings settle the rest to a single unit -- in sixty-four bits, because a sine is 65536 and a page is tens of thousands of layout units across. A second table would be a second thing to get wrong and would have to agree with the first at every quarter. AND THE CENTRE HAS NO ANGLE, which is a choice: a ray needs a direction and every one of them starts there, and the alternative is a pixel of a gradient left undefined. THE CORPUS IS DRAWN, because PDF has no conic shading and Chrome writes a PostScript function -- and TWO HALF-PIXELS had to be found before the numbers meant anything, each worth about half a degree where the measurement resolves about one: the angle recorded must be the SAMPLED PIXEL'S OWN, computed back from its integer coordinates rather than the angle aimed for, and A PIXEL'S CENTRE IS HALF A PIXEL PAST ITS INDEX, while the gradient's centre is a POINT on the grid. With both, all sixteen sector boundaries across eight gradients bracket the angle the module puts them at |
| [ ] | D411 | A TRANSITION HINT IS RECORDED IN THE COLOUR AND NOT IN THE GEOMETRY, AND THE POWER UNDER IT NEEDS NO TABLE | css-images-3 §3.4.2 turns a lone `<percentage>` between two stops into a curve: `C = P^(log_H(.5))`, where H is the hint. THE ORACLE IS THE PDF'S OWN FUNCTION OBJECT. A hinted gradient prints as a type-3 STITCHING function -- the pieces are straight, the `/Bounds` say where each begins -- so with pure red at one stop and pure blue at the other, THE BLUE COMPONENT OF A PIECE'S ENDPOINT IS THE WEIGHTING ITSELF, and nine points of each curve are read out of the file with nothing rendered and nothing sampled. Eight curves, seventy-two points, worst 14 in 65536 -- a five-thousandth of the way between two colours. THE ONE VALUE EVERY ROW CONFIRMS IS THE HINT'S OWN: the weighting there is 32768 in all eight, which is the whole of what §3.4.2 says a hint means and the only number the arithmetic has to reach exactly. AND THE MIDPOINT CASE IS DROPPED FROM THE CORPUS because Chrome writes a single exponential rather than a stitched curve there -- which is the specification's own note, `the above interpolation algorithm happens to produce the ordinary linear interpolation` -- so the gate checks it against the straight line instead, where a browser has nothing to say. `nome.pow` is a NEW MODULE at 65536, the scale `nome.trig` already writes fractions at, so a caller mixing them needs no conversion, and NEITHER HALF USES A TABLE: the logarithm comes out a bit at a time by squaring (square it; if the square reached two the next bit is one and the square is halved -- sixteen squarings, sixteen bits, one multiply and one comparison each), and the exponential is a product of roots of two made on the way, each the square root of the one before, so there is no second table to keep in step with the first. TWO ORDERINGS WERE WRONG BEFORE THEY WERE RIGHT: the root chain starts at sqrt(1/2) and is rooted AFTER each multiply, and the whole halvings are applied LAST, after the fractional product -- a value shifted down first has lost the bits the multiplications would have used, which was worth a quarter at its worst. `bb pow` measures all of it against `math` over its whole range rather than against a corpus, because the answer wanted is every answer: the logarithm within 0.000024 of one, the exponential within 0.000238, the power within 0.000301. TWENTY-FOUR MUTATIONS AND THREE SURVIVORS, ALL THREE RECORDED RATHER THAN ENGINEERED AWAY. Two are guards the arithmetic below already satisfies -- an exponential of a positive argument comes out at one anyway, because every bit of the fraction is then negative and no root is applied, and a base of one comes out at one anyway, because its logarithm is nothing -- and they stay because they state the domain, and because removing them would rest on four languages agreeing about the remainder of a negative number. The third is the ROUNDING of the final halving, worth at most one unit in 65536 where the root chain's own error is fifteen times that: a bias law was added to look for it (a division that truncates loses half a unit every time rather than half the time) and could not separate the two, which is the finding rather than a gap. TWO MUTATIONS DID FIND A HOLE IN THE GATE AND ONE FOUND DEAD CODE: the sweep for a very small exponential stopped one halving short of where 2^n leaves an i32, and no case put a hint AND a position at the same end -- which is the one place gd-hint's rules disagree, since a stop's own position keeps the stop's own colour whatever a hint sitting on it asked for. The dead code was a second guard on the logarithm's sign, unreachable because the hint guards above it already hold the hint between nothing and one |
| [ ] | D412 | §4.4 SAYS THE TRANSITION IS UNDEFINED, SO THERE IS NO CORPUS AND THE CHOICE IS RECORDED INSTEAD | css-backgrounds-3 §4.4 ends `however it is not defined what these transitions look like or what function maps from this ratio to a point on the curve`. D375's rule applies at full strength: a corpus whose authority is another implementation cannot settle undefined behaviour, and writing Chrome's answer down as an expectation would record a coin toss as a rule. So `bd-turn` is gated ENTIRELY BY LAWS -- the rest of `bb border` is measured against Chrome's printed bands, and this one function inside it is the only part of P5.8 with no browser anywhere in its test. AND THE ROADMAP AND README WERE BOTH QUOTING A SENTENCE THAT IS NOT IN THE SPECIFICATION: `at an angle proportional to the ratio of the border widths` appears nowhere in the vendored text, which says `a point along the curve that is a continuous monotonic function of the ratio of the border widths` and then says that function is undefined. The paraphrase had turned the undefined part into the defined part, and it had been sitting in the roadmap as the description of the work; both are corrected. WHAT IS ACTUALLY DECIDED IS THREE THINGS and all three are gated: the REGION (`the smallest rectangle that contains both border radii as well as the center of the inner curve`), which comes out as TWO MAXIMA AND NOT FOUR CASES -- the inner curve's centre is the outer curve's centre, which is the radii rectangle's far corner, unless a radius is no larger than the width beside it, when there is no inner curve and the point is the padding edge's own corner, and a radius larger than its width is already its own maximum, so the maximum covers the specification's case D without a branch; the ZERO-WIDTH SENTENCE (`if one of these borders is zero-width, then the other border takes up the entire transitional area`), which is the one value §4.4 names and is therefore checked exactly; and that the point is ON THE CURVE and CONTINUOUS AND MONOTONIC in the ratio. THE FUNCTION CHOSEN is the quarter turn shared between the two widths, measured from the arc's end on the left or right edge -- so a left border twice the thickness of the top one takes two thirds of the corner. It is chosen because the zero-width sentence then COSTS NOTHING: at a width of nothing the angle is an end of the arc and the other border has all of it, with no case written for it. And a corner with no radii comes out as its own outer corner, which is where `bd-side`'s straight transition already starts, so the round corner and the square one MEET rather than merely agreeing. A TOLERANCE STATED AS A PROPORTION WAS WRONG: the first ellipse check allowed a hundredth of the radius and a one-pixel corner failed it, because the sine table is interpolated and each part is rounded to the layout unit -- the error is a fixed SIZE however small the corner is, so the bound is in layout units (0.64 of one, a hundredth of a pixel, over 17280 transitions) |
| [ ] | D413 | A 2D TRANSFORM IS THE SAME SIX NUMBERS PDF ALREADY WANTS, AND WHAT IS MEASURED IS WHERE THE CORNERS WENT | css-transforms-1 §14 writes every function as a four-by-four matrix and a 2D transform fills six of the cells: `x' = a x + c y + e`, `y' = b x + d y + f`. THOSE ARE PDF'S `cm` IN PDF'S ORDER, and CSS's own `matrix()` in CSS's. PDF multiplies a ROW vector on the left and CSS a COLUMN vector on the right, which sounds like the opposite convention and is not -- the two disagreements cancel -- so the writer needs no conversion and the module needs no second representation. TWO SCALES IN ONE TAPE: `a` through `d` are ratios at 65536 like every other fraction here, `e` and `f` are distances in layout units like every other distance, because a translation carried in fractions of a pixel either loses the sub-unit or overflows a page. The asymmetry surfaces in exactly one place, the compose, where the ratios come down by 65536 and the distances come down by 65536 AND THEN ADD the second matrix's own distance, which does not. THE CORPUS RECORDS CORNERS AND NOT MATRICES, because §3's model is a statement about points (`post-multiply the transformation matrix TM of the element by p local`) and how a browser factored the matrix on the way is its own business -- which is just as well, since CHROME PUTS A SCALED BOX IN A FORM XOBJECT whose own `/Matrix` carries the scaling while it draws every other transform inline under a `cm`. Every scale() case read as nothing filled until the reader followed `Do`; recording corners made that a detail of the reader rather than a difference in the answer. AND THE CORPUS IS ITS OWN SOURCE OF TRUTH: each case is a list of operations in nome's units and THE CSS IS DERIVED FROM THEM, so the two halves cannot drift, with one deliberate override for the case that asks what a percentage resolves against -- a question about used values rather than about matrices. ROUNDING BY ADDING A HALF AND TRUNCATING IS WRONG FOR NEGATIVES and the identity law is what caught it: `(v + 32768) / 65536` rounds up for a positive number and up TOWARDS ZERO for a negative one, so the identity matrix moved -1 to 0 and a box straddling the origin came back a unit narrower on one side. It is folded through the sign first now, half away from zero, matching `nome.lu`'s own `round-div` so the engine leans one way everywhere -- and fixing it tightened the agreement with Chrome from three layout units to one. AND THE HALF-FIXED VERSION SURVIVED EVERY TOLERANCE, because every bound here is wider than the unit it loses; what catches it is a LAW, that a linear map has no preferred side, so a matrix with no translation takes -p exactly where it takes p and back again. An arithmetic leaning one way for positives and another for negatives would quietly make a rotated box a unit wider on one side of the origin than the other. THE SANDWICH IS COMPUTED DIRECTLY: §3's transform-origin is three matrices, but where the origin sits cannot change what a matrix does to a DIRECTION, so `a` through `d` come through untouched and only `e` and `f` are recomputed -- composing three full matrices would give the same six numbers through twelve multiplications known in advance to cancel, and would need two scratch tapes. A TANGENT WENT INTO `nome.trig` and its laws into `bb transform`, because §14's skew is its only caller and a law is worth more beside the thing that depends on it; its tolerance is RELATIVE, because a tangent has no bound and a thousandth of one near the quarter turn is not the same question as a thousandth at forty-five degrees |
| [ ] | D414 | WHETHER A 3D TRANSFORM FLATTENS IS A TWO-CELL TEST, AND THE IDENTITY GATE CAUGHT AN ALIASING RUST WOULD NOT TAKE | css-transforms-2 §4.1: a print backend has no third dimension, so every 3D transform has to come back down to the six numbers a page can carry -- and the question is WHEN IT CAN. Content sits on the z=0 plane, so a point's w is `m14 x + m24 y + m44`; unless the first two cells are nothing, w DEPENDS ON WHERE THE POINT IS and the division that follows is not linear. That is precisely when a rectangle stops being a parallelogram, and it is precisely when Chrome stops printing a `cm` and prints A FOUR-SIDED PATH instead -- because the matrix that would hold it does not exist. Everything without a perspective flattens, the z column never reaching w: `rotateY(50deg)` prints as an ordinary `cm` whose x scale is the cosine, and `translateZ(60px)` prints as the identity, because depth alone does nothing with no perspective to see it. AND A PERSPECTIVE ONLY BITES IN ONE ORDER: CSS's `perspective(500px) rotateY(40deg)` means the ROTATION reaches the point first, so the perspective sees content already lifted off the plane; composed the other way every point still has w of one and the map stays a parallelogram, which is §11's `points on the z=0 plane are unchanged`. The first version of that law had the order backwards and the module was right. THREE SCALES IN ONE TAPE: the 3x3 block is ratios at 65536, the translation row is distances in layout units, and the fourth column is RECIPROCAL lengths at 65536 SQUARED -- a perspective of 500px is 1/32000 per layout unit, which rounds to nothing at 65536 and would make five hundred pixels and a thousand the same scene. Each is `65536 times the number in its own unit`, so every cell of a product comes back down by 65536 and the compose is one line rather than four cases. THE ORIGIN SANDWICH CANNOT BE SHORTENED IN 3D, unlike the 2D one (D413): with a perspective the two translations reach the fourth column too, so where the origin sits DOES change what the map does to a direction -- which is why a perspective rotation about the middle of a box looks different from one about its edge rather than merely moved. AND THE IDENTITY GATE EARNED ITS KEEP. Writing that sandwich produced a compose that cleared its output before reading its inputs, wrong the moment it composed a matrix with itself; the fix was a scratch tape so a caller could pass one tape as both source and destination -- and RUST REFUSED THE GENERATED CODE, because handing one object out as `&mut` and `&` at once is what its borrow checker exists to stop. Go, Java and C# had all accepted it. So `tf-then3` takes three tapes and may not write over either source, which is a rule about the LANGUAGES and not about the arithmetic -- and it removes the class of bug the first version had, since there is no aliasing case left to get wrong |
| [ ] | D415 | JAVA NEEDS AN `L` ON A LITERAL PAST WHAT AN INT HOLDS -- fixed in kin, not worked around here | Four targets, four rules about the digits of an integer literal, and only one needs anything added. Rust infers a literal's type from where it is used, Go's untyped constants convert on assignment, and C# takes the first type in its own list that fits -- so all three take the digits as written. JAVA DOES NOT: an integer literal is an `int` unless it carries an `L`, and one that does not fit is a compile error AT THE DIGITS, `integer number too large`, whatever it was about to be cast to. It surfaced on `nome.transform`'s fourth-column scale of 65536 squared (D414), which three targets compiled and the fourth refused. THE IDENTITY GATE IS WHAT NOTICED, because it is the only place all four languages are built from one source -- a Java arm developed on its own would have hit this the first time anyone wrote a large constant, and one that was never built would not have hit it at all. Fixed in kin `13ae617` with `test/literals.clj`, which pins the suffix per target and pins it NEGATIVELY for the ones that need nothing (a spelling invented for a target that did not ask for one is a spelling kin made up) and for a literal that an int DOES hold, since noise in generated code is indistinguishable from meaning. Same reasoning as D47 |
| [ ] | D416 | A CLIP IS A PATH AND THE PRINTED FILE HAS IT, AND THE SHAPES ARE NOT NEW ARITHMETIC | css-masking-1 §5.1's `clip-path` takes a `<basic-shape>`, and css-shapes-1 §3.1 defines the two curved ones BY POINTING AT css-images-3's `<radial-size>` -- which is the ending shape a radial gradient already has. So `gd-radial` answers `circle()` and `ellipse()`, and `closest-side` has ONE MEANING IN THIS ENGINE AND ONE PLACE IT IS COMPUTED rather than two that have to agree; `inset()`'s corners are `border-radius` values, so they are `nome.radius`'s. Three things were actually new. THE REFERENCE BOX, which is the border box grown by the margin or shrunk by the border and padding, and is floored at nothing rather than allowed to go negative -- a padding box inside a border thicker than the box is empty, and an empty rectangle is still somewhere. THE DIRECTION-AGNOSTIC SIZE, which is what a percentage radius on a `circle()` is a percentage of: `the length of the diagonal of the box, divided by sqrt(2)`, which the specification calls `a method of averaging the width and height of a box ... when a percentage of a box's size is desired but the context doesn't specifically favor the width or the height`. For a square box it is the side itself, which is what makes it the right average and not a compromise between two wrong answers -- and `ellipse()` does not need it, because only `circle()` has one radius serving two directions. AND THE OVER-CONSTRAINED INSET, which is EMPTY AND NOT MERELY SMALLER: §4.5's rule scales both insets by the same factor until they fit EXACTLY, and two insets that fit exactly MEET, so `inset(75% 0 50% 0)` spans from 60% to 60%. Chrome paints nothing at all for those, so the two cases that exercise it are RECORDED AS DROPPED rather than as expectations -- there is no geometry in the file to compare against -- and the collapse is checked as a law instead. THE MUTATION PASS PROVED THAT NECESSARY: four of eighteen survived the corpus and ALL FOUR WERE IN THE REGION NO BROWSER'S FILE CAN REACH -- the collapse, the proportionality, the boundary where the two branches meet, and a reference box shrunk past nothing. The sharpest law is the ratio: the specification turns `inset(75% 0 50% 0)` into `inset(60% 0 40% 0)`, and 60:40 IS 75:50, so where the insets meet keeps their shares. AND ONE MUTATION IS EQUIVALENT AND PROVED SO: turning the `<=` at the boundary into a `<` cannot be observed, because at `sum == size` the fitting branch gives `(near, 0)` and the reduction gives `(near * size / size, 0)`, which is the same pair -- the rule is continuous there, which is what makes the boundary a boundary rather than a step. THE ORACLE IS EXACT: a clip prints as `W n`, so a polygon is compared point for point, and the curved shapes, which Chrome flattens into dozens of cubics, are asked whether every ENDPOINT lies on the shape -- which pins the centre and the radii without either side agreeing about how an arc is drawn, and which is why the control points are neither recorded nor used. AND CHROME IMPLEMENTS THE OLDER GRAMMAR FOR TWO-KEYWORD RADII: `ellipse(closest-side farthest-side)` is not what `<radial-size>` allows, which takes one extent keyword or two lengths, but Chrome accepts it from css-shapes-1's former `<shape-radius>{2}` and draws a real ellipse. That is recorded rather than argued with, and it needed nothing new -- a two-keyword size is two sizes, and `gd-radial` already answers one axis at a time |
| [ ] | D417 | A COLOUR FILTER IS ONE AFFINE MAP, THE ORACLE IS THE BITMAP CHROME IS FORCED TO MAKE, AND THE SPECIFICATION CONTRADICTS ITSELF WHERE NOBODY CAN SEE | filter-effects-1 §13.1 gives each CSS filter function a `filter primitive representation`, and all but two come out as FOUR ROWS OF FIVE with the fifth column an offset -- including the four that arrive as an `feComponentTransfer`, once read: `invert(k)` is a two-entry table, which for two entries is `v0 + C (v1 - v0)`, so a slope of `1 - 2k` and an offset of `k`, and at a half the slope is ZERO and every channel comes out grey; `opacity` is the same shape on alpha alone; `brightness` is a slope; `contrast` is a slope through the half-way grey, which is what makes `contrast(0)` grey rather than black. `blur()` and `drop-shadow()` are the two that are not affine, and they are `nome.blur`'s and `nome.shadow`'s already -- so one module holds the rest rather than eight holding one function each. A FILTER MAKES CHROME RASTERISE, EVERY ONE OF THEM, and for once that is what is wanted: a filtered element has NO GEOMETRY LEFT, so there is nothing else to compare, but a solid box through a colour filter is a SOLID BITMAP and one pixel of it is the filtered colour EXACTLY -- no sampling, no averaging, eight bits a channel. IN sRGB AND NOT IN LINEAR LIGHT: `grayscale(0.5)` of rgb(200, 80, 40) is rgb(151, 91, 71), which is the matrix applied to the BYTES; linearising first would be wrong by about twenty in every channel. AND THE SPECIFICATION GIVES TWO SETS OF LUMINANCE COEFFICIENTS THAT DISAGREE: §13.1.1 writes `grayscale` with 0.2126, 0.7152 and 0.0722, while §8's `feColorMatrix type="saturate"` -- which §13.1.3 says `grayscale` IS -- writes 0.213, 0.715 and 0.072, and a note in the same document says the precision `increased in comparison to previous specification texts`. THE CORPUS CANNOT SETTLE IT: the two differ by six hundredths of a byte and eight bits cannot hold the difference, so every colour in the file gives the same answer either way. D375 applies, the more precise pair is used for BOTH, and the side benefit is that `grayscale(1)` and `saturate(0)` become the same function at their ends -- which is what a reader expects them to be, and which lets `grayscale` be a CALL to `saturate` rather than a second copy of nine constants. A MUTATION DEMONSTRATES IT RATHER THAN THE ARGUMENT ASSERTING IT: substituting the coarser pair survives all 296 cases, so it is recorded as equivalent FOR THIS CORPUS -- not equivalent in arithmetic, but indistinguishable in eight bits, which is all any browser's file can hold. The other survivor of twenty was a real gap and is now a law: no case uses an amount over 100%, because a browser given 150% and one given 100% paint THE SAME PIXEL, so §13.1's `UAs must clamp the values to 1` is held by a law -- in both directions, since `brightness`, `contrast` and `saturate` are explicitly NOT clamped and a clamp there would be a quiet ceiling on what an author asked for. AND THE CLAMP IS PER FILTER AND NOT PER LIST, because each function is its own primitive and a primitive's result is a colour: `brightness(2) brightness(0.5)` is NOT the identity on anything that clipped in between. That is why there is no compose in this module -- multiplying two matrices would leave the clamp out, which is a different answer and a tempting one |
| [ ] | D418 | A PREFIX THAT MEANS TWO THINGS IS WORSE THAN AN AWKWARD ONE: `nome.pow` gives `pw-` back to `nome.pdfwrite` | Every module here takes a two-letter prefix from its own name -- `gd-` gradient, `rd-` radius, `tg-` trig, `cp-` clip, `fl-` filter -- and `pow` and `pdfwrite` abbreviate to the same two letters. D411 introduced `pw-log2` and `pw-exp2` beside a `pw-int` and a `pw-octal` that had been there far longer. NOTHING IN THE LANGUAGES MINDED, which is the whole reason it went unnoticed: the two namespaces never meet, all four arms compiled, every gate passed, and the identity gate's answer is unchanged by the rename because the arithmetic never moved. The cost is entirely to a READER, who sees two prefixes that look like one module and has no way to tell from the name which is which. So `nome.pow` becomes `po-`, the older and far larger module keeping the letters it had first, and the module says so at the top rather than leaving the next person to wonder why the obvious abbreviation was passed over. FIXED WHILE IT WAS CHEAP: pow is two commits old and used in one place, so the rename touched four files; a convention is only worth having if it is repaired when it breaks, and the repair gets dearer every time something else calls in |
| [ ] | D419 | A LINK FOLLOWS THE FRAGMENTS, NOT THE LINES AND NOT THE SOURCE, AND A DESTINATION NEEDS BOTH HALVES | ISO 32000-1 §12.5: a `/Link` has a `/Rect` and either an `/A` action or a `/Dest`, and NOTHING ABOUT IT REACHES A CONTENT STREAM -- so it is the one part of a page whose test has nothing to do with what the page looks like, and the corpus is numbers a reader takes out of the file whole rather than measurements of something drawn. ONE LINK IS SEVERAL ANNOTATIONS, and the corpus says so twice. An `<a>` spanning four lines prints as FOUR, which is the expected half. An `<a>` that does not wrap at all but contains a `<b>` prints as THREE, ALL ON ONE LINE, AND THEY TOUCH EXACTLY -- so the rule is not `one per line`, it is ONE PER FRAGMENT, and a nested element splits the fragment without any wrapping. What gets a rectangle is what LAYOUT produced and not what the source said, which is why the module takes fragments rather than an element and why it MERGES NOTHING: two fragments that abut are still two annotations, merging them would be a guess about what the author meant, and an annotation costs a reader nothing. AND A DESTINATION NEEDS THE SAME DOCUMENT *AND* SOMEWHERE TO LAND, which two corpus cases show by each having only one half: `href=""` resolves to the document's own address -- the same document -- and Chrome writes a URI ACTION, because there is no fragment to go to and following it means loading the page again from the top, which is not what a destination does; and a fragment on ANOTHER document stays a URI with the fragment on the end. THE FLIP IS THE WHOLE OF THE ARITHMETIC: everything else in the engine counts y down from the page top because CSS does, and a PDF counts up from the bottom. It lives in one place so the writer never does it a second time and differently -- and THE GATE IS BUILT TO EXERCISE IT: the corpus holds every rectangle in nome's frame because the reader flipped it on the way in, and the gate flips back on the way out, so the comparison happens in the file's own frame. Comparing the file's numbers directly would have tested nothing. AND THE DOCUMENT'S OWN URL IS NOT IN THE COMMITTED FILE: `href=""` resolves to wherever the page was written, a temporary directory here and somewhere else on the next machine, so the case records `<document>` -- what matters is that it is an ACTION and not a destination, and that survives the substitution. AND ONE MUTATION STAYS ALIVE ON PURPOSE: swapping the values of the two target constants is invisible to every law, because every law names them symbolically -- which is right, since their numeric values are an arbitrary internal choice that nothing outside the module reads as numbers, and asserting `dest is one` would freeze a decision into the gate rather than record a fact. What they promise is that THE TWO KINDS ARE TWO, and that is what is asserted |
| [ ] | D420 | `/Count` IS NOT A COUNT OF CHILDREN, AND SIBLINGS SHARE A PARENT AND NOT A LEVEL | Two specifications meet in `nome.bookmark` and neither is enough alone: css-content-3 §3 says what an author writes (`bookmark-level`, an integer from one, and `bookmark-state`), ISO 32000-1 §12.3.3 says what a file holds (a tree chained by `/Prev` and `/Next`, reached through `/First` and `/Last`, each item with a `/Count`). THE INPUT IS FLAT AND THE OUTPUT IS A TREE and the whole module is that conversion. THERE IS NO CORPUS AND THERE WILL NOT BE ONE -- nothing that prints implements `bookmark-*`, so Chrome has no opinion to record. That makes this a law gate like `bd-turn`'s (D412) for a DIFFERENT reason: there the specification declined to define the answer, here no implementation offers one. What keeps it from being circular is that the harness computes every answer A SECOND WAY -- the module walks runs forward, because the input is in document order and everything under an item is contiguous; the check recurses over a tree it builds itself from the wording -- and two readings of the same two documents have to meet on thirteen shapes. `/Count` IS NOT A COUNT OF CHILDREN: §12.3.3's recursion enters only those children `whose Count is positive and non-zero`, so a CLOSED child is added as ONE, being visible itself, and its own descendants are not. An implementation that counted all descendants is right only for a fully open tree, which is the case nobody tests. A closed item's own Count is the NEGATIVE OF THE SAME NUMBER, so the arithmetic is done once and the sign put on after. AND ZERO MEANS `NO DESCENDANTS` AND NOTHING ELSE, which is what lets it be the sentinel for `omit the entry`: Table 153 requires the entry only `if the item has any descendants`, and no item with them can count zero, since an open one has at least its immediate children. SIBLINGS SHARE A PARENT, NOT A LEVEL, and this is the bug the gate caught: `1 3 3 2` gives the level-one item THREE children, at levels three, three and TWO, because each has it as its nearest earlier lower neighbour -- a search for the nearest item at the SAME level finds two and silently drops the third, and the `/Next` chain then visits two children of a parent that has three. Three of the thirteen shapes caught it. A LEVEL THAT SKIPS IS NESTING AND NOT AN ERROR: an `h3` after an `h1` is the `h1`'s child and the tree has two levels while the numbers say one and three, rather than inventing an empty item that no element asked for and that has nowhere to point -- stated as a law by requiring that shifting or stretching every level gives THE SAME TREE. AND THE IDENTITY GATE CAUGHT A RUST-ONLY CONSTRAINT AGAIN (D414 was the first): two calls that each read the same tape cannot appear in one expression, because kin hands a Cells over as a mutable borrow -- Go, Java and C# all took it, and the run's end is taken into a local first. AND ONE MUTATION EXPOSED A FLAW IN THE METHOD RATHER THAN IN THE CODE: taking one off the step that skips a closed run makes the walk fail to advance, so the gate LOOPS FOREVER -- and the driver, which had no timeout, treated the killed process's non-zero exit as `the gate caught it`. A GATE THAT HANGS HAS NOT FAILED, IT HAS STOPPED ANSWERING, and only a clock can tell the difference; thirteen earlier passes were safe only because no mutation happened to loop. Every driver now has a timeout and reports `HUNG -- not a catch`, and the property underneath is a law: a run's end is STRICTLY past the item whose run it is, which the module has by construction and the gate now says rather than trusts |
| [ ] | D421 | THE STRUCTURE VOCABULARY IS NORMATIVE AND THE MAPPING IS NOT, AND CHROME'S STRUCTURE TREE IS ITS ACCESSIBILITY TREE | ISO 32000-1 §14.8.4 says a conforming type is `one of the standard structure type names ... [or] an arbitrary name that shall be mapped to one of the standard names by the document's role map`. So the ENUMERATION is transcribed from the specification's tables and gated -- every type has a name, no two share a number, nothing outside it is standard -- and THE MAPPING IS NOME'S DECISION, because nothing in ISO 32000-1 says what an `<article>` becomes: it has never heard of HTML. Each choice is argued from what HTML says the element MEANS, beside the code that makes it. AND CHROME IS NOT EVIDENCE FOR IT. Its structure tree is built from its ACCESSIBILITY tree and applies heuristics no specification states: a two-by-two table with no `th` in it gets NO `Table` ELEMENT AT ALL, because Chrome has decided it is a layout table -- add one `th`, or `role=table`, and the whole tree appears. That is a judgement about what an author meant, and D375 is the rule: a corpus whose authority is another implementation cannot settle what that implementation is GUESSING at. So `test/roles/types.txt` is corroboration where the two agree (21 of 44) and a RECORD OF DIVERGENCE where they do not (23), counted by the gate so that a change in either engine shows up rather than passing quietly. THE DIVERGENCES ARE ARGUED, NOT TOLERATED: tables vanish under Chrome's heuristic and nome tags every table, because HTML says `<table>` is tabular data and an engine that guesses wrong drops a real table out of the tree with no way for the reader to know it was there; `thead` and `tfoot` produce nothing for Chrome though §14.8.4 has `THead` and `TFoot` for exactly that; `section`, `nav`, `header`, `footer` and `main` get nothing, losing the grouping a reader navigates by, and nome gives each `Sect`, which §14.8.4 calls `a container for grouping related content elements`; and `Strong`, `Em` and `Aside` ARE PDF 2.0 TYPES that ISO 32000-1 does not have, which Chrome emits with no `/RoleMap` -- nome uses `Span`, since inventing them would need a role map entry for a distinction a reader of this file cannot act on. AND SOME ELEMENTS CANNOT BE ASKED ABOUT: this keys on `nome.tags`, which interns what TREE CONSTRUCTION needs, so `<q>` and `<dfn>` arrive as the custom-element id and are indistinguishable from `<my-widget>` -- §14.8.4's `Quote` is in the enumeration and unreachable, recorded rather than fixed by widening a table whose meaning is `what the parser cares about`. AND THE CORROBORATION HAS A LIMIT THE MUTATIONS FOUND: it asks whether Chrome's path CONTAINS the type nome gives, which cannot attribute a type to a particular element -- a case nesting two elements has both their types in the path, so `figcaption` answering `Figure` still `agreed`. The answer was ANOTHER LAW rather than a cleverer comparison, and two more survivors became laws beside it: the document element is the only one answering `Document`, and an `<hr>` produces nothing, which the corpus cannot corroborate at all because a page holding only one has no structure tree |
| [ ] | D422 | SPEC §7 SAID FLOATS WERE UNAVOIDABLE FOR TRANSFORMS AND GRADIENTS. THEY WERE NOT, AND §7.1 NOW SAYS HOW | The determinism section listed `transforms, gradient interpolation, colour conversion` as places where a float could not be avoided, and promised that their evaluation order and rounding would be specified. P5.8 and P5.9 built all three IN INTEGERS: `nome.trig` (a generated sine table and an arctangent by bisection), `nome.pow` (a logarithm by squaring and an exponential from roots of two made on the way, with NO table at all), `nome.transform`, `nome.gradient` and `nome.filter` -- and `bb check` proves the four languages give ONE ANSWER. So the sentence was not merely unfulfilled, it was FALSE ABOUT THIS ENGINE, and leaving it would licence a contributor to reach for a float in exactly the places that have been shown not to need one. §7.1 replaces it with the rule the work actually established: fixed point at a scale the module states; integer operations only, with every intermediate that can exceed an i32 taken in an i64; a table that is GENERATED AND COMMITTED or no table at all; rounding HALF AWAY FROM ZERO everywhere, which is not cosmetic -- rounding that truncates on one side of zero and rounds on the other makes a linear map treat the two sides of the origin differently, and `nome.transform`'s gate holds that as a law; and ACCURACY MEASURED rather than asserted, each gate stating its own worst error against a reference computed in floating point IN THE HARNESS, which is allowed precisely because the harness is not the engine. WHAT IT BUYS IS THE IDENTITY GATE: a float anywhere in the chain would make the four arms' agreement a matter of luck on each platform's libm, and the gate would have to be loosened to a tolerance -- at which point it stops proving the thing it exists to prove. AND IT UNBLOCKS P2.11's MATH FUNCTIONS, which that item had deferred on the grounds that they were `not integer work` |
| [ ] | D423 | A QUARTER TURN AND A REFLECTION SEPARATE A PAINTER'S ANGLE FROM A MATHEMATICIAN'S, AND EXTENDING AN EXPONENTIAL THE OBVIOUS WAY THROWS ITS PRECISION AWAY | CSS Values 4 §10.4 and §10.5's math functions turned out to be COMPOSITION of what P5.8 and P5.9 had already built, which is what D422 predicted. Two things had to be got right and neither was obvious. FIRST, THE ANGLE CONVENTION. `nome.trig`'s `tg-atan2` answers the angle measured CLOCKWISE FROM NORTH in a frame whose y runs DOWN the page -- what a conic gradient and a border corner want -- and mathematics measures COUNTERCLOCKWISE FROM THE X AXIS with y up, which is what `atan2()` must answer. A direction (x, y) in the second frame is (x, -y) in the first, and an angle `a` clockwise from north is a quarter turn LESS `a` counterclockwise from the x axis: both halves are needed. The first draft had only the reflection and EVERY INVERSE FUNCTION CAME OUT EXACTLY A QUARTER TURN WRONG -- asin, acos, atan and atan2 failing together, which is what a shared boundary looks like when it breaks. SECOND, THE EXPONENTIAL. `po-exp2` answers only for a negative argument, because a colour weighting never needed more, and the obvious extension is to invert it -- but `exp(8)` then means taking the reciprocal of 0.000335, which is 22 AT THIS SCALE, and 22 is two per cent wrong before it is inverted. The gate measured exactly that. Splitting the whole part off first fixes it: `2^v` is `2^n` times `2^f`, and `2^f` is the reciprocal of `po-exp2(-f)`, which lies between a half and one -- between 32768 and 65536, where a reciprocal keeps every bit it started with -- and the doubling that follows is exact. `exp` and `pow` went from 0.02 to 0.00025. AND `tan()`'s ERROR IS THE ANGLE UNIT AND NOT THE TANGENT: `nome.trig` holds its own to 0.00067 of itself, and the 0.00368 here is the boundary, since a radian rounded to a 64th of a degree moves by up to 0.00027 and near 1.5 radians a tangent's slope is about 186. A tighter bound would be a bound on the UNIT, so the round trip is held separately instead: a radian survives the trip to 64ths of a degree and back within 0.00044, which is two roundings, and every trigonometric result inherits it. AND SPEC §7.1's ROUNDING RULE EARNED ITS PLACE IMMEDIATELY: two commits after D422 wrote `half away from zero` into the specification, this module broke it -- `mt-to-radians` added half the divisor and truncated, which rounds half UP, so a quarter turn came out at 102942 radian-units and a NEGATIVE quarter turn at 102941, one apart. NO ACCURACY SWEEP COULD SEE THAT: a single unit is far below every tolerance in the gate. What found it was a LAW -- that `asin` outside its domain gives the two ends of the range, which are supposed to be each other's negation -- and folding the sign first improved the radian round trip from 0.00044 to 0.00015, a third of what it was. A rule that is easy to violate without any measurement noticing is exactly the kind worth writing down |
| [ ] | D424 | A DEFERRAL THAT RECORDS A COUNT CANNOT BE AUDITED, AND COLOR 4's WIDER `hsl()` IS CONDITIONAL ON THE SEPARATOR | `test/color4`'s extractor sorts every WPT row into scored or deferred, and until now a deferral recorded only HOW MANY rows it swallowed. The roadmap said of Color 4's wider `hsl()` that `nothing in the corpus reaches either yet` -- while the extractor was quietly counting SIX ROWS THAT DID, and there was no way to see them without editing the script. A count is not evidence: it cannot be checked against the claim it supports. The extractor records the rows now, and the harness reads them. THE WIDENING ITSELF IS CONDITIONAL ON THE SEPARATOR, which is the part that is easy to get wrong and the reason this was worth doing carefully: Color 4 gives the two forms DIFFERENT GRAMMARS on purpose. The legacy `hsl(H, S%, L%, A?)` keeps Color 3's, where `hsl(0, 0, 0)` is INVALID; the modern `hsl(H S L / A)` reads `<percentage> | <number> | none` for each, so `hsl(60 100 37.5)` is a saturation of one and a lightness of three eighths. THE SAME CORPUS PROVES BOTH HALVES -- it holds rows where a comma with bare numbers is refused and rows where a space with bare numbers is accepted -- so a widening that ignored the separator would have had to fail one set to pass the other. `hwb()` had already taken the same widening and needed nothing. AND THE OTHER HALF IS NOW STATED AS A CLAIM RATHER THAN A REASON: `rgb()` mixing numbers and percentages is still unreached by the corpus, which is recorded as an unverified claim instead of as grounds for deferring |
| [ ] | D425 | A TABLE EXTRACTED FROM A SPECIFICATION IS ITS OWN CORPUS, AND `WRITTEN AND UNCHECKED` IS WHAT HAPPENS WHILE NOBODY LOOKS | The roadmap asked for HTML's quirks-mode identifier list in a line that said it was `unwritten rather than written and unchecked`. By the time anyone looked it was WRITTEN AND UNCHECKED: `tagnames.py` extracts all 63 rows from the spec's own text into `kin/tags.kin`, `tree.kin` calls `doctype-mode`, and nothing tested it. AND THE OBVIOUS CORPUS CANNOT HELP -- html5lib's format records the resulting TREE and not the MODE, so a document that reaches the table proves nothing about what it answered; the corpus does contain `<!DOCTYPE html PUBLIC "html">`, whose identifier is on the exact-match quirks list, and scores it without ever asking. THE TABLE IS ITS OWN CORPUS. Every row's bytes are reachable through the generated arrays, so the gate rebuilds each identifier from the table and asks whether `doctype-mode` agrees with the row's own declared kind. A hand-written fixture would have been a second copy of the spec's list, and TWO COPIES OF A LIST IS ONE COPY AND ONE LIABILITY -- this way the code is tested against the data rather than against a transcription, and a row added by a future extraction is tested the moment it appears. WHAT IS CHECKED IS WHAT IS EASY TO GET WRONG: a prefix row still answers with text appended and an exact row stops; a row ONE BYTE SHORT stops answering unless it NESTS inside another row, which several of the spec's do -- `-//IETF//DTD HTML 2.0//` sits inside `-//IETF//DTD HTML 2.0 Level 1//` -- so a prefix test cannot be matching on length; the comparison folds ASCII case, the table holding its own side lowercased; the two `HTML 4.01` rows answer FULL quirks with no system identifier and LIMITED quirks with one, which is one row with a kind of its own rather than two rows that disagree; and the identifiers the spec leaves in standards mode on purpose, HTML 4.01 Strict and XHTML 1.0 Strict, stay there. THIS IS THE THIRD STALE CLAIM FOUND IN ONE DAY, after SPEC §7's `floats are unavoidable` (D422) and the colour corpus's `nothing reaches either yet` (D424). All three were assertions about what had not been done, left standing after it was |
| [ ] | D426 | THE FOURTH STALE CLAIM IN A DAY, AND THE ONLY ONE THAT UNDERSTATED THE WORK | The adoption agency item said `adoption01.dat is 12 of 18` and listed the remaining six -- formatting inside a table, where the rebuilt subtree has to be fostered out as it is reparented -- as open. They pass. `bb treeconf` reports 1960 of 1960 with only `#script-on` skipped, and REMOVING `adoption01.dat` FROM THE CORPUS DROPS THE TOTAL BY EXACTLY EIGHTEEN, which is how the claim was settled rather than argued: all eighteen are read and all eighteen pass. Whichever of the thirty-nine systematic fixes recorded in the same section closed them did not come back to this line. WHAT MAKES THIS ONE DIFFERENT from D422, D424 and D425 is the DIRECTION of the error. Those three claimed work was impossible, unreachable or undone when it had been done; this one claimed a gate was FAILING when it was passing. A roadmap that overstates what is left is a roadmap that sends someone to fix what is not broken -- and the six cases named here are exactly the sort a reader would have spent a day on. Both directions come from the same habit: a line that records a measurement and is never re-measured |
| [ ] | D427 | A NUMBER IN PROSE IS UNVERIFIABLE BY CONSTRUCTION, SO `bb scores` READS BOTH SIDES -- AND IT CHECKS FOR LOSS, NOT FOR EQUALITY | Four stale claims were found by hand in one day (D422, D424, D425, D426) and TWO MORE WERE INTRODUCED THE SAME DAY BY THE PERSON LOOKING FOR THEM: `bb lu` moved to 55 when D411 factored `lu-root` out, and `bb gradient` to 95 when a law was added after the line was written. That is the argument that this is not a discipline problem. `kin/scripts/scores` runs every gate and compares it with the roadmap's own words. THE FIRST VERSION WAS WRONG IN THREE WAYS AND THAT IS THE MORE USEFUL HALF OF THIS ROW. It demanded EQUALITY and reported 24 disagreements, of which SIX WERE ITS OWN READING: the roadmap groups digits, so `8,038 of 8,038` was read as `038 of 8`; three gates print a label that is not their task name, `color` printing `colour:` and `treeconf` printing `wpt tree construction:`, so their scores were read as missing; and taking the LARGEST score in the window rather than the FIRST read `bb roles` as `21 of 44`, which is prose about agreeing with Chrome and not a score at all. A CHECK THAT MIS-REPORTS IS WORSE THAN NO CHECK, because it teaches a reader to skim its output. AND THE REMAINING THIRTEEN WERE ALL GROWTH, which reframed the check entirely: the roadmap records what a sub-item verified WHEN IT LANDED, and a gate's total rises afterwards without anyone editing anything, because a shared module gaining laws lifts every gate that stages it -- `bb pngread` went 238 to 316 to 362 across work recorded in three different places and none of those lines is wrong. So GROWTH IS REPORTED AND NOT FAILED, and the error is a gate answering FEWER assertions than its line records: coverage once written down that has gone. Demanding equality would have made this a treadmill, editing the roadmap every time a law was added anywhere. It is not in `bb check`, because it runs every gate and the standing rule is to run the gates a change can reach |
| [ ] | D428 | A CORPUS OF VALID VALUES CANNOT SHOW WHAT IS REFUSED, AND THE MUTATION THAT SURVIVED IS HOW THAT WAS LEARNT | Color 4's `none` says `this channel was not given` and is carried through computation rather than resolved, so nome carries a mask, a space, and the components that space will be written from. THE TWO HALVES SERIALISE DIFFERENTLY because a LEGACY colour cannot express a missing component: `rgb(128 none none)` becomes `color(srgb 0.50196078 none none)` while `hsl(120 80% none)` computes to itself. sRGB needs nothing kept -- 0.50196078 is 128/255 and `rgb(20% none none)` gives 0.2, which is 51/255 exactly -- so only `hsl` and `hwb` carry their components out of the parser. THE ANSWER EXTENDS RATHER THAN CHANGES: every colour path funnels through `push-rgba` and `parse-color-range` has one consumer, so cells 0..3 still mean r, g, b and alpha and a longer answer is how a reader tells a missing component is there -- no flag to ask about. THE ANALYSIS WAS WRITTEN DOWN BEFORE THE CODE (a9802cf) and the hard parts held; the two it missed were the cheap kind a corpus catches in one run -- an absent ALPHA run through the rgb CHANNEL conversion became `/ 0`, and a polar component is stored as a FRACTION and written as a PER CENT. AND THEN THE MUTATION PASS FOUND WHAT NO CORPUS COULD. WPT's computed-value files carry only values that ARE colours, so a mutation accepting `none` after a comma PASSED ALL 5239 ROWS -- Color 4 gives the legacy form Color 3's grammar, where a component is a number or a percentage and nothing else, and nothing in the corpus says so. Nine refusals are laws beside the corpus now, and scoring them caught a case the analysis had missed entirely: `hsl(none, 100%, 50%)` was accepted, because the hue is read BEFORE the separators are known and only the saturation and lightness were guarded. AND THE MUTATION THAT STILL SURVIVED WAS THE REAL FIND: deleting the legacy form's `none` test changed no score, because `rgb()` read its FIRST channel with `chan-kind`, which has no answer for `none` -- so `rgb(none 0 0)` was refused outright and a `-2` never reached the kind-agreement test to be caught by it. The corpus has no row whose red ALONE is missing, so nothing in it could say so; a surviving mutant is the only thing that pointed at the gap. Reading the first channel the same way as the other two fixes both -- and the mutation STILL survived, for a second reason the first had hidden: `rgb(none, 0, 0)` is refused by the rule that the legacy form's kinds must AGREE whether or not `none` is tested for, while `rgb(none, none, none)` agrees with itself; four all-missing refusals are laws now too. SCORING THE `none` ROWS ALSO CORRECTED A DEFERRAL THAT WAS NOT TRUE: sixteen rows were held back as "another colour space" because their expectation reads `color(srgb ...)`, which is not another space at all -- it is how Color 4 writes an sRGB colour with a missing component, the legacy form having no way to. No colour-space deferral is left. ONE MUTATION STAYS ALIVE ON PURPOSE: a missing component converting as its own value rather than zero is invisible, because `chan-value` on an ident already yields nothing -- and the explicit rule stays, because it states Color 4's sentence rather than leaning on what another function happens to return for input it was never designed for |
| [ ] | D429 | TWO CLAIMS THE MATH LAYER'S WIDENING HAD ALREADY MADE FALSE | Two colour sub-items were open on the strength of sentences that had stopped being true. THE FIRST said a percentage inside a `calc()` in a channel is refused because the math layer has two sorts and a channel has no basis to offer, and that a `calc()` hue is refused for want of an angle type, and that NOTHING IN THE CORPUS REACHES EITHER. D424's widening gave the math layer a percentage and an angle; sixteen corpus rows exercise them and pass, and a direct probe answers `rgb(calc(50%), 0%, 0%)` as `rgb(128, 0, 0)` and `hwb(120 calc(50%) 0%)` as `rgb(128, 255, 128)`. THE SECOND said nothing in the corpus reaches a mixed number-and-percentage `rgb()` in the space syntax, when `rgb-function`'s own comment already credited a WPT row with finding that bug -- the comment and the roadmap contradicted each other and the roadmap was the stale one. ONE ROW IS THIN, so it was mutated rather than trusted: applying the kind-agreement rule to both syntaxes costs 18 of 5268, every `none` row being mixed-kind as well. THE PATTERN IS THE ONE `bb scores` WAS BUILT FOR AND DOES NOT CATCH: the score was right, so nothing disagreed -- what was stale was a sentence about what the code REFUSES and what the corpus REACHES, and no gate reads prose. A claim that something is not covered is the kind that rots silently, because the work that covers it is done somewhere else and never comes back to say so |
| [ ] | D430 | THE COLOUR SPACES WERE NEVER BLOCKED ON SPEC, AND THE CORPUS THAT WOULD GRADE THEM IS A FUZZY ONE | The roadmap held `lab()`, `lch()`, `oklab()`, `oklch()`, `color()`, `color-mix()` and relative colour syntax behind `a cube root and the sRGB transfer function's 2.4 power specified float-free, which is SPEC §10 work before it is code`. SPEC §10 is PERFORMANCE. The rule for arithmetic that is not a ratio of polynomials is §7.1, which D422 wrote three items ago, and `nome.pow` has had the logarithm, the exponential and the power since D418 -- a cube root is a power and so is 2.4. NOTHING IN SPEC IS IN FRONT OF THIS. What IS in front of it is a corpus: none of the six vendored WPT files contains a single `lab(`, `lch(`, `oklab(`, `oklch(` or `color-mix(`. AND THE CORPUS THAT DOES IS A ±0.01 ORACLE. WPT states those rows with `fuzzy_test_computed_color`, which strips the numbers from both serialisations, compares the skeleton exactly and the numbers with an epsilon defaulting to 0.01, because -- in the file's own comment -- `color-mix` and relative colour syntax `perform float arithmetic on color channels`. nome has no float and answers exactly, so this corpus can BOUND its error but cannot settle its last digits, and a gate built on it must say which of the two it is doing. That is D375 one step on: a corpus whose authority is another implementation cannot settle what that implementation is itself approximating. THE EPSILON IS ALSO NOT ONE ACCURACY: it is applied to the serialised number, and 0.01 is a part in a hundred of an sRGB component, a part in ten thousand of Lab's `L`, and a part in thirty-six thousand of a hue in degrees. AND ONE FILE IS MISNAMED FOR THIS PURPOSE: `color-computed-none.html` was fetched on the theory that the `none` work had been graded by only 32 incidental rows, and all 678 of its rows turn out to be relative colour syntax or `color-mix()` -- it tests no `none` parsing at all. It was removed rather than left in `wpt/` contributing nothing, because a vendored file that silently yields no rows is the same failure as an invisible exclusion |
| [ ] | D431 | A MUTATION PASS RESTORES THE SOURCE AND NOT THE EMIT, AND `bb check` CANNOT TELL | Every driver in this project writes a mutant over a `kin/*.kin` file, runs `kin/scripts/emit`, scores a gate, and writes the original back. What it does not write back is `gen/`, which at the end of a pass still holds THE LAST MUTANT'S OUTPUT while `kin/` holds the real source. This was found by `git status` after a pass, four generated files modified with nothing in `kin/` to explain them -- one commit later and the repository would have carried an engine that no source produces. AND THE IDENTITY GATE WOULD NOT HAVE CAUGHT IT: `bb check` compares the four arms with each other, and all four were emitted from the same mutant, so they agree perfectly. Nor would the module's own gate, which is compiled from the same `gen/`. The check that catches it is `bb drift`, which asks whether the committed generated code is what the sources say -- so the law is that A MUTATION PASS IS FOLLOWED BY `bb drift` OR A RE-EMIT, BEFORE ANYTHING IS COMMITTED, and the drivers now re-emit as their last act rather than leaving it to be remembered. SAME SHAPE AS D420'S TIMEOUT: a driver that tidies up almost everything is more dangerous than one that tidies up nothing, because the tree LOOKS clean. The general rule is that a tool which mutates a generated pipeline must restore every stage it touched or none of them |
| [ ] | D432 | A MUTATION THAT DOES NOTHING REPORTS A SURVIVOR, AND A CORPUS THAT NEVER DIVIDES CANNOT SAY HOW IT ROUNDS | `lab()`, `lch()`, `oklab()` and `oklch()` COMPUTE TO THEMSELVES -- all 128 rows of `color-computed-lab.html` have their expectation in the space their input was written in -- so the item's long-standing claim that they need a cube root and the sRGB transfer function was wrong for the computed value entirely. What they need is a colour CARRIED in a space that is not sRGB, and that gets ITS OWN KIND: `ck-space`, because answering `ck-rgba` with zeroed channels would make a lab colour paint BLACK and say nothing. SIX SIGNIFICANT DIGITS, SETTLED BY ASKING CHROME rather than by reading the corpus: the only revealing row, `lch(10 20 1.28rad)` -> `73.3386`, fits six significant digits and four decimal places equally, and `--headless --dump-dom` over a page that reads `getComputedStyle` back answers `lch(50 123.457 12.3457)`. AND THE SCALE DIVERGES BELOW A MILLIONTH, a component being carried at `one` -- absolute resolution where Chrome's is relative -- which no row reaches and which is stated in `sixSig` rather than waited for. TWO OF THE THREE MUTATION SURVIVORS WERE MY OWN BROKEN PATTERNS: a driver template was copied without its third header, so the mutant body went in under a fresh name and the function under test never changed. A mutation that does nothing reports SURVIVED and is indistinguishable, in the output, from a real gap in the corpus -- the lesson being that a survivor is a claim about the CORPUS and has to be confirmed as a claim about the MUTANT first. THE THIRD WAS REAL AND BECAME A LAW. Every percentage in the file scales exactly -- `lab(20% -50% 90%)` is -50 times five quarters, no remainder anywhere -- so truncating instead of rounding half away from zero cost nothing. Chrome cannot settle it either: `lab(0 0.720002% 0)` is 0.9000025 EXACTLY, a tie, and Chrome answers 0.900002 on the positive and -0.900002 on the negative, because its arithmetic is binary floating point and the tie lands wherever the nearest double does. SPEC 7.1 rule 4 says half away from zero, so four ties are scored AGAINST THE SPEC and Chrome's answer is recorded as a divergence rather than adopted -- D375 one more time, and the first case in this file where the oracle is wrong rather than merely absent |
| [ ] | D433 | `color()` IS NOT FUZZY EITHER, AND A TEMPLATE LOOP IS THE EXTRACTOR'S ONE BLIND SPOT | Having found that the Lab family computes to itself, the same question was put to `color-computed-color-function.html` and the answer is the same: all 57 distinct rows keep the space they were written in, the percentage reference is ONE, and there is NO CLAMP -- `color(srgb 400% 0 10/50%)` is `color(srgb 4 0 10 / 0.5)`. So `color()` is a carry-and-serialise job too and needs no conversion. THE ROADMAP HAD JUST CALLED THE REMAINING SIX FILES `the fuzzy ones`, WHICH I WROTE MYSELF ONE ITEM EARLIER after checking exactly one of them; counting each file's own assertion helper shows two are not -- `-color-function` states 179 rows with `test_computed_value` and `-contrast-color-function` uses neither helper. A generalisation from one sample, made while correcting someone else's stale claims, is the same failure in a new coat. AND THE FILE IS 468 ROWS AND NOT 179: two JavaScript loops generate the rest, seven RGB-ish spaces by 31 rows and three XYZ spaces by 24. That is the blind spot `extract.py` already reports on every run -- `N assertions are built by a JavaScript loop and are not extracted` -- and expanding it is the first step. THE DISCIPLINE THAT MATTERS THERE is that a row whose substitution cannot be resolved must be DROPPED AND COUNTED rather than emitted literally: the second loop carries a TERNARY, `colorSpace == "xyz" ? "xyz-d65" : colorSpace`, which is not a substitution, and a corpus that scored `color(${resultColorSpace} ...)` as a string would be a corpus quietly agreeing with whatever the implementation does with nonsense |
| [ ] | D434 | THE EXTRACTOR'S BLIND SPOT WAS A LOOP, AND THE LOOP'S TERNARY WAS THE RULE | `test/color4/extract.py` printed `N assertions are built by a JavaScript loop and are not extracted` on every run since it was written, and that was the whole of what it did about them. Unrolling `for (const X of [ … ])` with `${X}` substitution takes fifty lines and brings `color-computed-color-function.html` from the 179 rows it appears to state to the 468 it does -- 446 after de-duplication -- and the same shape waits in the three biggest files left. THE NARROW TERNARY IS EVALUATED AND NOTHING ELSE IS, because the one form present carries a RULE and not decoration: `colorSpace == "xyz" ? "xyz-d65" : colorSpace` is where the corpus says `color(xyz …)` serialises as `color(xyz-d65 …)`, `xyz` being an alias for `xyz-d65`. Dropping the loop would have dropped the only statement of that rule along with 72 rows -- a reminder that the reason a corpus is hard to read is sometimes the reason it is worth reading. AND AN UNRESOLVED SUBSTITUTION IS DROPPED AND COUNTED rather than emitted: a row reading `color(${resultColorSpace} 0 0 0)` is not CSS, and scoring it would ask nome what it does with nonsense and then call the answer conformance. THE THIRD THING WAS A DEFERRAL ASKING THE WRONG QUESTION. `OTHER_SPACE` tests the input and the expectation together, which was right while `color(…)` only ever appeared as an EXPECTATION -- `rgb(128 none none)` computes to `color(srgb 0.50196078 none none)` and nome has answered that since D428. The moment `color(…)` arrives as an INPUT the two need separating: deferring on the joined string would have hidden 56 rows that already pass, and deferring on neither failed them. A test that was correct for as long as one side of the corpus was empty is a test that was never really about what it said |
| [ ] | D435 | A KEYWORD TABLE'S LENGTH TEST IS INVISIBLE TO A CORPUS OF VALID VALUES | `color()` computes to itself like the Lab family, so it is a keyword, three scalings and an alpha: a component is a percentage against ONE and is NOT clamped -- `color(srgb 400% 0 10)` is `color(srgb 4 0 10)`, the range belonging to the space rather than to the syntax. THE TEN KEYWORDS ARE A PACKED TABLE, running from three code points to seventeen, so `name-eq4` and `name-eq5` reach neither end; `cs-at` and `cs-byte` are PUBLIC and the harness spells a space out of the same table the parser matched it in, because a second list of the ten names somewhere else is a second thing to keep right. AND THE MUTATION THAT SURVIVED WAS THE LENGTH TEST. Dropping the check that a matched keyword ENDS where the table entry ends passed all 5778 rows -- `color(srg 0 0 0)` was accepted as `srgb` -- because no row in a corpus of valid values spells half a keyword, and no row ever will. Eight refusals are laws now, in both directions: short of an entry and past one. THIS IS THE THIRD TIME THIS FILE HAS NEEDED THE DEVICE, after D428's legacy `none` and D432's rounding ties, and the shape is always the same -- the corpus states what IS a colour and the code also has to decide what IS NOT, and only one of those two questions has rows. A conformance corpus is a lower bound on a parser's correctness and never an upper one |
| [ ] | D436 | THE CUBE ROOT IS BLOCKED BY A DOMAIN AND NOT BY AN ACCURACY | The roadmap held the colour conversions behind `a cube root and the sRGB transfer function's 2.4 power`, and recorded that `nome.pow` has both to 0.000301. It has the POWER to 0.000301. What it does not have is the RANGE: `po-pow` returns one for any base at or above one, which is correct for the only caller it was written for -- css-images-3 §3.4.2's transition hint, where the base is a fraction of a gradient's length -- and useless for a cube root here, because Lab's `f(t)` takes `t = X/Xn`, which is past one for anything brighter than the white point, and OKLab's takes an LMS value that routinely is. `po-sqrt` has no such limit, being `lu-root` of `v * one` in an i64, so this is `po-pow`'s restriction and not the module's. THE FIX IS A NEW FUNCTION AND NOT A WIDER OLD ONE: `po-pow`'s clamp is load-bearing for `bb gradient`, and relaxing it would change an answer that already passes in order to serve a caller that does not exist yet -- the wrong way round. `po-cbrt` goes on `po-sqrt`'s pattern, an integer Newton iteration over the whole non-negative range, with its worst error measured against `math` IN THE HARNESS and printed by `bb pow` like the other three. THE GENERAL SHAPE IS ONE THIS PROJECT KEEPS MEETING: a helper is written for one caller, its limits are stated in terms of that caller, and a later reader takes the accuracy bound as the whole contract because the accuracy bound is the part that is written down as a number. A domain is a contract too and belongs in the same sentence |
| [ ] | D437 | SPEC 7.1 ASKED FOR A BOUND AND NOT FOR A DOMAIN, WHICH IS WHY D436 WAS POSSIBLE | §7.1 rule 5 requires every transcendental to state its worst error, measured against `math` in the harness, and four modules do. It required nothing about the RANGE each one accepts -- so `po-pow`'s clamp of any base at or above one, which is correct for css-images-3 §3.4.2's transition hint and useless for a cube root, lived only in the code. The roadmap then recorded that `nome.pow` had the cube root the colour conversions need, and that claim survived several readings BECAUSE THE PART THAT WAS WRITTEN DOWN AS A NUMBER WAS THE PART THAT GOT CHECKED. Rule 6 is added: a function states the range it accepts in the same breath as the error it admits, and a caller outside that range is refused or saturated rather than answered. THE AMENDMENT IS THE POINT RATHER THAN THE FIX -- `po-cbrt` will be written either way, and what D436 showed is that the omission was in the SPEC and not in the module, so the module's repair would have left the next one free to repeat it. A limit documented only by the caller it was written for stops being documented the moment there is a second caller |
| [ ] | D438 | THE CUBE ROOT ROUNDS WHERE THE SQUARE ROOT FLOORS, AND THE DIFFERENCE IS A CONTRACT RATHER THAN AN OVERSIGHT | `po-sqrt` is `lu-root` of `v * one`, and `lu-root` FLOORS -- deliberately, because it was written for layout, where a floor is the answer a border or a background wants and SPEC §7 asks for one answer in four languages rather than the nearest one. `po-cbrt` ROUNDS, which is SPEC §7.1 rule 4, and the reason is that the two roots are used differently: a layout unit is taken once, and a cube root is taken THREE TIMES A COLOUR on the way into Lab or OKLab and three times again on the way out. A FLOOR LOSES HALF A UNIT EVERY TIME RATHER THAN HALF THE TIME, which is the same sentence `bb pow` already had to write about the exponential's root chain, so the same measurement is made: the harness scores the bias as well as the worst case, and the cube root leans 0.0000001 of one where a floor would lean about 0.000008. THE TEST IS WRITTEN AS A DISTANCE AND NOT AS A COMPARISON, because the cube of the largest answer sits within one of the top of an i64: `n >= (lo + 1/2)^3` times eight becomes `8(n - lo^3) >= 12lo^2 + 6lo + 1`, and the left side is under `24lo^2` whatever `n` is. `po-sqrt` IS NOT CHANGED TO MATCH, for D436's reason in the other direction -- it is load-bearing for `bb gradient` and `bb radius`, and moving a passing answer to tidy a symmetry is the wrong way round. What is owed instead is the sentence: the two round differently, each for its own callers, and both say so where they are defined |
| [ ] | D439 | A CUBE ROOT'S DOMAIN IS BOTH SIGNS, AND CLAMPING THE NEGATIVE HALF WOULD HAVE BEEN D436 AGAIN ONE FUNCTION LATER | The roadmap asked for `po-cbrt` over THE WHOLE NON-NEGATIVE RANGE, which is what `po-sqrt` offers and what the word `root` suggests when the last root written was a square one. A CUBE ROOT IS ODD: it is defined for a negative and its value there is not nothing. Following the roadmap's wording would have put a guard at the top returning zero for anything below it, and that guard would have been INVISIBLE to every gate -- no corpus of valid colours contains an out-of-gamut LMS value, and the identity probe would have agreed with itself across four languages about the wrong answer. OKLab's forward transform takes the cube root of an LMS component, and an LMS component goes negative for a colour outside the gamut, which is exactly the case the conversions exist to carry rather than the case they can refuse. SO THE DOMAIN IS THE TYPE, both signs, with one value short at the bottom -- `-2147483648`, whose magnitude is one past what `m * one * one` holds in an i64 -- and that one saturates on the value beside it rather than wrapping to a positive. THE SHAPE IS D436's, ONE FUNCTION LATER AND CAUGHT BEFORE IT WAS WRITTEN: a limit inherited from the neighbouring function rather than from the caller, stated nowhere, and discoverable only by a caller that does not exist yet. Rule 6 is what made it visible -- the domain had to be written into the harness as a sweep, and a sweep from zero is a sentence you have to justify |
| [ ] | D440 | SPEC RULE 4 SAID ROUNDING WAS HALF AWAY FROM ZERO *EVERYWHERE*, AND `lu-root` HAS FLOORED SINCE BEFORE THE RULE WAS WRITTEN | Writing `po-cbrt` meant deciding whether it floors like `po-sqrt` or rounds like everything else, and that question has an answer in SPEC §7.1 rule 4 -- *rounding is half away from zero, everywhere* -- which the engine does not obey and never did. `lu-root` returns THE LARGEST INTEGER WHOSE SQUARE DOES NOT EXCEED `n`, and it floors on purpose: a border that rounds up vanishes into the box beside it, and a background that rounds down leaves a gap. `po-sqrt` inherits the floor by being `lu-root` of a scaled value, so the exception was already two functions wide and stated in neither place as an exception. THE IMPLEMENTATION IS RIGHT AND THE RULE WAS OVERSTATED, so the rule is amended rather than the code -- which is the direction SPEC asks for only when the code has a reason, and a border that disappears is a reason. THE AMENDMENT IS A REQUIREMENT AND NOT AN APOLOGY: a function that floors SAYS SO BESIDE ITS DEFINITION, and one that is silent rounds. That is the same move as rule 6 one rule earlier -- the thing that went unwritten was the thing that was not a number -- and it means the next reader of `po-sqrt` learns the floor from `po-sqrt` rather than from `lu-root`'s doc comment two modules away. WHAT MADE IT VISIBLE was having to justify a difference rather than inherit one: `po-cbrt` sits in the same file as `po-sqrt` and rounds where it floors, and a difference in the same file has to be explained where a difference across two files does not |
| [ ] | D441 | FOURTEEN MUTATIONS ON THE CUBE ROOT, AND WHAT THE THREE CLASSES OF SURVIVOR COST TO TELL APART | Nine were caught at once. Of the five that were not, THREE ARE PROVABLY EQUIVALENT AND TWO WERE GATE GAPS, and the two gaps needed different repairs. (a) `>=` for `>` in the bisection survives because THE ROUNDING REPAIRS IT: landing one below the true root when the cube is exact leaves `d` a full step, and a full step always clears the threshold, so the boundary convention of the bisection cannot be observed through the rounding that follows it. (b) A tie rounding down instead of away from zero survives because A TIE IS UNREACHABLE: the threshold `12lo^2 + 6lo + 1` is odd and `8d` is even, and beneath that arithmetic is the real reason -- `8n = (2lo+1)^3` would be needed for an exact half, the right side is odd and `n` is a multiple of 2^32. (c) Losing the `+1` survives for the same reason from the other side: it makes the threshold even, and the `n` that would then tie still cannot exist. SO SPEC RULE 4's TIE-BREAK COSTS NOTHING HERE AND IS KEPT ANYWAY, because `po-root3` would stop being right the moment an `n` arrived that was not a multiple of 2^32. (d) Dropping the twelfth from the square term was a REAL GAP and the fix was an ORACLE rather than a tolerance: a threshold out by a twenty-fourth of a step still lands within half a unit to six decimal places, so the harness now computes the exact nearest integer in arbitrary precision -- `(2r-1)^3 <= 8n < (2r+1)^3`, the midpoints on the ROOT axis and not the cube axis, which are different points -- and scores equality rather than width. (e) Dropping the sixth from the LINEAR term was a real gap that NO SWEEP CAN FIND: `d` moves a whole 2^32 per step of `v` while the window moves by `lo`, so the two thresholds disagree on ABOUT SIXTY-FIVE VALUES OF `v` IN THE WHOLE OF AN i32, and four hundred thousand samples found none of them. The repair was to CONSTRUCT them -- scan `lo` for the cubes whose window contains a multiple of 2^32 -- and ten are now named in the gate with their negatives. THE LESSON IS THE SPLIT: a sweep finds the errors that are everywhere, and only construction finds the ones that are nowhere in particular, and a rounding POINT that is slightly wrong is always the second kind |
| [ ] | D442 | AN i64 OVERFLOW AGREES WITH ITSELF IN FOUR LANGUAGES, SO THE IDENTITY GATE CANNOT SEE ONE | The fifth survivor was `po-root3`'s bisection top raised from 2097151 to 2097152, and it survives EVERY gate including `bb check`. It is not equivalent: at the largest `v` the bisection does reach `mid = 2097152`, whose cube is exactly 2^63, and the multiplication overflows -- then the distance `n - lo^3` overflows a second time and THE TWO WRAPS CANCEL, returning the same 2097152 the correct bound returns. All four arms are two's complement and the Rust one is built with `rustc -O`, so four languages wrap identically and the gate reports one answer, which is exactly what the gate exists to report. SPEC §7.1 RULE 2 SAID EVERY INTERMEDIATE THAT CAN EXCEED AN i32 IS TAKEN IN AN i64 AND SAID NOTHING ABOUT THE i64, which is the same shape as D437 one rule earlier: the part that was not written down was the part that was not a number. Rule 2 is amended -- an i64 that overflows is a bug and not a wrap, and A BOUND THAT KEEPS AN INTERMEDIATE INSIDE ITS TYPE IS LOAD-BEARING WHETHER OR NOT REMOVING IT CHANGES AN ANSWER. WHAT WOULD ACTUALLY CATCH IT is a Rust arm built with overflow checks, which is a parking-lot item rather than a fix: it would turn this class of mutant from a survivor into a panic across the whole engine, and it is the only tool that can, since no corpus and no oracle can distinguish an answer that is right by cancellation from one that is right |
| [ ] | D443 | THE MATRICES ARE DERIVED FROM CHROMATICITIES IN EXACT RATIONALS, BECAUSE A MATRIX COPIED FROM SAMPLE CODE IS A NUMBER NOBODY HERE CAN CHECK | css-color-4 §10 names each colour space by its PRIMARIES AND ITS WHITE POINT and §14 prints matrices in sample code as a convenience. The normative part is the chromaticities, so `kin/scripts/cxtable.py` takes those and derives all sixteen matrices -- the primaries as columns, scaled so a full signal lands exactly on the white point, then inverted by the adjugate. IN `fractions.Fraction` AND NOT IN FLOATING POINT: every chromaticity is a terminating decimal, every operation is rational, and there is exactly one rounding, at the end, half away from zero per §7.1 rule 4. Two machines cannot disagree about a Fraction, which is the whole argument for rule 3's generated-and-committed. THE SCALE IS 2^28: the largest entry is 3.2410 (XYZ to linear sRGB), which leaves three bits of headroom in an i32, and a power of two divides exactly where a decimal scale would round twice. TWO MATRICES ARE COPIED AND SAY SO -- OKLab's pair is FITTED rather than derived, chosen by Ottosson to make the space behave, so §14.3's constants are the data and there is nothing to derive them from. Their INVERSES are derived here rather than copied beside them, so that a round trip is a law and not a coincidence of two listings |
| [ ] | D444 | A GENERATED TABLE THAT REGENERATES TO ITSELF PROVES NOTHING, SO THE LUMINANCE ROW IS THE ONE NUMBER THE GATE DID NOT DERIVE | `bb tables` diffs the committed `cxtable.kin` against what the generator writes, which catches a hand edit and NOTHING ELSE: a generator with a transposed index, a white point taken from the wrong illuminant or an inverse taken of the wrong matrix writes a file that regenerates to itself forever. So `bb cxtable` asks the questions a diff cannot. A forward and an inverse multiply to the identity within TWO UNITS of 2^28. A full signal on all three primaries lands on the space's own white point within ONE unit, which is the step a wrong illuminant breaks and which no round trip would notice, since a wrong white is wrong in both directions equally. Bradford carries each white point to the other within one unit. AND THE MIDDLE ROW OF EVERY LINEAR-TO-XYZ MATRIX IS THE SPACE'S LUMINANCE COEFFICIENTS -- 0.2126 0.7152 0.0722 for BT.709, 0.2627 0.6780 0.0593 for BT.2020 -- which their standards print NORMATIVELY and without ever mentioning a matrix. That is the only right answer in the gate that did not come from this repository, and it is what a transposition cannot survive, because the Y row of a transposed matrix is a column of X, Y and Z contributions and looks nothing like a luminance. THE TOLERANCE IS FOUR DECIMALS AND SAYS WHY: two of the five spaces publish their coefficients normatively at four places and three are quoted at four places from a matrix that was itself derived, so four places is all the law can honestly claim -- and four places is two thousand times finer than a transposition |
| [ ] | D445 | OKLAB'S PUBLISHED CONSTANTS DO NOT SUM TO ONE, AND THAT IS RECORDED RATHER THAN CORRECTED | §14.3 prints Ottosson's LMS-to-OKLab matrix to ten decimal places, and its first row sums to 0.9999999935. So WHITE'S L IS SHORT BY SEVEN PARTS IN A THOUSAND MILLION before any rounding in this repository, and the exact inverse of the printed matrix has a first column of 1.0000000075 rather than of one. The gate measures both and asserts them as facts: a matrix and its inverse agree to two units of 2^28 for every pair here EXCEPT OKLab's, whose tolerance is the twenty-five the published precision forces. A GENERATOR THAT IMPROVED THE CONSTANTS -- renormalising the row, or re-fitting -- would be answering a question css-color-4 has already answered, and the answer a browser gives is the one computed from the printed constants. D375's rule points the other way this once: the specification IS the authority here, because the matrix is a choice and not a derivation, and a choice printed to ten places is the whole of the choice |
| [ ] | D446 | 65536 IS TOO COARSE FOR A COLOUR BY A FACTOR OF FIFTEEN, WHICH D436 DID NOT ASK AND CHROME ANSWERS IN ONE LINE | D436 found that `nome.pow` could not supply the colour conversions' cube root and diagnosed the DOMAIN -- `po-pow` takes a base at most one. That was true and it was not the whole of it. THE SCALE IS ALSO WRONG. `nome.pow` writes fractions at 65536 because `nome.trig` does, which is right for a gradient's transition hint and is fifteen times too coarse for a colour: asked what `color-mix(in display-p3, red, blue)` computes to, Chrome answers `color(display-p3 0.458734 0.100055 0.549017)` -- SIX SIGNIFICANT DIGITS, last place 1e-6, where 65536 resolves to 1.5e-5. For Lab it is worse: `color-mix(in lab, red, blue)` is `lab(41.9277 74.5607 -21.0676)`, whose last place is 1e-4, and `L = 116·cbrt(t) - 16` turns the cube root's 1.5e-5 into 1.8e-3, seventeen times too coarse. AND THIS IS NOT A WPT QUESTION: painting is the caller that is not going away, and a 16-bit PDF sample is 1.5e-5, so the same bound arrives from the other direction. THE SHAPE IS D436's OWN, ONE LEVEL UP: a helper written for one caller, its limits stated in terms of that caller, and a later reader taking the stated limits for the whole contract -- except that this time the unstated limit was not the domain that rule 6 now requires but the SCALE that rule 1 has always required a module to declare, and `nome.pow` declares it in its first paragraph. It was read as a fact about the module rather than as a question about the caller. WHAT IT COSTS is that `po-cbrt` is the cube root at `nome.pow`'s scale and NOT the cube root the conversions will call -- it is not wasted, being the module's own completion and the identity probe's, but the roadmap line that said it unblocked the conversions was half right and is corrected above |
| [ ] | D447 | THE CUBE IS NEVER FORMED, WHICH IS HOW A CUBE ROOT GETS A SCALE AND A DOMAIN AT THE SAME TIME | `po-root3` bisects by comparing `r^3` against `v * one * one`, which is EXACT and which is why `po-cbrt` can claim the nearest integer. It is also why it cannot move up a scale: an i64 holds `one^3` and no more, so the scale and the domain trade directly -- at 2^20 the domain is 8, at 2^22 it is 0.125, at 2^24 it is 0.002, and a colour needs 2^24 (D446) with a domain of at least four. THE WAY OUT IS TO COMPARE A FACTOR OF `one` DOWN: `q * r` against `v * one`, where `q` is `r^2` scaled, and neither side is ever `r^3`. That costs one rounding, in `q`, and the whole of the design is in where that rounding is spent -- `q` is kept EIGHT BITS FINER than the scale, so the error is `one / (6 * 256 * r)` of a unit: six ten-thousandths at a value of one, and still under a unit at a value of a thousand-millionth. IT IS LARGEST WHERE THE VALUE IS SMALLEST, which is the opposite of where an even sweep looks, so both the gate's sweep and the identity probe walk the domain GEOMETRICALLY -- as many samples on a millionth of one as on sixty of them. THE DOMAIN IS SIXTY-FOUR AND NOT LARGER because it and those eight bits are the same budget: `q * r` must stay in an i64, and every doubling of the domain is a bit taken off `q`. Sixty-four is sixteen times the largest question a colour asks -- `color(srgb 400% 0 0)` is four -- which is headroom rather than generosity. MEASURED: within ONE unit of the exact nearest, computed in arbitrary precision in the harness, and 0.000000033 of one against `math`, which is 230 times finer than `po-cbrt` at 65536 |
| [ ] | D448 | A BOUND OF ONE UNIT CANNOT SEE A WRONG ROUNDING POINT, BECAUSE A UNIT IS ALL A WRONG ROUNDING POINT IS WORTH | `cv-cbrt`'s split comparison costs one rounding, so unlike `po-cbrt` it cannot promise the exactly-nearest integer and the gate promises ONE UNIT instead. Fourteen mutations found what that costs: moving the rounding threshold by a twenty-fourth of a step -- dropping the twelfth from its square term -- passed, because every answer was still within a unit. IT IS THE SAME HOLE D441 FOUND IN `po-cbrt` AND IT NEEDED A DIFFERENT PATCH, since there the fix was to score against an exact oracle and here the oracle is already exact and the TOLERANCE is what hides the mutant. So the COUNT is scored beside the width: the split's error is under half a unit everywhere but the very bottom of the domain, five of 1109 geometric samples round the other way, and the mutant makes it fifty-four. A twentieth is the line. THE OTHER FIVE SURVIVORS ARE MEASURED RATHER THAN ARGUED. The bisection's boundary convention and the rounding of its square are both REPAIRED BY THE ROUNDING STEP that follows -- a bisection landing one low leaves a full step of `d`, which always clears the threshold -- and neither differs from the real function on 6280 values including a dense walk of the bottom of the domain. The threshold's linear term and its constant are below the granularity of `8d`: `(1536·lo + 256)/one` changes by at most four where a step of `8d` is 24·sq, so a value would have to land in a window of four parts in 10^12. AND THE DOMAIN CLAMP IS REDUNDANT FOR AN i32 AND STAYS ANYWAY -- the bisection's top of four-of-one already refuses to answer past sixty-four -- because at the top of an i32 `rhs` is 9223372032559808512, which is within 4294967295 of the largest i64 there is. That is D442's rule in its own words: a bound that keeps an intermediate inside its type is load-bearing whether or not removing it changes an answer |
| [ ] | D449 | A CHAIN IS CARRIED FINER THAN IT ANSWERS, AND ITS ERROR IS SCORED NET OF THE HALF UNIT EVERY ANSWER IS ENTITLED TO | `cv-log2` squares twenty-four times and `cv-exp2` takes twenty-four roots, which is `nome.pow`'s design at a scale fifteen times finer (D446). WHAT CHANGED IS WHERE THE ARITHMETIC IS CARRIED. A chain rounded at the answer's own scale loses half a unit at every link IN THE SAME DIRECTION -- the finding `bb pow` had to add a bias law to see, because no tolerance on a single answer is narrower than the whole of the lean -- and six bits of headroom cost nothing, since a product of two values at 2^30 is 2^60 and an i64 holds 2^63. The result is a factor of forty thousand: 0.000238 at 65536 becomes 6e-9 relative at 2^24, leaning 2.6e-9. AND THE MEASUREMENT NEEDED ITS OWN THOUGHT. An exponential's answer spans a unit of 2^24 to sixty-four of one, so an ABSOLUTE bound is met by everything at the bottom and by nothing at the top, and a RELATIVE bound is met by nothing at the bottom, where the answer is sixteen units and rounding it at all is worth per cents. The first draft of the gate reported the exponential leaning 1.5 per cent and that number was the harness's, not the module's. The measure that works is the error MINUS the half unit every answer is entitled to, over the answer: quantisation is subtracted once and what is left is the chain's own, which is the same number at either end of the range. THE EXPONENTS THE GATE SWEEPS ARE css-color-4's -- 2.4 and its reciprocal, 1.8, 563/256, 1/0.45 -- and not a grid of round numbers, whose logarithms are the ones a chain of roots gets right by accident |
| [ ] | D450 | AN EXPONENT THAT IS A RATIO IS PASSED AS A RATIO, BECAUSE NOT ONE OF css-color-4's IS EXACT AT 2^24 | Every transfer function in §14 is a power, and every exponent is a ratio of small integers: 12/5 and 5/12 for sRGB and Display P3, 563/256 and 256/563 for a98-rgb -- which is the Adobe RGB (1998) specification's own way of writing 2.2 -- 9/5 and 5/9 for ProPhoto, 20/9 and 9/20 for Rec.2020. NOT ONE OF THEM IS REPRESENTABLE AT 2^24: 2.4 is 40265318.4 and 563/256 is 36893949.44. A scaled exponent would round before it was used, for no reason, so `cv-powq` takes `num` and `den` and rounds ONCE, on the product with the logarithm. THE SAME ARGUMENT RUNS THROUGH THE THRESHOLDS. 12.92 is 323/25, 1.055 is 211/200, 0.055 is 11/200, 0.04045 is 809/20000, 0.0031308 is 31308/10^7, 16/512 is one/32 and 1/512 is one/512 -- so `|c| <= 0.04045` is asked as `20000|c| <= 809·one`, exactly, in an i64, and the shoulder's shift is `(200|c| + 11·one)/211`, one rounding rather than three. THE TWO EXCEPTIONS ARE REC.2020's alpha and beta, which css-color-4 prints as fifteen-digit decimals because they are not ratios at all: they are what makes the curve continuous and smooth where its two pieces meet. So they are the two constants in the file that ARE rounded, and the gate checks the join they exist to make -- the two branches must agree across two units of argument -- which is where a last-digit typo shows and almost nowhere else |
| [ ] | D451 | a98-rgb HAS NO LINEAR FOOT, SO IT LOSES A DARK COLOUR, AND THE ROUND TRIP HAD TO BE SCORED IN THE DIRECTION THAT CAN HOLD IT | The obvious law for a transfer function and its inverse is that they return what they were given, and it FAILED by 6262 units at 2^24 -- which was not a bug. `to-linear` COMPRESSES: a pure power of 2.2 turns a component of two ten-thousandths into a linear value of seven parts in a thousand million, which at 2^24 is under half a unit and is therefore nothing. No inverse returns what is not there. THE MEASURED FLOOR IS 6350 UNITS, 0.000378 of one, and below it a98-rgb's linear component is zero. sRGB, ProPhoto and Rec.2020 DO NOT DO THIS, and the reason is the one thing all three have that a98 does not: a straight segment near nothing -- `c/12.92`, `c/16`, `c/4.5` -- which is exactly what a foot is FOR, and which the gate now asserts each of them has by checking that a component of one unit survives. SO THE TRIP IS SCORED THE OTHER WAY ROUND, from linear through encoded and back, where the expansion comes first and nothing is lost: 1.6e-7 relative. AND THE FLOOR IS PRINTED rather than tolerated, because a conversion THROUGH a98-rgb will lose a dark colour and nothing else in the file would say so. The general shape is the session's own, twice over: a law that fails is a question about the law as often as about the code, and a bound that cannot hold at both ends of a range is the wrong bound rather than a failure |
| [ ] | D452 | A JOIN MOVED BY ONE UNIT IS UNOBSERVABLE, WHICH IS THE PROPERTY THE CONSTANTS WERE CHOSEN FOR | Sixteen mutations on the transfer functions caught twelve: every exponent (12/5 read as 12/6, 563/256 as 562/256, 9/5 as 9/4), every slope (25/323 as 25/324, 211/200 as 212/200), the shoulder's shift, Rec.2020's alpha in both places, ProPhoto's inverse foot read as 1/256, and the sign restore. THE FOUR THAT SURVIVED ARE THE SAME SURVIVOR FOUR TIMES: a threshold moved by ONE UNIT of argument. The first response was to look for a sweep dense enough -- a geometric sweep steps over the 839-unit band that sRGB's shifted foot wrongly covers -- so each join is now walked 1200 units either side against the specification's own formula at a tolerance of four units rather than the sweep's ten thousand. IT STILL SURVIVES, AND THE MEASUREMENT IS THE ANSWER: across that whole band the foot and the shoulder differ by NOUGHT OR ONE UNIT of 2^24. The two pieces meet, which is what continuity means and is exactly what these constants were chosen to provide -- Rec.2020's alpha and beta are nothing BUT the solution of the pieces meeting. A join's position is therefore not observable to within a unit of argument, by anyone, in any implementation. THE DENSE WALK STAYS because it has teeth for a threshold that is wrong by anything that matters, and the survivors stay recorded because the alternative is a reader in six months taking four survivors for four gaps |
| [ ] | D453 | A GRID OF XYZ IS NOT A GRID OF COLOURS, AND THE FIRST DRAFT OF THE GATE SCORED THE DIFFERENCE AS AN ERROR | The obvious way to test a conversion is to walk the XYZ cube, and it reported Lab out by 329. It was not: `X = 1.15, Y = 0, Z = 0` is a point in the cube and is nothing anyone can see, and its Lab `a` is 461 -- past `cv-lab-max`, past what a value at 2^24 can be in an i32 at all, and past what css-color-4 has ever needed. nome saturates there and the reference does not, and the difference was being scored as inaccuracy. 6165 OF 29700 GRID POINTS ARE LIKE THAT. The fix is what rule 6 asks a stated domain to be worth: the reference decides whether a point is inside the domain, the ones inside are scored for ACCURACY and the ones outside for SATURATION -- same sign, at the limit, not wrapped. AND THE SAME SHAPE HAS NOW APPEARED THREE TIMES IN THIS FILE: a law that fails is a question about the law as often as about the code. D451's round trip failed because a98 has no foot, D449's bias read 1.5 per cent because the measure was wrong at the bottom of a range, and this one failed because a cube of XYZ is not a set of colours. Each time the repair was a better-stated law and not a looser one |
| [ ] | D454 | BLACK CAME OUT AT MINUS 204 UNITS, AND THE FIX WAS ALGEBRA RATHER THAN A CLAMP | `L = 116·f(Y/Yn) - 16`, and for black `f(0)` is 16/116. At 2^24 that is 2314097 where the exact value is 2314097.2, so 116 times it is 204 units short of the sixteen that is then subtracted, and BLACK'S L IS NEGATIVE. A negative L is not a colour, black is the one colour every implementation agrees about, and 204 units is 1.2e-5 -- a tenth of the last place Chrome prints, so it would have shown. THE OBVIOUS FIX IS A CLAMP AND THE RIGHT ONE IS NOT. Below epsilon `f` is `(kappa·t + 16)/116`, so `116·f - 16` is `kappa·t` EXACTLY -- 116/3132 is 1/27 and the sixteen cancels -- and `cv-lab-light` computes it that way, in one step, with the rounding that caused the problem simply absent. A clamp would have made black black and left every dark colour 204 units low. THE GENERAL RULE THIS IS AN INSTANCE OF: when a rounding shows at a special value, look for the identity that makes the special value exact, because a formula written for the general case usually has one hiding in it -- and it costs a line rather than a branch |
| [ ] | D455 | A CUBE ROOT'S SLOPE IS 155 NEAR NOTHING, SO EVERY ROUNDING BEFORE IT COSTS 370 TIMES ITSELF -- AND HALF OF THEM WERE THE HARNESS'S | OKLab's `a` measured 1.1e-5 for a dark colour where everything else in `nome.convert` was a part in a million, and neither the cube root nor the matrix was the cause. `d(cbrt)/dt` is `1/(3·t^(2/3))`, which at an LMS value of a ten-thousandth is A HUNDRED AND FIFTY-FIVE, and OKLab's second row multiplies what comes out by 2.4: anything rounded BEFORE the root is worth three hundred and seventy times itself after it. TWO ROUNDINGS WERE HAPPENING THERE AND ONLY ONE WAS THE MODULE'S. The module's was rounding LMS to 2^24 before taking the root, and the repair was four bits rather than a redesign -- `cv-mat-fine` answers at the matrix's own 2^28 and `cv-cbrt-fine` takes it, which is a different `rhs` handed to the SAME bisection, since `cv-root3` never forms the cube and so does not care what scale its argument is written at (D447). That was worth a factor of 1.5 and not the sixteen predicted, WHICH IS HOW THE SECOND ONE WAS FOUND: the harness built its input with `int32(X·one)`, which quantises, and then asked the reference about the UNQUANTISED colour -- a unit of difference in the input, through the same 370, is 1.8e-5. Asking the reference about the colour nome was actually given is the honest comparison and not a concession, because a component arrives at 2^24 already. Together 0.001 became 0.0000445, half the last place Chrome prints. THE LESSON IS THE ORDER: the prediction was sixteen and the measurement was 1.5, and the gap was the finding |
| [ ] | D456 | A HUE IS A FRACTION OF A TURN BECAUSE 360 DEGREES DOES NOT FIT, AND IT IS A SERIES BECAUSE A SECOND TABLE WOULD HAVE TO AGREE WITH THE FIRST | LCH and OKLCH are Lab and OKLab in polar form, so what they need is an `atan2` and a `hypot`. `nome.trig` has both AT 64THS OF A DEGREE -- D446 for the third time, since a hue prints as `326.643` and a sixty-fourth of a degree is fifteen times coarser than its last place. THE UNIT IS A TURN AND NOT A DEGREE, and the reason is the type: 360 degrees at 2^24 is 6.04e9 where an i32 stops at 2.15e9. A turn is one, resolves to 2.1e-5 of a degree, and the caller multiplies by 360 where it meets the value layer and changes scale anyway. BY A SERIES AND NOT BY A TABLE: an arctangent table would have to agree with `nome.trigtable`'s sines at every quarter turn, and two tables that must agree are one table and a bug -- which is the argument `nome.pow` makes for deriving its roots of two on the way. Gregory's series, reduced to the first octant by swapping the components and then by 45 degrees so its argument never passes 0.4143, twelve terms, carried at 2^30 for the reason every chain here is (D449). Measured at 0.0000127 OF A DEGREE over 5760 directions at eight magnitudes, which is seventy-nine times finer than the last place printed. AND THE CONVENTION IS NOT `nome.trig`'s, which is worth a sentence because both are CSS's: a gradient's angle has zero pointing UP and turns CLOCKWISE, and a hue has zero along positive `a` and turns towards positive `b`. A hue read with a gradient's convention is ninety degrees out AND mirrored, which is the kind of wrong that looks like a sign error for a while. They are separate functions for that as much as for the scale |
| [ ] | D457 | A SATURATED BLUE HAS A CHROMA OF 131 AND 131 DOES NOT FIT, SO THE Lab FAMILY IS CARRIED IN UNITS OF WHITE | The space graph's round-trip law -- every space returns every colour -- failed for LCH at 0.074 OF A COMPONENT, which is not a rounding and not a corpus disagreement. sRGB blue is `lab(29.57 68.29 -112.03)`, its chroma is 131, and 131 at 2^24 is 2.2e9 where an i32 stops at 2.147e9. THE DOMAIN WAS NOT WIDE ENOUGH FOR A PRIMARY COLOUR, and no widening was available: 127 of one IS the type's limit at that scale. THE FIX IS THE UNIT AND NOT THE SCALE. css-color-4 carries OKLab with white at one and Lab with white at a hundred, which is a historical difference and not a meaningful one, so `nome.convert` carries both the way it carries OKLab: L, a, b and C are fractions of white, and the caller multiplies by a hundred where it meets the value layer and changes scale anyway. Every constant follows -- `116·f - 16` over a hundred is `(29f - 4)/25`, the foot `kappa·t` is `24389·t/2700`, `a` is 5 times a difference of two `f`s rather than 500 times one, and `b` is 2 rather than 200. IT IS MORE ACCURATE AND NOT LESS, because those multipliers are what amplified the roundings: the two spaces went from 0.0000445 to 0.0000004 of white, and the 6165 grid points D453 had to exclude are all inside the domain now. AND ONE TOLERANCE NOW SAYS THE SAME THING ABOUT BOTH: Lab's last printed place is 1e-4 of an L, OKLab's is 1e-6 of an L, and in units of white those are the same number. THE SHAPE IS THE SESSION'S FOURTH: a law failed, the law was right, and the answer was upstream of where it failed |
| [ ] | D458 | A BROWSER IS A SECOND IMPLEMENTATION AND NOT A SECOND AUTHORITY, WHICH IS WHY IT CAN BE ARGUED WITH | Everything in `bb convert` before this scores `nome.convert` against css-color-4's algorithm WRITTEN OUT AGAIN IN THE HARNESS, which proves the arithmetic and not the reading: a formula transcribed wrongly there and implemented to match is self-consistent and wrong in both places. So the last law is Chrome, asked through `color-mix(in <space>, C 100%, C 0%)` -- the only question CSS has for a conversion -- over 324 rows and twelve spaces. D375's RULE CUTS THE OTHER WAY HERE: it says a corpus whose authority is another implementation cannot settle what that implementation is itself choosing, and §14 has already chosen. What a browser adds is a second arithmetic, in doubles, over the same specification. TEN SPACES AGREE TO 2.7e-4 OF WHITE AND TWO TO 8.7e-3, and the two are `a98-rgb` and `prophoto-rgb`, whose transfer functions are steep near nothing: Chrome's matrices are out by about 3e-5 and a pure power's slope near zero is eighteen hundred, so 3e-5 of linear light becomes 0.0087 of an encoded component. THREE ANSWERS ARE EXACT HERE AND NOT THERE, and they are what makes the bound a bound rather than an excuse. White in Lab has `a` and `b` of exactly nothing here and 0.0001881 there. sRGB blue has exactly no green in a98-rgb here -- the two spaces share a blue primary, so their blue columns are PARALLEL and the answer is zero by construction -- and -0.0086929 there. And sRGB white maps to the D65 white point exactly here, where Chrome's Y for it is 0.999965. None of the three is a rounding, and nome's matrices are css-color-4's own rationals to the last bit `bb cxtable` can hold. THE MEASUREMENT IS THE DELIVERABLE: not a pass, but a distance, with a reason for each of its two sizes |
| [ ] | D459 | LAB'S FOOT IS WHERE THE MUTANTS LIVED, BECAUSE A GRID OF XYZ NEVER GOES THERE | Sixteen mutations on the conversion layer caught thirteen at once -- every multiplier, both directions of the white point, the wrong matrix, the missing Bradford, the hub shortcut. THE THREE THAT SURVIVED WERE ALL IN THE SAME PLACE: Lab's straight segment below epsilon. Epsilon is 216/24389, which is 0.008856, and the gate's grid steps X, Y and Z by 0.043 -- so the ONLY point it visits below epsilon is black, where every branch answers nothing and none of them can be told apart. A region that the corpus reaches at exactly one point is a region with no corpus. So the foot is swept on its own, two thousand samples over [0, 0.05], and its join is walked A UNIT AT A TIME two thousand either side, which is D452's device for a threshold in the wrong place. TWO FELL IMMEDIATELY and the third needed the bound tightened, which is the part worth writing down: EPSILON AND KAPPA ARE CHOSEN BY THE CIE SO THE TWO PIECES MEET IN VALUE AND IN SLOPE. At epsilon the foot's slope is 7.787037 and the cube root's is 7.787037 -- the same number to six places -- so a threshold widened by one part in 24389 diverges by only 4.9e-7 over the entire band it wrongly covers. A tolerance of a millionth lets that through and three ten-millionths does not, and the real code measures 3.0e-8, so the tightest bound in the file is still five times what the code needs. THE CONSTANTS ARE SMOOTHER THAN THEIR SPECIFICATION SAYS, which is why a mutation of one of them is so nearly invisible, and which is a thing worth knowing before trusting a corpus to find one |
| [ ] | D460 | THE OVERFLOW TOOL D442 ASKED FOR WORKS, AND THE FIRST THING IT FINDS IS THE PROBES' OWN INTENDED OVERFLOW | D442 parked `-C overflow-checks=on` as the only tool that could catch an i64 overflow, since four two's-complement arms agree about one and the identity gate reports one answer. The tool is one line -- `kin/scripts/check overflow` swaps the Rust arm's flags and changes nothing else, so the module lists, the probe chain and the expected answer stay single copies, which is D442's own lesson applied to its own fix. IT PANICS AT `shape.rs:3219`, ON `acc * 31`. EVERY PROBE IN THE ENGINE HAS ONE: the identity answer is a hash accumulated across a hundred modules, and an i32 hash multiplied by 31 a few hundred times overflows by construction, wraps the same way in four languages, and is exactly why the answer fits in one integer. So the run aborts at the first INTENDED overflow and never reaches an unintended one, and the tool cannot be a gate. WHAT IS MISSING IS A WAY TO SAY `wrapping` IN kin, so that the one place an overflow is meant can be told from the places it is not -- a `kin.lang` change, in the kin repository rather than this one. THE FLAG STAYS AS A DIAGNOSTIC WITH NO `bb` TASK, because a gate that always fails is not a gate, and because whoever takes the kin change should not also have to rediscover how to ask the question. AND THE SHAPE IS THE SESSION'S AGAIN, one level up: the obstacle was not the tool or the engine but the MEASUREMENT's own machinery, which is the fifth time in this session that the thing in the way was the way of looking |
| [ ] | D461 | A LAW WRITTEN TO CATCH DRIFT CAUGHT AN ABSENCE, AND THE ABSENCE WAS A WHOLE COLOUR SPACE | `nome.cssvalues` carries its own tags for the `color()` keywords and `nome.convert` carries its own for the spaces it converts, ordered differently because one is written for a parser and the other for arithmetic. The obvious risk is DRIFT -- a shared index between two modules with different reasons for their order is a coincidence waiting to break -- so the law maps them BY NAME: every keyword the parser knows must have a conversion, the `xyz` alias must resolve to the same tag as `xyz-d65`, and the difference between the two lists must be exactly the four perceptual spaces that have their own functions. ON ITS FIRST RUN IT REPORTED `display-p3-linear`, WHICH `nome.convert` DID NOT HAVE. It is a real space: WPT's `color-computed-color-function.html` tests it seventeen times, Chrome answers `color(display-p3-linear 1 0 0)` for it, and `rec2020-linear` is NOT one -- asked, and refused -- so it is not a pattern that could have been guessed at either. The repair is four lines, because a linear space is the same primaries with the transfer function left off and `cv-lin` already answers the identity by default: the thirteenth tag, and Display P3's matrix in `cv-rgb-mat` and its inverse. THE POINT IS THE SHAPE. The law was written to notice two lists disagreeing in the FUTURE and instead noticed one of them being short today, which is what a law comparing two independently-derived things does and what a law checking one of them against itself cannot. `bb color` had scored all 468 `color()` rows with `display-p3-linear` among them for as long as that corpus has been vendored -- because the PARSER knew it, and nothing until now asked the arithmetic |
| [ ] | D462 | "FUZZY" IS WPT'S OWN WORD AND ITS EPSILON IS 0.01, WHICH SETTLES A QUESTION THIS ROADMAP HAD LEFT OPEN | The four remaining Color 4 files have been described here as GENUINELY FUZZY since they were first listed, as a judgement about what they would need. They are fuzzy in WPT's own vocabulary: every one of their 2376 rows calls `fuzzy_test_computed_color` rather than `test_computed_value`, and `css/support/color-testcommon.js` implements that as `assert_array_approx_equals` with an epsilon DEFAULTING TO 0.01. THE CORPUS SCORES ITSELF WITH A TOLERANCE, which is the same thing D446 and D458 concluded independently for the conversions -- that a gate against six printed digits of a browser's doubles must bound rather than settle -- and it means that conclusion was not a concession but a reading of what the corpus is. AND nome IS ALREADY INSIDE IT: the conversions measure 2.7e-4 of white for ten spaces and 8.7e-3 for the two with a steep foot, against an epsilon of 0.01, with the wider of the two having thirty-five per cent of headroom and the narrower a factor of thirty-seven. THE PRACTICAL CONSEQUENCE IS THE FIRST STEP: `extract.py` looks for `test_computed_value(` and finds none of these files, which is why all four have read as unvendored rather than as unscored. Teaching it the second call is small and is where this resumes. THE MEASUREMENT ALSO REDREW THE JOB: four files are two features, `color-mix()` at 1315 rows across three of them and relative colour syntax at 1063 across three, and the `-none` and `powerless` files are not features at all but the two existing ones asked about their edges |
| [ ] | D463 | `hsl` AND `hwb` ARE COLOUR SPACES BECAUSE css-color-5 SAYS SO, AND THE CORPUS SAYS FOUR MORE THINGS THE PROSE DID NOT | The next item is `color-mix()`, and the first thing it needs is not the mixing: it is that `color-mix(in hsl, …)` names an INTERPOLATION SPACE, so every one of the thirteen `nome.convert` already had has to be able to become an `hsl` or an `hwb` and to come back. NEITHER HAS PRIMARIES OR A WHITE POINT, so neither joins at the hub -- each is a way of writing an sRGB colour and each has ONE edge, to sRGB, which is the whole of css-color-4 §7 and §8. Fifteen spaces now, and the law that the converter's list is the parser's `color()` keywords less the `xyz` alias plus the perceptual four had to be restated as plus SIX, with hsl and hwb named as what they are: not colour spaces in Color 4's sense at all. THREE THINGS HAD TO BE MEASURED RATHER THAN CLAIMED. (a) THE SATURATION IS ILL-CONDITIONED AND THE BOUND HAS TO SAY SO: `s = (max - l)/min(l, 1 - l)`, so the error is `(1 + s)/min(l, 1 - l)` times half a unit, and NEITHER FACTOR IS THE FUNCTION'S DOING -- a lightness a thousandth from an end divides by a thousandth and a colour far outside sRGB has an `s` of three. An absolute bound would have been a bound on the lightness; divided by both it is a unit of 2^24, which is the two roundings there actually are. (b) A SIXTH OF A TURN IS NOT A NUMBER AT 2^24, so four of the six pure hues miss their corner of the sRGB cube by two units where `60deg` is exact at the value layer's million -- the one place the turn convention is worse than CSS's, and stated rather than papered over. (c) AND THE FIRST THREE BOUNDS WERE MEASURING THE HARNESS: scoring against the unrounded tenth the loop meant, rather than against the `at(0.1)` the converter was given, called the question's own rounding an error and made hsl look three times worse than it is. That is D456's finding arriving from the other side, which is why it is written here again. AND THE READING IS CHECKED TWICE OVER, because a formula transcribed wrongly in the harness and implemented to match is self-consistent and wrong in both: `nome.cssvalues` has written `hsl()` and `hwb()` out of `m1` and `m2` since Color 3, which is the OTHER formulation of the same rule, and a `big.Rat` third party settles the difference -- every byte of both within one of the exact answer over 2592 colours, and ALL 64 DISAGREEMENTS TIES AT A HALF BYTE, `hwb(350deg 40% 40%)` being 13/30 of blue and 110.5 of 255 exactly. AND READING THE CORPUS FOR THIS FOUND FOUR THINGS THE ROADMAP HAD WRONG, all in `color-computed-color-mix-function.html`: `color-mix()` takes N COLOURS AND NOT TWO (`color-mix(in srgb, red, green, blue)`), it takes ONE (`color-mix(in srgb, red 50%)` is `color(srgb 1 0 0 / 0.5)`), THE INTERPOLATION METHOD IS OPTIONAL AND DEFAULTS TO OKLab in the file's own words, and A MIX IN `hsl` SERIALISES AS `color(srgb ...)` AND NOT AS `rgb(...)` -- unless a component of the result is missing, and then it stays `hsl(...)`. The file also states 1000 rows and not the 511 D462 counted, because `extract.py`'s loop splitter breaks on `["", "in oklab, "]`: a comma inside a string. D462's table was a count of a file this extractor cannot yet read, which is exactly the kind of number that has to be re-measured once it can |
| [ ] | D464 | `color-mix()` IS A FOLD AND NOT AN AVERAGE, AND AN i64 THAT OVERFLOWED TOOK A COLOUR HALF A TURN AWAY | `nome.mix` is css-color-5 §3.3 and css-color-4 §13 together and adds NO COLOUR SCIENCE: fifteen spaces and the conversions between them are `nome.convert`'s, and what this module adds is bookkeeping. The bookkeeping is where the rules are. THE SPECIFICATION'S ALGORITHM IS A LEFT FOLD OF BINARY MIXES, which reads like an implementation detail and is not: `color-mix(in srgb, red, green, blue)` is a third each, and `color-mix(in srgb, red 0%, green 0%, blue 0%)` is A QUARTER, A QUARTER AND A HALF -- because a pair whose percentages sum to nothing mixes at a half, and the result of that carries the pair's WHOLE WEIGHT into the next step. An implementation that averaged N colours would answer the first row and fail the second, and the roadmap had been describing `color-mix()` as a two-colour function for eight items. THE ALPHA MULTIPLIER IS `min(total, one)`, which makes two rules one: a mix whose percentages sum to less than a hundred is transparent in proportion, and a mix whose percentages are all nothing is transparent entirely. THE SHARES TELESCOPE RATHER THAN DIVIDING, because a third of 2^24 is not a number: three rounded thirds are one unit short of one, and a mix of a colour with itself would not be that colour. THE ANALOGOUS SET IS THE RULE WITH TEETH: a missing component crosses a conversion when its CATEGORY does, and when it does not, what crosses is the whole set of components with no category in common -- `oklab(0.1 none none)` in OKLCH is `oklch(0.1 none none)` and not `oklch(0.1 0 0)`, and `hwb(none none none)` is `hsl(none none none)` because whiteness and blackness have no category at all. HALF A SET IS NOT A SET, which the corpus states beside it. AND THE BUG WORTH RECORDING IS AN OVERFLOW: `mx-div` tested the sign of its answer by the PRODUCT of numerator and divisor, which for a value at 2^24 divided by 2^24 is 1.4e21 and not an i64. A hue interpolated with itself came back a unit light; three steps of that made `h1 < h2` true; and `decreasing` added a whole turn, putting a colour mixed with itself half a turn away. IT WAS CAUGHT BY THE LAW THAT A COLOUR MIXED WITH ITSELF IS THAT COLOUR EXACTLY -- a law that needs no reference and admits no tolerance -- and SPEC §7.1 rule 2 had already said an i64 that overflows is a bug and not a wrap. `bb check overflow`, the diagnostic D460 left in place, is the tool that would have found it without the law. FINALLY `longer hue` IS THE EXCEPTION THAT IS NOT ONE: a colour mixed with itself the long way round is the OPPOSITE hue, because the arc of at least half a turn between a hue and itself is the whole circle, and the first draft of that law skipped `longer` before it was written down as what `longer` means |
| [ ] | D465 | `color-mix()` ANSWERS 1741 ROWS AND FOUR OF ITS FIVE FAILURES WERE RULES I HAD READ AS TIDY-UPS | The parser, the serialisation, the extractor and three vendored files: `bb color` 5786 -> **7527 of 7527**. What is worth recording is not that it works but WHAT THE CORPUS TAUGHT, because four of the five things that were wrong were places where a specification sentence read like housekeeping. (1) hwb HAS ITS OWN HUE. css-color-4 gives it `rgbToHue`, whose comment says `potential negative saturation is ignored`, where `rgbToHsl` turns a negative saturation around by adding half a turn -- so a colour OUTSIDE sRGB has one hue in hsl and another in hwb, half a turn apart, and folding the two into one function swapped the red and the green of every `color-mix(in hwb, lch(...))`. (2) A POLAR SPACE AND ITS RECTANGULAR TWIN ARE ONE STEP AND NOT A TRIP THROUGH THE HUB, which §9.5 and §9.6 define directly and §11.2 implies: through XYZ, `oklab(0 0.1 0)` comes back with a `b` of a millionth, which is a hue of 359.94 where the corpus asks for nought. (3) STEP TWO OF §13 IS NOT A NO-OP, and I had written a paragraph saying it was. Making the SOURCE's powerless hue missing changes nothing on its own -- but §4.4.1 sets the COLOURFULNESS to zero when the hue goes, and a colour within epsilon of grey is not grey until it does: `color-mix(in hwb, lch(20 0.0015 180))` is exactly grey afterwards, so its whiteness and blackness add to a hundred exactly, so ITS hue is powerless too, and twenty-five rows turn on that. (4) THE EPSILONS ROUND RATHER THAN TRUNCATE. None of 1e-5, 1.5e-5 and 4e-6 is a number at 2^24, and the corpus writes rows that sit on each boundary EXACTLY -- `hwb(180 49.999% 50%)`, `lch(20 0.0015 180)`, `oklch(0.2 0.000004 180)` -- so a threshold truncated puts all three on the wrong side by one unit. SPEC §7.1 rule 4 already said which way to round. AND THE FIFTH WAS A REPRESENTATION: `parse-color` resolved `hsl()` to the three bytes it computes to and forgot the components, which is the computed value and is not enough, because a mix happens in the space the colour was WRITTEN in -- `hsl(180 0% 50%)` mixed in hsl keeps the hue its author wrote and a grey read off three bytes has none. The nine-cell answer is now what `hsl()` and `hwb()` always give, and the flag for a missing component moved from the LENGTH of the answer to the MASK, which is what it always meant. WHAT IS LEFT IS SEVENTEEN ROWS AND THEY ARE EXCLUDED BY NAME: the hue of a colour a part in a hundred thousand from grey, where a chroma of 251 units of 2^24 is computed by a chain that rounds twenty of them. That is a degree and a quarter where the corpus allows a hundredth -- and it is the SIGNAL that is small and not the error, the same arithmetic being within 4.6e-6 of a component everywhere else in `bb convert`. An eighteenth is excluded because `assert_array_approx_equals` subtracts 359.99999992 from 0 and gets 360 |
| [ ] | D466 | RELATIVE COLOUR SYNTAX COST ONE NEW IDEA, AND THE CORPUS THAT CAME WITH IT FOUND A NAMED COLOUR MISSING AND A TRANSFER FUNCTION SUPERSEDED | `rgb(from red r g b)` converts its origin into the function's own space and binds the components as keywords, which is the only place in the `<color>` grammar where an identifier means a number. THE CONVERSION AND THE ANSWER ARE `color-mix()`'s, to the letter: `mx-into` for the carry-forward and the powerless rule, `mix-answer` for the result -- which is why a relative colour in a legacy space comes out `color(srgb ...)` at full precision and does NOT round to a byte, and stays in its own space when a component of the result is missing. THE ONE NEW IDEA IS WHERE THE BINDING LIVES, and it lives in `mctx`: the arena that already carries the context a value is resolved in -- a font size, a viewport, a percentage basis -- and is already threaded through every channel reader and through `eval-math`. Eight cells on the end of it, saved and restored around the nested parse. The alternative was a new parameter on five colour functions and on `parse-color-range`, which is public and has callers, and it would not have reached `calc()` at all. AND `chan-is-none` IS WHERE IT PAYS: a keyword bound to a missing component answers THAT question the way the literal `none` does, so `chan-slot`, `hue-slot` and `hue-or-zero` all handle a missing origin component without knowing relative colours exist. THEN THE FILE FOUND TWO THINGS NOBODY WAS LOOKING FOR. (a) `rebeccapurple` IS NOT IN THE TABLE, because the table is generated from the Color 3 keyword corpus and `rebeccapurple` is a Color 4 addition -- and WPT's own `color-computed-named-color.html` does not test it either. What states it is this file, sideways: `rgb(from rebeccapurple r g b)` is `color(srgb 0.4 0.2 0.6)`, which is 102, 51, 153. The generator's rule -- a name missing from the corpus is a test that fails rather than a colour that quietly does not exist -- did exactly what it says. (b) AND REC.2020'S TRANSFER FUNCTION HAS BEEN REPLACED. css-color-4 §14's `lin_2020` is now the `Reference electro-optical transfer function from Rec. ITU-R BT.1886 Annex 1`, which is `sign · |c|^2.4` and nothing else, where it used to be the BT.2020 OETF with an alpha of 1.09929682680944 and a beta of 0.018053968510807. The two differ by a LOT: at a component of 0.5 the old curve gives 0.260 of linear light and the new one 0.190. `color(from color(rec2020 0.25 0.5 0.75) srgb r g b)` is `color(srgb -0.328686 0.491201 0.76185)` in the corpus, which is the new curve to the last printed digit, and nome answered the old one to the last digit too. THE BROWSER THAT WROTE `chromeconv.json` STILL ANSWERS THE OLD CURVE, within 4e-5 -- so the gate that bounded twelve spaces against it now bounds ELEVEN, and Rec.2020 is measured separately at 0.273 with a law that FAILS THE DAY THE BROWSER CATCHES UP, because that is the day to regenerate the file. D375 cuts the way it cut for the conversions: §14 has specified the arithmetic, so a browser is an implementation of it and not an authority over it. AND THE CHANGE HAD A CONSEQUENCE THE GATE FOUND ON ITS OWN: Rec.2020 now has NO LINEAR FOOT, so it joins a98-rgb as a space that loses a small component -- under 12275 units of 2^24, where a98's floor is 6350 -- and the law that said `a98-rgb is the one that loses a small component` failed and had to be told there are two. Every constant in `nome.convert` is an exact rational now, alpha and beta having been the only two decimals |
| [ ] | D467 | A RELATIVE COLOUR'S KEYWORD INSIDE A `calc()` TRAVELS AS A KIND, AND FINDING THAT OUT FOUND AN OVERFLOW THE MATH LAYER HAD DOCUMENTED AND NOT ENFORCED | `rgb(from red calc(r + 1) g b)` needs the shunting yard to admit an identifier it would otherwise refuse, and the obvious way -- look the keyword up and push its value -- does not work: `run-math` TAKES A TOKEN RANGE AND NOTHING ELSE. It runs before evaluation and has no context, so it cannot ask whether `r` names a component of the bound space or is a stranger. SO THE KEYWORD TRAVELS AS A KIND: the yard pushes a `pg-dim` whose kind is a new `lk-rel` and whose VALUE IS THE LETTER, and `eval-math` -- which does have the context -- resolves letter-and-space to a slot and refuses when there is none. That is exactly the division of labour `dim-resolvable` already keeps for a length whose unit the context cannot resolve, which is why the shape was already in the file; the alternative was threading `mctx` through `parse-math`, `parse-math-range` and `run-math`, all three public with callers outside this file. AND THE 155 ROWS FOUND TWO ARITHMETIC LIMITS, both of which SPEC §7.1 rule 2 had already ruled on. (a) `mul-one` SPLITS BOTH OPERANDS AT A THOUSAND and its own paragraph states the domain -- `Every partial fits an i32 for any a*b below two thousand million million` -- and nothing enforced it. `ah·bh` IS the answer's whole part, so a product past the domain wrapped, and `lch(from blue calc((49.44 - l) * infinity) 0 0)` came back NOTHING where the corpus asks for a hundred: nineteen point nine times two thousand million is twenty times the domain. It saturates now. THAT BUG WAS REACHABLE ONLY THROUGH RELATIVE COLOUR SYNTAX, because nothing else multiplies a resolved component by one. (b) AND A PERCENTAGE PAST 2147 PER CENT IS REFUSED rather than wrapped, which is the same rule from the other side: the math layer carries a percentage as a FRACTION and this file carries one at ONE PER CENT, so the crossing multiplies by a hundred -- and `color(from color(xyz 7 -20.5 100) xyz calc(x * 100%) …)` asks for ten thousand per cent, because `x` is a hundred and a hundred as a fraction IS ten thousand per cent. SPEC §7's own answer for a value it cannot carry is that the declaration is invalid, which is what a NaN already gets. Three rows are excluded by name and the limit is stated with them |
| [ ] | D468 | `contrast-color()` IS TWO SENTENCES OF SPECIFICATION AND A CHOICE, AND THE CHOICE IS NAMED RATHER THAN HIDDEN | css-color-5 §8 says the answer is WHITE OR BLACK, whichever contrasts more with the argument used as a background, and WHITE when the two contrast equally -- and then says `The precise color contrast algorithm for determining whether to output a light or dark color is UA-defined at this level`. WPT says the same thing from the other end by accepting EITHER answer for every one of its seventeen rows. SO THE FUNCTION IS IMPLEMENTABLE AND THE CORPUS IS NOT A GATE, which is the split this item had already reasoned to and had left as a conditional: a corpus that cannot be failed is not a gate, and D430 says a file yielding nothing does not belong in `wpt/`. WHAT WAS NEW IS THAT AN ENGINE WHICH REFUSES `contrast-color(red)` IS REFUSING A VALID DECLARATION, which is worse than choosing an algorithm and saying so. THE ALGORITHM IS WCAG 2.1 §1.4.3's CONTRAST RATIO, and §8 advises against exactly that -- `UAs are advised to not simply use the WCAG 2.1 ... algorithm, as it has several known issues` -- in the SAME BREATH as requiring that the answer still meet it for AA large text. It is chosen because it is the only algorithm anyone has written down that the specification also names as the floor: a choice that satisfies the stated requirement, taken in the absence of a stated preference, and recorded so that a better one replaces it rather than surprising someone. AND TWO THINGS FELL OUT THAT ARE WORTH THE RECORD. (a) THE LUMINANCE NEEDED NO ARITHMETIC: WCAG's relative luminance is `0.2126R + 0.7152G + 0.0722B` over linear-light sRGB, and those three numbers ARE the middle row of `nome.cxtable`'s sRGB-to-XYZ, so the luminance is the Y of CIE XYZ and `cv-convert` already answers it. (b) AND THE COMPARISON IS EXACT WITH NO SQUARE ROOT: white wins when `1.05/(L + 0.05) >= (L + 0.05)/0.05`, which rearranges to `(20L + one)^2 <= 21·one^2` -- integers throughout, and the TIE FALLS TO WHITE because the inequality is not strict, which is css-color-5's own tie-break arrived at rather than special-cased. The gate scores what is actually constrained over the corpus's own seventeen inputs: black or white, the tie, and the floor, which is met at worst at 5.32 to one where AA large text is 3. Two of the seventeen are named rather than dropped -- `currentcolor` is the cascade's question and `buttonface` is a system colour this build does not have |
| [ ] | D469 | TWELVE MATH FUNCTIONS EXISTED WITH NO CALLER, AND THE GAP WAS A NAME TABLE | `nome.mathfn` has had `sqrt`, `pow`, `hypot`, `exp`, `log` and the six trigonometric functions since D422, gated at `bb mathfn` and measured -- and `calc(sin(pi / 4) * 100)` was refused, because `math-name` knew nine OTHER function names and stopped. The arithmetic was there; the way in was not. THE DEFERRAL IN `extract.py` SAID `which the math layer does not have`, WHICH WAS FALSE, and it went uncorrected through two sessions because nothing asks a deferral to justify itself. A deferral is a claim like any other and this roadmap's own rule -- an exclusion that is invisible is a corpus chosen to agree with the implementation -- applies to the REASON and not only to the count. WHAT THE WIRING ACTUALLY COST is twelve opcodes, twelve name comparisons that all fit the four- and five-code-point helpers already in the file, four arity entries, and five evaluators. THE SCALE CROSSING IS THE INTERESTING PART AND IS NOT THE LIMIT: `nome.mathfn` works at 65536 because `nome.trig` and `nome.pow` do and the value layer works at a million, so 65536 resolves 1.5e-5 where a million resolves 1e-6 -- and mathfn's own measured error is 3.8e-4 for a sine, TWENTY TIMES the crossing. Saying which of the two is the limit is what SPEC §7.1 rule 1 asks of a module that mixes scales. AND THE SORTS ARE THE OTHER HALF: §10.4 says a trigonometric function reads a NUMBER as radians and an ANGLE as itself, which is the only place in `nome.cssvalues` where a sort chooses a CONVERSION rather than a result, and §10.5's inverses take a number and answer an angle -- so `acos(1) + 5` is invalid for the right reason, an angle plus a number, and was first time. TEN OF THE CORPUS'S TWELVE ROWS PASSED IMMEDIATELY AND THE OTHER TWO REACHED AN OPEN ITEM: `sin(l * (50rad / 50))` is `sin(50rad)`, fifty radians is 2864.79 degrees, and an angle is carried in degrees at a million where an i32 stops at 2147 -- so the multiplication clamps at 1200 before the sine sees it. That is P2.11's `A large rotation`, which has been open since the angle sort arrived and now has a corpus that reaches it |
| [ ] | D470 | THE BOUNDARY THAT WAS NOT THERE: `hypot()` AND `atan2()` ARE SCALE-FREE AND THE CROSSING WAS PURE LOSS | The item said a length could not go through `hypot()` or `atan2()` because `nome.mathfn` works at 65536 and a length is carried at a sixty-fourth of a pixel, so crossing THAT would be a different boundary with a different domain. The premise was right and the conclusion was wrong: THERE IS NO CROSSING TO MAKE. `hypot()` is homogeneous of degree one -- the square root of a sum of squares scales exactly as its arguments do -- and `atan2()` reads an angle off a RATIO, `tg-atan2` bisecting against the sine table on the SIGN OF A CROSS PRODUCT, which does not care how large the two are, only how they compare. So both take their arguments in whatever scale they arrived in and answer in it. §10.7's own example is exact as a result: `hypot(30px, 40px)` is 3200 sixty-fourths of a pixel, not 3199 and not 3201. AND IT IS FIFTEEN TIMES MORE ACCURATE FOR A PLAIN NUMBER, which is the part worth keeping: the crossing to 65536 and back had been pure loss for the case it was written for, a million being finer than 65536 and the arithmetic in between needing neither. `pow()` genuinely cannot, because an exponent has no unit to be homogeneous in, and that asymmetry is now the comment that separates the two. THE OTHER HALF IS A REFUSAL: a mixture of sorts -- `hypot(1px, 2)`, `atan2(1px, 1)` -- is invalid, because a ratio of a length to a number is not an angle and a length and a number have no common square. THE LESSON IS THE SHAPE OF THE FIRST ANSWER. `mf-down` and `mf-up` were written for `sin()` and `pow()`, which do need them, and then applied to every function in the group because that is what a boundary looks like once it exists. Asking which functions actually need it is a question nobody asks of a helper that already works |
| [ ] | D471 | `revert-layer` IS `revert` WITH ONE DIMENSION SWAPPED, AND A LAYER IS THE BOTTOM THOUSAND OF THE RANK | The line said `revert-layer` could not be answered because it rolls back to a previous cascade LAYER and the style arena carries the winner per ORIGIN. That was a true statement of what was missing and it made the job sound bigger than it was. CSS Cascading 5 defines the keyword in one sentence -- it "rolls back the cascade similar to `revert`, except it works by cascade layer rather than by cascade origin" -- and that sentence IS the implementation: `cv-specified` gained a SECOND CEILING, on the layer instead of on the origin, and the two moves are one move a dimension apart. When the layer dimension runs out the origin one is what is left, which is the spec's own fallback and is written as a fall-through into the `revert` arm rather than as a copy of it. THE PART WORTH RECORDING IS WHERE A LAYER LIVES: it is not a number the cascade keeps beside the rank, it IS the rank -- `cc-rank` packs origin, importance, context, the `style` tier and the layer into one comparable integer, and the layer is its bottom thousand. So "the winner of one layer" is the winner of one RANK, `cc-winner-at` is `cc-winner-in` one step down, and the style arena keeps a third kind of row, one per distinct rank, exactly as it already keeps one per origin. The unpacking (`cc-rank-layer`, `cc-rank-above`) lives in `nome.cascade` beside the packing, because a multiplier in two files is a multiplier that can drift. AND THE TWO CASES THAT LOOK LIKE SPECIAL CASES ARE NOT. Unlayered styles are the TOP layer slot, so a `revert-layer` written outside every layer rolls back to the LAST layer rather than to the previous origin; and `cc-rank` reverses the slot for an important declaration, so an important `revert-layer` rolls back to the LATER-written layer. Both fall out of `<` on the bottom slice, and nothing in the walk knows that unlayered styles or `!important` exist -- which is the same sentence the cascade's ordering was already built on. Nine corpus rows, `bb computed` 102 of 102, and both shortcuts measured: answering it as `revert` turns six of the nine red, answering it as `unset` turns eight |
| [ ] | D472 | THE `font-size` KEYWORD TABLE IS TYPED, BECAUSE NOBODY PUBLISHES IT | The line asked for "either a source to generate from or an explicit decision to type it", and the answer is the second, for a reason worth writing down: mdn/data and w3c/webref both publish the GRAMMAR -- that `<absolute-size>` is one of eight words -- and NEITHER publishes what the eight words mean. The scaling factors live in CSS Fonts 4 §3.1's own table and in no machine-readable file nome vendors or could vendor. So there is nothing to generate from, and eight rationals with a corpus row apiece is a table nobody has to maintain: 3/5, 3/4, 8/9, 1, 6/5, 3/2, 2 and 3 of the user's medium size, with `larger` and `smaller` at 6/5 and 5/6 of the PARENT. AND THE SPEC'S FACTORS ARE NOT WHAT A BROWSER ANSWERS, which is the part that had to be decided rather than looked up: every engine carries its own integer table instead -- 13px for `small` at a medium of 16, where 8/9 is 14.22px -- and §3.1 says in as many words that a user agent MAY compute differently, to accommodate a minimum font size. So the browsers are CHOOSING and the spec is STATING, which is exactly D375's rule, and what is implemented is the stated table. A print engine has no minimum font size to accommodate and no reason to diverge deterministically. THE SPELLING IS FIVE WORDS AND NOT TEN: eight of the ten keywords are a base word behind a count of `x`s, so `fs-keyword-id` counts the `x`s, steps the hyphen, and matches `small`, `large` or `medium` -- and the count is also what refuses `xxx-small` and `x-medium`, which are not keywords and get no rule of their own. Code point by code point through `name-cp`, so `\78 -large` is `x-large`, the same door `none` and `currentcolor` go through. Mutating `larger` and `smaller` to scale against medium rather than the parent turns two rows red |
| [ ] | D473 | THE END-TO-END GATE LEARNED TO SAY THINGS THAT ARE NOT LENGTHS, AND THE POINT WAS THE CONTEXT | `bb absolute` printed `?no length` for every computed value that was not a number of pixels, which meant the colour path -- which existed and was green -- was gated only by `bb color`, and `bb color` asks the value layer about a BARE STRING at a fixed sixteen-pixel context. That is the gap: only a document has an element with a font size of its own, so only end to end can the context a colour resolves against be WRONG. Two rows are the whole argument -- `color: rgb(calc(sign(1em - 10px) * 255), 0, 0)` is red under `font-size: 20px` and black under `font-size: 5px`, the same declaration answering differently because the element it was written on is different. A keyword computes to itself (`display: block` is `block`), `initial` now prints what the 495-row property table spells rather than a placeholder saying there was one (`height` is `auto`, `color` is `canvastext`), and `revert` on a keyword property ties the cascade's own machinery to the end-to-end path. THE SERIALISER MOVED TO A SHARED FILE, `kin/scripts/valuefmt.go`, which `bb color`, `bb computed` and `bb absolute` all compile: every rule about how a colour is written -- six significant digits, `none` for a missing component, the `/ a` that disappears at an alpha of one -- lives there once, because two copies would be a difference in the HARNESS able to look like a difference in the ENGINE. AND THE WIDENING IS OF WHAT THE GATE CAN SAY, NOT OF WHAT IT WILL ACCEPT: the keyword case takes one IDENT token and nothing else, so `10px 20px` does not become text and a row cannot pass by echoing what was written; anything else is still `?no length`. Eleven rows, 66 of 66 |
| [ ] | D474 | `currentcolor` FOLLOWS COLOR 4, AND THE VENDORED SPEC DATA SETTLED IT | The line said the two specs describe the computed value differently and that picking by guess was not on. It did not need a guess: `test/props/webref/css-color.json` carries css-color-4's own prose for the keyword -- "the keyword currentcolor represents value of the color property on the same element ... ITS USED VALUE IS DETERMINED BY RESOLVING COLOR VALUES" -- which is Color 4's rule in the spec's own words. So it computes to ITSELF and is resolved at used-value time, where Color 3 made the computed value the computed `color`. The difference is observable and is which colour an inheriting child resolves: with `#a { color: red; caret-color: currentcolor }` over a child whose `color` is blue, Color 3 freezes the parent's red into the child and Color 4 keeps the keyword, so the child resolves its own blue. ON `color` ITSELF BOTH SPECS AGREE and the reason is that the keyword is the value of `color` on the same element, which on `color` would be a definition of itself -- so it is treated as `color: inherit`. That is answered as `wk-inherit` in `values/which-wide-on` rather than carried as a sixth keyword code, which is the same sentence said once: the specified-value walk already knows what `inherit` does and does not learn a rule it could then get wrong. THE THREE WPT ROWS STAY DEFERRED IN `test/color4` AND THAT IS THE ANSWER RATHER THAN THE LACK OF ONE: the value layer has no document, and the rows are about a CONTAINER -- `#container { color: rgb(255, 0, 0) }` with the row asking what `currentcolor` computes to on the target. Resolving them in the colour harness would mean the HARNESS applying the cascade rule and the engine proving nothing, so the row is transcribed into `test/absolute`, where there is a document, and the deferral's reason now names where it went. Mutating the property test off turns two rows red |
| [ ] | D475 | THE `||` SHORTHANDS NEEDED NO PER-PROPERTY EXPANDER, BECAUSE THE MATCHER ALREADY DECIDES WHICH COMPONENT IS WHOSE | The line listed `border` among the irregular shorthands that each want an expander of their own, and eleven of them did not. `A || B || ...` is CSS Values' "one or more, in any order", so the components partition into CONTIGUOUS RUNS, one per longhand, and the only hard question is which run belongs to which longhand -- which is a question about THE LONGHANDS' OWN GRAMMARS, and `nome.values` had already compiled those. `match-node` replaces a SET of input positions with the set reachable from it, so starting it at a position other than nought asks "how far can `border-style` get from here", and that is the entire rule: `nome.shorthand` searches the orderings and the matcher decides each one. There is no second opinion anywhere about what a `<line-style>` is, which is the property worth having -- a per-property expander would have been a second one. `properties.py` derives the shape from the syntax, accepting operands that name a longhand outright (`<'column-rule-width'>`) and operands that name a TYPE matched on its last word (`<line-width>` to `border-top-width`), a bijection or nothing. AN OMITTED LONGHAND IS A DECLARATION AND NOT AN ABSENCE, which is the part that needed a representation: `border: solid` must BEAT an earlier `border-width: 5px` rather than leave it standing, and the longhand it supplies has no text anywhere in the stylesheet to point at. It carries an EMPTY VALUE RANGE, and `values/decl-wide` reads a range of nothing as `initial`. That collides with a real case and the collision is resolved by ORDER rather than by a second sentinel: `scrollbar-gutter:` with nothing after it is a declaration an author can write and WPT asks about, and the validity pass calls it invalid -- and the expansion that makes empty ranges runs after that pass has pruned, so no declaration is ever read both ways. A shorthand whose own value is an empty range spreads it to every longhand whatever the shape, which is what makes `border: solid` reach the four sides through `border-width`. AND AN AMBIGUOUS VALUE IS LEFT ALONE: `none` is a `<'list-style-type'>` and a `<'list-style-image'>` and the two readings differ in what the OTHER longhand gets, so `solve` COUNTS the partitions rather than stopping at the first and expands only when there is exactly one -- css-lists has a sentence about `list-style: none` that a generic rule does not, and it is now an item of its own. Mutations: taking the first partition turns one row red, skipping the omitted longhands turns two |
| [ ] | D476 | THE FIRST PER-PROPERTY SHORTHAND RULE, AND KIN LEARNED TO NAME A PROPERTY | `list-style: none` is the case the generic `||` search cannot settle: `none` is a `<'list-style-type'>` and it is a `<'list-style-image'>`, the two readings differ in what the OTHER longhand gets -- under one of them the type is left at `disc` -- and no grammar anywhere says which. css-lists does: a value of `none` for `list-style` sets BOTH to `none`. IT IS WRITTEN AS THAT SENTENCE AND NOT AS A TIE-BREAK, which is the difference worth recording. A tie-break ("the earlier longhand wins") would have answered this row and would have been a rule about nothing, applied silently to every future ambiguity in every other `||` shorthand. Instead the search is re-run with `list-style-image` RULED OUT -- that is what forces the `none` onto the type -- and the image is then given the same run back ONLY IF ITS OWN GRAMMAR ACCEPTS IT. So `list-style: square` leaves the image alone, `list-style: url(x) none` has one reading and never reaches the rule at all, and only a value both longhands could have taken goes to both. AND KIN CAN NAME A PROPERTY NOW, which this needed and `currentcolor` had fudged: a row index is not a constant anyone writes, because the property table is generated and a new standard property shifts every row after it -- but kin has no string literal to look one up with, and a rule about ONE property has to say which. `properties.py` emits the handful of rows kin's rules are about (`color`, `list-style`, `list-style-image`) as named functions, so the numbers stay a DERIVED fact; `nome.propname` re-exports them. That also took the `color` row back out of three hosts, which had each been looking it up to pass into `decl-wide`. A THIRD ANSWER FROM THE MATCHER: `fits` now says yes, no, or CANNOT SAY, and a cannot-say refuses the whole expansion rather than ruling the longhand out -- an unchecked terminal means nome does not know how many readings there are, and how many readings there are is the thing being counted. No row reaches it today (none of the eleven `||` shorthands has a longhand whose grammar touches one of the seven unchecked terminals) and the mutation that swaps the two tests turns nothing red, which is recorded rather than glossed: it is written that way round because the other way is wrong the moment one does. Turning the `list-style` rule off turns three rows red |
| [ ] | D477 | mdn's LONGHAND ARRAY WENT STALE AND THE SAME FILE'S SYNTAX DID NOT | The line said `text-decoration` wanted "either a newer data file or the longhand named here", and it wanted neither. mdn/data records which longhands a shorthand expands into as an array in the `initial` field -- the one field webref does not have, and the whole reason the property table comes from mdn at all -- and for `text-decoration` that array lists three while the SAME FILE'S `syntax` field names four: `<'text-decoration-line'> || <'text-decoration-style'> || <'text-decoration-color'> || <'text-decoration-thickness'>`. The array never gained the fourth; the syntax has it. So a `||` syntax whose operands name PROPERTIES rather than types is a longhand list stated outright, and it is preferred -- ONLY WHEN IT IS A SUPERSET of the array, which is the asymmetry that makes this safe rather than clever: the rule can add a longhand the array forgot and can never contradict one it has, and the assertion is what enforces it. Exactly one property is affected, which is checked rather than assumed. THE LESSON IS ABOUT WHAT A DATA FILE IS AUTHORITATIVE FOR. The argument for mdn over webref was one field, and that field turns out to be a CACHE of something the grammar already says -- for the `<'name'>` form of `||`, anyway. It is not a general replacement: a box shorthand's syntax is `<X>{1,4}` and names nothing, and a `<line-width>` operand names a type rather than a property. But where the syntax does name the longhands it is the better copy of the same fact, and preferring it costs nothing and caught one error |
| [ ] | D478 | AN INDEX WHOSE SCAN IS STILL THE DEFINITION, AND IT CAUGHT TWO THINGS THE SCAN HAD BEEN HIDING | `sv-find` was a scan over the whole style arena, and every lookup fixes an element and a property with one lookup per (element, property) per step of the walk -- so the cascade was quadratic in the document. `sv-index` builds a chain per (element, property), which is the only key any reader has. THE SHAPE THAT MATTERS IS THAT AN EMPTY INDEX ARENA IS THE SCAN: `sv-first` and `sv-step` are the entire difference between the two traversals, both readers go through ONE loop body, and `sv-agree` asks every key the arena holds both ways and requires the same answer. So the index cannot quietly become the meaning -- a gate that only ran the fast path would be a gate for whatever the fast path happened to do -- and the roadmap's claim that it could be "added without any caller noticing" is true in the sense that matters: a caller passing an empty arena gets exactly the old behaviour. The chain is built BACKWARDS so it comes out in arena order, because nothing should ever add two rows with the same key but "should" is not a reason for the two traversals to differ. AND IT FOUND TWO THINGS ON ITS FIRST RUN. First, a duplicate: `bb computed` collected every custom property twice -- once because the case asked about it and once because every custom property is collected for `var()` -- so two rows shared a key, the walk took the first and the index took the other. The arena's contract is one row per key and the harness now keeps it. Second, and worse, the identity probe had been mixing a MISALIGNED ARENA for as long as it existed: `cells-drop` takes a cell count and `sv-count` answers rows, so the probe restored the arena to an eighth of its intended length and every row after the first straddled two. Four languages agreed on the resulting number, which is all a probe is ever asked, so nothing was red -- and `sv-agree`, which walks the arena ROW BY ROW rather than asking about one key, read a rank where a property goes and indexed off the end of the property table in all four at once. THE LESSON IS WHAT A PROBE CHECKS: an identity probe asserts that four languages agree, not that the thing they agree on is meaningful, and a probe that feeds itself garbage passes. What caught it was a second reader of the same arena with a different access pattern |
| [ ] | D479 | SIX SHORTHANDS FOR FREE, BECAUSE A SYNTAX CAN BE AN ALIAS | `border-block` is `<'border-top'>` and nothing else -- its grammar IS `border-top`'s -- and the same holds for `border-inline` and the four one-sided logical forms. The shape rule read each property's own `syntax` field, saw a single reference where it wanted a combinator, and left all six as shape 0. Following the alias makes them `||` shorthands with no new machinery at all: the type-tail match that names `border-top-width` from `<line-width>` names `border-block-width` from the same operand, because the rule is about the longhand's LAST word and not about its first. Eighteen `||` shorthands now. The resolution is BOUNDED at four steps rather than trusted, because a data file that says `a: <'b'>` and `b: <'a'>` is a file and not an impossibility. WHAT IS LEFT IS TWO DECISIONS AND A PILE, and the roadmap now says which is which rather than listing thirteen properties as one item. The first is A VALUE THAT IS NOT A RANGE OF THE SHEET'S OWN TOKENS: an empty range already means `initial`, but `flex: 1` needs `flex-basis: 0%`, which is not that longhand's initial value and appears nowhere in the stylesheet, and `border-radius: 1px / 2px` needs one longhand to carry TWO ranges that are not adjacent. `background` and `mask` need a comma-joined list per longhand, which is the same problem again. Until there is a way to say those, those four cannot be expanded at all -- and a shorthand left unexpanded is a missing style rather than a wrong one, which is why that is a tolerable place to stop. The second is A GRAMMAR-DIRECTED EXPANDER: ten more shorthands separate their segments with a top-level `/`, and which segment belongs to which longhand is a question about the SHORTHAND'S grammar, where `||` was a question about the longhands'. `match-node` answers reachability and not which operand consumed what, so it wants a second walker that records the `<'longhand'>` references it passes through -- and the link it needs is already there: `gram-entry` says which entries are property grammars and `prop-grammar-at` gives each longhand's, so the two match on the entry index with no reverse table to build |
| [ ] | D480 | SUBSTITUTION PRINTED IS NOT SUBSTITUTION COMPUTED, AND THE SECOND HALF IS THE ONE THAT CAN BE WRONG | `bb computed` had been printing the text a `var()` substitutes to, which proves the surgery splices and re-tokenizes correctly and proves nothing about what the result MEANS. Joining it to `bb absolute` is the other half: `width: var(--w)` is a number of pixels, and everything the length path already knows now applies to the substituted value rather than to the written one -- a substituted `em` is the element's own em, a substitution inside a `calc()` is arithmetic, a substituted `font-size` feeds the top-down chain that every other `em` in the document depends on, and a substituted colour goes through the same door a written colour does. Ten rows, and two of them are the answers that are not values: a cycle (`--a: var(--b); --b: var(--a)`) and a `var()` with no fallback naming nothing are INVALID AT COMPUTED-VALUE TIME, which CSS Variables says and which is a different answer from "not a length". THE SURGERY IS ONE COPY, in `kin/scripts/substitute.go`, shared by both gates. They ask the same question of the same arenas -- which style row, whose text, whose element -- and the only thing they differ in is how to read a declaration's text, so that is the parameter rather than the file being duplicated: a second copy would have been a second set of rules about depth, cycles and fallbacks, and those rules are the whole of the difficulty. A DECLARATION WITH NO `var()` KEEPS THE SHEET'S OWN ARENAS, which is both cheaper and the proof that nothing changed for it -- the substituted path tokenizes a fresh string with its own blob, and only a declaration that needed it takes that path. `bb absolute` also gained the custom-property registry and now collects every custom property whether the case asks about one or not, the same shape `font-size` has had: collected because something else reads it, not printed |
| [ ] | D481 | THE SUBSTITUTED VALUE IS CHECKED AGAIN, AND AN INVALID ONE IS `unset` RATHER THAN A DIAGNOSTIC | CSS Variables asks for the re-check in so many words: a declaration containing a `var()` has its grammar ASSUMED valid at parse time, because what the `var()` stands for is not known yet, and is syntax-checked at computed-value time instead. So the substituted text goes back through `values/check-value` -- the same pass the stylesheet went through, asked again -- and `width: var(--w)` with `--w: notalength` is invalid. WHAT AN INVALID DECLARATION DOES IS THE PART WORTH RECORDING. The harnesses had been printing `?invalid at computed-value time`, which is a diagnostic and not a value, and the spec says something specific instead: the declaration takes the property's INHERITED value if it inherits and its INITIAL value otherwise, which is `unset`. That is the observable behaviour, so the resolver recurses on the PARENT rather than answering a code -- and the three ways in all end in the same place: a cycle, a `var()` naming nothing with no fallback, and a substitution the grammar refuses. Two rows pin it where `unset` and `initial` differ: an invalid `color: var(--k)` under an ancestor's `color: red` is red, and an invalid `font-size: var(--s)` under an ancestor's 30px makes `width: 1em` thirty pixels. Four existing rows changed their expectations from the diagnostic to the spec's answer, which is a behaviour change said out loud rather than a gate loosened. ONLY A DECLARATION THAT HAD A `var()` IS RE-CHECKED, every other having been checked at parse time by the same function -- asking twice could only disagree with itself. And whether it had one is asked through `custom/var-at` rather than by looking for the three letters `var(`: a function name is case-INSENSITIVE, so `VAR(--a)` IS a `var()`, and the corpus row that already said so caught exactly that mistake on the first run of this change. A `cannot say` from the grammar KEEPS the value, which is D175's rule one step later. AND A GAP THE WORK NAMED: `Document.Value` in the production hosts answers a declaration's text without substituting at all, so `width: var(--w)` comes back as `var(--w)` there while both gates compute it. The surgery lives in a harness file; that is now an item |
| [ ] | D482 | `@property` REGISTERS A NAME, NOT A SHEET -- AND THE DOCUMENT-ORDER WALK WAS IN THREE FILES | `@property --a { syntax: "*"; inherits: false; initial-value: 9px }` is a fact about the NAME `--a`: it registers the property that another sheet declares, so it belongs in the custom-property name registry and not beside the rules it was written in. `nf-inherits` is -1 for an unregistered name, and the thing worth recording is that -1 IS NOT "UNKNOWN" -- it is the complete answer YES, which CSS Variables states without exception, which is why `computed/inherited` was correct for as long as there was nothing to look up and needed one comparison added rather than rewriting. The `initial-value` is what a `var()` reads when nothing declared the property; without a registration the initial value is the guaranteed-invalid one, so the `var()` takes its fallback or the declaration is invalid at computed-value time, which is exactly the state this had before. THE RULE'S OWN VALIDITY IS CHECKED BEFORE ANYTHING IS WRITTEN DOWN: `syntax` and `inherits` are required, `initial-value` is required unless the syntax is the universal `*`, the prelude is one dashed ident, and `inherits` takes `true` or `false`. An invalid `@property` registers NOTHING rather than registering what it can. It is read BEFORE the validity pass, which is the one thing in the sheet pipeline that does not come after it -- a descriptor is not a property, so the prune drops `syntax`, `initial-value` and `inherits` as unknown properties, right for a style rule and fatal here. TWO THINGS COST A RUN OF THE GATE EACH, and both are about reading the arena rather than about CSS. An at-keyword's name is its span LESS THE `@` and its token is not an IDENT, so the first draft of the scan found nothing at all. And a dimension is THREE tokens over the same bytes -- the dimension, then its unit, then an integer marker over just the digits -- so reading a descriptor's value as "the last token's end" gave `9` where the value was `9px`; a bare number is not a length, so the initial value it registered was then refused by the very grammar check meant to accept it. The end of a value is the FURTHEST end any of its tokens reaches. AND THE DOCUMENT-ORDER WALK WAS IN THREE FILES: `@property` registers later-wins, so it needs document order, and `next-in-tree` was already written out identically in `nome.cascade`, `nome.layers` and `nome.conds`. Identical is the good case and three places for the next one to differ; the walk is a fact about the RULE TREE, so it moved to `nome.sheet` and all four read it. WHAT IS RECORDED AND NOT USED IS THE `syntax` STRING, and that is this item's stated gap: checking a declaration against it means compiling a value definition grammar at RUNTIME, and nome compiles every grammar it has at build time from a data file |
| [ ] | D483 | A REGISTERED `syntax` IS FIFTEEN NODES EMITTED AT BUILD TIME, NOT A COMPILER AT RUNTIME | The gap D482 left was that `@property`'s `syntax` descriptor was recorded and not used, with two ways out named: a runtime compiler for the value-definition notation, or a lookup of the string against what the grammar table already holds. The second is what this is, and the shape of it is the point. MOST OF `@property`'S TYPES ARE TERMINALS AND HAVE NO ENTRY AT ALL. css-properties-values-api-1 §3's list is a closed set of fifteen data types, and `<length>`, `<color>`, `<number>` and most of the rest compile to a TERMINAL that `nome.values` decides directly rather than to a named-syntax entry -- so the first draft, which scanned the entry table by name, found nothing for every syntax anyone would write. `kin/scripts/valuegrammar.py` now emits their NODES by name, compiled from the notation `<length>` itself, so a registered `<length>` is the same compiled grammar any property's `<length>` is rather than a second opinion about what a length is. `values/check-node` is `check-value` with the property lookup taken off the front, one implementation for both. A SYNTAX THAT IS NOT ONE OF THE FIFTEEN IS A CANNOT SAY AND NOT A REFUSAL: the API's `<syntax>` is a `|` list of components each able to carry a `+` or a `#`, and compiling that at runtime IS the value-definition compiler nome deliberately has at build time only -- so `"<length> | auto"` registers, and its declarations are checked exactly the way an unregistered property's are. D175's rule, three levels down. AND THE SYNTAX IS CHECKED WITH NO `var()` IN SIGHT, which is where it differs from every property grammar: `nome.values` keeps every custom property whatever its value says, because a custom property has no grammar to fail -- so a registered one has no parse-time check at all and this is the only place its syntax can be asked. THE BUG WORTH RECORDING IS THE SHORTCUT: `valueOf`, the thing that answers what a `var()` reads, had been reading the declaration's text straight out of the sheet. That skipped the registered syntax AND the `unset` rule, so `--w: red` under `syntax: "<length>"` substituted `red` into whatever read it. What a `var()` reads is the custom property's COMPUTED value, which is the same walk -- so the two are mutually recursive now, and THE DEPTH HAS TO TRAVEL: the first version passed nought into the substitution and a cycle went round for ever |
| [ ] | D484 | A REGISTERED CUSTOM PROPERTY COMPUTES WHERE IT WAS WRITTEN, AND AN UNREGISTERED ONE DOES NOT | css-properties-values-api makes the COMPUTED value of a registered custom property depend on the syntax it registered: a `<length>` computes to an ABSOLUTE length, a `<custom-ident>` computes to itself. That is not a detail, because inheritance and `var()` pass the computed value -- so the same stylesheet answers differently depending on whether anything registered the property, and the two rows that say so are the same stylesheet with and without one `@property` rule. `#a { font-size: 10px; --w: 2em }` read by a `#c` whose font is 20px is TWENTY pixels when `--w` is registered `<length>` and FORTY when it is not: registered, the `2em` is resolved at `#a` and twenty pixels inherit; unregistered, the TEXT `2em` inherits and resolves against whoever reads it. D209's principle -- a declaration is computed where it was written -- reaches custom properties only through the registration, because without one there is nothing to compute. THE COERCION NEEDS A LENGTH CONTEXT, and that is what decided where it lives: `bb computed` is the SPECIFIED-value gate, has no font-size chain and no per-element context, so it passes no coercion and sees a registered value as written; `bb absolute` has a context per element and is where the rule is checked. Two gates over one engine differing because one of them cannot ask the question is a different thing from two gates disagreeing, and the READMEs now say which this is. FIVE OF THE FIFTEEN TYPES ARE COERCED -- `<length>`, `<length-percentage>`, `<number>`, `<integer>`, `<color>` -- and the rest are left as specified, which is CORRECT for `<custom-ident>` and `<string>` and a stated gap for the other seven. Answering `?no length` inside a substitution would be worse than leaving the text alone. AND THE MUTATION MEASURE IS WORTH RECORDING HONESTLY: turning the coercion off turns TWO of the six rows red, not six. The coercion is observable exactly where a RELATIVE value is involved -- `#0f0` is `rgb(0, 255, 0)` computed or not, and `calc(1 + 2)` is three either way -- so four of the rows pin the shape and two pin the behaviour. A row that passes either way is worth having and worth knowing about |
| [ ] | D485 | THE SUBSTITUTION WAS IN A TEST FILE, AND THE IDENTITY GATE WAS NOT COMPARING THE ONE RULE WRITTEN TWICE | `Document.Value` -- the host layer's answer to "what is this property's computed value" -- had been answering the DECLARATION'S TEXT, so `width: var(--w)` came back as `var(--w)`, which is the one thing a caller cannot use. Fixing it turned up two structural problems worth more than the fix. FIRST, THE SURGERY WAS IN A HARNESS FILE. `kin/scripts/substitute.go` held the substitution, the fallback, the cycle bound, the re-check against the property's grammar, the registered syntax and the `unset` rule -- and D190 and D215 both argue at length that substitution is the HOST'S work, because a `var()` in one sheet may name a custom property declared in another and a token record is an offset into one blob. A test file was the wrong home for the thing the argument is about. It is `host/go/nome/substitute.go` now, and `bb computed` and `bb absolute` copy that one file into their work directory and call the same exported functions: ONE Go implementation with three callers, differing only in how to read a declaration's text and whether they can coerce a length -- which are the two parameters. SECOND, THE IDENTITY GATE WAS COMPARING THE ARENAS AND NOT THE RULES. The Rust host is a second implementation by design -- the host layer is written per language, which is the premise of `host/` -- and `bb identity` compared a marshalled Document, which is the arenas kin filled. So the bundle agreeing said THE KIN AGREED and said nothing about the hand-written halves: `wide_of`, `declared_properties`, `value` and now the whole resolver were uncompared. The gate now prints every element's computed value for six properties after the bundle, so the two halves are held to one answer -- and the document it runs on gained an `@property` rule and already had a `var()`, so the comparison is live. Verified by making the Go half answer the raw text: the gate goes red. NO LENGTH COERCION IN EITHER HOST, for D484's reason: a registered `<length>` computes to an absolute length, which wants a font-size chain the host layer does not build. A caller with a context resolves the text it gets; one without would have got `var(--w)` |
| [ ] | D486 | AN ANGLE WAS NOT ITS OWN MATH KIND, SO EVERY `calc()` AN ANGLE COULD COME OUT OF WAS INVALID | Going to coerce a registered `<angle>` turned up something bigger than the coercion: `rotate: calc(45deg * 1)` was an INVALID DECLARATION, pruned at parse time. `values/math-kind-of` says what a math function would have to produce for a terminal to accept it, and it answered 2 -- A LENGTH -- for `<angle>`, `<time>`, `<resolution>`, `<frequency>`, `<flex>` and `<dimension>` alike; and `values/math-type`, which asks the value layer what a math function actually produces, answers number, length or percentage and never length for an angle. So the two could not meet: every `calc()` whose type was an angle was refused wherever an `<angle>` stood. It was ALSO wrong the other way -- `rotate: calc(45px)` was accepted, because the terminal wanted "a length" and got one. An angle is kind 6 now on both sides. AND FOUR TERMINALS ARE STILL LENGTHS HERE, which is a stated gap rather than an oversight: the math layer has no SORT for a time, a resolution, a frequency or a flex -- `eval-math` answers number, length, percentage or angle -- so there is nothing for them to be told apart by, and `transition-duration: calc(1s * 2)` is accepted as though a second were a pixel. Too permissive in a way nothing yet notices; the sorts are P2.11's item. THE COERCION ITSELF IS THEN ORDINARY, and the row that shows it needed a printer: `bb absolute` prints an angle now, for the same reason it prints a number, because a registered `<angle>` cannot be observed through a colour -- `hsl()` reads a hue straight off its token and cannot take a `calc()` at all, which is its own deferral. `calc(45deg * sign(1em - 10px))` declared where the font is 20px is 45deg wherever it is read when `--a` is registered, and -45deg when it is not and the text travels to a 5px element. `bb values` 1688 of 1688 through the change, which is the reassurance that wanted checking: the terminal's kind is read by every declaration in the corpus |
| [ ] | D487 | THREE GATES WERE RED AND NOBODY KNEW, BECAUSE A GATE ONLY RUNS WHEN THE CHANGE THAT BROKE IT IS OBVIOUSLY ITS OWN | Running `bb resources` found its Rust arm had not compiled for some time: the gate keeps a HAND-WRITTEN LIST of which generated modules to declare, `nome.cssvalues` gained the colour conversions, and the list did not. `bb limits` had the same list and the same rot. And `bb harnesses` -- the gate whose entire job is "does every harness still compile against the modules it imports" -- was itself red, because the first SHARED harness file (`valuefmt.go`, three callers) made four harnesses into files that cannot compile alone, and compiling each one alone is exactly what it did. THE HABIT THAT CAUSED IT IS A GOOD ONE. Running only the gates a change can reach is right -- a full sweep per commit is minutes of compilation for nothing -- but its failure mode is precise: a gate goes red from a change in a module it merely LINKS, and nothing brings it into any later change's blast radius either. So it stays red until someone runs it for an unrelated reason. THE FIX IS TO DELETE THE LISTS RATHER THAN TO UPDATE THEM. `bb resources` and `bb limits` now declare EVERY module there is, derived from `gen/`, which is the argument `bb harnesses` already makes for the Go side in its own first comment: a hand-kept subset is a second place that has to learn about a new `:require`. The subset was a compile-time optimisation and it bought less than it cost. AND `bb harnesses` NOW READS EACH WRAPPER for the file set, because the wrapper is where "this harness is two files" is already written down -- a second list here would rot the same way. Fixing that turned up its own blind spot immediately: the first version matched only `cp … "$work/main.go"`, and the two gates that run four languages write `"$work/go/main.go"`, so two harnesses silently stopped being checked by the gate that had just been repaired. The lesson is not "run everything"; it is that a gate with a hand-kept list of what to link has a dependency nothing declares |
| [ ] | D488 | THE RESOLVE PHASE IS A STAGE, AND THE ORDER IT NEEDS BELONGS TO THE STAGE BEFORE IT | `Expand` may not fetch -- SPEC §2.1 says stage 1 opens nothing and reads nothing -- so a `<link rel=stylesheet>` cannot become a stylesheet while the document is being expanded. But the ORDER it takes in the cascade is stage 1's and cannot be recovered later: a `<link>` before a `<style>` beats it on order of appearance, and once expansion is over there is nothing left that says where it would have gone. So `collectSheets` walks for both in document order and puts an EMPTY SHEET in the `<link>`'s place; `Document.Resolve` fills it. An unfetched placeholder contributes nothing, which is also exactly the right answer when the fetch fails -- the document renders without it, which is the safe direction for a print engine. AND THE CASCADE RUNS AGAIN AT THE END, which is the opposite of what `AddSheet` does and is right for the same reason `AddSheet` is wrong to: a STAGE ends with the document consistent, and a lone sheet handed to a finished document does not. Resolving is a stage; adding a sheet is an edit. THE BUG THAT FOUND WAS WORSE THAN THE FEATURE. Running the cascade twice appended into the style arena without emptying it, and `sv-find` answers the FIRST row it matches -- so a linked sheet could add a property nothing had declared and be seen, while losing every property the first run had already decided and be invisible. The gate caught it as `a <link> after a <style> wins for the same reason` answering `green`: the linked sheet's `width` had arrived and its `color` had not. That is the worst shape a staleness bug has, because it half works. One line in each host; latent in Rust, which has no resolve phase yet and therefore cascades once. RULE 7 IS THE CHEAP HALF: the parsed form is cached by resolved URL, so two `<link>`s to one URL are two positions in the cascade over ONE parsed sheet -- and the gate counts the RESOLVER'S CALLS rather than taking the cache's word for it |
| [ ] | D489 | RULE 7 COSTS RUST A COPY AND GO A POINTER, AND WHAT THE RULE IS ABOUT IS SAVED EITHER WAY | Porting the resolve phase to the Rust host turned on one sentence of SPEC §5.3 rule 7: the PARSED form is cached, so two `<link>`s to one URL are two positions in the cascade over ONE parsed sheet. Go stores a `*Sheet` in both slots and the two positions share everything. Rust cannot: a `Sheet` owns six arenas and Rust will not have two owners of them, so the second slot gets a CLONE. That reads like the cache not working, and it is worth being clear that it is not -- what rule 7 is about is the WORK, and nothing is tokenized, built, pruned, expanded, layer-scanned or condition-marked a second time. The copy is of the answer, and it happens once per extra position rather than once per byte of parsing. `port::Cells` gained a `#[derive(Clone)]` for it, which is a derive and not a port FUNCTION -- so `bb hosts`, which compares what the four host trees expose, still passes without anything to add to the other three. AND THE IDENTITY GATE NOW COMPARES THE PHASE, which it could not before: the document it runs on gained a `<link rel=stylesheet>`, both drivers register an in-memory resolver, and the two hand-written phases are held to one answer. Stubbing the Rust one out turns the gate red, which is the check that the comparison is live rather than two zeroes agreeing. The Rust half also wanted two shapes the Go half did not: the walk gathers `<style>` and `<link>` into an enum before adding any, because walking borrows the document's arenas and adding borrows the document; and `build_sheet` takes a `Sheet` and gives it back rather than borrowing one, because the sheet lives in the same `Document` every call also borrows. Both are the same kind of note D190 makes about the expansion loop: the borrow checker asks for the ownership to be said out loud, and the other three targets do not care |
| [ ] | D490 | AN IMPORT GOES BEFORE THE SHEET THAT NAMED IT, AND A CYCLE OF THEM IS LEGAL CSS TO WRITE | `@import` is the other way a stylesheet names a stylesheet, and two things about it are decided by where the rules GO rather than by how the URL is read. CSS says an `@import`'s rules act as though written where the `@import` is, and an `@import` may only precede its sheet's other rules -- so the imported sheet comes BEFORE the sheet that named it, and the importing sheet therefore wins every tie. In nome's model the cascade's order of appearance is the position in the sheet LIST, so "before" is a splice and not a rule: the placeholders go in front of the importer, in the order it named them. AN IMPORT MAY IMPORT, which makes the walk a bounded LOOP rather than a recursion -- parsing a sheet puts sheets in the list that have not been looked at, so the pass starts again. The bound is the number of sheets, and the reason it has to exist is that A CYCLE OF IMPORTS IS LEGAL CSS TO WRITE: `a.css` importing itself parses, and an engine that followed it would not stop. The gate asks for both halves -- that the cycle terminates AND that the resolver saw the URL once, which is rule 7's byte cache doing the terminating rather than a counter. THREE SPELLINGS AND ONE ANSWER: `@import "a.css"`, `@import url(a.css)` and `@import url("a.css")`, the last being a FUNCTION token with a string inside it, because a quoted url is not a url token at all -- which `csstokens/url-token` had already said in its own comment and which the reader would otherwise have had to discover. AND A CSS ESCAPE INSIDE A URL IS NOT DECODED, which is stated rather than fixed: `url(a\.css)` answers the bytes as written, because decoding there would be a second decoder beside `name-cp`'s over a string the URL parser then percent-decodes again, and two decodings of one string is how a URL ends up wrong in a way nobody can read off the source |
| [ ] | D491 | `@import … layer(a)` IS A PARENT, AND THE HOSTS HAD BEEN GIVING EVERY SHEET ITS OWN LAYER NAMES | `@import url(a.css) layer(theme)` brings a whole stylesheet into a layer the IMPORTING sheet declares, which turns out to be one parameter: `ly-scan` gained an `outer`, the layer every top-level rule of a sheet belongs to, and -1 is the ordinary case of a sheet that is nobody's import. Everything else falls out of it -- a nested `@layer b` inside an imported sheet is `a.b` and not `b`, because a layer name is a PATH and the parent is simply what `ly-intern` is given. `layer()` with nothing in it is a malformed `@import` and the whole rule is dropped rather than imported unlayered, which is what CSS does with a rule it cannot parse. AND IT FOUND A BUG THAT HAD NOTHING TO DO WITH IMPORTS. A layer's NAME is copied into a text arena, and the arena has to be per ORIGIN because `@layer a` in two sheets of one origin is ONE layer -- D199's rule. Both hosts were passing a FRESH arena per sheet, so two sheets naming `a` made two layers, and a row interned in one scan pointed past the end of the arena the next scan was handed. Nothing noticed, because nothing had ever looked a layer up across sheets: `ly-find` only ever ran within the scan that interned the name. `@import … layer(a)` is the first thing that declares a layer in one call and looks for it in another, and it crashed on the first run -- an index past the end of a throwaway arena. The gate corpora had it right all along (`bb cascade` passes `lyText[o]`), which is why this was a HOST bug and not an engine one, and why the four-language identity gate could not have caught it either. A CYCLE IS NOW IGNORED RATHER THAN BOUNDED: the first draft stopped an `a.css` that imports itself with a limit on how many sheets a document may have, and CSS has a better rule -- a sheet carries the CHAIN of resolved URLs it was reached through, and an `@import` naming one already in it is not performed. A bound would have stopped it at the wrong place and for the wrong reason, and would have been a number somebody had to choose |
| [ ] | D492 | A `supports()` AND A MEDIA LIST ARE OPPOSITE KINDS OF CONDITION ON THE SAME RULE | `@import url(a.css) supports(display: flex) print` carries two conditions and they do not behave alike, which is the whole of this item. A `supports()` is STATIC -- what an engine supports does not change between renders -- so a false one means the import is never PERFORMED: nothing is fetched and nothing is kept. A media list is NOT static, so it has to MARK rather than prune, which is D216's rule one level up: the medium is no more a property of a SHEET than of a rule, and the same parsed stylesheet is asked about a page and a screen. A sheet whose media list does not match is therefore fetched, parsed, in the list, in the cascade's order -- and applies nothing. The gate asks for the difference directly rather than trusting it: one row counts the resolver's calls after a false `supports()` and gets nought, another counts them after a non-matching media list and gets one. `supports()` HAS TWO GRAMMARS AND NOT ONE, which cost a run to find: css-cascade writes it `supports( [ <supports-condition> | <declaration> ] )`, so `supports(display: flex)` is a BARE DECLARATION where `@supports (display: flex)` is a parenthesised condition. `supports/supports-condition` refuses the bare form -- correctly, it is not one -- so the condition is tried first and "does not parse" is what selects `supports/decl-value` instead. AND THE MEDIUM IS `print`, WHICH THE GATE IS WHAT SAID SO: the two media rows were written the obvious way round, with `screen` as the one that matches, and the gate answered the other way. nome is a print engine and its default config says `print`; the rows now say it too, because the obvious guess is the wrong one and a reader will make it |
| [ ] | D493 | AN IMAGE IS TWO NUMBERS TO THE RESOLVE PHASE, AND THE PIXELS ARE THE PAINTER'S | SPEC §2.1 asks the resolve phase to leave stage 2 with everything it needs, and the temptation is to read that as "decode every image". Stage 2 does not need the pixels: a replaced element is SIZED from its intrinsic dimensions, and the decode belongs to the painter (P5.6). So what a fetched image becomes here is a width, a height and a kind -- read out of a PNG's IHDR or a JPEG's frame header, both of which `nome.pngread` and `nome.jpeg` already answered and neither of which had a caller. BYTES THAT ARE NOT AN IMAGE ARE NOT A SIZE, and that is a DIFFERENT ANSWER from bytes that were never fetched: the kind is empty, `ImageOf` says no, and a caller can tell "this `<img>` points at something that is not a picture" from "this `<img>` was never reached". Collapsing the two would have been the easy shape and the wrong one. RULE 7 ONE MORE TIME: two `<img>`s at one URL read the header once, which the gate checks by counting the resolver's calls rather than by trusting the map. AND THE JPEG ROW EARNS ITS KEEP FOR ONE REASON: §B.2.2 puts HEIGHT BEFORE WIDTH in the frame header, which `nome.jpeg`'s own comment calls "the one field order in the format that nobody guesses right" -- so a row that asks for a 64 by 32 picture and gets 32 by 64 is the only thing between that comment and a wrong answer. WHAT IS NOT DONE IS NAMED: a CSS image (`background-image: url(…)`) needs a walk over computed VALUES rather than over elements, and `srcset` and `<picture>` decide WHICH image before any of this starts |
| [ ] | D494 | A CSS IMAGE IS A WALK OVER VALUES, AND THE PROPERTIES THAT COULD HOLD ONE ARE THE DOCUMENT'S TO NAME | An `<img src>` is an attribute, so the walk that finds it is over ELEMENTS; `background-image: url(cat.png)` is a VALUE, so nothing in the DOM mentions it at all and the cascade has to have run before anything can look. That moved the re-cascade: it used to be the last thing `Resolve` did, and it is now before the two image walks, because a CSS image is named by a computed value and the sheets this phase fetched have to be in it. An image changes no computed value, so nothing runs again behind it. THE HARD QUESTION WAS WHICH PROPERTIES TO ASK ABOUT, and the obvious answer -- the ones whose grammar reaches `<image>` -- is a second table of what the grammar already says, which is exactly the hand-kept list that had rotted `bb resources`, `bb limits` and `bb harnesses` (D487). So the DOCUMENT decides: a first pass over the cascade's winners collects every property whose declaration holds a `url()` or a `var()`, which is a handful, and the second pass asks the RESOLVER for those properties on every element. TWO PASSES AND NOT ONE, because the second one is what makes an inherited `list-style-image` an answer -- the child declares nothing, so it has no style row of its own, and only the resolver knows that the property inherits. A CUSTOM PROPERTY IS NOT ONE OF THEM: `--bg: url(cat.png)` is a URL nothing has referenced yet, and whatever reads it through `var()` is what references it -- so fetching it here as well would fetch an unused variable's image. AND A BARE STRING IS NOT A URL, which is the difference between this walk and `@import`'s: css-cascade says a bare string there IS one, nothing else in CSS says that, and a walk that took them would fetch every quoted word in the document |
| [ ] | D495 | A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET, AND EVERY REFERENCE IN THIS PHASE HAD BEEN RELATIVE TO THE DOCUMENT | css-values §4.2: a relative URL in a stylesheet resolves against the STYLESHEET's URL, so `background-image: url(cat.png)` written in `css/theme.css` means `css/cat.png` however deep the document sits. The resolve phase had one base -- the document's -- and used it for everything, which was right for a `<link href>` and an `<img src>` (both written in the document) and wrong for an `@import` and every `url()` in a value. It is wrong SILENTLY: the fetch asks for a URL nothing serves, the resource is absent, and the symptom is a missing image with no error anywhere. THREE BASES AND NOT ONE, and the names say which is which: a sheet's `Base` is what its own `Href` resolves against (the IMPORTING sheet's URL, for an `@import`), its `URL` is what references written INSIDE it resolve against, and the document's base is the fallback for both -- which is the right answer for a `<link>` and for an inline `<style>`, neither of which has a URL of its own. `Resources` gained `ResolveAgainst(base, reference)` in all four host trees and `Resolve` is now that with the stored base, so nothing else moved. THE FETCH HAD TO MOVE TOO: `Get(href)` resolves against the stored base, so the phase now resolves first and fetches the ABSOLUTE form |
| [ ] | D496 | `url("a.png")` HAD NEVER BEEN A `<url>`, AND THE CODE FOR IT COULD NOT BE REACHED | css-values §4.2 writes `<url> = <url-token> | url( <string> <url-modifier>* )`, and the two spellings are different KINDS of token: `url(a.png)` is a single url token and `url("a.png")` is a function token, a string and a `)`. `values/term-ok` is handed ONE token, and `value-ok` refuses any terminal whose component value is longer than one -- so the quoted form was invalid wherever a `<url>` was wanted, and `values/url-function`, which was written for exactly this case, was never called. It was found by writing a gate row for the spelling rather than by reading the code; the function was there, so nothing looked wrong. The fix is in `value-ok`, where the whole component value is in hand, and `url-function` now takes its end: A `<url>` IS THE ONE TERMINAL THAT IS MORE THAN ONE TOKEN. AND ITS BODY IS ONE STRING: nome has no url modifiers, so `url("a.png" x)` is refused rather than kept -- a declaration nome waved through and could not resolve would be a worse answer than an invalid one |
| [ ] | D497 | A `srcset` IS TWO ALGORITHMS AND ONE OF THEM IS NOT IN THE SPEC | Parsing one is written out in HTML character by character -- a position, a state and a run of collected characters -- and the reason is in the first two rules: a URL may contain a COMMA and may not contain WHITESPACE, so a comma separates candidates only where a URL has already ended. `srcset="a.png,b.png"` is ONE candidate whose url has a comma in it and `srcset="a.png, b.png"` is two, and a splitter that cut on commas gets both of those backwards -- so there was nothing to reuse and `nome.srcset` scans bytes. The descriptor tokenizer's PARENTHESES are not decoration either: inside one a comma is not a separator, which is how a descriptor with arguments that this engine does not know is skipped rather than cutting the candidate in half. AN ERROR DROPS THE CANDIDATE AND NOT THE ATTRIBUTE, which is what makes `srcset` safe to write: a descriptor a future engine understands costs one picture out of a list and the rest are still there. CHOOSING one, on the other hand, HTML declines to specify -- "in an implementation-defined manner, choose one image source" -- so `ss-pick` is D375's case exactly: browsers choose and specs state. What is written is what browsers do, the SMALLEST candidate that reaches the device and the densest there is when none does, and the comment on it says that it is a choice. AND TWO STATED NARROWINGS in the number parser: no sign and no exponent. A negative density is a parse error one line later anyway, and `1e1x` is a conformant way to write `10x` that nobody writes -- what it would cost is a power of ten at a scale of a million, which leaves an i32 two digits in. THE DEAD STEP WAS FOUND BY MUTATION: the tokenizer's "do not advance" was written as an explicit variable, and the mutant that removed it passed the whole corpus -- because trying the three states in the order 2, 1, 0 within one byte already IS the reprocess. It is gone, and the comment says why there is nothing there |
| [ ] | D498 | A DENSITY DIVIDES THE INTRINSIC SIZE, AND `<picture>` SKIPS WITHOUT FETCHING | Two things follow from choosing an image source and neither is about the choice. THE FIRST IS WHAT `2x` MEANS: a two-hundred pixel picture offered at `2x` is a hundred CSS pixels across, so the header's numbers are NOT the intrinsic size -- and a caller that sized a box from the header alone would draw every high-density image at twice the width the page asked for. The density belongs to the ELEMENT and not to the Image, because the Image is keyed by URL and shared (rule 7): one file offered as `2x` to one element and `1x` to another is one fetch and two intrinsic sizes. THE SECOND IS THAT `<source type>` IS DECIDED WITHOUT FETCHING. The attribute is the page's own statement about what the file is, and `<source type="image/avif">` is exactly how a page says "skip me" to an engine that cannot read one -- so refusing it on the attribute is both faster and what the element is FOR. The two types are the two readers `imageAt` has and the pair moves together, which is the one place in this walk that resembles a hand-kept list; it is the same list twice rather than a second copy of what something else already knows. AND `Config.DevicePixelRatio` IS THE EMBEDDER'S: a print engine has a device pixel ratio, it is not one by default because it is a RENDER's property rather than a device's -- a page going to a three-hundred-dot printer wants the picture a three-times screen would take -- and nothing inside the engine can work out which render this is |
| [ ] | D499 | THE LAST COMPONENT VALUE IS THE ONLY PART OF A `sizes` ENTRY IN A FIXED PLACE, AND KIND 25 AND UP IS NOT ONE | `sizes="(max-width: 600px) 480px, 800px"` is a list of (condition, length) where the condition is optional and the last entry has none -- so the entry is read BACKWARDS: the length is the last component value and everything in front of it is the condition, because the condition is the variable-length half and only the end of an entry is in a fixed place. THE SPLIT IS AT A TOP-LEVEL COMMA and the depth is why: `clamp(100px, 50vw, 400px)` holds two commas that separate nothing. A `)` AT THE END IS TWO OPPOSITE ANSWERS -- `calc(…)` is the size and `(max-width: 600px)` is a condition with no size after it -- so the walk back to the opener asks WHICH KIND of opener it found, and a function is a size where a parenthesis is not. AND THE DEFECT THIS TURNED UP IS IN THE TOKEN STREAM'S OWN SHAPE: kinds 25, 26 and 27 are not component values at all but NOTES the tokenizer left about the token in FRONT of them -- a hash's id flag, a number's integer flag, a dimension's unit -- so `400px` is THREE tokens and only the first is the value. Skipping only whitespace on the way back landed on the unit note and answered "this entry ends in something that cannot be a size" for every plain length; `calc()` hid it completely, because a `)` is a real token and the calc rows passed while the `400px` rows did not. `sheet/decl-text` already tested `>= 25` for the same reason, which is what the comment now points at. `sizes="auto"` NEEDS NO CASE OF ITS OWN: `auto` is not a length, no entry resolves, and the caller falls back to the viewport -- which is the right answer, because the attribute is a lazy-loading hint and a print engine loads nothing lazily |
| [ ] | D500 | `image-set()` IS `srcset`'s QUESTION IN A VALUE, SO IT IS THE SYNTAX THAT IS NEW AND NOT THE ANSWER | The two ask one question -- which of these pictures should this device be given -- in two places, and an engine whose answers differed would be an engine where moving a picture from an attribute to a stylesheet changed which file was fetched. So `nome.imageset` holds ONLY the syntax: its candidates come out in `nome.srcset`'s row shape and `ss-pick` chooses among them, which means the gate for one is a gate for the other. A FUNCTION IS ONE IMAGE AND CHOOSES ITSELF, which is the whole reason a page writes one instead of listing the urls: the walk steps OVER it rather than into it and the options it did not take are never fetched. That needed `nome.sheet` split in two -- `url-ref` searches a range and `url-here` answers about ONE token -- because a search inside a value would find the first url INSIDE the function and call that the value's image. A BARE STRING IS A URL HERE, the second place in CSS that says so and for css-cascade's reason: the function's whole subject is which FILE. It is also why the pass that decides which properties are worth walking had to learn about the function, since an `image-set()` of bare strings holds no `url()` anywhere. `type()` IS NOT DECIDED IN KIN, because which MIME types can be read is a property of the BUILD -- its decoders -- and kin has none: the spans come out beside the rows and the host drops what it cannot read BEFORE choosing, so a page that offers an AVIF first and a PNG second gets the PNG rather than nothing. AND THE NOTE TOKENS BIT AGAIN, one item after D499 named them: `2x` is THREE cells -- dimension, unit, integer flag -- and stepping over two of them landed on the third, which looked like a token belonging to nothing and dropped every option that carried a resolution. Nineteen of twenty-four cases failed at once, which is what that mistake looks like when it is not hidden by a `)` |
| [ ] | D501 | A FONT IS ITS BYTES AND AN IMAGE IS TWO NUMBERS, WHICH IS WHY THE TWO CLOSURES ARE NOT THE SAME SHAPE | SPEC §2.1 asks the resolve phase to leave stage 2 with everything it needs, and D493 read that for images as the HEADER and not the pixels -- a replaced element is sized from two numbers and the decode is the painter's. A font is the other answer, and for a reason rather than an inconsistency: stage 2 cannot lay a LINE out without the font's own tables, because the advance of every glyph is in `hmtx` and there is no summary of that. So the font set is the sfnt itself, plus `unitsPerEm` -- the one number without which nothing in the font means anything in pixels, which is the same role the intrinsic size plays for an image. THE `src` LIST IS A PREFERENCE ORDER AND NOTHING RECORDS THAT SEPARATELY, which is D196's trick where `fontface` already left it: written order IS rank. Three things can end a source without ending the list -- a `format()` this build cannot decode (no fetch at all, which is the whole of what the hint is FOR), a fetch that does not resolve, and bytes that are fetched and are not a font. D221 said `format-code` would answer a CODE and leave the decision to a caller because what nome can decode is a fact about nome and it MOVES; `decodes` is that caller, and woff2 is what it refuses until something decodes Brotli. A `local()` IS SKIPPED AND SAYS SO: it names a face the system has, nome has no system font source, and a page that wrote `local(X), url(y)` gets `y` -- which is the fallback it wrote. AND A DESCRIPTOR IS STILL NOT A PROPERTY (D220), so finding `src` and `font-family` inside the rule meant spelling both names out in `sheet/at-word` beside the at-rules: there is no property row to compare against, which is the same fact that had made every `@font-face` in the engine empty |
| [ ] | D245 | THE LAYOUT UNIT GETS A MODULE OF ITS OWN, and `nome.cssvalues` refers it rather than owning it | SPEC 7 makes geometry 1/64 of a CSS pixel in an i32, and `nome.cssvalues` has read lengths at that scale since P2.11 -- holding the scale, the limit and the rounding rule as its own, which was right while the only thing that needed them was the value parser. It stops being right the moment layout adds two lengths together: a layout module that required the CSS VALUE PARSER to do it would have the dependency backwards, and the alternative -- copying 64 and the limit into a second file -- is two numbers that can drift apart. So the unit is `nome.lu`, `nome.cssvalues` and `nome.media` refer what they need, and `round-div` moved with it because half away from zero is the engine's ONE rounding rule and belongs beside the unit it rounds to. Which also settles a question layout would otherwise ask twice: a length rounded while it was a value and a length rounded while it was a position agree, and rounding stays symmetric about zero -- Chromium rounds half toward positive infinity and so answers -2 for -2.5 and 3 for 2.5, under which a mirrored layout is not a mirror |
| [ ] | D246 | AN i32 THAT HAS OVERFLOWED SAYS NOTHING ABOUT WHICH WAY IT WENT, so every saturating operation checks BEFORE it computes -- and the first version of `lu-add` did not | It was `lu-clamp` of the sum, under a comment saying both operands are in range so the sum is at most twice the limit and cannot overflow before the clamp sees it. Twice the limit is 2,400,000,000 and an i32 stops at 2,147,483,647: `limit + limit` wrapped NEGATIVE and the clamp answered the opposite end. The comment claimed a property the arithmetic did not have, and the gate's boundary row said so on the first run -- which is what a gate of nothing but identities and boundaries is for, since the middle of an integer range is where arithmetic is uninteresting. THE TESTS THEMSELVES CANNOT OVERFLOW, which is the part to get right: `limit - b` is asked only where `b` is positive so it lies between zero and the limit, `-limit - b` only where `b` is negative, and operands of opposite sign cannot overflow at all because the sum is no further from zero than the further of the two. `lu-mul` had the check from the start and states the same rule the other way round |
| [ ] | D243 | 6.4's MAPPING IS A TABLE AND NOT A SET OF RULES, and 6.3's prose is the trap that proves it | The prose says the line-relative "top" usually corresponds to the block-start side but not always: in Mongolian typesetting, and so by default in `vertical-lr`, it corresponds to the block-END side. A careful reader stops there and writes the rule -- and the table then says `vertical-lr`'s `over` is `right`, its block-end side, while `sideways-lr`'s is `left`, its block-START side, though the prose reads exactly the same way for both. A rule derived from 6.3 gets one of the two wrong whichever way it is written. So the mapping is generated from the vendored spec, ten terms over five modes and two directions, and the mutation that makes `vertical-lr`'s `over` agree with its `block-start` -- which is what the prose alone gives -- turns four rows red. THE COLSPANS CARRY THE MEANING: a row whose answer does not vary across a mode's two directions writes one cell spanning both, so reading the cells in order without expanding them gives `block-start` three answers for four modes. And the markup has no closing tags, HTML making `</td>` optional, so a cell runs to the next cell's start tag |
| [ ] | D244 | A GENERATED TABLE'S CORPUS COMES THROUGH A SECOND PROGRAM, because a table checked against itself proves the generator consistent and nothing else | `kin/scripts/writingmodes.py` emits the table into kin and `kin/scripts/wm.py` reads the same cells into the gate's corpus, and `bb wm` compares them. Two extractions can only agree by both being right -- or by sharing a bug, which is why one writes NAMES and the other writes INDICES and so they do not share the index arithmetic, which is the part with mistakes in it. Every other generated table in this project is checked by `bb tables` regenerating it and diffing, which proves the committed file is what the generator says and says nothing about whether the generator read the spec correctly; this one is checked against the spec twice. AND THE INVERSE IS TWO FAMILIES AND NOT ONE: in `vertical-lr` the physical right side is both `block-end` and `over`, so an inverse that answered one term per side would have to pick and be wrong for whoever wanted the other |
| [ ] | D242 | THE FLEX/GRID PASSTHROUGH FOR `display: contents` IS NOT A RULE, and reading the spec to implement it is what found the three that ARE | The roadmap said `contents` on a flex item is ignored, because a flex container's children are its items and one that vanished would change the item list. That was the January 2017 Working Draft; it was removed, and the current spec has no exception at all -- `contents` on a flex or grid item lifts its children into the container, where they become the items. CSS Display 3's OWN STYLESHEET does it: `.wpt-test { display: contents }` inside a `display: grid` list, so the grandchildren are the grid items. `kids-of` already lifts and nothing about a flex container makes it not, so the corpus row passed the day it was written -- the item is ABSENT RATHER THAN UNIMPLEMENTED, which is the distinction SPEC 2 already draws for transitions and animations. WHAT THE READING FOUND instead was 2.8: the root element's display type is always blockified, its principal box ALWAYS ESTABLISHES AN INDEPENDENT FORMATTING CONTEXT -- `flow` becomes `flow-root`, because there is no formatting context above the root for the distinction to mean anything in -- and `display: contents` computes to `block` on it, since a root with no box would leave the document with no box. nome blockified the outer type and left the inner alone, so the root's box said `flow` and, under `contents`, said `none`. Three rules about ONE BOX's display type, which the shape notation cannot show, so the gate grew a `root` field rather than every row growing a mark |
| [ ] | D241 | A MARKER BOX IS THE LIST ITEM'S FIRST CHILD AND IS NOT PART OF THE CONTENT THE ANONYMOUS PASS GROUPS, and it is `bf-el` of -2 rather than -1 | CSS Lists 3 3.1 generates it from the `::marker` pseudo-element of a list item as the list item's first child, and marker boxes exist for list items and for nothing else. 3.5's `list-style-position` decides whether it is grouped: an `inside` marker is an inline box at the start of the contents and an `outside` one is placed outside the principal block box, so only the first takes part in anonymous block generation. Every list item in nome is `outside` -- the initial value -- so the marker is pushed BEFORE the grouping pass runs and never handed to it, which is why `<li><p>a</p>b</li>` is `marker, p, anon` and not `anon[marker], p, anon`. IT IS -2 AND NOT -1 because an anonymous box exists where a formatting context needed one and a marker exists where the document asked for a list item: a reader that conflated them would style a marker by inheriting through the wrong parentage. There was a `bx-text` constant of -2 here that nothing used, beside a comment saying a text box's `bf-el` holds its node -- a signpost pointing the wrong way, and now a real one. AND ONE MARKER PER BOX: a split inline list item is one box in several fragments, so `marks` is a parameter of `attach-run` rather than a lookup, because four callers want four answers |
| [ ] | D239 | THE UNUSUAL ELEMENTS ARE A TABLE KEYED BY NAME AND NOT BY TAG ID, with three answers and not two | CSS Display 3 Appendix B lists the HTML elements whose rendering CSS does not wholly control and HTML 15.4 lists the subset that can be REPLACED, and both are read off the vendored specs by `kin/scripts/tagnames.py` -- D229's argument again, and the generator ASSERTS the first list is a subset of the second, which is what lets `un-replaced` be greater than `un-unusual` so the weaker question is a `>=` and never a pair of comparisons. BY NAME because `meter` and `progress` are not names tree construction tests for and so have no id at all: `NAMES` is every name the tree builder mentions and adding two it does not would break the invariant that sentence states. A linear scan over sixteen rows, asked once per element by the box tree's host, which is the cost `tag-id` already pays for every element while parsing |
| [ ] | D240 | THE THREE REPLACED-ELEMENT RULES ARE ABOUT THE ELEMENT AND NOT THE VALUE, so they live in the box tree's readers rather than in `dp-parse` | The same declaration computes differently on an `<img>` and on a `<div>` -- `display: contents` becomes `none` on the first and removes a box on the second -- and `dp-parse` is handed a token range with no element attached, so it cannot answer. `outer-of` and `inner-of` apply them instead, which means every reader of a display type gets the adjusted answer and no caller has to remember to ask. THE THREE: a replaced element's children are not visited, because what replaces an `<object>` is not CSS's and the markup inside it is fallback the element is not using; its inner display type is IGNORED, because Display 3 says the inner display of a replaced element is outside the scope of CSS, so `flow-root` is the answer that says the box is atomic; and a LAYOUT-INTERNAL display value is used as `inline`, which 2.4 states as "as if they never had a layout-internal display value applied to them" -- so `img { display: table-cell }` is an inline box the table fixup never sees, while `img { display: table }` is left alone because `table` is an ordinary inner type and not layout-internal. AND THE PREDICATE IS ONE PREDICATE: Tables 3 2.1's "table-non-root" boxes and Display 3 2.4's "layout-internal" values are the same eight `table-*` keywords under two names, so `tb-non-root` answers both -- which mutation testing is what noticed, because the second definition's body was character-for-character the first's and the pattern that was meant to mutate one matched both |
| [ ] | D237 | THE TABLE FIXUP IS SIX RULES AND ONE FUNCTION, because each names one kind of PARENT and asks one question of the child | CSS Tables 3 2.2.1's stages two and three are six rules about runs of siblings, and written out they would be six loops that each have to agree about what a run is. `needs-wrap` answers which anonymous box a child needs, or -1, so the run-finding is written once -- and 2.1's definition of `consecutive` (two siblings with nothing between them but an anonymous inline of white space) is then also written once. TWO WRAPPING PASSES AND EXACTLY TWO: stage three's rules are ordered and the second sees the first's results, so `cell -> row -> table` is the longest chain there is, since a generated table is properly parented anywhere. A loop until nothing needs wrapping is the same answer and a worse failure -- it would SPIN rather than answer wrongly if `needs-wrap` were ever wrong, and four times over this project has learned that a mutation which hangs says less than one that fails. The exemption that has to be written out is the column: 2.2.1 spells misparenting PER KIND, and a column group is neither a tabular container nor a table-root, so `<colgroup><col>` reaches stage three and grew a table inside the column group until the rule was asked as the spec asks it |
| [ ] | D238 | A CAPTION IS THE WRAPPER'S CHILD AND NOT THE GRID'S, and a nested fixup pass may not work in its caller's memory | CSS 2.2 17.4 says the wrapper box contains the table box itself and any caption boxes, and Tables 3 2.1 says it from the other side -- the grid holds the table-internal boxes "excluding its captions". So this is the one place in the whole box tree where fixup MOVES a box rather than adding one, and the grid goes where the first non-caption child was: a caption may sit between two rows and the grid is one box, so document order survives only for the captions on either side, which is all `caption-side` needs later. AND THE BUG UNDERNEATH IT: `table-fix` rewrites a region in place and drops the arena to the end of what it wrote, so a sub-region fixed up in place truncated the arena below the outputs its caller had already pushed above it, and the caller then read box indices out of cells that had been reused. It showed up as UNBOUNDED RECURSION and not as a wrong tree, which is the failure mode of reading a reused cell as an index. A nested pass works above the top or it works on its caller's memory; `wrap-into` copies the run to the top of `scratch`, fixes it there and drops back |
| [ ] | D235 | AN INLINE BOX BROKEN AROUND A BLOCK BECOMES SEVERAL BOXES, and `bf-split` is the index of the first fragment rather than a flag | CSS2 9.2.1.1 breaks an inline box around an in-flow block-level one "even if either side is empty", so one element contributes a fragment, the block, and another fragment -- which is the contract `kids-of` already had for `display: contents`, where one node contributes any number of boxes. CONSECUTIVE BLOCKS ARE ONE GROUP, because the spec breaks around "the block-level box and any block-level siblings that are consecutive" and a break between two of them would make a fragment nothing asked for; two groups with real inline content between them are two breaks and three fragments, so "two boxes" is the rule for one group and not a cap. THE ANCESTORS BREAK WITH IT and nothing is written for that: the split recurses, so `<span>a<em>b<p/>d</em>e</span>` breaks the `em` first and the `span` then sees a block among its own children. AN `inline-block` IS NOT BROKEN -- its inner type is `flow-root`, so it IS a block container and the block is an ordinary child that gets anonymous siblings, which is the whole reason `display` is a pair (D227). `bf-split` holds an index because layout asks two questions a flag cannot answer: a border on a split inline is open at one end of the first fragment and the other end of the second, and a percentage resolved against the inline needs to know the fragments are one box; `bf-el` answers neither, since two sibling `<span>`s share an element only when the document repeated it |
| [ ] | D236 | A PROBE NOTHING CALLS READS AS COVERAGE, so `boxtree/probe` builds a tree from a `display` it makes up rather than hashing one the caller built | It took a `Cells` of boxes and hashed it, under a comment saying it went through the identity gate -- and nothing in four languages ever filled that arena. `bb check` referenced `box-stride` to keep the module compiled and checked none of the walk, which is worse than no probe at all, because the module appeared in the list. The fix is that the probe BUILDS: the harness hands it a document it already parsed and the probe invents one `display` per node from the node INDEX, since the real ones come from a cascade kin cannot hold (D208) and a probe that waited for them is a probe four languages cannot share. The pattern cycles over seven so it lines up with no regular structure in the document, and it reaches every move the walk makes -- `none` prunes, `contents` lifts, a block among inlines wraps, an inline with a block descendant splits. The identity line grows a field and that field is now a regression lock on the whole of box tree construction in four languages |
| [ ] | D232 | A FUNCTIONAL PSEUDO'S ARGUMENT IS BOUNDED BY ITS LENGTH, so its specificity needs a bounded walk and not the one that stops at `op-end` | A compiled selector ends at `op-end` or `op-or`; an argument is written INLINE after its length and has no terminator at all. `sub-best` asked `specificity` for one argument's count, `specificity` walked past the end of it, and everything that followed the pseudo in the OUTER program was counted a second time: `:is(table) > form` came back 0,0,3 and `:is(a) > b > c > d` came back 0,0,7, one extra per compound to the right. THE RIGHTMOST COMPOUND WAS RIGHT BY ACCIDENT, which is why it survived a 348-row corpus and the identity gate: with the pseudo last, the next `op-end` is the outer one and the walk stops exactly where it should. Selectors 4 17 works ten examples and four more in prose and EVERY functional pseudo in all fourteen sits in the last compound, so the spec's own table could not have caught it either. The fix is a `specificity-to` with a stop -- and `scan-compounds`, twenty lines away in the same file, already carried the comment "`stop` IS NOT OPTIONAL, because a NESTED program has no `op-end` of its own": the MATCHER had learned this invariant and the specificity walk had not, which is the argument for saying an invariant next to the data rather than next to one of its readers. The eight rows that put a pseudo before a combinator are nome's own, and `probe` now folds every member's SPECIFICITY into its checksum as well as the compiled program -- the probe's selector already held `:not(.x) ~ q`, the exact shape, and the hash was blind to it because specificity is a computation OVER the program and not a part of it. It was a WRONG CASCADE and not a wrong number: HTML's `:is(table, thead, tbody, tfoot, tr) > form` beat an author's `table > form` whichever order the two were written in, which is how the user-agent sheet surfaced it |
| [ ] | D233 | `odd` AND `even` MUST REFUSE A TAIL, because dropping an `of` clause is a wrong MATCH and refusing the selector is only a lost rule | Every other An+B branch checked that nothing followed the argument; these two did not, so `:nth-child(even of li, .item)` parsed as plain `:nth-child(even)` -- the selector picks every second element among those matching `li, .item` and nome picked every second child. `An+B of S` is valid Selectors 4 and `op-nth` is `[code a b]` with nowhere to put a selector list, so nome cannot answer it; Selectors says an unsupported argument makes the selector invalid, and an invalid selector loses its rule, which is visible and recoverable. Ignoring the argument loses the AUTHOR'S MEANING and is neither. The deferral is named in `bb selectors` and checked both ways. And mutation testing asked for two more rows: making the `odd`/`even` branch refuse everything changed nothing anywhere, because WPT's corpus has no `:nth-child(even)` row and 17's only one carries the `of` clause -- a branch nothing reaches from either side is a branch a later fix can break in silence |
| [ ] | D229 | THE USER-AGENT SHEET IS GENERATED FROM HTML'S RENDERING SECTION, vendored verbatim, and the generator walks a LOCKSTEP TABLE of one phrase per CSS block | `display`'s initial value is `inline`, so a document with no user-agent sheet has no blocks in it -- `<head>` renders, `<div>` is inline, `<li>` is not a list item -- which makes this the one gap in the engine that made an answer meaningless rather than worse, and the roadmap put it first in P3 for that. It comes from the spec for the reason every table here comes from its data: a sheet written alongside the implementation is a sheet that agrees with it. The section holds SIX KINDS of CSS in thirty-eight `<pre><code class=css>` blocks -- the sheet, presentational hints, a quirks sheet, an encoding-conditional sheet and two shadow-scoped ones -- and only nineteen of them are a sheet every document gets, so extraction is one regex and CLASSIFICATION is the work. It is a lockstep table rather than a phrase search because a table walked in step with the blocks fails by name and line when one is inserted, removed or reworded, and the alternative is a default: the first draft defaulted to `ua` and swept the ISO-8859-8 block in, putting `unicode-bidi: bidi-override` on `*|*` in a sheet meant for every document. A CONDITIONAL SHEET THAT LOSES ITS CONDITION IS WORSE THAN A MISSING ONE and looks exactly like a working one |
| [ ] | D230 | The sheet is BYTES IN KIN and a door in `nome.ua`, handed to `sheet/build` at origin 0 with no privilege beyond its origin | Four arms sharing a byte table is what lets `bb identity` say the four cascades agree; four host files holding the same CSS is four places for them to stop agreeing. And it is not parsed in kin: a host calls `ua-fill` and then `sheet/build`, exactly as it would for an embedder's sheet, so a selector nome cannot compile invalidates its rule here as it would anywhere -- which is what CSS says to do with a rule from anywhere and is why NINETEEN of the sheet's 119 style rules are dropped. `bb ua` prints that number every run and the corpus names every one of the nineteen with a cause, checked BOTH WAYS: an unparsed selector the corpus does not list fails, and a listed selector that parses fails, so the list cannot outlive its causes. `NewConfig` carries the sheet because a config that omitted it would answer nonsense rather than answer less; a `Config` literal is how an embedder gets none |
| [ ] | D231 | `</dd>` AND `</dt>` NEEDED THEIR OWN END-TAG BRANCH, which the user-agent sheet's list corpus is what found | nome had a branch for `</li>` and none for these two, so they fell through to the generic special-element branch -- which generates implied end tags with a `but` of -1, and `dd` and `dt` are THEMSELVES implied-end-tag elements. `</dt>` popped the `dt` and then asked `pop-through` for a `dt` that was no longer there, which emptied the stack down past the `dl`: `<dl><dt>t</dt><dd>d</dd></dl>` lost its definition. `<dl><dt>t<dd>d` was always right, because an implied end goes through `close-list-item`, which passes the right `but` -- and that is why 1960 WPT tree-construction rows and 7021 html5lib tokenizer rows never caught it. The spec's rule is `</li>`'s with a different scope, DEFAULT rather than list-item, which is the only thing the two branches do not share |
| [ ] | D228 | An anonymous block is created PER RUN of inline children and only when a sibling is block-level, and the parent's child count is its OWN | `a<b>c</b>d<div/>e` is two anonymous blocks and not five: the three inlines before the `div` are one inline formatting context. Counting runs rather than children is the whole rule. And a block container whose children are ALL inline gets no anonymous box at all -- it already IS an inline formatting context -- which is why the wrapping pass runs only after every child has been seen, since whether a sibling is block-level is not known from any one of them. THE BUG THIS SHAPE INVITES: a box's children are a contiguous run in one arena, so an anonymous box's children go AFTER the parent's run -- and measuring the arena to get the parent's count gives it its grandchildren as well. The first version did that and every mixed-content row showed the run twice, so `wrap-run` answers the parent's own count rather than the caller measuring |
| [ ] | D126 | The flattened tree answers a node's CHILDREN, not its successor | A flattened `next sibling` would have to know how the node was reached -- as a slot's assignment or as a plain child -- and there is nowhere to keep that. Children at a time needs no memory of the walk, and it is the shape layout wants: a box tree is built from a node's children |
| [ ] | D125 | A slot's assignment is stored ONE WAY and derived the other | `slotof[n]` is the slot a node went to; a slot's list is the host's children whose `slotof` is that slot, in tree order. Storing the list as well would be storing the same fact twice, and two copies of a fact are a chance for them to disagree -- which is the bug an arena is supposed to make impossible |
| [ ] | D124 | A pipeline's exit status is the gate, and reading its tail is not | The identity gate had been failing on the Rust arm for a commit, because `check … \| tail -3` shows three of four targets and the pipeline's status is `tail`'s. The rule is to read what the gate RETURNS; a gate whose output is skimmed is a gate that has been turned off |
| [ ] | D123 | `*\|div` is a type selector and reading the `*` as a universal made it match everything | The prefix has to ride in the compiled instruction, not be consumed and forgotten. The corpus could not catch it: WPT builds its namespaced elements with `createElementNS`, nome does not run script, and the four rows that would have failed were already excluded for want of the elements |
| [ ] | D122 | A row that passes for the wrong reason is excluded, not counted | Seven of the nine `font-tech()` rows answer correctly because nome reads an unknown function as a general-enclosed, which is not the rule the corpus is testing. Counting them would make the gate report on something else, and would make the number move when the font layer lands for no reason anybody could name |
| [ ] | D121 | `@supports` has two truth values where `@media` has three, and the difference is the question | Media Queries gives an unrecognised feature UNKNOWN so a stylesheet can ask whether it exists; CSS Conditional says a general-enclosed is FALSE, so `not (foobar)` is true. The same grammar shape, and collapsing them into one implementation would have meant getting one of the two answers wrong |
| [ ] | D120 | A gate's exclusions may all be one reason, and then the heading is the reason | All 42 are the vendored spec data being older than the test -- `<self-position>` without `flow-start`, `<baseline-position>` still written with `&&`. Re-vendoring moves them and nothing in the engine does, so each heading names the GRAMMAR rather than the value, and the file says which side is behind |
| [ ] | D119 | A comma beside an omitted optional is omitted too, and not before a list | CSS Values' own rule, and what makes `rgb(0, 0, 255)` a colour: the grammar writes the comma outside the optional alpha. Applying it before a `#?` list as well made `linear-gradient(red)` -- one colour stop -- a gradient, so the rule stops where a comma stops introducing a clause and starts introducing a list |
| [ ] | D118 | A primitive is a terminal whatever a data file says it is | mdn defines `<integer>` as `<number-token>`, which accepts `1.2`. The engine decides an integer by the tokenizer's own flag, and letting published data override that replaces a decision made correctly with one that is not. The compiler now refuses the substitution rather than taking it |
| [ ] | D117 | Only a `type` or a `function` entry in webref is a grammar | It also lists every KEYWORD a property accepts, as an entry whose type is "value" -- and `mix-blend-mode` accepts one called `color`. Taking that as the definition of `<color>` made every colour in the corpus invalid, which is the loudest a wrong merge has been and was still a merge that ran clean |
| [ ] | D116 | webref publishes CSS 2 as well, and first-one-wins gave a hundred and fifty properties their 1998 grammar | `display` came out `inline \| block \| … \| inherit` rather than `[ <display-outside> \|\| <display-inside> ] \| …`. The modules supersede the snapshot, so the snapshot is skipped by name -- a merge across specs needs to know which spec is not one |
| [ ] | D115 | A math function stands wherever its TYPE does, and the math layer is what says which type | `calc(2em + 3ex)` is a length and no grammar says so -- the spec says a math function is accepted wherever the type it produces is. Asking the evaluator what it produces is one rule; teaching every numeric terminal to recognise `calc`, `min`, `max`, `clamp`, `round`, `mod`, `rem`, `abs` and `sign` would have been nine |
| [ ] | D114 | The matcher maps a SET of positions to a set, rather than backtracking over orderings | `||` and `&&` are permutations. A matcher that committed to an order would have to undo it; one that walks states -- a position and which operands are used -- explores each once and is polynomial. Recursion here walks the GRAMMAR, whose depth a generated table fixes, which is why D83 permits it rather than forbidding it |
| [ ] | D113 | A generated table is checked against its SOURCE DATA, by a gate of its own | `drift` proves the four languages match the `.kin`; nothing proved the `.kin` matches the entity list, the colour keywords, the media features or the property data. A hand edit to one would have survived every gate in the project. `bb tables` regenerates each and diffs, and repairs nothing -- a gate that fixed what it found would report ok forever |
| [ ] | D112 | A compiled grammar is checked by printing it back out of the FLAT ARRAY, not out of the parse tree | The array is what kin reads, so the array is what has to be lossless. Printing the tree would prove the parser agrees with itself. All 495 property grammars round-trip, which is the whole claim the compiler makes |
| [ ] | D111 | A property table gate scores the READING of the table, not the table | Every assertion it can make is derived from the same data the table is, so the only honest claims are about the code: that the search finds every name, folds case, sees through escapes, refuses an absent name, and that expansion terminates in longhands. Whether `color` inherits is a question a browser answers, and that corpus is the cascade's |
| [ ] | D110 | The property list comes from mdn/data and the media features from webref, and the reason is one field | webref is generated from the specs and is the better authority on a grammar; it does not record which longhands a shorthand expands into, because that lives in prose. A cascade cannot expand `margin: 1px` without it. Each source is used for what it is good at, and the choice is written down rather than defaulted into |
| [ ] | D109 | A medium may have NO VALUE for a feature, which is not zero and is not unknown | `scan` on a screen: the feature exists, the medium is not scanned, and `(scan)` is false while `(scan: progressive)` is still a thing one may ask. A sentinel in the medium says so; treating it as zero would have made `(scan)` true for want of a value |
| [ ] | D108 | A ratio is compared as a QUOTIENT at a millionth, not by cross multiplication | `5900` times `8000` at a millionth each is fourteen digits, and no scale makes both sides of a cross product fit an i32. A quotient tells `5900/8000` from `5901/8000` with four decimal places to spare, and the corpus asks exactly that pair |
| [ ] | D107 | Media queries need THREE-VALUED logic, and two-valued would look like it worked | Media Queries 4 gives an unrecognised feature the value unknown, and `not unknown` is unknown. The corpus asks whether a feature exists by asking `(e), not all and (e)` -- which under two-valued logic says yes for every unknown feature. The bug would have been invisible without the corpus |
| [ ] | D106 | `!important` is `!` and `important` at the OUTERMOST level, and the parser is what takes it off the value | Three defects, all invisible to the declaration-list corpus and all found by the one-value one: it was matched inside blocks, it checked for *a* delim and *an* ident rather than for `!` and `important`, and the trimming was the harness's. Truncating the events at the `!` is also the only way `foo: 9000 ! /**/ IMPORTant` reaches the same value as `foo: 9000 !important` |
| [ ] | D105 | The singular parse entries differ from the plural ones by their REFUSAL, not their parsing | `parse a component value` consumes one and then requires the input to be over; `4px 4px` is two and so is not one. Writing them as "consume one, then check" rather than as separate parsers is what keeps them agreeing with the plural three |
| [ ] | D104 | Every parse event's aux is a TOKEN INDEX, and for a while four of them were not | `pe-block` and `pe-body` carried the opener's kind, `pe-prelude` and `pe-qualified` carried nothing, and `pe-important` carried an index into the event stream. An index yields the kind and the kind does not yield the index -- and a consumer that wants to re-read a block, compile a prelude or find where a value ends needs all three |
| [ ] | D103 | Specificity belongs to a selector, not to a rule | `a, #b` has two of them, and which one applies is which one matched. So the arena stores the rule's program offset and the cascade asks `specificity` about the member that matched. Packed ten bits at a time and saturating, because one extra class must never outrank an id |
| [ ] | D102 | The stylesheet arena's gate is a REGRESSION gate and says so | Four languages agreeing on a dump proves they agree and that the shape has not moved; it proves nothing about whether the shape is right. The conformance evidence arrives with the cascade, which is the first thing that can be scored against a browser's answer -- and claiming otherwise would be the kind of green light this project exists to avoid |
| [ ] | D101 | A row that is right to within one 64th of a pixel passes, and the count of them prints | `round(10cm,6cm) == 12cm` asks whether two spellings of one physical length agree. A float engine says yes exactly; nome rounds each literal to the layout unit first, so they can land a 64th apart. That is SPEC 7's documented cost, not a defect -- and it is also how a defect would start, so the number is on every run and two is what it should be |
| [ ] | D100 | There is no infinity and no NaN: an infinite result saturates and a NaN one invalidates the declaration | CSS Values 4 gives both a meaning and a 32-bit integer has neither. The alternative is a float in the middle of every length, which costs the identity gate. SPEC 7 states the divergence and `test/css-lengths/exclusions.txt` names the nineteen conformance rows it costs |
| [ ] | D99 | A bare `0` is a NUMBER here, and the property grammar is what may also take it as a length | The first version answered `lk-px`, on the grounds that `margin: 0` means zero pixels -- which is true and is still the wrong place to decide it, because `mod(0, 2)` is a number modulo a number and a layer that had already called the zero a length made it a type error. What `0` IS depends on where it is written |
| [ ] | D98 | `cells-drop` truncates TO a length and every use of it in the math layer wanted `remove n` | The two agree exactly when the stack holds only what is being popped, so the first test that failed was the first test with anything nested in it -- and the program it built was correct, which is what made it look like a parser bug. `pop-cells` is the only caller now |
| [ ] | D97 | A math function is PARSED into a postfix program and EVALUATED against a context, and the halves do not collapse | `min(15px, 1em)` cannot be folded without a font size, so parsing cannot answer it; the cascade runs one declaration against many elements, so evaluating must not re-parse. The parse uses an explicit operator stack for D83's reason: nesting depth is a document's to choose and a call stack is not a stylesheet's to spend |
| [ ] | D96 | EOF closes an unterminated math function, because CSS Syntax says it does | Not a leniency: WPT's own corpus writes `calc(min(1em, 21px) * 2` with no closing parenthesis and means forty pixels by it. A parser that refused it would be refusing a test that every browser passes |
| [ ] | D95 | Small, large and dynamic viewport units are ONE unit in print, and `vi`/`vb` are not | A page box has no chrome to retract, so `svw`, `lvw` and `dvw` can only ever equal `vw` -- answering them differently would answer a question nothing asked. `vi` and `vb` stay separate because which axis they name is `writing-mode`, a computed value the cascade owns. SPEC 2.2 |
| [ ] | D94 | A length is carried in 1/64 of a pixel and a ratio in millionths, and each kind names its own scale | They want opposite things: a length needs range and only needs the precision layout will use, so it is SPEC 7's LayoutUnit outright and is never converted twice; a multiplier needs precision and has no range. Inventing a third unit in between would have meant two conversions and a rounding argument at each |
| [ ] | D93 | The unit is folded in BEFORE anything rounds | The first version read the number at 1/64 of its own unit and converted after, which is fine for pixels and hopeless for centimetres -- 1/64 of a centimetre is more than half a pixel, and `2.54cm` came out 96.27 where the corpus says 96. Number and unit are one division now, rounded once |
| [ ] | D92 | A colour is a KIND and four integers, and `currentcolor` is one of the kinds rather than a sentinel triple | It is a reference to the inherited value, not a colour, so a triple that stood for it would be a triple the cascade has to know is special. A kind makes the caller handle it, which is what the caller has to do anyway |
| [ ] | D91 | The named-colour table is GENERATED FROM THE CORPUS, not typed alongside the implementation | Same argument the entity table makes: a list written by the same hand that writes the matcher is a list that agrees with it. `kin/scripts/colornames.py` reads `color3_keywords.json`, which is the file the gate then scores against |
| [ ] | D90 | Every arithmetic step states which operand could overflow an i32, because three of the first four did | `v * alpha-one` overflows above 0.02; `14 * one * 255` is what `1400%` costs; `rad` needed a base-100 long division because `n * one` does not fit. All four targets are i32 here by SPEC 7, so "it fits in practice" is not available -- the clamp goes before the multiply, not after |
| [ ] | D89 | A parser reached only through its callers is a parser tested only where they go | An+B was 100% through the selector corpus and 66% against its own. The six failures were all shapes a selector never writes -- a bare `3.1`, a spaced `+ n` -- and each was a real defect. Expose the entry point; run the corpus that exists |
| [ ] | D88 | A pseudo-class that cannot be true in print answers NEVER, and that is a fact rather than a gap | `:hover`, `:focus`, `:active`, `:target` and `:visited`: there is no pointer, no focus ring and no history in a PDF. SPEC 4 makes the boundary explicit and this is where it has a shape. `:link` is a real question and is answered |
| [ ] | D87 | Matching is RIGHT TO LEFT, over compound boundaries scanned once into a `Cells` | `div p` asks "is this a `p`?" first and looks for an ancestor only if it is; left to right would make every `div` search its subtree. The program is emitted left to right, and a variable-width stream cannot be read backwards without knowing where the instructions start |
| [ ] | D86 | A selector is COMPILED to a flat run of integers, and a functional pseudo's argument is inline after its length | The cascade runs a selector once per element per rule, so `[lang\|="en"]` is resolved to an operator code and two token ranges once rather than a million times. Inline rather than by pointer so the matcher walks one run |
| [ ] | D85 | A corpus may be excluded from where it PREDATES the spec or encodes the reference implementation's choices -- never from where it is inconvenient | Eight entries in `test/css-parse/exclusions.txt`, each naming which. The `~=` family were tokens in 2013 and are not now; an unmatched closer is a preserved token and `cssparser` calls it an error. Same rule as the html5lib exclusions, and the count prints on every run |
| [ ] | D84 | A parse event refers to a token BY INDEX and never copies it | A selector parser wants the token range of a prelude; a value parser wants the range of a declaration's value. Neither wants a copy, so a rule is described as positions in the token stream that is still sitting there -- the same decision the tokenizer made about the input |
| [ ] | D83 | `consume a component value` uses an explicit `Cells` of expected closers, not recursion | A recursive descent over `((((…` a million deep overflows the stack in every language kin targets, and CSS Syntax bounds nesting nowhere -- so the depth has to live where a document cannot exhaust it. My first attempt hand-rolled three slots, which is shallower than `@media (min-width: calc(1px + 2px))` |
| [ ] | D82 | `url` is matched against the DECODED name, and NUL becomes U+FFFD at the point a code point is read | Both are spec, and both are the reading that is not obvious. The url one has teeth beyond conformance: a name that could escape its way past a `url` check would be a way past a resource policy. The NUL one is input preprocessing done lazily, because a pass would move every offset in the file |
| [ ] | D81 | A CSS token spans its SOURCE, delimiters and all, never its value | A value cannot be a span -- an escape is more bytes than the character it denotes -- so the delimiters are the only honest boundary, and the corpus records them the same way. The same conclusion HTML's character references forced |
| [ ] | D80 | A shadow root and a template's contents hang off an element by `nf-shadow`, a second edge that is not tree structure | "Not in the document" is exactly "not reachable by a tree walk", so contents cannot be children. One cell per node buys both, and `first-child` stays the only way down |
| [ ] | D79 | "Allow declarative shadow roots" is a flag on the PARSE, and nome sets it for expansion output | A document parse allows them and `innerHTML` does not -- WPT's opt-in test is explicit. An expander answers HTML parsed as a FRAGMENT, so without opting in every shadow root an expander writes would come back an inert `<template>`, and SPEC 1's promise would be false for the one path that produces it |
| [ ] | D78 | Read the spec source when the corpus and reasoning disagree twice | `<template></template><p><frameset>` cost three rounds of guessing at `frameset-ok`. The answer was two rules, not one: a `<frameset>` needs the second stack element to BE a body (which is what rules one out inside a template), and the implied `<body>` in "after head" sets `frameset-ok` back to OK -- the only rule in the spec that ever does. `curl` on whatwg/html's `source` and a grep found both in one call |
| [ ] | D77 | The tree builder DRIVES the tokenizer: `feed` steps, parses, then asks the tree what content model comes next | Whether a `<title>` opens RCDATA depends on the namespace of the element just inserted, which only the tree knows -- so two passes could not be right, however convenient. The spec says the same thing: a tokenizer changes state because tree construction told it to |
| [ ] | D76 | An end tag in a cell checks ITS OWN name for table scope, not the cell's | `<table><template><td></tr>` keeps the cell open: there is no `tr` in table scope for the `</tr>` to close, because the template fences it off, so the token is simply dropped. Checking `td` instead closed the cell and put everything after it in the wrong place |
| [ ] | D75 | The "in select" and "in select in table" insertion modes are GONE, and `select` is no longer a special element | Verified against the spec's own enumerated list of insertion modes, which now has 21 and neither of those. Their rules moved into `in body`: a nested `<select>` is the close tag the document did not write, `<option>`/`<optgroup>`/`<hr>` close their own kind, and everything else is ordinary content. The provenance D75 previously owed is paid: whatwg/html#10557 proposed it but was CLOSED, so the PR number is not the citation -- the spec text is |
| [ ] | D74 | The tags that close an open paragraph are their own list, not "special" | `<div>` closes a paragraph and `<noscript>` does not, though both are special. Reading the two as one list put every `<noscript>` after the paragraph it was written inside |
| [ ] | D73 | A `#script-on` test is NOT APPLICABLE, not a failure | It asks what a parser does when it runs script, and SPEC 4 makes no-script a boundary rather than a gap. The count prints on every run, like the tokenizer exclusions |
| [ ] | D72 | Foreign attribute case is fixed by rewriting the arena run IN PLACE | Every adjustment the spec lists is case-only, so the lowercase and adjusted spellings are always the same length. Pushing a second copy would grow the arena by every attribute name in the document to change a handful of them |
| [ ] | D71 | `<![CDATA[…]]>` is a token carrying its SOURCE TEXT, and the tree builder decides what it means | A CDATA section is only one inside foreign content, which is a fact about the tree. A comment token could not carry the decision either, because `<!--[CDATA[x]]-->` produces identical data -- so the token keeps the brackets and the consumer reads them |
| [ ] | D70 | A NUL always gets a token of its own, even in the data state where it keeps its value | The tree builder IGNORES a NUL character and cannot ignore part of a span, so `\0filler` has to arrive as two tokens. Dropping it in the driver beats saying so in every mode |
| [ ] | D69 | A fragment's context element is NOT on the stack; `adjusted-current` and `reset-mode` substitute it at the bottom | That is the spec's own shape, and it is what makes `innerHTML` on a `<td>` parse its content as a cell's and on an SVG element parse it as SVG. Putting the context on the stack instead would make every scope test reach through it |
| [ ] | D68 | A breakout from foreign content forces HTML rules for that one token rather than re-asking | The spec says to reprocess "in HTML content", explicitly. In a document parse the two come to the same thing; in a FRAGMENT parse with an SVG context they do not, and asking again loops until the spin bound catches it |
| [ ] | D67 | Anything that walks children goes through `first-child`, never `nf-first` | Fields 4 and 5 are a union -- a doctype's public identifier, a processing instruction's data -- so reading `nf-first` on one of those gets a TEXT OFFSET and walks off into the arena. It is the cost of the union, paid in one place |
| [ ] | D66 | A stale corpus test may be excluded ONLY by naming a spec change with its number and date | `test/html5lib/exclusions.txt`, and the count is printed on every run so it is never invisible. An exclusion that said "this one is hard" would be a suite chosen to agree with the implementation, which is exactly what makes a corpus worthless |
| [ ] | D65 | `<?x>` is a ProcessingInstruction, per whatwg/html#12118 (merged 2026-06-25), not a bogus comment | The two corpora disagreed; the spec settles it. The tokenizer gets a token of its own and the tree builder a node kind. The eleven html5lib tokenizer tests that predate the change are excluded by name, and go away when that suite catches up |
| [ ] | D64 | Above its fixed header, the state `Cells` is a stack — that is where the template insertion modes live | A template inside a table returns to a different mode than one inside a body, so the parser needs a stack of them. It is parser state like everything else in those cells, and putting it there beat threading a tenth parameter through forty signatures |
| [ ] | D63 | A `<template>`'s children hang off a content FRAGMENT node, not off the element | That is what makes a template inert: nothing inside one is in the document, so nothing in one is styled, laid out or matched by a selector until it is cloned somewhere that is. Inserting into a template redirects to the fragment |
| [ ] | D62 | SVG and MathML are allowed inside a `<select>` | Recent, and what the WPT corpus expects; the older rule dropped them. Everything else in a select is still dropped outright rather than fostered |
| [ ] | D61 | Foster parenting takes TWO conditions: the mode flag AND the current node being a table part | Missing the second made `<table><math><mi>foo` put the `foo` outside the table -- the mode was `in table` so the flag was on, but the thing being inserted into was an `<mi>`, which holds text perfectly well. Worth 22 tests on its own |
| [ ] | D60 | The adoption agency's bookmark needs `insert-at`/`remove-at` on a `Cells`, so those live in `nome.cells` | The algorithm puts a rebuilt element back at exactly the position the old one held, which is the only way the formatting list keeps the order the document implied. A push-only list cannot express it |
| [ ] | D59 | Table scope is a SMALLER boundary set than default scope, not a larger one | Only `html`, `table` and `template`. That is what lets `</table>` reach past a `<p>` the default scope would stop at -- reading it as "default plus table" silently breaks every unclosed tag inside a table |
| [ ] | D58 | An element is its own token: `clone-element` rebuilds from the node, not from a saved token | "Create an element for the token" happens long after the token is gone, and everything it said -- name, namespace, attributes -- is on the element it made. Keeping tokens alive for the adoption agency would mean keeping the whole stream alive |
| [ ] | D57 | Element names are INTERNED at creation; every spec name test is an integer comparison | The algorithm asks "is the current node a `td`, `th` or `tr`" a hundred times over, and a parser comparing strings for each would spend its life in `memcmp`. A name outside the spec's closed lists gets -1 and behaves like a `<span>`, which is what the spec says an unknown element does |
| [ ] | D56 | A tag name is looked up from the INPUT BYTES, not by pushing it into the text arena first | Most end tags create no element and a start tag can be ignored outright, so interning through the arena would fill it with names of elements that do not exist -- and worse, would break the merging of adjacent character data, which relies on two runs being CONTIGUOUS |
| [ ] | D55 | Parser state lives in a fixed-size `Cells`, not in parameters | A dozen scalars -- the mode, the mode to return to, the head and form pointers, frameset-ok, and the token being processed -- threaded through twenty functions would be twenty signatures that change every time the spec mentions one more. It is the struct kin has no form for |
| [ ] | D54 | `Cells` — a growable, readable, writable run of i32 — is the third host type, beside `Blob` and `Sink` | Tree construction indexes into its stack: "has an element in button scope" walks it and the adoption agency algorithm reaches into the middle. A blob is read-only and a sink is write-only, so neither can be it. One primitive serves the arena, the stack and the formatting list because all three are the same shape |
| [ ] | D53 | `<![CDATA[` in the data state is a bogus comment; foreign content reaches the real thing through `tokenize-in` mode 5 | A CDATA section is only a CDATA section inside MathML or SVG, and whether we are there is a fact about the TREE. The tokenizer does not have it, so the tree builder says so — the same door `lastStartTag` comes through |
| [ ] | D52 | A NUL outside the data state is emitted as a charref token carrying U+FFFD | It is a character with no bytes in the input to point at, which is exactly what the charref token already exists for. The alternative was telling every consumer which state each text run came out of |
| [ ] | D51 | A tag that never reaches its `>` is walked twice: once by `tag-closes` to find out, once to emit | The spec drops such a tag entirely — `<a href="x` contributes nothing, not even an `<a>` — and a sink cannot take a token back. Both walks end a value at `value-end`, so a `>` inside quotes closes nothing in either |
| [ ] | D50 | The named entity table is two arrays — names end to end, rows pointing into them — and the lookup is a narrowing binary search | A fixed-stride table must be as wide as `CounterClockwiseContourIntegral` and pay 32 bytes for `lt`: 71,000 mostly-zero integers in four languages. And longest-match is the SPEC, not an optimisation, so a hash cannot answer it without being asked 32 times |
| [ ] | D49 | An attribute value is a run of value and charref tokens, joined by the consumer | Same reason a text run is: a decoded `&amp;` has no bytes to point at. It made `id="&NotEqualTilde;"` work, which a single span could not have |
| [ ] | D48 | The doctype token carries the NAME, and public/system/quirks follow as their own tokens | A doctype is four things and the stream has no way to say "a token with four fields". Quirks mode is decided by comparing the identifiers, so the tree builder needs them apart. It took the pass rate from 34% to 81% in one change |
| [ ] | D47 | `kin.lang/flat-array` chunks an oversized Java table into fill methods — fixed in kin, not worked around here | A Java array initializer is CODE, under a 64KB-per-method ceiling, so past ~8000 elements `javac` says `code too large` and the source gives no hint why. nome will hit it again (Unicode line-breaking classes), and so will everyone else |
| [ ] | D46 | `bb conformance` is a gate now that it is green, and was NOT one while it was not | A suite that covers the whole spec cannot go green until the implementation does, and vendoring only the tests that pass makes it green and measures nothing. What a partial number is for is not falling |
| [ ] | D45 | The html5lib suite is vendored verbatim rather than a corpus written here | A corpus written by the people who wrote the implementation agrees with the implementation. This one was written against the spec by people who had never heard of nome |
| [ ] | D44 | The runner may merge text runs, lowercase names, keep the first of a repeated attribute and normalise newlines — and nothing else | Each is a consequence of the stream pointing INTO the input: a tokenizer handing out offsets cannot rewrite a character it has no bytes for. Drawing the line anywhere else would be the runner doing the tokenizer's job and calling it a pass |
| [ ] | D39 | `entropy-u32` takes an index; it is not a generator | State in a port is state kin would have to thread through every caller. An index makes the value a pure function of a position, which is what makes the pinned case reproducible rather than merely repeatable |
| [ ] | D38 | The `Provider` and the rest of the expansion context are host-side API, not kin ports | Only an expander calls them, and an expander is the embedder's compiled code. It could not have been a kin port regardless: `acquire` answers an opaque thing whose type differs per key, and a kin tag has one type per target with no generics |
| [ ] | D37 | Resources are resolved HOST-side; kin receives blobs and never fetches one | Rust made it visible: `Blob` is `&[u8]`, right for a parameter, and a resolver must return an owned `Vec<u8>`. SPEC §2.1 already said the resolve phase is host-side and the `Document` carries resources |
| [ ] | D36 | flint's gate is not run while flint's own session is active | `check-kin` emits into that tree before comparing, so two runs are two writers. Corroboration is not worth corrupting somebody else's working tree |
| [ ] | D35 | A tag may carry `:needs` beside `:types`, and `type-of` is the one place a resolved tag becomes text | The place a type becomes text is the place that knows an import is needed. My first fix aliased the type into an already-imported package — a workaround in the consumer for a gap in the mechanism. Six sites read `[:types (t ctx)]` directly and now all go through `type-of`, so a tag added tomorrow is asked at every site rather than the ones somebody remembered |
| [ ] | D33 | Go's emitter puts a blank line between top-level forms | `gofmt` inserts one between a multi-line `var` and a `func` and rewrites the file otherwise. Narrows D25 rather than reversing it |
| [ ] | D34 | flint's gate is compared as a failure SET, not an exit code | That tree is worked on concurrently, so its own failures come and go; six cleared between two runs once, which an exit code would have reported as an improvement from kin |

## The flint gate is not always available

flint is worked on concurrently, so `./bin/check-kin` is red for flint's own
reasons at times and cannot adjudicate a kin change then. Observed 2026-09-16:
`sched does not agree across targets` and `rust produced no output`, both
present with kin's changes stashed, while `sched.kin` and `mapconj.kin` were
being edited in that tree.

**Compare failure SETS, not exit codes**, when that happens: capture
`grep FAIL` before and after, and require them identical. Six failures cleared
between two runs on one occasion — by work in flint, not by anything in kin —
which an exit code would have reported as an improvement.

**AND DO NOT RUN IT WHILE FLINT'S OWN SESSION IS WORKING.** `check-kin` EMITS
into that tree before comparing, so two runs at once are two writers. Observed
2026-09-16: five `check-kin` processes at once, one of them flint's own session
waiting on its result, the rest mine. kin's suite (278 assertions) and
`examples/go` already gate a kin change; flint's gate is corroboration, and
corroboration is not worth corrupting somebody else's working tree for.
Check `pgrep -f check-kin` first.

---

## Found in kin, not ours to fix here

Recorded so they are not rediscovered. Neither blocks nome; both would be kin
issues if nome ever needs them.

* **A `defstruct` tag cannot be used as an annotation.** `kin/tag` resolves a
  `^tag` through the file's REQUIRE SCOPE only, so the tag `defstruct` registers
  with `define-tag!` while generating is unreachable as `^span` on a parameter:
  `(defn ^I32 span-width [^span p] ...)` emits `func SpanWidth(p ) int` and
  `spanWidth( p)` — an empty type, silently. Affects all four targets and
  predates the Go work. Found kin `d303099`.
* **C# forbids a local that shadows one in an enclosing scope** (CS0136), where
  Rust, Go and Java allow it. Four `e`s in sibling branches compiled in three
  languages and not the fourth. Both C# constraints found so far are about
  NAMES and both are invisible until something compiles — which suggests kin
  could check them, since it knows every name it emits and the scope it emits
  it into. Found nome P2.6c.
* **C# forbids a member named like its enclosing type**, and kin does not
  notice. A `defdata` called `tracks` in namespace `nome.tracks` gives
  `error CS0542` while Rust, Go and Java accept it. kin knows both the
  definition's spelling and the unit's name at generate time, so this is a
  named refusal waiting to be written. Found nome P1.5.
* **A kin parameter name can collide with an imported package name in Go**,
  and the failure is a type error somewhere else in the function. A parameter
  called `sheet` in `nome.cascade` emits `func CcCollect(sheet *port.Cells, …)`
  in a file that also imports `nome/sheet`, so every `sheet.DeclAt` inside
  becomes a field access on a `*port.Cells`. kin knows the unit's requires and
  every parameter it emits, so this is checkable by name. Worked around by
  spelling the parameter `which`. Found nome P2.17.
* **`defstruct` has no constructor form**, so a struct can be declared but not
  built by `kin.lang` alone.
* **`:default-tag nil` emits an untyped local, and it bit nome immediately.**
  An unannotated `let` whose initialiser has no tag emits `  t = x % y;` in
  Java and `let t:  = x % y;` in Rust — no type, no error at generate time.
  `kin.lang`'s operators do not tag their product, so *any* `(let [t (rem x y)]
  …)` hits it: it was the first thing the four-language hello ran into. Both
  outputs fail to compile, which is the only good part. Worked around with
  `^I32` in `hello.kin`; the fix is either `op-form` propagating a tag or an
  untyped local being refused by name.

---

## Parking lot

- **A gate that only runs when it is obviously in the blast radius can rot,
  and three of them had.** D487 has the finding and the fix for the three;
  what is not fixed is the general shape. `bb harnesses` guards the Go
  harnesses, `bb drift` guards the generated tree, `bb hosts` guards the four
  host trees — and nothing guards the OTHER-LANGUAGE arms of the gates that
  run four languages, except running them. The cheap version would be a
  `bb arms`: compile every non-Go harness against everything, run none of
  them, which is exactly what `bb harnesses` does one language over.


- **A Rust arm built with overflow checks — the tool EXISTS and cannot be
  a gate yet, and the reason is the probes themselves.**
  `kin/scripts/check overflow` builds the Rust arm with
  `-C overflow-checks=on` instead of plain `-O`, which is what D442 named
  as the only tool that can catch an overflow: four arms are two's
  complement, so an overflow agrees with itself and the identity gate
  reports one answer, and no corpus or oracle can tell an answer that is
  right by cancellation from one that is right.
  **IT PANICS IMMEDIATELY, AT `shape.rs`'s `acc * 31`.** Every probe in the
  engine has one — a hash accumulator that overflows ON PURPOSE, wraps
  identically in four languages, and is the whole reason the identity
  answer is a single i32. So the run aborts at the first INTENDED overflow
  and never reaches an unintended one.
  **What it needs is a way to say `wrapping` in kin**, so the one place an
  overflow is meant can be told from the places it is not. That is a
  `kin.lang` change and belongs in `~/Projects/@3sln/kin`, not here. Until
  then the flag stays as a DIAGNOSTIC with no `bb` task, because a gate
  that always fails is not a gate — and whoever takes the kin change can
  run it the moment they have it. See D460.

- **`test/flex/FRAGMENT.md` is four documents in one file.** It was written
  for P3.14/P4.11 fragmentation and has since accreted the automatic minimum
  size, line collection, the cross axis and the main axis — four top-level
  sections that are not fragmentation, under a name that says they are. It
  should be split, or renamed to something that covers flex layout as a
  whole, once P4.1 stops growing. Cosmetic until someone goes looking for
  the cross axis under a name about page breaks.

- **Several counter names in one pass.** `nome.counters` resolves one name
  per run, and a document with three names is three runs; the caller loops.
  That is the right shape — the algorithm is per-name and a combined pass
  would carry a name on every cell of every set — and it is only worth
  revisiting if the loop ever shows up as the expensive part, which needs a
  document large enough to measure. Moved out of P3.17b because it is a
  performance question with no correctness content, and leaving it as an
  unticked step made the item look unfinished when it is not (2026-09-19).

- **A mutation pass's timeout kills the shell and not the program under it.**
  `kin/scripts/<name>` is a shell script that runs `go run .`, which compiles
  and then *execs a child*; Python's `subprocess.run(timeout=…)` kills the
  shell, the child is reparented, and a mutant that does not terminate keeps
  allocating after the pass has moved on. P4.7's non-termination check left a
  4.2GB process behind and had to be killed by hand, and an earlier run of
  the same mutation took the machine to its memory limit. The fix is one line
  — start the subprocess in its own process group and kill the group — and it
  belongs in whatever the mutation passes become if they stop being a script
  written fresh each time. P4.8's two passes do it — `start_new_session=True`
  and `killpg` on the timeout — so the shape is known; what is parked is that
  every pass is still written fresh and the next one will have to remember —
  and that the kill is on a TIMER, so an unbounded allocator gets two hundred
  seconds to work with. P4.9's second hang reached 3.8GB inside that window.
  A memory bound would be the better fence (2026-09-18).

- **The grapheme and word tables are not checked against the UCD either.**
  `bb bidi` now reads `DerivedBidiClass.txt` and `BidiBrackets.txt` a second
  time, in Go, and holds every one of the 1114112 code points against the
  generated table (D286). `kin/gbtable.kin` and `kin/wbtable.kin` have the
  same hole and the same twenty-line fix: `GraphemeBreakTest.txt` and
  `WordBreakTest.txt` exercise the *algorithm* thoroughly and the table only
  where their samples land. Not done with bidi because the two files are
  `DerivedCoreProperties.txt` and the emoji data as well as
  `auxiliary/*Property.txt`, so the second parse is not quite the same one —
  it wants its own sitting rather than a copy-paste (2026-09-18).

- **`<template shadowrootmode>` is in the spec's `in head` template rule**, not
  bolted on beside it: the rule branches on `shadowrootmode` and on a parser
  flag called "allow declarative shadow roots", and takes the declarative
  path *before* inserting the element. Seen while reading the source for
  `frameset-ok` (2026-09-16). P2.8 should start from that rule rather than
  from the outside.

- ~~**The tree builder should drive the tokenizer**~~ — **done**, P2.7e. What
  it leaves behind is the half it was also wanted for: `feed` still appends
  every token to one `Cells` that lives as long as the parse. Nothing reads
  the old tokens any more, so the arena could be reset at each step and the
  stream would stop holding a whole document at once. That is P8.8's question
  and wants its benchmark first.

Ideas raised and deliberately not scheduled. Kept so they are not re-derived.

* **Knuth–Plass line breaking** as an opt-in mode. Visibly better paragraphs than
  greedy first-fit, but it *disagrees with Chromium*, so it cannot be the default
  under a parity goal.
* **Expander answers a built subtree** rather than markup, to skip a parse
  (SPEC §13.2).
* **A kin bug: a deferred call's imports are lost in the Go arm.** A
  cross-namespace call nested as an *argument to a forward-declared function's
  call* emits `port.BlobU8` with no `import "nome/port"`, and the generated Go
  does not compile. Minimal repro, the four one-bit-apart variants that
  isolate it, the root cause and three candidate fixes are in the session
  scratchpad's `kinbug/repro.md`.

  The cause: `kin/target.cljc`'s `unit-frame` computes the header from
  `@needs` immediately after the body renders, but a deferred call's arguments
  are rendered later, when `kin.cljc`'s `output` settles promises — so the
  `need!` arrives after the header is written and is dropped. The anchor's
  *position* is late; its *content* is not.

  **Not fixed**, deliberately. nome works around it by defining callees before
  callers, which is what `kin/logical.kin` now does, and `bb check` compiles
  all four arms so the symptom cannot reach a commit unnoticed — that is how
  it was found. The fix belongs in `~/Projects/@3sln/kin` and the preferred
  shape is to register the need eagerly and defer only the spelling, since a
  deferred call already knows its home unit. Worth doing before a module needs
  a genuine mutual recursion across a namespace boundary, because the
  workaround is unavailable there.

* **A generic/template specialisation system for kin** — flint gathered the
  guiding cases in `doc/kin-specialisation-cases.md`. nome will have the same
  shape of duplication eventually.
* **`Projection` as the caching unit** (SPEC §13.6).
* **Masonry** (css-grid-3). Out of scope, said explicitly.
* **PDF form fields** from form controls.
* **XPS backend.** Page-shaped and absolutely positioned, so a writer over the
  display list. Unscheduled because no consumer has asked.
* **PPTX, and editable formats generally** (DOCX, ODF). *Not* nearly free, and
  the reason is specific: the geometry maps well — a `<p:spTree>` of absolutely
  positioned shapes in EMUs is close to our fragment tree — but **the consuming
  application re-lays-out the text** with its own line breaker and its own fonts,
  so every line break nome computed is discarded on open. Three ways out, none
  free: one text box per line (exact, uneditable in practice), paragraphs that
  reflow (editable, wrong), or glyphs as outlines (exact, and no text, search or
  accessibility). A second problem sits behind that one: a deck of loose
  positioned shapes is valid OOXML but is not a *real* deck — masters, layouts
  and placeholders need a mapping from HTML **semantics**, which is a different
  project from consuming a box tree. Revisit only with a named consumer and an
  explicit answer to the text question.
* **Speaker notes, transitions, slide animations.** No HTML/CSS source exists for
  them in this model; they would arrive through custom elements or data
  attributes, which is an extension rather than a backend.
