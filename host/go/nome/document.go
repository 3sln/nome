package nome

import (
	"strconv"
	"strings"

	"nome/annot"
	"nome/bundle"
	"nome/cascade"
	"nome/computed"
	"nome/conds"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/custom"
	"nome/dom"
	"nome/expand"
	"nome/layers"
	"nome/media"
	"nome/port"
	"nome/propname"
	"nome/sheet"
	"nome/shorthand"
	"nome/slots"
	"nome/tree"
	"nome/values"
)

// A Document is stage 1's value: the DOM, the stylesheets, and the cascade's
// answers. SPEC §2.1 -- self-contained and offline, so that `project` opens
// nothing and reads nothing.
type Document struct {
	Nodes, Attrs, Text *port.Cells
	SlotOf             *port.Cells
	Root               int32

	sheets []*Sheet
	// style is the cascade's answer per (element, property, origin). One
	// arena for the whole document, because `computed/cv-specified` reads
	// across elements.
	style *port.Cells
	// styleIndex is a chain per (element, property) over `style`, built
	// once the arena is finished. An empty one means "scan", which is what
	// `computed/sv-agree` compares the indexed answers against.
	styleIndex *port.Cells
	cnames     *port.Cells
	ctext  *port.Cells
	lys    map[int32]*port.Cells
	ords   map[int32]*port.Cells
	cfg    *Config
}

// A Sheet is one stylesheet, with the arenas that hold it. They travel
// together because a declaration is a token RANGE into the source -- without
// the bytes every one of them is an offset into nothing.
type Sheet struct {
	Src                      []byte
	Rules, Decls, Sels, Toks *port.Cells
	Owner, Applies           *port.Cells
	Origin                   int32
	Ctx                      int32
}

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
		ctext: port.NewCells(), cfg: e.cfg,
		lys: map[int32]*port.Cells{}, ords: map[int32]*port.Cells{},
	}
	d.Root = tree.Build(b, d.Nodes, d.Attrs, d.Text, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())

	e.runFixpoint(d)
	slots.Assign(d.SlotOf, d.Nodes, d.Attrs, d.Text)
	// THE CONFIG'S SHEETS FIRST, so that a user-agent sheet is in the
	// cascade before the document's own and loses to it on origin.
	for _, cs := range e.cfg.sheets {
		d.addSheet(e, []byte(cs.css), cs.origin, 0)
	}
	e.collectSheets(d)
	e.cascade(d)
	return d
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
	was, tmp := port.NewCells(), port.NewCells()
	if rc := annot.FirstRegistry(d.Nodes, d.Text, d.Root); rc >= 0 {
		at := annot.CommentAt(d.Nodes, rc)
		span := annot.CommentLen(d.Nodes, rc)
		annot.ReadRegistry(was, tmp, d.Text,
			annot.PayloadAt(d.Text, at, span), annot.PayloadLen(span))
	}
	state := port.NewCells()
	expand.XdInit(state, d.Root)
	for {
		el := expand.XdNext(state, reg, was, d.Nodes, d.Text)
		if el < 0 {
			return
		}
		ctx := &Context{doc: d, el: el}
		fn := e.byName[ctx.TagName()]
		a := Answer{Declined: true}
		if fn != nil {
			a = fn(ctx)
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
		expand.XdApply(state, d.Nodes, d.Attrs, d.Text, port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), el, flags, []byte(a.Shadow),
			[]byte(a.Children), []byte(a.State))
	}
}

// collectSheets walks the document for `<style>` elements and parses each.
//
// ONLY INLINE `<style>` FOR NOW. A `<link rel=stylesheet>` names a resource,
// and fetching one is the resolve phase's (P2.20) -- an engine that fetched
// here would make `Expand` do I/O, which SPEC §2.1 says stage 1 must not.
func (e *Engine) collectSheets(d *Document) {
	for _, el := range d.Elements() {
		if d.text(dom.NodeAt(d.Nodes, el, dom.NfStart()),
			dom.NodeAt(d.Nodes, el, dom.NfSpan())) != "style" {
			continue
		}
		var sb strings.Builder
		for c := dom.FirstChild(d.Nodes, el); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
			if dom.NodeAt(d.Nodes, c, dom.NfKind()) == dom.NkText() {
				sb.WriteString(d.text(dom.NodeAt(d.Nodes, c, dom.NfStart()),
					dom.NodeAt(d.Nodes, c, dom.NfSpan())))
			}
		}
		d.addSheet(e, []byte(sb.String()), cascade.OrAuthor(), 0)
	}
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
		Origin: origin, Ctx: ctx,
	}
	csstokens.CssTokenize(s.Toks, src)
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
	if d.lys[origin] == nil {
		d.lys[origin] = port.NewCells()
		d.ords[origin] = port.NewCells()
	}
	layers.LyScan(d.lys[origin], port.NewCells(), s.Owner, s.Rules, src, s.Toks)
	d.sheets = append(d.sheets, s)
	return s
}

func (d *Document) medium() *port.Cells {
	c := port.NewCells()
	for i := int32(0); i < media.MediaSize(); i++ {
		port.CellsPush(c, 0)
	}
	set := func(name string, v int32) {
		nb := []byte(name)
		if r := media.FeatureRow(nb, 0, int32(len(nb))); r >= 0 {
			port.CellsSet(c, r*media.McStride(), v)
		}
	}
	set("width", d.cfg.ViewportWidth)
	set("height", d.cfg.ViewportHeight)
	set("device-width", d.cfg.ViewportWidth)
	set("device-height", d.cfg.ViewportHeight)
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
func (e *Engine) cascade(d *Document) {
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
	props := d.declaredProperties()
	reg := port.NewCells()
	for _, el := range d.Elements() {
		cand := port.NewCells()
		for i, s := range d.sheets {
			cascade.CcCollect(cand, s.Rules, s.Decls, s.Sels, d.Nodes,
				d.Attrs, d.Text, s.Src, s.Toks, port.NewCells(), s.Owner,
				d.ords[s.Origin], s.Applies, el, docEl, d.SlotOf, reg, -1,
				int32(i), s.Origin, s.Ctx)
		}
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
	computed.SvIndex(d.style, d.styleIndex)
}

// declaredProperties is every property key any sheet mentions. Collecting
// only what is declared keeps the style arena the size of the stylesheets
// rather than the size of the property table times the document.
func (d *Document) declaredProperties() []int32 {
	seen := map[int32]bool{}
	var out []int32
	for _, s := range d.sheets {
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
	return out
}

func (d *Document) add(el, row, origin, overall, w int32, cand *port.Cells) {
	which := cascade.CandAt(cand, w, cascade.CfSheet())
	decl := cascade.CandAt(cand, w, cascade.CfDecl())
	computed.SvAdd(d.style, el, row, origin, overall, which, decl,
		d.wideOf(which, decl), cascade.CandAt(cand, w, cascade.CfRank()))
}

func (d *Document) wideOf(which, decl int32) int32 {
	s := d.sheets[which]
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
	nb := []byte(property)
	var row int32
	if strings.HasPrefix(property, "--") {
		i := custom.CnFind(d.cnames, d.ctext, nb, 0, int32(len(nb)))
		if i < 0 {
			return ""
		}
		row = custom.CpKey(i)
	} else {
		row = propname.PropertyRow(nb, 0, int32(len(nb)))
		if row < 0 {
			return ""
		}
	}
	v := d.resolver()(el, row, 0)
	if !v.Initial {
		return v.Text
	}
	if custom.CpIsCustom(row) == 1 {
		return ""
	}
	at, span := propname.InitialAt(row), propname.InitialLen(row)
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteByte(byte(propname.InitialChar(i)))
	}
	return sb.String()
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
			return d.sheets[which].declText(decl)
		}, nil)
}

func (s *Sheet) declText(decl int32) string {
	from := sheet.DeclAt(s.Decls, decl, sheet.DfValue())
	to := sheet.DeclAt(s.Decls, decl, sheet.DfValueEnd())
	if from >= to {
		return ""
	}
	start := port.CellsAt(s.Toks, from+1)
	end := start
	for i := from; i < to; i += 3 {
		if port.CellsAt(s.Toks, i) >= 25 {
			continue
		}
		if e := port.CellsAt(s.Toks, i+1) + port.CellsAt(s.Toks, i+2); e > end {
			end = e
		}
	}
	return strings.TrimSpace(string(s.Src[start:end]))
}

// Marshal writes the document as SPEC §9.1's bundle: one self-contained
// value that four targets can be handed and compared on.
func (d *Document) Marshal() string {
	var sb strings.Builder
	sections := 4 + 5*len(d.sheets)
	bundle.BnBegin(&sb, int32(sections))
	bundle.BnSection(&sb, bundle.ScNodes(), d.Nodes)
	bundle.BnSection(&sb, bundle.ScAttrs(), d.Attrs)
	bundle.BnSection(&sb, bundle.ScText(), d.Text)
	bundle.BnSection(&sb, bundle.ScStyle(), d.style)
	// EACH SHEET'S SECTIONS TOGETHER AND IN THIS ORDER, because they are told
	// apart by order and nothing else -- see `bundle`'s `section-at`.
	for _, s := range d.sheets {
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
	return sb.String()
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
		ctext: port.NewCells(), cfg: NewConfig(),
		lys: map[int32]*port.Cells{}, ords: map[int32]*port.Cells{},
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

// TagName is an element's name, lowercased as the parser interned it.
func (d *Document) TagName(el int32) string {
	return d.text(dom.NodeAt(d.Nodes, el, dom.NfStart()),
		dom.NodeAt(d.Nodes, el, dom.NfSpan()))
}

// ShadowText is the text of an element's shadow root, flattened.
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

// ChildTextOf is a node's own text, for a text node. Exposed because a box
// tree's leaves are text nodes and an arena index is not a usable answer.
func (d *Document) ChildTextOf(n int32) string {
	return d.text(dom.NodeAt(d.Nodes, n, dom.NfStart()),
		dom.NodeAt(d.Nodes, n, dom.NfSpan()))
}
