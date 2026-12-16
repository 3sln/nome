// Does nome put a flex item where css-flexbox-1 §9.5 says?
//
// THE CORPUS CARRIES THE NUMBERS and this file carries the reasons. The
// second opinion here is not the module's arithmetic written again -- it is
// §8.2's PROSE turned into properties, which pin the answer without
// computing it:
//
//   - `the spacing between any two adjacent items is the same`, which in
//     whole numbers is `no two gaps differ by more than one`;
//   - the ends are what each value says they are: nothing for flex-start
//     and space-between, everything in front for flex-end, equal within one
//     for center, and half a gap for space-around;
//   - the pieces add up to the free space EXACTLY, which is the property a
//     per-gap division loses;
//   - no gap is negative, so the items keep their order and never overlap;
//   - and step 12's margins take ALL of the free space or NONE of it.
//
// A sweep runs the same properties over shapes the corpus does not reach,
// including the overflow side -- which is where `safe` decides matters and
// where the cross axis's gate was found looking away.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/flexmain"
	"nome/port"
)

type item struct {
	size               int32
	autoStart, autoEnd int32
}

type ask struct {
	kind  string
	which int32
	want  int32
}

type useCase struct {
	name      string
	line      int
	container int32
	align     int32
	wantWay   int32
	hasWay    bool
	items     []item
	asks      []ask
}

var names = map[string]int32{}

func init() {
	names["flex-start"] = flexmain.MnFlexStart()
	names["flex-end"] = flexmain.MnFlexEnd()
	names["center"] = flexmain.MnCenter()
	names["space-between"] = flexmain.MnSpaceBetween()
	names["space-around"] = flexmain.MnSpaceAround()
	names["space-evenly"] = flexmain.MnSpaceEvenly()
}

func num(t string) (int32, error) {
	v, err := strconv.Atoi(t)
	return int32(v), err
}

func readCases(path string) ([]useCase, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var cases []useCase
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
		case "case":
			if len(fs) != 3 {
				return nil, fmt.Errorf("%s:%d: `case <container> <value>`",
					path, n)
			}
			room, err := num(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			al, ok := names[fs[2]]
			if !ok {
				return nil, fmt.Errorf("%s:%d: no value %q", path, n, fs[2])
			}
			cases = append(cases, useCase{name: name, line: n,
				container: room, align: al})
		case "item":
			if len(cases) == 0 {
				return nil, fmt.Errorf("%s:%d: an item with no case", path, n)
			}
			sz, err := num(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			it := item{size: sz}
			for _, f := range fs[2:] {
				switch f {
				case "auto-start":
					it.autoStart = 1
				case "auto-end":
					it.autoEnd = 1
				case "auto-both":
					it.autoStart, it.autoEnd = 1, 1
				default:
					return nil, fmt.Errorf("%s:%d: no margin %q", path, n, f)
				}
			}
			c := &cases[len(cases)-1]
			c.items = append(c.items, it)
		case "way":
			if len(cases) == 0 {
				return nil, fmt.Errorf("%s:%d: a way with no case", path, n)
			}
			al, ok := names[fs[1]]
			if !ok {
				return nil, fmt.Errorf("%s:%d: no value %q", path, n, fs[1])
			}
			c := &cases[len(cases)-1]
			c.wantWay, c.hasWay = al, true
		case "left":
			if len(cases) == 0 {
				return nil, fmt.Errorf("%s:%d: a left with no case", path, n)
			}
			v, err := num(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			c := &cases[len(cases)-1]
			c.asks = append(c.asks, ask{kind: "left", want: v})
		case "at", "box", "lead", "trail":
			if len(cases) == 0 {
				return nil, fmt.Errorf("%s:%d: an ask with no case", path, n)
			}
			if len(fs) != 3 {
				return nil, fmt.Errorf("%s:%d: `%s <item> <value>`", path, n,
					fs[0])
			}
			k, err := num(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			v, err := num(fs[2])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			c := &cases[len(cases)-1]
			c.asks = append(c.asks, ask{kind: fs[0], which: k, want: v})
		default:
			return nil, fmt.Errorf("%s:%d: no such line %q", path, n, fs[0])
		}
	}
	return cases, sc.Err()
}

func fill(items []item) *port.Cells {
	cs := port.NewCells()
	for _, it := range items {
		port.CellsPush(cs, it.size)
		port.CellsPush(cs, it.autoStart)
		port.CellsPush(cs, it.autoEnd)
	}
	return cs
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// §8.2's PROSE as properties. Returns "" when the line obeys all of them.
func properties(items []item, container, align int32) string {
	cs := fill(items)
	n := int32(len(items))
	if n == 0 {
		return ""
	}
	free := flexmain.MnFree(cs, container)
	autos := flexmain.MnAutos(cs)
	left := flexmain.MnLeft(cs, container)

	// D1776: THE ONE-PASS PLACEMENT IS THE ITEM-BY-ITEM ONE. `mn-boxes`
	// appends every item's border-box offset after what `out` already holds
	// (a caller's stack); each must be `mn-box`'s, which places one item from
	// scratch, and the cells below it untouched.
	out := port.NewCells()
	port.CellsPush(out, 77)
	if got := flexmain.MnBoxes(cs, container, align, out); got != n ||
		port.CellsLen(out) != n+1 || port.CellsAt(out, 0) != 77 {
		return fmt.Sprintf("mn-boxes answered %d and left %d cells", got,
			port.CellsLen(out))
	}
	for k := int32(0); k < n; k++ {
		if b, w := port.CellsAt(out, k+1), flexmain.MnBox(cs, container, align, k); b != w {
			return fmt.Sprintf("mn-boxes puts item %d at %d and mn-box at %d", k, b, w)
		}
	}

	// STEP 12 TAKES ALL OF IT OR NONE OF IT
	var margins int32
	var used []int32
	for k := int32(0); k < n; k++ {
		lead := flexmain.MnMargin(cs, container, k, 0)
		trail := flexmain.MnMargin(cs, container, k, 1)
		if items[k].autoStart == 0 && lead != 0 {
			return fmt.Sprintf("item %d has no auto margin and got %d", k,
				lead)
		}
		if items[k].autoEnd == 0 && trail != 0 {
			return fmt.Sprintf("item %d has no auto end margin and got %d", k,
				trail)
		}
		if items[k].autoStart != 0 {
			used = append(used, lead)
		}
		if items[k].autoEnd != 0 {
			used = append(used, trail)
		}
		margins += lead + trail
	}
	if free > 0 && autos > 0 {
		if margins != free {
			return fmt.Sprintf("%d of auto margins for %d of free space",
				margins, free)
		}
		if left != 0 {
			return fmt.Sprintf("the margins took %d and %d is still left",
				margins, left)
		}
		for _, a := range used {
			for _, b := range used {
				if abs(a-b) > 1 {
					return fmt.Sprintf("auto margins of %d and %d are not "+
						"`equally`", a, b)
				}
			}
		}
	} else {
		if margins != 0 {
			return fmt.Sprintf("%d of auto margins with %d of free space",
				margins, free)
		}
		if left != free {
			return fmt.Sprintf("%d is left of %d of free space", left, free)
		}
	}

	// THE GAPS, read off the positions rather than computed
	way := flexmain.MnJustify(cs, container, align)
	leading := flexmain.MnPosition(cs, container, align, 0)
	gaps := make([]int32, 0, n)
	for k := int32(0); k+1 < n; k++ {
		here := flexmain.MnPosition(cs, container, align, k)
		next := flexmain.MnPosition(cs, container, align, k+1)
		gap := next - here - flexmain.MnOuter(cs, container, k)
		if gap < 0 {
			return fmt.Sprintf("items %d and %d overlap by %d", k, k+1, -gap)
		}
		gaps = append(gaps, gap)
		// the border box sits inside the outer box by its leading margin
		if flexmain.MnBox(cs, container, align, k)-here !=
			flexmain.MnMargin(cs, container, k, 0) {
			return fmt.Sprintf("item %d's box is not its margin in", k)
		}
	}
	last := flexmain.MnPosition(cs, container, align, n-1)
	trailing := container - (last + flexmain.MnOuter(cs, container, n-1))

	// IT ALL ADDS UP EXACTLY
	var spread int32
	for _, g := range gaps {
		spread += g
	}
	if leading+spread+trailing != left {
		return fmt.Sprintf("%d at the front, %d between and %d after makes "+
			"%d of %d", leading, spread, trailing, leading+spread+trailing,
			left)
	}

	// `THE SPACING BETWEEN ANY TWO ADJACENT ITEMS IS THE SAME`
	for _, a := range gaps {
		for _, b := range gaps {
			if abs(a-b) > 1 {
				return fmt.Sprintf("gaps of %d and %d are not the same", a, b)
			}
		}
	}

	// AND THE ENDS ARE WHAT THE VALUE SAYS THEY ARE
	switch way {
	case flexmain.MnFlexStart():
		if leading != 0 {
			return fmt.Sprintf("flex-start starts at %d", leading)
		}
	case flexmain.MnFlexEnd():
		if trailing != 0 {
			return fmt.Sprintf("flex-end leaves %d after it", trailing)
		}
	case flexmain.MnCenter():
		if abs(leading-trailing) > 1 {
			return fmt.Sprintf("center leaves %d and %d", leading, trailing)
		}
	case flexmain.MnSpaceBetween():
		if leading != 0 || trailing != 0 {
			return fmt.Sprintf("space-between leaves %d and %d", leading,
				trailing)
		}
	case flexmain.MnSpaceAround():
		if abs(leading-trailing) > 1 {
			return fmt.Sprintf("space-around leaves %d and %d", leading,
				trailing)
		}
		// `HALF the size of the spacing between flex items`
		for _, g := range gaps {
			if abs(2*leading-g) > 2 {
				return fmt.Sprintf("an end of %d is not half a gap of %d",
					leading, g)
			}
		}
	case flexmain.MnSpaceEvenly():
		// css-align-3: `the spacing between ... and the space before the
		// first and after the last ... are all the same`
		for _, g := range append(gaps, leading, trailing) {
			if abs(g-leading) > 1 {
				return fmt.Sprintf("space-evenly leaves %d beside a gap of %d",
					leading, g)
			}
		}
	}
	return ""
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

	cases, err := readCases(filepath.Join(repo, "test", "flex", "main.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	items := 0
	for _, c := range cases {
		items += len(c.items)
		cs := fill(c.items)
		bad := ""
		for _, a := range c.asks {
			var got int32
			switch a.kind {
			case "at":
				got = flexmain.MnPosition(cs, c.container, c.align, a.which)
			case "box":
				got = flexmain.MnBox(cs, c.container, c.align, a.which)
			case "lead":
				got = flexmain.MnMargin(cs, c.container, a.which, 0)
			case "trail":
				got = flexmain.MnMargin(cs, c.container, a.which, 1)
			case "left":
				got = flexmain.MnLeft(cs, c.container)
			}
			if got != a.want {
				bad = fmt.Sprintf("%s %d is %d and the corpus says %d",
					a.kind, a.which, got, a.want)
				break
			}
		}
		if bad == "" && c.hasWay {
			if way := flexmain.MnJustify(cs, c.container, c.align); way !=
				c.wantWay {
				bad = fmt.Sprintf("the value used is %d and the corpus says "+
					"%d", way, c.wantWay)
			}
		}
		if bad == "" {
			bad = properties(c.items, c.container, c.align)
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}
	}

	// THE SWEEP, over shapes the corpus does not reach and both sides of
	// the line: a container smaller than the items is as real as one larger.
	shapes := [][]item{
		{{10, 0, 0}},
		{{10, 0, 0}, {14, 0, 0}},
		{{10, 0, 0}, {14, 0, 0}, {6, 0, 0}},
		{{7, 0, 0}, {7, 0, 0}, {7, 0, 0}, {7, 0, 0}},
		{{10, 1, 0}, {14, 0, 0}, {6, 0, 0}},
		{{10, 0, 0}, {14, 0, 1}, {6, 1, 0}},
		{{10, 1, 1}, {14, 0, 0}},
		{{0, 0, 0}, {13, 0, 0}, {0, 0, 0}},
		{{-4, 0, 0}, {20, 0, 0}, {5, 0, 0}},
		// D1776: auto margins on both sides of several items, so the odd
		// units of the free space land on different margins.
		{{3, 1, 1}, {5, 1, 0}, {2, 0, 1}, {4, 1, 1}, {1, 0, 0}},
		{{9, 0, 1}, {0, 1, 1}, {6, 1, 0}},
	}
	swept, bad := 0, ""
	for _, shape := range shapes {
		for _, al := range []int32{flexmain.MnFlexStart(),
			flexmain.MnFlexEnd(), flexmain.MnCenter(),
			flexmain.MnSpaceBetween(), flexmain.MnSpaceAround(),
			flexmain.MnSpaceEvenly()} {
			for room := int32(-5); room <= 70 && bad == ""; room++ {
				swept++
				if why := properties(shape, room, al); why != "" {
					bad = fmt.Sprintf("%d items in %d under %d: %s",
						len(shape), room, al, why)
				}
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	fmt.Printf("  %d cases, %d items, %d shapes swept\n", len(cases), items,
		swept)
	if len(cases) < 15 {
		fmt.Printf("  FAIL only %d cases\n", len(cases))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  flexmain: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
