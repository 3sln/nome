# Prince compatibility: the mapping table (B26, D1417)

B26's first leaf: every name in Prince's published CSS surface, classified
against what nome has today. The machine-readable table is
[data/prince-compat.edn](data/prince-compat.edn), one record per name:
`:kind`, `:prince-name`, `:prince-grammar`, `:class`, `:nome-target`,
`:standard` (true when it is a standard name Prince also documents),
`:note`. Later B26 leaves (the `prince-compat` setting, diagnostics,
`nome migrate --from prince`) read this file; none of them exists yet.

## Method

Sources, all public Prince documentation, fetched 2026-12-01 (only page URLs
were requested; nothing about this project was sent):

- https://www.princexml.com/doc/css-props/ (the property reference; also
  served at `/doc/properties/`), read in full, three chunks.
- https://www.princexml.com/doc/css-at-rules/ and `/doc/at-rules/`
- https://www.princexml.com/doc/css-selectors/ and `/doc/selectors/`
- https://www.princexml.com/doc/css-functions/ (functional expressions)
- https://www.princexml.com/doc/css-length-units/
- https://www.princexml.com/doc/css-media-queries/
- https://www.princexml.com/doc/css-refs/ (supported specifications, and the
  list of Prince's own extensions)
- https://www.princexml.com/doc/prince-output/ (the `-prince-pdf-*` family)
- https://www.princexml.com/doc/footnotes/
- https://www.princexml.com/doc/13/css-props/ (Prince 13: its older
  spellings, notably `float: prince-column-footnote`; only the first 100,000
  characters were read)

Pages were read through a summarising fetcher, so grammars are paraphrased
and short. Only names, short value grammars and one-line paraphrases are
recorded; no prose is copied. Prince 17 spells most of its own extensions
twice, `-prince-X` and unprefixed `X` (asterisked in its property list); both
spellings are recorded where nome's answer is the same.

nome's side was read from `docs/css-support.md` (the generated property
catalog, 519 rows), SPEC 12 and 4, `docs/settings.md`, `kin/xntable.kin` (the
`@-nome-pdf` descriptor and keyword table) and grepped searches of `kin/*.kin`
for at-rules, selectors, functions and units. A standard name that is in the
catalog is `exact` on the NAME; the note carries its catalog status
(`recognized; rendering unverified` or `partial`), because a name mapping is
not a claim that the feature renders. For standard at-rules, selectors,
functions and units, "present" means a grep hit in kin, SPEC or docs, not a
test row; those notes say so and a few say "not individually checked".

Classes:

- `exact`: a lossless rewrite exists to a `-nome-` name or a standard name
  nome implements (keyword renames count, e.g. `-prince-pdf-page-mode:
  show-bookmarks` to `use-outlines`).
- `differs`: a target exists but behaviour or grammar differs (the note says
  how).
- `refused`: SPEC 12.3.
- `unsupported`: nothing in nome. The note says whether a standard exists.

## Summary

568 records.

| Class | All | Prince-specific names | Standard names Prince also documents |
| --- | ---: | ---: | ---: |
| exact | 382 | 28 | 354 |
| differs | 33 | 32 | 1 |
| refused | 4 | 4 | 0 |
| unsupported | 149 | 119 | 30 |

By kind: 389 properties, 50 descriptors, 32 functions, 23 at-rules, 23
margin boxes, 11 values, 11 units, 9 page selectors, 9 selectors, 6
pseudo-elements, 4 features, 1 media.

Of the 354 standard exact entries, 107 are `partial` and 158 `recognized;
rendering unverified` in the catalog (the rest are at-rules, selectors,
functions and descriptors). The 28 Prince-specific exact entries are the ones
the `prince-compat` setting can rewrite today:

| Prince | nome |
| --- | --- |
| `@prince-pdf`, `@-prince-pdf` | `@-nome-pdf` |
| `-prince-pdf-print-scaling` (descriptor) | `print-scaling` (`auto` to `app-default`) |
| `-prince-pdf-paper-tray` | `pick-tray-by-size` (`pick-tray-by-pdf-size` to `true`) |
| `-prince-pdf-duplex` | `duplex` (`duplex-flip-*-edge` to `flip-*-edge`) |
| `-prince-pdf-display-doc-title` | `display-doc-title` |
| `-prince-pdf-page-mode` | `page-mode` (`show-bookmarks` to `use-outlines`, `show-attachments` to `use-attachments`, `fullscreen` to `full-screen`) |
| `-prince-caption-page`, `caption-page` | `-nome-caption-page` |
| `-prince-margin-inside`, `margin-inside` | `-nome-inset-inside` |
| `-prince-margin-outside`, `margin-outside` | `-nome-inset-outside` |
| `float: prince-column-footnote` (Prince 13) | `float: -nome-column-footnote` |
| `-prince-bookmark-label/level/state`, and unprefixed | `bookmark-label/level/state` |
| `-prince-hyphenate-character`, `-limit-lines`, `-limit-last`, `-lines`, and unprefixed | `hyphenate-character`, `hyphenate-limit-lines`, `hyphenate-limit-last` |

## Notes that change B26's later leaves

1. **`inset-inside` and `inset-outside` are two different things.** In
   Prince they are offsets of positioned elements; the binding-edge
   MARGIN overrides are `margin-inside` and `margin-outside`. SPEC 12.2
   (and D1412) credit Prince's `inset-inside` for what nome built, and nome's
   `-nome-inset-inside` is a margin. The mapping is therefore from Prince's
   `margin-inside/outside`, and Prince's own `inset-inside/outside` are
   `unsupported`. A migration that rewrote Prince's `inset-inside` to
   `-nome-inset-inside` would silently change a positioned offset into a
   margin. SPEC 12.2's wording needs a correction (not done here; this leaf
   changes no spec).
2. **`-prince-pdf-role-map` is not an exact mapping.** Prince writes a PDF
   RoleMap, so a custom structure type survives into the file and
   `-prince-pdf-tag-type` names it. nome's `-nome-pdf-role` holds a standard
   type directly, refuses the types PDF/UA constrains, has no `none`, and
   writes no custom type. The root-level map can be expanded to per-element
   `-nome-pdf-role` declarations by selector, but the expansion needs the
   element names the map is keyed on to be selectors, and the output
   structure differs from Prince's. Both entries are `differs`, and the
   diagnostic leaf should say so for them. Leaf 2's description calls it "an
   expansion, not a rename"; that holds, but it is also lossy.
3. **Prince's `@prince-pdf` carries 18 descriptors; 5 map exactly.**
   Unmapped: `-prince-pdf-script` and `-prince-pdf-event-scripts` (refused);
   `-prince-pdf-open-action`, `-prince-pdf-xmp`, `-prince-pdf-color-options`,
   `-prince-fallback-cmyk-profile`, `-prince-filter-resolution` (unsupported);
   `-prince-pdf-page-layout` (differs: Prince has plain `two-page` and
   `two-column` and `auto`, nome only the `-left`/`-right` forms),
   `-prince-pdf-tagged`, `-prince-pdf-profile`, `-prince-pdf-output-intent`,
   `-prince-pdf-color-conversion` (differs: nome has these as job settings or
   embedder inputs, not CSS), `-prince-pdf-role-map` (differs). nome's
   `@-nome-pdf` also has descriptors Prince lacks (direction, num-copies,
   hide-toolbar, hide-menubar, hide-window-ui, fit-window, center-window,
   non-full-screen-page-mode), irrelevant to migration.
4. **Several `differs` are job settings.** `-prince-pdf-profile`,
   `-prince-pdf-tagged`, `-prince-pdf-output-intent`,
   `-prince-pdf-color-conversion` and `-prince-pdf-form` correspond to
   `conformance`/`pdf-x`/`pdf-ua`, `color-conversion`, `output-intent` and
   `forms`. A stylesheet-level migration cannot write a job setting; the
   migrate leaf should print the equivalent setting instead of rewriting CSS.
5. **Prince's `float` family is the largest `differs` cluster.**
   `float-reference`, `float-placement` and `float-defer-page/column` exist in
   css-page-floats-3 form but with different grammars; `float-modifier`,
   `float-policy`, `float-tail`, `clear: inside|outside|page|column|end` and
   the side-note regions (`@leftnote` and friends, `float-reference:
   sidenote`) have no nome form. The Prince 17 column footnote is the PAIR
   `float-reference: column` plus `float-placement: footnote`; the Prince 13
   keyword `prince-column-footnote` is the only single-declaration form. A
   rewriter needs both: the 13 keyword as a value rename, the 17 pair as a
   two-declaration pattern on one rule (not mechanical across the cascade).
   The roadmap's `float: prince-column-footnote` example is the Prince 13
   spelling.
6. **Spellings of since-standardised features** (exact): bookmarks,
   `hyphenate-*` (not `-before`/`-after`, which are `differs`: they are two
   components of `hyphenate-limit-chars`), `-prince-hyphenate-lines` (an older
   alias of `hyphenate-limit-lines`), legacy `column-break-before/after`
   (to `break-*: column`). `target-content()` looks like `target-text()` but
   the argument forms were not compared, so it is `differs`; `-prince-footnote-policy` has
   `keep-with-line/block` where css-gcpm-3 has `line/block`: `differs`. A
   conservative later leaf could promote either after a row confirms it.
7. **SPEC 12.1 promises page groups, and nome has none.** Prince's
   `page-group`, `:first-of-group` and `:nth-of-group()` are `unsupported`:
   the catalog has no `page-group` and no group selector. Either 12.1's row
   overstates the state or the feature is unlisted elsewhere; B26 should not
   count on it. *Resolved by D1421:* css-gcpm-3 §3 defines `:nth()` and the
   page groups it counts (an element with `page: <name>` and a forced
   break), and no `page-group` property; nome now implements both. Prince's
   three names stay `unsupported` -- a nameless Prince group has no standard
   form -- with notes pointing at `:nth(N of <name>)`.
8. **Refused.** Only four names: `-prince-pdf-script`,
   `-prince-pdf-event-scripts`, `prince-script()` and the whole of Prince's
   JavaScript support (input-document script, `Prince.*`). 12.3 names the
   first two; the third and fourth follow from 12.3's second paragraph and
   are recorded as refused on that reading.
9. **Not in 12.2's candidate list but worth a decision:** page labels
   (`-prince-pdf-page-label`, `-prince-pdf-page-numbering`) are a
   print-production feature nome does not write; annotations
   (`-prince-pdf-annotation-*`, 10 names) and named destinations
   (`-prince-pdf-destination`) likewise. All `unsupported`, none standard.
10. **Prince's own list of its non-standard spots** (css-refs page): `prince-opentype()` in
    `font-variant`, its footnote interface, page floats,
    `border-clip` and `image-resolution` syntax. Each is in the table.

## Caveats

- The summarising fetcher may have dropped a name from a page; the property
  page was read in three passes and cross-checked against the at-rule page's
  descriptor lists, but a missing name is possible. The table can be extended
  without changing its shape.
- Prince grammars are paraphrased for recording only; for a rewrite, read
  Prince's page.
- Standard-name rows are mostly mechanical; their class says only that the
  name is in nome's catalog. Rendering claims stay in `docs/css-support.md`.
- No fixture in this leaf runs Prince or nome; nothing here is a measurement.
