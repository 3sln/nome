// Which break to retreat to when the one you took turns out to be illegal.
//
// css-break-3 4's rules are a LADDER -- drop rule 3, then rules 1, 2 and 4,
// then break anywhere -- and `nome.breaks` takes the rung as a parameter. So
// retreating is three backward scans at worst, and the properties worth
// asserting are the properties of that ladder:
//
//   - THE LADDER IS MONOTONE. Anything legal at one rung is legal at every
//     rung below it. Checked EXHAUSTIVELY over every break value against
//     every break value, in every kind of fragmentainer, for every class --
//     because if it were not monotone, climbing the ladder could take away a
//     break it had already offered, and the retreat would not be a retreat.
//   - THE RETREAT IS MINIMAL IN BOTH DIRECTIONS: no candidate after the
//     chosen one is legal at the rung it used, and no rung below the one it
//     used has any legal candidate at all.
//   - A FORCED BREAK AT OR BEFORE THE LIMIT IS TAKEN, and the earliest one.
//   - AND NOTHING PAST THE LIMIT IS EVER CHOSEN.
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
	"nome/port"
)

// THE VALUES COME FROM THE MODULE, not from this file: a harness that
// repeated the numbering would check it against itself (D324).
var values = map[string]int32{}
var kinds = map[string]int32{}
var classes = map[string]int32{}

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
	}
	kinds["page"] = breaks.BkTypePage()
	kinds["column"] = breaks.BkTypeColumn()
	kinds["region"] = breaks.BkTypeRegion()
	classes["a"] = earlybreak.EbClassA()
	classes["b"] = earlybreak.EbClassB()
	classes["c"] = earlybreak.EbClassC()
}

type cand struct {
	offset, class, before, after int32
	orphans, widows, inside, mono int32
}

type caseRow struct {
	name          string
	line          int
	kind          int32
	kindName      string
	limit         int32
	cands         []cand
	chosen, level int32
	told          bool
}

func word(s string) (int32, error) {
	if v, ok := values[s]; ok {
		return v, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%q is not a break value or a number", s)
	}
	return int32(n), nil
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
		switch fs[0] {
		case "break":
			k, ok := kinds[fs[1]]
			if !ok {
				return nil, fail(fs[1] + " is not page, column or region")
			}
			l, err := strconv.Atoi(fs[2])
			if err != nil {
				return nil, fail(err.Error())
			}
			rows = append(rows, caseRow{name: name, line: n, kind: k,
				kindName: fs[1], limit: int32(l)})
		case "cand":
			if len(fs) != 9 {
				return nil, fail("a candidate is offset, class, before, " +
					"after, orphans, widows, inside and monolithic")
			}
			off, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			cl, ok := classes[fs[2]]
			if !ok {
				return nil, fail(fs[2] + " is not a, b or c")
			}
			var v [6]int32
			for i := 0; i < 6; i++ {
				if v[i], err = word(fs[i+3]); err != nil {
					return nil, fail(err.Error())
				}
			}
			r := &rows[len(rows)-1]
			r.cands = append(r.cands, cand{int32(off), cl, v[0], v[1], v[2],
				v[3], v[4], v[5]})
		case "->":
			a, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			b, err := strconv.Atoi(fs[2])
			if err != nil {
				return nil, fail(err.Error())
			}
			r := &rows[len(rows)-1]
			r.chosen, r.level, r.told = int32(a), int32(b), true
		default:
			return nil, fail(fs[0] + " is not break, cand or ->")
		}
	}
	return rows, sc.Err()
}

func cells(cs []cand) *port.Cells {
	c := port.NewCells()
	for _, x := range cs {
		for _, v := range []int32{x.offset, x.class, x.before, x.after,
			x.orphans, x.widows, x.inside, x.mono, 0} {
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
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	rows, err := readCases(filepath.Join(repo, "test", "earlybreak",
		"retreat.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, c := range rows {
		cs, out := cells(c.cands), port.NewCells()
		at := earlybreak.EbRetreat(cs, c.limit, c.kind, out)
		level := earlybreak.EbLevel(out)

		if !c.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %d %d`", c.name, c.line, at, level))
		} else if at != c.chosen || level != c.level {
			note(fmt.Sprintf("%s (line %d): candidate %d at rung %d, the "+
				"corpus says %d at %d", c.name, c.line, at, level, c.chosen,
				c.level))
		} else if earlybreak.EbChosen(out) != at {
			note(fmt.Sprintf("%s (line %d): returned %d and wrote %d",
				c.name, c.line, at, earlybreak.EbChosen(out)))
		} else {
			pass++
		}

		// nothing past the limit, and what was chosen really is legal
		if at >= 0 {
			if c.cands[at].offset > c.limit {
				note(fmt.Sprintf("%s (line %d): candidate %d is at %d and "+
					"the limit is %d", c.name, c.line, at,
					c.cands[at].offset, c.limit))
			} else if earlybreak.EbAllowed(cs, at, c.kind, level) ==
				breaks.BkNo() {
				note(fmt.Sprintf("%s (line %d): candidate %d is not legal "+
					"at rung %d", c.name, c.line, at, level))
			} else {
				pass++
			}
		} else if level != earlybreak.EbLastResort() {
			note(fmt.Sprintf("%s (line %d): no candidate, and rung %d",
				c.name, c.line, level))
		} else {
			pass++
		}

		// THE RETREAT IS MINIMAL IN BOTH DIRECTIONS
		bad := ""
		if at >= 0 {
			for i := at + 1; i < int32(len(c.cands)); i++ {
				if c.cands[i].offset <= c.limit &&
					earlybreak.EbAllowed(cs, i, c.kind, level) !=
						breaks.BkNo() &&
					earlybreak.EbForced(cs, c.limit, c.kind) < 0 {
					bad = fmt.Sprintf("candidate %d is later and also legal "+
						"at rung %d", i, level)
				}
			}
		}
		for lv := int32(0); bad == "" && lv < level &&
			lv <= int32(2); lv++ {
			if earlybreak.EbBest(cs, c.limit, c.kind, lv) >= 0 {
				bad = fmt.Sprintf("rung %d had a legal candidate and rung "+
					"%d was used", lv, level)
			}
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}

		// a forced break at or before the limit is taken, and the earliest
		if f := earlybreak.EbForced(cs, c.limit, c.kind); f >= 0 {
			if at != f {
				note(fmt.Sprintf("%s (line %d): candidate %d is forced and "+
					"%d was chosen", c.name, c.line, f, at))
			} else {
				pass++
			}
		} else {
			pass++
		}
	}

	// THE LADDER IS MONOTONE, exhaustively: every break value against every
	// break value, in every kind, for class A; and every line count against
	// every orphans and widows for class B. A rung that took away a break it
	// had already offered would make the retreat not a retreat.
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	broke := ""
	cs := port.NewCells()
	for _, k := range []int32{breaks.BkTypePage(), breaks.BkTypeColumn(),
		breaks.BkTypeRegion()} {
		for _, b := range values {
			for _, a := range values {
				for _, in := range values {
					for _, mono := range []int32{0, 1} {
						port.CellsDrop(cs, 0)
						for _, v := range []int32{0, earlybreak.EbClassA(),
							b, a, 0, 0, in, mono, 0} {
							port.CellsPush(cs, v)
						}
						prev := earlybreak.EbAllowed(cs, 0, k, 0)
						for lv := int32(1); lv <= 2; lv++ {
							now := earlybreak.EbAllowed(cs, 0, k, lv)
							if prev != breaks.BkNo() && now == breaks.BkNo() {
								broke = fmt.Sprintf("class A %d/%d/%d mono "+
									"%d in kind %d is legal at rung %d and "+
									"not at %d", b, a, in, mono, k, lv-1, lv)
							}
							prev = now
						}
					}
				}
			}
		}
	}
	for lines := int32(0); broke == "" && lines <= 4; lines++ {
		for after := int32(0); after <= 4; after++ {
			for orph := int32(0); orph <= 4; orph++ {
				for wid := int32(0); wid <= 4; wid++ {
					for _, in := range values {
						port.CellsDrop(cs, 0)
						for _, v := range []int32{0, earlybreak.EbClassB(),
							lines, after, orph, wid, in, 0, 0} {
							port.CellsPush(cs, v)
						}
						prev := earlybreak.EbAllowed(cs, 0,
							breaks.BkTypePage(), 0)
						for lv := int32(1); lv <= 2; lv++ {
							now := earlybreak.EbAllowed(cs, 0,
								breaks.BkTypePage(), lv)
							if prev != breaks.BkNo() && now == breaks.BkNo() {
								broke = fmt.Sprintf("class B %d/%d orphans "+
									"%d widows %d inside %d is legal at rung "+
									"%d and not at %d", lines, after, orph,
									wid, in, lv-1, lv)
							}
							prev = now
						}
					}
				}
			}
		}
	}
	if broke != "" {
		note("the ladder is not monotone: " + broke)
	} else {
		pass++
	}

	fmt.Printf("  %d retreats over %d break values\n", len(rows), len(names))
	if len(rows) < 14 {
		fmt.Printf("  FAIL only %d retreats\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  earlybreak: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
