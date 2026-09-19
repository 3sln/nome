// Does nome inflate what zlib deflated?
//
// THE STREAMS COME FROM zlib AND NOT FROM NOME, which is the whole design of
// this gate. A decompressor checked against its own compressor proves the
// two agree and nothing else; here the plaintext is the input, an
// independent compressor made the stream, and nome has to arrive back at the
// plaintext. The expected answer was never nome's to choose (D244).
//
// The corpus also carries RFC 1951 §3.2.5's two tables and §3.2.7's
// permutation, transcribed from the vendored text, because the module
// DERIVES those rather than storing them -- and a closed form that agrees
// with the table everywhere is worth having while one that is merely
// plausible is not.
//
// Four invariants beyond the round trip:
//
//   - a canonical Huffman table built from code lengths assigns every symbol
//     with a non-zero length a distinct code, and none to a symbol with zero;
//   - decoding is the inverse of that assignment, symbol for symbol;
//   - a truncated stream is reported as truncated rather than decoded into
//     something shorter;
//   - and corrupting a stored block's NLEN is caught, that being the one
//     check the format carries.
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/inflate"
	"nome/port"
)

type stream struct {
	name  string
	line  int
	src   []byte
	wrap  []byte
	plain []byte
}

type corpus struct {
	streams                           []stream
	lengthBase, lengthExtra           []int32
	distBase, distExtra, clenOrder    []int32
}

func readCases(path string) (*corpus, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c := &corpus{}
	name := ""
	var pending *stream
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "#") {
			name = strings.TrimSpace(strings.TrimPrefix(s, "#"))
			continue
		}
		fs := strings.Fields(s)
		nums := func() ([]int32, error) {
			var out []int32
			for _, t := range fs[1:] {
				v, err := strconv.Atoi(t)
				if err != nil {
					return nil, err
				}
				out = append(out, int32(v))
			}
			return out, nil
		}
		// an empty payload writes the keyword alone, which is what the
		// empty stream looks like
		arg := ""
		if len(fs) > 1 {
			arg = fs[1]
		}
		switch fs[0] {
		case "stream":
			b, err := hex.DecodeString(arg)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			c.streams = append(c.streams, stream{name: name, line: n,
				src: b})
			pending = &c.streams[len(c.streams)-1]
		case "zstream":
			if pending == nil {
				return nil, fmt.Errorf("%s:%d: a zstream with no stream",
					path, n)
			}
			b, err := hex.DecodeString(arg)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			pending.wrap = b
		case "plain":
			if pending == nil {
				return nil, fmt.Errorf("%s:%d: a plain with no stream",
					path, n)
			}
			b, err := hex.DecodeString(arg)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			pending.plain = b
			pending = nil
		case "lengthbase", "lengthextra", "distbase", "distextra",
			"clenorder":
			v, err := nums()
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			switch fs[0] {
			case "lengthbase":
				c.lengthBase = v
			case "lengthextra":
				c.lengthExtra = v
			case "distbase":
				c.distBase = v
			case "distextra":
				c.distExtra = v
			case "clenorder":
				c.clenOrder = v
			}
		default:
			return nil, fmt.Errorf("%s:%d: %q is not a corpus line", path, n,
				fs[0])
		}
	}
	return c, sc.Err()
}

func cells(b []byte) *port.Cells {
	cs := port.NewCells()
	for _, v := range b {
		port.CellsPush(cs, int32(v))
	}
	return cs
}

func numbers(v []int32) *port.Cells {
	cs := port.NewCells()
	for _, x := range v {
		port.CellsPush(cs, x)
	}
	return cs
}

// A GATE THAT DIES CANNOT SAY WHAT WAS WRONG (D356). Corrupt INPUT is the
// module's business and it reports it; an arena read past its end is a
// broken internal invariant, several calls below anything this can check
// first. Recovering names it instead of taking the process down.
const wentOutside = int32(-99)

func wrapped(src []byte) (out []byte, code int32) {
	o := port.NewCells()
	st, a, b := port.NewCells(), port.NewCells(), port.NewCells()
	c, d, e := port.NewCells(), port.NewCells(), port.NewCells()
	func() {
		defer func() {
			if r := recover(); r != nil {
				code = wentOutside
			}
		}()
		code = inflate.IzZlib(cells(src), o, st, a, b, c, d, e)
		for i := int32(0); i < port.CellsLen(o); i++ {
			out = append(out, byte(port.CellsAt(o, i)))
		}
	}()
	return out, code
}

func run(src []byte) (out []byte, code int32) {
	o := port.NewCells()
	st, a, b := port.NewCells(), port.NewCells(), port.NewCells()
	c, d, e := port.NewCells(), port.NewCells(), port.NewCells()
	func() {
		defer func() {
			if r := recover(); r != nil {
				code = wentOutside
			}
		}()
		code = inflate.IzInflate(cells(src), o, st, a, b, c, d, e)
		for i := int32(0); i < port.CellsLen(o); i++ {
			out = append(out, byte(port.CellsAt(o, i)))
		}
	}()
	return out, code
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	c, err := readCases(filepath.Join(repo, "test", "inflate", "streams.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	bytesIn, bytesOut := 0, 0
	for _, s := range c.streams {
		bytesIn += len(s.src)
		bytesOut += len(s.plain)
		got, code := run(s.src)
		if code == wentOutside {
			note(fmt.Sprintf("%s (line %d): inflating read outside an "+
				"arena", s.name, s.line))
			continue
		}
		if code != inflate.IzOk() {
			note(fmt.Sprintf("%s (line %d): error %d", s.name, s.line, code))
			continue
		}
		if len(got) != len(s.plain) {
			note(fmt.Sprintf("%s (line %d): %d bytes out and zlib put %d "+
				"in", s.name, s.line, len(got), len(s.plain)))
			continue
		}
		bad := -1
		for i := range got {
			if got[i] != s.plain[i] {
				bad = i
				break
			}
		}
		if bad >= 0 {
			note(fmt.Sprintf("%s (line %d): byte %d is %02x and should be "+
				"%02x", s.name, s.line, bad, got[bad], s.plain[bad]))
			continue
		}
		pass++
	}

	// RFC 1950, WHICH IS WHAT PDF AND WOFF ACTUALLY CARRY. The same
	// plaintext, wrapped by the same zlib that made the raw streams, and
	// then the three checks §2.3 demands of `a compliant decompressor`:
	// CMF, FLG and ADLER32. Each is provoked by DAMAGING A STREAM THAT
	// WORKS, so the fault is the only difference between the two runs.
	zs := 0
	for _, s := range c.streams {
		if len(s.wrap) == 0 {
			continue
		}
		zs++
		got, code := wrapped(s.wrap)
		if code != inflate.IzOk() || !bytes.Equal(got, s.plain) {
			note(fmt.Sprintf("%s (line %d): wrapped, error %d and %d bytes "+
				"out of %d", s.name, s.line, code, len(got), len(s.plain)))
			continue
		}
		pass++

		// THE RAW STREAM READ AS A WRAPPED ONE MUST BE REFUSED. A reader
		// that skipped two bytes and hoped would decode most of these into
		// something, and this is the fault a PDF writer hits first.
		if _, code := wrapped(s.src); code == inflate.IzOk() {
			note(fmt.Sprintf("%s (line %d): a RAW stream was accepted as "+
				"a wrapped one", s.name, s.line))
			continue
		}
		pass++

		// CM IS NOT 8 -- AND THE SUM STILL DIVIDES BY 31, which is the
		// whole point. A CM of 9 with the original FLG breaks the FCHECK
		// sum as well, so removing the CM check entirely would still be
		// caught and the test would be proving nothing: 121*256 + 24 is
		// 31 * 1000, so this stream is well-formed in every way except
		// the one being tested.
		bad := append([]byte(nil), s.wrap...)
		bad[0], bad[1] = 121, 24
		if _, code := wrapped(bad); code != inflate.IzBadHeader() {
			note(fmt.Sprintf("%s (line %d): CM=9 gave error %d and should "+
				"give %d", s.name, s.line, code, inflate.IzBadHeader()))
			continue
		}
		pass++

		// CINFO IS ABOVE 7. §2.2: `values of CINFO above 7 are not
		// allowed in this version of the specification`, because CINFO is
		// `the base-2 logarithm of the LZ77 window size, minus eight` and
		// the format's largest window is 32K. FCHECK is recomputed so the
		// stream fails for the window and not for the sum.
		bad = append([]byte(nil), s.wrap...)
		bad[0], bad[1] = 0x88, 28
		if _, code := wrapped(bad); code != inflate.IzBadHeader() {
			note(fmt.Sprintf("%s (line %d): CINFO=8 gave error %d and "+
				"should give %d", s.name, s.line, code,
				inflate.IzBadHeader()))
			continue
		}
		pass++

		// CMF*256+FLG IS NOT A MULTIPLE OF 31. The check bits live in FLG,
		// so moving FLG by one breaks the sum and nothing else.
		bad = append([]byte(nil), s.wrap...)
		bad[1] = bad[1] ^ 1
		if _, code := wrapped(bad); code != inflate.IzBadHeader() {
			note(fmt.Sprintf("%s (line %d): a broken FCHECK gave error %d "+
				"and should give %d", s.name, s.line, code,
				inflate.IzBadHeader()))
			continue
		}
		pass++

		// FDICT IS SET. Bit 5 of FLG, with FCHECK put back so the stream
		// fails for the dictionary and not for the sum.
		bad = append([]byte(nil), s.wrap...)
		hi := (bad[1] | 32) &^ 31
		for fcheck := 0; fcheck < 31; fcheck++ {
			if (int(bad[0])*256+int(hi)+fcheck)%31 == 0 {
				bad[1] = hi | byte(fcheck)
				break
			}
		}
		if _, code := wrapped(bad); code != inflate.IzNeedDict() {
			note(fmt.Sprintf("%s (line %d): FDICT gave error %d and should "+
				"give %d", s.name, s.line, code, inflate.IzNeedDict()))
			continue
		}
		pass++

		// THE CHECKSUM IS WRONG. The last byte of the trailer, which is
		// the low half of s1 -- so the damage is one bit of one sum and
		// the deflate stream in front of it is untouched.
		bad = append([]byte(nil), s.wrap...)
		bad[len(bad)-1] = bad[len(bad)-1] ^ 1
		if _, code := wrapped(bad); code != inflate.IzBadChecksum() {
			note(fmt.Sprintf("%s (line %d): a damaged Adler-32 gave error "+
				"%d and should give %d", s.name, s.line, code,
				inflate.IzBadChecksum()))
			continue
		}
		pass++

		// AND A TRUNCATED TRAILER IS TRUNCATION, not a bad checksum and
		// not a read outside the arena: the bytes are MISSING rather than
		// wrong, and a reader that fell off the end here would be
		// reported as a crash by this harness and as a security bug by
		// everyone else. The code is checked exactly, because `not ok` is
		// satisfied by a panic.
		if _, code := wrapped(s.wrap[:len(s.wrap)-2]); code !=
			inflate.IzTruncated() {
			note(fmt.Sprintf("%s (line %d): a trailer two bytes short gave "+
				"error %d and should give %d", s.name, s.line, code,
				inflate.IzTruncated()))
			continue
		}
		pass++

		// AND SO IS A STREAM WITH NO ROOM FOR A HEADER. Nothing may be
		// read out of an arena that holds one byte, or none.
		for _, n := range []int{0, 1, 2, 5} {
			if _, code := wrapped(s.wrap[:n]); code != inflate.IzTruncated() {
				note(fmt.Sprintf("%s (line %d): %d bytes gave error %d and "+
					"should give %d", s.name, s.line, n, code,
					inflate.IzTruncated()))
				break
			}
		}
		pass++
	}
	if zs == 0 {
		note("the corpus carries no wrapped streams")
	}

	// THE TWO TABLES, against the specification's own rows
	for i, want := range c.lengthBase {
		code := int32(257 + i)
		if got := inflate.IzLengthBase(code); got != want {
			note(fmt.Sprintf("length code %d has base %d and RFC 1951 says "+
				"%d", code, got, want))
			break
		}
		if got := inflate.IzLengthExtra(code); got != c.lengthExtra[i] {
			note(fmt.Sprintf("length code %d takes %d extra bits and RFC "+
				"1951 says %d", code, got, c.lengthExtra[i]))
			break
		}
	}
	pass++
	for i, want := range c.distBase {
		code := int32(i)
		if got := inflate.IzDistBase(code); got != want {
			note(fmt.Sprintf("distance code %d has base %d and RFC 1951 "+
				"says %d", code, got, want))
			break
		}
		if got := inflate.IzDistExtra(code); got != c.distExtra[i] {
			note(fmt.Sprintf("distance code %d takes %d extra bits and RFC "+
				"1951 says %d", code, got, c.distExtra[i]))
			break
		}
	}
	pass++
	for i, want := range c.clenOrder {
		if got := inflate.IzClenOrder(int32(i)); got != want {
			note(fmt.Sprintf("the code-length order has %d at %d and RFC "+
				"1951 says %d", got, i, want))
			break
		}
	}
	pass++

	// A CANONICAL TABLE IS A BIJECTION on the symbols with a code
	lengthSets := [][]int32{
		{2, 1, 3, 3},
		{3, 3, 3, 3, 3, 2, 4, 4},
		{1, 0, 0, 1},
		{0, 0, 0},
		{4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4},
	}
	for _, ls := range lengthSets {
		table := port.NewCells()
		inflate.IzBuild(numbers(ls), int32(len(ls)), table)
		seen := map[int32]bool{}
		want := 0
		for _, l := range ls {
			if l > 0 {
				want++
			}
		}
		// NOTHING IS COUNTED AT LENGTH ZERO. `A code length of 0 ... should
		// not participate in the Huffman code construction algorithm`, and
		// the count for length zero is the one place that could go
		// unnoticed: the decoder starts at length one and would never read
		// it, so a table that counted its absent symbols would decode
		// every stream correctly and still be wrong.
		if z := port.CellsAt(table, 0); z != 0 {
			note(fmt.Sprintf("%v counted %d symbols at length zero", ls, z))
			continue
		}
		// the symbols listed are exactly those with a non-zero length, in
		// order of length then symbol
		got := int(port.CellsLen(table)) - 16
		if got != want {
			note(fmt.Sprintf("%v gives %d symbols and %d have a code", ls,
				got, want))
			continue
		}
		last := int32(-1)
		ok := true
		for k := 0; k < got; k++ {
			sym := port.CellsAt(table, int32(16+k))
			if seen[sym] {
				note(fmt.Sprintf("%v lists symbol %d twice", ls, sym))
				ok = false
				break
			}
			seen[sym] = true
			if ls[sym] == 0 {
				note(fmt.Sprintf("%v lists symbol %d, which has no code",
					ls, sym))
				ok = false
				break
			}
			if last >= 0 {
				if ls[sym] < ls[last] ||
					(ls[sym] == ls[last] && sym < last) {
					note(fmt.Sprintf("%v lists %d after %d", ls, sym, last))
					ok = false
					break
				}
			}
			last = sym
		}
		if ok {
			pass++
		}
	}

	// A TRUNCATED STREAM IS REPORTED AS TRUNCATED
	truncs := 0
	for _, s := range c.streams {
		if len(s.src) < 2 || len(s.plain) == 0 {
			continue
		}
		for cut := 1; cut < len(s.src) && cut < 4; cut++ {
			_, code := run(s.src[:len(s.src)-cut])
			if code == inflate.IzOk() {
				// it may legitimately have finished early only if the
				// final block was already complete, which a cut of a whole
				// byte inside the data cannot leave
				note(fmt.Sprintf("%s (line %d): cutting %d bytes still "+
					"decoded cleanly", s.name, s.line, cut))
				break
			}
			truncs++
		}
	}
	if truncs > 0 {
		pass++
	} else {
		note("no stream could be truncated")
	}

	// AND A STORED BLOCK'S NLEN IS CHECKED
	stored := []byte{0x01, 0x03, 0x00, 0xfc, 0xff, 'a', 'b', 'c'}
	if got, code := run(stored); code != inflate.IzOk() ||
		string(got) != "abc" {
		note(fmt.Sprintf("a stored block gave %q and error %d", got, code))
	} else {
		pass++
	}
	broken := []byte{0x01, 0x03, 0x00, 0xfc, 0xfe, 'a', 'b', 'c'}
	if _, code := run(broken); code != inflate.IzBadLength() {
		note(fmt.Sprintf("a stored block with a wrong NLEN gave error %d",
			code))
	} else {
		pass++
	}
	// and BTYPE=11 is reserved
	if _, code := run([]byte{0x07}); code != inflate.IzBadBlock() {
		note(fmt.Sprintf("a reserved block type gave error %d", code))
	} else {
		pass++
	}

	fmt.Printf("  %d streams, %d bytes in, %d bytes out\n", len(c.streams),
		bytesIn, bytesOut)
	if len(c.streams) < 10 {
		fmt.Printf("  FAIL only %d streams\n", len(c.streams))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  inflate: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
