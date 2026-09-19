// `ethiopic-numeric`, css-counter-styles-3 7.2.
//
// Ethiopic numerals group the decimal digits in PAIRS and mark the groups
// rather than the digits, and the two marking rules are not symmetric:
//
//   6. For each group with an ODD index [...] EXCEPT GROUPS WHICH ORIGINALLY
//      HAD A VALUE OF ZERO, append ፻.
//   7. For each group with an EVEN index [...] except the group with index
//      0, append ፼.
//
// Step 6 spares a zero group and step 7 does not. That asymmetry is the
// whole of what makes the style hard, and the corpus reaches it.
//
// THE SPECIFICATION WORKS THREE EXAMPLES AND ONE OF THEM DOES NOT FIT.
// 780100000092 needs six groups and so a counter value past i32, which
// SPEC 7 does not have. The gate checks the two that fit, reads them out of
// the vendored source rather than a corpus, and says how many it found --
// so the day counters grow wider, the third stops being skipped silently.
//
// Alongside that: a second implementation of the grouping, and the property
// that no representation is ever empty for a value the style accepts.
package main

import (
	"bufio"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/ethiopic"
	"nome/port"
)

var tagRe = regexp.MustCompile(`<[^>]+>`)

func format(v int32) (string, bool) {
	out := port.NewCells()
	if ethiopic.EzFormat(v, out) != 1 {
		return "", false
	}
	var sb strings.Builder
	for i := int32(0); i < port.CellsLen(out); i++ {
		sb.WriteRune(rune(port.CellsAt(out, i)))
	}
	return sb.String(), true
}

// A SECOND IMPLEMENTATION of the eight steps, built as a list of groups
// rather than walked downward from the most significant one.
func second(n int32) string {
	if n < 1 {
		return ""
	}
	if n == 1 {
		return string(rune(ethiopic.EzUnit(1)))
	}
	var groups []int32
	for v := n; v > 0; v /= 100 {
		groups = append(groups, v%100)
	}
	var sb strings.Builder
	for g := len(groups) - 1; g >= 0; g-- {
		v := groups[g]
		bare := v == 0 || (g == len(groups)-1 && v == 1) || (g%2 == 1 && v == 1)
		if !bare {
			if v/10 > 0 {
				sb.WriteRune(rune(ethiopic.EzTen(v / 10)))
			}
			if v%10 > 0 {
				sb.WriteRune(rune(ethiopic.EzUnit(v % 10)))
			}
		}
		if g%2 == 1 && v != 0 {
			sb.WriteRune(rune(ethiopic.EzHundred()))
		}
		if g%2 == 0 && g > 0 {
			sb.WriteRune(rune(ethiopic.EzTenThousand()))
		}
	}
	return sb.String()
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	f, err := os.Open(filepath.Join(repo, "test", "counters", "ethiopic.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	rows := 0
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		fields := strings.Fields(s)
		v, err := strconv.Atoi(fields[0])
		if err != nil {
			note(fmt.Sprintf("line %d: %v", n, err))
			continue
		}
		rows++
		got, ok := format(int32(v))
		if fields[1] == "-" {
			if ok {
				note(fmt.Sprintf("%d was answered %q and should be refused",
					v, got))
			} else {
				pass++
			}
			continue
		}
		if !ok {
			note(fmt.Sprintf("%d was refused and should be %q", v, fields[1]))
		} else if got != fields[1] {
			note(fmt.Sprintf("%d is %q and the corpus says %q", v, got,
				fields[1]))
		} else {
			pass++
		}
	}
	f.Close()

	// 7.2's worked examples, read out of the vendored specification
	raw, err := os.ReadFile(filepath.Join(repo, "test", "counters",
		"css-counter-styles-3.html"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	text := html.UnescapeString(tagRe.ReplaceAllString(string(raw), ""))
	worked, skipped := 0, 0
	for _, m := range regexp.MustCompile(
		`The decimal number ([0-9]+), in ethiopic, is\s+(\S+)`).
		FindAllStringSubmatch(text, -1) {
		big, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			continue
		}
		if big > 2147483647 {
			skipped++
			continue
		}
		if got, ok := format(int32(big)); !ok || got != m[2] {
			note(fmt.Sprintf("7.2: %d is %q and the specification says %q",
				big, got, m[2]))
		} else {
			worked++
		}
	}
	if worked == 2 && skipped == 1 {
		pass++
	} else {
		note(fmt.Sprintf("7.2 worked %d examples and skipped %d; 2 and 1 "+
			"were expected", worked, skipped))
	}

	// the second implementation, and a representation for everything the
	// style accepts
	bad := ""
	for v := int32(1); v <= 300000 && bad == ""; v++ {
		got, ok := format(v)
		if !ok {
			bad = fmt.Sprintf("%d was refused", v)
		} else if got == "" {
			bad = fmt.Sprintf("%d came out empty", v)
		} else if want := second(v); got != want {
			bad = fmt.Sprintf("%d is %q and the second implementation says "+
				"%q", v, got, want)
		}
	}
	for v := int32(-200); v <= 0 && bad == ""; v++ {
		if _, ok := format(v); ok {
			bad = fmt.Sprintf("%d was accepted", v)
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	fmt.Printf("  %d values, %d worked by 7.2 and %d past i32, 300000 "+
		"against a second implementation\n", rows, worked, skipped)
	if rows < 15 {
		fmt.Printf("  FAIL only %d values\n", rows)
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  ethiopic: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
