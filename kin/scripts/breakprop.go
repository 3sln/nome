// A forced break found deep in a subtree, carried up to where it can happen.
//
// css-break-3 3.1.1. Breaks are only allowed BETWEEN SIBLINGS, so a value on
// a first or last in-flow child has to travel outward until it reaches a
// gap -- and it stops before it breaks through the nearest matching
// fragmentation context.
//
// The module does it in ONE BACKWARD PASS over boxes in document order, and
// that claim is what the gate is mostly about:
//
//   - A SECOND IMPLEMENTATION walks DOWNWARD from each box in turn, building
//     the chain of first (or last) in-flow children and folding it from the
//     deepest end. Per box rather than per tree, and in the other direction,
//     so agreement means the single sweep really does carry every value the
//     whole way.
//   - THE BOXES ARE IN DOCUMENT ORDER, every box after its parent, which is
//     what makes one pass enough -- checked, because it is an assumption the
//     module cannot verify for itself without the walk it is avoiding.
//   - A PARENT HAS AT MOST ONE FIRST AND ONE LAST IN-FLOW CHILD.
//   - PROPAGATION NEVER WEAKENS a box's own value: whatever a box asked for
//     itself, it still asks for.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/breakprop"
	"nome/breaks"
	"nome/port"
)

var values = map[string]int32{}
var names = map[int32]string{}
var contexts = map[string]int32{}

func init() {
	for n, f := range map[string]func() int32{
		"auto": breaks.BkAuto, "avoid": breaks.BkAvoid,
		"avoid-page": breaks.BkAvoidPage, "page": breaks.BkPage,
		"left": breaks.BkLeft, "right": breaks.BkRight,
		"recto": breaks.BkRecto, "verso": breaks.BkVerso,
		"avoid-column": breaks.BkAvoidColumn, "column": breaks.BkColumn,
		"avoid-region": breaks.BkAvoidRegion, "region": breaks.BkRegion,
	} {
		values[n] = f()
		names[f()] = n
	}
	contexts["none"] = breakprop.PrNoContext()
	contexts["page"] = breaks.BkTypePage()
	contexts["column"] = breaks.BkTypeColumn()
	contexts["region"] = breaks.BkTypeRegion()
}

type box struct {
	parent, before, after   int32
	first, last             int32
	context, reorders       int32
	wantBefore, wantAfter   int32
}

type caseRow struct {
	name  string
	line  int
	boxes []box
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
		fail := func(e string) error {
			return fmt.Errorf("%s:%d: %s", path, n, e)
		}
		if fs[0] != "box" {
			return nil, fail(fs[0] + " is not box")
		}
		if len(fs) != 11 || fs[8] != "=>" {
			return nil, fail("a box is parent, before, after, first, last, " +
				"context, flow, => and two effective values")
		}
		p, err := strconv.Atoi(fs[1])
		if err != nil {
			return nil, fail(err.Error())
		}
		val := func(k int) (int32, error) {
			v, ok := values[fs[k]]
			if !ok {
				return 0, fmt.Errorf("%q is not a break value", fs[k])
			}
			return v, nil
		}
		b := box{parent: int32(p)}
		if b.before, err = val(2); err != nil {
			return nil, fail(err.Error())
		}
		if b.after, err = val(3); err != nil {
			return nil, fail(err.Error())
		}
		for i, dst := range []*int32{&b.first, &b.last} {
			x, err := strconv.Atoi(fs[4+i])
			if err != nil {
				return nil, fail(err.Error())
			}
			*dst = int32(x)
		}
		ctx, ok := contexts[fs[6]]
		if !ok {
			return nil, fail(fs[6] + " is not page, column, region or none")
		}
		b.context = ctx
		switch fs[7] {
		case "flow":
			b.reorders = 0
		case "reorder":
			b.reorders = 1
		default:
			return nil, fail(fs[7] + " is not flow or reorder")
		}
		if b.wantBefore, err = val(9); err != nil {
			return nil, fail(err.Error())
		}
		if b.wantAfter, err = val(10); err != nil {
			return nil, fail(err.Error())
		}
		if b.parent < 0 {
			rows = append(rows, caseRow{name: name, line: n})
		}
		if len(rows) == 0 {
			return nil, fail("a tree must start with a box whose parent is -1")
		}
		r := &rows[len(rows)-1]
		r.boxes = append(r.boxes, b)
	}
	return rows, sc.Err()
}

// A SECOND IMPLEMENTATION, walking DOWNWARD from each box rather than once
// backward over all of them: build the chain of first (or last) in-flow
// children, stopping where a box reorders, and fold it from the deepest end.
func chainFold(bs []box, at int32, useFirst bool) int32 {
	own := func(i int32) int32 {
		if useFirst {
			return bs[i].before
		}
		return bs[i].after
	}
	child := func(i int32) int32 {
		for k := range bs {
			if bs[k].parent != i {
				continue
			}
			if useFirst && bs[k].first == 1 {
				return int32(k)
			}
			if !useFirst && bs[k].last == 1 {
				return int32(k)
			}
		}
		return -1
	}
	chain := []int32{at}
	for {
		cur := chain[len(chain)-1]
		if bs[cur].reorders == 1 {
			break
		}
		k := child(cur)
		if k < 0 {
			break
		}
		chain = append(chain, k)
	}
	v := own(chain[len(chain)-1])
	for i := len(chain) - 2; i >= 0; i-- {
		p := chain[i]
		// A FORCED value combines with the container's own; an unforced
		// one leaves the container's own (B8: a container's `avoid` is not
		// lost to its child's `auto`).
		if breakprop.PrStops(v, bs[p].context) == 1 ||
			breakprop.PrTarget(v) == breakprop.PrNoContext() {
			v = own(p)
		} else {
			v = breaks.BkCombine(own(p), v)
		}
	}
	return v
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

	rows, err := readCases(filepath.Join(repo, "test", "breakprop",
		"propagate.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, c := range rows {
		boxes := port.NewCells()
		for _, b := range c.boxes {
			for _, v := range []int32{b.parent, b.before, b.after, b.first,
				b.last, b.context, b.reorders} {
				port.CellsPush(boxes, v)
			}
		}
		before, after := port.NewCells(), port.NewCells()
		n := breakprop.PrPropagate(boxes, before, after)

		if n != int32(len(c.boxes)) {
			note(fmt.Sprintf("%s (line %d): %d boxes in, %d out", c.name,
				c.line, len(c.boxes), n))
			continue
		}

		wrong := -1
		for i, b := range c.boxes {
			if port.CellsAt(before, int32(i)) != b.wantBefore ||
				port.CellsAt(after, int32(i)) != b.wantAfter {
				wrong = i
			}
		}
		if wrong >= 0 {
			note(fmt.Sprintf("%s (line %d): box %d comes out %s/%s and the "+
				"corpus says %s/%s", c.name, c.line, wrong,
				names[port.CellsAt(before, int32(wrong))],
				names[port.CellsAt(after, int32(wrong))],
				names[c.boxes[wrong].wantBefore],
				names[c.boxes[wrong].wantAfter]))
		} else {
			pass++
		}

		// document order, and at most one first and one last in-flow child
		bad := ""
		firsts, lasts := map[int32]int{}, map[int32]int{}
		for i, b := range c.boxes {
			if b.parent >= int32(i) {
				bad = fmt.Sprintf("box %d's parent is %d, which is not "+
					"before it", i, b.parent)
			}
			if b.first == 1 {
				firsts[b.parent]++
			}
			if b.last == 1 {
				lasts[b.parent]++
			}
		}
		for p, k := range firsts {
			if k > 1 {
				bad = fmt.Sprintf("box %d has %d first in-flow children", p, k)
			}
		}
		for p, k := range lasts {
			if k > 1 {
				bad = fmt.Sprintf("box %d has %d last in-flow children", p, k)
			}
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}

		// the second implementation, walking downward per box
		off := -1
		for i := range c.boxes {
			if chainFold(c.boxes, int32(i), true) !=
				port.CellsAt(before, int32(i)) ||
				chainFold(c.boxes, int32(i), false) !=
					port.CellsAt(after, int32(i)) {
				off = i
			}
		}
		if off >= 0 {
			note(fmt.Sprintf("%s (line %d): box %d comes out %s/%s in one "+
				"backward pass and %s/%s walking down from it", c.name,
				c.line, off, names[port.CellsAt(before, int32(off))],
				names[port.CellsAt(after, int32(off))],
				names[chainFold(c.boxes, int32(off), true)],
				names[chainFold(c.boxes, int32(off), false)]))
		} else {
			pass++
		}

		// propagation never weakens what a box asked for itself
		weak := -1
		for i, b := range c.boxes {
			got := port.CellsAt(before, int32(i))
			if b.before != breaks.BkAuto() && got == breaks.BkAuto() {
				weak = i
			}
			gotA := port.CellsAt(after, int32(i))
			if b.after != breaks.BkAuto() && gotA == breaks.BkAuto() {
				weak = i
			}
		}
		if weak >= 0 {
			note(fmt.Sprintf("%s (line %d): box %d asked for %s and comes "+
				"out %s", c.name, c.line, weak, names[c.boxes[weak].before],
				names[port.CellsAt(before, int32(weak))]))
		} else {
			pass++
		}
	}

	fmt.Printf("  %d trees propagated\n", len(rows))
	if len(rows) < 10 {
		fmt.Printf("  FAIL only %d trees\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  breakprop: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
