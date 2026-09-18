package main

// Does nome handle a box whose writing mode is perpendicular to its
// containing block's the way CSS Writing Modes 4 §7.3 says?
//
// §7.3 divides layout into two phases and the whole of the section is which
// mode governs which:
//
//	SIZING uses the writing mode of THE BOX — so a vertical child in a
//	horizontal parent takes the parent's physical height as its available
//	inline size.
//
//	POSITIONING uses the writing mode of THE CONTAINING BLOCK — so that
//	child's vertical margins collapse with its horizontal parent's, even
//	though they are in the child's inline axis.
//
// The mistake the section exists to prevent is using one mode for both, and
// it is not a careless mistake: it is what you get by writing the obvious
// thing. So the checks are properties that fail when either mode is used
// twice, plus the two anchors §7.3 states in prose.

import (
	"fmt"
	"os"
	"strings"

	"nome/geom"
	"nome/lu"
	"nome/ortho"
	"nome/wm"
)

var modes = []struct {
	name     string
	code     int32
	vertical bool
}{
	{"horizontal-tb", wm.WmHorizontalTb(), false},
	{"vertical-rl", wm.WmVerticalRl(), true},
	{"sideways-rl", wm.WmSidewaysRl(), true},
	{"vertical-lr", wm.WmVerticalLr(), true},
	{"sideways-lr", wm.WmSidewaysLr(), true},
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

	none := lu.LuNone()

	// --- the classification, over all twenty-five pairs -------------------
	//
	// Only the axis matters. Five modes make twenty-five pairs and the
	// answer is whether the two agree about which axis is the block one —
	// which is why this is not a comparison of the modes themselves.
	for _, b := range modes {
		for _, c := range modes {
			want := int32(0)
			if b.vertical != c.vertical {
				want = 1
			}
			n := b.name + " in " + c.name
			check("perpendicular: "+n, ortho.OrPerpendicular(b.code, c.code), want)
			check("parallel: "+n, ortho.OrParallel(b.code, c.code), 1-want)
		}
	}
	// AND IT IS EXCLUSIVE AND EXHAUSTIVE, which is what makes "orthogonal
	// flow" a well-defined noun: every pair is exactly one of the two.
	for _, b := range modes {
		for _, c := range modes {
			check("exactly one of the two: "+b.name+" in "+c.name,
				ortho.OrPerpendicular(b.code, c.code)+
					ortho.OrParallel(b.code, c.code), 1)
		}
	}
	// A MODE IS PARALLEL TO ITSELF, so the non-orthogonal case is the
	// diagonal and nothing about it is special-cased.
	for _, b := range modes {
		check("a mode is parallel to itself: "+b.name,
			ortho.OrParallel(b.code, b.code), 1)
	}
	// DIRECTION DOES NOT ENTER INTO IT: a direction reverses an axis and
	// does not rotate one, which `nome.geom`'s size conversion also relies
	// on. The classification takes no direction at all, so the check is
	// that the two vertical modes with opposite block flow are parallel.
	check("vertical-rl and vertical-lr are parallel",
		ortho.OrParallel(wm.WmVerticalRl(), wm.WmVerticalLr()), 1)
	check("sideways-rl and sideways-lr are parallel",
		ortho.OrParallel(wm.WmSidewaysRl(), wm.WmSidewaysLr()), 1)
	check("horizontal-tb and vertical-rl are not",
		ortho.OrParallel(wm.WmHorizontalTb(), wm.WmVerticalRl()), 0)

	// --- the available space swaps with the axes --------------------------
	//
	// §7.3.1's anchor, stated in prose: a horizontal containing block with a
	// definite inline size and an `auto` height offers a vertical child a
	// DEFINITE BLOCK space and an INDEFINITE INLINE one — the opposite of
	// the usual case, and the reason a percentage in the child's inline axis
	// cannot be resolved.
	htb, vrl := wm.WmHorizontalTb(), wm.WmVerticalRl()
	check("a parallel box's inline available size passes through",
		ortho.OrAvail(6400, 3200, htb, htb, 0), 6400)
	check("and its block available size",
		ortho.OrAvail(6400, 3200, htb, htb, 1), 3200)
	check("a perpendicular box takes the container's BLOCK space as inline",
		ortho.OrAvail(6400, 3200, vrl, htb, 0), 3200)
	check("and the container's inline space as block",
		ortho.OrAvail(6400, 3200, vrl, htb, 1), 6400)
	check("an auto-height container offers a parallel box no block size",
		ortho.OrAvail(6400, none, htb, htb, 1), none)
	check("and a definite inline one",
		ortho.OrAvail(6400, none, htb, htb, 0), 6400)
	check("the same container offers a PERPENDICULAR box no INLINE size",
		ortho.OrAvail(6400, none, vrl, htb, 0), none)
	check("and a definite BLOCK one, which is §7.3.1's opposite",
		ortho.OrAvail(6400, none, vrl, htb, 1), 6400)
	check("indefiniteness travels with the axis, not with the name",
		ortho.OrIndefinite(6400, none, vrl, htb, 0), 1)
	check("so the block axis is definite there",
		ortho.OrIndefinite(6400, none, vrl, htb, 1), 0)
	check("while for a parallel box it is the other way round",
		ortho.OrIndefinite(6400, none, htb, htb, 1), 1)
	check("and its inline axis is definite",
		ortho.OrIndefinite(6400, none, htb, htb, 0), 0)

	// THE SWAP IS ITS OWN INVERSE, over every pair: asking for the axis a
	// perpendicular box calls block gets the container's inline size back.
	// A version that swapped only one of the two axes passes every check
	// above and fails these.
	for _, b := range modes {
		for _, c := range modes {
			n := b.name + " in " + c.name
			gotI := ortho.OrAvail(6400, 3200, b.code, c.code, 0)
			gotB := ortho.OrAvail(6400, 3200, b.code, c.code, 1)
			check("both axes are accounted for: "+n, gotI+gotB, 6400+3200)
			check("and they are different: "+n, boolOf(gotI != gotB), 1)
			if ortho.OrPerpendicular(b.code, c.code) == 1 {
				check("perpendicular means swapped: "+n, gotI, 3200)
			} else {
				check("parallel means not: "+n, gotI, 6400)
			}
		}
	}

	// --- the fallback is total --------------------------------------------
	//
	// §7.3.1: when the available inline space is indefinite, a calculation
	// that needs a definite one uses the smallest of three candidates. Each
	// may be "not fixed"; the initial containing block never is, which is
	// what makes the fallback total. An orthogonal box does not fail to lay
	// out — it lays out against a stated fallback.
	icb := int32(51200)
	check("with nothing fixed, the initial containing block answers",
		ortho.OrFallback(none, none, icb), icb)
	check("a fixed containing block wins when it is smaller",
		ortho.OrFallback(6400, none, icb), 6400)
	check("and does not when it is larger",
		ortho.OrFallback(102400, none, icb), icb)
	check("a scrollport counts too",
		ortho.OrFallback(none, 3200, icb), 3200)
	check("the smallest of all three wins",
		ortho.OrFallback(6400, 3200, icb), 3200)
	check("in either order", ortho.OrFallback(3200, 6400, icb), 3200)
	check("a zero candidate is a candidate, because zero is a size",
		ortho.OrFallback(0, 6400, icb), 0)
	check("and so is a negative one",
		ortho.OrFallback(-6400, none, icb), -6400)
	check("the not-a-length is never the answer",
		boolOf(ortho.OrFallback(none, none, icb) != none), 1)
	check("even when two of three are missing",
		boolOf(ortho.OrFallback(none, none, 0) != none), 1)

	// --- placing the box uses each mode exactly once ----------------------
	//
	// The compatibility anchor: when the two modes are equal, the
	// two-mode placement is exactly `nome.geom`'s single-mode one. That
	// makes the orthogonal case the general one and the old one a special
	// case of it, rather than two code paths that have to agree.
	for _, m := range modes {
		for d := int32(0); d < 2; d++ {
			n := m.name
			w := geom.GmWidth(320, 160, m.code)
			h := geom.GmHeight(320, 160, m.code)
			check("same mode agrees with gm-x: "+n,
				ortho.OrPlaceX(320, 160, m.code, 64, 128, m.code, d, 1280, 640),
				geom.GmX(64, 128, m.code, d, 1280, 640, w, h))
			check("same mode agrees with gm-y: "+n,
				ortho.OrPlaceY(320, 160, m.code, 64, 128, m.code, d, 1280, 640),
				geom.GmY(64, 128, m.code, d, 1280, 640, w, h))
		}
	}

	// THE SIZE IS CONVERTED IN THE BOX'S MODE, which is what these say: a
	// square box is placed identically whatever its own writing mode is,
	// because a square's physical size does not depend on which axis is
	// which — and a non-square box is not. A placement that used the
	// container's mode for the size passes the first and fails the second.
	//
	// THE CONTAINER IS RTL ON PURPOSE. In an ltr container the x is the
	// offset and the box's size never enters the answer, so the same check
	// against `wm.WmLtr()` is vacuous — it passes for any size conversion
	// at all, including none. Measuring back from the far side is what puts
	// the size in the arithmetic.
	for _, b := range modes {
		n := b.name + " in horizontal-tb rtl"
		check("a square box's placement ignores its own mode: "+n,
			ortho.OrPlaceX(320, 320, b.code, 64, 128, htb, wm.WmRtl(), 1280, 640),
			int32(1280-64-320))
	}
	for _, b := range modes {
		n := b.name + " in horizontal-tb rtl"
		want := int32(1280 - 64 - 320)
		if b.vertical {
			want = 1280 - 64 - 160
		}
		check("and a non-square box's does not: "+n,
			ortho.OrPlaceX(320, 160, b.code, 64, 128, htb, wm.WmRtl(), 1280, 640),
			want)
	}
	check("a non-square box's does not, in a mode that measures from the far "+
		"side",
		boolOf(ortho.OrPlaceX(320, 160, vrl, 64, 128, wm.WmVerticalRl(),
			wm.WmLtr(), 1280, 640) !=
			ortho.OrPlaceX(320, 160, htb, 64, 128, wm.WmVerticalRl(),
				wm.WmLtr(), 1280, 640)), 1)

	// THE OFFSET IS CONVERTED IN THE CONTAINER'S MODE. §7.3's worked
	// example: a vertical child in a horizontal-tb ltr parent. The parent
	// measures x from its left and y from its top, so the child's inline
	// offset is the x and its block offset the y — its OWN mode does not
	// get a say in that, only in how its size turns into a width.
	check("§7.3's example: the x is the container's inline offset",
		ortho.OrPlaceX(320, 160, vrl, 64, 128, htb, wm.WmLtr(), 1280, 640), 64)
	check("and the y is its block offset",
		ortho.OrPlaceY(320, 160, vrl, 64, 128, htb, wm.WmLtr(), 1280, 640), 128)
	check("which is what a parallel box in the same container gets too",
		ortho.OrPlaceX(320, 160, htb, 64, 128, htb, wm.WmLtr(), 1280, 640), 64)
	// AND IN AN RTL CONTAINER THE X MEASURES BACK, with the child's own
	// width — which is the one place the two modes are both load-bearing in
	// a single number: 1280 − 64 − width, where width comes from the
	// child's mode. A vertical child's width is its BLOCK size, 160.
	check("an rtl container measures the x back, past the child's own width",
		ortho.OrPlaceX(320, 160, vrl, 64, 128, htb, wm.WmRtl(), 1280, 640),
		1280-64-160)
	check("and a parallel child's width there is its inline size",
		ortho.OrPlaceX(320, 160, htb, 64, 128, htb, wm.WmRtl(), 1280, 640),
		1280-64-320)

	// --- only the box's PHYSICAL size reaches the placement --------------
	//
	// The strongest statement of §7.3's division, and the one that does not
	// restate the implementation: the box's own writing mode enters a
	// placement ONLY through the size conversion and never through the
	// offset. So a box placed in a container is where a box of the same
	// PHYSICAL size, written in the container's own mode, would be.
	//
	// The left side converts the size in the box's mode and the offset in
	// the container's. The right side describes the same physical box in the
	// container's mode, so its size conversion is the identity — and the two
	// agree exactly when the offset ignored the box's mode. A placement that
	// used the box's mode for the offset fails this for every perpendicular
	// pair, which is what the §7.3 example alone did not say often enough.
	for _, b := range modes {
		for _, c := range modes {
			for d := int32(0); d < 2; d++ {
				n := b.name + " in " + c.name
				w := geom.GmWidth(320, 160, b.code)
				h := geom.GmHeight(320, 160, b.code)
				si := geom.GmInlineSize(w, h, c.code)
				sb := geom.GmBlockSize(w, h, c.code)
				check("the x sees only the physical size: "+n,
					ortho.OrPlaceX(320, 160, b.code, 64, 128, c.code, d,
						1280, 640),
					ortho.OrPlaceX(si, sb, c.code, 64, 128, c.code, d,
						1280, 640))
				check("and the y sees only the physical size: "+n,
					ortho.OrPlaceY(320, 160, b.code, 64, 128, c.code, d,
						1280, 640),
					ortho.OrPlaceY(si, sb, c.code, 64, 128, c.code, d,
						1280, 640))
			}
		}
	}

	total := pass + fail
	fmt.Printf("  ortho: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func boolOf(b bool) int32 {
	if b {
		return 1
	}
	return 0
}
