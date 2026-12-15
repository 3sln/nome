# HTML to video: prior art, a design for nome, a proof of concept (D1710, 2026-12)

**Exploratory, post-0.1.0.** The owner (2026-12-15): "bring the power of
HTML to video" -- YouTube-style animated, framed layouts, and quick GIFs.
The questions: is each scene its own HTML document composed with video and
audio inputs, or does the HTML hold the timeline? How are animations
triggered at points in time? How far could this go, and how useful is it?

This note surveys the standards and tools, sketches a design that keeps
nome's strengths (no script, no clock, byte-identical on every host, paged
media machinery), measures a proof of concept that needs no engine change,
and sizes the work in tiers. It changes no engine code. The prototype is
[`data/d1710/video_poc.py`](data/d1710/video_poc.py).

## 0. Result

- **Recommended model: both, at different levels.** Inside a scene the
  timeline is CSS: standard `@keyframes`/`animation-*` evaluated against a
  **render timeline** whose time is a render setting (`time`, or
  `frame`+`fps`) -- Web Animations' model with the wall clock replaced by an
  input, the same move scroll-driven animations made. Across scenes the
  timeline is a small **manifest** (an OpenTimelineIO subset: tracks of
  clips with rational in/out points, gaps, transitions), not HTML: SMIL's
  time containers are the cautionary tale. A single scene with no manifest
  is the whole "quick GIF" case.
- **Media and audio stay outside nome.** `<video>` frames come from a host
  **frame provider** port (like resolvers; ffmpeg, platform decoders or a
  directory of stills answer it); audio passes through the manifest to an
  external encoder. GIF and APNG are small enough to write in kin; MP4/WebM
  go to `exec:` ffmpeg in the CLI and an encoder port in the libraries.
- **The PoC works today without engine changes** (time evaluated by a
  script, frames as pages of one document): 60 frames of a chart/title/
  lower-third scene at 480p, 720p, 1080p are **byte-identical** across serial,
  `--threads 8`, four processes and one-document-a-frame renders. Serial
  cost is **302 / 577 / 1,315 ms a frame**, of which the engine (as PDF) is
  only **3-6 ms**: the kin rasterizer is ~99% of a PNG frame because every
  vector op clears a full-frame coverage plane; one 1080p frame of the scene
  alone exceeds the default `pixels-total`. Four processes give
  9.8 / 5.2 / 3.0 frames a second; `--threads` gives nothing (page
  rasterisation is not an executor unit).
- **Useful, in a niche.** nome would beat browser capture on determinism
  (byte-identical frames on every host, golden-testable), deployment (no
  browser, Wasm included), fonts and one-source print-plus-video; it loses
  on script-driven motion (most of today's HTML-video content), ecosystem and
  -- until the rasterizer is fixed -- speed. Realistic: animated GIF/APNG
  from HTML+CSS, data-driven social clips, title cards and lower thirds,
  slide-to-video, report teasers.
- **Effort**: tier 0 raster fixes (M, worth it for PNG anyway); tier 1 CSS
  animations at time t + GIF/APNG on every host (L); tier 2 scenes + manifest
  + encoder (M-L); tier 3 media inputs (M); tier 4 audio pass-through (S)
  and extras. Exploratory, post-0.1.0; eight owner questions in §6.

## 1. Prior art

### 1.1 Standards: declarative time on the web

- **SMIL** ([SMIL 3.0, W3C Recommendation 2008](https://www.w3.org/TR/SMIL3/))
  is the one W3C language whose subject *is* the timeline: `<par>`, `<seq>`
  and `<excl>` time containers, `begin`/`dur`/`end` with syncbase values
  (`begin="intro.end+2s"`), event values and a full timing/synchronisation
  model, plus media objects (`<video>`, `<audio>`, `<img>`, `<text>`) placed
  in layout regions. Its strength is exactly the owner's second option -- the
  document *is* the timeline. Its history is the warning: HTML+TIME
  (Microsoft's 1998 submission) and XHTML+SMIL never got past IE; browsers
  shipped only the SVG subset; Chrome announced the deprecation of SVG SMIL
  in 2015 and withdrew it after pushback, but the model never grew. The
  timing semantics were too large to implement for little use, and script
  replaced them.
- **SVG animation** ([SVG Animations Level 2 ED](https://svgwg.org/specs/animations/))
  is the SMIL subset that survived: `<animate>`, `<set>`,
  `<animateTransform>`, `<animateMotion>` with `begin`/`dur`/`keyTimes`/
  `keySplines`/`values`, sandwich composition. Static renderers render the
  base value (nome's rule today: SPEC "Static SVG images", SMIL inert).
- **CSS Animations / Transitions** ([css-animations-1](https://www.w3.org/TR/css-animations-1/),
  [css-animations-2](https://drafts.csswg.org/css-animations-2/),
  [css-transitions-2](https://drafts.csswg.org/css-transitions-2/)):
  `@keyframes` plus `animation-name/duration/delay/timing-function/
  iteration-count/direction/fill-mode/play-state/composition`, and in level 2
  `animation-timeline`. A transition needs a *change* of computed value, which
  a scriptless render never has, so transitions are not a time source for
  nome; animations are.
- **Web Animations** ([web-animations-1](https://www.w3.org/TR/web-animations-1/),
  [level 2 delta, WD 2025-11-20](https://www.w3.org/TR/2025/WD-web-animations-2-20251120))
  is the model under both: a **timeline** produces a time; an **animation**
  binds an effect to a timeline with a start time; an **effect**'s timing
  (delay, end delay, fill, iterations, direction, easing) maps it to an
  iteration progress; **keyframes** interpolate computed values; effects
  composite in a stack (`replace`/`add`/`accumulate`). The *document
  timeline* is the wall clock since navigation -- the one thing nome must not
  have. Level 2's `GroupEffect`/`SequenceEffect` (SMIL's `par`/`seq` in
  Web Animations dress) have been "not ready for implementation" for years.
- **Scroll- and view-driven timelines** ([scroll-animations-1](https://drafts.csswg.org/scroll-animations-1/)):
  `animation-timeline: scroll()` / `view()` / a named `scroll-timeline` or
  `view-timeline`, `animation-range`. Shipped in Chrome 115 (2023) and
  Safari 26 (2025; [WebKit guide](https://www.webkit.org/blog/17101/a-guide-to-scroll-driven-animations-with-just-css/)).
  This matters for nome because it **proves CSS already accepts timelines
  that are not the clock**: progress comes from a position, not from time.
  A *render-time timeline* (progress from the frame being rendered) is the
  same shape.
- **HTML-in-Canvas** ([WICG explainer](https://github.com/WICG/html-in-canvas),
  [Chrome concepts](https://developer.chrome.com/docs/web-platform/html-in-canvas/concepts)):
  a `<canvas layoutsubtree>` (the opt-in has since been renamed) lays out its children
  and `drawElementImage()` paints one into the canvas (WebGL/WebGPU
  equivalents), behind a flag and in an origin trial. With
  [WebCodecs](https://www.w3.org/TR/webcodecs/) (`VideoFrame` from a canvas,
  `VideoEncoder`) it lets a page encode its own laid-out HTML to video
  client-side -- the browser-native version of this idea, still script-driven.
- **Media Source Extensions** ([MSE](https://www.w3.org/TR/media-source-2/))
  is playback plumbing (append segments to a `<video>`), not authoring;
  irrelevant beyond showing the web has no declarative compositing format.
- **Timed text**: [WebVTT](https://www.w3.org/TR/webvtt1/) (cues with
  timestamps, `::cue` styling, `<c>`/`<v>` spans, karaoke timestamps),
  [TTML2](https://www.w3.org/TR/ttml2/) and its profile
  [IMSC 1.1](https://www.w3.org/TR/ttml-imsc1.1/) (broadcast subtitles: regions,
  `begin`/`end`/`dur`, styling, SMIL-derived timing). These are the one
  living, widely deployed declarative timeline-in-markup formats, and they
  are small because they time *text*, not layout. A nome video mode could
  read WebVTT/IMSC as caption input and burn captions in.
- **HTML video authoring RFCs.** Nothing at WHATWG or W3C proposes a
  declarative HTML video-composition format today; the work is in tools
  (below). The Media WG's charter covers playback, codecs and timed text.

### 1.2 Tools

| Tool | Authoring model | Timeline model | Renderer | What breaks |
|---|---|---|---|---|
| [Remotion](https://www.remotion.dev/) | React components, `useCurrentFrame()` | a frame number; `<Sequence from durationInFrames>`, `<Series>`, `<Composition fps width height>`; `interpolate()`/`spring()` | headless Chrome (Chrome Headless Shell) screenshots a page per frame, ffmpeg encodes; `delayRender()` gates async loads; Lambda/Cloud Run fan-out | anything on the clock (CSS animations, GSAP not driven by the frame, `<video>` playback) must be re-driven by the frame; Chrome version drift changes pixels; fonts must be loaded before capture; company licence above 3 people ([pricing](https://www.remotion.dev/docs/license/pricing)) |
| [HyperFrames](https://github.com/heygen-com/hyperframes) (HeyGen, Apache-2.0) | plain HTML/CSS/JS; clips are elements with `data-start`, `data-duration`, `data-track-index` | the composition exposes `window.__hf.seek(t)`; GSAP/Lottie/CSS/WAAPI through "frame adapters" (`seekFrame`) | headless Chrome; on Linux `HeadlessExperimental.beginFrame` with begin-frame control gives exactly one frame per call; elsewhere screenshots with readiness heuristics ([research note](https://www.heygen.com/research/html-to-video)) | determinism only on the Linux BeginFrame path; author rules (no `Date.now()`, seeded random, no network); `<video>` pre-extracted to JPEG sequences by ffmpeg and swapped for `<img>` per frame; fonts rewritten to embedded copies |
| [Motion Canvas](https://motioncanvas.io/) / [Revideo](https://github.com/redotvideo/revideo) | TypeScript generator functions (`yield* rect().x(300, 1)`) over a canvas scene graph | imperative: the generator *is* the timeline; time events | Canvas 2D in a browser; Revideo adds a headless render endpoint and ffmpeg-side video seek | not HTML layout at all (own scene graph, own text); browser needed |
| [Lottie](https://lottie.github.io/) ([spec 1.0, LF, 2024](https://lottie.github.io/lottie-spec/1.0/)) | After Effects export (Bodymovin) | layers with in/out points, keyframed properties with bezier easing, precomps | lottie-web, rlottie, Skia Skottie, ThorVG | vector shapes only; text and expressions are portability holes; no layout |
| [Rive](https://rive.app/) | editor, binary `.riv` | timelines + state machines (interactive) | own C++ runtime | proprietary editor; no HTML |
| [Editly](https://github.com/mifi/editly) | JSON5 spec: clips, layers (title, image, video, canvas, fabric, gl), transitions | ordered clips of fixed duration, layers inside a clip | Node + ffmpeg + node-canvas/fabric/GL | layout is coordinates; fonts and text shaping by canvas |
| [Shotstack](https://shotstack.io/docs/api/), [Creatomate](https://creatomate.com/), [JSON2Video](https://json2video.com/) | JSON (Shotstack `timeline.tracks[].clips[]` with `asset`, `start`, `length`, `transition`; Creatomate RenderScript elements with tracks and keyframes; JSON2Video scenes of elements) | tracks of clips (Shotstack), elements on tracks (Creatomate), scenes (JSON2Video) | hosted ffmpeg/GPU pipelines; HTML assets are rendered by a browser inside | hosted, per-minute pricing; HTML asset support is a sub-feature with limited CSS |
| Puppeteer/Playwright screencast | any page | wall clock | `Page.startScreencast` (variable frame rate, frames dropped under load) or Playwright `recordVideo`; `Emulation.setVirtualTimePolicy` / timecut-style `requestAnimationFrame` + `Date` overrides for frame stepping | screencast is not frame-accurate; virtual time breaks with workers, media and compositor-thread animations |
| [MLT](https://www.mltframework.org/docs/mltxml/) / Kdenlive / Shotcut | XML: `producer`, `playlist` (entries + `blank`), `tractor` with `multitrack` and `transition`s, `filter`s | tracks of clips with in/out points, transitions between tracks | MLT engine (ffmpeg, frei0r, movit) | not HTML; the "HTML producer" (WebVfx/Qt WebKit) is long dead |
| [OpenTimelineIO](https://opentimelineio.readthedocs.io/) (ASWF) | JSON interchange | `Timeline` > `Stack` > `Track` > `Clip`/`Gap`/`Transition`/nested `Stack`; `RationalTime` (value, rate) and `TimeRange`; `media_reference`s | none -- interchange only; adapters to FCPXML, AAF, EDL, MLT | effects and generators are opaque metadata |
| [FCPXML](https://developer.apple.com/documentation/professional_video_applications/fcpxml_reference) | XML | a primary `spine` with connected clips on `lane`s, rational times (`1001/30000s`), `title` generators from Motion templates | Final Cut Pro | Apple-only; titles are Motion templates, not markup |

**What they model.** Three ideas recur. (1) **A frame is a pure function of
time** (Remotion's `useCurrentFrame`, HyperFrames' `seek(t)`, Lottie's frame
evaluation): the only way to parallelise and to be repeatable. (2) **A
timeline of tracks of clips** with in/out points, gaps and transitions (OTIO,
MLT, FCPXML, Shotstack): an editorial structure *above* the visual content,
never inside it. (3) **Keyframed properties with easing** inside a clip
(CSS `@keyframes`, Lottie, Creatomate, AE): motion is local to an element.

**What breaks.** Every HTML-to-video tool today is a browser driven frame by
frame, and the failure modes are the browser's: the page has a clock
(CSS animations, rAF, media playback, the compositor thread) that must be
overridden or bypassed; frame readiness is a heuristic (fonts, images,
`<video>` seeks, `delayRender` timeouts); determinism holds on one OS with
one Chrome build (HyperFrames says so explicitly); `<video>` inside the page
is replaced by ffmpeg-extracted stills because seeking a real `<video>` is
not frame-accurate; audio is never rendered by the page -- every tool mixes
it in ffmpeg from a side list; and the cost is a browser process per worker
(hundreds of MB each). nome has none of the clock problems by construction.

## 2. A design for nome

The principle: **time is a render input, never a clock.** A render already
takes a document, a config and resolvers and returns bytes; a frame render
takes one more number, `t`, and is the same pure function. Everything nome is
good at -- no script, deterministic layout, byte identity across four hosts,
a parallel-for executor, paged media -- carries over if, and only if, `t`
enters as an input.

### 2.1 Scenes as documents, or the timeline in HTML?

Both, at different levels, because the prior art splits them the same way:

- **Inside a scene, the timeline is CSS.** Motion is local to elements and
  CSS already has the vocabulary: `@keyframes`, `animation-delay`,
  `animation-duration`, easing functions, `animation-fill-mode`,
  `animation-iteration-count`, `animation-direction`,
  `animation-composition`. A *scene* is an ordinary HTML document whose
  animations are evaluated against a **render timeline**: a timeline whose
  current time is the config's `time` setting. No new syntax is needed for
  the common case; an author writes the CSS they would write for a browser,
  and opening the scene in a browser previews it on the document timeline
  (a free preview tool, which no other renderer in §1.2 gets without its own
  player). This answers "how do I trigger an animation at a point in time":
  `animation-delay: 2.5s` on the element, or a named point (2.2 (4)).
- **Across scenes, the timeline is a small manifest**, not HTML. Sequencing
  scene documents with video clips, audio, gaps and transitions is editorial
  structure (OTIO's `Track`/`Clip`/`Gap`/`Transition`, MLT's playlist and
  tractor, Shotstack's tracks). Putting it in HTML means reinventing SMIL's
  time containers, the part of SMIL nobody implemented. The manifest (JSON,
  an OTIO subset so real editors can import and export it) lists clips on
  tracks with rational in/out points; a clip's media is a scene document
  (or a `#fragment` of one), a video file or an image; transitions are named
  (`crossfade`, `wipe`, or a tiny wrapper scene animating `mask-image` over
  two inputs). Audio tracks are listed there too and never enter nome.
- **The single document is the whole story for GIFs and title cards**: one
  scene, one duration (the longest animation's end, or a declared one), no
  manifest. Most "quick GIF" uses are exactly this, and it is tier 1.

Rejected: a timeline written as HTML elements (`<seq>`/`<par>`, or
`data-start`/`data-duration` on every clip as HyperFrames does). HyperFrames
needs that because its scenes are script; nome's scene timing is CSS and its
editorial timing is a list. Also considered: a `@page`-like at-rule for timed
regions (`@scene intro { duration: 3s }` and a `:scene(intro)` selector).
It is elegant for slide-to-video, but it couples editorial cuts to the
stylesheet; a manifest naming `#intro` fragments of one document gets the
same result and keeps editing out of CSS.

### 2.2 The time model in CSS

1. **A `time` setting** (`time=2.5s`, or `frame=75` with `fps=30000/1001`;
   rational, so 29.97 is exact): the render timeline's current time. Absent,
   nome renders as today -- base values, no animation applied -- so nothing
   changes for print.
2. **Opt-in.** Only a render with a `time` setting applies `animation-*`
   declarations, so a print stylesheet that happens to carry browser
   animations does not change. SPEC's "transitions and animations are
   origins in §6.1 and nome has neither" becomes "animations are an origin a
   timed render has; transitions remain absent".
3. **Evaluation** is Web Animations' model with the document timeline
   replaced by the render timeline: an effect's local time `t - delay`;
   iteration progress from duration, iterations, direction and fill; the
   easing function (`linear()`, `cubic-bezier()`, `steps()`, the keywords);
   interpolation of computed values per property's animation type (each
   property's "Animation type" line, which nome's property table
   (`kin/scripts/properties.py`) can carry); `animation-composition`;
   registered custom properties (`@property`) interpolate by syntax, which is
   how a number counts up (an animated `<integer>` feeding
   `counter-reset`). All in fixed-point -- the 64-units-a-pixel arithmetic
   nome already uses -- so a frame is byte-identical on every host.
4. **Named points** (the owner's "trigger at a point in time"). Plain
   `animation-delay` covers the first release. Later: a document-level
   `@timeline { intro: 0s; chart: 1.2s; outro: 4s }` whose names
   `animation-delay` can reference, or a manifest-supplied map, and WebVTT
   cues bound to elements (a caption or a lower third that appears when its
   cue starts).
5. **Transitions, scroll and view timelines stay absent** (nothing changes
   value and nothing scrolls). One paged-media cousin may be worth an owner
   decision on its own: a **page-progress** timeline (an element animated by
   its page number in a print render), unrelated to video.
6. **SVG SMIL** can join the same timeline later: `<animate>` at time `t` is
   the same evaluation with SMIL's interval rules. It is the natural
   extension of the SVG/MathML priority (animated SVG icons and charts are
   common in the wild), but it is a second evaluator; tier 4.

### 2.3 Frames are pages

nome's paged machinery maps onto frames directly. A clip of N frames is a
document rendered with `time = t0 + i/fps` for i in [0, N); nome's per-page
PNG output already writes `name-1.png ... name-N.png`, and the PoC (§3) uses
one document whose page *i* is frame *i* to show the output side works
today. In the engine the right shape is not N copies of the content but
**one document, N evaluations**: parse, cascade-minus-animations and box tree
once, then per frame only the animated properties' computed values change.
That gives an incremental path:

- **Paint-only frames**: when every animated property is paint-only
  (`transform`, `opacity`, `color`, `background-color`, `filter`,
  `clip-path`, `mask`, SVG paint), layout runs once and only display-list
  parameters change per frame -- the common case for motion graphics and
  what browsers' compositors exploit.
- **Layout frames**: `width`, `height`, `margin`, `font-size`, generated
  text need relayout; nome's layout is a function of the cascade, so the
  worst case is a full layout, which is cheap (§3: ~5 ms a 480p frame).
- **Parallel frames**: given `t`, frames are independent -- the executor's
  parallel-for over frame indices, merged in index order, so the thread
  count changes no byte (PP0's contract, unchanged).

### 2.4 Media inputs: a frame provider port

nome never decodes video. A `<video src>` in a timed render is a replaced
element whose picture at time `t` comes from a **frame provider** port, the
resolver shape: `frame(url, media_time) -> image | absent`, where
`media_time` is computed by nome from declared timing (the element's
animation-style offset or the manifest's in-point, never a `currentTime`),
so the request sequence is a function of the document. A host answers it
with ffmpeg, a platform decoder (AVFoundation, Media Foundation, WebCodecs'
`VideoDecoder` in the browser), or a directory of pre-extracted stills (what
HyperFrames does), which the CLI can fill with an `exec:` program under
BG3b's argv-only rule. A missing frame falls back to the poster and then to
the empty replaced box, exactly as a missing image does today. Determinism is
the provider's job; the stock providers state theirs.

**Audio passes through.** nome has no audio path and should not grow one.
The manifest's audio tracks, and a scene's `<audio>` elements with their
declared start times (returned as render metadata), go to the encoder
untouched. Sync is the encoder's: frame i is at `i/fps` and audio is placed
by rational start times -- what every tool in §1.2 does.

### 2.5 Output

- **Image sequences** natively: PNG frames exist today.
- **Animated images** natively, small and pure kin: **APNG** (`acTL`/
  `fcTL`/`fdAT` chunks around the deflater nome already has; delta frames by
  the changed rectangle -- a few hundred lines), **GIF** (LZW is small; the
  real work is a fixed palette quantiser and ditherer in integer arithmetic
  -- median cut or octree, ordered or Floyd-Steinberg -- so the GIF is
  byte-identical on every host), later **animated WebP** lossless (VP8L, a
  larger encoder). These make "a quick GIF" one library call on every host,
  Wasm in the browser included.
- **MP4/WebM** through an external encoder, never in kin: the CLI pipes raw
  frames to `exec:["ffmpeg", ...]` with the manifest's audio; the libraries
  take an **encoder port** (frames in, bytes out) so a host can use
  VideoToolbox, Media Foundation, WebCodecs' `VideoEncoder`, or ffmpeg. The
  *frames* are byte-identical across hosts; an encoder's output is the
  encoder's, and the docs must say so.

### 2.6 Performance

§3 shows where the time goes today: the engine (parse, cascade, layout,
display list, PDF) is ~5 ms a 480p frame, and the **kin rasterizer is ~98%
of a PNG frame**. Each vector paint op clears and composites a full-frame
coverage plane (`kin/rasterdl.kin`: `(lk-charge-pixels budget w h)` then
`(cells-fill clips (* w h) 0)` before each op), so a frame costs *paint ops x
frame pixels* -- ~58 Mpx of planes for one 410 kpx 480p frame here (141
planes). That is tolerable for a report page and wrong for video. In order
of payoff:

1. **Bounded coverage**: clear and composite only each op's bounding box,
   clipped to the frame. Same bytes, cost ~ the op's own area. Worth doing
   for PNG output regardless of video (B27 raster quality track).
2. **Raster on the executor**: rasterising a page is not one of the
   executor's units today (`--threads 8` gave 1.0x in §3, four processes
   ~3x). Pages of a PNG render, and frames, should be.
3. **Pluggable rasterizer** (RQ8): a host raster port (Skia, CoreGraphics,
   tiny-skia) for throughput where cross-host byte identity is not needed.
4. **Incremental frames**: reuse layout for paint-only animation; rasterise
   static layers (backgrounds, unanimated subtrees) once and composite.
5. **Per-frame budgets**: `pixels-total` is charged per document, so the PoC
   had to raise it to put 10 frames in one document; a timed render should
   charge a frame at a time.

## 3. Proof of concept (no engine change)

[`data/d1710/video_poc.py`](data/d1710/video_poc.py) plays the engine's
missing part itself: it evaluates every animated value at `t = i/30` in
Python (keyframes with CSS `cubic-bezier()` easing solved by bisection,
`fill-mode: both`), writes the result as static CSS, and the nome CLI
renders the frames. The scene is a typical "data-driven social clip": a
gradient background, a title that slides and fades in (`transform`,
`opacity`), seven bars of a chart that grow with an overshooting easing
(`height`, a layout change, in a flex row), an inline SVG progress ring
(`stroke-dasharray`), a total that counts up (text content), and a lower
third that wipes in (`width` with `overflow: hidden`). 2 s at 30 fps, 60
frames, at 854x480, 1280x720 and 1920x1080 (`@page { size: Wpx Hpx;
margin: 0 }`, `raster-dpi=96`). The CLI was built from this tree (main at
bb04322e5) with `cargo build --release`; ffmpeg 9.0.1 assembled the clips.
Raw rows: [`data/d1710/results.jsonl`](data/d1710/results.jsonl).

Two ways to hand frames to nome, both working without engine changes:

- **docs**: one HTML document a frame, one CLI process a frame.
- **pages**: frames are pages -- a chunk document whose page *k* is frame
  *k* (`break-after: page` sections of exactly the page size), rendered to
  `name-1.png ... name-K.png`. Run serially, with `--threads 8`, and as four
  chunk processes at once.

| | 480p | 720p | 1080p |
|---|---|---|---|
| docs, ms a frame (one process each) | 316 | 584 | 1,202 |
| pages, serial, ms a frame | 302 | 577 | 1,315 |
| pages, `--threads 8`, ms a frame | 302 | 575 | 1,378 |
| pages, 4 processes, ms a frame (frames a second) | 102 (9.8) | 194 (5.2) | 331 (3.0) |
| the same chunks as **PDF**, ms a frame | 3.4 | 3.2 | 5.6 |
| PNG frame, average bytes | 66,050 | 106,656 | 194,886 |
| GIF (15 fps, 480 px wide), ffmpeg palettegen: s / bytes | 0.21 / 119,261 | 0.22 / 120,056 | 0.39 / 120,923 |
| APNG (ffmpeg): s / bytes | 2.1 / 486,203 | 4.2 / 711,758 | 9.4 / 1,123,338 |
| MP4 (libx264 crf 20): s / bytes | 0.13 / 51,852 | 0.25 / 79,571 | 0.47 / 118,386 |

Load averages were 4-11 on 10 cores throughout (a shared, busy machine), so
the absolute numbers are noisy; the ratios are not.

**Findings.**

1. **Byte identity holds.** For every resolution, the serial, threaded and
   four-process renders give identical frame sets (one SHA-256 over all 60
   PNGs), and a frame rendered as its own document equals the same frame as
   page *k* of a chunk. The determinism argument of §4 is not hypothetical.
2. **The rasterizer is the whole cost.** The same chunks as PDF take 3-6 ms
   a frame (parse, cascade, layout of a 7-bar flex chart, display list,
   PDF), so PNG rasterisation is 98.9% (480p) to 99.6% (1080p) of a frame,
   scaling with pixel count times paint ops (§2.6). The engine is already
   video-fast; the rasterizer is not.
3. **`--threads` does nothing for PNG.** Page rasterisation is not an
   executor unit, so 8 threads equal serial; four processes give 3.0x
   (480p), 3.0x (720p), 4.0x (1080p).
4. **The pixel budget is per document and charged a full frame a paint
   op.** A 480p frame of this scene charges ~58 Mpx to `pixels-total`
   (measured by bisection: 1, 2, 4, 8 frames charge 58.2, 115.9, 231.2,
   462.4 Mpx -- linear, 141 frame-sized planes a frame); a **single 1080p
   frame (~270 Mpx) is refused at the default limit** (268,435,456), and
   chunks had to stay at 10 frames (480p/720p) or 5 (1080p) even with the
   limit at its i32 maximum. A video mode must charge a frame at a time.
5. **Awkward without engine support**: every animated value is a Python
   expression, not CSS (a 1:1 port of the timing model to a script is exactly
   what tier 1 makes unnecessary); an animated number has to be written into
   the text per frame; frames-as-pages needs the frame size twice (`@page`
   and the section) and `overflow: hidden` to stop a frame spilling onto the
   next page; and the content is copied N times into one document, which is
   where "one document, N evaluations" (§2.3) would save the parse and
   cascade.
6. **Encoding is cheap.** ffmpeg takes 0.1-0.5 s for 60 frames to GIF or MP4
   (APNG is slow only in ffmpeg's encoder). A 2 s 1080p clip is ~79 s of
   serial nome rendering today and 0.5 s of encoding; with bounded coverage
   (2.6 (1)) the ratio should move by an order of magnitude, an estimate the
   tier 0 work must measure.

## 4. Usefulness

**Where nome would beat browser capture.**

- **Determinism by construction.** HyperFrames gets repeatable frames on one
  OS with one Chrome build and BeginFrame control; Remotion on a pinned
  Chrome. nome's frame would be the same bytes on Go, Rust, Java, .NET and
  Wasm, on any OS, every run (§3 checked serial, threaded, process-parallel
  and one-document-a-frame renders give identical PNGs). That makes golden
  tests of video templates possible: a frame is a fixture.
- **No browser, no clock to fight.** No virtual-time hacks, no readiness
  heuristics, no `delayRender`; resources resolve before layout as today.
  Embeddable in a server, a JVM batch job, a .NET service or a browser tab
  (Wasm) with no Chrome download and no per-worker browser process.
- **Server-side scale.** Frames are independent given `t`; a frame is a
  small process (20 MB binary, no GPU) or a parallel-for unit. Data-driven
  batches (10,000 personalised clips) are the generator work (BG3) plus a
  time axis.
- **Fonts and text.** Bundled, deterministic fonts and nome's own shaper and
  hyphenation: the frame text is the PDF text, the same everywhere. A
  report's chart and its video teaser come from one template.
- **Print and video from one source.** The same document renders a PDF
  (base values or a chosen `time`) and a clip -- unusual and genuinely
  useful for reports, certificates, invoices with an animated summary.

**Where it would lose.**

- **No script.** Anything whose motion is computed by JavaScript (GSAP
  timelines, D3 transitions, Three.js, canvas, Lottie players, React state)
  is out, and that is most of what HyperFrames and Remotion users write
  today. nome's answer is CSS animations plus precomputed data (generators
  produce the frame-independent DOM; CSS moves it). That is a real
  restriction on expressiveness: physics, procedural motion and per-frame
  data need a script or a pre-pass that writes keyframes.
- **Ecosystem.** Remotion and HyperFrames have editors, templates, cloud
  renderers, AI-agent skills. nome would have a spec-shaped feature and a CLI.
- **Raw speed today.** §3: ~0.3 s a 480p frame and ~1.2 s a 1080p frame
  single-process, where a warmed headless browser typically captures a
  simple 1080p frame in tens of milliseconds (not measured here). The engine side (~3-5 ms a frame) is
  already competitive; the rasterizer is not (§2.6), so tier 1 needs the
  bounded-coverage fix to be usable at 1080p.
- **Video features are not layout features.** Colour grading, motion blur,
  3D, particle effects, chroma key, audio mixing, frame-accurate editing --
  an NLE's or ffmpeg's job. nome would compose *layouts* over media, not
  edit media.

**Realistic use cases**, most useful first:

1. **Animated GIF/APNG/WebP from HTML+CSS** -- status badges, email-safe
   animated banners, README demos, chart reveals, product cards. Small,
   self-contained, tier 1, and a capability no deterministic library offers.
2. **Data-driven social/marketing clips** -- the PoC's shape: a branded
   template, a dataset, a 5-15 s clip per row; charts that grow, numbers that
   count up, lower thirds, end cards. Generators (BG3) make it batchable.
3. **Title cards, lower thirds and overlays** rendered as transparent PNG
   sequences or ProRes 4444 for an editor to composite -- broadcast and
   YouTube graphics from HTML templates, where determinism and fonts matter.
4. **Slide-to-video** -- a paged deck (each `@page` a slide) rendered as
   timed scenes with per-slide animation and a voice-over track in the
   manifest. Natural for nome's paged model.
5. **Report teasers** -- a PDF report's charts animated for a social post
   from the same source.

Less realistic: long-form edited video, anything interactive, anything
whose motion is script, live streaming.

## 5. Effort tiers

Sizes in the ROADMAP's XS-XL scale; each tier is usable on its own and the
later tiers depend on the earlier ones. The `animation-*` longhands and the
`animation` shorthand already parse (`kin/shorthand.kin`, D550) and
`@property` registration exists; `@keyframes` rules and every evaluator are
new.

| Tier | Contents | Size |
|---|---|---|
| **0. Raster for frames** (prerequisite, worth doing anyway) | bounded-coverage clears and composites in `kin/rasterdl.kin`; page rasterisation as executor units; `pixels-total` charged a page | M |
| **1. CSS animations at time t; GIF/APNG** | `time`/`fps` settings; `@keyframes` parsed and cascaded (keyframe-specific cascade, `!important` ignored, per css-animations-1); the timing model (delay, duration, iterations, direction, fill, `animation-composition`); easing (`linear()`, `cubic-bezier()`, `steps()`); interpolation by animation type for a first property set (opacity, transform lists, colours in their interpolation space, lengths/percentages/`calc()`, numbers, registered custom properties); a frames API on every host and Wasm (`renderFrames(doc, t0, fps, n)` or a frame iterator) and the CLI's `--frames`; kin APNG and GIF (fixed quantiser/ditherer) writers; conformance against WPT `css/css-animations` rows evaluated at fixed times | L (about 6-10 D rows) |
| **2. Scenes, manifest, encoder** | an OTIO-subset manifest (tracks, clips with rational in/out, gaps, crossfade/wipe transitions, scene-document clips); duration rules; frame composition of transitions in kin; the CLI piping raw frames to `exec:["ffmpeg", ...]`; an encoder port on the libraries (WebCodecs in the Wasm/JS guide) | M-L |
| **3. Media inputs** | the frame provider port on every host; `<video>` media time from declared timing; poster and absent fallbacks; stock providers (a stills directory; an `exec:` ffmpeg extractor in the CLI); images as clips | M |
| **4. Audio and extras** | audio pass-through (manifest tracks, `<audio>` start times as render metadata) to the encoder -- S; WebVTT/IMSC captions burned in -- M; named timeline points -- S; SVG SMIL on the render timeline -- M-L; paint-only incremental frames and static-layer caching -- L | S to L each |

A credible "quick GIF" release is tier 0 + tier 1: roughly an L track of
its own, comparable to BG1-BG3. Video with scenes and media is tiers 2-3 on
top, another L. Audio as pass-through is small; audio processing is never.

## 6. Recommendation and owner questions

**Recommendation.** Treat it as a post-0.1.0 exploratory track (proposed
name VT, "video and time"), not a release item. If pursued, do it in order:
tier 0 first because it pays off for PNG output regardless; then tier 1,
which is the smallest thing that is genuinely new -- byte-identical
GIF/APNG from standard HTML+CSS animations, on every host and in the
browser via Wasm, with no browser and no clock. Decide on tiers 2-3 after
tier 1 has users. Keep the model: **CSS `@keyframes` against a render
timeline inside a scene; a small OTIO-subset manifest across scenes; media
through a frame provider port; audio and encoding outside nome.** Do not put
the editorial timeline in HTML.

**Owner questions.**

1. Is the target "animated images" (tier 1, GIF/APNG/WebP) or "video" (tiers
   2-3, MP4 with media and audio)? They differ by an L of work.
2. Opt-in rule: is a `time` setting the only switch that applies
   `animation-*`, or should a document be able to declare itself a scene
   (e.g. a `<meta name="nome-duration">` or an at-rule) so the CLI picks a
   duration and fps without flags?
3. Manifest format: an OTIO subset (interchange with real editors) or a
   nome-native JSON/EDN shape (simpler, ours)? Recommendation: OTIO subset.
4. Is an external encoder via `exec:` acceptable as the CLI's MP4 path
   (ffmpeg is LGPL/GPL and not shipped by nome; it would be a user-installed
   tool like the generator programs), plus an encoder port in the libraries?
5. GIF quantiser: fixed algorithm in kin for byte identity (slower, ours) --
   or allow a host-provided quantiser where identity is not required?
6. How much of WPT `css-animations` to claim: the timing model and
   interpolation of the first property set, or all animatable properties
   (every property's animation type in the generated property table)?
7. SVG SMIL on the same timeline: in scope for the SVG priority, or later?
8. Should a page-progress timeline (animation by page number in print) be
   considered separately -- is there a print use for it?
