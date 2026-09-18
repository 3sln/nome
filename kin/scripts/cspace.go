package main

// Does the constraint space hold what a layout algorithm reads, and nothing
// it may not?
//
// There is no layout yet, so what a gate can check is the record's own
// invariants — and those are worth checking, because two of them are where a
// layout algorithm written later would go wrong quietly:
//
//   * AN INDEFINITE SIZE IS NOT A NUMBER. It has to survive being stored,
//     be distinguishable from every real size including zero and negatives,
//     and not be clamped into one.
//   * THE USED DIRECTION IS NEVER THE STORED ONE. `text-orientation:
//     upright` in a vertical mode uses `ltr` whatever `direction` said, so
//     a space has to answer the used value and hold the computed one.

import (
	"fmt"
	"os"
	"strings"

	"nome/cspace"
	"nome/lu"
	"nome/port"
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

	sp := port.NewCells()
	ind := cspace.CsIndefinite()

	// --- every field round trips -----------------------------------------
	row := cspace.CsPush(sp, 6400, 3200, 1600, 800,
		wm.WmVerticalRl(), wm.WmRtl(), wm.WmMixed(), 1, 0)
	check("the row index is the count before it", row, 0)
	check("available inline", cspace.CsAt(sp, row, cspace.CfAvailInline()), 6400)
	check("available block", cspace.CsAt(sp, row, cspace.CfAvailBlock()), 3200)
	check("percentage inline", cspace.CsAt(sp, row, cspace.CfPctInline()), 1600)
	check("percentage block", cspace.CsAt(sp, row, cspace.CfPctBlock()), 800)
	check("the writing mode", cspace.CsAt(sp, row, cspace.CfMode()),
		wm.WmVerticalRl())
	check("the COMPUTED direction is what is stored",
		cspace.CsAt(sp, row, cspace.CfDir()), wm.WmRtl())
	check("the orientation", cspace.CsAt(sp, row, cspace.CfOrient()),
		wm.WmMixed())
	check("fixed inline", cspace.CsAt(sp, row, cspace.CfFixedInline()), 1)
	check("fixed block", cspace.CsAt(sp, row, cspace.CfFixedBlock()), 0)

	// --- the axis accessors ask the same question twice -------------------
	check("avail on the inline axis", cspace.CsAvail(sp, row, 0), 6400)
	check("avail on the block axis", cspace.CsAvail(sp, row, 1), 3200)
	check("pct on the inline axis", cspace.CsPct(sp, row, 0), 1600)
	check("pct on the block axis", cspace.CsPct(sp, row, 1), 800)
	check("fixed on the inline axis", cspace.CsFixed(sp, row, 0), 1)
	check("fixed on the block axis", cspace.CsFixed(sp, row, 1), 0)

	// --- the indefinite size ----------------------------------------------
	//
	// It must be distinguishable from every real size, survive storage, and
	// not be clamped. -1 would fail the second of those tests below and 0
	// the third.
	check("the sentinel is outside the engine's range",
		boolOf(ind < -lu.LuLimit() || ind > lu.LuLimit()), 1)
	check("zero is a definite size", cspace.CsDefinite(0), 1)
	check("a negative size is definite, because over-constrained is a thing",
		cspace.CsDefinite(-6400), 1)
	check("the limit is definite", cspace.CsDefinite(lu.LuLimit()), 1)
	check("minus the limit is definite", cspace.CsDefinite(-lu.LuLimit()), 1)
	check("the sentinel is not", cspace.CsDefinite(ind), 0)

	r2 := cspace.CsPush(sp, ind, ind, ind, ind,
		wm.WmHorizontalTb(), wm.WmLtr(), wm.WmMixed(), 0, 0)
	check("an indefinite size survives being stored",
		cspace.CsAt(sp, r2, cspace.CfAvailBlock()), ind)
	check("and is not clamped into a length",
		cspace.CsDefinite(cspace.CsAt(sp, r2, cspace.CfAvailBlock())), 0)
	// A REAL SIZE IS CLAMPED. The out-of-range value is the limit plus a
	// thousand and not the limit times two, because times two overflows an
	// int32 HERE, in the test, and arrives negative — the same trap that
	// `lu-add`'s first version fell into, and the reason the gate said
	// `want 1200000000, got -1200000000` on its first run. The check was
	// wrong, not the clamp.
	check("while a real size IS clamped",
		cspace.CsAt(sp, cspace.CsPush(sp, lu.LuLimit()+1000, 0, 0, 0,
			wm.WmHorizontalTb(), wm.WmLtr(), wm.WmMixed(), 0, 0),
			cspace.CfAvailInline()), lu.LuLimit())
	// AND THE SENTINEL'S COST, stated so it is not a surprise: the value one
	// past the limit means indefinite, so a caller who passes it meaning a
	// length gets an indefinite size. Every real length is clamped into the
	// limit, so no length can be this value — but a caller computing one by
	// hand could be.
	check("one past the limit is the sentinel and not a length",
		cspace.CsDefinite(-lu.LuLimit()-1), 0)

	// --- the used direction, which is the point of asking a space ---------
	for _, m := range modes {
		vertical := wm.WmVertical(m.code) == 1
		r := cspace.CsPush(sp, 6400, 3200, 6400, 3200,
			m.code, wm.WmRtl(), wm.WmUpright(), 0, 0)
		want := wm.WmRtl()
		if vertical {
			want = wm.WmLtr()
		}
		check("upright over rtl in "+m.name+" uses",
			cspace.CsUsedDir(sp, r), want)
		check("and the stored direction is still rtl in "+m.name,
			cspace.CsAt(sp, r, cspace.CfDir()), wm.WmRtl())
		check(m.name+" is vertical", cspace.CsVertical(sp, r),
			boolOf(vertical))

		r3 := cspace.CsPush(sp, 6400, 3200, 6400, 3200,
			m.code, wm.WmRtl(), wm.WmMixed(), 0, 0)
		check("mixed over rtl in "+m.name+" uses",
			cspace.CsUsedDir(sp, r3), wm.WmRtl())
	}

	// --- the arena grows with depth and is given back ---------------------
	before := cspace.CsCount(sp)
	deep := cspace.CsPush(sp, 1, 2, 3, 4, wm.WmHorizontalTb(), wm.WmLtr(),
		wm.WmMixed(), 0, 0)
	check("pushing adds one row", cspace.CsCount(sp), before+1)
	check("and the row is the one before the new count", deep, before)
	cspace.CsDropTo(sp, before)
	check("dropping gives it back", cspace.CsCount(sp), before)

	total := pass + fail
	fmt.Printf("  cspace: %d of %d (%.1f%%)\n", pass, total,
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
