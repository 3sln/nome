# D1167 evidence

The frozen baseline is D1166, commit `755a8e0b7ed887e69a7c0f3071854701dd7c8f30`.
Native hosts have no changes. All runtime changes are kin and its generated code.

- `before-engine.txt`: fourteen original assertion failures in twenty rows.
- `boundary-before-engine.txt`: four further failures while inheritance and
  token joins were being completed.
- `token-before-engine.txt`: six failures in eight percent/function/comment and
  valid-empty assertions, confirmed independently by Chrome.
- `mutations.json`: three final compiling assertion-RED mutants, restored bytes
  and source SHA-256. Earlier iterations are retained separately. The broad
  branch-inversion crash is excluded from the count.
- `gates.json`: sequential, foreground checks, each capped at 900 seconds, with
  exit zero and no FAIL required. Final rows identify the exact kin/host source
  fingerprint. Earlier UTF-8 environment and harness-closure failures remain
  visible beside their corrections in `gate-history.json`.
- `reference.json`: preservation of all 49 earlier acceptance contracts and
  primary reference records, unchanged manual references, and fixture hashes.
- `acceptance.json`: the final 50-document reference comparison.
- `acceptance-control.json`: the frozen old driver fails the added document's
  raster and regional checks under the final bounds.

Chrome observations and references are generated explicitly with
`kin/scripts/variables-reference --regenerate`. They use the acceptance
harness's isolated browser and print media. Supplemental computed observations
come from the exact engine HTML inputs, including pseudos. The browser version
is recorded independently from the corpus's original Chrome155 pin. Earlier
records, contracts, exceptions and thresholds are never regenerated.

The PDF identity comparison uses every input in D1166's committed inventory:
437 tracked HTML documents, 200 generated smalldocs, 100 SVG invoice variants and
seven books of 3 through 192 chapters. Every source SHA is checked. A fresh
372-input before/after run in all four hosts confirmed the full earlier baseline
hash map on that cohort. Final comparisons reuse those checked four-host
baseline hashes and repeat the frozen Go witness on the remaining 372 inputs,
then render the exact final tree in all four hosts. Integer-stream hashes encode
all PDF bytes injectively; no PDF normalization or lossy comparison is used.
Intentional changes are listed in ROADMAP and explained by computed background
changes; every unaffected input must remain byte-identical.

Performance uses `bench/path10x/native.sh` to build before/after API harnesses
outside timing, then `bench/path10x/compare.py` with 100 identical small documents,
one warm-up and eleven alternating forward/reverse rounds. Complete samples,
min/median/ranges, page and byte counts are retained. A median increase above 5%
in either host requires a second paired control. Both `bb bench-doc 12 3` and
`bench/path10x/smalldocs.sh 100` are also measured. No speedup is inferred from a
single sample. The 10 GiB disk floor applies throughout. Owned temporary builds,
PDFs, sources and logs are removed after the second feature; nome's bounded
caches are left to their normal policy.
