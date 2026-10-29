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
