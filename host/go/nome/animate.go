package nome

import (
	"bytes"

	"nome/animate"
	"nome/cascadeloop"
	"nome/dom"
	"nome/keyframes"
	"nome/morph"
	"nome/port"
	"nome/resolvesheet"
	"nome/vtime"
)

// animRun is a document's CSS animations at one render time (VT3, VT-127):
// the render time as an exact rational, the timeline tree's node count (the
// keys, `am-keys`), and what the document's facts fold with -- the previous
// event group's ledger (none: the empty one) at this group's start time.
// The cascade answers in it: the ledger it folded, or missing when prev was
// wanted (`want`) and no cascade had folded it yet. A facts run folds and
// animates nothing.
type animRun struct {
	tn, td  int64
	fixed   int32
	gn, gd  int64
	prev    *animLedger
	want    bool
	facts   bool
	folded  *animLedger
	missing bool
}

// animLedger is a ledger and its names (`am-fold`).
type animLedger struct {
	cells *port.Cells
	b     *port.Bytes
}

// timeRational reads a plain time (a Time's text) as an exact rational.
func timeRational(text string) (int64, int64) {
	c := port.NewCells()
	if vtime.VtParse([]byte(text), 0, int32(len(text)), 0, 1, c, 0) != vtime.VrOk() {
		panic("vt-time: `" + text + "` is not a time")
	}
	return vtime.VtNum(c, 0), vtime.VtDen(c, 0)
}

// animBlocks is the animation step between the two cascades (VT-127): the
// document's `@keyframes`, its elements' animation facts, the ledger its run
// folds them into, and each animated element's declaration block at the
// run's time, parsed as a style attribute is. Nothing when the document has
// no `@keyframes` rule -- which is every document that does not animate, so
// those cascade once, as before.
func (e *Engine) animBlocks(d *Document) ([]*Sheet, []int32) {
	kt, kf, kd, kb := port.NewCells(), port.NewCells(), port.NewCells(), port.NewBytes()
	for _, s := range d.sheets {
		keyframes.KfSheet(kt, kf, kd, kb, s.Rules, s.Toks, s.Src, s.Applies, s.Owner,
			d.ords[s.Origin], s.Origin, d.cnames, d.ctext, d.princeSeen())
	}
	if keyframes.KfRules(kt) == 0 {
		return nil, nil
	}
	keyframes.KfFinish(kt, kb)
	c := d.cw
	keys, facts, fb := port.NewCells(), port.NewCells(), port.NewBytes()
	animate.AmKeys(d.Nodes, d.anim.fixed, keys)
	animate.AmFacts(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		c[0], keys, facts, fb)
	r := d.anim
	if r.want {
		r.missing = true
		return nil, nil
	}
	old := r.prev
	if old == nil {
		old = &animLedger{port.NewCells(), port.NewBytes()}
	}
	r.folded = &animLedger{port.NewCells(), port.NewBytes()}
	animate.AmFold(old.cells, old.b, facts, fb, r.gn, r.gd, r.folded.cells, r.folded.b)
	if r.facts {
		return nil, nil
	}
	ledger, lb := r.folded.cells, r.folded.b
	out, idx := port.NewBytes(), port.NewCells()
	n := animate.AmBlocks(d.style, d.styleIndex, d.Nodes, d.cnames, d.ctext, d.cdt, c[3], c[4],
		kt, kf, kd, kb, ledger, lb, d.anim.tn, d.anim.td, out, idx)
	var sheets []*Sheet
	var els []int32
	for i := int32(0); i < n; i++ {
		at, size := port.CellsAt(idx, i*3+1), port.CellsAt(idx, i*3+2)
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
		sheets = append(sheets, s)
		els = append(els, port.CellsAt(idx, i*3))
	}
	return sheets, els
}

// animated hands the animation blocks to a cascade after the style
// attributes, at the animation origin (`cw-animated`).
func (d *Document) animated(c [11]*port.Cells, matches *port.Cells, sheets []*Sheet, els []int32) {
	for k, s := range sheets {
		cascadeloop.CwAnimated(c[0], matches, c[2], c[3], c[4], c[5], d.cdt, s.Rules,
			s.Decls, s.Src, s.Toks, s.at, els[k])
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
	if !mentionsKeyframes(t.src) && (e.cfg.vtTimeline == nil ||
		!mentionsKeyframes([]byte(*e.cfg.vtTimeline))) {
		return baseRun(at.text)
	}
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
	s.ledgersTo(se, s.prevCount(count))
	return s.run(se, count, at, 0, false)
}

// mentionsKeyframes: does the text say `keyframes` in any case? The
// conservative test for whether a document can animate.
func mentionsKeyframes(b []byte) bool {
	return bytes.Contains(bytes.ToLower(b), []byte("keyframes"))
}

// baseRun is the run of a document with no timeline at time t: its own
// animations, every one started at 0 (SPEC-VT 3.5).
func baseRun(at string) *animRun {
	tn, td := timeRational(at)
	return &animRun{tn: tn, td: td, gd: 1}
}
