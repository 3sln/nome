// Do the three page-margin boxes on one edge share it the way css-page-3
// §5.3.2 says?
//
// The corpus records a width for each box, worked out from the specification
// by hand; a second implementation here re-derives them; and four invariants
// hold whatever the boxes are:
//
//   - a box that is not generated has no width and no outer width;
//   - the used widths never total more than the available width UNLESS the
//     content could not fit, which is the only case §5.3.2.2 allows overflow;
//   - the middle box is centred in the CONTAINING BLOCK, not in what is left
//     between its neighbours;
//   - A is flush with the start edge and C with the end edge.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/pagebox"
	"nome/port"
)

type box struct {
	generated                              bool
	width, minContent, maxContent, extra   int32
}

type caseRow struct {
	name  string
	line  int
	avail int32
	boxes [3]box
	want  [3]int32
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
		num := func(s string) (int32, error) {
			if s == "auto" {
				return -1, nil
			}
			v, err := strconv.Atoi(s)
			return int32(v), err
		}
		switch f[0] {
		case "avail":
			v, err := num(f[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows = append(rows, caseRow{name: name, line: n, avail: v})
		case "box":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a box with no edge", path, n)
			}
			if len(f) != 6 {
				return nil, fmt.Errorf("%s:%d: box wants a letter and four "+
					"numbers", path, n)
			}
			which := strings.Index("ABC", f[1])
			if which < 0 {
				return nil, fmt.Errorf("%s:%d: %q is not A, B or C", path, n, f[1])
			}
			var v [4]int32
			for i := 0; i < 4; i++ {
				v[i], err = num(f[i+2])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
			}
			rows[len(rows)-1].boxes[which] = box{true, v[0], v[1], v[2], v[3]}
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no edge", path, n)
			}
			if len(f) != 4 {
				return nil, fmt.Errorf("%s:%d: an answer wants three widths",
					path, n)
			}
			r := &rows[len(rows)-1]
			for i := 0; i < 3; i++ {
				v, err := strconv.Atoi(f[i+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.want[i] = int32(v)
			}
			r.told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not avail, box or ->", path,
				n, f[0])
		}
	}
	return rows, sc.Err()
}

func outer(b box, inner int32) int32 {
	if !b.generated {
		return 0
	}
	return inner + b.extra
}

// two is §5.3.2.2 written out a second time.
func two(a, c box, avail int32) (int32, int32) {
	ao, co := outer(a, a.minContent), outer(c, c.minContent)
	ax, cx := outer(a, a.maxContent), outer(c, c.maxContent)
	if a.width != -1 && c.width != -1 {
		return a.width, c.width
	}
	if a.width != -1 {
		return a.width, avail - outer(a, a.width) - c.extra
	}
	if c.width != -1 {
		return avail - outer(c, c.width) - a.extra, c.width
	}
	share := func(space, factor, total int32) int32 {
		if total <= 0 {
			return space / 2
		}
		return space * factor / total
	}
	if ax+cx < avail {
		space := avail - (ax + cx)
		s := share(space, ax, ax+cx)
		return ax + s - a.extra, cx + (space - s) - c.extra
	}
	if ao+co < avail {
		space := avail - (ao + co)
		s := share(space, ax-ao, (ax-ao)+(cx-co))
		return ao + s - a.extra, co + (space - s) - c.extra
	}
	space := avail - (ao + co)
	s := share(space, ao, ao+co)
	return ao + s - a.extra, co + (space - s) - c.extra
}

func resolve(bs [3]box, avail int32) [3]int32 {
	if !bs[1].generated {
		a, c := two(bs[0], bs[2], avail)
		return [3]int32{a, 0, c}
	}
	mc, xc, ex := bs[0].minContent, bs[0].maxContent, bs[0].extra
	if bs[2].minContent > mc {
		mc = bs[2].minContent
	}
	if bs[2].maxContent > xc {
		xc = bs[2].maxContent
	}
	if bs[2].extra > ex {
		ex = bs[2].extra
	}
	ac := box{true, -1, mc * 2, xc * 2, ex * 2}
	bw, _ := two(bs[1], ac, avail)
	rest := avail - outer(bs[1], bw)
	half := rest / 2
	a, c := half-bs[0].extra, half-bs[2].extra
	if bs[0].width != -1 {
		a = bs[0].width
	}
	if bs[2].width != -1 {
		c = bs[2].width
	}
	return [3]int32{a, bw, c}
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

	rows, err := readCases(filepath.Join(repo, "test", "pagebox", "runs.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	boxes, out, scratch := port.NewCells(), port.NewCells(), port.NewCells()
	for _, row := range rows {
		port.CellsDrop(boxes, 0)
		for _, b := range row.boxes {
			g := int32(0)
			if b.generated {
				g = 1
			}
			port.CellsPush(boxes, g)
			port.CellsPush(boxes, b.width)
			port.CellsPush(boxes, b.minContent)
			port.CellsPush(boxes, b.maxContent)
			port.CellsPush(boxes, -1)
			port.CellsPush(boxes, -1)
			port.CellsPush(boxes, b.extra)
		}
		pagebox.PbResolve(boxes, row.avail, out, scratch)
		var got [3]int32
		for i := 0; i < 3; i++ {
			got[i] = port.CellsAt(out, int32(i))
			if !row.boxes[i].generated {
				got[i] = 0
			}
		}

		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %d %d %d`", row.name, row.line, got[0], got[1], got[2]))
		} else {
			if got != row.want {
				note(fmt.Sprintf("%s (line %d): %v, the corpus says %v",
					row.name, row.line, got, row.want))
				continue
			}
			pass++
		}

		if want := resolve(row.boxes, row.avail); got != norm(want, row.boxes) {
			note(fmt.Sprintf("%s (line %d): %v, the harness says %v",
				row.name, row.line, got, norm(want, row.boxes)))
			continue
		}
		pass++

		// an ungenerated box has no width and no outer width
		bad := false
		for i := int32(0); i < 3; i++ {
			if !row.boxes[i].generated && pagebox.PbOuter(boxes, i,
				port.CellsAt(out, i)) != 0 {
				note(fmt.Sprintf("%s (line %d): box %d is not generated and "+
					"has an outer width", row.name, row.line, i))
				bad = true
			}
		}
		if bad {
			continue
		}
		pass++

		// the sum never exceeds the edge unless the content could not fit
		total := int32(0)
		minTotal := int32(0)
		for i := int32(0); i < 3; i++ {
			total += pagebox.PbOuter(boxes, i, port.CellsAt(out, i))
			minTotal += pagebox.PbOuter(boxes, i, row.boxes[i].minContent)
		}
		if total > row.avail && minTotal <= row.avail {
			note(fmt.Sprintf("%s (line %d): the boxes total %d of %d and "+
				"their min-content fits in %d", row.name, row.line, total,
				row.avail, minTotal))
			continue
		}
		pass++

		// A is flush with the start, C with the end, B centred in the whole
		if row.boxes[0].generated && pagebox.PbPosition(boxes, out, row.avail, 0) != 0 {
			note(fmt.Sprintf("%s (line %d): A is not flush with the start",
				row.name, row.line))
			continue
		}
		if row.boxes[2].generated {
			want := row.avail - pagebox.PbOuter(boxes, 2, port.CellsAt(out, 2))
			if pagebox.PbPosition(boxes, out, row.avail, 2) != want {
				note(fmt.Sprintf("%s (line %d): C is not flush with the end",
					row.name, row.line))
				continue
			}
		}
		if row.boxes[1].generated {
			bo := pagebox.PbOuter(boxes, 1, port.CellsAt(out, 1))
			left := pagebox.PbPosition(boxes, out, row.avail, 1)
			if left != (row.avail-bo)/2 {
				note(fmt.Sprintf("%s (line %d): B starts at %d and centring "+
					"it wants %d", row.name, row.line, left, (row.avail-bo)/2))
				continue
			}
		}
		pass++
	}

	fmt.Printf("  %d page edges\n", len(rows))
	if len(rows) < 8 {
		fmt.Printf("  FAIL only %d edges\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pagebox: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// norm zeroes the boxes that are not generated, which the module leaves
// untouched rather than writing zero into.
func norm(v [3]int32, bs [3]box) [3]int32 {
	for i := range v {
		if !bs[i].generated {
			v[i] = 0
		}
	}
	return v
}
