// Do CSS's math functions answer what they should?
//
// CSS Values 4 §10.4 and §10.5, vendored at test/mathfn/css-values-4.html.
//
// THE REFERENCE IS `math`, IN THE HARNESS. SPEC §7.1 allows that and says why:
// the harness is not the engine, so a float here costs nothing the identity
// gate cares about, and a bound that is measured against one is a contract
// rather than a hope. Every tolerance below is stated in the units the
// function answers in.
package main

import (
	"fmt"
	"math"
	"os"

	"nome/mathfn"
	"nome/port"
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

	// ----------------------------------------------- §10.4's trigonometry
	//
	// `sin(45deg), sin(.125turn), and sin(3.14159 / 4) all represent the
	// same value, approximately .707`. The argument arrives in RADIANS, so
	// the first thing to hold is the boundary between radians and the
	// 64ths of a degree `nome.trig` works in.
	{
		worst, at := 0.0, 0.0
		for r := -6.2; r <= 6.2; r += 0.017 {
			got := float64(mathfn.MtSin(int32(r*one))) / one
			if d := math.Abs(got - math.Sin(r)); d > worst {
				worst, at = d, r
			}
		}
		// A THOUSANDTH. The sine table is interpolated and the radian
		// boundary rounds to a 64th of a degree, which is a fifth of a
		// thousandth of a radian on its own.
		ok(worst < 0.001, fmt.Sprintf("sin() is out by %.5f at %.3f rad",
			worst, at))
		fmt.Printf("  sin within %.5f of one\n", worst)

		worst, at = 0, 0
		for r := -6.2; r <= 6.2; r += 0.017 {
			got := float64(mathfn.MtCos(int32(r*one))) / one
			if d := math.Abs(got - math.Cos(r)); d > worst {
				worst, at = d, r
			}
		}
		ok(worst < 0.001, fmt.Sprintf("cos() is out by %.5f at %.3f rad",
			worst, at))

		// AND THE SPECIFICATION'S OWN EXAMPLE, to the digits it gives:
		// `approximately .707`.
		quarterPi := math.Pi / 4 * one
		q := float64(mathfn.MtSin(int32(quarterPi))) / one
		ok(math.Abs(q-0.707) < 0.001,
			fmt.Sprintf("sin(pi/4) is %.4f and should be about .707", q))
	}

	// `tan() can return any number between -infinity and +infinity`, and
	// SPEC §7 has neither: a result that would be infinite SATURATES.
	{
		worst := 0.0
		for r := -1.5; r <= 1.5; r += 0.011 {
			got := float64(mathfn.MtTan(int32(r*one))) / one
			want := math.Tan(r)
			d := math.Abs(got-want) / math.Max(1, math.Abs(want))
			if d > worst {
				worst = d
			}
		}
		// HALF A PER CENT, AND THE ANGLE IS WHAT COSTS IT rather than
		// the tangent. `nome.trig` holds its own tangent to 0.00067 of
		// itself; the loss here is the boundary, because a radian
		// rounded to a 64th of a degree moves by up to 0.00027 rad, and
		// near 1.5 rad the tangent's slope is `1 + tan^2` -- about 186 --
		// so that quantisation alone is 0.0037 of a tangent of 13.6.
		// A tighter bound here would be a bound on the UNIT, not the
		// function.
		ok(worst < 0.005, fmt.Sprintf("tan() is out by %.5f of itself",
			worst))
		fmt.Printf("  tan within %.5f of itself, the angle's rounding"+
			" being most of it\n", worst)
		// A quarter turn has no tangent, and the answer is the top of the
		// type rather than a division.
		halfPi := math.Pi / 2 * one
		ok(mathfn.MtTan(int32(halfPi)) > 2000000000,
			"tan(pi/2) did not saturate")
	}

	// THE INVERSES ANSWER RADIANS, and `atan2` takes its arguments Y FIRST
	// -- the mathematical order, which is the REVERSE of `tg-atan2`'s.
	{
		worst := 0.0
		for v := -1.0; v <= 1.0; v += 0.0037 {
			got := float64(mathfn.MtAsin(int32(v*one))) / one
			if d := math.Abs(got - math.Asin(v)); d > worst {
				worst = d
			}
		}
		ok(worst < 0.004, fmt.Sprintf("asin() is out by %.5f rad", worst))
		fmt.Printf("  asin within %.5f rad\n", worst)

		worst = 0
		for v := -1.0; v <= 1.0; v += 0.0037 {
			got := float64(mathfn.MtAcos(int32(v*one))) / one
			if d := math.Abs(got - math.Acos(v)); d > worst {
				worst = d
			}
		}
		ok(worst < 0.004, fmt.Sprintf("acos() is out by %.5f rad", worst))

		worst = 0
		for v := -8.0; v <= 8.0; v += 0.031 {
			got := float64(mathfn.MtAtan(int32(v*one))) / one
			if d := math.Abs(got - math.Atan(v)); d > worst {
				worst = d
			}
		}
		ok(worst < 0.004, fmt.Sprintf("atan() is out by %.5f rad", worst))

		worst = 0
		bad := ""
		for y := -3.0; y <= 3.0; y += 0.23 {
			for x := -3.0; x <= 3.0; x += 0.29 {
				if x == 0 && y == 0 {
					continue
				}
				got := float64(mathfn.MtAtan2(int32(y*one),
					int32(x*one))) / one
				want := math.Atan2(y, x)
				// The branch cut is at pi, where the two sides are a
				// whole turn apart and both are right.
				d := math.Abs(got - want)
				if d > 6 {
					d = math.Abs(d - 2*math.Pi)
				}
				if d > worst {
					worst = d
				}
				if d > 0.005 && bad == "" {
					bad = fmt.Sprintf("atan2(%.2f, %.2f) is %.4f and"+
						" should be %.4f", y, x, got, want)
				}
			}
		}
		ok(bad == "", bad)
		// AND THE ARGUMENT ORDER IS Y THEN X. Getting it round the wrong
		// way is the obvious mistake, and it shows as a reflection about
		// the diagonal.
		ok(math.Abs(float64(mathfn.MtAtan2(int32(one), 0))/one-
			math.Pi/2) < 0.005,
			"atan2(1, 0) is not a quarter turn")
		ok(math.Abs(float64(mathfn.MtAtan2(0, int32(one)))/one) < 0.005,
			"atan2(0, 1) is not nothing")
	}

	// AND THE TWO DIRECTIONS AGREE. sin(asin(v)) is v, which is the one
	// law that ties the forward and inverse functions together without
	// reference to anything outside the module.
	{
		worst := 0.0
		for v := -0.999; v <= 0.999; v += 0.0041 {
			back := float64(mathfn.MtSin(mathfn.MtAsin(int32(v*one)))) / one
			if d := math.Abs(back - v); d > worst {
				worst = d
			}
		}
		ok(worst < 0.004, fmt.Sprintf("sin(asin(v)) left v by %.5f", worst))
		// And acos is a quarter turn less asin, exactly, by construction.
		wrong := 0
		for v := -0.99; v <= 0.99; v += 0.013 {
			a := mathfn.MtAsin(int32(v * one))
			c := mathfn.MtAcos(int32(v * one))
			if a+c != mathfn.MtAcos(0)+mathfn.MtAsin(0) {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("asin and acos did not sum to a"+
			" quarter turn %d times", wrong))
	}

	// OUTSIDE THE DOMAIN, THE NEAREST END. §10.9 makes `asin(2)` an
	// invalid declaration and SPEC §7 agrees -- but this module answers
	// arithmetic, so it gives the nearest end of the range and the
	// invalidity is decided where the value is parsed. NO SWEEP ABOVE
	// REACHES HERE, because a sine's argument is in [-1, 1] by
	// construction, so without this the clamp is never exercised at all.
	{
		wrong := 0
		half := mathfn.MtAsin(int32(one))
		for v := 1.0; v <= 40.0; v += 0.37 {
			if mathfn.MtAsin(int32(v*one)) != half {
				wrong++
			}
			if mathfn.MtAsin(int32(-v*one)) != -half {
				wrong++
			}
			// And acos is its complement there too, which is what keeps
			// the two agreeing at the edge as well as inside it.
			if mathfn.MtAcos(int32(v*one)) != mathfn.MtAcos(int32(one)) {
				wrong++
			}
			if mathfn.MtAcos(int32(-v*one)) != mathfn.MtAcos(int32(-one)) {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("an argument outside [-1, 1] was not"+
			" held at the end of the range %d times", wrong))
		// A quarter turn, to the tolerance the inverses are held to.
		ok(math.Abs(float64(half)/one-math.Pi/2) < 0.004,
			"asin(1) is not a quarter turn")
	}

	// ---------------------------------------------- §10.5's exponentials
	{
		worst := 0.0
		for v := 0.02; v <= 40.0; v += 0.031 {
			got := float64(mathfn.MtSqrt(int32(v*one))) / one
			if d := math.Abs(got - math.Sqrt(v)); d > worst {
				worst = d
			}
		}
		ok(worst < 0.001, fmt.Sprintf("sqrt() is out by %.5f", worst))

		// AND AS MANY ARGUMENTS AS IT IS GIVEN, in ONE root rather than
		// a fold. The two agree in arithmetic -- `hypot(a, b, c)` is
		// `hypot(hypot(a, b), c)` -- and NOT in fixed point, which is
		// the reason the list version exists: each intermediate root is
		// rounded to the unit and the next squaring magnifies what the
		// rounding lost.
		{
			vs := port.NewCells()
			worst, worstFold := 0.0, 0.0
			for k := 0; k < 40; k++ {
				port.CellsDrop(vs, 0)
				sum, fold := 0.0, 0.0
				for j := 0; j <= k%6+1; j++ {
					v := float64((k*37+j*101)%900 + 3)
					port.CellsPush(vs, int32(v*one))
					sum += v * v
					// The fold a caller would have written.
					if j == 0 {
						fold = v
					} else {
						fold = float64(mathfn.MtHypot2(int32(fold*one),
							int32(v*one))) / one
					}
				}
				got := float64(mathfn.MtHypot(vs)) / one
				want := math.Sqrt(sum)
				if d := math.Abs(got - want); d > worst {
					worst = d
				}
				if d := math.Abs(fold - want); d > worstFold {
					worstFold = d
				}
			}
			ok(worst < 0.001, fmt.Sprintf("hypot() over a list is out by"+
				" %.5f", worst))
			// THE FOLD IS MEASURABLY WORSE, which is the whole claim. If
			// it were not, the list version would be a needless second
			// way to ask the same question.
			ok(worstFold > worst, fmt.Sprintf("the fold was no worse than"+
				" the single root: %.5f against %.5f", worstFold, worst))
			fmt.Printf("  hypot over a list within %.5f, the fold it"+
				" replaces within %.5f\n", worst, worstFold)
			// An empty list is nothing, and one argument is itself.
			port.CellsDrop(vs, 0)
			// AND THE ACCUMULATOR IS THE SAME ARITHMETIC, which is why
			// `mt-hypot` is written in terms of it. `eval-math` holds
			// its arguments on a stack of sort-and-value pairs and has
			// no arena to unpack them into, so it accumulates instead
			// -- and a second way to ask one question is worth having
			// only when it is the SAME question.
			apart := 0
			for _, list := range [][]int32{{3 * int32(one), 4 * int32(one)},
				{int32(one), 2 * int32(one), 2 * int32(one)},
				{5 * int32(one)}, {},
				{int32(one), 2 * int32(one), 2 * int32(one),
					4 * int32(one)},
				{-3 * int32(one), 4 * int32(one)},
				{2147483647, 2147483647}} {
				acc := int64(0)
				port.CellsDrop(vs, 0)
				for _, v := range list {
					port.CellsPush(vs, v)
					acc = mathfn.MtHypotAdd(acc, v)
				}
				if mathfn.MtHypotRoot(acc) != mathfn.MtHypot(vs) {
					apart++
				}
			}
			ok(apart == 0, fmt.Sprintf("the accumulator and the list"+
				" disagree about hypot() %d times", apart))
			// AND THE SUM SATURATES RATHER THAN WRAPPING, which two
			// values at the top of an i32 reach: each squares to 4.6e18
			// and an i64 stops at 9.2e18.
			ok(mathfn.MtHypotRoot(mathfn.MtHypotAdd(
				mathfn.MtHypotAdd(0, 2147483647), 2147483647)) ==
				2147483647,
				"hypot() of two saturated magnitudes wrapped")
			port.CellsDrop(vs, 0)
			ok(mathfn.MtHypot(vs) == 0, "hypot() of nothing was not nothing")
			port.CellsPush(vs, int32(7.5*one))
			ok(mathfn.MtHypot(vs) == int32(7.5*one),
				"hypot() of one argument was not that argument")
			// And it agrees with the pair version on two.
			port.CellsDrop(vs, 0)
			port.CellsPush(vs, 30*64)
			port.CellsPush(vs, 40*64)
			ok(mathfn.MtHypot(vs) == mathfn.MtHypot2(30*64, 40*64),
				"hypot() of two disagreed with the pair version")
		}

		// `hypot(30px, 40px) ... resolves to 50px`, the specification's
		// own example, exactly.
		ok(mathfn.MtHypot2(30*64, 40*64) == 50*64,
			fmt.Sprintf("hypot(30, 40) is %d and should be %d",
				mathfn.MtHypot2(30*64, 40*64), 50*64))
		worst = 0
		for a := 1.0; a <= 60.0; a += 1.7 {
			for b := 1.0; b <= 60.0; b += 2.3 {
				got := float64(mathfn.MtHypot2(int32(a*one), int32(b*one))) / one
				if d := math.Abs(got - math.Hypot(a, b)); d > worst {
					worst = d
				}
			}
		}
		ok(worst < 0.001, fmt.Sprintf("hypot() is out by %.5f", worst))
	}

	{
		worst, at := 0.0, 0.0
		for v := 0.02; v <= 12.0; v += 0.013 {
			got := float64(mathfn.MtLog(int32(v*one))) / one
			if d := math.Abs(got - math.Log(v)); d > worst {
				worst, at = d, v
			}
		}
		ok(worst < 0.001, fmt.Sprintf("log() is out by %.5f at %.3f",
			worst, at))
		fmt.Printf("  log within %.5f, worst at %.3f\n", worst, at)

		// `log(A, B)` is the logarithm of A with base B, and the change
		// of base has to agree with the natural one at e.
		worst = 0
		for v := 0.05; v <= 20.0; v += 0.07 {
			for _, b := range []float64{2, 10, 3.7} {
				got := float64(mathfn.MtLogBase(int32(v*one),
					int32(b*one))) / one
				want := math.Log(v) / math.Log(b)
				if d := math.Abs(got - want); d > worst {
					worst = d
				}
			}
		}
		ok(worst < 0.004, fmt.Sprintf("log(A, B) is out by %.5f", worst))
	}

	{
		worst, at := 0.0, 0.0
		for v := -8.0; v <= 8.0; v += 0.019 {
			got := float64(mathfn.MtExp(int32(v*one))) / one
			want := math.Exp(v)
			d := math.Abs(got-want) / math.Max(1, want)
			if d > worst {
				worst, at = d, v
			}
		}
		// RELATIVE, because e to the eighth is nearly three thousand and
		// a thousandth of THAT is not the same question as a thousandth
		// of one.
		ok(worst < 0.002, fmt.Sprintf("exp() is out by %.5f of itself at"+
			" %.2f", worst, at))
		fmt.Printf("  exp within %.5f of itself\n", worst)
		// AND IT SATURATES RATHER THAN WRAPPING, per SPEC §7.
		ok(mathfn.MtExp(int32(30*one)) > 2000000000,
			"a very large exp() did not saturate")
		// exp(0) is one and log(1) is nothing, exactly.
		ok(mathfn.MtExp(0) == 65536, "exp(0) is not one")
		ok(mathfn.MtLog(65536) == 0, "log(1) is not nothing")
	}

	// AND log AND exp UNDO EACH OTHER, which is the law that holds the two
	// constants -- log2(e) used twice, once each way -- in step.
	{
		worst := 0.0
		for v := 0.05; v <= 15.0; v += 0.019 {
			back := float64(mathfn.MtExp(mathfn.MtLog(int32(v*one)))) / one
			d := math.Abs(back-v) / math.Max(1, v)
			if d > worst {
				worst = d
			}
		}
		ok(worst < 0.003, fmt.Sprintf("exp(log(v)) left v by %.5f of"+
			" itself", worst))
	}

	// §10.5's `pow(A, B)`, INCLUDING A BASE ABOVE ONE, which `po-pow` does
	// not take and this answers by reciprocal.
	{
		worst := 0.0
		bad := ""
		for b := 0.1; b <= 8.0; b += 0.07 {
			for e := 0.1; e <= 4.0; e += 0.11 {
				got := float64(mathfn.MtPow(int32(b*one), int32(e*one))) / one
				want := math.Pow(b, e)
				d := math.Abs(got-want) / math.Max(1, want)
				if d > worst {
					worst = d
				}
				if d > 0.004 && bad == "" {
					bad = fmt.Sprintf("pow(%.2f, %.2f) is %.4f and should"+
						" be %.4f", b, e, got, want)
				}
			}
		}
		ok(bad == "", bad)
		fmt.Printf("  pow within %.5f of itself\n", worst)
		// `sqrt(X) and pow(X, .5) are basically equivalent`, which the
		// specification says outright -- so they are required to agree.
		apart := 0
		for v := 0.05; v <= 30.0; v += 0.23 {
			a := mathfn.MtSqrt(int32(v * one))
			b := mathfn.MtPow(int32(v*one), 32768)
			d := a - b
			if d < 0 {
				d = -d
			}
			// A THOUSANDTH of one: they are two routes to one number and
			// neither is exact.
			if d > 66 {
				apart++
			}
		}
		ok(apart == 0, fmt.Sprintf("sqrt(X) and pow(X, .5) disagreed %d"+
			" times", apart))
		// pow(X, 0) is one and pow(X, 1) is X.
		wrong := 0
		for v := 0.05; v <= 8.0; v += 0.13 {
			if mathfn.MtPow(int32(v*one), 0) != 65536 {
				wrong++
			}
			// RELATIVE, because a base above one goes out through a
			// logarithm and back through an exponential, and each of
			// those has its own error: a thousandth of EIGHT is not the
			// same question as a thousandth of one.
			got := float64(mathfn.MtPow(int32(v*one), 65536)) / one
			if math.Abs(got-v)/math.Max(1, v) > 0.001 {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("a power of nothing or one was wrong"+
			" %d times", wrong))
	}

	// AND THE TWO UNITS MEET. A radian turned into 64ths of a degree and
	// back is the radian it was -- the boundary this module exists to
	// state, held as a round trip.
	{
		worst := 0.0
		for r := -6.0; r <= 6.0; r += 0.013 {
			back := float64(mathfn.MtToRadians(
				mathfn.MtFromRadians(int32(r*one)))) / one
			if d := math.Abs(back - r); d > worst {
				worst = d
			}
		}
		// A 64TH OF A DEGREE IS 0.00027 RADIANS, and a round trip
		// rounds twice -- so the bound is two of them and not one. This
		// is the resolution of the angle unit itself, and every
		// trigonometric result above inherits it.
		// AND THE BOUND IS WHAT WAS MEASURED, not a round number above
		// it. Two roundings of half a 64th of a degree is 0.00027; a
		// conversion that TRUNCATED instead would lose a whole one at
		// each end and land at 0.00055, which is why the slack here is
		// thirteen per cent and not fifty.
		ok(worst < 0.0005, fmt.Sprintf("a radian did not survive the trip"+
			" to degrees and back, out by %.6f", worst))
		fmt.Printf("  a radian survives the trip to 64ths of a degree"+
			" and back within %.6f\n", worst)
		// And the constants are what they claim. The radian boundary is
		// a RATIO and not a rounded integer: 64 degrees-worth over a
		// radian is 11520/pi, and over `mt-one` both halves carry 2^16
		// and reduce to these two. It used to be the integer 3667 --
		// 3666.93 rounded -- and the error was proportional to the
		// angle, which is why fifty radians drifted three and a half
		// 64ths of a degree.
		ok(mathfn.MtRadNum() == 17578125 && mathfn.MtRadDen() == 314159265 &&
			mathfn.MtLog2e() == 94548 &&
			mathfn.MtOne() == 65536, "a constant is not what it says")
		// 11520/pi to eight digits, against the ratio as it is carried.
		ratio := float64(mathfn.MtRadDen()) / float64(mathfn.MtRadNum())
		want := 65536.0 * math.Pi / 11520.0
		ok(math.Abs(ratio-want)/want < 1e-8,
			fmt.Sprintf("the radian ratio is %.9f where 65536*pi/11520 is %.9f",
				ratio, want))
		// AND THE TRIP IS THE IDENTITY OVER A WHOLE TURN, exhaustively:
		// every one of the 46081 angles from minus a turn to plus a
		// turn, to radians and back, is itself. That is why
		// `nome.cssvalues` may take the turn's residue BEFORE narrowing
		// -- the magnitude is what the round trip could not carry, not
		// the rounding -- and it is why sending an angle straight to
		// `mt-sin-at` is a simplification rather than a second fix. A
		// property proved over its whole domain says more than a
		// mutation could, which is the same bargain `bb breaks` makes.
		turn := int32(360 * 64)
		moved, worstTrip := 0, int32(0)
		for a := -turn; a <= turn; a++ {
			back := mathfn.MtFromRadians(mathfn.MtToRadians(a))
			if d := back - a; d != 0 {
				moved++
				if d < 0 {
					d = -d
				}
				if d > worstTrip {
					worstTrip = d
				}
			}
		}
		ok(moved == 0, fmt.Sprintf("%d of %d angles in a turn did not survive"+
			" the trip to radians and back, the worst by %d 64ths",
			moved, 2*turn+1, worstTrip))
		fmt.Printf("  radians and back is the identity for all %d angles"+
			" in a turn, which is why the residue may be taken first\n",
			2*turn+1)
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  mathfn: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
