# Research notes

Durable write-ups of spikes, implementation evidence and the reasoning behind
decisions. [ROADMAP](../../ROADMAP.md) holds the live tracker and D-rows;
scoped “Superseded by” banners identify conclusions that later decisions changed.
Historical measurements remain evidence for the named revision and workload.

Every Markdown note below has a one-line description. `bb research-index`
checks the index recursively, including the evidence notes under `data/`;
`bb gates` includes that check. Raw non-Markdown receipts are linked from their
notes and evidence directories.

## Notes

- [acceptance.md](acceptance.md) — Real-document Chrome comparisons, independent allowances and the growing acceptance corpus.
- [arena-lifetime.md](arena-lifetime.md) — Four-host 50,000-page arena lifetime, allocation counts and peak RSS (D1201).
- [book-architecture.md](book-architecture.md) — Book-architecture spike: round census and dirty sets, word-cache hit rates, quadratic page references and footnotes, Go gap and ranked slices BA1–BA13 (D1337).
- [border-images.md](border-images.md) — Nine-slice native border images, repeat geometry and browser validation (D1163).
- [break-in-layout.md](break-in-layout.md) — Breaking text inside layout (BA10, P6c step 2): the design (D1395).
- [chrome-baseline.md](chrome-baseline.md) — Chrome throughput baselines, measurement corrections and later same-sitting CPU comparisons.
- [chromediff.md](chromediff.md) — Report-only Chrome differential on 73 realistic documents: triaged nome bugs CD1–CD23 with repros, and keep-nome cases.
- [cjk-ruby-emphasis.md](cjk-ruby-emphasis.md) — Ruby and emphasis marks: what parses today and the plan for B14's next slice (D1367).
- [cmyk-pdfx.md](cmyk-pdfx.md) — device-cmyk() as a display-list space, an integer ICC CMM against Little CMS, PDF/X-1a/3/4 rules and their checklist, no shipped press profile (B13).
- [color-profile.md](color-profile.md) — `@color-profile` and `color(--name …)`: the five-layer design (D1397) and as built (D1405).
- [conformance-findings-2026-11.md](conformance-findings-2026-11.md) — B18: every expected failure of the grown WPT, resvg, fragment-assertion and veraPDF suites, with its likely cause and owning batch.
- [css-aspect-ratio.md](css-aspect-ratio.md) — Preferred ratios, replaced sizing and flex automatic minimums (D1177).
- [css-blending.md](css-blending.md) — Native PDF blend modes, isolation and backdrop ownership (D1183).
- [css-counter-rules.md](css-counter-rules.md) — Named counter-style registries, inheritance, scopes and cycle handling (D1180).
- [css-filters.md](css-filters.md) — Native PDF color filters, drop shadows, bounded sampling and explicit refusals (D1186).
- [css-font-controls.md](css-font-controls.md) — Production font variants, feature settings and four-host proofs (D1171).
- [css-gradients.md](css-gradients.md) — Production CSS gradient images, native shadings and independent Chrome regions (D1160).
- [css-html-clips.md](css-html-clips.md) — HTML clip-path geometry, reference boxes and native PDF clipping (D1181).
- [css-html-masks.md](css-html-masks.md) — HTML mask images, composition, resource admission and PDF effects (D1182).
- [css-image-rendering.md](css-image-rendering.md) — Inherited image sampling hints and per-occurrence PDF interpolation metadata (D1184).
- [css-layout-math.md](css-layout-math.md) — Percentage layout bases, cyclic gaps and closed branching length programs (D1179).
- [css-outlines.md](css-outlines.md) — Native HTML outline phase, snapping, shorthand and browser policies (D1176).
- [css-overflow.md](css-overflow.md) — Overflow clips, containing-block exemptions and single-line ellipsis (D1172).
- [css-shadows.md](css-shadows.md) — Outer/inset box shadows, native paths and bounded Gaussian masks (D1174).
- [css-sticky-print.md](css-sticky-print.md) — Unscrolled print sticky constraints, scrollports and remaining pagination limits (D1185).
- [css-text-alignment.md](css-text-alignment.md) — Last-line alignment, justification and independent word-position observations (D1178).
- [css-text-controls.md](css-text-controls.md) — Whitespace, wrapping and production CSS Text controls (D1170).
- [css-text-shadows.md](css-text-shadows.md) — Native glyph shadows, shared blur and Chrome text/ink observations (D1175).
- [css-transforms.md](css-transforms.md) — HTML affine transforms, containing blocks and native tagged-PDF proofs (D1173).
- [dom-input.md](dom-input.md) — The built DOM as the document input: what existed, the design (D1466), the owner's reframing and what D1467/D1468 built (compilers, TreeBuilder per SDK, XML/HTML bit).
- [eager-windows-plan-2026-12.md](eager-windows-plan-2026-12.md) — BG2b-4b's plan for eager documents a page window at a time (D1866): the eager peak by phase and arena on the 2,000-page ledger (991.1 MiB, prelude) and book96 (240.6, rounds), what state crosses a window and what D1818 already carries, the whole-box passes with file:line, the window-document design over a resident DOM, slices EW1-EW10 with sizes, gates and projected peaks, risks, the EW1 census, owner decisions; §11 EW2 as landed (D1876, D1877): the byte route, the `eager-window-pages` threshold, the count pass in place of held pages, and the ledger measured at 1,977 and 10,724 pages (Rust 992 -> 132 and 4,481 -> 175 MiB, 2.06-2.34x CPU). §12 EW3's census and first part (D1882, D1883): every per-node cascade arena a function of the style class; three freed after their phase, Rust's clones lent, the style index by element range; the whole path's ledger peak 991.1 -> 855.5 MiB (Rust), 1,246.8 -> 1,092.3 (Go), bytes identical. §14 EW4 (D1890, D1891): the window document builder (`nome.ewslice`: owners, groups, kept nodes renumbered, the style rows by class, `pgen`, counters) and its oracle (`bb eagerwin --slice`, Go and Rust): one window = `Render`'s PDF and every window's per-node rows and tree the resident ones on 793 tracked inputs, 100 small, 4 ledgers, 9 books; a window document's own heap 9.62 MiB a ledger window (284 B a kept node) against 690.6 resident; `pgen` dense, 43% of a window. §22 (D1916, D1917): the two flows agree beside a float (rule 3 before the pin on the frame path too, css-break-3 4.4), `bb eagerwin --flows` (every input against a declared-page copy: `np-resolve` walking ranks fixed, a border-box table cell open), and the two window faults that keep the books out.
- [fixpoint.md](fixpoint.md) — Projection cycles, propagated breaks, monotone band unions and incremental replay design.
- [footnotes.md](footnotes.md) — Production footnote integration, policies, area layout and subsequent implementation receipts.
- [fuzzing.md](fuzzing.md) — Native Go fuzzing of nome's parsers, codecs and render; crashers, fixes and four-host replay (D1202–D1204).
- [gate-health-2026-12.md](gate-health-2026-12.md) — Whole-registry gate sweep on 1e684055: every gate's result and time, the three red ones fixed, and which gates cover which areas (D1423); second sweep on 587fd9cc, 188 of 188 green (D1448).
- [host-to-kin.md](host-to-kin.md) — Host-policy migration, arena enablers and the progress behind track HK.
- [inventory-cpu.md](inventory-cpu.md) — The inventory's slowest inputs profiled: inline rectangles, sparse-row scans and SVG rebinding made linear; top ten per host (D1228).
- [inline-boxes.md](inline-boxes.md) — Ordinary inline decoration, fragment geometry and independent printed measurements (D1169).
- [leaders.md](leaders.md) — Multiple generated leaders, float bands and native line filling (D1165).
- [locale-determinism.md](locale-determinism.md) — UTF-8 boundaries, invariant culture and the cross-host locale matrix (D1189).
- [modern-colors.md](modern-colors.md) — Fixed-point sRGB paint conversion, local-MINDE gamut mapping and numeric references (D1168).
- [page-index-spike-2026-12.md](page-index-spike-2026-12.md) — Random-access display lists, resource sharing, measured storage and page replay costs, and the B36b host plan (D1820).
- [png-replay-2026-12.md](png-replay-2026-12.md) — PNG page profiles, outline reuse, exact coverage and filtering optimizations, RGB8 sampling and work bounds for repeated text and coverage bands (D1821–22, D1825–26).
- [paged-viewport.md](paged-viewport.md) — Viewport units resolve against the first page's page area, and media queries against the default page; Chrome print evidence (D1225, D1227).
- [parallel-pages.md](parallel-pages.md) — Per-page and per-unit parallelism: phase profile, Amdahl, the host executor seam, Wasm threads, hazards and slices PP0–PP6 (D1465).
- [path-to-10x.md](path-to-10x.md) — Workload positioning, codegen experiments and the staged throughput plan (D1088 onward).
- [pdf-output-b4.md](pdf-output-b4.md) — Attachments, Factur-X, AES-256 encryption as a pass, object streams and PDF/A-1 CIDSet in kin, with their oracles (D1300).
- [perf-checkpoint-2026-11.md](perf-checkpoint-2026-11.md) — Same-sitting nome vs Chrome 157 on small documents, chromediff and books; bisected D1195/D1169/D1171 regressions and recovery slices R1–R6 (D1285).
- [perf-checkpoint-2026-11b.md](perf-checkpoint-2026-11b.md) — Checkpoint 5 (B21): D1348–D1387 against D1347, the D1371 per-paragraph presence walk bisected and fixed, per-face pending fills, and the plan for the rest of B21.
- [perf-checkpoint-2026-12.md](perf-checkpoint-2026-12.md) — Checkpoint 6 (B21): D1402–D1425 against D1403, small-document growth spread across commits, D1414's column book (+50%) traced to its extra settling rounds, and the unbounded per-page column item layout measured (D1427), then bounded at the room (D1429, §7); the grid-wrapped book's per-page re-walk of every item bounded, its measures capped (D1431, §8); the column book's two measures a page capped (D1433, §9).
- [feature-backlog.md](feature-backlog.md) — Ranked feature and correctness backlog after D1293: batches B1–B13 (D1295).
- [press-profile-pack.md](press-profile-pack.md) — A real CMYK press profile as an optional pack: the licences of ECI, Idealliance, VIGC, JPMA and Adobe profiles read from their own tags and the ICC registry, pins, and the recommended FOGRA51 default (D1485, step 0).
- [prince-compat.md](prince-compat.md) — B26's mapping table: Prince's CSS surface (568 names from princexml.com/doc) classified exact, differs, refused or unsupported against nome, with the findings that change B26's later leaves (D1417).
- [production-readiness.md](production-readiness.md) — User-approved production slices, release constraints and dated package-name checks (D1191).
- [release-ci.md](release-ci.md) — Gap table: emon's versioning, release pipeline, registry jobs, PR checks, Pages, native builds and packs against nome's, and what D1459 adopted, adapted or left out.
- [release-readiness-0.1.0.md](release-readiness-0.1.0.md) — D1533's review before the first release: the SDKs' error kinds and API differences, exported internals, first-user docs, notices, registry metadata, the dry run and the owner's checklist.
- [pack-requests.md](pack-requests.md) — emon's pack SDK mirrored: requests from the pinned catalogue, hooks, events, status, mirrors, integrity and caching per binding (B15, D1462).
- [resource-catalogue.md](resource-catalogue.md) — Generated licence decisions for the CLI's pinned hyphenation and font-pack catalogue: ship, fetch-only and excluded upstream files (B15, D1366).
- [resolved-padding.md](resolved-padding.md) — Resolved percentage padding, layout snapshots and paint geometry (D1164).
- [scaling.md](scaling.md) — Historical superlinear stages, measured fixes and the original track CP targets.
- [stress-financial-2026-12.md](stress-financial-2026-12.md) — The owner's 20,000-page financial report as one 13-column collapsed table: cubic table layout, quadratic border and repeated-header passes, ~6 MB/page memory, the `nodes` limit at ~1,100 pages, the 60-row-table floor, and slices ST1-ST7 (D1607).
- [stress-profile-2026-12.md](stress-profile-2026-12.md) — `bench/stress/profile.py` (Instruments/`sample` with inline expansion, Go pprof; gen symbols mapped to kin defns and stages) on the financial report: CPU by stage and function beyond ST1-ST3, the Go heap at peak, the Rust-Go gap as Go allocation churn, and ranked slices ST8-ST14 (D1613).
- [scale-hunt-2026-12.md](scale-hunt-2026-12.md) — B21 ST17: `bench/stress/scale.py` (N/2N/4N/8N on Rust and Go, exponents for instructions, footprint and PDF size, flags over 1.15, growth profiles) over 19 `scalegen.py` features; 11 super-linear, seven quadratic, ranked as ST21-ST31 (D1650). §24: ST42's method on the cascade's output (D1882, D1883).
- [bulk-generators-spike-2026-12.md](bulk-generators-spike-2026-12.md) — BG0: where the financial report's memory goes by phase and arena (input-shaped, peak in the rounds), a chunked emit-and-free prototype flat at ~0.5 GB to 1,007 pages with identical pages, verdicts on 17 shadow-boundary features, the generator SDK on every host, SPEC deltas and sized slices BG1a-BG3c (D1622); BG2b's first part (D1660): node marks carry no order, box numbers do, the eager baseline on a one-host ledger and BG2b resized in four parts; BG2b-2 (D1667): box order is a rank, ~390 box-number sites classified (91 order-dependent, now reading the rank), the renumbering guard in `bb bglazy`. BG2b-3 (D1678, D1679): placeholder boxes and the cascade's element list a block a host; BG2c part (D1683): host summaries -- counters as runs resolved from their entry state, the quote depth as an entry-independent transfer -- and generated content made a block a host through them.
- [html-video-spike-2026-12.md](html-video-spike-2026-12.md) — D1710 (exploratory, post-0.1.0): HTML to video -- SMIL/Web Animations/scroll timelines/HTML-in-Canvas/WebCodecs/timed text and Remotion, HyperFrames, Motion Canvas, Lottie, Editly, Shotstack, MLT, OTIO, FCPXML compared; time as a render input (CSS `@keyframes` on a render timeline in a scene, an OTIO-subset manifest across scenes, a frame provider port, audio and encoding outside nome); a no-engine-change PoC (frames as pages, byte-identical, the rasterizer ~98% of a frame); usefulness, effort tiers, owner questions.
- [vt-design-2026-12.md](vt-design-2026-12.md) — VT design (branch `vt`): the morph timeline (cues of insert/replace/remove/attr/class/style/text and media commands at exact rational times, spans, marks, lanes), the document at t as a pure function of base, cues and t, the media clock and side commands, MediaDecoder and Encoder seams beside the existing resource loader, frames as pages, GIF/APNG in kin, the editor-facing API (state_at, render_frame(s), summary, canonical form); decisions VT-1..VT-20, slices VT1-VT9.
- [vt-raster-seam-2026-12.md](vt-raster-seam-2026-12.md) — VT raster seam v3 (branch `vt-raster`): fast and quality rasterisers routed by the `quality` preset, sessions with content-hashed font/image/picture/gradient resources defined once, the frame format record and its capability words, changed-region hints with the built-in redrawing only the regions byte-identically, declared concurrency, Skia designed for but not built (offline lock); decisions VT-100..VT-108, measured savings.
- [vt-production-2026-12.md](vt-production-2026-12.md) — VT production quality (branch `vt-prod`, design): exact rates and SMPTE timecode, frame format records at the Encoder/MediaDecoder seams (u8/u16/f16, alpha, primaries, transfer), a Q24 deep raster pipeline beside the unchanged 8-bit one, wide gamut, input colour management, PQ/HLG, blue-noise dither, resampling, motion blur, quality presets and output scale, bands and streaming bounds, throughput targets, deliverable profiles with ffmpeg recipes and an ffprobe gate; decisions VT-50..VT-81, slices VT-P0..VT-P6.
- [work-budget-2026-12.md](work-budget-2026-12.md) — ST5/ST15: the `work` limit (deterministic layout gas, fragments pushed a page against boxes, a base and a page allowance), its calibration over the inventory and stress inputs, overhead and promptness; `nodes` at 100M clamped to the i32 arena ceiling; the sibling memo for `:nth-child` (D1620, D1621).
- [selector-bucket-cache.md](selector-bucket-cache.md) — Verified cross-document bucket-cache experiment rejected after measurement (D1190).
- [smalldocs-recovery.md](smalldocs-recovery.md) — Canonical UA-sheet parsing cache and small-document CPU recovery (D1188).
- [acroform.md](acroform.md) — Fillable PDF forms: HTML controls as AcroForm fields whose appearances are the static paint, moved (D1294).
- [static-form-controls.md](static-form-controls.md) — Static HTML form values, native appearances and accessible print structure (D1187).
- [stylo-cascade.md](stylo-cascade.md) — Original Stylo survey, cascade estimates and the measurements that changed its priority.
- [svg-masks.md](svg-masks.md) — SVG mask geometry, alpha/luminance composition and native PDF resources (D1166).
- [svg-mathml.md](svg-mathml.md) — SVG/MathML subsystem plan and implementation history through vector and formula proofs; the `<foreignObject>` sizing, first slice and remainder (D1461).
- [svg-filters.md](svg-filters.md) — SVG filter graphs: compile and resolve, vector lowering, the raster island and its primitives, resvg differences (B19, D1390).
- [tables.md](tables.md) — Production table sizing, row pagination, repeated frames and later indexed layout/paint.
- [variables-shorthands.md](variables-shorthands.md) — Pending shorthand substitution, computed-time validation and browser observations (D1167).
- [webp.md](webp.md) — Bounded WebP decoding, format provenance and independent pixel comparisons (D1162).
- [woff2.md](woff2.md) — Kin Brotli/WOFF2 reconstruction, resolver admission and cross-host font proofs (D1161).

## Evidence notes

- [data/d1166/README.md](data/d1166/README.md) — SVG mask gate, mutation, identity and performance receipt inventory (D1166).
- [data/d1167/README.md](data/d1167/README.md) — Variable-shorthand gate, mutation, identity and performance receipt inventory (D1167).
- [data/d1168/README.md](data/d1168/README.md) — Modern-color gate, mutation, identity and performance receipt inventory (D1168).
- [data/d1169/README.md](data/d1169/README.md) — Inline-box gate, mutation, identity and performance receipt inventory (D1169).
- [data/d1170/README.md](data/d1170/README.md) — CSS Text gate, mutation, identity and performance receipt inventory (D1170).
- [data/d1171/README.md](data/d1171/README.md) — Font-control gate, mutation, identity and performance receipt inventory (D1171).
- [data/d1172/README.md](data/d1172/README.md) — Overflow gate, mutation, identity and performance receipt inventory (D1172).
- [data/d1173/README.md](data/d1173/README.md) — Transform gate, mutation, identity and performance receipt inventory (D1173).
- [data/d1174/README.md](data/d1174/README.md) — Box-shadow gate, mutation, identity and performance receipt inventory (D1174).
- [data/d1175/README.md](data/d1175/README.md) — Text-shadow gate, mutation, identity and performance receipt inventory (D1175).
- [data/d1176/README.md](data/d1176/README.md) — Outline gate, mutation, identity and performance receipt inventory (D1176).
- [data/d1181/README.md](data/d1181/README.md) — HTML clip gate, mutation, identity and performance receipt inventory (D1181).
- [data/d1182/README.md](data/d1182/README.md) — HTML mask gate, mutation, identity and performance receipt inventory (D1182).
- [data/d1183/README.md](data/d1183/README.md) — Blend-mode gate, mutation, identity and performance receipt inventory (D1183).
- [data/d1184/README.md](data/d1184/README.md) — Image-sampling gate, mutation, identity and performance receipt inventory (D1184).
- [data/d1185/README.md](data/d1185/README.md) — Sticky-print gate, mutation, identity and performance receipt inventory (D1185).
- [data/d1186/README.md](data/d1186/README.md) — Filter gate, mutation, identity and performance receipt inventory (D1186).
- [data/d1187/README.md](data/d1187/README.md) — Static-form gate, mutation, identity and performance receipt inventory (D1187).
- [data/d1187/original-chrome-font-failure.md](data/d1187/original-chrome-font-failure.md) — Original Chrome progress-control font-loading failure, retained before the successful rerun (D1187).
- [data/d1187/pre-count-review/README.md](data/d1187/pre-count-review/README.md) — Earlier static-form evidence snapshot retained before public command-count review (D1187).
- [data/d1187/pre-count-review/original-chrome-font-failure.md](data/d1187/pre-count-review/original-chrome-font-failure.md) — Original Chrome progress-control font-loading failure, retained before the successful rerun (D1187).
