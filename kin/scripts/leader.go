// How many copies of a leader are visible?
//
// css-content-3 §2.5, vendored at test/xref/css-content-3.html. There is no
// corpus and no renderer: the section is eight rules and a procedure, nobody
// but a print engine implements it, and what a browser does with `leader()` is
// nothing at all.
//
// SO THE GATE IS THE RULES, ONE TEST EACH. Not a second reading of the
// arithmetic -- a floor and a remainder read twice is one reading written
// twice -- but the PROPERTIES the eight rules state, asserted over a sweep:
//
//   1. the leader string appears in full at least once, or the fallback
//      applies;
//   2. it is as long as possible -- one more copy would not fit;
//   3. visible characters align, which is the row being phase-locked to the
//      end edge: two different before-widths put their copies at the same
//      offsets FROM THE END;
//   7. a leader only appears on a single line, which is what makes the
//      fallback a line break and not a wrap.
//
// AND THE SECTION'S OWN FIGURES ARE THE CASES. It draws them in monospace --
// `BBBBBBBBBB ..........` and the fallback's `BBBBBBB` / `......A` -- so the
// widths are characters and the answers are countable by hand.
package main

import (
	"fmt"
	"os"
	"strings"

	"nome/leader"
	"nome/port"
)

func cells(s string) *port.Cells {
	c := port.NewCells()
	for _, r := range s {
		port.CellsPush(c, int32(r))
	}
	return c
}

func text(c *port.Cells) string {
	var b strings.Builder
	for i := int32(0); i < port.CellsLen(c); i++ {
		b.WriteRune(rune(port.CellsAt(c, i)))
	}
	return b.String()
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

	// ------------------------------------------------- §2.5.1's three keywords
	{
		ok(leader.LdKeywordCp(leader.LdDotted()) == '.',
			"dotted is not a full stop")
		ok(leader.LdKeywordCp(leader.LdSolid()) == '_',
			"solid is not a low line")
		ok(leader.LdKeywordCp(leader.LdSpace()) == ' ',
			"space is not a space")
		ok(leader.LdKeywordCp(leader.LdString()) == -1,
			"a string keyword expanded to something")
		out := port.NewCells()
		ok(leader.LdExpand(leader.LdDotted(), out) == 1 && text(out) == ".",
			fmt.Sprintf("dotted expanded to %q", text(out)))
		ok(leader.LdExpand(leader.LdString(), out) == 0 &&
			port.CellsLen(out) == 0,
			"a string keyword expanded to a string")
	}

	// -------------------------------------------- §2.5.2's fourth rule
	//
	// `Line break characters in the leader string must be ignored` --
	// removed, not turned into spaces, and both spellings, because a
	// stylesheet's string has not been through the parser's newline
	// normalisation.
	{
		cases := []struct{ in, want string }{
			{".", "."},
			{".\n.", ".."},
			{".\r.", ".."},
			{"\n", ""},
			{"\r\n", ""},
			{". .", ". ."},
			{"..\n", ".."},
		}
		for _, c := range cases {
			out := port.NewCells()
			n := leader.LdClean(cells(c.in), out)
			ok(text(out) == c.want && n == int32(len([]rune(c.want))),
				fmt.Sprintf("%q cleaned to %q and rule four says %q", c.in,
					text(out), c.want))
		}
	}

	// ------------------------------------------- the section's own figures
	//
	// `BBBBBBBBBB BBB....AAA` -- twenty-one characters wide, ten and three
	// of before content, three of after, dots between. And the fallback:
	// seven of before on a line of seven, so the leader moves down.
	{
		// A line of 21, before 13 (`BBBBBBBBBB BBB`), after 3: a gap of 5
		// and five dots.
		ok(leader.LdGap(21, 13, 3) == 5,
			fmt.Sprintf("the figure's gap is %d", leader.LdGap(21, 13, 3)))
		ok(leader.LdCopies(5, 1) == 5,
			fmt.Sprintf("five columns hold %d dots", leader.LdCopies(5, 1)))
		ok(leader.LdStart(5, 1) == 0,
			"a gap that divides evenly has slack")
		ok(leader.LdBreaks(21, 13, 3, 1) == 0,
			"the figure that fits broke the line")
		// The fallback figure: a line of 7, before 6, after 1 -- no room
		// for a dot, and on the next line there is room for six.
		ok(leader.LdGap(7, 6, 1) == 0,
			fmt.Sprintf("the fallback's first gap is %d",
				leader.LdGap(7, 6, 1)))
		ok(leader.LdFits(0, 1) == 0, "a gap of nothing fits a dot")
		ok(leader.LdBreaks(7, 6, 1, 1) == 1,
			"the fallback figure did not break")
		ok(leader.LdLineGap(7, 6, 1, 1) == 6,
			fmt.Sprintf("after the break the gap is %d",
				leader.LdLineGap(7, 6, 1, 1)))
		ok(leader.LdCopies(leader.LdLineGap(7, 6, 1, 1), 1) == 6,
			"the next line does not hold six dots")
	}

	// --------------------------------------------- the eight rules, swept
	//
	// Every line width from 0 to 40, every before-width up to it, two
	// after-widths and three string widths.
	for line := int32(0); line <= 40; line++ {
		for before := int32(0); before <= line; before += 3 {
			for _, after := range []int32{0, 3, 7} {
				for _, w := range []int32{1, 2, 5} {
					gap := leader.LdGap(line, before, after)
					n := leader.LdCopies(gap, w)
					// RULE 2, as a property: one more copy does not fit.
					ok(n*w <= gap && (n+1)*w > gap,
						fmt.Sprintf("%d/%d/%d/%d: %d copies of %d in %d",
							line, before, after, w, n, w, gap))
					// RULE 3: the slack is at the START, so the row's
					// copies end exactly at the gap's end -- which is
					// what makes two lines line up.
					ok(leader.LdStart(gap, w)+n*w == gap,
						fmt.Sprintf("%d/%d/%d/%d: start %d plus %d copies"+
							" is not %d", line, before, after, w,
							leader.LdStart(gap, w), n, gap))
					ok(leader.LdStart(gap, w) >= 0 &&
						leader.LdStart(gap, w) < maxOf(w, 1),
						fmt.Sprintf("%d/%d/%d/%d: the slack is %d for a"+
							" string of %d", line, before, after, w,
							leader.LdStart(gap, w), w))
					// RULE 1 and the fallback: either a copy fits here,
					// or the fallback applies, or it would not fit on
					// the next line either.
					fits := leader.LdFits(gap, w) == 1
					breaks := leader.LdBreaks(line, before, after, w) == 1
					ok(!(fits && breaks),
						fmt.Sprintf("%d/%d/%d/%d: it fits and it breaks",
							line, before, after, w))
					if !fits && !breaks {
						ok(leader.LdFits(leader.LdGap(line, 0, after),
							w) == 0,
							fmt.Sprintf("%d/%d/%d/%d: it did not break and"+
								" the next line had room", line, before,
								after, w))
					}
					// AND THE GAP THE LEADER GETS IS ONE OF THE TWO, never
					// a third number: the one beside the before content,
					// or the whole line less the after content.
					lg := leader.LdLineGap(line, before, after, w)
					ok(lg == gap || lg == leader.LdGap(line, 0, after),
						fmt.Sprintf("%d/%d/%d/%d: the line gap is %d",
							line, before, after, w, lg))
					if breaks {
						ok(lg == leader.LdGap(line, 0, after),
							"a broken line kept the before content's gap")
						ok(leader.LdFits(lg, w) == 1,
							"a broken line still does not fit a copy")
					}
				}
			}
		}
	}

	// A STRING OF NO WIDTH FITS NO TIMES, which is the one answer that is
	// this module's rather than the section's: a count would ask a caller
	// to draw a row of nothing forever.
	{
		ok(leader.LdCopies(100, 0) == 0, "a string of no width fits")
		ok(leader.LdCopies(100, -1) == 0, "a negative width fits")
		ok(leader.LdFits(100, 0) == 0, "a string of no width satisfies"+
			" rule one")
		ok(leader.LdBreaks(100, 10, 10, 0) == 0,
			"a string of no width broke the line")
		// AND A GAP THAT IS ALREADY OVERFLOWING IS NOT NEGATIVE.
		ok(leader.LdGap(10, 8, 8) == 0,
			fmt.Sprintf("overflowing content gave a gap of %d",
				leader.LdGap(10, 8, 8)))
	}

	total := pass + fail
	fmt.Printf("  41 line widths, three string widths, eight rules\n")
	fmt.Printf("  leader: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}

func maxOf(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}
