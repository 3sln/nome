# Viewport units and media queries in paged media (D1225, D1227)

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

## Media queries (D1227)

mediaqueries-4 §4 (`width`, `height`) asks a paged medium about the page box,
and css-page-3's page-size cascading issue resolves the circularity the same
way as for viewport units: queries are evaluated against the UA's DEFAULT page
size, so `@page` can never depend on a query about the page it sizes.

Chrome 156 (headless, `Page.printToPDF` with zero margins as acceptance prints,
`preferCSSPageSize`; a probe sheet of `@media (min-width:Npx)` rules for every
N, the last match printed):

| Paper | `@page` | `width` x `height`, `orientation` | `device-width` |
| --- | --- | --- | --- |
| Letter (816x1056) | none | 816 x 1056, portrait | 800 |
| 5x7in (480x672) | none | 480 x 672, portrait | 800 |
| 11x8.5in (1056x816) | none | 1056 x 816, landscape | 800 |
| any | `size:400px 800px; margin:50px 20px` | the paper's, as above | 800 |
| any | `size:landscape` | the paper's, as above | 800 |
| Letter / 11x8.5 | `@media (min-width:700px){@page{size:300px}}` | the paper's; the 300px page is printed | 800 |
| 5x7in | the same | the paper's; the rule does not apply | 800 |

`--print-to-pdf` without CDP margins answers 741 x 981 on Letter: the paper
less Chrome's default print margins. So the answer is the default page's
area, the printer's paper, whatever `@page` says, and an `@page` inside a
query of it applies. `device-width` is the screen's (the headless window's
800px), which a print engine has no analogue of.

nome follows that. The medium handed to `project` is the UA default page
(nome has no default margins, so its area is the whole box), and since D1227
every sheet's conditions are marked again against it (`rb-mark`,
`kin/resolvesheet.kin`), physical width then height, before the projection;
when a mark moved the host cascades again. `md-fill` (`kin/media.kin`) is
the medium, which the four hosts had each built (Rust's had not set the
device facts at all). `device-width`/`device-height` stay equal to `width`/
`height`, the page being the whole rendering surface (mediaqueries-4: "the
page sheet size" for paged media). An earlier projection emitted after
another on a medium that answers differently marks and cascades back to its
own before its paint inputs are built.

`Config.ViewportWidth`/`ViewportHeight` answer the queries before any
projection (a `Value` asked after `Expand`) and the resource stage
(`srcset`'s `sizes`, `image-set()`, `<picture>`'s `media`), which runs before
any medium is known: a picture a page-only query chooses is not fetched.
