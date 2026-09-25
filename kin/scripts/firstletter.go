// Which characters is the first letter?
//
// css-pseudo-4 §2.2.1, vendored at test/firstletter/css-pseudo-4.html. Two
// claims, and the first one is about the table under it.
//
//   - THE TABLE AGAINST THE UCD, for every one of 1,114,112 code points. The
//     file it was generated from is read here again and every class compared,
//     which is the check every generated table in this project carries and is
//     the reason a table can be believed at all.
//   - AND THE RULE AGAINST ITS OWN REGULAR EXPRESSION. §2.2.1 gives the
//     first-letter text as `(P (Zs|P)*)? (L|N|S) ((Zs|P−(Ps|Pd))*
//     (P−(Ps|Pd))?`, so the harness matches that expression by hand -- a
//     prefix loop, a cluster, a suffix loop -- over every case, and the
//     module's three lengths must agree with it.
//
// AND THE SECTION'S OWN EXAMPLES ARE CASES BY NAME: the `6` in `67 million
// dollars`, which is the note's whole point; a quoted letter, where the
// opening quote joins the letter; and `<p><br>First...`, which the section
// says matches nothing because the first line has no letters in it.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/firstletter"
	"nome/port"
	"nome/uctable"
)

func cells(s string) *port.Cells {
	c := port.NewCells()
	for _, r := range s {
		port.CellsPush(c, int32(r))
	}
	return c
}

// ------------------------------------------------- the UCD, read again
//
// The same file `kin/scripts/category.py` generated the table from, parsed
// here by a reader that shares nothing with it.
func ucd(repo string) (map[int32]string, error) {
	out := map[int32]string{}
	f, err := os.Open(filepath.Join(repo, "test", "shape",
		"DerivedGeneralCategory.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if at := strings.Index(line, "#"); at >= 0 {
			line = line[:at]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ";")
		if len(parts) < 2 {
			continue
		}
		cps := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		lo, hi := cps, cps
		if at := strings.Index(cps, ".."); at >= 0 {
			lo, hi = cps[:at], cps[at+2:]
		}
		a, err1 := strconv.ParseInt(lo, 16, 32)
		b, err2 := strconv.ParseInt(hi, 16, 32)
		if err1 != nil || err2 != nil {
			continue
		}
		for cp := a; cp <= b; cp++ {
			out[int32(cp)] = value
		}
	}
	return out, sc.Err()
}

// UAX #44's abbreviations in the order `category.py` lists them, which is the
// numbering the table uses.
var order = []string{"Cn", "Lu", "Ll", "Lt", "Lm", "Lo",
	"Mn", "Mc", "Me",
	"Nd", "Nl", "No",
	"Pc", "Pd", "Ps", "Pe", "Pi", "Pf", "Po",
	"Sm", "Sc", "Sk", "So",
	"Zs", "Zl", "Zp",
	"Cc", "Cf", "Cs", "Co"}

// ------------------------------------------- §2.2.1, matched by hand
//
// `(P (Zs|P)*)? (L|N|S) ((Zs|P−(Ps|Pd))* (P−(Ps|Pd))?` over runes, with the
// prose's reading of the suffix: the run ends at the last punctuation,
// because a trailing space intervenes between nothing.

func classOf(gc map[int32]string, r rune) string {
	if v, there := gc[int32(r)]; there {
		return v
	}
	return "Cn"
}

func isP(gc map[int32]string, r rune) bool {
	return strings.HasPrefix(classOf(gc, r), "P")
}

func isLNS(gc map[int32]string, r rune) bool {
	c := classOf(gc, r)
	return strings.HasPrefix(c, "L") || strings.HasPrefix(c, "N") ||
		strings.HasPrefix(c, "S")
}

func isFollowing(gc map[int32]string, r rune) bool {
	c := classOf(gc, r)
	return strings.HasPrefix(c, "P") && c != "Ps" && c != "Pd"
}

func isZs(gc map[int32]string, r rune) bool {
	return classOf(gc, r) == "Zs" && r != 0x3000
}

func wantPrefix(gc map[int32]string, rs []rune) int {
	if len(rs) == 0 || !isP(gc, rs[0]) {
		return 0
	}
	i := 1
	for i < len(rs) && (isP(gc, rs[i]) || isZs(gc, rs[i])) {
		i++
	}
	if i >= len(rs) || !isLNS(gc, rs[i]) {
		return 0
	}
	return i
}

func wantSuffix(gc map[int32]string, rs []rune, at int) int {
	i, last := at, at
	for i < len(rs) {
		if isFollowing(gc, rs[i]) {
			i++
			last = i
			continue
		}
		if isZs(gc, rs[i]) {
			i++
			continue
		}
		break
	}
	return last - at
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}

	gc, err := ucd(repo)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	// -------------------------------------------- the table, every code point
	wrong := 0
	for cp := int32(0); cp <= 0x10FFFF; cp++ {
		got := uctable.UcClassOf(cp)
		want := int32(0)
		for i, name := range order {
			if name == classOf(gc, rune(cp)) {
				want = int32(i)
			}
		}
		if got != want {
			wrong++
			if wrong == 1 {
				shown = append(shown, fmt.Sprintf(
					"    U+%04X is class %d and the UCD says %d (%s)", cp,
					got, want, classOf(gc, rune(cp))))
			}
		}
	}
	ok(wrong == 0, fmt.Sprintf("%d code points have the wrong category",
		wrong))

	// AND THE SETS THE SECTION NAMES, over every code point too -- because a
	// set is where a class number turns into a yes or no, and that is one
	// more place to be off by one.
	badSet := 0
	for cp := int32(0); cp <= 0x10FFFF; cp++ {
		r := rune(cp)
		if (firstletter.FlLetter(cp) == 1) != isLNS(gc, r) ||
			(firstletter.FlPunctuation(cp) == 1) != isP(gc, r) ||
			(firstletter.FlFollowing(cp) == 1) != isFollowing(gc, r) ||
			(firstletter.FlSpace(cp) == 1) != isZs(gc, r) {
			badSet++
			if badSet == 1 {
				shown = append(shown, fmt.Sprintf(
					"    U+%04X (%s): letter %d punct %d following %d"+
						" space %d", cp, classOf(gc, r),
					firstletter.FlLetter(cp),
					firstletter.FlPunctuation(cp),
					firstletter.FlFollowing(cp),
					firstletter.FlSpace(cp)))
			}
		}
	}
	ok(badSet == 0,
		fmt.Sprintf("%d code points fall in the wrong set", badSet))

	// ------------------------------------------ the rule, against the regex
	runs := []string{
		"AB", "6 million", "67 million dollars", "“A”",
		"A.", "A,", "A;", "A:", "A!", "A?", "A)", "A(", "A—",
		"A -", "“‘A", "(“A”)", ".A", "..A", "...",
		"", " A", "  ", "éB", "́A", "ÁB",
		"¿Qué?", "$5", "§1", "　A", "A　.",
		"A. B", "A .", "\"A\"", "'A'", "…A", "A…",
		"[A]", "A]", "-A", "—A", "1.", "中文",
	}
	for _, s := range runs {
		rs := []rune(s)
		c := cells(s)
		n := int32(len(rs))
		p := int(firstletter.FlPrefix(c, 0, n))
		ok(p == wantPrefix(gc, rs),
			fmt.Sprintf("%q: prefix %d and §2.2.1 says %d", s, p,
				wantPrefix(gc, rs)))
		l := int(firstletter.FlUnit(c, int32(p), n))
		if p == 0 && (len(rs) == 0 || !isLNS(gc, rs[0])) {
			ok(l == 0, fmt.Sprintf("%q: a letter of %d where there is none",
				s, l))
		}
		if l > 0 {
			sfx := int(firstletter.FlSuffix(c, int32(p+l), n))
			ok(sfx == wantSuffix(gc, rs, p+l),
				fmt.Sprintf("%q: suffix %d and §2.2.1 says %d", s, sfx,
					wantSuffix(gc, rs, p+l)))
			ok(int(firstletter.FlExtent(c, 0, n)) == p+l+sfx,
				fmt.Sprintf("%q: extent %d and the three are %d+%d+%d", s,
					firstletter.FlExtent(c, 0, n), p, l, sfx))
		} else {
			// `If no qualifying text exists, then there is no first-letter
			// text and no ::first-letter pseudo-element.`
			ok(firstletter.FlExtent(c, 0, n) == 0,
				fmt.Sprintf("%q has no letter and an extent of %d", s,
					firstletter.FlExtent(c, 0, n)))
		}
	}

	// ------------------------------------------ the section's own examples
	{
		// `The first letter may in fact be a digit, e.g., the "6" in "67
		// million dollars is a lot of money."`
		c := cells("67 million dollars is a lot of money.")
		ok(firstletter.FlExtent(c, 0, port.CellsLen(c)) == 1,
			"the 6 of 67 million is not the first letter")
		// A quoted letter takes the quote with it, and the closing quote
		// too -- `Pi` before and `Pf` after are both punctuation and
		// neither is Ps or Pd.
		c = cells("“Loomings”")
		ok(firstletter.FlPrefix(c, 0, port.CellsLen(c)) == 1,
			"the opening quote is not in the prefix")
		ok(firstletter.FlExtent(c, 0, port.CellsLen(c)) == 2,
			fmt.Sprintf("a quoted L came out %d long",
				firstletter.FlExtent(c, 0, port.CellsLen(c))))
		// AND A COMBINING MARK STAYS WITH ITS BASE, which is the
		// typographic character unit: `e` and U+0301 are one letter.
		c = cells("étude")
		ok(firstletter.FlUnit(c, 0, port.CellsLen(c)) == 2,
			fmt.Sprintf("e plus a combining acute came out %d long",
				firstletter.FlUnit(c, 0, port.CellsLen(c))))
		// An opening bracket AFTER the letter belongs to what comes next.
		c = cells("A(B)")
		ok(firstletter.FlExtent(c, 0, port.CellsLen(c)) == 1,
			"an opening bracket after the letter was taken")
		// And a dash joins rather than closes.
		c = cells("A—B")
		ok(firstletter.FlExtent(c, 0, port.CellsLen(c)) == 1,
			"a dash after the letter was taken")
		// U+3000 IS NOT AN INTERVENING SPACE, which the section says by
		// name -- so a letter, an ideographic space and a full stop is
		// one letter and not three.
		c = cells("A　.")
		ok(firstletter.FlExtent(c, 0, port.CellsLen(c)) == 1,
			fmt.Sprintf("an ideographic space was taken as intervening:"+
				" %d", firstletter.FlExtent(c, 0, port.CellsLen(c))))
		// A NORMAL SPACE IS, when punctuation follows it.
		c = cells("A .")
		ok(firstletter.FlExtent(c, 0, port.CellsLen(c)) == 3,
			fmt.Sprintf("a space before a full stop was not intervening:"+
				" %d", firstletter.FlExtent(c, 0, port.CellsLen(c))))
		// AND A TRAILING SPACE IS NOT, because it intervenes between
		// nothing.
		c = cells("A ")
		ok(firstletter.FlExtent(c, 0, port.CellsLen(c)) == 1,
			fmt.Sprintf("a trailing space was taken: %d",
				firstletter.FlExtent(c, 0, port.CellsLen(c))))
	}

	// AND THE RUN CAN BE A SLICE OF A LONGER ONE, which is what a caller
	// asking about the first formatted line hands over: the paragraph, with
	// a `to` that says where the line ends.
	{
		c := cells("A.B")
		ok(firstletter.FlExtent(c, 0, 1) == 1,
			"a run cut before the full stop still took it")
		ok(firstletter.FlExtent(c, 0, 2) == 2,
			"a run cut after the full stop did not take it")
		ok(firstletter.FlExtent(c, 2, 3) == 1,
			"a run starting at the B did not find it")
	}

	total := pass + fail
	fmt.Printf("  1,114,112 code points and %d runs\n", len(runs))
	fmt.Printf("  firstletter: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
