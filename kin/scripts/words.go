package main

// Does nome find word boundaries where UAX #29 says?
//
// THE CORPUS IS UNICODE'S OWN. `WordBreakTest.txt` ships with the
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
// So every line is a full expected boundary set, not one assertion — 1944 lines
// lines and a boundary between every adjacent pair.

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/words"
	"nome/port"
)

type testCase struct {
	cps    []int32
	breaks []bool // breaks[i] is the boundary between cps[i-1] and cps[i]
	line   int
	text   string
}

// parse one line of WordBreakTest.txt.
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

	path := filepath.Join(repo, "test", "words", "WordBreakTest.txt")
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
			check(name, words.WbBreakBetween(text, int32(i-1)), w)
		}
		// AND THE WORD COUNT AGREES WITH THE MARKERS, which is a different
		// question from the boundaries: it walks with `gr-next` rather than
		// asking pairwise, so a walk that skipped or repeated a word fails
		// here while every boundary answer is right.
		wantClusters := int32(0)
		for i, b := range tc.breaks {
			if b && i < len(tc.cps) {
				wantClusters++
			}
		}
		check(fmt.Sprintf("line %d word count", tc.line),
			words.WbCount(text), wantClusters)
	}
	if err := sc.Err(); err != nil {
		fmt.Printf("  FAIL reading %s: %v\n", path, err)
		os.Exit(1)
	}

	// THE COUNT PRINTS EVERY RUN, whatever it is.
	fmt.Printf("  %d cases from WordBreakTest.txt\n", cases)
	if cases < 1900 {
		fmt.Printf("  FAIL only %d cases parsed; the file has ~1944\n", cases)
		fail++
	}

	// --- the classes, spot-checked -----------------------------------------
	for _, c := range []struct {
		cp   int32
		want int32
		name string
	}{
		{0x000D, words.WcCr(), "CR"},
		{0x000A, words.WcLf(), "LF"},
		{0x000B, words.WcNewline(), "VERTICAL TAB is Newline"},
		{0x0041, words.WcAletter(), "LATIN A is ALetter"},
		{0x05D0, words.WcHebrew(), "HEBREW ALEF is Hebrew_Letter"},
		{0x0027, words.WcSingleQuote(), "APOSTROPHE"},
		{0x0022, words.WcDoubleQuote(), "QUOTATION MARK"},
		{0x003A, words.WcMidletter(), "COLON is MidLetter"},
		{0x002C, words.WcMidnum(), "COMMA is MidNum"},
		{0x002E, words.WcMidnumlet(), "FULL STOP is MidNumLet"},
		{0x0030, words.WcNumeric(), "DIGIT ZERO"},
		{0x005F, words.WcExtendnumlet(), "LOW LINE is ExtendNumLet"},
		{0x0020, words.WcWsegspace(), "SPACE is WSegSpace"},
		{0x30A1, words.WcKatakana(), "KATAKANA SMALL A"},
		{0x1F1E6, words.WcRi(), "REGIONAL INDICATOR A"},
		{0x200D, words.WcZwj(), "ZWJ"},
		{0x0300, words.WcExtend(), "COMBINING GRAVE is Extend"},
		{0x00AD, words.WcFormat(), "SOFT HYPHEN is Format"},
		{0x1F600, words.WcExtpict(), "GRINNING FACE is Extended_Pictographic"},
		{0x0021, words.WcOther(), "EXCLAMATION MARK is Other"},
	} {
		check("class of "+c.name, words.WcClass(c.cp), c.want)
	}
	check("a code point past the end is Other",
		words.WcClass(0x110000), words.WcOther())
	check("and a negative one", words.WcClass(-1), words.WcOther())
	// THE FIRST AND LAST RANGES ARE REACHED, which the conformance file does
	// not check — the same gap `bb graphemes` found in its own table, and it
	// was still open here after being closed there. The word table's last
	// range is U+E0100..U+E01EF, the variation selectors, and its first is
	// U+000A alone.
	check("the table's LAST range is reachable",
		words.WcClass(0xE01EF), words.WcExtend())
	check("including its first code point",
		words.WcClass(0xE0100), words.WcExtend())
	check("and the table's FIRST range", words.WcClass(0x000A), words.WcLf())
	check("the code point below it is not in the table",
		words.WcClass(0x0009), words.WcOther())

	// --- WB4's ignorables --------------------------------------------------
	//
	// The rule that makes this not the grapheme algorithm again: Extend,
	// Format and ZWJ are invisible to every rule after it, so a letter with
	// a combining mark on it is still one word with the next letter.
	{
		// A B with a combining acute between two letters: WB5 sees A x B.
		text := port.NewCells()
		for _, cp := range []int32{0x0041, 0x0301, 0x0042} {
			port.CellsPush(text, cp)
		}
		check("no break before an Extend", words.WbBreakBetween(text, 0), 0)
		check("and WB5 looks straight through it",
			words.WbBreakBetween(text, 1), 0)
		check("so it is one word", words.WbCount(text), 1)
	}
	{
		// WB3a is stronger than WB4: a Format after a Newline still breaks,
		// because WB4's X excludes Newline, CR and LF.
		text := port.NewCells()
		for _, cp := range []int32{0x000A, 0x00AD, 0x0041} {
			port.CellsPush(text, cp)
		}
		check("a Newline breaks before a Format",
			words.WbBreakBetween(text, 0), 1)
	}
	// AND THE IGNORABLE-SKIPPING IS VISIBLE DIRECTLY.
	{
		text := port.NewCells()
		for _, cp := range []int32{0x0041, 0x0301, 0x0301, 0x0042} {
			port.CellsPush(text, cp)
		}
		check("wb-before skips a run of ignorables",
			words.WbBefore(text, 2), 0)
		check("wb-after skips forward too", words.WbAfter(text, 1), 3)
		check("wb-before answers -1 before the start",
			words.WbBefore(text, -1), -1)
		check("wb-after answers -1 past the end", words.WbAfter(text, 9), -1)
		// AN INDEX OUTSIDE THE TEXT IS A QUESTION WITH AN OBVIOUS ANSWER, and
		// the first version read straight off the end for it. A caller
		// walking the boundary at the end of the text asks `wb-before` for
		// index n, and one walking from before the start asks `wb-after` for
		// −1; both now clamp rather than panicking.
		check("wb-before past the end starts at the end",
			words.WbBefore(text, 99), 3)
		check("wb-after before the start starts at zero",
			words.WbAfter(text, -5), 0)
		check("and wb-after past the end is still -1",
			words.WbAfter(text, 99), -1)
	}

	// --- the walk agrees with the boundaries -------------------------------
	{
		cps := []int32{0x0041, 0x0042, 0x0020, 0x0031, 0x002C, 0x0032,
			0x0020, 0x05D0, 0x0022, 0x05D1}
		text := port.NewCells()
		for _, cp := range cps {
			port.CellsPush(text, cp)
		}
		at := int32(0)
		steps := 0
		for at < int32(len(cps)) {
			next := words.WbNext(text, at)
			check("the walk advances", boolOf(next > at), 1)
			check(fmt.Sprintf("the walk lands on a boundary at %d", next),
				words.WbBreakBetween(text, next-1), 1)
			at = next
			steps++
			if steps > len(cps) {
				break
			}
		}
		check("the walk consumed the whole string", at, int32(len(cps)))
		check("in as many steps as there are words", int32(steps),
			words.WbCount(text))
		// WB11: `1,2` is one word, so the comma does not break.
		check("a number with a comma inside is one word",
			words.WbBreakBetween(text, 4), 0)
		// WB7c: Hebrew " Hebrew is one word.
		check("a Hebrew double quote does not break",
			words.WbBreakBetween(text, 8), 0)
	}
	{
		empty := port.NewCells()
		check("empty text has no words", words.WbCount(empty), 0)
		check("and wb-next does not move", words.WbNext(empty, 0), 0)
	}

	total := pass + fail
	for _, s := range firstFailures {
		fmt.Println(s)
	}
	fmt.Printf("  words: %d of %d (%.1f%%)\n", pass, total,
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
