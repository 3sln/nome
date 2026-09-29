// css-counter-styles-3 6's forty-four predefined counter styles, as a table.
//
// THE TABLE IS GENERATED AND SO THE GATE READS THE SPECIFICATION AGAIN.
// D244's rule: a generated table checked against its own generator proves
// the generator consistent and nothing else, so this is a SECOND EXTRACTION,
// written separately in another language, and the two must agree on every
// style, every symbol and every code point.
//
// And agreeing on the extraction is not the same as being right, so the
// styles that have an INDEPENDENT ORACLE are formatted through
// `nome.counterstyle` and checked against it:
//
//   - `decimal` against the language's own integer formatting;
//   - `lower-alpha`, `upper-alpha`, `lower-latin` and `upper-latin` against
//     bijective base-26, which is what `alphabetic` means;
//   - `lower-roman` and `upper-roman` against an ordinary Roman-numeral
//     routine written here;
//   - and `decimal-leading-zero`, which exercises `extends` and `pad`
//     together -- the only rule in 6 that uses either.
package main

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/counterstyle"
	"nome/csdefs"
	"nome/port"
)

type style struct {
	name     string
	system   string
	symbols  [][]rune
	weights  []int32
	ranges   [][4]int32
	suffix   []rune
	hasSuf   bool
	padTo    int32
	padSym   []rune
	extends  string
	negative [][]rune
	fallback string
}

var tagRe = regexp.MustCompile(`<[^>]+>`)
var ruleRe = regexp.MustCompile(`(?s)@counter-style\s+([a-z0-9-]+)\s*\{(.*?)\n\s*\}`)
var declRe = regexp.MustCompile(`([a-z-]+)\s*:\s*([^;]*);`)
var commentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
var escRe = regexp.MustCompile(`\\([0-9A-Fa-f]{1,6})\s?`)

// A CSS string or escaped ident, as runes. Written from the grammar rather
// than copied from the generator, which is the point of the exercise.
func unescape(s string) []rune {
	var out []rune
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			r := []rune(s[i:])
			out = append(out, r[0])
			i += len(string(r[0]))
			continue
		}
		j, hexa := i+1, ""
		for j < len(s) && len(hexa) < 6 && strings.ContainsRune(
			"0123456789abcdefABCDEF", rune(s[j])) {
			hexa += string(s[j])
			j++
		}
		if hexa == "" {
			r := []rune(s[j:])
			out = append(out, r[0])
			i = j + len(string(r[0]))
			continue
		}
		if j < len(s) && s[j] == ' ' {
			j++
		}
		v, _ := strconv.ParseInt(hexa, 16, 32)
		out = append(out, rune(v))
		i = j
	}
	return out
}

func quoted(value string) [][]rune {
	var out [][]rune
	for _, piece := range splitTop(value) {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		if len(piece) >= 2 && (piece[0] == '"' || piece[0] == '\'') &&
			piece[len(piece)-1] == piece[0] {
			piece = piece[1 : len(piece)-1]
		}
		out = append(out, unescape(piece))
	}
	return out
}

// split on whitespace, but keep a quoted run together
func splitTop(value string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(value); i++ {
		c := value[i]
		if quote != 0 {
			cur.WriteByte(c)
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == ' ' || c == '\n' || c == '\t' {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func readSpec(path string) ([]style, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := html.UnescapeString(tagRe.ReplaceAllString(string(raw), ""))
	start := strings.Index(text, "@counter-style decimal {")
	end := strings.Index(text[start:], "Simplified Chinese")
	if start < 0 || end < 0 {
		return nil, fmt.Errorf("6 and 7.1 are not where they were")
	}
	var out []style
	for _, m := range ruleRe.FindAllStringSubmatch(text[start:start+end], -1) {
		st := style{name: m[1], padTo: 0}
		body := commentRe.ReplaceAllString(m[2], "")
		for _, d := range declRe.FindAllStringSubmatch(body, -1) {
			name, value := d[1], strings.TrimSpace(d[2])
			switch name {
			case "system":
				fields := strings.Fields(value)
				st.system = fields[0]
				if fields[0] == "extends" {
					st.extends = fields[1]
				}
			case "symbols":
				st.symbols = quoted(value)
				st.weights = make([]int32, len(st.symbols))
			case "additive-symbols":
				for _, tuple := range strings.Split(value, ",") {
					fields := strings.Fields(strings.TrimSpace(tuple))
					if len(fields) != 2 {
						return nil, fmt.Errorf("%s: %q", st.name, tuple)
					}
					v, err := strconv.Atoi(fields[0])
					if err != nil {
						return nil, err
					}
					// THE SYMBOL MAY BE QUOTED OR BARE. `armenian` writes
					// its escapes bare and `lower-armenian` writes the same
					// escapes inside double quotes, in adjacent rules.
					lit := fields[1]
					if len(lit) >= 2 && (lit[0] == '"' || lit[0] == '\'') &&
						lit[len(lit)-1] == lit[0] {
						lit = lit[1 : len(lit)-1]
					}
					st.symbols = append(st.symbols, unescape(lit))
					st.weights = append(st.weights, int32(v))
				}
			case "suffix":
				got := quoted(value)
				st.hasSuf = true
				if len(got) > 0 {
					st.suffix = got[0]
				}
			case "negative":
				st.negative = quoted(value)
			case "fallback":
				st.fallback = strings.TrimSpace(value)
			case "pad":
				fields := strings.Fields(value)
				v, err := strconv.Atoi(fields[0])
				if err != nil {
					return nil, err
				}
				st.padTo = int32(v)
				st.padSym = quoted(strings.Join(fields[1:], " "))[0]
			case "range":
				if value == "auto" {
					break
				}
				for _, part := range strings.Split(value, ",") {
					fields := strings.Fields(strings.TrimSpace(part))
					var r [4]int32
					if fields[0] == "infinite" {
						r[1] = 1
					} else {
						v, _ := strconv.Atoi(fields[0])
						r[0] = int32(v)
					}
					if fields[1] == "infinite" {
						r[3] = 1
					} else {
						v, _ := strconv.Atoi(fields[1])
						r[2] = int32(v)
					}
					st.ranges = append(st.ranges, r)
				}
			}
		}
		out = append(out, st)
	}
	return out, nil
}

var systemCode = map[string]int32{
	"cyclic": 0, "fixed": 1, "symbolic": 2, "alphabetic": 3,
	"numeric": 4, "additive": 5, "extends": -1,
}

// THE TABLE IS READ AS DATA, not through the accessors: those are kin-level
// and inline into whatever module refers to them, so a Go reader sees the
// flat arrays -- which is the right thing for a second opinion anyway.
// THE ROW WIDTH OF `cd-styles`, IN ONE PLACE, and it is 14 rather than 13
// because the table gained a field and this harness was not told. The generator
// knows the stride -- it inlines `csdefs.CdStyles[row*14+13]` at
// `counterstyle`'s call site -- and this file GUESSED it, so the day the row grew
// the gate began reading every row at an offset and reported `the table has 52
// styles and the specification 49`. 49 rows of 14 divided by 13 IS 52.
//
// THE GATE MIS-REPORTED, WHICH ITS OWN HEADER CALLS THE WORST OUTCOME: the
// failure named the TABLE and the fault was the arithmetic, so it sent a reader
// to count styles in a specification that was right all along. The check below
// is what makes that impossible to repeat.
const stride = 14

func styles(i, field int32) int32 { return csdefs.CdStyles[i*stride+field] }
func rows(i, field int32) int32   { return csdefs.CdRows[i*3+field] }
func ranges(i, field int32) int32 { return csdefs.CdRanges[i*4+field] }

func tableName(i int32) string {
	at := csdefs.CdNameRows[i*2]
	n := csdefs.CdNameRows[i*2+1]
	var sb strings.Builder
	for k := int32(0); k < n; k++ {
		sb.WriteRune(rune(csdefs.CdNamePoints[at+k]))
	}
	return sb.String()
}

func tableSymbol(row int32) []rune {
	at := rows(row, 0)
	n := rows(row, 1)
	out := make([]rune, 0, n)
	for k := int32(0); k < n; k++ {
		out = append(out, rune(csdefs.CdPoints[at+k]))
	}
	return out
}

func roman(v int, upper bool) string {
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix",
		"v", "iv", "i"}
	var sb strings.Builder
	for i, n := range vals {
		for v >= n {
			sb.WriteString(syms[i])
			v -= n
		}
	}
	if upper {
		return strings.ToUpper(sb.String())
	}
	return sb.String()
}

func bijective(v int, base rune) string {
	var out []rune
	for v > 0 {
		v--
		out = append([]rune{base + rune(v%26)}, out...)
		v /= 26
	}
	return string(out)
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

	spec, err := readSpec(filepath.Join(repo, "test", "counters",
		"css-counter-styles-3.html"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	// THE STRIDE IS CHECKED BEFORE ANYTHING IS READ THROUGH IT, because a
	// wrong stride cannot produce a right answer and the failure it produces
	// looks like a failure of the data. A table of whole rows divides evenly;
	// one that does not means this file's `stride` no longer matches
	// `cd-styles`, and saying so is a different sentence from saying the
	// specification and the table disagree.
	if len(csdefs.CdStyles)%stride != 0 {
		fmt.Printf("  FAIL cd-styles is %d cells, which is not whole rows of "+
			"%d -- this harness's `stride` no longer matches the table\n",
			len(csdefs.CdStyles), stride)
		os.Exit(1)
	}
	n := int32(len(csdefs.CdStyles) / stride)
	if int(n) != len(spec) {
		fmt.Printf("  FAIL the table has %d styles and the specification "+
			"%d\n", n, len(spec))
		os.Exit(1)
	}

	symbols := 0
	for i := int32(0); i < n; i++ {
		st := spec[i]
		if tableName(i) != st.name {
			note(fmt.Sprintf("style %d is %q in the table and %q in the "+
				"specification", i, tableName(i), st.name))
			continue
		}
		if styles(i, 0) != systemCode[st.system] {
			note(fmt.Sprintf("%s: system %d, and the specification says %s",
				st.name, styles(i, 0), st.system))
			continue
		}
		first := styles(i, 1)
		count := styles(i, 2)
		if int(count) != len(st.symbols) {
			note(fmt.Sprintf("%s: %d symbols in the table and %d in the "+
				"specification", st.name, count, len(st.symbols)))
			continue
		}
		bad := ""
		for k := int32(0); k < count; k++ {
			if string(tableSymbol(first+k)) != string(st.symbols[k]) {
				bad = fmt.Sprintf("symbol %d is %q and %q", k,
					string(tableSymbol(first+k)), string(st.symbols[k]))
			}
			if rows(first+k, 2) != st.weights[k] {
				bad = fmt.Sprintf("symbol %d weighs %d and %d", k,
					rows(first+k, 2), st.weights[k])
			}
			symbols++
		}
		if bad != "" {
			note(st.name + ": " + bad)
			continue
		}
		if styles(i, 4) != st.padTo {
			note(fmt.Sprintf("%s: pads to %d and to %d", st.name,
				styles(i, 4), st.padTo))
			continue
		}
		rf := styles(i, 8)
		rc := styles(i, 9)
		if int(rc) != len(st.ranges) {
			note(fmt.Sprintf("%s: %d ranges and %d", st.name, rc,
				len(st.ranges)))
			continue
		}
		for k := int32(0); k < rc; k++ {
			for f := int32(0); f < 4; f++ {
				if ranges(rf+k, f) != st.ranges[k][f] {
					bad = fmt.Sprintf("range %d field %d", k, f)
				}
			}
		}
		if bad != "" {
			note(st.name + ": " + bad)
			continue
		}
		if st.fallback != "" {
			want := int32(-1)
			for j, o := range spec {
				if o.name == st.fallback {
					want = int32(j)
				}
			}
			if styles(i, 12) != want {
				note(fmt.Sprintf("%s falls back to %d and should fall back "+
					"to %s (%d)", st.name, styles(i, 12), st.fallback, want))
				continue
			}
		}
		if len(st.negative) > 0 {
			if string(tableSymbol(styles(i, 10))) != string(st.negative[0]) {
				note(fmt.Sprintf("%s: the negative sign is %q and %q",
					st.name, string(tableSymbol(styles(i, 10))),
					string(st.negative[0])))
				continue
			}
		} else if styles(i, 10) != -1 {
			note(st.name + ": a negative sign the specification does not give")
			continue
		}
		if st.extends != "" {
			want := int32(-1)
			for j, o := range spec {
				if o.name == st.extends {
					want = int32(j)
				}
			}
			if styles(i, 7) != want {
				note(fmt.Sprintf("%s extends %d and should extend %s (%d)",
					st.name, styles(i, 7), st.extends, want))
				continue
			}
		}
		pass++
	}

	// AND AGREEING ON THE EXTRACTION IS NOT THE SAME AS BEING RIGHT.
	index := map[string]int32{}
	for i := int32(0); i < n; i++ {
		index[tableName(i)] = i
	}
	// A STYLE THAT EXTENDS ANOTHER HAS NO SYMBOLS OF ITS OWN. `lower-latin`
	// is `extends lower-alpha` and `decimal-leading-zero` is `extends
	// decimal`, so the algorithm and the symbols come from the extended
	// style -- which is 3.1.7's whole point, and what `cs-ext-target` says.
	algorithm := func(i int32) int32 {
		for steps := 0; steps <= int(n) && styles(i, 0) < 0; steps++ {
			i = styles(i, 7)
			if i < 0 || i >= n {
				return -1
			}
		}
		return i
	}
	format := func(name string, v int32) string {
		i := algorithm(index[name])
		if i < 0 {
			return ""
		}
		syms, cells := port.NewCells(), port.NewCells()
		out, stack := port.NewCells(), port.NewCells()
		first := styles(i, 1)
		count := styles(i, 2)
		for k := int32(0); k < count; k++ {
			at := rows(first+k, 0)
			ln := rows(first+k, 1)
			port.CellsPush(cells, port.CellsLen(syms))
			port.CellsPush(cells, ln)
			port.CellsPush(cells, rows(first+k, 2))
			for q := int32(0); q < ln; q++ {
				port.CellsPush(syms, csdefs.CdPoints[at+q])
			}
		}
		system := styles(i, 0)
		fixedFirst := styles(i, 3)
		if counterstyle.CsFormat(system, syms, cells, count, v, fixedFirst,
			-1, -1, out, stack) != 1 {
			return ""
		}
		var sb strings.Builder
		for k := int32(0); k < port.CellsLen(out); k++ {
			sb.WriteRune(rune(port.CellsAt(out, k)))
		}
		return sb.String()
	}

	checked := 0
	for v := int32(1); v <= 300; v++ {
		want := map[string]string{
			"decimal":     strconv.Itoa(int(v)),
			"lower-roman": roman(int(v), false),
			"upper-roman": roman(int(v), true),
			"lower-alpha": bijective(int(v), 'a'),
			"upper-alpha": bijective(int(v), 'A'),
			"lower-latin": bijective(int(v), 'a'),
			"upper-latin": bijective(int(v), 'A'),
		}
		for name, w := range want {
			if _, ok := index[name]; !ok {
				note(name + " is not in the table")
				break
			}
			if got := format(name, v); got != w {
				note(fmt.Sprintf("%s of %d is %q and should be %q", name, v,
					got, w))
			} else {
				checked++
			}
		}
	}
	if checked == 300*7 {
		pass++
	}

	// `decimal-leading-zero` is the only rule in 6 that uses `extends` or
	// `pad`, so it is the one that checks both together
	dlz := index["decimal-leading-zero"]
	ext := styles(dlz, 7)
	padTo := styles(dlz, 4)
	bad := ""
	if tableName(ext) != "decimal" || padTo != 2 {
		bad = fmt.Sprintf("extends %q and pads to %d", tableName(ext), padTo)
	}
	for v := int32(1); v <= 120 && bad == ""; v++ {
		body := format("decimal", v)
		copies := counterstyle.CsPadCopies(padTo, int32(len(body)), v, 0, 0)
		got := strings.Repeat("0", int(copies)) + body
		want := fmt.Sprintf("%02d", v)
		if got != want {
			bad = fmt.Sprintf("%d is %q and should be %q", v, got, want)
		}
	}
	if bad != "" {
		note("decimal-leading-zero: " + bad)
	} else {
		pass++
	}

	// 7.1 WORKS TEN VALUES FOR EACH LONGHAND STYLE in a table of its own --
	// 0, 1, 2, 3, 10, 11, 99, 100, 101 and 6001 -- which is the
	// specification stating the answers rather than the data, and so a
	// third reading of it. Three of the eight rows are the Chinese styles,
	// which are algorithmic and have no rule here; the five that do are
	// checked value for value.
	raw, _ := os.ReadFile(filepath.Join(repo, "test", "counters",
		"css-counter-styles-3.html"))
	plain := html.UnescapeString(tagRe.ReplaceAllString(string(raw), ""))
	// `Counter Style` is also the start of the document's own title, so the
	// table is found by its SHAPE: the header cell followed by ten numbers.
	var all []string
	for _, l := range strings.Split(plain, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			all = append(all, t)
		}
	}
	head := -1
	for i := 0; i+10 < len(all); i++ {
		if all[i] != "Counter Style" {
			continue
		}
		ok := true
		for k := 1; k <= 10; k++ {
			if _, err := strconv.Atoi(all[i+k]); err != nil {
				ok = false
				break
			}
		}
		// A DESCRIPTOR TABLE ELSEWHERE ALSO HAS TEN NUMBERS UNDER A
		// `Counter Style` cell, so the row that follows has to be the one
		// 7.1's table starts with.
		if ok && all[i+11] != "japanese-informal" {
			ok = false
		}
		if ok {
			head = i
			break
		}
	}
	worked := 0
	if head < 0 {
		note("7.1's worked examples are not where they were")
	} else {
		lines := all[head:]
		var header []int32
		for _, t := range lines[1:] {
			v, err := strconv.Atoi(t)
			if err != nil {
				break
			}
			header = append(header, int32(v))
		}
		if len(header) != 10 {
			note(fmt.Sprintf("7.1's table has %d columns", len(header)))
		}
		// THE TABLE ENDS WHERE ITS ROWS DO. Three of the eight are the
		// Chinese styles, which are algorithmic and have no rule here, so
		// they are stepped over rather than stopping the walk -- and
		// anything that is neither ends it, because the document carries on
		// with prose that mentions style names.
		chinese := map[string]bool{"simp-chinese-informal": true,
			"simp-chinese-formal": true, "trad-chinese-informal": true,
			"trad-chinese-formal": true}
		for i := 1 + len(header); i+len(header) < len(lines); i += 1 + len(header) {
			style := lines[i]
			_, known := index[style]
			if !known && !chinese[style] {
				break
			}
			if !known {
				continue
			}
			for k, v := range header {
				want := lines[i+1+k]
				if got := format(style, v); got != want {
					note(fmt.Sprintf("7.1: %s of %d is %q and the "+
						"specification says %q", style, v, got, want))
				} else {
					worked++
				}
			}
		}
	}
	if worked == 50 {
		pass++
	} else {
		note(fmt.Sprintf("7.1's table checked %d values and should check 50",
			worked))
	}

	fmt.Printf("  %d styles, %d symbols, %d formatted values, %d worked by "+
		"7.1\n", n, symbols, checked, worked)
	if n < 40 || symbols < 600 {
		fmt.Printf("  FAIL only %d and %d\n", n, symbols)
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  csdefs: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
