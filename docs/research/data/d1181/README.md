# D1181 validation receipts

`validation.json` identifies the frozen D1180 commit and the four frozen/current
binaries. `driver-sources.json` checks every generated and host source against
the actual cached driver build before the PDF proof. `gates.json` binds the final
73 green command names to one SHA-256 over every Kin source. Its first
`overflow-proof` attempt lacks required command-line arguments; the corrected
invocation is green. All command logs are compressed alongside it.

`before-engine.txt.gz` is the initial 20-row witness (one pass, 19 assertion
failures). `frozen-engine-final.txt.gz` runs the final 39 new rows with frozen
D1180 libraries (six passes, 33 assertion failures). The current full engine is
2,818/2,818; unit is 1,326 laws in each of Go/Rust/C#. Expectations come from the
vendored CSS Masking/Shapes specifications and the arithmetic in
`test/acceptance/htmlclipinput/cases.json`.

`chrome.json` records 23 independent printed shape-bound probes, nested clip
pixels, native text, browser version, observer hashes and the new primary
reference. The observer uses the acceptance CDP harness. `acceptance.json` is
66/66 against the committed Chrome reference. `acceptance-preservation.json`
checks all 65 earlier manifest contracts and Chrome records and the complete
manual reference. The original misleading empty SVG fixture, its proof and the
corrected union's failing region score are retained explicitly as investigation
receipts, not final passing evidence.

`pdf-proof.json` records matching hashes for the four hosts, qpdf validation,
zero raster images in primary/supplementary clip PDFs, default and independent
288-dpi Chrome region comparisons, native opaque clip behavior, PDF/A-2b, and
PDF/A-2a plus PDF/UA native clipped text. The tagged control and clipped output
both retain two semantic MCIDs. PDF/A-1 rejects the new URL clip's transparency;
the native opaque control retains its existing CIDSet refusal in both arms.
`overflow-proof.json` and `transforms-proof.json` exercise interacting production
paths separately.

`mutations.json` lists six final-source mutants, each compiling to assertion
failures. Its source hashes must equal restored working files. The runner takes
`.mutation-lock`, restores in `finally`, removes the lock, and re-emits. Final
unit and engine receipts follow that restoration. Earlier partial gate runs and
four-mutant trials are prefixed `before-page-mask` and are historical evidence.

Reproduction, one foreground command at a time:

```sh
kin/scripts/cap 900 bb unit
kin/scripts/cap 900 bb engine
kin/scripts/cap 900 bb acceptance-check
kin/scripts/cap 900 bb acceptance --verify
kin/scripts/cap 900 python3 kin/scripts/htmlclips-mutations.py
kin/scripts/cap 900 kin/scripts/htmlclips-chrome --output chrome.json
kin/scripts/cap 900 kin/scripts/htmlclips-proof --drivers DRIVER --before FROZEN --output proof.json
```

Inventory receipts use `overflow-inventory` with frozen/current drivers, all
four cohorts and hash-validated reuse of D1180's after arm for the frozen arm.
Performance uses `overflow-performance --pairs 21` (alternating order, process
CPU time) plus the standard `bb bench-doc 6 3` and
`NOME_BENCH_BIN=DRIVER bench/path10x/smalldocs.sh 100` entrypoints. Measurements
and the complete prior-PDF change list are reported in `css-html-clips.md`.
