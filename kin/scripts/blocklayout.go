package main

// Does nome lay a block box out the way CSS 2.1 §8.3.1 and §10.6.3 say?
//
// This is the first gate that checks a LAYOUT rather than a relation. The
// fixtures are little documents written as trees, each with the offsets and
// sizes computed by hand from the spec — so a wrong answer here is a wrong
// answer about a document, not about a predicate.
//
// WHAT THE HAND-COMPUTED NUMBERS ARE FOR. Everywhere else in this project a
// corpus that re-derived the implementation would be a tautology, so the
// checks are properties. Here the properties are not enough on their own:
// margin collapsing has an answer per document and the answers are what
// browsers agree on, so they are written out. The properties are still here —
// the fragment tree's shape, and what collapsing must never do — and they
// catch the things a fixture set forgets.

import (
	"fmt"
	"os"
	"strings"

	"nome/adjoin"
	"nome/blocklayout"
	"nome/floats"
	"nome/fragment"
	"nome/port"
	"nome/sizing"
	"nome/wm"
)

const AUTO = -1200000001 // lu-none; `auto`, and `sz-auto` answers it

// A box in a fixture. `kids` are indices into the fixture's box list.
type box struct {
	kids                           []int32
	mBlockStart, mBlockEnd         int32
	mInlineStart, mInlineEnd       int32
	edgeBlockStart, edgeBlockEnd   int32
	edgeInlineStart, edgeInlineEnd int32
	blockSize                      int32
	bfc, flow, block               int32 // flow and block default to 1 below
	lineBox, root, clearance       int32
	minHeightNonZero               int32
	// clear is the PROPERTY -- 0 none, 1 start, 2 end, 3 both -- where
	// `clearance` is whether clearance was actually introduced.
	clear int32
}

// `b` is a plain in-flow block: auto height, zero min-height, no edges, no
// margins. Every fixture box starts from this and changes what it means to.
func b(kids ...int32) box {
	return box{kids: kids, blockSize: AUTO, flow: 1, block: 1}
}

// build turns a fixture into the four arenas, deriving `nome.adjoin`'s facts
// from the same description that fills `nome.blocklayout`'s box model — so
// the two cannot disagree, which is the invariant a host has to keep.
func build(fx []box) (*port.Cells, *port.Cells, *port.Cells, *port.Cells) {
	boxes, kids, facts, model := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	first := make([]int32, len(fx))
	for i := range fx {
		first[i] = int32(port.CellsLen(kids))
		for _, k := range fx[i].kids {
			port.CellsPush(kids, k)
		}
	}
	for i, x := range fx {
		for _, c := range []int32{0, 0, 0, 0, first[i],
			int32(len(x.kids)), -1} {
			port.CellsPush(boxes, c)
		}
		_ = i
		heightAuto, heightZero := int32(0), int32(0)
		if x.blockSize == AUTO {
			heightAuto = 1
		} else if x.blockSize == 0 {
			heightZero = 1
		}
		minZero := int32(1)
		if x.minHeightNonZero == 1 {
			minZero = 0
		}
		topEdge, bottomEdge := int32(0), int32(0)
		if x.edgeBlockStart != 0 {
			topEdge = 1
		}
		if x.edgeBlockEnd != 0 {
			bottomEdge = 1
		}
		adjoin.AfPush(facts, x.flow, x.block, x.bfc, topEdge, bottomEdge,
			heightAuto, heightZero, minZero, x.clearance, x.lineBox, x.root,
			x.clear)
		blocklayout.BmPush(model, x.mBlockStart, x.mBlockEnd, x.mInlineStart,
			x.mInlineEnd, x.edgeBlockStart, x.edgeBlockEnd, x.edgeInlineStart,
			x.edgeInlineEnd, x.blockSize)
	}
	return boxes, kids, facts, model
}

func main() {
	filter, verbose := os.Args[2], os.Args[3]
	pass, fail := 0, 0
	check := func(name string, got, want int32) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %d\n      got  %d\n", name, want, got)
		}
	}

	htb, ltr := wm.WmHorizontalTb(), wm.WmLtr()
	// lay out a fixture from its root and hand back everything needed to ask
	// about the result.
	type laid struct {
		frags, links, results *port.Cells
		root                  int32
	}
	var layF func(fx []box, avail int32, floats *port.Cells) laid
	// `floats` IS EMPTY FOR EVERY EXISTING CASE, which is what says the
	// clearing rows below are the only ones that changed: a box with no
	// `clear` and no floats to clear is laid out exactly as before.
	lay := func(fx []box, avail int32) laid {
		return layF(fx, avail, port.NewCells())
	}
	layF = func(fx []box, avail int32, floats *port.Cells) laid {
		boxes, kids, facts, model := build(fx)
		frags, links := port.NewCells(), port.NewCells()
		results, struts := port.NewCells(), port.NewCells()
		r := blocklayout.BlLayout(frags, links, results, struts, boxes, kids,
			facts, model, floats, 0, avail, htb, ltr)
		return laid{frags, links, results, r}
	}
	bsize := func(l laid, frag int32) int32 {
		return fragment.FrAt(l.frags, frag, fragment.FfBlockSize())
	}
	isize := func(l laid, frag int32) int32 {
		return fragment.FrAt(l.frags, frag, fragment.FfInlineSize())
	}
	kidBlock := func(l laid, frag, k int32) int32 {
		return fragment.FrChildBlock(l.frags, l.links, frag, k)
	}
	kidOf := func(l laid, frag, k int32) int32 {
		return fragment.FrChild(l.frags, l.links, frag, k)
	}
	escStart := func(l laid, frag int32) int32 {
		return blocklayout.BrAt(l.results, frag, blocklayout.BrMarginStart())
	}

	// --- the simplest document --------------------------------------------
	//
	// One block with a fixed height. Its fragment is that height, it has no
	// children, and nothing escapes.
	{
		fx := []box{b()}
		fx[0].blockSize = 6400
		fx[0].root = 1
		l := lay(fx, 12800)
		check("a fixed-height block is that tall", bsize(l, l.root), 6400)
		check("and fills its container on the inline axis",
			isize(l, l.root), 12800)
		check("with no children", fragment.FrAt(l.frags, l.root,
			fragment.FfCount()), 0)
	}
	// AND ITS EDGES ARE PART OF IT, because a fragment's size is its border
	// box and §10.6.3 measures the CONTENT height.
	{
		fx := []box{b()}
		fx[0].blockSize = 6400
		fx[0].edgeBlockStart, fx[0].edgeBlockEnd = 64, 128
		fx[0].root = 1
		l := lay(fx, 12800)
		check("a fragment's block size is its border box",
			bsize(l, l.root), 6400+64+128)
	}

	// --- two siblings, and their margins collapse -------------------------
	//
	// The case §8.3.1 calls out as ALWAYS collapsing. Two 100px blocks with
	// 20px and 30px adjoining margins are 100 + 30 + 100 apart, not
	// 100 + 50 + 100.
	{
		fx := []box{b(1, 2), b(), b()}
		fx[0].root = 1
		fx[0].edgeBlockStart, fx[0].edgeBlockEnd = 64, 64 // keep them inside
		// THE FIRST CHILD'S TOP MARGIN DOMINATES THE OTHER TWO, on purpose.
		// With it at zero, a strut that was never reset between children
		// would still give the right answer — the mutation that drops
		// `st-reset` survived until this margin was here.
		fx[1].blockSize = 6400
		fx[1].mBlockStart, fx[1].mBlockEnd = 2560, 1280
		fx[2].blockSize, fx[2].mBlockStart = 6400, 1920
		l := lay(fx, 12800)
		check("the first child sits below its own top margin",
			kidBlock(l, l.root, 0), 64+2560)
		check("the second is one COLLAPSED margin below it",
			kidBlock(l, l.root, 1), 64+2560+6400+1920)
		check("not the sum of the two adjoining margins",
			boolOf(kidBlock(l, l.root, 1) != 64+2560+6400+1280+1920), 1)
		check("and NOT the first child's top margin, which is settled",
			boolOf(kidBlock(l, l.root, 1) != 64+2560+6400+2560), 1)
		check("and the parent is as tall as the run",
			bsize(l, l.root), 64+2560+6400+1920+6400+64)
	}

	// --- a child's top margin escapes its parent --------------------------
	//
	// §8.3.1's pair one. The parent has no top edge, so the child's top
	// margin collapses with the parent's and ends up ABOVE the parent's
	// border edge — the child sits at offset 0 and the margin is reported to
	// whoever places the parent.
	//
	// THE BOX UNDER TEST IS NOT THE ROOT, and it cannot be: §8.3.1's first
	// exception is that the root element's margins do not collapse at all.
	// The first version of these fixtures marked box 0 as the root and then
	// expected its child's margin to escape, which the spec forbids — the
	// implementation was right and the fixtures were wrong. A box tree can
	// be walked from anywhere, so a fixture that is testing collapsing
	// simply has no root in it.
	{
		fx := []box{b(1), b()}
		fx[1].blockSize, fx[1].mBlockStart = 6400, 1280
		l := lay(fx, 12800)
		check("the child sits at the parent's border edge, not below it",
			kidBlock(l, l.root, 0), 0)
		check("and its margin escaped upward",
			escStart(l, l.root), 1280)
		check("so the parent is only as tall as the child",
			bsize(l, l.root), 6400)
	}
	// A TOP EDGE STOPS IT. One unit of padding and the margin is trapped
	// inside, which is the classic demonstration of §8.3.1.
	{
		fx := []box{b(1), b()}
		fx[0].edgeBlockStart = 64
		fx[1].blockSize, fx[1].mBlockStart = 6400, 1280
		l := lay(fx, 12800)
		check("a top edge traps the child's margin inside",
			kidBlock(l, l.root, 0), 64+1280)
		check("nothing escapes", escStart(l, l.root), 0)
		check("and the parent grew by the margin",
			bsize(l, l.root), 64+1280+6400)
	}

	// --- the escape ends at the first placed child ------------------------
	//
	// §8.3.1's pair one is about a box and its FIRST in-flow child. Once
	// that child is placed the run of escaping margins is over, and the
	// second child's top margin collapses with the first's bottom margin
	// INSIDE the parent. A layout that let the escape continue would place
	// the second child at the first's bottom border edge and report the
	// wrong margin upward.
	{
		fx := []box{b(1, 2), b(), b()}
		fx[1].blockSize = 6400
		fx[1].mBlockStart, fx[1].mBlockEnd = 2560, 640
		fx[2].blockSize, fx[2].mBlockStart = 6400, 1920
		l := lay(fx, 12800)
		check("the first child's margin escapes, so it sits at the top",
			kidBlock(l, l.root, 0), 0)
		check("and that margin is what the parent reports",
			escStart(l, l.root), 2560)
		check("the second child's margin does NOT escape",
			kidBlock(l, l.root, 1), 6400+1920)
		check("so it is not at the first child's border edge",
			boolOf(kidBlock(l, l.root, 1) != 6400), 1)
		check("and the parent is as tall as what stayed inside",
			bsize(l, l.root), 6400+1920+6400)
	}

	// --- out-of-flow children are skipped entirely ------------------------
	//
	// §10.6.3: "Only children in the normal flow are taken into account
	// (i.e., floating boxes and absolutely positioned boxes are ignored)."
	// Ignored means not laid out at all — no fragment, not attached, and
	// not between its siblings for §8.3.1's purposes.
	{
		fl := b()
		fl.flow, fl.bfc, fl.blockSize = 0, 1, 6400
		fx := []box{b(1, 2, 3), b(), fl, b()}
		fx[0].edgeBlockStart, fx[0].edgeBlockEnd = 64, 64
		fx[1].blockSize, fx[1].mBlockEnd = 6400, 1280
		fx[3].blockSize, fx[3].mBlockStart = 6400, 1920
		l := lay(fx, 12800)
		check("a float gets no fragment at all",
			fragment.FrCount(l.frags), 3)
		check("and the parent has two children, not three",
			fragment.FrAt(l.frags, l.root, fragment.FfCount()), 2)
		check("which are the two in-flow ones",
			kidOf(l, l.root, 0), 0)
		check("in order", kidOf(l, l.root, 1), 1)
		check("and the float did not separate their margins",
			kidBlock(l, l.root, 1), 64+6400+1920)
	}

	// --- a child is offered the CONTENT box ------------------------------
	//
	// Its parent's used inline size less the parent's inline edges. Offering
	// the border box instead makes every nested box wider than its parent,
	// which no fixture without inline padding could notice.
	{
		fx := []box{b(1), b()}
		fx[0].edgeInlineStart, fx[0].edgeInlineEnd = 640, 320
		fx[1].blockSize = 6400
		l := lay(fx, 12800)
		check("the parent fills the container", isize(l, l.root), 12800)
		check("and the child gets what is left inside its edges",
			isize(l, kidOf(l, l.root, 0)), 12800-640-320)
	}

	// --- §10.6.3 case 2 against case 3 ------------------------------------
	//
	// The last child's bottom margin either extends the parent or escapes
	// it, and which one is §8.3.1's pair three.
	{
		// A bottom edge on the parent: the margin stays inside (case 2).
		fx := []box{b(1), b()}
		fx[0].edgeBlockStart, fx[0].edgeBlockEnd = 64, 64
		fx[1].blockSize, fx[1].mBlockEnd = 6400, 1280
		l := lay(fx, 12800)
		check("10.6.3 case 2: the parent measures to the child's bottom "+
			"margin edge", bsize(l, l.root), 64+6400+1280+64)
		// AND NOTHING ESCAPES BELOW IT. The bottom edge is what stops the
		// child's margin reaching the parent's own, so the parent reports
		// no escaping bottom margin — which is the only observable
		// difference when §8.3.1's pair three does not hold.
		check("and nothing escapes below a parent with a bottom edge",
			blocklayout.BrAt(l.results, l.root,
				blocklayout.BrMarginEnd()), 0)
	}
	{
		// No bottom edge and an auto height: the margin escapes (case 3),
		// and the parent measures to the child's bottom BORDER edge.
		fx := []box{b(1), b()}
		fx[0].edgeBlockStart = 64
		fx[1].blockSize, fx[1].mBlockEnd = 6400, 1280
		l := lay(fx, 12800)
		check("10.6.3 case 3: the parent measures to the child's border edge",
			bsize(l, l.root), 64+6400)
		check("and the margin escaped below", blocklayout.BrAt(l.results,
			l.root, blocklayout.BrMarginEnd()), 1280)
	}
	{
		// No in-flow children at all: case 4, zero.
		fx := []box{b()}
		fx[0].root = 1
		fx[0].edgeBlockStart, fx[0].edgeBlockEnd = 64, 128
		l := lay(fx, 12800)
		check("10.6.3 case 4: no children means zero content height",
			bsize(l, l.root), 64+128)
	}

	// --- a box that collapses through ------------------------------------
	//
	// An empty block with margins above and below: the two margins are one,
	// the box has no height, and it does not push its siblings apart twice.
	{
		fx := []box{b(1, 2, 3), b(), b(), b()}
		fx[0].edgeBlockStart, fx[0].edgeBlockEnd = 64, 64
		fx[1].blockSize = 6400
		fx[2].mBlockStart, fx[2].mBlockEnd = 1280, 1920 // empty, collapses
		fx[3].blockSize = 6400
		l := lay(fx, 12800)
		check("the empty box has no height", bsize(l, kidOf(l, l.root, 1)), 0)
		check("and reports collapsing through", blocklayout.BrAt(l.results,
			kidOf(l, l.root, 1), blocklayout.BrThrough()), 1)
		// Its own two margins collapse to the larger, 1920, and that is what
		// separates the two real siblings.
		check("the two real siblings are one collapsed margin apart",
			kidBlock(l, l.root, 2), 64+6400+1920)
		check("and the empty box sits on that margin's own resolution",
			kidBlock(l, l.root, 1), 64+6400+1280)
		check("the parent's height counts the run once",
			bsize(l, l.root), 64+6400+1920+6400+64)
	}

	// --- properties, over every fixture ------------------------------------
	//
	// What the hand-computed numbers cannot say on their own.
	fixtures := [][]box{
		{b()},
		{b(1), b()},
		{b(1, 2), b(), b()},
		{b(1, 2, 3), b(), b(), b()},
		{b(1), b(2), b()},
	}
	for fi, base := range fixtures {
		fx := make([]box, len(base))
		copy(fx, base)
		for i := range fx {
			if i > 0 {
				fx[i].blockSize = 6400
				fx[i].mBlockStart = int32(64 * (i + 1))
				fx[i].mBlockEnd = int32(128 * (i + 1))
			}
		}
		fx[0].root = 1
		l := lay(fx, 12800)
		n := fragment.FrCount(l.frags)
		check(fmt.Sprintf("fixture %d lays out every box once", fi),
			n, int32(len(fx)))
		// A FRAGMENT IS NEVER NEGATIVE IN SIZE. Nothing in §10.6.3 can
		// produce one: every case measures a distance downward.
		for f := int32(0); f < n; f++ {
			check(fmt.Sprintf("fixture %d: fragment %d has a non-negative "+
				"block size", fi, f), boolOf(bsize(l, f) >= 0), 1)
		}
		// CHILDREN ARE IN DOCUMENT ORDER AND NEVER ABOVE THEIR PARENT'S
		// BORDER EDGE. Margins collapse upward out of a box; they never pull
		// a child above where the box begins.
		for f := int32(0); f < n; f++ {
			cnt := fragment.FrAt(l.frags, f, fragment.FfCount())
			prev := int32(-1)
			for k := int32(0); k < cnt; k++ {
				off := kidBlock(l, f, k)
				check(fmt.Sprintf("fixture %d: fragment %d child %d is not "+
					"above its parent", fi, f, k), boolOf(off >= 0), 1)
				check(fmt.Sprintf("fixture %d: fragment %d child %d is in "+
					"order", fi, f, k), boolOf(off >= prev), 1)
				prev = off
			}
		}
	}

	// --- layout is a pure function ----------------------------------------
	//
	// SPEC §7's claim, checked rather than asserted: the same input laid out
	// twice writes the same rows.
	{
		fx := []box{b(1, 2), b(), b()}
		fx[0].root = 1
		fx[1].blockSize, fx[1].mBlockEnd = 6400, 1280
		fx[2].blockSize, fx[2].mBlockStart = 6400, 1920
		a := lay(fx, 12800)
		c := lay(fx, 12800)
		check("two runs produce the same number of fragments",
			fragment.FrCount(a.frags), fragment.FrCount(c.frags))
		for f := int32(0); f < fragment.FrCount(a.frags); f++ {
			for fld := int32(0); fld < fragment.FrStride(); fld++ {
				check(fmt.Sprintf("layout is pure: fragment %d field %d",
					f, fld),
					fragment.FrAt(a.frags, f, fld),
					fragment.FrAt(c.frags, f, fld))
			}
		}
	}

	// --- the arenas -------------------------------------------------------
	check("the box model stride is nine", blocklayout.BmStride(), 9)
	check("a result row is three", blocklayout.BrStride(), 3)
	check("an auto block margin is zero", blocklayout.BlMargin(sizing.SzAuto()),
		0)
	check("and a real one is itself", blocklayout.BlMargin(1280), 1280)
	check("a box past the end of the model reads zero", blocklayout.BmAt(
		port.NewCells(), 99, blocklayout.BmBlockSize()), 0)

	// --- `clear`, which is 9.5.2 asking `nome.floats` where a box may
	// --- begin and 8.3.1 saying its margins do not collapse when the
	// --- answer moved it.
	clearCase := func(clear, side, fh int32) int32 {
		fl := port.NewCells()
		floats.FlAdd(fl, side, 2000, fh, 0, 10000)
		parent, kid := b(1), b()
		parent.root = 1
		kid.blockSize = 500
		kid.clear = clear
		l := layF([]box{parent, kid}, 10000, fl)
		// where the child's border edge landed
		return fragment.FrChildBlock(l.frags, l.links, l.root, 0)
	}
	// A float 3000 deep on the start side. A box that clears it begins
	// below it; one that does not begins at the top.
	check("a box with no clear ignores the float",
		clearCase(0, floats.FlSideStart(), 3000), 0)
	check("and one that clears the start side begins below it",
		clearCase(1, floats.FlSideStart(), 3000), 3000)
	check("clearing the end side ignores a start-side float",
		clearCase(2, floats.FlSideStart(), 3000), 0)
	check("and clearing both clears either",
		clearCase(3, floats.FlSideStart(), 3000), 3000)
	check("clearing the end side clears an end-side float",
		clearCase(2, floats.FlSideEnd(), 3000), 3000)
	// A FLOAT OF NO HEIGHT CLEARS NOTHING, which `fl-clear` already says
	// and this is where it becomes a position.
	check("a float of no height moves nothing",
		clearCase(3, floats.FlSideStart(), 0), 0)

	// AND THE MARGIN, which is where 9.5.2 and 8.3.1 meet. Clearance is
	// inserted ABOVE the box's own top margin, so the border edge lands
	// level with the float's bottom and the margin sits inside the gap
	// rather than being added to it.
	clearMargin := func(clear, fh, margin int32) int32 {
		fl := port.NewCells()
		floats.FlAdd(fl, floats.FlSideStart(), 2000, fh, 0, 10000)
		parent, kid := b(1), b()
		parent.root = 1
		kid.blockSize = 500
		kid.clear = clear
		kid.mBlockStart = margin
		l := layF([]box{parent, kid}, 10000, fl)
		return fragment.FrChildBlock(l.frags, l.links, l.root, 0)
	}
	check("clearance absorbs the box's own top margin",
		clearMargin(3, 3000, 200), 3000)
	// AND WITH NO FLOAT IN THE WAY THERE IS NO CLEARANCE, so the margin
	// behaves as it always did and the box sits below it. This is the row
	// that says the clearing is conditional rather than unconditional.
	check("and with nothing in the way the margin still applies",
		clearMargin(3, 0, 200), 200)
	// A FLOAT THE MARGIN ALREADY CLEARS INTRODUCES NOTHING, which is the
	// hypothetical position doing its work: the box would have sat at 200
	// anyway, so a float ending at 100 is not in its way.
	check("a float the margin already clears moves nothing",
		clearMargin(3, 100, 200), 200)
	// AND ONE THAT REACHES PAST IT PUTS THE EDGE AT ITS BOTTOM -- 250,
	// not 250 plus the margin, which is the absorption seen at a boundary
	// rather than at a distance.
	check("and one that reaches past it absorbs the margin",
		clearMargin(3, 250, 200), 250)

	// A PRECEDING SIBLING is where the collapsed RUN exists at all, and
	// it is the only shape that can tell the cleared path from the
	// ordinary one: without it there is no strut to consume and nothing
	// for the hypothetical position to include.
	clearSibling := func(fh int32) int32 {
		fl := port.NewCells()
		floats.FlAdd(fl, floats.FlSideStart(), 2000, fh, 0, 10000)
		parent, one, two := b(1, 2), b(), b()
		parent.root = 1
		one.blockSize, one.mBlockEnd = 300, 100
		two.blockSize, two.mBlockStart, two.clear = 500, 200, 3
		l := layF([]box{parent, one, two}, 10000, fl)
		return fragment.FrChildBlock(l.frags, l.links, l.root, 1)
	}
	// 300 of sibling, then the two margins collapse to 200: the box would
	// sit at 500, and a float ending at 400 is not in its way.
	check("a cleared box after a sibling collapses its margins normally",
		clearSibling(400), 500)
	// AND A FLOAT PAST THAT CONSUMES THE RUN: the border edge is the
	// float's bottom, not the float's bottom plus the collapsed margin.
	check("and a float past it absorbs the collapsed run entirely",
		clearSibling(900), 900)
	// THE ROW THAT SAYS THE RUN AND THE MARGIN COLLAPSE rather than
	// adding. The box would sit at 500 -- 300 of sibling and the two
	// margins collapsed to 200 -- so a float ending at 550 IS in its
	// way. Added together the hypothetical would be 600, the float would
	// not reach it, and the box would stay at 500.
	check("the run and the box's margin collapse, they do not add",
		clearSibling(550), 550)
	// AND THE PARENT'S HEIGHT FOLLOWS THE CLEARED CHILD, which is what
	// reads the strut the clearance consumed.
	fl900 := port.NewCells()
	floats.FlAdd(fl900, floats.FlSideStart(), 2000, 900, 0, 10000)
	parentH, oneH, twoH := b(1, 2), b(), b()
	parentH.root = 1
	oneH.blockSize, oneH.mBlockEnd = 300, 100
	twoH.blockSize, twoH.mBlockStart, twoH.clear = 500, 200, 3
	lH := layF([]box{parentH, oneH, twoH}, 10000, fl900)
	check("and the parent measures to the cleared child's bottom",
		bsize(lH, lH.root), 1400)

	total := pass + fail
	fmt.Printf("  blocklayout: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func boolOf(b bool) int32 {
	if b {
		return 1
	}
	return 0
}
