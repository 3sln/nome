# Settings

Settings belong to the engine configuration. Every binding accepts the same
spellings through `Config.setting` (with the binding's usual capitalization).
Configured choices override the native `NOME_SETTING_*` diagnostic environment
variables; wasm uses configuration without an environment.

## Job choices and limits

| Name | Default | Values / behavior |
| --- | --- | --- |
| `conformance` | `none` | `PDF/A-1a`, `PDF/A-1b`, `PDF/A-2a`, `PDF/A-2b`, `PDF/A-2u`, `PDF/A-3a`, `PDF/A-3b`, `PDF/A-3u`; claims can refuse at preflight |
| `pdf-ua` | `no` | `yes` adds PDF/UA-1 tagging/requirements independently of PDF/A |
| `font-sources` | `bundled` | `bundled+system`, `system+bundled`; see [fonts](fonts.md) |
| `extensions` | `off` | `on` admits registered prefixed CSS and PDF preferences |
| `n-up` | `1` | Integer from 1 through 64 page boxes per sheet side |
| `imposition` | `cut` | `fold` requires two-up; see below |
| `duplex` | `simplex` | `flip-long-edge`, `flip-short-edge` |
| `forms` | `static` | `interactive` makes HTML controls fillable AcroForm fields; see below |

Names and values are case-sensitive API strings; use the exact profile spelling
`PDF/A-2a`. Configuration errors refuse by name. These are independent choices:
selecting PDF/A does not turn on extensions, and a profile claim is not a claim
that an external certification suite has passed. PDF/A-1 transparency and
interpolated-image combinations can refuse; tagged n-up refuses as described
below. Supply semantic HTML, document language and title for accessible output.

Numeric bounds use Config's limit method. The [limits table](limits.md) is
generated from kin, including all defaults, environment names, units, scopes,
effective safety ceilings and the completed-stage timing caveat. A bound changes
neither layout nor bytes for an admitted job. [Resolver policy](security.md)
separately controls which resources may enter the document.

See a [language quickstart](../README.md#install) for construction and rendering.
Rust, Java and C# install settings/limits on the native execution thread until
replaced; wasm scopes them to its module instance. Go binds an engine context,
as described below. Fix environment inputs before concurrent work and prefer
explicit configuration for reproducible jobs.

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

```css unverified: illustrative CSS or maintainer command; outside packaged quickstarts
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

## Fillable forms

`forms: static` is the default: controls print as D1187's static marks and the
file has no interactive form. `forms: interactive` turns each placed HTML
control into an ISO 32000-1 §12.7 field with one widget annotation, and the
catalog names one `/AcroForm` dictionary with `/NeedAppearances false`.

| HTML | Field |
| --- | --- |
| text-like `input` (text, email, number, date, search, …) | `/Tx` |
| `textarea` | `/Tx`, Multiline |
| `input type=password` | `/Tx`, Password; no value is stored |
| `input type=checkbox` | `/Btn`; on state named by `value` (default `on`) |
| `input type=radio` sharing a name and form owner | one `/Btn` radio field, NoToggleToOff, a widget per radio |
| `select` | `/Ch` combo box; a list box with `multiple` or `size` > 1 |
| `button`, `input type=submit/reset/button` | `/Btn` push button with no action |

Hidden and image inputs stay static. `/V` and `/DV` carry the value D1187
printed (an empty date's `mm/dd/yyyy` placeholder is not a value), the checked
state, or the selected options' export values with `/Opt` and `/I`.
`maxlength` is `/MaxLen`; `readonly` is ReadOnly, `required` is Required, and
`disabled` is ReadOnly and NoExport. The label's text (else `title`, else
`aria-label`) is `/TU`.

Field names come from `name` as the §12.7.3.2 dotted hierarchy: `contact.email`
is field `email` under a non-terminal `contact`. Controls whose full names
coincide and are not one radio group are kept apart one level down (`dup.0`,
`dup.1`), so two HTML controls never become one PDF value. Unnamed controls are
named `field`; an empty segment is `_`.

Each widget's `/Rect` is the control's first placed border box plus one CSS
pixel round it. Its `/AP /N` is the static paint moved off the page: the value
glyphs of a text, choice or push-button control (the shell, chevron and date
icon stay on the page), and the whole native mark of a checkbox or radio, with
the clips and transforms they were drawn under repeated. Buttons also get their
other state painted from the same native mark. The printed page is therefore
the static one; `bb engine` compares the two at 96 dpi with Poppler's Cairo
backend and requires identical pixels. `/DA` uses the value glyphs' size and
colour with the standard `/Helv` font in `/DR`, so an edited field can be
regenerated; under a PDF/A claim `/DR` and `/DA` name the document's embedded
faces instead, and a push button's appearance is its `/Off` state (PDF/A-2
6.3.3).

Bounds: a control fragmented across pages is a field on its first page only;
controls in margin boxes or footnote areas, transformed controls' widget
rectangles, and `appearance: none` checkboxes (whose two states look alike)
are not specially handled. Tagged output (`pdf-ua: yes` or a PDF/A level-a
claim) refuses `forms-tagged-pdf` when the document has a control, because
PDF/UA 7.18.4 requires widget annotations nested in `Form` structure elements
that this slice does not yet build; n-up refuses `forms-imposition`. A document
without controls is byte-identical in both modes.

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
