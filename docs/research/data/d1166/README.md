# D1166 evidence

The frozen baseline is `f27dba5a46eb92cd26d3664c5358b234f69e2ad0`.
`baseline.json` identifies both four-host builds, generated runtime source
trees, Java classes and toolchains. Native host sources have no changes.

- `before-engine.txt`: the final eighteen specification assertions against
  the pre-feature Go library; twelve assertion failures.
- `degenerate-before-engine.txt`: the additional zero-height geometry row
  before its SVG2 correction.
- `mutations.json`: four compiling assertion failures and restored source hashes.
- `gates.json`: final sequential precommit checks, each capped at 900 seconds.
- `reference.json`: source hashes and preservation of all prior contracts and
  reference records. Chrome references themselves live in `test/acceptance/`.
- `acceptance.json` and `acceptance-control.json`: final 49-document verification
  and the frozen pre-feature mask-document negative control.
- `svgmask.json`: four-host PDF hashes and all 68 region comparisons.
- `pdf-identity.json`: all 744 pre-existing inputs, source hashes and frozen/final
  hashes for Go, Rust, Java and C#. Integer render streams encode the complete
  PDF bytes without lossy normalization. Initial baseline renders used all four
  hosts; the final pass rechecked source hashes and the frozen Go witness before
  rendering the final four hosts. No PDF changed.
- `smalldocs*.json` and `smalldocs*.txt`: interleaved native 100-document CPU
  measurements; warm-up and eleven forward/reverse rounds, with raw samples.
- `bench-doc.txt` and `smalldocs-entrypoint.txt`: both standard benchmark entrypoints.
- `validation.json`: counts and provenance for the final evidence set.

Regenerate browser evidence explicitly with
`kin/scripts/svgmask-reference --regenerate`. Run production verification with
`kin/scripts/cap 900 bb svgmask` and
`kin/scripts/cap 900 bb acceptance --verify`. Browser evidence never imports
nome pixels. The published-spec invalid-reference and zero-geometry oracles
remain separate from the original Chrome records.

Performance uses `bench/path10x/native.sh` for frozen before/after source
snapshots, then `bench/path10x/compare.py` with the same 100 sources and resolver
root, eleven rounds and alternating before/after order. An after median above
105% of before in either host requires a second eleven-round control. Both
`bb bench-doc 48 3` and `bench/path10x/smalldocs.sh 100` also run. Builds are
outside timed samples. Full source/binary hashes, output sizes and loaded-machine
sample ranges are retained; no speedup is inferred from one sample.

Captured text logs trim trailing whitespace only. Measurement JSON retains raw
numeric samples without transformation.
