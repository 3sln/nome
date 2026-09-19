// Does automatic table layout decide what CSS 2.1 17.5.2.2 declines to?
//
// THE SECTION DISCLAIMS ITSELF THREE TIMES -- it reflects the behaviour of
// popular user agents, user agents need not implement it, and the remainder
// is non-normative -- so this gate is not checking a reading of the prose.
// It is checking the decisions the module made where the prose stopped, and
// the corpus is where those decisions are written down as numbers.
//
// What rides along with it:
//
//   - A SECOND IMPLEMENTATION, which shares out the extra by cumulative
//     boundaries where the module shares it by a truncated proportion. The
//     two agree exactly on MIN, MAX, the used width and the sum of the
//     columns, and column by column to within the number of columns, which
//     is the rounding freedom and nothing else.
//   - NO COLUMN IS EVER BELOW ITS OWN MINIMUM, which is the property that
//     makes a minimum mean anything: the table may overflow, and what it
//     may not do is overflow by squeezing a column below its content.
//   - THE COLUMNS AND THE SPACING COME TO THE TABLE, exactly.
//   - AND A WIDER CONTAINING BLOCK NEVER MAKES A COLUMN NARROWER.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/port"
	"nome/tableauto"
)

const auto = -1

type cell struct{ from, span, mcw, maxw, width int32 }

type caseRow struct {
	name                   string
	line                   int
	spacing, want          int32
	capmin, cb             int32
	cols                   []int32
	cells                  []cell
	got                    []int32
	min, max, width        int32
	toldCols               bool
	toldMin, toldMax       bool
	toldWidth              bool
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
		fail := func(err error) error {
			return fmt.Errorf("%s:%d: %v", path, n, err)
		}
		num := func(k int) (int32, error) {
			v, err := strconv.Atoi(fs[k])
			return int32(v), err
		}
		switch fs[0] {
		case "table":
			var v [4]int32
			for k := 0; k < 4; k++ {
				var err error
				if k == 1 {
					v[k], err = width(fs[k+1])
				} else {
					v[k], err = num(k + 1)
				}
				if err != nil {
					return nil, fail(err)
				}
			}
			rows = append(rows, caseRow{name: name, line: n, spacing: v[0],
				want: v[1], capmin: v[2], cb: v[3]})
		case "col":
			w, err := width(fs[1])
			if err != nil {
				return nil, fail(err)
			}
			r := &rows[len(rows)-1]
			r.cols = append(r.cols, w)
		case "cell":
			var c cell
			var err error
			if c.from, err = num(1); err != nil {
				return nil, fail(err)
			}
			if c.span, err = num(2); err != nil {
				return nil, fail(err)
			}
			if c.mcw, err = num(3); err != nil {
				return nil, fail(err)
			}
			if c.maxw, err = num(4); err != nil {
				return nil, fail(err)
			}
			if c.width, err = width(fs[5]); err != nil {
				return nil, fail(err)
			}
			r := &rows[len(rows)-1]
			r.cells = append(r.cells, c)
		case "->":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				v, err := num(k)
				if err != nil {
					return nil, fail(err)
				}
				r.got = append(r.got, v)
			}
			r.toldCols = true
		case "min", "max", "width":
			v, err := num(1)
			if err != nil {
				return nil, fail(err)
			}
			r := &rows[len(rows)-1]
			switch fs[0] {
			case "min":
				r.min, r.toldMin = v, true
			case "max":
				r.max, r.toldMax = v, true
			default:
				r.width, r.toldWidth = v, true
			}
		default:
			return nil, fmt.Errorf("%s:%d: %q is not table, col, cell, ->, "+
				"min, max or width", path, n, fs[0])
		}
	}
	return rows, sc.Err()
}

// A SECOND IMPLEMENTATION. The same decisions -- a column element's width is
// a floor under both, a spanning cell is a floor under the sum of what it
// crosses and widens them equally, the used width is shrink-to-fit floored
// at MIN and CAPMIN, and the extra is shared in proportion to what each
// column still wants -- by a different route: every division here is by
// cumulative boundaries, so the remainder is spread over the back instead of
// handed to the front.
func bound(total, k, t int32) int32 {
	if k == 0 {
		return 0
	}
	return (t+1)*total/k - t*total/k
}

func second(row caseRow) (mins, maxs, out []int32, min, max, used int32) {
	n := int32(len(row.cols))
	gaps := row.spacing * (n + 1)
	mins = make([]int32, n)
	maxs = make([]int32, n)
	for i, w := range row.cols {
		if w != auto {
			mins[i], maxs[i] = w, w
		}
	}
	cellMin := func(c cell) int32 {
		if c.width != auto && c.width > c.mcw {
			return c.width
		}
		return c.mcw
	}
	cellMax := func(c cell) int32 {
		if lo := cellMin(c); c.maxw < lo {
			return lo
		}
		return c.maxw
	}
	for _, c := range row.cells {
		if c.span > 1 || c.from < 0 || c.from >= n {
			continue
		}
		if lo := cellMin(c); lo > mins[c.from] {
			mins[c.from] = lo
		}
		if hi := cellMax(c); hi > maxs[c.from] {
			maxs[c.from] = hi
		}
	}
	for i := range maxs {
		if maxs[i] < mins[i] {
			maxs[i] = mins[i]
		}
	}
	for _, c := range row.cells {
		if c.span <= 1 || c.from < 0 {
			continue
		}
		var covered, havelo, havehi int32
		for k := int32(0); k < c.span; k++ {
			if c.from+k < n {
				covered++
				havelo += mins[c.from+k]
				havehi += maxs[c.from+k]
			}
		}
		inner := row.spacing * (covered - 1)
		spread := func(a []int32, amount int32) {
			t := int32(0)
			for k := int32(0); k < c.span; k++ {
				if c.from+k < n {
					a[c.from+k] += bound(amount, covered, t)
					t++
				}
			}
		}
		if lo := cellMin(c) - inner; lo > havelo {
			spread(mins, lo-havelo)
		}
		if hi := cellMax(c) - inner; hi > havehi {
			spread(maxs, hi-havehi)
		}
	}
	for i := range maxs {
		if maxs[i] < mins[i] {
			maxs[i] = mins[i]
		}
	}

	var floorsum, ceilsum int32
	for i := range mins {
		floorsum += mins[i]
		ceilsum += maxs[i]
	}
	min, max = floorsum+gaps, ceilsum+gaps
	if row.want != auto {
		used = row.want
	} else if used = max; used > row.cb {
		used = row.cb
	}
	if used < row.capmin {
		used = row.capmin
	}
	if used < min {
		used = min
	}

	out = append([]int32(nil), mins...)
	extra := used - gaps - floorsum
	wants := ceilsum - floorsum
	if extra <= 0 {
		return
	}
	if extra >= wants {
		copy(out, maxs)
		for i := range out {
			out[i] += bound(extra-wants, n, int32(i))
		}
		return
	}
	// in proportion to what each column still wants, by boundaries over the
	// running total of those wants
	var run int32
	for i := range out {
		gap := maxs[i] - mins[i]
		lo := run * extra / wants
		run += gap
		hi := run * extra / wants
		out[i] = mins[i] + (hi - lo)
	}
	return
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

	rows, err := readCases(filepath.Join(repo, "test", "tables", "auto.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	lay := func(row caseRow, cb int32) (cols, mins, maxs []int32, used int32) {
		cc, xc := port.NewCells(), port.NewCells()
		mn, mx, out := port.NewCells(), port.NewCells(), port.NewCells()
		for _, w := range row.cols {
			port.CellsPush(cc, w)
		}
		for _, c := range row.cells {
			for _, v := range []int32{c.from, c.span, c.mcw, c.maxw, c.width} {
				port.CellsPush(xc, v)
			}
		}
		used = tableauto.TaLayout(cc, xc, row.spacing, row.want, row.capmin,
			cb, mn, mx, out)
		for i := int32(0); i < port.CellsLen(out); i++ {
			cols = append(cols, port.CellsAt(out, i))
			mins = append(mins, port.CellsAt(mn, i))
			maxs = append(maxs, port.CellsAt(mx, i))
		}
		return
	}

	for _, row := range rows {
		got, mins, maxs, used := lay(row, row.cb)
		n := int32(len(row.cols))
		gaps := row.spacing * (n + 1)
		var minSum, maxSum, sum int32
		for i := range mins {
			minSum += mins[i]
			maxSum += maxs[i]
			sum += got[i]
		}
		minSum += gaps
		maxSum += gaps

		if !row.toldCols || !row.toldMin || !row.toldMax || !row.toldWidth {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %v`, `min %d`, `max %d`, `width %d`", row.name, row.line,
				got, minSum, maxSum, used))
		} else if fmt.Sprint(got) != fmt.Sprint(row.got) {
			note(fmt.Sprintf("%s (line %d): %v, the corpus says %v", row.name,
				row.line, got, row.got))
		} else if minSum != row.min || maxSum != row.max {
			note(fmt.Sprintf("%s (line %d): MIN %d MAX %d, the corpus says "+
				"MIN %d MAX %d", row.name, row.line, minSum, maxSum, row.min,
				row.max))
		} else if used != row.width {
			note(fmt.Sprintf("%s (line %d): the table is %d wide, the corpus "+
				"says %d", row.name, row.line, used, row.width))
		} else {
			pass++
		}

		// no column below its own minimum -- and none above its own maximum
		// either, until every column is at its maximum and the leftover has
		// nowhere else to go
		below, above := -1, -1
		for i := range got {
			if got[i] < mins[i] {
				below = i
			}
			if used-gaps < maxSum-gaps && got[i] > maxs[i] {
				above = i
			}
		}
		if below >= 0 {
			note(fmt.Sprintf("%s (line %d): column %d is %d and its minimum "+
				"is %d", row.name, row.line, below, got[below], mins[below]))
		} else if above >= 0 {
			note(fmt.Sprintf("%s (line %d): column %d is %d and its maximum "+
				"is %d, in a table of %d that has not reached MAX %d",
				row.name, row.line, above, got[above], maxs[above], used,
				maxSum))
		} else if sum+gaps != used {
			note(fmt.Sprintf("%s (line %d): the columns and spacing come to "+
				"%d and the table is %d", row.name, row.line, sum+gaps, used))
		} else if used < minSum || used < row.capmin {
			note(fmt.Sprintf("%s (line %d): the table is %d, below MIN %d or "+
				"CAPMIN %d", row.name, row.line, used, minSum, row.capmin))
		} else if row.want != auto && used < row.want {
			note(fmt.Sprintf("%s (line %d): the table is %d and was told %d",
				row.name, row.line, used, row.want))
		} else {
			pass++
		}

		// the second implementation
		wmins, wmaxs, want, wmin, wmax, wused := second(row)
		apart := func(a, b []int32) int {
			for i := range a {
				if d := a[i] - b[i]; d < -n || d > n {
					return i
				}
			}
			return -1
		}
		// the two spread a spanning cell's widening over the columns it
		// crosses the same way they spread everything else -- one at the
		// front, one over the back -- so the minima and maxima are compared
		// with the same rounding freedom as the answer
		if i := apart(mins, wmins); i >= 0 {
			note(fmt.Sprintf("%s (line %d): column %d's minimum is %d and "+
				"the second implementation says %d", row.name, row.line, i,
				mins[i], wmins[i]))
		} else if i := apart(maxs, wmaxs); i >= 0 {
			note(fmt.Sprintf("%s (line %d): column %d's maximum is %d and "+
				"the second implementation says %d", row.name, row.line, i,
				maxs[i], wmaxs[i]))
		} else if wmin != minSum || wmax != maxSum || wused != used {
			note(fmt.Sprintf("%s (line %d): MIN/MAX/width %d/%d/%d and the "+
				"second implementation says %d/%d/%d", row.name, row.line,
				minSum, maxSum, used, wmin, wmax, wused))
		} else {
			off, mine, theirs := -1, int32(0), int32(0)
			for i := range got {
				if d := got[i] - want[i]; d < -n || d > n {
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

		// a wider containing block never makes a column narrower
		wider, _, _, _ := lay(row, row.cb+100)
		shrank := -1
		for i := range got {
			if wider[i] < got[i] {
				shrank = i
			}
		}
		if shrank >= 0 {
			note(fmt.Sprintf("%s (line %d): 100 more containing block and "+
				"column %d went from %d to %d", row.name, row.line, shrank,
				got[shrank], wider[shrank]))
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
	fmt.Printf("  tableauto: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
