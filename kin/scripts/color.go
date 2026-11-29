package main

// How much of css-parsing-tests' colour corpus does nome answer?
//
// The corpus is a flat array of input/expected pairs. `expected` is null for
// "not a colour" and otherwise a CSS serialisation -- `rgb(r, g, b)` when the
// colour is opaque and `rgba(r, g, b, a)` when it is not. nome answers a kind
// and four integers, so the harness serialises them and compares strings,
// which is the only normalisation here and is stated rather than assumed.

import (
	"encoding/json"
	"fmt"
	"math"
	"nome/convert"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/port"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// answer runs one input through the tokenizer and the value layer.
//
// THE CONTEXT IS WPT'S DEFAULT, sixteen pixels, and it has to be: 38 of these
// rows are `sign(1em - 10px)` inside a channel, which the tests use precisely
// to make a colour depend on one. With no context that is unresolvable and
// the row is a deferral; with 16px it is `+1`, and
// `hsl(calc(50deg + (sign(1em - 10px) * 10deg)), ...)` is hue 60 as the
// expectation says. So the sixteen is not a convenience -- it is the
// condition the expectations were written under, and reading it back off them
// is what says so.
//
// The root size is the same sixteen, and the viewport is left at zero because
// no row here uses a viewport unit. A row that uses a CONTAINER unit (B24,
// D1400) carries its container's width, `cq` pixels -- WPT's `#container`,
// an `inline-size` container whose width the test script sets before it --
// which becomes the context's container inline size; 0 for none.
func answer(src string) string { return answerIn(src, 0) }

func answerIn(src string, cq float64) string {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	out := port.NewCells()
	mp, mo := port.NewCells(), port.NewCells()
	ms, mc := port.NewCells(), port.NewCells()
	cssvalues.CtxFill(mc, 16*64, 16*64, 0, 0, 0, 0, 0, 0, 0)
	if cq > 0 {
		port.CellsSet(mc, cssvalues.CxCqi(), int32(cq*64))
	}
	return showColor(out, cssvalues.ParseColorRange(out, mp, mo, ms, mc, b,
		toks, 0, port.CellsLen(toks)))
}

// skeleton is a colour with its numbers taken out -- `rgb(255, 0, 0)` is
// `rgb(, , )` -- which is what WPT compares EXACTLY on a fuzzy row. The
// space keyword, the function name and the shape of the separators all
// survive it; only the digits and their points do not.
func skeleton(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if (s[i] >= '0' && s[i] <= '9') || s[i] == '.' {
			continue
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

// numbers is every number in a colour, read as WPT reads them: split on a
// space, a `(` or a `,`, and take each piece through JavaScript's
// `parseFloat`, which reads a leading number and ignores whatever follows.
// So `0.5)` is a half and `/` is not a number at all.
func numbers(s string) []float64 {
	var out []float64
	for _, piece := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '(' || r == ','
	}) {
		j := 0
		if j < len(piece) && (piece[j] == '+' || piece[j] == '-') {
			j++
		}
		k := j
		for k < len(piece) && piece[k] >= '0' && piece[k] <= '9' {
			k++
		}
		if k < len(piece) && piece[k] == '.' {
			k++
			for k < len(piece) && piece[k] >= '0' && piece[k] <= '9' {
				k++
			}
		}
		if k == j || (k == j+1 && piece[j] == '.') {
			continue
		}
		if v, err := strconv.ParseFloat(piece[:k], 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// fuzzyEqual is `css/support/color-testcommon.js`'s own comparison,
// transcribed: the two skeletons must be equal and the two lists of numbers
// must be the same length and within `eps` of one another.
//
// IT BOUNDS AND DOES NOT SETTLE, which is the corpus's decision and not
// this harness's (D462). nome answers exactly and WPT's expectations come
// from a browser's doubles printed to a few places, so the last digits of
// these rows are not a question anyone can answer -- what they can say is
// that the two are within a hundredth, which for an sRGB component is a
// part in a hundred and for a hue in degrees a part in thirty-six thousand.
func fuzzyEqual(got, want string, eps float64) bool {
	if skeleton(got) != skeleton(want) {
		return false
	}
	a, b := numbers(got), numbers(want)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > eps {
			return false
		}
	}
	return true
}

// luma is the relative luminance `contrast-color()` decides on, for one
// colour written as CSS. It goes through the parser and the same
// `contrast-luma` the function itself calls, so what the law above scores is
// the CHOICE and not a second transcription of the luminance.
func luma(src string) int32 {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	out := port.NewCells()
	mp, mo := port.NewCells(), port.NewCells()
	ms, mc := port.NewCells(), port.NewCells()
	cssvalues.CtxFill(mc, 16*64, 16*64, 0, 0, 0, 0, 0, 0, 0)
	k := cssvalues.ParseColorRange(out, mp, mo, ms, mc, b, toks, 0,
		port.CellsLen(toks))
	if k != cssvalues.CkRgba() && k != cssvalues.CkSpace() {
		return -1
	}
	sp := cssvalues.MixSrcSpace(out, 0)
	return cssvalues.ContrastLuma(sp, cssvalues.MixSrcComp(out, 0, 0),
		cssvalues.MixSrcComp(out, 0, 1), cssvalues.MixSrcComp(out, 0, 2))
}

// exclusions reads the inputs this harness does not score, with a reason.
func exclusions(path string) map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var in string
		if json.Unmarshal([]byte(line), &in) == nil {
			out[in] = true
		}
	}
	return out
}

// four is the Color 4 corpus. An expectation is a LIST, because WPT allows
// more than one acceptable serialisation for a row -- `rgb(2.5, 3.4, 4.6)`
// may come out either rounded or not -- and `deferred` carries the count of
// what `extract.py` left out, and why, beside it.
type fourRow struct {
	In   string   `json:"in"`
	Want []string `json:"want"`
	// THE ROW'S OWN TOLERANCE, and it is the CORPUS's and not this
	// harness's. WPT states these rows with `fuzzy_test_computed_color`,
	// which compares them through `assert_array_approx_equals` at an
	// epsilon defaulting to 0.01 -- because, in its own words, `color-mix`
	// and relative colour syntax "perform float arithmetic on color
	// channels". A row with no epsilon is compared exactly, as every row
	// in this corpus was before one of these files was vendored.
	Eps float64 `json:"eps"`
	// B24 (D1400): the width of the row's query container in pixels, for
	// a row that uses a container unit.
	Cq float64 `json:"cq"`
}

type four struct {
	Rows []fourRow `json:"rows"`
	// THE ROWS AND NOT A COUNT. `extract.py` used to record only how
	// many rows each deferral swallowed, which made them unauditable:
	// the roadmap claimed for a long time that nothing in the corpus
	// reached Color 4's wider `hsl()`, while the file was quietly
	// counting six rows that did, and there was no way to see them
	// without editing the extractor.
	Deferred map[string][]struct {
		In   string   `json:"in"`
		Want []string `json:"want"`
	} `json:"deferred"`
}

func main() {
	dirs, filter, verbose := strings.Split(os.Args[1], ":"), os.Args[2], os.Args[3]
	dir := dirs[0]
	if strings.HasPrefix(filter, "=") {
		in := filter[1:]
		fmt.Printf("  %q -> %q\n", in, answer(in))
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	for _, d := range dirs[1:] {
		for in := range exclusions(filepath.Join(d, "exclusions.txt")) {
			skip[in] = true
		}
	}
	pass, fail, excluded := 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	// WHAT THE CORPUS CANNOT HOLD. WPT's computed-value tests carry only
	// values that ARE colours, so nothing in them can show that the legacy
	// comma syntax refuses `none` -- Color 4 gives that form Color 3's
	// grammar, where a component is a number or a percentage and nothing
	// else. A mutation accepting `none` after a comma passed every one of
	// 5239 rows, which is how this list came to be written.
	//
	// An empty expectation means `not a colour`, which is what `score`
	// already takes for every other refusal.
	refusals := []string{
		"rgb(none, 0, 0)",
		"rgb(0, none, 0)",
		"rgb(0, 0, none)",
		"rgba(0, 0, 0, none)",
		"rgb(0, 0, 0, none)",
		"hsl(120, none, 50%)",
		"hsl(120, 100%, none)",
		"hsla(120, 100%, 50%, none)",
		"hsl(none, 100%, 50%)",
		// ALL THREE MISSING AT ONCE is its own case, and a surviving
		// mutation is what said so: `rgb(none, 0, 0)` is refused by the
		// rule that the legacy form's kinds must AGREE, whether or not
		// `none` is tested for -- but `rgb(none, none, none)` agrees with
		// itself, so only the `none` test refuses it.
		"rgb(none, none, none)",
		"rgba(none, none, none, none)",
		"hsl(none, none, none)",
		"hwb(none, none, none)",
		// A SPACE KEYWORD IS THE WHOLE NAME AND NOT A PREFIX OF ONE, and
		// a corpus of valid values cannot say so -- no row spells half a
		// keyword. A mutation that dropped the length test passed all
		// 5778 rows. Both directions: shorter than the entry and longer.
		"color(srg 0 0 0)",
		"color(xy 0 0 0)",
		"color(srgb-line 0 0 0)",
		"color(display-p 0 0 0)",
		"color(prophoto 0 0 0)",
		"color(srgbb 0 0 0)",
		"color(xyz-d650 0 0 0)",
		"color(notaspace 0 0 0)",
	}
	// THE ROUNDING RULE IS A LAW AND NOT A ROW, because the corpus cannot
	// state it and Chrome cannot settle it.
	//
	// Every percentage in `color-computed-lab.html` scales EXACTLY --
	// `lab(20% -50% 90%)` is -50 times five quarters and there is no
	// remainder anywhere in the file -- so a mutation that truncated
	// instead of rounding half away from zero changed no score at all.
	//
	// AND CHROME IS NOT THE AUTHORITY HERE. `lab(0 0.720002% 0)` is
	// 0.00720002 times 125, which is 0.9000025 EXACTLY -- a tie. SPEC 7.1
	// rule 4 says nome rounds half away from zero, so nome answers
	// 0.900003; Chrome answers 0.900002, and does so on the negative too,
	// because its arithmetic is binary floating point and the tie lands
	// wherever the nearest double does. That is D375's rule: a corpus
	// whose authority is another implementation cannot settle behaviour
	// that implementation is itself choosing. So these four are scored
	// against THE SPEC, and the divergence from Chrome is stated rather
	// than inherited.
	laws := []struct{ In, Want string }{
		{"lab(0 0.720002% 0)", "lab(0 0.900003 0)"},
		{"lab(0 -0.720002% 0)", "lab(0 -0.900003 0)"},
		{"lab(0 0 0.720002%)", "lab(0 0 0.900003)"},
		{"lch(0 0.600001% 0)", "lch(0 0.900002 0)"},
	}
	fuzzy, loose := 0, 0.0
	score := func(in string, eps float64, cq float64, want ...string) {
		if filter != "" && !strings.Contains(in, filter) {
			return
		}
		if skip[in] {
			excluded++
			return
		}
		got := answerIn(in, cq)
		for _, w := range want {
			if got == w {
				pass++
				return
			}
		}
		// AND THEN THE ROW'S OWN TOLERANCE, if it stated one. An exact
		// answer is counted as exact whatever the tolerance says, which
		// is why this comes second: `fuzzy` is the number of rows that
		// NEEDED the corpus's epsilon, and a corpus that scores itself
		// with one should still be told how many it spent.
		if eps > 0 {
			for _, w := range want {
				if fuzzyEqual(got, w, eps) {
					pass++
					fuzzy++
					// AS A FRACTION OF THE ROW'S OWN EPSILON, because
					// the corpus states several: 0.01 by default, 0.1
					// where it prints two decimal places, 0.0001 where
					// it prints more. An absolute worst would be a
					// measure of which rows are in the file.
					for i, x := range numbers(got) {
						if n := numbers(w); i < len(n) {
							if d := math.Abs(x-n[i]) / eps; d > loose {
								loose = d
							}
						}
					}
					return
				}
			}
		}
		fail++
		buckets[bucket(want[0], got)]++
		if verbose == "-v" && shown < 12 {
			shown++
			fmt.Printf("    %-32q want %-24q got %q\n", in, want[0], got)
		}
	}
	for _, name := range []string{"color3.json", "color3_keywords.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			fmt.Printf("  SKIP %s missing\n", name)
			continue
		}
		var rows []interface{}
		if json.Unmarshal(raw, &rows) != nil {
			fmt.Printf("  SKIP %s unreadable\n", name)
			continue
		}
		for i := 0; i+1 < len(rows); i += 2 {
			in, _ := rows[i].(string)
			want := ""
			if s, ok := rows[i+1].(string); ok {
				want = s
			}
			score(in, 0, 0, want)
		}
	}
	three := pass + fail
	deferred := map[string]int{}
	if len(dirs) > 1 {
		raw, err := os.ReadFile(filepath.Join(dirs[1], "color4.json"))
		if err != nil {
			fmt.Println("  SKIP color4.json missing -- run test/color4/extract.py")
		} else {
			var c four
			if json.Unmarshal(raw, &c) != nil {
				fmt.Println("  SKIP color4.json unreadable")
			} else {
				for k, v := range c.Deferred {
					deferred[k] = len(v)
				}
				for _, r := range c.Rows {
					score(r.In, r.Eps, r.Cq, r.Want...)
				}
			}
		}
	}
	// A LAW IS NOT A ROW, and this is where the two meet: `score`
	// compares one input against one expectation, and what follows
	// compares a PROPERTY of many answers. Both count into the same
	// total, because both are things that have to hold.
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose == "-v" && shown < 12 {
			shown++
			fmt.Printf("    %s\n", what)
		}
	}

	// ------------------------------------------ `contrast-color()`
	//
	// css-color-5 §8 SPECIFIES TWO SENTENCES AND LEAVES THE REST TO THE
	// UA: the answer is white or black, whichever contrasts more with
	// the argument as a background, and white when they contrast
	// equally. `color-computed-contrast-color-function.html` says the
	// same thing by accepting EITHER answer for every one of its
	// seventeen rows -- so it is not vendored, because a corpus that
	// cannot be failed is not a gate, and D430's rule says a file that
	// yields nothing does not belong in `wpt/`.
	//
	// WHAT IS SCORED HERE IS WHAT IS ACTUALLY CONSTRAINED, over the
	// corpus's own seventeen inputs: the answer is one of two colours,
	// the tie falls to white, and the answer meets WCAG 2.1 §1.4.3 for
	// AA large text -- which the specification requires in the same
	// breath as advising against the algorithm that guarantees it.
	{
		// FIFTEEN OF THE SEVENTEEN. `contrast-color(currentcolor)` is
		// the cascade's question, exactly as every other `currentcolor`
		// row is, and `buttonface` is a system colour this build does
		// not have. Both are named here rather than quietly dropped.
		inputs := []string{
			"contrast-color(white)", "contrast-color(black)",
			"contrast-color(pink)",
			"contrast-color(color(srgb 1 0 1 / 0.5))",
			"contrast-color(lab(0.2 0.5 0.2))",
			"contrast-color(color(srgb 10 10 10))",
			"contrast-color(color(srgb -10 -10 -10))",
			"contrast-color(contrast-color(pink))",
			"contrast-color(color(srgb calc(1 + 1 / 1) calc(1 + 1 / 1)" +
				" calc(1 + 1 / 1)))",
			"contrast-color(color-mix(in srgb, blue, green))",
			"contrast-color(rgb(from orange r g b))",
			"contrast-color(transparent)",
			"contrast-color(rgba(255, 255, 255, 0.2))",
			"contrast-color(blue)", "contrast-color(rgb(128 128 128))",
		}
		two, floor, wf := 0, 99.0, ""
		for _, in := range inputs {
			got := answer(in)
			if got != "rgb(0, 0, 0)" && got != "rgb(255, 255, 255)" {
				two++
				continue
			}
			// AND THE FLOOR IS MEASURED. The contrast ratio is
			// `(L1 + 0.05)/(L2 + 0.05)` over WCAG's relative
			// luminance, which is the Y of CIE XYZ -- the same
			// number `contrast-luma` answers, read back here
			// through the arithmetic rather than through a second
			// transcription of it.
			// A LUMINANCE IS AT `nome.convert`'s 2^24 AND NOT AT THE
			// VALUE LAYER'S MILLION, which is the one scale question
			// this law has to get right: `contrast-luma` answers the
			// Y of CIE XYZ and lives on the converter's side of the
			// boundary.
			y := float64(luma(in[len("contrast-color(") : len(in)-1])) /
				float64(convert.CvOne())
			hi, lo := 1.0, y
			if got == "rgb(0, 0, 0)" {
				hi, lo = y, 0.0
			}
			if r := (hi + 0.05) / (lo + 0.05); r < floor {
				floor, wf = r, in
			}
		}
		ok(two == 0, fmt.Sprintf("%d of contrast-color()'s answers are"+
			" neither black nor white", two))
		// THREE TO ONE, which is WCAG 2.1 §1.4.3's AA threshold for
		// large text and is what css-color-5 says the answer should
		// still meet. It is a bound on the CHOICE and not on the
		// algorithm: no colour has both its contrasts below three,
		// because the two multiply to `1.05/0.05`, which is twenty-one.
		ok(floor >= 3, fmt.Sprintf("contrast-color() answered %.4f to"+
			" one at %s, under WCAG AA for large text", floor, wf))
		// AND THE TIE FALLS TO WHITE, which is the one thing
		// css-color-5 settles about the choice. The two contrasts are
		// equal when `(20L + one)^2 == 21·one^2`; at 2^24 that lands
		// between two integers, so the law is that the larger of them
		// is black, the smaller is white, and they are adjacent.
		lum := int32(0)
		for lum < convert.CvOne() && cssvalues.ContrastWhite(lum) == 1 {
			lum++
		}
		ok(lum > 0 && lum < convert.CvOne() &&
			cssvalues.ContrastWhite(lum-1) == 1 &&
			cssvalues.ContrastWhite(lum) == 0,
			fmt.Sprintf("the tie is not a single unit wide, at %d", lum))
		// AND IT IS THE RIGHT UNIT: the exact threshold is
		// `sqrt(0.0525) - 0.05`, and the two integers either side of it
		// are the two the loop just found.
		exact := (math.Sqrt(0.0525) - 0.05) * float64(convert.CvOne())
		ok(float64(lum-1) <= exact && exact < float64(lum),
			fmt.Sprintf("the tie is at %d and not at %.4f", lum, exact))
		fmt.Printf("  contrast-color() answers black or white for %d of"+
			" the corpus's %d inputs, at worst %.2f to one -- WCAG AA"+
			" for large text is 3 -- and the tie falls to white at a"+
			" luminance of %d units of 2^24\n", len(inputs), 17, floor,
			lum-1)
	}

	// And the refusals the corpus has no place for.
	for _, in := range refusals {
		score(in, 0, 0, "")
	}
	for _, l := range laws {
		score(l.In, 0, 0, l.Want)
	}
	total := pass + fail
	fmt.Printf("  colour: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if total > three {
		fmt.Printf("    %d of them are Color 4 computed values from WPT\n",
			total-three)
	}
	if fuzzy > 0 {
		fmt.Printf("    %d of those are scored with the corpus's own"+
			" epsilon and not exactly, the widest using %.1f%% of it\n",
			fuzzy, 100*loose)
	}
	var why []string
	for k := range deferred {
		why = append(why, k)
	}
	sort.Strings(why)
	for _, k := range why {
		fmt.Printf("    %d deferred: %s\n", deferred[k], k)
	}
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
	}
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range buckets {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for _, r := range rs {
		fmt.Printf("    %-26s %d\n", r.k, r.v)
	}
	// A GATE ON BOTH HALVES, now that both are green. The Color 4 half was
	// scored without gating while it was not, which is the discipline P2.6e
	// settled: a corpus becomes a gate once it is green, and not before,
	// because the way to make it green early is to vendor only the rows that
	// pass.
	if fail > 0 {
		os.Exit(1)
	}
}

// bucket names the SHAPE of a failure, so that a hundred of them read as
// three problems rather than a hundred.
func bucket(want, got string) string {
	switch {
	case want == "" && got != "":
		return "accepted-a-non-colour"
	case want != "" && got == "":
		return "refused-a-colour"
	case head(want) != head(got):
		return "wrong-kind"
	}
	if !strconv.CanBackquote(want) {
		return "wrong-value"
	}
	return "wrong-value"
}

func head(s string) string {
	if i := strings.IndexByte(s, '('); i >= 0 {
		return s[:i]
	}
	return s
}
