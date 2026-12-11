// Which value of a named string does a page get?
//
// css-gcpm-3 §1.1.2, vendored at test/running/css-gcpm-3.html. There is no
// corpus and no renderer here, and that is the section's doing: the four
// keywords are four SENTENCES about a table, and no browser implements them
// -- Chromium has none of this, which is what Phase 6's own heading says.
//
// SO THE GATE IS THE SENTENCES, TWICE. Each keyword is asserted against a
// second reading of it written in this file -- `first` is the first
// assignment on the page or the entry value, and so on -- computed from the
// same table by code that shares nothing with nome. Two readings of one
// sentence agreeing is worth more than one reading restated, and it is the
// only oracle a Working Draft nobody has implemented can have.
//
// AND THE SPECIFICATION'S OWN FIGURES ARE THREE OF THE CASES. §1.1.2 walks
// through a document whose pages differ in exactly the way the keywords are
// about, and says in prose what each page shows: `the start value is empty,
// as the string had not yet been set at the start of the page`; `since the
// page starts with an h2, the start value is the value of that head`; `since
// there's not an h2 at the top of this page, the start value is the exit
// value of the previous page`. Those three are built here by name.
package main

import (
	"fmt"
	"os"

	"nome/port"
	"nome/running"
)

// One assignment: the page it happened on, whether the element making it
// leads the page, and an opaque value.
type row struct {
	page  int32
	leads int32
	value int32
}

func table(rows []row) *port.Cells {
	c := port.NewCells()
	for _, r := range rows {
		port.CellsPush(c, r.page)
		port.CellsPush(c, r.leads)
		port.CellsPush(c, r.value)
	}
	return c
}

// §1.1.2 read again, in this file, from the words rather than from the code.
const none = int32(-1)

func exitValue(rows []row, page int32) int32 {
	v := none
	for _, r := range rows {
		if r.page <= page {
			v = r.value
		}
	}
	return v
}

func entryValue(rows []row, page int32) int32 {
	return exitValue(rows, page-1)
}

func firstOn(rows []row, page int32) (int32, bool) {
	for _, r := range rows {
		if r.page == page {
			return r.value, true
		}
	}
	return none, false
}

func leadsOn(rows []row, page int32) bool {
	for _, r := range rows {
		if r.page == page {
			return r.leads == 1
		}
	}
	return false
}

// `first`: the value of the first assignment on the page. If there is no
// assignment on the page, the entry value.
func wantFirst(rows []row, page int32) int32 {
	if v, there := firstOn(rows, page); there {
		return v
	}
	return entryValue(rows, page)
}

// `start`: if the element is the first element on the page, the value of the
// first assignment. Otherwise the entry value.
func wantStart(rows []row, page int32) int32 {
	if leadsOn(rows, page) {
		v, _ := firstOn(rows, page)
		return v
	}
	return entryValue(rows, page)
}

// `last`: the exit value of the named string.
func wantLast(rows []row, page int32) int32 {
	return exitValue(rows, page)
}

// `first-except`: identical to first, except that the empty string is used on
// the page where the value is assigned.
func wantFirstExcept(rows []row, page int32) int32 {
	if _, there := firstOn(rows, page); there {
		return none
	}
	return wantFirst(rows, page)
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
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}

	// ------------------------------------------- the four, over five shapes
	//
	// A page with two assignments, a page with none, a page whose
	// assignment LEADS it and one whose does not, and a page before any
	// assignment has happened. Every keyword differs from another one on at
	// least one of them, which is what makes the four distinguishable at
	// all.
	shapes := []struct {
		name string
		rows []row
	}{
		{"nothing at all", nil},
		{"one, leading, on page 2", []row{{2, 1, 20}}},
		{"one, not leading, on page 2", []row{{2, 0, 20}}},
		{"two on page 2, the first leading",
			[]row{{2, 1, 20}, {2, 0, 21}}},
		{"two on page 2, neither leading",
			[]row{{2, 0, 20}, {2, 0, 21}}},
		{"one on page 1 and one on page 3",
			[]row{{1, 0, 10}, {3, 1, 30}}},
		{"three pages running", []row{{1, 1, 10}, {2, 1, 20},
			{3, 1, 30}}},
	}
	kinds := []struct {
		name string
		id   func() int32
		want func([]row, int32) int32
	}{
		{"first", running.RnFirst, wantFirst},
		{"start", running.RnStart, wantStart},
		{"last", running.RnLast, wantLast},
		{"first-except", running.RnFirstExcept, wantFirstExcept},
	}
	for _, s := range shapes {
		t := table(s.rows)
		for page := int32(0); page <= 5; page++ {
			for _, k := range kinds {
				got := running.RnOf(t, page, k.id())
				want := k.want(s.rows, page)
				ok(got == want,
					fmt.Sprintf("%s, page %d, %s: nome says %d and"+
						" §1.1.2 says %d", s.name, page, k.name, got,
						want))
			}
		}
	}

	// ------------------------------------------- the specification's figures
	//
	// §1.1.2's walkthrough, whose prose says what three pages show. The
	// document is chapters opening with an `h2` that sets `heading`, so a
	// page either opens with one, contains one further down, or contains
	// none.
	{
		// Page 1 has no assignment yet, page 2 opens with one, page 3
		// contains one below the top, page 4 has none.
		rows := []row{{2, 1, 200}, {3, 0, 300}}
		t := table(rows)
		// `The start value is empty, as the string had not yet been set
		// at the start of the page.`
		ok(running.RnOf(t, 1, running.RnStart()) == none,
			"page 1's start value is not empty")
		// `Since the page starts with an h2, the start value is the value
		// of that head.`
		ok(running.RnOf(t, 2, running.RnStart()) == 200,
			"page 2's start value is not its own head")
		// `Since there's not an h2 at the top of this page, the start
		// value is the exit value of the previous page.`
		ok(running.RnOf(t, 3, running.RnStart()) == 200,
			"page 3's start value is not the previous page's exit value")
		// AND THE OTHER TWO COLUMNS OF THE SAME FIGURE: `first` takes the
		// head on the page it is on, and `last` carries it forward.
		ok(running.RnOf(t, 3, running.RnFirst()) == 300,
			"page 3's first value is not the head on it")
		ok(running.RnOf(t, 4, running.RnFirst()) == 300,
			"page 4's first value is not carried forward")
		ok(running.RnOf(t, 4, running.RnLast()) == 300,
			"page 4's last value is not carried forward")
	}

	// -------------------------------------- what makes the four different
	//
	// A keyword that agreed with another on every page would be a keyword
	// nothing could tell apart from it, and a gate that only checked the
	// four against their own definitions would not notice. So the pairs
	// are required to DIFFER somewhere.
	{
		rows := []row{{2, 1, 200}, {2, 0, 201}, {4, 0, 400}}
		t := table(rows)
		for i := 0; i < len(kinds); i++ {
			for j := i + 1; j < len(kinds); j++ {
				differs := false
				for page := int32(0); page <= 5; page++ {
					if running.RnOf(t, page, kinds[i].id()) !=
						running.RnOf(t, page, kinds[j].id()) {
						differs = true
					}
				}
				ok(differs, fmt.Sprintf("%s and %s agree on every page",
					kinds[i].name, kinds[j].name))
			}
		}
	}

	// ------------------------------------------------- and the two values
	//
	// The entry value is the previous page's exit value, which is a
	// sentence about two pages and is the only place page ORDER matters.
	{
		rows := []row{{1, 0, 10}, {3, 0, 30}}
		t := table(rows)
		for page := int32(1); page <= 5; page++ {
			ok(running.RnEntry(t, page) == running.RnExit(t, page-1),
				fmt.Sprintf("page %d's entry value is not page %d's exit"+
					" value", page, page-1))
		}
		// AND AN ASSIGNMENT ON A LATER PAGE DOES NOT REACH AN EARLIER
		// ONE, which is what `element() can return past, current, or
		// future values` makes possible to get wrong: the table holds
		// every assignment, not only the ones before the page asked
		// about.
		ok(running.RnExit(t, 2) == 10,
			fmt.Sprintf("page 2's exit value is %d and page 3's"+
				" assignment is 30", running.RnExit(t, 2)))
		ok(running.RnExit(t, 0) == none,
			"page 0 has an exit value before anything was assigned")
	}

	// AND AN ASSIGNMENT WHOSE VALUE IS NOTHING IS STILL AN ASSIGNMENT,
	// which is the one place `first-except` and `first` part company over
	// a value rather than over a page: a page that sets the string to the
	// empty text HAS set it, so `first-except` shows nothing there and
	// `first` shows the empty text -- the same answer by different
	// reasoning, and the difference shows on the page AFTER.
	{
		rows := []row{{2, 0, none}, {3, 0, 300}}
		t := table(rows)
		ok(running.RnAssignedOn(t, 2) == 1,
			"a page that assigns nothing has no assignment")
		ok(running.RnOf(t, 2, running.RnFirst()) == none,
			"the empty assignment did not come through first")
		ok(running.RnOf(t, 2, running.RnFirstExcept()) == none,
			"the empty assignment did not come through first-except")
		ok(running.RnOf(t, 3, running.RnFirstExcept()) == none,
			"page 3 assigns and first-except showed something")
		ok(running.RnOf(t, 4, running.RnFirstExcept()) == 300,
			"page 4 does not assign and first-except showed nothing")
	}

	// `first` IS THE DEFAULT, which §1.1.2 says outright -- so
	// `string(name)` with no keyword is `string(name, first)` and the
	// number the parser hands over for `no keyword` is the same number.
	{
		rows := []row{{2, 1, 200}}
		t := table(rows)
		for page := int32(0); page <= 3; page++ {
			ok(running.RnOf(t, page, running.RnDefault()) ==
				running.RnOf(t, page, running.RnFirst()),
				fmt.Sprintf("the default keyword is not first on page %d",
					page))
		}
	}

	// D1618: `rn-of-sorted` is the same four sentences over a table whose
	// pages never fall, read by binary search -- the margin pass's per-page
	// lookups were a walk of every assignment. It must agree with this file's
	// reading on every shape above (all in page order), and on generated
	// tables of up to 40 rows over pages 0..12 with repeats and gaps, read
	// from an arena where the table starts past junk cells. `rn-sorted` must
	// say which generated tables fall.
	{
		seed := uint32(1618)
		rnd := func(n uint32) int32 {
			seed = seed*1103515245 + 12345
			return int32((seed >> 16) % n)
		}
		var cases [][]row
		for _, s := range shapes {
			cases = append(cases, s.rows)
		}
		for c := 0; c < 300; c++ {
			n := int(rnd(41))
			rows := make([]row, n)
			page := rnd(3)
			for i := range rows {
				page += rnd(3) / 2 * rnd(3)
				rows[i] = row{page, rnd(2), int32(100*c + i)}
			}
			cases = append(cases, rows)
		}
		for ci, rows := range cases {
			t := port.NewCells()
			for j := int32(0); j < 7; j++ {
				port.CellsPush(t, -99)
			}
			for _, r := range rows {
				port.CellsPush(t, r.page)
				port.CellsPush(t, r.leads)
				port.CellsPush(t, r.value)
			}
			n := int32(len(rows))
			ok(running.RnSorted(t, 7, n) == 1, fmt.Sprintf("case %d in page order: rn-sorted says no", ci))
			for page := int32(-1); page <= 14; page++ {
				for _, k := range kinds {
					got := running.RnOfSorted(t, 7, n, page, k.id())
					want := k.want(rows, page)
					ok(got == want, fmt.Sprintf("case %d, page %d, %s: rn-of-sorted says %d and"+
						" §1.1.2 says %d", ci, page, k.name, got, want))
				}
			}
			if n >= 2 {
				// one row moved a page before its predecessor falls
				fallen := port.NewCells()
				for i, r := range rows {
					pg := r.page
					if i == int(n)-1 {
						pg = rows[n-2].page - 1
					}
					port.CellsPush(fallen, pg)
					port.CellsPush(fallen, r.leads)
					port.CellsPush(fallen, r.value)
				}
				ok(running.RnSorted(fallen, 0, n) == 0, fmt.Sprintf("case %d with a falling page: rn-sorted says yes", ci))
			}
		}
	}

	total := pass + fail
	fmt.Printf("  %d shapes, %d pages, four keywords\n", len(shapes), 6)
	fmt.Printf("  running: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
