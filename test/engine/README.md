# The embedder-facing API

SPEC §8, in Go:

```go
eng := nome.New(cfg)
doc := eng.Expand(source)     // stage 0 + stage 1
doc.Value(el, "color")        // what the cascade decided
text := doc.Marshal()         // SPEC §9.1's bundle
```

`bb engine` exits non-zero on any failure. 12 checks.

**This is the first thing that looks like a library.** Every other gate reaches
into kin directly and wires the stages itself; this one calls `nome.New` and
`engine.Expand` the way an embedder would — which is the only way to find out
whether the pieces compose. The first two things it found were that they did
not.

## What is in the host layer, and why each thing is there

| | why it cannot be in kin |
| --- | --- |
| the expansion loop | D190 — an expander's answer is HTML and `nome.lang` cannot build a `Blob` from an arena |
| the expander registry | an expander is a func, and a kin tag names one host type per target with no generics |
| the stylesheet walk | per-sheet arenas, which kin cannot hold a collection of (D208) |
| the ports | SPEC §5.2 |

The *order* is still kin's. `xd-next` names the element and `xd-apply` applies
the answer and counts it; this layer never decides which element comes next,
because SPEC §7 depends on that order and four hosts deciding it would be four
chances to differ.

## The two bugs it found

**The registry must be interned into the document's text arena.** A registry
row is a *run in the caller's text arena* — the same one the DOM interns tag
names into — so that comparing a registration against an element compares two
runs and copies nothing. The engine built its registry at construction, into an
arena of its own, where it compared against nothing: every expander was
registered and none was ever reached. It is built per document now.

**The registry comment has to go into the document.** SPEC §2.0.1 makes
staleness a comparison between the registry a document *was* expanded under and
the one in force now, and a document carrying `nome:expanded` annotations with
no registry comment reads as stale — correctly, because nothing says what it
was expanded under. So an engine that annotated without recording re-offered
every element it had just expanded, for ever.

The expansions limit is what caught it: *the expansions limit is 100000 and
this document reached 100001*. That is SPEC §5.5 doing exactly what it is for,
and it is why the mutation that removes the comment fails loudly rather than
hanging — the fourth mutation this session to hit that distinction, and the
first where the bound was already in place.

The comment is **prepended to the source** rather than spliced into the tree,
because a comment is a node and the parser already builds one correctly — and
because it then travels with the document, which is the whole reason it is a
comment and not a field.

## The checks

| check | what it says |
| --- | --- |
| `a document cascades an inline style sheet` | the stages compose |
| `and answers the initial value for what nothing declared` | |
| `an inherited property reaches down the tree` | |
| `an expander is reached and sees its attributes` | the loop, the registry, and `Context` |
| `a declining expander runs exactly once` | a declined answer is still an expansion (SPEC §2.0.2), which is what stops the fixpoint |
| `a sheet added after the cascade does not retroactively apply` | a `Document` is a value; this is written down rather than hidden |
| `a document round trips` / `…keeps the cascade's answers` | the bundle through the public API |
| `a bundle this build cannot read is refused` | |
| `an engine holds the config it was built from` | and `an expander added after it is not in it` |
| `the recorded token is the one the engine was built with` | the one thing a shared config slice would corrupt — the func is shielded by the engine's own map, the token is not, and it reaches the document through the registry comment |

## What it does not cover

- **`project` and `emit`.** Phases 3–6. `Engine` has `Expand` and nothing
  else yet.
- **`<link rel=stylesheet>`.** A link names a resource and fetching one is the
  resolve phase's — an engine that fetched in `Expand` would make stage 1 do
  I/O, which SPEC §2.1 says it must not.
- **Ports on the config.** The struct has the medium and the root font size;
  the resource, clock and entropy ports are still package-level in
  `nome/port`, and moving them onto the config is what the remaining P2.23
  work is.
- **`ctx.acquire`** (SPEC §2.0, P2.3's `Provider`), and the disconnection
  result shape.
