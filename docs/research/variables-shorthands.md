# Variables in shorthands (D1167)

The contract is [CSS Variables 1, sections 3.1 and 3.2](https://www.w3.org/TR/css-variables-1/#variables-in-shorthands).
A shorthand containing `var()` gives every leaf longhand a pending-substitution
value. Cascade selection still happens before substitution: a later or important
longhand can win independently, but an invalid winning shorthand never exposes
an earlier declaration. Its longhands become unset.

`shorthand.kin` now distributes the complete token range through the longhand
graph, preserving the original name token and declaration rank. The existing
six-cell declaration fact record keeps its size: its former boolean var cell is
zero for absent, one for ordinary variable text, and original shorthand row plus
two for a pending value. `substitute.kin` resolves custom properties on the
winning element or pseudo, then `pending.kin` validates the entire substituted
value against the original shorthand grammar and uses the existing expander to
extract the requested leaf. Omitted components reset to their initial values.
The five reset-only border-image properties participate, including substituted
inheritance. No host gains parsing, cascade, layout or color policy.

Substitution preserves token boundaries. `--n:12; margin:var(--n)px` is a number
followed by an identifier, not the new dimension `12px`; it is invalid. Adjacent
`var(--a)var(--b)` containing `1px` and `2px` remains two dimensions. Boundary
separators are inserted only when retokenizing a candidate splice changes the token-kind sequence
from its separately tokenized parts (whitespace alone is exempt). This also prevents a number and
percent delimiter, an identifier and opening parenthesis, or slash and star from
creating a percentage, function or comment.
A whole substituted value is validated before the private one-declaration sheet
is built, so a semicolon cannot turn one value into extra declarations.

## Independent observations and laws

The original 20 production assertions produced 14 failures on the frozen D1166
engine. Nine additional inheritance, ordering and boundary assertions exposed
four further failures while the implementation was in progress. Expected box
values follow the CSS one-to-four distribution: `1px 2px` plus `3px 4px` gives
physical top/right/bottom/left 1/2/3/4px; nested fallback `5px 6px` gives
vertical 5px and horizontal 6px. `1px solid teal` assigns width/style/color
independently. A `12px` color invalidates the entire border, including its valid
width. Missing margin substitutions become zero rather than an earlier 9px.
An important pending margin overrides a later ordinary longhand.

`variables-reference --regenerate` uses the acceptance harness's isolated Chrome
and print media to record computed styles from the exact engine inputs under
`variablesinput/`. Color spelling is normalized by the browser: teal is
`rgb(0, 128, 128)` and #336699 is `rgb(51, 102, 153)`. The supplementary JSON
retains every observed property and pseudo value. The acceptance dispatch sheet
uses nested variable borders, a variable background with gradient/position/size,
multi-value padding and a missing-variable border. Four high-resolution RGB
regions accompany the normal whole-page, text and page-count comparisons.
References are additive; earlier records and thresholds are preserved.

Four pending-value laws cover leaf distribution, recursive border classification,
whole-value refusal (including declaration injection), and omitted-image reset.

Three compiling mutants independently remove pending distribution, corrupt the
original shorthand identity, and select a shorthand record instead of its leaf.
Each produces engine assertion failures. An earlier overly broad branch-inversion
trial also disrupted ordinary non-variable expansion and crashed in unrelated
fixture setup; it is excluded from the three counted mutants. Source files are
restored in `finally` under `.mutation-lock`, followed by full emission and
exact-tree unit/engine runs.

The gate sweep exposed two test-environment issues. Java console output under
an inherited non-UTF-8 locale replaced bullet and supplementary characters with
question marks; `en_US.UTF-8`, installed on this machine, restores the existing
Go/Java corpus identity. The counters harness's explicit module closure needed
`custom` after shorthand gained that dependency. Its gate and the full harness
closure check pass with that test-wiring correction.

Eight final token/empty assertions first produced six failures. The tokenizer
now checks joins rather than guessing character classes. Valid empty custom
properties remain distinct from the guaranteed-invalid initial value. Empty
replacement followed by `4px` therefore yields `4px`, without using an `8px`
fallback; an entirely empty real-property value is invalid and becomes unset.
The historical unit expectation of `olive` for `--e:var(--missing,); border-top-color:var(--e,olive)`
was wrong: Variables 1 permits a valid empty value. Its fallback is unused, so
the border color is unset (`currentcolor` in nome's text API). This expectation
is corrected for that specification reason; independent Chrome token/empty
observations accompany the new engine rows.

The final tree also has a token-join law. Three final compiling assertion-RED
mutants cover removal of pending distribution, removal of join separators, and
incorrect fallback from a valid empty custom property. The earlier three
identity/leaf trials remain separately recorded in `initial-mutations.json`.
Final source hashes, emission, unit and engine verification follow restoration.

## Final verification

The exact restored tree passes **1918/1918 engine** assertions and **1170 laws**
in each of Go, Rust and C#. Fifty-four required/affected precommit gates are
green sequentially, including acceptance-check and reference verification at
**50/50**. All 49 prior contracts/references and every manual reference are
unchanged. The new sheet has exact words/pages, whole-page MAE 0.00247 and all
four RGB regions passing; the frozen old driver fails raster and regions.

All 744 earlier inputs agree across four hosts: **722 unaffected inputs are
byte-identical**, while the 22 intended changed PDFs gain computed variable
shorthand properties. The complete path list is in ROADMAP and
`data/d1167/pdf-identity.json`; `intended-changes.json` records each source's
variable declarations and before/after computed background, border and box
properties. There are 2976 final host comparisons and zero host differences.
A fresh 372-input four-host baseline matches D1166's committed map exactly;
remaining baseline Go witnesses also match before every final four-host render.

Eleven alternating 100-document CPU pairs, with warm-up excluded, measure:

| Host | Build | CPU min (s) | CPU median (s) | CPU max (s) |
|---|---|---:|---:|---:|
| go | before | 1.363767 | 1.642538 | 1.892038 |
| go | after | 1.331806 | 1.605345 | 1.804927 |
| rust | before | 0.621145 | 0.658781 | 0.692221 |
| rust | after | 0.641721 | 0.659501 | 0.691552 |

Ranges overlap. Go median is 2.26% lower and Rust median 0.11% higher on this
loaded machine; no regression is detected and no speedup is claimed. Output
page/byte counts remain stable. Both standard benchmark entrypoints are also
recorded in `data/d1167/`. Post-commit drift precedes the push.
