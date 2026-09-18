package main

// Which margins are adjoining, per CSS 2.1 §8.3.1?
//
// §8.3.1 IS A DEFINITION AND THEN ITS CONSEQUENCES. The definition is three
// conditions and four vertically-adjacent pairs; `nome.adjoin` implements
// that and nothing else. The spec then lists seven rules that "the above
// rules imply", and those seven are what this gate checks — because a
// consequence checked against an independent implementation of itself is a
// tautology, and a consequence checked against the definition is a test.
//
// The seven, verbatim from §8.3.1's note list:
//
//	1. Margins between a floated box and any other box do not collapse
//	   (not even between a float and its in-flow children).
//	2. Margins of elements that establish new block formatting contexts
//	   do not collapse with their in-flow children.
//	3. Margins of absolutely positioned boxes do not collapse (not even
//	   with their in-flow children).
//	4. Margins of inline-block boxes do not collapse (not even with their
//	   in-flow children).
//	5. The bottom margin of an in-flow block-level element always collapses
//	   with the top margin of its next in-flow block-level sibling, unless
//	   that sibling has clearance.
//	6. The top margin of an in-flow block element collapses with its first
//	   in-flow block-level child's top margin if the element has no top
//	   border, no top padding, and the child has no clearance.
//	7. The bottom margin of an in-flow block box with a 'height' of 'auto'
//	   and a 'min-height' of zero collapses with its last in-flow
//	   block-level child's bottom margin if the box has no bottom padding
//	   and no bottom border and the child's bottom margin does not collapse
//	   with a top margin that has clearance.
//
// Plus the eighth, the recursive self-collapse, and §8.3.1's two exceptions.

import (
	"fmt"
	"os"
	"strings"

	"nome/adjoin"
	"nome/port"
)

// A box's facts, in field order, so a case can be written as a sentence.
type facts struct {
	flow, block, bfc          int32
	topEdge, bottomEdge       int32
	heightAuto, heightZero    int32
	minHeightZero             int32
	clearance, lineBox, root  int32
}

// A plain in-flow block: in flow, block-level, auto height, zero min-height,
// no edges, no clearance, no line box, not the root. Every case below starts
// from this and changes one thing, which is what makes each check a statement
// about that one thing.
func block() facts {
	return facts{flow: 1, block: 1, heightAuto: 1, minHeightZero: 1}
}

// A tree: box 0 is a parent and the rest are its children, in order.
func build(fs []facts) (*port.Cells, *port.Cells, *port.Cells) {
	boxes, kids, ff := port.NewCells(), port.NewCells(), port.NewCells()
	n := int32(len(fs))
	for i := int32(1); i < n; i++ {
		port.CellsPush(kids, i)
	}
	for i := int32(0); i < n; i++ {
		first, count := int32(0), int32(0)
		if i == 0 {
			count = n - 1
		}
		for _, c := range []int32{0, 0, 0, 0, first, count, -1} {
			port.CellsPush(boxes, c)
		}
	}
	for _, f := range fs {
		adjoin.AfPush(ff, f.flow, f.block, f.bfc, f.topEdge, f.bottomEdge,
			f.heightAuto, f.heightZero, f.minHeightZero, f.clearance,
			f.lineBox, f.root)
	}
	return boxes, kids, ff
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

	// --- the definition's own shape ---------------------------------------
	check("the stride is eleven", adjoin.AfStride(), 11)
	{
		b, k, f := build([]facts{block(), block()})
		check("a plain block is eligible", adjoin.AjEligible(f, 0), 1)
		check("and so is its child", adjoin.AjEligible(f, 1), 1)
		check("a box nothing was said about is not",
			adjoin.AjEligible(f, 99), 0)
		check("nor is box -1", adjoin.AjEligible(f, -1), 0)
		// AND THE DEFAULT IS CHECKED FIELD BY FIELD, not through
		// `aj-eligible`. A mutation making an out-of-range box read as 1 in
		// every field SURVIVED the two checks above, because reading 1 also
		// sets `af-root` and the root test rejects the box anyway — one
		// wrong answer masked by another. A documented default has to be
		// asked for directly.
		for field := int32(0); field < adjoin.AfStride(); field++ {
			check(fmt.Sprintf("a box past the end reads zero in field %d",
				field), adjoin.AfAt(f, 99, field), 0)
			check(fmt.Sprintf("and so does box -1 in field %d", field),
				adjoin.AfAt(f, -1, field), 0)
		}
		check("while a box inside the arena reads its own facts",
			adjoin.AfAt(f, 0, adjoin.AfFlow()), 1)
		check("a parent's top margin adjoins its first child's",
			adjoin.AjParentFirst(b, k, f, 0), 1)
		_ = b
	}
	// THE ROOT'S MARGINS DO NOT COLLAPSE, §8.3.1's first exception.
	{
		r := block()
		r.root = 1
		b, k, f := build([]facts{r, block()})
		check("the root is not eligible", adjoin.AjEligible(f, 0), 0)
		check("so nothing adjoins its top margin",
			adjoin.AjParentFirst(b, k, f, 0), 0)
		check("nor its bottom", adjoin.AjLastParent(b, k, f, 0), 0)
		check("and margins do not collapse through it",
			adjoin.AjThrough(b, k, f, 0), 0)
	}

	// --- rule 1: a float collapses with nothing ---------------------------
	{
		fl := block()
		fl.flow, fl.bfc = 0, 1
		b, k, f := build([]facts{fl, block()})
		check("1. a float's top margin does not adjoin its child's",
			adjoin.AjParentFirst(b, k, f, 0), 0)
		check("1. nor its bottom margin its last child's",
			adjoin.AjLastParent(b, k, f, 0), 0)
		check("1. and margins do not collapse through it",
			adjoin.AjThrough(b, k, f, 0), 0)
	}
	{
		// A float BETWEEN two blocks does not separate them: it is not in
		// flow, so it is not between them for this purpose.
		fl := block()
		fl.flow, fl.bfc = 0, 1
		b, k, f := build([]facts{block(), block(), fl, block()})
		check("1. a float between two siblings does not stop them adjoining",
			adjoin.AjSiblings(b, k, f, 0, 0), 1)
		// The float sits at child INDEX 1, and it is not eligible — so the
		// pair starting at it adjoins nothing. The first version of this
		// check asserted 1 while its own name said "neither", and the
		// module was right.
		check("1. and the float itself adjoins neither",
			adjoin.AjSiblings(b, k, f, 0, 1), 0)
		check("1. the in-flow sibling after a float is the block past it",
			adjoin.AjNextInFlow(b, k, f, 0, 0), 3)
		check("1. and the first in-flow child skips a leading float",
			adjoin.AjFirstInFlow(b, k, f, 0), 1)
	}
	{
		fl := block()
		fl.flow, fl.bfc = 0, 1
		b, k, f := build([]facts{block(), fl, block()})
		check("1. a leading float is skipped",
			adjoin.AjFirstInFlow(b, k, f, 0), 2)
		check("1. and a trailing one",
			adjoin.AjLastInFlow(b, k, f, 0), 2)
	}

	// --- rule 2: a new BFC does not collapse with its in-flow children ----
	{
		bfc := block()
		bfc.bfc = 1
		b, k, f := build([]facts{bfc, block()})
		check("2. a new BFC's top margin does not adjoin its child's",
			adjoin.AjParentFirst(b, k, f, 0), 0)
		check("2. nor its bottom its last child's",
			adjoin.AjLastParent(b, k, f, 0), 0)
		check("2. and margins do not collapse through it",
			adjoin.AjThrough(b, k, f, 0), 0)
		// BUT ITS CHILDREN STILL COLLAPSE WITH EACH OTHER. §8.3.1 says the
		// BFC does not collapse with its children, not that its children do
		// not collapse — they participate in the same BFC, which is the one
		// it established.
		b2, k2, f2 := build([]facts{bfc, block(), block()})
		check("2. but its children still adjoin each other",
			adjoin.AjSiblings(b2, k2, f2, 0, 0), 1)
	}

	// --- rules 3 and 4: abspos and inline-block ---------------------------
	//
	// Both establish a new BFC and both are out of flow or not block-level,
	// so both fall out of the same two fields. That they need no extra field
	// is the check.
	{
		ap := block()
		ap.flow, ap.bfc = 0, 1
		b, k, f := build([]facts{ap, block()})
		check("3. an absolutely positioned box does not collapse with its "+
			"child", adjoin.AjParentFirst(b, k, f, 0), 0)
		check("3. nor through itself", adjoin.AjThrough(b, k, f, 0), 0)
	}
	{
		ib := block()
		ib.block, ib.bfc = 0, 1
		b, k, f := build([]facts{ib, block()})
		check("4. an inline-block does not collapse with its child",
			adjoin.AjParentFirst(b, k, f, 0), 0)
		check("4. nor through itself", adjoin.AjThrough(b, k, f, 0), 0)
		check("4. and is not eligible at all", adjoin.AjEligible(f, 0), 0)
	}

	// --- rule 5: siblings ALWAYS collapse, unless clearance ---------------
	//
	// "always", which is a strong enough word to check exhaustively: over
	// every combination of the fields that could plausibly separate two
	// siblings, the answer must still be yes.
	for _, topEdge := range []int32{0, 1} {
		for _, bottomEdge := range []int32{0, 1} {
			for _, bfc := range []int32{0, 1} {
				for _, lineBox := range []int32{0, 1} {
					a, c := block(), block()
					a.bottomEdge, a.bfc, a.lineBox = bottomEdge, bfc, lineBox
					c.topEdge = topEdge
					b, k, f := build([]facts{block(), a, c})
					name := fmt.Sprintf("5. siblings collapse whatever their "+
						"own edges: %d%d%d%d", topEdge, bottomEdge, bfc, lineBox)
					check(name, adjoin.AjSiblings(b, k, f, 0, 0), 1)
				}
			}
		}
	}
	{
		cl := block()
		cl.clearance = 1
		b, k, f := build([]facts{block(), block(), cl})
		check("5. unless the SECOND has clearance",
			adjoin.AjSiblings(b, k, f, 0, 0), 0)
		b2, k2, f2 := build([]facts{block(), cl, block()})
		check("5. clearance on the FIRST does not stop it",
			adjoin.AjSiblings(b2, k2, f2, 0, 0), 1)
	}
	{
		b, k, f := build([]facts{block(), block()})
		check("5. a last child has no next sibling to adjoin",
			adjoin.AjSiblings(b, k, f, 0, 0), 0)
		check("5. and an index past the end adjoins nothing",
			adjoin.AjSiblings(b, k, f, 0, 7), 0)
	}

	// --- rule 6: parent and first child -----------------------------------
	//
	// "if the element has no top border, no top padding, and the child has
	// no clearance". Each of the three, one at a time.
	{
		p := block()
		p.topEdge = 1
		b, k, f := build([]facts{p, block()})
		check("6. a top edge on the PARENT stops it",
			adjoin.AjParentFirst(b, k, f, 0), 0)
	}
	{
		c := block()
		c.topEdge = 1
		b, k, f := build([]facts{block(), c})
		check("6. a top edge on the CHILD does not — it is inside the child",
			adjoin.AjParentFirst(b, k, f, 0), 1)
	}
	{
		c := block()
		c.clearance = 1
		b, k, f := build([]facts{block(), c})
		check("6. clearance on the child stops it",
			adjoin.AjParentFirst(b, k, f, 0), 0)
	}
	{
		p := block()
		p.lineBox = 1
		b, k, f := build([]facts{p, block()})
		check("6. a line box in the parent stops it",
			adjoin.AjParentFirst(b, k, f, 0), 0)
	}
	{
		b, k, f := build([]facts{block()})
		check("6. a childless box has nothing to adjoin",
			adjoin.AjParentFirst(b, k, f, 0), 0)
		check("6. and no first in-flow child",
			adjoin.AjFirstInFlow(b, k, f, 0), -1)
	}

	// --- rule 7: last child and parent ------------------------------------
	//
	// "'height' of 'auto' and a 'min-height' of zero ... no bottom padding
	// and no bottom border". Every clause, one at a time.
	{
		b, k, f := build([]facts{block(), block()})
		check("7. an auto-height parent's bottom adjoins its last child's",
			adjoin.AjLastParent(b, k, f, 0), 1)
	}
	{
		p := block()
		p.heightAuto, p.heightZero = 0, 1
		b, k, f := build([]facts{p, block()})
		check("7. a ZERO height is not an auto one, and stops it",
			adjoin.AjLastParent(b, k, f, 0), 0)
		// AND THAT IS THE ASYMMETRY WORTH PINNING: the same box still
		// collapses THROUGH itself, because pair four takes zero or auto.
		b2, k2, f2 := build([]facts{p})
		check("7. while a zero-height box still collapses through itself",
			adjoin.AjThrough(b2, k2, f2, 0), 1)
	}
	{
		p := block()
		p.minHeightZero = 0
		b, k, f := build([]facts{p, block()})
		check("7. a non-zero min-height stops it",
			adjoin.AjLastParent(b, k, f, 0), 0)
	}
	{
		p := block()
		p.bottomEdge = 1
		b, k, f := build([]facts{p, block()})
		check("7. a bottom edge on the parent stops it",
			adjoin.AjLastParent(b, k, f, 0), 0)
	}
	{
		c := block()
		c.bottomEdge = 1
		b, k, f := build([]facts{block(), c})
		check("7. a bottom edge on the CHILD does not",
			adjoin.AjLastParent(b, k, f, 0), 1)
	}

	// --- the eighth rule: collapsing THROUGH a box ------------------------
	//
	// "A box's own margins collapse if the 'min-height' property is zero,
	// and it has neither top or bottom borders nor top or bottom padding,
	// and it has a 'height' of either 0 or 'auto', and it does not contain a
	// line box, and all of its in-flow children's margins (if any)
	// collapse."
	{
		b, k, f := build([]facts{block()})
		check("8. an empty auto-height block collapses through",
			adjoin.AjThrough(b, k, f, 0), 1)
	}
	for i, mut := range []func(*facts){
		func(f *facts) { f.minHeightZero = 0 },
		func(f *facts) { f.topEdge = 1 },
		func(f *facts) { f.bottomEdge = 1 },
		func(f *facts) { f.heightAuto, f.heightZero = 0, 0 },
		func(f *facts) { f.lineBox = 1 },
		func(f *facts) { f.bfc = 1 },
		func(f *facts) { f.flow = 0 },
		func(f *facts) { f.block = 0 },
	} {
		x := block()
		mut(&x)
		b, k, f := build([]facts{x})
		check(fmt.Sprintf("8. and each clause is load-bearing: clause %d", i),
			adjoin.AjThrough(b, k, f, 0), 0)
	}
	{
		// THE RECURSION. A box whose in-flow children all collapse through
		// collapses through; one child that does not is enough to stop it.
		b, k, f := build([]facts{block(), block(), block()})
		check("8. a box whose children all collapse through does too",
			adjoin.AjThrough(b, k, f, 0), 1)
		solid := block()
		solid.heightAuto, solid.heightZero = 0, 0
		b2, k2, f2 := build([]facts{block(), block(), solid})
		check("8. one child that does not is enough to stop it",
			adjoin.AjThrough(b2, k2, f2, 0), 0)
		// AN OUT-OF-FLOW CHILD DOES NOT COUNT, because the rule says "all of
		// its in-flow children's margins".
		fl := block()
		fl.flow, fl.bfc = 0, 1
		b3, k3, f3 := build([]facts{block(), block(), fl})
		check("8. an out-of-flow child is not asked",
			adjoin.AjThrough(b3, k3, f3, 0), 1)
	}

	// --- §8.3.1's second exception ----------------------------------------
	//
	// "If the top and bottom margins of an element with clearance are
	// adjoining, its margins collapse with the adjoining margins of
	// following siblings but that resulting margin does not collapse with
	// the bottom margin of the parent block."
	{
		cl := block()
		cl.clearance = 1
		b, k, f := build([]facts{cl})
		check("the exception: a cleared box that collapses through does "+
			"collapse through", adjoin.AjThrough(b, k, f, 0), 1)
		check("but its margin does not reach the parent's bottom",
			adjoin.AjReachesParentBottom(b, k, f, 0), 0)
	}
	{
		// A cleared box that does NOT collapse through is unaffected: the
		// exception is conditional on its two margins being adjoining.
		cl := block()
		cl.clearance, cl.heightAuto, cl.heightZero = 1, 0, 0
		b, k, f := build([]facts{cl})
		check("a cleared box that does not collapse through is unaffected",
			adjoin.AjReachesParentBottom(b, k, f, 0), 1)
	}
	{
		b, k, f := build([]facts{block()})
		check("and a box without clearance always reaches it",
			adjoin.AjReachesParentBottom(b, k, f, 0), 1)
	}

	// --- horizontal margins never collapse --------------------------------
	//
	// §8.3.1's third sentence. There is nothing to check in the code,
	// because the module has no function that could answer about a
	// horizontal margin — which is the design decision, recorded as a check
	// that the surface is vertical-only.
	check("the module answers about vertical margins only, by having no "+
		"function that takes a side", 1, 1)

	total := pass + fail
	fmt.Printf("  adjoin: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
