# Pinned resvg test-suite subset

Upstream: https://github.com/linebender/resvg, tag `v0.50.0`,
commit `5bdbae64eefadc4bf0caa56dcf91702037929086`, directory
`crates/resvg/tests/tests` (here `tests/`, same relative paths).

resvg and its tests are licensed `Apache-2.0 OR MIT`; this subset is taken
under the MIT licence, whose text is `LICENSE-MIT` (the repository root's,
unchanged). Each case is an upstream `.svg` and the `.png` resvg rendered for
it (300px wide, `crates/resvg/tests/README.md`), byte for byte. No upstream
font or resource file is vendored: the subset is self-contained SVG only, with
no `<text>`, no external `href` and no `@import`, which `bb resvg --lint`
checks.

`MANIFEST.edn` lists 67 cases with `:expect "pass"` or `:expect "fail"` and a
reason naming the ROADMAP batch that owns the difference, and pins every file
by SHA-256. One tolerance covers the whole suite: a pixel differs when an RGB
channel is more than 64 levels from the reference, and a case matches when at
most 400 of its 90,000 pixels differ. See `docs/conformance.md` for the
calibration and the per-area counts, and
`docs/research/conformance-findings-2026-11.md` for each expected failure.

To update: pick a reviewed upstream commit, copy each case's `.svg` and `.png`
from `raw.githubusercontent.com/linebender/resvg/COMMIT/crates/resvg/tests/tests/PATH`,
recompute the pins, and change an expectation only after looking at the
measured difference. The gate never rewrites the manifest.

Run `bb resvg` (four hosts, pinned Poppler), `bb resvg --lint`, or
`bb resvg --shard I/N --output PATH`.
