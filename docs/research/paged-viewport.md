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

Now `project` resolves them against the first page's area:

1. `pj-viewport-guess` (`kin/projloop.kin`) computes the page geometry against
   the medium's box with the document's default progression, and the host
   fills the used lengths against that area.
2. Once the layout facts exist, `pj-viewport` runs the projection's own
   geometry prelude (`pj-page-geometry`: break propagation, the first page's
   side, named first pages) on scratch arenas; when the first page's area
   differs from the guess (a `:left`/`:right` first page, a named first
   page), the host refills the used lengths and the facts once.
3. Every length the projection and the paint inputs read uses that area. The
   `Projection` keeps it, so emitting an earlier projection after another
   with a different medium refills against its own area.

`Config.ViewportWidth`/`ViewportHeight` still answer media queries and the
resource stage (`srcset`'s `sizes`, `image-set()`), which run before any
medium is known; SPEC §2.2 says so.
