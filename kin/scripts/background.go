// Do a background image's tiles land where a browser puts them?
//
// css-backgrounds-3 §2.4, §2.6 and §2.9 and css-images-3 §4.3, vendored at
// test/background/. The corpus is `test/background/tiles.txt`, written
// OFFLINE by kin/scripts/backgroundcorpus.py from Chrome's own printed
// output -- SPEC §9.3 keeps Chromium out of the runtime, so the file is
// committed and this never looks for a browser.
//
// THE TOLERANCE IS TWO LAYOUT UNITS AND IT IS NOT A SHRUG. Blink measures in
// the same 1/64 px this does, but it TRUNCATES where SPEC §7 rounds half away
// from zero, and a case like `background-size: auto 23px` with `round` puts
// three of those truncations in a row: a rounded height, a width taken from
// it, and the ratio. One unit a rounding is what that costs. Two units is a
// 32nd of a pixel; every formula error in this module is whole pixels.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/background"
	"nome/port"
)

type shot struct {
	name                   string
	pw, ph, nw, nh         int32
	kx, vx, ky, vy         int32
	rx, ry                 int32
	fx, lx, px, fy, ly, py int32
	tw, th, sx, sy, ox, oy int32
	line                   int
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

	path := filepath.Join(repo, "test", "background", "tiles.txt")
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
		// case <name> area w h image w h size kx vx ky vy repeat rx ry
		// position fx lx px fy ly py -> tile w h step x y origin x y
		if len(f) != 33 || f[0] != "case" || f[23] != "->" {
			fmt.Printf("  FAIL %s:%d: %d fields, not 33\n", path, n, len(f))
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
		// The image's natural size is in whole CSS px; everything else is
		// already in layout units.
		shots = append(shots, shot{name: f[1], line: n,
			pw: iv(3), ph: iv(4), nw: iv(6) * 64, nh: iv(7) * 64,
			kx: iv(9), vx: iv(10), ky: iv(11), vy: iv(12),
			rx: iv(14), ry: iv(15),
			fx: iv(17), lx: iv(18), px: iv(19),
			fy: iv(20), ly: iv(21), py: iv(22),
			tw: iv(25), th: iv(26), sx: iv(28), sy: iv(29),
			ox: iv(31), oy: iv(32)})
	}

	out := port.NewCells()
	near := func(a, b int32) bool {
		d := a - b
		if d < 0 {
			d = -d
		}
		return d <= 2
	}
	for _, s := range shots {
		background.BgLayer(out, s.pw, s.ph, s.nw, s.nh, s.kx, s.vx, s.ky,
			s.vy, s.rx, s.ry, s.fx, s.lx, s.px, s.fy, s.ly, s.py)
		tw, th := port.CellsAt(out, 0), port.CellsAt(out, 1)
		sx, sy := port.CellsAt(out, 2), port.CellsAt(out, 3)
		ox, oy := port.CellsAt(out, 4), port.CellsAt(out, 5)
		// A repeating axis has no first tile, so what can be compared is
		// the phase.
		if s.sx > 0 && sx > 0 {
			ox = ((ox % sx) + sx) % sx
		}
		if s.sy > 0 && sy > 0 {
			oy = ((oy % sy) + sy) % sy
		}
		bad := ""
		say := func(what string, mine, theirs int32) {
			if bad == "" {
				bad = fmt.Sprintf("%s: %s is %d and Chrome says %d",
					s.name, what, mine, theirs)
			}
		}
		if !near(tw, s.tw) {
			say("the tile's width", tw, s.tw)
		}
		if !near(th, s.th) {
			say("the tile's height", th, s.th)
		}
		// A step of -1 is an axis where only one tile fits: Chrome still
		// writes a pattern there, padded and with a step wider than the
		// area, and that number is not a tiling period.
		if s.sx >= 0 && !near(sx, s.sx) {
			say("the step across", sx, s.sx)
		}
		if s.sy >= 0 && !near(sy, s.sy) {
			say("the step down", sy, s.sy)
		}
		if !near(ox, s.ox) {
			say("the offset across", ox, s.ox)
		}
		if !near(oy, s.oy) {
			say("the offset down", oy, s.oy)
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d layers against Chrome\n", len(shots))

	// ------------------------------- and what a browser cannot be asked
	//
	// §4.3.2's two constraints are dropped from the corpus because Chrome
	// ROUNDS them to whole CSS px -- a 2:1 image in a 301x203 area comes
	// back 301x151 where the arithmetic says 301x150.5 -- so they are
	// checked against the sentence instead. `contain` is `the largest
	// rectangle that has the object's natural aspect ratio and additionally
	// has neither width nor height larger than the constraint rectangle's`,
	// and every clause of that is a test.
	{
		inside, ratio, touches := 0, 0, 0
		covers, cratio, ctouches := 0, 0, 0
		order := 0
		for _, n := range [][2]int32{{8 * 64, 4 * 64}, {4 * 64, 8 * 64},
			{6 * 64, 6 * 64}, {13 * 64, 7 * 64}, {1 * 64, 40 * 64},
			{97 * 64, 3 * 64}} {
			for pw := int32(64); pw <= 400*64; pw += 907 {
				for ph := int32(64); ph <= 300*64; ph += 1303 {
					fw := background.BgFit(n[0], n[1], pw, ph, 0, 0)
					fh := background.BgFit(n[0], n[1], pw, ph, 1, 0)
					cw := background.BgFit(n[0], n[1], pw, ph, 0, 1)
					ch := background.BgFit(n[0], n[1], pw, ph, 1, 1)
					if fw > pw || fh > ph {
						inside++
					}
					if cw < pw || ch < ph {
						covers++
					}
					// One side is exact, which is what `largest` and
					// `smallest` come to: a rectangle that touched
					// neither side could grow or shrink.
					if fw != pw && fh != ph {
						touches++
					}
					if cw != pw && ch != ph {
						ctouches++
					}
					// The ratio is kept. A scaled length is rounded once,
					// so the cross-multiplication is allowed to differ by
					// the larger side -- which is the rounding, not a
					// tolerance on the shape.
					if off(fw*n[1], fh*n[0], n[0]+n[1]) {
						ratio++
					}
					if off(cw*n[1], ch*n[0], n[0]+n[1]) {
						cratio++
					}
					// And nothing that fits is bigger than what covers.
					if fw > cw || fh > ch {
						order++
					}
				}
			}
		}
		ok(inside == 0, fmt.Sprintf("contain left the area in %d cases",
			inside))
		ok(covers == 0, fmt.Sprintf("cover failed to reach the edge in %d"+
			" cases", covers))
		ok(touches == 0, fmt.Sprintf("contain touched neither side in %d"+
			" cases", touches))
		ok(ctouches == 0, fmt.Sprintf("cover touched neither side in %d"+
			" cases", ctouches))
		ok(ratio == 0, fmt.Sprintf("contain lost the aspect ratio in %d"+
			" cases", ratio))
		ok(cratio == 0, fmt.Sprintf("cover lost the aspect ratio in %d"+
			" cases", cratio))
		ok(order == 0, fmt.Sprintf("a contained size beat a covering one"+
			" in %d cases", order))
		// AND THE DIVERGENCE ITSELF, stated as a number rather than as a
		// remark: the 2:1 image in Chrome's own 301x203 area.
		ok(background.BgFit(8*64, 4*64, 301*64, 203*64, 0, 0) == 301*64 &&
			background.BgFit(8*64, 4*64, 301*64, 203*64, 1, 0) ==
				150*64+32,
			"contain of a 2:1 image in 301x203 is not 301x150.5")
	}

	// §2.9's rounding: `X' = W / round(W / X)`, where round returns the
	// nearest natural number. Two things follow from that and neither is
	// the formula restated.
	{
		exact, idem, atleast := 0, 0, 0
		area := int32(19264)
		for k := int32(1); k <= 64; k++ {
			// A tile that ALREADY fits a whole number of times comes back
			// unchanged. Any rounding that went the wrong way would move
			// it.
			tile := area / k
			if area%k == 0 && background.BgRounded(tile, area) != tile {
				exact++
			}
		}
		for tile := int32(1); tile <= 3*19264; tile += 37 {
			got := background.BgRounded(tile, area)
			if background.BgRounded(got, area) != got {
				idem++
			}
			// `An integer GREATER THAN ZERO`: a tile wider than twice the
			// area would otherwise round to no copies at all, and a
			// division by nothing is not a size.
			if got <= 0 || got > area {
				atleast++
			}
		}
		ok(exact == 0, fmt.Sprintf("rounding moved a tile that already"+
			" fitted, %d times", exact))
		ok(idem == 0, fmt.Sprintf("rounding a rounded tile moved it again,"+
			" %d times", idem))
		ok(atleast == 0, fmt.Sprintf("rounding gave a tile of nought or"+
			" one larger than the area, %d times", atleast))
	}

	// §2.6's offsets, at the two ends and the middle.
	{
		ends, middle, mirror := 0, 0, 0
		for _, area := range []int32{19264, 12992, 64, 100000} {
			for _, tile := range []int32{1, 63, 512, 12992, 19264, 40000} {
				if background.BgOffset(area, tile, 0, 0, 0) != 0 {
					ends++
				}
				// `A value pair of 100% 100% places the lower right corner
				// of the image in the lower right corner of the area` --
				// exactly, whatever the rounding did on the way.
				if background.BgOffset(area, tile, 0, 0, 10000)+tile !=
					area {
					ends++
				}
				half := background.BgOffset(area, tile, 0, 0, 5000)
				if off(2*half+tile, area, 2) {
					middle++
				}
				// An offset from the far edge is the same point reached
				// the other way round.
				for _, l := range []int32{0, 64, 704, -256} {
					if background.BgOffset(area, tile, 1, l, 0) !=
						area-tile-l {
						mirror++
					}
				}
			}
		}
		ok(ends == 0, fmt.Sprintf("0%% or 100%% missed the edge %d times",
			ends))
		ok(middle == 0, fmt.Sprintf("50%% did not centre the tile %d times",
			middle))
		ok(mirror == 0, fmt.Sprintf("an offset from the far edge is not the"+
			" same point %d times", mirror))
	}

	// §2.4's `space`, which Chrome's print path rasterises away -- so the
	// sentence is what checks it. `The first and last images touch the
	// edges of the area`, which pins the step exactly; `the value of
	// background-position for this direction is ignored unless there is not
	// enough space for two copies`, which pins when it does not.
	{
		spread, held, ignored := 0, 0, 0
		out := port.NewCells()
		for _, area := range []int32{19264, 12992, 5000, 640} {
			for tile := int32(64); tile <= area+2000; tile += 129 {
				n := background.BgFits(area, tile)
				step := background.BgStep(area, tile, background.BgSpace())
				if n >= 2 {
					// n copies, the first at nothing and the last ending
					// on the far edge, to within the one rounding the
					// division allows.
					if off((n-1)*step+tile, area, n) {
						spread++
					}
					if step < tile {
						held++
					}
				} else if step != 0 {
					held++
				}
				background.BgLayer(out, area, area, 512, 256,
					background.BgLength(), tile, background.BgLength(),
					tile, background.BgSpace(), background.BgSpace(),
					0, 704, 0, 0, 704, 0)
				got := port.CellsAt(out, 4)
				if n >= 2 && got != 0 {
					ignored++
				}
				if n < 2 && got != 704 {
					ignored++
				}
			}
		}
		ok(spread == 0, fmt.Sprintf("spaced tiles did not reach both edges"+
			" %d times", spread))
		ok(held == 0, fmt.Sprintf("a spaced step was shorter than the tile"+
			" or set without room, %d times", held))
		ok(ignored == 0, fmt.Sprintf("`space` used the position when it"+
			" should not have, or dropped it when it should not, %d times",
			ignored))
	}

	// AND A LAYER IS SIX NUMBERS, always, whatever it was asked.
	{
		out := port.NewCells()
		wrong := 0
		for kx := int32(0); kx < 5; kx++ {
			for rx := int32(0); rx < 4; rx++ {
				background.BgLayer(out, 19264, 12992, 512, 256, kx, 3300,
					kx, 1472, rx, rx, 0, 704, 2500, 1, 448, 7500)
				if port.CellsLen(out) != 6 {
					wrong++
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a layer came back with something other"+
			" than six numbers %d times", wrong))
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  background: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// Two numbers that should be equal, with slack for the roundings named at
// the call.
func off(a, b, slack int32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d > slack
}
