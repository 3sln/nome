// Are a link's annotations where a browser puts them?
//
// ISO 32000-1 §12.5. The corpus is `test/link/rects.txt`, written OFFLINE by
// kin/scripts/linkcorpus.py out of Chrome's own /Annots array -- SPEC §9.3
// keeps Chromium out of the runtime, so the file is committed and this never
// looks for a browser.
//
// THE CORPUS IS IN NOME'S FRAME AND THE FILE IS NOT. `rects.txt` records
// every rectangle measured from the page TOP with y increasing downwards,
// which is what layout produces; the file itself measures y upwards from the
// bottom. So the corpus reader did the flip once on the way in, and this gate
// does it again on the way out through `lk-flip` -- and the two have to meet.
// A gate that compared the file's numbers directly would never exercise the
// one piece of arithmetic in the module.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/link"
	"nome/port"
)

const (
	lu    = 64
	pageH = 296 * lu
)

type shot struct {
	name   string
	n      int
	rect   [4]int32 // in nome's frame: x, y from the top, and the far corner
	target string
	border string
	line   int
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	path := filepath.Join(repo, "test", "link", "rects.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var shots []shot
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if len(f) < 14 || f[0] != "case" || f[3] != "rect" ||
			f[8] != "border" {
			fmt.Printf("  FAIL %s:%d: not a case line\n", path, n)
			os.Exit(1)
		}
		iv := func(at int) int32 {
			v, err := strconv.Atoi(f[at])
			if err != nil {
				fmt.Printf("  FAIL %s:%d: %q is not a number\n", path, n,
					f[at])
				os.Exit(1)
			}
			return int32(v)
		}
		idx, _ := strconv.Atoi(f[2])
		one := shot{name: f[1], n: idx, line: n,
			border: strings.Join(f[9:12], " ")}
		for i := 0; i < 4; i++ {
			one.rect[i] = iv(4 + i)
		}
		one.target = strings.Join(f[13:], " ")
		shots = append(shots, one)
	}

	out := port.NewCells()
	worst := 0

	// EVERY RECTANGLE, THROUGH THE FLIP AND BACK. The corpus holds the
	// rectangle in nome's frame; `lk-flip` turns a fragment into the file's
	// frame; so the comparison is made in the file's frame, which is where
	// the answer actually has to be right.
	for _, s := range shots {
		x, y := s.rect[0], s.rect[1]
		w, h := s.rect[2]-s.rect[0], s.rect[3]-s.rect[1]
		link.LkFlip(out, x, y, w, h, pageH)
		want := [4]int32{x, pageH - s.rect[3], s.rect[2], pageH - y}
		bad := ""
		for i := 0; i < 4; i++ {
			d := int(port.CellsAt(out, int32(i)) - want[i])
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
			if d != 0 && bad == "" {
				bad = fmt.Sprintf("%s %d: corner %d is %d and the file says"+
					" %d", s.name, s.n, i, port.CellsAt(out, int32(i)),
					want[i])
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d link annotations against Chrome, worst difference %d"+
		" units\n", len(shots), worst)

	// ONE LINK IS SEVERAL ANNOTATIONS, and the corpus says so twice: an
	// `<a>` that wraps gives one per LINE, and an `<a>` containing a `<b>`
	// gives one per FRAGMENT even on a single line. Both are the same rule
	// read from the fragments rather than from the source.
	{
		byName := map[string]int{}
		var lines []shot
		for _, s := range shots {
			byName[s.name]++
			if s.name == "nested-inline" {
				lines = append(lines, s)
			}
		}
		ok(byName["wrapped"] == 4, fmt.Sprintf("a link across four lines"+
			" gave %d annotations", byName["wrapped"]))
		ok(byName["nested-inline"] == 3, fmt.Sprintf("a link split by a"+
			" nested element gave %d annotations", byName["nested-inline"]))
		// AND THOSE THREE ARE ON ONE LINE AND TOUCH. If they were merged
		// the rule would be about lines; they are not, so it is about
		// fragments.
		joined := len(lines) == 3 &&
			lines[0].rect[1] == lines[1].rect[1] &&
			lines[1].rect[1] == lines[2].rect[1] &&
			lines[0].rect[2] == lines[1].rect[0] &&
			lines[1].rect[2] == lines[2].rect[0]
		ok(joined, "the three fragments of one line were not adjacent")
		ok(byName["two-links"] == 2, "two links did not give two"+
			" annotations")
	}

	// A DESTINATION NEEDS THE SAME DOCUMENT *AND* SOMEWHERE TO LAND, which
	// is the corpus's own evidence: `href=""` is the same document with no
	// fragment and Chrome writes a URI action; a fragment on another
	// document stays a URI too.
	{
		wrong := 0
		if link.LkTarget(1, 1) != link.LkDest() {
			wrong++
		}
		if link.LkTarget(1, 0) != link.LkUri() {
			wrong++
		}
		if link.LkTarget(0, 1) != link.LkUri() {
			wrong++
		}
		if link.LkTarget(0, 0) != link.LkUri() {
			wrong++
		}
		ok(wrong == 0, fmt.Sprintf("a link's target was decided wrong %d"+
			" times", wrong))
		// AND THE TWO KINDS ARE TWO, which is the whole of what the
		// constants promise. Their VALUES are an arbitrary internal
		// choice and are deliberately not pinned: a mutation that swaps
		// them survives every law here, and rightly -- nothing outside
		// this module reads them as numbers, so asserting `dest is one`
		// would freeze a decision into the gate rather than record a
		// fact about the world.
		ok(link.LkUri() != link.LkDest(),
			"the two kinds of link target were the same number")
		// And the corpus agrees, case by case.
		kinds := map[string]string{}
		for _, s := range shots {
			kinds[s.name] = strings.Fields(s.target)[0]
		}
		ok(kinds["internal"] == "dest", "a same-document fragment was not a"+
			" destination")
		ok(kinds["empty-href"] == "uri", "an empty href was not a URI")
		ok(kinds["query-fragment"] == "uri", "a fragment on another"+
			" document was not a URI")
		ok(kinds["one-line"] == "uri", "an ordinary link was not a URI")
	}

	// ----------------------------- and what a browser cannot be asked
	//
	// §12.5.2 wants a /Rect `specifying the lower-left x, lower-left y,
	// upper-right x, and upper-right y`, so a fragment measured from its
	// own far corner names the same rectangle as one measured from its
	// near corner. NO BROWSER WILL EVER HAND OVER A NEGATIVE WIDTH, which
	// is exactly why the module has to decide what one means.
	{
		wrong := 0
		back := port.NewCells()
		for x := int32(-8000); x <= 20000; x += 1373 {
			for y := int32(-8000); y <= 20000; y += 1117 {
				for w := int32(-4000); w <= 4000; w += 917 {
					for h := int32(-4000); h <= 4000; h += 811 {
						link.LkFlip(out, x, y, w, h, pageH)
						// Normalised: the first corner is the lower left.
						if port.CellsAt(out, 0) > port.CellsAt(out, 2) ||
							port.CellsAt(out, 1) > port.CellsAt(out, 3) {
							wrong++
						}
						// And the same rectangle from the other corner.
						link.LkFlip(back, x+w, y+h, -w, -h, pageH)
						for i := int32(0); i < 4; i++ {
							if port.CellsAt(out, i) != port.CellsAt(back, i) {
								wrong++
							}
						}
					}
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a rectangle was not normalised %d"+
			" times", wrong))
	}

	// AND THE FLIP IS ITS OWN INVERSE. Turning a rectangle into the file's
	// frame and back gives the rectangle -- which is the one property that
	// makes it safe for a writer to do it once and a reader to undo it.
	{
		wrong := 0
		for y := int32(-5000); y <= 25000; y += 941 {
			for h := int32(0); h <= 9000; h += 757 {
				link.LkFlip(out, 100, y, 200, h, pageH)
				top := pageH - port.CellsAt(out, 3)
				bottom := pageH - port.CellsAt(out, 1)
				if top != y || bottom != y+h {
					wrong++
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("the flip did not undo itself %d times",
			wrong))
	}

	// A TAPE THAT IS NOT A WHOLE NUMBER OF FRAGMENTS IS NOT READ PAST ITS
	// END, and an empty one gives no annotations rather than one of
	// nothing.
	{
		frags := port.NewCells()
		link.LkRects(out, frags, pageH)
		empty := port.CellsLen(out) == 0
		for _, v := range []int32{100, 200, 300, 400, 500, 600} {
			port.CellsPush(frags, v)
		}
		link.LkRects(out, frags, pageH)
		ok(empty && port.CellsLen(out) == 4,
			fmt.Sprintf("a partial fragment was read, giving %d numbers",
				port.CellsLen(out)))
		// And many fragments give many rectangles, each the flip of its
		// own -- INCLUDING THE ONES MEASURED FROM THEIR FAR CORNER, which
		// is the same normalising the single flip does and has to be the
		// same code path's business, not a second one's.
		port.CellsDrop(frags, 0)
		for k := int32(0); k < 7; k++ {
			w, h := int32(300), int32(400)
			x, y := k*100, k*200
			if k%2 == 1 {
				x, y, w, h = x+w, y+h, -w, -h
			}
			port.CellsPush(frags, x)
			port.CellsPush(frags, y)
			port.CellsPush(frags, w)
			port.CellsPush(frags, h)
		}
		link.LkRects(out, frags, pageH)
		same := port.CellsLen(out) == 28
		one := port.NewCells()
		for k := int32(0); k < 7; k++ {
			w, h := int32(300), int32(400)
			x, y := k*100, k*200
			if k%2 == 1 {
				x, y, w, h = x+w, y+h, -w, -h
			}
			link.LkFlip(one, x, y, w, h, pageH)
			for i := int32(0); i < 4; i++ {
				if port.CellsAt(out, k*4+i) != port.CellsAt(one, i) {
					same = false
				}
			}
		}
		ok(same, "a list of fragments did not give each one's own rectangle")
	}

	// ------------------------------------------ the dictionary (D759)
	//
	// ISO 32000-1 §12.5.2's Table 164 for the common entries, and the corpus
	// for the two targets Chrome writes. The bytes are compared whole, because
	// a dictionary is bytes and a reader that accepted a different spelling
	// would still be reading a different file.
	bytesOf := func(cs *port.Cells) string {
		out := make([]byte, 0, port.CellsLen(cs))
		for i := int32(0); i < port.CellsLen(cs); i++ {
			out = append(out, byte(port.CellsAt(cs, i)))
		}
		return string(out)
	}
	cellsOf := func(str string) *port.Cells {
		c := port.NewCells()
		for _, b := range []byte(str) {
			port.CellsPush(c, int32(b))
		}
		return c
	}
	rect := func(a, b, c, d int32) *port.Cells {
		out := port.NewCells()
		port.CellsPush(out, a)
		port.CellsPush(out, b)
		port.CellsPush(out, c)
		port.CellsPush(out, d)
		return out
	}
	{
		// A LAYOUT UNIT IS 3/256 OF A PDF UNIT, exactly: a point is 1/72 inch
		// and a CSS pixel 1/96, so a pixel is three quarters of a unit and a
		// sixty-fourth of a pixel is 3/256. 64 units is one pixel is 0.75.
		out := port.NewCells()
		link.LkNumber(out, 64)
		ok(bytesOf(out) == "0.75", "one pixel is not 0.75 user space units")
		out = port.NewCells()
		link.LkNumber(out, 1)
		ok(bytesOf(out) == "0.01171875",
			"one layout unit is not 3/256 of a unit")
		out = port.NewCells()
		link.LkNumber(out, 4096)
		ok(bytesOf(out) == "48", "sixty-four pixels are not 48 units")
		out = port.NewCells()
		link.LkNumber(out, 0)
		ok(bytesOf(out) == "0", "nothing is not nothing")
		// AND THE CORPUS'S OWN NUMBERS LAND WHOLE OR ON A QUARTER, which is
		// what 3/256 of a 64th means for a browser's pixel grid.
		out = port.NewCells()
		link.LkNumber(out, 2560)
		ok(bytesOf(out) == "30", "the corpus's x0 is not 30 units")
	}
	{
		out := port.NewCells()
		link.LkAnnot(out, rect(2560, 4224, 8704, 5440), link.LkUri(),
			cellsOf("https://example.com/a"))
		want := "<</Type /Annot /Subtype /Link /Rect [30 49.5 102 63.75]" +
			" /Border [0 0 0] /A <</S /URI /URI (https://example.com/a)>>>>"
		ok(bytesOf(out) == want,
			fmt.Sprintf("a URI annotation wrote\n      %s\n      %s",
				bytesOf(out), want))
	}
	{
		out := port.NewCells()
		link.LkAnnot(out, rect(2560, 4224, 7488, 5440), link.LkDest(),
			cellsOf("target"))
		want := "<</Type /Annot /Subtype /Link /Rect [30 49.5 87.75 63.75]" +
			" /Border [0 0 0] /Dest /target>>"
		ok(bytesOf(out) == want,
			fmt.Sprintf("a destination annotation wrote\n      %s\n      %s",
				bytesOf(out), want))
	}
	{
		// A URI WITH A PARENTHESIS IN IT IS A STRING AND IS ESCAPED, which is
		// `pw-string`'s job and is why the target is not written as a run of
		// bytes: a URI is data and every PDF string rule applies to it.
		out := port.NewCells()
		link.LkAnnot(out, rect(0, 0, 64, 64), link.LkUri(),
			cellsOf("https://example.com/a(b)"))
		ok(strings.Contains(bytesOf(out), `(https://example.com/a\(b\))`),
			"a parenthesis in a URI was not escaped: "+bytesOf(out))
	}
	{
		// AND A DESTINATION NAME WITH A SPACE IS A NAME AND IS ESCAPED TOO,
		// the other writer and the other rule -- #20 and not a backslash.
		out := port.NewCells()
		link.LkAnnot(out, rect(0, 0, 64, 64), link.LkDest(), cellsOf("a b"))
		ok(strings.Contains(bytesOf(out), "/a#20b"),
			"a space in a destination name was not escaped: "+bytesOf(out))
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  link: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
