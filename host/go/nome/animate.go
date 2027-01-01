package nome

import (
	"nome/animate"
	"nome/cascade"
	"nome/cascadeloop"
	"nome/conds"
	"nome/dom"
	"nome/keyframes"
	"nome/morph"
	"nome/port"
	"nome/resolvesheet"
	"nome/selectors"
	"nome/transit"
	"nome/vtime"
)

// animRun is a document's CSS animations and transitions at one render time
// (VT3, VT-127; VT4, VT-133): the render time as an exact rational, the
// timeline tree's node count (the keys, `am-keys`), and what the document's
// facts fold with -- the previous event group's ledger (none: the empty one)
// and the previous state's document at this group's start time (`snap`, the
// transitions' before-change style). The cascade answers in it: the ledger
// it folded, or missing when prev was wanted (`want`) or the snapshot was
// (`needSnap`) and nothing had made it yet. A facts run folds and animates
// nothing; a run with `use` folds nothing and animates that ledger.
type animRun struct {
	tn, td   int64
	fixed    int32
	gn, gd   int64
	prev     *animLedger
	want     bool
	facts    bool
	use      *animLedger
	snap     *Document
	needSnap bool
	folded   *animLedger
	missing  bool
	// cuts: how many of the previous state's animations and transitions
	// were running on an element this state no longer has (`tr-cuts`).
	cuts int32
}

// animLedger is a ledger and its names (`am-fold`), and the running
// transitions and their texts (`tr-fold`).
type animLedger struct {
	cells *port.Cells
	b     *port.Bytes
	tx    *port.Cells
	txb   *port.Bytes
}

func emptyLedger() *animLedger {
	return &animLedger{port.NewCells(), port.NewBytes(), port.NewCells(), port.NewBytes()}
}

// animBlock is one box's declaration block at the animation origin or the
// transition origin (`cw-animated`): the element, the pseudo-element (-1
// none) and the rank.
type animBlock struct {
	s    *Sheet
	el   int32
	want int32
	rank int32
}

// timeRational reads a plain time (a Time's text) as an exact rational.
func timeRational(text string) (int64, int64) {
	c := port.NewCells()
	if vtime.VtParse([]byte(text), 0, int32(len(text)), 0, 1, c, 0) != vtime.VrOk() {
		panic("vt-time: `" + text + "` is not a time")
	}
	return vtime.VtNum(c, 0), vtime.VtDen(c, 0)
}

// pseudoArenas are the `::before`, `::after` and `::marker` cascades the
// animation doors read.
func (e *Engine) pseudoArenas(d *Document) (*port.Cells, *port.Cells, *port.Cells) {
	return d.pseudoStyleCode(e, selectors.PsBefore()), d.pseudoStyleCode(e, selectors.PsAfter()),
		d.pseudoStyleCode(e, selectors.PsMarker())
}

// animates: can the document's parsed sheets animate or transition -- any
// `@keyframes` rule, `transition` declaration or `@starting-style` rule
// (VT-139)? The style attributes are sheets too.
func (d *Document) animates(kt *port.Cells) bool {
	if keyframes.KfRules(kt) > 0 {
		return true
	}
	for _, s := range d.sheets {
		if transit.TrSheetAny(s.Rules, s.Decls) == 1 || conds.CdAnyStarting(s.Applies) == 1 {
			return true
		}
	}
	for _, s := range d.inline {
		if transit.TrSheetAny(s.Rules, s.Decls) == 1 {
			return true
		}
	}
	return false
}

// animBlocks is the animation step between the two cascades (VT-127,
// VT-133): the document's `@keyframes`, its boxes' animation and transition
// facts, the ledger its run folds them into, and each animated box's
// declaration blocks at the run's time, parsed as a style attribute is.
// Nothing when the document can neither animate nor transition and its
// previous state ran no transition -- every document that does not animate,
// so those cascade once, as before.
func (e *Engine) animBlocks(d *Document) []animBlock {
	kt, kf, kd, kb := port.NewCells(), port.NewCells(), port.NewCells(), port.NewBytes()
	for _, s := range d.sheets {
		keyframes.KfSheet(kt, kf, kd, kb, s.Rules, s.Toks, s.Src, s.Applies, s.Owner,
			d.ords[s.Origin], s.Origin, d.cnames, d.ctext, d.princeSeen())
	}
	r := d.anim
	if !d.animates(kt) && (r.use == nil || transit.TrCount(r.use.tx) == 0) &&
		(r.prev == nil || (transit.TrCount(r.prev.tx) == 0 && animate.AmCount(r.prev.cells) == 0)) && !r.want {
		return nil
	}
	keyframes.KfFinish(kt, kb)
	c := d.cw
	keys := port.NewCells()
	animate.AmKeys(d.Nodes, d.anim.fixed, keys)
	pb, pa, pm := e.pseudoArenas(d)
	if r.use == nil {
		if r.want {
			r.missing = true
			return nil
		}
		old := r.prev
		if old == nil {
			old = emptyLedger()
		}
		facts, fb := port.NewCells(), port.NewBytes()
		animate.AmFacts(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
			pb, pa, pm, c[0], keys, facts, fb)
		f := emptyLedger()
		animate.AmFold(old.cells, old.b, facts, fb, r.gn, r.gd, f.cells, f.b)
		r.cuts = transit.TrCuts(old.cells, old.tx, c[0], keys, r.gn, r.gd)
		if !e.transitions(d, r, kt, kf, kd, kb, keys, old, f) {
			return nil
		}
		r.folded = f
		if r.facts {
			return nil
		}
		pb, pa, pm = e.pseudoArenas(d)
	}
	l := r.folded
	if r.use != nil {
		l = r.use
	}
	tv, tvb, used := port.NewCells(), port.NewBytes(), port.NewCells()
	transit.TrValues(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		pb, pa, pm, l.tx, l.txb, r.tn, r.td, tv, tvb)
	out, idx, vals := port.NewBytes(), port.NewCells(), port.NewCells()
	animate.AmBlocks(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		pb, pa, pm, kt, kf, kd, kb, l.cells, l.b, r.tn, r.td, tv, tvb, used, out, idx, vals)
	transit.TrBlocks(d.cnames, d.ctext, tv, tvb, used, out, idx)
	var blocks []animBlock
	for i := int32(0); i < port.CellsLen(idx)/5; i++ {
		at, size := port.CellsAt(idx, i*5+2), port.CellsAt(idx, i*5+3)
		s := &Sheet{Rules: port.NewCells(), Decls: port.NewCells(), Sels: port.NewCells(),
			Toks: port.NewCells(), Owner: port.NewCells(), Applies: port.NewCells(),
			Inline: true}
		src := port.NewBytes()
		s.at = resolvesheet.RbStyleAttr(out.V[at:at+size], src, s.Rules, s.Decls, s.Sels,
			s.Toks, d.cnames, d.ctext, d.princeSeen())
		if s.at < 0 {
			continue
		}
		s.Src = src.V
		rank := cascade.CcAnimationRank()
		if port.CellsAt(idx, i*5+4) == 1 {
			rank = cascade.CcTransitionRank()
		}
		blocks = append(blocks, animBlock{s, port.CellsAt(idx, i*5), port.CellsAt(idx, i*5+1), rank})
	}
	return blocks
}

// transitions folds the document's transitions into f (VT4, `nome.transit`):
// the facts, the before-change values off the previous state's document at
// the group's time (`snap`, asked for with `needSnap`), the after-change
// values with the animations at the group's time, the starting style where
// a box had no before-change style -- a cascade with the `@starting-style`
// rules (`cd-starting`), then the normal one again -- and the fold. False
// when the run must be retried with a snapshot.
func (e *Engine) transitions(d *Document, r *animRun, kt, kf, kd *port.Cells, kb *port.Bytes, keys *port.Cells, old, f *animLedger) bool {
	c := d.cw
	pb, pa, pm := e.pseudoArenas(d)
	facts, fb := port.NewCells(), port.NewBytes()
	transit.TrFacts(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		pb, pa, pm, c[0], keys, old.tx, facts, fb)
	if transit.TrFactsCount(facts) == 0 {
		return true
	}
	snap, sb := port.NewCells(), port.NewBytes()
	if r.snap != nil {
		s := r.snap
		skeys := port.NewCells()
		animate.AmKeys(s.Nodes, s.anim.fixed, skeys)
		sp, sa, sm := e.pseudoArenas(s)
		transit.TrSnap(s.style, s.styleIndex, s.Nodes, s.cnames, s.ctext, s.cdt, s.cw[3], s.cw[4],
			sp, sa, sm, s.cw[0], skeys, facts, snap, sb)
	} else if r.prev != nil {
		r.needSnap = true
		r.missing = true
		return false
	}
	// THE AFTER-CHANGE STYLE has the animations the before-change style
	// had, at the group's time (css-transitions-1 3: the before-change
	// style's animation-* values), not the ones this group starts.
	tv, tvb, used := port.NewCells(), port.NewBytes(), port.NewCells()
	aout, aidx, avals := port.NewBytes(), port.NewCells(), port.NewCells()
	animate.AmBlocks(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		pb, pa, pm, kt, kf, kd, kb, old.cells, old.b, r.gn, r.gd, tv, tvb, used, aout, aidx, avals)
	after, ab := port.NewCells(), port.NewBytes()
	transit.TrAfter(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		pb, pa, pm, facts, avals, aout, after, ab)
	st, stb := port.NewCells(), port.NewBytes()
	if transit.TrWantsStart(facts, snap) == 1 && d.startingAny() {
		saved := make([]*port.Cells, len(d.sheets))
		for i, s := range d.sheets {
			saved[i] = s.Applies
			a := port.NewCells()
			conds.CdStarting(s.Applies, a)
			s.Applies = a
		}
		e.cascadePass(d, nil)
		sp, sa, sm := e.pseudoArenas(d)
		transit.TrStart(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
			sp, sa, sm, facts, snap, st, stb)
		for i, s := range d.sheets {
			s.Applies = saved[i]
		}
		e.cascadePass(d, nil)
		pb, pa, pm = e.pseudoArenas(d)
	}
	transit.TrFold(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		pb, pa, pm, old.tx, old.txb, facts, fb, snap, sb, after, ab, st, stb, r.gn, r.gd, f.tx, f.txb)
	return true
}

// startingAny: has any sheet a `@starting-style` rule?
func (d *Document) startingAny() bool {
	for _, s := range d.sheets {
		if conds.CdAnyStarting(s.Applies) == 1 {
			return true
		}
	}
	return false
}

// animated hands the animation and transition blocks to a cascade after the
// style attributes (`cw-animated`).
func (d *Document) animated(c [11]*port.Cells, matches *port.Cells, blocks []animBlock) {
	for _, k := range blocks {
		s := k.s
		cascadeloop.CwAnimated(c[0], matches, c[2], c[3], c[4], c[5], d.cdt, s.Rules,
			s.Decls, s.Src, s.Toks, s.at, k.el, k.want, k.rank)
	}
}

// treeNodes is a built tree's node count: the keys' fixed range.
func treeNodes(t *TreeBuilder) int32 { return dom.NodeCount(t.nodes) }

// timeRun is the `time` setting's animation run (VT3): a document with a
// timeline and a `@keyframes` rule in its text or its timeline's has its
// animations started as its scene starts them -- the scene of a copy of
// the unmorphed tree, each earlier group's ledger folded from a document
// cascaded for its facts; any other document's start at 0, the base
// document's time (SPEC-VT 3.5).
func (e *Engine) timeRun(t *TreeBuilder, prepended bool) *animRun {
	at := Time{e.cfg.vtTime}
	c := &TreeBuilder{nodes: port.NewCells(), attrs: port.NewCells(), text: port.NewCells(),
		doc: t.doc, xml: t.xml, quirks: t.quirks, finished: true, src: t.src}
	morph.VtCopy(t.nodes, c.nodes)
	morph.VtCopy(t.attrs, c.attrs)
	morph.VtCopy(t.text, c.text)
	s := e.sceneOf(c, t.src, e.cfg.vtTimeline, prepended)
	if !s.has || s.refusal != "" {
		return baseRun(at.text)
	}
	se := s.engineFor(nil, frameNone)
	count := s.due(at)
	s.ledgersTo(se, count)
	return s.run(se, count, at, 0, false)
}

// baseRun is the run of a document with no timeline at time t: its own
// animations, every one started at 0 (SPEC-VT 3.5).
func baseRun(at string) *animRun {
	tn, td := timeRational(at)
	return &animRun{tn: tn, td: td, gd: 1}
}
