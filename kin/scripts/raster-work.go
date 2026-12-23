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
	"nome/raster"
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

// A row of narrow stems with many line segments, like flattened glyphs.
// The first column has two overlapping stems, so some bands always need
// the general live list. The others each have just two active sides.
// Check coverage against the analytic width of the union in every column.
func bands(stems int32) int {
	edges, coverage := port.NewCells(), port.NewCells()
	stem := func(x, width int32) {
		for y := int32(0); y < 256; y += 8 {
			edges.V = append(edges.V, x, y, x, y+8, x+width, y+8, x+width, y)
		}
		edges.V = append(edges.V, x, 256, x+width, 256, x+width, 0, x, 0)
	}
	stem(16, 128)
	stem(80, 128)
	for i := int32(1); i <= stems; i++ {
		stem(i*256+32, 160)
	}
	raster.LiveUpdates = 0
	raster.RaRowSwept(edges, port.NewCells(), raster.RaNonzero(), 0, 0, stems+1, coverage, port.NewCells())
	for i, c := range coverage.V {
		width := 160
		if i == 0 {
			width = 192
		}
		if int(c) != (width*255+128)/256 {
			fmt.Printf("  FAIL D1826 column %d has coverage %d for width %d/256\n", i, c, width)
			os.Exit(1)
		}
	}
	return raster.LiveUpdates
}

func main() {
	short, long := bands(16), bands(144)
	fmt.Printf("  D1826 general live list updates at 16 and 144 stems: %d, %d (bound 3x)\n", short, long)
	if short == 0 || long == 0 || long > 3*short {
		fmt.Println("  FAIL D1826 simple bands rebuild the general live list")
		os.Exit(1)
	}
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
