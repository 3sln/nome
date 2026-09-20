// Are a rounded box's corners the ones a browser draws?
//
// css-backgrounds-3 §4.1, §4.2 and §4.5, vendored at
// test/background/css-backgrounds-3.html. The corpus is
// `test/radius/corners.txt`, written OFFLINE by kin/scripts/radiuscorpus.py
// out of Chrome's own printed paths -- SPEC §9.3 keeps Chromium out of the
// runtime, so the file is committed and this never looks for a browser.
//
// TWO LAYOUT UNITS OF SLACK, which is what reading a radius off a path
// costs: Chrome writes its coordinates as decimals and truncates its own
// arithmetic into the same 64ths this rounds into. A wrong rule here is
// whole pixels -- the mutation pass moved corners by 5 to 200 of them.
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
)

type shot struct {
	name   string
	w, h   int32
	edge   int32
	border [4]int32
	spec   [16]int32
	want   [8]int32
	line   int
}

var names = []string{"the top left across", "the top left down",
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

	path := filepath.Join(repo, "test", "radius", "corners.txt")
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
		if len(f) != 39 || f[0] != "case" || f[29] != "->" {
			fmt.Printf("  FAIL %s:%d: %d fields, not 39\n", path, n, len(f))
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
		one := shot{name: f[1], line: n, w: iv(3), h: iv(4), edge: iv(6)}
		for i := 0; i < 4; i++ {
			one.border[i] = iv(8 + i)
		}
		for i := 0; i < 16; i++ {
			one.spec[i] = iv(13 + i)
		}
		for i := 0; i < 8; i++ {
			one.want[i] = iv(31 + i)
		}
		shots = append(shots, one)
	}

	in, out := port.NewCells(), port.NewCells()
	worst := 0
	for _, s := range shots {
		port.CellsDrop(in, 0)
		for _, v := range s.spec {
			port.CellsPush(in, v)
		}
		radius.RdUsed(out, in, s.w, s.h)
		if s.edge == 1 {
			port.CellsDrop(in, 0)
			for i := int32(0); i < 8; i++ {
				port.CellsPush(in, port.CellsAt(out, i))
			}
			radius.RdStep(out, in, s.border[0], s.border[1], s.border[2],
				s.border[3])
		}
		bad := ""
		for i := 0; i < 8; i++ {
			// A -1 is a side where two arcs met, so the path cannot say
			// how it was divided between them.
			if s.want[i] < 0 {
				continue
			}
			d := int(port.CellsAt(out, int32(i)) - s.want[i])
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
			if d > 2 && bad == "" {
				bad = fmt.Sprintf("%s: %s is %d and Chrome says %d", s.name,
					names[i], port.CellsAt(out, int32(i)), s.want[i])
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d boxes against Chrome, worst difference %d units\n",
		len(shots), worst)

	// ----------------------------- and what a browser cannot be asked
	//
	// §4.5 is three claims about every box, and a corpus of twenty-one
	// cannot be all of them.
	{
		held, room, spare, again := 0, 0, 0, 0
		for _, r := range [][8]int32{
			{2560, 2560, 2560, 2560, 2560, 2560, 2560, 2560},
			{1280, 1280, 3200, 3200, 5120, 5120, 640, 640},
			{12800, 9600, 1920, 1280, 5760, 3840, 320, 2880},
			{16640, 16640, 16640, 16640, 16640, 16640, 16640, 16640},
			{18560, 1920, 18560, 1920, 768, 768, 768, 768},
			{0, 0, 5760, 5760, 0, 0, 0, 0},
			{1, 1, 1, 1, 1, 1, 1, 1},
		} {
			for w := int32(64); w <= 400*64; w += 1601 {
				for h := int32(64); h <= 300*64; h += 2003 {
					port.CellsDrop(in, 0)
					for _, v := range r {
						port.CellsPush(in, 0)
						port.CellsPush(in, v)
					}
					radius.RdUsed(out, in, w, h)
					var got [8]int32
					for i := 0; i < 8; i++ {
						got[i] = port.CellsAt(out, int32(i))
					}
					// `Corner curves must not overlap`, which is what the
					// whole rule is for: after it, the two radii on a side
					// fit in the side.
					if got[0]+got[2] > w+2 || got[6]+got[4] > w+2 ||
						got[1]+got[7] > h+2 || got[3]+got[5] > h+2 {
						room++
					}
					// A reduction only ever reduces.
					for i := 0; i < 8; i++ {
						if got[i] > r[i] {
							held++
						}
					}
					// `ALL corner radii are reduced by multiplying them by
					// f` -- one factor, so the ratio between any two is
					// kept. A rule that fixed each side on its own would
					// break this and nothing else.
					for i := 0; i < 8; i++ {
						for j := 0; j < 8; j++ {
							lhs := int64(got[i]) * int64(r[j])
							rhs := int64(got[j]) * int64(r[i])
							d := lhs - rhs
							if d < 0 {
								d = -d
							}
							// One rounding in each of the two products.
							if d > int64(r[i]+r[j]) {
								spare++
							}
						}
					}
					// AND THE USED RADII ARE THEMSELVES USED RADII: they
					// no longer overlap, so asking again changes nothing.
					port.CellsDrop(in, 0)
					for i := 0; i < 8; i++ {
						port.CellsPush(in, 0)
						port.CellsPush(in, got[i])
					}
					radius.RdUsed(out, in, w, h)
					for i := 0; i < 8; i++ {
						if port.CellsAt(out, int32(i)) != got[i] {
							again++
						}
					}
				}
			}
		}
		ok(room == 0, fmt.Sprintf("two radii still overran their side in"+
			" %d cases", room))
		ok(held == 0, fmt.Sprintf("a radius grew in %d cases", held))
		ok(spare == 0, fmt.Sprintf("the eight radii were not scaled by one"+
			" factor in %d pairs", spare))
		ok(again == 0, fmt.Sprintf("reducing an already reduced box moved"+
			" %d radii", again))
	}

	// §4.1's percentages are `of the corresponding dimension of the border
	// box` -- the width for a horizontal radius and the height for a
	// vertical one, which on an oblong is the difference between an
	// ellipse and a circle.
	{
		wrong := 0
		for w := int32(64); w <= 400*64; w += 1601 {
			for h := int32(64); h <= 300*64; h += 2003 {
				port.CellsDrop(in, 0)
				for i := 0; i < 8; i++ {
					port.CellsPush(in, radius.RdPercent())
					port.CellsPush(in, 1000)
				}
				radius.RdUsed(out, in, w, h)
				// A tenth, rounded half away from zero, which is
				// SPEC §7's one rounding rule and not this test's.
				for i := 0; i < 8; i += 2 {
					if port.CellsAt(out, int32(i)) != (2*w+10)/20 ||
						port.CellsAt(out, int32(i+1)) != (2*h+10)/20 {
						wrong++
					}
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a tenth of the box was not a tenth of"+
			" the right side, %d times", wrong))
	}

	// §4.2's step inwards is a subtraction `floored at zero`, and the
	// thickness each radius loses is its OWN side's.
	{
		floored, kept := 0, 0
		for r := int32(0); r <= 20000; r += 373 {
			for t := int32(0); t <= 4000; t += 271 {
				got := radius.RdInner(r, t)
				if got < 0 {
					floored++
				}
				if r-t > 0 && got != r-t {
					kept++
				}
				if r-t <= 0 && got != 0 {
					floored++
				}
			}
		}
		ok(floored == 0, fmt.Sprintf("an inner radius went below nothing"+
			" %d times", floored))
		ok(kept == 0, fmt.Sprintf("an inner radius was not the difference"+
			" %d times", kept))
	}

	// AND EIGHT NUMBERS COME BACK, always -- unless the caller gave fewer
	// than sixteen, which is not a box.
	{
		port.CellsDrop(in, 0)
		for i := 0; i < 16; i++ {
			port.CellsPush(in, 0)
		}
		radius.RdUsed(out, in, 19264, 12992)
		eight := port.CellsLen(out) == 8
		port.CellsDrop(in, 0)
		port.CellsPush(in, 0)
		radius.RdUsed(out, in, 19264, 12992)
		ok(eight && port.CellsLen(out) == 0,
			"a box did not come back as eight radii, or a short input as"+
				" none")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  radius: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
