// Does a subgrid call its lines what css-grid-2 §9.4 says?
//
// THE CORPUS LEADS WITH THE SPECIFICATION'S OWN THREE-LEVEL EXAMPLE, which
// prints the resolved names for all three grids -- an outer grid with
// explicit names and `grid-template-areas`, a subgrid covering part of it,
// and a subgrid of that covering part again. Transcribed, not derived.
//
// The second opinion is a different route to the same answer: rather than
// walking the lines and asking each source what it has there, it builds the
// set of names PER SOURCE and unions them. And four invariants hold whatever
// the grid is:
//
//   - every explicit name of the parent that falls inside the subgrid is
//     present, at the same line, and none that falls outside is;
//   - an area contributes two names or none, never one;
//   - the names are in ascending line order, which is what `nome.gridline`
//     reads;
//   - and CLIPPING COMPOSES: resolving through two nested subgrids gives
//     what resolving once against the overlaid spans gives.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/port"
	"nome/subline"
)

type named struct{ name, line int32 }
type area struct{ start, end, from, to int32 }

type caseRow struct {
	name        string
	line        int
	tracks      int32
	names       []named
	areas       []area
	local       []named
	start, span int32
	want        map[int32][]string
	told        bool
}

type pool struct {
	ids  map[string]int32
	back map[int32]string
}

func newPool() *pool {
	return &pool{ids: map[string]int32{}, back: map[int32]string{}}
}

func (p *pool) id(s string) int32 {
	if v, ok := p.ids[s]; ok {
		return v
	}
	v := int32(len(p.ids) + 1)
	p.ids[s] = v
	p.back[v] = s
	return v
}

func readCases(path string) ([]caseRow, *pool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	p := newPool()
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
		case "grid":
			v, err := num(1)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows = append(rows, caseRow{name: name, line: n, tracks: v,
				want: map[int32][]string{}})
		case "name", "local":
			if len(fs) != 3 {
				return nil, nil, fmt.Errorf("%s:%d: `%s <id> <line>`", path,
					n, fs[0])
			}
			v, err := num(2)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			if fs[0] == "name" {
				r.names = append(r.names, named{p.id(fs[1]), v})
			} else {
				r.local = append(r.local, named{p.id(fs[1]), v})
			}
		case "area":
			if len(fs) != 4 {
				return nil, nil, fmt.Errorf("%s:%d: `area <id> <from> <to>`",
					path, n)
			}
			from, err := num(2)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			to, err := num(3)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			if from >= to {
				return nil, nil, fmt.Errorf("%s:%d: an area from %d to %d "+
					"holds no track", path, n, from, to)
			}
			r := &rows[len(rows)-1]
			r.areas = append(r.areas, area{p.id(fs[1] + "-start"),
				p.id(fs[1] + "-end"), from, to})
		case "sub":
			v, err := num(1)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			w, err := num(2)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			r.start, r.span = v, w
			if v < 1 || v+w > r.tracks+1 {
				return nil, nil, fmt.Errorf("%s:%d: a subgrid at %d spanning"+
					" %d is outside a grid of %d tracks", path, n, v, w,
					r.tracks)
			}
		case "->":
			// `-> <line>: <id> <id> ...`
			head := strings.TrimSuffix(fs[1], ":")
			v, err := strconv.Atoi(head)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			r.want[int32(v)] = append([]string{}, fs[2:]...)
			r.told = true
		default:
			return nil, nil, fmt.Errorf("%s:%d: %q is not grid, name, area, "+
				"sub, local or ->", path, n, fs[0])
		}
	}
	return rows, p, sc.Err()
}

func fillNames(ns []named) *port.Cells {
	cs := port.NewCells()
	for _, x := range ns {
		port.CellsPush(cs, x.name)
		port.CellsPush(cs, x.line)
	}
	return cs
}

func fillAreas(as []area) *port.Cells {
	cs := port.NewCells()
	for _, a := range as {
		port.CellsPush(cs, a.start)
		port.CellsPush(cs, a.end)
		port.CellsPush(cs, a.from)
		port.CellsPush(cs, a.to)
	}
	return cs
}

// the second route: build each source's contribution and union them
func expected(ns []named, as []area, local []named, start, span int32) map[int32][]int32 {
	out := map[int32][]int32{}
	put := func(line, id int32) {
		out[line] = append(out[line], id)
	}
	last := start + span
	for _, x := range ns {
		if x.line >= start && x.line <= last {
			put(x.line-start+1, x.name)
		}
	}
	for _, a := range as {
		from, to := a.from, a.to
		if from < start {
			from = start
		}
		if to > last {
			to = last
		}
		if from >= to {
			continue
		}
		put(from-start+1, a.start)
		put(to-start+1, a.end)
	}
	for _, x := range local {
		if x.line >= 1 && x.line <= span+1 {
			put(x.line, x.name)
		}
	}
	for line := range out {
		sort.Slice(out[line], func(i, j int) bool {
			return out[line][i] < out[line][j]
		})
	}
	return out
}

func resolved(row caseRow) ([]named, map[int32][]int32) {
	out := port.NewCells()
	subline.SlResolve(fillNames(row.names), fillAreas(row.areas),
		fillNames(row.local), row.start, row.span, out)
	var got []named
	seen := map[int32][]int32{}
	for i := int32(0); i < subline.SlNames(out); i++ {
		n := named{subline.SlNameOf(out, i), subline.SlLineOf(out, i)}
		got = append(got, n)
		seen[n.line] = append(seen[n.line], n.name)
	}
	for line := range seen {
		sort.Slice(seen[line], func(i, j int) bool {
			return seen[line][i] < seen[line][j]
		})
	}
	return got, seen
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

	rows, pool, err := readCases(filepath.Join(repo, "test", "grid",
		"lines-sub.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, row := range rows {
		got, seen := resolved(row)
		bad := ""
		// the corpus, line by line
		for line, want := range row.want {
			// a MULTISET: a line really can carry the same name twice,
			// once from the parent and once from the subgrid itself, and
			// the corpus records that rather than hiding it
			var list []string
			for _, n := range got {
				if n.line == line {
					list = append(list, pool.back[n.name])
				}
			}
			sort.Strings(list)
			wanted := append([]string{}, want...)
			sort.Strings(wanted)
			if fmt.Sprint(list) != fmt.Sprint(wanted) {
				bad = fmt.Sprintf("line %d is %v and the corpus says %v",
					line, list, wanted)
				break
			}
		}
		if bad == "" && int32(len(row.want)) != row.span+1 {
			bad = fmt.Sprintf("%d lines recorded for a subgrid of %d tracks",
				len(row.want), row.span)
		}
		if bad == "" {
			bad = properties(row, got, seen)
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", row.name, row.line, bad))
		} else {
			pass++
		}
	}

	// THE SWEEP, over every placement of a subgrid in a parent the corpus
	// does not reach, and the nesting the specification calls out.
	base := caseRow{tracks: 6,
		names: []named{{1, 1}, {2, 2}, {3, 4}, {2, 7}},
		areas: []area{{10, 11, 1, 3}, {12, 13, 2, 6}, {14, 15, 5, 7},
			{16, 17, 3, 4}},
		local: []named{{20, 1}, {21, 2}}}
	swept, bad := 0, ""
	for start := int32(1); start <= 7 && bad == ""; start++ {
		for span := int32(1); start+span <= 7; span++ {
			row := base
			row.start, row.span = start, span
			got, seen := resolved(row)
			swept++
			if why := properties(row, got, seen); why != "" {
				bad = fmt.Sprintf("a subgrid at %d spanning %d: %s", start,
					span, why)
				break
			}
			// CLIPPING COMPOSES: resolve through this subgrid, then take a
			// subgrid of it, and compare with resolving once against the
			// overlaid spans.
			for inner := int32(1); inner <= span && bad == ""; inner++ {
				for iw := int32(1); inner+iw <= span+1; iw++ {
					swept++
					mid := port.NewCells()
					subline.SlClipAreas(fillAreas(row.areas), start, span,
						mid)
					var midAreas []area
					for k := int32(0); k < subline.SlAreas(mid); k++ {
						midAreas = append(midAreas, area{
							subline.SlAreaStartName(mid, k),
							subline.SlAreaEndName(mid, k),
							subline.SlAreaStart(mid, k),
							subline.SlAreaEnd(mid, k)})
					}
					// AN AREA HANDED ON IS IN THE SUBGRID'S OWN
					// COORDINATES, which the composition check cannot see:
					// a nested subgrid lies inside its parent, so clipping
					// to the inner range subsumes the outer clip and a
					// missing outer clip composes to the same answer. The
					// contract is still that the numbers name lines this
					// subgrid has.
					for _, a := range midAreas {
						if a.from < 1 || a.to > span+1 || a.from >= a.to {
							bad = fmt.Sprintf("a subgrid at %d spanning %d "+
								"handed on an area from %d to %d", start,
								span, a.from, a.to)
						}
					}
					if bad != "" {
						break
					}
					two := expected(nil, midAreas, nil, inner, iw)
					one := expected(nil, row.areas, nil,
						start+inner-1, iw)
					if fmt.Sprint(two) != fmt.Sprint(one) {
						bad = fmt.Sprintf("clipping at %d/%d then %d/%d "+
							"gives %v and clipping once gives %v", start,
							span, inner, iw, two, one)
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

	fmt.Printf("  %d subgrids, %d swept\n", len(rows), swept)
	if len(rows) < 8 {
		fmt.Printf("  FAIL only %d subgrids\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  subline: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func properties(row caseRow, got []named, seen map[int32][]int32) string {
	// the second route
	want := expected(row.names, row.areas, row.local, row.start, row.span)
	if fmt.Sprint(seen) != fmt.Sprint(want) {
		return fmt.Sprintf("the module says %v and the union says %v", seen,
			want)
	}
	// ASCENDING LINE ORDER, which is what `nome.gridline` reads
	for i := 1; i < len(got); i++ {
		if got[i].line < got[i-1].line {
			return fmt.Sprintf("line %d comes after line %d", got[i].line,
				got[i-1].line)
		}
	}
	// and inside the subgrid
	for _, n := range got {
		if n.line < 1 || n.line > row.span+1 {
			return fmt.Sprintf("a name on line %d of a subgrid with %d",
				n.line, row.span+1)
		}
	}
	// AN AREA CONTRIBUTES TWO NAMES OR NONE
	for _, a := range row.areas {
		start, end := 0, 0
		for _, n := range got {
			if n.name == a.start {
				start++
			}
			if n.name == a.end {
				end++
			}
		}
		if (start == 0) != (end == 0) {
			return fmt.Sprintf("an area gave %d start names and %d end "+
				"names", start, end)
		}
		if start > 1 || end > 1 {
			return fmt.Sprintf("an area gave %d start names and %d end "+
				"names", start, end)
		}
	}
	// EVERY PARENT NAME INSIDE THE SUBGRID IS CARRIED, at its own line.
	// The converse -- that nothing outside came across -- is not checked
	// name by name, because the SAME name can sit on two parent lines and
	// on a local declaration too; the union above settles it exactly.
	last := row.start + row.span
	for _, x := range row.names {
		if x.line < row.start || x.line > last {
			continue
		}
		found := false
		for _, id := range seen[x.line-row.start+1] {
			if id == x.name {
				found = true
			}
		}
		if !found {
			return fmt.Sprintf("the parent's name %d at line %d did not "+
				"come across", x.name, x.line)
		}
	}
	return ""
}
