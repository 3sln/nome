// The cross axis -- css-flexbox-1 9.4 and 9.6.
//
// 9.7 decides how a line's items share the MAIN axis; this is the other one,
// and it is three questions rather than one loop: how big is the line, how
// big is each item in it, and where does everything sit.
//
// A LINE'S CROSS SIZE IS TWO MEASUREMENTS AND A MAXIMUM. The items aligned
// to a baseline are measured from the baseline OUTWARD -- the largest
// distance above it and the largest below it, summed -- while everything
// else is measured whole. So a line can be taller than its tallest item,
// which is the case a reader does not expect and the corpus leads with.
//
// Alongside the corpus, four properties:
//
//   - A LINE IS NEVER SMALLER THAN ITS TALLEST NON-BASELINE ITEM, and never
//     negative.
//   - EVERY BASELINE IN THE GROUP LANDS AT THE SAME PLACE: an item's offset
//     plus its own ascent is the line's ascent, for every item in the group.
//   - A STRETCHED ITEM NEVER LEAVES ITS OWN MIN/MAX, whatever the line does.
//   - AND `align-content` NEVER PUSHES A LINE PAST THE CONTAINER: the last
//     line's offset plus the lines' sizes is within the container, for every
//     value and every count.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/flexcross"
	"nome/port"
)

const none = -1

var aligns = map[string]int32{}

func init() {
	aligns["flex-start"] = flexcross.CaFlexStart()
	aligns["flex-end"] = flexcross.CaFlexEnd()
	aligns["center"] = flexcross.CaCenter()
	aligns["baseline"] = flexcross.CaBaseline()
	aligns["stretch"] = flexcross.CaStretch()
	aligns["space-between"] = flexcross.CaSpaceBetween()
	aligns["space-around"] = flexcross.CaSpaceAround()
	aligns["space-evenly"] = flexcross.CaSpaceEvenly()
}

type item struct {
	outer, align, ascent, autoMargin int32
	lo, hi, crossAuto                int32
	wantUsed, wantOffset             int32
}

type lineCase struct {
	name       string
	line       int
	single     int32
	container  int32
	items      []item
	cross      int32
	ascent     int32
	toldCross  bool
	toldAscent bool
}

type contentAsk struct {
	kind  string
	which int32
	want  int32
}

type contentCase struct {
	name                    string
	line                    int
	count, total, container int32
	align                   int32
	asks                    []contentAsk
}

func num(t string) (int32, error) {
	if t == "-" {
		return none, nil
	}
	v, err := strconv.Atoi(t)
	return int32(v), err
}

func readCases(path string) ([]lineCase, []contentCase, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	var lines []lineCase
	var contents []contentCase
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
		switch fs[0] {
		case "line":
			var single int32
			switch fs[1] {
			case "single":
				single = 1
			case "wrap":
				single = 0
			default:
				return nil, nil, fail(fs[1] + " is not single or wrap")
			}
			c, err := num(fs[2])
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			lines = append(lines, lineCase{name: name, line: n,
				single: single, container: c})
		case "it":
			if len(fs) != 11 || fs[8] != "->" {
				return nil, nil, fail("an item is seven fields, -> and two")
			}
			al, ok := aligns[fs[2]]
			if !ok {
				return nil, nil, fail(fs[2] + " is not an align value")
			}
			var v [6]int32
			for i, at := range []int{1, 3, 4, 5, 6, 7} {
				if v[i], err = num(fs[at]); err != nil {
					return nil, nil, fail(err.Error())
				}
			}
			u, err := num(fs[9])
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			o, err := num(fs[10])
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			r := &lines[len(lines)-1]
			r.items = append(r.items, item{v[0], al, v[1], v[2], v[3], v[4],
				v[5], u, o})
		case "cross", "ascent":
			v, err := num(fs[1])
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			r := &lines[len(lines)-1]
			if fs[0] == "cross" {
				r.cross, r.toldCross = v, true
			} else {
				r.ascent, r.toldAscent = v, true
			}
		case "content":
			al, ok := aligns[fs[4]]
			if !ok {
				return nil, nil, fail(fs[4] + " is not an align value")
			}
			var v [3]int32
			for i, at := range []int{1, 2, 3} {
				if v[i], err = num(fs[at]); err != nil {
					return nil, nil, fail(err.Error())
				}
			}
			contents = append(contents, contentCase{name: name, line: n,
				count: v[0], total: v[1], container: v[2], align: al})
		case "grow", "at":
			w, err := num(fs[1])
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			v, err := num(fs[2])
			if err != nil {
				return nil, nil, fail(err.Error())
			}
			c := &contents[len(contents)-1]
			c.asks = append(c.asks, contentAsk{fs[0], w, v})
		default:
			return nil, nil, fail(fs[0] + " is not a cross-axis record")
		}
	}
	return lines, contents, sc.Err()
}

func fill(items []item) *port.Cells {
	c := port.NewCells()
	for _, it := range items {
		for _, v := range []int32{it.outer, it.align, it.ascent,
			it.autoMargin} {
			port.CellsPush(c, v)
		}
	}
	return c
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	lines, contents, err := readCases(filepath.Join(repo, "test", "flex",
		"cross.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, c := range lines {
		cells := fill(c.items)
		cross := flexcross.CaLineCross(cells, c.single, c.container)
		ascent := flexcross.CaLineAscent(cells)

		if c.toldCross && cross != c.cross {
			note(fmt.Sprintf("%s (line %d): the line is %d and the corpus "+
				"says %d", c.name, c.line, cross, c.cross))
			continue
		}
		if c.toldAscent && ascent != c.ascent {
			note(fmt.Sprintf("%s (line %d): the ascent is %d and the corpus "+
				"says %d", c.name, c.line, ascent, c.ascent))
			continue
		}
		pass++

		bad := ""
		for i, it := range c.items {
			used := flexcross.CaItemCross(cells, int32(i), cross, it.lo,
				it.hi, it.crossAuto)
			off := flexcross.CaOffset(cells, int32(i), cross, used, ascent)
			if used != it.wantUsed || off != it.wantOffset {
				bad = fmt.Sprintf("item %d is %d at %d and the corpus says "+
					"%d at %d", i, used, off, it.wantUsed, it.wantOffset)
				break
			}
			// A STRETCHED ITEM NEVER LEAVES ITS OWN MIN AND MAX
			if it.align == flexcross.CaStretch() && it.crossAuto == 1 &&
				it.autoMargin == 0 {
				if it.hi != none && used > it.hi && used != it.lo {
					bad = fmt.Sprintf("item %d stretched to %d past a "+
						"maximum of %d", i, used, it.hi)
					break
				}
				if it.lo != none && used < it.lo {
					bad = fmt.Sprintf("item %d stretched to %d below a "+
						"minimum of %d", i, used, it.lo)
					break
				}
			}
			// EVERY BASELINE IN THE GROUP LANDS AT THE SAME PLACE
			if flexcross.CaBaselined(cells, int32(i)) == 1 &&
				off+it.ascent != ascent {
				bad = fmt.Sprintf("item %d's baseline lands at %d and the "+
					"line's is at %d", i, off+it.ascent, ascent)
				break
			}
		}
		// A LINE IS NEVER NEGATIVE, NOR SMALLER THAN A WHOLE-MEASURED ITEM
		if bad == "" && cross < 0 {
			bad = fmt.Sprintf("the line is %d", cross)
		}
		if bad == "" && !(c.single == 1 && c.container != none) {
			for i, it := range c.items {
				if flexcross.CaBaselined(cells, int32(i)) == 0 &&
					it.outer > cross {
					bad = fmt.Sprintf("item %d is %d in a line of %d", i,
						it.outer, cross)
				}
			}
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}
	}

	for _, c := range contents {
		bad := ""
		for _, a := range c.asks {
			var got int32
			if a.kind == "grow" {
				got = flexcross.CaStretchLines(c.count, c.total, c.container,
					c.align, a.which)
			} else {
				got = flexcross.CaContentOffset(c.count, c.total, c.container,
					c.align, a.which)
			}
			if got != a.want {
				bad = fmt.Sprintf("%s %d is %d and the corpus says %d",
					a.kind, a.which, got, a.want)
				break
			}
		}
		// STRETCH FILLS THE CONTAINER EXACTLY
		if bad == "" && c.align == flexcross.CaStretch() &&
			c.container != none && c.total < c.container {
			sum := c.total
			for k := int32(0); k < c.count; k++ {
				sum += flexcross.CaStretchLines(c.count, c.total, c.container,
					c.align, k)
			}
			if sum != c.container {
				bad = fmt.Sprintf("stretching reaches %d and the container "+
					"is %d", sum, c.container)
			}
		}
		// AND NOTHING IS PUSHED PAST THE CONTAINER
		if bad == "" && c.container != none && c.total <= c.container {
			last := flexcross.CaContentOffset(c.count, c.total, c.container,
				c.align, c.count-1)
			if last < 0 || last+c.total > c.container {
				bad = fmt.Sprintf("the last line sits at %d with %d of "+
					"lines in a container of %d", last, c.total, c.container)
			}
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}
	}

	// the two properties over a sweep, since the corpus stops at three lines
	bad := ""
	for _, al := range []int32{flexcross.CaFlexStart(), flexcross.CaFlexEnd(),
		flexcross.CaCenter(), flexcross.CaSpaceBetween(),
		flexcross.CaSpaceAround(), flexcross.CaStretch()} {
		for count := int32(1); count <= 6 && bad == ""; count++ {
			for total := int32(0); total <= 60; total += 7 {
				for container := int32(0); container <= 90; container += 11 {
					if total > container {
						// THE OVERFLOW SIDE, which the sweep used to skip
						// and so never asked about. Nothing here restates
						// the formula: these are the properties §8.4's
						// prose promises when the slack is negative.
						first := flexcross.CaContentOffset(count, total,
							container, al, 0)
						last := flexcross.CaContentOffset(count, total,
							container, al, count-1)
						switch al {
						case flexcross.CaFlexEnd():
							// the LAST line's cross-end edge lands exactly
							if last+total != container {
								bad = fmt.Sprintf("%d lines of %d overflow "+
									"%d under flex-end and end at %d", count,
									total, container, last+total)
							}
						case flexcross.CaCenter():
							// `overflow EQUALLY in both directions`, which
							// in whole numbers means within one
							over := -first
							under := first + total - container
							if over-under > 1 || under-over > 1 {
								bad = fmt.Sprintf("%d lines of %d overflow "+
									"%d by %d at the start and %d at the "+
									"end", count, total, container, over,
									under)
							}
						default:
							// every other value is SAFE, and safe under
							// overflow is the start
							if first != 0 || last != 0 {
								bad = fmt.Sprintf("%d lines of %d overflow "+
									"%d under %d and sit at %d..%d", count,
									total, container, al, first, last)
							}
						}
						// and nothing grows into space that is not there
						for k := int32(0); k < count && bad == ""; k++ {
							if g := flexcross.CaStretchLines(count, total,
								container, al, k); g != 0 {
								bad = fmt.Sprintf("line %d grew by %d while "+
									"%d of lines overflowed %d", k, g, total,
									container)
							}
						}
						continue
					}
					last := flexcross.CaContentOffset(count, total, container,
						al, count-1)
					if last < 0 || last+total > container {
						bad = fmt.Sprintf("%d lines of %d in %d under %d "+
							"put the last at %d", count, total, container,
							al, last)
					}
					sum := total
					for k := int32(0); k < count; k++ {
						sum += flexcross.CaStretchLines(count, total,
							container, al, k)
					}
					if al == flexcross.CaStretch() && sum != container {
						bad = fmt.Sprintf("%d lines of %d stretch to %d in "+
							"%d", count, total, sum, container)
					}
					if al != flexcross.CaStretch() && sum != total {
						bad = fmt.Sprintf("%d lines grew under %d", count, al)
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

	fmt.Printf("  %d lines, %d containers of lines\n", len(lines),
		len(contents))
	if len(lines) < 10 || len(contents) < 6 {
		fmt.Printf("  FAIL only %d and %d\n", len(lines), len(contents))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  flexcross: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
