// Does a replaced element's content land where a browser puts it?
//
// css-images-3 §4.5 and §4.6, vendored at test/background/css-images-3.html.
// The corpus is `test/objectfit/fits.txt`, written OFFLINE by
// kin/scripts/objectfitcorpus.py from Chrome's own printed output -- SPEC
// §9.3 keeps Chromium out of the runtime, so the file is committed and this
// never looks for a browser.
//
// THE TOLERANCE IS A PIXEL. Chrome rounds a replaced element's paint
// rectangle to whole CSS px -- a `contain` of 150.5 comes back 151 -- which
// is nothing next to what the five values of `object-fit` differ by: 8x4
// against 301x203 against 406x203.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/background"
	"nome/objectfit"
	"nome/port"
)

type shot struct {
	name                     string
	bw, bh, nw, nh, rw, rh   int32
	fit                      int32
	fx, lx, pcx, fy, ly, pcy int32
	w, h, x, y               int32
	line                     int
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

	path := filepath.Join(repo, "test", "objectfit", "fits.txt")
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
		// case <name> box w h image w h rw rh fit k position fx lx px fy
		// ly py -> content w h at x y
		if len(f) != 26 || f[0] != "case" || f[19] != "->" {
			fmt.Printf("  FAIL %s:%d: %d fields, not 26\n", path, n, len(f))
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
		px := func(at int) int32 {
			v := iv(at)
			if v < 0 {
				return -1
			}
			return v * 64
		}
		shots = append(shots, shot{name: f[1], line: n,
			bw: iv(3), bh: iv(4), nw: px(6), nh: px(7),
			rw: iv(8), rh: iv(9), fit: iv(11),
			fx: iv(13), lx: iv(14), pcx: iv(15),
			fy: iv(16), ly: iv(17), pcy: iv(18),
			w: iv(21), h: iv(22), x: iv(24), y: iv(25)})
	}

	out := port.NewCells()
	worst := 0
	near := func(a, b int32) bool {
		d := a - b
		if d < 0 {
			d = -d
		}
		if int(d) > worst {
			worst = int(d)
		}
		return d <= 64
	}
	for _, s := range shots {
		objectfit.OfPlace(out, s.fit, s.nw, s.nh, s.rw, s.rh, s.bw, s.bh,
			s.fx, s.lx, s.pcx, s.fy, s.ly, s.pcy)
		bad := ""
		say := func(what string, mine, theirs int32) {
			if bad == "" {
				bad = fmt.Sprintf("%s: %s is %d and Chrome says %d",
					s.name, what, mine, theirs)
			}
		}
		if !near(port.CellsAt(out, 0), s.w) {
			say("the content's width", port.CellsAt(out, 0), s.w)
		}
		if !near(port.CellsAt(out, 1), s.h) {
			say("the content's height", port.CellsAt(out, 1), s.h)
		}
		if !near(port.CellsAt(out, 2), s.x) {
			say("the offset across", port.CellsAt(out, 2), s.x)
		}
		if !near(port.CellsAt(out, 3), s.y) {
			say("the offset down", port.CellsAt(out, 3), s.y)
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d elements against Chrome, worst difference %d units\n",
		len(shots), worst)

	// ----------------------------- and what a browser cannot be asked
	//
	// The five values are defined by pointing at each other, and those
	// pointers are laws over every box rather than over the two dozen
	// above.
	{
		fills, scales, picks, empty := 0, 0, 0, 0
		// A CONTENT WITH ONE NATURAL DIMENSION AND NO RATIO is what makes
		// `scale-down`'s second comparison reachable. With a ratio, `none`
		// and `contain` are the same shape and either axis answers for
		// both -- which is the specification's own argument that `smaller`
		// is well-defined -- so a sweep of ordinary images cannot tell a
		// two-axis test from a one-axis one. A content 300 tall with no
		// width and no ratio can: it is the box's width either way, and
		// only its height says which is smaller.
		for _, n := range [][4]int32{{8, 4, 8, 4}, {4, 8, 4, 8},
			{6, 6, 6, 6}, {13, 3, 13, 3}, {400, 300, 400, 300},
			{1, 40, 1, 40}, {-1, 300, 0, 0}, {400, -1, 0, 0},
			{-1, -1, 0, 0}, {-1, -1, 13, 7}} {
			nw, nh := n[0]*64, n[1]*64
			if n[0] < 0 {
				nw = -1
			}
			if n[1] < 0 {
				nh = -1
			}
			for bw := int32(64); bw <= 400*64; bw += 907 {
				for bh := int32(64); bh <= 300*64; bh += 1303 {
					// `fill` is `the element's used width and height`,
					// and nothing else about the content matters.
					if objectfit.OfSize(objectfit.OfFill(), nw, nh, n[2],
						n[3], bw, bh, 0) != bw ||
						objectfit.OfSize(objectfit.OfFill(), nw, nh, n[2],
							n[3], bw, bh, 1) != bh {
						fills++
					}
					// `scale-down` is `none or contain, whichever would
					// result in a smaller concrete object size` -- so it
					// is one of the two, exactly, and never the larger.
					sw := objectfit.OfSize(objectfit.OfScaleDown(), nw, nh,
						n[2], n[3], bw, bh, 0)
					sh := objectfit.OfSize(objectfit.OfScaleDown(), nw, nh,
						n[2], n[3], bw, bh, 1)
					ow := objectfit.OfSize(objectfit.OfNone(), nw, nh, n[2],
						n[3], bw, bh, 0)
					oh := objectfit.OfSize(objectfit.OfNone(), nw, nh, n[2],
						n[3], bw, bh, 1)
					cw := objectfit.OfSize(objectfit.OfContain(), nw, nh,
						n[2], n[3], bw, bh, 0)
					ch := objectfit.OfSize(objectfit.OfContain(), nw, nh,
						n[2], n[3], bw, bh, 1)
					if !((sw == ow && sh == oh) || (sw == cw && sh == ch)) {
						picks++
					}
					if sw > ow || sh > oh || sw > cw || sh > ch {
						scales++
					}
					// And nothing is ever nothing: a box with room in it
					// gets a content with room in it.
					for _, fit := range []int32{objectfit.OfFill(),
						objectfit.OfContain(), objectfit.OfCover(),
						objectfit.OfNone(), objectfit.OfScaleDown()} {
						if objectfit.OfSize(fit, nw, nh, n[2], n[3], bw, bh,
							0) <= 0 ||
							objectfit.OfSize(fit, nw, nh, n[2], n[3], bw,
								bh, 1) <= 0 {
							empty++
						}
					}
				}
			}
		}
		ok(fills == 0, fmt.Sprintf("`fill` was not the box in %d cases",
			fills))
		ok(picks == 0, fmt.Sprintf("`scale-down` was neither `none` nor"+
			" `contain` in %d cases", picks))
		ok(scales == 0, fmt.Sprintf("`scale-down` was the larger of the"+
			" two in %d cases", scales))
		ok(empty == 0, fmt.Sprintf("a content came out with no size in %d"+
			" cases", empty))
	}

	// `none` is `the default sizing algorithm with NO SPECIFIED SIZE`, so
	// with a content that has both natural dimensions the box cannot reach
	// it at all -- which is the difference between `none` and every other
	// value, and the reason it can overflow.
	{
		moved := 0
		for bw := int32(64); bw <= 400*64; bw += 907 {
			for bh := int32(64); bh <= 300*64; bh += 1303 {
				if objectfit.OfSize(objectfit.OfNone(), 832, 448, 13, 7, bw,
					bh, 0) != 832 ||
					objectfit.OfSize(objectfit.OfNone(), 832, 448, 13, 7,
						bw, bh, 1) != 448 {
					moved++
				}
			}
		}
		ok(moved == 0, fmt.Sprintf("`none` looked at the box %d times",
			moved))
	}

	// §4.6: the position is `resolved using the concrete object size as the
	// object area and the content box as the positioning area` -- the same
	// sentence as §2.6's, so it had better be the same arithmetic.
	{
		apart := 0
		for _, fit := range []int32{objectfit.OfFill(), objectfit.OfContain(),
			objectfit.OfCover(), objectfit.OfNone(),
			objectfit.OfScaleDown()} {
			for _, pc := range []int32{0, 2500, 5000, 10000} {
				for _, l := range []int32{0, 704, -256} {
					bw, bh := int32(19264), int32(12992)
					objectfit.OfPlace(out, fit, 832, 448, 13, 7, bw, bh,
						0, l, pc, 1, l, pc)
					w := port.CellsAt(out, 0)
					h := port.CellsAt(out, 1)
					if port.CellsAt(out, 2) !=
						background.BgOffset(bw, w, 0, l, pc) {
						apart++
					}
					if port.CellsAt(out, 3) !=
						background.BgOffset(bh, h, 1, l, pc) {
						apart++
					}
				}
			}
		}
		ok(apart == 0, fmt.Sprintf("`object-position` and"+
			" `background-position` disagree in %d cases", apart))
	}

	// AND A PLACEMENT IS FOUR NUMBERS, always.
	{
		wrong := 0
		for fit := int32(0); fit < objectfit.OfFits(); fit++ {
			objectfit.OfPlace(out, fit, 832, 448, 13, 7, 19264, 12992,
				0, 704, 2500, 1, 448, 7500)
			if port.CellsLen(out) != 4 {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("a placement came back with something"+
			" other than four numbers %d times", wrong))
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  objectfit: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
