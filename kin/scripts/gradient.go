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
	"nome/pow"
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

	// ------------------------------- §3.3's repetition, off a screenshot
	//
	// A repeating gradient does not print as geometry -- Chrome writes a
	// function-based shading whose function is a PostScript program -- so
	// the corpus is drawn instead, with stops that make HARD EDGES. What
	// it records is where the colour changes across the box, and every
	// one of those is the first stop or the middle one, in some copy.
	{
		path := filepath.Join(repo, "test", "gradient", "repeats.txt")
		fh, err := os.Open(path)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer fh.Close()
		cases, edges := 0, 0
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
			name, first, mid := f[1], iv(3), iv(5)
			last := iv(7)
			var want []int32
			for i := 10; i < len(f); i++ {
				want = append(want, iv(i))
			}
			period := gradient.GdPeriod(first, last)
			// The colour at a point is decided by which side of the
			// middle stop its position falls on, once brought back into
			// the one period the stops describe.
			side := func(x int32) bool {
				return gradient.GdWrap(x, first, period) >= mid
			}
			var got []int32
			// The box is 360 px wide, so its last pixel is at 359: an
			// edge at 360 is one the screenshot cannot have seen.
			for x := int32(64); x < 360*64; x += 64 {
				if side(x) != side(x-64) {
					got = append(got, x)
				}
			}
			cases++
			bad := ""
			if len(got) != len(want) {
				bad = fmt.Sprintf("%s: %d edges, not %d", name, len(got),
					len(want))
			} else {
				for i := range want {
					if got[i] != want[i] {
						bad = fmt.Sprintf("%s: edge %d is at %d and Chrome"+
							" draws it at %d", name, i, got[i], want[i])
						break
					}
				}
			}
			edges += len(want)
			ok(bad == "", bad)
		}
		fmt.Printf("  %d repetitions against Chrome, %d edges\n", cases,
			edges)
	}

	// §3.3's AVERAGE COLOUR, which a repeating gradient becomes when its
	// period is nothing. The specification works one out: `the following
	// gradient is rendered as a solid light-purple image (equal to
	// rgb(75%,50%,75%)): repeating-linear-gradient(red 0px, white 0px,
	// blue 0px)`.
	{
		port.CellsDrop(in, 0)
		for _, stop := range [][5]int32{{0, 255, 0, 0, 255},
			{0, 255, 255, 255, 255}, {0, 0, 0, 255, 255}} {
			for _, v := range stop {
				port.CellsPush(in, v)
			}
		}
		gradient.GdAverage(out, in)
		ok(port.CellsAt(out, 0) == 191 && port.CellsAt(out, 1) == 128 &&
			port.CellsAt(out, 2) == 191 && port.CellsAt(out, 3) == 255,
			fmt.Sprintf("the specification's own light purple came out"+
				" %d %d %d %d and not 191 128 191 255",
				port.CellsAt(out, 0), port.CellsAt(out, 1),
				port.CellsAt(out, 2), port.CellsAt(out, 3)))

		// AND THE AVERAGE OF ONE COLOUR IS THAT COLOUR, whatever the
		// positions -- which is the property a weighting that did not sum
		// to one would break.
		same, inside := 0, 0
		for k := int32(0); k < 60; k++ {
			port.CellsDrop(in, 0)
			n := 2 + k%5
			for i := int32(0); i < n; i++ {
				port.CellsPush(in, (k*13+i*211)%9000)
				port.CellsPush(in, 200)
				port.CellsPush(in, 40)
				port.CellsPush(in, 60)
				port.CellsPush(in, 255)
			}
			gradient.GdAverage(out, in)
			if port.CellsAt(out, 0) != 200 || port.CellsAt(out, 1) != 40 ||
				port.CellsAt(out, 2) != 60 || port.CellsAt(out, 3) != 255 {
				same++
			}
			// And a mixture is never outside the colours mixed.
			port.CellsDrop(in, 0)
			lo, hi := int32(255), int32(0)
			for i := int32(0); i < n; i++ {
				c := (k*7 + i*53) % 256
				if c < lo {
					lo = c
				}
				if c > hi {
					hi = c
				}
				port.CellsPush(in, (k*13+i*211)%9000)
				port.CellsPush(in, c)
				port.CellsPush(in, c)
				port.CellsPush(in, c)
				port.CellsPush(in, 255)
			}
			gradient.GdAverage(out, in)
			if port.CellsAt(out, 0) < lo || port.CellsAt(out, 0) > hi {
				inside++
			}
		}
		// ONE STOP IS ITS OWN AVERAGE, premultiplied -- there is no pair
		// to weigh, and the answer is still a colour a surface can hold.
		port.CellsDrop(in, 0)
		for _, v := range []int32{1600, 200, 40, 60, 128} {
			port.CellsPush(in, v)
		}
		gradient.GdAverage(out, in)
		ok(port.CellsAt(out, 0) == 100 && port.CellsAt(out, 1) == 20 &&
			port.CellsAt(out, 2) == 30 && port.CellsAt(out, 3) == 128,
			fmt.Sprintf("one half-transparent stop averaged to %d %d %d"+
				" %d and not 100 20 30 128", port.CellsAt(out, 0),
				port.CellsAt(out, 1), port.CellsAt(out, 2),
				port.CellsAt(out, 3)))

		// AND THE COLOURS ARE PREMULTIPLIED BEFORE THEY ARE WEIGHED,
		// which §3.3 says in as many words. Two stops of the same colour
		// at different alphas average to that colour at the average
		// alpha -- and a reader who weighed the un-premultiplied
		// channels would get the colour right and the picture wrong,
		// because the halves do not contribute equally.
		port.CellsDrop(in, 0)
		for _, v := range []int32{0, 200, 40, 60, 255} {
			port.CellsPush(in, v)
		}
		for _, v := range []int32{6400, 200, 40, 60, 0} {
			port.CellsPush(in, v)
		}
		gradient.GdAverage(out, in)
		ok(port.CellsAt(out, 0) == 100 && port.CellsAt(out, 1) == 20 &&
			port.CellsAt(out, 2) == 30 && port.CellsAt(out, 3) == 128,
			fmt.Sprintf("an opaque stop and a transparent one of the same"+
				" colour averaged to %d %d %d %d and not 100 20 30 128",
				port.CellsAt(out, 0), port.CellsAt(out, 1),
				port.CellsAt(out, 2), port.CellsAt(out, 3)))

		// AND THE AVERAGE IS ROUNDED, not truncated: two stops a single
		// level apart average to the upper one, by SPEC §7's rule.
		port.CellsDrop(in, 0)
		for _, v := range []int32{0, 0, 2, 4, 255} {
			port.CellsPush(in, v)
		}
		for _, v := range []int32{6400, 1, 3, 5, 255} {
			port.CellsPush(in, v)
		}
		gradient.GdAverage(out, in)
		ok(port.CellsAt(out, 0) == 1 && port.CellsAt(out, 1) == 3 &&
			port.CellsAt(out, 2) == 5,
			fmt.Sprintf("a half-level average came out %d %d %d and not"+
				" 1 3 5", port.CellsAt(out, 0), port.CellsAt(out, 1),
				port.CellsAt(out, 2)))

		ok(same == 0, fmt.Sprintf("the average of one colour was not that"+
			" colour %d times", same))
		ok(inside == 0, fmt.Sprintf("an average left the colours it was"+
			" averaging %d times", inside))
	}

	// §3.3: `the color-stops are repeated infinitely in BOTH directions`,
	// so a position before the first stop is in the previous copy and not
	// in a mirror of the next one.
	{
		off, phase := 0, 0
		for period := int32(64); period <= 20000; period += 971 {
			for first := int32(-9000); first <= 9000; first += 1601 {
				for at := first - 3*period; at <= first+3*period; at += period/7 + 1 {
					w := gradient.GdWrap(at, first, period)
					if w < first || w >= first+period {
						off++
					}
					// And the wrap is the same in every copy.
					if gradient.GdWrap(at+period, first, period) != w ||
						gradient.GdWrap(at-period, first, period) != w {
						phase++
					}
				}
			}
		}
		// AND A PERIOD OF NOTHING IS NOT A DIVISION BY NOTHING: there is
		// one copy, it starts at the first stop, and every point is in
		// it. The caller reaches for `gd-average` instead, but this is
		// the answer that keeps it from dividing.
		still := 0
		for at := int32(-9000); at <= 9000; at += 373 {
			if gradient.GdWrap(at, 1600, 0) != 1600 ||
				gradient.GdWrap(at, -800, -64) != -800 {
				still++
			}
		}
		ok(still == 0, fmt.Sprintf("a period of nothing did not stand"+
			" still %d times", still))

		ok(off == 0, fmt.Sprintf("a wrapped position left its period %d"+
			" times", off))
		ok(phase == 0, fmt.Sprintf("two copies wrapped differently %d"+
			" times", phase))
	}

	// --------------------------------------- §3.4.2's transition hint
	//
	// A hinted gradient prints as the curve sampled into straight
	// pieces, and with red at one end and blue at the other the BLUE
	// COMPONENT IS THE COLOUR WEIGHTING ITSELF -- read off at nine
	// positions with no rendering in between.
	{
		path := filepath.Join(repo, "test", "gradient", "hints.txt")
		fh, err := os.Open(path)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer fh.Close()
		hints, points, worst := 0, 0, int32(0)
		sc := bufio.NewScanner(fh)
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
			hint := iv(1)
			hints++
			bad := ""
			for at := 4; at+1 < len(f) && f[at-1] == "point"; at += 3 {
				p := iv(at)
				want := iv(at + 1)
				got := gradient.GdHint(p, hint)
				d := got - want
				if d < 0 {
					d = -d
				}
				if d > worst {
					worst = d
				}
				points++
				// A THOUSANDTH OF THE WAY BETWEEN TWO COLOURS. Chrome
				// writes its curve to four decimal places, which is
				// already seven of these units, and the power is taken
				// through a logarithm and an exponential that each cost
				// a few more.
				if d > 64 && bad == "" {
					bad = fmt.Sprintf("a hint at %d puts %d at %d and"+
						" Chrome puts it at %d", hint, p, got, want)
				}
			}
			ok(bad == "", bad)
		}
		fmt.Printf("  %d hints and %d points against Chrome, worst %d in"+
			" 65536\n", hints, points, worst)
	}

	// AND THE HINT IS WHERE THE HALFWAY COLOUR IS, which is the whole of
	// what §3.4.2 says it means -- and the one value the curve has to
	// hit exactly whatever the arithmetic did on the way.
	{
		halves, ends, rising, straight := 0, 0, 0, 0
		one := pow.PwOne()
		for h := int32(256); h < one; h += 419 {
			got := gradient.GdHint(h, h)
			d := got - one/2
			if d < 0 {
				d = -d
			}
			if d > 64 {
				halves++
			}
			// The two ends are exact.
			if gradient.GdHint(0, h) != 0 ||
				gradient.GdHint(one, h) != one {
				ends++
			}
			// And the curve only rises.
			last := int32(-1)
			for p := int32(0); p <= one; p += 1021 {
				v := gradient.GdHint(p, h)
				if v < last {
					rising++
				}
				last = v
			}
		}
		// A HINT IN THE MIDDLE IS NO HINT AT ALL, which the
		// specification points out and the arithmetic gives without a
		// case for it.
		for p := int32(0); p <= one; p += 337 {
			d := gradient.GdHint(p, one/2) - p
			if d < 0 {
				d = -d
			}
			if d > 64 {
				straight++
			}
		}
		// AND A STOP'S OWN POSITION IS THE STOP'S OWN COLOUR, even where
		// the hint is at that same end and says the opposite. This is the
		// one place the rules meet: a hint at nothing makes the second
		// colour begin immediately, and the first stop is still the first
		// stop.
		ok(gradient.GdHint(0, 0) == 0 && gradient.GdHint(one, one) == one &&
			gradient.GdHint(0, one) == 0 && gradient.GdHint(one, 0) == one,
			"a stop's own position did not have the stop's own colour"+
				" where a hint sat on it")
		ok(halves == 0, fmt.Sprintf("the halfway colour was not at the"+
			" hint %d times", halves))
		ok(ends == 0, fmt.Sprintf("a hinted curve did not start or end"+
			" where the stops are, %d times", ends))
		ok(rising == 0, fmt.Sprintf("a hinted curve went backwards %d"+
			" times", rising))
		ok(straight == 0, fmt.Sprintf("a hint in the middle was not a"+
			" straight line %d times", straight))
		// AND A HINT AT EITHER END IS A STEP.
		ok(gradient.GdHint(1, 0) == one && gradient.GdHint(one-1, one) == 0,
			"a hint at an end was not a step")
	}

	// ------------------------------- css-images-4 §3.3's cone, drawn
	//
	// A conic gradient does not print as geometry either -- PDF has no
	// conic shading -- so this corpus is DRAWN, with hard-edged sectors,
	// and what it records is the last pixel of one colour and the first
	// of the next round a circle. The boundary lies BETWEEN them, and
	// that is what the module has to agree with.
	{
		path := filepath.Join(repo, "test", "gradient", "cones.txt")
		fh, err := os.Open(path)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer fh.Close()
		cones, bounds := 0, 0
		sc := bufio.NewScanner(fh)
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
			name, from := f[1], iv(3)
			stops := [2]int32{iv(8), iv(9)}
			var got []int32
			for i := 12; i < len(f); i++ {
				got = append(got, iv(i))
			}
			cones++
			bad := ""
			for i, stop := range stops {
				if 2*i+1 >= len(got) {
					break
				}
				// A point far out along each of the two rays the
				// screenshot bracketed the boundary with.
				at := func(angle int32) int32 {
					dx := int32(int64(trig.TgSin(angle)) * 64000 /
						int64(trig.TgOne()))
					dy := -int32(int64(trig.TgCos(angle)) * 64000 /
						int64(trig.TgOne()))
					return gradient.GdConicAt(dx, dy, from)
				}
				before := at(got[2*i])
				after := at(got[2*i+1])
				bounds++
				if before >= stop && bad == "" {
					bad = fmt.Sprintf("%s: the ray at %d is already past"+
						" the stop at %d", name, got[2*i], stop)
				}
				if after < stop && bad == "" {
					bad = fmt.Sprintf("%s: the ray at %d has not reached"+
						" the stop at %d", name, got[2*i+1], stop)
				}
			}
			ok(bad == "", bad)
		}
		fmt.Printf("  %d cones and %d sector boundaries against Chrome\n",
			cones, bounds)
	}

	// AND THE ARCTANGENT IS THE SINE TABLE READ BACKWARDS, which is what
	// makes one table enough: the angle of the direction at an angle is
	// that angle again.
	{
		round, axes, scaled := 0, 0, 0
		for a := int32(0); a < trig.TgTurn(); a += 37 {
			dx := trig.TgSin(a)
			dy := -trig.TgCos(a)
			got := trig.TgAtan2(dx, dy)
			d := got - a
			if d > trig.TgTurn()/2 {
				d -= trig.TgTurn()
			}
			if d < -trig.TgTurn()/2 {
				d += trig.TgTurn()
			}
			if d < 0 {
				d = -d
			}
			// A unit of angle, which is what the bisection stops at.
			if d > 1 {
				round++
			}
			// AND A RAY IS A DIRECTION AND NOT A LENGTH: scaling the
			// vector cannot move the angle. MULTIPLIED AND NOT
			// DIVIDED, because dividing two integers is not scaling a
			// direction -- it truncates both and points somewhere
			// else, which is a fact about the vector and not about
			// this function.
			for _, k := range []int32{2, 7, 100} {
				if trig.TgAtan2(dx*k, dy*k) != got {
					scaled++
				}
			}
		}
		// The four quarters, exactly: up, right, down, left.
		if trig.TgAtan2(0, -1000) != 0 {
			axes++
		}
		if trig.TgAtan2(1000, 0) != trig.TgQuarter() {
			axes++
		}
		if trig.TgAtan2(0, 1000) != 2*trig.TgQuarter() {
			axes++
		}
		if trig.TgAtan2(-1000, 0) != 3*trig.TgQuarter() {
			axes++
		}
		ok(round == 0, fmt.Sprintf("the angle of a direction was not its"+
			" own angle %d times", round))
		ok(axes == 0, fmt.Sprintf("a quarter turn was not where it should"+
			" be, %d of four", axes))
		ok(scaled == 0, fmt.Sprintf("scaling a ray moved its angle %d"+
			" times", scaled))
		// AND THE CENTRE HAS NO ANGLE, which is a choice: a ray needs a
		// direction and every one of them starts there.
		ok(trig.TgAtan2(0, 0) == 0, "the centre was given an angle")

		// AND AN ANGLE IS IN ITS TURN. A ray a hair west of north is at
		// 359-and-something degrees, and the bisection's upper end
		// there is the whole turn itself -- which is the same
		// direction as nothing and has to come back as nothing, or a
		// stop list would be asked about a position past its end.
		outside := 0
		for _, v := range [][2]int32{{-1, -1000000}, {-1, -1}, {-1, -64000},
			{0, -1}, {1, -1000000}} {
			a := trig.TgAtan2(v[0], v[1])
			if a < 0 || a >= trig.TgTurn() {
				outside++
			}
		}
		for dx := int32(-2000); dx <= 2000; dx += 137 {
			for dy := int32(-2000); dy <= 2000; dy += 149 {
				a := trig.TgAtan2(dx, dy)
				if a < 0 || a >= trig.TgTurn() {
					outside++
				}
			}
		}
		ok(outside == 0, fmt.Sprintf("an angle left its own turn %d times",
			outside))
		// AND `from` TURNS THE WHOLE GRADIENT, which is all it does.
		turned := 0
		for a := int32(0); a < trig.TgTurn(); a += 149 {
			dx := trig.TgSin(a)
			dy := -trig.TgCos(a)
			for _, from := range []int32{0, 2240, -3200, 25600} {
				want := gradient.GdConicAt(dx, dy, 0) - from
				want = ((want % trig.TgTurn()) + trig.TgTurn()) %
					trig.TgTurn()
				if gradient.GdConicAt(dx, dy, from) != want {
					turned++
				}
			}
		}
		ok(turned == 0, fmt.Sprintf("`from` did not simply turn the"+
			" gradient %d times", turned))
	}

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
