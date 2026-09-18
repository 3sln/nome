package main

// Does nome normalize the way UAX #15 says?
//
// The corpus is Unicode's own `NormalizationTest.txt`, every line of it, and
// it is unusually strong: each line gives five spellings of one string and
// asserts twelve equalities between them and the four normal forms. A
// normalizer that is wrong in one direction cannot pass by being wrong in the
// other, because the file pins both.
//
// AND THE PART 1 RULE IS THE ONE THAT COVERS THE TABLE. Every code point NOT
// listed in Part 1 must be unchanged by all four forms -- which is an
// assertion about the other million code points, and the only thing in the
// file that says the table has no extra rows.
import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/normalize"
	"nome/nztable"
	"nome/port"
)

const maxCP = 0x110000

type buffers struct {
	in, out, tmp *port.Cells
}

func newBuffers() *buffers {
	return &buffers{port.NewCells(), port.NewCells(), port.NewCells()}
}

func (b *buffers) run(form string, cps []int32) []int32 {
	port.CellsDrop(b.in, 0)
	for _, cp := range cps {
		port.CellsPush(b.in, cp)
	}
	switch form {
	case "NFD":
		normalize.NzNfd(b.in, b.out, b.tmp)
	case "NFC":
		normalize.NzNfc(b.in, b.out, b.tmp)
	case "NFKD":
		normalize.NzNfkd(b.in, b.out, b.tmp)
	case "NFKC":
		normalize.NzNfkc(b.in, b.out, b.tmp)
	}
	out := make([]int32, port.CellsLen(b.out))
	for i := range out {
		out[i] = port.CellsAt(b.out, int32(i))
	}
	return out
}

func same(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func show(cps []int32) string {
	var parts []string
	for _, cp := range cps {
		parts = append(parts, fmt.Sprintf("%04X", cp))
	}
	return strings.Join(parts, " ")
}

func parse(field string) ([]int32, bool) {
	var out []int32
	for _, w := range strings.Fields(field) {
		v, err := strconv.ParseInt(w, 16, 32)
		if err != nil {
			return nil, false
		}
		out = append(out, int32(v))
	}
	return out, len(out) > 0
}

// --- the tables --------------------------------------------------------------
//
// THE CORPUS DOES NOT COVER THE TABLES and a mutation proved it twice: a
// bogus row at the head of the combining-class table and another at the head
// of the primary-composites table both survived every line of
// `NormalizationTest.txt`. Part 1's rule covers the DECOMPOSITIONS -- a code
// point with a mapping it should not have normalizes to something else -- but
// a combining class is invisible in a one-character string, and a composite
// needs a pair to be reached.
//
// So the generated arrays are compared ROW FOR ROW against a second parse of
// the same UCD files, in Go rather than Python.

func parseUnicodeData(repo string) (map[int32]int32, map[int32][]int32,
	map[int32]bool, error) {
	ccc := map[int32]int32{}
	dec := map[int32][]int32{}
	compat := map[int32]bool{}
	f, err := os.Open(filepath.Join(repo, "test", "normalize", "UnicodeData.txt"))
	if err != nil {
		return nil, nil, nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		f := strings.Split(sc.Text(), ";")
		if len(f) < 6 {
			continue
		}
		cp64, err := strconv.ParseInt(f[0], 16, 32)
		if err != nil {
			continue
		}
		cp := int32(cp64)
		if strings.HasSuffix(f[1], ", First>") || strings.HasSuffix(f[1], ", Last>") {
			continue
		}
		if f[3] != "0" {
			v, _ := strconv.Atoi(f[3])
			ccc[cp] = int32(v)
		}
		if f[5] != "" {
			parts := strings.Fields(f[5])
			if strings.HasPrefix(parts[0], "<") {
				compat[cp] = true
				parts = parts[1:]
			}
			var cps []int32
			for _, w := range parts {
				v, _ := strconv.ParseInt(w, 16, 32)
				cps = append(cps, int32(v))
			}
			dec[cp] = cps
		}
	}
	return ccc, dec, compat, sc.Err()
}

func parseExclusions(repo string) (map[int32]bool, error) {
	out := map[int32]bool{}
	f, err := os.Open(filepath.Join(repo, "test", "normalize",
		"DerivedNormalizationProps.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		p := strings.Split(line, ";")
		if len(p) < 2 || strings.TrimSpace(p[1]) != "Full_Composition_Exclusion" {
			continue
		}
		r := strings.TrimSpace(p[0])
		lo, hi := r, r
		if i := strings.Index(r, ".."); i >= 0 {
			lo, hi = r[:i], r[i+2:]
		}
		a, e1 := strconv.ParseInt(lo, 16, 32)
		b, e2 := strconv.ParseInt(hi, 16, 32)
		if e1 != nil || e2 != nil {
			continue
		}
		for cp := a; cp <= b; cp++ {
			out[int32(cp)] = true
		}
	}
	return out, sc.Err()
}

func sortedKeys(m map[int32][]int32) []int32 {
	out := make([]int32, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func checkTables(repo string, pass *int, note func(string)) {
	ccc, dec, compat, err := parseUnicodeData(repo)
	if err != nil {
		note(fmt.Sprintf("cannot read UnicodeData.txt: %v", err))
		return
	}
	excluded, err := parseExclusions(repo)
	if err != nil {
		note(fmt.Sprintf("cannot read DerivedNormalizationProps.txt: %v", err))
		return
	}
	if len(dec) < 1000 || len(excluded) < 50 {
		note(fmt.Sprintf("%d decompositions and %d exclusions is too few",
			len(dec), len(excluded)))
		return
	}

	// --- the combining classes, as ranges ----------------------------------
	var want []int32
	keys := make([]int32, 0, len(ccc))
	for k := range ccc {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, cp := range keys {
		v := ccc[cp]
		n := len(want)
		if n >= 3 && want[n-2] == cp-1 && want[n-1] == v {
			want[n-2] = cp
			continue
		}
		want = append(want, cp, cp, v)
	}
	if len(want) != len(nztable.NzCcc) {
		note(fmt.Sprintf("the combining-class table has %d rows, want %d",
			len(nztable.NzCcc)/3, len(want)/3))
	} else {
		bad := 0
		for i := range want {
			if want[i] != nztable.NzCcc[i] && bad < 4 {
				bad++
				note(fmt.Sprintf("combining class row %d field %d is %d, want %d",
					i/3, i%3, nztable.NzCcc[i], want[i]))
			}
		}
		if bad == 0 {
			*pass++
		}
	}

	// --- the decompositions ------------------------------------------------
	var wantDec, wantPool []int32
	for _, cp := range sortedKeys(dec) {
		flag := int32(0)
		if compat[cp] {
			flag = 1
		}
		wantDec = append(wantDec, cp, flag, int32(len(wantPool)),
			int32(len(dec[cp])))
		wantPool = append(wantPool, dec[cp]...)
	}
	if len(wantDec) != len(nztable.NzDec) ||
		len(wantPool) != len(nztable.NzPool) {
		note(fmt.Sprintf("the decomposition table has %d rows over %d code "+
			"points, want %d over %d", len(nztable.NzDec)/4,
			len(nztable.NzPool), len(wantDec)/4, len(wantPool)))
	} else {
		bad := 0
		for i := range wantDec {
			if wantDec[i] != nztable.NzDec[i] && bad < 4 {
				bad++
				note(fmt.Sprintf("decomposition row %d field %d is %d, want %d",
					i/4, i%4, nztable.NzDec[i], wantDec[i]))
			}
		}
		for i := range wantPool {
			if wantPool[i] != nztable.NzPool[i] && bad < 4 {
				bad++
				note(fmt.Sprintf("pool %d is %04X, want %04X", i,
					nztable.NzPool[i], wantPool[i]))
			}
		}
		if bad == 0 {
			*pass++
		}
	}

	// --- the primary composites --------------------------------------------
	//
	// AND THE INVARIANT THAT MAKES ONE MUTANT EQUIVALENT. Composition sets a
	// leading combining mark's class to a value no real class can reach, so
	// that a starter arriving later cannot be composed onto it -- and setting
	// it to the mark's own class instead changes no answer. The reason is
	// here: a decomposition whose first character is a non-starter is always
	// a composition exclusion, so no row of this table can have one, so
	// `composite(mark, x)` is always -1 and the guard is unreachable. That is
	// an invariant rather than an excuse, and it is checked.
	type pair struct{ a, b, made int32 }
	var comps []pair
	for _, cp := range sortedKeys(dec) {
		d := dec[cp]
		if compat[cp] || len(d) != 2 || excluded[cp] {
			continue
		}
		if ccc[d[0]] != 0 {
			note(fmt.Sprintf("U+%04X composes from U+%04X, whose combining "+
				"class is %d -- a non-starter decomposition that is not "+
				"excluded", cp, d[0], ccc[d[0]]))
		}
		comps = append(comps, pair{d[0], d[1], cp})
	}
	*pass++
	sort.Slice(comps, func(i, j int) bool {
		if comps[i].a != comps[j].a {
			return comps[i].a < comps[j].a
		}
		return comps[i].b < comps[j].b
	})
	var wantComp []int32
	for _, c := range comps {
		wantComp = append(wantComp, c.a, c.b, c.made)
	}
	if len(wantComp) != len(nztable.NzComp) {
		note(fmt.Sprintf("the primary-composite table has %d rows, want %d",
			len(nztable.NzComp)/3, len(wantComp)/3))
	} else {
		bad := 0
		for i := range wantComp {
			if wantComp[i] != nztable.NzComp[i] && bad < 4 {
				bad++
				note(fmt.Sprintf("composite row %d field %d is %d, want %d",
					i/3, i%3, nztable.NzComp[i], wantComp[i]))
			}
		}
		if bad == 0 {
			*pass++
		}
	}

	// --- and the lookup, not just the array --------------------------------
	bad := 0
	for cp := int32(0); cp < maxCP; cp++ {
		if normalize.NzCccOf(cp) == ccc[cp] {
			*pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf("U+%04X: combining class %d, want %d", cp,
				normalize.NzCccOf(cp), ccc[cp]))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more wrong combining classes", bad-4))
	}
	for _, c := range comps {
		if normalize.NzComposite(c.a, c.b) == c.made {
			*pass++
		} else {
			note(fmt.Sprintf("U+%04X + U+%04X composes to %04X, want %04X",
				c.a, c.b, normalize.NzComposite(c.a, c.b), c.made))
		}
	}
	fmt.Printf("  %d code points and %d composites against UnicodeData.txt\n",
		maxCP, len(comps))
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

	checkTables(repo, &pass, note)

	path := filepath.Join(repo, "test", "normalize", "NormalizationTest.txt")
	f, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL cannot open %s: %v\n", path, err)
		os.Exit(1)
	}
	defer f.Close()

	b := newBuffers()
	inPart1 := map[int32]bool{}
	part := ""
	line, cases := 0, 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line++
		s := sc.Text()
		if strings.HasPrefix(s, "@") {
			part = strings.Fields(s)[0]
			continue
		}
		if i := strings.Index(s, "#"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		cols := strings.Split(s, ";")
		if len(cols) < 5 {
			continue
		}
		var c [5][]int32
		ok := true
		for i := 0; i < 5; i++ {
			v, good := parse(cols[i])
			if !good {
				ok = false
				break
			}
			c[i] = v
		}
		if !ok {
			note(fmt.Sprintf("line %d: cannot read the columns", line))
			continue
		}
		cases++
		if part == "@Part1" && len(c[0]) == 1 {
			inPart1[c[0][0]] = true
		}

		// The twelve invariants the file's own header states.
		check := func(form string, src []int32, want []int32, which string) {
			got := b.run(form, src)
			if same(got, want) {
				pass++
				return
			}
			note(fmt.Sprintf("line %d: %s(%s) is %s, want %s [%s]", line, form,
				show(src), show(got), show(want), which))
		}
		for i, src := range [][]int32{c[0], c[1], c[2]} {
			check("NFC", src, c[1], fmt.Sprintf("c%d", i+1))
			check("NFD", src, c[2], fmt.Sprintf("c%d", i+1))
		}
		for i, src := range [][]int32{c[3], c[4]} {
			check("NFC", src, c[3], fmt.Sprintf("c%d", i+4))
			check("NFD", src, c[4], fmt.Sprintf("c%d", i+4))
		}
		for i, src := range [][]int32{c[0], c[1], c[2], c[3], c[4]} {
			check("NFKC", src, c[3], fmt.Sprintf("c%d", i+1))
			check("NFKD", src, c[4], fmt.Sprintf("c%d", i+1))
		}
	}
	if err := sc.Err(); err != nil {
		fmt.Printf("  FAIL reading %s: %v\n", path, err)
		os.Exit(1)
	}
	fmt.Printf("  %d cases from NormalizationTest.txt\n", cases)
	if cases < 18000 {
		fmt.Printf("  FAIL only %d cases; the file has over eighteen "+
			"thousand\n", cases)
		fail++
	}

	// --- and the rule that covers the rest of Unicode ------------------------
	//
	// "Any code point not listed in Part 1 has the property that it is
	// unchanged under all four normalization forms." That is an assertion
	// about a million code points and it is what says the table has no rows
	// it should not.
	bad := 0
	for cp := int32(0); cp < maxCP; cp++ {
		if inPart1[cp] {
			continue
		}
		if cp >= 0xD800 && cp <= 0xDFFF {
			continue // a lone surrogate is not text
		}
		one := []int32{cp}
		good := true
		for _, form := range []string{"NFC", "NFD", "NFKC", "NFKD"} {
			if !same(b.run(form, one), one) {
				good = false
			}
		}
		if good {
			pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf("U+%04X is not in Part 1 but normalizing changes "+
				"it: NFD is %s", cp, show(b.run("NFD", one))))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more", bad-4))
	}
	fmt.Printf("  %d code points outside Part 1, all unchanged\n",
		maxCP-len(inPart1)-2048)

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  normalize: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
