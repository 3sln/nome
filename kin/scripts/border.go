// Are a border's four bands where a browser paints them?
//
// css-backgrounds-3 §3 and §4.4, vendored at
// test/background/css-backgrounds-3.html. The corpus is
// `test/border/sides.txt`, written OFFLINE by kin/scripts/bordercorpus.py out
// of Chrome's printed paths -- SPEC §9.3 keeps Chromium out of the runtime, so
// the file is committed and this never looks for a browser.
//
// ONLY TWO OF THE FOUR BANDS ARE IN THE FILE. Chrome paints the top and bottom
// as full-width rectangles and then covers their corners with the left and
// right ones, so those two are the only bands with a shape of their own -- and
// they are enough, because the transition they name is the same line the top
// and bottom are cut by.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/border"
	"nome/port"
)

func corners(out *port.Cells) [][2]int32 {
	var got [][2]int32
	for i := int32(0); i < 4; i++ {
		got = append(got, [2]int32{port.CellsAt(out, i*2),
			port.CellsAt(out, i*2+1)})
	}
	sort.Slice(got, func(a, b int) bool {
		if got[a][0] != got[b][0] {
			return got[a][0] < got[b][0]
		}
		return got[a][1] < got[b][1]
	})
	return got
}

// Twice the signed area of a quadrilateral, by the shoelace formula.
func twiceArea(out *port.Cells) int64 {
	sum := int64(0)
	for i := int32(0); i < 4; i++ {
		x0 := int64(port.CellsAt(out, i*2))
		y0 := int64(port.CellsAt(out, i*2+1))
		j := (i + 1) % 4
		x1 := int64(port.CellsAt(out, j*2))
		y1 := int64(port.CellsAt(out, j*2+1))
		sum += x0*y1 - x1*y0
	}
	if sum < 0 {
		return -sum
	}
	return sum
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		note(what)
	}

	path := filepath.Join(repo, "test", "border", "sides.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	out := port.NewCells()
	bands := 0
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		iv := func(at int) int32 {
			v, err := strconv.Atoi(f[at])
			if err != nil {
				fmt.Printf("  FAIL %s:%d: %q is not a number\n", path, n,
					f[at])
				os.Exit(1)
			}
			return int32(v)
		}
		name := f[1]
		w, h := iv(3), iv(4)
		t, r, b, l := iv(6), iv(7), iv(8), iv(9)
		at := 10
		bad := ""
		for at < len(f) {
			var side int32
			switch f[at] {
			case "left":
				side = border.BdLeft()
			case "right":
				side = border.BdRight()
			default:
				fmt.Printf("  FAIL %s:%d: %q is not a side\n", path, n,
					f[at])
				os.Exit(1)
			}
			var want [][2]int32
			for i := 0; i < 4; i++ {
				want = append(want, [2]int32{iv(at + 1 + i*2),
					iv(at + 2 + i*2)})
			}
			at += 9
			border.BdSide(out, 0, 0, w, h, t, r, b, l, side)
			got := corners(out)
			bands++
			for i := range want {
				if got[i] != want[i] {
					if bad == "" {
						bad = fmt.Sprintf("%s: the %s band has a corner at"+
							" %v where Chrome puts one at %v", name,
							f[at-9], got[i], want[i])
					}
				}
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d bands against Chrome\n", bands)

	// ------------------------------------------- §3.2's line patterns
	//
	// The corpus here is CORROBORATION AND NOT AUTHORITY: §3.2 says
	// outright that `there is no control over the spacing of the dots and
	// dashes, nor over the length of the dashes`, and encourages `a
	// spacing that makes the corners symmetrical`. nome's rule is made
	// for that reason, and Chrome turns out to choose the same numbers.
	{
		path := filepath.Join(repo, "test", "border", "styles.txt")
		fh, err := os.Open(path)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer fh.Close()
		runs, marks := 0, 0
		sc := bufio.NewScanner(fh)
		buf := make([]byte, 0, 1<<20)
		sc.Buffer(buf, 1<<20)
		for n := 1; sc.Scan(); n++ {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			f := strings.Fields(line)
			iv := func(at int) int32 {
				v, err := strconv.Atoi(f[at])
				if err != nil {
					fmt.Printf("  FAIL %s:%d: %q is not a number\n", path,
						n, f[at])
					os.Exit(1)
				}
				return int32(v)
			}
			name := f[1]
			side, width, style := iv(3), iv(5), iv(7)
			wantN, wantMark := iv(10), iv(12)
			var want []int32
			for i := 14; i < len(f); i++ {
				want = append(want, iv(i))
			}
			border.BdRun(out, side, width, style)
			runs++
			bad := ""
			got := port.CellsAt(out, 0)
			mark := port.CellsAt(out, 1)
			if got != wantN {
				bad = fmt.Sprintf("%s: %d marks, and Chrome draws %d", name,
					got, wantN)
			} else if mark != wantMark {
				bad = fmt.Sprintf("%s: a mark is %d and Chrome draws %d",
					name, mark, wantMark)
			} else {
				for i := int32(0); i < got; i++ {
					at := border.BdMark(i, got, side, mark)
					marks++
					if at != want[i] && bad == "" {
						bad = fmt.Sprintf("%s: mark %d is at %d and Chrome"+
							" puts it at %d", name, i, at, want[i])
					}
				}
			}
			ok(bad == "", bad)
		}
		fmt.Printf("  %d runs and %d marks against Chrome\n", runs, marks)
	}

	// §3.2's `double`: `the sum of the lines and the space must equal
	// border-width`, which is the whole of what is specified.
	{
		sums, equal, halves, thirds := 0, 0, 0, 0
		for w := int32(0); w <= 20000; w += 37 {
			border.BdThirds(out, w)
			a := port.CellsAt(out, 0)
			gap := port.CellsAt(out, 1)
			b := port.CellsAt(out, 2)
			if a+gap+b != w {
				sums++
			}
			// AND THE TWO LINES ARE EQUAL, because a border whose lines
			// differed would not read as one rule applied twice.
			if a != b || gap < 0 {
				equal++
			}
			// AND EACH IS A THIRD, to within the unit. §3.2 does not
			// require it -- `the thickness of the lines is not
			// specified` -- so this is the decision being held rather
			// than the specification: a half would satisfy the sum and
			// the equality and is not what a doubled border looks like.
			if a*3 < w-2 || a*3 > w+2 {
				thirds++
			}
			border.BdHalves(out, w)
			if port.CellsAt(out, 0)+port.CellsAt(out, 1) != w ||
				port.CellsAt(out, 0) < port.CellsAt(out, 1) {
				halves++
			}
		}
		ok(sums == 0, fmt.Sprintf("a doubled border did not add up to its"+
			" width %d times", sums))
		ok(equal == 0, fmt.Sprintf("a doubled border's two lines were not"+
			" equal, or its space was negative, %d times", equal))
		ok(halves == 0, fmt.Sprintf("a carved border's two halves did not"+
			" add up, or the outer was the smaller, %d times", halves))
		ok(thirds == 0, fmt.Sprintf("a doubled border's line was not a"+
			" third of its width %d times", thirds))
	}

	// AND A RUN PINS BOTH CORNERS, which is the symmetry §3.2 asks for:
	// the first mark starts at the corner and the last one ends on the
	// far corner, whatever the arithmetic left over.
	{
		ends, spread, sized := 0, 0, 0
		for w := int32(64); w <= 4000; w += 137 {
			for length := int32(64); length <= 40000; length += 373 {
				for _, style := range []int32{border.BdDotted(),
					border.BdDashed()} {
					border.BdRun(out, length, w, style)
					n := port.CellsAt(out, 0)
					mark := port.CellsAt(out, 1)
					if n < 1 {
						ends++
						continue
					}
					if border.BdMark(0, n, length, mark) != 0 {
						ends++
					}
					if border.BdMark(n-1, n, length, mark)+mark != length {
						ends++
					}
					// A dash is twice the width and a dot is one, unless
					// the side is too short to hold even one.
					want := w * 2
					if style == border.BdDotted() {
						want = w
					}
					if n > 1 && mark != want {
						sized++
					}
					// And the gaps differ by at most a unit, which is
					// what `evenly spaced` comes to in a fixed-point
					// world.
					lo, hi := int32(1)<<30, int32(-1)<<30
					for i := int32(1); i < n; i++ {
						gap := border.BdMark(i, n, length, mark) -
							border.BdMark(i-1, n, length, mark) - mark
						if gap < lo {
							lo = gap
						}
						if gap > hi {
							hi = gap
						}
					}
					if n > 2 && hi-lo > 1 {
						spread++
					}
				}
			}
		}
		ok(ends == 0, fmt.Sprintf("a run did not pin both corners %d"+
			" times", ends))
		ok(sized == 0, fmt.Sprintf("a mark was not the size its style"+
			" asks for %d times", sized))
		ok(spread == 0, fmt.Sprintf("two gaps in one run differed by more"+
			" than a unit %d times", spread))
	}

	// ----------------------------- and what a browser cannot be asked
	//
	// §4.4's transition is a LINE, which means the four bands tile the
	// frame: no gap, no overlap, and two adjoining bands share the whole
	// of it.
	{
		tiled, shared, empty := 0, 0, 0
		side := port.NewCells()
		other := port.NewCells()
		for _, box := range [][2]int32{{12864, 7872}, {3904, 2624},
			{64000, 640}, {640, 64000}} {
			for k := int32(0); k < 40; k++ {
				t := (k * 149) % 3000
				r := (k * 211) % 3000
				b := (k * 97) % 3000
				l := (k * 173) % 3000
				if t+b > box[1] || l+r > box[0] {
					// A frame that eats its own box is layout's problem
					// and not this module's.
					continue
				}
				sum := int64(0)
				for s := int32(0); s < border.BdSides(); s++ {
					border.BdSide(side, 0, 0, box[0], box[1], t, r, b, l, s)
					sum += twiceArea(side)
					// A side of no width is a band of no area.
					width := []int32{t, r, b, l}[s]
					if width == 0 && twiceArea(side) != 0 {
						empty++
					}
				}
				// Twice the frame's area: the border box less the padding
				// box.
				frame := 2 * (int64(box[0])*int64(box[1]) -
					int64(box[0]-l-r)*int64(box[1]-t-b))
				if sum != frame {
					tiled++
				}
				// AND THE TRANSITION IS SHARED. The top band's first and
				// last corners are the ends of its two transitions, and
				// the left band's are the same two points at the corner
				// they have in common.
				border.BdSide(side, 0, 0, box[0], box[1], t, r, b, l,
					border.BdTop())
				border.BdSide(other, 0, 0, box[0], box[1], t, r, b, l,
					border.BdLeft())
				// The top's near end is (0,0) to (l, t); the left's far
				// end is the same pair.
				if port.CellsAt(side, 0) != port.CellsAt(other, 2) ||
					port.CellsAt(side, 1) != port.CellsAt(other, 3) ||
					port.CellsAt(side, 6) != port.CellsAt(other, 4) ||
					port.CellsAt(side, 7) != port.CellsAt(other, 5) {
					shared++
				}
			}
		}
		ok(tiled == 0, fmt.Sprintf("the four bands did not tile the frame"+
			" in %d cases", tiled))
		ok(shared == 0, fmt.Sprintf("two adjoining bands did not share"+
			" their transition in %d cases", shared))
		ok(empty == 0, fmt.Sprintf("a side of no width had an area %d"+
			" times", empty))
	}

	// AND THE SPLIT IS NOT A DIAGONAL. A forty-five degree line is what a
	// corner gets when the two widths are EQUAL and nothing else: the
	// transition runs `left` across for `top` down, so the two are only
	// the same line when the two widths are.
	{
		slanted, square := 0, 0
		for t := int32(64); t <= 4000; t += 373 {
			for l := int32(64); l <= 4000; l += 271 {
				border.BdSide(out, 0, 0, 12864, 7872, t, 0, 0, l,
					border.BdTop())
				dx := port.CellsAt(out, 6) - port.CellsAt(out, 0)
				dy := port.CellsAt(out, 7) - port.CellsAt(out, 1)
				if dx != l || dy != t {
					slanted++
				}
				if (dx == dy) != (l == t) {
					square++
				}
			}
		}
		ok(slanted == 0, fmt.Sprintf("a transition did not run the two"+
			" widths %d times", slanted))
		ok(square == 0, fmt.Sprintf("a transition was diagonal where the"+
			" widths were not equal, or not where they were, %d times",
			square))
	}

	// AND A BAND IS EIGHT NUMBERS, always.
	{
		wrong := 0
		for s := int32(0); s < border.BdSides(); s++ {
			border.BdSide(out, 100, 200, 12864, 7872, 320, 640, 960, 1280, s)
			if port.CellsLen(out) != 8 {
				wrong++
			}
			// And the band starts on the border box, wherever the box is.
			if port.CellsAt(out, 0) < 100 || port.CellsAt(out, 1) < 200 {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("a band came back wrong %d times",
			wrong))
	}

	// --------------------------------------- §4.4, where the corner is round
	//
	// NOT ONE NUMBER OF THIS COMES FROM A BROWSER, and that is the
	// specification's doing rather than a gap: §4.4 ends `however it is not
	// defined what these transitions look like or what function maps from
	// this ratio to a point on the curve`. D375 says a corpus whose
	// authority is another implementation cannot settle undefined
	// behaviour, so what Chrome puts there is not evidence. What §4.4 DOES
	// decide -- the region, the zero-width sentence, and that the point is
	// on the curve and monotonic in the ratio -- is checked here, and the
	// choice of function is `nome.border`'s own, recorded in D412.
	{
		type corner struct {
			name   string
			which  int32
			sx, sy float64 // outward, from the centre to the outer corner
		}
		all := []corner{{"the top left", 0, -1, -1}, {"the top right", 1, 1, -1},
			{"the bottom right", 2, 1, 1}, {"the bottom left", 3, -1, 1}}
		x, y := int32(8192), int32(4096)

		// The point is ON THE CURVE. §4.2's corner is a quarter of an
		// ellipse, so the one thing every answer has to satisfy is that
		// ellipse's own equation.
		{
			off, worst, n := 0, 0.0, 0
			for _, c := range all {
				for _, rx := range []int32{64, 640, 1280, 4032} {
					for _, ry := range []int32{64, 960, 1280, 3008} {
						for a := int32(0); a <= 3000; a += 173 {
							for d := int32(0); d <= 3000; d += 211 {
								border.BdTurn(out, x, y, rx, ry, a, d, c.which)
								px := float64(port.CellsAt(out, 4))
								py := float64(port.CellsAt(out, 5))
								cx := float64(x) - c.sx*float64(rx)
								cy := float64(y) - c.sy*float64(ry)
								u := (px - cx) / float64(rx)
								v := (py - cy) / float64(ry)
								// HOW FAR OFF IN LAYOUT UNITS and not as a
								// fraction of the radius: the sine table is
								// interpolated and each part is rounded to
								// the unit, so the error is a fixed size
								// however small the corner is -- and a
								// corner of one pixel would fail any
								// tolerance stated as a proportion.
								r := math.Sqrt(u*u + v*v)
								e := math.Abs(r-1) * math.Min(float64(rx),
									float64(ry))
								if e > worst {
									worst = e
								}
								n++
								// TWO UNITS, a thirty-second of a pixel.
								if e > 2 {
									off++
								}
							}
						}
					}
				}
			}
			ok(off == 0, fmt.Sprintf("the transition was not on the corner's"+
				" ellipse %d times of %d", off, n))
			fmt.Printf("  %d transitions on the corner's own ellipse, worst"+
				" %.2f units off\n", n, worst)
		}

		// `If one of these borders is zero-width, then the other border takes
		// up the entire transitional area.` Which is an END of the arc, and
		// exactly it -- this is the one place §4.4 names a value.
		{
			bad := 0
			for _, c := range all {
				for _, rx := range []int32{0, 640, 4032} {
					for _, ry := range []int32{0, 960, 3008} {
						for w := int32(1); w <= 3000; w += 401 {
							// A zero across: the arc's end on the left or
							// right edge, which is `rx` in from the corner.
							border.BdTurn(out, x, y, rx, ry, 0, w, c.which)
							if port.CellsAt(out, 4) != x ||
								port.CellsAt(out, 5) !=
									y+int32(c.sy)*(-ry) {
								bad++
							}
							// And a zero down: the end on the top or bottom.
							border.BdTurn(out, x, y, rx, ry, w, 0, c.which)
							if port.CellsAt(out, 4) !=
								x+int32(c.sx)*(-rx) ||
								port.CellsAt(out, 5) != y {
								bad++
							}
						}
					}
				}
			}
			ok(bad == 0, fmt.Sprintf("a zero-width border did not give the"+
				" whole corner away %d times", bad))
		}

		// `a point along the curve that is a continuous monotonic function of
		// the ratio of the border widths`. Both words are checked: the point
		// only ever moves one way along the arc as the ratio rises, and it
		// never jumps.
		{
			back, jump := 0, 0
			for _, c := range all {
				last, first := -1.0, true
				for a := int32(0); a <= 4000; a += 7 {
					border.BdTurn(out, x, y, 2560, 1920, a, 4000-a, c.which)
					py := float64(port.CellsAt(out, 5))
					cy := float64(y) - c.sy*1920
					// How far round the quarter it is, as the height of
					// the point above the centre over the radius -- which
					// is the sine of the angle, and rises with it.
					t := ((py - cy) / 1920) * c.sy
					if !first {
						if t < last-0.0005 {
							back++
						}
						// AND NO STEP BIGGER THAN THE SAMPLING. Seven units
						// in four thousand is a five-hundredth of the ratio
						// and the arc is a quarter turn, so a hundredth of
						// the arc is room enough.
						if t-last > 0.01 {
							jump++
						}
					}
					last, first = t, false
				}
			}
			ok(back == 0, fmt.Sprintf("the transition went back along the"+
				" arc %d times", back))
			ok(jump == 0, fmt.Sprintf("the transition jumped along the arc"+
				" %d times", jump))
		}

		// THE REGION IS THE SENTENCE READ STRAIGHT: it contains both radii,
		// and it contains the centre of the inner curve -- which is the
		// outer curve's centre where there IS an inner curve, and the
		// padding edge's own corner where there is not.
		{
			short, wide := 0, 0
			for _, c := range all {
				for _, rx := range []int32{0, 320, 1280, 4032} {
					for _, ry := range []int32{0, 640, 1280, 3008} {
						for a := int32(0); a <= 4000; a += 379 {
							for d := int32(0); d <= 4000; d += 421 {
								border.BdTurn(out, x, y, rx, ry, a, d,
									c.which)
								w := port.CellsAt(out, 2)
								h := port.CellsAt(out, 3)
								// Both radii fit.
								if w < rx || h < ry {
									short++
								}
								// And the inner curve's centre.
								icx, icy := rx, ry
								if rx <= a || ry <= d {
									icx, icy = a, d
								}
								if w < icx || h < icy {
									short++
								}
								// AND NOTHING MORE THAN THAT: `the smallest
								// rectangle`, so a region wider than both
								// is a region that is not smallest.
								if w > rx && w > icx {
									wide++
								}
								if h > ry && h > icy {
									wide++
								}
								// And the rectangle is anchored at the
								// corner it belongs to.
								if port.CellsAt(out, 0) != x &&
									port.CellsAt(out, 0) != x-w {
									short++
								}
							}
						}
					}
				}
			}
			ok(short == 0, fmt.Sprintf("the transition region did not hold"+
				" what §4.4 puts in it %d times", short))
			ok(wide == 0, fmt.Sprintf("the transition region was not the"+
				" smallest one %d times", wide))
		}

		// AND THE REGION CONTAINS THE TRANSITION, which is the whole of what
		// the first sentence is for.
		{
			out2 := port.NewCells()
			outside := 0
			for _, c := range all {
				for _, rx := range []int32{0, 320, 4032} {
					for _, ry := range []int32{0, 640, 3008} {
						for a := int32(0); a <= 4000; a += 311 {
							for d := int32(0); d <= 4000; d += 337 {
								border.BdTurn(out2, x, y, rx, ry, a, d,
									c.which)
								rxa := port.CellsAt(out2, 0)
								rya := port.CellsAt(out2, 1)
								px := port.CellsAt(out2, 4)
								py := port.CellsAt(out2, 5)
								if px < rxa || px > rxa+port.CellsAt(out2, 2) ||
									py < rya ||
									py > rya+port.CellsAt(out2, 3) {
									outside++
								}
							}
						}
					}
				}
			}
			ok(outside == 0, fmt.Sprintf("the transition fell outside its"+
				" own region %d times", outside))
		}

		// AND A CORNER WITH NO RADII IS THE SQUARE ONE. `bd-side` puts the
		// transition on the straight line from the outer corner to the
		// inner one, and its outer end is the box's corner itself -- so the
		// two agree at the only point they share, rather than being two
		// answers to one question.
		{
			apart := 0
			for _, c := range all {
				for a := int32(0); a <= 4000; a += 149 {
					for d := int32(0); d <= 4000; d += 173 {
						border.BdTurn(out, x, y, 0, 0, a, d, c.which)
						if port.CellsAt(out, 4) != x ||
							port.CellsAt(out, 5) != y {
							apart++
						}
					}
				}
			}
			// And the region of a square corner is the padding corner.
			border.BdTurn(out, x, y, 0, 0, 320, 640, 0)
			square := port.CellsAt(out, 2) == 320 && port.CellsAt(out, 3) == 640
			ok(apart == 0, fmt.Sprintf("a corner with no radii was not its"+
				" own outer corner %d times", apart))
			ok(square, "a square corner's region was not the padding"+
				" corner")
			// AND TWO BORDERS OF NOTHING HAVE NO RATIO. The answer is the
			// arc's start, and it is an answer rather than a division.
			border.BdTurn(out, x, y, 640, 960, 0, 0, 0)
			ok(port.CellsAt(out, 4) == x && port.CellsAt(out, 5) == y+960,
				"two zero-width borders did not give the arc's start")
			ok(port.CellsLen(out) == 6,
				"a corner did not come back as six numbers")
		}
	}

	// AND §3.1's COMPUTED WIDTH (D920): nought for a `none` or `hidden` side
	// and the width for every other style -- all ten, at two widths, so a rule
	// that zeroed one style too many, or let one through, is a named row.
	for st := int32(0); st < border.BdStyles(); st++ {
		for _, w := range []int32{0, 640} {
			want := w
			if st == border.BdNone() || st == border.BdHidden() {
				want = 0
			}
			got := border.BdComputedWidth(st, w)
			ok(got == want, fmt.Sprintf("style %d at width %d computed to %d, not %d",
				st, w, got, want))
		}
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  border: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
