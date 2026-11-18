# Fillable PDF forms (D1294)

D1187 printed HTML controls as static marks and parked fillable forms. This
slice makes them interactive AcroForm fields behind a job setting,
`forms: static | interactive`, default `static`. Sources: ISO 32000-1 §12.5.6.19
(widget annotations), §12.7 (interactive forms: Tables 218, 220-232),
§12.7.3.2 (field names), HTML 4.10 (controls, values, radio groups,
`maxlength`, `required`, `readonly`, `disabled`) and ISO 19005-2 6.3.3 /
6.4.1 (PDF/A annotations and forms).

## Where it lives

All logic is kin; hosts only map the spelling `forms` to `nome.acroform`'s
two constants (Go/Rust/Java/C# `settingNamed` plus the port's `FORMS` name).

- `nome.formfield` builds one table before any page is emitted: which
  controls are fields (first placement's border box), their kind, `/Ff`,
  values, options, tooltip and the §12.7.3.2 name tree. `fd-members` marks
  every box inside a control.
- `nome.formpaint` stores that membership as kind-9 records in the existing
  optional paint tail (only in interactive mode), and paints a button's other
  state (`fp-alternate`: the native record with checkedness flipped).
- `nome.dlbuild` writes box owners when the tail has kind-9 records, as it does
  for tagged output; untagged `pd-ops` ignores owners.
- `nome.emitloop` (`ep-form-split`, `ep-form-aps`) moves each widget's
  commands off its page's tape: value glyphs for text/choice/push buttons,
  everything for checkbox/radio. Clips and transforms stay on the page and are
  replayed around the moved commands, so a select's clipped label stays
  clipped. Each widget's tape becomes Form XObject bytes with `pd-tagged-ops`,
  translated so the widget's corner is the origin and given the page's own
  `left` so `pd-text` encodes each glyph exactly as on the page.
- `nome.acroform` writes the objects; `nome.pdfdl` places them before the
  content streams (Helv font, appearances, parent nodes, `/AcroForm`), so every
  number is arithmetic and nothing after them moves; widgets are annotation
  rows (`lk-widget`) in the existing `/Annots` machinery.

## Decisions

- **The appearance is the static paint, moved.** Redrawing value text from
  `/DA` would only approximate nome's shaping, and leaving the static value on
  the page would put a stale value under an edited field. The shell stays on
  the page so a viewer that regenerates an edited text field keeps the CSS
  border.
- **One pixel round the widget.** A reader clips an appearance to its `/BBox`.
  With the box exactly the border box, Poppler's Splash backend changed the
  anti-aliased coverage of a checkbox mark's edge (up to 27/255 on five
  pixels). `/Rect` and `/BBox` reach one CSS pixel past the border box; with
  that, Poppler's Cairo backend renders static and interactive output
  pixel-identically (form fixture, two-page fixture), which `bb engine` checks.
  Splash still differs by at most 2/255 on one pixel of the form fixture.
- **Names.** Dots are hierarchy; coinciding full names split one level down as
  indices (skipping an authored child of the same name), because one PDF field
  has one value and two HTML controls have two.
- **Fonts.** `/DA` takes the value glyphs' size and colour. Its font is the
  standard `/Helv` in `/DR`, so an edited field can be regenerated for any
  WinAnsi text; under a PDF/A claim `/DR` lists the embedded faces and `/DA`
  names the one the value used (else the first), and the Helvetica slot is an
  empty dictionary. Push buttons under PDF/A write `/N << /Off … >> /AS /Off`
  (6.3.3: a Btn widget's `/N` is a subdictionary).
- **Refusals.** Tagged output with a control refuses `forms-tagged-pdf`:
  PDF/UA 7.18.4 needs widgets nested in `Form` structure elements with
  `/OBJR`, and the moved glyphs would leave the D1187 `Form` element's marked
  content. N-up refuses `forms-imposition`. A document without controls is
  byte-identical in both modes (engine check).

## Evidence

`data/d1294`: engine (35 new rows; 28 RED against HEAD's static output, the
other 7 are the static/no-control/qpdf/raster controls), unit laws, settings
(nine settings in four hosts; seven binding arms move bytes for `forms`),
mutations, gate logs, inventory and performance. External checks: qpdf
`--check` on every interactive fixture; pypdf 7.1.0 reads back every field name,
type, value, flag and state; Poppler (pdftocairo) renders identical pixels.
veraPDF could not be installed in this session, so PDF/A-2b output was checked
against the rules above by inspection and engine rows, not by veraPDF.
