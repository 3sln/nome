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
