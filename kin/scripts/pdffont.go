// Is the font in the PDF the font nome subsetted, and does the text come
// back out?
//
// ISO 32000-1 §9.7 and §9.8, extracted at test/pdf/iso32000-extract.txt.
// Five objects: a Type 0 font, a CIDFontType2 descendant, a font
// descriptor, the font program, and the CMap that says what the glyphs
// mean. There is no corpus -- the dictionaries are the specification's own
// tables -- so what this does instead is take the file apart with a reader
// that shares no code with nome, and check every number in it against one
// worked out from the font by a different route.
//
//   - THE WIDTHS come from hmtx here, read and scaled in this file, and
//     are compared against the W array nome wrote. §9.7.4.3: `these widths
//     shall be consistent with the actual widths given in the CIDFont
//     program`, which is a sentence about two places holding one fact.
//   - THE FONT PROGRAM is pulled back out of the stream and compared to the
//     subset byte for byte -- and then handed to hb-subset, which is how a
//     reader that has never heard of nome says it is a font.
//   - THE CMAP is parsed back: every glyph the caller named maps to the
//     character it named, the codespace is two bytes wide, and nothing
//     above the basic plane is written as one code unit.
//   - AND THE TAG is six uppercase letters, the same in both places it
//     appears, the same for the same subset twice, and different for a
//     different one.
package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"nome/cff"
	"nome/cffsubset"
	"nome/deflate"
	"nome/fontsubset"
	"nome/metrics"
	"nome/pdffont"
	"nome/pdfwrite"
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

// ------------------------------------------------- a second reader for sfnt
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

func u16(b []byte, i int) int { return int(b[i])<<8 | int(b[i+1]) }
func i16(b []byte, i int) int {
	v := u16(b, i)
	if v >= 32768 {
		return v - 65536
	}
	return v
}

// Half away from zero, which is nome.lu's rule and is stated here rather
// than borrowed.
func scale(v, upem int) int {
	n := v * 1000
	if n < 0 {
		return -((-n*2 + upem) / (upem * 2))
	}
	return (n*2 + upem) / (upem * 2)
}

func advanceOf(d []byte, g int) int {
	hhea, hmtx := tableOf(d, "hhea"), tableOf(d, "hmtx")
	if hhea == nil || hmtx == nil {
		return 0
	}
	num := u16(hhea, 34)
	if num == 0 {
		return 0
	}
	if g >= num {
		g = num - 1
	}
	if 4*g+2 > len(hmtx) {
		return 0
	}
	return u16(hmtx, 4*g)
}

// ------------------------------------------------- a second reader for PDF
type object struct {
	num  int
	body string // between `N 0 obj` and `stream` or `endobj`
	data []byte // the stream's bytes, if it has one
}

var objStart = regexp.MustCompile(`(?m)^(\d+) 0 obj\n`)

func objects(file []byte) (map[int]object, error) {
	out := map[int]object{}
	locs := objStart.FindAllSubmatchIndex(file, -1)
	for i, loc := range locs {
		num, _ := strconv.Atoi(string(file[loc[2]:loc[3]]))
		end := len(file)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		chunk := file[loc[1]:end]
		stop := bytes.Index(chunk, []byte("\nendobj\n"))
		if stop < 0 {
			return nil, fmt.Errorf("object %d has no endobj", num)
		}
		chunk = chunk[:stop]
		o := object{num: num}
		if at := bytes.Index(chunk, []byte("stream\n")); at >= 0 {
			o.body = string(chunk[:at])
			rest := chunk[at+len("stream\n"):]
			fin := bytes.LastIndex(rest, []byte("\nendstream"))
			if fin < 0 {
				return nil, fmt.Errorf("object %d has no endstream", num)
			}
			o.data = rest[:fin]
		} else {
			o.body = string(chunk)
		}
		out[num] = o
	}
	return out, nil
}

// `/Key value` for a value that is a name, a number, or a reference.
func entry(body, key string) string {
	at := strings.Index(body, "/"+key+" ")
	if at < 0 {
		return ""
	}
	rest := body[at+len(key)+2:]
	if strings.HasPrefix(rest, "[") {
		depth, out := 0, ""
		for _, c := range rest {
			out += string(c)
			if c == '[' {
				depth++
			}
			if c == ']' {
				depth--
				if depth == 0 {
					return out
				}
			}
		}
		return out
	}
	if strings.HasPrefix(rest, "<<") {
		depth, out, prev := 0, "", ' '
		for _, c := range rest {
			out += string(c)
			if c == '<' && prev == '<' {
				depth++
				prev = ' '
				continue
			}
			if c == '>' && prev == '>' {
				depth--
				prev = ' '
				if depth == 0 {
					return out
				}
				continue
			}
			prev = c
		}
		return out
	}
	fields := strings.Fields(rest)
	if len(fields) >= 3 && fields[2] == "R" {
		return strings.Join(fields[:3], " ")
	}
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func refOf(v string) int {
	f := strings.Fields(v)
	if len(f) != 3 || f[2] != "R" {
		return -1
	}
	n, err := strconv.Atoi(f[0])
	if err != nil {
		return -1
	}
	return n
}

// The W array, back to {cid: width}.
// The vertical three, out of `vhea`, `vmtx` and `glyf` -- read here so the
// numbers in the file are compared against the FONT and not against the
// module that wrote them.
func vAdvanceOf(d []byte, g int) int {
	vhea, vmtx := tableOf(d, "vhea"), tableOf(d, "vmtx")
	if vhea == nil || vmtx == nil {
		return 0
	}
	num := u16(vhea, 34)
	if num == 0 {
		return 0
	}
	if g >= num {
		g = num - 1
	}
	if 4*g+2 > len(vmtx) {
		return 0
	}
	return u16(vmtx, 4*g)
}

// And the top side bearing, which the tail array does carry -- the same
// two-array shape `hmtx` has.
func tsbOf(d []byte, g int) int {
	vhea, vmtx := tableOf(d, "vhea"), tableOf(d, "vmtx")
	if vhea == nil || vmtx == nil {
		return 0
	}
	num := u16(vhea, 34)
	if num == 0 {
		return 0
	}
	if g < num {
		return i16(vmtx, 4*g+2)
	}
	return i16(vmtx, 4*num+2*(g-num))
}

// The top of the glyph's own box, out of `glyf` through `loca` -- and the
// format bit is in `head`, which is the reason nome keeps this in
// `nome.outline` beside the rest of `loca` rather than in `nome.metrics`.
func yMaxOf(d []byte, g int) int {
	head, loca, glyf := tableOf(d, "head"), tableOf(d, "loca"),
		tableOf(d, "glyf")
	if head == nil || loca == nil || glyf == nil {
		return 0
	}
	long := u16(head, 50) == 1
	at := func(i int) int {
		if long {
			if 4*i+4 > len(loca) {
				return -1
			}
			return int(loca[4*i])<<24 | int(loca[4*i+1])<<16 |
				int(loca[4*i+2])<<8 | int(loca[4*i+3])
		}
		if 2*i+2 > len(loca) {
			return -1
		}
		return u16(loca, 2*i) * 2
	}
	from, to := at(g), at(g+1)
	if from < 0 || to < 0 || to <= from || from+10 > len(glyf) {
		return 0
	}
	return i16(glyf, from+8)
}

// §9.7.4.3's first form, `c [ w1y vx vy ... ]` in groups of THREE -- which
// is the one difference from `W` and the one a reader that copied the width
// parser would get wrong.
func heightsOf(w string) (map[int][3]int, error) {
	out := map[int][3]int{}
	toks := strings.Fields(strings.NewReplacer("[", " [ ", "]", " ] ").
		Replace(w))
	if len(toks) < 2 || toks[0] != "[" || toks[len(toks)-1] != "]" {
		return nil, fmt.Errorf("W2 is not an array: %q", w)
	}
	toks = toks[1 : len(toks)-1]
	for len(toks) > 0 {
		c, err := strconv.Atoi(toks[0])
		if err != nil {
			return nil, fmt.Errorf("W2: %q is not a CID", toks[0])
		}
		if len(toks) < 2 || toks[1] != "[" {
			return nil, fmt.Errorf("W2: CID %d is not followed by a list", c)
		}
		toks = toks[2:]
		var group []int
		for len(toks) > 0 && toks[0] != "]" {
			v, err := strconv.Atoi(toks[0])
			if err != nil {
				return nil, fmt.Errorf("W2: %q is not a number", toks[0])
			}
			group = append(group, v)
			toks = toks[1:]
		}
		if len(toks) == 0 {
			return nil, fmt.Errorf("W2: CID %d's list does not end", c)
		}
		toks = toks[1:]
		if len(group)%3 != 0 {
			return nil, fmt.Errorf("W2: CID %d has %d numbers, not a"+
				" multiple of three", c, len(group))
		}
		for i := 0; i < len(group); i += 3 {
			out[c+i/3] = [3]int{group[i], group[i+1], group[i+2]}
		}
	}
	return out, nil
}

func widthsOf(w string) (map[int]int, error) {
	out := map[int]int{}
	toks := strings.Fields(strings.NewReplacer("[", " [ ", "]", " ] ").
		Replace(w))
	if len(toks) < 2 || toks[0] != "[" || toks[len(toks)-1] != "]" {
		return nil, fmt.Errorf("W is not an array: %q", w)
	}
	toks = toks[1 : len(toks)-1]
	for len(toks) > 0 {
		c, err := strconv.Atoi(toks[0])
		if err != nil {
			return nil, fmt.Errorf("W: %q is not a CID", toks[0])
		}
		if len(toks) < 2 || toks[1] != "[" {
			return nil, fmt.Errorf("W: CID %d is not followed by a list", c)
		}
		toks = toks[2:]
		for len(toks) > 0 && toks[0] != "]" {
			v, err := strconv.Atoi(toks[0])
			if err != nil {
				return nil, fmt.Errorf("W: %q is not a width", toks[0])
			}
			if _, twice := out[c]; twice {
				return nil, fmt.Errorf("W names CID %d twice", c)
			}
			out[c] = v
			c++
			toks = toks[1:]
		}
		if len(toks) == 0 {
			return nil, fmt.Errorf("W: a list does not end")
		}
		toks = toks[1:]
	}
	return out, nil
}

var bfchar = regexp.MustCompile(`<([0-9A-F]{4})> <([0-9A-F]+)>`)
var claimed = regexp.MustCompile(`(?m)^(\d+) beginbfchar$`)

// The CMap, back to {gid: []rune}, plus the block sizes it claimed.
func cmapOf(text string) (map[int][]rune, []int, error) {
	out := map[int][]rune{}
	var blocks []int
	says := claimed.FindAllStringSubmatch(text, -1)
	for i, part := range strings.Split(text, "beginbfchar\n")[1:] {
		body := strings.SplitN(part, "endbfchar", 2)[0]
		rows := bfchar.FindAllStringSubmatch(body, -1)
		// THE NUMBER IN FRONT OF A BLOCK IS PART OF THE BLOCK. A CMap
		// operator takes its count from the stack, so a count that is
		// not the number of entries is a file a PostScript
		// interpreter reads wrongly rather than a file it rejects.
		if i >= len(says) {
			return nil, nil, fmt.Errorf("a block has no count")
		}
		if n, _ := strconv.Atoi(says[i][1]); n != len(rows) {
			return nil, nil, fmt.Errorf(
				"a block says %d entries and holds %d", n, len(rows))
		}
		blocks = append(blocks, len(rows))
		for _, r := range rows {
			gid, _ := strconv.ParseInt(r[1], 16, 32)
			var units []rune
			for i := 0; i+4 <= len(r[2]); i += 4 {
				v, _ := strconv.ParseInt(r[2][i:i+4], 16, 32)
				units = append(units, rune(v))
			}
			var cps []rune
			for i := 0; i < len(units); i++ {
				if units[i] >= 0xD800 && units[i] <= 0xDBFF {
					if i+1 >= len(units) || units[i+1] < 0xDC00 ||
						units[i+1] > 0xDFFF {
						return nil, nil, fmt.Errorf(
							"a high surrogate with no low one")
					}
					cps = append(cps, 0x10000+
						(units[i]-0xD800)<<10+(units[i+1]-0xDC00))
					i++
					continue
				}
				if units[i] >= 0xDC00 && units[i] <= 0xDFFF {
					return nil, nil, fmt.Errorf("a lone low surrogate")
				}
				cps = append(cps, units[i])
			}
			out[int(gid)] = cps
		}
	}
	return out, blocks, nil
}

type built struct {
	file    []byte
	sub     []byte
	body    []byte
	kept    []int
	top     int
	uni     map[int][]rune
	uniList []int32
	// the font and the keep set, for the assertions that recompute a
	// number out of the font rather than out of the file
	src       []byte
	keepCells *port.Cells
}

// A CFF font, subsetted and embedded -- and the same page around it, so
// Ghostscript can be asked whether it draws. `pf-embed` is handed the OTF
// for its metrics and the BARE CFF as the program, which is what §9.9's
// FontFile3 holds.
func cffPage(src []byte, keepThese []int32) ([]byte, []byte, *port.Cells) {
	st := port.NewCells()
	if cff.CzOpen(src, st) != cff.CzOk() {
		return nil, nil, nil
	}
	keep := port.NewCells()
	for i := int32(0); i < cff.CzGlyphs(st); i++ {
		port.CellsPush(keep, 0)
	}
	for _, g := range keepThese {
		port.CellsSet(keep, g, 1)
	}
	sub := port.NewCells()
	if cffsubset.CfSubset(src, keep, sub) != cffsubset.CfOk() {
		return nil, nil, nil
	}
	pairs := port.NewCells()
	for _, g := range keepThese {
		port.CellsPush(pairs, g)
		port.CellsPush(pairs, 'A'+g%26)
	}
	out, xref := port.NewCells(), port.NewCells()
	base, tmp := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	top := pdffont.PfEmbed(src, sub, port.CellsLen(sub), 0, keep,
		cellsOf([]byte("Nome-Compact")), pairs, 0, out, xref, base, tmp, port.NewCells())
	if top < 0 {
		return nil, nil, nil
	}
	var codes string
	for _, g := range keepThese {
		codes += fmt.Sprintf("%04X", g)
	}
	content := cellsOf([]byte(fmt.Sprintf(
		"BT /F1 24 Tf 60 700 Td <%s> Tj ET\n", codes)))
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
	rawStr(out, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox"+
		" [ 0 0 300 760 ] /Resources << /Font << /F1 %d 0 R >> >>"+
		" /Contents %d 0 R >>", pages, top, cs))
	pdfwrite.PwClose(out)
	cat := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))
	pdfwrite.PwClose(out)
	end := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, cat, end)
	return bytesOf(out), bytesOf(sub), keep
}

// A whole one-page PDF that SHOWS the four glyphs, which is the only thing
// that can say a reader uses the metrics rather than merely accepting them.
// The codes are the glyph ids themselves, two bytes each, because
// `Identity-H` and `Identity-V` both map a code to the CID unchanged.
func showPage(src []byte, vertical int32) []byte {
	keep := port.NewCells()
	fontsubset.SbKeepNone(src, keep)
	for _, g := range []int32{36, 37, 38, 97} {
		fontsubset.SbAsk(keep, g)
	}
	fontsubset.SbClose(keep, src)
	sub, lo, dir := port.NewCells(), port.NewCells(), port.NewCells()
	fontsubset.SbSubset(src, keep, sub, lo, dir)
	pairs := port.NewCells()
	for _, p := range [][2]int32{{36, 'A'}, {37, 'B'}, {38, 'C'},
		{97, 0xE9}} {
		port.CellsPush(pairs, p[0])
		port.CellsPush(pairs, p[1])
	}
	out, xref := port.NewCells(), port.NewCells()
	base, tmp := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	top := pdffont.PfEmbed(src, sub, port.CellsLen(sub), 0, keep,
		cellsOf([]byte("Nome-Show")), pairs, vertical, out, xref, base, tmp, port.NewCells())
	if top < 0 {
		return nil
	}
	text := "BT /F1 24 Tf 60 700 Td <0024002500260061> Tj ET\n"
	content := cellsOf([]byte(text))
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
	rawStr(out, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox"+
		" [ 0 0 300 760 ] /Resources << /Font << /F1 %d 0 R >> >>"+
		" /Contents %d 0 R >>", pages, top, cs))
	pdfwrite.PwClose(out)
	cat := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))
	pdfwrite.PwClose(out)
	end := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, cat, end)
	return bytesOf(out)
}

func rawStr(out *port.Cells, s string) {
	for _, v := range []byte(s) {
		port.CellsPush(out, int32(v))
	}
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

	// One embedding: subset the font, write the five objects, and wrap
	// them in the smallest PDF that is a PDF -- a catalog, a page tree and
	// a page that names the font in its resources, so the file can be
	// handed to something else.
	embedAt := func(fontPath string, ask []int32, uni map[int][]rune,
		flate bool, vertical int32) (*built, error) {
		src, err := os.ReadFile(filepath.Join(repo, fontPath))
		if err != nil {
			return nil, err
		}
		keep := port.NewCells()
		fontsubset.SbKeepNone(src, keep)
		for _, g := range ask {
			fontsubset.SbAsk(keep, g)
		}
		fontsubset.SbClose(keep, src)
		sub, lo, dir := port.NewCells(), port.NewCells(), port.NewCells()
		if st := fontsubset.SbSubset(src, keep, sub, lo, dir); st != 0 {
			return nil, fmt.Errorf("the subset was refused (%d)", st)
		}
		var kept []int
		for g := int32(0); g < metrics.GlyphCount(src); g++ {
			if fontsubset.SbKept(keep, g) == 1 {
				kept = append(kept, int(g))
			}
		}
		var gids []int
		for g := range uni {
			gids = append(gids, g)
		}
		sort.Ints(gids)
		pairs := port.NewCells()
		var uniList []int32
		for _, g := range gids {
			port.CellsPush(pairs, int32(g))
			port.CellsPush(pairs, int32(uni[g][0]))
			uniList = append(uniList, int32(g), int32(uni[g][0]))
		}
		out, xref := port.NewCells(), port.NewCells()
		base, tmp := port.NewCells(), port.NewCells()
		name := cellsOf([]byte("Nome-Test"))
		pdfwrite.PwBegin(out, xref)
		body := sub
		len1 := port.CellsLen(sub)
		flag := int32(0)
		if flate {
			// REALLY COMPRESSED, through nome.deflate, because Length
			// and Length1 are the same number until something makes
			// them differ -- and Table 126's Length1 is `the length in
			// bytes of the clear-text font program`, which is the one
			// of the two this module cannot work out for itself.
			z := port.NewCells()
			deflate.DzZlib(sub, z, port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells())
			body = z
			flag = 1
		}
		top := pdffont.PfEmbed(src, body, len1, flag, keep, name, pairs,
			vertical, out, xref, base, tmp, port.NewCells())
		return &built{file: bytesOf(out), sub: bytesOf(sub),
			body: bytesOf(body), kept: kept, top: int(top), uni: uni,
			uniList: uniList, src: src, keepCells: keep}, nil
	}

	embed := func(fontPath string, ask []int32, uni map[int][]rune,
		flate bool) (*built, error) {
		return embedAt(fontPath, ask, uni, flate, 0)
	}

	fonts := []struct {
		path string
		ask  []int32
		uni  map[int][]rune
	}{
		{"test/fonts/SubsetLatin.ttf", []int32{36, 37, 38, 97},
			map[int][]rune{36: {'A'}, 37: {'B'}, 38: {'C'},
				97: {0xE9}, 70: {'a'}, 96: {0x301}}},
		{"test/fonts/LiberationSansBold.ttf",
			[]int32{3, 36, 68, 69, 70, 400},
			map[int][]rune{3: {' '}, 36: {'A'}, 400: {0x2003E}}},
		{"test/outline/Composites.ttf", []int32{121, 2},
			map[int][]rune{121: {0x1D400}, 2: {'!'}}},
		{"test/fontsubset/Unhinted.ttf", []int32{36},
			map[int][]rune{36: {'A'}}},
	}

	hb, _ := exec.LookPath("hb-subset")
	opened := 0

	for _, f := range fonts {
		src, err := os.ReadFile(filepath.Join(repo, f.path))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		b, err := embed(f.path, f.ask, f.uni, false)
		if err != nil {
			note(fmt.Sprintf("%s: %v", f.path, err))
			continue
		}
		pass++

		objs, err := objects(b.file)
		if err != nil {
			note(fmt.Sprintf("%s: %v", f.path, err))
			continue
		}
		ok(len(objs) == 5,
			fmt.Sprintf("%s wrote %d objects", f.path, len(objs)))
		top, there := objs[b.top]
		if !there {
			note(fmt.Sprintf("%s: object %d is not in the file", f.path,
				b.top))
			continue
		}
		pass++

		// §9.7.4.2 and Table 110: the Type 0 font.
		ok(entry(top.body, "Type") == "/Font" &&
			entry(top.body, "Subtype") == "/Type0",
			fmt.Sprintf("%s: the top font is %s %s", f.path,
				entry(top.body, "Type"), entry(top.body, "Subtype")))
		ok(entry(top.body, "Encoding") == "/Identity-H",
			fmt.Sprintf("%s: Encoding is %q", f.path,
				entry(top.body, "Encoding")))
		desc := entry(top.body, "DescendantFonts")
		ok(strings.HasPrefix(desc, "[") && strings.Count(desc, " R") == 1,
			fmt.Sprintf("%s: DescendantFonts is %q", f.path, desc))
		cidNum := refOf(strings.Trim(desc, "[] "))
		cid, there := objs[cidNum]
		if !there {
			note(fmt.Sprintf("%s: the descendant is not in the file", f.path))
			continue
		}
		pass++

		// Table 117: the CIDFont.
		ok(entry(cid.body, "Subtype") == "/CIDFontType2",
			fmt.Sprintf("%s: the descendant is %s", f.path,
				entry(cid.body, "Subtype")))
		ok(entry(cid.body, "CIDToGIDMap") == "/Identity",
			fmt.Sprintf("%s: CIDToGIDMap is %q", f.path,
				entry(cid.body, "CIDToGIDMap")))
		sys := entry(cid.body, "CIDSystemInfo")
		ok(strings.Contains(sys, "/Registry (Adobe)") &&
			strings.Contains(sys, "/Ordering (Identity)") &&
			strings.Contains(sys, "/Supplement 0"),
			fmt.Sprintf("%s: CIDSystemInfo is %q", f.path, sys))
		ok(entry(cid.body, "DW") == "1000",
			fmt.Sprintf("%s: DW is %q", f.path, entry(cid.body, "DW")))

		// The widths, against hmtx read here.
		got, err := widthsOf(entry(cid.body, "W"))
		if err != nil {
			note(fmt.Sprintf("%s: %v", f.path, err))
			continue
		}
		pass++
		upem := u16(tableOf(src, "head"), 18)
		wrong, missing := 0, 0
		for _, g := range b.kept {
			want := scale(advanceOf(src, g), upem)
			if v, there := got[g]; !there {
				missing++
			} else if v != want {
				wrong++
			}
		}
		ok(missing == 0 && wrong == 0,
			fmt.Sprintf("%s: %d widths missing and %d wrong of %d", f.path,
				missing, wrong, len(b.kept)))
		ok(len(got) == len(b.kept),
			fmt.Sprintf("%s: W has %d entries for %d kept glyphs", f.path,
				len(got), len(b.kept)))
		// AND ITS SHAPE, which is a decision rather than a reading:
		// one group per RUN of consecutive kept glyphs. Two arrays can
		// hold the same widths for the same CIDs and be different
		// files, and SPEC §7 is about the file.
		runs := 0
		for i, g := range b.kept {
			if i == 0 || g != b.kept[i-1]+1 {
				runs++
			}
		}
		ok(strings.Count(entry(cid.body, "W"), "[") == runs+1,
			fmt.Sprintf("%s: W has %d groups for %d runs of kept glyphs",
				f.path, strings.Count(entry(cid.body, "W"), "[")-1, runs))

		// Table 122: the descriptor.
		dNum := refOf(entry(cid.body, "FontDescriptor"))
		d, there := objs[dNum]
		if !there {
			note(fmt.Sprintf("%s: the descriptor is not in the file", f.path))
			continue
		}
		pass++
		ok(entry(d.body, "Type") == "/FontDescriptor",
			fmt.Sprintf("%s: the descriptor is %s", f.path,
				entry(d.body, "Type")))
		ok(entry(d.body, "Flags") == "4",
			fmt.Sprintf("%s: Flags is %q", f.path, entry(d.body, "Flags")))
		ok(entry(d.body, "StemV") != "",
			fmt.Sprintf("%s: StemV is missing", f.path))
		head, hhea := tableOf(src, "head"), tableOf(src, "hhea")
		wantBox := fmt.Sprintf("[ %d %d %d %d ]",
			scale(i16(head, 36), upem), scale(i16(head, 38), upem),
			scale(i16(head, 40), upem), scale(i16(head, 42), upem))
		ok(entry(d.body, "FontBBox") == wantBox,
			fmt.Sprintf("%s: FontBBox is %q and hmtx says %q", f.path,
				entry(d.body, "FontBBox"), wantBox))
		ok(entry(d.body, "Ascent") ==
			strconv.Itoa(scale(i16(hhea, 4), upem)),
			fmt.Sprintf("%s: Ascent is %q", f.path,
				entry(d.body, "Ascent")))
		ok(entry(d.body, "Descent") ==
			strconv.Itoa(scale(i16(hhea, 6), upem)),
			fmt.Sprintf("%s: Descent is %q", f.path,
				entry(d.body, "Descent")))
		post := tableOf(src, "post")
		ok(entry(d.body, "ItalicAngle") == strconv.Itoa(i16(post, 4)),
			fmt.Sprintf("%s: ItalicAngle is %q and post says %d", f.path,
				entry(d.body, "ItalicAngle"), i16(post, 4)))

		// §9.6.4: the subset tag, in both places and nowhere else.
		tag := entry(d.body, "FontName")
		ok(tag == entry(top.body, "BaseFont") &&
			tag == entry(cid.body, "BaseFont"),
			fmt.Sprintf("%s: three names, %q %q %q", f.path, tag,
				entry(top.body, "BaseFont"), entry(cid.body, "BaseFont")))
		good := len(tag) > 8 && tag[0] == '/' && tag[7] == '+'
		for i := 1; i < 7 && good; i++ {
			good = tag[i] >= 'A' && tag[i] <= 'Z'
		}
		ok(good, fmt.Sprintf("%s: the tag is %q", f.path, tag))

		// Table 126: the font program, byte for byte, and its length
		// before anything compressed it.
		fNum := refOf(entry(d.body, "FontFile2"))
		prog, there := objs[fNum]
		if !there {
			note(fmt.Sprintf("%s: FontFile2 is not in the file", f.path))
			continue
		}
		pass++
		ok(bytes.Equal(prog.data, b.sub),
			fmt.Sprintf("%s: the embedded program is %d bytes and the"+
				" subset is %d", f.path, len(prog.data), len(b.sub)))
		ok(entry(prog.body, "Length") == strconv.Itoa(len(b.sub)),
			fmt.Sprintf("%s: Length is %q", f.path,
				entry(prog.body, "Length")))
		ok(entry(prog.body, "Length1") == strconv.Itoa(len(b.sub)),
			fmt.Sprintf("%s: Length1 is %q", f.path,
				entry(prog.body, "Length1")))
		ok(entry(prog.body, "Filter") == "",
			fmt.Sprintf("%s: an uncompressed stream has a Filter", f.path))

		// AND IT IS STILL A FONT. Pulled out of the PDF and handed to
		// HarfBuzz.
		if hb != "" {
			tmp, err := os.CreateTemp("", "nome-pdf-*.ttf")
			if err == nil {
				tmp.Write(prog.data)
				tmp.Close()
				cmd := exec.Command(hb, "--gids=*", "--retain-gids", "-o",
					tmp.Name()+".out", tmp.Name())
				if err := cmd.Run(); err != nil {
					note(fmt.Sprintf("%s: hb-subset will not read the"+
						" embedded program: %v", f.path, err))
				} else {
					pass++
					opened++
				}
				os.Remove(tmp.Name())
				os.Remove(tmp.Name() + ".out")
			}
		}

		// §9.10.3: the CMap.
		uNum := refOf(entry(top.body, "ToUnicode"))
		u, there := objs[uNum]
		if !there {
			note(fmt.Sprintf("%s: ToUnicode is not in the file", f.path))
			continue
		}
		pass++
		text := string(u.data)
		ok(strings.Contains(text, "begincmap") &&
			strings.Contains(text, "endcmap"),
			fmt.Sprintf("%s: the CMap has no begincmap", f.path))
		ok(strings.Contains(text, "1 begincodespacerange\n<0000> <FFFF>\n"+
			"endcodespacerange"),
			fmt.Sprintf("%s: the codespace is not two bytes", f.path))
		ok(strings.Contains(text, "/CMapType 2 def"),
			fmt.Sprintf("%s: CMapType is not 2", f.path))
		back, blocks, err := cmapOf(text)
		if err != nil {
			note(fmt.Sprintf("%s: %v", f.path, err))
			continue
		}
		pass++
		bad := ""
		for g, want := range f.uni {
			if have, there := back[g]; !there {
				bad = fmt.Sprintf("glyph %d is not mapped", g)
			} else if len(have) != 1 || have[0] != want[0] {
				bad = fmt.Sprintf("glyph %d maps to %v and should be %v",
					g, have, want)
			}
		}
		ok(bad == "", fmt.Sprintf("%s: %s", f.path, bad))
		ok(len(back) == len(f.uni),
			fmt.Sprintf("%s: the CMap has %d entries for %d pairs", f.path,
				len(back), len(f.uni)))
		big := true
		for _, n := range blocks {
			if n > 100 || n == 0 {
				big = false
			}
		}
		ok(big, fmt.Sprintf("%s: a bfchar block holds %v", f.path, blocks))

		// The same input, the same bytes.
		again, err := embed(f.path, f.ask, f.uni, false)
		ok(err == nil && bytes.Equal(again.file, b.file),
			fmt.Sprintf("%s: two embeddings differ", f.path))
	}

	// ------------------------------------------------- what changes
	{
		// A DIFFERENT SUBSET IS A DIFFERENT TAG. 9.6.4: `different
		// subsets in the same PDF file shall have different tags`.
		one, e1 := embed("test/fonts/SubsetLatin.ttf", []int32{36},
			map[int][]rune{36: {'A'}}, false)
		two, e2 := embed("test/fonts/SubsetLatin.ttf", []int32{37},
			map[int][]rune{37: {'B'}}, false)
		if e1 != nil || e2 != nil {
			note("a one-glyph subset was refused")
		} else {
			pass++
			o1, _ := objects(one.file)
			o2, _ := objects(two.file)
			t1 := entry(o1[one.top].body, "BaseFont")
			t2 := entry(o2[two.top].body, "BaseFont")
			ok(t1 != t2, fmt.Sprintf("two subsets share the tag %q", t1))
			ok(strings.HasSuffix(t1, "+Nome-Test"),
				fmt.Sprintf("the tag is not a prefix of the name: %q", t1))
		}
	}

	// FORTY SUBSETS, FORTY TAGS. 9.6.4 says `different subsets in the
	// same PDF file shall have different tags`, which is a claim about
	// COLLISIONS and not about spelling -- and a tag that is six
	// uppercase letters, the same for the same subset and different for
	// two chosen subsets, can still have twenty-six possible values. So
	// forty of them are asked for at once, which no such tag can answer.
	{
		seen := map[string]int{}
		clash := ""
		for g := int32(3); g < 43; g++ {
			b, err := embed("test/fonts/LiberationSansBold.ttf",
				[]int32{g}, map[int][]rune{int(g): {'x'}}, false)
			if err != nil {
				note(fmt.Sprintf("subsetting glyph %d: %v", g, err))
				break
			}
			objs, err := objects(b.file)
			if err != nil {
				note(fmt.Sprintf("subsetting glyph %d: %v", g, err))
				break
			}
			tag := entry(objs[b.top].body, "BaseFont")
			if was, twice := seen[tag]; twice && clash == "" {
				clash = fmt.Sprintf("glyphs %d and %d both got %s", was, g,
					tag)
			}
			seen[tag] = int(g)
		}
		ok(clash == "", clash)
		ok(len(seen) == 40,
			fmt.Sprintf("forty subsets produced %d tags", len(seen)))
	}

	// A STREAM THAT SAYS IT IS COMPRESSED. The bytes here are not, which
	// is the point: Length is what is in the file and Length1 is what the
	// font weighed, and a reader told to inflate them would be told so by
	// Filter alone.
	{
		b, err := embed("test/fonts/SubsetLatin.ttf", []int32{36},
			map[int][]rune{36: {'A'}}, true)
		if err != nil {
			note("the compressed embedding was refused")
		} else {
			pass++
			objs, _ := objects(b.file)
			o := objs[b.top]
			d := objs[refOf(entry(objs[refOf(strings.Trim(
				entry(o.body, "DescendantFonts"), "[] "))].body,
				"FontDescriptor"))]
			prog := objs[refOf(entry(d.body, "FontFile2"))]
			ok(entry(prog.body, "Filter") == "/FlateDecode",
				fmt.Sprintf("Filter is %q", entry(prog.body, "Filter")))
			ok(entry(prog.body, "Length1") == strconv.Itoa(len(b.sub)),
				fmt.Sprintf("Length1 is %q", entry(prog.body, "Length1")))
			ok(entry(prog.body, "Length") == strconv.Itoa(len(b.body)),
				fmt.Sprintf("Length is %q and the stream is %d bytes",
					entry(prog.body, "Length"), len(b.body)))
			ok(len(b.body) < len(b.sub),
				fmt.Sprintf("the compressed program is %d bytes and the"+
					" font is %d", len(b.body), len(b.sub)))
			ok(bytes.Equal(prog.data, b.body),
				"the compressed stream is not the compressed bytes")
			// AND IT INFLATES BACK TO THE FONT, which is the only thing
			// that makes Length1 mean anything.
			zr, err := zlib.NewReader(bytes.NewReader(prog.data))
			if err != nil {
				note(fmt.Sprintf("the stream is not zlib: %v", err))
			} else {
				back, _ := io.ReadAll(zr)
				ok(bytes.Equal(back, b.sub),
					fmt.Sprintf("the stream inflates to %d bytes and the"+
						" font is %d", len(back), len(b.sub)))
			}
		}
	}

	// ------------------------------------------- and the same sideways
	//
	// §9.7.4.3's vertical metrics, which apply `only to CIDFonts used
	// for vertical writing` -- and which way a CIDFont is used is
	// decided by the CMap, so the two claims are that the encoding says
	// vertical and that the numbers beside it are the font's.
	//
	// EVERY NUMBER IS RECOMPUTED FROM `vhea`, `vmtx` AND `glyf` by the
	// readers above, which share no code with nome. The vertical origin
	// is the interesting one: `vmtx` stores a top side BEARING, a gap
	// above the glyph, and PDF wants a position -- so `yMax + tsb`, and
	// a font-wide value would be wrong for every glyph of a different
	// height.
	{
		vb, err := embedAt("test/fonts/VerticalLatin.ttf",
			[]int32{36, 37, 38, 97}, map[int][]rune{36: {'A'}, 37: {'B'},
				38: {'C'}, 97: {0xE9}}, false, 1)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		objs, err := objects(vb.file)
		if err != nil {
			note(fmt.Sprintf("the vertical font: %v", err))
		} else {
			pass++
			top := objs[vb.top]
			ok(entry(top.body, "Encoding") == "/Identity-V",
				fmt.Sprintf("a vertical font is encoded %q",
					entry(top.body, "Encoding")))
			cid := objs[refOf(strings.Trim(entry(top.body,
				"DescendantFonts"), "[] "))]
			src := vb.src
			upem := u16(tableOf(src, "head"), 18)
			vhea := tableOf(src, "vhea")
			// DW2 is the pair for the glyphs W2 does not name: the
			// font's vertical ascender, and the advance every glyph
			// past `numOfLongVerMetrics` already shares.
			wantDw2 := fmt.Sprintf("[ %d %d ]",
				scale(i16(vhea, 4), upem),
				-scale(vAdvanceOf(src, u16(vhea, 34)-1), upem))
			ok(entry(cid.body, "DW2") == wantDw2,
				fmt.Sprintf("DW2 is %q and the font says %q",
					entry(cid.body, "DW2"), wantDw2))

			got, err := heightsOf(entry(cid.body, "W2"))
			if err != nil {
				note(fmt.Sprintf("the vertical font: %v", err))
			} else {
				pass++
				wrong, missing := 0, 0
				for _, g := range vb.kept {
					want := [3]int{
						-scale(vAdvanceOf(src, g), upem),
						scale(advanceOf(src, g), upem) / 2,
						scale(yMaxOf(src, g)+tsbOf(src, g), upem),
					}
					if v, there := got[g]; !there {
						missing++
					} else if v != want {
						wrong++
						if wrong == 1 {
							note(fmt.Sprintf("glyph %d is %v and the font"+
								" says %v", g, v, want))
						}
					}
				}
				ok(missing == 0,
					fmt.Sprintf("%d of %d kept glyphs have no W2 entry",
						missing, len(vb.kept)))
				ok(wrong == 0,
					fmt.Sprintf("%d of %d W2 entries are not the font's",
						wrong, len(vb.kept)))
				// AND THE POSITION VECTOR'S x IS HALF THE WIDTH THIS
				// FILE ALREADY GAVE, which §9.7.4.3 makes the default
				// and W2 has to repeat -- so the two numbers in the
				// file agree with each other, not only with the font.
				w, e := widthsOf(entry(cid.body, "W"))
				if e == nil {
					off := 0
					for _, g := range vb.kept {
						if got[g][1] != w[g]/2 {
							off++
						}
					}
					ok(off == 0,
						fmt.Sprintf("%d position vectors are not half the"+
							" width the same file gives", off))
				}
				// AND NO TWO GLYPHS AGREE, which is what makes the
				// three columns distinguishable: the corpus font's
				// advances are 900 + 7i and its bearings -13 - 3i, so
				// a reader that returned the wrong field would return a
				// number that belongs to nobody.
				seen := map[[3]int]bool{}
				dup := 0
				for _, g := range vb.kept {
					if seen[got[g]] {
						dup++
					}
					seen[got[g]] = true
				}
				ok(dup == 0,
					fmt.Sprintf("%d glyphs share a vertical triple", dup))
			}
		}
	}

	// AND GHOSTSCRIPT IS ASKED WHERE THE INK WENT, which is the claim a
	// dictionary cannot make: that a reader USES the metrics. The same
	// four glyphs at the same size, once through `Identity-H` and once
	// through `Identity-V`, and `-sDEVICE=bbox` prints the box it drew
	// into -- so the two answers can be compared without an image, a
	// reference file or a tolerance.
	//
	// HORIZONTAL IS WIDER THAN TALL AND VERTICAL IS TALLER THAN WIDE.
	// That is not a restatement of the numbers: a W2 array a reader
	// ignored, or whose displacement had the wrong sign, would put the
	// four glyphs in one place or off the top of the page, and either
	// leaves a box that is not this shape.
	if gsPath, err := exec.LookPath("gs"); err == nil {
		work, err := os.MkdirTemp("", "nome-pdffont")
		if err == nil {
			defer os.RemoveAll(work)
			box := func(name string, src []byte, vertical int32) (w, h int,
				ok bool) {
				file := showPage(src, vertical)
				if file == nil {
					return 0, 0, false
				}
				path := filepath.Join(work, name+".pdf")
				os.WriteFile(path, file, 0644)
				cmd := exec.Command(gsPath, "-q", "-dNOPAUSE", "-dBATCH",
					"-sDEVICE=bbox", path)
				var sb bytes.Buffer
				cmd.Stderr = &sb
				if cmd.Run() != nil {
					note(fmt.Sprintf("gs will not render %s: %s", name,
						sb.String()))
					return 0, 0, false
				}
				for _, line := range strings.Split(sb.String(), "\n") {
					if !strings.HasPrefix(line, "%%BoundingBox:") {
						continue
					}
					var a, b, c, d int
					fmt.Sscanf(line, "%%%%BoundingBox: %d %d %d %d",
						&a, &b, &c, &d)
					return c - a, d - b, true
				}
				note(fmt.Sprintf("gs printed no bounding box for %s: %s",
					name, sb.String()))
				return 0, 0, false
			}
			vsrc, err := os.ReadFile(filepath.Join(repo,
				"test/fonts/VerticalLatin.ttf"))
			if err != nil {
				fmt.Printf("  FAIL %v\n", err)
				os.Exit(1)
			}
			hw, hh, okh := box("horizontal", vsrc, 0)
			vw, vh, okv := box("vertical", vsrc, 1)
			if okh && okv {
				pass++
				ok(hw > hh,
					fmt.Sprintf("four glyphs set across are %dx%d", hw, hh))
				ok(vh > vw,
					fmt.Sprintf("four glyphs set down are %dx%d", vw, vh))
				// AND FAR ENOUGH DOWN TO BE FOUR GLYPHS. The run's
				// height is at least the three advances between the
				// four origins, which is a number out of `vmtx` at 24
				// points -- a reader that ignored `W2` would stack
				// them in one place and leave a box one glyph tall.
				upem := u16(tableOf(vsrc, "head"), 18)
				least := 0
				for _, g := range []int{36, 37, 38} {
					least += 24 * scale(vAdvanceOf(vsrc, g), upem) / 1000
				}
				ok(vh >= least,
					fmt.Sprintf("set down, four glyphs reach %d points and"+
						" three advances are %d", vh, least))
			}
		}
	}

	// ------------------------------------------- and a compact program
	//
	// §9.7.4.2's other kind of CIDFont. THE KIND IS NOT A CHOICE AND NOT
	// AN ARGUMENT: a `CFF ` table is what makes the program compact, so
	// `pf-compact` reads the font rather than being told -- and three
	// things follow from it. Table 117's `Subtype` is `CIDFontType0`,
	// Table 122's font file key is `FontFile3` with a stream `Subtype`
	// of `CIDFontType0C` and no `Length1`, and there is NO
	// `CIDToGIDMap`: Table 117 gives that as `(CIDFontType2 only)`, and
	// §9.7.4.2 says that for a CFF whose Top DICT does not use CIDFont
	// operators -- the only kind `nome.cffsubset` writes -- `the CIDs
	// shall be used directly as GID values`.
	{
		src, err := os.ReadFile(filepath.Join(repo,
			"test/cff/SubsetLatinCFF.otf"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		ask := []int32{36, 38, 97}
		file, sub, keep := cffPage(src, ask)
		if file == nil {
			note("the compact font was not embedded")
		} else {
			pass++
			objs, err := objects(file)
			if err != nil {
				note(fmt.Sprintf("the compact font: %v", err))
			} else {
				pass++
				var top object
				for _, o := range objs {
					if entry(o.body, "Subtype") == "/Type0" {
						top = o
					}
				}
				cid := objs[refOf(strings.Trim(entry(top.body,
					"DescendantFonts"), "[] "))]
				ok(entry(cid.body, "Subtype") == "/CIDFontType0",
					fmt.Sprintf("a CFF went in as %q",
						entry(cid.body, "Subtype")))
				ok(entry(cid.body, "CIDToGIDMap") == "",
					fmt.Sprintf("a Type 0 CIDFont has CIDToGIDMap %q",
						entry(cid.body, "CIDToGIDMap")))
				d := objs[refOf(entry(cid.body, "FontDescriptor"))]
				ok(entry(d.body, "FontFile2") == "" &&
					entry(d.body, "FontFile3") != "",
					fmt.Sprintf("the descriptor names FontFile2 %q and"+
						" FontFile3 %q", entry(d.body, "FontFile2"),
						entry(d.body, "FontFile3")))
				prog := objs[refOf(entry(d.body, "FontFile3"))]
				ok(entry(prog.body, "Subtype") == "/CIDFontType0C",
					fmt.Sprintf("the program's Subtype is %q",
						entry(prog.body, "Subtype")))
				ok(entry(prog.body, "Length1") == "",
					fmt.Sprintf("a FontFile3 carries Length1 %q",
						entry(prog.body, "Length1")))
				ok(bytes.Equal(prog.data, sub),
					fmt.Sprintf("the stream is %d bytes and the subset is"+
						" %d", len(prog.data), len(sub)))
				// AND THE WIDTHS ARE STILL THE FONT'S. An OTF keeps
				// `hmtx` whatever its outlines are in, so `W` is read
				// the same way for both kinds -- which is worth
				// asserting here because it is the one part of the
				// dictionary that did NOT change.
				got, e := widthsOf(entry(cid.body, "W"))
				if e != nil {
					note(fmt.Sprintf("the compact font's W: %v", e))
				} else {
					pass++
					upem := u16(tableOf(src, "head"), 18)
					wrong := 0
					for _, g := range ask {
						if got[int(g)] != scale(advanceOf(src, int(g)),
							upem) {
							wrong++
						}
					}
					ok(wrong == 0,
						fmt.Sprintf("%d of %d widths are not the font's",
							wrong, len(ask)))
				}
				_ = keep
			}

			// AND GHOSTSCRIPT DRAWS IT, which is the claim no
			// dictionary makes: a CIDFontType0 whose charstrings a
			// reader can find and run. The ink is asked for by
			// `-sDEVICE=bbox`, so there is no image and no tolerance --
			// three glyphs at 24 points cover something, and a font
			// whose CharStrings INDEX a reader could not walk covers
			// nothing at all.
			if gsPath, err := exec.LookPath("gs"); err == nil {
				work, err := os.MkdirTemp("", "nome-pdfcff")
				if err == nil {
					defer os.RemoveAll(work)
					path := filepath.Join(work, "compact.pdf")
					os.WriteFile(path, file, 0644)
					cmd := exec.Command(gsPath, "-q", "-dNOPAUSE",
						"-dBATCH", "-sDEVICE=bbox", path)
					var sb bytes.Buffer
					cmd.Stderr = &sb
					if cmd.Run() != nil {
						note(fmt.Sprintf("gs will not render the compact"+
							" font: %s", sb.String()))
					} else {
						pass++
						w, h := 0, 0
						for _, line := range strings.Split(sb.String(),
							"\n") {
							if !strings.HasPrefix(line, "%%BoundingBox:") {
								continue
							}
							var a, b2, c, dd int
							fmt.Sscanf(line,
								"%%%%BoundingBox: %d %d %d %d",
								&a, &b2, &c, &dd)
							w, h = c-a, dd-b2
						}
						ok(w > 20 && h > 10,
							fmt.Sprintf("three compact glyphs at 24 points"+
								" cover %dx%d points", w, h))
					}
				}
			}
		}
	}

	// AND A FONT WITHOUT VERTICAL METRICS IS REFUSED. CSS Writing Modes
	// 4 §4.3 allows a UA to synthesise them and `nome.metrics` does not,
	// so this is the one place the refusal can be stated: a file written
	// out of zeroes would draw every glyph on top of the last.
	{
		hb, err := embedAt("test/fonts/SubsetLatin.ttf", []int32{36},
			map[int][]rune{36: {'A'}}, false, 1)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		ok(hb.top < 0,
			fmt.Sprintf("a font with no vhea was embedded vertically as"+
				" object %d", hb.top))
		ok(!bytes.Contains(hb.file, []byte("/Identity-V")) &&
			!bytes.Contains(hb.file, []byte("/DW2")),
			"the refused vertical font left something in the file")
	}

	// AN ITALIC FONT LEANS. Every font in test/fonts is upright, so
	// ItalicAngle was zero whatever this module did with it -- the same
	// blindness the subsetter's transforms had. `post`'s italicAngle is
	// damaged here in a font that works, which is how the field gets to
	// be a number rather than a default.
	{
		whole, err := os.ReadFile(filepath.Join(repo,
			"test/fonts/SubsetLatin.ttf"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		d := append([]byte(nil), whole...)
		n := int(d[4])<<8 | int(d[5])
		at := -1
		for i := 0; i < n; i++ {
			if string(d[12+16*i:16+16*i]) == "post" {
				at = int(d[12+16*i+8])<<24 | int(d[12+16*i+9])<<16 |
					int(d[12+16*i+10])<<8 | int(d[12+16*i+11])
			}
		}
		if at < 0 {
			note("SubsetLatin has no post table")
		} else {
			// -12 degrees, as a 16.16 fixed number.
			d[at+4], d[at+5] = 0xFF, 0xF4
			d[at+6], d[at+7] = 0, 0
			keep := port.NewCells()
			fontsubset.SbKeepNone(d, keep)
			fontsubset.SbAsk(keep, 36)
			fontsubset.SbClose(keep, d)
			sub, lo, dir := port.NewCells(), port.NewCells(), port.NewCells()
			fontsubset.SbSubset(d, keep, sub, lo, dir)
			pairs := port.NewCells()
			port.CellsPush(pairs, 36)
			port.CellsPush(pairs, 'A')
			out, xref := port.NewCells(), port.NewCells()
			base, tmp := port.NewCells(), port.NewCells()
			pdfwrite.PwBegin(out, xref)
			top := pdffont.PfEmbed(d, sub, port.CellsLen(sub), 0, keep,
				cellsOf([]byte("Slanted")), pairs, 0, out, xref, base, tmp, port.NewCells())
			objs, err := objects(bytesOf(out))
			if err != nil {
				note(fmt.Sprintf("the slanted font: %v", err))
			} else {
				pass++
				cidNum := refOf(strings.Trim(entry(objs[int(top)].body,
					"DescendantFonts"), "[] "))
				dd := objs[refOf(entry(objs[cidNum].body, "FontDescriptor"))]
				ok(entry(dd.body, "ItalicAngle") == "-12",
					fmt.Sprintf("a font leaning 12 degrees has ItalicAngle"+
						" %q", entry(dd.body, "ItalicAngle")))
			}
		}
	}

	// AND A HUNDRED AND ONE PAIRS ARE TWO BLOCKS.
	{
		uni := map[int][]rune{}
		var ask []int32
		for i := 0; i < 101; i++ {
			uni[i+2] = []rune{rune('a' + i%26)}
			ask = append(ask, int32(i+2))
		}
		b, err := embed("test/fonts/LiberationSansBold.ttf", ask, uni, false)
		if err != nil {
			note("the hundred-and-one embedding was refused")
		} else {
			pass++
			objs, _ := objects(b.file)
			u := objs[refOf(entry(objs[b.top].body, "ToUnicode"))]
			back, blocks, err := cmapOf(string(u.data))
			ok(err == nil && len(blocks) == 2 && blocks[0] == 100 &&
				blocks[1] == 1,
				fmt.Sprintf("101 pairs went into blocks %v", blocks))
			ok(len(back) == 101,
				fmt.Sprintf("101 pairs came back as %d", len(back)))
		}
	}

	fmt.Printf("  %d fonts embedded, %d programs opened by hb-subset\n",
		len(fonts), opened)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pdffont: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
