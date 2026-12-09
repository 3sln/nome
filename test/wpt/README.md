# Pinned static WPT subset

Upstream: https://github.com/web-platform-tests/wpt
Commit: `7a1a52c0470d69eb825d5f07808fc36118563a48`.

`MANIFEST.edn` selects 323 static match reftests (26 from D1205, 84 from B18,
33 css-overflow line-clamp cases from D1428, 16 from D1435, two from D1434,
61 css-contain and 38 css-will-change cases from D1436, 36 css-overflow
line-clamp cases from D1437, one css-tables case from D1438, two svg
foreignObject cases from D1461, three css-break flexbox cases from D1549,
four css-flexbox `order` and ten css-grid `order` cases from D1555, seven
css-flexbox absolutely positioned child cases from D1557): 321
executed, two
installed-font skips. It records all 20 requested suites (14 CSS suites, css-writing-modes,
mathml, css-overflow, css-contain, css-will-change and svg), the css-gcpm manual-only suite skip,
per-case expectations/reasons, and SHA-256 pins for every vendored file.
`LICENSE` is upstream `LICENSE.md` (BSD-3-Clause). Ahem is CC0/public domain;
its complete waiver and W3C README are under `fonts/`.

Sources and references retain upstream bytes and paths. No testharness.js,
scripts, reftest-wait or animation tests are included. To update, select a reviewed
upstream commit, copy each selected test and its complete static dependency
closure from raw.githubusercontent.com/web-platform-tests/wpt/COMMIT/PATH, retain
licenses, and recompute the file pins. Update expectations only after inspecting
the measured differences; never silently downgrade a passing row.

Run `bb wpt`, or sequential shards `bb wpt --shard I/N --output PATH`.
See [the runner contract and suite rates](../../docs/conformance.md). The gate is
offline, never updates expectations, fails pass→fail, and reports new passes.
