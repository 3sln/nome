// Does what nome deflates inflate back, and does anyone else agree?
//
// A COMPRESSOR CANNOT BE CHECKED AGAINST A CORPUS OF EXPECTED OUTPUT, because
// RFC 1951 does not say what a compressor should emit -- §4 is explicit that
// `a compressor need not follow it in order to be compliant`. What can be
// checked is stronger than a corpus anyway:
//
//   - GO'S OWN flate READER inflates it. That reader is nothing to do with
//     this project, so it agreeing is evidence the bytes are valid DEFLATE
//     and not merely bytes nome can read back.
//   - `nome.inflate` inflates it too, and to the same thing. The pair are
//     written against the same specification and neither was written from
//     the other, so a shared misreading would have to be a coincidence in
//     two directions.
//   - GO'S OWN zlib READER accepts the RFC 1950 wrapper, and Go's
//     hash/adler32 -- a third program again -- agrees with the checksum
//     nome computed for the trailer. PDF's /FlateDecode is the WRAPPED
//     form, not the raw stream, so this is the shape that ships.
//   - It never expands by more than RFC 1951 §1.1's bound: `the worst case
//     expansion is 5 bytes per 32K-byte block`.
//   - And it actually compresses what is compressible, which is the one
//     thing a correct-but-useless compressor would fail.
package main

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"fmt"
	"hash/adler32"
	"io"
	"math/rand"
	"os"

	"nome/deflate"
	"nome/inflate"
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

// THE ARENAS ARE REUSED ACROSS EVERY CALL, deliberately. A caller with a
// document to write compresses many streams and will not build a fresh
// 32K chain table for each one, so state left behind by the last stream is
// a real failure mode -- and one that a harness handing out fresh arenas
// could never see.
var (
	shOut, shSt   = port.NewCells(), port.NewCells()
	shHead, shPrv = port.NewCells(), port.NewCells()
	shBest, shTok = port.NewCells(), port.NewCells()
)

func squeeze(src []byte) []byte {
	deflate.DzDeflate(cells(src), shOut, shSt, shHead, shPrv, shBest, shTok)
	return bin(shOut)
}

func wrap(src []byte) []byte {
	out, tmp := port.NewCells(), port.NewCells()
	st, head, prev := port.NewCells(), port.NewCells(), port.NewCells()
	best, toks := port.NewCells(), port.NewCells()
	deflate.DzZlib(cells(src), out, tmp, st, head, prev, best, toks)
	return bin(out)
}

func priced(src []byte) (int32, []byte) {
	head, prev := port.NewCells(), port.NewCells()
	best, toks := port.NewCells(), port.NewCells()
	bits := deflate.DzPrice(cells(src), head, prev, best, toks)
	out, st := port.NewCells(), port.NewCells()
	h2, p2 := port.NewCells(), port.NewCells()
	b2, t2 := port.NewCells(), port.NewCells()
	deflate.DzForceFixed(cells(src), out, st, h2, p2, b2, t2)
	return bits, bin(out)
}

func unwrap(src []byte) ([]byte, int32) {
	o := port.NewCells()
	st, a, b := port.NewCells(), port.NewCells(), port.NewCells()
	c, d, e := port.NewCells(), port.NewCells(), port.NewCells()
	code := inflate.IzZlib(cells(src), o, st, a, b, c, d, e)
	return bin(o), code
}

func expand(src []byte) ([]byte, int32) {
	o := port.NewCells()
	st, a, b := port.NewCells(), port.NewCells(), port.NewCells()
	c, d, e := port.NewCells(), port.NewCells(), port.NewCells()
	code := inflate.IzInflate(cells(src), o, st, a, b, c, d, e)
	return bin(o), code
}

type sample struct {
	name string
	// THE RECORDED SIZE, which is the one thing here that comes from nome
	// and not from a specification or another program. It is not a claim
	// about what RFC 1951 requires -- §4 says a compressor may choose
	// otherwise -- it is a claim about what THIS compressor chooses, and
	// it is here because every other check in this file passes for a
	// compressor that made different choices. A greedy matcher that took
	// the oldest equal-length match instead of the newest still round
	// trips through every reader in the world; only a recorded size
	// notices.
	//
	// So a change here is not automatically a failure. It is a decision to
	// be made deliberately: run the gate with NOME_DEFLATE_SIZES=1 and -v
	// to print the new table, and record WHY the numbers moved.
	size int
	data []byte
}

func samples() []sample {
	rng := rand.New(rand.NewSource(20260919))
	noise := make([]byte, 70000)
	for i := range noise {
		noise[i] = byte(rng.Intn(256))
	}
	prose := bytes.Repeat(
		[]byte("the quick brown fox jumps over the lazy dog. "), 400)
	var mixed []byte
	for i := 0; i < 200; i++ {
		mixed = append(mixed, prose[:100]...)
		mixed = append(mixed, noise[i*10:i*10+40]...)
	}
	return []sample{
		{"nothing at all", 2, nil},
		{"one byte", 3, []byte("A")},
		{"two bytes", 4, []byte("AB")},
		{"three bytes, the shortest a match can be", 5, []byte("AAA")},
		{"a run of one byte", 6, bytes.Repeat([]byte("a"), 300)},
		{"a run longer than the longest match", 10,
			bytes.Repeat([]byte("a"), 1000)},
		{"two bytes alternating", 11, bytes.Repeat([]byte("ab"), 500)},
		{"English prose", 195, prose},
		{"every byte value once", 261, func() []byte {
			b := make([]byte, 256)
			for i := range b {
				b[i] = byte(i)
			}
			return b
		}()},
		{"every byte value sixteen times", 308, func() []byte {
			var b []byte
			for k := 0; k < 16; k++ {
				for i := 0; i < 256; i++ {
					b = append(b, byte(i))
				}
			}
			return b
		}()},
		{"incompressible noise", 70010, noise},
		{"compressible and not, alternating", 3210, mixed},
		{"a match at the furthest distance the window allows", 221,
			append(append([]byte("MARKER!!"),
				bytes.Repeat([]byte("x"), 32760)...), []byte("MARKER!!")...)},
		{"exactly one block", 417, bytes.Repeat([]byte("q"), 65535)},
		{"one byte more than a block", 420, bytes.Repeat([]byte("q"), 65536)},
		{"two blocks and a bit", 892, bytes.Repeat([]byte("zy"), 70000)},
		// AND A MATCH WHOSE ONLY SOURCE IS A BLOCK'S LAST THREE BYTES
		// (D1100): the chains outlive a block, and the last position with
		// three bytes before a block's end is on one -- so the next block
		// opens with a match three back and not three literals.
		{"a match to a block's last three bytes", 65558, func() []byte {
			b := append([]byte(nil), noise[:65535]...)
			b = append(b, noise[65532:65535]...)
			return append(b, bytes.Repeat([]byte("a"), 2000)...)
		}()},
		// AND A CONTENT STREAM'S TEXT (D1100): `TJ` arrays of hex glyph ids
		// and small adjustments, where many three-byte prefixes (`<00`,
		// `>-0`, `.32`) head long hash chains -- the sample where HOW FAR
		// DOWN a chain the matcher looks moves the size, so the recorded size
		// pins `dz-depth` and not only the format (35024 at eight, D1100;
		// 32021 at thirty-two, D1101).
		{"a content stream's text", 32021, func() []byte {
			r := rand.New(rand.NewSource(1100))
			var b []byte
			for line := 0; line < 400; line++ {
				b = append(b, fmt.Sprintf("1 0 0 1 %d.%d %d.5 Tm[", r.Intn(500), r.Intn(100), r.Intn(800))...)
				for g := 0; g < 12+r.Intn(30); g++ {
					if g > 0 {
						b = append(b, fmt.Sprintf(">%s0.%d<", []string{"", "-"}[r.Intn(2)], 300+r.Intn(60))...)
					} else {
						b = append(b, '<')
					}
					b = append(b, fmt.Sprintf("00%02X", 36+r.Intn(60))...)
				}
				b = append(b, ">]TJ\n"...)
			}
			return b
		}()},
	}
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

	var inBytes, outBytes int
	compressed := 0
	for _, s := range samples() {
		got := squeeze(s.data)
		if verbose && os.Getenv("NOME_DEFLATE_SIZES") != "" {
			fmt.Printf("SIZE %d, // %s\n", len(got), s.name)
		}
		if s.size != len(got) {
			note(fmt.Sprintf("%s: %d bytes compressed to %d and the "+
				"recorded size is %d", s.name, len(s.data), len(got),
				s.size))
			continue
		}
		pass++
		inBytes += len(s.data)
		outBytes += len(got)

		// GO'S OWN READER, which knows nothing about this project
		r := flate.NewReader(bytes.NewReader(got))
		back, err := io.ReadAll(r)
		if err != nil {
			note(fmt.Sprintf("%s: Go's flate reader says %v", s.name, err))
			continue
		}
		if !bytes.Equal(back, s.data) {
			note(fmt.Sprintf("%s: Go's reader got %d bytes and there were "+
				"%d", s.name, len(back), len(s.data)))
			continue
		}
		pass++

		// AND nome's own, which must agree with it
		mine, code := expand(got)
		if code != inflate.IzOk() {
			note(fmt.Sprintf("%s: nome.inflate says error %d", s.name, code))
			continue
		}
		if !bytes.Equal(mine, s.data) {
			note(fmt.Sprintf("%s: nome.inflate got %d bytes and there were "+
				"%d", s.name, len(mine), len(s.data)))
			continue
		}
		pass++

		// RFC 1951 §1.1: `the worst case expansion is 5 bytes per 32K-byte
		// block`. Blocks here are 64K, so the bound is generous; what it
		// rules out is a compressor that expands without limit.
		blocks := (len(s.data) + 65534) / 65535
		if blocks == 0 {
			blocks = 1
		}
		if len(got) > len(s.data)+5*blocks+8 {
			note(fmt.Sprintf("%s: %d bytes became %d, past the bound",
				s.name, len(s.data), len(got)))
			continue
		}
		pass++

		// THE RFC 1950 WRAPPER, which is what a PDF /FlateDecode stream
		// holds. Go's zlib reader checks CMF, FLG and the Adler-32 for us
		// -- §2.3 says `a compliant decompressor must check CMF, FLG, and
		// ADLER32` -- so it failing means one of the three is wrong.
		z := wrap(s.data)
		if len(z) != len(got)+6 {
			note(fmt.Sprintf("%s: the wrapper added %d bytes, not 6",
				s.name, len(z)-len(got)))
			continue
		}
		head16 := int(z[0])*256 + int(z[1])
		if z[0]&15 != 8 || z[0]>>4 != 7 {
			note(fmt.Sprintf("%s: CMF is %02x, not CM=8 CINFO=7",
				s.name, z[0]))
			continue
		}
		if z[1]&32 != 0 {
			note(fmt.Sprintf("%s: FDICT is set and there is no dictionary",
				s.name))
			continue
		}
		if head16%31 != 0 {
			note(fmt.Sprintf("%s: CMF*256+FLG is %d, not a multiple of 31",
				s.name, head16))
			continue
		}
		zr, err := zlib.NewReader(bytes.NewReader(z))
		if err != nil {
			note(fmt.Sprintf("%s: Go's zlib reader says %v", s.name, err))
			continue
		}
		zback, err := io.ReadAll(zr)
		if err != nil || !bytes.Equal(zback, s.data) {
			note(fmt.Sprintf("%s: zlib round trip got %d bytes and there "+
				"were %d (%v)", s.name, len(zback), len(s.data), err))
			continue
		}
		pass++

		// AND nome's OWN WRAPPED READER, which checks the same three
		// things Go's does and was written from the same RFC by the other
		// hand. A wrapper the pair agree on and Go rejects would be a
		// shared misreading; a wrapper Go takes and they do not would be
		// a hole in the reader.
		if back, code := unwrap(z); code != inflate.IzOk() ||
			!bytes.Equal(back, s.data) {
			note(fmt.Sprintf("%s: nome.inflate's wrapped reader says %d "+
				"and got %d bytes of %d", s.name, code, len(back),
				len(s.data)))
			continue
		}
		pass++

		// AND A THIRD PROGRAM ON THE CHECKSUM ALONE, so a trailer that is
		// self-consistently wrong in both directions has nowhere to hide.
		want := adler32.Checksum(s.data)
		tail := z[len(z)-4:]
		mineSum := uint32(tail[0])<<24 | uint32(tail[1])<<16 |
			uint32(tail[2])<<8 | uint32(tail[3])
		if mineSum != want {
			note(fmt.Sprintf("%s: Adler-32 is %08x and should be %08x",
				s.name, mineSum, want))
			continue
		}
		pass++

		// THE PRICE AGAINST THE THING IT PRICES. A block costed wrongly
		// still decompresses -- the price only picks which of two correct
		// encodings gets written -- so nothing above would notice. Here
		// the priced bits and the written bytes have to agree to within
		// the padding between them.
		if len(s.data) <= 65535 {
			bits, fixed := priced(s.data)
			if int(bits+7)/8 != len(fixed) {
				note(fmt.Sprintf("%s: priced at %d bits, which is %d "+
					"bytes, and wrote %d", s.name, bits, (bits+7)/8,
					len(fixed)))
				continue
			}
			pass++
		}

		if len(s.data) > 1000 && len(got) < len(s.data)/2 {
			compressed++
		}
	}

	// ONE INPUT, ONE OUTPUT (SPEC §7) -- INCLUDING AFTER ANOTHER INPUT.
	// The arenas carry a 32K chain table from call to call. A compressor
	// that failed to clear it would still be CORRECT, because every
	// candidate is compared against the actual bytes before it is used; it
	// would simply answer differently depending on what it compressed
	// last. That is not a wrong answer, it is a non-deterministic one, and
	// §7 forbids it as firmly as it forbids the other kind.
	// THE DECOYS ARE SHORT ON PURPOSE. A long stream leaves the LATEST
	// position for each hash in the table, and the search rejects any
	// candidate at or after the current one -- so stale entries from a
	// long stream reject themselves and prove nothing. A short stream
	// leaves SMALL positions behind, which a later, longer stream would
	// happily accept.
	decoys := []int{8, 3, 6, 4, 11}
	for _, s2 := range samples() {
		first := append([]byte(nil), squeeze(s2.data)...)
		for _, d := range decoys {
			squeeze(samples()[d].data)
			again := squeeze(s2.data)
			if !bytes.Equal(first, again) {
				note(fmt.Sprintf("%s: %d bytes after %q and %d before",
					s2.name, len(again), samples()[d].name, len(first)))
				break
			}
		}
	}
	pass++

	// IT ACTUALLY COMPRESSES. A compressor that emitted stored blocks for
	// everything would pass every check above.
	if compressed < 5 {
		note(fmt.Sprintf("only %d samples compressed by half", compressed))
	} else {
		pass++
	}

	// AND THE ROUND TRIP HOLDS FOR EVERY LENGTH near the boundaries, where
	// a block ends and a match runs out.
	edge := 0
	base := []byte("abcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabc")
	for n := 0; n <= 600; n++ {
		src := bytes.Repeat(base, n/len(base)+1)[:n]
		got := squeeze(src)
		back, err := io.ReadAll(flate.NewReader(bytes.NewReader(got)))
		if err != nil || !bytes.Equal(back, src) {
			note(fmt.Sprintf("a length of %d did not round trip: %v", n,
				err))
			break
		}
		mine, code := expand(got)
		if code != inflate.IzOk() || !bytes.Equal(mine, src) {
			note(fmt.Sprintf("a length of %d did not round trip through "+
				"nome.inflate", n))
			break
		}
		edge++
	}
	if edge == 601 {
		pass++
	}

	fmt.Printf("  %d samples, %d bytes in, %d out (%.1f%%), %d lengths\n",
		len(samples()), inBytes, outBytes,
		100*float64(outBytes)/float64(inBytes), edge)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  deflate: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
