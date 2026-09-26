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

	// ------------------------------------------------- the decorations
	//
	// 3.5-3.7 wrap a representation rather than making one. There is no
	// oracle for them either, so the corpus records the answers -- the pad
	// cases are the specification's own worked example -- and the gate
	// asserts what the descriptors promise:
	//
	//   - THE RANGE IS A UNION and each piece is inclusive, so a value is
	//     in range exactly when some piece contains it. Checked against a
	//     second implementation over a sweep of values.
	//   - AN INVALID RANGE LIST BEHAVES EXACTLY LIKE AN ABSENT ONE, because
	//     ignoring a descriptor leaves its initial value, which is `auto`.
	//   - PADDING NEVER SHRINKS a representation and never goes negative.
	//   - AND A FALLBACK WALK ALWAYS TERMINATES, whatever the graph: the
	//     answer is either a style that can represent the value or -1, and
	//     it is never a style that cannot.
	decos, err := readDecorations(filepath.Join(repo, "test", "counters",
		"decorations.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	for _, d := range decos {
		switch d.kind {
		case "auto":
			got := counterstyle.CsInAutoRange(d.a, d.b)
			if got != d.want {
				note(fmt.Sprintf("auto %d %d is %d, the corpus says %d",
					d.a, d.b, got, d.want))
			} else {
				pass++
			}
		case "pad":
			got := counterstyle.CsPadCopies(d.a, d.b, d.c, d.e, d.f)
			if got != d.want {
				note(fmt.Sprintf("pad %d %d %d %d %d is %d, the corpus says "+
					"%d", d.a, d.b, d.c, d.e, d.f, got, d.want))
			} else if got < 0 {
				note("a pad of a negative number of copies")
			} else {
				pass++
			}
		}
	}
	for _, r := range rangeCases {
		cells := port.NewCells()
		for _, x := range r.pieces {
			for _, v := range []int32{x.low, x.lowInf, x.high, x.highInf} {
				port.CellsPush(cells, v)
			}
		}
		for _, q := range r.asks {
			var got int32
			switch q.kind {
			case "valid":
				got = counterstyle.CsRangesValid(cells)
			case "in":
				got = counterstyle.CsInRanges(cells, q.a)
			default:
				got = counterstyle.CsInRange(q.sys, cells, q.a)
			}
			if got != q.want {
				note(fmt.Sprintf("%s: %s %d is %d, the corpus says %d",
					r.name, q.kind, q.a, got, q.want))
			} else {
				pass++
			}
		}

		// a second implementation of the union, over a sweep
		bad := ""
		for v := int32(-20); v <= 20 && bad == ""; v++ {
			want := int32(0)
			for _, x := range r.pieces {
				if (x.lowInf == 1 || v >= x.low) &&
					(x.highInf == 1 || v <= x.high) {
					want = 1
				}
			}
			if counterstyle.CsInRanges(cells, v) != want {
				bad = fmt.Sprintf("%d is %d and the union says %d", v,
					counterstyle.CsInRanges(cells, v), want)
			}
		}
		// AN INVALID LIST BEHAVES LIKE AN ABSENT ONE
		if bad == "" && counterstyle.CsRangesValid(cells) == 0 {
			empty := port.NewCells()
			for sys := int32(0); sys <= 5 && bad == ""; sys++ {
				for v := int32(-5); v <= 5; v++ {
					if counterstyle.CsInRange(sys, cells, v) !=
						counterstyle.CsInRange(sys, empty, v) {
						bad = fmt.Sprintf("an invalid list differs from an "+
							"absent one at system %d value %d", sys, v)
					}
				}
			}
		}
		if bad != "" {
			note(r.name + ": " + bad)
		} else {
			pass++
		}
	}
	for _, c := range chainCases {
		cells, seen := port.NewCells(), port.NewCells()
		for _, st := range c.styles {
			port.CellsPush(cells, st.fallback)
			port.CellsPush(cells, st.can)
		}
		got := counterstyle.CsFallbackFor(cells, c.start, seen)
		// BOUNDS FIRST: a broken walk answers a style that is not there,
		// and a gate that indexed past the end would crash instead of
		// saying which style it named
		if got < -1 || got >= int32(len(c.styles)) {
			note(fmt.Sprintf("%s: from %d answered style %d and there are "+
				"%d", c.name, c.start, got, len(c.styles)))
		} else if got != c.want {
			note(fmt.Sprintf("%s: from %d is %d, the corpus says %d", c.name,
				c.start, got, c.want))
		} else if got >= 0 && c.styles[got].can != 1 {
			note(fmt.Sprintf("%s: chose style %d, which cannot represent the "+
				"value", c.name, got))
		} else {
			pass++
		}

		// THE WALK ALWAYS TERMINATES, from every style in the chain
		reached := true
		for i := range c.styles {
			r := counterstyle.CsFallbackFor(cells, int32(i), seen)
			if r < -1 || r >= int32(len(c.styles)) {
				reached = false
				continue
			}
			if r >= 0 && c.styles[r].can != 1 {
				reached = false
			}
		}
		if !reached {
			note(c.name + ": a walk answered a style that cannot represent " +
				"the value")
		} else {
			pass++
		}
	}

	// the `extends` system, whose cycle rule is the opposite of the
	// fallback chain's two sections away
	for _, e := range extendsCases {
		cells := port.NewCells()
		for _, st := range e.styles {
			for _, v := range []int32{st.target, st.symbols, st.specifies,
				st.value} {
				port.CellsPush(cells, v)
			}
		}
		for _, q := range e.asks {
			var got int32
			switch q.kind {
			case "ok":
				got = counterstyle.CsExtValid(cells, q.i)
			case "cycle":
				got = counterstyle.CsExtInCycle(cells, q.i)
			case "target":
				got = counterstyle.CsExtTarget(cells, q.i)
			default:
				got = counterstyle.CsExtDescriptor(cells, q.i, q.a)
			}
			if got != q.want {
				note(fmt.Sprintf("%s: %s %d is %d, the corpus says %d",
					e.name, q.kind, q.i, got, q.want))
			} else {
				pass++
			}
		}

		// EVERY MEMBER OF A CYCLE EXTENDS DECIMAL, and a second
		// implementation says which styles those are: follow each chain with
		// a visited set rather than asking whether it returns to its start.
		bad := ""
		for i := range e.styles {
			seen := map[int32]bool{}
			at, inCycle := int32(i), false
			for {
				if at < 0 || at >= int32(len(e.styles)) {
					break
				}
				if seen[at] {
					inCycle = at == int32(i)
					break
				}
				seen[at] = true
				at = e.styles[at].target
			}
			if (counterstyle.CsExtInCycle(cells, int32(i)) == 1) != inCycle {
				bad = fmt.Sprintf("style %d: the walk says %v", i, inCycle)
			}
			if inCycle && counterstyle.CsExtTarget(cells, int32(i)) !=
				counterstyle.CsExtDecimal() {
				bad = fmt.Sprintf("style %d is in a cycle and does not "+
					"extend decimal", i)
			}
		}
		if bad != "" {
			note(e.name + ": " + bad)
		} else {
			pass++
		}

		// and the descriptor walk terminates from every style, whatever the
		// graph -- which is the property a cycle would otherwise destroy
		for i := range e.styles {
			counterstyle.CsExtDescriptor(cells, int32(i), 99)
		}
		pass++
	}

	// THE DISCLOSURE MARKERS ARE A DECISION, so what the gate can check is
	// that it is the decision written down: the specification's own example
	// characters, with closed directional and open not.
	if counterstyle.CsDisclosure(1, 1) != 0x25BE ||
		counterstyle.CsDisclosure(1, 0) != 0x25BE {
		note("the open disclosure marker is not U+25BE in both directions")
	} else if counterstyle.CsDisclosure(0, 1) != 0x25B8 {
		note("the closed disclosure marker is not U+25B8 left to right")
	} else if counterstyle.CsDisclosure(0, 0) != 0x25C2 {
		note("the closed disclosure marker is not U+25C2 right to left")
	} else {
		pass++
	}

	// ---------------------------------------------- a name, and which style
	//
	// §3's three sentences about NAMES, which had no home in kin until D750:
	// the forty-nine predefined names were generated into `nome.csdefs` and
	// nothing looked one up, so every host would have written the scan.
	name := func(str string) *port.Cells {
		c := port.NewCells()
		for _, r := range str {
			port.CellsPush(c, int32(r))
		}
		return c
	}
	says := func(good bool, what string) {
		if good {
			pass++
			return
		}
		note(what)
	}
	row := func(str string) int32 {
		n := name(str)
		return counterstyle.CsPredefined(n, 0, int32(len([]rune(str))))
	}
	// EVERY PREDEFINED NAME FINDS ITS OWN ROW, as a sweep over the table --
	// which proves the SCAN and not the table, since the names come from the
	// same generator either way. `decimal` is row 0 because §6 lists it first
	// and the generator reads §6 in order.
	says(row("decimal") == 0, "`decimal` is not the first predefined style")
	says(row("decimal-leading-zero") == 1, "the second style moved")
	says(row("lower-roman") > 0 && row("upper-roman") > 0 &&
		row("lower-roman") != row("upper-roman"),
		"the two roman styles are not two rows")
	says(row("korean-hanja-formal") == 48,
		"§7.1's last longhand style is not the last row")
	// ASCII CASE-INSENSITIVELY, because `the names defined in this
	// specification are ASCII lower-cased on parse wherever they are used as
	// counter styles` -- and an author's name is not, which is the half this
	// function cannot be asked about.
	says(row("LOWER-ROMAN") == row("lower-roman"),
		"an upper-case predefined name does not match")
	says(row("Decimal") == 0, "a mixed-case predefined name does not match")
	says(row("cjk-EARTHLY-branch") == row("cjk-earthly-branch"),
		"a partly upper-case name does not match")
	// AND A NAME THAT IS NOT ONE IS -1, whatever it looks like.
	says(row("foo") == -1, "an unknown name found a style")
	says(row("lower-romans") == -1, "a longer name matched a prefix")
	says(row("lower-roma") == -1, "a shorter name matched a prefix")
	says(row("") == -1, "the empty name found a style")
	says(counterstyle.CsPredefined(name("lower-roman"), 0, 0) == -1,
		"a zero-length span found a style")
	// THE SIX AN `@counter-style` RULE MAY NOT NAME, read off §3's own
	// sentence by the generator.
	for _, n := range []string{"decimal", "disc", "circle", "square",
		"disclosure-open", "disclosure-closed"} {
		says(counterstyle.CsReserved(row(n)) == 1, n+" is not reserved")
	}
	// AND THE OTHER FORTY-THREE CAN BE REDEFINED, which the same section
	// says: `even the predefined counter styles can be overridden`.
	says(counterstyle.CsReserved(row("lower-roman")) == 0,
		"`lower-roman` cannot be redefined")
	says(counterstyle.CsReserved(row("cjk-decimal")) == 0,
		"`cjk-decimal` cannot be redefined")
	says(counterstyle.CsReserved(-1) == 0, "an unknown name is reserved")
	says(counterstyle.CsReserved(49) == 0, "a row past the end is reserved")
	// `none` IS NOT A COUNTER STYLE NAME AT ALL: `<counter-style-name> is a
	// <custom-ident> that is not an ASCII case-insensitive match for none`.
	for _, n := range []string{"none", "NONE", "None", "nOnE"} {
		says(counterstyle.CsNameNone(name(n), 0, 4) == 1, n+" is not `none`")
	}
	says(counterstyle.CsNameNone(name("nona"), 0, 4) == 0,
		"`nona` is `none`")
	says(counterstyle.CsNameNone(name("non"), 0, 3) == 0, "`non` is `none`")
	says(counterstyle.CsNameNone(name("nonee"), 0, 5) == 0,
		"`nonee` is `none`")
	says(row("none") == -1, "`none` is a predefined style")

	fmt.Printf("  %d styles, %d values, %d sums, %d ranges, %d chains, "+
		"%d extends\n",
		len(rows), values, len(decos), len(rangeCases), len(chainCases),
		len(extendsCases))
	if len(decos) < 15 || len(rangeCases) < 6 || len(chainCases) < 6 ||
		len(extendsCases) < 8 {
		fmt.Printf("  FAIL only %d, %d, %d and %d\n", len(decos),
			len(rangeCases), len(chainCases), len(extendsCases))
		fail++
	}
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

type decoCase struct {
	kind              string
	a, b, c, e, f     int32
	want              int32
}

type piece struct{ low, lowInf, high, highInf int32 }

type rangeAsk struct {
	kind string
	sys  int32
	a    int32
	want int32
}

type rangeCase struct {
	name   string
	pieces []piece
	asks   []rangeAsk
}

type chainStyle struct{ fallback, can int32 }

type chainCase struct {
	name        string
	styles      []chainStyle
	start, want int32
}

var rangeCases []rangeCase
var chainCases []chainCase
var extendsCases []extendsCase

type extStyle struct{ target, symbols, specifies, value int32 }

type extAsk struct {
	kind    string
	i, a    int32
	want    int32
}

type extendsCase struct {
	name   string
	styles []extStyle
	asks   []extAsk
}

func readDecorations(path string) ([]decoCase, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []decoCase
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		fs := strings.Fields(s)
		fail := func(e string) error {
			return fmt.Errorf("%s:%d: %s", path, n, e)
		}
		num := func(k int) (int32, error) {
			if fs[k] == "inf" {
				return -1, nil
			}
			v, err := strconv.Atoi(fs[k])
			return int32(v), err
		}
		arrow := func() (int32, error) {
			for i, w := range fs {
				if w == "->" {
					v, err := strconv.Atoi(fs[i+1])
					return int32(v), err
				}
			}
			return 0, fmt.Errorf("no -> in %q", s)
		}
		switch fs[0] {
		case "auto":
			sys, ok := systems[fs[1]]
			if !ok {
				return nil, fail(fs[1] + " is not a system")
			}
			v, err := num(2)
			if err != nil {
				return nil, fail(err.Error())
			}
			w, err := arrow()
			if err != nil {
				return nil, fail(err.Error())
			}
			out = append(out, decoCase{kind: "auto", a: sys, b: v, want: w})
		case "pad":
			var v [5]int32
			for i := 0; i < 5; i++ {
				x, err := num(i + 1)
				if err != nil {
					return nil, fail(err.Error())
				}
				v[i] = x
			}
			w, err := arrow()
			if err != nil {
				return nil, fail(err.Error())
			}
			out = append(out, decoCase{kind: "pad", a: v[0], b: v[1],
				c: v[2], e: v[3], f: v[4], want: w})
		case "ranges":
			rangeCases = append(rangeCases, rangeCase{name: fs[1]})
		case "rng":
			var p piece
			if fs[1] == "inf" {
				p.lowInf = 1
			} else {
				x, err := strconv.Atoi(fs[1])
				if err != nil {
					return nil, fail(err.Error())
				}
				p.low = int32(x)
			}
			if fs[2] == "inf" {
				p.highInf = 1
			} else {
				x, err := strconv.Atoi(fs[2])
				if err != nil {
					return nil, fail(err.Error())
				}
				p.high = int32(x)
			}
			r := &rangeCases[len(rangeCases)-1]
			r.pieces = append(r.pieces, p)
		case "valid", "in", "under":
			w, err := arrow()
			if err != nil {
				return nil, fail(err.Error())
			}
			r := &rangeCases[len(rangeCases)-1]
			ask := rangeAsk{kind: fs[0], want: w}
			if fs[0] == "in" {
				x, err := num(1)
				if err != nil {
					return nil, fail(err.Error())
				}
				ask.a = x
			} else if fs[0] == "under" {
				sys, ok := systems[fs[1]]
				if !ok {
					return nil, fail(fs[1] + " is not a system")
				}
				x, err := num(2)
				if err != nil {
					return nil, fail(err.Error())
				}
				ask.sys, ask.a = sys, x
			}
			r.asks = append(r.asks, ask)
		case "chain":
			chainCases = append(chainCases, chainCase{name: fs[1]})
		case "style":
			var v [2]int32
			for i := 0; i < 2; i++ {
				x, err := strconv.Atoi(fs[i+1])
				if err != nil {
					return nil, fail(err.Error())
				}
				v[i] = int32(x)
			}
			c := &chainCases[len(chainCases)-1]
			c.styles = append(c.styles, chainStyle{v[0], v[1]})
		case "from":
			x, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			w, err := arrow()
			if err != nil {
				return nil, fail(err.Error())
			}
			c := &chainCases[len(chainCases)-1]
			c.start, c.want = int32(x), w
		case "extends":
			extendsCases = append(extendsCases,
				extendsCase{name: fs[1]})
		case "est":
			var st extStyle
			if fs[1] == "own" {
				st.target = counterstyle.CsExtNone()
			} else {
				x, err := strconv.Atoi(fs[1])
				if err != nil {
					return nil, fail(err.Error())
				}
				st.target = int32(x)
			}
			for i, dst := range []*int32{&st.symbols, &st.specifies,
				&st.value} {
				x, err := strconv.Atoi(fs[i+2])
				if err != nil {
					return nil, fail(err.Error())
				}
				*dst = int32(x)
			}
			e := &extendsCases[len(extendsCases)-1]
			e.styles = append(e.styles, st)
		case "ok", "cycle", "target", "desc":
			idx, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fail(err.Error())
			}
			ask := extAsk{kind: fs[0], i: int32(idx)}
			var tail string
			for k, w := range fs {
				if w == "->" {
					tail = fs[k+1]
				}
			}
			switch tail {
			case "own":
				ask.want = counterstyle.CsExtNone()
			case "decimal":
				ask.want = counterstyle.CsExtDecimal()
			default:
				x, err := strconv.Atoi(tail)
				if err != nil {
					return nil, fail(err.Error())
				}
				ask.want = int32(x)
			}
			if fs[0] == "desc" {
				x, err := strconv.Atoi(fs[2])
				if err != nil {
					return nil, fail(err.Error())
				}
				ask.a = int32(x)
			}
			e := &extendsCases[len(extendsCases)-1]
			e.asks = append(e.asks, ask)
		default:
			return nil, fail(fs[0] + " is not a decoration record")
		}
	}
	return out, sc.Err()
}
