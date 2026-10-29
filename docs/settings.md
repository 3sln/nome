# Settings

Settings belong to the engine configuration. Every binding accepts the same
spellings through `Config.setting` (with the binding's usual capitalization).
Configured choices override the native `NOME_SETTING_*` diagnostic environment
variables; wasm uses configuration without an environment.

## Extensions

`extensions: off` is the default. With it, `-nome-` properties are unknown,
prefixed descriptors are dropped during sheet preparation, and `@-nome-pdf`
contributes no catalog entries. This applies to style attributes, authored
sheets, fetched/imported sheets, and the final emission lookup.

`extensions: on` admits the registered property names and their grammars to the
ordinary cascade. Admission does not implement the remaining candidate layout
features in ROADMAP P6.8. The registered `@-nome-pdf` descriptors do affect the
PDF: `page-layout`, `page-mode`, `non-full-screen-page-mode`, `direction`,
`display-doc-title`, `duplex`, `print-scaling`, `pick-tray-by-size`, `num-copies`,
`hide-toolbar`, `hide-menubar`, `hide-window-ui`, `fit-window`, and `center-window`.

```css
@-nome-pdf {
  page-layout: two-page-right;
  display-doc-title: true;
  hide-toolbar: true;
  num-copies: 2;
}
```

Descriptor names inside this prefixed rule are unprefixed. Names and keywords
use CSS ASCII case folding and escapes. Unknown descriptors, malformed values,
extra tokens, and `!important` descriptors are ignored. Copy counts must be
positive decimal CSS integers no greater than 2147483647. Conditions such as
`@media` still apply. Document sheets contribute preferences; shadow-scoped
sheets do not configure the document catalog. Later valid declarations of the
same origin replace earlier ones; author descriptors outrank user and UA
ones. Catalog entries and viewer preferences use their separate PDF dictionaries.

PDF/UA requires the title to be displayed. A conflicting explicit false value
refuses emission with `extensions-pdf-ua-title-hidden`; other viewer preferences
share the single title-bearing `ViewerPreferences` dictionary.

`bb settings` verifies real render byte changes through Go, Rust, Java, C#,
C/C++, wasm/JS and pod. Source-keyed binding receipts are regenerated when
runtime inputs change; each arm must match the Rust PDF, and qpdf checks the
setting controls. No publication or remote workflow is part of this gate.

## Imposition and duplex

`n-up: 1` and `imposition: cut` are the defaults. Explicit one-up/simplex
preserves the ordinary PDF bytes. For n-up greater than one, each logical page
becomes a Form XObject with its original content, resources and clipping box.
Sheet sides place those Forms using the `im-order`/`im-slots` grid. There is no
scaling: cells use the maximum logical page width and height, and smaller pages
align at the top left. The sheet grows to fit the grid. Projection page counts
still describe logical pages; PDF page counts describe physical sheet sides.

`imposition: fold` supports two-up folios, pads the logical sequence to a
multiple of four, and emits both sides of each sheet. Other fold grids refuse
with `imposition-unsupported-fold`. Short-edge duplex rotates verso placements
and their annotations/destinations together. `duplex: flip-long-edge` and
`duplex: flip-short-edge` write `/DuplexFlipLongEdge` and `/DuplexFlipShortEdge`
in the single catalog `ViewerPreferences` dictionary. These job settings work
with extensions off. A nondefault configured duplex value overrides a stylesheet
`@-nome-pdf` duplex descriptor; default simplex allows the descriptor when
extensions are enabled. Default simplex alone adds no viewer preference.

URI annotations move with their logical page. Internal links and outline
destinations target the physical sheet side and transformed x/y location.
Outlines retain their logical hierarchy and order, including folio ordering.

Tagged PDF with n-up greater than one refuses with `imposition-tagged-pdf`,
including PDF/UA and the tagged PDF/A profiles. ISO 32000's marked-content and
structure-parent associations require explicit handling when content moves into
a Form; silently dropping tags would violate the accessibility claim. See
[ISO 32000-2 logical structure](https://pdf-issues.pdfa.org/32000-2-2020/clause14.html).
One-up tagged output keeps its existing valid structure path.

The settings gate checks two-up, four-up, folio, rotated folio and both duplex
choices across all four hosts plus C/C++, wasm/JS and pod. Independent PDF-point
matrices and pre-change logical programs/resources anchor the placement,
annotation and outline checks; an invoice control retains image/font resources.

## Concurrent Go execution

Each Go engine snapshots its configured settings and limits when `nome.New`
returns. Later edits to that Config, other engine constructors, and concurrent
renders cannot change the snapshot. An omitted choice reads the diagnostic
environment or Kin default; it never inherits another engine's configured value.
As with environment-based tools generally, set environment inputs before starting
concurrent work.

SDK entries bind a private native thread frame and restore the previous frame on
return or panic. Nested renders with another engine restore the outer settings.
Unmarshaled documents start with a default query context. Documents retain
their originating context for queries such as `Value`; staged
Expand/Resolve/Project/Emit calls can run on different goroutines. Task workers
inherit a copy under both serial and parallel execution; a worker's low-level
installation cannot change its caller or siblings. Independent renders overlap;
there is no global render lock. Keep exclusive access to each mutable Document
while a stage or lazy query changes it.

The native thread scope supports Darwin, Linux and Windows. Other Go platforms
refuse `execution-context-unsupported-platform`. Raw, unscoped `port` probes
retain synchronized process defaults for diagnostic compatibility; SDK renders
use their engine contexts. `bb go-context` runs overlap, snapshot, nested/panic,
staged and task-worker tests under Go's race detector.
