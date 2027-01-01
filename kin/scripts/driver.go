package main

// nome-driver: ONE black-box CLI over the embedder API (SPEC §8), whose every
// output is SPEC §9.1's integer stream and nothing else.
//
// WHY A DRIVER RATHER THAN A HARNESS PER GATE. A harness is a `main` that
// wires the stages itself and then FORMATS an answer -- a percentage, a
// `%q`, a JSON row. That formatting is the reason a gate runs in one
// language: `fmt.Printf("%.1f%%")` is Go's and has no meaning in the other
// three, so an arm in Rust would be a second program that has to be kept
// saying the same thing. A driver that writes ONLY integers has nothing to
// keep in step: two builds of it are compared with `cmp`, and the assertions
// live in a bb script that reads the integers.
//
// IT IS NOT A NEW API. Everything below goes through what SPEC §8 already
// exposes -- `Config`, `Engine.Expand`, `Document.Resolve`, `Document.Marshal`
// -- and then reads the bundle back with `nome.bundle`, which is kin and so is
// the same code in four languages. The only host-written parts are argument
// parsing, reading a file, and splitting a string of decimals into a `Cells`.
//
// `--root` IS A RESOLVER, NOT A BYPASS. SPEC §5.3 says every URL reaches the
// registry and is dispatched by scheme; a filesystem root is one resolver
// registered for one scheme, so the cache (rule 4), the parsed-form cache
// (rule 7) and the byte limits (§5.5) all still apply, and `--calls` prints
// how many times the resolver was actually entered so `fetch once` stays
// observable from outside.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"nome/annot"
	"nome/bidi"
	"nome/boxtree"
	"nome/bundle"
	"nome/cascade"
	"nome/computed"
	"nome/csstokens"
	"nome/display"
	"nome/docurl"
	"nome/dom"
	"nome/expand"
	"nome/flat"
	"nome/graphemes"
	"nome/linebreak"
	"nome/logical"
	"nome/marker"
	nomeapi "nome/nome"
	"nome/normalize"
	"nome/port"
	"nome/propname"
	"nome/registry"
	"nome/resources"
	"nome/selectors"
	"nome/sheet"
	"nome/slots"
	"nome/srcset"
	"nome/tags"
	"nome/tokens"
	"nome/tree"
	"nome/url"
	"nome/vectorref"
	"nome/wm"
	"nome/words"
)

type opts struct {
	stage string
	// pseudo names a PSEUDO-ELEMENT, and `--stage=winner` then answers what
	// the cascade decided for it rather than for the element. A corpus case
	// carries the name (`"pseudo": "before"`) and nothing else changes: same
	// element, same properties, same empty answer where nothing won. D773.
	pseudo string
	base   string
	root   string
	ua     bool
	vw, vh int32
	on     string
	props  []string
	sheets [][2]string // origin, path
	calls  bool
	input  string
	kind   string
	// settings are `--setting=<name>=<value>`, each a `Config.Setting`
	// (SPEC 2.2's job settings; `extensions=on` for SPEC 12.2's names).
	settings [][2]string
	// VT1 `--stage=scene`: `--timeline=<path>` (else the document's own),
	// `--at=<t>,<t>,...` the batch's times, `--frame-setting=<name>=<value>`
	// the batch's settings.
	timeline string
	at       string
	frame    [][2]string
	// VT5: `--sequence=<range>@<fps>` (either may be empty) encodes the
	// scene's sequence with every built-in encoder; `--encode-out=<prefix>`
	// also writes <prefix>.gif, .apng and .png for `vtdecode.py`.
	sequence  string
	encodeOut string
	// VT6: `--decoder=test` installs the test-pattern MediaDecoder
	// (testDecoder), the same in every driver and the JavaScript SDK's.
	decoder string
	// VT7: `--audio=<range>@<fps>` prints the sequence's audio plan (`audio
	// <line>` a line of its JSON) and each source's bytes (`audio-source
	// INDEX LEN FNV`), as Scene.Audio answers them.
	audio string
}

func die(msg string) {
	fmt.Fprintln(os.Stderr, "driver: "+msg)
	os.Exit(2)
}

func parseArgs(argv []string) opts {
	o := opts{stage: "bundle", ua: true, vw: 800 * 64, vh: 600 * 64}
	for _, a := range argv {
		switch {
		case strings.HasPrefix(a, "--stage="):
			o.stage = a[8:]
		case strings.HasPrefix(a, "--pseudo="):
			o.pseudo = a[9:]
		case strings.HasPrefix(a, "--base="):
			o.base = a[7:]
		case strings.HasPrefix(a, "--root="):
			o.root = a[7:]
		case a == "--no-ua":
			o.ua = false
		case a == "--calls":
			o.calls = true
		case strings.HasPrefix(a, "--vw="):
			o.vw = atoi32(a[5:])
		case strings.HasPrefix(a, "--vh="):
			o.vh = atoi32(a[5:])
		case strings.HasPrefix(a, "--on="):
			o.on = a[5:]
		case strings.HasPrefix(a, "--prop="):
			o.props = append(o.props, a[7:])
		case strings.HasPrefix(a, "--kind="):
			o.kind = a[7:]
		case strings.HasPrefix(a, "--sheet="):
			// --sheet=<origin>=<path>
			rest := a[8:]
			i := strings.Index(rest, "=")
			if i < 0 {
				die("--sheet wants <origin>=<path>")
			}
			o.sheets = append(o.sheets, [2]string{rest[:i], rest[i+1:]})
		case strings.HasPrefix(a, "--timeline="):
			o.timeline = a[11:]
		case strings.HasPrefix(a, "--at="):
			o.at = a[5:]
		case strings.HasPrefix(a, "--sequence="):
			o.sequence = a[11:]
		case strings.HasPrefix(a, "--encode-out="):
			o.encodeOut = a[13:]
		case strings.HasPrefix(a, "--decoder="):
			o.decoder = a[10:]
		case strings.HasPrefix(a, "--audio="):
			o.audio = a[8:]
		case strings.HasPrefix(a, "--frame-setting="):
			rest := a[16:]
			i := strings.Index(rest, "=")
			if i < 0 {
				die("--frame-setting wants <name>=<value>")
			}
			o.frame = append(o.frame, [2]string{rest[:i], rest[i+1:]})
		case strings.HasPrefix(a, "--setting="):
			rest := a[10:]
			i := strings.Index(rest, "=")
			if i < 0 {
				die("--setting wants <name>=<value>")
			}
			o.settings = append(o.settings, [2]string{rest[:i], rest[i+1:]})
		case strings.HasPrefix(a, "--"):
			die("unknown flag " + a)
		default:
			o.input = a
		}
	}
	// `--stage=rows` READS ITS CORPUS FROM STDIN and has no document, which
	// is the one stage that is not about a `Document` at all. `--stage=
	// consume` reads a serialized `Document` from stdin, which is the one
	// stage that has a document and no HTML -- SPEC §9.1's own shape.
	if o.input == "" && o.stage != "rows" && o.stage != "consume" {
		die("no input document")
	}
	return o
}

func atoi32(s string) int32 {
	n, err := strconv.Atoi(s)
	if err != nil {
		die("not a number: " + s)
	}
	return int32(n)
}

func originOf(name string) int32 {
	switch name {
	case "ua":
		return cascade.OrUa()
	case "user":
		return cascade.OrUser()
	case "author":
		return cascade.OrAuthor()
	}
	die("unknown origin " + name)
	return 0
}

// rootResolver is the filesystem registered as ONE SCHEME'S resolver.
//
// THE MAPPING IS BY PREFIX and the prefix is the base URL, so a document at
// `https://example.org/d/` with `--root=X` reads `https://example.org/d/a/b`
// out of `X/a/b`. A reference that escapes the base is ABSENT rather than an
// error, which is what a resolver that does not hold something says.
func rootResolver(base, root string) func(string) resources.Outcome {
	return func(u string) resources.Outcome {
		rel, ok := strings.CutPrefix(u, base)
		if !ok || rel == "" || strings.Contains(rel, "..") {
			return resources.Outcome{Kind: resources.Absent}
		}
		if os.Getenv("NOME_SVG_HTTP") == "1" {
			b, err := exec.Command("curl", "--silent", "--fail", "--max-time", "10", "--", u).Output()
			if err != nil {
				return resources.Outcome{Kind: resources.Absent}
			}
			return resources.Outcome{Kind: resources.Found, Bytes: b}
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return resources.Outcome{Kind: resources.Absent}
		}
		return resources.Outcome{Kind: resources.Found, Bytes: b}
	}
}

func schemeOf(u string) string {
	s, _, ok := strings.Cut(u, ":")
	if !ok {
		return ""
	}
	return s
}

// cellsOf turns a bundle's text back into the arena `nome.bundle` reads.
// The bundle's own header says this is the host's job: splitting on
// whitespace is trivial in every target and knowing what the integers MEAN
// is not.
func cellsOf(text string) *port.Cells {
	c := port.NewCells()
	for _, f := range strings.Fields(text) {
		n, err := strconv.Atoi(f)
		if err != nil {
			die("the bundle held something that is not an integer: " + f)
		}
		port.CellsPush(c, int32(n))
	}
	return c
}

func loadSection(bn *port.Cells, kind, nth int32) *port.Cells {
	c := port.NewCells()
	bundle.BnLoad(c, bn, kind, nth)
	return c
}

func copySection(sb *strings.Builder, bn *port.Cells, kind, nth int32) {
	bundle.BnSection(sb, kind, loadSection(bn, kind, nth))
}

// ---------------------------------------------------------------- the DOM

func textEq(text *port.Cells, at, span int32, want string) bool {
	if span != int32(len(want)) {
		return false
	}
	for i := int32(0); i < span; i++ {
		if port.CellsAt(text, at+i) != int32(want[i]) {
			return false
		}
	}
	return true
}

func attrOf(nodes, attrs, text *port.Cells, el int32, want string) (int32, int32, bool) {
	for a := dom.NodeAt(nodes, el, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
		if textEq(text, dom.AttrAt(attrs, a, dom.AfName()),
			dom.AttrAt(attrs, a, dom.AfNameSpan()), want) {
			return dom.AttrAt(attrs, a, dom.AfValue()),
				dom.AttrAt(attrs, a, dom.AfValueSpan()), true
		}
	}
	return 0, 0, false
}

// byID walks the node arena rather than the tree, because the arena IS the
// document order and a walk that followed `first`/`next` would have to know
// about shadow roots to see into them.
func byID(nodes, attrs, text *port.Cells, want string) int32 {
	n := port.CellsLen(nodes) / dom.NodeStride()
	for el := int32(0); el < n; el++ {
		if dom.NodeAt(nodes, el, dom.NfKind()) != dom.NkElement() {
			continue
		}
		at, span, ok := attrOf(nodes, attrs, text, el, "id")
		if ok && textEq(text, at, span, want) {
			return el
		}
	}
	return -1
}

// ------------------------------------------------------------- the winner

// declValue is the winning declaration's value as it was WRITTEN, and it is a
// walk over the tokens rather than one byte span.
//
// A shorthand may leave a value that has no contiguous source text --
// `border-radius: 1px 2px / 8px 9px` gives `border-top-left-radius` two
// tokens that are not adjacent in the stylesheet and are COPIES appended to
// the end of the arena. So each token contributes its own bytes and a SPACE
// is written wherever two are not adjacent in the source, which is exactly
// the seam where a copy was made.
func declValue(out, decls, toks, src *port.Cells, d int32) {
	from := sheet.DeclAt(decls, d, sheet.DfValue())
	to := sheet.DeclAt(decls, d, sheet.DfValueEnd())
	if from >= to {
		return
	}
	prevEnd := int32(-1)
	for i := from; i < to; i += 3 {
		if port.CellsAt(toks, i) >= 25 {
			continue
		}
		at := port.CellsAt(toks, i+1)
		span := port.CellsAt(toks, i+2)
		if prevEnd >= 0 && at != prevEnd {
			port.CellsPush(out, ' ')
		}
		for j := at; j < at+span; j++ {
			port.CellsPush(out, port.CellsAt(src, j))
		}
		prevEnd = at + span
	}
	trim(out)
}

func trim(c *port.Cells) {
	n := port.CellsLen(c)
	for n > 0 && isSpace(port.CellsAt(c, n-1)) {
		n--
	}
	port.CellsDrop(c, n)
	// AND THE FRONT, by shifting: a `Cells` has no way to drop from the
	// head, so the kept run is copied down over the dropped one.
	lead := int32(0)
	for lead < n && isSpace(port.CellsAt(c, lead)) {
		lead++
	}
	if lead == 0 {
		return
	}
	for i := lead; i < n; i++ {
		port.CellsSet(c, i-lead, port.CellsAt(c, i))
	}
	port.CellsDrop(c, n-lead)
}

// THE EXECUTOR UNDER STRESS (PP0, D1472): `--stage=stress` renders the
// document twelve times AT ONCE, each on an engine of its own with one of four
// executors (serial, the stock pool at 2, 3 and 8 workers) and one of two n-up
// settings, twice each, and every PDF must be its settings' serial bytes. The
// two references must differ, or a crossed setting would not show.
func stress(src string, o opts) {
	medium := nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}
	build := func(threads int, up string) *nomeapi.Engine {
		cfg := nomeapi.NewConfig()
		cfg.ViewportWidth, cfg.ViewportHeight = o.vw, o.vh
		cfg.BaseURL = o.base
		cfg.Setting("imposition", "cut").Setting("n-up", up)
		if o.root != "" {
			cfg.Resolver(schemeOf(o.base), rootResolver(o.base, o.root))
		}
		if threads > 1 {
			cfg.Executor(nomeapi.Workers(threads))
		}
		return mustNome(nomeapi.New(cfg))
	}
	want := map[string][]byte{"1": mustNome(build(0, "1").Render(src, medium)), "2": mustNome(build(0, "2").Render(src, medium))}
	if bytes.Equal(want["1"], want["2"]) {
		die("stress: n-up 1 and 2 print the same bytes, so a crossed setting would not show")
	}
	const renders = 12
	fails := make([]string, renders)
	var wg sync.WaitGroup
	for j := 0; j < renders; j++ {
		wg.Add(1)
		go func(j int) {
			defer wg.Done()
			threads, up := []int{0, 2, 3, 8}[j%4], []string{"1", "2"}[j/4%2]
			defer func() {
				if r := recover(); r != nil {
					fails[j] = fmt.Sprintf("render %d (threads %d, n-up %s): %v", j, threads, up, r)
				}
			}()
			e := build(threads, up)
			for k := 0; k < 2; k++ {
				if !bytes.Equal(mustNome(e.Render(src, medium)), want[up]) {
					fails[j] = fmt.Sprintf("render %d (threads %d, n-up %s) changed bytes", j, threads, up)
					return
				}
			}
		}(j)
	}
	wg.Wait()
	for _, f := range fails {
		if f != "" {
			die("stress: " + f)
		}
	}
	fmt.Printf("stress ok: %d renders at once, serial and 2/3/8 workers, n-up 1 and 2, each its settings' serial bytes\n", renders)
}

func isSpace(v int32) bool {
	return v == ' ' || v == '\t' || v == '\n' || v == '\r' || v == '\f'
}

// winner is the OVERALL winner's (sheet, decl) for one element and one
// property row, or (-1, -1). `vf-overall` is 1 for the overall winner, 0 for
// an origin's own and 2 for a layer's, and only the first is the cascade's
// answer.
func winner(style *port.Cells, el, row int32) (int32, int32) {
	n := computed.SvCount(style)
	for r := int32(0); r < n; r++ {
		if computed.SvAt(style, r, computed.VfEl()) != el ||
			computed.SvAt(style, r, computed.VfProp()) != row ||
			computed.SvAt(style, r, computed.VfOverall()) != 1 {
			continue
		}
		return computed.SvAt(style, r, computed.VfSheet()),
			computed.SvAt(style, r, computed.VfDecl())
	}
	return -1, -1
}

// ------------------------------------------------------------------ main

func main() {
	o := parseArgs(os.Args[1:])
	if o.stage == "rows" {
		rows(o.kind)
		return
	}
	// THE CORPUS §9.1 ACTUALLY NAMES. Every other stage here is handed HTML
	// and runs stage 0 and stage 1 before it can answer, so what it compares
	// includes the PARSER and, with `--root`, the resolver. A serialized
	// `Document` has been through both already: it "already holds its
	// resources", which is §9.1's phrase and its whole argument -- a
	// difference this reports is a difference in nome and never in its
	// surroundings. D596.
	if o.stage == "consume" {
		d, err := nomeapi.Unmarshal(readAll())
		if err != nil {
			die("stdin is not a bundle this build can read: " + err.Error())
		}
		fmt.Print(d.Marshal())
		return
	}
	src, err := os.ReadFile(o.input)
	if err != nil {
		die(err.Error())
	}

	if o.stage == "vector" {
		out := port.NewCells()
		if vectorref.VrPdf(src, out) != 1 {
			die("vector fixture refused")
		}
		fmt.Print(port.CellsLen(out))
		for i := int32(0); i < port.CellsLen(out); i++ {
			fmt.Printf(" %d", port.CellsAt(out, i))
		}
		return
	}

	if o.stage == "stress" {
		stress(string(src), o)
		return
	}

	var cfg *nomeapi.Config
	if o.ua {
		cfg = nomeapi.NewConfig()
	} else {
		// `Config` WITHOUT THE USER-AGENT SHEET, which is the one thing
		// `NewConfig` adds that a stage-level comparison does not want --
		// and the composite literal is how the Go half says so, the way
		// `Config::default()` is how the Rust half does.
		cfg = &nomeapi.Config{ViewportWidth: 800 * 64, ViewportHeight: 600 * 64,
			RootFontSize: 16 * 64, DevicePixelRatio: srcset.SsOne()}
	}
	cfg.ViewportWidth, cfg.ViewportHeight = o.vw, o.vh
	for _, kv := range o.settings {
		cfg.Setting(kv[0], kv[1])
	}
	cfg.BaseURL = o.base
	// NOME_THREADS=N (PP0, D1472): the stock executor at N workers for the
	// render's independent units, the drivers' poke for the serial/parallel
	// compare (the same four lines in every driver); the library reads no
	// environment variable for it. Unset, 0 and 1 are serial.
	if v, ok := os.LookupEnv("NOME_THREADS"); ok {
		if k, err := strconv.Atoi(v); err == nil && k > 1 {
			cfg.Executor(nomeapi.Workers(k))
		}
	}
	// NOME_FIXED_ENTROPY=seed (D1415): the config's fixed random source, which
	// the drivers set and the library itself never reads from the environment.
	if v, ok := os.LookupEnv("NOME_FIXED_ENTROPY"); ok {
		seed, _ := strconv.ParseInt(v, 10, 64)
		cfg.FixedEntropy(seed)
	}
	// NOME_JOB_SETTINGS=name=value;... and NOME_OUTPUT_INTENT=path (D1377):
	// the string settings and the press profile of a CMYK / PDF/X job, the
	// same four lines in every driver so the four hosts render one job.
	for _, spec := range strings.Split(os.Getenv("NOME_JOB_SETTINGS"), ";") {
		if i := strings.Index(spec, "="); i > 0 {
			cfg.Setting(spec[:i], spec[i+1:])
		}
	}
	if path := os.Getenv("NOME_OUTPUT_INTENT"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			die(err.Error())
		}
		cfg.OutputIntent(b)
	}
	// NOME_FONT_PACKS=name=path;name=path registers optional font packs (B9).
	for _, spec := range strings.Split(os.Getenv("NOME_FONT_PACKS"), ";") {
		if i := strings.Index(spec, "="); i > 0 {
			b, err := os.ReadFile(spec[i+1:])
			if err != nil {
				die(err.Error())
			}
			cfg.FontPack(spec[:i], b)
		}
	}
	// NOME_PACKS=path;... registers resource packs (B15).
	for _, path := range strings.Split(os.Getenv("NOME_PACKS"), ";") {
		if path == "" {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			die(err.Error())
		}
		if err := cfg.Pack(b).Err(); err != nil {
			die(err.Error())
		}
	}
	// NOME_HYPHENATION=tag=format:path;... registers hyphenation
	// dictionaries (B15): `sv=tex:test/hyphen/tex/hyph-sv.tex`.
	for _, spec := range strings.Split(os.Getenv("NOME_HYPHENATION"), ";") {
		i := strings.Index(spec, "=")
		j := strings.Index(spec, ":")
		if i > 0 && j > i {
			b, err := os.ReadFile(spec[j+1:])
			if err != nil {
				die(err.Error())
			}
			if err := cfg.Hyphenation(spec[:i], spec[i+1:j], b).Err(); err != nil {
				die(err.Error())
			}
		}
	}
	// NOME_PACK_MODE=never|cache|auto turns on pack requests (D1462), the
	// same knobs in every driver so `bb packs` compares four hosts' answers:
	// NOME_PACK_HOOK=none|fetch|decline|defer|provide:DIR (DIR/SHA256 holds
	// the bytes), NOME_PACK_MIRRORS (replacing the catalogue's URLs),
	// NOME_PACK_CACHE (a cache root, "" none), NOME_PACK_CATALOGUE and
	// NOME_PACK_LOG, a file each hook call, status, event and note is
	// written to. The render is then `Engine.Render`, which answers them.
	packs := packsFromEnv()
	if packs != nil {
		cfg.Packs(packs)
	}
	// NOME_EXPANDERS=<file> (BG2b, D1660): expanders, one a line,
	// `<tag> shadow|children|ask <body>` -- `ask` is `ctx.expand` of the
	// first element with that tag -- the same lines in every driver, so `bb
	// bglazy` renders a case on four hosts. NOME_RENDER_LAZY=1 makes
	// `--stage=render` `Engine.Render`, the lazy render; else it is the
	// staged one (expand, resolve, project, emit), the eager form.
	expanders := os.Getenv("NOME_EXPANDERS") != ""
	if expanders {
		cfg = withExpanders(cfg, os.Getenv("NOME_EXPANDERS"))
	}
	for _, s := range o.sheets {
		b, err := os.ReadFile(s[1])
		if err != nil {
			die(err.Error())
		}
		cfg.Sheet(string(b), originOf(s[0]))
	}
	if o.root != "" {
		if o.base == "" {
			die("--root needs --base")
		}
		cfg.Resolver(schemeOf(o.base), rootResolver(o.base, o.root))
	}

	if o.decoder == "test" {
		cfg.MediaDecoder(testDecoder{})
	} else if o.decoder != "" {
		die("--decoder takes test")
	}
	eng := mustNome(nomeapi.New(cfg))
	if o.stage == "scene" {
		sceneStage(eng, string(src), o)
		return
	}
	if o.stage == "scene-probe" {
		sceneProbe(eng, string(src), o)
		return
	}
	if o.stage == "render" && os.Getenv("NOME_RENDER_LAZY") == "1" {
		writePDF(mustNome(eng.Render(string(src), nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
			NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})))
		return
	}
	// NOME_DRIVER_HISTORY=<file> (D1506): the engine renders that document
	// FIRST and the input's document is resolved TWICE, and the PDF printed
	// must be the one a fresh engine prints -- a render is a function of its
	// own document and config, never of what the engine did before.
	history := os.Getenv("NOME_DRIVER_HISTORY")
	if history != "" {
		prior, err := os.ReadFile(history)
		if err != nil {
			die(err.Error())
		}
		mustNome(eng.Render(string(prior), nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
			NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}))
	}
	var d *nomeapi.Document
	if os.Getenv("NOME_DRIVER_TREE") == "1" {
		d = mustNome(eng.ExpandTree(replayTree(src)))
	} else {
		d = mustNome(eng.Expand(string(src)))
	}
	resolved := int32(0)
	if o.root == "" && expanders {
		// The staged render resolves as `Engine.Render` does (BG2b).
		mustNome(d.Resolve(eng))
	}
	if o.root != "" {
		resolved = int32(mustNome(d.Resolve(eng)))
		if history != "" {
			mustNome(d.Resolve(eng))
		}
	}
	// THE WHOLE PIPELINE, LAST (D952): `--stage=render` is the document
	// projected and emitted on one fixed medium, its PDF printed as its length
	// and then its bytes, so the comparison is of the file a reader opens.
	// Every hand-written host layer between the cascade and the writer is in
	// it -- the text pass, the flex and grid pre-passes, the placement passes
	// -- which no other stage reaches.
	if o.stage == "render" {
		var pdf []byte
		if packs != nil {
			// D1488: a refused render still leaves its pack log.
			func() {
				defer func() {
					if x := recover(); x != nil {
						packLog(packs)
						panic(x)
					}
				}()
				pdf = mustNome(eng.Render(string(src), nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
					NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}))
			}()
			packLog(packs)
		} else {
			pdf = mustNome(eng.Emit(mustNome(eng.Project(d, nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
				NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})), d))
		}
		if os.Getenv("NOME_SVG_CACHE_TEST") == "1" {
			medium := nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}
			if !bytes.Equal(pdf, mustNome(eng.Render(string(src), medium))) {
				die("warm SVG cache changed PDF")
			}
			mustNome(eng.Render(string(src)+`<svg width="8" height="8"><rect width="8" height="8" fill="red"/></svg>`, medium))
			if !bytes.Equal(pdf, mustNome(eng.Render(string(src), medium))) {
				die("reordered SVG documents changed PDF")
			}
		}
		writePDF(pdf)
		return
	}
	text := d.Marshal()

	if o.stage == "bundle" && !o.calls {
		fmt.Print(text)
		return
	}
	// THE BUNDLE READ BACK AND WRITTEN OUT AGAIN, which is SPEC §9.1's own
	// requirement asked as a question: the corpus is "serialized `Document`s,
	// not HTML", so the format has to be READABLE and not merely writable.
	// `marshal(unmarshal(b))` being `b` is what says the two halves agree,
	// and it says it in each arm separately -- which is a different claim
	// from the two arms agreeing, and both are worth having.
	if o.stage == "roundtrip" {
		back, err := nomeapi.Unmarshal(text)
		if err != nil {
			die("the bundle this arm just wrote is one it cannot read: " +
				err.Error())
		}
		fmt.Print(back.Marshal())
		return
	}
	bn := cellsOf(text)
	var sb strings.Builder

	switch o.stage {
	case "bundle":
		// THE SAME BYTES WITH THE RESOLVE COUNT IN FRONT, as its own
		// section, so that `--calls` changes what is compared and never
		// how the rest of it is written.
		n := bundle.BnSections(bn)
		bundle.BnBegin(&sb, n+1)
		calls := port.NewCells()
		port.CellsPush(calls, resolved)
		bundle.BnSection(&sb, bundle.ScMetrics(), calls)
		sb.WriteString(strings.TrimPrefix(text, fields3(text)))
	case "parse":
		// THE DOM AND NOTHING ELSE: the three arenas that are the
		// document before any stylesheet has been looked at.
		bundle.BnBegin(&sb, 3)
		copySection(&sb, bn, bundle.ScNodes(), 0)
		copySection(&sb, bn, bundle.ScAttrs(), 0)
		copySection(&sb, bn, bundle.ScText(), 0)
	case "cascade":
		// THE CASCADE'S ANSWER AND WHAT IT POINTS INTO. A style row names
		// a sheet and a declaration, so the sheets travel with it or every
		// row is an index into nothing.
		ns := bundle.BnCount(bn, bundle.ScSource())
		bundle.BnBegin(&sb, 1+5*ns)
		copySection(&sb, bn, bundle.ScStyle(), 0)
		for i := int32(0); i < ns; i++ {
			copySection(&sb, bn, bundle.ScSource(), i)
			copySection(&sb, bn, bundle.ScToks(), i)
			copySection(&sb, bn, bundle.ScRules(), i)
			copySection(&sb, bn, bundle.ScDecls(), i)
			copySection(&sb, bn, bundle.ScSels(), i)
		}
	case "faces":
		// THE FONT SET, one section per face: the family, the units per em
		// and the format's own name, plus HOW MANY BYTES arrived.
		//
		// THE BYTES ARE COUNTED AND NOT SENT, which is the only part of
		// this that is a decision. A face is a font file; putting one
		// through a stream of decimal integers would make the comparison
		// about `@font-face`'s src list rather than about the two host
		// layers agreeing on which source WON -- and the length already
		// says a different file was picked. What is under test is the
		// pick, not the file.
		//
		// `bb identity` asks this of its own fixture, in Go and Rust, and
		// it is the reason that gate cannot go until this stage exists:
		// the font set is written TWICE, once in each host layer, and the
		// bundle does not carry it.
		n := int32(d.FaceCount())
		bundle.BnBegin(&sb, n)
		for i := int32(0); i < n; i++ {
			fam, upem, kind := d.FaceAt(int(i))
			out := port.NewCells()
			pushText(out, fam)
			port.CellsPush(out, upem)
			pushText(out, kind)
			port.CellsPush(out, int32(len(d.FaceBytes(int(i)))))
			bundle.BnSection(&sb, bundle.ScAnswer(), out)
		}
	case "images":
		// EVERY ELEMENT'S IMAGE, one section each: the one an `<img>` or a
		// `<picture>` selected, and then the first image of each property
		// named by `--prop`.
		//
		// TWO QUESTIONS IN ONE SECTION, because they are one answer about
		// one element and an element that has neither is the common case.
		// An element with no image answers 0 0 0 -- which is a WIDTH, a
		// HEIGHT and a FOUND flag, and the flag is what tells "no image"
		// from "an image nothing could measure". D605 in a sixth place.
		//
		// LIKE `faces`, THIS EXISTS SO `bb identity` CAN GO: `ImageOf` and
		// `ImageIn` are written twice, and the bundle carries the arenas
		// rather than the host layer's reading of them.
		els := d.Elements()
		bundle.BnBegin(&sb, int32(len(els)))
		for _, el := range els {
			out := port.NewCells()
			iw, ih, iok := d.ImageOf(el)
			port.CellsPush(out, iw)
			port.CellsPush(out, ih)
			port.CellsPush(out, boolCell(iok))
			for _, p := range o.props {
				cw, ch, cok := d.ImageIn(el, p, 0)
				port.CellsPush(out, cw)
				port.CellsPush(out, ch)
				port.CellsPush(out, boolCell(cok))
			}
			bundle.BnSection(&sb, bundle.ScAnswer(), out)
		}
	case "boxtree":
		// CSS Display 3's BOX TREE, as a pre-order stream of boxes: one
		// record each, carrying a CLASS, a child count and a name.
		//
		// THE DISPLAY ARENA IS THE HOST'S, three cells a node plus the
		// unusual-element kind -- kin cannot hold a collection of
		// stylesheets and a computed value is TEXT until something parses
		// it (D208). So the driver computes it, `bt-build` consumes it, and
		// the notation `html[body[div[p['x']]]]` is the script's: the
		// brackets, the `|` between siblings, the quotes round a text box
		// and the `'` on a continuation fragment are all spelling. D602.
		// THE DISPLAY ARENA IS THE HOST'S NOW (D777). It was forty lines
		// here, forty in `bb boxtree`'s harness and one comparison of the two
		// in `bb driverboxtree` -- and a computed value is TEXT until
		// something parses it, which is what made it the host's question in
		// the first place (D208). `Display` also covers the NODES the content
		// pass made, which is what gives a generated image its replaced row.
		disp := d.Display(eng)
		els := d.Elements()
		max := int32(0)
		for _, el := range els {
			if el > max {
				max = el
			}
		}
		boxes, kids := port.NewCells(), port.NewCells()
		// THE GENERATED CONTENT IS THE HOST'S NOW (D775): `Generated` resolves
		// every `content` declaration the cascade won -- the two
		// pseudo-elements, the element's own content, and the `::marker`'s --
		// into the arena `bt-build` takes. The driver was the caller P3.19's
		// leaf named and `bb driverboxtree` skipped twenty-six cases for want
		// of it.
		pgen := d.Generated(eng)
		for _, el := range els {
			if port.CellsAt(disp, el*display.DpSize()+display.DpMarker()) != 1 {
				continue
			}
			// AND §3.2's LAST TWO CONDITIONS ARE STILL THE DRIVER'S, because
			// the counter style is a computed value nothing has parsed: the
			// `<counter-style>` and the `<string>` are `list-style-type`'s two
			// kinds (§3.4) and the host answers neither.
			//
			// THE IMAGE IS NO LONGER ONE OF THEM (D778). It was the driver's
			// while the resolve phase fetched only the element arena's values;
			// now `Generated` says `mk-image` and makes both of the box's
			// children, so this would be writing over a resolved answer.
			//
			// THE HOST'S ANSWER WINS WHERE IT HAS ONE, and the test is that the
			// cell is not zero -- an empty cell is `mk-unsaid` and is the only
			// thing that means the host did not say.
			at := el*boxtree.PgStride() + boxtree.PgMarker()*boxtree.PgSize()
			if port.CellsAt(pgen, at) != 0 {
				continue
			}
			kind := marker.LtStyle() // the initial value is `disc`
			switch v := strings.TrimSpace(d.Value(el, "list-style-type")); {
			case v == "none":
				kind = marker.LtNone()
			case strings.HasPrefix(v, `"`), strings.HasPrefix(v, "'"):
				kind = marker.LtString()
			}
			port.CellsSet(pgen, at, marker.MkFill(1, 0, 0, kind)+1)
		}
		root := boxtree.BtBuild(boxes, kids, port.NewCells(),
			port.NewCells(), port.NewCells(), d.Nodes, d.SlotOf, d.Text,
			disp, pgen, d.DocumentElement())
		body := port.NewCells()
		n := boxRecord(d, boxes, kids, root, body)
		// AND THE ROOT BOX'S OWN OUTER AND INNER TYPES, always. CSS Display
		// 3 §2.8 gives the root three rules the shape notation cannot show
		// -- they are about one box's types and not about the tree -- and a
		// case that is about them says so in a field of its own.
		out := port.NewCells()
		port.CellsPush(out, outerCode(boxtree.BxAt(boxes, root, boxtree.BfOuter())))
		port.CellsPush(out, innerCode(boxtree.BxAt(boxes, root, boxtree.BfInner())))
		port.CellsPush(out, n)
		for i := int32(0); i < int32(port.CellsLen(body)); i++ {
			port.CellsPush(out, port.CellsAt(body, i))
		}
		bundle.BnBegin(&sb, 1)
		bundle.BnSection(&sb, bundle.ScAnswer(), out)
	case "resolved":
		// ONE ELEMENT AND MANY PROPERTIES, RESOLVED -- which is
		// `--stage=winner`'s question one step further on. `winner` answers
		// the winning DECLARATION as it was written, and that is what a
		// cascade case asks; a computed case asks for the SPECIFIED value,
		// which is the winner put through `initial`, `inherit`, `unset`,
		// `revert` and `var()`. `Document.Value` is that walk, and the two
		// stages differ in nothing else -- same element, same properties,
		// same empty answer where nothing won. D598.
		if o.on == "" {
			die("--stage=resolved wants --on=<id>")
		}
		nodes := loadSection(bn, bundle.ScNodes(), 0)
		attrs := loadSection(bn, bundle.ScAttrs(), 0)
		txt := loadSection(bn, bundle.ScText(), 0)
		el := byID(nodes, attrs, txt, o.on)
		bundle.BnBegin(&sb, int32(len(o.props)))
		for _, p := range o.props {
			// THE BYTES AND NOT A LENGTH-PREFIXED STRING, because this
			// stage's answer is read by the same script that reads
			// `--stage=winner`'s and a section is already length-prefixed
			// by `bn-section`. A second length inside it made every one of
			// `test/computed`'s 177 assertions disagree while printing the
			// right answer, the leading count rendering as a control
			// character nothing showed. D598.
			out := port.NewCells()
			if el >= 0 {
				// AND A PSEUDO-ELEMENT'S COMPUTED VALUE WHERE THE CASE NAMES
				// ONE (D776), which is `--pseudo=`'s other half: the `winner`
				// stage answers what the cascade decided for it and this one
				// answers what its box renders with -- the same two questions
				// this stage and `winner` ask about an element.
				v := d.Value(el, p)
				if o.pseudo != "" {
					v = d.PseudoValue(eng, el, o.pseudo, p)
				}
				for _, by := range []byte(v) {
					port.CellsPush(out, int32(by))
				}
			}
			bundle.BnSection(&sb, bundle.ScAnswer(), out)
		}
	case "values":
		// EVERY ELEMENT'S TAG AND ONE PROPERTY'S VALUE, one section each, as
		// two length-prefixed strings. `--stage=winner` answers about ONE
		// element named by its `id`, which is what a cascade case asks; a
		// user-agent-sheet case asks about the WHOLE document, because what
		// it is checking is that a sheet arrived at all -- and a sheet that
		// did not arrive looks exactly like a sheet that arrived and said
		// nothing, at every element but the one you happened to name.
		//
		// THE TAG AND THE VALUE AND NOT `tag=value`, which is the same split
		// every other stage makes: the `=`, the spaces between elements and
		// the `-` that stands for an empty value are the SCRIPT's, and a
		// driver that wrote them would be a formatter. D597.
		if len(o.props) != 1 {
			die("--stage=values wants exactly one --prop")
		}
		els := d.Elements()
		bundle.BnBegin(&sb, int32(len(els)))
		for _, el := range els {
			out := port.NewCells()
			pushText(out, d.TagName(el))
			pushText(out, d.Value(el, o.props[0]))
			bundle.BnSection(&sb, bundle.ScAnswer(), out)
		}
	case "winner":
		// ONE SECTION PER PROPERTY, holding the winning declaration's
		// bytes -- and an EMPTY one where nothing won, which is a
		// different answer from a section that is not there.
		//
		// A CUSTOM PROPERTY ALWAYS ANSWERS EMPTY, and that is a stated
		// bound rather than a bug to find later. Its key is assigned per
		// DOCUMENT by `custom/cp-register` into that document's own
		// `cnames` arena; `propname/property-row` does not know it, and a
		// row that does not match answers nothing rather than answering
		// wrongly. Closing it means carrying `cnames` in the bundle. It
		// is D559's negative key under another name.
		if o.on == "" {
			die("--stage=winner wants --on=<id>")
		}
		nodes := loadSection(bn, bundle.ScNodes(), 0)
		attrs := loadSection(bn, bundle.ScAttrs(), 0)
		txt := loadSection(bn, bundle.ScText(), 0)
		style := loadSection(bn, bundle.ScStyle(), 0)
		el := byID(nodes, attrs, txt, o.on)
		bundle.BnBegin(&sb, int32(len(o.props)))
		for _, p := range o.props {
			out := port.NewCells()
			pb := []byte(p)
			row := propname.PropertyRow(pb, 0, int32(len(pb)))
			// A PSEUDO-ELEMENT'S WINNER COMES FROM THE HOST AND NOT FROM THE
			// BUNDLE, which is the one place this stage asks the engine
			// rather than the serialized document: there is no pseudo section
			// in a bundle, and the alternative is a format change for a
			// question `--stage=resolved` already asks the host (D773). The
			// cascade for one is `cc-collect-as`, which had no caller but a
			// gate harness until this.
			if o.pseudo != "" {
				if el >= 0 {
					for _, by := range []byte(d.PseudoWinner(eng, el,
						o.pseudo, p)) {
						port.CellsPush(out, int32(by))
					}
				}
				// THE SAME SECTION KIND THE STAGE ALREADY USES, which is
				// `sc-style` here and not `sc-answer`: the kind is what the
				// two arms are compared on as much as the payload is, and a
				// pseudo answer written under another kind made nine cases
				// differ while printing the right bytes.
				bundle.BnSection(&sb, bundle.ScStyle(), out)
				continue
			}
			if el >= 0 {
				which, decl := winner(style, el, row)
				if which >= 0 {
					declValue(out,
						loadSection(bn, bundle.ScDecls(), which),
						loadSection(bn, bundle.ScToks(), which),
						loadSection(bn, bundle.ScSource(), which), decl)
				}
			}
			bundle.BnSection(&sb, bundle.ScStyle(), out)
		}
	default:
		die("unknown stage " + o.stage)
	}
	fmt.Print(sb.String())
}

// fields3 is a bundle's three header integers as they were written, so that
// the rest of the text can be appended after a replacement header.
func fields3(text string) string {
	n, seen := 0, 0
	for i := 0; i < len(text); i++ {
		if text[i] == ' ' {
			seen++
			n = i + 1
			if seen == 3 {
				break
			}
		}
	}
	return text[:n]
}

// ----------------------------------------------------------------- the rows
//
// A ROW CORPUS IS NOT A DOCUMENT, and that is why it gets its own stage. 93
// of the 139 gates are shaped like this -- an input, an expectation, and no
// HTML anywhere -- and they need only the `Port`, which all four targets
// have. So this is where four-arm coverage is cheapest, and it is Stage 2 of
// `docs/testing-architecture.md` §6.
//
// THE CORPUS ARRIVES AS A BUNDLE ON STDIN and the answers leave as one on
// stdout, both in `nome.bundle`'s format. That is what keeps the reader from
// being written once per arm per corpus: `bn-load` is kin, so the stream
// walker is the same code in four languages, and the only host-written part
// here is `cellsOf`, which the other stages already needed.
//
// NOTHING IS PARSED AND NOTHING IS FORMATTED. The bb script owns the JSON and
// owns the report; a port number travels as an integer and the script is what
// turns it back into `":8080"`. The moment the driver formatted one number it
// would be a second program to keep in step with the other arm, which is the
// whole argument (see the file header).

// caseCells is the `nth` field of a case section as its cells: `nfields` then
// `len cells…` per field, which is the shape `bundle`'s `sc-case` comment
// fixes. `nil` for a field the row does not have, which is a real answer -- a
// URL row with no base has one field and not two.
//
// CELLS AND NOT BYTES, because which one a field holds is the kind's business:
// a URL row's are UTF-8 bytes and a grapheme row's are CODE POINTS.
func caseCells(c *port.Cells, nth int32) []int32 {
	n := port.CellsAt(c, 0)
	if nth >= n {
		return nil
	}
	i := int32(1)
	for f := int32(0); f < n; f++ {
		span := port.CellsAt(c, i)
		if f == nth {
			out := make([]int32, 0, span)
			for j := int32(0); j < span; j++ {
				out = append(out, port.CellsAt(c, i+1+j))
			}
			return out
		}
		i += 1 + span
	}
	return nil
}

// caseField is the same field read as text, for the corpora whose fields are
// UTF-8 bytes.
func caseField(c *port.Cells, nth int32) (string, bool) {
	n := port.CellsAt(c, 0)
	if nth >= n {
		return "", false
	}
	i := int32(1)
	for f := int32(0); f < n; f++ {
		span := port.CellsAt(c, i)
		if f == nth {
			var sb strings.Builder
			for j := int32(0); j < span; j++ {
				sb.WriteByte(byte(port.CellsAt(c, i+1+j)))
			}
			return sb.String(), true
		}
		i += 1 + span
	}
	return "", false
}

// boolCell is the one place a bool becomes a cell. A stage that wrote 1 in
// one arm and -1 in the other would be a stage whose disagreement was about
// the driver.
func boolCell(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

func pushText(c *port.Cells, s string) {
	port.CellsPush(c, int32(len(s)))
	for i := 0; i < len(s); i++ {
		port.CellsPush(c, int32(s[i]))
	}
}

// A CURSOR AND NOT AN ORDINAL. `bn-load(kind, nth)` is a LOOKUP and restarts
// from the beginning, which is right for a document -- its sections are named
// and few -- and quadratic for a stream: `bb driverrows bidichars` is 91707
// sections, and one lookup per section measured 33 seconds an arm against 0.4
// walking. `nome.bundle` grew `bn-cursor`/`bn-step`/`bn-load-at` for it, so
// the walk is still kin and still one piece of code in four languages. D584.
func rows(kind string) {
	var sb strings.Builder
	in := cellsOf(readAll())
	n := bundle.BnCount(in, bundle.ScCase())
	if n < 0 {
		die("stdin is not a bundle")
	}
	bundle.BnBegin(&sb, n)
	c := port.NewCells()
	for at := bundle.BnCursor(in); at >= 0; at = bundle.BnStep(in, at) {
		if bundle.BnKindAt(in, at) != bundle.ScCase() {
			continue
		}
		bundle.BnLoadAt(c, in, at)
		out := port.NewCells()
		switch kind {
		case "urls":
			urlRow(out, c)
		case "graphemes":
			boundaryRow(out, c, graphemes.GrBreakBetween, graphemes.GrCount)
		case "words":
			boundaryRow(out, c, words.WbBreakBetween, words.WbCount)
		case "linebreak":
			boundaryRow(out, c, linebreak.LbBreakBetween, nil)
		case "normalize":
			normalizeRow(out, c)
		case "bidiclasses":
			bidiRow(out, c, false)
		case "bidichars":
			bidiRow(out, c, true)
		case "wm":
			wmRow(out, c)
		case "docurl":
			docurlRow(out, c)
		case "treeconf":
			treeRow(out, c)
		case "conformance":
			tokenRow(out, c)
		case "selectors":
			selectorRow(out, c)
		case "selscoped":
			scopedRow(out, c)
		case "specificity":
			specRow(out, c)
		case "selexpand":
			expandRow(out, c)
		case "annotpayload":
			annotPayloadRow(out, c)
		case "annotregistry":
			annotRegistryRow(out, c)
		case "annotreadback":
			annotReadBackRow(out, c)
		case "annotdecide":
			annotDecideRow(out, c)
		case "annotpending":
			annotPendingRow(out, c)
		case "annotbatch":
			annotBatchRow(out, c)
		case "annotapply":
			annotApplyRow(out, c)
		case "annotrun":
			annotRunRow(out, c)
		case "annotcycle":
			annotCycleRow(out, c)
		case "annotdoc":
			annotDocRow(out, c)
		case "logical":
			logicalRow(out, c)
		default:
			die("unknown --kind " + kind)
		}
		bundle.BnSection(&sb, bundle.ScAnswer(), out)
	}
	fmt.Print(sb.String())
}

func readAll() string {
	var sb strings.Builder
	buf := make([]byte, 1<<16)
	for {
		k, err := os.Stdin.Read(buf)
		if k > 0 {
			sb.Write(buf[:k])
		}
		if err != nil {
			break
		}
	}
	return sb.String()
}

// urlRow answers one row of WPT's `urltestdata.json`.
//
// THE CASE IS `input` AND OPTIONALLY `base`; the answer is
//
//	valid idna port n (len bytes…)×n
//
// where `n` is 8 when the parse succeeded and 0 when it did not, and the
// eight are scheme, username, password, hostname, path, query, fragment and
// the serialized href. EVERY DERIVED SPELLING IS THE SCRIPT'S: the colon
// after a protocol, the `:port` in a host, the `?` and the `#`. They are
// string concatenation, they are the same three lines in four languages, and
// a driver that did them would be a formatter.
//
// AND `idna` IS A FLAG RATHER THAN THE REASON CODE, so the script never
// carries kin's enum: 30-odd rows of the corpus refuse at the one place IDNA
// would be used, which `test/url/README.md` records as a known absence, and
// asking whether the refusal WAS that is a question only the driver can put
// to `url/rs-idna`. D563's division, one layer along.
func urlRow(out, c *port.Cells) {
	arena := [9]*port.Cells{}
	for i := range arena {
		arena[i] = port.NewCells()
	}
	o, recs, tmp, inp := arena[0], arena[1], arena[2], arena[3]
	i1, i2, i3, i4, i5 := arena[4], arena[5], arena[6], arena[7], arena[8]
	parse := func(src string, base int32) int32 {
		at := int32(port.CellsLen(inp))
		b := []byte(src)
		k := url.Clean(inp, b, 0, int32(len(b)))
		return url.Parse(o, recs, tmp, inp, at, at+k, base, i1, i2, i3, i4, i5)
	}
	text := func(r, atF, spanF int32) string {
		at, span := url.Field(recs, r, atF), url.Field(recs, r, spanF)
		if span <= 0 {
			return ""
		}
		var b strings.Builder
		for i := at; i < at+span; i++ {
			b.WriteByte(byte(port.CellsAt(o, i)))
		}
		return b.String()
	}

	input, _ := caseField(c, 0)
	base := int32(-1)
	if s, ok := caseField(c, 1); ok {
		base = parse(s, -1)
		if url.Field(recs, base, url.UfValid()) == 0 {
			// A BASE THAT DOES NOT PARSE MAKES THE ROW UNTESTABLE, and the
			// corpus has none. Answered as its own state rather than folded
			// into "invalid", so that the day one appears the script says
			// which row and does not score it as a refusal.
			port.CellsPush(out, -1)
			port.CellsPush(out, 0)
			port.CellsPush(out, -1)
			port.CellsPush(out, 0)
			return
		}
	}
	got := parse(input, base)
	if url.Field(recs, got, url.UfValid()) != 1 {
		port.CellsPush(out, 0)
		if url.Field(recs, got, url.UfReason()) == url.RsIdna() {
			port.CellsPush(out, 1)
		} else {
			port.CellsPush(out, 0)
		}
		port.CellsPush(out, -1)
		port.CellsPush(out, 0)
		return
	}
	sink := port.NewCells()
	url.Serialize(sink, o, recs, got)
	var href strings.Builder
	for i := int32(0); i < int32(port.CellsLen(sink)); i++ {
		href.WriteByte(byte(port.CellsAt(sink, i)))
	}
	port.CellsPush(out, 1)
	port.CellsPush(out, 0)
	port.CellsPush(out, url.Field(recs, got, url.UfPort()))
	port.CellsPush(out, 8)
	pushText(out, text(got, url.UfSchemeAt(), url.UfSchemeSpan()))
	pushText(out, text(got, url.UfUserAt(), url.UfUserSpan()))
	pushText(out, text(got, url.UfPassAt(), url.UfPassSpan()))
	pushText(out, text(got, url.UfHostAt(), url.UfHostSpan()))
	pushText(out, text(got, url.UfPathAt(), url.UfPathSpan()))
	pushText(out, text(got, url.UfQueryAt(), url.UfQuerySpan()))
	pushText(out, text(got, url.UfFragAt(), url.UfFragSpan()))
	pushText(out, href.String())
}

// boundaryRow answers one line of a Unicode break-test file -- UAX #29's
// `GraphemeBreakTest.txt` and `WordBreakTest.txt`, UAX #14's
// `LineBreakTest.txt`. All three are the same corpus shape: a run of code
// points with a marker before the first, between every pair, and after the
// last.
//
// THE CASE IS ONE FIELD OF CODE POINTS; the answer is
//
//	count nbounds b0 b1 … b(n)
//
// where `nbounds` is one more than the number of code points -- the leading
// marker is `at = -1` and the trailing one `at = len-1`, which is what GB1
// and GB2 answer -- and `count` is -1 for a corpus that asks no count
// question. `nome.linebreak` has no `lb-count`: a line breaking OPPORTUNITY is
// not a division of the text into units the way a cluster or a word is, so
// there is nothing to count and the absence is the right answer rather than a
// gap to fill.
//
// THE COUNT IS A SECOND QUESTION AND NOT A SUMMARY of the flags, which is why
// it travels beside them: `gr-count` walks with `gr-next` rather than asking
// pairwise, so a walk that skipped or repeated a cluster is wrong here while
// every boundary answer is right. The script derives what the file implies and
// compares; deriving it HERE would compare the walk with itself.
//
// THREE KINDS AND ONE FUNCTION, taking the two entry points as arguments.
// The alternative is three copies differing in a module prefix, and a copy
// that differs in a prefix is the copy that gets edited once.
func boundaryRow(out, c *port.Cells, between func(*port.Cells, int32) int32,
	count func(*port.Cells) int32) {
	cps := caseCells(c, 0)
	text := port.NewCells()
	for _, cp := range cps {
		port.CellsPush(text, cp)
	}
	if count == nil {
		port.CellsPush(out, -1)
	} else {
		port.CellsPush(out, count(text))
	}
	port.CellsPush(out, int32(len(cps))+1)
	for i := -1; i < len(cps); i++ {
		port.CellsPush(out, between(text, int32(i)))
	}
}

// normalizeRow answers one line of Unicode's `NormalizationTest.txt`.
//
// THE CASE IS THE FILE'S FIVE COLUMNS, each a field of code points, and the
// answer is ALL FOUR NORMAL FORMS OF EACH -- twenty sequences, written
// column-major as `n (len cells…)×n` with n = 20.
//
// ALL TWENTY AND NOT THE TWELVE THE FILE'S HEADER NAMES. The invariants are
// the SCRIPT's -- `NFC(c1) = NFC(c2) = NFC(c3) = c2` and so on -- and a driver
// that answered only what the invariants ask would be a driver that knows
// them. Twenty is what there is to compute; which twenty comparisons that
// implies is a reading of the file, and a reading of the file is an
// assertion. The four extra answers cost four calls per line and let the two
// arms be diffed on all of them.
func normalizeRow(out, c *port.Cells) {
	in, buf, tmp := port.NewCells(), port.NewCells(), port.NewCells()
	port.CellsPush(out, 20)
	for col := int32(0); col < 5; col++ {
		cps := caseCells(c, col)
		for form := 0; form < 4; form++ {
			port.CellsDrop(in, 0)
			for _, cp := range cps {
				port.CellsPush(in, cp)
			}
			switch form {
			case 0:
				normalize.NzNfc(in, buf, tmp)
			case 1:
				normalize.NzNfd(in, buf, tmp)
			case 2:
				normalize.NzNfkc(in, buf, tmp)
			case 3:
				normalize.NzNfkd(in, buf, tmp)
			}
			n := port.CellsLen(buf)
			port.CellsPush(out, n)
			for i := int32(0); i < n; i++ {
				port.CellsPush(out, port.CellsAt(buf, i))
			}
		}
	}
}

// bidiClass maps one of `BidiTest.txt`'s short class names to kin's code.
//
// THE HOST SPELLS THE NAME AND KIN OWNS THE CODE, which is D518's division and
// D563's again: a class POSITION typed by hand in a bb script drifts when the
// enum is reordered, and `AL` does not. So the case field carries the file's
// own spelling and this is the only place the two meet.
func bidiClass(name string) int32 {
	switch name {
	case "L":
		return bidi.BcL()
	case "R":
		return bidi.BcR()
	case "AL":
		return bidi.BcAl()
	case "EN":
		return bidi.BcEn()
	case "ES":
		return bidi.BcEs()
	case "ET":
		return bidi.BcEt()
	case "AN":
		return bidi.BcAn()
	case "CS":
		return bidi.BcCs()
	case "NSM":
		return bidi.BcNsm()
	case "BN":
		return bidi.BcBn()
	case "B":
		return bidi.BcB()
	case "S":
		return bidi.BcS()
	case "WS":
		return bidi.BcWs()
	case "ON":
		return bidi.BcOn()
	case "LRE":
		return bidi.BcLre()
	case "LRO":
		return bidi.BcLro()
	case "RLE":
		return bidi.BcRle()
	case "RLO":
		return bidi.BcRlo()
	case "PDF":
		return bidi.BcPdf()
	case "LRI":
		return bidi.BcLri()
	case "RLI":
		return bidi.BcRli()
	case "FSI":
		return bidi.BcFsi()
	case "PDI":
		return bidi.BcPdi()
	}
	die("unknown bidi class " + name)
	return -1
}

// bidiRow answers one case of UAX #9's two conformance files.
//
// THE CASE IS `text level`: field 0 is the input and field 1 is one cell, the
// paragraph embedding level to use, or -1 to derive it with
// `bd-paragraph-level`. `chars` says which input this is --
// `BidiCharacterTest.txt` gives CODE POINTS, whose classes come from the
// table, and `BidiTest.txt` gives class NAMES, which never touch it. That is
// why both files exist and why this is two kinds over one function.
//
// -1 IS THE DRIVER'S PARAMETER AND NOT THE FILE'S CODE. `BidiTest.txt` writes
// a bitset (1 auto, 2 LTR, 4 RTL) and `BidiCharacterTest.txt` writes 0 LTR,
// 1 RTL, 2 auto, and mapping either onto "derive it" is a reading of the file
// -- so the script does it and hands over a level. One case per direction,
// which is also what makes the 770000-case file a stream of cases rather than
// a stream of lines.
//
// THE ANSWER IS `para nlevels l… nord o…`, with a level of -1 for a character
// X9 removed -- which the files write as `x` and omit from the reorder. The
// PARAGRAPH LEVEL is answered even when it was given, because
// `BidiCharacterTest.txt` asserts it as its own column and a driver that
// echoed the input there would make that column untestable.
func bidiRow(out, c *port.Cells, chars bool) {
	var classes []int32
	cps := port.NewCells()
	if chars {
		for _, cp := range caseCells(c, 0) {
			port.CellsPush(cps, cp)
			classes = append(classes, bidi.BcClass(cp))
		}
	} else {
		names, _ := caseField(c, 0)
		for _, w := range strings.Fields(names) {
			classes = append(classes, bidiClass(w))
		}
	}
	n := int32(len(classes))
	types := port.NewCells()
	for _, t := range classes {
		port.CellsPush(types, t)
	}
	para := caseCells(c, 1)[0]
	if para < 0 {
		para = bidi.BdParagraphLevel(types, 0, n)
	}
	levels := port.NewCells()
	for i := int32(0); i < n; i++ {
		port.CellsPush(levels, para)
	}
	bidi.BdResolve(types, levels, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), cps, para)
	// THE VISIBLE CHARACTERS ONLY GO INTO THE REORDER, which is what the
	// files' own `@Reorder:` lines hold: a character X9 removed has no level
	// and no position.
	var vis []int32
	subLevels := port.NewCells()
	port.CellsPush(out, para)
	port.CellsPush(out, n)
	for i := int32(0); i < n; i++ {
		if bidi.BcRemovedByX9(classes[i]) == 1 {
			port.CellsPush(out, -1)
			continue
		}
		port.CellsPush(out, port.CellsAt(levels, i))
		port.CellsPush(subLevels, port.CellsAt(levels, i))
		vis = append(vis, i)
	}
	order := port.NewCells()
	cnt := bidi.BdReorder(subLevels, order, 0, int32(len(vis)))
	port.CellsPush(out, cnt)
	for i := int32(0); i < cnt; i++ {
		port.CellsPush(out, vis[port.CellsAt(order, i)])
	}
}

// wmTerm, wmMode and wmDir map CSS Writing Modes 4's own spellings onto kin's
// codes. THE HOST SPELLS THE NAME AND KIN OWNS THE CODE -- D518, and the
// fourth time it has settled this: the spec writes `block-start` and
// `sideways-lr`, and those do not drift when an enum is reordered.
func wmTerm(name string) int32 {
	switch name {
	case "block-size":
		return wm.LgBlockSize()
	case "inline-size":
		return wm.LgInlineSize()
	case "block-start":
		return wm.LgBlockStart()
	case "block-end":
		return wm.LgBlockEnd()
	case "inline-start":
		return wm.LgInlineStart()
	case "inline-end":
		return wm.LgInlineEnd()
	case "over":
		return wm.LgOver()
	case "under":
		return wm.LgUnder()
	case "line-left":
		return wm.LgLineLeft()
	case "line-right":
		return wm.LgLineRight()
	}
	die("unknown writing-mode term " + name)
	return -1
}

func wmMode(name string) int32 {
	switch name {
	case "horizontal-tb":
		return wm.WmHorizontalTb()
	case "vertical-rl":
		return wm.WmVerticalRl()
	case "sideways-rl":
		return wm.WmSidewaysRl()
	case "vertical-lr":
		return wm.WmVerticalLr()
	case "sideways-lr":
		return wm.WmSidewaysLr()
	}
	die("unknown writing mode " + name)
	return -1
}

func wmDir(name string) int32 {
	if name == "rtl" {
		return wm.WmRtl()
	}
	return wm.WmLtr()
}

// wmRow answers one cell of CSS Writing Modes 4 §6.4's table.
//
// THE CASE IS `term mode dir`, three text fields in the spec's own spelling;
// the answer is
//
//	code roundtrip vertical
//
// where `code` is the physical side or dimension, `roundtrip` is 1 when the
// INVERSE map sends that side back to the term it came from and -1 for a
// `*-size` term (which names a dimension, so there is no side to invert), and
// `vertical` is whether the mode is a vertical one.
//
// THE ROUND TRIP IS ANSWERED AND NOT COMPUTED BY THE SCRIPT, because the
// comparison is between two kin CODES and the script has neither. What the
// script has is the spec's spellings, which is what it compares `code`
// through -- `sideName[code]` or `dimName[code]`, exactly the table the Go
// harness carried before D632 removed it.
//
// AND WHICH FAMILY THE INVERSE IS ASKED IN COMES FROM THE ENUM: the
// flow-relative terms and the line-relative ones disagree -- in `vertical-lr`
// the physical right side is both `block-end` and `over` -- so `wm-logical`
// takes a `lines` flag, and whether a term is line-relative is `term >=
// lg-over()`. That is kin's own ordering and belongs on this side of the wire.
func wmRow(out, c *port.Cells) {
	term, _ := caseField(c, 0)
	mode, _ := caseField(c, 1)
	dir, _ := caseField(c, 2)
	t, m, d := wmTerm(term), wmMode(mode), wmDir(dir)
	code := wm.WmPhysical(t, m, d)
	port.CellsPush(out, code)
	if t < wm.LgBlockStart() {
		port.CellsPush(out, -1)
	} else {
		lines := int32(0)
		if t >= wm.LgOver() {
			lines = 1
		}
		if wm.WmLogical(code, m, d, lines) == t {
			port.CellsPush(out, 1)
		} else {
			port.CellsPush(out, 0)
		}
	}
	port.CellsPush(out, wm.WmVertical(m))
}

// logicalRow answers one of CSS Logical Properties 1's worked cases: which
// PHYSICAL property a logical one is, in a given writing mode and direction.
//
// THE CASE IS `prop mode dir` and the answer is
//
//	found n (len bytes…)×n
//
// with `found` 1 when the table has the property and 0 when it does not, and
// `n` 1 or 0 to match -- the one string being the physical property's NAME.
//
// THE NAME AND NOT A ROW INDEX, which is the whole reason this is worth
// comparing across arms: the pairing comes from `kin/scripts/logical.py`,
// which derives it from the spec's naming convention, and a row index would
// compare the table against itself. A NAME can be compared against what CSS
// Logical Properties 1 says in prose -- which is what the corpus holds.
func logicalRow(out, c *port.Cells) {
	prop, _ := caseField(c, 0)
	mode, _ := caseField(c, 1)
	dir, _ := caseField(c, 2)
	pb := []byte(prop)
	row := logical.LgFind(pb, 0, int32(len(pb)))
	if row < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	m, d := wmMode(mode), wmDir(dir)
	at := logical.LgPhysicalName(row, m, d)
	n := logical.LgPhysicalLen(row, m, d)
	port.CellsPush(out, 1)
	port.CellsPush(out, 1)
	port.CellsPush(out, n)
	for i := int32(0); i < n; i++ {
		port.CellsPush(out, logical.LgNameByte(at+i))
	}
}

// docurlRow answers one row of `test/docurl`: what a document's BASE URL is,
// given its HTML and the URL the config supplied.
//
// A ROW AND NOT A DOCUMENT, which is the whole reason it gains a third arm.
// The question needs `tree/build`, `url/parse` and `docurl/document-base` --
// all kin, all on top of the `Port` -- and nothing from SPEC §8's `Engine`.
// So it runs wherever the `Port` does, which is C# as well, where the
// document stages stop at two.
//
// THE CASE IS `html config` and the answer is `valid n (len bytes…)×n`, with
// `valid` 0 for a config URL that does not parse -- which the corpus records
// as a state of its own rather than as an empty base.
func docurlRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	cfg, _ := caseField(c, 1)
	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	root := tree.Build([]byte(html), nodes, attrs, text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	o, recs, tmp, in := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells()
	i1, i2, i3, i4, i5 := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	cb := []byte(cfg)
	n := url.Clean(in, cb, 0, int32(len(cb)))
	config := url.Parse(o, recs, tmp, in, 0, n, -1, i1, i2, i3, i4, i5)
	if url.Field(recs, config, url.UfValid()) != 1 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	r := docurl.DocumentBase(o, recs, tmp, in, nodes, attrs, text, root,
		config, i1, i2, i3, i4, i5)
	sink := port.NewCells()
	url.Serialize(sink, o, recs, r)
	var sb strings.Builder
	for i := int32(0); i < int32(port.CellsLen(sink)); i++ {
		sb.WriteByte(byte(port.CellsAt(sink, i)))
	}
	port.CellsPush(out, 1)
	port.CellsPush(out, 1)
	pushText(out, sb.String())
}

// buildRegistry fills a registry arena from the fixture encoding D606
// settled: one `name<TAB>token` per line, an EMPTY token meaning none.
//
// SHARED BECAUSE TWO KINDS DECODE IT and each had written it out: a tab and
// a newline are in no element name, so the encoding costs nothing and the
// SCRIPT owns it -- which is where a fixture format belongs, and which is
// only true while one function reads it.
//
// AN EMPTY TOKEN AND NO TOKEN ARE THE SAME THING HERE, which is the one
// thing this encoding cannot say. `driverrows` refuses a row whose token is
// empty or holds a tab, so the seam is a checked assumption rather than a
// quiet one -- see the kinds' `:case`.
func buildRegistry(reg, text *port.Cells, spec string) {
	for _, line := range strings.Split(spec, "\n") {
		if line == "" {
			continue
		}
		name, token, _ := strings.Cut(line, "\t")
		nb := []byte(name)
		tb, tat, tlen := nb, int32(0), int32(-1)
		if token != "" {
			tb = append(append([]byte{}, nb...), []byte(token)...)
			tat, tlen = int32(len(nb)), int32(len(token))
		}
		registry.Register(reg, text, tb, 0, int32(len(nb)), tat, tlen)
	}
}

// `test/annot`'s `registries` section: a registry built from names and
// tokens, written out as the comment nome puts in the document.
func annotRegistryRow(out, c *port.Cells) {
	spec, _ := caseField(c, 0)
	text, reg := port.NewCells(), port.NewCells()
	buildRegistry(reg, text, spec)
	w := port.NewCells()
	annot.WriteRegistry(w, reg, text)
	port.CellsPush(out, 1)
	pushText(out, runeText(w, 0, int32(port.CellsLen(w))))
}

// `test/annot`'s `readBack` section: a comment READ into a registry and
// written out again, which is the other direction through the same format
// and the reason a normalising reader can be told from a lossy one -- the
// corpus has rows where the two differ, `extra spaces` and `uppercased
// name` among them.
func annotReadBackRow(out, c *port.Cells) {
	comment, _ := caseField(c, 0)
	text, reg, tmp := port.NewCells(), port.NewCells(), port.NewCells()
	at := int32(port.CellsLen(text))
	for _, r := range comment {
		port.CellsPush(text, int32(r))
	}
	span := int32(port.CellsLen(text)) - at
	annot.ReadRegistry(reg, tmp, text, annot.PayloadAt(text, at, span),
		annot.PayloadLen(span))
	w := port.NewCells()
	annot.WriteRegistry(w, reg, text)
	port.CellsPush(out, 1)
	pushText(out, runeText(w, 0, int32(port.CellsLen(w))))
}

// ------------------------------------------------------- the annotation
// annotSetup is everything `decisions` and `walks` need before their own
// question: the document parsed, the registry the EMBEDDER has now, and the
// registry the DOCUMENT recorded -- which is a registry of its own, because
// the staleness rule compares the two.
//
// SHARED BECAUSE THE QUESTION IS THE ONLY DIFFERENCE. Two kinds asking
// `Decide` and `NextPending` of the same three arenas is D597's test failing
// one way and passing the other: they do not share a REPORT, so they are two
// kinds, and they do share every line before it, so the lines are one
// function.
func annotSetup(html, regSpec string) (nodes, attrs, text, reg, was *port.Cells, root int32) {
	nodes, attrs, text = port.NewCells(), port.NewCells(), port.NewCells()
	root = tree.Build([]byte(html), nodes, attrs, text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	reg = port.NewCells()
	buildRegistry(reg, text, regSpec)
	was = port.NewCells()
	if rc := annot.FirstRegistry(nodes, text, root); rc >= 0 {
		at := annot.CommentAt(nodes, rc)
		span := annot.CommentLen(nodes, rc)
		annot.ReadRegistry(was, port.NewCells(), text,
			annot.PayloadAt(text, at, span), annot.PayloadLen(span))
	}
	return
}

// decisionName is SPEC §2.0.1's four cases by their own names. THE HOST
// SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's division: the
// four constants are `nome.annot`'s and the four words are here, in three
// arms that must agree byte for byte or the gate says so.
func decisionName(v int32) string {
	switch v {
	case annot.XdUntouched():
		return "untouched"
	case annot.XdRun():
		return "run"
	case annot.XdStale():
		return "stale"
	case annot.XdSkip():
		return "skip"
	}
	return "?"
}

// idOf is how a fixture NAMES an element: by its `id`, and "" for one that
// has none or for no element at all. The two are not the same thing and the
// rows that care say so with a `found` of their own.
func idOf(nodes, attrs, text *port.Cells, el int32) string {
	if el < 0 {
		return ""
	}
	at, span, ok := attrOf(nodes, attrs, text, el, "id")
	if !ok {
		return ""
	}
	return runeText(text, at, span)
}

// `test/annot`'s `walks` section, the ten rows that answer ONE ELEMENT.
//
// TWO QUESTIONS AND ONE REPORT, which is why they are one kind. Seven rows
// ask which element the expansion walk reaches NEXT from the document root;
// three name an element with `force` and ask for the OUTERMOST pending
// ancestor at or above it. Different functions, same answer -- an element,
// named by its id -- and the fixture says outright which is being asked, so
// the starting point is an INPUT and not a guess. D597's test is about the
// report, and this is one report.
func annotPendingRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	spec, _ := caseField(c, 1)
	from, _ := caseField(c, 2)
	nodes, attrs, text, reg, was, root := annotSetup(html, spec)
	if from == "" {
		port.CellsPush(out, 1)
		port.CellsPush(out, 1)
		pushText(out, idOf(nodes, attrs, text,
			expand.NextPending(reg, was, nodes, text, root)))
		return
	}
	el := byID(nodes, attrs, text, from)
	if el < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 1)
		pushText(out, "")
		return
	}
	port.CellsPush(out, 1)
	port.CellsPush(out, 1)
	pushText(out, idOf(nodes, attrs, text,
		expand.OutermostPending(reg, was, nodes, text, el)))
}

// `test/annot`'s `walks` section, the four rows that answer A LIST -- every
// element one pass would expand, in the order it would take them. A list is
// a different report from an element, so it is a different kind.
func annotBatchRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	spec, _ := caseField(c, 1)
	nodes, attrs, text, reg, was, root := annotSetup(html, spec)
	batch := port.NewCells()
	expand.XdBatch(batch, reg, was, nodes, text, root)
	n := int32(port.CellsLen(batch))
	port.CellsPush(out, 1)
	port.CellsPush(out, n)
	for i := int32(0); i < n; i++ {
		pushText(out, idOf(nodes, attrs, text, port.CellsAt(batch, i)))
	}
}

// `test/annot`'s `decisions` section: what SPEC §2.0.1 decides about one
// element, given what the embedder has registered and what the document
// recorded.
func annotDecideRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	spec, _ := caseField(c, 1)
	id, _ := caseField(c, 2)
	nodes, attrs, text, reg, was, _ := annotSetup(html, spec)
	el := byID(nodes, attrs, text, id)
	if el < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 1)
		pushText(out, "")
		return
	}
	port.CellsPush(out, 1)
	port.CellsPush(out, 1)
	pushText(out, decisionName(annot.Decide(reg, was, nodes, text, el)))
}

// `test/annot`'s `payloads` section is a ROW corpus by D599's test: what it
// NEEDS is `annot/write-payload` and `annot/read-payload` over a `Cells` of
// code points, which is the Port and nothing else. So it runs in three arms
// where `bb annot` runs in one.
//
// THREE ANSWERS AND NOT ONE, because the section asks three things of each
// payload and a row that reported only the text would go green while the
// round trip was broken: what was WRITTEN, whether writing had to ENCODE,
// and what reading it back gives. The harness asks all three and so does
// this.
//
// AN ARENA RUN AND NOT A FRESH ARENA for the read, which is what every real
// caller hands over: `read-payload` is given the text it was written into,
// at the offset it was written at, and the harness's comment says the same.
func annotPayloadRow(out, c *port.Cells) {
	in, _ := caseField(c, 0)
	text := port.NewCells()
	at := int32(port.CellsLen(text))
	for _, r := range in {
		port.CellsPush(text, int32(r))
	}
	span := int32(port.CellsLen(text)) - at
	w := port.NewCells()
	enc := annot.WritePayload(w, text, at, span, 0)
	written := runeText(w, 0, int32(port.CellsLen(w)))

	wat := int32(port.CellsLen(text))
	for _, r := range written {
		port.CellsPush(text, int32(r))
	}
	wspan := int32(port.CellsLen(text)) - wat
	back := port.NewCells()
	ok := annot.ReadPayload(back, text, wat, wspan)

	port.CellsPush(out, enc)
	port.CellsPush(out, ok)
	// THE COUNT OF TEXTS AND THEN THE TEXTS, which is what `texts` in
	// `driverrows` reads: a run of `len cells…` is not self-delimiting, so
	// the stream says how many follow before the first one starts.
	port.CellsPush(out, 2)
	pushText(out, written)
	if ok == 1 {
		pushText(out, runeText(back, 0, int32(port.CellsLen(back))))
	} else {
		pushText(out, "")
	}
}

// runeText is an arena run as text -- CODE POINTS, which is what every arena
// in this engine holds and what `pushText` then writes out as UTF-8.
func runeText(c *port.Cells, at, span int32) string {
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(c, i)))
	}
	return sb.String()
}

// ---------------------------------------------------------- the tree walk
//
// `test/treeconf` is html5lib's tree-construction suite, 1,885 cases, and it
// is a ROW corpus by the test D599 settled: what it NEEDS is `tree/build`,
// `dom`, `slots`, `flat` and `tags` -- all kin on top of the `Port` -- and
// nothing from SPEC §8's `Engine`. Its INPUT being HTML does not make it a
// document case. So it runs in three arms where `bb treeconf` runs in one.
//
// ONE SECTION PER CASE AND NOT PER NODE, because `bn-begin` writes the
// section count up front and a row corpus is one row one section. A case's
// answer is therefore
//
//	ntree (record…)×ntree  nflat (record…)×nflat
//
// and a record is
//
//	depth class ns nattrs shadowmode shadowflags
//	len(name) name… len(public) public… len(system) system… len(data) data…
//	[ ans len(aname) aname… len(avalue) avalue… ]×nattrs
//
// THE CLASSES ARE THIS STAGE'S OWN CONTRACT and not `dom`'s enum: 0 element,
// 1 text, 2 comment, 3 doctype, 4 processing instruction, 5 template content,
// 6 shadow root, 7 the `assigned` marker. Same for the namespaces (0 html,
// 1 math, 2 svg; 0 none, 1 xlink, 2 xml, 3 xmlns) and the shadow flag bits.
// A stage may define a format; what it may not do is let kin's numbering
// leak, because a POSITION typed by hand in a bb script drifts when a table
// is reordered and a documented contract does not. D518's division, and the
// fifth place it has been settled.
//
// AND THE FLAT WALK IS ALWAYS ANSWERED, even for the cases whose corpus says
// nothing about it. It costs a second walk and it means the three arms are
// compared on the flattened tree everywhere, not only where html5lib's
// notation was extended to ask. D600.

type twalk struct {
	nodes, attrs, text, slotof *port.Cells
	out                        *port.Cells
	n                          int32
}

func (w *twalk) field(n, f int32) int32 { return dom.NodeAt(w.nodes, n, f) }

func (w *twalk) str(at, span int32) string {
	if span <= 0 {
		return ""
	}
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(w.text, i)))
	}
	return sb.String()
}

func treeNs(ns int32) int32 {
	switch ns {
	case dom.NsMathml():
		return 1
	case dom.NsSvg():
		return 2
	}
	return 0
}

func treeAttrNs(ns int32) int32 {
	switch ns {
	case dom.AnXlink():
		return 1
	case dom.AnXml():
		return 2
	case dom.AnXmlns():
		return 3
	}
	return 0
}

func treeClass(kind int32) int32 {
	switch kind {
	case dom.NkElement():
		return 0
	case dom.NkText():
		return 1
	case dom.NkComment():
		return 2
	case dom.NkDoctype():
		return 3
	case dom.NkPi():
		return 4
	case dom.NkFragment():
		return 5
	case dom.NkShadow():
		return 6
	}
	return -1
}

// marker emits a record that is not a node -- the `assigned` line, which is
// nome's notation for what a slot took. See `test/shadowdom/README.md`.
func (w *twalk) marker(depth int32) {
	// A RECORD IS A FIXED SHAPE AND THIS ONE IS NO EXCEPTION: six integers,
	// four length-prefixed strings, two spans. Writing ten where the reader
	// wants twelve is an off-by-two the READER discovers, four records later,
	// as an index out of bounds -- which is what a self-describing section
	// buys and a fixed record does not.
	port.CellsPush(w.out, depth)
	port.CellsPush(w.out, 7)
	for i := 0; i < 4; i++ {
		port.CellsPush(w.out, 0)
	}
	for i := 0; i < 4; i++ {
		pushText(w.out, "")
	}
	port.CellsPush(w.out, -1)
	port.CellsPush(w.out, -1)
	w.n++
}

func (w *twalk) self(n, depth int32) {
	kind := w.field(n, dom.NfKind())
	if kind == dom.NkDocument() {
		return
	}
	cls := treeClass(kind)
	if cls < 0 {
		return
	}
	var as [][3]interface{}
	if cls == 0 {
		for a := w.field(n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(w.attrs, a, dom.AfNext()) {
			as = append(as, [3]interface{}{
				treeAttrNs(dom.AttrAt(w.attrs, a, dom.AfNs())),
				w.str(dom.AttrAt(w.attrs, a, dom.AfName()),
					dom.AttrAt(w.attrs, a, dom.AfNameSpan())),
				w.str(dom.AttrAt(w.attrs, a, dom.AfValue()),
					dom.AttrAt(w.attrs, a, dom.AfValueSpan())),
			})
		}
	}
	mode, flags := int32(0), int32(0)
	if cls == 6 {
		if w.field(n, dom.NfShadowMode()) == dom.SrClosed() {
			mode = 1
		}
		raw := w.field(n, dom.NfShadowFlags())
		for i, bit := range []int32{dom.SrDelegatesFocus(), dom.SrSerializable(),
			dom.SrClonable(), dom.SrManualSlots(), dom.SrScopedRegistry()} {
			if raw&bit != 0 {
				flags |= 1 << uint(i)
			}
		}
	}
	port.CellsPush(w.out, depth)
	port.CellsPush(w.out, cls)
	port.CellsPush(w.out, treeNs(w.field(n, dom.NfNs())))
	port.CellsPush(w.out, int32(len(as)))
	port.CellsPush(w.out, mode)
	port.CellsPush(w.out, flags)
	pushText(w.out, w.str(w.field(n, dom.NfStart()), w.field(n, dom.NfSpan())))
	// THE DOCTYPE AND PI FIELDS ARE READ ONLY WHERE THEY EXIST. `dom`'s node
	// record is one shape for every kind, so `nf-public` on an ELEMENT is
	// whatever that slot holds for an element -- a real number, pointing at
	// real text, which came out as three bytes of the tag name shifted by
	// one. A field that is not this kind's is not empty; it is somebody
	// else's.
	pub, sys, data := "", "", ""
	pubSpan, sysSpan := int32(-1), int32(-1)
	if cls == 3 {
		pubSpan = w.field(n, dom.NfPublicSpan())
		sysSpan = w.field(n, dom.NfSystemSpan())
		pub = w.str(w.field(n, dom.NfPublic()), pubSpan)
		sys = w.str(w.field(n, dom.NfSystem()), sysSpan)
	}
	if cls == 4 {
		data = w.str(w.field(n, dom.NfData()), w.field(n, dom.NfDataSpan()))
	}
	pushText(w.out, pub)
	pushText(w.out, sys)
	pushText(w.out, data)
	// AND WHETHER A DOCTYPE HAD A PUBLIC OR SYSTEM ID AT ALL, which is not
	// the same question as whether it was empty: `<!DOCTYPE html>` and
	// `<!DOCTYPE html "" "">` print differently and both have empty strings.
	port.CellsPush(w.out, pubSpan)
	port.CellsPush(w.out, sysSpan)
	for _, a := range as {
		port.CellsPush(w.out, a[0].(int32))
		pushText(w.out, a[1].(string))
		pushText(w.out, a[2].(string))
	}
	w.n++
}

func (w *twalk) assignedTo(slot int32) []int32 {
	var out []int32
	if slots.SlotOf(w.slotof, slot) != -1 {
		return out
	}
	root := slot
	for root >= 0 && w.field(root, dom.NfKind()) != dom.NkShadow() {
		root = w.field(root, dom.NfParent())
	}
	if root < 0 {
		return out
	}
	host := w.field(root, dom.NfParent())
	if host < 0 {
		return out
	}
	for c := dom.FirstChild(w.nodes, host); c >= 0; c = w.field(c, dom.NfNext()) {
		if slots.SlotOf(w.slotof, c) == slot {
			out = append(out, c)
		}
	}
	return out
}

func (w *twalk) walk(n, depth int32) {
	w.self(n, depth)
	if w.field(n, dom.NfKind()) == dom.NkElement() {
		if kids := w.assignedTo(n); len(kids) > 0 {
			w.marker(depth + 1)
			for _, k := range kids {
				w.walk(k, depth+2)
			}
		}
	}
	next := depth
	if w.field(n, dom.NfKind()) != dom.NkDocument() {
		next++
	}
	if sh := w.field(n, dom.NfShadow()); sh >= 0 {
		w.walk(sh, next)
	}
	for c := dom.FirstChild(w.nodes, n); c >= 0; c = w.field(c, dom.NfNext()) {
		w.walk(c, next)
	}
}

func (w *twalk) flatWalk(n, depth int32) {
	if w.field(n, dom.NfKind()) != dom.NkDocument() {
		w.self(n, depth)
		depth++
	}
	kids, stack := port.NewCells(), port.NewCells()
	got := flat.FlatChildren(kids, stack, w.nodes, w.slotof, n)
	for i := int32(0); i < got; i++ {
		w.flatWalk(port.CellsAt(kids, i), depth)
	}
}

// treeContext turns a `#document-fragment` line into the tag id and namespace
// the fragment algorithm wants. `svg path` and `math mi` name a namespace; a
// bare name is HTML.
func treeContext(spec string) (int32, int32) {
	space := dom.NsHtml()
	name := spec
	if a, b, ok := strings.Cut(spec, " "); ok {
		name = b
		switch a {
		case "svg":
			space = dom.NsSvg()
		case "math":
			space = dom.NsMathml()
		}
	}
	return tags.TagIdBlob([]byte(name), 0, int32(len(name))), space
}

// treeMode picks the tokenizer state a context element implies -- `innerHTML`
// on a <title> reads RCDATA, on a <script> script data.
func treeMode(tag, space int32) int32 {
	if space != dom.NsHtml() {
		return 0
	}
	switch tag {
	case tags.TagTitle(), tags.TagTextarea():
		return 1
	case tags.TagStyle(), tags.TagXmp(), tags.TagIframe(), tags.TagNoembed(),
		tags.TagNoframes():
		return 2
	case tags.TagScript():
		return 3
	case tags.TagPlaintext():
		return 4
	}
	return 0
}

// annotDocRow answers `test/annot`'s `documents`: what a PARSED DOCUMENT
// already says about annotation, before any embedder is involved -- how many
// registry comments it carries, and what state the annotation on a named
// element holds.
//
// NO REGISTRY IS BUILT HERE, unlike every other `annot` kind. These rows ask
// about the document ALONE: `CountRegistry` counts comments and `ExpandedAt`
// finds an annotation, and neither takes a registry. A row that built one
// would be a row implying the answer depends on it.
//
// FOUR ANSWERS, AND THE LAST TWO ARE D605's DISTINCTION TWICE OVER. `present`
// says whether there is an annotation at all, which is a different answer
// from one whose state is empty -- `not annotated` and `no state` are the two
// rows, and a kind reporting only the text would call them the same thing.
// `ok` says whether the payload could be READ, which is different again from
// reading as nothing.
func annotDocRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	on, _ := caseField(c, 1)
	nodes, attrs := port.NewCells(), port.NewCells()
	text := port.NewCells()
	stack, st, afe := port.NewCells(), port.NewCells(), port.NewCells()
	toks := port.NewCells()
	root := tree.Build([]byte(html), nodes, attrs, text, stack, st, afe, toks)

	port.CellsPush(out, annot.CountRegistry(nodes, text, root))
	if on == "" {
		port.CellsPush(out, 1)
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		port.CellsPush(out, 1)
		pushText(out, "")
		return
	}
	el := byID(nodes, attrs, text, on)
	if el < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		port.CellsPush(out, 1)
		pushText(out, "")
		return
	}
	ann := annot.ExpandedAt(nodes, text, el)
	if ann < 0 {
		port.CellsPush(out, 1)
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		port.CellsPush(out, 1)
		pushText(out, "")
		return
	}
	at := annot.CommentAt(nodes, ann)
	span := annot.CommentLen(nodes, ann)
	w := port.NewCells()
	ok := annot.ReadPayload(w, text, annot.PayloadAt(text, at, span),
		annot.PayloadLen(span))
	port.CellsPush(out, 1)
	port.CellsPush(out, 1)
	port.CellsPush(out, ok)
	port.CellsPush(out, 1)
	pushText(out, runeText(w, 0, int32(port.CellsLen(w))))
}

// expanderAnswer plays the EMBEDDER for `test/annot`'s `runs`: the fixture
// writes what an expander would answer onto the element itself, as
// `data-shadow`, `data-children` and `data-state`, and an element carrying
// none of them is an expander that DECLINED -- which still counts as a run.
//
// THE ATTRIBUTE NAMES ARE THE FIXTURE'S AND THE FLAGS ARE `expand`'s, which
// is the same division `annotapply` makes with its numbered parts. Here the
// fixture has no numbers to send, because the answer is per ELEMENT and the
// loop finds the elements; so the driver reads the names.
func expanderAnswer(nodes, attrs, text *port.Cells, el int32) (int32, []byte, []byte, []byte) {
	var flags int32
	sh, kd, stt := []byte{}, []byte{}, []byte{}
	if at, span, ok := attrOf(nodes, attrs, text, el, "data-shadow"); ok {
		flags |= expand.XaShadow()
		sh = []byte(runeText(text, at, span))
	}
	if at, span, ok := attrOf(nodes, attrs, text, el, "data-children"); ok {
		flags |= expand.XaChildren()
		kd = []byte(runeText(text, at, span))
	}
	if at, span, ok := attrOf(nodes, attrs, text, el, "data-state"); ok {
		flags |= expand.XaState()
		stt = []byte(runeText(text, at, span))
	}
	return flags, sh, kd, stt
}

// docElement is what a run's expectation is written against: the document
// node has no name to print, so the notation starts at the first element
// under it.
func docElement(nodes *port.Cells, root int32) int32 {
	for c := dom.FirstChild(nodes, root); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
		if dom.NodeAt(nodes, c, dom.NfKind()) == dom.NkElement() {
			return c
		}
	}
	return root
}

// annotRunRow answers `test/annot`'s `runs`, the rows that drive the whole
// fixpoint: how many times the loop RAN, and the tree it left behind.
//
// TWO ANSWERS AND NOT ONE, for D623's reason: `declining still counts` is a
// row about the COUNT and `nothing registered` is a row about both, and a
// row reporting only the tree would go green while the loop ran twice for
// one expansion. The corpus states both outright.
//
// THE LOOP IS BOUNDED AT 64 and that bound is not decoration: a driver that
// never reached the fixpoint would HANG rather than fail, and a gate that
// hangs says nothing. The harness this replaces says the same in the same
// place.
func annotRunRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	spec, _ := caseField(c, 1)
	nodes, attrs, text, reg, was, root := annotSetup(html, spec)
	state := port.NewCells()
	expand.XdInit(state, root)
	stack, st, afe := port.NewCells(), port.NewCells(), port.NewCells()
	toks := port.NewCells()
	runs := int32(0)
	for runs < 64 {
		el := expand.XdNext(state, reg, was, nodes, text)
		if el < 0 {
			break
		}
		runs++
		flags, sh, kd, stt := expanderAnswer(nodes, attrs, text, el)
		expand.XdApply(state, nodes, attrs, text, stack, st, afe, toks,
			port.NewCells(), el, flags, sh, kd, stt)
	}
	w := &twalk{nodes: nodes, attrs: attrs, text: text, slotof: port.NewCells()}
	body := port.NewCells()
	w.out, w.n = body, 0
	w.walk(docElement(nodes, root), 0)
	port.CellsPush(out, runs)
	port.CellsPush(out, w.n)
	for i := int32(0); i < int32(port.CellsLen(body)); i++ {
		port.CellsPush(out, port.CellsAt(body, i))
	}
}

// annotCycleRow answers the one row in `runs` that asks a different question:
// what happens when the embedder FORCES an element whose own ancestor is
// already on the path. The driver is stepped once to put the outer element
// there, and then asked to force the inner one.
//
// A KIND WITH ONE ROW, and that is D597's test answered honestly rather than
// grudgingly: a kind is a REPORT, and this one answers `refused` plus a PATH
// where `annotrun` answers a count plus a tree. Folding it in would mean a
// kind whose two halves are told apart by which field the corpus left out,
// which is the discriminator by absence D605 settled against. The row count
// is not the test and never was.
func annotCycleRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	spec, _ := caseField(c, 1)
	force, _ := caseField(c, 2)
	nodes, attrs, text, reg, was, root := annotSetup(html, spec)
	el := byID(nodes, attrs, text, force)
	if el < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	state := port.NewCells()
	expand.XdInit(state, root)
	expand.XdNext(state, reg, was, nodes, text)
	refused := int32(0)
	if expand.XdForce(state, reg, was, nodes, text, el) == expand.XdCycle() {
		refused = 1
	}
	n := expand.XdDepth(state)
	port.CellsPush(out, 1)
	port.CellsPush(out, refused)
	port.CellsPush(out, n)
	for i := int32(0); i < n; i++ {
		pushText(out, idOf(nodes, attrs, text, expand.XdAt(state, i)))
	}
}

// annotApplyRow answers `test/annot`'s `applies`: the three parts an expander
// gives, put onto a named element, and the TREE that comes out.
//
// THE DRIVER HANDS OVER THE TREE AND THE SCRIPT WRITES THE NOTATION, which is
// D601's division and the reason this kind costs no walker at all: `treeconf`
// already emits a record stream carrying everything `test/annot`'s notation
// needs, and what the corpus spells is nome's own shorthand for a subtree
// rather than a fact about the arena. Handing over the records and comparing
// what three arms BUILT is the stronger claim; rendering here would compare
// three copies of a renderer instead.
//
// AND THE SLOT ASSIGNMENT IS NOT RUN, unlike `treeconf`'s. `slots/assign` is
// what makes the walk emit `assigned` markers, and `test/annot`'s notation has
// none -- its `<slot>` rows are about where the slot LANDED, not what it took.
//
// THE FLAGS ARE THE SCRIPT'S NUMBERING AND NOT `expand`'s -- 1 shadow, 2
// children, 4 state -- because a script sending `expand.XaShadow()` would be a
// script that had read the enum, which is D602. Which parts an expander
// ANSWERED is the question these rows ask, and a part that is absent is a
// different answer from a part that is empty: `empty shadow renders nothing`
// is a row about exactly that.
func annotApplyRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	on, _ := caseField(c, 1)
	parts := caseCells(c, 2)[0]
	shadow, _ := caseField(c, 3)
	kids, _ := caseField(c, 4)
	state, _ := caseField(c, 5)

	w := &twalk{nodes: port.NewCells(), attrs: port.NewCells(),
		text: port.NewCells(), slotof: port.NewCells()}
	stack, st, afe := port.NewCells(), port.NewCells(), port.NewCells()
	toks := port.NewCells()
	tree.Build([]byte(html), w.nodes, w.attrs, w.text, stack, st, afe, toks)
	el := byID(w.nodes, w.attrs, w.text, on)
	if el < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	var flags int32
	sh, kd, stt := []byte{}, []byte{}, []byte{}
	if parts&1 != 0 {
		flags |= expand.XaShadow()
		sh = []byte(shadow)
	}
	if parts&2 != 0 {
		flags |= expand.XaChildren()
		kd = []byte(kids)
	}
	if parts&4 != 0 {
		flags |= expand.XaState()
		stt = []byte(state)
	}
	expand.ApplyAnswer(w.nodes, w.attrs, w.text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		el, flags, sh, kd, stt)

	body := port.NewCells()
	w.out, w.n = body, 0
	w.walk(el, 0)
	port.CellsPush(out, 1)
	port.CellsPush(out, w.n)
	for i := int32(0); i < int32(port.CellsLen(body)); i++ {
		port.CellsPush(out, port.CellsAt(body, i))
	}
}

func treeRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	ctx, _ := caseField(c, 1)
	w := &twalk{nodes: port.NewCells(), attrs: port.NewCells(),
		text: port.NewCells(), slotof: port.NewCells()}
	b := []byte(html)
	stack, st, afe := port.NewCells(), port.NewCells(), port.NewCells()
	toks := port.NewCells()
	var root int32
	if ctx == "" {
		root = tree.Build(b, w.nodes, w.attrs, w.text, stack, st, afe, toks)
	} else {
		tag, space := treeContext(ctx)
		root = tree.BuildFragment(b, w.nodes, w.attrs, w.text, stack, st, afe,
			toks, tag, space, treeMode(tag, space), 0)
	}
	slots.Assign(w.slotof, w.nodes, w.attrs, w.text)

	body := port.NewCells()
	w.out, w.n = body, 0
	if ctx == "" {
		w.walk(root, 0)
	} else {
		// A fragment's `#document` is the CHILDREN of the root, at depth
		// zero -- the root itself is scaffolding.
		for k := dom.FirstChild(w.nodes, root); k >= 0; k = w.field(k, dom.NfNext()) {
			w.walk(k, 0)
		}
	}
	ntree := w.n
	flatBody := port.NewCells()
	w.out, w.n = flatBody, 0
	w.flatWalk(root, 0)
	nflat := w.n

	port.CellsPush(out, ntree)
	for i := int32(0); i < int32(port.CellsLen(body)); i++ {
		port.CellsPush(out, port.CellsAt(body, i))
	}
	port.CellsPush(out, nflat)
	for i := int32(0); i < int32(port.CellsLen(flatBody)); i++ {
		port.CellsPush(out, port.CellsAt(flatBody, i))
	}
}

// tokenRow answers one html5lib TOKENIZER case: the raw token stream, as the
// `kind start span` triples `nome.tokens` writes.
//
// THE SMALLEST KIND IN THIS FILE, AND THAT IS THE POINT. The Go harness this
// replaced was 361 lines, and all but twenty were RECONSTRUCTION:
// a text run becomes a Character, a charref becomes the Character it denotes,
// an attribute name and value pair up into the map a StartTag carries, runs
// merge, names lowercase, a repeated attribute keeps the first, NUL becomes
// U+FFFD, CR and CRLF become LF. That file said so itself -- "anything that
// rewrites belongs to whoever builds the strings" -- and what builds the
// strings is the consumer, because the stream points INTO the input rather
// than carrying text.
//
// So the driver hands over the offsets and nothing else, and the three arms
// are compared on the RAW STREAM, which is a stronger claim than comparing
// what a reconstruction made of it. D601.
//
// THE CASE IS `src mode tag`: the source with CR and CRLF already turned into
// LF, because the spec puts that BEFORE the tokenizer -- it is the one rewrite
// that moves the offsets, so it cannot be done after.
func tokenRow(out, c *port.Cells) {
	src, _ := caseField(c, 0)
	mode := caseCells(c, 1)[0]
	tag, _ := caseField(c, 2)
	s := port.NewCells()
	tokens.TokenizeIn(s, []byte(src), mode, []byte(tag))
	n := int32(port.CellsLen(s))
	port.CellsPush(out, n)
	for i := int32(0); i < n; i++ {
		port.CellsPush(out, port.CellsAt(s, i))
	}
}

// boxRecord writes one box and its subtree in pre-order, and answers how many
// records it wrote.
//
// A RECORD IS `class inner count` AND A NAME. The classes are this stage's
// own contract, as `--stage=rows --kind=treeconf`'s are: 0 an element box
// named by its tag, 1 a text box, 2 an anonymous box named by its inner type,
// 3 a list marker. `inner` rides along so the script can name an anonymous
// box -- `anon-table`, `anon-row`, `anon-cell`, `anon-wrap`, or `anon` -- and
// `count` is how many children follow, so the script rebuilds the nesting
// without a depth.
//
// A TEXT BOX WHOSE TEXT SQUEEZES TO NOTHING IS STILL A RECORD, and the script
// drops it. The Go harness drops it during the walk, which means its child
// count and its notation disagree by one wherever that happens; keeping the
// record and dropping the SPELLING is the same answer and is the split this
// driver is built on.
// splitOn is whether this box is a CONTINUATION fragment -- one of several the
// same box was broken into, and not the first.
func splitOn(boxes *port.Cells, b int32) bool {
	sp := boxtree.BxAt(boxes, b, boxtree.BfSplit())
	return sp >= 0 && sp != b
}

func boxRecord(d *nomeapi.Document, boxes, kids *port.Cells, b int32,
	out *port.Cells) int32 {
	if b < 0 {
		return 0
	}
	// A PSEUDO-ELEMENT'S OWN NODE (D1235) reads as its sentinel here: the
	// notation names the generated box, not the node that styles it.
	el := boxtree.BxGeneratedEl(d.Nodes, d.Text, boxtree.BxAt(boxes, b, boxtree.BfEl()))
	inner := boxtree.BxAt(boxes, b, boxtree.BfInner())
	n := boxtree.BxAt(boxes, b, boxtree.BfCount())
	cls, name := int32(2), ""
	switch {
	case el == boxtree.BxMarker():
		cls = 3
	// A GENERATED BOX IS ITS OWN CLASS, two of them (D775): a `::before` and a
	// `::after` are told apart from an anonymous box by the sentinel `bf-el`
	// carries, the way a marker box is -- and the notation has to be able to
	// say which, because `anon[…]` where `before[…]` belongs is a tree that
	// reads as the grouping pass's work rather than as the cascade's.
	//
	// AND THE INNER TYPE TRAVELS IN `anonCode`'s CELL, which it already did:
	// the script names an anonymous box by its inner type, and for these two
	// it appends the inner type where it is not the common `flow` -- which is
	// how `before(flow-root)`, an inline-block generated box, is a different
	// row from `before`.
	// AND A CONTINUATION OF ONE IS TWO MORE (D781), because a generated box may
	// be split: an inline `::before` holding the element's descendants is
	// broken around a block like any other inline box, and a notation that
	// could not say so would print two `::before` boxes for one.
	case el == boxtree.BxBefore():
		cls = 5
		if splitOn(boxes, b) {
			cls = 7
		}
	case el == boxtree.BxAfter():
		cls = 6
		if splitOn(boxes, b) {
			cls = 8
		}
	case el >= 0 && dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkText():
		cls = 1
		name = strings.Join(strings.Fields(d.ChildTextOf(el)), "")
		// AND A TEXT BOX OF NOTHING BUT SPACE IS STILL A BOX (D749), which
		// the collapsed name cannot say: one space says it, and the script
		// prints that as `' '`.
		if name == "" && d.ChildTextOf(el) != "" {
			name = " "
		}
	case el >= 0:
		cls = 0
		name = d.TagName(el)
		// A CONTINUATION FRAGMENT gets a prime in the notation. Without it
		// `span[…] p[…] span[…]` reads as two sibling spans, which is a
		// different tree from one span broken around a block.
		if splitOn(boxes, b) {
			cls = 4
		}
	}
	port.CellsPush(out, cls)
	port.CellsPush(out, anonCode(inner))
	port.CellsPush(out, n)
	pushText(out, name)
	wrote := int32(1)
	for k := int32(0); k < n; k++ {
		wrote += boxRecord(d, boxes, kids, boxtree.BxKid(boxes, kids, b, k), out)
	}
	return wrote
}

// outerCode, innerCode and anonCode map `nome.display`'s enums onto THIS
// STAGE'S OWN CONTRACT, and they exist because the first draft did not.
//
// The script had `{0 "block" 1 "inline" 2 "contents" 3 "none"}` written into
// it, which is `display`'s numbering as somebody guessed it -- and `ot-none`
// is 0, `ot-contents` 1, `ot-block` 2. Thirty-seven of sixty-four cases
// failed and the root of every document came out `contents/none`. D518 says
// a POSITION typed by hand drifts when a table is reordered; here it did not
// even need reordering, because it was never right. The rule was written for
// `--kind=treeconf` in this same session and then broken one stage along, so
// what it needs is not another statement of it but a FUNCTION at the boundary
// -- which is what these three are. D602.
func outerCode(o int32) int32 {
	switch o {
	case display.OtBlock():
		return 0
	case display.OtInline():
		return 1
	case display.OtContents():
		return 2
	case display.OtNone():
		return 3
	}
	return -1
}

func innerCode(i int32) int32 {
	switch i {
	case display.ItFlow():
		return 0
	case display.ItFlowRoot():
		return 1
	case display.ItNone():
		return 2
	case display.ItTable():
		return 3
	case display.ItFlex():
		return 4
	case display.ItGrid():
		return 5
	}
	return -1
}

// anonCode is which RULE made an anonymous box, which is what names it in a
// row: the table fixup makes five different ones and a tree of
// `anon[anon[anon[…]]]` says nothing about which is which.
func anonCode(inner int32) int32 {
	switch inner {
	case display.ItTable():
		return 1
	case display.ItTableRow():
		return 2
	case display.ItTableCell():
		return 3
	case display.ItFlowRoot():
		return 4
	}
	return 0
}

// selectorRow answers one row of WPT's `dom/nodes/selectors.js`: does the
// selector COMPILE, and if it does, which elements of the document match it.
//
// A ROW AND NOT A DOCUMENT, by D599's test: `selectors/parse-selector` and
// `selectors/matches` are kin on the `Port`, `tree/build` makes the tree, and
// no `Engine` is anywhere near it. So it runs in three arms.
//
// THE CASE IS `html selector` and the answer is `ok n (len bytes…)×n`, the
// strings being the matching elements' `id`s IN DOCUMENT ORDER. `ok` is 0 for
// a selector the parser refuses, which is what the corpus's INVALID list is
// entirely about -- and it is a state of its own rather than an empty match
// list, because "refused" and "matched nothing" are different answers and the
// corpus asserts both. D605.
//
// THE `id` AND NOT THE ELEMENT INDEX, because an index is nome's arena
// position and the corpus is WPT's: `expect` is a list of ids, so an index
// would have to be turned back into one by somebody, and the somebody that
// has the arena is this side.
func selectorRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	sel, _ := caseField(c, 1)
	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	slotof := port.NewCells()
	root := tree.Build([]byte(html), nodes, attrs, text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	slots.Assign(slotof, nodes, attrs, text)

	sb := []byte(sel)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	prog := port.NewCells()
	if selectors.ParseSelector(prog, sb, toks) < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	str := func(at, span int32) string {
		if span <= 0 {
			return ""
		}
		var b strings.Builder
		for i := at; i < at+span; i++ {
			b.WriteRune(rune(port.CellsAt(text, i)))
		}
		return b.String()
	}
	idOf := func(n int32) string {
		for a := dom.NodeAt(nodes, n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
			if str(dom.AttrAt(attrs, a, dom.AfName()),
				dom.AttrAt(attrs, a, dom.AfNameSpan())) == "id" {
				return str(dom.AttrAt(attrs, a, dom.AfValue()),
					dom.AttrAt(attrs, a, dom.AfValueSpan()))
			}
		}
		return ""
	}
	// THE DOCUMENT ELEMENT IS THE ROOT FOR `:root`, and it is the LAST
	// element child rather than the first -- which is what `bb selectors`
	// does and what a document with a comment before `<html>` needs.
	docEl := int32(-1)
	for k := dom.FirstChild(nodes, root); k >= 0; k = dom.NodeAt(nodes, k, dom.NfNext()) {
		if dom.NodeAt(nodes, k, dom.NfKind()) == dom.NkElement() {
			docEl = k
		}
	}
	bounds := port.NewCells()
	reg := port.NewCells()
	var ids []string
	var walk func(int32)
	walk = func(n int32) {
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			if selectors.Matches(nodes, attrs, text, sb, toks, prog, bounds,
				n, docEl, slotof, reg, -1) == 1 {
				if id := idOf(n); id != "" {
					ids = append(ids, id)
				}
			}
		}
		for k := dom.FirstChild(nodes, n); k >= 0; k = dom.NodeAt(nodes, k, dom.NfNext()) {
			walk(k)
		}
	}
	walk(root)
	port.CellsPush(out, 1)
	port.CellsPush(out, int32(len(ids)))
	for _, id := range ids {
		pushText(out, id)
	}
}

// specRow answers one of CSS Selectors 4 §17's worked examples: what a
// selector COUNTS, as the three numbers §17 writes.
//
// THE PACKING IS UNDONE HERE AND NOT IN THE SCRIPT. `selectors/specificity`
// answers one integer with the three fields at 2^20 and 2^10, which is kin's
// arithmetic; a script dividing by 1048576 would be a script that had read
// `spec-pack`. D605's rule, one stage along.
func specRow(out, c *port.Cells) {
	sel, _ := caseField(c, 0)
	sb := []byte(sel)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	prog := port.NewCells()
	if selectors.ParseSelector(prog, sb, toks) < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	sp := selectors.Specificity(prog, 0)
	port.CellsPush(out, 1)
	port.CellsPush(out, sp/1048576)
	port.CellsPush(out, (sp/1024)%1024)
	port.CellsPush(out, sp%1024)
}

// scopedRow answers one row of nome's OWN selector fixtures: the same question
// as `--kind=selectors` with three things WPT's corpus cannot express.
//
//   - a SCOPING ROOT -- `:host` and `::part()` are asked from inside a shadow
//     tree, and the fixture names the HOST whose shadow root that is
//   - a REGISTRY -- `:defined` is about which custom element names have been
//     registered, which is a fact about the engine and not the document
//   - a DETACHED subtree, because `expand.json` asks what a query answers
//     after one
//
// AND THE WALK DESCENDS INTO SHADOW ROOTS where `--kind=selectors`' does not,
// which is the whole reason these fixtures are nome's own: WPT builds its
// shadow trees with script and nome runs none (SPEC §4).
//
// THE REGISTRY ARRIVES AS TEXT, one `name<TAB>token` per line with an empty
// token meaning none. A tab and a newline are in no element name, so the
// encoding costs nothing and the script owns it. D606.
func scopedRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	sel, _ := caseField(c, 1)
	scopeID, _ := caseField(c, 2)
	regSpec, _ := caseField(c, 3)
	detachID, _ := caseField(c, 4)

	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	slotof := port.NewCells()
	root := tree.Build([]byte(html), nodes, attrs, text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	slots.Assign(slotof, nodes, attrs, text)

	str := func(at, span int32) string {
		if span <= 0 {
			return ""
		}
		var b strings.Builder
		for i := at; i < at+span; i++ {
			b.WriteRune(rune(port.CellsAt(text, i)))
		}
		return b.String()
	}
	idOf := func(n int32) string {
		for a := dom.NodeAt(nodes, n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
			if str(dom.AttrAt(attrs, a, dom.AfName()),
				dom.AttrAt(attrs, a, dom.AfNameSpan())) == "id" {
				return str(dom.AttrAt(attrs, a, dom.AfValue()),
					dom.AttrAt(attrs, a, dom.AfValueSpan()))
			}
		}
		return ""
	}
	var all []int32
	var collect func(int32)
	collect = func(n int32) {
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			all = append(all, n)
		}
		if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
			collect(sh)
		}
		for k := dom.FirstChild(nodes, n); k >= 0; k = dom.NodeAt(nodes, k, dom.NfNext()) {
			collect(k)
		}
	}
	byID := func(want string) int32 {
		var found int32 = -1
		var w func(int32)
		w = func(n int32) {
			if found >= 0 {
				return
			}
			if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() && idOf(n) == want {
				found = n
				return
			}
			if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
				w(sh)
			}
			for k := dom.FirstChild(nodes, n); k >= 0; k = dom.NodeAt(nodes, k, dom.NfNext()) {
				w(k)
			}
		}
		w(root)
		return found
	}

	reg := port.NewCells()
	buildRegistry(reg, text, regSpec)
	if detachID != "" {
		if n := byID(detachID); n >= 0 {
			dom.Detach(nodes, n)
		}
	}

	sb := []byte(sel)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	prog := port.NewCells()
	if selectors.ParseSelector(prog, sb, toks) < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	scope := int32(-1)
	if scopeID != "" {
		if host := byID(scopeID); host >= 0 {
			scope = dom.NodeAt(nodes, host, dom.NfShadow())
		}
	}
	docEl := int32(-1)
	for k := dom.FirstChild(nodes, root); k >= 0; k = dom.NodeAt(nodes, k, dom.NfNext()) {
		if dom.NodeAt(nodes, k, dom.NfKind()) == dom.NkElement() {
			docEl = k
		}
	}
	bounds := port.NewCells()
	collect(root)
	var ids []string
	for _, n := range all {
		if selectors.Matches(nodes, attrs, text, sb, toks, prog, bounds, n,
			docEl, slotof, reg, scope) == 1 {
			if id := idOf(n); id != "" {
				ids = append(ids, id)
			}
		}
	}
	port.CellsPush(out, 1)
	port.CellsPush(out, int32(len(ids)))
	for _, id := range ids {
		pushText(out, id)
	}
}

// expandRow answers one row of `test/selectors/expand.json`: what the
// EXPANSION CONTEXT (SPEC §2.0.2) answers about the document.
//
// NO WEB CORPUS ASKS THESE, which is why the fixture is nome's own.
// `ctx.children`, `ctx.ancestors`, `ctx.closest`, `ctx.query`, `ctx.root` and
// `ctx.live` are what an expander is handed, and they are the FLAT tree's
// questions -- a shadow root hangs off its host by a second edge (D80), so a
// plain walk cannot reach it and these six are how an expander does.
//
// A ROOT IS OFTEN NOT AN ELEMENT, so it is NAMED rather than listed by id:
// `document` for the document, `shadow:<host>` for a shadow root, and the id
// otherwise. That naming is the corpus's notation and would normally be the
// script's -- it is here because the DISTINCTION is `dom`'s (`nk-document`
// against `nk-shadow` against an element), and a script deciding it would be
// a script reading kin's enum. So the driver answers the name and the script
// compares strings. D607.
func expandRow(out, c *port.Cells) {
	html, _ := caseField(c, 0)
	kind, _ := caseField(c, 1)
	fromID, _ := caseField(c, 2)
	sel, _ := caseField(c, 3)
	detachID, _ := caseField(c, 4)

	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	slotof := port.NewCells()
	root := tree.Build([]byte(html), nodes, attrs, text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	slots.Assign(slotof, nodes, attrs, text)

	str := func(at, span int32) string {
		if span <= 0 {
			return ""
		}
		var b strings.Builder
		for i := at; i < at+span; i++ {
			b.WriteRune(rune(port.CellsAt(text, i)))
		}
		return b.String()
	}
	idOf := func(n int32) string {
		if n < 0 {
			return ""
		}
		for a := dom.NodeAt(nodes, n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
			if str(dom.AttrAt(attrs, a, dom.AfName()),
				dom.AttrAt(attrs, a, dom.AfNameSpan())) == "id" {
				return str(dom.AttrAt(attrs, a, dom.AfValue()),
					dom.AttrAt(attrs, a, dom.AfValueSpan()))
			}
		}
		return ""
	}
	// THE ID MAP IS BUILT BEFORE THE DETACH, and that is what two of this
	// fixture's rows are about: `root` of a DETACHED element is itself, and
	// `live` of one is false -- both of which have to be ASKABLE, and a
	// lookup that walked from the document root after the detach could not
	// find the element to ask about. `kin/scripts/selectors.go` builds its
	// map in `build()` for the same reason.
	byID := map[string]int32{}
	var index func(int32)
	index = func(n int32) {
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			if id := idOf(n); id != "" {
				if _, seen := byID[id]; !seen {
					byID[id] = n
				}
			}
		}
		if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
			index(sh)
		}
		for k := dom.FirstChild(nodes, n); k >= 0; k = dom.NodeAt(nodes, k, dom.NfNext()) {
			index(k)
		}
	}
	index(root)
	find := func(want string) int32 {
		if n, ok := byID[want]; ok {
			return n
		}
		return -1
	}
	if detachID != "" {
		if n := find(detachID); n >= 0 {
			dom.Detach(nodes, n)
		}
	}
	el := find(fromID)
	if el < 0 {
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	docEl := int32(-1)
	for k := dom.FirstChild(nodes, root); k >= 0; k = dom.NodeAt(nodes, k, dom.NfNext()) {
		if dom.NodeAt(nodes, k, dom.NfKind()) == dom.NkElement() {
			docEl = k
		}
	}
	reg := port.NewCells()
	answer := func(ids []string) {
		port.CellsPush(out, 1)
		port.CellsPush(out, int32(len(ids)))
		for _, id := range ids {
			pushText(out, id)
		}
	}
	list := port.NewCells()
	switch kind {
	case "children":
		expand.Children(list, nodes, el)
	case "ancestors":
		expand.Ancestors(list, nodes, el)
	case "root":
		n := expand.RootOf(nodes, el)
		switch dom.NodeAt(nodes, n, dom.NfKind()) {
		case dom.NkDocument():
			answer([]string{"document"})
			return
		case dom.NkShadow():
			answer([]string{"shadow:" + idOf(dom.NodeAt(nodes, n, dom.NfParent()))})
			return
		}
		if id := idOf(n); id != "" {
			answer([]string{id})
			return
		}
		answer(nil)
		return
	case "live":
		if expand.Live(nodes, el, root) == 1 {
			answer([]string{fromID})
		} else {
			answer(nil)
		}
		return
	case "closest", "query":
		sb := []byte(sel)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, sb)
		prog := port.NewCells()
		if selectors.ParseSelector(prog, sb, toks) < 0 {
			port.CellsPush(out, 0)
			port.CellsPush(out, 0)
			return
		}
		bounds := port.NewCells()
		if kind == "closest" {
			n := expand.Closest(nodes, attrs, text, sb, toks, prog, bounds,
				el, docEl, slotof, reg, -1)
			if n < 0 {
				answer(nil)
			} else {
				answer([]string{idOf(n)})
			}
			return
		}
		expand.Query(list, nodes, attrs, text, sb, toks, prog, bounds, el,
			docEl, slotof, reg, -1)
	default:
		port.CellsPush(out, 0)
		port.CellsPush(out, 0)
		return
	}
	var ids []string
	for i := int32(0); i < int32(port.CellsLen(list)); i++ {
		if id := idOf(port.CellsAt(list, i)); id != "" {
			ids = append(ids, id)
		}
	}
	answer(ids)
}

var packLines []string

// packsFromEnv is D1462's knobs (see where it is called), or nil.
func packsFromEnv() *nomeapi.Packs {
	mode := map[string]nomeapi.PacksMode{"never": nomeapi.PacksNever, "cache": nomeapi.PacksCache, "auto": nomeapi.PacksAuto}[os.Getenv("NOME_PACK_MODE")]
	if mode == 0 {
		return nil
	}
	p := nomeapi.NewPacks().Mode(mode).Fetcher(nomeapi.HTTPPackFetcher()).CacheDir(os.Getenv("NOME_PACK_CACHE"))
	// D1473: NOME_PACK_REQUIRED=1 fails the render on a request left unanswered.
	p.Required(os.Getenv("NOME_PACK_REQUIRED") == "1")
	// D1478: NOME_PACK_CACHE_LIMIT caps the cache, in bytes.
	if l := os.Getenv("NOME_PACK_CACHE_LIMIT"); l != "" {
		n, _ := strconv.ParseInt(l, 10, 64)
		p.CacheLimit(n)
	}
	if m := os.Getenv("NOME_PACK_MIRRORS"); m != "" {
		p.Mirrors(strings.Split(m, ","), true)
	}
	if c := os.Getenv("NOME_PACK_CATALOGUE"); c != "" {
		b, err := os.ReadFile(c)
		if err != nil {
			die(err.Error())
		}
		p.Catalogue(b)
	}
	hook := os.Getenv("NOME_PACK_HOOK")
	if hook != "" && hook != "none" {
		p.OnPackNeeded(func(r nomeapi.PackRequest) nomeapi.PackDecision {
			packLines = append(packLines, fmt.Sprintf("hook %s %s %s %s %d %s %t %d", r.Pack, r.Kind, r.Tag, r.Want, r.Bytes, r.Licence, r.Redistributable, len(r.URLs)))
			switch {
			case hook == "fetch":
				return nomeapi.PackDecision{Action: nomeapi.PackFetch}
			case hook == "decline":
				return nomeapi.PackDecision{Action: nomeapi.PackDecline}
			case strings.HasPrefix(hook, "provide:"):
				b, _ := os.ReadFile(strings.TrimPrefix(hook, "provide:") + "/" + r.SHA256)
				return nomeapi.PackDecision{Action: nomeapi.PackProvide, Data: b}
			case strings.HasPrefix(hook, "source:"):
				// D1488: the same file as a PackSource -- a size and reads by
				// offset -- which nome reads within its cap (an .icc or a .zip).
				f, err := os.Open(strings.TrimPrefix(hook, "source:") + "/" + r.SHA256)
				if err != nil {
					return nomeapi.PackDecision{Action: nomeapi.PackProvide, Source: bytes.NewReader(nil)}
				}
				fi, _ := f.Stat()
				return nomeapi.PackDecision{Action: nomeapi.PackProvide, Source: io.NewSectionReader(f, 0, fi.Size())}
			}
			return nomeapi.PackDecision{Action: nomeapi.PackDefer}
		})
	}
	p.OnPackStatus(func(s nomeapi.PackStatus) {
		packLines = append(packLines, fmt.Sprintf("status %s %s %s", s.Pack, s.State, s.Source))
	})
	p.OnPackEvent(func(e nomeapi.PackEvent) bool {
		if e.Kind != nomeapi.PackProgress {
			packLines = append(packLines, fmt.Sprintf("event %d %s %s", e.Kind, e.Pack, e.Mirror))
		}
		return false
	})
	return p
}

// packLog writes the render's pack lines and notes to NOME_PACK_LOG.
func packLog(p *nomeapi.Packs) {
	for _, n := range p.TakeNotes() {
		packLines = append(packLines, "note "+n)
	}
	// D1483: what the render's requests came to (`bb packs` reads these two).
	packLines = append(packLines, "summary "+p.Summary(), "json "+p.StatusJSON())
	if path := os.Getenv("NOME_PACK_LOG"); path != "" {
		if err := os.WriteFile(path, []byte(strings.Join(packLines, "\n")+"\n"), 0o644); err != nil {
			die(err.Error())
		}
	}
}

// replayTree is a THIRD-PARTY FRONT END (D1467): the document parsed into
// arenas of its own and then built again, node by node, through nothing but
// the public TreeBuilder -- element and attribute names with their namespace
// URIs, text, comments, processing instructions and the doctype -- the way
// a parser an embedder brings would build it. A template's contents are
// replayed as its children (the builder's finish moves them back). With
// NOME_DRIVER_TREE=1 every document stage renders this tree, and the four
// hosts must agree on it as they agree on the parsed one.
func replayTree(src []byte) *nomeapi.TreeBuilder {
	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	doc := tree.Build(src, nodes, attrs, text, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells())
	str := func(at, n int32) string {
		var sb strings.Builder
		for i := int32(0); i < n; i++ {
			sb.WriteRune(rune(port.CellsAt(text, at+i)))
		}
		return sb.String()
	}
	elNS := []string{nomeapi.NamespaceHTML, nomeapi.NamespaceMathML, nomeapi.NamespaceSVG, ""}
	attrNS := []string{"", nomeapi.NamespaceXLink, nomeapi.NamespaceXML, nomeapi.NamespaceXMLNS}
	t := nomeapi.NewTreeBuilder(false)
	must := func(err error) {
		if err != nil {
			die(err.Error())
		}
	}
	var walk func(from, to int32)
	walk = func(from, to int32) {
		for c := dom.FirstChild(nodes, from); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
			at, n := dom.NodeAt(nodes, c, dom.NfStart()), dom.NodeAt(nodes, c, dom.NfSpan())
			made := int32(-1)
			switch dom.NodeAt(nodes, c, dom.NfKind()) {
			case dom.NkElement():
				el, err := t.Element(elNS[dom.NodeAt(nodes, c, dom.NfNs())], str(at, n))
				must(err)
				for a := dom.NodeAt(nodes, c, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
					must(t.Attr(el, attrNS[dom.AttrAt(attrs, a, dom.AfNs())],
						str(dom.AttrAt(attrs, a, dom.AfName()), dom.AttrAt(attrs, a, dom.AfNameSpan())),
						str(dom.AttrAt(attrs, a, dom.AfValue()), dom.AttrAt(attrs, a, dom.AfValueSpan()))))
				}
				made = el
			case dom.NkText():
				made = t.Text(str(at, n))
			case dom.NkComment():
				made = t.Comment(str(at, n))
			case dom.NkPi():
				pi, err := t.ProcessingInstruction(str(at, n), str(dom.NodeAt(nodes, c, dom.NfData()), dom.NodeAt(nodes, c, dom.NfDataSpan())))
				must(err)
				made = pi
			case dom.NkDoctype():
				pub, sys := "", ""
				if dom.NodeAt(nodes, c, dom.NfPublicSpan()) > 0 {
					pub = str(dom.NodeAt(nodes, c, dom.NfPublic()), dom.NodeAt(nodes, c, dom.NfPublicSpan()))
				}
				if dom.NodeAt(nodes, c, dom.NfSystemSpan()) > 0 {
					sys = str(dom.NodeAt(nodes, c, dom.NfSystem()), dom.NodeAt(nodes, c, dom.NfSystemSpan()))
				}
				made = t.Doctype(str(at, n), pub, sys)
			}
			if made < 0 {
				continue
			}
			must(t.Append(to, made))
			if dom.NodeAt(nodes, c, dom.NfKind()) == dom.NkElement() {
				if frag := dom.NodeAt(nodes, c, dom.NfShadow()); frag >= 0 && dom.NodeAt(nodes, frag, dom.NfKind()) == dom.NkFragment() {
					walk(frag, made)
				}
				walk(c, made)
			}
		}
	}
	walk(doc, t.Document())
	return t
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// writePDF prints a render's file as its length and then its bytes.
// STREAMED (D1230): a 44 MB PDF is a 153 MB decimal text, which built whole
// was the last peak of a long render's memory.
func writePDF(pdf []byte) {
	w := bufio.NewWriterSize(os.Stdout, 1<<16)
	num := make([]byte, 0, 12)
	w.Write(strconv.AppendInt(num, int64(len(pdf)), 10))
	for _, c := range pdf {
		w.WriteByte(' ')
		w.Write(strconv.AppendInt(num[:0], int64(c), 10))
	}
	if err := w.Flush(); err != nil {
		die(err.Error())
	}
}

// withExpanders registers NOME_EXPANDERS' lines (BG2b, D1660): per tag, in
// the order the file first names it, a shadow root, a children replacement,
// or an `ask` -- `ctx.expand` of the first element with a tag.
func withExpanders(cfg *nomeapi.Config, path string) *nomeapi.Config {
	b, err := os.ReadFile(path)
	if err != nil {
		die(err.Error())
	}
	var tags []string
	parts := map[string][][2]string{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.SplitN(strings.TrimSpace(line), " ", 3)
		if len(f) < 2 {
			continue
		}
		if _, ok := parts[f[0]]; !ok {
			tags = append(tags, f[0])
		}
		body := ""
		if len(f) > 2 {
			body = f[2]
		}
		parts[f[0]] = append(parts[f[0]], [2]string{f[1], body})
	}
	for _, tag := range tags {
		ps := parts[tag]
		cfg = cfg.Expander(tag, func(ctx *nomeapi.Context) nomeapi.Answer {
			var a nomeapi.Answer
			for _, p := range ps {
				switch p[0] {
				case "shadow":
					a.Shadow = p[1]
				case "children":
					a.Children = p[1]
				case "ask":
					d := ctx.Document()
					for _, el := range d.Elements() {
						if d.TagName(el) == p[1] {
							ctx.Expand(el)
							break
						}
					}
				}
			}
			return a
		})
	}
	return cfg
}

// fnv64 is FNV-1a over b: the frame fingerprint `bb vt` compares, the same
// four lines in every driver.
func fnv64(b []byte) string {
	h := uint64(14695981039346656037)
	for _, c := range b {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return fmt.Sprintf("%016x", h)
}

// sceneStage is VT1's `--stage=scene` (`bb vt`): the scene's diagnostics,
// its canonical timeline's fingerprint, and each `--at` time's frame as
// `frame <time> <length> <fnv64>` -- rendered as ONE batch and then one by
// one, and the driver dies if any frame differs between the two.
func sceneStage(eng *nomeapi.Engine, src string, o opts) {
	var tl *string
	if o.timeline != "" {
		b, err := os.ReadFile(o.timeline)
		if err != nil {
			die(err.Error())
		}
		s := string(b)
		tl = &s
	}
	sc := mustNome(eng.Scene(src, tl))
	said := 0
	diags := func() {
		ds := sc.Diagnostics()
		for _, d := range ds[said:] {
			fmt.Printf("diag %s %s %s %s %d %d %s\n", d.Severity, d.Name, d.Cue, d.Pointer, d.Line, d.Col, d.Message)
		}
		said = len(ds)
	}
	diags()
	// AND THE ONES A FRAME ADDS (`vt-frame-overflow`), after the frames.
	defer diags()
	if c, err := sc.Canonical(); err == nil {
		fmt.Printf("canonical %d %s\n", len(c), fnv64([]byte(c)))
	} else {
		fmt.Printf("refused %s\n", err.Error())
		return
	}
	set := map[string]string{}
	for _, kv := range o.frame {
		set[kv[0]] = kv[1]
	}
	var times []nomeapi.Time
	for _, a := range strings.Split(o.at, ",") {
		if a == "" {
			continue
		}
		times = append(times, mustNome(nomeapi.ParseTime(a)))
	}
	frames := make([][]byte, len(times))
	if err := sc.RenderFrames(times, set, func(i int, f []byte) bool {
		frames[i] = f
		return false
	}); err != nil {
		fmt.Printf("refused %s\n", err.Error())
		return
	}
	for i, t := range times {
		one := mustNome(sc.RenderFrame(t, set))
		if !bytes.Equal(one, frames[i]) {
			die("the batch's frame at " + t.String() + " is not render_frame's")
		}
		fmt.Printf("frame %s %d %s\n", t.String(), len(one), fnv64(one))
	}
	if o.audio != "" {
		audioStage(sc, o.audio)
	}
	if o.sequence != "" {
		sequenceStage(sc, set, o)
	}
}

// audioStage is VT7's part of `--stage=scene`: the audio plan of the
// sequence `<range>@<fps>`, its JSON a line at a time, then each source's
// bytes; and it dies when an encoder that takes audio is opened with
// another plan than Scene.Audio's.
func audioStage(sc *nomeapi.Scene, spec string) {
	rng, fps, _ := strings.Cut(spec, "@")
	seq := nomeapi.Sequence{Range: rng, Fps: fps}
	plan, err := sc.Audio(seq)
	if err != nil {
		fmt.Printf("refused %s\n", err.Error())
		return
	}
	for _, l := range strings.Split(strings.TrimSuffix(plan.JSON, "\n"), "\n") {
		fmt.Printf("audio %s\n", l)
	}
	for i, src := range plan.Sources {
		fmt.Printf("audio-source %d %d %s\n", i, len(src.Blob), fnv64(src.Blob))
	}
	rec := &audioRecorder{}
	if _, err := sc.Encode(seq, nil, rec, io.Discard); err != nil {
		die("the audio recorder's encode failed: " + err.Error())
	}
	if rec.json != plan.JSON || rec.sources != len(plan.Sources) {
		die("the encoder was opened with another audio plan than Scene.Audio's")
	}
}

// audioRecorder is an Encoder that takes audio and keeps the plan it is
// opened with.
type audioRecorder struct {
	json    string
	sources int
}

func (r *audioRecorder) Name() string { return "audio-recorder" }
func (r *audioRecorder) Capabilities() nomeapi.EncoderCapabilities {
	return nomeapi.EncoderCapabilities{Formats: []string{"rgba8"}, Alpha: true, Audio: true}
}
func (r *audioRecorder) Open(info nomeapi.StreamInfo, w io.Writer) (nomeapi.EncoderSession, error) {
	r.json, r.sources = info.Audio.JSON, 0
	for _, s := range info.Audio.Sources {
		if s.Blob != nil {
			r.sources++
		}
	}
	return r, nil
}
func (r *audioRecorder) Frame(nomeapi.Picture) error { return nil }
func (r *audioRecorder) Finish() (int64, error)      { return 0, nil }

// sequenceStage is VT5's part of `--stage=scene`: the sequence's pictures
// (`picture INDEX SPAN TIME FNV` of the premultiplied pixels) and each
// built-in encoder's file (`encode KIND LEN FNV`). And two checks that die:
// every picture of the PNG sequence -- drawn as the next frame of a chain,
// so only its changed regions redrawn -- is the PNG `render_frame` makes of
// its time, byte for byte; and an encoder that fails is `encoder-failed`.
func sequenceStage(sc *nomeapi.Scene, set map[string]string, o opts) {
	rng, fps, _ := strings.Cut(o.sequence, "@")
	seq := nomeapi.Sequence{Range: rng, Fps: fps}
	var pics []nomeapi.Picture
	if err := sc.Frames(seq, set, func(p nomeapi.Picture) error {
		p.Pixels = bytes.Clone(p.Pixels)
		pics = append(pics, p)
		return nil
	}); err != nil {
		fmt.Printf("refused %s\n", err.Error())
		return
	}
	for _, p := range pics {
		fmt.Printf("picture %d %d %s %s\n", p.Index, p.Span, p.Time.String(), fnv64(p.Pixels))
	}
	for _, kind := range []string{"gif", "apng", "png"} {
		enc := mustNome(nomeapi.BuiltinEncoder(kind))
		var buf bytes.Buffer
		n, err := sc.Encode(seq, set, enc, &buf)
		if err != nil {
			fmt.Printf("refused %s\n", err.Error())
			return
		}
		if n != int64(buf.Len()) {
			die(fmt.Sprintf("the %s encoder says it wrote %d bytes, the writer got %d", kind, n, buf.Len()))
		}
		fmt.Printf("encode %s %d %s\n", kind, buf.Len(), fnv64(buf.Bytes()))
		if o.encodeOut != "" {
			if err := os.WriteFile(o.encodeOut+"."+kind, buf.Bytes(), 0o644); err != nil {
				die(err.Error())
			}
		}
		if kind != "png" {
			continue
		}
		// THE CHANGED-REGION REDRAW IS EXACT: datastream k is frame k.
		rest := buf.Bytes()
		k := 0
		for _, p := range pics {
			one := mustNome(sc.RenderFrame(p.Time, set))
			for j := 0; j < p.Span; j++ {
				if !bytes.HasPrefix(rest, one) {
					die(fmt.Sprintf("sequence frame %d (%s) is not render_frame's PNG of its time", k, p.Time.String()))
				}
				rest = rest[len(one):]
				k++
			}
		}
		if len(rest) != 0 {
			die("the PNG sequence has bytes after its last frame")
		}
	}
}

// sceneProbe is `bb vt --probe`'s measurement (not a check): the `--at`
// times as one batch on one scene, against each time as its own scene's
// render_frame -- what an editor sending thumbnails one by one would pay.
func sceneProbe(eng *nomeapi.Engine, src string, o opts) {
	var tl *string
	if o.timeline != "" {
		b, err := os.ReadFile(o.timeline)
		if err != nil {
			die(err.Error())
		}
		s := string(b)
		tl = &s
	}
	set := map[string]string{}
	for _, kv := range o.frame {
		set[kv[0]] = kv[1]
	}
	var times []nomeapi.Time
	for _, a := range strings.Split(o.at, ",") {
		if a != "" {
			times = append(times, mustNome(nomeapi.ParseTime(a)))
		}
	}
	started := time.Now()
	sc := mustNome(eng.Scene(src, tl))
	n := 0
	mustNome(0, sc.RenderFrames(times, set, func(int, []byte) bool { n++; return false }))
	batch := time.Since(started)
	started = time.Now()
	for _, t := range times {
		one := mustNome(eng.Scene(src, tl))
		mustNome(one.RenderFrame(t, set))
	}
	separate := time.Since(started)
	started = time.Now()
	calls := mustNome(eng.Scene(src, tl))
	for _, t := range times {
		mustNome(calls.RenderFrame(t, set))
	}
	oneScene := time.Since(started)
	fmt.Printf("probe %d times: one batch %d ms; %d render_frame calls on one scene %d ms (%.1fx); %d fresh scenes %d ms (%.1fx)\n",
		n, batch.Milliseconds(), len(times), oneScene.Milliseconds(), float64(oneScene)/float64(batch),
		len(times), separate.Milliseconds(), float64(separate)/float64(batch))
}

// VT6: THE TEST-PATTERN DECODER, a MediaDecoder with no codec, so `bb vt`
// checks media pictures byte for byte on every host. Its "media" is a text
// file (test/vt/media-*/*.tpm):
//
//	nome-test-media 1
//	size 64x48
//	fps 10          (N or N/D)
//	frames 40
//	audio 1         (optional)
//	fail open       (optional: Open answers an error)
//	fail frame 12   (optional: Frame of frame 12 or later answers an error)
//
// Its duration is frames/fps exactly. Frame n = floor(t * fps), clamped to
// [0, frames-1], shown at its presentation time n/fps. The picture, at the
// asked size w x h (the natural size when 0), samples the natural one at
// X = x*W/w, Y = y*H/h: red (n*37) mod 256, green X*255/(W-1), blue
// Y*255/(H-1), opaque, and a white bar of W/16 columns from n*W/frames. Every
// number is an integer, so every host draws the same bytes.
type testDecoder struct{}

type testMedia struct {
	w, h, fpsN, fpsD, frames int64
	audio                    bool
	failFrame                int64
}

func (testDecoder) Name() string           { return "test" }
func (testDecoder) Capabilities() []string { return []string{"video"} }
func (testDecoder) Open(blob []byte, url string) (nomeapi.MediaSession, error) {
	lines := strings.Split(string(blob), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "nome-test-media 1" {
		return nil, fmt.Errorf("%s is not test media", url)
	}
	m := &testMedia{fpsN: 10, fpsD: 1, failFrame: -1}
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "size":
			w, h, _ := strings.Cut(f[1], "x")
			m.w, _ = strconv.ParseInt(w, 10, 64)
			m.h, _ = strconv.ParseInt(h, 10, 64)
		case "fps":
			n, d, ok := strings.Cut(f[1], "/")
			m.fpsN, _ = strconv.ParseInt(n, 10, 64)
			m.fpsD = 1
			if ok {
				m.fpsD, _ = strconv.ParseInt(d, 10, 64)
			}
		case "frames":
			m.frames, _ = strconv.ParseInt(f[1], 10, 64)
		case "audio":
			m.audio = f[1] == "1"
		case "fail":
			if f[1] == "open" {
				return nil, fmt.Errorf("the test media says it cannot be opened")
			}
			if f[1] == "frame" && len(f) > 2 {
				m.failFrame, _ = strconv.ParseInt(f[2], 10, 64)
			}
		}
	}
	if m.w <= 0 || m.h <= 0 || m.fpsN <= 0 || m.fpsD <= 0 || m.frames <= 0 {
		return nil, fmt.Errorf("%s lacks a size, fps or frames", url)
	}
	return m, nil
}

func (m *testMedia) Info() nomeapi.MediaInfo {
	d := mustNome(nomeapi.ParseTime(fmt.Sprintf("%d/%ds", m.frames*m.fpsD, m.fpsN)))
	return nomeapi.MediaInfo{Duration: d, Width: int(m.w), Height: int(m.h),
		Fps: fmt.Sprintf("%d/%d", m.fpsN, m.fpsD), HasAudio: m.audio}
}

// ratio reads an exact `N/Ds` or decimal `2.5s` time as num/den.
func ratio(t string) (int64, int64) {
	t = strings.TrimSuffix(t, "s")
	if n, d, ok := strings.Cut(t, "/"); ok {
		a, _ := strconv.ParseInt(n, 10, 64)
		b, _ := strconv.ParseInt(d, 10, 64)
		return a, b
	}
	whole, frac, _ := strings.Cut(t, ".")
	den := int64(1)
	for range frac {
		den *= 10
	}
	a, _ := strconv.ParseInt(whole+frac, 10, 64)
	return a, den
}

func (m *testMedia) Frame(req nomeapi.MediaRequest) (nomeapi.MediaFrame, error) {
	tn, td := ratio(req.Time.String())
	n := tn * m.fpsN / (td * m.fpsD)
	if n < 0 {
		n = 0
	}
	if n >= m.frames {
		n = m.frames - 1
	}
	if m.failFrame >= 0 && n >= m.failFrame {
		return nomeapi.MediaFrame{}, fmt.Errorf("the test media says frame %d cannot be decoded", n)
	}
	w, h := int64(req.Width), int64(req.Height)
	if w <= 0 || h <= 0 {
		w, h = m.w, m.h
	}
	px := make([]byte, w*h*4)
	bar := n * m.w / m.frames
	for y := int64(0); y < h; y++ {
		for x := int64(0); x < w; x++ {
			X, Y := x*m.w/w, y*m.h/h
			i := (y*w + x) * 4
			r, g, b := byte(n*37%256), byte(X*255/max(m.w-1, 1)), byte(Y*255/max(m.h-1, 1))
			if X >= bar && X < bar+max(m.w/16, 1) {
				r, g, b = 255, 255, 255
			}
			px[i], px[i+1], px[i+2], px[i+3] = r, g, b, 255
		}
	}
	pts := mustNome(nomeapi.ParseTime(fmt.Sprintf("%d/%ds", n*m.fpsD, m.fpsN)))
	return nomeapi.MediaFrame{Time: pts, Width: int(w), Height: int(h), Format: "rgba8", Pixels: px}, nil
}

func (m *testMedia) Close() error { return nil }
