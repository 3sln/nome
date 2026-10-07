package main

// Does nome cut text into script runs the way Blink does?
//
// Two things are checked and they fail for different reasons.
//
//	THE TABLES, against the UCD files they were generated from, for every one
//	of the 1114112 code points. `bb bidi` learned this the hard way: a corpus
//	exercises the code points it happens to contain, which is a few thousand,
//	and a table can be truncated or shifted by a row everywhere else. The
//	parse here is a second, independent one -- the generator is Python and
//	this is Go -- so a mistake has to be made twice to pass.
//
//	THE RUNS, against `test/script/runs.txt`, which is Chromium's own
//	`script_run_iterator_test.cc` as data. UAX #24 gives no algorithm, so
//	Blink's behaviour is the specification and its tests are the corpus.
import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/port"
	"nome/script"
)

const maxCP = 0x110000

// --- the UCD -----------------------------------------------------------------

// ucdLines walks a UCD data file, handing each data line's fields to `data`.
func ucdLines(path string, data func(a, b int32, fields []string)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		s := sc.Text()
		if i := strings.Index(s, "#"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		fields := strings.Split(s, ";")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		cps := fields[0]
		lo, hi := cps, cps
		if i := strings.Index(cps, ".."); i >= 0 {
			lo, hi = cps[:i], cps[i+2:]
		}
		a, e1 := strconv.ParseInt(lo, 16, 32)
		b, e2 := strconv.ParseInt(hi, 16, 32)
		if e1 != nil || e2 != nil {
			continue
		}
		data(int32(a), int32(b), fields)
	}
	return sc.Err()
}

// scriptNumbers reads ICU's own numbering out of the vendored header, and the
// long names the UCD writes out of the aliases file. THE NUMBERING IS PART OF
// THE ANSWER: the itemizer breaks ties between candidate scripts by comparing
// them as integers.
var longName = map[int32]string{}

func scriptNumbers(repo string) (map[string]int32, error) {
	src, err := os.ReadFile(filepath.Join(repo, "test", "script", "uscript.h"))
	if err != nil {
		return nil, err
	}
	enum := regexp.MustCompile(
		`USCRIPT_([A-Z0-9_]+)\s*=\s*(\d+)\s*,?\s*/\*+\s*([A-Za-z]{4})\b`)
	byCode := map[string]int32{}
	for _, m := range enum.FindAllStringSubmatch(string(src), -1) {
		v, _ := strconv.Atoi(m[2])
		byCode[m[3]] = int32(v)
	}
	if len(byCode) < 200 {
		return nil, fmt.Errorf("only %d script codes in uscript.h", len(byCode))
	}
	names := map[string]int32{}
	for k, v := range byCode {
		names[k] = v
	}
	// PropertyValueAliases.txt is not a range file, so it is read directly.
	f, err := os.Open(filepath.Join(repo, "test", "script",
		"PropertyValueAliases.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := s.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		p := strings.Split(line, ";")
		for i := range p {
			p[i] = strings.TrimSpace(p[i])
		}
		if len(p) < 3 || p[0] != "sc" {
			continue
		}
		v, ok := byCode[p[1]]
		if !ok {
			continue
		}
		longName[v] = p[2]
		for _, name := range p[2:] {
			names[name] = v
		}
	}
	return names, s.Err()
}

func checkTables(repo string, names map[string]int32, pass *int,
	note func(string)) {
	unknown := names["Zzzz"]

	// --- Script ------------------------------------------------------------
	want := make([]int32, maxCP)
	for cp := range want {
		want[cp] = unknown
	}
	path := filepath.Join(repo, "test", "script", "Scripts.txt")
	if err := ucdLines(path, func(a, b int32, f []string) {
		if len(f) < 2 {
			return
		}
		v, ok := names[f[1]]
		if !ok {
			note(fmt.Sprintf("Scripts.txt: unknown script %q", f[1]))
			return
		}
		for cp := a; cp <= b; cp++ {
			want[cp] = v
		}
	}); err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	bad := 0
	for cp := int32(0); cp < maxCP; cp++ {
		if script.ScScript(cp) == want[cp] {
			*pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf("U+%04X: script %d, want %d", cp,
				script.ScScript(cp), want[cp]))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more wrong scripts", bad-4))
	}

	// --- Script_Extensions --------------------------------------------------
	//
	// The default is a set holding just the Script value, which is what makes
	// the property usable as one lookup rather than two.
	wantExt := make([][]int32, maxCP)
	explicit := 0
	path = filepath.Join(repo, "test", "script", "ScriptExtensions.txt")
	if err := ucdLines(path, func(a, b int32, f []string) {
		if len(f) < 2 {
			return
		}
		var set []int32
		for _, name := range strings.Fields(f[1]) {
			v, ok := names[name]
			if !ok {
				note(fmt.Sprintf("ScriptExtensions.txt: unknown %q", name))
				return
			}
			set = append(set, v)
		}
		sortInts(set)
		explicit++
		for cp := a; cp <= b; cp++ {
			wantExt[cp] = set
		}
	}); err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	if explicit < 150 {
		note(fmt.Sprintf("only %d Script_Extensions ranges; the file has 179",
			explicit))
	} else {
		*pass++
	}
	got := port.NewCells()
	bad = 0
	for cp := int32(0); cp < maxCP; cp++ {
		set := wantExt[cp]
		if set == nil {
			set = []int32{want[cp]}
		}
		script.ScFillScx(cp, got)
		ok := port.CellsLen(got) == int32(len(set))
		if ok {
			for i, v := range set {
				if port.CellsAt(got, int32(i)) != v {
					ok = false
				}
			}
		}
		if ok {
			*pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf("U+%04X: extensions %v, want %v", cp,
				dump(got), set))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more wrong extension sets", bad-4))
	}

	// --- East_Asian_Width ---------------------------------------------------
	wide := make([]int32, maxCP)
	path = filepath.Join(repo, "test", "script", "EastAsianWidth.txt")
	if err := ucdLines(path, func(a, b int32, f []string) {
		if len(f) < 2 {
			return
		}
		if f[1] != "W" && f[1] != "F" && f[1] != "H" {
			return
		}
		for cp := a; cp <= b; cp++ {
			wide[cp] = 1
		}
	}); err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	bad = 0
	for cp := int32(0); cp < maxCP; cp++ {
		if script.ScWide(cp) == wide[cp] {
			*pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf("U+%04X: wide %d, want %d", cp,
				script.ScWide(cp), wide[cp]))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more wrong widths", bad-4))
	}
	fmt.Printf("  %d code points against Scripts.txt, ScriptExtensions.txt "+
		"and EastAsianWidth.txt\n", maxCP)
}

// tag packs a 4-byte OpenType tag big-endian, space-padded -- the same
// packing `kin/scripts/shape.go`'s own `tag` does, kept separate because each
// harness here is a self-contained `main` package.
func tag(s string) int32 {
	var v int32
	for i := 0; i < 4; i++ {
		c := byte(' ')
		if i < len(s) {
			c = s[i]
		}
		v = v*256 + int32(c)
	}
	return v
}

// checkOtTags is script itemization S1's law: `sc-ot-tag` against the
// OpenType script tag registry, by ICU number read out of the same
// `uscript.h` the tables come from -- Common, Inherited and Unknown fold to
// `DFLT`; Hiragana, Katakana and the "or" code fold to one tag, `kana`; Lao,
// Yi, N'Ko and Vai are shorter than four letters and trail spaces rather
// than repeat a letter; everything else is its own ISO 15924 name, lower
// case.
func checkOtTags(names map[string]int32, pass *int, note func(string)) {
	cases := []struct {
		name, want string
	}{
		{"Zyyy", "DFLT"}, {"Zinh", "DFLT"}, {"Zzzz", "DFLT"},
		{"Arab", "arab"}, {"Hebr", "hebr"}, {"Latn", "latn"}, {"Grek", "grek"},
		{"Hani", "hani"}, {"Hira", "kana"}, {"Kana", "kana"}, {"Hrkt", "kana"},
		{"Laoo", "lao "}, {"Yiii", "yi  "}, {"Nkoo", "nko "}, {"Vaii", "vai "},
	}
	for _, c := range cases {
		icu, ok := names[c.name]
		if !ok {
			note(fmt.Sprintf("ScOtTag: %q is not a script uscript.h knows", c.name))
			continue
		}
		got := script.ScOtTag(icu)
		want := tag(c.want)
		if got == want {
			*pass++
		} else {
			note(fmt.Sprintf("ScOtTag(%d %s): %d, want %q (%d)",
				icu, c.name, got, c.want, want))
		}
	}
	fmt.Printf("  %d OpenType script tags against the registry's own special "+
		"cases\n", len(cases))
}

func sortInts(v []int32) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func dump(c *port.Cells) []int32 {
	out := make([]int32, port.CellsLen(c))
	for i := range out {
		out[i] = port.CellsAt(c, int32(i))
	}
	return out
}

// --- Blink's mock script data ------------------------------------------------
//
// THE CASES THAT PIN THE SET ARITHMETIC DOWN CANNOT BE WRITTEN WITH REAL
// CHARACTERS -- Blink's own comment says as much (crbug.com/527329) -- so its
// tests use synthetic ones whose script lists are spelled out. Those lists go
// straight into `sc-itemize`, which takes the script data as an input for
// exactly this reason.
const (
	mockMin       = 0xe000
	mockLatin     = 1
	mockHan       = 2
	mockGreek     = 3
	mockListMask  = 0xf
	mockSpecial   = 0x30
	mockCommon    = 0x10
	mockInherited = 0x20
	mockCloseBit  = 0x40
	mockBraceBit  = 0x80
	mockSquareBit = 0x100
	mockDelta     = mockCloseBit
)

var mockTable = [16]int{
	0,
	mockLatin,
	mockHan,
	mockGreek,
	mockLatin<<2 + mockHan,
	mockLatin<<2 + mockGreek,
	mockHan<<2 + mockLatin,
	mockHan<<2 + mockGreek,
	mockGreek<<2 + mockLatin,
	mockGreek<<2 + mockHan,
	mockLatin<<4 + mockHan<<2 + mockGreek,
	mockLatin<<4 + mockGreek<<2 + mockHan,
	mockHan<<4 + mockLatin<<2 + mockGreek,
	mockHan<<4 + mockGreek<<2 + mockLatin,
	mockGreek<<4 + mockLatin<<2 + mockHan,
	mockGreek<<4 + mockHan<<2 + mockLatin,
}

func mockLookup(value int) int {
	for i, v := range mockTable {
		if v == value {
			return i
		}
	}
	return 0
}

// mockText turns Blink's mock string language into code points.
func mockText(in string) ([]int32, error) {
	var out []int32
	inSet := false
	code, list, shift := 0, 0, 0
	for _, c := range in {
		if inSet {
			switch c {
			case '(':
				code |= mockBraceBit
			case '[':
				code |= mockBraceBit | mockSquareBit
			case ')':
				code |= mockBraceBit | mockCloseBit
			case ']':
				code |= mockBraceBit | mockSquareBit | mockCloseBit
			case 'i':
				code |= mockInherited
			case 'c':
				code |= mockCommon
			case 'l':
				list |= mockLatin << (2 * shift)
				shift++
			case 'h':
				list |= mockHan << (2 * shift)
				shift++
			case 'g':
				list |= mockGreek << (2 * shift)
				shift++
			case '>':
				code |= mockLookup(list)
				out = append(out, int32(mockMin+code))
				inSet = false
			default:
				return nil, fmt.Errorf("bad mock set char %q", c)
			}
			continue
		}
		switch c {
		case '<':
			code, list, shift, inSet = 0, 0, 0, true
			continue
		case '(':
			code = mockBraceBit | mockCommon
		case '[':
			code = mockBraceBit | mockSquareBit | mockCommon
		case ')':
			code = mockBraceBit | mockCloseBit | mockCommon
		case ']':
			code = mockBraceBit | mockSquareBit | mockCloseBit | mockCommon
		case 'i':
			code = mockInherited
		case 'c':
			code = mockCommon
		case 'l':
			code = mockLatin
		case 'h':
			code = mockHan
		case 'g':
			code = mockGreek
		case '?':
			code = 0
		default:
			return nil, fmt.Errorf("bad mock char %q", c)
		}
		out = append(out, int32(mockMin+code))
	}
	return out, nil
}

func mockScripts(ch int32, names map[string]int32) []int32 {
	code := int(ch) - mockMin
	var dst []int32
	switch code & mockSpecial {
	case mockCommon:
		dst = append(dst, names["Zyyy"])
	case mockInherited:
		dst = append(dst, names["Zinh"])
	}
	bits := mockTable[code&mockListMask]
	if len(dst) == 0 && bits == 0 {
		return []int32{names["Zzzz"]}
	}
	for bits != 0 {
		switch bits & 0x3 {
		case mockLatin:
			dst = append(dst, names["Latn"])
		case mockHan:
			dst = append(dst, names["Hani"])
		case mockGreek:
			dst = append(dst, names["Grek"])
		}
		bits >>= 2
	}
	return dst
}

func mockBracket(ch int32) (kind int32, pair int32) {
	code := int(ch) - mockMin
	if code&mockBraceBit == 0 {
		return 0, ch
	}
	if code&mockCloseBit != 0 {
		return 2, ch - mockDelta
	}
	return 1, ch + mockDelta
}

// --- the fixtures ------------------------------------------------------------

type segment struct {
	script int32
	text   []int32
}

type fixture struct {
	name string
	mock bool
	segs []segment
	line int
}

var escape = regexp.MustCompile(`\\u\{([0-9A-Fa-f]+)\}|\\t|\\"|\\\\`)

func unquote(s string) ([]int32, error) {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return nil, fmt.Errorf("text is not quoted: %s", s)
	}
	body := s[1 : len(s)-1]
	var out []int32
	for i := 0; i < len(body); {
		if body[i] == '\\' {
			loc := escape.FindStringSubmatchIndex(body[i:])
			if loc == nil || loc[0] != 0 {
				return nil, fmt.Errorf("bad escape at %q", body[i:])
			}
			if loc[2] >= 0 {
				v, err := strconv.ParseInt(body[i+loc[2]:i+loc[3]], 16, 32)
				if err != nil {
					return nil, err
				}
				out = append(out, int32(v))
			} else {
				switch body[i : i+loc[1]] {
				case `\t`:
					out = append(out, '\t')
				case `\"`:
					out = append(out, '"')
				case `\\`:
					out = append(out, '\\')
				}
			}
			i += loc[1]
			continue
		}
		r, size := decodeRune(body[i:])
		out = append(out, r)
		i += size
	}
	return out, nil
}

func decodeRune(s string) (int32, int) {
	for _, r := range s {
		return int32(r), len(string(r))
	}
	return 0, 1
}

func readFixtures(path string, names map[string]int32) ([]fixture, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []fixture
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		s := strings.TrimRight(sc.Text(), " \t")
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "#") {
			mock := strings.HasPrefix(s, "#mock ")
			name := strings.TrimSpace(strings.TrimPrefix(
				strings.TrimPrefix(s, "#mock"), "#"))
			out = append(out, fixture{name: name, mock: mock, line: line})
			continue
		}
		sp := strings.Index(s, " ")
		if sp < 0 {
			return nil, fmt.Errorf("line %d: no script name: %s", line, s)
		}
		code, ok := names[s[:sp]]
		if !ok {
			return nil, fmt.Errorf("line %d: unknown script %q", line, s[:sp])
		}
		text, err := unquote(strings.TrimSpace(s[sp+1:]))
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", line, err)
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("line %d: a run before any case", line)
		}
		last := &out[len(out)-1]
		last.segs = append(last.segs, segment{script: code, text: text})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	var kept []fixture
	for _, fx := range out {
		if len(fx.segs) > 0 {
			kept = append(kept, fx)
		}
	}
	return kept, nil
}

// --- running them -------------------------------------------------------------

type arena struct {
	meta, setoff, setpool, hanset            *port.Cells
	cur, nxt, ahd, brackets, st, runs, cps   *port.Cells
}

func newArena() *arena {
	return &arena{port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()}
}

func fill(c *port.Cells, v []int32) {
	port.CellsDrop(c, 0)
	for _, x := range v {
		port.CellsPush(c, x)
	}
}

// runMock drives the algorithm with the mock script data, exactly as Blink's
// tests do: the sets and the brackets are the fixture's, not Unicode's.
func runMock(a *arena, cps []int32, names map[string]int32) {
	fill(a.cps, cps)
	port.CellsDrop(a.meta, 0)
	port.CellsDrop(a.setoff, 0)
	port.CellsDrop(a.setpool, 0)
	for _, ch := range cps {
		kind, pair := mockBracket(ch)
		port.CellsPush(a.meta, kind)
		port.CellsPush(a.meta, pair)
		port.CellsPush(a.meta, 0) // never East Asian
		port.CellsPush(a.setoff, port.CellsLen(a.setpool))
		set := mockScripts(ch, names)
		port.CellsPush(a.setpool, int32(len(set)))
		for _, v := range set {
			port.CellsPush(a.setpool, v)
		}
	}
	port.CellsDrop(a.hanset, 0)
	script.ScItemize(a.cps, a.meta, a.setoff, a.setpool, a.hanset,
		a.cur, a.nxt, a.ahd, a.brackets, a.st, a.runs)
}

func runReal(a *arena, cps []int32) {
	fill(a.cps, cps)
	script.ScRuns(a.cps, a.meta, a.setoff, a.setpool, a.hanset,
		a.cur, a.nxt, a.ahd, a.brackets, a.st, a.runs)
}

func name(names map[string]int32, v int32) string {
	if s, ok := longName[v]; ok {
		return s
	}
	return strconv.Itoa(int(v))
}

func main() {
	repo := os.Args[1]
	pass, fail := 0, 0
	var shown []string
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	names, err := scriptNumbers(repo)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	checkTables(repo, names, &pass, note)
	checkOtTags(names, &pass, note)

	path := filepath.Join(repo, "test", "script", "runs.txt")
	fixtures, err := readFixtures(path, names)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	a := newArena()
	for _, fx := range fixtures {
		var cps []int32
		var want []int32 // limit, script pairs
		for _, seg := range fx.segs {
			text := seg.text
			if fx.mock {
				m, err := mockText(string(runesOf(seg.text)))
				if err != nil {
					note(fmt.Sprintf("%s: %v", fx.name, err))
					continue
				}
				text = m
			}
			cps = append(cps, text...)
			want = append(want, int32(len(cps)), seg.script)
		}
		if fx.mock {
			runMock(a, cps, names)
		} else {
			runReal(a, cps)
		}
		got := dump(a.runs)
		if len(got) != len(want) {
			note(fmt.Sprintf("%s (line %d): %d runs, want %d -- %s",
				fx.name, fx.line, len(got)/2, len(want)/2,
				show(got, names)))
			continue
		}
		bad := false
		for i := range got {
			if got[i] != want[i] {
				bad = true
			}
		}
		if bad {
			note(fmt.Sprintf("%s (line %d): %s, want %s", fx.name, fx.line,
				show(got, names), show(want, names)))
			continue
		}
		pass++
	}
	fmt.Printf("  %d cases from runs.txt\n", len(fixtures))
	if len(fixtures) < 90 {
		fmt.Printf("  FAIL only %d cases; the file has over ninety\n",
			len(fixtures))
		fail++
	}

	for _, s := range shown {
		fmt.Println(s)
	}
	total := pass + fail
	fmt.Printf("  script: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func runesOf(cps []int32) []rune {
	out := make([]rune, len(cps))
	for i, c := range cps {
		out[i] = rune(c)
	}
	return out
}

func show(pairs []int32, names map[string]int32) string {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		if i > 0 {
			b.WriteString(" ")
		}
		fmt.Fprintf(&b, "%d:%s", pairs[i], name(names, pairs[i+1]))
	}
	return b.String()
}
