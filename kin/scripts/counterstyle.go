// Does nome turn a number into the representation css-counter-styles-3 says?
//
// The corpus records what each style answers for a list of values, taken from
// the specification's own examples and from numbering everyone already knows
// -- MMXXIV is not a matter of opinion. A second implementation here re-runs
// the six algorithms, and three invariants hold whatever the style is.
//
// AND DECIMAL HAS A REAL ORACLE. The numeric system over the ten digits is
// ordinary base ten, so every value is checked against the language's own
// integer formatting as well, which is the one place this gate can ask
// something that did not come from the same reading of the same paragraph.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/counterstyle"
	"nome/port"
)

type styleCase struct {
	name    string
	line    int
	system  int32
	symbols []string
	weights []int32
	first   int32
	negBefore, negAfter string
	values  []int32
	want    []string
}

var systems = map[string]int32{"cyclic": 0, "fixed": 1, "symbolic": 2,
	"alphabetic": 3, "numeric": 4, "additive": 5}

func readCases(path string) ([]styleCase, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []styleCase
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
		switch fs[0] {
		case "system":
			sys, ok := systems[fs[1]]
			if !ok {
				return nil, fmt.Errorf("%s:%d: no system %q", path, n, fs[1])
			}
			rows = append(rows, styleCase{name: name, line: n, system: sys,
				negBefore: "-"})
		case "symbols":
			rows[len(rows)-1].symbols = fs[1:]
		case "weights":
			r := &rows[len(rows)-1]
			for _, w := range fs[1:] {
				v, err := strconv.Atoi(w)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.weights = append(r.weights, int32(v))
			}
		case "first":
			v, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows[len(rows)-1].first = int32(v)
		case "negative":
			r := &rows[len(rows)-1]
			r.negBefore = fs[1]
			if len(fs) > 2 {
				r.negAfter = fs[2]
			}
		default:
			if len(fs) != 3 || fs[1] != "=" {
				return nil, fmt.Errorf("%s:%d: expected `<value> = <text>`",
					path, n)
			}
			v, err := strconv.Atoi(fs[0])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			r.values = append(r.values, int32(v))
			r.want = append(r.want, fs[2])
		}
	}
	return rows, sc.Err()
}

// --- the six systems, written a second time from §3.1

func usesNegative(system int32) bool { return system >= 2 }

func format2(c styleCase, value int32) (string, bool) {
	n := int32(len(c.symbols))
	if n == 0 {
		return "", false
	}
	if (c.system == 2 || c.system == 3) && value <= 0 {
		return "", false
	}
	sign, size := "", value
	var tail string
	if value < 0 && usesNegative(c.system) {
		sign, size, tail = c.negBefore, -value, c.negAfter
	}
	sym := func(i int32) string { return c.symbols[i] }
	var s string
	switch c.system {
	case 0: // cyclic
		at := (size - 1) % n
		if at < 0 {
			at += n
		}
		s = sym(at)
	case 1: // fixed
		at := size - c.first
		if at < 0 || at >= n {
			return "", false
		}
		s = sym(at)
	case 2: // symbolic
		at := (size - 1) % n
		s = strings.Repeat(sym(at), int((size-1)/n)+1)
	case 3: // alphabetic
		left := size
		for left != 0 {
			left--
			s = sym(left%n) + s
			left /= n
		}
	case 4: // numeric
		if size == 0 {
			s = sym(0)
			break
		}
		left := size
		for left != 0 {
			s = sym(left%n) + s
			left /= n
		}
	case 5: // additive
		left := size
		if size == 0 {
			for i := int32(0); i < n; i++ {
				if c.weights[i] == 0 {
					return sign + sym(i) + tail, true
				}
			}
			return "", false
		}
		for i := int32(0); i < n; i++ {
			w := c.weights[i]
			if w <= 0 || w > left {
				continue
			}
			s += strings.Repeat(sym(i), int(left/w))
			left -= w * (left / w)
		}
		if left != 0 {
			return "", false
		}
	}
	return sign + s + tail, true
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

	rows, err := readCases(filepath.Join(repo, "test", "counters", "runs.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	symbols, table := port.NewCells(), port.NewCells()
	out, stack := port.NewCells(), port.NewCells()
	values := 0
	for _, c := range rows {
		// the symbols, then the two negative ones past the end of them
		port.CellsDrop(symbols, 0)
		port.CellsDrop(table, 0)
		add := func(s string, weight int32) {
			port.CellsPush(table, port.CellsLen(symbols))
			port.CellsPush(table, int32(len([]rune(s))))
			port.CellsPush(table, weight)
			for _, r := range s {
				port.CellsPush(symbols, int32(r))
			}
		}
		for i, s := range c.symbols {
			w := int32(0)
			if i < len(c.weights) {
				w = c.weights[i]
			}
			add(s, w)
		}
		nsym := int32(len(c.symbols))
		negBefore, negAfter := int32(-1), int32(-1)
		if c.negBefore != "" {
			negBefore = nsym
			add(c.negBefore, 0)
		}
		if c.negAfter != "" {
			negAfter = port.CellsLen(table)/3
			add(c.negAfter, 0)
		}

		for i, v := range c.values {
			values++
			ok := counterstyle.CsFormat(c.system, symbols, table, nsym, v,
				c.first, negBefore, negAfter, out, stack)
			got := "(cannot)"
			if ok == 1 {
				var sb strings.Builder
				for k := int32(0); k < port.CellsLen(out); k++ {
					sb.WriteRune(rune(port.CellsAt(out, k)))
				}
				got = sb.String()
			}
			if got != c.want[i] {
				note(fmt.Sprintf("%s (line %d): %d is %q, the corpus says %q",
					c.name, c.line, v, got, c.want[i]))
				continue
			}
			pass++

			want, ok2 := format2(c, v)
			if !ok2 {
				want = "(cannot)"
			}
			if got != want {
				note(fmt.Sprintf("%s (line %d): %d is %q, the harness says "+
					"%q", c.name, c.line, v, got, want))
				continue
			}
			pass++

			// a representation that succeeded is never empty
			if ok == 1 && got == "" {
				note(fmt.Sprintf("%s (line %d): %d succeeded and wrote "+
					"nothing", c.name, c.line, v))
				continue
			}
			pass++
		}
	}

	// DECIMAL AGAINST THE LANGUAGE'S OWN FORMATTING, which is the one oracle
	// here that did not come from reading the same paragraph twice.
	port.CellsDrop(symbols, 0)
	port.CellsDrop(table, 0)
	for d := 0; d < 10; d++ {
		port.CellsPush(table, int32(d))
		port.CellsPush(table, 1)
		port.CellsPush(table, 0)
		port.CellsPush(symbols, int32('0'+d))
	}
	port.CellsPush(table, 10)
	port.CellsPush(table, 1)
	port.CellsPush(table, 0)
	port.CellsPush(symbols, int32('-'))
	for v := int32(-5000); v <= 5000; v++ {
		counterstyle.CsFormat(4, symbols, table, 10, v, 1, 10, -1, out, stack)
		var sb strings.Builder
		for k := int32(0); k < port.CellsLen(out); k++ {
			sb.WriteRune(rune(port.CellsAt(out, k)))
		}
		if sb.String() != strconv.Itoa(int(v)) {
			note(fmt.Sprintf("decimal: %d is %q", v, sb.String()))
			continue
		}
		pass++
	}

	fmt.Printf("  %d styles, %d values, and decimal against strconv\n",
		len(rows), values)
	if len(rows) < 8 {
		fmt.Printf("  FAIL only %d styles\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  counterstyle: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
