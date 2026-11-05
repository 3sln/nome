# Viewport units in paged media (D1225)

What `vw`, `vh`, `vi`, `vb`, `vmin`, `vmax` and their `sv*`/`lv*`/`dv*`
variants resolve against when nome projects onto pages, why, and what Chrome
prints.

## The specifications

- css-values-4 §6.1.2: "The viewport-percentage lengths are relative to the
  size of the initial containing block — which is itself based on the size of
  either the viewport (for continuous media) or the page area (for paged
  media)."
- css-page-3 §3: "The edges of the page area on the first page establish the
  rectangle that is the initial containing block of the document."
- So in print every viewport unit is one value for the whole document: a
  percentage of the **first** page's page area, after `@page` has chosen that
  page's size and margins. A later page with another size or other margins
  does not change it.
- The page geometry cannot read its own answer. css-page-3 leaves page-size
  cascading as an open issue whose suggested resolution applies `@page` rules
  "using the UA's default page size for Media Queries and viewport-percentage
  lengths". nome's UA default page is the medium's box, so `@page`'s own
  `size` and margins resolve their viewport units against the medium.
- The small, large and dynamic viewports are the same in print (D95, SPEC
  §2.2), so `svh = lvh = dvh = vh`.

## Chrome 156 print output

Measured with `--headless=new --print-to-pdf` and `pdftotext -bbox` (the pinned
acceptance Chrome, 156.0.8078.80):

| Document | Observation | Conclusion |
| --- | --- | --- |
| `@page{size:400px 800px;margin:50px 20px}`, `height:50vh` block | next line at 400px from the page top (50 + 350) | `vh` = 700px, the page area height |
| no `@page`, Letter, default margins | `50vh` = 491px, `100vw` = 742px | the default page's area (1056 and 816px less Chrome's default margins, about 37px a side) |
| `@page{size:400px 800px;margin:50px 20px} @page :first{margin:100px 20px}` | first page: 100 + 300; second page: 50 + 300 | `vh` is the **first** page's area (600px) on every page |
| `@page{margin:10vw 0 0 0}` with a 400px page | top margin 81.6px | `@page` margins resolve against the default page (Letter, 816px), not the page they size |
| `@page{size:400px 800px;margin:10vw 0 0}`: `50svh`, `50dvh`, `width:100vmin` | `svh`/`dvh` blocks as tall as `vh`'s; `100vmin` = 400px, the area's width | one viewport, the page area |

## nome before and after

Before D1225 every viewport unit used the embedder's `Config` viewport (800x600
by default; the driver's `--vw`/`--vh`), whatever the medium. WPT
`grid-fragmentation-between-rows-001-print` exposed it: its 40vh text and two
40vh rows fit an 825px page against a 600px `vh`.

Now `project` resolves them against the first page's area, and since D1226
the whole of it is kin's; a host carries one arena and makes one call:

1. The document's viewport arena `vp` (`nome.cssvalues`' `vp-set`):
   `[width height filled-width filled-height]`, -1 where unset. Empty means
   no projection yet, and every reader (`vp-width`, `vp-height`) falls back
   to the config's viewport it is handed. The filled pair is what the used
   lengths were last filled against: `uf-stale` and `uf-viewport-fill`
   (`kin/unitfaces.kin`) refill them when the viewport moved, so the host
   keeps no flag and drops nothing.
2. `pj-viewport-guess` (`kin/projloop.kin`) writes the page geometry's first
   area against the medium's box with the document's default progression
   into `vp`, before the host's box tree fills the used lengths: the
   host's one viewport call.
3. `pj-project` settles it: `pj-viewport` runs the projection's own geometry
   prelude (`pj-page-geometry`: break propagation, the first page's side,
   named first pages) on scratch arenas, and when the first page's area
   differs from the guess (a `:left`/`:right` first page, a named first
   page) it refills the used lengths and the layout facts itself, once.
   The floats' `shape-outside` records (`pj-float-shapes`, until D1226 four
   host copies of `floatShapes`) are read after that, at the settled
   viewport.
4. An earlier projection emitted after another on a different medium makes
   its own first page's area current from its geometry rows
   (`pj-use-viewport`) before its paint inputs are built.

`Config.ViewportWidth`/`ViewportHeight` still answer media queries and the
resource stage (`srcset`'s `sizes`, `image-set()`), which run before any
medium is known; SPEC §2.2 says so.
