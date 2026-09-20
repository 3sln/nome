// Is a linear gradient's line where a browser draws it?
//
// css-images-3 §3.1 and §3.4.3, vendored at
// test/background/css-images-3.html. The corpus is
// `test/gradient/lines.txt`, written OFFLINE by kin/scripts/gradientcorpus.py
// out of the PDF axial shadings Chrome prints -- SPEC §9.3 keeps Chromium out
// of the runtime, so the file is committed and this never looks for a browser.
//
// THE BEST ORACLE IN THIS REPOSITORY. Nothing is rasterised and nothing is
// rounded to a pixel: `/Coords` is the gradient line's two endpoints as exact
// numbers and the stitching function's `/Bounds` are the stops along it. Two
// layout units of slack covers reading a sine out of a table.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/gradient"
	"nome/lu"
	"nome/port"
	"nome/trig"
)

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

	path := filepath.Join(repo, "test", "gradient", "lines.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	type shot struct {
		name  string
		w, h  int32
		angle int32
		given []int32
		line  [4]int32
		used  []int32
		n     int
	}
	type round struct {
		name         string
		w, h, cx, cy int32
		shape, size  int32
		rx, ry       int32
		want         [4]int32
	}
	var shots []shot
	var rounds []round
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if f[0] == "round" {
			// round n box w h at cx cy shape s size z given rx ry
			// -> shape cx cy rx ry
			iv := func(at int) int32 {
				v, err := strconv.Atoi(f[at])
				if err != nil {
					fmt.Printf("  FAIL %s:%d: %q is not a number\n", path,
						n, f[at])
					os.Exit(1)
				}
				return int32(v)
			}
			one := round{name: f[1], w: iv(3), h: iv(4), cx: iv(6),
				cy: iv(7), shape: iv(9), size: iv(11), rx: iv(13),
				ry: iv(14)}
			for i := 0; i < 4; i++ {
				one.want[i] = iv(17 + i)
			}
			rounds = append(rounds, one)
			continue
		}
		iv := func(at int) int32 {
			v, err := strconv.Atoi(f[at])
			if err != nil {
				fmt.Printf("  FAIL %s:%d: %q is not a number\n", path, n,
					f[at])
				os.Exit(1)
			}
			return int32(v)
		}
		one := shot{name: f[1], w: iv(3), h: iv(4), angle: iv(6)}
		at := 8
		for f[at] != "-1" {
			one.given = append(one.given, iv(at), iv(at+1))
			at += 2
		}
		at += 2 // the -1 -1 that ends the list
		if f[at] != "->" || f[at+1] != "line" {
			fmt.Printf("  FAIL %s:%d: no `-> line` where one was due\n",
				path, n)
			os.Exit(1)
		}
		for i := 0; i < 4; i++ {
			one.line[i] = iv(at + 2 + i)
		}
		at += 6
		if f[at] != "at" {
			fmt.Printf("  FAIL %s:%d: no `at` where one was due\n", path, n)
			os.Exit(1)
		}
		for i := at + 1; i < len(f); i++ {
			one.used = append(one.used, iv(i))
		}
		one.n = len(one.given) / 2
		shots = append(shots, one)
	}

	in, out := port.NewCells(), port.NewCells()
	worst := 0
	near := func(a, b int32) bool {
		d := a - b
		if d < 0 {
			d = -d
		}
		if int(d) > worst {
			worst = int(d)
		}
		return d <= 2
	}
	for _, s := range shots {
		gradient.GdLine(out, s.w, s.h, s.angle)
		bad := ""
		// TWO GRADIENT LINES ARE THE SAME GRADIENT WHEN THEY DIFFER
		// PERPENDICULARLY. §3.1's line runs through the centre of the
		// box, and Chrome writes that one out for an angle -- but for a
		// gradient along a side it puts the line on the edge instead,
		// which paints exactly the same picture because every point of
		// a perpendicular has the same colour. So what is compared is
		// the line's VECTOR, which carries its direction and its
		// length, and then that the two lines lie on top of each other
		// -- the offset between their midpoints has no component along
		// the direction.
		mx0, my0 := port.CellsAt(out, 0), port.CellsAt(out, 1)
		mx1, my1 := port.CellsAt(out, 2), port.CellsAt(out, 3)
		for i, what := range []string{"the line's width",
			"the line's height"} {
			mine := mx1 - mx0
			theirs := s.line[2] - s.line[0]
			if i == 1 {
				mine = my1 - my0
				theirs = s.line[3] - s.line[1]
			}
			if !near(mine, theirs) && bad == "" {
				bad = fmt.Sprintf("%s: %s is %d and Chrome says %d",
					s.name, what, mine, theirs)
			}
		}
		off := int64(mx0+mx1-s.line[0]-s.line[2])*int64(mx1-mx0) +
			int64(my0+my1-s.line[1]-s.line[3])*int64(my1-my0)
		if off < 0 {
			off = -off
		}
		if off > 4*int64(s.w+s.h) && bad == "" {
			bad = fmt.Sprintf("%s: the two lines are %d apart along their"+
				" own direction", s.name, off)
		}
		// The stops are measured along the line, so the line's own length
		// is what the last one falls back to.
		span := gradient.GdLength(s.w, s.h, s.angle)
		port.CellsDrop(in, 0)
		for _, v := range s.given {
			port.CellsPush(in, v)
		}
		gradient.GdStops(out, in, span)
		if int(port.CellsLen(out)) != len(s.used) {
			if bad == "" {
				bad = fmt.Sprintf("%s: %d stops came back, not %d", s.name,
					port.CellsLen(out), len(s.used))
			}
		} else {
			for i, want := range s.used {
				// CHROME NUDGES TWO COINCIDENT STOPS APART BY A UNIT, so
				// that the transition between them stays hard; the
				// specification leaves them where they are.
				if !near(port.CellsAt(out, int32(i)), want) && bad == "" {
					bad = fmt.Sprintf("%s: stop %d is at %d and Chrome says"+
						" %d", s.name, i, port.CellsAt(out, int32(i)), want)
				}
			}
		}
		ok(bad == "", bad)
	}
	for _, r := range rounds {
		gradient.GdRadial(out, r.w, r.h, r.cx, r.cy, r.shape, r.size, r.rx,
			r.ry)
		bad := ""
		for i, what := range []string{"the centre's x", "the centre's y",
			"the radius across", "the radius down"} {
			got := port.CellsAt(out, int32(i))
			if !near(got, r.want[i]) && bad == "" {
				bad = fmt.Sprintf("%s: %s is %d and Chrome says %d", r.name,
					what, got, r.want[i])
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d gradients and %d ending shapes against Chrome, worst"+
		" difference %d units\n", len(shots), len(rounds), worst)

	// §3.2's four keywords, as the relations between them rather than as
	// the arithmetic again.
	{
		inside, ordered, round, square := 0, 0, 0, 0
		for cx := int32(-6400); cx <= 25600; cx += 1601 {
			for cy := int32(-6400); cy <= 19200; cy += 1303 {
				w, h := int32(19264), int32(12992)
				get := func(shape, size int32) (int32, int32) {
					gradient.GdRadial(out, w, h, cx, cy, shape, size, 0, 0)
					return port.CellsAt(out, 2), port.CellsAt(out, 3)
				}
				csx, csy := get(gradient.GdEllipse(),
					gradient.GdClosestSide())
				ccx, ccy := get(gradient.GdEllipse(),
					gradient.GdClosestCorner())
				fsx, fsy := get(gradient.GdEllipse(),
					gradient.GdFarthestSide())
				fcx, fcy := get(gradient.GdEllipse(),
					gradient.GdFarthestCorner())
				// The four are ordered: nothing closest is bigger than
				// anything farthest, and a corner is at least its side.
				if ccx < csx || ccy < csy || fcx < fsx || fcy < fsy {
					ordered++
				}
				if fsx < csx || fsy < csy {
					ordered++
				}
				// AND A CORNER SHAPE KEEPS ITS SIDE SHAPE'S RATIO, which
				// is §3.2's own sentence and what makes the square root
				// of two the whole of the arithmetic.
				if int64(ccx)*int64(csy) != int64(ccy)*int64(csx) &&
					csx > 0 && csy > 0 {
					// One rounding in each radius.
					d := int64(ccx)*int64(csy) - int64(ccy)*int64(csx)
					if d < 0 {
						d = -d
					}
					if d > int64(csx+csy)*2 {
						inside++
					}
				}
				// A CIRCLE IS ROUND: both radii the same, for every size.
				for sz := int32(0); sz < 4; sz++ {
					rx, ry := get(gradient.GdCircle(), sz)
					if rx != ry {
						round++
					}
				}
				// AND A CIRCLE'S SIDE RADIUS IS THE NEARER OF THE
				// ELLIPSE'S TWO, not one per axis -- which is the
				// difference between the two shapes and the mistake a
				// reader makes.
				crx, _ := get(gradient.GdCircle(),
					gradient.GdClosestSide())
				if crx != csx && crx != csy {
					square++
				}
			}
		}
		ok(ordered == 0, fmt.Sprintf("the four sizes were out of order in"+
			" %d cases", ordered))
		ok(inside == 0, fmt.Sprintf("a corner ellipse lost its side"+
			" ellipse's ratio in %d cases", inside))
		ok(round == 0, fmt.Sprintf("a circle came back with two different"+
			" radii %d times", round))
		ok(square == 0, fmt.Sprintf("a circle's closest side was neither"+
			" of the ellipse's %d times", square))
	}

	// `lu-hypot` is a floor and not a nearly: the largest integer whose
	// square does not exceed the sum.
	{
		off := 0
		for a := int32(0); a <= 200000; a += 3137 {
			for b := int32(0); b <= 200000; b += 7919 {
				r := int64(lu.LuHypot(a, b))
				sum := int64(a)*int64(a) + int64(b)*int64(b)
				if r*r > sum || (r+1)*(r+1) <= sum {
					off++
				}
			}
		}
		ok(off == 0, fmt.Sprintf("the diagonal was not the floor of its"+
			" own square root %d times", off))
	}

	// ----------------------------- and what a browser cannot be asked
	//
	// §3.1: the ending point is where a perpendicular through it meets the
	// corner. Two consequences hold for every angle and every box, and
	// neither is the formula restated.
	{
		centred, corner := 0, 0
		for a := int32(0); a < 23040; a += 149 {
			for _, box := range [][2]int32{{19264, 12992}, {12992, 19264},
				{12800, 12800}, {64, 20000}} {
				gradient.GdLine(out, box[0], box[1], a)
				x0 := port.CellsAt(out, 0)
				y0 := port.CellsAt(out, 1)
				x1 := port.CellsAt(out, 2)
				y1 := port.CellsAt(out, 3)
				// THE LINE IS CENTRED ON THE BOX: the two ends are the
				// same distance from the middle, in both axes.
				if x0+x1 != box[0] || y0+y1 != box[1] {
					centred++
				}
				// AND THE CORNER PROJECTS ONTO THE END. The corner in the
				// line's direction, taken relative to the centre, has the
				// same component along the line as the end does -- which
				// is what `a line drawn perpendicular to the gradient
				// line would intersect the corner` means.
				sin := trig.TgSin(a)
				cos := trig.TgCos(a)
				// The corner the line points at, as signs.
				cx := box[0] / 2
				cy := box[1] / 2
				if sin < 0 {
					cx = -cx
				}
				if cos < 0 {
					cy = -cy
				}
				// The projection of that corner on the direction
				// (sin, -cos), against half the line's length.
				proj := int64(cx)*int64(sin) - int64(-cy)*int64(cos)
				half := int64(gradient.GdLength(box[0], box[1], a)) *
					int64(trig.TgOne()) / 2
				d := proj - half
				if d < 0 {
					d = -d
				}
				// One rounding in the length and one in each product.
				if d > int64(trig.TgOne())*4 {
					corner++
				}
			}
		}
		ok(centred == 0, fmt.Sprintf("the gradient line was not centred on"+
			" the box %d times", centred))
		ok(corner == 0, fmt.Sprintf("the corner did not project onto the"+
			" line's end %d times", corner))
	}

	// AND THE LENGTH IS THE SAME IN OPPOSITE DIRECTIONS, because the box is
	// a rectangle and the opposite corner is as far away.
	{
		apart := 0
		for a := int32(0); a < 23040; a += 97 {
			if gradient.GdLength(19264, 12992, a) !=
				gradient.GdLength(19264, 12992, a+11520) {
				apart++
			}
		}
		ok(apart == 0, fmt.Sprintf("turning the line around changed its"+
			" length %d times", apart))
	}

	// §3.4.3's three steps, over the cases a corpus of twenty cannot reach.
	{
		order, ends, even := 0, 0, 0
		for k := int32(0); k < 200; k++ {
			port.CellsDrop(in, 0)
			n := 2 + k%6
			for i := int32(0); i < n; i++ {
				port.CellsPush(in, (k+i)%3/2)
				port.CellsPush(in, ((k*7+i*13)%23-8)*1600)
			}
			gradient.GdStops(out, in, 19264)
			// `After applying these rules, all color stops ... will be in
			// ASCENDING ORDER`, which is the sentence that says the fixup
			// worked.
			for i := int32(1); i < n; i++ {
				if port.CellsAt(out, i) < port.CellsAt(out, i-1) {
					order++
				}
			}
			// A first stop with no position of its own starts at nothing,
			// and a last one with none ends at the line's end.
			if port.CellsAt(in, 0) == 0 && port.CellsAt(out, 0) != 0 {
				ends++
			}
			// AND THE LAST ONE IS AT THE END OR PAST IT: step one puts
			// it at the line's end, and step two may then drag it
			// further forward to clear a stop that was given a position
			// beyond the line.
			if port.CellsAt(in, (n-1)*2) == 0 &&
				port.CellsAt(out, n-1) < 19264 {
				ends++
			}
			_ = even
		}
		ok(order == 0, fmt.Sprintf("the fixed-up stops were not ascending"+
			" %d times", order))
		ok(ends == 0, fmt.Sprintf("an end without a position of its own"+
			" was not at the end, %d times", ends))
	}

	// A run of stops with no positions is EVENLY spaced, which is a
	// statement about the gaps and not about the ends.
	{
		port.CellsDrop(in, 0)
		for i := 0; i < 5; i++ {
			port.CellsPush(in, 0)
			port.CellsPush(in, 0)
		}
		gradient.GdStops(out, in, 19264)
		gaps := 0
		for i := int32(1); i < 5; i++ {
			if port.CellsAt(out, i)-port.CellsAt(out, i-1) != 19264/4 {
				gaps++
			}
		}
		ok(gaps == 0, fmt.Sprintf("five stops with no positions were not a"+
			" quarter apart, in %d gaps", gaps))
	}

	// And sine itself, at the angles everybody knows.
	{
		ok(trig.TgSin(0) == 0 && trig.TgSin(5760) == trig.TgOne() &&
			trig.TgSin(11520) == 0 && trig.TgSin(17280) == -trig.TgOne(),
			"sine is not 0, 1, 0, -1 at the quarter turns")
		ok(trig.TgCos(0) == trig.TgOne() && trig.TgCos(5760) == 0,
			"cosine is not 1 and 0 at the first two quarters")
		// sin^2 + cos^2 = 1, to the precision a table interpolated
		// between quarter degrees can hold.
		worst := int64(0)
		for a := int32(-23040); a <= 46080; a += 37 {
			s := int64(trig.TgSin(a))
			c := int64(trig.TgCos(a))
			one := int64(trig.TgOne())
			d := s*s + c*c - one*one
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
		}
		// A part in ten thousand of one squared.
		limit := int64(trig.TgOne()) * int64(trig.TgOne()) / 10000
		ok(worst < limit, fmt.Sprintf("sine and cosine are off the unit"+
			" circle by %d, more than %d", worst, limit))
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  gradient: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
