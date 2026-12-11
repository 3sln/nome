package main

// The cascade's loop, twice: the FULL WALK every host ran before HK.6 moved
// the loop into kin (D1104), and `nome.cascadeloop`, over the same sheets and
// the same document -- so `bb cascade` and `bb computed` hold the new path to
// the old one on every case, cell for cell, for the element and for every
// pseudo-element.
//
// THE FULL WALK IS THE HOSTS' `cascadeAs` AS IT WAS, and not the indexed one:
// every element against every rule of every sheet with `cc-collect-as`, the
// `style` attribute last, the writing mode and direction folded from the
// parent's (read off the winning declaration's TEXT, as `declText` joined it),
// then every declared property in the order the sheets declare it, with its
// overall, per-origin and per-layer winners -- and each pseudo-element its own
// walk with the element's mode and the same three kinds of winner. Nothing in it
// is shared with `nome.cascadeloop` but the kin it calls, which is the point.

import (
	"fmt"

	"nome/cascade"
	"nome/cascadeloop"
	"nome/computed"
	"nome/dom"
	"nome/logical"
	"nome/port"
	"nome/propname"
	"nome/selectors"
	"nome/sheet"
	"nome/values"
)

// cwSheet is one stylesheet as both walks take it.
type cwSheet struct {
	src                                      []byte
	rules, decls, sels, toks, owner, applies *port.Cells
	origin, ctx, tree                        int32
	// at: the rule `build-style` answered, for a `style` attribute.
	at int32
}

// cwPseudos are the pseudo-elements a host cascades, by code.
var cwPseudos = []int32{selectors.PsBefore(), selectors.PsAfter(),
	selectors.PsFirstLine(), selectors.PsFirstLetter(), selectors.PsMarker()}

// cwElements is every element in document order, shadow trees first under
// their host -- the hosts' `Elements`.
func cwElements(nodes *port.Cells, root int32) []int32 {
	var out []int32
	var walk func(int32)
	walk = func(n int32) {
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			out = append(out, n)
		}
		if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
			for c := dom.FirstChild(nodes, sh); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
				walk(c)
			}
		}
		for c := dom.FirstChild(nodes, n); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
			walk(c)
		}
	}
	walk(root)
	return out
}

// cwDeclText is the hosts' `declText`: each token's own bytes, a space where
// two are not adjacent, trimmed.
func cwDeclText(s cwSheet, d int32) string {
	from := sheet.DeclAt(s.decls, d, sheet.DfValue())
	to := sheet.DeclAt(s.decls, d, sheet.DfValueEnd())
	if from >= to {
		return ""
	}
	var b []byte
	prev := int32(-1)
	for i := from; i < to; i += 3 {
		if port.CellsAt(s.toks, i) >= 25 {
			continue
		}
		st := port.CellsAt(s.toks, i+1)
		en := st + port.CellsAt(s.toks, i+2)
		if prev >= 0 && st != prev {
			b = append(b, ' ')
		}
		b = append(b, s.src[st:en]...)
		prev = en
	}
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\n' || b[0] == '\r' || b[0] == '\f') {
		b = b[1:]
	}
	for len(b) > 0 {
		c := b[len(b)-1]
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' && c != '\f' {
			break
		}
		b = b[:len(b)-1]
	}
	return string(b)
}

// cwFullWalk is the hosts' cascade before HK.6: the style arena, indexed, and
// each pseudo-element's arena.
func cwFullWalk(sheets, inline []cwSheet, inlineEl []int32,
	ords map[int32]*port.Cells, nodes, attrs, text, slotof, reg *port.Cells,
	root int32) (*port.Cells, map[int32]*port.Cells) {
	docEl := root
	for c := dom.FirstChild(nodes, root); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
		if dom.NodeAt(nodes, c, dom.NfKind()) == dom.NkElement() {
			docEl = c
			break
		}
	}
	all := append(append([]cwSheet{}, sheets...), inline...)
	seen := map[int32]bool{}
	var props []int32
	for _, s := range all {
		for i := int32(0); i < sheet.DeclCount(s.decls); i++ {
			p := sheet.DeclAt(s.decls, i, sheet.DfProp())
			if p == -1 || seen[p] {
				continue
			}
			seen[p] = true
			props = append(props, p)
		}
	}
	for _, p := range append([]int32{}, props...) {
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
				props = append(props, q)
			}
		}
	}
	inlineOf := map[int32]int{}
	for k, el := range inlineEl {
		inlineOf[el] = k
	}
	wmRow := propname.PropertyRow([]byte("writing-mode"), 0, 12)
	dirRow := propname.PropertyRow([]byte("direction"), 0, 9)
	wmOf, dirOf := map[int32]int32{}, map[int32]int32{}
	wideOf := func(w int32, cand *port.Cells) int32 {
		decl := cascade.CandAt(cand, w, cascade.CfDecl())
		s := all[cascade.CandAt(cand, w, cascade.CfSheet())]
		return values.DeclWide(s.src, s.toks,
			sheet.DeclAt(s.decls, decl, sheet.DfValue()),
			sheet.DeclAt(s.decls, decl, sheet.DfValueEnd()),
			sheet.DeclAt(s.decls, decl, sheet.DfProp()))
	}
	add := func(style *port.Cells, el, row, origin, overall, w int32,
		cand *port.Cells) {
		computed.SvAdd(style, el, row, origin, overall,
			cascade.CandAt(cand, w, cascade.CfSheet()),
			cascade.CandAt(cand, w, cascade.CfDecl()), wideOf(w, cand),
			cascade.CandAt(cand, w, cascade.CfRank()))
	}
	collect := func(el, want int32) *port.Cells {
		cand := port.NewCells()
		for i, s := range sheets {
			cascade.CcCollectAs(cand, s.rules, s.decls, s.sels, nodes, attrs,
				text, s.src, s.toks, port.NewCells(), s.owner, ords[s.origin],
				s.applies, el, docEl, slotof, reg, s.tree, int32(i), s.origin,
				s.ctx, want)
		}
		if k, ok := inlineOf[el]; ok && want < 0 {
			cascade.CcInline(cand, inline[k].rules, inline[k].decls,
				inline[k].at, int32(len(sheets)+k), 0)
		}
		return cand
	}
	// winners writes one element's rows: each declared property's overall
	// winner, and its per-origin and per-layer winners when they can be read.
	// D1616 (B21 ST4 (b)): `cv-specified` reads past the overall winner only
	// when that winner is `revert` or `revert-layer`, so the cascade writes
	// the origin and rank rows of that (element, property) alone. The wide
	// keyword is read here off the winning declaration's own tokens
	// (`decl-wide`), not off anything `nome.cascadeloop` wrote.
	winners := func(style *port.Cells, el int32, cand *port.Cells) {
		for _, row := range props {
			w := cascade.CcWinner(cand, row)
			if w < 0 {
				continue
			}
			add(style, el, row, cascade.CandAt(cand, w, cascade.CfOrigin()),
				1, w, cand)
			if wk := wideOf(w, cand); wk != values.WkRevert() &&
				wk != values.WkRevertLayer() {
				continue
			}
			for o := int32(0); o <= cascade.OrAuthor(); o++ {
				if w := cascade.CcWinnerIn(cand, row, o); w >= 0 {
					add(style, el, row, o, 0, w, cand)
				}
			}
			for i := int32(0); i < cascade.CandCount(cand); i++ {
				if cascade.CandAt(cand, i, cascade.CfProp()) != row {
					continue
				}
				k := cascade.CandAt(cand, i, cascade.CfRank())
				if cascade.CcWinnerAt(cand, row, k) != i {
					continue
				}
				add(style, el, row, cascade.CandAt(cand, i, cascade.CfOrigin()),
					2, i, cand)
			}
		}
	}
	els := cwElements(nodes, root)
	style := port.NewCells()
	for _, el := range els {
		cand := collect(el, -1)
		// The FLAT parent's mode and direction (D1646, CSS Scoping 1 2.2):
		// a slotted element inherits from its slot, a shadow root's own
		// child from its host. `cwElements` walks a shadow tree before the
		// light children its slots take, so the parent is folded first.
		parent := dom.FlatParent(nodes, el)
		mode, dir := wmOf[parent], dirOf[parent]
		if w := cascade.CcWinner(cand, wmRow); w >= 0 {
			mode = wmCode(cwDeclText(all[cascade.CandAt(cand, w,
				cascade.CfSheet())], cascade.CandAt(cand, w, cascade.CfDecl())))
		}
		if w := cascade.CcWinner(cand, dirRow); w >= 0 {
			dir = dirCode(cwDeclText(all[cascade.CandAt(cand, w,
				cascade.CfSheet())], cascade.CandAt(cand, w, cascade.CfDecl())))
		}
		wmOf[el], dirOf[el] = mode, dir
		cascade.CcFoldLogical(cand, mode, dir)
		winners(style, el, cand)
	}
	pseudo := map[int32]*port.Cells{}
	for _, code := range cwPseudos {
		ps := port.NewCells()
		for _, el := range els {
			cand := collect(el, code)
			cascade.CcFoldLogical(cand, wmOf[el], dirOf[el])
			// AND ITS PER-ORIGIN AND PER-LAYER WINNERS (B5), which a
			// `revert` on the pseudo-element rolls back through.
			winners(ps, el, cand)
		}
		pseudo[code] = ps
	}
	return style, pseudo
}

// cwLoop is the arenas `nome.cascadeloop` leaves, as a host holds them.
type cwLoop struct {
	c      [11]*port.Cells
	cdt    *port.Bytes
	style  *port.Cells
	index  *port.Cells
	pseudo map[int32]*port.Cells
}

// cwLoopRun is `nome.cascadeloop` over the same input, as every host calls it.
func cwLoopRun(sheets, inline []cwSheet, inlineEl []int32,
	ords map[int32]*port.Cells, nodes, attrs, text, slotof, reg *port.Cells,
	root int32) cwLoop {
	return cwLoopFrom(nil, sheets, inline, inlineEl, ords, nodes, attrs, text,
		slotof, reg, root)
}

// cwLoopFrom is that over the arenas of an earlier run (nil for none), whose
// kept matches a sheet with the same stamp replays (D1108).
func cwLoopFrom(prev *cwLoop, sheets, inline []cwSheet, inlineEl []int32,
	ords map[int32]*port.Cells, nodes, attrs, text, slotof, reg *port.Cells,
	root int32) cwLoop {
	var l cwLoop
	c := &l.c
	for i := range c {
		c[i] = port.NewCells()
	}
	if prev != nil {
		c[9], c[10] = prev.c[9], prev.c[10]
	}
	l.cdt = port.NewBytes()
	n := cascadeloop.CwBegin(c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7],
		l.cdt, c[8], c[9], c[10], nodes, attrs, text, root)
	for _, s := range sheets {
		cascadeloop.CwSheet(c[0], c[1], c[2], c[3], c[4], c[5], l.cdt, c[8],
			c[9], c[10], s.rules,
			s.decls, s.sels, s.src, s.toks, s.owner, ords[s.origin], s.applies,
			nodes, attrs, text, slotof, reg, port.NewCells(), s.tree, s.origin, s.ctx, 0, n)
	}
	for k, s := range inline {
		cascadeloop.CwInline(c[0], c[1], c[2], c[3], c[4], c[5], l.cdt, s.rules,
			s.decls, s.src, s.toks, s.at, inlineEl[k])
	}
	l.style, l.index = port.NewCells(), port.NewCells()
	cascadeloop.CwCascade(c[0], c[1], c[2], c[3], c[4], c[5], c[7], c[6],
		nodes, l.style, l.index)
	l.pseudo = map[int32]*port.Cells{}
	for _, code := range cwPseudos {
		ps := port.NewCells()
		cascadeloop.CwPseudo(c[0], c[1], c[2], c[3], c[4], c[5], c[7], c[6],
			ps, code)
		l.pseudo[code] = ps
	}
	return l
}

// cwInlineOf builds every `style` attribute of the document as the hosts do,
// in document order.
func cwInlineOf(nodes, attrs, text *port.Cells, root int32) ([]cwSheet, []int32) {
	var out []cwSheet
	var els []int32
	for _, el := range cwElements(nodes, root) {
		if is := inlineStyleOf(nodes, attrs, text, el); is != nil {
			out = append(out, cwSheet{src: is.Src, rules: is.Rules,
				decls: is.Decls, sels: is.Sels, toks: is.Toks, owner: is.Owner,
				applies: is.Applies, origin: cascade.OrAuthor(), at: is.At})
			els = append(els, el)
		}
	}
	return out, els
}

// cwCompare runs both walks and answers "" when every arena agrees cell for
// cell, else where the first difference is.
func cwCompare(sheets []cwSheet, ords map[int32]*port.Cells,
	nodes, attrs, text, slotof, reg *port.Cells, root int32) string {
	inline, inlineEl := cwInlineOf(nodes, attrs, text, root)
	fs, fp := cwFullWalk(sheets, inline, inlineEl, ords, nodes, attrs, text,
		slotof, reg, root)
	// TWICE, THE SECOND TIME OVER THE FIRST'S KEPT MATCHES (D1108): what a
	// re-cascade of the same document replays must be what it matched.
	var prev *cwLoop
	for pass := 0; pass < 2; pass++ {
		l := cwLoopFrom(prev, sheets, inline, inlineEl, ords, nodes, attrs, text,
			slotof, reg, root)
		prev = &l
		// THE ROWS THE ARENA ENCODES, NOT ITS LAYOUT (D1624): the loop packs
		// the element arena (`sv-pack`, a row its element and where its seven
		// other cells are), so it is read back row by row through `sv-at`,
		// the one reader every host uses, and held to the full walk's dense
		// rows, field for field, in the same row order.
		dense := port.NewCells()
		computed.SvUnpack(l.style, dense)
		if d := cwDiff(fs, dense); d != "" {
			return fmt.Sprintf("pass %d, the element arena: %s", pass+1, d)
		}
		for _, code := range cwPseudos {
			if d := cwDiff(fp[code], l.pseudo[code]); d != "" {
				return fmt.Sprintf("pass %d, pseudo-element %d's arena: %s",
					pass+1, code, d)
			}
		}
	}
	return ""
}

func cwDiff(a, b *port.Cells) string {
	if port.CellsLen(a) != port.CellsLen(b) {
		return fmt.Sprintf("%d cells, not %d", port.CellsLen(b), port.CellsLen(a))
	}
	for i := int32(0); i < port.CellsLen(a); i++ {
		if port.CellsAt(a, i) != port.CellsAt(b, i) {
			return fmt.Sprintf("cell %d is %d, not %d", i, port.CellsAt(b, i),
				port.CellsAt(a, i))
		}
	}
	return ""
}

// cwRows counts the rows both walks wrote, for the gate's line.
func cwRows(c *port.Cells) int32 {
	return computed.SvCount(c)
}
