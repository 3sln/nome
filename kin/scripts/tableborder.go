// Which border wins where two cells meet, per CSS 2.1 17.6.2.1?
//
// In the collapsing border model there is ONE border at each edge and up to
// six elements with an opinion about it. The four rules that settle it are
// one comparison, so the properties worth asserting are the properties of a
// comparison:
//
//   - IT IS A TOTAL ORDER. The winner beats every other candidate and no
//     other candidate beats the winner -- checked on every case, every pair.
//   - IT DOES NOT DEPEND ON THE ORDER THE CANDIDATES ARRIVE IN, which is
//     what lets a caller gather them in whatever order the box tree hands
//     them over. Every case is re-resolved under its reverse and under a
//     rotation, and the border that wins must be the same border.
//   - HIDDEN ANYWHERE IS NO BORDER, and all-none is no border: two rules
//     that are about the set and not about any pair in it.
//   - AND THE TWO HALVES SUM TO THE WIDTH, for every width from 0 to 64,
//     since a border centred on a grid line that lost a unit would leave the
//     rows below it half a pixel out.
//
// A second implementation resolves by sorting on an explicit key rather than
// by a running best, which is the same order arrived at from the other side.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/port"
	"nome/tableborder"
)

// THE CODES COME FROM THE MODULE AND NOT FROM THIS FILE. A harness that
// repeated the numbering would be checking the numbering against itself, and
// a mutation of a constant would move the module and leave the corpus
// behind, which is exactly what happened on the first pass.
//
// So the two rankings are named here in THE SPECIFICATION'S OWN ORDER, most
// eye-catching first and nearest the cell first, and the gate asserts that
// the module's codes run strictly down them. That is the assertion a swapped
// pair fails, since swapping two constants moves the corpus with them and
// changes no answer.
var styleOrder = []struct {
	name string
	code func() int32
}{
	{"hidden", tableborder.BcHidden},
	{"double", tableborder.BcDouble},
	{"solid", tableborder.BcSolid},
	{"dashed", tableborder.BcDashed},
	{"dotted", tableborder.BcDotted},
	{"ridge", tableborder.BcRidge},
	{"outset", tableborder.BcOutset},
	{"groove", tableborder.BcGroove},
	{"inset", tableborder.BcInset},
	{"none", tableborder.BcNone},
}

var originOrder = []struct {
	name string
	code func() int32
}{
	{"cell", tableborder.BcAtCell},
	{"row", tableborder.BcAtRow},
	{"rowgroup", tableborder.BcAtRowgroup},
	{"column", tableborder.BcAtColumn},
	{"colgroup", tableborder.BcAtColgroup},
	{"table", tableborder.BcAtTable},
}

var styles = map[string]int32{}
var origins = map[string]int32{}

func init() {
	for _, s := range styleOrder {
		styles[s.name] = s.code()
	}
	for _, o := range originOrder {
		origins[o.name] = o.code()
	}
}

type cand struct{ style, width, origin, row, col int32 }

type caseRow struct {
	name             string
	line             int
	ltr              int32
	cands            []cand
	at, drawn        int32
	toldAt, toldDraw bool
}

func readCases(path string) ([]caseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []caseRow
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		fs := strings.Fields(s)
		fail := func(e string) error {
			return fmt.Errorf("%s:%d: %s", path, n, e)
		}
		switch fs[0] {
		case "edge":
			rows = append(rows, caseRow{name: fs[1], line: n, ltr: 1})
		case "dir":
			r := &rows[len(rows)-1]
			switch fs[1] {
			case "ltr":
				r.ltr = 1
			case "rtl":
				r.ltr = 0
			default:
				return nil, fail(fs[1] + " is not ltr or rtl")
			}
		case "b":
			st, ok := styles[fs[1]]
			if !ok {
				return nil, fail(fs[1] + " is not a border style")
			}
			w, err := strconv.Atoi(fs[2])
			if err != nil {
				return nil, fail(err.Error())
			}
			og, ok := origins[fs[3]]
			if !ok {
				return nil, fail(fs[3] + " is not an element a border sits on")
			}
			rw, err := strconv.Atoi(fs[4])
			if err != nil {
				return nil, fail(err.Error())
			}
			cl, err := strconv.Atoi(fs[5])
			if err != nil {
				return nil, fail(err.Error())
			}
			r := &rows[len(rows)-1]
			r.cands = append(r.cands, cand{st, int32(w), og, int32(rw),
				int32(cl)})
		case "->", "drawn":
			v, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			r := &rows[len(rows)-1]
			if fs[0] == "->" {
				r.at, r.toldAt = int32(v), true
			} else {
				r.drawn, r.toldDraw = int32(v), true
			}
		default:
			return nil, fail(fs[0] + " is not edge, dir, b, -> or drawn")
		}
	}
	return rows, sc.Err()
}

func fill(cs []cand) *port.Cells {
	c := port.NewCells()
	for _, x := range cs {
		for _, v := range []int32{x.style, x.width, x.origin, x.row, x.col} {
			port.CellsPush(c, v)
		}
	}
	return c
}

// A SECOND IMPLEMENTATION: the same order, sorted rather than scanned. It
// builds one comparison key per candidate and takes the smallest, which is
// the order written as data instead of as control flow.
func second(row caseRow) (int, int32) {
	if len(row.cands) == 0 {
		return -1, 0
	}
	idx := make([]int, len(row.cands))
	for i := range idx {
		idx[i] = i
	}
	key := func(i int) [6]int32 {
		c := row.cands[i]
		// lower sorts first, so every field is negated where larger wins
		rank := int32(1)
		switch c.style {
		case tableborder.BcHidden(): // above everything
			rank = 0
		case tableborder.BcNone(): // below everything
			rank = 2
		}
		col := c.col
		if row.ltr != 1 {
			col = -col
		}
		return [6]int32{rank, -c.width, -c.style, -c.origin, c.row, col}
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ka, kb := key(idx[a]), key(idx[b])
		for i := range ka {
			if ka[i] != kb[i] {
				return ka[i] < kb[i]
			}
		}
		return false
	})
	at := idx[0]
	c := row.cands[at]
	if c.style == tableborder.BcHidden() || c.style == tableborder.BcNone() {
		return at, 0
	}
	return at, c.width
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

	rows, err := readCases(filepath.Join(repo, "test", "tables",
		"borders.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, row := range rows {
		cs := fill(row.cands)
		at := tableborder.BcResolve(cs, row.ltr)
		drawn := tableborder.BcUsedWidth(cs, row.ltr)

		if !row.toldAt || !row.toldDraw {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %d` and `drawn %d`", row.name, row.line, at, drawn))
		} else if at != row.at || drawn != row.drawn {
			note(fmt.Sprintf("%s (line %d): candidate %d drawn %d, the "+
				"corpus says candidate %d drawn %d", row.name, row.line, at,
				drawn, row.at, row.drawn))
		} else {
			pass++
		}

		// a total order: the winner beats everyone and nobody beats it
		if at >= 0 {
			bad := -1
			for i := int32(0); i < int32(len(row.cands)); i++ {
				if i == at {
					continue
				}
				if tableborder.BcBeats(cs, i, at, row.ltr) == 1 {
					bad = int(i)
				}
				if tableborder.BcBeats(cs, at, i, row.ltr) != 1 &&
					row.cands[i] != row.cands[at] {
					bad = int(i)
				}
			}
			if bad >= 0 {
				note(fmt.Sprintf("%s (line %d): candidate %d won and "+
					"candidate %d is not below it", row.name, row.line, at,
					bad))
			} else {
				pass++
			}
		} else if len(row.cands) == 0 {
			pass++
		} else {
			note(fmt.Sprintf("%s (line %d): no winner among %d candidates",
				row.name, row.line, len(row.cands)))
		}

		// the order the candidates arrive in does not decide
		same := true
		for _, order := range [][]cand{reversed(row.cands),
			rotated(row.cands)} {
			oc := fill(order)
			oat := tableborder.BcResolve(oc, row.ltr)
			if (oat < 0) != (at < 0) {
				same = false
				continue
			}
			if oat >= 0 && order[oat] != row.cands[at] {
				same = false
			}
			if tableborder.BcUsedWidth(oc, row.ltr) != drawn {
				same = false
			}
		}
		if !same {
			note(fmt.Sprintf("%s (line %d): a different order of the same "+
				"candidates picks a different border", row.name, row.line))
		} else {
			pass++
		}

		// hidden anywhere is no border, and all-none is no border
		anyHidden, allNone := false, len(row.cands) > 0
		for _, c := range row.cands {
			if c.style == tableborder.BcHidden() {
				anyHidden = true
			}
			if c.style != tableborder.BcNone() {
				allNone = false
			}
		}
		if (anyHidden || allNone) && drawn != 0 {
			note(fmt.Sprintf("%s (line %d): drawn %d with hidden=%v "+
				"all-none=%v", row.name, row.line, drawn, anyHidden, allNone))
		} else {
			pass++
		}

		// the second implementation
		wat, wdrawn := second(row)
		if int32(wat) != at || wdrawn != drawn {
			note(fmt.Sprintf("%s (line %d): candidate %d drawn %d and the "+
				"second implementation says candidate %d drawn %d", row.name,
				row.line, at, drawn, wat, wdrawn))
		} else {
			pass++
		}
	}

	// the module's codes run strictly down the specification's two lists
	for i := 1; i < len(styleOrder); i++ {
		if styleOrder[i-1].code() <= styleOrder[i].code() {
			note(fmt.Sprintf("%s is %d and %s is %d -- the styles do not run "+
				"down 17.6.2.1's order", styleOrder[i-1].name,
				styleOrder[i-1].code(), styleOrder[i].name,
				styleOrder[i].code()))
			break
		}
		if i == len(styleOrder)-1 {
			pass++
		}
	}
	for i := 1; i < len(originOrder); i++ {
		if originOrder[i-1].code() <= originOrder[i].code() {
			note(fmt.Sprintf("%s is %d and %s is %d -- the elements do not "+
				"run down 17.6.2.1's order", originOrder[i-1].name,
				originOrder[i-1].code(), originOrder[i].name,
				originOrder[i].code()))
			break
		}
		if i == len(originOrder)-1 {
			pass++
		}
	}

	// the halves sum to the width, at every width a border can have
	off := int32(-1)
	for w := int32(0); w <= 64; w++ {
		if tableborder.BcHalfStart(w)+tableborder.BcHalfEnd(w) != w {
			off = w
		}
		if tableborder.BcHalfEnd(w) < tableborder.BcHalfStart(w) {
			off = w
		}
	}
	if off >= 0 {
		note(fmt.Sprintf("a border of %d splits into %d and %d", off,
			tableborder.BcHalfStart(off), tableborder.BcHalfEnd(off)))
	} else {
		pass++
	}

	fmt.Printf("  %d edges resolved\n", len(rows))
	if len(rows) < 18 {
		fmt.Printf("  FAIL only %d edges\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  tableborder: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func reversed(cs []cand) []cand {
	out := make([]cand, len(cs))
	for i, c := range cs {
		out[len(cs)-1-i] = c
	}
	return out
}

func rotated(cs []cand) []cand {
	if len(cs) < 2 {
		return append([]cand(nil), cs...)
	}
	return append(append([]cand(nil), cs[1:]...), cs[0])
}
