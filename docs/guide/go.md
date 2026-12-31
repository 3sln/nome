# Go quickstart

Go 1.21 or newer.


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

Run `bb package --host go`. The zip in `dist/go` is a Go module-proxy archive. Extract its module directory and use a local `replace github.com/3sln/nome/go => /absolute/path/to/extracted/module` in your consumer module. Add a requirement for `v<version>`, save `main.go`, and run `go run .`.

```go snippet=go.go
package main

import (
    "os"
    nome "github.com/3sln/nome/go"
)

func main() {
    source, err := os.ReadFile("invoice.html")
    if err != nil { panic(err) }
    engine, err := nome.New(nome.NewConfig())
    if err != nil { panic(err) }
    medium := nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}
    pdf, err := engine.Render(string(source), medium)
    if err != nil { panic(err) }
    if err := os.WriteFile("out.pdf", pdf, 0600); err != nil { panic(err) }
}
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

The staged API leaves `Resolve` to you: `Resolve` is what prepares a document's
pictures, so `Emit` refuses a never-resolved document that has an `img`, an
inline `svg`, or an `object`, `embed`, `video` poster or image `input` naming a
picture, with `resolve-required` (D1494, D1565) instead of
leaving them out -- call `Resolve` before `Project` and `Emit`. `Render` always
resolves.

**nome never panics at its caller** (D1484). `New`, `Render`, the stages
(`Expand`, `ExpandTree`, `Resolve`, `Project`, `Emit`), the compilers, the
`TreeBuilder`'s refusals and `Packs.Answer` return an `error`, which is a
`*nome.Error`: `Kind` says what failed and `Name` names the diagnostic, and
`errors.Is` matches one sentinel per kind -- `nome.ErrLimit` (a bound of the
[generated limits](../limits.md) reached; `Name` is the limit, `pixels-total`),
`nome.ErrRefused` (a named refusal: a conformance profile the document cannot
meet, `pdf-ua-figure-alt`; a pack the render required, `pack-required`),
`nome.ErrTree` (a document that is not a tree; the XHTML compiler's
well-formedness errors are `*nome.XMLError`, which matches it too),
`nome.ErrConfig` (a setting, limit or pack nome does not have),
`nome.ErrExecutor` (`executor-contract`) and `nome.ErrInternal` (a bug in nome:
or a panic in your own expander or resolver; the kind says so and `Stack` holds the stack). `Message` is the sentence
every host prints for that diagnostic. The `Config` setters chain -- the
registrations `Hyphenation`, `Segmentation` and `Pack` and `Resolver` too
(D1534) -- so a refused setting or registration is kept on the config
(`cfg.Err()`, the first one) and returned by `New`. The
engine renders again after any of them.

```go unverified: a fragment; bb limits' errors scenario drives every kind in four hosts
pdf, err := engine.Render(source, medium)
var ne *nome.Error
if errors.As(err, &ne) && ne.Kind == nome.KindRefused {
    log.Printf("refused (%s): %s", ne.Name, ne.Message)
}
```

The inspection accessors the gates read (`Document.Display`, `BoxTree`,
`PaintBoxes` and the others that take `*port.Cells`) are not part of this
promise: they run after the stages succeeded and are for tests.

Engines snapshot configuration and support overlapping renders; each mutable Document needs exclusive access during stages and lazy queries. See [Go execution contexts](../settings.md#concurrent-go-execution).

The first `nome.New` installs a 32 MiB **Go heap floor**: a never-written,
pointer-free allocation the collector counts as live, so a process rendering
many small documents collects about seven times less often (D1289). The floor
itself is never written, so it is address space, not resident pages; the
working heap may grow toward it (~70 MB RSS on a run of small documents
against ~40 MB without). `NOME_GO_HEAP_FLOOR_MB=N` changes it
(`0` turns it off); a process that sets `GOGC` or `GOMEMLIMIT` itself gets no
floor unless it also sets `NOME_GO_HEAP_FLOOR_MB`. Output bytes never depend
on it.

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`Config.Attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the config's entropy source, `crypto/rand` unless
`cfg.Entropy(io.Reader)` replaces it; `cfg.FixedEntropy(seed)` fixes it for tests
only ([encryption](../settings.md#encryption)).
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

```go unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
cfg.Executor(nome.Workers(8)) // or any func(n int, job func(i int)) that runs every i once and joins
```

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

```go unverified: a fragment of a config; bb limits' raster scenario runs these calls in every host
type mine struct{}
func (mine) Name() string                          { return "mine" }
func (mine) Capabilities() []string                { return []string{"fill", "clip", "transform", "glyph-outline"} }
func (mine) Concurrency() string                   { return "concurrent" } // or "serial"
func (mine) Open() (nome.RasterSession, error)     { return &session{}, nil }

type session struct{ /* resources by id */ }
func (s *session) Define(r nome.RasterResource) error          { /* keep r.Words / r.Data by r.ID */ return nil }
func (s *session) Render(u nome.RasterUnit, dst []byte) error  { /* draw u.Tape into dst in u.Format */ return nil }
func (s *session) RasterNotice(note string)                    { log.Print(note) } // optional
func (s *session) Close() error                                { return nil }

cfg.RasterBackend(mine{}) // nome.TapeBackend() is the built-in behind the port
cfg.Setting("quality", "draft") // thumbnail, draft and preview use the backend; review and master never do
```

A backend makes one session a render (or a scene); nome defines each font, image, picture and gradient once a session, by its content hash, before the first unit that uses it. A unit -- a PNG page, a raster island of a PDF or SVG page, or a filter primitive -- whose drawing and frame format the backend declares is drawn by it under the `thumbnail`, `draft` and `preview` presets; any other, and every unit under `review` and `master`, is drawn by the built-in rasteriser, and the session hears one sentence a unit saying which and why. `Render` fills `dst` with Width x Height x 4 samples in `u.Format`; a unit with `u.Damage` set is the next frame of a sequence, and `dst` already holds the previous frame, outside whose regions nothing changed. A failing backend fails the render with the named error `raster-backend-failed`, with no retry on the built-in. Output identity is per backend: the built-in's bytes are the reference, and the built-in behind the port (`builtin-tape`) gives exactly them ([raster backends](../raster-backend.md)).

## Writing to a stream

`RenderTo` writes the PDF to an `io.Writer` as it is made instead of answering
it (BG1a, D1623): the same bytes as `Render`, without the whole file in memory.
Each page's content stream reaches the writer as its 64-page window is deflated,
before later pages are painted; the fonts and the page tree come last (D1630).
An imposed job's page streams wait in a `Spill` for their sheets; the default is
memory, and the library never writes to disk itself.

```go unverified: bb limits' sink scenario runs these calls in every host
f, _ := os.Create("out.pdf")
w := bufio.NewWriter(f)
err := engine.RenderTo(w, source, medium) // or EmitTo(w, projection, doc)
if err == nil { err = w.Flush() }
cfg.Spill(func() (nome.Spill, error) { f, err := os.CreateTemp("", "nome-spill"); return f, err }) // optional: on disk
```

A writer that fails is the error `sink-failed` (`ErrRefused`; `errors.Unwrap`
is the writer's error), a spill that fails `spill-failed`; the writer may then
hold a prefix of the file. A spill that is an `io.Closer` is closed after its
emission (remove a temporary file yourself). See [SPEC 2.3](../../SPEC.md).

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
`pk.Required(true)`: a render with a request that ended without its bytes returns the
error `pack-required: NOTE | NOTE` (`ErrRefused`). A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```go unverified: a sketch of the calls; bb packs drives them in every binding
pk := nome.DefaultPacks() // AUTO, the HTTP fetcher, the nome command's cache
pk.OnPackNeeded(func(r nome.PackRequest) nome.PackDecision {
    if !r.Redistributable { // GPL/LGPL: show r.Licence and r.URLs, ask the user
        return nome.PackDecision{Action: nome.PackDecline}
    }
    return nome.PackDecision{Action: nome.PackFetch}
})
pk.OnPackStatus(func(s nome.PackStatus) { log.Println(s.Pack, s.State, s.Source) })
cfg := nome.NewConfig().Packs(pk)
engine, err := nome.New(cfg) // and pdf, err := engine.Render(source, medium)
for _, n := range pk.TakeNotes() { log.Println(n) } // pack-declined:...; fallback: ...
```

A CMYK or PDF/X job with no `OutputIntent` asks for its press profile the
same way (D1488; `r.Kind == "icc"`, FOGRA51 unless `output-condition` names
another; [settings](../settings.md#cmyk-and-pdfx)). A handler may provide a
`PackSource` -- `io.ReaderAt` and `Size()`, such as an `*io.SectionReader` --
instead of bytes, holding the `.icc`, `.icm` or the publisher's `.zip`:
`nome.PackDecision{Action: nome.PackProvide, Source: io.NewSectionReader(f, 0, size)}`.
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).

The library's version is `nome.Version()` (version.edn's, as the module was packaged; D1536).

## Generators

A **generator** is a data-driven expander for a custom element (BG3a, D1698;
[SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)):
`cfg.Generator(tag, open, nome.GenOptions{Token, Replayable})` with `open func(*nome.Context) (nome.Frame, nome.Generator, error)` and the `nome.Generator` interface `Next(want int) (chunk string, ok bool, err error)` / `Close() error`. Its open function is called with the element's context and answers a
frame -- the `head` and `tail` of the element's shadow root, e.g.
`<style>…</style><table><thead>…</thead><tbody>` and `</tbody></table>` -- and
a row source, whose `Next` is pulled for chunks of rows until it says they have
ended. `want` is a hint, about one and a half pages of rows. The rows go into
the shadow root only, between the head and the tail, so the generator ships its
own sheet in `head`; the PDF is byte for byte the same document with the rows
written as a declarative shadow root.

- `Close` runs exactly once for every row source open answered: after the
  last chunk, after an error and after a refusal alike.
- An error from `open`, `Next` or `Close` is the `*nome.Error` `generator-failed` (`refused`), naming the tag and the place
  (`failed at chunk 3`, `failed opening`, `failed closing`); the embedder's error is its cause (`errors.Is`, `errors.Unwrap`).
- Each chunk is read once a render (memoised: the render a `Packs` answer runs again replays the chunks; with `Replayable: true` nome keeps nothing and opens the generator again for each pass).
- Every byte of the frames and chunks counts against the
  [`generated-bytes` limit](../limits.md) (default 1 GiB) and every chunk
  against the `work` gas, so a source that never ends is refused by name.

The financial report from a row source, an in-memory list standing in for a
database cursor (2,000 rows, 37 pages):

```go unverified: compiled and run in D1698; bb limits' generators scenario drives this API in every host
package main

import (
	"fmt"
	"html"
	"os"
	"strings"

	nome "github.com/3sln/nome/go"
)

// A ledger row, as a database cursor scans it.
type Row struct {
	Code, Name string
	Q          [4]int64 // cents
}

// cursor stands in for *sql.Rows: an in-memory slice read in order.
type cursor struct {
	rows []Row
	at   int
}

func query(year string) *cursor {
	var rows []Row
	for i := 0; i < 2000; i++ {
		rows = append(rows, Row{Code: fmt.Sprintf("%04d", 1000+i), Name: fmt.Sprintf("Account %d", i),
			Q: [4]int64{int64(i * 1234), int64(-i * 77), int64(i * 501), int64(i * 9)}})
	}
	return &cursor{rows: rows}
}

func money(c int64) string {
	neg := c < 0
	if neg {
		c = -c
	}
	s := fmt.Sprintf("%d.%02d", c/100, c%100)
	if neg {
		return "(" + s + ")"
	}
	return s
}

const head = `<style>
table { border-collapse: collapse; width: 100% }
th, td { padding: 1px 4px; white-space: nowrap }
td.n { text-align: right; font-variant-numeric: tabular-nums }
tr:nth-child(even) td { background: #f4f4f4 }
thead { display: table-header-group }
</style><table><thead><tr><th>Code</th><th>Account</th><th>Q1</th><th>Q2</th><th>Q3</th><th>Q4</th><th>FY</th></tr></thead><tbody>`
const tail = `</tbody></table>`

// ledger is the generator: want rows a chunk from the cursor.
type ledger struct{ cur *cursor }

func (l *ledger) Next(want int) (string, bool, error) {
	var b strings.Builder
	for i := 0; i < want && l.cur.at < len(l.cur.rows); i++ {
		r := l.cur.rows[l.cur.at]
		l.cur.at++
		fy := r.Q[0] + r.Q[1] + r.Q[2] + r.Q[3]
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td class="n">%s</td><td class="n">%s</td><td class="n">%s</td><td class="n">%s</td><td class="n">%s</td></tr>`,
			html.EscapeString(r.Code), html.EscapeString(r.Name),
			money(r.Q[0]), money(r.Q[1]), money(r.Q[2]), money(r.Q[3]), money(fy))
	}
	return b.String(), b.Len() > 0, nil
}

func (l *ledger) Close() error { return nil } // rows.Close() for a real cursor

func main() {
	cfg := nome.NewConfig().Generator("x-ledger", func(ctx *nome.Context) (nome.Frame, nome.Generator, error) {
		cur := query(ctx.Attr("year")) // db.Query(`SELECT ... WHERE year = $1`, ...)
		return nome.Frame{Head: head, Tail: tail}, &ledger{cur: cur}, nil
	}, nome.GenOptions{Token: "ledger@1"})
	engine, err := nome.New(cfg)
	if err != nil {
		panic(err)
	}
	source := `<!doctype html><html lang="en"><head><title>Annual report</title></head>` +
		`<body><h1>Annual report 2026</h1><x-ledger year="2026"></x-ledger></body></html>`
	medium := nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}
	pdf, err := engine.Render(source, medium)
	if err != nil {
		panic(err) // a *nome.Error: generator-failed, generated-bytes, work ...
	}
	if err := os.WriteFile("report.pdf", pdf, 0600); err != nil {
		panic(err)
	}
}
```

## Lazy expansion

After the resolve phase, `doc.LazyEligibility(eng)` (a `string`) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. The runtime package the generated code calls is `internal/port` in the published module, so nothing outside it can import it. The layout-inspection methods the gates read (`Document.Display`, `BoxTree`, `BoxAt`, `LayoutFacts`, `TextPass`, `PaintBoxes`, `Marshal`, `Unmarshal`, `Projection.DisplayList`, `LayoutWork`, `TextCache`, `Rounds`, `BandPins`, `BandRelaxed`, `Config.SettingOf`), the eager-window oracle's methods (`Engine.EwPrepare`, `EwRender`, `Document.EwGroups`, `EwWindow`, `EwDiff`, `EwDiffTree`, D1890; the window loop's `Engine.EwLoopRender`, `EwLoopRenderTo`, `Document.EwFeatures`, `EwDocFlags`, D1897) and `QuirksSheet`, `HintsSheet` and `EncodingSheet` stay exported, because nome's gates live in other packages, and say `Internal:` in their doc comments.
