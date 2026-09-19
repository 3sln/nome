// How many columns, how wide, and how tall they have to be to come out even.
//
// css-multicol-1 answers the first two and not the third. 3.4 is eleven
// numbered lines of pseudo-code, so the corpus is a transcription check; 7
// says only that a user agent SHOULD `try to minimize variations in column
// height`, so the corpus is a record of a decision.
//
// What rides along with it:
//
//   - THE ANSWER IS MINIMAL. At the balanced height the content needs no
//     more than the columns allowed, and one unit shorter it needs more --
//     which is the whole claim `smallest height that fits` makes, and the
//     gate checks both halves of it on every case.
//   - NO COLUMN IS SHORTER THAN ITS OWN CONTENT. A search that measured only
//     `does it fit in n columns` would answer zero for any flow with fewer
//     blocks than columns, since filling always makes progress by
//     overflowing.
//   - THE COLUMNS AND THE GAPS FIT THE CONTAINER, and fall short of it by
//     less than the number of columns, which is where the truncation goes.
//   - AND 3.4'S OWN BOUNDS: N is at least one for any multicol container, at
//     most `column-count` where that is given, and W is never negative.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/multicol"
	"nome/port"
)

const auto = -1

type block struct{ height, brk int32 }

type caseRow struct {
	name          string
	line          int
	kind          string // "count" or "balance"
	cw, cc, gap, u int32
	n, w          int32
	allowed       int32
	blocks        []block
	height, cols  int32
	told          bool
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
		fail := func(e string) error {
			return fmt.Errorf("%s:%d: %s", path, n, e)
		}
		num := func(k int) (int32, error) {
			v, err := strconv.Atoi(fs[k])
			return int32(v), err
		}
		switch fs[0] {
		case "count":
			cw, err := width(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			cc, err := width(fs[2])
			if err != nil {
				return nil, fail(err.Error())
			}
			g, err := num(3)
			if err != nil {
				return nil, fail(err.Error())
			}
			u, err := num(4)
			if err != nil {
				return nil, fail(err.Error())
			}
			rows = append(rows, caseRow{name: name, line: n, kind: "count",
				cw: cw, cc: cc, gap: g, u: u})
		case "balance":
			a, err := num(1)
			if err != nil {
				return nil, fail(err.Error())
			}
			rows = append(rows, caseRow{name: name, line: n, kind: "balance",
				allowed: a})
		case "block":
			h, err := num(1)
			if err != nil {
				return nil, fail(err.Error())
			}
			k := int32(0)
			if len(fs) > 2 {
				if fs[2] != "break" {
					return nil, fail(fs[2] + " is not `break`")
				}
				k = 1
			}
			r := &rows[len(rows)-1]
			r.blocks = append(r.blocks, block{h, k})
		case "->":
			a, err := num(1)
			if err != nil {
				return nil, fail(err.Error())
			}
			b, err := num(2)
			if err != nil {
				return nil, fail(err.Error())
			}
			r := &rows[len(rows)-1]
			r.n, r.w, r.told = a, b, true
		case "=>":
			a, err := num(1)
			if err != nil {
				return nil, fail(err.Error())
			}
			b, err := num(2)
			if err != nil {
				return nil, fail(err.Error())
			}
			r := &rows[len(rows)-1]
			r.height, r.cols, r.told = a, b, true
		default:
			return nil, fail(fs[0] + " is not count, balance, block, -> or =>")
		}
	}
	return rows, sc.Err()
}

func fill(bs []block) *port.Cells {
	c := port.NewCells()
	for _, b := range bs {
		port.CellsPush(c, b.height)
		port.CellsPush(c, b.brk)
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

	rows, err := readCases(filepath.Join(repo, "test", "multicol",
		"columns.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	counts, balances := 0, 0
	for _, c := range rows {
		if c.kind == "count" {
			counts++
			n := multicol.MuCount(c.cw, c.cc, c.gap, c.u)
			w := multicol.MuWidth(c.u, c.gap, n)

			if !c.told {
				note(fmt.Sprintf("%s (line %d): no answer recorded -- nome "+
					"says `-> %d %d`", c.name, c.line, n, w))
			} else if n != c.n || w != c.w {
				note(fmt.Sprintf("%s (line %d): %d columns of %d, the corpus "+
					"says %d of %d", c.name, c.line, n, w, c.n, c.w))
			} else {
				pass++
			}

			// 3.4's own bounds
			bad := ""
			isMulti := multicol.MuIsMulticol(c.cw, c.cc) == 1
			if isMulti && n < 1 {
				bad = fmt.Sprintf("a multicol container with %d columns", n)
			} else if !isMulti && n != 0 {
				bad = fmt.Sprintf("not a multicol container, yet %d columns",
					n)
			} else if c.cc != auto && n > c.cc {
				bad = fmt.Sprintf("%d columns where column-count is %d", n,
					c.cc)
			} else if w < 0 {
				bad = fmt.Sprintf("a column of %d", w)
			}
			if bad != "" {
				note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
			} else {
				pass++
			}

			// the columns and the gaps fit, and fall short by less than the
			// number of columns -- the truncation and nothing more
			if n > 0 {
				used := n*w + (n-1)*c.gap
				if used > c.u && c.u >= c.gap {
					note(fmt.Sprintf("%s (line %d): %d columns of %d with %d "+
						"gaps come to %d in a container of %d", c.name,
						c.line, n, w, c.gap, used, c.u))
				} else if c.u >= c.gap && c.u-used >= n {
					note(fmt.Sprintf("%s (line %d): %d of %d left over, "+
						"which is more than truncation can lose over %d "+
						"columns", c.name, c.line, c.u-used, c.u, n))
				} else {
					pass++
				}
			} else {
				pass++
			}
			continue
		}

		balances++
		blocks, out := fill(c.blocks), port.NewCells()
		h := multicol.MuBalance(blocks, c.allowed, out)
		cols := multicol.MuColumnsAt(blocks, h, out)

		if !c.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`=> %d %d`", c.name, c.line, h, cols))
		} else if h != c.height || cols != c.cols {
			note(fmt.Sprintf("%s (line %d): %d tall in %d columns, the "+
				"corpus says %d in %d", c.name, c.line, h, cols, c.height,
				c.cols))
		} else {
			pass++
		}

		// no column is shorter than its own content
		tall := multicol.MuTallest(blocks)
		if h < tall {
			note(fmt.Sprintf("%s (line %d): a column of %d holding a block "+
				"of %d", c.name, c.line, h, tall))
		} else {
			pass++
		}

		// THE ANSWER IS MINIMAL: it fits, and one unit shorter it does not.
		// Where no height fits -- forced breaks demanding more columns than
		// are allowed -- the answer is the whole flow instead.
		fits := cols <= c.allowed
		total := multicol.MuTotal(blocks)
		if !fits {
			if h != total {
				note(fmt.Sprintf("%s (line %d): no height fits in %d "+
					"columns, so the answer should be the whole flow, %d, "+
					"and it is %d", c.name, c.line, c.allowed, total, h))
			} else {
				pass++
			}
		} else if h > tall && h > 0 &&
			multicol.MuColumnsAt(blocks, h-1, out) <= c.allowed {
			note(fmt.Sprintf("%s (line %d): %d fits in %d columns and so "+
				"does %d", c.name, c.line, h, c.allowed, h-1))
		} else {
			pass++
		}

		// `column-fill: auto` is the same filling with the height given
		if multicol.MuFillAuto(blocks, h, out) != cols {
			note(fmt.Sprintf("%s (line %d): filling sequentially at the "+
				"balanced height gives a different answer", c.name, c.line))
		} else {
			pass++
		}
	}

	fmt.Printf("  %d containers sized, %d flows balanced\n", counts, balances)
	if counts < 8 || balances < 6 {
		fmt.Printf("  FAIL only %d and %d\n", counts, balances)
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  multicol: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
