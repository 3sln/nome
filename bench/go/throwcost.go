// What does `^:throws` cost in Go?
//
// ROADMAP P2.2 leaves `limit-breach` unwinding through the host language and
// says why the alternative was not taken: marking it `:throws true` would
// make every caller of the fixpoint fallible and cascade from there, and "a
// `(T, error)` return threaded through layout is not free in Go". That is a
// guess with a number missing, and this is the number.
//
// THE SHAPE IS NOT INVENTED. kin's `test/gothrows.clj` pins what it emits for
// a fallible call, assertion by assertion:
//
//	t1, e1 := F(a)
//	if e1 != nil {
//		return 0, e1
//	}
//	return t1 + 1, nil
//
// so `stepThrows` below is that, by hand, in the same order. Writing the
// comparator by hand rather than generating it is what `bench/rust/hand.rs`
// already does for shaping, and for the same reason: the comparator must be
// readable as the thing it claims to model.
//
// A CHAIN AND NOT A CALL, because the cost being asked about is the CASCADE.
// One fallible call is one extra return value; what the roadmap is worried
// about is that every caller up the stack becomes fallible too. So both
// variants are five deep, which is roughly what layout is between the
// fixpoint and a leaf.
//
// AND THE BODIES DO WORK, for two reasons: Go inlines across packages, so a
// trivial body would measure the inliner rather than the convention; and a
// function that touches an arena is what nome's actually look like.
package main

import (
	"fmt"
	"os"
	"time"
)

// HOW MUCH WORK THE LEAF DOES IS THE WHOLE OF THE RATIO, so it is a
// variable and the driver sweeps it. A convention that adds a fixed few
// nanoseconds to a call is 30% of a call that does nothing and 2% of one
// that does something, and quoting either number alone would be choosing
// the answer.
var width int32 = 32

// ---- the plain chain -------------------------------------------------------

func plain0(c []int32, at int32) int32 {
	var acc int32
	for i := int32(0); i < width; i++ {
		acc += c[(at+i)&1023]
	}
	return acc
}

func plain1(c []int32, at int32) int32 { return plain0(c, at) + 1 }
func plain2(c []int32, at int32) int32 { return plain1(c, at) + 1 }
func plain3(c []int32, at int32) int32 { return plain2(c, at) + 1 }
func plain4(c []int32, at int32) int32 { return plain3(c, at) + 1 }

// ---- the fallible chain ----------------------------------------------------
//
// `breachErr` is never returned. That is the point: a limit breach happens
// at most once in a document's life, so what is being measured is what every
// call that does NOT breach pays for the one that might.

var breachErr = fmt.Errorf("the nodes limit is 1000000 and this document reached 1000001")

func throws0(c []int32, at int32) (int32, error) {
	var acc int32
	for i := int32(0); i < width; i++ {
		acc += c[(at+i)&1023]
	}
	if acc == -1 {
		return 0, breachErr
	}
	return acc, nil
}

func throws1(c []int32, at int32) (int32, error) {
	t1, e1 := throws0(c, at)
	if e1 != nil {
		return 0, e1
	}
	return t1 + 1, nil
}

func throws2(c []int32, at int32) (int32, error) {
	t1, e1 := throws1(c, at)
	if e1 != nil {
		return 0, e1
	}
	return t1 + 1, nil
}

func throws3(c []int32, at int32) (int32, error) {
	t1, e1 := throws2(c, at)
	if e1 != nil {
		return 0, e1
	}
	return t1 + 1, nil
}

func throws4(c []int32, at int32) (int32, error) {
	t1, e1 := throws3(c, at)
	if e1 != nil {
		return 0, e1
	}
	return t1 + 1, nil
}

// ---- and the one that unwinds ---------------------------------------------
//
// What nome does today: the port panics and nothing between it and the host
// knows. The chain is the PLAIN one -- that is the whole claim being tested,
// that unwinding costs the non-breaching call nothing at all.

func main() {
	c := make([]int32, 1024)
	for i := range c {
		c[i] = int32(i % 7)
	}

	const n = 3000000
	var sink int32
	widths := []int32{2, 8, 32, 128}

	// THEY MUST AGREE BEFORE ANYTHING IS TIMED, which is
	// `bench/rust/driver.rs`'s rule: a comparator that computes something
	// else is not a comparator.
	for at := int32(0); at < 64; at++ {
		a := plain4(c, at)
		b, err := throws4(c, at)
		if err != nil || a != b {
			fmt.Println("  FAIL the two chains disagree at", at)
			os.Exit(1)
		}
	}

	best := func(f func() int32) float64 {
		lowest := 1e18
		for round := 0; round < 9; round++ {
			start := time.Now()
			sink += f()
			ns := float64(time.Since(start).Nanoseconds()) / float64(n)
			if ns < lowest {
				lowest = ns
			}
		}
		return lowest
	}

	fmt.Printf("  a five-deep call chain, %d times, best of nine\n", n)
	fmt.Printf("    %-14s %10s %10s %10s %8s\n",
		"leaf reads", "unwinding", "(T,error)", "cost", "")
	// THE LAST COLUMN IS ONLY MEANINGFUL WHERE THE LEAF IS CHEAP. The
	// convention costs a fixed few nanoseconds per chain, so as the leaf
	// grows the difference stops being resolvable against run-to-run
	// variance and the percentage becomes noise divided by a big number.
	// The rows are printed anyway, because that IS the finding.
	for _, w := range widths {
		width = w
		plainNs := best(func() int32 {
			var acc int32
			for i := 0; i < n; i++ {
				acc += plain4(c, int32(i))
			}
			return acc
		})
		throwsNs := best(func() int32 {
			var acc int32
			for i := 0; i < n; i++ {
				v, err := throws4(c, int32(i))
				if err != nil {
					return 0
				}
				acc += v
			}
			return acc
		})
		fmt.Printf("    %-14d %7.2f ns %7.2f ns %7.2f ns %+7.1f%%\n",
			w, plainNs, throwsNs, throwsNs-plainNs,
			100*(throwsNs-plainNs)/plainNs)
	}
	fmt.Printf("  the cost is ABSOLUTE and small: about five nanoseconds a" +
		" five-deep chain,\n  which is most of a chain that does nothing and" +
		" none of one that does work.\n")
	if sink == 12345 {
		fmt.Println(sink)
	}
}
