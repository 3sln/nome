# Settings

Settings belong to the engine configuration. Every binding accepts the same
spellings through `Config.setting` (with the binding's usual capitalization).
Configured choices override the native `NOME_SETTING_*` diagnostic environment
variables; wasm uses configuration without an environment.

## Job choices and limits

| Name | Default | Values / behavior |
| --- | --- | --- |
| `output-format` | `pdf` | `png` writes one raster image per logical page; `svg` one SVG document per logical page |
| `raster-dpi` | `96` | An integer from 1 through 2400 for PNG output |
| `filter-dpi` | `300` | An integer from 1 through 2400: the resolution of [raster islands](#raster-islands) in PDF and SVG output |
| `eager-window-pages` | `128` | An integer from 0 through 1000000: the estimated page count above which a [ledger-shaped document renders a page window at a time](#eager-windows); `0` windows every such document |
| `time` | none | A scene's frame time (`2.5s`, `1500ms`, `1001/30000s`): renders the document's own `<script type="application/nome-timeline+json">` at that time, as a `screen` medium with `(-nome-video)` true (SPEC-VT.md); without it a document renders as print |
| `strict-timeline` | `off` | `on` makes a cue that matches nothing an error rather than a warning |
| `frame-size` | `1920x1080` | `WxH` (1 through 16384 each): a scene's size when its timeline names none |
| `output-scale` | `1` | A scene frame's raster scale, a rational (`1/2`, `0.25`) or `WxH` of the scene's aspect; layout stays at the scene's size |
| `svg-text` | `text` | `outline` draws SVG glyphs as paths instead of `<text>` in an embedded font |
| `quality` | `preview` | `thumbnail`, `draft`, `preview`, `review`, `master`: which rasteriser draws [raster units](#raster-islands) when a raster backend is installed -- the first three let the backend draw the units it can, `review` and `master` always use the built-in reference; without a backend every value gives the same bytes |
| `conformance` | `none` | `PDF/A-1a`, `PDF/A-1b`, `PDF/A-2a`, `PDF/A-2b`, `PDF/A-2u`, `PDF/A-3a`, `PDF/A-3b`, `PDF/A-3u`; claims can refuse at preflight |
| `pdf-ua` | `no` | `yes` adds PDF/UA-1 tagging/requirements independently of PDF/A |
| `font-sources` | `bundled` | `bundled+system`, `system+bundled`; see [fonts](fonts.md) |
| `extensions` | `off` | `on` admits registered prefixed CSS and PDF preferences |
| `prince-compat` | `off` | `on` reads stylesheets written for Prince through the [compatibility bridge](#prince-compatibility); implies `extensions` |
| `n-up` | `1` | Integer from 1 through 64 page boxes per sheet side |
| `imposition` | `cut` | `fold` takes two-up (folio), four-up (quarto) or eight-up (octavo); see below |
| `duplex` | `simplex` | `flip-long-edge`, `flip-short-edge` |
| `signature` | whole job | Sheets nested into one folded gathering, 1 through 256; see below |
| `creep` | none | A length (`0.1mm`, `0.25pt`; `pt`, `mm`, `in`, `px`) a folded page moves toward its spine per bifolium outside it |
| `sheet-size` | computed | `WIDTH HEIGHT` (e.g. `420mm 297mm`) or a name (`A5`..`A3`, `B5`, `B4`, `JIS-B5`, `JIS-B4`, `letter`, `legal`, `ledger`, `A2`, `A1`, `A0`) with optional `landscape`/`portrait`: the press sheet an imposition is centred on |
| `forms` | `static` | `interactive` makes HTML controls fillable AcroForm fields; see below |
| `encryption` | `none` | `aes-256` writes the ISO 32000-2 revision 6 security handler; see below |
| `user-password` | none | Text needed to open an encrypted file; needs `encryption: aes-256` |
| `owner-password` | none | Text that lifts the permissions; needs `encryption: aes-256` |
| `permissions` | `all` | `none`, or a comma list of `print`, `print-high`, `modify`, `copy`, `annotate`, `fill-forms`, `accessibility`, `assemble` |
| `factur-x` | `none` | `MINIMUM`, `BASIC WL`, `BASIC`, `EN 16931`, `EXTENDED`, `XRECHNUNG`; needs `PDF/A-3` and the invoice XML attached |
| `object-streams` | `off` | `on` packs every dictionary into object streams with a cross-reference stream |
| `color-conversion` | `none` | `cmyk` converts sRGB colour to the output intent's CMYK; see [CMYK and PDF/X](#cmyk-and-pdfx) |
| `pdf-x` | `none` | `PDF/X-1a`, `PDF/X-3`, `PDF/X-4`; needs an output intent and document dates |
| `output-condition` | `Custom` | The output intent's `OutputConditionIdentifier`, e.g. `FOGRA39` (printable ASCII) |
| `rendering-intent` | `relative-colorimetric` | `perceptual`, `saturation`: which of the output intent's B2A tables converts |
| `black-point-compensation` | `off` | `on` maps the source's black onto the output intent's when converting (Little CMS's `-b`) |

Files to embed are added with Config's attach method; see below.

Names and values are case-sensitive API strings; use the exact profile spelling
`PDF/A-2a`. Configuration errors refuse by name. These are independent choices:
selecting PDF/A does not turn on extensions, and a profile claim is not a claim
that an external certification suite has passed. PDF/A-1 transparency and
interpolated-image combinations can refuse; PDF/A-1 output carries a `/CIDSet`
for every embedded font and a classic cross-reference table (PDF 1.4 has no
object or cross-reference streams). Tagged n-up refuses as described
below. Supply semantic HTML, document language and title for accessible output.

Numeric bounds use Config's limit method. The [limits table](limits.md) is
generated from kin, including all defaults, environment names, units, scopes,
effective safety ceilings and the completed-stage timing caveat. A bound changes
neither layout nor bytes for an admitted job. The `work` limit (D1620) is a
deterministic layout work budget: a pass that lays out far more fragments than
its document's size warrants is refused by name within about twenty pages,
whatever the machine's speed; raise it as any other limit (`limit("work", n)`,
`NOME_LIMIT_WORK`, the CLI's `--limit work=N`). [Resolver policy](security.md)
separately controls which resources may enter the document.

See a [language quickstart](../README.md#install) for construction and rendering.
Rust, Java and C# install settings/limits on the native execution thread until
replaced; wasm scopes them to its module instance. Go binds an engine context,
as described below. Fix environment inputs before concurrent work and prefer
explicit configuration for reproducible jobs.

## PNG page output

Use `output-format=png` with the existing Config setting method in any
binding, including WebAssembly. Use `raster-dpi` to set the image resolution.
Each engine retains its chosen output format and DPI when other engines render
on the same thread or in the same Wasm instance.
The result starts with the first complete PNG and continues directly with
each subsequent PNG. Read the PNG chunks through `IEND` for each page.
An ordinary PNG reader can open the first image. The CLI writes a single
page at the requested path and multiple pages as `name-1.png`,
`name-2.png`, and so on.

```sh unverified: illustrative command for a built CLI
nome input.html -o pages.png --setting output-format=png --setting raster-dpi=192
```

The image includes the whole logical page with its margins and transparency.
The PNG records the physical density. The per-page raster limit is 16,777,216
pixels, with a maximum of 32,768 pixels on either axis. The ordinary pixel
budgets also apply to clip masks, opacity groups and other working surfaces.
PDF job settings such as imposition, attachments, encryption and conformance
apply to PDF output. The PNG renderer accepts decoded image rows and vector
image tapes. Sampled filter effects ([raster islands](#raster-islands)) are
sampled at `raster-dpi` itself, so their pixels are the page's.

## Raster islands

Some paint has no PDF or SVG operator and is drawn by nome's own rasterizer
and placed as an image: a CSS `filter` with `blur()`, `backdrop-filter`, an
SVG `<filter>` graph that is not plain vector paint, and (SVG output only) a
conic gradient. `filter-dpi` sets the resolution those islands are sampled
at in PDF and SVG output; the default 300 is print resolution. A filter in
an SVG drawn larger than its viewBox samples at that dpi times its scale, as
before. PNG output ignores `filter-dpi` and samples islands at `raster-dpi`.

```sh unverified: illustrative command for a built CLI
nome input.html -o out.pdf --setting filter-dpi=150
```

Higher resolution costs memory, time and file size roughly with the square of
the dpi. An island that would exceed the [`pixels` or `pixels-total`
limits](limits.md), or the rasterizer's 16,777,216-pixel surface, is sampled
at a lower dpi instead, nine tenths at a time and the same on every binding.
Islands above 96 dpi (192 for SVG output's conic gradient) may use only the
first half of `pixels-total`, so a document that fit the limits before this
setting existed and used less than half of them still renders; one near the
limit gets coarser islands, down to 24 dpi, before the limit applies. The
budget is a page's (D1714): the islands of one page share it, and a later
page starts again from the document's source pixels.
`filter-dpi=96` reproduces the earlier PDF output.

PNG pages, these islands and sampled filter primitives are *raster units*. An embedder can hand them to
a raster backend of its own: a `Config` call on every SDK, not a setting,
and the CLI's `--raster-backend`. The backend draws the units it declares
every capability and frame format for, from a documented stream called
tape v3, and the built-in draws the rest. The `quality` setting chooses:
under `thumbnail`, `draft` and `preview` (the default) the backend draws
what it can; under `review` and `master` the built-in draws everything,
because it is the reference. See [raster backends](raster-backend.md).

## Eager windows

A document that is one long table of plain rows can be rendered a window of
about 64 pages at a time instead of whole: the page writer then holds one
window's boxes and layout, not the whole document's. nome decides this from
the document's bytes, before it parses them, and only for a document of this
shape: exactly one `<tbody>`, with a `<table>`, `<thead>` and `<tfoot>` before
it; rows of plain `<tr>`/`<td>` markup with text only (a `class` attribute is
allowed); and nothing before or after the table that a window could change
(the generators' screen, SPEC 2.0.5: no positioned or floated boxes, no
counters, no other selectors that look across rows, and so on). The rows are
counted from their `</tr>` ends, and the document is windowed only when they
are more than `eager-window-pages` pages at 32 rows a page; the default, 128,
is two windows. Below that, or for any other document, the render is the
whole render it always was.

```sh unverified: illustrative environment for a program that calls Render or RenderTo
NOME_SETTING_EAGER_WINDOW_PAGES=0 ./render-ledger ledger.html ledger.pdf
```

The windowed PDF is the whole render's byte for byte. It costs CPU: the rows
are laid out once per pass, and an automatic-layout table takes three passes
(measure the columns, count the pages for `counter(pages)`, write), one with
known column widths two. A layout the windows cannot reproduce (more than one
table grid, a cell spanning rows or columns, a cell width hint in an
automatic table, layout that feeds back across a cut, a window that makes no
progress) is found before the first byte and rendered whole. The windows
also carry these job settings, each windowed = whole byte for byte:
`object-streams`, `encryption` with its passwords and `permissions` (the
file is held to its end either way; the render draws its entropy once),
attachments, `rendering-intent` and `black-point-compensation`. Any other
setting (PDF/A, PDF/UA, forms, imposition), any other job setting
(`sheet-size`, `signature`, `creep`, `color-conversion`, `pdf-x`,
`output-condition`, `factur-x`, an output intent), a second user stylesheet,
an expander or a generator keeps the whole render. `Render` and `RenderTo`
take the route in the four libraries, and so do the C ABI, Dart, the pod and
WebAssembly's synchronous `nome_render` (the JavaScript SDK's asynchronous
render is the staged one and does not). The CLI takes it for an HTML input
with no generator, and its warnings are the whole render's: a missing-glyph
warning is joined over the windows, and where the windows cannot give the
whole render's warnings (a missing hyphenation dictionary or word list, a
missing glyph a font pack could answer, two windows naming one missing
character in different font families) it renders the staged way instead, so
its output never changes. (Today a row with a character no font draws, or
with text that needs complex shaping, is layout the windows cannot
reproduce, so such a ledger renders whole anyway.)

## SVG page output

Use `output-format=svg` in any binding, including WebAssembly, or `--format
svg` on the CLI. The result is one standalone SVG document per logical page,
in page order, each starting with its own `<?xml` declaration: split the bytes
there. The CLI writes a single page at the requested path and multiple pages as
`name-1.svg`, `name-2.svg`, and so on.

```sh unverified: illustrative command for a built CLI
nome input.html -o pages.svg --format svg
nome input.html -o pages.svg --format svg --setting svg-text=outline
```

Each page's root `width` and `height` are its page box in points and its
`viewBox` the same box in CSS pixels. Text is `<text>` set in a subset of its
font embedded as a `data:` URL, every glyph at its own position, so the page
looks the same in any renderer that loads web fonts (browsers do; librsvg and
resvg read only installed fonts, so use `svg-text=outline` for them). A glyph
reads as its own character where that cannot move it -- Latin, Greek,
Cyrillic, symbols, CJK, kana and Hangul -- so those pages select and search as
text; other scripts' glyphs use Private Use characters. `svg-text=outline`
draws every glyph as a path. Images are embedded as `data:` URLs (JPEG as
itself, everything else as PNG), URI links are `<a>` elements, and blend modes,
opacity, clips and masks are SVG's own. A conic gradient is the one part drawn
as an embedded 192 dpi image. JPEG 2000 images are not drawn, and a JPEG's
separate alpha plane is not applied. PDF job settings (imposition, attachments,
encryption, conformance) apply to PDF output only.

## Extensions

`extensions: off` is the default. With it, `-nome-` properties are unknown,
prefixed descriptors are dropped during sheet preparation, and `@-nome-pdf`
contributes no catalog entries. This applies to style attributes, authored
sheets, fetched/imported sheets, and the final emission lookup.

`extensions: on` admits the registered property names and their grammars to the
ordinary cascade. The registered `@-nome-pdf` descriptors do affect the
PDF: `page-layout`, `page-mode`, `non-full-screen-page-mode`, `direction`,
`display-doc-title`, `duplex`, `print-scaling`, `pick-tray-by-size`, `num-copies`,
`hide-toolbar`, `hide-menubar`, `hide-window-ui`, `fit-window`, and `center-window`.
It also admits the `float` value `-nome-column-footnote`, a footnote whose body
goes to the foot of the multicol column its call is in (SPEC 12.2); with the
flag off the declaration is dropped like any invalid value.

`-nome-inset-inside` and `-nome-inset-outside` (`auto` or a length or
percentage) are a block-level box's margins on the binding edge of each page
and on the edge away from it: a right page is bound on its left, a left page
on its right (css-page-3's left and right pages, so a right-to-left document
starts on a left page). Content is laid out at each page's width. Inline boxes
and vertical writing modes keep their margins.

`-nome-pdf-role` retags an element in tagged output (PDF/UA, PDF/A level a):
its value is a standard structure type spelled as ISO 32000-1 spells it, such
as `BlockQuote` or `H2`, written directly, so no role map is needed. The root
element, links, form controls and pictures keep their types, no element becomes
`Document`, `Link`, `Form`, `Annot` or `H`, `Figure` or `Formula` needs the
element's own `alt` or `aria-label`, and list, table, table-of-contents, note
and ruby types are neither given nor taken (nor is an element retagged inside a
list, table row or similar); a refused or unknown value keeps nome's type. `-nome-hyphenate-patterns` parses but has no effect yet (SPEC 12.2).

```css unverified: illustrative CSS or maintainer command; outside packaged quickstarts
section { -nome-inset-inside: 2cm; -nome-inset-outside: 1cm; }
my-quote { display: block; -nome-pdf-role: BlockQuote; }
```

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

PDF/UA requires alternative text on every picture (ISO 14289-1 7.3). A picture
without any refuses emission with `pdf-ua-figure-alt`, naming what it is: an
inline `svg` (give it a `title` or `aria-label`), an `img` (an `alt`) or a CSS
`content` image (text after its slash). A decorative one -- `aria-hidden="true"`,
`role="none"` or `"presentation"`, `alt=""` -- is written as an Artifact and
needs none.

`bb settings` verifies real render byte changes through Go, Rust, Java, C#,
C/C++, wasm/JS and pod. Source-keyed binding receipts are regenerated when
runtime inputs change; each arm must match the Rust PDF, and qpdf checks the
setting controls. No publication or remote workflow is part of this gate.

## Prince compatibility

`prince-compat: off` is the default, and with it a Prince name is what it
always was: an unknown name, dropped, and the output is byte for byte what it
was before the setting existed. `prince-compat: on` (CLI `--prince-compat`)
rewrites each stylesheet's Prince names once, at sheet preparation (authored,
`style` attribute, fetched and imported sheets alike), before nome reads it,
and turns `extensions` on, since what it rewrites to is `-nome-` names. The
rewrite and its table are generated from B26's classification of Prince's
published CSS: see [Prince compatibility](prince-compat.md) for every name,
and [SPEC 12.4](../SPEC.md#124-the-prince-compatibility-bridge) for the policy.

- Exact names are renamed, in both of Prince's spellings where it has two:
  `@prince-pdf` to `@-nome-pdf` with its page mode, duplex, print scaling,
  paper tray and title descriptors (and their keywords: `show-bookmarks` is
  `use-outlines`; an `auto` nome has no word for drops the declaration),
  `margin-inside`/`-outside` to `-nome-inset-inside`/`-outside`,
  `caption-page` to `-nome-caption-page`, Prince 13's `float:
  prince-column-footnote` to `-nome-column-footnote`, and Prince's spellings
  of `bookmark-*` and `hyphenate-*` to the standard names.
- Prince 17's column footnote, `float-reference: column` with
  `float-placement: footnote` in one rule, becomes `float:
  -nome-column-footnote`.
- `-prince-pdf-role-map: key Type, ...` in `@prince-pdf` becomes a
  `key { -nome-pdf-role: Type }` rule per entry after the at-rule. A key is an
  element name; an entry whose type is not a standard structure type (Prince
  writes custom types into a PDF RoleMap; nome writes no RoleMap) has no nome
  form and is reported.
- Every other Prince name -- one whose nome counterpart differs, one SPEC 12.3
  refuses, one nome lacks -- stays as written (so nome drops it) and is
  reported once per document on the projection: Go `Projection.PrinceCompat()`,
  Rust `prince_compat()`, Java `princeCompat()`, C# `PrinceCompat()`, the JS
  SDK's `engine.princeCompat`, and `nome: warning: prince-compat:` on the CLI.
  Each line is the name, its class, nome's nearest name and the table's note.
- `-prince-pdf-profile`, `-tagged`, `-output-intent`, `-color-conversion` and
  `-prince-pdf-form` are job settings in nome (`conformance`, `pdf-x`,
  `pdf-ua`, the output intent, `color-conversion`, `forms`); a stylesheet
  cannot set them, so they are reported, and `nome migrate` prints them.

`nome migrate --from prince input.css [-o output.css]` writes the same
rewrite as a file, byte for byte the source between the rewrites (comments and
formatting kept), so a sheet moves to nome's names once rather than relying on
the bridge. It prints what it could not map (`nome: not mapped:`) and the job
settings to use (`nome: job setting: --setting conformance=PDF/A-3b`,
`--output-intent fogra.icc`, `--setting extensions=on` when the result uses a
`-nome-` name). Embedders have the same rewrite in Rust as
`nome::migrate_prince`.

```sh unverified: illustrative command for a built CLI
nome migrate --from prince print.css -o print.nome.css
nome input.html -o out.pdf --prince-compat
```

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

`imposition: fold` nests every sheet into one saddle-stitched gathering by
default. `signature: N` gathers N sheets at a time instead, each gathering
ordered as its own folio and the blank padding at the end of the job.
With `n-up: 4` a folded sheet is a quarto (2x2, eight pages) and with
`n-up: 8` an octavo (4x2, sixteen pages): the top row of each side is printed
upside down, so that the head fold turns it upright. `creep` moves each
folded page toward its spine by the given length for every bifolium outside
it -- the sheets outside its sheet and, in a quarto or octavo, its own
sheet's outer leaves; the trim block, its marks and
boxes stay where they are. `sheet-size` centres the computed sheet on a press
sheet of that size (css-page-3 7.5) -- `A3 landscape` is 420 by 297 mm -- one-up included (each page then becomes a
Form, so tagged output refuses as with n-up); a computed sheet larger than the
chosen one refuses `imposition-sheet-too-small`. The CLI spells the common
cases as `--impose booklet` (fold, two-up, `flip-short-edge`), `--impose
nup=N` and `--impose none`.

```sh unverified: illustrative command for a built CLI
nome book.html -o booklet.pdf --impose booklet --setting signature=4 --setting creep=0.1mm --setting "sheet-size=420mm 297mm"
```

### Crop marks, registration marks and bleed

css-page-3's `@page` descriptors `marks: crop | cross | crop cross | none`
and `bleed: auto | <length>` are document style, not job settings, and work
in every imposition. A page with marks or a non-zero bleed (`auto` is 6pt with
`crop`, else 0) becomes a sheet: the page box is moved in past its bleed and a
6pt mark band, its content is clipped to the bleed area, and the page
background (the `@page` context's own) extends over the bleed area. Crop marks
extend every page-box edge outward from the bleed edge; registration crosses
sit outside the middle of each side of the trim block. The page writes
`BleedBox` (the sheet less the mark band) and `TrimBox` (the finished page)
when they differ from its `MediaBox`; links and destinations move with the
content. Marks are 0.25pt strokes in registration colour (`/Separation /All`,
so they print on every plate; grey black on a screen) marked as artifacts, so
PDF/UA and PDF/A output stays valid. Under n-up the sheet takes the largest bleed and
every mark any page asks for; a cut multi-up sheet writes no single
`TrimBox`. PNG and SVG pages are the page box alone.

```text unverified: illustrative CSS or maintainer command; outside packaged quickstarts
@page { marks: crop cross; bleed: 3mm }
```

Tagged PDF with n-up greater than one refuses with `imposition-tagged-pdf`,
including PDF/UA and the tagged PDF/A profiles. ISO 32000's marked-content and
structure-parent associations require explicit handling when content moves into
a Form; silently dropping tags would violate the accessibility claim. See
[ISO 32000-2 logical structure](https://pdf-issues.pdfa.org/32000-2-2020/clause14.html).
One-up tagged output keeps its existing valid structure path.

In tagged output each link annotation sits under its `Link` structure element
(an `OBJR` and a matching `/StructParent`) and carries `/Contents`, the
alternate description PDF/UA 7.18.1 and 7.18.5 require: the link's accessible
name, which is a non-empty `aria-label`, else its text (an image giving its
`alt`), else its `title`, else its `href`. Untagged output writes no
`/Contents` on links.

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

## Attachments and Factur-X

Every binding's config can attach files: a name, the bytes, and optionally a
MIME type (default `application/octet-stream`), an ISO 32000-2 `AFRelationship`
(`Source`, `Data`, `Alternative`, `Supplement`, `EncryptedPayload`, `FormData`,
`Schema`; default `Unspecified`), a description, and a modification date in UTC
`YYYY-MM-DDTHH:MM:SSZ`.

| Binding | Call |
| --- | --- |
| Go | `cfg.Attach(nome.Attachment{Name: "factur-x.xml", Data: xml, MIME: "text/xml", Relationship: "Alternative"})` |
| Rust | `cfg.attach("factur-x.xml", &xml, "text/xml", "Alternative", "Invoice", "")` |
| Java | `cfg.attach("factur-x.xml", xml, "text/xml", "Alternative", "Invoice", "")` |
| C# | `cfg.Attach("factur-x.xml", xml, "text/xml", "Alternative", "Invoice")` |
| C / C++ | `nome_config_attach(...)` / `cfg.attach("factur-x.xml", bytes, "text/xml", "Alternative")` |
| JS (wasm) | `cfg.attach("factur-x.xml", bytes, {mime: "text/xml", relationship: "Alternative"})` |
| pod | `(config-attach cfg "factur-x.xml" xml-text "text/xml" "Alternative" "" "")` |
| CLI | `--attach invoice/factur-x.xml,Alternative,text/xml` |

Each file is an ISO 32000-1 §7.11.4 embedded file stream (deflated, with
`/Params` holding `/Size`, the MD5 `/CheckSum` and, from the attachment or the
document's `dcterms.modified`, `/ModDate`) and a file specification with `/F`,
`/UF`, `/Desc` and `/AFRelationship`; the catalog names them in its
`/EmbeddedFiles` name tree, sorted by name, and lists them in `/AF`. A name
given twice refuses `attachment-duplicate-name`; an unknown relationship, a
MIME type without one `/`, or a malformed date refuse when attached. PDF/A-1
and PDF/A-2 claims refuse `attachments-pdfa-part` (only PDF/A-3 may carry
arbitrary files).

FACTUR-X / ZUGFeRD 2.x: claim `PDF/A-3b` (or `3a`/`3u`), set `factur-x` to the
profile, and attach the CII XML as `factur-x.xml` (or `xrechnung.xml`,
`zugferd-invoice.xml`), usually with relationship `Alternative` (France, EN
16931 and above) or `Data` (Germany, MINIMUM and BASIC WL). The XMP then
declares the Factur-X PDF/A extension schema and `fx:DocumentType` `INVOICE`,
`fx:DocumentFileName`, `fx:Version` `1.0` and `fx:ConformanceLevel` beside
`pdfaid` part 3 (and PDF/UA's schema, in the same bag, under `pdf-ua: yes`).
Without PDF/A-3 it refuses `factur-x-needs-pdfa-3`; without the XML,
`factur-x-needs-invoice-xml`. nome does not validate the XML against the
Factur-X schematron; that is the invoice producer's step. (`bb engine` runs
veraPDF and Mustang on a sample invoice when they are installed.)

## Encryption

`encryption: aes-256` writes the standard security handler of ISO 32000-2
§7.6.4, revision 6 (`/V 5 /R 6`, crypt filter `AESV3`): every string and stream
is AES-256-CBC with its own IV, and the catalog declares Adobe extension level
8. `user-password` is needed to open the file (none: it opens without one);
`owner-password` lifts the restrictions (none: a random one nobody knows, so
the permissions hold). Passwords are prepared by SASLprep (RFC 4013: non-ASCII
spaces become a space, soft hyphens and joiners go, NFKC), as UTF-8, then cut to
127 bytes, as the standard says; one holding a control, private-use,
non-character, surrogate, display-changing or tagging character, or mixing
right-to-left with left-to-right text, refuses `password-saslprep`. `permissions` grants ISO 32000-2 Table 22's
bits; the default grants all of them, `none` none.

| Word | Bit | Allows |
| --- | --- | --- |
| `print` | 3 | printing |
| `modify` | 4 | other changes |
| `copy` | 5 | copying text and graphics |
| `annotate` | 6 | comments and form filling |
| `fill-forms` | 9 | filling existing fields |
| `accessibility` | 10 | extraction for accessibility |
| `assemble` | 11 | inserting, rotating and deleting pages |
| `print-high` | 12 | faithful high-quality printing |

PDF/A forbids encryption: any PDF/A claim refuses `encryption-pdfa`. PDF/UA
requires the accessibility bit (ISO 14289-1 7.16): `pdf-ua: yes` without it
refuses `encryption-pdf-ua-accessibility`. A password or permission list
without `encryption: aes-256` refuses `encryption-not-enabled`. Object streams
and attachments combine with encryption.

The file key, salts and IVs come from 32 random bytes the host reads from the
engine config's **entropy source** at every encrypting emission, mixed with the
file identifier in kin. The source is SPEC 8's Entropy port, and its default
is the platform's CSPRNG (Go `crypto/rand`, Java `SecureRandom`, .NET
`RandomNumberGenerator`, Rust `/dev/urandom` or std's OS-seeded keys), so every
encrypted file has fresh keys. It is read only when the job encrypts, and it
belongs to one config, so two engines in one process can use two sources.

| Host | Replace the source | Fix it for tests |
| --- | --- | --- |
| Go | `cfg.Entropy(io.Reader)` | `cfg.FixedEntropy(seed)` |
| Rust | `cfg.entropy(Fn(&mut [u8]) -> Result<(), String>)` | `cfg.fixed_entropy(seed)` |
| Java | `cfg.entropy(Consumer<byte[]>)` | `cfg.fixedEntropy(seed)` |
| C# | `cfg.Entropy(Action<byte[]>)` | `cfg.FixedEntropy(seed)` |
| C / C++ | -- | `nome_config_fixed_entropy(cfg, seed)` / `cfg.fixed_entropy(seed)` |
| pod | -- | `config-fixed-entropy cfg "seed"` |
| CLI | -- | `NOME_FIXED_ENTROPY=seed` |
| JavaScript | -- | `load(path, {fixedEntropy})` |

A fixed seed's eight bytes, little-endian, are repeated to fill the 32, so an
encrypted file is then a pure function of the document and the seed --
byte-identical in every host. **A fixed source is for tests only**: anyone who
knows the seed opens the file without its password. nome does not refuse one
(SPEC 2.3 is silent on it and the gates need it), so production must leave the
default or supply a CSPRNG. `NOME_FIXED_ENTROPY` is read only by the CLI and the
test drivers, which turn it into the config's fixed source; the library reads no
environment variable for it. A source that fails or runs short refuses the
emission `entropy-unavailable`.

The wasm binding (`wasm32-unknown-unknown`) has no random source of its own,
so each module instance's configs read a pool its embedder fills: the
JavaScript SDK supplies `crypto.getRandomValues` bytes before every emission
(`nome_entropy`), and its `fixedEntropy` load option is the test seed
(`nome_entropy_fixed`); a raw embedder that supplies neither gets
`entropy-unavailable`.

nome reads no clock: `/CreationDate` and `/ModDate` come from the document's
`dcterms.created` and `dcterms.modified` or are omitted, and a file identifier
is a content fingerprint, so there is no clock to configure (D1415).

## CMYK and PDF/X

`device-cmyk()` (css-color-5) is printed as DeviceCMYK ink in every PDF:
`color: device-cmyk(0 0 0 1)` is K-only black, and a whole per cent is exact.
PNG and SVG pages draw css-color-5's naive sRGB for it.

A colour in a profile's own space -- `@color-profile --press { src:
url(press.icc) }` and `color(--press 0% 70% 20% 0%)` (css-color-5) -- is
written in that profile's `/ICCBased` space, the profile embedded once; PNG
and SVG pages draw its sRGB through the profile. The profile is fetched through
the resolver like any resource. Under `color-conversion: cmyk` or a PDF/X
claim it is converted through the profile to the intent's CMYK instead, and a
CMYK colour whose profile is the intent's own bytes passes through untouched.
PDF/A-1 refuses a version 4 profile's colour (`pdfa-1-icc-v4`).

An output intent is a CMYK output ICC profile the embedder supplies -- nome
ships none, because press profiles are their owners' to license:

| Binding | Call |
| --- | --- |
| Go | `cfg.OutputIntent(profile)` |
| Rust | `cfg.output_intent(&profile)` |
| Java | `cfg.outputIntent(profile)` |
| C# | `cfg.OutputIntent(profile)` |
| C / C++ | `nome_config_output_intent(cfg, bytes, len)` / `cfg.output_intent(bytes)` |
| JS (wasm) | `cfg.outputIntent(bytes)` |
| pod | `(config-output-intent cfg profile-text)` |
| CLI | `--output-intent FOGRA39.icc` |

**Or a press profile pack** (D1488). With no output intent, a job that
converts asks the config's `Packs` (docs/research/pack-requests.md) for its
condition's profile -- and a job that does not convert, or has an intent,
asks nothing. `output-condition` picks it; unset or `Custom` is FOGRA51:

| `output-condition` | Profile | Pack | From |
| --- | --- | --- | --- |
| `FOGRA51` (default) | PSO Coated v3 (ISO 12647-2:2013 premium coated) | `icc/fogra51` | the ICC registry's `PSOcoated_v3.icc`, else ECI's `pso-coated_v3.zip` |
| `CGATS21-2-CRPC6` | GRACoL2013_CRPC6 | `icc/cgats21-2-crpc6` | the ICC registry |
| `CGATS21-2-CRPC5` | SWOP2013C3_CRPC5 | `icc/cgats21-2-crpc5` | the ICC registry |
| `JCS2011` | Japan Color 2011 Coated | `icc/jcs2011` | the ICC registry |

nome records each file's URL, size and SHA-256 (`release/press-profiles.tsv`)
and ships and mirrors none of them: every one is `fetch-only`, its licence
shown on the request, and the handler fetches it or refuses. A handler may
provide the file itself as bytes or as a source read by offset (Go
`PackSource`, Rust `PackDecision::ProvideSource`, Java
`PackDecision.provide(PackSource)`, C# `PackDecision.Provide(Stream)`, JS a
`Blob` or `ReadableStream`, C `nome_pack_decision`'s `read_at`, C++
`PackDecision::provide_source`), as the publisher serves it: a plain `.icc`
or `.icm`, or a `.zip` (nome reads the entry: stored or deflated, no
encryption, no ZIP64, one disk, never inflated past the pinned size). What it
gets must be the pinned bytes. The intent is then written with the
condition, `/RegistryName (http://www.color.org)` and the profile's
description. The CLI fetches it with `--accept-licences` (or a yes at a
terminal), or takes the file you downloaded: `--press-profile
PSOcoated_v3.icc` (or the `.zip`). Declined, failed or offline: the refusal
below, naming the pack.

With `color-conversion: cmyk` every sRGB colour -- text, fills, strokes,
borders, CSS and SVG gradients -- is converted to the intent's CMYK (ICC
relative colorimetric, no black point compensation; profiles whose B2A table
is `mft1`, `mft2` or `mBA `). `rendering-intent: perceptual` converts through
the profile's B2A0 table and `saturation` through B2A2 (else B2A0), with the
black point compensation Little CMS applies to a v4 profile's perceptual and
saturation intents. `black-point-compensation: on` asks for it under every
intent, as Little CMS's `transicc -b` and Adobe's "Use Black Point
Compensation" do: the source's black (sRGB's, or an `@color-profile`
profile's) is mapped onto the press's, which is found the way Adobe's
black point paper and Little CMS find it (a round trip through the press
profile, and a curve fitted to its shadows). Without conversion it changes
nothing. A profile's float `D2Bx` tables (multiProcessElements) are not
read: nome reads its `A2Bx` tables or matrix and curves, which ICC
profiles that carry float tables must also have. Images keep their own space and are never
converted; a CMYK JPEG passes through. A profile that is not a CMYK output
profile refuses `output-intent-not-cmyk` (and `-not-icc`, `-no-b2a`,
`-unsupported`); conversion without one (and no pack answered) refuses
`color-conversion-needs-output-intent`, naming the press profile pack of
the condition when it has one.

`pdf-x` claims PDF/X-1a:2003, PDF/X-3:2003 or PDF/X-4, converting as above
and writing the output intent, the identification, `TrimBox` and the PDF
version each needs. Give the document `meta name="dcterms.created"` and
`dcterms.modified` (UTC `YYYY-MM-DDTHH:MM:SSZ`; nome reads no clock) and set
`output-condition`. Links are not written under PDF/X (a press does not follow
them); the outline is. Refusals: `pdfx-needs-output-intent`,
`pdfx-needs-dates`, `pdfx-transparency` (X-1a, X-3), `pdfx-1a-rgb-image`,
`pdfx-jpx` (X-1a, X-3), `pdfx-interpolation`, `encryption-pdfx`,
`attachments-pdfx`, `pdfx-forms`, `object-streams-pdfx`
(X-1a, X-3), `pdfx-combined-claim` (with PDF/A or PDF/UA), and
`pdfx-device-rgb` when the finished file would still name RGB. veraPDF does
not validate PDF/X; `kin/scripts/pdfxcheck.py FILE X` is the checklist `bb
engine` runs. A claim is not a certification. An imposed job may claim PDF/X:
a folded sheet's `TrimBox` is its block, and a cut sheet of several pages
writes an `ArtBox` round its page boxes instead of a trim box.

## Object streams

`object-streams: on` moves every dictionary that is not a stream into ISO
32000-1 §7.5.7 object streams of up to 200 objects and writes a
cross-reference stream (§7.5.8), which makes small documents smaller. Tagged
output already packs its structure tree; this packs the rest. PDF/A-1 refuses
`object-streams-pdfa-1`. The default, `off`, is byte-identical to earlier
releases.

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

## Threads (the executor)

A render's independent units -- today a resolve's image decodes and the
page streams' deflate and the pages' display lists, 64 pages at a time (PP1
D1479, PP2 D1480), each embedded face's subset and streams (PP3 D1481), and the paint
inputs' background, border and radii rows, 2,048 boxes at a time (PP3
D1487), and, when an executor is configured, the text pass's leaf paragraphs,
32 at a time (PP4 D1496; with the serial default the walk breaks them itself),
and the layout facts' box rows, 2,048 boxes at a time (PP5 D1501; with the
serial default the loop makes them itself) -- run where the config's **executor** puts them (PP0, D1472; SPEC §6). An
executor is a fixed parallel-for: `run(n, job)` calls `job(i)` exactly once
for every `i` in `[0, n)`, on any threads and in any order, and returns when
every call has returned. **The default is serial**, one unit after another on
the rendering thread, and it is the byte reference: **the thread count never
changes a byte**, because the units are a function of the document and every
merge reads them in index order.

| Binding | Your pool | Stock pool at `k` workers |
|---|---|---|
| Go | `cfg.Executor(func(n int, job func(i int)))` | `cfg.Threads(k)` (`nome.Workers(k)`) |
| Rust | `cfg.executor(Some(Arc<dyn Executor>))` | `cfg.threads(k)` (`ThreadsExecutor`) |
| Java | `cfg.executor(com._3sln.nome.Executor)`, `Executor.of(ExecutorService)` | `cfg.threads(k)` (`Executor.workers(k)`) |
| C# | `cfg.Executor(Nome.Executor)`, `Executors.Of(ParallelOptions)` | `cfg.Threads(k)` (`Executors.Workers(k)`) |
| C | `nome_config_executor(cfg, fn, user)` | `nome_config_threads(cfg, k)` |
| C++ | `cfg.executor(fn)` | `cfg.threads(k)` |
| pod | -- | `config-threads cfg k` |
| CLI | -- | `--threads N` |
| JavaScript | -- | `load(path, {threads})`: the threaded module (`nome-threads.wasm`), else serial |

nome wraps every job before an executor sees it. A unit runs under the
engine's settings, limits and hyphenation dictionaries on whatever thread runs
it, in copies of its own; its failure is caught into its own slot (in the C
ABI a Rust panic never reaches the embedder's frames, which is the
`job(job_ctx, i)` callback's promise); and after the join the
**lowest-index** failure is re-raised, the one the serial loop would have met
first. An executor that skips a unit, runs one twice or returns before every
unit has finished is refused with `executor-contract`. A unit that asks for
parallel work again runs it serially, so an executor never re-enters itself.
The stock pools are bounded: `k` workers, the calling thread among them,
pulling indices from one atomic counter; Go's enter the engine's execution
context once per worker per run, not once a unit. Adapting a pool is a few
lines in your code -- rayon `pool.install(|| (0..n).into_par_iter().for_each(|i|
job(i)))`, an `errgroup` with `SetLimit`, TBB `parallel_for` -- and nome depends
on none of them.

JavaScript has two modules (D1498). The default, `nome.wasm`, is the
single-threaded `wasm32-unknown-unknown` build. `load(path,
{threads: k})` with `k` above 1 loads `nome-threads.wasm` instead, built for
`wasm32-wasip1-threads`: one shared memory, a pool of `k - 1` Workers started
once and parked between renders, the calling thread the `k`th. It needs
`SharedArrayBuffer` -- in a browser a cross-origin isolated page
(`Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Embedder-Policy:
require-corp`) and nome loaded in a Worker, since the main thread may not block
-- and falls back to the serial module, saying why in `nome.threadsFallback`,
where it cannot run. The bytes are the same either way. Both modules import
the [raster callbacks](raster-backend.md#the-port). An engine with a JavaScript
raster backend emits on the calling JavaScript thread.

Small documents have nothing to split: for them a service runs N documents on
N threads, which engines already allow (no global render lock). The executor is
for long documents. Two environment pokes are for gates, not for embedders:
`NOME_TASKS=parallel` selects the stock pool where no executor is configured
(`bb repeat`, `bb tasks`), and the test drivers read `NOME_THREADS=N` (the
inventory's `--after-threads N`).

## Pack requests

A render whose warnings name a missing hyphenation dictionary, a missing
segmentation word list or characters no font draws can ask for them (B15,
D1462; [the design](research/pack-requests.md)). The engine writes the
requests from nome's pinned catalogue (`release/resources.tsv`): the
resource's id, kind, the tag it is registered for, format, exact size,
SHA-256, SPDX licence, whether nome may redistribute it, version, URLs best
first (the pinned one, the same commit on jsDelivr, then the app's mirrors)
and what the render falls back to without it. A `Packs` on the config answers
them, emon's pack SDK in nome's names:

| | Go | Rust | Java / C# | JS / Wasm | C |
| --- | --- | --- | --- | --- | --- |
| on the config | `Config.Packs(p)` | `Config::packs(Some(rc))` | `config.packs(p)` / `Config.Packs(p)` | `config.packs(p)` | `nome_config_packs` |
| default | `NewPacks()`: NEVER | `Packs::new()` | `new Packs()` | `new Packs()` | mode 1 |
| turnkey | `DefaultPacks()` | `Packs::defaults()` | `Packs.defaults()` / `Packs.Defaults()` | `Packs.defaults()` | mode 3 |
| setters (chain) | `Mode`, `Required`, `Fetcher`, `CacheDir`, `CacheLimit`, `Mirrors`, `Catalogue` | `mode`, `required`, `fetcher`, `cache_dir`, `cache_limit`, `mirrors`, `catalogue` | `mode` / `Mode` ... (overloads read them back) | `mode`, `required`, `fetcher`, `cache`, `cacheLimit`, `mirrors`, `catalogue` | flags of `nome_config_packs` |
| read back | none | `get_mode`, `get_required`, `get_cache_limit` (`std::process::Command`'s idiom: the builder has the bare name) | `mode()` / `Mode()`, `required()`, `cacheLimit()` | none | none |
| HTTP fetcher | `HTTPPackFetcher()` | `packs::http_fetcher()` | `Packs.httpFetcher()` / `Packs.HttpFetcher()` | `Packs.httpFetcher()` | the default |
| hook | `OnPackNeeded` | `on_pack_needed` | `onPackNeeded` / `OnPackNeeded` | `onPackNeeded` (may be async) | `hook` |
| events, status | `OnPackEvent`, `OnPackStatus` | `on_pack_event`, `on_pack_status` | `onPackEvent`, `onPackStatus` | `onPackEvent`, `onPackStatus` | `event`, `status` |
| notes | `TakeNotes()` | `take_notes()` | `takeNotes()` / `TakeNotes()` | `takeNotes()` | `nome_config_pack_notes` |

- **Modes.** NEVER (1, the default) asks no hook and fetches nothing: the
  render is the one a config without `Packs` prints. CACHE (2) uses what is
  in memory or the cache and asks the hook, but never uses the network.
  AUTO (3) fetches: what the hook says to fetch, or everything when there is
  no hook.
- **The hook's answers.** FETCH (the fetcher, AUTO only), PROVIDE (bytes),
  DECLINE, DEFER (missing for this render, asked again next time). A hook
  that throws or panics declines.
- **Integrity.** Every byte -- cached, provided or downloaded -- must be the
  request's exact size and SHA-256 before it is cached or registered; a
  cached file that is not is removed. `nome resources fetch` asks the same
  URLs in the same order (the pinned one, jsDelivr, then `--mirror`s; HTTPS
  only). A fetcher asks only HTTPS URLs, or
  HTTP to a loopback host, follows no redirect and stops past the pinned
  size; the next URL is tried after a failure or a mismatch.
- **Cache.** `ROOT/resources/sha256/HEX`, the `nome` command's layout and
  root (`NOME_CACHE_DIR`, an absolute `$XDG_CACHE_HOME/nome`,
  `~/Library/Caches/nome`, `%LOCALAPPDATA%\nome\cache`, `~/.cache/nome`);
  the JavaScript SDK uses Cache Storage, IndexedDB or that directory under
  node, or a cache the embedder supplies (`get`, `put`, `delete`).
- **Memo** (D1478). Beside each cached file, `ROOT/resources/memo/HEX` holds
  the size and modification time (microseconds) the file had when it was last
  hashed or written (`nome-pack-memo SIZE MTIME`, kin's `pq-memo`). A later
  read whose file has that size, that time and the pinned size is used
  without hashing it again (no `verifying` status); any other is hashed and
  the memo rewritten. The residual risk is bytes changed under a kept size and
  time, which only a writer to the user's own cache can do (one who could as
  well replace the program); `nome resources verify` hashes everything. The
  node directory cache keeps memos too (`stat`, `memo`, `setMemo`); Cache
  Storage and IndexedDB hash every read.
- **Cache limit** (D1478, off by default). Go `SetCacheLimit(bytes)`, Rust
  `.cache_limit(bytes)`, Java `cacheLimit(bytes)`, C# `CacheLimit(bytes)`, JS
  `.cacheLimit(bytes)` (a cache with `list`, as the node directory's), the CLI's
  `--cache-limit BYTES`, the pod's eighth `config-packs` argument: after a file
  is written, the least recently used other files are deleted until the cache
  fits (kin's `pq-evict`; a use is the memo's time, rewritten on every use,
  else the file's own; never the file just written). D1483: the C API's
  `nome_config_pack_cache_limit(cfg, bytes)` (after `nome_config_packs`; 0 is no
  cap, a negative one or a config with no Packs is -1) and C++
  `Config::pack_cache_limit(bytes)`; and `nome resources prune --max-bytes N`
  runs the same eviction once over the cache, whatever names the files (a
  locked file goes if it is the least recently used; `nome resources fetch`
  restores it), taking no `--all` and no names.
- **Summary and snapshot** (D1483). Each `Packs` keeps the last status of every
  pack it has answered in a table kin owns (`pq-status-record`; a tab or newline
  in a reason is a space) and reads it two ways (`pq-status-report`): ONE LINE,
  `packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed, 0 unanswered`
  -- served is ready, cached a served pack that came from memory or the cache,
  unanswered anything not yet ready, declined or failed (missing, queued,
  downloading, verifying) -- and a JSON SNAPSHOT, `{"requested":N,"served":N,
  "cached":N,"declined":N,"failed":N,"unanswered":N,"packs":[{"pack":ID,
  "state":NAME,"source":S,"done":N,"total":N,"mirror":URL,"reason":TEXT}]}`,
  the packs in order of first sight. Go `Summary()` and `StatusJSON()`, Rust
  `summary()` and `status_json()`, Java `summary()` and `statusJson()`, C#
  `Summary()` and `StatusJson()`, JS `summary()` and `statusJson()` (empty
  before `config.packs(p)`), C `nome_config_pack_summary` and
  `nome_config_pack_status_json` (free with `nome_str_free`; empty with no
  Packs), C++ `pack_summary()` and `pack_status_json()`, the pod's
  `config-pack-status`. Neither drains: a pack counts by its latest status, so
  the table is as long as the packs a program has asked for, not the renders it
  has done; a new `Packs` starts a new count.
- **Status** (`PackStatus`): missing 0, queued 1, downloading 2, verifying 3,
  ready 4 (with `source` memory, cache, provided or download), failed 5,
  declined 6. **Events** (`PackEvent`, downloads): start 1, progress 2, done
  3, failed 4, cancelled 5; answering true cancels.
- **Fallback, unless required.** What is not obtained leaves a note --
  `pack-declined:hyph-utf8/cs; fallback: no hyphenation for cs: ...` (also
  `pack-deferred`, `pack-fetch-unavailable`, `pack-fetch-failed`,
  `pack-hash-mismatch`, `pack-provide-failed`, `pack-register-failed`,
  `pack-cancelled`) -- and the render prints what it printed before. What is
  obtained is registered on a copy of the config and the document rendered
  again; the embedder's config is unchanged.
- **Required (D1473).** `SetRequired(true)` (Go), `.required(true)` (Rust,
  Java, JS), `Required(true)` (C#), `mode | NOME_PACKS_REQUIRED` (C, C++),
  `config-packs`' seventh argument `true` (pod) or `--require-packs` (the
  `nome` command) makes a request that ends without its bytes FAIL the render
  instead: `pack-required: NOTE | NOTE`, each failed request's note (an
  error of kind `refused` -- Go's `*nome.Error`, Rust's `nome::Error`, a Java
  or C# `NomeException` -- a rejected promise, the C API's error; D1484). Off by default. In mode NEVER a
  required `Packs` asks nothing and fails any render that needs a pack -- a
  check that a document needs nothing beyond what is registered.
- **Which font pack.** A character no face drew asks for the pack the
  fallback would draw it in: Arabic, Hebrew, Devanagari, Bengali and Thai
  their own; kana cjk-jp, Hangul cjk-kr, Bopomofo cjk-tc; Han by its
  element's `lang` -- `ja` cjk-jp, `ko` cjk-kr, `zh-Hant`, `zh-TW`, `zh-HK`,
  `zh-MO` and `yue` cjk-tc, `zh`, `zh-Hans`, `zh-CN`, `zh-SG` cjk-sc -- and
  Han no `lang` places is drawn by whichever CJK pack the rest asks for, or
  cjk-sc when none (D1473).
- **Licences.** A `fetch-only` resource (`Redistributable` false: GPL, LGPL,
  CC BY-SA) is never shipped by nome; fetching it is the end user's choice,
  so a hook shows its licence and URL. The `nome` command fetches it only
  with `--accept-licences` or a yes at its terminal prompt, and a font pack
  only with `--fetch-fonts`.
