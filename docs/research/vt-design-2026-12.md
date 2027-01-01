# VT design: a morph timeline, media, frames and encoders (2026-12-31)

**Status: DESIGN, branch `vt`.** Follows the D1710 spike
([html-video-spike-2026-12.md](html-video-spike-2026-12.md)), the owner's
input and decisions of 2026-12-22 (ROADMAP, "VT -- HTML to video") and the
owner's request of 2026-12-31: a **morph timeline** that changes the page as
time passes, media play/pause by morphing standard attributes or by side
commands, and formats an editor can be built on (random access, a frame at
any time, a drawable timeline). Owner guidance of the same day: **reuse the
interfaces and patterns already in place** -- §1 lists every VT need against
the interface it reuses.

Decisions are numbered VT-1, VT-2, ... and collected in §11. Nothing here is
engine code; the draft contract is [SPEC-VT.md](../../SPEC-VT.md).

## 0. The model in one paragraph

A **scene** is a base HTML document plus a **timeline**: a JSON list of
**cues**, each `(time, target selector, operation)`. The document at time
`t` is a pure function of `(base, timeline, t)`: start from the base, apply
every cue event with time `<= t` in a defined order, then evaluate the CSS
animations and transitions those changes started -- each started at its
cue's time -- against a **render timeline** whose current time is `t`
(Web Animations' timing model, the wall clock replaced by an input). A
`<video>`'s picture and an `<audio>`'s place in the output are likewise
functions of the cue history (§4). A frame is page 1 of that document
projected onto a frame-sized medium and rasterised by the existing PNG path.
A video is frames at `start + i/fps` handed, with an audio segment list, to
an **encoder** port; GIF and APNG encoders are kin. nome decodes no media,
mixes no audio and reads no clock.

```json
{
  "nome-timeline": 1,
  "fps": 30,
  "size": "1280x720",
  "duration": "6s",
  "marks": { "chart": "1.5s", "outro": "5s" },
  "lanes": [
    { "id": "titles", "label": "Titles" },
    { "id": "media", "label": "Media" }
  ],
  "cues": [
    { "id": "title", "at": "0s", "dur": "2.5s", "lane": "titles",
      "target": "#stage", "op": "insert", "template": "#title-card" },
    { "id": "bars", "at": "chart", "target": ".bar", "op": "class", "add": ["grow"] },
    { "id": "total", "at": "chart+0.8s", "target": "#total", "op": "text", "text": "1,284" },
    { "id": "clip", "at": "2s", "dur": "3s", "lane": "media",
      "target": "#broll", "op": "play" },
    { "id": "lower", "at": "2.5s", "lane": "titles", "target": "#stage", "op": "insert",
      "html": "<x-lower-third name=\"Ada Lovelace\" role=\"Analyst\"></x-lower-third>" },
    { "id": "out", "at": "outro", "target": "body", "op": "class", "add": ["outro"] }
  ]
}
```

At 1.5 s the bars gain `grow`, so a `.bar.grow { animation: rise 600ms
ease-out both }` rule starts its animation at 1.5 s; the title card, inserted
at 0 s, plays its entry animation (or `@starting-style` transition) from 0 s
and is removed at 2.5 s; `#broll` plays from 2 s to 5 s, its media time
running 0..3 s; the lower third is a custom element expanded by stage 0 as
any other.

## 1. Reused interfaces

Every VT need, the interface or pattern it reuses, and what that interface
must gain. A **new** interface is justified in one line.

| VT need | Reuses | Extension needed |
| --- | --- | --- |
| Fetching the timeline file, external templates, video and audio bytes | the `Resource` port, scheme-dispatched resolvers (SPEC §5.2, §5.3: `config.resolver("file", ...)`, `--root`, `--allow-host`, the eight rules) | none to the port; media URLs are ordinary URLs and are charged to the existing resource byte grants (§5.5). The CLI's `file` resolver already streams; a host `Blob` may be file-backed, so a 2 GB clip is not copied |
| Decoding video pictures | the **raster backend port's shape** (SPEC "The raster port", docs/raster-backend.md: `name`, `capabilities`, one call a unit, premultiplied RGBA8 rows top to bottom, a failure refuses with a named diagnostic, `notice`) | **new port `MediaDecoder`** (`name`, `capabilities`, `probe(blob)`, `frame(blob, media_time, w, h)`): nome must not decode video (owner decision) and no existing port answers "picture at media time"; it receives the `Blob` the `Resource` port loaded, never a URL |
| Pictures before a frame exists (`poster`) and absent media | the replaced-element rules for `video` (SPEC §2.2, D1564/D1565: poster fetched as an `img`'s `src`, 300x150 with no natural size, `width`/`height` mapped) | the poster rule extended by HTML's "show poster flag" (§4.3) |
| Encoding video | the raster port's shape again, and the **sink** pattern of `emitTo`/`renderTo` (SPEC §8, BG1a) | **new port `Encoder`** (`name`, `begin(header)`, `frame(...)`, `finish()`, writing to the caller's writer): the owner's encoder seam; no existing port consumes a frame sequence |
| GIF, APNG writers | kin's `nome.deflate`, `nome.gif` (decoder; its LZW tables), the PNG writer (SPEC §5.2: compression in kin for §7) | two kin encoders installed as built-in `Encoder`s; the APNG writer reuses the PNG chunk writer |
| Frame pixels | the existing PNG page path: `rr-render`, the kin raster backend, `raster-dpi`, premultiplied RGBA8, `pixels-total` a page (D1713, D1714) | expose a page's RGBA buffer before PNG encoding (an internal split of the existing path) |
| Frames in parallel | the executor's windows over PNG pages (`raster-each`, a window of 16, D1714; SPEC §6) | the window's units become frames; merge in index order (PP0's contract unchanged) |
| Frame size and page model | the medium's page geometry as the default under `@page` (SPEC §2.2, D959) | a frame medium: page = `size`, margins 0; the document's `@page` still wins, by the existing rule |
| Inserted custom elements, generator output | stage 0 expansion, expanders and generators (SPEC §2.0, §2.0.5), the `Provider` port | inserted subtrees are expanded like any element; memo key adds the cue and match (§3.6) |
| Parsing inserted HTML | the HTML fragment parser with declarative shadow roots allowed (SPEC §2.0.1 "Expansion output must be parsed with declarative shadow roots allowed") | none |
| Selectors | the cascade's selector matcher (`nome.cascade`) | match against a document arena that the morph mutates (§3.4) |
| Inline style edits | the `style` attribute's declaration parser (`nome.cssparse`) | a deterministic re-serialiser for set/remove of one declaration |
| Single-frame render on every host, Wasm and pod | the existing **settings** plumbing (`config.setting(name, value)`, `--setting`, kin-owned validation, `setting-refused`) | new settings `time`, `fps`, `frame-size`; the in-document timeline (§5) makes `render(source, medium)` produce frame `t` with no new API |
| Diagnostics, errors | errors-not-panics (SPEC §8 "A library never panics", D1484): six kinds, `name: sentence` from `nome.diag`; the projection's warnings | VT names (`vt-...`) in `nome.diag`; a timeline diagnostic also carries a JSON pointer and line/column (§6.5) |
| Limits | §5.5's limits table generated from kin, `pixels-total` a page, `stage-ms` | one new limit `frames` (frames a render may produce); a frame is charged as a page |
| CLI | the one parser (`host/cli/src/main.rs`), format inferred from `-o` (D2007), `--setting`, `--threads`, the `exec:["PROGRAM","ARG",...]` argv rule of `--generator` (BG3b, `rows.rs::parse_spec`), subcommands like `nome resources` | `--timeline`, `--at`, `--fps`, `--size`, `--range`, `--encoder`, `--decoder`; extensions `.gif`/`.apng`/video containers in D2007's table; a `nome timeline check|fmt|summary` subcommand |
| JSON | the CLI's host-side `Json` (rows.rs) is not shared by the libraries | **new kin module `nome.json`**: the timeline is parsed on every host and in Wasm and its diagnostics (with positions) must be byte-identical, so the parser is kin's, as every other input parser is |
| Time arithmetic | the fixed-point discipline of §7 (64 units a pixel, no host floats) | **new kin `nome.vtime`**: exact rationals for times (29.97 fps is `30000/1001`); one line: no existing type is exact for frame times |
| Animation and transition evaluation | `animation-*`/`transition-*` longhands and shorthands already parse (`kin/shorthand.kin`, D550); `@property` registration exists; the property table (`kin/scripts/properties.py`) | `@keyframes`, `@starting-style`, the timing model, interpolation: the spike's tier 1, new evaluators over existing tables; the property table gains each property's animation type and a `paint-only` bit |
| API surface parity | `bb embedders` + `host/api-differences.txt` (SPEC §8.1) | the `Scene` surface (§6) listed there so a missing accessor in one host is a gate failure |

**As built in VT1** (each new surface's one line):

| VT1 surface | Reuses | New, and why |
| --- | --- | --- |
| `Engine.scene(source, timeline?)` | the engine's config, settings, resolvers and compile path (`compileHTML` → stage 0 → resolve → project → emit), unchanged | `Scene`: a document whose tree changes between renders is new state no existing type holds |
| `Scene.render_frame(t, settings)` / `render_frames(times, settings, each)` | ordinary setting names (`output-format`, `output-scale`, `raster-dpi`, ...) through `config.setting`, the PNG/SVG/PDF emitters, the Packs callback shape (`each` answers true to cancel) | none beyond the two methods |
| `Time` | nome.vtime's text form | a value type: a host float cannot carry `1001/30000 s` exactly |
| `Diagnostic` | `nome.diag`'s `name: message` and its kinds; the refusal is a `refused`/`config` error like any other | a record with cue, RFC 6901 pointer, line and column, which the existing `name: message` string has no room for |
| scene medium | media-query evaluation (`md-fill`), settings kinds | one settings kind `sk-scene` (VT-23), set only by a scene |
| CLI `--timeline`/`--at`/`--size`, `nome timeline check|fmt` | the one CLI parser, D2007's `-o` inference (.png/.svg/.pdf), the subcommand pattern of `nome resources` | none |

Not reused, on purpose: the spike's OTIO-subset manifest is not an input
format (VT-12); `--frame` is taken (the generator frame file), so the single
time flag is `--at`.

## 2. Timeline format

### 2.1 Document

A timeline is one JSON object (RFC 8259, UTF-8, no comments; VT-3):

| key | type | meaning |
| --- | --- | --- |
| `nome-timeline` | `1` | format version; required, first in canonical form |
| `fps` | number or `"N/D"` | default frame rate (`30`, `"30000/1001"`); needed for `f` times and sequences; CLI `--fps` overrides |
| `size` | `"WxH"` (CSS px) | default frame size; CLI `--size` overrides; absent: the document's `@page` size |
| `duration` | time | the scene's length; absent: the latest cue event or span end (VT-9) |
| `marks` | object name → time | named times (`"chart": "1.5s"`); a mark may not reference a mark |
| `lanes` | array of `{id, label?, meta?}` | display grouping for editors; no semantics |
| `cues` | array of cue | the morph list |
| `meta` | object | preserved verbatim, never read by nome (editor state) |

Unknown top-level or cue keys are errors (`vt-key-unknown`): typos caught
early serve agents better than leniency (VT-3).

### 2.2 Times

A time is a string: `"2.5s"`, `"250ms"`, `"75f"` (frames at the timeline's
`fps`; `vt-fps-required` without one), a mark name, or a mark with an
offset (`"chart+0.8s"`, `"outro-200ms"`). Decimal numbers are read exactly
into a rational (`nome.vtime`, i64 numerator and denominator, reduced;
`vt-time-range` past ±2^40 s or a denominator past 2^31). Negative resolved
times are errors. A frame index `i` of a sequence at `fps = N/D` starting at
`s` has time `s + i*D/N`, exact. (VT-4)

No syncbase times (`"intro.end"`): a cue cannot reference another cue's
time, so the time graph has no edges and no cycles (SMIL's lesson, spike
§1.1). Marks give agents and editors the one level of naming they need.

### 2.3 Cues

    { "id": "lower", "at": "2.5s", "dur": "3s", "lane": "titles",
      "target": "#stage", "op": "insert", "html": "...", "note": "...", "meta": {} }

| key | required | meaning |
| --- | --- | --- |
| `id` | in canonical form | stable identity, `[a-z0-9][a-z0-9-]*`, unique (`vt-cue-id-duplicate`); `nome timeline fmt` assigns missing ones (§6.6) |
| `at` | yes | start time |
| `dur` | no | makes the cue a **span** (§2.5) |
| `lane` | no | a declared lane id (`vt-lane-unknown`) |
| `target` | yes | a selector string, or `{"cue": ID, "select"?: SELECTOR}` (§3.4) |
| `op` | yes | one of the operations below |
| op parameters | per op | below |
| `note` | no | free text for humans, preserved |
| `meta` | no | preserved verbatim |

### 2.4 Operations

| `op` | parameters | effect on each target element |
| --- | --- | --- |
| `insert` | exactly one source: `html` (markup), `template` (`"#id"` of a `<template>` in the base document, or `"url#id"` of one in another document, loaded through `Resource`); `position`: `append` (default), `prepend`, `before`, `after` | parses the source as a fragment in the target's context (HTML fragment parsing, declarative shadow roots allowed) or clones the template's content, and inserts it; the new nodes **belong to the cue** |
| `replace` | as `insert`, no `position` | inserts the source `before` the target, then removes the target |
| `remove` | -- | detaches the target and its subtree |
| `attr` | `set`: object name → string or `null` (remove) | sets/removes content attributes in key order |
| `class` | `add`, `remove`, `toggle`: arrays of class names (a string is read as one) | `classList` semantics, applied add, remove, toggle |
| `style` | `set`: object property → value or `null`; `important` optional array | sets or removes declarations in the `style` attribute; custom properties (`--hue`) are properties here |
| `text` | `text`: string | replaces the target's children with one text node |
| `play`, `pause` | -- | media commands (§4) |
| `seek` | `to`: time (media time) | media command |
| `rate` | `rate`: number, `> 0`, at most 3 decimals | media command (`playbackRate`) |
| `volume` | `volume`: number in [0, 1], at most 3 decimals | media command (`volume`) |

"Generator output" is reached by inserting the generator's custom element
(`"html": "<x-rows src=...>"`): stage 0 expands it with the registered
generator, so there is no third source kind (VT-7). Template parameters are
custom-element attributes for the same reason.

### 2.5 Spans

A cue with `dur` is a **span**: its start event applies the op at `at`, and
an end event at `at + dur` **undoes exactly what the start changed, on the
nodes it changed, that are still connected** (VT-8):

| op | end event |
| --- | --- |
| `insert` | removes the cue's own nodes that are still connected |
| `class` | removes the classes the start added, adds back those it removed, re-toggles what it toggled -- only the ones whose state the start actually changed |
| `attr`, `style` | restores each name's value captured just before the start (absent stays absent) |
| `text` | restores the children the start removed (the same nodes, identity kept) |
| `play` | `pause` |

Spans of `remove`, `replace`, `pause`, `seek`, `rate`, `volume` are errors
(`vt-span-op`): they have no single obvious inverse. If another cue changes
the same attribute, property or class on the same node inside a span, the
end still restores the captured value and the validator warns
(`vt-span-overlap`). A span is visible for `t` in `[at, at + dur)`:
half-open, so back-to-back clips never share a frame.

## 3. Morph semantics

### 3.1 Events and their order

The timeline compiles to an **event list**. Each cue gives a start event;
each span also an end event. Events are ordered by (VT-5):

1. resolved time, ascending;
2. at equal time, **end events before start events** (a clip ending at 3 s
   is gone before the one starting at 3 s arrives);
3. end events among themselves in **reverse** order of their starts (undo
   nests like a stack);
4. start events among themselves in **file order** (array index in `cues`).

File order is part of the meaning, so canonical form sorts cues by resolved
`at` with a **stable** sort (§6.6): equal-time cues keep their relative
order, and a canonical file applies top to bottom.

The events with time `<= t` that share one time form an **event group**;
the state at `t` is the base after every group `<= t`, applied in order.

### 3.2 Base document and time zero

The base document is expanded and resolved once. It behaves as if inserted
at time 0: its elements' animations start at 0 and `@starting-style`
applies to them at 0, as it does to a browser's first style update. A render
without a `time` setting (and without the `Scene` API) is the base document
exactly as today: no morph, no animation, print unchanged (VT-2).

### 3.3 Applying a cue

For a start event: resolve the target against the current (morphed) tree,
giving elements in tree order with duplicates removed; apply the op to each.
For an end event: act on the node set the start recorded, never a fresh
match.

### 3.4 Targets

- **A selector string** is a selector list matched like `querySelectorAll`
  on the morphed document at the moment the event applies, including nodes
  earlier events in the same group inserted. Light-tree only: it does not
  pierce shadow roots (the outer-selector rule of §2.0.5).
- **`{"cue": "lower"}`** names the roots that cue inserted and that are still
  connected; **`{"cue": "lower", "select": ".name"}`** matches the selector
  inside those roots (`:scope` is each root). This is how a later cue
  addresses inserted content without ids, and without nome stamping
  attributes into the author's tree (VT-6). A `cue` reference must name an
  insert or replace cue with an earlier event (`vt-cue-ref`).
- **No match** is not fatal: the event is a no-op and the render's warnings
  carry `vt-target-missing: cue lower at 2.5s matched nothing (#stage)`. A
  cue may say `"optional": true` to silence it. `nome timeline check
  --strict` and the `strict-timeline` setting make it a refusal (VT-10).
- **Wrong kind** (a media command on a non-media element, a `text` on a void
  element): skipped for that element, `vt-target-kind` warning.

### 3.5 Node identity

Every node has a stable identity for caching, the editor and diagnostics
(VT-6): a base node is `b<n>` (its pre-order index in the expanded base);
an inserted node is `<cue id>.<match k>.<n>` (the k-th target the cue
matched, the n-th node of the inserted fragment in pre-order). Identities
are never reused: a removed node's identity is gone, and a span's end
reattaching `text` children reattaches the same identities.

### 3.6 Expansion of inserted nodes

An inserted subtree is expanded by stage 0 exactly as the base was (the
expansion context of §2.0.2 is the insertion point's). Expansion is a pure
function of (source, config, context), so its result is memoised by (cue
id, match k, context digest) and reused by every frame and every random
access. Resources named by inserted content are resolved up front: before
frame 0 the scene scans every `html` and `template` source and resolves
the union with the base's (§2.1's resolve phase, unchanged), so every
frame's document is resolved and `resolve-required` never fires
mid-sequence. Expanders that name resources late go through §2.0.3's
continuation as today.

### 3.7 Animation start times

At each event group at time `T`, the cascade (without animations) is
recomputed for the morphed document and compared with the previous group's
(VT-13):

- **CSS animations**: for each element, an `animation-name` entry that is
  new (css-animations-1's matching by name and position in the list)
  starts an animation with **start time `T`**; an entry that persists keeps
  its start time; one that disappears is cancelled. An element inserted at
  `T` starts all its animations at `T`. `animation-play-state` changes at
  `T` set or clear the animation's hold time at `T` (Web Animations' pause),
  so pause/resume via a class is exact.
- **CSS transitions**: for each element connected before and after the
  group, the before-change style is its computed style at `T` just before
  the group (animations and running transitions evaluated at `T`) and the
  after-change style is after it; css-transitions-1/2 then start, cancel,
  reverse (with the reversing shortening factor) or complete transitions
  with start time `T`, `transition-behavior: allow-discrete` included.
- **`@starting-style`**: an element with no previous style at `T` (inserted
  at `T`, or leaving `display: none` at `T`) uses its starting style as the
  before-change style, so entry transitions start at `T`.
- `animation-*` and `transition-*` are read from the **group cascade only**:
  nothing between groups can change them (they are not animatable), so the
  set of running animations and transitions is constant between groups and
  known from the event list alone.

At time `t` each running animation and transition is evaluated with Web
Animations' timing model (local time `t - start`, delay, end delay,
iterations, direction, fill, easing) against the render timeline, and
composited (`animation-composition`) over the group cascade. Progress is a
rational converted once to fixed point (2^-30); interpolation is in the
existing fixed-point units, so frames are byte-identical on every host.

Removing an element cancels its animations and transitions immediately
(as the web does): the removed box is simply gone from that group on, with
no exit (VT-142). An exit is a class cue (an exit `animation`, or a
`transition` to the exit values, or `display: none` with
`transition-behavior: allow-discrete`) followed by a `remove` (or a span
end) once it has run; `nome timeline check --html` notes each `remove`
cue of a group that ended a running animation or transition early
(`vt-exit-cut`, info).

## 4. Media

### 4.1 Standard attributes first

`<video>` and `<audio>` are driven by their standard content attributes
wherever HTML gives one, by side commands otherwise (VT-14):

| HTML handle | how a timeline uses it |
| --- | --- |
| `src` (and `<source>` children) | set by `attr` or present at insertion; a change runs HTML's load algorithm: position 0 (or the media fragment's start), paused unless `autoplay`, show-poster flag set |
| `#t=a,b` media fragment on `src` | start position `a`; playback pauses at `b` (Media Fragments URI 1.0, temporal dimension) -- the standard in/out point |
| `autoplay` | present when the element is connected or loads: playback starts at that event's time. Adding `autoplay` later does nothing, as in HTML |
| `loop` | read live, as HTML reads it at the end of the media |
| `muted` | **live**: a cue setting or removing `muted` also sets the `muted` IDL state (nome has no script to set it, so the attribute is its only declarative handle); HTML reads the content attribute only at load |
| `poster` | as today; shown while the show-poster flag is set |
| `preload`, `controls`, `playsinline`, `crossorigin` | no effect on frames (`controls` draws nothing: no UI in a frame) |
| `currentTime`, `paused`, `playbackRate`, `volume` | IDL-only: the side commands `seek`, `play`/`pause`, `rate`, `volume` |

### 4.2 The media clock

*As built in VT6: SPEC-VT §4 and VT-180..VT-193 (the port is `open` a session, `frame` at a media time and size, `close`; `probe` became the session's `info`).*

Each media element carries a playback record updated only at events:
`(playing, anchor T0, position M0, rate, volume, muted, loop)`. At time `t`
its media position is

    m(t) = M0 + rate * (t - T0)        if playing
    m(t) = M0                          if paused

with `loop` wrapping modulo the media's duration, and without `loop`
playback reaching the end (or a fragment's end) **pauses there and is
ended** -- the event is synthesised at the exact rational time
`T0 + (end - M0)/rate`. Every `play`, `pause`, `seek`, `rate`, `src` or
`loop` change re-anchors (`T0 = T`, `M0 = m(T)`). The duration comes from
`MediaDecoder.probe` (§4.4); with no decoder, media has no duration, never
ends and never wraps (`vt-media-duration` warning if `loop` is used). So a
media element's position is a pure function of the event list, and random
access computes it in O(events of that element).

### 4.3 Pictures

*As built in VT6: SPEC-VT §4 and VT-180..VT-193 (the port is `open` a session, `frame` at a media time and size, `close`; `probe` became the session's `info`).*

A `<video>` at frame time `t` shows (HTML's rules, determinism added):

1. the poster, while the show-poster flag is set (load until the first
   `play` or `seek`), when it has one;
2. otherwise `MediaDecoder.frame(blob, m(t), w, h)` -- the decoder's frame
   with the greatest presentation time `<= m(t)` (decoder contract);
3. otherwise the poster, then the empty 300x150 replaced box: the existing
   missing-picture fallback.

The picture is a replaced image like any other `img` for layout and paint
(`object-fit`, filters, transforms apply). `w, h` is the used content box in
device pixels, a hint the decoder may ignore; nome scales what it receives.
Requests are memoised by `(url, m)` per render.

### 4.4 The `MediaDecoder` port

*As built in VT6: SPEC-VT §4 and VT-180..VT-193 (the port is `open` a session, `frame` at a media time and size, `close`; `probe` became the session's `info`).*

Shaped like the raster backend (docs/raster-backend.md):

| part | meaning |
| --- | --- |
| `name` | for diagnostics |
| `capabilities` | words (`video`, `audio-probe`); unknown ones ignored |
| `probe(blob, url)` | `{duration (rational), width, height, has_audio}` or absent |
| `frame(blob, url, media_time, w, h)` | `w' * h' * 4` premultiplied RGBA8 bytes and their size, or absent; an error fails the render with `media-decoder-failed` |
| `notice(sentence)` | optional |

`blob` is what the `Resource` port returned for the URL (nome resolved it,
under the embedder's resolver policy); `url` is for the decoder's own cache.
Absent decoder: posters only. The CLI offers `--decoder exec:[...]`
(argv-only, BG3b's rule) with a stock ffmpeg recipe (`--decoder ffmpeg`)
that extracts the requested frame; Wasm users supply WebCodecs. Frame
identity across hosts holds when the decoder is deterministic; the stock
decoders say whether they are (VT-15).

### 4.5 Audio: a segment list, nome mixes nothing

*As built in VT7: SPEC-VT §4 and §5, VT-200..VT-213 (segments carry the
source, muted state and sample indices; the plan goes to the encoder's
`open` as `StreamInfo.Audio`, with bytes only for an encoder that takes
audio; 48 kHz stereo; canonical JSON from `nome.vtaudio`).*

nome produces no samples (VT-16). Every media element with audio
(`probe.has_audio`, or every `<audio>`) contributes **segments**: maximal
intervals in which it is connected, playing, unmuted, with constant
rate and volume. Each segment is

    { "url": ..., "node": "b12", "start": "2s", "end": "5s",
      "in": "0s", "rate": "1", "gain": "0.8" }

(`start`/`end` timeline time, `in` media time at `start`, all exact; loops
are split at wrap points). The list, plus each URL's `Blob`, goes to the
encoder's `begin`; the encoder (ffmpeg's `atrim`/`adelay`/`atempo`/`volume`/
`amix`, WebAudio's `OfflineAudioContext`) mixes. Background music is an
`<audio autoplay>` in the base document; a voice-over is an inserted
`<audio>`. No ramps in v1: a fade is a sequence of `volume` cues; a `dur`
ramp on `volume` is a later extension (§9).

## 5. Where the timeline lives

**Canonical: a separate JSON file** (`*.timeline.json`), passed to the
`Scene` API or `--timeline`. **Convenience: in the document**, as

    <script type="application/nome-timeline+json"> {...} </script>

or `<script type="application/nome-timeline+json" src="intro.timeline.json">`
(fetched through `Resource`). Same JSON either way, so moving between them
is a copy (VT-11). Why:

- **Editor round-trip**: an editor rewrites a JSON file it owns and never
  re-serialises the author's HTML (nome's HTML serialiser normalises, which
  would churn a hand-written document). For an inline script, the editor
  replaces only the script's text range.
- **Agents**: one JSON file is the easiest thing to generate and diff; one
  HTML file with an inline timeline is the easiest thing to hand over
  ("a GIF in one file") and makes the existing single-frame `render()` path
  work on every host, Wasm and the pod with only a `time` setting.
- **Precedence**: an explicit timeline wins over an in-document one, with
  a `vt-timeline-shadowed` warning. Two in-document timelines are an error.
  `<script>` is never executed (§4: nome runs no script); nome reads this
  one type as data, as browsers do for `application/ld+json`, and a browser
  preview ignores it.

**The OTIO-subset manifest is not an input** (VT-12). The morph timeline
subsumes it inside and across scenes: a clip is a span `insert` on a lane,
a cut is a span end plus a start at the same time, a crossfade is two
overlapping spans with entry/exit animations on `opacity`, a scene from
another file is `"template": "scenes/intro.html#main"`, a video clip is a
`<video>` with a `#t=` fragment and a `play` span, audio is `<audio>`. One
evaluator, one diagnostics path, one editor model. OTIO stays useful as
interchange: `nome timeline summary --format otio` exports the summary's
lanes as OTIO tracks (§10, VT8), import is not planned.

## 6. Editor-facing surface

### 6.1 Random access

`render_frame(t)` never renders `0..t`. It:

1. takes the nearest **checkpoint** at or before `t` (a snapshot of the
   morphed document arena, the group cascade's animation/transition sets
   and the media records; one is kept every 16 event groups and at every
   group a sequence passes);
2. applies the remaining event groups `<= t` (DOM edits plus one cascade a
   group, §3.7);
3. evaluates animations, transitions and media at `t`, then projects and
   rasterises one page.

Cost: O(event groups `<= t`) cascades on a cold scene, O(16) with
checkpoints, plus one frame. No layout or raster runs for skipped groups.

### 6.2 Sequential stepping

`frames(range, fps)` keeps a live state and applies event groups as frame
times pass them, so a sequence costs one cascade per group plus one
evaluation per frame (§7 for what a frame re-uses). Executor windows (§8.3)
start from checkpoints.

### 6.3 API (every host, same shape; Rust spelling)

    engine.scene(source, timeline: Option<&str>) -> Scene     expand + resolve once
    scene.diagnostics() -> Vec<Diagnostic>                    §6.5
    scene.canonical() -> String                               §6.6
    scene.summary() -> String (JSON)                          §6.4
    scene.state_at(t) -> Document                             the morphed document (for inspection, or a PDF of frame t)
    scene.render_frame(t, format) -> bytes                    png | svg | pdf
    scene.frames(range, fps) -> FrameIter                     Frame { index, time, rgba, width, height, repeat_of }
    scene.encode(range, fps, encoder, writer)                 Encoder port, sink pattern
    scene.audio(range) -> Vec<AudioSegment>                   §4.5
    scene.thumbnails(times, max_width) -> Vec<bytes>          PNG at a reduced raster-dpi
    scene.node_origin(node_id) -> { cue?, inserted_at?, removed_at? }

Times are `Time` values (`Time::parse("2.5s")`, `Time::frames(i, fps)`), so
an editor never round-trips through floats. Errors are values (D1484): Go
`(…, error)`, Rust `Result`, Java/C# `NomeException`, Wasm rejects; kinds
and names from `nome.diag`. `bb embedders` checks the surface on all hosts.

### 6.4 `summary()`: what a timeline UI draws

```json
{
  "duration": "6s", "fps": "30", "size": "1280x720",
  "marks": [ { "name": "chart", "time": "1.5s" } ],
  "lanes": [ { "id": "titles", "label": "Titles", "kind": "cues" },
             { "id": "media:b12", "label": "video#broll", "kind": "media" },
             { "id": "audio", "label": "Audio", "kind": "audio" } ],
  "cues": [ { "id": "title", "lane": "titles", "op": "insert", "start": "0s", "end": "2.5s",
              "target": "#stage", "matched": 1, "loc": { "line": 13, "col": 7, "pointer": "/cues/0" } } ],
  "media": [ { "node": "b12", "lane": "media:b12", "url": "broll.mp4",
               "segments": [ { "start": "2s", "end": "5s", "in": "0s", "rate": "1", "playing": true } ] } ],
  "audio": [ ...§4.5 segments... ],
  "animations": [ { "node": "title.0.3", "name": "slide-in", "start": "0s", "end": "0.6s",
                    "iterations": "1", "cue": "title", "keyframes": ["0s", "0.3s", "0.6s"] } ],
  "transitions": [ { "node": "b7", "property": "opacity", "start": "5s", "end": "5.4s", "cue": "out" } ],
  "diagnostics": [ ... ]
}
```

Everything a lane view needs is here: spans and points per lane, media
clips with their in-points, animation and transition bars with keyframe
ticks (first iteration; `"end": null` for infinite), marks, and which cue
caused what. Cues without a `lane` go to a lane per op family (`morph`,
`media`). Computing it walks the event list with the §3.7 cascades and no
layout. An infinite animation does not extend `duration`.

### 6.5 Diagnostics

`{ name, severity: error|warning|info, message, cue?, pointer, line, col }`.
`pointer` is the RFC 6901 JSON pointer (`/cues/3/at`); `line`/`col` are
1-based, columns in code points, from `nome.json`'s positions; for an
in-document timeline, positions are the HTML source's (the script text's
offset added). Errors refuse the scene (kind `refused`, name `vt-...`);
warnings go to the projection's warnings as today. Messages are kin's, so
every host prints the same sentence.

### 6.6 Canonical serialisation

`scene.canonical()` and `nome timeline fmt` write: keys in a fixed order
(top level: `nome-timeline`, `fps`, `size`, `duration`, `marks`, `lanes`,
`cues`, `meta`; cue: `id`, `at`, `dur`, `lane`, `optional`, `target`, `op`,
op parameters in table order, `note`, `meta`; inside `meta`, keys sorted);
cues stably sorted by resolved `at`; times keep the author's form (unit and
mark reference) with numbers normalised (`"1.50s"` → `"1.5s"`, `"0.5s"`
stays `"0.5s"`); class lists as arrays; two-space indent, one cue per
object block, LF, trailing newline. Missing ids are filled with the lowest
unused `<op>-<n>`. Gates: `fmt` is idempotent and `parse(fmt(x))` has the
same event list as `parse(x)` (§10). An editor that writes through
`canonical()` never produces churn beyond its own edit.

### 6.7 Edits

A changed timeline is a new `Scene`, but the expanded base, the template
memo (§3.6) and all checkpoints before the earliest changed event time are
reused when the base document is unchanged (`engine.scene_edit(scene,
timeline)`), so scrubbing after an edit near the end is cheap.

## 7. Output

### 7.1 Frames are pages

A frame is page 1 of the morphed document projected onto a **frame
medium**: page size = the timeline's `size` (or `--size`), margins 0,
`raster-dpi` 96 so CSS px are pixels; the document's `@page` rules apply
over it by D959's existing rule (so a document's own `@page { size }`
wins, and the validator warns if it disagrees with `size`:
`vt-size-conflict`). Media queries see the medium as today (type `print`;
VT-17). Content that fragments past page 1 is not shown, with
`vt-frame-overflow` once per scene. PNG frames are 8-bit sRGB RGBA, with
the transparent canvas: a frame without a background is transparent, which
is what overlay/lower-third output wants.

### 7.2 The `Encoder` port

As built in VT5 (VT-160; Go spelling, the other hosts alike):

| part | meaning |
| --- | --- |
| `Name()` | for diagnostics (`encoder-failed: the \`NAME\` encoder failed: ...`) |
| `Capabilities()` | `{Formats, Alpha, Audio}`: the frame formats it takes, preferred first (`rgba8` premultiplied, `rgba8-straight`; VT-55's record names), whether it keeps alpha (an encoder without it gets `vt-alpha-dropped` once a scene when a frame has transparency) and whether it takes sound (VT7, VT-205: without it, `vt-audio-dropped` once a scene when the plan has sound) |
| `Open(StreamInfo, w)` | `{Width, Height, Fps "N/D", Start, Duration, Frames, Pictures, DPI, Format, Audio}` (Audio the sequence's audio plan, VT-204, with each source's bytes when the encoder takes audio) and the caller's writer; answers a session |
| `session.Frame(Picture)` | `{Index, Span, Time, Width, Height, Pixels, Damage}` in index order, one call at a time: a **picture** is a run of `Span` identical consecutive frames (the event group and animation fingerprint say so before any raster, §8.2), which is what `repeat_of` was; `Damage` the regions changed since the previous picture, nil when unknown |
| `session.Finish()` | flushes; answers the bytes written; any error fails with `encoder-failed` |
| `session.Notice(s)` | optional: one sentence about the stream |

`Scene.Frames(seq, settings, each)` is the same walk with a callback;
`Scene.Encode(seq, settings, enc, w)` requires an encoder (a library never
picks one: `vt-encoder-required`). A sequence is `{Range "A..B", Fps}` with
either end of the range optional (the whole scene by default) and the rate
the timeline's, else 30. Frames are at `start + i*D/N` exactly, every one
before the end (VT-160). Pictures are drawn in windows of
`clamp(frame-window-bytes / frame bytes, 1, 16)` (VT-75) and handed over as
each window completes; a slow encoder holds the render back, and nothing
is buffered past a window. A callback may call its own scene (VT-175).

Built-ins in kin: **`gif`** (median-cut palette per frame in integer
arithmetic, Bayer 8x8 ordered dithering -- stable across frames, so deltas
stay small and nothing shimmers; changed-rectangle deltas with a transparent
index; 1-bit alpha at 50%; delays in centiseconds rounded on cumulative time
so 30 fps does not drift) and **`apng`** (`acTL`/`fcTL`/`fdAT` around the
existing PNG writer and deflater; exact `N/D` delays; full alpha;
changed-rectangle frames). Both are byte-identical on every host and in
Wasm. The library default with no encoder is none: `encode` needs one; the
CLI picks the built-in from the extension (owner question 2). A third
built-in, **`png`**, writes one PNG datastream a frame (a picture of `Span`
frames is written `Span` times), which the CLI cuts into a file a frame.

As built (VT-161, VT-162): the GIF's palette is median cut in integer
arithmetic over a 5-bit histogram, at most 255 colours plus the
transparent index (256 with none), one local table a picture; the 8x8 Bayer
dither's amplitude is the palette's mean box side, so a picture of few
colours is not dithered at all; a picture is the bounding box of what
changed, unchanged pixels the transparent index, and a pixel that turns
transparent disposes the previous picture's rectangle to the background.
The APNG's canvas is the previous frame (dispose none); a picture is the
changed rectangle, blend OVER (unchanged pixels written transparent, which
deflates better) when every changed pixel is opaque, else SOURCE. Sizes on
the fixtures: `seq-encode` (240x160, 24 frames of gradients and a fading
translucent circle) GIF 161,846 B, APNG 96,853 B, PNG sequence 117,242 B;
`seq-hold` (160x90, 25 frames in 3 pictures) GIF 1,797 B, APNG 2,389 B.

### 7.3 CLI

The existing render command gains the flags; no new top-level verb (VT-18):

    nome in.html --at 3.2s -o frame.png                  one frame (PNG, SVG or PDF by D2007)
    nome in.html --timeline t.json --at 3.2s -o f.pdf    the document at 3.2 s, printable
    nome in.html --timeline t.json -o out.gif            whole scene, built-in GIF
    nome in.html --timeline t.json -o out.apng --fps 25 --size 600x400
    nome in.html --timeline t.json -o frames.png         a PNG a frame: frames-1.png ... (the existing page naming)
    nome in.html --timeline t.json -o frames/%05d.png    a PNG a frame: frames/00001.png ... (printf-style, from 1)
    nome in.html --timeline t.json -o out.mp4 --fps 30 --size 1920x1080 --encoder ffmpeg
    nome in.html --timeline t.json -o out.webm --encoder 'exec:["ffmpeg","-f","rawvideo","-pix_fmt","rgba","-s","{width}x{height}","-framerate","{fps}","-i","-","{output}"]'
    nome in.html --timeline t.json -o out.mov --encoder 'exec:["my-mixer","--plan","{audio}","{output}"]'
    nome in.html --timeline t.json --range 2s..4s -o part.gif --threads 8
    nome timeline check t.json [--html in.html] [--strict]
    nome timeline check t.json --html in.html --json [--root DIR] [--decoder ffmpeg] [--range A..B] [--fps N/D]   diagnostics and the audio plan (VT-211)
    nome timeline fmt t.json [-w]
    nome timeline summary t.json --html in.html [--format json|otio]

- D2007's extension table grows: `.gif`, `.apng` select the built-ins;
  `.mp4`, `.webm`, `.mov`, `.mkv` require `--encoder` (`vt-encoder-required`
  otherwise); `--format` still wins.
- `--encoder exec:[...]` follows `--generator`'s argv-only rule, plus
  placeholders `{width} {height} {fps} {frames} {output} {audio}`; the
  program reads straight-alpha RGBA frames on standard input. As built in
  VT5 (VT-167): standard input is `frames` frames of exactly `width *
  height * 4` bytes, back to back, no header (a picture of `Span` frames is
  written `Span` times), which is ffmpeg's `-f rawvideo -pix_fmt rgba -s
  {width}x{height} -r {fps} -i -`; with `{output}` in its argv the program
  writes the file itself, else its standard output is the file. The file
  is written as `OUTPUT.part` and renamed when the program exits 0; a
  program that fails is `encoder-failed` and leaves no file. As built in
  VT7 (VT-207): `{audio}` is the path of the audio plan's `plan.json`, in a
  temporary directory beside every source under the plan's `file` names,
  removed when the program exits; an argv without it takes no audio.
- `--quality thumbnail|draft|preview|review|master` picks the preset;
  `--output-scale S` is `--size`'s rational spelling (VT-165). `--encoder
  ffmpeg` (or `exec:` with one bare program named ffmpeg) is the CLI's stock
  recipe (VT-208..VT-210): codec by extension and preset, BT.709 tv, exact
  `N/D`, audio mixed in samples from the plan's sources.
- `--at` without `--timeline` uses the in-document timeline (or none:
  animations of the base at `t`). `--at` is the `time` setting; `--setting
  time=3.2s` is the same thing.
- `--threads` frames in parallel; `--limit frames=N` bounds a render.

## 8. Determinism, caching, speed

### 8.1 What is pure

The frame at `t` is a function of (base source, config, timeline, `t`,
the decoder's answers). Time is rational, animation progress fixed-point,
interpolation in layout units; the event order is total (§3.1); expansion
and resources are resolved before frame 0; the decoder's answers are
memoised per render, so a non-deterministic decoder affects only its own
pixels. Thread count changes no byte.

### 8.2 What is cached between frames

| level | key | reused while |
| --- | --- | --- |
| expanded base, resolved resources, template memo | the scene | always |
| morphed document + group cascade (no animations) | event group index | `t` is inside the group |
| layout (box tree, fragments) | group + the values of layout-affecting animated properties at `t` | no animated layout property changes value |
| display list | the above + paint-only animated values | paint values unchanged |
| encoded frame | the frame fingerprint (group, every animated value, every picture's identity) | identical: the frame is a `repeat_of` |

The property table's new `paint-only` bit (`transform`, `opacity`, colours,
`filter`, `clip-path`, `mask`, `background-position`, SVG paint, the
registered custom properties that feed only those -- decided per use site by
the cascade, conservatively layout-affecting otherwise) decides the second
row: when every animation running in a group touches only paint-only
properties, layout runs once a group and each frame rebuilds only the
display list with the overlay (VT-19). Static holds -- the commonest stretch
of a motion graphic -- cost a fingerprint and no raster at all.

### 8.3 Speed

RQ9 already made the raster bounded (D1713: 1080p chart frame 1,315 → 440 ms
serial) and executor-parallel (D1714: 108 ms a frame at 8 threads). Frames
reuse D1714's windows: a window of 16 consecutive frames is one unit,
stepping incrementally inside the window from a checkpoint, merged in index
order. The engine side is ~3-6 ms a frame (spike §3). Targets for the vt
branch, measured with `bb bench-doc`-style runs on the spike's scene: 720p
at 8 threads >= 20 frames a second; paint-only stretches >= 2x a full
frame; static holds ~0 raster.

## 9. Deferred, deliberately

`volume`/`rate` ramps over a `dur`; `"isolate": true` inserts (another
document's head styles in a declarative shadow root); animated `<img>`
GIF/APNG/WebP on the render timeline (decoders are already kin's); WebVTT
captions as a cue source; SVG SMIL on the render timeline; named marks
usable from CSS (`animation-delay: mark(chart)`); hit testing
(`scene.hit(t, x, y)`); animated WebP output; OTIO import.

## 10. Phased plan for branch `vt`

Each slice is a vertical cut that lands with its gates green on all four
hosts (and Wasm where it has a surface). Golden frames are PNG fixtures
under `test/vt/` checked **byte-identical across Go, Rust, Java and C#**
by a new `bb vt` task (each fixture: base HTML, timeline, a list of times
and their expected PNG SHA-256s, plus diagnostics' expected text); every
kin change also runs `bb limits` (memory: gate selection), raster/dlbuild
changes `bb identity`, property-table changes `bb ua`; new settings
reach `bb settings`, new public surface `bb embedders`/`bb api-diff`, and
Wasm surface `bb wasm`.

| # | slice | contents | gates | size |
| --- | --- | --- | --- | --- |
| VT1 (**done**, branch `vt1`) | **Morph + one frame** | `nome.json` (positions), `nome.vtime`, timeline parse/validate/canonical, events and ordering, ops `insert` (html, local template) / `remove` / `replace` / `attr` / `class` / `style` / `text`, targets incl. `{cue}`, node identity, `time`/`frame-size` settings, in-document script, `Scene` with `state_at`/`render_frame`/`diagnostics`/`canonical` on 4 hosts, CLI `--timeline --at --size`, `nome timeline check|fmt`; base animations NOT evaluated yet | `bb vt` goldens (one frame each of ~12 morph fixtures), diagnostics text identical on 4 hosts, `fmt` idempotence + event-list equality over every fixture, `bb embedders`, `bb limits`, `bb cli` additions | M |
| VT2 (**done**, branch `vt2`) | **Spans and loads** | `dur`, end events and undo rules (`marks`, `lanes` landed in VT1, VT-32), `vt-span-op`/`vt-span-dur`/`vt-span-overlap`, in-document `src` and external `template: url#id` via `Resource`, `vt-frame-overflow`, the JavaScript SDK's `Scene` | goldens at span edges (`at`, `at+dur-1f`, `at+dur`) with frame-equality pairs (`same`), overlap and tie fixtures, a span ending across a checkpoint and across batches, `src`/URL-template fixtures and their failures; event-order laws; every fixture through the Wasm SDK equal to expect.txt (`bb wasm`) | S |
| VT3 (**done**, branch `vt3`) | **CSS animations at t** | `@keyframes` parse/cascade (keyframe cascade, `!important` ignored), timing model, easing (`linear()`, `cubic-bezier()`, `steps()`, keywords), interpolation for the first property set (opacity, transform lists, colours, lengths/percentages/`calc()`, numbers, registered custom properties), `animation-composition`, start times from §3.7 (base at 0, cue times), play-state holds | goldens at fixed times; a WPT `css/css-animations` subset evaluated at fixed times (scope: owner question 4 default); `bb ua` for the property table's animation types | L |
| VT4 (**done**, branch `vt4`) | **Transitions + `@starting-style`** | group cascades before/after, css-transitions-1/2 start/cancel/reverse, `transition-behavior`, `@starting-style` | goldens of class-triggered and entry transitions, reversal mid-flight; WPT `css-transitions` subset | M |
| VT5 (**done**, branches `vt5`, `vt5b`) | **Sequences, GIF, APNG** | `frames(range, fps)`, checkpoints, executor windows (Go contiguous, Rust strided chains, VT-172), frame fingerprints/`repeat_of`, the `Encoder` port on 4 hosts + Wasm + C ABI/C++/Dart/pod (VT-171), vello-gpu's texture fallback (VT-174), kin `gif` and `apng` writers, `frames` limit, CLI `.gif`/`.apng`/PNG sequence, `--fps --range --threads` | GIF/APNG bytes identical on 4 hosts and Wasm; serial = `--threads 8` bytes; decode-back check (frames of the GIF equal quantised goldens); bench numbers recorded | M-L |
| VT6 (**done**, branch `vt6`) | **Media pictures** | `MediaDecoder` port on 4 hosts + Wasm, media clock (§4.2), standard attributes, `play/pause/seek/rate/volume`, `#t=` fragments, poster flag, CLI `--decoder exec:...` and stock ffmpeg recipe; a test decoder that synthesises numbered frames from the media time (deterministic, no codec) | goldens using the test decoder; media-time table checked exactly (rationals) for loops, ends, rate changes | M |
| VT7 (**done**, branch `vt7`) | **Audio list + exec encoder** | §4.5 segments, `scene.audio`, `begin` audio header, CLI `--encoder exec:[...]` placeholders and `exec:ffmpeg` recipe with the audio filter graph | segment lists identical on 4 hosts; a CLI smoke test (skipped without ffmpeg) that the MP4 has the expected frame count and audio duration | M |
| VT8 | **Editor surface** | `summary()` (lanes, cues, media, animations with keyframe ticks, transitions, marks), `thumbnails`, `node_origin`, `scene_edit` checkpoint reuse, `nome timeline summary [--format otio]` (the editor itself is out of scope, VT-36: the surface is the API only, no deck scrubber card) | summary JSON identical on 4 hosts over every fixture; random-access frame == sequential frame at the same `t` (every fixture, several `t`) | M |
| VT9 | **Paint-only fast path** | `paint-only` bit, layout reuse within a group, display-list overlay | `bb identity` + `bb vt`: fast path bytes == full path bytes over every fixture (a check setting forces the full path); bench | L |

VT1 is the smallest useful slice: an agent can already write a base
document and a timeline and get golden frames at any time. VT1-VT5 give the
"quick GIF" product; VT6-VT7 production video; VT8 the editor; VT9 speed.
A mutation-style check accompanies each gate (memory: mutation-testing
norm): every golden fixture must fail when its timeline's decisive cue is
deleted.

**Production quality** (owner, 2026-12-31) adds slices VT-P0 (rates,
timecode, scale; S), VT-P1a (deep Q24 raster, 16-bit frames, dither; L),
VT-P1b (wide gamut, input colour management; M), VT-P2 (motion blur; M),
VT-P3 (HDR PQ/HLG; M), VT-P4 (resampling, aa levels, jitter gate; M), VT-P5
(bands, streaming bounds, batch latency, `bb bench-vt`; M) and VT-P6
(profiles, ffmpeg recipes, `bb vt-deliver`; M), plus small amendments to
VT5-VT9 (frame format record in the seams from their first version, quality
presets, `output-scale`), and decisions VT-50..VT-81: see
[vt-production-2026-12.md](vt-production-2026-12.md) §13-§14.

## 11. Decisions

- **VT-1 Morph timeline is the VT model.** Base document + cue list +
  render timeline; state at `t` is a pure function. (Owner request.)
- **VT-2 Opt-in by time.** Without a `time` setting or the `Scene` API a
  render is today's, even with an in-document timeline. Print never moves.
- **VT-3 JSON, strict.** RFC 8259, unknown keys are errors, `note`/`meta`
  for free text. Agents and editors both handle JSON; strictness catches
  agent typos.
- **VT-4 Exact rational time**, strings with `s`/`ms`/`f`/marks; fixed
  point only at animation progress.
- **VT-5 Event order**: time, ends before starts, ends LIFO, starts in file
  order; canonical form sorts stably so file order stays meaningful.
- **VT-6 Identity without stamping**: `{cue}` targets and pre-order node
  ids; nome never writes marker attributes into the tree.
- **VT-7 Two sources** (`html`, `template`); generators and parameters are
  custom elements through stage 0.
- **VT-8 Spans undo exactly what they did**; no spans for ops without one
  inverse.
- **VT-9 Duration** explicit, else the last event; infinite animations do
  not extend it.
- **VT-10 Missing target is a warning**, `optional` silences, `--strict` /
  `strict-timeline` refuses.
- **VT-11 Canonical file, optional inline script**, same JSON; explicit
  wins.
- **VT-12 No OTIO input**; the morph timeline subsumes scenes and clips;
  OTIO export from the summary later.
- **VT-13 Animation start times are cue times**, read from per-group
  cascades; `animation-*`/`transition-*` only change at groups.
- **VT-14 Media: standard attributes where HTML has them** (`src`, `#t=`,
  `autoplay` at connection/load, `loop` live, `muted` live as a declared
  deviation), side commands for IDL-only state.
- **VT-15 `MediaDecoder` port**, raster-port-shaped, fed `Blob`s from
  `Resource`; no decoder means posters.
- **VT-16 nome mixes nothing**: audio is a segment list for the encoder.
- **VT-17 Frame medium** = page 1 at `size`, margins 0, 96 dpi; `@page`
  still wins (D959); media type stays `print` (superseded by VT-23: `screen`).
- **VT-18 Extend the existing CLI command** (D2007 inference, `exec:` argv
  rule) rather than a `nome video` verb; `nome timeline` for tooling.
- **VT-19 Paint-only frames skip layout**, decided by a property-table bit;
  equivalence with the full path is gated.
- **VT-20 GIF quantiser**: per-frame median cut + ordered dithering in kin,
  for identity and stable deltas (answers the spike's question 5).

### VT1's decisions (VT-21 .. VT-49 belong to VT1 and its follow-ups)

- **VT-21 Range.** A time is `|t| <= 2^30 s` with a reduced denominator
  `<= 2^30`; a rate's terms are `<= 2^20`. Past them `vt-time-range`, never
  a wrapped integer.
- **VT-22 The morph runs on the compiled tree**, after the HTML tree is built
  and before stage 0, so inserted custom elements expand as base ones do and
  nothing after stage 0 knows a timeline exists.
- **VT-23 The scene medium** (owner, 2026-12-31, superseding VT-17's `print`):
  a frame evaluates media queries as `screen` with `update: fast` and a vendor
  feature `(-nome-video)` that is true only in a scene and false (known, not
  unknown) everywhere else, whatever the extensions flag. It is a settings
  kind (`sk-scene`, 15) that only a scene sets; `md-fill` reads it. No time
  setting is today's print render, byte for byte (the inventory gate).
- **VT-24 Rates follow VT-50**: an integer, `N/D`, the NTSC aliases (29.97 →
  `30000/1001`, with `vt-fps-alias` info), other decimals exactly; canonical
  form writes `N/D`.
- **VT-25 An exact time form `N/Ds`** (`1001/30000s`), so every frame time has
  a text; canonical form uses it only when the reduced denominator has a
  prime other than 2 and 5, else the shortest decimal.
- **VT-26 Frame settings are setting names.** `render_frame(t, settings)` takes
  the same name/value pairs as `config.setting`, per call; the default
  output is PNG; `output-scale` (a rational or `WxH` of the same aspect)
  scales only the raster (layout stays at `size`). VT1 accepts scales whose
  raster dpi is whole (96 × scale in 1..2400); rational dpi is VT-71's.
  Presets and `frame-format` slot into the same map (VT-70+).
- **VT-27 One kin walk, three calls** (`vt-prepare`, `vt-due`, `vt-apply`):
  the host keeps the live tree, applies only the cue groups between
  consecutive times, keeps a checkpoint every 16 groups and the live state
  across batches; a batch sorts and dedups, renders its first requested time
  first (VT-76), then the rest in time order; two times with the same due
  count share one frame. `render_frame` is the one-element batch.
- **VT-28 A scene with errors is still made** and reports them through
  `diagnostics()`; every render refuses with the first error. Editors read
  every problem at once; a render never starts on a broken timeline.
- **VT-29 Warnings are the scene's.** The creation walk applies every event
  once and collects every warning (a missing target, a missing template);
  a frame adds none of its own, so a warning never depends on which time was
  asked first.
- **VT-30 `time` takes `s`/`ms`/`N/Ds` only.** `f` needs an fps and a mark
  needs a timeline, and a setting has neither in hand when it is read.
- **VT-31 Not yet, by name**: media commands (VT6) and CSS animation timing
  (VT3) refuse with `vt-not-yet` rather than half-working (spans, `src` and
  URL templates arrived with VT2).
- **VT-32 `marks` and `lanes` landed in VT1** (validated, canonicalised;
  marks resolve in times), as they cost little and the format is fixed.
- **VT-33 `:scope` in a cue select is the cue's root**; the select matches
  inside each still-connected inserted root (strict descendants plus
  `:scope`), as `querySelectorAll` would from that root.
- **VT-34 In-document positions** are found by locating the script's text in
  the source, so its diagnostics carry the document's line and column.
- **VT-35 Frame size**: the timeline's `size` wins over `frame-size`, which
  wins over 1920x1080. A frame is page 1 for PNG/SVG; a PDF frame is the
  whole file. `vt-frame-overflow` (content past page 1): VT-46.
- **VT-36 The editor is out of scope** (owner): the surface is the API. VT8
  drops its Wasm scrubber card.
- **VT-37 The CLI extends the one command** (owner; VT-18): `--timeline`,
  `--at`, `--size` and D2007's `-o`; libraries require an encoder for video.
- **VT-38 No shims** (owner, 2026-12-31): seams change cleanly and in-tree
  callers move with them; Rust's `batch`/`next_frame` iterator is the only
  host-specific surface, because the Wasm C ABI cannot take a callback
  (listed in `host/api-differences.txt`).

### VT2's decisions

- **VT-39 Event codes.** Cue `c`'s start is event `c`, its end `-1-c`;
  `tl-events` orders them by time, ends before starts at one time, ends in
  reverse start rank, starts in file order (VT-5). The host walk, `vt-due`
  and the group ends all read that one list.
- **VT-40 `dur` is a positive plain length**: `s`, `ms`, `f` (with `fps`)
  or `N/Ds`; a mark or a mark offset is not a duration and `0` or a
  negative is refused, both `vt-span-dur`. Canonical form writes `dur`
  right after `at`.
- **VT-41 What an end undoes** is recorded at the start, in an undo log the
  walk carries with its arenas (and copies into checkpoints): for `attr`
  and `style` each name's previous presence and value; for `class` only the
  tokens the start actually added or removed; for `text` each element's
  previous children; for `insert` its roots. An end restores on nodes still
  connected and never touches what its start did not change.
- **VT-42 Overlap is a warning, not a merge.** A cue that changes a name
  (attribute, property, class token, or an element's children) that an open
  span also changed, on the same element, warns `vt-span-overlap` once per
  cue; the span's end still restores what the span found. Last-writer
  bookkeeping would make an end's effect depend on unrelated cues.
- **VT-43 Loads before the scene.** The timeline script's `src` and the
  documents `template: "url#id"` names are listed by kin (`vt-wants`),
  fetched by the host through its resolvers (the `Resource` port, against
  the document's base: `<base href>` over the config's), handed back as a
  load table (`vt-load-put`), and asked again until nothing new is wanted:
  a `src` timeline may name templates. A failed `src` refuses the scene
  (`vt-timeline-load`, naming the outcome); a failed template document is
  `vt-template-missing` at `/cues/N/template`. The `time` setting's
  one-shot morph loads the same way.
- **VT-44 An external template's document is parsed into the scene's
  arenas** (one parse per URL) and its `<template>` cloned like a local
  one; URLs inside it resolve against the scene document, as `importNode`
  leaves them. A `src` timeline's diagnostics carry its own file's
  positions.
- **VT-45 Wasm loads in rounds.** The module's resolvers defer; the SDK
  makes a load key, asks for the scene, supplies what was wanted through
  the engine's resolvers (all at once, as `resolve` does), and asks again.
  The scene keeps the key: a frame that wants something (a bundled face,
  an image) answers -4, the SDK supplies it, and the same frame is made
  again. The `time` setting's morph cannot defer in Wasm: its loads must
  already be supplied there (a deviation the SDK does not paper over).
- **VT-46 `vt-frame-overflow` is a frame fact**: the first PNG or SVG frame
  whose content runs past page 1 appends one warning, naming its time, to
  the scene's diagnostics (VT-29's warnings are the timeline's; this one
  depends on what was rendered, so it says which time showed it). A PDF
  frame keeps every page and never overflows.
- **VT-47 A scene's refusals are returned, never unwound.** Rust's `Time`
  and `Scene` return a refused timeline, a bad time and a bad output scale
  as `Err` without a panic, so the Wasm binding answers -2 and
  `nome_scene_error` instead of trapping; the JavaScript SDK throws them
  with `kind` and `code` and the module stays usable. Rust's `refusal()`
  (VT1's workaround) is gone. A malformed frame setting name is still the
  config's error, which traps in Wasm as every config error does.
- **VT-48 The JavaScript scene API is an async iterator first.**
  `scene.frames(times, settings, {signal})` yields `{frame, indices}` (each
  distinct frame once, with every requested index it answers); leaving the
  loop or aborting the signal drops the batch. `renderFrames(times,
  settings, each)` (each index, true cancels) and `renderFrame` are built
  on it; times are `nome.time(text)`/`nome.frameTime(i, fps)` or their text.
- **VT-49 `bb vt`'s `same` pairs** state which times must render the same
  frame (a span's start and its end against before and after), so a span
  that fails to undo fails the gate even when its golden is rewritten.

### VT3's decisions

- **VT-120 No float from text to value to text** (`nome.anum`). A CSS
  number is read once as an exact decimal; an easing's control points and
  a progress are fixed point at 2^30, an interpolated number is an integer
  at a millionth (the value layer's own `one`), and a time or an iteration
  count is an exact `nome.vtime` rational. Values are written back with at
  most six decimals, trailing zeros dropped.
- **VT-121 `cubic-bezier()` is solved by bisection** (`nome.easing`):
  thirty halvings find the greatest t with x(t) <= x, one answer with no
  tolerance a host's float could move; outside [0, 1] the ends' tangents
  extrapolate. `steps()` is css-easing-1's algorithm with the before flag,
  every jump term; `linear()` canonicalises its points as css-easing-2 says.
- **VT-122 Exact until progress** (`nome.animtime`). Phase, active time,
  current iteration and whether the iteration progress is exactly 0 or 1
  are decided on rationals; only the iteration's fraction is rounded, once.
  A product whose reduced terms leave the rational range is rounded to a
  denominator of 2^30, the one inexact step, deterministic like the rest.
  CSS animations have a linear effect easing, playback rate 1, no end delay
  and iteration start 0.
- **VT-123 Values animate as text** (`nome.interp`). The two endpoints'
  token streams are normalised by the property's animation type (transform
  lists padded with identities and raised to a common 2D primitive, shadow
  lists padded with transparent zero shadows, filter lists with initial
  values, positions and sizes to lists of the LCM length, basic shapes to
  their full forms, `translate`/`rotate`/`scale` to all their components)
  and walked in lockstep: numbers meet as micro-unit integers, mixed units
  as `calc(A * w + B * w)`, colours as `color-mix()` (sRGB for two legacy
  colours, else Oklab). A mismatched skeleton flips at 50%. The result is a
  declaration the cascade reads like any other, so units, `calc()`, colour
  spaces and relative lengths are the value layer's, not re-implemented.
  Transform lists whose functions do not pair are discrete, not decomposed
  into matrices (a later slice may add css-transforms-2's decomposition;
  VT4 did, VT-136).
- **VT-124 The animation origin is one rank.** Precedences are renumbered
  (normal UA 1, user 2, author 3; animation 4; important author 5, user 6,
  UA 7) and every animated declaration has `cc-animation-rank`: above every
  normal declaration of every origin, context and layer, below every
  important one. One block per element, stacked by `nome.animate`.
- **VT-125 Animation types come from the property table**
  (`kin/scripts/properties.py` → `prop-anim`): mdn/data's `animationType`
  mapped to nome's kinds, with named overrides for the kinds mdn/data does
  not type (transform, the individual transforms, shadows, positions,
  sizes, opacities, visibility). A registered custom property animates by
  its syntax, an unregistered one discretely.
- **VT-126 `@keyframes` rules are re-read from their tokens**
  (`nome.keyframes`): the sheet parser keeps nothing of a keyframes body,
  so the rule's prelude and blocks are read again, each block's
  declarations through `rb-style-attr` (shorthands expand, invalid ones
  drop, `!important` ones are ignored). Of rules with one name the higher
  origin, then the higher layer, then the later wins; a rule under a
  condition that does not apply is none; a keyframe selector out of
  [0%, 100%] drops its block. Names are compared as written (no escape
  decoding), and tree scope is not modelled: a shadow tree's `@keyframes`
  is global (still so after VT4, VT-141).
- **VT-127 The ledger** (`nome.animate`). After the normal cascade each
  element's `animation-*` values are its facts; a ledger of animations is
  folded per event group from the previous group's ledger and the group's
  facts at its cue time T (css-animations-1 4.1's matching from the end of
  the list; a paused animation holds its local time from T, a resumed one
  restarts at T less the hold). An element is keyed by its node index in
  the state's tree when the timeline tree held it, else by a hash of its
  path, so an inserted subtree's animations persist across groups. At
  render time t the values are one declaration block per element, handed
  back to a second cascade pass at the animation origin; so layout-changing
  properties re-lay out like any declaration. A document with no
  `@keyframes` rule cascades once, as before; a render with no `time`
  setting has no run at all, so print renders are unchanged. A ledger a
  frame needs and no frame has folded is built from documents cascaded for
  their facts only, in event order.
- **VT-128 Frames share by fingerprint.** `am-print` is every animation's
  phase, iteration and progress at t; two times of one state share a frame
  exactly when their fingerprints are equal. A state without animations
  shares as VT1 did.
- **VT-129 Individual transforms fold into `transform`.** When an element
  declares `translate`, `rotate` or `scale`, its used `transform` text is
  `translate(...) rotate(...) scale(...)` written in front of `transform`
  (css-transforms-2 6), so the paint code keeps reading one list.
- **VT-130 The WPT timing subset is laws, not frames.** Of
  web-animations/timing-model/animation-effects, the cases of
  current-iteration.html and simple-iteration-progress.html a CSS
  animation can state (iteration start 0, no end delay, rate 1, finite
  duration: 8 timing inputs, 18 time points, 36 assertions) and the first
  three cases of phases-and-states.html (9 time points) are ported to
  `kin/animtimetest.kin` with the files' expected values; the css-animations
  visual behaviours are `bb vt` fixtures (`anim-*`).
- **VT-131 The `time` setting starts animations as the scene would.** A
  document rendered with `time` whose text or timeline mentions
  `keyframes` builds the scene of its own unmorphed tree to fold ledgers;
  any other document's animations all start at 0. (The text sniff is gone
  since VT4, VT-139.)
- **VT-132 The playground's first-load budget is 17 MiB** (`tools/demo.py`):
  the animation modules put CI's stable-toolchain module at 16.22 MiB,
  over the 16 MiB VT2 left; the site's 25 MiB is unchanged.

### VT4's decisions

- **VT-133 Transitions fold like animations** (`nome.transit`). After an
  event group's normal cascade each box's `transition-*` values are its
  transition facts (a property's entry is the last list item naming it or
  `all`; a shorthand names its longhands; a zero combined duration names
  nothing unless a transition already runs there). The BEFORE-CHANGE value
  is read off a snapshot: the previous state's document expanded at the
  group's time T with the previous ledger's animations and transitions
  evaluated there (css-transitions-1 3), built once a group and dropped
  when its ledger is kept. The AFTER-CHANGE value is the group's cascade
  with the animations the before-change style had, at T (css-transitions-1
  3 takes the before-change style's `animation-*` values): an animation
  this group starts does not become a transition's end value. css-transitions-1 3's steps then run per
  property in the transitions' ledger beside the animations': start
  (values differ, transitionable, positive combined duration, not the end
  of a completed one), carry on (same end value), cancel (current value
  already the new one, or not transitionable), reverse (the new value is
  the running one's reversing-adjusted start: factor
  `|output x factor + 1 - factor|` clamped to [0, 1], the duration and a
  negative delay scaled by it) or start anew from the current value. A
  transition fills backwards through its delay (css-transitions-2 4). The
  ledger keys boxes as VT-127 does, with the pseudo-element beside the key.
- **VT-134 The transition origin is its own rank**, `cc-transition-rank`
  (precedence 8 of the renumbered scale): above every declaration of every
  origin, important ones included (css-cascade-5 6.1). A property that
  both transitions and animates shows the animation: CSS transitions sort
  below CSS animations in the effect stack (css-transitions-2 5,
  css-animations-2), so the transition's current value is the animation's
  underlying value (`am-blocks`' `tv`) and the animation's block replaces
  it; the property then gets no transition-origin block, and the
  transition keeps running underneath.
- **VT-135 `display` and `content-visibility` animate** (kinds 17, 18):
  between `none` (`hidden`) and another value the other value holds on
  (0, 1), so a box fades out before it leaves and is shown from the first
  frame of an entry (css-display-4 2.7, css-contain-2). They transition
  only under `transition-behavior: allow-discrete`. The `display` rows of
  a group fold first; a box its `display` transition keeps shown is not in
  a `display: none` subtree for the rest, and every other box inside one
  has its transitions cancelled and starts none.
- **VT-136 Unpaired transform lists interpolate as matrices**
  (css-transforms-2 10, css-transforms-1 20.3/20.4 2D): the common prefix
  function by function, the rest multiplied to one matrix a side,
  decomposed (translate, scale, angle, skew remainder) in fixed point with
  the trig table's `tg-atan2`, interpolated (the shorter way round, a
  flipped axis unflipped first) and written as `matrix(...)`. A remainder
  with a 3D function stays discrete.
- **VT-137 Sizes interpolate to keywords** (css-values-5 `interpolate-size`,
  `calc-size()`). `interpolate-size` is a new inherited property (kinds 19
  numeric-only, 20 allow-keywords, read off the box). Under allow-keywords
  a length or percentage against `auto`, `min-content`, `max-content`,
  `fit-content` or `stretch`, or against a `calc-size()`, writes
  `calc-size(B, (A) * w1 + (B') * w2)` with the keyword as `size`; two
  different keywords stay discrete. Layout resolves `calc-size()` by
  reusing D2059's size cells: a definite or `any` basis is evaluated as
  `calc()` with `size` the basis (or 0px); a keyword basis is evaluated
  linearly (E at size 0px and 1000px gives `a` and `b`, E = a x size + b,
  exact for E's linear grammar) against the box's own keyword size: the
  block size of a block or a paragraph (after its lines, D1240), and the
  inline size of an in-flow block as stretch-fit. A keyword basis in a
  shrink-to-fit, flex or grid inline axis, and a percentage inside E with
  a keyword basis, fall back to the basis alone.
- **VT-138 `@starting-style` is a condition mark** (`cd-mark` 3, not
  applying in the normal cascade; `cd-starting` applies exactly those). A
  nested `@starting-style` inside a style rule becomes a style rule with
  its parent's selector, so both forms are one kind of rule. A box with no
  before-change value (inserted at T, or shown from `display: none` at T)
  gets one from a second cascade with the starting rules applying
  (css-transitions-2 3.1), run only when a group has such a box and the
  sheets a starting rule.
- **VT-139 Whether a document animates is read from its parsed sheets**
  (`kf-rules`, `tr-sheet-any`, `cd-any-starting`, the style attributes
  included) or its previous state's ledgers, not from a `keyframes` text
  sniff; the `time` setting builds the scene whenever the document has a
  timeline and folds every group's ledger up to t.
- **VT-140 Pseudo-elements animate and transition.** `::before`, `::after`
  and `::marker` read their facts from their own cascades (`am-cv`); their
  blocks go back to the second pass with the pseudo-element code
  (`cw-animated` `want`), so a generated box's width or a marker's colour
  moves like an element's.
- **VT-141 Transition and animation shorthands fill omitted longhands.** A
  comma-separated `transition` or `animation` whose items set different
  longhands (`opacity 1s linear, display 1s allow-discrete`) expands each
  missing longhand of an item to its initial value, from a lexicon of
  initial words appended to `nome.shorthand`'s syntax text (D608), instead
  of dropping the declaration (D549's limitation). Tree-scoped `@keyframes`
  names (css-scoping-1) are not modelled: not cheap (the keyframe cascade
  is per document, and a name would have to be resolved against the
  animating element's tree scope); a shadow tree's rule stays global.
- **VT-142 A `remove` ends what runs** (§3.7). The removed box's
  animations and transitions are dropped with it at T; `tr-cuts` counts
  the previous ledger's effects still active at T on a box the group's
  document no longer has, and each `remove` cue of such a group gets one
  `vt-exit-cut` info line, said once a group, when a frame or `state_at`
  folds that group; `nome timeline check --html` walks every group (one
  `state_at` at the end of time) so it says them all. The recommended exit
  pattern is SPEC-VT 3.5's.
- **VT-143 The WPT transitions subset is laws** (`kin/transittest.kin`, 28
  assertions): the before-change value, no transition without one (the
  `starting-style` tests' premise), the reversing shortening factor
  including a reversal of a reversal, starting anew mid-run, carrying on,
  cancellation, completed transitions, zero, negative- and positive-delay
  durations (a transition fills backwards through its delay),
  and `allow-discrete` for discrete and `display` pairs, worked from the
  steps of css-transitions-1 3 and css-transitions-2 as the WPT
  `css/css-transitions` files (`before-change-style*`,
  `transition-reversing*`, `transitioncancel*`, `starting-style*`,
  `transition-behavior*`) state them. The visual behaviours are `bb vt`
  fixtures (`trans-*`, `anim-unpaired`, `anim-pseudo`).

### VT5's decisions (VT-160 .. VT-179; VT-133 .. VT-159 are VT4's)

- **VT-160 A sequence is exact frame times, pictures and one Encoder port.**
  `nome.vtseq` plans a sequence once for every host and the JavaScript SDK:
  frame `i` is at `start + i*D/N`, every frame before the range's end, the
  count found by halving under the `frames` limit with every comparison
  exact. Consecutive frames with the same event count and the same
  animation fingerprint (`AmSame` over the precomputed ledgers) are one
  **picture** with a `Span`; an encoder is given pictures, so a static hold
  costs one raster and one encoder call. The port is `Name`,
  `Capabilities {Formats, Alpha}`, `Open(StreamInfo, writer) -> session`,
  `Frame(Picture)`, `Finish() -> bytes`, optional `Notice`; every failure
  is `encoder-failed`, returned and never a panic (D1484).
- **VT-161 The GIF writer** (`nome.gifenc`): median cut in integer
  arithmetic, a local table a picture, an 8x8 Bayer dither scaled by the
  palette's mean box side (a flat picture is not dithered), 1-bit alpha at
  128, the changed bounding box with unchanged pixels transparent, a
  transparent-turning pixel disposing to the background, LZW as giflib
  writes it (a clear first, a clear when the table reaches 4095). A wait
  past 65535 cs is split over 1x1 keep images; above 100 fps a picture's
  rounded wait may be 0 cs, which players treat as their own minimum.
- **VT-162 The APNG and PNG-sequence writers** (`nome.apngenc`) reuse
  `nome.png`'s writer and deflater: dispose none, the changed rectangle
  (at least 1x1), blend OVER when every changed pixel is opaque (unchanged
  pixels written transparent) else SOURCE. The `png` built-in writes a PNG
  datastream a frame, the same bytes `render_frame` writes for that time.
- **VT-163 Delays are rounded on the exact clock, never frame by frame.**
  A picture of frames `[i, i+k)` waits `round(100 t(i+k)) - round(100 t(i))`
  centiseconds in a GIF, so 23.976 fps is 4, 4, 5, 4, ... and 24,000 frames
  are 100,100 cs exactly; an APNG delay is `k*D/N` reduced when both fit in
  16 bits, else milliseconds, centiseconds or seconds on the same
  cumulative rule. `kin/vtseqtest.kin` states the laws against `j*D/N`.
- **VT-164 A sequence frame is a raw frame through the raster port's
  history.** A raster render inside a chain the host installed
  (`frame-history-take` answers 1) makes page 1's pixels with no PNG, and
  no setting value reaches that mode: magic `NRF1`, width, height, pages, the drawn regions (-1:
  all), then premultiplied RGBA8 rows. Each frame is the next frame of a
  chain: the host installs a `FrameHistory` (surface id, frame id, the
  previous display list's cells) and the two new port externs
  `frame-history-take`/`frame-history-keep` move it in and out of the
  raster route, so the built-in redraws only the changed regions (VT-105)
  and reports them as the picture's `Damage`. A window is split into
  `min(window, workers)` contiguous chains, each with its own history kept
  across windows; a chain's first picture after the first has no damage.
  The bytes are the same at every chain count (`bb vt` at NOME_THREADS=4).
  Rust's chains are strided instead (VT-172).
- **VT-165 Presets scale the raster only.** With `quality` set and neither
  `output-scale` nor `raster-dpi`, a host sets `raster-dpi` to
  `vs-preset-dpi`: `draft` 48 (half), `thumbnail` the whole dpi that fits
  320 px (never enlarging), `preview`/`review`/`master` 96. Layout, cascade
  and timeline see the authored size (VT-70).
- **VT-166 Two limits:** `frames` (default 1,000,000 a sequence, refused
  before a frame is made) and `frame-window-bytes` (default 1 GiB, the
  window's bytes; clamped to 1..16 frames).
- **VT-167 The CLI's exec encoder contract** is raw straight RGBA8 frames
  on standard input, a picture written `Span` times, no header; argv
  placeholders `{width} {height} {fps} {frames} {output}`; the file is
  `OUTPUT.part` until the encoder succeeds, and removed if it fails. A
  video extension (`.mp4 .webm .mov .mkv`) without `--encoder` is
  `vt-encoder-required`. `-o frames/%05d.png` numbers from 1, as pages are.
- **VT-168 `Picture`, not `Frame`.** Go's and Rust's `Frame` already name
  a generator's frame (D1467); what an encoder gets is a `Picture`, and a
  sequence is a `Sequence`.
- **VT-169 Java and C# draw a sequence as one chain, serially** (revised
  by VT-172: Rust no longer does). Go splits windows into contiguous
  parallel chains (its executor runs units inside the scene's execution
  frame); Rust draws strided chains (VT-172). The bytes are the same on
  every host at every thread count; Java and C# can take VT-172's
  deferred frames the same way when they need the speed.
- **VT-170 The JavaScript SDK steps the sequence through the module.**
  `scene.sequence(seq, settings)` is an async iterator of pictures over
  `nome_scene_sequence`/`_next` (which answers -4 when a frame wants
  resources: the SDK fetches them and the module redraws the picture on a
  fresh chain); `scene.encode(seq, settings, encoder, write)` awaits each
  encoder call, which is the backpressure; `nome.builtinEncoder(name)` is
  the kin encoders over `nome_encoder_*`. `frames` stays the batch
  iterator's name (VT2), so the JavaScript spelling is `sequence`.
- **VT-171 The C ABI, C++, Dart and pod encoder ports** (deferred in VT5,
  done in VT5b) wrap the Rust host in the blocking hosts' shape (VT-160),
  not the Wasm iterator, because C can block. C: `nome_scene_new`,
  `nome_scene_diagnostics`, `nome_scene_size`, `nome_scene_frames` with a
  `nome_picture_fn` (a positive answer stops the sequence and is returned,
  no error), `nome_scene_encode` over a `nome_encoder` table
  (open/frame/finish/notice/close, called inline as a raster backend's
  are, each given the call's `nome_write_fn`); `nome_encoder_builtin`
  answers the kin gif/apng/png encoders as such a table, so a program can
  call, wrap or pass one; settings are `name=value` lines. C++:
  `Engine::scene`, `Scene::frames`/`encode`, `Encoder`/`BuiltinEncoder`; a
  `frames` closure's throw is rethrown as thrown. Dart: `Nome.scene`,
  `Scene`, `Encoder.builtin`, `EncoderOutput`, `NomeConfig.threads`. Pod:
  `scene-encode` answers a built-in's file as hex, as `render` does; a
  client's own encoder or picture callback is `encode-start`/`frames-start`,
  requests answered by `encoder-answer` (the `raster-start` pattern: a pod
  cannot call into its client). Every encoder failure is `encoder-failed`,
  returned. `bb capi`, `bb dart` and `bb pod` check test/vt/seq-hold's
  pictures and built-in files against expect.txt and each runs `bb
  limits`' encoder scenario, reading its agree line from kin/scripts/limits
  (`bb limits` builds only the four native hosts). The wrappers have the
  sequence surface only (no `render_frame`, `canonical`, `summary`).
- **VT-172 Rust draws a sequence in strided chains, lowered serially and
  rasterised in parallel.** Rust's engine is not `Send`, so a step lowers
  `n = min(window, workers)` pictures on the calling thread, one a chain,
  each inside a chain marked deferring: `frame-history-take` answers 2 and
  `ef-frame-page` hands its lowered frame (head, tape, data, rows, budget)
  to the host through the new extern `frame-job-keep` instead of drawing
  it. The chains then draw at once through the executor with
  `ef-frame-draw` (what `ef-frame-page` calls, with `ef-frame-raw`, on the
  other hosts, so the bytes are one path's). Chain `j` draws pictures `j,
  j+n, j+2n, ...`: strided, so a step is `n` consecutive pictures and the
  encoder gets them in order as soon as the step ends; at most `n` lowered
  frames and `n` pixel buffers live at once (`bb cli`: 600 1080p frames
  stream in ~1.2 GB at 8 threads; a mutant lowering the whole sequence
  first peaked at 10 GB). A chain's damage is against its own previous
  picture, `n` back, so a picture's `Damage` is nil when `n > 1` (the
  encoders search the whole frame then; same bytes). One raster session
  serves the whole sequence (`EngineInstall::enter_kept`). Go keeps its
  contiguous chains. `bb vt` runs every sequence fixture on Go and Rust at
  `NOME_THREADS` 2, 4 and 8; `seq-blink` (a picture equal to the one two
  back, unlike the one before) fails a Rust that passes a chain's damage
  on.
- **VT-173 vello-cpu's sequence costs.** Profiled at 1080p: the session
  and its thread pool were made a frame and fonts defined again each
  frame (now one session a sequence, VT-172); the backend's answer was
  stored a pixel at a time through `rr-answer`'s cell writes (now the
  ports clamp it, premultiplied and in range, and `rr-answer` appends it
  whole after one `lk-charge-pixels`); `ri-blob` hashed a font blob byte
  by byte through cells (now two I64 locals, same hash). vello-cpu stays
  slower than the built-in on a frame that changes little, because the
  built-in redraws only the changed regions (VT-105) and vello-cpu draws
  the whole frame a unit; on a frame that changes everywhere (the chart
  scene) vello-cpu is the faster one.
- **VT-174 An image past the GPU's textures is drawn by vello-cpu.**
  `vello-gpu` records a unit; an image larger than the device's
  `max_texture_dimension_2d` makes it draw that unit with a vello-cpu
  session over the same resource store (same bytes as `vello-cpu`) and
  say so once through the backend's report: `vello-gpu: a WxH image is
  beyond the device's N px textures; vello-cpu drew this WxH unit`, which
  the CLI prints under `--raster-report`. No tiling: a tile would still
  need the image whole. `bb raster-vello` checks the crate (a texture
  limit forced to 8 px) and the CLI (a 9000x2 image) where a GPU is.
- **VT-175 A scene's callbacks may call the scene.** Go held the scene's
  mutex across `Frames`, `Encode` and `RenderFrames` callbacks, so a
  callback calling its own scene deadlocked; the lock is now released
  around each callback (`Scene.unlocked`). Java's and C#'s locks are
  reentrant and Rust locks a picture at a time. `bb limits`' encoder
  scenario adds `reentrant`: the first picture's callback renders the frame
  at 0.5s and reads the diagnostics, and the frame must equal the same
  render from outside (Go's arm times out as `deadlocked`).
- **VT-176 Sequence speed, CLI, 1080p preview** (90 frames, min of 3
  interleaved runs, load 11-33; before = origin/vt 724fc52df, after =
  vt5b):

  | scene | backend | threads | before fps | after fps |
  | --- | --- | --- | --- | --- |
  | moving box, GIF | built-in | 1 | 32.6 | 65.7 |
  | moving box, GIF | built-in | 8 | 31.2 | 58.4 |
  | moving box, GIF | vello-cpu | 1 | 20.7 | 29.4 |
  | moving box, GIF | vello-cpu | 8 | 20.6 | 44.6 |
  | chart, GIF | built-in | 1 | 7.0 | 8.2 |
  | chart, GIF | built-in | 8 | 6.9 | 19.8 |
  | chart, GIF | vello-cpu | 1 | 15.4 | 20.8 |
  | chart, GIF | vello-cpu | 8 | 14.4 | 30.9 |
  | moving box, raw exec | built-in | 1 | 31.1 | 63.8 |
  | moving box, raw exec | built-in | 8 | 30.6 | 79.6 |
  | moving box, raw exec | vello-cpu | 1 | 20.0 | 28.0 |
  | moving box, raw exec | vello-cpu | 8 | 20.2 | 56.2 |

  The single-thread gain is the raw path no longer hashing every pixel
  through the stream sink, the bulk answer and the kept session; the
  GIF encoder is serial and is now the largest cost at 8 threads.

### VT6's decisions (VT-180 .. VT-193; VT-172 .. VT-176 are VT5b's)

- **VT-180 The media clock is kin's, over an event log.** `nome.vtmedia`
  records, in the scene's creation walk only (`vt-apply-media`), one row a
  media fact: an element seen, its connection and removal, each effective
  source (`src`, else the first `<source src>`) with its fragment and
  whether `autoplay` was present, `loop` and `muted` changes, and the five
  commands. A position at `t` folds that element's rows up to `t`
  (O(its events)), synthesising the end and fragment-end stops at their
  exact rational times (`T0 + (end - M0)/rate`), so random access, batches
  and sequences agree by construction. Render walks from checkpoints keep
  `vt-apply` and never touch the log.
- **VT-181 HTML's semantics, determinised.** `play` after the end restarts
  at 0; `pause` keeps the poster flag (HTML clears it only on play/seek);
  `seek` clears it and clamps to the duration; a load resets rate to 1 and
  re-arms autoplay; `autoplay` counts at a load or a later connection until
  something pauses; a removal pauses; the fragment end pauses once and is
  forgotten; an event at `t` is in the state at `t`. `<source>`'s `type`
  and `media` are not evaluated (the first `src` wins): a decoder that
  cannot open it reports so.
- **VT-182 `rate` and `volume` are decimals with at most three places**
  (`rate` in (0, 16], `volume` in [0, 1]), stored as exact thousandths, so
  every host parses them alike; a bad value is a timeline error naming the
  rule. `seek`'s `to` is a plain time. `play` spans are allowed (their end
  pauses); spans of the other media commands stay refused (VT-31 lifted
  for media commands).
- **VT-183 A decoded frame is an image, stored-deflate PNG at the media's
  natural size.** The host attaches each picture as the element's image
  (`d.images[el]`), so the image path -- `object-fit`/`object-position`,
  PDF, SVG and raster, filters, transforms -- is reused unchanged and print
  renders are untouched. `vm-frame-image` writes it in kin (filter 0,
  stored blocks, Adler-32; colour type 2 when opaque), un-premultiplying
  `rgba8`. The cost is a copy per picture and the decoders' 2048x2048
  pixel cap (fr-decode) on media frames; a raw-pixel image kind is a later
  optimisation with the same bytes out.
- **VT-184 The requested size follows the raster.** `vm-ask-size`: the
  natural size times the frame's raster dpi/96, rounded up, capped at the
  natural size, at least 1. No new setting; `draft` and `preview` decode
  small. The natural size (layout's intrinsic size) is always the media's.
- **VT-185 The frame print includes the media rows.** Each frame's print
  (TrPrint + AmSame, VT-160) appends `vm-frames`' rows -- element, poster
  flag, source, opened, requested size and the exact position -- so a
  playing video is never held and a paused one is; positions, not
  presentation times, are compared (a decoder-free decision, at the cost
  of rastering twice when two positions land on one decoded frame).
- **VT-186 Failures.** A decoder error, a duration or presentation time
  that is not a time, an unknown format or a wrong byte count is
  `media-decoder-failed` (refused), returned, never a panic; setup is
  retried at the next render, so the scene stays usable. A source that
  fails to load is a `vt-media-load` warning; a looping element with no
  duration is `vt-media-duration`. No decoder: posters only, silently.
- **VT-187 `media-bytes`** (kind 18, default 1 GiB) bounds the pictures a
  scene keeps, keyed by (source, canonical presentation time, size), with a
  request memo (source, position, size) in front so a hold asks once;
  least recently used is evicted. A one-byte limit changes no frame
  (`bb limits decoder`).
- **VT-188 One session per source, closed with the scene.** Sources are
  opened at the first render that needs media (after the plan's creation
  walk), not at scene creation, so a scene that renders no frame opens
  nothing. `Scene.Close` (Go; each host's closeable idiom) closes them.
- **VT-189 The test decoder** (`nome-test-media 1` text files, `*.tpm`) is
  the same integer formula in every driver, the limits harnesses and the
  JavaScript test harness: frame n = floor(t*fps), red n*37 mod 256, a
  green/blue gradient over the natural size sampled at the requested size,
  a white bar at n/frames. It makes golden frames decoder-independent and
  exact.

- **VT-190 The CLI's exec decoder is a persistent line protocol.** One
  process a source, `{input}` (a temporary file of the blob) and `{url}`
  substituted; a `nome-media 1 duration= width= height= fps= audio=` header;
  then `frame <time> <w> <h>` answered by `ok <pts> <w'> <h'>` and straight
  RGBA8, `none`, or `error <message>`; stdin closed at the end. Any failure
  is `media-decoder-failed` with the program's words. There is no timeout
  (a hung decoder hangs the render, as a hung encoder does).
- **VT-191 The stock `exec:ffmpeg` picks frames by exact PTS.** ffprobe's
  packet PTS list is the frame table; the greatest PTS `<=` the position
  (integer arithmetic, rounded to half a time-base tick so a millisecond
  time base cannot move 24000/1001 frames) is extracted alone, `-copyts`
  and `select` at the midpoint to the frame before, so float seeking never
  lands on a neighbour. One ffmpeg a picture (~50 ms at 64x48, mostly
  process start) is accepted for the stock recipe; a persistent pipe is a
  later speed slice. `bb cli` checks 10 fps, 24000/1001 in a 1/24000 and in
  a millisecond time base against ffmpeg's own `select=eq(n,i)` frame, and
  skips cleanly without ffmpeg.
- **VT-192 The wrappers carry the port in the Encoder's shapes (VT-171).**
  C: a `nome_media_decoder` callback table, NULL pixels for no picture,
  `nome_scene_close`; C++ and Dart: classes over it; the pod: requests
  handed back as the invoke's reply (`decoder-open`/`-frame`/`-close`,
  resumed by `decoder-answer`, for `scene-frames`, `scene-encode`,
  `encode-start` and `frames-start`).
- **VT-193 The JavaScript SDK's decoders are async, by the -4 retry.** The
  module's shim decoder answers from a table the SDK fills; planning or a
  step that needs an unopened source or an unsupplied frame answers -4
  (as a wanted resource does), the SDK reads `nome_media_wanted`, awaits the
  decoder (sources opened in parallel), supplies the answers and retries.
  Supplied frames leave module memory once read; `media-bytes` keeps the
  pictures. Two source lines of one URL share one JS session.

### VT7's decisions (VT-200 .. VT-213)

- **VT-200 A segment is a stretch of one source at one state; muted ones
  are kept.** `vm-segments` folds the media clock into maximal stretches in
  which the element is connected, playing and has a source, at one source,
  rate, volume and muted state, split where a looping medium wraps. A muted
  stretch is a segment marked `muted: true`: a mixer plays none of it, an
  editor sees where the element would sound, and a later unmute is a new
  segment that starts where the clock is.
- **VT-201 A volume or rate change splits the segment; no keyframes.** The
  encoder gets constant segments only (a fade is a run of `volume` cues,
  each a segment). Keyframes would make every mixer interpolate the same way
  to stay identical, and ffmpeg's `volume` expressions, Web Audio's
  `linearRampToValueAtTime` and an NLE's clip gain do not; constant pieces
  they all play exactly. A `dur` ramp remains a later extension (section 9).
- **VT-202 Merging needs everything to continue.** A stretch merges into the
  previous one only when the source, the muted state, the rate and the gain
  are the same and neither clock jumps (the previous end is this start, and
  its media end is this `in`). VT6's fold compared rate, gain and the
  clocks only, so a `src` change that landed at the continuing position
  merged two sources into one segment; the source and muted comparisons fix
  that.
- **VT-203 What sounds, and who it is.** Every `<audio>` whose source did
  not fail, and every `<video>` whose decoder said `has_audio` (a video with
  no decoder, or without sound, contributes nothing). An element is named by
  its ordinal in first-seen order (`element`), its tag and its `id`
  attribute when it had one at first sight (`id`, else null), so an editor
  can tie a segment to a node without the engine's node numbers.
- **VT-204 The plan: 48 kHz stereo, exact times and sample indices,
  canonical JSON from kin.** `nome.vtaudio` turns the segments into the
  sequence's AUDIO PLAN: rate 48000 and 2 channels fixed (the production
  addendum's delivery format; a host-chosen rate is a later option), the
  sequence's start `A` and its exact duration `count * D/N`, and each
  segment clipped to that. Times stay exact rationals (`start`, `end`, `in`,
  `out`, `rate`, `gain` as text); each segment also has sample indices by
  one absolute mapping, `s(t) = floor(t * rate + 1/2)` (VT-81): `at =
  s(start) - s(A)`, `length = s(end) - s(start)`, `from = s(in)`, `to =
  s(out)`, so adjacent segments tile without gap or overlap and 29.97 fps
  never drifts; `samples = s(A + duration) - s(A)`. `va-json` writes the
  canonical JSON (fixed key order, two-space indent, one source or segment
  a line), the same bytes on every host; hosts parse nothing and expose it
  as `AudioPlan.JSON` beside typed fields.
- **VT-205 Only an encoder that takes audio gets the bytes; the rest are
  told once.** `EncoderCapabilities.Audio` (every host) says whether an
  encoder takes sound. `Encode` with one that does loads each source's bytes
  through the resource port into `AudioSource.Blob`; with one that does not
  (the built-in GIF, APNG and PNG), the plan is still in `StreamInfo.Audio`
  without bytes, and a plan with a segment that is not muted adds one
  `vt-audio-dropped` warning a scene. `Frames` has no encoder: its
  StreamInfo carries the plan without bytes and says nothing.
  `Scene.Audio(seq)` answers the plan with the bytes.
- **VT-206 A source that fails when the plan loads it is dropped, said, and
  the plan remade.** The blob load at plan time may be the first time a
  `<audio>`'s bytes are wanted (no decoder opens them). A failure marks the
  source failed in the media sources table (as a failed decoder open does),
  the plan is made again without it, and one `vt-media-load` warning is
  added (deduplicated with the decoder's). A partial plan is never handed
  over.
- **VT-207 `{audio}` is a file path: the plan's JSON beside its sources.**
  An `--encoder exec:[...]` argv containing `{audio}` takes audio; the CLI
  writes a temporary directory holding `plan.json` (VT-204's bytes) and
  every source under the plan's `file` name (`source-N` plus the URL's
  extension), substitutes the plan's path, and removes the directory when
  the program has exited. An ffmpeg filter graph as the placeholder was
  rejected: it would fix one program's syntax into the contract, need the
  inputs spliced into the argv around it, and hide the exact times and ids
  an editor or a non-ffmpeg mixer (sox, a DAW script) wants. An argv
  without `{audio}` takes none (VT-205's warning).
- **VT-208 The stock recipe: `--encoder ffmpeg`.** `--encoder ffmpeg` (or
  `exec:` naming a program called ffmpeg, no arguments) builds ffmpeg's argv
  by extension and `--quality`: `.mp4`/`.m4v`/`.mkv` libx264 High yuv420p at
  crf 30/26/20/16/12 (thumbnail .. master; master in `.mp4` is libx265 crf
  14 tagged `hvc1` when the local ffmpeg has it), AAC 96k..320k, `.mp4`
  `+faststart`; `.mov` ProRes 4444 (`prores_ks -profile:v 4`; master 4444
  XQ, profile 5), `yuva444p10le`, `-alpha_bits 16 -vendor apl0`, PCM
  s24le; `.webm` VP9 constant quality (crf 40..18, realtime for thumbnail
  and draft), `yuva420p`, Opus 64k..256k. Alpha is kept (and
  `Capabilities.Alpha` says so) for `.mov` and `.webm` only. The rate is the
  exact `N/D` as `-framerate` and `-r`. The recipe runs `ffmpeg -encoders`
  first; a codec the extension needs that the local ffmpeg lacks is an
  `encoder-failed` naming it, before any frame, and no file. The output
  goes to `OUTPUT.part` with an explicit `-f` (ffmpeg cannot infer the
  container from `.part`) and is renamed when ffmpeg exits 0.
- **VT-209 The recipe mixes in samples.** Each heard segment is its source
  (input 1 on, each source once, `asplit` per use) resampled to 48 kHz
  stereo, `atrim` to `from..to`, `asetpts`, `atempo` (chained within 0.5..2),
  `volume` (the gain), `apad`/`atrim` to exactly `length` and `adelay` by
  `at` samples; `amix` (`normalize=0`, so levels are the gains) over an
  `anullsrc` of exactly `samples`, cut to `samples`. A mono source is put in
  both channels at full level (`pan`), as browsers play it (Web Audio's
  up-mix), not swresample's -3 dB centre; other layouts down-mix by
  swresample's defaults, which are Web Audio's coefficients. Channel counts
  come from ffprobe beside ffmpeg. Muted segments are not inputs; a plan
  with nothing heard has no audio stream.
- **VT-210 Colour: BT.709, tv range, tagged on the frames.** sRGB code values
  are converted by swscale with the BT.709 matrix into limited range
  (`accurate_rnd+full_chroma_int`) and tagged BT.709 primaries, transfer and
  matrix (VT-61). The tags are set by `setparams` in the graph as well as by
  the output options: ffmpeg 9 takes the frames' properties and ignored
  `-color_primaries`/`-color_trc` alone (ffprobe said `unknown`).
- **VT-211 `nome timeline check --json` is the editor's plan.** With
  `--html DOC`, `--json` prints `{"diagnostics": [...], "audio": PLAN}`
  (`audio` null with `audio-refused` when the scene refuses), the plan
  being the same bytes `{audio}` gets, re-indented. The document's media
  resolve against its own directory, or `--root`, and `--decoder` says what
  they are, so the plan is the one an encode of the same `--range` and
  `--fps` would get.
- **VT-212 The wrappers carry the plan as JSON plus blobs.** The typed
  fields are the four hosts'; a wrapper hands over VT-204's JSON and the
  bytes, one per source, and parses nothing. C: `nome_stream_info` gains
  `audio` (the JSON), `audio_sources` and `audio_blobs` (`nome_audio_blob`,
  NULL bytes when the encoder's new `audio` flag is 0);
  `nome_scene_audio(scene, range, fps, &blobs, &count)` answers the JSON
  and the bytes (`nome_audio_blobs_free`). C++ and Dart: `AudioPlan {json,
  blobs}`, `StreamInfo.audio`, `EncoderCapabilities.audio`,
  `Scene.audio(seq)`. The pod: `encoder-open` carries `audio` and
  `audio-blobs` (hex or null), `encode-start`'s encoder map takes `audio`,
  and `scene-audio` answers `{json, blobs}`. The JavaScript SDK: the module
  loads no bytes (`nome_scene_sequence`'s `audio` argument: 0 frames, 1 an
  encoder that takes audio, 2 one that does not, which says
  `vt-audio-dropped`); `info.audio` is the parsed plan (its canonical text
  kept as a non-enumerable `json`), and when `capabilities.audio` is true
  the SDK fetches each source through the engine's resolvers into
  `sources[i].blob` (a `data:` URL through the module's `nome_data_url`);
  a failed fetch is told to the module (`nome_media_failed`), which plans
  again without it and says `vt-media-load`. `scene.audio(seq)` is the
  same plan.
- **VT-213 CI installs ffmpeg.** The gates workflow's apt line gains
  `ffmpeg`, so `bb cli`'s `--decoder ffmpeg` and `--encoder ffmpeg` checks
  run on the runner rather than skipping.

### Production defaults accepted (owner, 2026-12-31)

The three owner questions of [vt-production-2026-12.md](vt-production-2026-12.md)
§15 are decided as their defaults:

- **SDR first.** SDR wide gamut (Rec.709/P3, 10/16-bit, ProRes 4444) is the
  first production release; HDR (PQ/HLG, VT-P3) is the next slice, with
  CSS-authored HDR colours deferred.
- **kin stays the only deep rasteriser, with a fast-backend slot.** The slot
  is realised by raster seam v3 (branch `vt-raster`, decisions VT-100 on):
  quality routing per preset, the frame-format record, stable resource ids,
  changed-region hints (re-rasterising only the changed regions is
  approved), a concurrency declaration, and an optional Skia CLI plugin.
- **ffmpeg in CI.** The CI Linux runner may apt-install ffmpeg/ffprobe for
  `bb vt-deliver` (never shipped or bundled); locally the gate skips
  without them.

## 12. Owner questions (each has a default; work proceeds on it)

1. **CLI verb.** `nome in.html --timeline t.json -o out.mp4` (extending the
   existing command, D2007) or a separate `nome video ...`? *Default: extend
   the existing command; `nome video` could be added later as an alias.*
2. **Library default encoder** (open since 2026-12-22): should `encode`
   default to the built-in GIF/APNG by output format, or require an
   encoder? *Default: require one in the libraries (explicit), built-ins
   one call away (`Encoder::gif()`); the CLI chooses by extension.*
3. **Media type of frames.** Authors preview scenes in a browser (`screen`);
   nome matches `print`. Keep `print`, or make frames match `screen`?
   *Default: `print` (one cascade behaviour); revisit if templates written
   for browsers misrender.*
4. **WPT scope for VT3/VT4.** The timing model and the first property set,
   or every animatable property? *Default: timing model + first property
   set; widen per demand.*
5. **An editor of our own?** Is a nome timeline editor (Wasm, on the deck
   site) in scope for VT, or only the API an editor needs? *Default: API +
   a small scrubber card in VT8; a full editor is a separate track.*
