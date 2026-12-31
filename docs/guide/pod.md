# Babashka / Clojure pod quickstart

Babashka and the native pod archive matching your platform.


Packages are **not published yet**. The instructions here consume local `bb package`
artifacts at the version `version.edn` names (`<version>` below); no registry install is implied.
See [the install table](../../README.md#install) for planned registry coordinates.
Package assembly requires the corresponding toolchain; [releasing](../releasing.md)
lists the complete maintainer setup.

Copy [the invoice HTML](../../examples/invoice/index.html) into your working
directory as `invoice.html`. The program renders it using bundled fonts and writes
`out.pdf` (C++ uses `out-cpp.pdf`). Try [the report](../../examples/report/index.html)
by copying it to the same input name. No file or HTTP resolver is needed because
both documents contain their styles and use bundled fonts.

Run `bb package --host pod` and extract the archive from `dist/pod`. Set `NOME_POD` to the absolute path of its `nome-pod` executable. Save `consumer.clj` and run `bb consumer.clj`.

```clojure snippet=pod.clj
(require '[babashka.pods :as pods])
(pods/load-pod (System/getenv "NOME_POD"))
(require '[pod.nome :as nome])

(let [engine (nome/engine (nome/config))
      medium (nome/medium (* 794 64) (* 1123 64) (* 1123 64) 0 0)
      hex (nome/render engine (slurp "invoice.html") medium)
      bytes (byte-array
             (map #(unchecked-byte (Integer/parseInt (apply str %) 16))
                  (partition 2 hex)))]
  (with-open [out (java.io.FileOutputStream. "out.pdf")]
    (.write out bytes)))
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

The pod exposes config, engine, medium, render and the staged operations every SDK has: `expand`, `resolve`, `project` (a projection handle) and `emit` (`(emit engine projection doc)`, D1534; `projection-drop` frees one). render and emit return hexadecimal PDF bytes; the snippet decodes them before writing. Keep the pod process alive while handles are in use. Resource resolution in the staged protocol remains client-controlled.

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`config-attach` embeds a text file (Factur-X with `factur-x` and `PDF/A-3b`),
and `encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the platform's CSPRNG; `(config-fixed-entropy cfg "seed")`
fixes the source for tests only ([encryption](../settings.md#encryption)).
`(config-hyphenation cfg "pl" "pat" hex)`, `(config-segmentation cfg "lo" "icu"
hex)` and `(config-pack cfg hex)` register a hyphenation dictionary, a word list
and a resource pack from hex bytes, as every binding does; a refusal is an
error with kin's reason.
See [settings](../settings.md), the [generated limits](../limits.md),
[fonts](../fonts.md) and [resolver security](../security.md). External resource
schemes are opt-in. Pin resource bytes and keep bundled fonts for the
[determinism promise](../determinism.md).

`bb docs --check` compiles and executes the exact displayed source against
the local packaged artifact and compares its PDF with the checked-in invoice.
Platform-specific install commands above are instructions, not a claim of
executed Windows/Linux validation.

## Threads

A long document's independent units run on the config's executor (PP0, D1472):

```clojure unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
(config-threads cfg 8)
```

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

Register a [raster backend](../raster-backend.md) with
`(nome/config-raster-backend cfg name ["fill" "transform"])` before building
the engine. Start a render with `(nome/raster-start "render" [engine html medium])`
or an emission with `(nome/raster-start "emit" [engine projection doc])`.
The engine runs serially while the client owns the message loop. The backend's
session is opened at the render's first raster unit and closed when the render
ends; both are implied, and every request carries the session's number.

- A reply with `:kind "raster-define"` contains a `:raster-define` map with
  `:backend`, `:session`, `:id` (the content id, a decimal string), `:kind`
  (`font`, `image`, `picture`, `gradient`, `empty`), `:width`, `:height`,
  `:flags` and `:data` (hex). Acknowledge with `(nome/raster-answer nil)`, or
  fail with `(nome/raster-answer nil reason)`. Each id is defined once, before
  the first unit that names it.
- A reply with `:kind "raster"` contains a `:raster` map with `:backend`,
  `:session`, `:kind` (`png-page`, ...), `:index`, `:width`, `:height`,
  `:dpi`, `:format` (`:sample`, `:alpha`, `:primaries`, `:transfer`,
  `:referenceWhite`, `:compositing`), `:surface` and `:frame` (decimal
  strings; `"0"` outside a sequence), `:damage` (nil, or `:previous` and
  `:regions` as `[x0 y0 x1 y1]`), `:size` (the answer's byte count: width x
  height x 4 samples), `:tape` (hex) and, with a damage hint, `:pixels` (hex,
  the previous frame, which the answer replaces whole). Answer with
  `(nome/raster-answer pixels-hex)`, or use `(nome/raster-answer nil reason)`
  to fail with `raster-backend-failed`.
- A reply with `:kind "done"` contains the ordinary hex result in `:done`.
- Each reply carries `:notices` since the last reply, including why
  capabilities sent a unit to the built-in.

Answer the pending raster request before invoking another var. The pod
refuses a request after 300 seconds without a reply. An empty backend name
restores the built-in for subsequently created engines.

## Pack requests

A render whose warnings name a missing hyphenation dictionary, word list or
font can ask for it from nome's pinned catalogue (D1462; emon's pack SDK in
nome's names). The default asks nothing; give the config a `Packs` to answer:
the hook fetches, provides bytes, declines or defers each request; every byte
is checked against the request's size and SHA-256; what is obtained is
cached (the `nome` command's cache) and the document rendered again, and what
is not falls back with a note. A request whose `redistributable` is false is
copyleft-only and the end user's choice: show its licence and URL. See
[settings](../settings.md#pack-requests).

To fail instead of falling back (D1473), make the handler required with
`true` as `config-packs`' seventh argument: a render with a request that ended without its bytes fails with
`pack-required: NOTE | NOTE`. A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```clojure unverified: a sketch of the calls; bb packs drives them in every binding
(pod.nome/config-packs cfg "auto" "ship" nil [] false) ; fetch what nome may ship, decline the rest
;; render, then:
(pod.nome/config-pack-log cfg) ; {"log" [...] "notes" [...]}
(pod.nome/config-pack-status cfg) ; {"summary" "packs: 3 requested, 2 served (1 cached), ..." "status" "<JSON snapshot>"}
```

## Generators

The client owns the expansion loop, so a **generator** (BG3b, D1706;
[SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)) is the client's row source and five vars:
`(nome/config-generator cfg tag token)` registers the tag (as
`config-expander` does); when `driver-next` names its element, open your
source and call `(nome/generator-open eng doc el head tail state)` with the
frame, then `(nome/generator-chunk eng doc el chunk)` for each chunk -- each
answers `want`, the rows nome would like next, and charges the chunk against
`generated-bytes` and `work` under the engine's limits (a breach is the call's
error) -- close your source and call `(nome/generator-apply dr doc el)`. When
the source fails, close it and call `(nome/generator-failed doc el at cause)`
(`at` the chunk index, `"opening"` or `"closing"`), whose error is the
`generator-failed` refusal in kin's words. Close is yours on every path
(`finally`). The PDF is the same rows written as a declarative shadow root,
byte for byte (`bb pod`).

```clojure unverified: a sketch; bb pod's generator client (kin/scripts/pod, D1706) runs this shape
(let [src (open-cursor db)]
  (try
    (loop [want (nome/generator-open eng doc el head tail "")]
      (when-let [chunk (next-rows src want)]
        (recur (nome/generator-chunk eng doc el chunk))))
    (finally (close-cursor src)))
  (nome/generator-apply dr doc el))
```

## Lazy expansion

After the resolve phase, `(nome/lazy-eligibility eng doc)` (a string) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. Vars of `pod.nome` this guide does not describe are not API.
