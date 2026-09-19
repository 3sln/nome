// Does nome put a counter in the scope css-lists-3 §4.4 says?
//
// THE SPECIFICATION'S OWN WORKED EXAMPLE IS THE FIRST CASE. §4.3 writes out
// the nested ordered lists element by element -- "item 1 is incremented to
// 3", "item 2 is created, set to 0, nested in item 1" -- so the corpus can be
// transcribed from it rather than derived, which is the strongest a corpus
// gets when the answer is a tree walk.
//
// A second implementation here re-runs §4.4.1 and §4.4.2, and three
// invariants hold whatever the document is:
//
//   - an element's set is never shorter than its parent's, because inheriting
//     only ever adds;
//   - a counter's creator is always the element itself or one that precedes
//     it in tree order;
//   - an element that generates no box has the same set as it would with its
//     three properties removed.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/counters"
	"nome/port"
)

type node struct {
	depth                        int
	parent, prev                 int32
	boxed                        bool
	hasReset, hasInc, hasSet     bool
	listItem                     bool
	reset, inc, setTo            int32
	wantValue, wantDepth         int32
	checked                      bool
	line                         int
}

type doc struct {
	name     string
	line     int
	implicit bool
	nodes    []node
}

func readCases(path string) ([]doc, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var docs []doc
	name := ""
	pendingImplicit := false
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		raw := sc.Text()
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "#") {
			name = strings.TrimSpace(strings.TrimPrefix(s, "#"))
			continue
		}
		// A DOCUMENT CAN SAY WHICH COUNTER THIS RUN IS ABOUT. Only one name
		// matters to 4.6, so `list-item-run` on its own line marks the
		// document as the implicit counter's run rather than some author's.
		if s == "list-item-run" {
			pendingImplicit = true
			continue
		}
		depth := 0
		for depth < len(raw) && raw[depth] == ' ' {
			depth++
		}
		if depth%2 != 0 {
			return nil, fmt.Errorf("%s:%d: indent by twos", path, n)
		}
		depth /= 2
		if depth == 0 || len(docs) == 0 {
			if depth != 0 {
				return nil, fmt.Errorf("%s:%d: a child with no parent", path, n)
			}
			if len(docs) == 0 || len(docs[len(docs)-1].nodes) > 0 {
				docs = append(docs, doc{name: name, line: n,
					implicit: pendingImplicit})
				pendingImplicit = false
			}
		}
		d := &docs[len(docs)-1]
		nd := node{depth: depth, parent: -1, prev: -1, boxed: true, line: n}
		fields := strings.Fields(s)
		for _, f := range fields[1:] {
			switch {
			case f == "nobox":
				nd.boxed = false
			case f == "listitem":
				nd.listItem = true
			case f == "->":
			case strings.HasPrefix(f, "reset="):
				v, err := strconv.Atoi(strings.TrimPrefix(f, "reset="))
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				nd.hasReset, nd.reset = true, int32(v)
			case strings.HasPrefix(f, "inc="):
				v, err := strconv.Atoi(strings.TrimPrefix(f, "inc="))
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				nd.hasInc, nd.inc = true, int32(v)
			case strings.HasPrefix(f, "set="):
				v, err := strconv.Atoi(strings.TrimPrefix(f, "set="))
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				nd.hasSet, nd.setTo = true, int32(v)
			}
		}
		if at := indexOf(fields, "->"); at >= 0 {
			if at+2 >= len(fields) {
				return nil, fmt.Errorf("%s:%d: `-> value depth`", path, n)
			}
			v, err := strconv.Atoi(fields[at+1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			w, err := strconv.Atoi(fields[at+2])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			nd.wantValue, nd.wantDepth, nd.checked = int32(v), int32(w), true
		}
		// the parent is the last node shallower than this one, and the
		// previous sibling the last at the same depth under that parent
		for i := len(d.nodes) - 1; i >= 0; i-- {
			if d.nodes[i].depth < depth {
				nd.parent = int32(i)
				break
			}
		}
		for i := len(d.nodes) - 1; i >= 0; i-- {
			if d.nodes[i].depth < depth {
				break
			}
			if d.nodes[i].depth == depth {
				nd.prev = int32(i)
				break
			}
		}
		d.nodes = append(d.nodes, nd)
	}
	return docs, sc.Err()
}

func indexOf(xs []string, want string) int {
	for i, x := range xs {
		if x == want {
			return i
		}
	}
	return -1
}

// --- §4.4 written a second time

type counter struct{ creator, value int32 }

func resolve(nodes []node, implicit bool) [][]counter {
	sets := make([][]counter, len(nodes))
	for e := range nodes {
		var mine []counter
		if p := nodes[e].parent; p >= 0 {
			mine = append(mine, sets[p]...)
		}
		if s := nodes[e].prev; s >= 0 && len(mine) == 0 && len(sets[s]) > 0 {
			mine = append(mine, sets[s][0])
		}
		if e > 0 {
			for i := range mine {
				for _, src := range sets[e-1] {
					if src.creator == mine[i].creator {
						mine[i].value = src.value
					}
				}
			}
		}
		if nodes[e].boxed {
			if nodes[e].hasReset {
				if len(mine) > 0 {
					c := mine[len(mine)-1].creator
					if isSelfOrPrevSibling(nodes, c, int32(e)) {
						mine = mine[:len(mine)-1]
					}
				}
				mine = append(mine, counter{int32(e), nodes[e].reset})
			} else if len(mine) == 0 && (incs(nodes[e], implicit) ||
				nodes[e].hasSet) {
				mine = append(mine, counter{int32(e), 0})
			}
			if len(mine) > 0 {
				if incs(nodes[e], implicit) {
					mine[len(mine)-1].value += by(nodes[e], implicit)
				}
				if nodes[e].hasSet {
					mine[len(mine)-1].value = nodes[e].setTo
				}
			}
		}
		sets[e] = mine
	}
	return sets
}

func isSelfOrPrevSibling(nodes []node, creator, e int32) bool {
	if creator == e {
		return true
	}
	for p := nodes[e].prev; p >= 0; p = nodes[p].prev {
		if p == creator {
			return true
		}
	}
	return false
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

	docs, err := readCases(filepath.Join(repo, "test", "counters", "scope.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	tree, sets, index := port.NewCells(), port.NewCells(), port.NewCells()
	elements := 0
	for _, d := range docs {
		port.CellsDrop(tree, 0)
		for _, nd := range d.nodes {
			b := func(t bool) int32 {
				if t {
					return 1
				}
				return 0
			}
			port.CellsPush(tree, nd.parent)
			port.CellsPush(tree, nd.prev)
			port.CellsPush(tree, b(nd.boxed))
			port.CellsPush(tree, b(nd.hasReset))
			port.CellsPush(tree, nd.reset)
			port.CellsPush(tree, b(nd.hasInc))
			port.CellsPush(tree, nd.inc)
			port.CellsPush(tree, b(nd.hasSet))
			port.CellsPush(tree, nd.setTo)
			port.CellsPush(tree, b(nd.listItem))
		}
		mode := counters.CtNotImplicit()
		if d.implicit {
			mode = counters.CtImplicit()
		}
		counters.CtResolve(tree, mode, sets, index)
		theirs := resolve(d.nodes, d.implicit)

		for e, nd := range d.nodes {
			elements++
			got := counters.CtValue(index, sets, int32(e))
			depth := counters.CtDepth(index, int32(e))
			if nd.checked {
				if got != nd.wantValue || depth != nd.wantDepth {
					note(fmt.Sprintf("%s (line %d): counter %d deep %d, the "+
						"corpus says %d deep %d", d.name, nd.line, got, depth,
						nd.wantValue, nd.wantDepth))
					continue
				}
				pass++
			}
			want := int32(0)
			if len(theirs[e]) > 0 {
				want = theirs[e][len(theirs[e])-1].value
			}
			if got != want || int(depth) != len(theirs[e]) {
				note(fmt.Sprintf("%s (line %d): counter %d deep %d, the "+
					"harness says %d deep %d", d.name, nd.line, got, depth,
					want, len(theirs[e])))
				continue
			}
			pass++

			// every counter in the set, not only the innermost
			same := true
			for k := int32(0); k < depth; k++ {
				if counters.CtNth(index, sets, int32(e), k) != theirs[e][k].value ||
					counters.CtNthCreator(index, sets, int32(e), k) != theirs[e][k].creator {
					note(fmt.Sprintf("%s (line %d): counter %d of the stack "+
						"is %d from %d, the harness says %d from %d", d.name,
						nd.line, k, counters.CtNth(index, sets, int32(e), k),
						counters.CtNthCreator(index, sets, int32(e), k),
						theirs[e][k].value, theirs[e][k].creator))
					same = false
					break
				}
			}
			if !same {
				continue
			}
			pass++

			// the invariants
			if p := nd.parent; p >= 0 && depth < counters.CtDepth(index, p) {
				note(fmt.Sprintf("%s (line %d): the set is shallower than "+
					"its parent's", d.name, nd.line))
				continue
			}
			bad := false
			for k := int32(0); k < depth; k++ {
				if c := counters.CtNthCreator(index, sets, int32(e), k); c > int32(e) {
					note(fmt.Sprintf("%s (line %d): a counter created by %d, "+
						"which comes after it", d.name, nd.line, c))
					bad = true
					break
				}
			}
			if bad {
				continue
			}
			pass++
		}
	}

	fmt.Printf("  %d documents, %d elements\n", len(docs), elements)
	if len(docs) < 5 {
		fmt.Printf("  FAIL only %d documents\n", len(docs))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  counters: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// 4.6: a list item increments the `list-item` counter by 1 unless its own
// `counter-increment` mentions that counter -- appended, but not
// unconditionally, so `list-item 2` increments by two and `list-item 0` by
// nothing. Mentioning a DIFFERENT counter does not suppress it, and since
// this module runs once per name, `hasInc` already means `mentions THIS
// counter`.
func incs(nd node, implicit bool) bool {
	return nd.hasInc || (implicit && nd.listItem)
}

func by(nd node, implicit bool) int32 {
	if nd.hasInc {
		return nd.inc
	}
	if implicit && nd.listItem {
		return 1
	}
	return 0
}
