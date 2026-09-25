// The conformance profiles: what a claim of PDF/A or PDF/UA costs.
//
// ISO 19005-1, -2 and -3 (PDF/A-1, -2, -3) and ISO 14289-1 (PDF/UA-1). All
// four are sold, so there is no text to vendor and no corpus to validate
// against: veraPDF is the reference validator and its rule set carries no
// licence, so it is neither quoted nor fetched here.
//
// A TABLE TESTED AGAINST ITSELF IS ONE READING WRITTEN TWICE, so this gate
// does not restate the rows. It asserts the ALGEBRA, which is where a wrong
// table shows:
//
//   - THE PARTS ARE A CHAIN. Anything Part 1 permits, Part 2 permits, and
//     anything Part 2 permits, Part 3 permits -- because each part is bounded
//     by a later PDF and Part 3 is Part 2 with one restriction lifted.
//   - THE LEVELS ARE A CHAIN THE OTHER WAY. Everything `b` requires, `u`
//     requires; everything `u` requires, `a` requires.
//   - A LEVEL FORBIDS NOTHING, and neither does PDF/UA: both are obligations
//     about text and tagging. So what is allowed depends on the part alone,
//     which is asserted rather than assumed.
//   - COMBINING IS A LATTICE MEET ON CAPABILITY AND A JOIN ON OBLIGATION:
//     idempotent, commutative, associative, with `no claim` as the identity,
//     and it never grants a permission or drops an obligation either half had.
//   - AND NOTHING IS BOTH REQUIRED AND FORBIDDEN, which is the one way a
//     table of this shape can be internally impossible.
//
// The rows themselves are asserted only where they are the point of a part
// existing -- transparency and JPXDecode across the Part 1/Part 2 boundary,
// and the embedded file across Part 2/Part 3.
package main

import (
	"fmt"
	"os"

	"nome/conform"
	"nome/port"
)

var (
	pass, fail int
	shown      []string
	verbose    bool
)

func ok(good bool, what string) {
	if good {
		pass++
		return
	}
	fail++
	if verbose && len(shown) < 40 {
		shown = append(shown, "    "+what)
	}
}

func name(claim int32) string {
	part := map[int32]string{0: "none", 1: "A-1", 2: "A-2", 3: "A-3"}
	level := map[int32]string{0: "b", 1: "u", 2: "a"}
	s := part[conform.CnPart(claim)] + level[conform.CnLevel(claim)]
	if conform.CnUa(claim) == 1 {
		s += "+UA"
	}
	return s
}

func tape(vs []int32) *port.Cells {
	c := port.NewCells()
	for _, v := range vs {
		port.CellsPush(c, v)
	}
	return c
}

func main() {
	verbose = len(os.Args) > 3 && os.Args[3] == "-v"

	claims := []int32{}
	seen := map[int32]bool{}
	for part := int32(0); part <= 3; part++ {
		for level := int32(0); level <= 2; level++ {
			for ua := int32(0); ua <= 1; ua++ {
				c := conform.CnClaim(part, level, ua)
				// A LEVEL WITHOUT A PART IS NOT A LEVEL, and is dropped
				// rather than carried: there is no such document as `level
				// a`, and a claim that kept one answered questions about
				// tagging that nothing had asked.
				if part == conform.CnNoPart() {
					ok(conform.CnLevel(c) == conform.CnLevelB(),
						fmt.Sprintf("a partless claim kept level %d",
							conform.CnLevel(c)))
				}
				if seen[c] {
					continue
				}
				seen[c] = true
				claims = append(claims, c)
			}
		}
	}

	// --------------------------------------------------- the packing
	for _, c := range claims {
		part, level, ua := conform.CnPart(c), conform.CnLevel(c),
			conform.CnUa(c)
		ok(conform.CnClaim(part, level, ua) == c,
			fmt.Sprintf("%s does not survive a round trip", name(c)))
	}
	ok(conform.CnPart(conform.CnNothing()) == conform.CnNoPart() &&
		conform.CnUa(conform.CnNothing()) == 0,
		"a claim of nothing claims something")

	// ------------------------------------------------- the parts are a chain
	//
	// Each part is bounded by a later version of PDF, and Part 3 is Part 2
	// with the embedded-file restriction lifted, so capability only grows.
	for f := int32(0); f < conform.CnFeatures(); f++ {
		for level := int32(0); level <= 2; level++ {
			for ua := int32(0); ua <= 1; ua++ {
				for part := int32(1); part < 3; part++ {
					lo := conform.CnAllows(conform.CnClaim(part, level, ua), f)
					hi := conform.CnAllows(conform.CnClaim(part+1, level, ua),
						f)
					ok(lo <= hi,
						fmt.Sprintf("feature %d: Part %d allows it and Part"+
							" %d does not", f, part, part+1))
				}
				// AND NO CLAIM ALLOWS MORE THAN NO CLAIM AT ALL.
				for part := int32(1); part <= 3; part++ {
					ok(conform.CnAllows(conform.CnClaim(part, level, ua),
						f) <= conform.CnAllows(conform.CnNothing(), f),
						fmt.Sprintf("feature %d: Part %d allows what an"+
							" unclaimed file may not", f, part))
				}
			}
		}
		ok(conform.CnAllows(conform.CnNothing(), f) == 1,
			fmt.Sprintf("feature %d is forbidden with no profile claimed", f))
		// The table is one number per feature and the predicate agrees with
		// it in both directions.
		least := conform.CnLeastPart(f)
		for part := int32(1); part <= 3; part++ {
			want := int32(0)
			if least >= 1 && part >= least {
				want = 1
			}
			ok(conform.CnAllows(conform.CnClaim(part, 0, 0), f) == want,
				fmt.Sprintf("feature %d: Part %d answers %d and the least"+
					" part is %d", f, part,
					conform.CnAllows(conform.CnClaim(part, 0, 0), f), least))
		}
	}

	// ------------------------------------ a level forbids nothing, nor does UA
	for f := int32(0); f < conform.CnFeatures(); f++ {
		for part := int32(0); part <= 3; part++ {
			base := conform.CnAllows(conform.CnClaim(part, 0, 0), f)
			for level := int32(0); level <= 2; level++ {
				for ua := int32(0); ua <= 1; ua++ {
					ok(conform.CnAllows(conform.CnClaim(part, level, ua),
						f) == base,
						fmt.Sprintf("feature %d: %s answers differently from"+
							" its own part", f,
							name(conform.CnClaim(part, level, ua))))
				}
			}
		}
	}

	// ---------------------------------------- the levels are a chain the
	//                                          other way, and so is PDF/UA
	for r := int32(0); r < conform.CnRequirements(); r++ {
		for part := int32(0); part <= 3; part++ {
			for ua := int32(0); ua <= 1; ua++ {
				for level := int32(0); level < 2; level++ {
					lo := conform.CnRequires(conform.CnClaim(part, level, ua),
						r)
					hi := conform.CnRequires(
						conform.CnClaim(part, level+1, ua), r)
					ok(lo <= hi,
						fmt.Sprintf("requirement %d: level %d requires it and"+
							" level %d does not", r, level, level+1))
				}
				// Adding PDF/UA only ever adds.
				ok(conform.CnRequires(conform.CnClaim(part, 0, 0), r) <=
					conform.CnRequires(conform.CnClaim(part, 0, 1), r),
					fmt.Sprintf("requirement %d: PDF/UA dropped it", r))
			}
		}
		// AND AN UNCLAIMED FILE OWES NOTHING.
		ok(conform.CnRequires(conform.CnNothing(), r) == 0,
			fmt.Sprintf("requirement %d is owed with no profile claimed", r))
		// Something requires it, or it is a row nobody reads.
		any := false
		for _, c := range claims {
			if conform.CnRequires(c, r) == 1 {
				any = true
			}
		}
		ok(any, fmt.Sprintf("requirement %d is required by no claim", r))
	}
	// Likewise every feature is forbidden by something, or the row says
	// nothing.
	for f := int32(0); f < conform.CnFeatures(); f++ {
		any := false
		for _, c := range claims {
			if conform.CnAllows(c, f) == 0 {
				any = true
			}
		}
		ok(any, fmt.Sprintf("feature %d is forbidden by no claim", f))
	}

	// ----------------------------------------- nothing is impossible to meet
	//
	// The one way a table of this shape can contradict itself: an obligation
	// about a feature the same claim forbids outright.
	for _, c := range claims {
		for r := int32(0); r < conform.CnRequirements(); r++ {
			ok(conform.CnVacuous(c, r) == 0 || conform.CnRequires(c, r) == 0,
				fmt.Sprintf("%s owes %d and has nothing to owe it about",
					name(c), r))
		}
		if conform.CnRequires(c, conform.CnReqPdfaEmbeddedFiles()) == 1 {
			ok(conform.CnAllows(c, conform.CnPdfaEmbeddedFile()) == 1 ||
				conform.CnAllows(c, conform.CnEmbeddedFile()) == 1,
				fmt.Sprintf("%s requires embedded files to be PDF/A and"+
					" forbids embedded files", name(c)))
		}
	}

	// --------------------------------------------------- combining claims
	for _, a := range claims {
		for _, b := range claims {
			m := conform.CnCombine(a, b)
			// Commutative, and a meet on capability: what the pair allows is
			// what both allow.
			ok(m == conform.CnCombine(b, a),
				fmt.Sprintf("%s and %s combine differently either way",
					name(a), name(b)))
			for f := int32(0); f < conform.CnFeatures(); f++ {
				want := int32(0)
				if conform.CnAllows(a, f) == 1 && conform.CnAllows(b, f) == 1 {
					want = 1
				}
				ok(conform.CnAllows(m, f) == want,
					fmt.Sprintf("%s + %s allows feature %d as %d, not %d",
						name(a), name(b), f, conform.CnAllows(m, f), want))
			}
			// And a join on obligation: what the pair requires is what
			// either requires -- EXCEPT WHERE THE PAIR HAS MADE IT VACUOUS.
			// Part 2 requires an embedded file to be PDF/A and Part 1 forbids
			// embedded files, so the pair owes nothing on that row: there is
			// nothing left to constrain, and reporting it unmet would be a
			// false error.
			for r := int32(0); r < conform.CnRequirements(); r++ {
				want := int32(0)
				if conform.CnRequires(a, r) == 1 ||
					conform.CnRequires(b, r) == 1 {
					want = 1
				}
				if conform.CnVacuous(m, r) == 1 {
					want = 0
				}
				ok(conform.CnRequires(m, r) == want,
					fmt.Sprintf("%s + %s requires %d as %d, not %d", name(a),
						name(b), r, conform.CnRequires(m, r), want))
			}
			// Idempotent, and a claim of nothing is the identity.
			ok(conform.CnCombine(a, a) == a,
				fmt.Sprintf("%s combined with itself is %s", name(a),
					name(conform.CnCombine(a, a))))
			ok(conform.CnCombine(a, conform.CnNothing()) == a,
				fmt.Sprintf("%s plus no claim is %s", name(a),
					name(conform.CnCombine(a, conform.CnNothing()))))
		}
	}
	// Associative, over a sample rather than the cube of claims.
	for _, a := range claims {
		for _, b := range claims {
			c := claims[(int(a)*7+int(b)*3)%len(claims)]
			ok(conform.CnCombine(conform.CnCombine(a, b), c) ==
				conform.CnCombine(a, conform.CnCombine(b, c)),
				fmt.Sprintf("%s, %s and %s combine in an order", name(a),
					name(b), name(c)))
		}
	}

	// --------------------------------- the rows that are the point of a part
	//
	// Not the whole table, which would be a second reading of it, but the
	// boundaries each part exists to move.
	{
		a1 := conform.CnClaim(conform.CnPdfa1(), conform.CnLevelB(), 0)
		a2 := conform.CnClaim(conform.CnPdfa2(), conform.CnLevelB(), 0)
		a3 := conform.CnClaim(conform.CnPdfa3(), conform.CnLevelB(), 0)
		ok(conform.CnAllows(a1, conform.CnTransparency()) == 0 &&
			conform.CnAllows(a2, conform.CnTransparency()) == 1,
			"transparency does not arrive with Part 2")
		ok(conform.CnAllows(a1, conform.CnJpx()) == 0 &&
			conform.CnAllows(a2, conform.CnJpx()) == 1,
			"JPXDecode does not arrive with Part 2")
		ok(conform.CnAllows(a2, conform.CnEmbeddedFile()) == 0 &&
			conform.CnAllows(a3, conform.CnEmbeddedFile()) == 1,
			"an embedded file of any type does not arrive with Part 3")
		ok(conform.CnAllows(a2, conform.CnPdfaEmbeddedFile()) == 1,
			"Part 2 refuses an embedded PDF/A file")
		ok(conform.CnRequires(a2, conform.CnReqPdfaEmbeddedFiles()) == 1 &&
			conform.CnRequires(a3, conform.CnReqPdfaEmbeddedFiles()) == 0,
			"Part 3 does not lift Part 2's embedded-file restriction")
		// The four nobody allows, each for its own reason.
		for _, f := range []int32{conform.CnEncryption(), conform.CnLzw(),
			conform.CnExternalStream(), conform.CnJavascript(),
			conform.CnInterpolate()} {
			for _, c := range claims {
				if conform.CnPart(c) == conform.CnNoPart() {
					continue
				}
				ok(conform.CnAllows(c, f) == 0,
					fmt.Sprintf("%s allows feature %d", name(c), f))
			}
		}
		// The levels, by name.
		ub := conform.CnClaim(conform.CnPdfa2(), conform.CnLevelU(), 0)
		aa := conform.CnClaim(conform.CnPdfa2(), conform.CnLevelA(), 0)
		ok(conform.CnRequires(a2, conform.CnReqUnicode()) == 0,
			"level b requires Unicode")
		ok(conform.CnRequires(ub, conform.CnReqUnicode()) == 1,
			"level u does not require Unicode")
		ok(conform.CnRequires(ub, conform.CnReqStructure()) == 0,
			"level u requires a structure tree")
		ok(conform.CnRequires(aa, conform.CnReqStructure()) == 1 &&
			conform.CnRequires(aa, conform.CnReqLanguage()) == 1,
			"level a does not require a tagged document in a language")
		// PDF/UA's own three, which no PDF/A level makes.
		ua := conform.CnClaim(conform.CnNoPart(), conform.CnLevelB(), 1)
		for _, r := range []int32{conform.CnReqMarkedContent(),
			conform.CnReqAltText(), conform.CnReqTitleDisplayed()} {
			ok(conform.CnRequires(ua, r) == 1,
				fmt.Sprintf("PDF/UA does not require %d", r))
			ok(conform.CnRequires(aa, r) == 0,
				fmt.Sprintf("PDF/A-2a requires %d, which is PDF/UA's", r))
		}
		ok(conform.CnRequires(ua, conform.CnReqStructure()) == 1 &&
			conform.CnRequires(ua, conform.CnReqUnicode()) == 1 &&
			conform.CnRequires(ua, conform.CnReqLanguage()) == 1,
			"PDF/UA does not require a tagged document in a language")
		ok(conform.CnRequires(ua, conform.CnReqEmbeddedFonts()) == 0,
			"PDF/UA was given PDF/A's font rule")
		// The combination people actually ship.
		both := conform.CnCombine(aa, ua)
		ok(conform.CnPart(both) == conform.CnPdfa2() &&
			conform.CnLevel(both) == conform.CnLevelA() &&
			conform.CnUa(both) == 1,
			"PDF/A-2a and PDF/UA-1 do not combine into themselves")
		ok(conform.CnRequires(both, conform.CnReqAltText()) == 1 &&
			conform.CnRequires(both, conform.CnReqEmbeddedFonts()) == 1,
			"the pair lost one of its halves' obligations")
		// A FILE MAY CLAIM A NARROW PART AND A STRONG LEVEL, which is the
		// asymmetry in `cn-combine` and not a contradiction.
		mixed := conform.CnCombine(a1, conform.CnClaim(conform.CnPdfa3(),
			conform.CnLevelA(), 0))
		ok(conform.CnPart(mixed) == conform.CnPdfa1() &&
			conform.CnLevel(mixed) == conform.CnLevelA(),
			"A-1b and A-3a did not combine into the narrow part and the"+
				" strong level")
	}

	// ----------------------------------------- what a writer actually asks
	{
		all := []int32{}
		for f := int32(0); f < conform.CnFeatures(); f++ {
			all = append(all, f)
		}
		everything := tape(all)
		nothing := tape([]int32{})
		a1 := conform.CnClaim(conform.CnPdfa1(), conform.CnLevelB(), 0)
		a3 := conform.CnClaim(conform.CnPdfa3(), conform.CnLevelB(), 0)
		// The FIRST violation, in the features' own order, so an error can
		// name it.
		ok(conform.CnFirstViolation(a1, everything) == conform.CnEncryption(),
			fmt.Sprintf("the first violation is %d",
				conform.CnFirstViolation(a1, everything)))
		ok(conform.CnFirstViolation(conform.CnNothing(), everything) == -1,
			"an unclaimed file violates something")
		ok(conform.CnFirstViolation(a1, nothing) == -1,
			"an empty document violates something")
		// A document of only the features Part 3 allows violates Part 3 and
		// not Part 2 -- which is the pair of rows that makes Part 3 a part.
		fine := tape([]int32{conform.CnTransparency(), conform.CnJpx(),
			conform.CnOptionalContent(), conform.CnEmbeddedFile()})
		ok(conform.CnFirstViolation(a3, fine) == -1,
			"Part 3 refused a document of what Part 3 allows")
		ok(conform.CnFirstViolation(conform.CnClaim(conform.CnPdfa2(),
			conform.CnLevelB(), 0), fine) == conform.CnEmbeddedFile(),
			"Part 2 accepted an embedded file of any type")
		// AN OBLIGATION NOBODY REPORTED ON IS UNMET, which is the safe
		// direction.
		met := make([]int32, conform.CnRequirements())
		for i := range met {
			met[i] = 1
		}
		ok(conform.CnFirstMissing(a1, tape(met)) == -1,
			"a document that meets everything is missing something")
		ok(conform.CnFirstMissing(a1, tape([]int32{})) == conform.CnReqXmp(),
			fmt.Sprintf("a document that answered nothing is missing %d",
				conform.CnFirstMissing(a1, tape([]int32{}))))
		ok(conform.CnFirstMissing(conform.CnNothing(),
			tape([]int32{})) == -1,
			"an unclaimed file is missing an obligation")
		// And each obligation in turn, which is the only loop here that
		// touches every row: dropping exactly one is caught, and caught as
		// that one.
		for r := int32(0); r < conform.CnRequirements(); r++ {
			one := make([]int32, conform.CnRequirements())
			for i := range one {
				one[i] = 1
			}
			one[r] = 0
			for _, c := range claims {
				want := int32(-1)
				if conform.CnRequires(c, r) == 1 {
					want = r
				}
				ok(conform.CnFirstMissing(c, tape(one)) == want,
					fmt.Sprintf("%s without %d reports %d", name(c), r,
						conform.CnFirstMissing(c, tape(one))))
			}
		}
		ok(conform.CnConforms(a1, nothing, tape(met)) == 1,
			"a conforming document does not conform")
		ok(conform.CnConforms(a1, everything, tape(met)) == 0,
			"a document with everything in it conforms to Part 1")
		ok(conform.CnConforms(a1, nothing, tape([]int32{})) == 0,
			"a document with no obligations met conforms")
	}

	total := pass + fail
	fmt.Printf("  %d claims, %d features, %d obligations\n", len(claims),
		conform.CnFeatures(), conform.CnRequirements())
	fmt.Printf("  conform: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
