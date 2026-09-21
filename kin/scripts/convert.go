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
	"fmt"
	"math"
	"math/big"
	"os"

	"nome/convert"
)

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

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func main() {
	verbose := len(os.Args) > 2 && os.Args[2] == "-v"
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
