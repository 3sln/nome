package main

// Does the margin strut collapse margins the way CSS 2.1 §8.3.1 says?
//
// §8.3.1 states the rule as three cases — both positive, both negative,
// mixed — and the strut keeps two running maxima whose sum reproduces all
// three with no branch. So the checks are:
//
//   * §8.3.1's three cases, asked of `st-collapse` directly, because that is
//     how the specification is written and a corpus should be able to ask
//     the specification's question.
//   * COLLAPSING IS N-ARY AND NOT A BINARY RULE FOLDED. §8.3.1 describes one
//     computation over the whole set of adjoining margins, and folding a
//     two-margin rule pairwise gives a different answer — which is exactly
//     why ALGORITHMS.md §2.1 says to carry a strut rather than a number. The
//     STRUT's fold is associative, because a max and a min separately are.
//   * A STRUT WHOSE VALUE IS ZERO IS NOT AN EMPTY STRUT. +10 and -10
//     collapse to nothing and are not nothing; a single margin of 0 is not
//     nothing either. Emptiness decides whether a block's position is still
//     open, so it cannot be a comparison against the value.

import (
	"fmt"
	"os"
	"strings"

	"nome/lu"
	"nome/port"
	"nome/strut"
)

// A sweep that crosses zero in both directions, so every one of §8.3.1's
// three cases appears in every permutation below.
var margins = []int32{0, 64, 640, -64, -640, 1, -1, 320, -320}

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

	st := port.NewCells()

	// --- §8.3.1's three cases ---------------------------------------------
	check("both positive: the larger wins", strut.StCollapse(640, 320), 640)
	check("in either order", strut.StCollapse(320, 640), 640)
	check("both negative: the more negative wins",
		strut.StCollapse(-640, -320), -640)
	check("in either order too", strut.StCollapse(-320, -640), -640)
	check("mixed: the sum of the largest positive and the most negative",
		strut.StCollapse(640, -320), 320)
	check("and the other way", strut.StCollapse(-640, 320), -320)
	check("a margin collapsed with zero is itself",
		strut.StCollapse(640, 0), 640)
	check("including a negative one", strut.StCollapse(-640, 0), -640)
	check("zero with zero is zero", strut.StCollapse(0, 0), 0)
	check("equal and opposite cancel", strut.StCollapse(640, -640), 0)
	check("a margin collapsed with itself is itself",
		strut.StCollapse(640, 640), 640)
	check("and a negative one with itself", strut.StCollapse(-64, -64), -64)

	// AND THE THREE CASES ARE ONE SUM, said as a property over the sweep:
	// the answer is always the larger positive part plus the more negative
	// part, which is what makes the implementation branchless.
	for _, a := range margins {
		for _, b := range margins {
			p := maxOf(maxOf(a, 0), maxOf(b, 0))
			n := minOf(minOf(a, 0), minOf(b, 0))
			check(fmt.Sprintf("collapse is the sum of the maxima: %d, %d", a, b),
				strut.StCollapse(a, b), p+n)
			check(fmt.Sprintf("and is commutative: %d, %d", a, b),
				strut.StCollapse(a, b), strut.StCollapse(b, a))
		}
	}

	// --- collapsing is over a SET, not a binary rule folded ----------------
	//
	// §8.3.1: "When two or more margins collapse, the resulting margin width
	// is the maximum of the collapsing margins' widths. In the case of
	// negative margins, the maximum of the absolute values of the negative
	// adjoining margins is deducted from the maximum of the positive
	// adjoining margins." One computation over the whole set — so the
	// expectation here is computed over the whole run and NOT by folding
	// `st-collapse`.
	//
	// THE SMALLEST CASE THAT TELLS THEM APART is {-320, +320, -320}, and the
	// first version of this gate got it wrong in the test rather than in the
	// strut: folding says −320 and the set says 0, because collapsing −320
	// with +320 to 0 loses the fact that a positive of 320 was ever seen.
	// That loss is the whole argument for a strut.
	check("the set answer for -320, +320, -320 is zero",
		nary(-320, 320, -320), 0)
	check("while folding the two-margin rule says otherwise",
		strut.StCollapse(strut.StCollapse(-320, 320), -320), -320)
	check("and the strut agrees with the set", func() int32 {
		r := strut.StPush(st)
		strut.StAppend(st, r, -320)
		strut.StAppend(st, r, 320)
		v := strut.StAppend(st, r, -320)
		strut.StDropTo(st, r)
		return v
	}(), 0)

	for _, a := range margins {
		for _, b := range margins {
			for _, c := range margins {
				r := strut.StPush(st)
				strut.StAppend(st, r, a)
				strut.StAppend(st, r, b)
				got := strut.StAppend(st, r, c)
				want := nary(a, b, c)
				check(fmt.Sprintf("a strut collapses a run: %d %d %d", a, b, c),
					got, want)
				// AND THE STRUT'S FOLD IS ASSOCIATIVE AND COMMUTATIVE, which
				// is the property that makes two numbers enough — a max and a
				// min are each order-independent, so the pair is.
				r2 := strut.StPush(st)
				strut.StAppend(st, r2, c)
				strut.StAppend(st, r2, b)
				check(fmt.Sprintf("in any order: %d %d %d", a, b, c),
					strut.StAppend(st, r2, a), want)
				strut.StDropTo(st, r)
			}
		}
	}

	// --- empty is not zero-valued ------------------------------------------
	r := strut.StPush(st)
	check("a fresh strut is empty", strut.StEmpty(st, r), 1)
	check("and worth nothing", strut.StValue(st, r), 0)
	check("and nothing has been seen", strut.StAt(st, r, strut.SrSeen()), 0)
	strut.StAppend(st, r, 0)
	check("a margin of ZERO makes it non-empty", strut.StEmpty(st, r), 0)
	check("while leaving it worth nothing", strut.StValue(st, r), 0)
	check("because something has now been seen",
		strut.StAt(st, r, strut.SrSeen()), 1)

	r2 := strut.StPush(st)
	strut.StAppend(st, r2, 640)
	strut.StAppend(st, r2, -640)
	check("equal and opposite margins are worth nothing",
		strut.StValue(st, r2), 0)
	check("and the strut is emphatically not empty",
		strut.StEmpty(st, r2), 0)
	check("it remembers both", strut.StAt(st, r2, strut.SrPositive()), 640)
	check("separately", strut.StAt(st, r2, strut.SrNegative()), -640)
	check("and it has seen two", strut.StAt(st, r2, strut.SrSeen()), 2)
	// THE COUNT IS NOT A FLAG, and this is the second question it answers:
	// one margin means a block contributed its own, two means a top and a
	// bottom collapsed together, which is how a self-collapsing block is
	// told apart.
	r3 := strut.StPush(st)
	strut.StAppend(st, r3, 640)
	check("one margin seen", strut.StAt(st, r3, strut.SrSeen()), 1)
	strut.StAppend(st, r3, 640)
	check("the same margin twice is still two contributions",
		strut.StAt(st, r3, strut.SrSeen()), 2)
	check("though the value did not move", strut.StValue(st, r3), 640)

	// --- the invariant the redundant clamp rests on ------------------------
	//
	// `sr-positive` is never below zero and `sr-negative` never above it, at
	// every reachable state. That is worth checking directly rather than
	// reasoning about, because it is what makes the inner clamp in
	// `st-append` redundant — `max(p, m)` and `max(p, max(m, 0))` agree for
	// every p >= 0 and differ the moment p could be negative (p = −5, m = −3
	// gives −3 against 0). A mutation pass reports that inner clamp as a
	// SURVIVOR, and it is not: it is an equivalent mutant, and these checks
	// are the reason the equivalence holds.
	for _, a := range margins {
		for _, b := range margins {
			r := strut.StPush(st)
			strut.StAppend(st, r, a)
			strut.StAppend(st, r, b)
			check(fmt.Sprintf("the positive maximum is never negative: %d %d",
				a, b),
				boolOf(strut.StAt(st, r, strut.SrPositive()) >= 0), 1)
			check(fmt.Sprintf("the negative maximum is never positive: %d %d",
				a, b),
				boolOf(strut.StAt(st, r, strut.SrNegative()) <= 0), 1)
			strut.StDropTo(st, r)
		}
	}
	// And after a join, and after a reset, which are the other two ways a
	// field is written.
	for _, a := range margins {
		into := strut.StPush(st)
		from := strut.StPush(st)
		strut.StAppend(st, into, -a)
		strut.StAppend(st, from, a)
		strut.StJoin(st, into, from)
		check(fmt.Sprintf("a join keeps the positive sign: %d", a),
			boolOf(strut.StAt(st, into, strut.SrPositive()) >= 0), 1)
		check(fmt.Sprintf("and the negative sign: %d", a),
			boolOf(strut.StAt(st, into, strut.SrNegative()) <= 0), 1)
		strut.StReset(st, into)
		check(fmt.Sprintf("a reset leaves both at zero: %d", a),
			strut.StAt(st, into, strut.SrPositive())+
				strut.StAt(st, into, strut.SrNegative()), 0)
		strut.StDropTo(st, into)
	}

	// --- the maxima keep their signs ---------------------------------------
	//
	// `sr-positive` is never below zero and `sr-negative` never above it,
	// which is what makes their sum the answer without a case distinction.
	// A strut given only negative margins must still have a zero positive.
	r4 := strut.StPush(st)
	strut.StAppend(st, r4, -64)
	strut.StAppend(st, r4, -640)
	check("only negatives leaves the positive maximum at zero",
		strut.StAt(st, r4, strut.SrPositive()), 0)
	check("and the negative at the most negative",
		strut.StAt(st, r4, strut.SrNegative()), -640)
	check("so the value is that one", strut.StValue(st, r4), -640)
	r5 := strut.StPush(st)
	strut.StAppend(st, r5, 64)
	strut.StAppend(st, r5, 640)
	check("only positives leaves the negative maximum at zero",
		strut.StAt(st, r5, strut.SrNegative()), 0)
	check("and the value is the largest", strut.StValue(st, r5), 640)

	// --- joining a strut is appending its margins --------------------------
	//
	// What happens when a child's strut reaches its parent's: the margins
	// adjoining through an empty block adjoin whatever the parent had.
	for _, a := range margins {
		for _, b := range margins {
			into := strut.StPush(st)
			from := strut.StPush(st)
			strut.StAppend(st, into, a)
			strut.StAppend(st, from, b)
			got := strut.StJoin(st, into, from)
			check(fmt.Sprintf("joining is collapsing: %d into %d", b, a),
				got, strut.StCollapse(a, b))
			check(fmt.Sprintf("and the counts add: %d into %d", b, a),
				strut.StAt(st, into, strut.SrSeen()), 2)
			strut.StDropTo(st, into)
		}
	}
	e1 := strut.StPush(st)
	e2 := strut.StPush(st)
	strut.StAppend(st, e1, 640)
	check("joining an EMPTY strut changes nothing",
		strut.StJoin(st, e1, e2), 640)
	check("but it is still a contribution of none",
		strut.StAt(st, e1, strut.SrSeen()), 1)
	e3 := strut.StPush(st)
	check("joining INTO an empty strut takes the other's value",
		strut.StJoin(st, e3, e1), 640)
	check("and stops being empty", strut.StEmpty(st, e3), 0)

	// --- a reset is an interruption ----------------------------------------
	//
	// A border, a padding edge or a clearance interrupts the run of
	// adjoining margins: §8.3.1's adjoining conditions are all conditions
	// on there being nothing in between.
	r6 := strut.StPush(st)
	strut.StAppend(st, r6, 640)
	strut.StAppend(st, r6, -320)
	strut.StReset(st, r6)
	check("a reset strut is empty again", strut.StEmpty(st, r6), 1)
	check("and worth nothing", strut.StValue(st, r6), 0)
	check("with no positive left", strut.StAt(st, r6, strut.SrPositive()), 0)
	check("and no negative", strut.StAt(st, r6, strut.SrNegative()), 0)
	check("and a margin after it stands alone",
		strut.StAppend(st, r6, 64), 64)

	// --- a copy is for going back ------------------------------------------
	//
	// ALGORITHMS.md §2.1: a BFC offset resolved late may have to be
	// re-resolved, and a walk that goes back needs the strut it had before
	// it guessed.
	r7 := strut.StPush(st)
	strut.StAppend(st, r7, 640)
	strut.StAppend(st, r7, -320)
	saved := strut.StCopy(st, r7)
	check("a copy has the same value", strut.StValue(st, saved),
		strut.StValue(st, r7))
	check("the same positive", strut.StAt(st, saved, strut.SrPositive()), 640)
	check("the same negative", strut.StAt(st, saved, strut.SrNegative()), -320)
	check("and the same count", strut.StAt(st, saved, strut.SrSeen()), 2)
	strut.StAppend(st, r7, 1280)
	check("changing the original does not touch the copy",
		strut.StValue(st, saved), 320)
	check("while the original moved", strut.StValue(st, r7), 960)
	strut.StReset(st, r7)
	check("nor does resetting it", strut.StValue(st, saved), 320)
	check("and the copy is not empty either", strut.StEmpty(st, saved), 0)

	// --- the arena ---------------------------------------------------------
	before := strut.StCount(st)
	deep := strut.StPush(st)
	check("pushing adds one row", strut.StCount(st), before+1)
	check("and the row is the count before it", deep, before)
	check("the stride is three", strut.StStride(), 3)
	strut.StDropTo(st, before)
	check("dropping gives it back", strut.StCount(st), before)

	// --- margins out of range ----------------------------------------------
	//
	// A margin is a length, so it is clamped like one. The out-of-range
	// value is the limit plus a thousand rather than twice the limit,
	// because twice the limit overflows an int32 here in the test.
	r8 := strut.StPush(st)
	check("an over-range margin is clamped",
		strut.StAppend(st, r8, lu.LuLimit()+1000), lu.LuLimit())
	check("and an under-range one",
		strut.StAppend(st, r8, -lu.LuLimit()-1000),
		lu.LuLimit()-lu.LuLimit())
	check("the two maxima cannot overflow their sum, because each is",
		strut.StAt(st, r8, strut.SrPositive()), lu.LuLimit())
	check("clamped into the limit first",
		strut.StAt(st, r8, strut.SrNegative()), -lu.LuLimit())
	check("so the value is exactly zero, not a wrapped number",
		strut.StValue(st, r8), 0)
	check("st-collapse clamps too",
		strut.StCollapse(lu.LuLimit()+1000, 0), lu.LuLimit())

	total := pass + fail
	fmt.Printf("  strut: %d of %d (%.1f%%)\n", pass, total,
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

func maxOf(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func minOf(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

// The §8.3.1 answer for a run of adjoining margins, computed over the whole
// set the way the specification words it: the maximum of the absolute values
// of the negative ones deducted from the maximum of the positive ones.
func nary(ms ...int32) int32 {
	p, n := int32(0), int32(0)
	for _, m := range ms {
		p = maxOf(p, m)
		n = minOf(n, m)
	}
	return p + n
}
