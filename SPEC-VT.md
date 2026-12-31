# nome — VT (HTML to video) SPECIFICATION — DRAFT

**DRAFT, branch `vt`.** Nothing here is implemented yet; each section lands
with its slice (docs/research/vt-design-2026-12.md §10). It is a separate
file rather than a SPEC.md section while VT is on its own branch: SPEC.md
changes daily on main, and a separate draft merges without conflicts. When
VT reaches main its sections move into SPEC.md (stage 0-3 and §5, §8 where
they belong) and this file goes. Rationale and decisions (VT-1 ...): the
design note.

## 1. Time is a render input

A **scene** is a document plus a **timeline**. A render with a `time`
setting (or through the `Scene` API) produces the scene's state at that
time; a render without one is the document exactly as without VT (VT-2).
nome reads no clock. Times are exact rationals (`nome.vtime`); frame `i`
of a sequence at `fps = N/D` from `s` is at `s + i*D/N`.

## 2. The timeline

A JSON object (RFC 8259; `nome.json`): `nome-timeline: 1`, optional `fps`,
`size`, `duration`, `marks`, `lanes`, `meta`, and `cues`. Unknown keys are
refused (`vt-key-unknown`). A time is `<decimal>s`, `<decimal>ms`,
`<integer>f`, a mark, or a mark `+`/`-` an offset.

A cue is `{id, at, dur?, lane?, optional?, target, op, ...parameters, note?,
meta?}`. Operations: `insert` (`html` | `template`; `position` append,
prepend, before, after), `replace`, `remove`, `attr` (`set`), `class`
(`add`, `remove`, `toggle`), `style` (`set`, `important`), `text`, and the
media commands `play`, `pause`, `seek` (`to`), `rate`, `volume`.

It lives in a separate file (canonical) or in one `<script
type="application/nome-timeline+json">` of the document, inline or by
`src`; an explicit timeline wins (`vt-timeline-shadowed`). The script is
data, never executed (SPEC §4).

## 3. The state at time t

1. **Events.** Each cue is a start event at `at`; a cue with `dur` also an
   end event at `at + dur`. Order: time; at equal time ends before starts;
   ends in reverse start order; starts in file order.
2. **Base.** The expanded, resolved base behaves as inserted at time 0.
3. **Application.** Every event with time `<= t` applies in order. A start
   event matches its target against the morphed document (a selector list,
   light tree, tree order, duplicates removed; or `{cue, select?}`: the
   cue's still-connected inserted roots, optionally a selector inside
   them). No match: a no-op and `vt-target-missing` (a warning; a refusal
   under `strict-timeline`) unless `optional`. An end event undoes exactly
   what its start changed, on the nodes it changed that are still
   connected. Spans of `remove`, `replace`, `pause`, `seek`, `rate`,
   `volume` are refused (`vt-span-op`).
4. **Identity.** Base nodes `b<n>` by pre-order; inserted nodes
   `<cue>.<k>.<n>`. Inserted subtrees are expanded by stage 0 (SPEC §2.0)
   in the insertion point's context.
5. **Animations.** At each event group (events sharing a time `T`) the
   cascade without animations is recomputed: new `animation-name` entries
   start at `T`, persisting ones keep their start, vanished ones cancel;
   `animation-play-state` holds and releases at `T`; transitions start,
   reverse or cancel at `T` from the before-change style (the computed
   style at `T` before the group, animations included) or, for an element
   with no previous style, `@starting-style`. At `t`, Web Animations'
   timing model evaluates each against the render timeline; progress is
   converted to fixed point once and interpolation uses layout units.

## 4. Media

A media element's position is `M0 + rate*(t - T0)` while playing, `M0`
paused, re-anchored at every `play`, `pause`, `seek`, `rate`, `src` or
`loop` change; `autoplay` starts playback at connection or load; a `#t=a,b`
fragment starts at `a` and pauses at `b`; the end pauses (ended) or wraps
under `loop`. `muted` is read live. A `<video>` shows its poster while the
show-poster flag is set, else the `MediaDecoder` port's frame at that
position (the greatest presentation time `<=` it), else the poster, else
the empty replaced box.

**`MediaDecoder` port** (raster-port shape): `name`, `capabilities`,
`probe(blob, url) -> {duration, width, height, has_audio} | absent`,
`frame(blob, url, media_time, w, h) -> premultiplied RGBA8 | absent`,
optional `notice`. Blobs come from the `Resource` port. A failure refuses
with `media-decoder-failed`.

**Audio** is a list of segments `{url, node, start, end, in, rate, gain}`
(maximal connected, playing, unmuted, constant-rate-and-volume intervals,
split at loop wraps), given to the encoder with each URL's `Blob`. nome
produces no samples.

## 5. Frames and encoders

A frame is page 1 of the state at `t` on the frame medium (page = `size`,
margins 0, 96 dpi; `@page` applies over it, D959), rasterised by the PNG
path. Pages past the first are not shown (`vt-frame-overflow`).

**`Encoder` port**: `name`, `begin(header, writer)` with `{width, height,
fps, frames, alpha, audio}`, `frame(index, time, rgba, repeat_of)` in index
order (premultiplied RGBA8), `finish()`; a failure refuses with
`encoder-failed`. Built-ins in kin: `gif`, `apng`, byte-identical on every
host.

## 6. API and CLI

`Engine.scene(source, timeline?) -> Scene`; `Scene.diagnostics`,
`canonical`, `summary`, `state_at`, `render_frame`, `frames`, `encode`,
`audio`, `thumbnails`, `node_origin`; same shape on every host (`bb
embedders`). Settings: `time`, `fps`, `frame-size`, `strict-timeline`.
Limit: `frames`.

CLI: `--timeline FILE`, `--at TIME`, `--fps N[/D]`, `--size WxH`, `--range
A..B`, `--encoder NAME|exec:[...]`, `--decoder NAME|exec:[...]`; `-o`
extensions `.gif`, `.apng` (built-ins) and `.mp4`, `.webm`, `.mov`, `.mkv`
(need `--encoder`) join D2007's inference. `nome timeline
check|fmt|summary`.

## 7. Diagnostics

Names `vt-...` in `nome.diag`: errors refuse the scene (kind `refused`),
warnings join the projection's warnings. A timeline diagnostic carries its
cue id, an RFC 6901 pointer and a 1-based line and column (code points).
