# nome — VT (HTML to video) SPECIFICATION — DRAFT

**DRAFT, branch `vt`.** §1-§3 (with CSS animations and transitions,
VT3-VT4), §5's frame and
`vt-frame-overflow`, §6's
`scene`/`state_at`/`render_frame`/`render_frames`/`diagnostics`/`canonical`
(every host and the JavaScript SDK) and `nome timeline check|fmt`, and §7
are implemented (VT1, VT2: spans, `src`, external templates); the rest lands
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

**The scene medium (VT-23).** A frame evaluates media queries as `screen`,
`update: fast`, with `(-nome-video)` true; outside a scene `(-nome-video)` is
false. A render with no `time` setting is the print render it was.

## 2. The timeline

A JSON object (RFC 8259; `nome.json`): `nome-timeline: 1`, optional `fps`,
`size`, `duration`, `marks`, `lanes`, `meta`, and `cues`. Unknown keys are
refused (`vt-key-unknown`). A time is `<decimal>s`, `<decimal>ms`,
`<integer>f`, `N/Ds` (exact, VT-25), a mark, or a mark `+`/`-` an offset.
`fps` is an integer, `N/D`, an NTSC alias (`29.97` is `30000/1001`; info
`vt-fps-alias`) or an exact decimal; canonical form writes `N/D` (VT-24).
`fmt` is idempotent and keeps the event list.

A cue is `{id, at, dur?, lane?, optional?, target, op, ...parameters, note?,
meta?}`. Operations: `insert` (`html` | `template`; `position` append,
prepend, before, after), `replace`, `remove`, `attr` (`set`), `class`
(`add`, `remove`, `toggle`), `style` (`set`, `important`), `text`, and the
media commands `play`, `pause`, `seek` (`to`), `rate`, `volume`.

It lives in a separate file (canonical) or in one `<script
type="application/nome-timeline+json">` of the document, inline or by
`src`; an explicit timeline wins (`vt-timeline-shadowed`). The script is
data, never executed (SPEC §4). `src`, and an `insert`'s `template:
"url#id"` (a `<template id>` of another HTML document; a bare `id` is the
scene document's own), resolve against the scene document's base URL (its
`<base href>` over the config's) and load through the `Resource` port
(SPEC 5.3) before the scene is made; a `src` timeline's positions are its
own file's. A `src` that does not load refuses (`vt-timeline-load`, naming
the outcome); a template whose document does not load, or has no such id,
is a `vt-template-missing` warning at `/cues/N/template`. URLs inside a
template from another document resolve against the scene document, as
`importNode` would leave them.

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
   connected: `insert` detaches its roots; `attr`, `style` and `class`
   restore each name to what it found (present with its value, or absent;
   a class token only if its start added or removed it); `text` restores
   each element's children. A span is visible on `[at, at + dur)`. `dur`
   is a positive plain length (`s`, `ms`, `f`, `N/Ds`; not a mark;
   `vt-span-dur`). Spans of `remove`, `replace`, `pause`, `seek`, `rate`,
   `volume` are refused (`vt-span-op`). A cue that changes a name an open
   span also changed, on the same element, is a `vt-span-overlap` warning
   (once per cue): the span's end restores what the span found, undoing the
   later change.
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
   **Implemented (VT3, VT-120..VT-132): CSS animations.** `@keyframes`
   (`from`/`to`/percentages, selector lists, per-keyframe
   `animation-timing-function` and `animation-composition`, `!important`
   ignored; of rules with one name the higher origin, then layer, then the
   later wins), every `animation-*` longhand and the shorthand, easing
   (`linear`, `linear()`, the `ease` keywords, `cubic-bezier()`, `steps()`
   with every jump term), composition `replace`/`add`/`accumulate`. An
   animation's values are a declaration block at the animation origin
   (above every normal declaration, below every important one), so a
   property that changes layout re-lays out. Animated by type: numbers,
   integers, lengths, percentages and `calc()`, colours (`color-mix()`,
   sRGB or Oklab), `transform` lists and `translate`/`rotate`/`scale`,
   `filter`, `box-shadow`/`text-shadow`, basic shapes, positions and sizes,
   `visibility`, registered custom properties by syntax; everything else
   and unregistered custom properties flip at 50%; unpaired transform
   lists interpolate as decomposed 2D matrices (VT-136).
   **Implemented (VT4, VT-133..VT-143): CSS transitions and
   `@starting-style`.** Every `transition-*` longhand and the shorthand
   (items setting different longhands included), `all`, shorthands naming
   their longhands, registered custom properties. At `T` a property starts,
   carries on, cancels or reverses (the reversing shortening factor scales
   the duration and a negative delay) per css-transitions-1 3, from the
   before-change value of the previous state at `T`; a box with none
   (inserted at `T`, or shown from `display: none`) takes it from
   `@starting-style`, top-level or nested in a style rule. A transition's
   value is a block at the transition origin, above every declaration; an
   animation of the same property replaces it (the transition's value is
   the animation's underlying value). `transition-behavior: allow-discrete`
   lets discrete pairs transition, `display` and `content-visibility`
   included: the shown value holds on (0, 1), so `display: none` can be
   the end of a fade and an entry's first frame is shown; a box kept
   displayed that way is not in a hidden subtree, and a box inside one has
   its transitions cancelled. `interpolate-size: allow-keywords` lets a
   length transition to and from `auto` (and the other sizing keywords) as
   `calc-size()`, which layout resolves (a keyword basis in the block size
   of a block or paragraph and the inline size of an in-flow block).
   `::before`, `::after` and `::marker` animate and transition as
   elements do. Two times of one state share a frame exactly when every
   animation's and transition's phase and progress agree.
   **A `remove` ends what runs** (VT-142): the removed box's animations
   and transitions end with it at `T`, with no exit. The pattern for an
   exit is a class cue that starts it -- an exit `animation`, a
   `transition` to the exit values, or `display: none` under
   `transition: ... , display <dur> allow-discrete` -- and a `remove` (or
   the span's end) once it has run; `nome timeline check --html` notes a
   `remove` that ended one early (`vt-exit-cut`, info).
   Not yet: `offset-path`, tree-scoped `@keyframes` names (a shadow tree's
   rule is global), a keyword `calc-size()` basis in shrink-to-fit, flex
   and grid inline sizes.

## 4. Media

As implemented in VT6 (`nome.vtmedia`; decisions VT-180..VT-193).

**The clock.** A connected `<video>` or `<audio>` has a playback record
`(playing, T0, M0, rate, volume, muted, loop, poster flag)` changed only at
events. Its position at time `t` is `M0 + rate*(t - T0)` while playing and
`M0` paused, with every value an exact rational (no float reaches a frame).
An event at `t` is in the state at `t`. `play` restarts from 0 when the
media has ended (HTML's `play()`); `pause`, `rate` and a `loop` change
re-anchor (`T0 = t`, `M0 = m(t)`); `seek` (`to`, a plain time) sets the
position, clamped to the duration, and clears the poster flag without
playing; `volume` is read by audio only. Without `loop`, reaching the
media's end pauses there at the exact time `T0 + (end - M0)/rate` (ended);
under `loop` the position wraps modulo the duration. Media with no known
duration (no decoder, or none given) never ends and never wraps
(`vt-media-duration` warning when it loops).

**Attributes are the standard handles.** The effective source is `src`,
else the first `<source src>` child (its `type`/`media` are not evaluated).
A source change (an `attr` cue, an insertion, a `<source>` change) runs
the load algorithm: position = the `#t=a[,b]` media fragment's start (else
0; Media Fragments 1.0 npt: seconds, `mm:ss`, `hh:mm:ss`, `npt:` prefix;
an invalid or empty range is ignored), paused, rate 1, poster flag set;
`autoplay` present at the load, or at a later connection while nothing
has paused it, starts playback at that event's time. The fragment end
pauses once and is then forgotten. A removal pauses. `loop` and `muted`
are read live from the attribute (a cue changing them re-anchors or
splits a segment). Media commands may target only `<video>`/`<audio>`
(other elements are skipped, `vt-target-kind`); `rate` is a number in
(0, 16], `volume` in [0, 1], each with at most three decimals; `play` may
carry `dur` (its end pauses); spans of `pause`, `seek`, `rate`, `volume`
are refused (`vt-span-op`).

**Pictures.** A `<video>` shows, at frame time `t`: its poster while the
poster flag is set and the poster loaded; else the decoder's picture at
`m(t)` (the frame with the greatest presentation time `<= m(t)`, decoder
contract); else the poster; else the empty replaced box. The picture is
the element's image with the media's natural size, so `object-fit`,
`object-position`, filters and transforms apply as to `<img>`. With no
decoder configured, media shows posters only and nothing is an error.
A source that fails to load is a `vt-media-load` warning (posters only).

**`MediaDecoder` port** (the Encoder port's shape; Go spelling, other hosts
alike):

    MediaDecoder { Name() string; Capabilities() []string;
                   Open(blob []byte, url string) (MediaSession, error) }
    MediaSession { Info() MediaInfo; Frame(MediaRequest) (MediaFrame, error);
                   Close() error }
    MediaInfo    { Duration Time (zero: unknown); Width, Height int;
                   Fps string ("N/D" or ""); HasAudio bool;
                   Primaries, Transfer string (colour tags, "" unknown) }
    MediaRequest { Time Time; Width, Height int; Format FrameFormat }
    MediaFrame   { Time Time (the presentation time); Width, Height int;
                   Format "rgba8" (premultiplied) | "rgba8-straight";
                   Pixels []byte (nil: no picture) }

Optional `Notice(sentence)`. `Config.MediaDecoder(d)` installs one; a
scene opens one session per distinct source URL at its first render (the
blob is what the `Resource` port loaded under the embedder's resolvers) and
closes them at `Scene.Close`. The requested size is the natural size scaled
by the frame's raster dpi/96, rounded up, at most the natural size: a
preset that rasterises small decodes small. Any decoder error, a duration
that is not a time, a presentation time that is not one, an unknown pixel
format or a wrong byte count is `media-decoder-failed` (kind `refused`),
returned by the render, never a panic; the scene stays usable. Pictures
are kept by `(source, presentation time, size)` under the `media-bytes`
limit (default 1 GiB; least recently used evicted). Frames are identical on
every host and the JavaScript SDK given the same decoder.

**CLI.** `--decoder exec:["prog", "arg", ...]` (argv only, the
`--encoder` rule) and `--decoder exec:ffmpeg` (the stock ffprobe/ffmpeg
recipe). An exec decoder is one persistent process a
source, started with `{input}` (a temporary file of the source's bytes,
removed at close) and `{url}` substituted. It first writes
`nome-media 1 duration=<time|-> width=W height=H fps=<N/D|-> audio=<0|1>`
(keys in any order, unknown ones ignored). For each picture nome writes
`frame <time> <w> <h>` and reads `ok <pts> <w'> <h'>` and exactly
`w'*h'*4` bytes of straight RGBA8, or `none`, or `error <message>`. At
close nome closes its stdin and waits. A non-zero exit, a malformed line,
short pixels or `error` is `media-decoder-failed`. The stock recipe reads
ffprobe's streams (duration exact as `duration_ts * time_base`) and every
packet's PTS, picks the greatest PTS `<=` the position in integer
arithmetic (rounded to half a tick of the time base), and extracts that
frame alone with `-copyts` and a `select` at the midpoint between it and
the frame before, scaled to the requested size. It runs one ffmpeg a
picture, about 50 ms at 64x48. Stills nome cannot decode (JPEG) do not
go through the decoder yet.

**Audio** (VT7, `nome.vtaudio`; VT-200..VT-213). nome produces no
samples: a sequence has an **audio plan**, the segments an encoder mixes.
A segment is a maximal stretch in which one element is connected, playing
and has a source, at one source, rate, volume and muted state, split at
loop wraps; a volume or rate change starts a new one (no ramps); it merges
into the previous one only when source, muted state, rate and gain are the
same and neither clock jumps. Muted stretches are segments marked `muted`
(a mixer plays none). Elements that sound: every `<audio>` whose source did
not fail, every `<video>` whose decoder says `has_audio`. The plan is 48000
Hz, 2 channels, covering the sequence's frames exactly (`A` to `A +
count*D/N`, segments clipped to it); times are exact, and each segment also
has sample indices by `s(t) = floor(t*48000 + 1/2)`: `at = s(start) -
s(A)`, `length = s(end) - s(start)`, `from = s(in)`, `to = s(out)`; the
plan's `samples = s(A + duration) - s(A)`. Its canonical JSON, the same
bytes on every host:

    {
      "nome-audio": 1,
      "rate": 48000,
      "channels": 2,
      "layout": "stereo",
      "start": "0s",
      "duration": "4s",
      "samples": 192000,
      "sources": [
        {"source": 0, "url": "https://vt.test/m/tone.tpm", "file": "source-0.tpm"}
      ],
      "segments": [
        {"element": 0, "tag": "audio", "id": "music", "source": 0, "muted": false, "start": "0s", "end": "1s", "in": "0s", "out": "1s", "rate": "1", "gain": "1", "at": 0, "length": 48000, "from": 0, "to": 48000}
      ]
    }

`element` is the element's ordinal in first-seen order, `id` its `id`
attribute (else null), `source` an index into `sources`, `file` a name for
the source's bytes (`source-N` and the URL's extension), `rate` and `gain`
exact decimals. A source whose bytes fail to load when the plan is made is
dropped with a `vt-media-load` warning and the plan remade.

## 5. Frames and encoders

A frame is page 1 of the state at `t` on the frame medium (page = `size`,
margins 0, 96 dpi; `@page` applies over it, D959), rasterised by the PNG
path. Pages past the first are not shown: the first frame whose content
runs past page 1 adds one `vt-frame-overflow` warning to the scene's
diagnostics, naming its time (PNG and SVG frames; a PDF frame is the whole
file).

**Sequences** (VT5, VT-160): a `Sequence` is a range `A..B` (either end
optional; empty is the whole scene, `0` to the timeline's duration) and a
rate `N/D` (empty: the timeline's `fps`, else 30). Frame `i` is at
`start + i*D/N` exactly, for every `i` whose time is before the end; a
count past the `frames` limit is that limit's breach before any frame is
made. Consecutive frames in the same event group with the same animation
fingerprint are one **picture** of `span` frames. Each picture after the
first is drawn as the next frame of a chain through the raster port's
history, so the built-in redraws only the changed regions (VT-105) and the
picture carries them as `damage`; the bytes equal a full render's, at
every thread count. Pictures are drawn in windows of
`clamp(frame-window-bytes / (w*h*4), 1, 16)` and given to the encoder in
order, one call at a time, as each window completes: the encoder's pace is
the render's, and a sequence is never held whole. Go splits a window into
contiguous chains; Rust draws up to a window of strided chains at once
(chain `j` draws pictures `j, j+n, ...`, VT-172), where `damage` is nil
when there is more than one chain. A `frames`, `encode` or
`render_frames` callback may call its own scene (VT-175).

**`Encoder` port**: `name`; `capabilities` `{formats, alpha, audio}`
(frame format names, §9, preferred first: `rgba8` premultiplied,
`rgba8-straight`; an encoder without alpha adds one `vt-alpha-dropped`
warning a scene when a frame has transparency; one without audio, as the
built-ins, adds one `vt-audio-dropped` warning a scene when the plan has a
segment that is not muted); `open(info, writer)` with `{width, height, fps
"N/D", start, duration, frames, pictures, dpi, format, audio}` answering a
session, `audio` the audio plan (§4) as typed fields and its `json`, with
each source's bytes (`blob`) only when the encoder takes audio (`frames`
gets the plan without bytes); `frame(picture)` with `{index, span, time,
width, height, pixels, damage}` in index order; `finish()` answering the
bytes written; optional `notice(sentence)`. Any failure is
`encoder-failed`, returned, and the scene stays usable. A library never
picks an encoder (`vt-encoder-required`). Built-ins in kin, byte-identical
on every host and in Wasm: `gif` (median cut, ordered dither, 1-bit alpha
at 128, changed-rectangle pictures, LZW), `apng` (lossless, changed
rectangles, exact `N/D` delays when they fit 16 bits) and `png` (a PNG
datastream a frame). GIF and APNG delays are rounded on the exact clock
(`round(t(i+k)) - round(t(i))` in the format's unit), so they never drift
(VT-163).

## 6. API and CLI

`Engine.scene(source, timeline?) -> Scene` (a scene with errors is made;
renders refuse with its first error, VT-28). `render_frame(t, settings)`
takes setting names per call (`output-format`, `output-scale` as a rational
or same-aspect `WxH`, scaling the raster only; VT-26).
`render_frames(times, settings, each)` takes unsorted, repeated times and
calls `each(index, bytes)` once per requested index, first requested time
first, then in time order; `each` answering true cancels (VT-27).
`Scene.diagnostics`,
`canonical`, `summary`, `state_at`, `render_frame`, `frames(seq, settings,
each)`, `encode(seq, settings, encoder, writer)`,
`audio(seq)` (the audio plan with each source's bytes, §4), `thumbnails`, `node_origin`; same shape on every host (`bb
embedders`). The C ABI (`nome_scene_new`, `nome_scene_frames`,
`nome_scene_encode` over a `nome_encoder` table, `nome_encoder_builtin`),
C++, Dart and the pod (`scene-encode`, `encode-start`/`frames-start`
answered by `encoder-answer`) carry the scene's diagnostics, size,
`frames` and `encode` (VT-171). The JavaScript SDK: `await engine.scene(source, timeline?)`
(loads fetched through the engine's resolvers, in rounds), `nome.time(text)`
and `nome.frameTime(index, fps)` for times, `scene.frames(times, settings,
{signal})` an async iterator of `{frame, indices}` (leaving the loop or
aborting cancels), `renderFrames(times, settings, each)`, `renderFrame`,
`drop()`, `scene.sequence(seq, settings)` (an async iterator of pictures),
`scene.encode(seq, settings, encoder, write)` and
`nome.builtinEncoder(name)`; a scene's errors throw with `kind` and `code`
and leave the module usable. VT6: `Config.media_decoder(d)` and
`Scene.close()` on every host (§4; the C ABI's `nome_config_media_decoder`
and `nome_scene_close`, the pod's `config-media-decoder`, `scene-frames`
and `scene-close` with `decoder-answer`, the JavaScript SDK's async
`config.mediaDecoder` and `await scene.close()`). VT7: the audio plan on every wrapper
as its JSON and each source's bytes (VT-212: the C ABI's
`nome_stream_info.audio`/`audio_blobs`, the `nome_encoder.audio` flag and
`nome_scene_audio`; C++ and Dart `AudioPlan`; the pod's `encoder-open`
`audio`/`audio-blobs` and `scene-audio`; the JavaScript SDK's parsed
`info.audio` with `blob`s fetched through its resolvers when
`capabilities.audio`, and `await scene.audio(seq)`). Settings: `time`, `fps`,
`frame-size`, `strict-timeline`, `quality`, `output-scale`. Limits:
`frames`, `frame-window-bytes`, `media-bytes`.

CLI: `--timeline FILE`, `--at TIME`, `--fps N[/D]`, `--size WxH`, `--range
A..B`, `--encoder NAME|exec:[...]`, `--decoder NAME|exec:[...]`; `-o`
extensions `.gif`, `.apng` (built-ins), a `.png` with `%0Nd` (a file a
frame, numbered from 1) and `.mp4`, `.webm`, `.mov`, `.mkv` (need
`--encoder`, else `vt-encoder-required`) join D2007's inference; a
sequence is rendered when `--fps`, `--range` or `--encoder` is given or
the output names one, and `--at` is absent. `--quality NAME` and
`--output-scale S`. `--encoder exec:[...]` (VT-167, VT-207): argv
placeholders `{width} {height} {fps} {frames} {output} {audio}`; standard
input is `frames` straight RGBA8 frames of `width*height*4` bytes, no
header; with `{output}` the program writes the file, else its standard
output is the file; the file appears only when the program exits 0.
`{audio}` is the path of the audio plan's JSON (`plan.json`) in a
temporary directory holding each source's bytes under its `file` name,
removed when the program exits; an argv without `{audio}` takes no audio.
`--encoder ffmpeg` is the stock recipe (VT-208..VT-210), by extension and
`--quality` (thumbnail, draft, preview, review, master):

| `-o` | video | audio |
| --- | --- | --- |
| `.mp4`, `.m4v`, `.mkv` | libx264 High, yuv420p, crf 30/26/20/16/12 (master `.mp4`: libx265 crf 14, `hvc1`, when present); `.mp4` `+faststart` | AAC 96k..320k |
| `.mov` | ProRes 4444 (`prores_ks` profile 4; master 4444 XQ), yuva444p10le, 16-bit alpha, vendor `apl0` | PCM s24le |
| `.webm` | VP9 constant quality crf 40..18, yuva420p | Opus 64k..256k |

all converted with the BT.709 matrix to tv range and tagged BT.709
(primaries, transfer, matrix), at the exact `N/D`, audio mixed from the
plan in samples at 48 kHz stereo (a mono source in both channels at full
level), written to `OUTPUT.part` and renamed; a codec the local ffmpeg
lacks is `encoder-failed` naming it. `nome timeline check|fmt|summary`;
`nome timeline check T.json --html DOC --json [--root DIR] [--decoder ...]
[--range A..B] [--fps N/D]` prints `{"diagnostics": [...], "audio": PLAN}`.

## 7. Diagnostics

Names `vt-...` in `nome.diag`: errors refuse the scene (kind `refused`),
warnings join the projection's warnings. A timeline diagnostic carries its
cue id, an RFC 6901 pointer and a 1-based line and column (code points).

## 8. Render settings, presets and profiles — DRAFT (VT-70..VT-73, VT-76)

Every quality axis is a render setting (the settings plumbing, SPEC §8;
docs/settings.md), never a property of the scene: `output-scale` (rational
or `WxH`), `fps`, `range`, `frame-format`, `compositing` (`srgb` | `linear`),
`aa` (`exact` | `fast` | `off`), `resample` (`bilinear` | `quality`),
`dither`, `motion-blur`, `shutter-angle`, `shutter-phase`,
`motion-blur-samples`, `media-scale`, `quality`, `profile`. The same names
apply to `render_frame`, `render_frames(times, settings)` (one settings record
per batch), `thumbnails`, `frames` and `encode`.

`output-scale` changes only the raster scale (`raster-dpi = 96 * scale`,
exact rational): layout, cascade and timeline see the authored `size`. A
`WxH` of another aspect ratio is refused (`vt-aspect-mismatch`); odd sizes
are refused by profiles that subsample chroma (`vt-size-odd`).

A **quality preset** (`thumbnail`, `draft`, `preview`, `review`, `master`;
kin data, user presets as JSON of the same shape) supplies defaults;
precedence is built-in < `quality` < `profile` < explicit settings. Without
`quality` a render is `preview`, the display pipeline of §5. A **profile**
is a preset plus a size/rate policy and, in the CLI, an encoder recipe
(`youtube-1080-sdr`, `youtube-4k-sdr`, `youtube-4k-hdr`, `youtube-4k-hlg`,
`master-prores-4444`, `master-prores-422hq`, `master-png16`, `review-1080`).

**Identity.** Every frame is byte-identical across hosts, Wasm, thread
counts, band heights and batch order at each settings record. Frames at
different settings are equivalent, not identical: a preview is the same
layout rasterised differently, not a downscaled master.

## 9. Frame formats — DRAFT (VT-54..VT-57, VT-64)

nome produces and accepts RGB(A) only; YUV conversion, matrix, range and
chroma siting belong to the encoder (and, at input, the decoder). One
**frame format record** describes pixels at the `Encoder` seam (`begin`'s
header) and the `MediaDecoder` seam (`frame`'s answer; nome passes its
preference as `want`):

| field | values |
| --- | --- |
| `layout` | `rgba`, `rgb` |
| `sample` | `u8`; `u16` little-endian; `f16` IEEE half little-endian |
| `depth` | 8 (u8); 10, 12, 16 (u16): values on the `depth`-bit lattice scaled to full range, `round(q * 65535 / (2^depth - 1))` |
| `alpha` | `premultiplied`, `straight`, `none` (iff `rgb`) |
| `primaries` | `srgb` (= BT.709), `display-p3`, `rec2020` (D65) |
| `transfer` | `srgb`, `bt709`, `pq`, `hlg`, `linear` (required for `f16`) |
| `reference-white` | nits, default 203 |
| `peak` | nits (`pq`) |

The default record is `rgba u8 8 premultiplied srgb srgb` (the raster
port's display format). The raster port carries the same record, minus
`layout`, `depth` and `peak` (VT-102, docs/raster-backend.md): a backend
declares each non-display value as a capability word and draws only the
units whose format it declares. A frame of a sequence crosses the raster
port with its surface and frame ids and, when nome can prove it, the
previous frame's id and the regions that changed; the built-in redraws only
those regions, byte-identical to a full redraw (VT-105). The `quality`
preset picks the rasteriser: `thumbnail`, `draft` and `preview` an installed
fast backend where it can (the CLI's default is `auto`, Vello on the GPU or
the CPU, VT-107), `review` and `master` always the built-in (VT-101). `f16` converts to and from nome's working values by integer bit
operations. An `rgb` format composites over nothing (`vt-alpha-dropped`
when the frame has transparency). The encoder header also carries
`timecode`, and `finish(stats)` reports frame count, repeats and, for `pq`,
measured MaxCLL/MaxFALL.

Formats `u8 srgb` with the `preview`/`draft`/`thumbnail` presets use the
**display pipeline**: today's 8-bit raster, unchanged bytes. Every other
format uses the **deep pipeline**: the same tape and walk with coverage,
colours, image samples and premultiplied surfaces in Q24 (2^24 = 1.0,
range [0, 128)), products in 64 bits. Large frames are rasterised in
horizontal bands of whole rows (`raster-band-pixels`), byte-identical to
the whole frame. A sequence is streamed through a window of
`clamp(frame-window-bytes / frame bytes, 1, 16)` frames; decoded media is
held in a cache bounded by `media-bytes`.

## 10. Colour — DRAFT (VT-58..VT-63, VT-69, VT-80)

- **Working space**: the output's primaries; values encoded with the sRGB
  curve extended above 1.0 (`compositing=srgb`, the default, CSS's), or
  linear light (`compositing=linear`). Motion blur accumulates in linear
  light in either.
- **CSS colours** pass D1168's boundary with the working gamut as the gamut
  map's destination, kept at Q24. CSS white is reference white; CSS colours
  never exceed it. Gradient sampling tolerance follows the depth.
- **Inputs** (deep frames): PNG `cICP` > `iCCP` > `sRGB` > `gAMA`+`cHRM` >
  untagged sRGB; WebP ICC; decoder frames by their record. ICC evaluation is
  `nome.cms`'s, relative colorimetric. HDR input in an SDR frame is
  tone-mapped by BT.2390's EETF (`vt-hdr-to-sdr`). Display frames are not
  colour-managed.
- **Output transfer**: `srgb` identity; `bt709` = sRGB code values tagged
  BT.709 (`transfer-exact` maps to the BT.1886 inverse); `pq`: 1.0 =
  `reference-white` nits, clamped to `peak`, ST 2084; `hlg`: reference white
  at signal 0.75, BT.2100 OETF; `linear` for `f16`.
- **Quantisation**: deep values reduced to 8, 10 or 12 bits are dithered with
  a fixed 64x64 blue-noise tile, ±0.5 LSB, per-channel offsets, identical in
  every frame; 16-bit and `f16` are rounded; alpha is rounded. The display
  pipeline never dithers.
- **Motion blur** (opt-in): subframes at `t + phase + (k + 1/2) * (angle/360)
  * (D/N) / S`, k = 0..S-1, default phase centring the shutter on `t`; their
  linear-light average, rounded. Equal subframes give the unblurred bytes.
- **Tags**: PNG16 output writes `cICP` (and `iCCP` for SDR); encoders get the
  record and pass it on as container tags.
