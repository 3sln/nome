# Feature reftests

Run `bb reftest`. Each manifest test links its reference with `rel=match`.
References are adjacent `*-ref.html` files; all HTML files must be accounted for.
Comparisons are exact except the documented gradient tolerance in `MANIFEST.edn`.
See [the runner contract and results](../../docs/conformance.md) for dependencies,
rasterizer pins, four-host identity, pixel budgets and mutation controls.
