# Locale-independent boundaries (D1189)

The initial `bb identity` reproduced D1188: Java replaced non-ASCII tree text
with `?` under the inherited non-UTF-8 locale. The document parser's decoding
was already explicit UTF-8; the lost bytes were diagnostic stdout.

Audit: all four host trees and `kin/scripts`, including shell-embedded mains.

| Boundary | Finding and explicit contract |
|---|---|
| Java text, files, stdin | All host `new String`/`getBytes` already specify UTF-8. Harness resource literals, source compilation, file reads and diagnostic stdout/stderr now specify it too. `Files.readString` was already UTF-8 by API contract. Native Unicode filename arguments are exercised under each locale. |
| Java case/numbers/order | Diagnostic enum names now fold with `Locale.ROOT`. Existing pseudo names already did. Integer parsing/`Integer.toString`/`StringBuilder.append(int)` are locale independent. Harness `printf` uses explicit root locale setup; repeat's string order compares unsigned UTF-8 bytes. Host arena keys sort numerically. |
| C# text, files, stdin | Host strings use `Encoding.UTF8`; harness file/stdin/stdout boundaries select UTF-8 without BOM. No `Encoding.Default`. |
| C# numbers/culture/order | Host integer parse, sink serialization, face metadata and composite image keys use invariant culture; diagnostics use invariant case/decimal formatting. Prefix tests use ordinal comparison; arena keys sort numerically. Repeat's string order compares UTF-8 bytes. Libraries preserve caller culture. Harnesses own invariant formatting of their diagnostic records. |
| Go | Strings/`[]byte` are byte conversions, UTF-8 rune decoding is independent of locale; `strconv`/`fmt` decimal operations and numeric/byte sorting do not consult locale. Unicode case tables are fixed runtime tables, never process locale. No conversion change needed. |
| Rust | `from_utf8`/`from_utf8_lossy`/`read_to_string` name UTF-8, `as_bytes` exposes it; integer parsing/formatting and byte/numeric ordering never consult locale. No conversion change needed. |
| Gates | Shell sort selects `LC_ALL=C` for byte order. Babashka sorts by Java natural order (not a collator), with ASCII module/host/task names. Gate Python channels and default file encoding explicitly select UTF-8 in `bb.edn`; Python string/bytes sorting and case operations are locale independent. No gate uses `locale.strcoll`, locale number formatting, or a locale collator. |

`locale-bytes` executes the same compiled commands under `en_US.UTF-8`, `C`,
and installed `tr_TR.ISO8859-9` (with named legacy fallbacks; absence fails).
Identity checks each host's Unicode diagnostic tree, resolved bundle and
projection tape. Driver checks actual native PDF integer bytes in every host.
The helper compares bytes, never decoded text or digests. The identity filename
contains `é`; its fixture also contains non-ASCII attributes and CSS.

Identity also temporarily installs a Turkish Java default culture and a C#
culture with `~` as its negative sign. It checks root case mapping and invariant
negative decimal input/output, then restores the harness culture. C# identity
now uses normal globalization so these checks cannot be masked by its previous
`InvariantGlobalization=true` build flag.

All three final mutants exit 1 by assertion, with neither an unhandled exception
nor a signal: Java default stdout, C# default negative-decimal output, and C#
default negative-decimal input. The first input probe indexed an empty arena;
its failed trial is retained separately. The final probe checks length before
indexing, reports the invariant failure, restores culture, and returns 1.

After exact restoration and emission, unit is 1404 laws per Go/Rust/C# and
engine is 3347/3347. Limits, identity (parent `LC_ALL=C` plus the three-locale
byte matrix), driver, check, harnesses, embedders, settings, Task, repeat and
fuzz pass. Acceptance self-check and stored verification both pass 72/72.
Receipts: [data/d1189](data/d1189/). Postcommit drift precedes push.
