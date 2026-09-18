package main

// Does nome resolve a block-level box's inline size the way CSS 2.1 §10.3.3
// says?
//
// §10.3.3 is one equality and five rules in a stated ORDER. The order is the
// whole difficulty — the rules overlap, and applying them in another order
// gives different answers for cases that occur constantly. So the checks are:
//
//   * THE EQUALITY, over every combination of the inputs. It is what §10.3.3
//     opens with and everything else is a way of satisfying it, so it holds
//     for every input that is not over-constrained — and for the
//     over-constrained ones it holds too, because the ignored margin is
//     recomputed to make it hold. That makes it a property over the whole
//     input space rather than a case.
//   * EACH RULE'S OWN CASE, named, with the inputs the spec's prose
//     describes.
//   * THE ORDERINGS THAT MATTER. Rule one protects rule five; rule four
//     precedes rule five. Both are checked with the case that tells the two
//     orders apart.

import (
	"fmt"
	"os"
	"strings"

	"nome/lu"
	"nome/sizing"
	"nome/wm"
)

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

	auto := sizing.SzAuto()
	ltr, rtl := wm.WmLtr(), wm.WmRtl()
	size := func(avail, ms, me, es, ee, sz, dir int32) int32 {
		return sizing.SzInline(avail, ms, me, es, ee, sz, dir, sizing.SzSize())
	}
	mStart := func(avail, ms, me, es, ee, sz, dir int32) int32 {
		return sizing.SzInline(avail, ms, me, es, ee, sz, dir,
			sizing.SzMarginStart())
	}
	mEnd := func(avail, ms, me, es, ee, sz, dir int32) int32 {
		return sizing.SzInline(avail, ms, me, es, ee, sz, dir,
			sizing.SzMarginEnd())
	}

	// --- `auto` is not a length -------------------------------------------
	check("auto is outside every length's range",
		boolOf(auto < -lu.LuLimit() || auto > lu.LuLimit()), 1)
	check("zero is not auto", sizing.SzIsAuto(0), 0)
	check("a negative margin is not auto", sizing.SzIsAuto(-640), 0)
	check("the limit is not auto", sizing.SzIsAuto(lu.LuLimit()), 0)
	check("only auto is", sizing.SzIsAuto(auto), 1)

	// --- the equality, over the whole input space -------------------------
	//
	// §10.3.3's opening sentence. Every rule below is a way of satisfying
	// it, so it must hold for every input — including the over-constrained
	// ones, where the ignored margin is recomputed to make it hold.
	values := []int32{auto, 0, 640, -320, 6400, 25600}
	for _, ms := range values {
		for _, me := range values {
			for _, sz := range values {
				for _, es := range []int32{0, 64} {
					for _, ee := range []int32{0, 128} {
						for _, dir := range []int32{ltr, rtl} {
							for _, avail := range []int32{0, 12800} {
								n := fmt.Sprintf("the equality holds: "+
									"%d %d %d %d %d %d %d",
									avail, ms, me, es, ee, sz, dir)
								check(n, sizing.SzOuter(avail, ms, me, es, ee,
									sz, dir), avail)
							}
						}
					}
				}
			}
		}
	}

	// --- rule 3: exactly one auto follows from the equality ---------------
	check("3. an auto start margin takes what is left",
		mStart(12800, auto, 640, 64, 128, 6400, ltr),
		12800-640-64-128-6400)
	check("3. and an auto end margin",
		mEnd(12800, 640, auto, 64, 128, 6400, ltr),
		12800-640-64-128-6400)
	check("3. the size is untouched either way",
		size(12800, auto, 640, 64, 128, 6400, ltr), 6400)
	check("3. an auto margin can come out negative, when the box overflows",
		mEnd(1280, 640, auto, 64, 128, 6400, ltr),
		1280-640-64-128-6400)

	// --- rule 4: an auto size takes what is left, other autos become 0 ----
	check("4. an auto size takes what is left",
		size(12800, 640, 320, 64, 128, auto, ltr),
		12800-640-320-64-128)
	check("4. with auto margins zeroed, not solved for",
		size(12800, auto, auto, 64, 128, auto, ltr), 12800-64-128)
	check("4. and those margins are zero",
		mStart(12800, auto, auto, 64, 128, auto, ltr), 0)
	check("4. both of them", mEnd(12800, auto, auto, 64, 128, auto, ltr), 0)
	check("4. one auto margin beside an auto size is also zero",
		mStart(12800, auto, 320, 64, 128, auto, ltr), 0)
	check("4. and the size takes the rest",
		size(12800, auto, 320, 64, 128, auto, ltr), 12800-320-64-128)
	// AN AUTO SIZE CAN COME OUT NEGATIVE. §10.3.3 does not floor it; that is
	// `min-width`'s job in §10.4, whose initial value is 0 — so the raw
	// answer is the honest one here and the flooring is deferred.
	check("4. an auto size can come out negative, and is not floored here",
		size(640, 6400, 6400, 64, 128, auto, ltr), 640-6400-6400-64-128)

	// --- rule 5: two auto margins centre the box --------------------------
	check("5. two auto margins are equal",
		mStart(12800, auto, auto, 0, 0, 6400, ltr),
		mEnd(12800, auto, auto, 0, 0, 6400, ltr))
	check("5. and each is half the free space",
		mStart(12800, auto, auto, 0, 0, 6400, ltr), (12800-6400)/2)
	check("5. the size is untouched",
		size(12800, auto, auto, 0, 0, 6400, ltr), 6400)
	check("5. centring is the same in rtl",
		mStart(12800, auto, auto, 0, 0, 6400, rtl), (12800-6400)/2)
	check("5. and borders and padding count against the free space",
		mStart(12800, auto, auto, 64, 128, 6400, ltr),
		(12800-6400-64-128)/2)
	// THE EQUALITY IS EXACT AND THE ODD UNIT GOES TO THE START MARGIN. Free
	// space is a whole number of 64ths and half of an odd one is not, so
	// something takes the remainder — and which one is decided by `lu-div`,
	// the project's single rounding rule, which rounds half away from zero.
	// The first version of this check asserted the END margin, on the
	// reasoning Chromium's truncating division would give; nome rounds, so
	// the extra unit lands on the start. Picking by the unit's own rule
	// rather than by taste is what D245 argued for.
	check("5. an odd free space still satisfies the equality exactly",
		sizing.SzOuter(12801, auto, auto, 0, 0, 6400, ltr), 12801)
	check("5. with the extra unit on the START margin, per lu-div's rounding",
		mStart(12801, auto, auto, 0, 0, 6400, ltr), (12801-6400+1)/2)
	check("5. so the two differ by exactly one",
		mStart(12801, auto, auto, 0, 0, 6400, ltr)-
			mEnd(12801, auto, auto, 0, 0, 6400, ltr), 1)
	check("5. and an even free space splits exactly",
		mStart(12800, auto, auto, 0, 0, 6400, ltr)-
			mEnd(12800, auto, auto, 0, 0, 6400, ltr), 0)

	// --- rule 2: over-constrained, and which margin is ignored ------------
	//
	// Nothing is auto and the numbers do not add up. §10.3.3: in `ltr` the
	// END margin is ignored, in `rtl` the START one.
	check("2. ltr ignores the end margin",
		mEnd(12800, 640, 999999, 64, 128, 6400, ltr),
		12800-640-64-128-6400)
	check("2. and keeps the start one",
		mStart(12800, 640, 999999, 64, 128, 6400, ltr), 640)
	check("2. rtl ignores the start margin",
		mStart(12800, 999999, 640, 64, 128, 6400, rtl),
		12800-640-64-128-6400)
	check("2. and keeps the end one",
		mEnd(12800, 999999, 640, 64, 128, 6400, rtl), 640)
	// IT IS UNCONDITIONAL AND THAT IS CORRECT: when the equality already
	// holds, recomputing the ignored margin answers the value it had. So
	// there is no "is it over-constrained" test that could be wrong.
	fits := int32(12800 - 640 - 64 - 128 - 6400)
	check("2. a box that already fits is unchanged",
		mEnd(12800, 640, fits, 64, 128, 6400, ltr), fits)
	check("2. and its start margin too",
		mStart(12800, 640, fits, 64, 128, 6400, ltr), 640)
	check("2. and its size", size(12800, 640, fits, 64, 128, 6400, ltr), 6400)

	// --- rule 1 protects rule 5 -------------------------------------------
	//
	// A box WIDER than its container with two auto margins. Without rule
	// one, rule five would centre it on NEGATIVE free space and give it two
	// equal negative margins. With rule one the margins become zero first,
	// and the box then over-constrains and overflows on the end side.
	check("1. an overflowing box's auto start margin is zeroed, not halved",
		mStart(1280, auto, auto, 0, 0, 6400, ltr), 0)
	check("1. and the overflow lands on the end margin in ltr",
		mEnd(1280, auto, auto, 0, 0, 6400, ltr), 1280-6400)
	check("1. on the start margin in rtl",
		mStart(1280, auto, auto, 0, 0, 6400, rtl), 1280-6400)
	check("1. and the size is not touched",
		size(1280, auto, auto, 0, 0, 6400, ltr), 6400)
	// WITHOUT RULE ONE the answer would be a centred overflow: both margins
	// equal to half of −5120. This check states the value rule one exists to
	// avoid, so it fails if rule one is dropped.
	check("1. rule one's whole purpose: NOT half the negative free space",
		boolOf(mStart(1280, auto, auto, 0, 0, 6400, ltr) != (1280-6400)/2), 1)
	// AND IT ONLY FIRES WHEN THE SIZE IS DEFINITE. §10.3.3 guards rule one
	// with "if `width` is not `auto`", so an auto-size box that overflows
	// through its margins alone does not get them zeroed by rule one — rule
	// four zeroes them instead, which is a different rule with the same
	// effect here and a different one elsewhere.
	check("1. it does not fire for an auto size",
		size(1280, auto, auto, 0, 0, auto, ltr), 1280)
	// A BOX THAT EXACTLY FITS IS NOT OVERFLOWING: rule one asks for
	// strictly larger, so the margins stay auto and rule five centres them
	// on zero free space.
	check("1. a box that exactly fills its container still centres",
		mStart(6400, auto, auto, 0, 0, 6400, ltr), 0)
	check("1. on zero free space", mEnd(6400, auto, auto, 0, 0, 6400, ltr), 0)
	check("1. and one unit wider does not centre",
		mEnd(6400, auto, auto, 0, 0, 6464, ltr), -64)

	// --- rule one counts the DEFINITE margin ------------------------------
	//
	// §10.3.3: "plus any of `margin-left` or `margin-right` that are not
	// `auto`". A mutation dropping that clause survived the checks above,
	// because they all put the `auto` margin on the side over-constraint
	// ignores — and there the two paths coincide: zeroing an auto margin and
	// then solving for the ignored one gives the same number as solving for
	// the auto one directly.
	//
	// The case that tells them apart is the other way round: the `auto`
	// margin is the one over-constraint does NOT ignore. `margin-left: auto`
	// with a definite `margin-right` on a box that overflows, in ltr.
	check("1. counts the definite margin: auto start, definite end, ltr",
		mStart(6400, auto, 1000, 0, 0, 6000, ltr), 0)
	check("1. and the ignored end margin takes the rest",
		mEnd(6400, auto, 1000, 0, 0, 6000, ltr), 6400-6000)
	// Without the clause, rule one would not fire: the auto start margin
	// would be solved for and come out negative, and the end margin would
	// keep its specified value. Stating the value the clause exists to
	// avoid, so dropping it fails rather than passing differently.
	check("1. NOT the negative margin a missed rule one would give",
		boolOf(mStart(6400, auto, 1000, 0, 0, 6000, ltr) != -600), 1)
	// And its mirror: in rtl the ignored margin is the start one, so the
	// distinguishing case has the `auto` on the END.
	check("1. counts the definite margin: definite start, auto end, rtl",
		mEnd(6400, 1000, auto, 0, 0, 6000, rtl), 0)
	check("1. and the ignored start margin takes the rest",
		mStart(6400, 1000, auto, 0, 0, 6000, rtl), 6400-6000)
	check("1. NOT the negative margin a missed rule one would give, in rtl",
		boolOf(mEnd(6400, 1000, auto, 0, 0, 6000, rtl) != -600), 1)
	// The coinciding cases, kept so the pair is visible together: here the
	// auto margin IS the ignored one and both paths agree.
	check("1. the coinciding case: auto END margin in ltr",
		mEnd(6400, 1000, auto, 0, 0, 6000, ltr), 6400-6000-1000)
	check("1. and auto START margin in rtl",
		mStart(6400, auto, 1000, 0, 0, 6000, rtl), 6400-6000-1000)

	// --- an odd free space in BOTH directions -----------------------------
	//
	// Rule two is unconditional and runs last, so it recomputes one margin
	// from the other: in ltr the end margin, in rtl the start one. That
	// makes each of rule five's two assignments live in exactly ONE
	// direction — `ms` in ltr and `me` in rtl — so an odd free space has to
	// be checked in both, or half of rule five is untested. A mutation
	// replacing the remainder with a second halving survived on ltr alone.
	check("5. an odd free space in rtl satisfies the equality exactly",
		sizing.SzOuter(12801, auto, auto, 0, 0, 6400, rtl), 12801)
	check("5. and puts the extra unit on the start margin there too",
		mStart(12801, auto, auto, 0, 0, 6400, rtl),
		mStart(12801, auto, auto, 0, 0, 6400, ltr))
	check("5. so the two directions agree on an odd split",
		mEnd(12801, auto, auto, 0, 0, 6400, rtl),
		mEnd(12801, auto, auto, 0, 0, 6400, ltr))
	check("5. and they differ by one in rtl as well",
		mStart(12801, auto, auto, 0, 0, 6400, rtl)-
			mEnd(12801, auto, auto, 0, 0, 6400, rtl), 1)

	// --- rule 4 precedes rule 5 -------------------------------------------
	//
	// Both an auto size and two auto margins. Rule four first means the
	// margins are zeroed and the size takes everything; rule five first
	// would centre a box whose size is not yet known.
	check("4 before 5: the size takes everything",
		size(12800, auto, auto, 0, 0, auto, ltr), 12800)
	check("4 before 5: and the margins are zero, not half of anything",
		mStart(12800, auto, auto, 0, 0, auto, ltr), 0)

	// --- nothing auto at all, in a zero-width container -------------------
	check("a zero-width container over-constrains everything",
		mEnd(0, 0, 0, 0, 0, 6400, ltr), -6400)
	check("and an auto size in one comes out negative only by its edges",
		size(0, 0, 0, 64, 128, auto, ltr), -64-128)

	// --- the three answers are one resolution -----------------------------
	//
	// `which` picks an answer from ONE resolution rather than running three.
	// The check is that the three agree with each other — which they cannot
	// fail to do unless the rule is implemented more than once.
	for _, ms := range values {
		for _, me := range values {
			for _, sz := range values {
				for _, dir := range []int32{ltr, rtl} {
					a := mStart(12800, ms, me, 64, 128, sz, dir)
					b := mEnd(12800, ms, me, 64, 128, sz, dir)
					c := size(12800, ms, me, 64, 128, sz, dir)
					n := fmt.Sprintf("the three answers agree: %d %d %d %d",
						ms, me, sz, dir)
					check(n, a+b+c+64+128, 12800)
				}
			}
		}
	}

	total := pass + fail
	fmt.Printf("  sizing: %d of %d (%.1f%%)\n", pass, total,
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
