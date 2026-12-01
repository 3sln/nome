// Where is a float area, where it is not a rectangle?
//
// css-shapes-1 §1.3 and §2, vendored at test/clip/css-shapes-1.html.
//
// THE ORACLE IS THE SHAPE'S OWN EQUATION. A band query claims one thing: over
// a block range, the shape reaches no further than this and no less far. So
// every case below walks the rows of the band, computes the shape's extent at
// each row from its definition -- an ellipse's `x = cx +/- rx sqrt(1 - dy^2 /
// ry^2)` in floating point, a polygon's edges by interpolation -- and asks
// whether the band CONTAINS every row and EXCEEDS none of them by more than
// the outward rounding the module promises. That is stronger than a corpus of
// expected numbers, and it is why this gate has none.
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/csstokens"
	"nome/cssvalues"
	"nome/exclusion"
	"nome/floats"
	"nome/port"
	"nome/radius"
)

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	says := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	out := port.NewCells()
	aux := port.NewCells()
	pts := port.NewCells()
	band := func() (int32, int32, bool) {
		if port.CellsLen(out) < 2 {
			return 0, 0, false
		}
		return port.CellsAt(out, 0), port.CellsAt(out, 1), true
	}

	// ------------------------------------------------- the two arithmetics
	//
	// A CEILING AND NOT A FLOOR, which is the module's whole rounding policy
	// and the one thing a caller cannot check for itself.
	for n := int64(0); n <= 400; n++ {
		r := exclusion.ExCeilRoot(n)
		says(int64(r)*int64(r) >= n, "a ceiling root squared below its input")
		says(r == 0 || int64(r-1)*int64(r-1) < n,
			"a ceiling root was not the smallest such integer")
	}
	says(exclusion.ExCeilRoot(0) == 0, "the root of nothing is not nothing")
	says(exclusion.ExCeilRoot(-9) == 0, "a negative had a root")
	says(exclusion.ExCeilRoot(144) == 12, "an exact root was rounded up")
	says(exclusion.ExCeilRoot(145) == 13, "an inexact root was rounded down")
	for a := int64(-50); a <= 50; a++ {
		for _, b := range []int32{1, 3, 7, -5} {
			q := exclusion.ExCeilDiv(a, b)
			f := float64(a) / float64(b)
			// Away from zero, which is a ceiling for a positive quotient and
			// a floor for a negative one -- the same rule `round-div` uses
			// for its halves, in the direction a band needs.
			want := int32(math.Trunc(f))
			if f != math.Trunc(f) {
				if f > 0 {
					want++
				} else {
					want--
				}
			}
			says(q == want, fmt.Sprintf("%d/%d rounded to %d and not %d",
				a, b, q, want))
		}
	}
	says(exclusion.ExCeilDiv(7, 0) == 0, "a division by nothing answered")

	// --------------------------------------------------- what a band covers
	//
	// STRICT AT BOTH ENDS, and empty where the shape has no height -- §2's
	// horizontal line and `fl-overlaps`' zero-height float in one test. The
	// gate asserts the two modules agree, because the agreement is the seam:
	// a shape and a rectangle answer the same question.
	for from := int32(-20); from <= 60; from += 7 {
		for to := from; to <= from+40; to += 11 {
			for _, ext := range [][2]int32{{0, 0}, {0, 30}, {10, 10},
				{30, 0}, {-10, 5}, {20, 50}} {
				port.CellsDrop(aux, 0)
				port.CellsPush(aux, floats.FlSideStart())
				port.CellsPush(aux, 0)
				port.CellsPush(aux, 100)
				port.CellsPush(aux, ext[0])
				port.CellsPush(aux, ext[1])
				says(exclusion.ExCovers(from, to, ext[0], ext[1]) ==
					floats.FlOverlaps(aux, 0, from, to),
					"a shape and a float disagree about what a band covers")
			}
		}
	}
	says(exclusion.ExCovers(0, 10, 5, 5) == 0,
		"a shape of no height covered a band")
	says(exclusion.ExCovers(0, 10, 10, 20) == 0,
		"a shape starting where the band ends covered it")
	says(exclusion.ExCovers(10, 20, 0, 10) == 0,
		"a shape ending where the band begins covered it")
	says(exclusion.ExCovers(10, 20, 9, 11) == 1,
		"a shape reaching one unit into the band did not cover it")
	// AND THE NEAREST POINT OF A BAND IS INSIDE IT, with the band closed at
	// both ends so a curve cannot poke into its own last row.
	says(exclusion.ExNearest(10, 20, 15) == 15, "a centre inside the band moved")
	says(exclusion.ExNearest(10, 20, 4) == 10, "a centre above the band")
	says(exclusion.ExNearest(10, 20, 44) == 20, "a centre below the band")

	// ----------------------------------------- a rectangle, and its two lines
	//
	// A VERTICAL LINE NARROWS AND A HORIZONTAL LINE DOES NOT, which is §2's
	// asymmetry and the case a reader would call degenerate.
	says(exclusion.ExRectBand(out, 0, 10, 0, 100, 40, 40) == 1,
		"a vertical line is not a float area")
	if s, e, ok := band(); ok {
		says(s == 40 && e == 40, "a vertical line is not where it was put")
	}
	says(exclusion.ExRectBand(out, 0, 10, 50, 50, 0, 100) == 0,
		"a horizontal line is a float area")
	says(port.CellsLen(out) == 0, "an empty float area left a band behind")
	says(exclusion.ExRectBand(out, 0, 10, 0, 100, 20, 80) == 1,
		"a rectangle overlapping the band answered nothing")
	if s, e, ok := band(); ok {
		says(s == 20 && e == 80, "a rectangle's band is not its own extent")
	}
	// AND IT DOES NOT MOVE WITH THE BAND, which is why a float's row could
	// hold two numbers for its whole height.
	for from := int32(0); from < 100; from += 9 {
		exclusion.ExRectBand(out, from, from+5, 0, 100, 20, 80)
		s, e, ok := band()
		says(ok && s == 20 && e == 80, "a rectangle's band moved")
	}

	// ------------------------------------------ a circle and an ellipse
	//
	// THE ORACLE IS THE EQUATION. For every band, every row's true extent
	// must lie inside the band's answer, and the answer must not exceed the
	// widest row by more than the outward rounding.
	type shape struct {
		cb, ci, rb, ri int32
	}
	for _, sh := range []shape{{3000, 1500, 1700, 1700}, {3000, 1500, 1700, 900},
		{3000, 1500, 900, 1700}, {0, 0, 64, 64}, {500, -200, 311, 37}} {
		for from := sh.cb - sh.rb - 200; from <= sh.cb+sh.rb+200; from += 97 {
			for _, h := range []int32{1, 64, 313} {
				to := from + h
				got := exclusion.ExEllipseBand(out, from, to, sh.cb, sh.ci,
					sh.rb, sh.ri)
				// The true extent, row by row, in floating point.
				worst := -1.0
				for y := from; y <= to; y++ {
					dy := math.Abs(float64(y) - float64(sh.cb))
					if dy > float64(sh.rb) {
						continue
					}
					half := float64(sh.ri) *
						math.Sqrt(1-(dy*dy)/(float64(sh.rb)*float64(sh.rb)))
					if half > worst {
						worst = half
					}
				}
				if worst < 0 {
					says(got == 0, "an ellipse that misses a band answered")
					continue
				}
				s, e, ok := band()
				if got == 0 {
					// Only legitimate where the true extent is nothing at
					// every row -- a tangent band.
					says(worst < 1e-9, "an ellipse in the band answered nothing")
					continue
				}
				says(ok, "an ellipse answered without a band")
				says(float64(s) <= float64(sh.ci)-worst+1e-9 &&
					float64(e) >= float64(sh.ci)+worst-1e-9,
					fmt.Sprintf("an ellipse's band understates it by %.3f",
						worst-float64(e-s)/2))
				says(float64(e-s)/2 <= worst+1.0000001,
					fmt.Sprintf("an ellipse's band overstates it: %d for %.3f",
						(e-s)/2, worst))
				// And it is centred, whatever the rounding.
				says(int64(s)+int64(e) == 2*int64(sh.ci),
					"an ellipse's band is not centred on it")
			}
		}
	}
	// A CIRCLE IS THE ELLIPSE WITH ONE RADIUS, by construction and not by
	// comparison -- but the gate compares anyway, because `circle()` is
	// defined that way in §3.1 and a copy would be a second place to differ.
	for from := int32(-2000); from <= 8000; from += 311 {
		exclusion.ExCircleBand(out, from, from+100, 3000, 1500, 1700)
		cs, ce, cok := band()
		exclusion.ExEllipseBand(aux, from, from+100, 3000, 1500, 1700, 1700)
		es, ee := int32(0), int32(0)
		eok := port.CellsLen(aux) >= 2
		if eok {
			es, ee = port.CellsAt(aux, 0), port.CellsAt(aux, 1)
		}
		says(cok == eok && cs == es && ce == ee,
			"a circle is not the ellipse with one radius")
	}
	// A RADIUS OF NOTHING IS AN EMPTY FLOAT AREA, and an inline radius of
	// nothing is a vertical line that still narrows.
	says(exclusion.ExCircleBand(out, 0, 10, 5, 5, 0) == 0,
		"a circle of no radius is a float area")
	says(exclusion.ExEllipseBand(out, 0, 100, 50, 20, 40, 0) == 1,
		"an ellipse of no inline radius is not a vertical line")
	if s, e, ok := band(); ok {
		says(s == 20 && e == 20, "a vertical ellipse is not where it was put")
	}
	says(exclusion.ExEllipseBand(out, 0, 100, 50, 20, 0, 40) == 0,
		"an ellipse of no block radius is a float area")
	says(exclusion.ExEllipseBand(out, 0, 100, 50, 20, 40, -3) == 0,
		"a negative radius was drawn")
	// AND A RADIUS OF MINUS ONE IS NEGATIVE TOO, which a guard written as
	// `less than minus one` would let through -- and a negative half-width
	// gives a band whose start is past its end, which no reader checks.
	says(exclusion.ExEllipseBand(out, 0, 100, 50, 20, 40, -1) == 0,
		"a radius of minus one was drawn")

	// -------------------------------- a box with corner shaping (§5)
	//
	// THE ORACLE IS THE EQUATION AGAIN: a rounded box's edge at a row is the
	// straight edge except inside a corner, where it is that corner's quarter
	// ellipse. The band must contain every row and exceed the widest by no
	// more than a unit.
	roundBox := func(radii [8]int32, from, to, bs, be, is, ie int32) (int32, int32, bool) {
		port.CellsDrop(pts, 0)
		for _, r := range radii {
			port.CellsPush(pts, r)
		}
		got := exclusion.ExRoundBand(out, pts, from, to, bs, be, is, ie)
		if got == 0 {
			return 0, 0, false
		}
		return port.CellsAt(out, 0), port.CellsAt(out, 1), true
	}
	// The edge of a rounded box at one row, in floating point: `inset` is
	// nothing outside the two corners of that side.
	edgeAt := func(across, down, into float64) float64 {
		if across <= 0 || down <= 0 || into >= down {
			return 0
		}
		dy := down - into
		return across - across*math.Sqrt(1-(dy*dy)/(down*down))
	}
	for _, radii := range [][8]int32{
		{0, 0, 0, 0, 0, 0, 0, 0},
		{640, 640, 640, 640, 640, 640, 640, 640},
		{1280, 320, 0, 0, 640, 1280, 320, 640},
		{2560, 2560, 100, 100, 0, 0, 3200, 1600},
	} {
		bs, be, is, ie := int32(1000), int32(9000), int32(500), int32(6500)
		for from := bs - 300; from <= be+300; from += 137 {
			for _, h := range []int32{1, 64, 640} {
				to := from + h
				s, e, ok := roundBox(radii, from, to, bs, be, is, ie)
				// The true widest extent over the rows of the band.
				wideS, wideE := math.Inf(1), math.Inf(-1)
				rows := 0
				for y := from; y <= to; y++ {
					if y < bs || y > be {
						continue
					}
					rows++
					near := edgeAt(float64(radii[0]), float64(radii[1]),
						float64(y-bs))
					far := edgeAt(float64(radii[6]), float64(radii[7]),
						float64(be-y))
					wideS = math.Min(wideS, float64(is)+math.Max(near, far))
					nearE := edgeAt(float64(radii[2]), float64(radii[3]),
						float64(y-bs))
					farE := edgeAt(float64(radii[4]), float64(radii[5]),
						float64(be-y))
					wideE = math.Max(wideE, float64(ie)-math.Max(nearE, farE))
				}
				if rows == 0 || from >= be || to <= bs {
					says(!ok, "a rounded box outside the band answered")
					continue
				}
				says(ok, "a rounded box in the band answered nothing")
				if !ok {
					continue
				}
				says(float64(s) <= wideS+1e-9,
					fmt.Sprintf("a rounded box's start understates it: %d for"+
						" %.3f", s, wideS))
				says(float64(s) >= wideS-1.0000001,
					fmt.Sprintf("a rounded box's start overstates it: %d for"+
						" %.3f", s, wideS))
				says(float64(e) >= wideE-1e-9,
					fmt.Sprintf("a rounded box's end understates it: %d for"+
						" %.3f", e, wideE))
				says(float64(e) <= wideE+1.0000001,
					fmt.Sprintf("a rounded box's end overstates it: %d for"+
						" %.3f", e, wideE))
			}
		}
	}
	// AND TWO CORNERS THAT CROSS ARE AN EMPTY BAND AND NOT AN INVERTED ONE.
	// §4.5's reduction keeps the radii on one side from summing past it, so
	// this is a caller that skipped `rd-used` -- and a reader handed two
	// numbers cannot be expected to check their order.
	if s, e, ok := roundBox([8]int32{4000, 3000, 4000, 3000, 0, 0, 0, 0},
		1000, 1001, 1000, 9000, 500, 6500); ok {
		says(false, fmt.Sprintf("two crossed corners gave a band of %d..%d",
			s, e))
	} else {
		says(true, "")
	}

	// AND A HALF-WIDTH IS ASKED DIRECTLY TOO, because a corner asks it with
	// its radii the other way round from an ellipse band: a negative inline
	// radius has no half-width, and a squaring would hand one back.
	says(exclusion.ExEllipseHalf(1000, -1, 0) == 0,
		"a negative inline radius has a half-width")
	says(exclusion.ExEllipseHalf(1000, -800, 500) == 0,
		"a negative inline radius has a half-width at a row")
	says(exclusion.ExEllipseHalf(1000, 0, 500) == 0,
		"an inline radius of nothing has a half-width")
	says(exclusion.ExEllipseHalf(0, 800, 0) == 0,
		"a block radius of nothing has a half-width")
	says(exclusion.ExEllipseHalf(-1000, 800, 0) == 0,
		"a negative block radius has a half-width")
	says(exclusion.ExEllipseHalf(1000, 800, 0) == 800,
		"a half-width at the centre is not the whole radius")
	says(exclusion.ExEllipseHalf(1000, 800, 1000) == 0,
		"a half-width at the edge is not nothing")
	says(exclusion.ExEllipseHalf(1000, 800, 1200) == 0,
		"a half-width outside the ellipse is not nothing")

	// NO RADII IS A RECTANGLE, exactly -- so `shape-outside: margin-box` on a
	// square-cornered float is the float area it already had.
	for from := int32(800); from <= 9200; from += 211 {
		port.CellsDrop(pts, 0)
		gotRound := exclusion.ExRoundBand(out, pts, from, from+100,
			1000, 9000, 500, 6500)
		rs, re := int32(-1), int32(-1)
		if port.CellsLen(out) >= 2 {
			rs, re = port.CellsAt(out, 0), port.CellsAt(out, 1)
		}
		gotRect := exclusion.ExRectBand(aux, from, from+100, 1000, 9000,
			500, 6500)
		xs, xe := int32(-1), int32(-1)
		if port.CellsLen(aux) >= 2 {
			xs, xe = port.CellsAt(aux, 0), port.CellsAt(aux, 1)
		}
		says(gotRound == gotRect && rs == xs && re == xe,
			"a box with no radii is not a rectangle")
	}
	// AND THE MIDDLE OF A ROUNDED BOX IS ITS WHOLE WIDTH, which is the case a
	// minimum over the two corners would get wrong: at a row in the middle,
	// each corner answers `no inset` and the band must be the straight edges.
	if s, e, ok := roundBox([8]int32{1280, 1280, 1280, 1280, 1280, 1280,
		1280, 1280}, 4000, 4100, 1000, 9000, 500, 6500); ok {
		says(s == 500 && e == 6500,
			"the straight part of a rounded box is not its whole width")
	} else {
		says(false, "the middle of a rounded box answered nothing")
	}
	// A BAND INSIDE ONE CORNER IS NARROWED BY THAT CORNER AND NOT BY THE
	// OTHER, which is the same case from the other side: the far corner
	// answers nothing there and must not win.
	if s, e, ok := roundBox([8]int32{1280, 1280, 0, 0, 0, 0, 0, 0},
		1000, 1001, 1000, 9000, 500, 6500); ok {
		says(s > 500+1000, "a band at the very corner was not narrowed")
		says(e == 6500, "a corner on one side narrowed the other")
	} else {
		says(false, "a band at a rounded corner answered nothing")
	}
	// AND §5'S FOUR SENTENCES ARE css-backgrounds-3's OWN RULES, which
	// `nome.radius` already implements -- the point of asserting it here is
	// that a second specification restating a rule must not become a second
	// implementation of it.
	for r := int32(0); r <= 4000; r += 137 {
		for m := int32(-2000); m <= 4000; m += 211 {
			// `If the ratio of border-radius/margin is 1 or more, or margin
			// is negative or zero, then the margin box corner radius is
			// max(border-radius + margin, 0). If the ratio ... is less than
			// 1, and margin is positive, then ... border-radius + margin *
			// (1 + (ratio-1)^3)`.
			want := 0.0
			if m <= 0 || (m > 0 && float64(r)/float64(m) >= 1) {
				want = math.Max(float64(r)+float64(m), 0)
			} else {
				ratio := float64(r) / float64(m)
				want = float64(r) + float64(m)*(1+math.Pow(ratio-1, 3))
			}
			var got int32
			if m < 0 {
				got = radius.RdInner(r, -m)
			} else {
				got = radius.RdGrow(r, m)
			}
			says(math.Abs(float64(got)-want) <= 1,
				fmt.Sprintf("§5's margin-box radius is %d and not %.2f"+
					" (r=%d m=%d)", got, want, r, m))
		}
	}
	for r := int32(0); r <= 4000; r += 311 {
		for bw := int32(0); bw <= 2000; bw += 197 {
			for pad := int32(0); pad <= 2000; pad += 397 {
				// `content-box: each corner radius of this box is the larger
				// of 0 or border-radius - border-width - padding`, and
				// `padding-box ... the inside of the border`.
				says(radius.RdInner(r, bw) ==
					int32(math.Max(0, float64(r-bw))),
					"§5's padding-box radius is not the inner one")
				says(radius.RdInner(radius.RdInner(r, bw), pad) ==
					int32(math.Max(0, float64(r-bw-pad))),
					"§5's content-box radius is not two steps inwards")
			}
		}
	}

	// ----------------------------------------- §6.3's shape-margin
	//
	// A SWEEPING DISC, and the oracle is the sweep itself: the expanded
	// shape's extent at a row is the widest of the base shape's extents at
	// every row within the margin, each grown by the disc's own half-width
	// there. That brute force is what the closed form has to agree with.
	marginBand := func(radii [8]int32, from, to, bs, be, is, ie, m int32) (int32, int32, bool) {
		port.CellsDrop(pts, 0)
		for _, r := range radii {
			port.CellsPush(pts, r)
		}
		got := exclusion.ExMarginBand(out, aux, pts, from, to, bs, be, is,
			ie, m)
		if got == 0 {
			return 0, 0, false
		}
		return port.CellsAt(out, 0), port.CellsAt(out, 1), true
	}
	// The base shape's own edge at a row, for a box with radii.
	boxEdges := func(radii [8]int32, bs, be, is, ie, y int32) (float64, float64, bool) {
		if y < bs || y > be {
			return 0, 0, false
		}
		near := edgeAt(float64(radii[0]), float64(radii[1]), float64(y-bs))
		far := edgeAt(float64(radii[6]), float64(radii[7]), float64(be-y))
		nearE := edgeAt(float64(radii[2]), float64(radii[3]), float64(y-bs))
		farE := edgeAt(float64(radii[4]), float64(radii[5]), float64(be-y))
		return float64(is) + math.Max(near, far),
			float64(ie) - math.Max(nearE, farE), true
	}
	// CIRCULAR CORNERS ONLY, which is what the module refuses to guess at:
	// these three sets are square, uniform and mixed-but-circular.
	for _, radii := range [][8]int32{
		{0, 0, 0, 0, 0, 0, 0, 0},
		{640, 640, 640, 640, 640, 640, 640, 640},
		{1280, 1280, 0, 0, 640, 640, 320, 320},
	} {
		bs, be, is, ie := int32(1000), int32(9000), int32(500), int32(6500)
		for _, m := range []int32{0, 64, 320, 1280} {
			for from := bs - m - 200; from <= be+m+200; from += 311 {
				to := from + 64
				gs, ge, ok := marginBand(radii, from, to, bs, be, is, ie, m)
				// The sweep, row by row and disc offset by disc offset.
				wideS, wideE := math.Inf(1), math.Inf(-1)
				for y := from; y <= to; y++ {
					for dy := -m; dy <= m; dy++ {
						es, ee, in := boxEdges(radii, bs, be, is, ie, y+dy)
						if !in {
							continue
						}
						grow := math.Sqrt(float64(m)*float64(m) -
							float64(dy)*float64(dy))
						wideS = math.Min(wideS, es-grow)
						wideE = math.Max(wideE, ee+grow)
					}
				}
				if math.IsInf(wideS, 1) {
					says(!ok, "an expanded box outside the band answered")
					continue
				}
				says(ok, "an expanded box in the band answered nothing")
				if !ok {
					continue
				}
				// The closed form may not be NARROWER than the sweep, and may
				// exceed it only by the outward rounding.
				says(float64(gs) <= wideS+1e-9,
					fmt.Sprintf("a margin's band understates the sweep:"+
						" %d for %.3f (m=%d)", gs, wideS, m))
				says(float64(ge) >= wideE-1e-9,
					fmt.Sprintf("a margin's band understates the sweep:"+
						" %d for %.3f (m=%d)", ge, wideE, m))
				says(float64(gs) >= wideS-1.0000001 &&
					float64(ge) <= wideE+1.0000001,
					fmt.Sprintf("a margin's band overstates the sweep:"+
						" %d..%d for %.3f..%.3f (m=%d)", gs, ge, wideS,
						wideE, m))
			}
		}
	}
	// A MARGIN OF NOTHING IS THE SHAPE ITSELF.
	for from := int32(900); from <= 9100; from += 411 {
		a, b, ok := marginBand([8]int32{640, 640, 640, 640, 640, 640, 640, 640},
			from, from+64, 1000, 9000, 500, 6500, 0)
		c, d, ok2 := roundBox([8]int32{640, 640, 640, 640, 640, 640, 640, 640},
			from, from+64, 1000, 9000, 500, 6500)
		says(ok == ok2 && a == c && b == d,
			"a margin of nothing changed the shape")
	}
	// AND AN ELLIPTICAL CORNER IS REFUSED RATHER THAN APPROXIMATED, because
	// the offset of a quarter ellipse is not a quarter ellipse.
	_, _, okEll := marginBand([8]int32{1280, 320, 0, 0, 0, 0, 0, 0},
		2000, 2064, 1000, 9000, 500, 6500, 320)
	says(!okEll, "a box with an elliptical corner took a margin")
	port.CellsDrop(pts, 0)
	says(exclusion.ExMarginCircular(pts) == 1,
		"a square-cornered box is not circular")
	for _, r := range []int32{640, 640, 320, 320, 0, 0, 1280, 1280} {
		port.CellsPush(pts, r)
	}
	says(exclusion.ExMarginCircular(pts) == 1,
		"four circular corners are not circular")
	port.CellsDrop(pts, 0)
	for _, r := range []int32{640, 640, 320, 321, 0, 0, 1280, 1280} {
		port.CellsPush(pts, r)
	}
	says(exclusion.ExMarginCircular(pts) == 0,
		"one corner off by a unit is still circular")

	// AND A NEGATIVE MARGIN IS REFUSED, because §6.3 `takes only non-negative
	// values` -- a shrinking sweep is a different geometry that can
	// disconnect a shape.
	_, _, ok := marginBand([8]int32{0, 0, 0, 0, 0, 0, 0, 0},
		2000, 2064, 1000, 9000, 500, 6500, -64)
	says(!ok, "a negative shape-margin was swept")
	says(exclusion.ExMarginRadius(300, -64) == 300,
		"a negative margin changed a radius")

	// A SQUARE CORNER BECOMES A QUARTER CIRCLE OF EXACTLY THE MARGIN, which
	// is where §6.3 and css-backgrounds-3 part company: `rd-grow` sharpens a
	// corner smaller than the amount by `1 + (r-1)^3` so that a square corner
	// stays square, and a sweeping disc does the opposite.
	says(exclusion.ExMarginRadius(0, 640) == 640,
		"a swept square corner is not a quarter circle of the margin")
	says(radius.RdGrow(0, 640) == 0,
		"css-backgrounds-3 rounded a square corner after all")
	says(exclusion.ExMarginRadius(0, 640) != radius.RdGrow(0, 640),
		"the two expansions agree about a square corner")
	apartCorners := 0
	for r := int32(0); r <= 2000; r += 137 {
		for m := int32(0); m <= 2000; m += 197 {
			swept := exclusion.ExMarginRadius(r, m)
			grown := radius.RdGrow(r, m)
			says(swept == r+m, "a swept radius is not the sum")
			if r >= m {
				says(swept == grown,
					"the two expansions differ where the radius is the larger")
			} else if swept != grown {
				apartCorners++
			}
		}
	}
	says(apartCorners > 20, fmt.Sprintf("the two expansions agreed"+
		" everywhere but %d corners", apartCorners))

	// AND THE ELLIPSE AND THE POLYGON ARE REFUSED, which is a claim about
	// geometry and not a shrug: an ellipse swept by a disc is NOT the ellipse
	// with both radii grown, and the gate measures how wrong that would be.
	says(exclusion.ExMarginExact(exclusion.ExKindRect()) == 1 &&
		exclusion.ExMarginExact(exclusion.ExKindRound()) == 1 &&
		exclusion.ExMarginExact(exclusion.ExKindCircle()) == 1,
		"a box or a circle cannot take a margin")
	says(exclusion.ExMarginExact(exclusion.ExKindEllipse()) == 0 &&
		exclusion.ExMarginExact(exclusion.ExKindPolygon()) == 0,
		"an ellipse or a polygon took a margin")
	kseen := map[int32]bool{}
	for k := int32(0); k < exclusion.ExKinds(); k++ {
		says(!kseen[k], "two shape kinds share a number")
		kseen[k] = true
	}
	{
		// A circle IS exact: the sweep of a circle of r is a circle of r + m,
		// to the unit, at every row.
		cb, ci, r, m := int32(4000), int32(3000), int32(1600), int32(500)
		worst := 0.0
		for from := cb - r - m; from <= cb+r+m; from += 97 {
			to := from + 64
			exclusion.ExCircleBand(out, from, to, cb, ci, r+m)
			if port.CellsLen(out) < 2 {
				continue
			}
			got := float64(port.CellsAt(out, 1)-port.CellsAt(out, 0)) / 2
			// The sweep of the base circle over the same band.
			wide := 0.0
			for y := from; y <= to; y++ {
				for dy := -m; dy <= m; dy++ {
					d := math.Abs(float64(y+dy) - float64(cb))
					if d > float64(r) {
						continue
					}
					half := math.Sqrt(float64(r)*float64(r) - d*d)
					grow := math.Sqrt(float64(m)*float64(m) -
						float64(dy)*float64(dy))
					wide = math.Max(wide, half+grow)
				}
			}
			if wide > 0 {
				worst = math.Max(worst, math.Abs(got-wide))
			}
		}
		says(worst <= 1.0000001, fmt.Sprintf("a swept circle is not a circle"+
			" of r+m: worst %.3f", worst))
	}
	{
		// AND AN ELLIPSE IS NOT: the same sweep against the ellipse with both
		// radii grown, which is the shape a reader would reach for.
		cb, ci, rb, ri, m := int32(4000), int32(3000), int32(1600),
			int32(600), int32(500)
		worst := 0.0
		for from := cb - rb - m; from <= cb+rb+m; from += 97 {
			to := from + 64
			exclusion.ExEllipseBand(out, from, to, cb, ci, rb+m, ri+m)
			if port.CellsLen(out) < 2 {
				continue
			}
			got := float64(port.CellsAt(out, 1)-port.CellsAt(out, 0)) / 2
			wide := 0.0
			for y := from; y <= to; y++ {
				for dy := -m; dy <= m; dy++ {
					d := math.Abs(float64(y+dy) - float64(cb))
					if d > float64(rb) {
						continue
					}
					half := float64(ri) * math.Sqrt(1-(d*d)/
						(float64(rb)*float64(rb)))
					grow := math.Sqrt(float64(m)*float64(m) -
						float64(dy)*float64(dy))
					wide = math.Max(wide, half+grow)
				}
			}
			if wide > 0 {
				worst = math.Max(worst, math.Abs(got-wide))
			}
		}
		says(worst > 10, fmt.Sprintf("an ellipse with both radii grown is"+
			" the sweep after all: worst %.3f", worst))
	}

	// ------------------------------------------------------ a polygon
	//
	// §2's own triangle, and the oracle is the edges again.
	// The triangle of §2's example, and a DIAMOND -- which is the shape that
	// says whether the edges were clamped to the band at BOTH ends: a
	// triangle's widest row is at one of its own ends, so an edge evaluated
	// past the band still lands inside the answer, and a diamond's does not.
	for _, tri := range [][][2]int32{
		{{0, 0}, {100, 100}, {100, 0}},
		{{0, 50}, {100, 150}, {200, 50}, {100, -50}},
	} {
		port.CellsDrop(pts, 0)
		for _, v := range tri {
			port.CellsPush(pts, v[0])
			port.CellsPush(pts, v[1])
		}
		says(exclusion.ExPolygonVertices(pts) == int32(len(tri)),
			"a polygon's vertices were miscounted")
		for from := int32(-10); from <= 210; from += 3 {
			for _, h := range []int32{0, 1, 17} {
				to := from + h
				got := exclusion.ExPolygonBand(out, pts, from, to)
				lo, hi := math.Inf(1), math.Inf(-1)
				for i := 0; i < len(tri); i++ {
					b0, i0 := float64(tri[i][0]), float64(tri[i][1])
					b1, i1 := float64(tri[(i+1)%len(tri)][0]),
						float64(tri[(i+1)%len(tri)][1])
					elo, ehi := math.Max(math.Min(b0, b1), float64(from)),
						math.Min(math.Max(b0, b1), float64(to))
					if elo > ehi {
						continue
					}
					for _, at := range []float64{elo, ehi} {
						v := i0
						if b0 != b1 {
							v = i0 + (i1-i0)*(at-b0)/(b1-b0)
						}
						lo = math.Min(lo, v)
						hi = math.Max(hi, v)
					}
				}
				bs, be := float64(tri[0][0]), float64(tri[0][0])
				for _, v := range tri {
					bs = math.Min(bs, float64(v[0]))
					be = math.Max(be, float64(v[0]))
				}
				if math.IsInf(lo, 1) || float64(from) >= be || float64(to) <= bs {
					says(got == 0, "a polygon outside the band answered")
					continue
				}
				s, e, ok := band()
				says(got == 1 && ok, "a polygon in the band answered nothing")
				if ok {
					says(math.Abs(float64(s)-lo) <= 1 &&
						math.Abs(float64(e)-hi) <= 1,
						fmt.Sprintf("a polygon's band is %d..%d for %.2f..%.2f",
							s, e, lo, hi))
				}
			}
		}
	}
	// A POLYGON OF NO HEIGHT IS EMPTY however wide it is, and a polygon that
	// is a vertical segment is not.
	port.CellsDrop(pts, 0)
	for _, v := range [][2]int32{{50, 0}, {50, 100}, {50, 40}} {
		port.CellsPush(pts, v[0])
		port.CellsPush(pts, v[1])
	}
	says(exclusion.ExPolygonBand(out, pts, 0, 100) == 0,
		"a polygon with no height is a float area")
	port.CellsDrop(pts, 0)
	for _, v := range [][2]int32{{0, 50}, {100, 50}, {40, 50}} {
		port.CellsPush(pts, v[0])
		port.CellsPush(pts, v[1])
	}
	says(exclusion.ExPolygonBand(out, pts, 0, 100) == 1,
		"a polygon that is a vertical segment is not a float area")
	if s, e, ok := band(); ok {
		says(s == 50 && e == 50, "a vertical segment is not where it was put")
	}
	port.CellsDrop(pts, 0)
	says(exclusion.ExPolygonBand(out, pts, 0, 100) == 0,
		"a polygon with no vertices is a float area")
	port.CellsPush(pts, 10)
	port.CellsPush(pts, 10)
	says(exclusion.ExPolygonBand(out, pts, 0, 100) == 0,
		"a polygon with one vertex is a float area")

	// ------------------------------------- §2's clip, and its own example
	//
	// `polygon(0 0, 500% 500%, 0 500%)` IS THE SAME FLOAT AREA as
	// `polygon(0 0, 100% 100%, 0 100%)`, which the section says outright --
	// so the gate asks the two for the same answer band by band.
	// The vertices are (block, inline), so `polygon(0 0, 500% 500%, 0 500%)`
	// -- whose pairs are (x y) -- arrives with its coordinates swapped.
	big := [][2]int32{{0, 0}, {500, 500}, {500, 0}}
	small := [][2]int32{{0, 0}, {100, 100}, {100, 0}}
	fill := func(vs [][2]int32) {
		port.CellsDrop(pts, 0)
		for _, v := range vs {
			port.CellsPush(pts, v[0])
			port.CellsPush(pts, v[1])
		}
	}
	for from := int32(0); from < 100; from += 7 {
		to := from + 5
		fill(big)
		exclusion.ExPolygonBand(out, pts, from, to)
		gotBig := exclusion.ExClip(aux, out, 0, 100)
		bs, be := int32(-1), int32(-1)
		if port.CellsLen(aux) >= 2 {
			bs, be = port.CellsAt(aux, 0), port.CellsAt(aux, 1)
		}
		fill(small)
		gotSmall := exclusion.ExPolygonBand(out, pts, from, to)
		ss, se := int32(-1), int32(-1)
		if port.CellsLen(out) >= 2 {
			ss, se = port.CellsAt(out, 0), port.CellsAt(out, 1)
		}
		says(gotBig == gotSmall && bs == ss && be == se,
			fmt.Sprintf("the section's two polygons are not one float area:"+
				" %d..%d and %d..%d", bs, be, ss, se))
		says(bs >= 0 && be <= 100, "a clip let a shape out of the margin box")
	}
	// A SHAPE ENTIRELY OUTSIDE THE BOX IS EMPTY rather than a sliver at its
	// edge.
	port.CellsDrop(out, 0)
	port.CellsPush(out, 200)
	port.CellsPush(out, 300)
	says(exclusion.ExClip(aux, out, 0, 100) == 0,
		"a shape outside the margin box survived the clip")
	says(port.CellsLen(aux) == 0, "an empty clip left a band behind")
	port.CellsDrop(out, 0)
	port.CellsPush(out, -50)
	port.CellsPush(out, 40)
	says(exclusion.ExClip(aux, out, 0, 100) == 1, "a clip refused an overlap")
	if port.CellsLen(aux) >= 2 {
		says(port.CellsAt(aux, 0) == 0 && port.CellsAt(aux, 1) == 40,
			"a clip did not cut at the box's edge")
	}
	port.CellsDrop(out, 0)
	says(exclusion.ExClip(aux, out, 0, 100) == 0, "an empty band was clipped")

	// ------------------------------- and content wraps on ONE side only
	//
	// A start-side float takes everything from its margin box's start edge to
	// the shape's inline END, however far inside the shape's own start edge
	// is -- §2: `a shape-outside can create open areas on both the left and
	// right of a float area. Content still wraps only on one side.`
	port.CellsDrop(out, 0)
	port.CellsPush(out, 30)
	port.CellsPush(out, 70)
	says(exclusion.ExTaken(aux, out, exclusion.ExSideStart(), 0, 100) == 1,
		"a start-side float took nothing")
	if port.CellsLen(aux) >= 2 {
		says(port.CellsAt(aux, 0) == 0 && port.CellsAt(aux, 1) == 70,
			"a start-side float did not take the gap on its own side")
	}
	says(exclusion.ExTaken(aux, out, exclusion.ExSideEnd(), 0, 100) == 1,
		"an end-side float took nothing")
	if port.CellsLen(aux) >= 2 {
		says(port.CellsAt(aux, 0) == 30 && port.CellsAt(aux, 1) == 100,
			"an end-side float did not take the gap on its own side")
	}
	says(exclusion.ExSideStart() != exclusion.ExSideEnd(),
		"the two sides share a number")
	// AND THE TAKEN BAND IS WHAT `nome.floats` READS. A row built from it
	// gives a line box the same start and end as the shape's own answer.
	port.CellsDrop(out, 0)
	port.CellsPush(out, 30)
	port.CellsPush(out, 70)
	exclusion.ExTaken(aux, out, exclusion.ExSideStart(), 0, 100)
	port.CellsDrop(pts, 0)
	port.CellsPush(pts, floats.FlSideStart())
	port.CellsPush(pts, port.CellsAt(aux, 0))
	port.CellsPush(pts, port.CellsAt(aux, 1))
	port.CellsPush(pts, 0)
	port.CellsPush(pts, 50)
	says(floats.FlBandStart(pts, 0, 10) == 70,
		"a taken band does not narrow a line where the shape ends")
	says(floats.FlBandEnd(pts, 0, 10, 100) == 100,
		"a start-side float narrowed the end of a line")
	port.CellsDrop(out, 0)
	says(exclusion.ExTaken(aux, out, exclusion.ExSideStart(), 0, 100) == 0,
		"an empty band was taken")

	// ----------------------------- a float's RECORD, and what it resolves to
	//
	// D1030: `ex-parse-outside` reads a computed `shape-outside` into a record
	// and `ex-rec-span` answers bands of it with the reference box known. THE
	// RECORD'S BANDS ARE THE SHAPES' OWN BANDS: a record whose values are all
	// lengths (no percentage) over a reference box at the origin must answer
	// exactly what `ex-ellipse-band`, `ex-rect-band`, `ex-polygon-band` and
	// `ex-margin-band` answer for the same shape -- the oracle above already
	// holds those to the geometry, so agreement holds the records to it too.
	{
		rec := port.NewCells()
		geo := port.NewCells()
		head := func(fn, ref, margin int32, vals ...int32) {
			port.CellsDrop(rec, 0)
			for _, v := range append([]int32{1, fn, ref, margin, int32(len(vals))}, vals...) {
				port.CellsPush(rec, v)
			}
		}
		span := func(from, to int32) (int32, int32, bool) {
			if exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, from, to, 0) == 0 {
				return 0, 0, false
			}
			return exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, from, to, 1),
				exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, from, to, 2), true
		}
		agree := func(what string, ref func(from, to int32) int32) {
			for from := int32(-700); from <= 7100; from += 97 {
				for _, h := range []int32{1, 64, 640, 1280} {
					to := from + h
					lo, hi, ok := span(from, to)
					n := ref(from, to)
					rl, rh, rok := band()
					good := ok == rok && n == map[bool]int32{true: 1, false: 0}[rok]
					if ok && rok {
						good = good && lo == rl && hi == rh
					}
					says(good, fmt.Sprintf("%s over [%d, %d]: record %v %d..%d, shape %v %d..%d",
						what, from, to, ok, lo, hi, rok, rl, rh))
				}
			}
		}
		for _, c := range [][4]int32{{3200, 3200, 3200, 0}, {1000, 2500, 900, 0},
			{1000, 2500, 900, 333}, {0, 0, 2000, 64}} {
			cx, cy, r, m := c[0], c[1], c[2], c[3]
			head(exclusion.ExFnCircle(), exclusion.ExRefMargin(), m,
				exclusion.ExRadiusLength(), 0, r, 0, cx, 0, cy)
			agree("a circle record", func(from, to int32) int32 {
				return exclusion.ExEllipseBand(out, from, to, cy, cx, r+m, r+m)
			})
		}
		for _, c := range [][4]int32{{3200, 3000, 1700, 911}, {500, 6000, 0, 400}} {
			cx, cy, rx, ry := c[0], c[1], c[2], c[3]
			head(exclusion.ExFnEllipse(), exclusion.ExRefMargin(), 0,
				exclusion.ExRadiusLength(), 0, rx, exclusion.ExRadiusLength(), 0, ry,
				0, cx, 0, cy)
			agree("an ellipse record", func(from, to int32) int32 {
				return exclusion.ExEllipseBand(out, from, to, cy, cx, ry, rx)
			})
		}
		head(exclusion.ExFnBox(), exclusion.ExRefMargin(), 0)
		agree("a box record", func(from, to int32) int32 {
			return exclusion.ExRectBand(out, from, to, 0, 6400, 0, 6400)
		})
		head(exclusion.ExFnInset(), exclusion.ExRefMargin(), 0,
			0, 640, 0, 1280, 0, 1920, 0, 2560)
		agree("an inset record", func(from, to int32) int32 {
			return exclusion.ExRectBand(out, from, to, 640, 6400-1920, 2560, 6400-1280)
		})
		for _, m := range []int32{1, 333, 640} {
			head(exclusion.ExFnInset(), exclusion.ExRefMargin(), m,
				0, 640, 0, 1280, 0, 1920, 0, 2560)
			agree("an inset record with a margin", func(from, to int32) int32 {
				return exclusion.ExMarginBand(out, aux, port.NewCells(), from, to,
					640, 6400-1920, 2560, 6400-1280, m)
			})
		}
		for _, poly := range [][][2]int32{
			{{0, 0}, {6400, 0}, {0, 6400}},
			{{3200, 0}, {6400, 3200}, {3200, 6400}, {0, 3200}},
			{{100, 300}, {4300, 2600}, {2100, 3900}, {1700, -600}},
		} {
			var vals []int32
			port.CellsDrop(pts, 0)
			for _, v := range poly {
				vals = append(vals, 0, v[0], 0, v[1])
				port.CellsPush(pts, v[1])
				port.CellsPush(pts, v[0])
			}
			head(exclusion.ExFnPolygon(), exclusion.ExRefMargin(), 0, vals...)
			agree("a polygon record", func(from, to int32) int32 {
				return exclusion.ExPolygonBand(out, pts, from, to)
			})
		}

		// A MARGIN IS THE SWEEP (§6.3, D1410), and the band must HOLD it and
		// be NO WIDER than it by more than `tight`: every point within `m` of
		// the shape's edge -- the edge sampled densely, the disc's half-width
		// at the band's nearest row -- lies inside the band, and the band's
		// ends are within `tight` LayoutUnits of the widest such points. The
		// sampling can only understate the sweep, so the first test is safe
		// and the second is the one that measures. `prep` builds `geo` as the
		// float's caller does. Without a margin the same oracle holds the
		// curve itself (m = 0: the points in the band).
		worst := map[string]float64{}
		frame := port.NewCells()
		for i := 0; i < 12; i++ {
			port.CellsPush(frame, 0)
		}
		prep := func() {
			exclusion.ExRecPrepare(rec, 0, 0, 0, 6400, 6400, 6400, 6400, frame, geo)
		}
		sweep := func(what string, edge [][2]float64, m int32, tight float64) {
			prep()
			// A FLATTENED CURVE IS READ `s` ROWS WIDER (D1410's slack, geo's
			// first cell), so a band within `s` of the curve may answer: the
			// oracle counts those points too (D1413, a rounded corner's top).
			// AN IMAGE IS PIXEL AREAS, open, so its sweep is the points
			// nearer than `m` and a band exactly `m` away does not reach it.
			open := exclusion.ExRecAt(rec, 0, exclusion.ExRecFn()) == exclusion.ExFnImage()
			slack := 0.0
			if fn := exclusion.ExRecAt(rec, 0, exclusion.ExRecFn()); fn == exclusion.ExFnPath() ||
				fn == exclusion.ExFnShape() || fn == exclusion.ExFnRoundPolygon() {
				slack = float64(port.CellsAt(geo, 0))
			}
			for from := int32(-900); from <= 7300; from += 37 {
				for _, h := range []int32{1, 64, 640} {
					to := from + h
					lo, hi, ok := span(from, to)
					// `ex-rec-take` is `ex-rec-taken`'s three answers at once
					for _, side := range []int32{exclusion.ExSideStart(), exclusion.ExSideEnd()} {
						took := port.NewCells()
						t0 := exclusion.ExRecTake(rec, 0, geo, side, 0, 0, 6400, 6400, 0, 6400, from, to, took)
						t1, t2 := int32(0), int32(0)
						if t0 == 1 {
							t1, t2 = port.CellsAt(took, 0), port.CellsAt(took, 1)
						}
						says(t0 == exclusion.ExRecTaken(rec, 0, geo, side, 0, 0, 6400, 6400, 0, 6400, from, to, 0) &&
							(t0 == 0 || (t1 == exclusion.ExRecTaken(rec, 0, geo, side, 0, 0, 6400, 6400, 0, 6400, from, to, 1) &&
								t2 == exclusion.ExRecTaken(rec, 0, geo, side, 0, 0, 6400, 6400, 0, 6400, from, to, 2))),
							fmt.Sprintf("%s over [%d, %d]: ex-rec-take is not ex-rec-taken", what, from, to))
					}
					wlo, whi := math.Inf(1), math.Inf(-1)
					edgeNear := false
					for _, q := range edge {
						y := math.Min(math.Max(q[1], float64(from)), float64(to))
						d := math.Abs(y - q[1])
						if d > float64(m)+slack {
							continue
						}
						if d > float64(m) || (open && d == float64(m) && m > 0) {
							edgeNear = true
							continue
						}
						if d > float64(m)-1.5 {
							edgeNear = true
						}
						w := math.Sqrt(math.Max(0, float64(m)*float64(m)-d*d))
						wlo = math.Min(wlo, q[0]-w)
						whi = math.Max(whi, q[0]+w)
					}
					if math.IsInf(wlo, 1) {
						says(!ok || edgeNear, fmt.Sprintf("%s over [%d, %d] answered %d..%d where the sweep is not",
							what, from, to, lo, hi))
						continue
					}
					if !ok && edgeNear {
						continue
					}
					says(ok && float64(lo) <= wlo+1e-6 && float64(hi) >= whi-1e-6,
						fmt.Sprintf("%s over [%d, %d] is %v %d..%d, the sweep %.2f..%.2f",
							what, from, to, ok, lo, hi, wlo, whi))
					over := math.Max(wlo-float64(lo), float64(hi)-whi)
					if over > worst[what] {
						worst[what] = over
					}
					says(ok && over <= tight,
						fmt.Sprintf("%s over [%d, %d] is %d..%d, wider than the sweep %.2f..%.2f by more than %v",
							what, from, to, lo, hi, wlo, whi, tight))
				}
			}
		}
		ellipseEdge := func(cx, cy, rx, ry float64) (edge [][2]float64) {
			for k := 0; k < 40000; k++ {
				t := 2 * math.Pi * float64(k) / 40000
				edge = append(edge, [2]float64{cx + rx*math.Cos(t), cy + ry*math.Sin(t)})
			}
			return
		}
		polyEdge := func(poly [][2]float64) (edge [][2]float64) {
			for i := range poly {
				a, b := poly[i], poly[(i+1)%len(poly)]
				for k := 0; k <= 8000; k++ {
					f := float64(k) / 8000
					edge = append(edge, [2]float64{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f})
				}
			}
			return
		}
		// A box with corner shaping as the oracle sees it: four quarter
		// ellipses (tl, tr, br, bl, each across and down) joined by its sides.
		roundEdge := func(x0, y0, x1, y1 float64, r [8]float64) (edge [][2]float64) {
			type c struct{ cx, cy, rx, ry, a0 float64 }
			cs := []c{{x0 + r[0], y0 + r[1], r[0], r[1], math.Pi},
				{x1 - r[2], y0 + r[3], r[2], r[3], 1.5 * math.Pi},
				{x1 - r[4], y1 - r[5], r[4], r[5], 0},
				{x0 + r[6], y1 - r[7], r[6], r[7], 0.5 * math.Pi}}
			for _, q := range cs {
				for k := 0; k <= 20000; k++ {
					t := q.a0 + 0.5*math.Pi*float64(k)/20000
					edge = append(edge, [2]float64{q.cx + q.rx*math.Cos(t), q.cy + q.ry*math.Sin(t)})
				}
			}
			corners := [][2]float64{{x0 + r[0], y0}, {x1 - r[2], y0}, {x1, y0 + r[3]}, {x1, y1 - r[5]},
				{x1 - r[4], y1}, {x0 + r[6], y1}, {x0, y1 - r[7]}, {x0, y0 + r[1]}}
			for i := 0; i < 8; i += 2 {
				a, b := corners[i], corners[i+1]
				for k := 0; k <= 4000; k++ {
					f := float64(k) / 4000
					edge = append(edge, [2]float64{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f})
				}
			}
			return
		}
		for _, m := range []int32{400, 64, 1} {
			head(exclusion.ExFnEllipse(), exclusion.ExRefMargin(), m,
				exclusion.ExRadiusLength(), 0, 1700, exclusion.ExRadiusLength(), 0, 911,
				0, 3200, 0, 3000)
			sweep(fmt.Sprint("an ellipse swept by ", m), ellipseEdge(3200, 3000, 1700, 911), m, 32)
		}
		head(exclusion.ExFnEllipse(), exclusion.ExRefMargin(), 640,
			exclusion.ExRadiusLength(), 0, 200, exclusion.ExRadiusLength(), 0, 2900,
			0, 1000, 0, 3000)
		sweep("a tall thin ellipse swept", ellipseEdge(1000, 3000, 200, 2900), 640, 32)
		head(exclusion.ExFnEllipse(), exclusion.ExRefMargin(), 333,
			exclusion.ExRadiusLength(), 0, 2900, exclusion.ExRadiusLength(), 0, 150,
			0, 3200, 0, 3000)
		sweep("a flat ellipse swept", ellipseEdge(3200, 3000, 2900, 150), 333, 32)
		for _, c := range []struct {
			what string
			poly [][2]float64
			m    int32
		}{
			{"a triangle swept", [][2]float64{{0, 0}, {6400, 0}, {0, 6400}}, 640},
			{"a concave polygon swept", [][2]float64{{640, 640}, {5760, 3200}, {2560, 3200}, {5760, 5760}, {640, 5760}}, 640},
			{"a skew quadrilateral swept", [][2]float64{{100, 300}, {4300, 2600}, {2100, 3900}, {1700, -600}}, 333},
			{"a horizontal line swept", [][2]float64{{1000, 3000}, {5000, 3000}}, 500},
		} {
			var vals []int32
			for _, v := range c.poly {
				vals = append(vals, 0, int32(v[0]), 0, int32(v[1]))
			}
			head(exclusion.ExFnPolygon(), exclusion.ExRefMargin(), c.m, vals...)
			sweep(c.what, polyEdge(c.poly), c.m, 2)
		}
		// AN INSET WITH ELLIPTICAL CORNERS: radii in the record are
		// percentages of the REFERENCE box (6400 high, so tl's 25% down is
		// 1600 -- of the 4800-high rectangle it would be 1200) and lengths,
		// reduced against the rectangle (tl's 1600 down and bl's 4000 overrun
		// its 4800 height, so §4.5 scales all eight by 4800/5600).
		{
			rr := []int32{0, 1920, 1600, 0, 0, 2500, 0, 800, 0, 300, 0, 2200, 0, 900, 0, 4000}
			ins := []int32{0, 640, 0, 1280, 0, 960, 0, 320}
			for _, m := range []int32{0, 1, 300, 777} {
				head(exclusion.ExFnInset(), exclusion.ExRefMargin(), m, append(append([]int32{}, ins...), rr...)...)
				f := 4800.0 / 5600.0
				// the used radii are whole units (`rd-used` rounds each)
				var r [8]float64
				for i, v := range []float64{1920, 1600, 2500, 800, 300, 2200, 900, 4000} {
					r[i] = math.Round(v * f)
				}
				sweep(fmt.Sprint("an inset round swept by ", m), roundEdge(320, 640, 6400-1280, 6400-960, r), m, 32)
			}
		}
		// A PATH WITH A CURVE, flattened: a quarter-circle arc and a cubic.
		{
			b := []byte("path('M10 10 L60 10 A40 40 0 0 1 100 50 C100 90 30 120 10 70 Z')")
			toks := port.NewCells()
			csstokens.CssTokenize(toks, b)
			ctx := port.NewCells()
			cssvalues.CtxFill(ctx, 1024, 1024, 0, 0, 0, 0, 51200, 38400, 0)
			var edge [][2]float64
			add := func(f func(t float64) (float64, float64)) {
				for k := 0; k <= 20000; k++ {
					x, y := f(float64(k) / 20000)
					edge = append(edge, [2]float64{x * 64, y * 64})
				}
			}
			add(func(t float64) (float64, float64) { return 10 + 50*t, 10 })
			add(func(t float64) (float64, float64) {
				a := -math.Pi/2 + t*math.Pi/2
				return 60 + 40*math.Cos(a), 50 + 40*math.Sin(a)
			})
			add(func(t float64) (float64, float64) {
				u := 1 - t
				return u*u*u*100 + 3*u*u*t*100 + 3*u*t*t*30 + t*t*t*10, u*u*u*50 + 3*u*u*t*90 + 3*u*t*t*120 + t*t*t*70
			})
			add(func(t float64) (float64, float64) { return 10, 70 - 60*t })
			for _, m := range []int32{0, 500} {
				port.CellsDrop(rec, 0)
				says(exclusion.ExParseOutside(rec, port.NewCells(), port.NewCells(), port.NewCells(),
					ctx, b, toks, 1, m) == 1, "the curved path was not read")
				// 104 at D1410, 43 since D1413 ceiled `m len` once: held at 64
				sweep(fmt.Sprint("a curved path swept by ", m), edge, m, 64)
			}
			says(port.CellsAt(geo, 0) > 0 && port.CellsAt(geo, 0) <= 4,
				fmt.Sprint("a curved path's slack is not a few units: ", port.CellsAt(geo, 0)))
			b = []byte("path('M0 0 L100 0 L0 100 Z')")
			toks = port.NewCells()
			csstokens.CssTokenize(toks, b)
			port.CellsDrop(rec, 0)
			exclusion.ExParseOutside(rec, port.NewCells(), port.NewCells(), port.NewCells(), ctx, b, toks, 1, 0)
			prep()
			says(port.CellsAt(geo, 0) == 0, "a path of whole-unit lines has slack")
			for from := int32(-700); from <= 7100; from += 97 {
				lo, hi, ok := span(from, from+640)
				head(exclusion.ExFnPolygon(), exclusion.ExRefMargin(), 0, 0, 0, 0, 0, 0, 6400, 0, 0, 0, 0, 0, 6400)
				port.CellsDrop(geo, 0)
				plo, phi, pok := span(from, from+640)
				port.CellsDrop(rec, 0)
				exclusion.ExParseOutside(rec, port.NewCells(), port.NewCells(), port.NewCells(), ctx, b, toks, 1, 0)
				prep()
				says(ok == pok && lo == plo && hi == phi,
					fmt.Sprintf("a path of lines over [%d, %d] is %v %d..%d, its polygon %v %d..%d", from, from+640, ok, lo, hi, pok, plo, phi))
			}
			port.CellsDrop(geo, 0)
		}
		// shape() (D1413): ONE READER for clip-path and shape-outside, its
		// tape resolved against the reference box in `ex-rec-prepare` and
		// flattened as a path is. A shape of lines -- percentages, a `by`, an
		// `hline` -- is the polygon exactly, band by band; a curved one is held
		// to its own curve sampled here from css-shapes-1 §3.1's sentences: a
		// quadratic `curve`, then a `smooth` cubic whose first control point
		// is its START (the previous command was a quadratic, and SVG's `S`
		// reflects only a cubic's) and whose second is `from end`, then a `cw`
		// arc of 40% 30% whose endpoints are a diameter apart (so its centre is
		// their midpoint and `cw` from 3 o'clock runs through 6), then a
		// `vline`.
		{
			sctx := port.NewCells()
			cssvalues.CtxFill(sctx, 1024, 1024, 0, 0, 0, 0, 51200, 38400, 0)
			sparse := func(src string, m int32) bool {
				b := []byte(src)
				toks := port.NewCells()
				csstokens.CssTokenize(toks, b)
				port.CellsDrop(rec, 0)
				return exclusion.ExParseOutside(rec, port.NewCells(), port.NewCells(), port.NewCells(),
					sctx, b, toks, 1, m) == 1
			}
			for _, src := range []string{
				"shape(from 0 0, hline to 100%, line by -100% 100%, close)",
				"shape(nonzero from left top, line to right top, line to left bottom)",
			} {
				for from := int32(-700); from <= 7100; from += 97 {
					says(sparse(src, 0), "a shape of lines was not read: "+src)
					prep()
					lo, hi, ok := span(from, from+640)
					says(port.CellsAt(geo, 0) == 0, "a shape of whole-unit lines has slack: "+src)
					head(exclusion.ExFnPolygon(), exclusion.ExRefMargin(), 0, 0, 0, 0, 0, 0, 6400, 0, 0, 0, 0, 0, 6400)
					port.CellsDrop(geo, 0)
					plo, phi, pok := span(from, from+640)
					says(ok == pok && lo == plo && hi == phi,
						fmt.Sprintf("%s over [%d, %d] is %v %d..%d, its polygon %v %d..%d", src, from, from+640, ok, lo, hi, pok, plo, phi))
				}
			}
			var edge [][2]float64
			add := func(f func(t float64) (float64, float64)) {
				for k := 0; k <= 20000; k++ {
					x, y := f(float64(k) / 20000)
					edge = append(edge, [2]float64{x * 64, y * 64})
				}
			}
			add(func(t float64) (float64, float64) {
				u := 1 - t
				return u*u*10 + 2*u*t*50 + t*t*90, u*u*10 + 2*u*t*-20 + t*t*10
			})
			add(func(t float64) (float64, float64) {
				u := 1 - t
				return u*u*u*90 + 3*u*u*t*90 + 3*u*t*t*100 + t*t*t*90, u*u*u*10 + 3*u*u*t*10 + 3*u*t*t*90 + t*t*t*60
			})
			add(func(t float64) (float64, float64) {
				a := t * math.Pi
				return 50 + 40*math.Cos(a), 60 + 30*math.Sin(a)
			})
			add(func(t float64) (float64, float64) { return 10, 60 - 50*t })
			src := "shape(from 10% 10%, curve to 90% 10% with 50% -20%, smooth by 0 50% with 10% 30% from end, arc to 10% 60% of 40% 30% cw, vline to 10%)"
			// The arc's bottom is a horizontal tangent of curvature radius
			// 40^2/30 px (3413 LU), so a band read `s` = 4 rows wider may
			// overstate by sqrt(2 r s) = 165 LU (SPEC §2.2.1's bound for a
			// path, the same flattening); the gate holds 170.
			for _, m := range []int32{0, 500} {
				says(sparse(src, m), "the curved shape was not read")
				sweep(fmt.Sprint("a curved shape swept by ", m), edge, m, 170)
			}
			says(port.CellsAt(geo, 0) > 0 && port.CellsAt(geo, 0) <= 4,
				fmt.Sprint("a curved shape's slack is not a few units: ", port.CellsAt(geo, 0)))
			// AND A COMMAND IT REFUSES leaves no record: the float wraps its
			// margin box, as for a value it does not read.
			for _, bad := range []string{
				"shape(from 0 0 line to 1px 1px)", "shape(from 0 0, line 1px 1px)",
				"shape(from 0 0, curve to 1px 1px)", "shape(from 0 0, smooth by 1px 1px with 0 0 / 1px 1px)",
				"shape(from 0 0, arc to 1px 1px cw)", "shape(from 0 0, arc to 1px 1px of 1px cw ccw)",
				"shape(from 0 0, hline to top)", "shape(from 0 0, close 1px)", "shape(from 0 0,)",
				"shape(0 0, line to 1px 1px)", "shape(from 0 0, curve by 1px 1px with left top)",
			} {
				says(!sparse(bad, 0), "a shape the grammar refuses was read: "+bad)
			}
			port.CellsDrop(geo, 0)
		}
		// polygon(round r, ...) (D1413): each vertex's corner the circle
		// css-shapes-1 §3.1 describes -- centred on the bisector, tangent to
		// both sides, its tangent distance `r / tan(angle/2)` clamped to half
		// the shorter side -- computed here in floating point from those
		// sentences, and the band held to it as a path's is.
		{
			rpoly := func(poly [][2]float64, r float64) (edge [][2]float64) {
				n := len(poly)
				type corner struct{ a, b, c [2]float64; rad, a0, a1 float64 }
				var cs []corner
				for i := range poly {
					p, v, q := poly[(i+n-1)%n], poly[i], poly[(i+1)%n]
					ux, uy := p[0]-v[0], p[1]-v[1]
					wx, wy := q[0]-v[0], q[1]-v[1]
					lu, lw := math.Hypot(ux, uy), math.Hypot(wx, wy)
					ang := math.Acos((ux*wx + uy*wy) / (lu * lw))
					t := math.Min(r/math.Tan(ang/2), math.Min(lu, lw)/2)
					rad := t * math.Tan(ang/2)
					a := [2]float64{v[0] + ux/lu*t, v[1] + uy/lu*t}
					b := [2]float64{v[0] + wx/lw*t, v[1] + wy/lw*t}
					bx, by := ux/lu+wx/lw, uy/lu+wy/lw
					bl := math.Hypot(bx, by)
					d := rad / math.Sin(ang/2)
					c := [2]float64{v[0] + bx/bl*d, v[1] + by/bl*d}
					cs = append(cs, corner{a, b, c, rad, math.Atan2(a[1]-c[1], a[0]-c[0]), math.Atan2(b[1]-c[1], b[0]-c[0])})
				}
				for i, k := range cs {
					// the short way round from a to b
					da := k.a1 - k.a0
					for da > math.Pi {
						da -= 2 * math.Pi
					}
					for da < -math.Pi {
						da += 2 * math.Pi
					}
					for j := 0; j <= 4000; j++ {
						t := k.a0 + da*float64(j)/4000
						edge = append(edge, [2]float64{k.c[0] + k.rad*math.Cos(t), k.c[1] + k.rad*math.Sin(t)})
					}
					nx := cs[(i+1)%n].a
					for j := 0; j <= 4000; j++ {
						f := float64(j) / 4000
						edge = append(edge, [2]float64{k.b[0] + (nx[0]-k.b[0])*f, k.b[1] + (nx[1]-k.b[1])*f})
					}
				}
				return
			}
			for _, c := range []struct {
				what string
				poly [][2]float64
				r    int32
			}{
				{"a rounded triangle", [][2]float64{{0, 0}, {6400, 0}, {0, 6400}}, 1280},
				{"a rounded concave polygon", [][2]float64{{640, 640}, {5760, 3200}, {2560, 3200}, {5760, 5760}, {640, 5760}}, 640},
				{"a polygon rounded past its sides", [][2]float64{{1000, 500}, {5000, 1500}, {3000, 6000}}, 64000},
			} {
				var vals []int32
				vals = append(vals, c.r)
				for _, v := range c.poly {
					vals = append(vals, 0, int32(v[0]), 0, int32(v[1]))
				}
				for _, m := range []int32{0, 300} {
					head(exclusion.ExFnRoundPolygon(), exclusion.ExRefMargin(), m, vals...)
					// its arcs flattened as a path's are: SPEC §2.2.1's
					// sqrt(2 r s) near a horizontal tangent, held at 120
					sweep(fmt.Sprint(c.what, " swept by ", m), rpoly(c.poly, float64(c.r)), m, 120)
				}
			}
		}
		// AN IMAGE (§4, D1413): rows of first and one-past-last pixels past
		// the threshold, stretched over the reference box. The oracle is the
		// union of the pixel AREAS, so a band reaches a row only through its
		// open interior: a 10 by 10 picture over 6400, each pixel 640.
		{
			rows := [][2]int32{{-1, -1}, {2, 5}, {2, 5}, {0, 10}, {7, 8}, {-1, -1}, {3, 4}, {3, 9}, {1, 2}, {-1, -1}}
			var vals []int32
			vals = append(vals, 10, 10)
			var edge [][2]float64
			for y, r := range rows {
				vals = append(vals, r[0], r[1])
				if r[0] < 0 {
					continue
				}
				x0, x1, y0, y1 := float64(r[0])*640, float64(r[1])*640, float64(y)*640, float64(y+1)*640
				for _, e := range [][4]float64{{x0, y0, x1, y0}, {x1, y0, x1, y1}, {x1, y1, x0, y1}, {x0, y1, x0, y0}} {
					for k := 0; k <= 800; k++ {
						f := float64(k) / 800
						edge = append(edge, [2]float64{e[0] + (e[2]-e[0])*f, e[1] + (e[3]-e[1])*f})
					}
				}
			}
			head(exclusion.ExFnImage(), exclusion.ExRefMargin(), 0, vals...)
			prep()
			// the bands a walk of 53 misses: each ENDING where a row begins,
			// which the open interior keeps out, and each starting there
			var bands [][2]int32
			for from := int32(-700); from <= 7100; from += 53 {
				for _, h := range []int32{0, 1, 64, 640, 1280} {
					bands = append(bands, [2]int32{from, from + h})
				}
			}
			for y := int32(0); y <= 10; y++ {
				bands = append(bands, [2]int32{y*640 - 640, y * 640}, [2]int32{y*640 - 1, y * 640},
					[2]int32{y * 640, y*640 + 640}, [2]int32{y * 640, y * 640})
			}
			for _, band := range bands {
				{
					from, to := band[0], band[1]
					lo, hi, ok := span(from, to)
					var wlo, whi int32
					wok := false
					for y, r := range rows {
						y0, y1 := int32(y)*640, int32(y+1)*640
						if r[0] < 0 || !(from < y1 && (to > y0 || (to == from && to == y0))) {
							continue
						}
						if !wok || r[0]*640 < wlo {
							wlo = r[0] * 640
						}
						if !wok || r[1]*640 > whi {
							whi = r[1] * 640
						}
						wok = true
					}
					says(ok == wok && (!ok || (lo == wlo && hi == whi)),
						fmt.Sprintf("an image over [%d, %d] is %v %d..%d, its pixels %v %d..%d", from, to, ok, lo, hi, wok, wlo, whi))
				}
			}
			for _, m := range []int32{1, 333, 640} {
				head(exclusion.ExFnImage(), exclusion.ExRefMargin(), m, vals...)
				sweep(fmt.Sprint("an image swept by ", m), edge, m, 2)
			}
			// AND STRETCHED: the same picture over a 3200 by 1280 box at (64,
			// 128) -- pixel x 3 of 10 begins at 64 + 960, row 1 at 128 + 128.
			head(exclusion.ExFnImage(), exclusion.ExRefMargin(), 0, vals...)
			exclusion.ExRecPrepare(rec, 0, 64, 128, 3200, 1280, 3200, 1280, frame, geo)
			says(exclusion.ExRecSpan(rec, 0, geo, 64, 128, 3200, 1280, 128+128, 128+256, 1) == 64+640 &&
				exclusion.ExRecSpan(rec, 0, geo, 64, 128, 3200, 1280, 128+128, 128+256, 2) == 64+1600,
				fmt.Sprint("a stretched image's second row is not 704..1664: ",
					exclusion.ExRecSpan(rec, 0, geo, 64, 128, 3200, 1280, 128+128, 128+256, 1), "..",
					exclusion.ExRecSpan(rec, 0, geo, 64, 128, 3200, 1280, 128+128, 128+256, 2)))
			port.CellsDrop(geo, 0)
		}
		// A BOX VALUE'S RADII UNDER EACH REFERENCE BOX (§5, D1410): a border
		// box 6400 by 4800 with radii 1280/2560 top-left and 640 elsewhere;
		// margins 0 0 2560 640 (left top right bottom), borders 64 128 192 256,
		// paddings 320 0 0 320. Each answer is computed here from §5's own
		// sentences, not read back.
		{
			radii := []int32{1280, 2560, 640, 640, 640, 640, 640, 640}
			var vals []int32
			for _, r := range radii {
				vals = append(vals, radius.RdLength(), r)
			}
			fr := port.NewCells()
			for _, v := range []int32{0, 0, 2560, 640, 64, 128, 192, 256, 320, 0, 0, 320} {
				port.CellsPush(fr, v)
			}
			grow := func(r, m float64) int32 {
				if m <= 0 {
					return int32(math.Max(r+m, 0))
				}
				if r >= m {
					return int32(r + m)
				}
				q := r/m - 1
				return int32(math.Round(r + m*(1+q*q*q)))
			}
			inner := func(r, t int32) int32 {
				if r-t < 0 {
					return 0
				}
				return r - t
			}
			// across takes left/right, down top/bottom: tl tr br bl
			wantMargin := []int32{grow(1280, 0), grow(2560, 0), grow(640, 2560), grow(640, 0),
				grow(640, 2560), grow(640, 640), grow(640, 0), grow(640, 640)}
			wantPadding := []int32{inner(1280, 64), inner(2560, 128), inner(640, 192), inner(640, 128),
				inner(640, 192), inner(640, 256), inner(640, 64), inner(640, 256)}
			wantContent := []int32{inner(wantPadding[0], 320), inner(wantPadding[1], 0),
				inner(wantPadding[2], 0), inner(wantPadding[3], 0), inner(wantPadding[4], 0),
				inner(wantPadding[5], 320), inner(wantPadding[6], 320), inner(wantPadding[7], 320)}
			for _, c := range []struct {
				ref  int32
				want []int32
			}{
				{exclusion.ExRefBorder(), radii},
				{exclusion.ExRefMargin(), wantMargin},
				{exclusion.ExRefPadding(), wantPadding},
				{exclusion.ExRefContent(), wantContent},
			} {
				head(exclusion.ExFnBox(), c.ref, 0, vals...)
				exclusion.ExRecPrepare(rec, 0, 0, 0, 9000, 6000, 6400, 4800, fr, geo)
				var got []int32
				for i := int32(0); i < port.CellsLen(geo); i++ {
					got = append(got, port.CellsAt(geo, i))
				}
				says(fmt.Sprint(got) == fmt.Sprint(c.want),
					fmt.Sprintf("a box value's radii under reference box %d: got %v, want %v", c.ref, got, c.want))
			}
			// AND A BOX WITH NO RADII KEEPS ITS SQUARE CORNERS, as before.
			head(exclusion.ExFnBox(), exclusion.ExRefMargin(), 0)
			exclusion.ExRecPrepare(rec, 0, 0, 0, 9000, 6000, 6400, 4800, fr, geo)
			says(port.CellsLen(geo) == 0, "a box value with no radii prepared some")
		}
		if verbose {
			fmt.Println("  worst overstatement past the sweep, in LayoutUnits:", worst)
		}

		// PERCENTAGES ARE OF THE REFERENCE BOX (§3.1): a circle's of
		// `sqrt(w^2 + h^2) / sqrt(2)`, an ellipse's and a position's of their
		// own axis; and `closest-side` / `farthest-side` measure to the box's
		// sides. A 100px by 50px box at (64, 128).
		radiusOf := func() int32 {
			// the half-width at the centre row is the inline radius
			_, hi, _ := func() (int32, int32, bool) {
				cy := int32(128 + 1600)
				return 0, exclusion.ExRecSpan(rec, 0, geo, 64, 128, 6400, 3200, cy, cy, 2), true
			}()
			return hi
		}
		head(exclusion.ExFnCircle(), exclusion.ExRefMargin(), 0,
			exclusion.ExRadiusLength(), 6400, 0, 3200, 0, 3200, 0)
		says(radiusOf() == 64+3200+int32(math.Floor(math.Sqrt((6400*6400+3200*3200)/2.0))),
			fmt.Sprint("circle(100%) is the box's diagonal over root two, got ", radiusOf()))
		head(exclusion.ExFnCircle(), exclusion.ExRefMargin(), 0,
			exclusion.ExRadiusClosest(), 0, 0, 3200, 0, 3200, 0)
		says(radiusOf() == 64+3200+1600, fmt.Sprint("closest-side is the nearer side, got ", radiusOf()))
		head(exclusion.ExFnCircle(), exclusion.ExRefMargin(), 0,
			exclusion.ExRadiusFarthest(), 0, 0, 1600, 0, 3200, 0)
		says(radiusOf() == 64+1600+4800, fmt.Sprint("farthest-side is the further side, got ", radiusOf()))
		head(exclusion.ExFnEllipse(), exclusion.ExRefMargin(), 0,
			exclusion.ExRadiusLength(), 1600, 0, exclusion.ExRadiusClosest(), 0, 0,
			3200, 0, 3200, 0)
		says(radiusOf() == 64+3200+1600, fmt.Sprint("ellipse(25% ...) is of the width, got ", radiusOf()))

		// AND WHAT A FLOAT TAKES: clipped to its margin box, one side only.
		head(exclusion.ExFnCircle(), exclusion.ExRefMargin(), 640,
			exclusion.ExRadiusLength(), 0, 3200, 0, 3200, 0, 3200)
		says(exclusion.ExRecTaken(rec, 0, geo, exclusion.ExSideStart(), 0, 0, 6400, 6400,
			0, 6400, 3000, 3400, 2) == 6400, "a margin grew a shape past its margin box")
		says(exclusion.ExRecTaken(rec, 0, geo, exclusion.ExSideStart(), 0, 0, 6400, 6400,
			0, 6400, 3000, 3400, 1) == 0, "a start float's take did not start at its margin box")
		says(exclusion.ExRecTaken(rec, 0, geo, exclusion.ExSideEnd(), 0, 0, 6400, 6400,
			0, 6400, 3000, 3400, 2) == 6400, "an end float's take did not end at its margin box")
		head(exclusion.ExFnCircle(), exclusion.ExRefMargin(), 0,
			exclusion.ExRadiusLength(), 0, 1000, 0, 3200, 0, 3200)
		says(exclusion.ExRecTaken(rec, 0, geo, exclusion.ExSideEnd(), 0, 0, 6400, 6400,
			0, 6400, 3000, 3400, 1) == 2200, "an end float's take is not the shape's start")
		says(exclusion.ExRecTaken(rec, 0, geo, exclusion.ExSideEnd(), 0, 0, 6400, 6400,
			0, 6400, 100, 200, 0) == 0, "a band the shape misses was taken")
		// INSETS THAT CROSS MEET (§3.1, Backgrounds 3 §4.5): across, a
		// vertical line where they meet -- 8000 : 4000 of 6400 -- which
		// narrows; down, a horizontal one, which is empty.
		head(exclusion.ExFnInset(), exclusion.ExRefMargin(), 0,
			0, 0, 0, 4000, 0, 0, 0, 8000)
		says(exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, 0, 6400, 0) == 1 &&
			exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, 0, 6400, 1) == 4267 &&
			exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, 0, 6400, 2) == 4267,
			fmt.Sprint("insets that cross across did not meet where they are in proportion: ",
				exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, 0, 6400, 1), " ",
				exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, 0, 6400, 2)))
		head(exclusion.ExFnInset(), exclusion.ExRefMargin(), 0,
			0, 5000, 0, 0, 0, 5000, 0, 0)
		says(exclusion.ExRecSpan(rec, 0, geo, 0, 0, 6400, 6400, 0, 6400, 0) == 0,
			"insets that cross down enclosed an area")

		// --------------------------------------------------- and the parser
		ctx := port.NewCells()
		parse := func(src string, margin int32) []int32 {
			b := []byte(src)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, b)
			cssvalues.CtxFill(ctx, 1024, 1024, 0, 0, 0, 0, 51200, 38400, 0)
			got := port.NewCells()
			port.CellsPush(got, 99)
			if exclusion.ExParseOutside(got, port.NewCells(), port.NewCells(),
				port.NewCells(), ctx, b, toks, 7, margin) == 0 {
				says(port.CellsLen(got) == 1, "a refused value left cells behind: "+src)
				return nil
			}
			var vals []int32
			for i := int32(1); i < port.CellsLen(got); i++ {
				vals = append(vals, port.CellsAt(got, i))
			}
			return vals
		}
		C, E, I, P, B := exclusion.ExFnCircle(), exclusion.ExFnEllipse(),
			exclusion.ExFnInset(), exclusion.ExFnPolygon(), exclusion.ExFnBox()
		PT := exclusion.ExFnPath()
		RP, SH := exclusion.ExFnRoundPolygon(), exclusion.ExFnShape()
		M, BO, PA, CO := exclusion.ExRefMargin(), exclusion.ExRefBorder(),
			exclusion.ExRefPadding(), exclusion.ExRefContent()
		L, CL, FA := exclusion.ExRadiusLength(), exclusion.ExRadiusClosest(),
			exclusion.ExRadiusFarthest()
		for _, c := range []struct {
			src    string
			margin int32
			want   []int32
		}{
			{"circle(50%)", 0, []int32{7, C, M, 0, 7, L, 3200, 0, 3200, 0, 3200, 0}},
			{"circle()", 640, []int32{7, C, M, 640, 7, CL, 0, 0, 3200, 0, 3200, 0}},
			{"circle(10px at left top)", 0, []int32{7, C, M, 0, 7, L, 0, 640, 0, 0, 0, 0}},
			{"circle(at top left)", 0, []int32{7, C, M, 0, 7, CL, 0, 0, 0, 0, 0, 0}},
			{"circle(at bottom center)", 0, []int32{7, C, M, 0, 7, CL, 0, 0, 3200, 0, 6400, 0}},
			{"circle(at right 1em)", 0, []int32{7, C, M, 0, 7, CL, 0, 0, 6400, 0, 0, 1024}},
			{"circle(farthest-side at 30%)", 0, []int32{7, C, M, 0, 7, FA, 0, 0, 1920, 0, 3200, 0}},
			{"CIRCLE(calc(50% + 10px)) Border-Box", 0, []int32{7, C, BO, 0, 7, L, 3200, 640, 3200, 0, 3200, 0}},
			{"padding-box circle(1px)", 0, []int32{7, C, PA, 0, 7, L, 0, 64, 3200, 0, 3200, 0}},
			{"ellipse(20px 30% at top)", 0, []int32{7, E, M, 0, 10, L, 0, 1280, L, 1920, 0, 3200, 0, 0, 0}},
			{"ellipse(closest-side farthest-side)", 0, []int32{7, E, M, 0, 10, CL, 0, 0, FA, 0, 0, 3200, 0, 3200, 0}},
			{"inset(10px)", 0, []int32{7, I, M, 0, 8, 0, 640, 0, 640, 0, 640, 0, 640}},
			{"inset(10px 20%)", 0, []int32{7, I, M, 0, 8, 0, 640, 1280, 0, 0, 640, 1280, 0}},
			{"inset(1px 2px 3px)", 0, []int32{7, I, M, 0, 8, 0, 64, 0, 128, 0, 192, 0, 128}},
			{"inset(1px 2px 3px 4px round 5px)", 0, []int32{7, I, M, 0, 24, 0, 64, 0, 128, 0, 192, 0, 256, 0, 320, 0, 320, 0, 320, 0, 320, 0, 320, 0, 320, 0, 320, 0, 320}},
			{"inset(0 round 10px 20% / 5px)", 0, []int32{7, I, M, 0, 24, 0, 0, 0, 0, 0, 0, 0, 0, 0, 640, 0, 320, 1280, 0, 0, 320, 0, 640, 0, 320, 1280, 0, 0, 320}},
			{"inset(0 round 1px 2px 3px / 4px 5px 6px 7px)", 0, []int32{7, I, M, 0, 24, 0, 0, 0, 0, 0, 0, 0, 0, 0, 64, 0, 256, 0, 128, 0, 320, 0, 192, 0, 384, 0, 128, 0, 448}},
			{"inset(1px round -2px)", 0, nil},
			{"inset(1px round)", 0, nil},
			{"inset(1px round 1px /)", 0, nil},
			{"inset(1px round 1px / 2px / 3px)", 0, nil},
			{"path('M0 0 L1 0 Z')", 0, []int32{7, PT, M, 0, 11, 0, 1, 2, 0, 0, 2, 2, 1024, 0, 4, 0}},
			{"path(evenodd, \"M0 0 L1 1\") content-box", 0, []int32{7, PT, CO, 0, 9, 1, 1, 2, 0, 0, 2, 2, 1024, 1024}},
			{"path('M0 0', 'x')", 0, nil},
			{"path(sideways, 'M0 0')", 0, nil},
			{"path('L1 1')", 0, nil},
			{"path(nonzero 'M0 0')", 0, nil},
			{"polygon(0 0, 100% 0, 0 100%)", 0, []int32{7, P, M, 0, 12, 0, 0, 0, 0, 6400, 0, 0, 0, 0, 0, 6400, 0}},
			{"polygon(evenodd, 1px 2px, 3px 4px)", 0, []int32{7, P, M, 0, 8, 0, 64, 0, 128, 0, 192, 0, 256}},
			{"content-box", 0, []int32{7, B, CO, 0, 0}},
			{"margin-box", -5, []int32{7, B, M, 0, 0}},
			{"none", 0, nil},
			{"circle(10px 20px)", 0, nil},
			{"circle(at left right)", 0, nil},
			{"circle(at 1px 2px 3px)", 0, nil},
			{"ellipse(10px)", 0, nil},
			{"inset()", 0, nil},
			{"inset(1px 2px 3px 4px 5px)", 0, nil},
			{"polygon(0 0, 10px)", 0, nil},
			{"polygon(0 0,)", 0, nil},
			{"polygon(sideways, 0 0)", 0, nil},
			{"circle() ellipse()", 0, nil},
			{"content-box border-box", 0, nil},
			{"url(a.png)", 0, nil},
			{"xywh(0 0 10px 10px)", 0, []int32{7, I, M, 0, 8, 0, 0, 6400, -640, 6400, -640, 0, 0}},
			{"xywh(10% 1px 50% 2px round 3px)", 0, []int32{7, I, M, 0, 24, 0, 64, 2560, 0, 6400, -192, 640, 0, 0, 192, 0, 192, 0, 192, 0, 192, 0, 192, 0, 192, 0, 192, 0, 192}},
			{"rect(10px auto auto 5%)", 0, []int32{7, I, M, 0, 8, 0, 640, 0, 0, 0, 0, 320, 0}},
			{"rect(auto 90% 1px auto)", 0, []int32{7, I, M, 0, 8, 0, 0, 640, 0, 6400, -64, 0, 0}},
			{"xywh(1px 2px -3px 4px)", 0, nil},
			{"rect(1px 2px 3px)", 0, nil},
			{"xywh(auto 2px 3px 4px)", 0, nil},
			{"circle(red)", 0, nil},
			// D1413: a FOUR-value <position> (css-values-4: two edges, each
			// with its offset; three values are background-position's alone)
			{"circle(at right 10% bottom 1px)", 0, []int32{7, C, M, 0, 7, CL, 0, 0, 5760, 0, 6400, -64}},
			{"circle(at top 1px left 2px)", 0, []int32{7, C, M, 0, 7, CL, 0, 0, 0, 128, 0, 64}},
			{"circle(at left 1px center)", 0, nil},
			{"circle(at center 1px top 2px)", 0, nil},
			{"circle(at left 1px right 2px)", 0, nil},
			{"circle(at left 1px top 2px 3px)", 0, nil},
			// polygon()'s `round <length>` (D1413): the radius first, then the
			// vertices; `round 0` is the polygon; a percentage is no <length>.
			{"polygon(round 2px, 0 0, 1px 1px)", 0, []int32{7, RP, M, 0, 9, 128, 0, 0, 0, 0, 0, 64, 0, 64}},
			{"polygon(evenodd round 2px, 0 0, 1px 1px)", 0, []int32{7, RP, M, 0, 9, 128, 0, 0, 0, 0, 0, 64, 0, 64}},
			{"polygon(round 0px, 0 0, 1px 1px)", 0, []int32{7, P, M, 0, 8, 0, 0, 0, 0, 0, 64, 0, 64}},
			{"polygon(round 10%, 0 0, 1px 1px)", 0, nil},
			{"polygon(round 2px 0 0, 1px 1px)", 0, nil},
			{"polygon(round -2px, 0 0, 1px 1px)", 0, nil},
			{"polygon(round evenodd, 0 0, 1px 1px)", 0, nil},
			// and shape(): its tape, the rule then a command a stride
			{"shape(from 1px 2px, close)", 0, append(append([]int32{7, SH, M, 0, 1 + 2*17, 0, 0, 0, 0, 64, 0, 128}, make([]int32, 11)...), append([]int32{2}, make([]int32, 16)...)...)},
		} {
			got := parse(c.src, c.margin)
			says(fmt.Sprint(got) == fmt.Sprint(c.want),
				fmt.Sprintf("parsing `%s`: got %v, want %v", c.src, got, c.want))
		}
		// AND THE RECORDS FOLLOW ONE ANOTHER: three floats, found by box.
		shapes := port.NewCells()
		for _, v := range []struct {
			box int32
			src string
		}{{3, "circle(1px)"}, {5, "none"}, {8, "polygon(0 0, 1px 1px, 0 1px)"}, {9, "content-box"}} {
			b := []byte(v.src)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, b)
			exclusion.ExParseOutside(shapes, port.NewCells(), port.NewCells(),
				port.NewCells(), ctx, b, toks, v.box, 0)
		}
		says(exclusion.ExRecFind(shapes, 3) == 0, "the first record was not found at 0")
		says(exclusion.ExRecFind(shapes, 5) == -1, "a box with `none` had a record")
		says(exclusion.ExRecFind(shapes, 8) == 12, "the second record was not found after the first")
		says(exclusion.ExRecFind(shapes, 9) == 29, "the third record was not found after the second")
		says(exclusion.ExRecFind(port.NewCells(), 3) == -1, "an empty arena had a record")
	}

	// ------------------------------- and what the vendored specification says
	for _, c := range []struct {
		file  string
		says  string
		times int
	}{
		{"test/clip/css-shapes-1.html",
			"lineboxesnexttoafloatareshortenedasnecessarytoavoid" +
				"intersectionswiththefloatarea", 1},
		{"test/clip/css-shapes-1.html",
			"Bydefault,thefloatareaisthefloatelement'smarginbox", 1},
		{"test/clip/css-shapes-1.html",
			"Whenashapeisusedtodefineafloatarea,theshapeisclippedtothe" +
				"float'smarginbox.Inotherwords,ashapecanonlyeverreducea" +
				"floatarea,notincreaseit", 1},
		{"test/clip/css-shapes-1.html",
			"Ifashapedoesnotencloseanyarea,theshape'sedgesarestillusedto" +
				"definethefloatarea", 1},
		{"test/clip/css-shapes-1.html",
			"Iftheshapeisonlyahorizontalline,thenitisanemptyfloatareaand" +
				"hasnoeffectonwrapping", 1},
		{"test/clip/css-shapes-1.html",
			"butthisdoesnotallowcontenttowraponbothsidesofafloat", 1},
		{"test/clip/css-shapes-1.html",
			"Leftfloatswithashape-outsidestillonlyallowcontentwrappingon" +
				"therightside,andrightfloatsonlyallowwrappingontheleft", 1},
		{"test/clip/css-shapes-1.html",
			"Contentstillwrapsonlyononesideofafloatinthiscase", 1},
		// The two polygons the section calls one float area.
		{"test/clip/css-shapes-1.html", "polygon(00,500%500%,0500%)", 1},
		// And shape-margin, which is not here and says why.
		{"test/clip/css-shapes-1.html",
			"thesmallestcontour(intheshrink-wrapsense)thatincludesallthe" +
				"pointsthatarethe", 1},
		{"test/clip/css-shapes-1.html",
			"mustbeconstructedbeforemakinganywrapdecisions", 1},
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
		says(strings.Count(flat, c.says) == c.times,
			c.file+" no longer says `"+short+"` "+
				strconv.Itoa(c.times)+" times")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  exclusion: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// stripTags is the crudest possible HTML reader and is enough: the sentences
// this gate looks for are prose, and the tags around them become spaces which
// the squeeze then removes. A `>` with no tag open is a CHARACTER, since a
// specification writes `&lt;basic-shape>` with the `<` escaped and the `>`
// not.
func stripTags(in string) string {
	out := make([]byte, 0, len(in))
	depth := 0
	for i := 0; i < len(in); i++ {
		switch in[i] {
		case '<':
			depth++
			out = append(out, ' ')
		case '>':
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

// unescape turns the entities and the typographic apostrophes back into the
// characters they stand for. `&amp;` is done LAST, because doing it first
// would turn `&amp;lt;` into `<`.
func unescape(in string) string {
	for _, p := range [][2]string{{"&lt;", "<"}, {"&gt;", ">"},
		{"&quot;", "\""}, {"&#39;", "'"}, {"&#x27;", "'"},
		{"’", "'"}, {"‘", "'"}, {"&#8217;", "'"},
		{"&amp;", "&"}} {
		in = strings.ReplaceAll(in, p[0], p[1])
	}
	return in
}
