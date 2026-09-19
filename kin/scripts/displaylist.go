// Is the display list a contract a writer can rely on?
//
// There is no specification for this, so the gate cannot transcribe one. What
// it can do is hold the artefact to the promises SPEC §2.3 makes of it, and
// those promises are testable:
//
//   - EVERYTHING ROUND TRIPS. What goes onto the tape comes back off it,
//     command for command and operand for operand. A contract that lost a
//     field would be found the first time a backend needed that field and
//     not before.
//   - A TAPE IS WALKABLE BY LENGTH ALONE. A reader that knows no opcodes
//     visits exactly the commands a reader that knows all of them visits.
//     That is what lets a display-list-to-display-list pass copy through
//     what it does not understand, and it is checked by walking twice.
//   - CLIPS BALANCE. A writer streams the tape and has nowhere to put an
//     unclosed clip.
//   - AND A PATH BECOMES THE EDGES THE RASTERISER TAKES, ring by ring, each
//     closed. This is the one place `nome.displaylist` and `nome.raster`
//     have to agree, so the gate rasterises what it put on the tape and
//     compares with rasterising the path directly.
package main

import (
	"fmt"
	"os"

	"nome/displaylist"
	"nome/port"
	"nome/raster"
)

func cells(v []int32) *port.Cells {
	cs := port.NewCells()
	for _, x := range v {
		port.CellsPush(cs, x)
	}
	return cs
}

func read(cs *port.Cells) []int32 {
	var out []int32
	for i := int32(0); i < port.CellsLen(cs); i++ {
		out = append(out, port.CellsAt(cs, i))
	}
	return out
}

// a path: rings, then per ring: points, then x, y of each
func path(rings ...[]int32) []int32 {
	out := []int32{int32(len(rings))}
	for _, r := range rings {
		out = append(out, int32(len(r)/2))
		out = append(out, r...)
	}
	return out
}

type cmd struct {
	op   int32
	args []int32
}

func commands(tape *port.Cells) []cmd {
	var out []cmd
	n := port.CellsLen(tape)
	for at := int32(0); at < n; at = displaylist.DlNext(tape, at) {
		c := cmd{op: displaylist.DlOp(tape, at)}
		for i := int32(0); i < displaylist.DlLen(tape, at); i++ {
			c.args = append(c.args, displaylist.DlArg(tape, at, i))
		}
		out = append(out, c)
	}
	return out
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

	// A GATE THAT DIES CANNOT SAY WHAT WAS WRONG (D356). A malformed
	// layout sends the readers past the end of the tape, several calls
	// below anything that can be checked first, so a panic is caught here
	// and named rather than taking the process down.
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("    reading the tape went outside it: %v\n", r)
			fmt.Printf("  displaylist: %d of %d (%.1f%%)\n", pass,
				pass+fail+1, 100*float64(pass)/float64(pass+fail+1))
			os.Exit(1)
		}
	}()

	square := path([]int32{0, 0, 1024, 0, 1024, 1024, 0, 1024})
	holed := path(
		[]int32{0, 0, 1280, 0, 1280, 768, 0, 768},
		[]int32{300, 200, 300, 560, 900, 560, 900, 200})
	tri := path([]int32{0, 0, 1024, 0, 0, 256})

	tape := port.NewCells()
	displaylist.DlPutFill(tape, raster.RaNonzero(), 1, 0x112233, cells(square))
	displaylist.DlPutClip(tape, raster.RaEvenodd(), cells(holed))
	displaylist.DlPutGlyphs(tape, 7, 1600, 1, 0x445566,
		cells([]int32{3, 100, 200, 9, 340, 200, 11, 580, 205}))
	displaylist.DlPutImage(tape, 4, 10, 20, 300, 400)
	displaylist.DlPutUnclip(tape)
	displaylist.DlPutFill(tape, raster.RaNonzero(), 2, 0x778899, cells(tri))

	// WALKABLE, AND BALANCED
	if displaylist.DlWalkable(tape) != 1 {
		note("the tape does not walk to its end")
	} else {
		pass++
	}
	if got := displaylist.DlCount(tape); got != 6 {
		note(fmt.Sprintf("%d commands and six were put on", got))
	} else {
		pass++
	}
	if got := displaylist.DlClips(tape); got != 0 {
		note(fmt.Sprintf("the clip depth ends at %d", got))
	} else {
		pass++
	}

	// EVERYTHING ROUND TRIPS
	cs := commands(tape)
	if len(cs) != 6 {
		note(fmt.Sprintf("walking found %d commands", len(cs)))
	} else {
		pass++
	}
	at := int32(0)
	if displaylist.DlFillRule(tape, at) != raster.RaNonzero() ||
		displaylist.DlFillSpace(tape, at) != 1 ||
		displaylist.DlFillColour(tape, at) != 0x112233 {
		note("the first fill's rule, space or colour changed")
	} else {
		pass++
	}
	if got := read(cells(square)); fmt.Sprint(got) != fmt.Sprint(
		pathOf(tape, displaylist.DlFillPathAt(tape, at),
			displaylist.DlFillPathLen(tape, at))) {
		note("the first fill's path changed")
	} else {
		pass++
	}
	at = displaylist.DlNext(tape, at)
	if displaylist.DlClipRule(tape, at) != raster.RaEvenodd() {
		note("the clip's rule changed")
	} else {
		pass++
	}
	if fmt.Sprint(read(cells(holed))) != fmt.Sprint(pathOf(tape,
		displaylist.DlClipPathAt(tape, at),
		displaylist.DlClipPathLen(tape, at))) {
		note("the clip's path changed")
	} else {
		pass++
	}
	at = displaylist.DlNext(tape, at)
	if displaylist.DlGlyphFont(tape, at) != 7 ||
		displaylist.DlGlyphSize(tape, at) != 1600 ||
		displaylist.DlGlyphSpace(tape, at) != 1 ||
		displaylist.DlGlyphColour(tape, at) != 0x445566 ||
		displaylist.DlGlyphCount(tape, at) != 3 {
		note("the glyph run's header changed")
	} else {
		pass++
	}
	want := [][3]int32{{3, 100, 200}, {9, 340, 200}, {11, 580, 205}}
	ok := true
	for i, w := range want {
		if displaylist.DlGlyphId(tape, at, int32(i)) != w[0] ||
			displaylist.DlGlyphX(tape, at, int32(i)) != w[1] ||
			displaylist.DlGlyphY(tape, at, int32(i)) != w[2] {
			note(fmt.Sprintf("glyph %d changed", i))
			ok = false
			break
		}
	}
	if ok {
		pass++
	}
	at = displaylist.DlNext(tape, at)
	if displaylist.DlImageId(tape, at) != 4 ||
		displaylist.DlImageX(tape, at) != 10 ||
		displaylist.DlImageY(tape, at) != 20 ||
		displaylist.DlImageW(tape, at) != 300 ||
		displaylist.DlImageH(tape, at) != 400 {
		note("the image changed")
	} else {
		pass++
	}

	// A READER THAT KNOWS NO OPCODES WALKS THE SAME COMMANDS. The tape is
	// given a command from the future -- an opcode nothing here defines --
	// and the walk must still reach every real command after it.
	future := port.NewCells()
	for _, v := range read(tape) {
		port.CellsPush(future, v)
	}
	port.CellsPush(future, 99)
	port.CellsPush(future, 3)
	port.CellsPush(future, 1)
	port.CellsPush(future, 2)
	port.CellsPush(future, 3)
	displaylist.DlPutFill(future, raster.RaNonzero(), 1, 0xaabbcc,
		cells(tri))
	if displaylist.DlWalkable(future) != 1 {
		note("a tape with an unknown command does not walk")
	} else {
		pass++
	}
	if got := displaylist.DlCount(future); got != 8 {
		note(fmt.Sprintf("a tape with an unknown command has %d commands",
			got))
	} else {
		pass++
	}
	last := int32(0)
	for a := int32(0); a < port.CellsLen(future); a = displaylist.DlNext(
		future, a) {
		last = a
	}
	if displaylist.DlOp(future, last) != displaylist.DlFill() ||
		displaylist.DlFillColour(future, last) != 0xaabbcc {
		note("the command after an unknown one was not reached intact")
	} else {
		pass++
	}

	// A MALFORMED TAPE IS REFUSED RATHER THAN READ
	bad := [][]int32{
		{1},                    // a header cut in half
		{1, 9},                 // a length past the end
		{1, 0, 1, 40},          // a trailing fragment
		{0, 0},                 // an opcode of zero
		{1, -1},                // a negative length
		{1, -2},                // and one that does not advance at all
	}
	refused := 0
	for _, b := range bad {
		if displaylist.DlWalkable(cells(b)) == 0 {
			refused++
		} else {
			note(fmt.Sprintf("%v walks", b))
		}
	}
	if refused == len(bad) {
		pass++
	}

	// AND CLIPS THAT DO NOT BALANCE ARE SEEN
	un := port.NewCells()
	displaylist.DlPutUnclip(un)
	if displaylist.DlClips(un) != -1 {
		note("a pop with no push was not noticed")
	} else {
		pass++
	}
	// AND ONE THAT GOES NEGATIVE AND COMES BACK. A tape that pops before it
	// pushes ends at a depth of zero, so only noticing the END would call
	// it balanced -- the fault is that a writer was asked to restore a
	// state nobody saved, and that happened in the middle.
	swapped := port.NewCells()
	displaylist.DlPutUnclip(swapped)
	displaylist.DlPutClip(swapped, raster.RaNonzero(), cells(square))
	if displaylist.DlClips(swapped) != -1 {
		note("a pop before its push was not noticed")
	} else {
		pass++
	}
	open := port.NewCells()
	displaylist.DlPutClip(open, raster.RaNonzero(), cells(square))
	if displaylist.DlClips(open) != 1 {
		note("an unclosed clip was not noticed")
	} else {
		pass++
	}

	// THE PATH BECOMES THE EDGES THE RASTERISER TAKES. Rasterising what came
	// off the tape must equal rasterising the path directly -- this is the
	// one place the two modules have to agree.
	shapes := [][]int32{square, holed, tri}
	agreed := 0
	for si, p := range shapes {
		t := port.NewCells()
		displaylist.DlPutFill(t, raster.RaNonzero(), 1, 0, cells(p))
		edges := port.NewCells()
		displaylist.DlEdges(t, displaylist.DlFillPathAt(t, 0),
			displaylist.DlFillPathLen(t, 0), edges)
		direct := directEdges(p)
		if fmt.Sprint(read(edges)) != fmt.Sprint(read(direct)) {
			note(fmt.Sprintf("shape %d gives %v off the tape and %v "+
				"directly", si, read(edges), read(direct)))
			continue
		}
		acc, hits := port.NewCells(), port.NewCells()
		acc2, hits2 := port.NewCells(), port.NewCells()
		same := true
		for py := int32(-1); py <= 4; py++ {
			raster.RaRow(edges, raster.RaNonzero(), py, 0, 6, acc, hits)
			raster.RaRow(direct, raster.RaNonzero(), py, 0, 6, acc2, hits2)
			if fmt.Sprint(read(acc)) != fmt.Sprint(read(acc2)) {
				note(fmt.Sprintf("shape %d rasterises differently on row %d",
					si, py))
				same = false
				break
			}
		}
		if same {
			agreed++
		}
	}
	if agreed == len(shapes) {
		pass++
	}

	fmt.Printf("  %d commands, %d shapes through the rasteriser\n",
		displaylist.DlCount(tape), len(shapes))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  displaylist: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func pathOf(tape *port.Cells, at, n int32) []int32 {
	var out []int32
	for i := int32(0); i < n; i++ {
		out = append(out, port.CellsAt(tape, at+i))
	}
	return out
}

// the edges a path makes, built here rather than by the module
func directEdges(p []int32) *port.Cells {
	cs := port.NewCells()
	at := 1
	rings := int(p[0])
	for r := 0; r < rings; r++ {
		n := int(p[at])
		at++
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			port.CellsPush(cs, p[at+i*2])
			port.CellsPush(cs, p[at+i*2+1])
			port.CellsPush(cs, p[at+j*2])
			port.CellsPush(cs, p[at+j*2+1])
		}
		at += n * 2
	}
	return cs
}
