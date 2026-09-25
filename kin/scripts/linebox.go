// Is a line box as tall as CSS 2.1 §10.8 says, with its baseline where §10.8
// puts it?
//
// THE SPECIFICATION IS THE ORACLE and it is vendored, so the corpus can cite
// it by sentence. Three things are checked:
//
//  1. the corpus records a height and a baseline for each line, worked out
//     from the spec by hand -- every case in it is small enough to do that;
//  2. a second implementation here re-derives both from the same rules;
//  3. four invariants hold whatever the boxes are: an inline box is exactly
//     `line-height` tall, the halves of the leading sum to the leading, the
//     line is at least as tall as its strut, and the baseline is inside it.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/linebox"
	"nome/port"
)

type boxRow struct{ ascent, descent, lineHeight, align, shift int32 }

// An ATOMIC row is written as what an inline-block has -- a margin box, a
// baseline, whether it has one, and whether it scrolls -- and the pair is
// computed rather than given, which is the thing under test.
type atomicRow struct {
	height, baseline, has, visible int32
}

type caseRow struct {
	name    string
	line    int
	boxes   []boxRow
	// the atomic rows by their index in `boxes`, so the second implementation
	// can derive the same pair from the same four numbers
	atomics map[int]atomicRow
	xHeight int32
	height  int32
	base    int32
	told    bool
}

var alignNames = map[string]int32{}

func init() {
	for i, n := range []string{"baseline", "sub", "super", "text-top",
		"middle", "text-bottom", "length", "top", "bottom"} {
		alignNames[n] = int32(i)
	}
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
		switch f[0] {
		case "strut":
			if len(f) != 5 {
				return nil, fmt.Errorf("%s:%d: strut wants four numbers", path, n)
			}
			var v [4]int32
			for i := 0; i < 4; i++ {
				x, err := strconv.Atoi(f[i+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				v[i] = int32(x)
			}
			rows = append(rows, caseRow{name: name, line: n, xHeight: v[3],
				boxes:   []boxRow{{v[0], v[1], v[2], 0, 0}},
				atomics: map[int]atomicRow{}})
		case "box":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a box with no strut", path, n)
			}
			if len(f) != 6 {
				return nil, fmt.Errorf("%s:%d: box wants three numbers, an "+
					"alignment and a shift", path, n)
			}
			align, ok := alignNames[f[4]]
			if !ok {
				return nil, fmt.Errorf("%s:%d: no alignment %q", path, n, f[4])
			}
			var v [4]int32
			for i, at := range []int{1, 2, 3, 5} {
				x, err := strconv.Atoi(f[at])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				v[i] = int32(x)
			}
			r := &rows[len(rows)-1]
			r.boxes = append(r.boxes, boxRow{v[0], v[1], v[2], align, v[3]})
		case "atomic":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an atomic with no strut", path, n)
			}
			if len(f) != 7 {
				return nil, fmt.Errorf("%s:%d: atomic wants a height, a "+
					"baseline, whether it has one, whether it is visible, an "+
					"alignment and a shift", path, n)
			}
			align, ok := alignNames[f[5]]
			if !ok {
				return nil, fmt.Errorf("%s:%d: no alignment %q", path, n, f[5])
			}
			var a [5]int32
			for i, at := range []int{1, 2, 3, 4, 6} {
				x, err := strconv.Atoi(f[at])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				a[i] = int32(x)
			}
			r := &rows[len(rows)-1]
			// the module computes the pair; the row is filled in below so the
			// corpus can carry the four numbers an inline-block actually has
			r.atomics[len(r.boxes)] = atomicRow{a[0], a[1], a[2], a[3]}
			r.boxes = append(r.boxes, boxRow{
				linebox.LbAtomicAscent(a[0], a[1], a[2], a[3]),
				linebox.LbAtomicDescent(a[0], a[1], a[2], a[3]),
				a[0], align, a[4]})
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no case", path, n)
			}
			if len(f) != 5 || f[1] != "height" || f[3] != "baseline" {
				return nil, fmt.Errorf("%s:%d: expected `-> height H "+
					"baseline B`", path, n)
			}
			h, err := strconv.Atoi(f[2])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			b, err := strconv.Atoi(f[4])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			r.height, r.base, r.told = int32(h), int32(b), true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not strut, box, atomic or ->",
				path, n, f[0])
		}
	}
	return rows, sc.Err()
}

// --- the second implementation, written from §10.8 rather than from the
// module: A' = A + L/2, D' = line-height - A', and the line is the distance
// from the uppermost top to the lowermost bottom.

func above(lh, a, d int32) int32 { return a + (lh-(a+d))/2 }
func below(lh, a, d int32) int32 { return lh - above(lh, a, d) }

func offset(b boxRow, p boxRow, xh int32) int32 {
	a, d := above(b.lineHeight, b.ascent, b.descent),
		below(b.lineHeight, b.ascent, b.descent)
	switch b.align {
	case 1: // sub
		return -b.shift
	case 2, 6: // super, length
		return b.shift
	case 3: // text-top
		return p.ascent - a
	case 5: // text-bottom
		return d - p.descent
	case 4: // middle
		return xh/2 - (a-d)/2
	}
	return 0
}

func measure(boxes []boxRow, xh int32) (h, baseline int32) {
	p := boxes[0]
	up, down := int32(0), int32(0)
	for _, b := range boxes {
		if b.align == 7 || b.align == 8 {
			continue
		}
		o := offset(b, p, xh)
		if u := o + above(b.lineHeight, b.ascent, b.descent); u > up {
			up = u
		}
		if l := below(b.lineHeight, b.ascent, b.descent) - o; l > down {
			down = l
		}
	}
	h = up + down
	for _, b := range boxes {
		if b.align == 7 && b.lineHeight > h {
			h = b.lineHeight
		}
	}
	mid := h
	for _, b := range boxes {
		if b.align == 8 && b.lineHeight > h {
			h = b.lineHeight
		}
	}
	return h, up + (h - mid)
}

// The second implementation of §10.8.1's sentence, written from the spec: the
// baseline is the last line box's unless there is none or the box does not have
// `overflow: visible`, and then it is the bottom margin edge.
func atomicPair(a atomicRow) (ascent, descent int32) {
	if a.has == 0 || a.visible == 0 {
		return a.height, 0
	}
	return a.baseline, a.height - a.baseline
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

	rows, err := readCases(filepath.Join(repo, "test", "linebox", "runs.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	boxes := port.NewCells()
	for _, row := range rows {
		port.CellsDrop(boxes, 0)
		for _, b := range row.boxes {
			port.CellsPush(boxes, b.ascent)
			port.CellsPush(boxes, b.descent)
			port.CellsPush(boxes, b.lineHeight)
			port.CellsPush(boxes, b.align)
			port.CellsPush(boxes, b.shift)
		}
		// AND THE ATOMIC ROWS AGREE WITH THE SENTENCE, checked before the line
		// is measured: `lb-atomic-push` fills a row the same way the parser
		// did, so the arena and the corpus cannot drift apart either.
		for at, a := range row.atomics {
			wantA, wantD := atomicPair(a)
			got := row.boxes[at]
			if got.ascent != wantA || got.descent != wantD {
				note(fmt.Sprintf("%s (line %d): the atomic at %d is %d/%d and "+
					"the sentence says %d/%d", row.name, row.line, at,
					got.ascent, got.descent, wantA, wantD))
				continue
			}
			one := port.NewCells()
			linebox.LbAtomicPush(one, a.height, a.baseline, a.has, a.visible,
				got.align, got.shift)
			if port.CellsLen(one) != linebox.LbStride() ||
				linebox.LbAscentAt(one, 0) != wantA ||
				linebox.LbDescentAt(one, 0) != wantD ||
				linebox.LbLineHeightAt(one, 0) != a.height ||
				linebox.LbAlignAt(one, 0) != got.align ||
				linebox.LbShiftAt(one, 0) != got.shift {
				note(fmt.Sprintf("%s (line %d): the pushed row for the atomic "+
					"at %d is not the row", row.name, row.line, at))
				continue
			}
			pass++
		}

		strut := row.boxes[0]
		h := linebox.LbHeight(boxes, strut.ascent, strut.descent, row.xHeight)
		b := linebox.LbBaselineFromTop(boxes, strut.ascent, strut.descent,
			row.xHeight)

		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> height %d baseline %d`", row.name, row.line, h, b))
		} else {
			if h != row.height || b != row.base {
				note(fmt.Sprintf("%s (line %d): height %d baseline %d, the "+
					"corpus says height %d baseline %d", row.name, row.line,
					h, b, row.height, row.base))
				continue
			}
			pass++
		}

		wantH, wantB := measure(row.boxes, row.xHeight)
		if h != wantH || b != wantB {
			note(fmt.Sprintf("%s (line %d): height %d baseline %d, the "+
				"harness says height %d baseline %d", row.name, row.line,
				h, b, wantH, wantB))
			continue
		}
		pass++

		// THE INVARIANTS, which hold whatever the boxes are.
		bad := false
		for i, bx := range row.boxes {
			a := linebox.LbAbove(bx.lineHeight, bx.ascent, bx.descent)
			d := linebox.LbBelow(bx.lineHeight, bx.ascent, bx.descent)
			// an inline box is EXACTLY `line-height` tall -- §10.8.1 says so,
			// and an implementation that halves the leading twice is not
			if a+d != bx.lineHeight {
				note(fmt.Sprintf("%s (line %d): box %d is %d tall, its "+
					"line-height is %d", row.name, row.line, i, a+d,
					bx.lineHeight))
				bad = true
				break
			}
			// and the two halves of the leading are the leading
			l := linebox.LbLeading(bx.lineHeight, bx.ascent, bx.descent)
			if (a - bx.ascent) + (d - bx.descent) != l {
				note(fmt.Sprintf("%s (line %d): box %d splits a leading of "+
					"%d into %d and %d", row.name, row.line, i, l,
					a-bx.ascent, d-bx.descent))
				bad = true
				break
			}
			pass++
		}
		if bad {
			continue
		}
		// the line is at least as tall as its strut, which is what the strut
		// is for
		if h < strut.lineHeight {
			note(fmt.Sprintf("%s (line %d): the line is %d and the strut is "+
				"%d", row.name, row.line, h, strut.lineHeight))
			continue
		}
		pass++
		// and the baseline is inside the line
		if b < 0 || b > h {
			note(fmt.Sprintf("%s (line %d): the baseline is %d of %d",
				row.name, row.line, b, h))
			continue
		}
		pass++
	}

	fmt.Printf("  %d line boxes\n", len(rows))
	if len(rows) < 10 {
		fmt.Printf("  FAIL only %d line boxes\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  linebox: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
