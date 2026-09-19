// Where does an absolutely positioned box go?
//
// CSS 2.1 §10.3.7 and §10.6.4 -- one constraint with nine terms, four of
// which may be `auto`, and a ladder six rules deep that the specification
// numbers. THE SIX ARE A PARTITION on which of the three is missing, so the
// gate's job is partly to show that exactly one applies: every case here
// names its rule in a comment and no case reaches two.
//
// The expected answers are the specification's sentences turned into
// arithmetic. There is no second implementation to compare against, so the
// ladder is also written out a second time in Go -- two readers by one hand
// can be wrong together, and this file says so; what it catches is a kin bug
// the Go does not share and a slip in either.
//
// AND THE CONSTRAINT ITSELF IS CHECKED ON EVERY ANSWER, which is the one
// claim that is independent of all six rules: whatever the ladder did, the
// nine terms have to add up to the containing block.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/positioned"
	"nome/port"
)

var auto = positioned.PoAuto()

type row struct {
	inline                      bool
	avail, bs, ps, pe, be       int32
	size, start, end            int32
	ms, me                      int32
	hypo, minc, maxc, content   int32
	rtl                         int32
	want                        [5]int32
	line                        int
}

// secondInline is §10.3.7 written out a second time.
func secondInline(r row) [5]int32 {
	frame := r.bs + r.ps + r.pe + r.be
	w, s, e, ms, me := r.size, r.start, r.end, r.ms, r.me
	stf := func(available int32) int32 {
		v := available
		if v < r.minc {
			v = r.minc
		}
		if v > r.maxc {
			v = r.maxc
		}
		return v
	}
	if s == auto && w == auto && e == auto {
		if ms == auto {
			ms = 0
		}
		if me == auto {
			me = 0
		}
		if r.rtl == 1 {
			e = r.hypo
		} else {
			s = r.hypo
		}
	}
	if s != auto && w != auto && e != auto {
		rest := r.avail - (s + e) - (frame + w)
		switch {
		case ms == auto && me == auto:
			if rest < 0 {
				if r.rtl == 1 {
					me, ms = 0, rest
				} else {
					ms, me = 0, rest
				}
			} else {
				ms, me = rest/2, rest-rest/2
			}
		case ms == auto:
			ms = rest - me
		case me == auto:
			me = rest - ms
		default:
			if r.rtl == 1 {
				s = r.avail - (ms + me) - (frame + w + e)
			} else {
				e = r.avail - (ms + me) - (frame + w + s)
			}
		}
		return [5]int32{s, w, e, ms, me}
	}
	if ms == auto {
		ms = 0
	}
	if me == auto {
		me = 0
	}
	fixed := ms + me + frame
	switch {
	case s == auto && w == auto:
		w = stf(r.avail - (fixed + e))
		s = r.avail - (fixed + w + e)
	case s == auto && e == auto:
		if r.rtl == 1 {
			e = r.hypo
			s = r.avail - (fixed + w + e)
		} else {
			s = r.hypo
			e = r.avail - (fixed + w + s)
		}
	case w == auto && e == auto:
		w = stf(r.avail - (fixed + s))
		e = r.avail - (fixed + w + s)
	case s == auto:
		s = r.avail - (fixed + w + e)
	case w == auto:
		w = r.avail - (fixed + s + e)
	default:
		e = r.avail - (fixed + w + s)
	}
	return [5]int32{s, w, e, ms, me}
}

// secondBlock is §10.6.4 written out a second time.
func secondBlock(r row) [5]int32 {
	frame := r.bs + r.ps + r.pe + r.be
	h, s, e, ms, me := r.size, r.start, r.end, r.ms, r.me
	if s == auto && h == auto && e == auto {
		s = r.hypo
	}
	if s != auto && h != auto && e != auto {
		rest := r.avail - (s + e) - (frame + h)
		switch {
		case ms == auto && me == auto:
			ms, me = rest/2, rest-rest/2
		case ms == auto:
			ms = rest - me
		case me == auto:
			me = rest - ms
		default:
			e = r.avail - (ms + me) - (frame + h + s)
		}
		return [5]int32{s, h, e, ms, me}
	}
	if ms == auto {
		ms = 0
	}
	if me == auto {
		me = 0
	}
	fixed := ms + me + frame
	switch {
	case s == auto && h == auto:
		h = r.content
		s = r.avail - (fixed + h + e)
	case s == auto && e == auto:
		s = r.hypo
		e = r.avail - (fixed + h + s)
	case h == auto && e == auto:
		h = r.content
		e = r.avail - (fixed + h + s)
	case s == auto:
		s = r.avail - (fixed + h + e)
	case h == auto:
		h = r.avail - (fixed + s + e)
	default:
		e = r.avail - (fixed + h + s)
	}
	return [5]int32{s, h, e, ms, me}
}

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

	path := filepath.Join(repo, "test", "positioned", "boxes.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var rows []row
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		num := func(t string) int32 {
			if t == "auto" {
				return auto
			}
			v, err := strconv.Atoi(t)
			if err != nil {
				fmt.Printf("  FAIL %s:%d: %q is not a number\n", path, n, t)
				os.Exit(1)
			}
			return int32(v)
		}
		switch f[0] {
		case "inline":
			if len(f) != 15 {
				fmt.Printf("  FAIL %s:%d: inline wants fourteen fields\n",
					path, n)
				os.Exit(1)
			}
			rtl := int32(0)
			if f[14] == "rtl" {
				rtl = 1
			} else if f[14] != "ltr" {
				fmt.Printf("  FAIL %s:%d: %q is not a direction\n", path, n,
					f[14])
				os.Exit(1)
			}
			rows = append(rows, row{inline: true, avail: num(f[1]),
				bs: num(f[2]), ps: num(f[3]), pe: num(f[4]), be: num(f[5]),
				size: num(f[6]), start: num(f[7]), end: num(f[8]),
				ms: num(f[9]), me: num(f[10]), hypo: num(f[11]),
				minc: num(f[12]), maxc: num(f[13]), rtl: rtl, line: n})
		case "block":
			if len(f) != 13 {
				fmt.Printf("  FAIL %s:%d: block wants twelve fields\n",
					path, n)
				os.Exit(1)
			}
			rows = append(rows, row{avail: num(f[1]), bs: num(f[2]),
				ps: num(f[3]), pe: num(f[4]), be: num(f[5]), size: num(f[6]),
				start: num(f[7]), end: num(f[8]), ms: num(f[9]),
				me: num(f[10]), hypo: num(f[11]), content: num(f[12]),
				line: n})
		case "->":
			if len(rows) == 0 {
				fmt.Printf("  FAIL %s:%d: an answer with no box\n", path, n)
				os.Exit(1)
			}
			r := &rows[len(rows)-1]
			for i := 0; i < 5; i++ {
				r.want[i] = num(f[i+1])
			}
		default:
			fmt.Printf("  FAIL %s:%d: %q is not a keyword\n", path, n, f[0])
			os.Exit(1)
		}
	}
	fh.Close()

	out := port.NewCells()
	inlines, blocks := 0, 0
	for _, r := range rows {
		var second [5]int32
		if r.inline {
			positioned.PoInline(r.avail, r.bs, r.ps, r.pe, r.be, r.size,
				r.start, r.end, r.ms, r.me, r.hypo, r.minc, r.maxc, r.rtl,
				out)
			second = secondInline(r)
			inlines++
		} else {
			positioned.PoBlock(r.avail, r.bs, r.ps, r.pe, r.be, r.size,
				r.start, r.end, r.ms, r.me, r.hypo, r.content, out)
			second = secondBlock(r)
			blocks++
		}
		got := [5]int32{positioned.PoStart(out), positioned.PoSize(out),
			positioned.PoEnd(out), positioned.PoMarginStart(out),
			positioned.PoMarginEnd(out)}
		if got != r.want {
			note(fmt.Sprintf("line %d: %v, the corpus says %v", r.line, got,
				r.want))
			continue
		}
		pass++
		if got != second {
			note(fmt.Sprintf("line %d: %v, the harness says %v", r.line, got,
				second))
			continue
		}
		pass++

		// THE CONSTRAINT, which is the one claim independent of all six
		// rules: `left + margin-left + border-left + padding-left + width +
		// padding-right + border-right + margin-right + right = width of
		// containing block`.
		frame := r.bs + r.ps + r.pe + r.be
		if got[0]+got[3]+frame+got[1]+got[4]+got[2] != r.avail {
			note(fmt.Sprintf("line %d: %v does not sum to %d", r.line, got,
				r.avail))
			continue
		}
		pass++

		// AND NOTHING COMES BACK `auto`. Every one of the five is resolved
		// by the time the ladder ends, whichever rung it took.
		bad := false
		for i, v := range got {
			if v == auto {
				note(fmt.Sprintf("line %d: field %d is still auto", r.line,
					i))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++
	}

	// SHRINK-TO-FIT IS A CLAMP AND CLAMPS COMPOSE, so it is asked directly
	// over a range rather than only through the two rules that use it:
	// min(max(minimum, available), preferred) for every ordering of the
	// three.
	for _, c := range []struct{ a, mn, mx, want int32 }{
		{500, 100, 300, 300},  // more room than the content wants
		{200, 100, 300, 200},  // between the two
		{50, 100, 300, 100},   // less room than the content needs
		{50, 300, 100, 100},   // a minimum above the maximum: the max wins
		{0, 0, 0, 0},
		{-20, 0, 300, 0},      // no room at all
	} {
		if got := positioned.PoShrinkToFit(c.a, c.mn, c.mx); got != c.want {
			note(fmt.Sprintf("shrink-to-fit(%d, %d, %d) is %d and should be "+
				"%d", c.a, c.mn, c.mx, got, c.want))
			continue
		}
		pass++
	}

	// AND `auto` IS OUTSIDE THE RANGE A LENGTH CAN TAKE, which is the whole
	// reason it is not -1: a box at `left: -1` must not be read as one at
	// `left: auto`.
	if auto > -1000000000 {
		note(fmt.Sprintf("the auto sentinel is %d, which a length could "+
			"reach", auto))
	} else {
		pass++
	}

	fmt.Printf("  %d inline boxes, %d block boxes\n", inlines, blocks)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  positioned: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
