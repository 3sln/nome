// Columns inside pages: one fragmentation context nested in another.
//
// css-multicol-1 8.2 moves the columns that do not fit to the next page, and
// 7.1 says that in a fragmented context ONLY THE LAST FRAGMENT IS BALANCED.
// That clause decides the shape of the whole module, and it is the opposite
// of what a reader expects, so the corpus records it case by case and the
// gate asserts what follows from it:
//
//   - THE FRAGMENTS PARTITION THE FLOW, in order, none dropped, none twice.
//   - NO FRAGMENT IS TALLER THAN THE PAGE IT IS ON. The columns overflow
//     instead, which is 8.1.
//   - EACH FRAGMENT'S BLOCKS REALLY DO FIT in its columns at its height --
//     asked of the module's own filling rather than assumed.
//   - EVERY FRAGMENT BUT THE LAST USES EVERY COLUMN, because a fragment that
//     did not would have had room for the content that went to the next
//     page.
//   - UNDER `balance`, EVERY FRAGMENT BUT THE LAST IS THE PAGE'S HEIGHT, and
//     under `auto` so is the last one.
//   - A BALANCED FRAGMENT IS MINIMAL: one unit shorter and it no longer
//     holds what it holds, unless it is already as short as its tallest
//     block.
//   - AND MORE ROOM NEVER MAKES MORE PAGES.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/breaks"
	"nome/pagecol"
	"nome/port"
)

// THE BREAK VALUES AND KINDS COME FROM THE MODULE (D324).
var values = map[string]int32{}
var kinds = map[string]int32{}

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
}

type block struct{ height, brk int32 }

type frag struct{ start, blocks, height, columns int32 }

type caseRow struct {
	name        string
	line        int
	columns     int32
	fill        int32
	fillName    string
	first, next int32
	blocks      []block
	want        []frag
	told        bool
}

func fillMode(s string) (int32, error) {
	switch s {
	case "auto":
		return pagecol.PcAuto(), nil
	case "balance":
		return pagecol.PcBalanceLast(), nil
	case "balance-all":
		return pagecol.PcBalanceAll(), nil
	}
	return 0, fmt.Errorf("%q is not auto, balance or balance-all", s)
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
			c, err := num(1)
			if err != nil {
				return nil, fail(err.Error())
			}
			m, err := fillMode(fs[2])
			if err != nil {
				return nil, fail(err.Error())
			}
			a, err := num(3)
			if err != nil {
				return nil, fail(err.Error())
			}
			b, err := num(4)
			if err != nil {
				return nil, fail(err.Error())
			}
			rows = append(rows, caseRow{name: name, line: n, columns: c,
				fill: m, fillName: fs[2], first: a, next: b})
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
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				parts := strings.Split(fs[k], "/")
				if len(parts) != 4 {
					return nil, fail(fs[k] +
						" is not start/blocks/height/columns")
				}
				var v [4]int32
				for j, p := range parts {
					x, err := strconv.Atoi(p)
					if err != nil {
						return nil, fail(err.Error())
					}
					v[j] = int32(x)
				}
				r.want = append(r.want, frag{v[0], v[1], v[2], v[3]})
			}
			r.told = true
		default:
			return nil, fail(fs[0] + " is not page, block or ->")
		}
	}
	return rows, sc.Err()
}

func cells(bs []block) *port.Cells {
	c := port.NewCells()
	for _, b := range bs {
		port.CellsPush(c, b.height)
		port.CellsPush(c, b.brk)
	}
	return c
}

func lay(c caseRow, first, next int32) []frag {
	blocks, scratch, out := cells(c.blocks), port.NewCells(), port.NewCells()
	n := pagecol.PcFragments(blocks, c.columns, c.fill, first, next, scratch,
		out)
	var fs []frag
	for i := int32(0); i < n; i++ {
		fs = append(fs, frag{pagecol.PcStart(out, i),
			pagecol.PcBlocks(out, i), pagecol.PcHeight(out, i),
			pagecol.PcColumns(out, i)})
	}
	return fs
}

func show(fs []frag) string {
	var b []string
	for _, f := range fs {
		b = append(b, fmt.Sprintf("%d/%d/%d/%d", f.start, f.blocks, f.height,
			f.columns))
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

	rows, err := readCases(filepath.Join(repo, "test", "pagecol",
		"nested.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, c := range rows {
		got := lay(c, c.first, c.next)
		blocks, scratch := cells(c.blocks), port.NewCells()

		if !c.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %s`", c.name, c.line, show(got)))
		} else if show(got) != show(c.want) {
			note(fmt.Sprintf("%s (line %d): %s, the corpus says %s", c.name,
				c.line, show(got), show(c.want)))
		} else {
			pass++
		}

		// the fragments partition the flow, in order
		at, bad := int32(0), ""
		for _, f := range got {
			if f.start != at {
				bad = fmt.Sprintf("a fragment starts at %d, %d blocks are "+
					"done", f.start, at)
				break
			}
			if f.blocks < 0 || f.start+f.blocks > int32(len(c.blocks)) {
				bad = fmt.Sprintf("a fragment claims blocks %d to %d and "+
					"there are %d", f.start, f.start+f.blocks-1,
					len(c.blocks))
				break
			}
			at += f.blocks
		}
		if bad == "" && at != int32(len(c.blocks)) {
			bad = fmt.Sprintf("%d blocks placed of %d", at, len(c.blocks))
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}

		// no fragment is taller than its page, every fragment's blocks fit
		// in its columns, and every fragment but the last uses every column
		tall, tooFew, doesNotFit := -1, -1, -1
		for i, f := range got {
			room := c.next
			if i == 0 {
				room = c.first
			}
			if f.height > room {
				tall = i
			}
			if i < len(got)-1 && f.columns != c.columns {
				tooFew = i
			}
			if f.columns > c.columns {
				tooFew = i
			}
			if len(c.blocks) > 0 &&
				pagecol.PcCovered(blocks, f.start, c.columns, f.height,
					scratch) < f.blocks {
				doesNotFit = i
			}
		}
		if tall >= 0 {
			note(fmt.Sprintf("%s (line %d): fragment %d is %d tall on a page "+
				"with less room than that", c.name, c.line, tall,
				got[tall].height))
		} else if tooFew >= 0 {
			note(fmt.Sprintf("%s (line %d): fragment %d uses %d of %d "+
				"columns and is not the last", c.name, c.line, tooFew,
				got[tooFew].columns, c.columns))
		} else if doesNotFit >= 0 {
			note(fmt.Sprintf("%s (line %d): fragment %d says it holds %d "+
				"blocks in %d columns of %d and it does not", c.name, c.line,
				doesNotFit, got[doesNotFit].blocks, c.columns,
				got[doesNotFit].height))
		} else {
			pass++
		}

		// what each fill value promises
		wrong := -1
		for i, f := range got {
			room := c.next
			if i == 0 {
				room = c.first
			}
			last := i == len(got)-1
			switch c.fillName {
			case "auto":
				if f.height != room && len(c.blocks) > 0 {
					wrong = i
				}
			case "balance":
				if !last && f.height != room {
					wrong = i
				}
			}
		}
		if wrong >= 0 {
			note(fmt.Sprintf("%s (line %d): under %s, fragment %d is %d tall",
				c.name, c.line, c.fillName, wrong, got[wrong].height))
		} else {
			pass++
		}

		// a balanced fragment is minimal
		short := -1
		for i, f := range got {
			last := i == len(got)-1
			balanced := (c.fillName == "balance" && last) ||
				c.fillName == "balance-all"
			if !balanced || f.blocks == 0 {
				continue
			}
			if f.height <= pagecol.PcTallest(blocks, f.start, f.blocks) {
				continue
			}
			if pagecol.PcCovered(blocks, f.start, c.columns, f.height-1,
				scratch) >= f.blocks {
				short = i
			}
		}
		if short >= 0 {
			note(fmt.Sprintf("%s (line %d): fragment %d is %d tall and %d "+
				"would have held the same blocks", c.name, c.line, short,
				got[short].height, got[short].height-1))
		} else {
			pass++
		}

		// more room never makes more pages
		if wider := lay(c, c.first+40, c.next+40); len(wider) > len(got) {
			note(fmt.Sprintf("%s (line %d): 40 more room on every page and "+
				"%d fragments became %d", c.name, c.line, len(got),
				len(wider)))
		} else {
			pass++
		}
	}

	// ------------------------------------------- one context inside another
	//
	// The same shape again, with the blocks carrying break VALUES and two
	// kinds to ask about. What is checked on top of the answers: a page that
	// was ended by a forced outer break ends exactly THERE, and a page that
	// was not ends where its columns filled.
	nested, err := readNested(filepath.Join(repo, "test", "pagecol",
		"values.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	for _, c := range nested {
		blocks, flags := port.NewCells(), port.NewCells()
		scratch, out := port.NewCells(), port.NewCells()
		for _, b := range c.blocks {
			port.CellsPush(blocks, b.height)
			port.CellsPush(blocks, b.value)
		}
		n := pagecol.PcNested(blocks, c.columns, c.fill, c.first, c.next,
			c.inner, c.outer, flags, scratch, out)
		var got []frag
		for i := int32(0); i < n; i++ {
			got = append(got, frag{pagecol.PcStart(out, i),
				pagecol.PcBlocks(out, i), pagecol.PcHeight(out, i),
				pagecol.PcColumns(out, i)})
		}
		if show(got) != show(c.want) {
			note(fmt.Sprintf("%s (line %d): %s, the corpus says %s", c.name,
				c.line, show(got), show(c.want)))
		} else {
			pass++
		}

		// the flags are the inner answer, block for block
		bad := ""
		for i, b := range c.blocks {
			want := int32(0)
			if breaks.BkForces(b.value, c.inner) == 1 {
				want = 1
			}
			if port.CellsAt(flags, int32(i)*2+1) != want {
				bad = fmt.Sprintf("block %d's value flags %d for the inner "+
					"kind and should flag %d", i,
					port.CellsAt(flags, int32(i)*2+1), want)
			}
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}

		// EVERY FRAGMENT ENDS EITHER AT A FORCED OUTER BREAK OR BECAUSE ITS
		// COLUMNS FILLED, and never in the middle of neither
		stopped := -1
		for i, f := range got {
			end := f.start + f.blocks
			if end >= int32(len(c.blocks)) {
				continue
			}
			forced := breaks.BkForces(c.blocks[end].value, c.outer) == 1
			if !forced && i == len(got)-1 {
				stopped = i
			}
			if forced && pagecol.PcPageEnd(blocks, f.start, c.outer) != end {
				stopped = i
			}
		}
		if stopped >= 0 {
			note(fmt.Sprintf("%s (line %d): fragment %d stops at %d for no "+
				"reason the outer context gave", c.name, c.line, stopped,
				got[stopped].start+got[stopped].blocks))
		} else {
			pass++
		}

		// the fragments still partition the flow
		at := int32(0)
		for _, f := range got {
			if f.start != at {
				at = -1
				break
			}
			at += f.blocks
		}
		if at != int32(len(c.blocks)) {
			note(fmt.Sprintf("%s (line %d): the fragments do not cover the "+
				"%d blocks", c.name, c.line, len(c.blocks)))
		} else {
			pass++
		}
	}

	fmt.Printf("  %d containers fragmented, %d of them nested\n", len(rows),
		len(nested))
	if len(nested) < 8 {
		fmt.Printf("  FAIL only %d nested\n", len(nested))
		fail++
	}
	if len(rows) < 10 {
		fmt.Printf("  FAIL only %d containers\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pagecol: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

type nestBlock struct{ height, value int32 }

type nestRow struct {
	name                string
	line                int
	columns, fill       int32
	first, next         int32
	inner, outer        int32
	blocks              []nestBlock
	want                []frag
}

func readNested(path string) ([]nestRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []nestRow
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
		case "nest":
			c, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			m, err := fillMode(fs[2])
			if err != nil {
				return nil, fail(err.Error())
			}
			a, err := strconv.Atoi(fs[3])
			if err != nil {
				return nil, fail(err.Error())
			}
			b, err := strconv.Atoi(fs[4])
			if err != nil {
				return nil, fail(err.Error())
			}
			in, ok := kinds[fs[5]]
			if !ok {
				return nil, fail(fs[5] + " is not a fragmentainer kind")
			}
			out, ok := kinds[fs[6]]
			if !ok {
				return nil, fail(fs[6] + " is not a fragmentainer kind")
			}
			rows = append(rows, nestRow{name: name, line: n,
				columns: int32(c), fill: m, first: int32(a), next: int32(b),
				inner: in, outer: out})
		case "blk":
			h, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			v, ok := values[fs[2]]
			if !ok {
				return nil, fail(fs[2] + " is not a break value")
			}
			r := &rows[len(rows)-1]
			r.blocks = append(r.blocks, nestBlock{int32(h), v})
		case "=>":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				parts := strings.Split(fs[k], "/")
				if len(parts) != 4 {
					return nil, fail(fs[k] +
						" is not start/blocks/height/columns")
				}
				var v [4]int32
				for j, p := range parts {
					x, err := strconv.Atoi(p)
					if err != nil {
						return nil, fail(err.Error())
					}
					v[j] = int32(x)
				}
				r.want = append(r.want, frag{v[0], v[1], v[2], v[3]})
			}
		default:
			return nil, fail(fs[0] + " is not nest, blk or =>")
		}
	}
	return rows, sc.Err()
}
