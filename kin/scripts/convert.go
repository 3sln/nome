// Does the colour conversions' own arithmetic hold its own laws?
//
// `nome.convert` works at 2^24 rather than at `nome.pow`'s 65536, and the
// cube root it needs there cannot be `po-root3`'s: that one compares `r^3`
// against `v * one * one`, which is exact and which costs the scale, since
// an i64 holds `one^3` and no more. THE CUBE IS NEVER FORMED HERE, so the
// comparison carries one rounding, and a rounding that is claimed rather
// than measured is a bug waiting for a dark colour.
//
// SO THE ORACLE IS EXACT AND NOT FLOATING POINT. `math.Cbrt` is used for
// the one reading SPEC §7.1 rule 5 asks to be printed -- the error as a
// fraction of one -- and every law is scored against arbitrary-precision
// integers, which owe nothing to the way the module has to write the same
// question around an i64.
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"os"

	"nome/convert"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/cxtable"
	"nome/port"
)

// parsedRGB is what `nome.cssvalues` says one colour's three bytes are, or
// nil if it does not say. It exists for ONE LAW -- that the parser's `hsl()`
// and `hwb()`, written from `m1` and `m2` since Color 3, agree with
// `nome.convert`'s, written from css-color-4's `f(n)` -- and it is the only
// place this file asks the value layer a question rather than the
// arithmetic.
func parsedRGB(src string) []int32 {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	out := port.NewCells()
	mp, mo := port.NewCells(), port.NewCells()
	ms, mc := port.NewCells(), port.NewCells()
	cssvalues.CtxFill(mc, 16*64, 16*64, 0, 0, 0, 0, 0, 0, 0)
	if cssvalues.ParseColorRange(out, mp, mo, ms, mc, b, toks, 0,
		port.CellsLen(toks)) != cssvalues.CkRgba() {
		return nil
	}
	return []int32{port.CellsAt(out, 0), port.CellsAt(out, 1),
		port.CellsAt(out, 2)}
}

func cube(x *big.Int) *big.Int {
	t := new(big.Int).Mul(x, x)
	return t.Mul(t, x)
}

// The exact nearest integer to `one * cbrt(v/one)`, which is the integer
// nearest the cube root of `v * one * one`: the `r` with
// `(2r-1)^3 <= 8 v one^2 < (2r+1)^3`, midpoints on the ROOT axis.
func exact(v int64, one int64) int64 {
	if v <= 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(v), big.NewInt(one*one))
	eight := new(big.Int).Lsh(n, 3)
	f, _ := new(big.Float).SetInt(n).Float64()
	r0 := int64(math.Round(math.Cbrt(f)))
	for r := r0 - 3; r <= r0+3; r++ {
		if r < 0 {
			continue
		}
		lo := cube(big.NewInt(2*r - 1))
		hi := cube(big.NewInt(2*r + 1))
		if lo.Cmp(eight) <= 0 && hi.Cmp(eight) > 0 {
			return r
		}
	}
	lo, hi := int64(0), int64(1)<<27
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if cube(big.NewInt(2*mid-1)).Cmp(eight) <= 0 {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

func one32() int32 { return int32(convert.CvOne()) }

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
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
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	one := int64(convert.CvOne())
	max := int64(convert.CvMax())
	ok(one == 1<<24, "the scale is not 2^24")
	ok(max == 64*one, "the domain is not sixty-four of one")

	// ------------------------------------------ against exact integers
	//
	// THE SWEEP IS GEOMETRIC AND NOT ARITHMETIC, because the error the
	// split comparison makes is `one / (6 * 256 * r)` -- largest where
	// the value is smallest, which an even sweep of a domain of sixty-
	// four would visit almost never. A geometric walk spends as many
	// samples on a millionth as on a thousand.
	{
		worst, at, off := int64(0), int64(0), 0
		vs := []int64{}
		for v := int64(1); v <= max; v += v/64 + 1 {
			vs = append(vs, v)
		}
		for _, v := range vs {
			got := int64(convert.CvCbrt(int32(v)))
			d := abs(got - exact(v, one))
			if d != 0 {
				off++
			}
			if d > worst {
				worst, at = d, v
			}
		}
		// ONE UNIT OF 2^24, which is six parts in a hundred million and
		// is the whole of what the split costs. `po-root3` is exactly
		// nearest and has a domain of 0.002 at this scale; this is the
		// other end of the same trade, stated as a number.
		ok(worst <= 1, fmt.Sprintf("a cube root is %d units from the"+
			" nearest at %d", worst, at))
		// AND THE WIDTH IS NOT THE WHOLE LAW. A bound of one unit
		// passes anything that rounds at the WRONG POINT -- move the
		// threshold a twenty-fourth of a step and every answer is still
		// within a unit, because a unit is all a wrong rounding point
		// can be worth. So the COUNT is scored too: the split's error
		// is under half a unit everywhere but the very bottom of the
		// domain, so a handful of these samples can round the other way
		// and a twentieth of them cannot.
		ok(off*100 <= len(vs), fmt.Sprintf("%d of %d cube roots are not"+
			" the nearest integer", off, len(vs)))
		fmt.Printf("  the cube root is within %d unit of the exact"+
			" nearest over %d values, %d not exact, worst at %d\n",
			worst, len(vs), off, at)
	}

	// --------------------------------- and the reading rule 5 asks for
	{
		worst, at := 0.0, int64(0)
		bias, n := 0.0, 0
		for v := int64(1); v <= max; v += v/64 + 1 {
			got := float64(convert.CvCbrt(int32(v))) / float64(one)
			want := math.Cbrt(float64(v) / float64(one))
			if d := math.Abs(got - want); d > worst {
				worst, at = d, v
			}
			bias += got - want
			n++
		}
		bias /= float64(n)
		ok(worst < 2/float64(one), fmt.Sprintf("a cube root is out by"+
			" %.9f of one at %d", worst, at))
		ok(math.Abs(bias) < 0.5/float64(one), fmt.Sprintf("the cube"+
			" root leans %.10f of one to one side", bias))
		fmt.Printf("  the cube root is within %.9f of one over [0, 64],"+
			" worst at %d, leaning %.10f\n", worst, at, bias)
	}

	// ------------------------------------------------ and its own laws
	{
		// The whole cubes, which the bisection has to land on exactly
		// and not one short -- and the last of them is the top of the
		// domain, where the bisection's own top sits.
		exactCubes := int64(convert.CvCbrt(0)) == 0 &&
			int64(convert.CvCbrt(int32(one))) == one &&
			int64(convert.CvCbrt(int32(8*one))) == 2*one &&
			int64(convert.CvCbrt(int32(27*one))) == 3*one &&
			int64(convert.CvCbrt(int32(64*one))) == 4*one &&
			int64(convert.CvCbrt(int32(-8*one))) == -2*one
		ok(exactCubes, "a cube root of a whole cube was not whole")

		odd, rising := 0, 0
		last := int64(-1) << 40
		for v := int64(0); v <= max; v += max/4096 + 1 {
			g := int64(convert.CvCbrt(int32(v)))
			if g != -int64(convert.CvCbrt(int32(-v))) {
				odd++
			}
			if g < last {
				rising++
			}
			last = g
		}
		ok(odd == 0, fmt.Sprintf("a cube root was not odd %d times", odd))
		ok(rising == 0, fmt.Sprintf("the cube root went backwards %d"+
			" times", rising))

		// THE ENDS OF THE DOMAIN. Past `cv-max` the answer saturates
		// rather than wrapping or refusing, so the function stays
		// monotone all the way to the ends of the type -- which is what
		// a caller that clamps afterwards needs, and the reason rule 6
		// says saturated OR refused rather than leaving it open.
		top := int64(convert.CvCbrt(int32(max)))
		ends := top == 4*one &&
			int64(convert.CvCbrt(2147483647)) == top &&
			int64(convert.CvCbrt(int32(max+1))) == top &&
			int64(convert.CvCbrt(-2147483648)) == -top &&
			int64(convert.CvCbrt(int32(-max))) == -top
		ok(ends, fmt.Sprintf("the ends of the domain did not hold, top"+
			" %d", top))
	}

	// ------------------------------------------- the logarithm and the
	// exponential, against floating point itself. SPEC §7.1 rule 5 asks
	// for the worst error of each, measured against `math` in this
	// harness, which is allowed precisely because the harness is not the
	// engine.
	{
		worst, at := 0.0, int32(0)
		for v := int64(1); v <= max; v += v/97 + 1 {
			got := float64(convert.CvLog2(int32(v))) / float64(one)
			want := math.Log2(float64(v) / float64(one))
			if d := math.Abs(got - want); d > worst {
				worst, at = d, int32(v)
			}
		}
		// A PART IN TEN MILLION. The fraction comes out twenty-four bits
		// at a time and the bits are decided at the fine scale, so the
		// last one is the only place left to be wrong.
		ok(worst < 4/float64(one), fmt.Sprintf("a logarithm is out by"+
			" %.9f of one at %d", worst, at))
		fmt.Printf("  the logarithm is within %.9f of one, worst at %d\n",
			worst, at)
	}
	{
		// RELATIVELY AND NET OF HALF A UNIT, which is the only honest
		// way to score an exponential. Its answer spans a unit of 2^24
		// to sixty-four of one, so an absolute bound would be met by
		// everything at the bottom and by nothing at the top -- and a
		// plain relative bound would be met by nothing at the bottom,
		// where the answer is a handful of units and rounding it at all
		// is worth per cents. So the measure is the error MINUS the
		// half-unit every answer is entitled to, over the answer: what
		// is left is the chain's own, and it is the same number at
		// either end of the range.
		worst, at := 0.0, int32(0)
		bias, n := 0.0, 0
		for e := int64(-25 * one); e <= 6*one; e += 9973 {
			got := float64(convert.CvExp2(int32(e)))
			want := math.Exp2(float64(e)/float64(one)) * float64(one)
			net := math.Abs(got-want) - 0.5
			if net > 0 && net/want > worst {
				worst, at = net/want, int32(e)
			}
			if e >= 0 {
				bias += (got - want) / want
				n++
			}
		}
		bias /= float64(n)
		ok(worst < 2e-7, fmt.Sprintf("an exponential is out by %.9f"+
			" relative at %d", worst, at))
		// AND IT IS NOT SYSTEMATICALLY LOW. Every root in the chain is
		// a division, and a division that truncates loses half a unit
		// EVERY time rather than half the time -- which is the whole
		// argument for carrying the chain six bits finer than the
		// answer, so the bias is what says whether that worked.
		ok(math.Abs(bias) < 5e-8, fmt.Sprintf("the exponential leans"+
			" %.10f to one side", bias))
		fmt.Printf("  the exponential is within %.9f relative net of"+
			" half a unit, worst at %d, leaning %.10f\n", worst, at,
			bias)
	}
	{
		// The places a logarithm is a whole number, which the bit loop
		// has to arrive at exactly and not one short.
		exactLog := convert.CvLog2(int32(one)) == 0 &&
			convert.CvLog2(int32(2*one)) == int32(one) &&
			convert.CvLog2(int32(64*one)) == int32(6*one) &&
			convert.CvLog2(int32(one/2)) == -int32(one) &&
			convert.CvLog2(int32(one/16777216)) == -24*int32(one)
		ok(exactLog, "a logarithm of a power of two was not whole")
		ok(convert.CvLog2(0) < -2000000000 &&
			convert.CvLog2(-5) == convert.CvLog2(0),
			"the logarithm of nothing was a number")
		exactExp := convert.CvExp2(0) == int32(one) &&
			convert.CvExp2(int32(one)) == int32(2*one) &&
			convert.CvExp2(-int32(one)) == int32(one/2) &&
			convert.CvExp2(int32(6*one)) == int32(64*one) &&
			convert.CvExp2(-int32(24*one)) == 1
		ok(exactExp, "an exponential of a whole number was not a power"+
			" of two")
		// AND THE ENDS SATURATE. Past six of one there is no value at
		// this scale to hold the answer and past twenty-five there is
		// no value to hold it either, so both ends stop rather than
		// wrapping -- rule 6's other half again.
		ok(convert.CvExp2(int32(6*one)+1) == int32(64*one) &&
			convert.CvExp2(2147483647) == int32(64*one) &&
			convert.CvExp2(-int32(26*one)) == 0 &&
			convert.CvExp2(-2147483648) == 0,
			"an exponential did not saturate at the ends")
	}

	// ------------------------------------------------------- the power
	{
		worst := 0.0
		var wb, we int64
		for b := int64(one / 64); b <= 8*one; b += b/23 + 1 {
			for _, e := range []int64{one / 10, one / 2, 9 * one / 20,
				5 * one / 12, 5 * one / 9, 45 * one / 100, 9 * one / 5,
				12 * one / 5, 563 * one / 256, 256 * one / 563,
				20 * one / 9, one, 2 * one, 3 * one} {
				got := float64(convert.CvPowr(int32(b), int32(e))) /
					float64(one)
				want := math.Pow(float64(b)/float64(one),
					float64(e)/float64(one))
				if want > 64 || want < 1.0/float64(one) {
					continue
				}
				net := math.Abs(got-want)*float64(one) - 0.5
				if net > 0 && net/(want*float64(one)) > worst {
					worst, wb, we = net/(want*float64(one)), b, e
				}
			}
		}
		// THE EXPONENTS ARE THE ONES css-color-4 ASKS FOR and not a
		// grid: 2.4 and its reciprocal for sRGB and Display P3, 1.8 for
		// ProPhoto, 563/256 for a98, 1/0.45 and 0.45 for Rec.2020. A
		// sweep of round numbers would miss that every one of them is a
		// ratio whose logarithm is irrational.
		ok(worst < 6e-7, fmt.Sprintf("a power is out by %.9f relative"+
			" at %d^%d", worst, wb, we))
		fmt.Printf("  the power is within %.9f relative net of half a"+
			" unit, over the exponents css-color-4 asks for, worst at"+
			" %d^%d\n", worst, wb, we)
	}
	{
		// A power of one is the base, a power of nothing is one, and
		// the ends are the ends.
		self, unit := 0, 0
		for b := int64(one / 32); b <= 8*one; b += b/19 + 1 {
			d := int64(convert.CvPowr(int32(b), int32(one))) - b
			if d < 0 {
				d = -d
			}
			if d > 40 {
				self++
			}
			if convert.CvPowr(int32(b), 0) != int32(one) {
				unit++
			}
		}
		ok(self == 0, fmt.Sprintf("a base to the power of one was not"+
			" itself %d times", self))
		ok(unit == 0, fmt.Sprintf("a base to the power of nothing was"+
			" not one %d times", unit))
		ok(convert.CvPowr(0, int32(one)) == 0 &&
			convert.CvPowr(-1, int32(one)) == 0 &&
			convert.CvPowr(int32(one), int32(5*one)) == int32(one),
			"nothing or one raised to a power moved")
		// A POWER RISES WITH ITS BASE, whatever the exponent. That is
		// the property a transfer function is used for -- it is applied
		// to a component and the result is compared against another
		// component's -- and it is the one a chain of rounded roots
		// could break without moving any single answer far.
		wrong := 0
		for _, e := range []int64{12 * one / 5, 5 * one / 12,
			9 * one / 5, 20 * one / 9} {
			last := int64(-1)
			for b := int64(one / 64); b <= 4*one; b += b/31 + 1 {
				v := int64(convert.CvPowr(int32(b), int32(e)))
				if v < last {
					wrong++
				}
				last = v
			}
		}
		ok(wrong == 0, fmt.Sprintf("a power fell as its base rose %d"+
			" times", wrong))
		// AND IT COMES BACK. `(b^p)^(1/p)` is `b` for the four
		// exponents a transfer function and its inverse are made of,
		// which is the one law that scores the two directions together
		// -- an error in the logarithm that the exponential undoes
		// would pass every check above.
		back, worstBack := 0, int64(0)
		for _, pq := range [][2]int64{{12 * one / 5, 5 * one / 12},
			{9 * one / 5, 5 * one / 9},
			{563 * one / 256, 256 * one / 563},
			{20 * one / 9, 45 * one / 100}} {
			for b := int64(one / 64); b <= 4*one; b += b/17 + 1 {
				v := convert.CvPowr(convert.CvPowr(int32(b),
					int32(pq[0])), int32(pq[1]))
				d := int64(v) - b
				if d < 0 {
					d = -d
				}
				if d > worstBack {
					worstBack = d
				}
				// A PART IN A HUNDRED THOUSAND, twice through a
				// logarithm and twice through an exponential.
				if d > one/100000 {
					back++
				}
			}
		}
		ok(back == 0, fmt.Sprintf("a power did not come back through"+
			" its inverse %d times, worst %d units", back, worstBack))
		fmt.Printf("  a power and its inverse return the base within %d"+
			" units of 2^24\n", worstBack)
	}

	// ------------------------------------------- the transfer functions
	//
	// css-color-4 §14 gives four shapes covering six spaces. The
	// reference here is the specification's own formula in float64,
	// which is allowed because the harness is not the engine -- and the
	// laws that do not need it are the stronger ones: a pair returns
	// what it was given, a curve is continuous where its two pieces
	// meet, and white stays white.
	{
		type pair struct {
			name string
			to   func(int32) int32
			from func(int32) int32
			fto  func(float64) float64
			ffrm func(float64) float64
		}
		sgn := func(v float64, f func(float64) float64) float64 {
			if v < 0 {
				return -f(-v)
			}
			return f(v)
		}
		pairs := []pair{
			{"srgb", convert.CvSrgbToLinear, convert.CvSrgbFromLinear,
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						if a <= 0.04045 {
							return a / 12.92
						}
						return math.Pow((a+0.055)/1.055, 2.4)
					})
				},
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						if a <= 0.0031308 {
							return 12.92 * a
						}
						return 1.055*math.Pow(a, 1/2.4) - 0.055
					})
				}},
			{"a98-rgb", convert.CvA98ToLinear, convert.CvA98FromLinear,
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						return math.Pow(a, 563.0/256.0)
					})
				},
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						return math.Pow(a, 256.0/563.0)
					})
				}},
			{"prophoto-rgb", convert.CvProphotoToLinear,
				convert.CvProphotoFromLinear,
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						if a <= 16.0/512.0 {
							return a / 16
						}
						return math.Pow(a, 1.8)
					})
				},
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						if a >= 1.0/512.0 {
							return math.Pow(a, 1/1.8)
						}
						return 16 * a
					})
				}},
			// REC.2020 IS A PURE 2.4 POWER and has no foot at all.
			// css-color-4 §14's `lin_2020` is now BT.1886's
			// reference EOTF -- `sign * pow(abs, 2.4)` -- where it
			// used to be the BT.2020 OETF with an alpha and a beta,
			// and the two differ by a lot rather than a little: at
			// 0.5 the old curve gives 0.260 of linear light and
			// this one 0.190.
			{"rec2020", convert.CvRec2020ToLinear,
				convert.CvRec2020FromLinear,
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						return math.Pow(a, 2.4)
					})
				},
				func(c float64) float64 {
					return sgn(c, func(a float64) float64 {
						return math.Pow(a, 1/2.4)
					})
				}},
		}
		// The sweep is geometric and signed: a component runs from a
		// millionth of one to four of one -- `color(srgb 400% 0 0)` --
		// and every one of these curves is steepest near nothing.
		vs := []int64{0}
		for v := int64(1); v <= 4*one; v += v/48 + 1 {
			vs = append(vs, v, -v)
		}
		wf, wname := 0.0, ""
		wr, wrname := 0.0, ""
		// THE TRIP IS SCORED RELATIVELY, NET OF A UNIT, for the reason
		// every measurement in this file is: a component spans a unit
		// of 2^24 to four of one, two powers compound their relative
		// error, and the curve's own slope multiplies whatever the
		// first of them left. An absolute bound would be met at the
		// bottom and nowhere else.
		rel := func(got, want int64) float64 {
			d := math.Abs(float64(got-want)) - 1
			if d <= 0 || want == 0 {
				return 0
			}
			return d / math.Abs(float64(want))
		}
		white, odd, rising := 0, 0, 0
		for _, p := range pairs {
			for _, v := range vs {
				g := float64(p.to(int32(v))) / float64(one)
				w := p.fto(float64(v) / float64(one))
				if d := math.Abs(g - w); d > wf {
					wf, wname = d, p.name+" to linear"
				}
				g = float64(p.from(int32(v))) / float64(one)
				w = p.ffrm(float64(v) / float64(one))
				if d := math.Abs(g - w); d > wf {
					wf, wname = d, p.name+" from linear"
				}
				// AND IT COMES BACK -- but in ONE DIRECTION only, and
				// which one is the finding. `to` COMPRESSES: sRGB's
				// 2.4 turns a component of a thousandth into a linear
				// value of a hundred-millionth, and at 2^24 that is
				// under a unit. What is lost there is lost, and no
				// inverse can return it. `from` EXPANDS, so the linear
				// round trip loses nothing, and the encoded one is
				// scored as IDEMPOTENCE instead: going round again
				// lands in the same place, which is the whole of what
				// a lossy pair can promise.
				back := int64(p.to(p.from(int32(v))))
				if d := rel(back, v); d > wr {
					wr, wrname = d, p.name
				}
				lin := p.to(int32(v))
				again := int64(p.to(p.from(lin)))
				if d := rel(again, int64(lin)); d > wr {
					wr, wrname = d, p.name
				}
				if p.to(int32(-v)) != -p.to(int32(v)) ||
					p.from(int32(-v)) != -p.from(int32(v)) {
					odd++
				}
			}
			// WHITE STAYS WHITE AND NOTHING STAYS NOTHING, which is the
			// one pair of values every curve in css-color-4 agrees on
			// and the one a misplaced constant cannot survive.
			if p.to(int32(one)) != int32(one) ||
				p.from(int32(one)) != int32(one) ||
				p.to(0) != 0 || p.from(0) != 0 {
				white++
			}
			last := int64(-1) << 40
			for v := int64(-4 * one); v <= 4*one; v += one / 512 {
				g := int64(p.to(int32(v)))
				if g < last {
					rising++
				}
				last = g
			}
		}
		// A PART IN A HUNDRED THOUSAND against the specification's own
		// formula in floating point. The power underneath is worth
		// 1.2e-7 relative; what widens it here is the shoulder, where
		// a component near nothing is raised to 1/2.4 and a relative
		// error in a small number becomes an absolute one in a larger.
		ok(wf < 1e-5, fmt.Sprintf("a transfer function is out by %.9f"+
			" of one at %s", wf, wname))
		// TWO PARTS IN A MILLION, which is `cv-powq`'s 1.2e-7 twice
		// over and the curve's slope on top -- a98's is 4.7 at four of
		// one, and it multiplies what the first power left.
		ok(wr < 2e-6, fmt.Sprintf("a transfer function did not come"+
			" back, out by %.9f relative at %s", wr, wrname))
		ok(odd == 0, fmt.Sprintf("a transfer function was not odd %d"+
			" times", odd))
		ok(white == 0, "white or nothing did not survive a transfer"+
			" function")
		ok(rising == 0, fmt.Sprintf("a transfer function fell %d times",
			rising))
		fmt.Printf("  the transfer functions are within %.9f of one"+
			" (worst %s), round trip within %.9f relative (worst %s)"+
			"\n", wf, wname, wr, wrname)
		// AND THE TWO SPACES WITH NO LINEAR FOOT LOSE A SMALL
		// COMPONENT, which is what a foot is for: a pure power
		// compresses a small component past what any fixed point can
		// hold, and a straight segment does not. sRGB and ProPhoto
		// both meet one near nothing; a98-rgb never did, and REC.2020
		// STOPPED WHEN css-color-4 REPLACED THE BT.2020 OETF WITH
		// BT.1886's PURE 2.4 POWER -- which is this law finding the
		// consequence of that change rather than being told about it.
		//
		// The floors are measured rather than asserted, and they are
		// recorded because a conversion THROUGH either space will lose
		// a dark colour and nothing else in this file will say so.
		footless := map[string]bool{"a98-rgb": true, "rec2020": true}
		floors := map[string]int64{}
		for _, p := range pairs {
			if !footless[p.name] {
				if p.to(1) == 0 && p.to(16) == 0 {
					ok(false, p.name+" lost a component at its foot")
				} else {
					pass++
				}
				continue
			}
			f := int64(0)
			for v := int64(1); v <= one; v++ {
				if p.to(int32(v)) != 0 {
					f = v
					break
				}
			}
			floors[p.name] = f
			ok(f > 1000 && f < one/1000,
				fmt.Sprintf("%s's linear floor is %d units", p.name, f))
		}
		fmt.Printf("  a98-rgb and rec2020 have no linear foot, so a"+
			" component under %d and %d units of 2^24 (%.6f and %.6f of"+
			" one) goes to nothing\n", floors["a98-rgb"],
			floors["rec2020"], float64(floors["a98-rgb"])/float64(one),
			float64(floors["rec2020"])/float64(one))

		// THE TWO PIECES MEET, which is what Rec.2020's alpha and beta
		// are FOR -- they are not measured constants but the solution
		// of the curve being continuous and smooth at the join. So the
		// join is where the gate looks, and a constant mistyped in the
		// last place shows up here and almost nowhere else.
		joins := []struct {
			name string
			f    func(int32) int32
			at   int64
		}{
			{"srgb to linear", convert.CvSrgbToLinear,
				int64(0.04045*float64(one) + 0.5)},
			{"srgb from linear", convert.CvSrgbFromLinear,
				int64(0.0031308*float64(one) + 0.5)},
			{"prophoto to linear", convert.CvProphotoToLinear,
				one / 32},
			{"prophoto from linear", convert.CvProphotoFromLinear,
				one / 512},
		}
		// REC.2020 IS NOT AMONG THEM ANY MORE, and its absence is the
		// finding: css-color-4 replaced the BT.2020 OETF -- the
		// piecewise curve whose alpha and beta existed only to make
		// the two pieces meet -- with BT.1886's pure 2.4 power, which
		// has no join to look at.
		gap, gname := int64(0), ""
		for _, j := range joins {
			lo := int64(j.f(int32(j.at - 1)))
			hi := int64(j.f(int32(j.at + 1)))
			if d := abs(hi - lo); d > gap {
				gap, gname = d, j.name
			}
		}
		// AND THE JOIN IS WALKED A UNIT AT A TIME EITHER SIDE, which is
		// the only way to see a threshold that is in the wrong PLACE.
		// Move sRGB's foot one unit of 0.04045 further and the band it
		// wrongly covers is 839 units wide out of sixty-seven million:
		// a geometric sweep steps over it, and inside it the two
		// branches differ by nineteen units, because the pieces meet
		// CONTINUOUSLY and not smoothly. So the neighbourhood is walked
		// against the specification's own formula with a tolerance of
		// four units rather than the sweep's ten thousand.
		nearWrong, nearName, nearWorst := 0, "", int64(0)
		for _, j := range joins {
			var ref func(float64) float64
			for _, p := range pairs {
				if p.name+" to linear" == j.name {
					ref = p.fto
				}
				if p.name+" from linear" == j.name {
					ref = p.ffrm
				}
			}
			if ref == nil {
				continue
			}
			for v := j.at - 1200; v <= j.at+1200; v++ {
				if v < 0 {
					continue
				}
				got := int64(j.f(int32(v)))
				want := int64(math.Round(ref(float64(v)/float64(one)) *
					float64(one)))
				if d := abs(got - want); d > 4 {
					nearWrong++
					if d > nearWorst {
						nearWorst, nearName = d, j.name
					}
				}
			}
		}
		ok(nearWrong == 0, fmt.Sprintf("a join is in the wrong place:"+
			" %d values near one differ, worst %d units at %s",
			nearWrong, nearWorst, nearName))
		// TWO UNITS ACROSS TWO OF ARGUMENT. Every one of these curves
		// has a slope of at most sixteen at its join (ProPhoto's foot),
		// so a continuous pair cannot move further than that.
		ok(gap <= 34, fmt.Sprintf("a transfer function jumps %d units"+
			" at its join, at %s", gap, gname))
		fmt.Printf("  the widest join is %d units across two of"+
			" argument, at %s, and each is walked 1200 units either"+
			" side\n", gap, gname)
		// AND REC.2020 HAS NO FOOT AND NO CONSTANT. Every other curve
		// here is piecewise; this one is `sign·|c|^2.4` over the whole
		// line, so the law is that it is ODD and that it agrees with
		// the power at the places a foot would have been.
		odd, oddWorst := 0, int32(0)
		for _, v := range []int32{1, 100, 3000, int32(one / 512),
			int32(one / 32), int32(one / 2), int32(one), 4 * int32(one)} {
			for _, f := range []func(int32) int32{
				convert.CvRec2020ToLinear, convert.CvRec2020FromLinear} {
				if d := f(v) + f(-v); d != 0 {
					odd++
					oddWorst = d
				}
			}
			if d := convert.CvRec2020ToLinear(v) -
				convert.CvPowq(v, 12, 5); d != 0 {
				odd++
				oddWorst = d
			}
		}
		ok(odd == 0, fmt.Sprintf("Rec.2020's curve is not odd or is not"+
			" a plain 2.4 power, %d times, worst %d", odd, oddWorst))
	}

	// ------------------------------------------------- the conversions
	//
	// The reference is css-color-4 §14's own algorithm in float64, with
	// the matrices and white points read back out of `nome.cxtable` so
	// that what is scored here is the CONVERSION and not the table --
	// `bb cxtable` scores the table, and a law that mixed the two would
	// fail for either reason and say neither.
	{
		mf := func(m int32, row, col int) float64 {
			return float64(cxtable.CxM[9*int(m)+3*row+col]) /
				float64(int64(1)<<28)
		}
		wf := func(w int32, c int) float64 {
			return float64(cxtable.CxW[3*int(w)+c]) /
				float64(int64(1)<<28)
		}
		apply := func(m int32, a, b, c float64) (float64, float64,
			float64) {
			return mf(m, 0, 0)*a + mf(m, 0, 1)*b + mf(m, 0, 2)*c,
				mf(m, 1, 0)*a + mf(m, 1, 1)*b + mf(m, 1, 2)*c,
				mf(m, 2, 0)*a + mf(m, 2, 1)*b + mf(m, 2, 2)*c
		}
		labRef := func(X, Y, Z float64) (float64, float64, float64) {
			const eps = 216.0 / 24389.0
			const kap = 24389.0 / 27.0
			f := func(t float64) float64 {
				if t > eps {
					return math.Cbrt(t)
				}
				return (kap*t + 16) / 116
			}
			fx := f(X / wf(cxtable.CxWhiteD50(), 0))
			fy := f(Y / wf(cxtable.CxWhiteD50(), 1))
			fz := f(Z / wf(cxtable.CxWhiteD50(), 2))
			// OVER A HUNDRED, because `nome.convert` carries the Lab
			// family in units of white the way css-color-4 already
			// carries OKLab -- 131 does not fit at 2^24 in an i32, and
			// a saturated blue's chroma is 131.
			return (116*fy - 16) / 100, 5 * (fx - fy), 2 * (fy - fz)
		}
		oklabRef := func(X, Y, Z float64) (float64, float64, float64) {
			l, m, s := apply(cxtable.CxXyzToLms(), X, Y, Z)
			return apply(cxtable.CxLmsToOklab(), math.Cbrt(l),
				math.Cbrt(m), math.Cbrt(s))
		}
		v := func(f float64) int32 { return int32(f * float64(one)) }
		u := func(i int32) float64 {
			return float64(i) / float64(one)
		}

		wl, wa, wb, wname := 0.0, 0.0, 0.0, ""
		trip := 0.0
		inside, outside, held := 0, 0, 0
		limit := float64(convert.CvLabMax()) / float64(one)
		// A GRID OF XYZ over the range a real colour occupies -- every
		// white point has Y one, and no in-gamut colour passes about
		// 1.1 in any component -- plus nothing, which is where Lab's
		// straight foot lives and where a cube root is steepest.
		//
		// AND A GRID OF XYZ IS NOT A GRID OF COLOURS. `X = 1.15, Y = 0`
		// is a point in the cube and is nothing anyone can see: its
		// Lab `a` is 461, which is past `cv-lab-max` and past what a
		// value at 2^24 can be in an i32 at all. Those points are
		// counted and checked for SATURATION instead of for accuracy,
		// which is what rule 6 asks a stated domain to be worth.
		for X := 0.0; X <= 1.15; X += 0.043 {
			for Y := 0.0; Y <= 1.15; Y += 0.047 {
				for Z := 0.0; Z <= 1.15; Z += 0.053 {
					type space struct {
						name string
						ref  func(float64, float64, float64) (float64,
							float64, float64)
						to    func(int32, int32, int32, int32) int32
						from  func(int32, int32, int32, int32) int32
						scale float64
					}
					// THE REFERENCE IS ASKED ABOUT THE COLOUR nome WAS
					// GIVEN, not about the one the loop names. A
					// component arrives at 2^24 already, and a cube
					// root's slope at an LMS of a ten-thousandth is a
					// hundred and fifty-five -- so a unit of difference
					// in the INPUT is worth 1.8e-5 in OKLab's `a`, which
					// is larger than anything the module does and is
					// the harness's own quantisation rather than an
					// error. Rounding the input into the reference
					// removes it and leaves what this file is for.
					qx, qy, qz := u(v(X)), u(v(Y)), u(v(Z))
					for _, sp := range []space{
						{"lab", labRef, convert.CvXyzToLab,
							convert.CvLabToXyz, 1},
						{"oklab", oklabRef, convert.CvXyzToOklab,
							convert.CvOklabToXyz, 1},
					} {
						rl, ra, rb := sp.ref(qx, qy, qz)
						out := math.Abs(rl) > limit ||
							math.Abs(ra) > limit || math.Abs(rb) > limit
						gl := u(sp.to(0, v(X), v(Y), v(Z)))
						ga := u(sp.to(1, v(X), v(Y), v(Z)))
						gb := u(sp.to(2, v(X), v(Y), v(Z)))
						if out {
							outside++
							// SATURATED AND NOT WRAPPED, which is the
							// only promise made past the domain.
							for _, pr := range [][2]float64{{gl, rl},
								{ga, ra}, {gb, rb}} {
								if math.Abs(pr[1]) > limit {
									if math.Abs(pr[0]-limit) < 0.001 &&
										pr[0]*pr[1] > 0 {
										held++
									}
								}
							}
							continue
						}
						inside++
						if d := math.Abs(gl-rl) * sp.scale; d > wl {
							wl, wname = d, sp.name+" L"
						}
						if d := math.Abs(ga-ra) * sp.scale; d > wa {
							wa, wname = d, sp.name+" a"
						}
						if d := math.Abs(gb-rb) * sp.scale; d > wb {
							wb, wname = d, sp.name+" b"
						}
						// AND IT COMES BACK, which needs no reference
						// at all and is the law that would catch a
						// white point applied in the wrong direction.
						p0 := sp.to(0, v(X), v(Y), v(Z))
						p1 := sp.to(1, v(X), v(Y), v(Z))
						p2 := sp.to(2, v(X), v(Y), v(Z))
						for i, want := range []float64{X, Y, Z} {
							got := u(sp.from(int32(i), p0, p1, p2))
							if d := math.Abs(got - want); d > trip {
								trip = d
							}
						}
					}
				}
			}
		}
		// A MILLIONTH OF WHITE, and the two spaces are scored on the
		// SAME footing now that both are carried in units of it. Lab's
		// last printed place is 1e-4 of an L, which is 1e-6 of white;
		// OKLab's is 1e-6 of an L, which is the same. One tolerance
		// says the same thing about both.
		ok(wl < 0.000001 && wa < 0.000001 && wb < 0.000001,
			fmt.Sprintf("a perceptual space is out by %.7f %.7f %.7f"+
				" (worst %s)", wl, wa, wb, wname))
		ok(trip < 0.00002, fmt.Sprintf("a colour did not come back"+
			" through a perceptual space, out by %.9f", trip))
		// AND NOW NOTHING IS OUTSIDE, which is the point of carrying
		// the Lab family in units of white. The first draft of this
		// gate found 6165 of 29700 grid points past the domain (D453)
		// -- `X = 1.15, Y = 0` has a Lab `a` of 461 -- and every one
		// of them was past it because 461 does not fit at 2^24 in an
		// i32, not because it is not a colour. In units of white the
		// same point is 4.61, and the domain is 127.
		ok(outside == 0, fmt.Sprintf("%d of %d grid points are still"+
			" past the domain", outside, inside+outside))
		_ = held
		// THE SATURATION IS STILL CHECKED, at an argument no colour
		// reaches, because rule 6 asks for a domain AND for what
		// happens past it.
		// `hypot(127, 127)` IS 179.6 OF ONE, which is 3.01e9 and past
		// an i32 -- so clamping the two components is not enough, and
		// the first draft of `cv-hypot` returned a NEGATIVE chroma for
		// a colour that has none.
		ok(convert.CvMul(2147483647, 2147483647) ==
			convert.CvLabMax() &&
			convert.CvHypot(2147483647, 2147483647) ==
				convert.CvLabMax() &&
			convert.CvHypot(convert.CvLabMax(), convert.CvLabMax()) ==
				convert.CvLabMax() &&
			convert.CvMul(-2147483647, 2147483647) ==
				-convert.CvLabMax(),
			"a value past the domain did not saturate")
		fmt.Printf("  all %d grid points are inside the domain now that"+
			" the Lab family is carried in units of white\n", inside)
		fmt.Printf("  Lab and OKLab are within %.7f of css-color-4's"+
			" own algorithm (worst %s, both in units of white), and XYZ"+
			" returns within %.9f\n", math.Max(wl, math.Max(wa, wb)),
			wname, trip)

		// WHITE IS THE ONE COLOUR BOTH SPACES AGREE ABOUT. D50 white is
		// L 100, a 0, b 0 in Lab; D65 white is L 1, a 0, b 0 in OKLab.
		// A white point applied to the wrong space, or a Bradford
		// adaptation left out, moves these and almost nothing else.
		lw0 := convert.CvXyzToLab(0, v(wf(cxtable.CxWhiteD50(), 0)),
			v(wf(cxtable.CxWhiteD50(), 1)),
			v(wf(cxtable.CxWhiteD50(), 2)))
		lw1 := convert.CvXyzToLab(1, v(wf(cxtable.CxWhiteD50(), 0)),
			v(wf(cxtable.CxWhiteD50(), 1)),
			v(wf(cxtable.CxWhiteD50(), 2)))
		lw2 := convert.CvXyzToLab(2, v(wf(cxtable.CxWhiteD50(), 0)),
			v(wf(cxtable.CxWhiteD50(), 1)),
			v(wf(cxtable.CxWhiteD50(), 2)))
		ok(math.Abs(u(lw0)-1) < 0.000001 && math.Abs(u(lw1)) < 0.000001 &&
			math.Abs(u(lw2)) < 0.000001,
			fmt.Sprintf("D50 white is Lab %.8f %.8f %.8f", u(lw0),
				u(lw1), u(lw2)))
		ow0 := convert.CvXyzToOklab(0, v(wf(cxtable.CxWhiteD65(), 0)),
			v(wf(cxtable.CxWhiteD65(), 1)),
			v(wf(cxtable.CxWhiteD65(), 2)))
		ow1 := convert.CvXyzToOklab(1, v(wf(cxtable.CxWhiteD65(), 0)),
			v(wf(cxtable.CxWhiteD65(), 1)),
			v(wf(cxtable.CxWhiteD65(), 2)))
		ow2 := convert.CvXyzToOklab(2, v(wf(cxtable.CxWhiteD65(), 0)),
			v(wf(cxtable.CxWhiteD65(), 1)),
			v(wf(cxtable.CxWhiteD65(), 2)))
		// NOT EXACTLY ONE, AND css-color-4 SAYS WHY. Ottosson's matrix
		// is printed to ten decimal places and its first row sums to
		// 0.9999999935, so white's L is short by seven parts in a
		// thousand million before any arithmetic here (D445).
		ok(math.Abs(u(ow0)-1) < 0.00001 && math.Abs(u(ow1)) < 0.00001 &&
			math.Abs(u(ow2)) < 0.00001,
			fmt.Sprintf("D65 white is OKLab %.8f %.8f %.8f", u(ow0),
				u(ow1), u(ow2)))
		fmt.Printf("  D50 white is Lab %.8f %.8f %.8f and D65 white is"+
			" OKLab %.8f %.8f %.8f\n", u(lw0), u(lw1), u(lw2), u(ow0),
			u(ow1), u(ow2))

		// AND NOTHING IS NOTHING. Black is L 0 in both, which is the
		// one place Lab's straight foot decides the answer on its own.
		ok(convert.CvXyzToLab(0, 0, 0, 0) == 0 &&
			convert.CvXyzToLab(1, 0, 0, 0) == 0 &&
			convert.CvXyzToLab(2, 0, 0, 0) == 0 &&
			convert.CvXyzToOklab(0, 0, 0, 0) == 0,
			"black was not nothing in a perceptual space")

		// AND Lab's STRAIGHT FOOT, WHICH THE GRID NEVER REACHES.
		// Epsilon is 216/24389, which is 0.008856, and the grid above
		// steps X, Y and Z by 0.043 -- so the only point it visits
		// below epsilon is black, where everything is nothing anyway.
		// Three mutations lived there: the threshold widened by one
		// part in 24389, kappa one short, and the foot's divisor one
		// out. So the foot is swept on its own and its JOIN is walked
		// a unit at a time, which is D452's device for exactly this.
		{
			const eps = 216.0 / 24389.0
			const kap = 24389.0 / 27.0
			ref := func(t float64) float64 {
				if t > eps {
					return math.Cbrt(t)
				}
				return (kap*t + 16) / 116
			}
			fworst, lworst, at := 0.0, 0.0, int64(0)
			check := func(t int64) {
				tv := float64(t) / float64(one)
				g := float64(convert.CvLabF(int32(t))) / float64(one)
				if d := math.Abs(g - ref(tv)); d > fworst {
					fworst, at = d, t
				}
				g = float64(convert.CvLabLight(int32(t))) / float64(one)
				w := (116*ref(tv) - 16) / 100
				if d := math.Abs(g - w); d > lworst {
					lworst, at = d, t
				}
			}
			for t := int64(0); t <= one/20; t += one/40000 + 1 {
				check(t)
			}
			join := int64(eps*float64(one) + 0.5)
			for t := join - 2000; t <= join+2000; t++ {
				if t >= 0 {
					check(t)
				}
			}
			// THREE PARTS IN TEN MILLION, which is tighter than
			// anything else in this file and is tight ON PURPOSE. The
			// foot is a straight line and a rational one, so there is
			// nothing in it to be wrong by more -- and the measurement
			// is 3.0e-8 and 6.3e-8, so the bound is five times what
			// the code needs.
			//
			// IT IS TIGHT BECAUSE OF WHAT IT CATCHES. Epsilon and
			// kappa are chosen by the CIE so that the two pieces meet
			// in VALUE AND IN SLOPE -- at epsilon both are 7.787037 --
			// so a threshold widened by one part in 24389 diverges by
			// only 4.9e-7 across the whole band it wrongly covers. A
			// millionth would let that through and three ten-millionths
			// does not.
			ok(fworst < 0.0000003 && lworst < 0.0000003,
				fmt.Sprintf("Lab's f is out by %.9f and its L by %.9f"+
					" at %d", fworst, lworst, at))
			fmt.Printf("  Lab's f is within %.9f and its L within %.9f"+
				" across epsilon, walked a unit at a time either"+
				" side\n", fworst, lworst)
		}

		// `f` AND ITS INVERSE, on both sides of epsilon -- the branch
		// the grid above reaches only near black.
		fw := 0.0
		for t := int64(0); t <= 2*one; t += one / 1000 {
			back := convert.CvLabFinv(convert.CvLabF(int32(t)))
			if d := math.Abs(float64(int64(back)-t)) / float64(one); d > fw {
				fw = d
			}
		}
		ok(fw < 0.000001, fmt.Sprintf("f did not invert, out by %.9f",
			fw))
		// AND `cv-cube` UNDOES `cv-cbrt`, which OKLab's two directions
		// rest on entirely.
		cw := 0.0
		for t := int64(-4 * one); t <= 4*one; t += one / 300 {
			back := convert.CvCube(convert.CvCbrt(int32(t)))
			if d := math.Abs(float64(int64(back)-t)) / float64(one); d > cw {
				cw = d
			}
		}
		ok(cw < 0.00002, fmt.Sprintf("a cube did not undo a cube root,"+
			" out by %.9f", cw))
		fmt.Printf("  f inverts within %.9f and a cube undoes a cube"+
			" root within %.9f\n", fw, cw)
	}

	// --------------------------------------- an angle and a magnitude
	{
		// A HUE IN TURNS, scored in DEGREES, because degrees are what
		// anyone reads and what Chrome prints: `oklch(0.539974 0.285457
		// 326.643)` ends at a thousandth of a degree.
		worst, wy, wx := 0.0, int64(0), int64(0)
		n := 0
		for _, mag := range []int64{1, 97, 16777, one / 64, one / 3,
			one, 7 * one, 64 * one} {
			for i := 0; i < 720; i++ {
				th := float64(i) * math.Pi / 360
				y := int64(math.Round(math.Sin(th) * float64(mag)))
				x := int64(math.Round(math.Cos(th) * float64(mag)))
				if x == 0 && y == 0 {
					continue
				}
				got := float64(convert.CvAtan2(int32(y), int32(x))) /
					float64(one) * 360
				want := math.Atan2(float64(y), float64(x)) * 180 /
					math.Pi
				if want < 0 {
					want += 360
				}
				d := math.Abs(got - want)
				if d > 180 {
					d = 360 - d
				}
				if d > worst {
					worst, wy, wx = d, y, x
				}
				n++
			}
		}
		// A THOUSANDTH OF A DEGREE, which is the last place a hue is
		// printed at. The series itself is good to 1e-6 of a degree;
		// what widens it is the argument, `y/x` rounded to 2^24 before
		// the arctangent is taken -- the same one-step-too-early
		// rounding D455 is about, and harmless here because an
		// arctangent's slope is at most one.
		ok(worst < 0.001, fmt.Sprintf("an angle is out by %.7f degrees"+
			" at (%d, %d)", worst, wy, wx))
		fmt.Printf("  the angle is within %.7f of a degree over %d"+
			" directions at eight magnitudes\n", worst, n)

		// THE AXES EXACTLY, which a series cannot be trusted to reach
		// on its own and which every achromatic colour lands on.
		ok(convert.CvAtan2(0, one32()) == 0 &&
			convert.CvAtan2(one32(), 0) == int32(one/4) &&
			convert.CvAtan2(0, -one32()) == int32(one/2) &&
			convert.CvAtan2(-one32(), 0) == int32(3*one/4) &&
			convert.CvAtan2(0, 0) == 0,
			"an angle on an axis was not a quarter of a turn")
		// AND IT NEVER LEAVES [0, one), which is what a hue is.
		outside, jumpy := 0, 0
		last := -1.0
		for i := 0; i < 3600; i++ {
			th := float64(i) * math.Pi / 1800
			y := int32(math.Round(math.Sin(th) * float64(one)))
			x := int32(math.Round(math.Cos(th) * float64(one)))
			a := convert.CvAtan2(y, x)
			if a < 0 || int64(a) >= one {
				outside++
			}
			f := float64(a)
			if last >= 0 && f < last && i != 0 {
				jumpy++
			}
			last = f
		}
		ok(outside == 0, fmt.Sprintf("an angle left [0, one) %d times",
			outside))
		// ONE STEP BACKWARDS AND NOT TWO: the sweep passes zero once.
		ok(jumpy <= 1, fmt.Sprintf("an angle went backwards %d times",
			jumpy))
	}
	{
		// THE MAGNITUDE, against floating point and against the two
		// laws it cannot miss: a chroma on an axis is the component
		// itself, and it does not care which way round its arguments
		// come.
		worst := 0.0
		swap, axis := 0, 0
		for a := int64(-64 * one); a <= 64*one; a += one/7 + 1 {
			for b := int64(-64 * one); b <= 64*one; b += one/5 + 1 {
				g := float64(convert.CvHypot(int32(a), int32(b)))
				w := math.Hypot(float64(a), float64(b))
				if d := math.Abs(g - w); d > worst {
					worst = d
				}
				if convert.CvHypot(int32(a), int32(b)) !=
					convert.CvHypot(int32(b), int32(a)) {
					swap++
				}
			}
		}
		for a := int64(0); a <= 64*one; a += one/3 + 1 {
			if int64(convert.CvHypot(int32(a), 0)) != a ||
				int64(convert.CvHypot(0, int32(-a))) != a {
				axis++
			}
		}
		// HALF A UNIT, because it rounds and the square root of a sum
		// of two exact squares has nothing else in it.
		ok(worst <= 0.5, fmt.Sprintf("a magnitude is out by %.3f units",
			worst))
		ok(swap == 0, fmt.Sprintf("a magnitude depended on the order of"+
			" its arguments %d times", swap))
		ok(axis == 0, fmt.Sprintf("a magnitude on an axis was not the"+
			" component %d times", axis))
		fmt.Printf("  the magnitude is within %.3f of a unit and does"+
			" not care which argument is which\n", worst)
	}

	// -------------------------------------------- a sine and a cosine
	{
		worst, at := 0.0, int64(0)
		for t := int64(-one); t <= 2*one; t += one/4096 + 1 {
			th := float64(t) / float64(one) * 2 * math.Pi
			gs := float64(convert.CvSin(int32(t))) / float64(one)
			gc := float64(convert.CvCos(int32(t))) / float64(one)
			if d := math.Abs(gs - math.Sin(th)); d > worst {
				worst, at = d, t
			}
			if d := math.Abs(gc - math.Cos(th)); d > worst {
				worst, at = d, t
			}
		}
		// A PART IN TEN MILLION, which is two roundings of the series
		// and one of the sixty-four that takes it from the fine scale
		// to this one.
		ok(worst < 1e-7, fmt.Sprintf("a sine is out by %.9f at %d",
			worst, at))
		fmt.Printf("  the sine and the cosine are within %.9f of one,"+
			" worst at %d\n", worst, at)
		// THE QUARTERS EXACTLY, which a series cannot be trusted to
		// reach and every axis of a colour space lands on.
		ok(convert.CvSin(0) == 0 &&
			convert.CvSin(int32(one/4)) == int32(one) &&
			convert.CvSin(int32(one/2)) == 0 &&
			convert.CvSin(int32(3*one/4)) == -int32(one) &&
			convert.CvCos(0) == int32(one) &&
			convert.CvCos(int32(one/4)) == 0 &&
			convert.CvCos(int32(one/2)) == -int32(one) &&
			convert.CvCos(int32(3*one/4)) == 0,
			"a sine or a cosine on a quarter turn was not exact")
		// AND A TURN IS A TURN, however far round the argument has
		// gone -- which an interpolation between two hues does
		// constantly.
		wrap := 0
		for t := int64(0); t < one; t += one/997 + 1 {
			if convert.CvSin(int32(t)) != convert.CvSin(int32(t-one)) ||
				convert.CvCos(int32(t)) != convert.CvCos(int32(t+one)) {
				wrap++
			}
		}
		ok(wrap == 0, fmt.Sprintf("a sine did not wrap %d times", wrap))
		// AND THE PYTHAGOREAN IDENTITY, which no reference is needed
		// for and which a wrong quadrant cannot survive.
		pyth := 0.0
		for t := int64(0); t < one; t += one/1499 + 1 {
			sn := float64(convert.CvSin(int32(t))) / float64(one)
			cs := float64(convert.CvCos(int32(t))) / float64(one)
			if d := math.Abs(sn*sn + cs*cs - 1); d > pyth {
				pyth = d
			}
		}
		ok(pyth < 3e-7, fmt.Sprintf("sin^2 + cos^2 is out by %.9f",
			pyth))
		fmt.Printf("  sin^2 + cos^2 is one within %.9f\n", pyth)
	}
	{
		// THE POLAR PAIR, which is `hypot` and `atan2` one way and a
		// sine and a cosine the other, and the law that matters is
		// that it comes back.
		worst := 0.0
		// TO TWO OF WHITE, which is past any colour: a saturated
		// blue's Lab `b` is -1.12 of white and nothing real passes
		// 1.5.
		for a := int64(-2 * one); a <= 2*one; a += one/7 + 1 {
			for b := int64(-2 * one); b <= 2*one; b += one/5 + 1 {
				c := convert.CvToPolar(1, 0, int32(a), int32(b))
				h := convert.CvToPolar(2, 0, int32(a), int32(b))
				ba := int64(convert.CvFromPolar(1, 0, c, h))
				bb := int64(convert.CvFromPolar(2, 0, c, h))
				for _, pr := range [][2]int64{{ba, a}, {bb, b}} {
					d := math.Abs(float64(pr[0]-pr[1])) / float64(one)
					if d > worst {
						worst = d
					}
				}
			}
		}
		// A PART IN A HUNDRED THOUSAND OF A CHROMA. The hue is a turn
		// at 2^24, so its own quantisation is 2.1e-5 of a degree, and
		// at a chroma of 120 that is an arc of 4.4e-5 -- which is what
		// this measures and is the whole of it.
		ok(worst < 0.0001, fmt.Sprintf("a polar round trip is out by"+
			" %.9f", worst))
		// AND L IS CARRIED THROUGH UNTOUCHED, which is the one thing
		// the polar step must not do anything to.
		ok(convert.CvToPolar(0, 12345678, 1, 2) == 12345678 &&
			convert.CvFromPolar(0, 12345678, 1, 2) == 12345678,
			"the polar step moved the lightness")
		// AND AN ACHROMATIC COLOUR HAS NO HUE, which is nothing here
		// and is `none` in css-color-4 -- recorded rather than baked
		// in, since `none` is not a number this can return.
		ok(convert.CvToPolar(1, 0, 0, 0) == 0 &&
			convert.CvToPolar(2, 0, 0, 0) == 0 &&
			convert.CvFromPolar(1, 0, 0, int32(one/3)) == 0 &&
			convert.CvFromPolar(2, 0, 0, int32(one/3)) == 0,
			"an achromatic colour had a chroma or a hue")
		fmt.Printf("  a colour returns through polar within %.9f of a"+
			" component\n", worst)
	}

	// ----------------------------------------------------- hsl and hwb
	//
	// TWO SPACES THAT ARE sRGB IN OTHER CLOTHES, and css-color-5 is why
	// they are in the graph at all: either may be the interpolation
	// space of a `color-mix()`, so every other space has to be able to
	// become one and to come back.
	//
	// THE REFERENCE IS css-color-4 §7 AND §8 WRITTEN OUT AGAIN, in
	// doubles, as every other conversion here is scored -- and with the
	// same caveat, that a formula transcribed wrongly in both places is
	// self-consistent and wrong in both. What answers that for these two
	// is the last law of this block, which asks `nome.cssvalues`: the
	// parser has written `hsl()` and `hwb()` out of `m1` and `m2` since
	// Color 3, which is the OTHER formulation of the same rule, so a
	// disagreement between them is a reading and not a rounding.
	//
	// AND THE REFERENCE IS ASKED ABOUT THE COLOUR THE CONVERTER WAS
	// GIVEN, not about the one the loop meant. A tenth is not a number
	// at 2^24, so `at(0.1)` is a rounding of the question before the
	// arithmetic sees it; scoring against the unrounded tenth measured
	// that rounding and called it error. D456 in the other direction.
	{
		hslRGB := func(h, s, l float64) [3]float64 {
			h = math.Mod(h, 360)
			if h < 0 {
				h += 360
			}
			a := s * math.Min(l, 1-l)
			f := func(n float64) float64 {
				k := math.Mod(n+h/30, 12)
				return l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))
			}
			return [3]float64{f(0), f(8), f(4)}
		}
		rgbHSL := func(r, g, b float64) [3]float64 {
			hi := math.Max(r, math.Max(g, b))
			lo := math.Min(r, math.Min(g, b))
			h, s, l := 0.0, 0.0, (lo+hi)/2
			if d := hi - lo; d != 0 {
				if den := math.Min(l, 1-l); den != 0 {
					s = (hi - l) / den
				}
				switch hi {
				case r:
					h = (g - b) / d
					if g < b {
						h += 6
					}
				case g:
					h = (b-r)/d + 2
				default:
					h = (r-g)/d + 4
				}
				h *= 60
			}
			if s < 0 {
				h += 180
				s = -s
			}
			if h >= 360 {
				h -= 360
			}
			return [3]float64{h, s, l}
		}
		hwbRGB := func(h, w, bk float64) [3]float64 {
			if w+bk >= 1 {
				g := w / (w + bk)
				return [3]float64{g, g, g}
			}
			out := hslRGB(h, 1, 0.5)
			for i := range out {
				out[i] = out[i]*(1-w-bk) + w
			}
			return out
		}
		at := func(v float64) int32 {
			return int32(math.Round(v * float64(one)))
		}
		val := func(v int32) float64 { return float64(v) / float64(one) }
		// The colour the converter was actually given, in the units the
		// reference reads: a hue in degrees and two fractions.
		asked := func(deg, x, y float64) (int32, int32, int32,
			float64, float64, float64) {
			h, p, q := at(deg/360), at(x), at(y)
			return h, p, q, val(h) * 360, val(p), val(q)
		}

		// HSL TO sRGB, AND THE HUE IS A TURN HERE AND DEGREES THERE,
		// which is the one place this module's convention and CSS's
		// have to be written down beside each other.
		//
		// A UNIT OF 2^24 IS 0.0000000596, AND THE BOUND IS TWO OF THEM:
		// `a = s·min(l, 1 - l)` rounds once and `a·t` rounds once, `t`
		// being exact for any hue. Nothing else in `f(n)` rounds at all.
		worst, wat := 0.0, ""
		for hi := 0; hi < 36; hi++ {
			for si := 0; si <= 10; si++ {
				for li := 0; li <= 10; li++ {
					h, s, l, hd, sv, lv := asked(float64(hi)*10,
						float64(si)/10, float64(li)/10)
					want := hslRGB(hd, sv, lv)
					for i := int32(0); i < 3; i++ {
						got := val(convert.CvHslToSrgb(i, h, s, l))
						if d := math.Abs(got - want[i]); d > worst {
							worst, wat = d, fmt.Sprintf("hsl(%g %g %g)",
								hd, sv, lv)
						}
					}
				}
			}
		}
		ok(worst < 0.00000012, fmt.Sprintf("hsl is out by %.9f at %s",
			worst, wat))
		fmt.Printf("  hsl is within %.9f of one -- two units of 2^24 --"+
			" of css-color-4's own algorithm over %d triples, worst"+
			" %s\n", worst, 36*11*11, wat)

		// AND hwb, WHOSE OWN CASE IS THE GREY. `w + b >= 1` leaves the
		// hue no room and css-color-4 answers `w/(w + b)`, which is not
		// a guard against a division by nothing but the specification's
		// own arithmetic -- and the grid reaches it, since `si + bi`
		// passes ten. One more rounding than `hsl`, for the scaling.
		worst, wat = 0.0, ""
		greys := 0
		for hi := 0; hi < 36; hi++ {
			for si := 0; si <= 10; si++ {
				for bi := 0; bi <= 10; bi++ {
					h, w, bk, hd, wv, kv := asked(float64(hi)*10,
						float64(si)/10, float64(bi)/10)
					if wv+kv >= 1 {
						greys++
					}
					want := hwbRGB(hd, wv, kv)
					for i := int32(0); i < 3; i++ {
						got := val(convert.CvHwbToSrgb(i, h, w, bk))
						if d := math.Abs(got - want[i]); d > worst {
							worst, wat = d, fmt.Sprintf("hwb(%g %g %g)",
								hd, wv, kv)
						}
					}
				}
			}
		}
		ok(worst < 0.00000018, fmt.Sprintf("hwb is out by %.9f at %s",
			worst, wat))
		ok(greys > 0, "no hwb triple left the hue no room")
		fmt.Printf("  hwb is within %.9f of one over %d triples, of"+
			" which %d are the grey w/(w+b), worst %s\n", worst,
			36*11*11, greys, wat)

		// AND BACK, OVER A GRID THAT GOES OUT OF GAMUT ON PURPOSE.
		// A component outside [0,1] is what `color-mix(in hsl,
		// lab(...), ...)` produces, and it is the case where
		// css-color-4's saturation comes out NEGATIVE and the
		// specification turns it around by adding half a turn to the
		// hue. A grid that stopped at the gamut would never reach it.
		//
		// THE SATURATION IS SCORED WITH ITS CONDITIONING PUT BACK, and
		// that is the whole of what rule 6 asks here. `s` is
		// `(max - l)/min(l, 1 - l)`, and the lightness rounds once in
		// the numerator and once in the denominator, so the error is
		//
		//     (1 + s) · half a unit / min(l, 1 - l)
		//
		// and NEITHER FACTOR IS THIS FUNCTION'S DOING. A lightness a
		// thousandth from an end divides by a thousandth, and a colour
		// far outside sRGB has a saturation of three; an absolute
		// bound on `s` would be a bound on those two rather than on
		// the arithmetic. Dividing the error by both leaves A UNIT OF
		// 2^24, which is the two roundings this function does: the
		// lightness once, and the division that makes `s` once. The
		// grid reaches `s = 3` at `srgb(-0.2 -0.2 0.4)`, which is
		// where the conditioning is widest.
		worstA, wa := 0.0, ""
		worstS, ws := 0.0, ""
		outside := 0
		for ri := -2; ri <= 12; ri++ {
			for gi := -2; gi <= 12; gi += 3 {
				for bi := -2; bi <= 12; bi += 3 {
					r, g, b := at(float64(ri)/10), at(float64(gi)/10),
						at(float64(bi)/10)
					rv, gv, bv := val(r), val(g), val(b)
					if rv < 0 || rv > 1 || gv < 0 || gv > 1 ||
						bv < 0 || bv > 1 {
						outside++
					}
					want := rgbHSL(rv, gv, bv)
					name := fmt.Sprintf("srgb %g %g %g", rv, gv, bv)
					// The hue is a turn here and degrees there, and
					// the two ends of the wheel are the same place.
					dh := math.Abs(val(convert.CvSrgbToHsl(0, r, g, b)) -
						want[0]/360)
					if dh > 0.5 {
						dh = 1 - dh
					}
					if dh > worstA {
						worstA, wa = dh, name+" hue"
					}
					dl := math.Abs(val(convert.CvSrgbToHsl(2, r, g, b)) -
						want[2])
					if dl > worstA {
						worstA, wa = dl, name+" lightness"
					}
					den := math.Abs(math.Min(want[2], 1-want[2]))
					ds := math.Abs(val(convert.CvSrgbToHsl(1, r, g, b))-
						want[1]) * den / (1 + math.Abs(want[1]))
					if ds > worstS {
						worstS, ws = ds, name
					}
				}
			}
		}
		ok(worstA < 0.00000006, fmt.Sprintf("hsl's hue or lightness is"+
			" out by %.9f at %s", worstA, wa))
		ok(worstS < 0.00000006, fmt.Sprintf("hsl's saturation is out"+
			" by %.9f at %s", worstS, ws))
		ok(outside > 0, "no sRGB triple in the grid is out of gamut")
		fmt.Printf("  sRGB to hsl is within %.9f of a hue or a"+
			" lightness, and %.9f -- a unit of 2^24 -- of a"+
			" saturation once its (1+s)/min(l, 1-l) is put back, over"+
			" %d triples, %d of them out of gamut\n", worstA, worstS,
			15*6*6, outside)

		// AND hwb's HUE IS NOT hsl's, WHICH LOOKED LIKE A TIDY-UP TO
		// FOLD INTO ONE FUNCTION AND IS A RULE. css-color-4 gives hwb
		// its own `rgbToHue`, whose comment says in as many words that
		// `potential negative saturation is ignored` -- where `rgbToHsl`
		// turns a negative saturation around by adding half a turn. So a
		// colour OUTSIDE sRGB has one hue in hsl and another in hwb,
		// exactly half a turn apart, and a colour inside has one hue.
		// `color-mix(in hwb, lch(none 20 180))` came out with its red
		// and green swapped while these were one function.
		apart, together := 0, 0
		for ri := -2; ri <= 12; ri++ {
			for gi := -2; gi <= 12; gi += 3 {
				for bi := -2; bi <= 12; bi += 3 {
					r, g, b := at(float64(ri)/10), at(float64(gi)/10),
						at(float64(bi)/10)
					h := convert.CvSrgbHue(r, g, b)
					k := convert.CvSrgbToHsl(0, r, g, b)
					neg := convert.CvSrgbToHsl(1, r, g, b) > 0 &&
						val(r) >= 0 && val(r) <= 1 && val(g) >= 0 &&
						val(g) <= 1 && val(b) >= 0 && val(b) <= 1
					half := (h + int32(one)/2) % int32(one)
					if k == h {
						together++
					} else if k == half {
						apart++
					} else {
						ok(false, fmt.Sprintf("hsl and hwb disagree about"+
							" srgb %g %g %g by neither nothing nor half a"+
							" turn", val(r), val(g), val(b)))
					}
					if neg && k != h {
						ok(false, fmt.Sprintf("a colour inside sRGB has two"+
							" hues at %g %g %g", val(r), val(g), val(b)))
					}
				}
			}
		}
		ok(apart > 0 && together > 0,
			fmt.Sprintf("%d of the grid's colours have one hue in hsl and"+
				" another in hwb, and %d have one", apart, together))
		fmt.Printf("  hsl and hwb share a hue for %d of the grid's colours"+
			" and are half a turn apart for the %d css-color-4 gives a"+
			" negative saturation\n", together, apart)

		// A GREY HAS NO SATURATION AND THEREFORE NO HUE, which is the
		// rule `cv-to-polar` states for a chroma and is why
		// `color-mix(in hsl, white, blue)` takes blue's hue: white
		// converts to hsl with a saturation of nothing, so its hue is
		// powerless and the missing component is carried forward.
		// RECORDED RATHER THAN BAKED IN, because `none` is not a
		// number these can return.
		grey := 0
		for gi := 0; gi <= 10; gi++ {
			v := at(float64(gi) / 10)
			if convert.CvSrgbToHsl(1, v, v, v) != 0 ||
				convert.CvSrgbToHsl(0, v, v, v) != 0 ||
				convert.CvSrgbToHwb(0, v, v, v) != 0 {
				grey++
			}
		}
		ok(grey == 0, fmt.Sprintf("%d greys have a saturation or a hue"+
			" in hsl or hwb", grey))

		// AND A PURE HUE IS A CORNER -- WHERE A SIXTH OF A TURN IS A
		// NUMBER, WHICH IS AT TWO OF THE SIX. `hsl(H 100% 50%)` and
		// `hwb(H 0% 0%)` at the six sixths are the six corners of the
		// sRGB cube that are neither black nor white, and 2^24 divides
		// by six with 2796202.67 left over: only nothing and half a
		// turn are exact, and the other four carry eight units into
		// `k`, which `a` halves into four of a component.
		//
		// THAT IS A COST OF THE TURN AND NOT OF THE ARITHMETIC, and it
		// is the one place the convention this module chose is worse
		// than CSS's: `60deg` is exact at `nome.cssvalues`'s million
		// and a sixth of a turn is exact nowhere.
		corners := [][3]int32{{1, 0, 0}, {1, 1, 0}, {0, 1, 0},
			{0, 1, 1}, {0, 0, 1}, {1, 0, 1}}
		edge, exact6 := int32(0), 0
		for k, want := range corners {
			h := int32((int64(k)*int64(one) + 3) / 6)
			off := int32(0)
			for i := int32(0); i < 3; i++ {
				w := want[i] * int32(one)
				a := convert.CvHslToSrgb(i, h, int32(one), int32(one/2))
				b := convert.CvHwbToSrgb(i, h, 0, 0)
				for _, g := range []int32{a - w, b - w} {
					if g < 0 {
						g = -g
					}
					if g > off {
						off = g
					}
				}
			}
			if off == 0 {
				exact6++
			}
			if off > edge {
				edge = off
			}
		}
		ok(exact6 == 2, fmt.Sprintf("%d of the six pure hues are exact"+
			" corners, not two", exact6))
		ok(edge <= 4, fmt.Sprintf("a pure hue is %d units from its"+
			" corner", edge))
		fmt.Printf("  a grey has no hue in hsl or hwb, and the six pure"+
			" hues are the six corners -- two exactly, four within %d"+
			" units, which is what a sixth of 2^24 costs\n", edge)

		// AND THE PARSER AGREES, WHICH IS THE READING AND NOT THE
		// ARITHMETIC. `nome.cssvalues` has written `hsl()` and `hwb()`
		// out of `m1` and `m2` since Color 3 -- the other formulation
		// of the same rule, at a scale of a million, answering a byte.
		// Two independent transcriptions agreeing is what says the
		// reading above is css-color-4's and not this file's.
		//
		// SO THE THIRD PARTY IS AN EXACT RATIONAL. Every input here is
		// a whole number of degrees and of per cent, so the answer is
		// a ratio of integers and `big.Rat` holds it exactly -- and
		// the two engines are scored against THAT rather than against
		// each other, which is what tells a disagreement from a tie.
		//
		// AND SEVENTY-FOUR OF THEM ARE TIES. `hwb(350deg 40% 40%)` is
		// 13/30 of blue, which is 110.5 of 255 exactly: half away from
		// zero says 111, the million lands a hair below the half and
		// says 110. Neither is wrong about the colour and no scale
		// settles it, so the law is that every disagreement is one of
		// these -- not that there are none.
		rat := func(n, d int64) *big.Rat { return big.NewRat(n, d) }
		ratHSL := func(deg, s, l *big.Rat) [3]*big.Rat {
			lo := new(big.Rat).Sub(rat(1, 1), l)
			if lo.Cmp(l) > 0 {
				lo.Set(l)
			}
			a := new(big.Rat).Mul(s, lo)
			f := func(n int64) *big.Rat {
				k := new(big.Rat).Add(rat(n, 1),
					new(big.Rat).Quo(deg, rat(30, 1)))
				for k.Cmp(rat(12, 1)) >= 0 {
					k.Sub(k, rat(12, 1))
				}
				for k.Sign() < 0 {
					k.Add(k, rat(12, 1))
				}
				t := new(big.Rat).Sub(k, rat(3, 1))
				if u := new(big.Rat).Sub(rat(9, 1), k); u.Cmp(t) < 0 {
					t.Set(u)
				}
				if t.Cmp(rat(1, 1)) > 0 {
					t.SetInt64(1)
				}
				if t.Cmp(rat(-1, 1)) < 0 {
					t.SetInt64(-1)
				}
				return new(big.Rat).Sub(l, new(big.Rat).Mul(a, t))
			}
			return [3]*big.Rat{f(0), f(8), f(4)}
		}
		ratHWB := func(deg, w, bk *big.Rat) [3]*big.Rat {
			sum := new(big.Rat).Add(w, bk)
			if sum.Cmp(rat(1, 1)) >= 0 {
				g := new(big.Rat).Quo(w, sum)
				return [3]*big.Rat{g, new(big.Rat).Set(g),
					new(big.Rat).Set(g)}
			}
			room := new(big.Rat).Sub(rat(1, 1), sum)
			out := ratHSL(deg, rat(1, 1), rat(1, 2))
			for i := range out {
				out[i] = new(big.Rat).Add(new(big.Rat).Mul(out[i], room), w)
			}
			return out
		}
		// The byte the exact value rounds to, half away from zero and
		// clamped, and whether the question was a tie.
		byteOf := func(v *big.Rat) (int32, bool) {
			x := new(big.Rat).Mul(v, rat(255, 1))
			if x.Sign() < 0 {
				return 0, false
			}
			if x.Cmp(rat(255, 1)) > 0 {
				return 255, false
			}
			twice := new(big.Rat).Mul(x, rat(2, 1))
			tie := twice.IsInt() && !x.IsInt()
			n := new(big.Int).Add(new(big.Int).Mul(x.Num(), big.NewInt(2)),
				x.Denom())
			d := new(big.Int).Mul(x.Denom(), big.NewInt(2))
			q := new(big.Int).Div(n, d)
			return int32(q.Int64()), tie
		}
		ties, off, wo := 0, 0, ""
		bad := 0
		for hi := 0; hi < 36; hi++ {
			for si := 0; si <= 10; si += 2 {
				for li := 0; li <= 10; li += 2 {
					deg, p, q := int64(hi)*10, int64(si)*10, int64(li)*10
					hue := int32((deg*int64(one) + 180) / 360)
					pc := int32((p*int64(one) + 50) / 100)
					qc := int32((q*int64(one) + 50) / 100)
					for _, t := range []struct {
						src  string
						want [3]*big.Rat
						from func(int32, int32, int32, int32) int32
					}{
						{fmt.Sprintf("hsl(%ddeg %d%% %d%%)", deg, p, q),
							ratHSL(rat(deg, 1), rat(p, 100), rat(q, 100)),
							convert.CvHslToSrgb},
						{fmt.Sprintf("hwb(%ddeg %d%% %d%%)", deg, p, q),
							ratHWB(rat(deg, 1), rat(p, 100), rat(q, 100)),
							convert.CvHwbToSrgb},
					} {
						said := parsedRGB(t.src)
						if said == nil {
							bad++
							continue
						}
						for i := int32(0); i < 3; i++ {
							v := t.from(i, hue, pc, qc)
							if v < 0 {
								v = 0
							}
							if v > int32(one) {
								v = int32(one)
							}
							b := int32((int64(v)*255 + int64(one)/2) /
								int64(one))
							w, tie := byteOf(t.want[i])
							if b != said[i] {
								if tie {
									ties++
								} else {
									off++
									wo = fmt.Sprintf("%s component %d:"+
										" parser %d, converter %d,"+
										" exactly %s", t.src, i, said[i],
										b, t.want[i].FloatString(6))
								}
							}
							if d := b - w; d > 1 || d < -1 {
								bad++
							}
							if d := said[i] - w; d > 1 || d < -1 {
								bad++
							}
						}
					}
				}
			}
		}
		ok(bad == 0, fmt.Sprintf("%d bytes are more than one from the"+
			" exact answer", bad))
		ok(off == 0, fmt.Sprintf("the parser and the converter disagree"+
			" %d times away from a tie -- %s", off, wo))
		ok(ties > 0, "no colour in the grid is a tie at a half byte")
		fmt.Printf("  and `nome.cssvalues` writes the same %d colours"+
			" from m1 and m2, every byte within one of the exact"+
			" rational and every one of the %d disagreements a tie at"+
			" a half\n", 36*6*6*2, ties)
	}

	// -------------------------------------------------- the space graph
	{
		names := []string{"srgb", "srgb-linear", "display-p3", "a98-rgb",
			"prophoto-rgb", "rec2020", "xyz-d50", "xyz-d65", "lab",
			"lch", "oklab", "oklch", "display-p3-linear", "hsl", "hwb"}
		ok(int(convert.CvSpCount()) == len(names),
			"the space graph does not have fifteen spaces")
		// EVERY SPACE RETURNS EVERY COLOUR, which is the law the whole
		// graph rests on: a colour converted to any other space and
		// back is the colour. It needs no reference, it catches a
		// matrix used in place of its inverse, a white point adapted
		// the wrong way, and a transfer function applied twice.
		//
		// THE COLOURS ARE sRGB ONES and the trip is out and back, so
		// every one of them is inside every gamut at the start and the
		// end whatever happens in between.
		worst, wn := 0.0, ""
		for _, c := range [][3]float64{
			{0, 0, 0}, {1, 1, 1}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1},
			{0.5, 0.5, 0.5}, {0.2, 0.4, 0.6}, {0.9, 0.1, 0.35},
			{0.03, 0.03, 0.03}, {0.999, 0.998, 0.997}, {1, 0.5, 0},
			{0.05, 0.9, 0.45},
		} {
			c0, c1, c2 := int32(c[0]*float64(one)),
				int32(c[1]*float64(one)), int32(c[2]*float64(one))
			for sp := int32(0); sp < convert.CvSpCount(); sp++ {
				t0 := convert.CvConvert(0, sp, 0, c0, c1, c2)
				t1 := convert.CvConvert(0, sp, 1, c0, c1, c2)
				t2 := convert.CvConvert(0, sp, 2, c0, c1, c2)
				for i, want := range []int32{c0, c1, c2} {
					got := convert.CvConvert(sp, 0, int32(i), t0, t1, t2)
					d := math.Abs(float64(got-want)) / float64(one)
					if d > worst {
						worst, wn = d, names[sp]
					}
				}
			}
		}
		// A PART IN TWENTY THOUSAND of a component. What sets it is
		// a98-rgb, which loses a dark colour outright (D451) -- the
		// 0.03 grey goes through a linear value of 0.0005 and comes
		// back a few units light.
		ok(worst < 0.00005, fmt.Sprintf("a colour did not return from"+
			" %s, out by %.9f", wn, worst))
		fmt.Printf("  every one of %d spaces returns an sRGB colour"+
			" within %.9f, worst %s\n", len(names), worst, wn)

		// AND A POLAR SPACE AND ITS TWIN ARE ONE STEP AND NOT A TRIP
		// THROUGH THE HUB, which is css-color-4 §9.5 and §9.6 and is
		// worth a law because the difference is a SERIALISED DIGIT:
		// `oklab(0 0.1 0)` round the hub comes back with a `b` of about
		// a millionth, and a millionth of a `b` on a chroma of a tenth
		// is a hue of 359.94 where the corpus asks for nought.
		for _, pair := range [][2]int32{{8, 9}, {10, 11}} {
			rect, polar := pair[0], pair[1]
			a0, a1, a2 := int32(one/4), int32(one/10), int32(0)
			ok(convert.CvConvert(rect, polar, 2, a0, a1, a2) == 0,
				fmt.Sprintf("space %d to %d gives a hue of %d for a colour"+
					" on the positive axis", rect, polar,
					convert.CvConvert(rect, polar, 2, a0, a1, a2)))
			for i := int32(0); i < 3; i++ {
				ok(convert.CvConvert(rect, polar, i, a0, a1, a2) ==
					convert.CvToPolar(i, a0, a1, a2) &&
					convert.CvConvert(polar, rect, i, a0, a1, a2) ==
						convert.CvFromPolar(i, a0, a1, a2),
					fmt.Sprintf("space %d and %d do not convert by the"+
						" polar step alone", rect, polar))
			}
		}

		// AND A SPACE TO ITSELF IS THE COMPONENT, exactly -- not
		// nearly. css-color-4 leaves a colour already in the target
		// space alone, and a trip through the hub would cost it a
		// rounding and a gamut it may be outside of.
		same := 0
		for sp := int32(0); sp < convert.CvSpCount(); sp++ {
			for i := int32(0); i < 3; i++ {
				if convert.CvConvert(sp, sp, i, 111111, -222222,
					333333) != []int32{111111, -222222, 333333}[i] {
					same++
				}
			}
		}
		ok(same == 0, fmt.Sprintf("a space to itself moved a component"+
			" %d times", same))

		// WHITE IS WHITE EVERYWHERE, which is the one colour every
		// space in css-color-4 agrees about and the law a Bradford
		// adaptation left out cannot survive. In an RGB space it is
		// all three components at one; in `xyz-d65` it is the D65
		// white point; in Lab it is L 100; in OKLab L 1.
		wwhite := 0.0
		for sp := int32(0); sp < convert.CvSpCount(); sp++ {
			if sp == 6 || sp == 7 || sp >= 8 {
				continue
			}
			for i := int32(0); i < 3; i++ {
				g := convert.CvConvert(0, sp, i, int32(one), int32(one),
					int32(one))
				d := math.Abs(float64(g)-float64(one)) / float64(one)
				if d > wwhite {
					wwhite = d
				}
			}
		}
		labL := convert.CvConvert(0, 8, 0, int32(one), int32(one),
			int32(one))
		okL := convert.CvConvert(0, 10, 0, int32(one), int32(one),
			int32(one))
		ok(wwhite < 0.00001, fmt.Sprintf("white was not white in every"+
			" RGB space, out by %.9f", wwhite))
		ok(math.Abs(float64(labL)/float64(one)-1) < 0.00001 &&
			math.Abs(float64(okL)/float64(one)-1) < 0.00002,
			fmt.Sprintf("white is Lab L %.8f and OKLab L %.8f",
				float64(labL)/float64(one),
				float64(okL)/float64(one)))
		fmt.Printf("  sRGB white is white in every RGB space within"+
			" %.9f, Lab L %.8f, OKLab L %.8f\n", wwhite,
			float64(labL)/float64(one), float64(okL)/float64(one))
	}

	// ------------------------------------------------ against a browser
	//
	// Everything above scores `nome.convert` against css-color-4's
	// algorithm written out again in this file, which proves the
	// arithmetic and NOT the reading: a formula transcribed wrongly here
	// and implemented to match is self-consistent and wrong. So the last
	// law is a second implementation -- Chrome, in doubles -- asked
	// through the only question CSS has for a conversion,
	// `color-mix(in <space>, C 100%, C 0%)`.
	//
	// IT BOUNDS AND DOES NOT SETTLE, which is a decision (D446) and not
	// a concession. Chrome prints six significant digits out of binary
	// floating point; where the last place differs neither is wrong, and
	// the gate states an error rather than counting a match.
	{
		type row struct {
			From string     `json:"from"`
			In   []float64  `json:"in"`
			To   string     `json:"to"`
			Out  []*float64 `json:"out"`
		}
		var corpus struct {
			Rows []row `json:"rows"`
		}
		raw, err := os.ReadFile(os.Args[1] +
			"/test/color4/chromeconv.json")
		if err != nil {
			fmt.Println("  SKIP no chromeconv.json")
		} else if err := json.Unmarshal(raw, &corpus); err != nil {
			ok(false, "chromeconv.json does not parse")
		} else {
			tag := map[string]int32{"srgb": 0, "srgb-linear": 1,
				"display-p3": 2, "a98-rgb": 3, "prophoto-rgb": 4,
				"rec2020": 5, "xyz-d50": 6, "xyz-d65": 7,
				"display-p3-linear": 12, "lab": 8,
				"lch": 9, "oklab": 10, "oklch": 11}
			// INTO THIS MODULE'S UNITS. Lab and LCH are written by CSS
			// with white at a hundred and carried here with white at
			// one (D457), and a polar hue is written in degrees and
			// carried here as a fraction of a turn (D456).
			into := func(space string, i int, x float64) float64 {
				if space == "lab" || space == "lch" {
					if i < 2 || space == "lab" {
						return x / 100
					}
				}
				if (space == "lch" || space == "oklch") && i == 2 {
					return x / 360
				}
				return x
			}
			// SCORED PER SPACE, because two of the twelve diverge by
			// thirty times what the other ten do and for a reason
			// that is not the arithmetic's. a98-rgb has NO LINEAR
			// FOOT (D451) and ProPhoto's is short, so a component
			// near nothing is raised to a power whose slope there is
			// eighteen hundred: Chrome's matrices are out by about
			// 3e-5 -- its sRGB white does not quite map to the D65
			// white point -- and 3e-5 of linear light becomes 0.0087
			// of an encoded a98 component.
			//
			// AND WHERE THE TWO DIVERGE, THE EVIDENCE POINTS AT THE
			// BROWSER. White in Lab is `a = 0, b = 0` exactly here
			// and 0.0001881 there; sRGB blue in a98-rgb has exactly
			// no green here, because the two spaces share a blue
			// primary and their blue columns are therefore parallel,
			// and -0.0086929 there. Neither is a rounding. nome's
			// matrices are css-color-4's own rationals to the last
			// bit `bb cxtable` can hold.
			worst := map[string]float64{}
			where := map[string]string{}
			powerless, scored := 0, 0
			for _, r := range corpus.Rows {
				from, okf := tag[r.From]
				to, okt := tag[r.To]
				if !okf || !okt || len(r.In) != 3 || len(r.Out) != 3 {
					ok(false, "a row of chromeconv.json is malformed")
					break
				}
				var c [3]int32
				for i := 0; i < 3; i++ {
					c[i] = int32(math.Round(into(r.From, i, r.In[i]) *
						float64(one)))
				}
				for i := 0; i < 3; i++ {
					if r.Out[i] == nil {
						// THE HUE IS `none` AND THE CHROMA SAYS WHY.
						// css-color-4 makes a polar hue powerless
						// when there is no chroma, and `none` is not
						// a number a kin function can return -- so
						// the law is that the CHROMA is small there,
						// which is the same statement with a number
						// in it.
						powerless++
						ch := float64(convert.CvConvert(from, to, 1,
							c[0], c[1], c[2])) / float64(one)
						if math.Abs(ch) > 0.01 {
							ok(false, fmt.Sprintf("a powerless hue had"+
								" a chroma of %.6f", ch))
						}
						continue
					}
					g := float64(convert.CvConvert(from, to, int32(i),
						c[0], c[1], c[2])) / float64(one)
					w := into(r.To, i, *r.Out[i])
					d := math.Abs(g - w)
					if i == 2 && (r.To == "lch" || r.To == "oklch") {
						// A HUE WRAPS, so 0.999 and 0.001 are two
						// thousandths apart and not nine hundred and
						// ninety-eight.
						if d > 0.5 {
							d = 1 - d
						}
					}
					scored++
					// REC.2020 IS SCORED ON ITS OWN, because this
					// browser has not caught up with css-color-4:
					// §14 replaced the BT.2020 OETF with BT.1886's
					// pure 2.4 power and these rows were written
					// before it did. See `cv-rec2020-to-linear`.
					key := r.To
					if r.From == "rec2020" || r.To == "rec2020" {
						key = "<rec2020>"
					}
					if d > worst[key] {
						worst[key] = d
						where[key] = fmt.Sprintf("%s %v component %d:"+
							" %.7f against %.7f", r.From, r.In, i, g, w)
					}
				}
			}
			steep := map[string]bool{"a98-rgb": true,
				"prophoto-rgb": true}
			wideName, wide := "", 0.0
			narrowName, narrow := "", 0.0
			stale := worst["<rec2020>"]
			delete(worst, "<rec2020>")
			for name, d := range worst {
				if steep[name] {
					if d > wide {
						wide, wideName = d, name
					}
				} else if d > narrow {
					narrow, narrowName = d, name
				}
			}
			// THREE PARTS IN TEN THOUSAND for the ten spaces without a
			// near-zero amplifier, and ONE PART IN A HUNDRED for the
			// two with one. Both are stated rather than derived,
			// because what they measure is two implementations of the
			// same specification in different arithmetic, and the
			// distance between them is a fact about the pair.
			ok(narrow < 0.0003, fmt.Sprintf("a conversion is out by"+
				" %.9f at %s -- %s", narrow, narrowName,
				where[narrowName]))
			ok(wide < 0.01, fmt.Sprintf("a conversion is out by %.9f"+
				" at %s -- %s", wide, wideName, where[wideName]))
			// AND REC.2020 IS A QUARTER OUT, WHICH IS THE POINT.
			// css-color-4 §14 now says `sign · |c|^2.4` where it used
			// to say the BT.2020 OETF, and WPT agrees with it to the
			// last printed digit -- `color(from color(rec2020 0.25 0.5
			// 0.75) srgb r g b)` is `color(srgb -0.328686 0.491201
			// 0.76185)`, which is this curve and not that one. The
			// browser that wrote these rows answers the old curve.
			//
			// SO THE LAW IS THAT THEY STILL DISAGREE, and the day it
			// fails is the day this file should be regenerated: a
			// browser that has caught up is a browser worth asking
			// again.
			ok(stale > 0.02, fmt.Sprintf("the browser that wrote"+
				" chromeconv.json now agrees about Rec.2020 within"+
				" %.9f -- regenerate it with chromeconv.py", stale))
			// AND THE EVIDENCE, which is what makes the two numbers
			// above a bound rather than an excuse: the colours whose
			// answers are EXACT by construction are exact here.
			exact := convert.CvConvert(0, 8, 1, int32(one), int32(one),
				int32(one)) == 0 &&
				convert.CvConvert(0, 8, 2, int32(one), int32(one),
					int32(one)) == 0 &&
				convert.CvConvert(0, 3, 1, 0, 0, int32(one)) == 0 &&
				convert.CvConvert(0, 3, 0, 0, 0, int32(one)) == 0
			ok(exact, "white had a chroma, or sRGB blue had a green in"+
				" a98-rgb")
			for _, name := range []string{"srgb", "srgb-linear",
				"display-p3", "display-p3-linear", "a98-rgb",
				"prophoto-rgb", "rec2020", "xyz-d50", "xyz-d65", "lab",
				"lch", "oklab", "oklch"} {
				if verbose {
					fmt.Printf("    %-13s %.8f  %s\n", name,
						worst[name], where[name])
				}
			}
			fmt.Printf("  and Rec.2020 is %.5f out of that browser, which is"+
			" the BT.2020 curve css-color-4 replaced -- %s\n", stale,
			where["<rec2020>"])
		fmt.Printf("  against a browser: %d components of %d rows,"+
				" within %.8f of white for ten spaces (worst %s) and"+
				" %.8f for the two with a steep foot (worst %s);"+
				" %d hues powerless\n", scored, len(corpus.Rows),
				narrow, narrowName, wide, wideName, powerless)
		}
	}

	// ------------------------------------ and the parser's names for them
	//
	// `nome.cssvalues` carries its own tags for the `color()` spaces,
	// written for a parser and ordered for one; `nome.convert` carries
	// twelve, ordered for arithmetic. THE TWO ARE MAPPED BY NAME AND NOT
	// BY NUMBER, because a shared index between two modules with
	// different reasons for their order is a coincidence waiting to
	// break -- and this is the law that would notice it breaking.
	{
		byName := map[string]int32{"srgb": 0, "srgb-linear": 1,
			"display-p3": 2, "a98-rgb": 3, "prophoto-rgb": 4,
			"rec2020": 5, "xyz-d50": 6, "xyz-d65": 7,
			"display-p3-linear": 12,
			// `xyz` IS `xyz-d65` UNDER ANOTHER NAME, which
			// `nome.cssvalues` already maps at the parse so its table
			// never holds it twice -- so the arithmetic never sees the
			// alias and the law is that it resolves to the same tag.
			"xyz": 7,
		}
		missing, names := 0, []string{}
		for sp := int32(0); sp < cssvalues.CsCount(); sp++ {
			from, upto := cssvalues.CsAt(sp), cssvalues.CsAt(sp+1)
			word := make([]byte, 0, upto-from)
			for i := from; i < upto; i++ {
				word = append(word, byte(cssvalues.CsByte(i)))
			}
			names = append(names, string(word))
			if _, found := byName[string(word)]; !found {
				missing++
			}
		}
		ok(missing == 0, fmt.Sprintf("%d of the parser's space keywords"+
			" have no conversion: %v", missing, names))
		// AND THE ALIAS RESOLVES, which is the one row of that table
		// with two names and one meaning.
		ok(byName[names[cssvalues.CsXyz()]] ==
			byName[names[cssvalues.CsXyzD65()]],
			"the parser's `xyz` and `xyz-d65` do not convert alike")
		// AND SIX SPACES ARE THE DIFFERENCE, each with its own reason
		// for not being a `color()` keyword. `color()` takes the
		// predefined ones; Lab, LCH, OKLab and OKLCH have functions of
		// their own; and `hsl` and `hwb` are not colour spaces at all
		// in Color 4's sense -- they are ways of writing an sRGB
		// colour, and they are in the converter because css-color-5
		// lets either be an interpolation space. So the converter's
		// list is the parser's less the `xyz` alias plus those six,
		// and that arithmetic is the whole relationship between the
		// two lists. IT IS SCORED rather than assumed because it is
		// what caught `display-p3-linear` missing.
		ok(int(convert.CvSpCount())-(len(names)-1) == 6,
			fmt.Sprintf("the parser knows %d spaces and the converter"+
				" %d", len(names), convert.CvSpCount()))
		fmt.Printf("  the parser's %d `color()` keywords all convert,"+
			" and `xyz` resolves to `xyz-d65`\n", len(names))
	}

	for _, s := range shown {
		fmt.Println(s)
	}
	total := pass + fail
	fmt.Printf("  convert: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
