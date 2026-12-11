// Does nome run a Type 2 charstring the way fontTools does?
//
// `nome.outline` reads points out of `glyf`. This RUNS A PROGRAM: an operand
// stack, subroutine calls into two different INDEXes with two different
// biases, an advance width hidden in front of the first operator with no flag
// to say it is there, and a hint mask whose length depends on how many stems
// were declared before it. Every one of those is a way to end up at the wrong
// byte and keep going.
//
// So the expected paths come from fontTools (D244), and the width is checked
// against `hmtx` -- a different table, filled in by a different part of the
// font -- because the two agreeing is the thing worth knowing.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/cff"
	"nome/port"
)

type want struct {
	font    string
	glyph   int
	width   int32
	segs    int
	hash    int32
	path    []int32
	refuses int32 // 0 when the glyph must draw, else the error code
	line    int
}

const wentOutside = int32(-999)

func digest(v []int32) int32 {
	h := int32(5381)
	for _, x := range v {
		h = h*31 + x + 1
	}
	return h
}

func run(b []byte, g int32) (flat []int32, width int32, code int32) {
	st := port.NewCells()
	segs, stack := port.NewCells(), port.NewCells()
	calls, cur := port.NewCells(), port.NewCells()
	func() {
		defer func() {
			if r := recover(); r != nil {
				code = wentOutside
			}
		}()
		if code = cff.CzOpen(b, st); code != cff.CzOk() {
			return
		}
		if code = cff.CzGlyph(b, st, g, segs, stack, calls, cur); code !=
			cff.CzOk() {
			return
		}
		for i := int32(0); i < port.CellsLen(segs); i++ {
			flat = append(flat, port.CellsAt(segs, i))
		}
		if port.CellsLen(cur) > 0 {
			width = port.CellsAt(cur, 0)
		}
	}()
	return flat, width, code
}

// cffAt finds the `CFF ` table in an sfnt directory, or -1.
func cffAt(b []byte) int {
	if len(b) < 12 {
		return -1
	}
	n := int(b[4])<<8 | int(b[5])
	for i := 0; i < n; i++ {
		r := 12 + i*16
		if r+16 > len(b) {
			return -1
		}
		if string(b[r:r+4]) == "CFF " {
			return int(b[r+8])<<24 | int(b[r+9])<<16 | int(b[r+10])<<8 |
				int(b[r+11])
		}
	}
	return -1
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

	dir := filepath.Join(repo, "test", "cff")
	fh, err := os.Open(filepath.Join(dir, "paths.txt"))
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
		case "glyph":
			bar := 0
			for i, t := range f {
				if t == "|" {
					bar = i
				}
			}
			w := &want{font: f[1], glyph: int(num(f[2])), width: num(f[3]),
				segs: int(num(f[4])), hash: num(f[bar+1]), line: n}
			cases = append(cases, w)
			index[fmt.Sprintf("%s/%d", w.font, w.glyph)] = w
		case "refuses":
			code := map[string]int32{
				"unsupported": cff.CzUnsupported(),
			}[f[3]]
			if code == 0 {
				fmt.Printf("  FAIL paths.txt:%d: %q is not a reason\n", n, f[3])
				os.Exit(1)
			}
			w := &want{font: f[1], glyph: int(num(f[2])), refuses: code,
				line: n}
			cases = append(cases, w)
			index[fmt.Sprintf("%s/%d", w.font, w.glyph)] = w
		case "path":
			w := index[fmt.Sprintf("%s/%s", f[1], f[2])]
			if w == nil {
				fmt.Printf("  FAIL paths.txt:%d: a path with no glyph\n", n)
				os.Exit(1)
			}
			for _, t := range f[3:] {
				w.path = append(w.path, num(t))
			}
		}
	}
	fh.Close()

	fonts := map[string][]byte{}
	names, _ := filepath.Glob(filepath.Join(dir, "*.otf"))
	// AND A CID-KEYED FONT (B16): a CJK pack face's Private DICTs are in
	// its FDArray, one a Font DICT, chosen per glyph by FDSelect.
	names = append(names, filepath.Join(dir, "..", "fonts", "NotoSansCJKjpEmphasis.otf"))
	sort.Strings(names)
	for _, p := range names {
		d, err := os.ReadFile(p)
		if err == nil {
			fonts[strings.TrimSuffix(filepath.Base(p), ".otf")] = d
		}
	}

	segs := 0
	for _, w := range cases {
		b := fonts[w.font]
		if b == nil {
			note(fmt.Sprintf("%s: no such font", w.font))
			continue
		}
		flat, width, code := run(b, int32(w.glyph))
		if code == wentOutside {
			note(fmt.Sprintf("%s glyph %d (line %d): read outside the font",
				w.font, w.glyph, w.line))
			continue
		}
		// THE ONES IT MUST REFUSE, which are decisions and not errors:
		// `seac` and a 16.16 operand are legal Type 2, and answering them
		// with a plausible path would be worse than answering with a code.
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
		if code != cff.CzOk() {
			note(fmt.Sprintf("%s glyph %d (line %d): error %d", w.font,
				w.glyph, w.line, code))
			continue
		}
		if len(flat)/7 != w.segs {
			note(fmt.Sprintf("%s glyph %d (line %d): %d segments and "+
				"fontTools drew %d", w.font, w.glyph, w.line, len(flat)/7,
				w.segs))
			continue
		}
		// THE WIDTH AGAINST `hmtx`, which is a different table filled in by
		// a different part of the font. A reader that missed the optional
		// first number would put a coordinate here and draw every such
		// glyph in the wrong place.
		if width != w.width {
			note(fmt.Sprintf("%s glyph %d (line %d): width %d and hmtx says "+
				"%d", w.font, w.glyph, w.line, width, w.width))
			continue
		}
		if digest(flat) != w.hash {
			note(fmt.Sprintf("%s glyph %d (line %d): the digest is %d and "+
				"should be %d", w.font, w.glyph, w.line, digest(flat),
				w.hash))
			continue
		}
		pass++
		segs += len(flat) / 7

		if len(w.path) > 0 {
			if len(w.path) != len(flat) {
				note(fmt.Sprintf("%s glyph %d (line %d): %d numbers and the "+
					"corpus has %d", w.font, w.glyph, w.line, len(flat),
					len(w.path)))
				continue
			}
			at := -1
			for i := range flat {
				if flat[i] != w.path[i] {
					at = i
					break
				}
			}
			if at >= 0 {
				note(fmt.Sprintf("%s glyph %d (line %d): segment %d number "+
					"%d is %d and should be %d", w.font, w.glyph, w.line,
					at/7, at%7, flat[at], w.path[at]))
				continue
			}
			pass++
		}
	}

	// AND THE THINGS IT MUST REFUSE. A glyph index past the CharStrings
	// INDEX, a negative one, and a font with no `CFF ` table at all.
	// EVERY FONT, IN NAME ORDER (D1659). This took the first font of a Go
	// map and stopped, so which font it asked was random; once D1383 added
	// the CID-keyed font, one run in three asked it, and its refusals
	// answered `cz-truncated` (its FDSelect was read before the glyph was
	// found to be past the INDEX), so the gate failed now and then and
	// passed on a rerun.
	keys := make([]string, 0, len(fonts))
	for k := range fonts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		b := fonts[key]
		if _, _, code := run(b, 1<<20); code != cff.CzBadGlyph() {
			note(fmt.Sprintf("a glyph past the end gave error %d and should "+
				"give %d", code, cff.CzBadGlyph()))
		} else {
			pass++
		}
		if _, _, code := run(b, -1); code != cff.CzBadGlyph() {
			note(fmt.Sprintf("glyph -1 gave error %d and should give %d",
				code, cff.CzBadGlyph()))
		} else {
			pass++
		}
		none := append([]byte(nil), b...)
		n := int(none[4])<<8 | int(none[5])
		for i := 0; i < n; i++ {
			none[12+i*16] = 'z'
		}
		if _, _, code := run(none, 3); code != cff.CzNoCff() {
			note(fmt.Sprintf("a font with no CFF gave error %d and should "+
				"give %d", code, cff.CzNoCff()))
		} else {
			pass++
		}

		// A HEADER THAT SAYS IT IS LONGER THAN IT IS. `hdrSize` is the
		// only number in a CFF that says where anything begins, and every
		// font a tool writes puts 4 there -- so a reader that used the
		// constant instead of the field would pass every test in this
		// file. Moving the field without moving anything else makes the
		// two differ.
		big := append([]byte(nil), b...)
		if at := cffAt(big); at >= 0 {
			big[at+2] = 5
			if _, _, code := run(big, 3); code == cff.CzOk() {
				note("a header that claims five bytes was read as four")
			} else {
				pass++
			}
			small := append([]byte(nil), b...)
			small[at+2] = 3
			if _, _, code := run(small, 3); code != cff.CzTruncated() {
				note(fmt.Sprintf("a header of three bytes gave error %d "+
					"and should give %d", code, cff.CzTruncated()))
			} else {
				pass++
			}
		} else {
			note("no CFF table in the corpus font")
		}

		// AND TRUNCATION AT EVERY LENGTH. A charstring says where to jump
		// and how many mask bytes to skip; a truncated font says so too,
		// and none of it may be read out of the blob.
		cuts := 0
		for cut := 0; cut < len(b); cut += 29 {
			ok := true
			for g := int32(0); g < 12; g++ {
				if _, _, code := run(b[:cut], g); code == wentOutside {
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
		if cuts == (len(b)+28)/29 {
			pass++
		}
	}

	// THE INDEX AND DICT PRIMITIVES AGAINST HAND-BUILT BYTES, because no
	// font in the corpus contains every form. TN 5176 spells both out --
	// an INDEX is a count, an offSize, count+1 ONE-BASED offsets and then
	// the data, and an empty one is two bytes with no offSize at all --
	// and a DICT operand has five encodings of which a real font's
	// dictionaries use two. These are transcriptions of the specification,
	// the same kind of expected answer as RFC 1951's length tables, and
	// not a second opinion from nome.
	type idx struct {
		what  string
		bytes []byte
		count int32
		end   int32
		at0   int32
		size0 int32
	}
	for _, c := range []idx{
		// with bytes after it, so an offSize read where there is none
		// gives a different answer rather than the same one by accident
		{"an empty INDEX", []byte{0, 0, 9, 9, 9, 9, 9}, 0, 2, -1, -1},
		{"one one-byte element", []byte{0, 1, 1, 1, 2, 'x'}, 1, 6, 5, 1},
		{"three elements, one-byte offsets",
			[]byte{0, 3, 1, 1, 3, 4, 7, 'a', 'b', 'c', 'd', 'e', 'f'},
			3, 13, 7, 2},
		{"two elements, two-byte offsets",
			[]byte{0, 2, 2, 0, 1, 0, 4, 0, 6, 'a', 'b', 'c', 'd', 'e'},
			2, 14, 9, 3},
	} {
		b := c.bytes
		if got := cff.CzIndexCount(b, 0); got != c.count {
			note(fmt.Sprintf("%s: count %d, should be %d", c.what, got,
				c.count))
			continue
		}
		if got := cff.CzIndexEnd(b, 0); got != c.end {
			note(fmt.Sprintf("%s: ends at %d, should be %d", c.what, got,
				c.end))
			continue
		}
		if got := cff.CzIndexAt(b, 0, 0); got != c.at0 {
			note(fmt.Sprintf("%s: element 0 at %d, should be %d", c.what,
				got, c.at0))
			continue
		}
		if got := cff.CzIndexSize(b, 0, 0); got != c.size0 {
			note(fmt.Sprintf("%s: element 0 is %d bytes, should be %d",
				c.what, got, c.size0))
			continue
		}
		pass++
	}

	// A DICT WITH ONE ENTRY PER OPERAND ENCODING. §4's table: 32..246 is
	// the byte minus 139; 247..250 and 251..254 are two bytes and differ
	// only in sign; 28 is a signed word and 29 a signed long; 30 is a real
	// and is stepped over rather than read.
	type ent struct {
		what string
		dict []byte
		op   int32
		want int32
	}
	for _, c := range []ent{
		{"a one-byte zero", []byte{139, 17}, 17, 0},
		{"a one-byte maximum", []byte{246, 17}, 17, 107},
		{"a one-byte minimum", []byte{32, 17}, 17, -107},
		{"a two-byte positive", []byte{247, 0, 17}, 17, 108},
		{"a two-byte positive maximum", []byte{250, 255, 17}, 17, 1131},
		{"a two-byte negative", []byte{251, 0, 17}, 17, -108},
		{"a two-byte negative minimum", []byte{254, 255, 17}, 17, -1131},
		{"a signed word", []byte{28, 0xFF, 0x38, 17}, 17, -200},
		{"a signed long", []byte{29, 0, 1, 0, 0, 17}, 17, 65536},
		{"the operand after a signed long",
			[]byte{29, 0, 1, 0, 0, 150, 17}, 17, 65536},
		{"a real is not an integer", []byte{30, 0x14, 0xFF, 150, 17}, 17, 0},
	} {
		got := cff.CzDictGet(c.dict, 0, int32(len(c.dict)), c.op, 0,
			int32(len(c.dict)) /* unused */ *0)
		if got != c.want {
			note(fmt.Sprintf("%s: %d, should be %d", c.what, got, c.want))
			continue
		}
		pass++
	}
	// and the integer after a signed long, which is what says the long was
	// stepped over by five bytes and not by three
	if got := cff.CzDictGet([]byte{29, 0, 1, 0, 0, 150, 17}, 0, 7, 17, 0,
		1); got != 11 {
		note(fmt.Sprintf("the operand after a signed long is %d, should be "+
			"11", got))
	} else {
		pass++
	}

	// and the integer AFTER a real, which is what says the real was
	// stepped over by the right number of bytes
	if got := cff.CzDictGet([]byte{30, 0x14, 0xFF, 150, 17}, 0, 5, 17, 0,
		1); got != 11 {
		note(fmt.Sprintf("the operand after a real is %d, should be 11",
			got))
	} else {
		pass++
	}

	// two operands under one operator, which is what `Private` is
	if got := cff.CzDictGet([]byte{200, 210, 18}, 0, 3, 18, 0, 1); got != 71 {
		note(fmt.Sprintf("the second of two operands is %d, should be 71",
			got))
	} else {
		pass++
	}
	if got := cff.CzDictGet([]byte{200, 210, 18}, 0, 3, 18, 0, 0); got != 61 {
		note(fmt.Sprintf("the first of two operands is %d, should be 61",
			got))
	} else {
		pass++
	}
	if got := cff.CzDictGet([]byte{200, 17}, 0, 2, 18, 0, 0); got != -1 {
		note(fmt.Sprintf("an absent operator is %d, should be -1", got))
	} else {
		pass++
	}

	// AND THE SUBROUTINE BIAS, which TN 5177 states as three numbers and
	// which a reader that used one of them would get right on small fonts
	// and wrong on large ones.
	for _, c := range []struct{ n, want int32 }{{0, 107}, {1239, 107},
		{1240, 1131}, {33899, 1131}, {33900, 32768}} {
		if cff.CzBias(c.n) != c.want {
			note(fmt.Sprintf("a bias for %d subroutines is %d and should be "+
				"%d", c.n, cff.CzBias(c.n), c.want))
			break
		}
	}
	pass++

	fmt.Printf("  %d glyphs, %d segments\n", len(cases), segs)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  cff: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
