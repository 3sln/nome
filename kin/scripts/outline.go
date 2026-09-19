// Does nome read the same outline out of `glyf` that fontTools does?
//
// `glyf` is the most decoded format in a font: coordinates are DELTAS, the
// flags that say how wide each delta is are RUN-LENGTH CODED, two of those
// flags mean different things together than apart, and a composite glyph is
// a reference to other glyphs entirely. Every one of those is a place to be
// wrong in a way that still parses.
//
// So the expected points come from fontTools and not from nome (D244), and
// they come in two shapes: a DIGEST for every glyph of every font, which
// catches a difference anywhere, and the POINTS THEMSELVES for a few
// hundred, which say where it is.
//
// Then the same reader is pointed at damage: a `loca` that overruns, a
// glyph index past `maxp`, a repeat count that runs off the end. None of
// them may read outside the font.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/outline"
	"nome/port"
)

type want struct {
	font     string
	glyph    int
	contours int32
	n        int
	ends     []int32
	digest   int32
	pts      []int32 // x, y, on -- empty when only a digest was written
	refuses  int32   // 0 when the glyph must decode, else the error code
	line     int
}

const wentOutside = int32(-999)

func read(b []byte, g int32) (pts []int32, ends []int32, code int32) {
	p, e := port.NewCells(), port.NewCells()
	f := port.NewCells()
	xs, ys := port.NewCells(), port.NewCells()
	func() {
		defer func() {
			if r := recover(); r != nil {
				code = wentOutside
			}
		}()
		code = outline.OgOutline(b, g, p, e, f, xs, ys)
		for i := int32(0); i < port.CellsLen(p); i++ {
			pts = append(pts, port.CellsAt(p, i))
		}
		for i := int32(0); i < port.CellsLen(e); i++ {
			ends = append(ends, port.CellsAt(e, i))
		}
	}()
	return pts, ends, code
}

// The same accumulator the corpus generator runs, and the same one the
// identity probes use: h*31 + v, wrapped to a signed 32-bit integer.
func digest(pts []int32) int32 {
	h := int32(5381)
	for _, v := range pts {
		h = h*31 + v + 1
	}
	return h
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

	path := filepath.Join(repo, "test", "outline", "outlines.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var cases []*want
	index := map[string]*want{}
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		num := func(t string) int32 {
			v, _ := strconv.Atoi(t)
			return int32(v)
		}
		switch f[0] {
		case "digest":
			bar := 0
			for i, t := range f {
				if t == "|" {
					bar = i
				}
			}
			if bar == 0 {
				fmt.Printf("  FAIL %s:%d: no separator\n", path, n)
				os.Exit(1)
			}
			w := &want{font: f[1], glyph: int(num(f[2])),
				contours: num(f[3]), n: int(num(f[4])),
				digest: num(f[bar+1]), line: n}
			for _, t := range f[5:bar] {
				w.ends = append(w.ends, num(t))
			}
			cases = append(cases, w)
			index[fmt.Sprintf("%s/%d", w.font, w.glyph)] = w
		case "refuses":
			code := map[string]int32{
				"unsupported": outline.OgUnsupported(),
				"too-deep":    outline.OgTooDeep(),
			}[f[4]]
			if code == 0 {
				fmt.Printf("  FAIL %s:%d: %q is not a reason\n", path, n, f[4])
				os.Exit(1)
			}
			w := &want{font: f[1], glyph: int(num(f[2])),
				contours: num(f[3]), refuses: code, line: n}
			cases = append(cases, w)
			index[fmt.Sprintf("%s/%d", w.font, w.glyph)] = w
		case "points":
			w := index[fmt.Sprintf("%s/%s", f[1], f[2])]
			if w == nil {
				fmt.Printf("  FAIL %s:%d: points before digest\n", path, n)
				os.Exit(1)
			}
			for _, t := range f[3:] {
				w.pts = append(w.pts, num(t))
			}
		}
	}
	fh.Close()

	fonts := map[string][]byte{}
	var names []string
	for _, d := range []string{"fonts", "outline"} {
		more, _ := filepath.Glob(filepath.Join(repo, "test", d, "*.ttf"))
		names = append(names, more...)
	}
	sort.Strings(names)
	for _, p := range names {
		d, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		fonts[strings.TrimSuffix(filepath.Base(p), ".ttf")] = d
	}

	points, shapes, spelt := 0, 0, 0
	for _, w := range cases {
		b := fonts[w.font]
		if b == nil {
			note(fmt.Sprintf("%s: no such font", w.font))
			continue
		}
		// THE CONTOUR COUNT IS ITS OWN QUESTION, and a negative one is
		// what says a glyph is composite. It is read here rather than
		// inferred from the points, because a reader that got the sign
		// wrong would decode a composite's header as a contour count and
		// find a plausible number there.
		if got := outline.OgContourCount(b, int32(w.glyph)); got != w.contours {
			note(fmt.Sprintf("%s glyph %d (line %d): %d contours and "+
				"fontTools says %d", w.font, w.glyph, w.line, got,
				w.contours))
			continue
		}
		pass++

		pts, ends, code := read(b, int32(w.glyph))
		if code == wentOutside {
			note(fmt.Sprintf("%s glyph %d (line %d): read outside the font",
				w.font, w.glyph, w.line))
			continue
		}
		// AND THE ONES IT MUST REFUSE, which are refusals and not errors:
		// a scaled component and a chain nine composites deep are legal
		// OpenType, and answering them with a plausible outline would be
		// worse than answering with a code.
		if w.refuses != 0 {
			if code != w.refuses {
				note(fmt.Sprintf("%s glyph %d (line %d): error %d and "+
					"should be %d", w.font, w.glyph, w.line, code,
					w.refuses))
				continue
			}
			pass++
			continue
		}
		if code != outline.OgOk() {
			note(fmt.Sprintf("%s glyph %d (line %d): error %d",
				w.font, w.glyph, w.line, code))
			continue
		}
		if len(pts)/3 != w.n {
			note(fmt.Sprintf("%s glyph %d (line %d): %d points and "+
				"fontTools found %d", w.font, w.glyph, w.line, len(pts)/3,
				w.n))
			continue
		}
		if len(ends) != len(w.ends) {
			note(fmt.Sprintf("%s glyph %d (line %d): %d contours and "+
				"fontTools found %d", w.font, w.glyph, w.line, len(ends),
				len(w.ends)))
			continue
		}
		bad := -1
		for i := range ends {
			if ends[i] != w.ends[i] {
				bad = i
				break
			}
		}
		if bad >= 0 {
			note(fmt.Sprintf("%s glyph %d (line %d): contour %d ends at %d "+
				"and should end at %d", w.font, w.glyph, w.line, bad,
				ends[bad], w.ends[bad]))
			continue
		}
		if digest(pts) != w.digest {
			note(fmt.Sprintf("%s glyph %d (line %d): the digest is %d and "+
				"should be %d", w.font, w.glyph, w.line, digest(pts),
				w.digest))
			continue
		}
		pass++
		points += len(pts) / 3
		shapes++

		// AND THE POINTS THEMSELVES where the corpus wrote them out, which
		// is what turns "this glyph is wrong" into "this coordinate is".
		if len(w.pts) > 0 {
			if len(w.pts) != len(pts) {
				note(fmt.Sprintf("%s glyph %d (line %d): %d numbers and "+
					"the corpus has %d", w.font, w.glyph, w.line, len(pts),
					len(w.pts)))
				continue
			}
			at := -1
			for i := range pts {
				if pts[i] != w.pts[i] {
					at = i
					break
				}
			}
			if at >= 0 {
				what := []string{"x", "y", "on-curve"}[at%3]
				note(fmt.Sprintf("%s glyph %d (line %d): point %d's %s is "+
					"%d and should be %d", w.font, w.glyph, w.line, at/3,
					what, pts[at], w.pts[at]))
				continue
			}
			pass++
			spelt++
		}
	}

	// AND THE ACCESSORS SAY THE SAME THING AS THE ARENA, which is the
	// difference between a layout that reads a point and one that reads the
	// cell next to it.
	if b := fonts["SubsetLatin"]; b != nil {
		p, e := port.NewCells(), port.NewCells()
		f := port.NewCells()
		xs, ys := port.NewCells(), port.NewCells()
		bad := 0
		for g := int32(0); g < 40; g++ {
			if outline.OgOutline(b, g, p, e, f, xs, ys) != outline.OgOk() {
				bad++
				continue
			}
			n := outline.OgPointCount(p)
			if n != port.CellsLen(p)/3 {
				bad++
				break
			}
			for i := int32(0); i < n; i++ {
				if outline.OgX(p, i) != port.CellsAt(p, i*3) ||
					outline.OgY(p, i) != port.CellsAt(p, i*3+1) ||
					outline.OgOnCurve(p, i) != port.CellsAt(p, i*3+2) {
					bad++
					break
				}
			}
		}
		if bad > 0 {
			note(fmt.Sprintf("the accessors disagree with the arena on %d "+
				"glyphs", bad))
		} else {
			pass++
		}
	}

	// AND A HOSTILE FONT. Every one of these is a real file with one number
	// changed, so the reader is refusing THAT number rather than refusing a
	// file it cannot make sense of at all.
	b := append([]byte(nil), fonts["SubsetLatin"]...)
	if len(b) > 0 {
		// a glyph index past maxp
		if _, _, code := read(b, 1 << 20); code != outline.OgBadGlyph() {
			note(fmt.Sprintf("a glyph past maxp gave error %d and should "+
				"give %d", code, outline.OgBadGlyph()))
		} else {
			pass++
		}
		if _, _, code := read(b, -1); code != outline.OgBadGlyph() {
			note(fmt.Sprintf("glyph -1 gave error %d and should give %d",
				code, outline.OgBadGlyph()))
		} else {
			pass++
		}
		// a font with no glyf at all: every table tag scrambled
		none := append([]byte(nil), b...)
		n := int(none[4])<<8 | int(none[5])
		for i := 0; i < n; i++ {
			none[12+i*16] = 'z'
		}
		if _, _, code := read(none, 3); code != outline.OgNoGlyf() {
			note(fmt.Sprintf("a font with no glyf gave error %d and should "+
				"give %d", code, outline.OgNoGlyf()))
		} else {
			pass++
		}
		// AND TRUNCATION AT EVERY LENGTH, which is the shape a hostile font
		// arrives in. Nothing may read outside the blob.
		cuts := 0
		for cut := 0; cut < len(b); cut += 37 {
			ok := true
			for g := int32(0); g < 20; g++ {
				if _, _, code := read(b[:cut], g); code == wentOutside {
					note(fmt.Sprintf("%d bytes, glyph %d: read outside the "+
						"font", cut, g))
					ok = false
					break
				}
			}
			if !ok {
				break
			}
			cuts++
		}
		if cuts == (len(b)+36)/37 {
			pass++
		}
	}

	fmt.Printf("  %d glyphs, %d points, %d with every coordinate written "+
		"out\n", shapes, points, spelt)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  outline: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
