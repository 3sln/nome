// Does nome place a float where CSS 2.1 §9.5's nine rules say?
//
// §9.5 IS A DEFINITION AND THEN NINE CONSEQUENCES: "as high as possible", and
// then "as far to the left as possible", and then nine rules that say which
// positions are legal at all. The module implements the definition; this gate
// checks the consequences, which is what `bb adjoin` does with §8.3.1 -- a
// consequence checked against an independent implementation of itself is a
// tautology, and one checked against the definition is a test.
//
// So every placement in the corpus is put through the rules that apply to it,
// and the corpus also records where each float landed, because a rule set can
// be satisfied by putting everything at the bottom of the page.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/floats"
	"nome/port"
)

type add struct{ side, width, height, top int32 }

type caseRow struct {
	name  string
	line  int
	avail int32
	adds  []add
	want  []int32 // side, inline-start, block-start per float
	told  bool
}

func readCases(path string) ([]caseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []caseRow
	name := ""
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "#") {
			name = strings.TrimSpace(strings.TrimPrefix(s, "#"))
			continue
		}
		f := strings.Fields(s)
		num := func(i int) (int32, error) {
			v, err := strconv.Atoi(f[i])
			return int32(v), err
		}
		side := func(s string) (int32, error) {
			switch s {
			case "start":
				return 0, nil
			case "end":
				return 1, nil
			}
			return 0, fmt.Errorf("%q is not a side", s)
		}
		switch f[0] {
		case "width":
			v, err := num(1)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows = append(rows, caseRow{name: name, line: n, avail: v})
		case "float":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a float with no width", path, n)
			}
			if len(f) != 5 {
				return nil, fmt.Errorf("%s:%d: float wants a side and three "+
					"numbers", path, n)
			}
			sd, err := side(f[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			var v [3]int32
			for i := 0; i < 3; i++ {
				v[i], err = num(i + 2)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
			}
			r := &rows[len(rows)-1]
			r.adds = append(r.adds, add{sd, v[0], v[1], v[2]})
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no case", path, n)
			}
			r := &rows[len(rows)-1]
			r.told = true
			for i := 1; i+2 < len(f)+1 && i < len(f); i += 3 {
				sd, err := side(f[i])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				a, err := strconv.Atoi(f[i+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				b, err := strconv.Atoi(f[i+2])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.want = append(r.want, sd, int32(a), int32(b))
			}
		default:
			return nil, fmt.Errorf("%s:%d: %q is not width, float or ->",
				path, n, f[0])
		}
	}
	return rows, sc.Err()
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	rows, err := readCases(filepath.Join(repo, "test", "floats", "runs.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	fs := port.NewCells()
	for _, row := range rows {
		port.CellsDrop(fs, 0)
		for _, a := range row.adds {
			floats.FlAdd(fs, a.side, a.width, a.height, a.top, row.avail)
		}
		n := floats.FlN(fs)
		var got []int32
		for i := int32(0); i < n; i++ {
			got = append(got, floats.FlSide(fs, i),
				floats.FlInlineStart(fs, i), floats.FlBlockStart(fs, i))
		}
		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %s`", row.name, row.line, show(got)))
		} else {
			if fmt.Sprint(got) != fmt.Sprint(row.want) {
				note(fmt.Sprintf("%s (line %d): %s, the corpus says %s",
					row.name, row.line, show(got), show(row.want)))
				continue
			}
			pass++
		}

		// RULE 1. The start outer edge of a start-side float may not be
		// before the start edge of its containing block.
		bad := false
		for i := int32(0); i < n; i++ {
			if floats.FlSide(fs, i) == 0 && floats.FlInlineStart(fs, i) < 0 {
				note(fmt.Sprintf("%s (line %d): float %d starts at %d (rule 1)",
					row.name, row.line, i, floats.FlInlineStart(fs, i)))
				bad = true
			}
			if floats.FlSide(fs, i) == 1 &&
				floats.FlInlineEnd(fs, i) > row.avail &&
				row.adds[i].width <= row.avail {
				note(fmt.Sprintf("%s (line %d): float %d ends at %d of %d "+
					"(rule 1)", row.name, row.line, i,
					floats.FlInlineEnd(fs, i), row.avail))
				bad = true
			}
		}
		if bad {
			continue
		}
		pass++

		// RULE 2. Two floats on the same side do not overlap: either the
		// later one starts after the earlier one ends, or it is lower.
		// RULE 3. A start-side float's end edge is never past the start edge
		// of an end-side float beside it.
		for i := int32(0); i < n && !bad; i++ {
			for j := int32(0); j < i; j++ {
				overlapBlock := floats.FlBlockStart(fs, i) <
					floats.FlBlockEnd(fs, j) &&
					floats.FlBlockEnd(fs, i) > floats.FlBlockStart(fs, j)
				if !overlapBlock {
					continue
				}
				overlapInline := floats.FlInlineStart(fs, i) <
					floats.FlInlineEnd(fs, j) &&
					floats.FlInlineEnd(fs, i) > floats.FlInlineStart(fs, j)
				if !overlapInline {
					continue
				}
				if row.adds[i].width > row.avail || row.adds[j].width > row.avail {
					continue // rule 7: an over-wide float may stick out
				}
				rule := 2
				if floats.FlSide(fs, i) != floats.FlSide(fs, j) {
					rule = 3
				}
				note(fmt.Sprintf("%s (line %d): floats %d and %d overlap "+
					"(rule %d)", row.name, row.line, i, j, rule))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++

		// RULE 4. A float's outer top is never above the top of its
		// containing block, and never above the flow position it arrived at.
		// RULE 5. Nor above the outer top of any float earlier in the source.
		for i := int32(0); i < n; i++ {
			if floats.FlBlockStart(fs, i) < row.adds[i].top {
				note(fmt.Sprintf("%s (line %d): float %d is at %d and "+
					"arrived at %d (rule 4)", row.name, row.line, i,
					floats.FlBlockStart(fs, i), row.adds[i].top))
				bad = true
				break
			}
			for j := int32(0); j < i; j++ {
				if floats.FlBlockStart(fs, i) < floats.FlBlockStart(fs, j) {
					note(fmt.Sprintf("%s (line %d): float %d is above float "+
						"%d (rule 5)", row.name, row.line, i, j))
					bad = true
					break
				}
			}
		}
		if bad {
			continue
		}
		pass++

		// RULE 8. As high as possible: no shelf above where it landed had
		// room for it. This is the one that says the answer is not merely
		// legal but the right one.
		for i := int32(0); i < n; i++ {
			before := port.NewCells()
			for j := int32(0); j < i; j++ {
				for f := int32(0); f < 5; f++ {
					port.CellsPush(before, port.CellsAt(fs, j*5+f))
				}
			}
			a := row.adds[i]
			landed := floats.FlBlockStart(fs, i)
			for shelf := int32(0); ; shelf++ {
				at := floats.FlShelf(before, shelf, a.top)
				if at < 0 || at >= landed {
					break
				}
				if floats.FlBandWidth(before, at, at+a.height, row.avail) >=
					a.width {
					note(fmt.Sprintf("%s (line %d): float %d landed at %d "+
						"and %d had room (rule 8)", row.name, row.line, i,
						landed, at))
					bad = true
					break
				}
			}
			if bad {
				break
			}
			// RULE 9. And as far to its own side as possible: the band at
			// that shelf begins exactly where the float does.
			want := floats.FlBandStart(before, landed, landed+a.height)
			if a.side == 1 {
				want = floats.FlBandEnd(before, landed, landed+a.height,
					row.avail) - a.width
			}
			if floats.FlInlineStart(fs, i) != want {
				note(fmt.Sprintf("%s (line %d): float %d is at %d and the "+
					"band starts at %d (rule 9)", row.name, row.line, i,
					floats.FlInlineStart(fs, i), want))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass += 2

		// THE BAND, asked for directly. Placement exercises it, but only at
		// the offsets a float happened to land on -- so every twenty units
		// down the container the band is computed here as well, from the
		// floats' own edges, and the two have to agree.
		for at := int32(0); at < 500 && !bad; at += 20 {
			to := at + 20
			wantStart, wantEnd := int32(0), row.avail
			for i := int32(0); i < n; i++ {
				top, bottom := floats.FlBlockStart(fs, i), floats.FlBlockEnd(fs, i)
				if bottom <= at || top >= to || top == bottom {
					continue
				}
				if floats.FlSide(fs, i) == 0 {
					if e := floats.FlInlineEnd(fs, i); e > wantStart {
						wantStart = e
					}
				} else if e := floats.FlInlineStart(fs, i); e < wantEnd {
					wantEnd = e
				}
			}
			wantWidth := wantEnd - wantStart
			if wantWidth < 0 {
				wantWidth = 0
			}
			gotStart := floats.FlBandStart(fs, at, to)
			gotEnd := floats.FlBandEnd(fs, at, to, row.avail)
			gotWidth := floats.FlBandWidth(fs, at, to, row.avail)
			if gotStart != wantStart || gotEnd != wantEnd ||
				gotWidth != wantWidth {
				note(fmt.Sprintf("%s (line %d): the band at %d is [%d,%d) "+
					"wide %d, and the floats say [%d,%d) wide %d", row.name,
					row.line, at, gotStart, gotEnd, gotWidth, wantStart,
					wantEnd, wantWidth))
				bad = true
				break
			}
			pass++
		}
		if bad {
			continue
		}

		// AND `clear`, which nothing above reaches: a cleared box begins
		// below every float on the side it names, and a float of no height
		// clears nothing for the same reason it narrows nothing.
		for which := int32(0); which <= 2; which++ {
			want := int32(0)
			for i := int32(0); i < n; i++ {
				side := floats.FlSide(fs, i)
				top, bottom := floats.FlBlockStart(fs, i), floats.FlBlockEnd(fs, i)
				if top == bottom {
					continue
				}
				if which != 2 && side != which {
					continue
				}
				if bottom > want {
					want = bottom
				}
			}
			if got := floats.FlClear(fs, which, 0); got != want {
				note(fmt.Sprintf("%s (line %d): clear %d gives %d, the "+
					"floats say %d", row.name, row.line, which, got, want))
				bad = true
				break
			}
			pass++
		}
		if bad {
			continue
		}
	}

	fmt.Printf("  %d containers of floats\n", len(rows))
	if len(rows) < 10 {
		fmt.Printf("  FAIL only %d containers\n", len(rows))
		fail++
	}
	// --- THE BAND SEARCH, which is what a block formatting context asks
	// --- before it is placed: §9.5 says its border box must not overlap
	// --- a float's margin box, and "if necessary, implementations should
	// --- clear the said element by placing it below any preceding
	// --- floats". `fl-fit` composes `fl-band-width` into that search.
	fcheck := func(name string, got, want int32) {
		if got == want {
			pass++
			return
		}
		note(fmt.Sprintf("%s: %d, wanted %d", name, got, want))
	}
	// One start-side float, 2000 wide and 3000 deep, in a 10000 container.
	fitFs := port.NewCells()
	floats.FlAdd(fitFs, floats.FlSideStart(), 2000, 3000, 0, 10000)
	fcheck("a box that fits beside a float stays where it is",
		floats.FlFit(fitFs, 0, 7000, 10000), 0)
	fcheck("and one that does not goes below it",
		floats.FlFit(fitFs, 0, 9000, 10000), 3000)
	// THE BOUNDARY IS THE BAND ITSELF: 8000 is exactly what is left.
	fcheck("a box exactly as wide as the band fits",
		floats.FlFit(fitFs, 0, 8000, 10000), 0)
	fcheck("and one unit wider does not",
		floats.FlFit(fitFs, 0, 8001, 10000), 3000)
	// A SEARCH STARTS WHERE IT IS TOLD, and below the float everything
	// fits.
	fcheck("a search starting below the float finds room at once",
		floats.FlFit(fitFs, 3000, 10000, 10000), 3000)
	// A BOX WIDER THAN THE CONTAINER FITS NOWHERE, and the answer is
	// below every float rather than an endless search.
	fcheck("a box wider than the container lands below every float",
		floats.FlFit(fitFs, 0, 20000, 10000), 3000)
	// TWO FLOATS AT DIFFERENT DEPTHS are two steps: 2000 more comes free
	// at 1500 and the rest at 3000.
	f2 := port.NewCells()
	floats.FlAdd(f2, floats.FlSideStart(), 2000, 3000, 0, 10000)
	floats.FlAdd(f2, floats.FlSideEnd(), 2000, 1500, 0, 10000)
	fcheck("two floats leave the narrowest band between them",
		floats.FlFit(f2, 0, 7000, 10000), 1500)
	fcheck("and the widest box waits for both to end",
		floats.FlFit(f2, 0, 9000, 10000), 3000)
	// AND NO FLOATS MEANS NO SEARCH.
	fcheck("with no floats a box fits where it is asked",
		floats.FlFit(port.NewCells(), 700, 10000, 10000), 700)

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  floats: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func show(v []int32) string {
	var parts []string
	for i := 0; i+2 < len(v); i += 3 {
		side := "start"
		if v[i] == 1 {
			side = "end"
		}
		parts = append(parts, fmt.Sprintf("%s %d %d", side, v[i+1], v[i+2]))
	}
	return strings.Join(parts, " ")
}
