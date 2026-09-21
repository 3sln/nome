// Does `color-mix()`'s bookkeeping hold the two specifications it is made of?
//
// css-color-5 §3.3 says how a mix is CALCULATED -- normalise the percentages,
// convert each colour, fold the list left to right, multiply the alpha by what
// the percentages left over -- and css-color-4 §13 says what one step of that
// MEANS: carry the missing components that are analogous, fill the rest from
// the other colour, fix up the hue, premultiply, interpolate, divide back.
//
// THE REFERENCE USES `nome.convert` FOR THE SPACE CHANGE, and that is a choice
// rather than a shortcut. What is under test here is the bookkeeping; the
// conversions have their own gate and their own error, and a reference that
// converted a second way would measure `bb convert`'s error again and bury
// this file's own in it. So both sides convert identically and everything that
// differs is the mixing.
//
// WHAT THE CORPUS SETTLES IS AT THE BOTTOM. WPT's own rows -- transcribed into
// components, since this gate has no parser -- are the third party: a rule
// written wrongly here and implemented to match would pass every law above
// them and fail those.
package main

import (
	"fmt"
	"math"
	"os"

	"nome/convert"
	"nome/cssvalues"
	"nome/mix"
	"nome/port"
)

var one = float64(convert.CvOne())

func at(v float64) int32 { return int32(math.Round(v * one)) }
func val(v int32) float64 { return float64(v) / one }

// col is one colour on its way into a mix: a space, three components, an
// alpha, which of those four are MISSING, and the percentage the stylesheet
// asked for -- negative when it asked for none.
type col struct {
	space int32
	c     [3]float64
	a     float64
	miss  [4]bool
	pct   float64
}

func (x col) row() []int32 {
	m := int32(0)
	for i, g := range x.miss {
		if g {
			m |= 1 << uint(i)
		}
	}
	p := int32(-1)
	if x.pct >= 0 {
		p = at(x.pct)
	}
	return []int32{x.space, at(x.c[0]), at(x.c[1]), at(x.c[2]), at(x.a), m, p}
}

// load writes a list of colours into an arena as `nome.mix` reads it.
func load(items *port.Cells, list []col) {
	for port.CellsLen(items) < int32(len(list))*mix.MxStride() {
		port.CellsPush(items, 0)
	}
	for i, x := range list {
		for f, v := range x.row() {
			port.CellsSet(items, int32(i)*mix.MxStride()+int32(f), v)
		}
	}
}

// said reads row 0 back.
func said(items *port.Cells) col {
	m := port.CellsAt(items, mix.MfMask())
	out := col{
		space: port.CellsAt(items, mix.MfSpace()),
		a:     val(port.CellsAt(items, mix.MfAlpha())),
	}
	for i := 0; i < 3; i++ {
		out.c[i] = val(port.CellsAt(items, mix.MfC0()+int32(i)))
		out.miss[i] = m&(1<<uint(i)) != 0
	}
	out.miss[3] = m&8 != 0
	return out
}

// ------------------------------------------------------------- the reference
//
// css-values-5 §6.1, in floats. Answers the normalised percentages and the
// ALPHA MULTIPLIER, which is `1 - leftover` and therefore `min(total, 1)`.
func refNormalise(list []col) ([]float64, float64) {
	spec, blank := 0.0, 0
	for _, x := range list {
		if x.pct < 0 {
			blank++
		} else {
			spec += x.pct
		}
	}
	if spec > 1 {
		spec = 1
	}
	out := make([]float64, len(list))
	for i, x := range list {
		out[i] = x.pct
		if x.pct < 0 {
			out[i] = (1 - spec) / float64(blank)
		}
	}
	total := 0.0
	for _, p := range out {
		total += p
	}
	if total > 0 {
		for i := range out {
			out[i] = out[i] / total
		}
	}
	return out, math.Min(total, 1)
}

// The analogous categories of css-color-4 §13.3, as this file reads them.
func refCat(space int32, which int) int {
	switch space {
	case convert.CvSpLab(), convert.CvSpOklab():
		return []int{4, 7, 8}[which]
	case convert.CvSpLch(), convert.CvSpOklch():
		return []int{4, 5, 6}[which]
	case convert.CvSpHsl():
		return []int{6, 5, 4}[which]
	case convert.CvSpHwb():
		return []int{6, 0, 0}[which]
	}
	return which + 1
}

func refWhere(space int32, cat int) int {
	if cat == 0 {
		return -1
	}
	for i := 0; i < 3; i++ {
		if refCat(space, i) == cat {
			return i
		}
	}
	return -1
}

func refCarry(from, to int32, miss [4]bool) [4]bool {
	if from == to {
		return miss
	}
	setwise := true
	for i := 0; i < 3; i++ {
		if refWhere(to, refCat(from, i)) < 0 && !miss[i] {
			setwise = false
		}
	}
	var out [4]bool
	out[3] = miss[3]
	for j := 0; j < 3; j++ {
		if src := refWhere(from, refCat(to, j)); src >= 0 {
			out[j] = miss[src]
		} else {
			out[j] = setwise
		}
	}
	return out
}

// The powerless epsilons css-color-4 states for each polar space, in units of
// white rather than in the units it prints them in.
// ROUNDED TO THE NEAREST UNIT OF 2^24, as `mx-eps` is: none of the three is
// a number at that scale, and the corpus writes rows that sit on each of
// them exactly. A reference that kept the unrounded epsilon would disagree
// with the module about those rows and be wrong about the corpus.
func refEps(space int32) float64 {
	switch space {
	case convert.CvSpHsl():
		return 168 / one
	case convert.CvSpLch():
		return 252 / one
	case convert.CvSpOklch():
		return 67 / one
	}
	return -1
}

func refInto(x col, to int32) col {
	if x.space == to {
		return x
	}
	var z [3]int32
	for i := 0; i < 3; i++ {
		if !x.miss[i] {
			z[i] = at(x.c[i])
		}
	}
	// css-color-4 §11.2's first step, on the SOURCE: a powerless hue
	// becomes missing and takes its space's colourfulness to nothing with
	// it. Not a no-op -- see `mx-into`.
	if x.space == convert.CvSpHwb() {
		if int64(z[1])+int64(z[2]) >= 16777048 {
			if int64(z[1])+int64(z[2]) < int64(one) {
				z[2] = int32(one) - z[1]
			}
			z[0] = 0
		}
	} else if eps := refEps(x.space); eps >= 0 && float64(z[1])/one <= eps {
		if z[1] > 0 {
			z[1] = 0
		}
		if h := mix.MxHueSlot(x.space); h >= 0 {
			z[h] = 0
		}
	}
	out := col{space: to, a: x.a, pct: x.pct, miss: refCarry(x.space, to, x.miss)}
	for i := 0; i < 3; i++ {
		out.c[i] = val(convert.CvConvert(x.space, to, int32(i), z[0], z[1], z[2]))
	}
	if to == convert.CvSpHwb() {
		if out.c[1]+out.c[2] >= 16777048/one {
			out.miss[0] = true
		}
		if s := out.c[1] + out.c[2]; s >= 16777048/one && s < 1 {
			if !out.miss[1] {
				if !out.miss[2] {
					out.c[2] = 1 - out.c[1]
				} else {
					out.c[1] = 1
				}
			} else if !out.miss[2] {
				out.c[2] = 1
			}
		}
	} else if eps := refEps(to); eps >= 0 && out.c[1] <= eps {
		if out.c[1] > 0 {
			out.c[1] = 0
		}
		if to == convert.CvSpHsl() {
			out.miss[0] = true
		} else {
			out.miss[2] = true
		}
	}
	return out
}

func turn(h float64) float64 {
	h = math.Mod(h, 1)
	if h < 0 {
		h += 1
	}
	return h
}

// css-color-4 §13.5, in turns rather than degrees.
func refFix(method int32, h1, h2 float64) (float64, float64) {
	d := h2 - h1
	switch method {
	case mix.MxLonger():
		if d > 0 && d < 0.5 {
			return h1 + 1, h2
		}
		if d > -0.5 && d <= 0 {
			return h1, h2 + 1
		}
	case mix.MxIncreasing():
		if h2 < h1 {
			return h1, h2 + 1
		}
	case mix.MxDecreasing():
		if h1 < h2 {
			return h1 + 1, h2
		}
	default:
		if d > 0.5 {
			return h1 + 1, h2
		}
		if d < -0.5 {
			return h1, h2 + 1
		}
	}
	return h1, h2
}

func refStep(a, b col, t float64, method int32) col {
	hue := int(mix.MxHueSlot(a.space))
	plain := a.miss[3] && b.miss[3]
	aa, ab := a.a, b.a
	if !plain {
		if a.miss[3] {
			aa = ab
		}
		if b.miss[3] {
			ab = aa
		}
	}
	out := col{space: a.space, a: aa*(1-t) + ab*t}
	out.miss[3] = plain
	for j := 0; j < 3; j++ {
		va, vb := a.c[j], b.c[j]
		if a.miss[j] {
			va = vb
		}
		if b.miss[j] {
			vb = va
		}
		switch {
		case a.miss[j] && b.miss[j]:
			out.miss[j] = true
		case j == hue:
			h1, h2 := refFix(method, turn(va), turn(vb))
			out.c[j] = turn(h1*(1-t) + h2*t)
		case plain:
			out.c[j] = va*(1-t) + vb*t
		default:
			m := (va*aa)*(1-t) + (vb*ab)*t
			if out.a == 0 {
				out.c[j] = m
			} else {
				out.c[j] = m / out.a
			}
		}
	}
	return out
}

func refMix(list []col, to int32, method int32) col {
	pct, mult := refNormalise(list)
	items := make([]col, len(list))
	for i, x := range list {
		items[i] = refInto(x, to)
		items[i].pct = pct[i]
	}
	acc := items[0]
	run := pct[0]
	for i := 1; i < len(items); i++ {
		sum := run + pct[i]
		t := 0.5
		if sum > 0 {
			t = pct[i] / sum
		}
		acc = refStep(acc, items[i], t, method)
		run = sum
	}
	acc.a *= mult
	return acc
}

// ------------------------------------------------------------------ the gate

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
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	items := port.NewCells()
	run := func(list []col, to int32, method int32) col {
		load(items, list)
		mix.MxMix(items, 0, int32(len(list)), to, method)
		return said(items)
	}

	// THE MASK BITS ARE THE PARSER'S, and this is where that is said. Two
	// modules agreeing on a number by each having written it down is not
	// agreement, it is a coincidence with a short life.
	ok(mix.MxFirst() == cssvalues.CmFirst() &&
		mix.MxSecond() == cssvalues.CmSecond() &&
		mix.MxThird() == cssvalues.CmThird() &&
		mix.MxAlpha() == cssvalues.CmAlpha(),
		"the mask bits differ from `nome.cssvalues`'s")

	// ------------------------------------------- the boundary of two scales
	//
	// `nome.mix` and `nome.convert` work at 2^24 in units of white;
	// `nome.cssvalues` works at a million in the units CSS writes. The two
	// meet at `mix-down` and `mix-up` and nowhere else, which is what makes
	// the rounding ONE rounding -- and this is where that is scored.
	{
		// THE TWO TAG LISTS ARE MAPPED BY NAME AND NOT BY NUMBER, which
		// `bb convert` already says of the `color()` keywords and is said
		// again here because this is the map that does it. A shared index
		// between two modules ordered for different reasons is a
		// coincidence waiting to break.
		byName := map[string]int32{
			"srgb": convert.CvSpSrgb(), "srgb-linear": convert.CvSpSrgbLinear(),
			"a98-rgb": convert.CvSpA98(), "rec2020": convert.CvSpRec2020(),
			"prophoto-rgb": convert.CvSpProphoto(),
			"display-p3":   convert.CvSpDisplayP3(),
			"display-p3-linear": convert.CvSpDisplayP3Linear(),
			"xyz":     convert.CvSpXyzD65(),
			"xyz-d50": convert.CvSpXyzD50(), "xyz-d65": convert.CvSpXyzD65(),
		}
		off, wn := 0, ""
		for k := int32(0); k < cssvalues.CsCount(); k++ {
			word := ""
			for i := cssvalues.CsAt(k); i < cssvalues.CsAt(k + 1); i++ {
				word += string(rune(cssvalues.CsByte(i)))
			}
			if got := cssvalues.MixTag(cssvalues.CmSpaceFirst() + k); got !=
				byName[word] {
				off++
				wn = fmt.Sprintf("%s maps to %d and not to %d", word, got,
					byName[word])
			}
		}
		ok(off == 0, fmt.Sprintf("%d of the parser's `color()` keywords map"+
			" to the wrong space -- %s", off, wn))

		// AND EVERY SPACE COMES BACK. `xyz` is the one tag that does not,
		// and it does not because it never went in: the parser resolves
		// the alias where it reads it.
		back := 0
		for sp := int32(0); sp < convert.CvSpCount(); sp++ {
			if cssvalues.MixTag(cssvalues.MixUntag(sp)) != sp {
				back++
			}
		}
		ok(back == 0, fmt.Sprintf("%d of the converter's spaces do not"+
			" come back through the parser's tags", back))

		// THE DENOMINATORS, at the one value each of them is about: a
		// full turn, a white lightness, a hundred per cent of saturation.
		type unit struct {
			space int32
			which int32
			css   float64
			want  float64
			why   string
		}
		bad, wu := 0, ""
		for _, u := range []unit{
			{cssvalues.CmLch(), 2, 360, 1, "a turn of lch"},
			{cssvalues.CmOklch(), 2, 360, 1, "a turn of oklch"},
			{cssvalues.CmHsl(), 0, 360, 1, "a turn of hsl"},
			{cssvalues.CmHwb(), 0, 360, 1, "a turn of hwb"},
			{cssvalues.CmLab(), 0, 100, 1, "lab's white"},
			{cssvalues.CmLab(), 1, 125, 1.25, "lab's reference a"},
			{cssvalues.CmLch(), 1, 150, 1.5, "lch's reference chroma"},
			{cssvalues.CmOklab(), 0, 1, 1, "oklab's white"},
			{cssvalues.CmOklab(), 1, 0.4, 0.4, "oklab's reference a"},
			{cssvalues.CmHsl(), 1, 100, 1, "a saturated hsl"},
			{cssvalues.CmHwb(), 2, 100, 1, "a black hwb"},
			{cssvalues.CmSpaceFirst(), 0, 1, 1, "a full srgb component"},
			{cssvalues.CmSpaceFirst() + 9, 2, 1, 1, "a full xyz component"},
		} {
			got := cssvalues.MixDown(u.space, u.which,
				int32(math.Round(u.css*float64(cssvalues.One()))))
			if math.Abs(float64(got)/one-u.want) > 0.0000001 {
				bad++
				wu = fmt.Sprintf("%s is %.8f and not %.8f", u.why,
					float64(got)/one, u.want)
			}
		}
		ok(bad == 0, fmt.Sprintf("%d reference ranges cross the boundary"+
			" wrongly -- %s", bad, wu))

		// AND A COMPONENT COMES BACK, WITHIN THE MILLION IT IS WRITTEN AT.
		// The crossing rounds once, by half a unit of 2^24, and coming
		// back multiplies that by the denominator: half a unit of 2^24 is
		// 0.0298 of a millionth, so a hue -- whose denominator is 360 --
		// returns within ELEVEN UNITS OF A MILLION and everything else
		// within one. That is the bound, and it is derived rather than
		// measured: nothing in the value layer serialises below a
		// millionth of a degree.
		//
		// THE GRID IS SCALED BY THE DENOMINATOR so that it stays inside
		// the domain. A component crossing is held at `cv-lab-max`, a
		// hundred and twenty-seven of white, which is the converter's own
		// limit -- so a grid that asked about 360 of a plain fraction
		// would be asking about 6000 of white and measuring the
		// saturation rather than the crossing.
		worst, wr := int32(0), ""
		for sp := int32(0); sp <= cssvalues.CmSpaceFirst()+9; sp++ {
			if cssvalues.MixTag(sp) < 0 {
				continue
			}
			for which := int32(0); which < 3; which++ {
				den := float64(cssvalues.MixDen(sp, which))
				for _, f := range []float64{0, 0.1, 0.5, 1, 2, -1, -4,
					0.9993} {
					v := f * den
					x := int32(math.Round(v * float64(cssvalues.One())))
					y := cssvalues.MixUp(sp, which,
						cssvalues.MixDown(sp, which, x))
					d := y - x
					if d < 0 {
						d = -d
					}
					if d > worst {
						worst, wr = d, fmt.Sprintf("space %d component %d"+
							" at %g", sp, which, v)
					}
				}
			}
		}
		ok(worst <= 11, fmt.Sprintf("a component came back %d units of a"+
			" million out, at %s", worst, wr))

		// AND PAST THE DOMAIN IT SATURATES RATHER THAN WRAPPING, which
		// is SPEC §7.1 rule 2 and is reachable from a stylesheet --
		// though only through OKLab. `oklab(0.5 2000 0)` is two thousand
		// of white, where `lab(50 2000 0)` is twenty: lab's `a` has a
		// reference range of 125 and is carried in hundredths, so the
		// largest an i32 at a million holds is twenty-one of white and
		// this boundary can never saturate on one.
		ok(cssvalues.MixDown(cssvalues.CmOklab(), 1,
			2000*cssvalues.One()) == convert.CvLabMax() &&
			cssvalues.MixDown(cssvalues.CmOklab(), 1,
				-2000*cssvalues.One()) == -convert.CvLabMax() &&
			cssvalues.MixDown(cssvalues.CmLab(), 1,
				2000*cssvalues.One()) < convert.CvLabMax(),
			"a component past the converter's limit does not saturate")

		// THE BYTE IS ITS OWN CROSSING, because a legacy colour is carried
		// as three of them and not as components: 128 is 0.50196078, which
		// the value layer's million cannot hold to its last place and 2^24
		// can.
		bb := 0
		for v := int32(0); v <= 255; v++ {
			got := float64(cssvalues.MixByteDown(v)) / one
			if math.Abs(got-float64(v)/255) > 0.00000003 {
				bb++
			}
		}
		ok(bb == 0 && cssvalues.MixByteDown(255) == int32(one) &&
			cssvalues.MixByteDown(0) == 0,
			fmt.Sprintf("%d of 256 bytes cross the boundary wrongly", bb))
		fmt.Printf("  the value layer's million and the converter's 2^24"+
			" meet at one boundary: %d spaces map by name, every reference"+
			" range crosses to one, a component returns within %d units of"+
			" a million and all 256 bytes are exact\n",
			cssvalues.CsCount(), worst)
	}

	// ------------------------------------------- the percentage normalisation
	//
	// css-values-5 §6.1 with the forced flag, which css-color-5 §3.3 sets.
	// EVERY ROW HERE IS ONE THE CORPUS STATES, with the weights it implies
	// and the alpha it leaves -- `color-mix(in srgb, red 30%, blue 40%)`
	// being the one that shows the two are different questions.
	{
		type norm struct {
			in   []float64
			want []float64
			mult float64
		}
		bad, wb := 0, ""
		for _, n := range []norm{
			{[]float64{0.5, 0.5}, []float64{0.5, 0.5}, 1},
			{[]float64{0.1, 0.9}, []float64{0.1, 0.9}, 1},
			{[]float64{0.5, 0.4}, []float64{5.0 / 9, 4.0 / 9}, 0.9},
			{[]float64{0.4, 0.5}, []float64{4.0 / 9, 5.0 / 9}, 0.9},
			{[]float64{0.3, 0.4}, []float64{3.0 / 7, 4.0 / 7}, 0.7},
			{[]float64{0.75, 0.75}, []float64{0.5, 0.5}, 1},
			{[]float64{0, 0}, []float64{0, 0}, 0},
			{[]float64{0.5, -1}, []float64{0.5, 0.5}, 1},
			{[]float64{0.1, -1}, []float64{0.1, 0.9}, 1},
			{[]float64{-1, 0.5}, []float64{0.5, 0.5}, 1},
			{[]float64{-1, 0.9}, []float64{0.1, 0.9}, 1},
			{[]float64{-1, -1}, []float64{0.5, 0.5}, 1},
			{[]float64{-1}, []float64{1}, 1},
			{[]float64{0.5}, []float64{1}, 0.5},
			{[]float64{0}, []float64{0}, 0},
			{[]float64{-1, -1, -1}, []float64{1.0 / 3, 1.0 / 3, 1.0 / 3}, 1},
			{[]float64{0.5, 0.3, 0.2}, []float64{0.5, 0.3, 0.2}, 1},
			{[]float64{0.3, 0.6, 0.9}, []float64{1.0 / 6, 1.0 / 3, 0.5}, 1},
			{[]float64{0, 0, 0}, []float64{0, 0, 0}, 0},
			{[]float64{0, 0, 0.5}, []float64{0, 0, 1}, 0.5},
		} {
			list := make([]col, len(n.in))
			for i, p := range n.in {
				list[i] = col{space: convert.CvSpSrgb(), a: 1, pct: p}
			}
			load(items, list)
			got := mix.MxNormalise(items, 0, int32(len(list)))
			sum := int32(0)
			for i := range list {
				v := port.CellsAt(items, int32(i)*mix.MxStride()+mix.MfPct())
				sum += v
				if math.Abs(val(v)-n.want[i]) > 0.0000001 {
					bad++
					wb = fmt.Sprintf("%v item %d is %.8f, not %.8f",
						n.in, i, val(v), n.want[i])
				}
			}
			// AND THE SHARES ADD UP TO ONE EXACTLY, or to nothing when
			// every percentage was nothing. A third of 2^24 is not a
			// number, so three rounded thirds are a unit short and a mix
			// of a colour with itself would not be that colour -- which
			// is why `mx-split` telescopes rather than dividing.
			if sum != 0 && sum != int32(one) {
				bad++
				wb = fmt.Sprintf("%v adds up to %d and not to one", n.in, sum)
			}
			if math.Abs(val(got)-n.mult) > 0.0000001 {
				bad++
				wb = fmt.Sprintf("%v leaves an alpha of %.8f, not %.8f",
					n.in, val(got), n.mult)
			}
		}
		ok(bad == 0, fmt.Sprintf("%d percentage normalisations are wrong"+
			" -- %s", bad, wb))
		fmt.Printf("  20 percentage lists normalise as css-values-5 §6.1"+
			" says, each adding up to one exactly\n")
	}

	// -------------------------------------------------- the analogous table
	//
	// css-color-4 §13.3's own examples, plus the corpus's. A missing
	// component crosses a conversion when its CATEGORY does; and when it
	// does not, what crosses is the whole SET of components with no
	// category in common -- which is the rule with teeth and the reason
	// `oklab(0.1 none none)` is `oklch(0.1 none none)` and not
	// `oklch(0.1 0 0)`.
	{
		type carry struct {
			from, to int32
			in, want [4]bool
			why      string
		}
		bad, wc := 0, ""
		for _, c := range []carry{
			{convert.CvSpLab(), convert.CvSpLch(),
				[4]bool{false, true, true}, [4]bool{false, true, true},
				"lab(50% none none) is lch(50% none none)"},
			{convert.CvSpOklab(), convert.CvSpOklch(),
				[4]bool{false, true, false}, [4]bool{false, false, false},
				"half a set is not a set"},
			{convert.CvSpSrgb(), convert.CvSpOklab(),
				[4]bool{true, true, true, true},
				[4]bool{true, true, true, true},
				"rgb(none none none / none) is oklab(none none none / none)"},
			{convert.CvSpLch(), convert.CvSpOklch(),
				[4]bool{false, false, true}, [4]bool{false, false, true},
				"a hue is analogous to a hue"},
			{convert.CvSpDisplayP3(), convert.CvSpOklch(),
				[4]bool{false, false, true}, [4]bool{false, false, false},
				"a missing blue is analogous to nothing in OKLCH"},
			{convert.CvSpHwb(), convert.CvSpHsl(),
				[4]bool{true, true, true}, [4]bool{true, true, true},
				"hwb(none none none) is hsl(none none none)"},
			{convert.CvSpHwb(), convert.CvSpHsl(),
				[4]bool{true, false, true}, [4]bool{true, false, false},
				"a whiteness alone does not carry"},
			{convert.CvSpHsl(), convert.CvSpHwb(),
				[4]bool{true, true, true}, [4]bool{true, true, true},
				"and the same rule the other way"},
			{convert.CvSpXyzD65(), convert.CvSpSrgb(),
				[4]bool{true, false, false}, [4]bool{true, false, false},
				"an XYZ space is a super-saturated RGB one"},
		} {
			m := int32(0)
			for i, g := range c.in {
				if g {
					m |= 1 << uint(i)
				}
			}
			got := mix.MxCarry(c.from, c.to, m)
			w := int32(0)
			for i, g := range c.want {
				if g {
					w |= 1 << uint(i)
				}
			}
			if got != w {
				bad++
				wc = fmt.Sprintf("%s: mask %d became %d and not %d",
					c.why, m, got, w)
			}
		}
		ok(bad == 0, fmt.Sprintf("%d carry-forwards are wrong -- %s",
			bad, wc))
		// AND EVERY SPACE TO ITSELF CARRIES EVERYTHING, which is the law
		// that a category table with a typo in it cannot hold.
		self := 0
		for sp := int32(0); sp < convert.CvSpCount(); sp++ {
			for m := int32(0); m < 16; m++ {
				if mix.MxCarry(sp, sp, m) != m {
					self++
				}
			}
		}
		ok(self == 0, fmt.Sprintf("a space to itself lost a missing"+
			" component %d times", self))
		fmt.Printf("  9 analogous carry-forwards are css-color-4 §13.3's,"+
			" and every one of %d spaces carries its own mask whole\n",
			convert.CvSpCount())
	}

	// ------------------------------------------------- a colour with itself
	//
	// THE LAW THE WHOLE FOLD RESTS ON. Mixing a colour with itself is that
	// colour, however many copies, in any space -- and EXACTLY, not nearly,
	// because nothing in the arithmetic has anything to divide by that is
	// not one.
	//
	// EXCEPT UNDER `longer hue`, WHICH IS NOT AN EXCEPTION BUT THE POINT OF
	// IT. `longer` takes the arc of at least half a turn between two hues,
	// and between a hue and itself that arc is the whole circle: the
	// midpoint is half a turn away. css-color-4's rule says so in as many
	// words -- a difference of nothing falls in `-180 < d <= 0`, so the
	// second angle gains a turn -- and the hue law below scores that pair
	// on its own.
	{
		worst, ww := int32(0), ""
		for sp := int32(0); sp < convert.CvSpCount(); sp++ {
			for n := 1; n <= 4; n++ {
				for method := int32(0); method < 4; method++ {
					if method == mix.MxLonger() {
						continue
					}
					list := make([]col, n)
					for i := range list {
						list[i] = col{space: sp, c: [3]float64{0.3, 0.22, 0.61},
							a: 1, pct: -1}
					}
					got := run(list, sp, method)
					for j := 0; j < 3; j++ {
						d := port.CellsAt(items, mix.MfC0()+int32(j)) -
							at(list[0].c[j])
						if d < 0 {
							d = -d
						}
						if d > worst {
							worst, ww = d, fmt.Sprintf("space %d, %d copies,"+
								" method %d, component %d: %.8f", sp, n,
								method, j, got.c[j])
						}
					}
				}
			}
		}
		ok(worst == 0, fmt.Sprintf("a colour mixed with itself moved by %d"+
			" units -- %s", worst, ww))
		// AND UNDER `longer` IT IS THE OPPOSITE HUE, which is the same
		// law stated as what it actually is rather than skipped.
		far := 0
		for _, sp := range []int32{convert.CvSpLch(), convert.CvSpOklch(),
			convert.CvSpHsl(), convert.CvSpHwb()} {
			list := []col{{space: sp, c: [3]float64{0.3, 0.22, 0.61}, a: 1,
				pct: -1}, {space: sp, c: [3]float64{0.3, 0.22, 0.61}, a: 1,
				pct: -1}}
			got := run(list, sp, mix.MxLonger())
			h := int(mix.MxHueSlot(sp))
			if math.Abs(got.c[h]-turn(list[0].c[h]+0.5)) > 0.0000001 {
				far++
			}
		}
		ok(far == 0, fmt.Sprintf("%d polar spaces do not put a colour"+
			" mixed with itself the long way at the opposite hue", far))
		fmt.Printf("  a colour mixed with itself is that colour exactly,"+
			" over %d spaces and four lengths -- and the opposite hue"+
			" under `longer`, which is what `longer` means\n",
			convert.CvSpCount())
	}

	// -------------------------------------------- against the specification
	//
	// The reference above, over a grid that reaches every branch: every
	// interpolation space, lists of one to four, percentages omitted and
	// given, alphas that differ, and masks that make components missing on
	// one side, on the other and on both.
	{
		worst, wg := 0.0, ""
		rows := 0
		sources := []int32{convert.CvSpSrgb(), convert.CvSpLab(),
			convert.CvSpOklch(), convert.CvSpHsl(), convert.CvSpHwb(),
			convert.CvSpXyzD50()}
		for to := int32(0); to < convert.CvSpCount(); to++ {
			for method := int32(0); method < 4; method++ {
				for _, mask := range [][]int{{0, 0}, {1, 0}, {0, 4}, {5, 5},
					{8, 0}, {8, 8}, {7, 0}, {2, 2}, {15, 15}} {
					for k, n := range []int{1, 2, 3, 4} {
						list := make([]col, n)
						for i := range list {
							sp := sources[(i+k+int(to))%len(sources)]
							list[i] = col{
								space: sp,
								c: [3]float64{0.1 + 0.17*float64(i),
									0.62 - 0.19*float64(i),
									0.43 + 0.11*float64(i)},
								a:   1 - 0.23*float64(i),
								pct: -1,
							}
							if k%2 == 1 {
								list[i].pct = 0.1 + 0.23*float64(i)
							}
							m := mask[i%2]
							for b := 0; b < 4; b++ {
								list[i].miss[b] = m&(1<<uint(b)) != 0
							}
						}
						want := refMix(list, to, method)
						got := run(list, to, method)
						rows++
						for j := 0; j < 3; j++ {
							if want.miss[j] != got.miss[j] {
								worst = 99
								wg = fmt.Sprintf("to %d method %d mask %v"+
									" n %d component %d: missing is %v,"+
									" not %v", to, method, mask, n, j,
									got.miss[j], want.miss[j])
								continue
							}
							if want.miss[j] {
								continue
							}
							d := math.Abs(want.c[j]-got.c[j]) /
								(1 + math.Abs(want.c[j]))
							if d > worst {
								worst, wg = d, fmt.Sprintf("to %d method %d"+
									" mask %v n %d component %d: %.8f, not"+
									" %.8f", to, method, mask, n, j, got.c[j],
									want.c[j])
							}
						}
						if want.miss[3] != got.miss[3] {
							worst = 99
							wg = fmt.Sprintf("to %d n %d: a missing alpha is"+
								" %v, not %v", to, n, got.miss[3],
								want.miss[3])
						} else if !want.miss[3] {
							if d := math.Abs(want.a - got.a); d > worst {
								worst, wg = d, fmt.Sprintf("to %d method %d"+
									" n %d alpha: %.8f, not %.8f", to,
									method, n, got.a, want.a)
							}
						}
					}
				}
			}
		}
		// FOUR UNITS OF 2^24, once the component's own size is put back.
		// A step of the fold rounds three times -- into the premultiplied
		// form, in the interpolation, and out of it again -- and the
		// reference rounds nowhere, so a four-colour mix is three steps
		// and nine roundings, each one of them half a unit. The measured
		// worst is under three.
		ok(worst < 0.00000025, fmt.Sprintf("a mix is out by %.8f -- %s",
			worst, wg))
		fmt.Printf("  %d mixes are within %.9f of css-color-5 §3.3 and"+
			" css-color-4 §13 once the component's own size is put back,"+
			" over every space, length, mask and hue strategy\n", rows,
			worst)
	}

	// ------------------------------------------------- and what WPT states
	//
	// The corpus itself, transcribed into components because this gate has
	// no parser. These are the third party: every law above is this file's
	// reading of two specifications, and a reading that is wrong in both
	// places passes all of them.
	{
		type wpt struct {
			src    string
			list   []col
			to     int32
			method int32
			want   [3]float64
			alpha  float64
			gone   [4]bool
		}
		ok3 := func(x, y float64) bool { return math.Abs(x-y) < 0.000001 }
		lab := func(l, a, b, al float64, miss ...int) col {
			c := col{space: convert.CvSpLab(), c: [3]float64{l, a, b}, a: al,
				pct: -1}
			for _, m := range miss {
				c.miss[m] = true
			}
			return c
		}
		okl := func(l, a, b, al float64, miss ...int) col {
			c := col{space: convert.CvSpOklab(), c: [3]float64{l, a, b}, a: al,
				pct: -1}
			for _, m := range miss {
				c.miss[m] = true
			}
			return c
		}
		pct := func(c col, p float64) col { c.pct = p; return c }
		bad, wr := 0, ""
		for _, r := range []wpt{
			{"color-mix(in oklab, oklab(0.1 0.2 0.3), oklab(0.5 0.6 0.7))",
				[]col{okl(0.1, 0.2, 0.3, 1), okl(0.5, 0.6, 0.7, 1)},
				convert.CvSpOklab(), 0, [3]float64{0.3, 0.4, 0.5}, 1,
				[4]bool{}},
			{"color-mix(in oklab, oklab(0.1 0.2 0.3) 25%, oklab(0.5 0.6 0.7))",
				[]col{pct(okl(0.1, 0.2, 0.3, 1), 0.25),
					okl(0.5, 0.6, 0.7, 1)},
				convert.CvSpOklab(), 0, [3]float64{0.4, 0.5, 0.6}, 1,
				[4]bool{}},
			{"color-mix(in oklab, oklab(...) 30%, oklab(...) 90%)",
				[]col{pct(okl(0.1, 0.2, 0.3, 1), 0.3),
					pct(okl(0.5, 0.6, 0.7, 1), 0.9)},
				convert.CvSpOklab(), 0, [3]float64{0.4, 0.5, 0.6}, 1,
				[4]bool{}},
			{"color-mix(in oklab, oklab(...) 12.5%, oklab(...) 37.5%)",
				[]col{pct(okl(0.1, 0.2, 0.3, 1), 0.125),
					pct(okl(0.5, 0.6, 0.7, 1), 0.375)},
				convert.CvSpOklab(), 0, [3]float64{0.4, 0.5, 0.6}, 0.5,
				[4]bool{}},
			{"color-mix(in oklab, oklab(0.1 0.2 0.3 / .4), oklab(0.5 0.6 0.7 / .8))",
				[]col{okl(0.1, 0.2, 0.3, 0.4), okl(0.5, 0.6, 0.7, 0.8)},
				convert.CvSpOklab(), 0,
				[3]float64{0.36666667, 0.46666667, 0.56666667}, 0.6,
				[4]bool{}},
			{"color-mix(in oklab, oklab(0.1 0.2 0.3 / .4), 25% oklab(0.5 0.6 0.7 / .8))",
				[]col{okl(0.1, 0.2, 0.3, 0.4),
					pct(okl(0.5, 0.6, 0.7, 0.8), 0.25)},
				convert.CvSpOklab(), 0, [3]float64{0.26, 0.36, 0.46}, 0.5,
				[4]bool{}},
			{"color-mix(in oklab, oklab(0.1 0.2 none), oklab(0.5 0.6 0.7))",
				[]col{okl(0.1, 0.2, 0, 1, 2), okl(0.5, 0.6, 0.7, 1)},
				convert.CvSpOklab(), 0, [3]float64{0.3, 0.4, 0.7}, 1,
				[4]bool{}},
			{"color-mix(in oklab, oklab(none 0.2 0.3), oklab(0.5 none 0.7))",
				[]col{okl(0, 0.2, 0.3, 1, 0), okl(0.5, 0, 0.7, 1, 1)},
				convert.CvSpOklab(), 0, [3]float64{0.5, 0.2, 0.5}, 1,
				[4]bool{}},
			{"color-mix(in oklab, oklab(... / none), oklab(... / none))",
				[]col{okl(0.1, 0.2, 0.3, 0, 3), okl(0.5, 0.6, 0.7, 0, 3)},
				convert.CvSpOklab(), 0, [3]float64{0.3, 0.4, 0.5}, 0,
				[4]bool{false, false, false, true}},
			{"color-mix(in oklab, oklab(... / none), oklab(... / 0.5))",
				[]col{okl(0.1, 0.2, 0.3, 0, 3), okl(0.5, 0.6, 0.7, 0.5)},
				convert.CvSpOklab(), 0, [3]float64{0.3, 0.4, 0.5}, 0.5,
				[4]bool{}},
			{"color-mix(in oklab, oklab(none none none), oklab(none none none))",
				[]col{okl(0, 0, 0, 1, 0, 1, 2), okl(0, 0, 0, 1, 0, 1, 2)},
				convert.CvSpOklab(), 0, [3]float64{0, 0, 0}, 1,
				[4]bool{true, true, true, false}},
			{"color-mix(in lab, lab(10 20 30 / 25%) 0%, lab(50 none none / none))",
				[]col{pct(lab(0.1, 0.2, 0.3, 0.25), 0),
					lab(0.5, 0, 0, 0, 1, 2, 3)},
				convert.CvSpLab(), 0, [3]float64{0.5, 0.2, 0.3}, 0.25,
				[4]bool{}},
			{"color-mix(in lab, lab(10 20 30 / 25%) 0%, lab(none none none / 0.5))",
				[]col{pct(lab(0.1, 0.2, 0.3, 0.25), 0),
					lab(0, 0, 0, 0.5, 0, 1, 2)},
				convert.CvSpLab(), 0, [3]float64{0.1, 0.2, 0.3}, 0.5,
				[4]bool{}},
			{"color-mix(in lab, lab(10% 20 30 / .4) 0%, lab(50% 60 70 / .8) 0%)",
				[]col{pct(lab(0.1, 0.2, 0.3, 0.4), 0),
					pct(lab(0.5, 0.6, 0.7, 0.8), 0)},
				convert.CvSpLab(), 0,
				[3]float64{0.36666667, 0.46666667, 0.56666667}, 0,
				[4]bool{}},
			{"color-mix(in lab, lab(none 20 30) 0%, lab(none 60 70) 0%)",
				[]col{pct(lab(0, 0.2, 0.3, 1, 0), 0),
					pct(lab(0, 0.6, 0.7, 1, 0), 0)},
				convert.CvSpLab(), 0, [3]float64{0, 0.4, 0.5}, 0,
				[4]bool{true, false, false, false}},
		} {
			got := run(r.list, r.to, r.method)
			for j := 0; j < 3; j++ {
				if got.miss[j] != r.gone[j] {
					bad++
					wr = fmt.Sprintf("%s: component %d missing is %v", r.src,
						j, got.miss[j])
				} else if !r.gone[j] && !ok3(got.c[j], r.want[j]) {
					bad++
					wr = fmt.Sprintf("%s: component %d is %.8f, not %.8f",
						r.src, j, got.c[j], r.want[j])
				}
			}
			if got.miss[3] != r.gone[3] {
				bad++
				wr = fmt.Sprintf("%s: a missing alpha is %v", r.src,
					got.miss[3])
			} else if !r.gone[3] && !ok3(got.a, r.alpha) {
				bad++
				wr = fmt.Sprintf("%s: alpha is %.8f, not %.8f", r.src, got.a,
					r.alpha)
			}
		}
		ok(bad == 0, fmt.Sprintf("%d of WPT's own rows are wrong -- %s",
			bad, wr))
		fmt.Printf("  15 of WPT's own rows answer as WPT says, in"+
			" components rather than in text\n")
	}

	// ------------------------------------------------------ the hue strategies
	//
	// css-color-4 §13.5's four, at the midpoint, in the degrees the
	// specification writes its own examples in.
	{
		type hrow struct {
			h1, h2 float64
			method int32
			want   float64
		}
		bad, wh := 0, ""
		for _, h := range []hrow{
			{30, 90, mix.MxShorter(), 60},
			{30, 90, mix.MxLonger(), 240},
			{30, 190, mix.MxIncreasing(), 110},
			{30, 190, mix.MxDecreasing(), 290},
			{30, 230, mix.MxIncreasing(), 130},
			{30, 230, mix.MxDecreasing(), 310},
			{330, 50, mix.MxShorter(), 10},
			{50, 330, mix.MxShorter(), 10},
			{330, 50, mix.MxLonger(), 190},
			{60, 60, mix.MxShorter(), 60},
			{60, 60, mix.MxLonger(), 240},
		} {
			list := []col{
				{space: convert.CvSpOklch(), c: [3]float64{0.5, 0.2,
					h.h1 / 360}, a: 1, pct: -1},
				{space: convert.CvSpOklch(), c: [3]float64{0.5, 0.2,
					h.h2 / 360}, a: 1, pct: -1},
			}
			got := run(list, convert.CvSpOklch(), h.method) .c[2] * 360
			if math.Abs(got-h.want) > 0.0001 {
				bad++
				wh = fmt.Sprintf("%g to %g by %d is %.6f and not %g",
					h.h1, h.h2, h.method, got, h.want)
			}
		}
		ok(bad == 0, fmt.Sprintf("%d hue strategies are wrong -- %s",
			bad, wh))
		fmt.Printf("  the four hue strategies are css-color-4 §13.5's, at"+
			" eleven pairs of angles including both of its own examples\n")
	}

	// ------------------------------------------------ and powerless, which
	// is what makes a hue missing that nobody wrote as missing
	{
		// `color-mix(in oklch, hsl(0 100% 100%), blue)` is blue's hue,
		// because white has no chroma, so its hue in OKLCH is powerless,
		// so it is missing, so it takes the other colour's.
		load(items, []col{{space: convert.CvSpSrgb(),
			c: [3]float64{1, 1, 1}, a: 1, pct: -1}})
		mix.MxInto(items, 0, convert.CvSpOklch())
		white := said(items)
		ok(white.miss[2] && white.c[1] == 0,
			fmt.Sprintf("white in OKLCH has chroma %.9f and a hue that is"+
				" %v", white.c[1], !white.miss[2]))
		// And a grey in hsl and in hwb, where the measures are different
		// and the answer is the same.
		load(items, []col{{space: convert.CvSpSrgb(),
			c: [3]float64{0.4, 0.4, 0.4}, a: 1, pct: -1}})
		mix.MxInto(items, 0, convert.CvSpHsl())
		greyHsl := said(items)
		load(items, []col{{space: convert.CvSpSrgb(),
			c: [3]float64{0.4, 0.4, 0.4}, a: 1, pct: -1}})
		mix.MxInto(items, 0, convert.CvSpHwb())
		greyHwb := said(items)
		ok(greyHsl.miss[0] && greyHwb.miss[0],
			"a grey keeps a hue in hsl or in hwb")
		// AND A COLOUR ALREADY IN THE SPACE KEEPS THE HUE IT WROTE.
		// css-color-4 makes a powerless component missing when a
		// CONVERSION produces it, and not otherwise: `hsl(120 0% 50%)`
		// mixed in hsl still has the hue its author wrote.
		load(items, []col{{space: convert.CvSpHsl(),
			c: [3]float64{1.0 / 3, 0, 0.5}, a: 1, pct: -1}})
		mix.MxInto(items, 0, convert.CvSpHsl())
		kept := said(items)
		ok(!kept.miss[0], "a hue written in the interpolation space went"+
			" missing anyway")
		fmt.Printf("  a conversion makes a powerless hue missing and"+
			" nothing else does\n")
	}

	for _, s := range shown {
		fmt.Println(s)
	}
	total := pass + fail
	fmt.Printf("  mix: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
