# Static form controls in print (D1187)

The CSS gap survey found CSS shells without input values, checked marks or
selected-option projection. The initial 35 production engine assertions passed
12 and failed 23. Inputs contributed no glyphs, selects exposed every option,
and progress/meter exposed fallback children. The baseline driver and commit
are recorded in `data/d1187/baseline.json`.

Sources are HTML's [form controls](https://html.spec.whatwg.org/multipage/forms.html),
[input states](https://html.spec.whatwg.org/multipage/input.html),
[select and textarea initial values](https://html.spec.whatwg.org/multipage/form-elements.html),
and [rendering sections 15.3.12 and 15.5](https://html.spec.whatwg.org/multipage/rendering.html).
Native appearance depends on the platform; geometry and state requirements
come from the HTML algorithms, with Chrome print supplying corroboration.

`formprint-chrome` uses the acceptance harness's isolated fixture server,
font loading, fixed en-US locale/UTC and CDP print path. It records the actual
source hashes, browser version, printed words and computed control rectangles.
Earlier acceptance references and global thresholds are preserved. An unused
font in the original progress fixture caused the harness's font readiness
check to fail; adding the ordinary printed sentinel `F` makes font admission
explicit. The initial failure and its captured error are recorded in the evidence notes.

## Kin ownership

`formvalue` projects decoded attributes into detached generated text nodes,
using the existing `pg-self` slot. Text inputs remove CR/LF; email trims its
outer ASCII whitespace. Number values must match the complete HTML number
grammar. Dates validate month lengths and Gregorian century/leap rules before
conversion to the fixed en-US order. Empty dates show the fixed mm/dd/yyyy pattern; missing submit/reset labels
use the fixed English defaults. Single-select projection picks the last
explicitly selected option, otherwise the first enabled option; optgroup order
and disabled groups are respected. Option `label` supplies display text;
submission `value` does not. Named radio groups retain only the last checked
control in source order, respecting ancestor or explicit form ownership and
keeping empty names independent. Option text collapses ASCII whitespace. Textarea
retains its parser-provided raw child text and ignores a `value` attribute.

Text input internals now participate in the ordinary box/text pipeline rather
than being pruned by the old replaced-element flag. Image inputs retain their
existing resource path. No host changes are needed.

`kin/data/form-controls.css` is an ordinary UA supplement, emitted as shared
Kin data by `formua.py`. It supplies static control shells and disabled text
colors, including the disabled-fieldset first-legend exception. Readonly
controls retain their normal printed appearance, as Chrome does. Author rules
override UA styling. Appearance and accent-color occupy two optional sparse
used-text fields; the dense 125-cell style table remains unchanged.

`formpaint` adds box-sorted kind-5 records to the existing optional paint tail.
Checkboxes, radio rings/dots and arrows are native polygon paths; they require
no symbol font, bitmap or host widget API. Progress/meter numeric attributes
use the existing bounded binary fixed-point parser; fractions clamp to their
range and round to layout units. Indeterminate progress has a stationary empty
track in a static document. The first numeric trial incorrectly requested a
decimal scale from the shared parser, which admits binary scales; the native
bar assertions caught the missing fills. The retained corrected implementation
uses Q10 attributes and Q16 fractions. Native decorations are emitted in the border phase before value text. Native
checkbox/radio/bar shells suppress ordinary CSS shell paint while retaining its
layout dimensions, as Chrome's theme does. Rounded tracks, check/radio marks,
select chevrons and the date calendar remain native paths. Fixed-height input,
select and button text is vertically centered; textarea retains top alignment.
Date slash segments receive Chrome's one-pixel side spacing without changing
the searchable value string.

`formlayout` places ordinary horizontal first-child legends before fieldset
padding, and uses intrinsic caption width when no width is authored. Native
background/border paths begin at the caption's midpoint and clip out its actual
box; a white painted patch would erase a nonwhite backdrop. The independent
fixed-size scene derives 220px width from 200 content + 16 padding + 4 border;
58px height is 20 legend + 8 padding + 20 body + 10 bottom edge. Chrome reports
those rectangles, with legend at (10,0) and body at (10,28). The background's
paint rectangle begins at y=9, half of (20px legend minus 2px top border); the fieldset's layout rectangle begins at y=0.
The unmodified Chrome diagnostic raster is retained as `data/d1187/chrome-fieldset.png`.
Advanced fieldset flex/grid interiors, relocated non-first legends and vertical
caption layout are not claimed by this basic print slice.

## Tagged static controls

The policy follows [ISO 32000-1 Table 348](https://opensource.adobe.com/dc-acrobat-sdk-docs/standards/pdfstandards/pdf/PDF32000_2008.pdf)
and the PDF Association's [Tagged PDF Best Practice Guide](https://pdfa.org/download-area/publications/Tagged-PDF-Best-Practice-Guide.pdf).
Semantic controls are `Form` elements with `/O /PrintField`, a `tv`, `cb`, `rb`
or `pb` role, the lowercase PDF 1.7 `checked` key, and a `Desc` string. Explicit
ARIA alternatives take precedence; enclosing or `for` labels supply missing
descriptions. Value text stays native, selectable content of the control.
Controls explicitly marked decorative paint as artifacts. The ordinary tagged
PDF graph/profile checker and qpdf validate the supplemented proof.

There is no `/AcroForm`, widget annotation, JavaScript, focus, caret or form
submission behavior. **Fillable PDF forms are parked**, requiring a separate
field/widget object model, field flags/values, annotation geometry, appearances,
accessibility ownership and four-host identity work.

## Evidence and bounds

`data/d1187` retains initial failures, Chrome observations, gate logs, mutation
receipts, four-host PDF hashes, prior-input inventory and measured performance.
The invoice acceptance document exercises native value text, disabled/readonly
states, selected labels, multiline textarea text, checked marks and basic bars.
Supplemental fixtures cover HTML value and selectedness rules and caption
geometry. No earlier acceptance allowance or reference is relaxed.

The default sheet provides deterministic print-oriented UA dimensions and
colors, not a platform theme API. Calendar/spinner interaction, listbox UI,
textarea resizing and live form state are outside this static attribute-based
slice. (A static `placeholder` is printed since D1452, in a `::placeholder` box
the form sheet colours #757575, Chrome's.) Documents should supply their desired font
and authored dimensions as they do for other native text. Existing engine
font/resource and coordinate bounds continue to apply.

The first 16px-font invoice had exact extracted text but failed the existing
raster limits (global ink difference 0.218, permitted 0.15). Its source, both
PDFs and original comparison are retained in `data/d1187/initial-appearance`.
It revealed missing native details and a roughly half-pixel text metric phase
difference. The final invoice uses authored 20px text and 32px control heights;
16px supplementary fixtures still pin values, state and geometry. No raster
thresholds were increased. This is evidence of the tested appearance bounds,
not a claim of pixel identity for every platform-native font size.

The UA corpus previously expected initial `inline` display for textarea,
select, meter and progress because native-widget rendering was absent. The
D1187 UA supplement explicitly makes these atomic inline blocks (HTML 15.5),
so those two rows now expect `inline-block`. The pre-update 23/25 result and
complete wanted/observed strings are retained. The harness dependency audit
also identified eight selective module lists needing the new transitive
control-state dependencies; those lists were extended without host changes.

An identity trial inherited `LC_ALL=C.UTF-8`, which this macOS installation
does not provide. Java's diagnostic stdout replaced Unicode with `?`, while
Go's retained UTF-8. The original failure is kept as
`data/d1187/identity-locale-trial.txt.gz`. Rerunning with installed
`LC_ALL=LC_CTYPE=LANG=en_US.UTF-8` passes; the remaining sweep uses that locale.
No host encoding code was changed.

The box-tree corpus previously expected an inline select to split around
block options. The explicit UA inline-block is an atomic flow root (CSS
Display 3), and production now projects its selected label. Progress likewise
suppresses fallback content. These two rows use the corpus's existing resolved
`content` fields (`select: "a"`, `progress: "none"`) so the low-level harness
and production driver ask the same question. Both expect the projected trees;
no harness exception or alternate expectation is needed. The original 133/134
low-level and 111/113 production failures remain in the evidence.

## Review boundary corrections

The initial positive sweep is preserved under `data/d1187/pre-count-review`.
Review added nine independent public display-list count invariants. Native
marks had been emitted but excluded from legacy helper counts, and native
control overflow introduced additional clips; the public count now walks the
published tape with `dl-next`. A compositional unit law pins prefix/suffix and
empty counts. This changes the diagnostic count, without changing PDF paint.

A default-width legend then exposed an empty output arena: `bl-content-inline`
requires caller-sized storage, while the original fixed-width fixture never
read that storage. `formlayout` now sizes it before the walk. A separate Chrome
scene pins automatic caption width: two X glyphs at 16px have width
`2 * 16 * 1366 / 2048 = 21.34375px`; adding 4px padding yields 25.34375px.
The font hash and raw hmtx/head arithmetic are retained independently.

The tagged proof now includes decorative progress and meter controls, in
addition to its decorative checkbox. All become artifacts; the four semantic
controls retain Form/PrintField attributes. Targeted mutants restore the old
command count and omit decorative-bar recognition. The first review negative
run is explicitly an assertion failure followed by the automatic-width
legend panic, not a compiling assertion-RED mutation receipt.

The partial inventory was interrupted deliberately for these corrections;
its completed cohorts and partial receipt are historical. Final inventories,
mutations, native proof, gates and performance are rerun on the corrected tree.

## Final verification

The corrected source passes all 73 new assertions and 3,347 full engine
assertions, with 1,399 laws per Go/Rust/C#. The frozen D1186 runtime passes
28 and fails 45 of the same 73 assertions, and fails the new invoice acceptance
check. Nine compiling assertion-RED mutants restore byte-exact sources before
emission and the complete positive unit/engine checks. All 56 required/affected
gates before post-commit drift pass, including the selective harness closure.

Both acceptance entrypoints pass 72/72. All 71 prior document contracts,
Chrome entries, 100 prior fingerprints, global limits and manual reference
remain exact. The invoice has exact text, MAE 0.004884979 and ink difference
0.083999133; all three 288-dpi regions pass without an exception. The invoice
and 43 supplementary scenes agree byte-for-byte in four hosts and pass qpdf;
the tagged proof checks four semantic Form elements and three decorative
control artifacts under the existing PDF/A-2a plus PDF/UA checker.

All 1,044 prior inputs are byte-identical in Go/Rust/Java/C#: 4,176 unchanged
comparisons, with no observed prior PDF changes. The nine predeclared
control-containing candidates also remain unchanged. New control fixtures
and the new invoice intentionally exercise the added appearances. The inventory
includes every prior HTML input, 200 small documents, seven book sizes through
192 chapters and 100 SVG variations; its baseline reuse verifies source,
resolver-root, runtime and four-host provenance.

Twenty-one interleaved 100-document CPU pairs retain 107 pages and 2,210,652
PDF bytes per batch. They show a measurable regression: Go median
1.224989→1.273660s (+3.97%), Rust 0.621009→0.672283s (+8.26%). Go minimum
1.199670→1.228608s, Rust 0.605243→0.643036s. Paired median differences have
95% bootstrap intervals [0.035015, 0.061432]s (Go) and
[0.035387, 0.048538]s (Rust), both above zero. These costs are recorded without
a performance allowance. Standard book3×3 and smalldocs20 entrypoints are
retained alongside the paired samples.
