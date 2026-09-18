package main

// Does nome find grapheme cluster boundaries where UAX #29 says?
//
// THE CORPUS IS UNICODE'S OWN. `GraphemeBreakTest.txt` ships with the
// Character Database and is the file every implementation is checked against;
// it is vendored verbatim with its sha256, parsed here, and run in full. A
// corpus of cases chosen by whoever wrote the implementation would be the
// implementation restated — this one was written by the people who wrote the
// rules, and it contains the cases they knew were hard.
//
// Each line is a string of code points with ÷ (break) or × (no break) between
// them, and a break before the first and after the last:
//
//	÷ 000D × 000A ÷   # CR does not break before LF
//
// So every line is a full expected boundary set, not one assertion — 853 lines
// and a boundary between every adjacent pair.

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/graphemes"
	"nome/port"
)

type testCase struct {
	cps    []int32
	breaks []bool // breaks[i] is the boundary between cps[i-1] and cps[i]
	line   int
	text   string
}

// parse one line of GraphemeBreakTest.txt.
func parseLine(s string, n int) (testCase, bool) {
	comment := ""
	if i := strings.Index(s, "#"); i >= 0 {
		comment = strings.TrimSpace(s[i+1:])
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return testCase{}, false
	}
	tc := testCase{line: n, text: comment}
	for _, f := range strings.Fields(s) {
		switch f {
		case "÷":
			tc.breaks = append(tc.breaks, true)
		case "×":
			tc.breaks = append(tc.breaks, false)
		default:
			cp, err := strconv.ParseInt(f, 16, 32)
			if err != nil {
				return testCase{}, false
			}
			tc.cps = append(tc.cps, int32(cp))
		}
	}
	// A well-formed line alternates marker, code point, … marker — so there
	// is one more marker than code point.
	if len(tc.breaks) != len(tc.cps)+1 {
		return testCase{}, false
	}
	return tc, true
}

func main() {
	repo, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	pass, fail := 0, 0
	var firstFailures []string
	check := func(name string, got, want int32) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" && len(firstFailures) < 20 {
			firstFailures = append(firstFailures,
				fmt.Sprintf("    %s\n      want %d\n      got  %d", name, want, got))
		}
	}

	path := filepath.Join(repo, "test", "graphemes", "GraphemeBreakTest.txt")
	f, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL cannot open %s: %v\n", path, err)
		os.Exit(1)
	}
	defer f.Close()

	cases := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	line := 0
	for sc.Scan() {
		line++
		tc, ok := parseLine(sc.Text(), line)
		if !ok {
			continue
		}
		cases++
		text := port.NewCells()
		for _, cp := range tc.cps {
			port.CellsPush(text, cp)
		}
		// THE TEST'S MARKERS ARE BOUNDARIES AND nome'S ARE TOO, but they are
		// indexed differently: the file's marker i sits before code point i,
		// and `gr-break-between at` asks about the boundary AFTER code point
		// `at`. So marker i is the answer for `at = i - 1`, which makes the
		// leading marker `at = -1` and the trailing one `at = len-1` — the
		// two GB1 and GB2 answer.
		for i, want := range tc.breaks {
			w := int32(0)
			if want {
				w = 1
			}
			name := fmt.Sprintf("line %d boundary %d: %s", tc.line, i, tc.text)
			check(name, graphemes.GrBreakBetween(text, int32(i-1)), w)
		}
		// AND THE CLUSTER COUNT AGREES WITH THE MARKERS, which is a different
		// question from the boundaries: it walks with `gr-next` rather than
		// asking pairwise, so a walk that skipped or repeated a cluster fails
		// here while every boundary answer is right.
		wantClusters := int32(0)
		for i, b := range tc.breaks {
			if b && i < len(tc.cps) {
				wantClusters++
			}
		}
		check(fmt.Sprintf("line %d cluster count", tc.line),
			graphemes.GrCount(text), wantClusters)
	}
	if err := sc.Err(); err != nil {
		fmt.Printf("  FAIL reading %s: %v\n", path, err)
		os.Exit(1)
	}

	// THE COUNT PRINTS EVERY RUN, whatever it is. A conformance file that
	// shrank because a parse stopped matching would otherwise look like a
	// pass.
	fmt.Printf("  %d cases from GraphemeBreakTest.txt\n", cases)
	if cases < 800 {
		fmt.Printf("  FAIL only %d cases parsed; the file has ~853\n", cases)
		fail++
	}

	// --- the classes, spot-checked -----------------------------------------
	//
	// The conformance file exercises the rules; these exercise the table
	// underneath it, which the file cannot distinguish from a lucky rule.
	for _, c := range []struct {
		cp   int32
		want int32
		name string
	}{
		{0x000D, graphemes.GcCr(), "CR"},
		{0x000A, graphemes.GcLf(), "LF"},
		{0x0007, graphemes.GcControl(), "BELL is Control"},
		{0x0041, graphemes.GcOther(), "LATIN A is Other"},
		{0x0308, graphemes.GcExtendIncb(), "COMBINING DIAERESIS is Extend, InCB=Extend"},
		{0x200D, graphemes.GcZwjIncb(), "ZWJ is also InCB=Extend"},
		{0x1F1E6, graphemes.GcRi(), "REGIONAL INDICATOR A"},
		{0x0600, graphemes.GcPrepend(), "ARABIC NUMBER SIGN is Prepend"},
		{0x0903, graphemes.GcSpacingmark(), "DEVANAGARI SIGN VISARGA is SpacingMark"},
		{0x1100, graphemes.GcL(), "HANGUL CHOSEONG KIYEOK is L"},
		{0x1161, graphemes.GcV(), "HANGUL JUNGSEONG A is V"},
		{0x11A8, graphemes.GcT(), "HANGUL JONGSEONG KIYEOK is T"},
		{0xAC00, graphemes.GcLv(), "HANGUL SYLLABLE GA is LV"},
		{0xAC01, graphemes.GcLvt(), "HANGUL SYLLABLE GAG is LVT"},
		{0x1F600, graphemes.GcExtpict(), "GRINNING FACE is Extended_Pictographic"},
		{0x0915, graphemes.GcConsonant(), "DEVANAGARI KA is InCB=Consonant"},
		{0x094D, graphemes.GcLinker(), "DEVANAGARI VIRAMA is InCB=Linker"},
		{0x11A3A, graphemes.GcLinkerOther(), "ZANABAZAR SQUARE RA is InCB=Linker, GCB=Other"},
		{0x10FFFF, graphemes.GcOther(), "the last code point is Other"},
		{0x0000, graphemes.GcControl(), "NULL is Control"},
	} {
		check("class of "+c.name, graphemes.GcClass(c.cp), c.want)
	}
	// A code point past the end of Unicode is Other, because the search finds
	// no range and `Other` is what no range means.
	check("a code point past the end is Other",
		graphemes.GcClass(0x110000), graphemes.GcOther())
	check("and a negative one", graphemes.GcClass(-1), graphemes.GcOther())
	// THE FIRST AND LAST RANGES ARE REACHED, which the conformance file does
	// not check: its highest code point is nowhere near the tag block, so a
	// binary search that missed its last range passed every one of its 853
	// lines. U+E01F0..U+E0FFF is the last range in the table and U+0000..9
	// the first.
	check("the table's LAST range is reachable",
		graphemes.GcClass(0xE0FFF), graphemes.GcControl())
	check("including its first code point",
		graphemes.GcClass(0xE01F0), graphemes.GcControl())
	check("the range just below it is a different class",
		graphemes.GcClass(0xE0100), graphemes.GcExtendIncb())
	check("and the table's FIRST range is reachable",
		graphemes.GcClass(0x0000), graphemes.GcControl())
	check("including its last code point",
		graphemes.GcClass(0x0009), graphemes.GcControl())

	// --- the walk agrees with the boundaries -------------------------------
	//
	// A property over the conformance file's own strings would be circular,
	// so this is over a string built here: walking with `gr-next` from 0 must
	// land on exactly the indices where `gr-break-between` says there is a
	// boundary.
	{
		cps := []int32{0x0041, 0x0308, 0x000D, 0x000A, 0x1F1E6, 0x1F1E7,
			0x1F1E8, 0x0915, 0x094D, 0x0937, 0x1F600, 0x200D, 0x1F600}
		text := port.NewCells()
		for _, cp := range cps {
			port.CellsPush(text, cp)
		}
		at := int32(0)
		steps := 0
		for at < int32(len(cps)) {
			next := graphemes.GrNext(text, at)
			check("the walk advances", boolOf(next > at), 1)
			check(fmt.Sprintf("the walk lands on a boundary at %d", next),
				graphemes.GrBreakBetween(text, next-1), 1)
			for i := at; i < next-1; i++ {
				check(fmt.Sprintf("and none inside the cluster at %d", i),
					graphemes.GrBreakBetween(text, i), 0)
			}
			at = next
			steps++
			if steps > len(cps) {
				break
			}
		}
		check("the walk consumed the whole string", at, int32(len(cps)))
		check("in as many steps as there are clusters", int32(steps),
			graphemes.GrCount(text))
	}
	// --- GB11 needs exactly one ZWJ ---------------------------------------
	//
	// `ExtPict Extend* ZWJ × ExtPict`. Two ZWJs do not match: the second is
	// the one before the boundary, and the first is neither an Extend nor a
	// pictograph, so the rule fails and GB999 breaks.
	//
	// UNICODE'S FILE HAS NO DOUBLE-ZWJ CASE AT ALL — the string `200D 200D`
	// does not occur in it — so a `gc-is-extend` that counted ZWJ as an
	// Extend, which is how UAX #29 read before Unicode 11, passed all 853
	// lines. This is the case that separates them.
	{
		text := port.NewCells()
		for _, cp := range []int32{0x1F600, 0x200D, 0x200D, 0x1F600} {
			port.CellsPush(text, cp)
		}
		check("no break before the first ZWJ", graphemes.GrBreakBetween(text, 0), 0)
		check("nor before the second", graphemes.GrBreakBetween(text, 1), 0)
		check("but GB11 does not reach past two ZWJs",
			graphemes.GrBreakBetween(text, 2), 1)
		check("so it is two clusters", graphemes.GrCount(text), 2)
	}
	// And the single-ZWJ form joins, so the check above is about the count of
	// ZWJs and not about GB11 being broken outright.
	{
		text := port.NewCells()
		for _, cp := range []int32{0x1F600, 0x200D, 0x1F600} {
			port.CellsPush(text, cp)
		}
		check("one ZWJ joins two pictographs",
			graphemes.GrBreakBetween(text, 1), 0)
		check("into one cluster", graphemes.GrCount(text), 1)
	}
	// An Extend between the pictograph and the ZWJ is allowed, which is what
	// `Extend*` means — and is the case that fails if the walk stops at the
	// first non-pictograph.
	{
		text := port.NewCells()
		for _, cp := range []int32{0x1F600, 0x0308, 0x200D, 0x1F600} {
			port.CellsPush(text, cp)
		}
		check("an Extend before the ZWJ is allowed",
			graphemes.GrBreakBetween(text, 2), 0)
		check("still one cluster", graphemes.GrCount(text), 1)
	}

	// EMPTY TEXT HAS NO CLUSTERS, and asking for the next one from 0 answers
	// 0 rather than looping.
	{
		empty := port.NewCells()
		check("empty text has no clusters", graphemes.GrCount(empty), 0)
		check("and gr-next does not move", graphemes.GrNext(empty, 0), 0)
	}

	total := pass + fail
	for _, s := range firstFailures {
		fmt.Println(s)
	}
	fmt.Printf("  graphemes: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func boolOf(b bool) int32 {
	if b {
		return 1
	}
	return 0
}
