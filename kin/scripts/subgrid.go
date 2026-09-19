// Does a subgrid put its items into the parent's tracks the way css-grid-2 §9
// says -- and does the parent then size those tracks around them?
//
// THE QUESTION A SUBGRID ANSWERS IS NOT `HOW BIG AM I`. It has no track
// sizing functions in the subgridded axis; its tracks are its parent's. So
// this gate sizes the PARENT, with the subgrid's items translated into the
// parent's numbering, and checks the tracks that come out -- which is the
// only place the answer is visible.
//
// Three invariants ride along:
//
//   - the subgrid box itself contributes nothing, so adding it to the
//     parent's items as well as its children would change the answer and
//     must not be done;
//   - every translated item lands in a track the subgrid actually covers;
//   - and TWO LEVELS ACCUMULATE: translating through a subgrid inside a
//     subgrid gives the same answer as one subgrid whose edges are the sum,
//     which is what the specification means by `accumulates through multiple
//     levels of subgrids`.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/gridtrack"
	"nome/port"
	"nome/subgrid"
)

const (
	kindLength = iota
	kindAuto
	kindMinContent
	kindMaxContent
	kindFlex
)

type track struct{ minKind, minArg, maxKind, maxArg int32 }
type gitem struct{ track, span, least, min, max int32 }

type caseRow struct {
	name                  string
	line                  int
	avail                 int32
	tracks                []track
	start, span           int32
	lead, trail           int32
	gap, parentGap        int32
	hasSub                bool
	items, own            []gitem
	want                  []int32
	told                  bool
}

func parseFn(fs []string, at int) (int32, int32, int, error) {
	switch fs[at] {
	case "auto":
		return kindAuto, 0, at + 1, nil
	case "min-content":
		return kindMinContent, 0, at + 1, nil
	case "max-content":
		return kindMaxContent, 0, at + 1, nil
	case "len", "flex":
		v, err := strconv.Atoi(fs[at+1])
		if err != nil {
			return 0, 0, 0, err
		}
		k := int32(kindLength)
		if fs[at] == "flex" {
			k = kindFlex
		}
		return k, int32(v), at + 2, nil
	}
	return 0, 0, 0, fmt.Errorf("%q is not a sizing function", fs[at])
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
		fs := strings.Fields(s)
		num := func(k int) (int32, error) {
			v, err := strconv.Atoi(fs[k])
			return int32(v), err
		}
		switch fs[0] {
		case "avail":
			v, err := num(1)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows = append(rows, caseRow{name: name, line: n, avail: v})
		case "track":
			mk, ma, next, err := parseFn(fs, 1)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			xk, xa, _, err := parseFn(fs, next)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			r.tracks = append(r.tracks, track{mk, ma, xk, xa})
		case "sub":
			// `sub <start> <span> <lead> <trail> [<gap> <parent gap>]`
			want := 4
			if len(fs) > 5 {
				want = 6
			}
			v := make([]int32, want)
			for k := 0; k < want; k++ {
				v[k], err = num(k + 1)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
			}
			r := &rows[len(rows)-1]
			r.start, r.span, r.lead, r.trail = v[0], v[1], v[2], v[3]
			if want == 6 {
				r.gap, r.parentGap = v[4], v[5]
			}
			r.hasSub = true
		case "item", "own":
			// `<track> [<span>] <minimum> <min-content> <max-content>`,
			// five numbers with a span and four without
			want := 4
			if len(fs) > 5 {
				want = 5
			}
			v := make([]int32, want)
			for k := 0; k < want; k++ {
				v[k], err = num(k + 1)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
			}
			r := &rows[len(rows)-1]
			it := gitem{v[0], 1, v[1], v[2], v[3]}
			if want == 5 {
				it = gitem{v[0], v[1], v[2], v[3], v[4]}
			}
			if it.least > it.min || it.min > it.max {
				return nil, fmt.Errorf("%s:%d: contributions %d %d %d are "+
					"not in order", path, n, it.least, it.min, it.max)
			}
			// the precondition `sg-clamp-span` relies on rather than
			// re-checking: the grammar is `span <integer [1,∞]>`
			if it.span < 1 {
				return nil, fmt.Errorf("%s:%d: a span of %d", path, n,
					it.span)
			}
			if fs[0] == "item" {
				r.items = append(r.items, it)
			} else {
				r.own = append(r.own, it)
			}
		case "->":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				v, err := num(k)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.want = append(r.want, v)
			}
			r.told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not avail, track, sub, "+
				"item, own or ->", path, n, fs[0])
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

	rows, err := readCases(filepath.Join(repo, "test", "grid", "subgrid.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	subItems, translated := port.NewCells(), port.NewCells()
	tcells, icells := port.NewCells(), port.NewCells()
	sizes, scratch := port.NewCells(), port.NewCells()
	for _, row := range rows {
		port.CellsDrop(subItems, 0)
		for _, it := range row.items {
			port.CellsPush(subItems, it.track)
			port.CellsPush(subItems, it.span)
			port.CellsPush(subItems, it.least)
			port.CellsPush(subItems, it.min)
			port.CellsPush(subItems, it.max)
		}
		if row.hasSub {
			subgrid.SgTranslate(subItems, row.start, row.span, row.lead,
				row.trail, row.gap, row.parentGap, translated)
		} else {
			port.CellsDrop(translated, 0)
		}

		// the parent's own items, then the subgrid's translated ones -- and
		// NOT the subgrid box itself
		port.CellsDrop(icells, 0)
		for _, it := range row.own {
			port.CellsPush(icells, it.track)
			port.CellsPush(icells, it.span)
			port.CellsPush(icells, it.least)
			port.CellsPush(icells, it.min)
			port.CellsPush(icells, it.max)
		}
		for i := int32(0); i < port.CellsLen(translated); i++ {
			port.CellsPush(icells, port.CellsAt(translated, i))
		}
		port.CellsDrop(tcells, 0)
		for _, t := range row.tracks {
			for _, v := range []int32{t.minKind, t.minArg, t.maxKind, t.maxArg} {
				port.CellsPush(tcells, v)
			}
		}
		port.CellsDrop(scratch, 0)
		gridtrack.GtSize(tcells, icells, sizes, scratch, row.avail, 1,
			gridtrack.GtDefinite())
		var got []int32
		for i := range row.tracks {
			got = append(got, gridtrack.GtBase(sizes, int32(i)))
		}

		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %v`", row.name, row.line, got))
		} else {
			if fmt.Sprint(got) != fmt.Sprint(row.want) {
				note(fmt.Sprintf("%s (line %d): %v, the corpus says %v",
					row.name, row.line, got, row.want))
				continue
			}
			pass++
		}

		// every translated item is in a track the subgrid covers
		bad := false
		if row.hasSub {
			for i := int32(0); i < subgrid.SgCount(translated); i++ {
				t := subgrid.SgTrack(translated, i)
				if t < row.start-1 || t > row.start-2+row.span {
					note(fmt.Sprintf("%s (line %d): a translated item is in "+
						"track %d, and the subgrid covers %d to %d", row.name,
						row.line, t, row.start-1, row.start-2+row.span))
					bad = true
					break
				}
			}
		}
		if bad {
			continue
		}
		pass++

		// the subgrid box itself contributes nothing
		if subgrid.SgOwnContribution() != 0 {
			note(fmt.Sprintf("%s (line %d): the subgrid box contributes %d",
				row.name, row.line, subgrid.SgOwnContribution()))
			continue
		}
		pass++
	}

	// TWO LEVELS ACCUMULATE. A subgrid at 2/span 2 with edges 10 and 20,
	// holding a subgrid at 1/span 2 with edges 5 and 7, gives the same
	// answer as one subgrid at 2/span 2 with edges 15 and 27 -- and the
	// gutter differences accumulate the same way, the specification saying
	// so of both layers in the same words.
	inner, once, twice := port.NewCells(), port.NewCells(), port.NewCells()
	for _, it := range []gitem{{0, 1, 30, 40, 60}, {1, 1, 8, 10, 10}} {
		port.CellsPush(inner, it.track)
		port.CellsPush(inner, it.span)
		port.CellsPush(inner, it.least)
		port.CellsPush(inner, it.min)
		port.CellsPush(inner, it.max)
	}
	subgrid.SgTranslate(inner, 1, 2, 5, 7, 12, 8, once)
	subgrid.SgTranslate(once, 2, 2, 10, 20, 8, 6, twice)
	flat := port.NewCells()
	subgrid.SgTranslate(inner, 2, 2, 15, 27, 18, 12, flat)
	same := port.CellsLen(twice) == port.CellsLen(flat)
	for i := int32(0); same && i < port.CellsLen(twice); i++ {
		if port.CellsAt(twice, i) != port.CellsAt(flat, i) {
			same = false
		}
	}
	if !same {
		var a, b []int32
		for i := int32(0); i < port.CellsLen(twice); i++ {
			a = append(a, port.CellsAt(twice, i))
		}
		for i := int32(0); i < port.CellsLen(flat); i++ {
			b = append(b, port.CellsAt(flat, i))
		}
		note(fmt.Sprintf("two levels give %v and one level with the summed "+
			"edges gives %v", a, b))
	} else {
		pass++
	}

	fmt.Printf("  %d parents with a subgrid in them\n", len(rows))
	if len(rows) < 6 {
		fmt.Printf("  FAIL only %d parents\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  subgrid: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
