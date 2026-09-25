// Footnotes: the area, the numbers, and how much of a page is left.
//
// css-gcpm-3 §2, vendored at test/running/css-gcpm-3.html. The section ends
// with the issue `We need an algorithm for laying out footnotes`, so there is
// nothing to read a second time and no corpus to render: what the module
// answers is a decision.
//
// SO THE GATE IS THE PROPERTIES THAT MAKE THE DECISION SAFE, and the first one
// is the reason the module exists:
//
//   - `fn-used` is MONOTONE in the number of units taken. One more unit is
//     more body height, and the calls it carries are more footnote area or the
//     same, never less. That is what makes the feedback SPEC §2.2 warns about
//     -- an area that takes the line that called it -- a forward scan rather
//     than an iteration with a cap and a tie-break.
//   - `fn-take` therefore answers the LARGEST fitting count: it fits, and one
//     more does not.
//   - AND IT ALWAYS TAKES AT LEAST ONE UNIT, which is the termination proof:
//     a document is paginated in finitely many pages because every page
//     consumes something.
//   - A page with no footnotes has no area and no separator -- §2.1.
//   - A footnote's number follows its place in the DOCUMENT, not the page --
//     §2.5.2, which says so because the two differ.
//   - A forced break never violates orphans or widows -- §2.8, which says the
//     user agent `must honor widow and orphan settings when doing this`.
package main

import (
	"fmt"
	"os"

	"nome/footnote"
	"nome/lu"
	"nome/port"
)

var (
	pass, fail int
	shown      []string
	verbose    bool
)

func ok(good bool, what string) {
	if good {
		pass++
		return
	}
	fail++
	if verbose && len(shown) < 40 {
		shown = append(shown, "    "+what)
	}
}

// A deterministic stream, so a failure is reproducible from its seed.
type rng uint64

func (r *rng) next(n int32) int32 {
	*r = *r*6364136223846793005 + 1442695040888963407
	return int32((uint64(*r) >> 33) % uint64(n))
}

func page(units []int32, calls []int32) *port.Cells {
	c := port.NewCells()
	for i := range units {
		port.CellsPush(c, units[i])
		port.CellsPush(c, calls[i])
	}
	return c
}

func tape(vs []int32) *port.Cells {
	c := port.NewCells()
	for _, v := range vs {
		port.CellsPush(c, v)
	}
	return c
}

func main() {
	verbose = len(os.Args) > 3 && os.Args[3] == "-v"

	// --------------------------------------------------- §2.3's three values
	{
		ok(footnote.FnInlines(footnote.FnDisplayBlock(), 0) == 0 &&
			footnote.FnInlines(footnote.FnDisplayBlock(), 1) == 0,
			"block is not a block")
		ok(footnote.FnInlines(footnote.FnDisplayInline(), 0) == 1 &&
			footnote.FnInlines(footnote.FnDisplayInline(), 1) == 1,
			"inline is not an inline")
		// `compact` is a question about the OTHER footnotes: `if two or more
		// footnotes could fit on the same line in the footnote area, they
		// should be placed inline`.
		ok(footnote.FnInlines(footnote.FnDisplayCompact(), 0) == 0,
			"a compact footnote alone on its line went inline")
		ok(footnote.FnInlines(footnote.FnDisplayCompact(), 1) == 1,
			"two compact footnotes on one line did not go inline")
	}

	// ----------------------------------------------------- §2.5's numbering
	//
	// THE NUMBER IS THE DOCUMENT INDEX AND NOT THE PLACEMENT ORDER, which is
	// what §2.5.2 is about: `a footnote element may sometimes be placed on the
	// page after the footnote call, but the same counter value must be used
	// for both`. So a deferred body keeps its number, and the test is that
	// the number does not depend on when it was placed.
	{
		for i := int32(0); i < 20; i++ {
			ok(footnote.FnNumber(i, 0) == i+1,
				fmt.Sprintf("footnote %d is numbered %d", i,
					footnote.FnNumber(i, 0)))
		}
		// §2.5.2's `counter-reset: footnote` on the page: the base is the
		// first footnote counted, and numbering starts at one again.
		ok(footnote.FnNumber(7, 7) == 1, "a reset page does not start at one")
		ok(footnote.FnNumber(9, 7) == 3, "a reset page counts wrongly")
		ok(footnote.FnNumber(3, 7) == 0,
			"a footnote before the reset was numbered")
		// Placement order is irrelevant: whatever order the bodies land in,
		// the pairs (index, number) are the same set.
		order := []int32{4, 0, 3, 1, 2}
		for _, i := range order {
			ok(footnote.FnNumber(i, 0) == i+1,
				fmt.Sprintf("placed %d out of order and it renumbered", i))
		}
	}

	// ------------------------------------------------------- §2.4's area
	{
		notes := tape([]int32{1280, 640, 2560})
		rule := int32(512)
		// §2.1: no footnotes, no separator and no area.
		ok(footnote.FnAreaHeight(rule, 0, 0) == 0,
			"a page with no footnotes has an area")
		ok(footnote.FnAreaHeight(rule, 1280, 1) == 1792,
			fmt.Sprintf("one footnote makes an area of %d",
				footnote.FnAreaHeight(rule, 1280, 1)))
		// §2.4.2's exception: a page with no body content has no limit, or
		// the last page of a document could not be finished.
		ok(footnote.FnUsedMaxHeight(4096, 40960, 0) == lu.LuNone(),
			"a page of only footnotes was limited")
		ok(footnote.FnUsedMaxHeight(4096, 40960, 640) == 4096,
			"a specified max-height was not used")
		// And nome's default is half the page area, stated in the module.
		ok(footnote.FnUsedMaxHeight(lu.LuNone(), 40960, 640) == 20480,
			fmt.Sprintf("the default limit is %d",
				footnote.FnUsedMaxHeight(lu.LuNone(), 40960, 640)))
		ok(footnote.FnDefaultMaxHeight(40960) == 20480,
			"half of a page is not half of a page")
		// THE FIRST BODY IS UNCONDITIONAL and the rest answer to the limit:
		// deferring a body taller than the limit would defer it for ever.
		ok(footnote.FnPlace(notes, 0, 3, rule, 1) == 1,
			fmt.Sprintf("a limit of one unit took %d bodies",
				footnote.FnPlace(notes, 0, 3, rule, 1)))
		ok(footnote.FnPlace(notes, 0, 3, rule, lu.LuNone()) == 3,
			"an unlimited area refused a body")
		ok(footnote.FnPlace(notes, 0, 0, rule, lu.LuNone()) == 0,
			"an area took a body nobody called")
		ok(footnote.FnPlace(notes, 0, 3, rule, 2432) == 2,
			fmt.Sprintf("a limit of 2432 took %d bodies",
				footnote.FnPlace(notes, 0, 3, rule, 2432)))
		ok(footnote.FnPlacedHeight(notes, 0, 3) == 4480,
			fmt.Sprintf("three bodies are %d tall",
				footnote.FnPlacedHeight(notes, 0, 3)))
		ok(footnote.FnPlacedHeight(notes, 1, 2) == 3200,
			"a body run from the middle measures wrongly")
		// The count a limit allows never makes an area that breaks it,
		// except for that unconditional first body.
		for limit := int32(0); limit < 6000; limit += 137 {
			n := footnote.FnPlace(notes, 0, 3, rule, limit)
			high := footnote.FnPlacedHeight(notes, 0, n)
			ok(n == 1 || footnote.FnFitsArea(rule, high, n, limit) == 1,
				fmt.Sprintf("a limit of %d took %d bodies making %d", limit,
					n, footnote.FnAreaHeight(rule, high, n)))
		}
	}

	// ------------------------------------------- §2.4.2's own example
	//
	// THE LAST PAGE OF A DOCUMENT: no body content left, only the bodies whose
	// calls were on the page before. That is the case the exception is written
	// for -- `unless the page contains only footnotes (as may happen on the
	// last page of a document)` -- and without it such a page could not be
	// finished, because the limit would defer for ever what nothing follows.
	{
		empty := page([]int32{}, []int32{})
		left := tape([]int32{20480, 20480, 20480})
		high, rule := int32(40960), int32(512)
		ok(footnote.FnUnits(empty) == 0, "an empty page has units")
		ok(footnote.FnTake(empty, left, 0, rule, high, 4096) == 0,
			"an empty page took a unit")
		limit := footnote.FnUsedMaxHeight(4096, high,
			footnote.FnHeightThrough(empty, 0))
		ok(limit == lu.LuNone(),
			fmt.Sprintf("the last page's limit is %d", limit))
		ok(footnote.FnPlace(left, 0, 3, rule, limit) == 3,
			"the last page of a document refused a body")
		// And with body content on it, the same page limits the area again.
		ok(footnote.FnUsedMaxHeight(4096, high, 640) == 4096,
			"a page with a line on it was unlimited")
	}

	// -------------------------------------------------------- the scan
	//
	// The claim is monotonicity, so the test is a sweep of pages with
	// footnotes scattered through them.
	var r rng = 20260924
	sweeps, overflowed, deferred, onlyNotes := 0, 0, 0, 0
	for trial := 0; trial < 400; trial++ {
		n := 1 + r.next(24)
		units := make([]int32, n)
		calls := make([]int32, n)
		notes := []int32{}
		for i := range units {
			units[i] = 320 + r.next(12)*320
			if r.next(3) == 0 {
				calls[i] = 1
				if r.next(7) == 0 {
					calls[i] = 2
				}
			}
			for c := int32(0); c < calls[i]; c++ {
				notes = append(notes, 320+r.next(10)*320)
			}
		}
		up := page(units, calls)
		nt := tape(notes)
		rule := int32(512) * r.next(2)
		high := 2560 + r.next(20)*640
		limit := lu.LuNone()
		if r.next(2) == 0 {
			limit = 640 + r.next(10)*640
		}
		from := int32(0)
		if len(notes) > 2 {
			from = r.next(2)
		}
		sweeps++

		// MONOTONE: the cost never falls as more units are taken.
		prev := int32(-1)
		for k := int32(0); k <= n; k++ {
			used := footnote.FnUsed(up, nt, from, k, rule, high, limit)
			ok(used >= prev,
				fmt.Sprintf("trial %d: taking %d units costs %d after %d",
					trial, k, used, prev))
			prev = used
			// And the cost of k units is at least the height of those units:
			// the area is never negative.
			ok(used >= footnote.FnHeightThrough(up, k),
				fmt.Sprintf("trial %d: %d units cost less than they are tall",
					trial, k))
		}
		// SO THE FITTING COUNTS ARE A PREFIX, which is what makes the scan
		// legitimate: no k fits after one that does not.
		seenBad := false
		for k := int32(0); k <= n; k++ {
			fits := footnote.FnFits(up, nt, from, k, rule, high, limit) == 1
			if !fits {
				seenBad = true
			}
			ok(!(fits && seenBad),
				fmt.Sprintf("trial %d: %d units fit after a count that did"+
					" not", trial, k))
		}
		// AND `fn-take` IS THE LARGEST ONE, with at least one unit taken.
		took := footnote.FnTake(up, nt, from, rule, high, limit)
		if took < n {
			overflowed++
		}
		ok(took >= 1 && took <= n,
			fmt.Sprintf("trial %d: took %d of %d units", trial, took, n))
		if took < n {
			ok(footnote.FnFits(up, nt, from, took+1, rule, high,
				limit) == 0,
				fmt.Sprintf("trial %d: stopped at %d and %d fitted", trial,
					took, took+1))
		}
		ok(footnote.FnFits(up, nt, from, took, rule, high, limit) == 1 ||
			took == 1,
			fmt.Sprintf("trial %d: took %d units and they do not fit", trial,
				took))
		// THE AREA THIS PAGE SHOWS IS THE CALLS IT TOOK, and no more: a body
		// whose call is on a later page is not on this one.
		want := footnote.FnCallsThrough(up, took)
		placed := footnote.FnPlace(nt, from, want, rule,
			footnote.FnUsedMaxHeight(limit, high,
				footnote.FnHeightThrough(up, took)))
		if placed < want {
			deferred++
		}
		if want > 0 && footnote.FnHeightThrough(up, took) == 0 {
			onlyNotes++
		}
		ok(placed <= want,
			fmt.Sprintf("trial %d: placed %d bodies for %d calls", trial,
				placed, want))
		// AND WHAT THE PAGE HOLDS ACTUALLY FITS ON IT, measured from the
		// parts rather than through `fn-used`: the units' own height plus the
		// area their calls demand. A cost that forgot to charge for the area
		// would satisfy every property above and overfill every page.
		{
			bodyH := footnote.FnHeightThrough(up, took)
			areaH := footnote.FnAreaHeight(rule,
				footnote.FnPlacedHeight(nt, from, placed), placed)
			ok(bodyH+areaH <= high || took == 1,
				fmt.Sprintf("trial %d: %d units and an area of %d is %d on a"+
					" page of %d", trial, took, areaH, bodyH+areaH, high))
		}
		if want == 0 {
			ok(footnote.FnAreaHeight(rule,
				footnote.FnPlacedHeight(nt, from, placed), placed) == 0,
				fmt.Sprintf("trial %d: a page with no calls has an area",
					trial))
		}
		// AND PAGINATION TERMINATES: walking the page tape one page at a
		// time consumes it, because every page takes at least one unit.
		{
			at, pages := int32(0), 0
			for at < n && pages < 200 {
				rest := page(units[at:], calls[at:])
				step := footnote.FnTake(rest, nt,
					footnote.FnCallsThrough(up, at), rule, high, limit)
				ok(step >= 1, fmt.Sprintf("trial %d: a page took %d units at"+
					" %d", trial, step, at))
				at += step
				pages++
			}
			ok(at == n, fmt.Sprintf("trial %d: pagination stopped at %d of %d",
				trial, at, n))
		}
	}

	// ------------------------------------------------------- §2.8's policy
	for policy := int32(0); policy <= 2; policy++ {
		for lines := int32(1); lines <= 9; lines++ {
			for line := int32(0); line < lines; line++ {
				for orphans := int32(1); orphans <= 3; orphans++ {
					for widows := int32(1); widows <= 3; widows++ {
						// A body that fits forces nothing.
						ok(footnote.FnBreakAt(policy, 1, line, lines, orphans,
							widows) == -1,
							fmt.Sprintf("policy %d broke a page for a"+
								" footnote that fits", policy))
						at := footnote.FnBreakAt(policy, 0, line, lines,
							orphans, widows)
						if policy == footnote.FnPolicyAuto() {
							ok(at == -1, fmt.Sprintf("auto forced a break"+
								" at %d", at))
							continue
						}
						if policy == footnote.FnPolicyBlock() {
							ok(at == 0, fmt.Sprintf("block broke at %d", at))
							continue
						}
						// `line`: at or before the call's line, and either
						// before the paragraph or legal for both settings.
						ok(at >= 0 && at <= line,
							fmt.Sprintf("%d/%d/%d/%d: broke at %d", lines,
								line, orphans, widows, at))
						ok(at == 0 || at >= orphans,
							fmt.Sprintf("%d/%d/%d/%d: broke at %d, leaving"+
								" %d orphans", lines, line, orphans, widows,
								at, at))
						ok(at == 0 || lines-at >= widows,
							fmt.Sprintf("%d/%d/%d/%d: broke at %d, leaving"+
								" %d widows", lines, line, orphans, widows,
								at, lines-at))
						// AND IT IS AS LATE AS THE SETTINGS ALLOW: the next
						// line up is either past the call or illegal.
						if at > 0 && at < line {
							ok(at+1 > lines-widows,
								fmt.Sprintf("%d/%d/%d/%d: broke at %d when"+
									" %d was legal", lines, line, orphans,
									widows, at, at+1))
						}
						ok((footnote.FnBreaksParagraph(policy, 0, line, lines,
							orphans, widows) == 1) == (at == 0),
							"the paragraph moved without a break before it")
					}
				}
			}
		}
	}
	// A cramped paragraph makes `line` and `block` the same answer, by
	// `line`'s own arithmetic: a call inside the orphans leaves no legal line.
	ok(footnote.FnBreakAt(footnote.FnPolicyLine(), 0, 1, 8, 3, 2) == 0,
		"a call inside the orphans did not move the paragraph")
	ok(footnote.FnBreakAt(footnote.FnPolicyLine(), 0, 7, 8, 2, 3) == 5,
		fmt.Sprintf("widows did not pull the break back: %d",
			footnote.FnBreakAt(footnote.FnPolicyLine(), 0, 7, 8, 2, 3)))

	total := pass + fail
	fmt.Printf("  %d sweeps: %d pages overflowed, %d deferred a body, %d"+
		" held only footnotes\n", sweeps, overflowed, deferred, onlyNotes)
	fmt.Printf("  3 policies over 9 paragraph lengths, 3 orphans, 3 widows\n")
	fmt.Printf("  footnote: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
