// Does nome place a grid item where css-grid-2 §8.5 says?
//
// The corpus records where each item lands, worked out from the algorithm by
// hand. A second implementation here re-runs §8.5. And four invariants hold
// whatever the grid is:
//
//   - no two items overlap;
//   - every item is inside the grid — column 1 or later, and its span fits in
//     the columns the algorithm said the implicit grid has;
//   - an item with a definite position is where it said;
//   - and SPARSE NEVER GOES BACKWARDS: each auto-placed item starts at or
//     after the previous one in row-major order, which is the one property
//     that distinguishes sparse from dense and is not visible in any single
//     placement.
package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/gridplace"
	"nome/port"
)

type item struct{ row, rspan, col, cspan int32 }

type caseRow struct {
	name     string
	line     int
	explicit int32
	dense    bool
	items    []item
	want     []int32
	told     bool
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
		case "grid":
			v, err := num(1)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			if fs[2] != "sparse" && fs[2] != "dense" {
				return nil, fmt.Errorf("%s:%d: %q is not sparse or dense",
					path, n, fs[2])
			}
			rows = append(rows, caseRow{name: name, line: n, explicit: v,
				dense: fs[2] == "dense"})
		case "item":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an item with no grid", path, n)
			}
			if len(fs) != 5 {
				return nil, fmt.Errorf("%s:%d: item wants four numbers", path, n)
			}
			var v [4]int32
			for k := 0; k < 4; k++ {
				v[k], err = num(k + 1)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
			}
			r := &rows[len(rows)-1]
			r.items = append(r.items, item{v[0], v[1], v[2], v[3]})
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no grid", path, n)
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
			return nil, fmt.Errorf("%s:%d: %q is not grid, item or ->", path,
				n, fs[0])
		}
	}
	return rows, sc.Err()
}

// --- §8.5 written a second time

func place(items []item, explicit int32, dense bool) ([]int32, int32) {
	// STEPS 1 AND 2 HAVE NO RIGHT-HAND EDGE. The column count is not decided
	// until step 3, and step 3 counts what step 2 did -- so an item locked to
	// a row that is already full goes past the explicit grid and takes the
	// grid with it.
	edge := int32(0)
	grid := map[int64]bool{}
	key := func(r, c int32) int64 { return int64(r)<<20 | int64(c) }
	fits := func(r, rs, c, cs int32) bool {
		if c < 1 || (edge > 0 && c+cs > edge+1) {
			return false
		}
		for i := int32(0); i < rs; i++ {
			for j := int32(0); j < cs; j++ {
				if grid[key(r+i, c+j)] {
					return false
				}
			}
		}
		return true
	}
	mark := func(r, rs, c, cs int32) {
		for i := int32(0); i < rs; i++ {
			for j := int32(0); j < cs; j++ {
				grid[key(r+i, c+j)] = true
			}
		}
	}
	out := make([]int32, len(items)*2)
	for i, it := range items {
		if it.row != 0 && it.col != 0 {
			out[i*2], out[i*2+1] = it.row, it.col
			mark(it.row, it.rspan, it.col, it.cspan)
		}
	}
	lastRow, lastCol := int32(0), int32(1)
	for i, it := range items {
		if it.row == 0 || it.col != 0 {
			continue
		}
		col := int32(1)
		if !dense && it.row == lastRow {
			col = lastCol
		}
		for !fits(it.row, it.rspan, col, it.cspan) {
			col++
		}
		out[i*2], out[i*2+1] = it.row, col
		mark(it.row, it.rspan, col, it.cspan)
		lastRow, lastCol = it.row, col
	}
	// step 3: NOW the columns are known
	cols := explicit
	for i, it := range items {
		if it.col != 0 {
			if e := it.col + it.cspan - 1; e > cols {
				cols = e
			}
		} else if it.cspan > cols {
			cols = it.cspan
		}
		if p := out[i*2+1]; p != 0 {
			if e := p + it.cspan - 1; e > cols {
				cols = e
			}
		}
	}
	if cols < 1 {
		cols = 1
	}
	edge = cols
	curRow, curCol := int32(1), int32(1)
	for i, it := range items {
		if it.row != 0 {
			continue
		}
		if dense {
			curRow, curCol = 1, 1
		}
		if it.col != 0 {
			if it.col < curCol {
				curRow++
			}
			curCol = it.col
			for !fits(curRow, it.rspan, it.col, it.cspan) {
				curRow++
			}
			out[i*2], out[i*2+1] = curRow, it.col
			mark(curRow, it.rspan, it.col, it.cspan)
			continue
		}
		for !fits(curRow, it.rspan, curCol, it.cspan) {
			curCol++
			if curCol+it.cspan-1 > cols {
				curRow++
				curCol = 1
			}
		}
		out[i*2], out[i*2+1] = curRow, curCol
		mark(curRow, it.rspan, curCol, it.cspan)
	}
	return out, cols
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

	rows, err := readCases(filepath.Join(repo, "test", "grid", "runs.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	cells, out, grid := port.NewCells(), port.NewCells(), port.NewCells()
	for _, row := range rows {
		port.CellsDrop(cells, 0)
		for _, it := range row.items {
			for _, v := range []int32{it.row, it.rspan, it.col, it.cspan} {
				port.CellsPush(cells, v)
			}
		}
		d := int32(0)
		if row.dense {
			d = 1
		}
		cols := gridplace.GpPlace(cells, row.explicit, d, out, grid)
		var got []int32
		for i := int32(0); i < port.CellsLen(out); i++ {
			got = append(got, port.CellsAt(out, i))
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

		want, wantCols := place(row.items, row.explicit, row.dense)
		if fmt.Sprint(got) != fmt.Sprint(want) || cols != wantCols {
			note(fmt.Sprintf("%s (line %d): %v in %d columns, the harness "+
				"says %v in %d", row.name, row.line, got, cols, want, wantCols))
			continue
		}
		pass++

		// nothing overlaps, and everything is inside the grid
		taken := map[int64]int{}
		bad := false
		for i, it := range row.items {
			r, c := got[i*2], got[i*2+1]
			if c < 1 || c+it.cspan-1 > cols || r < 1 {
				note(fmt.Sprintf("%s (line %d): item %d at %d,%d spans past "+
					"a grid of %d columns", row.name, row.line, i, r, c, cols))
				bad = true
				break
			}
			for a := int32(0); a < it.rspan && !bad; a++ {
				for b := int32(0); b < it.cspan; b++ {
					k := int64(r+a)<<20 | int64(c+b)
					if other, seen := taken[k]; seen {
						note(fmt.Sprintf("%s (line %d): items %d and %d both "+
							"cover %d,%d", row.name, row.line, other, i,
							r+a, c+b))
						bad = true
						break
					}
					taken[k] = i
				}
			}
			if bad {
				break
			}
			// an item that said where it goes is where it said
			if it.row != 0 && r != it.row || it.col != 0 && c != it.col {
				note(fmt.Sprintf("%s (line %d): item %d asked for %d,%d and "+
					"got %d,%d", row.name, row.line, i, it.row, it.col, r, c))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++

		// SPARSE NEVER GOES BACKWARDS over the items it auto-places
		if !row.dense {
			prev := int64(-1)
			for i, it := range row.items {
				if it.row != 0 || it.col != 0 {
					continue
				}
				at := int64(got[i*2])<<20 | int64(got[i*2+1])
				if at < prev {
					note(fmt.Sprintf("%s (line %d): item %d went backwards "+
						"in sparse packing", row.name, row.line, i))
					bad = true
					break
				}
				prev = at
			}
			if bad {
				continue
			}
		}
		pass++
	}

	// D1656 (B21 ST28): SEEDED GRIDS AGAINST THE SECOND IMPLEMENTATION, and
	// an occupancy array no bigger than the grid it describes. The array
	// used to be as wide as every item's span end to end (items x items /
	// columns cells); dense packing now starts from the first free cell, not
	// the first cell. Neither may change a placement, so every random grid --
	// definite rows, columns, both, spans up to four, sparse and dense -- must
	// place as `place` does; and a grid of auto-placed items only must keep
	// its array within the columns step 3 found times the rows it filled.
	rng := rand.New(rand.NewSource(1656))
	random := 0
	for g := 0; g < 3000; g++ {
		explicit := int32(rng.Intn(7))
		dense := rng.Intn(2) == 1
		autoOnly := g%3 == 0
		var its []item
		port.CellsDrop(cells, 0)
		for k, n := 0, 1+rng.Intn(60); k < n; k++ {
			it := item{rspan: int32(1 + rng.Intn(3)), cspan: int32(1 + rng.Intn(4))}
			if !autoOnly && rng.Intn(4) == 0 {
				it.row = int32(1 + rng.Intn(8))
			}
			if !autoOnly && rng.Intn(4) == 0 {
				it.col = int32(1 + rng.Intn(8))
			}
			its = append(its, it)
			for _, v := range []int32{it.row, it.rspan, it.col, it.cspan} {
				port.CellsPush(cells, v)
			}
		}
		d := int32(0)
		if dense {
			d = 1
		}
		cols := gridplace.GpPlace(cells, explicit, d, out, grid)
		var got []int32
		for i := int32(0); i < port.CellsLen(out); i++ {
			got = append(got, port.CellsAt(out, i))
		}
		want, wantCols := place(its, explicit, dense)
		if fmt.Sprint(got) != fmt.Sprint(want) || cols != wantCols {
			note(fmt.Sprintf("seeded grid %d (explicit %d, dense %v, %d items): "+
				"%v in %d columns, the harness says %v in %d", g, explicit,
				dense, len(its), got, cols, want, wantCols))
			continue
		}
		if autoOnly {
			rowsUsed := int32(0)
			for i, it := range its {
				if e := got[i*2] + it.rspan - 1; e > rowsUsed {
					rowsUsed = e
				}
			}
			if size := port.CellsLen(grid); size > cols*rowsUsed {
				note(fmt.Sprintf("seeded grid %d: an occupancy array of %d "+
					"cells for %d columns x %d rows", g, size, cols, rowsUsed))
				continue
			}
		}
		pass++
		random++
	}
	fmt.Printf("  %d seeded grids placed as the harness places them\n", random)

	fmt.Printf("  %d grids\n", len(rows))
	if len(rows) < 8 {
		fmt.Printf("  FAIL only %d grids\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  gridplace: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
