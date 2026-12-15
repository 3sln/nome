// Which page is a box on, and where does that force a break?
//
// css-page-3 §8.1, vendored at `test/pagebox/css-page-3.html`. THE CORPUS IS A
// BOX TREE and not a document, for the reason `test/breakprop` gives: the
// property's answer is a fact about the tree and about one cell per box, so a
// case that built a document would be testing the box tree builder.
//
// Three checks: the corpus records the used, start and end value of every box
// and the breaks between named pairs; a second implementation here re-derives
// all four from §8.1's sentences; and the invariants say what a resolution
// means whatever the tree is.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/namedpage"
	"nome/port"
)

type boxIn struct {
	parent  int32
	applies int32
	name    string // "auto", "-" for the empty string, or a page type name
}

type caseRow struct {
	name  string
	line  int
	boxes []boxIn
	used  []string
	start []string
	end   []string
	// the breaks, as (before, after, forced)
	breaks [][3]int32
}

func readCases(path string) ([]caseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []caseRow
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		switch f[0] {
		case "case":
			rows = append(rows, caseRow{name: strings.Join(f[1:], " "), line: n})
		case "box":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a box with no case", path, n)
			}
			if len(f) != 4 {
				return nil, fmt.Errorf("%s:%d: box wants a parent, whether the "+
					"property applies, and a page", path, n)
			}
			p, err := strconv.Atoi(f[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			a, err := strconv.Atoi(f[2])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			// A PARENT COMES FIRST, which is what makes `np-resolve`'s single
			// forward pass right -- so the reader checks it rather than
			// trusting the corpus.
			if p < -1 || p >= len(r.boxes) {
				return nil, fmt.Errorf("%s:%d: box %d is not a parent this box "+
					"can have", path, n, p)
			}
			r.boxes = append(r.boxes, boxIn{int32(p), int32(a), f[3]})
		case "used", "start", "end":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no case", path, n)
			}
			r := &rows[len(rows)-1]
			switch f[0] {
			case "used":
				r.used = f[1:]
			case "start":
				r.start = f[1:]
			case "end":
				r.end = f[1:]
			}
		case "break":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a break with no case", path, n)
			}
			if len(f) != 4 || (f[3] != "yes" && f[3] != "no") {
				return nil, fmt.Errorf("%s:%d: expected `break <a> <b> "+
					"yes|no`", path, n)
			}
			a, err := strconv.Atoi(f[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			b, err := strconv.Atoi(f[2])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			want := int32(0)
			if f[3] == "yes" {
				want = 1
			}
			r := &rows[len(rows)-1]
			r.breaks = append(r.breaks, [3]int32{int32(a), int32(b), want})
		default:
			return nil, fmt.Errorf("%s:%d: %q is not case, box, used, start, "+
				"end or break", path, n, f[0])
		}
	}
	return rows, sc.Err()
}

// --- the arenas, built by hand: one box row per box and a flat child list,
// which is the shape `bt-build` produces and the shape this module reads.

func build(c caseRow) (*port.Cells, *port.Cells, *port.Cells, []byte) {
	boxes, kids, pages := port.NewCells(), port.NewCells(), port.NewCells()
	// THE NAMES GO IN ONE BLOB, separated by a space, because a page name is a
	// SPAN in the source and not a string: the module compares what is there.
	var src []byte
	spans := make([][2]int32, len(c.boxes))
	for i, b := range c.boxes {
		if b.name == "auto" {
			spans[i] = [2]int32{-1, -1}
			continue
		}
		if b.name == "-" {
			// the empty string, written where the source holds nothing
			spans[i] = [2]int32{int32(len(src)), int32(len(src))}
			continue
		}
		at := int32(len(src))
		src = append(src, []byte(b.name)...)
		spans[i] = [2]int32{at, int32(len(src))}
		src = append(src, ' ')
	}
	// the children of each box, gathered in document order
	children := make([][]int32, len(c.boxes))
	for i, b := range c.boxes {
		if b.parent >= 0 {
			children[b.parent] = append(children[b.parent], int32(i))
		}
	}
	first := make([]int32, len(c.boxes))
	for i := range c.boxes {
		first[i] = int32(port.CellsLen(kids))
		for _, k := range children[i] {
			port.CellsPush(kids, k)
		}
	}
	for i := range c.boxes {
		port.CellsPush(boxes, -1)               // bf-el
		port.CellsPush(boxes, 0)                // bf-outer
		port.CellsPush(boxes, 0)                // bf-inner
		port.CellsPush(boxes, -1)               // bf-marker
		port.CellsPush(boxes, first[i])         // bf-first
		port.CellsPush(boxes, int32(len(children[i]))) // bf-count
		port.CellsPush(boxes, -1)               // bf-split
		port.CellsPush(boxes, 0)                // bf-rank (D1667)
		port.CellsPush(boxes, 0)                // bf-order
	}
	for i, b := range c.boxes {
		port.CellsPush(pages, b.applies)
		port.CellsPush(pages, spans[i][0])
		port.CellsPush(pages, spans[i][1])
	}
	return boxes, kids, pages, src
}

// --- the second implementation, from §8.1's four sentences.

// usedOf resolves `auto` against non-auto ancestors, and the root's auto is the
// empty string.
func usedOf(c caseRow, i int) string {
	for at := i; at >= 0; at = int(c.boxes[at].parent) {
		if c.boxes[at].name != "auto" {
			if c.boxes[at].name == "-" {
				return ""
			}
			return c.boxes[at].name
		}
	}
	return ""
}

// startOf and endOf: the value propagated from the first or last child the
// property applies to, else the box's own used value.
func startOf(c caseRow, i int) string {
	for {
		next := -1
		for k := range c.boxes {
			if int(c.boxes[k].parent) == i && c.boxes[k].applies == 1 {
				next = k
				break
			}
		}
		if next < 0 {
			return usedOf(c, i)
		}
		i = next
	}
}

func endOf(c caseRow, i int) string {
	for {
		next := -1
		for k := range c.boxes {
			if int(c.boxes[k].parent) == i && c.boxes[k].applies == 1 {
				next = k
			}
		}
		if next < 0 {
			return usedOf(c, i)
		}
		i = next
	}
}

// nameOf reads a box index back as the name it stands for, which is how the
// module answers and how the corpus is written.
func nameOf(c caseRow, box int32) string {
	if box < 0 {
		return ""
	}
	if c.boxes[box].name == "-" {
		return ""
	}
	return c.boxes[box].name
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

	rows, err := readCases(filepath.Join(repo, "test", "pagebox", "named.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	out := port.NewCells()
	for _, row := range rows {
		boxes, kids, pages, src := build(row)
		n := namedpage.NpResolve(boxes, kids, pages, out)
		if n != int32(len(row.boxes)) {
			note(fmt.Sprintf("%s (line %d): resolved %d boxes of %d", row.name,
				row.line, n, len(row.boxes)))
			continue
		}
		bad := false
		for i := range row.boxes {
			got := nameOf(row, namedpage.NpUsed(out, int32(i)))
			// (1) the corpus, and (2) §8.1 written again
			if row.used != nil && i < len(row.used) {
				want := row.used[i]
				if want == "-" {
					want = ""
				}
				if got != want {
					note(fmt.Sprintf("%s (line %d): box %d is used %q, the "+
						"corpus says %q", row.name, row.line, i, got, want))
					bad = true
					break
				}
				pass++
			}
			if got != usedOf(row, i) {
				note(fmt.Sprintf("%s (line %d): box %d is used %q, the harness "+
					"says %q", row.name, row.line, i, got, usedOf(row, i)))
				bad = true
				break
			}
			pass++

			gs := nameOf(row, namedpage.NpStart(boxes, kids, pages, out,
				int32(i)))
			ge := nameOf(row, namedpage.NpEnd(boxes, kids, pages, out,
				int32(i)))
			if row.start != nil && i < len(row.start) {
				want := row.start[i]
				if want == "-" {
					want = ""
				}
				if gs != want {
					note(fmt.Sprintf("%s (line %d): box %d starts %q, the "+
						"corpus says %q", row.name, row.line, i, gs, want))
					bad = true
					break
				}
				pass++
			}
			if row.end != nil && i < len(row.end) {
				want := row.end[i]
				if want == "-" {
					want = ""
				}
				if ge != want {
					note(fmt.Sprintf("%s (line %d): box %d ends %q, the "+
						"corpus says %q", row.name, row.line, i, ge, want))
					bad = true
					break
				}
				pass++
			}
			if gs != startOf(row, i) || ge != endOf(row, i) {
				note(fmt.Sprintf("%s (line %d): box %d is %q..%q, the harness "+
					"says %q..%q", row.name, row.line, i, gs, ge,
					startOf(row, i), endOf(row, i)))
				bad = true
				break
			}
			pass++
		}
		if bad {
			continue
		}

		// (3) the breaks
		for _, b := range row.breaks {
			got := namedpage.NpForced(src, boxes, kids, pages, out, b[0], b[1])
			if got != b[2] {
				note(fmt.Sprintf("%s (line %d): a break between %d and %d is "+
					"%d, the corpus says %d", row.name, row.line, b[0], b[1],
					got, b[2]))
				continue
			}
			// and the harness's own answer, which is a string comparison
			want := int32(0)
			if endOf(row, int(b[0])) != startOf(row, int(b[1])) {
				want = 1
			}
			if got != want {
				note(fmt.Sprintf("%s (line %d): a break between %d and %d is "+
					"%d, the harness says %d", row.name, row.line, b[0], b[1],
					got, want))
				continue
			}
			pass++
		}

		// (4) THE INVARIANTS, which hold whatever the tree is.
		// The first page is the start value of the root -- §8.1's own sentence,
		// and a second way of asking it.
		if namedpage.NpFirstPage(boxes, kids, pages, out) !=
			namedpage.NpStart(boxes, kids, pages, out, 0) {
			note(fmt.Sprintf("%s (line %d): the first page is not the root's "+
				"start value", row.name, row.line))
			continue
		}
		pass++
		for i := range row.boxes {
			// A box that names a page IS its own used value, and a box that
			// does not is its parent's -- which is the resolution, stated as
			// an invariant rather than as a walk.
			u := namedpage.NpUsed(out, int32(i))
			if row.boxes[i].name != "auto" {
				if u != int32(i) {
					note(fmt.Sprintf("%s (line %d): box %d named a page and "+
						"resolved to %d", row.name, row.line, i, u))
					bad = true
					break
				}
			} else if p := row.boxes[i].parent; p >= 0 {
				if u != namedpage.NpUsed(out, p) {
					note(fmt.Sprintf("%s (line %d): box %d said auto and did "+
						"not take box %d's page", row.name, row.line, i, p))
					bad = true
					break
				}
			} else if u != -1 {
				note(fmt.Sprintf("%s (line %d): the root said auto and "+
					"resolved to %d", row.name, row.line, u))
				bad = true
				break
			}
			// AND A NAME IS THE SAME AS ITSELF, whatever it is: the comparison
			// has to be reflexive or nothing above means anything.
			if namedpage.NpSame(src, pages, u, u) != 1 {
				note(fmt.Sprintf("%s (line %d): box %d does not name its own "+
					"page", row.name, row.line, i))
				bad = true
				break
			}
			pass++
		}
		if bad {
			continue
		}
	}

	// AND THE COMPARISON ITSELF, on the two spellings a corpus row cannot
	// carry: an escape, and a name that is a prefix of another.
	{
		src := []byte("chapter chapte \\63 hapter")
		pages := port.NewCells()
		// three boxes, all applying, naming the three spans above
		for _, s := range [][2]int32{{0, 7}, {8, 14}, {15, 25}} {
			port.CellsPush(pages, 1)
			port.CellsPush(pages, s[0])
			port.CellsPush(pages, s[1])
		}
		if namedpage.NpSame(src, pages, 0, 2) != 1 {
			note("an escaped name is the same name")
		} else {
			pass++
		}
		if namedpage.NpSame(src, pages, 0, 1) != 0 {
			note("a name that is a prefix of another is not that name")
		} else {
			pass++
		}
		if namedpage.NpSame(src, pages, -1, -1) != 1 {
			note("two empty strings are the same page")
		} else {
			pass++
		}
		if namedpage.NpSame(src, pages, -1, 0) != 0 {
			note("and the empty string is not a named page")
		} else {
			pass++
		}
	}

	fmt.Printf("  %d box trees named\n", len(rows))
	if len(rows) < 8 {
		fmt.Printf("  FAIL only %d cases\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  namedpage: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
