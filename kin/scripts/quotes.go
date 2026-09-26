// Which quotation mark goes where, and how deep are we?
//
// css-content-3 §2.4. The `quotes` property names a SYSTEM -- pairs, outermost
// first -- and the four `*-quote` values of `content` take a mark from it and
// move the depth. What is under test is the DEPTH ARITHMETIC and the three
// reasons a mark is not drawn, because those are the rules a renderer gets
// wrong: the section's own sentence counts an opener before itself and a closer
// including itself, a depth past the last pair repeats it, and a closer at
// depth zero is an error that draws nothing.
package main

import (
	"fmt"
	"os"

	"nome/port"
	"nome/quotes"
)

// system builds a `quotes` value: one four-cell row per pair, holding each
// string's offset and length. The strings themselves are the caller's text and
// the module never looks at one, so the offsets here are made up and only have
// to be distinguishable.
func system(pairs int) *port.Cells {
	c := port.NewCells()
	for i := 0; i < pairs; i++ {
		port.CellsPush(c, int32(10*i+1)) // opening offset
		port.CellsPush(c, 1)             // opening length
		port.CellsPush(c, int32(10*i+2)) // closing offset
		port.CellsPush(c, 1)             // closing length
	}
	return c
}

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

	open, close := quotes.QtOpen(), quotes.QtClose()
	noOpen, noClose := quotes.QtNoOpen(), quotes.QtNoClose()

	// ------------------------------------------------- the four values
	{
		ok(quotes.QtOpens(open) == 1 && quotes.QtOpens(noOpen) == 1,
			"an opener does not open")
		ok(quotes.QtOpens(close) == 0 && quotes.QtOpens(noClose) == 0,
			"a closer opens")
		ok(quotes.QtSilent(noOpen) == 1 && quotes.QtSilent(noClose) == 1,
			"a no- form draws something")
		ok(quotes.QtSilent(open) == 0 && quotes.QtSilent(close) == 0,
			"a quote draws nothing")
	}

	// ----------------------------------- a quote and its mate share a pair
	//
	// THE ASYMMETRY IS THE POINT: `open-quote` is counted before itself and
	// `close-quote` including itself, so both take the pair for depth 0.
	{
		two := system(2)
		ok(quotes.QtUsed(0, open) == 0, "an opener at depth 0 is not at 0")
		ok(quotes.QtStep(0, open) == 1, "and does not leave the depth at 1")
		ok(quotes.QtUsed(1, close) == 0,
			"the closer at depth 1 does not take the pair for 0")
		ok(quotes.QtStep(1, close) == 0, "and does not leave the depth at 0")
		ok(quotes.QtMarkAt(two, 0, open, 0) == 1,
			"the opening mark is not the first pair's first string")
		ok(quotes.QtMarkAt(two, 1, close, 0) == 2,
			"the closing mark is not the first pair's SECOND string")
		// A level in: the second pair.
		ok(quotes.QtMarkAt(two, 1, open, 0) == 11,
			"the nested opener is not the second pair's")
		ok(quotes.QtMarkAt(two, 2, close, 0) == 12,
			"the nested closer is not the second pair's")
	}

	// ----------------------------------------- the last pair repeats
	{
		two := system(2)
		ok(quotes.QtPairFor(two, 0) == 0 && quotes.QtPairFor(two, 1) == 1,
			"two pairs are not two pairs")
		ok(quotes.QtPairFor(two, 2) == 1 && quotes.QtPairFor(two, 9) == 1,
			"a depth past the last pair does not repeat it")
		one := system(1)
		ok(quotes.QtPairFor(one, 5) == 0, "one pair does not repeat")
	}

	// --------------------------------- a closer at depth zero is an error
	//
	// `the depth stays at 0 and no quote mark is inserted (although the rest
	// of the content property's value is still inserted)`.
	{
		two := system(2)
		ok(quotes.QtStep(0, close) == 0, "a closer at 0 moved the depth")
		ok(quotes.QtStep(0, noClose) == 0, "a silent closer at 0 moved it")
		ok(quotes.QtUsed(0, close) == -1, "a closer at 0 drew a mark")
		ok(quotes.QtMarkAt(two, 0, close, 0) == -1, "and it had an offset")
	}

	// ------------------------------------------ `quotes: none` is no pairs
	{
		none := system(0)
		ok(quotes.QtPairs(none) == 0, "an empty system has pairs")
		ok(quotes.QtMarkAt(none, 0, open, 0) == -1,
			"`quotes: none` drew an opening mark")
		// AND THE DEPTH STILL MOVES, which is what `as if they were
		// no-open-quote and no-close-quote` means.
		ok(quotes.QtStep(0, open) == 1, "and the depth did not move")
	}

	// ------------------------- the silent forms move the depth and draw nothing
	{
		two := system(2)
		ok(quotes.QtStep(0, noOpen) == 1, "no-open-quote did not increment")
		ok(quotes.QtStep(1, noClose) == 0, "no-close-quote did not decrement")
		ok(quotes.QtMarkAt(two, 0, noOpen, 0) == -1, "no-open-quote drew a mark")
		ok(quotes.QtMarkAt(two, 1, noClose, 0) == -1, "no-close-quote drew one")
	}

	// -------------------------------- §2.4.2's PHANTOM CLOSING QUOTES example
	//
	// `blockquote p:before { content: open-quote }` and
	// `blockquote p:after { content: no-close-quote }`: every paragraph of a
	// quotation opens, and all but the last close silently -- so every
	// paragraph's opening mark is the FIRST pair's and the depth never runs
	// away.
	{
		two := system(2)
		depth := int32(0)
		marks := []int32{}
		for p := 0; p < 3; p++ {
			marks = append(marks, quotes.QtMarkAt(two, depth, open, 0))
			depth = quotes.QtStep(depth, open)
			if p < 2 {
				depth = quotes.QtStep(depth, noClose)
			}
		}
		ok(marks[0] == 1 && marks[1] == 1 && marks[2] == 1,
			fmt.Sprintf("the three paragraphs opened with %v", marks))
		ok(depth == 1, fmt.Sprintf("the depth after the last is %d", depth))
		// And the real closing quote on the last paragraph is the first
		// pair's, which is the whole point of the phantoms.
		ok(quotes.QtMarkAt(two, depth, close, 0) == 2,
			"the last paragraph's closing mark is not the first pair's")
	}

	// ------------------------------- a depth is not a nesting, over a sweep
	//
	// The depth is a running total over the generated text in document order,
	// so the answer to "which pair" depends on nothing but the sequence --
	// which is what makes these properties checkable without a document.
	{
		two := system(2)
		depth := int32(0)
		for i := 0; i < 200; i++ {
			which := int32(i % 4)
			before := depth
			used := quotes.QtUsed(before, which)
			depth = quotes.QtStep(before, which)
			// THE DEPTH NEVER GOES NEGATIVE.
			ok(depth >= 0, fmt.Sprintf("the depth went to %d", depth))
			// AN OPENER ALWAYS DRAWS and a silent form never does.
			if quotes.QtSilent(which) == 1 {
				ok(used == -1, "a silent form drew a mark")
			} else if which == open {
				ok(used == before, "an opener drew at the wrong depth")
			} else if before > 0 {
				ok(used == before-1, "a closer drew at the wrong depth")
			} else {
				ok(used == -1, "a closer at 0 drew a mark")
			}
			// AND THE PAIR IS ALWAYS ONE THE SYSTEM HAS.
			if used >= 0 {
				p := quotes.QtPairFor(two, used)
				ok(p >= 0 && p < quotes.QtPairs(two),
					fmt.Sprintf("the pair index is %d", p))
			}
		}
	}

	total := pass + fail
	fmt.Printf("  the section's two examples and 200 swept occurrences\n")
	fmt.Printf("  quotes: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
