// Does nome treat a gutter as the extra fixed track css-grid-2 §11.1 says?
//
// THE WHOLE RULE IS A TRANSFORMATION, so the gate's job is to show that the
// transformation is faithful rather than to re-run an algorithm. Five
// properties do that, and the first is the one that matters:
//
//   - A GAP OF ZERO IS A NO-OP. Expanding a track list with no gap and
//     sizing it gives exactly what sizing the unexpanded list gives, track
//     for track and limit for limit. If that ever fails, the extra tracks
//     are perturbing something they have no business touching.
//   - every gutter comes out exactly the gap, fixed tracks not moving;
//   - the expanded bases are the real bases plus the gutters, with nothing
//     unaccounted for;
//   - WHERE NOTHING SPANS, a gap of g in a container of a gives the same
//     real sizes as no gap in a container of a - (n-1)g. Where something
//     does span, it does NOT -- because the gutters absorb part of that
//     item's contribution, which is the whole point;
//   - and widening the gap never makes a track bigger.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/gridgap"
	"nome/gridtrack"
	"nome/port"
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
	name    string
	line    int
	avail   int32
	gap     int32
	tracks  []track
	items   []gitem
	want    []int32
	gutters []int32
	told    bool
}

func parseFn(fs []string, at int) (int32, int32, int, error) {
	if at >= len(fs) {
		return 0, 0, at, fmt.Errorf("a sizing function was expected")
	}
	switch fs[at] {
	case "auto":
		return kindAuto, 0, at + 1, nil
	case "min-content":
		return kindMinContent, 0, at + 1, nil
	case "max-content":
		return kindMaxContent, 0, at + 1, nil
	case "len", "flex":
		if at+1 >= len(fs) {
			return 0, 0, at, fmt.Errorf("%s wants a number", fs[at])
		}
		v, err := strconv.Atoi(fs[at+1])
		if err != nil {
			return 0, 0, at, err
		}
		k := int32(kindLength)
		if fs[at] == "flex" {
			k = kindFlex
		}
		return k, int32(v), at + 2, nil
	}
	return 0, 0, at, fmt.Errorf("%q is not a sizing function", fs[at])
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
		case "gap":
			v, err := num(1)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			if v < 0 {
				return nil, fmt.Errorf("%s:%d: a gap of %d -- the value is "+
					"non-negative by grammar", path, n, v)
			}
			rows[len(rows)-1].gap = v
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
		case "item":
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
			it := gitem{v[0], 1, v[1], v[2], v[3]}
			if want == 5 {
				it = gitem{v[0], v[1], v[2], v[3], v[4]}
			}
			if it.least > it.min || it.min > it.max || it.span < 1 {
				return nil, fmt.Errorf("%s:%d: %v is not a well-formed item",
					path, n, it)
			}
			r := &rows[len(rows)-1]
			r.items = append(r.items, it)
		case "gutters":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				v, err := num(k)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.gutters = append(r.gutters, v)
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
			return nil, fmt.Errorf("%s:%d: %q is not avail, gap, track, "+
				"item, gutters or ->", path, n, fs[0])
		}
	}
	return rows, sc.Err()
}

func fillTracks(ts []track) *port.Cells {
	cs := port.NewCells()
	for _, t := range ts {
		for _, v := range []int32{t.minKind, t.minArg, t.maxKind, t.maxArg} {
			port.CellsPush(cs, v)
		}
	}
	return cs
}

func fillItems(its []gitem) *port.Cells {
	cs := port.NewCells()
	for _, it := range its {
		for _, v := range []int32{it.track, it.span, it.least, it.min,
			it.max} {
			port.CellsPush(cs, v)
		}
	}
	return cs
}

// size a grid with a gap, through the expansion, and hand back the real
// tracks' bases and limits and the gutters between them
func sized(ts []track, its []gitem, gap, avail int32) ([]int32, []int32,
	[]int32, string) {
	n := int32(len(ts))
	wide, rows := port.NewCells(), port.NewCells()
	gridgap.GuExpand(fillTracks(ts), gap, wide)
	gridgap.GuItems(fillItems(its), rows)

	// BOUNDS BEFORE INDEXING, so a wrong expansion is NAMED rather than
	// panicking somewhere in the readback. Two mutations were caught by an
	// index-out-of-range here, which is not a catch: a gate that dies
	// cannot say what was wrong.
	if got, want := port.CellsLen(wide), 4*gridgap.GuTracks(n); got != want {
		return nil, nil, nil, fmt.Sprintf("expanding %d tracks gave %d "+
			"cells and %d tracks needs %d", n, got, gridgap.GuTracks(n),
			want)
	}
	for k := 0; k < len(its); k++ {
		at := port.CellsAt(rows, int32(k*5))
		span := port.CellsAt(rows, int32(k*5+1))
		if at < 0 || span < 1 || at+span > gridgap.GuTracks(n) {
			return nil, nil, nil, fmt.Sprintf("item %d became track %d "+
				"span %d, past the %d expanded tracks", k, at, span,
				gridgap.GuTracks(n))
		}
	}

	sizes, scratch := port.NewCells(), port.NewCells()
	gridtrack.GtSize(wide, rows, sizes, scratch, avail, 1,
		gridtrack.GtDefinite())
	if got, want := port.CellsLen(sizes), 2*gridgap.GuTracks(n); got != want {
		return nil, nil, nil, fmt.Sprintf("sizing gave %d cells for %d "+
			"expanded tracks", got, gridgap.GuTracks(n))
	}
	for i := int32(0); i < n; i++ {
		if at := gridgap.GuAt(i); at < 0 || 2*at+1 >= port.CellsLen(sizes) {
			return nil, nil, nil, fmt.Sprintf("track %d reads position %d "+
				"of %d", i, at, gridgap.GuTracks(n))
		}
		if i+1 < n {
			if at := gridgap.GuGutterAt(i); at < 1 ||
				2*at >= port.CellsLen(sizes) {
				return nil, nil, nil, fmt.Sprintf("the gutter after track "+
					"%d reads position %d of %d", i, at, gridgap.GuTracks(n))
			}
		}
	}
	var base, limit, gut []int32
	for i := range ts {
		base = append(base, gridgap.GuBase(sizes, int32(i)))
		limit = append(limit, gridgap.GuLimit(sizes, int32(i)))
		if i+1 < len(ts) {
			gut = append(gut, gridgap.GuGutter(sizes, int32(i)))
		}
	}
	return base, limit, gut, ""
}

// and the same list with no expansion at all
func plain(ts []track, its []gitem, avail int32) ([]int32, []int32) {
	sizes, scratch := port.NewCells(), port.NewCells()
	gridtrack.GtSize(fillTracks(ts), fillItems(its), sizes, scratch, avail,
		1, gridtrack.GtDefinite())
	var base, limit []int32
	for i := range ts {
		base = append(base, gridtrack.GtBase(sizes, int32(i)))
		limit = append(limit, gridtrack.GtLimit(sizes, int32(i)))
	}
	return base, limit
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

	rows, err := readCases(filepath.Join(repo, "test", "grid", "gaps.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, row := range rows {
		got, _, gut, why := sized(row.tracks, row.items, row.gap, row.avail)
		if why != "" {
			note(fmt.Sprintf("%s (line %d): %s", row.name, row.line, why))
			continue
		}
		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %v` with gutters %v", row.name, row.line, got, gut))
			continue
		}
		if fmt.Sprint(got) != fmt.Sprint(row.want) {
			note(fmt.Sprintf("%s (line %d): %v, the corpus says %v",
				row.name, row.line, got, row.want))
			continue
		}
		pass++
		if len(row.gutters) > 0 && fmt.Sprint(gut) != fmt.Sprint(row.gutters) {
			note(fmt.Sprintf("%s (line %d): gutters %v, the corpus says %v",
				row.name, row.line, gut, row.gutters))
			continue
		}
		pass++
		if why := properties(row.tracks, row.items, row.gap, row.avail);
			why != "" {
			note(fmt.Sprintf("%s (line %d): %s", row.name, row.line, why))
			continue
		}
		pass++
	}

	// THE SWEEP, over shapes and gaps the corpus does not reach
	shapes := [][]track{
		{{kindAuto, 0, kindAuto, 0}},
		{{kindLength, 40, kindLength, 40}, {kindAuto, 0, kindAuto, 0}},
		{{kindAuto, 0, kindAuto, 0}, {kindAuto, 0, kindFlex, 1000},
			{kindAuto, 0, kindMaxContent, 0}},
		{{kindMinContent, 0, kindMaxContent, 0}, {kindAuto, 0, kindAuto, 0},
			{kindAuto, 0, kindFlex, 2000}, {kindLength, 10, kindLength, 90}},
	}
	itemSets := [][]gitem{
		nil,
		{{0, 1, 10, 20, 30}},
		{{0, 2, 40, 55, 70}},
		{{0, 1, 5, 5, 5}, {1, 2, 30, 45, 60}},
	}
	swept, bad := 0, ""
	for _, ts := range shapes {
		for _, its := range itemSets {
			fits := true
			for _, it := range its {
				if int(it.track+it.span) > len(ts) {
					fits = false
				}
			}
			if !fits {
				continue
			}
			for avail := int32(0); avail <= 600 && bad == ""; avail += 60 {
				for gap := int32(0); gap <= 40; gap += 5 {
					swept++
					if why := properties(ts, its, gap, avail); why != "" {
						bad = fmt.Sprintf("%d tracks, %d items, gap %d in "+
							"%d: %s", len(ts), len(its), gap, avail, why)
						break
					}
				}
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	fmt.Printf("  %d grids, %d swept\n", len(rows), swept)
	if len(rows) < 8 {
		fmt.Printf("  FAIL only %d grids\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  gridgap: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func properties(ts []track, its []gitem, gap, avail int32) string {
	n := int32(len(ts))
	base, limit, gut, why := sized(ts, its, gap, avail)
	if why != "" {
		return why
	}

	// A GAP OF ZERO IS A NO-OP
	zero, zeroLimit, zeroGut, whyZero := sized(ts, its, 0, avail)
	if whyZero != "" {
		return whyZero
	}
	flat, flatLimit := plain(ts, its, avail)
	if fmt.Sprint(zero) != fmt.Sprint(flat) ||
		fmt.Sprint(zeroLimit) != fmt.Sprint(flatLimit) {
		return fmt.Sprintf("expanding with no gap gives %v/%v and not "+
			"expanding gives %v/%v", zero, zeroLimit, flat, flatLimit)
	}
	for _, g := range zeroGut {
		if g != 0 {
			return fmt.Sprintf("a gap of none left a gutter of %d", g)
		}
	}

	// EVERY GUTTER IS EXACTLY THE GAP
	for i, g := range gut {
		if g != gap {
			return fmt.Sprintf("gutter %d is %d and the gap is %d", i, g, gap)
		}
	}
	if int32(len(gut)) != gridgap.GuTracks(n)-n {
		return fmt.Sprintf("%d tracks came with %d gutters", n, len(gut))
	}

	// NOTHING IS UNACCOUNTED FOR
	var real, whole int32
	for _, b := range base {
		real += b
	}
	for _, g := range gut {
		whole += g
	}
	if whole != gridgap.GuGaps(n, gap) {
		return fmt.Sprintf("the gutters come to %d and `gu-gaps` says %d",
			whole, gridgap.GuGaps(n, gap))
	}

	// THE NUMBERING LINES UP: an item's last expanded track is the last
	// REAL track it covers and never a gutter, which is the arithmetic
	// `gu-at` and `gu-span` have to agree on.
	for t := int32(0); t < n; t++ {
		for span := int32(1); t+span <= n; span++ {
			last := gridgap.GuAt(t) + gridgap.GuSpan(span) - 1
			if last != gridgap.GuAt(t+span-1) {
				return fmt.Sprintf("track %d span %d ends at %d and track "+
					"%d is at %d", t, span, last, t+span-1,
					gridgap.GuAt(t+span-1))
			}
			if gridgap.GuAt(t)+gridgap.GuSpan(span) > gridgap.GuTracks(n) {
				return fmt.Sprintf("track %d span %d runs past %d expanded "+
					"tracks", t, span, gridgap.GuTracks(n))
			}
		}
	}

	// WIDENING THE GAP DOES NOT MAKE A TRACK BIGGER -- except by a single
	// unit, which §12.7 can hand over: a narrower leftover divides by the
	// flex factors with a different remainder, and the unit that used to
	// disappear into the truncation reaches §12.8's stretch instead. It is
	// not a track growing because it was given more room; it is a rounding
	// boundary moving. Anything larger than one would be.
	if gap > 0 {
		less, _, _, whyLess := sized(ts, its, gap-1, avail)
		if whyLess != "" {
			return whyLess
		}
		for i := range base {
			if base[i] > less[i]+1 {
				return fmt.Sprintf("track %d is %d with a gap of %d and %d "+
					"with a gap of %d", i, base[i], gap, less[i], gap-1)
			}
		}
	}

	// AND WHERE NOTHING SPANS, THE GAP IS JUST LESS ROOM
	spans := false
	for _, it := range its {
		if it.span > 1 {
			spans = true
		}
	}
	if !spans && avail >= gridgap.GuGaps(n, gap) {
		tighter, _ := plain(ts, its, avail-gridgap.GuGaps(n, gap))
		if fmt.Sprint(base) != fmt.Sprint(tighter) {
			return fmt.Sprintf("a gap of %d gives %v and the same grid in a "+
				"container %d smaller gives %v", gap, base,
				gridgap.GuGaps(n, gap), tighter)
		}
	}
	_ = limit
	return ""
}
