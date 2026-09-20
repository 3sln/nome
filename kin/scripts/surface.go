// Does coverage and a colour make the pixel CSS Compositing says it does?
//
// CSS Compositing and Blending 1 §5.1 is two lines of arithmetic and the
// corpus is its own four examples plus the corners of the same two lines.
// The specification writes every value as a fraction of one; the engine works
// in bytes, so the gate scales and allows TWO LEVELS -- which is what
// rounding an alpha of a half into a byte costs, twice over.
//
// THREE THINGS THE CORPUS CANNOT SAY, checked as laws over a sweep instead:
//
//   - A PREMULTIPLIED CHANNEL NEVER EXCEEDS ITS ALPHA. That is what the
//     representation means, and `su-over` is supposed to preserve it without
//     a clamp -- `round(255 * as / 255)` is `as` exactly.
//   - SOURCE-OVER IS ASSOCIATIVE, to within the rounding. Compositing a over
//     b over c in either grouping is the same pixel, which is the property
//     that lets a painter draw in any order within a layer.
//   - AND OUTSIDE THE BUFFER IS TRANSPARENT BLACK AND STAYS THAT WAY. A
//     glyph that falls off the edge of a page is an ordinary thing.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"nome/blend"
	"nome/glyphpath"
	"nome/outline"
	"nome/port"
	"nome/raster"
	"nome/surface"
)

type mulRow struct {
	a, b, want int32
	line       int
}

type row struct {
	cb   [3]float64
	ab   float64
	cs   [3]float64
	as   float64
	want [4]float64
	line int
}

func byteOf(v float64) int32 {
	return int32(math.Round(v * 255))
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

	path := filepath.Join(repo, "test", "surface", "composites.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var rows []row
	var muls []mulRow
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if f[0] == "mul" {
			if len(f) != 5 || f[3] != "->" {
				fmt.Printf("  FAIL %s:%d: a `mul` wants two numbers, `->` "+
					"and one\n", path, n)
				os.Exit(1)
			}
			iv := func(t string) int32 {
				v, _ := strconv.Atoi(t)
				return int32(v)
			}
			muls = append(muls, mulRow{iv(f[1]), iv(f[2]), iv(f[4]), n})
			continue
		}
		if f[0] != "over" || len(f) != 14 || f[9] != "->" {
			fmt.Printf("  FAIL %s:%d: an `over` wants eight numbers, `->` "+
				"and four\n", path, n)
			os.Exit(1)
		}
		num := func(t string) float64 {
			v, err := strconv.ParseFloat(t, 64)
			if err != nil {
				fmt.Printf("  FAIL %s:%d: %q is not a number\n", path, n, t)
				os.Exit(1)
			}
			return v
		}
		r := row{line: n}
		for i := 0; i < 3; i++ {
			r.cb[i] = num(f[1+i])
			r.cs[i] = num(f[5+i])
		}
		r.ab, r.as = num(f[4]), num(f[8])
		for i := 0; i < 4; i++ {
			r.want[i] = num(f[10+i])
		}
		rows = append(rows, r)
	}
	fh.Close()

	// THE ROUNDING RULE ITSELF, which §5.1 does not state and SPEC §13.3
	// says must be written down: half away from zero, once, for every
	// fraction of 255 in this file.
	for _, m := range muls {
		if got := surface.SuMul(m.a, m.b); got != m.want {
			note(fmt.Sprintf("line %d: %d x %d is %d and should be %d",
				m.line, m.a, m.b, got, m.want))
			continue
		}
		pass++
	}

	buf := port.NewCells()
	for _, r := range rows {
		surface.SuNew(buf, 1, 1)
		ab := byteOf(r.ab)
		// the backdrop goes in premultiplied, which is what the buffer holds
		surface.SuSet(buf, 0, 0, surface.SuMul(byteOf(r.cb[0]), ab),
			surface.SuMul(byteOf(r.cb[1]), ab),
			surface.SuMul(byteOf(r.cb[2]), ab), ab)
		surface.SuOver(buf, 0, 0, byteOf(r.cs[0]), byteOf(r.cs[1]),
			byteOf(r.cs[2]), byteOf(r.as))
		bad := false
		for c := 0; c < 4; c++ {
			got := surface.SuGet(buf, 0, 0, int32(c))
			want := byteOf(r.want[c])
			if d := got - want; d > 2 || d < -2 {
				note(fmt.Sprintf("line %d: channel %d is %d and §5.1 says "+
					"%d", r.line, c, got, want))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++
	}

	// A PREMULTIPLIED CHANNEL NEVER EXCEEDS ITS ALPHA, over every backdrop
	// and source the byte range has at a coarse step -- which is the
	// invariant `su-over` is supposed to keep without a clamp.
	bad := 0
	for ab := int32(0); ab <= 255; ab += 17 {
		for cb := int32(0); cb <= 255; cb += 17 {
			for as := int32(0); as <= 255; as += 17 {
				for cs := int32(0); cs <= 255; cs += 51 {
					surface.SuNew(buf, 1, 1)
					surface.SuSet(buf, 0, 0, surface.SuMul(cb, ab),
						surface.SuMul(cb, ab), surface.SuMul(cb, ab), ab)
					surface.SuOver(buf, 0, 0, cs, cs, cs, as)
					a := surface.SuGet(buf, 0, 0, 3)
					for c := int32(0); c < 3; c++ {
						if v := surface.SuGet(buf, 0, 0, c); v > a ||
							v < 0 || a > 255 {
							bad++
						}
					}
				}
			}
		}
	}
	if bad > 0 {
		note(fmt.Sprintf("%d channels came out above their own alpha", bad))
	} else {
		pass++
	}

	// A TRANSPARENT SOURCE CHANGES NOTHING, exactly -- not nearly.
	bad = 0
	for cb := int32(0); cb <= 255; cb += 5 {
		surface.SuNew(buf, 1, 1)
		surface.SuSet(buf, 0, 0, cb, cb/2, cb/3, 255)
		before := [4]int32{}
		for c := int32(0); c < 4; c++ {
			before[c] = surface.SuGet(buf, 0, 0, c)
		}
		surface.SuOver(buf, 0, 0, 255, 128, 64, 0)
		for c := int32(0); c < 4; c++ {
			if surface.SuGet(buf, 0, 0, c) != before[c] {
				bad++
			}
		}
	}
	if bad > 0 {
		note(fmt.Sprintf("a transparent source moved %d channels", bad))
	} else {
		pass++
	}

	// AND AN OPAQUE SOURCE REPLACES IT, exactly.
	bad = 0
	for cb := int32(0); cb <= 255; cb += 5 {
		surface.SuNew(buf, 1, 1)
		surface.SuSet(buf, 0, 0, cb, cb/2, cb/3, 255)
		surface.SuOver(buf, 0, 0, 10, 200, 90, 255)
		if surface.SuGet(buf, 0, 0, 0) != 10 ||
			surface.SuGet(buf, 0, 0, 1) != 200 ||
			surface.SuGet(buf, 0, 0, 2) != 90 ||
			surface.SuGet(buf, 0, 0, 3) != 255 {
			bad++
		}
	}
	if bad > 0 {
		note(fmt.Sprintf("an opaque source failed to replace %d backdrops",
			bad))
	} else {
		pass++
	}

	// SOURCE-OVER IS ASSOCIATIVE to within the rounding: a over (b over c)
	// and (a over b) over c are the same pixel. The corpus cannot say this
	// because it has one composite per row.
	worst := int32(0)
	for a1 := int32(0); a1 <= 255; a1 += 37 {
		for a2 := int32(0); a2 <= 255; a2 += 37 {
			for a3 := int32(0); a3 <= 255; a3 += 37 {
				one, two := port.NewCells(), port.NewCells()
				surface.SuNew(one, 1, 1)
				surface.SuNew(two, 1, 1)
				// bottom, then middle, then top -- painted in that order
				// either way, so the only question is the arithmetic
				surface.SuOver(one, 0, 0, 200, 40, 10, a1)
				surface.SuOver(one, 0, 0, 10, 200, 40, a2)
				surface.SuOver(one, 0, 0, 40, 10, 200, a3)
				// the same three, with the upper two composited together
				// first and the result laid over the bottom one
				mid := port.NewCells()
				surface.SuNew(mid, 1, 1)
				surface.SuOver(mid, 0, 0, 10, 200, 40, a2)
				surface.SuOver(mid, 0, 0, 40, 10, 200, a3)
				surface.SuOver(two, 0, 0, 200, 40, 10, a1)
				ma := surface.SuGet(mid, 0, 0, 3)
				surface.SuOver(two, 0, 0,
					surface.SuUnpremul(surface.SuGet(mid, 0, 0, 0), ma),
					surface.SuUnpremul(surface.SuGet(mid, 0, 0, 1), ma),
					surface.SuUnpremul(surface.SuGet(mid, 0, 0, 2), ma), ma)
				for c := int32(0); c < 4; c++ {
					d := surface.SuGet(one, 0, 0, c) -
						surface.SuGet(two, 0, 0, c)
					if d < 0 {
						d = -d
					}
					if d > worst {
						worst = d
					}
				}
			}
		}
	}
	// the two groupings differ only by the rounding of the middle pixel's
	// own unpremultiply, which is at most a few levels
	if worst > 4 {
		note(fmt.Sprintf("source-over is off by %d between groupings", worst))
	} else {
		pass++
	}

	// UNPREMULTIPLYING UNDOES PREMULTIPLYING, for any alpha that has room
	// to hold the colour.
	bad = 0
	for a := int32(1); a <= 255; a++ {
		for c := int32(0); c <= 255; c += 5 {
			back := surface.SuUnpremul(surface.SuMul(c, a), a)
			slack := int32(255)/a + 1
			if d := back - c; d > slack || d < -slack {
				bad++
			}
		}
	}
	if bad > 0 {
		note(fmt.Sprintf("%d channels did not survive a round trip", bad))
	} else {
		pass++
	}
	if surface.SuUnpremul(0, 0) != 0 {
		note("a transparent pixel has a colour")
	} else {
		pass++
	}

	// A BUFFER IS NOT SQUARE, and a row is found by its WIDTH. A
	// sixteen-wide, two-tall buffer answers differently from a two-wide,
	// sixteen-tall one, and a square test cannot tell them apart.
	{
		wide := port.NewCells()
		surface.SuNew(wide, 16, 2)
		surface.SuSet(wide, 15, 1, 200, 200, 200, 200)
		if surface.SuGet(wide, 15, 1, 3) != 200 {
			note("the last pixel of a wide buffer is not where it should be")
		} else {
			pass++
		}
		lit := 0
		for x := int32(0); x < 16; x++ {
			for y := int32(0); y < 2; y++ {
				if surface.SuGet(wide, x, y, 3) != 0 {
					lit++
				}
			}
		}
		if lit != 1 {
			note(fmt.Sprintf("one pixel was written and %d are lit", lit))
		} else {
			pass++
		}

		// NO TWO PIXELS ARE THE SAME PIXEL. A wrong stride that the reader
		// SHARES is invisible to a write-then-read: the value comes back
		// from wherever it went. What it cannot hide is two coordinates
		// landing on one cell, so every pixel is given its own number and
		// they are all asked for afterwards.
		surface.SuNew(wide, 16, 2)
		for x := int32(0); x < 16; x++ {
			for y := int32(0); y < 2; y++ {
				v := 1 + x + y*16
				surface.SuSet(wide, x, y, v, v, v, v)
			}
		}
		clash := 0
		for x := int32(0); x < 16; x++ {
			for y := int32(0); y < 2; y++ {
				if surface.SuGet(wide, x, y, 3) != 1+x+y*16 {
					clash++
				}
			}
		}
		if clash > 0 {
			note(fmt.Sprintf("%d pixels of a 16x2 buffer share a cell",
				clash))
		} else {
			pass++
		}

		// AND A ROW STARTS WHERE IT WAS TOLD TO. A glyph at the left
		// margin begins off the edge of the page.
		cov := port.NewCells()
		for i := int32(0); i < 6; i++ {
			port.CellsPush(cov, 255)
		}
		surface.SuNew(wide, 16, 2)
		surface.SuRow(wide, 0, 3, cov, 255, 255, 255, 255)
		for x := int32(0); x < 16; x++ {
			want := int32(0)
			if x >= 3 && x < 9 {
				want = 255
			}
			if surface.SuGet(wide, 0, x, 3) != 0 && x < 2 {
				note("a row wrote into the wrong line")
				break
			}
			if surface.SuGet(wide, x, 0, 3) != want {
				note(fmt.Sprintf("a row at 3 lit pixel %d as %d, wanted %d",
					x, surface.SuGet(wide, x, 0, 3), want))
				break
			}
		}
		pass++
		surface.SuNew(wide, 16, 2)
		surface.SuRow(wide, 0, -2, cov, 255, 255, 255, 255)
		for x := int32(0); x < 16; x++ {
			want := int32(0)
			if x < 4 {
				want = 255
			}
			if surface.SuGet(wide, x, 0, 3) != want {
				note(fmt.Sprintf("a row at -2 lit pixel %d as %d, wanted "+
					"%d", x, surface.SuGet(wide, x, 0, 3), want))
				break
			}
		}
		pass++
	}

	// A PIXEL WRITTEN OUTRIGHT IS CLAMPED TO ITS OWN ALPHA, because a
	// channel above its alpha is not a colour this representation has and
	// a caller can write anything.
	{
		one := port.NewCells()
		surface.SuNew(one, 1, 1)
		surface.SuSet(one, 0, 0, 255, 200, 100, 50)
		ok := true
		for c := int32(0); c < 3; c++ {
			if surface.SuGet(one, 0, 0, c) > 50 {
				ok = false
			}
		}
		if !ok || surface.SuGet(one, 0, 0, 3) != 50 {
			note("a pixel written above its alpha was not clamped")
		} else {
			pass++
		}
		surface.SuSet(one, 0, 0, 300, -5, 100, 300)
		if surface.SuGet(one, 0, 0, 0) != 255 ||
			surface.SuGet(one, 0, 0, 1) != 0 ||
			surface.SuGet(one, 0, 0, 3) != 255 {
			note("a pixel written outside the byte range was not clamped")
		} else {
			pass++
		}
	}

	// OUTSIDE THE BUFFER IS TRANSPARENT BLACK AND STAYS THAT WAY.
	surface.SuNew(buf, 3, 2)
	if surface.SuWidth(buf) != 3 || surface.SuHeight(buf) != 2 {
		note("a buffer forgot its own size")
	} else {
		pass++
	}
	before := port.CellsLen(buf)
	for _, p := range [][2]int32{{-1, 0}, {0, -1}, {3, 0}, {0, 2},
		{99, 99}, {-99, -99}} {
		surface.SuOver(buf, p[0], p[1], 255, 255, 255, 255)
		surface.SuSet(buf, p[0], p[1], 255, 255, 255, 255)
		if surface.SuGet(buf, p[0], p[1], 3) != 0 {
			note(fmt.Sprintf("%d,%d is outside and is not transparent",
				p[0], p[1]))
		}
	}
	if port.CellsLen(buf) != before {
		note("a write outside the buffer changed its size")
	} else {
		pass++
	}
	sum := int32(0)
	for x := int32(0); x < 3; x++ {
		for y := int32(0); y < 2; y++ {
			for c := int32(0); c < 4; c++ {
				sum += surface.SuGet(buf, x, y, c)
			}
		}
	}
	if sum != 0 {
		note("a write outside the buffer landed inside it")
	} else {
		pass++
	}

	// AND THE WHOLE STACK IN ONE LINE: a glyph rasterised, then blitted.
	// The alpha in the buffer is the coverage times the colour's alpha, so
	// the two totals have to agree -- which is what says the row the
	// rasteriser produced is the row the blitter consumed.
	{
		b, err := os.ReadFile(filepath.Join(repo, "test", "fonts",
			"SubsetLatin.ttf"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		pts, ends := port.NewCells(), port.NewCells()
		flags, xs, ys := port.NewCells(), port.NewCells(), port.NewCells()
		edges, acc, hits := port.NewCells(), port.NewCells(), port.NewCells()
		page := port.NewCells()
		surface.SuNew(page, 64, 64)
		coverage, alpha := int32(0), int32(0)
		drawn := 0
		for gid := int32(1); gid < 40; gid++ {
			if outline.OgOutline(b, gid, pts, ends, flags, xs,
				ys) != outline.OgOk() {
				continue
			}
			if port.CellsLen(ends) == 0 {
				continue
			}
			drawn++
			glyphpath.GyTruetype(pts, ends, 3072, 2048, 0, 48*256, edges)
			surface.SuNew(page, 64, 64)
			coverage, alpha = 0, 0
			// A HALF-TRANSPARENT COLOUR, not an opaque one: `su-mul x 255`
			// is `x`, so an opaque fill cannot tell the coverage from the
			// alpha it is supposed to be multiplying.
			for py := int32(0); py < 64; py++ {
				raster.RaRow(edges, raster.RaNonzero(), py, 0, 64, acc, hits)
				for x := int32(0); x < 64; x++ {
					coverage += surface.SuMul(137, port.CellsAt(acc, x))
				}
				surface.SuRow(page, py, 0, acc, 0, 0, 0, 137)
			}
			for x := int32(0); x < 64; x++ {
				for y := int32(0); y < 64; y++ {
					alpha += surface.SuGet(page, x, y, 3)
				}
			}
			if coverage != alpha {
				note(fmt.Sprintf("glyph %d covers %d and inks %d", gid,
					coverage, alpha))
				break
			}
		}
		if drawn == 0 {
			note("no glyph was drawn")
		} else {
			pass++
		}
		// AND BLACK STAYS BLACK: an opaque black source leaves every
		// colour channel at zero however much of the pixel it covers.
		off := 0
		for x := int32(0); x < 64; x++ {
			for y := int32(0); y < 64; y++ {
				for c := int32(0); c < 3; c++ {
					if surface.SuGet(page, x, y, c) != 0 {
						off++
					}
				}
			}
		}
		if off > 0 {
			note(fmt.Sprintf("black text left %d channels lit", off))
		} else {
			pass++
		}
	}

	ok := func(cond bool, what string) {
		if cond {
			pass++
		} else {
			note(what)
		}
	}

	// ----------------------------------------- §6's general formula
	//
	// `su-blend` is `su-over` with one step in front of it, and three
	// laws say whether that step is the one §6 describes. None of them
	// is about a particular blend mode -- `bb blend` compares those
	// against a renderer -- and all of them are about every mode at
	// once.
	{
		pair := port.NewCells()
		// NORMAL IS NOT A BLEND. §10.1.1: `B(Cb, Cs) = Cs`, so the
		// first line of the general formula collapses and what is
		// left is source-over. Any difference between the two is a
		// difference the formula invented.
		differs := 0
		for _, ab := range []int32{0, 1, 77, 128, 254, 255} {
			for _, as := range []int32{0, 3, 90, 200, 255} {
				for _, c := range [][3]int32{{0, 0, 0}, {255, 255, 255},
					{200, 30, 90}, {10, 240, 128}} {
					one, two := port.NewCells(), port.NewCells()
					surface.SuNew(one, 1, 1)
					surface.SuNew(two, 1, 1)
					surface.SuSet(one, 0, 0, surface.SuMul(120, ab),
						surface.SuMul(200, ab), surface.SuMul(60, ab), ab)
					surface.SuSet(two, 0, 0, surface.SuMul(120, ab),
						surface.SuMul(200, ab), surface.SuMul(60, ab), ab)
					surface.SuOver(one, 0, 0, c[0], c[1], c[2], as)
					surface.SuBlend(two, 0, 0, c[0], c[1], c[2], as,
						blend.BlNormal())
					for ch := int32(0); ch < 4; ch++ {
						if surface.SuGet(one, 0, 0, ch) !=
							surface.SuGet(two, 0, 0, ch) {
							differs++
						}
					}
				}
			}
		}
		ok(differs == 0, fmt.Sprintf("normal and source-over differ in %d"+
			" channels", differs))

		// A BLEND MODE DOES NOTHING OVER AN EMPTY PAGE. The first line
		// weighs the mixing function by the backdrop's alpha, and
		// where there is no backdrop there is nothing to mix with.
		empty := 0
		for mode := int32(0); mode < blend.BlModes(); mode++ {
			one, two := port.NewCells(), port.NewCells()
			surface.SuNew(one, 1, 1)
			surface.SuNew(two, 1, 1)
			surface.SuOver(one, 0, 0, 200, 30, 90, 255)
			surface.SuBlend(two, 0, 0, 200, 30, 90, 255, mode)
			for ch := int32(0); ch < 4; ch++ {
				if surface.SuGet(one, 0, 0, ch) !=
					surface.SuGet(two, 0, 0, ch) {
					empty++
				}
			}
		}
		ok(empty == 0, fmt.Sprintf("a blend over nothing changed %d"+
			" channels", empty))

		// AND OVER AN OPAQUE BACKDROP AN OPAQUE SOURCE IS THE MIXING
		// FUNCTION ITSELF: with both alphas at one, §6's two steps
		// leave Co = B(Cb, Cs) and nothing else.
		off := 0
		for mode := int32(0); mode < blend.BlModes(); mode++ {
			for _, b := range [][3]int32{{0, 0, 0}, {255, 255, 255},
				{90, 160, 20}, {255, 0, 0}} {
				for _, c := range [][3]int32{{0, 0, 0}, {255, 255, 255},
					{30, 200, 255}, {128, 128, 128}} {
					buf := port.NewCells()
					surface.SuNew(buf, 1, 1)
					surface.SuSet(buf, 0, 0, b[0], b[1], b[2], 255)
					surface.SuBlend(buf, 0, 0, c[0], c[1], c[2], 255, mode)
					for ch := int32(0); ch < 3; ch++ {
						want := blend.BlBlend(mode, b[0], b[1], b[2],
							c[0], c[1], c[2], ch)
						if surface.SuGet(buf, 0, 0, ch) != want {
							off++
						}
					}
				}
			}
		}
		ok(off == 0, fmt.Sprintf("%d channels differ from the mixing"+
			" function over an opaque backdrop", off))

		// AND A SOURCE OUTSIDE THE RANGE IS THE SAME AS ONE AT THE
		// EDGE OF IT. §10's mixing functions are written for colours
		// between zero and one, so the clamp belongs to whoever calls
		// them -- and there is no clamp anywhere in `nome.blend`,
		// because with this one in place none of them can be reached.
		wild := 0
		for mode := int32(0); mode < blend.BlModes(); mode++ {
			one, two := port.NewCells(), port.NewCells()
			surface.SuNew(one, 1, 1)
			surface.SuNew(two, 1, 1)
			surface.SuSet(one, 0, 0, 90, 160, 20, 255)
			surface.SuSet(two, 0, 0, 90, 160, 20, 255)
			surface.SuBlend(one, 0, 0, 255, 255, 0, 255, mode)
			surface.SuBlend(two, 0, 0, 4000, 300, 0, 255, mode)
			for ch := int32(0); ch < 4; ch++ {
				if surface.SuGet(one, 0, 0, ch) !=
					surface.SuGet(two, 0, 0, ch) {
					wild++
				}
			}
		}
		ok(wild == 0, fmt.Sprintf("a source outside the range blended"+
			" differently in %d channels", wild))
		port.CellsDrop(pair, 0)
	}

	// ------------------------------------- §9.1's twelve operators
	//
	// Source-over is one of thirteen, and the other twelve are the same
	// equation with two fractions filled in. Five of them are SVG's
	// `feComposite` operators, so a renderer can be asked -- and this
	// one is Inkscape, which composites through cairo.
	//
	// IMAGEMAGICK WAS TRIED FIRST AND IS NOT AN ORACLE HERE. Its `Over`,
	// `DstOver`, `Atop` and `DstOut` come back un-premultiplied and its
	// `Src`, `In`, `DstAtop` and `Xor` come back premultiplied -- the
	// same command answering in two conventions depending on the
	// operator. A second implementation that disagrees with itself
	// cannot settle anything.
	//
	// THE COMPARISON IS PREMULTIPLIED. A renderer writes a PNG, which is
	// un-premultiplied, and dividing a small contribution by a small
	// alpha turns a rounding into twenty levels: at an output alpha of
	// 4, one step of the premultiplied value is sixty-four steps of the
	// colour. So both sides are put back into contributions, which is
	// what the arithmetic actually produced.
	type px struct{ r, g, b, a int32 }
	back := []px{{255, 0, 0, 255}, {0, 200, 90, 128}, {40, 40, 200, 64},
		{255, 255, 255, 0}, {120, 60, 200, 255}, {8, 250, 130, 200},
		{90, 90, 90, 32}, {200, 180, 40, 96}}
	src := []px{{0, 0, 255, 255}, {250, 120, 10, 128}, {0, 255, 0, 64},
		{30, 30, 30, 0}, {255, 255, 0, 255}, {70, 10, 190, 200},
		{170, 170, 170, 32}, {20, 220, 120, 96}}

	// One pixel of nome's, composited and handed back premultiplied.
	nomePixel := func(b, sp px, op int32) [4]int32 {
		buf := port.NewCells()
		surface.SuNew(buf, 1, 1)
		surface.SuSet(buf, 0, 0, surface.SuMul(b.r, b.a),
			surface.SuMul(b.g, b.a), surface.SuMul(b.b, b.a), b.a)
		surface.SuComposite(buf, 0, 0, sp.r, sp.g, sp.b, sp.a,
			blend.BlNormal(), op)
		var out [4]int32
		for ch := int32(0); ch < 4; ch++ {
			out[ch] = surface.SuGet(buf, 0, 0, ch)
		}
		return out
	}

	inkscape, _ := exec.LookPath("inkscape")
	magick, _ := exec.LookPath("magick")
	if inkscape == "" || magick == "" {
		fmt.Println("  SKIP inkscape or magick is not on PATH, so the" +
			" Porter Duff operators were not rendered")
	} else {
		work, err := os.MkdirTemp("", "nome-porter")
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(work)
		type pair struct {
			op   int32
			name string
		}
		// SVG 1.1's feComposite has these five and `arithmetic`, which
		// cannot express the rest: its constants multiply whole
		// channels and Porter Duff's fractions are the ALPHAS.
		svg := []pair{{surface.SuSourceOver(), "over"},
			{surface.SuSourceIn(), "in"}, {surface.SuSourceOut(), "out"},
			{surface.SuSourceAtop(), "atop"}, {surface.SuXor(), "xor"}}
		cells, worst := 0, 0
		for _, o := range svg {
			var body strings.Builder
			n := 0
			for _, b := range back {
				for _, sp := range src {
					fmt.Fprintf(&body, `  <filter id="f%d" `+
						`filterUnits="userSpaceOnUse" x="%d" y="0" `+
						`width="1" height="1" `+
						`color-interpolation-filters="sRGB">`+"\n"+
						`    <feFlood flood-color="rgb(%d,%d,%d)" `+
						`flood-opacity="%.9f" result="b"/>`+"\n"+
						`    <feFlood flood-color="rgb(%d,%d,%d)" `+
						`flood-opacity="%.9f" result="s"/>`+"\n"+
						`    <feComposite in="s" in2="b" operator="%s"/>`+
						"\n  </filter>\n"+
						`  <rect x="%d" y="0" width="1" height="1" `+
						`filter="url(#f%d)"/>`+"\n",
						n, n, b.r, b.g, b.b, float64(b.a)/255,
						sp.r, sp.g, sp.b, float64(sp.a)/255, o.name, n, n)
					n++
				}
			}
			doc := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" `+
				`width="%d" height="1">`+"\n%s</svg>\n", n, body.String())
			svgPath := filepath.Join(work, o.name+".svg")
			os.WriteFile(svgPath, []byte(doc), 0644)
			pngPath := filepath.Join(work, o.name+".png")
			if err := exec.Command(inkscape, "--export-type=png",
				"--export-filename="+pngPath,
				fmt.Sprintf("--export-width=%d", n), "--export-height=1",
				svgPath).Run(); err != nil {
				note(fmt.Sprintf("%s: inkscape will not render it: %v",
					o.name, err))
				continue
			}
			pass++
			dump := filepath.Join(work, o.name+".rgba")
			if err := exec.Command(magick, pngPath, "-depth", "8",
				"RGBA:"+dump).Run(); err != nil {
				note(fmt.Sprintf("%s: magick will not dump it: %v",
					o.name, err))
				continue
			}
			theirs, err := os.ReadFile(dump)
			if err != nil || len(theirs) != n*4 {
				note(fmt.Sprintf("%s: %d bytes for %d cells", o.name,
					len(theirs), n))
				continue
			}
			pass++
			bad, k := "", 0
			for _, b := range back {
				for _, sp := range src {
					mine := nomePixel(b, sp, o.op)
					ta := int32(theirs[k*4+3])
					for ch := 0; ch < 4; ch++ {
						v := int32(theirs[k*4+ch])
						if ch < 3 {
							// Back into a contribution, which is what
							// both sides computed before either of
							// them wrote a file.
							v = (v*ta*2 + 255) / (255 * 2)
						}
						d := int(mine[ch] - v)
						if d < 0 {
							d = -d
						}
						cells++
						if d > worst {
							worst = d
						}
						// ONE LEVEL, AND MEASURED. cairo composites
						// premultiplied in eight bits and so does
						// this; what differs is the order two
						// roundings happen in.
						if d > 1 && bad == "" {
							bad = fmt.Sprintf("backdrop %v source %v"+
								" channel %d: nome says %d and cairo"+
								" says %d", b, sp, ch, mine[ch], v)
						}
					}
					k++
				}
			}
			ok(bad == "", fmt.Sprintf("%s: %s", o.name, bad))
		}
		fmt.Printf("  %d operator cells against cairo, worst difference"+
			" %d\n", cells, worst)
	}

	// ------------------------------- and the eight nobody will render
	//
	// The other operators are reached by what they ARE rather than by
	// what a renderer says, and none of these is §9.1's table restated:
	// each is a consequence a wrong table would break.
	{
		// EVERY `destination-X` IS `source-X` WITH THE TWO PIXELS
		// SWAPPED, which is the definition of the pair and not a
		// property of either.
		for _, m := range []struct{ a, b int32 }{
			{surface.SuSourceOver(), surface.SuDestinationOver()},
			{surface.SuSourceIn(), surface.SuDestinationIn()},
			{surface.SuSourceOut(), surface.SuDestinationOut()},
			{surface.SuSourceAtop(), surface.SuDestinationAtop()},
			{surface.SuCopy(), surface.SuDestination()},
		} {
			off := 0
			for _, b := range back {
				for _, sp := range src {
					one := nomePixel(b, sp, m.b)
					two := nomePixel(sp, b, m.a)
					for ch := 0; ch < 4; ch++ {
						d := int(one[ch] - two[ch])
						if d < 0 {
							d = -d
						}
						if d > 1 {
							off++
						}
					}
				}
			}
			ok(off == 0, fmt.Sprintf("swapping the pixels of operator %d"+
				" does not give operator %d in %d channels", m.b, m.a,
				off))
		}

		// CLEAR LEAVES NOTHING, whatever it was handed.
		empty := 0
		for _, b := range back {
			for _, sp := range src {
				p := nomePixel(b, sp, surface.SuClear())
				for ch := 0; ch < 4; ch++ {
					if p[ch] != 0 {
						empty++
					}
				}
			}
		}
		ok(empty == 0, fmt.Sprintf("clear left %d channels behind", empty))

		// COPY IS THE SOURCE AND NOTHING OF THE BACKDROP: §9.1.2's `only
		// the source will be present`, which means the answer does not
		// depend on what was there.
		moved := 0
		for _, sp := range src {
			first := nomePixel(back[0], sp, surface.SuCopy())
			for _, b := range back {
				p := nomePixel(b, sp, surface.SuCopy())
				for ch := 0; ch < 4; ch++ {
					if p[ch] != first[ch] {
						moved++
					}
				}
				if p[3] != sp.a {
					moved++
				}
			}
		}
		ok(moved == 0, fmt.Sprintf("copy looked at the backdrop %d times",
			moved))

		// AND DESTINATION LEAVES IT ALONE.
		touched := 0
		for _, b := range back {
			for _, sp := range src {
				p := nomePixel(b, sp, surface.SuDestination())
				want := [4]int32{surface.SuMul(b.r, b.a),
					surface.SuMul(b.g, b.a), surface.SuMul(b.b, b.a), b.a}
				for ch := 0; ch < 4; ch++ {
					if p[ch] != want[ch] {
						touched++
					}
				}
			}
		}
		ok(touched == 0, fmt.Sprintf("destination changed %d channels",
			touched))

		// XOR IS SOURCE-OUT PLUS DESTINATION-OUT, and SOURCE-ATOP is
		// source-in plus destination-out: §9.1's fractions add, because
		// the operators are regions and the regions do not overlap.
		for _, law := range []struct {
			whole, one, two int32
			name            string
		}{
			{surface.SuXor(), surface.SuSourceOut(),
				surface.SuDestinationOut(), "xor"},
			{surface.SuSourceAtop(), surface.SuSourceIn(),
				surface.SuDestinationOut(), "source-atop"},
			{surface.SuDestinationAtop(), surface.SuDestinationIn(),
				surface.SuSourceOut(), "destination-atop"},
			{surface.SuLighter(), surface.SuCopy(),
				surface.SuDestination(), "lighter"},
		} {
			off := 0
			for _, b := range back {
				for _, sp := range src {
					whole := nomePixel(b, sp, law.whole)
					a := nomePixel(b, sp, law.one)
					c := nomePixel(b, sp, law.two)
					for ch := 0; ch < 4; ch++ {
						sum := a[ch] + c[ch]
						if sum > 255 {
							sum = 255
						}
						d := int(whole[ch] - sum)
						if d < 0 {
							d = -d
						}
						if d > 1 {
							off++
						}
					}
				}
			}
			ok(off == 0, fmt.Sprintf("%s is not its two regions added,"+
				" in %d channels", law.name, off))
		}

		// AND SOURCE-OVER IS `su-over`, the one operator with a function
		// of its own -- which §5.1's corpus has already checked against
		// the specification's own worked examples, and which is
		// therefore what anchors the rest of the table.
		differs := 0
		for _, b := range back {
			for _, sp := range src {
				buf := port.NewCells()
				surface.SuNew(buf, 1, 1)
				surface.SuSet(buf, 0, 0, surface.SuMul(b.r, b.a),
					surface.SuMul(b.g, b.a), surface.SuMul(b.b, b.a), b.a)
				surface.SuOver(buf, 0, 0, sp.r, sp.g, sp.b, sp.a)
				two := nomePixel(b, sp, surface.SuSourceOver())
				for ch := int32(0); ch < 4; ch++ {
					if surface.SuGet(buf, 0, 0, ch) != two[ch] {
						differs++
					}
				}
			}
		}
		ok(differs == 0, fmt.Sprintf("source-over and su-over differ in"+
			" %d channels", differs))

		// AND THE BLEND HAPPENS FIRST, over every mode. §6 orders the
		// two steps -- apply the blend in place, then composite -- and
		// with the normal mode the first step is the identity, so a
		// table of operators tested with `normal` cannot see whether
		// it happened at all. `su-blend` is source-over with a mode
		// and has its own three laws; this says the general function
		// agrees with it.
		modes := 0
		for mode := int32(0); mode < blend.BlModes(); mode++ {
			for _, b := range back {
				for _, sp := range src {
					one := port.NewCells()
					surface.SuNew(one, 1, 1)
					surface.SuSet(one, 0, 0, surface.SuMul(b.r, b.a),
						surface.SuMul(b.g, b.a), surface.SuMul(b.b, b.a),
						b.a)
					surface.SuBlend(one, 0, 0, sp.r, sp.g, sp.b, sp.a,
						mode)
					two := nomePixel(b, sp, surface.SuSourceOver())
					_ = two
					three := port.NewCells()
					surface.SuNew(three, 1, 1)
					surface.SuSet(three, 0, 0, surface.SuMul(b.r, b.a),
						surface.SuMul(b.g, b.a), surface.SuMul(b.b, b.a),
						b.a)
					surface.SuComposite(three, 0, 0, sp.r, sp.g, sp.b,
						sp.a, mode, surface.SuSourceOver())
					for ch := int32(0); ch < 4; ch++ {
						if surface.SuGet(one, 0, 0, ch) !=
							surface.SuGet(three, 0, 0, ch) {
							modes++
						}
					}
				}
			}
		}
		ok(modes == 0, fmt.Sprintf("su-blend and su-composite disagree"+
			" in %d channels", modes))
	}

	// --------------------------------------- §8's transparency groups
	//
	// `A compositing group is rendered by first compositing the elements
	// of the group onto the initial backdrop. The result of this is a
	// single element containing color and alpha information. This element
	// is then composited onto the group backdrop.`
	//
	// So the group is a surface and `su-group` is the second sentence.
	// §8.1 gives the law that makes grouping worth having -- with default
	// attributes it is INVISIBLE, `A + B + C = A + (B + C) = (A + B) + C`
	// -- and §8.2 gives the one attribute that is not a number, which is
	// that an isolated group starts `black and fully transparent`.
	{
		// Elements painted in order onto a backdrop, answered
		// premultiplied. `group` (when not nil) is painted into a
		// surface of its own first and composited as one element.
		run := func(b px, head []px, grp []px, tail []px, alpha int32,
			mode int32, op int32) [4]int32 {
			buf := port.NewCells()
			surface.SuNew(buf, 1, 1)
			surface.SuSet(buf, 0, 0, surface.SuMul(b.r, b.a),
				surface.SuMul(b.g, b.a), surface.SuMul(b.b, b.a), b.a)
			paint := func(into *port.Cells, els []px) {
				for _, e := range els {
					surface.SuComposite(into, 0, 0, e.r, e.g, e.b, e.a,
						blend.BlNormal(), surface.SuSourceOver())
				}
			}
			paint(buf, head)
			if grp != nil {
				// §8.2: a new surface IS the isolated group's initial
				// backdrop, with nothing of the page in it.
				g := port.NewCells()
				surface.SuNew(g, 1, 1)
				paint(g, grp)
				surface.SuGroup(buf, g, 0, 0, alpha, mode, op)
				port.CellsDrop(g, 0)
			}
			paint(buf, tail)
			var out [4]int32
			for ch := int32(0); ch < 4; ch++ {
				out[ch] = surface.SuGet(buf, 0, 0, ch)
			}
			port.CellsDrop(buf, 0)
			return out
		}
		gap := func(one, two [4]int32) int {
			worst := 0
			for ch := 0; ch < 4; ch++ {
				d := int(one[ch] - two[ch])
				if d < 0 {
					d = -d
				}
				if d > worst {
					worst = d
				}
			}
			return worst
		}

		// §8.1's GROUP INVARIANCE, over every backdrop and every ordered
		// triple of the eight sources: 4096 pictures, each painted four
		// ways. The tolerance is not free -- a group un-premultiplies
		// its pixel to hand it on as a colour and that costs a level at
		// small alphas -- so the worst is measured and printed.
		full, spot, worst := 0, "", 0
		for _, b := range back {
			for _, a := range src {
				for _, bb := range src {
					for _, c := range src {
						flat := run(b, []px{a, bb, c}, nil, nil, 255,
							blend.BlNormal(), surface.SuSourceOver())
						for _, way := range [][4]int32{
							run(b, []px{a}, []px{bb, c}, nil, 255,
								blend.BlNormal(), surface.SuSourceOver()),
							run(b, nil, []px{a, bb}, []px{c}, 255,
								blend.BlNormal(), surface.SuSourceOver()),
							run(b, nil, []px{a, bb, c}, nil, 255,
								blend.BlNormal(), surface.SuSourceOver()),
						} {
							d := gap(flat, way)
							if d > worst {
								worst = d
							}
							if d > 2 {
								full++
								if spot == "" {
									spot = fmt.Sprintf("backdrop %v then"+
										" %v %v %v: %v ungrouped and %v"+
										" grouped", b, a, bb, c, flat, way)
								}
							}
						}
					}
				}
			}
		}
		ok(full == 0, fmt.Sprintf("grouping was visible in %d pictures:"+
			" %s", full, spot))
		fmt.Printf("  group invariance over %d pictures, worst"+
			" difference %d\n", 8*8*8*8*3, worst)

		// THE ALPHA IS THE GROUP'S. `opacity` on a box does not halve
		// each element and composite them -- it composites them and
		// halves the result, and the two differ wherever the elements
		// overlap. Onto a transparent page the first is exactly the
		// flattened group scaled, which is what makes it one element.
		scaled, apart := 0, 0
		clear := px{0, 0, 0, 0}
		for _, alpha := range []int32{0, 1, 64, 128, 200, 254, 255} {
			for _, a := range src {
				for _, bb := range src {
					flat := run(clear, nil, []px{a, bb}, nil, 255,
						blend.BlNormal(), surface.SuSourceOver())
					got := run(clear, nil, []px{a, bb}, nil, alpha,
						blend.BlNormal(), surface.SuSourceOver())
					for ch := 0; ch < 4; ch++ {
						if d := int(got[ch] -
							surface.SuMul(flat[ch], alpha)); d > 1 ||
							d < -1 {
							scaled++
						}
					}
					// And the other reading, which is a different
					// picture: the alpha pushed into each element.
					thin := run(clear, nil, []px{
						{a.r, a.g, a.b, surface.SuMul(a.a, alpha)},
						{bb.r, bb.g, bb.b, surface.SuMul(bb.a, alpha)}},
						nil, 255, blend.BlNormal(),
						surface.SuSourceOver())
					if gap(got, thin) > 2 {
						apart++
					}
				}
			}
		}
		// AND AN ALPHA OUT OF RANGE IS THE NEAREST ONE IN IT, which is
		// the stance `su-set` already takes: a caller can write
		// anything, so every entry point clamps what it is given. The
		// clamp has to happen BEFORE the multiply -- an alpha of 300
		// scaled into `su-mul` and clamped afterwards leaves a pixel
		// brighter than its own opaque self.
		wild := 0
		for _, out := range []struct{ given, same int32 }{
			{-40, 0}, {-1, 0}, {256, 255}, {300, 255}, {4000, 255},
		} {
			for _, b := range back {
				for _, a := range src {
					for _, bb := range src {
						one := run(b, nil, []px{a, bb}, nil, out.given,
							blend.BlNormal(), surface.SuSourceOver())
						two := run(b, nil, []px{a, bb}, nil, out.same,
							blend.BlNormal(), surface.SuSourceOver())
						if gap(one, two) != 0 {
							wild++
						}
					}
				}
			}
		}
		ok(wild == 0, fmt.Sprintf("a group alpha outside 0..255 was not"+
			" the nearest one inside it, in %d pictures", wild))

		ok(scaled == 0, fmt.Sprintf("a group at alpha is not its own"+
			" picture scaled, in %d channels", scaled))
		ok(apart > 0, "pushing the alpha into each element made the"+
			" same picture every time, so the group is not one element")

		// THE MODE AND THE OPERATOR ARE THE GROUP'S TOO. A group holding
		// one element is that element composited with the group's
		// attributes, over all thirteen operators and every mode.
		forwarded := 0
		for op := int32(0); op < surface.SuOperators(); op++ {
			for mode := int32(0); mode < blend.BlModes(); mode++ {
				for _, b := range back {
					for _, sp := range src {
						one := run(b, nil, []px{sp}, nil, 255, mode, op)
						two := run(b, nil, nil, nil, 255,
							blend.BlNormal(), surface.SuSourceOver())
						_ = two
						buf := port.NewCells()
						surface.SuNew(buf, 1, 1)
						surface.SuSet(buf, 0, 0, surface.SuMul(b.r, b.a),
							surface.SuMul(b.g, b.a),
							surface.SuMul(b.b, b.a), b.a)
						surface.SuComposite(buf, 0, 0, sp.r, sp.g, sp.b,
							sp.a, mode, op)
						var want [4]int32
						for ch := int32(0); ch < 4; ch++ {
							want[ch] = surface.SuGet(buf, 0, 0, ch)
						}
						port.CellsDrop(buf, 0)
						if gap(one, want) > 1 {
							forwarded++
						}
					}
				}
			}
		}
		ok(forwarded == 0, fmt.Sprintf("a group of one element is not"+
			" that element, in %d of its attributes", forwarded))

		// AND A GROUP LANDS WHERE IT IS PUT. A three by TWO surface onto
		// a six by four page, once well inside it and once hanging off
		// two edges at the same time.
		//
		// NOTHING HERE IS SQUARE, and that is the whole point. A three
		// by three group and a symmetric offset let two mutations live:
		// reading the group's height for its width, and addressing its
		// pixels by (y,x). Both are invisible when the two numbers are
		// the same number, which is the lesson §5.1's own stride
		// mutation taught one layer down. AND THE INSIDE PLACEMENT HAS
		// TO COME FIRST: a group whose far column hangs off the page
		// hides a loop that never reached that column.
		for _, at := range []struct{ x, y int32 }{{2, 1}, {4, 3}} {
			page := port.NewCells()
			surface.SuNew(page, 6, 4)
			g := port.NewCells()
			surface.SuNew(g, 3, 2)
			for y := int32(0); y < 2; y++ {
				for x := int32(0); x < 3; x++ {
					surface.SuComposite(g, x, y, 10+20*x, 40+30*y, 200,
						255, blend.BlNormal(), surface.SuSourceOver())
				}
			}
			surface.SuGroup(page, g, at.x, at.y, 255, blend.BlNormal(),
				surface.SuSourceOver())
			landed := 0
			for y := int32(0); y < 4; y++ {
				for x := int32(0); x < 6; x++ {
					var want [4]int32
					sx, sy := x-at.x, y-at.y
					if sx >= 0 && sx < 3 && sy >= 0 && sy < 2 {
						want = [4]int32{10 + 20*sx, 40 + 30*sy, 200, 255}
					}
					for ch := int32(0); ch < 4; ch++ {
						if surface.SuGet(page, x, y, ch) != want[ch] {
							landed++
						}
					}
				}
			}
			ok(landed == 0, fmt.Sprintf("a three by two group at (%d,%d)"+
				" put %d channels somewhere else", at.x, at.y, landed))
			port.CellsDrop(g, 0)
			port.CellsDrop(page, 0)
		}

		// AND CAIRO AGREES ABOUT THE ALPHA. SVG's `<g opacity>` is §8's
		// group with default attributes and an alpha, so a renderer can
		// be asked the same question: one column of a pixel each, the
		// backdrop painted first and two elements inside the group.
		if inkscape == "" || magick == "" {
			fmt.Println("  SKIP inkscape or magick is not on PATH, so" +
				" group opacity was not rendered")
		} else {
			work, err := os.MkdirTemp("", "nome-group")
			if err != nil {
				fmt.Printf("  FAIL %v\n", err)
				os.Exit(1)
			}
			defer os.RemoveAll(work)
			var body strings.Builder
			type shot struct {
				b, one, two px
				alpha       int32
			}
			var shots []shot
			for _, alpha := range []int32{255, 200, 128, 64, 13} {
				for i, b := range back {
					shots = append(shots, shot{b, src[i],
						src[(i+3)%len(src)], alpha})
				}
			}
			rect := func(n int, p px) {
				fmt.Fprintf(&body, `  <rect x="%d" y="0" width="1" `+
					`height="1" fill="rgb(%d,%d,%d)" `+
					`fill-opacity="%.9f"/>`+"\n", n, p.r, p.g, p.b,
					float64(p.a)/255)
			}
			for n, s := range shots {
				rect(n, s.b)
				fmt.Fprintf(&body, `  <g opacity="%.9f">`+"\n",
					float64(s.alpha)/255)
				rect(n, s.one)
				rect(n, s.two)
				body.WriteString("  </g>\n")
			}
			doc := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" `+
				`width="%d" height="1">`+"\n%s</svg>\n", len(shots),
				body.String())
			svgPath := filepath.Join(work, "group.svg")
			os.WriteFile(svgPath, []byte(doc), 0644)
			pngPath := filepath.Join(work, "group.png")
			dump := filepath.Join(work, "group.rgba")
			err = exec.Command(inkscape, "--export-type=png",
				"--export-filename="+pngPath,
				fmt.Sprintf("--export-width=%d", len(shots)),
				"--export-height=1", svgPath).Run()
			if err == nil {
				err = exec.Command(magick, pngPath, "-depth", "8",
					"RGBA:"+dump).Run()
			}
			theirs, rerr := os.ReadFile(dump)
			if err != nil || rerr != nil || len(theirs) != len(shots)*4 {
				note(fmt.Sprintf("group opacity would not render: %v %v",
					err, rerr))
			} else {
				pass++
				bad, off, gworst := "", 0, 0
				for k, s := range shots {
					mine := run(s.b, nil, []px{s.one, s.two}, nil,
						s.alpha, blend.BlNormal(),
						surface.SuSourceOver())
					ta := int32(theirs[k*4+3])
					for ch := 0; ch < 4; ch++ {
						v := int32(theirs[k*4+ch])
						if ch < 3 {
							v = (v*ta*2 + 255) / (255 * 2)
						}
						d := int(mine[ch] - v)
						if d < 0 {
							d = -d
						}
						if d > gworst {
							gworst = d
						}
						if d > 2 {
							off++
							if bad == "" {
								bad = fmt.Sprintf("backdrop %v group"+
									" %v %v at alpha %d channel %d:"+
									" nome says %d and cairo says %d",
									s.b, s.one, s.two, s.alpha, ch,
									mine[ch], v)
							}
						}
					}
				}
				ok(off == 0, fmt.Sprintf("group opacity: %s", bad))
				fmt.Printf("  %d group cells against cairo, worst"+
					" difference %d\n", len(shots)*4, gworst)
			}
		}
	}

	fmt.Printf("  %d composites from §5.1\n", len(rows))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  surface: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
