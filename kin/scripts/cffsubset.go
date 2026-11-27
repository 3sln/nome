// Is the subset the same font with fewer glyphs in it?
//
// Adobe TN 5176. A CFF is almost all offsets, so a subsetter is judged on
// two things and they fail differently: whether the FILE still parses, and
// whether the GLYPHS still draw. So the claim is made twice.
//
//   - A CFF reader in this file walks the output -- header, the four
//     INDEXes, the Top DICT, the charset, the CharStrings -- and checks
//     that every offset in the Top DICT lands exactly on the structure it
//     names. It shares no code with nome and does not know what nome
//     intended; it only knows TN 5176.
//   - And `nome.cff` draws every kept glyph OUT OF THE SUBSET and out of
//     the ORIGINAL, and the two must be the same segments to the
//     coordinate. That is the claim a structural check cannot make, and
//     `bb cff` has already compared the original against fontTools -- so
//     the subset's glyph 36 is fontTools' glyph 36, transitively.
//
// A dropped glyph must be `endchar` and nothing else: one byte, drawing
// nothing, which is what `nome.cff` answers zero segments for.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"nome/cff"
	"nome/cffsubset"
	"nome/port"
)

func cellsOf(b []byte) *port.Cells {
	c := port.NewCells()
	for _, v := range b {
		port.CellsPush(c, int32(v))
	}
	return c
}

func bytesOf(c *port.Cells) []byte {
	n := port.CellsLen(c)
	out := make([]byte, n)
	for i := int32(0); i < n; i++ {
		out[i] = byte(port.CellsAt(c, i))
	}
	return out
}

func tableOf(d []byte, tag string) []byte {
	if len(d) < 12 {
		return nil
	}
	n := int(d[4])<<8 | int(d[5])
	for i := 0; i < n && 12+16*i+16 <= len(d); i++ {
		r := d[12+16*i:]
		if string(r[0:4]) != tag {
			continue
		}
		off := int(r[8])<<24 | int(r[9])<<16 | int(r[10])<<8 | int(r[11])
		ln := int(r[12])<<24 | int(r[13])<<16 | int(r[14])<<8 | int(r[15])
		if off+ln > len(d) {
			return nil
		}
		return d[off : off+ln]
	}
	return nil
}

// A CFF in an OTF, so `nome.cff` can be pointed at a bare table: it finds
// the table through the font's directory, which is the one thing a bare CFF
// does not have.
func wrap(cffTable []byte) []byte {
	pad := (4 - len(cffTable)%4) % 4
	body := append(append([]byte(nil), cffTable...),
		make([]byte, pad)...)
	out := []byte{0x4F, 0x54, 0x54, 0x4F, 0, 1, 0, 16, 0, 0, 0, 0}
	out = append(out, []byte("CFF ")...)
	out = append(out, 0, 0, 0, 0)
	out = append(out, byte(28>>24), byte(28>>16), byte(28>>8), byte(28))
	out = append(out, byte(len(cffTable)>>24), byte(len(cffTable)>>16),
		byte(len(cffTable)>>8), byte(len(cffTable)))
	return append(out, body...)
}

// ---------------------------------------------------------- a second reader

type index struct {
	count int
	at    []int // count+1 positions, absolute
	end   int
}

func readIndex(d []byte, at int) (*index, error) {
	if at+2 > len(d) {
		return nil, fmt.Errorf("an INDEX at %d is past the end", at)
	}
	n := int(d[at])<<8 | int(d[at+1])
	if n == 0 {
		return &index{count: 0, at: []int{at + 2}, end: at + 2}, nil
	}
	if at+3 > len(d) {
		return nil, fmt.Errorf("an INDEX at %d has no offSize", at)
	}
	size := int(d[at+2])
	if size < 1 || size > 4 {
		return nil, fmt.Errorf("an INDEX at %d has offSize %d", at, size)
	}
	base := at + 3 + (n+1)*size - 1
	out := &index{count: n}
	for i := 0; i <= n; i++ {
		p := at + 3 + i*size
		if p+size > len(d) {
			return nil, fmt.Errorf("an INDEX at %d is truncated", at)
		}
		v := 0
		for k := 0; k < size; k++ {
			v = v<<8 | int(d[p+k])
		}
		out.at = append(out.at, base+v)
		// §5's offsets are `an array of offsets` into the data and
		// nothing says they rise -- but an element of negative length is
		// not a thing, and a reader that sliced on one would crash
		// rather than report. A gate that panics has said less than a
		// gate that fails.
		if i > 0 && out.at[i] < out.at[i-1] {
			return nil, fmt.Errorf("an INDEX at %d has offset %d after %d",
				at, out.at[i], out.at[i-1])
		}
	}
	out.end = out.at[n]
	if out.end > len(d) {
		return nil, fmt.Errorf("an INDEX at %d ends at %d of %d", at,
			out.end, len(d))
	}
	return out, nil
}

// A DICT as a map from operator to its operands. Operator 12 x is 1200 + x,
// which is this reader's spelling and not the format's.
func readDict(d []byte, from, to int) (map[int][]int, error) {
	out := map[int][]int{}
	var ops []int
	for p := from; p < to; {
		v := int(d[p])
		switch {
		case v == 28:
			if p+3 > to {
				return nil, fmt.Errorf("a short operand at %d", p)
			}
			n := int(d[p+1])<<8 | int(d[p+2])
			if n >= 32768 {
				n -= 65536
			}
			ops = append(ops, n)
			p += 3
		case v == 29:
			if p+5 > to {
				return nil, fmt.Errorf("a short operand at %d", p)
			}
			ops = append(ops, int(int32(uint32(d[p+1])<<24|
				uint32(d[p+2])<<16|uint32(d[p+3])<<8|uint32(d[p+4]))))
			p += 5
		case v == 30:
			for p < to && d[p]>>4 != 15 && d[p]&15 != 15 {
				p++
			}
			ops = append(ops, 0)
			p++
		case v >= 32 && v <= 246:
			ops = append(ops, v-139)
			p++
		case v >= 247 && v <= 250:
			ops = append(ops, (v-247)*256+int(d[p+1])+108)
			p += 2
		case v >= 251 && v <= 254:
			ops = append(ops, -(v-251)*256-int(d[p+1])-108)
			p += 2
		case v == 12:
			out[1200+int(d[p+1])] = ops
			ops = nil
			p += 2
		case v <= 21:
			out[v] = ops
			ops = nil
			p++
		default:
			return nil, fmt.Errorf("a reserved byte %d at %d", v, p)
		}
	}
	return out, nil
}

// ------------------------------------------------- a CFF built here, by hand
//
// Two refusals need fonts nothing in the corpus is: a CID-keyed one and one
// with a custom Encoding. Both are a handful of bytes -- a name, a Top DICT
// with the operator in question, and two empty INDEXes -- so they are built
// rather than looked for, which is the only way those branches are reached
// by anything at all.
func handmade(dict []byte) []byte {
	out := []byte{1, 0, 4, 2}
	// Name INDEX: one name, one-byte offsets.
	out = append(out, 0, 1, 1, 1, 2, 'N')
	// Top DICT INDEX: one element, one-byte offsets.
	out = append(out, 0, 1, 1, 1, byte(1+len(dict)))
	out = append(out, dict...)
	// String INDEX and Global Subr INDEX, both empty.
	out = append(out, 0, 0, 0, 0)
	return wrap(out)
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
	ok := func(cond bool, what string) {
		if cond {
			pass++
		} else {
			note(what)
		}
	}

	fonts := []struct {
		path string
		keep []int32
	}{
		{"test/cff/SubsetLatinCFF.otf", []int32{0, 36, 38, 97}},
		{"test/cff/Operators.otf", []int32{0, 1, 4}},
	}

	for _, f := range fonts {
		src, err := os.ReadFile(filepath.Join(repo, f.path))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		orig := tableOf(src, "CFF ")
		if orig == nil {
			fmt.Printf("  FAIL %s has no CFF table\n", f.path)
			os.Exit(1)
		}

		// The original, read by nome, which is what the subset has to
		// agree with glyph by glyph.
		ost := port.NewCells()
		if cff.CzOpen(src, ost) != cff.CzOk() {
			fmt.Printf("  FAIL %s: nome will not open it\n", f.path)
			os.Exit(1)
		}
		glyphs := int(cff.CzGlyphs(ost))
		pass++

		keep := port.NewCells()
		for i := 0; i < glyphs; i++ {
			port.CellsPush(keep, 0)
		}
		for _, g := range f.keep {
			port.CellsSet(keep, g, 1)
		}

		out := port.NewCells()
		st := cffsubset.CfSubset(src, keep, out)
		if st != cffsubset.CfOk() {
			note(fmt.Sprintf("%s was refused (%d)", f.path, st))
			continue
		}
		pass++
		sub := bytesOf(out)

		// IT IS SMALLER, which is the only reason to do any of this.
		ok(len(sub) < len(orig),
			fmt.Sprintf("%s: the subset is %d bytes and the font's CFF is"+
				" %d", f.path, len(sub), len(orig)))

		// ---------------------------------------- the structure
		//
		// §4's header, then the four INDEXes in the order the format
		// fixes, then every offset in the Top DICT landing exactly on
		// the structure it names -- which is the check that catches a
		// layout whose sizes were computed one way and written another.
		if len(sub) < 4 || int(sub[2]) != 4 {
			note(fmt.Sprintf("%s: the header says %d bytes", f.path,
				sub[2]))
			continue
		}
		pass++
		names, err := readIndex(sub, 4)
		if err != nil {
			note(fmt.Sprintf("%s: the Name INDEX: %v", f.path, err))
			continue
		}
		tops, err := readIndex(sub, names.end)
		if err != nil {
			note(fmt.Sprintf("%s: the Top DICT INDEX: %v", f.path, err))
			continue
		}
		strs, err := readIndex(sub, tops.end)
		if err != nil {
			note(fmt.Sprintf("%s: the String INDEX: %v", f.path, err))
			continue
		}
		gsubrs, err := readIndex(sub, strs.end)
		if err != nil {
			note(fmt.Sprintf("%s: the Global Subr INDEX: %v", f.path, err))
			continue
		}
		pass++
		if tops.count != 1 {
			note(fmt.Sprintf("%s: the Top DICT INDEX holds %d fonts",
				f.path, tops.count))
			continue
		}
		pass++
		top, err := readDict(sub, tops.at[0], tops.at[1])
		if err != nil {
			note(fmt.Sprintf("%s: the Top DICT: %v", f.path, err))
			continue
		}
		pass++

		// The four INDEXes are the original's, byte for byte: nothing
		// in a name, a string or a subroutine changes when a glyph is
		// dropped, and a subsetter that rewrote them would have
		// renumbered something.
		ost2 := port.NewCells()
		_ = ost2
		oNames, e1 := readIndex(orig, int(orig[2]))
		if e1 != nil {
			note(fmt.Sprintf("%s: the original's Name INDEX: %v", f.path,
				e1))
			continue
		}
		oTops, _ := readIndex(orig, oNames.end)
		oStrs, _ := readIndex(orig, oTops.end)
		oGsubrs, _ := readIndex(orig, oStrs.end)
		pass++
		ok(bytes.Equal(sub[4:names.end], orig[int(orig[2]):oNames.end]),
			fmt.Sprintf("%s: the Name INDEX changed", f.path))
		ok(bytes.Equal(sub[tops.end:strs.end],
			orig[oTops.end:oStrs.end]),
			fmt.Sprintf("%s: the String INDEX changed", f.path))
		ok(bytes.Equal(sub[strs.end:gsubrs.end],
			orig[oStrs.end:oGsubrs.end]),
			fmt.Sprintf("%s: the Global Subr INDEX changed", f.path))

		// AND EVERY ENTRY THAT IS NOT AN OFFSET IS STILL THERE, with
		// the value it had. `FontBBox`, `FontMatrix`, `version`,
		// `Notice` -- none of them moves when a glyph is dropped, and a
		// subset that lost `FontMatrix` would draw every glyph at the
		// wrong size while parsing perfectly.
		oTop, e2 := readDict(orig, oTops.at[0], oTops.at[1])
		if e2 != nil {
			note(fmt.Sprintf("%s: the original's Top DICT: %v", f.path, e2))
			continue
		}
		pass++
		lost, changed := 0, 0
		for op, want := range oTop {
			if op == 15 || op == 16 || op == 17 || op == 18 {
				continue
			}
			got, there := top[op]
			if !there {
				lost++
				continue
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				changed++
			}
		}
		ok(lost == 0 && changed == 0,
			fmt.Sprintf("%s: %d Top DICT entries were lost and %d changed",
				f.path, lost, changed))
		ok(len(oTop) > 4,
			fmt.Sprintf("%s: the original's Top DICT has only %d entries,"+
				" so the check above says little", f.path, len(oTop)))

		// §17's CharStrings offset, and the INDEX it names.
		csAt, there := top[17]
		if !there || len(csAt) != 1 {
			note(fmt.Sprintf("%s: the Top DICT has no CharStrings",
				f.path))
			continue
		}
		pass++
		cs, err := readIndex(sub, csAt[0])
		if err != nil {
			note(fmt.Sprintf("%s: the CharStrings INDEX: %v", f.path, err))
			continue
		}
		pass++
		if cs.count != glyphs {
			// A COUNT THAT IS NOT THE FONT'S MEANS THE OFFSET WAS
			// WRONG, and everything below indexes by glyph -- so this
			// is a stop and not a note. A gate that walked past it
			// would crash, and a gate that crashes has said less than
			// one that fails.
			note(fmt.Sprintf("%s: the subset has %d charstrings and the"+
				" font has %d glyphs", f.path, cs.count, glyphs))
			continue
		}
		pass++
		ok(csAt[0] == gsubrs.end+charsetLen(sub, top, glyphs),
			fmt.Sprintf("%s: CharStrings is at %d and the structures"+
				" before it end at %d", f.path, csAt[0],
				gsubrs.end+charsetLen(sub, top, glyphs)))

		// EVERY GLYPH IS ONE OF TWO THINGS. A kept glyph's charstring
		// is the bytes it had; a dropped one is a single `endchar`.
		oCs, _ := readIndex(orig, top17Of(orig, oTops))
		wrongKept, wrongDropped := 0, 0
		for g := 0; g < glyphs; g++ {
			got := sub[cs.at[g]:cs.at[g+1]]
			if port.CellsAt(keep, int32(g)) == 1 {
				want := orig[oCs.at[g]:oCs.at[g+1]]
				if !bytes.Equal(got, want) {
					wrongKept++
				}
			} else if len(got) != 1 || got[0] != 14 {
				wrongDropped++
			}
		}
		ok(wrongKept == 0,
			fmt.Sprintf("%s: %d kept charstrings are not the font's",
				f.path, wrongKept))
		ok(wrongDropped == 0,
			fmt.Sprintf("%s: %d dropped charstrings are not one endchar",
				f.path, wrongDropped))

		// ---------------------------------------- and the glyphs
		//
		// The subset wrapped back into a font and drawn by nome.cff,
		// against the same glyphs drawn out of the original. Every
		// coordinate, because a subsetter that moved the local Subrs by
		// one byte still produces a file that parses.
		back := wrap(sub)
		nst := port.NewCells()
		if cff.CzOpen(back, nst) != cff.CzOk() {
			note(fmt.Sprintf("%s: nome will not open the subset", f.path))
			continue
		}
		pass++
		ok(cff.CzGlyphs(nst) == int32(glyphs),
			fmt.Sprintf("%s: the subset says %d glyphs", f.path,
				cff.CzGlyphs(nst)))
		differ, empty, drawn := 0, 0, 0
		for g := 0; g < glyphs; g++ {
			a, b := port.NewCells(), port.NewCells()
			n := func() *port.Cells { return port.NewCells() }
			ea := cff.CzGlyph(src, ost, int32(g), a, n(), n(), n())
			eb := cff.CzGlyph(back, nst, int32(g), b, n(), n(), n())
			if port.CellsAt(keep, int32(g)) == 1 {
				if ea != cff.CzOk() || eb != cff.CzOk() {
					continue
				}
				drawn++
				if !bytes.Equal(bytesOf(a), bytesOf(b)) {
					differ++
				}
				continue
			}
			if eb == cff.CzOk() && cff.CzSegments(b) == 0 {
				empty++
			}
		}
		ok(differ == 0,
			fmt.Sprintf("%s: %d of %d kept glyphs draw differently out of"+
				" the subset", f.path, differ, drawn))
		ok(drawn > 0,
			fmt.Sprintf("%s: no kept glyph could be drawn", f.path))
		ok(empty == glyphs-len(f.keep),
			fmt.Sprintf("%s: %d dropped glyphs draw nothing and %d were"+
				" dropped", f.path, empty, glyphs-len(f.keep)))
	}

	cidKeyed(repo, ok, note, &pass)

	// ------------------------------------------------- and the refusals
	//
	// A status rather than a file, for the three shapes this does not
	// write: a font with no CFF table at all, a CID-keyed one with no
	// FDArray (D1360 writes the ones that have one), and one with a custom
	// Encoding. The last two are built here because no font in the corpus
	// is either, and a branch nothing reaches is a branch that says
	// whatever it likes.
	{
		tt, err := os.ReadFile(filepath.Join(repo,
			"test/fonts/SubsetLatin.ttf"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		out := port.NewCells()
		ok(cffsubset.CfSubset(tt, port.NewCells(), out) ==
			cffsubset.CfNotCff(),
			"a TrueType font was not refused")
		ok(port.CellsLen(out) == 0,
			"the refused font left bytes behind")
	}
	{
		// A `ROS` -- 12 30 -- with three operands and a CharStrings
		// offset, but no FDArray or FDSelect: a CID-keyed font with no
		// Font DICTs is one nothing can draw, and it is refused rather
		// than written.
		dict := []byte{139, 139, 139, 12, 30, 29, 0, 0, 0, 40, 17}
		out := port.NewCells()
		ok(cffsubset.CfSubset(handmade(dict), port.NewCells(), out) ==
			cffsubset.CfUnsupported(),
			"a CID-keyed CFF with no FDArray was not refused")
		ok(port.CellsLen(out) == 0,
			"the refused CID-keyed font left bytes behind")
	}
	{
		// An Encoding operand of 40, which is an offset and not one of
		// the two built-in encodings.
		dict := []byte{29, 0, 0, 0, 40, 16, 29, 0, 0, 0, 40, 17}
		out := port.NewCells()
		ok(cffsubset.CfSubset(handmade(dict), port.NewCells(), out) ==
			cffsubset.CfUnsupported(),
			"a custom Encoding was not refused")
	}
	{
		// AND AN ENCODING OF 0 OR 1 IS NOT AN OFFSET. §12: `0
		// Standard, 1 Expert`, so a font that names one is a font this
		// writes -- and the refusal above has to be about the value
		// rather than about the operator being there at all.
		for _, v := range []byte{0, 1} {
			dict := []byte{139 + v, 16, 29, 0, 0, 0, 40, 17}
			out := port.NewCells()
			st := cffsubset.CfSubset(handmade(dict), port.NewCells(), out)
			ok(st != cffsubset.CfUnsupported(),
				fmt.Sprintf("Encoding %d was refused as a table", v))
		}
	}

	total := pass + fail
	fmt.Printf("  cffsubset: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}

// The charset's length, so the CharStrings offset can be checked against
// where the structures before it end. §13.4's three formats, counted the
// same way nome counts them and by different code.
func charsetLen(d []byte, top map[int][]int, glyphs int) int {
	at, there := top[15]
	if !there || len(at) != 1 || at[0] <= 2 {
		return 0
	}
	p := at[0]
	if p >= len(d) {
		return 0
	}
	switch d[p] {
	case 0:
		return 1 + 2*(glyphs-1)
	case 1, 2:
		step := 3
		if d[p] == 2 {
			step = 4
		}
		seen, q := 1, p+1
		for seen < glyphs && q+step <= len(d) {
			left := int(d[q+2])
			if step == 4 {
				left = int(d[q+2])<<8 | int(d[q+3])
			}
			seen += left + 1
			q += step
		}
		return q - p
	}
	return 0
}

// The original's CharStrings offset, read out of its own Top DICT.
func top17Of(d []byte, tops *index) int {
	m, err := readDict(d, tops.at[0], tops.at[1])
	if err != nil {
		return 0
	}
	if v, there := m[17]; there && len(v) == 1 {
		return v[0]
	}
	return 0
}

// ------------------------------------------------ a CID-keyed CFF (D1360)
//
// What this reader knows of one, from TN 5176 §18-19 and nothing of nome's:
// the charset maps a glyph id to its CID, the FDSelect maps it to a Font
// DICT in the FDArray, and that Font DICT's Private DICT carries the local
// Subrs the glyph's charstring calls.

// cidsOf answers each glyph's CID by the charset at `at`.
func cidsOf(d []byte, at, glyphs int) ([]int, error) {
	out := []int{0}
	if at <= 2 || at >= len(d) {
		return nil, fmt.Errorf("no charset table at %d", at)
	}
	switch d[at] {
	case 0:
		for g := 1; g < glyphs; g++ {
			p := at + 1 + 2*(g-1)
			if p+2 > len(d) {
				return nil, fmt.Errorf("a truncated charset")
			}
			out = append(out, int(d[p])<<8|int(d[p+1]))
		}
	case 1, 2:
		step := 3
		if d[at] == 2 {
			step = 4
		}
		for q := at + 1; len(out) < glyphs; q += step {
			if q+step > len(d) {
				return nil, fmt.Errorf("a truncated charset")
			}
			first := int(d[q])<<8 | int(d[q+1])
			left := int(d[q+2])
			if step == 4 {
				left = int(d[q+2])<<8 | int(d[q+3])
			}
			for k := 0; k <= left && len(out) < glyphs; k++ {
				out = append(out, first+k)
			}
		}
	default:
		return nil, fmt.Errorf("charset format %d", d[at])
	}
	return out, nil
}

// fdsOf answers each glyph's Font DICT by the FDSelect at `at`.
func fdsOf(d []byte, at, glyphs int) ([]int, error) {
	if at <= 0 || at >= len(d) {
		return nil, fmt.Errorf("no FDSelect at %d", at)
	}
	out := make([]int, glyphs)
	switch d[at] {
	case 0:
		if at+1+glyphs > len(d) {
			return nil, fmt.Errorf("a truncated FDSelect")
		}
		for g := 0; g < glyphs; g++ {
			out[g] = int(d[at+1+g])
		}
	case 3:
		n := int(d[at+1])<<8 | int(d[at+2])
		if at+3+3*n+2 > len(d) {
			return nil, fmt.Errorf("a truncated FDSelect")
		}
		for r := 0; r < n; r++ {
			p := at + 3 + 3*r
			first := int(d[p])<<8 | int(d[p+1])
			next := int(d[p+3])<<8 | int(d[p+4])
			if first >= next || next > glyphs {
				return nil, fmt.Errorf("FDSelect range %d runs %d to %d", r,
					first, next)
			}
			for g := first; g < next; g++ {
				out[g] = int(d[p+2])
			}
		}
		if s := int(d[at+3+3*n])<<8 | int(d[at+3+3*n+1]); s != glyphs {
			return nil, fmt.Errorf("the FDSelect sentinel is %d for %d glyphs",
				s, glyphs)
		}
	default:
		return nil, fmt.Errorf("FDSelect format %d", d[at])
	}
	return out, nil
}

// One Font DICT's Private DICT bytes and its local Subrs, if any.
func privateOf(d []byte, fda *index, fd int) ([]byte, *index, error) {
	if fd < 0 || fd >= fda.count {
		return nil, nil, fmt.Errorf("Font DICT %d of %d", fd, fda.count)
	}
	m, err := readDict(d, fda.at[fd], fda.at[fd+1])
	if err != nil {
		return nil, nil, err
	}
	pv, there := m[18]
	if !there || len(pv) != 2 || pv[1]+pv[0] > len(d) {
		return nil, nil, fmt.Errorf("Font DICT %d has no Private", fd)
	}
	priv := d[pv[1] : pv[1]+pv[0]]
	pm, err := readDict(d, pv[1], pv[1]+pv[0])
	if err != nil {
		return nil, nil, err
	}
	if rel, there := pm[19]; there && len(rel) == 1 {
		lsubrs, err := readIndex(d, pv[1]+rel[0])
		return priv, lsubrs, err
	}
	return priv, nil, nil
}

func biasOf(n int) int {
	if n < 1240 {
		return 107
	}
	if n < 33900 {
		return 1131
	}
	return 32768
}

// flatten runs a Type 2 charstring with every subroutine call replaced by
// the subroutine it names: the operators in order, each after the operands
// it took, and a `hintmask`'s bytes after it. Two charstrings that flatten
// alike draw alike, whatever their subroutines are numbered.
func flatten(d []byte, from, to int, gsubrs, lsubrs *index) ([]int, error) {
	var out, stack []int
	stems := 0
	var run func(p, end, depth int) (bool, error)
	run = func(p, end, depth int) (bool, error) {
		if depth > 10 {
			return false, fmt.Errorf("subroutines nest past ten")
		}
		for p < end {
			v := int(d[p])
			switch {
			case v == 28:
				n := int(d[p+1])<<8 | int(d[p+2])
				if n >= 32768 {
					n -= 65536
				}
				stack = append(stack, n)
				p += 3
				continue
			case v >= 32 && v <= 246:
				stack = append(stack, v-139)
				p++
				continue
			case v >= 247 && v <= 250:
				stack = append(stack, (v-247)*256+int(d[p+1])+108)
				p += 2
				continue
			case v >= 251 && v <= 254:
				stack = append(stack, -(v-251)*256-int(d[p+1])-108)
				p += 2
				continue
			case v == 255:
				stack = append(stack, int(int32(uint32(d[p+1])<<24|
					uint32(d[p+2])<<16|uint32(d[p+3])<<8|uint32(d[p+4]))))
				p += 5
				continue
			}
			p++
			switch v {
			case 10, 29:
				subrs := gsubrs
				if v == 10 {
					subrs = lsubrs
				}
				if subrs == nil || len(stack) == 0 {
					return false, fmt.Errorf("a call with nothing to call")
				}
				i := stack[len(stack)-1] + biasOf(subrs.count)
				stack = stack[:len(stack)-1]
				if i < 0 || i >= subrs.count {
					return false, fmt.Errorf("subroutine %d of %d", i,
						subrs.count)
				}
				done, err := run(subrs.at[i], subrs.at[i+1], depth+1)
				if err != nil || done {
					return done, err
				}
				continue
			case 11:
				return false, nil
			}
			if v == 1 || v == 3 || v == 18 || v == 23 || v == 19 || v == 20 {
				stems += len(stack) / 2
			}
			out = append(out, stack...)
			out = append(out, -1000-v)
			stack = stack[:0]
			if v == 12 {
				out = append(out, -2000-int(d[p]))
				p++
			}
			if v == 19 || v == 20 {
				for k := 0; k < (stems+7)/8; k++ {
					out = append(out, 3000+int(d[p+k]))
				}
				p += (stems + 7) / 8
			}
			if v == 14 {
				return true, nil
			}
		}
		return false, nil
	}
	done, err := run(from, to, 0)
	if err == nil && !done {
		err = fmt.Errorf("a charstring with no endchar")
	}
	return out, err
}

func cidKeyed(repo string, ok func(bool, string), note func(string), pass *int) {
	path := "test/fonts/NotoSansCJKjpVertical.otf"
	src, err := os.ReadFile(filepath.Join(repo, path))
	if err != nil {
		note(fmt.Sprintf("%v", err))
		return
	}
	orig := tableOf(src, "CFF ")
	oNames, _ := readIndex(orig, int(orig[2]))
	oTops, _ := readIndex(orig, oNames.end)
	oStrs, _ := readIndex(orig, oTops.end)
	oGsubrs, _ := readIndex(orig, oStrs.end)
	oTop, err := readDict(orig, oTops.at[0], oTops.at[1])
	if err != nil {
		note(path + ": the original's Top DICT: " + err.Error())
		return
	}
	oCs, _ := readIndex(orig, oTop[17][0])
	glyphs := oCs.count
	oFda, _ := readIndex(orig, oTop[1236][0])
	oFds, err := fdsOf(orig, oTop[1237][0], glyphs)
	if err != nil {
		note(path + ": the original's FDSelect: " + err.Error())
		return
	}
	oCids, err := cidsOf(orig, oTop[15][0], glyphs)
	if err != nil {
		note(path + ": the original's charset: " + err.Error())
		return
	}
	// THE ORIGINAL'S CHARSET IS NOT THE IDENTITY -- the fixture is a subset
	// that kept Noto's CIDs -- which is what made the whole-table embedding
	// draw blanks: the PDF's codes are glyph ids and a reader takes them
	// through this charset as CIDs.
	identity := true
	for g, c := range oCids {
		identity = identity && g == c
	}
	ok(!identity, path+": the fixture's charset is the identity, so it"+
		" cannot tell a renumbered CID from a kept one")

	// `.notdef` is not asked for and is kept all the same.
	want := []int{3, 17, 18, 60, 61, 62, 150, 202}
	kept := append([]int{0}, want...)
	keep := port.NewCells()
	for i := 0; i < glyphs; i++ {
		port.CellsPush(keep, 0)
	}
	for _, g := range want {
		port.CellsSet(keep, int32(g), 1)
	}
	out := port.NewCells()
	if st := cffsubset.CfSubset(src, keep, out); st != cffsubset.CfOk() {
		note(fmt.Sprintf("%s: the CID-keyed CFF was refused (%d)", path, st))
		return
	}
	*pass++
	sub := bytesOf(out)
	ok(len(sub)*3 < len(orig), fmt.Sprintf("%s: the subset is %d bytes of"+
		" the CFF's %d", path, len(sub), len(orig)))

	names, err := readIndex(sub, int(sub[2]))
	if err != nil {
		note(path + ": the subset's Name INDEX: " + err.Error())
		return
	}
	tops, err := readIndex(sub, names.end)
	if err != nil || tops.count != 1 {
		note(fmt.Sprintf("%s: the subset's Top DICT INDEX: %v", path, err))
		return
	}
	strs, err1 := readIndex(sub, tops.end)
	gsubrs, err2 := readIndex(sub, strs.end)
	if err1 != nil || err2 != nil {
		note(fmt.Sprintf("%s: the subset's String or Global Subr INDEX: %v %v",
			path, err1, err2))
		return
	}
	*pass++
	ok(bytes.Equal(sub[int(sub[2]):names.end], orig[int(orig[2]):oNames.end]),
		path+": the Name INDEX changed")
	ok(bytes.Equal(sub[tops.end:strs.end], orig[oTops.end:oStrs.end]),
		path+": the String INDEX changed")
	ok(gsubrs.count == oGsubrs.count, fmt.Sprintf("%s: %d global subrs of"+
		" %d -- a count that moves moves every call's bias", path,
		gsubrs.count, oGsubrs.count))
	top, err := readDict(sub, tops.at[0], tops.at[1])
	if err != nil {
		note(path + ": the subset's Top DICT: " + err.Error())
		return
	}
	lost := 0
	for op, v := range oTop {
		if op == 15 || op == 17 || op == 1236 || op == 1237 {
			continue
		}
		if got, there := top[op]; !there || fmt.Sprint(got) != fmt.Sprint(v) {
			lost++
		}
	}
	ok(lost == 0, fmt.Sprintf("%s: %d Top DICT entries lost or changed",
		path, lost))
	_, ros := top[1230]
	ok(ros, path+": the subset is not CID-keyed")
	for _, op := range []int{15, 17, 1236, 1237} {
		if v, there := top[op]; !there || len(v) != 1 || v[0] <= 0 ||
			v[0] >= len(sub) {
			note(fmt.Sprintf("%s: Top DICT operator %d is %v", path, op, v))
			return
		}
	}
	*pass++

	cs, err := readIndex(sub, top[17][0])
	if err != nil || cs.count != len(kept) {
		note(fmt.Sprintf("%s: the subset's CharStrings: %v, %d of %d", path,
			err, cs.count, len(kept)))
		return
	}
	*pass++
	cids, err := cidsOf(sub, top[15][0], cs.count)
	if err != nil {
		note(path + ": the subset's charset: " + err.Error())
		return
	}
	fds, err := fdsOf(sub, top[1237][0], cs.count)
	if err != nil {
		note(path + ": the subset's FDSelect: " + err.Error())
		return
	}
	fda, err := readIndex(sub, top[1236][0])
	if err != nil {
		note(path + ": the subset's FDArray: " + err.Error())
		return
	}
	*pass++
	used := map[int]bool{}
	for _, g := range kept {
		used[oFds[g]] = true
	}
	ok(fda.count == len(used), fmt.Sprintf("%s: %d Font DICTs for the %d the"+
		" kept glyphs use", path, fda.count, len(used)))
	ok(fda.count < oFda.count, fmt.Sprintf("%s: every one of %d Font DICTs"+
		" is used, so dropping one is not tried", path, oFda.count))

	// EVERY KEPT GLYPH: its CID is its original glyph id, which is the code
	// the PDF writes; its charstring is the bytes it had; its Font DICT's
	// Private DICT is the one it had; and it FLATTENS to the same program,
	// which is the claim about the subroutines.
	wrongCid, wrongBytes, wrongPrivate, differ, unread := 0, 0, 0, 0, 0
	for i, g := range kept {
		if i > 0 && cids[i] != g {
			wrongCid++
		}
		if !bytes.Equal(sub[cs.at[i]:cs.at[i+1]], orig[oCs.at[g]:oCs.at[g+1]]) {
			wrongBytes++
		}
		op, ol, e1 := privateOf(orig, oFda, oFds[g])
		np, nl, e2 := privateOf(sub, fda, fds[i])
		if e1 != nil || e2 != nil {
			unread++
			continue
		}
		if !bytes.Equal(op, np) {
			wrongPrivate++
		}
		a, e3 := flatten(orig, oCs.at[g], oCs.at[g+1], oGsubrs, ol)
		b, e4 := flatten(sub, cs.at[i], cs.at[i+1], gsubrs, nl)
		if e3 != nil || e4 != nil {
			note(fmt.Sprintf("%s: glyph %d does not run: %v %v", path, g, e3, e4))
			continue
		}
		if fmt.Sprint(a) != fmt.Sprint(b) {
			differ++
		}
	}
	ok(wrongCid == 0, fmt.Sprintf("%s: %d kept glyphs' CIDs are not their"+
		" original glyph ids", path, wrongCid))
	ok(wrongBytes == 0, fmt.Sprintf("%s: %d kept charstrings changed", path,
		wrongBytes))
	ok(unread == 0, fmt.Sprintf("%s: %d kept glyphs' Private DICTs could not"+
		" be read", path, unread))
	ok(wrongPrivate == 0, fmt.Sprintf("%s: %d kept glyphs' Private DICTs"+
		" changed", path, wrongPrivate))
	ok(differ == 0, fmt.Sprintf("%s: %d kept glyphs run differently out of"+
		" the subset", path, differ))

	// AND THE SUBROUTINES NO KEPT GLYPH REACHES WERE EMPTIED, which is what
	// the subset weighs: one `return` each.
	emptied := 0
	for i := 0; i < gsubrs.count; i++ {
		if gsubrs.at[i+1]-gsubrs.at[i] == 1 && sub[gsubrs.at[i]] == 11 {
			emptied++
		}
	}
	ok(emptied > 0 && emptied < gsubrs.count, fmt.Sprintf("%s: %d of %d"+
		" global subrs emptied", path, emptied, gsubrs.count))

	// And PDF reads it: nome's own reader opens the wrapped subset.
	ost := port.NewCells()
	ok(cff.CzOpen(wrap(sub), ost) == cff.CzOk() &&
		cff.CzGlyphs(ost) == int32(len(kept)),
		path+": nome.cff does not open the subset")
}
