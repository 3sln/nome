// Does nome resolve flexible lengths the way css-flexbox-1 §9.7 says?
//
// The corpus records the size each item ends up with, worked out from the
// algorithm by hand. A second implementation here re-runs §9.7 from its own
// reading. And four invariants hold whatever the line is:
//
//   - every item ends within its own min and max, and never below zero;
//   - if the line is growing, no item ends smaller than its flex base size;
//     if it is shrinking, none ends larger — flexing has a direction;
//   - an item with a zero flex factor ends at its hypothetical main size,
//     whatever the free space is;
//   - the loop freezes every item, which is what says it terminated rather
//     than gave up.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/flexline"
	"nome/port"
)

type item struct {
	base, hyp, grow, shrink, min, max, extra int32
}

type caseRow struct {
	name  string
	line  int
	inner int32
	items []item
	want  []int32
	told  bool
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
		switch fs[0] {
		case "inner":
			v, err := num(1)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows = append(rows, caseRow{name: name, line: n, inner: v})
		case "item":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an item with no container", path, n)
			}
			if len(fs) != 8 {
				return nil, fmt.Errorf("%s:%d: item wants seven numbers", path, n)
			}
			var v [7]int32
			for k := 0; k < 7; k++ {
				v[k], err = num(k + 1)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
			}
			r := &rows[len(rows)-1]
			r.items = append(r.items, item{v[0], v[1], v[2], v[3], v[4], v[5], v[6]})
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no container", path, n)
			}
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				v, err := num(k)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.want = append(r.want, v)
			}
			r.told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not inner, item or ->", path,
				n, fs[0])
		}
	}
	return rows, sc.Err()
}

// --- §9.7 written a second time

func resolve(items []item, inner int32) []int32 {
	n := len(items)
	sum := int32(0)
	for _, it := range items {
		sum += it.hyp + it.extra
	}
	growing := sum < inner
	target := make([]int32, n)
	frozen := make([]bool, n)
	factor := func(i int) int32 {
		if growing {
			return items[i].grow
		}
		return items[i].shrink
	}
	for i, it := range items {
		target[i] = it.base
		if factor(i) == 0 || (growing && it.base > it.hyp) ||
			(!growing && it.base < it.hyp) {
			target[i], frozen[i] = it.hyp, true
		}
	}
	free := func() int32 {
		s := int32(0)
		for i, it := range items {
			if frozen[i] {
				s += target[i] + it.extra
			} else {
				s += it.base + it.extra
			}
		}
		return inner - s
	}
	abs := func(v int32) int32 {
		if v < 0 {
			return -v
		}
		return v
	}
	initial := free()
	for {
		unfrozen, factors := 0, int32(0)
		for i := range items {
			if !frozen[i] {
				unfrozen++
				factors += factor(i)
			}
		}
		if unfrozen == 0 {
			break
		}
		remaining := free()
		if factors < 1000 {
			scaled := initial * factors / 1000
			if abs(scaled) < abs(remaining) {
				remaining = scaled
			}
		}
		if remaining != 0 {
			if growing {
				for i := range items {
					if !frozen[i] && factors > 0 {
						target[i] = items[i].base + remaining*items[i].grow/factors
					}
				}
			} else {
				scaledTotal := int32(0)
				for i := range items {
					if !frozen[i] {
						scaledTotal += items[i].shrink * items[i].base
					}
				}
				for i := range items {
					if !frozen[i] && scaledTotal > 0 {
						mine := items[i].shrink * items[i].base
						target[i] = items[i].base - abs(remaining)*mine/scaledTotal
					}
				}
			}
		}
		total := int32(0)
		viol := make([]int32, n)
		for i := range items {
			if frozen[i] {
				continue
			}
			was := target[i]
			now := was
			if now < 0 {
				now = 0
			}
			if items[i].min >= 0 && now < items[i].min {
				now = items[i].min
			}
			if items[i].max >= 0 && now > items[i].max {
				now = items[i].max
			}
			target[i] = now
			viol[i] = now - was
			total += now - was
		}
		for i := range items {
			if frozen[i] {
				continue
			}
			if total == 0 || (total > 0 && viol[i] > 0) || (total < 0 && viol[i] < 0) {
				frozen[i] = true
			}
		}
	}
	return target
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

	rows, err := readCases(filepath.Join(repo, "test", "flex", "runs.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	cells, target := port.NewCells(), port.NewCells()
	frozen, viol := port.NewCells(), port.NewCells()
	for _, row := range rows {
		port.CellsDrop(cells, 0)
		for _, it := range row.items {
			for _, v := range []int32{it.base, it.hyp, it.grow, it.shrink,
				it.min, it.max, it.extra} {
				port.CellsPush(cells, v)
			}
		}
		flexline.FxResolve(cells, row.inner, target, frozen, viol)
		var got []int32
		for i := int32(0); i < port.CellsLen(target); i++ {
			got = append(got, port.CellsAt(target, i))
		}

		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %v`", row.name, row.line, got))
		} else {
			if fmt.Sprint(got) != fmt.Sprint(row.want) {
				note(fmt.Sprintf("%s (line %d): %v, the corpus says %v",
					row.name, row.line, got, row.want))
				continue
			}
			pass++
		}

		want := resolve(row.items, row.inner)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			note(fmt.Sprintf("%s (line %d): %v, the harness says %v",
				row.name, row.line, got, want))
			continue
		}
		pass++

		growing := flexline.FxGrowing(cells, row.inner) == 1
		bad := false
		for i, it := range row.items {
			v := got[i]
			if v < 0 || (it.min >= 0 && v < it.min) || (it.max >= 0 && v > it.max) {
				note(fmt.Sprintf("%s (line %d): item %d is %d, outside [%d,%d]",
					row.name, row.line, i, v, it.min, it.max))
				bad = true
				break
			}
			// flexing has a direction
			factor := it.grow
			if !growing {
				factor = it.shrink
			}
			if factor > 0 && it.base == it.hyp {
				if growing && v < it.base && (it.max < 0 || it.max >= it.base) {
					note(fmt.Sprintf("%s (line %d): item %d shrank on a "+
						"growing line", row.name, row.line, i))
					bad = true
					break
				}
				if !growing && v > it.base && (it.min < 0 || it.min <= it.base) {
					note(fmt.Sprintf("%s (line %d): item %d grew on a "+
						"shrinking line", row.name, row.line, i))
					bad = true
					break
				}
			}
			// a zero factor does not move
			if factor == 0 && v != it.hyp {
				note(fmt.Sprintf("%s (line %d): item %d has no factor and "+
					"is %d, not %d", row.name, row.line, i, v, it.hyp))
				bad = true
				break
			}
			// and the loop froze everything
			if port.CellsAt(frozen, int32(i)) != 1 {
				note(fmt.Sprintf("%s (line %d): item %d was never frozen",
					row.name, row.line, i))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++
	}

	// ------------------------------------------------- collecting into lines
	//
	// 9.3 step 5, which comes before everything above. The fill is
	// `nome.fragmentainer`'s and the specification is what joins them -- its
	// parenthesis points at 10 for the forced breaks -- so what this checks
	// is the two things flex adds: `nowrap` takes everything, and the
	// comparison is `would not fit` rather than `would fill`.
	collected, err := readLines(filepath.Join(repo, "test", "flex",
		"lines.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	for _, c := range collected {
		cells, out := port.NewCells(), port.NewCells()
		for _, it := range c.items {
			port.CellsPush(cells, it.size)
			port.CellsPush(cells, it.brk)
		}
		n := flexline.FxCollect(cells, c.single, c.room, out)
		var got []string
		for i := int32(0); i < n; i++ {
			got = append(got, fmt.Sprintf("%d/%d/%d",
				port.CellsAt(out, i*3), port.CellsAt(out, i*3+1),
				port.CellsAt(out, i*3+2)))
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") {
			note(fmt.Sprintf("%s (line %d): %s, the corpus says %s", c.name,
				c.line, strings.Join(got, " "), strings.Join(c.want, " ")))
			continue
		}

		// EVERY ITEM ON EXACTLY ONE LINE, and every line with something on
		// it unless there is nothing at all
		at, bad := int32(0), ""
		for i := int32(0); i < n; i++ {
			if port.CellsAt(out, i*3) != at {
				bad = fmt.Sprintf("line %d starts at %d and %d items are "+
					"done", i, port.CellsAt(out, i*3), at)
				break
			}
			count := port.CellsAt(out, i*3+1)
			if count == 0 && len(c.items) > 0 {
				bad = fmt.Sprintf("line %d is empty", i)
				break
			}
			var span int32
			for k := int32(0); k < count; k++ {
				span += c.items[at+k].size
			}
			if span != port.CellsAt(out, i*3+2) {
				bad = fmt.Sprintf("line %d says %d and its items come to %d",
					i, port.CellsAt(out, i*3+2), span)
				break
			}
			at += count
		}
		if bad == "" && at != int32(len(c.items)) {
			bad = fmt.Sprintf("%d items of %d collected", at, len(c.items))
		}
		// AND `nowrap` IS ALWAYS ONE LINE
		if bad == "" && c.single == flexline.FxSingleLine() && n != 1 {
			bad = fmt.Sprintf("a single-line container came out %d lines", n)
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}
	}

	fmt.Printf("  %d flex lines, %d containers collected\n", len(rows),
		len(collected))
	if len(collected) < 8 {
		fmt.Printf("  FAIL only %d containers\n", len(collected))
		fail++
	}
	if len(rows) < 10 {
		fmt.Printf("  FAIL only %d lines\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  flexline: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

type collectItem struct{ size, brk int32 }

type collectRow struct {
	name   string
	line   int
	single int32
	room   int32
	items  []collectItem
	want   []string
}

func readLines(path string) ([]collectRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []collectRow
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
		case "collect":
			var single int32
			switch fs[1] {
			case "single":
				single = flexline.FxSingleLine()
			case "wrap":
				single = flexline.FxMultiLine()
			default:
				return nil, fail(fs[1] + " is not single or wrap")
			}
			room, err := strconv.Atoi(fs[2])
			if err != nil {
				return nil, fail(err.Error())
			}
			out = append(out, collectRow{name: name, line: n, single: single,
				room: int32(room)})
		case "it":
			v, err := strconv.Atoi(fs[1])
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
			r := &out[len(out)-1]
			r.items = append(r.items, collectItem{int32(v), b})
		case "->":
			r := &out[len(out)-1]
			r.want = append(r.want, fs[1:]...)
		default:
			return nil, fail(fs[0] + " is not collect, it or ->")
		}
	}
	return out, sc.Err()
}
