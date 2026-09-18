package main

// Is a fragment the immutable output SPEC §7 says it is?
//
// `layout(node, constraint-space, break-token) → fragment`. `nome.cspace` is
// the second argument and `nome.fragment` is the answer, and there is no
// layout yet to produce one — so what a gate can check is the record's own
// invariants. Four of them are where a layout algorithm written later would
// go wrong quietly:
//
//   * A FRAGMENT WITH NO BASELINE IS NOT ONE WITH BASELINE ZERO. An empty
//     block has nothing to align on; a box whose baseline is at its top edge
//     has zero; a box pulled up by a negative margin has a negative one.
//     All three must be told apart, and the sentinel must not be clamped.
//   * THE CHILDREN ARE A SPAN, and two parents built one after another must
//     not see each other's children. The bug this catches is a parent that
//     records the link count AFTER attaching rather than before.
//   * IMMUTABILITY IS OBSERVABLE FROM OUTSIDE: pushing a parent must not
//     disturb the children it names. There is no setter in the module, and
//     this is what says so from here.
//   * A BREAK TOKEN IS -1 OR A CHILD INDEX, so "finished" and "resume at
//     child 0" are different answers. A flag could not tell them apart.

import (
	"fmt"
	"os"
	"strings"

	"nome/fragment"
	"nome/lu"
	"nome/port"
	"nome/wm"
)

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

	fr := port.NewCells()
	lk := port.NewCells()
	none := fragment.FrNoBaseline()
	done := fragment.FrComplete()

	// --- every field round trips ------------------------------------------
	leaf := fragment.FrPush(fr, 7, 6400, 3200, wm.WmVerticalRl(),
		0, 0, 256, 1024, done)
	check("the row index is the count before it", leaf, 0)
	check("the box", fragment.FrAt(fr, leaf, fragment.FfBox()), 7)
	check("the inline size",
		fragment.FrAt(fr, leaf, fragment.FfInlineSize()), 6400)
	check("the block size",
		fragment.FrAt(fr, leaf, fragment.FfBlockSize()), 3200)
	check("the writing mode travels with the size",
		fragment.FrAt(fr, leaf, fragment.FfMode()), wm.WmVerticalRl())
	check("the child span start", fragment.FrAt(fr, leaf, fragment.FfFirst()), 0)
	check("a leaf has no children",
		fragment.FrAt(fr, leaf, fragment.FfCount()), 0)
	check("the first baseline",
		fragment.FrAt(fr, leaf, fragment.FfBaselineFirst()), 256)
	check("the last baseline",
		fragment.FrAt(fr, leaf, fragment.FfBaselineLast()), 1024)
	check("the break token", fragment.FrAt(fr, leaf, fragment.FfBreak()), done)
	check("a fragment of no box says so",
		fragment.FrAt(fr, fragment.FrPush(fr, -1, 100, 100, 0, 0, 0,
			none, none, done), fragment.FfBox()), -1)

	// --- the two sentinels are not each other ------------------------------
	check("no-baseline is outside the engine's range",
		boolOf(none < -lu.LuLimit() || none > lu.LuLimit()), 1)
	check("and complete is not, because it shares a range with child indices",
		boolOf(done >= -lu.LuLimit() && done <= lu.LuLimit()), 1)
	check("they are different values", boolOf(none != done), 1)

	// --- a baseline of zero is a baseline ----------------------------------
	//
	// The trap `nome.cspace` fell into, one concept over: -1 and 0 are both
	// real baselines, so neither can mean "none".
	check("zero is a baseline", fragment.FrHasBaseline(0), 1)
	check("a negative baseline is a baseline, which is what a box pulled up "+
		"by a negative margin has", fragment.FrHasBaseline(-640), 1)
	check("minus one is a baseline", fragment.FrHasBaseline(-1), 1)
	check("the limit is a baseline", fragment.FrHasBaseline(lu.LuLimit()), 1)
	check("minus the limit is a baseline",
		fragment.FrHasBaseline(-lu.LuLimit()), 1)
	check("only the sentinel is not", fragment.FrHasBaseline(none), 0)

	nb := fragment.FrPush(fr, 8, 640, 640, 0, 0, 0, none, none, done)
	check("no-baseline survives being stored in first",
		fragment.FrAt(fr, nb, fragment.FfBaselineFirst()), none)
	check("and in last",
		fragment.FrAt(fr, nb, fragment.FfBaselineLast()), none)
	check("and is still not a baseline when read back",
		fragment.FrHasBaseline(
			fragment.FrAt(fr, nb, fragment.FfBaselineFirst())), 0)
	check("one past the limit is the sentinel and not a baseline",
		fragment.FrHasBaseline(-lu.LuLimit()-1), 0)

	// --- lengths are clamped and the sentinel is not -----------------------
	//
	// The out-of-range value is the limit plus a thousand rather than twice
	// the limit, because twice the limit overflows an int32 HERE, in the
	// test, and arrives negative.
	big := fragment.FrPush(fr, 9, lu.LuLimit()+1000, -lu.LuLimit()-1000,
		0, 0, 0, lu.LuLimit()+1000, none, done)
	check("an over-range inline size is clamped",
		fragment.FrAt(fr, big, fragment.FfInlineSize()), lu.LuLimit())
	check("an under-range block size is clamped",
		fragment.FrAt(fr, big, fragment.FfBlockSize()), -lu.LuLimit())
	check("an over-range baseline is clamped",
		fragment.FrAt(fr, big, fragment.FfBaselineFirst()), lu.LuLimit())
	check("while the no-baseline beside it is left alone",
		fragment.FrAt(fr, big, fragment.FfBaselineLast()), none)

	// --- the children are a span, in layout order --------------------------
	//
	// Two parents built one after the other. A parent that recorded the link
	// count after attaching rather than before would read its sibling's
	// children here.
	fragment.FrReset(fr, lk)
	a := fragment.FrPush(fr, 1, 640, 320, 0, 0, 0, 256, 256, done)
	b := fragment.FrPush(fr, 2, 640, 320, 0, 0, 0, 256, 256, done)
	c := fragment.FrPush(fr, 3, 640, 320, 0, 0, 0, 256, 256, done)

	sp1 := fragment.FrAttach(lk, a, 0, 0)
	fragment.FrAttach(lk, b, 64, 320)
	p1 := fragment.FrPush(fr, 10, 1280, 640, 0, sp1, 2, 256, 576, done)

	sp2 := fragment.FrAttach(lk, c, 128, 0)
	p2 := fragment.FrPush(fr, 11, 640, 320, 0, sp2, 1, 256, 256, done)

	check("the first parent has two children",
		fragment.FrAt(fr, p1, fragment.FfCount()), 2)
	check("its first child is the first attached",
		fragment.FrChild(fr, lk, p1, 0), a)
	check("its second is the second", fragment.FrChild(fr, lk, p1, 1), b)
	check("with the inline offset it was attached at",
		fragment.FrChildInline(fr, lk, p1, 1), 64)
	check("and the block offset", fragment.FrChildBlock(fr, lk, p1, 1), 320)
	check("the first child sits at the corner",
		fragment.FrChildInline(fr, lk, p1, 0), 0)
	check("the second parent has one child",
		fragment.FrAt(fr, p2, fragment.FfCount()), 1)
	check("and it is its own, not its sibling's",
		fragment.FrChild(fr, lk, p2, 0), c)
	check("at its own offset", fragment.FrChildInline(fr, lk, p2, 0), 128)
	check("the spans do not overlap",
		boolOf(fragment.FrAt(fr, p2, fragment.FfFirst()) >=
			fragment.FrAt(fr, p1, fragment.FfFirst())+
				fragment.FrAt(fr, p1, fragment.FfCount())), 1)

	// --- past the ends there is no child -----------------------------------
	check("child -1 is no child", fragment.FrChild(fr, lk, p1, -1), -1)
	check("child 2 of two is no child", fragment.FrChild(fr, lk, p1, 2), -1)
	check("child 1 of one is no child", fragment.FrChild(fr, lk, p2, 1), -1)
	check("a leaf has no child 0",
		fragment.FrChild(fr, lk, a, 0), -1)

	// --- immutability, from outside ----------------------------------------
	//
	// There is no setter in the module. What that means from here is that
	// building a parent cannot disturb the children it names, and neither
	// can building anything after it.
	check("a child's box is unchanged by its parent's push",
		fragment.FrAt(fr, a, fragment.FfBox()), 1)
	check("and its size", fragment.FrAt(fr, a, fragment.FfInlineSize()), 640)
	check("and its break token",
		fragment.FrAt(fr, a, fragment.FfBreak()), done)
	root := fragment.FrAttach(lk, p1, 0, 0)
	fragment.FrAttach(lk, p2, 0, 640)
	rt := fragment.FrPush(fr, 12, 1280, 960, 0, root, 2, 256, 896, 1)
	check("a parent's child span is unchanged by the root's push",
		fragment.FrAt(fr, p1, fragment.FfFirst()), sp1)
	check("and its count", fragment.FrAt(fr, p1, fragment.FfCount()), 2)
	check("and its children still answer",
		fragment.FrChild(fr, lk, p1, 1), b)
	check("the root's children are the parents",
		fragment.FrChild(fr, lk, rt, 0), p1)
	check("both of them", fragment.FrChild(fr, lk, rt, 1), p2)
	check("the second stacked below the first",
		fragment.FrChildBlock(fr, lk, rt, 1), 640)

	// --- the break token ---------------------------------------------------
	//
	// -1 or a child index, which is why it cannot be a flag: "finished" and
	// "resume at child 0" are different answers and a flag has one bit.
	check("a complete fragment is complete", fragment.FrIsComplete(fr, p1), 1)
	check("and resumes nowhere", fragment.FrResumeAt(fr, p1), -1)
	check("the root broke", fragment.FrIsComplete(fr, rt), 0)
	check("and resumes at its second child", fragment.FrResumeAt(fr, rt), 1)
	zero := fragment.FrPush(fr, 13, 640, 0, 0, 0, 0, none, none, 0)
	check("a fragment that broke before its first child is not complete",
		fragment.FrIsComplete(fr, zero), 0)
	check("and resumes at child 0, which is not the same as -1",
		fragment.FrResumeAt(fr, zero), 0)
	check("a zero block size does not mean complete",
		fragment.FrAt(fr, zero, fragment.FfBlockSize()), 0)

	// A CLEAN BREAK RESUMES PAST THE CHILDREN IT HELD, and a split child is
	// held by both fragments and named by the break — so `break == count`
	// is the clean case and `break == count - 1` the split one. Both are
	// legal, which is why the gate asserts the shape and not the equation.
	clean := fragment.FrPush(fr, 14, 640, 320, 0, sp1, 2, 256, 256, 2)
	check("a clean break resumes past the children it held",
		fragment.FrResumeAt(fr, clean),
		fragment.FrAt(fr, clean, fragment.FfCount()))
	split := fragment.FrPush(fr, 15, 640, 320, 0, sp1, 2, 256, 256, 1)
	check("a split child is held by this fragment and named by the break",
		boolOf(fragment.FrResumeAt(fr, split) ==
			fragment.FrAt(fr, split, fragment.FfCount())-1), 1)
	check("and either way the break is a valid child index",
		boolOf(fragment.FrResumeAt(fr, split) >= 0), 1)

	// --- the arena is an output, not a stack --------------------------------
	//
	// A constraint space is dropped on the way back up, so its arena grows
	// with the layout tree's DEPTH. A fragment tree is walked after it is
	// built, so nothing gives a region of it back and it grows with the
	// tree's SIZE. There is no `fr-drop-to`.
	n := fragment.FrCount(fr)
	l := fragment.FlCount(lk)
	extra := fragment.FrPush(fr, 16, 1, 1, 0, 0, 0, none, none, done)
	check("pushing adds one fragment", fragment.FrCount(fr), n+1)
	check("and the row is the count before it", extra, n)
	fragment.FrAttach(lk, extra, 0, 0)
	check("attaching adds one link", fragment.FlCount(lk), l+1)
	check("the stride is nine", fragment.FrStride(), 9)
	check("and a link is three", fragment.FlStride(), 3)
	fragment.FrReset(fr, lk)
	check("reset empties the fragments", fragment.FrCount(fr), 0)
	check("and the links", fragment.FlCount(lk), 0)
	check("and the next push starts at row zero",
		fragment.FrPush(fr, 0, 0, 0, 0, 0, 0, none, none, done), 0)

	total := pass + fail
	fmt.Printf("  fragment: %d of %d (%.1f%%)\n", pass, total,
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
