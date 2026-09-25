// Is the text the text CSS says it is?
//
// css-text-3 §4.1, vendored at test/wspace/css-text-3.html. The section is in
// two halves and they are checked differently, because one of them is
// normative and the other one says it is not.
//
//   - §4.1.1's FOUR STEPS and §4.1.2's TWO TRIMS are rules. They are checked
//     against a second reading of them written in this file -- four steps in
//     four passes over the text, where nome does them in one walk, so the two
//     implementations do not even have the same shape.
//   - §4.1.3's segment break transformation is `UA-defined in this level`, so
//     what can be checked is nome's own decision and the section's own two
//     examples: the English paragraph broken across source lines that joins
//     with spaces, and the Chinese one that joins with nothing. Both are in
//     the specification's text and both are built here.
//
// AND CHROME IS NOT CONSULTED, which D375 is about: for the UA-defined half
// its answer is evidence about Chrome, and for the normative half a printed
// page measures the text after shaping and line breaking have been at it.
// What a second reading buys here is what a corpus cannot.
package main

import (
	"fmt"
	"os"
	"strings"

	"nome/port"
	"nome/wspace"
)

func cells(s string) *port.Cells {
	c := port.NewCells()
	for _, r := range s {
		port.CellsPush(c, int32(r))
	}
	return c
}

func text(c *port.Cells) string {
	var b strings.Builder
	for i := int32(0); i < port.CellsLen(c); i++ {
		b.WriteRune(rune(port.CellsAt(c, i)))
	}
	return b.String()
}

// ------------------------------------------------- §4.1.1, read again
//
// Four steps in four passes, which is the shape the section is written in and
// not the shape nome runs. A run is a []rune throughout.

func collapsible(ws int32) bool {
	return ws == wspace.WsNormal() || ws == wspace.WsNowrap() ||
		ws == wspace.WsPreLine()
}

func keepsBreaks(ws int32) bool {
	return ws == wspace.WsPre() || ws == wspace.WsPreWrap() ||
		ws == wspace.WsPreLine() || ws == wspace.WsBreakSpaces()
}

func spacing(r rune) bool { return r == ' ' || r == '\t' }

// step 1: any sequence of collapsible spaces and tabs immediately preceding
// or following a segment break is removed.
func step1(in []rune) []rune {
	var out []rune
	for i := 0; i < len(in); i++ {
		if !spacing(in[i]) {
			out = append(out, in[i])
			continue
		}
		j := i
		for j < len(in) && spacing(in[j]) {
			j++
		}
		before := j < len(in) && in[j] == '\n'
		after := len(out) > 0 && out[len(out)-1] == '\n'
		if !before && !after {
			out = append(out, in[i:j]...)
		}
		i = j - 1
	}
	return out
}

// step 2: collapsible segment breaks are transformed for rendering according
// to the segment break transformation rules -- first, a break following a
// break is removed; then the rest become a space or nothing.
func step2(in []rune, ws int32) []rune {
	if keepsBreaks(ws) {
		return in
	}
	var out []rune
	for i := 0; i < len(in); i++ {
		if in[i] != '\n' {
			out = append(out, in[i])
			continue
		}
		j := i
		for j < len(in) && in[j] == '\n' {
			j++
		}
		var before, after int32 = -1, -1
		if len(out) > 0 {
			before = int32(out[len(out)-1])
		}
		if j < len(in) {
			after = int32(in[j])
		}
		if wspace.WsRemovesBreak(before, after) == 0 {
			out = append(out, ' ')
		}
		i = j - 1
	}
	return out
}

// step 3: every collapsible tab is converted to a collapsible space.
func step3(in []rune) []rune {
	out := make([]rune, len(in))
	for i, r := range in {
		if r == '\t' {
			r = ' '
		}
		out[i] = r
	}
	return out
}

// step 4: any collapsible space immediately following another collapsible
// space is collapsed. (nome drops it; the advance width this level speaks of
// is line layout's, and what a caller gets back is the text.)
func step4(in []rune) []rune {
	var out []rune
	for _, r := range in {
		if r == ' ' && len(out) > 0 && out[len(out)-1] == ' ' {
			continue
		}
		out = append(out, r)
	}
	return out
}

func phaseOne(s string, ws int32) string {
	in := []rune(s)
	if !collapsible(ws) {
		return s
	}
	return string(step4(step3(step2(step1(in), ws))))
}

// §4.1.2: a sequence of collapsible spaces at the beginning of a line is
// removed; and at the end, as well as any trailing OGHAM SPACE MARK.
func phaseTwo(s string, ws int32) string {
	if !collapsible(ws) {
		return s
	}
	return strings.TrimRight(strings.TrimLeft(s, " "), "  ")
}

func main() {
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

	got := func(s string, ws int32) (string, *port.Cells, *port.Cells) {
		in := cells(s)
		out, from := port.NewCells(), port.NewCells()
		wspace.WsCollapse(in, ws, out, from)
		return text(out), out, from
	}

	values := []struct {
		name string
		id   int32
	}{
		{"normal", wspace.WsNormal()},
		{"pre", wspace.WsPre()},
		{"nowrap", wspace.WsNowrap()},
		{"pre-wrap", wspace.WsPreWrap()},
		{"pre-line", wspace.WsPreLine()},
		{"break-spaces", wspace.WsBreakSpaces()},
	}

	// -------------------------------------------- the four steps, twice
	runs := []string{
		"", " ", "  ", "\t", "\n", "\n\n", " \n ", "A B", "A  B",
		"A\tB", "A \t B", "A\nB", "A\n\nB", "A \n B", " A ", "\nA\n",
		"A\n \n B", "\t\nA", "A\n\t", "A B  C   D", " \t \n \t ",
		"日本", "日\n本", "日 \n 本", "日\n\n本", "A\n日", "日\nA",
		"가\n나", "日\n가", "A ", "A  ", "  A",
	}
	for _, s := range runs {
		for _, v := range values {
			g, out, from := got(s, v.id)
			want := phaseOne(s, v.id)
			ok(g == want,
				fmt.Sprintf("%q as %s: nome %q and §4.1.1 %q", s, v.name,
					g, want))
			// THE MAP IS ONE CELL PER OUTPUT CELL AND POINTS INTO THE
			// INPUT, which is a claim about every case rather than a
			// case of its own: an index out of range or a map of a
			// different length is a map no caller can use.
			ok(port.CellsLen(out) == port.CellsLen(from),
				fmt.Sprintf("%q as %s: %d characters and %d indices",
					s, v.name, port.CellsLen(out), port.CellsLen(from)))
			bad := 0
			for i := int32(0); i < port.CellsLen(from); i++ {
				at := port.CellsAt(from, i)
				if at < 0 || at >= int32(len([]rune(s))) {
					bad++
				}
			}
			ok(bad == 0,
				fmt.Sprintf("%q as %s: %d indices are not in the input",
					s, v.name, bad))
			// AND IT DOES NOT GO BACKWARDS. Collapsing removes
			// characters and never reorders them, so the map rises --
			// which is what lets line layout binary-search it.
			back := 0
			for i := int32(1); i < port.CellsLen(from); i++ {
				if port.CellsAt(from, i) < port.CellsAt(from, i-1) {
					back++
				}
			}
			ok(back == 0,
				fmt.Sprintf("%q as %s: the map goes backwards %d times",
					s, v.name, back))
		}
	}

	// ------------------------------------------------- and both phases
	for _, s := range runs {
		for _, v := range values {
			in := cells(s)
			out, from := port.NewCells(), port.NewCells()
			wspace.WsCollapse(in, v.id, out, from)
			wspace.WsTrim(out, from, v.id)
			want := phaseTwo(phaseOne(s, v.id), v.id)
			ok(text(out) == want,
				fmt.Sprintf("%q as %s, trimmed: nome %q and §4.1.2 %q",
					s, v.name, text(out), want))
			ok(port.CellsLen(out) == port.CellsLen(from),
				fmt.Sprintf("%q as %s, trimmed: %d characters and %d"+
					" indices", s, v.name, port.CellsLen(out),
					port.CellsLen(from)))
		}
	}

	// ------------------------------------- the section's own two examples
	//
	// §4.1.3 does not state the rule but it states the ANSWER twice, in
	// prose and in a figure: an English paragraph broken across source
	// lines reads as one line with spaces at the joins, and a Chinese one
	// reads as one line with nothing at them.
	{
		english := "Here is an English paragraph that\nis broken into " +
			"multiple lines\nin the source code."
		want := "Here is an English paragraph that is broken into " +
			"multiple lines in the source code."
		in := cells(english)
		out, from := port.NewCells(), port.NewCells()
		wspace.WsCollapse(in, wspace.WsNormal(), out, from)
		wspace.WsTrim(out, from, wspace.WsNormal())
		ok(text(out) == want,
			fmt.Sprintf("§4.1.3's English example came out %q", text(out)))

		chinese := "這個段落是那麼長，\n在一行寫不行。最好\n用三行寫。"
		cwant := "這個段落是那麼長，在一行寫不行。最好用三行寫。"
		in = cells(chinese)
		out, from = port.NewCells(), port.NewCells()
		wspace.WsCollapse(in, wspace.WsNormal(), out, from)
		wspace.WsTrim(out, from, wspace.WsNormal())
		ok(text(out) == cwant,
			fmt.Sprintf("§4.1.3's Chinese example came out %q", text(out)))
		// AND THE FULLWIDTH COMMA IS WHY THE RULE IS EAST ASIAN WIDTH
		// AND NOT SCRIPT: the first break in that example follows `，`,
		// which is Common by script and Wide by width. A rule keyed on
		// script would put a space after it.
		ok(wspace.WsRemovesBreak(0xFF0C, 0x5728) == 1,
			"a break after a fullwidth comma was not removed")
		ok(wspace.WsRemovesBreak(',', 0x5728) == 0,
			"a break after an ASCII comma was removed")
	}

	// ------------------------------------------- and Korean is not Chinese
	//
	// The counterexample the decision names: a Hangul syllable is East
	// Asian Wide and Korean is written with word separators, so §4.1.3's
	// own sentence lists Korean beside English.
	{
		ok(wspace.WsRemovesBreak(0xAC00, 0xAC01) == 0,
			"a break between two Hangul syllables was removed")
		ok(wspace.WsRemovesBreak(0x65E5, 0x672C) == 1,
			"a break between two ideographs was not removed")
		ok(wspace.WsRemovesBreak(0x65E5, 0xAC00) == 0,
			"a break between an ideograph and Hangul was removed")
		ok(wspace.WsRemovesBreak(0x30A2, 0x30A4) == 1,
			"a break between two katakana was not removed")
		// AND THE EDGE OF THE TEXT IS NOT EAST ASIAN, which is the
		// conservative answer: there is nothing to join.
		ok(wspace.WsRemovesBreak(-1, 0x65E5) == 0,
			"a break at the start of the text was removed")
		ok(wspace.WsRemovesBreak(0x65E5, -1) == 0,
			"a break at the end of the text was removed")
	}

	// ------------------------------------------ what the keywords answer
	//
	// Three questions and six values, and the one that matters is that
	// `pre-line` answers them differently from every other value: its
	// spaces collapse and its breaks do not. A module with one flag could
	// not hold it, and a table with one column would not either.
	{
		for _, v := range values {
			ok(wspace.WsCollapses(v.id) == b32(collapsible(v.id)),
				fmt.Sprintf("%s collapses: nome says %d", v.name,
					wspace.WsCollapses(v.id)))
			ok(wspace.WsKeepsBreaks(v.id) == b32(keepsBreaks(v.id)),
				fmt.Sprintf("%s keeps breaks: nome says %d", v.name,
					wspace.WsKeepsBreaks(v.id)))
		}
		ok(wspace.WsCollapses(wspace.WsPreLine()) == 1 &&
			wspace.WsKeepsBreaks(wspace.WsPreLine()) == 1,
			"pre-line is not in both lists")
		ok(wspace.WsWraps(wspace.WsNowrap()) == 0 &&
			wspace.WsWraps(wspace.WsPre()) == 0 &&
			wspace.WsWraps(wspace.WsPreWrap()) == 1,
			"the wrapping question is not §3's")
	}

	// AND TWO BLANK LINES UNDER pre-line ARE TWO LINE FEEDS, which is the
	// difference between `pre-line` and `normal` that is not about spaces
	// -- §4.1.3 says its breaks `are not collapsible`, so nothing removes
	// the second one.
	{
		in := cells("A\n\n \n B")
		out, from := port.NewCells(), port.NewCells()
		wspace.WsCollapse(in, wspace.WsPreLine(), out, from)
		ok(text(out) == "A\n\n\nB",
			fmt.Sprintf("pre-line gave %q", text(out)))
		in = cells("A\n\n \n B")
		out, from = port.NewCells(), port.NewCells()
		wspace.WsCollapse(in, wspace.WsNormal(), out, from)
		ok(text(out) == "A B",
			fmt.Sprintf("normal gave %q", text(out)))
	}

	// AND A STRING IS ONE LINE, which is what css-gcpm-3 §1.1.1.1 asks
	// for: `the string value of the element, determined as if
	// white-space: normal had been set`.
	{
		in := cells("  Chapter\n  One\t ")
		out, from := port.NewCells(), port.NewCells()
		wspace.WsString(in, out, from)
		ok(text(out) == "Chapter One",
			fmt.Sprintf("the string value came out %q", text(out)))
	}

	total := pass + fail
	fmt.Printf("  %d runs, six values, both phases\n", len(runs))
	fmt.Printf("  wspace: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}

func b32(v bool) int32 {
	if v {
		return 1
	}
	return 0
}
