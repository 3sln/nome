package nome

import (
	"sort"
	"math"
	"strconv"
	"strings"

	"nome/adjoin"
	"nome/annot"
	"nome/background"
	"nome/bidi"
	"nome/blocklayout"
	"nome/border"
	"nome/clip"
	"nome/radius"
	"nome/script"
	"nome/bookmark"
	"nome/boxtree"
	"nome/breaks"
	"nome/bundle"
	"nome/cascade"
	"nome/casemap"
	"nome/computed"
	"nome/conds"
	"nome/contentlist"
	"nome/counters"
	"nome/counterstyle"
	"nome/cmap"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/exclusion"
	"nome/custom"
	"nome/display"
	"nome/displaylist"
	"nome/dlbuild"
	"nome/docurl"
	"nome/dom"
	"nome/expand"
	"nome/flexcross"
	"nome/flexmain"
	"nome/fontface"
	"nome/fontmatch"
	"nome/fontpick"
	"nome/fragment"
	"nome/geom"
	"nome/gridtemplate"
	"nome/intrinsic"
	"nome/imageset"
	"nome/jpeg"
	"nome/layers"
	"nome/linebox"
	"nome/link"
	"nome/multicol"
	"nome/pagecol"
	"nome/lines"
	// AND AGAIN UNDER A NAME `TextPass`'s `lines` parameter does not shadow.
	lnk "nome/lines"
	"nome/logical"
	"nome/lu"
	"nome/marker"
	"nome/media"
	"nome/metrics"
	"nome/objectfit"
	"nome/paint"
	"nome/para"
	"nome/pdfdl"
	"nome/pdfwrite"
	"nome/pngread"
	"nome/port"
	"nome/propname"
	"nome/registry"
	"nome/resources"
	"nome/positioned"
	"nome/pagectx"
	"nome/round"
	"nome/selectors"
	"nome/settle"
	"nome/shape"
	"nome/sheet"
	"nome/stringset"
	"nome/shorthand"
	"nome/sizing"
	"nome/slots"
	"nome/srcset"
	"nome/supports"
	"nome/tags"
	"nome/tree"
	"nome/url"
	"nome/values"
	"nome/urange"
	"nome/wm"
	"nome/woff"
)

// A Document is stage 1's value: the DOM, the stylesheets, and the cascade's
// answers. SPEC §2.1 -- self-contained and offline, so that `project` opens
// nothing and reads nothing.
type Document struct {
	// THE LINK RECTANGLES THE TEXT PASS FOUND (D956), `rd-link-stride`'s rows
	// in each paragraph's border box, for `Emit` to place and annotate.
	linkRows *port.Cells

	// THE FLOAT BANDS THE TEXT PASS BREAKS AGAINST (P3.13 S4): the previous
	// round's `rd-para-bands` rows, nil before the first round has any. And
	// which paragraphs' block size was `auto` before the text pass first
	// wrote one, so a later pass -- banded lines are more lines -- can write
	// it again rather than mistake its own answer for the author's.
	bands     *port.Cells
	autoBlock map[int32]bool

	// THE `list-item` COUNTER'S VALUES AND THE PREDEFINED SYMBOLS, made the
	// first time a marker asks (D862).
	liValues  map[int32]int32
	csSymbols *port.Cells

	// THE GRID LINE NAMES (D991), `tg-intern`'s two arenas: one pair for the
	// document, because a name's id only has to agree between a container's
	// own track lists and its own items' placements.
	gridNames, gridText *port.Cells

	Nodes, Attrs, Text *port.Cells
	SlotOf             *port.Cells
	Root               int32

	sheets []*Sheet
	// inline: one per element carrying a `style` attribute, indexed PAST
	// the end of `sheets`. Rebuilt every cascade, because the cascade runs
	// twice and an attribute that stopped applying must stop existing.
	inline []*Sheet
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
	lys        map[int32]*port.Cells
	// pstyle is the cascade's answer for a PSEUDO-ELEMENT, by its code --
	// one arena each, filled on demand by `cascadeAs`. A pseudo-element's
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
	// pimg is every node `Generated` made that is an IMAGE rather than text,
	// which is what `Display` gives a replaced row to. A set and not a list,
	// because the question asked of it is `is this node one`.
	pimg map[int32]bool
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
	// wmOf and dirOf are what the element pass resolved for each element,
	// kept because a PSEUDO pass needs them: a pseudo-element inherits the
	// writing mode and the direction, and the logical fold wants them before
	// any winner is asked for.
	wmOf, dirOf map[int32]int32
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
	resBytes int64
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
	// fsizes is each element's computed `font-size` (D901), remembered until
	// the cascade runs again -- which is where it is dropped (D902).
	fsizes map[int32]int32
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
func (e *Engine) Expand(source string) *Document {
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
	b := []byte(source)
	d := &Document{
		Nodes: port.NewCells(), Attrs: port.NewCells(),
		Text: port.NewCells(), SlotOf: port.NewCells(),
		style: port.NewCells(), styleIndex: port.NewCells(),
		cnames: port.NewCells(),
		ctext:  port.NewCells(), cfg: e.cfg,
		lys: map[int32]*port.Cells{}, lyText: map[int32]*port.Cells{},
		pstyle: map[int32]*port.Cells{},
		ords:   map[int32]*port.Cells{},
		images: map[int32]*Image{}, imgByURL: map[string]*Image{},
		imgDensity: map[int32]int32{},
		cssImages:  map[imgKey]*Image{},
		cssDensity: map[imgKey]int32{},
		faceByURL:  map[string]*Face{},
	}
	// THE PARSER STATE IS KEPT, not thrown away. `nome.tree` decides the
	// document's quirks mode while parsing and writes it into
	// `st-doc-quirks` -- a cell in this arena -- and every caller until now
	// handed `Build` a fresh one and dropped it on the floor, which is why
	// five blocks of HTML's rendering section had nothing to ask.
	st := port.NewCells()
	d.Root = tree.Build(b, d.Nodes, d.Attrs, d.Text, port.NewCells(),
		st, port.NewCells(), port.NewCells())
	d.quirks = port.CellsAt(st, tree.StDocQuirks()) == 1
	// THE DOCUMENT'S OWN RECORD, READ AND THEN REPLACED. Everything the
	// staleness rule does depends on this being the comment the DOCUMENT
	// arrived with and not the one this engine just prepended.
	d.takeRecord(e.registryComment() != "")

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
	if fn != nil {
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
	r.record(d, el)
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
		panic("this document carries " + strconv.Itoa(len(found)) +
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

func (d *Document) Resolve(e *Engine) int {
	// PER CALL AND NOT PER DOCUMENT, because the point of the count is to tell
	// a caller whether to come back -- and a caller that came back would
	// otherwise be told about the round before.
	d.deferred = 0
	res := resources.New(d.baseURL())
	// THE TOTAL THIS DOCUMENT HAS ALREADY SPENT, carried in -- SPEC 5.5. Every
	// registry a document builds charges against one budget.
	res.ChargeFrom(d.resBytes)
	defer func() { d.resBytes = res.Charged() }()
	for _, r := range e.cfg.resolvers {
		res.Resolver(r.scheme, r.fn)
	}
	// THE PARSED FORM, KEYED BY THE RESOLVED URL -- SPEC §5.3 rule 7. A
	// component vocabulary links its stylesheet from every instance, so a
	// document with four hundred `<x-card>`s reaches the same sheet four
	// hundred times; caching only the BYTES would make that four hundred
	// parses of identical bytes producing four hundred identical arenas.
	// The key is the resolved URL, which is the key rule 4's byte cache
	// already uses, so the two cannot disagree about what the same resource
	// is.
	parsed := map[string]*Sheet{}
	loaded := 0
	// A BOUNDED WALK RATHER THAN A RECURSION, because an imported sheet may
	// import: `a.css` importing `b.css` puts a sheet in the list that has
	// not been looked at, so the loop starts again rather than ending. The
	// bound is SHEETS, which is what a cycle of imports would otherwise
	// grow without limit -- `a.css` importing itself is legal CSS to write.
	// ONE PASS AND NO ROUNDS, because an import is spliced in FRONT of the
	// sheet that named it: the walk has not reached those positions yet, so
	// it meets them next and the nesting unwinds on the way through.
	for i := 0; i < len(d.sheets); i++ {
		s := d.sheets[i]
		if s.Href != "" && !s.Loaded {
			u, _, ok := res.ResolveAgainst(d.hrefBase(s), s.Href)
			if !ok {
				s.Loaded, s.Scanned = true, true
				continue
			}
			if hit, seen := parsed[u]; seen {
				// THE SAME ARENAS AND NOT A COPY, which is the whole
				// point: two `<link>`s to one URL are two positions in
				// the cascade over one parsed sheet. It keeps its own
				// CHAIN, because the same sheet reached two ways has two
				// sets of ancestors.
				copy := *hit
				copy.Chain = s.Chain
				copy.Scanned = false
				copy.URL = u
				d.sheets[i] = &copy
				s = &copy
				loaded++
			} else if s.Layer == -2 {
				// A MALFORMED `@import` IS DROPPED, not imported
				// unlayered: `layer()` with no name is not a layer, and
				// CSS drops the rule rather than guessing at it.
				s.Loaded, s.Scanned = true, true
				continue
			} else if out := res.Get(u); out.Kind == resources.Found {
				s.Src = out.Bytes
				s.URL = u
				d.buildSheet(e, s)
				s.Loaded = true
				parsed[u] = s
				loaded++
			} else if out.Kind == resources.Deferred {
				// NOT YET, so the position is LEFT ALONE -- not loaded, not
				// scanned, and counted so the caller knows to come back.
				// SPEC 5.3 rule 8: every other outcome is final, and this
				// one is a fact about the host rather than the resource.
				//
				// UNREACHABLE FROM THIS HOST'S OWN RESOLVERS, because Go can
				// block: a resolver here waits and answers bytes. It is
				// written because an embedder MAY answer it and the two
				// halves must agree about what happens if one does.
				d.deferred++
				continue
			} else {
				// MARKED LOADED EVEN THOUGH IT IS NOT, so that a fetch
				// that failed is not tried again. The placeholder stays
				// empty and contributes nothing.
				s.Loaded, s.Scanned = true, true
				continue
			}
		}
		if s.Loaded && !s.Scanned {
			s.Scanned = true
			// AND WHAT IT IMPORTS GOES BEFORE IT. CSS says an `@import`'s
			// rules act as though written where the `@import` is, and an
			// `@import` may only precede the sheet's other rules -- so the
			// imported sheet's rules come before every rule of the sheet
			// that named it, which in this model is a position in the
			// list.
			//
			// AND THE WALK STAYS WHERE IT IS, because what was just put in
			// front of `i` is what it should look at next.
			if d.spliceImports(res, i, s) > 0 {
				i--
			}
		}
	}
	// AND THE CASCADE BEFORE THE IMAGES, not after. A stage ends with the
	// document consistent, which is why it runs at all -- but a CSS image
	// is named by a COMPUTED VALUE, so the walk that finds one needs the
	// cascade to have already taken the sheets this phase fetched into
	// account. An image changes no computed value, so nothing has to run
	// again behind it.
	if loaded > 0 {
		e.cascade(d)
	}
	loaded += d.resolveImages(res)
	loaded += d.resolveCSSImages(e, res)
	loaded += d.resolveObjects(res)
	loaded += d.resolveFonts(res)
	// AND THE DISPLAY ARENA IS DROPPED, because what an element REPRESENTS is now
	// part of it and this phase is what settles that. Nothing cleared this cache
	// before and nothing needed to: `rp-unsaid` was the only answer, so the arena
	// did not depend on the phase. It does now, and a cache that outlived the fact
	// it was computed from would make `Display()` before `Resolve()` permanent.
	d.disp = nil
	// AND THE BOX TREE WITH IT, for the same reason and one step further on: the
	// tree is built FROM `disp`, so a cache that outlived the arena it was built
	// from would outlive the facts underneath it too. An `<object>` whose data
	// did not arrive becomes an ordinary element HERE, and an ordinary element's
	// children are visited where a replaced element's are not -- so the very
	// tree shape changes across this line. A mutation that rebuilt the tree
	// every time survived until this was found, which is what pointed at it.
	d.boxBuilt = false
	d.resolved = true
	return loaded
}

// hrefBase is what `s.Href` resolves against, and innerBase is what a
// reference written INSIDE `s` resolves against. They are different
// questions -- `css/a.css` names `b.css`, so the import's Href resolves
// against `css/a.css` while a `url()` in the fetched `css/b.css` resolves
// against `css/b.css` -- and both fall back to the document's base, which is
// the right answer for a `<link>` and for an inline `<style>`.
func (d *Document) hrefBase(s *Sheet) string {
	if s == nil || s.Base == "" {
		return d.baseURL()
	}
	return s.Base
}

func (d *Document) innerBase(s *Sheet) string {
	if s == nil || s.URL == "" {
		return d.baseURL()
	}
	return s.URL
}

// An image's intrinsic metadata: what stage 2 needs to size a replaced
// element, and nothing more.
//
// NOT THE PIXELS. SPEC §2.1 wants the resolve phase to leave stage 2 with
// everything it needs and stage 2 does not need the pixels -- a box is sized
// from the intrinsic dimensions, and the decode is the painter's (P5.6). So
// what is fetched is read for its HEADER and kept as two numbers.
type Image struct {
	Width, Height int32
	// Kind: "png" or "jpeg", and "" for bytes neither reader recognised --
	// which is a fetched resource that is not an image, and is a different
	// answer from one that was never fetched.
	Kind string
	// Bytes: the image as it was fetched, ENCODED. D493 read SPEC §2.1 as
	// asking the resolve phase for the header and not the pixels, and that
	// still holds -- nothing here decodes. But SPEC §9.1 asks a bundle to
	// carry "parsed faces and encoded images", and its first promise is
	// that a `Document` opens nothing and reads nothing: a document that
	// kept only the size would have to FETCH again to paint, which is the
	// thing being self-contained rules out.
	Bytes []byte
}

// ImageOf is an element's intrinsic image size, and false when the element
// is not an `<img>`, or its `src` did not resolve, or what came back was not
// an image this build reads.
// replacedSize is an element's used width and height when it is a replaced
// element with a picture -- `sz-replaced` and `sz-replaced-height` over its
// natural size, whose ratio is the same two numbers (D926) -- and the computed
// ones otherwise, or where either property is a percentage.
// floats is whether `float` takes effect on an element (P3.13 inline floats
// S3): `left` or `right`, and not on an out-of-flow box (CSS 2.1 §9.7) or a
// flex or grid item (css-flexbox-1 §4, css-grid-1 §5.2) -- the same three
// exclusions `LayoutFacts` makes for `bm-float`. Asked where no box model
// is to hand: the display arena and the paint arena.
func (d *Document) floats(el int32) bool {
	if el < 0 || dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
		return false
	}
	switch strings.TrimSpace(d.Value(el, "float")) {
	case "left", "right":
	default:
		return false
	}
	switch strings.TrimSpace(d.Value(el, "position")) {
	case "absolute", "fixed":
		return false
	}
	if p := dom.NodeAt(d.Nodes, el, dom.NfParent()); p >= 0 &&
		dom.NodeAt(d.Nodes, p, dom.NfKind()) == dom.NkElement() {
		switch strings.TrimSpace(d.Value(p, "display")) {
		case "flex", "inline-flex", "grid", "inline-grid":
			return false
		}
	}
	return true
}

// outOfFlowPositioned is whether `position` takes an element out of flow
// (P3.16): `absolute` or `fixed`, CSS 2.1 §9.7's other blockifying case
// besides a float. Asked where no box model is to hand, same as `floats`.
func (d *Document) outOfFlowPositioned(el int32) bool {
	if el < 0 || dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
		return false
	}
	switch strings.TrimSpace(d.Value(el, "position")) {
	case "absolute", "fixed":
		return true
	}
	return false
}

func (d *Document) replacedSize(el, wv, hv int32) (int32, int32) {
	nw, nh, ok := d.ImageOf(el)
	if !ok || strings.Contains(d.Value(el, "width"), "%") ||
		strings.Contains(d.Value(el, "height"), "%") {
		return wv, hv
	}
	nwLu, nhLu := lu.LuFromPx(nw), lu.LuFromPx(nh)
	w := sizing.SzReplaced(wv, hv, nwLu, nhLu, nwLu, nhLu, 1)
	return w, sizing.SzReplacedHeight(hv, wv, w, nhLu, nwLu, nhLu)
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
func atDensity(px, den int32) int32 {
	if den <= 0 {
		return px
	}
	return int32((int64(px)*int64(srcset.SsOne()) + int64(den)/2) / int64(den))
}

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

// bgLayer is one image layer of an element's `background-image` (D930): which
// item of the list it is, its picture, and the picture's natural size.
type bgLayer struct {
	layer  int
	image  *Image
	nw, nh int32
}

// bgLayers is every layer of an element's `background-image` that has a
// picture, FIRST -- the top -- first. The list's n-th `url()` or `image-set()`
// is the n-th image the resolve phase fetched, which is how `fetchValueImages`
// numbers them; a `none` or a gradient is a layer with none.
func (d *Document) bgLayers(el int32) []bgLayer {
	row := d.propRow("background-image")
	if row == noRow {
		return nil
	}
	var out []bgLayer
	m := 0
	for k, item := range listItems(d.Value(el, "background-image")) {
		if !strings.Contains(item, "url(") && !strings.Contains(item, "image-set(") {
			continue
		}
		im := d.cssImages[imgKey{el, row, int32(m), 0}]
		if nw, nh, ok := d.ImageIn(el, "background-image", m); ok && im != nil {
			out = append(out, bgLayer{k, im, nw, nh})
		}
		m++
	}
	return out
}

// listItems is a comma-separated value's items at the TOP LEVEL -- a comma
// inside parentheses or quotes, as in a `data:` URL, does not split.
func listItems(text string) []string {
	var out []string
	depth, quote, start := 0, byte(0), 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case c == ',' && depth == 0:
			out = append(out, strings.TrimSpace(text[start:i]))
			start = i + 1
		}
	}
	return append(out, strings.TrimSpace(text[start:]))
}

// layerItem is a list's item for layer k: §2.1 `the excess values at the end
// are not used` and a short list is repeated, so the k-th modulo its length.
func layerItem(items []string, k int) string {
	if len(items) == 0 {
		return ""
	}
	return items[k%len(items)]
}

// bgImageElements is every element a box paints a background image for, in box
// order -- the order `Lattices` numbers their layers in.
func (d *Document) bgImageElements(e *Engine) []int32 {
	d.BoxTree(e)
	var out []int32
	for b := int32(0); b < boxtree.BxCount(d.boxes); b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el >= 0 && len(d.bgLayers(el)) > 0 {
			out = append(out, el)
		}
	}
	return out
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
	row := d.propRow(property)
	if row == noRow {
		return 0, 0, false
	}
	k := imgKey{el, row, int32(n), 0}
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

// resolveCSSImages fetches every image a computed VALUE names.
//
// A DIFFERENT WALK FROM `<img>`'s, AND THE SAME PHASE. An `<img src>` is an
// attribute, so the walk over elements finds it; `background-image:
// url(cat.png)` is a VALUE, so nothing in the DOM mentions it and the
// cascade has to have run first.
//
// TWO PASSES, BECAUSE THE SECOND ONE IS OVER EVERY ELEMENT. The set of
// properties that could name an image is tiny and the document decides it:
// a declaration whose text holds no `url(` and no `var()` can name no image,
// whoever inherits it. So the first pass reads the DECLARATIONS and collects
// the properties, and the second asks the resolver for those properties on
// every element -- which is what makes an inherited `list-style-image` an
// answer and not a gap.
//
// NOT RESTRICTED TO THE PROPERTIES THAT TAKE `<image>`, which would be a
// second hand-kept table of what the grammar already says, and this project
// has been bitten three times by those. The phase's job is every REFERENCED
// URL, so `url()` anywhere is fetched and the header decides what it is: a
// resource that is not an image has an empty kind, which is already the
// answer for bytes that are not one.
func (d *Document) resolveCSSImages(e *Engine, res *resources.Resources) int {
	got := 0
	resolve := d.resolver()
	for _, prop := range d.urlProperties() {
		for _, el := range d.Elements() {
			v := resolve(el, prop, 0)
			if v.Initial || v.Text == "" {
				continue
			}
			// WHICH SHEET IT WAS WRITTEN IN is what the reference
			// resolves against (css-values §4.2), and the winning row is
			// what says. A value the resolver built out of `var()` is
			// still attributed to the declaration that read the variable,
			// which is where the `url()` was actually written unless the
			// variable itself held it -- and that is the substitution's
			// own gap, not this walk's.
			base := d.baseURL()
			if v.Row >= 0 {
				base = d.innerBase(
					d.sheetAt(computed.SvAt(d.style, v.Row, computed.VfSheet())))
			}
			got += d.fetchValueImages(res, el, prop, 0, v.Text, base)
		}
	}
	// AND THE PSEUDO-ELEMENTS THAT GENERATE, which is the other half of the
	// same phase (D778). `p::before { content: url(pic.png) }` names an image
	// no element declares and no element inherits, so a walk over the element
	// arena alone fetched nothing and the box tree had a `content` list with
	// an image item it had to drop.
	//
	// THE THREE THAT CAN HOLD ONE, and the list is not arbitrary: an image
	// reaches a box through `content` on a `::before` or an `::after`, or
	// through a `::marker`'s content, and `::first-line` and `::first-letter`
	// are restricted to properties that take no `<image>`. A fourth arena
	// cascaded to fetch nothing is three cascades this phase would pay for
	// every document.
	for _, name := range []string{"before", "after", "marker"} {
		code := pseudoCode(name)
		if !d.declaresPseudo(code) {
			continue
		}
		style := d.pseudoStyle(e, name)
		if style == nil {
			continue
		}
		for _, prop := range d.urlPropertiesOf(style) {
			for _, el := range d.Elements() {
				text, base, ok := d.pseudoOwn(e, el, name, prop)
				if !ok {
					continue
				}
				got += d.fetchValueImages(res, el, prop, code, text, base)
			}
		}
	}
	return got
}

// declaresPseudo is whether any stylesheet has a rule about one particular
// generated pseudo-element.
//
// ASKED BEFORE THE ARENA IS BUILT, because building one is a cascade: which
// pseudo-elements a document has is not a question anything asks until
// something asks for one (`pseudoStyle`), and the resolve phase is the one
// caller that has to ask about all three at once. A document with no
// `::before` rule anywhere would otherwise pay for three cascades to fetch
// nothing.
//
// A `style` ATTRIBUTE CANNOT NAME ONE, which is why this reads `d.sheets` and
// not `sheetAt`: an attribute has no selector, so there is nothing in it that
// could be about a pseudo-element.
//
// AND ONLY ONE OF ITS TWO ANSWERS IS A RULE. Saying NO when a rule names one
// loses an image, which `bb engine` proves red. Saying YES when none does costs
// a cascade over an arena that ends up empty and changes no answer -- there is
// nothing to find in it, so `urlPropertiesOf` names no property and the walk
// fetches nothing. So a mutation that makes this over-eager SURVIVES, and that
// is the equivalence argument rather than a gap: this is a guard against work,
// and the work it guards against is invisible from the outside.
func (d *Document) declaresPseudo(code int32) bool {
	bounds := port.NewCells()
	for _, s := range d.sheets {
		if s == nil || s.Rules == nil {
			continue
		}
		for r := int32(0); r < sheet.RuleCount(s.Rules); r++ {
			base := sheet.RuleAt(s.Rules, r, sheet.RfSel())
			span := sheet.RuleAt(s.Rules, r, sheet.RfSelLen())
			if base < 0 || span <= 0 {
				continue
			}
			stop := base + span
			for k := int32(0); k < selectors.SelectorCount(s.Sels, base); k++ {
				at := selectors.SelectorAt(s.Sels, base, k)
				if at < 0 {
					continue
				}
				if cascade.CcMemberPseudo(s.Sels, bounds, at, stop) == code {
					return true
				}
			}
		}
	}
	return false
}

// pseudoOwn is what a PSEUDO-ELEMENT declared for itself: the winning
// declaration's text with every `var()` gone, and the sheet a reference in it
// resolves against.
//
// ITS OWN AND NOT THE INHERITED ONE, which is the bound that keeps the image
// store from holding the same picture four times over. A pseudo-element
// inherits from its originating element (D776), so `ul { list-style-image:
// url(x) }` is already fetched under the element's key -- and `imageOfRow`
// falls back to that key for exactly this reason. What can only be found here
// is a declaration the pseudo-element made, which is the case that was
// missing.
func (d *Document) pseudoOwn(e *Engine, el int32, pseudo string,
	prop int32) (string, string, bool) {
	style := d.pseudoStyle(e, pseudo)
	if style == nil {
		return "", "", false
	}
	own := computed.SvFind(style, port.NewCells(), el, prop, 0, 1)
	if own < 0 {
		return "", "", false
	}
	text, ok := d.pseudoText(e, el, pseudo, style, own, 0)
	if !ok || text == "" {
		return "", "", false
	}
	return text, d.innerBase(
		d.sheetAt(computed.SvAt(style, own, computed.VfSheet()))), true
}

// fetchValueImages is every image ONE computed value names, fetched and filed
// under (element, property, index, pseudo-element).
//
// THE WALK AND NOT THE VALUE'S SOURCE, which is why it takes the text and the
// base rather than finding them: an element's value comes from the resolver
// and a pseudo-element's from its own arena, and the tokenizing, the
// `image-set()` step-over and the indexing are the same either way. They were
// the same before D778 too -- there was only one caller.
func (d *Document) fetchValueImages(res *resources.Resources, el, prop,
	code int32, text, base string) int {
	got := 0
	src := []byte(text)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, src)
	end := port.CellsLen(toks)
	n := int32(0)
	for i := int32(0); i < end; i += 3 {
		// AN `image-set()` IS ONE IMAGE AND CHOOSES ITSELF,
		// which is the whole reason it exists: the walk steps
		// over the whole function rather than into it, so the
		// urls it did not choose are never fetched. A page that
		// wrote them as plain urls would have every one.
		if imageset.IsAt(src, toks, i) == 1 {
			j := imageset.IsEnd(toks, i, end)
			if ref, den, ok := d.pickImageSet(src, toks, i, end); ok {
				if im := d.imageAt(res, base, ref); im != nil {
					d.cssImages[imgKey{el, prop, n, code}] = im
					d.cssDensity[imgKey{el, prop, n, code}] = den
					got++
				}
			}
			n++
			i = j - 3
			continue
		}
		t := sheet.UrlHere(src, toks, i, end)
		if t < 0 {
			continue
		}
		at := sheet.RefAt(src, toks, t)
		span := sheet.RefSpan(src, toks, t)
		if span > 0 {
			if im := d.imageAt(res, base, refText(src, at, span)); im != nil {
				d.cssImages[imgKey{el, prop, n, code}] = im
				got++
			}
		}
		n++
		i = t
	}
	return got
}

// urlProperties is every non-custom property some declaration in the
// document gives a value that could name a URL -- a `url()` outright, or a
// `var()` that might substitute one.
//
// A CUSTOM PROPERTY IS NOT ONE OF THEM. `--bg: url(cat.png)` is a URL
// nothing has referenced yet; whatever reads it through `var()` is what
// references it, and the resolver puts the text there, so fetching it here
// as well would fetch an unused variable's image.
func (d *Document) urlProperties() []int32 {
	return d.urlPropertiesOf(d.style)
}

// urlPropertiesOf is that over ONE arena, because a PSEUDO-ELEMENT's cascade
// is an arena of its own (D773) and a property no element declares may still
// be declared on one: `p::before { background-image: url(x) }` puts nothing in
// the element arena at all, so a walk that only read `d.style` would never
// name the property and never fetch the image. D778.
func (d *Document) urlPropertiesOf(style *port.Cells) []int32 {
	seen := map[int32]bool{}
	var out []int32
	for r := int32(0); r < computed.SvCount(style); r++ {
		if computed.SvAt(style, r, computed.VfOverall()) != 1 {
			continue
		}
		prop := computed.SvAt(style, r, computed.VfProp())
		if seen[prop] || custom.CpIsCustom(prop) == 1 {
			continue
		}
		which := computed.SvAt(style, r, computed.VfSheet())
		raw := d.sheetAt(which).declText(computed.SvAt(style, r, computed.VfDecl()))
		if raw == "" {
			continue
		}
		if !HasVar(raw) {
			src := []byte(raw)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, src)
			n := port.CellsLen(toks)
			// AND AN `image-set()` COUNTS EVEN WITH NO `url()` IN IT,
			// because its options may be bare strings -- which is the
			// one spelling of an image that holds no url token
			// anywhere, and would have been filtered out here.
			if sheet.UrlRef(src, toks, 0, n) < 0 &&
				imageset.IsFind(src, toks, 0, n) < 0 {
				continue
			}
		}
		seen[prop] = true
		out = append(out, prop)
	}
	return out
}

// pickImageSet is which option of an `image-set()` this build takes, and how
// dense it is.
//
// THE `type()` FILTER IS THE HOST'S, because which MIME types can be read is
// a property of this BUILD -- its decoders -- and kin has none. The options
// come back with their type spans beside them; what cannot be read is
// dropped BEFORE choosing, so a page that offers an AVIF first and a PNG
// second gets the PNG rather than nothing.
//
// AND THE CHOICE IS `srcset`'s, which is the point of the row shape: one
// rule about which picture a device gets, reached through two syntaxes.
func (d *Document) pickImageSet(src []byte, toks *port.Cells, at, end int32) (string, int32, bool) {
	out, types := port.NewCells(), port.NewCells()
	n := imageset.IsParse(out, types, src, toks, at, end)
	if n == 0 {
		return "", 0, false
	}
	var keep []int32
	filtered := port.NewCells()
	for k := int32(0); k < n; k++ {
		ta := port.CellsAt(types, k*imageset.IsStride()+imageset.IfTypeAt())
		if ta >= 0 {
			ts := port.CellsAt(types, k*imageset.IsStride()+imageset.IfTypeSpan())
			if !readsType(refText(src, ta, ts)) {
				continue
			}
		}
		for f := int32(0); f < srcset.SsStride(); f++ {
			port.CellsPush(filtered, srcset.SsAt(out, k, f))
		}
		keep = append(keep, k)
	}
	if len(keep) == 0 {
		return "", 0, false
	}
	// THE SOURCE SIZE MEANS NOTHING HERE: an `image-set()` has no width
	// descriptors, so no option needs one.
	i := srcset.SsPick(filtered, d.cfg.DevicePixelRatio, 0)
	if i < 0 {
		return "", 0, false
	}
	k := keep[i]
	u := srcset.SsAt(out, k, srcset.SfUrlAt())
	span := srcset.SsAt(out, k, srcset.SfUrlSpan())
	if span <= 0 {
		return "", 0, false
	}
	return refText(src, u, span), srcset.SsAt(out, k, srcset.SfValue()), true
}

// imageAt fetches one reference and reads its header, once per resolved URL
// -- SPEC §5.3 rule 7. It answers nil when the reference does not resolve or
// the fetch fails, which is a different thing from bytes that are not an
// image: those answer an Image with an empty Kind.
func (d *Document) imageAt(res *resources.Resources, base, ref string) *Image {
	u, _, ok := res.ResolveAgainst(base, ref)
	if !ok {
		return nil
	}
	if hit, seen := d.imgByURL[u]; seen {
		return hit
	}
	out := res.Get(u)
	// NOT YET (SPEC 5.3 rule 8), so NOTHING IS INTERNED and the deferral is
	// counted. Interning an absent image would be indistinguishable from an
	// image that was fetched and is not one, which is a real answer this
	// document does not have yet.
	if out.Kind == resources.Deferred {
		d.deferred++
		return nil
	}
	if out.Kind != resources.Found {
		return nil
	}
	// THE SAME PURE FUNCTION THE TASK PATH USES, so the two cannot disagree
	// about what a header says -- which is the only reason one of them being
	// parallel is safe.
	im := decodeImage(out.Bytes)
	im.Bytes = out.Bytes
	d.imgByURL[u] = im
	return im
}

// sourceSize is the width a picture will be drawn at, in CSS pixels, which
// is what turns a `w` descriptor into a density.
//
// THE VIEWPORT IS THE DEFAULT AND `sizes` IS THE OVERRIDE. HTML's default
// source size is `100vw`, so this is the right answer for every `<img>` that
// carries no `sizes` -- and `sizesValue` is what reads one when it does.
func (d *Document) sourceSize() int32 {
	px := d.cfg.ViewportWidth / 64
	if px <= 0 {
		return 1
	}
	return px
}

// sourceSetFor is the `srcset` text that applies to an `<img>`, and whether
// it came from a `<source>` rather than from the element itself.
//
// THE `<source>`s COME FIRST AND THE `<img>` IS THE FALLBACK, which is the
// whole of what `<picture>` is: the first `<source>` before the `<img>` whose
// `media` matches and whose `type` this build can read provides the source
// set, and the element's own `srcset` is reached only when none of them did.
//
// A `type` THIS BUILD CANNOT READ IS HOW A PAGE SAYS "SKIP ME". The two
// types are the two readers `imageAt` has, and the pair moves together: a
// third decoder would add a third here, and a `<source type="image/avif">`
// would go on being skipped until it did.
func (d *Document) sourceSetFor(el int32) (string, string, bool) {
	p := dom.NodeAt(d.Nodes, el, dom.NfParent())
	if p < 0 || d.tagOf(p) != "picture" {
		return d.attr(el, "srcset"), d.attr(el, "sizes"), false
	}
	for c := dom.NodeAt(d.Nodes, p, dom.NfFirst()); c >= 0 && c != el; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
		if dom.NodeAt(d.Nodes, c, dom.NfKind()) != dom.NkElement() {
			continue
		}
		if d.tagOf(c) != "source" {
			continue
		}
		ss := d.attr(c, "srcset")
		if strings.TrimSpace(ss) == "" {
			continue
		}
		if t := d.attr(c, "type"); strings.TrimSpace(t) != "" && !readsType(t) {
			continue
		}
		if m := d.attr(c, "media"); strings.TrimSpace(m) != "" && !d.mediaMatches(m) {
			continue
		}
		// AND THE `sizes` COMES WITH IT. It belongs to whichever element
		// provided the source set, because the two are one statement: a
		// `<source>` that offers different pictures offers them at a
		// different width too.
		return ss, d.attr(c, "sizes"), true
	}
	return d.attr(el, "srcset"), d.attr(el, "sizes"), false
}

// sizesValue is HTML's `sizes` attribute as a width in CSS pixels, or -1
// when it names none.
//
// A LIST OF (CONDITION, LENGTH) AND THE FIRST MATCH WINS, which is the whole
// of the grammar: `sizes="(max-width: 600px) 480px, 800px"` is two entries
// and the last one has no condition, so it always matches. An entry whose
// length does not resolve is skipped rather than ending the list -- which is
// also what makes `sizes="auto"` harmless here: `auto` is not a length, no
// entry matches, and the caller falls back to the viewport. It is a lazy
// loading hint and a print engine loads nothing lazily.
//
// A `calc()` GOES THROUGH THE SAME DOOR as a plain length, because
// `abs-length` is what resolves both -- so `sizes="calc(100vw - 2em)"` costs
// nothing extra here.
func (d *Document) sizesValue(text string) int32 {
	if strings.TrimSpace(text) == "" {
		return -1
	}
	b := []byte(text)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	n := port.CellsLen(toks)
	ctx := d.lengthContext()
	prog, ops, stack := port.NewCells(), port.NewCells(), port.NewCells()
	from := int32(0)
	depth := 0
	for i := int32(0); i <= n; i += 3 {
		if i < n {
			switch port.CellsAt(toks, i) {
			case csstokens.CtFunction(), csstokens.CtLparen():
				depth++
				continue
			case csstokens.CtRparen():
				if depth > 0 {
					depth--
				}
				continue
			case csstokens.CtComma():
				if depth > 0 {
					continue
				}
			default:
				continue
			}
		}
		// THE SPLIT IS AT A TOP-LEVEL COMMA, and the depth is why: a
		// `clamp(1px, 2vw, 3px)` holds two commas that separate nothing.
		at := sizeStart(toks, from, i)
		if at >= 0 && d.conditionMatches(b, toks, from, at) {
			if cssvalues.AbsLength(prog, ops, stack, ctx, b, toks, at, i) ==
				cssvalues.EvLength() {
				if v := cssvalues.MathValue(stack) / 64; v > 0 {
					return v
				}
			}
		}
		from = i + 3
	}
	return -1
}

// sizeStart is where the `<source-size-value>` of one entry begins -- the
// LAST component value in it -- or -1 when the entry ends in something that
// cannot be one.
//
// BACKWARDS, because the condition in front of it is the variable-length
// half: `(max-width: 600px) 480px` and `480px` are the same entry with and
// without a condition, and only the end of it is in a fixed place.
func sizeStart(toks *port.Cells, from, to int32) int32 {
	i := to - 3
	for i >= from {
		k := port.CellsAt(toks, i)
		// KIND 25 AND UP IS NOT A COMPONENT VALUE but a note the tokenizer
		// left about the one in FRONT of it -- a dimension's unit, a
		// number's integer flag, a hash's id flag -- so `400px` is three
		// tokens and only the first of them is the value. It is the same
		// test `declText` makes, and getting it wrong here answered "this
		// entry ends in something that cannot be a size" for every plain
		// length, which `calc()` then hid by ending in a `)`.
		if k != csstokens.CtWhitespace() && k != csstokens.CtComment() &&
			k < 25 {
			break
		}
		i -= 3
	}
	if i < from {
		return -1
	}
	switch port.CellsAt(toks, i) {
	case csstokens.CtDimension(), csstokens.CtPercentage():
		return i
	case csstokens.CtRparen():
		// A `)` IS EITHER A FUNCTION OR A CONDITION, and they are opposite
		// answers: `calc(…)` is the size and `(max-width: 600px)` is the
		// condition with no size after it.
		depth := 0
		for j := i; j >= from; j -= 3 {
			switch port.CellsAt(toks, j) {
			case csstokens.CtRparen():
				depth++
			case csstokens.CtLparen():
				depth--
				if depth == 0 {
					return -1
				}
			case csstokens.CtFunction():
				depth--
				if depth == 0 {
					return j
				}
			}
		}
		return -1
	case csstokens.CtNumber():
		// A BARE NUMBER IS NOT A LENGTH, and `sizes="0"` is the one place
		// CSS would let it be -- `abs-length` answers `ev-number` for it
		// and the caller refuses it there, so nothing is decided here.
		return i
	}
	return -1
}

// conditionMatches is whether the media condition in front of a size
// applies. An EMPTY one always does, which is what the last entry of a
// `sizes` list is.
func (d *Document) conditionMatches(b []byte, toks *port.Cells, from, to int32) bool {
	start, end := int32(-1), int32(-1)
	for i := from; i < to; i += 3 {
		k := port.CellsAt(toks, i)
		if k == csstokens.CtWhitespace() || k == csstokens.CtComment() {
			continue
		}
		if start < 0 {
			start = port.CellsAt(toks, i+1)
		}
		if e := port.CellsAt(toks, i+1) + port.CellsAt(toks, i+2); e > end {
			end = e
		}
	}
	if start < 0 {
		return true
	}
	return d.mediaMatches(string(b[start:end]))
}

// readsType is whether a `<source type>` names a picture this build reads.
func readsType(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return t == "image/png" || t == "image/jpeg"
}

// pickSource is HTML's "select an image source" for one `<img>`: which
// reference to fetch, and how dense the picture it names is.
func (d *Document) pickSource(el int32) (string, int32) {
	one := srcset.SsOne()
	text, sizes, fromSource := d.sourceSetFor(el)
	src := strings.TrimSpace(d.attr(el, "src"))
	if strings.TrimSpace(text) == "" {
		if fromSource {
			return "", one
		}
		return src, one
	}
	size := d.sourceSize()
	if v := d.sizesValue(sizes); v > 0 {
		size = v
	}
	out, work := port.NewCells(), port.NewCells()
	b := []byte(text)
	n := srcset.SsParse(out, work, b, 0, int32(len(b)))
	// AND THE `src` IS A CANDIDATE TOO, at one times -- but only when the
	// set has no width descriptor and nothing already at one times, which
	// is HTML's own rule and is what stops `srcset="a 2x"` quietly
	// preferring `src` on a one-times device. It is APPENDED AS TEXT
	// because that is the one spelling `ss-parse` will read it back from,
	// and a `src` with a space in it has no such spelling -- so one is left
	// out rather than cut in half.
	if !fromSource && src != "" && len(strings.Fields(src)) == 1 &&
		!hasOneTimes(out, n) {
		b = []byte(text + ", " + src)
		n = srcset.SsParse(out, work, b, 0, int32(len(b)))
	}
	if n == 0 {
		if fromSource {
			return "", one
		}
		return src, one
	}
	i := srcset.SsPick(out, d.cfg.DevicePixelRatio, size)
	if i < 0 {
		return "", one
	}
	at := srcset.SsAt(out, i, srcset.SfUrlAt())
	span := srcset.SsAt(out, i, srcset.SfUrlSpan())
	return string(b[at : at+span]), srcset.SsDensityOf(out, i, size)
}

// hasOneTimes is HTML's test for whether `src` still belongs in the set: a
// width descriptor anywhere, or a candidate already at one times, and it
// does not.
func hasOneTimes(out *port.Cells, n int32) bool {
	for i := int32(0); i < n; i++ {
		if srcset.SsAt(out, i, srcset.SfKind()) == srcset.SsWidth() {
			return true
		}
		if srcset.SsAt(out, i, srcset.SfValue()) == srcset.SsOne() {
			return true
		}
	}
	return false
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
}

// FaceCount is how many `@font-face` rules the resolve phase filled.
func (d *Document) FaceCount() int { return len(d.faces) }

// FaceAt is one of them, in the order the document declared them.
func (d *Document) FaceAt(i int) (family string, upem int32, kind string) {
	if i < 0 || i >= len(d.faces) {
		return "", 0, ""
	}
	f := d.faces[i]
	return f.Family, f.UnitsPerEm, f.Kind
}

// FaceBytes is the sfnt of the ith face, which is what stage 2 shapes with.
func (d *Document) FaceBytes(i int) []byte {
	if i < 0 || i >= len(d.faces) {
		return nil
	}
	return d.faces[i].Sfnt
}

// decodes is whether this build can turn a `format()` code into an sfnt.
//
// THE HINT IS FOR PRUNING BEFORE THE FETCH, which is the whole of what
// `format()` is for: `url(a.woff2) format("woff2")` may be skipped without
// downloading it. `fontface/format-code` deliberately answers a CODE and
// leaves this decision to a caller, because what nome can decode is a fact
// about nome and it moves -- WOFF2 arrives when something decodes Brotli
// (P2.21b). D221 is that argument; this function is the caller it named.
func decodes(code int32) bool {
	switch code {
	case fontface.FmtNone(), fontface.FmtTruetype(), fontface.FmtOpentype(),
		fontface.FmtWoff():
		return true
	}
	// AND AN UNRECOGNISED FORMAT IS SKIPPED RATHER THAN TRIED, which is
	// CSS Fonts' own rule: a `format()` naming something the engine does
	// not know makes that source invalid. `fmt-unknown` lands here, and so
	// do woff2, collection, embedded and svg.
	return false
}

// sfntOf turns fetched bytes into an sfnt and says which container they came
// in, or "" for bytes that are not a font this build reads.
func sfntOf(b []byte) ([]byte, string) {
	if len(b) >= 4 && b[0] == 'w' && b[1] == 'O' && b[2] == 'F' && b[3] == 'F' {
		src := port.NewCells()
		for _, c := range b {
			port.CellsPush(src, int32(c))
		}
		out := port.NewCells()
		if woff.WoUnwrap(src, out, port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells()) != woff.WoOk() {
			return nil, ""
		}
		n := port.CellsLen(out)
		sfnt := make([]byte, n)
		for i := int32(0); i < n; i++ {
			sfnt[i] = byte(port.CellsAt(out, i))
		}
		return sfnt, "woff"
	}
	// AN sfnt IS ITS VERSION TAG: `\0\1\0\0` for TrueType outlines,
	// `OTTO` for CFF ones, `true` for the old Apple spelling. Anything
	// else is not one, which is the same answer `pngread` gives for bytes
	// that are not a PNG.
	if len(b) >= 4 {
		if b[0] == 0 && b[1] == 1 && b[2] == 0 && b[3] == 0 {
			return b, "sfnt"
		}
		if b[0] == 'O' && b[1] == 'T' && b[2] == 'T' && b[3] == 'O' {
			return b, "sfnt"
		}
		if b[0] == 't' && b[1] == 'r' && b[2] == 'u' && b[3] == 'e' {
			return b, "sfnt"
		}
	}
	return nil, ""
}

// descriptorOf is the token index of the named descriptor in an at-rule, or
// -1. A DESCRIPTOR IS NOT A PROPERTY (D220), so there is no property row to
// match and the name is compared as a spelled-out word.
func (s *Sheet) descriptorOf(rule, which int32) int32 {
	for d := sheet.RuleAt(s.Rules, rule, sheet.RfFirstDecl()); d >= 0; d = sheet.DeclAt(s.Decls, d, sheet.DfNext()) {
		t := sheet.DeclAt(s.Decls, d, sheet.DfName())
		if t < 0 {
			continue
		}
		at := port.CellsAt(s.Toks, t+1)
		end := at + port.CellsAt(s.Toks, t+2)
		if sheet.SpanWord(s.Src, at, end, sheet.DsSize(which), which) == 1 {
			return d
		}
	}
	return -1
}

// resolveFonts fills the font set SPEC §2.1 asks for: every `@font-face` the
// document declares, with the bytes stage 2 will need, so that stage 2 never
// has to fetch.
//
// THE SOURCES ARE TRIED IN WRITTEN ORDER AND THE FIRST THAT WORKS WINS,
// which is what the `src` list IS -- a preference order, which is why
// `fontface` records no rank beside it. A source pruned by `format()` costs
// no fetch at all, and one that is fetched and turns out not to be a font
// does not end the list either.
// resolveObjects fetches every `<object data>` and keeps only WHETHER it
// arrived. 15.4's condition for an `object` is about what the element
// REPRESENTS, which is a question about a fetch and not about a decode.
//
// AN `<object>` WITH NO `data` NEVER ENTERS THE SET, which is the right answer
// and not an oversight: an object naming nothing represents nothing.
func (d *Document) resolveObjects(res *resources.Resources) int {
	base := d.baseURL()
	got := 0
	type want struct {
		el  int32
		url string
	}
	var plan []want
	var settled []int32
	for _, el := range d.Elements() {
		if d.tagOf(el) != "object" {
			continue
		}
		data := d.Attr(el, "data")
		if data == "" {
			// AN `<object>` NAMING NOTHING REPRESENTS NOTHING, and that is
			// SETTLED rather than unanswered: there is no fetch to wait for.
			settled = append(settled, el)
			continue
		}
		u, _, ok := res.ResolveAgainst(base, data)
		if !ok {
			continue
		}
		plan = append(plan, want{el, u})
	}
	if d.objects == nil {
		d.objects = map[int32]bool{}
	}
	for _, el := range settled {
		if _, seen := d.objects[el]; !seen {
			d.objects[el] = false
		}
	}
	for _, w := range plan {
		out := res.Get(w.url)
		if out.Kind == resources.Deferred {
			// NOT YET (SPEC 5.3 rule 8): nothing is recorded either way, so a
			// later round asks again and the element stays what it was.
			d.deferred++
			continue
		}
		if out.Kind != resources.Found {
			// AND EVERY OTHER OUTCOME IS SETTLED: absent, denied, failed and a
			// URL that is not one all mean this object represents nothing.
			if _, seen := d.objects[w.el]; !seen {
				d.objects[w.el] = false
			}
			continue
		}
		if !d.objects[w.el] {
			d.objects[w.el] = true
			got++
		}
	}
	return got
}

func (d *Document) resolveFonts(res *resources.Resources) int {
	got := 0
	for _, s := range d.sheets {
		if !s.Loaded || s.Src == nil {
			continue
		}
		base := d.innerBase(s)
		n := sheet.RuleCount(s.Rules)
		for r := int32(0); r < n; r++ {
			if sheet.RuleAt(s.Rules, r, sheet.RfKind()) != sheet.RkAt() {
				continue
			}
			name := sheet.RuleAt(s.Rules, r, sheet.RfName())
			if name < 0 || sheet.AtIsFontFace(s.Src, s.Toks, name) != 1 {
				continue
			}
			if f := d.faceFrom(res, s, r, base); f != nil {
				d.faces = append(d.faces, f)
				got++
			}
		}
	}
	return got
}

// faceFrom is one `@font-face` rule filled, or nil when nothing in its `src`
// could be had.
func (d *Document) faceFrom(res *resources.Resources, s *Sheet, r int32, base string) *Face {
	sd := s.descriptorOf(r, sheet.DsSrc())
	if sd < 0 {
		return nil
	}
	family := ""
	if fd := s.descriptorOf(r, sheet.DsFamily()); fd >= 0 {
		family = s.declText(fd)
	}
	descr := family
	// AND ITS `unicode-range` AS A FIFTH PART (D916), which `fp-describe`
	// does not read and `fp-range-of` does.
	for _, which := range []int32{sheet.DsWeight(), sheet.DsStyle(), sheet.DsStretch(),
		sheet.DsUnicodeRange()} {
		descr += ";"
		if dd := s.descriptorOf(r, which); dd >= 0 {
			descr += s.declText(dd)
		}
	}
	list := port.NewCells()
	count := fontface.FfSrc(list, s.Src, s.Toks,
		sheet.DeclAt(s.Decls, sd, sheet.DfValue()),
		sheet.DeclAt(s.Decls, sd, sheet.DfValueEnd()))
	for i := int32(0); i < count; i++ {
		if fontface.SrcAt(list, i, fontface.SfOk()) != 1 {
			continue
		}
		// A `local()` IS NOT A FETCH AND IS NOT DONE, and skipping it is
		// the honest answer rather than the convenient one: it names a
		// face the SYSTEM has, and nome has no system font source yet
		// (P2.23). A page that writes `local(X), url(y)` gets `y`, which
		// is the fallback it wrote.
		if fontface.SrcAt(list, i, fontface.SfKind()) != fontface.SkUrl() {
			continue
		}
		if !decodes(fontface.SrcAt(list, i, fontface.SfFormat())) {
			continue
		}
		t := fontface.SrcAt(list, i, fontface.SfAt())
		if t < 0 {
			continue
		}
		at := fontface.TextAt(s.Toks, t)
		span := fontface.TextSpan(s.Toks, t)
		if span <= 0 {
			continue
		}
		ref := refText(s.Src, at, span)
		u, _, ok := res.ResolveAgainst(base, ref)
		if !ok {
			continue
		}
		if hit, seen := d.faceByURL[u]; seen {
			if hit.Kind == "" {
				continue
			}
			return &Face{Family: family, Sfnt: hit.Sfnt, Kind: hit.Kind,
				UnitsPerEm: hit.UnitsPerEm, Descr: descr}
		}
		out := res.Get(u)
		// NOT YET (SPEC 5.3 rule 8): nothing goes in faceByURL, so a later
		// round asks again.
		if out.Kind == resources.Deferred {
			d.deferred++
			continue
		}
		if out.Kind != resources.Found {
			continue
		}
		sfnt, kind := sfntOf(out.Bytes)
		f := &Face{Family: family, Sfnt: sfnt, Kind: kind, Descr: descr}
		if kind != "" {
			f.UnitsPerEm = metrics.UnitsPerEm(sfnt)
		}
		d.faceByURL[u] = f
		if kind == "" {
			continue
		}
		return f
	}
	return nil
}

// resolveImages fetches every `<img src>` and reads its header.
// Fetches every `<img src>` and reads its header.
//
// THE FIRST CALLER OF THE `Task` PORT, and it is three steps because SPEC 6's
// first rule demands it: a task is a pure function of IMMUTABLE INPUTS to owned
// output. So the phase splits into what can be a task and what cannot.
//
//  1. FETCH, SERIALLY. A resolver is the EMBEDDER'S code and nome does not know
//     whether it may be called from two goroutines -- the WASM and pod bindings'
//     resolvers read per-thread tables, and a C one takes a `void *user` nobody
//     promised was shared. So fetching stays on one goroutine. This is the honest
//     boundary: the parallelisable part of image resolution is the DECODE, not the
//     fetch.
//  2. DECODE, THROUGH THE PORT. `decodeImage` is a pure function of bytes, which is
//     what rule 1 asks for and what makes it safe to hand to four memory models.
//  3. PAIR EACH RESULT WITH ITS OWN SUBMISSION, which is rule 3 -- and the pairing
//     is the WHOLE of rule 3 here. I first wrote that the intern INDEX was what made
//     the order matter, because rule 7 hands the index out. A mutation said
//     otherwise: fetching in REVERSE mention order renumbers every image and changes
//     nothing, because the bundle's rows renumber again by first reference in element
//     order, on purpose, so a bundle never carries an interning accident. WHAT IS
//     OBSERVABLE IS WHICH BYTES A DECODED HEADER BELONGS TO.
//
// AND THE ORDER OF EVERY ANSWER IS UNCHANGED FROM THE SERIAL VERSION, which is the
// point: `bb repeat`'s fifth pass runs the corpus under both runners and requires one
// hash.//
// AND IT STAYS A CALLER THOUGH THE BENCHMARK SAYS PARALLEL LOSES. `bb bench-tasks`
// makes the parallel runner twice as slow over 4,096 images, because `pr_find` reaches
// IHDR on the first chunk and the work per unit is O(1) -- SPEC 6 has image decoding
// struck off its candidate list now. What this caller is FOR is the gate: serial is
// the default, so `TaskRun` here is a plain map and costs nothing, and it is the only
// thing that makes `bb repeat`'s fifth pass ask about real documents.
func (d *Document) resolveImages(res *resources.Resources) int {
	base := d.baseURL()
	// STEP 1a: which elements name what, in document order.
	type want struct {
		el  int32
		den int32
		url string
	}
	var plan []want
	for _, el := range d.Elements() {
		if d.tagOf(el) != "img" {
			continue
		}
		ref, den := d.pickSource(el)
		if ref == "" {
			continue
		}
		// AN `<img src>` IS WRITTEN IN THE DOCUMENT, so it resolves
		// against the document's base and not against any stylesheet.
		u, _, ok := res.ResolveAgainst(base, ref)
		if !ok {
			continue
		}
		plan = append(plan, want{el, den, u})
	}
	// STEP 1b: FETCH, serially, the URLs not already interned -- in FIRST-MENTION
	// order, which is the order the serial version interned them in.
	type got struct {
		url   string
		bytes []byte
	}
	var fetch []got
	for _, w := range plan {
		if _, seen := d.imgByURL[w.url]; seen {
			continue
		}
		// AND THE SAME URL TWICE IS FETCHED ONCE. A COST GUARD AND NOT A
		// CORRECTNESS ONE, and a mutation proved which: without it the bytes are
		// interned twice, the second write wins, and both elements still share one
		// image -- so the bundle is identical. What it costs is a second copy of a
		// possibly large image and a second decode task, which no gate can see.
		dup := false
		for _, f := range fetch {
			if f.url == w.url {
				dup = true
			}
		}
		if dup {
			continue
		}
		out := res.Get(w.url)
		// NOT YET (SPEC 5.3 rule 8), so NOTHING IS INTERNED and the deferral is
		// counted. Interning an absent image would be indistinguishable from an
		// image that was fetched and is not one, which is a real answer this
		// document does not have yet.
		if out.Kind == resources.Deferred {
			d.deferred++
			continue
		}
		if out.Kind != resources.Found {
			continue
		}
		fetch = append(fetch, got{w.url, out.Bytes})
	}
	// STEP 2: DECODE, through the port.
	decoded := port.TaskRun(len(fetch), func(i int) any {
		return decodeImage(fetch[i].bytes)
	})
	// STEP 3: INTERN IN SUBMISSION ORDER.
	for i, f := range fetch {
		im := decoded[i].(*Image)
		im.Bytes = f.bytes
		d.imgByURL[f.url] = im
	}
	n := 0
	for _, w := range plan {
		if im, seen := d.imgByURL[w.url]; seen {
			d.images[w.el] = im
			d.imgDensity[w.el] = w.den
			n++
		}
	}
	return n
}

// What an image's HEADER says: its kind, its width and its height.
//
// A FREE FUNCTION AND A PURE ONE, which is what lets it be a task (SPEC 6 rule 1):
// bytes in, owned answer out, nothing captured and nothing shared. Both the serial
// `imageAt` and the parallel step in `resolveImages` call it, so the two cannot
// disagree about what a header says.
//
// AND BYTES THAT ARE NOT AN IMAGE ANSWER AN EMPTY KIND rather than nothing, because
// "fetched and not an image" is a different fact from "not fetched" -- the caller
// interns the first and counts the second as absent.
//
// IT DOES NOT SET `Bytes`, and that is the rule 1 discipline showing through: the
// task's output is OWNED, and handing it the slice to keep would make two owners of
// one array. The caller attaches the bytes when it interns.
func decodeImage(b []byte) *Image {
	im := &Image{}
	if pngread.PrSignature(b) == 1 {
		im.Kind = "png"
		im.Width = pngread.PrWidth(b)
		im.Height = pngread.PrHeight(b)
	} else if jpeg.JgStart(b) >= 0 {
		im.Kind = "jpeg"
		im.Width = jpeg.JgWidth(b)
		im.Height = jpeg.JgHeight(b)
	}
	return im
}

// spliceImports puts a placeholder in front of `at` for every `@import` the
// sheet names, in the order it named them.
func (d *Document) spliceImports(res *resources.Resources, at int,
	s *Sheet) int {
	var made []*Sheet
	for r := int32(0); r < sheet.RuleCount(s.Rules); r++ {
		if sheet.RuleAt(s.Rules, r, sheet.RfKind()) != sheet.RkAt() {
			continue
		}
		if sheet.AtIsImport(s.Src, s.Toks, sheet.RuleAt(s.Rules, r, sheet.RfName())) != 1 {
			continue
		}
		t := sheet.ImportRef(s.Src, s.Toks, s.Rules, r)
		if t < 0 {
			continue
		}
		span := sheet.RefSpan(s.Src, s.Toks, t)
		if span <= 0 {
			continue
		}
		// `supports()` IS STATIC, so a false one means the import is never
		// PERFORMED -- there is nothing to fetch and nothing to keep. A
		// condition that does not parse invalidates the whole rule, which
		// is the same action for a different reason.
		if sat := sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
			sheet.IpSupportsAt()); sat >= 0 {
			send := sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
				sheet.IpSupportsEnd())
			if supportsOK(s.Src, s.Toks, sat, send) != 1 {
				continue
			}
		}
		start := sheet.RefAt(s.Src, s.Toks, t)
		ref := refText(s.Src, start, span)
		// A CYCLE IS IGNORED AND NOT FOLLOWED, which is CSS's own rule: an
		// `@import` naming a sheet already in the chain this one was
		// reached through is not performed. `a.css` importing itself is
		// legal CSS to WRITE, and a bound on how many sheets a document may
		// have would stop it at the wrong place and for the wrong reason.
		base := d.innerBase(s)
		if u, _, ok := res.ResolveAgainst(base, ref); ok && inChain(s.Chain, u) {
			continue
		}
		chain := s.Chain
		if u, _, ok := res.ResolveAgainst(base, ref); ok {
			chain = append(append([]string{}, s.Chain...), u)
		}
		made = append(made, &Sheet{
			Rules: port.NewCells(), Decls: port.NewCells(),
			Sels: port.NewCells(), Toks: port.NewCells(),
			Owner: port.NewCells(), Applies: port.NewCells(),
			Origin: s.Origin, Ctx: s.Ctx, Tree: s.Tree,
			Href:  ref,
			Base:  base,
			Layer: d.importLayer(s, r),
			Media: tokenText(s.Src, s.Toks,
				sheet.ImportPart(s.Src, s.Toks, s.Rules, r, sheet.IpMediaAt()),
				sheet.ImportPart(s.Src, s.Toks, s.Rules, r, sheet.IpMediaEnd())),
			Chain: chain,
		})
	}
	if len(made) == 0 {
		return 0
	}
	rest := append([]*Sheet{}, d.sheets[at:]...)
	d.sheets = append(append(d.sheets[:at], made...), rest...)
	return len(made)
}

// supportsOK answers an `@import`'s `supports()`: 1, 0, or -1 for one that
// does not parse.
//
// TWO GRAMMARS AND NOT ONE. css-cascade writes it
// `supports( [ <supports-condition> | <declaration> ] )`, so
// `supports(display: flex)` is a BARE declaration where
// `@supports (display: flex)` is a parenthesised condition -- and the
// condition parser refuses the bare form, correctly. So the condition is
// tried first and a declaration is what "does not parse" means here.
func supportsOK(src []byte, toks *port.Cells, from, to int32) int32 {
	if got := supports.SupportsCondition(port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), src, toks, from, to); got >= 0 {
		return got
	}
	return supports.DeclValue(port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		src, toks, from, to)
}

// tokenText is the source a token range covers, or "".
func tokenText(src []byte, toks *port.Cells, from, to int32) string {
	if from < 0 || to <= from {
		return ""
	}
	start := port.CellsAt(toks, from+1)
	end := start
	for i := from; i < to; i += 3 {
		if e := port.CellsAt(toks, i+1) + port.CellsAt(toks, i+2); e > end {
			end = e
		}
	}
	return strings.TrimSpace(string(src[start:end]))
}

// refText answers what a `url()` or a string REFERS TO -- its CSS escapes
// decoded -- rather than the bytes as written. CSS Syntax decodes an escape
// when it tokenises, so `url(a\.css)` refers to `a.css`; slicing the source
// hands the backslash to the URL parser, which then percent-encodes it. See
// D556.
func refText(src []byte, from, span int32) string {
	if span <= 0 {
		return ""
	}
	out := port.NewCells()
	n := csstokens.TextDecode(src, from, from+span, out)
	r := make([]rune, 0, n)
	for i := int32(0); i < n; i++ {
		r = append(r, rune(port.CellsAt(out, i)))
	}
	return string(r)
}

func inChain(chain []string, u string) bool {
	for _, c := range chain {
		if c == u {
			return true
		}
	}
	return false
}

// importLayer is the layer an `@import` brings its sheet into: -1 for none,
// a fresh anonymous one for `layer`, and the named path for `layer(a.b)`.
//
// DECLARED IN THE IMPORTING SHEET'S ORIGIN, under the layer the `@import`
// itself is in -- which for a top-level `@import` is the sheet's own, and a
// sheet that is nobody's import has none. That is the whole of what
// "declares a layer from the importing sheet" means: the name is the
// importer's to give and the imported rules are inside it without saying so.
func (d *Document) importLayer(s *Sheet, r int32) int32 {
	kind := sheet.ImportPart(s.Src, s.Toks, s.Rules, r, sheet.IpLayerKind())
	if kind == 0 {
		return -1
	}
	d.layerArenas(s.Origin)
	parent := s.Layer
	if kind == 1 {
		return layers.LyAnon(d.lys[s.Origin], d.lyText[s.Origin], s.Src,
			parent)
	}
	from := sheet.ImportPart(s.Src, s.Toks, s.Rules, r, sheet.IpLayerAt())
	to := sheet.ImportPart(s.Src, s.Toks, s.Rules, r, sheet.IpLayerEnd())
	if from < 0 || to <= from {
		// `layer()` WITH NOTHING IN IT IS NOT A LAYER. The grammar wants a
		// name, so this is a malformed `@import` -- and CSS drops one of
		// those entirely rather than importing it unlayered.
		return -2
	}
	return layers.LyPath(d.lys[s.Origin], d.lyText[s.Origin], s.Src, s.Toks,
		from, to, parent)
}

// mediaMatches asks whether a media query list matches this document's
// medium. A list that does not parse becomes `not all` -- Media Queries 4
// says so in those words -- which does not match.
func (d *Document) mediaMatches(list string) bool {
	mb := []byte(list)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, mb)
	prog := port.NewCells()
	media.ParseMedia(prog, port.NewCells(), port.NewCells(), mb, toks, 0,
		port.CellsLen(toks))
	return media.Matches(port.NewCells(), prog, d.medium(),
		d.lengthContext()) == 1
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

// buildSheet is everything that happens to a sheet's bytes, split out
// because the resolve phase does it to a placeholder that is ALREADY in the
// list -- appending it there would put a linked sheet after every inline one
// and lose the order the document wrote.
func (d *Document) buildSheet(e *Engine, s *Sheet) {
	src := s.Src
	origin := s.Origin
	csstokens.CssTokenize(s.Toks, src)
	// THE LEXICON, AND IT GOES ON AFTER TOKENIZING. `nome.shorthand` needs
	// bytes for text a shorthand's longhands require and the sheet may not
	// contain -- `flex: 1` wants `flex-basis: 0%` -- and it gets them by
	// having the BLOB carry them rather than by growing a token. Appending
	// cannot move what is already there, so every offset the tokenizer just
	// wrote is still the byte it was, and nothing tokenizes the bytes that
	// arrive afterwards. kin owns what they say; this owns the copy.
	if shorthand.SynBase(src) < 0 {
		for _, c := range shorthand.SynText {
			src = append(src, byte(c))
		}
		s.Src = src
	}
	sheet.Build(s.Rules, s.Decls, s.Sels, port.NewCells(), port.NewCells(),
		port.NewCells(), src, s.Toks)
	// `@property` FIRST, BEFORE THE PRUNE, which is the one of these five
	// that does not want to come after it: a descriptor is not a property,
	// so the prune drops `syntax`, `initial-value` and `inherits` as unknown
	// properties -- right for a style rule, and it would leave nothing to
	// register.
	custom.CpRegister(d.cnames, d.ctext, s.Rules, s.Decls, src, s.Toks)
	// THE ORDER OF THESE FOUR IS LOAD-BEARING and each one says why in its
	// own file: prune first so a dropped declaration never gets a custom key
	// (D214) nor gets spread over four longhands (D175), then key the custom
	// properties, then expand the shorthands, then mark the conditions.
	values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		s.Rules, s.Decls, src, s.Toks)
	custom.CpScan(d.cnames, d.ctext, s.Decls, s.Rules, src, s.Toks)
	shorthand.ShExpand(s.Rules, s.Decls, port.NewCells(), s.Toks,
		s.Src, port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells())
	conds.CdMark(s.Applies, s.Rules, src, s.Toks,
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		d.medium(), d.lengthContext(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	d.layerArenas(origin)
	layers.LyScan(d.lys[origin], d.lyText[origin], s.Owner, s.Rules,
		src, s.Toks, s.Layer)
	// AN `@import`'s MEDIA LIST IS A MARK AND NOT A PRUNE, which is D216's
	// rule one level up: the medium is not a property of a SHEET either, so
	// a sheet whose list does not match is still parsed, still in the list
	// and still in the cascade's order -- it simply applies nothing. The
	// same parsed stylesheet asked about a page and a screen is the case
	// this protects.
	if s.Media != "" && !d.mediaMatches(s.Media) {
		for i := int32(0); i < port.CellsLen(s.Applies); i++ {
			port.CellsSet(s.Applies, i, 0)
		}
	}
}

func (d *Document) medium() *port.Cells {
	c := port.NewCells()
	// EVERY SLOT STARTS ABSENT, AND ABSENT IS -1. `media/feature-truth`
	// says so in as many words -- "a medium with no value for a feature
	// answers -1, and every test against it is false rather than unknown"
	// -- and this had been filling them with ZERO, which is a VALUE.
	//
	// Zero is a different answer for every kind and wrong in each: a
	// keyword feature answered the spec's FIRST alternative, so
	// `(orientation: portrait)` was true on a landscape page; a boolean
	// answered false, so `(color)` said a colour engine was monochrome;
	// and a length answered a zero-width device.
	for i := int32(0); i < media.MediaSize(); i++ {
		port.CellsPush(c, -1)
	}
	set := func(name string, v int32) {
		nb := []byte(name)
		if r := media.FeatureRow(nb, 0, int32(len(nb))); r >= 0 {
			port.CellsSet(c, r*media.McStride(), v)
		}
	}
	// A KEYWORD IS NAMED, NOT NUMBERED. A medium supplies a keyword by its
	// POSITION in the spec's own list, which is what keeps the word from
	// being spelled on both sides -- but a position typed here would drift
	// the moment webref reordered an alternative, silently and in a
	// direction nothing would notice.
	key := func(name, word string) {
		nb := []byte(name)
		r := media.FeatureRow(nb, 0, int32(len(nb)))
		if r < 0 {
			return
		}
		wb := []byte(word)
		k := media.KeywordCode(wb, 0, int32(len(wb)), r)
		if k < 0 {
			return
		}
		port.CellsSet(c, r*media.McStride(), k)
	}
	// A RATIO IS A QUOTIENT AND NOT A PAIR, at a millionth, for the reason
	// `ratio-at` gives: cross-multiplying two ratios at any useful scale
	// does not fit an i32. In int64 here and narrowed once, because
	// 800px at a sixty-fourth times a million is eleven digits.
	ratio := func(name string, w, h int32) {
		if h <= 0 {
			return
		}
		nb := []byte(name)
		if r := media.FeatureRow(nb, 0, int32(len(nb))); r >= 0 {
			q := int64(w) * 1000000 / int64(h)
			port.CellsSet(c, r*media.McStride(), int32(q))
		}
	}
	w, h := d.cfg.ViewportWidth, d.cfg.ViewportHeight
	set("width", w)
	set("height", h)
	set("device-width", w)
	set("device-height", h)
	// DERIVED FROM THE TWO ABOVE, because they are the same fact asked a
	// different way -- and an engine that answered `portrait` for an
	// 800x600 page while answering 800 for its width would be disagreeing
	// with itself.
	ratio("aspect-ratio", w, h)
	ratio("device-aspect-ratio", w, h)
	if w > h {
		key("orientation", "landscape")
	} else {
		key("orientation", "portrait")
	}
	// THE RESOLUTION IS THE CONFIG'S DEVICE PIXEL RATIO, which is the same
	// number `srcset` and `image-set()` choose against. They had disagreed:
	// a two-times config picked the 2x image and answered `false` to
	// `(min-resolution: 2dppx)`, which is one config value contradicting
	// itself in one document.
	// AND THE TWO COUNT IT DIFFERENTLY, which is the part to get right:
	// `srcset` holds a density at a MILLIONTH and `media/res-dppx` reads
	// one in 1024ths of a dot per pixel, so the number has to be converted
	// rather than passed. Handing `srcset`'s across unchanged makes a
	// two-times device answer two THOUSAND dots per pixel, and every
	// `min-resolution` query true.
	dpr := d.cfg.DevicePixelRatio
	if dpr <= 0 {
		dpr = srcset.SsOne()
	}
	set("resolution", int32(int64(dpr)*1024/int64(srcset.SsOne())))
	// WHAT NOME IS: a colour engine that paints pages and runs no script.
	// Each of these is a fact about the engine rather than a default, and
	// every one of them is wrong as zero -- `(color)` false says
	// monochrome, and `(scripting)` zero is whatever the spec listed first.
	set("color", 8)
	set("color-index", 0)
	set("monochrome", 0)
	set("grid", 0)
	set("horizontal-viewport-segments", 1)
	set("vertical-viewport-segments", 1)
	key("update", "none")
	key("overflow-block", "paged")
	key("overflow-inline", "none")
	key("scripting", "none")
	key("hover", "none")
	key("any-hover", "none")
	key("pointer", "none")
	key("any-pointer", "none")
	key("color-gamut", "srgb")
	key("video-color-gamut", "srgb")
	key("dynamic-range", "standard")
	key("video-dynamic-range", "standard")
	key("forced-colors", "none")
	key("inverted-colors", "none")
	key("environment-blending", "opaque")
	key("nav-controls", "none")
	key("prefers-color-scheme", "light")
	key("ua-color-scheme", "light")
	key("prefers-contrast", "no-preference")
	key("prefers-reduced-data", "no-preference")
	key("prefers-reduced-motion", "no-preference")
	key("prefers-reduced-transparency", "no-preference")
	// AND `scan` AND `display-mode` ARE LEFT ABSENT, deliberately: `scan`
	// applies to tv and nome is not one, `display-mode` is a web app
	// manifest's answer. Absent is the right answer for both and is what
	// they now get -- every test against them is false, which is the
	// example `feature-truth`'s own comment uses.
	port.CellsSet(c, media.MediaTypeSlot(), media.McPrint())
	return c
}

func (d *Document) lengthContext() *port.Cells {
	c := port.NewCells()
	cssvalues.CtxFill(c, d.cfg.RootFontSize, d.cfg.RootFontSize,
		0, 0, 0, 0, d.cfg.ViewportWidth, d.cfg.ViewportHeight, 0)
	return c
}

// cascade fills the style arena for every element and every property any
// sheet declares.
//
// EVERY ELEMENT, because inheritance reads across them, and every custom
// property, because a `var()` in any declaration may read one.
// AND IT DROPS THE PSEUDO-ELEMENTS' ARENAS, which is what keeps a cascaded
// answer from outliving the cascade that made it. `pseudoStyle` keeps what it
// built (D773) and the resolve phase runs the cascade AGAIN when a `<link>`
// brought sheets -- so a `::before` asked about before that would be answered
// from the arena the first cascade made, which is the staleness nothing would
// notice. The element arena is rebuilt in place by `cascadeAs`; these are the
// ones that have to be forgotten.
func (e *Engine) cascade(d *Document) {
	for code := range d.pstyle {
		delete(d.pstyle, code)
	}
	e.cascadeAs(d, -1, nil)
}

// cascadeAs is that, for an ELEMENT or for one of its PSEUDO-ELEMENTS.
//
// `want` IS -1 FOR THE ELEMENT and a pseudo-element code otherwise, which is
// `cc-collect-as`'s own parameter and the only thing that changes about the
// collect. css-cascade says the cascade runs per element AND per
// pseudo-element, and `cc-collect-as` has taken which one since D732 with no
// caller but a gate harness -- so this is that caller (D773).
//
// THREE THINGS DIFFER AND EACH SAYS WHY. A `style` ATTRIBUTE IS THE ELEMENT'S,
// so a pseudo pass collects no inline declarations: `style="color: red"` on a
// `<p>` says nothing about that `<p>`'s `::before`. THE WRITING MODE IS THE
// ELEMENT'S TOO -- a pseudo-element inherits it, and the logical fold needs a
// mode before any winner is asked for, so a pseudo pass reads what the element
// pass recorded rather than resolving one of its own. And the rows go to the
// arena the caller names, because a pseudo-element's cascade is its own: a
// candidate arena holding both would have no way to say which was which, and
// neither would a style arena.
func (e *Engine) cascadeAs(d *Document, want int32, into *port.Cells) {
	style := d.style
	if want >= 0 {
		style = into
		port.CellsDrop(style, 0)
	}
	// THE ARENA IS EMPTIED FIRST, because the cascade can RUN TWICE: the
	// resolve phase brings sheets the expansion did not have and ends by
	// cascading again. Appending to what was there left every earlier
	// winner in place, and `sv-find` answers the FIRST row it matches -- so
	// a linked sheet could add a property nothing had declared (and be
	// seen) while losing every property the old run had already decided
	// (and be invisible). That is the worst shape a staleness bug has: it
	// half works.
	if want < 0 {
		port.CellsDrop(d.style, 0)
		port.CellsDrop(d.styleIndex, 0)
		// AND THE FONT SIZES THE OLD ARENA ANSWERED (D902).
		d.fsizes = nil
		// AND THE INLINE STORE WITH THEM, for the same reason: the indices
		// in the style arena point into it, so a store that survived a
		// re-cascade would be read through indices the new pass never
		// issued.
		//
		// AND A PSEUDO PASS CLEARS NEITHER, because it is not a re-cascade:
		// it reads the element pass's inline store by index (a candidate's
		// `which` may name one) and writes into an arena of its own.
		d.inline = nil
	}
	for o, ly := range d.lys {
		layers.LyOrder(ly, d.ords[o])
	}
	docEl := d.Root
	for c := dom.FirstChild(d.Nodes, d.Root); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
		if dom.NodeAt(d.Nodes, c, dom.NfKind()) == dom.NkElement() {
			docEl = c
			break
		}
	}
	// THE `style` ATTRIBUTES ARE BUILT BEFORE THE PROPERTY LIST IS ASKED
	// FOR, and that ordering is the whole of D577: the walk only asks about
	// properties something DECLARES, and an attribute declares. Building
	// them here rather than inside the walk also costs nothing -- an
	// attribute does not depend on the cascade.
	inlineOf := map[int32]int32{}
	for _, el := range d.Elements() {
		if want >= 0 {
			// A PSEUDO PASS COLLECTS NO INLINE DECLARATIONS, so it builds
			// none: `style="color: red"` on a `<p>` says nothing about that
			// `<p>`'s `::before`, and building the sheets again would append
			// a second copy to the store the element pass filled.
			break
		}
		v := d.attr(el, "style")
		if strings.TrimSpace(v) == "" {
			continue
		}
		ab := []byte(v)
		is := &Sheet{Src: ab, Rules: port.NewCells(),
			Decls: port.NewCells(), Sels: port.NewCells(),
			Toks: port.NewCells(), Owner: port.NewCells(),
			Applies: port.NewCells(), Origin: cascade.OrAuthor(),
			Inline: true}
		csstokens.CssTokenize(is.Toks, ab)
		// THE LEXICON, exactly as `buildSheet` gives it to a sheet's bytes
		// (D608): an attribute is a sheet for this purpose too, and a
		// shorthand expanded below reads text the attribute may not
		// contain -- `style="flex: 1"` wants `0%`.
		if shorthand.SynBase(ab) < 0 {
			for _, c := range shorthand.SynText {
				ab = append(ab, byte(c))
			}
			is.Src = ab
		}
		is.at = sheet.BuildStyle(is.Rules, is.Decls, is.Sels,
			port.NewCells(), port.NewCells(), port.NewCells(), ab, is.Toks)
		// THE SAME VALIDITY PASS EVERY SHEET GETS. An attribute is not a
		// place where an invalid declaration becomes valid, and skipping it
		// would let `style="width: 1s"` reach the cascade where
		// `p { width: 1s }` cannot (D564).
		values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			is.Rules, is.Decls, ab, is.Toks)
		// AND THE SHORTHANDS, WHICH WERE NEVER EXPANDED HERE AT ALL. An
		// attribute is not a place where `margin: 1px 2px` means something
		// different from what it means in a rule, and until this line it
		// reached the cascade as one declaration of a property no consumer
		// asks about -- so `style="margin: 1px"` set no margin. AFTER the
		// prune, for the reason `buildSheet`'s own order is in that order:
		// a declaration whose value its property cannot take is dropped
		// before it can be spread over four longhands (D175).
		shorthand.ShExpand(is.Rules, is.Decls, port.NewCells(), is.Toks,
			ab, port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells())
		inlineOf[el] = int32(len(d.inline))
		d.inline = append(d.inline, is)
	}
	props := d.declaredProperties()
	// `:defined` READS THIS, and it used to read an EMPTY arena -- so
	// every custom element answered undefined however it was registered,
	// and `x-card:not(:defined)` matched a card the engine had just
	// expanded. That is the exact opposite of what SPEC §2.0.1 calls the
	// whole point of the idiom.
	reg := e.definedRegistry(d)
	// THE WRITING MODE EACH ELEMENT RESOLVES ITS LOGICAL NAMES THROUGH.
	// Both properties INHERIT, so this is a walk in document order with the
	// parent's answer standing when the element declares nothing.
	wmRow := propname.PropertyRow([]byte("writing-mode"), 0, 12)
	dirRow := propname.PropertyRow([]byte("direction"), 0, 9)
	wmOf := map[int32]int32{}
	dirOf := map[int32]int32{}
	if want >= 0 {
		// THE ELEMENT PASS'S ANSWERS, because a pseudo-element inherits the
		// two and the fold needs them before any winner is asked for.
		wmOf, dirOf = d.wmOf, d.dirOf
	}
	for _, el := range d.Elements() {
		cand := port.NewCells()
		for i, s := range d.sheets {
			cascade.CcCollectAs(cand, s.Rules, s.Decls, s.Sels, d.Nodes,
				d.Attrs, d.Text, s.Src, s.Toks, port.NewCells(), s.Owner,
				d.ords[s.Origin], s.Applies, el, docEl, d.SlotOf, reg,
				s.Tree-1, int32(i), s.Origin, s.Ctx, want)
		}
		// THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing and
		// says something: an inline declaration wins its tier on the style
		// BIT rather than on the row index, so putting it where the index
		// most favours it is the arrangement that would hide a missing bit.
		// `cascade/cc-inline` has been written and proved by eleven rows of
		// `test/cascade` since it was added, and no host had ever called it
		// -- `collectSheets` switches on `tagOf`, so it collected the
		// `<style>` ELEMENT and never the attribute. D569.
		if k, ok := inlineOf[el]; ok {
			is := d.inline[k]
			cascade.CcInline(cand, is.Rules, is.Decls, is.at,
				int32(len(d.sheets))+k, 0)
		}
		if want >= 0 {
			// THE MODE AND THE DIRECTION ARE THE ELEMENT'S, and the fold
			// below is the only thing that reads them here.
			cascade.CcFoldLogical(cand, wmOf[el], dirOf[el])
			for _, row := range props {
				if w := cascade.CcWinner(cand, row); w >= 0 {
					d.addTo(style, el, row,
						cascade.CandAt(cand, w, cascade.CfOrigin()), 1, w,
						cand)
				}
			}
			continue
		}
		// A LOGICAL NAME IS FOLDED ONTO ITS PHYSICAL ONE BEFORE ANY WINNER
		// IS ASKED FOR, which is what lets `cc-beats` compare the two by
		// declaration order -- CSS Logical 4.1's rule, got for nothing. It
		// cannot run inside the cascade that produces `writing-mode`, so it
		// runs between the collect and the winners. D561.
		parent := dom.NodeAt(d.Nodes, el, dom.NfParent())
		mode, dir := wmOf[parent], dirOf[parent]
		if w := cascade.CcWinner(cand, wmRow); w >= 0 {
			mode = wmCode(d.sheetAt(cascade.CandAt(cand, w,
				cascade.CfSheet())).declText(cascade.CandAt(cand, w,
				cascade.CfDecl())))
		}
		if w := cascade.CcWinner(cand, dirRow); w >= 0 {
			dir = dirCode(d.sheetAt(cascade.CandAt(cand, w,
				cascade.CfSheet())).declText(cascade.CandAt(cand, w,
				cascade.CfDecl())))
		}
		wmOf[el], dirOf[el] = mode, dir
		d.wmOf, d.dirOf = wmOf, dirOf
		cascade.CcFoldLogical(cand, mode, dir)
		for _, row := range props {
			if w := cascade.CcWinner(cand, row); w >= 0 {
				d.add(el, row, cascade.CandAt(cand, w, cascade.CfOrigin()),
					1, w, cand)
			}
			for o := int32(0); o <= cascade.OrAuthor(); o++ {
				if w := cascade.CcWinnerIn(cand, row, o); w >= 0 {
					d.add(el, row, o, 0, w, cand)
				}
			}
			// AND EACH LAYER'S OWN WINNER, which is `revert-layer`'s the
			// way the origin's own winner is `revert`'s. A layer is a
			// RANK, so one row per layer is one row per distinct rank.
			for i := int32(0); i < cascade.CandCount(cand); i++ {
				if cascade.CandAt(cand, i, cascade.CfProp()) != row {
					continue
				}
				k := cascade.CandAt(cand, i, cascade.CfRank())
				if cascade.CcWinnerAt(cand, row, k) != i {
					continue
				}
				d.add(el, row, cascade.CandAt(cand, i, cascade.CfOrigin()),
					2, i, cand)
			}
		}
	}
	if want >= 0 {
		// A PSEUDO ARENA GETS NO INDEX, because nothing walks it: the index
		// is a chain for `cv-specified`'s inheritance walk, and what reads
		// this arena is `sv-find` with an empty index -- the scan, which is
		// the same answer by `sv-agree`'s own law.
		return
	}
	computed.SvIndex(d.style, d.styleIndex)
}

// declaredProperties is every property key any sheet mentions. Collecting
// only what is declared keeps the style arena the size of the stylesheets
// rather than the size of the property table times the document.
// AND THE `style` ATTRIBUTES, which is why they are built before this is
// asked. A property declared ONLY in an attribute used to be declared
// nowhere: `<p style="color: teal">` with no stylesheet mentioning `color`
// produced no style row at all, because this list is what the walk asks for
// and it read `d.sheets` alone. D569 wired the attribute into the cascade and
// the cascade was never asked about it. D577.
func (d *Document) declaredProperties() []int32 {
	seen := map[int32]bool{}
	var out []int32
	for _, s := range append(append([]*Sheet{}, d.sheets...), d.inline...) {
		n := sheet.DeclCount(s.Decls)
		for i := int32(0); i < n; i++ {
			p := sheet.DeclAt(s.Decls, i, sheet.DfProp())
			if p == -1 || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	// AND EVERY PHYSICAL PROPERTY A DECLARED LOGICAL ONE CAN BECOME.
	//
	// `cc-fold-logical` rewrites a logical candidate onto its PHYSICAL row
	// before any winner is asked for, so `#c { margin-block-start: 5px }`
	// produces a candidate for `margin-top` -- and this list is what the
	// walk asks for. A sheet that declares only the logical name therefore
	// declared `margin-top` nowhere, the walk never asked, and
	// `Value(el, "margin-top")` answered the initial value.
	//
	// D577 ONE STEP ALONG, and hidden for the same reason: every case
	// anyone had written also declared the physical name somewhere, because
	// `margin: 1px 2px` expands to all four. `bb driverdocs computed` found
	// it on the one case that does not. D598.
	//
	// ALL TEN COMBINATIONS AND NOT THE ELEMENT'S OWN, because this list is
	// built once for the whole document and the mode and direction are per
	// ELEMENT. Ten lookups per logical property, into a set.
	for _, p := range append([]int32{}, out...) {
		lg := logical.LgOfRow(p)
		if lg < 0 {
			continue
		}
		for mode := int32(0); mode < 5; mode++ {
			for dir := int32(0); dir < 2; dir++ {
				q := logical.LgPhysicalRow(lg, mode, dir)
				if q < 0 || seen[q] {
					continue
				}
				seen[q] = true
				out = append(out, q)
			}
		}
	}
	return out
}

func (d *Document) add(el, row, origin, overall, w int32, cand *port.Cells) {
	d.addTo(d.style, el, row, origin, overall, w, cand)
}

// addTo is that, into the arena a caller names -- which is the document's own
// for the element cascade and a pseudo-element's for one of those.
func (d *Document) addTo(style *port.Cells, el, row, origin, overall,
	w int32, cand *port.Cells) {
	which := cascade.CandAt(cand, w, cascade.CfSheet())
	decl := cascade.CandAt(cand, w, cascade.CfDecl())
	computed.SvAdd(style, el, row, origin, overall, which, decl,
		d.wideOf(which, decl), cascade.CandAt(cand, w, cascade.CfRank()))
}

// pseudoCode is the code `nome.selectors` gives a pseudo-element's name, and
// -1 for a name that is not one of the five it has.
//
// THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's division
// for a medium and D561's for a writing mode: a number typed here would drift
// the moment the table was reordered, and a name does not.
func pseudoCode(name string) int32 {
	switch strings.TrimSpace(strings.ToLower(name)) {
	case "before":
		return selectors.PsBefore()
	case "after":
		return selectors.PsAfter()
	case "first-line":
		return selectors.PsFirstLine()
	case "first-letter":
		return selectors.PsFirstLetter()
	case "marker":
		return selectors.PsMarker()
	}
	return -1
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
	code := pseudoCode(pseudo)
	if code < 0 {
		return nil
	}
	if s, ok := d.pstyle[code]; ok {
		return s
	}
	s := port.NewCells()
	e.cascadeAs(d, code, s)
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
	row := d.propRow(property)
	if row == noRow {
		return ""
	}
	// A PSEUDO-ELEMENT THIS BUILD DOES NOT HAVE HAS NO VALUE TO ANSWER, which
	// is SPEC's rule for a name that is not a property, applied to a name that
	// is not a pseudo-element: `value` answers TEXT, so the answer for "there
	// is no value" is no text, and a sentinel would be a value.
	//
	// WITHOUT THIS, `pseudoCode` MAPS AN UNKNOWN NAME TO -1 AND -1 ALREADY
	// MEANS THE ELEMENT ITSELF, so the call fell through to `initialText(row)`
	// and `::placeholder`'s `content` answered `normal` -- a fact about a box
	// that cannot exist. THREE HOSTS DID THIS AND RUST DID NOT, and no gate
	// asked: agreement between three arms is not correctness, which is the
	// lesson of this session twice over.
	if pseudoCode(pseudo) < 0 {
		return ""
	}
	text, ok := d.pseudoResolve(e, el, pseudo, row, 0)
	if ok {
		return text
	}
	// THE GUARANTEED-INVALID VALUE IS EMPTY FOR A CUSTOM PROPERTY and the
	// initial value for every other, which is `Value`'s own rule.
	if custom.CpIsCustom(row) == 1 {
		return ""
	}
	return initialText(row)
}

// pseudoResolve is that as the substitution sees it: the text and whether
// there is one.
//
// FIVE ANSWERS AND EACH IS A SENTENCE. A pseudo-element's own winning
// declaration is its value; `initial` is the initial value; `inherit` is the
// ELEMENT's computed value; `unset` is one or the other by whether the
// property inherits; and `revert` rolls back within the pseudo-element's own
// arena, which `cv-specified` does -- with the answer FILTERED to rows of this
// element, because a row belonging to an ancestor is that ancestor's
// pseudo-element and not an origin below this one.
//
// AND NOTHING DECLARED IS THE SIXTH, which is the common case and the reason
// this exists: the property inherits or it does not.
func (d *Document) pseudoResolve(e *Engine, el int32, pseudo string,
	row int32, depth int) (string, bool) {
	if depth > 32 {
		return "", false
	}
	style := d.pseudoStyle(e, pseudo)
	if style == nil {
		return "", false
	}
	own := computed.SvFind(style, port.NewCells(), el, row, 0, 1)
	if own < 0 {
		return d.inheritedInto(e, el, row, depth)
	}
	switch computed.SvAt(style, own, computed.VfWide()) {
	case values.WkInitial():
		return d.initialInto(row)
	case values.WkInherit():
		return d.outerValue(el, row, depth)
	case values.WkUnset():
		return d.inheritedInto(e, el, row, depth)
	case values.WkRevert(), values.WkRevertLayer():
		// ROLLED BACK IN THE PSEUDO-ELEMENT'S OWN ARENA, and `cv-specified` is
		// that loop -- the origins, the layers and the order they fall in.
		index := port.NewCells()
		r := computed.CvSpecified(style, index, d.cnames, d.Nodes, el, row)
		if r >= 0 && computed.SvAt(style, r, computed.VfEl()) == el &&
			r != own {
			return d.pseudoText(e, el, pseudo, style, r, depth)
		}
		return d.inheritedInto(e, el, row, depth)
	}
	return d.pseudoText(e, el, pseudo, style, own, depth)
}

// pseudoText is one row of a pseudo-element's arena as text, with every
// `var()` replaced.
//
// AND THE SUBSTITUTION READS THE PSEUDO-ELEMENT'S OWN CUSTOM PROPERTIES, which
// inherit from the element's: `--x` declared on the `::before` wins there, and
// one declared only on the element reaches it by the same hand-over every other
// inherited property takes. That is why the `valueOf` this hands the
// substituter recurses HERE and not into `Value`.
func (d *Document) pseudoText(e *Engine, el int32, pseudo string,
	style *port.Cells, r int32, depth int) (string, bool) {
	raw := d.sheetAt(computed.SvAt(style, r, computed.VfSheet())).
		declText(computed.SvAt(style, r, computed.VfDecl()))
	if !HasVar(raw) {
		return raw, true
	}
	sub := substituter(d.cnames, d.ctext,
		func(_, row int32, depth int) (string, bool) {
			return d.pseudoResolve(e, el, pseudo, row, depth)
		})
	out, ok := sub(el, raw, depth)
	if !ok {
		// AN INVALID SUBSTITUTION IS `unset`, which CSS Variables says in so
		// many words -- and `unset` on a pseudo-element is the hand-over, not
		// the initial value: `p { color: red } p::before { color: var(--nope) }`
		// renders the `::before` in RED.
		return d.inheritedInto(e, el, row(style, r), depth)
	}
	// A SUBSTITUTED VALUE IS RE-CHECKED against its property's grammar, which
	// CSS Variables asks for in so many words -- and an invalid one is `unset`,
	// which for a pseudo-element is the hand-over.
	if custom.CpIsCustom(row(style, r)) != 1 &&
		checkText(row(style, r), out) == values.VrInvalid() {
		return d.inheritedInto(e, el, row(style, r), depth)
	}
	return out, true
}

// row is the property a style row is about, named so that `pseudoText` reads
// as prose.
func row(style *port.Cells, r int32) int32 {
	return computed.SvAt(style, r, computed.VfProp())
}

// inheritedInto is the hand-over: the ELEMENT's computed value where the
// property inherits, and the initial value where it does not.
func (d *Document) inheritedInto(e *Engine, el, prop int32,
	depth int) (string, bool) {
	if custom.CpIsCustom(prop) == 1 || propname.Inherits(prop) == 1 {
		return d.outerValue(el, prop, depth)
	}
	return d.initialInto(prop)
}

// outerValue is the originating element's own computed value, which is what a
// pseudo-element inherits.
func (d *Document) outerValue(el, prop int32, depth int) (string, bool) {
	v := d.resolver()(el, prop, depth)
	if v.Initial {
		return d.initialInto(prop)
	}
	return v.Text, true
}

// initialInto is a property's initial value, and the guaranteed-invalid one
// for a custom property nothing registered.
func (d *Document) initialInto(prop int32) (string, bool) {
	if custom.CpIsCustom(prop) == 1 {
		if t, ok := registeredInitial(d.cnames, d.ctext, prop); ok {
			return t, true
		}
		return "", false
	}
	return initialText(prop), true
}

// contentRow is `content`'s own property row, which the generated-content pass
// asks for by name once rather than spelling the row anywhere.
func contentRow() int32 {
	return propname.PropertyRow([]byte("content"), 0, 7)
}

// initialText is the property table's own initial value, as text.
func initialText(prop int32) string {
	at, span := propname.InitialAt(prop), propname.InitialLen(prop)
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteByte(byte(propname.InitialChar(i)))
	}
	return sb.String()
}

// Display is the `disp` arena the box tree takes: `dp-size` cells per NODE,
// holding the outer and inner display type, the list-item flag, and which kind
// of unusual element it is.
//
// WHO FILLS `disp` OUTSIDE A GATE, which was the same question `pgen`'s leaf
// asked (D774) and had the same answer with nobody to give it: a computed value
// is TEXT until something parses it, and kin cannot hold a collection of
// stylesheets (D208) -- so the display arena is the host's. It had been written
// three times instead: in the driver's boxtree stage, in `bb boxtree`'s harness,
// and in `bb driverboxtree`'s comparison of the two. D777.
//
// ONE ROW PER NODE AND NOT PER ELEMENT, because `Generated` makes nodes -- a
// text node for a `::before`'s characters and an ELEMENT node for an image
// (D737) -- and an image node's row is what says it is replaced. So this asks
// for the generated content first: the arena has to cover the nodes that pass
// made.
//
// AND `block flow` IS THE DEFAULT ROW rather than `display`'s initial `inline`.
// Every element in a document has a computed `display` -- HTML's user-agent
// sheet gives one to everything -- so a row nobody filled belongs to a node
// that is NOT an element, and the box tree reads such a node as a text box
// without asking its row. So the choice is unobservable in a tree, which a
// mutation says: `bb driverboxtree` does not move when it changes. It is
// asserted in `bb engine` instead, because a row that must hold something is
// worth saying once in a place that can be read.
func (d *Document) Display(e *Engine) *port.Cells {
	if d.disp != nil {
		return d.disp
	}
	// THE GENERATED CONTENT FIRST, because it makes the nodes this has to
	// cover -- and it is resolved on demand, so asking for it here is what
	// makes a box tree one question and not two.
	d.Generated(e)
	disp := port.NewCells()
	nodes := port.CellsLen(d.Nodes) / dom.NodeStride()
	for i := int32(0); i < nodes; i++ {
		port.CellsPush(disp, display.OtBlock())
		port.CellsPush(disp, display.ItFlow())
		port.CellsPush(disp, 0)
		port.CellsPush(disp, tags.UnNone())
		// AND `list-style-position`, whose INITIAL VALUE is `outside` -- so a
		// node the walk below never reaches reads the right answer.
		port.CellsPush(disp, display.LpOutside())
		// AND `dp-skips`, 0: `content-visibility`'s initial value skips nothing.
		port.CellsPush(disp, 0)
		// AND `dp-caption-side`, `top`, the initial value (D875).
		port.CellsPush(disp, display.CpTop())
	}
	out := port.NewCells()
	for _, el := range d.Elements() {
		v := d.Value(el, "display")
		if v == "" {
			continue
		}
		vb := []byte(v)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, vb)
		if display.DpParse(out, vb, toks, 0, port.CellsLen(toks)) != 1 {
			continue
		}
		for f := int32(0); f < display.DpSize(); f++ {
			port.CellsSet(disp, el*display.DpSize()+f, port.CellsAt(out, f))
		}
		// WHICH KIND OF UNUSUAL ELEMENT, which is the host's to say because it
		// is about the ELEMENT and `dp-parse` is handed a token range.
		// `nome.tags` holds the table; the name comes out of the document's own
		// arena.
		//
		// AND THE NAME IS NOT THE WHOLE ANSWER (D745): HTML §15.4 says eight
		// elements CAN BE replaced and four of them only when they represent
		// their resource. THIS SAYS `rp-unsaid` AND DOES NOT ASK THE RESOLVE
		// PHASE, which is deliberate and is a bound rather than an oversight:
		// the resolve phase answers for an `<img>` and for nothing else, so
		// asking it would settle one of the four and leave `<object>`,
		// `<embed>` and `<iframe>` exactly where they are -- and it would make
		// a box tree depend on whether a fetch succeeded, which
		// `test/boxtree`'s corpus states the other way (`an <img> with no src
		// is still an empty replaced box`). The leaf that changes it is the one
		// that gives `<object>` its fallback.
		nb := []byte(d.TagName(el))
		nt := port.NewCells()
		for _, ch := range nb {
			port.CellsPush(nt, int32(ch))
		}
		cn := tags.UnusualCond(nt, 0, int32(len(nb)))
		rep := d.represents(el, cn)
		port.CellsSet(disp, el*display.DpSize()+display.DpReplaced(),
			tags.UnEffective(tags.UnusualOf(nt, 0, int32(len(nb))), cn, rep))
		// 15.4.1'S ONE PROSE OVERRIDE, which no stylesheet can express: `the
		// user agent is expected to force its display property to compute to
		// none, IRRESPECTIVE OF CSS RULES`. So it is written AFTER the
		// cascade's answer was copied in, because overriding it is the whole
		// point -- and it is the only place this arena contradicts a computed
		// value.
		if tags.UnForcesNone(cn, rep) == 1 {
			port.CellsSet(disp, el*display.DpSize()+display.DpOuter(),
				display.OtNone())
		}
		// WHERE THIS ELEMENT'S MARKER SITS -- css-lists-3 3.5, a question about
		// `list-style-position`, and NOTHING READ IT UNTIL NOW. HTML's
		// quirks-mode sheet says `li { list-style-position: inside }` and that
		// sheet has worked since D519, so a quirks-mode list item has computed
		// `inside` all along and got an outside marker anyway.
		//
		// A SPELLING HERE AND A CODE IN kin, which is D518's division.
		lp := display.LpOutside()
		if strings.TrimSpace(d.Value(el, "list-style-position")) == "inside" {
			lp = display.LpInside()
		}
		port.CellsSet(disp, el*display.DpSize()+display.DpPosition(), lp)
		// AND WHETHER IT SKIPS ITS CONTENTS -- css-contain-2's `content-
		// visibility: hidden` (D858). `auto` does not (SPEC §2.2).
		if strings.TrimSpace(d.Value(el, "content-visibility")) == "hidden" {
			port.CellsSet(disp, el*display.DpSize()+display.DpSkips(), 1)
		}
		// AND WHICH END OF ITS TABLE A CAPTION GOES AT (D875).
		if strings.TrimSpace(d.Value(el, "caption-side")) == "bottom" {
			port.CellsSet(disp, el*display.DpSize()+display.DpCaptionSide(),
				display.CpBottom())
		}
		// AND A FLOAT INSIDE INLINE CONTENT IS AN ATOMIC (P3.13 inline floats
		// S3): CSS 2.1 §9.7 blockifies a float, and the box tree keeps it
		// OUTER-INLINE where it is -- its placeholder in the text is its
		// anchor, and §9.2.1's all-block-or-all-inline invariant is kept --
		// so only the INNER half is blockified, `flow` to `flow-root`, the
		// inline-block shape `pa-atomic-box` already treats as one box.
		if port.CellsAt(disp, el*display.DpSize()) == display.OtInline() &&
			port.CellsAt(disp, el*display.DpSize()+1) == display.ItFlow() &&
			d.floats(el) {
			port.CellsSet(disp, el*display.DpSize()+1, display.ItFlowRoot())
		}
		// AND AN ABSPOS BOX INSIDE INLINE CONTENT IS THE SAME SHAPE (P3.16):
		// CSS 2.1 §9.7 blockifies `position: absolute`/`fixed` too, and the
		// box tree keeps it OUTER-INLINE where it is for the same reason a
		// float's stays -- its placeholder is its STATIC-POSITION anchor --
		// so again only the INNER half is blockified. Without it a
		// `<span style="position:absolute">` kept `flow` inside and
		// `pa-context` never saw a block container to lay its own text out
		// as a paragraph.
		if port.CellsAt(disp, el*display.DpSize()) == display.OtInline() &&
			port.CellsAt(disp, el*display.DpSize()+1) == display.ItFlow() &&
			d.outOfFlowPositioned(el) {
			port.CellsSet(disp, el*display.DpSize()+1, display.ItFlowRoot())
		}
	}
	// AND AN IMAGE NODE THE CONTENT PASS MADE IS AN ATOMIC INLINE, which is
	// D738's law: `inline flow-root` makes one U+FFFC in the paragraph and no
	// descent into it, where a text row would put no object in the run at all.
	for node := range d.pimg {
		port.CellsSet(disp, node*display.DpSize(), display.OtInline())
		port.CellsSet(disp, node*display.DpSize()+1, display.ItFlowRoot())
		// AND IT IS REPLACED WITHOUT ASKING A NAME, which is the one place
		// this arena does not go through `unusual-of`: the node is not in the
		// document and its name is a label this pass chose, so the answer is
		// `un-replaced` directly -- and the condition is `cn-resource` with the
		// resource RESOLVED, which it is, because an image that did not resolve
		// never became a node (see `imageNode`).
		port.CellsSet(disp, node*display.DpSize()+display.DpReplaced(),
			tags.UnEffective(tags.UnReplaced(), tags.CnResource(),
				tags.RpResource()))
	}
	d.disp = disp
	return disp
}

// Generated is the `pgen` arena the box tree takes: what the cascade decided
// is in each element's `::before` and `::after`, and the text nodes that
// content is in.
//
// WHO FILLS `pgen` OUTSIDE A GATE, which is what this is: `bb boxtree`'s
// corpus states the resolved content in fields of its own, because that
// harness has no cascade -- and every other caller had nothing. `bt-build`
// takes the arena and a module cannot make one (D208: the walk over elements
// is the host's), so the host is where the content value becomes a box. D774.
//
// THREE PIECES AND EACH ALREADY EXISTED. `pseudo_winner` (D773) is the
// pseudo-element's own cascade, `cl-read` (D730) says which of §1's eleven
// alternatives each item of the value is, and `new-node` (D735) makes the text
// node a generated box's characters live in. What was missing was the loop.
//
// ON DEMAND AND KEPT, like the pseudo arenas it reads: a document that is
// never asked for a box tree resolves no content, and the nodes it would have
// made are not in its text arena -- which is what keeps `marshal` the same
// bytes for a document nobody asked. A caller that wants both asks for this
// first.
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
func (d *Document) BoxTree(e *Engine) int32 {
	if d.boxBuilt {
		return d.boxRoot
	}
	disp := d.Display(e)
	pgen := d.Generated(e)
	d.boxes = port.NewCells()
	d.boxKids = port.NewCells()
	d.boxRoot = boxtree.BtBuild(d.boxes, d.boxKids, port.NewCells(),
		port.NewCells(), port.NewCells(), d.Nodes, d.SlotOf, d.Text,
		disp, pgen, d.DocumentElement())
	// A MULTI-COLUMN CONTAINER HOLDS NO LINES OF ITS OWN (D1016): text
	// directly in one is moved into an anonymous block child, which the
	// column walk breaks across the columns like any paragraph child. Asked
	// here because only the cascade knows `column-*`; a scratch model row
	// takes `multicolCells`' cells.
	probe := port.NewCells()
	blocklayout.BmPush(probe, 0, 0, 0, 0, 0, 0, 0, 0, sizing.SzAuto(),
		sizing.SzAuto())
	for b, n := int32(0), boxtree.BxCount(d.boxes); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el >= 0 && d.multicolCells(el, boxtree.BxAt(d.boxes, b, boxtree.BfInner()),
			boxtree.BxAt(d.boxes, b, boxtree.BfOuter()), 0, probe) {
			boxtree.BtWrapInline(d.boxes, d.boxKids, b)
		}
	}
	d.boxBuilt = true
	return d.boxRoot
}

// LayoutFacts fills the two arenas `rd-run` reads -- `nome.adjoin`'s facts and
// `nome.blocklayout`'s box model -- one row per box in box order. Answers how many
// rows it wrote.
//
// THE SECOND OF THE PROJECTION DRIVER'S THREE PREREQUISITES (D824). The laws in
// `roundtest` fill these arenas by hand with `af-push` and `bm-push`; this reads
// them out of the cascade instead, which is what this roadmap has called `who
// fills it` since D688 and answered with `the host's own layout loop`.
//
// AND THE LOGICAL-TO-PHYSICAL MAPPING IS ASKED, NOT COPIED. `bm-push` takes BLOCK
// and INLINE values and the cascade answers PHYSICAL ones, so something has to know
// that block-start is the top in `horizontal-tb` and the right in `vertical-rl`.
// That is §6.4's table and it is `nome.wm`'s: `wm-physical` turns a logical term
// plus a mode and a used direction into a side. A host that wrote the mapping out
// would be a fifth copy of a table kin owns, which is what D593 removed from
// `bb logical` for the same reason.
//
// AN ANONYMOUS BOX HAS NO ELEMENT and so has no declarations: `bf-el` is -1 for
// one, and it gets zero edges and an AUTO block size -- the right answer rather
// than a placeholder, because an anonymous box's size is entirely its contents'.
func (d *Document) LayoutFacts(e *Engine, facts, model *port.Cells) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		root := int32(0)
		if b == d.boxRoot {
			root = 1
		}
		if el < 0 {
			blocklayout.BmPush(model, 0, 0, 0, 0, 0, 0, 0, 0,
				sizing.SzAuto(), sizing.SzAuto())
			adjoin.AfPush(facts, 1, 1, 0, 0, 0, 1, 0, 1, 0, 0, root, 0)
			continue
		}
		mode := d.wmOf[el]
		used := wm.WmUsedDir(mode, d.dirOf[el], wm.WmMixed())
		mbs := d.edgeLen(el, "margin", wm.LgBlockStart(), mode, used)
		mbe := d.edgeLen(el, "margin", wm.LgBlockEnd(), mode, used)
		mis := d.edgeLen(el, "margin", wm.LgInlineStart(), mode, used)
		mie := d.edgeLen(el, "margin", wm.LgInlineEnd(), mode, used)
		// AN EDGE IS BORDER PLUS PADDING, which is what `bm-push` means by one:
		// block layout never tells the two apart, only painting does.
		ebs := d.edgeLen(el, "border", wm.LgBlockStart(), mode, used) +
			d.edgeLen(el, "padding", wm.LgBlockStart(), mode, used)
		ebe := d.edgeLen(el, "border", wm.LgBlockEnd(), mode, used) +
			d.edgeLen(el, "padding", wm.LgBlockEnd(), mode, used)
		eis := d.edgeLen(el, "border", wm.LgInlineStart(), mode, used) +
			d.edgeLen(el, "padding", wm.LgInlineStart(), mode, used)
		eie := d.edgeLen(el, "border", wm.LgInlineEnd(), mode, used) +
			d.edgeLen(el, "padding", wm.LgInlineEnd(), mode, used)
		// AND THE TWO SIZES GO THROUGH `nome.geom`, §6.4's other half: `width`
		// and `height` are physical, and which one is the BLOCK size is the
		// writing mode's business. `sz-auto` travels through the swap like any
		// other value, so `auto` needs no case of its own here.
		wv := d.sizeLen(el, "width")
		hv := d.sizeLen(el, "height")
		// AND A REPLACED ELEMENT IS SIZED BY §10.3.2 AND §10.6.2 (D926), which
		// `nome.sizing` has answered since D754 and nothing asked: an `<img>`
		// with `width: auto` was laid out like an empty block, as wide as its
		// containing block and nothing tall. A percentage is layout's and is
		// left to it.
		wv, hv = d.replacedSize(el, wv, hv)
		bsize := geom.GmBlockSize(wv, hv, mode)
		isize := geom.GmInlineSize(wv, hv, mode)
		// AND HOW MUCH OF EACH EDGE WAS BORDER (D942), which `bm-push` wrote
		// as nought: a containing block's padding box (§10.1) is its edges
		// less its border, so with no border it was the border box.
		row := blocklayout.BmPushBordered(model, mbs, mbe, mis, mie, ebs, ebe, eis,
			eie, bsize, isize,
			d.edgeLen(el, "border", wm.LgBlockStart(), mode, used),
			d.edgeLen(el, "border", wm.LgBlockEnd(), mode, used),
			d.edgeLen(el, "border", wm.LgInlineStart(), mode, used),
			d.edgeLen(el, "border", wm.LgInlineEnd(), mode, used))
		// AND A PERCENTAGE INLINE SIZE, which `sizeLen` answers `auto` for
		// because only layout knows the containing block's width (D877): the
		// property that IS the inline size -- `width`, or `height` in a
		// vertical mode -- read by `sz-pct-of`, resolved in `bl-inline-size`.
		pctProp := "width"
		if wm.WmVertical(mode) == 1 {
			pctProp = "height"
		}
		pv := strings.TrimSpace(d.Value(el, pctProp))
		if p := sizing.SzPctOf([]byte(pv)); p != sizing.SzAuto() {
			blocklayout.BmSetPct(model, row, p)
		} else if strings.Contains(pv, "%") {
			// AND A `calc()` WITH A PERCENTAGE IN IT (D906) -- `calc(100% -
			// 20px)` -- which was a length that failed to resolve, so nought:
			// the percentage and the length beside it, which layout adds.
			if pct, add, ok := d.lengthSplit(el, pctProp, pv); ok {
				blocklayout.BmSetPct(model, row, pct)
				blocklayout.BmSetPctAdd(model, row, add)
			}
		}
		// AND PERCENTAGE MARGINS AND PADDINGS (D881), which `edgeLen` reads as
		// nought: the same logical sides, resolved by `bl-content-inline`.
		for k, term := range []int32{wm.LgBlockStart(), wm.LgBlockEnd(),
			wm.LgInlineStart(), wm.LgInlineEnd()} {
			side := sideName(wm.WmPhysical(term, mode, used))
			// AND A `calc()` WITH ONE IN IT (D907), whose length `edgeLen`
			// already put in the cell the percentage is added to.
			if p, _, ok := d.pctOrSplit(el, "margin-"+side); ok {
				blocklayout.BmSetEdgePct(model, row, int32(k), p)
			}
			if p, _, ok := d.pctOrSplit(el, "padding-"+side); ok {
				blocklayout.BmSetEdgePct(model, row, int32(k)+4, p)
			}
		}
		// AND §10.4's CLAMPS (D882), which no host passed even as lengths:
		// `min-width` and `max-width`, or the heights in a vertical mode.
		minProp, maxProp := "min-width", "max-width"
		if wm.WmVertical(mode) == 1 {
			minProp, maxProp = "min-height", "max-height"
		}
		lo, hi := int32(0), sizing.SzNoMax()
		minv := strings.TrimSpace(d.Value(el, minProp))
		if p, add, ok := d.pctOrSplit(el, minProp); ok {
			blocklayout.BmSetBoundPct(model, row, 0, p)
			lo = add
		} else if minv != "" && minv != "auto" {
			lo = d.lengthIn(el, minProp, minv)
		}
		maxv := strings.TrimSpace(d.Value(el, maxProp))
		if p, add, ok := d.pctOrSplit(el, maxProp); ok {
			blocklayout.BmSetBoundPct(model, row, 1, p)
			// A BARE PERCENTAGE KEEPS `none` UNTIL IT IS RESOLVED, so a box
			// whose containing block is never measured is not clamped to
			// nought; the walk reads `none` as nothing added.
			if add != 0 {
				hi = add
			}
		} else if maxv != "" && maxv != "none" {
			hi = d.lengthIn(el, maxProp, maxv)
		}
		blocklayout.BmSetBounds(model, row, lo, hi)
		// AND A PERCENTAGE BLOCK SIZE (D883) -- `height`, or `width` in a
		// vertical mode -- resolved by `bm-resolve-blocks` where definite.
		blockProp := "height"
		if wm.WmVertical(mode) == 1 {
			blockProp = "width"
		}
		// AND A `calc()` WITH ONE IN IT (D908), whose length rides beside.
		if p, add, ok := d.pctOrSplit(el, blockProp); ok {
			blocklayout.BmSetBlockPct(model, row, p)
			blocklayout.BmSetBlockPctAdd(model, row, add)
		}
		// AND §10.7's BLOCK-AXIS CLAMPS (D884), the other pair.
		bminv := strings.TrimSpace(d.Value(el, "min-"+blockProp))
		bmaxv := strings.TrimSpace(d.Value(el, "max-"+blockProp))
		blo, bhi := int32(0), sizing.SzNoMax()
		if p, add, ok := d.pctOrSplit(el, "min-"+blockProp); ok {
			blocklayout.BmSetBlockBoundPct(model, row, 0, p)
			blo = add
		} else if bminv != "" && bminv != "auto" {
			blo = d.lengthIn(el, "min-"+blockProp, bminv)
		}
		if p, add, ok := d.pctOrSplit(el, "max-"+blockProp); ok {
			blocklayout.BmSetBlockBoundPct(model, row, 1, p)
			// A BARE PERCENTAGE KEEPS `none` UNTIL IT IS RESOLVED (D907).
			if add != 0 {
				bhi = add
			}
		} else if bmaxv != "" && bmaxv != "none" {
			bhi = d.lengthIn(el, "max-"+blockProp, bmaxv)
		}
		blocklayout.BmSetBlockBounds(model, row, blo, bhi)
		// AND THE FLEX CELLS (D946), which no host wrote: every `display: flex`
		// box was laid out as a block and its items stacked.
		d.flexCells(el, row, model)
		// AND THE MULTICOL CELLS (D1005, P4.8 S3), which `bl-multicol` has
		// read since D1004 and no host wrote: a `column-count: 2` box stacked
		// its children in one column.
		multicol := d.multicolCells(el, boxtree.BxAt(d.boxes, b, boxtree.BfInner()),
			boxtree.BxAt(d.boxes, b, boxtree.BfOuter()), row, model)
		// AND ITS GRID LINES (D951), as `tg-line` reads them.
		blocklayout.BmSetGridLines(model, row, d.gridLine(el, "grid-column-start"),
			d.gridLine(el, "grid-column-end"), d.gridLine(el, "grid-row-start"),
			d.gridLine(el, "grid-row-end"))
		// AND `justify-self` (D963), `auto` being the parent's `justify-items`.
		js := strings.TrimSpace(d.Value(el, "justify-self"))
		if js == "" || js == "auto" {
			js = ""
			if p := dom.NodeAt(d.Nodes, el, dom.NfParent()); p >= 0 &&
				dom.NodeAt(d.Nodes, p, dom.NfKind()) == dom.NkElement() {
				js = strings.TrimSpace(d.Value(p, "justify-items"))
			}
		}
		blocklayout.BmSetJustifySelf(model, row, gridJustify(js))
		// AND `grid-auto-flow` (D969): `dense` and `column` as two bits.
		gflow := int32(0)
		for _, w := range strings.Fields(d.Value(el, "grid-auto-flow")) {
			switch w {
			case "dense":
				gflow |= 1
			case "column":
				gflow |= 2
			}
		}
		blocklayout.BmSetGridFlow(model, row, gflow)
		// AND `box-sizing` (D885), which no host read: `border-box` makes the
		// sizes above measure the border box, corrected by the two walks.
		if strings.TrimSpace(d.Value(el, "box-sizing")) == "border-box" {
			blocklayout.BmSetBorderBox(model, row)
		}
		// THE FACTS, and each is one question about the cascade.
		block := int32(0)
		if boxtree.BxAt(d.boxes, b, boxtree.BfOuter()) == display.OtBlock() {
			block = 1
		}
		// AND `height-auto` IS ABOUT THE BLOCK SIZE AND NOT ABOUT `height`,
		// which is the same distinction one line up: in a vertical mode the
		// property that decides it is `width`.
		heightAuto := int32(0)
		if bsize == sizing.SzAuto() {
			heightAuto = 1
		}
		heightZero := int32(0)
		if bsize == 0 {
			heightZero = 1
		}
		pos := strings.TrimSpace(d.Value(el, "position"))
		flow := int32(1)
		if pos == "absolute" || pos == "fixed" {
			flow = 0
		}
		topEdge := int32(0)
		if ebs > 0 {
			topEdge = 1
		}
		bottomEdge := int32(0)
		if ebe > 0 {
			bottomEdge = 1
		}
		// AND WHETHER IT ESTABLISHES A BLOCK FORMATTING CONTEXT (D858), which
		// no host set until then: §9.4.1's list, asked in `aj-new-bfc`.
		plain := int32(0)
		if boxtree.BxAt(d.boxes, b, boxtree.BfInner()) == display.ItFlow() {
			plain = 1
		}
		floated := int32(0)
		if f := strings.TrimSpace(d.Value(el, "float")); f != "" && f != "none" {
			floated = 1
		}
		// AND WHICH SIDE IT FLOATS TO (D976, P3.13 S1): `nome.blocklayout`
		// places a float by START or END, which `left`/`right` only answer
		// once the used DIRECTION is known -- the same reason the
		// percentage-edge loop below asks `wm.WmPhysical` rather than
		// trusting the cascade's own spelling. AND NOT FOR THREE KINDS OF
		// BOX: `float` computes to `none` on a flex item and a grid item
		// (css-flexbox-1 §4, css-grid-1 §5.2) and has no effect on an
		// out-of-flow one (CSS 2.1 §9.7), so each of the three keeps
		// `bm-float`'s default, `0`.
		fside := int32(0)
		if pos != "absolute" && pos != "fixed" {
			parent := dom.NodeAt(d.Nodes, el, dom.NfParent())
			parentFlexOrGrid := false
			if parent >= 0 && dom.NodeAt(d.Nodes, parent, dom.NfKind()) == dom.NkElement() {
				switch strings.TrimSpace(d.Value(parent, "display")) {
				case "flex", "inline-flex", "grid", "inline-grid":
					parentFlexOrGrid = true
				}
			}
			if !parentFlexOrGrid {
				// A FLOAT'S SIDE IS PHYSICAL (CSS 2.1 §9.5.1 / css-writing-modes-4
				// §7.5: "these keywords always refer to the left/right side of
				// the line, relative to the writing mode of the CONTAINING
				// BLOCK" once `float: inline-start`/`inline-end` have already
				// computed to the keyword by the box's OWN direction, D751).
				// `bm-float`'s start/end is undone by `bl-flush`'s mirror
				// (D1007), which mirrors by the CONTAINER's `af-dir` -- so the
				// side must be chosen by the CONTAINING BLOCK's used direction
				// too, not the float's own: a float whose own `direction`
				// differs from its container's got the wrong physical side
				// before this.
				cbUsed := used
				if parent >= 0 {
					cbUsed = wm.WmUsedDir(d.wmOf[parent], d.dirOf[parent], wm.WmMixed())
				}
				switch strings.TrimSpace(d.Value(el, "float")) {
				case "left":
					fside = 1
					if cbUsed == wm.WmRtl() {
						fside = 2
					}
				case "right":
					fside = 2
					if cbUsed == wm.WmRtl() {
						fside = 1
					}
				}
			}
		}
		blocklayout.BmSetFloat(model, row, fside)
		// AND A FLOAT LEAVES THE FLOW (P3.13 S4), which is the switch S1-S3
		// waited behind: `bl-layout` places a child as a float only when
		// `af-flow` is 0 AND `bm-float` is not. A float inside inline content
		// too (P3.13 inline floats S3): `Display` made it an outer-inline
		// atomic, `pa-gather` keeps its placeholder, `TextPass` writes its
		// anchor and the paragraph's own `bl-inline-floats` places it.
		if fside != 0 {
			flow = 0
		}
		scrolls := int32(0)
		for _, axis := range []string{"overflow-x", "overflow-y"} {
			if o := strings.TrimSpace(d.Value(el, axis)); o != "" &&
				o != "visible" && o != "clip" {
				scrolls = 1
			}
		}
		bfc := adjoin.AjNewBfc(plain, floated, scrolls, 1-flow)
		// AND A MULTICOL CONTAINER ESTABLISHES ONE (css-multicol-1 §2), which
		// `af-bfc` says for every reader of `nome.adjoin`. Unobservable today
		// (D1005): `bl-multicol` lays its children out isolated, so no margin
		// escapes it either way, and no BFC root avoids a float yet.
		if multicol {
			bfc = 1
		}
		// AND `clear` (P3.13 S4), which no host set: `af-clear` was always
		// nought, which nobody could see while no float left the flow. Start
		// and end by the used direction, as `float` is above.
		clear := int32(0)
		switch strings.TrimSpace(d.Value(el, "clear")) {
		case "left":
			clear = 1
			if used == wm.WmRtl() {
				clear = 2
			}
		case "right":
			clear = 2
			if used == wm.WmRtl() {
				clear = 1
			}
		case "inline-start":
			clear = 1
		case "inline-end":
			clear = 2
		case "both":
			clear = 3
		}
		frow := adjoin.AfPush(facts, flow, block, bfc, topEdge, bottomEdge,
			heightAuto, heightZero, 1, 0, 0, root, clear)
		// AND THE BOX'S OWN `direction` (P3.16 RTL), which `rd-statics` reads
		// off a box's PARENT when it fills `rd-fx-dir` -- the static-position
		// containing block's own, not the page's.
		adjoin.AfSet(facts, frow, adjoin.AfDir(), d.dirOf[el])
	}
	return n
}

// positionedRows fills `round`'s out-of-flow rows (P3.16): one `rd-fx-*` row a
// box for `position: fixed` and one for `absolute`, and `posn`, a cell a box
// saying whether it is positioned at all, which is what `po-container` walks to
// find an absolute box's containing block. The four insets are the box's own
// LOGICAL sides, `po-auto` where the cascade said `auto` -- and where it said a
// percentage, which is the containing block's and not resolved here yet. The
// static position is left nought: `rd-statics` reads it out of the finished
// flow (D942).
//
// AND `rel`, `rd-rel-*`'s three cells a box (D940): a relatively positioned
// box's §9.4.3 shift, physical because the properties are, and a fixed box's
// STOP, since an ancestor's shift does not move a box whose containing block
// is the page.
func (d *Document) positionedRows(fixed, abs, posn, rel, relpct *port.Cells) {
	n := boxtree.BxCount(d.boxes)
	port.CellsDrop(fixed, 0)
	port.CellsDrop(abs, 0)
	port.CellsDrop(posn, 0)
	port.CellsDrop(rel, 0)
	port.CellsDrop(relpct, 0)
	inset := func(el int32, prop string) int32 {
		v := strings.TrimSpace(d.Value(el, prop))
		if v == "" || v == "auto" || strings.Contains(v, "%") {
			return positioned.PoAuto()
		}
		return d.lengthIn(el, prop, v)
	}
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		pos := ""
		if el >= 0 {
			pos = strings.TrimSpace(d.Value(el, "position"))
		}
		switch pos {
		case "relative", "absolute", "fixed", "sticky":
			port.CellsPush(posn, 1)
		default:
			port.CellsPush(posn, 0)
		}
		dx, dy, stops := int32(0), int32(0), int32(0)
		if pos == "relative" {
			// THE OVER-CONSTRAINED CASE IS THE CONTAINING BLOCK'S DIRECTION,
			// taken here as the box's own: it inherits, so the two differ only
			// where an author set `direction` on the box itself.
			flip := int32(0)
			if d.dirOf[el] == wm.WmRtl() {
				flip = 1
			}
			dx = round.RdRelOffset(inset(el, "left"), inset(el, "right"), flip)
			dy = round.RdRelOffset(inset(el, "top"), inset(el, "bottom"), 0)
			// AND THE PERCENTAGES (D966), which only layout can resolve: the
			// row `rd-rel-percent` reads, the flip, the four lengths and the
			// four percentages.
			port.CellsPush(relpct, flip)
			for _, side := range []string{"left", "right", "top", "bottom"} {
				port.CellsPush(relpct, inset(el, side))
			}
			for _, side := range []string{"left", "right", "top", "bottom"} {
				pct := sizing.SzAuto()
				if v := strings.TrimSpace(d.Value(el, side)); strings.Contains(v, "%") {
					pct = sizing.SzPctOf([]byte(v))
				}
				port.CellsPush(relpct, pct)
			}
		} else {
			port.CellsPush(relpct, 0)
			for k := 0; k < 4; k++ {
				port.CellsPush(relpct, positioned.PoAuto())
			}
			for k := 0; k < 4; k++ {
				port.CellsPush(relpct, sizing.SzAuto())
			}
		}
		if pos == "fixed" {
			stops = 1
		}
		port.CellsPush(rel, dx)
		port.CellsPush(rel, dy)
		port.CellsPush(rel, stops)
		into := fixed
		if pos == "absolute" {
			into = abs
		} else if pos != "fixed" {
			continue
		}
		mode := d.wmOf[el]
		// PHYSICAL, NOT THE BOX'S OWN DIRECTION (found at D1009): `left`/
		// `right`/`top`/`bottom` are physical CSS properties, and
		// `rd-fx-one`'s ladder (`nome.positioned`'s `po-inline`) expects
		// these four cells physical always -- only the over-constrained/
		// auto resolution is direction-aware, and that reads the
		// CONTAINING BLOCK's direction (`rd-fx-dir`, D997), not this
		// box's own. `WmLtr()` here is not "assume ltr": it picks the
		// direction-INVARIANT column of the physical table, which for
		// the inline axis is the same column CSS literally names `left`
		// (or the vertical-mode equivalent) -- block-start/-end never
		// vary by direction in the table, so this is a no-op for them.
		port.CellsPush(into, b)
		var props []string
		for _, term := range []int32{wm.LgInlineStart(), wm.LgInlineEnd(),
			wm.LgBlockStart(), wm.LgBlockEnd()} {
			prop := sideName(wm.WmPhysical(term, mode, wm.WmLtr()))
			props = append(props, prop)
			port.CellsPush(into, inset(el, prop))
		}
		port.CellsPush(into, 0)
		port.CellsPush(into, 0)
		// AND EACH INSET'S PERCENTAGE (D943), which `round` resolves against
		// the containing block: `sz-pct-of` is `sz-auto` for anything else.
		for _, prop := range props {
			port.CellsPush(into, sizing.SzPctOf([]byte(strings.TrimSpace(d.Value(el, prop)))))
		}
		// AND `rd-fx-dir` (P3.16 RTL): a default `RdStatics` overwrites from
		// the box's own parent once there is a fragment to read.
		port.CellsPush(into, wm.WmLtr())
	}
}

// inlineBlockMetrics lays an inline-block out once everything inside it has its
// lines (D944), and writes what the line it sits on needs into its metrics row:
// its margin box as the line height, and its ascent and descent about its own
// last line's baseline -- or about its bottom margin edge, CSS 2.1 §10.8.1's
// answer for one with no line or whose `overflow` is not `visible`.
func (d *Document) inlineBlockMetrics(b int32, facts, model, lines, heights,
	intr, lmetrics, lastBase *port.Cells) {
	if round.RdIsInlineBlock(d.boxes, model, b) != 1 {
		return
	}
	// AND NOT A FLOAT (P3.13 inline floats S3): it is laid out by its
	// paragraph's `bl-inline-floats`, beside the line and not on it, so its
	// height is no line's business and its row keeps its font's.
	if para.PaFloatBox(facts, model, b) == 1 {
		return
	}
	el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
	mode, dir := wm.WmHorizontalTb(), wm.WmLtr()
	if el >= 0 {
		mode, dir = d.wmOf[el], d.dirOf[el]
	}
	frags, links := port.NewCells(), port.NewCells()
	f := round.RdIbLayout(frags, links, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), d.boxes, d.boxKids, facts,
		model, port.NewCells(), port.NewCells(), lines, intr, heights, b, mode, dir)
	if f < 0 {
		return
	}
	mt := blocklayout.BmAt(model, b, blocklayout.BmMarginBlockStart())
	hgt := fragment.FrAt(frags, f, fragment.FfBlockSize()) + mt +
		blocklayout.BmAt(model, b, blocklayout.BmMarginBlockEnd())
	base, has := round.RdLastBaseline(frags, links, model, lastBase, f), int32(1)
	if base < 0 {
		base, has = 0, 0
	} else {
		base += mt
	}
	visible := int32(1)
	if el >= 0 {
		for _, axis := range []string{"overflow-x", "overflow-y"} {
			if o := strings.TrimSpace(d.Value(el, axis)); o != "" && o != "visible" {
				visible = 0
			}
		}
	}
	at := b * linebox.LbStride()
	port.CellsSet(lmetrics, at, linebox.LbAtomicAscent(hgt, base, has, visible))
	port.CellsSet(lmetrics, at+1, linebox.LbAtomicDescent(hgt, base, has, visible))
	port.CellsSet(lmetrics, at+2, hgt)
}

// flexCells writes one box's flex cells (D946): as an item, its two factors in
// thousandths (`number-value` reads at a million), its `flex-basis` -- a length,
// `auto`, or a percentage of the container's inner main size, which layout
// resolves (D962) -- and its
// `align-self`, `auto` resolved against the parent's `align-items`; as a
// container, its direction, `justify-content` and `column-gap`.
func (d *Document) flexCells(el, row int32, model *port.Cells) {
	num := func(prop string, def int32) int32 {
		v := strings.TrimSpace(d.Value(el, prop))
		if v == "" {
			return def
		}
		return cssvalues.NumberValue([]byte(v), 0, int32(len(v))) / 1000
	}
	basis := sizing.SzAuto()
	switch v := strings.TrimSpace(d.Value(el, "flex-basis")); {
	case v == "" || v == "auto" || v == "content":
	case strings.Contains(v, "%"):
		// A PERCENTAGE IS THE CONTAINER'S (D962), so layout resolves it --
		// `0%`, which `flex: 1` sets, included.
		blocklayout.BmSetBasisPct(model, row, sizing.SzPctOf([]byte(v)))
	default:
		basis = d.lengthIn(el, "flex-basis", v)
	}
	align := strings.TrimSpace(d.Value(el, "align-self"))
	if align == "" || align == "auto" {
		align = "stretch"
		if p := dom.NodeAt(d.Nodes, el, dom.NfParent()); p >= 0 &&
			dom.NodeAt(d.Nodes, p, dom.NfKind()) == dom.NkElement() {
			align = strings.TrimSpace(d.Value(p, "align-items"))
		}
	}
	blocklayout.BmSetFlexItem(model, row, num("flex-grow", 0), num("flex-shrink", 1000),
		basis, flexAlign(align))
	dir := int32(0)
	switch strings.TrimSpace(d.Value(el, "flex-direction")) {
	case "row-reverse":
		dir = 1
	case "column":
		dir = 2
	case "column-reverse":
		dir = 3
	}
	justify := flexmain.MnFlexStart()
	switch strings.TrimSpace(d.Value(el, "justify-content")) {
	case "flex-end", "end", "right":
		justify = flexmain.MnFlexEnd()
	case "center":
		justify = flexmain.MnCenter()
	case "space-between":
		justify = flexmain.MnSpaceBetween()
	case "space-around":
		justify = flexmain.MnSpaceAround()
	case "space-evenly":
		justify = flexmain.MnSpaceEvenly()
	}
	// THE MAIN AXIS'S GAP: `column-gap` between a row's items, `row-gap`
	// between a column's (D948).
	gapProp := "column-gap"
	if dir >= 2 {
		gapProp = "row-gap"
	}
	gap := int32(0)
	if v := strings.TrimSpace(d.Value(el, gapProp)); v != "" && v != "normal" &&
		!strings.Contains(v, "%") {
		gap = d.lengthIn(el, gapProp, v)
	}
	blocklayout.BmSetFlexBox(model, row, dir, justify, gap)
	// AND `flex-wrap` WITH THE GAP BETWEEN LINES (D949): the cross axis's,
	// `row-gap` for a row.
	wrap := int32(0)
	switch strings.TrimSpace(d.Value(el, "flex-wrap")) {
	case "wrap":
		wrap = 1
	case "wrap-reverse":
		wrap = 2
	}
	crossProp := "row-gap"
	if dir >= 2 {
		crossProp = "column-gap"
	}
	cgap := int32(0)
	if v := strings.TrimSpace(d.Value(el, crossProp)); v != "" && v != "normal" &&
		!strings.Contains(v, "%") {
		cgap = d.lengthIn(el, crossProp, v)
	}
	blocklayout.BmSetFlexWrap(model, row, wrap, cgap)
	// AND `align-content` (D960): how the lines share a definite cross size.
	blocklayout.BmSetAlignContent(model, row,
		flexContent(strings.TrimSpace(d.Value(el, "align-content"))))
}

// multicolCells writes one box's multicol cells (D1005, P4.8 S3) and answers
// whether it is a multicol container: `column-width` (a length or `auto`),
// `column-count` (a positive integer or `auto`), `column-gap` (`normal` is 1em,
// css-multicol-1 §4.1 by way of css-align-3 §8.1) and `column-fill`. Only a
// BLOCK CONTAINER is one (§2) -- inner `flow` or `flow-root`, not a plain
// inline box -- and one with both `auto` is not (§3.4), so its cells keep
// `bm-push`'s `mu-auto` defaults and `bl-layout` never dispatches it. THE FILL
// CELL IS ALWAYS WRITTEN for a multicol box: its nought default is `pc-auto`,
// and the initial value is `balance`. A box whose own content is lines is not
// dispatched by `bl-multicol` (D1004): it stays one block at its full width.
func (d *Document) multicolCells(el, inner, outer, row int32, model *port.Cells) bool {
	if inner != display.ItFlow() && inner != display.ItFlowRoot() {
		return false
	}
	if inner == display.ItFlow() && outer == display.OtInline() {
		return false
	}
	width := multicol.MuAuto()
	if v := strings.TrimSpace(d.Value(el, "column-width")); v != "" && v != "auto" &&
		!strings.Contains(v, "%") {
		if w := d.lengthIn(el, "column-width", v); w >= 0 {
			width = w
		}
	}
	count := multicol.MuAuto()
	if v := strings.TrimSpace(d.Value(el, "column-count")); v != "" && v != "auto" {
		if c, err := strconv.Atoi(v); err == nil && c >= 1 {
			count = int32(c)
		}
	}
	if multicol.MuIsMulticol(width, count) == 0 {
		return false
	}
	gap := d.lengthIn(el, "column-gap", "1em")
	if v := strings.TrimSpace(d.Value(el, "column-gap")); v != "" && v != "normal" {
		gap = 0
		if !strings.Contains(v, "%") {
			gap = d.lengthIn(el, "column-gap", v)
		}
	}
	fill := pagecol.PcBalanceLast()
	switch strings.TrimSpace(d.Value(el, "column-fill")) {
	case "auto":
		fill = pagecol.PcAuto()
	case "balance-all":
		fill = pagecol.PcBalanceAll()
	}
	blocklayout.BmSetMulticol(model, row, width, count, gap, fill)
	return true
}

// gridJustify is a `justify-self` value as `nome.flexcross` spells it (D963).
// `normal`, `stretch` and anything this does not name stretch; `left` and
// `right` are read as a left-to-right `start` and `end`.
func gridJustify(v string) int32 {
	switch v {
	case "start", "flex-start", "self-start", "left":
		return flexcross.CaFlexStart()
	case "end", "flex-end", "self-end", "right":
		return flexcross.CaFlexEnd()
	case "center":
		return flexcross.CaCenter()
	}
	return flexcross.CaStretch()
}

// flexContent is an `align-content` value as `nome.flexcross` spells it.
// `normal` is `stretch` in a flex container (css-align-3 §5.3.3), and so is
// anything this does not name.
func flexContent(v string) int32 {
	switch v {
	case "flex-start", "start":
		return flexcross.CaFlexStart()
	case "flex-end", "end":
		return flexcross.CaFlexEnd()
	case "center":
		return flexcross.CaCenter()
	case "space-between":
		return flexcross.CaSpaceBetween()
	case "space-around":
		return flexcross.CaSpaceAround()
	case "space-evenly":
		return flexcross.CaSpaceEvenly()
	}
	return flexcross.CaStretch()
}

// bookmarkLabel is an outline item's title (D965): the element's
// `bookmark-label`, a content list whose strings are themselves and whose
// `content(text)` -- the initial value -- is the element's text with its white
// space collapsed. Any other item contributes nothing: `content(before)` and
// the counters want the generated content and the counter values at emit
// time, which this does not reach yet.
func (d *Document) bookmarkLabel(el int32) string {
	text := strings.Join(strings.Fields(d.ChildText(el)), " ")
	v := strings.TrimSpace(d.Value(el, "bookmark-label"))
	if v == "" {
		return text
	}
	tb := []byte(v)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, tb)
	n := port.CellsLen(toks)
	items := port.NewCells()
	contentlist.ClRead(tb, toks, 0, n, items)
	var out strings.Builder
	for i := int32(0); i < contentlist.ClCount(items); i++ {
		t := contentlist.ClToken(items, i)
		switch contentlist.ClKind(items, i) {
		case contentlist.CiString():
			out.WriteString(refText(tb, sheet.RefAt(tb, toks, t), sheet.RefSpan(tb, toks, t)))
		case contentlist.CiContentFn():
			if stringset.SsWhich(tb, toks, t, n) == stringset.SsText() {
				out.WriteString(text)
			}
		}
	}
	return out.String()
}

// linkOf is the `<a href>` a text node is inside (D956), up to and including
// its paragraph's element, or -1.
func (d *Document) linkOf(tel, stop int32) int32 {
	for el := dom.NodeAt(d.Nodes, tel, dom.NfParent()); el >= 0; el = dom.NodeAt(d.Nodes, el, dom.NfParent()) {
		if dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
			return -1
		}
		if d.tagOf(el) == "a" && strings.TrimSpace(d.attr(el, "href")) != "" {
			return el
		}
		if el == stop {
			return -1
		}
	}
	return -1
}

// placementOfID is where a `#name` link lands (D957): the first placement of
// the element whose `id` is `name`, or of its nearest ancestor that was placed
// -- an inline element has a box and no fragment of its own. -1 for none.
func (d *Document) placementOfID(placed *port.Cells, name string) int32 {
	if name == "" {
		return -1
	}
	n := boxtree.BxCount(d.boxes)
	target := int32(-1)
	for b := int32(0); b < n && target < 0; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el >= 0 && dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkElement() &&
			d.attr(el, "id") == name {
			target = el
		}
	}
	for el := target; el >= 0; el = dom.NodeAt(d.Nodes, el, dom.NfParent()) {
		for b := int32(0); b < n; b++ {
			if boxtree.BxAt(d.boxes, b, boxtree.BfEl()) == el {
				if q := round.RdFirstPlacement(placed, b); q >= 0 {
					return q
				}
			}
		}
	}
	return -1
}

// gridLine is one `grid-*-start` or `-end` value as `tg-line` reads it (D951).
// A name is interned in the document's pair (D991); `side` is which edge of
// an area a bare name looks for first.
func (d *Document) gridLine(el int32, prop string) int32 {
	v := strings.TrimSpace(d.Value(el, prop))
	if v == "" {
		return 0
	}
	b := []byte(v)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	side := int32(0)
	if strings.HasSuffix(prop, "-end") {
		side = 1
	}
	names, text := d.gridIdents()
	return gridtemplate.TgLine(b, toks, 0, port.CellsLen(toks)/3, names, text, side)
}

// gridIdents is the document's pair of line-name arenas (D991), made the
// first time a grid asks.
func (d *Document) gridIdents() (*port.Cells, *port.Cells) {
	if d.gridNames == nil {
		d.gridNames, d.gridText = port.NewCells(), port.NewCells()
	}
	return d.gridNames, d.gridText
}

// gridColumns is every grid container's `grid-template-columns` read by
// `tg-tracks` (D951), in the arena `rd-grid-widths` takes: the box, how many
// tracks, and their cells. A list it cannot read is no explicit tracks.
func (d *Document) gridColumns() *port.Cells {
	out := port.NewCells()
	n := boxtree.BxCount(d.boxes)
	for b := int32(0); b < n; b++ {
		if boxtree.BxAt(d.boxes, b, boxtree.BfInner()) != display.ItGrid() {
			continue
		}
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el < 0 {
			continue
		}
		// THE ROWS TOO (D973), under the key `-1 - b`: `rd-grid-widths`
		// resolves them and `bl-grid` sizes its rows by them.
		for _, which := range []struct {
			prop string
			key  int32
		}{{"grid-template-columns", b}, {"grid-template-rows", -1 - b},
			// AND THE IMPLICIT TRACKS (D975).
			{"grid-auto-rows", -1000000 - b}, {"grid-auto-columns", -2000000 - b}} {
			v := strings.TrimSpace(d.Value(el, which.prop))
			if v == "" || v == "none" {
				continue
			}
			bs := []byte(v)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, bs)
			ctx := port.NewCells()
			cssvalues.CtxFill(ctx, d.fontSizeOf(d.writerOf(el, which.prop)),
				d.cfg.RootFontSize, 0, 0, 0, 0, d.cfg.ViewportWidth, d.cfg.ViewportHeight, 0)
			// `tg-emit` writes the record, and the axis's line names (D991).
			names, text := d.gridIdents()
			gridtemplate.TgEmit(bs, toks, 0, port.CellsLen(toks)/3, ctx, which.key,
				names, text, out, port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells())
		}
		// AND `grid-template-areas` (D992): each area's edges as named lines.
		if v := strings.TrimSpace(d.Value(el, "grid-template-areas")); v != "" && v != "none" {
			bs := []byte(v)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, bs)
			names, text := d.gridIdents()
			gridtemplate.TgAreas(bs, toks, 0, port.CellsLen(toks)/3, b, names, text, out,
				port.NewCells(), port.NewCells())
		}
	}
	return out
}

// flexAlign is an `align-self` or `align-items` keyword as `nome.flexcross`
// counts them; `normal` is `stretch` for a flex item, css-align-3 §6.1.
func flexAlign(v string) int32 {
	switch v {
	case "flex-start", "start", "self-start":
		return flexcross.CaFlexStart()
	case "flex-end", "end", "self-end":
		return flexcross.CaFlexEnd()
	case "center":
		return flexcross.CaCenter()
	case "baseline", "first baseline", "last baseline":
		return flexcross.CaBaseline()
	}
	return flexcross.CaStretch()
}

// The OpenType LANGUAGE tag every run is shaped with, `dflt`. The SCRIPT tag is
// each run's own (script S2): `sc-ot-tag` of the script `pa-script-runs` gave it.
const (
	dfltTag = int32('d')<<24 | int32('f')<<16 | int32('l')<<8 | int32('t')
)

// TextPass is SPEC 2.2's TEXT stage: every inline formatting context broken into
// lines, written where `rd-run` reads them. Answers how many paragraphs it measured.
//
// THE FIFTH OF THE FIVE STAGES, and the one that is not kin's: shaping needs a
// font and the pass is a loop over paragraphs, which a kin module cannot hold
// (D208, D682). That is the same reason the loop above it is the host's.
//
// IT IS A PASS OF ITS OWN AND NOT PART OF `LayoutFacts`, and the ordering is why:
// `pa-context` asks the FACTS arena whether a box establishes an inline formatting
// context, so the facts have to be complete before this can run. Folding it into
// the facts loop asks a half-filled arena about a box it has not reached.
//
// THE OUTPUT IS TWO ARENAS, which `nome.blocklayout` already reads: `lines` is two
// cells per box -- how many line boxes, and where its heights begin -- and
// `heights` holds one height per line. `bl-line-height-at` answers NOUGHT past the
// end, so a paragraph nobody measured behaves as a paragraph of no height, which is
// exactly what a document got before this existed.
func (d *Document) TextPass(e *Engine, facts, model, lines, heights,
	texts, runs, uni, atomics, intr *port.Cells, inline, dir int32) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	d.linkRows = port.NewCells()
	// AND EVERY BOX'S INTRINSIC SIZES (D938), a row a box -- the paragraphs'
	// measured here, the only place with a shaped buffer, and the rest folded
	// by `in-fill` once the pass is done.
	port.CellsDrop(intr, 0)
	for b := int32(0); b < n; b++ {
		port.CellsPush(intr, 0)
		port.CellsPush(intr, 0)
	}
	// EVERY BOX'S USED CONTENT WIDTH, which is what a paragraph breaks to
	// (D865) -- the box model holds the COMPUTED width, and a `width: auto`
	// paragraph's is the `auto` sentinel and not a width.
	widths := port.NewCells()
	for b := int32(0); b < n; b++ {
		port.CellsPush(widths, 0)
	}
	if d.boxRoot >= 0 {
		blocklayout.BlContentInline(model, d.boxes, d.boxKids, d.boxRoot,
			inline, dir, widths)
	}
	// THE TEXT INDEX IS FILLED FOR EVERY BOX BEFORE THE LOOP AND NOT INSIDE IT,
	// which is forced by which box a row belongs to: a paragraph's row is filed
	// under its TEXT box, and a text box comes AFTER its paragraph in box order.
	// Pushing a row per box as the loop reached it wrote past the end.
	//
	// `bg-none` IN THE SPACE IS WHAT MAKES AN UNFILLED ROW SAFE, so a box that is
	// not a paragraph reads as a box that paints no text rather than reading off
	// the end and getting the same answer by accident.
	for b := int32(0); b < n; b++ {
		port.CellsPush(texts, -1)
		port.CellsPush(texts, 0)
		port.CellsPush(texts, -1)
		port.CellsPush(texts, 0)
		port.CellsPush(texts, dlbuild.BgNone())
		port.CellsPush(texts, 0)
		port.CellsPush(texts, -1)
		// AND NO DECORATION STROKES (D904).
		port.CellsPush(texts, -1)
		port.CellsPush(texts, 0)
		port.CellsPush(texts, 0)
	}
	measured := int32(0)
	// THE LINE-BOX METRICS, one `nome.linebox` row per box (D896): each box's
	// own font's ascent and descent at its own size, and its own `line-height`
	// -- so a line holding a larger span is as tall as §10.8 says rather than
	// the paragraph's height.
	fs := d.faceSet()
	lmetrics := d.lineMetrics(n, fs, model)
	lbs := port.NewCells()
	// THE ARENA IS WIDENED FOR EVERY BOX FIRST, so `bl-line-count` reads a real
	// nought for a box that is not a paragraph rather than running off the end
	// of a short arena and getting the same answer by accident -- and before the
	// loop, because the loop no longer meets the boxes in the arena's order.
	lastBase := port.NewCells()
	for b := int32(0); b < n; b++ {
		port.CellsPush(lines, 0)
		port.CellsPush(lines, 0)
		port.CellsPush(lastBase, -1)
	}
	// A BOX WITH NO ELEMENT IS ANONYMOUS (CSS 2.1 §9.2.1.1): `bt-build` wraps
	// a run of inline siblings beside a block one in an anonymous block, and
	// it takes the nearest ancestor box's element for every inherited
	// property read below -- `parent` is the same walk `PaintBoxes` makes,
	// hoisted so both build it once rather than each re-deriving it.
	parent := boxParents(d.boxes, d.boxKids)
	// AND EVERY INLINE'S `unicode-bidi` AND `direction` (bidi S4), two cells
	// a box, with every box's parent: `pa-bidi-levels-inline` walks each
	// character's inlines up to its paragraph and adds the controls they
	// stand for. Only an element's inline box is asked; kin decides again
	// which boxes the cells apply to.
	bparents, ubidi := port.NewCells(), port.NewCells()
	para.PaMetricParents(d.boxes, d.boxKids, d.Nodes, bparents)
	for b := int32(0); b < n; b++ {
		kind, rtl := para.PaUbNormal(), int32(0)
		if el := boxtree.BxAt(d.boxes, b, boxtree.BfEl()); el >= 0 &&
			boxtree.BxAt(d.boxes, b, boxtree.BfOuter()) == display.OtInline() &&
			dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkElement() {
			switch strings.TrimSpace(d.Value(el, "unicode-bidi")) {
			case "embed":
				kind = para.PaUbEmbed()
			case "isolate":
				kind = para.PaUbIsolate()
			case "bidi-override":
				kind = para.PaUbBidiOverride()
			case "isolate-override":
				kind = para.PaUbIsolateOverride()
			case "plaintext":
				kind = para.PaUbPlaintext()
			}
			if strings.TrimSpace(d.Value(el, "direction")) == "rtl" {
				rtl = 1
			}
		}
		port.CellsPush(ubidi, kind)
		port.CellsPush(ubidi, rtl)
	}
	// FROM THE LAST BOX TO THE FIRST (D944), which is inside-out: an inline-
	// block's own paragraphs are numbered after the paragraph it sits in, so
	// they are broken first -- and the box itself is laid out, and its height
	// and baseline written into its metrics row, before the paragraph that
	// holds it reads that row. The top of each turn does that for the box the
	// last turn handled, which by then has all its descendants behind it.
	for b := n - 1; b >= -1; b-- {
		if b+1 < n {
			d.inlineBlockMetrics(b+1, facts, model, lines, heights, intr, lmetrics,
				lastBase)
		}
		if b < 0 {
			break
		}
		if para.PaContext(d.boxes, d.boxKids, facts, b) != 1 {
			continue
		}
		// AND IT NEEDS A FONT, which is why a paragraph can go unmeasured: nome
		// has no system font source -- `local()` is a stated gap (P2.23) -- so the
		// only font a document has is one it resolved. A paragraph with no font
		// gets no lines, which is visibly nothing rather than a guessed height.
		if d.FaceCount() == 0 {
			continue
		}
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el < 0 {
			// THE BOX ITSELF HAS NO STYLE TO ASK, BUT IT STILL HAS TEXT: an
			// anonymous block drawn a run short was this skip reading `el < 0`
			// as "nothing to measure" instead of "ask the enclosing element"
			// (found in D1005). Every read below is an INHERITED property, so
			// the enclosing box's element is the right one to ask; a NON-
			// inherited one (background, padding, border -- `Backgrounds` and
			// the box model) is never reached through `el` and stays at its
			// initial value, which is correct and untouched here.
			el = ancestorEl(d.boxes, parent, b)
			if el < 0 {
				continue
			}
		}
		lh := d.lineHeightOf(el)
		if lh <= 0 {
			// `normal` IS NOT A LENGTH, and this is a boundary rather than a
			// default: CSS 10.8.1 makes `normal` a factor of the font's own
			// metrics, which wants the per-box metrics arena `pa-line-boxes`
			// takes and this does not build. So a paragraph whose `line-height`
			// is `normal` is not measured.
			continue
		}
		// AN EMPTY GATHER IS NOT SKIPPED HERE (D1019): `pa-settle` below
		// still has to say its lines do not count, and an empty inline with
		// an edge still has one.
		cps, owner := port.NewCells(), port.NewCells()
		para.PaGatherFloats(d.boxes, d.boxKids, facts, model, d.Nodes, d.Text, b,
			cps, owner)
		// AND ITS WHITE SPACE IS COLLAPSED (D863), css-text-3 §4.1.1 -- which
		// nothing did, so a newline in the source was a forced break. It is
		// also where `<br>` becomes one. EACH CHARACTER BY ITS OWN INLINE'S
		// `white-space` (D868), so a `pre` span keeps its spaces in a normal
		// paragraph; an anonymous box's characters take the paragraph's.
		modes := port.NewCells()
		for i, last, mode := int32(0), int32(-1), int32(0); i < port.CellsLen(owner); i++ {
			if box := port.CellsAt(owner, i); box != last {
				last, mode = box, d.whiteSpace(el)
				if oe := para.PaOwnerEl(d.boxes, d.Nodes, box); oe >= 0 {
					mode = d.whiteSpace(oe)
				}
			}
			port.CellsPush(modes, mode)
		}
		para.PaWhiteSpace(modes, cps, owner, port.NewCells(),
			port.NewCells(), port.NewCells())
		// AND §9.4.2 DECIDES WHETHER ITS LINES COUNT (D1019), into
		// `af-line-box`; an empty inline with an edge gets its character.
		if para.PaSettle(d.boxes, d.boxKids, facts, model, d.Nodes, cps, owner,
			b) == 0 {
			continue
		}
		// AND `text-transform` (D890), which no host read: each character by
		// its own inline's value, after the white space is collapsed, through
		// `cm-transform` -- which may LENGTHEN the text (`ß` to `SS`), so the
		// paragraph and its owner map are replaced rather than edited.
		tts := port.NewCells()
		for i, last, mode := int32(0), int32(-1), casemap.TtNone(); i < port.CellsLen(owner); i++ {
			if box := port.CellsAt(owner, i); box != last {
				last, mode = box, d.textTransform(el)
				if oe := para.PaOwnerEl(d.boxes, d.Nodes, box); oe >= 0 {
					mode = d.textTransform(oe)
				}
			}
			port.CellsPush(tts, mode)
		}
		tcps, towner := port.NewCells(), port.NewCells()
		casemap.CmTransform(tts, cps, owner, tcps, towner)
		cps, owner = tcps, towner
		// AND EACH CHARACTER'S EMBEDDING LEVEL (bidi S3), UAX #9 over the
		// gathered text before it is shaped or broken: lines break in
		// logical order and each is reordered when drawn. The higher-level
		// protocol is CSS's -- the paragraph's level is its `direction`,
		// and its own `unicode-bidi` asks for P2/P3 (`plaintext`) or forces
		// every character to that direction (`bidi-override`, or
		// `isolate-override`, which on a block container is the same).
		// A paragraph whose every level is nought keeps EMPTY levels, which
		// every walk below reads as the identity -- the order it always had.
		levels := port.NewCells()
		{
			_, plevel := d.textAlign(el)
			plain, forced := int32(0), int32(0)
			switch strings.TrimSpace(d.Value(el, "unicode-bidi")) {
			case "plaintext":
				plain = 1
			case "bidi-override", "isolate-override":
				forced = 1
			}
			// AND EACH INLINE'S OWN `unicode-bidi` (bidi S4), as the
			// explicit controls css-writing-modes-3 §2.4.2 makes it, added
			// to a virtual copy of the text and mapped back.
			para.PaBidiLevelsInline(cps, owner, d.boxes, d.Nodes, bparents, ubidi,
				b, plevel, plain, forced, levels, port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells())
			flat := true
			for i := int32(0); i < port.CellsLen(levels) && flat; i++ {
				flat = port.CellsAt(levels, i) == 0
			}
			if flat {
				port.CellsDrop(levels, 0)
			}
		}
		// AND EACH CHARACTER'S SCRIPT (script S2), Blink's itemizer over the
		// transformed text: `scripts` holds (end, ICU script) pairs, and a
		// shaping run ends at a script boundary as well as at a face or a
		// level one, so each run is shaped with ITS script's OpenType tag
		// -- Arabic as `arab`, which is what joins it.
		scripts := port.NewCells()
		para.PaScriptRuns(cps, port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), scripts)
		// EACH CHARACTER IN ITS OWN INLINE'S FACE (D898), which `faceOf`
		// answers from the element's family, weight, style and stretch; an
		// anonymous box's characters take the paragraph's. `boxFace` is the
		// same answer by box, which is what a text row carries.
		pface := d.faceOf(fs, el)
		chface := port.NewCells()
		boxFace := map[int32]int32{}
		for i, last, f, fel := int32(0), int32(-1), pface, el; i < port.CellsLen(owner); i++ {
			if box := port.CellsAt(owner, i); box != last {
				last, f, fel = box, pface, el
				if oe := para.PaOwnerEl(d.boxes, d.Nodes, box); oe >= 0 {
					f, fel = d.faceOf(fs, oe), oe
				}
				boxFace[box] = f
			}
			// AND A CHARACTER ITS FACE CANNOT DRAW FALLS BACK (D915) to a face
			// that can, down the element's own family list first -- Fonts 4
			// §5.2 chooses per character, so a `ب` in a Latin face is drawn in
			// whichever declared face has it rather than as `.notdef`.
			cf := f
			if cp := port.CellsAt(cps, i); cp > 32 && !d.covers(fs, f, cp) {
				if g := d.faceDrawing(fs, fel, cp); g >= 0 {
					cf = g
				}
			}
			port.CellsPush(chface, cf)
		}
		// EACH CHARACTER AT ITS OWN INLINE'S `font-size` (D895). A character
		// whose box gives no size takes the paragraph's.
		psize := d.fontSizeOf(el)
		sizes := port.NewCells()
		for i, last, sz := int32(0), int32(-1), psize; i < port.CellsLen(owner); i++ {
			if box := port.CellsAt(owner, i); box != last {
				last, sz = box, psize
				if oe := para.PaOwnerEl(d.boxes, d.Nodes, box); oe >= 0 {
					if v := d.fontSizeOf(oe); v > 0 {
						sz = v
					}
				}
			}
			port.CellsPush(sizes, sz)
		}
		// THE SHAPER, driven exactly as `bb lines` drives it -- ONCE PER RUN
		// OF ONE FACE (D898), because a different face is a different shaping,
		// and each run joined to the paragraph by `sh-append`. A paragraph in
		// one face is one run and the buffer it always was.
		//
		// AND THE ADVANCES ARE BROUGHT INTO LAYOUT UNITS as each run is joined:
		// `hmtx` is in FONT units and `ln-fit` compares a line's width against
		// `avail`, which is in LAYOUT units. Each run by ITS face's em square,
		// since two faces need not share one; a face with no em square is not
		// scaled rather than scaled by nought, and neither is a paragraph with
		// no size.
		buf, norm, work, plan := port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells()
		want := port.NewCells()
		shape.ShDefaultFeatures(want)
		part, sub := port.NewCells(), port.NewCells()
		for start := int32(0); start < port.CellsLen(cps); {
			f := port.CellsAt(chface, start)
			end := start
			port.CellsDrop(sub, 0)
			for end < port.CellsLen(cps) && port.CellsAt(chface, end) == f {
				end++
			}
			// AND OF ONE DIRECTION (bidi S3): a run at an odd level is
			// shaped right to left, which its GSUB and GPOS expect, and
			// kept in logical order (`sh-shape-logical`), its paired
			// brackets mirrored first (L4) -- HarfBuzz's own order.
			end = para.PaLevelRunEnd(levels, start, end)
			// AND OF ONE SCRIPT (script S2), shaped with that script's tag;
			// joining sees only its own run (cross-run context is parked).
			end = para.PaScriptRunEnd(scripts, start, end)
			tag := script.ScTagDflt()
			for k := int32(0); k+1 < port.CellsLen(scripts); k += 2 {
				if port.CellsAt(scripts, k) > start {
					tag = script.ScOtTag(port.CellsAt(scripts, k+1))
					break
				}
			}
			rtlRun := int32(0)
			if port.CellsLen(levels) > 0 && port.CellsAt(levels, start)%2 == 1 {
				rtlRun = 1
				bidi.BdMirrorBrackets(cps, levels, start, end, sub)
			} else {
				for k := start; k < end; k++ {
					port.CellsPush(sub, port.CellsAt(cps, k))
				}
			}
			shape.ShShapeLogical(d.FaceBytes(int(f)), sub, tag, dfltTag, want,
				part, norm, work, plan, rtlRun)
			den := int32(0)
			if psize > 0 {
				_, den, _ = d.FaceAt(int(f))
			}
			// AND EACH GLYPH CARRIES ITS FACE (D914), so a text box drawn
			// in two faces is two runs.
			shape.ShAppend(buf, part, start, sizes, den, f)
			start = end
		}
		_, upem, _ := d.FaceAt(int(pface))
		// AND EACH ATOMIC INLINE'S OBJECT AS WIDE AS ITS MARGIN BOX (D927),
		// which D701 said the shaper does and no host did.
		owidths := port.NewCells()
		for ob := int32(0); ob < n; ob++ {
			port.CellsPush(owidths, para.PaOuterInline(model, ob))
		}
		para.PaObjectWidths(cps, buf, owner, owidths)
		// AND AN INLINE FLOAT'S PLACEHOLDER NO ADVANCE AT ALL (P3.13 inline
		// floats S3): it marks the float's anchor and takes no room on the
		// line -- the line is banded round the float instead.
		para.PaFloatObjects(cps, buf, owner, facts, model)
		// AND AN ABSPOS BOX'S PLACEHOLDER NO ADVANCE EITHER (P3.16): the same
		// shape as a float's, for the same reason -- its position in the
		// text is its STATIC-POSITION anchor and not a glyph with room on
		// the line.
		para.PaAbsObjects(cps, buf, owner, facts, model)
		// AND `letter-spacing` AND `word-spacing` (D891), which no host read:
		// each character's own inline's, added to the ADVANCES, so the line
		// breaker below measures with them.
		letters, words := port.NewCells(), port.NewCells()
		for i, last, ls, ws := int32(0), int32(-1), int32(0), int32(0); i < port.CellsLen(owner); i++ {
			if box := port.CellsAt(owner, i); box != last {
				oe := para.PaOwnerEl(d.boxes, d.Nodes, box)
				if oe < 0 {
					oe = el
				}
				last, ls, ws = box, d.lengthIn(oe, "letter-spacing", d.Value(oe, "letter-spacing")),
					d.lengthIn(oe, "word-spacing", d.Value(oe, "word-spacing"))
			}
			port.CellsPush(letters, ls)
			port.CellsPush(words, ws)
		}
		para.PaSpacing(cps, buf, letters, words)
		out := port.NewCells()
		// THE AVAILABLE INLINE SIZE IS THE BOX'S OWN, out of the model the facts
		// pass wrote -- which is why that pass has to have run.
		avail := port.CellsAt(widths, b)
		// AND `text-indent` (D888), which no host read: a length, or a
		// percentage of the paragraph's own width.
		indent := int32(0)
		if tv := strings.TrimSpace(d.Value(el, "text-indent")); tv != "" {
			if p := sizing.SzPctOf([]byte(tv)); p != sizing.SzAuto() {
				indent = lu.LuScale(avail, p, 6400)
			} else {
				indent = d.lengthIn(el, "text-indent", tv)
			}
		}
		// AND `tab-size` (D905), which no host read: a preserved tab went as far
		// as the font's glyph for U+0009, and is set to reach the next stop now.
		tabw, half := int32(0), int32(0)
		if space := para.PaSpaceAdvance(d.FaceBytes(int(pface)), psize, upem); space > 0 {
			tabw, half = d.tabWidth(el, space), space/2
			para.PaTabs(cps, buf, tabw, half, indent)
		}
		// THE PARAGRAPH'S MIN- AND MAX-CONTENT WIDTHS (D938), the breaker
		// with no room and with no limit, in a scratch arena of their own.
		{
			imeas := port.NewCells()
			port.CellsSet(intr, b*intrinsic.InStride()+intrinsic.InMin(),
				intrinsic.InParaMin(cps, buf, imeas))
			port.CellsSet(intr, b*intrinsic.InStride()+intrinsic.InMax(),
				intrinsic.InParaMax(cps, buf, imeas))
			// AND ITS INLINE FLOATS (P3.13 inline floats S3), whose
			// placeholders measured nothing: the paragraph is at least as
			// wide as its widest float, and its widest line is its text with
			// every float beside it.
			pmin := port.CellsAt(intr, b*intrinsic.InStride()+intrinsic.InMin())
			pmax := port.CellsAt(intr, b*intrinsic.InStride()+intrinsic.InMax())
			for i := int32(0); i < port.CellsLen(cps); i++ {
				fb := port.CellsAt(owner, i)
				if port.CellsAt(cps, i) != para.PaObject() ||
					para.PaFloatBox(facts, model, fb) != 1 {
					continue
				}
				fmin := intrinsic.InInner(d.boxes, d.boxKids, facts, model, intr, fb,
					intrinsic.InMin())
				fmax := intrinsic.InInner(d.boxes, d.boxKids, facts, model, intr, fb,
					intrinsic.InMax())
				if o := intrinsic.InOuter(model, fb, fmin); o > pmin {
					pmin = o
				}
				pmax += intrinsic.InOuter(model, fb, fmax)
			}
			port.CellsSet(intr, b*intrinsic.InStride()+intrinsic.InMin(), pmin)
			port.CellsSet(intr, b*intrinsic.InStride()+intrinsic.InMax(), pmax)
		}
		count := para.PaLinesIndent(cps, buf, avail, out, indent)
		// AND BESIDE A FLOAT (P3.13 S4): the previous round's bands for this
		// paragraph, in its content box, and where there are any the lines
		// are broken against them -- each line its own room and its own
		// start (`pa-lines-band`), a line that fits beside no float moved
		// down past it. `lh` is the height each line is ASSUMED to be when
		// its band is asked, the paragraph's own `line-height`. Hyphenation
		// and the tab re-measure are the un-banded breaker's and are not
		// asked of a banded paragraph.
		flts, spots := port.NewCells(), port.NewCells()
		_, frtl := d.textAlign(el)
		banded := d.bands != nil && round.RdParaFlts(d.bands, b, frtl, avail, flts) > 0
		if banded {
			// THE BANDS ARE PHYSICAL (`rd-para-bands` reads `placed`), and
			// `nome.floats` measures from the START edge -- the right one in
			// right-to-left text -- so `rd-para-flts` mirrors each across the
			// column, its side with it, by the paragraph's OWN direction
			// (D1018).
			count = para.PaLinesBand(cps, buf, avail, out, indent, flts, spots,
				0, lh)
		}
		// AND `hyphens` (D894), which no host read: `auto` adds P3.12's
		// patterns where the language is one there are patterns for -- css-
		// text-3 §5.4 hyphenates only a KNOWN language, and the checkout
		// carries American English -- and `none` takes the author's own soft
		// hyphens away. A hyphenated line draws a hyphen at its end.
		hflags := port.NewCells()
		hglyph, hyw := int32(-1), int32(0)
		if hmode := d.hyphensMode(el); hmode != lnk.LnHyManual() && !banded {
			hyps := port.NewCells()
			if hmode == lnk.LnHyAuto() && d.englishAt(el) {
				lnk.LnHyphens(cps, port.NewCells(), port.NewCells(), port.NewCells(),
					hyps, 2, 3, hmode)
				face := d.FaceBytes(int(pface))
				hglyph = para.PaHyphenGlyph(face)
				if size := d.fontSizeOf(el); size > 0 {
					hyw = para.PaHyphenAdvance(face, hglyph, size, upem)
				}
			}
			count = para.PaLinesHyphenated(cps, buf, avail, hyps, hyw, hmode,
				port.NewCells(), out, hflags, indent)
		}
		// AND A TAB ON A WRAPPED LINE (D936): its stop was measured before the
		// lines were known, so it is measured again from the start of the line
		// it landed on, and where that changed an advance the lines are broken
		// once more with the new widths and the tabs measured once more.
		// A HYPHENATED paragraph keeps its lines and takes the new advances,
		// since breaking it again is the hyphenation pass's and not this one's.
		if tabw > 0 && !banded && para.PaRetab(cps, buf, out, tabw, half, indent) > 0 &&
			d.hyphensMode(el) == lnk.LnHyManual() {
			count = para.PaLinesIndent(cps, buf, avail, out, indent)
			para.PaRetab(cps, buf, out, tabw, half, indent)
		}
		if count <= 0 {
			continue
		}
		// EACH BANDED LINE'S DROP, its spot's top less where the line before
		// it ended: nought for a line that fit where it was, the distance
		// past a float for one that did not. It is added to that line's
		// height, so layout makes room for it, and to every baseline from
		// that line on. And each line's own room and start, which
		// `text-align` and `justify` measure against instead of `avail`.
		drop := make([]int32, count)
		cum := make([]int32, count)
		bandAvail := make([]int32, count)
		bandStart := make([]int32, count)
		_, prtl := d.textAlign(el)
		for i, prev, acc := int32(0), int32(0), int32(0); i < count; i++ {
			bandAvail[i] = avail
			if !banded {
				continue
			}
			top := lnk.LnSpotTop(spots, i)
			drop[i] = top - prev
			acc += drop[i]
			cum[i] = acc
			prev = top + lh
			bandAvail[i] = para.PaBandAvail(flts, spots, i, lh, avail)
			bandStart[i] = lnk.LnSpotInline(spots, i)
			if prtl == 1 {
				bandStart[i] = avail - bandStart[i] - bandAvail[i]
			}
		}
		// AND NO LETTER SPACING AT A LINE'S END (D909), css-text-3 §9.2 --
		// which only now, with the lines broken, has an end to take it off.
		para.PaTrimSpacing(cps, buf, letters, out)
		// AND WHERE EACH INLINE FLOAT IS ANCHORED (P3.13 inline floats S3),
		// AND EACH ABSPOS BOX (P3.16, reusing the same anchor for its
		// inline-level static position): the line its placeholder fell on,
		// paragraph-wide as `lines` and `heights` count them, and the
		// advance before it there -- the first line's `text-indent`
		// included, which `pa-anchor-before` leaves to its caller. REWRITTEN
		// EVERY PASS, as `autoBlock` is: a banded pass moves the
		// placeholder, and the float or abspos box follows it next round.
		for i := int32(0); i < port.CellsLen(cps); i++ {
			fb := port.CellsAt(owner, i)
			if port.CellsAt(cps, i) != para.PaObject() ||
				(para.PaFloatBox(facts, model, fb) != 1 &&
					para.PaAbsBox(facts, model, fb) != 1) {
				continue
			}
			aline := para.PaAnchorLine(out, i)
			before := para.PaAnchorBefore(buf, out, i)
			if aline == 0 {
				before += indent
			}
			blocklayout.BmSetAnchor(model, fb, aline, before)
		}
		// AND WHERE EACH ATOMIC INLINE LANDED ON ITS LINE (D927), which block
		// layout never sees: `rd-place-atomics` gives each a placement inside
		// this paragraph's once the paragraph has one.
		{
			align, rtl := d.textAlign(el)
			bsCells, baCells, cumCells := port.NewCells(), port.NewCells(), port.NewCells()
			for i := int32(0); i < count; i++ {
				port.CellsPush(bsCells, bandStart[i])
				port.CellsPush(baCells, bandAvail[i])
				port.CellsPush(cumCells, cum[i])
			}
			// IN VISUAL ORDER (bidi S3), so a box lands where `pa-run-of-v`
			// leaves room for it.
			para.PaPlaceAtomicsV(cps, buf, out, owner, lmetrics, d.boxes, model, b,
				blocklayout.BmAt(model, b, blocklayout.BmEdgesInlineStart()),
				blocklayout.BmAt(model, b, blocklayout.BmEdgesBlockStart()),
				align, rtl, avail, indent, bsCells, baCells, cumCells, levels,
				port.NewCells(), port.NewCells(), lbs, port.NewCells(), atomics)
		}
		// ONE HEIGHT PER LINE, each line's own (D896): `pa-line-box-height`
		// over the boxes on it, which is the paragraph's `line-height` for a
		// line in one font and more for a line holding a larger span.
		port.CellsSet(lines, b*blocklayout.BlLinesStride(), count)
		port.CellsSet(lines, b*blocklayout.BlLinesStride()+1,
			port.CellsLen(heights))
		total := int32(0)
		for i := int32(0); i < count; i++ {
			hi := para.PaCountedHeight(out, owner, lmetrics, b, i, lbs, facts) + drop[i]
			port.CellsPush(heights, hi)
			total += hi
		}
		// AND WHERE ITS LAST LINE'S BASELINE IS, below its content edge (D944):
		// an inline-block sits on its parent's line by that baseline, and
		// `bl-layout` records none.
		if count > 0 {
			port.CellsSet(lastBase, b, para.PaLineTopOf(out, owner, lmetrics, b, lbs, count-1)+
				para.PaBoxBaselineOf(out, owner, lmetrics, b, count-1, b, lbs)+cum[count-1])
			// AND BOTH INTO THE MODEL (D968), where block layout puts them on
			// the paragraph's fragment.
			blocklayout.BmSetBaselines(model, b,
				para.PaLineTopOf(out, owner, lmetrics, b, lbs, 0)+
					para.PaBoxBaselineOf(out, owner, lmetrics, b, 0, b, lbs)+cum[0],
				port.CellsAt(lastBase, b))
		}
		// AND THE PARAGRAPH'S FULL HEIGHT GOES INTO THE BOX MODEL, which is what
		// `bl-para-size` says the caller must do in its own words: `the caller
		// resolved the paragraph's height from ALL its lines and wrote it into the
		// box model, which is right for a paragraph that fits and is exactly the
		// overflow when it does not`.
		//
		// WITHOUT IT A PARAGRAPH CANNOT BREAK, and the reason is a circle: a child
		// is laid out with NO room first, and the parent re-lays it with the room
		// that is LEFT only when `bl-taller` says it does not fit. A paragraph
		// whose model height is `auto` measures nought on that pass, so it always
		// fits, so the room is never handed down, so its lines are never taken.
		// The height written here is what breaks the circle.
		//
		// ONLY WHEN THE HEIGHT IS AUTO, because a declared one wins -- CSS 10.6.3
		// sizes a block box by its content only when the property says `auto`, and
		// a paragraph is a block box like any other.
		//
		// AND AGAIN ON A LATER PASS (P3.13 S4) for a paragraph whose height
		// was `auto` before the first one wrote it: a banded paragraph has
		// more lines than it had, and the first pass's answer is not the
		// author's.
		if blocklayout.BmAt(model, b, blocklayout.BmBlockSize()) ==
			sizing.SzAuto() || d.autoBlock[b] {
			if d.autoBlock == nil {
				d.autoBlock = map[int32]bool{}
			}
			d.autoBlock[b] = true
			port.CellsSet(model, b*blocklayout.BmStride()+
				blocklayout.BmBlockSize(), total)
		}
		// AND THE GLYPH RUNS, one per line, which is the last thing the TEXT
		// stage owes a backend: everything above says where a line IS, and this
		// says which glyphs are on it.
		//
		// THE POSITIONS ARE RELATIVE TO THE BOX and not to the page, because this
		// stage runs ONCE and a box may land on any page (D836's loop). The
		// producer adds the fragment's origin when it draws.
		//
		// AND THE ORIGIN IS THE CONTENT BOX INSIDE THE BORDER BOX, because the
		// fragment's rectangle is the border box -- the same rectangle a
		// background fills -- so the text starts one edge in on each axis.
		// AND WHAT EACH GLYPH STANDS FOR, which is 9.10.3's ToUnicode and the
		// difference between text that DRAWS and text that COPIES. This is the
		// last point where a glyph and its character are one array read apart:
		// the runs below carry ids and positions and forget the text.
		para.PaUnicodeFaced(cps, buf, uni)
		if colour, ok := d.colourOf(el, "color"); ok {
			size := d.fontSizeOf(el)
			// THE ASCENT AND THE DESCENT COME FROM `hhea` AND ARE SCALED LIKE THE
			// ADVANCES (D838), per box now, in `lineMetrics` (D896).
			align, rtl := d.textAlign(el)
			x0 := blocklayout.BmAt(model, b, blocklayout.BmEdgesInlineStart())
			y0 := blocklayout.BmAt(model, b, blocklayout.BmEdgesBlockStart())
			// ONE ROW PER TEXT BOX (D893), which is what Appendix E paints --
			// `pa-content` per TEXT box -- and what lets a `<span>` be drawn in
			// its own colour: each text box's row holds, per line, only the
			// glyphs whose characters it owns, while `pa-run-of` moves the pen
			// over every glyph, so each lands where the whole line put it. The
			// runs stay positioned in the paragraph's border box and every row
			// names the paragraph as their owner. A hidden text box files no row
			// (D889), which makes `visibility` a span's own too.
			run := port.NewCells()
			// EACH LINE'S GLYPHS IN VISUAL ORDER (bidi S3), L2 over the
			// line's drawn slice -- once a line, and read by every text box.
			vis := make([]*port.Cells, count)
			glevels := port.NewCells()
			for i := int32(0); i < count; i++ {
				vis[i] = port.NewCells()
				para.PaVisualGlyphs(buf, cps, out, i, levels, glevels, vis[i])
			}
			seen := map[int32]bool{}
			for k := int32(0); k < port.CellsLen(owner); k++ {
				tb := port.CellsAt(owner, k)
				if seen[tb] {
					continue
				}
				seen[tb] = true
				tel := boxtree.BxAt(d.boxes, tb, boxtree.BfEl())
				if tel < 0 || dom.NodeAt(d.Nodes, tel, dom.NfKind()) != dom.NkText() || d.hidden(tel) {
					continue
				}
				tcolour := colour
				if pe := dom.NodeAt(d.Nodes, tel, dom.NfParent()); pe >= 0 {
					if c, ok := d.colourOf(pe, "color"); ok {
						tcolour = c
					}
				}
				// ITS OWN SIZE, which the PDF's `Tf` is (D895).
				tsize := size
				if pe := dom.NodeAt(d.Nodes, tel, dom.NfParent()); pe >= 0 {
					if v := d.fontSizeOf(pe); v > 0 {
						tsize = v
					}
				}
				// AND ITS DECORATIONS (D904): which lines, and the stroke
				// geometry from its own face at its own size.
				decs := d.decorationsOf(tel)
				dface := d.FaceBytes(int(boxFace[tb]))
				_, dupem, _ := d.FaceAt(int(boxFace[tb]))
				strokes := port.NewCells()
				ext, lext := port.NewCells(), port.NewCells()
				at := port.CellsLen(runs)
				for i := int32(0); i < count; i++ {
					// A BASELINE AND NOT A LINE TOP: a glyph's origin sits on
					// the baseline, which is `lb-above` down from the line box's
					// top. AND WHERE ON ITS LINE IT STARTS, `text-align` (D866),
					// AND WHAT A JUSTIFIED LINE IS STRETCHED TO (D867).
					// BESIDE A FLOAT (S4), in the line's own band.
					lx := x0 + bandStart[i] + para.PaLineOffset(cps, out, i, align, rtl,
						bandAvail[i], indent)
					// AND EACH LINE'S OWN TOP AND BASELINE (D896).
					// AND THE TEXT BOX'S OWN BASELINE ON IT (D900), which its
					// `vertical-align` raises or lowers from the line's.
					ly := y0 + para.PaLineTopOf(out, owner, lmetrics, b, lbs, i) +
						para.PaBoxBaselineOf(out, owner, lmetrics, b, i, tb, lbs) + cum[i]
					stretch := para.PaLineStretch(cps, out, i, align, bandAvail[i], indent)
					n := para.PaRunOfV(cps, buf, out, owner, tb, i, lx, ly, stretch,
						vis[i], run)
					// AND WHERE A LINK'S TEXT IS (D956): the pen before its first
					// glyph and after its last on this line, its own ascent above
					// the baseline and descent below -- the content area a reader
					// highlights, ONE RECTANGLE A VISUAL PIECE (bidi S5): a
					// reorder (D1022/D1023) can put a character that is not the
					// link's between two that are, and a single rectangle across
					// that gap would highlight glyphs the link does not own.
					if a := d.linkOf(tel, el); a >= 0 {
						np := para.PaRunPiecesV(cps, buf, out, owner, tb, i, lx,
							stretch, vis[i], lext)
						asc := para.PaMetricAt(lmetrics, tb, 0)
						desc := para.PaMetricAt(lmetrics, tb, 1)
						for pi := int32(0); pi < np; pi++ {
							lo, hi := port.CellsAt(lext, pi*2), port.CellsAt(lext, pi*2+1)
							for _, v := range []int32{a, b, lo, ly - asc, hi - lo, asc + desc} {
								port.CellsPush(d.linkRows, v)
							}
						}
					}
					// AND A DECORATION'S STROKE, the same reason: one per
					// visual piece, not one across whatever sits in the gap.
					if len(decs) > 0 {
						np := para.PaRunPiecesV(cps, buf, out, owner, tb, i, lx,
							stretch, vis[i], ext)
						for pi := int32(0); pi < np; pi++ {
							lo, hi := port.CellsAt(ext, pi*2), port.CellsAt(ext, pi*2+1)
							for _, dec := range decs {
								d.pushStrokes(strokes, dec, dface, dupem, tsize, lo, hi, ly)
							}
						}
					}
					// THE HYPHEN IS THE LAST CHARACTER'S BOX'S, drawn where the
					// line's width -- which counts it -- ends (D894).
					if i < port.CellsLen(hflags) && port.CellsAt(hflags, i) == 1 && hglyph >= 0 {
						if end := lnk.LnLineEnd(out, i); end > 0 && port.CellsAt(owner, end-1) == tb {
							// IN THE FACE IT WAS FOUND IN (D914).
							port.CellsPush(run, hglyph+(pface+1)*shape.ShFaceUnit())
							port.CellsPush(run, lx+lnk.LnLineWidth(out, i)-hyw)
							port.CellsPush(run, ly)
							n++
						}
					}
					port.CellsPush(runs, n)
					for c := int32(0); c < port.CellsLen(run); c++ {
						port.CellsPush(runs, port.CellsAt(run, c))
					}
				}
				row := tb * dlbuild.TxStride()
				port.CellsSet(texts, row, at)
				port.CellsSet(texts, row+1, count)
				// AND ITS OWN FACE (D898), the `/Fn` its glyphs are drawn in.
				port.CellsSet(texts, row+2, boxFace[tb])
				port.CellsSet(texts, row+3, tsize)
				port.CellsSet(texts, row+4, displaylist.DlSrgb())
				port.CellsSet(texts, row+5, tcolour)
				port.CellsSet(texts, row+6, b)
				// AND ITS STROKES AFTER ITS RUNS, which `db-glyphs` reads by
				// index and never walks into.
				port.CellsSet(texts, row+7, -1)
				port.CellsSet(texts, row+8, 0)
				if k := port.CellsLen(strokes); k > 0 {
					port.CellsSet(texts, row+7, port.CellsLen(runs))
					port.CellsSet(texts, row+8, k/dlbuild.DkStride())
					port.CellsSet(texts, row+9, 0)
					for c := int32(0); c < k; c++ {
						port.CellsPush(runs, port.CellsAt(strokes, c))
					}
				}
			}
		}
		measured++
	}
	return measured
}

// tabWidth is the distance between tab stops (D905): `tab-size` as a NUMBER of
// spaces, each the space's advance with the paragraph's `letter-spacing` and
// `word-spacing` added -- css-text-3 §4.2 counts them -- or as a length. Its
// initial value, 8, is the property table's, which `Value` answers when nothing
// is declared -- so there is no default here to disagree with it.
func (d *Document) tabWidth(el, space int32) int32 {
	v := strings.TrimSpace(d.Value(el, "tab-size"))
	per := space + d.lengthIn(el, "letter-spacing", d.Value(el, "letter-spacing")) +
		d.lengthIn(el, "word-spacing", d.Value(el, "word-spacing"))
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		return int32(math.Floor(n*float64(per) + 0.5))
	}
	return d.lengthIn(el, "tab-size", v)
}

// The three `text-decoration-line` values that draw, as bits (D904).
const (
	decoUnder   = 1
	decoOver    = 2
	decoThrough = 4
)

// A decorator is one decorating box's lines (D917): which, in what colour, how
// thick (-1 for the font's own) and whether `double`.
type decorator struct {
	lines, colour, thick, style int32
	double                      bool
}

// decorationsOf is every decorating box a text node is inside (D904, D917).
// `text-decoration-line` does not inherit, but a decoration PROPAGATES:
// css-text-decor-3 §2.1 draws a decorating box's lines across all its in-flow
// descendants' text, and draws them IN ITS OWN colour, thickness and style -- so
// a red underline around a blue line-through is two decorators and not one
// decoration in whichever colour was nearest. Innermost first.
func (d *Document) decorationsOf(text int32) []decorator {
	var out []decorator
	for e := dom.NodeAt(d.Nodes, text, dom.NfParent()); e >= 0; e = dom.NodeAt(d.Nodes, e, dom.NfParent()) {
		if dom.NodeAt(d.Nodes, e, dom.NfKind()) != dom.NkElement() {
			continue
		}
		dec := decorator{thick: -1}
		for _, w := range strings.Fields(d.Value(e, "text-decoration-line")) {
			switch w {
			case "underline":
				dec.lines |= decoUnder
			case "overline":
				dec.lines |= decoOver
			case "line-through":
				dec.lines |= decoThrough
			}
		}
		if dec.lines == 0 {
			continue
		}
		if c, ok := d.colourOf(e, "text-decoration-color"); ok {
			dec.colour = c
		} else if c, ok := d.colourOf(e, "color"); ok {
			dec.colour = c
		}
		// `auto` and `from-font` are the font's `post` thickness; a length is
		// itself, in the decorating box's own `em`.
		switch t := strings.TrimSpace(d.Value(e, "text-decoration-thickness")); t {
		case "", "auto", "from-font":
		default:
			if v := d.lengthIn(e, "text-decoration-thickness", t); v > 0 {
				dec.thick = v
			}
		}
		// AND THE STYLE (D933): `double` is two solid strokes; `dotted`,
		// `dashed` and `wavy` ride in the stroke for the producer to draw.
		switch strings.TrimSpace(d.Value(e, "text-decoration-style")) {
		case "double":
			dec.double = true
		case "dotted":
			dec.style = dlbuild.DkDotted()
		case "dashed":
			dec.style = dlbuild.DkDashed()
		case "wavy":
			dec.style = dlbuild.DkWavy()
		}
		out = append(out, dec)
	}
	return out
}

// pushStrokes is one decorator's strokes on one line, seven cells each, from x
// `lo` to `hi` about the baseline `y` (D904, D917, D933). THE FONT PLACES THEM:
// `post`'s underline position is the TOP of the underline, below the baseline,
// and its thickness is every stroke's unless the decorator names one; an
// overline sits on the ascent; and a line-through is where `OS/2` puts it --
// `yStrikeoutPosition` its top, `yStrikeoutSize` its thickness -- or centred on
// half the x-height in a font with no `OS/2`. A `double` line is two strokes a
// thickness apart, the second further from the text; the seventh cell is the
// style the producer draws `dotted`, `dashed` and `wavy` in.
func (d *Document) pushStrokes(strokes *port.Cells, dec decorator, face []byte,
	upem, size, lo, hi, y int32) {
	if upem <= 0 || hi <= lo {
		return
	}
	th := dec.thick
	if th <= 0 {
		th = lu.LuScale(metrics.UnderlineThickness(face), size, upem)
	}
	if th <= 0 {
		th = size / 16
	}
	if th <= 0 {
		th = 1
	}
	xh := size / 2
	if x := metrics.XHeight(face); x > 0 {
		xh = lu.LuScale(x, size, upem)
	}
	push := func(kind, top int32) {
		for _, v := range []int32{kind, lo, top, hi - lo, th, dec.colour, dec.style} {
			port.CellsPush(strokes, v)
		}
	}
	if dec.lines&decoUnder != 0 {
		top := y + lu.LuScale(-metrics.UnderlinePosition(face), size, upem)
		push(dlbuild.DkBeneath(), top)
		if dec.double {
			push(dlbuild.DkBeneath(), top+2*th)
		}
	}
	if dec.lines&decoOver != 0 {
		top := y - lu.LuScale(metrics.HheaAscender(face), size, upem)
		push(dlbuild.DkBeneath(), top)
		if dec.double {
			push(dlbuild.DkBeneath(), top-2*th)
		}
	}
	if dec.lines&decoThrough != 0 {
		// THE FONT'S OWN STRIKEOUT (D933), where it has one: its top and, if the
		// decorator named no thickness, its size.
		top := y - xh/2 - th/2
		if p := metrics.StrikeoutPosition(face); p > 0 {
			if dec.thick <= 0 {
				if sz := lu.LuScale(metrics.StrikeoutSize(face), size, upem); sz > 0 {
					th = sz
				}
			}
			top = y - lu.LuScale(p, size, upem)
		}
		if dec.double {
			push(dlbuild.DkThrough(), top-th)
			push(dlbuild.DkThrough(), top+th)
		} else {
			push(dlbuild.DkThrough(), top)
		}
	}
}

// sideName is the physical side `wm-physical` answered, as CSS spells it.
func sideName(px int32) string {
	switch px {
	case wm.PxTop():
		return "top"
	case wm.PxRight():
		return "right"
	case wm.PxBottom():
		return "bottom"
	}
	return "left"
}

// edgeLen is one side of `margin`, `border` or `padding` in LayoutUnits, asked for
// by the physical side the logical term names in this box's writing mode.
//
// `border` IS `border-<side>-width`, which is the one of the three whose longhand
// is not the property plus the side -- and reading `border-<side>` instead would
// read a shorthand whose computed value is not a length at all.
func (d *Document) edgeLen(el int32, which string, term, mode, used int32) int32 {
	side := sideName(wm.WmPhysical(term, mode, used))
	prop := which + "-" + side
	if which == "border" {
		return d.borderWidth(el, side)
	}
	// AN `auto` MARGIN IS `sz-auto` AND NOT NOUGHT (D886): §10.3.3 solves for
	// it, which is what centres `margin: 0 auto` -- and `lengthLu` answered 0,
	// so no box had ever been centred. A block-axis one is nought in layout.
	if which == "margin" && strings.TrimSpace(d.Value(el, prop)) == "auto" {
		return sizing.SzAuto()
	}
	// A PERCENTAGE IS LAYOUT'S, and a `calc()` holding one is its length here
	// with the percentage added by `bm-resolve-edges` (D907) -- nought for a
	// bare one, which is what this answered before.
	if v := d.Value(el, prop); strings.Contains(v, "%") {
		if _, add, ok := d.lengthSplit(el, prop, v); ok {
			return add
		}
		return 0
	}
	return d.lengthIn(el, prop, d.Value(el, prop))
}

// pctOrSplit is a property's percentage in 64ths of one and the length a
// `calc()` adds to it, for a bare percentage or a linear `calc()` (D907); not ok
// for anything else.
func (d *Document) pctOrSplit(el int32, prop string) (int32, int32, bool) {
	v := strings.TrimSpace(d.Value(el, prop))
	if p := sizing.SzPctOf([]byte(v)); p != sizing.SzAuto() {
		return p, 0, true
	}
	if !strings.Contains(v, "%") {
		return 0, 0, false
	}
	return d.lengthSplit(el, prop, v)
}

// sizeLen is `width` or `height` in LayoutUnits, or `sz-auto` for the keyword and
// for anything this does not resolve.
//
// AND A PERCENTAGE IS `sz-auto` HERE, because it resolves against the containing
// block's size, which is layout's to know: the caller hands it to `bm-set-pct`
// and `bl-inline-size` resolves it (D877).
func (d *Document) sizeLen(el int32, prop string) int32 {
	v := strings.TrimSpace(d.Value(el, prop))
	// ANY PERCENTAGE, bare or inside a `calc()` (D906): a `calc(100% - 20px)`
	// is not a length until layout, and was nought here.
	if v == "" || v == "auto" || strings.Contains(v, "%") {
		return sizing.SzAuto()
	}
	return d.lengthIn(el, prop, v)
}

// lengthLu turns one computed length into LayoutUnits, or 0.
//
// THE SAME DOOR A `calc()` GOES THROUGH, because `abs-length` resolves both -- so
// `margin-top: calc(1em + 2px)` costs nothing extra here.
func (d *Document) lengthLu(text string) int32 {
	return d.lengthWith(d.lengthContext(), text)
}

// lengthWith is `lengthLu` in a context the caller built.
func (d *Document) lengthWith(ctx *port.Cells, text string) int32 {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0
	}
	b := []byte(t)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	prog, ops, stack := port.NewCells(), port.NewCells(), port.NewCells()
	if cssvalues.AbsLength(prog, ops, stack, ctx, b, toks, 0,
		port.CellsLen(toks)) != cssvalues.EvLength() {
		return 0
	}
	return cssvalues.MathValue(stack)
}

// PaintBoxes fills `nome.paint`'s box arena from the box tree -- six cells a box,
// in tree order. Answers how many boxes it wrote.
//
// THE INDEX IS THE BOX TREE'S, and that is the whole reason this is one function
// rather than three: `pa-order` answers steps naming a PAINT-ARENA index, and
// `db-page` looks that index up in the placement record and in the colour arena,
// both of which are indexed by BOX. The three agree only because one row goes in
// per box, in box order, and nothing here may skip a box -- an anonymous box gets
// a row like any other, because it paints a background if it was given one.
//
// boxParents is every box's parent, derived rather than read because the box
// tree does not carry one: `bf-first` and `bf-count` address a contiguous run
// of children, so the parent of every box is found by walking the runs once.
// The root's is -1.
func boxParents(boxes, kids *port.Cells) []int32 {
	n := boxtree.BxCount(boxes)
	parent := make([]int32, n)
	for i := range parent {
		parent[i] = -1
	}
	for b := int32(0); b < n; b++ {
		for k := int32(0); k < boxtree.BxAt(boxes, b, boxtree.BfCount()); k++ {
			if kid := boxtree.BxKid(boxes, kids, b, k); kid >= 0 && kid < n {
				parent[kid] = b
			}
		}
	}
	return parent
}

// ancestorEl is the element of the nearest ancestor box that has one --
// CSS 2.1 §9.2.1.1: an anonymous box (`bf-el` -1) is not itself styled, so
// every INHERITED property it is asked for reads as the enclosing
// non-anonymous box's computed value, which this walk finds. A box that
// already has an element answers it unchanged; the walk ends at -1 (the
// root's own parent) same as before if none is found.
func ancestorEl(boxes *port.Cells, parent []int32, b int32) int32 {
	for b >= 0 {
		if el := boxtree.BxAt(boxes, b, boxtree.BfEl()); el >= 0 {
			return el
		}
		b = parent[b]
	}
	return -1
}

func (d *Document) PaintBoxes(e *Engine, out *port.Cells) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	parent := boxParents(d.boxes, d.boxKids)
	port.CellsDrop(out, 0)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		kind := paint.PaBlock()
		// AN INLINE FLOAT PAINTS AS THE BLOCK §9.7 MAKES IT (P3.13 inline
		// floats S3): the box tree keeps it outer-inline only to anchor it,
		// and `pa-inline` would paint its background in its paragraph's line
		// boxes as well as at step 5, and its text in its parent's lines.
		if boxtree.BxAt(d.boxes, b, boxtree.BfOuter()) == display.OtInline() &&
			!d.floats(el) {
			kind = paint.PaInline()
		}
		// AND A REPLACED ELEMENT IS `pa-replaced`, WHICH IS THE OTHER HALF OF WHAT
		// MAKES A CONTENT STEP EXIST. Appendix E's step 6 has two branches and
		// the kind is what chooses between them: `if the element is a block-level
		// replaced element, then: the replaced content, ATOMICALLY`, and
		// otherwise the line boxes. A paint arena that called an `<img>` an
		// ordinary block got no content step for it at all.
		//
		// AN ELEMENT WITH AN IMAGE IS WHAT `replaced` MEANS HERE, which is narrow
		// and says so: §15.4's `<object>` that represents a plugin or a nested
		// navigable is replaced too, and nome resolves neither.
		if el >= 0 {
			if _, _, ok := d.ImageOf(el); ok {
				if kind == paint.PaInline() {
					kind = paint.PaInlineReplaced()
				} else {
					kind = paint.PaReplaced()
				}
			}
		}
		// AND A TEXT BOX IS `pa-text`, WHICH IS WHAT MAKES A CONTENT STEP EXIST.
		// Appendix E's step 6 walks a block's line boxes and emits `pa-content`
		// for each TEXT box in them; a paint arena that called text an ordinary
		// inline box got a background step for it and no content step at all, so
		// no glyph could be drawn however well the run was built.
		//
		// `bf-el` HOLDS THE NODE FOR A TEXT BOX, which is the box tree's own
		// convention and the only way to tell one: it is not a different field,
		// so the question is asked of the DOM.
		if el >= 0 && dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkText() {
			kind = paint.PaText()
		}
		// AN ANONYMOUS BOX HAS NO STYLE TO ASK, so it is an in-flow block that
		// makes no stacking context. That is what it IS rather than a default:
		// a box the document did not ask for cannot have been positioned.
		posed, zauto, z, floats := int32(0), int32(1), int32(0), int32(0)
		if el >= 0 {
			switch strings.TrimSpace(d.Value(el, "position")) {
			case "relative", "absolute", "fixed", "sticky":
				posed = 1
			}
			if f := strings.TrimSpace(d.Value(el, "float")); f == "left" || f == "right" {
				floats = 1
			}
			// `z-index: auto` IS THE INITIAL VALUE and an integer is the only
			// other thing it can be, so anything that does not parse as one is
			// `auto` -- which is what a cascade that answered `inherit` or
			// nothing at all leaves behind.
			if zi := strings.TrimSpace(d.Value(el, "z-index")); zi != "" && zi != "auto" {
				if v, err := strconv.ParseInt(zi, 10, 32); err == nil {
					zauto, z = 0, int32(v)
				}
			}
			// AND `opacity` BELOW ONE MAKES A STACKING CONTEXT (D918), which is
			// the trigger `nome.paint` already knew and no host reported: the
			// box paints at the order a positioned `z-index: 0` box would, and
			// as a unit, which is what lets its steps be bracketed as a group.
			if d.opacityOf(el) < 255 {
				bits := paint.PaTrOpacity()
				posed, z, zauto = paint.PaAsPositioned(posed, bits),
					paint.PaAsZ(z, zauto, bits), paint.PaAsZAuto(zauto, bits)
			}
		}
		port.CellsPush(out, parent[b])
		port.CellsPush(out, kind)
		port.CellsPush(out, posed)
		port.CellsPush(out, zauto)
		port.CellsPush(out, z)
		port.CellsPush(out, floats)
	}
	return n
}

// Backgrounds fills `nome.dlbuild`'s colour arena -- two cells a box, the colour
// space and the word -- from the cascade. Answers how many boxes it wrote.
//
// THE HOST READS THE DECLARATIONS AND kin DOES THE ARITHMETIC (D208), which is
// the same division the box model and the adjoining facts already use: no kin
// module can ask the cascade, so the producer takes an arena and this is what
// fills it.
//
// A BOX WITH NO BACKGROUND IS `bg-none` AND NOT A TRANSPARENT ONE. The initial
// value of `background-color` IS `transparent`, so a cascade that answered it is
// a box that declared nothing -- and the distinction `nome.dlbuild` builds in is
// between a box the producer SKIPS and a fill a backend may still have to honour.
// This resolves it the only way it can be resolved from here: an alpha of nought
// is `bg-none`, because a fill nobody can see is a command nobody needs. A page
// with a hundred transparent boxes would otherwise be a hundred commands.
//
// AND A COLOUR THAT IS NOT sRGB IS `bg-none` TOO, which is `ck-space` doing its
// job: `lab(50 -20 0)` has no r, g and b until P5.7's conversions land, and
// painting it black would paint it without anything saying so.
// hidden is whether an element's box paints nothing -- `visibility: hidden` or
// `collapse`, css-display-3 §4 -- while still taking its space (D889). The
// property is INHERITED, so a text node answers for its parent element. Each
// paint producer asks it and writes its own `nothing` for a hidden box, which
// is why layout needs no flag.
func (d *Document) hidden(el int32) bool {
	if el < 0 {
		return false
	}
	if dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkText() {
		el = dom.NodeAt(d.Nodes, el, dom.NfParent())
		if el < 0 {
			return false
		}
	}
	v := strings.TrimSpace(d.Value(el, "visibility"))
	return v == "hidden" || v == "collapse"
}

func (d *Document) Backgrounds(e *Engine, out *port.Cells) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	port.CellsDrop(out, 0)
	for b := int32(0); b < n; b++ {
		space, word := dlbuild.BgNone(), int32(0)
		if el := boxtree.BxAt(d.boxes, b, boxtree.BfEl()); el >= 0 && !d.hidden(el) {
			if w, ok := d.colourOf(el, "background-color"); ok {
				space, word = displaylist.DlSrgb(), w
			}
		}
		port.CellsPush(out, space)
		port.CellsPush(out, word)
		// AND THE BOX'S `opacity` AS AN ALPHA (D918), the arena's third cell.
		alpha := int32(255)
		if el := boxtree.BxAt(d.boxes, b, boxtree.BfEl()); el >= 0 {
			alpha = d.opacityOf(el)
		}
		port.CellsPush(out, alpha)
		// AND `background-clip` AND THE FOUR PADDINGS (D925), which with the
		// border widths are what the painting and positioning areas are made
		// of: `db-page` steps the fragment in by them.
		clipBox, pads := clip.CpBorder(), [4]int32{}
		if el := boxtree.BxAt(d.boxes, b, boxtree.BfEl()); el >= 0 && !d.hidden(el) &&
			dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkElement() {
			clipBox = boxCode(d.Value(el, "background-clip"), clip.CpBorder())
			for i, side := range []string{"top", "right", "bottom", "left"} {
				pads[i] = d.paddingOf(el, side)
			}
		}
		port.CellsPush(out, clipBox)
		for _, p := range pads {
			port.CellsPush(out, p)
		}
	}
	return n
}

// boxCode is one `<visual-box>` keyword -- `background-clip`'s or
// `background-origin`'s -- as `nome.clip`'s box code, or `absent` when the value
// names none. A comma list is §2.1's layers and the LAST is the bottom one,
// which is the one the background colour is painted with.
func boxCode(text string, absent int32) int32 {
	parts := strings.Split(text, ",")
	switch strings.TrimSpace(parts[len(parts)-1]) {
	case "border-box":
		return clip.CpBorder()
	case "padding-box":
		return clip.CpPadding()
	case "content-box":
		return clip.CpContent()
	}
	return absent
}

// paddingOf is one side's padding in LayoutUnits. A PERCENTAGE IS LAYOUT'S
// (D907) and this answers only the length a `calc()` adds to it, which is a
// stated gap for the background areas: a `padding: 10%` box positions its
// image as though unpadded on that side.
func (d *Document) paddingOf(el int32, side string) int32 {
	prop := "padding-" + side
	v := d.Value(el, prop)
	if strings.Contains(v, "%") {
		if _, add, ok := d.lengthSplit(el, prop, v); ok {
			return add
		}
		return 0
	}
	return d.lengthIn(el, prop, v)
}

// opacityOf is an element's `opacity` as an alpha from 0 to 255 (D918): a number
// or a percentage, clamped to [0, 1] as css-color-4 §3.2 says, rounded half up.
// A text node has none of its own and answers opaque, since its element's group
// already holds it.
func (d *Document) opacityOf(el int32) int32 {
	if el < 0 || dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
		return 255
	}
	v := strings.TrimSpace(d.Value(el, "opacity"))
	scale := 1.0
	if strings.HasSuffix(v, "%") {
		v, scale = strings.TrimSuffix(v, "%"), 0.01
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 255
	}
	f *= scale
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return int32(math.Floor(f*255 + 0.5))
}

// Images fills `nome.dlbuild`'s image arena -- sixteen cells a box -- from the
// resolved images and the cascade. Answers how many boxes it wrote.
//
// A REPLACED ELEMENT'S CONTENT AND NOT A BACKGROUND IMAGE. `pa-bg-image` is a
// LATTICE: `nome.background` answers a tile size, a step and a first origin, and
// whether a tape carries one command per tile or gains a tiling command of its own
// is a decision nothing has forced yet. A law asserts a `pa-bg-image` step writes
// nothing, so landing it fails that law.
//
// THE ID IS ONE PER ELEMENT WITH AN IMAGE, IN BOX ORDER, and two elements given
// one file get two ids. That is a stated boundary and not an oversight: a writer
// embeds one stream per id, so folding them is worth doing -- and `SameImage` is
// the question to ask (SPEC 5.3 rule 7, and not a comparison of sizes, since two
// fetches of one file hold the same numbers). The fold belongs with the writer,
// which is the thing that has a stream table; doing it here would mean four hosts
// agreeing on an order of discovery as well as on an answer.
func (d *Document) Images(e *Engine, out *port.Cells) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	next := int32(0)
	port.CellsDrop(out, 0)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		nw, nh, ok := int32(0), int32(0), false
		if el >= 0 {
			nw, nh, ok = d.ImageOf(el)
		}
		// A HIDDEN IMAGE KEEPS ITS ID and draws nothing (D889): the id is the
		// ordinal `Emit` embeds by, so skipping it would give every later image
		// the wrong stream.
		if ok && d.hidden(el) {
			next++
			ok = false
		}
		if !ok {
			port.CellsPush(out, -1)
			for c := int32(1); c < dlbuild.ImStride(); c++ {
				port.CellsPush(out, 0)
			}
			continue
		}
		id := next
		next++
		// THE ID IS THE ORDINAL AMONG `imageElements`, and `Emit` uses the same
		// list to find each id's bytes -- so the display list's `/Im3` and the
		// file's third XObject are one picture by construction, not by two walks
		// that happen to agree.
		// THE NATURAL SIZE IS IN CSS PIXELS AND THE ARENA IS IN LAYOUT UNITS,
		// which is the one conversion here: `ImageOf` answers a picture's size
		// after its density, and everything else on a page is in 64ths.
		nwLu := lu.LuFromPx(nw)
		nhLu := lu.LuFromPx(nh)
		// AND THE RATIO IS THE NATURAL SIZE FOR A RASTER PICTURE, which is what
		// css-images-3 §4.3.1 means by one: a PNG's ratio is its own dimensions.
		// An SVG with a `viewBox` and no `width` has a ratio and no size, and
		// answering that needs `ImageIn`'s later branches -- a stated gap.
		fit := objectFit(d.Value(el, "object-fit"))
		fx, lx, px := d.positionHalf(el, "object-position", 0)
		fy, ly, py := d.positionHalf(el, "object-position", 1)
		// AND NO CONTENT BOX (D926): `db-picture` makes it from the fragment,
		// which is the used size this cannot know.
		port.CellsPush(out, id)
		port.CellsPush(out, nwLu)
		port.CellsPush(out, nhLu)
		port.CellsPush(out, nwLu)
		port.CellsPush(out, nhLu)
		port.CellsPush(out, fit)
		port.CellsPush(out, fx)
		port.CellsPush(out, lx)
		port.CellsPush(out, px)
		port.CellsPush(out, fy)
		port.CellsPush(out, ly)
		port.CellsPush(out, py)
	}
	return n
}

// imageRow is one picture's row in `nome.pdfdl`'s image table, appending its
// stream (and palette) to `imgbytes`. A picture the writer cannot draw exactly gets
// an EMPTY row, which `pd-ops` reads as `not drawable` -- so a `Do` never names an
// XObject that was not written.
func imageRow(im *Image, imgbytes *port.Cells) []int32 {
	row := make([]int32, pdfdl.PdImageStride())
	switch {
	case im != nil && im.Kind == "jpeg":
		row[0] = port.CellsLen(imgbytes)
		row[1] = int32(len(im.Bytes))
		row[2] = jpeg.JgWidth(im.Bytes)
		row[3] = jpeg.JgHeight(im.Bytes)
		row[4] = jpeg.JgComponents(im.Bytes)
		row[5] = jpeg.JgInverted(im.Bytes)
		row[6] = pdfdl.PdKindJpeg()
		row[7] = 8
		for _, b := range im.Bytes {
			port.CellsPush(imgbytes, int32(b))
		}
	case im != nil && im.Kind == "png":
		// A PNG IS WHATEVER `pd-png-decode` MAKES OF IT (D855): its IDAT as it
		// stands when PDF can reproduce it, decoded when it cannot, and a
		// soft mask beside either when something is see-through. A file the
		// reader refuses keeps an empty row, which `pd-ops` reads as `not
		// drawable`.
		b := im.Bytes
		z := port.NewCells()
		mask := port.NewCells()
		kind := pdfdl.PdPngDecode(b, port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), z, mask)
		if kind < 0 {
			break
		}
		row[4] = pngread.PrColourChannels(b)
		row[6] = kind
		row[0] = port.CellsLen(imgbytes)
		row[1] = port.CellsLen(z)
		row[2] = pngread.PrWidth(b)
		row[3] = pngread.PrHeight(b)
		row[7] = pngread.PrDepth(b)
		for i := int32(0); i < port.CellsLen(z); i++ {
			port.CellsPush(imgbytes, port.CellsAt(z, i))
		}
		if port.CellsLen(mask) > 0 {
			row[10] = port.CellsLen(imgbytes)
			row[11] = port.CellsLen(mask)
			row[12] = pngread.PrAlphaDepth(b)
			for i := int32(0); i < port.CellsLen(mask); i++ {
				port.CellsPush(imgbytes, port.CellsAt(mask, i))
			}
		}
		// AND THE PALETTE, after the stream in the same arena: PLTE's data is
		// three bytes an entry, which is the `/Indexed` lookup as it stands.
		if at := pngread.PrFind(b, pngread.PrTagPlte()); at >= 0 {
			n := pngread.PrChunkLen(b, at)
			row[8] = port.CellsLen(imgbytes)
			row[9] = n
			for i := int32(0); i < n; i++ {
				port.CellsPush(imgbytes, int32(b[at+8+i]))
			}
		}
	}
	return row
}

// imageElements is every element a box shows a picture for, in box order -- the
// order `Images` assigns ids in, so the nth entry is image id n. ONE LIST FOR BOTH
// CALLERS, because the display list names a picture by id and the file writes its
// bytes by id, and two walks that each assigned ids would be a mismatch waiting
// for the first element that appears in two boxes.
func (d *Document) imageElements(e *Engine) []int32 {
	d.BoxTree(e)
	var out []int32
	for b := int32(0); b < boxtree.BxCount(d.boxes); b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el < 0 {
			continue
		}
		if _, _, ok := d.ImageOf(el); ok {
			out = append(out, el)
		}
	}
	return out
}

// objectFit is one `object-fit` keyword as `nome.objectfit`'s code. ANYTHING
// UNRECOGNISED IS `fill`, which is the initial value.
func objectFit(text string) int32 {
	switch strings.TrimSpace(text) {
	case "contain":
		return objectfit.OfContain()
	case "cover":
		return objectfit.OfCover()
	case "none":
		return objectfit.OfNone()
	case "scale-down":
		return objectfit.OfScaleDown()
	}
	return objectfit.OfFill()
}

// positionHalf is one axis of a `<position>` -- `background-position` or
// `object-position` -- as `bg-offset`'s triple: whether it is measured from the
// FAR edge, a length, and a percentage in `bg-whole`ths. It reads
// `positionAxes`, which is the grammar.
func (d *Document) positionHalf(el int32, property string, axis int) (int32, int32,
	int32) {
	t := d.positionAxes(el, property)
	return t[axis][0], t[axis][1], t[axis][2]
}

// positionAxes is css-backgrounds-3 §2.6's `<bg-position>` (D928), both axes:
//
//	[ left | center | right | top | bottom | <length-percentage> ]
//	| [ left | center | right | <length-percentage> ]
//	  [ top | center | bottom | <length-percentage> ]
//	| [ center | [ left | right ] <length-percentage>? ] &&
//	  [ center | [ top | bottom ] <length-percentage>? ]
//
// ONE VALUE NAMES ONE AXIS AND CENTRES THE OTHER -- `right` is right centre, and
// until D928 it was bottom right, because the one value was read for both axes.
// TWO KEYWORDS MAY COME IN EITHER ORDER, so `top left` is left top; and THREE OR
// FOUR VALUES pair a keyword with the offset after it, an offset from `right` or
// `bottom` being measured INWARD from that far edge. A comma list is §2.1's
// layers, and the first is the one this reads -- layering is its own leaf.
func (d *Document) positionAxes(el int32, property string) [2][3]int32 {
	return d.positionAxesOf(el, property, layerItem(listItems(d.Value(el, property)), 0))
}

// positionAxesOf is `positionAxes` over one layer's item of the list (D930).
func (d *Document) positionAxesOf(el int32, property, text string) [2][3]int32 {
	half := background.BgWhole() / 2
	parts := strings.Fields(strings.TrimSpace(text))
	horiz := func(t string) bool { return t == "left" || t == "right" }
	vert := func(t string) bool { return t == "top" || t == "bottom" }
	kw := func(t string) bool { return horiz(t) || vert(t) || t == "center" }
	// AN OFFSET IS A LENGTH OR A PERCENTAGE, in the element's own context.
	off := func(t string) (int32, int32) {
		if strings.HasSuffix(t, "%") {
			if v, err := strconv.ParseFloat(strings.TrimSuffix(t, "%"), 64); err == nil {
				return 0, int32(v * float64(background.BgWhole()) / 100)
			}
			return 0, 0
		}
		return d.lengthIn(el, property, t), 0
	}
	// ONE AXIS FROM A KEYWORD AND ITS OFFSET, or from a bare length-percentage.
	axis := func(k, o string) [3]int32 {
		switch k {
		case "center":
			return [3]int32{0, 0, half}
		case "left", "top", "right", "bottom":
			far := int32(0)
			if k == "right" || k == "bottom" {
				far = 1
			}
			if o == "" {
				return [3]int32{far, 0, 0}
			}
			l, p := off(o)
			return [3]int32{far, l, p}
		}
		l, p := off(k)
		return [3]int32{0, l, p}
	}
	centre := [2][3]int32{{0, 0, half}, {0, 0, half}}
	switch len(parts) {
	case 0:
		return centre
	case 1:
		if vert(parts[0]) {
			return [2][3]int32{{0, 0, half}, axis(parts[0], "")}
		}
		return [2][3]int32{axis(parts[0], ""), {0, 0, half}}
	case 2:
		a, b := parts[0], parts[1]
		if kw(a) && kw(b) && (vert(a) || horiz(b)) {
			a, b = b, a
		}
		return [2][3]int32{axis(a, ""), axis(b, "")}
	}
	// THREE OR FOUR: each keyword takes the offset after it, if one follows.
	var xs, ys [2]string
	var centres []string
	for i := 0; i < len(parts); i++ {
		k, o := parts[i], ""
		if i+1 < len(parts) && !kw(parts[i+1]) {
			o = parts[i+1]
			i++
		}
		switch {
		case horiz(k):
			xs = [2]string{k, o}
		case vert(k):
			ys = [2]string{k, o}
		default:
			centres = append(centres, k)
		}
	}
	for _, c := range centres {
		if xs[0] == "" {
			xs = [2]string{c, ""}
		} else if ys[0] == "" {
			ys = [2]string{c, ""}
		}
	}
	if xs[0] == "" || ys[0] == "" {
		return centre
	}
	return [2][3]int32{axis(xs[0], xs[1]), axis(ys[0], ys[1])}
}

// Lattices fills `nome.dlbuild`'s background-image arena -- eleven cells a box --
// by calling `bg-layer` once per box. Answers how many boxes it wrote.
//
// THE ARITHMETIC IS `bg-layer`'s AND SINCE D925 THE CALL IS `db-lattice`'s: this
// hands over what the cascade said -- the natural size, two sizing kinds and their
// values, two repetitions, two position triples and `background-origin` -- and
// the producer asks `bg-layer` with the areas the FRAGMENT makes. Until D925 this
// made the call itself with the specified `width` and `height`, which are `auto`
// for most boxes, so a background image on an auto-width block painted nothing.
//
// ONE LAYER AND NOT §2.1's LIST. `background-image: url(a), url(b)` is two layers
// painted back to front, and the arena holds one row a box. A comma list wants the
// arena to be a run per box with an index, which is `tx-*`'s shape, and the
// producer would walk it -- a stated leaf rather than a guess.
//
// AND THE POSITIONING AREA IS `background-origin`'s BOX AND THE PAINTING AREA
// `background-clip`'s: the first rides in this arena, the second in the colours
// arena because the colour is clipped by it too.
func (d *Document) Lattices(e *Engine, out *port.Cells) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	next := int32(0)
	port.CellsDrop(out, 0)
	// THE LAYERS UNDER EACH BOX'S TOP ONE (D930), appended after every box's
	// own row once the loop is done: their rows are `n` on, and each names the
	// next as its row plus one, nought ending the chain.
	var under [][]int32
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		var layers []bgLayer
		if el >= 0 {
			layers = d.bgLayers(el)
		}
		if len(layers) == 0 {
			port.CellsPush(out, -1)
			for c := int32(1); c < dlbuild.BiStride(); c++ {
				port.CellsPush(out, 0)
			}
			continue
		}
		sizes := listItems(d.Value(el, "background-size"))
		repeats := listItems(d.Value(el, "background-repeat"))
		positions := listItems(d.Value(el, "background-position"))
		origins := listItems(d.Value(el, "background-origin"))
		clips := listItems(d.Value(el, "background-clip"))
		for j, ly := range layers {
			id := next
			next++
			// THE SPECIFIED VALUES AND NOT THE LATTICE (D925), each property's
			// item for THIS layer -- §2.1's lists repeat to the images' length.
			k := ly.layer
			nwLu, nhLu := lu.LuFromPx(ly.nw), lu.LuFromPx(ly.nh)
			kx, vx := d.bgSizeHalf(el, layerItem(sizes, k), 0)
			ky, vy := d.bgSizeHalf(el, layerItem(sizes, k), 1)
			rx := bgRepeatHalf(layerItem(repeats, k), 0)
			ry := bgRepeatHalf(layerItem(repeats, k), 1)
			pos := d.positionAxesOf(el, "background-position", layerItem(positions, k))
			link := int32(0)
			if j+1 < len(layers) {
				link = n + int32(len(under)) + 1
				if j > 0 {
					link++
				}
			}
			row := []int32{id, nwLu, nhLu, nwLu, nhLu, kx, vx, ky, vy, rx, ry,
				pos[0][0], pos[0][1], pos[0][2], pos[1][0], pos[1][1], pos[1][2],
				boxCode(layerItem(origins, k), clip.CpPadding()),
				boxCode(layerItem(clips, k), clip.CpBorder()), link}
			if j == 0 {
				for _, v := range row {
					port.CellsPush(out, v)
				}
			} else {
				under = append(under, row)
			}
		}
	}
	for _, row := range under {
		for _, v := range row {
			port.CellsPush(out, v)
		}
	}
	return n
}

// bgSizeHalf is one axis of `background-size` as `bg-layer`'s kind and value.
//
// `auto auto` IS THE INITIAL VALUE, and `cover` and `contain` are single keywords
// that answer for BOTH axes -- which is why they are a kind rather than a size.
func (d *Document) bgSizeHalf(el int32, text string, axis int) (int32, int32) {
	t := strings.TrimSpace(text)
	switch t {
	case "cover":
		return background.BgCover(), 0
	case "contain":
		return background.BgContain(), 0
	}
	parts := strings.Fields(t)
	if len(parts) == 0 {
		return background.BgAuto(), 0
	}
	at := axis
	if len(parts) == 1 {
		// ONE VALUE SIZES THE FIRST AXIS AND LEAVES THE SECOND `auto`, which §2.9
		// says outright -- not `the same value twice`.
		if axis == 1 {
			return background.BgAuto(), 0
		}
		at = 0
	}
	if at >= len(parts) {
		return background.BgAuto(), 0
	}
	p := parts[at]
	if p == "auto" {
		return background.BgAuto(), 0
	}
	if strings.HasSuffix(p, "%") {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64); err == nil {
			return background.BgPercent(),
				int32(v * float64(background.BgWhole()) / 100)
		}
		return background.BgAuto(), 0
	}
	return background.BgLength(), d.lengthIn(el, "background-size", p)
}

// bgRepeatHalf is one axis of `background-repeat`. `repeat` IS THE INITIAL VALUE,
// and `repeat-x`/`repeat-y` are the two-value shorthand written as one word.
func bgRepeatHalf(text string, axis int) int32 {
	t := strings.TrimSpace(text)
	switch t {
	case "repeat-x":
		if axis == 0 {
			return background.BgRepeat()
		}
		return background.BgNoRepeat()
	case "repeat-y":
		if axis == 0 {
			return background.BgNoRepeat()
		}
		return background.BgRepeat()
	}
	parts := strings.Fields(t)
	if len(parts) == 0 {
		return background.BgRepeat()
	}
	at := axis
	if len(parts) == 1 {
		at = 0
	}
	if at >= len(parts) {
		return background.BgRepeat()
	}
	switch parts[at] {
	case "no-repeat":
		return background.BgNoRepeat()
	case "space":
		return background.BgSpace()
	case "round":
		return background.BgRound()
	}
	return background.BgRepeat()
}

// Borders fills `nome.dlbuild`'s border arena -- four sides a box and four cells
// a side, the width, the style, the colour space and the word -- from the
// cascade. Answers how many boxes it wrote.
//
// THE SIDES ARE PHYSICAL AND NOT LOGICAL, which is the one thing to get right
// here and is the opposite of `LayoutFacts`' answer two hundred lines up. Block
// layout wants `border-block-start`, because what it does with an edge is add it
// along an axis; a PAINTER wants `border-top`, because `bd-side`'s trapezium is a
// shape on the page and its corners are cut by the sides that touch them. The
// cascade answers both -- `nome.logical` maps one onto the other -- so this asks
// for the four physical ones by name and no conversion happens.
//
// AND A STYLE OF `none` OR `hidden` ZEROES THE WIDTH RATHER THAN BEING PASSED
// THROUGH AS A STYLE ALONE. css-backgrounds-3 §3.2 says the used width of such a
// side is nought, and that is load-bearing beyond the band itself: `bd-side` cuts
// the TOP band's ends by the left and right widths, so a `border-left-style:
// none` that kept its width would mitre the top band against a band that is not
// there.
func (d *Document) Borders(e *Engine, out *port.Cells) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	// AND A FIFTH SIDE, the COLUMN RULE (D1012): `column-rule-*` are a border
	// side's three longhands under another prefix, read the same way.
	sides := []string{"border-top", "border-right", "border-bottom", "border-left",
		"column-rule"}
	port.CellsDrop(out, 0)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		for _, side := range sides {
			width, style := int32(0), border.BdNone()
			space, word := dlbuild.BgNone(), int32(0)
			if el >= 0 && !d.hidden(el) {
				style = borderStyle(d.Value(el, side+"-style"))
				width = d.lineWidth(el, side)
				if w, ok := d.colourOf(el, side+"-color"); ok {
					space, word = displaylist.DlSrgb(), w
				}
			}
			port.CellsPush(out, width)
			port.CellsPush(out, style)
			port.CellsPush(out, space)
			port.CellsPush(out, word)
		}
	}
	return n
}

// Radii fills `nome.dlbuild`'s radii arena (D924): sixteen cells a box, the
// four `border-*-radius` longhands in `border-radius`'s clockwise order, each
// as a horizontal and a vertical radius, each as `nome.radius`'s kind and value
// -- a length in LayoutUnits, or a percentage in hundredths of the border box
// side it refers to, which `rd-used` resolves when the box has a size. A
// longhand with one value is a circle's: §4.1 `if the second length is
// omitted it is equal to the first`.
func (d *Document) Radii(e *Engine, out *port.Cells) int32 {
	d.BoxTree(e)
	n := boxtree.BxCount(d.boxes)
	corners := []string{"top-left", "top-right", "bottom-right", "bottom-left"}
	port.CellsDrop(out, 0)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		for _, c := range corners {
			var vals []string
			if el >= 0 && !d.hidden(el) {
				vals = strings.Fields(d.Value(el, "border-"+c+"-radius"))
			}
			if len(vals) == 1 {
				vals = append(vals, vals[0])
			}
			for k := 0; k < 2; k++ {
				kind, value := radius.RdLength(), int32(0)
				if len(vals) == 2 {
					prop := "border-" + c + "-radius"
					if strings.HasSuffix(vals[k], "%") {
						if f, err := strconv.ParseFloat(strings.TrimSuffix(vals[k], "%"), 64); err == nil && f > 0 {
							kind, value = radius.RdPercent(), int32(math.Round(f*100))
						}
					} else if v := d.lengthIn(el, prop, vals[k]); v > 0 {
						value = v
					}
				}
				port.CellsPush(out, kind)
				port.CellsPush(out, value)
			}
		}
	}
	return n
}

// borderWidth is the COMPUTED `border-<side>-width` in LayoutUnits (D920), which
// layout and paint both read: css-backgrounds-3 §3.2's `thin`, `medium` and
// `thick` are 1px, 3px and 5px, and §3.1 makes it nought when the side's style
// is `none` or `hidden` -- `bd-computed-width`. Until D920 the keywords read as
// nought, so `border: solid` in its initial `medium` painted nothing, and layout
// kept the width of a side whose style was `none`.
func (d *Document) borderWidth(el int32, side string) int32 {
	return d.lineWidth(el, "border-"+side)
}

// lineWidth is `<prefix>-width` computed against `<prefix>-style`: a border
// side's (`border-top`) or a column rule's (`column-rule`, D1012), whose
// `<line-width>` keywords and §3.1 nought are the same.
func (d *Document) lineWidth(el int32, prefix string) int32 {
	prop := prefix + "-width"
	v := strings.TrimSpace(d.Value(el, prop))
	switch v {
	case "thin":
		v = "1px"
	case "medium":
		v = "3px"
	case "thick":
		v = "5px"
	}
	return border.BdComputedWidth(borderStyle(d.Value(el, prefix+"-style")),
		d.lengthIn(el, prop, v))
}

// borderStyle is one `border-*-style` keyword as `nome.border`'s code. ANYTHING
// UNRECOGNISED IS `none`, which is the initial value and the safe direction: a
// keyword this does not know must not paint.
func borderStyle(text string) int32 {
	switch strings.TrimSpace(text) {
	case "hidden":
		return border.BdHidden()
	case "dotted":
		return border.BdDotted()
	case "dashed":
		return border.BdDashed()
	case "solid":
		return border.BdSolid()
	case "double":
		return border.BdDouble()
	case "groove":
		return border.BdGroove()
	case "ridge":
		return border.BdRidge()
	case "inset":
		return border.BdInset()
	case "outset":
		return border.BdOutset()
	}
	return border.BdNone()
}

// colourOf is one computed colour as `0xAARRGGBB`, and whether there is one to
// paint.
//
// `currentcolor` IS RESOLVED, and it has to be: it is the INITIAL value of
// `border-*-color`, so a border that reported no colour for it would be a border
// that almost never painted. The lookup is the element's own `color`, once -- a
// `color` that computed to `currentcolor` again would be a cascade that had not
// resolved it, and one step is the whole of what css-color-3 asks for.
func (d *Document) colourOf(el int32, property string) (int32, bool) {
	if strings.TrimSpace(d.Value(el, property)) != "" {
		if k := d.colourKind(el, property); k == cssvalues.CkCurrent() {
			return d.colourWord(el, "color")
		}
	}
	return d.colourWord(el, property)
}

// colourKind is what `parse-color` makes of one property's value, and nothing
// more. A DOOR OF ITS OWN so that `colourOf` asks the question once rather than
// parsing to find out whether to parse something else.
func (d *Document) colourKind(el int32, property string) int32 {
	t := strings.TrimSpace(d.Value(el, property))
	if t == "" {
		return cssvalues.CkNone()
	}
	b := []byte(t)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	out := port.NewCells()
	prog, ops, stack, ctx := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	return cssvalues.ParseColor(out, prog, ops, stack, ctx, b, toks)
}

// colourWord is one property's value as a word, with no `currentcolor` step.
func (d *Document) colourWord(el int32, property string) (int32, bool) {
	t := strings.TrimSpace(d.Value(el, property))
	if t == "" {
		return 0, false
	}
	b := []byte(t)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	out := port.NewCells()
	prog, ops, stack, ctx := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	if cssvalues.ParseColor(out, prog, ops, stack, ctx, b, toks) !=
		cssvalues.CkRgba() {
		return 0, false
	}
	if port.CellsLen(out) < 4 {
		return 0, false
	}
	r := port.CellsAt(out, 0)
	g := port.CellsAt(out, 1)
	bl := port.CellsAt(out, 2)
	// ALPHA ARRIVES AT `alpha-one` AND LEAVES AS A BYTE, which is a narrowing
	// this has to do somewhere: the display list's word is four bytes and the
	// parser's alpha is a fixed-point fraction, so the scale is named here
	// rather than assumed equal.
	a := port.CellsAt(out, 3) * 255 / cssvalues.AlphaOne()
	if a <= 0 {
		return 0, false
	}
	if a > 255 {
		a = 255
	}
	return a<<24 | r<<16 | g<<8 | bl, true
}

// BoxCount is how many boxes the tree has.
func (d *Document) BoxCount(e *Engine) int32 {
	d.BoxTree(e)
	return boxtree.BxCount(d.boxes)
}

// BoxAt is one field of one box -- `boxtree.Bf*` names them. A box's children
// are a CONTIGUOUS RUN in the kid arena, which is what `BfFirst` and `BfCount`
// address, so an embedder walks the tree without the arena being a tree.
func (d *Document) BoxAt(e *Engine, box, field int32) int32 {
	d.BoxTree(e)
	return boxtree.BxAt(d.boxes, box, field)
}

// BoxKid is the `i`th child of a box, by its position in that run.
func (d *Document) BoxKid(e *Engine, box, i int32) int32 {
	d.BoxTree(e)
	return port.CellsAt(d.boxKids,
		boxtree.BxAt(d.boxes, box, boxtree.BfFirst())+i)
}

func (d *Document) Generated(e *Engine) *port.Cells {
	if d.pgen != nil {
		return d.pgen
	}
	pgen := port.NewCells()
	els := d.Elements()
	max := int32(0)
	for _, el := range els {
		if el > max {
			max = el
		}
	}
	// ONE ROW PER NODE UP TO THE LAST ELEMENT, and `ot-none` in every cell --
	// which is what a node past the end reads, so a row nobody filled is a
	// node with no generated content rather than a node with an empty box.
	for i := int32(0); i <= max; i++ {
		for f := int32(0); f < boxtree.PgStride(); f++ {
			port.CellsPush(pgen, display.OtNone())
		}
	}
	for _, el := range els {
		// THE ELEMENT'S OWN CONTENT FIRST, although its slot is the third
		// (D780): `contents` may be used once per element and the order the
		// section gives is element, `::before`, `::after`, so whether a
		// pseudo-element MAY claim the descendants is an answer both of them
		// need before either is asked. The slots are written in whatever order
		// the answers arrive; only the ASKING is ordered.
		free := !d.generateSelf(e, pgen, el)
		if d.generate(e, pgen, el, boxtree.PgBefore(), "before", free) {
			free = false
		}
		d.generate(e, pgen, el, boxtree.PgAfter(), "after", free)
		// AND THE MARKER, whose content is the FIRST of §3.2's four ordered
		// conditions. The other three want a marker image and a counter
		// style, which the driver answers from `list-style-type` -- so what
		// this fills is the condition a cascade alone can settle.
		d.generateMarker(e, pgen, el)
	}
	d.pgen = pgen
	return pgen
}

// generateSelf is an element's own `content`, which is one of three answers:
// its descendants, nothing at all, or the characters it names.
// AND IT ANSWERS WHETHER THE ELEMENT KEPT ITS DESCENDANTS, which is what a
// pseudo-element has to know before it may claim them: `contents` may be used
// once per element, and the element is first in the order css-content-3 §2
// gives (D780).
func (d *Document) generateSelf(e *Engine, pgen *port.Cells, el int32) bool {
	// AND NOTHING DECLARED IS `normal` AND NOT THE EMPTY STRING, which is why
	// there is no guard for one: `Value` answers the INITIAL value when nothing
	// declared the property, and `content`'s initial value is `normal` -- so a
	// branch for "" was a branch no document could reach, and a mutation
	// turning its answer around left every gate green (D780).
	text := strings.TrimSpace(d.Value(el, "content"))
	tb := []byte(text)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, tb)
	n := port.CellsLen(toks)
	base := el*boxtree.PgStride() + boxtree.PgSelf()*boxtree.PgSize()
	switch contentlist.ClValue(tb, toks, 0, n) {
	case contentlist.ClNone():
		port.CellsSet(pgen, base, boxtree.PgEmpty())
		return false
	case contentlist.ClList():
		// AND `contents` IS THE DESCENDANTS, which is `pg-keeps` and not a
		// text box with no characters in it: css-content-3 gives an element's
		// own `content` three answers and `contents` is the one that means
		// `what it already had`. A list holding it is the default said out
		// loud -- and a list holding it BESIDE something else is the open
		// question this section marks `Issue`, so the descendants win and the
		// leaf says so.
		if holdsContents(tb, toks, n) {
			return true
		}
		// AND THE PSEUDO IS 0, BECAUSE THIS IS THE ELEMENT'S OWN
		// `content` (D736) and not a pseudo-element's -- the third slot
		// is the element itself, so the image it names is filed under
		// the element's key like every other value of its own.
		node := d.contentNode(tb, toks, n, el, contentRow(), 0)
		port.CellsSet(pgen, base, boxtree.PgText())
		port.CellsSet(pgen, base+2, node+1)
		return false
	}
	// `normal` ON AN ELEMENT IS `contents`, which is the default and is zero:
	// nothing to write, and a caller that wrote it anyway would be saying the
	// same thing twice.
	return true
}

// generateMarker is the `::marker`'s own `content`, which is §3.2's first
// condition -- and the only one of the four a cascade can settle on its own.
//
// THE FILL IS `mk-fill`'s ANSWER AND NOT A GUESS: whether the element is a
// list item is the question before all four (§3.1), and the other two inputs --
// a marker image and the counter style -- are the caller's other answers. What
// this adds is `own-content`, which nothing could ask before D773.
func (d *Document) generateMarker(e *Engine, pgen *port.Cells, el int32) {
	base := el*boxtree.PgStride() + boxtree.PgMarker()*boxtree.PgSize()
	text := strings.TrimSpace(d.PseudoWinner(e, el, "marker", "content"))
	tb := []byte(text)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, tb)
	n := port.CellsLen(toks)
	kind := contentlist.ClNormal()
	if text != "" {
		kind = contentlist.ClValue(tb, toks, 0, n)
	}
	if kind == contentlist.ClList() {
		node := d.contentNode(tb, toks, n, el, contentRow(),
			selectors.PsMarker())
		// PLUS ONE, and `mk-content` is zero -- so an empty arena reads as
		// `mk-unsaid` and a caller that says this says something.
		port.CellsSet(pgen, base, marker.MkContent()+1)
		port.CellsSet(pgen, base+2, node+1)
		return
	}
	// AND §3.2'S SECOND CONDITION IS THE MARKER IMAGE (D778), which is reached
	// only when the first is false -- `the first of these conditions that is
	// true`, and a `content` list on the ::marker is the first.
	//
	// `none` IS NOT `normal` AND STOPS HERE. `content: none` on a ::marker is
	// still condition ONE -- its content is `not normal` -- and what it means
	// is a marker box with no contents, which is a different answer from every
	// one of the other three. Nothing is written, so the fill stays `mk-unsaid`
	// and the box is the one a list item has always had; the leaf that settles
	// it is P3.19's, and falling through to the image here would settle it
	// wrongly and silently.
	if kind != contentlist.ClNormal() {
		return
	}
	// THE ::marker'S OWN `list-style-image`, WHICH IS THE ELEMENT'S. §3.3 asks
	// about `the element`, and the ::marker INHERITS the property (D776) -- so
	// the two are the same value unless the ::marker declared one of its own,
	// and then that is the picture the marker box is drawing. `imageOfRow`
	// falls back to the element's key, which is where the resolve phase filed
	// an inherited value.
	node := d.imageNode(el, propname.RowListStyleImage(), selectors.PsMarker(),
		0)
	if node < 0 {
		// AND §3.2'S THIRD CONDITION IS THE MARKER STRING (D862), reached
		// when there is no image: `list-style-type` names a counter style or
		// is a `<string>`.
		d.markerString(pgen, el, base)
		return
	}
	port.CellsSet(pgen, base, marker.MkImage()+1)
	port.CellsSet(pgen, base+2, node+1)
	// AND THE SPACE IS A SECOND NODE (D749), which is §3.2's own `followed by
	// a text run consisting of a single space (U+0020 SPACE)` -- the part most
	// implementations forget until a test notices the image and the text
	// touching. `mk-space-cp` is the code point, so the character is kin's and
	// not a literal typed here.
	//
	// AND IT IS CHAINED TO THE IMAGE (D779), which is the same list every other
	// slot holds: `content: "a" url(x) "b"` made the arena's cell name the first
	// of a chain, and the marker's two parts had a cell of their own until it
	// did.
	at := port.CellsLen(d.Text)
	port.CellsPush(d.Text, marker.MkSpaceCp())
	space := dom.NewNode(d.Nodes, dom.NkText(), at, port.CellsLen(d.Text)-at)
	dom.NodePut(d.Nodes, node, dom.NfNext(), space)
}

// textAlign is `text-align` as `pa-line-offset`'s logical code, with `left`
// and `right` resolved against the element's direction -- a CSS keyword is
// the host's to spell (D518) -- and whether the direction is right to left.
func (d *Document) textAlign(el int32) (int32, int32) {
	rtl := int32(0)
	if strings.TrimSpace(d.Value(el, "direction")) == "rtl" {
		rtl = 1
	}
	switch strings.TrimSpace(d.Value(el, "text-align")) {
	case "end":
		return lines.LnEnd(), rtl
	case "center":
		return lines.LnCenter(), rtl
	case "justify":
		return lines.LnJustify(), rtl
	case "left":
		if rtl == 1 {
			return lines.LnEnd(), rtl
		}
	case "right":
		if rtl == 0 {
			return lines.LnEnd(), rtl
		}
	}
	return lines.LnStart(), rtl
}

// whiteSpace is `white-space` as `pa-ws-mode`'s code, read from its two
// longhands: the cascade expands the shorthand into them (D869), so `pre` is
// `white-space-collapse: preserve` and `text-wrap-mode: nowrap` by the time it
// is asked.
func (d *Document) whiteSpace(el int32) int32 {
	collapse := int32(0)
	switch strings.TrimSpace(d.Value(el, "white-space-collapse")) {
	case "preserve":
		collapse = 1
	case "preserve-breaks":
		collapse = 2
	case "break-spaces":
		collapse = 3
	}
	wrap := int32(0)
	if strings.TrimSpace(d.Value(el, "text-wrap-mode")) == "nowrap" {
		wrap = 1
	}
	return para.PaWsMode(collapse, wrap)
}

// markerString is css-lists-3 §3.2's third condition (D862): `list-style-type`
// as the marker's text. A `<string>` is itself, with neither affix; a counter
// style is `cs-marker`'s representation of this item's `list-item` counter
// value, with the style's suffix; a style nome does not have is `decimal`,
// which §3.4 says in as many words. `none` writes nothing, which leaves the
// fill unsaid.
func (d *Document) markerString(pgen *port.Cells, el, base int32) {
	text := strings.TrimSpace(d.Value(el, "list-style-type"))
	if text == "" || text == "none" {
		return
	}
	tb := []byte(text)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, tb)
	n := port.CellsLen(toks)
	if n > 0 && port.CellsAt(toks, 0) == csstokens.CtString() {
		node := d.contentNode(tb, toks, n, el, contentRow(), selectors.PsMarker())
		if node < 0 {
			return
		}
		port.CellsSet(pgen, base, marker.MkString()+1)
		port.CellsSet(pgen, base+2, node+1)
		return
	}
	name := port.NewCells()
	for _, r := range text {
		port.CellsPush(name, int32(r))
	}
	row := counterstyle.CsPredefined(name, 0, port.CellsLen(name))
	if row < 0 {
		row = 0
	}
	if d.csSymbols == nil {
		d.csSymbols = port.NewCells()
	}
	out := port.NewCells()
	rtl := int32(0)
	if strings.TrimSpace(d.Value(el, "direction")) == "rtl" {
		rtl = 1
	}
	// AND ITS WRITING MODE, which a disclosure triangle points by (D873).
	mode := wmCode(d.Value(el, "writing-mode"))
	counterstyle.CsMarker(row, d.listItemValue(el), mode, rtl, out, d.csSymbols,
		port.NewCells(), port.NewCells())
	at := port.CellsLen(d.Text)
	for i := int32(0); i < port.CellsLen(out); i++ {
		port.CellsPush(d.Text, port.CellsAt(out, i))
	}
	node := dom.NewNode(d.Nodes, dom.NkText(), at, port.CellsLen(d.Text)-at)
	port.CellsSet(pgen, base, marker.MkString()+1)
	port.CellsSet(pgen, base+2, node+1)
}

// listItemValue is an element's `list-item` counter value, css-lists-3 §4:
// every element's row in TREE ORDER -- its parent, its preceding sibling, whether
// it generates a box, what its three counter properties say about `list-item`,
// and whether it is a list item -- resolved once by `ct-resolve` (D862).
func (d *Document) listItemValue(el int32) int32 {
	if d.liValues == nil {
		d.liValues = map[int32]int32{}
		els := d.Elements()
		row := map[int32]int32{}
		for i, e := range els {
			row[e] = int32(i)
		}
		tree := port.NewCells()
		read := func(e int32, prop string, dflt int32) (int32, int32) {
			v := strings.TrimSpace(d.Value(e, prop))
			if v == "" || v == "none" {
				return 0, dflt
			}
			vb := []byte(v)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, vb)
			// `counter-reset` ANSWERS ITS KIND, which also says whether the
			// counter is reversed and whether it has a start (D871).
			has := counters.CtNamesListItem(vb, toks)
			if prop == "counter-reset" {
				has = counters.CtResetKind(vb, toks)
			}
			return has, counters.CtListItemAmount(vb, toks, dflt)
		}
		for _, e := range els {
			parent := int32(-1)
			for p := dom.NodeAt(d.Nodes, e, dom.NfParent()); p >= 0; p = dom.NodeAt(d.Nodes, p, dom.NfParent()) {
				if r, ok := row[p]; ok {
					parent = r
					break
				}
			}
			prev := int32(-1)
			for s := dom.NodeAt(d.Nodes, e, dom.NfPrev()); s >= 0; s = dom.NodeAt(d.Nodes, s, dom.NfPrev()) {
				if r, ok := row[s]; ok {
					prev = r
					break
				}
			}
			disp := strings.TrimSpace(d.Value(e, "display"))
			boxed := int32(1)
			if disp == "none" {
				boxed = 0
			}
			li := int32(0)
			if strings.Contains(disp, "list-item") {
				li = 1
			}
			hr, rv := read(e, "counter-reset", 0)
			hi, iv := read(e, "counter-increment", 1)
			hs, sv := read(e, "counter-set", 0)
			counters.CtPushRow(tree, parent, prev, boxed, hr, rv, hi, iv, hs, sv, li)
		}
		sets, index := port.NewCells(), port.NewCells()
		counters.CtResolve(tree, counters.CtImplicit(), sets, index)
		for e, r := range row {
			d.liValues[e] = counters.CtValue(index, sets, r)
		}
	}
	return d.liValues[el]
}

// contentNode is a content list resolved into NODES, and answers the FIRST of
// them -- the rest follow it by `nf-next`, which is the chain `pgen`'s cell
// names (D779).
//
// ONE NODE PER RUN OF STRINGS AND ONE PER IMAGE. css-content-3 puts
// `content: "a" "b"` in one text run, so consecutive strings are concatenated
// into one text node -- and an item that is not a string BREAKS the run, which
// is what makes `content: "a" url(x) "b"` three nodes and three boxes. An image
// item is an ELEMENT node (D737: a replaced box is not text, and replacedness is
// a fact about a node that `disp` carries).
//
// AND AN ITEM THIS BUILD CANNOT RESOLVE CONTRIBUTES NOTHING AND BREAKS NOTHING,
// which is the rule every other unresolvable item already had: a counter is
// `nome.counters`', a quote is `nome.quotes`', an `attr()` is the DOM's -- and
// an image the resolve phase did not reach is not an image item at all (§3.3's
// rule read generally). It does not close the run either, so
// `content: "a" url(gone.png) "b"` is ONE text node holding `ab` -- which is
// what is left when the thing between them contributes nothing, and is the same
// answer as `content: "a" "b"`.
//
// AND THE IMAGE INDEX IS THE RESOLVE PHASE'S, not the item's. The store is
// keyed by WHICH IMAGE the value names, and the walk that filled it counted
// url-bearing images -- `url()` and `image-set()` -- so a gradient item is an
// image item with no key, and counting items here would put the second picture
// of `content: url(a.png) url(b.png)` under the wrong one.
func (d *Document) contentNode(tb []byte, toks *port.Cells, n int32,
	el, prop, pseudo int32) int32 {
	end := n
	if at := contentlist.ClAltAt(tb, toks, 0, n); at >= 0 {
		end = at
	}
	items := port.NewCells()
	contentlist.ClRead(tb, toks, 0, end, items)
	first, prev := int32(-1), int32(-1)
	link := func(node int32) {
		if first < 0 {
			first = node
		} else {
			dom.NodePut(d.Nodes, prev, dom.NfNext(), node)
		}
		prev = node
	}
	// THE TEXT NODE UNDER CONSTRUCTION, as a start in the text arena and -1
	// for none: the characters go on the end of the arena, so a run is open
	// until something that is not a string closes it.
	//
	// AND ITS END IS REMEMBERED AND NOT MEASURED AT THE CLOSE, because an image
	// node puts ITS OWN characters on the same arena -- the tag name `img` --
	// so a span taken as `len - start` at the close read the run as `aimg`.
	// The arena is shared by design (D735); what is not shared is where each
	// node's characters end.
	open, openEnd := int32(-1), int32(0)
	flush := func() {
		if open < 0 {
			return
		}
		link(dom.NewNode(d.Nodes, dom.NkText(), open, openEnd-open))
		open = -1
	}
	nth := int32(0)
	for i := int32(0); i < contentlist.ClCount(items); i++ {
		t := contentlist.ClToken(items, i)
		switch contentlist.ClKind(items, i) {
		case contentlist.CiString():
			if open < 0 {
				open = port.CellsLen(d.Text)
			}
			for _, r := range refText(tb, sheet.RefAt(tb, toks, t),
				sheet.RefSpan(tb, toks, t)) {
				port.CellsPush(d.Text, int32(r))
			}
			openEnd = port.CellsLen(d.Text)
		case contentlist.CiImage():
			if !urlBearing(tb, toks, t, end) {
				continue
			}
			if node := d.imageNode(el, prop, pseudo, nth); node >= 0 {
				flush()
				link(node)
			}
			nth++
		}
	}
	flush()
	return first
}

// urlBearing is whether an `<image>` written at this token NAMES A URL, which
// is the one question that decides whether the resolve phase gave it an index.
// A gradient does not, and neither does anything else with no `url()` and no
// `image-set()` in it -- so it is an image item the store has nothing for, and
// it must not consume a key some other item owns.
func urlBearing(tb []byte, toks *port.Cells, t, end int32) bool {
	if imageset.IsAt(tb, toks, t) == 1 {
		return true
	}
	return sheet.UrlHere(tb, toks, t, end) >= 0
}

// imageNode is an `<img>` ELEMENT node for an image a `content` value named,
// or -1 where the resolve phase did not reach one.
//
// AN ELEMENT NODE AND NOT A TEXT ONE, which is D737's answer: a replaced box
// takes its own `display` from `disp`, and `Display` gives this node the row
// that says `inline flow-root` and replaced -- so the box tree has one branch
// and learns nothing about images.
//
// AND IT IS NAMED `img`, because the notation shows a box's NODE and a reader
// of `before[img[]]` should see what it is. Nothing appends it to the tree, so
// no selector can match it and no walk reaches it.
func (d *Document) imageNode(el, prop, pseudo, nth int32) int32 {
	if _, _, ok := d.imageOfRow(el, prop, nth, pseudo); !ok {
		return -1
	}
	at := port.CellsLen(d.Text)
	for _, r := range "img" {
		port.CellsPush(d.Text, int32(r))
	}
	node := dom.NewElement(d.Nodes, at, port.CellsLen(d.Text)-at, 0, 0)
	if d.pimg == nil {
		d.pimg = map[int32]bool{}
	}
	d.pimg[node] = true
	return node
}

// imageOfRow is `ImageIn` by property ROW rather than by name, which is what
// the generated-content pass has in hand -- and for one of the element's
// PSEUDO-ELEMENTS where `pseudo` is one of `selectors`' codes.
//
// THE PSEUDO-ELEMENT'S OWN ANSWER, THEN THE ELEMENT'S, which is D776's
// hand-over said in the image store: a pseudo-element inherits from its
// originating element, so `ul { list-style-image: url(x) }` is fetched once --
// under the element's key -- and every `::marker` that inherits it finds it
// there. The resolve phase files a pseudo key only for a declaration the
// pseudo-element MADE (`pseudoOwn`), which is why this is two lookups and not
// one, and why it is not four copies of one picture. D778.
//
// AND THE SECOND LOOKUP IS `propname.Inherits`' AND NOT EVERY PROPERTY'S,
// which is the same test `inheritedInto` makes and has to be: `content` DOES
// NOT INHERIT, so `div { content: url(pic.png) } div::after { content:
// url(gone.png) }` must leave the ::after with no image at all -- a fallback
// that took the element's would hand the ::after a picture the element's own
// content named and no cascade ever gave it.
func (d *Document) imageOfRow(el, prop, nth, pseudo int32) (int32, int32, bool) {
	im := d.cssImages[imgKey{el, prop, nth, pseudo}]
	if (im == nil || im.Kind == "") && pseudo != 0 &&
		propname.Inherits(prop) == 1 {
		im = d.cssImages[imgKey{el, prop, nth, 0}]
	}
	if im == nil || im.Kind == "" {
		return 0, 0, false
	}
	return im.Width, im.Height, true
}

// generate is one pseudo-element of one element: its content value read, its
// characters put in a node, and its row written.
//
// NOTHING DECLARED IS NO BOX, and so is `normal` -- css-content-3 §2 says
// `normal` computes to `none` on the `::before` and `::after` pseudo-elements,
// which is the whole reason an element with no rule for one has no box for it.
// A declaration of `none` is the same answer said out loud.
func (d *Document) generate(e *Engine, pgen *port.Cells, el, slot int32,
	name string, free bool) bool {
	text := d.PseudoWinner(e, el, name, "content")
	if strings.TrimSpace(text) == "" {
		return false
	}
	tb := []byte(text)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, tb)
	n := port.CellsLen(toks)
	if contentlist.ClValue(tb, toks, 0, n) != contentlist.ClList() {
		return false
	}
	// THE ITEMS THIS BUILD CAN RESOLVE ARE STRINGS, and the rest are other
	// modules' answers: a counter is `nome.counters`', a quote is
	// `nome.quotes`', an `attr()` is the DOM's, a `leader()` is
	// `nome.leader`'s, and an image is a resource the resolve phase fetches.
	// Each has a module and none has a caller here yet, so an item this does
	// not resolve CONTRIBUTES NOTHING rather than stopping the box: a value
	// that is half strings still generates the strings, which is what a
	// browser does with a counter it cannot number.
	node := d.contentNode(tb, toks, n, el, contentRow(), pseudoCode(name))
	// AND THE DISPLAY IS THE PSEUDO-ELEMENT'S OWN, with `inline` where nothing
	// said -- which is `display`'s initial value and what every case in
	// `test/boxtree` states for a generated box.
	outer, inner := display.OtInline(), display.ItFlow()
	if dv := strings.TrimSpace(d.PseudoWinner(e, el, name, "display")); dv != "" {
		vb := []byte(dv)
		dtoks := port.NewCells()
		csstokens.CssTokenize(dtoks, vb)
		out := port.NewCells()
		if display.DpParse(out, vb, dtoks, 0, port.CellsLen(dtoks)) == 1 {
			outer, inner = port.CellsAt(out, 0), port.CellsAt(out, 1)
		}
	}
	base := el*boxtree.PgStride() + slot*boxtree.PgSize()
	port.CellsSet(pgen, base, outer)
	port.CellsSet(pgen, base+1, inner)
	// AND `contents` IS THE ELEMENT'S DESCENDANTS, WHICH IS -1 (D780). The box
	// this pseudo-element generates holds the children the element would have
	// had, which is what css-content-3 §2's own example does:
	// `foo { content: none } foo::after { content: contents }`.
	//
	// AND ONLY IF THEY ARE STILL FREE, which is the section's `once per
	// element`: the order is element, `::before`, `::after`, so the element's
	// own `content` has already been asked and a `::before` that claimed them
	// has too. `free` is that answer, and a pseudo-element that may not have
	// them treats the item the way it treats a counter -- as an item this build
	// cannot resolve, which contributes nothing and stops nothing.
	if free && holdsContents(tb, toks, n) {
		port.CellsSet(pgen, base+2, -1)
		return true
	}
	// PLUS ONE, because 0 is a real node and an empty arena has to read as
	// nothing -- `pg-text-node`'s own arithmetic.
	port.CellsSet(pgen, base+2, node+1)
	return false
}

// holdsContents is whether a content list names `contents` at all.
//
// THE ITEM AND NOT THE WHOLE VALUE, because `contents` is one alternative of a
// `<content-list>` and may be written beside others -- and css-content-3 marks
// what that means as an open question (`Issue`). nome's answer is the same one
// D736 gave for an element: the DESCENDANTS WIN and the rest of the list is
// dropped, because the descendants are a subtree and the other items are
// characters, and a box holding both has no order the section states.
func holdsContents(tb []byte, toks *port.Cells, n int32) bool {
	items := port.NewCells()
	contentlist.ClRead(tb, toks, 0, n, items)
	for i := int32(0); i < contentlist.ClCount(items); i++ {
		if contentlist.ClKind(items, i) == contentlist.CiContents() {
			return true
		}
	}
	return false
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
	return d.sheetAt(computed.SvAt(style, r, computed.VfSheet())).
		declText(computed.SvAt(style, r, computed.VfDecl()))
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

func (d *Document) wideOf(which, decl int32) int32 {
	s := d.sheetAt(which)
	return values.DeclWide(s.Src, s.Toks,
		sheet.DeclAt(s.Decls, decl, sheet.DfValue()),
		sheet.DeclAt(s.Decls, decl, sheet.DfValueEnd()),
		sheet.DeclAt(s.Decls, decl, sheet.DfProp()))
}

// Value is the computed value of a property on an element, as CSS text -- or
// the property's initial value when nothing declared it.
//
// A STRING, because a computed value is not one thing: a length is a number,
// a colour is four, a keyword is itself. Answering the value as text is what
// every stage before layout actually wants, and turning it into a number is
// `cssvalues`' job with a context the caller has.
//
// WITH `var()` GONE, which is what makes it a COMPUTED value rather than a
// declared one. It had been answering the declaration's text, so
// `width: var(--w)` came back as `var(--w)` -- the one thing a caller cannot
// use. `ResolverFor` is the substitution and everything that hangs off it:
// the fallback, the cycle, the re-check against the property's grammar, the
// registered syntax, and `unset` for a declaration invalid at computed-value
// time.
//
// AND NO LENGTH COERCION, for the reason `bb computed` gives: a registered
// `<length>` computes to an ABSOLUTE length, which wants a font-size chain
// this layer does not build. A caller with a context resolves the text it
// gets; one without would have got `var(--w)`.
func (d *Document) Value(el int32, property string) string {
	row := d.propRow(property)
	if row == noRow {
		return ""
	}
	v := d.resolver()(el, row, 0)
	if !v.Initial {
		return v.Text
	}
	if custom.CpIsCustom(row) == 1 {
		return ""
	}
	return initialText(row)
}

// resolver is the substitution bound to this document's arenas.
//
// BUILT PER CALL rather than kept, because it closes over the style arena and
// the arena is rebuilt whenever the cascade runs. A kept one would answer
// against a document that no longer exists, which is the kind of staleness
// nothing would notice.
func (d *Document) resolver() func(el, row int32, depth int) Resolved {
	return ResolverFor(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext,
		func(which, decl int32) string {
			return d.sheetAt(which).declText(decl)
		}, nil)
}

// floatShapes is `nome.exclusion`'s `shapes` arena (D1031): one record per
// floated box whose `shape-outside` is not `none`, read by `ex-parse-outside`
// from the computed value's tokens in the element's own length context, with
// its `shape-margin` in LayoutUnits. A percentage `shape-margin` keeps only
// its length part (parked: it is of the containing block's inline size). A
// value the parser does not read writes nothing, and the float wraps its
// margin box as one with `none` does.
func (d *Document) floatShapes(model *port.Cells) *port.Cells {
	out := port.NewCells()
	n := boxtree.BxCount(d.boxes)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el < 0 || blocklayout.BmAt(model, b, blocklayout.BmFloat()) == 0 {
			continue
		}
		v := strings.TrimSpace(d.Value(el, "shape-outside"))
		if v == "" || v == "none" {
			continue
		}
		margin := int32(0)
		if mv := strings.TrimSpace(d.Value(el, "shape-margin")); strings.Contains(mv, "%") {
			if _, add, ok := d.lengthSplit(el, "shape-margin", mv); ok {
				margin = add
			}
		} else {
			margin = d.lengthIn(el, "shape-margin", mv)
		}
		src := []byte(v)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, src)
		ctx := port.NewCells()
		cssvalues.CtxFill(ctx, d.fontSizeOf(d.writerOf(el, "shape-outside")),
			d.cfg.RootFontSize, 0, 0, 0, 0, d.cfg.ViewportWidth,
			d.cfg.ViewportHeight, 0)
		exclusion.ExParseOutside(out, port.NewCells(), port.NewCells(),
			port.NewCells(), ctx, src, toks, b, margin)
	}
	return out
}

// lineMetrics is `nome.linebox`'s arena, one seven-cell row per box (D896):
// the ascent and descent of the box's own face (D898) scaled to its `font-size`, its
// used `line-height` -- the content area for `normal`, which this measures no
// better -- and `baseline` alignment hanging from the strut. A text box answers
// for its parent element, and a box with no element gets nought throughout,
// which contributes nothing to a line's maximum.
func (d *Document) lineMetrics(n int32, fs *faceSet, model *port.Cells) *port.Cells {
	out := port.NewCells()
	// EACH BOX'S CHAIN PARENT (D935), which the line join hangs its row from.
	parents := port.NewCells()
	para.PaMetricParents(d.boxes, d.boxKids, d.Nodes, parents)
	// AND EACH BOX'S ANCESTOR ELEMENT, for a box with none of its own: `pa-
	// line-boxes` reads row `box` as the STRUT -- "the paragraph box's own
	// metrics", §10.8 -- so an anonymous block's row answering nought
	// throughout (found in D1005) silently dropped its line-height and
	// baseline rather than taking the enclosing element's, which is what an
	// inherited property on a box with no style of its own must do.
	boxParent := boxParents(d.boxes, d.boxKids)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el < 0 {
			el = ancestorEl(d.boxes, boxParent, b)
		}
		if el >= 0 && dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkText() {
			el = dom.NodeAt(d.Nodes, el, dom.NfParent())
		}
		var face []byte
		upem := int32(0)
		if el >= 0 && d.FaceCount() > 0 {
			f := d.faceOf(fs, el)
			face = d.FaceBytes(int(f))
			_, upem, _ = d.FaceAt(int(f))
		}
		asc, desc, lh, xh := int32(0), int32(0), int32(0), int32(0)
		align, shift := linebox.LbBaseline(), int32(0)
		if el >= 0 && face != nil && upem > 0 {
			size := d.fontSizeOf(el)
			if size > 0 {
				asc = lu.LuScale(metrics.HheaAscender(face), size, upem)
				desc = lu.LuScale(-metrics.HheaDescender(face), size, upem)
				// THE X-HEIGHT, which `middle` centres on (D900): the font's
				// `sxHeight`, or half an em where it has none -- CSS Values 4's
				// fallback, which `metrics/x-height` leaves to the caller.
				xh = size / 2
				if x := metrics.XHeight(face); x > 0 {
					xh = lu.LuScale(x, size, upem)
				}
			}
			lh = d.lineHeightOf(el)
			if lh <= 0 {
				lh = asc + desc
			}
			align, shift = d.verticalAlign(el, size, lh)
			// AND THE FONT'S OWN SCRIPT OFFSETS (D934), where it has them.
			if align == linebox.LbSub() {
				shift = linebox.LbScriptShiftFont(align, size, metrics.SubscriptYOffset(face), upem)
			} else if align == linebox.LbSuper() {
				shift = linebox.LbScriptShiftFont(align, size, metrics.SuperscriptYOffset(face), upem)
			}
		}
		// AN ATOMIC INLINE WITH A SIZE IS ITS MARGIN BOX (D927): D700's
		// conversion, `lb-atomic-*`, which no host ran. A replaced element has
		// no baseline, so §10.8.1 puts its bottom margin edge on the line's and
		// the whole box above it; its `line-height` row is its own height,
		// which is what makes its leading nought.
		// NOT A FLOAT'S (P3.13 inline floats S3): its placeholder sits on
		// the line with no advance and must not make it a picture's height
		// tall, so its row keeps its font's -- the strut of its own lines.
		if el >= 0 && para.PaAtomicBox(d.boxes, b) == 1 &&
			blocklayout.BmAt(model, b, blocklayout.BmFloat()) == 0 {
			if _, _, ok := d.ImageOf(el); ok {
				if bs := blocklayout.BmAt(model, b, blocklayout.BmBlockSize()); sizing.SzIsAuto(bs) == 0 {
					hgt := bs + blocklayout.BmAt(model, b, blocklayout.BmEdgesBlockStart()) +
						blocklayout.BmAt(model, b, blocklayout.BmEdgesBlockEnd()) +
						blocklayout.BmAt(model, b, blocklayout.BmMarginBlockStart()) +
						blocklayout.BmAt(model, b, blocklayout.BmMarginBlockEnd())
					asc = linebox.LbAtomicAscent(hgt, 0, 0, 1)
					desc = linebox.LbAtomicDescent(hgt, 0, 0, 1)
					lh = hgt
				}
			}
		}
		// AND CELL 5 IS THE BOX'S CHAIN PARENT (D935), the inline box it is
		// aligned against -- so a `super` inside a `super` is raised twice.
		for _, v := range []int32{asc, desc, lh, align, shift, para.PaMetricParent(parents, b), xh} {
			port.CellsPush(out, v)
		}
	}
	return out
}

// verticalAlign is an element's `vertical-align` as `nome.linebox`'s keyword and
// the shift two of them need (D900). `sub` and `super` shift by
// `lb-script-shift`; a length is itself and a percentage is of the element's own
// `line-height`, both `lb-length`. Anything else is `baseline`.
func (d *Document) verticalAlign(el, size, lh int32) (int32, int32) {
	v := strings.TrimSpace(d.Value(el, "vertical-align"))
	switch v {
	case "", "baseline":
		return linebox.LbBaseline(), 0
	case "sub":
		return linebox.LbSub(), linebox.LbScriptShift(linebox.LbSub(), size)
	case "super":
		return linebox.LbSuper(), linebox.LbScriptShift(linebox.LbSuper(), size)
	case "text-top":
		return linebox.LbTextTop(), 0
	case "text-bottom":
		return linebox.LbTextBottom(), 0
	case "middle":
		return linebox.LbMiddle(), 0
	case "top":
		return linebox.LbTop(), 0
	case "bottom":
		return linebox.LbBottom(), 0
	}
	if strings.HasSuffix(v, "%") {
		if p, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64); err == nil {
			return linebox.LbLength(), int32(float64(lh) * p / 100)
		}
		return linebox.LbBaseline(), 0
	}
	return linebox.LbLength(), d.lengthIn(el, "vertical-align", v)
}

// faceSet is the document's faces as `nome.fontpick` reads them (D898): one
// row of `faces` and one of `names` per `@font-face`, built by `fp-describe`
// from each face's descriptors, and the answer per element remembered for the
// one pass it is built for.
type faceSet struct {
	faces, names, text *port.Cells
	memo, weights      map[int32]int32
	drawing            map[[2]int32]int32
	// ranges is each face's `unicode-range` (D916), empty for every character.
	ranges []*port.Cells
}

func (d *Document) faceSet() *faceSet {
	fs := &faceSet{port.NewCells(), port.NewCells(), port.NewCells(),
		map[int32]int32{}, map[int32]int32{}, map[[2]int32]int32{}, nil}
	for _, f := range d.faces {
		b := []byte(f.Descr)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, b)
		fontpick.FpDescribe(b, toks, fs.faces, fs.names, fs.text,
			port.NewCells(), port.NewCells())
		r := port.NewCells()
		fontpick.FpRangeOf(b, toks, r)
		fs.ranges = append(fs.ranges, r)
	}
	return fs
}

// covers is whether face `j` can draw `cp` (D916): its `cmap` has a glyph for
// it and its `unicode-range` -- every character, where it wrote none -- takes
// it in. A face that lists a range is a face the document asked for ONLY there,
// which is how one family is split across files.
func (d *Document) covers(fs *faceSet, j, cp int32) bool {
	if int(j) >= len(fs.ranges) || cmap.GlyphFor(d.FaceBytes(int(j)), cp) <= 0 {
		return false
	}
	r := fs.ranges[j]
	return urange.UrCount(r) == 0 || urange.UrCovers(r, cp) == 1
}

// faceOf is the face an element's text is drawn in (D898): its computed
// `font-family`, `font-weight`, `font-style` and `font-stretch` through
// `fp-choose`, which answers face nought when nothing matches. No face has a
// `unicode-range` here, so every face covers every character and the answer is
// the element's rather than each character's.
func (d *Document) faceOf(fs *faceSet, el int32) int32 {
	if f, ok := fs.memo[el]; ok {
		return f
	}
	b := []byte(d.Value(el, "font-family") + ";" + d.Value(el, "font-weight") +
		";" + d.Value(el, "font-style") + ";" + d.Value(el, "font-stretch"))
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	f := fontpick.FpChoose(b, toks, fs.faces, fs.names, fs.text, port.NewCells(),
		port.NewCells(), 0, d.weightOf(fs, dom.NodeAt(d.Nodes, el, dom.NfParent())),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells())
	if f < 0 {
		f = 0
	}
	fs.memo[el] = f
	return f
}

// fontSizeOf is an element's COMPUTED `font-size` in LayoutUnits (D901), which
// every host had read through `lengthLu` -- whose context is the ROOT's, so
// `2em` was twice the root's size wherever it was written, and `smaller`,
// `larger` and the absolute keywords were not lengths at all and answered
// nought. So a `<sup>` (the user agent's `font-size: smaller`) drew at its
// paragraph's size.
//
// THE CHAIN `bb absolute` HAS GATED SINCE P2.17, walked by the host: a
// declaration is computed WHERE IT WAS WRITTEN (D209), so an inherited `2em` is
// its writer's answer and not doubled again; a keyword is `abs-font-size`
// against the parent's size; anything else is `abs-length` with the parent's
// size as both `em` and the percentage basis. No declaration anywhere is the
// initial `medium`, the configured root size.
func (d *Document) fontSizeOf(el int32) int32 {
	root := d.cfg.RootFontSize
	if el < 0 || dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
		return root
	}
	if v, ok := d.fsizes[el]; ok {
		return v
	}
	size := root
	if row := d.propRow("font-size"); row != noRow {
		r := d.resolver()(el, row, 0)
		switch {
		case r.Initial:
		case r.At >= 0 && r.At != el:
			size = d.fontSizeOf(r.At)
		default:
			base := d.fontSizeOf(dom.NodeAt(d.Nodes, el, dom.NfParent()))
			size = base
			b := []byte(strings.TrimSpace(r.Text))
			toks := port.NewCells()
			csstokens.CssTokenize(toks, b)
			n := port.CellsLen(toks)
			if px := cssvalues.AbsFontSize(b, toks, 0, n, base, root); px >= 0 {
				size = px
			} else {
				ctx := port.NewCells()
				cssvalues.CtxFill(ctx, base, root, 0, 0, 0, 0, d.cfg.ViewportWidth,
					d.cfg.ViewportHeight, 0)
				port.CellsSet(ctx, cssvalues.CxBasis(), base)
				port.CellsSet(ctx, cssvalues.CxBasisOk(), 1)
				stack := port.NewCells()
				if cssvalues.AbsLength(port.NewCells(), port.NewCells(), stack, ctx,
					b, toks, 0, n) == cssvalues.EvLength() {
					size = cssvalues.MathValue(stack)
				}
			}
		}
	}
	if d.fsizes == nil {
		d.fsizes = map[int32]int32{}
	}
	d.fsizes[el] = size
	return size
}

// writerOf is the element a property's winning declaration was written on --
// itself for anything it declares or does not inherit, an ancestor for an
// inherited one -- which is where a relative length in it resolves (D209).
func (d *Document) writerOf(el int32, prop string) int32 {
	if el < 0 {
		return el
	}
	row := d.propRow(prop)
	if row == noRow {
		return el
	}
	if r := d.resolver()(el, row, 0); !r.Initial && r.At >= 0 {
		return r.At
	}
	return el
}

// lengthIn is one of an element's lengths in LayoutUnits with `em` ITS WRITER'S
// font size (D902). `lengthLu` fills `em` from the configured root, which was
// right for a `@media` condition and wrong for every property on an element
// inside a larger font: a span's `letter-spacing: 1em` was the root's em. An
// inherited `1em` is its writer's, so a child in a larger font inherits the
// length and not the ratio -- the rule D901 applied to `font-size` itself.
func (d *Document) lengthIn(el int32, prop, text string) int32 {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0
	}
	ctx := port.NewCells()
	cssvalues.CtxFill(ctx, d.fontSizeOf(d.writerOf(el, prop)), d.cfg.RootFontSize,
		0, 0, 0, 0, d.cfg.ViewportWidth, d.cfg.ViewportHeight, 0)
	return d.lengthWith(ctx, t)
}

// lengthSplit is a length with a percentage in it as the percentage, in 64ths of
// one, and the length added to it -- `abs-length-split` in the element's own
// context (D906). Not ok for a value that is not linear in its basis.
func (d *Document) lengthSplit(el int32, prop, text string) (int32, int32, bool) {
	b := []byte(strings.TrimSpace(text))
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	ctx := port.NewCells()
	cssvalues.CtxFill(ctx, d.fontSizeOf(d.writerOf(el, prop)), d.cfg.RootFontSize,
		0, 0, 0, 0, d.cfg.ViewportWidth, d.cfg.ViewportHeight, 0)
	out := port.NewCells()
	if cssvalues.AbsLengthSplit(port.NewCells(), port.NewCells(), port.NewCells(),
		ctx, b, toks, 0, port.CellsLen(toks), out) != 1 {
		return 0, 0, false
	}
	return port.CellsAt(out, 0), port.CellsAt(out, 1), true
}

// lineHeightOf is an element's used `line-height` in LayoutUnits, or nought for
// `normal` (D902). A NUMBER IS INHERITED AS THE NUMBER and multiplies the
// element's OWN font size -- CSS 2.1 §10.8.1, and the reason `1.5` is the
// recommended spelling -- where a percentage or an `em` is a length computed
// at its writer. Until D902 a unitless value answered nought and the paragraph
// was not measured.
func (d *Document) lineHeightOf(el int32) int32 {
	t := strings.TrimSpace(d.Value(el, "line-height"))
	if t == "" || t == "normal" {
		return 0
	}
	if v, err := strconv.ParseFloat(t, 64); err == nil {
		return int32(math.Floor(v*float64(d.fontSizeOf(el)) + 0.5))
	}
	if strings.HasSuffix(t, "%") {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(t, "%"), 64); err == nil {
			return int32(math.Floor(v*float64(d.fontSizeOf(d.writerOf(el, "line-height")))/100 + 0.5))
		}
		return 0
	}
	return d.lengthIn(el, "line-height", t)
}

// faceDrawing is the face that draws character `cp` for element `el` when its
// own face cannot (D915): `fp-choose-drawing` over which faces' `cmap`s have the
// character. -1 when none does.
func (d *Document) faceDrawing(fs *faceSet, el, cp int32) int32 {
	key := [2]int32{el, cp}
	if f, ok := fs.drawing[key]; ok {
		return f
	}
	has := port.NewCells()
	for j := 0; j < d.FaceCount(); j++ {
		v := int32(0)
		if d.covers(fs, int32(j), cp) {
			v = 1
		}
		port.CellsPush(has, v)
	}
	b := []byte(d.Value(el, "font-family") + ";" + d.Value(el, "font-weight") +
		";" + d.Value(el, "font-style") + ";" + d.Value(el, "font-stretch"))
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	f := fontpick.FpChooseDrawing(b, toks, fs.faces, fs.names, fs.text, has, cp,
		d.weightOf(fs, dom.NodeAt(d.Nodes, el, dom.NfParent())), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells())
	fs.drawing[key] = f
	return f
}

// weightOf is an element's computed `font-weight` as a number (D898): the
// cascade hands `bolder` over as it was written -- the user agent sheet's for
// every `<b>` -- and Fonts 4 §2.2 makes it relative to the parent's, so the
// walk is up the tree and the answer down it. Above the root is 400.
func (d *Document) weightOf(fs *faceSet, el int32) int32 {
	if el < 0 || dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
		return 400 * fontmatch.FmOne()
	}
	if w, ok := fs.weights[el]; ok {
		return w
	}
	b := []byte(d.Value(el, "font-weight"))
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	w := fontpick.FpComputedWeight(b, toks, 0, port.CellsLen(toks),
		d.weightOf(fs, dom.NodeAt(d.Nodes, el, dom.NfParent())), port.NewCells(),
		port.NewCells())
	fs.weights[el] = w
	return w
}

// hyphensMode is an element's `hyphens` as `nome.lines`' mode; `manual` is the
// initial value (D894).
func (d *Document) hyphensMode(el int32) int32 {
	switch strings.TrimSpace(d.Value(el, "hyphens")) {
	case "none":
		return lines.LnHyNone()
	case "auto":
		return lines.LnHyAuto()
	}
	return lines.LnHyManual()
}

// englishAt is whether an element's language -- its nearest `lang` attribute --
// is English, the one language the checkout carries patterns for (D894).
func (d *Document) englishAt(el int32) bool {
	for e := el; e >= 0; e = dom.NodeAt(d.Nodes, e, dom.NfParent()) {
		if dom.NodeAt(d.Nodes, e, dom.NfKind()) != dom.NkElement() {
			continue
		}
		if d.HasAttr(e, "lang") {
			l := strings.ToLower(strings.TrimSpace(d.Attr(e, "lang")))
			return l == "en" || strings.HasPrefix(l, "en-")
		}
	}
	return false
}

// textTransform is an element's `text-transform` as `nome.casemap`'s mode: the
// three case keywords, and `none` for anything else -- `full-width` and
// `full-size-kana` are not implemented (D890).
func (d *Document) textTransform(el int32) int32 {
	// AND `full-width` AND `full-size-kana`, which combine with a case and are
	// bits above it (D910).
	mode := casemap.TtNone()
	for _, w := range strings.Fields(d.Value(el, "text-transform")) {
		switch w {
		case "uppercase":
			mode += casemap.TtUppercase()
		case "lowercase":
			mode += casemap.TtLowercase()
		case "capitalize":
			mode += casemap.TtCapitalize()
		case "full-width":
			mode += casemap.TtFullWidth()
		case "full-size-kana":
			mode += casemap.TtFullSizeKana()
		}
	}
	// AND THE LANGUAGE, for SpecialCasing's conditional rules (D911): the
	// nearest `lang`'s primary subtag, where a case is being changed at all.
	if mode%4 != 0 {
		switch d.langOf(el) {
		case "tr", "az":
			mode += casemap.TtLangTr()
		case "lt":
			mode += casemap.TtLangLt()
		}
	}
	return mode
}

// langOf is the primary language subtag of an element's nearest `lang`,
// lowercased, or "" where no ancestor says (D911).
func (d *Document) langOf(el int32) string {
	for e := el; e >= 0; e = dom.NodeAt(d.Nodes, e, dom.NfParent()) {
		if dom.NodeAt(d.Nodes, e, dom.NfKind()) != dom.NkElement() {
			continue
		}
		if d.HasAttr(e, "lang") {
			l := strings.ToLower(strings.TrimSpace(d.Attr(e, "lang")))
			if i := strings.IndexByte(l, '-'); i >= 0 {
				l = l[:i]
			}
			return l
		}
	}
	return ""
}

// pageGeometry is the page box and page area `@page` makes of a medium (D959),
// three rows of `pcx-geo-stride` into `geo`: the first page, a left page and a
// right page -- css-page-3 §4.2's three selectors that a page NUMBER decides.
//
// THE MEDIUM IS THE DEFAULT SHEET, which is what makes this a no-op for a
// document with no `@page`: §7.1's `auto` is `a size chosen by the UA`, and the
// UA's choice is the caller's `Inline` by `FirstRoom` (or `NextRoom` after the
// first page), with margins nought -- exactly the page every caller had before.
//
// A VERTICAL MEDIUM KEEPS THAT DEFAULT. Its inline size is the page's HEIGHT,
// and mapping a physical `size` onto it is a step of its own (parked).
func (d *Document) pageGeometry(m Medium, geo *port.Cells) {
	prog := round.RdProgression(m.Mode, m.Dir)
	for k := int32(0); k < 3; k++ {
		dh := m.NextRoom
		first, left, right := int32(0), int32(0), int32(0)
		switch k {
		case 0:
			dh, first = m.FirstRoom, 1
			right = round.RdPageRight(0, prog)
			left = 1 - right
		case 1:
			left = 1
		default:
			right = 1
		}
		row := port.NewCells()
		if wm.WmVertical(m.Mode) == 1 {
			for _, v := range []int32{m.Inline, dh, 0, 0, m.Inline, dh} {
				port.CellsPush(geo, v)
			}
			continue
		}
		cand := port.NewCells()
		for i, s := range d.sheets {
			from := cascade.CandCount(cand)
			pagectx.PcxCollect(cand, s.Rules, s.Decls, port.NewCells(), s.Owner,
				d.ords[s.Origin], s.Applies, s.Src, s.Toks, nil, 0, 0, first, 0,
				left, right, int32(i), s.Origin)
			pagectx.PcxOnlySize(cand, s.Decls, s.Src, s.Toks, from)
		}
		// THE WINNER'S TOKEN RANGE, in its own sheet's arenas.
		value := func(prop int32) (*Sheet, int32, int32, bool) {
			w := cascade.CcWinner(cand, prop)
			if w < 0 {
				return nil, 0, 0, false
			}
			s := d.sheets[cascade.CandAt(cand, w, cascade.CfSheet())]
			decl := cascade.CandAt(cand, w, cascade.CfDecl())
			return s, sheet.DeclAt(s.Decls, decl, sheet.DfValue()),
				sheet.DeclAt(s.Decls, decl, sheet.DfValueEnd()), true
		}
		size, kind := port.NewCells(), pagectx.PcxSizeInvalid()
		if s, from, to, ok := value(-1); ok {
			kind = pagectx.PcxSize(size, port.NewCells(), port.NewCells(),
				port.NewCells(), d.lengthContext(), s.Src, s.Toks, from, to)
		}
		pagectx.PcxPageBox(row, kind, size, m.Inline, dh)
		// A MARGIN'S PERCENTAGE IS OF ITS OWN AXIS (§3), so the context
		// carries the box's width for left and right and its height for top
		// and bottom.
		margin := func(name string, basis int32) int32 {
			s, from, to, ok := value(propname.PropertyRow([]byte(name), 0,
				int32(len(name))))
			if !ok {
				return 0
			}
			ctx := d.lengthContext()
			port.CellsSet(ctx, cssvalues.CxBasis(), basis)
			port.CellsSet(ctx, cssvalues.CxBasisOk(), 1)
			return pagectx.PcxUsed(port.NewCells(), port.NewCells(),
				port.NewCells(), ctx, s.Src, s.Toks, from, to, 0)
		}
		w, h := port.CellsAt(row, 0), port.CellsAt(row, 1)
		pagectx.PcxPageArea(row, margin("margin-top", h), margin("margin-right", w),
			margin("margin-bottom", h), margin("margin-left", w))
		for i := int32(0); i < pagectx.PcxGeoStride(); i++ {
			port.CellsPush(geo, port.CellsAt(row, i))
		}
	}
}

// breakValues fills `nome.blocklayout`'s `brk` arena, six cells a box in box order
// (D887): `break-before`, `break-after` and `break-inside` as `bk-value-of` codes,
// the LEGACY `page-break-*` reaching them as the shorthands css-break-3 §3.4 makes
// them, expanded by the cascade so that the later of the two wins (D937) -- then
// `orphans`, `widows` and `box-decoration-break`.
func (d *Document) breakValues(out *port.Cells) {
	port.CellsDrop(out, 0)
	value := func(el int32, prop string) int32 {
		return breaks.BkValueOf([]byte(d.Value(el, prop)))
	}
	count := func(el int32, prop string) int32 {
		n, err := strconv.Atoi(strings.TrimSpace(d.Value(el, prop)))
		if err != nil || n < 1 {
			return 2
		}
		return int32(n)
	}
	n := boxtree.BxCount(d.boxes)
	parent := boxParents(d.boxes, d.boxKids)
	for b := int32(0); b < n; b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el < 0 || dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
			port.CellsPush(out, breaks.BkAuto())
			port.CellsPush(out, breaks.BkAuto())
			port.CellsPush(out, breaks.BkAuto())
			// BUT `orphans` AND `widows` ARE INHERITED (D1016): an anonymous
			// block's are its nearest styled ancestor's (§9.2.1.1, as the
			// text pass reads its inherited properties, D1006).
			orphans, widows := int32(2), int32(2)
			if el < 0 {
				if a := ancestorEl(d.boxes, parent, b); a >= 0 &&
					dom.NodeAt(d.Nodes, a, dom.NfKind()) == dom.NkElement() {
					orphans, widows = count(a, "orphans"), count(a, "widows")
				}
			}
			port.CellsPush(out, orphans)
			port.CellsPush(out, widows)
			port.CellsPush(out, breaks.BkSlice())
			continue
		}
		port.CellsPush(out, value(el, "break-before"))
		port.CellsPush(out, value(el, "break-after"))
		port.CellsPush(out, value(el, "break-inside"))
		port.CellsPush(out, count(el, "orphans"))
		port.CellsPush(out, count(el, "widows"))
		dec := breaks.BkSlice()
		if strings.TrimSpace(d.Value(el, "box-decoration-break")) == "clone" {
			dec = breaks.BkClone()
		}
		port.CellsPush(out, dec)
	}
}

// wmCode and dirCode read the two keywords the logical fold needs. THE
// HOST SPELLS THE KEYWORD AND KIN OWNS THE CODE, which is the division D518
// settled for a medium: a position typed by hand drifts when a table is
// reordered, a CSS keyword does not. The same two functions are in
// `kin/scripts/absolute.go`, because that gate runs its own cascade -- when
// layout needs `writing-mode`'s computed value (P3.4) the spelling should
// move to one place. D561.
func wmCode(v string) int32 {
	switch strings.TrimSpace(v) {
	case "vertical-rl":
		return wm.WmVerticalRl()
	case "vertical-lr":
		return wm.WmVerticalLr()
	case "sideways-rl":
		return wm.WmSidewaysRl()
	case "sideways-lr":
		return wm.WmSidewaysLr()
	}
	return wm.WmHorizontalTb()
}

func dirCode(v string) int32 {
	if strings.TrimSpace(v) == "rtl" {
		return wm.WmRtl()
	}
	return wm.WmLtr()
}

func (s *Sheet) declText(decl int32) string {
	from := sheet.DeclAt(s.Decls, decl, sheet.DfValue())
	to := sheet.DeclAt(s.Decls, decl, sheet.DfValueEnd())
	if from >= to {
		return ""
	}
	// EACH TOKEN'S OWN TEXT, joined by a space where two are not adjacent in
	// the source (D924). A longhand a shorthand expanded is a run of COPIED
	// tokens -- `border-radius: 10px / 20px` gives `border-top-left-radius`
	// the `10px` and the `20px` with the slash between them left out -- and
	// one span from the first start to the furthest end read the slash back in.
	var b strings.Builder
	prev := int32(-1)
	for i := from; i < to; i += 3 {
		if port.CellsAt(s.Toks, i) >= 25 {
			continue
		}
		st := port.CellsAt(s.Toks, i+1)
		en := st + port.CellsAt(s.Toks, i+2)
		if prev >= 0 && st != prev {
			b.WriteByte(' ')
		}
		b.Write(s.Src[st:en])
		prev = en
	}
	return strings.TrimSpace(b.String())
}

// Marshal writes the document as SPEC §9.1's bundle: one self-contained
// value that four targets can be handed and compared on.
func (d *Document) Marshal() string {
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
	port.CellsPush(c, im.Width)
	port.CellsPush(c, im.Height)
	port.CellsPush(c, int32(len(im.Kind)))
	for _, by := range []byte(im.Kind) {
		port.CellsPush(c, int32(by))
	}
	return c
}

func imageFromHead(c *port.Cells) *Image {
	if port.CellsLen(c) < 3 {
		return nil
	}
	n := port.CellsAt(c, 2)
	if n < 0 || 3+n > port.CellsLen(c) {
		return nil
	}
	b := make([]byte, 0, n)
	for i := int32(0); i < n; i++ {
		b = append(b, byte(port.CellsAt(c, 3+i)))
	}
	return &Image{Width: port.CellsAt(c, 0), Height: port.CellsAt(c, 1),
		Kind: string(b)}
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
func Unmarshal(text string) (*Document, error) {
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
		ctext:  port.NewCells(), cfg: NewConfig(),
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

// represents is what the element REPRESENTS, in HTML 15.4's own vocabulary --
// the third argument `tags/un-effective` and `tags/un-forces-none` take.
//
// 15.4 SAYS EIGHT ELEMENTS *CAN BE* REPLACED, and for four of them whether one
// IS depends on what it represents, which is a question about a RESOURCE. kin
// holds the rule; this is the host answering the question, which is what
// `rp-unsaid` was the placeholder for.
func (d *Document) represents(el int32, cn int32) int32 {
	if cn == tags.CnInterface() {
		// 15.4.1: `WHEN IT IS EXPOSING A USER INTERFACE`. A `controls`
		// attribute is what asks for one, and PRESENCE is the test -- the
		// value of a boolean attribute says nothing.
		if d.HasAttr(el, "controls") {
			return tags.RpResource()
		}
		return tags.RpNothing()
	}
	if cn == tags.CnText() {
		// 15.4.2's five branches, IN ORDER, which is what makes this a chain
		// and not a table.
		//
		// AN `input` IS NEVER THE TEXT BRANCH: the fifth branch is an image
		// button, and a button that cannot show its image is still a replaced
		// box. Only an `img` reaches the third.
		if _, seen := d.images[el]; seen {
			return tags.RpResource()
		}
		// AND AN UNATTEMPTED FETCH IS NOT A FAILED ONE, which is the whole of
		// 15.4.2's second branch: `an img element that is a key part of the
		// content but ... the image is not available` is still a REPLACED
		// element. So a document whose resolve phase has not run says nothing.
		if !d.resolved {
			return tags.RpUnsaid()
		}
		if d.TagName(el) == "img" && d.Attr(el, "alt") != "" {
			// THE THIRD BRANCH: `an img element that represents some text and
			// the user agent does not expect this to change` is `a NON-REPLACED
			// phrasing element whose content is the text`. And nome never
			// expects it to change, because nothing in a print run fetches
			// twice.
			return tags.RpText()
		}
		// THE FOURTH BRANCH, and it is still replaced: `a replaced element
		// whose natural dimensions are 0`. This is the answer the corpus
		// already states -- `an <img> with no src is still an empty replaced
		// box` -- so nothing that predates the question moves.
		return tags.RpNothing()
	}
	if cn == tags.CnResource() {
		// 15.4: an object that represents its resource is replaced, and any
		// other object is an ordinary element -- which is what makes its
		// FALLBACK CONTENT render.
		// THREE STATES, AND THE THIRD IS THE ONE A GATE ROW FOUND MISSING.
		// Arrived is its resource; SETTLED as nothing renders the fallback; and
		// no answer yet -- the phase has not run, or the resolver said NOT YET --
		// leaves the element what it was before there was a question.
		got, seen := d.objects[el]
		if !seen {
			return tags.RpUnsaid()
		}
		if got {
			return tags.RpResource()
		}
		return tags.RpNothing()
	}
	return tags.RpUnsaid()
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
type Projection struct {
	state   *port.Cells
	boxes   int32
	pages   int32
	rounds  int32
	settled bool
	// AND THE GEOMETRY, because SPEC 8 says `emit(projection)` and a projection
	// that could not answer where a fragment landed could not be emitted from.
	// The state vector is what two ROUNDS are compared on; this is what a
	// BACKEND needs, and the two are different questions about one answer.
	//
	// IT IS THE LAST ROUND'S AND THE STATE IS THE WINNER'S, which today is the
	// same round and will not always be. `rd-break` is a pure function of the
	// box tree, the cascade and the page sizes, none of which change between
	// rounds, so every round in this pipeline produces the same geometry -- and
	// the day a running header makes one differ is the day this has to keep the
	// winner's arenas rather than the ones left in hand. `se-winner` is already
	// asked for the state (D825); this is the other half of that debt.
	frags  *port.Cells
	placed *port.Cells
	// AND EACH PLACEMENT'S LINE WINDOW (D987), `rd-line-windows`: which of a
	// split paragraph's lines a fragment draws, and how far they move.
	windows *port.Cells
	mode    int32
	// AND THE TEXT, which is the TEXT stage's output rather than a round's: the
	// runs are positions relative to each box and the index says where each
	// box's begin. They are the projection's because the stage runs once and
	// the producer draws them once per page the box reaches.
	texts *port.Cells
	runs  *port.Cells
	// AND WHAT EVERY GLYPH STANDS FOR, the TEXT stage's glyph-and-character
	// pairs, which `emit` hands to the font's ToUnicode CMap.
	uni *port.Cells
	// AND THE MEDIUM'S GEOMETRY, because SPEC §8's `emit(projection) → bytes`
	// takes no medium: a page's `/MediaBox` is its size, and a projection that
	// could not answer that could not be emitted from. These three are the
	// AREA's, after `@page` (D959); `geo` below is the box around it.
	inline    int32
	firstRoom int32
	nextRoom  int32
	// AND THE PAGE BOX AROUND THAT AREA (D959): `pageGeometry`'s three rows,
	// and the progression that says which row a page number reads.
	geo  *port.Cells
	prog int32
}

// pageGeo is one cell of the geometry row a page reads: the first page's, else
// a left or a right page's by §3.3's parity.
func (p *Projection) pageGeo(page, field int32) int32 {
	row := int32(0)
	if page > 0 {
		row = 2
		if round.RdPageLeft(page, p.prog) == 1 {
			row = 1
		}
	}
	return port.CellsAt(p.geo, row*pagectx.PcxGeoStride()+field)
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

// flip is the height a page's y is flipped against: the box's, less the top
// margin -- so `flip - y` is the file's y of a point `y` down the AREA.
func (p *Projection) flip(page int32) int32 {
	return p.BoxHeight(page) - p.AreaTop(page)
}

// PageWidth is a page's inline size in LayoutUnits, which for a horizontal medium
// is its width. ONE NUMBER FOR EVERY PAGE, because a medium has one available
// inline size -- the FIRST page's area (D959).
func (p *Projection) PageWidth(page int32) int32 { return p.inline }

// PageHeight is a page's block room. THE FIRST PAGE MAY DIFFER FROM THE REST,
// which is the same asymmetry `rd-break` takes and the `sizes` arena carries: page
// 0 gets its own room and every page after it the fallback.
func (p *Projection) PageHeight(page int32) int32 {
	if page == 0 {
		return p.firstRoom
	}
	return p.nextRoom
}

// Boxes is how many boxes the state covers.
func (p *Projection) Boxes() int32 { return p.boxes }

// Pages is how many pages the document occupies.
func (p *Projection) Pages() int32 { return p.pages }

// Rounds is how many rounds the loop ran. TWO IS THE FLOOR, not one: settling is
// a cycle of length one, so it takes two states to see it.
func (p *Projection) Rounds() int32 { return p.rounds }

// Settled is whether the loop ended by settling rather than by cycling. A cycling
// loop has an answer too -- the tie-break picks it -- and the difference is that
// the document is AMBIGUOUS rather than runaway.
func (p *Projection) Settled() bool { return p.settled }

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
// IT IS BACKGROUNDS AND NOT YET EVERYTHING, which `nome.dlbuild` states rather
// than hides: borders are P5.8's, glyph runs need the shaped buffer the TEXT
// stage holds, and images need the resource ids. A law in `kin/dlbuildtest.kin`
// asserts a `pa-border` step writes NOTHING, so landing borders fails that law
// rather than needing a paragraph read.
func (p *Projection) DisplayList(e *Engine, d *Document, page int32,
	tape *port.Cells) int32 {
	order, colours, borders := port.NewCells(), port.NewCells(),
		port.NewCells()
	images, lattice := port.NewCells(), port.NewCells()
	d.PaintBoxes(e, order)
	// THE ORDER ARENA IS NOT THE BOX ARENA, and reusing the name would be the
	// bug: `pa-order` READS six cells a box and WRITES two cells a step, so the
	// input and the output are two arenas that happen to describe one tree.
	steps := port.NewCells()
	paint.PaOrder(order, steps)
	d.Backgrounds(e, colours)
	// AND A GROUP AROUND EVERY BOX WHOSE `opacity` IS BELOW ONE (D918), each
	// bracketing its own subtree's steps; nested ones nest.
	for b := int32(0); b < paint.PaCount(order); b++ {
		if dlbuild.BgOpacity(colours, b) < 255 {
			marked := port.NewCells()
			paint.PaGroupMarks(order, steps, b, marked)
			steps = marked
		}
	}
	d.Borders(e, borders)
	radii := port.NewCells()
	d.Radii(e, radii)
	d.Images(e, images)
	d.Lattices(e, lattice)
	// TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps: the
	// quadrilateral `bd-side` answers, and the path that carries a ring count
	// ahead of it. Cells only push, so the header cannot be put in front of
	// points that are already there.
	path, quad := port.NewCells(), port.NewCells()
	return dlbuild.DbPage(steps, p.placed, p.windows, p.frags, colours, borders, radii, p.texts,
		p.runs, images, lattice, page, p.mode, path, quad, tape)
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

// Emit is SPEC §8's `emit(projection) → bytes`: a projection as a PDF file.
//
// THE LOOP OVER PAGES IS THE HOST'S, for the same reason the loop over rounds and
// the loop over paragraphs are (D208, D824): each page's display list is an arena,
// and a kin module cannot hold a collection of arenas. So this builds one tape a
// page, turns each into content-stream operators, concatenates them with an index,
// and hands the whole thing to `pd-file` -- which is the shape `TextPass` uses for
// its glyph runs and `pa-order` for its steps.
//
// AND EVERY DECISION IN IT IS ALREADY MADE. The coordinate flip is `pd-ops`'
// (D842), what a page contains is the producer's (D836 to D841), and the object
// numbering is `pd-file`'s. What is left here is the sequence.
func (e *Engine) Emit(p *Projection, d *Document) []byte {
	streams, index, sizes := port.NewCells(), port.NewCells(), port.NewCells()
	ops := port.NewCells()
	// THE PICTURES, one row an image id: where its bytes are, how many, and the
	// four numbers `pi-jpeg` writes into the XObject -- read here with `jg-*`
	// because this is where the image is a `Blob`.
	//
	// ONLY A JPEG IS GIVEN BYTES, because only a JPEG passes through whole (SPEC
	// 2.3); a PNG's samples have to be decoded and re-encoded, which is
	// `pi-samples`' and its own slice. A row with no bytes is how `pd-ops` is
	// told not to write a `Do` for it -- a `Do` naming a resource that was never
	// written is a page a reader refuses.
	imgbytes, images := port.NewCells(), port.NewCells()
	// ONE FILE'S BYTES ONCE (D929): a picture already appended is given the row
	// it had, so `pd-same-picture` sees one span and the file embeds it once.
	// Keyed by the kind and the BYTES, which rule 7's one `Image` per URL
	// implies and which also folds two URLs serving the same file.
	seenRow := map[string][]int32{}
	imageRow := func(im *Image, imgbytes *port.Cells) []int32 {
		if im == nil {
			return imageRow(nil, imgbytes)
		}
		key := im.Kind + "\x00" + string(im.Bytes)
		if r, ok := seenRow[key]; ok {
			return r
		}
		r := imageRow(im, imgbytes)
		seenRow[key] = r
		return r
	}
	for _, el := range d.imageElements(e) {
		for _, v := range imageRow(d.images[el], imgbytes) {
			port.CellsPush(images, v)
		}
	}
	// AND THE BACKGROUND PICTURES AFTER THEM, in the same table: a tile's picture
	// and a replaced element's are numbered from nought by two walks, so the
	// backgrounds start at `bgBase` and `dl-flatten-tiles` adds it to every tile.
	bgBase := int32(len(d.imageElements(e)))
	for _, el := range d.bgImageElements(e) {
		// EACH LAYER'S PICTURE, top first, which is the order `Lattices`
		// numbers them in (D930).
		for _, ly := range d.bgLayers(el) {
			for _, v := range imageRow(ly.image, imgbytes) {
				port.CellsPush(images, v)
			}
		}
	}
	// A TILE IS A TILING PATTERN (D856), which `pd-ops` records in `patterns`
	// -- one row a tile, across every page -- and `pd-file` writes.
	patterns := port.NewCells()
	// AN OPACITY GROUP IS A FORM (D919), which `pd-ops` cuts out of the page
	// into `gforms` -- one row a group, across every page -- and its bytes
	// into `gbytes`, and `pd-body` writes as a transparency group XObject.
	gforms, gbytes := port.NewCells(), port.NewCells()
	for pg := int32(0); pg < p.Pages(); pg++ {
		tape := port.NewCells()
		p.DisplayList(e, d, pg, tape)
		// THE AREA IN ITS BOX (D959): flipped against the box less the top
		// margin, and moved right by the left one ahead of everything else.
		pdfdl.PdOps(tape, p.flip(pg), images, bgBase, pg, patterns, ops,
			gforms, gbytes)
		shift := port.NewCells()
		pdfdl.PdShift(shift, p.AreaLeft(pg))
		port.CellsPush(index, port.CellsLen(streams))
		port.CellsPush(index, port.CellsLen(shift)+port.CellsLen(ops))
		for i := int32(0); i < port.CellsLen(shift); i++ {
			port.CellsPush(streams, port.CellsAt(shift, i))
		}
		for i := int32(0); i < port.CellsLen(ops); i++ {
			port.CellsPush(streams, port.CellsAt(ops, i))
		}
		port.CellsPush(sizes, p.BoxWidth(pg))
		port.CellsPush(sizes, p.BoxHeight(pg))
	}
	// AND THE FONT, when any page drew a glyph. `keep` is the set of glyph ids
	// the document used, which is what the `/W` widths array is written from --
	// and an EMPTY one is how `pd-file` is told there is no text, so a document
	// of nothing but backgrounds carries no typeface.
	//
	// THE WHOLE FACE IS EMBEDDED AND NOT A SUBSET. `nome.fontsubset` and
	// `nome.cffsubset` answer what to keep and `bb pdffont` gates them; wiring
	// one in is a slice of its own, and a whole face is a larger file rather
	// than a wrong one.
	// THE PAIRS ARE THE PROJECTION'S, which the TEXT stage wrote: until D847
	// this was an empty arena and every PDF's text drew and did not copy.
	// ONE `keep` PER FACE (D898), because a glyph id means nothing outside
	// its own font: each run's ids go to the face the tape says drew them.
	uni := p.uni
	keeps := map[int32]*port.Cells{}
	seen := map[int32]map[int32]bool{}
	// AND EVERY DISTINCT ALPHA BELOW 255, which the page's `/ExtGState` has to
	// declare so that `pd-ops`' `/A128 gs` resolves. Collected in the same walk
	// as the glyphs, because both are questions about what the tapes contain.
	alphas := port.NewCells()
	seenAlpha := map[int32]bool{}
	noteAlpha := func(word int32) {
		if a := pdfdl.PdAlpha(word); a < 255 && !seenAlpha[a] {
			seenAlpha[a] = true
			port.CellsPush(alphas, a)
		}
	}
	for pg := int32(0); pg < p.Pages(); pg++ {
		tape := port.NewCells()
		p.DisplayList(e, d, pg, tape)
		for at := int32(0); at < port.CellsLen(tape); at =
			displaylist.DlNext(tape, at) {
			if displaylist.DlOp(tape, at) == displaylist.DlFill() {
				noteAlpha(displaylist.DlFillColour(tape, at))
			}
			// A GROUP'S ALPHA IS A BYTE AND NOT A WORD, so it is put where
			// `pd-alpha` finds it: the `/A128 gs` that paints its form.
			if displaylist.DlOp(tape, at) == displaylist.DlGroup() {
				noteAlpha(displaylist.DlGroupAlpha(tape, at) << 24)
			}
			if displaylist.DlOp(tape, at) != displaylist.DlGlyphs() {
				continue
			}
			noteAlpha(displaylist.DlGlyphColour(tape, at))
			f := displaylist.DlGlyphFont(tape, at)
			if keeps[f] == nil {
				keeps[f], seen[f] = port.NewCells(), map[int32]bool{}
			}
			for g := int32(0); g < displaylist.DlGlyphCount(tape, at); g++ {
				id := displaylist.DlGlyphId(tape, at, g)
				if !seen[f][id] {
					seen[f][id] = true
					port.CellsPush(keeps[f], id)
				}
			}
		}
	}
	// A DOCUMENT OF NO PAGES IS NO FILE, which `pd-pages` decides and this
	// reports as it was given: nought bytes rather than a header with nothing
	// after it. Asked FIRST, because the fonts are written before `pd-body`.
	if pdfdl.PdPages(index) <= 0 {
		return nil
	}
	buf, out, xref := port.NewCells(), port.NewCells(), port.NewCells()
	base, tmp := port.NewCells(), port.NewCells()
	xobjects := port.NewCells()
	flags, fbytes, lo, dir := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells()
	zout, ztmp, zst, zhead := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells()
	zprev, zbest, ztoks := port.NewCells(), port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	// EACH FACE A PAGE DREW EMBEDDED ONCE (D898), with its own glyphs and its
	// own ToUnicode pairs, and `fonts` is each one's number at its face's index
	// -- the `/Fn` the tape's runs name. A face nothing drew is -1, which
	// `pd-resources` does not name; face nought keeps the name `Nome`, so a
	// document in one face is the file it always was.
	fonts := port.NewCells()
	for f := 0; f < d.FaceCount(); f++ {
		keep := keeps[int32(f)]
		if keep == nil || port.CellsLen(keep) == 0 {
			port.CellsPush(fonts, -1)
			continue
		}
		face := d.FaceBytes(f)
		sub := port.NewCells()
		for _, b := range face {
			port.CellsPush(sub, int32(b))
		}
		name := "Nome"
		if f > 0 {
			name += strconv.Itoa(f)
		}
		fname := port.NewCells()
		for _, b := range []byte(name) {
			port.CellsPush(fname, int32(b))
		}
		funi := port.NewCells()
		para.PaUniFace(uni, int32(f), funi)
		obj := pdfdl.PdFont(face, sub, keep, fname, funi, 1, out, xref, base,
			tmp, flags, fbytes, lo, dir, zout, ztmp, zst, zhead, zprev, zbest,
			ztoks)
		if obj < 0 {
			return nil
		}
		port.CellsPush(fonts, obj)
	}
	for port.CellsLen(fonts) > 0 && port.CellsAt(fonts, port.CellsLen(fonts)-1) < 0 {
		port.CellsDrop(fonts, port.CellsLen(fonts)-1)
	}
	// AND THE LINKS (D956): each text rectangle placed on its page, turned
	// into the file's space by `lk-flip`, and written as a URI action to the
	// `href` resolved against the document's base. A same-document `#name`
	// wants a named destination, which the file does not have yet, so it is
	// not written.
	annots, abytes := port.NewCells(), port.NewCells()
	if d.linkRows != nil {
		placedLinks := port.NewCells()
		round.RdPlaceLinks(p.placed, p.windows, d.linkRows, placedLinks)
		res := resources.New(d.baseURL())
		for r := int32(0); r < port.CellsLen(placedLinks)/round.RdLinkStride(); r++ {
			at := r * round.RdLinkStride()
			pg := port.CellsAt(placedLinks, at)
			href := strings.TrimSpace(d.attr(port.CellsAt(placedLinks, at+1), "href"))
			rect := port.NewCells()
			link.LkFlip(rect, port.CellsAt(placedLinks, at+2)+p.AreaLeft(pg),
				port.CellsAt(placedLinks, at+3), port.CellsAt(placedLinks, at+4),
				port.CellsAt(placedLinks, at+5), p.flip(pg))
			// A PLACE IN THIS DOCUMENT (D957): the first placement of the
			// element whose `id` is the fragment, or of its nearest ancestor
			// that has one -- its page, and its top in the file's space. A name
			// nothing carries is a link to nowhere and is not written.
			if strings.HasPrefix(href, "#") {
				if q := d.placementOfID(p.placed, href[1:]); q >= 0 {
					tp := round.RdFpAt(p.placed, q, round.RdFpPage())
					top := p.flip(tp) - round.RdFpAt(p.placed, q, round.RdFpBlock())
					for _, v := range []int32{pg, link.LkGoto(), port.CellsAt(rect, 0), port.CellsAt(rect, 1),
						port.CellsAt(rect, 2), port.CellsAt(rect, 3), tp, top} {
						port.CellsPush(annots, v)
					}
				}
				continue
			}
			u, _, ok := res.Resolve(href)
			if !ok {
				continue
			}
			for _, v := range []int32{pg, link.LkUri(), port.CellsAt(rect, 0), port.CellsAt(rect, 1),
				port.CellsAt(rect, 2), port.CellsAt(rect, 3), port.CellsLen(abytes), int32(len(u))} {
				port.CellsPush(annots, v)
			}
			for _, c := range []byte(u) {
				port.CellsPush(abytes, int32(c))
			}
		}
	}
	// AND THE OUTLINE (D958): every element with a `bookmark-level` -- the
	// UA sheet gives one to each heading -- in document order, with its
	// `bookmark-state`, its text as the title (css-content-3's default
	// `content(text)`), and the page and top of its first placement. An
	// element never placed has nowhere to point and is left out.
	marks, mbytes := port.NewCells(), port.NewCells()
	seenMark := map[int32]bool{}
	for b := int32(0); b < boxtree.BxCount(d.boxes); b++ {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		if el < 0 || seenMark[el] || dom.NodeAt(d.Nodes, el, dom.NfKind()) != dom.NkElement() {
			continue
		}
		seenMark[el] = true
		level, err := strconv.Atoi(strings.TrimSpace(d.Value(el, "bookmark-level")))
		if err != nil || level < 1 {
			continue
		}
		q := round.RdFirstPlacement(p.placed, b)
		if q < 0 {
			continue
		}
		state := bookmark.BoOpen()
		if strings.TrimSpace(d.Value(el, "bookmark-state")) == "closed" {
			state = bookmark.BoClosed()
		}
		title := d.bookmarkLabel(el)
		tp := round.RdFpAt(p.placed, q, round.RdFpPage())
		top := p.flip(tp) - round.RdFpAt(p.placed, q, round.RdFpBlock())
		for _, v := range []int32{int32(level), state, tp, top, port.CellsLen(mbytes), int32(len(title))} {
			port.CellsPush(marks, v)
		}
		for _, c := range []byte(title) {
			port.CellsPush(mbytes, int32(c))
		}
	}
	if pdfdl.PdBody(streams, index, sizes, fonts, alphas, imgbytes, images,
		xobjects, buf, port.NewCells(), out, xref, 1, zout, ztmp, zst, zhead,
		zprev, zbest, ztoks, patterns, port.NewCells(), gforms, gbytes, annots,
		abytes, marks, mbytes) < 0 {
		return nil
	}
	file := make([]byte, port.CellsLen(out))
	for i := range file {
		file[i] = byte(port.CellsAt(out, int32(i)))
	}
	return file
}

// Render is SPEC §8's `render(source, medium) → bytes`, which is the whole engine
// in one call: expand, project, emit.
//
// IT IS A CONVENIENCE AND NOT A FIFTH STAGE, which is why it is three lines: SPEC
// §8 names it beside the other three because a caller that wants a PDF from a
// string should not have to know there are stages, and a caller that wants to look
// between them still can.
func (e *Engine) Render(source string, m Medium) []byte {
	d := e.Expand(source)
	d.Resolve(e)
	return e.Emit(e.Project(d, m), d)
}

// Project runs SPEC 2.2's loop and answers the `Projection` it settled on.
//
// THE LOOP IS THE HOST'S, which SPEC 2.2.1 says and D824 established: TEXT is one
// of the five stages, shaping needs a font, and the pass is a loop over paragraphs
// a kin module cannot hold -- so no kin function can run a whole round, and
// nothing that cannot run a round can run the loop over rounds. kin owns the three
// stages in the middle (`rd-run`), the comparison, the cap and the tie-break
// (`nome.settle`); this owns the sequence.
//
// AND TEXT IS NOT WIRED YET, which is the one stage missing and is stated rather
// than hidden: `lines` goes in empty, so a paragraph contributes no line boxes and
// a document of text paginates as though its text had no height. `nome.para`
// exists (D682) and the loop over paragraphs that feeds it is the next slice. A
// document of BLOCKS -- which is what `roundtest` models and what this can be
// gated on -- is unaffected, because its heights come from the cascade.
//
// `flts` GOES IN EMPTY AND IS LAYOUT'S OWN: `bl-layout` places each float into
// it as it reaches one (D978) and `rd-break` empties it per page. What crosses
// rounds is each paragraph's FLOAT BANDS (P3.13 S4, SPEC 2.2.1), below. `brk` was the third until D887 --
// every box at its INITIAL break values -- which meant no author's page break
// was ever honoured; `breakValues` fills it now.
func (e *Engine) Project(d *Document, m Medium) *Projection {
	d.BoxTree(e)
	// THE PAGE `@page` MAKES OF THE MEDIUM (D959), and the projection is laid
	// out in its AREA: the first page's width is every page's inline size, the
	// first page's height its room, and a left page's the room after it.
	geo := port.NewCells()
	d.pageGeometry(m, geo)
	m.Inline = port.CellsAt(geo, pagectx.PcxGeoAreaWidth())
	m.FirstRoom = port.CellsAt(geo, pagectx.PcxGeoAreaHeight())
	m.NextRoom = port.CellsAt(geo, pagectx.PcxGeoStride()+pagectx.PcxGeoAreaHeight())
	facts, model := port.NewCells(), port.NewCells()
	d.LayoutFacts(e, facts, model)
	rootBox := d.BoxTree(e)
	// EACH FLOAT'S `shape-outside` (D1031), read once: `rd-para-bands` cuts
	// a float with a record into strips that follow the shape.
	shapes := d.floatShapes(model)

	frags, links, results := port.NewCells(), port.NewCells(), port.NewCells()
	struts, pagefrags := port.NewCells(), port.NewCells()
	pages, state := port.NewCells(), port.NewCells()
	kidbuf, cands, tokens := port.NewCells(), port.NewCells(), port.NewCells()
	intr, heights := port.NewCells(), port.NewCells()
	flts, brk, lines := port.NewCells(), port.NewCells(), port.NewCells()
	// AND THE BREAK VALUES (D887), which went in empty: no author's
	// `break-before: page` or `page-break-after: always` had ever broken a page.
	d.breakValues(brk)
	history := port.NewCells()
	// THE PAGE SIZES, and an arena rather than two numbers because a page's two
	// axes come from one `size` and `rd-page-avail`/`rd-page-room` answer a
	// FALLBACK for any page the arena does not describe. So ONE ROW is all a
	// medium with a first page and a rest needs: page 0 gets its own room, and
	// every page after it falls back to `NextRoom`.
	sizes := port.NewCells()
	port.CellsPush(sizes, m.Inline)
	port.CellsPush(sizes, m.FirstRoom)
	// STAGE TWO OF THE FIVE, BEFORE THE THREE `rd-run` HOLDS. SPEC 2.2.1 fixes
	// the order -- box tree, text, layout, fragmentation, sheeting -- and this is
	// where text goes: after the facts that `pa-context` reads and before the
	// layout that reads the lines.
	//
	// AND IT RUNS HERE ONCE, and again in the loop only when a round's FLOAT
	// BANDS changed (P3.13 S4): a paragraph's lines depend on the box tree, the
	// cascade and the floats beside it, and the last is known only after a
	// round has placed them -- so the state vector carries a digest of them.
	texts, runs, uni := port.NewCells(), port.NewCells(), port.NewCells()
	atomics := port.NewCells()
	// ROUND 0 BREAKS AGAINST NO BANDS (P3.13 S4), and nothing is left over
	// from an earlier projection of this document.
	d.bands, d.autoBlock = nil, nil
	d.TextPass(e, facts, model, lines, heights, texts, runs, uni, atomics,
		intr, m.Inline, m.Dir)
	// AND THE INTRINSIC SIZES FOLDED UP THE TREE (D938): until then `intr`
	// went into layout empty, so every min- and max-content size was nought.
	if rootBox >= 0 {
		intrinsic.InFill(d.boxes, d.boxKids, facts, model, intr, rootBox)
		// AND A `width: auto` INLINE-BLOCK SHRINKS TO FIT (D944), which needs
		// the sizes just folded -- so where there is one, its width goes into
		// the model and the pass runs again, its paragraphs breaking to it.
		// AND A FLEX ROW'S ITEMS ARE RESOLVED TO THEIR WIDTHS (D946), the same
		// way and for the same reason.
		flexed := round.RdFlexWidths(model, d.boxes, d.boxKids, facts, intr,
			port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
			rootBox, m.Inline, m.Dir)
		// AND A GRID'S ITEMS ARE PLACED AND ITS COLUMNS SIZED (D951).
		gridded := round.RdGridWidths(model, d.boxes, d.boxKids, facts, intr,
			d.gridColumns(), port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), rootBox, m.Inline, m.Dir)
		// AND AGAIN WHILE A SHRUNK WIDTH MOVES (D967): an inline-block inside
		// another is measured at nought the first time, so each pass knows one
		// more level of nesting -- capped, as every loop over passes is.
		moved := round.RdShrinkInlineBlocks(model, d.boxes, d.boxKids, intr,
			port.NewCells(), rootBox, m.Inline, m.Dir) + flexed + gridded
		for pass := 0; moved > 0 && pass < 4; pass++ {
			for _, a := range []*port.Cells{lines, heights, texts, runs, uni, atomics} {
				port.CellsDrop(a, 0)
			}
			d.TextPass(e, facts, model, lines, heights, texts, runs, uni, atomics,
				intr, m.Inline, m.Dir)
			intrinsic.InFill(d.boxes, d.boxKids, facts, model, intr, rootBox)
			moved = round.RdShrinkInlineBlocks(model, d.boxes, d.boxKids, intr,
				port.NewCells(), rootBox, m.Inline, m.Dir)
		}
	}
	// AND EVERY PERCENTAGE HEIGHT, against a DEFINITE containing block's (D883):
	// the root's is the initial containing block's, the first page's area. AFTER
	// the text pass, whose walk resolves the percentage paddings a
	// `box-sizing: border-box` height has to come off (D885).
	blocklayout.BmResolveBlocks(model, facts, d.boxes, d.boxKids, rootBox, m.FirstRoom)

	width := int32(0)
	rounds := int32(0)
	status := settle.SeRunning()
	// THE BANDS THE CURRENT TEXT WAS BROKEN AGAINST, and this round's (P3.13
	// S4): each round derives every paragraph's float bands from where its
	// floats landed, and when they differ from the ones the text used, the
	// text is broken again before the next round -- feedback BETWEEN rounds,
	// as SPEC 2.2.1 has it, never a stage revisited inside one.
	textBands, bands := port.NewCells(), port.NewCells()
	for {
		// THE ARENAS ARE REUSED BETWEEN ROUNDS BY DESIGN, which is why `se-push`
		// copies out of `state` rather than keeping it: the next round writes
		// over it.
		//
		// AND IT IS `rd-break` AND NOT `rd-run`, which is the whole of this
		// slice. The two are INDEPENDENT IMPLEMENTATIONS OF ONE QUESTION and
		// D685 kept both on purpose: `rd-run` fills a flow of FINISHED blocks
		// into fragmentainers, which is what multicol needs and which cannot
		// split a block; `rd-break` calls layout with a page's ROOM, takes the
		// token it gives back and calls again, which is what a breakable
		// document needs. A law asserts they agree box for box over eight room
		// sizes wherever a block is unbreakable, so this is a change of answer
		// only where the old one was wrong.
		round.RdBreak(frags, links, results, struts, kidbuf, pagefrags, cands,
			tokens, intr, heights, pages, state,
			d.boxes, d.boxKids, facts, model, flts, brk, lines, sizes,
			rootBox, m.Inline, m.NextRoom, m.Mode, m.Dir)
		// AND EACH PARAGRAPH'S BANDS, post-layout, from this round's
		// placements -- and one digest a box after the page assignments, so
		// a round whose bands moved is a round whose STATE moved, which is
		// what keeps `nome.settle` from calling a loop settled while its text
		// is stale.
		rplaced := port.NewCells()
		round.RdPlacements(frags, links, pagefrags, sizes, m.Inline, m.NextRoom,
			rplaced)
		// READ THROUGH EACH PLACEMENT'S WINDOW (D1015): a paragraph split
		// across columns has pieces side by side on one page.
		rwindows := port.NewCells()
		round.RdLineWindows(frags, rplaced, lines, heights, model, brk,
			port.NewCells(), rwindows)
		round.RdParaBands(frags, rplaced, d.boxes, d.boxKids, facts, model, lines,
			rwindows, shapes, bands)
		round.RdPushBandDigests(bands, boxtree.BxCount(d.boxes), state)
		if width == 0 {
			width = port.CellsLen(state)
		}
		settle.SePush(history, state, width)
		rounds++
		// THE CAP IS A NAMED ERROR AND NOT A SILENT STOP, which SPEC 2.2
		// requires: `se-check-cap` raises rather than returning, so this cannot
		// forget to check the answer.
		//
		// AND NOTHING HERE CAN MAKE IT FIRE, which a surviving mutation
		// established and which is worth stating rather than arguing away: the
		// cap is reached only by a loop still MOVING when the rounds run out,
		// and nothing in this pipeline can make a state change between rounds
		// -- that is P6.1's running headers and P6.4's page references. The
		// cap's own behaviour is gated in `kin/settletest.kin` over states
		// written by hand; what is untested is this call, and it will stay so
		// until a document can fail to settle.
		//
		// THE LOOP'S ONLY BOUND IS THE CAP, and the cap counts what `se-push`
		// pushed -- so a loop that stopped pushing would spin forever. The
		// mutation that removes the push does not terminate, which is the
		// honest shape of the dependency rather than a defect: pushing IS the
		// progress, and a bound that did not count progress would be a
		// different bound.
		settle.SeCheckCap(history, width)
		status = settle.SeStatus(history, width)
		if status != settle.SeRunning() {
			break
		}
		// THE TEXT AGAIN, ONLY WHEN THE BANDS CHANGED: a document with no
		// float never pays for it. The pass is the same one the shrink loop
		// above re-runs, with the same arenas cleared, and the intrinsic
		// sizes folded again since the pass refills the paragraphs' rows.
		if round.RdBandsSame(bands, textBands) == 0 {
			port.CellsDrop(textBands, 0)
			for i := int32(0); i < port.CellsLen(bands); i++ {
				port.CellsPush(textBands, port.CellsAt(bands, i))
			}
			d.bands = textBands
			for _, a := range []*port.Cells{lines, heights, texts, runs, uni, atomics} {
				port.CellsDrop(a, 0)
			}
			d.TextPass(e, facts, model, lines, heights, texts, runs, uni, atomics,
				intr, m.Inline, m.Dir)
			if rootBox >= 0 {
				intrinsic.InFill(d.boxes, d.boxKids, facts, model, intr, rootBox)
			}
		}
	}
	// THE WINNER IS A ROUND AND THE ANSWER IS ITS STATE: for a settled loop the
	// two are interchangeable (D825), and for a cycling one the tie-break is the
	// whole point -- the answer must not depend on where the cycle was noticed.
	//
	// SO TAKING THE LAST ROUND INSTEAD SURVIVES EVERY GATE HERE, and for the
	// reason D825 wrote down: a round is a pure function of the previous state,
	// so `f(A) = A` makes every round in a settled loop's cycle hold the same
	// state. The two differ only for a CYCLING loop, which nothing in this
	// pipeline can produce. Asking `se-winner` is still what the code does,
	// because the day a document cycles is not the day to discover that the
	// answer depended on where the cycle was noticed.
	won := settle.SeWinner(history, width)
	out := port.NewCells()
	for i := int32(0); i < width; i++ {
		port.CellsPush(out, port.CellsAt(history, won*width+i))
	}
	// WHERE EVERY FRAGMENT LANDED, from the arenas the last round left behind.
	// `rd-placements` walks the fragment tree once and accumulates each parent's
	// offset down the path (D832), which is what turns a tree of relative
	// offsets into a page and a point.
	placed := port.NewCells()
	round.RdPlacements(frags, links, pagefrags, sizes, m.Inline, m.NextRoom, placed)
	// AND WHICH LINES EACH PLACEMENT OF A PARAGRAPH HOLDS (D987), before
	// anything inside a paragraph is placed from its placements.
	windows := port.NewCells()
	round.RdLineWindows(frags, placed, lines, heights, model, brk, port.NewCells(),
		windows)
	// AND EACH MULTICOL PLACEMENT'S COLUMN RULES, on the same row (D1012).
	round.RdColumnRules(frags, links, facts, model, brk, placed, windows)
	// AND EVERY ATOMIC INLINE'S, inside its paragraph's (D927).
	round.RdPlaceAtomics(frags, placed, atomics, d.boxes, model, windows)
	// AND EVERY INLINE-BLOCK'S, laid out in its own width and placed with its
	// contents where its line put it (D944).
	round.RdInlineBlocks(frags, links, results, struts, kidbuf, cands,
		port.NewCells(), d.boxes, d.boxKids, facts, model, flts, brk, lines, intr,
		heights, placed, atomics, windows, m.Mode, m.Dir)
	// AND EVERY OUT-OF-FLOW BOX'S (P3.16). `rd-fixed` and `rd-absolute` had
	// answered since D716 and D741 and nothing on this path called them, so a
	// fixed or absolute box was skipped by layout and drawn by nobody. A fixed
	// box goes on every page against the page area and an absolute one once, in
	// its containing block; each pushes only its own placement, and
	// `rd-place-out` adds everything under it.
	fixed, abs, posn, rel, relpct := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	d.positionedRows(fixed, abs, posn, rel, relpct)
	if port.CellsLen(fixed) > 0 || port.CellsLen(abs) > 0 {
		oof, oftok, poi, pob := port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells()
		// THE STATIC POSITIONS FIRST (D942), read out of the finished flow:
		// a fixed box's against the page area, and -- after the fixed boxes
		// are laid out, since one may contain an absolute box -- an absolute
		// box's against its containing block's padding box.
		round.RdStatics(frags, links, d.boxes, d.boxKids, model, posn, lines,
			heights, facts, port.NewCells(), fixed, 0)
		round.RdFixed(frags, links, results, struts, kidbuf, oof, oftok, cands,
			poi, pob, d.boxes, d.boxKids, facts, model, flts, brk, lines, intr,
			heights, fixed, sizes, port.CellsLen(pagefrags), m.Inline, m.NextRoom,
			m.Mode, m.Dir)
		round.RdPlaceOut(frags, links, oof, placed)
		round.RdStatics(frags, links, d.boxes, d.boxKids, model, posn, lines,
			heights, facts, port.NewCells(), abs, 1)
		round.RdAbsolute(frags, links, results, struts, kidbuf, oof, oftok, cands,
			poi, pob, port.NewCells(), d.boxes, d.boxKids, facts, model, flts, brk,
			lines, intr, heights, abs, posn, out, m.Inline, m.FirstRoom, m.Mode,
			m.Dir)
		round.RdPlaceOut(frags, links, oof, placed)
	}
	// AND LAST, §9.4.3's SHIFT (D940): a relatively positioned box and
	// everything placed under it, after layout, which is what makes it a shift.
	// A PERCENTAGE OFFSET (D966) needs the containing block's laid-out size.
	round.RdRelPercent(rel, relpct, d.boxes, d.boxKids, frags, model, placed,
		port.NewCells())
	round.RdPlaceShift(d.boxes, d.boxKids, rel, port.NewCells(), placed)
	return &Projection{
		state:     out,
		boxes:     width,
		frags:     frags,
		placed:    placed,
		windows:   windows,
		mode:      m.Mode,
		texts:     texts,
		runs:      runs,
		uni:       uni,
		inline:    m.Inline,
		firstRoom: m.FirstRoom,
		nextRoom:  m.NextRoom,
		geo:       geo,
		prog:      round.RdProgression(m.Mode, m.Dir),
		// THE PAGE COUNT IS THE PAGE FRAGMENTS, one per page, which is what
		// `rd-page-frags` fills -- where the fill path counted fragmentainers.
		pages:   port.CellsLen(pagefrags),
		rounds:  rounds,
		settled: status == settle.SeSettled(),
	}
}
