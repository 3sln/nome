package main

// Does nome convert a logical size and offset to a physical one the way CSS
// Writing Modes 4 §6 says?
//
// THE CHECKS ARE PROPERTIES AND ONE ANCHOR, deliberately. The conversion is
// one rule expressed over §6.4's table, and a corpus that re-derived the
// same rule in Go would be the implementation restated — it would catch a
// typo and nothing else. So what is checked instead is:
//
//   * the ANCHOR: `horizontal-tb ltr` is the case CSS2.1 states in prose
//     everywhere, where x is the inline offset and y is the block offset.
//   * the ROUND TRIP: logical → physical → logical is the identity, in every
//     writing mode and direction. An off-by-one in either direction of the
//     `outer − offset − inner` form breaks it.
//   * the CORNERS: a box at logical zero sits at the physical corner that
//     `block-start` and `inline-start` name, and a box at the far logical
//     corner sits at `(width − w, height − h)` — in all ten combinations.
//     A sign error moves one of them.
//   * §6.1's sentence about which dimension is which.

import (
	"fmt"
	"os"
	"strings"

	"nome/geom"
	"nome/wm"
)

var modes = []struct {
	name string
	code int32
}{
	{"horizontal-tb", wm.WmHorizontalTb()},
	{"vertical-rl", wm.WmVerticalRl()},
	{"sideways-rl", wm.WmSidewaysRl()},
	{"vertical-lr", wm.WmVerticalLr()},
	{"sideways-lr", wm.WmSidewaysLr()},
}

var dirs = []struct {
	name string
	code int32
}{{"ltr", wm.WmLtr()}, {"rtl", wm.WmRtl()}}

// Boxes as (inline, block, outer width, outer height, inner width, inner
// height). The degenerate ones are here on purpose: a box the size of its
// container, and a container with no room at all.
var boxes = [][6]int32{
	{64, 128, 640, 320, 32, 16},
	{0, 0, 640, 320, 32, 16},
	{0, 0, 64, 64, 64, 64},
	{96, 32, 256, 512, 64, 128},
	{-64, -32, 640, 320, 32, 16},
}

func main() {
	filter, verbose := os.Args[2], os.Args[3]
	pass, fail := 0, 0
	check := func(name string, got, want int32) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %d\n      got  %d\n", name, want, got)
		}
	}

	// --- §6.1: which dimension is which ----------------------------------
	for _, m := range modes {
		vertical := wm.WmVertical(m.code) == 1
		wantW, wantH := int32(640), int32(320)
		if vertical {
			wantW, wantH = 320, 640
		}
		check("width of a logical size in "+m.name,
			geom.GmWidth(640, 320, m.code), wantW)
		check("height of a logical size in "+m.name,
			geom.GmHeight(640, 320, m.code), wantH)
		// And back, which must be the inverse whatever the mode.
		check("inline size round trips in "+m.name,
			geom.GmInlineSize(geom.GmWidth(640, 320, m.code),
				geom.GmHeight(640, 320, m.code), m.code), 640)
		check("block size round trips in "+m.name,
			geom.GmBlockSize(geom.GmWidth(640, 320, m.code),
				geom.GmHeight(640, 320, m.code), m.code), 320)
	}

	// --- the anchor CSS2.1 states in prose --------------------------------
	for _, b := range boxes {
		n := fmt.Sprintf("horizontal-tb ltr is x=inline y=block (%d,%d)", b[0], b[1])
		check(n, geom.GmX(b[0], b[1], wm.WmHorizontalTb(), wm.WmLtr(),
			b[2], b[3], b[4], b[5]), b[0])
		check(n+" y", geom.GmY(b[0], b[1], wm.WmHorizontalTb(), wm.WmLtr(),
			b[2], b[3], b[4], b[5]), b[1])
	}

	// --- the round trip, everywhere ---------------------------------------
	for _, m := range modes {
		for _, d := range dirs {
			for _, b := range boxes {
				inl, blk, ow, oh, iw, ih := b[0], b[1], b[2], b[3], b[4], b[5]
				x := geom.GmX(inl, blk, m.code, d.code, ow, oh, iw, ih)
				y := geom.GmY(inl, blk, m.code, d.code, ow, oh, iw, ih)
				n := fmt.Sprintf("round trip in %s %s (%d,%d)", m.name, d.name,
					inl, blk)
				check(n+" inline",
					geom.GmInlineOffset(x, y, m.code, d.code, ow, oh, iw, ih),
					inl)
				check(n+" block",
					geom.GmBlockOffset(x, y, m.code, d.code, ow, oh, iw, ih),
					blk)
			}
		}
	}

	// --- the corners ------------------------------------------------------
	//
	// A box at logical (0,0) sits against the block-start and inline-start
	// sides, so its physical position is whichever corner those two name.
	// A box at the far logical corner sits at (width − w, height − h) in
	// every mode and direction, because both offsets are then measured to
	// the opposite edges however the axes point.
	for _, m := range modes {
		for _, d := range dirs {
			ow, oh, iw, ih := int32(640), int32(320), int32(32), int32(16)
			x0 := geom.GmX(0, 0, m.code, d.code, ow, oh, iw, ih)
			y0 := geom.GmY(0, 0, m.code, d.code, ow, oh, iw, ih)
			wantX0, wantY0 := int32(0), int32(0)
			if sideOf(wm.LgBlockStart(), m.code, d.code) == wm.PxRight() ||
				sideOf(wm.LgInlineStart(), m.code, d.code) == wm.PxRight() {
				wantX0 = ow - iw
			}
			if sideOf(wm.LgBlockStart(), m.code, d.code) == wm.PxBottom() ||
				sideOf(wm.LgInlineStart(), m.code, d.code) == wm.PxBottom() {
				wantY0 = oh - ih
			}
			check("logical zero is the start corner in "+m.name+" "+d.name+" x",
				x0, wantX0)
			check("logical zero is the start corner in "+m.name+" "+d.name+" y",
				y0, wantY0)

			// The far corner: the largest offset that still fits. It is the
			// corner OPPOSITE logical zero, and not the bottom right — a
			// box at the far logical corner touches the block-end and
			// inline-end sides, which in `horizontal-tb rtl` is the
			// container's LEFT. Asserting the bottom right is what a reader
			// whose intuition is `horizontal-tb ltr` writes, and it fails
			// nine of these twenty rows.
			fi := geom.GmInlineSize(ow, oh, m.code) - geom.GmInlineSize(iw, ih, m.code)
			fb := geom.GmBlockSize(ow, oh, m.code) - geom.GmBlockSize(iw, ih, m.code)
			farX, farY := ow-iw, oh-ih
			if wantX0 != 0 {
				farX = 0
			}
			if wantY0 != 0 {
				farY = 0
			}
			check("the far logical corner is opposite logical zero in "+
				m.name+" "+d.name+" x",
				geom.GmX(fi, fb, m.code, d.code, ow, oh, iw, ih), farX)
			check("the far logical corner is opposite logical zero in "+
				m.name+" "+d.name+" y",
				geom.GmY(fi, fb, m.code, d.code, ow, oh, iw, ih), farY)
		}
	}

	total := pass + fail
	fmt.Printf("  geom: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func sideOf(term, mode, dir int32) int32 {
	return wm.WmPhysical(term, mode, dir)
}
