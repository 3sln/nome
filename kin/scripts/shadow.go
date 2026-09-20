// Does a box-shadow fall where a browser puts it?
//
// css-backgrounds-3 §6.1.1, vendored at
// test/background/css-backgrounds-3.html. The corpus is
// `test/shadow/shapes.txt`, written OFFLINE by kin/scripts/shadowcorpus.py
// out of Chrome's own printed paths -- SPEC §9.3 keeps Chromium out of the
// runtime, so the file is committed and this never looks for a browser.
//
// EVERY SHADOW IN IT HAS A BLUR OF ZERO, which is what makes it a shape:
// §6.1.2's blur is a Gaussian over the pixels of the shape §6.1.1 defines,
// and a blurred shadow prints as a bitmap with no geometry left in it.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/port"
	"nome/radius"
	"nome/shadow"
)

type shot struct {
	name           string
	x, y, w, h     int32
	border         [4]int32
	radii          [8]int32
	dx, dy, spread int32
	inset          int32
	shape          [4]int32
	want           [8]int32
	line           int
}

var corners = []string{"the top left across", "the top left down",
	"the top right across", "the top right down",
	"the bottom right across", "the bottom right down",
	"the bottom left across", "the bottom left down"}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		note(what)
	}

	path := filepath.Join(repo, "test", "shadow", "shapes.txt")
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
		// case n box x y w h border t r b l radius r*8 shadow dx dy s i
		// -> shape x y w h radius r*8
		if len(f) != 41 || f[0] != "case" || f[26] != "->" {
			fmt.Printf("  FAIL %s:%d: %d fields, not 41\n", path, n, len(f))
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
		one := shot{name: f[1], line: n, x: iv(3), y: iv(4), w: iv(5),
			h: iv(6), dx: iv(22), dy: iv(23), spread: iv(24), inset: iv(25)}
		for i := 0; i < 4; i++ {
			one.border[i] = iv(8 + i)
		}
		for i := 0; i < 8; i++ {
			one.radii[i] = iv(13 + i)
		}
		for i := 0; i < 4; i++ {
			one.shape[i] = iv(28 + i)
		}
		for i := 0; i < 8; i++ {
			one.want[i] = iv(33 + i)
		}
		shots = append(shots, one)
	}

	in, out := port.NewCells(), port.NewCells()
	worst := 0
	for _, s := range shots {
		// An inner shadow is cast from the PADDING box, so the caller
		// steps the box and its corners in by the border first. §6.1.1
		// says which box each kind starts from and nothing else does.
		x, y, w, h := s.x, s.y, s.w, s.h
		port.CellsDrop(in, 0)
		for _, v := range s.radii {
			port.CellsPush(in, v)
		}
		if s.inset == 1 {
			x += s.border[3]
			y += s.border[0]
			w -= s.border[1] + s.border[3]
			h -= s.border[0] + s.border[2]
			radius.RdStep(out, in, s.border[0], s.border[1], s.border[2],
				s.border[3])
			port.CellsDrop(in, 0)
			for i := int32(0); i < 8; i++ {
				port.CellsPush(in, port.CellsAt(out, i))
			}
		}
		shadow.ShShape(out, in, x, y, w, h, s.dx, s.dy, s.spread, s.inset)
		bad := ""
		say := func(what string, mine, theirs int32) {
			if bad == "" {
				bad = fmt.Sprintf("%s: %s is %d and Chrome says %d", s.name,
					what, mine, theirs)
			}
		}
		for i, what := range []string{"the left edge", "the top edge",
			"the width", "the height"} {
			got := port.CellsAt(out, int32(i))
			d := int(got - s.shape[i])
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
			if d > 2 {
				say(what, got, s.shape[i])
			}
		}
		for i := 0; i < 8; i++ {
			if s.want[i] < 0 {
				continue
			}
			got := port.CellsAt(out, int32(4+i))
			d := int(got - s.want[i])
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
			if d > 2 {
				say(corners[i], got, s.want[i])
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d shadows against Chrome, worst difference %d units\n",
		len(shots), worst)

	// ----------------------------- and what a browser cannot be asked
	//
	// §6.1.1's cubic, at the three points the sentence itself names.
	{
		// `If the border radius is 10px and the spread distance is 20px
		// (r = .5), the corner radius of the shadow shape will be 10px +
		// 20px x (1 + (.5 - 1)^3) = 27.5px.` In layout units: 640 and
		// 1280 give 1760.
		ok(radius.RdGrow(640, 1280) == 1760,
			fmt.Sprintf("the specification's own example gives %d and not"+
				" 1760", radius.RdGrow(640, 1280)))
		// `In order to create a sharper corner when the border radius is
		// small`: at nothing, nothing.
		square, meet, grows := 0, 0, 0
		for a := int32(0); a <= 20000; a += 137 {
			if radius.RdGrow(0, a) != 0 {
				square++
			}
			// And where the radius equals the amount the two branches
			// meet, which is the `continuity` the sentence claims.
			if radius.RdGrow(a, a) != 2*a {
				meet++
			}
		}
		for r := int32(0); r <= 20000; r += 373 {
			for a := int32(1); a <= 20000; a += 1571 {
				got := radius.RdGrow(r, a)
				// A grown radius is bigger than it was and never bigger
				// than adding the whole amount.
				if got < r || got > r+a {
					grows++
				}
			}
		}
		ok(square == 0, fmt.Sprintf("a square corner was rounded by a"+
			" spread %d times", square))
		ok(meet == 0, fmt.Sprintf("the two branches did not meet %d times",
			meet))
		ok(grows == 0, fmt.Sprintf("a grown radius left its bounds %d"+
			" times", grows))
	}

	// AND THE CUBIC IS THE SAME RULE WHICHEVER SIDE ASKED. §6.1.1 states it
	// for a positive spread on an outer shadow and again in a parenthesis
	// for a negative one on an inner shadow, and those are the two cases
	// where the shape GROWS. Chrome does not follow the second -- it
	// squares the corner, which `shapes.txt` records and does not expect --
	// so this is what holds the sentence in place.
	{
		apart := 0
		for r := int32(0); r <= 12000; r += 373 {
			for d := int32(0); d <= 12000; d += 971 {
				if shadow.ShRadius(r, d) != radius.RdGrow(r, d) {
					apart++
				}
				if shadow.ShRadius(r, -d) != radius.RdInner(r, d) {
					apart++
				}
			}
		}
		ok(apart == 0, fmt.Sprintf("growing and shrinking a corner are not"+
			" the two rules named, in %d cases", apart))
	}

	// §6.1.1: `flooring the resulting width/height at zero`. A spread that
	// eats more than the box leaves nothing, not a negative.
	{
		empty, moved := 0, 0
		port.CellsDrop(in, 0)
		for i := 0; i < 8; i++ {
			port.CellsPush(in, 1280)
		}
		for s := int32(0); s <= 40000; s += 617 {
			shadow.ShShape(out, in, 3840, 3840, 12864, 7872, 0, 0, s,
				shadow.ShInset())
			if port.CellsAt(out, 2) < 0 || port.CellsAt(out, 3) < 0 {
				empty++
			}
			// AND THE CORNER IT IS ANCHORED AT IS STILL WHERE THE
			// INSETTING PUT IT, because a caller clipping against an
			// empty rectangle still needs to know where it is.
			if port.CellsAt(out, 0) != 3840+s {
				moved++
			}
		}
		ok(empty == 0, fmt.Sprintf("a shadow came back with a negative"+
			" size %d times", empty))
		ok(moved == 0, fmt.Sprintf("an emptied shadow lost its corner %d"+
			" times", moved))
	}

	// AND A SHAPE IS TWELVE NUMBERS: four for the rectangle and eight for
	// the corners.
	{
		port.CellsDrop(in, 0)
		for i := 0; i < 8; i++ {
			port.CellsPush(in, 640)
		}
		shadow.ShShape(out, in, 0, 0, 12864, 7872, 0, 0, 0, shadow.ShOuter())
		twelve := port.CellsLen(out) == 12
		port.CellsDrop(in, 0)
		port.CellsPush(in, 640)
		shadow.ShShape(out, in, 0, 0, 12864, 7872, 0, 0, 0, shadow.ShOuter())
		ok(twelve && port.CellsLen(out) == 0,
			"a shadow did not come back as twelve numbers, or a short"+
				" input as none")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  shadow: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
