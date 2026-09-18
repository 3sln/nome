// Does nome hyphenate where Liang's algorithm says?
//
// THE ORACLE IS `pyphen`, RUN RATHER THAN TRANSCRIBED: an independent
// implementation of the same algorithm over the SAME dictionary, so what is
// compared is the reading of eleven thousand patterns and not a list of
// answers recorded on the day this was written. It is the argument the
// shaping gate makes about `hb-shape` and the metrics gate about `hb-info`.
//
// Two invariants ride along, because an oracle says what and not why:
//
//   - a break is never closer to either end than the limits allow, whatever
//     the patterns say;
//   - the priorities are order-independent -- reading the patterns in any
//     order gives the same answer, which is what `highest wins` means and is
//     checked by asking for the points of the word and of the word with a
//     capital letter, which the algorithm folds away.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"nome/hyphen"
	"nome/port"
)

func main() {
	verbose := len(os.Args) > 4 && os.Args[4] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	f, err := os.Open(os.Args[2])
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	word, dotted, out := port.NewCells(), port.NewCells(), port.NewCells()
	const left, right = 2, 3
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		n++
		parts := strings.SplitN(line, " ", 2)
		w := parts[0]
		var want []int32
		if len(parts) > 1 && parts[1] != "" {
			for _, p := range strings.Split(parts[1], ",") {
				v, err := strconv.Atoi(p)
				if err != nil {
					fmt.Printf("  FAIL %q: %v\n", line, err)
					os.Exit(1)
				}
				want = append(want, int32(v))
			}
		}

		fill := func(s string) {
			port.CellsDrop(word, 0)
			for _, r := range s {
				port.CellsPush(word, int32(r))
			}
		}
		fill(w)
		hyphen.HyBreaks(word, dotted, out, left, right)
		var got []int32
		for i := int32(0); i < port.CellsLen(out); i++ {
			got = append(got, port.CellsAt(out, i))
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			note(fmt.Sprintf("%s: %v, pyphen says %v", w, got, want))
			continue
		}
		pass++

		// the limits hold whatever the patterns say
		bad := false
		for _, p := range got {
			if p < left || p > int32(len([]rune(w)))-right {
				note(fmt.Sprintf("%s: a break after %d letters, and the "+
					"limits are %d and %d", w, p, left, right))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++

		// and the case of the word makes no difference
		fill(strings.ToUpper(w[:1]) + w[1:])
		hyphen.HyBreaks(word, dotted, out, left, right)
		var upper []int32
		for i := int32(0); i < port.CellsLen(out); i++ {
			upper = append(upper, port.CellsAt(out, i))
		}
		if fmt.Sprint(upper) != fmt.Sprint(got) {
			note(fmt.Sprintf("%s: %v, and capitalised %v", w, got, upper))
			continue
		}
		pass++
	}
	if err := sc.Err(); err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("  %d words against pyphen\n", n)
	if n < 100 {
		fmt.Printf("  FAIL only %d words\n", n)
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  hyphen: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
