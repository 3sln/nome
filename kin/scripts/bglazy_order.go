// `bb bglazy`'s box-order probe (D1667, BG2b-2): copied into the Go host's
// `nome` package by kin/scripts/bglazy, never into a release build. It sets
// `boxOrderProbe`, which `Document.BoxTree` calls on the finished box tree, to
// RENUMBER the boxes (`boxtree.BtPermute`) the way BoxOrder says:
//
//	""            nothing (the reference render)
//	"hosts"       every expanded shadow host's descendant boxes to the end of
//	              the arena, host by host -- BG2b's box mark (D1660's experiment)
//	"subtree:S"   the descendants of three boxes with children, picked by
//	              seed S, to the end
//	"shuffle:S"   every box a new number, a permutation picked by seed S
//
// Box numbers carry no document order -- the rank does (`boxtree.BxRank`) --
// so no mode may change a byte of any PDF.

package nome

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"nome/boxtree"
	"nome/cascadeloop"
	"nome/computed"
	"nome/dom"
	"nome/expand"
	"nome/lazy"
	"nome/port"
)

// BoxOrder is the probe's mode, read on every box tree built.
var BoxOrder string

// BoxOrderMoved counts the boxes the last renumbering gave a new number, so a
// gate can tell a case the mode reached from one it did not.
var BoxOrderMoved int

// BoxMarkCheck (D1678, BG2b-3): when set, every box tree the lazy render
// builds is checked -- each held host's boxes and child runs a contiguous
// block above the box mark, the blocks in order and ending the arenas, read
// off the arenas by walking each host's subtree; and the arena the eager walk
// builds, with every held host's descendants moved last (`bt-descendants-last`,
// D1667), the same box for box, rank for rank and child list for child list.
// BoxMarkHeld names the hosts held (tag names, in mark order), BoxMarkSizes
// their sizes, BoxMarkFail what failed.
var (
	BoxMarkCheck bool
	BoxMarkHeld  []string
	BoxMarkSizes []string
	BoxMarkFail  []string
	// BoxMarkCascade (D1679): each candidate host's share of the node arena,
	// the cascade's element list and the style arena.
	BoxMarkCascade []string
	// BoxMarkGenerated (D1683): each candidate host's share of the generated
	// nodes and generated style rows; HostSumChecked / HostSumDiffer what
	// `gn-generate-at`'s check compared of the host summaries with the whole
	// walk and how much differed, HostSumRecords the summaries by kind.
	BoxMarkGenerated []string
	HostSumChecked   int32
	HostSumDiffer    int32
	HostSumRecords   [4]int
)

// checkGenerated (D1683, BG2c): every generated node and every generated style
// row of a candidate host's block comes after every outer one, the hosts'
// blocks back to back in the element list's order. A generated node's owner is
// read off the tree, not the generation: up its parents to a node the document
// had before (a wrapper's element, a split text's element), or, for a detached
// chain, the element whose slot in `pgen` names the chain's head.
func checkGenerated(d *Document, genFrom int32, owner func(int32) int32,
	runs func(string, []int32) map[int32]int, fail func(string, ...interface{})) {
	nn := dom.NodeCount(d.Nodes)
	pgen := d.pgen
	if pgen == nil || genFrom >= nn {
		return
	}
	head := map[int32]int32{}
	stride, size := boxtree.PgStride(), boxtree.PgSize()
	for el := int32(0); el*stride < port.CellsLen(pgen) && el < genFrom; el++ {
		for slot := int32(0); slot < boxtree.PgWrappers(); slot++ {
			at := el*stride + slot*size + 2
			if at >= port.CellsLen(pgen) {
				continue
			}
			for c := port.CellsAt(pgen, at) - 1; c >= genFrom && c < nn; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
				head[c] = el
			}
		}
		for slot := int32(0); slot < 3; slot++ {
			at := el*stride + boxtree.PgWrappers()*size + slot
			if at < port.CellsLen(pgen) {
				if w := port.CellsAt(pgen, at) - 1; w >= genFrom {
					head[w] = el
				}
			}
		}
	}
	origin := func(g int32) int32 {
		for at := g; at >= 0; {
			if at < genFrom {
				return at
			}
			if el, ok := head[at]; ok {
				return el
			}
			at = dom.NodeAt(d.Nodes, at, dom.NfParent())
		}
		return -2
	}
	blockOf := func(g int32) int32 {
		o := origin(g)
		if o == -2 {
			return -2
		}
		return owner(o)
	}
	var gnodes []int32
	unknown := 0
	for g := genFrom; g < nn; g++ {
		b := blockOf(g)
		if b == -2 {
			unknown++
			continue
		}
		gnodes = append(gnodes, b)
	}
	ns := runs("the generated nodes", gnodes)
	var grows []int32
	for r := int32(0); r < computed.SvCount(d.style); r++ {
		el := computed.SvAt(d.style, r, computed.VfEl())
		if el < genFrom || el >= nn {
			continue
		}
		if b := blockOf(el); b != -2 {
			grows = append(grows, b)
		}
	}
	rs := runs("the generated style rows", grows)
	lm := d.lazyMarks
	for i := int32(0); i+2 < port.CellsLen(lm); i += 3 {
		h := port.CellsAt(lm, i)
		if owner(h) >= 0 {
			continue
		}
		BoxMarkGenerated = append(BoxMarkGenerated, fmt.Sprintf("%s generated nodes %d of %d, generated style rows %d of %d (%d unowned)",
			d.TagName(h), ns[h], len(gnodes), rs[h], len(grows), unknown))
	}
	// THE SUMMARIES: the check's tally, and the records by kind.
	if hs := d.hostSums; hs != nil && port.CellsLen(hs) >= 2 {
		HostSumChecked += port.CellsAt(hs, 0)
		HostSumDiffer += port.CellsAt(hs, 1)
		for at := int32(2); at+1 < port.CellsLen(hs); at += 2 + port.CellsAt(hs, at+1) {
			if k := port.CellsAt(hs, at); k >= 1 && k <= 3 {
				HostSumRecords[k]++
			}
		}
		if port.CellsAt(hs, 1) != 0 {
			fail("%d of %d host-summary comparisons differ from the whole walk", port.CellsAt(hs, 1), port.CellsAt(hs, 0))
		}
	}
}

// checkCascadeMarks (D1679): each candidate host's flat descendants -- the
// elements under it through shadow roots and light children -- are one block of
// the cascade's element list after every outer element, and their style rows one
// block after every outer element's (generated content's rows, made later,
// follow). Read off the element list and the style arena, against owners walked
// up the tree.
func checkCascadeMarks(d *Document, fail func(string, ...interface{})) {
	lm := d.lazyMarks
	if lm == nil || port.CellsLen(lm) == 0 || d.cw[0] == nil {
		return
	}
	cand := map[int32]bool{}
	byRoot := map[int32]int32{}
	genFrom := int32(0)
	for i := int32(0); i+2 < port.CellsLen(lm); i += 3 {
		h := port.CellsAt(lm, i)
		if past := port.CellsAt(lm, i+2); past > genFrom {
			genFrom = past
		}
		cand[h] = true
		if sh := dom.NodeAt(d.Nodes, h, dom.NfShadow()); sh >= 0 {
			byRoot[sh] = h
		}
	}
	nn := dom.NodeCount(d.Nodes)
	owner := func(n int32) int32 {
		got := int32(-1)
		for at := n; at >= 0 && at < nn; {
			up := dom.NodeAt(d.Nodes, at, dom.NfParent())
			if h, ok := byRoot[at]; ok && up < 0 {
				up = h
			}
			if up >= 0 && cand[up] {
				got = up
			}
			at = up
		}
		return got
	}
	runs := func(what string, seq []int32) map[int32]int {
		size := map[int32]int{}
		done := map[int32]bool{}
		prev, outerDone := int32(-1), false
		for _, o := range seq {
			if o < 0 {
				if outerDone {
					fail("%s: an outer element after a host's block", what)
					return size
				}
				continue
			}
			outerDone = true
			if o != prev {
				if done[o] {
					fail("%s: host %d's block is split", what, o)
					return size
				}
				done[prev] = true
				prev = o
			}
			size[o]++
		}
		return size
	}
	cel := d.cw[0]
	var pos []int32
	for p := int32(0); p < cascadeloop.CwElCount(cel); p++ {
		pos = append(pos, owner(cascadeloop.CwElAt(cel, p)))
	}
	ps := runs("the element list", pos)
	var rows []int32
	gen := int32(0)
	for r := int32(0); r < computed.SvCount(d.style); r++ {
		el := computed.SvAt(d.style, r, computed.VfEl())
		if el >= genFrom {
			gen++
			continue
		}
		rows = append(rows, owner(el))
	}
	rs := runs("the style arena", rows)
	checkGenerated(d, genFrom, owner, runs, fail)
	for i := int32(0); i+2 < port.CellsLen(lm); i += 3 {
		h := port.CellsAt(lm, i)
		if owner(h) >= 0 {
			continue // inside another host's block: counted with it
		}
		BoxMarkCascade = append(BoxMarkCascade, fmt.Sprintf("%s nodes %d of %d, elements %d of %d, style rows %d of %d (+%d generated)",
			d.TagName(h), port.CellsAt(lm, i+2)-port.CellsAt(lm, i+1), nn, ps[h], len(pos), rs[h], len(rows), gen))
	}
}

func checkBoxMarks(d *Document) {
	if d.lazyMarks == nil || d.xr == nil {
		return
	}
	fail := func(f string, a ...interface{}) { BoxMarkFail = append(BoxMarkFail, fmt.Sprintf(f, a...)) }
	// The last box tree built is the one reported (a document with
	// container queries builds one a round).
	BoxMarkHeld, BoxMarkSizes, BoxMarkCascade, BoxMarkGenerated = nil, nil, nil, nil
	checkCascadeMarks(d, fail)
	disp, pgen := d.disp, d.pgen
	t, r := d.used()
	root := d.DocumentElement()
	// THE LAZY WALK again, on fresh arenas: what BoxTree built before the
	// multicol and order fix-ups ran over it.
	lb, lk, marks := port.NewCells(), port.NewCells(), port.NewCells()
	lroot := lazy.LzBoxTree(lb, lk, d.Nodes, d.SlotOf, d.Text, disp, pgen, root,
		d.xr, d.Attrs, t, r, marks)
	st := boxtree.BtMarkStride()
	hosts := port.CellsLen(marks) / st
	if hosts == 0 {
		return
	}
	at := func(k, f int32) int32 { return port.CellsAt(marks, k*st+f) }
	n := boxtree.BxCount(lb)
	nk := port.CellsLen(lk)
	// THE BLOCKS, read off the arenas: each host's subtree walked from its
	// box. Its boxes must be exactly [base, base+count), its runs inside
	// [kbase, kbase+kc), the blocks back to back and the last ending both
	// arenas; no outer box may have a child above the mark.
	nouter := at(0, 3)
	kouter := at(0, 5)
	isHost := map[int32]bool{}
	for k := int32(0); k < hosts; k++ {
		isHost[at(k, 1)] = true
	}
	for b := int32(0); b < nouter; b++ {
		if isHost[b] {
			continue
		}
		for c := int32(0); c < boxtree.BxAt(lb, b, boxtree.BfCount()); c++ {
			if kid := boxtree.BxKid(lb, lk, b, c); kid >= nouter {
				fail("outer box %d has child %d above the box mark %d", b, kid, nouter)
			}
		}
		if f := boxtree.BxAt(lb, b, boxtree.BfFirst()); boxtree.BxAt(lb, b, boxtree.BfCount()) > 0 && f+boxtree.BxAt(lb, b, boxtree.BfCount()) > kouter {
			fail("outer box %d's run %d.. is above the child mark %d", b, f, kouter)
		}
	}
	for k := int32(0); k < hosts; k++ {
		el, hb, base, cnt, kb, kc := at(k, 0), at(k, 1), at(k, 3), at(k, 4), at(k, 5), at(k, 6)
		BoxMarkHeld = append(BoxMarkHeld, d.TagName(el))
		if k+1 < hosts && (at(k+1, 3) != base+cnt || at(k+1, 5) != kb+kc) {
			fail("host %d's block [%d,%d) / [%d,%d) is not followed by the next one's", el, base, base+cnt, kb, kb+kc)
		}
		if k+1 == hosts && (base+cnt != n || kb+kc != nk) {
			fail("the last host's block ends at box %d / cell %d, the arenas at %d / %d", base+cnt, kb+kc, n, nk)
		}
		seen := map[int32]bool{}
		stack := []int32{hb}
		for len(stack) > 0 {
			b := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cn := boxtree.BxAt(lb, b, boxtree.BfCount())
			if f := boxtree.BxAt(lb, b, boxtree.BfFirst()); cn > 0 && (f < kb || f+cn > kb+kc) {
				fail("host %d: box %d's run [%d,%d) is outside its block [%d,%d)", el, b, f, f+cn, kb, kb+kc)
			}
			for c := int32(0); c < cn; c++ {
				kid := boxtree.BxKid(lb, lk, b, c)
				if !seen[kid] {
					seen[kid] = true
					stack = append(stack, kid)
				}
			}
		}
		for b := range seen {
			if b < base || b >= base+cnt {
				fail("host %d: descendant box %d is outside its block [%d,%d)", el, b, base, base+cnt)
			}
		}
		BoxMarkSizes = append(BoxMarkSizes, fmt.Sprintf("%s boxes %d of %d (%d in its tree), child cells %d of %d",
			d.TagName(el), cnt, n, len(seen), kc, nk))
	}
	// THE ORACLE: the eager walk, every held host's descendants moved last.
	eb, ek := port.NewCells(), port.NewCells()
	eroot := boxtree.BtBuild(eb, ek, port.NewCells(), port.NewCells(), port.NewCells(),
		d.Nodes, d.SlotOf, d.Text, disp, pgen, root)
	if boxtree.BxCount(eb) != n {
		fail("the eager walk makes %d boxes, the lazy one %d", boxtree.BxCount(eb), n)
		return
	}
	// Each held host's ALLOCATION RUN in the eager walk -- its descendants
	// and the boxes its walk made and dropped (white space a table fix-up
	// left out) -- starts where its first lazy box ranks, and moves last.
	order := port.NewCells()
	inBlock := make([]bool, n)
	for k := int32(0); k < hosts; k++ {
		from := boxtree.BxRank(lb, at(k, 3))
		for y := int32(0); y < at(k, 4); y++ {
			inBlock[from+y] = true
		}
	}
	for b := int32(0); b < n; b++ {
		if !inBlock[b] {
			port.CellsPush(order, b)
		}
	}
	for k := int32(0); k < hosts; k++ {
		from := boxtree.BxRank(lb, at(k, 3))
		for y := int32(0); y < at(k, 4); y++ {
			port.CellsPush(order, from+y)
		}
	}
	eroot = boxtree.BtPermute(eb, ek, order, eroot)
	if eroot != lroot {
		fail("root box %d eager, %d lazy", eroot, lroot)
	}
	for b := int32(0); b < n; b++ {
		for _, f := range []int32{boxtree.BfEl(), boxtree.BfOuter(), boxtree.BfInner(),
			boxtree.BfMarker(), boxtree.BfCount(), boxtree.BfSplit()} {
			if boxtree.BxAt(eb, b, f) != boxtree.BxAt(lb, b, f) {
				fail("box %d field %d: %d eager, %d lazy", b, f, boxtree.BxAt(eb, b, f), boxtree.BxAt(lb, b, f))
			}
		}
		if boxtree.BxRank(eb, b) != boxtree.BxRank(lb, b) || boxtree.BxRanked(eb, b) != boxtree.BxRanked(lb, b) {
			fail("box %d: rank %d / %d eager, %d / %d lazy", b, boxtree.BxRank(eb, b),
				boxtree.BxRanked(eb, b), boxtree.BxRank(lb, b), boxtree.BxRanked(lb, b))
		}
		for c := int32(0); c < boxtree.BxAt(lb, b, boxtree.BfCount()); c++ {
			if boxtree.BxKid(eb, ek, b, c) != boxtree.BxKid(lb, lk, b, c) {
				fail("box %d child %d: %d eager, %d lazy", b, c, boxtree.BxKid(eb, ek, b, c), boxtree.BxKid(lb, lk, b, c))
			}
		}
	}
	if len(BoxMarkFail) > 8 {
		sort.Strings(BoxMarkFail)
		BoxMarkFail = append(BoxMarkFail[:8], fmt.Sprintf("... %d more", len(BoxMarkFail)-8))
	}
}

func init() {
	// D1683: every render in the gate checks its host summaries.
	generatedCheck = 1
	boxOrderProbe = func(d *Document) int32 {
		if BoxMarkCheck {
			checkBoxMarks(d)
		}
		mode, seed := BoxOrder, uint32(0)
		if i := strings.IndexByte(mode, ':'); i >= 0 {
			v, _ := strconv.Atoi(mode[i+1:])
			mode, seed = mode[:i], uint32(v)*2654435761+12345
		}
		n := boxtree.BxCount(d.boxes)
		if mode == "" || n == 0 {
			return d.boxRoot
		}
		next := func() uint32 {
			seed ^= seed << 13
			seed ^= seed >> 17
			seed ^= seed << 5
			return seed
		}
		order := port.NewCells()
		switch mode {
		case "hosts", "subtree":
			tops := port.NewCells()
			for b := int32(0); b < n; b++ {
				port.CellsPush(tops, 0)
			}
			if mode == "hosts" {
				if d.xr == nil {
					return d.boxRoot
				}
				hosts := map[int32]bool{}
				for i := int32(0); i+1 < port.CellsLen(d.xr); i += 2 {
					if f := port.CellsAt(d.xr, i+1); f >= 0 && f&expand.XaShadow() != 0 {
						hosts[port.CellsAt(d.xr, i)] = true
					}
				}
				for b := int32(0); b < n; b++ {
					if hosts[boxtree.BxAt(d.boxes, b, boxtree.BfEl())] {
						port.CellsSet(tops, b, 1)
					}
				}
			} else {
				// Three boxes that have children, picked by the seed (a
				// leaf would move nothing).
				var inner []int32
				for b := int32(0); b < n; b++ {
					if boxtree.BxAt(d.boxes, b, boxtree.BfCount()) > 0 {
						inner = append(inner, b)
					}
				}
				for k := 0; k < 3 && len(inner) > 0; k++ {
					port.CellsSet(tops, inner[next()%uint32(len(inner))], 1)
				}
			}
			boxtree.BtDescendantsLast(d.boxes, d.boxKids, tops, order)
		case "shuffle":
			for b := int32(0); b < n; b++ {
				port.CellsPush(order, b)
			}
			for i := n - 1; i > 0; i-- {
				j := int32(next() % uint32(i+1))
				a, c := port.CellsAt(order, i), port.CellsAt(order, j)
				port.CellsSet(order, i, c)
				port.CellsSet(order, j, a)
			}
		default:
			panic("bglazy: unknown box order mode " + BoxOrder)
		}
		BoxOrderMoved = 0
		for i := int32(0); i < port.CellsLen(order); i++ {
			if port.CellsAt(order, i) != i {
				BoxOrderMoved++
			}
		}
		return boxtree.BtPermute(d.boxes, d.boxKids, order, d.boxRoot)
	}
}
