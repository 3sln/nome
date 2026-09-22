# Does the host hand kin an arena that was never filled?

    bb seams

A gate with no corpus: it reads `kin/*.kin` for what every public entry point
takes, reads `host/go/**/*.go` for what the host passes, and answers.

## The shape it looks for

Two bugs found a day apart had the same shape, and no gate saw either: a kin
module that is right, a host that is right, and a seam between them nobody
asked about.

- **`:defined` was asked against an empty registry** (D514). The cascade built
  `reg := port.NewCells()` and passed it to every selector match, so every
  custom element read as undefined however it was registered —
  `x-card:not(:defined)` hid a card the engine had just expanded, the exact
  opposite of the idiom SPEC §2.0.1 describes.
- **The staleness rule read the engine's own registry comment** as the
  document's (D515), so every token matched itself and nothing was ever stale.

The first is what this finds. **A kin parameter that is not `^:mut` is one the
callee reads**, so handing it an arena nothing ever put anything into is either
a mistake or a placeholder — and from the call site the two are
indistinguishable, which is exactly why one sat there unnoticed.

## Why a checker and not a row

A row can only ask about a seam somebody thought of. `bb selectors` tests
`registry/defined` against a registry it builds itself and is right about
every case; `bb engine` had no `:defined` row at all. The one place the two
met was the one place nothing looked.

There are thousands of public kin entry points and the host reaches a large
number of them. This asks about all of them at once, and costs nothing to keep
asking.

## What it does not cover

- **The second bug.** Passing the *wrong* populated arena looks exactly like
  passing the right one; only a row that knows what the answer should be can
  catch that. `bb engine`'s staleness rows are that row.
- **Anything but Go.** The Rust host has no expansion loop yet, and when it
  does this should read it too.
- **Arenas filled through a helper.** A name assigned `port.NewCells()` and
  handed to a local function that fills it reads as empty here. There are none
  today; the first one will want the checker taught about it rather than an
  exemption.

## Scoped to a function body

Because a name is. The first draft matched names across a whole file and
reported the expansion driver's `reg` — a different `reg`, filled by a helper —
because the cascade's `reg` two hundred lines away happened to share the
spelling. A checker with a false positive is a checker people learn to ignore.
