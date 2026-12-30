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
	"nome/computed"
	"nome/dom"
	"nome/expand"
	"nome/display"
	"nome/lazy"
	"nome/lazyorder"
	"nome/port"
	"nome/usedtext"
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
	// HostSumChecked / HostSumDiffer (D1683): what `gn-generate-at`'s check
	// compared of the host summaries with the whole walk and how much
	// differed, HostSumRecords the summaries by kind. (D1679's and D1683's
	// per-host shares of the element list, the style arena and the generated
	// records are now `checkUnits`' blocks, read off every arena, D1694.)
	HostSumChecked int32
	HostSumDiffer  int32
	HostSumRecords [4]int
)

// tallySummaries (D1683): what `gn-generate-at`'s check compared of the host
// summaries with the whole walk, and the records by kind.
func tallySummaries(d *Document, fail func(string, ...interface{})) {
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

// THE BLOCK ORDER (D1694, BG2b-4a): `blockOrderProbe` notes, just before
// `lz-block-order`, which nodes generation made (every node from the count
// generation began at), and, just after, where the permutation put them; the
// check reads every arena's unit blocks off its contents, not off the marks.
var (
	unitGenerated map[int32]bool // the generated nodes, in the new numbering
	unitGenFrom   int32          // the node count generation began at (old numbering)
	// UnitLines (D1694): each held host's share of every arena, for the gate's
	// report; UnitOrdered how many renders the block order reached.
	UnitLines   []string
	UnitOrdered int
	// MemoTrees / MemoDiffer / MemoCells (D1694): the memos checked against
	// the trees they were taken from, the cells that differed, their size.
	// CutRenders / CutCells (D1695): the renders whose units were cut at
	// emission's start, and the cells it gave back.
	CutRenders int
	CutCells   int
	MemoTrees  int
	MemoDiffer int
	MemoCells  int
)

// noteMemo (D1694): every memo, taken right after the node mark, is the tree:
// each host's materialised from it into empty arenas equals the one the mark
// left, node for node, span for span, attribute for attribute.
func noteMemo(d *Document) {
	if d.memo == nil {
		return
	}
	MemoTrees += int(lazyorder.LoMemoHosts(d.memo))
	MemoDiffer += int(lazyorder.LzMemoCheck(d.memo, d.Nodes, d.Attrs, d.Text, d.lazyMarks))
	MemoCells += int(port.CellsLen(d.memo))
}

func noteBlockOrder(d *Document, newid *port.Cells, mark int32) {
	if newid == nil {
		unitGenFrom = -1
		if b := lazyorder.LoBoundsAt(d.hostSums); b >= 0 {
			unitGenFrom = port.CellsAt(d.hostSums, b+2)
		}
		unitGenerated = nil
		return
	}
	unitGenerated = map[int32]bool{}
	if unitGenFrom < 0 {
		return
	}
	nn := dom.NodeCount(d.Nodes)
	for i := unitGenFrom; i < nn; i++ {
		to := i
		if port.CellsLen(newid) > 0 {
			to = port.CellsAt(newid, i)
		}
		unitGenerated[to] = true
	}
}

// checkUnits (D1694): the units are the held hosts (the box mark's, in its
// order) and the block marks must name the same hosts in the same order. Each
// node's unit is read off the tree -- a parsed node's is the held host whose
// shadow tree it is in (a light child is an outer node: parsed with the
// document); a generated node's is the unit whose block its ORIGIN element is
// in (up its parents to a parsed node, or the element whose `pgen` slot names
// its detached chain; a host's light children are in its block) -- and every
// arena must hold the outer records first and then each unit's as one block,
// units in order, the last ending the arena: the nodes, the style rows, the
// boxes, the child cells. The tables a node a row must be a row a node; the
// packed style arena's and the computed-text table's shared blocks must come
// in unit order too (each block first used by an outer row or node, or by an
// earlier unit's).
func checkUnits(d *Document, fail func(string, ...interface{})) {
	bm := d.blockMarks
	if bm == nil || lazyorder.LoBmUnits(bm) == 0 || d.boxMarks == nil {
		return
	}
	UnitOrdered++
	st := boxtree.BtMarkStride()
	var held []int32
	for k := int32(0); k+st <= port.CellsLen(d.boxMarks); k += st {
		held = append(held, port.CellsAt(d.boxMarks, k))
	}
	units := lazyorder.LoBmUnits(bm)
	var named []int32
	for u := int32(0); u < units; u++ {
		named = append(named, lazyorder.LoBmAt(bm, u, 0))
	}
	if fmt.Sprint(held) != fmt.Sprint(named) {
		fail("the block marks name the hosts %v, the box mark %v", named, held)
		return
	}
	ui := map[int32]int32{}
	for k, h := range held {
		ui[h] = int32(k)
	}
	cand := map[int32]bool{}
	for i := int32(0); i+2 < port.CellsLen(d.lazyMarks); i += 3 {
		cand[port.CellsAt(d.lazyMarks, i)] = true
	}
	nn := dom.NodeCount(d.Nodes)
	shadowU := make([]int32, nn)
	blockU := make([]int32, nn)
	reached := make([]bool, nn)
	var walk func(n, su, bu int32)
	walk = func(n, su, bu int32) {
		if n < 0 || n >= nn || reached[n] {
			return
		}
		reached[n] = true
		shadowU[n], blockU[n] = su, bu
		csu, cbu := su, bu
		ssu, sbu := su, bu
		if k, ok := ui[n]; ok && bu < 0 {
			ssu, sbu = k, k
			csu, cbu = -1, k
		} else if bu >= 0 && su < 0 && cand[n] {
			// A candidate host among a unit's light children: its shadow
			// tree, numbered above the node mark (`lz-mark`), is the unit's.
			ssu = bu
		}
		if dom.NodeAt(d.Nodes, n, dom.NfKind()) == dom.NkElement() {
			if sh := dom.NodeAt(d.Nodes, n, dom.NfShadow()); sh >= 0 {
				walk(sh, ssu, sbu)
			}
		}
		for c := dom.FirstChild(d.Nodes, n); c >= 0; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
			walk(c, csu, cbu)
		}
	}
	walk(d.Root, -1, -1)
	gen := unitGenerated
	// A detached chain's head names its element through `pgen`.
	head := map[int32]int32{}
	if pgen := d.pgen; pgen != nil {
		stride, size := boxtree.PgStride(), boxtree.PgSize()
		for el := int32(0); el*stride < port.CellsLen(pgen) && el < nn; el++ {
			if gen[el] {
				continue
			}
			for slot := int32(0); slot < boxtree.PgWrappers(); slot++ {
				at := el*stride + slot*size + 2
				if at >= port.CellsLen(pgen) {
					continue
				}
				for c := port.CellsAt(pgen, at) - 1; c >= 0 && c < nn && gen[c]; c = dom.NodeAt(d.Nodes, c, dom.NfNext()) {
					head[c] = el
				}
			}
			for slot := int32(0); slot < 3; slot++ {
				at := el*stride + boxtree.PgWrappers()*size + slot
				if at < port.CellsLen(pgen) {
					if w := port.CellsAt(pgen, at) - 1; w >= 0 && gen[w] {
						head[w] = el
					}
				}
			}
		}
	}
	unowned := 0
	origin := func(g int32) int32 {
		for at, steps := g, 0; at >= 0 && at < nn && steps <= int(nn); steps++ {
			if !gen[at] {
				return at
			}
			if el, ok := head[at]; ok {
				return el
			}
			at = dom.NodeAt(d.Nodes, at, dom.NfParent())
		}
		return -1
	}
	// elemOwner is an element's (or a generated node's) block: the unit
	// whose layout reads it.
	elemOwner := func(n int32) int32 {
		if n < 0 || n >= nn {
			return -1
		}
		if gen[n] {
			o := origin(n)
			if o < 0 {
				return -2
			}
			n = o
		}
		if !reached[n] {
			return -1
		}
		return blockU[n]
	}
	nodeOwner := func(n int32) int32 {
		if gen[n] {
			return elemOwner(n)
		}
		if !reached[n] {
			return -1
		}
		return shadowU[n]
	}
	type span struct{ from, to int32 }
	// blocks: the arena's sequence of owners must be outer (-1) first, then
	// each unit's run in order, the last ending it; answers each unit's run.
	describe := map[string]func(int32) string{}
	blocks := func(what string, seq []int32) []span {
		got := make([]span, units)
		for u := range got {
			got[u] = span{-1, -1}
		}
		cur := int32(-1)
		for i, o := range seq {
			if o == -2 {
				unowned++
				o = cur
			}
			if o < cur {
				more := ""
				if f := describe[what]; f != nil {
					more = " (" + f(int32(i)) + ")"
				}
				fail("%s: record %d is unit %d's (or outer), after unit %d's block began%s", what, i, o, cur, more)
				return got
			}
			if o > cur {
				cur = o
				got[o].from = int32(i)
			}
			if o >= 0 {
				got[o].to = int32(i) + 1
			}
		}
		for u := int32(0); u < units; u++ {
			if got[u].from < 0 {
				continue
			}
			if u+1 < units && got[u+1].from >= 0 && got[u].to != got[u+1].from {
				fail("%s: unit %d's block ends at %d, unit %d's begins at %d", what, u, got[u].to, u+1, got[u+1].from)
			}
		}
		if last := got[units-1]; last.from >= 0 && last.to != int32(len(seq)) {
			fail("%s: the last unit's block ends at %d of %d", what, last.to, len(seq))
		}
		return got
	}
	nseq := make([]int32, nn)
	for n := int32(0); n < nn; n++ {
		nseq[n] = nodeOwner(n)
	}
	nb := blocks("the node arena", nseq)
	rn := computed.SvCount(d.style)
	rseq := make([]int32, rn)
	for r := int32(0); r < rn; r++ {
		rseq[r] = elemOwner(computed.SvAt(d.style, r, computed.VfEl()))
		if rseq[r] == -2 {
			rseq[r] = -1
		}
	}
	rb := blocks("the style arena's rows", rseq)
	// The marks agree with what the contents say.
	for u := int32(0); u < units; u++ {
		if nb[u].from >= 0 && (lazyorder.LoBmAt(bm, u, 1) != nb[u].from || lazyorder.LoBmAt(bm, u, 2) != nb[u].to) {
			fail("unit %d: block marks nodes [%d,%d), the arena [%d,%d)", u,
				lazyorder.LoBmAt(bm, u, 1), lazyorder.LoBmAt(bm, u, 2), nb[u].from, nb[u].to)
		}
		if rb[u].from >= 0 && (lazyorder.LoBmAt(bm, u, 3) != rb[u].from || lazyorder.LoBmAt(bm, u, 4) != rb[u].to) {
			fail("unit %d: block marks rows [%d,%d), the arena [%d,%d)", u,
				lazyorder.LoBmAt(bm, u, 3), lazyorder.LoBmAt(bm, u, 4), rb[u].from, rb[u].to)
		}
	}
	// THE BOXES, by the element each makes (an anonymous box its parent's),
	// boxes nothing reaches (made and dropped by a fix-up) the box before's.
	nbx := boxtree.BxCount(d.boxes)
	bown := make([]int32, nbx)
	breach := make([]bool, nbx)
	// A box is a unit's when it is in a held host's box subtree (the host's
	// own box is outer): the host loop made it, whatever its element.
	hostBox := map[int32]int32{}
	for k := int32(0); k+st <= port.CellsLen(d.boxMarks); k += st {
		hostBox[port.CellsAt(d.boxMarks, k+1)] = k / st
	}
	var bwalk func(b, up int32)
	bwalk = func(b, up int32) {
		if b < 0 || b >= nbx || breach[b] {
			return
		}
		breach[b] = true
		bown[b] = up
		below := up
		if k, ok := hostBox[b]; ok {
			below = k
		}
		for c := int32(0); c < boxtree.BxAt(d.boxes, b, boxtree.BfCount()); c++ {
			bwalk(boxtree.BxKid(d.boxes, d.boxKids, b, c), below)
		}
	}
	bwalk(d.boxRoot, -1)
	// And every box of a unit's subtree makes an element of the unit's block
	// or its host's own generated content: read off the elements, the boxes
	// agree with the nodes.
	for b := int32(0); b < nbx; b++ {
		if !breach[b] || bown[b] < 0 {
			continue
		}
		if el := boxtree.BxAt(d.boxes, b, boxtree.BfEl()); el >= 0 && el < nn {
			if o := elemOwner(el); o >= 0 && o != bown[b] {
				fail("box %d of unit %d makes element %d of unit %d", b, bown[b], el, o)
				break
			}
		}
	}
	dropped := 0
	for b := int32(0); b < nbx; b++ {
		if !breach[b] {
			dropped++
			if b > 0 {
				bown[b] = bown[b-1]
			} else {
				bown[b] = -1
			}
		}
	}
	describe["the box arena"] = func(b int32) string {
		el := boxtree.BxAt(d.boxes, b, boxtree.BfEl())
		info := fmt.Sprintf("el %d reached %v", el, breach[b])
		if el >= 0 && el < nn {
			info += fmt.Sprintf(" gen %v kind %d tag %s parent %d shadowU %d blockU %d node-reached %v", gen[el],
				dom.NodeAt(d.Nodes, el, dom.NfKind()), d.TagName(el), dom.NodeAt(d.Nodes, el, dom.NfParent()),
				shadowU[el], blockU[el], reached[el])
		}
		return info
	}
	bb := blocks("the box arena", bown)
	nk := port.CellsLen(d.boxKids)
	kown := make([]int32, nk)
	kset := make([]bool, nk)
	// A child cell is the box it names'.
	for b := int32(0); b < nbx; b++ {
		f, cn := boxtree.BxAt(d.boxes, b, boxtree.BfFirst()), boxtree.BxAt(d.boxes, b, boxtree.BfCount())
		for c := f; cn > 0 && c < f+cn && c < nk; c++ {
			if kid := port.CellsAt(d.boxKids, c); kid >= 0 && kid < nbx {
				kown[c], kset[c] = bown[kid], true
			}
		}
	}
	for c := int32(0); c < nk; c++ {
		if !kset[c] {
			if c > 0 {
				kown[c] = kown[c-1]
			} else {
				kown[c] = -1
			}
		}
	}
	kb := blocks("the child arena", kown)
	// TABLES A NODE A ROW: their rows are the nodes', so the node mark cuts
	// them too -- if they have a row for every node.
	rowsOf := func(what string, c *port.Cells, width int32) {
		if c == nil || port.CellsLen(c) == 0 {
			return
		}
		if rows := port.CellsLen(c) / width; rows != nn || port.CellsLen(c)%width != 0 {
			fail("%s: %d rows of %d cells, the node arena %d nodes", what, rows, width, nn)
		}
	}
	rowsOf("display", d.disp, display.DpSize())
	rowsOf("pgen", d.pgen, boxtree.PgStride())
	rowsOf("the writing-mode table", d.cw[6], 2)
	// SHARED BLOCKS: the packed style arena's and the computed-text table's,
	// each in the order its first user comes, and that user's unit monotone.
	shared := func(what string, n int32, blockOf func(int32) int32, ownerOf func(int32) int32) int {
		first := map[int32]int32{}
		var offs []int32
		for i := int32(0); i < n; i++ {
			if at := blockOf(i); at >= 0 {
				if _, ok := first[at]; !ok {
					first[at] = ownerOf(i)
					offs = append(offs, at)
				}
			}
		}
		sort.Slice(offs, func(a, b int) bool { return offs[a] < offs[b] })
		cur := int32(-1)
		user := map[int32]int32{}
		for i := int32(0); i < n; i++ {
			if at := blockOf(i); at >= 0 {
				if _, ok := user[at]; !ok {
					user[at] = i
				}
			}
		}
		for _, at := range offs {
			o := first[at]
			if o == -2 {
				continue
			}
			if o < 0 {
				o = -1
			}
			if o < cur {
				more := ""
				if f := describe[what]; f != nil {
					more = " (" + f(user[at]) + ")"
				}
				fail("%s: the shared block at %d is first used by unit %d's record %d, after unit %d's blocks%s", what, at, o, user[at], cur, more)
				return len(offs)
			}
			cur = o
		}
		return len(offs)
	}
	sb := 0
	if computed.SvPacked(d.style) == 1 {
		sb = shared("the style arena's blocks", rn, func(r int32) int32 {
			return computed.SvRowBase(d.style, r)
		}, func(r int32) int32 { return rseq[r] })
	}
	describe["the computed-text table's blocks"] = func(el int32) string {
		if el < 0 || el >= nn {
			return "past the nodes"
		}
		return fmt.Sprintf("node %d gen %v kind %d tag %s parent %d shadowU %d blockU %d reached %v", el, gen[el],
			dom.NodeAt(d.Nodes, el, dom.NfKind()), d.TagName(el), dom.NodeAt(d.Nodes, el, dom.NfParent()),
			shadowU[el], blockU[el], reached[el])
	}
	ub := 0
	if d.utRows != nil && usedtext.UtIndexed(d.utRows) == 1 {
		ub = shared("the computed-text table's blocks", usedtext.UtNodeCount(d.utRows), func(n int32) int32 {
			return usedtext.UtNodeBlock(d.utRows, n)
		}, func(n int32) int32 {
			// A table a node a row: the node arena's owner (a light child is
			// an outer node, whatever block reads it).
			if n >= nn {
				return -1
			}
			return nodeOwner(n)
		})
		if c := usedtext.UtNodeCount(d.utRows); c != nn {
			fail("the computed-text table indexes %d nodes, the node arena %d", c, nn)
		}
	}
	if unowned > 0 {
		fail("%d generated records have no owner", unowned)
	}
	for u := int32(0); u < units; u++ {
		UnitLines = append(UnitLines, fmt.Sprintf("%s nodes %d of %d, style rows %d of %d, boxes %d of %d, child cells %d of %d",
			d.TagName(named[u]), nb[u].to-nb[u].from, nn, rb[u].to-rb[u].from, rn,
			bb[u].to-bb[u].from, nbx, kb[u].to-kb[u].from, nk))
	}
	UnitLines = append(UnitLines, fmt.Sprintf("tables a node a row: display, pgen, writing modes; shared blocks in unit order: style %d, computed text %d; %d dropped boxes", sb, ub, dropped))
}

func checkBoxMarks(d *Document) {
	if d.lazyMarks == nil || d.xr == nil {
		return
	}
	fail := func(f string, a ...interface{}) { BoxMarkFail = append(BoxMarkFail, fmt.Sprintf(f, a...)) }
	// The last box tree built is the one reported (a document with
	// container queries builds one a round).
	BoxMarkHeld, BoxMarkSizes = nil, nil
	UnitLines = nil
	tallySummaries(d, fail)
	checkUnits(d, fail)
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
	blockOrderProbe = noteBlockOrder
	cutProbe = func(d *Document, freed int32) {
		if freed > 0 {
			CutRenders++
			CutCells += int(freed)
		}
	}
	memoProbe = noteMemo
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

// Only the bglazy build can inspect the host's actual row storage.
func ObserveWindow(f func([]byte, int32, int32)) { windowProbe = f }

// ObserveHeld sets heldProbe (D1903): each eager window loop that renders,
// whether it held its pages, and the held pages at their largest: the pages,
// all their cells, and the cells of the window's own arena among them (the
// index alone since D1914).
func ObserveHeld(f func(bool, int32, int32, int32)) { heldProbe = f }

// ObserveDecline sets declineProbe (D1962): every eager document a window
// route declined, its reason and detail.
func ObserveDecline(f func(int32, int32)) { declineProbe = f }
