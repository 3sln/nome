// Does nome allow a break where css-break-3 §4.4 says, and force one where
// §4.3 says?
//
// THE MODULE HAS NO STATE AND NO ARENA: every answer is a function of its
// arguments, and there are twelve values, three fragmentainer kinds and three
// relaxation levels. So the gate is EXHAUSTIVE over the whole space rather
// than a corpus of examples -- 12 x 12 x 12 x 3 x 3 for class A alone -- and
// the rules are written out a second time here, straight from the
// specification's own sentences, which are quoted beside each one.
//
// An exhaustive gate over a second implementation is the strongest thing
// available when there is no oracle, and it is only available because the
// answer space is small. It is not available for line breaking, where the
// input is every string.
package main

import (
	"fmt"
	"os"

	"nome/breaks"
)

const (
	auto = iota
	avoid
	avoidPage
	page
	left
	right
	recto
	verso
	avoidColumn
	column
	avoidRegion
	region
)

const (
	typePage = iota
	typeColumn
	typeRegion
)

// forces: "a forced break occurs at a class A break point if ... there is at
// least one with a forced break value". A page break is also a column break,
// because leaving the page leaves the column that was on it.
func forces(v, kind int32) bool {
	switch kind {
	case typePage:
		return v == page || v == left || v == right || v == recto || v == verso
	case typeColumn:
		return v == column || v == page || v == left || v == right ||
			v == recto || v == verso
	}
	return v == region
}

// avoids: plain `avoid` forbids every kind; the qualified ones forbid theirs.
func avoids(v, kind int32) bool {
	if v == avoid {
		return true
	}
	switch kind {
	case typePage:
		return v == avoidPage
	case typeColumn:
		return v == avoidColumn
	}
	return v == avoidRegion
}

func classA(before, after, inside, kind, relaxed int32) int32 {
	if forces(before, kind) || forces(after, kind) {
		return 2
	}
	if relaxed >= 2 {
		return 1
	}
	if avoids(before, kind) || avoids(after, kind) || avoids(inside, kind) {
		return 0
	}
	return 1
}

func classB(before, after, orphans, widows, inside, kind, relaxed int32) int32 {
	if relaxed >= 2 {
		return 1
	}
	if avoids(inside, kind) {
		return 0
	}
	if relaxed >= 1 {
		return 1
	}
	if before < orphans || after < widows {
		return 0
	}
	return 1
}

func classC(inside, kind, relaxed int32) int32 {
	if relaxed >= 2 {
		return 1
	}
	if avoids(inside, kind) {
		return 0
	}
	return 1
}

func combine(earlier, later int32) int32 {
	side := int32(0)
	if earlier >= left && earlier <= verso {
		side = earlier
	}
	if later >= left && later <= verso {
		side = later
	}
	if side != 0 {
		return side
	}
	for _, v := range []int32{page, column, region} {
		if earlier == v || later == v {
			return v
		}
	}
	return auto
}

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	names := []string{"auto", "avoid", "avoid-page", "page", "left", "right",
		"recto", "verso", "avoid-column", "column", "avoid-region", "region"}
	kinds := []string{"page", "column", "region"}

	// class A, exhaustively
	for b := int32(0); b < 12; b++ {
		for a := int32(0); a < 12; a++ {
			for in := int32(0); in < 12; in++ {
				for k := int32(0); k < 3; k++ {
					for r := int32(0); r < 3; r++ {
						got := breaks.BkClassA(b, a, in, k, r)
						want := classA(b, a, in, k, r)
						if got != want {
							note(fmt.Sprintf("class A %s/%s inside %s in a "+
								"%s at relaxation %d: %d, expected %d",
								names[b], names[a], names[in], kinds[k], r,
								got, want))
							continue
						}
						pass++
					}
				}
			}
		}
	}

	// class B, exhaustively over the avoid values and a range of line counts
	for before := int32(0); before <= 4; before++ {
		for after := int32(0); after <= 4; after++ {
			for orphans := int32(1); orphans <= 3; orphans++ {
				for widows := int32(1); widows <= 3; widows++ {
					for in := int32(0); in < 12; in++ {
						for k := int32(0); k < 3; k++ {
							for r := int32(0); r < 3; r++ {
								got := breaks.BkClassB(before, after, orphans,
									widows, in, k, r)
								want := classB(before, after, orphans, widows,
									in, k, r)
								if got != want {
									note(fmt.Sprintf("class B %d/%d orphans "+
										"%d widows %d inside %s in a %s at "+
										"relaxation %d: %d, expected %d",
										before, after, orphans, widows,
										names[in], kinds[k], r, got, want))
									continue
								}
								pass++
							}
						}
					}
				}
			}
		}
	}

	// class C, and the two predicates under everything
	for in := int32(0); in < 12; in++ {
		for k := int32(0); k < 3; k++ {
			for r := int32(0); r < 3; r++ {
				if got, want := breaks.BkClassC(in, k, r), classC(in, k, r); got != want {
					note(fmt.Sprintf("class C inside %s in a %s at relaxation "+
						"%d: %d, expected %d", names[in], kinds[k], r, got, want))
					continue
				}
				pass++
			}
			f, af := int32(0), int32(0)
			if forces(in, k) {
				f = 1
			}
			if avoids(in, k) {
				af = 1
			}
			if got := breaks.BkForces(in, k); got != f {
				note(fmt.Sprintf("%s forces a %s break: %d, expected %d",
					names[in], kinds[k], got, f))
				continue
			}
			if got := breaks.BkAvoids(in, k); got != af {
				note(fmt.Sprintf("%s avoids a %s break: %d, expected %d",
					names[in], kinds[k], got, af))
				continue
			}
			pass += 2
		}
	}

	// the combination of two forced values
	for e := int32(0); e < 12; e++ {
		for l := int32(0); l < 12; l++ {
			if got, want := breaks.BkCombine(e, l), combine(e, l); got != want {
				note(fmt.Sprintf("%s then %s combines to %s, expected %s",
					names[e], names[l], names[got], names[want]))
				continue
			}
			pass++
		}
	}

	// AND THE INVARIANTS, which are about the rules rather than the values:
	// a forced break is never refused, relaxing never takes a break point
	// away, and monolithic content has none at any level.
	for b := int32(0); b < 12; b++ {
		for a := int32(0); a < 12; a++ {
			for in := int32(0); in < 12; in++ {
				for k := int32(0); k < 3; k++ {
					if forces(b, k) || forces(a, k) {
						if breaks.BkClassA(b, a, in, k, 0) != 2 {
							note(fmt.Sprintf("a forced %s break between %s "+
								"and %s inside %s was refused", kinds[k],
								names[b], names[a], names[in]))
							continue
						}
						pass++
					}
					looser := true
					for r := int32(1); r < 3; r++ {
						if breaks.BkClassA(b, a, in, k, r) <
							breaks.BkClassA(b, a, in, k, r-1) {
							note(fmt.Sprintf("relaxing to %d took away the "+
								"break between %s and %s inside %s", r,
								names[b], names[a], names[in]))
							looser = false
							break
						}
					}
					if !looser {
						continue
					}
					pass++
					if breaks.BkMonolithic(breaks.BkClassA(b, a, in, k, 2), 1) !=
						0 {
						note(fmt.Sprintf("monolithic content allowed a break "+
							"between %s and %s", names[b], names[a]))
						continue
					}
					pass++
				}
			}
		}
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  breaks: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
