// Does a filter do to a colour what a browser does?
//
// filter-effects-1 §13.1, vendored at test/clip/filter-effects-1.html. The
// corpus is `test/filter/colours.txt`, written OFFLINE by
// kin/scripts/filtercorpus.py out of Chrome's printed page -- SPEC §9.3
// keeps Chromium out of the runtime, so the file is committed and this never
// looks for a browser.
//
// A FILTER MAKES CHROME RASTERISE, so a solid box becomes a solid bitmap and
// one pixel of it is the filtered colour exactly. That is an exact oracle
// with no sampling in it, and it is the only kind available here: there is
// no geometry in a filtered element at all.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/filter"
	"nome/port"
)

// A byte as a fraction at 65536, and back. THE ROUND TRIP IS WHERE THE
// COMPARISON LIVES: Chrome works in bytes, this module works in fractions,
// and the two meet at the conversion rather than inside the arithmetic.
func up(v int32) int32 {
	return int32((int64(v)*65536 + 127) / 255)
}

func down(v int32) int32 {
	return int32((int64(v)*255 + 32768) / 65536)
}

func main() {
	repo := os.Args[1]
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

	path := filepath.Join(repo, "test", "filter", "colours.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	type shot struct {
		name     string
		arg      float64
		in, want [3]int32
		line     int
	}
	var shots []shot
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if len(f) != 11 || f[0] != "case" || f[3] != "in" || f[7] != "->" {
			fmt.Printf("  FAIL %s:%d: not a case line\n", path, n)
			os.Exit(1)
		}
		arg, err := strconv.ParseFloat(f[2], 64)
		if err != nil {
			fmt.Printf("  FAIL %s:%d: %q is not a number\n", path, n, f[2])
			os.Exit(1)
		}
		one := shot{name: f[1], arg: arg, line: n}
		for i := 0; i < 3; i++ {
			v, _ := strconv.Atoi(f[4+i])
			one.in[i] = int32(v)
			w, _ := strconv.Atoi(f[8+i])
			one.want[i] = int32(w)
		}
		shots = append(shots, one)
	}

	m, got := port.NewCells(), port.NewCells()
	worst, seen := 0, map[string]int{}
	for _, s := range shots {
		// The amount at 65536, or the angle in 64ths of a degree.
		amount := int32(s.arg*65536 + 0.5)
		switch s.name {
		case "grayscale":
			filter.FlGrayscale(m, amount)
		case "sepia":
			filter.FlSepia(m, amount)
		case "saturate":
			filter.FlSaturate(m, amount)
		case "invert":
			filter.FlInvert(m, amount)
		case "brightness":
			filter.FlBrightness(m, amount)
		case "contrast":
			filter.FlContrast(m, amount)
		case "opacity":
			filter.FlOpacity(m, amount)
		case "hue-rotate":
			filter.FlHueRotate(m, int32(s.arg*64+0.5))
		default:
			ok(false, s.name+": no such filter")
			continue
		}
		seen[s.name]++
		filter.FlApply(got, m, up(s.in[0]), up(s.in[1]), up(s.in[2]), 65536)
		bad := ""
		for i := 0; i < 3; i++ {
			v := down(port.CellsAt(got, int32(i)))
			d := int(v - s.want[i])
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
			// ONE BYTE. Chrome rounds its own arithmetic into eight bits
			// and this rounds a fraction into the same eight, so the two
			// can land either side of a half.
			if d > 1 && bad == "" {
				bad = fmt.Sprintf("%s(%g) of %d %d %d gives %d and Chrome"+
					" says %d", s.name, s.arg, s.in[0], s.in[1], s.in[2],
					v, s.want[i])
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d colours through %d filters against Chrome, worst"+
		" difference %d of 255\n", len(shots), len(seen), worst)

	// ------------------------------ and what a browser cannot be asked
	//
	// §13.1 says of `grayscale`, `sepia`, `invert` and `opacity`: `values
	// of amount over 100% are allowed but UAs must clamp the values to 1`.
	// NO CORPUS CASE GOES OVER ONE, because a browser given 150% and a
	// browser given 100% paint the same pixel and the file cannot tell
	// which rule produced it. The clamp is a rule about the ARGUMENT, and
	// it is held here.
	{
		wrong := 0
		at := port.NewCells()
		over := port.NewCells()
		compare := func(f func(*port.Cells, int32) int32, a, b int32) {
			f(m, a)
			for j := int32(0); j < 20; j++ {
				port.CellsPush(at, port.CellsAt(m, j))
			}
			f(m, b)
			for j := int32(0); j < 20; j++ {
				if port.CellsAt(at, j) != port.CellsAt(m, j) {
					wrong++
				}
			}
			port.CellsDrop(at, 0)
		}
		for k := int32(65537); k <= 900000; k += 41113 {
			compare(filter.FlGrayscale, k, 65536)
			compare(filter.FlSepia, k, 65536)
			compare(filter.FlInvert, k, 65536)
			compare(filter.FlOpacity, k, 65536)
			// AND BELOW NOTHING IS NOTHING. `Negative values are not
			// allowed` -- a parser should never hand one down, and a
			// module that trusted that would fold a negative amount into
			// a matrix that inverts the wrong way.
			compare(filter.FlGrayscale, -k, 0)
			compare(filter.FlSepia, -k, 0)
			compare(filter.FlInvert, -k, 0)
			compare(filter.FlOpacity, -k, 0)
		}
		// AND THE TWO THAT ARE NOT CLAMPED ARE NOT CLAMPED. `Values of
		// amount over 100% are allowed, providing brighter results` for
		// `brightness`, and `providing results with more contrast` for
		// `contrast`; `saturate` says `values outside the 0..1 range
		// under- or oversaturates`. A clamp on those would be a quiet
		// ceiling on what an author asked for.
		bright := 0
		for k := int32(65536); k <= 400000; k += 33107 {
			filter.FlBrightness(m, k)
			if port.CellsAt(m, 0) != k {
				bright++
			}
			filter.FlSaturate(m, k)
			filter.FlApply(over, m, 40000, 20000, 10000, 65536)
			filter.FlSaturate(m, 65536)
			filter.FlApply(at, m, 40000, 20000, 10000, 65536)
			// Oversaturating moves a colour further from its own grey,
			// which is the whole of what it means.
			if k > 65536 && port.CellsAt(over, 0) <= port.CellsAt(at, 0) {
				bright++
			}
			port.CellsDrop(at, 0)
		}
		ok(wrong == 0, fmt.Sprintf("an amount past its range was not"+
			" clamped %d times", wrong))
		ok(bright == 0, fmt.Sprintf("an amount that should not be clamped"+
			" was %d times", bright))
	}

	// THE CLAMP IS PER FILTER AND NOT PER LIST. Each function is its own
	// primitive and a primitive's result is a colour, so a list clamps
	// BETWEEN its functions -- and `brightness(2) brightness(0.5)` is
	// therefore NOT the identity on anything that clipped in between. This
	// is the law that makes composing the matrices wrong.
	{
		clipped := 0
		mid := port.NewCells()
		for c := int32(40000); c <= 65536; c += 3137 {
			filter.FlBrightness(m, 131072)
			filter.FlApply(mid, m, c, c, c, 65536)
			filter.FlBrightness(m, 32768)
			filter.FlApply(got, m, port.CellsAt(mid, 0),
				port.CellsAt(mid, 1), port.CellsAt(mid, 2), 65536)
			// Doubled then halved: anything at or above half of one
			// clipped on the way and comes back at a half, not where it
			// started.
			if c >= 32768 && port.CellsAt(got, 0) != 32768 {
				clipped++
			}
		}
		ok(clipped == 0, fmt.Sprintf("a colour that clipped between two"+
			" filters came back anyway %d times", clipped))
	}

	// AND A SHORT TAPE IS NOT A MATRIX.
	{
		short := port.NewCells()
		port.CellsPush(short, 65536)
		filter.FlApply(got, short, 30000, 30000, 30000, 65536)
		ok(port.CellsLen(got) == 0,
			"a tape too short to be a filter was treated as one")
		filter.FlIdentity(m)
		filter.FlApply(got, m, 12345, 54321, 30000, 40000)
		ok(port.CellsAt(got, 0) == 12345 && port.CellsAt(got, 1) == 54321 &&
			port.CellsAt(got, 2) == 30000 && port.CellsAt(got, 3) == 40000,
			"the identity filter moved a colour")
		ok(filter.FlCells() == 20 && port.CellsLen(m) == 20,
			"a filter was not twenty numbers")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  filter: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
