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

## Lazy expansion

After the resolve phase, `(nome/lazy-eligibility eng doc)` (a string) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. Vars of `pod.nome` this guide does not describe are not API.
