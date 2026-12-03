# DOM input: the built DOM as the document input, and an optional XHTML compiler (D1466 design; D1467/D1468 built)

Status: **design only, no code changed.** Written for the owner's 2026-12-03
direction on XHTML input: "Rather than specifically supporting XHTML, it can
ship as a separate library and we provide a DOM-type layer (like the IL our
HTML compiles to) it can plug into. If we already have that, then maybe no
need for XHTML? But we can do it if it's small. And make it optional -- can be
turned off at build time."

Short answer: **the DOM layer exists, but it is not public.** Every SDK can
only be handed HTML text. A third-party parser has nothing to plug into
today. Separately, nome **already contains a well-formed XML 1.0 +
Namespaces reader** (`kin/xmlread.kin`, D1148, used for SVG images), so an
XHTML front end costs much less than it would otherwise. Recommendation (§5):
add the public tree-building seam with an XML/HTML mode bit first (about
1.5 agent-days across the four language SDKs). Then add the XHTML front end
on top as an optional piece that each host can leave out at build time
(about 1 agent-day).

## 1. What exists today, and where

### 1.1 The internal DOM, which is the IL

`kin/dom.kin` (`nome.dom`) is the document as three integer arenas, shared by
all four targets. The HTML parser, expansion, slots and the cascade all
read it:

| arena | stride | contents |
|---|---|---|
| `nodes` | 13 | kind, name/text start, span, parent, first, last, next, prev, attrs/attrs-last (or a doctype's public/system, a PI's data), namespace, interned tag, template-contents/shadow edge |
| `attrs` | 6 | name, name span, value, value span, next, namespace |
| `text` | 1 | one code point per cell; every string in the DOM is a run here |

- Node kinds: document 0, element 1, text 2, comment 3, doctype 4, template
  fragment 5, processing instruction 6 (HTML gained PIs in WHATWG PR 12118),
  shadow root 7.
- Element namespaces: HTML 0, MathML 1, SVG 2, none 3. `xmlread` also writes
  negative codes (-3, -4, ...) for unknown URIs, interned in the order they
  are declared. `nome.cssnamespace`'s `nq-match` rebuilds that order from the
  document's `xmlns` attributes, so `@namespace foo url(...)` already works
  for SVG images.
- Attribute namespaces: none 0, XLink 1, XML 2, XMLNS 3. They are numbered
  separately from element namespaces. `xmlread` adds -2 (SVG), -7 (XHTML),
  -8 (MathML) and the interned unknowns.
- `nf-tag` holds the interned element name from `nome.tags`. There are 166
  names that tree construction tests, and any other name gets -1. Code outside
  the parser tests the tag together with the namespace, because the tag table
  is shared across namespaces.
- What the HTML parser does to names: it ASCII-lowercases HTML names; it
  restores SVG and MathML case (`foreignObject`, `viewBox`, `definitionURL`);
  and it moves the `xlink:`/`xml:`/`xmlns:` attribute prefixes on foreign
  elements into `af-ns`. A `<template>`'s children go into a fragment hung off
  `nf-shadow`, so they stay inert. Declarative shadow roots become
  `nk-shadow`. `fill-selects` runs once the parse is over.

### 1.2 What a host does with it (`Engine.Expand`)

`host/go/nome/document.go` `expandStage`, with the same shape in Rust's
`parse` + `settle`, Java's and C#'s `ExpandStage`:

1. The registry comment is prepended to the source text (SPEC §2.0.1).
2. `tree.Build(bytes, nodes, attrs, text, ...)` runs, and the quirks bit is
   read from `st-doc-quirks`.
3. `takeRecord` reads the document's own registry record.
4. The expansion fixpoint runs. Expander answers are HTML fragments, parsed
   with `build-fragment`.
5. UA shadow trees and slot assignment run.
6. Sheets are added: UA, the encoding sheet, the quirks sheet when quirks is
   set, the hints sheet, `lh-sheet`, then the author sheets. Then the cascade
   runs.

Only steps 1-2 depend on the input being HTML text. Steps 3-6 only need the
arenas plus a quirks bit.

### 1.3 What is public, per SDK

| SDK | input it accepts | DOM it exposes |
|---|---|---|
| Go `host/go/nome` | `Engine.Expand(source string)`, `Engine.Render(source, medium)` | read-only: `Elements`, `TagName`, `Attr`, `ChildText`, `ShadowRoot`, `Quirks`, `Value` ...; `Document.Nodes/Attrs/Text` are exported fields of `*port.Cells` but undocumented and unvalidated |
| Rust `host/rust` | `Engine::expand(&str)`, `parse(&str)` + `settle` | the same read-only accessors |
| Java / C# | `expand(String)` / `Expand(string)` | the same accessors (SPEC §8: same shape in all four) |
| C API `host/c/nome.h` | `nome_expand(eng, src, len)`, `nome_render` | read-only `nome_elements`, `nome_tag_name`, `nome_attr`, ... |
| Wasm / JS `sdk/js`, C++ `sdk/cpp`, pod, CLI | HTML text only | read-only, via the C ABI |

`Document.Marshal`/`Unmarshal` (SPEC §9.1's bundle) carries the arenas, but
it is written **after** the cascade: computed style, the parsed sheets, fonts
and images. It is a serialization of finished work, not an input format.
`test/ir/*.ir` is the box-model IR of the identity gate, not a DOM.

**Conclusion: there is no public, documented seam a third-party parser can
feed.** The closest thing is writing into `Document.Nodes` from Go. That
works only in Go, skips every invariant (tag interning, depth and node
limits, template inertness), and has no mode bit to set.

### 1.4 What XML-ness changes, and what nome does today

Today nothing in the engine knows whether a document is XML or HTML. Where
behaviour depends on that, it keys on the **element's** namespace:

| behaviour | rule | nome today |
|---|---|---|
| type selector case (`DIV` vs `div`) | ASCII case-insensitive only for HTML elements **in HTML documents** (selectors-4 §6.1) | folds whenever `nf-ns == ns-html`: seven sites in `kin/selectors.kin` (`find-attr`, `op-type`, `op-attr`, `sel-name-hash`, `sel-el-keys`, `sel-el-attr-keys`, `sel-same-name`) and the bucket kinds in `kin/cascadeloop.kin` (`sel-key-type`/`sel-key-attr-html` vs kind 3/`sel-key-attr`) |
| attribute-name case in selectors | same rule | same sites |
| element and attribute names in the tree | the HTML parser lowercases; XML keeps case | the tree stores what it is given, and tag interning is exact against a lowercase table, so `<DIV>` in XHTML would correctly not be a `div` |
| quirks mode | never in an XML document | comes only from the HTML parser's doctype; a document built another way would have the bit off |
| `xml:lang` | the XML-namespace `lang` wins over `lang` on the same element (HTML §3.2.6.2), in both kinds of document | `ut-lang-attr` (hyphenation, `text-transform`, shaping) ignores the attribute namespace, so `xml:lang` counts but without precedence. `:lang()` (`lang-matches` through `find-attr-named`) looks only at no-namespace attributes, so it never sees `xml:lang`. The two disagree. |
| HTML-specific UA behaviour | HTML elements in an XHTML document are still HTML elements: UA sheet, presentational hints, `<template>`, `<select>` | correct as long as the elements are in namespace 0 |
| `<?xml-stylesheet?>` | XML's way to link a stylesheet | not read (the HTML parser turns it into a bogus comment) |

## 2. Proposed public DOM input API (the seam)

### 2.1 Kin: `nome.dombuild` (new, prefix `db-`)

The rule is kin first: everything that decides anything goes here, and the
hosts only plumb strings through.

    db-document  nodes xml                 -> 0          ; arenas must be empty; sets the mode bit
    db-element   nodes text name ns        -> node       ; interns the tag as the parser would
    db-attr      nodes attrs text el name ans value -> attr | -1 (not an element) | -2 (duplicate)
    db-text      nodes text value          -> node
    db-comment   nodes text value          -> node
    db-pi        nodes text target data    -> node
    db-doctype   nodes text name public system -> node
    db-append    nodes parent child        -> child | -1 ; detached child, legal parent, depth checked
    db-ns-element uri / db-ns-attr uri     -> code       ; URI to namespace code
    db-finish    nodes attrs text doc      -> 0          ; normalise, template contents, fill-selects

- **The mode bit** lives in the document node's namespace cell. It is
  `nf-doc-type` (an alias for cell 10 on a `nk-document`): `dt-html` 0,
  `dt-xml` 1. Every existing document already has 0 there, so the bit
  changes no bytes. It travels in bundles for free. A helper
  `doc-xml nodes` reads node 0. Every builder and parser creates the
  document first, so node 0 is the document; checking it costs two cell
  reads.
- **Tag interning** follows the HTML parser: an exact match against the
  table, except that an SVG name the parser case-adjusts (`foreignObject`)
  interns to that adjusted spelling's id, and only when the given name is
  spelled exactly that way.
- **Namespaces** are given as URIs and mapped in kin: XHTML, MathML and SVG
  map to 0/1/2, the empty URI maps to none (3), and any other URI maps to a
  new code "other" (-1) for both elements and attributes. A
  `[type]` selector never matches an attribute whose namespace is "other"
  (e.g. `epub:type`), while `[*|type]` does. Gap, stated rather than hidden:
  the builder cannot tell two unknown namespaces apart (the XHTML front end
  can, through `xmlread`'s interning).
- **`db-finish`** merges adjacent text siblings (a DOM can hand nome
  `"a"`,`"b"`, while the HTML parser always produces one node). It moves an
  HTML `<template>`'s children into its contents fragment, so third-party
  trees are inert in the same way. Then it runs `fill-selects`.
  Declarative shadow DOM is not applied: it is an HTML-parser feature, and
  an XML parser does not have it either.
- **Limits**: `new-node` already counts `lk-nodes`. `db-append` uses
  `node-link-depth`, so `lk-tree-depth` applies as it does to parsed trees.
  Names are only checked to be non-empty and free of whitespace. Checking
  the full XML `Name` production is the external parser's job.
- **CR normalisation**: text goes through `text-span`, so CR and CRLF become
  LF, as for every other string in the DOM.

### 2.2 Applying the mode bit

- New `name-folds nodes el` in `nome.dom`: 1 when `nf-ns == ns-html` **and**
  `doc-xml` is 0. It replaces the seven selector fold sites and the two
  bucket-kind choices in `cascadeloop.kin`. The rule-side buckets for a
  selector restricted to the HTML namespace (`!= 100` guards) must also be
  filed under kind 3. That only adds candidates that the matcher then
  refuses, so HTML output is byte-identical.
- Quirks: a built document is always no-quirks. In an HTML-mode build too,
  quirks stays off: HTML's "create a document" is no-quirks, and quirks is
  the parser's decision.
- `xml:lang`: `ut-lang-attr` and `lang-matches` both prefer
  (`an-xml`, `lang`), then (`an-none`, `lang`), on each element walking up.
  This is a behaviour change for HTML documents too. It reaches only foreign
  elements that carry `xml:lang` (the HTML parser namespaces it only there),
  so the inventory should show it as identical; `--expect-identical` will
  say.
- Not changed: presentational hints, the UA sheet and `<template>`/`<select>`
  handling stay keyed on the element namespace (correct for XHTML), and
  `<?xml-stylesheet?>` stays unread (a follow-up).

### 2.3 Per-SDK shape (thin plumbing)

| SDK | builder | entry point |
|---|---|---|
| Go | `nome.NewTreeBuilder(xml bool) *TreeBuilder`; `Element(ns, name string) int32`, `Attr(el int32, ns, name, value string) error`, `Text/Comment(s) int32`, `ProcessingInstruction(target, data)`, `Doctype(name, public, system)`, `Append(parent, child int32) error`, `Document() int32`; namespace constants `NamespaceHTML/SVG/MathML/XLink/XML` | `Engine.ExpandTree(*TreeBuilder) *Document` |
| Rust | `TreeBuilder::new(xml: bool)` with the same methods (`Result<_, BuildError>`) | `Engine::expand_tree(&self, TreeBuilder) -> Document` (plus `parse_tree` for the non-blocking split) |
| Java / C# | `TreeBuilder` class, same methods | `Engine.expandTree` / `ExpandTree` |
| C API | opaque `nome_tree*`: `nome_tree_new(xml)`, `nome_tree_element`, `nome_tree_attr`, `nome_tree_text`, `nome_tree_comment`, `nome_tree_pi`, `nome_tree_doctype`, `nome_tree_append`, `nome_tree_free` | `nome_expand_tree(eng, tree)`, which consumes the tree |
| Wasm / JS, C++ | wrappers over the C ABI (`Tree` class); JS can feed a `DOMParser` result straight in | `engine.expandTree(tree)` |
| pod | not exposed (its protocol is source text); revisit if asked | -- |

Each host splits its expand into "make the arenas" and "everything after"
(Rust already has `parse`/`settle`). The builder path inserts the engine's
registry comment as the document's first child and calls `takeRecord(true)`,
so expansion records behave exactly as for parsed HTML. Expanders still
answer with HTML fragments. A custom element in an XML document gets HTML
fragment parsing for its answer, and the docs will say so.

**Error model (builder):** misuse is reported at the call that misuses it:
appending an attached node, an illegal parent, a duplicate attribute, an
empty name, an unknown node id. Go and Rust return errors, Java and C# throw
`IllegalArgumentException`/`ArgumentException`, and C returns -1 and sets
`nome_last_error`. Limit breaches (`nodes`, `tree-depth`) surface as the same
named limit errors as for parsed HTML (SPEC §5.5).

**Identity:** existing HTML input goes through none of the new code except
the fold predicate and the `xml:lang` precedence, which is checked by the
four-host inventory with `--expect-identical`.

## 3. Optional XHTML front end

### 3.1 Scope

`xr-document`: `kin/xmlread.kin`'s `xr-parse` with a document mode. In that
mode it writes the mode bit and maps the XHTML namespace to 0. It interns
tags as §2.1 does (SVG image mode keeps exact `tag-id`, so SVG image bytes do
not move). It keeps comments and PIs as nodes. It ends with `db-finish`
(text merged, templates inert, selects filled).

What `xmlread` already does: UTF-8 and BOM UTF-16 decoding with XML `Char`
validation, newline normalisation, the XML declaration (version 1.0,
encoding UTF-8/UTF-16, standalone), element and attribute well-formedness,
matching end tags, duplicate expanded attribute names, namespace binding
rules (`xml`/`xmlns` reserved, undeclared prefixes refused, unknown URIs
interned), CDATA, the predefined entities and character references,
literal internal general entities from the internal subset, and a single
root element.

### 3.2 Security limits (SPEC §5.5 "untrusted input")

- **No DTD loading, no external entities, no parameter entities.** These are
  already refused: an external subset's identifiers are skipped and never
  fetched, and markup-valued entities are refused.
- **Entity expansion:** today it allows nesting depth 16, 256 declarations,
  and a 2 MiB cap on the whole text arena. A document needs its own
  **expansion budget** instead of the arena cap: a new limit `xml-entity-cps`,
  default 1,048,576 code points produced by entity replacement per document,
  generated into `docs/limits.md` like every other limit. A billion-laughs
  document stops at the budget with a named error. The depth bound of 16 and
  the declaration bound stay.
- **Size:** in document mode the 1 MiB source cap and the 8,192-node cap
  (both SVG-image bounds) give way to the existing `nodes` and `tree-depth`
  limits, so XHTML and HTML documents are bounded the same way.
- No network, no file access, and no XInclude, XSLT or `xml-stylesheet`
  processing.

### 3.3 Error model

XML's rule is that the first well-formedness error is fatal and no document
results. `xr-parse` gets an error cell. The loop records the offset of the
construct it is reading, and on failure kin computes **line and column**
(counted in code points on the decoded, normalised source) plus a reason
class: encoding, not well-formed, namespace, entity limit. The hosts return
`(*Document, error)` with `*XMLError{Line, Column, Reason}` in Go,
`Result<Document, XmlError>` in Rust, an exception in Java and C#, NULL plus
`nome_last_error` in C, and a non-zero exit in the CLI with
`file.xhtml:LINE:COL: not well-formed (REASON)`. There is no recovery and
no fallback to the HTML parser. That fallback is what browsers' "XML
parsing error" pages exist to prevent.

### 3.4 Excluding it at build time

The XML reader itself cannot be excluded, because SVG images need it. So
leaving out the front end removes about 150 lines of kin-generated code per
target (`xr-document`, the error/line logic) and the host entry point. The
saving is small and the main gain is a smaller attack surface. The switch
is per host:

| host | switch | default |
|---|---|---|
| Go | build tag `nome_noxhtml`; `xhtml.go` carries `//go:build !nome_noxhtml` | included |
| Rust crate | Cargo feature `noxhtml` (negative, following the existing `slim`); `#[cfg(not(feature = "noxhtml"))]` | included |
| CLI | `noxhtml = ["nome/noxhtml"]` | included |
| Wasm | `kin/scripts/wasm` already builds with `rustc --cfg 'feature="slim"'`; add `--cfg 'feature="noxhtml"'` for a smaller variant | the published wasm includes it |
| C API (Rust cdylib) | the same Cargo feature; `nome_expand_xhtml` is then absent from the library and `nome.h` guards it with `NOME_NO_XHTML` | included |
| Java (Maven) | the front end is its own class `nome.Xhtml` (static `expand(Engine, String)`); a `noxhtml` Maven profile excludes the source, or it ships as a separate `nome-xhtml` artifact | included in `nome`, profile to drop |
| C# (NuGet) | `Xhtml.cs` under `#if !NOME_NOXHTML`; `-p:DefineConstants=NOME_NOXHTML` | included |

Generated kin stays whole in every target. A host built without the front
end simply never calls `xr-document`, so `bb identity`'s four-host
comparison does not move.

### 3.5 CLI routing

When the front end is compiled in: inputs ending `.xhtml` or `.xht`, or
fetched with `Content-Type: application/xhtml+xml` (or `application/xml`/
`text/xml` whose root is in the XHTML namespace), go to `expand_xhtml`.
`--input-format html|xhtml` overrides the choice. Without the front end,
such inputs are an error naming the missing feature. They are **not**
silently parsed as HTML, because today's silent HTML parse is what keeps the
XHTML-reference WPT cases red.

### 3.6 Size estimate

| piece | agent-days |
|---|---|
| seam: `nome.dombuild`, mode bit, fold predicate, `xml:lang`, kin unit tests | 0.5 |
| seam: Go, Rust, Java, C# builders + `ExpandTree`, docs with Go and Rust XHTML/SVG/MathML examples, engine rows, mutants | 0.75 |
| seam: C API + Wasm/JS + C++ wrappers, `capi`/`wasm` gate cases | 0.25 |
| XHTML front end: document mode in `xmlread`, expansion budget limit, line/column errors, kin tests | 0.5 |
| XHTML front end: host entry points and switches (four hosts + C/Wasm), CLI routing, engine rows (well-formedness, billion laughs, case-sensitive selectors, `xml:lang`, template inertness), WPT XHTML references re-run | 0.5 |
| gates, inventory, SPEC "input formats" paragraph, api-diff `--write` | 0.25 |
| **total** | **about 2.75** (seam 1.5, front end 1.0, wrap-up 0.25) |

## 4. Alternatives considered

1. **External parser only (seam, no front end).** This is the smallest
   surface, and an embedder chooses its own XML stack (libxml2, `encoding/xml`,
   `quick-xml`, a browser's `DOMParser`). The costs: every SDK user who wants
   XHTML writes the glue themselves, the CLI cannot render `.xhtml`, the
   WPT XHTML references stay red unless the WPT harness carries its own
   parser, and the security limits become the embedder's problem.
2. **Bundled optional front end on top of the seam (recommended).** The
   parser is about 90% written already and shared with SVG images. It
   gets the same fuzzing, the same limits and the same four-target identity
   as everything else. It is optional per host. The seam stays the general
   answer for every other input format: EPUB packages, DocBook-to-XHTML
   output, Markdown ASTs.
3. **Front end without a public seam.** It would be cheapest (about 1 day),
   but it ignores the owner's preferred shape, and the mode bit would have no
   public way to be set.
4. **Expose the raw arenas as the API.** Zero code, but it is not
   validated, not portable (only Go exports the fields), and it would freeze
   the internal stride/union layout as a public contract. Rejected.
5. **XHTML via a separate repository/library.** It would duplicate
   `xmlread`, which nome must keep for SVG anyway. There is nothing to gain
   from keeping two XML readers.

## 5. Recommendation

1. Build the **seam** (§2) now, as the owner asked: public, documented as
   "bring your own parser", with the XML/HTML mode bit. That makes XML
   semantics (case-sensitive selectors, `xml:lang`, no quirks) expressible
   in every SDK.
2. Build the **XHTML front end** (§3) right after it, as an optional
   component, included by default and removable with `nome_noxhtml` /
   `noxhtml` / `NOME_NOXHTML`. It meets the owner's "if it's small" test:
   about 1 agent-day, because `xmlread` exists.
3. Follow-ups, not in the estimate: `<?xml-stylesheet?>`; unknown namespaces
   through the builder; expander answers parsed as XML in XML documents; pod
   exposure.

## 6. Owner decision and what was built (2026-12-03, D1467)

The owner approved §5 with one reframing: "rework the SDK so that the built
DOM is the main input, and then we can have the two compilers and any
third-party ones." So the seam is not a side door, it is THE input:

    bytes --compiler--> TreeBuilder --ExpandTree--> Document

- **Compilers.** A compiler (a front end) turns bytes into a `TreeBuilder`'s
  tree. nome's HTML parser is `HTMLCompiler` (Go), `HtmlCompiler` (Rust),
  `Compiler.HTML` (Java), `Compilers.Html` (C#); `CompilerFor(contentType)` /
  `compiler_for` / `Engine.compilerFor` / `Engine.CompilerFor` answer nome's
  own compiler for `text/html` and, when built in (D1468),
  `application/xhtml+xml`. A third-party compiler implements the one-method
  interface, or simply builds a `TreeBuilder`; nothing is registered.
- **`Expand(html)` is the HTML compiler and `ExpandTree`**, internally on its
  old fast path (the registry comment parsed in rather than inserted), so its
  output is byte-identical (the four-host inventory, `--expect-identical`).
- **Per SDK:** Go/Rust/Java/C# `TreeBuilder` + `ExpandTree` (`parse_tree`
  in Rust for the stepped loop); C `nome_tree_*` + `nome_expand_tree`; C++
  `nome::TreeBuilder` + `Engine::expand_tree`; Wasm `nome_tree_*` +
  `nome_parse_tree` and the JS SDK's `nome.tree(xml)` + `engine.expandTree`.
  pod is unchanged (its protocol is source text).
- **Kin:** `nome.dombuild` as §2.1; `doc-xml`/`name-folds` in `nome.dom`;
  the seven selector fold sites and the two bucket kinds use `name-folds`; a
  rule restricted to the HTML namespace is also filed under the exact-name
  bucket kind in an XML document only (so an HTML document's buckets are
  unchanged); `lang-attr-on` (`:lang()`) and `ut-lang-attr` read `xml:lang`
  first. Unknown namespaces are `ns-other`/`an-other` (-1).
- **Per-host proof:** `bb driver` renders four documents with
  `NOME_DRIVER_TREE=1`, where every arm parses the document into arenas of
  its own and rebuilds it node by node through its host's public builder (a
  third-party front end in miniature); the four hosts agree, and the tree
  prints the parsed document's PDF. `bb capi` builds an XML document through
  C and C++.

## 7. The XHTML compiler as built (D1468)

As §3 designed it, with these as-built details:
- **Kin.** `xr-document` is `xr-parse` in document mode. The mode travels
  in control cells, so `xr-read`'s image path reads the same bytes as
  before.
  - Comments and PIs become nodes, tags are interned by `db-tag`, and the
    tree ends with `db-finish`.
  - The text-arena cap and the 1 MiB source cap are image-only. In a
    document, `nodes` and `tree-depth` apply instead.
  - The entity budget charges every code point read inside replacement text,
    at every depth.
  - Errors are three kinds (encoding, not well-formed, entity budget), each
    with a line and column.
- **The budget was a kin constant (`xr-entity-budget`), not a configurable
  limit.** D1478 made it the `entities` limit (`NOME_LIMIT_ENTITIES`,
  default unchanged); running out is now a named breach, not an XML error,
  and the errors are two kinds (encoding, not well-formed), worded by kin's
  `xr-error-text`.
- **Opt-outs.** Each opt-out is built and checked by `bb xhtml`:
  - Go `-tags nome_noxhtml`;
  - Java without `XhtmlCompiler.java`, found by name through reflection, so
    leaving the file out needs no other edit;
  - C# with `NOME_NOXHTML`;
  - Rust and the C library with `--cfg feature="noxhtml"`, which compiles,
    and naming `XhtmlCompiler` there does not.

  `bb wasm` builds the module without it and checks that only the full one
  exports `nome_compile_xhtml`. `bb cli` builds the CLI with
  `--features noxhtml`.
- **Not built.** `<?xml-stylesheet?>` is still unread. A
  `NOME_LIMIT_*`-configurable entity budget, and XHTML WPT references
  re-run through the compiler, are left for later.
