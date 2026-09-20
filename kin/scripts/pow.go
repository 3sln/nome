// Do a logarithm and a power made of integers hold their own laws?
//
// `nome.pow` has no corpus and wants none: the oracle is `math` in this
// harness, and the question is not what one answer is but how far ANY of
// them can drift. So every check here is a sweep with a worst case
// printed, and the tolerances are stated in units of 65536 -- the scale
// the module works at, where one unit is a fifteen-thousandth of one.
package main

import (
	"fmt"
	"math"
	"os"

	"nome/pow"
)

const one = 65536.0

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

	// ------------------------------------- against floating point itself
	{
		worst, at := 0.0, int32(0)
		for v := int32(1); v < 65536; v += 7 {
			got := float64(pow.PwLog2(v)) / one
			want := math.Log2(float64(v) / one)
			if d := math.Abs(got - want); d > worst {
				worst, at = d, v
			}
		}
		// A SIXTEENTH OF A UNIT. The fraction comes out sixteen bits at a
		// time, so the last bit is the only place left to be wrong.
		ok(worst < 4/one, fmt.Sprintf("a logarithm is out by %.6f of one"+
			" at %d", worst, at))
		fmt.Printf("  the logarithm is within %.6f of one, worst at %d\n",
			worst, at)
	}
	{
		worst, at := 0.0, int32(0)
		bias, n := 0.0, 0
		for e := int32(-1310720); e <= 0; e += 11 {
			got := float64(pow.PwExp2(e)) / one
			want := math.Exp2(float64(e) / one)
			if d := math.Abs(got - want); d > worst {
				worst, at = d, e
			}
			bias += got - want
			n++
		}
		bias /= float64(n)
		// A TENTH OF A THOUSANDTH, which is the roots of two compounding:
		// sixteen multiplications each rounded to the unit.
		ok(worst < 20/one, fmt.Sprintf("an exponential is out by %.6f of"+
			" one at %d", worst, at))
		// AND IT IS NOT SYSTEMATICALLY LOW. Every step of the root chain
		// is a division, and a division that truncates loses half a unit
		// EVERY TIME rather than half the time -- which no tolerance on a
		// single answer can see, because the tolerance is already wider
		// than the whole of the bias. So the bias is what is measured.
		ok(math.Abs(bias) < 1.5/one, fmt.Sprintf("the exponential leans"+
			" %.7f of one to one side", bias))
		fmt.Printf("  the exponential is within %.6f of one, worst at %d,"+
			" leaning %.7f\n", worst, at, bias)
	}
	{
		worst := 0.0
		var wb, we int32
		for b := int32(64); b < 65536; b += 251 {
			for e := int32(0); e <= 393216; e += 1013 {
				got := float64(pow.PwPow(b, e)) / one
				want := math.Pow(float64(b)/one, float64(e)/one)
				if d := math.Abs(got - want); d > worst {
					worst, wb, we = d, b, e
				}
			}
		}
		ok(worst < 24/one, fmt.Sprintf("a power is out by %.6f of one at"+
			" %d^%d", worst, wb, we))
		fmt.Printf("  the power is within %.6f of one, worst at %d^%d\n",
			worst, wb, we)
	}

	// ------------------------------------------------- and its own laws
	//
	// The places a logarithm is a whole number, which the bit loop has to
	// arrive at exactly and not one short.
	{
		exact := pow.PwLog2(65536) == 0 && pow.PwLog2(32768) == -65536 &&
			pow.PwLog2(16384) == -131072 && pow.PwLog2(8192) == -196608 &&
			pow.PwLog2(1) == -1048576
		ok(exact, "a logarithm of a power of two was not a whole number")
		// AND ZERO HAS NONE. The answer is the floor of the scale, so
		// that a caller dividing by it gets nothing rather than a
		// division by zero.
		ok(pow.PwLog2(0) < -2000000000 && pow.PwLog2(-5) == pow.PwLog2(0),
			"the logarithm of nothing was a number")
	}
	{
		exact := pow.PwExp2(0) == 65536 && pow.PwExp2(-65536) == 32768 &&
			pow.PwExp2(-131072) == 16384 && pow.PwExp2(-262144) == 4096
		ok(exact, "an exponential of a whole number was not a power of two")
		// A POSITIVE ARGUMENT IS PAST WHAT A FRACTION HOLDS, and the
		// answer given is one: every caller here is asking for a
		// weighting that a colour will be scaled by.
		ok(pow.PwExp2(1) == 65536 && pow.PwExp2(999999) == 65536,
			"an exponential above one was not held at one")
		// AND FAR ENOUGH DOWN IS NOTHING rather than a shift that wraps.
		// The whole halvings are `2^down` as a plain integer, so past
		// thirty-one doublings there is no i32 left to hold one -- and
		// the answer is nothing long before that, so the only thing an
		// unguarded shift can produce is a wrong answer. THE SWEEP RUNS
		// TO THE BOTTOM OF THE TYPE because `pw-exp2` is public and a
		// logarithm scaled by an exponent reaches there.
		deep := 0
		for e := int32(-2147483647); e < -1310720; e /= 3 {
			if pow.PwExp2(e) != 0 {
				deep++
			}
		}
		ok(pow.PwExp2(-1400000) == 0 && deep == 0,
			fmt.Sprintf("a very small exponential was not nothing, %d"+
				" times", deep))
	}
	{
		// The two are inverse where both are defined.
		back, rising, falling := 0, 0, 0
		last := int32(-2147483647)
		for v := int32(16); v < 65536; v += 97 {
			got := pow.PwExp2(pow.PwLog2(v))
			d := got - v
			if d < 0 {
				d = -d
			}
			// A HUNDREDTH OF A PER CENT, twice rounded.
			if d > 24 {
				back++
			}
			if pow.PwLog2(v) < last {
				rising++
			}
			last = pow.PwLog2(v)
		}
		// And an exponential only rises as its argument does.
		last = 0
		for e := int32(-655360); e <= 0; e += 71 {
			v := pow.PwExp2(e)
			if v < last {
				falling++
			}
			last = v
		}
		ok(back == 0, fmt.Sprintf("a logarithm did not come back through"+
			" an exponential %d times", back))
		ok(rising == 0, fmt.Sprintf("the logarithm went backwards %d"+
			" times", rising))
		ok(falling == 0, fmt.Sprintf("the exponential went backwards"+
			" %d times", falling))
	}
	{
		// A power of one is the base, a power of nothing is one, and the
		// ends are the ends.
		self, unit, ends := 0, 0, 0
		for b := int32(32); b < 65536; b += 331 {
			d := pow.PwPow(b, 65536) - b
			if d < 0 {
				d = -d
			}
			if d > 24 {
				self++
			}
			if pow.PwPow(b, 0) != 65536 {
				unit++
			}
		}
		if pow.PwPow(0, 32768) != 0 || pow.PwPow(65536, 32768) != 65536 {
			ends++
		}
		ok(self == 0, fmt.Sprintf("a base to the power of one was not"+
			" itself %d times", self))
		ok(unit == 0, fmt.Sprintf("a base to the power of nothing was not"+
			" one %d times", unit))
		ok(ends == 0, "nothing or one raised to a power moved")
		// AND A POWER FALLS AS ITS EXPONENT RISES, for a base under one.
		wrong := 0
		for b := int32(1024); b < 65536; b += 4099 {
			last := int32(65537)
			for e := int32(0); e <= 393216; e += 997 {
				v := pow.PwPow(b, e)
				if v > last {
					wrong++
				}
				last = v
			}
		}
		ok(wrong == 0, fmt.Sprintf("a power rose with its exponent %d"+
			" times", wrong))
	}
	{
		// The root, against squaring it back.
		worst := 0.0
		for v := int32(1); v < 65536; v += 13 {
			got := float64(pow.PwSqrt(v)) / one
			want := math.Sqrt(float64(v) / one)
			if d := math.Abs(got - want); d > worst {
				worst = d
			}
		}
		ok(worst < 2/one, fmt.Sprintf("a square root is out by %.6f of"+
			" one", worst))
		// AND A ROUNDED PRODUCT IS SYMMETRIC, which is the only thing
		// `pw-mul` promises beyond not overflowing.
		swap, big := 0, 0
		for a := int32(0); a <= 65536; a += 761 {
			for b := int32(0); b <= 65536; b += 1279 {
				if pow.PwMul(a, b) != pow.PwMul(b, a) {
					swap++
				}
				if pow.PwMul(a, b) > 65536 {
					big++
				}
			}
		}
		ok(swap == 0, fmt.Sprintf("a product depended on its order %d"+
			" times", swap))
		ok(big == 0, fmt.Sprintf("a product of two fractions left one %d"+
			" times", big))
		ok(pow.PwOne() == 65536, "one was not one")
	}

	for _, s := range shown {
		fmt.Println(s)
	}
	total := pass + fail
	fmt.Printf("  pow: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
