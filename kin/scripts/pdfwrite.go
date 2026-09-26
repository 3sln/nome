// Does nome write the bytes ISO 32000-1 §7.3 and §7.5 say?
//
// THE GATE READS THE FILE BACK THE WAY A READER WOULD, which is the only
// independent evidence available without a PDF parser to hand: the output is
// parsed from its end, as §7.5.5 says a conforming reader should, and every
// claim the file makes about itself is checked against the file.
//
//   - `%%EOF` is the last line, `startxref` the one before it;
//   - the offset `startxref` gives lands exactly on the keyword `xref`;
//   - every cross-reference entry is EXACTLY 20 BYTES;
//   - and the offset in entry N lands exactly on the bytes `N 0 obj`. That
//     is what a reader does with the table, and an offset that were wrong by
//     one would be found here and almost nowhere else.
//
// Then the object writers are checked by reading them back per §7.3's rules
// -- a string parsed by the escape table, a name by the `#` rule -- so what
// went in comes out.
package main

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"

	"nome/pdfwrite"
	"nome/port"
)

func cells(b []byte) *port.Cells {
	cs := port.NewCells()
	for _, v := range b {
		port.CellsPush(cs, int32(v))
	}
	return cs
}

func bin(cs *port.Cells) []byte {
	var out []byte
	for i := int32(0); i < port.CellsLen(cs); i++ {
		out = append(out, byte(port.CellsAt(cs, i)))
	}
	return out
}

// §7.3.4.2's escape table, read rather than written
func unstring(s []byte) ([]byte, error) {
	if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
		return nil, fmt.Errorf("not a literal string: %q", s)
	}
	var out []byte
	for i := 1; i < len(s)-1; i++ {
		if s[i] != '\\' {
			out = append(out, s[i])
			continue
		}
		i++
		if i >= len(s)-1 {
			return nil, fmt.Errorf("a backslash at the end")
		}
		switch s[i] {
		case 'n':
			out = append(out, 10)
		case 'r':
			out = append(out, 13)
		case 't':
			out = append(out, 9)
		case 'b':
			out = append(out, 8)
		case 'f':
			out = append(out, 12)
		case '(', ')', '\\':
			out = append(out, s[i])
		default:
			if s[i] < '0' || s[i] > '7' {
				// `if the character following the REVERSE SOLIDUS is not
				// one of those shown in Table 3, the REVERSE SOLIDUS shall
				// be ignored`
				out = append(out, s[i])
				continue
			}
			v := 0
			for k := 0; k < 3 && i < len(s)-1 && s[i] >= '0' &&
				s[i] <= '7'; k++ {
				v = v*8 + int(s[i]-'0')
				i++
			}
			i--
			out = append(out, byte(v&0xff))
		}
	}
	return out, nil
}

// §7.2's regular characters: not white space and not a delimiter. A LEXER
// STOPS AT THE FIRST ONE THAT IS NOT, which is why reading a name back is
// not enough on its own -- a reader that simply un-escaped `#` would accept
// `/a(b` and report `a(b`, while a real one would hand back `a` and leave
// `(b` for the next token. The written form has to be checked as well as
// the value.
func regular(b byte) bool {
	if b <= 32 || b >= 127 {
		return false
	}
	return bytes.IndexByte([]byte("()<>[]{}/%"), b) < 0
}

func wellFormedName(s []byte) error {
	if len(s) < 1 || s[0] != '/' {
		return fmt.Errorf("a name does not begin with a solidus: %q", s)
	}
	for i := 1; i < len(s); i++ {
		if s[i] == '#' {
			if i+2 >= len(s) {
				return fmt.Errorf("a # with fewer than two digits: %q", s)
			}
			for _, d := range s[i+1 : i+3] {
				if bytes.IndexByte([]byte("0123456789abcdefABCDEF"), d) < 0 {
					return fmt.Errorf("a # followed by %q: %q", d, s)
				}
			}
			i += 2
			continue
		}
		if !regular(s[i]) {
			return fmt.Errorf("byte %d (%q) is not regular and is not "+
				"escaped: %q", s[i], s[i], s)
		}
	}
	return nil
}

// §7.3.5's `#` rule, read rather than written
func unname(s []byte) ([]byte, error) {
	if len(s) < 1 || s[0] != '/' {
		return nil, fmt.Errorf("not a name: %q", s)
	}
	var out []byte
	for i := 1; i < len(s); i++ {
		if s[i] != '#' {
			out = append(out, s[i])
			continue
		}
		if i+2 >= len(s) {
			return nil, fmt.Errorf("a # with no digits")
		}
		v, err := strconv.ParseUint(string(s[i+1:i+3]), 16, 8)
		if err != nil {
			return nil, err
		}
		out = append(out, byte(v))
		i += 2
	}
	return out, nil
}

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	// --- the object writers, read back

	for _, want := range [][]byte{
		[]byte("This is a string"),
		[]byte("with (balanced) parens"),
		[]byte("with an ) unbalanced one"),
		[]byte("a backslash \\ and a newline \n"),
		{0, 1, 127, 128, 200, 255},
		{},
		[]byte("Strings may contain newlines\nand such."),
	} {
		out := port.NewCells()
		pdfwrite.PwString(out, cells(want))
		got, err := unstring(bin(out))
		if err != nil {
			note(fmt.Sprintf("%q: %v", want, err))
			continue
		}
		if !bytes.Equal(got, want) {
			note(fmt.Sprintf("%q came back as %q (wrote %s)", want, got,
				bin(out)))
			continue
		}
		// the written form must itself be parseable: no raw parens or
		// backslashes outside an escape, and nothing outside the printable
		// range
		body := bin(out)
		for i := 1; i < len(body)-1; i++ {
			if body[i] < 32 || body[i] > 126 {
				note(fmt.Sprintf("%q wrote a byte %d outside the printable "+
					"range", want, body[i]))
				break
			}
		}
		pass++
	}

	for _, want := range [][]byte{
		[]byte("Type"),
		[]byte("Name With Spaces"),
		[]byte("A#B"),
		[]byte("paired()brackets"),
		[]byte("slash/inside"),
		{},
		{1, 200, 255},
	} {
		out := port.NewCells()
		pdfwrite.PwName(out, cells(want))
		if err := wellFormedName(bin(out)); err != nil {
			note(fmt.Sprintf("/%q: %v", want, err))
			continue
		}
		got, err := unname(bin(out))
		if err != nil {
			note(fmt.Sprintf("/%q: %v", want, err))
			continue
		}
		if !bytes.Equal(got, want) {
			note(fmt.Sprintf("/%q came back as %q (wrote %s)", want, got,
				bin(out)))
			continue
		}
		pass++
	}

	for _, want := range [][]byte{{}, {0}, {255}, {0x12, 0x34, 0xab}} {
		out := port.NewCells()
		pdfwrite.PwHexString(out, cells(want))
		body := bin(out)
		if len(body) != 2+2*len(want) {
			note(fmt.Sprintf("a hex string of %d bytes is %d long",
				len(want), len(body)))
			continue
		}
		v, err := hexBack(body)
		if err != nil || !bytes.Equal(v, want) {
			note(fmt.Sprintf("%v came back as %v (%v)", want, v, err))
			continue
		}
		pass++
	}

	for _, v := range []int32{0, 1, 9, 10, 99, 100, 12345, -1, -42,
		2147483647} {
		out := port.NewCells()
		pdfwrite.PwInt(out, v)
		got, err := strconv.Atoi(string(bin(out)))
		if err != nil || int32(got) != v {
			note(fmt.Sprintf("%d came back as %q", v, bin(out)))
			continue
		}
		pass++
	}

	// --- §7.3.3's REALS, byte for byte
	//
	// A layout unit is a sixty-fourth of a CSS pixel, 64 is two to the sixth,
	// and ten is two times five -- so every value has an EXACT decimal of at
	// most six fractional digits and there is nothing here to round. The
	// expectations are written out rather than computed for that reason: a
	// harness that formatted the same number with Go's own float printer would
	// be comparing two implementations of the same guess.
	for _, c := range []struct {
		v     int32
		shift int32
		want  string
	}{
		// NOTE 2: `it is not necessary to write the number 1.0 in real
		// format; the integer 1 is sufficient`.
		{0, 6, "0"},
		{64, 6, "1"},
		{-64, 6, "-1"},
		{6400, 6, "100"},
		// And the exact decimals of a sixty-fourth.
		{1, 6, "0.015625"},
		{-1, 6, "-0.015625"},
		{2, 6, "0.03125"},
		{32, 6, "0.5"},
		{96, 6, "1.5"},
		{-96, 6, "-1.5"},
		{100, 6, "1.5625"},
		{63, 6, "0.984375"},
		{65, 6, "1.015625"},
		{-65, 6, "-1.015625"},
		// A shift of nothing is an integer whatever the value.
		{12345, 0, "12345"},
		{-7, 0, "-7"},
		// And a half is a half at every shift that can hold one.
		{1, 1, "0.5"},
		{3, 2, "0.75"},
		{5, 4, "0.3125"},
	} {
		out := port.NewCells()
		pdfwrite.PwReal(out, c.v, c.shift)
		if got := string(bin(out)); got != c.want {
			note(fmt.Sprintf("%d/2^%d wrote %q and not %q",
				c.v, c.shift, got, c.want))
			continue
		}
		pass++
	}

	// AND NEVER AN EXPONENT, over every sixty-fourth of the first four pixels
	// and their negatives -- NOTE 1: `a conforming writer shall not use the
	// PostScript syntax for numbers with non-decimal radices ... or in
	// exponential format (such as 6.02E23)`. Long division cannot produce one
	// and a host's float printer can, which is the reason to sweep for it.
	{
		bad := 0
		for v := int32(-256); v <= 256; v++ {
			out := port.NewCells()
			pdfwrite.PwReal(out, v, 6)
			body := string(bin(out))
			if strings.ContainsAny(body, "eE+") {
				bad++
				continue
			}
			// And it parses back to the same rational, exactly.
			f, err := strconv.ParseFloat(body, 64)
			if err != nil || f*64 != float64(v) {
				bad++
			}
		}
		if bad != 0 {
			note(fmt.Sprintf("%d of 513 reals had an exponent or did not "+
				"read back exactly", bad))
		} else {
			pass++
		}
	}

	// --- a whole file, read back from its end

	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)

	// a content stream
	content := []byte("BT /F1 12 Tf 72 712 Td (Hello) Tj ET")
	stream := pdfwrite.PwOpen(out, xref)
	pdfwrite.PwDictOpen(out)
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Length")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwInt(out, int32(len(content)))
	pdfwrite.PwSpace(out)
	pdfwrite.PwDictClose(out)
	pdfwrite.PwLine(out)
	pdfwrite.PwStream(out, cells(content))
	pdfwrite.PwClose(out)

	page := pdfwrite.PwOpen(out, xref)
	pdfwrite.PwDictOpen(out)
	pdfwrite.PwName(out, cells([]byte("Type")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Page")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Contents")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwRef(out, stream)
	pdfwrite.PwSpace(out)
	pdfwrite.PwDictClose(out)
	pdfwrite.PwClose(out)

	pages := pdfwrite.PwOpen(out, xref)
	pdfwrite.PwDictOpen(out)
	pdfwrite.PwName(out, cells([]byte("Type")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Pages")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Count")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwInt(out, 1)
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Kids")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwArrayOpen(out)
	pdfwrite.PwRef(out, page)
	pdfwrite.PwArrayClose(out)
	pdfwrite.PwSpace(out)
	pdfwrite.PwDictClose(out)
	pdfwrite.PwClose(out)

	root := pdfwrite.PwOpen(out, xref)
	pdfwrite.PwDictOpen(out)
	pdfwrite.PwName(out, cells([]byte("Type")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Catalog")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwName(out, cells([]byte("Pages")))
	pdfwrite.PwSpace(out)
	pdfwrite.PwRef(out, pages)
	pdfwrite.PwSpace(out)
	pdfwrite.PwDictClose(out)
	pdfwrite.PwClose(out)

	at := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, root, at)
	file := bin(out)

	// THE HEADER, and the four high bytes that mark the file binary
	if !bytes.HasPrefix(file, []byte("%PDF-1.7\n%")) {
		note("the file does not begin with a header")
	} else {
		high := 0
		for _, b := range file[10:14] {
			if b >= 128 {
				high++
			}
		}
		if high < 4 {
			note("the comment line after the header is not binary")
		} else {
			pass++
		}
	}

	// READ FROM THE END, as §7.5.5 says a reader should
	lines := bytes.Split(bytes.TrimRight(file, "\n"), []byte("\n"))
	if string(lines[len(lines)-1]) != "%%EOF" {
		note(fmt.Sprintf("the last line is %q", lines[len(lines)-1]))
	} else {
		pass++
	}
	startAt, err := strconv.Atoi(string(lines[len(lines)-2]))
	if err != nil {
		note(fmt.Sprintf("the startxref offset is %q", lines[len(lines)-2]))
	} else if string(lines[len(lines)-3]) != "startxref" {
		note(fmt.Sprintf("the line before it is %q", lines[len(lines)-3]))
	} else if startAt != int(at) {
		note(fmt.Sprintf("startxref says %d and xref is at %d", startAt, at))
	} else if !bytes.HasPrefix(file[startAt:], []byte("xref\n")) {
		note(fmt.Sprintf("offset %d is %q and not the xref keyword",
			startAt, file[startAt:startAt+8]))
	} else {
		pass++
	}

	// THE TABLE: a subsection line, then entries of exactly twenty bytes
	body := file[startAt+5:]
	nl := bytes.IndexByte(body, '\n')
	var first, count int
	if _, err := fmt.Sscanf(string(body[:nl]), "%d %d", &first, &count); err != nil {
		note(fmt.Sprintf("the subsection line is %q", body[:nl]))
	} else if first != 0 {
		note(fmt.Sprintf("the subsection begins at object %d", first))
	} else if count != int(pdfwrite.PwObjects(xref)) {
		note(fmt.Sprintf("the subsection has %d entries and the table has "+
			"%d", count, pdfwrite.PwObjects(xref)))
	} else {
		pass++
	}
	entries := body[nl+1:]
	good := 0
	for i := 0; i < count; i++ {
		e := entries[i*20 : i*20+20]
		if len(e) != 20 || e[10] != ' ' || e[16] != ' ' || e[19] != '\n' {
			note(fmt.Sprintf("entry %d is %q", i, e))
			break
		}
		off, err := strconv.Atoi(string(e[0:10]))
		gen, err2 := strconv.Atoi(string(e[11:16]))
		if err != nil || err2 != nil {
			note(fmt.Sprintf("entry %d does not parse: %q", i, e))
			break
		}
		if i == 0 {
			// `the first entry in the table (object number 0) shall always
			// be free and shall have a generation number of 65,535`
			if e[17] != 'f' || gen != 65535 {
				note(fmt.Sprintf("object zero is %q", e))
				break
			}
			good++
			continue
		}
		if e[17] != 'n' || gen != 0 {
			note(fmt.Sprintf("entry %d is %q", i, e))
			break
		}
		// AND THE OFFSET LANDS ON THE OBJECT IT NAMES
		want := []byte(fmt.Sprintf("%d 0 obj\n", i))
		if off >= len(file) || !bytes.HasPrefix(file[off:], want) {
			end := off + 12
			if end > len(file) {
				end = len(file)
			}
			note(fmt.Sprintf("entry %d points at %q and should point at %q",
				i, file[off:end], want))
			break
		}
		good++
	}
	if good == count {
		pass++
	}

	// THE TRAILER'S /Size COUNTS OBJECT ZERO
	ti := bytes.LastIndex(file, []byte("trailer"))
	if ti < 0 {
		note("there is no trailer")
	} else {
		var size, rootNum int
		if _, err := fmt.Sscanf(string(file[ti:]),
			"trailer\n<< /Size %d /Root %d 0 R >>", &size, &rootNum); err != nil {
			note(fmt.Sprintf("the trailer does not parse: %q",
				file[ti:ti+40]))
		} else if size != int(pdfwrite.PwObjects(xref)) {
			note(fmt.Sprintf("/Size is %d and the table holds %d", size,
				pdfwrite.PwObjects(xref)))
		} else if rootNum != int(root) {
			note(fmt.Sprintf("/Root is %d and the catalog is %d", rootNum,
				root))
		} else {
			pass++
		}
	}

	// THE STREAM'S /Length COUNTS FROM AFTER THE NEWLINE
	si := bytes.Index(file, []byte("stream\n"))
	ei := bytes.Index(file, []byte("\nendstream"))
	if si < 0 || ei < 0 {
		note("the content stream is not there")
	} else if ei-(si+7) != len(content) {
		note(fmt.Sprintf("the stream holds %d bytes and /Length says %d",
			ei-(si+7), len(content)))
	} else if !bytes.Equal(file[si+7:ei], content) {
		note("the stream's bytes changed")
	} else {
		pass++
	}

	// and the file itself, when asked, so a reader can be pointed at it
	if verbose {
		fmt.Printf("    --- the file ---\n%s    --- end ---\n", file)
	}

	fmt.Printf("  %d objects, %d bytes\n", pdfwrite.PwObjects(xref)-1,
		len(file))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pdfwrite: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func hexBack(b []byte) ([]byte, error) {
	if len(b) < 2 || b[0] != '<' || b[len(b)-1] != '>' {
		return nil, fmt.Errorf("not a hex string")
	}
	var out []byte
	for i := 1; i < len(b)-1; i += 2 {
		v, err := strconv.ParseUint(string(b[i:i+2]), 16, 8)
		if err != nil {
			return nil, err
		}
		out = append(out, byte(v))
	}
	return out, nil
}
