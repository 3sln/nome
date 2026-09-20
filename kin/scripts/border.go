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
