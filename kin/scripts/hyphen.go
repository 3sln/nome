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

	"nome/hyphdefaults"
	"nome/hyphen"
	"nome/port"
)

func main() {
	verbose := len(os.Args) > 4 && os.Args[4] == "-v"
	// English is built in; the other ten are the bundled registry (B15),
	// whose dictionaries keep the numbers 1 to 10 they had as built-ins.
	bundled := port.NewBytes()
	hyphdefaults.HdPack(bundled)
	reg := bundled.V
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

	word, dotted, out, alt := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	// A break is its letter count, and `+letters` where a non-standard
	// pattern adds letters before the hyphen.
	answer := func() []string {
		var got []string
		for i := int32(0); i < port.CellsLen(out); i++ {
			s := strconv.Itoa(int(port.CellsAt(out, i)))
			if a := port.CellsAt(alt, i); a >= 0 {
				s += "+"
				for k := int32(0); k < hyphen.HyAltLength(reg, a); k++ {
					s += string(rune(hyphen.HyAltLetter(reg, a, k)))
				}
			}
			got = append(got, s)
		}
		if port.CellsLen(alt) != port.CellsLen(out) {
			got = append(got, "alt-length-mismatch")
		}
		return got
	}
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
		if int(hyphen.HyLeft(reg, int32(dictionary))) != left || int(hyphen.HyRight(reg, int32(dictionary))) != right {
			note(fmt.Sprintf("dictionary %d has incorrect minima for %s", dictionary, w))
			continue
		}
		var want []string
		if len(parts) == 5 {
			for _, p := range strings.Split(parts[4], ",") {
				if _, err := strconv.Atoi(strings.SplitN(p, "+", 2)[0]); err != nil {
					fmt.Printf("  FAIL %q: %v\n", line, err)
					os.Exit(1)
				}
				want = append(want, p)
			}
		}

		fill := func(s string) {
			port.CellsDrop(word, 0)
			for _, r := range s {
				port.CellsPush(word, int32(r))
			}
		}
		fill(w)
		hyphen.HyBreaksIn(reg, word, dotted, out, alt, int32(left), int32(right), int32(dictionary))
		got := answer()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			note(fmt.Sprintf("dictionary %d, %s: %v, oracle says %v", dictionary, w, got, want))
			continue
		}
		pass++

		// the limits hold whatever the patterns say
		bad := false
		for i := int32(0); i < port.CellsLen(out); i++ {
			p := port.CellsAt(out, i)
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
		capital := unicode.ToUpper(first)
		if hyphen.HyTurkic(reg, int32(dictionary)) == 1 {
			// Turkish capitals: i is İ and ı is I (D1363).
			capital = unicode.TurkishCase.ToUpper(first)
		}
		fill(string(capital) + w[size:])
		hyphen.HyBreaksIn(reg, word, dotted, out, alt, int32(left), int32(right), int32(dictionary))
		upper := answer()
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
