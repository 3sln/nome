// Does nome break a paragraph into the lines greedy first fit asks for?
//
// THERE IS NO BROWSER HERE TO ASK, so the rule is stated three ways and the
// gate checks that all three agree:
//
//  1. the corpus records the lines, written out as text a reader can check;
//  2. a SECOND IMPLEMENTATION in this harness re-derives them from the same
//     shaped widths, written straight from the CSS rule;
//  3. six INVARIANTS say what greedy first fit means for any text at all --
//     that the lines cover the paragraph in order, that every break is an
//     opportunity UAX #14 allows, that no line could have taken one more,
//     that a line only overflows when nothing fits, that a mandatory break
//     ends its line, and that the width is the shaper's.
//
// (1) is a regression test, (2) catches a kin bug a Go transcription does not
// share, and (3) is the only one of the three that is a specification.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/floats"
	"nome/graphemes"
	"nome/linebreak"
	"nome/lines"
	"nome/port"
	"nome/shape"
)

// unescape reads `\n`, `\t` and `\uXXXX`, which is how the corpus writes a
// character that would be invisible or ambiguous in a text file.
func unescape(s string) ([]rune, error) {
	var out []rune
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '\\' || i+1 >= len(rs) {
			out = append(out, rs[i])
			continue
		}
		i++
		switch rs[i] {
		case 'n':
			out = append(out, '\n')
		case 't':
			out = append(out, '\t')
		case '\\':
			out = append(out, '\\')
		case 'u':
			if i+4 >= len(rs) {
				return nil, fmt.Errorf("a short \\u escape")
			}
			v, err := strconv.ParseInt(string(rs[i+1:i+5]), 16, 32)
			if err != nil {
				return nil, err
			}
			out = append(out, rune(v))
			i += 4
		default:
			return nil, fmt.Errorf("unknown escape \\%c", rs[i])
		}
	}
	return out, nil
}

// tag turns a four-letter OpenType tag into the integer the shaper wants.
func tag(s string) int32 {
	var v int32
	for i := 0; i < 4; i++ {
		v = v*256 + int32(s[i])
	}
	return v
}

type caseRow struct {
	name  string
	line  int
	font  string
	avail int32
	text  []rune
	want  []string // the expected lines, or nil when the corpus does not say
}

func readCases(path string) ([]caseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []caseRow
	font, name := "LiberationSansBold.ttf", ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimRight(sc.Text(), " \t")
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "@font ") {
			font = strings.TrimSpace(s[6:])
			continue
		}
		if strings.HasPrefix(s, "#") {
			name = strings.TrimSpace(strings.TrimPrefix(s, "#"))
			continue
		}
		if strings.HasPrefix(s, "->") {
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no case", path, n)
			}
			want := []string{}
			if body := strings.TrimSpace(s[2:]); body != "" {
				for _, part := range strings.Split(body, "|") {
					want = append(want, strings.TrimSpace(part))
				}
			}
			rows[len(rows)-1].want = want
			continue
		}
		head, text, ok := strings.Cut(s, "|")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected `<width> | <text>`", path, n)
		}
		avail, err := strconv.Atoi(strings.TrimSpace(head))
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %v", path, n, err)
		}
		body, err := unescape(strings.TrimPrefix(text, " "))
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %v", path, n, err)
		}
		rows = append(rows, caseRow{name: name, line: n, font: font,
			avail: int32(avail), text: body})
	}
	return rows, sc.Err()
}

// kin has no booleans: a flag is an integer, and the harness says so once
// rather than at every call.
func boolTo(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// --- the band corpus (D709): the same fit with floats beside it -------------

type floatRow struct{ side, is, ie, bs, be int32 }

type bandWant struct {
	inline, top int32
	text        string
}

type bandRow struct {
	name                string
	line                int
	font                string
	avail, height, top  int32
	floats              []floatRow
	text                []rune
	want                []bandWant
	told                bool
}

func readBands(path string) ([]bandRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []bandRow
	font, name := "LiberationSansBold.ttf", ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimRight(sc.Text(), " \t")
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "@font ") {
			font = strings.TrimSpace(s[6:])
			continue
		}
		if strings.HasPrefix(s, "#") {
			name = strings.TrimSpace(strings.TrimPrefix(s, "#"))
			continue
		}
		verb, rest, _ := strings.Cut(s, " ")
		rest = strings.TrimSpace(rest)
		switch verb {
		case "band":
			var v [3]int32
			f := strings.Fields(rest)
			if len(f) != 3 {
				return nil, fmt.Errorf("%s:%d: band wants an available "+
					"width, a line height and a top", path, n)
			}
			for i := 0; i < 3; i++ {
				x, err := strconv.Atoi(f[i])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				v[i] = int32(x)
			}
			rows = append(rows, bandRow{name: name, line: n, font: font,
				avail: v[0], height: v[1], top: v[2]})
		case "float":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a float with no band", path, n)
			}
			f := strings.Fields(rest)
			if len(f) != 5 {
				return nil, fmt.Errorf("%s:%d: float wants a side and four "+
					"edges", path, n)
			}
			side := int32(0)
			switch f[0] {
			case "start":
				side = floats.FlSideStart()
			case "end":
				side = floats.FlSideEnd()
			default:
				return nil, fmt.Errorf("%s:%d: no float side %q", path, n, f[0])
			}
			var v [4]int32
			for i := 0; i < 4; i++ {
				x, err := strconv.Atoi(f[i+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				v[i] = int32(x)
			}
			r := &rows[len(rows)-1]
			r.floats = append(r.floats, floatRow{side, v[0], v[1], v[2], v[3]})
		case "text":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a text with no band", path, n)
			}
			body, err := unescape(rest)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows[len(rows)-1].text = body
		case "->":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: an answer with no band", path, n)
			}
			var want []bandWant
			for _, part := range strings.Split(rest, "|") {
				part = strings.TrimSpace(part)
				where, body, ok := strings.Cut(part, " ")
				if !ok {
					return nil, fmt.Errorf("%s:%d: expected "+
						"`<inline>@<top> <the line>`", path, n)
				}
				a, b, ok := strings.Cut(where, "@")
				if !ok {
					return nil, fmt.Errorf("%s:%d: expected "+
						"`<inline>@<top>`, not %q", path, n, where)
				}
				x, err := strconv.Atoi(a)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				y, err := strconv.Atoi(b)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				want = append(want, bandWant{int32(x), int32(y),
					strings.TrimSpace(body)})
			}
			rows[len(rows)-1].want = want
			rows[len(rows)-1].told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not band, float, text or ->",
				path, n, verb)
		}
	}
	return rows, sc.Err()
}

// --- the second implementation of §9.5's two sentences, from the section and
// not from the module: the band a block range has, and the fit that asks for
// one per line.

func bandTo(top, height int32) int32 {
	if height < 1 {
		return top + 1
	}
	return top + height
}

func overlaps(f floatRow, from, to int32) bool {
	// strictly at both ends, and a float of no height narrows nothing
	return f.be > from && f.bs < to && f.bs != f.be
}

func bandEdges(fs []floatRow, from, to, avail int32) (start, end int32) {
	start, end = 0, avail
	for _, f := range fs {
		if !overlaps(f, from, to) {
			continue
		}
		if f.side == floats.FlSideStart() && f.ie > start {
			start = f.ie
		}
		if f.side == floats.FlSideEnd() && f.is < end {
			end = f.is
		}
	}
	return start, end
}

func bandWidth(fs []floatRow, from, to, avail int32) int32 {
	start, end := bandEdges(fs, from, to, avail)
	if end-start < 0 {
		return 0
	}
	return end - start
}

func nextBottom(fs []floatRow, after int32) int32 {
	best := int32(-1)
	for _, f := range fs {
		if f.be > after && (best < 0 || f.be < best) {
			best = f.be
		}
	}
	return best
}

// the first typographic character unit, which is what `too small to contain
// any content` is read as
func unitEnd(text *port.Cells, start, n int32) int32 {
	for i := start; i < n; i++ {
		if graphemes.GrBreakBetween(text, i) == 1 {
			return i + 1
		}
	}
	return n
}

type bandLine struct{ end, inline, top int32 }

func fitBands(text, buf *port.Cells, r bandRow, n int32) []bandLine {
	var got []bandLine
	start, at := int32(0), r.top
	for start < n {
		unit := unitEnd(text, start, n)
		for width(text, buf, start, unit) >
			bandWidth(r.floats, at, bandTo(at, r.height), r.avail) {
			nxt := nextBottom(r.floats, at)
			if nxt < 0 {
				break
			}
			at = nxt
		}
		band := bandWidth(r.floats, at, bandTo(at, r.height), r.avail)
		end := firstEndFrom(text, buf, band, start, n)
		inline, _ := bandEdges(r.floats, at, bandTo(at, r.height), r.avail)
		got = append(got, bandLine{end, inline, at})
		start = end
		at += r.height
	}
	return got
}

// The first line of a fit that begins at `start` -- `fit`'s own loop for one
// line, which is what a per-line band needs and what the whole-paragraph
// version cannot give.
func firstEndFrom(text, buf *port.Cells, avail, start, n int32) int32 {
	best := int32(-1)
	for i := start; i < n; i++ {
		b := linebreak.LbBreakBetween(text, i)
		if b == 0 {
			continue
		}
		end := i + 1
		if width(text, buf, start, end) <= avail {
			best = end
			if b == 2 {
				break
			}
			continue
		}
		if best < 0 {
			best = end
		}
		break
	}
	if best < 0 {
		return n
	}
	return best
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

	fonts := map[string][]byte{}
	load := func(name string) []byte {
		if b, seen := fonts[name]; seen {
			return b
		}
		b, err := os.ReadFile(filepath.Join(repo, "test", "fonts", name))
		if err != nil {
			fmt.Printf("  FAIL cannot read %s: %v\n", name, err)
			os.Exit(1)
		}
		fonts[name] = b
		return b
	}
	rows, err := readCases(filepath.Join(repo, "test", "lines", "runs.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	text := port.NewCells()
	buf, norm, work, plan := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	want := port.NewCells()
	out := port.NewCells()

	for _, row := range rows {
		blob := load(row.font)
		port.CellsDrop(text, 0)
		for _, r := range row.text {
			port.CellsPush(text, int32(r))
		}
		shape.ShDefaultFeatures(want)
		shape.ShShape(blob, text, tag("latn"), tag("dflt"), want, buf, norm,
			work, plan, 0)
		lines.LnFit(text, buf, row.avail, out)
		n := lines.LnLineCount(out)

		// (1) the corpus, if it says
		var got []string
		for i := int32(0); i < n; i++ {
			from, to := lines.LnLineStart(out, i), lines.LnLineEnd(out, i)
			got = append(got, strings.TrimRight(string(row.text[from:to]),
				" \t\n\r"))
		}
		if row.want == nil {
			note(fmt.Sprintf("%s (line %d): no expected lines recorded -- "+
				"nome answers `-> %s`", row.name, row.line,
				strings.Join(got, " | ")))
		}
		if row.want != nil {
			if strings.Join(got, " | ") != strings.Join(row.want, " | ") {
				note(fmt.Sprintf("%s (line %d): %q, the corpus says %q",
					row.name, row.line, strings.Join(got, " | "),
					strings.Join(row.want, " | ")))
				continue
			}
			pass++
		}

		// (2) the same rule, written again
		theirs := fit(text, buf, row.avail, int32(len(row.text)))
		var mine []int32
		for i := int32(0); i < n; i++ {
			mine = append(mine, lines.LnLineEnd(out, i))
		}
		if fmt.Sprint(mine) != fmt.Sprint(theirs) {
			note(fmt.Sprintf("%s (line %d): breaks at %v, the harness says %v",
				row.name, row.line, mine, theirs))
			continue
		}
		pass++

		// (3) the invariants
		cover := int32(0)
		for i := int32(0); i < n; i++ {
			from, to := lines.LnLineStart(out, i), lines.LnLineEnd(out, i)
			if from != cover || to <= from {
				note(fmt.Sprintf("%s (line %d): line %d is [%d,%d) after %d",
					row.name, row.line, i, from, to, cover))
				break
			}
			cover = to
			if to < int32(len(row.text)) && linebreak.LbBreakBetween(text, to-1) == 0 {
				note(fmt.Sprintf("%s (line %d): line %d breaks at %d, which is "+
					"not an opportunity", row.name, row.line, i, to))
				break
			}
			// the width is measured by the HARNESS, not by the module: what
			// hangs off the end of a line is a rule, and a rule checked
			// against itself is a tautology.
			if lines.LnLineWidth(out, i) != width(text, buf, from, to) {
				note(fmt.Sprintf("%s (line %d): line %d says %d, measures %d",
					row.name, row.line, i, lines.LnLineWidth(out, i),
					width(text, buf, from, to)))
				break
			}
			// no line could have taken one more opportunity
			if next := nextOpportunity(text, to, int32(len(row.text))); next > 0 {
				if lines.LnWidth(text, buf, from, next) <= row.avail &&
					linebreak.LbBreakBetween(text, to-1) != 2 {
					note(fmt.Sprintf("%s (line %d): line %d stopped at %d but "+
						"%d would have fitted", row.name, row.line, i, to, next))
					break
				}
			}
			// a line only overflows when not one opportunity fitted
			if lines.LnLineWidth(out, i) > row.avail {
				if first := nextOpportunity(text, from, int32(len(row.text))); first != to {
					note(fmt.Sprintf("%s (line %d): line %d overflows at %d "+
						"though it could have stopped at %d", row.name,
						row.line, i, to, first))
					break
				}
			}
			// a mandatory break ends its line
			for k := from; k+1 < to; k++ {
				if linebreak.LbBreakBetween(text, k) == 2 {
					note(fmt.Sprintf("%s (line %d): line %d spans the hard "+
						"break at %d", row.name, row.line, i, k))
					break
				}
			}
			pass++
		}
		// OVERFLOW-WRAP, css-text-3 5.4: the line that would overflow is cut
		// at a cluster boundary instead. These are invariants rather than
		// hand-written answers, because what the property promises is a
		// property of every line: no line wider than the column unless it is
		// one cluster, every boundary a cluster boundary, and the lines still
		// covering the paragraph.
		for _, ow := range []int32{lines.LnOwBreakWord(), lines.LnOwAnywhere()} {
			cut := port.NewCells()
			lines.LnFitT(text, buf, row.avail, cut, 0, ow)
			m := lines.LnLineCount(cut)
			if len(row.text) == 0 {
				// an empty paragraph is no lines at all, under every value:
				// `ln-fit` says so and the corpus has a row for it
				if m != 0 {
					note(fmt.Sprintf("%s (line %d): an empty paragraph has %d "+
						"lines under overflow-wrap %d", row.name, row.line, m,
						ow))
					continue
				}
				pass++
				continue
			}
			if m == 0 {
				note(fmt.Sprintf("%s (line %d): no lines under overflow-wrap %d",
					row.name, row.line, ow))
				continue
			}
			bad := ""
			at := int32(0)
			for i := int32(0); i < m && bad == ""; i++ {
				from, to := lines.LnLineStart(cut, i), lines.LnLineEnd(cut, i)
				if from != at {
					bad = fmt.Sprintf("line %d starts at %d and the one before "+
						"it ended at %d", i, from, at)
					break
				}
				if to <= from {
					bad = fmt.Sprintf("line %d does not advance", i)
					break
				}
				at = to
				// every boundary is a cluster boundary: 5.5's "CSS never allows
				// soft wrap opportunities within typographic character units"
				if to < int32(len(row.text)) &&
					graphemes.GrBreakBetween(text, to-1) != 1 {
					bad = fmt.Sprintf("line %d ends at %d, inside a cluster",
						i, to)
					break
				}
				// and no line is wider than the column unless it is a single
				// cluster, which is the smallest thing a line can be
				if lines.LnLineWidth(cut, i) > row.avail {
					single := true
					for k := from; k < to-1; k++ {
						if graphemes.GrBreakBetween(text, k) == 1 {
							single = false
							break
						}
					}
					if !single {
						bad = fmt.Sprintf("line %d is %d of %d and is more "+
							"than one cluster", i, lines.LnLineWidth(cut, i),
							row.avail)
						break
					}
				}
			}
			if bad == "" && at != int32(len(row.text)) {
				bad = fmt.Sprintf("the lines end at %d of %d", at,
					len(row.text))
			}
			if bad != "" {
				note(fmt.Sprintf("%s (line %d) under overflow-wrap %d: %s",
					row.name, row.line, ow, bad))
				continue
			}
			pass++
		}
		// AND `normal` IS THE ANSWER IT ALWAYS WAS, which is the delegation:
		// the tailored fit with `normal` is the untailored one, line for line.
		{
			same := port.NewCells()
			lines.LnFitT(text, buf, row.avail, same, 0, lines.LnOwNormal())
			ok := lines.LnLineCount(same) == n
			for i := int32(0); ok && i < n; i++ {
				if lines.LnLineStart(same, i) != lines.LnLineStart(out, i) ||
					lines.LnLineEnd(same, i) != lines.LnLineEnd(out, i) {
					ok = false
				}
			}
			if !ok {
				note(fmt.Sprintf("%s (line %d): the tailored fit with `normal` "+
					"is not the untailored one", row.name, row.line))
				continue
			}
			pass++
		}
		// TEXT-ALIGN: the line's width becomes a position. Three of the four
		// values are an offset and the fourth is a stretch, so they are
		// checked differently -- the offsets against arithmetic written out
		// here, and `justify` against the only thing that makes it justify:
		// the stretched line reaches the far margin EXACTLY.
		for i := int32(0); i < n; i++ {
			from, to := lines.LnLineStart(out, i), lines.LnLineEnd(out, i)
			w := lines.LnLineWidth(out, i)
			for _, c := range []struct {
				align, want int32
			}{
				{lines.LnStart(), 0},
				{lines.LnEnd(), row.avail - w},
				{lines.LnCenter(), (row.avail - w) / 2},
				{lines.LnJustify(), 0},
			} {
				if got := lines.LnOffset(c.align, row.avail, w); got != c.want {
					note(fmt.Sprintf("%s (line %d): line %d aligned %d "+
						"offsets %d, expected %d", row.name, row.line, i,
						c.align, got, c.want))
					break
				}
				pass++
			}
			// the spaces a justified line can stretch at are the ones INSIDE
			// it, counted here without asking the module where the line ends
			opp := int32(0)
			e := to
			for e > from {
				cp := port.CellsAt(text, e-1)
				if cp != 32 && cp != 9 && cp != 10 && cp != 13 {
					break
				}
				e--
			}
			for k := from; k < e; k++ {
				switch port.CellsAt(text, k) {
				case 32, 160, 4961, 65792, 65793, 66463, 67871:
					opp++
				}
			}
			if got := lines.LnOpportunities(text, from, to); got != opp {
				note(fmt.Sprintf("%s (line %d): line %d has %d expansion "+
					"opportunities, counted %d", row.name, row.line, i, got, opp))
				continue
			}
			pass++
			// AND THE SUM IS EXACT. A justified line whose expansions did not
			// add up to the slack would stop short of the margin, by up to
			// one unit per space -- which is visible at the edge of a page.
			// a line with no room does not stretch: every expansion is zero
			if opp > 0 && w >= row.avail {
				for k := int32(0); k < opp; k++ {
					if e := lines.LnExpansion(row.avail, w, opp, k); e != 0 {
						note(fmt.Sprintf("%s (line %d): line %d has no room "+
							"and stretches by %d", row.name, row.line, i, e))
						break
					}
				}
				pass++
			}
			if opp > 0 && w < row.avail {
				sum := w
				for k := int32(0); k < opp; k++ {
					sum += lines.LnExpansion(row.avail, w, opp, k)
				}
				if sum != row.avail {
					note(fmt.Sprintf("%s (line %d): line %d justifies to %d "+
						"of %d", row.name, row.line, i, sum, row.avail))
					continue
				}
				pass++
			}

			// TEXT-ALIGN-LAST, css-text-3 7.3: every line but the last uses
			// `text-align-all`, and the last uses `text-align-last` -- whose
			// `auto` is `text-align-all` unless that is `justify`, and then
			// `start`. A LINE BEFORE A FORCED BREAK IS A LAST LINE TOO, which
			// is why `isLast` is computed here and not from the index alone.
			isLast := i == n-1
			if to > from && linebreak.LbBreakBetween(text, to-1) == 2 {
				isLast = true
			}
			for _, all := range []int32{lines.LnStart(), lines.LnEnd(),
				lines.LnCenter(), lines.LnJustify()} {
				for _, last := range []int32{lines.LnStart(), lines.LnEnd(),
					lines.LnCenter(), lines.LnJustify(),
					lines.LnAlignAuto(), lines.LnAlignMatchParent()} {
					parent := lines.LnCenter()
					want := all
					if isLast {
						switch last {
						case lines.LnAlignMatchParent():
							want = parent
						case lines.LnAlignAuto():
							if all == lines.LnJustify() {
								want = lines.LnStart()
							} else {
								want = all
							}
						default:
							want = last
						}
					}
					got := lines.LnAlignOf(all, last, parent, boolTo(isLast))
					if got != want {
						note(fmt.Sprintf("%s (line %d): line %d with all=%d "+
							"last=%d aligns %d, expected %d", row.name,
							row.line, i, all, last, got, want))
						break
					}
					pass++
				}
			}

			// TEXT-JUSTIFY, 7.4: what the line stretches at. `none` is no
			// opportunities at all, `inter-character` is the grapheme cluster
			// boundaries inside the line, and `auto` is a DECISION -- the text
			// says which, by having separators or not having them.
			// From the DEFINITION and not from the module: the boundaries
			// strictly inside the visible run, which are between k and k+1 for
			// k in [from, e-1). The first version of this loop shared the
			// module's off-by-one at both ends, which is what a second
			// implementation is supposed to catch and does not when the same
			// hand writes both from the same picture.
			clusters := int32(0)
			for k := from; k < e-1; k++ {
				if graphemes.GrBreakBetween(text, k) == 1 {
					clusters++
				}
			}
			if got := lines.LnClusterOpportunities(text, from, to); got != clusters {
				note(fmt.Sprintf("%s (line %d): line %d has %d cluster "+
					"opportunities, counted %d", row.name, row.line, i, got,
					clusters))
				continue
			}
			pass++
			for _, jt := range []int32{lines.LnJtAuto(), lines.LnJtNone(),
				lines.LnJtInterWord(), lines.LnJtInterCharacter()} {
				want := int32(0)
				switch jt {
				case lines.LnJtNone():
					want = 0
				case lines.LnJtInterWord():
					want = opp
				case lines.LnJtInterCharacter():
					want = clusters
				default:
					if opp > 0 {
						want = opp
					} else {
						want = clusters
					}
				}
				if got := lines.LnStretchPoints(text, from, to, jt); got != want {
					note(fmt.Sprintf("%s (line %d): line %d stretches at %d "+
						"points under %d, expected %d", row.name, row.line, i,
						got, jt, want))
					break
				}
				pass++
			}
			// AND AN INTER-CHARACTER LINE REACHES THE MARGIN EXACTLY TOO,
			// which is the same sum over a different count.
			if clusters > 0 && w < row.avail {
				sum := w
				for k := int32(0); k < clusters; k++ {
					sum += lines.LnExpansion(row.avail, w, clusters, k)
				}
				if sum != row.avail {
					note(fmt.Sprintf("%s (line %d): line %d justifies "+
						"between characters to %d of %d", row.name, row.line,
						i, sum, row.avail))
					continue
				}
				pass++
			}
		}

		if cover != int32(len(row.text)) {
			note(fmt.Sprintf("%s (line %d): the lines cover %d of %d",
				row.name, row.line, cover, len(row.text)))
		}
	}

	fmt.Printf("  %d paragraphs broken into lines\n", len(rows))
	if len(rows) < 10 {
		fmt.Printf("  FAIL only %d paragraphs\n", len(rows))
		fail++
	}

	// --- THE SAME FIT BESIDE THE FLOATS (D709). The width is a function of
	// --- the block offset now, so every line is a different question -- and a
	// --- line that fits nothing where it is moves down instead of overflowing.
	bands, err := readBands(filepath.Join(repo, "test", "lines", "bands.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	flts, spots := port.NewCells(), port.NewCells()
	for _, row := range bands {
		blob := load(row.font)
		port.CellsDrop(text, 0)
		for _, r := range row.text {
			port.CellsPush(text, int32(r))
		}
		shape.ShDefaultFeatures(want)
		shape.ShShape(blob, text, tag("latn"), tag("dflt"), want, buf, norm,
			work, plan, 0)
		port.CellsDrop(flts, 0)
		for _, f := range row.floats {
			port.CellsPush(flts, f.side)
			port.CellsPush(flts, f.is)
			port.CellsPush(flts, f.ie)
			port.CellsPush(flts, f.bs)
			port.CellsPush(flts, f.be)
		}
		n := lines.LnFitBand(text, buf, row.avail, out, 0, lines.LnOwNormal(),
			flts, spots, row.top, row.height)
		if n != lines.LnLineCount(out) {
			note(fmt.Sprintf("%s (line %d): answered %d lines and wrote %d",
				row.name, row.line, n, lines.LnLineCount(out)))
			continue
		}

		// (1) the corpus, which a reader can check by eye
		var got []string
		for i := int32(0); i < n; i++ {
			from, to := lines.LnLineStart(out, i), lines.LnLineEnd(out, i)
			got = append(got, fmt.Sprintf("%d@%d %s",
				lines.LnSpotInline(spots, i), lines.LnSpotTop(spots, i),
				strings.TrimRight(string(row.text[from:to]), " \t\n\r")))
		}
		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %s`", row.name, row.line, strings.Join(got, " | ")))
		} else {
			var wanted []string
			for _, w := range row.want {
				wanted = append(wanted, fmt.Sprintf("%d@%d %s", w.inline,
					w.top, w.text))
			}
			if strings.Join(got, " | ") != strings.Join(wanted, " | ") {
				note(fmt.Sprintf("%s (line %d): %q, the corpus says %q",
					row.name, row.line, strings.Join(got, " | "),
					strings.Join(wanted, " | ")))
				continue
			}
			pass++
		}

		// (2) §9.5's two sentences, written again
		theirs := fitBands(text, buf, row, int32(len(row.text)))
		var mine []bandLine
		for i := int32(0); i < n; i++ {
			mine = append(mine, bandLine{lines.LnLineEnd(out, i),
				lines.LnSpotInline(spots, i), lines.LnSpotTop(spots, i)})
		}
		if fmt.Sprint(mine) != fmt.Sprint(theirs) {
			note(fmt.Sprintf("%s (line %d): %v, the harness says %v",
				row.name, row.line, mine, theirs))
			continue
		}
		pass++

		// (3) THE INVARIANTS, which hold whatever the floats are.
		bad := false
		cover := int32(0)
		for i := int32(0); i < n; i++ {
			// the lines cover the text exactly, in order, with no gap
			if lines.LnLineStart(out, i) != cover {
				note(fmt.Sprintf("%s (line %d): line %d starts at %d and the "+
					"one before ended at %d", row.name, row.line, i,
					lines.LnLineStart(out, i), cover))
				bad = true
				break
			}
			cover = lines.LnLineEnd(out, i)
			// a line is inside the column: its band is what is left of `avail`
			// after the floats beside it, and it begins at the band's start
			at := lines.LnSpotTop(spots, i)
			start, end := bandEdges(row.floats, at, bandTo(at, row.height),
				row.avail)
			if lines.LnSpotInline(spots, i) != start {
				note(fmt.Sprintf("%s (line %d): line %d begins at %d and the "+
					"band at %d begins at %d", row.name, row.line, i,
					lines.LnSpotInline(spots, i), at, start))
				bad = true
				break
			}
			if start > end && lines.LnLineWidth(out, i) > 0 {
				// a band of nothing at all, and a line still on it: legal only
				// where no float is left to move past
				if nextBottom(row.floats, at) >= 0 {
					note(fmt.Sprintf("%s (line %d): line %d sits in no band "+
						"at %d with a float below it", row.name, row.line, i,
						at))
					bad = true
					break
				}
			}
			// AND A LINE IS NEVER MOVED FOR NOTHING: if it sits below where
			// the flow put it, the band up there could not hold even the first
			// typographic character unit -- §9.5's own condition.
			flow := row.top
			if i > 0 {
				flow = lines.LnSpotTop(spots, i-1) + row.height
			}
			if at != flow {
				if at < flow {
					note(fmt.Sprintf("%s (line %d): line %d went UP, from %d "+
						"to %d", row.name, row.line, i, flow, at))
					bad = true
					break
				}
				unit := unitEnd(text, lines.LnLineStart(out, i),
					int32(len(row.text)))
				if width(text, buf, lines.LnLineStart(out, i), unit) <=
					bandWidth(row.floats, flow, bandTo(flow, row.height),
						row.avail) {
					note(fmt.Sprintf("%s (line %d): line %d moved from %d to "+
						"%d and its first unit fitted where it was", row.name,
						row.line, i, flow, at))
					bad = true
					break
				}
			}
			pass++
		}
		if bad {
			continue
		}
		if cover != int32(len(row.text)) {
			note(fmt.Sprintf("%s (line %d): the lines cover %d of %d",
				row.name, row.line, cover, len(row.text)))
			continue
		}
		pass++
	}
	fmt.Printf("  %d paragraphs beside floats\n", len(bands))
	if len(bands) < 8 {
		fmt.Printf("  FAIL only %d float cases\n", len(bands))
		fail++
	}
	// --- HYPHENATION IN THE FIT LOOP. `nome.hyphen` answers about one
	// --- word; this is where its answers become line breaks, and where
	// --- the hyphen's own width starts costing something.
	hcheck := func(name, got, want string) {
		if got == want {
			pass++
			return
		}
		fail++
		note(fmt.Sprintf("%s: %q, wanted %q", name, got, want))
	}
	hblob := load("LiberationSansBold.ttf")
	hyText, hyBuf := port.NewCells(), port.NewCells()
	hyWord, hyDot := port.NewCells(), port.NewCells()
	hyGot, hyPts := port.NewCells(), port.NewCells()
	hyOut := port.NewCells()
	setText := func(t string) {
		port.CellsDrop(hyText, 0)
		for _, r := range t {
			port.CellsPush(hyText, int32(r))
		}
		shape.ShDefaultFeatures(want)
		shape.ShShape(hblob, hyText, tag("latn"), tag("dflt"), want, hyBuf,
			norm, work, plan, 0)
	}
	points := func(t string, left, right int32) string {
		setText(t)
		lines.LnHyphens(hyText, hyWord, hyDot, hyGot, hyPts, left, right,
			lines.LnHyAuto())
		var ps []string
		for i := int32(0); i < port.CellsLen(hyPts); i++ {
			ps = append(ps, fmt.Sprint(port.CellsAt(hyPts, i)))
		}
		return strings.Join(ps, " ")
	}
	// The word Liang's own thesis uses, and the points are the ones
	// `bb hyphen` already pins -- this row is that the OFFSETS come back
	// relative to the text and not to the word.
	// A POINT IS COUNTED IN LETTERS AND IS AN EXCLUSIVE END: 2 and 6 are
	// `hy-phenation` and `hyphen-ation`, which is the two places Liang's
	// patterns break this word and not the obvious three.
	hcheck("hyphenation points are indices into the text",
		points("hyphenation", 2, 3), "2 6")
	hcheck("and a word later in the text is offset by where it starts",
		points("a hyphenation", 2, 3), "4 8")
	// A RUN OF NON-LETTERS IS NOT A WORD, so nothing is looked up for it.
	hcheck("digits are not a word", points("12345 67890", 2, 3), "")
	// A NON-LETTER ENDS A WORD, which matters because the patterns are
	// matched against the word: `co-operate` is `co` and `operate`, and a
	// reader that took the whole run would look up a string the dictionary
	// has never seen.
	// `operate` starts at index 3 and breaks after two and four letters,
	// so the points are 5 and 7 -- not the points of `co-operate`.
	hcheck("a hyphen inside a compound ends the word",
		points("co-operate", 2, 3), "5 7")
	// AND THE LIMITS ARE THE CALLER'S: three letters on the left drops the
	// first point, which is what says `left` reaches `hy-breaks`.
	hcheck("the left limit is the caller's", points("hyphenation", 4, 3), "6")

	fitH := func(t string, avail, hyw int32) string {
		setText(t)
		lines.LnHyphens(hyText, hyWord, hyDot, hyGot, hyPts, 2, 3,
			lines.LnHyAuto())
		lines.LnFitHyphens(hyText, hyBuf, avail, hyPts, hyw,
			lines.LnHyAuto(), hyOut)
		var rows []string
		st := lines.LhStride()
		for i := int32(0); i < port.CellsLen(hyOut)/st; i++ {
			from := port.CellsAt(hyOut, i*st)
			to := port.CellsAt(hyOut, i*st+1)
			h := port.CellsAt(hyOut, i*st+lines.LhHyphen())
			mark := ""
			if h == 1 {
				mark = "-"
			}
			rows = append(rows, string([]rune(t)[from:to])+mark)
		}
		return strings.Join(rows, " | ")
	}
	// THE RECORDED WIDTH INCLUDES THE HYPHEN, which nothing above asks:
	// the rows read the line's start and end, and a width that left the
	// hyphen out would break every alignment downstream by one glyph.
	widthAt := func(t string, avail, hyw, line int32) int32 {
		setText(t)
		lines.LnHyphens(hyText, hyWord, hyDot, hyGot, hyPts, 2, 3,
			lines.LnHyAuto())
		lines.LnFitHyphens(hyText, hyBuf, avail, hyPts, hyw,
			lines.LnHyAuto(), hyOut)
		return port.CellsAt(hyOut, line*lines.LhStride()+2)
	}
	setText("hyphenation")
	wide := lines.LnWidth(hyText, hyBuf, 0, 11)
	hcheck("a column that fits the word does not hyphenate it",
		fitH("hyphenation", wide, 0), "hyphenation")
	// NARROW ENOUGH TO NEED A BREAK, and the only opportunities inside a
	// single word are the hyphenator's. The furthest that fits is taken.
	narrow := wide * 6 / 10
	hcheck("a narrow column breaks at a hyphenation point",
		fitH("hyphenation", narrow, 0), "hyphen- | ation")
	// THE HYPHEN COSTS ITS OWN WIDTH, which is the row that says the cost
	// is PAID rather than declared. `at6` is what the first line measures
	// without it, so a hyphen one unit wider than the slack pushes that
	// break over and the earlier one is taken -- and then the same rule
	// applies to what is left, which is why the answer is three lines
	// where the zero-width hyphen gives two.
	at6 := lines.LnWidth(hyText, hyBuf, 0, 6)
	hcheck("and a hyphen too wide for the line is not taken",
		fitH("hyphenation", narrow, narrow-at6+1), "hy- | phen- | ation")
	// A HYPHEN THAT STILL FITS, so the line ends at 6 and its width is
	// what the six characters measure PLUS the hyphen.
	setText("hyphenation")
	fits := (narrow - at6) / 2
	hcheck("a hyphenated line measures with the hyphen in it",
		fmt.Sprint(widthAt("hyphenation", narrow, fits, 0)),
		fmt.Sprint(lines.LnWidth(hyText, hyBuf, 0, 6)+fits))

	// --- `hyphens`, CSS Text 3. All three values are about which break
	// --- opportunities INSIDE a word count, and only one of them takes
	// --- something away.
	fitMode := func(t string, avail, mode int32) string {
		setText(t)
		lines.LnHyphens(hyText, hyWord, hyDot, hyGot, hyPts, 2, 3, mode)
		lines.LnFitHyphens(hyText, hyBuf, avail, hyPts, 0, mode, hyOut)
		var rows []string
		st := lines.LhStride()
		for i := int32(0); i < port.CellsLen(hyOut)/st; i++ {
			from := port.CellsAt(hyOut, i*st)
			to := port.CellsAt(hyOut, i*st+1)
			rows = append(rows, string([]rune(t)[from:to]))
		}
		return strings.Join(rows, " | ")
	}
	// `auto` FINDS THE PATTERNS AND `manual` DOES NOT, which is the whole
	// of what `auto` adds -- the same column, the same word, two answers.
	hcheck("`auto` breaks a word the patterns know",
		fitMode("hyphenation", narrow, lines.LnHyAuto()), "hyphen | ation")
	hcheck("and `manual` leaves it whole and overflowing",
		fitMode("hyphenation", narrow, lines.LnHyManual()), "hyphenation")
	// A SOFT HYPHEN IS THE AUTHOR'S, and `manual` is what honours it. The
	// line breaker offers it already (UAX #14 classes it BA), which is
	// why `manual` needs no code of its own.
	shy := "hy­phenation"
	hcheck("`manual` breaks at a soft hyphen the author wrote",
		fitMode(shy, narrow, lines.LnHyManual()), "hy­ | phenation")
	// AND `none` TAKES IT AWAY, which no other value does.
	hcheck("`none` does not break there at all",
		fitMode(shy, narrow, lines.LnHyNone()), "hy­phenation")
	hcheck("and `none` finds no patterns either",
		fitMode("hyphenation", narrow, lines.LnHyNone()), "hyphenation")
	// A REAL HYPHEN IS SUPPRESSED TOO, because CSS says "characters", and
	// a SPACE is not one of them -- `none` stops words being broken, not
	// lines being made.
	hcheck("`none` suppresses a written hyphen as well",
		fitMode("co\u2010operate", narrow, lines.LnHyNone()), "co\u2010operate")
	hcheck("but a space still breaks under `none`",
		fitMode("aa bb", 1, lines.LnHyNone()), "aa  | bb")

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  lines: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// nextOpportunity is the first break UAX #14 allows after `from`, or -1.
func nextOpportunity(text *port.Cells, from, n int32) int32 {
	for i := from; i < n; i++ {
		if linebreak.LbBreakBetween(text, i) > 0 {
			return i + 1
		}
	}
	return -1
}

// width is the second implementation's own measurement: the shaped advances
// of the clusters a line covers, less the spaces that hang past its end. It
// goes through `sh-slice-width`, which is gated against HarfBuzz, and trims
// the trailing spaces here rather than calling `ln-visible-end`, so the two
// implementations share the shaper and nothing else.
func width(text *port.Cells, buf *port.Cells, from, to int32) int32 {
	e := to
	for e > from {
		cp := port.CellsAt(text, e-1)
		if cp != 32 && cp != 9 && cp != 10 && cp != 13 {
			break
		}
		e--
	}
	return shape.ShSliceWidth(buf, from, e)
}

// fit is the second implementation: the CSS rule written straight out.
func fit(text *port.Cells, buf *port.Cells, avail, n int32) []int32 {
	var ends []int32
	start := int32(0)
	for start < n {
		best := int32(-1)
		for i := start; i < n; i++ {
			b := linebreak.LbBreakBetween(text, i)
			if b == 0 {
				continue
			}
			end := i + 1
			if width(text, buf, start, end) <= avail {
				best = end
				if b == 2 {
					break
				}
				continue
			}
			if best < 0 {
				best = end
			}
			break
		}
		if best < 0 {
			best = n
		}
		ends = append(ends, best)
		start = best
	}
	return ends
}
