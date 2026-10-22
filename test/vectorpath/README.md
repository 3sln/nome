# Native vector geometry reference

`bb vectorpath` uses stored independent Chrome observations; no browser is
needed. `bb vectorpath --regenerate` explicitly prints `geometry.html` with the
acceptance corpus's pinned Chrome version. `--output DIR` retains PDFs and
metrics; `--drivers DIR` reuses an explicitly chosen four-host driver build.
Requires the ordinary driver toolchains, Poppler and qpdf.

`geometry.path` is path data, not an SVG document. The test drivers' fixture-only
`--stage=vector` reads those bytes and calls kin `vectorref/vr-pdf`; native
hosts only perform I/O. The kin fixture chooses three paint/transform cases.
`geometry.html` is an independently authored SVG print oracle using the same
original authored path data and explicit SVG paint attributes. It exercises
smooth curves, quadratics, rotated/corrected arcs, evenodd holes, zero-length
round-capped segments, odd dash arrays, nonuniform strokes and curved clips.
These fixtures are original repository test data; no external test suite was
imported.

The gate requires identical native PDFs in Go/Rust/Java/C#, qpdf validity,
curve/stroke/clip/transform operators, no image XObject, whole-page grayscale
comparison and unaveraged 288-dpi RGB comparison. Input hashes, Chrome pin and
comparison settings must match the stored reference. No tolerances are derived
from nome output. See `docs/research/svg-mathml.md` for numerical bounds and
limitations. Passing this primitive fixture does not claim SVG document input;
the twelve production SVG/MathML acceptance documents remain failing.
