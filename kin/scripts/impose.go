// Page boxes imposed onto sheets: the sheet, the marks, and the PDF boxes.
//
// css-page-3 §7.2, §7.3, §7.4 and §7.5, vendored at
// test/pagebox/css-page-3.html; ISO 32000-1 §14.11.2 and §14.11.3, extracted
// to test/pdf/iso32000-extract.txt.
//
// THERE IS NO CORPUS AND THERE CANNOT BE. No browser imposes, no test suite
// covers `marks`, and a rendering of a crop mark is a rendering of a line
// somebody chose the length of. So the oracle is the two specifications'
// PROPERTIES, asserted over a sweep of modes, counts, bleeds and mark values:
//
//   - a mark never touches the bleed area -- §7.2's crop marks indicate an
//     edge `without placing any ink near or within the page box itself`, and
//     the bleed area is page rendering;
//   - every crop mark is collinear with an edge line of a page box, and every
//     edge line has exactly two of them -- `effectively extensions of the page
//     box's four edges`;
//   - the page block is centred, which is §7.5 with the choice removed;
//   - the boxes nest, and each is written only where it differs from the media
//     box, which is §14.11.2.1's default chain;
//   - every page appears in exactly one slot of one side of one sheet, under
//     either duplex flip -- an imposition that loses or repeats a page is not
//     an imposition.
//
// AND ONE THING IS MEASURED RATHER THAN ASSERTED. Ghostscript reads the three
// boxes: rendering with -dUseTrimBox or -dUseBleedBox makes the raster the
// size of that box, so a raster measured in pixels at 72dpi is an independent
// reading of the numbers this module wrote -- through nome's own decimal
// writer, which is the part with digits in it.
package main

import (
	"fmt"
	"image"
	_ "image/png"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"nome/impose"
	"nome/pagesize"
	"nome/pdfwrite"
	"nome/port"
)

func rawStr(out *port.Cells, s string) {
	for _, v := range []byte(s) {
		port.CellsPush(out, int32(v))
	}
}

func bytesOf(c *port.Cells) []byte {
	n := port.CellsLen(c)
	out := make([]byte, n)
	for i := int32(0); i < n; i++ {
		out[i] = byte(port.CellsAt(c, i))
	}
	return out
}

// A number in 256ths of a point, as nome writes it.
func number(v int32) string {
	c := port.NewCells()
	impose.ImNumber(c, v)
	return string(bytesOf(c))
}

// Every box the module writes for one configuration, in layout units.
type conf struct {
	mode, up, pw, ph, bleed, marks int32
}

func (c conf) sheetW() int32 {
	return impose.ImSheetWidth(c.mode, c.up, c.pw, c.bleed, c.marks)
}
func (c conf) sheetH() int32 {
	return impose.ImSheetHeight(c.mode, c.up, c.ph, c.bleed, c.marks)
}
func (c conf) band() int32 { return impose.ImBand(c.marks) }
func (c conf) bleedU() int32 {
	return pagesize.PzUsedBleed(c.bleed, c.marks)
}
func (c conf) String() string {
	name := map[int32]string{0: "cut", 1: "fold"}[c.mode]
	return fmt.Sprintf("%s/%d-up/bleed=%d/marks=%d", name, c.up, c.bleed,
		c.marks)
}

func rect(f func(*port.Cells, int32, int32, int32, int32, int32,
	int32) int32, c conf) []int32 {
	tape := port.NewCells()
	if f(tape, c.mode, c.up, c.pw, c.ph, c.bleed, c.marks) == 0 {
		return nil
	}
	out := make([]int32, 4)
	for i := range out {
		out[i] = port.CellsAt(tape, int32(i))
	}
	return out
}

type seg struct{ x0, y0, x1, y1 int32 }

func marksOf(c conf) []seg {
	tape := port.NewCells()
	n := impose.ImMarks(tape, c.mode, c.up, c.pw, c.ph, c.bleed, c.marks)
	out := make([]seg, 0, n)
	for i := int32(0); i < n; i++ {
		out = append(out, seg{port.CellsAt(tape, i*4),
			port.CellsAt(tape, i*4+1), port.CellsAt(tape, i*4+2),
			port.CellsAt(tape, i*4+3)})
	}
	return out
}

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

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	verbose = len(os.Args) > 3 && os.Args[3] == "-v"
	_ = dir

	// ----------------------------------------------- the exact decimal
	//
	// A layout unit is 3/256 of a point and 256 is a power of two, so the
	// conversion is a decimal that stops. THE ASSERTION IS THE RATIONAL
	// NUMBER, parsed back: a formatter tested against a second formatter
	// is two formatters.
	{
		ok(impose.ImPt256(64) == 192, "one pixel is not 0.75pt")
		ok(impose.ImPt256(512) == 1536, "six points is not 512 units")
		ok(impose.ImPt256(0) == 0, "nothing is not nothing")
		ok(number(0) == "0", "zero is "+number(0))
		ok(number(1536) == "6", "1536/256 is "+number(1536))
		ok(number(192) == "0.75", "192/256 is "+number(192))
		ok(number(1) == "0.00390625", "1/256 is "+number(1))
		ok(number(-192) == "-0.75", "-192/256 is "+number(-192))
		for v := int32(-2600); v <= 2600; v++ {
			s := number(v)
			got, good := new(big.Rat).SetString(s)
			want := new(big.Rat).SetFrac64(int64(v), 256)
			ok(good && got.Cmp(want) == 0,
				fmt.Sprintf("%d/256 was written %q", v, s))
			ok(!strings.HasSuffix(s, "0") || !strings.Contains(s, "."),
				fmt.Sprintf("%q has a trailing zero", s))
			ok(!strings.HasSuffix(s, "."), fmt.Sprintf("%q ends in a point", s))
		}
	}

	// ----------------------------------------------------------- the grid
	//
	// The most nearly square factorisation, wide rather than tall. The
	// assertion is that no other factorisation is squarer, which is a
	// property of the answer and not a second search for it.
	for up := int32(1); up <= 24; up++ {
		cols, rows := impose.ImCols(up), impose.ImRows(up)
		ok(cols*rows == up, fmt.Sprintf("%d-up is %dx%d", up, cols, rows))
		ok(rows <= cols, fmt.Sprintf("%d-up is taller than wide: %dx%d", up,
			cols, rows))
		ok(impose.ImSlots(up) == up, fmt.Sprintf("%d-up has %d slots", up,
			impose.ImSlots(up)))
		for d := int32(1); d <= up; d++ {
			if up%d != 0 {
				continue
			}
			ok(cols-rows <= (up/d)-d || cols-rows <= d-(up/d),
				fmt.Sprintf("%d-up: %dx%d is less square than %dx%d", up,
					cols, rows, up/d, d))
		}
		// Reading order: slot s is at (s mod cols, s / cols).
		for s := int32(0); s < up; s++ {
			ok(impose.ImSlotCol(s, up) == s%cols &&
				impose.ImSlotRow(s, up) == s/cols,
				fmt.Sprintf("%d-up slot %d is at %d,%d", up, s,
					impose.ImSlotCol(s, up), impose.ImSlotRow(s, up)))
		}
	}

	// --------------------------------------------- the sheet and the block
	confs := []conf{}
	for _, mode := range []int32{impose.ImCut(), impose.ImFold()} {
		for _, up := range []int32{1, 2, 4, 6, 9} {
			for _, bleed := range []int32{pagesize.PzBleedAuto(), 0, 384,
				1024} {
				for marks := int32(0); marks <= 3; marks++ {
					confs = append(confs, conf{mode, up, 38400, 51200, bleed,
						marks})
				}
			}
		}
	}
	for _, c := range confs {
		cols, rows := impose.ImCols(c.up), impose.ImRows(c.up)
		band, b := c.band(), c.bleedU()
		// The band is six points where there are marks and nothing where
		// there are none -- `the area outside the bleed area will be
		// completely blank`.
		if c.marks == pagesize.PzMarksNone() {
			ok(band == 0, c.String()+": a blank band has width")
		} else {
			ok(band == 512, fmt.Sprintf("%s: the band is %d", c, band))
		}
		// THE SHEET IS THE PAGES PLUS TWO INSETS, in both modes, and the
		// inset is the same on all four sides -- §7.5 with the choice gone.
		if c.mode == impose.ImFold() {
			ok(c.sheetW() == cols*c.pw+2*(b+band),
				fmt.Sprintf("%s: sheet %d across", c, c.sheetW()))
			ok(c.sheetH() == rows*c.ph+2*(b+band),
				fmt.Sprintf("%s: sheet %d down", c, c.sheetH()))
		} else {
			ok(c.sheetW() == cols*(c.pw+2*(b+band)),
				fmt.Sprintf("%s: sheet %d across", c, c.sheetW()))
			ok(c.sheetH() == rows*(c.ph+2*(b+band)),
				fmt.Sprintf("%s: sheet %d down", c, c.sheetH()))
		}
		// Every page box is inside the sheet, and top plus bottom is the
		// sheet -- which is what makes `im-page-y` the same edge measured
		// the other way.
		for s := int32(0); s < c.up; s++ {
			x := impose.ImPageX(c.mode, c.up, s, c.pw, c.bleed, c.marks)
			top := impose.ImPageTop(c.mode, c.up, s, c.ph, c.bleed, c.marks)
			y := impose.ImPageY(c.mode, c.up, s, c.ph, c.bleed, c.marks)
			ok(x >= 0 && x+c.pw <= c.sheetW(),
				fmt.Sprintf("%s: slot %d is %d..%d across a sheet of %d", c,
					s, x, x+c.pw, c.sheetW()))
			ok(top >= 0 && top+c.ph <= c.sheetH(),
				fmt.Sprintf("%s: slot %d is %d..%d down a sheet of %d", c, s,
					top, top+c.ph, c.sheetH()))
			ok(y == c.sheetH()-top-c.ph,
				fmt.Sprintf("%s: slot %d is %d from the bottom and %d from"+
					" the top of %d", c, s, y, top, c.sheetH()))
		}
		// Page boxes never overlap. IN THE FOLDED MODE THEY ABUT -- adjacent
		// columns are exactly one page box apart -- and in the cut mode they
		// are two bleeds and two bands apart, which is where the knife goes.
		for s := int32(0); s+1 < c.up; s++ {
			if impose.ImSlotRow(s, c.up) != impose.ImSlotRow(s+1, c.up) {
				continue
			}
			gap := impose.ImPageX(c.mode, c.up, s+1, c.pw, c.bleed, c.marks) -
				impose.ImPageX(c.mode, c.up, s, c.pw, c.bleed, c.marks) - c.pw
			if c.mode == impose.ImFold() {
				ok(gap == 0, fmt.Sprintf("%s: a fold has a gap of %d", c, gap))
			} else {
				ok(gap == 2*(b+band),
					fmt.Sprintf("%s: the cut gap is %d, not %d", c, gap,
						2*(b+band)))
			}
		}
		// The block is centred: the inset before the first page box equals
		// the inset after the last.
		{
			first := impose.ImPageX(c.mode, c.up, 0, c.pw, c.bleed, c.marks)
			last := impose.ImPageX(c.mode, c.up, cols-1, c.pw, c.bleed,
				c.marks) + c.pw
			ok(first == c.sheetW()-last,
				fmt.Sprintf("%s: %d before the block and %d after", c, first,
					c.sheetW()-last))
			topmost := impose.ImPageTop(c.mode, c.up, 0, c.ph, c.bleed,
				c.marks)
			lowest := impose.ImPageTop(c.mode, c.up, c.up-1, c.ph, c.bleed,
				c.marks) + c.ph
			ok(topmost == c.sheetH()-lowest,
				fmt.Sprintf("%s: %d above the block and %d below", c, topmost,
					c.sheetH()-lowest))
		}
		// A trim block is the page box, or the whole grid of them.
		ok(impose.ImBlocks(c.mode, c.up) ==
			map[bool]int32{true: 1, false: c.up}[c.mode == impose.ImFold()],
			fmt.Sprintf("%s: %d blocks", c, impose.ImBlocks(c.mode, c.up)))
		for k := int32(0); k < impose.ImBlocks(c.mode, c.up); k++ {
			bx := impose.ImBlockX(c.mode, c.up, k, c.pw, c.bleed, c.marks)
			by := impose.ImBlockY(c.mode, c.up, k, c.ph, c.bleed, c.marks)
			bw := impose.ImBlockWidth(c.mode, c.up, c.pw)
			bh := impose.ImBlockHeight(c.mode, c.up, c.ph)
			ok(bx >= 0 && by >= 0 && bx+bw <= c.sheetW() &&
				bh+by <= c.sheetH(),
				fmt.Sprintf("%s: block %d is %d,%d %dx%d on %dx%d", c, k, bx,
					by, bw, bh, c.sheetW(), c.sheetH()))
			// The block's inset from the sheet is the bleed and the band,
			// on every side, in both modes.
			if c.mode == impose.ImFold() {
				ok(bx == b+band && by == b+band,
					fmt.Sprintf("%s: the block starts at %d,%d and the inset"+
						" is %d", c, bx, by, b+band))
			}
		}
	}

	// ------------------------------------------------------------ the marks
	for _, c := range confs {
		segs := marksOf(c)
		band, b := c.band(), c.bleedU()
		cols, rows := impose.ImCols(c.up), impose.ImRows(c.up)
		ok(int32(len(segs)) == impose.ImMarkCount(c.mode, c.up, c.marks),
			fmt.Sprintf("%s: %d marks, counted as %d", c, len(segs),
				impose.ImMarkCount(c.mode, c.up, c.marks)))
		if c.marks == pagesize.PzMarksNone() {
			ok(len(segs) == 0, fmt.Sprintf("%s: %d marks with none", c,
				len(segs)))
		}
		// Every bleed area, to test against.
		type box struct{ x0, y0, x1, y1 int32 }
		bleeds := []box{}
		pages := []box{}
		for s := int32(0); s < c.up; s++ {
			x := impose.ImPageX(c.mode, c.up, s, c.pw, c.bleed, c.marks)
			y := impose.ImPageY(c.mode, c.up, s, c.ph, c.bleed, c.marks)
			pages = append(pages, box{x, y, x + c.pw, y + c.ph})
			bleeds = append(bleeds, box{x - b, y - b, x + c.pw + b,
				y + c.ph + b})
		}
		for i, s := range segs {
			// Axis-aligned, one band long, and inside the sheet.
			horiz := s.y0 == s.y1
			vert := s.x0 == s.x1
			ok(horiz != vert, fmt.Sprintf("%s: mark %d is %v", c, i, s))
			span := (s.x1 - s.x0) + (s.y1 - s.y0)
			ok(span == band, fmt.Sprintf("%s: mark %d is %d long, not %d", c,
				i, span, band))
			ok(s.x0 >= 0 && s.y0 >= 0 && s.x1 <= c.sheetW() &&
				s.y1 <= c.sheetH(),
				fmt.Sprintf("%s: mark %d %v leaves the sheet %dx%d", c, i, s,
					c.sheetW(), c.sheetH()))
			// AND NO MARK TOUCHES THE INSIDE OF A BLEED AREA, which is
			// §7.2's `without placing any ink near or within the page box
			// itself` -- the bleed area is page rendering, so a mark that
			// began inside it would be drawn on the picture.
			for _, bx := range bleeds {
				ok(s.x1 <= bx.x0 || s.x0 >= bx.x1 || s.y1 <= bx.y0 ||
					s.y0 >= bx.y1,
					fmt.Sprintf("%s: mark %d %v is inside a bleed area %v", c,
						i, s, bx))
			}
		}
		// EVERY CROP MARK EXTENDS AN EDGE LINE OF A PAGE BOX, and every edge
		// line has one beyond each of its two ends -- §7.2's crop marks are
		// `effectively extensions of the page box's four edges`. Marks that
		// coincide are one mark, which is what makes the interior lines of a
		// folded imposition fold marks rather than a second concept, so no two
		// segments may be equal.
		if pagesize.PzHasCrop(c.marks) == 1 {
			crop := segs[:impose.ImCropCount(c.mode, c.up)]
			vcols := map[int32]bool{}
			hrows := map[int32]bool{}
			once := map[seg]int{}
			for i, s := range crop {
				once[s]++
				ok(once[s] == 1, fmt.Sprintf("%s: mark %d %v is drawn twice", c,
					i, s))
				onEdge := false
				for _, p := range pages {
					if s.x0 == s.x1 && (s.x0 == p.x0 || s.x0 == p.x1) {
						onEdge = true
						vcols[s.x0] = true
					}
					if s.y0 == s.y1 && (s.y0 == p.y0 || s.y0 == p.y1) {
						onEdge = true
						hrows[s.y0] = true
					}
				}
				ok(onEdge, fmt.Sprintf("%s: crop mark %d %v extends no page"+
					" box edge", c, i, s))
			}
			// Each page box's four edge lines, each with a mark beyond either
			// end of it.
			for j, p := range pages {
				for _, at := range []int32{p.x0, p.x1} {
					below, above := false, false
					for _, s := range crop {
						if s.x0 != s.x1 || s.x0 != at {
							continue
						}
						if s.y1 <= p.y0 {
							below = true
						}
						if s.y0 >= p.y1 {
							above = true
						}
					}
					ok(below && above,
						fmt.Sprintf("%s: page %d's line at x=%d has marks below=%v"+
							" above=%v", c, j, at, below, above))
				}
				for _, at := range []int32{p.y0, p.y1} {
					left, right := false, false
					for _, s := range crop {
						if s.y0 != s.y1 || s.y0 != at {
							continue
						}
						if s.x1 <= p.x0 {
							left = true
						}
						if s.x0 >= p.x1 {
							right = true
						}
					}
					ok(left && right,
						fmt.Sprintf("%s: page %d's line at y=%d has marks left=%v"+
							" right=%v", c, j, at, left, right))
				}
			}
			// A FOLDED IMPOSITION MARKS EACH LINE ONCE: `cols+1` verticals and
			// `rows+1` horizontals, however many page boxes meet on them.
			if c.mode == impose.ImFold() {
				ok(len(vcols) == int(cols)+1,
					fmt.Sprintf("%s: %d vertical lines, not %d", c,
						len(vcols), cols+1))
				ok(len(hrows) == int(rows)+1,
					fmt.Sprintf("%s: %d horizontal lines, not %d", c,
						len(hrows), rows+1))
				ok(len(crop) == 2*(int(cols)+1)+2*(int(rows)+1),
					fmt.Sprintf("%s: %d crop marks for %dx%d", c, len(crop),
						cols, rows))
			} else {
				ok(len(crop) == 8*int(c.up),
					fmt.Sprintf("%s: %d crop marks for %d cut pages", c,
						len(crop), c.up))
			}
		}
		// The cross marks are four per block, at the midpoint of each side.
		if pagesize.PzHasCross(c.marks) == 1 {
			from := int32(0)
			if pagesize.PzHasCrop(c.marks) == 1 {
				from = impose.ImCropCount(c.mode, c.up)
			}
			cross := segs[from:]
			ok(int32(len(cross)) == impose.ImCrossCount(c.mode, c.up),
				fmt.Sprintf("%s: %d cross segments", c, len(cross)))
			for k := 0; k+1 < len(cross); k += 2 {
				a, d := cross[k], cross[k+1]
				// Two perpendicular arms of equal length that cross at
				// their midpoints.
				ok((a.y0 == a.y1) != (d.y0 == d.y1),
					fmt.Sprintf("%s: cross %d is two parallel lines", c, k/2))
				ok((a.x1-a.x0)+(a.y1-a.y0) == (d.x1-d.x0)+(d.y1-d.y0),
					fmt.Sprintf("%s: cross %d has unequal arms", c, k/2))
				ok(a.x0+a.x1 == d.x0+d.x1 && a.y0+a.y1 == d.y0+d.y1,
					fmt.Sprintf("%s: cross %d does not meet: %v %v", c, k/2,
						a, d))
			}
			// One cross outside the midpoint of each side of each block.
			for bk := int32(0); bk < impose.ImBlocks(c.mode, c.up); bk++ {
				bx := impose.ImBlockX(c.mode, c.up, bk, c.pw, c.bleed, c.marks)
				by := impose.ImBlockY(c.mode, c.up, bk, c.ph, c.bleed, c.marks)
				bw := impose.ImBlockWidth(c.mode, c.up, c.pw)
				bh := impose.ImBlockHeight(c.mode, c.up, c.ph)
				cx, cy := bx+bw/2, by+bh/2
				seen := 0
				for k := 0; k+1 < len(cross); k += 2 {
					a := cross[k]
					mid := (a.x0 + a.x1) / 2
					if a.y0 == a.y1 && mid == cx {
						seen++
					}
					if a.x0 == a.x1 && (a.y0+a.y1)/2 == cy {
						seen++
					}
				}
				ok(seen >= 4, fmt.Sprintf("%s: block %d has %d crosses on"+
					" its side midpoints", c, bk, seen))
			}
		}
	}

	// ------------------------------------------------------- the PDF boxes
	for _, c := range confs {
		media := rect(impose.ImMediaBox, c)
		bleed := rect(impose.ImBleedBox, c)
		trim := rect(impose.ImTrimBox, c)
		ok(media != nil, c.String()+": no media box")
		ok(media[0] == 0 && media[1] == 0 && media[2] == c.sheetW() &&
			media[3] == c.sheetH(),
			fmt.Sprintf("%s: the media box is %v and the sheet %dx%d", c,
				media, c.sheetW(), c.sheetH()))
		// A BOX EQUAL TO THE MEDIA BOX IS NOT WRITTEN -- §14.11.2.1's
		// default chain says the crop box defaults to the media box and the
		// others to the crop box.
		if c.band() == 0 {
			ok(bleed == nil, fmt.Sprintf("%s: a bleed box with no band", c))
		} else {
			ok(bleed != nil, c.String()+": no bleed box under marks")
		}
		if impose.ImBlocks(c.mode, c.up) > 1 {
			ok(trim == nil, fmt.Sprintf("%s: a trim box over %d blocks", c,
				impose.ImBlocks(c.mode, c.up)))
		}
		if c.band() == 0 && c.bleedU() == 0 {
			ok(trim == nil, fmt.Sprintf("%s: a trim box equal to the sheet",
				c))
		}
		// They nest: `the crop, bleed, trim and art boxes shall not
		// ordinarily extend beyond the boundaries of the media box`.
		for _, in := range [][]int32{bleed, trim} {
			if in == nil {
				continue
			}
			ok(in[0] >= media[0] && in[1] >= media[1] && in[2] <= media[2] &&
				in[3] <= media[3],
				fmt.Sprintf("%s: %v leaves the media box %v", c, in, media))
			ok(in[0] < in[2] && in[1] < in[3],
				fmt.Sprintf("%s: %v is not a rectangle", c, in))
		}
		// THE BLEED BOX IS WHAT IS IMAGED AND THE BAND IS WHAT IS NOT, and
		// the two independent readings of that are the marks and the page
		// bleed areas: `the actual printed page may include printing marks
		// that fall outside the bleed box`, and the content clipped to it
		// includes every page's bleed.
		if bleed != nil {
			for s := int32(0); s < c.up; s++ {
				x := impose.ImPageX(c.mode, c.up, s, c.pw, c.bleed, c.marks)
				y := impose.ImPageY(c.mode, c.up, s, c.ph, c.bleed, c.marks)
				b := c.bleedU()
				ok(x-b >= bleed[0] && y-b >= bleed[1] &&
					x+c.pw+b <= bleed[2] && y+c.ph+b <= bleed[3],
					fmt.Sprintf("%s: slot %d's bleed area leaves the bleed"+
						" box %v", c, s, bleed))
			}
			// AND WHERE THERE IS ONE BLOCK, NO MARK IS INSIDE IT. Not where
			// there are several: a cut sheet's interior bands are between
			// cells, and the rectangle around every cell's bleed area
			// necessarily contains the waste between them. The bleed box
			// clips CONTENT -- §14.11.3 keeps printer's marks out of the
			// content stream -- so a mark inside it is not a contradiction,
			// and no rectangle could exclude those marks anyway.
			if impose.ImBlocks(c.mode, c.up) == 1 {
				for i, m := range marksOf(c) {
					ok(m.x1 <= bleed[0] || m.x0 >= bleed[2] ||
						m.y1 <= bleed[1] || m.y0 >= bleed[3],
						fmt.Sprintf("%s: mark %d %v is inside the bleed"+
							" box %v", c, i, m, bleed))
				}
			}
		}
		// The trim box is the finished page: one page box, or the grid of
		// them that will be folded.
		if trim != nil {
			wide, high := c.pw, c.ph
			if c.mode == impose.ImFold() {
				wide, high = c.pw*impose.ImCols(c.up), c.ph*impose.ImRows(c.up)
			}
			ok(trim[2]-trim[0] == wide && trim[3]-trim[1] == high,
				fmt.Sprintf("%s: the trim box is %dx%d and the finished page"+
					" %dx%d", c, trim[2]-trim[0], trim[3]-trim[1], wide, high))
			ok(trim[0] == c.band()+c.bleedU() && trim[1] == c.band()+c.bleedU(),
				fmt.Sprintf("%s: the trim box starts at %d,%d and the inset"+
					" is %d", c, trim[0], trim[1], c.band()+c.bleedU()))
		}
		if bleed != nil && trim != nil {
			ok(trim[0] >= bleed[0] && trim[1] >= bleed[1] &&
				trim[2] <= bleed[2] && trim[3] <= bleed[3],
				fmt.Sprintf("%s: the trim box %v leaves the bleed box %v", c,
					trim, bleed))
		}
		if trim != nil {
			ok(trim[2]-trim[0] == impose.ImBlockWidth(c.mode, c.up, c.pw) &&
				trim[3]-trim[1] == impose.ImBlockHeight(c.mode, c.up, c.ph),
				fmt.Sprintf("%s: the trim box is %v and the block %dx%d", c,
					trim, impose.ImBlockWidth(c.mode, c.up, c.pw),
					impose.ImBlockHeight(c.mode, c.up, c.ph)))
		}
	}

	// ------------------------------------------------------ the imposition
	for _, mode := range []int32{impose.ImCut(), impose.ImFold()} {
		for _, up := range []int32{1, 2, 3, 4, 6, 8} {
			if impose.ImOrdered(mode, up) == 0 {
				// An undefined order answers -1 everywhere rather than
				// guessing: a quarto is not this formula.
				ok(impose.ImOrder(mode, up, 8, 0, 0, 0,
					impose.ImFlipLong()) == -1,
					fmt.Sprintf("%d/%d-up: an undefined order answered", mode,
						up))
				continue
			}
			for _, flip := range []int32{impose.ImFlipLong(),
				impose.ImFlipShort()} {
				for n := int32(1); n <= 17; n++ {
					seen := map[int32]int{}
					blank := 0
					sheets := impose.ImSheets(mode, up, n)
					for sh := int32(0); sh < sheets; sh++ {
						for side := int32(0); side < impose.ImSides(mode); side++ {
							for slot := int32(0); slot < up; slot++ {
								p := impose.ImOrder(mode, up, n, sh, side,
									slot, flip)
								if p < 0 {
									blank++
									continue
								}
								seen[p]++
							}
						}
					}
					// EVERY PAGE ONCE. An imposition that loses or repeats a
					// page is not an imposition, and this is the property
					// the whole section exists for.
					ok(len(seen) == int(n),
						fmt.Sprintf("%d/%d-up/flip=%d/n=%d: %d pages placed",
							mode, up, flip, n, len(seen)))
					for p, k := range seen {
						ok(k == 1, fmt.Sprintf("%d/%d-up/n=%d: page %d placed"+
							" %d times", mode, up, n, p, k))
					}
					total := sheets * impose.ImSides(mode) * up
					ok(int32(blank)+int32(len(seen)) == total,
						fmt.Sprintf("%d/%d-up/n=%d: %d blanks and %d pages in"+
							" %d slots", mode, up, n, blank, len(seen),
							total))
					// The padding is at the END, and a folded stack pads to
					// a multiple of the pages one sheet holds (B13: four,
					// eight or sixteen).
					if mode == impose.ImFold() {
						lv := impose.ImLeavesOf(mode, up, n)
						ok(int32(blank) == lv-n,
							fmt.Sprintf("%d-up n=%d: %d blanks, %d of padding", up, n,
								blank, lv-n))
						ok(lv%(2*up) == 0 && lv-n < 2*up,
							fmt.Sprintf("%d-up n=%d pads to %d", up, n, lv))
						if up == 2 {
							ok(lv == impose.ImLeaves(n), "the folio's padding is im-leaves'")
						}
					}
					// THE FOLIO'S INVARIANT: the two pages on either side of
					// one sheet sum to the last page's index, which is what
					// makes the fold come out in order.
					if mode == impose.ImFold() && up == 2 && n%4 == 0 {
						for sh := int32(0); sh < sheets; sh++ {
							for side := int32(0); side < 2; side++ {
								a := impose.ImOrder(mode, up, n, sh, side, 0,
									flip)
								d := impose.ImOrder(mode, up, n, sh, side, 1,
									flip)
								ok(a+d == n-1,
									fmt.Sprintf("n=%d sheet %d side %d holds"+
										" %d and %d", n, sh, side, a, d))
							}
						}
						// And the page after the front's second page is the
						// back's first: fold it and read it.
						for sh := int32(0); sh < sheets; sh++ {
							front := impose.ImOrder(mode, up, n, sh, 0, 1,
								flip)
							back := impose.ImOrder(mode, up, n, sh, 1, 0,
								flip)
							if impose.ImFlipped(1, flip) == 1 {
								back = impose.ImOrder(mode, up, n, sh, 1, 1,
									flip)
							}
							ok(back == front+1,
								fmt.Sprintf("n=%d sheet %d: %d is overleaf"+
									" from %d", n, sh, back, front))
						}
					}
					// A cut sheet is reading order, straight through.
					if mode == impose.ImCut() {
						for sh := int32(0); sh < sheets; sh++ {
							for slot := int32(0); slot < up; slot++ {
								want := sh*up + slot
								if want >= n {
									want = -1
								}
								got := impose.ImOrder(mode, up, n, sh, 0,
									slot, flip)
								ok(got == want,
									fmt.Sprintf("%d-up/n=%d: sheet %d slot %d"+
										" holds %d, not %d", up, n, sh, slot,
										got, want))
							}
						}
					}
				}
			}
		}
	}
	foldOracle()

	// A turn is an involution, and the front is never turned.
	for up := int32(1); up <= 9; up++ {
		for slot := int32(0); slot < up; slot++ {
			ok(impose.ImReverse(impose.ImReverse(slot, up), up) == slot,
				fmt.Sprintf("%d-up: turning slot %d twice moved it", up, slot))
		}
	}
	for _, flip := range []int32{impose.ImFlipLong(), impose.ImFlipShort()} {
		ok(impose.ImFlipped(0, flip) == 0, "the front of the sheet is turned")
	}
	ok(impose.ImFlipped(1, impose.ImFlipLong()) == 0,
		"a long-edge flip turns the back upside down")
	ok(impose.ImFlipped(1, impose.ImFlipShort()) == 1,
		"a short-edge flip leaves the back upright")
	ok(impose.ImSides(impose.ImCut()) == 1, "a cut sheet has two sides")
	ok(impose.ImSides(impose.ImFold()) == 2, "a folded sheet has one side")

	// ------------------------------------------- what Ghostscript reads back
	//
	// The boxes, written as PDF and rendered at 72dpi: the raster is the size
	// of whichever box was selected, so its pixel dimensions are an
	// independent reading of the numbers -- and of the decimal writer.
	rendered := gsCheck()

	total := pass + fail
	fmt.Printf("  %d configurations, %d rendered by Ghostscript\n",
		len(confs), rendered)
	fmt.Printf("  impose: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}

// One page whose dictionary carries the boxes the module computed.
func onePage(c conf) []byte {
	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	content := port.NewCells()
	rawStr(content, "0 0 0 RG 1 w 10 10 m 20 20 l S\n")
	cs := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Length %d >>\n", port.CellsLen(content)))
	pdfwrite.PwStream(out, content)
	pdfwrite.PwClose(out)
	at := pdfwrite.PwObjects(xref) + 1
	pages := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Pages /Kids [ %d 0 R ] /Count 1 >>",
		at))
	pdfwrite.PwClose(out)
	pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Page /Parent %d 0 R", pages))
	for _, e := range []struct {
		key string
		f   func(*port.Cells, int32, int32, int32, int32, int32, int32) int32
	}{{"MediaBox", impose.ImMediaBox}, {"BleedBox", impose.ImBleedBox},
		{"TrimBox", impose.ImTrimBox}} {
		r := rect(e.f, c)
		if r == nil {
			continue
		}
		rawStr(out, " /"+e.key+" [ ")
		for _, v := range r {
			rawStr(out, number(impose.ImPt256(v))+" ")
		}
		rawStr(out, "]")
	}
	rawStr(out, fmt.Sprintf(" /Contents %d 0 R >>", cs))
	pdfwrite.PwClose(out)
	cat := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))
	pdfwrite.PwClose(out)
	end := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, cat, end)
	return bytesOf(out)
}

func gsCheck() int {
	gs, _ := exec.LookPath("gs")
	if gs == "" {
		fmt.Println("  SKIP gs is not on PATH, so no box was read back")
		return 0
	}
	work, err := os.MkdirTemp("", "nome-impose")
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(work)
	// Sizes chosen so every edge is a whole number of points: 600 and 800
	// pixels are 450pt and 600pt, and the bleed and the band are 6pt each.
	cases := []conf{
		{impose.ImCut(), 1, 38400, 51200, 0, pagesize.PzMarksNone()},
		{impose.ImCut(), 1, 38400, 51200, pagesize.PzBleedAuto(),
			pagesize.PzMarksCrop()},
		{impose.ImCut(), 1, 38400, 51200, 512, pagesize.PzMarksBoth()},
		{impose.ImCut(), 1, 38400, 51200, 1024, pagesize.PzMarksCross()},
		{impose.ImCut(), 6, 38400, 51200, pagesize.PzBleedAuto(),
			pagesize.PzMarksCrop()},
		{impose.ImFold(), 2, 38400, 51200, pagesize.PzBleedAuto(),
			pagesize.PzMarksBoth()},
	}
	done := 0
	for i, c := range cases {
		path := filepath.Join(work, fmt.Sprintf("p%d.pdf", i))
		if err := os.WriteFile(path, onePage(c), 0644); err != nil {
			ok(false, fmt.Sprintf("%s: %v", c, err))
			continue
		}
		for _, sel := range []struct {
			flag string
			box  func(*port.Cells, int32, int32, int32, int32, int32,
				int32) int32
		}{{"-dUseMediaBox", impose.ImMediaBox},
			{"-dUseBleedBox", impose.ImBleedBox},
			{"-dUseTrimBox", impose.ImTrimBox}} {
			r := rect(sel.box, c)
			if r == nil {
				// An absent box falls back to the crop box, which is the
				// media box -- and that is the claim, so it is tested.
				r = rect(impose.ImMediaBox, c)
			}
			png := filepath.Join(work, fmt.Sprintf("p%d%s.png", i, sel.flag))
			cmd := exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
				"-sDEVICE=png16m", "-r72", sel.flag, "-sOutputFile="+png,
				path)
			var sb strings.Builder
			cmd.Stderr = &sb
			if err := cmd.Run(); err != nil {
				ok(false, fmt.Sprintf("%s %s: gs will not render it: %v %s",
					c, sel.flag, err, sb.String()))
				continue
			}
			f, err := os.Open(png)
			if err != nil {
				ok(false, fmt.Sprintf("%s %s: %v", c, sel.flag, err))
				continue
			}
			cfg, _, err := image.DecodeConfig(f)
			f.Close()
			if err != nil {
				ok(false, fmt.Sprintf("%s %s: %v", c, sel.flag, err))
				continue
			}
			// At 72dpi one pixel is one point, and one point is 256 of the
			// units the box was written in.
			wantW := impose.ImPt256(r[2]-r[0]) / 256
			wantH := impose.ImPt256(r[3]-r[1]) / 256
			ok(int32(cfg.Width) == wantW && int32(cfg.Height) == wantH,
				fmt.Sprintf("%s %s: gs rendered %dx%d for a box of %dx%dpt",
					c, sel.flag, cfg.Width, cfg.Height, wantW, wantH))
			done++
		}
	}
	return done
}

// ------------------------------------------------------ B13: the folds, simulated
//
// THE QUARTO AND THE OCTAVO ARE NOT A FORMULA, so the oracle folds paper. A
// sheet is a grid of cells, each a stack of layers top to bottom, each layer
// one piece of paper with a face up and a face down (named by the front cell
// it belongs to) and the signs of its two reflections. A fold takes the left
// (or upper) half, mirrors it across the crease, reverses its stack, swaps
// each layer's faces and puts it UNDER the half that stays. At the end there
// is one cell, and reading it is reading the book: layer i's face up is page
// 2i, its face down 2i+1. A face's head must end pointing up, so a face that
// was reflected top to bottom an odd number of times was printed upside
// down; its spine is the crease of the last fold, which lies on the paper's
// right edge if the paper was mirrored left to right an odd number of times.
// None of this shares code or tables with nome.impose.
type layer struct {
	up, down [3]int // side, row, col
	ys, xs   int
}

func simulate(rows, cols int, folds string) (page map[[3]int]int, turned map[[3]int]bool, spineRight map[[2]int]bool) {
	g := map[[2]int][]layer{}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			g[[2]int{r, c}] = []layer{{[3]int{0, r, c}, [3]int{1, r, c}, 1, 1}}
		}
	}
	R, C := rows, cols
	for _, f := range folds {
		ng := map[[2]int][]layer{}
		if f == 'h' {
			half := R / 2
			for r := half; r < R; r++ {
				for c := 0; c < C; c++ {
					stay := append([]layer{}, g[[2]int{r, c}]...)
					mover := g[[2]int{R - 1 - r, c}]
					for i := len(mover) - 1; i >= 0; i-- {
						m := mover[i]
						stay = append(stay, layer{m.down, m.up, -m.ys, m.xs})
					}
					ng[[2]int{r - half, c}] = stay
				}
			}
			R -= half
		} else {
			half := C / 2
			for r := 0; r < R; r++ {
				for c := half; c < C; c++ {
					stay := append([]layer{}, g[[2]int{r, c}]...)
					mover := g[[2]int{r, C - 1 - c}]
					for i := len(mover) - 1; i >= 0; i-- {
						m := mover[i]
						stay = append(stay, layer{m.down, m.up, m.ys, -m.xs})
					}
					ng[[2]int{r, c - half}] = stay
				}
			}
			C -= half
		}
		g = ng
	}
	page, turned, spineRight = map[[3]int]int{}, map[[3]int]bool{}, map[[2]int]bool{}
	for _, stack := range g {
		for i, l := range stack {
			page[l.up], page[l.down] = 2*i, 2*i+1
			turned[l.up], turned[l.down] = l.ys < 0, l.ys < 0
			spineRight[[2]int{l.up[1], l.up[2]}] = l.xs < 0
		}
	}
	return
}

func foldOracle() {
	fold := impose.ImFold()
	for _, sc := range []struct {
		up          int32
		rows, cols  int
		folds, name string
	}{
		{2, 1, 2, "v", "folio"},
		{4, 2, 2, "hv", "quarto"},
		{8, 2, 4, "vhv", "octavo"},
	} {
		ok(int(impose.ImRows(sc.up)) == sc.rows && int(impose.ImCols(sc.up)) == sc.cols,
			sc.name+": the grid is the press sheet's")
		page, turned, spine := simulate(sc.rows, sc.cols, sc.folds)
		per := int32(2 * sc.rows * sc.cols)
		ok(impose.ImSheetPages(fold, sc.up) == per, sc.name+": pages a sheet")
		// The back is read as the long-edge flip leaves it: its slot (r, c)
		// is the paper behind the front's (r, cols-1-c).
		cell := func(side, at int) [3]int {
			r, c := at/sc.cols, at%sc.cols
			if side == 1 {
				c = sc.cols - 1 - c
			}
			return [3]int{side, r, c}
		}
		for side := 0; side < 2; side++ {
			for at := 0; at < sc.rows*sc.cols; at++ {
				f := cell(side, at)
				ok(int(impose.ImLocal(sc.up, int32(side), int32(at))) == page[f],
					fmt.Sprintf("%s side %d slot %d: im-local %d, the folds %d", sc.name, side, at,
						impose.ImLocal(sc.up, int32(side), int32(at)), page[f]))
				ok((impose.ImTurned(fold, sc.up, int32(at)) == 1) == turned[f],
					fmt.Sprintf("%s side %d slot %d: turned %d, the folds %v", sc.name, side, at,
						impose.ImTurned(fold, sc.up, int32(at)), turned[f]))
				// The spine: an even column's is to its right (the
				// creep direction `nome.sheetplan` uses).
				ok(spine[[2]int{f[1], f[2]}] == (f[2]%2 == 0),
					fmt.Sprintf("%s cell %d,%d: spine right %v", sc.name, f[1], f[2], spine[[2]int{f[1], f[2]}]))
			}
		}
		// Bifolia: leaf i and leaf P/2-1-i are one piece of paper at the
		// spine, so a page's depth is the nearer of its leaf's two counts.
		for j := int32(0); j < per; j++ {
			leaf := j / 2
			want := leaf
			if per/2-1-leaf < want {
				want = per/2 - 1 - leaf
			}
			ok(impose.ImBifolium(sc.up, j) == want,
				fmt.Sprintf("%s page %d: bifolium %d, want %d", sc.name, j, impose.ImBifolium(sc.up, j), want))
		}
		// AND THE GATHERINGS ARE INSET SHEETS: m folded sheets nested one
		// inside the next read the outer sheet's first half, the next one's
		// ... then the innermost's second half, ... the outer's second half.
		for _, flip := range []int32{impose.ImFlipLong(), impose.ImFlipShort()} {
			for _, sig := range []int32{0, 1, 2, 3} {
				for n := int32(1); n <= 3*per+1; n++ {
					sheets := impose.ImSheets(fold, sc.up, n)
					total := sheets
					m := sig
					if m <= 0 || m > total {
						m = total
					}
					seen := map[int32]int{}
					for sh := int32(0); sh < sheets; sh++ {
						g0 := (sh / m) * m
						count := m
						if g0+count > total {
							count = total - g0
						}
						k := sh - g0
						base := g0 * per
						for side := int32(0); side < 2; side++ {
							for slot := int32(0); slot < sc.up; slot++ {
								at := slot
								if side == 1 && flip == impose.ImFlipShort() {
									at = sc.up - 1 - slot
								}
								j := int32(page[cell(int(side), int(at))])
								var want int32
								if j < per/2 {
									want = base + k*(per/2) + j
								} else {
									want = base + count*per - (k+1)*(per/2) + (j - per/2)
								}
								if want >= n {
									want = -1
								}
								got := impose.ImOrderSig(fold, sc.up, n, sh, side, slot, flip, sig)
								ok(got == want, fmt.Sprintf("%s n=%d sig=%d flip=%d sheet %d side %d slot %d: %d, want %d",
									sc.name, n, sig, flip, sh, side, slot, got, want))
								if got >= 0 {
									seen[got]++
								}
							}
						}
					}
					ok(len(seen) == int(n), fmt.Sprintf("%s n=%d sig=%d: %d pages placed", sc.name, n, sig, len(seen)))
				}
			}
		}
	}
}
