// The engine gate counts actual TrueType conversions in its private Go copy.
package main

import (
	"fmt"
	"os"
	"slices"

	"nome/cmap"
	"nome/displaylist"
	"nome/glyphpath"
	"nome/port"
	"nome/rasterdl"
	"nome/rastertape"
	"nome/shadowraster"
)

func measure(faces [][]byte, lines int) int {
	tape, paths := port.NewCells(), port.NewCells()
	for i := 0; i < lines; i++ {
		// Repeat the same alphabet across runs, varying the subpixel origins.
		// The overlap also distinguishes a single nonzero fill from separate masks.
		run := port.NewCells()
		face := int32(i % 2)
		for j, c := range "880086" {
			run.V = append(run.V, cmap.GlyphFor(faces[face], c), int32(j*390+i*3), int32((i+1)*1024-i*7))
		}
		at := port.CellsLen(tape)
		displaylist.DlPutGlyphs(tape, face, int32(768+64*((i/2)%2)), 0, -16777216, run)
		edges := port.NewCells()
		rule := shadowraster.SrEdges(tape, at, faces, 0, 0, 16, edges)
		paths.V = append(paths.V, rastertape.RtOutlineOp(), 3+port.CellsLen(edges), rule, displaylist.DlGlyphColour(tape, at), port.CellsLen(edges)/4)
		paths.V = append(paths.V, edges.V...)
	}
	render := func(src *port.Cells) []int32 {
		pixels := port.NewCells()
		if rasterdl.RdlRender(src, faces, port.NewCells(), port.NewCells(), 0, 150, 96, int32(lines*26), 0, 0, pixels, port.NewCells()) < 0 {
			panic("D1822 render failed")
		}
		return pixels.V
	}
	want := render(paths)
	glyphpath.Conversions = 0
	got := render(tape)
	if !slices.Equal(want, got) || !slices.ContainsFunc(got[2:], func(v int32) bool { return v != 0 }) {
		fmt.Println("  FAIL D1822 glyphs differ from uncached outlines or draw no ink")
		os.Exit(1)
	}
	return glyphpath.Conversions
}

func main() {
	var faces [][]byte
	for _, style := range []string{"Regular", "Bold"} {
		b, err := os.ReadFile("resources/fonts/Arimo-" + style + ".ttf")
		if err != nil {
			panic(err)
		}
		faces = append(faces, b)
	}
	small, large := measure(faces, 8), measure(faces, 32)
	fmt.Printf("  D1822 glyph outline conversions at 8 and 32 lines: %d, %d (bound 2x)\n", small, large)
	if small == 0 || large == 0 || large > 2*small {
		fmt.Println("  FAIL D1822 repeated text re-flattens outlines")
		os.Exit(1)
	}
}
