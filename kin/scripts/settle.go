// Does nome settle a fixpoint, notice an oscillation, and break the tie the
// way it says it does?
//
// THERE IS NO SPECIFICATION TO QUOTE. SPEC §2.2 requires a tie-break and does
// not choose one; the project chose the smallest state in the cycle under a
// lexicographic order. So this gate does not check that the answer is right
// in some external sense -- there is no such sense -- it checks that the rule
// is followed and that it has the property the rule was chosen FOR:
//
//	THE ANSWER DOES NOT DEPEND ON WHERE THE CYCLE WAS NOTICED.
//
// Which is tested by rotating every cycle: the same cycle entered at each of
// its members must give the same winning STATE. That is the one thing a
// tie-break has to do, and `keep whatever the loop is holding` fails it.
package main

import (
	"fmt"
	"os"

	"nome/port"
	"nome/settle"
)

func push(h *port.Cells, state []int32) {
	s := port.NewCells()
	for _, v := range state {
		port.CellsPush(s, v)
	}
	settle.SePush(h, s, int32(len(state)))
}

func history(width int32, states ...[]int32) *port.Cells {
	h := port.NewCells()
	for _, s := range states {
		push(h, s)
	}
	return h
}

func stateAt(h *port.Cells, width, round int32) []int32 {
	var out []int32
	for i := int32(0); i < width; i++ {
		out = append(out, port.CellsAt(h, round*width+i))
	}
	return out
}

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	const (
		running = 0
		settled = 1
		cycling = 2
	)

	// --- the cases, each a history and what it should be
	type row struct {
		name   string
		width  int32
		states [][]int32
		status int32
		winner []int32 // the winning STATE, not the round
		repeat int32   // which round the last one repeats, or -1
	}
	rows := []row{
		{"nothing yet", 2, [][]int32{{1, 2}}, running, []int32{1, 2}, -1},
		{"still moving", 2, [][]int32{{1, 2}, {3, 4}}, running, []int32{3, 4}, -1},
		{"settled at once", 2, [][]int32{{1, 2}, {1, 2}}, settled, []int32{1, 2}, 0},
		{"settled after three", 1, [][]int32{{5}, {7}, {9}, {9}}, settled,
			[]int32{9}, 2},
		{"a two-cycle", 1, [][]int32{{5}, {7}, {5}}, cycling, []int32{5}, 0},
		{"a two-cycle the other way round", 1, [][]int32{{7}, {5}, {7}},
			cycling, []int32{5}, 0},
		{"a three-cycle", 1, [][]int32{{9}, {4}, {6}, {9}}, cycling,
			[]int32{4}, 0},
		{"a cycle after a run-up", 1, [][]int32{{1}, {2}, {8}, {6}, {8}},
			cycling, []int32{6}, 2},
		{"a cycle on the second cell", 2,
			[][]int32{{3, 9}, {3, 4}, {3, 9}}, cycling, []int32{3, 4}, 0},
		{"a wide state settles", 3,
			[][]int32{{1, 2, 3}, {1, 2, 4}, {1, 2, 4}}, settled,
			[]int32{1, 2, 4}, 1},
		// THE SAME CYCLE SEEN TWICE. The last round repeats round 1 and
		// round 3; `se-repeat-of` must answer the EARLIER, so that the cycle
		// it names is the whole cycle and not half of it.
		{"a cycle gone round twice", 1,
			[][]int32{{0}, {5}, {7}, {5}, {7}, {5}}, cycling, []int32{5}, 1},
	}

	for _, r := range rows {
		h := history(r.width, r.states...)
		got := settle.SeStatus(h, r.width)
		if got != r.status {
			note(fmt.Sprintf("%s: status %d, expected %d", r.name, got, r.status))
			continue
		}
		pass++
		// `se-repeat-of` is a contract of its own: the EARLIEST round the
		// last one repeats. The winning state is the same either way when a
		// cycle is seen twice -- it is the same cycle -- so nothing else
		// here would notice it taking the later one.
		if got := settle.SeRepeatOf(h, r.width); got != r.repeat {
			note(fmt.Sprintf("%s: repeats round %d, expected %d", r.name,
				got, r.repeat))
			continue
		}
		pass++
		w := settle.SeWinner(h, r.width)
		if w < 0 {
			note(fmt.Sprintf("%s: no winner", r.name))
			continue
		}
		if fmt.Sprint(stateAt(h, r.width, w)) != fmt.Sprint(r.winner) {
			note(fmt.Sprintf("%s: the winner is %v, expected %v", r.name,
				stateAt(h, r.width, w), r.winner))
			continue
		}
		pass++
	}

	// --- THE PROPERTY THE RULE EXISTS FOR: rotating a cycle does not move
	// the answer. Every cycle of every length up to five, over states drawn
	// from a small alphabet, entered at each of its members.
	cycles := [][][]int32{
		{{1}, {2}},
		{{2}, {1}},
		{{5}, {3}, {4}},
		{{1}, {9}, {0}, {7}},
		{{4, 1}, {2, 8}, {4, 0}},
		{{7, 7}, {7, 6}, {6, 9}, {7, 8}},
	}
	for _, cyc := range cycles {
		width := int32(len(cyc[0]))
		var want []int32
		for _, s := range cyc {
			if want == nil || less(s, want) {
				want = s
			}
		}
		for start := 0; start < len(cyc); start++ {
			var states [][]int32
			for i := 0; i < len(cyc); i++ {
				states = append(states, cyc[(start+i)%len(cyc)])
			}
			states = append(states, cyc[start]) // the repeat that closes it
			h := history(width, states...)
			if settle.SeStatus(h, width) != cycling {
				note(fmt.Sprintf("a cycle entered at %d was not noticed", start))
				continue
			}
			w := settle.SeWinner(h, width)
			if fmt.Sprint(stateAt(h, width, w)) != fmt.Sprint(want) {
				note(fmt.Sprintf("a cycle entered at %d won with %v, and at "+
					"another entry it wins with %v", start,
					stateAt(h, width, w), want))
				continue
			}
			pass++
		}
	}

	// --- and the cap, which is a named error and not a silent stop
	limit := port.LimitOf(0) // lk-rounds, which is limit 0
	if limit < 3 {
		fmt.Printf("  FAIL the rounds limit is %d, too small to test\n", limit)
		os.Exit(1)
	}
	// a history that is still moving at the limit must breach
	moving := port.NewCells()
	for i := int32(0); i < limit; i++ {
		push(moving, []int32{i})
	}
	if !breaches(func() { settle.SeCheckCap(moving, 1) }) {
		note("a loop still moving at the cap did not breach")
	} else {
		pass++
	}
	// one round below the cap, still moving, must NOT breach: the limit is a
	// bound on rounds taken and not on rounds contemplated
	nearly := port.NewCells()
	for i := int32(0); i < limit-1; i++ {
		push(nearly, []int32{i})
	}
	if breaches(func() { settle.SeCheckCap(nearly, 1) }) {
		note("a loop one round below the cap breached")
	} else {
		pass++
	}
	// one that settled must not, however long it took
	done := port.NewCells()
	for i := int32(0); i < limit; i++ {
		push(done, []int32{0})
	}
	if breaches(func() { settle.SeCheckCap(done, 1) }) {
		note("a settled loop breached the cap")
	} else {
		pass++
	}
	// nor must one that is cycling: it has an answer
	cyc := port.NewCells()
	for i := int32(0); i < limit; i++ {
		push(cyc, []int32{i % 2})
	}
	if breaches(func() { settle.SeCheckCap(cyc, 1) }) {
		note("a cycling loop breached the cap, and it has an answer")
	} else {
		pass++
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  settle: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func less(a, b []int32) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func breaches(f func()) (did bool) {
	defer func() {
		if recover() != nil {
			did = true
		}
	}()
	f()
	return false
}
