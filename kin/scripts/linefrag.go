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
//
// AND SINCE D693 IT GATES THE DECIDED PART TOO -- css-grid-2 13.1 taken as the
// specification and read for flex as well. What rides along with those rows:
//
//   - A TRACK THAT MAY NOT GROW KEEPS ITS SIZE EXACTLY, over a sweep.
//   - THE GROWTH IS A MAXIMUM: never smaller than the base, never smaller than
//     what is needed when it may grow, and monotone in both.
//   - THE TWO CASES DO NOT INTERACT: a content min function grows whatever the
//     maximum and the height are, and the height matters only to a flexible
//     row.
//   - A SPANNING ITEM GROWS NOTHING, over every pair of sizing functions.
//   - AND THE FLEX CROSS-CHECK IS ONE EQUATION: a flex line grows exactly when
//     its size did not come from a definite container size, which is
//     `lx-grows` over `lx-line-min-kind` and is the unification asserted
//     rather than described.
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
	"nome/gridtrack"
	"nome/linefrag"
	"nome/lu"
	"nome/port"
)

var values = map[string]int32{}
var names = map[int32]string{}

// The track sizing functions, by the names css-grid-2 gives them. `flex` is
// only legal as a maximum, which the grammar enforces and this gate does not
// re-check -- the rows that use it as a minimum would be rows about a grid
// nobody can write.
var kinds = map[string]int32{}
var kindNames = map[int32]string{}

func init() {
	for n, f := range map[string]func() int32{
		"length": gridtrack.GtLength, "auto": gridtrack.GtAuto,
		"min-content": gridtrack.GtMinContent,
		"max-content": gridtrack.GtMaxContent, "flex": gridtrack.GtFlex,
	} {
		kinds[n] = f()
		kindNames[f()] = n
	}
}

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

// A row of the DECIDED part: up to four arguments and one answer, with the
// kinds already turned into numbers.
type decRow struct {
	name string
	line int
	kind string
	arg  [4]int32
	want int32
	// `size` and `linemin` answer something that is not a length, so the
	// spelling is kept for the message.
	said string
}

func readCases(path string) ([]boxRow, []calcRow, []decRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, nil, err
	}
	defer f.Close()
	var boxes []boxRow
	var calcs []calcRow
	var decs []decRow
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
				return nil, nil, nil, fail(fs[1] + " is not lines or items")
			}
			boxes = append(boxes, boxRow{name: name, line: n, kind: k})
		case "item":
			l, err := num(1)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			b, err := val(2)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			a, err := val(3)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			r := &boxes[len(boxes)-1]
			r.items = append(r.items, item{l, b, a})
		case "=>":
			b, err := val(1)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			a, err := val(2)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			r := &boxes[len(boxes)-1]
			r.before, r.after, r.told = b, a, true
		case "line":
			l, err := num(1)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			b, err := val(2)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			a, err := val(3)
			if err != nil {
				return nil, nil, nil, fail(err.Error())
			}
			r := &boxes[len(boxes)-1]
			r.lines = append(r.lines, lineWant{l, b, a})
		case "grows", "final", "size", "extend", "linemin":
			// <kind> <args...> -> <answer>
			arrow := -1
			for i, f := range fs {
				if f == "->" {
					arrow = i
				}
			}
			if arrow < 0 || arrow != len(fs)-2 {
				return nil, nil, nil, fail("expected arguments, -> and one answer")
			}
			var r decRow
			r.name, r.line, r.kind = name, n, fs[0]
			r.said = fs[len(fs)-1]
			// the arguments, which are numbers except for a sizing function
			// name and `auto` standing for an unspecified height
			for i := 1; i < arrow; i++ {
				if i-1 >= len(r.arg) {
					return nil, nil, nil, fail("too many arguments")
				}
				if fs[0] == "size" && i == 1 && fs[i] == "auto" {
					r.arg[i-1] = lu.LuNone()
					continue
				}
				if fs[0] == "grows" && i <= 2 {
					k, ok := kinds[fs[i]]
					if !ok {
						return nil, nil, nil, fail(fs[i] +
							" is not a track sizing function")
					}
					r.arg[i-1] = k
					continue
				}
				x, err := strconv.Atoi(fs[i])
				if err != nil {
					return nil, nil, nil, fail(err.Error())
				}
				r.arg[i-1] = int32(x)
			}
			if fs[0] == "linemin" {
				k, ok := kinds[r.said]
				if !ok {
					return nil, nil, nil, fail(r.said +
						" is not a track sizing function")
				}
				r.want = k
			} else {
				x, err := strconv.Atoi(r.said)
				if err != nil {
					return nil, nil, nil, fail(err.Error())
				}
				r.want = int32(x)
			}
			decs = append(decs, r)
		case "avail", "move":
			if len(fs) != 5 || fs[3] != "->" {
				return nil, nil, nil, fail("expected two numbers, -> and one more")
			}
			var v [3]int32
			for i, k := range []int{1, 2, 4} {
				x, err := strconv.Atoi(fs[k])
				if err != nil {
					return nil, nil, nil, fail(err.Error())
				}
				v[i] = int32(x)
			}
			calcs = append(calcs, calcRow{name, n, fs[0], v[0], v[1], v[2]})
		default:
			return nil, nil, nil, fail(fs[0] +
				" is not box, item, =>, line, avail, move, grows, final, " +
				"size, extend or linemin")
		}
	}
	return boxes, calcs, decs, sc.Err()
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

	boxes, calcs, decs, err := readCases(filepath.Join(repo, "test", "flex",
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

	// ---- the decided part, css-grid-2 13.1 ----------------------------------
	for _, c := range decs {
		var got int32
		switch c.kind {
		case "grows":
			got = linefrag.LxGrows(c.arg[0], c.arg[1], c.arg[2], c.arg[3])
		case "final":
			got = linefrag.LxTrackFinal(c.arg[0], c.arg[1], c.arg[2])
		case "size":
			got = linefrag.LxContainerSize(c.arg[0], c.arg[1])
		case "extend":
			got = linefrag.LxExtend(c.arg[0], c.arg[1])
		default:
			got = linefrag.LxLineMinKind(c.arg[0], c.arg[1])
		}
		if got != c.want {
			said := strconv.Itoa(int(got))
			if c.kind == "linemin" {
				said = kindNames[got]
			}
			note(fmt.Sprintf("%s (line %d): %s comes out %s and the corpus "+
				"says %s", c.name, c.line, c.kind, said, c.said))
		} else {
			pass++
		}
	}

	// A TRACK THAT MAY NOT GROW KEEPS ITS SIZE, and one that may never comes
	// out smaller than either the size it had or the size it needs -- over a
	// grid of the two, both ways round.
	bad := ""
	for base := int32(0); base <= 200 && bad == ""; base += 13 {
		last := int32(-1)
		for needed := int32(0); needed <= 200; needed += 11 {
			kept := linefrag.LxTrackFinal(base, needed, 0)
			grown := linefrag.LxTrackFinal(base, needed, 1)
			if kept != base {
				bad = fmt.Sprintf("a track that may not grow went from %d to "+
					"%d", base, kept)
			}
			if grown < base || grown < needed {
				bad = fmt.Sprintf("%d needing %d came out %d", base, needed,
					grown)
			}
			if grown < last {
				bad = fmt.Sprintf("needing more made %d smaller", base)
			}
			if linefrag.LxExtend(base, needed) < base ||
				linefrag.LxExtend(base, needed) < needed {
				bad = fmt.Sprintf("extending %d to reach %d came out %d", base,
					needed, linefrag.LxExtend(base, needed))
			}
			last = grown
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	// THE TWO CASES DO NOT INTERACT, and a spanning item grows nothing: over
	// every pair of sizing functions, every height and three spans.
	bad = ""
	for _, mink := range []int32{gridtrack.GtLength(), gridtrack.GtAuto(),
		gridtrack.GtMinContent(), gridtrack.GtMaxContent()} {
		for _, maxk := range []int32{gridtrack.GtLength(), gridtrack.GtAuto(),
			gridtrack.GtMinContent(), gridtrack.GtMaxContent(),
			gridtrack.GtFlex()} {
			for _, explicit := range []int32{0, 1} {
				got := linefrag.LxGrows(mink, maxk, explicit, 1)
				want := int32(0)
				if mink != gridtrack.GtLength() {
					want = 1
				} else if maxk == gridtrack.GtFlex() && explicit == 0 {
					want = 1
				}
				if got != want {
					bad = fmt.Sprintf("%s/%s with explicit=%d grows %d",
						kindNames[mink], kindNames[maxk], explicit, got)
				}
				for _, span := range []int32{2, 3} {
					if linefrag.LxGrows(mink, maxk, explicit, span) != 0 {
						bad = fmt.Sprintf("%s/%s grew on a span of %d",
							kindNames[mink], kindNames[maxk], span)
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

	// AND THE FLEX CROSS-CHECK IS ONE EQUATION: a flex line grows exactly when
	// its cross size did not come from a definite container size. A line never
	// spans and is never flexible, so the only input that varies is the kind
	// `lx-line-min-kind` answers -- which is the unification asserted rather
	// than described.
	bad = ""
	for _, definite := range []int32{0, 1} {
		for _, stretched := range []int32{0, 1} {
			kind := linefrag.LxLineMinKind(definite, stretched)
			grows := linefrag.LxGrows(kind, gridtrack.GtLength(), definite, 1)
			want := int32(1)
			if definite == 1 && stretched == 1 {
				want = 0
			}
			if grows != want {
				bad = fmt.Sprintf("a line with definite=%d stretched=%d grows "+
					"%d", definite, stretched, grows)
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	// A SPECIFIED CONTAINER SIZE IGNORES THE SUM, and an auto one is the sum.
	bad = ""
	for sum := int32(0); sum <= 200; sum += 17 {
		if linefrag.LxContainerSize(lu.LuNone(), sum) != sum {
			bad = fmt.Sprintf("an auto container with %d of rows came out %d",
				sum, linefrag.LxContainerSize(lu.LuNone(), sum))
		}
		for _, said := range []int32{0, 64, 200} {
			if linefrag.LxContainerSize(said, sum) != said {
				bad = fmt.Sprintf("a container told %d with %d of rows came "+
					"out %d", said, sum, linefrag.LxContainerSize(said, sum))
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	// AND THE TRACKS ARE SIZED ONCE, which is the decision the rest rests on.
	if linefrag.LxSizedOnce() != 0 {
		note("the tracks are said to be sized again per fragment")
	} else {
		pass++
	}

	// the room left is never negative and never grows as more is consumed
	bad = ""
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

	fmt.Printf("  %d containers, %d sums, %d decided\n", len(boxes),
		len(calcs), len(decs))
	if len(boxes) < 8 || len(calcs) < 8 || len(decs) < 20 {
		fmt.Printf("  FAIL only %d, %d and %d\n", len(boxes), len(calcs),
			len(decs))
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
