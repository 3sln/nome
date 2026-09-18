package main

// Does the layout unit's arithmetic hold, and does it saturate where SPEC §7
// says it does?
//
// There is no corpus file and there is no spec table to extract: 1/64 of a
// CSS pixel in an i32 is nome's decision, not CSS's, so what a gate can check
// is that the decision is kept. Every row is an identity or a boundary, and
// the boundaries are what the checks are for — the middle of the range is
// where integer arithmetic is uninteresting.

import (
	"fmt"
	"os"
	"strings"

	"nome/lu"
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

	one := lu.LuOne()
	lim := lu.LuLimit()

	// --- the unit ---------------------------------------------------------
	check("a pixel is 64 units", one, 64)
	check("a whole number of pixels converts", lu.LuFromPx(3), 192)
	check("and back", lu.LuPx(192), 3)

	// --- rounding, which is one rule for the whole engine -----------------
	check("half a pixel rounds away from zero", lu.LuPx(32), 1)
	check("and so does minus half", lu.LuPx(-32), -1)
	check("just under half rounds down", lu.LuPx(31), 0)
	check("just over half rounds up", lu.LuPx(33), 1)
	check("round keeps it a length", lu.LuRound(33), 64)
	check("floor goes DOWN and not toward zero", lu.LuFloor(-32), -64)
	check("floor of a positive", lu.LuFloor(96), 64)
	check("floor of a whole pixel is itself", lu.LuFloor(-64), -64)
	check("ceil goes up", lu.LuCeil(33), 64)
	check("ceil of a negative", lu.LuCeil(-96), -64)
	check("ceil of a whole pixel is itself", lu.LuCeil(64), 64)

	// --- saturation, which SPEC §7 states as a divergence -----------------
	check("addition saturates", lu.LuAdd(lim, lim), lim)
	check("and the other way", lu.LuSub(-lim, lim), -lim)
	check("subtraction of the limit from itself is zero",
		lu.LuSub(lim, lim), 0)
	check("multiplication saturates", lu.LuMul(lim, 3), lim)
	check("and keeps the sign", lu.LuMul(lim, -3), -lim)
	check("and with a negative operand", lu.LuMul(-lim, 3), -lim)
	check("and with two", lu.LuMul(-lim, -3), lim)
	check("times zero is zero and not the limit", lu.LuMul(lim, 0), 0)
	check("times one is itself", lu.LuMul(lim, 1), lim)
	check("a scale that would overflow saturates",
		lu.LuScale(lim, 1000, 1), lim)
	check("and a negative one", lu.LuScale(lim, -1000, 1), -lim)
	check("converting a huge pixel count saturates",
		lu.LuFromPx(100000000), lim)

	// --- scaling, which is every percentage in the engine -----------------
	check("half of a pixel", lu.LuScale(64, 1, 2), 32)
	check("a third of a pixel rounds", lu.LuScale(64, 1, 3), 21)
	check("and two thirds", lu.LuScale(64, 2, 3), 43)
	check("a percentage of a big length is exact",
		lu.LuScale(64000, 50, 100), 32000)
	check("a ratio at millionths", lu.LuScale(64, 1500000, 1000000), 96)
	check("scaling a negative length", lu.LuScale(-64, 1, 2), -32)
	check("a negative numerator", lu.LuScale(64, -1, 2), -32)
	check("two negatives", lu.LuScale(-64, -1, 2), 32)
	// A CENTIMETRE IS WHAT THE SPLIT IS FOR. `2.54cm` is 96 pixels, which
	// is 6144 units, and getting there by multiplying first is 6144 times
	// 4800 — not an i32.
	check("a centimetre does not overflow on the way",
		lu.LuScale(6144, 4800, 4800), 6144)

	// --- dividing by nothing ---------------------------------------------
	check("dividing by zero answers zero", lu.LuDiv(64, 0), 0)
	check("scaling by a zero denominator answers zero",
		lu.LuScale(64, 1, 0), 0)
	check("a length divided into three", lu.LuDiv(64, 3), 21)
	check("and into a negative count", lu.LuDiv(64, -3), -21)

	// --- the small ones ---------------------------------------------------
	check("min", lu.LuMin(-32, 32), -32)
	check("max", lu.LuMax(-32, 32), 32)
	check("abs", lu.LuAbs(-32), 32)
	check("abs of zero", lu.LuAbs(0), 0)
	check("neg", lu.LuNeg(32), -32)
	check("clamp lets a real length through", lu.LuClamp(64), 64)
	check("and stops an unreal one", lu.LuClamp(lim+1000), lim)

	// --- the not-a-length -------------------------------------------------
	//
	// One past the limit, which is the whole of why it works: `lu-clamp` is
	// total, so every length that reaches layout is inside the limit and a
	// value one further out is unreachable by any arithmetic here. What the
	// gate has to say is that the values a caller might reach for INSTEAD are
	// all real lengths — 0 is an empty box and -1 is a box pulled up by a
	// negative margin — because that is the reason it is not one of them.
	check("the not-a-length is one past the limit", lu.LuNone(), -lim-1)
	check("it is outside the range every length is clamped into",
		boolOf(lu.LuNone() < -lim || lu.LuNone() > lim), 1)
	check("zero is a length", boolOf(0 >= -lim && 0 <= lim), 1)
	check("minus one is a length", boolOf(-1 >= -lim && -1 <= lim), 1)
	check("minus the limit is a length, and is not the not-a-length",
		boolOf(-lim != lu.LuNone()), 1)
	check("no arithmetic here can produce it: not the sum of two limits",
		boolOf(lu.LuAdd(-lim, -lim) != lu.LuNone()), 1)
	check("nor the difference", boolOf(lu.LuSub(-lim, lim) != lu.LuNone()), 1)
	check("and a clamp of it is minus the limit, a real length -- which is",
		lu.LuClamp(lu.LuNone()), -lim)
	check("why nothing may clamp a not-a-length",
		boolOf(lu.LuClamp(lu.LuNone()) != lu.LuNone()), 1)

	total := pass + fail
	fmt.Printf("  lu: %d of %d (%.1f%%)\n", pass, total,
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
