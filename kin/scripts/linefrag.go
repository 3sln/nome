// Fragmenting a flex or grid container.
//
// SPEC 13.3 calls this the largest unknown in the project, and both
// specifications agree in the same words: the exact LAYOUT of a fragmented
// flex or grid container is not defined at this level. What IS defined, and
// normatively, is where the break opportunities are, how break values
// travel, and how much room the next fragment gets -- eight rules for flex,
// five for grid, and nearly the same rules. This gate is that defined part.
//
// What rides along with the corpus:
//
//   - A SECOND IMPLEMENTATION of the propagation, gathering each line's
//     items first and folding them, where the module scans the whole item
//     list once per line.
//   - THE CONTAINER'S VALUE IS ONE OF ITS LINES' -- never something neither
//     an item nor a line asked for.
//   - PROPAGATION NEVER INVENTS A FORCED BREAK: if no item asks for one, no
//     line and no container does either.
//   - THE ROOM LEFT IS NEVER NEGATIVE AND NEVER GROWS, checked over a sweep
//     of every room against every amount consumed.
//   - AND `move whole` NEEDS BOTH ITS CONDITIONS, checked over all four
//     combinations, because the one that makes it terminate is the one a
//     reader is most likely to drop.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/breaks"
	"nome/earlybreak"
	"nome/linefrag"
	"nome/port"
)

var values = map[string]int32{}
var names = map[int32]string{}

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
}

type item struct{ line, before, after int32 }

type lineWant struct{ n, before, after int32 }

type boxRow struct {
	name          string
	line          int
	kind          int32
	items         []item
	before, after int32
	lines         []lineWant
	told          bool
}

type calcRow struct {
	name       string
	line       int
	kind       string
	a, b, want int32
}

func readCases(path string) ([]boxRow, []calcRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	var boxes []boxRow
	var calcs []calcRow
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
		num := func(k int) (int32, error) {
			v, err := strconv.Atoi(fs[k])
			return int32(v), err
		}
		val := func(k int) (int32, error) {
			v, ok := values[fs[k]]
			if !ok {
				return 0, fmt.Errorf("%q is not a break value", fs[k])
			}
			return v, nil
		}
		switch fs[0] {
		case "box":
			var k int32
			switch fs[1] {
			case "lines":
				k = linefrag.LxAcrossLines()
			case "items":
				k = linefrag.LxAcrossItems()
			default:
				return nil, nil, fail(fs[1] + " is not lines or items")
			}
			boxes = append(boxes, boxRow{name: name, line: n, kind: k})
		case "item":
			l, err := num(1)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			b, err := val(2)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			a, err := val(3)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			r := &boxes[len(boxes)-1]
			r.items = append(r.items, item{l, b, a})
		case "=>":
			b, err := val(1)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			a, err := val(2)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			r := &boxes[len(boxes)-1]
			r.before, r.after, r.told = b, a, true
		case "line":
			l, err := num(1)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			b, err := val(2)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			a, err := val(3)
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			r := &boxes[len(boxes)-1]
			r.lines = append(r.lines, lineWant{l, b, a})
		case "avail", "move":
			if len(fs) != 5 || fs[3] != "->" {
				return nil, nil, fail("expected two numbers, -> and one more")
			}
			var v [3]int32
			for i, k := range []int{1, 2, 4} {
				x, err := strconv.Atoi(fs[k])
				if err != nil {
					return nil, nil, fail(err.Error())
				}
				v[i] = int32(x)
			}
			calcs = append(calcs, calcRow{name, n, fs[0], v[0], v[1], v[2]})
		default:
			return nil, nil, fail(fs[0] +
				" is not box, item, =>, line, avail or move")
		}
	}
	return boxes, calcs, sc.Err()
}

// A SECOND IMPLEMENTATION of the propagation: gather each line's items and
// fold them, where the module scans the whole list once per line.
func lineValue(items []item, line int32, before bool) int32 {
	var on []item
	for _, it := range items {
		if it.line == line {
			on = append(on, it)
		}
	}
	v := breaks.BkAuto()
	for _, it := range on {
		if before {
			v = breaks.BkCombine(v, it.before)
		} else {
			v = breaks.BkCombine(v, it.after)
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

	boxes, calcs, err := readCases(filepath.Join(repo, "test", "flex",
		"fragment.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, c := range boxes {
		cells := port.NewCells()
		for _, it := range c.items {
			port.CellsPush(cells, it.line)
			port.CellsPush(cells, it.before)
			port.CellsPush(cells, it.after)
		}
		gotB := linefrag.LxContainerBefore(cells, c.kind)
		gotA := linefrag.LxContainerAfter(cells, c.kind)

		if !c.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`=> %s %s`", c.name, c.line, names[gotB], names[gotA]))
		} else if gotB != c.before || gotA != c.after {
			note(fmt.Sprintf("%s (line %d): the container comes out %s/%s "+
				"and the corpus says %s/%s", c.name, c.line, names[gotB],
				names[gotA], names[c.before], names[c.after]))
		} else {
			pass++
		}

		wrong := -1
		for _, w := range c.lines {
			if linefrag.LxLineBefore(cells, w.n) != w.before ||
				linefrag.LxLineAfter(cells, w.n) != w.after {
				wrong = int(w.n)
			}
		}
		if wrong >= 0 {
			note(fmt.Sprintf("%s (line %d): line %d comes out %s/%s and the "+
				"corpus says otherwise", c.name, c.line, wrong,
				names[linefrag.LxLineBefore(cells, int32(wrong))],
				names[linefrag.LxLineAfter(cells, int32(wrong))]))
		} else {
			pass++
		}

		// the second implementation, and the line count
		off := int32(-1)
		for l := int32(0); l < linefrag.LxLines(cells); l++ {
			if linefrag.LxLineBefore(cells, l) != lineValue(c.items, l, true) ||
				linefrag.LxLineAfter(cells, l) != lineValue(c.items, l, false) {
				off = l
			}
		}
		lines := int32(0)
		for _, it := range c.items {
			if it.line+1 > lines {
				lines = it.line + 1
			}
		}
		if off >= 0 {
			note(fmt.Sprintf("%s (line %d): line %d disagrees with the "+
				"second implementation", c.name, c.line, off))
		} else if linefrag.LxLines(cells) != lines {
			note(fmt.Sprintf("%s (line %d): %d lines, and the items are "+
				"spread over %d", c.name, c.line, linefrag.LxLines(cells),
				lines))
		} else {
			pass++
		}

		// the container's value is one of its lines' (or its items'), and
		// propagation never invents a forced break
		seen := map[int32]bool{breaks.BkAuto(): true}
		anyForced := false
		for _, it := range c.items {
			seen[it.before], seen[it.after] = true, true
			for _, k := range []int32{breaks.BkTypePage(),
				breaks.BkTypeColumn(), breaks.BkTypeRegion()} {
				if breaks.BkForces(it.before, k) == 1 ||
					breaks.BkForces(it.after, k) == 1 {
					anyForced = true
				}
			}
		}
		invented := false
		for _, k := range []int32{breaks.BkTypePage(), breaks.BkTypeColumn(),
			breaks.BkTypeRegion()} {
			if !anyForced && (breaks.BkForces(gotB, k) == 1 ||
				breaks.BkForces(gotA, k) == 1) {
				invented = true
			}
		}
		if invented {
			note(fmt.Sprintf("%s (line %d): no item asked for a forced break "+
				"and the container came out %s/%s", c.name, c.line,
				names[gotB], names[gotA]))
		} else if !seen[gotB] || !seen[gotA] {
			note(fmt.Sprintf("%s (line %d): the container came out %s/%s, "+
				"which no item asked for", c.name, c.line, names[gotB],
				names[gotA]))
		} else {
			pass++
		}
	}

	for _, c := range calcs {
		var got int32
		switch c.kind {
		case "avail":
			got = linefrag.LxAvailable(c.a, c.b)
		default:
			got = linefrag.LxMoveWhole(c.a, c.b)
		}
		if got != c.want {
			note(fmt.Sprintf("%s (line %d): %s %d %d is %d and the corpus "+
				"says %d", c.name, c.line, c.kind, c.a, c.b, got, c.want))
		} else {
			pass++
		}
	}

	// the room left is never negative and never grows as more is consumed
	bad := ""
	for room := int32(0); room <= 200 && bad == ""; room += 7 {
		last := int32(1) << 30
		for spent := int32(0); spent <= 260; spent += 5 {
			left := linefrag.LxAvailable(room, spent)
			if left < 0 {
				bad = fmt.Sprintf("%d of room with %d spent leaves %d", room,
					spent, left)
			}
			if left > last {
				bad = fmt.Sprintf("%d of room leaves more at %d spent than "+
					"at %d", room, spent, spent-5)
			}
			if left > room {
				bad = fmt.Sprintf("%d of room leaves %d", room, left)
			}
			last = left
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	// the break classes are the ones css-break-3 names, and they come from
	// `nome.earlybreak` rather than being repeated here
	if linefrag.LxClassBetween() != earlybreak.EbClassA() ||
		linefrag.LxClassEdge() != earlybreak.EbClassC() {
		note("the break classes are not Class A between and Class C at the " +
			"edges")
	} else {
		pass++
	}

	// and a forced break inside an item reaches no sibling
	if linefrag.LxForcedReachesSiblings() != 0 {
		note("a forced break inside an item is said to reach its siblings")
	} else {
		pass++
	}

	fmt.Printf("  %d containers, %d sums\n", len(boxes), len(calcs))
	if len(boxes) < 8 || len(calcs) < 8 {
		fmt.Printf("  FAIL only %d and %d\n", len(boxes), len(calcs))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  linefrag: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
