// Are the colour conversion matrices what a matrix has to be?
//
// `nome.cxtable` is generated from chromaticities by
// `kin/scripts/cxtable.py`, and `kin/scripts/tables` proves the committed
// file is what that script writes. THAT LEAVES THE QUESTION THE DIFF
// CANNOT ASK: whether what the script writes is a set of matrices or a
// set of numbers. A generator with a transposed index, a white point
// applied to the wrong space or an inverse taken of the wrong matrix
// would produce a file that regenerates to itself forever.
//
// So the laws here are the ones a matrix cannot fake, and one of them is
// INDEPENDENT DATA: the middle row of every linear-to-XYZ matrix is that
// space's luminance coefficients, which its standard prints without ever
// mentioning a matrix. BT.709 says 0.2126 0.7152 0.0722 and nothing in
// this repository derived that.
package main

import (
	"fmt"
	"os"

	"nome/cxtable"
	"nome/pow"
)

const one = int64(1) << 28

// Half away from zero, SPEC §7.1 rule 4, which is what the generator
// rounded with and so what a product of two entries has to round with.
func rnd(p int64) int64 {
	const h = int64(1) << 27
	if p < 0 {
		return (p - h) / one
	}
	return (p + h) / one
}

func mat(m int32) [9]int64 {
	var out [9]int64
	for i := 0; i < 9; i++ {
		out[i] = int64(cxtable.CxM[9*int(m)+i])
	}
	return out
}

func mul(a, b [9]int64) [9]int64 {
	var out [9]int64
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			var s int64
			for k := 0; k < 3; k++ {
				s += a[3*i+k] * b[3*k+j]
			}
			out[3*i+j] = rnd(s)
		}
	}
	return out
}

func apply(m [9]int64, v [3]int64) [3]int64 {
	var out [3]int64
	for i := 0; i < 3; i++ {
		out[i] = rnd(m[3*i]*v[0] + m[3*i+1]*v[1] + m[3*i+2]*v[2])
	}
	return out
}

func white(w int32) [3]int64 {
	var out [3]int64
	for i := 0; i < 3; i++ {
		out[i] = int64(cxtable.CxW[3*int(w)+i])
	}
	return out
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

	ok(int64(cxtable.CxOne()) == one, "the scale is not 2^28")

	// ------------------------------------------- a forward and an inverse
	//
	// Every pair here was derived by inverting the other, so the product
	// is the identity up to the one rounding the generator made and the
	// one this multiply makes -- two units of 2^28 at the very worst, and
	// the measurement is printed rather than assumed.
	pairs := []struct {
		name string
		a, b int32
	}{
		{"srgb", cxtable.CxSrgbToXyz(), cxtable.CxXyzToSrgb()},
		{"display-p3", cxtable.CxDisplayP3ToXyz(),
			cxtable.CxXyzToDisplayP3()},
		{"a98-rgb", cxtable.CxA98RgbToXyz(), cxtable.CxXyzToA98Rgb()},
		{"prophoto-rgb", cxtable.CxProphotoRgbToXyz(),
			cxtable.CxXyzToProphotoRgb()},
		{"rec2020", cxtable.CxRec2020ToXyz(), cxtable.CxXyzToRec2020()},
		{"bradford", cxtable.CxD65ToD50(), cxtable.CxD50ToD65()},
		{"oklab lms", cxtable.CxXyzToLms(), cxtable.CxLmsToXyz()},
		{"oklab", cxtable.CxLmsToOklab(), cxtable.CxOklabToLms()},
	}
	worst, at := int64(0), ""
	for _, p := range pairs {
		for _, m := range [][9]int64{mul(mat(p.a), mat(p.b)),
			mul(mat(p.b), mat(p.a))} {
			for i := 0; i < 3; i++ {
				for j := 0; j < 3; j++ {
					want := int64(0)
					if i == j {
						want = one
					}
					if d := abs(m[3*i+j] - want); d > worst {
						worst, at = d, p.name
					}
				}
			}
		}
	}
	// TWENTY-FIVE UNITS OF 2^28, which is a tenth of a part in a million
	// and is NOT the rounding of this multiply: OKLab's two matrices are
	// published to ten decimal places and fitted rather than derived, so
	// their exact inverse is not quite their inverse. See the law below.
	ok(worst < 25, fmt.Sprintf("an inverse was out by %d units at %s",
		worst, at))
	fmt.Printf("  a matrix and its inverse are within %d units of 2^28,"+
		" worst at %s\n", worst, at)

	// -------------------------------------------- white goes to white
	//
	// The last step of the derivation scales each primary so that a full
	// signal on all three lands exactly on the space's white point. It is
	// the step a generator gets wrong by adapting to the wrong illuminant,
	// and no round trip would notice, because a wrong white is wrong in
	// both directions equally.
	spaces := []struct {
		name string
		m    int32
		w    int32
		yr   [3]float64
		luma string
	}{
		{"srgb", cxtable.CxSrgbToXyz(), cxtable.CxWhiteD65(),
			[3]float64{0.2126, 0.7152, 0.0722}, "BT.709"},
		{"display-p3", cxtable.CxDisplayP3ToXyz(), cxtable.CxWhiteD65(),
			[3]float64{0.2290, 0.6917, 0.0793}, "P3-D65"},
		{"a98-rgb", cxtable.CxA98RgbToXyz(), cxtable.CxWhiteD65(),
			[3]float64{0.2974, 0.6273, 0.0753}, "Adobe RGB 1998"},
		{"prophoto-rgb", cxtable.CxProphotoRgbToXyz(),
			cxtable.CxWhiteD50(),
			[3]float64{0.2880, 0.7119, 0.0001}, "ROMM RGB"},
		{"rec2020", cxtable.CxRec2020ToXyz(), cxtable.CxWhiteD65(),
			[3]float64{0.2627, 0.6780, 0.0593}, "BT.2020"},
	}
	wworst, wat := int64(0), ""
	for _, s := range spaces {
		got := apply(mat(s.m), [3]int64{one, one, one})
		w := white(s.w)
		for i := 0; i < 3; i++ {
			if d := abs(got[i] - w[i]); d > wworst {
				wworst, wat = d, s.name
			}
		}
	}
	ok(wworst < 4, fmt.Sprintf("a full signal missed its white point by"+
		" %d units at %s", wworst, wat))
	fmt.Printf("  a full signal lands on its own white point within %d"+
		" units, worst at %s\n", wworst, wat)

	// ------------------------------------------------ independent data
	//
	// THE MIDDLE ROW IS THE LUMINANCE, and every one of these spaces has
	// its luminance coefficients published in a standard that says
	// nothing about a matrix. This is the only line in the file whose
	// right answer did not come from this repository, and it is the line
	// a transposed index cannot survive: the Y row of a transposed matrix
	// is a column of X, Y and Z contributions and looks nothing like it.
	lworst, lat := 0.0, ""
	for _, s := range spaces {
		m := mat(s.m)
		for j := 0; j < 3; j++ {
			got := float64(m[3+j]) / float64(one)
			if d := got - s.yr[j]; d > lworst || -d > lworst {
				if d < 0 {
					d = -d
				}
				lworst, lat = d, s.name+" ("+s.luma+")"
			}
		}
	}
	// FOUR DECIMALS AND NOT MORE, and the reason is worth stating.
	// BT.709 and BT.2020 print their coefficients NORMATIVELY at four
	// places -- those three numbers are the standard, not a rounding of
	// something longer. The other three spaces are quoted at four places
	// from a matrix that was itself derived, so four places is all this
	// law can honestly claim of them, and the derivation here agrees with
	// all five to better than a part in ten thousand. THAT IS NOT A
	// PRECISION CHECK AND IS NOT MEANT TO BE: the round trip above
	// measures precision. This one checks SHAPE, and a transposed index
	// or a white point from the wrong illuminant moves a luminance row by
	// tenths rather than by ten-thousandths.
	ok(lworst < 0.0002, fmt.Sprintf("a luminance row is out by %.7f"+
		" at %s", lworst, lat))
	fmt.Printf("  every luminance row matches its standard within"+
		" %.7f, worst at %s\n", lworst, lat)

	// --------------------------------------------- the white points
	//
	// css-color-4 §14.1 prints both, and they are the second thing here
	// that the generator did not decide.
	{
		d50, d65 := white(cxtable.CxWhiteD50()), white(cxtable.CxWhiteD65())
		pub := func(v float64) int64 {
			return int64(v*float64(one) + 0.5)
		}
		bad := abs(d50[0]-pub(0.9642956764295677)) > 2 ||
			d50[1] != one ||
			abs(d50[2]-pub(0.8251046025104602)) > 2 ||
			abs(d65[0]-pub(0.9504559270516716)) > 2 ||
			d65[1] != one ||
			abs(d65[2]-pub(1.0890577507598784)) > 2
		ok(!bad, "a white point is not the triple css-color-4 prints")
		// AND BRADFORD CARRIES ONE TO THE OTHER, which is the only thing
		// an adaptation matrix is for.
		g := apply(mat(cxtable.CxD65ToD50()), d65)
		h := apply(mat(cxtable.CxD50ToD65()), d50)
		bworst := int64(0)
		for i := 0; i < 3; i++ {
			if d := abs(g[i] - d50[i]); d > bworst {
				bworst = d
			}
			if d := abs(h[i] - d65[i]); d > bworst {
				bworst = d
			}
		}
		ok(bworst < 4, fmt.Sprintf("Bradford missed a white point by %d"+
			" units", bworst))
		fmt.Printf("  Bradford carries each white point to the other"+
			" within %d units\n", bworst)
	}

	// ------------------------------------------- and OKLab's own white
	//
	// White in XYZ D65, through the cone response, through the cube root,
	// through the second matrix, is L = 1 and a = b = 0. THIS IS THE ONE
	// LAW HERE THAT USES ARITHMETIC RATHER THAN A TABLE -- `po-cbrt` --
	// and it is taken at the cube root's own scale of 65536 and not at
	// 2^28, which is why its tolerance is the coarser of the two.
	{
		w := white(cxtable.CxWhiteD65())
		lms := apply(mat(cxtable.CxXyzToLms()), w)
		var root [3]int64
		for i := 0; i < 3; i++ {
			// 2^28 down to 65536 is a shift of twelve, exact.
			root[i] = int64(pow.PoCbrt(int32(lms[i]>>12))) << 12
		}
		lab := apply(mat(cxtable.CxLmsToOklab()), root)
		// A PART IN THREE THOUSAND. The cube root resolves to one part
		// in 65536 and the second matrix has a row summing to nearly
		// four and a half in absolute value, so three roots each half a
		// unit out reach about a part in ten thousand before anything
		// here is wrong.
		tol := one / 3000
		ok(abs(lab[0]-one) < tol && abs(lab[1]) < tol &&
			abs(lab[2]) < tol,
			fmt.Sprintf("OKLab's white is %d %d %d and not %d 0 0",
				lab[0], lab[1], lab[2], one))
		fmt.Printf("  OKLab's white is L %d, a %d, b %d against a scale"+
			" of %d\n", lab[0], lab[1], lab[2], one)
		// AND THE PUBLISHED CONSTANTS DO NOT SUM TO ONE. Ottosson's
		// second matrix is printed to ten decimal places, and its first
		// row sums to 0.9999999935 rather than to one -- so white's L is
		// short by about seven parts in a thousand million BEFORE any
		// rounding here. It is recorded rather than corrected: the
		// constants are the specification's, and a generator that
		// improved them would be answering a question css-color-4 has
		// already answered.
		m := mat(cxtable.CxLmsToOklab())
		sum := m[0] + m[1] + m[2]
		ok(sum != one && one-sum < 4 && one-sum > 0,
			fmt.Sprintf("OKLab's first row sums to %d, not %d-ish",
				sum, one))
	}

	// --------------------------------------------- and it all fits
	{
		big, biggest := 0, int64(0)
		for _, e := range cxtable.CxM {
			{
				v := abs(int64(e))
				if v > biggest {
					biggest = v
				}
				if v > 2147483647 {
					big++
				}
			}
		}
		ok(big == 0, fmt.Sprintf("%d entries do not fit an i32", big))
		// THREE BITS OF HEADROOM, which is the claim the file's header
		// makes about the scale and is the thing that would stop being
		// true if a space with wider primaries were added.
		ok(biggest < 4*one, fmt.Sprintf("the largest entry is %d, past"+
			" four times the scale", biggest))
		fmt.Printf("  %d matrices and %d white points, largest entry"+
			" %.4f of one\n", len(cxtable.CxM)/9, len(cxtable.CxW)/3,
			float64(biggest)/float64(one))
	}

	for _, s := range shown {
		fmt.Println(s)
	}
	total := pass + fail
	fmt.Printf("  cxtable: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
