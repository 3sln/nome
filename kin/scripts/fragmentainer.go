// Blocks flowed into fragmentainers -- the one algorithm under pagination and
// under multi-column layout both.
//
// There is no oracle for it: css-break-3 names the box and leaves the
// filling to the fragmentation contexts that use it. So the corpus records
// the answers and the gate asserts what any answer would have to satisfy:
//
//   - THE FRAGMENTAINERS PARTITION THE FLOW. Every block appears exactly
//     once, in order; nothing is dropped and nothing is drawn twice.
//   - EVERY FRAGMENTAINER TAKES A BLOCK, unless the flow is empty. This is
//     the guarantee that makes the loop terminate, and removing it does not
//     merely give a wrong answer -- it allocates until the machine stops.
//   - A FRAGMENTAINER OVERFLOWS ONLY WHERE IT HOLDS EXACTLY ONE BLOCK, which
//     is the one place the module answers something the box cannot hold, and
//     it answers it because the alternative is not answering.
//   - A FORCED BREAK NEVER FALLS INSIDE ONE.
//   - MORE ROOM NEVER MAKES MORE BOXES, which is what lets `nome.multicol`
//     search for a height by halving the interval rather than trying every
//     one of them.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/fragmentainer"
	"nome/port"
)

type block struct{ height, brk int32 }

type box struct{ start, blocks, height int32 }

type caseRow struct {
	name        string
	line        int
	first, next int32
	blocks      []block
	want        []box
	told        bool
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
		case "room":
			a, err := num(1)
			if err != nil {
				return nil, fail(err.Error())
			}
			b, err := num(2)
			if err != nil {
				return nil, fail(err.Error())
			}
			rows = append(rows, caseRow{name: name, line: n, first: a,
				next: b})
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
				if len(parts) != 3 {
					return nil, fail(fs[k] + " is not start/blocks/height")
				}
				var v [3]int32
				for j, p := range parts {
					x, err := strconv.Atoi(p)
					if err != nil {
						return nil, fail(err.Error())
					}
					v[j] = int32(x)
				}
				r.want = append(r.want, box{v[0], v[1], v[2]})
			}
			r.told = true
		default:
			return nil, fail(fs[0] + " is not room, block or ->")
		}
	}
	return rows, sc.Err()
}

// A SECOND IMPLEMENTATION, by accumulation rather than by measuring ahead:
// it walks the blocks one at a time and closes the box when the next will
// not go in, where the module asks `how many fit` and then takes them.
func second(c caseRow, first, next int32) []box {
	if len(c.blocks) == 0 {
		return []box{{0, 0, 0}}
	}
	var out []box
	start, used, room := int32(0), int32(0), first
	for i, b := range c.blocks {
		atStart := int32(i) == start
		if !atStart && (b.brk == 1 || used+b.height > room) {
			out = append(out, box{start, int32(i) - start, used})
			start, used, room = int32(i), 0, next
		}
		used += b.height
	}
	return append(out, box{start, int32(len(c.blocks)) - start, used})
}

// SPEC §2.2.1's projection state, derived TWICE and compared: once here from
// the answer the corpus records, and once by `fg-state` from the arena
// `fg-fill` wrote. The two say the same thing in opposite directions -- a
// fragmentainer naming its blocks, and a block naming its fragmentainer --
// which is what makes this a check and not a restatement.
func stateOf(boxes []box, blocks int) []int32 {
	out := make([]int32, blocks)
	for i := range out {
		out[i] = -1
	}
	for p, b := range boxes {
		for k := b.start; k < b.start+b.blocks; k++ {
			if k >= 0 && int(k) < blocks {
				out[k] = int32(p)
			}
		}
	}
	return out
}

func fillArena(c caseRow, first, next int32) *port.Cells {
	blocks, out := port.NewCells(), port.NewCells()
	for _, b := range c.blocks {
		port.CellsPush(blocks, b.height)
		port.CellsPush(blocks, b.brk)
	}
	fragmentainer.FgFill(blocks, first, next, out)
	return out
}

func fill(c caseRow, first, next int32) []box {
	blocks, out := port.NewCells(), port.NewCells()
	for _, b := range c.blocks {
		port.CellsPush(blocks, b.height)
		port.CellsPush(blocks, b.brk)
	}
	n := fragmentainer.FgFill(blocks, first, next, out)
	var bs []box
	for i := int32(0); i < n; i++ {
		bs = append(bs, box{fragmentainer.FgStart(out, i),
			fragmentainer.FgBlocks(out, i), fragmentainer.FgHeight(out, i)})
	}
	return bs
}

func show(bs []box) string {
	var b []string
	for _, x := range bs {
		b = append(b, fmt.Sprintf("%d/%d/%d", x.start, x.blocks, x.height))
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

	rows, err := readCases(filepath.Join(repo, "test", "fragmentainer",
		"fill.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, c := range rows {
		got := fill(c, c.first, c.next)

		if !c.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %s`", c.name, c.line, show(got)))
		} else if show(got) != show(c.want) {
			note(fmt.Sprintf("%s (line %d): %s, the corpus says %s", c.name,
				c.line, show(got), show(c.want)))
		} else {
			pass++
		}

		// SPEC §2.2.1'S STATE, over every case rather than a few: the loop
		// compares `the page assignment of every fragment, in fragment
		// order`, and this is that vector for the blocks this case flowed.
		{
			arena := fillArena(c, c.first, c.next)
			st := port.NewCells()
			n := fragmentainer.FgState(arena, int32(len(c.blocks)), st)
			want := stateOf(got, len(c.blocks))
			bad := ""
			if int(n) != len(c.blocks) {
				bad = fmt.Sprintf("the state is %d cells for %d blocks", n,
					len(c.blocks))
			}
			for i := 0; bad == "" && i < len(want); i++ {
				if v := port.CellsAt(st, int32(i)); v != want[i] {
					bad = fmt.Sprintf("block %d landed in %d and the answer "+
						"says %d", i, want[i], v)
				}
			}
			// AND THE ARENA IS REUSED, which is what the projection loop
			// does round to round and what a fresh one per call never
			// exercises: the mutation that drops `cells-drop` stayed GREEN
			// until this was here, because every other caller hands over an
			// empty arena and cannot tell a reset from its absence.
			if bad == "" {
				m := fragmentainer.FgState(arena, int32(len(c.blocks)), st)
				if int(m) != len(c.blocks) ||
					int(port.CellsLen(st)) != len(c.blocks) {
					bad = fmt.Sprintf("a second state into the same arena is "+
						"%d cells of %d", port.CellsLen(st), len(c.blocks))
				}
				for i := 0; bad == "" && i < len(want); i++ {
					if v := port.CellsAt(st, int32(i)); v != want[i] {
						bad = fmt.Sprintf("the second state disagrees at "+
							"block %d: %d, not %d", i, v, want[i])
					}
				}
			}

			// AND A BLOCK NOBODY TOOK ANSWERS -1, which no case in the
			// corpus produces -- `fg-fill` places every block -- so it is
			// asked of an index past the end, where the walk has to fall
			// through rather than read off the arena.
			if bad == "" && fragmentainer.FgPageOf(arena,
				int32(len(c.blocks))) != -1 {
				bad = "a block past the end was given a fragmentainer"
			}
			if bad != "" {
				note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
			} else {
				pass++
			}
		}

		// the boxes partition the blocks, in order, and each holds what it
		// says it holds
		at, bad := int32(0), ""
		for _, b := range got {
			if b.start != at {
				bad = fmt.Sprintf("a box starts at %d, %d blocks are done",
					b.start, at)
				break
			}
			// BOUNDS FIRST, because a box that claims more blocks than
			// remain is a thing a broken filling rule produces, and a gate
			// that indexed past the end would crash instead of saying so
			if b.start < 0 || b.blocks < 0 ||
				b.start+b.blocks > int32(len(c.blocks)) {
				bad = fmt.Sprintf("a box claims blocks %d to %d and there "+
					"are %d", b.start, b.start+b.blocks-1, len(c.blocks))
				break
			}
			var span int32
			for k := int32(0); k < b.blocks; k++ {
				span += c.blocks[b.start+k].height
			}
			if span != b.height {
				bad = fmt.Sprintf("a box says %d and its blocks come to %d",
					b.height, span)
				break
			}
			at += b.blocks
		}
		if bad == "" && at != int32(len(c.blocks)) {
			bad = fmt.Sprintf("%d blocks placed of %d", at, len(c.blocks))
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}

		// every box takes a block, and overflows only where it holds one
		empty, over := -1, -1
		for i, b := range got {
			room := c.next
			if i == 0 {
				room = c.first
			}
			if b.blocks == 0 && len(c.blocks) > 0 {
				empty = i
			}
			if b.height > room && b.blocks != 1 {
				over = i
			}
		}
		if empty >= 0 {
			note(fmt.Sprintf("%s (line %d): box %d takes no blocks", c.name,
				c.line, empty))
		} else if over >= 0 {
			note(fmt.Sprintf("%s (line %d): box %d is %d tall with %d blocks "+
				"in it", c.name, c.line, over, got[over].height,
				got[over].blocks))
		} else {
			pass++
		}

		// a forced break never falls inside a box
		inside := -1
		for _, b := range got {
			for k := int32(1); k < b.blocks; k++ {
				if b.start+k < int32(len(c.blocks)) &&
					c.blocks[b.start+k].brk == 1 {
					inside = int(b.start + k)
				}
			}
		}
		if inside >= 0 {
			note(fmt.Sprintf("%s (line %d): block %d forces a break and is "+
				"inside a box", c.name, c.line, inside))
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

		// MORE ROOM NEVER MAKES MORE BOXES, at every room from nothing to
		// more than the whole flow -- which is the property the column
		// balancer's search depends on
		worse := int32(-1)
		var total int32
		for _, b := range c.blocks {
			total += b.height
		}
		last := 1 << 30
		for room := int32(0); room <= total+20; room += 5 {
			n := len(fill(c, room, room))
			if n > last {
				worse = room
			}
			last = n
		}
		if worse >= 0 {
			note(fmt.Sprintf("%s (line %d): %d of room gives more boxes than "+
				"%d does", c.name, c.line, worse, worse-5))
		} else {
			pass++
		}
	}

	fmt.Printf("  %d flows filled\n", len(rows))
	if len(rows) < 12 {
		fmt.Printf("  FAIL only %d flows\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  fragmentainer: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
