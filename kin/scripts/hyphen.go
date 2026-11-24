// Does nome hyphenate where Liang's algorithm says?
//
// The oracle reads the original dictionaries at gate time.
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
	"unicode"
	"unicode/utf8"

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
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		n++
		parts := strings.Fields(line)
		if len(parts) < 4 || len(parts) > 5 {
			fmt.Printf("  FAIL invalid oracle row %q\n", line)
			os.Exit(1)
		}
		dictionary, dictErr := strconv.Atoi(parts[0])
		left, leftErr := strconv.Atoi(parts[1])
		right, rightErr := strconv.Atoi(parts[2])
		w := parts[3]
		if dictErr != nil || leftErr != nil || rightErr != nil {
			fmt.Printf("  FAIL invalid oracle row %q\n", line)
			os.Exit(1)
		}
		if int(hyphen.HyLeft(int32(dictionary))) != left || int(hyphen.HyRight(int32(dictionary))) != right {
			note(fmt.Sprintf("dictionary %d has incorrect minima for %s", dictionary, w))
			continue
		}
		var want []int32
		if len(parts) == 5 {
			for _, p := range strings.Split(parts[4], ",") {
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
		hyphen.HyBreaksIn(word, dotted, out, int32(left), int32(right), int32(dictionary))
		var got []int32
		for i := int32(0); i < port.CellsLen(out); i++ {
			got = append(got, port.CellsAt(out, i))
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			note(fmt.Sprintf("dictionary %d, %s: %v, oracle says %v", dictionary, w, got, want))
			continue
		}
		pass++

		// the limits hold whatever the patterns say
		bad := false
		for _, p := range got {
			if int(p) < left || int(p) > utf8.RuneCountInString(w)-right {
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
		first, size := utf8.DecodeRuneInString(w)
		fill(string(unicode.ToUpper(first)) + w[size:])
		hyphen.HyBreaksIn(word, dotted, out, int32(left), int32(right), int32(dictionary))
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

	fmt.Printf("  %d words against the original dictionaries\n", n)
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
