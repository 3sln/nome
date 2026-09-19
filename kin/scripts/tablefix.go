// Does `table-layout: fixed` put the columns where CSS 2.1 17.5.2.1 says?
//
// THE ALGORITHM IS NAMED FOR WHAT IT REFUSES TO LOOK AT. `The horizontal
// layout of the table does not depend on the contents of the cells; it only
// depends on the table's width, the width of the columns, and borders or
// cell spacing.` So the inputs here are exactly those four things, and a
// cell in a later row is not an input at all -- which is why this harness
// cannot pass one, and why a renderer can start drawing after one row.
//
// Three things ride along with the corpus:
//
//   - A SECOND IMPLEMENTATION, which divides by cumulative boundaries rather
//     than by an equal share with the remainder at the front. The two agree
//     EXACTLY on the table and on the sum of the columns, and column by
//     column to within the number of columns -- because a remainder of up
//     to one less than the number of columns goes to the front in one and is
//     spread over the back in the other, and a table divided twice can do
//     that twice. WHICH COLUMNS ARE FIXED, WHICH ARE AUTOMATIC AND HOW MUCH
//     ROOM IS LEFT is what the specification decides and what the two must
//     agree on; where the remainder lands it does not decide, and the slack
//     in this check is exactly that freedom and no more.
//   - THE WIDTHS AND THE SPACING SUM TO THE TABLE, always; a table is the
//     sum of its parts and nothing is rounded away.
//   - AND MORE ROOM NEVER MAKES A COLUMN NARROWER, which is the property
//     that makes the answer usable while a table is still arriving.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/port"
	"nome/tablefix"
)

const auto = -1

type cell struct{ from, span, width int32 }

type caseRow struct {
	name         string
	line         int
	avail        int32
	spacing      int32
	cols         []int32
	cells        []cell
	want         []int32
	width        int32
	told, sized  bool
}

func width(s string) (int32, error) {
	if s == "auto" {
		return auto, nil
	}
	v, err := strconv.Atoi(s)
	return int32(v), err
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
		num := func(k int) (int32, error) {
			v, err := strconv.Atoi(fs[k])
			return int32(v), err
		}
		fail := func(err error) error {
			return fmt.Errorf("%s:%d: %v", path, n, err)
		}
		switch fs[0] {
		case "avail":
			a, err := num(1)
			if err != nil {
				return nil, fail(err)
			}
			sp, err := num(2)
			if err != nil {
				return nil, fail(err)
			}
			rows = append(rows, caseRow{name: name, line: n, avail: a,
				spacing: sp})
		case "col":
			w, err := width(fs[1])
			if err != nil {
				return nil, fail(err)
			}
			r := &rows[len(rows)-1]
			r.cols = append(r.cols, w)
		case "cell":
			from, err := num(1)
			if err != nil {
				return nil, fail(err)
			}
			span, err := num(2)
			if err != nil {
				return nil, fail(err)
			}
			w, err := width(fs[3])
			if err != nil {
				return nil, fail(err)
			}
			r := &rows[len(rows)-1]
			r.cells = append(r.cells, cell{from, span, w})
		case "->":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				v, err := num(k)
				if err != nil {
					return nil, fail(err)
				}
				r.want = append(r.want, v)
			}
			r.told = true
		case "width":
			v, err := num(1)
			if err != nil {
				return nil, fail(err)
			}
			r := &rows[len(rows)-1]
			r.width, r.sized = v, true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not avail, col, cell, -> or "+
				"width", path, n, fs[0])
		}
	}
	return rows, sc.Err()
}

// A SECOND IMPLEMENTATION. Same three sources in the same order, but every
// division is by cumulative boundaries -- the t-th of k shares of `total`
// runs from floor(t*total/k) to floor((t+1)*total/k) -- so the remainder is
// spread over the last of them instead of handed to the first. Nothing else
// differs, which is the point: if the two disagree by more than that, one of
// them has the algorithm wrong and not merely the rounding.
func bound(total, k, t int32) int32 {
	if k == 0 {
		return 0
	}
	lo := t * total / k
	hi := (t + 1) * total / k
	return hi - lo
}

func second(row caseRow) ([]int32, int32) {
	n := int32(len(row.cols))
	gaps := row.spacing * (n + 1)
	room := row.avail - gaps
	out := append([]int32(nil), row.cols...)

	for _, c := range row.cells {
		if c.width == auto {
			continue
		}
		var free, covered, taken int32
		for k := int32(0); k < c.span; k++ {
			if c.from+k >= n {
				continue
			}
			covered++
			if out[c.from+k] == auto {
				free++
			} else {
				taken += out[c.from+k]
			}
		}
		if free == 0 {
			continue
		}
		share := c.width - row.spacing*(covered-1) - taken
		if share < 0 {
			share = 0
		}
		t := int32(0)
		for k := int32(0); k < c.span; k++ {
			if c.from+k < n && out[c.from+k] == auto {
				out[c.from+k] = bound(share, free, t)
				t++
			}
		}
	}

	var fixed, autos int32
	for _, w := range out {
		if w == auto {
			autos++
		} else {
			fixed += w
		}
	}
	if autos > 0 {
		left := room - fixed
		if left < 0 {
			left = 0
		}
		t := int32(0)
		for i := range out {
			if out[i] == auto {
				out[i] = bound(left, autos, t)
				t++
			}
		}
	}

	sum := int32(0)
	for _, w := range out {
		sum += w
	}
	if slack := room - sum; slack > 0 && n > 0 {
		for i := range out {
			out[i] += bound(slack, n, int32(i))
		}
		sum = room
	}
	return out, sum + gaps
}

func layout(row caseRow, avail int32) ([]int32, int32) {
	cols, cells, out := port.NewCells(), port.NewCells(), port.NewCells()
	for _, w := range row.cols {
		port.CellsPush(cols, w)
	}
	for _, c := range row.cells {
		port.CellsPush(cells, c.from)
		port.CellsPush(cells, c.span)
		port.CellsPush(cells, c.width)
	}
	w := tablefix.TfLayout(cols, cells, avail, row.spacing, out)
	var got []int32
	for i := int32(0); i < port.CellsLen(out); i++ {
		got = append(got, port.CellsAt(out, i))
	}
	return got, w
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

	rows, err := readCases(filepath.Join(repo, "test", "tables", "fixed.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, row := range rows {
		got, w := layout(row, row.avail)

		if !row.told || !row.sized {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %v` and `width %d`", row.name, row.line, got, w))
		} else if fmt.Sprint(got) != fmt.Sprint(row.want) {
			note(fmt.Sprintf("%s (line %d): %v, the corpus says %v", row.name,
				row.line, got, row.want))
		} else if w != row.width {
			note(fmt.Sprintf("%s (line %d): the table is %d wide, the corpus "+
				"says %d", row.name, row.line, w, row.width))
		} else {
			pass++
		}

		// the widths and the spacing sum to the table
		sum := row.spacing * int32(len(row.cols)+1)
		neg := false
		for _, c := range got {
			sum += c
			if c < 0 {
				neg = true
			}
		}
		if neg {
			note(fmt.Sprintf("%s (line %d): a column is negative: %v",
				row.name, row.line, got))
		} else if sum != w {
			note(fmt.Sprintf("%s (line %d): the columns and spacing come to "+
				"%d and the table is %d", row.name, row.line, sum, w))
		} else {
			pass++
		}

		// the second implementation
		want, ww := second(row)
		if ww != w {
			note(fmt.Sprintf("%s (line %d): the table is %d and the second "+
				"implementation says %d", row.name, row.line, w, ww))
		} else {
			slack := int32(len(row.cols))
			off, mine, theirs := -1, int32(0), int32(0)
			for i := range got {
				if d := got[i] - want[i]; d < -slack || d > slack {
					off = i
				}
				mine += got[i]
				theirs += want[i]
			}
			if mine != theirs {
				note(fmt.Sprintf("%s (line %d): the columns come to %d and "+
					"the second implementation makes them %d", row.name,
					row.line, mine, theirs))
			} else if off >= 0 {
				note(fmt.Sprintf("%s (line %d): column %d is %d and the "+
					"second implementation says %d -- further apart than a "+
					"remainder can put them", row.name, row.line, off,
					got[off], want[off]))
			} else {
				pass++
			}
		}

		// more room never makes a column narrower
		wider, _ := layout(row, row.avail+100)
		shrank := -1
		for i := range got {
			if wider[i] < got[i] {
				shrank = i
			}
		}
		if shrank >= 0 {
			note(fmt.Sprintf("%s (line %d): 100 more room and column %d went "+
				"from %d to %d", row.name, row.line, shrank, got[shrank],
				wider[shrank]))
		} else {
			pass++
		}
	}

	fmt.Printf("  %d tables laid out\n", len(rows))
	if len(rows) < 12 {
		fmt.Printf("  FAIL only %d tables\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  tablefix: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
