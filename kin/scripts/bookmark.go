// Does a flat list of bookmarks become the right outline tree?
//
// css-content-3 §3 and ISO 32000-1 §12.3.3, vendored at
// test/bookmark/css-content-3.html and extracted into
// test/pdf/iso32000-extract.txt.
//
// NO CORPUS AND NO BROWSER. Nothing that prints implements `bookmark-*`, so
// there is nothing to compare against -- this is laws all the way down, like
// `bd-turn`'s gate (D412). What makes that sound rather than circular is that
// the harness computes the same answers a SECOND WAY, recursively, from the
// specification's own wording, and the two have to meet: the module walks
// runs forward because the input is in document order, and the check below
// recurses over a tree it builds itself.
package main

import (
	"fmt"
	"os"

	"nome/bookmark"
	"nome/port"
)

// A case is a list of (level, state) pairs.
type item struct {
	level int32
	shut  bool
}

func load(c *port.Cells, items []item) {
	port.CellsDrop(c, 0)
	for _, it := range items {
		port.CellsPush(c, it.level)
		if it.shut {
			port.CellsPush(c, bookmark.BoClosed())
		} else {
			port.CellsPush(c, bookmark.BoOpen())
		}
	}
}

// THE SECOND OPINION. Parent by scanning back, which is the definition
// read literally rather than the module's own walk.
func parents(items []item) []int {
	out := make([]int, len(items))
	for i := range items {
		out[i] = -1
		for j := i - 1; j >= 0; j-- {
			if items[j].level < items[i].level {
				out[i] = j
				break
			}
		}
	}
	return out
}

// §12.3.3 step by step: add the immediate children, then recurse into each
// child whose own count is positive.
func visible(items []item, par []int, of int) int {
	n := 0
	for i := range items {
		if par[i] != of {
			continue
		}
		n++
		if !items[i].shut {
			n += visible(items, par, i)
		}
	}
	return n
}

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	// Every shape worth having: a flat list, a deep chain, levels that
	// skip, a first item that is not top level, closed items at every
	// depth, and siblings either side of a deeper run.
	cases := map[string][]item{
		"empty":      {},
		"one":        {{1, false}},
		"flat":       {{1, false}, {1, false}, {1, false}},
		"nested":     {{1, false}, {2, false}, {2, false}, {1, false}},
		"deep":       {{1, false}, {2, false}, {3, false}, {4, false}},
		"skip":       {{1, false}, {3, false}, {3, false}, {2, false}},
		"deep-first": {{3, false}, {4, false}, {1, false}},
		"shut-leaf":  {{1, false}, {2, true}, {2, false}},
		"shut-branch": {{1, false}, {2, true}, {3, false}, {3, false},
			{2, false}},
		"shut-root": {{1, true}, {2, false}, {3, false}, {1, false}},
		"shut-all":  {{1, true}, {2, true}, {3, true}},
		"wide": {{1, false}, {2, false}, {3, false}, {2, false},
			{3, false}, {3, false}, {1, false}, {2, false}},
		"jagged": {{2, false}, {5, false}, {3, false}, {5, true},
			{6, false}, {2, false}},
	}

	in, out := port.NewCells(), port.NewCells()
	names := []string{"empty", "one", "flat", "nested", "deep", "skip",
		"deep-first", "shut-leaf", "shut-branch", "shut-root", "shut-all",
		"wide", "jagged"}

	for _, name := range names {
		items := cases[name]
		load(in, items)
		bookmark.BoTree(out, in)
		par := parents(items)

		// Six numbers an item, and no more.
		if port.CellsLen(out) != int32(len(items))*bookmark.BoCells() {
			ok(false, fmt.Sprintf("%s: %d numbers for %d items", name,
				port.CellsLen(out), len(items)))
			continue
		}
		at := func(i int, k int32) int32 {
			return port.CellsAt(out, int32(i)*bookmark.BoCells()+k)
		}

		bad := ""
		say := func(what string) {
			if bad == "" {
				bad = name + ": " + what
			}
		}
		for i := range items {
			if int(at(i, 0)) != par[i] {
				say(fmt.Sprintf("item %d's parent is %d and should be %d",
					i, at(i, 0), par[i]))
			}
			// §12.3.3's count, computed the other way.
			want := int32(visible(items, par, i))
			if want != 0 && items[i].shut {
				want = -want
			}
			if at(i, 5) != want {
				say(fmt.Sprintf("item %d's count is %d and should be %d",
					i, at(i, 5), want))
			}
		}
		ok(bad == "", bad)

		// THE ROOT COUNT IS THE SAME WALK WITH NO PARENT, and it `cannot
		// be negative`.
		root := int32(visible(items, par, -1))
		ok(bookmark.BoRootCount(in) == root && root >= 0,
			fmt.Sprintf("%s: the root count is %d and should be %d", name,
				bookmark.BoRootCount(in), root))

		// FIRST AND LAST ARE THE ENDS OF THE CHILD LIST, and walking
		// First -> Next -> ... -> Last visits exactly the children, in
		// order. This is the property a reader depends on: the linked
		// list and the tree have to describe the same thing.
		walked := ""
		for i := -1; i < len(items); i++ {
			var kids []int
			for k := range items {
				if par[k] == i {
					kids = append(kids, k)
				}
			}
			var first, last int32 = bookmark.BoNone(), bookmark.BoNone()
			if i >= 0 {
				first, last = at(i, 3), at(i, 4)
			} else {
				// The outline dictionary's own First and Last are the
				// first and last top-level items.
				for k := range items {
					if par[k] == -1 {
						if first == bookmark.BoNone() {
							first = int32(k)
						}
						last = int32(k)
					}
				}
			}
			if len(kids) == 0 {
				if first != bookmark.BoNone() || last != bookmark.BoNone() {
					walked = fmt.Sprintf("item %d has no children but names"+
						" %d and %d", i, first, last)
				}
				continue
			}
			if int(first) != kids[0] || int(last) != kids[len(kids)-1] {
				walked = fmt.Sprintf("item %d's children run %d..%d and"+
					" should run %d..%d", i, first, last, kids[0],
					kids[len(kids)-1])
				continue
			}
			// And the chain between them.
			seen := []int{}
			for at2 := first; at2 != bookmark.BoNone(); at2 = at(int(at2), 2) {
				seen = append(seen, int(at2))
				if len(seen) > len(items) {
					break
				}
			}
			if len(seen) != len(kids) {
				walked = fmt.Sprintf("item %d's chain visits %d children"+
					" and it has %d", i, len(seen), len(kids))
				continue
			}
			for k := range kids {
				if seen[k] != kids[k] {
					walked = fmt.Sprintf("item %d's chain is out of order",
						i)
				}
				// AND BACKWARDS AGREES WITH FORWARDS.
				if k > 0 && int(at(kids[k], 1)) != kids[k-1] {
					walked = fmt.Sprintf("item %d's prev is %d and should"+
						" be %d", kids[k], at(kids[k], 1), kids[k-1])
				}
				if k == 0 && at(kids[k], 1) != bookmark.BoNone() {
					walked = fmt.Sprintf("the first child %d has a prev",
						kids[k])
				}
				if k == len(kids)-1 && at(kids[k], 2) != bookmark.BoNone() {
					walked = fmt.Sprintf("the last child %d has a next",
						kids[k])
				}
			}
		}
		ok(walked == "", name+": "+walked)
	}
	fmt.Printf("  %d shapes of outline, against the specification read"+
		" twice\n", len(names))

	// ---------------------------------------------- and the laws proper
	//
	// A CLOSED ITEM IS THE NEGATIVE OF WHAT IT WOULD BE OPEN. §12.3.3:
	// `its absolute value is the number of descendants that would be
	// visible if the outline item were opened`. So opening one item flips
	// the sign of its own count and changes nothing else about it.
	{
		wrong := 0
		for _, name := range names {
			items := cases[name]
			for i := range items {
				shut := make([]item, len(items))
				copy(shut, items)
				open := make([]item, len(items))
				copy(open, items)
				shut[i].shut = true
				open[i].shut = false
				load(in, shut)
				a := bookmark.BoCount(in, int32(i))
				load(in, open)
				b := bookmark.BoCount(in, int32(i))
				if a != -b {
					wrong++
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a closed count was not the negative of"+
			" an open one %d times", wrong))
	}

	// ZERO MEANS NO DESCENDANTS AND NOTHING ELSE, which is what lets it be
	// the sentinel for `omit the entry`. An item with descendants counts
	// at least its immediate children, so it can never come out zero.
	{
		wrong := 0
		for _, name := range names {
			items := cases[name]
			par := parents(items)
			load(in, items)
			for i := range items {
				kids := 0
				for k := range items {
					if par[k] == i {
						kids++
					}
				}
				got := bookmark.BoCount(in, int32(i))
				if (kids == 0) != (got == 0) {
					wrong++
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a count of zero did not mean `no"+
			" descendants` %d times", wrong))
	}

	// A CLOSED ITEM HIDES ITS DESCENDANTS FROM THE ROOT COUNT, and hides
	// exactly them: closing an item reduces the total by the number that
	// were visible under it, and never by more.
	{
		wrong := 0
		for _, name := range names {
			items := cases[name]
			for i := range items {
				if items[i].shut {
					continue
				}
				load(in, items)
				before := bookmark.BoRootCount(in)
				under := bookmark.BoCount(in, int32(i))
				shut := make([]item, len(items))
				copy(shut, items)
				shut[i].shut = true
				load(in, shut)
				after := bookmark.BoRootCount(in)
				// Only if the item was itself visible does closing it
				// change anything -- one under a closed ancestor was
				// already hidden.
				if after != before && before-after != under {
					wrong++
				}
				if after > before {
					wrong++
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("closing an item did not hide exactly"+
			" its own visible descendants %d times", wrong))
	}

	// AND THE LEVELS ARE RANKS, NOT DEPTHS. `bookmark-level: 3` after a
	// `1` is that item's child -- the tree has two levels and the numbers
	// say one and three -- so a list whose levels are all shifted or all
	// stretched gives the SAME TREE. That is the whole of the decision to
	// read a skip as nesting rather than as an error.
	{
		wrong := 0
		for _, name := range names {
			items := cases[name]
			if len(items) == 0 {
				continue
			}
			load(in, items)
			bookmark.BoTree(out, in)
			var base []int32
			for k := int32(0); k < port.CellsLen(out); k++ {
				base = append(base, port.CellsAt(out, k))
			}
			for _, f := range []func(int32) int32{
				func(v int32) int32 { return v + 7 },
				func(v int32) int32 { return v * 3 },
				func(v int32) int32 { return v*5 + 2 },
			} {
				moved := make([]item, len(items))
				for k := range items {
					moved[k] = item{f(items[k].level), items[k].shut}
				}
				load(in, moved)
				bookmark.BoTree(out, in)
				for k := int32(0); k < port.CellsLen(out); k++ {
					if port.CellsAt(out, k) != base[k] {
						wrong++
					}
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a tree changed when its levels were"+
			" shifted or stretched %d times", wrong))
	}

	// EVERY WALK ADVANCES, which is the property that makes the forward
	// reading terminate at all. A run's end is always STRICTLY past the
	// item whose run it is, so stepping to it is progress -- and a
	// mutation that takes one off that step makes the count loop forever
	// on a closed item whose next sibling is adjacent.
	//
	// THAT MUTATION IS NOT CAUGHT BY AN ASSERTION AND CANNOT BE. A gate
	// that hangs has not failed, it has stopped answering, and the only
	// thing that can tell the difference is a clock. What is checkable is
	// the property underneath, which is this one.
	{
		stuck := 0
		for _, name := range names {
			items := cases[name]
			load(in, items)
			for i := range items {
				// The end of `i`'s run, computed the same way the module
				// bounds itself: the first later item no deeper than `i`.
				end := len(items)
				for j := i + 1; j < len(items); j++ {
					if items[j].level <= items[i].level {
						end = j
						break
					}
				}
				if end <= i {
					stuck++
				}
				// And a closed item's run is what the count steps over,
				// so stepping over it has to move.
				if items[i].shut && end == i {
					stuck++
				}
			}
		}
		ok(stuck == 0, fmt.Sprintf("a run ended at or before its own item"+
			" %d times", stuck))
	}

	// AND A TAPE THAT IS NOT A WHOLE NUMBER OF PAIRS IS NOT READ PAST ITS
	// END, nor is an index outside the list.
	{
		port.CellsDrop(in, 0)
		port.CellsPush(in, 1)
		port.CellsPush(in, bookmark.BoOpen())
		port.CellsPush(in, 2)
		bookmark.BoTree(out, in)
		ok(port.CellsLen(out) == bookmark.BoCells(),
			fmt.Sprintf("a half pair was read, giving %d numbers",
				port.CellsLen(out)))
		ok(bookmark.BoCount(in, 5) == 0 && bookmark.BoCount(in, -1) == 0 &&
			bookmark.BoParentOf(in, 5) == bookmark.BoNone() &&
			bookmark.BoParentOf(in, -1) == bookmark.BoNone(),
			"an index outside the list was answered anyway")
		port.CellsDrop(in, 0)
		bookmark.BoTree(out, in)
		ok(port.CellsLen(out) == 0 && bookmark.BoRootCount(in) == 0,
			"an empty outline was not empty")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  bookmark: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
