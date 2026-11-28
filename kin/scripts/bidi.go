package main

// Does nome resolve bidirectional text the way UAX #9 says?
//
// THE CORPUS IS UNICODE'S OWN, AND IT IS ENORMOUS: 490845 lines of
// `BidiTest.txt` and 91707 of `BidiCharacterTest.txt`, which between them make
// about a million and a half assertions. Both are vendored with their sha256s
// and both are run in full.
//
// The two files test different things and neither subsumes the other:
//
//	BidiTest.txt           sequences of CLASS NAMES, with a bitset of which
//	                       paragraph directions to try. It covers class
//	                       combinations no real text contains.
//	BidiCharacterTest.txt  actual CODE POINTS with an explicit paragraph
//	                       direction. It covers the class TABLE, which the
//	                       first file never touches.
//
// A NAME IS FORMATTED ONLY ON FAILURE. At a million and a half assertions the
// `fmt.Sprintf` in a per-check name costs more than the algorithm does, so the
// hot loops count and only build a description when something is wrong.

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/bidi"
	"nome/mirrortable"
	"nome/port"
)

var classNames = map[string]int32{
	"L": 0, "R": 1, "AL": 2, "EN": 3, "ES": 4, "ET": 5, "AN": 6, "CS": 7,
	"NSM": 8, "BN": 9, "B": 10, "S": 11, "WS": 12, "ON": 13, "LRE": 14,
	"LRO": 15, "RLE": 16, "RLO": 17, "PDF": 18, "LRI": 19, "RLI": 20,
	"FSI": 21, "PDI": 22,
}

// resolve runs the whole algorithm and hands back the levels and the display
// order. `para` is the paragraph embedding level.
func resolve(classes []int32, cps []int32, para int32) ([]int32, []int32) {
	types, levels := port.NewCells(), port.NewCells()
	original, explicit := port.NewCells(), port.NewCells()
	stack, seq, order := port.NewCells(), port.NewCells(), port.NewCells()
	pairs := port.NewCells()
	for _, c := range classes {
		port.CellsPush(types, c)
		port.CellsPush(levels, para)
	}
	cpCells := port.NewCells()
	for _, cp := range cps {
		port.CellsPush(cpCells, cp)
	}
	bidi.BdResolve(types, levels, original, explicit, stack, seq, pairs, cpCells, para)
	out := make([]int32, len(classes))
	for i := range classes {
		out[i] = port.CellsAt(levels, int32(i))
	}
	n := bidi.BdReorder(levels, order, 0, int32(len(classes)))
	ord := make([]int32, n)
	for i := int32(0); i < n; i++ {
		ord[i] = port.CellsAt(order, i)
	}
	return out, ord
}

// The conformance files report levels with `x` for a character that is
// removed and has no level, and report the reorder with those omitted.
func visible(classes []int32, levels []int32) ([]string, []int32) {
	var shown []string
	var ord []int32
	for i, c := range classes {
		if bidi.BcRemovedByX9(c) == 1 {
			shown = append(shown, "x")
		} else {
			shown = append(shown, strconv.Itoa(int(levels[i])))
			ord = append(ord, int32(i))
		}
	}
	return shown, ord
}

// The long Bidi_Class names `DerivedBidiClass.txt` writes, in nome's class
// order. The short names above are what `BidiTest.txt` writes; the two files
// spell the same twenty-three classes differently.
var longClass = map[string]int32{
	"Left_To_Right": 0, "Right_To_Left": 1, "Arabic_Letter": 2,
	"European_Number": 3, "European_Separator": 4, "European_Terminator": 5,
	"Arabic_Number": 6, "Common_Separator": 7, "Nonspacing_Mark": 8,
	"Boundary_Neutral": 9, "Paragraph_Separator": 10, "Segment_Separator": 11,
	"White_Space": 12, "Other_Neutral": 13, "Left_To_Right_Embedding": 14,
	"Left_To_Right_Override": 15, "Right_To_Left_Embedding": 16,
	"Right_To_Left_Override": 17, "Pop_Directional_Format": 18,
	"Left_To_Right_Isolate": 19, "Right_To_Left_Isolate": 20,
	"First_Strong_Isolate": 21, "Pop_Directional_Isolate": 22,
}

const maxCP = 0x110000

func className(s string) (int32, bool) {
	if v, ok := longClass[s]; ok {
		return v, true
	}
	v, ok := classNames[s]
	return v, ok
}

var missingRe = regexp.MustCompile(
	`^#\s*@missing:\s*([0-9A-Fa-f]+)\.\.([0-9A-Fa-f]+);\s*(\S+)`)

// ucdLines walks a UCD data file, calling `data` with the fields of each
// data line and `comment` with the whole of each comment line. THE COMMENTS
// ARE NOT SKIPPED because in `DerivedBidiClass.txt` they carry the block
// defaults, and a reader that drops comments drops those with them.
func ucdLines(path string, data func(a, b int32, fields []string),
	comment func(string)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		raw := sc.Text()
		if comment != nil && strings.HasPrefix(strings.TrimSpace(raw), "#") {
			comment(raw)
		}
		s := raw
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
		a, err1 := strconv.ParseInt(lo, 16, 32)
		b, err2 := strconv.ParseInt(hi, 16, 32)
		if err1 != nil || err2 != nil {
			continue
		}
		data(int32(a), int32(b), fields)
	}
	return sc.Err()
}

// checkTables holds the two generated tables against the UCD files they came
// from, FOR EVERY CODE POINT.
//
// NEITHER CONFORMANCE FILE COVERS THE TABLES. `BidiTest.txt` names classes
// directly and never looks a code point up at all, and
// `BidiCharacterTest.txt` is real text, which touches a few thousand of the
// 1114112 code points. A table can therefore be truncated, shifted by a row
// or missing a range everywhere the corpus does not look -- which is most of
// Unicode. Two mutations proved it: a bogus row prepended to either table
// survived the whole million and a half assertions.
//
// The parse here is deliberately a SECOND, INDEPENDENT one rather than a
// call into the generator: the generators are Python and this is Go, so a
// mistake has to be made twice in two languages to pass.
func checkTables(repo string, pass *int, note func(string)) {
	// --- Bidi_Class, from the block defaults and then the entries ----------
	want := make([]int32, maxCP)
	missing := 0
	path := filepath.Join(repo, "test", "bidi", "DerivedBidiClass.txt")
	err := ucdLines(path,
		func(a, b int32, fields []string) {
			if len(fields) < 2 {
				return
			}
			v, ok := className(fields[1])
			if !ok {
				note(fmt.Sprintf("DerivedBidiClass.txt: unknown class %q",
					fields[1]))
				return
			}
			for cp := a; cp <= b; cp++ {
				want[cp] = v
			}
		},
		func(line string) {
			m := missingRe.FindStringSubmatch(line)
			if m == nil {
				return
			}
			missing++
			a, _ := strconv.ParseInt(m[1], 16, 32)
			b, _ := strconv.ParseInt(m[2], 16, 32)
			v, ok := className(m[3])
			if !ok {
				note(fmt.Sprintf("@missing names %q, which is not a class",
					m[3]))
				return
			}
			for cp := a; cp <= b; cp++ {
				want[cp] = v
			}
		})
	if err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	// The block defaults are comments and a parser that drops comments drops
	// them silently, so the count is asserted rather than assumed.
	if missing < 20 {
		note(fmt.Sprintf("only %d `@missing:` lines; the file has 24", missing))
	} else {
		*pass++
	}
	bad := 0
	for cp := int32(0); cp < maxCP; cp++ {
		if bidi.BcClass(cp) == want[cp] {
			*pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf("U+%04X: class %d, want %d",
				cp, bidi.BcClass(cp), want[cp]))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more wrong classes", bad-4))
	}

	// --- the paired brackets -----------------------------------------------
	//
	// The generator folds U+3008/U+3009 onto U+2329/U+232A, the one canonical
	// equivalence BD16 needs, so the fold is part of what is checked.
	same := map[int32]int32{0x3008: 0x2329, 0x3009: 0x232A}
	fold := func(cp int32) int32 {
		if v, ok := same[cp]; ok {
			return v
		}
		return cp
	}
	kind := make([]int32, maxCP)
	folded := make([]int32, maxCP)
	pair := make([]int32, maxCP)
	raw := make([]int32, maxCP)
	for cp := int32(0); cp < maxCP; cp++ {
		folded[cp], pair[cp], raw[cp] = cp, -1, -1
	}
	brackets := 0
	path = filepath.Join(repo, "test", "bidi", "BidiBrackets.txt")
	err = ucdLines(path, func(a, b int32, fields []string) {
		if len(fields) < 3 || a != b {
			return
		}
		other, e := strconv.ParseInt(fields[1], 16, 32)
		if e != nil {
			return
		}
		k := int32(0)
		switch fields[2] {
		case "o":
			k = 1
		case "c":
			k = 2
		default:
			note(fmt.Sprintf("BidiBrackets.txt: unknown type %q", fields[2]))
			return
		}
		brackets++
		kind[a], folded[a], pair[a] = k, fold(a), fold(int32(other))
		raw[a] = int32(other)
	}, nil)
	if err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	if brackets < 120 {
		note(fmt.Sprintf("only %d brackets; the file has 130", brackets))
	} else {
		*pass++
	}
	bad = 0
	for cp := int32(0); cp < maxCP; cp++ {
		if bidi.BpKind(cp) == kind[cp] && bidi.BpFolded(cp) == folded[cp] &&
			bidi.BpPair(cp) == pair[cp] && bidi.BpRawPair(cp) == raw[cp] {
			*pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf(
				"U+%04X: bracket %d/%04X/%04X/%04X, want %d/%04X/%04X/%04X", cp,
				bidi.BpKind(cp), bidi.BpFolded(cp), bidi.BpPair(cp),
				bidi.BpRawPair(cp), kind[cp], folded[cp], pair[cp], raw[cp]))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more wrong brackets", bad-4))
	}
	fmt.Printf("  %d code points against DerivedBidiClass.txt and %d brackets\n",
		maxCP, brackets)
}

func main() {
	repo, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose == "-v" && len(shown) < 15 {
			shown = append(shown, "    "+what)
		}
	}
	_ = filter

	checkTables(repo, &pass, note)

	// --- BidiTest.txt ------------------------------------------------------
	//
	// `@Levels:` and `@Reorder:` set the expectation, then each data line is
	// a sequence of class names and a bitset: 1 = auto (P2/P3), 2 = LTR,
	// 4 = RTL.
	path := filepath.Join(repo, "test", "bidi", "BidiTest.txt")
	f, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL cannot open %s: %v\n", path, err)
		os.Exit(1)
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var wantLevels []string
	var wantOrder []int32
	cases := 0
	line := 0
	for sc.Scan() {
		line++
		s := sc.Text()
		if i := strings.Index(s, "#"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "@Levels:") {
			wantLevels = strings.Fields(strings.TrimPrefix(s, "@Levels:"))
			continue
		}
		if strings.HasPrefix(s, "@Reorder:") {
			wantOrder = nil
			for _, w := range strings.Fields(strings.TrimPrefix(s, "@Reorder:")) {
				v, _ := strconv.Atoi(w)
				wantOrder = append(wantOrder, int32(v))
			}
			continue
		}
		semi := strings.LastIndex(s, ";")
		if semi < 0 {
			continue
		}
		var classes []int32
		ok := true
		for _, w := range strings.Fields(strings.ReplaceAll(s[:semi], ";", " ")) {
			c, found := classNames[w]
			if !found {
				ok = false
				break
			}
			classes = append(classes, c)
		}
		if !ok {
			continue
		}
		bits, _ := strconv.Atoi(strings.TrimSpace(s[semi+1:]))
		for _, mode := range []struct {
			bit  int
			para int32
			auto bool
		}{{1, 0, true}, {2, 0, false}, {4, 1, false}} {
			if bits&mode.bit == 0 {
				continue
			}
			para := mode.para
			if mode.auto {
				t := port.NewCells()
				for _, c := range classes {
					port.CellsPush(t, c)
				}
				para = bidi.BdParagraphLevel(t, 0, int32(len(classes)))
			}
			cases++
			levels, _ := resolve(classes, nil, para)
			gotLevels, vis := visible(classes, levels)
			if len(gotLevels) != len(wantLevels) {
				note(fmt.Sprintf("line %d: %d levels, want %d",
					line, len(gotLevels), len(wantLevels)))
				continue
			}
			bad := false
			for i := range gotLevels {
				if wantLevels[i] == "x" {
					if gotLevels[i] != "x" {
						bad = true
					}
				} else if gotLevels[i] != wantLevels[i] {
					bad = true
				}
			}
			if bad {
				note(fmt.Sprintf("line %d para %d: levels %v, want %v",
					line, para, gotLevels, wantLevels))
				continue
			}
			pass++
			// The reorder, over the visible characters only.
			sub := port.NewCells()
			subLevels := port.NewCells()
			for _, i := range vis {
				port.CellsPush(subLevels, levels[i])
				port.CellsPush(sub, i)
			}
			ordCells := port.NewCells()
			cnt := bidi.BdReorder(subLevels, ordCells, 0, int32(len(vis)))
			var got []int32
			for i := int32(0); i < cnt; i++ {
				got = append(got, vis[port.CellsAt(ordCells, i)])
			}
			if len(got) != len(wantOrder) {
				note(fmt.Sprintf("line %d: reorder length %d, want %d",
					line, len(got), len(wantOrder)))
				continue
			}
			rbad := false
			for i := range got {
				if got[i] != wantOrder[i] {
					rbad = true
				}
			}
			if rbad {
				note(fmt.Sprintf("line %d para %d: reorder %v, want %v",
					line, para, got, wantOrder))
				continue
			}
			pass++
		}
	}
	f.Close()
	fmt.Printf("  %d cases from BidiTest.txt\n", cases)
	if cases < 700000 {
		fmt.Printf("  FAIL only %d cases; the file has about 770000\n", cases)
		fail++
	}

	// --- BidiCharacterTest.txt ---------------------------------------------
	//
	// Real code points, so this is the file that tests the CLASS TABLE --
	// which `BidiTest.txt` never touches, because it names classes directly.
	// Five fields: the code points, the direction (0 LTR, 1 RTL, 2 auto),
	// the resolved paragraph level, the levels, and the reorder.
	path = filepath.Join(repo, "test", "bidi", "BidiCharacterTest.txt")
	f2, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL cannot open %s: %v\n", path, err)
		os.Exit(1)
	}
	sc = bufio.NewScanner(f2)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	charCases := 0
	line = 0
	for sc.Scan() {
		line++
		s := sc.Text()
		if i := strings.Index(s, "#"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		parts := strings.Split(s, ";")
		if len(parts) != 5 {
			continue
		}
		var cps []int32
		for _, w := range strings.Fields(parts[0]) {
			v, err := strconv.ParseInt(w, 16, 32)
			if err != nil {
				cps = nil
				break
			}
			cps = append(cps, int32(v))
		}
		if cps == nil {
			continue
		}
		dir, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		wantPara, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
		var wl []string
		wl = strings.Fields(parts[3])
		var wo []int32
		for _, w := range strings.Fields(parts[4]) {
			v, _ := strconv.Atoi(w)
			wo = append(wo, int32(v))
		}
		charCases++

		classes := make([]int32, len(cps))
		for i, cp := range cps {
			classes[i] = bidi.BcClass(cp)
		}
		para := int32(dir)
		if dir == 2 {
			tt := port.NewCells()
			for _, c := range classes {
				port.CellsPush(tt, c)
			}
			para = bidi.BdParagraphLevel(tt, 0, int32(len(classes)))
		}
		if para != int32(wantPara) {
			note(fmt.Sprintf("char line %d: paragraph level %d, want %d",
				line, para, wantPara))
			continue
		}
		pass++
		levels, _ := resolve(classes, cps, para)
		gotLevels, vis := visible(classes, levels)
		if len(gotLevels) != len(wl) {
			note(fmt.Sprintf("char line %d: %d levels, want %d",
				line, len(gotLevels), len(wl)))
			continue
		}
		bad := false
		for i := range gotLevels {
			if wl[i] == "x" {
				if gotLevels[i] != "x" {
					bad = true
				}
			} else if gotLevels[i] != wl[i] {
				bad = true
			}
		}
		if bad {
			note(fmt.Sprintf("char line %d: levels %v, want %v",
				line, gotLevels, wl))
			continue
		}
		pass++
		subLevels := port.NewCells()
		for _, i := range vis {
			port.CellsPush(subLevels, levels[i])
		}
		ordCells := port.NewCells()
		cnt := bidi.BdReorder(subLevels, ordCells, 0, int32(len(vis)))
		var got []int32
		for i := int32(0); i < cnt; i++ {
			got = append(got, vis[port.CellsAt(ordCells, i)])
		}
		if len(got) != len(wo) {
			note(fmt.Sprintf("char line %d: reorder length %d, want %d",
				line, len(got), len(wo)))
			continue
		}
		rbad := false
		for i := range got {
			if got[i] != wo[i] {
				rbad = true
			}
		}
		if rbad {
			note(fmt.Sprintf("char line %d: reorder %v, want %v",
				line, got, wo))
			continue
		}
		pass++
	}
	f2.Close()
	fmt.Printf("  %d cases from BidiCharacterTest.txt\n", charCases)
	fmt.Printf("  1114112 code points against UnicodeData.txt's Bidi_Mirrored\n")
	if charCases < 90000 {
		fmt.Printf("  FAIL only %d cases; the file has about 91700\n", charCases)
		fail++
	}

	// ------------------------------------------------ P1, the split (D743)
	//
	// `P1. Split the text into separate paragraphs. A paragraph separator is
	// kept with the previous paragraph.` Neither vendored file tests it --
	// BidiTest.txt and BidiCharacterTest.txt each give ONE paragraph per line,
	// which is what makes P1 the rule with no corpus -- so the cases are the
	// rule's own sentences plus the CR LF pair the classes cannot tell apart.
	{
		// each case: the code points, and the paragraph ranges expected
		cases := []struct {
			cps  []int32
			want [][2]int32
			why  string
		}{
			{[]int32{97}, [][2]int32{{0, 1}}, "a text with no separator is one paragraph"},
			{[]int32{}, nil, "and an empty text is no paragraphs at all"},
			{[]int32{97, 0x2029}, [][2]int32{{0, 2}},
				"THE SEPARATOR IS KEPT WITH ITS PARAGRAPH, so the range ends past it"},
			{[]int32{97, 0x2029, 98}, [][2]int32{{0, 2}, {2, 3}},
				"and what follows it is the next paragraph"},
			{[]int32{0x2029}, [][2]int32{{0, 1}},
				"a separator alone is one paragraph holding it"},
			{[]int32{0x2029, 0x2029}, [][2]int32{{0, 1}, {1, 2}},
				"and two are two, the second holding nothing else"},
			{[]int32{97, 13, 10, 98}, [][2]int32{{0, 3}, {3, 4}},
				"CR LF IS ONE SEPARATOR, so there is no empty paragraph between them"},
			{[]int32{97, 13, 98}, [][2]int32{{0, 2}, {2, 3}},
				"a CR not followed by LF is a separator on its own"},
			{[]int32{97, 10, 13, 98}, [][2]int32{{0, 2}, {2, 3}, {3, 4}},
				"and LF CR is two separators, which is the pair the other way round"},
			{[]int32{97, 13}, [][2]int32{{0, 2}},
				"a CR at the end has no LF to join and ends the text"},
			{[]int32{97, 10, 98, 0x2029, 99, 13, 10},
				[][2]int32{{0, 2}, {2, 4}, {4, 7}},
				"three paragraphs, each ending with the separator that ended it"},
		}
		for _, c := range cases {
			cps := port.NewCells()
			types := port.NewCells()
			for _, cp := range c.cps {
				port.CellsPush(cps, cp)
				port.CellsPush(types, bidi.BcClass(cp))
			}
			out := port.NewCells()
			got := bidi.BdParagraphs(cps, types, out)
			ok := got == int32(len(c.want))
			for k := 0; ok && k < len(c.want); k++ {
				if bidi.BdParaStart(out, int32(k)) != c.want[k][0] ||
					bidi.BdParaEnd(out, int32(k)) != c.want[k][1] {
					ok = false
				}
			}
			if !ok {
				had := make([][2]int32, 0, got)
				for k := int32(0); k < got; k++ {
					had = append(had, [2]int32{bidi.BdParaStart(out, k),
						bidi.BdParaEnd(out, k)})
				}
				note(fmt.Sprintf("P1 of %v gave %v, wanted %v -- %s",
					c.cps, had, c.want, c.why))
				continue
			}
			pass++
		}
	}

	// ----------------------------------------------- L4, mirroring (D744)
	//
	// `L4. A character is depicted by a mirrored glyph if and only if (a) the
	// resolved directionality of that character is R, and (b) the
	// Bidi_Mirrored property value of that character is Yes.`
	//
	// THE PROPERTY IS CHECKED FOR EVERY CODE POINT against `UnicodeData.txt`'s
	// own field, which is where it lives -- no derived file carries it -- and
	// the conjunction is checked as the two conditions it is.
	{
		want := map[int32]bool{}
		yes := 0
		f, err := os.Open(filepath.Join(repo, "test", "normalize", "UnicodeData.txt"))
		if err != nil {
			fmt.Println("  SKIP UnicodeData.txt missing")
		} else {
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			var pending int32 = -1
			var pendingFlag string
			for sc.Scan() {
				fields := strings.Split(sc.Text(), ";")
				if len(fields) < 10 {
					continue
				}
				cp64, err := strconv.ParseInt(fields[0], 16, 32)
				if err != nil {
					continue
				}
				cp := int32(cp64)
				name, flag := fields[1], fields[9]
				if strings.HasSuffix(name, ", First>") {
					pending, pendingFlag = cp, flag
					continue
				}
				if strings.HasSuffix(name, ", Last>") {
					if pending >= 0 && pendingFlag == "Y" {
						for c := pending; c <= cp; c++ {
							want[c] = true
							yes++
						}
					}
					pending = -1
					continue
				}
				if flag == "Y" {
					want[cp] = true
					yes++
				}
			}
			f.Close()
			if yes < 500 {
				note(fmt.Sprintf("only %d mirrored code points read; the file "+
					"has about 570", yes))
			} else {
				pass++
			}
			// EVERY CODE POINT, which is what the other tables here get and
			// is the only way to catch a range that ends one short.
			bad := 0
			for cp := int32(0); cp < 0x110000; cp++ {
				got := mirrortable.MrClassOf(cp) == 1
				if got != want[cp] {
					bad++
					if bad < 4 {
						note(fmt.Sprintf("U+%04X: the table says mirrored=%v "+
							"and UnicodeData.txt says %v", cp, got, want[cp]))
					}
				}
			}
			if bad == 0 {
				pass += 0x110000
			} else {
				fail += bad
			}
		}
		// AND THE CONJUNCTION IS TWO CONDITIONS. `(` is mirrored and `a` is
		// not; an odd level is R and an even one is not.
		lparen, letter := int32('('), int32('a')
		for _, c := range []struct {
			cp    int32
			level int32
			want  int32
			why   string
		}{
			{lparen, 1, 1, "a mirrored character at an odd level is mirrored"},
			{lparen, 0, 0, "and at an even level it is not"},
			{lparen, 3, 1, "any odd level, not only one"},
			{lparen, 2, 0, "and any even level"},
			{letter, 1, 0, "a character that is not mirrored is not, whatever the level"},
			{letter, 0, 0, "on either side of the parity"},
			{int32(0x27E8), 1, 1, "a mathematical angle bracket is mirrored"},
			{int32(0x0041), 1, 0, "and a Latin capital A is not"},
		} {
			if got := bidi.BdMirrored(c.cp, c.level); got != c.want {
				note(fmt.Sprintf("L4 of U+%04X at level %d is %d, wanted %d "+
					"-- %s", c.cp, c.level, got, c.want, c.why))
				continue
			}
			pass++
		}
		// AND WHICH CHARACTER DRAWS IT (B16): `bd-mirror-glyph` against
		// BidiMirroring.txt for every code point -- a listed one answers its
		// mirror, every other -1 -- and every listed character is one
		// UnicodeData.txt calls mirrored.
		{
			mg := map[int32]int32{}
			f, err := os.Open(filepath.Join(repo, "test", "bidi", "BidiMirroring.txt"))
			if err != nil {
				note(fmt.Sprintf("BidiMirroring.txt: %v", err))
			} else {
				sc := bufio.NewScanner(f)
				for sc.Scan() {
					line := sc.Text()
					if k := strings.IndexByte(line, '#'); k >= 0 {
						line = line[:k]
					}
					p := strings.Split(line, ";")
					if len(p) != 2 {
						continue
					}
					a, e1 := strconv.ParseInt(strings.TrimSpace(p[0]), 16, 32)
					b, e2 := strconv.ParseInt(strings.TrimSpace(p[1]), 16, 32)
					if e1 != nil || e2 != nil {
						continue
					}
					mg[int32(a)] = int32(b)
				}
				f.Close()
				if len(mg) < 400 {
					note(fmt.Sprintf("only %d mirroring pairs read", len(mg)))
				} else {
					pass++
				}
				bad := 0
				for cp := int32(0); cp < 0x110000; cp++ {
					want, ok := mg[cp]
					if !ok {
						want = -1
					}
					got := bidi.BdMirrorGlyph(cp)
					if got != want || (ok && mirrortable.MrClassOf(cp) != 1) {
						bad++
						if bad < 4 {
							note(fmt.Sprintf("U+%04X: the mirroring glyph is %d, "+
								"BidiMirroring.txt says %d (mirrored %d)", cp, got,
								want, mirrortable.MrClassOf(cp)))
						}
					}
				}
				if bad == 0 {
					pass += 0x110000
				} else {
					fail += bad
				}
			}
		}
		// AND THE TABLE CHECKS ITS OWN ENDS, which is D282's other half: a
		// borrowed corpus never reaches the last range.
		if mirrortable.MrSelfcheck() != 1 {
			note("the mirrored table's self-check failed")
		} else {
			pass++
		}
	}

	total := pass + fail
	for _, s := range shown {
		fmt.Println(s)
	}
	fmt.Printf("  bidi: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
