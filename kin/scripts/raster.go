// Does nome's rasteriser cover what the polygon covers?
//
// THERE IS NO SPECIFICATION FOR THIS, so the gate cannot transcribe one. It
// does three things instead:
//
//   - a second reading of the same definition, structured differently: it
//     accumulates coverage per PIXEL by intersecting each span with each
//     pixel's own range, where the module walks the span and clamps;
//   - EXACT ANSWERS WHERE THE ANSWER MUST BE EXACT. A pixel-aligned
//     rectangle covers whole pixels wholly, and horizontal coverage is
//     exact within a sample row, so a rectangle whose y bounds are whole
//     pixels has an area the coverage must reproduce to the unit;
//   - and the symmetries: reversing a polygon's winding cannot change what
//     it covers under either rule, translating it by a whole pixel
//     translates the coverage, and coverage never leaves 0..255.
//
// The area check is the one that would catch a plausible-looking error. A
// rasteriser that is wrong by a subpixel everywhere still looks right in a
// spot check and cannot survive being asked what it thinks the area is.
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
	"nome/raster"
)

// A path is one or more closed RINGS under one fill rule. Two rings are
// what makes a hole -- a single self-intersecting ring is a different shape
// and gives a different answer, which is worth being able to write down.
type poly struct {
	rule  int32
	rings [][]int32 // each a list of x, y pairs in subpixels
}

type caseRow struct {
	name       string
	line       int
	p          poly
	py         int32
	left, wide int32
	want       []int32
	told       bool
}

func edgesOf(p poly) *port.Cells {
	cs := port.NewCells()
	for _, r := range p.rings {
		n := len(r) / 2
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			port.CellsPush(cs, r[i*2])
			port.CellsPush(cs, r[i*2+1])
			port.CellsPush(cs, r[j*2])
			port.CellsPush(cs, r[j*2+1])
		}
	}
	return cs
}

// REUSED ACROSS CALLS, because that is what a caller rendering row after
// row does and because a row that added to what was already there would
// otherwise never be noticed. A fresh arena every call hides it.
var sharedAcc = port.NewCells()
var sharedHits = port.NewCells()

func coverage(p poly, py, left, wide int32) []int32 {
	acc, hits := sharedAcc, sharedHits
	raster.RaRow(edgesOf(p), p.rule, py, left, wide, acc, hits)
	var out []int32
	for i := int32(0); i < wide; i++ {
		out = append(out, port.CellsAt(acc, i))
	}
	return out
}

// --- the same definition, read again

type crossing struct {
	x    int32
	wind int32
}

func second(p poly, py, left, wide int32) []int32 {
	sub := raster.RaSub()
	rows := raster.RaRows()
	acc := make([]int32, wide)
	for k := int32(0); k < rows; k++ {
		sy := raster.RaSampleY(py, k)
		var hits []crossing
		var flat [][4]int32
		for _, r := range p.rings {
			n := len(r) / 2
			for i := 0; i < n; i++ {
				j := (i + 1) % n
				flat = append(flat, [4]int32{r[i*2], r[i*2+1], r[j*2],
					r[j*2+1]})
			}
		}
		for _, e := range flat {
			ax, ay, bx, by := e[0], e[1], e[2], e[3]
			lo, hi, w := ay, by, int32(1)
			if ay > by {
				lo, hi, w = by, ay, -1
			}
			if !(lo <= sy && sy < hi) {
				continue
			}
			// from the LOWER end, so an edge and its reverse agree: a
			// truncating division is not symmetric
			px0, py0, px1, py1 := ax, ay, bx, by
			if py0 > py1 {
				px0, py0, px1, py1 = px1, py1, px0, py0
			}
			x := px0 + int32(int64(sy-py0)*int64(px1-px0)/int64(py1-py0))
			hits = append(hits, crossing{x, w})
		}
		sort.SliceStable(hits, func(a, b int) bool {
			return hits[a].x < hits[b].x
		})
		wind := int32(0)
		for j := 0; j+1 < len(hits); j++ {
			wind += hits[j].wind
			inside := wind != 0
			if p.rule == raster.RaEvenodd() {
				inside = (j+1)%2 == 1
			}
			if !inside {
				continue
			}
			xa, xb := hits[j].x, hits[j+1].x
			// per PIXEL rather than per span: ask each pixel how much of
			// this span lies in it
			for px := int32(0); px < wide; px++ {
				lo := (left + px) * sub
				hi := lo + sub
				a, b := xa, xb
				if a < lo {
					a = lo
				}
				if b > hi {
					b = hi
				}
				if b > a {
					acc[px] += b - a
				}
			}
		}
	}
	for i := range acc {
		acc[i] = acc[i] * 255 / raster.RaFull()
	}
	return acc
}

func readCases(path string) ([]caseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []caseRow
	name := ""
	var cur poly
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
		switch fs[0] {
		case "poly", "ring":
			at := 2
			if fs[0] == "poly" {
				cur = poly{}
				switch fs[1] {
				case "nonzero":
					cur.rule = raster.RaNonzero()
				case "evenodd":
					cur.rule = raster.RaEvenodd()
				default:
					return nil, fmt.Errorf("%s:%d: no rule %q", path, n,
						fs[1])
				}
			} else {
				at = 1
				if len(cur.rings) == 0 {
					return nil, fmt.Errorf("%s:%d: a ring with no poly",
						path, n)
				}
			}
			var pts []int32
			for _, t := range fs[at:] {
				v, err := strconv.Atoi(t)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				pts = append(pts, int32(v))
			}
			if len(pts) < 6 || len(pts)%2 != 0 {
				return nil, fmt.Errorf("%s:%d: %d coordinates is not a "+
					"ring", path, n, len(pts))
			}
			cur.rings = append(cur.rings, pts)
		case "row":
			var v [3]int32
			for k := 0; k < 3; k++ {
				x, err := strconv.Atoi(fs[k+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				v[k] = int32(x)
			}
			rows = append(rows, caseRow{name: name, line: n, p: cur,
				py: v[0], left: v[1], wide: v[2]})
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no row", path,
					n)
			}
			r := &rows[len(rows)-1]
			for _, t := range fs[1:] {
				v, err := strconv.Atoi(t)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.want = append(r.want, int32(v))
			}
			if int32(len(r.want)) != r.wide {
				return nil, fmt.Errorf("%s:%d: %d answers for %d pixels",
					path, n, len(r.want), r.wide)
			}
			r.told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not poly, row or ->", path,
				n, fs[0])
		}
	}
	return rows, sc.Err()
}

func reversed(p poly) poly {
	out := poly{rule: p.rule}
	for _, r := range p.rings {
		var back []int32
		n := len(r) / 2
		for i := n - 1; i >= 0; i-- {
			back = append(back, r[i*2], r[i*2+1])
		}
		out.rings = append(out.rings, back)
	}
	return out
}

func moved(p poly, dx, dy int32) poly {
	out := poly{rule: p.rule}
	for _, r := range p.rings {
		var to []int32
		for i := 0; i < len(r); i += 2 {
			to = append(to, r[i]+dx, r[i+1]+dy)
		}
		out.rings = append(out.rings, to)
	}
	return out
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

	rows, err := readCases(filepath.Join(repo, "test", "raster",
		"shapes.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, r := range rows {
		got := coverage(r.p, r.py, r.left, r.wide)
		bad := ""
		if !r.told {
			bad = fmt.Sprintf("no answer recorded -- nome says `-> %s`",
				show(got))
		} else if show(got) != show(r.want) {
			bad = fmt.Sprintf("%s and the corpus says %s", show(got),
				show(r.want))
		}
		// THE PROPERTIES RUN EVEN WHEN THE CORPUS DISAGREES, because the
		// two failures mean different things: a corpus mismatch may be the
		// corpus being wrong, while a second-reading mismatch is the
		// module. Reporting only the first hides which.
		if why := properties(r.p, r.py, r.left, r.wide); why != "" {
			bad = bad + " | " + why
		}
		if strings.TrimSpace(bad) != "" {
			note(fmt.Sprintf("%s (line %d): %s", r.name, r.line, bad))
		} else {
			pass++
		}
	}

	// PIXEL-ALIGNED RECTANGLES HAVE AN EXACT AREA, and the coverage must
	// reproduce it to the unit -- summed over every row the rectangle
	// touches, every pixel it touches is either whole or nothing.
	sub := raster.RaSub()
	exact := 0
	for w := int32(1); w <= 5; w++ {
		for h := int32(1); h <= 3; h++ {
			for ox := int32(0); ox <= 2; ox++ {
				p := poly{rule: raster.RaNonzero(), rings: [][]int32{{
					ox * sub, 0, (ox + w) * sub, 0,
					(ox + w) * sub, h * sub, ox * sub, h * sub}}}
				total := int32(0)
				for py := int32(0); py < h+2; py++ {
					for _, c := range coverage(p, py, 0, 10) {
						total += c
					}
				}
				exact++
				if total != w*h*255 {
					note(fmt.Sprintf("a %dx%d rectangle at %d covers %d "+
						"and should cover %d", w, h, ox, total, w*h*255))
				}
			}
		}
	}
	pass++

	// THE SWEEP: the second reading, and the symmetries.
	shapes := []poly{
		{raster.RaNonzero(), [][]int32{{0, 0, 1024, 0, 1024, 512, 0, 512}}},
		{raster.RaNonzero(), [][]int32{{40, 30, 900, 100, 500, 700}}},
		{raster.RaEvenodd(), [][]int32{{40, 30, 900, 100, 500, 700}}},
		{raster.RaNonzero(), [][]int32{{0, 0, 1280, 0, 1280, 512, 0, 512,
			256, 128, 256, 384, 1024, 384, 1024, 128}}},
		{raster.RaEvenodd(), [][]int32{{0, 0, 1280, 0, 1280, 512, 0, 512,
			256, 128, 256, 384, 1024, 384, 1024, 128}}},
		{raster.RaNonzero(), [][]int32{{-300, -200, 700, 50, 300, 900}}},
		{raster.RaNonzero(), [][]int32{{100, 100, 130, 100, 130, 130,
			100, 130}}},
		// TWO RINGS, which is a hole under either rule when they wind
		// opposite ways and a hole only under evenodd when they do not
		{raster.RaNonzero(), [][]int32{
			{0, 0, 1280, 0, 1280, 768, 0, 768},
			{300, 200, 300, 560, 900, 560, 900, 200}}},
		{raster.RaEvenodd(), [][]int32{
			{0, 0, 1280, 0, 1280, 768, 0, 768},
			{300, 200, 900, 200, 900, 560, 300, 560}}},
		{raster.RaNonzero(), [][]int32{
			{0, 0, 1280, 0, 1280, 768, 0, 768},
			{300, 200, 900, 200, 900, 560, 300, 560}}},
	}
	swept, bad := 0, ""
	for _, p := range shapes {
		for py := int32(-1); py <= 4 && bad == ""; py++ {
			for left := int32(-1); left <= 2; left++ {
				swept++
				got := coverage(p, py, left, 6)
				if want := second(p, py, left, 6); show(got) != show(want) {
					bad = fmt.Sprintf("row %d from %d: %s and the second "+
						"reading says %s", py, left, show(got), show(want))
					break
				}
				for _, c := range got {
					if c < 0 || c > 255 {
						bad = fmt.Sprintf("a coverage of %d", c)
					}
				}
				// REVERSING THE WINDING CANNOT CHANGE WHAT IS COVERED
				if r := coverage(reversed(p), py, left, 6); show(r) !=
					show(got) {
					bad = fmt.Sprintf("row %d from %d: reversed gives %s "+
						"and forward gives %s", py, left, show(r),
						show(got))
					break
				}
				// AND A WHOLE PIXEL OF TRANSLATION TRANSLATES THE COVERAGE
				if t := coverage(moved(p, sub, sub), py+1, left+1, 6); show(t) !=
					show(got) {
					bad = fmt.Sprintf("row %d from %d: moving a pixel gives "+
						"%s and staying gives %s", py, left, show(t),
						show(got))
					break
				}
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	fmt.Printf("  %d rows, %d rectangles, %d swept\n", len(rows), exact,
		swept)
	if len(rows) < 10 {
		fmt.Printf("  FAIL only %d rows\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  raster: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func show(v []int32) string {
	var out []string
	for _, x := range v {
		out = append(out, strconv.Itoa(int(x)))
	}
	return strings.Join(out, " ")
}

func properties(p poly, py, left, wide int32) string {
	got := coverage(p, py, left, wide)
	if want := second(p, py, left, wide); show(got) != show(want) {
		return fmt.Sprintf("%s and the second reading says %s", show(got),
			show(want))
	}
	for _, c := range got {
		if c < 0 || c > 255 {
			return fmt.Sprintf("a coverage of %d", c)
		}
	}
	if r := coverage(reversed(p), py, left, wide); show(r) != show(got) {
		return fmt.Sprintf("reversed gives %s", show(r))
	}
	return ""
}
