# D1168 evidence

The frozen baseline is D1167, commit `1711a672b9950a7a9b823d8b0bed0a3b161f1211`.
Native host sources have no changes. Runtime policy is kin and generated code.

- `before-engine.txt`: 28 feature assertions RED on the frozen library; three
  nonempty SVG controls pass. `svg-fixture-control.txt` retains the earlier
  vacuous SVG fixture failure, excluded from feature failure counts.
- `mutations.json`: three compiling assertion-RED mutants (paint admission,
  local-MINDE versus component clipping, straight alpha), finally-restored source
  bytes and SHA-256. Full unit and engine gates follow restoration and emission.
- `gates.json`: final sequential foreground checks, each capped at 900 seconds,
  exit zero and no FAIL, against the recorded kin/host fingerprint. Complete
  earlier failures and corrections remain in `gate-history.json`. The check
  harness's explicit module closure now includes gamut and paintcolor.
- `reference.json`: preservation of 50 earlier contracts and primary references,
  eight earlier manual references, and source hashes.
- `acceptance.json`: the final 51-document reference comparison.
- `acceptance-control.json`: frozen old driver failure under the final palette
  contract, without changing any earlier threshold.
- `acceptance-initial.json` and `acceptance-white-crop-control.json`: original
  white-region metric failures, retained with their explanations in the research
  note. The final text-free white/border sample uses the same limits.
- `gamut.json`: final independent 1807-color precision grid. The initial oracle
  round-trip error and its original 24 floating rows remain separately in
  `gamut-initial-measurement.json` and `spec-oracle-initial.json`.

`kin/scripts/moderncolor-reference --regenerate` uses the acceptance harness's
isolated Chrome156 print path, preserves all earlier reference records, and
records the original authored modern-color output. The independent sheet changes
only the SHA-pinned CSSWG sample oracle's calculated color declarations and its
font-relative path. The generator checks text and geometry equality. Original
browser-versus-spec scores remain in moderncolorinput/reference.json; the
published Color4 map is selected explicitly and no runtime code is imported by
the independent oracle. Same-space identity corrects the documented reference
round trip; all 24 original RGB byte oracles remain unchanged.

PDF identity reuses the preceding decision's source-checked four-host hash map
for 744 inputs, adds nine tracked HTML inputs frozen in all four baseline hosts (five D1166
mask fixtures absent from that inherited inventory and four D1167 variable
fixtures), and repeats a frozen Go baseline witness for every one of the 753
inputs. Each source SHA is checked again. Final PDF integer streams are hashed
without normalization, in all four hosts. Those streams encode PDF bytes
injectively. Intended changes are enumerated in the decision row; every
unaffected PDF must retain its earlier hash.

Performance builds native API harnesses outside timing, then compares 100
identical small documents with one warmup and eleven alternating before/after
rounds. CPU and wall samples, load, min/median and output counts are retained.
A median increase above 5% in either host requires a repeated paired control.
Both standard benchmark entrypoints also run. The 10 GiB disk floor is checked
throughout; owned temporary snapshots, PDFs, scripts and logs are removed after
push. Nome's bounded caches remain under their normal policy.

Captured text logs trim trailing whitespace only. Numerical measurement JSON
retains its raw samples. The CSSWG sample is preserved byte-for-byte, including
upstream whitespace, with the same narrow Git attribute used for other vendored
W3C references; its SHA remains checked by the reference generator.
