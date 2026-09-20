// Are a rounded box's corners the ones a browser draws?
//
// css-backgrounds-3 §4.1, §4.2 and §4.5, vendored at
// test/background/css-backgrounds-3.html. The corpus is
// `test/radius/corners.txt`, written OFFLINE by kin/scripts/radiuscorpus.py
// out of Chrome's own printed paths -- SPEC §9.3 keeps Chromium out of the
// runtime, so the file is committed and this never looks for a browser.
//
// TWO LAYOUT UNITS OF SLACK, which is what reading a radius off a path
// costs: Chrome writes its coordinates as decimals and truncates its own
// arithmetic into the same 64ths this rounds into. A wrong rule here is
// whole pixels -- the mutation pass moved corners by 5 to 200 of them.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/port"
	"nome/radius"
)

type shot struct {
	name   string
	w, h   int32
	edge   int32
	border [4]int32
	spec   [16]int32
	want   [8]int32
	line   int
}

var names = []string{"the top left across", "the top left down",
	"the top right across", "the top right down",
	"the bottom right across", "the bottom right down",
	"the bottom left across", "the bottom left down"}

func minMax(a, b int32) (int32, int32) {
	if a < b {
		return a, b
	}
	return b, a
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

	path := filepath.Join(repo, "test", "radius", "corners.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var shots []shot
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if len(f) != 39 || f[0] != "case" || f[29] != "->" {
			fmt.Printf("  FAIL %s:%d: %d fields, not 39\n", path, n, len(f))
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
		one := shot{name: f[1], line: n, w: iv(3), h: iv(4), edge: iv(6)}
		for i := 0; i < 4; i++ {
			one.border[i] = iv(8 + i)
		}
		for i := 0; i < 16; i++ {
			one.spec[i] = iv(13 + i)
		}
		for i := 0; i < 8; i++ {
			one.want[i] = iv(31 + i)
		}
		shots = append(shots, one)
	}

	in, out := port.NewCells(), port.NewCells()
	worst := 0
	for _, s := range shots {
		port.CellsDrop(in, 0)
		for _, v := range s.spec {
			port.CellsPush(in, v)
		}
		radius.RdUsed(out, in, s.w, s.h)
		if s.edge == 1 {
			port.CellsDrop(in, 0)
			for i := int32(0); i < 8; i++ {
				port.CellsPush(in, port.CellsAt(out, i))
			}
			radius.RdStep(out, in, s.border[0], s.border[1], s.border[2],
				s.border[3])
		}
		bad := ""
		for i := 0; i < 8; i++ {
			// A -1 is a side where two arcs met, so the path cannot say
			// how it was divided between them.
			if s.want[i] < 0 {
				continue
			}
			d := int(port.CellsAt(out, int32(i)) - s.want[i])
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
			if d > 2 && bad == "" {
				bad = fmt.Sprintf("%s: %s is %d and Chrome says %d", s.name,
					names[i], port.CellsAt(out, int32(i)), s.want[i])
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d boxes against Chrome, worst difference %d units\n",
		len(shots), worst)

	// ----------------------------- and what a browser cannot be asked
	//
	// §4.5 is three claims about every box, and a corpus of twenty-one
	// cannot be all of them.
	{
		held, room, spare, again := 0, 0, 0, 0
		for _, r := range [][8]int32{
			{2560, 2560, 2560, 2560, 2560, 2560, 2560, 2560},
			{1280, 1280, 3200, 3200, 5120, 5120, 640, 640},
			{12800, 9600, 1920, 1280, 5760, 3840, 320, 2880},
			{16640, 16640, 16640, 16640, 16640, 16640, 16640, 16640},
			{18560, 1920, 18560, 1920, 768, 768, 768, 768},
			{0, 0, 5760, 5760, 0, 0, 0, 0},
			{1, 1, 1, 1, 1, 1, 1, 1},
		} {
			for w := int32(64); w <= 400*64; w += 1601 {
				for h := int32(64); h <= 300*64; h += 2003 {
					port.CellsDrop(in, 0)
					for _, v := range r {
						port.CellsPush(in, 0)
						port.CellsPush(in, v)
					}
					radius.RdUsed(out, in, w, h)
					var got [8]int32
					for i := 0; i < 8; i++ {
						got[i] = port.CellsAt(out, int32(i))
					}
					// `Corner curves must not overlap`, which is what the
					// whole rule is for: after it, the two radii on a side
					// fit in the side.
					if got[0]+got[2] > w+2 || got[6]+got[4] > w+2 ||
						got[1]+got[7] > h+2 || got[3]+got[5] > h+2 {
						room++
					}
					// A reduction only ever reduces.
					for i := 0; i < 8; i++ {
						if got[i] > r[i] {
							held++
						}
					}
					// `ALL corner radii are reduced by multiplying them by
					// f` -- one factor, so the ratio between any two is
					// kept. A rule that fixed each side on its own would
					// break this and nothing else.
					for i := 0; i < 8; i++ {
						for j := 0; j < 8; j++ {
							lhs := int64(got[i]) * int64(r[j])
							rhs := int64(got[j]) * int64(r[i])
							d := lhs - rhs
							if d < 0 {
								d = -d
							}
							// One rounding in each of the two products.
							if d > int64(r[i]+r[j]) {
								spare++
							}
						}
					}
					// AND THE USED RADII ARE THEMSELVES USED RADII: they
					// no longer overlap, so asking again changes nothing.
					port.CellsDrop(in, 0)
					for i := 0; i < 8; i++ {
						port.CellsPush(in, 0)
						port.CellsPush(in, got[i])
					}
					radius.RdUsed(out, in, w, h)
					for i := 0; i < 8; i++ {
						if port.CellsAt(out, int32(i)) != got[i] {
							again++
						}
					}
				}
			}
		}
		ok(room == 0, fmt.Sprintf("two radii still overran their side in"+
			" %d cases", room))
		ok(held == 0, fmt.Sprintf("a radius grew in %d cases", held))
		ok(spare == 0, fmt.Sprintf("the eight radii were not scaled by one"+
			" factor in %d pairs", spare))
		ok(again == 0, fmt.Sprintf("reducing an already reduced box moved"+
			" %d radii", again))
	}

	// §4.1's percentages are `of the corresponding dimension of the border
	// box` -- the width for a horizontal radius and the height for a
	// vertical one, which on an oblong is the difference between an
	// ellipse and a circle.
	{
		wrong := 0
		for w := int32(64); w <= 400*64; w += 1601 {
			for h := int32(64); h <= 300*64; h += 2003 {
				port.CellsDrop(in, 0)
				for i := 0; i < 8; i++ {
					port.CellsPush(in, radius.RdPercent())
					port.CellsPush(in, 1000)
				}
				radius.RdUsed(out, in, w, h)
				// A tenth, rounded half away from zero, which is
				// SPEC §7's one rounding rule and not this test's.
				for i := 0; i < 8; i += 2 {
					if port.CellsAt(out, int32(i)) != (2*w+10)/20 ||
						port.CellsAt(out, int32(i+1)) != (2*h+10)/20 {
						wrong++
					}
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a tenth of the box was not a tenth of"+
			" the right side, %d times", wrong))
	}

	// §4.2's step inwards is a subtraction `floored at zero`, and the
	// thickness each radius loses is its OWN side's.
	{
		floored, kept := 0, 0
		for r := int32(0); r <= 20000; r += 373 {
			for t := int32(0); t <= 4000; t += 271 {
				got := radius.RdInner(r, t)
				if got < 0 {
					floored++
				}
				if r-t > 0 && got != r-t {
					kept++
				}
				if r-t <= 0 && got != 0 {
					floored++
				}
			}
		}
		ok(floored == 0, fmt.Sprintf("an inner radius went below nothing"+
			" %d times", floored))
		ok(kept == 0, fmt.Sprintf("an inner radius was not the difference"+
			" %d times", kept))
	}

	// ------------------------------------------ §4.2's quarter ellipse
	//
	// `The corner is shaped as a quarter of an ellipse`, and a cubic
	// Bezier is not one. What a cubic CAN do is match the two ends and
	// the two tangents, and be wrong in between by a bounded amount --
	// so the bound is what is checked, by asking every sampled point
	// whether it is on the ellipse.
	{
		ends, tangents, off, inside := 0, 0, 0, 0
		worst := 0.0
		for _, r := range [][2]int32{{2560, 2560}, {2560, 1280},
			{640, 6400}, {19264, 12992}, {64, 64}, {12800, 64}} {
			for which := int32(0); which < 4; which++ {
				x, y := int32(64000), int32(48000)
				radius.RdCorner(out, x, y, r[0], r[1], which)
				var p [4][2]int32
				for i := 0; i < 4; i++ {
					p[i] = [2]int32{port.CellsAt(out, int32(i*2)),
						port.CellsAt(out, int32(i*2+1))}
				}
				// The centre of the ellipse the arc is a quarter of: the
				// start and the end are each on one axis of it.
				var cx, cy int32
				switch which {
				case 0:
					cx, cy = x+r[0], y+r[1]
				case 1:
					cx, cy = x-r[0], y+r[1]
				case 2:
					cx, cy = x-r[0], y-r[1]
				default:
					cx, cy = x+r[0], y-r[1]
				}
				// THE ENDS ARE EXACT, which is what a cubic can promise:
				// each is the ellipse's own point on one of its axes.
				for _, e := range [][2]int32{p[0], p[3]} {
					dx := e[0] - cx
					dy := e[1] - cy
					if !((dx == 0 && (dy == r[1] || dy == -r[1])) ||
						(dy == 0 && (dx == r[0] || dx == -r[0]))) {
						ends++
					}
				}
				// AND THE TANGENTS ARE AXIS-ALIGNED: the first control
				// point shares a coordinate with the start and the
				// second with the end, so the curve leaves each edge
				// along it and a border meets it without a kink.
				if !(p[1][0] == p[0][0] || p[1][1] == p[0][1]) ||
					!(p[2][0] == p[3][0] || p[2][1] == p[3][1]) {
					tangents++
				}
				// AND EVERY POINT ON IT IS ON THE ELLIPSE, to the bound
				// the constant is chosen for.
				for k := 0; k <= 64; k++ {
					t := float64(k) / 64
					u := 1 - t
					px := u*u*u*float64(p[0][0]) +
						3*u*u*t*float64(p[1][0]) +
						3*u*t*t*float64(p[2][0]) + t*t*t*float64(p[3][0])
					py := u*u*u*float64(p[0][1]) +
						3*u*u*t*float64(p[1][1]) +
						3*u*t*t*float64(p[2][1]) + t*t*t*float64(p[3][1])
					ax := (px - float64(cx)) / float64(r[0])
					ay := (py - float64(cy)) / float64(r[1])
					d := ax*ax + ay*ay - 1
					if d < 0 {
						d = -d
					}
					if d > worst {
						worst = d
					}
					// THE BOUND IS THE CONSTANT'S PLUS THE UNIT'S. A
					// cubic with this control point is wrong by about
					// 27 hundred-thousandths of the radius, which in
					// this measure -- the ellipse's own equation, which
					// moves twice as fast as the radius -- is 0.00055.
					// On top of that the control points are ROUNDED
					// INTO WHOLE LAYOUT UNITS, and on a corner of one
					// pixel that rounding is the larger error by far:
					// four units over the smaller radius covers it.
					small := float64(r[0])
					if float64(r[1]) < small {
						small = float64(r[1])
					}
					if d > 0.00055+4/small {
						off++
					}
					// And the curve never leaves the corner's own box,
					// which is what keeps a background inside its
					// border.
					lox, hix := minMax(p[0][0], p[3][0])
					loy, hiy := minMax(p[0][1], p[3][1])
					if px < float64(lox)-0.5 || px > float64(hix)+0.5 ||
						py < float64(loy)-0.5 || py > float64(hiy)+0.5 {
						inside++
					}
				}
			}
		}
		ok(ends == 0, fmt.Sprintf("an arc did not start or end on the"+
			" ellipse's axis %d times", ends))
		ok(tangents == 0, fmt.Sprintf("an arc did not leave its edge along"+
			" it %d times", tangents))
		ok(off == 0, fmt.Sprintf("a point on an arc was not on the ellipse"+
			" %d times", off))
		ok(inside == 0, fmt.Sprintf("an arc left its own corner %d times",
			inside))
		fmt.Printf("  arcs within %.5f of the ellipse\n", worst)
	}

	// AND EIGHT NUMBERS COME BACK, always -- unless the caller gave fewer
	// than sixteen, which is not a box.
	{
		port.CellsDrop(in, 0)
		for i := 0; i < 16; i++ {
			port.CellsPush(in, 0)
		}
		radius.RdUsed(out, in, 19264, 12992)
		eight := port.CellsLen(out) == 8
		port.CellsDrop(in, 0)
		port.CellsPush(in, 0)
		radius.RdUsed(out, in, 19264, 12992)
		ok(eight && port.CellsLen(out) == 0,
			"a box did not come back as eight radii, or a short input as"+
				" none")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  radius: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
