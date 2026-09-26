// Is a clip-path's shape where a browser puts it?
//
// css-masking-1 §5.1 and css-shapes-1 §3.1, vendored at test/clip/. The
// corpus is `test/clip/shapes.txt`, written OFFLINE by
// kin/scripts/clipcorpus.py out of Chrome's printed clipping paths -- SPEC
// §9.3 keeps Chromium out of the runtime, so the file is committed and this
// never looks for a browser.
//
// TWO SHAPES ARE COMPARED TWO WAYS. A polygon is its own points and is
// checked to the unit. A circle, an ellipse and a rounded inset are
// FLATTENED INTO CUBICS by Chrome, dozens of them, so what is asked of those
// is that every recorded point LIES ON the shape nome computes -- which pins
// the centre and the radii without either side having to agree about how an
// arc is drawn.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/clip"
	"nome/raster"
	"nome/gradient"
	"nome/port"
)

// The box the corpus is written about, in layout units. `left: 40px` puts
// the MARGIN edge there, so the border box starts a margin in.
const (
	lu      = 64
	margin  = 20 * lu
	border  = 12 * lu
	padding = 8 * lu
	boxX    = 40*lu + margin
	boxY    = 48*lu + margin
	boxW    = 160 * lu
	boxH    = 96 * lu
)

type shot struct {
	name string
	rule string
	pts  [][2]int32
	line int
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

	path := filepath.Join(repo, "test", "clip", "shapes.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	byName := map[string]shot{}
	var order []string
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if len(f) < 8 || f[0] != "case" || f[2] != "rule" || f[4] != "points" {
			fmt.Printf("  FAIL %s:%d: not a case line\n", path, n)
			os.Exit(1)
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
		one := shot{name: f[1], rule: f[3], line: n}
		for at := 7; at+1 < len(f); at += 2 {
			one.pts = append(one.pts, [2]int32{iv(at), iv(at + 1)})
		}
		byName[one.name] = one
		order = append(order, one.name)
	}

	out, work := port.NewCells(), port.NewCells()
	edges := port.NewCells()
	for _, v := range []int32{margin, margin, margin, margin,
		border, border, border, border,
		padding, padding, padding, padding} {
		port.CellsPush(edges, v)
	}

	// The reference box for a case, defaulting to the border box -- §5.1:
	// `if no <geometry-box> is given, border-box is used`.
	box := func(which int32) (int32, int32, int32, int32) {
		clip.CpBox(out, boxX, boxY, boxW, boxH, edges, which)
		return port.CellsAt(out, 0), port.CellsAt(out, 1),
			port.CellsAt(out, 2), port.CellsAt(out, 3)
	}

	// A rectangle's four corners, in the order Chrome walks them.
	rect := func(x, y, w, h int32) [][2]int32 {
		return [][2]int32{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
	}

	worst := 0
	checked := map[string]bool{}
	same := func(name string, want [][2]int32) {
		checked[name] = true
		s, got := byName[name], byName[name]
		if len(got.pts) == 0 {
			ok(false, name+": not in the corpus")
			return
		}
		if len(s.pts) != len(want) {
			ok(false, fmt.Sprintf("%s: %d points and Chrome has %d",
				name, len(want), len(s.pts)))
			return
		}
		bad := ""
		for i := range want {
			for k := 0; k < 2; k++ {
				d := int(want[i][k] - s.pts[i][k])
				if d < 0 {
					d = -d
				}
				if d > worst {
					worst = d
				}
				// TWO UNITS, a thirty-second of a pixel: Chrome writes the
				// path at the page's own scale and rounds what it prints.
				if d > 2 && bad == "" {
					bad = fmt.Sprintf("%s: point %d is %d and Chrome says"+
						" %d", name, i, want[i][k], s.pts[i][k])
				}
			}
		}
		ok(bad == "", bad)
	}

	// EVERY RECORDED POINT IS ON THE SHAPE. For the flattened ones this is
	// the whole comparison: an ellipse's own equation, asked of each point
	// Chrome drew, which pins the centre and both radii at once.
	onEllipse := func(name string, cx, cy, rx, ry int32) {
		checked[name] = true
		s := byName[name]
		if len(s.pts) == 0 {
			ok(false, name+": not in the corpus")
			return
		}
		bad, wid := "", 0.0
		for i, p := range s.pts {
			u := float64(p[0]-cx) / float64(rx)
			v := float64(p[1]-cy) / float64(ry)
			r := math.Sqrt(u*u + v*v)
			e := math.Abs(r-1) * math.Min(float64(rx), float64(ry))
			if e > wid {
				wid = e
			}
			// FOUR UNITS, a sixteenth of a pixel. A flattened arc's
			// endpoints are on the curve exactly; what is not exact is
			// Chrome's own rounding of them into the page.
			if e > 4 && bad == "" {
				bad = fmt.Sprintf("%s: point %d is %.2f units off the"+
					" ellipse", name, i, e)
			}
		}
		if int(wid) > worst {
			worst = int(wid)
		}
		ok(bad == "", bad)
	}

	bx, by, bw, bh := box(clip.CpBorder())

	// ------------------------------------------------- §3.1's inset()
	inset := func(name string, t, r, b, l int32, which int32) {
		x, y, w, h := box(which)
		clip.CpInset(out, work, x, y, w, h, t, r, b, l)
		same(name, rect(port.CellsAt(out, 0), port.CellsAt(out, 1),
			port.CellsAt(out, 2), port.CellsAt(out, 3)))
	}
	pc := func(v, of int32) int32 {
		return int32(int64(v) * int64(of) / 100)
	}
	inset("inset-one", 20*lu, 20*lu, 20*lu, 20*lu, clip.CpBorder())
	inset("inset-two", 10*lu, 25*lu, 10*lu, 25*lu, clip.CpBorder())
	inset("inset-four", 7*lu, 13*lu, 21*lu, 29*lu, clip.CpBorder())
	inset("inset-percent", pc(10, bh), pc(20, bw), pc(30, bh), pc(25, bw),
		clip.CpBorder())
	inset("box-content", 10*lu, 10*lu, 10*lu, 10*lu, clip.CpContent())
	inset("box-padding", 10*lu, 10*lu, 10*lu, 10*lu, clip.CpPadding())
	inset("box-border", 10*lu, 10*lu, 10*lu, 10*lu, clip.CpBorder())
	inset("box-margin", 10*lu, 10*lu, 10*lu, 10*lu, clip.CpMargin())
	{
		_, _, w, h := box(clip.CpPadding())
		inset("box-padding-percent", pc(25, h), pc(25, w), pc(25, h),
			pc(25, w), clip.CpPadding())
	}

	// -------------------------------------- §3.1's circle() and ellipse()
	circle := func(name string, size, r, cx, cy int32, which int32) {
		x, y, w, h := box(which)
		clip.CpCircle(out, x, y, w, h, size, r, cx, cy)
		c0, c1, rad := port.CellsAt(out, 0), port.CellsAt(out, 1),
			port.CellsAt(out, 2)
		onEllipse(name, c0, c1, rad, rad)
	}
	half := func(v int32) int32 { return v / 2 }
	circle("circle-plain", gradient.GdClosestSide(), 0, half(bw), half(bh),
		clip.CpBorder())
	circle("circle-closest", gradient.GdClosestSide(), 0, half(bw), half(bh),
		clip.CpBorder())
	circle("circle-farthest", gradient.GdFarthestSide(), 0, half(bw),
		half(bh), clip.CpBorder())
	circle("circle-length", gradient.GdExplicit(), 37*lu, half(bw), half(bh),
		clip.CpBorder())
	circle("circle-percent", gradient.GdExplicit(),
		pc(40, clip.CpAgnostic(bw, bh)), half(bw), half(bh), clip.CpBorder())
	circle("circle-at", gradient.GdExplicit(),
		pc(40, clip.CpAgnostic(bw, bh)), pc(30, bw), pc(60, bh),
		clip.CpBorder())
	circle("circle-at-length", gradient.GdExplicit(), 30*lu, 25*lu, 70*lu,
		clip.CpBorder())
	circle("circle-closest-at", gradient.GdClosestSide(), 0, pc(20, bw),
		pc(80, bh), clip.CpBorder())
	circle("circle-farthest-at", gradient.GdFarthestSide(), 0, pc(70, bw),
		pc(30, bh), clip.CpBorder())
	circle("circle-outside", gradient.GdFarthestSide(), 0, -20*lu, 120*lu,
		clip.CpBorder())
	{
		x, y, w, h := box(clip.CpContent())
		clip.CpCircle(out, x, y, w, h, gradient.GdClosestSide(), 0, half(w),
			half(h))
		onEllipse("box-content-circle", port.CellsAt(out, 0),
			port.CellsAt(out, 1), port.CellsAt(out, 2), port.CellsAt(out, 2))
		x, y, w, h = box(clip.CpMargin())
		clip.CpCircle(out, x, y, w, h, gradient.GdClosestSide(), 0, half(w),
			half(h))
		onEllipse("box-margin-circle", port.CellsAt(out, 0),
			port.CellsAt(out, 1), port.CellsAt(out, 2), port.CellsAt(out, 2))
	}

	ellipse := func(name string, size, rx, ry, cx, cy int32) {
		clip.CpEllipse(out, bx, by, bw, bh, size, rx, ry, cx, cy)
		onEllipse(name, port.CellsAt(out, 0), port.CellsAt(out, 1),
			port.CellsAt(out, 2), port.CellsAt(out, 3))
	}
	ellipse("ellipse-plain", gradient.GdClosestSide(), 0, 0, half(bw),
		half(bh))
	ellipse("ellipse-two", gradient.GdExplicit(), 45*lu, 28*lu, half(bw),
		half(bh))
	ellipse("ellipse-percent", gradient.GdExplicit(), pc(30, bw), pc(45, bh),
		half(bw), half(bh))
	ellipse("ellipse-at", gradient.GdExplicit(), pc(30, bw), pc(45, bh),
		60*lu, 40*lu)

	// ------------------------------------------------- §3.1's polygon()
	poly := func(name string, xs ...int32) {
		pairs := port.NewCells()
		for _, v := range xs {
			port.CellsPush(pairs, v)
		}
		clip.CpPolygon(out, pairs, bx, by)
		var want [][2]int32
		for i := int32(0); i+1 < port.CellsLen(out); i += 2 {
			want = append(want, [2]int32{port.CellsAt(out, i),
				port.CellsAt(out, i+1)})
		}
		same(name, want)
	}
	poly("polygon-three", 0, 0, bw, pc(25, bh), pc(60, bw), bh)
	poly("polygon-four", 20*lu, 5*lu, 150*lu, 30*lu, 120*lu, 90*lu, 8*lu,
		60*lu)
	poly("polygon-outside", -30*lu, -10*lu, 190*lu, 20*lu, bw, pc(130, bh))
	poly("polygon-star", pc(50, bw), 0, pc(61, bw), pc(35, bh), pc(98, bw),
		pc(35, bh), pc(68, bw), pc(57, bh), pc(79, bw), pc(91, bh),
		pc(50, bw), pc(70, bh), pc(21, bw), pc(91, bh), pc(32, bw),
		pc(57, bh), pc(2, bw), pc(35, bh), pc(39, bw), pc(35, bh))
	// AND THE FILL RULE TRAVELS WITH THE POINTS AND NOT IN THEM: an
	// `evenodd` polygon has the vertices it has, and the rule decides what
	// INSIDE means afterwards. The corpus records which rule Chrome wrote
	// so that the two halves stay together.
	poly("polygon-evenodd", 0, 0, bw, 0, bw, bh, 0, bh, pc(25, bw),
		pc(25, bh), pc(75, bw), pc(25, bh), pc(75, bw), pc(75, bh),
		pc(25, bw), pc(75, bh))
	{
		rules := 0
		for _, n := range []string{"polygon-three", "polygon-four",
			"polygon-star", "polygon-outside"} {
			if byName[n].rule != "nonzero" {
				rules++
			}
		}
		if byName["polygon-evenodd"].rule != "evenodd" {
			rules++
		}
		ok(rules == 0, fmt.Sprintf("a polygon's fill rule was not what was"+
			" asked for, %d times", rules))
	}

	// `ellipse(closest-side farthest-side)` MIXES THE TWO, which
	// `gd-radial` does not take as one code -- so the two radii are
	// resolved separately and handed in explicitly. That is not a gap: a
	// <radial-size> with two keywords is two sizes, and the gradient has
	// the same shape of answer.
	{
		cx, cy := pc(35, bw), pc(65, bh)
		clip.CpEllipse(out, bx, by, bw, bh, gradient.GdClosestSide(), 0, 0,
			cx, cy)
		near := port.CellsAt(out, 2)
		clip.CpEllipse(out, bx, by, bw, bh, gradient.GdFarthestSide(), 0, 0,
			cx, cy)
		far := port.CellsAt(out, 3)
		clip.CpEllipse(out, bx, by, bw, bh, gradient.GdExplicit(), near, far,
			cx, cy)
		onEllipse("ellipse-sides", port.CellsAt(out, 0),
			port.CellsAt(out, 1), port.CellsAt(out, 2), port.CellsAt(out, 3))
	}
	{
		cx, cy := pc(20, bw), pc(20, bh)
		clip.CpEllipse(out, bx, by, bw, bh, gradient.GdFarthestSide(), 0, 0,
			cx, cy)
		wide := port.CellsAt(out, 2)
		clip.CpEllipse(out, bx, by, bw, bh, gradient.GdExplicit(), wide,
			30*lu, cx, cy)
		onEllipse("ellipse-mixed", port.CellsAt(out, 0),
			port.CellsAt(out, 1), port.CellsAt(out, 2), port.CellsAt(out, 3))
	}

	// A ROUNDED INSET IS FLATTENED TOO, and its corners are
	// `border-radius` values, which `nome.radius` already answers. What is
	// checked here is the part that is this module's: the RECTANGLE the
	// corners are cut from. Every point Chrome drew is inside it, and the
	// four extremes touch its edges -- a rounded rectangle's widest points
	// are on the straight runs.
	{
		bounds := func(name string, t, r, b, l int32) {
			checked[name] = true
			s := byName[name]
			if len(s.pts) == 0 {
				ok(false, name+": not in the corpus")
				return
			}
			clip.CpInset(out, work, bx, by, bw, bh, t, r, b, l)
			x0, y0 := port.CellsAt(out, 0), port.CellsAt(out, 1)
			x1 := x0 + port.CellsAt(out, 2)
			y1 := y0 + port.CellsAt(out, 3)
			lo0, lo1, hi0, hi1 := s.pts[0][0], s.pts[0][1], s.pts[0][0],
				s.pts[0][1]
			out2 := 0
			for _, p := range s.pts {
				if p[0] < x0-2 || p[0] > x1+2 || p[1] < y0-2 ||
					p[1] > y1+2 {
					out2++
				}
				if p[0] < lo0 {
					lo0 = p[0]
				}
				if p[1] < lo1 {
					lo1 = p[1]
				}
				if p[0] > hi0 {
					hi0 = p[0]
				}
				if p[1] > hi1 {
					hi1 = p[1]
				}
			}
			near := func(a, b int32) bool {
				d := a - b
				if d < 0 {
					d = -d
				}
				return d <= 2
			}
			ok(out2 == 0 && near(lo0, x0) && near(lo1, y0) &&
				near(hi0, x1) && near(hi1, y1),
				fmt.Sprintf("%s: %d points outside its rectangle, and it"+
					" spans %d..%d by %d..%d where the inset is %d..%d by"+
					" %d..%d", name, out2, lo0, hi0, lo1, hi1, x0, x1, y0,
					y1))
		}
		bounds("inset-round", 10*lu, 20*lu, 30*lu, 15*lu)
		bounds("inset-round-two", 12*lu, 12*lu, 12*lu, 12*lu)
		bounds("inset-round-percent", 8*lu, 8*lu, 8*lu, 8*lu)
	}

	// -------------------------------- and what a browser cannot be asked
	//
	// §4.5's REDUCTION HAS NO GEOMETRY IN THE FILE. Chrome paints nothing
	// at all for an over-constrained inset, so the two cases that exercise
	// it are recorded as dropped and the rule is held here instead.
	{
		fits, collapse, share, edge := 0, 0, 0, 0
		size := int32(160 * lu)
		for near := int32(-40 * lu); near <= 220*lu; near += 641 {
			for far := int32(-40 * lu); far <= 220*lu; far += 719 {
				clip.CpInset(out, work, 0, 0, size, size, 0, far, 0, near)
				x, w := port.CellsAt(out, 0), port.CellsAt(out, 2)
				if near+far <= size {
					// It fits: the rectangle is exactly what was asked
					// for, negative insets included -- a negative inset
					// grows the shape past its box, which is a clip that
					// does not cut there.
					if x != near || w != size-near-far {
						fits++
					}
					continue
				}
				// It does not: `proportionally reduce the inset effect to
				// 100%`, and two insets reduced to sum to exactly the
				// size MEET. So the width is nothing, every time.
				if w != 0 {
					collapse++
				}
				// AND WHERE THEY MEET KEEPS THEIR RATIO, which is the
				// whole of what `proportionally` means: the specification
				// turns `inset(75% 0 50% 0)` into `inset(60% 0 40% 0)`,
				// and 60:40 is 75:50.
				want := int32(int64(near) * int64(size) / int64(near+far))
				d := x - want
				if d < 0 {
					d = -d
				}
				if d > 1 {
					share++
				}
			}
		}
		// AND THE TWO BRANCHES MEET AT THE EDGE. Insets that sum to
		// exactly the size are not over-constrained, and reducing them
		// would move them; the rule has to take the other branch there,
		// and the answers have to agree.
		for near := int32(0); near <= size; near += 577 {
			clip.CpInset(out, work, 0, 0, size, size, 0, size-near, 0, near)
			if port.CellsAt(out, 0) != near || port.CellsAt(out, 2) != 0 {
				edge++
			}
		}
		ok(fits == 0, fmt.Sprintf("an inset that fits was moved %d times",
			fits))
		ok(collapse == 0, fmt.Sprintf("an over-constrained inset left a"+
			" rectangle %d times", collapse))
		ok(share == 0, fmt.Sprintf("a reduced inset did not keep the two"+
			" shares' ratio %d times", share))
		ok(edge == 0, fmt.Sprintf("insets summing to exactly the size did"+
			" not meet %d times", edge))
	}

	// A BOX SHRUNK PAST NOTHING IS NOTHING WIDE, not a negative. A padding
	// box inside a border thicker than the box is empty, and an empty
	// rectangle is still somewhere -- a caller intersecting against it
	// needs its corner.
	{
		thick := port.NewCells()
		bad := 0
		for e := int32(0); e <= 200*lu; e += 1223 {
			port.CellsDrop(thick, 0)
			for i := 0; i < 4; i++ {
				port.CellsPush(thick, margin)
			}
			for i := 0; i < 8; i++ {
				port.CellsPush(thick, e)
			}
			for _, which := range []int32{clip.CpContent(), clip.CpPadding(),
				clip.CpBorder(), clip.CpMargin()} {
				clip.CpBox(out, boxX, boxY, boxW, boxH, thick, which)
				if port.CellsAt(out, 2) < 0 || port.CellsAt(out, 3) < 0 {
					bad++
				}
				// AND THE CORNER IS STILL WHERE THE SHRINKING PUT IT.
				if which == clip.CpContent() &&
					port.CellsAt(out, 0) != boxX+2*e {
					bad++
				}
			}
		}
		ok(bad == 0, fmt.Sprintf("a box shrunk past nothing came back"+
			" wrong %d times", bad))
	}

	// AND A TAPE TOO SHORT TO BE TWELVE EDGES IS NOT A BOX.
	{
		short := port.NewCells()
		port.CellsPush(short, 64)
		clip.CpBox(out, boxX, boxY, boxW, boxH, short, clip.CpBorder())
		ok(port.CellsLen(out) == 0,
			"a tape too short to describe a box was treated as one")
	}

	fmt.Printf("  %d of the corpus's %d shapes against Chrome, worst"+
		" difference %d units\n", len(checked), len(order), worst)

	// ------------------------------ which winding rule fills a shape (D762)
	//
	// Three specifications and one line of arithmetic. css-shapes-1 gives three
	// of the eight shape functions a `<'fill-rule'>` and five of them none;
	// `polygon()`'s omitted rule is nonzero ALWAYS and `path()`'s is nonzero
	// unless it sits in an SVG context; and css-masking-1's `clip-rule`, which
	// looks like the property those would consult, says it does not apply to
	// `<basic-shape>`s at all.
	says := ok
	nz, eo := clip.CpNonzero(), clip.CpEvenodd()
	omitted := clip.CpRuleOmitted()
	// `path` is the corpus file's name in this function, so the shape
	// functions take their own: kin's `path()` and the harness's path.
	polyFn, pathFn, shapeFn := clip.CpPolygonFn(), clip.CpPathFn(),
		clip.CpShapeFn()

	// THE TWO ENUMERATIONS MUST AGREE: `nome.clip` says which rule and
	// `nome.raster` fills by it, and they are separate modules with separate
	// constants.
	says(nz == raster.RaNonzero(), "clip and raster disagree about nonzero")
	says(eo == raster.RaEvenodd(), "clip and raster disagree about evenodd")
	says(nz != eo, "the two rules are one number")
	says(omitted != nz && omitted != eo, "an omitted rule is one of them")

	// Three functions take the argument and five do not.
	for _, fn := range []int32{polyFn, pathFn, shapeFn} {
		says(clip.CpTakesRule(fn) == 1, "a shape that takes a rule does not")
		says(clip.CpFillRule(fn, eo, 0, nz) == eo,
			"a stated evenodd was not used")
		says(clip.CpFillRule(fn, nz, 0, eo) == nz,
			"a stated nonzero was not used")
	}
	for _, fn := range []int32{clip.CpInsetFn(), clip.CpXywhFn(),
		clip.CpRectFn(), clip.CpCircleFn(), clip.CpEllipseFn()} {
		says(clip.CpTakesRule(fn) == 0, "a shape without a rule has one")
		// AND ITS ANSWER IS NONZERO WHATEVER IT IS HANDED, because the question
		// is not asked of a rectangle or an ellipse.
		says(clip.CpFillRule(fn, eo, 1, eo) == nz,
			"a shape with no fill rule was filled evenodd")
	}

	// THE TWO DEFAULTS DIFFER, which is the finding: `polygon()`'s omitted rule
	// is nonzero even in an SVG context, and `path()`'s and `shape()`'s take
	// the property there.
	says(clip.CpFillRule(polyFn, omitted, 0, eo) == nz,
		"an omitted polygon rule is not nonzero")
	says(clip.CpFillRule(polyFn, omitted, 1, eo) == nz,
		"an omitted polygon rule in SVG is not nonzero either")
	says(clip.CpDefaultsToProperty(polyFn) == 0,
		"polygon() defers to the fill-rule property")
	for _, fn := range []int32{pathFn, shapeFn} {
		says(clip.CpFillRule(fn, omitted, 0, eo) == nz,
			"an omitted path rule outside SVG is not nonzero")
		says(clip.CpFillRule(fn, omitted, 1, eo) == eo,
			"an omitted path rule in SVG does not take the property")
		says(clip.CpFillRule(fn, omitted, 1, nz) == nz,
			"and it takes the property's nonzero too")
		says(clip.CpDefaultsToProperty(fn) == 1,
			"path() and shape() do not defer to the property")
	}

	// ---------------------------- §3.1's shape() commands (D763)
	//
	// A list of path data commands in CSS words. What these cases are about is
	// WHERE EACH COMMAND ENDS, because the next command starts there -- and the
	// three frames a coordinate can be in: the reference box's top-left, the
	// command's starting point, and (for a control point) the command's end.
	// `box` is the harness's own name for the reference box's edges, so the
	// origin these cases use takes another: `corner`.
	corner := int32(1000)
	sx, sy := int32(1500), int32(2500)
	sub := int32(1200) // the current subpath's start
	endX := func(kind, mode, given int32) int32 {
		return clip.ScEndAt(kind, mode, sx, given, corner, sub,
			clip.ScMovesX(kind))
	}
	endY := func(kind, mode, given int32) int32 {
		return clip.ScEndAt(kind, mode, sy, given, corner, sub,
			clip.ScMovesY(kind))
	}
	// `to` is from the BOX's top-left and `by` is from the START.
	for _, kind := range []int32{clip.ScMove(), clip.ScLine(), clip.ScCurve(),
		clip.ScSmooth(), clip.ScArc()} {
		says(endX(kind, clip.ScTo(), 300) == corner+300,
			"a `to` command does not end at the box's corner plus the pair")
		says(endX(kind, clip.ScBy(), 300) == sx+300,
			"a `by` command does not end at its start plus the pair")
		says(endY(kind, clip.ScTo(), 300) == corner+300, "and on the y axis too")
		says(endY(kind, clip.ScBy(), 300) == sy+300, "and relatively too")
	}
	// `hline` KEEPS THE Y AND `vline` KEEPS THE X, which is their whole
	// difference from `line`.
	says(endX(clip.ScHline(), clip.ScBy(), 300) == sx+300,
		"an hline does not move x")
	says(endY(clip.ScHline(), clip.ScBy(), 300) == sy,
		"an hline moved y")
	says(endY(clip.ScVline(), clip.ScTo(), 300) == corner+300,
		"a vline does not move y")
	says(endX(clip.ScVline(), clip.ScTo(), 300) == sx,
		"a vline moved x")
	says(clip.ScMovesX(clip.ScVline()) == 0 && clip.ScMovesY(clip.ScHline()) == 0,
		"the axis table disagrees with itself")
	// EIGHT COMMANDS ARE EIGHT NUMBERS, all under the count -- the fold
	// switches on them, so a collision would silently give one command
	// another's geometry.
	seen := map[int32]bool{}
	for _, kind := range []int32{clip.ScMove(), clip.ScLine(), clip.ScClose(),
		clip.ScHline(), clip.ScVline(), clip.ScCurve(), clip.ScSmooth(),
		clip.ScArc()} {
		says(!seen[kind], "two commands share a number")
		says(kind >= 0 && kind < clip.ScCommands(),
			"a command is outside the count")
		seen[kind] = true
	}
	says(clip.ScTo() != clip.ScBy(), "`to` and `by` are one mode")
	says(clip.ScFromStart() != clip.ScFromEnd() &&
		clip.ScFromEnd() != clip.ScFromOrigin() &&
		clip.ScFromStart() != clip.ScFromOrigin(),
		"two control-point frames share a number")
	// `close` RETURNS TO THE SUBPATH'S START, whatever it is handed.
	says(endX(clip.ScClose(), clip.ScTo(), 999) == sub,
		"close does not return to the subpath's start")
	says(endY(clip.ScClose(), clip.ScBy(), 999) == sub, "on either axis")

	// A CONTROL POINT'S FRAME IS ITS OWN. An absolute command's control point
	// is a `<position>` in the box; a relative command's defaults to the
	// SEGMENT'S START and may say `from end` or `from origin` instead.
	end := int32(4000)
	says(clip.ScControlAt(clip.ScTo(), clip.ScFromStart(), 300, sx, end, corner) ==
		corner+300, "an absolute command's control point is not in the box")
	says(clip.ScControlAt(clip.ScBy(), clip.ScFromStart(), 300, sx, end, corner) ==
		sx+300, "a relative control point is not from the start")
	says(clip.ScControlAt(clip.ScBy(), clip.ScFromEnd(), 300, sx, end, corner) ==
		end+300, "`from end` is not from the end")
	says(clip.ScControlAt(clip.ScBy(), clip.ScFromOrigin(), 300, sx, end, corner) ==
		corner+300, "`from origin` is not from the box")
	// AND THE THREE FRAMES ARE THREE DIFFERENT ANSWERS for one pair, which is
	// what makes the default worth stating.
	says(clip.ScControlAt(clip.ScBy(), clip.ScFromStart(), 300, sx, end, corner) !=
		clip.ScControlAt(clip.ScBy(), clip.ScFromEnd(), 300, sx, end, corner),
		"start and end give the same control point")

	// A `smooth` WITH NO CONTROL POINT REFLECTS, and takes the start itself
	// where there is nothing to reflect.
	says(clip.ScSmoothControl(1, sx, sx-400) == sx+400,
		"a smooth control point is not the reflection")
	says(clip.ScSmoothControl(1, sx, sx+400) == sx-400, "in either direction")
	says(clip.ScSmoothControl(1, sx, sx) == sx,
		"a control point on the start reflects to itself")
	says(clip.ScSmoothControl(0, sx, sx-400) == sx,
		"a smooth after a line does not start where it begins")

	// ------------------------------- and what the vendored specs say
	for _, c := range []struct {
		file string
		says string
	}{
		// The three grammars with a fill rule, and two without.
		{"test/clip/css-shapes-1.html", "<polygon()>=polygon(<'fill-rule'>?"},
		{"test/clip/css-shapes-1.html", "<path()>=path(<'fill-rule'>?,<string>)"},
		{"test/clip/css-shapes-1.html", "<shape()>=shape(<'fill-rule'>?from"},
		{"test/clip/css-shapes-1.html", "<inset()>=inset(<length-percentage>{1,4}"},
		{"test/clip/css-shapes-1.html", "<circle()>=circle(<radial-size>?"},
		// The two defaults, and the change log that says the difference is
		// deliberate.
		{"test/clip/css-shapes-1.html", "Defaultstononzeroifomitted."},
		{"test/clip/css-shapes-1.html",
			"Defaultstononzeroifomitted,unlessthefunctionisbeingusedina" +
				"contextsuchasSVGshapeswherethefill-rulepropertyisrelevant"},
		{"test/clip/css-shapes-1.html", "Changedfill-ruledefaultforpath()inSVGshapes"},
		// And clip-rule's refusal.
		{"test/clip/css-masking-1.html",
			"Theclip-rulepropertydoesnotapplyto<basic-shape>s"},
		{"test/clip/css-masking-1.html",
			"Theclip-rulepropertyonlyappliestographicselementsthatare" +
				"containedwithinaclipPathelement"},
		{"test/clip/css-masking-1.html",
			"becausetheclip-ruleisspecifiedonthereferencingelement,noton" +
				"theobjectdefiningtheclippingshape"},
		// §3.1's shape() grammar and its two frames (D763).
		{"test/clip/css-shapes-1.html",
			"<shape-command>=<move-command>|<line-command>|close"},
		{"test/clip/css-shapes-1.html",
			"<command-end-point>=[to<position>|by<coordinate-pair>]"},
		{"test/clip/css-shapes-1.html",
			"toindicatesthatany<coordinate-pair>sinthecommandarerelativeto" +
				"thetop-leftcornerofthereferencebox"},
		{"test/clip/css-shapes-1.html",
			"byindicatesthatthe<coordinate-pair>sarerelativetothe" +
				"command'sstartingpoint"},
		{"test/clip/css-shapes-1.html",
			"Ifsuchcomponentisnotprovided,the<coordinate-pair>is" +
				"relativetothesegment'sstart"},
		{"test/clip/css-shapes-1.html",
			"thereflectionofthepreviouscurve'ssecondcontrolpoint"},
		{"test/clip/css-shapes-1.html",
			"Eachcommand'sstartingpointisthepreviouscommand'sendingpoint"},
	} {
		raw, err := os.ReadFile(filepath.Join(repo, c.file))
		if err != nil {
			says(false, "the vendored "+c.file+" is missing")
			continue
		}
		flat := strings.Join(strings.Fields(stripTags(string(raw))), "")
		short := c.says
		if len(short) > 44 {
			short = short[:44] + "..."
		}
		says(strings.Contains(flat, c.says),
			c.file+" no longer says `"+short+"`")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  clip: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}


// stripTags is the crudest possible HTML reader and is enough: the sentences
// these gates look for are prose, and the tags around them become spaces which
// the squeeze then removes.
//
// AND IT UNESCAPES FIVE ENTITIES, which the grammars need: a specification that
// writes `<polygon()>` writes it as `&lt;polygon()&gt;`, so a reader that only
// dropped tags would find no grammar at all.
func stripTags(in string) string {
	out := make([]byte, 0, len(in))
	depth := 0
	for i := 0; i < len(in); i++ {
		switch in[i] {
		case '<':
			depth++
			out = append(out, ' ')
		case '>':
			// A `>` WITH NO TAG OPEN IS A CHARACTER, which the grammars need:
			// a specification writes `&lt;inset()>` -- the `<` escaped and the
			// `>` not -- so a reader that ate every `>` would lose the end of
			// every production it was looking for.
			if depth > 0 {
				depth--
				out = append(out, ' ')
			} else {
				out = append(out, '>')
			}
		default:
			if depth == 0 {
				out = append(out, in[i])
			}
		}
	}
	return unescape(string(out))
}

// unescape turns the five entities a specification's grammars are written with
// back into the characters they stand for. `&amp;` is done LAST, because doing
// it first would turn `&amp;lt;` into `<`.
func unescape(in string) string {
	// AND A CURLY APOSTROPHE IS AN APOSTROPHE. A specification writes
	// `the command’s starting point` with U+2019, so a needle typed with a
	// plain `'` would never match a possessive -- which is most of the
	// sentences worth quoting.
	for _, p := range [][2]string{{"&lt;", "<"}, {"&gt;", ">"},
		{"&quot;", "\""}, {"&#39;", "'"}, {"&#x27;", "'"},
		{"\u2019", "'"}, {"\u2018", "'"}, {"&#8217;", "'"},
		{"&amp;", "&"}} {
		in = strings.ReplaceAll(in, p[0], p[1])
	}
	return in
}
