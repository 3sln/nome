// Does a glyph's outline flatten into edges that enclose the same shape?
//
// `nome.outline` reads `glyf` and `nome.cff` runs a charstring; both answer a
// CURVE, and `nome.raster` takes straight EDGES. This is the step between,
// and it is the one place in the font stack where an exact answer stops being
// available -- so the gate cannot compare edge for edge and does not try.
//
// FOUR CLAIMS, AND THREE OF THEM ARE EXACT:
//
//   - EVERY CONTOUR CLOSES. The edges chain end to start, and each run
//     returns to the point it began at. That is not a tolerance question and
//     it is checked as an equality.
//   - THE AREA matches fontTools' `AreaPen`, which integrates the Beziers
//     rather than sampling them, to a tolerance that IS the flattening
//     error -- and the tolerance shrinks as the size grows, which is what
//     says the subdivision is doing something.
//   - THE BOUNDS match fontTools' `BoundsPen`, which solves for the extrema
//     rather than taking the control points. A flattened path is inside them
//     and reaches them to within the same error.
//   - AND `nome.raster` FILLS IT. The point of the item is that the two
//     modules meet, so one glyph is rasterised and the coverage is required
//     to be zero outside the bounds and total something inside them.
//
// The engine is integers throughout; this file compares in floating point,
// which is allowed because it is the JUDGE and not the answer.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/cff"
	"nome/glyphpath"
	"nome/outline"
	"nome/port"
	"nome/raster"
)

type glyphRow struct {
	font, kind             string
	upem                   int32
	gid                    int32
	twiceArea              float64
	x0, y0, x1, y1         float64
	line                   int
}

// the sizes asked for, in the engine's 1/64 of a pixel
var sizes = []int32{1024, 3072, 12800} // 16px, 48px, 200px

func edgesOf(e *port.Cells) [][4]int32 {
	var out [][4]int32
	for i := int32(0); i < raster.RaEdges(e); i++ {
		out = append(out, [4]int32{raster.RaX0(e, i), raster.RaY0(e, i),
			raster.RaX1(e, i), raster.RaY1(e, i)})
	}
	return out
}

// ---------------------------------------------------------------------
// The two walks, written out a second time.
//
// There is no external answer for a flattened curve, so fontTools gives the
// AREA and the BOUNDS and this gives the EDGES. Two readers by one hand can
// be wrong together and this file says so; what it catches is a difference
// the area and the bounds cannot see -- a contour retraced, a midpoint
// rounded the other way, a start point taken from the wrong end -- all of
// which leave the area and the bounds exactly where they were.

func secScale(v, size, upem int32) int32 {
	// lu-scale: a*num/den rounded half away from zero
	if upem == 0 {
		return 0
	}
	num := int64(v) * int64(size) * 4
	den := int64(upem)
	if num < 0 {
		return int32(-((-num + den/2) / den))
	}
	return int32((num + den/2) / den)
}

func secDiv(num, den int64) int32 {
	if den == 0 {
		return 0
	}
	if num < 0 {
		return int32(-((-num + den/2) / den))
	}
	return int32((num + den/2) / den)
}

func secCut(span int32) int32 {
	return secCutBy(span, glyphpath.GyStep(), glyphpath.GyMax())
}

func secCutBy(span, step, most int32) int32 {
	n := 1 + span/step
	if n > most {
		return most
	}
	return n
}

func secAbs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func secMid(a, b int32) int32 {
	if a+b < 0 {
		return -((-(a + b) + 1) / 2)
	}
	return (a + b + 1) / 2
}

func secQuad(out *[][4]int32, x0, y0, cx, cy, x1, y1 int32) {
	n := secCut(secAbs(cx-x0) + secAbs(cy-y0) + secAbs(x1-cx) + secAbs(y1-cy))
	px, py := x0, y0
	for k := int32(1); k <= n; k++ {
		u, t, nn := int64(n-k), int64(k), int64(n)*int64(n)
		qx := secDiv(u*u*int64(x0)+2*u*t*int64(cx)+t*t*int64(x1), nn)
		qy := secDiv(u*u*int64(y0)+2*u*t*int64(cy)+t*t*int64(y1), nn)
		*out = append(*out, [4]int32{px, py, qx, qy})
		px, py = qx, qy
	}
}

func secCubic(out *[][4]int32, x0, y0, ax, ay, bx, by, x1, y1 int32) {
	secCubicBy(out, x0, y0, ax, ay, bx, by, x1, y1, glyphpath.GyStep(), glyphpath.GyMax())
}

func secCubicBy(out *[][4]int32, x0, y0, ax, ay, bx, by, x1, y1, step, most int32) {
	n := secCutBy(secAbs(ax-x0)+secAbs(ay-y0)+secAbs(bx-ax)+
		secAbs(by-ay)+secAbs(x1-bx)+secAbs(y1-by), step, most)
	px, py := x0, y0
	for k := int32(1); k <= n; k++ {
		u, t := int64(n-k), int64(k)
		nnn := int64(n) * int64(n) * int64(n)
		qx := secDiv(u*u*u*int64(x0)+3*u*u*t*int64(ax)+3*u*t*t*int64(bx)+
			t*t*t*int64(x1), nnn)
		qy := secDiv(u*u*u*int64(y0)+3*u*u*t*int64(ay)+3*u*t*t*int64(by)+
			t*t*t*int64(y1), nnn)
		*out = append(*out, [4]int32{px, py, qx, qy})
		px, py = qx, qy
	}
}

func secTrueType(pts, ends *port.Cells, size, upem, ox, oy int32) [][4]int32 {
	var out [][4]int32
	X := func(i int32) int32 { return ox + secScale(outline.OgX(pts, i), size, upem) }
	Y := func(i int32) int32 { return oy - secScale(outline.OgY(pts, i), size, upem) }
	on := func(i int32) bool { return outline.OgOnCurve(pts, i) == 1 }
	from := int32(0)
	for c := int32(0); c < port.CellsLen(ends); c++ {
		last := port.CellsAt(ends, c)
		n := last - from + 1
		if n <= 0 {
			from = last + 1
			continue
		}
		f := int32(-1)
		for j := int32(0); j < n; j++ {
			if f == -1 && on(from+j) {
				f = j
			}
		}
		var sx, sy, base int32
		if f == -1 {
			base = n - 1
			sx, sy = secMid(X(last), X(from)), secMid(Y(last), Y(from))
		} else {
			base = f
			sx, sy = X(from+f), Y(from+f)
		}
		cx, cy := sx, sy
		for i := int32(0); i < n; {
			p := from + (base+1+i)%n
			if on(p) {
				out = append(out, [4]int32{cx, cy, X(p), Y(p)})
				cx, cy = X(p), Y(p)
				i++
				continue
			}
			q := from + (base+2+i)%n
			ax, ay := X(p), Y(p)
			var ex, ey int32
			if on(q) {
				ex, ey = X(q), Y(q)
				i += 2
			} else {
				ex, ey = secMid(ax, X(q)), secMid(ay, Y(q))
				i++
			}
			secQuad(&out, cx, cy, ax, ay, ex, ey)
			cx, cy = ex, ey
		}
		out = append(out, [4]int32{cx, cy, sx, sy})
		from = last + 1
	}
	return out
}

func secCFF(segs *port.Cells, size, upem, ox, oy int32) [][4]int32 {
	var out [][4]int32
	at := func(i, k int32) (int32, int32) {
		return ox + secScale(cff.CzSegNum(segs, i, k), size, upem),
			oy - secScale(cff.CzSegNum(segs, i, k+1), size, upem)
	}
	open := false
	var sx, sy, cx, cy int32
	for i := int32(0); i < cff.CzSegments(segs); i++ {
		switch cff.CzSegOp(segs, i) {
		case cff.CzMoveOp():
			if open {
				out = append(out, [4]int32{cx, cy, sx, sy})
			}
			sx, sy = at(i, 4)
			cx, cy = sx, sy
			open = true
		case cff.CzLineOp():
			ex, ey := at(i, 4)
			out = append(out, [4]int32{cx, cy, ex, ey})
			cx, cy = ex, ey
		case cff.CzCurveOp():
			ax, ay := at(i, 0)
			bx, by := at(i, 2)
			ex, ey := at(i, 4)
			secCubic(&out, cx, cy, ax, ay, bx, by, ex, ey)
			cx, cy = ex, ey
		}
	}
	if open {
		out = append(out, [4]int32{cx, cy, sx, sy})
	}
	return out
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

	path := filepath.Join(repo, "test", "glyphpath", "areas.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var rows []glyphRow
	font, kind, upem := "", "", int32(0)
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		num := func(t string) float64 {
			v, _ := strconv.ParseFloat(t, 64)
			return v
		}
		switch f[0] {
		case "font":
			font, kind = f[1], f[2]
			upem = int32(num(f[3]))
		case "glyph":
			rows = append(rows, glyphRow{font, kind, upem, int32(num(f[1])),
				num(f[2]), num(f[3]), num(f[4]), num(f[5]), num(f[6]), n})
		default:
			fmt.Printf("  FAIL %s:%d: %q is not a keyword\n", path, n, f[0])
			os.Exit(1)
		}
	}
	fh.Close()

	blobs := map[string][]byte{}
	for _, p := range []string{
		filepath.Join(repo, "test", "fonts", "SubsetLatin.ttf"),
		filepath.Join(repo, "test", "fonts", "JoinOrderArabic.ttf"),
		filepath.Join(repo, "test", "cff", "SubsetLatinCFF.otf"),
	} {
		d, err := os.ReadFile(p)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		base := filepath.Base(p)
		blobs[strings.TrimSuffix(strings.TrimSuffix(base, ".ttf"),
			".otf")] = d
	}

	pts, ends := port.NewCells(), port.NewCells()
	flags, xs, ys := port.NewCells(), port.NewCells(), port.NewCells()
	st, segs := port.NewCells(), port.NewCells()
	stack, calls, cur := port.NewCells(), port.NewCells(), port.NewCells()
	edges := port.NewCells()

	drawn, segments := 0, 0
	worstArea, worstBound := 0.0, 0.0
	for _, r := range rows {
		b := blobs[r.font]
		if b == nil {
			note(fmt.Sprintf("line %d: no font %q", r.line, r.font))
			continue
		}
		for _, size := range sizes {
			if r.kind == "truetype" {
				if outline.OgOutline(b, r.gid, pts, ends, flags, xs,
					ys) != outline.OgOk() {
					note(fmt.Sprintf("%s %d (line %d): the outline would "+
						"not read", r.font, r.gid, r.line))
					break
				}
				glyphpath.GyTruetype(pts, ends, size, r.upem, 0, 0, edges)
			} else {
				if cff.CzOpen(b, st) != cff.CzOk() {
					note(fmt.Sprintf("%s (line %d): no CFF", r.font, r.line))
					break
				}
				if cff.CzGlyph(b, st, r.gid, segs, stack, calls,
					cur) != cff.CzOk() {
					note(fmt.Sprintf("%s %d (line %d): the charstring "+
						"would not run", r.font, r.gid, r.line))
					break
				}
				glyphpath.GyCff(segs, size, r.upem, 0, 0, edges)
			}
			es := edgesOf(edges)
			segments += len(es)

			// AND THE SAME EDGES A SECOND TIME. The area and the bounds
			// cannot see a contour retraced, a midpoint rounded the other
			// way or a start point taken from the wrong end; an edge list
			// can.
			var sec [][4]int32
			if r.kind == "truetype" {
				sec = secTrueType(pts, ends, size, r.upem, 0, 0)
			} else {
				sec = secCFF(segs, size, r.upem, 0, 0)
			}
			if len(sec) != len(es) {
				note(fmt.Sprintf("%s %d at %d (line %d): %d edges and the "+
					"harness drew %d", r.font, r.gid, size, r.line, len(es),
					len(sec)))
				continue
			}
			off := -1
			for i := range es {
				if es[i] != sec[i] {
					off = i
					break
				}
			}
			if off >= 0 {
				note(fmt.Sprintf("%s %d at %d (line %d): edge %d is %v and "+
					"the harness drew %v", r.font, r.gid, size, r.line, off,
					es[off], sec[off]))
				continue
			}
			pass++
			if len(es) == 0 {
				if r.twiceArea != 0 {
					note(fmt.Sprintf("%s %d (line %d): no edges but an "+
						"area of %g", r.font, r.gid, r.line, r.twiceArea))
				}
				continue
			}
			drawn++

			// EVERY CONTOUR CLOSES, checked as an equality. A run of edges
			// that chain end to start must come back to where it began
			// before a new run starts.
			runStart := es[0]
			bad := false
			for i := range es {
				last := i == len(es)-1
				breaks := last || es[i][2] != es[i+1][0] ||
					es[i][3] != es[i+1][1]
				if breaks {
					if es[i][2] != runStart[0] || es[i][3] != runStart[1] {
						note(fmt.Sprintf("%s %d at %d (line %d): a contour "+
							"ends at %d,%d and began at %d,%d", r.font,
							r.gid, size, r.line, es[i][2], es[i][3],
							runStart[0], runStart[1]))
						bad = true
						break
					}
					if !last {
						runStart = es[i+1]
					}
				}
			}
			if bad {
				continue
			}
			pass++

			// THE AREA, against a pen that integrated the curves, and THE
			// TOLERANCE IS DERIVED RATHER THAN CHOSEN. A chord across a
			// sub-arc whose control polygon is `step` long falls short of
			// it by at most step/8, and the sliver between them has area
			// at most two thirds of chord times sagitta -- so the error in
			// the whole outline is bounded by perimeter * step / 12, and
			// in TWICE the area by perimeter * step / 6. Plus one subpixel
			// per coordinate for the rounding, which is another perimeter.
			scale := float64(size*4) / float64(r.upem)
			var twice float64
			perim := 0.0
			for _, e := range es {
				twice += float64(e[0])*float64(e[3]) -
					float64(e[2])*float64(e[1])
				perim += math.Abs(float64(e[2]-e[0])) +
					math.Abs(float64(e[3]-e[1]))
			}
			want := -r.twiceArea * scale * scale // y is flipped, so is the sign
			tol := perim*float64(glyphpath.GyStep())/6 + perim + 64
			if m := math.Abs(twice-want) / tol; m > worstArea {
				worstArea = m
			}
			if math.Abs(twice-want) > tol {
				note(fmt.Sprintf("%s %d at %d (line %d): twice the area is "+
					"%.0f and should be %.0f (tolerance %.0f)", r.font,
					r.gid, size, r.line, twice, want, tol))
				continue
			}
			pass++

			// THE BOUNDS. Inside the curve's own, and reaching them to
			// within the flattening error -- a quarter of a step is the
			// most a chord falls short of the arc it replaces.
			minx, miny := es[0][0], es[0][1]
			maxx, maxy := minx, miny
			for _, e := range es {
				for _, p := range [][2]int32{{e[0], e[1]}, {e[2], e[3]}} {
					if p[0] < minx {
						minx = p[0]
					}
					if p[0] > maxx {
						maxx = p[0]
					}
					if p[1] < miny {
						miny = p[1]
					}
					if p[1] > maxy {
						maxy = p[1]
					}
				}
			}
			slack := float64(glyphpath.GyStep())/4 + 2
			// y is flipped: the font's ymax is the raster's ymin
			for _, c := range []struct {
				what       string
				got, want  float64
			}{
				{"xmin", float64(minx), r.x0 * scale},
				{"xmax", float64(maxx), r.x1 * scale},
				{"ymin", float64(miny), -r.y1 * scale},
				{"ymax", float64(maxy), -r.y0 * scale},
			} {
				if m := math.Abs(c.got-c.want) / slack; m > worstBound {
					worstBound = m
				}
				if math.Abs(c.got-c.want) > slack {
					note(fmt.Sprintf("%s %d at %d (line %d): %s is %.0f "+
						"and should be %.0f", r.font, r.gid, size, r.line,
						c.what, c.got, c.want))
					bad = true
					break
				}
			}
			if bad {
				continue
			}
			pass++
		}
	}

	// AND THE RASTERISER FILLS IT, which is the point of the item: the two
	// modules meet here or they do not meet at all. One glyph, one size,
	// and the coverage is zero outside the bounds and something inside.
	{
		b := blobs["SubsetLatin"]
		found := false
		for gid := int32(1); gid < 60 && !found; gid++ {
			if outline.OgOutline(b, gid, pts, ends, flags, xs,
				ys) != outline.OgOk() {
				continue
			}
			if port.CellsLen(ends) == 0 {
				continue
			}
			found = true
			// 48px, with the baseline 48px down so the glyph is on screen
			glyphpath.GyTruetype(pts, ends, 3072, 2048, 0, 48*256, edges)
			acc, spans := port.NewCells(), port.NewCells()
			total := int32(0)
			above := int32(0)
			for py := int32(-8); py < 60; py++ {
				raster.RaRow(edges, raster.RaNonzero(), py, 0, 64, acc,
					spans)
				for x := int32(0); x < 64; x++ {
					v := port.CellsAt(acc, x)
					total += v
					if py < 0 {
						above += v
					}
				}
			}
			if total == 0 {
				note(fmt.Sprintf("glyph %d rasterised to nothing", gid))
			} else {
				pass++
			}
			if above != 0 {
				note(fmt.Sprintf("glyph %d covers %d above the page", gid,
					above))
			} else {
				pass++
			}
		}
		if !found {
			note("no glyph with a contour in SubsetLatin")
		}
	}

	// A CONTOUR WITH NO ON-CURVE POINT AT ALL, which no font here has and
	// which is the branch a reader most easily gets wrong: the start is
	// the midpoint of the LAST and the FIRST point, and a reader that
	// assumed point zero was on the curve draws a diamond. Built by hand,
	// because the corpus cannot supply one.
	{
		p, e := port.NewCells(), port.NewCells()
		for _, c := range [][3]int32{{0, 400, 0}, {400, 0, 0}, {0, -400, 0},
			{-400, 0, 0}} {
			port.CellsPush(p, c[0])
			port.CellsPush(p, c[1])
			port.CellsPush(p, c[2])
		}
		port.CellsPush(e, 3)
		glyphpath.GyTruetype(p, e, 3072, 2048, 0, 0, edges)
		got := edgesOf(edges)
		want := secTrueType(p, e, 3072, 2048, 0, 0)
		if len(got) != len(want) {
			note(fmt.Sprintf("an all-off-curve contour drew %d edges and "+
				"the harness drew %d", len(got), len(want)))
		} else {
			bad := false
			for i := range got {
				if got[i] != want[i] {
					note(fmt.Sprintf("an all-off-curve contour differs at "+
						"edge %d: %v against %v", i, got[i], want[i]))
					bad = true
					break
				}
			}
			if !bad {
				pass++
			}
			// and it is a closed loop that does not pass through any of
			// its own control points, which is what says the midpoints
			// were taken
			if len(got) > 0 {
				if got[0][0] != got[len(got)-1][2] ||
					got[0][1] != got[len(got)-1][3] {
					note("an all-off-curve contour does not close")
				} else {
					pass++
				}
				hits := 0
				for _, g := range got {
					for _, c := range [][2]int32{{0, -600}, {600, 0},
						{0, 600}, {-600, 0}} {
						if g[0] == c[0] && g[1] == c[1] {
							hits++
						}
					}
				}
				if hits != 0 {
					note(fmt.Sprintf("an all-off-curve contour passes "+
						"through %d of its control points", hits))
				} else {
					pass++
				}
			}
		}
	}

	// AND THE SUBDIVISION RULE ITSELF, at the two ends it is bounded at: a
	// curve shorter than a step is one segment and a curve longer than the
	// cap allows is exactly the cap, however long it is.
	for _, c := range []struct{ span, want int32 }{
		{0, 1}, {1, 1}, {255, 1}, {256, 2}, {511, 2}, {512, 3},
		{glyphpath.GyStep() * (glyphpath.GyMax() - 1), glyphpath.GyMax()},
		{glyphpath.GyStep() * glyphpath.GyMax(), glyphpath.GyMax()},
		{1 << 20, glyphpath.GyMax()},
	} {
		if got := glyphpath.GyCut(c.span); got != c.want {
			note(fmt.Sprintf("a span of %d is %d segments and should be %d",
				c.span, got, c.want))
			continue
		}
		pass++
	}
	// THE DEVICE-SPACE CUBIC (D1689): an SVG or CSS path's curve and a
	// stroke's, cut at `gy-device-step` under `gy-device-max` -- the walk
	// read a second time at those constants, edge for edge, over a quarter
	// circle at radii from a pixel to past the cap; and its chords' sag
	// held to the bound the step gives (a chord whose control polygon is a
	// step long falls short of it by at most step/8) plus a subpixel of
	// rounding, or past the cap a circle's own sag at that many chords.
	for _, r := range []int32{256, 768, 2400, 9000, 77000} {
		k := r * 552 / 1000
		got := port.NewCells()
		glyphpath.GyCubicDevice(got, r, 0, r, k, k, r, 0, r)
		var want [][4]int32
		secCubicBy(&want, r, 0, r, k, k, r, 0, r, glyphpath.GyDeviceStep(), glyphpath.GyDeviceMax())
		same := port.CellsLen(got) == int32(len(want)*4)
		worst := 0.0
		for i := 0; same && i < len(want); i++ {
			for j := 0; j < 4; j++ {
				if port.CellsAt(got, int32(i*4+j)) != want[i][j] {
					same = false
				}
			}
			mx, my := float64(want[i][0]+want[i][2])/2, float64(want[i][1]+want[i][3])/2
			if sag := float64(r) - math.Hypot(mx, my); sag > worst {
				worst = sag
			}
		}
		bound := float64(glyphpath.GyDeviceStep())/8 + 1
		if n := len(want); n == int(glyphpath.GyDeviceMax()) {
			// the 0.552 control point keeps the arc within 0.03% of r
			bound = float64(r)*(1-math.Cos(math.Pi/4/float64(n))) + float64(r)*0.0003 + 1
		}
		if !same {
			note(fmt.Sprintf("a device cubic of radius %d is not the second reading's %d edges", r, len(want)))
		} else if worst > bound {
			note(fmt.Sprintf("a device cubic of radius %d sags %.2f subpixels, past %.2f", r, worst, bound))
		} else {
			pass++
		}
	}
	if glyphpath.GyStep() <= 0 || glyphpath.GyMax() <= 0 {
		note("the step or the cap is not positive")
	} else {
		pass++
	}

	fmt.Printf("  %d glyphs, %d drawn, %d edges; the worst area is %.0f%% "+
		"of its tolerance and the worst bound %.0f%%\n", len(rows), drawn,
		segments, worstArea*100, worstBound*100)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  glyphpath: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
