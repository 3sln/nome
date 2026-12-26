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
	"nome/props"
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

// cwBatchPseudos are the pseudo-elements a batched cascade's kept matches
// must answer as the whole list's do: the five a host cascades, the two
// footnote ones and `::placeholder` (generated content's `cw-pseudo-at`).
var cwBatchPseudos = []int32{selectors.PsBefore(), selectors.PsAfter(),
	selectors.PsFirstLine(), selectors.PsFirstLetter(), selectors.PsMarker(),
	selectors.PsFootnoteCall(), selectors.PsFootnoteMarker(),
	selectors.PsPlaceholder()}

// cwLoopBatched is `nome.cascadeloop` a batch of `batch` positions at a time
// (EW10, D1912), as every host's batched cascade calls it.
func cwLoopBatched(sheets, inline []cwSheet, inlineEl []int32,
	ords map[int32]*port.Cells, nodes, attrs, text, slotof, reg *port.Cells,
	root, batch int32) cwLoop {
	var l cwLoop
	c := &l.c
	for i := range c {
		c[i] = port.NewCells()
	}
	var b [7]*port.Cells
	for i := range b {
		b[i] = port.NewCells()
	}
	l.cdt = port.NewBytes()
	cascadeloop.CwBegin(c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7],
		l.cdt, c[8], c[9], c[10], nodes, attrs, text, root)
	cascadeloop.CwBatchBegin(b[6], b[0], c[9], nodes, batch)
	for _, s := range sheets {
		cascadeloop.CwSheetFacts(c[2], c[3], c[4], c[5], l.cdt, c[8], b[6],
			s.rules, s.decls, s.src, s.toks, s.owner, ords[s.origin], s.applies,
			s.tree, s.origin, s.ctx)
	}
	for k, s := range inline {
		cascadeloop.CwInline(c[0], b[0], c[2], c[3], c[4], c[5], l.cdt, s.rules,
			s.decls, s.src, s.toks, s.at, inlineEl[k])
	}
	l.style, l.index = port.NewCells(), port.NewCells()
	n := cascadeloop.CwBatchesBegin(c[0], c[5], b[0], b[3], l.style)
	for lo := int32(0); lo < n; {
		hi := cascadeloop.CwBatchEnd(c[0], nodes, b[6], lo)
		for w, s := range sheets {
			cascadeloop.CwSheetRange(c[0], b[1], c[2], b[6], s.rules, s.decls,
				s.sels, s.src, s.toks, s.applies, nodes, attrs, text, slotof, reg,
				port.NewCells(), s.tree, s.origin, int32(w), lo, hi)
		}
		lo = cascadeloop.CwBatch(c[0], c[1], c[2], c[3], c[4], c[5], c[6], nodes,
			b[1], b[2], b[0], b[6], b[3], b[4], b[5], l.style, lo, hi)
	}
	cascadeloop.CwBatchesEnd(c[0], c[1], c[7], c[6], nodes, b[6], b[0], b[1],
		b[2], b[3], b[4], b[5], l.style, l.index)
	l.pseudo = map[int32]*port.Cells{}
	for _, code := range cwBatchPseudos {
		ps := port.NewCells()
		if cascadeloop.CwPseudoDropped(b[6], code) == 1 {
			// D1913: A FOOTNOTE ONE WHOSE MATCHES WERE DROPPED, matched again
			// a batch at a time for itself alone, as a host does.
			for lo := int32(0); lo < n; {
				hi := cascadeloop.CwBatchEnd(c[0], nodes, b[6], lo)
				for w, s := range sheets {
					cascadeloop.CwSheetRange(c[0], b[1], c[2], b[6], s.rules, s.decls,
						s.sels, s.src, s.toks, s.applies, nodes, attrs, text, slotof, reg,
						port.NewCells(), s.tree, s.origin, int32(w), lo, hi)
				}
				lo = cascadeloop.CwPseudoBatch(c[0], b[1], b[2], c[2], c[3], c[4], c[5],
					c[6], ps, code, lo, hi)
			}
		} else {
			cascadeloop.CwPseudo(c[0], c[1], c[2], c[3], c[4], c[5], c[7], c[6],
				ps, code)
		}
		l.pseudo[code] = ps
	}
	return l
}

// cwFloated is every element with a `float` style row, by position.
func cwFloated(l cwLoop) []int32 {
	dense := port.NewCells()
	computed.SvUnpack(l.style, dense)
	seen := map[int32]bool{}
	var out []int32
	for r := int32(0); r < computed.SvCount(dense); r++ {
		if computed.SvAt(dense, r, computed.VfProp()) == props.PropFloat() {
			el := computed.SvAt(dense, r, computed.VfEl())
			if p := cascadeloop.CwPosOf(l.c[0], el); p >= 0 && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// cwBatchCompare holds a batched cascade to the whole list's, arena for
// arena and cell for cell: the packed style arena and its index, the writing
// modes, the declaration rows, facts and texts, the property order, the
// `@page` candidates and every pseudo-element's arena. "" when they agree.
func cwBatchCompare(whole cwLoop, sheets, inline []cwSheet, inlineEl []int32,
	ords map[int32]*port.Cells, nodes, attrs, text, slotof, reg *port.Cells,
	root int32) string {
	for _, code := range cwBatchPseudos {
		if whole.pseudo[code] == nil {
			ps := port.NewCells()
			cascadeloop.CwPseudo(whole.c[0], whole.c[1], whole.c[2], whole.c[3],
				whole.c[4], whole.c[5], whole.c[7], whole.c[6], ps, code)
			whole.pseudo[code] = ps
		}
	}
	for _, batch := range []int32{1, 2, 3, 7} {
		l := cwLoopBatched(sheets, inline, inlineEl, ords, nodes, attrs, text,
			slotof, reg, root, batch)
		named := []struct {
			name string
			a, b *port.Cells
		}{{"style", whole.style, l.style}, {"style index", whole.index, l.index},
			{"writing modes", whole.c[6], l.c[6]}, {"declaration rows", whole.c[2], l.c[2]},
			{"declaration facts", whole.c[3], l.c[3]}, {"fact starts", whole.c[4], l.c[4]},
			{"property order", whole.c[5], l.c[5]}, {"page candidates", whole.c[8], l.c[8]}}
		for _, x := range named {
			if d := cwDiff(x.a, x.b); d != "" {
				return fmt.Sprintf("batches of %d, the %s: %s", batch, x.name, d)
			}
		}
		if string(whole.cdt.V) != string(l.cdt.V) {
			return fmt.Sprintf("batches of %d, the declaration texts differ", batch)
		}
		for _, code := range cwBatchPseudos {
			if d := cwDiff(whole.pseudo[code], l.pseudo[code]); d != "" {
				return fmt.Sprintf("batches of %d, pseudo-element %d's arena: %s",
					batch, code, d)
			}
		}
		// D1913: AND WHAT GENERATED CONTENT ASKS OF THE KEPT MATCHES -- a
		// footnote pseudo-element's rows for one element (`cw-pseudo-at`) --
		// the whole list's for every element with a `float` row.
		for _, p := range cwFloated(whole) {
			for _, code := range []int32{selectors.PsFootnoteCall(), selectors.PsFootnoteMarker()} {
				a, z := port.NewCells(), port.NewCells()
				cascadeloop.CwPseudoAt(whole.c[0], whole.c[1], whole.c[2], whole.c[3],
					whole.c[4], whole.c[5], whole.c[7], whole.c[6], a, code, p)
				cascadeloop.CwPseudoAt(l.c[0], l.c[1], l.c[2], l.c[3], l.c[4], l.c[5],
					l.c[7], l.c[6], z, code, p)
				if d := cwDiff(a, z); d != "" {
					return fmt.Sprintf("batches of %d, position %d's pseudo-element %d: %s",
						batch, p, code, d)
				}
			}
		}
	}
	return ""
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
		// EW10 (D1912): AND A BATCH AT A TIME, every arena the whole list's.
		if pass == 0 {
			if d := cwBatchCompare(l, sheets, inline, inlineEl, ords, nodes, attrs,
				text, slotof, reg, root); d != "" {
				return d
			}
		}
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
