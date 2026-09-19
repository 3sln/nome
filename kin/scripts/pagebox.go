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
	generated                            bool
	width, minContent, maxContent, extra int32
	minWidth, maxWidth                   int32 // -1 for none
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
			if len(f) != 6 && len(f) != 8 {
				return nil, fmt.Errorf("%s:%d: box wants a letter and four "+
					"numbers, or six with min-width and max-width", path, n)
			}
			which := strings.Index("ABC", f[1])
			if which < 0 {
				return nil, fmt.Errorf("%s:%d: %q is not A, B or C", path, n, f[1])
			}
			v := [6]int32{0, 0, 0, 0, -1, -1}
			for i := 0; i+2 < len(f); i++ {
				v[i], err = num(f[i+2])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
			}
			rows[len(rows)-1].boxes[which] = box{true, v[0], v[1], v[2],
				v[3], v[4], v[5]}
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

func resolveOnce(bs [3]box, avail int32) [3]int32 {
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
	ac := box{true, -1, mc * 2, xc * 2, ex * 2, -1, -1}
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

// resolve is §5.3.2.3 written out a second time: the tentative widths, then
// the max-width pass, then the min-width pass on top of it.
func resolve(bs [3]box, avail int32) [3]int32 {
	pin := func(in [3]box, used [3]int32, upper bool) ([3]box, bool) {
		out, any := in, false
		for i := range in {
			if !in[i].generated {
				continue
			}
			if upper && in[i].maxWidth != -1 && used[i] > in[i].maxWidth {
				out[i].width, any = in[i].maxWidth, true
			}
			if !upper && in[i].minWidth != -1 && used[i] < in[i].minWidth {
				out[i].width, any = in[i].minWidth, true
			}
		}
		return out, any
	}
	used := resolveOnce(bs, avail)
	if capped, any := pin(bs, used, true); any {
		used = resolveOnce(capped, avail)
		if floored, any := pin(capped, used, false); any {
			used = resolveOnce(floored, avail)
		}
		return used
	}
	if floored, any := pin(bs, used, false); any {
		used = resolveOnce(floored, avail)
	}
	return used
}

type fixedRow struct {
	line                        int
	avail, bs, ps, pe, be       int32
	size, ms, me, endGives      int32
	want                        [3]int32
}

func readFixed(path string) ([]fixedRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []fixedRow
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		fs := strings.Fields(s)
		num := func(t string) int32 {
			if t == "auto" {
				return -1
			}
			v, _ := strconv.Atoi(t)
			return int32(v)
		}
		switch fs[0] {
		case "fixed":
			if len(fs) != 10 {
				return nil, fmt.Errorf("%s:%d: fixed wants nine fields",
					path, n)
			}
			g := int32(0)
			if fs[9] == "end" {
				g = 1
			} else if fs[9] != "start" {
				return nil, fmt.Errorf("%s:%d: %q is not start or end",
					path, n, fs[9])
			}
			rows = append(rows, fixedRow{line: n, avail: num(fs[1]),
				bs: num(fs[2]), ps: num(fs[3]), pe: num(fs[4]),
				be: num(fs[5]), size: num(fs[6]), ms: num(fs[7]),
				me: num(fs[8]), endGives: g})
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no box",
					path, n)
			}
			r := &rows[len(rows)-1]
			for i := 0; i < 3; i++ {
				v, err := strconv.Atoi(fs[i+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.want[i] = int32(v)
			}
		default:
			return nil, fmt.Errorf("%s:%d: %q is not fixed or ->", path, n,
				fs[0])
		}
	}
	return rows, sc.Err()
}

// fixedSecond is §5.3.3 written out a second time.
func fixedSecond(r fixedRow) [3]int32 {
	const auto = int32(-1)
	frame := r.bs + r.ps + r.pe + r.be
	h, ms, me := r.size, r.ms, r.me
	known := frame
	for _, v := range []int32{h, ms, me} {
		if v != auto {
			known += v
		}
	}
	if known > r.avail {
		if ms == auto {
			ms = 0
		}
		if me == auto {
			me = 0
		}
	}
	if h != auto && ms != auto && me != auto {
		if r.endGives == 1 {
			me = auto
		} else {
			ms = auto
		}
	}
	autos := 0
	for _, v := range []int32{h, ms, me} {
		if v == auto {
			autos++
		}
	}
	switch {
	case autos == 1:
		if h == auto {
			h = r.avail - frame - ms - me
		} else if ms == auto {
			ms = r.avail - frame - h - me
		} else {
			me = r.avail - frame - h - ms
		}
	case h == auto:
		if ms == auto {
			ms = 0
		}
		if me == auto {
			me = 0
		}
		h = r.avail - frame - ms - me
	case autos > 1:
		rest := r.avail - frame - h
		ms, me = rest/2, rest-rest/2
	}
	return [3]int32{ms, h, me}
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
	work, spare := port.NewCells(), port.NewCells()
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
			if b.generated {
				port.CellsPush(boxes, b.minWidth)
				port.CellsPush(boxes, b.maxWidth)
			} else {
				port.CellsPush(boxes, -1)
				port.CellsPush(boxes, -1)
			}
			port.CellsPush(boxes, b.extra)
		}
		pagebox.PbResolve(boxes, row.avail, out, scratch, work, spare)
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

		// THE SUM NEVER EXCEEDS THE EDGE UNLESS IT HAD TO -- either the
		// content could not fit, or a `min-width` pinned a box wider than
		// the distribution would have made it. §5.3.2.3 pins first and
		// asks no questions afterwards: `the rules above are applied
		// again, but this time using the value of min-width as the
		// computed value for width`, and a width is a width.
		total := int32(0)
		minTotal := int32(0)
		floored := false
		for i := int32(0); i < 3; i++ {
			total += pagebox.PbOuter(boxes, i, port.CellsAt(out, i))
			minTotal += pagebox.PbOuter(boxes, i, row.boxes[i].minContent)
			if row.boxes[i].generated && row.boxes[i].minWidth != -1 {
				floored = true
			}
		}
		if total > row.avail && minTotal <= row.avail && !floored {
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
	// --- §5.3.3, THE FIXED DIMENSION
	//
	// The same ladder written out a second time, in Go, from the same five
	// sentences. Two readers by one hand can be wrong together; what this
	// catches is a kin bug the Go does not share, and an arithmetic slip in
	// either.
	{
		rows, err := readFixed(filepath.Join(repo, "test", "pagebox",
			"fixed.txt"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		o := port.NewCells()
		for _, r := range rows {
			pagebox.PbFixed(r.avail, r.bs, r.ps, r.pe, r.be, r.size, r.ms,
				r.me, r.endGives, o)
			got := [3]int32{pagebox.PbStartMargin(o), pagebox.PbSize(o),
				pagebox.PbEndMargin(o)}
			if got != r.want {
				note(fmt.Sprintf("fixed (line %d): %v, the corpus says %v",
					r.line, got, r.want))
				continue
			}
			pass++
			if second := fixedSecond(r); got != second {
				note(fmt.Sprintf("fixed (line %d): %v, the harness says %v",
					r.line, got, second))
				continue
			}
			pass++
			// THE EQUALITY §5.3.3 STATES MUST HOLD, whatever the ladder did
			// to get there -- that is the one claim independent of the five
			// rungs.
			if got[0]+r.bs+r.ps+got[1]+r.pe+r.be+got[2] != r.avail {
				note(fmt.Sprintf("fixed (line %d): %v does not sum to %d",
					r.line, got, r.avail))
				continue
			}
			pass++
		}
		fmt.Printf("  %d fixed dimensions\n", len(rows))
	}

	// A BOX THAT IS NOT GENERATED IS NOT PINNED, whatever the caller left
	// in its row. The corpus cannot say this -- a box with no `box` line
	// has no bounds to give -- so it is asked of the arena directly: an
	// ungenerated middle box with a max-width of 1 must change nothing.
	{
		lay := func(gen int32, bound int32) [3]int32 {
			bs := port.NewCells()
			for i := 0; i < 3; i++ {
				g, mx := int32(1), int32(-1)
				if i == 1 {
					g, mx = gen, bound
				}
				port.CellsPush(bs, g)
				port.CellsPush(bs, -1)
				port.CellsPush(bs, 100)
				port.CellsPush(bs, 400)
				port.CellsPush(bs, -1)
				port.CellsPush(bs, mx)
				port.CellsPush(bs, 0)
			}
			o := port.NewCells()
			pagebox.PbResolve(bs, 1000, o, port.NewCells(), port.NewCells(),
				port.NewCells())
			return [3]int32{port.CellsAt(o, 0), port.CellsAt(o, 1),
				port.CellsAt(o, 2)}
		}
		if lay(0, 1) != lay(0, -1) {
			note("an ungenerated box with a max-width changed the answer")
		} else {
			pass++
		}
		// and a GENERATED one with the same bound does change it, or the
		// row above passes for a resolver that ignores max-width entirely
		if lay(1, 1) == lay(1, -1) {
			note("a generated box with a max-width changed nothing")
		} else {
			pass++
		}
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
