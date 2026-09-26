// Whose writing mode reads a physical value, and which values are not.
//
// css-writing-modes-4 §6.2 and §7.5. What is under test is the pair of
// distinctions the specification draws and an implementation flattens: a
// flow-relative VALUE resolves from the direction alone, because §7.5 has
// already made the physical values it resolves to line-relative -- and the two
// lists of properties whose `left` and `right` are line-relative differ only in
// WHOSE writing mode calculates them.
package main

import (
	"fmt"
	"os"

	"nome/logical"
	"nome/propname"
	"nome/wm"
)

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}

	// THE ROW COMES FROM `nome.propname` AND NOT FROM A NUMBER HERE, which
	// makes every case below a cross-check as well: `logicaltable`'s rows and
	// `props`'s rows are two generators reading one property list, and a case
	// that looked a row up in only one of them would not notice them drifting.
	row := func(name string) int32 {
		b := []byte(name)
		return propname.PropertyRow(b, 0, int32(len(b)))
	}
	term := func(prop int32, value string) int32 {
		b := []byte(value)
		return logical.LvValueTerm(prop, b, 0, int32(len(b)))
	}

	ltr, rtl := wm.WmLtr(), wm.WmRtl()

	// ------------------------------------------------ §6.2: an inline side
	//
	// `inline-start: The side from which text of the inline base direction
	// would start. For boxes with a used direction value of ltr, this means
	// the LINE-LEFT side. For boxes with a used direction value of rtl, this
	// means the line-right side.`
	ok(wm.WmLineOf(wm.LgInlineStart(), ltr) == wm.LgLineLeft(),
		"inline-start in ltr is not line-left")
	ok(wm.WmLineOf(wm.LgInlineStart(), rtl) == wm.LgLineRight(),
		"inline-start in rtl is not line-right")
	ok(wm.WmLineOf(wm.LgInlineEnd(), ltr) == wm.LgLineRight(),
		"inline-end in ltr is not line-right")
	ok(wm.WmLineOf(wm.LgInlineEnd(), rtl) == wm.LgLineLeft(),
		"inline-end in rtl is not line-left")
	// AND NO WRITING MODE ENTERS, which is the finding: the answer is the
	// same in every one of the five modes because the question does not take
	// one. §7.5's own words for why: these features `primarily reference the
	// left or right sides of the line box ... and therefore have no top or
	// bottom equivalent`.
	ok(wm.WmLineOf(wm.LgBlockStart(), ltr) == -1,
		"block-start has a line-relative equivalent")
	ok(wm.WmLineOf(wm.LgBlockEnd(), rtl) == -1,
		"block-end has a line-relative equivalent")
	ok(wm.WmLineOf(wm.LgBlockSize(), ltr) == -1,
		"a size has a line-relative equivalent")
	ok(wm.WmLineOf(-1, ltr) == -1, "a term that is not one has an equivalent")

	// AND THE LINE SIDES ARE PHYSICAL ONLY WITH A MODE, which is where 6.4's
	// table comes in -- one step later than a reader expects.
	ok(wm.WmPhysical(wm.LgLineLeft(), wm.WmHorizontalTb(), ltr) == wm.PxLeft(),
		"line-left in horizontal-tb is not the left side")
	ok(wm.WmPhysical(wm.LgLineLeft(), wm.WmVerticalRl(), ltr) == wm.PxTop(),
		"line-left in vertical-rl is not the top side")
	ok(wm.WmPhysical(wm.LgInlineStart(), wm.WmVerticalRl(), ltr) == wm.PxTop(),
		"inline-start in vertical-rl ltr is not the top side")

	// --------------------------------------- the two flow-relative values
	//
	// `float` and `clear`, from the vendored syntaxes, and nothing else.
	for _, p := range []string{"float", "clear"} {
		ok(term(row(p), "inline-start") == wm.LgInlineStart(),
			p+": inline-start is not the inline-start side")
		ok(term(row(p), "inline-end") == wm.LgInlineEnd(),
			p+": inline-end is not the inline-end side")
		// ASCII CASE-INSENSITIVELY, like every keyword comparison here.
		ok(term(row(p), "INLINE-START") == wm.LgInlineStart(),
			p+": an upper-case value does not match")
		// AND A PHYSICAL VALUE IS NOT A FLOW-RELATIVE ONE.
		ok(term(row(p), "left") == -1, p+": `left` is flow-relative")
		ok(term(row(p), "none") == -1, p+": `none` is flow-relative")
		ok(term(row(p), "block-start") == -1,
			p+": `block-start` is one of its values")
	}
	// AND THE KEYWORD IS NOT FLOW-RELATIVE EVERYWHERE, which is why the
	// property's row is a parameter: `caret-shape: block` is a shape and
	// `text-anchor: start` is a line-relative alignment, and mdn's syntax
	// records neither as an axis.
	ok(term(row("caret-shape"), "block") == -1,
		"`caret-shape: block` is an axis")
	ok(term(row("resize"), "block") == -1,
		"`resize: block` came out of the derivation")
	ok(term(row("text-align"), "start") == -1,
		"`text-align: start` came out of the derivation")
	ok(term(row("margin-inline-start"), "inline-start") == -1,
		"a logical PROPERTY takes a flow-relative value")
	// AND THE PROPERTY IS MATCHED AND NOT COMPARED. `caption-side` DOES take
	// flow-relative values in css-logical-1 and does not in the vendored
	// syntaxes, and its row is lower than `clear`'s -- so a scan that tested
	// the row loosely would answer this one out of `clear`'s row.
	ok(term(row("caption-side"), "inline-start") == -1,
		"caption-side takes a flow-relative value in the vendored data")
	// AND A PREFIX IS NOT THE VALUE, which is the other half of the same scan:
	// `inline` is six bytes of `inline-start` and is a value of other
	// properties entirely.
	ok(term(row("float"), "inline") == -1, "`inline` matched `inline-start`")
	ok(term(row("float"), "inline-start-ish") == -1,
		"a longer value matched `inline-start`")

	// -------------------------------------------- the flow-relative corners
	//
	// `border-start-start-radius` is the corner between the block-start and
	// inline-start sides, and which physical corner that is takes 6.4's table
	// twice. THE TWO COMPONENTS CAN SWAP PLACES: in `horizontal-tb` the block
	// side is the vertical half of the physical name and the inline side the
	// horizontal one, and in a vertical writing mode they trade -- which is
	// what these rows are here to show.
	physical := func(name string, mode, dir int32) string {
		b := []byte(name)
		r := logical.LgFind(b, 0, int32(len(b)))
		if r < 0 {
			return "(not in the table)"
		}
		off := logical.LgPhysicalName(r, mode, dir)
		n := logical.LgPhysicalLen(r, mode, dir)
		out := make([]byte, 0, n)
		for i := int32(0); i < n; i++ {
			out = append(out, byte(logical.LgNameByte(off+i)))
		}
		return string(out)
	}
	htb, vrl, vlr := wm.WmHorizontalTb(), wm.WmVerticalRl(), wm.WmVerticalLr()
	// Horizontal, left to right: block-start is the top and inline-start the
	// left, so the name reads in the same order as the property's.
	ok(physical("border-start-start-radius", htb, ltr) == "border-top-left-radius",
		"start-start in horizontal-tb ltr is not top-left")
	ok(physical("border-start-end-radius", htb, ltr) == "border-top-right-radius",
		"start-end in horizontal-tb ltr is not top-right")
	ok(physical("border-end-start-radius", htb, ltr) == "border-bottom-left-radius",
		"end-start in horizontal-tb ltr is not bottom-left")
	ok(physical("border-end-end-radius", htb, ltr) == "border-bottom-right-radius",
		"end-end in horizontal-tb ltr is not bottom-right")
	// RTL swaps the inline half alone.
	ok(physical("border-start-start-radius", htb, rtl) == "border-top-right-radius",
		"start-start in horizontal-tb rtl is not top-right")
	ok(physical("border-end-start-radius", htb, rtl) == "border-bottom-right-radius",
		"end-start in horizontal-tb rtl is not bottom-right")
	// AND A VERTICAL MODE SWAPS THE COMPONENTS' ROLES: in vertical-rl the
	// block-start side is the RIGHT and the inline-start side the TOP, so the
	// block component supplies the horizontal half of the physical name.
	ok(physical("border-start-start-radius", vrl, ltr) == "border-top-right-radius",
		"start-start in vertical-rl ltr is not top-right")
	ok(physical("border-start-end-radius", vrl, ltr) == "border-bottom-right-radius",
		"start-end in vertical-rl ltr is not bottom-right")
	ok(physical("border-end-start-radius", vrl, ltr) == "border-top-left-radius",
		"end-start in vertical-rl ltr is not top-left")
	ok(physical("border-end-end-radius", vrl, ltr) == "border-bottom-left-radius",
		"end-end in vertical-rl ltr is not bottom-left")
	// vertical-lr puts the block-start side on the left instead.
	ok(physical("border-start-start-radius", vlr, ltr) == "border-top-left-radius",
		"start-start in vertical-lr ltr is not top-left")
	ok(physical("border-start-end-radius", vlr, ltr) == "border-bottom-left-radius",
		"start-end in vertical-lr ltr is not bottom-left")
	// And the corner shapes are the same eight answers in another family.
	ok(physical("corner-start-start-shape", htb, ltr) == "corner-top-left-shape",
		"the corner-shape family does not map like the radius one")
	ok(physical("corner-start-start-shape", vrl, ltr) == "corner-top-right-shape",
		"the corner-shape family does not swap in vertical-rl")
	ok(physical("corner-end-end-shape", vrl, rtl) == "corner-top-left-shape",
		"vertical-rl rtl does not swap both halves")
	// AND A CORNER IS A THIRD KIND, which the reader must branch on: a side
	// mapping has four candidates indexed by physical side and an axis two,
	// and neither indexing gives a corner.
	r := logical.LgFind([]byte("border-start-start-radius"), 0, 25)
	ok(logical.LgField(r, logical.LfKind()) == logical.LgKindCorner(),
		"a corner is not a corner kind")
	s := logical.LgFind([]byte("margin-block-start"), 0, 18)
	ok(logical.LgField(s, logical.LfKind()) == logical.LgKindSide(),
		"a side stopped being a side")

	// ---------------------------------------------------- §7.5's two lists
	//
	// `The line-right and line-left directions are calculated with respect to
	// the writing mode of the box and used to interpret the left and right
	// values of the following properties: the text-align property`
	ok(logical.LvRefKind(row("text-align")) == logical.LvRefLine(),
		"text-align's left and right are not line-relative")
	ok(logical.LvRefWhose(row("text-align")) == logical.LvOfBox(),
		"text-align is not read against the box's own writing mode")
	// `... with respect to the writing mode of THE CONTAINING BLOCK OF THE BOX
	// ... the float property, the clear property, the caption-side property`
	for _, p := range []string{"float", "clear", "caption-side"} {
		ok(logical.LvRefKind(row(p)) == logical.LvRefLine(),
			p+"'s left and right are not line-relative")
		ok(logical.LvRefWhose(row(p)) == logical.LvOfContaining(),
			p+" is not read against the containing block's writing mode")
	}
	// AND THE OTHER AXIS: `the over and under directions ... used to define
	// the interpretation of the "top" (over) and "bottom" (under) sides of the
	// line box` for `vertical-align` and `text-decoration`.
	for _, p := range []string{"vertical-align", "text-decoration"} {
		ok(logical.LvRefKind(row(p)) == logical.LvRefOver(),
			p+" does not substitute over and under")
		ok(logical.LvRefWhose(row(p)) == logical.LvOfBox(),
			p+" is not read against the box's own writing mode")
	}
	// §7.6, PURELY PHYSICAL MAPPINGS: a property §7.5 does not name keeps its
	// values physical, and -1 is how this says so rather than defaulting to
	// one of the two answers.
	ok(logical.LvRefKind(row("margin-top")) == -1,
		"margin-top's values are line-relative")
	ok(logical.LvRefWhose(row("margin-top")) == -1,
		"margin-top is read against somebody's writing mode")
	ok(logical.LvRefKind(row("background-position")) == -1,
		"background-position's values are line-relative")
	ok(logical.LvRefKind(-1) == -1, "a row that is not one is named by §7.5")

	total := pass + fail
	fmt.Printf("  logical: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
