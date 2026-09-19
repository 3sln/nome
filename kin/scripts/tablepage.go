// A table broken across pages, with its header and footer on every piece.
//
// CSS 2.1 says only that a print user agent MAY repeat them, twice, and
// gives no algorithm -- so what this gate checks is the module's own
// decisions, written down as numbers in the corpus, and the properties that
// any answer would have to have whatever the decisions were:
//
//   - EVERY ROW APPEARS EXACTLY ONCE AND IN ORDER. The fragments partition
//     the table; nothing is dropped and nothing is drawn twice.
//   - EVERY FRAGMENT TAKES A ROW, unless the table has none. A fragment with
//     no rows makes no progress, and the loop that produced it would not
//     end.
//   - A FRAGMENT OVERFLOWS ITS PAGE ONLY WHERE IT HOLDS EXACTLY ONE ROW,
//     which is the one place the module answers something a page cannot
//     hold, and it answers it because the alternative is not answering.
//   - THE HEADER AND FOOTER ARE ON EVERY FRAGMENT: the fragment heights come
//     to the rows plus one frame per fragment, so the cost of repeating is
//     visible in the total rather than hidden in the pagination.
//   - A FORCED BREAK NEVER FALLS INSIDE A FRAGMENT.
//   - AND MORE ROOM NEVER MAKES MORE PAGES.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/port"
	"nome/tablepage"
)

type row struct{ height, brk int32 }

type frag struct{ start, rows, height int32 }

type caseRow struct {
	name                          string
	line                          int
	header, footer, first, next   int32
	rows                          []row
	want                          []frag
	told                          bool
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
		num := func(k int) (int32, error) {
			v, err := strconv.Atoi(fs[k])
			return int32(v), err
		}
		switch fs[0] {
		case "page":
			var v [4]int32
			for k := 0; k < 4; k++ {
				var err error
				if v[k], err = num(k + 1); err != nil {
					return nil, fail(err.Error())
				}
			}
			rows = append(rows, caseRow{name: name, line: n, header: v[0],
				footer: v[1], first: v[2], next: v[3]})
		case "row":
			h, err := num(1)
			if err != nil {
				return nil, fail(err.Error())
			}
			b := int32(0)
			if len(fs) > 2 {
				if fs[2] != "break" {
					return nil, fail(fs[2] + " is not `break`")
				}
				b = 1
			}
			r := &rows[len(rows)-1]
			r.rows = append(r.rows, row{h, b})
		case "->":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				parts := strings.Split(fs[k], "/")
				if len(parts) != 3 {
					return nil, fail(fs[k] + " is not start/rows/height")
				}
				var v [3]int32
				for j, p := range parts {
					x, err := strconv.Atoi(p)
					if err != nil {
						return nil, fail(err.Error())
					}
					v[j] = int32(x)
				}
				r.want = append(r.want, frag{v[0], v[1], v[2]})
			}
			r.told = true
		default:
			return nil, fail(fs[0] + " is not page, row or ->")
		}
	}
	return rows, sc.Err()
}

// A SECOND IMPLEMENTATION, by accumulation rather than by measuring ahead:
// it walks the rows one at a time and closes the fragment when the next row
// will not go in, where the module asks `how many fit` and then takes them.
func second(c caseRow, first, next int32) []frag {
	frame := c.header + c.footer
	if len(c.rows) == 0 {
		return []frag{{0, 0, frame}}
	}
	var out []frag
	start, used := int32(0), int32(0)
	room := first - frame
	for i, r := range c.rows {
		atStart := int32(i) == start
		forced := r.brk == 1 && !atStart
		if !atStart && (forced || used+r.height > room) {
			out = append(out, frag{start, int32(i) - start, frame + used})
			start, used = int32(i), 0
			room = next - frame
		}
		used += r.height
	}
	out = append(out, frag{start, int32(len(c.rows)) - start, frame + used})
	return out
}

func lay(c caseRow, first, next int32) []frag {
	rows, out := port.NewCells(), port.NewCells()
	for _, r := range c.rows {
		port.CellsPush(rows, r.height)
		port.CellsPush(rows, r.brk)
	}
	n := tablepage.TpFragments(rows, c.header, c.footer, first, next, out)
	var fs []frag
	for i := int32(0); i < n; i++ {
		fs = append(fs, frag{tablepage.TpStart(out, i),
			tablepage.TpRows(out, i), tablepage.TpHeight(out, i)})
	}
	return fs
}

func show(fs []frag) string {
	var b []string
	for _, f := range fs {
		b = append(b, fmt.Sprintf("%d/%d/%d", f.start, f.rows, f.height))
	}
	return strings.Join(b, " ")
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

	rows, err := readCases(filepath.Join(repo, "test", "tables", "pages.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, c := range rows {
		got := lay(c, c.first, c.next)

		if !c.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %s`", c.name, c.line, show(got)))
		} else if show(got) != show(c.want) {
			note(fmt.Sprintf("%s (line %d): %s, the corpus says %s", c.name,
				c.line, show(got), show(c.want)))
		} else {
			pass++
		}

		// the fragments partition the rows, in order
		at, bad := int32(0), ""
		for _, f := range got {
			if f.start != at {
				bad = fmt.Sprintf("fragment starts at %d, %d rows are done",
					f.start, at)
				break
			}
			at += f.rows
		}
		if bad == "" && at != int32(len(c.rows)) {
			bad = fmt.Sprintf("%d rows placed of %d", at, len(c.rows))
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}

		// every fragment takes a row, and a fragment overflows only where it
		// holds exactly one
		empty, over := -1, -1
		for i, f := range got {
			room := c.next
			if i == 0 {
				room = c.first
			}
			if f.rows == 0 && len(c.rows) > 0 {
				empty = i
			}
			if f.height > room && f.rows != 1 {
				over = i
			}
		}
		if empty >= 0 {
			note(fmt.Sprintf("%s (line %d): fragment %d takes no rows",
				c.name, c.line, empty))
		} else if over >= 0 {
			note(fmt.Sprintf("%s (line %d): fragment %d is %d tall with %d "+
				"rows in it", c.name, c.line, over, got[over].height,
				got[over].rows))
		} else {
			pass++
		}

		// the header and footer are on every fragment
		var total, rowsum int32
		for _, f := range got {
			total += f.height
		}
		for _, r := range c.rows {
			rowsum += r.height
		}
		frame := (c.header + c.footer) * int32(len(got))
		if total != rowsum+frame {
			note(fmt.Sprintf("%s (line %d): the fragments come to %d and the "+
				"rows plus %d frames come to %d", c.name, c.line, total,
				len(got), rowsum+frame))
		} else {
			pass++
		}

		// a forced break never falls inside a fragment
		inside := -1
		for _, f := range got {
			for k := int32(1); k < f.rows; k++ {
				if c.rows[f.start+k].brk == 1 {
					inside = int(f.start + k)
				}
			}
		}
		if inside >= 0 {
			note(fmt.Sprintf("%s (line %d): row %d forces a break and is "+
				"inside a fragment", c.name, c.line, inside))
		} else {
			pass++
		}

		// the second implementation
		if w := second(c, c.first, c.next); show(got) != show(w) {
			note(fmt.Sprintf("%s (line %d): %s and the second "+
				"implementation says %s", c.name, c.line, show(got), show(w)))
		} else {
			pass++
		}

		// more room never makes more pages
		if wider := lay(c, c.first+50, c.next+50); len(wider) > len(got) {
			note(fmt.Sprintf("%s (line %d): 50 more room on every page and "+
				"%d fragments became %d", c.name, c.line, len(got),
				len(wider)))
		} else {
			pass++
		}

		// only the first fragment carries the header the document wrote
		if tablepage.TpRepeated(0) != 0 || tablepage.TpRepeated(1) != 1 {
			note(fmt.Sprintf("%s (line %d): fragment 0 says repeated=%d and "+
				"fragment 1 says %d", c.name, c.line,
				tablepage.TpRepeated(0), tablepage.TpRepeated(1)))
		} else {
			pass++
		}
	}

	fmt.Printf("  %d tables paginated\n", len(rows))
	if len(rows) < 12 {
		fmt.Printf("  FAIL only %d tables\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  tablepage: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
