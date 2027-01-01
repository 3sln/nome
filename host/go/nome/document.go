package nome

import (
	"bytes"
	"io"
	"nome/colorprofile"
	"nome/limits"
	"nome/pdfjob"
	"sort"
	"strconv"
	"strings"
	"time"

	"nome/annot"
	"nome/boxtree"
	"nome/bundle"
	"nome/bundledfonts"
	"nome/cascade"
	"nome/cascadeloop"
	"nome/computed"
	"nome/counters"
	"nome/cq"
	"nome/cqstyle"
	"nome/cssvalues"
	"nome/custom"
	"nome/docurl"
	"nome/dom"
	"nome/dombuild"
	"nome/emitfile"
	"nome/emitloop"
	"nome/expand"
	"nome/faceinstance"
	"nome/generated"
	"nome/htmlfilter"
	"nome/hyphenreg"
	"nome/layers"
	"nome/lazy"
	"nome/lazyorder"
	"nome/prince"
	"nome/resolveloop"
	"nome/resolveplan"
	"nome/resolvesheet"
	"nome/segreg"
	"nome/substitute"
	"nome/unitfaces"
	// UNDER A NAME `TextPass`'s `lines` parameter does not shadow.
	"nome/layoutfill"
	"nome/pagectx"
	"nome/paintfill"
	"nome/port"
	"nome/projloop"
	"nome/propname"
	"nome/registry"
	"nome/resources"
	"nome/selectors"
	"nome/slots"
	"nome/srcset"
	"nome/textfaces"
	"nome/textpass"
	"nome/url"
)

// A Document is stage 1's value: the DOM, the stylesheets, and the cascade's
// answers. SPEC §2.1 -- self-contained and offline, so that `project` opens
// nothing and reads nothing.
type Document struct {
	// THE QUERY CONTAINERS THE LAST LAYOUT MEASURED (D1323), `nome.cq`'s
	// table: what a rule under `@container` is asked against when the
	// cascade matches it. Empty until a projection measures one.
	cq *port.Cells

	// THE LINK RECTANGLES THE TEXT PASS FOUND (D956), `rd-link-stride`'s rows
	// in each paragraph's border box, for `Emit` to place and annotate.
	linkRows *port.Cells

	// WHICH PARAGRAPHS' BLOCK SIZE WAS `auto` before the text pass first
	// wrote one, so a later pass -- banded lines are more lines -- can write
	// it again rather than mistake its own answer for the author's. The
	// float bands a pass breaks against are `pj-project`'s own (HK.4).
	autoBlock *port.Cells

	// THE GRID LINE NAMES (D991), `tg-intern`'s two arenas: one pair for the
	// document, because a name's id only has to agree between a container's
	// own track lists and its own items' placements.
	gridNames, gridText *port.Cells

	Nodes, Attrs, Text *port.Cells
	SlotOf             *port.Cells
	Root               int32
	// xr is the expansion record (BG2a, D1642): each answer this engine
	// applied and each shadow tree another expansion reached into, which
	// `lazy/lz-report` reads. The one fact the tree cannot keep, so a
	// document read back from a bundle has none.
	xr *port.Cells
	// lazyMark and lazyMarks are the lazy render's node mark (BG2b, D1660):
	// set by Render and RenderTo, which ask for it, and nothing else --
	// Expand is the eager form (SPEC 2.0.4). `lazy/lz-mark` numbered every
	// candidate host's shadow tree after every other node; lazyMarks holds
	// three cells a host it moved (the host, its tree's first node, one
	// past its last) and lazyMark the first moved node.
	lazyMark  int32
	lazyMarks *port.Cells
	// boxMarks is the lazy render's box mark (BG2b-3, D1678): `lazy/lz-box-tree`
	// built every held host's boxes above it, `boxtree/bt-mark-stride` cells a
	// host (the host, its box, its insertion point, its first box, how many,
	// where its child runs start, how many cells).
	boxMarks *port.Cells
	// hostSums is the lazy render's host summaries (BG2c, D1683): what
	// `generated/gn-generate-at` recorded of each host block's counters and
	// quote depth -- entry and exit state -- headed by what the gate's check
	// (generatedCheck) compared and how much of it differed.
	hostSums *port.Cells
	// blockMarks is the lazy render's block marks (BG2b-4a, D1694):
	// `lazyorder/lz-block-order` put each host unit's nodes and style rows in
	// one block after every outer one, five cells a unit (the host, its first
	// node, one past its last, its first style row, one past its last).
	blockMarks *port.Cells
	// memo is the lazy render's memo (BG2b-4a, D1694): every candidate host's
	// shadow tree as `lz-mark` left it, `lazyorder/lz-memo-put`'s store, from
	// which `lz-memo-get` materialises it again.
	memo *port.Cells
	// blockOrdered: the block order was taken for this generation's records
	// (`Generated` clears it when it makes them again).
	blockOrdered bool
	// gens is the render's generator answers (BG3a, generator.go): shared
	// by every pass of one render, so a memoised generator is read once.
	// genSt is this document's generator account (`gr-init`).
	gens  *genMemo
	genSt *port.Cells
	// renderOwned: the document is `Render`'s own (D1702): nothing reads it
	// after the file, so the cascade's working arenas go once the box tree
	// is built (`releaseCascade`). Never a `Project` caller's document,
	// which may still ask a pseudo-element's winner.
	renderOwned bool

	sheets []*Sheet
	// inline: one per element carrying a `style` attribute, indexed PAST
	// the end of `sheets`. Rebuilt every cascade, because the cascade runs
	// twice and an attribute that stopped applying must stop existing.
	inline []*Sheet
	// anim: the render time's animations (VT3), nil for a print render.
	anim *animRun
	// style is the cascade's answer per (element, property, origin). One
	// arena for the whole document, because `computed/cv-specified` reads
	// across elements.
	style *port.Cells
	// styleIndex is a chain per (element, property) over `style`, built
	// once the arena is finished. An empty one means "scan", which is what
	// `computed/sv-agree` compares the indexed answers against.
	styleIndex *port.Cells
	cnames     *port.Cells
	ctext      *port.Cells
	// pcseen is the Prince names the bridge reported (B26, `prince-compat`):
	// `nome.prince`'s record numbers, once each, in the order first met.
	pcseen *port.Cells
	lys    map[int32]*port.Cells
	// pstyle is the cascade's answer for a PSEUDO-ELEMENT, by its code --
	// one arena each, filled on demand by `cw-pseudo`. A pseudo-element's
	// cascade is its own (css-cascade runs one per element and per
	// pseudo-element), and a style arena holding both would have no way to
	// say which row was which. D773.
	pstyle map[int32]*port.Cells
	// disp is the display arena the box tree takes, built on demand -- see
	// `Display`.
	disp *port.Cells
	// Whether the resolve phase has RUN on this document, which is a different
	// fact from whether it found anything.
	//
	// HTML 15.4.2's SECOND AND THIRD BRANCHES ARE TOLD APART BY EXACTLY THIS.
	// `an img element that is a key part of the content but ... the image is not
	// available` and `an img element that represents some text` are different
	// answers about the same markup, and what separates them is whether the fetch
	// was ATTEMPTED and failed or has not happened yet.
	resolved bool
	// The `<object>` elements whose `data` the resolve phase FETCHED.
	//
	// HTML 15.4: `An object element that represents an image, plugin, or its
	// content navigable` is replaced, and `Other object elements are expected to
	// be treated as ordinary elements` -- they show their fallback. So the
	// question is whether the resource ARRIVED, not what it turned out to be.
	//
	// AND IT IS NOT THE IMAGE TABLE: an object that resolved may be no kind of
	// image, so interning it beside the `<img>`s would make ImageOf answer for
	// something with no intrinsic size to give.
	//
	// THREE STATES AND NOT TWO, which a gate row caught: true is arrived, false
	// is SETTLED as nothing, and ABSENT is "no answer yet". A deferred fetch has
	// to be the third -- SPEC 5.3 rule 8 says NOT YET is the one outcome that
	// may be asked again, so concluding the object represents nothing would make
	// its fallback permanent on a fetch still in flight.
	objects map[int32]bool
	// gn-generate gives Display its image nodes (pimg), and the projection
	// its resolved counters (gcx).
	pimg, gcx *port.Cells
	// pgen is the generated content the box tree takes, resolved on demand --
	// see `Generated`. Nil until something asks, which is what keeps a
	// document nobody asked for a box tree from growing text nodes.
	pgen *port.Cells
	// THE BOX TREE, made on demand and kept, like `disp` and `pgen` above it.
	//
	// IT IS A `Document`'s AND NOT A `Projection`'s, which SPEC 2.2.1 decides
	// rather than convenience: `the box tree does not change: it is built from
	// the Document and the computed display values, neither of which a page
	// number can move`. SPEC 8 says a `Document` answers about the document and
	// its cascade and NOTHING THAT NEEDS A MEDIUM, and a box tree needs none --
	// so this is where it belongs, beside the two arenas it is built from.
	boxes    *port.Cells
	boxKids  *port.Cells
	boxRoot  int32
	boxBuilt bool
	// vp is kin's viewport arena (`nome.cssvalues`' `vp-set`, D1226).
	vp *port.Cells
	// cw is `nome.cascadeloop`'s arenas (HK.6): the elements, the matches,
	// the declaration rows and facts, the property order, each node's writing
	// mode and direction, the matches by element. Kin's, kept between the
	// element cascade and the pseudo-elements' passes that read its matches.
	cw [11]*port.Cells
	// cwb is the batched cascade's (EW10, D1912; kin's `cw-batch`): the
	// `style` attributes' matches in position order, one batch's matches
	// and their order, the packing's three tables -- given back when the
	// cascade ends -- the batch state, and the registry the batches matched
	// with (D1913's `pseudoRematch` matches with it again).
	cwb [8]*port.Cells
	// cdt is every declaration's text, kept as each sheet is handed in
	// (`cw-sheet-texts`, D1106): what `nome.substitute` reads instead of a
	// sheet.
	cdt *port.Bytes
	// lyText is where a layer's NAME is copied, per origin -- and it has to
	// be per origin rather than per sheet, because `@layer a` in two sheets
	// of one origin is ONE layer (D199). A fresh arena per sheet made them
	// two, and made a row point past the end of the arena the next scan was
	// given; nothing noticed until an `@import … layer(a)` declared a name
	// in one arena and `ly-scan` looked for it in another.
	lyText map[int32]*port.Cells
	ords   map[int32]*port.Cells
	// images is every `<img>` the resolve phase reached, by element, and
	// `byURL` is the same answers by RESOLVED URL -- SPEC §5.3 rule 7 for
	// a decoded image, which here is its intrinsic size. A document with
	// four hundred copies of one icon reads its header once.
	images   map[int32]*Image
	imgByURL map[string]*Image
	// imgDensity is how dense the picture each `<img>` ended up with is, at
	// `srcset.SsOne()`. It belongs to the ELEMENT and not to the Image,
	// because the Image is keyed by URL and shared -- one file offered as
	// `2x` to one element and `1x` to another is one fetch and two
	// intrinsic sizes.
	imgDensity map[int32]int32
	// cssImages is the same answers for an image a VALUE names rather than
	// an element -- `background-image: url(…)` and the rest -- keyed by the
	// element, the property and WHICH image, because `background-image`
	// takes a list and each layer is its own.
	cssImages map[imgKey]*Image
	// cssDensity is how dense each of those is, at `srcset.SsOne()`. Only
	// an `image-set()` ever makes it anything but one times, and it is the
	// same argument `imgDensity` makes: the Image is keyed by URL and
	// shared, and the density belongs to the place that chose it.
	cssDensity map[imgKey]int32
	// faces is every `@font-face` the resolve phase reached, in the order
	// the document declared them, and `faceByURL` is the same answers by
	// RESOLVED URL -- SPEC §5.3 rule 7 for a parsed font. Two faces at one
	// URL unwrap it once.
	faces     []*Face
	faceByURL map[string]*Face
	// derived is every DERIVED face (D1299) -- a variable face's instance, or
	// a synthetic bold or oblique -- that kin's `tf-derive-plan` asked for
	// and `vi-derive` made. They follow `faces` in the face table, are not
	// `@font-face` rules (FaceCount does not count them) and are not
	// bundled: a bundle's reader derives them again.
	derived []*Face
	// acquired is everything an expander took from the provider during
	// this run, in the order it was taken -- SPEC §2.0.2's lifecycle. It
	// is swept in reverse when the run ends.
	acquired []*acquisition
	// quirks is whether `nome.tree` put the document in quirks mode --
	// HTML's rendering section has five blocks conditional on it.
	quirks bool
	// deferred is how many positions the LAST Resolve left unfilled because a
	// resolver answered "not yet" (SPEC 5.3 rule 8).
	deferred int
	// resBytes is THE DOCUMENT'S running total of resource bytes (SPEC 5.5).
	//
	// ON THE DOCUMENT AND NOT ON THE REGISTRY, which is the point: a registry
	// is built per Resolve call and `ctx.resource` has another, and the resolve
	// phase may run in ROUNDS -- so a total living on the registry would hand
	// the document a fresh budget every round. A bound that resets is not one.
	resBytes      int64
	limitCounters *port.Cells
	// was is what the document RECORDED it was expanded under, read
	// before this engine's own registry comment replaced it.
	was *port.Cells
	// run is the driver's state while an expansion is in progress, and nil
	// outside one -- `ctx.expand` needs it and nothing else does.
	run *run
	// expandRes is where `ctx.resource` fetches, made on first use.
	//
	// SEPARATE FROM THE RESOLVE PHASE'S, which is a limitation rather than
	// a design: the resolve phase builds the DOCUMENT'S resource table and
	// an expander's fetch is a private question, so a URL both reach is
	// fetched twice. SPEC §5.3 rule 7 is about the table, so this is not
	// wrong -- but it is not free either, and it is on the parking lot.
	expandRes *resources.Resources
	cfg       *Config
	// utText and utRows are the computed-text table (D1034), filled from
	// `Value` once per cascade and read by `nome.usedtext`; utSeen interns
	// identical answers. utSizes and utLens are `nome.usedlen`'s font sizes
	// and evaluated lengths over it (D1038), extended with it.
	utb    *port.Bytes // the table's interned texts (`su-fill`)
	utRows *port.Cells
	// D1405: the `@color-profile` table (`nome.colorprofile`), filled by
	// Resolve and read by the computed-text table and the PDF writer.
	profiles        *port.Cells
	utSeen          *port.Cells    // `su-intern`'s chains
	utShare         [5]*port.Cells // `nome.styleshare`'s arenas over it (D1091), then `su-fill`'s footer key (D1500)
	utSizes, utLens *port.Cells
}

// expandResources is the registry `ctx.resource` fetches through, built from
// the same config the resolve phase uses so that a scheme registered once is
// registered for both.
func (d *Document) expandResources() *resources.Resources {
	if d.expandRes != nil {
		return d.expandRes
	}
	if d.cfg == nil {
		return nil
	}
	res := resources.New(d.baseURL())
	res.BudgetFrom(d.limitBudget())
	for _, r := range d.cfg.resolvers {
		res.Resolver(r.scheme, r.fn)
	}
	d.expandRes = res
	return res
}

// A Sheet is one stylesheet, with the arenas that hold it. They travel
// together because a declaration is a token RANGE into the source -- without
// the bytes every one of them is an offset into nothing.
type Sheet struct {
	Src                      []byte
	Rules, Decls, Sels, Toks *port.Cells
	Owner, Applies           *port.Cells
	Origin                   int32
	// TREE IS THE SHADOW ROOT THE SHEET WAS WRITTEN IN, PLUS ONE, so the zero
	// value every other literal gets is the document (D859). `sel-reach` asks
	// it: a rule reaches only its own tree, and `:host` needs it at all.
	Tree int32
	Ctx  int32
	// Inline: this Sheet is a `style` ATTRIBUTE and not a stylesheet. It
	// never appears in `d.sheets` and is never answered by `StyleSheets`
	// -- see `d.inline`. It IS serialized as a sheet section, because the
	// bundle is not the API and a candidate's `which` has to index it (D576).
	Inline bool
	// at: the rule `build-style` synthesized for an attribute's declaration
	// list, which is what `cc-inline` is given. Kept because the sheet is
	// built in one pass and collected in another, and a rule index is not
	// recoverable from the arenas without knowing it was one rule.
	at int32
	// Href: the reference a `<link rel=stylesheet>` named, and "" for a
	// sheet whose bytes the document already had.
	//
	// A PLACEHOLDER IS STILL A SHEET, and that is what keeps the cascade's
	// order right: a `<link>` before a `<style>` has to come first, and the
	// only way to know where it goes is to put it there while walking the
	// document. An unfetched one contributes nothing -- its arenas are
	// empty -- which is also the right answer when the fetch fails.
	Href string
	// Loaded: whether the resolve phase has filled it.
	Loaded bool
	// Layer: the layer row every top-level rule of this sheet belongs to,
	// and -1 for a sheet that is nobody's import. `@import … layer(a)`
	// brings a whole stylesheet into a layer the IMPORTING sheet declared.
	Layer int32
	// Media: the media query list an `@import` carried, and "" for none.
	// A sheet whose list does not match contributes nothing -- but it is
	// still parsed and still in the list, because the medium is not a
	// property of a sheet (D216).
	Media string
	// Scanned: whether this sheet's own `@import`s have been spliced in.
	Scanned bool
	// Chain: the resolved URLs of the sheets this one was imported
	// THROUGH, itself last. CSS ignores an `@import` that names a sheet
	// already in that chain, which is what stops `a.css` importing itself.
	Chain []string
	// Base: what `Href` resolves against -- the importing sheet's own URL
	// for an `@import`, and "" (the document's base) for a `<link>` or an
	// inline `<style>`. An `@import` is written in a STYLESHEET, so the
	// reference in it is relative to that stylesheet (css-values §4.2) and
	// not to the document: `css/a.css` importing `b.css` means `css/b.css`.
	Base string
	// URL: this sheet's own resolved URL, and "" for one that was never
	// fetched. It is what every reference written INSIDE the sheet
	// resolves against -- the `@import`s and every `url()` in a value.
	URL string
}

// imgKey names one image a computed value mentions: the element, the
// property row, and its position in the value's list.
// imgKey names one image a computed value mentions: the element, the property
// row, its position in the value's list -- and WHICH PSEUDO-ELEMENT's value it
// was, which is 0 for the element's own.
//
// A FOURTH DIMENSION AND NOT A SECOND MAP (D778), because every reader of this
// store asks the same question and a second map would be a second place to
// forget. `pseudo` is `nome.selectors`' code, so the element's own values take
// 0 -- a code no pseudo-element has.
type imgKey struct{ el, prop, n, pseudo int32 }

func (d *Document) text(at, span int32) string {
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(d.Text, i)))
	}
	return sb.String()
}

// DocumentElement is the root ELEMENT — `<html>` — as distinct from the
// document node, which is what `Root` is. A box tree starts here, because a
// document node is not an element and has no `display`.
func (d *Document) DocumentElement() int32 {
	for c := dom.FirstChild(d.Nodes, d.Root); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
		if dom.NodeAt(d.Nodes, c, dom.NfKind()) == dom.NkElement() {
			return c
		}
	}
	return d.Root
}

// Elements is every element in the document, shadow trees included, in
// document order -- which is the order a cascade walks them in.
func (d *Document) Elements() []int32 {
	var out []int32
	var walk func(int32)
	walk = func(n int32) {
		if dom.NodeAt(d.Nodes, n, dom.NfKind()) == dom.NkElement() {
			out = append(out, n)
		}
		if sh := dom.NodeAt(d.Nodes, n, dom.NfShadow()); sh >= 0 {
			for c := dom.FirstChild(d.Nodes, sh); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
				walk(c)
			}
		}
		for c := dom.FirstChild(d.Nodes, n); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
			walk(c)
		}
	}
	walk(d.Root)
	return out
}

// Expand is SPEC §8's stage 0 plus stage 1: the source parsed, every
// registered custom element expanded to a fixpoint, the stylesheets found and
// cascaded.
//
// THE LOOP IS HERE AND THE ORDER IS KIN'S. `xd-next` names the element,
// `xd-apply` applies the answer and counts it; this file never decides which
// element is next, because SPEC §7 depends on that order and four hosts
// deciding it would be four chances to differ (D190).
//
// A refusal, a breach or a bug is the error, never a panic (D1484).
func (e *Engine) Expand(source string) (d *Document, err error) {
	defer recovered(&err)
	return e.expand(source), nil
}

func (e *Engine) expand(source string) *Document {
	return e.expandAs(source, false, newGenMemo())
}

// expandAs is expand, and with lazily the lazy render's: the node mark taken
// after the fixpoint (BG2b, D1660). Render and RenderTo ask for it.
func (e *Engine) expandAs(source string, lazily bool, memo *genMemo) *Document {
	leave := e.cfg.execution.Enter()
	defer leave()
	started := time.Now()
	result := e.expandStage(source, lazily, memo)
	limits.LkStage(time.Since(started).Nanoseconds())
	return result
}

// Compile reads source with c under THIS engine's limits and settings (D1499):
// a compiler runs before any engine call, and nothing is installed on the
// thread between calls, so `entities` and the other limits a compile reaches
// are the config's only through here.
func (e *Engine) Compile(c Compiler, source []byte) (*TreeBuilder, error) {
	leave := e.cfg.execution.Enter()
	defer leave()
	return c.Compile(source)
}

// ExpandTree is stage 0 and stage 1 (SPEC §8) on a built tree: what Expand
// does once its HTML is parsed.
func (e *Engine) ExpandTree(t *TreeBuilder) (d *Document, err error) {
	defer recovered(&err)
	return e.expandTree(t), nil
}

func (e *Engine) expandTree(t *TreeBuilder) *Document {
	leave := e.cfg.execution.Enter()
	defer leave()
	started := time.Now()
	t.finish()
	d := e.expandBuilt(t, false, true, false, newGenMemo())
	limits.LkStage(time.Since(started).Nanoseconds())
	return d
}

// xhtmlCompiler is nome's XHTML compiler when it is built in (D1468), nil
// when the build leaves it out (`-tags nome_noxhtml`).
var xhtmlCompiler Compiler

// CompilerFor answers nome's own Compiler for a content type (parameters
// ignored, so "text/html; charset=utf-8" is HTML), or nil: "text/html", and
// "application/xhtml+xml" when the XHTML compiler is built in. A third-party
// Compiler needs no registering -- its tree goes to ExpandTree like these.
func CompilerFor(contentType string) Compiler {
	switch strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0])) {
	case "text/html":
		return HTMLCompiler{}
	case "application/xhtml+xml":
		return xhtmlCompiler
	}
	return nil
}

func (e *Engine) expandStage(source string, lazily bool, memo *genMemo) *Document {
	// THE REGISTRY COMMENT GOES INTO THE DOCUMENT, and it has to: SPEC
	// §2.0.1 makes staleness a comparison between the registry a document
	// WAS expanded under and the one in force now, and a document carrying
	// `nome:expanded` annotations with no registry comment reads as STALE --
	// correctly, because nothing says what it was expanded under.
	//
	// Which means an engine that annotated without recording would re-offer
	// every element it had just expanded, for ever. That is what the first
	// version did, and the expansion budget is what caught it: 100000
	// expansions of one `<x-card>`.
	//
	// PREPENDED TO THE SOURCE rather than spliced into the tree, because a
	// comment is a node and building one by hand is DOM surgery the parser
	// already does correctly -- and because the comment then travels with
	// the document, which is the whole reason it is a comment and not a
	// field.
	source = e.registryComment() + source
	// AN HTML DOCUMENT IS THE HTML COMPILER'S DOM, EXPANDED (D1467): the
	// same path `ExpandTree` takes, with the registry comment parsed in
	// rather than inserted, which is what it has always been.
	t := compileHTML([]byte(source))
	return e.expandBuilt(t, e.registryComment() != "", false, lazily, memo)
}

// newDocument is a Document around a built tree's arenas.
func (e *Engine) newDocument(t *TreeBuilder) *Document {
	d := &Document{
		Nodes: t.nodes, Attrs: t.attrs,
		Text: t.text, SlotOf: port.NewCells(), xr: port.NewCells(),
		style: port.NewCells(), styleIndex: port.NewCells(),
		cnames: port.NewCells(),
		ctext:  port.NewCells(), cfg: e.cfg, vp: port.NewCells(),
		lys: map[int32]*port.Cells{}, lyText: map[int32]*port.Cells{},
		pstyle: map[int32]*port.Cells{},
		ords:   map[int32]*port.Cells{},
		images: map[int32]*Image{}, imgByURL: map[string]*Image{},
		imgDensity: map[int32]int32{},
		cssImages:  map[imgKey]*Image{},
		cssDensity: map[imgKey]int32{},
		faceByURL:  map[string]*Face{},
	}
	d.Root = t.doc
	d.quirks = t.quirks
	return d
}

// expandBuilt is stage 0 and stage 1 on a built tree: the registry record
// taken, the fixpoint run, the slots assigned and the sheets cascaded --
// everything `Expand` did after its parse, unchanged. `insert` puts the
// engine's registry comment in as the document's first child, which a
// parsed document has instead had prepended to its source.
func (e *Engine) expandBuilt(t *TreeBuilder, prepended, insert, lazily bool, memo *genMemo) *Document {
	if t.used {
		panic(treeErr(usedTree))
	}
	t.used = true
	// THE `time` SETTING'S ANIMATIONS (VT3): their start times are read off
	// the unmorphed tree's scene, so it is taken before the morph.
	run := t.anim
	if e.cfg.vtTime != "" {
		run = e.timeRun(t, prepended)
	}
	// THE `time` SETTING (VT1): the document's timeline applied to the
	// parsed tree before stage 0, so the morphed tree is what expands.
	e.cfg.morphFor(t)
	if run != nil && t.anim == nil {
		run.fixed = treeNodes(t)
	}
	d := e.newDocument(t)
	d.anim = run
	// A NEW PASS OVER THE RENDER'S GENERATORS (BG3a): this document meets
	// them from the first, in kin's order.
	memo.at = 0
	d.gens = memo
	if rc := e.registryComment(); insert && rc != "" {
		payload := rc[len("<!--") : len(rc)-len("-->")]
		c := dombuild.DbComment(d.Nodes, d.Text, []byte(payload))
		dom.InsertBefore(d.Nodes, d.Root, c, dom.FirstChild(d.Nodes, d.Root))
		prepended = true
	}
	// THE DOCUMENT'S OWN RECORD, READ AND THEN REPLACED. Everything the
	// staleness rule does depends on this being the comment the DOCUMENT
	// arrived with and not the one this engine just prepended.
	d.takeRecord(prepended)

	// EVERY ACQUISITION IS RELEASED WHEN THE RUN ENDS, INCLUDING WHEN IT
	// ENDS IN AN ERROR -- SPEC §2.0.2. Deferred rather than called after
	// the loop, because "including in an error" is the half that makes it
	// a lifecycle rather than a convention.
	func() {
		defer d.releaseAll()
		e.runFixpoint(d)
	}()
	// THE USER-AGENT SHADOW TREES FIRST (D859): `<details>`' §15.5.5 tree,
	// which no markup can attach, so that assignment sees its slots.
	slots.UaShadows(d.Nodes, d.Attrs, d.Text)
	// THE LAZY RENDER'S NODE MARK (BG2b, D1660): every candidate host's
	// shadow tree numbered after every other node, before anything but the
	// expansion record has read a node number.
	if lazily {
		d.markLazy()
	}
	slots.Assign(d.SlotOf, d.Nodes, d.Attrs, d.Text)
	// THE CONFIG'S SHEETS FIRST, so that a user-agent sheet is in the
	// cascade before the document's own and loses to it on origin.
	for _, cs := range e.cfg.sheets {
		d.addSheet(e, []byte(cs.css), cs.origin, 0)
	}
	// AND THE QUIRKS BLOCKS AFTER THEM, at the same origin. A
	// standards-mode document never sees them at all, which is what makes
	// this a second sheet rather than a flag on the first.
	//
	// AFTER RATHER THAN BEFORE IS UNOBSERVABLE TODAY, and that was
	// measured rather than assumed: moving this above the loop changes no
	// row, because the five quirks blocks and the sheet they qualify never
	// declare one property on one element at one specificity. It is
	// written this way because the quirks blocks are the qualification --
	// order of appearance is what would decide if they ever did collide --
	// and the day one does, a row will have to say which wins.
	// AFTER THE SHEET THE SPEC SAYS IT FOLLOWS -- "following those above"
	// -- and at the same origin, so it wins the ties it exists to win.
	if isVisualHebrew(e.cfg.Encoding) {
		d.addSheet(e, []byte(EncodingSheet()), 0, 0)
	}
	if d.quirks {
		d.addSheet(e, []byte(QuirksSheet()), 0, 0)
	}
	// AND THE PRESENTATIONAL HINTS, at the AUTHOR origin and before any
	// author sheet -- `collectSheets` below is what adds those. Every
	// selector in it is wrapped in `:where()`, so every author rule beats
	// it on specificity and a tie with another zero goes to whichever
	// came later, which is always the author's.
	// THE HINTS REACH EVERY TREE (D859): they are about each element's own
	// attributes, wherever the element stands. `Tree` is the root plus one.
	d.addSheet(e, []byte(HintsSheet()), cascade.OrAuthor(), 0).Tree =
		selectors.SelEveryTree() + 1
	// AND THE LIST ATTRIBUTES' HINTS (D870), whose values are the attributes'
	// own -- `<ol start>` and `<li value>` -- so `lh-sheet` writes them per
	// document, one zero-specificity rule per element, beside the rest.
	if lh := port.NewCells(); counters.LhSheet(d.Nodes, d.Attrs, d.Text, lh) > 0 {
		b := make([]byte, port.CellsLen(lh))
		for i := range b {
			b[i] = byte(port.CellsAt(lh, int32(i)))
		}
		d.addSheet(e, b, cascade.OrAuthor(), 0).Tree = selectors.SelEveryTree() + 1
	}
	e.collectSheets(d)
	e.cascade(d)
	return d
}

// a run is the driver's state for one expansion, which `ctx.expand` needs to
// reach: forcing an element means pushing it onto the SAME path the fixpoint
// is walking, or the cycle check would have nothing to check against.
type run struct {
	e        *Engine
	reg, was *port.Cells
	state    *port.Cells
	// recorded is the tags this run has already written into `was`.
	recorded map[string]bool
}

// record says that this run has expanded a tag, so the document's record of
// what it was expanded under now names that tag with THIS engine's token.
//
// WITHOUT THIS THE FIXPOINT NEVER ENDS, and the expansion budget is what
// says so -- 100001 expansions of one element. `decide` compares the
// document's recorded token against the registered one, the token is
// document-global rather than per element (SPEC §2.0.1 says why), and an
// element this run has just expanded is indistinguishable from one an older
// run left. So the run REWRITES the record as it goes, which is what it
// means for this engine to be the one that expanded the document.
func (r *run) record(d *Document, el int32) {
	tag := d.TagName(el)
	if r.recorded[tag] {
		return
	}
	r.recorded[tag] = true
	at := dom.NodeAt(d.Nodes, el, dom.NfStart())
	span := dom.NodeAt(d.Nodes, el, dom.NfSpan())
	row := registry.RegFind(r.reg, d.Text, at, span)
	if row < 0 {
		return
	}
	registry.RegisterAt(r.was, d.Text,
		registry.RegAt(r.reg, row, registry.GfName()),
		registry.RegAt(r.reg, row, registry.GfNameLen()),
		registry.RegAt(r.reg, row, registry.GfToken()),
		registry.RegAt(r.reg, row, registry.GfTokenLen()))
}

// step runs one element's expander and applies its answer -- the body the
// fixpoint loop and `ctx.expand` share, so that neither can expand out of
// turn, skip the cycle check or forget to count (D190).
//
// AN ANSWER FROM A DISCONNECTED EXPANDER IS DISCARDED, IN FULL (SPEC §2.0.2).
// The element it describes is no longer in the document, so applying it would
// write into a tree nothing can reach -- and silently keeping it would make
// the output depend on the traversal order that orphaned it. The element is
// still applied with NO parts, because that is what pops it off the path and
// counts it: discarding the answer is not the same as pretending the step
// never happened.
func (r *run) step(d *Document, el int32) {
	ctx := &Context{doc: d, el: el, run: r}
	fn := r.e.byName[ctx.TagName()]
	a := Answer{Declined: true}
	if g := r.e.gens[ctx.TagName()]; g != nil {
		a = d.generated(ctx, g)
	} else if fn != nil {
		a = fn(ctx)
	}
	if !ctx.Live() {
		a = Answer{Declined: true}
	}
	flags := int32(0)
	if a.Shadow != "" {
		flags |= expand.XaShadow()
	}
	if a.Children != "" {
		flags |= expand.XaChildren()
	}
	if a.State != "" {
		flags |= expand.XaState()
	}
	expand.XdApply(r.state, d.Nodes, d.Attrs, d.Text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), el, flags, []byte(a.Shadow),
		[]byte(a.Children), []byte(a.State))
	d.noteExpansion(el, flags)
	r.record(d, el)
}

// noteExpansion and noteReach write the expansion record (BG2a, D1642):
// an applied answer's parts, and a `ctx.expand`/`ctx.state` that reached
// into a shadow tree from outside it.
// markLazy takes the node mark (`lazy/lz-mark`, BG2b, D1660).
func (d *Document) markLazy() {
	d.lazyMarks = port.NewCells()
	if d.xr == nil {
		d.lazyMark = dom.NodeCount(d.Nodes)
		return
	}
	d.lazyMark = lazy.LzMark(d.Nodes, d.xr, d.Attrs, d.Text, d.lazyMarks)
	// THE MEMO (BG2b-4a, D1694): each candidate host's tree as the mark left
	// it, in a store of its own, which a cut does not touch.
	d.memo = port.NewCells()
	lazyorder.LzMemoPut(d.memo, d.Nodes, d.Attrs, d.Text, d.lazyMarks)
	if memoProbe != nil {
		memoProbe(d)
	}
}

// cutProbe is nil in every build but `bb bglazy`'s (D1695): what the cut at
// emission's start gave back, in cells.
var cutProbe func(d *Document, freed int32)

// memoProbe is nil in every build but `bb bglazy`'s (D1694): a gate overlay
// checks the memo against the trees it was taken from.
var memoProbe func(d *Document)

func (d *Document) noteExpansion(el, flags int32) {
	if d.xr == nil {
		d.xr = port.NewCells()
	}
	lazy.LzNote(d.xr, el, flags)
}

func (d *Document) noteReach(requester, target int32) {
	if d.xr == nil {
		d.xr = port.NewCells()
	}
	lazy.LzReach(d.xr, d.Nodes, requester, target)
}

// LazyEligibility is the lazy-expansion diagnostic (BG2a, D1642; SPEC
// 2.0.4): a line per shadow host this engine expanded, in the order it
// expanded them -- its tag name, its node number and `lazy`, or `eager` and
// the first reason it could not be laid out as it is reached
// (`replaces-children`, `queried`, `not-block-level`, `not-block-container`,
// `out-of-flow`, `parent-not-in-order`, `intrinsic-ancestor`,
// `undeclared-resources`), e.g. `x-ledger 12 eager intrinsic-ancestor`.
// "" when this engine expanded no host. Asked after Resolve, since the
// rule reads the cascade. Every render is still eager (BG2b acts on it).
func (d *Document) LazyEligibility(e *Engine) string {
	leave := e.cfg.execution.Enter()
	defer leave()
	if d.xr == nil || port.CellsLen(d.xr) == 0 {
		return ""
	}
	disp := d.Display(e)
	t, r := d.used()
	out := port.NewBytes()
	lazy.LzReport(out, d.xr, d.Nodes, d.Attrs, d.Text, t, r, disp)
	return string(out.V)
}

// recordedRegistry is what the document recorded it was expanded under.
//
// `was` IS SET AT PARSE TIME AND NOT RE-READ, because by the time anything
// asks, the comment it came from has been replaced by this engine's -- and
// re-reading would answer with the engine's own registry, which is the bug
// `takeRecord` exists to have fixed.
func (d *Document) recordedRegistry() *port.Cells {
	if d.was != nil {
		return d.was
	}
	was, tmp := port.NewCells(), port.NewCells()
	rc := annot.FirstRegistry(d.Nodes, d.Text, d.Root)
	if rc < 0 {
		return was
	}
	at := annot.CommentAt(d.Nodes, rc)
	span := annot.CommentLen(d.Nodes, rc)
	annot.ReadRegistry(was, tmp, d.Text,
		annot.PayloadAt(d.Text, at, span), annot.PayloadLen(span))
	return was
}

// definedRegistry is what `:defined` is asked against: what this engine has
// registered, UNIONED with what the document records (SPEC §2.0.1).
//
// BOTH HALVES MATTER AND IN OPPOSITE DIRECTIONS. Without the engine's, a tag
// it registered and expanded still reads undefined. Without the document's, a
// tag some earlier pass defined stops being defined when a second engine that
// has no expander for it reads the document -- and absence is meaningful
// here, so that is a visible change in rendering and not a detail.
func (e *Engine) definedRegistry(d *Document) *port.Cells {
	reg := e.registryFor(d)
	registry.RegUnion(reg, d.Text, d.recordedRegistry())
	return reg
}

// Quirks is whether the document is in quirks mode -- what `nome.tree`
// decided while parsing, which HTML's rendering section makes five blocks of
// CSS conditional on.
func (d *Document) Quirks() bool { return d.quirks }

// RegistryCount is how many registry comments the document carries. One is
// the only right answer for a document nome produced; SPEC §2.0.1 makes two
// an error. Exposed so a caller can check rather than trust.
func (d *Document) RegistryCount() int {
	return int(annot.CountRegistry(d.Nodes, d.Text, d.Root))
}

// registryComments is every `nome:registry` comment under the root, in
// document order.
func (d *Document) registryComments() []int32 {
	var out []int32
	for c := dom.FirstChild(d.Nodes, d.Root); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
		if annot.RegistryComment(d.Nodes, d.Text, c) == 1 {
			out = append(out, c)
		}
	}
	return out
}

// takeRecord reads what the DOCUMENT recorded it was expanded under, and
// then takes that comment out so the engine's own is the only one left.
//
// THE ENGINE PREPENDED ITS OWN, so the first comment here is nome's and not
// the document's -- and reading the first was the bug: `was` came back equal
// to `reg`, every token matched itself, and the staleness rule could never
// fire through `Expand`. The whole of SPEC §2.0.1 was inert.
//
// AND THE RECORD IS REPLACED RATHER THAN JOINED. SPEC says a document
// carries one registry comment; the engine's is the current truth, so the
// document's is read for `was`, kept for the `:defined` union, and detached.
// Leaving both would make every re-expansion produce a document SPEC calls
// an error -- which is what this engine did for one commit.
func (d *Document) takeRecord(prepended bool) {
	regs := d.registryComments()
	own := regs
	if prepended && len(own) > 0 {
		own = own[1:]
	}
	if len(own) > 1 {
		var found []string
		for _, c := range own {
			found = append(found, "<!--"+
				d.text(annot.CommentAt(d.Nodes, c),
					annot.CommentLen(d.Nodes, c))+"-->")
		}
		panic("registry-comments: this document carries " + strconv.Itoa(len(found)) +
			" registry comments and a document may carry one: " +
			strings.Join(found, " and ") +
			". Two of them is two engines disagreeing about what the " +
			"document was expanded under, and nome refuses rather " +
			"than taking whichever was written first.")
	}
	d.was = port.NewCells()
	if len(own) == 0 {
		return
	}
	c := own[0]
	at := annot.CommentAt(d.Nodes, c)
	span := annot.CommentLen(d.Nodes, c)
	annot.ReadRegistry(d.was, port.NewCells(), d.Text,
		annot.PayloadAt(d.Text, at, span), annot.PayloadLen(span))
	if prepended {
		dom.Detach(d.Nodes, c)
	}
}

// runFixpoint steps the driver until it says there is nothing waiting.
func (e *Engine) runFixpoint(d *Document) {
	if len(e.byName) == 0 {
		return
	}
	reg := e.registryFor(d)
	// WHAT THE DOCUMENT SAYS IT WAS EXPANDED UNDER, read back out of the
	// comment prepended above -- or out of one a previous run left, which
	// is the case staleness exists for.
	was := d.recordedRegistry()
	state := port.NewCells()
	expand.XdInit(state, d.Root)
	r := &run{e: e, reg: reg, was: was, state: state,
		recorded: map[string]bool{}}
	d.run = r
	defer func() { d.run = nil }()
	for {
		el := expand.XdNext(state, reg, was, d.Nodes, d.Text)
		if el < 0 {
			return
		}
		r.step(d, el)
	}
}

// collectSheets walks the document for `<style>` elements and
// `<link rel=stylesheet>`, in document order, and parses the first and
// RESERVES A PLACE for the second.
//
// NO I/O HERE. SPEC §2.1 says stage 1 opens nothing and reads nothing, so a
// `<link>` cannot be fetched while the document is being expanded -- that is
// the resolve phase's, and `Resolve` is where it happens. But the ORDER is
// stage 1's: a `<link>` before a `<style>` beats it on order of appearance,
// and nothing later can work out where it would have been. So the walk puts
// an empty sheet in the right place and the resolve phase fills it.
func (e *Engine) collectSheets(d *Document) {
	for _, el := range d.Elements() {
		switch d.tagOf(el) {
		case "style":
			var sb strings.Builder
			for c := dom.FirstChild(d.Nodes, el); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
				if dom.NodeAt(d.Nodes, c, dom.NfKind()) == dom.NkText() {
					sb.WriteString(d.text(dom.NodeAt(d.Nodes, c, dom.NfStart()),
						dom.NodeAt(d.Nodes, c, dom.NfSpan())))
				}
			}
			// AT ITS OWN ENCAPSULATION CONTEXT, which until D616 was
			// always the document's. `Elements` walks into shadow trees
			// -- it says so -- so a `<style>` inside one arrives here
			// exactly like a document `<style>` and was given the
			// document's context, which is the one thing that makes a
			// shadow sheet a shadow sheet. `cascade/cc-rank` has carried
			// the rule the whole time and nothing in the engine ever
			// handed it a depth other than zero.
			sh := d.addSheet(e, []byte(sb.String()), cascade.OrAuthor(),
				dom.ShadowDepth(d.Nodes, el))
			sh.Tree = selectors.TreeOf(d.Nodes, el) + 1
		case "link":
			// `rel` IS A LIST AND IT IS CASE-INSENSITIVE, which HTML says
			// of every link type -- `rel="Stylesheet alternate"` names two.
			if !hasToken(d.attr(el, "rel"), "stylesheet") {
				continue
			}
			href := d.attr(el, "href")
			if strings.TrimSpace(href) == "" {
				continue
			}
			d.sheets = append(d.sheets, &Sheet{
				Src: nil, Rules: port.NewCells(), Decls: port.NewCells(),
				Sels: port.NewCells(), Toks: port.NewCells(),
				Owner: port.NewCells(), Applies: port.NewCells(),
				Origin: cascade.OrAuthor(), Ctx: 0, Href: href,
				Layer: -1,
			})
		}
	}
}

// tagOf is an element's tag name.
func (d *Document) tagOf(el int32) string {
	return d.text(dom.NodeAt(d.Nodes, el, dom.NfStart()),
		dom.NodeAt(d.Nodes, el, dom.NfSpan()))
}

// hasToken is HTML's "is this in the space-separated list", ASCII-folded.
func hasToken(list, want string) bool {
	for _, t := range strings.Fields(list) {
		if strings.EqualFold(t, want) {
			return true
		}
	}
	return false
}

// Resolve is THE RESOLVE PHASE, SPEC §2.1's stage between expansion and
// layout: every URL the document references is fetched, and what comes back
// is parsed. `Expand` deliberately does none of it -- stage 1 opens nothing
// and reads nothing -- so this is where a `<link rel=stylesheet>` becomes a
// stylesheet.
//
// AND THE CASCADE RUNS AGAIN AT THE END, which is the opposite of what
// `AddSheet` does and is right for the same reason `AddSheet` is: a STAGE
// ends with the document consistent, and a lone sheet handed to a finished
// document does not. Resolving is a stage; adding a sheet is an edit.
//
// IT ANSWERS HOW MANY SHEETS IT LOADED, so that a caller can tell "nothing to
// do" from "nothing worked" -- a fetch that fails leaves the placeholder
// empty and the document renders without it, which is the safe direction for
// a print engine and is not something to discover silently.
// ResourceBytes is how many resource bytes this document has charged against SPEC 5.5's total.
//
// WORTH EXPOSING for two reasons. An embedder reporting progress or accounting for
// a budget wants it, and it is the only way a gate can SEE that the total is the
// document's: a bound is enforced by a panic, so a test that the total is carried
// between registries otherwise has to provoke a breach -- and the WASM arm cannot,
// because that build has no environment to lower a limit through. A number that can
// be printed is a claim that can be compared.
func (d *Document) limitBudget() *port.Cells {
	if d.limitCounters == nil {
		d.limitCounters = port.NewCells()
	}
	return d.limitCounters
}

func (d *Document) ResourceBytes() int64 {
	return d.resBytes
}

// Deferred is how many positions the last Resolve left unfilled because a
// resolver answered "not yet" (SPEC 5.3 rule 8). A caller that sees more than
// nought supplies what was wanted and calls Resolve again.
//
// ALWAYS NOUGHT FOR A RESOLVER THIS HOST WOULD WRITE, because Go can block --
// which is why Expand does not look at it.
func (d *Document) Deferred() int {
	return d.deferred
}

// Resolve binds native resources to kin's suspended resolve program (SPEC 5.6).
//
// A refusal, a breach or a bug is the error, never a panic (D1484).
func (d *Document) Resolve(e *Engine) (n int, err error) {
	defer recovered(&err)
	return d.resolve(e), nil
}

func (d *Document) resolve(e *Engine) int {
	leave := e.cfg.execution.Enter()
	defer leave()
	started := time.Now()
	result := d.resolveStage(e)
	limits.LkStage(time.Since(started).Nanoseconds())
	return result
}

func (d *Document) resolveStage(e *Engine) int {
	res := d.expandResources()
	res.ChargeFrom(d.resBytes)
	defer func() { d.resBytes = res.Charged() }()
	st, cache, rows, pending, pendingIndex := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	svgSources := port.NewCells()
	svgMemo := port.NewCells() // D1658: the document's SVG roots, built on the first inline copy
	cached, names, url := port.NewBytes(), port.NewBytes(), port.NewBytes()
	base := []byte(d.baseURL())
	var raw [][]byte
	var im *Image
	var face *Face
	var fetched resources.Outcome
	resolveloop.RsBegin(st)
	d.profiles = port.NewCells()
	// D1506: every round appends the whole face table again (phase 10 walks every
	// face row from the first), so the table starts empty each round, as the
	// profiles do; a second round (wasm's deferred faces, an embedder's second
	// Resolve) otherwise appended a face twice and moved `/Nome<i>` and `/F<i>`.
	d.faces, d.derived = nil, nil
	d.deferred = 0
	text := func(at, n int32) string { return string(names.V[at : at+n]) }
	for {
		cmd := resolveloop.RsNext(st, int32(len(d.sheets)), rows, names, pending, url)
		if cmd == resolveloop.RsDone() {
			break
		}
		i := resolveloop.RsAt(st)
		result, handle := int32(0), int32(0)
		switch cmd {
		case resolveloop.RsSheet():
			sh := d.sheets[i]
			resolveloop.RsPseudos(st, sh.Rules, sh.Sels)
			resolveloop.RsSheetInput(st, cache, cached, base, []byte(sh.Href), []byte(sh.Base), rsFlag(sh.Loaded), rsFlag(sh.Scanned), sh.Layer, url)
			continue
		case resolveloop.RsFetchSheet(), resolveloop.RsFetchImage(), resolveloop.RsFetchObject(), resolveloop.RsFetchFace(), resolveloop.RsFetchProfile():
			fetched = res.Get(string(url.V))
			result = int32(fetched.Kind)
			resolveloop.RsResourceBudget(cmd, result, fetched.Bytes, d.limitBudget())
			handle = int32(len(raw))
			raw = append(raw, fetched.Bytes)
		case resolveloop.RsBuildSheet():
			sh := d.sheets[i]
			sh.Src = fetched.Bytes
			sh.URL = string(url.V)
			d.buildSheet(e, sh)
			sh.Loaded = true
			resolveloop.RsCacheSheet(st, cache, cached, url.V)
		case resolveloop.RsCloneSheet():
			sh := *d.sheets[resolveloop.RsResult(st)]
			sh.Chain = d.sheets[i].Chain
			sh.Scanned = false
			sh.URL = string(url.V)
			d.sheets[i] = &sh
		case resolveloop.RsMarkSheet():
			d.sheets[i].Loaded, d.sheets[i].Scanned = true, true
		case resolveloop.RsImports():
			sh := d.sheets[i]
			sh.Scanned = true
			d.layerArenas(sh.Origin)
			ir, it := port.NewCells(), port.NewBytes()
			chain := make([][]byte, len(sh.Chain))
			for j, c := range sh.Chain {
				chain[j] = []byte(c)
			}
			n := resolveplan.RpImports(sh.Src, sh.Toks, sh.Rules, []byte(sh.URL), base, chain, sh.Layer, d.lys[sh.Origin], d.lyText[sh.Origin], ir, it)
			made := make([]*Sheet, n)
			val := func(k int32) string {
				at := port.CellsAt(ir, k)
				span := port.CellsAt(ir, k+1)
				return string(it.V[at : at+span])
			}
			for j := int32(0); j < n; j++ {
				b := j * resolveplan.RpImportStride()
				c := append([]string{}, sh.Chain...)
				if port.CellsAt(ir, b+9) == 1 {
					c = append(c, val(b+7))
				}
				made[j] = &Sheet{Rules: port.NewCells(), Decls: port.NewCells(), Sels: port.NewCells(), Toks: port.NewCells(), Owner: port.NewCells(), Applies: port.NewCells(), Origin: sh.Origin, Ctx: sh.Ctx, Tree: sh.Tree, Href: val(b), Base: val(b + 2), Layer: port.CellsAt(ir, b+4), Media: val(b + 5), Chain: c}
			}
			rest := append([]*Sheet{}, d.sheets[i:]...)
			d.sheets = append(append(d.sheets[:i], made...), rest...)
			resolveloop.RsImported(st, cache, n)
			continue
		case resolveloop.RsCascade():
			e.cascade(d)
		case resolveloop.RsPlanImages():
			els := port.NewCells()
			for _, el := range d.Elements() {
				port.CellsPush(els, el)
			}
			resolveloop.RsImagePlan(d.Nodes, d.Attrs, d.Text, els, d.cfg.ViewportWidth, d.cfg.ViewportHeight, d.cfg.DevicePixelRatio, d.cfg.RootFontSize, base, rows, names)
		case resolveloop.RsLookupImage():
			im = d.imgByURL[string(url.V)]
			result = rsFlag(im != nil)
		case resolveloop.RsLookupCss():
			b := i * resolveloop.RsWantStride()
			key := imgKey{port.CellsAt(rows, b), port.CellsAt(rows, b+1), port.CellsAt(rows, b+2), port.CellsAt(rows, b+3)}
			result = rsFlag(d.cssImages[key] == im)
			handle = -1
			if density, ok := d.cssDensity[key]; ok {
				handle = density
			}
		case resolveloop.RsBatchImages():
			n := int(port.CellsLen(pending) / resolveloop.RsTaskStride())
			decoded := port.TaskRun(n, func(j int) any {
				b := int32(j) * resolveloop.RsTaskStride()
				return e.decodeImage(raw[port.CellsAt(pending, b+2)], []byte(text(port.CellsAt(pending, b), port.CellsAt(pending, b+1))), resolveloop.RsStaticMode())
			})
			for j := 0; j < n; j++ {
				b := int32(j) * resolveloop.RsTaskStride()
				picture := decoded[j].(*Image)
				picture.Bytes = raw[port.CellsAt(pending, b+2)]
				d.imgByURL[text(port.CellsAt(pending, b), port.CellsAt(pending, b+1))] = picture
			}
		case resolveloop.RsDecodeImage():
			im = e.decodeImage(fetched.Bytes, url.V, resolveloop.RsDecodeMode(rows, i))
			im.Bytes = fetched.Bytes
			d.imgByURL[string(url.V)] = im
		case resolveloop.RsDiscoverImage():
			result = resolveloop.RsDiscoverAsset(im.Info, im.Bytes, url.V, rows, names, i, svgSources)
		case resolveloop.RsBuildInline():
			info, kind := port.NewCells(), port.NewBytes()
			resolveloop.RsInlineAsset(d.Nodes, d.Attrs, d.Text, rows, i, base, d.style, d.styleIndex, d.cnames, d.ctext, d.cdt, d.cw[3], d.cw[4], svgMemo, info, kind)
			im = &Image{Width: port.CellsAt(info, 0), Height: port.CellsAt(info, 1), Kind: string(kind.V), Info: info}
			d.imgByURL[string(url.V)] = im
		case resolveloop.RsLinkImages():
			for _, picture := range d.imgByURL {
				if picture != nil {
					resolveloop.RsLinkAsset(picture.Info, svgSources)
				}
			}
		case resolveloop.RsAttachImage():
			b := i * resolveloop.RsWantStride()
			el := port.CellsAt(rows, b)
			d.images[el] = im
			d.imgDensity[el] = port.CellsAt(rows, b+4)
		case resolveloop.RsAttachCss(), resolveloop.RsAttachCssDensity():
			b := i * resolveloop.RsWantStride()
			key := imgKey{port.CellsAt(rows, b), port.CellsAt(rows, b+1), port.CellsAt(rows, b+2), port.CellsAt(rows, b+3)}
			d.cssImages[key] = im
			if cmd == resolveloop.RsAttachCssDensity() {
				d.cssDensity[key] = port.CellsAt(rows, b+4)
			}
		case resolveloop.RsPlanCss():
			els := port.NewCells()
			for _, el := range d.Elements() {
				port.CellsPush(els, el)
			}
			bases := make([][]byte, len(d.sheets))
			for j, sh := range d.sheets {
				bases[j] = []byte(sh.URL)
			}
			arena := d.style
			code := resolveloop.RsCode(st)
			if code != 0 {
				arena = d.pseudoStyleCode(e, code)
			}
			cpg := d.cw[8]
			if cpg == nil {
				cpg = port.NewCells()
			}
			resolveloop.RsCssPlan(st, d.style, d.styleIndex, d.Nodes, els, d.cnames, d.ctext, d.cdt, d.cw[3], d.cw[4], arena, bases, base, d.cfg.DevicePixelRatio, d.cfg.RootFontSize, d.cfg.ViewportWidth, d.cfg.ViewportHeight, rows, names, cpg)
		case resolveloop.RsPlanObjects():
			els := port.NewCells()
			for _, el := range d.Elements() {
				port.CellsPush(els, el)
			}
			resolveloop.RsObjectPlan(d.Nodes, d.Attrs, d.Text, els, base, rows, names)
			if d.objects == nil {
				d.objects = map[int32]bool{}
			}
		case resolveloop.RsLookupObject():
			v, seen := d.objects[port.CellsAt(rows, i*resolveloop.RsWantStride())]
			result = -1
			if seen {
				result = rsFlag(v)
			}
		case resolveloop.RsStoreObject():
			d.objects[port.CellsAt(rows, i*resolveloop.RsWantStride())] = resolveloop.RsResult(st) == 1
		case resolveloop.RsPlanFonts():
			sh := d.sheets[i]
			resolveloop.RsFontPlan(st, rsFlag(sh.Loaded), sh.Src, sh.Toks, sh.Rules, sh.Decls, []byte(sh.URL), base, rows, names)
		case resolveloop.RsLookupFace():
			face = d.faceByURL[string(url.V)]
			result = -1
			if face != nil {
				result = rsFlag(face.Kind != "")
			}
		case resolveloop.RsDecodeFace():
			sfnt, kind := port.NewBytes(), port.NewBytes()
			result = resolveplan.RpFont(fetched.Bytes, sfnt, kind)
			program := sfnt.V
			if result == resolveplan.RpFontRaw() {
				program = fetched.Bytes
			}
			face = &Face{Sfnt: program, Kind: string(kind.V), UnitsPerEm: resolveplan.RpEm(program, result)}
			d.faceByURL[string(url.V)] = face
		case resolveloop.RsAppendFace():
			b := i * resolveloop.RsFaceStride()
			f := *face
			f.Family = text(port.CellsAt(rows, b+1), port.CellsAt(rows, b+2))
			f.Descr = text(port.CellsAt(rows, b+3), port.CellsAt(rows, b+4))
			d.faces = append(d.faces, &f)
		case resolveloop.RsPlanProfiles():
			sh := d.sheets[i]
			resolveloop.RsProfilePlan(st, sh.Src, sh.Toks, sh.Rules, sh.Decls, []byte(sh.URL), base, d.cdt, d.Nodes, d.Attrs, d.Text, rows, names)
		case resolveloop.RsStoreProfile():
			colorprofile.CpAdd(d.profiles, rows, names, i, fetched.Bytes, 0)
			d.utRows = nil
		case resolveloop.RsPendingFace():
			b := i * resolveloop.RsFaceStride()
			d.faces = append(d.faces, &Face{
				Family: text(port.CellsAt(rows, b+1), port.CellsAt(rows, b+2)),
				Descr:  text(port.CellsAt(rows, b+3), port.CellsAt(rows, b+4)),
				url:    string(url.V), pending: true})
		}
		resolveloop.RsApply(st, rows, names, pending, pendingIndex, result, handle)
		d.deferred = int(resolveloop.RsDeferred(st))
	}
	d.deferred = int(resolveloop.RsDeferred(st))
	d.disp = nil
	d.boxBuilt = false
	d.resolved = true
	return int(resolveloop.RsLoaded(st))
}

func rsFlag(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// Image retains encoded input and kin's immutable metadata/source arenas.
type Image struct {
	Width, Height int32
	Kind          string
	Bytes         []byte
	Info          *port.Cells
}

func (d *Document) ImageOf(el int32) (int32, int32, bool) {
	im := d.images[el]
	if im == nil || im.Kind == "" {
		return 0, 0, false
	}
	// AND DIVIDED BY ITS DENSITY, which is what a `2x` descriptor MEANS: a
	// two-hundred pixel picture offered at `2x` is a hundred CSS pixels
	// across, and a caller that sized a box from the header alone would
	// draw every high-density image at twice the size the page asked for.
	den := d.imgDensity[el]
	if den <= 0 {
		den = srcset.SsOne()
	}
	return atDensity(im.Width, den), atDensity(im.Height, den), true
}

// atDensity is a length in image pixels as a length in CSS pixels, rounded
// to nearest. In sixty-four bits, because a picture's width times a million
// leaves an i32 at three thousand pixels across.
func atDensity(px, den int32) int32 { return resolveplan.RpDensity(px, den) }

// SameImage is whether two elements were given ONE image, which is SPEC
// §5.3 rule 7's answer and not a comparison of sizes: two separate fetches
// of one file hold the same numbers, so numbers cannot tell the two apart.
// It exists so a round trip can be asked whether the sharing survived.
func (d *Document) SameImage(a, b int32) bool {
	ia, ib := d.images[a], d.images[b]
	return ia != nil && ia == ib
}

// ImageBytes is an element's image as it was fetched, ENCODED -- nil when
// the element has none. SPEC §9.1 carries these so that painting a bundled
// document needs no fetch.
func (d *Document) ImageBytes(el int32) []byte {
	im := d.images[el]
	if im == nil {
		return nil
	}
	return im.Bytes
}

// ImageIn is the intrinsic size of the nth image a computed value names --
// `background-image: url(cat.png)` is n = 0 -- and false when there is no
// nth image, or its URL did not resolve, or what came back was not an image
// this build reads.
//
// AN INHERITED ONE COUNTS. `list-style-image` inherits, so a child that
// declares nothing still has the image its parent's declaration named; the
// walk asks the resolver, and the resolver is what already knows that.
func (d *Document) ImageIn(el int32, property string, n int) (int32, int32, bool) {
	leave := d.cfg.execution.Enter()
	defer leave()
	row := d.propRow(property)
	if row == noRow {
		return 0, 0, false
	}
	return d.imageSize(imgKey{el, row, int32(n), 0})
}

// imageSize is `ImageIn` for a key: a picture's natural size after its density.
func (d *Document) imageSize(k imgKey) (int32, int32, bool) {
	im := d.cssImages[k]
	if im == nil || im.Kind == "" {
		return 0, 0, false
	}
	den := d.cssDensity[k]
	if den <= 0 {
		den = srcset.SsOne()
	}
	return atDensity(im.Width, den), atDensity(im.Height, den), true
}

// noRow is what propRow answers for a name nothing knows.
//
// AND IT CANNOT BE -1, which is what the two halves of this walk were first
// written with: a CUSTOM property's row is itself negative -- `custom/cp-key`
// packs the index into the sign -- so `row < 0` is true for every one of
// them, and `Value("--k")` came back empty for a property that had a value.
// `bb identity` is what said so, because the Rust half had the sentinel and
// this one did not.
const noRow int32 = -1 << 31

// propRow is a property's row, custom or not, or `noRow`.
func (d *Document) propRow(property string) int32 {
	nb := []byte(property)
	if strings.HasPrefix(property, "--") {
		i := custom.CnFind(d.cnames, d.ctext, nb, 0, int32(len(nb)))
		if i < 0 {
			return noRow
		}
		return custom.CpKey(i)
	}
	if r := propname.PropertyRow(nb, 0, int32(len(nb))); r >= 0 {
		return r
	}
	return noRow
}

// A Face is one `@font-face` the resolve phase filled: what the page calls
// it, the sfnt bytes stage 2 will shape with, and the one number it needs
// before it can scale any of them.
//
// THE BYTES AND NOT JUST A HEADER, which is where a font differs from an
// image. Stage 2 does not need an image's pixels -- a replaced element is
// sized from two numbers and the decode is the painter's -- but it cannot
// lay a line out without the font's own tables: the advance of every glyph
// is in `hmtx`, and there is no summary of that. So the closure SPEC §2.1
// asks for is the bytes.
type Face struct {
	// Family: the `font-family` descriptor as written, and "" when the
	// rule named none -- which is a face nothing can match and is kept so
	// that a caller can say so.
	Family string
	// Sfnt: the font, unwrapped from whatever container it arrived in.
	Sfnt []byte
	// Kind: "sfnt" or "woff" -- WHICH CONTAINER IT CAME IN, not what it
	// is now, because what it is now is always an sfnt. "" is bytes that
	// were fetched and are not a font this build reads.
	Kind string
	// UnitsPerEm: the `head` table's, which is the font's own scale and
	// the analogue of an image's intrinsic size -- nothing about the font
	// means anything in pixels until it is divided by this.
	UnitsPerEm int32
	// Descr: the rule's `font-family`, `font-weight`, `font-style` and
	// `font-stretch`, joined by semicolons -- what `fp-describe` reads to
	// match an element to this face (D898). Until then every face was
	// weight 400, upright and normal-width, whatever its rule said.
	Descr string
	// url: where a PENDING face's bytes are (R1, D1286). Kin's resolve
	// fetches a bundled face only when a used `font-family` list reaches it;
	// any other keeps its place in the order with no bytes, and the host
	// fills it if layout asks (`fillFaces`).
	url     string
	pending bool
}

// FaceCount is how many `@font-face` rules the resolve phase filled.
func (d *Document) FaceCount() int { return len(d.faces) }

// FaceAt is one of them, in the order the document declared them. A face
// still pending (R1) is filled first: the answer is the face, not whether
// layout has needed it yet.
func (d *Document) FaceAt(i int) (family string, upem int32, kind string) {
	if i < 0 || i >= len(d.faces) {
		return "", 0, ""
	}
	d.fillFaces()
	f := d.faces[i]
	return f.Family, f.UnitsPerEm, f.Kind
}

// FaceBytes is the sfnt of the ith face, which is what stage 2 shapes with.
func (d *Document) FaceBytes(i int) []byte {
	if i < 0 || i >= len(d.faces) {
		return nil
	}
	d.fillFaces()
	return d.faces[i].Sfnt
}

// PendingFaces is how many faces the resolve stage left unfetched because no
// used `font-family` list reached them (R1, D1286) and nothing has filled yet.
func (d *Document) PendingFaces() int {
	n := 0
	for _, f := range d.faces {
		if f.pending {
			n++
		}
	}
	return n
}

// fillFaces fetches every pending face, in order, through the resolve
// stage's own registry and charge, and unwraps it as `rs-decode-face` does.
// Indices do not move: a pending face held its place.
func (d *Document) fillFaces() { d.fillWanted(-1) }

// fillWanted fills the pending faces kin asked for after the want count was
// `since` (B21; -1 is every pending face) and answers whether it filled any.
// A bundled face is filled with them, asked or not: its bytes are linked in
// and verified once a process, so filling it costs less than the stage run
// again that leaving it would risk. An optional pack's face never asked for
// stays pending (16 MB for CJK): no answer of the stage read it, so the
// stage's answer is the one every face filled would give.
func (d *Document) fillWanted(since int64) bool {
	if d.PendingFaces() == 0 {
		return false
	}
	filled := false
	res := d.expandResources()
	res.ChargeFrom(d.resBytes)
	defer func() { d.resBytes = res.Charged() }()
	for i, f := range d.faces {
		if !f.pending || (since >= 0 && !port.FaceWantedSince(i, since) && isPackFace(f.url)) {
			continue
		}
		filled = true
		fetched := res.Get(f.url)
		f.pending = false
		if fetched.Kind != resources.Found {
			continue
		}
		sfnt, kind := port.NewBytes(), port.NewBytes()
		result := resolveplan.RpFont(fetched.Bytes, sfnt, kind)
		program := sfnt.V
		if result == resolveplan.RpFontRaw() {
			program = fetched.Bytes
		}
		f.Sfnt, f.Kind, f.UnitsPerEm = program, string(kind.V), resolveplan.RpEm(program, result)
	}
	// Unit lengths read faces (`uf-viewport-fill`); they are measured again.
	if filled && d.utSizes != nil {
		d.utSizes, d.utLens = port.NewCells(), port.NewCells()
	}
	return filled
}

// isPackFace is whether a pending face's url is an optional pack's
// (`Config.FontPack`): a `nome-font:` face past the bundled fourteen.
func isPackFace(url string) bool {
	return bundledfonts.BfId([]byte(url)) >= bundledfonts.BfCount()
}

// withFaces runs one face-reading stage. When kin asked for a face resolve
// left pending (`face-pending`), the faces it asked for are filled and the
// stage runs again: its answer was made without them. Again until a run
// asks for no face still pending; each round fills at least one, so it ends.
// A want that names no pending face (a face whose fetch failed, or an index
// another table numbered) fills every pending face, as before B21.
func (d *Document) withFaces(stage func()) {
	if d.PendingFaces() == 0 {
		stage()
		return
	}
	for {
		before := port.FaceWants()
		stage()
		if port.FaceWants() == before || !(d.fillWanted(before) || d.fillWanted(-1)) {
			return
		}
	}
}

// Immutable image task: kin reads the header; the native result owns its fields.
func (e *Engine) decodeImage(b, identity []byte, mode int32) *Image {
	info, kind := port.NewCells(), port.NewBytes()
	e.svgMu.Lock()
	defer e.svgMu.Unlock()
	resolveplan.RpImageCached(b, identity, identity, mode, e.svgCache, info, kind)
	return &Image{Width: port.CellsAt(info, 0), Height: port.CellsAt(info, 1), Kind: string(kind.V), Info: info}
}

// layerArenas makes an origin's layer registry if it has none.
func (d *Document) layerArenas(origin int32) {
	if d.lys[origin] == nil {
		d.lys[origin] = port.NewCells()
		d.lyText[origin] = port.NewCells()
		d.ords[origin] = port.NewCells()
	}
}

// baseURL is what a relative reference resolves against: the `<base href>`
// the document names, or the config's -- SPEC §5.3 rule 3, both halves.
// `nome.docurl` is what decides, because which `<base>` counts is HTML's
// rule and not a host's.
func (d *Document) baseURL() string {
	cfg := d.cfg.BaseURL
	out, recs, tmp, in := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	// AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
	// allocate for itself.
	i1, i2, i3, i4, i5 := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	var cfgRec int32 = -1
	if cfg != "" {
		for _, c := range []byte(cfg) {
			port.CellsPush(in, int32(c))
		}
		cfgRec = url.Parse(out, recs, tmp, in, 0, port.CellsLen(in), -1,
			i1, i2, i3, i4, i5)
		if port.CellsAt(recs, cfgRec+url.UfValid()) != 1 {
			cfgRec = -1
		}
	}
	r := docurl.DocumentBase(out, recs, tmp, in, d.Nodes, d.Attrs, d.Text,
		d.Root, cfgRec, i1, i2, i3, i4, i5)
	if r < 0 || port.CellsAt(recs, r+url.UfValid()) != 1 {
		return cfg
	}
	sink := port.NewCells()
	url.Serialize(sink, out, recs, r)
	var sb strings.Builder
	for i := int32(0); i < port.CellsLen(sink); i++ {
		sb.WriteByte(byte(port.CellsAt(sink, i)))
	}
	return sb.String()
}

// AddSheet parses a stylesheet into the document at a given origin. Exposed
// so that an embedder can supply a user or UA sheet, which no document names.
func (d *Document) AddSheet(e *Engine, src string, origin int32) *Sheet {
	leave := e.cfg.execution.Enter()
	defer leave()
	return d.addSheet(e, []byte(src), origin, 0)
}

func (d *Document) addSheet(e *Engine, src []byte, origin, ctx int32) *Sheet {
	s := &Sheet{
		Src: src, Rules: port.NewCells(), Decls: port.NewCells(),
		Sels: port.NewCells(), Toks: port.NewCells(),
		Owner: port.NewCells(), Applies: port.NewCells(),
		Origin: origin, Ctx: ctx, Loaded: true, Layer: -1,
	}
	d.buildSheet(e, s)
	d.sheets = append(d.sheets, s)
	return s
}

// princeSeen is the document's record of reported Prince names, made on
// first use: both constructors leave it nil.
func (d *Document) princeSeen() *port.Cells {
	if d.pcseen == nil {
		d.pcseen = port.NewCells()
	}
	return d.pcseen
}

// buildSheet is everything that happens to a sheet's bytes, split out
// because the resolve phase does it to a placeholder that is ALREADY in the
// list -- appending it there would put a linked sheet after every inline one
// and lose the order the document wrote.
func (d *Document) buildSheet(e *Engine, s *Sheet) {
	d.layerArenas(s.Origin)
	out := port.NewBytes()
	resolvesheet.RbBuild(s.Src, out, s.Rules, s.Decls, s.Sels, s.Toks, s.Owner, s.Applies, d.cnames, d.ctext, d.lys[s.Origin], d.lyText[s.Origin], d.cfg.ViewportWidth, d.cfg.ViewportHeight, d.cfg.DevicePixelRatio, d.cfg.RootFontSize, s.Layer, []byte(s.Media), d.princeSeen())
	s.Src = out.V
}

// media marks every sheet again against m's page box (kin's `rb-mark`, D1227)
// and runs the cascade again when an answer moved.
func (e *Engine) media(d *Document, m Medium) {
	moved := int32(0)
	for _, s := range d.sheets {
		moved |= resolvesheet.RbMark(s.Applies, s.Rules, s.Src, s.Toks, []byte(s.Media), m.Inline, m.FirstRoom, m.Mode, d.cfg.DevicePixelRatio, d.cfg.RootFontSize)
	}
	if moved == 1 {
		e.cascade(d)
		d.disp, d.pgen, d.boxBuilt = nil, nil, false
	}
}

// cascade fills the style arena for every element: `nome.cascadeloop` (HK.6)
// over each sheet in the cascade's order, then each `style` attribute.
//
// IT DROPS WHAT THE LAST CASCADE MADE -- the pseudo-elements' arenas, the
// computed texts, the inline store -- because the resolve phase runs it again
// when a `<link>` brought sheets, and an answer outliving the cascade that
// made it is the staleness nothing would notice (D778).
//
// THE `style` ATTRIBUTES ARE BUILT HERE, before the property order is final
// (D577): an attribute declares, so it is a sheet for this purpose. Kin's
// `rb-style-attr` builds it (HK.6): its bytes plus the shorthand lexicon
// (D608), the validity pass and the expansion every sheet gets (D564, D175).
func (e *Engine) cascade(d *Document) {
	e.cascadeOnce(d)
	// B24 (D1400): a `style()` container query reads the last cascade's
	// computed values (`nome.cqstyle`), so where they moved the cascade
	// runs again, at most `cq-rounds` times.
	for round := int32(0); round < cq.CqRounds(); round++ {
		want := port.NewCells()
		for _, s := range d.sheets {
			if cq.CqAny(s.Applies) == 1 {
				cq.CqStyleWant(want, s.Rules, s.Src, s.Toks, d.cnames, d.ctext)
			}
		}
		if port.CellsLen(want) == 0 || cqstyle.CsStyleMeasure(d.cqTable(), want,
			d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, d.cw[3],
			d.cw[4]) == 0 {
			return
		}
		e.cascadeOnce(d)
	}
}

func (e *Engine) cascadeOnce(d *Document) {
	e.cascadePass(d, nil, nil)
	// VT3 (VT-127): A DOCUMENT AT A RENDER TIME cascades again with each
	// animated element's values at the animation origin, the first pass
	// being the underlying values the animations read.
	if d.anim != nil {
		if sheets, els := e.animBlocks(d); len(sheets) > 0 {
			e.cascadePass(d, sheets, els)
		}
	}
}

func (e *Engine) cascadePass(d *Document, asheets []*Sheet, aels []int32) {
	for code := range d.pstyle {
		delete(d.pstyle, code)
	}
	if d.cw[0] == nil {
		for i := range d.cw {
			d.cw[i] = port.NewCells()
		}
		d.cdt = port.NewBytes()
	}
	if d.cwb[0] == nil {
		for i := range d.cwb {
			d.cwb[i] = port.NewCells()
		}
	}
	d.utb, d.utRows, d.utSeen = nil, nil, nil
	d.utSizes, d.utLens = nil, nil
	d.inline = nil
	for o, ly := range d.lys {
		layers.LyOrder(ly, d.ords[o])
	}
	var inlineEl []int32
	for _, el := range d.Elements() {
		v := d.attr(el, "style")
		if v == "" {
			continue
		}
		is := &Sheet{Rules: port.NewCells(),
			Decls: port.NewCells(), Sels: port.NewCells(),
			Toks: port.NewCells(), Owner: port.NewCells(),
			Applies: port.NewCells(), Origin: cascade.OrAuthor(),
			Inline: true}
		out := port.NewBytes()
		is.at = resolvesheet.RbStyleAttr([]byte(v), out,
			is.Rules, is.Decls, is.Sels, is.Toks, d.cnames, d.ctext, d.princeSeen())
		if is.at < 0 {
			continue
		}
		is.Src = out.V
		d.inline = append(d.inline, is)
		inlineEl = append(inlineEl, el)
	}
	reg := e.definedRegistry(d)
	c := d.cw
	// THE NODE MARK (D1679): the lazy render lists each candidate host's flat
	// descendants after every other element, so their style rows are a block.
	mark := dom.NodeCount(d.Nodes)
	if d.lazyMarks != nil {
		mark = d.lazyMark
	}
	n := cascadeloop.CwBeginAt(c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7],
		d.cdt, c[8], c[9], c[10], d.Nodes, d.Attrs, d.Text, d.Root, mark)
	// EW10 (D1912): a list longer than one batch is cascaded a batch at a
	// time, so the matches never hold more than a batch's positions.
	if batch := cascadeloop.CwBatchSize(port.CascadeBatch()); cascadeloop.CwBatched(c[0], d.cwb[6], batch) == 1 {
		d.cascadeBatched(c, reg, inlineEl, batch, asheets, aels)
		return
	}
	for _, s := range d.sheets {
		cascadeloop.CwSheet(c[0], c[1], c[2], c[3], c[4], c[5], d.cdt, c[8],
			c[9], c[10], s.Rules,
			s.Decls, s.Sels, s.Src, s.Toks, s.Owner, d.ords[s.Origin],
			s.Applies, d.Nodes, d.Attrs, d.Text, d.SlotOf, reg, d.cqTable(),
			s.Tree-1, s.Origin, s.Ctx, 0, n)
	}
	for k, is := range d.inline {
		cascadeloop.CwInline(c[0], c[1], c[2], c[3], c[4], c[5], d.cdt, is.Rules,
			is.Decls, is.Src, is.Toks, is.at, inlineEl[k])
	}
	d.animated(c, c[1], asheets, aels)
	cascadeloop.CwCascade(c[0], c[1], c[2], c[3], c[4], c[5], c[7], c[6],
		d.Nodes, d.style, d.styleIndex)
}

// cascadeBatched is the cascade a node batch at a time (EW10, D1912; kin's
// `cw-batch` has the argument): every sheet's facts and every `style`
// attribute handed in first, in the cascade's order, then for each batch of
// positions every sheet matched over the batch alone and the batch's rows
// written. The host only loops; kin decides where a batch ends.
func (d *Document) cascadeBatched(c [11]*port.Cells, reg *port.Cells, inlineEl []int32, batch int32, asheets []*Sheet, aels []int32) {
	b := d.cwb
	cascadeloop.CwBatchBegin(b[6], b[0], c[9], d.Nodes, batch)
	for _, s := range d.sheets {
		cascadeloop.CwSheetFacts(c[2], c[3], c[4], c[5], d.cdt, c[8], b[6],
			s.Rules, s.Decls, s.Src, s.Toks, s.Owner, d.ords[s.Origin], s.Applies,
			s.Tree-1, s.Origin, s.Ctx)
	}
	for k, is := range d.inline {
		cascadeloop.CwInline(c[0], b[0], c[2], c[3], c[4], c[5], d.cdt, is.Rules,
			is.Decls, is.Src, is.Toks, is.at, inlineEl[k])
	}
	d.animated(c, b[0], asheets, aels)
	n := cascadeloop.CwBatchesBegin(c[0], c[5], b[0], b[3], d.style)
	cqt := d.cqTable()
	for lo := int32(0); lo < n; {
		hi := cascadeloop.CwBatchEnd(c[0], d.Nodes, b[6], lo)
		for w, s := range d.sheets {
			cascadeloop.CwSheetRange(c[0], b[1], c[2], b[6], s.Rules, s.Decls,
				s.Sels, s.Src, s.Toks, s.Applies, d.Nodes, d.Attrs, d.Text,
				d.SlotOf, reg, cqt, s.Tree-1, s.Origin, int32(w), lo, hi)
		}
		lo = cascadeloop.CwBatch(c[0], c[1], c[2], c[3], c[4], c[5], c[6], d.Nodes,
			b[1], b[2], b[0], b[6], b[3], b[4], b[5], d.style, lo, hi)
	}
	cascadeloop.CwBatchesEnd(c[0], c[1], c[7], c[6], d.Nodes, b[6], b[0], b[1],
		b[2], b[3], b[4], b[5], d.style, d.styleIndex)
	d.cwb[7] = reg
}

// pseudoRematch is a footnote pseudo-element's whole arena on a document
// whose batched cascade kept its matches only where a footnote can be (D1913,
// kin's `cw-pseudo-dropped`): every sheet matched again a batch at a time,
// that pseudo-element's rows written. Only an embedder's question reaches it.
func (d *Document) pseudoRematch(code int32) *port.Cells {
	c, b, s := d.cw, d.cwb, port.NewCells()
	cqt := d.cqTable()
	for lo, n := int32(0), cascadeloop.CwElCount(c[0]); lo < n; {
		hi := cascadeloop.CwBatchEnd(c[0], d.Nodes, b[6], lo)
		for w, sh := range d.sheets {
			cascadeloop.CwSheetRange(c[0], b[1], c[2], b[6], sh.Rules, sh.Decls,
				sh.Sels, sh.Src, sh.Toks, sh.Applies, d.Nodes, d.Attrs, d.Text,
				d.SlotOf, b[7], cqt, sh.Tree-1, sh.Origin, int32(w), lo, hi)
		}
		lo = cascadeloop.CwPseudoBatch(c[0], b[1], b[2], c[2], c[3], c[4], c[5],
			c[6], s, code, lo, hi)
	}
	return s
}

// pseudoCode is the code `nome.selectors` gives a pseudo-element's name, and
// -1 for a name that is not one of the five it has.
//
// THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's division
// for a medium and D561's for a writing mode: a number typed here would drift
// the moment the table was reordered, and a name does not.
func pseudoCode(name string) int32 {
	return selectors.PseudoName([]byte(strings.TrimSpace(strings.ToLower(name))))
}

// pseudoStyle is the cascade's answer for one of an element's
// pseudo-elements, cascaded ON DEMAND and kept.
//
// UNEXPORTED, because the arena is not the API: what an embedder asks is
// `PseudoWinner`, and the Rust half has the same one public name.
//
// ON DEMAND, because which pseudo-elements a document has is not a question
// anything asks until something asks for one: a sheet may name `::before` on
// every element or on none, and a pass per code per document would be five
// cascades for the documents that use no pseudo-elements at all. The arena is
// kept, so the second question about one costs nothing.
func (d *Document) pseudoStyle(e *Engine, pseudo string) *port.Cells {
	return d.pseudoStyleCode(e, pseudoCode(pseudo))
}

func (d *Document) pseudoStyleCode(e *Engine, code int32) *port.Cells {
	if code < 0 {
		return nil
	}
	if s, ok := d.pstyle[code]; ok {
		return s
	}
	s := port.NewCells()
	if c := d.cw; c[0] != nil && port.CellsLen(c[0]) > 0 {
		if d.cwb[6] != nil && cascadeloop.CwPseudoDropped(d.cwb[6], code) == 1 {
			s = d.pseudoRematch(code)
		} else {
			cascadeloop.CwPseudo(c[0], c[1], c[2], c[3], c[4], c[5], c[7], c[6],
				s, code)
		}
	}
	d.pstyle[code] = s
	return s
}

// PseudoValue is the COMPUTED value of a property on one of an element's
// pseudo-elements -- what the box that pseudo-element generates renders with.
//
// WHERE `PseudoWinner` ANSWERS THE CASCADE, THIS ANSWERS THE VALUE, and the
// difference is one sentence of CSS: a pseudo-element INHERITS FROM ITS
// ORIGINATING ELEMENT. So `p { color: red }` contributes nothing to that `p`'s
// `::before` cascade -- `PseudoWinner` says so, and the corpus at
// `test/cascade` states it -- and the `::before` box still renders in red,
// because inheritance is the computed-value stage's and not the cascade's.
// D776.
//
// THE INHERITANCE IS ONE HOP INTO ANOTHER ARENA, which is the whole shape of
// this: a pseudo-element's cascade is its own arena (D773), and what it
// inherits is not the parent's pseudo-element but the element's own computed
// value. So the walk is not `cv-specified`'s -- that one walks `nodes` and
// would read an ANCESTOR's `::before` where this must read the element -- it is
// the pseudo's own row and then a hand-over.
func (d *Document) PseudoValue(e *Engine, el int32, pseudo, property string) string {
	leave := e.cfg.execution.Enter()
	defer leave()
	row := d.propRow(property)
	if row == noRow {
		return ""
	}
	// A PSEUDO-ELEMENT THIS BUILD DOES NOT HAVE HAS NO VALUE TO ANSWER: -1
	// would mean the element itself (`::placeholder`'s `content` answered
	// `normal` in three hosts until this was a rule).
	code := pseudoCode(pseudo)
	if code < 0 {
		return ""
	}
	out := port.NewBytes()
	substitute.SuPseudoValue(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext,
		d.cdt, d.cw[3], d.cw[4], d.pseudoStyle(e, pseudo), code, el, row, out)
	return string(out.V)
}

// Display is `nome.display`'s arena, `dp-size` cells a node: `lo-display`
// (HK.2), over the resolve phase's `res` table (SPEC §5.6) and the image
// nodes the content pass made.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Display(e *Engine) *port.Cells {
	leave := e.cfg.execution.Enter()
	defer leave()
	if d.disp != nil {
		return d.disp
	}
	d.Generated(e)
	t, r := d.used()
	res := port.NewCells()
	for el := int32(0); el < dom.NodeCount(d.Nodes); el++ {
		v := int32(0)
		if _, ok := d.images[el]; ok {
			v = 1
		}
		if got, ok := d.objects[el]; ok {
			v += 4
			if got {
				v -= 2
			}
		}
		port.CellsPush(res, v)
	}
	resolved := int32(0)
	if d.resolved {
		resolved = 1
	}
	disp := port.NewCells()
	layoutfill.LoDisplay(d.Nodes, d.Attrs, d.Text, t, r, res, resolved, d.Root,
		d.pimg, port.NewCells(), port.NewCells(), disp)
	d.disp = disp
	return disp
}

// Generated is the `pgen` arena the box tree takes: what the cascade decided
// is in each element's `::before`, `::after` and `::marker` and its own
// `content`, and the nodes that content is in -- `gn-generate` (HK.5), over
// the pseudo-element arenas, the computed-text table and the image table.
// ON DEMAND AND KEPT: a document never asked for a box tree resolves no
// content, and its text arena grows no nodes.
// BoxTree builds the box tree and answers its ROOT box, or -1 for a document
// that makes none. The arenas are `d.boxes` and `d.boxKids`; an embedder reads
// them through the accessors below and the projection driver will take them
// whole.
//
// FIRST CALLER OUTSIDE A GATE. `bt-build` has been right since D235 and its only
// callers were `bb boxtree` and `bb driver` -- which is what D824 measured and
// is why the projection loop has nowhere to start. This is the first of that
// item's three prerequisites.
// AND THE CACHE IS A COST GUARD AND NOT A CORRECTNESS ONE, which a surviving
// mutation established: rebuilding on every call answers the SAME tree, because
// `bt-build` is a deterministic function of the two arenas and the document and
// none of them moves between two calls. What it costs is the whole build, per
// call, on a document that may have thousands of boxes. The correctness half is
// the INVALIDATION -- `Resolve` drops it -- and that one is red.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) BoxTree(e *Engine) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	if d.boxBuilt {
		return d.boxRoot
	}
	disp := d.Display(e)
	pgen := d.Generated(e)
	if d.lazyMarks != nil && d.xr != nil {
		d.blockOrder()
	}
	d.boxes = port.NewCells()
	d.boxKids = port.NewCells()
	if d.lazyMarks != nil && d.xr != nil {
		// THE LAZY RENDER'S PLACEHOLDERS (BG2b-3, D1678): every held host's
		// boxes built after every other box, by kin's host loop.
		t, r := d.used()
		d.boxMarks = port.NewCells()
		d.boxRoot = lazy.LzBoxTree(d.boxes, d.boxKids, d.Nodes, d.SlotOf,
			d.Text, disp, pgen, d.DocumentElement(), d.xr, d.Attrs, t, r,
			d.boxMarks)
	} else {
		d.boxRoot = boxtree.BtBuild(d.boxes, d.boxKids, port.NewCells(),
			port.NewCells(), port.NewCells(), d.Nodes, d.SlotOf, d.Text,
			disp, pgen, d.DocumentElement())
	}
	// A multicol container's own text moves into an anonymous block (D1016).
	t, r, sz, l := d.lens()
	layoutfill.LoWrapMulticol(d.boxes, d.boxKids, t, r, sz, l, d.cfg.RootFontSize,
		port.NewCells())
	if d.boxMarks != nil && port.CellsLen(d.boxMarks) > 0 {
		// D1694: the fix-ups' boxes put back in their owners' blocks.
		d.boxRoot = lazyorder.LzBoxBlockOrder(d.boxes, d.boxKids, d.boxMarks, d.boxRoot)
	}
	if boxOrderProbe != nil {
		d.boxRoot = boxOrderProbe(d)
	}
	// D1702: `pgen` packed, one cell a node and a row a node with generated
	// content; everything after the box tree reads it through `pg-cell`.
	boxtree.PgPack(pgen)
	// D1882: nothing after the box tree reads the display arena but the
	// lazy render's cut (`lz-cut-dead`); `Display` makes it again for a
	// caller that asks. 28 bytes a node.
	if d.lazyMarks == nil || d.xr == nil {
		d.disp = nil
	}
	d.boxBuilt = true
	return d.boxRoot
}

// generatedCheck is 0 in every build but `bb bglazy`'s (D1683, BG2c): a gate
// overlay sets it to 1, and `gn-generate-at` then compares every host summary
// it records with the whole walk's counters and quote depth at the host's
// edges, tallying into hostSums' first two cells.
var generatedCheck int32

// blockOrderProbe is nil in every build but `bb bglazy`'s (D1694, BG2b-4a):
// a gate overlay sees the document just before `lz-block-order` (newid nil)
// and just after (the permutation it applied, empty when it applied none), so
// it can tell the generated nodes from the parsed ones in the new numbering.
var blockOrderProbe func(d *Document, newid *port.Cells, mark int32)

// boxOrderProbe is nil in every build but `bb bglazy`'s (D1667, BG2b-2): a
// gate overlay sets it to renumber the finished box tree (`boxtree.BtPermute`
// -- every expanded host's descendant boxes to the end, or a random subtree's)
// and answers the new root. Box numbers carry no document order (the rank
// does, `boxtree.BxRank`), so the PDF must not change; the gate renders every
// case with and without it.
var boxOrderProbe func(d *Document) int32

// projectionProbe is nil in every build but `bb bg-stream`'s (D1715, BG2b-4b):
// a gate overlay (kin/scripts/bgstream_probe.go) reads the projection's info
// -- the window plan's summary and whether the loop gave the text cache back
// early and then needed it (`projloop.PjCacheMissed`) -- after each projection.
var projectionProbe func(info *port.Cells)

// LayoutFacts binds inputs to kin.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) LayoutFacts(e *Engine, facts, model *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	t, r, sz, l := d.lens()
	names, text := d.gridIdents()
	return layoutfill.LoLayoutFacts(d.boxes, d.boxKids, d.Nodes, d.Text, t, r, sz, l, d.imageTable(),
		d.wmTable(), names, text, port.NewCells(), d.boxRoot, d.cfg.RootFontSize,
		facts, model)
}

// wmTable is `nome.layoutfill`'s `wmd` arena (SPEC §5.6): each node's
// writing mode and direction as the cascade folded with them (D561) --
// `nome.cascadeloop`'s own arena, out to every node.
func (d *Document) wmTable() *port.Cells {
	if d.cw[6] == nil {
		d.cw[6] = port.NewCells()
	}
	cascadeloop.CwWmGrow(d.cw[6], d.Nodes)
	return d.cw[6]
}

// gridIdents is the document's pair of line-name arenas (D991), made the
// first time a grid asks.
func (d *Document) gridIdents() (*port.Cells, *port.Cells) {
	if d.gridNames == nil {
		d.gridNames, d.gridText = port.NewCells(), port.NewCells()
	}
	return d.gridNames, d.gridText
}

// TextPass is SPEC 2.2's TEXT stage: every inline formatting context broken
// into lines, written where `rd-run` reads them -- `tp-text-pass` (HK.3,
// D1055), over the face table. Answers how many paragraphs it measured.
//
// ONE PASS AGAINST NO FLOAT BANDS, which is what a caller outside the
// projection loop has: the loop's own passes are `pj-project`'s (HK.4).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) TextPass(e *Engine, facts, model, lines, heights,
	texts, runs, uni, atomics, intr *port.Cells, inline, dir int32) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	if d.linkRows == nil {
		d.linkRows = port.NewCells()
	}
	if d.autoBlock == nil {
		d.autoBlock = port.NewCells()
	}
	// R1: a pass that asked for a pending face runs again once filled; its
	// outputs are the caller's arenas, so they are emptied back first.
	outs := []*port.Cells{facts, model, lines, heights, texts, runs, uni, atomics, intr}
	marks := make([]int32, len(outs))
	for k, c := range outs {
		marks[k] = port.CellsLen(c)
	}
	var got int32
	first := true
	d.withFaces(func() {
		if !first {
			for k, c := range outs {
				port.CellsDrop(c, marks[k])
			}
		}
		first = false
		bands := port.NewCells()
		t, r, sz, l := d.lens()
		d.deriveFaces(t, r, sz)
		faces, fdesc, fspan := d.faceTable()
		got = textpass.TpTextPass(d.boxes, d.boxKids, d.Nodes, d.Attrs, d.Text, t, r,
			sz, l, d.wmTable(), d.imageTable(), faces, fdesc, fspan, facts, model,
			lines, heights, texts, runs, uni, atomics, intr, bands, d.autoBlock,
			d.linkRows, d.boxRoot, inline, dir, d.cfg.RootFontSize)
	})
	return got
}

// imageTable is `nome.paintfill`'s `imgs` arena (SPEC §5.6): each node's
// `ImageOf`, -1 and -1 for none.
func (d *Document) imageTable() *port.Cells {
	imgs := port.NewCells()
	t, r := d.usedTable()
	resolveplan.RpNaturalBegin(imgs, dom.NodeCount(d.Nodes))
	for el, im := range d.images {
		if im == nil {
			continue
		}
		resolveplan.RpNatural(im.Info, []byte(im.Kind), d.imgDensity[el], el, t, r, imgs)
	}
	// D1671: the vector rows in element order, for `pf-natural` to halve.
	resolveplan.RpNaturalEnd(imgs)
	return imgs
}

// layerTables is `nome.paintfill`'s `bgx`, `bgl` and `bgn` arenas (SPEC
// §5.6), which `pf-layer-tables` builds from the table and `cssImageTable`.
func (d *Document) layerTables() (*port.Cells, *port.Cells, *port.Cells) {
	t, r := d.used()
	bgx, bgl, bgn := port.NewCells(), port.NewCells(), port.NewCells()
	paintfill.PfLayerTables(d.Nodes, t, r, d.cssImageTable(), bgx, bgl, bgn)
	return bgx, bgl, bgn
}

// cssImageTable is `nome.paintfill`'s `cimg` arena (SPEC §5.6): every
// picture the resolve phase fetched for a computed value, by its key, with
// its natural size after its density (-1 and -1 for bytes no codec reads).
// In map order: kin's lookups do not depend on it.
func (d *Document) cssImageTable() *port.Cells {
	out := port.NewCells()
	t, r := d.usedTable()
	for k, im := range d.cssImages {
		info, kind := port.NewCells(), []byte(nil)
		if im != nil {
			info, kind = im.Info, []byte(im.Kind)
		}
		resolveplan.RpCssNatural(info, kind, k.el, k.prop, k.n, k.pseudo, d.cssDensity[k], t, r, out)
	}
	return out
}

// PaintBoxes fills `nome.paint`'s box arena: `pf-paint-boxes` (HK.2).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) PaintBoxes(e *Engine, out *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	t, r, _, l := d.lens()
	return paintfill.PfPaintBoxes(d.boxes, d.boxKids, d.Nodes, t, r, l,
		d.imageTable(), out)
}

// Backgrounds fills `nome.dlbuild`'s colour arena: `pf-backgrounds` (HK.2).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Backgrounds(e *Engine, out *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	t, r, _, l := d.lens()
	return paintfill.PfBackgrounds(d.boxes, d.Nodes, t, r, l, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), out)
}

// Images fills `nome.dlbuild`'s image arena: `pf-images` (HK.2).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Images(e *Engine, out *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	t, r, sz, l := d.lens()
	return paintfill.PfImages(d.boxes, d.Nodes, t, r, sz, l, d.imageTable(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), d.cfg.RootFontSize, cssvalues.VpWidth(d.vp, d.cfg.ViewportWidth), cssvalues.VpHeight(d.vp, d.cfg.ViewportHeight), out)
}

// Lattices fills `nome.dlbuild`'s background-image arena: `pf-lattices`
// (HK.2).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Lattices(e *Engine, out *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	t, r, sz, l := d.lens()
	bgx, bgl, _ := d.layerTables()
	return paintfill.PfLattices(d.boxes, t, r, sz, l, bgx, bgl, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), d.cfg.RootFontSize,
		cssvalues.VpWidth(d.vp, d.cfg.ViewportWidth), cssvalues.VpHeight(d.vp, d.cfg.ViewportHeight), out)
}

// Borders fills `nome.dlbuild`'s border arena: `pf-borders` (HK.2).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Borders(e *Engine, out *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	t, r, _, l := d.lens()
	return paintfill.PfBorders(d.boxes, d.Nodes, t, r, l, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), out)
}

// Radii fills `nome.dlbuild`'s radii arena: `pf-radii` (HK.2).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Radii(e *Engine, out *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	t, r, sz, l := d.lens()
	return paintfill.PfRadii(d.boxes, d.Nodes, t, r, sz, l, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), d.cfg.RootFontSize, cssvalues.VpWidth(d.vp, d.cfg.ViewportWidth), cssvalues.VpHeight(d.vp, d.cfg.ViewportHeight), out)
}

// CascadeArenas is how many cells each per-node arena of the cascade's
// output the document holds now, by name (D1882's census names; a nil arena
// holds none): what `bb limits memory` reads to keep an arena whose rows are
// a function of the style class from growing with the nodes again.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) CascadeArenas() map[string]int64 {
	n := func(c *port.Cells) int64 {
		if c == nil {
			return 0
		}
		return int64(port.CellsLen(c))
	}
	stat := func(f int32) int64 {
		if d.cwb[6] == nil {
			return 0
		}
		return int64(cascadeloop.CwBatchStat(d.cwb[6], f))
	}
	rows := int32(0)
	if d.style != nil {
		rows = computed.SvCount(d.style)
	}
	// D1888: a ranged index's chain heads (its fourth cell), the part of it
	// that grows with the rows rather than the elements.
	buckets := int64(0)
	if d.styleIndex != nil && computed.SvIxRanged(d.styleIndex) == 1 {
		buckets = int64(port.CellsAt(d.styleIndex, 3))
	}
	return map[string]int64{
		"style": n(d.style), "style-index": n(d.styleIndex), "rows": n(d.utRows),
		"style-rows": int64(rows), "style-index-buckets": buckets,
		"share-nodes": n(d.utShare[1]), "share-byel": n(d.utShare[0]),
		"share-classes": n(d.utShare[2]), "share-buckets": n(d.utShare[3]),
		"share-key": n(d.utShare[4]), "disp": n(d.disp), "pgen": n(d.pgen),
		"wm": n(d.cw[6]), "slot-of": n(d.SlotOf), "sizes": n(d.utSizes), "lens": n(d.utLens),
		// D1912, D1913: the batched cascade's batches, the most cells one
		// batch's working arenas held, and the pseudo-elements' matches kept.
		"batches": stat(5), "batch-peak": stat(6),
		"pseudo-matches": n(d.cw[1]), "nodes": int64(dom.NodeCount(d.Nodes)),
	}
}

// BoxCount is how many boxes the tree has.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) BoxCount(e *Engine) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	return boxtree.BxCount(d.boxes)
}

// BoxAt is one field of one box -- `boxtree.Bf*` names them. A box's children
// are a CONTIGUOUS RUN in the kid arena, which is what `BfFirst` and `BfCount`
// address, so an embedder walks the tree without the arena being a tree.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) BoxAt(e *Engine, box, field int32) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	return boxtree.BxAt(d.boxes, box, field)
}

// BoxKid is the `i`th child of a box, by its position in that run.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) BoxKid(e *Engine, box, i int32) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	d.BoxTree(e)
	return port.CellsAt(d.boxKids,
		boxtree.BxAt(d.boxes, box, boxtree.BfFirst())+i)
}

// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Generated(e *Engine) *port.Cells {
	leave := e.cfg.execution.Enter()
	defer leave()
	if d.pgen != nil {
		return d.pgen
	}
	t, r := d.used()
	pgen, pimg, gcx, cpg := port.NewCells(), port.NewCells(), port.NewCells(), d.cw[8]
	if cpg == nil {
		cpg = port.NewCells()
	}
	// THE LAZY RENDER'S HOST BLOCKS (BG2c, D1683): with the node mark, every
	// candidate host's generated content is made after the outer elements',
	// block by block, the counters and quote depth crossing each host by its
	// summary. The eager form passes the node count: no block.
	mark := dom.NodeCount(d.Nodes)
	if d.lazyMarks != nil {
		mark = d.lazyMark
	}
	d.hostSums = port.NewCells()
	d.blockOrdered = false
	generated.GnGenerateAt(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext,
		d.cdt, d.cw[3], d.cw[4], d.cw[0], d.cw[1], d.cw[2], d.cw[5], d.cw[7], d.cw[6], t, r,
		d.Attrs, d.cssImageTable(), d.Text, pgen, pimg, gcx, cpg, mark,
		generatedCheck, d.hostSums)
	keys := port.NewCells()
	for i, n := int32(0), generated.GnImageKeys(d.Nodes, d.Text, pimg, keys); i < n; i++ {
		a := i * generated.GnImageKeyStride()
		k := imgKey{port.CellsAt(keys, a+1), port.CellsAt(keys, a+2), port.CellsAt(keys, a+3), port.CellsAt(keys, a+4)}
		d.images[port.CellsAt(keys, a)], d.imgDensity[port.CellsAt(keys, a)] = d.cssImages[k], d.cssDensity[k]
	}
	d.pgen, d.pimg, d.gcx = pgen, pimg, gcx
	return pgen
}

// blockOrder puts each host unit's records in one block after every outer
// record and every earlier unit's (`lazyorder/lz-block-order`, BG2b-4a,
// D1694): the node arena, the style arena and every table naming a node, so a
// later step can cut each back to a unit's mark. The tables the host keeps by
// node are moved by kin's permutation; the computed-text table and the
// pseudo-elements' arenas, which name nodes and style rows, are dropped and
// refilled on the next read, in the new order.
func (d *Document) blockOrder() {
	if d.hostSums == nil || d.blockOrdered {
		return
	}
	d.blockOrdered = true
	newid := port.NewCells()
	if d.blockMarks == nil {
		d.blockMarks = port.NewCells()
	}
	cq := d.cq
	if cq == nil {
		cq = port.NewCells()
	}
	mark := d.lazyMark
	t, r := d.used()
	if blockOrderProbe != nil {
		blockOrderProbe(d, nil, mark)
	}
	next := lazyorder.LzBlockOrder(d.Nodes, d.xr, d.lazyMarks, d.blockMarks,
		d.SlotOf, d.style, d.styleIndex, d.cw[0], d.cw[6], d.pgen, d.pimg,
		d.gcx, d.disp, d.Attrs, d.Text, t, r, d.hostSums, cq, mark, newid)
	if blockOrderProbe != nil {
		blockOrderProbe(d, newid, mark)
	}
	if next < 0 {
		return
	}
	d.lazyMark = next
	n := port.CellsLen(newid)
	moved := func(el int32) (int32, bool) {
		if el < mark || el >= n {
			return el, false
		}
		to := port.CellsAt(newid, el)
		return to, to != el
	}
	remapInt := func(m map[int32]int32) {
		re := map[int32]int32{}
		for el, v := range m {
			if to, ok := moved(el); ok {
				delete(m, el)
				re[to] = v
			}
		}
		for el, v := range re {
			m[el] = v
		}
	}
	if d.images != nil {
		re := map[int32]*Image{}
		for el, v := range d.images {
			if to, ok := moved(el); ok {
				delete(d.images, el)
				re[to] = v
			}
		}
		for el, v := range re {
			d.images[el] = v
		}
	}
	remapInt(d.imgDensity)
	if d.objects != nil {
		re := map[int32]bool{}
		for el, v := range d.objects {
			if to, ok := moved(el); ok {
				delete(d.objects, el)
				re[to] = v
			}
		}
		for el, v := range re {
			d.objects[el] = v
		}
	}
	if d.cssImages != nil {
		re := map[imgKey]*Image{}
		for k, v := range d.cssImages {
			if to, ok := moved(k.el); ok {
				delete(d.cssImages, k)
				k.el = to
				re[k] = v
			}
		}
		for k, v := range re {
			d.cssImages[k] = v
		}
	}
	if d.cssDensity != nil {
		re := map[imgKey]int32{}
		for k, v := range d.cssDensity {
			if to, ok := moved(k.el); ok {
				delete(d.cssDensity, k)
				k.el = to
				re[k] = v
			}
		}
		for k, v := range re {
			d.cssDensity[k] = v
		}
	}
	d.utb, d.utRows, d.utSeen = nil, nil, nil
	d.utSizes, d.utLens = nil, nil
	for code := range d.pstyle {
		delete(d.pstyle, code)
	}
}

// PseudoWinner is the winning DECLARATION for a property on one of an
// element's pseudo-elements, as it was written -- and "" where nothing won,
// which is a different answer from a property whose winner is its initial
// value.
//
// THE CASCADE'S ANSWER AND NOT THE COMPUTED ONE, which is the question the
// cascade corpus asks: `p { color: red }` contributes NOTHING to that `p`'s
// `::before`, so the answer there is empty and not `red`. What a
// pseudo-element inherits is the computed-value stage's, and that stage is
// P3.19's box leaf -- so this answers what the cascade decided and says so.
func (d *Document) PseudoWinner(e *Engine, el int32, pseudo, property string) string {
	leave := e.cfg.execution.Enter()
	defer leave()
	style := d.pseudoStyle(e, pseudo)
	if style == nil {
		return ""
	}
	row := d.propRow(property)
	if row == noRow {
		return ""
	}
	r := computed.SvFind(style, port.NewCells(), el, row, 0, 1)
	if r < 0 {
		return ""
	}
	out := port.NewBytes()
	substitute.SuDeclText(d.cdt, d.cw[3], d.cw[4],
		computed.SvAt(style, r, computed.VfSheet()),
		computed.SvAt(style, r, computed.VfDecl()), out)
	return string(out.V)
}

// sheetAt answers the source a candidate names, which may be a `style`
// ATTRIBUTE rather than a stylesheet.
//
// AN ATTRIBUTE IS NOT A STYLESHEET, so it does not go in `d.sheets`: an
// embedder asking a document for its stylesheets should not be handed one
// per styled element, and SPEC §9.1's bundle would grow a pair of sections
// with the markup rather than with the CSS. The candidates carry an index
// PAST THE END of `d.sheets` and this answers from the inline store, which
// is the same trick `custom` plays with a negative property key -- one
// number space, two kinds of thing, and one place that knows. D569.
func (d *Document) sheetAt(which int32) *Sheet {
	if int(which) < len(d.sheets) {
		return d.sheets[which]
	}
	return d.inline[int(which)-len(d.sheets)]
}

// Value is the computed value of a property on an element, as CSS text -- or
// the property's initial value when nothing declared it, and "" for a custom
// property nothing gave a value. WITH `var()` GONE and the result re-checked:
// `nome.substitute`'s `su-text` (HK.6, D1106), over the cascade's arenas.
// NO LENGTH COERCION, for D484's reason -- except where the value holds a
// registered `<length>` (a `var()` of one, or the custom property itself),
// whose computed value IS absolute (css-properties-values-api-1 2.4): that
// part is its writer's length in px, which needs the used lengths (D1451).
func (d *Document) Value(el int32, property string) string {
	leave := d.cfg.execution.Enter()
	defer leave()
	row := d.propRow(property)
	if row == noRow {
		return ""
	}
	return d.valueRow(el, row)
}

// valueRow is `Value` for a property already looked up.
func (d *Document) valueRow(el, row int32) string {
	out := port.NewBytes()
	if substitute.SuValueMarked(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext,
		d.cdt, d.cw[3], d.cw[4], el, row, out) == 0 {
		return string(out.V)
	}
	// D1451: the marked text resolved against the used lengths; the text
	// before its suffix is the answer should that fail.
	plain := out.V
	for i, b := range out.V {
		if b == 255 {
			plain = out.V[:i]
			break
		}
	}
	t, r, sizes, lens := d.lens()
	res := port.NewBytes()
	ok := int32(0)
	d.withFaces(func() {
		faces, fdesc, fspan := d.faceTable()
		ok = unitfaces.UfValueText(faces, fdesc, fspan, t, r, d.Nodes, sizes, lens,
			d.vp, d.cfg.RootFontSize, d.cfg.ViewportWidth, d.cfg.ViewportHeight,
			el, out.V, res)
	})
	if ok == 1 {
		return string(res.V)
	}
	return string(plain)
}

// used is the computed-text table `nome.usedtext` reads (D1034), filled by
// `su-fill` (D1106) on first use after a cascade and EXTENDED to nodes made
// since -- generated content appends nodes, and a node's answers do not
// change until the cascade runs again, which is where it is dropped.
func (d *Document) used() ([]byte, *port.Cells) {
	if d.utRows == nil {
		d.utRows, d.utSeen, d.utb = port.NewCells(), port.NewCells(),
			port.NewBytes()
		d.utSizes, d.utLens = port.NewCells(), port.NewCells()
		d.utShare = [5]*port.Cells{port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells()}
	}
	sy := d.utShare
	if d.profiles == nil {
		d.profiles = port.NewCells()
	}
	substitute.SuFill(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt,
		d.cw[3], d.cw[4], d.utb, d.utRows, d.utSeen, sy[0], sy[1], sy[2], sy[3], d.profiles, sy[4])
	if unitfaces.UfSettleWanted(d.utb.V, d.utRows, d.utSizes, d.Nodes, d.vp) == 1 {
		d.withFaces(func() {
			faces, fdesc, fspan := d.faceTable()
			unitfaces.UfViewportSettle(faces, fdesc, fspan, d.utb, d.utRows, d.Nodes,
				d.utSizes, d.utLens, sy[1], d.cfg.RootFontSize, d.cfg.ViewportWidth,
				d.cfg.ViewportHeight, d.vp)
		})
	}
	return d.utb.V, d.utRows
}

// usedTable is the computed-text table as `used` last filled it, filling it
// only when it never was: the image tables read `image-orientation` from it
// (B23) and are built right after a `used` or `lens`, and `SuFill` is not
// free to run again (D1397 measured 3-4% more instructions when it did).
func (d *Document) usedTable() ([]byte, *port.Cells) {
	if d.utRows == nil {
		return d.used()
	}
	return d.utb.V, d.utRows
}

// lens is `used` with `nome.usedlen`'s two arenas over it (D1038).
func (d *Document) lens() ([]byte, *port.Cells, *port.Cells, *port.Cells) {
	t, r := d.used()
	return t, r, d.utSizes, d.utLens
}

// faceTable is SPEC §5.6's face table (D1054): every face's sfnt in the
// order the document declared them, every face's descriptor text
// concatenated, and a start and a length a face into it.
func (d *Document) faceTable() ([][]byte, []byte, *port.Cells) {
	all := append(append([]*Face{}, d.faces...), d.derived...)
	faces := make([][]byte, len(all))
	var fdesc []byte
	fspan := port.NewCells()
	for i, f := range all {
		faces[i] = f.Sfnt
		port.CellsPush(fspan, int32(len(fdesc)))
		port.CellsPush(fspan, int32(len(f.Descr)))
		fdesc = append(fdesc, f.Descr...)
	}
	return faces, fdesc, fspan
}

// deriveFaces makes the derived faces (D1299) the document's text asks for
// and the face table lacks: kin plans them (`tf-derive-plan`) from the same
// choices the text pass makes and writes each one (`vi-derive`); the host
// only appends. A plan that needs a face resolve left pending fills those
// first and plans again.
func (d *Document) deriveFaces(t []byte, rows, sizes *port.Cells) {
	for round := 0; round < 2; round++ {
		faces, fdesc, fspan := d.faceTable()
		wants := port.NewCells()
		n := textfaces.TfDerivePlan(d.Nodes, d.Attrs, d.Text, t, rows, sizes, d.cfg.RootFontSize,
			faces, fdesc, fspan, wants)
		if n < 0 {
			d.fillFaces()
			continue
		}
		for at := int32(0); at < port.CellsLen(wants); {
			base, k := port.CellsAt(wants, at), port.CellsAt(wants, at+1)
			key := port.NewCells()
			for i := int32(0); i < k; i++ {
				port.CellsPush(key, port.CellsAt(wants, at+2+i))
			}
			at += 2 + k
			b := d.faces[base]
			out := port.NewBytes()
			if faceinstance.ViDerive(b.Sfnt, base, key, out) == 1 {
				// kin wrote the derived program's prefix; its tables past
				// the prefix are the base's own bytes, appended here.
				d.derived = append(d.derived, &Face{Family: b.Family, Descr: b.Descr,
					Kind: b.Kind, UnitsPerEm: b.UnitsPerEm, Sfnt: append(out.V, b.Sfnt...)})
			}
		}
		return
	}
}

// Marshal writes the document as SPEC §9.1's bundle: one self-contained
// value that four targets can be handed and compared on.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) Marshal() string {
	// A BUNDLE IS SELF-CONTAINED (SPEC 9.1), so a face resolve left pending
	// travels with its bytes like every other (R1).
	d.fillFaces()
	var sb strings.Builder
	// THE ROWS ARE BUILT BEFORE THE HEADER, because the header states how
	// many sections follow and the images are not countable until they
	// have been deduplicated.
	imgs, imgAt := d.imageRows()
	sections := 4 + 5*(len(d.sheets)+len(d.inline)) +
		2*len(d.faces) + 2*len(imgs) + 1
	bundle.BnBegin(&sb, int32(sections))
	bundle.BnSection(&sb, bundle.ScNodes(), d.Nodes)
	bundle.BnSection(&sb, bundle.ScAttrs(), d.Attrs)
	bundle.BnSection(&sb, bundle.ScText(), d.Text)
	bundle.BnSection(&sb, bundle.ScStyle(), d.style)
	// EACH SHEET'S SECTIONS TOGETHER AND IN THIS ORDER, because they are told
	// apart by order and nothing else -- see `bundle`'s `section-at`.
	//
	// AND THE INLINE SHEETS AFTER THEM, in the order `sheetAt` reads them,
	// so that a style row's `vf-sheet` indexes the bundle the way it indexes
	// the engine. An attribute is not a stylesheet and `StyleSheets` still
	// does not answer one -- but the bundle is not the API, it is SPEC §9.1's
	// SELF-CONTAINED VALUE, and a `which` that indexes nothing is a bundle a
	// reader cannot resolve. `bb drivercascade` found it by panicking on six
	// cases the moment the engine started applying the attribute. D576.
	for _, s := range append(append([]*Sheet{}, d.sheets...), d.inline...) {
		src := port.NewCells()
		for _, by := range s.Src {
			port.CellsPush(src, int32(by))
		}
		bundle.BnSection(&sb, bundle.ScSource(), src)
		bundle.BnSection(&sb, bundle.ScToks(), s.Toks)
		bundle.BnSection(&sb, bundle.ScRules(), s.Rules)
		bundle.BnSection(&sb, bundle.ScDecls(), s.Decls)
		bundle.BnSection(&sb, bundle.ScSels(), s.Sels)
	}
	// AND EACH FACE'S TWO, together and in order for the same reason. What
	// the RULE said travels beside the bytes because neither half is in
	// the other: a font names itself in `name` and a page may declare it
	// under any family it likes, and the container is unwrapped by the
	// time the bytes are here.
	//
	// THE STRINGS TRAVEL AS TEXT AND NOT AS CODES, so there is no enum for
	// two languages to agree about -- a bundle that spelled "woff" as a
	// number would need that number written down in a third place.
	for _, f := range d.faces {
		bundle.BnSection(&sb, bundle.ScFace(), faceHead(f))
		fb := port.NewCells()
		for _, by := range f.Sfnt {
			port.CellsPush(fb, int32(by))
		}
		bundle.BnSection(&sb, bundle.ScFont(), fb)
	}
	// THE IMAGES ONCE EACH AND THE PLACES POINTING AT THEM, because SPEC
	// §5.3 rule 7 makes two elements at one URL ONE image -- a bundle that
	// inlined an image per place would hand each place its own copy and
	// quietly undo the rule the resolve phase exists to keep.
	for _, im := range imgs {
		bundle.BnSection(&sb, bundle.ScImage(), imageHead(im))
		ib := port.NewCells()
		for _, by := range im.Bytes {
			port.CellsPush(ib, int32(by))
		}
		bundle.BnSection(&sb, bundle.ScImagebytes(), ib)
	}
	bundle.BnSection(&sb, bundle.ScImageat(), imgAt)
	return sb.String()
}

// imageRows is every distinct Image the resolve phase reached, and the
// places that name them as rows of six cells: which kind of place, the
// element, the property and index for a value, the image, the density.
//
// DISTINCT BY POINTER AND NOT BY URL, because the pointer is what rule 7
// actually made equal -- two places share an Image or they do not, and the
// URL that produced it is not kept on the Image to be compared.
func (d *Document) imageRows() ([]*Image, *port.Cells) {
	var imgs []*Image
	idx := map[*Image]int32{}
	want := func(im *Image) int32 {
		if im == nil {
			return -1
		}
		if i, seen := idx[im]; seen {
			return i
		}
		i := int32(len(imgs))
		idx[im] = i
		imgs = append(imgs, im)
		return i
	}
	at := port.NewCells()
	row := func(kind, el, prop, n, im, dens int32) {
		for _, v := range []int32{kind, el, prop, n, im, dens} {
			port.CellsPush(at, v)
		}
	}
	// IN A SETTLED ORDER, because a map is not one and a bundle that
	// changed between two marshals of one document would fail the round
	// trip for a reason that had nothing to do with images.
	for _, el := range sortedKeys(d.images) {
		row(0, el, 0, 0, want(d.images[el]), d.imgDensity[el])
	}
	// AND A PSEUDO-ELEMENT'S VALUE IS ANOTHER KIND OF PLACE, which is what the
	// first cell has always said: 0 is an `<img>` element, 1 is a value of the
	// element's own, and `2 + code` is a value of one of its pseudo-elements
	// (D778). One number space, several kinds of thing -- the same trick
	// `sheetAt` plays with a candidate's `which` -- and the row stays six cells,
	// so a reader that knows the kinds needs no new arithmetic.
	for _, k := range sortedImgKeys(d.cssImages) {
		kind := int32(1)
		if k.pseudo != 0 {
			kind = 2 + k.pseudo
		}
		row(kind, k.el, k.prop, k.n, want(d.cssImages[k]), d.cssDensity[k])
	}
	return imgs, at
}

func sortedKeys(m map[int32]*Image) []int32 {
	out := make([]int32, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func sortedImgKeys(m map[imgKey]*Image) []imgKey {
	out := make([]imgKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.el != b.el {
			return a.el < b.el
		}
		if a.prop != b.prop {
			return a.prop < b.prop
		}
		if a.n != b.n {
			return a.n < b.n
		}
		return a.pseudo < b.pseudo
	})
	return out
}

// imageHead is what was read out of an image: its intrinsic size and its
// kind. Carried rather than re-derived -- see `sc-image`.
func imageHead(im *Image) *port.Cells {
	c := port.NewCells()
	resolveplan.RpImageHead(im.Info, []byte(im.Kind), c)
	return c
}
func imageFromHead(c *port.Cells) *Image {
	info, kind := port.NewCells(), port.NewBytes()
	if resolveplan.RpImageUnhead(c, info, kind) == 0 {
		return nil
	}
	return &Image{Info: info, Width: port.CellsAt(info, 0), Height: port.CellsAt(info, 1), Kind: string(kind.V)}
}

// faceHead is a face's family and container as one arena: each string a
// length and then its bytes, so the section describes itself.
func faceHead(f *Face) *port.Cells {
	c := port.NewCells()
	for _, s := range []string{f.Family, f.Kind} {
		port.CellsPush(c, int32(len(s)))
		for _, by := range []byte(s) {
			port.CellsPush(c, int32(by))
		}
	}
	port.CellsPush(c, f.UnitsPerEm)
	// AND ITS DESCRIPTORS AFTER (D898), last so a bundle written before
	// them still reads: a head that ends at the em square is a face whose
	// descriptors are its family alone.
	port.CellsPush(c, int32(len(f.Descr)))
	for _, by := range []byte(f.Descr) {
		port.CellsPush(c, int32(by))
	}
	return c
}

// faceFromHead reads one back, or nil if the section is not one.
func faceFromHead(c *port.Cells) *Face {
	var out [2]string
	at := int32(0)
	for k := 0; k < 2; k++ {
		if at >= port.CellsLen(c) {
			return nil
		}
		n := port.CellsAt(c, at)
		at++
		if n < 0 || at+n > port.CellsLen(c) {
			return nil
		}
		b := make([]byte, 0, n)
		for i := int32(0); i < n; i++ {
			b = append(b, byte(port.CellsAt(c, at+i)))
		}
		at += n
		out[k] = string(b)
	}
	if at >= port.CellsLen(c) {
		return nil
	}
	f := &Face{Family: out[0], Kind: out[1],
		UnitsPerEm: port.CellsAt(c, at), Descr: out[0]}
	at++
	if at < port.CellsLen(c) {
		n := port.CellsAt(c, at)
		at++
		if n < 0 || at+n > port.CellsLen(c) {
			return nil
		}
		b := make([]byte, 0, n)
		for i := int32(0); i < n; i++ {
			b = append(b, byte(port.CellsAt(c, at+i)))
		}
		f.Descr = string(b)
	}
	return f
}

// Unmarshal reads one back. The arenas are restored exactly; what a host port
// owns is re-derived, which is SPEC §5's line and is why there is nothing
// here to re-derive yet.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func Unmarshal(text string) (doc *Document, err error) {
	defer recovered(&err)
	in := port.NewCells()
	for _, f := range strings.Fields(text) {
		v, err := strconv.Atoi(f)
		if err != nil {
			return nil, errBadBundle
		}
		port.CellsPush(in, int32(v))
	}
	if bundle.BnOk(in) != 1 {
		return nil, errBadBundle
	}
	d := &Document{
		Nodes: port.NewCells(), Attrs: port.NewCells(),
		Text: port.NewCells(), SlotOf: port.NewCells(),
		style: port.NewCells(), styleIndex: port.NewCells(),
		cnames: port.NewCells(),
		ctext:  port.NewCells(), cfg: newEngine(nil).cfg, vp: port.NewCells(),
		lys: map[int32]*port.Cells{}, lyText: map[int32]*port.Cells{},
		pstyle: map[int32]*port.Cells{},
		ords:   map[int32]*port.Cells{},
		images: map[int32]*Image{}, imgByURL: map[string]*Image{},
		imgDensity: map[int32]int32{},
		cssImages:  map[imgKey]*Image{},
		cssDensity: map[imgKey]int32{},
		faceByURL:  map[string]*Face{},
	}
	bundle.BnLoad(d.Nodes, in, bundle.ScNodes(), 0)
	bundle.BnLoad(d.Attrs, in, bundle.ScAttrs(), 0)
	bundle.BnLoad(d.Text, in, bundle.ScText(), 0)
	bundle.BnLoad(d.style, in, bundle.ScStyle(), 0)
	computed.SvIndex(d.style, d.styleIndex)
	for n := int32(0); n < bundle.BnCount(in, bundle.ScSource()); n++ {
		s := &Sheet{
			Rules: port.NewCells(), Decls: port.NewCells(),
			Sels: port.NewCells(), Toks: port.NewCells(),
			Owner: port.NewCells(), Applies: port.NewCells(),
		}
		src := port.NewCells()
		bundle.BnLoad(src, in, bundle.ScSource(), n)
		for i := int32(0); i < port.CellsLen(src); i++ {
			s.Src = append(s.Src, byte(port.CellsAt(src, i)))
		}
		bundle.BnLoad(s.Toks, in, bundle.ScToks(), n)
		bundle.BnLoad(s.Rules, in, bundle.ScRules(), n)
		bundle.BnLoad(s.Decls, in, bundle.ScDecls(), n)
		bundle.BnLoad(s.Sels, in, bundle.ScSels(), n)
		d.sheets = append(d.sheets, s)
	}
	// AND EVERY DECLARATION'S TEXT, which is what `nome.substitute` reads for
	// a computed value: a bundle is not cascaded again, so its sheets are
	// handed in for their facts alone (D1106).
	for i := range d.cw {
		d.cw[i] = port.NewCells()
	}
	d.cdt = port.NewBytes()
	cascadeloop.CwTextsBegin(d.cdt, d.cw[3], d.cw[4])
	for _, s := range d.sheets {
		cascadeloop.CwSheetTexts(d.cdt, d.cw[3], d.cw[4], s.Decls, s.Src, s.Toks)
	}
	// THE FACES ARE RESTORED RATHER THAN RE-DERIVED, which is SPEC §5's
	// line read the other way: re-deriving one would mean FETCHING its
	// `src` again, and the whole point of carrying the bytes is that the
	// machine reading the bundle may not be able to.
	for n := int32(0); n < bundle.BnCount(in, bundle.ScFace()); n++ {
		head := port.NewCells()
		bundle.BnLoad(head, in, bundle.ScFace(), n)
		f := faceFromHead(head)
		if f == nil {
			return nil, errBadBundle
		}
		fb := port.NewCells()
		bundle.BnLoad(fb, in, bundle.ScFont(), n)
		for i := int32(0); i < port.CellsLen(fb); i++ {
			f.Sfnt = append(f.Sfnt, byte(port.CellsAt(fb, i)))
		}
		d.faces = append(d.faces, f)
	}
	// AND THE IMAGES, sharing restored: every place that pointed at one
	// image before the round trip points at ONE image after it, which is
	// SPEC §5.3 rule 7 surviving the bundle rather than being re-derived
	// by a second fetch that a self-contained document cannot make.
	var imgs []*Image
	for n := int32(0); n < bundle.BnCount(in, bundle.ScImage()); n++ {
		head := port.NewCells()
		bundle.BnLoad(head, in, bundle.ScImage(), n)
		im := imageFromHead(head)
		if im == nil {
			return nil, errBadBundle
		}
		ib := port.NewCells()
		bundle.BnLoad(ib, in, bundle.ScImagebytes(), n)
		for i := int32(0); i < port.CellsLen(ib); i++ {
			im.Bytes = append(im.Bytes, byte(port.CellsAt(ib, i)))
		}
		imgs = append(imgs, im)
	}
	at := port.NewCells()
	bundle.BnLoad(at, in, bundle.ScImageat(), 0)
	if port.CellsLen(at)%6 != 0 {
		return nil, errBadBundle
	}
	for i := int32(0); i < port.CellsLen(at); i += 6 {
		which := port.CellsAt(at, i)
		el, prop, n := port.CellsAt(at, i+1), port.CellsAt(at, i+2),
			port.CellsAt(at, i+3)
		ix, dens := port.CellsAt(at, i+4), port.CellsAt(at, i+5)
		var im *Image
		if ix >= 0 {
			if int(ix) >= len(imgs) {
				return nil, errBadBundle
			}
			im = imgs[ix]
		}
		if which == 0 {
			d.images[el] = im
			d.imgDensity[el] = dens
			continue
		}
		// AND `2 + code` IS A PSEUDO-ELEMENT'S VALUE (D778), which is what
		// makes a bundle carry an image a `::before` named: the kind cell is
		// the place, and a reader that took every non-zero kind for the
		// element's own would file it under the element and hand the
		// `::before` nothing.
		pseudo := int32(0)
		if which >= 2 {
			pseudo = which - 2
		}
		k := imgKey{el: el, prop: prop, n: n, pseudo: pseudo}
		d.cssImages[k] = im
		d.cssDensity[k] = dens
	}
	return d, nil
}

type bundleError string

func (e bundleError) Error() string { return string(e) }

const errBadBundle = bundleError("not a nome bundle this build can read")

// Attr answers an attribute of an element, or "".
//
// ON THE DOCUMENT AS WELL AS THE CONTEXT, because an embedder that has a
// `Document` has no other way to read one -- and every other accessor here
// exists for the same reason: an arena index is not a usable answer on its
// own.
func (d *Document) Attr(el int32, name string) string {
	for a := dom.NodeAt(d.Nodes, el, dom.NfAttrs()); a >= 0; a = dom.AttrAt(d.Attrs, a, dom.AfNext()) {
		if d.text(dom.AttrAt(d.Attrs, a, dom.AfName()),
			dom.AttrAt(d.Attrs, a, dom.AfNameSpan())) == name {
			return d.text(dom.AttrAt(d.Attrs, a, dom.AfValue()),
				dom.AttrAt(d.Attrs, a, dom.AfValueSpan()))
		}
	}
	return ""
}

// HasAttr is whether the element carries the attribute AT ALL, which is a
// different question from what its value is.
//
// HTML'S BOOLEAN ATTRIBUTES ARE WHY THIS IS NOT `Attr(el, n) != ""`.
// `<audio controls>` has a `controls` whose value is the empty string, and Attr
// cannot tell that from an `<audio>` carrying no `controls` at all -- so HTML
// 15.4.1's "when it is exposing a user interface" was a question NO HOST COULD
// ANSWER, and the roadmap recorded the gap as `alt` not being exposed when what
// was missing was presence.
func (d *Document) HasAttr(el int32, name string) bool {
	for a := dom.NodeAt(d.Nodes, el, dom.NfAttrs()); a >= 0; a = dom.AttrAt(d.Attrs, a, dom.AfNext()) {
		if d.text(dom.AttrAt(d.Attrs, a, dom.AfName()),
			dom.AttrAt(d.Attrs, a, dom.AfNameSpan())) == name {
			return true
		}
	}
	return false
}

// TagName is an element's name, lowercased as the parser interned it.
func (d *Document) TagName(el int32) string {
	return d.text(dom.NodeAt(d.Nodes, el, dom.NfStart()),
		dom.NodeAt(d.Nodes, el, dom.NfSpan()))
}

// ShadowText is the text of an element's shadow root, flattened.
// ShadowRoot is the element's shadow root node, or -1 for an element with none.
//
// WORTH EXPOSING BECAUSE "NO SHADOW ROOT" AND "AN EMPTY ONE" ARE DIFFERENT
// DOCUMENTS and ShadowText cannot tell them apart: both answer "". SPEC §2.0.1
// makes the difference visible -- an expander that DECLINES a shadow root lets
// the element's light children render, and one that answers an empty shadow root
// replaces them with nothing -- so a host that could not be asked which had
// happened could not state the rule. A mutation that set `xa-shadow` for every
// answer survived P7.4's driver arm until this existed. D801.
func (d *Document) ShadowRoot(el int32) int32 {
	return dom.NodeAt(d.Nodes, el, dom.NfShadow())
}

func (d *Document) ShadowText(el int32) string {
	sh := dom.NodeAt(d.Nodes, el, dom.NfShadow())
	if sh < 0 {
		return ""
	}
	return d.textUnder(sh)
}

// ChildText is the text of an element's light children, flattened.
func (d *Document) ChildText(el int32) string { return d.textUnder(el) }

func (d *Document) textUnder(n int32) string {
	var sb strings.Builder
	var walk func(int32)
	walk = func(x int32) {
		if dom.NodeAt(d.Nodes, x, dom.NfKind()) == dom.NkText() {
			sb.WriteString(d.text(dom.NodeAt(d.Nodes, x, dom.NfStart()),
				dom.NodeAt(d.Nodes, x, dom.NfSpan())))
		}
		for c := dom.FirstChild(d.Nodes, x); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
			walk(c)
		}
	}
	for c := dom.FirstChild(d.Nodes, n); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
		walk(c)
	}
	return sb.String()
}

// RegistryComment is what the document records about the registry it was
// expanded under, or "" for one that records nothing.
//
// WORTH EXPOSING because it is the whole of SPEC §2.0.1's staleness rule from
// the embedder's side: a document carrying this can be re-expanded by a
// different engine and told apart from one that cannot.
func (d *Document) RegistryComment() string {
	rc := annot.FirstRegistry(d.Nodes, d.Text, d.Root)
	if rc < 0 {
		return ""
	}
	return d.text(annot.CommentAt(d.Nodes, rc), annot.CommentLen(d.Nodes, rc))
}

// Expanded says what the document records about THIS element's expansion:
// 0 for no annotation, 1 for annotated with no payload, 2 for annotated with
// one. WHY THREE AND NOT TWO: SPEC §2.0.1 makes an expander that recorded
// NOTHING and one that recorded the EMPTY STRING different facts, and a
// length cannot carry the difference because both are nought characters long.
// `annot.HasPayload` reads it off the SPAN, where the separating space lives.
//
// ADDED FOR P7.4's DRIVER ARM, and the reason is worth keeping: the payload an
// expander writes was invisible to every embedder in every host. The record is
// a COMMENT node and not an attribute, so an arm that read
// `Attr(el, "nome:expanded")` got "" for every element of every case and could
// not have failed.
func (d *Document) Expanded(el int32) int32 {
	a := annot.ExpandedAt(d.Nodes, d.Text, el)
	if a < 0 {
		return 0
	}
	if annot.HasPayload(annot.CommentLen(d.Nodes, a)) == 0 {
		return 1
	}
	return 2
}

// ExpandedState is the payload the element's `nome:expanded` annotation
// carries, or "" for an element with no annotation OR one whose annotation has
// no payload. Use Expanded to tell those apart.
func (d *Document) ExpandedState(el int32) string {
	a := annot.ExpandedAt(d.Nodes, d.Text, el)
	if a < 0 {
		return ""
	}
	at := annot.CommentAt(d.Nodes, a)
	span := annot.CommentLen(d.Nodes, a)
	return d.text(annot.PayloadAt(d.Text, at, span), annot.PayloadLen(span))
}

// ChildTextOf is a node's own text, for a text node. Exposed because a box
// tree's leaves are text nodes and an arena index is not a usable answer.
func (d *Document) ChildTextOf(n int32) string {
	return d.text(dom.NodeAt(d.Nodes, n, dom.NfStart()),
		dom.NodeAt(d.Nodes, n, dom.NfSpan()))
}

// ---------------------------------------------------------- the projection

// Medium is what a `Document` is projected ONTO -- SPEC 8: "`Document`,
// `Projection` and the medium are values."
//
// FIVE NUMBERS, AND THEY ARE THE DEFAULT PAGE (D959): a caller says how wide a
// page is and how tall the first and later pages are, and the document's `@page`
// rules are applied over that -- `size` replaces it and the margins place the
// page area inside it (SPEC 2.2). What that does not change is what a round
// means, because `rd-run` has taken exactly these five since D680.
type Medium struct {
	Inline    int32 // available inline size, in LayoutUnits
	FirstRoom int32 // block room on the first page
	NextRoom  int32 // and on every page after it
	Mode      int32 // nome.wm's writing mode
	Dir       int32 // and its direction
	// B25 (D1399): Mode and Dir both 0 (horizontal-tb, ltr) mean "the
	// document's": the page takes the root's used writing mode and direction
	// (css-writing-modes-4 8), its box turned so the physical page is the
	// same. Any other mode or direction is an embedder override.
	// AND THE MODE HERE IS THE PAGE'S, not an element's -- `wm-of` holds each
	// element's and that is what sizes a box. A mutation that drops this one on
	// the floor survives every row, because a `Projection` carries PAGES and the
	// medium's mode decides fragment GEOMETRY: the x and y a fragment landed at,
	// which nothing can yet ask for. That is a statement about what a
	// `Projection` holds rather than about the mode being unused, and it is the
	// first thing a fragment rectangle would make observable.
}

// Projection is what a medium makes of a `Document` -- SPEC 8's second value, and
// SPEC 2.2's stage 2.
//
// IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC 2.2.1's vector: the page
// of every box in box order, -1 for a box that produced no fragment. That is the
// whole of what a round answers and the whole of what two rounds are compared on,
// so it is the whole of what a `Projection` has to carry to be replayable.
// Projection retains kin arenas; svg contains resolved SVG variants from stage 2.
type Projection struct {
	svg       *port.Cells
	state     *port.Cells
	boxes     int32
	pages     int32
	rounds    int32
	settled   bool
	frags     *port.Cells
	placed    *port.Cells
	windows   *port.Cells
	mode      int32
	texts     *port.Cells
	runs      *port.Cells
	uni       *port.Cells
	inline    int32
	firstRoom int32
	nextRoom  int32
	geo       *port.Cells
	prog      int32
	medium    Medium

	// The text pass's cache over the whole projection (CP P6c, R2):
	// paragraphs broken afresh and paragraphs replayed. Diagnostics only.
	textBroken, textReplayed int32
	layoutLaid               int32
	layoutReused             int32
	bandPins                 int32
	bandRelaxed              int32
	sliced                   int32
	// missing and missingText are the missing-glyph warning (D1299).
	missing     int32
	missingText string
	// missingWants is the same characters as a pack request reads them,
	// each CJK one with its content language's region (D1473).
	missingWants string
	// missingHyphenation is the missing-dictionary warning (B15).
	missingHyphenation string
	// missingSegmentation is the same warning for word lists (B14/B15).
	missingSegmentation string
	// princeCompat is the Prince compatibility warning (B26).
	princeCompat string
}

// pageGeo is one cell of the geometry row a page reads: the first page's, else
// a left or a right page's by §3.3's parity.
func (p *Projection) pageGeo(page, field int32) int32 {
	return emitloop.EpPageGeo(p.geo, p.prog, page, field)
}

// BoxWidth and BoxHeight are a page's page box -- its `/MediaBox` -- and
// AreaLeft and AreaTop where the page area sits in it. With no `@page` the box
// is the area and both offsets are nought.
func (p *Projection) BoxWidth(page int32) int32 {
	return p.pageGeo(page, pagectx.PcxGeoBoxWidth())
}
func (p *Projection) BoxHeight(page int32) int32 {
	return p.pageGeo(page, pagectx.PcxGeoBoxHeight())
}
func (p *Projection) AreaLeft(page int32) int32 {
	return p.pageGeo(page, pagectx.PcxGeoAreaLeft())
}
func (p *Projection) AreaTop(page int32) int32 {
	return p.pageGeo(page, pagectx.PcxGeoAreaTop())
}

// PageWidth and PageHeight read each accepted page's logical area dimensions.
func (p *Projection) PageWidth(page int32) int32 {
	return emitloop.EpPageInline(p.geo, p.prog, page, p.mode, p.inline)
}
func (p *Projection) PageHeight(page int32) int32 {
	return emitloop.EpPageRoom(p.geo, p.prog, page, p.mode, p.firstRoom, p.nextRoom)
}

// Boxes is how many boxes the state covers.
func (p *Projection) Boxes() int32 { return p.boxes }

// Pages is how many pages the document occupies.
func (p *Projection) Pages() int32 { return p.pages }

// Rounds is how many rounds the loop ran. TWO IS THE FLOOR, not one: settling is
// a cycle of length one, so it takes two states to see it.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (p *Projection) Rounds() int32 { return p.rounds }

// Settled is whether the loop ended by settling rather than by cycling. A cycling
// loop has an answer too -- the tie-break picks it -- and the difference is that
// the document is AMBIGUOUS rather than runaway.
func (p *Projection) Settled() bool { return p.settled }

// TextCache is what the text pass's cache did over the projection: how many
// paragraphs were broken afresh and how many replayed (CP P6c, D1071). A
// diagnostic the engine gate holds to an operation count, since no wall-time
// gate sees a pass that stops replaying (R2, D1285).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (p *Projection) TextCache() (broken, replayed int32) {
	return p.textBroken, p.textReplayed
}

// LayoutWork reports page layouts and reuses for projections that support
// reuse at forced breaks.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (p *Projection) LayoutWork() (laid, reused int32) {
	return p.layoutLaid, p.layoutReused
}

// BandPins is how many paragraphs the band loop ended with pinned (D1069's
// cycle-breaker, SPEC 2.2.1): D1676's engine row holds it to a small
// fraction of a float document's paragraphs.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (p *Projection) BandPins() int32 { return p.bandPins }

// BandRelaxed is how many times the page-local fit dropped a paragraph's
// `orphans` and `widows` (css-break-3 4.4) where it came back to rows it was
// broken with, before pinning it (D1764): with BandPins, the cycle-breaker's
// reach, which D1676's engine row holds to a fraction of the paragraphs.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (p *Projection) BandRelaxed() int32 { return p.bandRelaxed }

// Sliced is how many fragments a page shows only part of (B1, D1296): content
// no rule could break -- an image, an `overflow: hidden` box, a row whose
// items cannot split -- that was taller than its page and was cut across pages
// (css-break-3 4.4) rather than dropped. Nought when nothing was. A diagnostic:
// a document that slices is printing content in pieces a reader may not expect.
func (p *Projection) Sliced() int32 {
	return p.sliced
}

// MissingGlyphs is how many distinct characters no face could draw (D1299),
// the missing-glyph warning: each was drawn as a visible `.notdef`
// (css-fonts-4's last resort) and lost from the reading, so a document in a
// script the configured fonts lack (CJK, Arabic, Devanagari) says so instead
// of printing blank. Nought when every character had a face. At most 256 are
// counted; MissingGlyphText says when there were more.
func (p *Projection) MissingGlyphs() int32 {
	return p.missing
}

// MissingHyphenation is the missing-dictionary warning (B15): the `lang`
// tags whose text asks `hyphens: auto` and that neither a registered
// (`Config.Hyphenation`) nor a built-in dictionary answers, e.g. `pl, cy`, in
// document order; that text breaks only where the document says (`&shy;`).
// "" when every such language had a dictionary. nome never fetches one.
func (p *Projection) MissingHyphenation() string {
	return p.missingHyphenation
}

// MissingSegmentation is the missing-word-list warning (B14/B15): the
// languages whose script the document's text has a run of -- `lo` Lao, `km`
// Khmer, `my` Myanmar -- that no registered segmentation dictionary
// (`Config.Segmentation`, or a pack's) answers, e.g. `lo, km`, in the order
// the text first has them; that text breaks only where UAX #14 or
// `overflow-wrap` lets it. Thai's is built in. "" when nothing is missing.
func (p *Projection) MissingSegmentation() string {
	return p.missingSegmentation
}

// PrinceCompat is the Prince compatibility warning (B26, SPEC 12.4): with
// the `prince-compat` setting on, each Prince name the document's sheets use
// that nome does not map exactly -- one that differs, is refused (SPEC 12.3)
// or is unsupported -- once, in the order first met, a line each: the name,
// its class, nome's nearest name and the mapping table's note
// (docs/prince-compat.md). "" when there is none, and always with the
// setting off.
func (p *Projection) PrinceCompat() string {
	return p.princeCompat
}

// MissingGlyphText is the same warning in words, for a log: each character
// or run of them and the `font-family` list its elements tried, e.g.
// `U+4E2D U+6587 (font-family: Inter, sans-serif)`. "" when none.
func (p *Projection) MissingGlyphText() string {
	return p.missingText
}

// DisplayList is one page's backgrounds as `nome.displaylist`'s tape, in paint
// order, and answers how many commands it wrote.
//
// THIS IS THE JOIN SPEC 2.3 CALLS `the backend contract`, and it is the first
// thing in this engine that takes a document and answers DRAWING COMMANDS. Three
// halves meet: `pa-order` says what is painted first and knows nothing about
// pages, `rd-placements` says where every fragment landed and knows nothing about
// what is painted first, and the cascade says what colour -- which no kin module
// may ask (D208), so the host brings it.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (p *Projection) DisplayList(e *Engine, d *Document, page int32,
	tape *port.Cells) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	return p.displayListWith(p.paintInputs(e, d, 0), page, tape)
}

// paintInputs is what every page's display list reads and no page changes:
// the paint order, the background, border, radius, image and lattice arenas,
// and `db-index`'s lists over them (D1060). They are the WHOLE DOCUMENT's, so
// building them once a page made emission O(pages x boxes) -- `Emit` builds
// them once and hands them to every page.
type paintInputs struct {
	steps, colours, borders, radii, images, lattice, index, tags, plan *port.Cells
	// bgCount is how many background pictures the document's boxes have
	// (`pf-bg-pictures`): the page images' ids follow them (B23).
	bgCount int32
}

func (p *Projection) paintInputs(e *Engine, d *Document, filePages int32) *paintInputs {
	e.media(d, p.medium)
	projloop.PjUseViewport(d.vp, p.geo, p.mode)
	d.BoxTree(e)
	t, r, sz, l := d.lens()
	bgx, bgl, bgn := d.layerTables()
	faces, fdesc, fspan := d.faceTable()
	in := &paintInputs{port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), paintfill.PfBgPictures(d.boxes, bgx, bgn, port.NewCells())}
	emitloop.EpTablePaintInputs(d.boxes, d.boxKids, d.Nodes, t, r, sz, l,
		d.imageTable(), bgx, bgl, p.placed, p.texts, in.steps, in.colours,
		in.borders, in.radii, in.images, in.lattice, in.index,
		d.cfg.RootFontSize, d.cfg.ViewportWidth, d.cfg.ViewportHeight, d.vp,
		d.Attrs, d.Text, in.tags, p.frags, faces, fdesc, fspan, d.filterAssets(), filePages, in.plan)
	return in
}

// profileTable is the document's `@color-profile` table (D1405), never nil.
func (d *Document) profileTable() *port.Cells {
	if d.profiles == nil {
		return port.NewCells()
	}
	return d.profiles
}

// filterAssets is the inline SVGs' assets an HTML element's url() filter may
// draw a fetched feImage raster from (D1432), only when some feImage names
// one; in element order.
func (d *Document) filterAssets() [][]byte {
	if htmlfilter.HlWantsAssets(d.Nodes, d.Attrs, d.Text) == 0 {
		return nil
	}
	var els []int32
	for el, im := range d.images {
		if im != nil && im.Kind == "svg" {
			els = append(els, el)
		}
	}
	sort.Slice(els, func(i, j int) bool { return els[i] < els[j] })
	var assets [][]byte
	for _, el := range els {
		v := port.NewBytes()
		resolveplan.RpVector(d.images[el].Info, v)
		if len(v.V) > 0 {
			assets = append(assets, v.V)
		}
	}
	return assets
}

// displayListWith is one page's display list over inputs built once.
func (p *Projection) displayListWith(in *paintInputs, page int32,
	tape *port.Cells) int32 {
	// TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps: the
	// quadrilateral `bd-side` answers, and the path that carries a ring count
	// ahead of it. Cells only push, so the header cannot be put in front of
	// points that are already there.
	path, quad := port.NewCells(), port.NewCells()
	n := emitloop.EpTaggedPageTape(in.steps, p.placed, p.windows, p.frags, in.colours,
		in.borders, in.radii, p.texts, p.runs, in.images, in.lattice, page,
		p.mode, path, quad, tape, in.index, p.geo, in.tags)
	// B23: AND THE PAGE'S OWN BACKGROUND IMAGES, which emission adds where
	// their pictures are numbered: after the document's background pictures.
	return n + emitloop.EpPageBgImages(p.geo, page, tape, in.bgCount)
}

// PageOf is the page a box's first fragment landed on, or -1 for a box that
// produced none. A box appearing or disappearing IS a change of state (SPEC
// 2.2.1), so -1 is a value in the vector like any other.
func (p *Projection) PageOf(box int32) int32 {
	if box < 0 || box >= p.boxes {
		return -1
	}
	return port.CellsAt(p.state, box)
}

// shapePictures is `pj-float-shapes`' `skeys` and `spics` (D1413): each
// element's fetched `shape-outside` picture as emission binds pictures --
// its kind, bytes and vector source -- in element order. Kin decodes it.
func (d *Document) shapePictures() (*port.Cells, [][]byte) {
	keys := port.NewCells()
	var pics [][]byte
	prop := projloop.PjShapeProp()
	for _, k := range sortedImgKeys(d.cssImages) {
		im := d.cssImages[k]
		if k.prop != prop || k.n != 0 || k.pseudo != 0 || im == nil {
			continue
		}
		vector := port.NewBytes()
		resolveplan.RpVector(im.Info, vector)
		port.CellsPush(keys, k.el)
		pics = append(pics, []byte(im.Kind), im.Bytes, vector.V)
	}
	return keys, pics
}

// Emit is SPEC §8's `emit(projection) → bytes`: a projection as a PDF file.
//
// Emission is kin's (HK.4); hosts bind the requested picture bytes and tables.
func (d *Document) emissionPictures(e *Engine, geo *port.Cells) ([][]byte, int32) {
	t, r := d.used()
	bgx, _, bgn := d.layerTables()
	keys := port.NewCells()
	bgBase := emitfile.EfPictureKeys(d.boxes, d.Nodes, t, r, d.imageTable(), d.pgen, bgx, bgn, geo, keys)
	var pictures [][]byte
	for i := int32(0); i < port.CellsLen(keys); i += 3 {
		el, prop, n := port.CellsAt(keys, i), port.CellsAt(keys, i+1), port.CellsAt(keys, i+2)
		im := d.images[el]
		if prop >= 0 {
			im = d.cssImages[imgKey{el, prop, n, 0}]
		}
		if im == nil {
			pictures = append(pictures, nil, nil, nil)
		} else {
			vector := port.NewBytes()
			resolveplan.RpVector(im.Info, vector)
			pictures = append(pictures, []byte(im.Kind), im.Bytes, vector.V)
		}
	}
	return pictures, bgBase
}

// requireResolved is D1494's rule for the staged API: Resolve is what prepares
// a document's pictures (`d.images`), so a document never resolved emits none of
// its img, inline svg or object pictures -- silently, or, under PDF/UA, as a
// Figure refusal that says the svg has no alternative when it has one.
// Engine.Render always resolves; a caller that skipped Resolve is told, by name,
// instead. A document with no such element emits unresolved as before (CSS
// images are prepared by the same pass but are not counted here).
func (d *Document) requireResolved() {
	if d.resolved {
		return
	}
	// D1565: kin's count of the elements the resolve phase prepares a picture
	// for (`rs-picture-elements`), an embed, a video poster and an image input
	// among them.
	n := int(resolveloop.RsPictureElements(d.Nodes, d.Attrs, d.Text))
	if n > 0 {
		panic("resolve-required: this document was never resolved, so its " + strconv.Itoa(n) + " picture elements (img, svg, and an object, embed, video poster or image input naming one) are not prepared and the PDF would leave them out: call Resolve on the document before Project and Emit")
	}
}

// Emit is stage 3, the file. A refusal, a breach or a bug is the error,
// never a panic (D1484).
func (e *Engine) Emit(p *Projection, d *Document) (pdf []byte, err error) {
	defer recovered(&err)
	return e.emit(p, d), nil
}

// emit is emitTo into a buffer (BG1a): the bytes path is the writer path. A
// file kin refused answers no bytes, as it always did.
func (e *Engine) emit(p *Projection, d *Document) []byte {
	var b bytes.Buffer
	if e.emitTo(p, d, &b, false) < 0 || b.Len() == 0 {
		return []byte{}
	}
	return b.Bytes()
}

// emitStage runs kin's emission with `sink` installed and answers kin's
// answer: the file is in the sink, never left in `out`.
func (e *Engine) emitStage(p *Projection, d *Document, sink *streamSink) int32 {
	paint := p.paintInputs(e, d, p.Pages())
	t, r := d.used()
	d.requireResolved()
	pictures, bgBase := d.emissionPictures(e, p.geo)
	faces, _, _ := d.faceTable()
	out := port.NewCells()
	rasterBudget := port.NewCells()
	limits.LkBudgetCopy(d.limitBudget(), rasterBudget)
	job := e.cfg.job
	if job == nil {
		job = port.NewCells()
	}
	if d.profiles != nil && port.CellsLen(d.profiles) > 0 {
		// D1405: the document's profiles ride in its own copy of the job.
		own := port.NewCells()
		pdfjob.JbWithProfiles(job, d.profiles, own)
		job = own
	}
	if w := d.gens; w != nil && w.window != nil {
		// D1884: ONE DRAW A RENDER. The windows' file is one file, so its
		// keys and identifier come from one draw of the entropy port, made
		// by the first write window and kept for the rest.
		if w.window.job == nil {
			w.window.job = e.cfg.withEntropy(job)
		}
		job = w.window.job
	} else {
		job = e.cfg.withEntropy(job)
	}
	spill, closeSpill := e.openSpill()
	defer closeSpill()
	emission := &port.Emission{Sink: sink.put, Spill: spill}
	if w := d.gens; w != nil && w.window != nil {
		// D1914: a windowed render's held pages are the render's, kept across
		// its windows' emissions; on the embedder's spill when it gave one
		// (D1915), opened at the first held page.
		if w.window.heldStore == nil {
			var open func() (port.SpillStore, error)
			if e.cfg.spill != nil {
				open = func() (port.SpillStore, error) {
					s, err := e.cfg.spill()
					if err == nil && s == nil {
						err = io.ErrClosedPipe
					}
					return s, err
				}
			}
			w.window.heldStore = port.NewHeldStore(open)
		}
		emission.Held = w.window.heldStore
	}
	restore := port.InstallEmission(emission)
	defer restore()
	if d.lazyMarks != nil && d.blockMarks != nil && (d.PendingFaces() == 0 ||
		emitfile.EfSvgRequest(d.imageTable(), d.cssImageTable()) == 0) {
		// THE CUT (BG2b-4a, D1695): every held host's records given back from
		// the arenas emission does not read. Only when this attempt is the
		// last: no face is pending, or nothing emission draws can ask for one
		// (an SVG picture's text is the one place it lays text out).
		sizes := d.utSizes
		if port.CellsLen(paint.plan) > 0 {
			sizes = port.NewCells() // Window rows still read the font sizes.
		}
		freed := lazyorder.LzCutDead(d.blockMarks, d.style, d.styleIndex,
			d.disp, d.cw[6], d.SlotOf, sizes)
		if cutProbe != nil {
			cutProbe(d, freed)
		}
	}
	var ctl, pcarry, wmarks, wmbytes, wlinks, wlbytes, wplain, wfwd, wfids port.Cells
	var arenas [9]port.Cells
	st, pdf := &ctl, &arenas
	carry, marks, mbytes := &pcarry, &wmarks, &wmbytes
	links, lbytes, plain := &wlinks, &wlbytes, &wplain
	fwd, fids := &wfwd, &wfids
	windowed := d.gens != nil && d.gens.window != nil
	if windowed {
		// D1884: and the held file's prefix, which kin leaves in `out`
		// after a window that is not the last when the file is held.
		st, pdf, out = &d.gens.window.st, &d.gens.window.pdf, &d.gens.window.held
		// D1899, D1900: EW5's carried strings and its bookmark records.
		carry, marks, mbytes = &d.gens.window.carry, &d.gens.window.marks, &d.gens.window.mbytes
		// D1906, D1907: every windowed render's links and destinations.
		links, lbytes = &d.gens.window.links, &d.gens.window.lbytes
		// D1920: the count pass's body map, which the verdict reads.
		plain = &d.gens.window.plain
		// D1946: EW5's forward table, which its bookmark labels read.
		fwd, fids = &d.gens.window.fwd, &d.gens.window.fids
	}
	answer := emitfile.EfStep(paint.steps, paint.colours, paint.borders, paint.radii,
		paint.images, paint.lattice, paint.index, p.placed, p.windows, p.frags,
		p.texts, p.runs, p.mode, p.geo, p.prog, p.Pages(), pictures, p.svg, bgBase, faces,
		p.uni, d.boxes, d.Nodes, d.Attrs, d.Text, t, r, []byte(d.baseURL()), d.linkRows, paint.tags, out, rasterBudget, d.cw[8], job,
		d.boxKids, d.pgen, d.gcx, p.state, paint.plan, d.utSizes, d.utLens, st, &pdf[0], &pdf[1], &pdf[2], &pdf[3], &pdf[4], &pdf[5], &pdf[6], &pdf[7],
		carry, marks, mbytes, &pdf[8], links, lbytes, plain, fwd, fids)
	// With no execution frame the port installed nothing and the file is
	// still in `out`. A window's `out` is the held prefix kin keeps for the
	// next window (D1884): the last one's `ef-sink-rest` drains it.
	if n := port.CellsLen(out); n > 0 && !windowed {
		file := make([]byte, n)
		for i := range file {
			file[i] = byte(port.CellsAt(out, int32(i)))
		}
		if err := sink.put(file); err != nil {
			panic(&port.PortFailure{Message: "sink-failed: the output writer refused the file's bytes: " + err.Error(), Err: err})
		}
	}
	return answer
}

// Render is SPEC §8's `render(source, medium) → bytes`, which is the whole engine
// in one call: expand, project, emit.
//
// IT NEVER PANICS (D1484): a refusal, a limit breach, a broken executor or a
// bug in nome is the *Error, whose Kind and Name say which and whose Message
// is the diagnostic. The engine is reusable after one.
//
// IT IS A CONVENIENCE AND NOT A FIFTH STAGE, which is why it is three lines: SPEC
// §8 names it beside the other three because a caller that wants a PDF from a
// string should not have to know there are stages, and a caller that wants to look
// between them still can.
func (e *Engine) Render(source string, m Medium) (pdf []byte, err error) {
	defer recovered(&err)
	return e.render(source, m), nil
}

func (e *Engine) render(source string, m Medium) []byte {
	return e.renderWith(source, m, newGenMemo())
}

// renderWith is render with the render's generator memo (BG3a): the render a
// `Packs` answer runs again shares it, so a memoised generator is read once.
func (e *Engine) renderWith(source string, m Medium, memo *genMemo) []byte {
	leave := e.cfg.execution.Enter()
	defer leave()
	var buf bytes.Buffer
	// A FRAME IS ONE RESIDENT DOCUMENT (VT1): the windowed and unit paths
	// read the source again, which the morph has not touched.
	scene := e.cfg.vtTime != ""
	if !scene && e.renderWindows(&buf, false, source, m, memo) {
		return buf.Bytes()
	}
	// EW2 (D1876): an eager ledger above `eager-window-pages`, a window at a
	// time from its own bytes.
	var windowed bytes.Buffer
	if !scene && e.renderEager(&windowed, false, source, m) {
		return windowed.Bytes()
	}
	// EW5 (D1897): any other eager document above the threshold that the
	// census admits, a window at a time from one resident DOM. One it
	// refuses is projected from the document it prepared.
	var d *Document
	if !scene && e.unitsScreen(source) {
		var units bytes.Buffer
		ok, _, prepared := e.renderUnits(&units, false, source, m, 0, false)
		if ok {
			return units.Bytes()
		}
		d = prepared
	}
	if d == nil {
		d = e.expandAs(source, true, memo)
		d.renderOwned = true
		d.resolve(e)
	}
	p := e.project(d, m)
	// D1462: what a `Packs` obtained for this render's warnings, registered
	// on a copy of the config, and the document rendered again by it. With
	// no `Packs`, or nothing missing, this is the render it always was.
	if next := e.packed(p); next != nil {
		return next.renderWith(source, m, memo)
	}
	return e.emit(p, d)
}

// Project runs SPEC 2.2's loop and answers the `Projection` it settled on.
//
// THE LOOP IS KIN'S (HK.4): `pj-project` runs the text, the shrink passes, the
// rounds with their bands, pins and settle check, and every placement after
// them -- written once for four hosts. What is left here is building its
// inputs, which are SPEC §5.6's tables and the cascade's own answers (the page
// geometry `@page` makes, the break values, the floats' `shape-outside`), and
// reading the arenas a `Projection` keeps.
//
// A refusal, a breach or a bug is the error, never a panic (D1484).
func (e *Engine) Project(d *Document, m Medium) (p *Projection, err error) {
	defer recovered(&err)
	return e.project(d, m), nil
}

func (e *Engine) project(d *Document, m Medium) *Projection {
	leave := e.cfg.execution.Enter()
	defer leave()
	started := time.Now()
	var result *Projection
	d.withFaces(func() { result = e.projectStage(d, m) })
	limits.LkStage(time.Since(started).Nanoseconds())
	return result
}

// cqTable is the query-container table the cascade reads (D1323).
func (d *Document) cqTable() *port.Cells {
	if d.cq == nil {
		d.cq = port.NewCells()
	}
	return d.cq
}

// projectsAgain is whether the projection may run the cascade again
// (`projectStage`'s test: a sheet with `@container` rules, or a `cq*` length
// in the computed text).
func (d *Document) projectsAgain() bool {
	for _, s := range d.sheets {
		if cq.CqAny(s.Applies) == 1 {
			return true
		}
	}
	return d.utb != nil && cq.CqUnitsIn(d.utb.V) == 1
}

// releaseCascade gives back the cascade's working arenas once the box tree
// is built (D1702, kin's `cw-release-working`): the element list, the
// matches and their order, and the kept matches unless a later cascade of
// this projection would replay them. A cascade after it refills them.
func (d *Document) releaseCascade() {
	if d.cw[0] == nil {
		return
	}
	keep := int32(0)
	if d.projectsAgain() {
		keep = 1
	}
	cascadeloop.CwReleaseWorking(d.cw[0], d.cw[1], d.cw[7], d.cw[10], keep)
}

// projectStage runs one projection and, for a document with `@container`
// rules, SPEC 2.2's loop one level out (D1323): the containers that layout
// measured (`cq-measure`, kin) decide which of those rules apply, so where
// the table moved the cascade and the projection run again, at most
// `cq-rounds` times. A document without one projects once, as before.
func (e *Engine) projectStage(d *Document, m Medium) *Projection {
	p := e.projectOnce(d, m)
	// B24: a `cq*` length also reads the containers' sizes.
	// The text the projection used, not refreshed: `used` would extend
	// the tables for the nodes the projection generated, and the next
	// stage does that in its own order.
	if !d.projectsAgain() {
		return p
	}
	for round := int32(0); round < cq.CqRounds(); round++ {
		t, r, sz, l := d.lens()
		if cq.CqMeasure(d.cqTable(), d.Nodes, d.boxes, p.frags, t, r, sz, l,
			d.cfg.RootFontSize, p.medium.Inline, p.medium.FirstRoom, d.vp) == 0 {
			break
		}
		e.cascade(d)
		d.disp, d.pgen, d.boxBuilt = nil, nil, false
		p = e.projectOnce(d, m)
	}
	return p
}

func (e *Engine) projectOnce(d *Document, m Medium) *Projection {
	e.media(d, m)
	// B25: the page takes the root's writing mode unless the embedder named
	// one (`pj-page-medium`); the physical page is the medium's either way.
	used := port.NewCells()
	projloop.PjPageMedium(d.wmTable(), d.Nodes, m.Inline, m.FirstRoom, m.NextRoom, m.Mode, m.Dir, used)
	m = Medium{Inline: port.CellsAt(used, 0), FirstRoom: port.CellsAt(used, 1), NextRoom: port.CellsAt(used, 2),
		Mode: port.CellsAt(used, 3), Dir: port.CellsAt(used, 4)}
	// The viewport is the first page's page area (D1225), kin's guess before
	// the used lengths are filled; `pj-project` settles it (D1226).
	projloop.PjViewportGuess(d.cw[8], d.cdt, d.cw[3], d.cw[4], m.Inline,
		m.FirstRoom, m.NextRoom, m.Mode, m.Dir, d.cfg.RootFontSize, d.vp)
	d.BoxTree(e)
	if d.renderOwned {
		d.releaseCascade()
	}
	// Kin selects page geometry after root break propagation (D1124).
	geo := port.NewCells()
	facts, model := port.NewCells(), port.NewCells()
	d.LayoutFacts(e, facts, model)
	rootBox := d.BoxTree(e)
	brk := port.NewCells()
	if d.linkRows == nil {
		d.linkRows = port.NewCells()
	}
	if d.autoBlock == nil {
		d.autoBlock = port.NewCells()
	}
	t, r, sz, l := d.lens()
	d.deriveFaces(t, r, sz)
	faces, fdesc, fspan := d.faceTable()
	names, gtext := d.gridIdents()
	frags, placed, windows := port.NewCells(), port.NewCells(), port.NewCells()
	texts, runs, uni := port.NewCells(), port.NewCells(), port.NewCells()
	out, info := port.NewCells(), port.NewCells()
	imgs := d.imageTable()
	skeys, spics := d.shapePictures()
	var owned int32
	if d.renderOwned {
		owned = 1
	}
	var ctl, summary, pcarry, wplain, wfwd, wfids port.Cells
	st, sum, carry, plain, fwd, fids := &ctl, &summary, &pcarry, &wplain, &wfwd, &wfids
	if d.gens != nil && d.gens.window != nil {
		st, sum, carry = &d.gens.window.st, &d.gens.window.summary, &d.gens.window.carry
		plain = &d.gens.window.plain
		fwd, fids = &d.gens.window.fwd, &d.gens.window.fids
	}
	projloop.PjStep(d.boxes, d.boxKids, d.Nodes, d.Attrs, d.Text, t, r, sz, l,
		d.wmTable(), imgs, faces, fdesc, fspan, facts, model, brk,
		names, gtext, d.autoBlock, d.linkRows, frags,
		placed, windows, texts, runs, uni, out, info, d.cw[8], d.cdt, d.cw[3],
		d.cw[4], d.pgen, d.pimg, d.gcx, d.style, d.styleIndex, d.cnames, d.ctext, geo, rootBox, m.Inline, m.FirstRoom, m.NextRoom, m.Mode, m.Dir, d.cfg.RootFontSize,
		d.utShare[1], d.cfg.ViewportWidth, d.cfg.ViewportHeight, d.vp, d.cssImageTable(), skeys, spics, owned, st, sum, carry, plain, fwd, fids)
	if d.gens != nil && d.gens.window != nil {
		d.gens.window.uni = uni
	}
	if port.CellsLen(info) == 0 {
		return nil
	}
	if projectionProbe != nil {
		projectionProbe(info)
	}
	p := &Projection{
		medium:    m,
		svg:       port.NewCells(),
		state:     out,
		boxes:     port.CellsAt(info, projloop.PjInfoBoxes()),
		frags:     frags,
		placed:    placed,
		windows:   windows,
		mode:      m.Mode,
		texts:     texts,
		runs:      runs,
		uni:       uni,
		inline:    port.CellsAt(geo, pagectx.PcxGeoInlineField(m.Mode)),
		firstRoom: port.CellsAt(geo, pagectx.PcxGeoRoomField(m.Mode)),
		nextRoom:  port.CellsAt(geo, pagectx.PcxGeoStride()+pagectx.PcxGeoRoomField(m.Mode)),
		geo:       geo,
		prog:      port.CellsAt(info, projloop.PjInfoProgression()),
		pages:     port.CellsAt(info, projloop.PjInfoPages()),
		rounds:    port.CellsAt(info, projloop.PjInfoRounds()),
		settled:   port.CellsAt(info, projloop.PjInfoSettled()) == 1,

		textBroken:   port.CellsAt(info, projloop.PjInfoBroken()),
		textReplayed: port.CellsAt(info, projloop.PjInfoReplayed()),
		layoutLaid:   projloop.PjLayoutLaid(info),
		layoutReused: projloop.PjLayoutReused(info),
		bandPins:     projloop.PjLayoutPinned(info),
		bandRelaxed:  projloop.PjLayoutRelaxed(info),
		sliced:       port.CellsAt(info, projloop.PjInfoSliced()),
		missing:      port.CellsAt(info, projloop.PjInfoMissing()),
	}
	if p.missing > 0 {
		msg := port.NewBytes()
		projloop.PjMissingText(info, t, r, msg)
		p.missingText = string(msg.V)
		wants := port.NewBytes()
		projloop.PjMissingWants(info, d.Nodes, d.Attrs, d.Text, wants)
		p.missingWants = string(wants.V)
	}
	words := port.NewBytes()
	if hyphenreg.HrMissing(d.Nodes, d.Attrs, d.Text, t, r, 0, words) > 0 {
		p.missingHyphenation = string(words.V)
	}
	segs := port.NewBytes()
	if segreg.SrMissing(d.Nodes, d.Text, segs) > 0 {
		p.missingSegmentation = string(segs.V)
	}
	if d.pcseen != nil && port.CellsLen(d.pcseen) > 0 {
		words := port.NewBytes()
		prince.PcText(d.pcseen, words)
		p.princeCompat = string(words.V)
	}
	if emitfile.EfSvgRequest(imgs, d.cssImageTable()) == 1 {
		p.prepareSVG(e, d, faces, fdesc, fspan)
	}
	return p
}

func (p *Projection) prepareSVG(e *Engine, d *Document, faces [][]byte, fdesc []byte, fspan *port.Cells) {
	paint := p.paintInputs(e, d, 0)
	pictures, bgbase := d.emissionPictures(e, p.geo)
	emitfile.EfSvgProject(paint.steps, paint.colours, paint.borders, paint.radii,
		paint.images, paint.lattice, paint.index, p.placed, p.windows, p.frags,
		p.texts, p.runs, p.mode, p.geo, p.Pages(), pictures, bgbase, paint.tags, faces, fdesc, fspan, p.uni, d.profileTable(), p.svg)
}

// BG1a (D1623): EMISSION TO A SINK. The file goes to an io.Writer as kin
// writes it (header and fonts, then images, then each page's content stream,
// then the page tree, structure and trailer), not into one int32 cell a byte
// that a host then copies, and each 64-page window's deflated content streams
// wait in a Spill, a byte a byte, until the fonts are written. The bytes are
// the bytes `Render` answers: `Render` is `RenderTo` into a buffer.

// Spill is where an emission parks its deflated page streams until the file
// reaches them (BG1a): appended to with Write, read back with ReadAt at the
// offsets earlier Writes started at. One Spill serves one emission; if it is
// an io.Closer it is closed when the emission ends. An *os.File opened on a
// temporary path is one; the library never opens one itself (the default is
// memory).
type Spill interface {
	io.Writer
	io.ReaderAt
}

// memorySpill is the default Spill: one growing []byte.
type memorySpill struct{ b []byte }

func (m *memorySpill) Write(p []byte) (int, error) {
	m.b = append(m.b, p...)
	return len(p), nil
}

func (m *memorySpill) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off > int64(len(m.b)) {
		return 0, io.EOF
	}
	n := copy(p, m.b[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// Spill sets where each emission parks its page streams (BG1a): open is called
// once an emission and answers a fresh Spill; nil restores the default, an
// in-memory buffer. An error from open fails the render with `spill-failed`.
// A windowed render's held pages (D1915) go to one more Spill it answers,
// opened at the first held page and closed when the render ends.
func (c *Config) Spill(open func() (Spill, error)) *Config {
	c.spill = open
	return c
}

// RenderTo is Render with the PDF (or the page PNGs, or SVGs) written to w as
// it is made instead of answered (BG1a). The bytes are Render's. A writer
// that fails stops the render with the error `sink-failed` (KindRefused),
// whose Unwrap is the writer's error; w may then hold a prefix of the file.
// A file nome refuses after its first bytes reached w is the error
// `emit-incomplete`; Render answers such a file as no bytes.
func (e *Engine) RenderTo(w io.Writer, source string, m Medium) (err error) {
	defer recovered(&err)
	e.renderTo(w, source, m, newGenMemo())
	return nil
}

func (e *Engine) renderTo(w io.Writer, source string, m Medium, memo *genMemo) {
	leave := e.cfg.execution.Enter()
	defer leave()
	scene := e.cfg.vtTime != ""
	if !scene && (e.renderWindows(w, true, source, m, memo) || e.renderEager(w, true, source, m)) {
		return
	}
	var d *Document
	if !scene && e.unitsScreen(source) {
		ok, _, prepared := e.renderUnits(w, true, source, m, 0, false)
		if ok {
			return
		}
		d = prepared
	}
	if d == nil {
		d = e.expandAs(source, true, memo)
		d.renderOwned = true
		d.resolve(e)
	}
	p := e.project(d, m)
	if next := e.packed(p); next != nil {
		next.renderTo(w, source, m, memo)
		return
	}
	e.emitTo(p, d, w, true)
}

// EmitTo is Emit with the file written to w as it is made (BG1a); see RenderTo.
func (e *Engine) EmitTo(w io.Writer, p *Projection, d *Document) (err error) {
	defer recovered(&err)
	e.emitTo(p, d, w, true)
	return nil
}

// emitTo runs stage 3 into w and answers kin's answer. A document still
// waiting on faces may run the stage more than once (R1): an attempt streams
// to w until a face is wanted, and from then on is held, to be written only
// if it is the last attempt; a later attempt does not write again what an
// earlier one already wrote, but checks that it makes the same bytes there
// (`emit-incomplete` if not). `strict` is the writer's rule for a file kin
// refused after bytes went out; the bytes path answers none instead.
func (e *Engine) emitTo(p *Projection, d *Document, w io.Writer, strict bool) int32 {
	leave := e.cfg.execution.Enter()
	defer leave()
	started := time.Now()
	sink := &streamSink{w: w, hash: fnvOffset}
	var answer int32
	for {
		before := port.FaceWants()
		sink.attempt(before)
		answer = e.emitStage(p, d, sink)
		if d.PendingFaces() == 0 || port.FaceWants() == before || !(d.fillWanted(before) || d.fillWanted(-1)) {
			break
		}
	}
	sink.finish(answer >= 0)
	if answer < 0 && sink.written > 0 && strict {
		panic("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them")
	}
	limits.LkStage(time.Since(started).Nanoseconds())
	return answer
}

const fnvOffset, fnvPrime = uint64(14695981039346656037), uint64(1099511628211)

func fnv(h uint64, b []byte) uint64 {
	for _, c := range b {
		h = (h ^ uint64(c)) * fnvPrime
	}
	return h
}

// streamSink is what an emission writes to: w while no face has been wanted
// in this attempt, a held buffer after; see emitTo.
type streamSink struct {
	w        io.Writer
	written  int64  // bytes w has taken, over every attempt
	hash     uint64 // of those bytes
	before   int64  // the face wants when this attempt began
	verify   int64  // bytes of this attempt still to check against w's
	vhash    uint64
	held     []byte
	diverted bool
}

func (s *streamSink) attempt(before int64) {
	s.before, s.verify, s.vhash, s.held, s.diverted = before, s.written, fnvOffset, nil, false
}

func (s *streamSink) put(b []byte) error {
	if s.verify > 0 {
		k := int64(len(b))
		if k > s.verify {
			k = s.verify
		}
		s.vhash = fnv(s.vhash, b[:k])
		s.verify -= k
		b = b[k:]
		if s.verify == 0 && s.vhash != s.hash {
			panic("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them")
		}
		if len(b) == 0 {
			return nil
		}
	}
	if !s.diverted && port.FaceWants() != s.before {
		s.diverted = true
	}
	if s.diverted {
		s.held = append(s.held, b...)
		return nil
	}
	n, err := s.w.Write(b)
	s.written += int64(n)
	s.hash = fnv(s.hash, b[:n])
	if err == nil && n < len(b) {
		err = io.ErrShortWrite
	}
	return err
}

// finish writes the held part of the last attempt.
func (s *streamSink) finish(ok bool) {
	if s.verify > 0 && ok {
		panic("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them")
	}
	if len(s.held) > 0 && ok {
		if err := s.put2(s.held); err != nil {
			panic(&port.PortFailure{Message: "sink-failed: the output writer refused the file's bytes after " +
				strconv.FormatInt(s.written, 10) + " of them: " + err.Error(), Err: err})
		}
	}
}

func (s *streamSink) put2(b []byte) error {
	n, err := s.w.Write(b)
	s.written += int64(n)
	if err == nil && n < len(b) {
		err = io.ErrShortWrite
	}
	return err
}

// openSpill is the emission's Spill and how to close it.
func (e *Engine) openSpill() (Spill, func()) {
	if e.cfg.spill == nil {
		return &memorySpill{}, func() {}
	}
	s, err := e.cfg.spill()
	if err == nil && s == nil {
		err = io.ErrClosedPipe
	}
	if err != nil {
		panic(&port.PortFailure{Message: "spill-failed: the spill could not be opened: " + err.Error(), Err: err})
	}
	if c, ok := s.(io.Closer); ok {
		return s, func() { c.Close() }
	}
	return s, func() {}
}
