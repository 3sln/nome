package main

// Does nome read a CSS length the way the CSS Values tests say?
//
// Five vendored WPT files -- see `test/css-lengths/`. Each is a SUITE with its
// own context, because each declares its own font size and containing block.
// Two row shapes:
//
//   computed  a value and what it computes to, as `<n>px`. The EXPECTED side
//             is parsed by Go's own `strconv`, deliberately: scoring nome's
//             parse against nome's parse would let a bug in it cancel itself
//             out.
//
//   equal     two values the file says have the same used value, without
//             saying what either one is. This is the only oracle that pins
//             `cm`, `mm`, `Q`, `in`, `pt` and `pc` to the pixel, and it pins
//             them as a chain rather than one at a time.

import (
	"encoding/json"
	"fmt"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/port"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type row struct {
	A    string `json:"a"`
	B    string `json:"b"`
	Type string `json:"type"`
	Font int32  `json:"font"`
}

type suite struct {
	File string `json:"file"`
	Mode string `json:"mode"`
	Ctx  struct {
		Font  int32 `json:"font"`
		Basis int32 `json:"basis"`
		Vw    int32 `json:"vw"`
		Vh    int32 `json:"vh"`
	} `json:"ctx"`
	Rows []row `json:"rows"`
}

type corpus struct {
	Suites       []suite `json:"suites"`
	NotExtracted int     `json:"notExtracted"`
}

// context builds the `Cells` a relative unit is resolved against.
//
// THE FONT METRICS ARE THE HARNESS'S, NOT THE CORPUS'S, and they have to be:
// `min(1ex, 2ex)` says nothing about what an ex is. They are set to plausible
// fractions of the font size. Every row that uses them compares like with
// like, so no choice of value can make a row pass or fail -- only a choice of
// ZERO could, by making both sides zero, which is why they are not zero.
func context(fontPx, basisPx, vw, vh int32) *port.Cells {
	c := port.NewCells()
	for i := int32(0); i < cssvalues.CtxSize(); i++ {
		port.CellsPush(c, 0)
	}
	set := func(k, v int32) { port.CellsSet(c, k, v) }
	set(cssvalues.CxFontSize(), fontPx)
	set(cssvalues.CxRootFontSize(), 16*64)
	set(cssvalues.CxEx(), fontPx/2)
	set(cssvalues.CxRex(), 16*64/2)
	set(cssvalues.CxCh(), fontPx/2)
	set(cssvalues.CxRch(), 16*64/2)
	set(cssvalues.CxCap(), fontPx*7/10)
	set(cssvalues.CxRcap(), 16*64*7/10)
	set(cssvalues.CxIc(), fontPx)
	set(cssvalues.CxRic(), 16*64)
	set(cssvalues.CxLh(), fontPx*3/2)
	set(cssvalues.CxRlh(), 16*64*3/2)
	set(cssvalues.CxVw(), vw)
	set(cssvalues.CxVh(), vh)
	set(cssvalues.CxBasis(), basisPx)
	set(cssvalues.CxBasisOk(), 1)
	return c
}

// resolve runs a value all the way through: tokenize, compile to a math
// program, evaluate against a context. A plain `10px` takes the same path as
// `calc(1em + 2px)`, which is the point of the math layer having one entry.
// Answers the type as well as the value, because `sign(-1px)` is a number and
// a row that compared only numbers would not notice.
func resolve(src string, ctx *port.Cells) (int32, int32, bool) {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	prog, ops := port.NewCells(), port.NewCells()
	if cssvalues.ParseMath(prog, ops, b, toks) != 1 {
		return 0, 0, false
	}
	stack := port.NewCells()
	t := cssvalues.EvalMath(stack, prog, ctx)
	if t == cssvalues.EvInvalid() {
		return 0, 0, false
	}
	return t, cssvalues.MathValue(stack), true
}

// wantPx reads the corpus's expected `<n>px` with Go's own arithmetic.
func wantPx(s string) (int32, bool) {
	if !strings.HasSuffix(s, "px") {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	if err != nil {
		return 0, false
	}
	return int32(f*64 + 0.5), true
}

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

func dump(c *port.Cells) []int32 {
	var out []int32
	for i := int32(0); i < port.CellsLen(c); i++ {
		out = append(out, port.CellsAt(c, i))
	}
	return out
}

func show(t, v int32) string {
	if t == cssvalues.EvNumber() {
		return fmt.Sprintf("number %d (%.4f)", v, float64(v)/1000000)
	}
	return fmt.Sprintf("%d/64px (%.4f)", v, float64(v)/64)
}

// nomeType says whether nome has a value type for what the corpus labelled
// this row. THE LABEL IS THE CORPUS'S OWN, which is what makes this a filter
// rather than an excuse: a row marked `{type:'time'}` is asking about seconds,
// and nome has no time value because a page has no timeline.
func nomeType(t string) bool {
	switch t {
	case "", "number", "integer", "length":
		return true
	}
	return false
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "lengths.json"))
	if err != nil {
		fmt.Println("  SKIP lengths.json missing -- run test/css-lengths/extract.py")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP lengths.json unreadable")
		return
	}
	if strings.HasPrefix(filter, "=") {
		src := filter[1:]
		ctx := context(16*64, 100*64, 200*64, 100*64)
		b := []byte(src)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, b)
		prog, ops := port.NewCells(), port.NewCells()
		pm := cssvalues.ParseMath(prog, ops, b, toks)
		t, v, ok := resolve(src, ctx)
		fmt.Printf("  %q -> parse %d, program %v; %s (ok %v)\n",
			src, pm, dump(prog), show(t, v), ok)
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, excluded, otherType, within := 0, 0, 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	note := func(kind, what, want, got string) {
		fail++
		buckets[kind]++
		if verbose == "-v" && shown < 12 {
			shown++
			fmt.Printf("    %s: %s\n      want %s, got %s\n", kind, what, want, got)
		}
	}
	for _, s := range c.Suites {
		for _, r := range s.Rows {
			what := r.A
			if s.Mode == "equal" {
				what = r.A + " == " + r.B
			}
			if filter != "" && !strings.Contains(what, filter) {
				continue
			}
			if !nomeType(r.Type) {
				otherType++
				continue
			}
			if skip[r.A] {
				excluded++
				continue
			}
			font := s.Ctx.Font
			if r.Font != 0 {
				font = r.Font
			}
			ctx := context(font*64, s.Ctx.Basis*64, s.Ctx.Vw*64, s.Ctx.Vh*64)
			at, av, aok := resolve(r.A, ctx)
			if !aok {
				note("refused", what, r.B, "refused")
				continue
			}
			if s.Mode == "computed" {
				want, ok := wantPx(r.B)
				if !ok {
					note("unreadable-expectation", what, r.B, "")
					continue
				}
				if at != cssvalues.EvLength() || av != want {
					note("wrong-value", what, show(cssvalues.EvLength(), want),
						show(at, av))
					continue
				}
				pass++
				continue
			}
			bt, bv, bok := resolve(r.B, ctx)
			if !bok {
				note("refused-expectation", what, r.B, "refused")
				continue
			}
			if at != bt {
				note("not-equal", what, show(bt, bv), show(at, av))
				continue
			}
			// WITHIN ONE LAYOUT UNIT IS A PASS, AND IS COUNTED SEPARATELY.
			// A row like `round(10cm,6cm) == 12cm` asks whether two
			// spellings of the same physical length agree; in a float engine
			// they do exactly, and in nome each literal is rounded to 1/64 of
			// a pixel first, so they can land a 64th apart. That is the
			// documented cost of SPEC 7's integer arithmetic, not a defect --
			// but it is also exactly how a real defect would start, so the
			// number of rows that need the tolerance is printed every run.
			if av != bv {
				d := av - bv
				if d < 0 {
					d = -d
				}
				if d > 1 || at != cssvalues.EvLength() {
					note("not-equal", what, show(bt, bv), show(at, av))
					continue
				}
				within++
			}
			pass++
		}
	}
	// ------------------------ CSS Values 4 §10.6 and §10.7's two that
	// ARE SCALE-FREE, which is why a LENGTH goes through them.
	//
	// `hypot()` is homogeneous of degree one and `atan2()` reads an
	// angle off a ratio, so both can be taken in whatever scale their
	// arguments arrived in -- a sixty-fourth of a pixel for a length,
	// a million for a number -- and neither crosses to `nome.mathfn`'s
	// 65536 at all. `pow()` cannot: an exponent has no unit to be
	// homogeneous in.
	//
	// THE FIRST ROW IS css-values-4 §10.7's OWN EXAMPLE, and it is
	// exact: `hypot(30px, 40px)` resolves to `50px`, which at a
	// sixty-fourth is 3200 and not 3199 or 3201.
	{
		lctx := context(16*64, 100*64, 200*64, 100*64)
		for _, r := range []struct {
			src  string
			kind int32
			want int32
		}{
			{"hypot(30px, 40px)", cssvalues.EvLength(), 50 * 64},
			{"hypot(3px, 4px)", cssvalues.EvLength(), 5 * 64},
			{"hypot(1px, 2px, 2px)", cssvalues.EvLength(), 3 * 64},
			{"hypot(5px)", cssvalues.EvLength(), 5 * 64},
			{"hypot(3, 4)", cssvalues.EvNumber(), 5 * 1000000},
			{"atan2(1px, 1px)", cssvalues.EvAngle(), 45 * 1000000},
			{"atan2(1, 1)", cssvalues.EvAngle(), 45 * 1000000},
			{"atan2(-1px, 0px)", cssvalues.EvAngle(), -90 * 1000000},
		} {
			t, v, okr := resolve(r.src, lctx)
			d := v - r.want
			if d < 0 {
				d = -d
			}
			if !okr || t != r.kind || d > 1 {
				note("scale-free", r.src, show(r.kind, r.want),
					show(t, v))
			} else {
				pass++
			}
		}
		// AND A MIXTURE IS A REFUSAL, which is the other half of the
		// same rule: a ratio of a length to a number is not an angle,
		// and a length and a number have no common square.
		for _, src := range []string{"hypot(1px, 2)", "atan2(1px, 1)",
			"hypot(1px, 2deg)"} {
			if _, _, okr := resolve(src, lctx); okr {
				note("scale-free", src, "a refusal", "a value")
			} else {
				pass++
			}
		}
		fmt.Printf("  hypot() and atan2() are scale-free, so a length"+
			" goes through both -- hypot(30px, 40px) is 50px exactly"+
			" -- and a mixture of sorts is a refusal\n")
	}

	// ------------------------ THE EVALUATOR'S STACK IS AN i64, which is
	// SPEC 7.1 rule 2 and is what lets `sin(50rad)` be the sine of fifty
	// radians. These rows are nome's own, transcribed, and they are here
	// rather than in a vendored corpus because what they pin is a WIDTH:
	// a corpus asks for answers, and the answers only differ once an
	// intermediate has grown past an i32.
	{
		lctx := context(16*64, 100*64, 200*64, 100*64)
		for _, r := range []struct {
			src  string
			kind int32
			want int32
			why  string
		}{
			// Fifty radians is 2864.79 degrees. At a million that is
			// 2.86e9 and an i32 stops at 2.15e9, so this used to clamp
			// at 1200 degrees and answer the sine of something else.
			{"calc(1000deg * 5)", cssvalues.EvAngle(), 1200000000,
				"an angle result still clamps to the degree limit"},
			{"calc(100000px * 1000 * 1000)", cssvalues.EvLength(), 1200000000,
				"and a length result to the pixel limit"},
			// Dividing by a dimension: 10.9 inverts the right type and
			// multiplies, so two of a sort cancel to a number.
			{"calc(50rad / 50rad)", cssvalues.EvNumber(), 1000000,
				"two of a sort cancel to the number one"},
			{"calc(10px / 2px)", cssvalues.EvNumber(), 5000000,
				"and a ratio of lengths is a plain five"},
			// Rounding, half away from zero: 1.5 x 1.000001 is
			// 1.5000015, which is a half exactly at a million.
			{"calc(1.5 * 1.000001)", cssvalues.EvNumber(), 1500002,
				"a product rounds half away from zero"},
			// A remainder past nine million million cannot be scaled up
			// inside an i64, so the divisor is scaled down instead. Take
			// the guard away and 9.9e12 x 1e6 wraps NEGATIVE.
			// A literal's whole part is capped by the reader, so ten
			// million has to be built rather than written.
			{"calc(1000 * 1000 * 9.9 / (1000 * 1000 * 10))",
				cssvalues.EvNumber(), 990000,
				"a division by ten million keeps its remainder"},
			// The exits saturate rather than wrapping. A thousand times
			// three is three thousand, which at a million is 3e9 and is
			// not an i32 -- so the value layer's own ceiling shows here
			// and is a saturation, not a wrap to minus one.
			{"calc(1000 * 3)", cssvalues.EvNumber(), 2147483647,
				"a number past an i32 at a million saturates"},
			// And the guard on a product's whole part, which SPEC 7.1
			// calls load-bearing whether or not removing it changes an
			// answer: here it does, and the sign is how you can tell.
			{"calc(1000 * 1000 * 1000 * 1000 * (2000 * 5))",
				cssvalues.EvNumber(), 2147483647,
				"and a product whose whole part would overflow an i64 does too"},
			// THREE THOUSAND DEGREES IS SIN(120), written both ways: a
			// literal is carried in the math program in the same two
			// cells the stack uses, so `3000deg` and `1000deg * 3` are
			// one angle. They were not, until the reader was widened
			// too -- the literal used to land in an i32 cell and cap at
			// 2000 before the angle conversion ever saw it.
			{"calc(1px * sin(1000deg * 3))", cssvalues.EvLength(), 55,
				"three thousand degrees is a hundred and twenty"},
			// TWO THOUSAND AND NOT THREE, because three thousand
			// degrees and the old 1200-degree clamp are the SAME ANGLE
			// mod a turn -- 3000 - 8 turns is 120 and 1200 - 3 turns is
			// 120 too -- so a row written with three thousand cannot
			// tell a clamp from no clamp. Two thousand is 200 degrees
			// and 1200 is 120, which can.
			// A CSS ANGLE NEVER GOES BY WAY OF RADIANS NOW, and this is
			// the row that says why it used to matter: radians are
			// seventeen times smaller than 64ths of a degree at
			// `mt-one`, so an angle past 1.88 million degrees
			// overflowed the intermediate and WRAPPED. Ten million
			// degrees is two hundred and eighty, whose sine is -0.9848;
			// nome answered +0.28.
			{"calc(1px * sin(10000000deg))", cssvalues.EvLength(), -63,
				"ten million degrees is two hundred and eighty"},
			// And the turn comes off before the narrowing, so there is
			// no angle left that does not fit: a million turns is
			// nothing at all, exactly.
			{"calc(1px * cos(1000000turn))", cssvalues.EvLength(), 64,
				"a million turns is nothing at all"},
			{"calc(1px * sin(2000deg))", cssvalues.EvLength(), -22,
				"and two thousand degrees is two hundred, not the clamp's hundred and twenty"},
			// THE READER READS IT WHOLE AND THE EXIT STILL SATURATES,
			// which is not the same ceiling and is not a defect: a
			// value that has LEFT a calculation is an i32 at a million
			// like every other value in the engine (SPEC 7), so a
			// number past 2147.48 saturates on the way out. What the
			// widened reader buys is what happens on the way THROUGH --
			// the row below divides the same literal back into range.
			{"calc(123456.789)", cssvalues.EvNumber(), 2147483647,
				"a number result past an i32 at a million still saturates"},
			{"calc(123456.789 / 1000)", cssvalues.EvNumber(), 123456789,
				"but the literal reached the division whole"},
			// A RADIAN IS THE ONE UNIT WHOSE INPUT STILL HAS A BOUND,
			// because it is multiplied by 180 million on its way to
			// degrees: past fifty thousand million radians the product
			// would leave an i64, and an i64 that overflows is a bug
			// and not a wrap (SPEC 7.1). Fifty thousand million radians
			// is eight thousand million turns, so the bound costs
			// nothing a stylesheet can spend -- and the row is here
			// because a guard that nothing reaches is a guard nothing
			// is holding.

			{"calc(5000000px / 100000)", cssvalues.EvLength(), 50 * 64,
				"and a five-million-pixel literal is read whole as well"},
		} {
			t, v, okr := resolve(r.src, lctx)
			if !okr || t != r.kind || v != r.want {
				note("i64-stack", r.src+" -- "+r.why,
					show(r.kind, r.want), show(t, v))
			} else {
				pass++
			}
		}
		// THE TWO WAYS INTO A SINE AGREE, which 10.4 requires: a
		// trigonometric function reads a NUMBER as radians and an ANGLE
		// as itself, so `sin(50rad)` and `sin(50)` are one value. They
		// were a thousandth apart until the radian boundary stopped
		// being the rounded integer 3667 -- 3666.93 is what a radian is
		// in 64ths of a degree, and the error was PROPORTIONAL to the
		// angle, so fifty radians drifted three and a half of them and
		// a 64th of a degree moves a sine by 2.7e-4.
		//
		// The value is asserted too: the true sine of fifty radians is
		// -0.2623749 and nome answers -0.262512, which is 1.4e-4 out
		// and is `nome.mathfn`'s whole measured error for a sine.
		{
			for _, r := range []struct {
				src  string
				want int32
			}{
				{"sin(50rad)", -262512},
				{"sin(50)", -262512},
			} {
				t, v, okr := resolve(r.src, lctx)
				if !okr || t != cssvalues.EvNumber() || v != r.want {
					note("i64-stack", r.src+" -- the two ways in agree now",
						show(cssvalues.EvNumber(), r.want), show(t, v))
				} else {
					pass++
				}
			}
		}
		// Within the angle path they agree exactly, which is the claim
		// the width buys: ten turns past a right angle is a right angle.
		for _, pair := range [][2]string{
			{"calc(1px * sin(10turn + 45deg))", "calc(1px * sin(45deg))"},
			{"calc(1px * cos(20turn))", "calc(1px * cos(0deg))"},
			// The saturation itself: fifty thousand million radians is
			// where the conversion's own product would leave an i64, so
			// anything past it answers what it answers.
			{"calc(1px * sin(1000000000rad))", "calc(1px * sin(50000rad))"},
			// AND THE ANGLE'S OWN CEILING IS THE STACK'S: a thousand
			// million degrees is what the stack holds at a million, so
			// a thousand million TURNS -- which is three hundred and
			// sixty times more -- saturates to exactly that and the two
			// answer alike. Two and three quarter million turns is the
			// largest angle nome can tell apart.
			{"calc(1px * cos(1000000000turn))", "calc(1px * cos(1000000000deg))"},
		} {
			at, av, aok := resolve(pair[0], lctx)
			bt, bv, bok := resolve(pair[1], lctx)
			if !aok || !bok || at != bt || av != bv {
				note("i64-stack", pair[0]+" is "+pair[1],
					show(bt, bv), show(at, av))
			} else {
				pass++
			}
		}
		// A PERCENTAGE WITH NO BASIS STAYS A PERCENTAGE, which is the
		// one place a percentage literal's OWN rounding is visible: it
		// is stored at `one` with its hundred divided out, and that
		// division rounds half away from zero like every other in the
		// engine. With a basis the percentage becomes a length first
		// and a single unit of it is worth a hundred and fiftieth of a
		// sixty-fourth of a pixel, which no row can see.
		{
			pctx := context(16*64, 0, 200*64, 100*64)
			port.CellsSet(pctx, cssvalues.CxBasisOk(), 0)
			for _, r := range []struct {
				src  string
				want int32
			}{
				{"calc(0.000055%)", 1},
				{"calc(0.000044%)", 0},
				{"calc(50%)", 500000},
			} {
				t, v, okr := resolve(r.src, pctx)
				if !okr || t != cssvalues.EvPercent() || v != r.want {
					note("i64-stack", r.src+" -- a percentage divides its hundred, rounded",
						show(cssvalues.EvPercent(), r.want), show(t, v))
				} else {
					pass++
				}
			}
		}
		// AND THE NARROW READER CLAMPS A LENGTH ON THE WAY DOWN, which
		// the wide one deliberately does not: a length that is not
		// inside a calculation is already a value, so `parse-length`
		// answers the pixel limit where `calc()` would carry the number
		// on and clamp at the end.
		for _, r := range []struct {
			src  string
			kind int32
			want int32
		}{
			{"20000000px", cssvalues.LkPx(), 1200000000},
			{"100px", cssvalues.LkPx(), 100 * 64},
		} {
			out := port.NewCells()
			sb := []byte(r.src)
			tk := port.NewCells()
			csstokens.CssTokenize(tk, sb)
			k := cssvalues.ParseLength(out, sb, tk)
			var v int32
			if port.CellsLen(out) > 0 {
				v = port.CellsAt(out, 0)
			}
			if k != r.kind || v != r.want {
				note("i64-stack", r.src+" -- a length outside a calculation is already a value",
					show(cssvalues.EvLength(), r.want), show(cssvalues.EvLength(), v))
			} else {
				pass++
			}
		}
		// AND A MIXTURE STILL DOES NOT DIVIDE. A sort here is a flat
		// name and not a map of exponents, so `1px / 1deg` is a sort
		// nome has no cell for.
		for _, src := range []string{"calc(1px / 1deg)", "calc(1px * 1px)",
			"calc(1deg / 1px)"} {
			if _, _, okr := resolve(src, lctx); okr {
				note("i64-stack", src, "a refusal", "a value")
			} else {
				pass++
			}
		}
		fmt.Printf("  the evaluator's stack is an i64, so sin(50rad) is the" +
			" sine of fifty radians -- and a sort still has no exponents," +
			" so 1px / 1deg is a refusal\n")
	}

	total := pass + fail
	fmt.Printf("  lengths: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if within > 0 {
		fmt.Printf("    %d passed within one 64th of a pixel, not exactly -- see README\n",
			within)
	}
	if otherType > 0 {
		fmt.Printf("    %d rows are for a value type nome has none of -- see README\n",
			otherType)
	}
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
	}
	if c.NotExtracted > 0 {
		fmt.Printf("    %d assertions are built by a JavaScript loop and are not extracted\n",
			c.NotExtracted)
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
	if fail > 0 {
		os.Exit(1)
	}
}
