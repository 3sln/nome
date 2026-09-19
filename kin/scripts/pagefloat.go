// Does nome put a page float where css-page-floats-3 §5.1 and §8 say?
//
// A SECOND IMPLEMENTATION of the placement, written from the specification's
// step list rather than from the module: it keeps a pair of running totals
// per container and walks forward, which is the same algorithm but not the
// same code. And five invariants hold whatever the document is:
//
//   - a float never lands before the container its search began in, because
//     §8 only ever says `make the FOLLOWING fragmentation container the
//     float reference`;
//   - a float that lands somewhere fits there: the two edges' totals never
//     exceed the container's room;
//   - floats on one edge of one container never overlap, and appear in the
//     order they were placed;
//   - the initial reference of a float is always a container that exists;
//   - and placing the page floats first can only push a later float ONWARD,
//     never backward -- which is what makes §8's ordering rule observable.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/pagefloat"
	"nome/port"
)

type pfloat struct {
	ref, anchor, way   int32
	deferKind, deferAt int32
	size, offset       int32
}

type caseRow struct {
	name   string
	line   int
	rooms  []int32
	floats []pfloat
	want   map[int]string
	told   bool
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
		switch fs[0] {
		case "box":
			v, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			if len(rows) == 0 || rows[len(rows)-1].told ||
				len(rows[len(rows)-1].floats) > 0 {
				rows = append(rows, caseRow{name: name, line: n,
					want: map[int]string{}})
			}
			r := &rows[len(rows)-1]
			r.rooms = append(r.rooms, int32(v))
		case "float":
			if len(fs) != 7 {
				return nil, fmt.Errorf("%s:%d: `float <ref> <anchor> <way> "+
					"<defer> <size> <offset>`", path, n)
			}
			var fl pfloat
			switch fs[1] {
			case "page":
				fl.ref = pagefloat.PfPage()
			case "column":
				fl.ref = pagefloat.PfColumn()
			case "region":
				fl.ref = pagefloat.PfRegion()
			default:
				return nil, fmt.Errorf("%s:%d: no reference %q", path, n,
					fs[1])
			}
			v, err := strconv.Atoi(fs[2])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			fl.anchor = int32(v)
			switch fs[3] {
			case "start":
				fl.way = pagefloat.PfBlockStart()
			case "end":
				fl.way = pagefloat.PfBlockEnd()
			default:
				return nil, fmt.Errorf("%s:%d: no direction %q", path, n,
					fs[3])
			}
			switch fs[4] {
			case "none":
				fl.deferKind = pagefloat.PfDeferNone()
			case "last":
				fl.deferKind = pagefloat.PfDeferLast()
			default:
				d, err := strconv.Atoi(fs[4])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				fl.deferKind, fl.deferAt = pagefloat.PfDeferCount(), int32(d)
			}
			sz, err := strconv.Atoi(fs[5])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			off, err := strconv.Atoi(fs[6])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			fl.size, fl.offset = int32(sz), int32(off)
			if fl.offset < 0 || fl.size < 0 {
				return nil, fmt.Errorf("%s:%d: a size of %d and an offset "+
					"of %d", path, n, fl.size, fl.offset)
			}
			r := &rows[len(rows)-1]
			if int(fl.anchor) >= len(r.rooms) {
				return nil, fmt.Errorf("%s:%d: an anchor in container %d of "+
					"%d", path, n, fl.anchor, len(r.rooms))
			}
			r.floats = append(r.floats, fl)
		case "->":
			head := strings.TrimSuffix(fs[1], ":")
			k, err := strconv.Atoi(head)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			r.want[k] = strings.Join(fs[2:], " ")
			r.told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not box, float or ->", path,
				n, fs[0])
		}
	}
	return rows, sc.Err()
}

func fillBoxes(rooms []int32) *port.Cells {
	cs := port.NewCells()
	for _, r := range rooms {
		port.CellsPush(cs, r)
		port.CellsPush(cs, 0)
		port.CellsPush(cs, 0)
	}
	return cs
}

func fillFloats(fl []pfloat) *port.Cells {
	cs := port.NewCells()
	for _, f := range fl {
		for _, v := range []int32{f.ref, f.anchor, f.way, f.deferKind,
			f.deferAt, f.size, f.offset} {
			port.CellsPush(cs, v)
		}
	}
	return cs
}

type landed struct{ where, at int32 }

// §5.1 and §8 written a second time
func place(rooms []int32, fl []pfloat) []landed {
	last := int32(len(rooms) - 1)
	usedStart := make([]int32, len(rooms))
	usedEnd := make([]int32, len(rooms))
	out := make([]landed, len(fl))
	for i := range out {
		out[i] = landed{-1, -1}
	}

	initial := func(f pfloat) int32 {
		switch f.deferKind {
		case pagefloat.PfDeferLast():
			return last
		case pagefloat.PfDeferNone():
			return f.anchor
		}
		if f.deferAt == 0 {
			return f.anchor
		}
		if f.deferAt > 0 {
			if want := f.anchor + f.deferAt; want <= last {
				return want
			}
			return last
		}
		// -1 is the last, -2 the next-to-last; an inexistent container
		// means the property is read as zero, which is the ANCHOR
		if back := last + 1 + f.deferAt; back >= 0 {
			return back
		}
		return f.anchor
	}

	one := func(k int, f pfloat) {
		at := initial(f)
		for at <= last {
			room := rooms[at] - (usedStart[at] + usedEnd[at])
			if room >= f.size+f.offset {
				break
			}
			at++
		}
		if at > last {
			return
		}
		used := &usedStart
		if f.way == pagefloat.PfBlockEnd() {
			used = &usedEnd
		}
		out[k] = landed{at, (*used)[at] + f.offset}
		(*used)[at] += f.offset + f.size
	}

	for k, f := range fl {
		if f.ref == pagefloat.PfPage() {
			one(k, f)
		}
	}
	for k, f := range fl {
		if f.ref != pagefloat.PfPage() {
			one(k, f)
		}
	}
	return out
}

// A GATE THAT DIES CANNOT SAY WHAT WAS WRONG. `pf-run` decides for itself
// which container to write into, so no bounds check here can come first: the
// index happens inside the module. Recovering the panic turns a crash into a
// named failure, which is the difference between a catch and a coincidence.
func run(rooms []int32, fl []pfloat) (got []landed, boxes *port.Cells,
	why string) {
	boxes = fillBoxes(rooms)
	out := port.NewCells()
	func() {
		defer func() {
			if r := recover(); r != nil {
				why = fmt.Sprintf("placing the floats went outside the "+
					"containers: %v", r)
			}
		}()
		pagefloat.PfRun(fillFloats(fl), boxes, out)
		for k := range fl {
			got = append(got, landed{pagefloat.PfWhere(out, int32(k)),
				pagefloat.PfAt(out, int32(k))})
		}
	}()
	return got, boxes, why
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

	rows, err := readCases(filepath.Join(repo, "test", "pagefloats",
		"floats.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, row := range rows {
		got, boxes, why := run(row.rooms, row.floats)
		bad := why
		for k, want := range row.want {
			if bad != "" {
				break
			}
			if k >= len(got) {
				bad = fmt.Sprintf("an answer for float %d of %d", k,
					len(got))
				break
			}
			have := fmt.Sprintf("%d %d", got[k].where, got[k].at)
			if got[k].where == pagefloat.PfOverset() {
				have = "overset"
			}
			if have != want {
				bad = fmt.Sprintf("float %d is `%s` and the corpus says "+
					"`%s`", k, have, want)
				break
			}
		}
		if bad == "" && len(row.want) != len(row.floats) {
			bad = fmt.Sprintf("%d answers for %d floats", len(row.want),
				len(row.floats))
		}
		if bad == "" {
			bad = properties(row.rooms, row.floats, got, boxes)
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", row.name, row.line, bad))
		} else {
			pass++
		}
	}

	// THE SWEEP, over container sizes and float shapes the corpus does not
	// reach.
	swept, bad := 0, ""
	shapes := [][]pfloat{
		{{pagefloat.PfColumn(), 0, pagefloat.PfBlockStart(),
			pagefloat.PfDeferNone(), 0, 20, 3}},
		{{pagefloat.PfColumn(), 0, pagefloat.PfBlockStart(),
			pagefloat.PfDeferNone(), 0, 20, 3},
			{pagefloat.PfPage(), 0, pagefloat.PfBlockEnd(),
				pagefloat.PfDeferCount(), 1, 25, 2}},
		{{pagefloat.PfRegion(), 1, pagefloat.PfBlockEnd(),
			pagefloat.PfDeferCount(), -1, 18, 0},
			{pagefloat.PfColumn(), 0, pagefloat.PfBlockStart(),
				pagefloat.PfDeferLast(), 0, 12, 4},
			{pagefloat.PfPage(), 2, pagefloat.PfBlockStart(),
				pagefloat.PfDeferCount(), -5, 30, 1}},
		{{pagefloat.PfColumn(), 0, pagefloat.PfBlockStart(),
			pagefloat.PfDeferCount(), 9, 200, 0}},
	}
	for _, fl := range shapes {
		for a := int32(0); a <= 60 && bad == ""; a += 7 {
			for b := int32(0); b <= 60; b += 11 {
				for c := int32(0); c <= 60; c += 13 {
					rooms := []int32{a, b, c}
					ok := true
					for _, f := range fl {
						if int(f.anchor) >= len(rooms) {
							ok = false
						}
					}
					if !ok {
						continue
					}
					swept++
					got, boxes, why := run(rooms, fl)
					if why == "" {
						why = properties(rooms, fl, got, boxes)
					}
					if why != "" {
						bad = fmt.Sprintf("rooms %v: %s", rooms, why)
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

	fmt.Printf("  %d documents, %d swept\n", len(rows), swept)
	if len(rows) < 12 {
		fmt.Printf("  FAIL only %d documents\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pagefloat: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func properties(rooms []int32, fl []pfloat, got []landed,
	boxes *port.Cells) string {
	last := int32(len(rooms) - 1)

	// THE SECOND IMPLEMENTATION
	want := place(rooms, fl)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		return fmt.Sprintf("the module says %v and the second reading says "+
			"%v", got, want)
	}

	// THE INITIAL REFERENCE IS A CONTAINER THAT EXISTS
	for _, f := range fl {
		at := pagefloat.PfInitial(f.anchor, f.deferKind, f.deferAt, last)
		if at < 0 || at > last {
			return fmt.Sprintf("an initial reference of %d in %d containers",
				at, len(rooms))
		}
	}

	// NEVER BEFORE WHERE THE SEARCH BEGAN
	for k, f := range fl {
		if got[k].where == pagefloat.PfOverset() {
			continue
		}
		from := pagefloat.PfInitial(f.anchor, f.deferKind, f.deferAt, last)
		if got[k].where < from {
			return fmt.Sprintf("float %d began at %d and landed at %d", k,
				from, got[k].where)
		}
	}

	// WHAT LANDED SOMEWHERE FITS THERE
	for i := range rooms {
		s := pagefloat.PfUsedStart(boxes, int32(i))
		e := pagefloat.PfUsedEnd(boxes, int32(i))
		if s+e > rooms[i] {
			return fmt.Sprintf("container %d holds %d and %d of %d", i, s, e,
				rooms[i])
		}
	}

	// FLOATS ON ONE EDGE OF ONE CONTAINER DO NOT OVERLAP, and keep the
	// order they were placed in
	for i := range rooms {
		for _, way := range []int32{pagefloat.PfBlockStart(),
			pagefloat.PfBlockEnd()} {
			edge := int32(-1)
			for k, f := range fl {
				if got[k].where != int32(i) || f.way != way {
					continue
				}
				if got[k].at < edge {
					return fmt.Sprintf("float %d sits at %d behind %d", k,
						got[k].at, edge)
				}
				edge = got[k].at + f.size
			}
		}
	}

	// WHAT §8's ORDERING RULE IS WORTH. Placing all the page floats first
	// gives them first claim, so against the same document placed purely
	// in document order a PAGE float can only land EARLIER and every other
	// float can only land LATER. Overset counts as past the end, which is
	// where it is.
	var flat []pfloat
	flat = append(flat, fl...)
	for i := range flat {
		flat[i].ref = pagefloat.PfColumn()
	}
	inOrder := place(rooms, flat)
	rank := func(l landed) int32 {
		if l.where == pagefloat.PfOverset() {
			return last + 1
		}
		return l.where
	}
	for k, f := range fl {
		mine, theirs := rank(got[k]), rank(inOrder[k])
		if f.ref == pagefloat.PfPage() && mine > theirs {
			return fmt.Sprintf("page float %d lands at %d with the page "+
				"floats first and at %d in document order", k, mine, theirs)
		}
		if f.ref != pagefloat.PfPage() && mine < theirs {
			return fmt.Sprintf("float %d lands at %d with the page floats "+
				"first and at %d in document order", k, mine, theirs)
		}
	}
	return ""
}
