// Does nome unwrap a WOFF back into the sfnt it packages, byte for byte?
//
// THE SPECIFICATION GIVES THE GATE ITS ASSERTION OUTRIGHT:
//
//	The result of creating a WOFF file and then decoding this to regenerate
//	an sfnt font MUST result in a final font that is bitwise-identical to
//	the well-formed input font.
//
// So there is nothing to approximate and nothing to interpret. Each pair in
// test/woff was written by fontTools -- the WOFF and the sfnt it must decode
// to, from the same font object -- so the relationship between the two
// belongs to a program nome had no hand in (D244).
//
// And then the MUST-REJECTS, each provoked by DAMAGING A FILE THAT WORKS, so
// the fault under test is the only difference between the two runs and a
// missing check cannot hide behind a different one.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/port"
	"nome/woff"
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

// wentOutside is not a WOFF error code; it is the harness noticing a panic.
// A read past the end of an arena is a crash, and a crash is never a catch.
const wentOutside = int32(-999)

var lastPlainLen int32

func unwrap(src []byte) (out []byte, code int32) {
	o, tmp := port.NewCells(), port.NewCells()
	plain := port.NewCells()
	lastPlainLen = 0
	place, order := port.NewCells(), port.NewCells()
	st := port.NewCells()
	a, b := port.NewCells(), port.NewCells()
	c, e, f := port.NewCells(), port.NewCells(), port.NewCells()
	func() {
		defer func() {
			if r := recover(); r != nil {
				code = wentOutside
			}
		}()
		code = woff.WoUnwrap(cells(src), o, tmp, plain, place, order, st,
			a, b, c, e, f)
		lastPlainLen = port.CellsLen(plain)
		out = bin(o)
	}()
	return out, code
}

func put32(b []byte, at int, v uint32) {
	b[at] = byte(v >> 24)
	b[at+1] = byte(v >> 16)
	b[at+2] = byte(v >> 8)
	b[at+3] = byte(v)
}

func get32(b []byte, at int) uint32 {
	return uint32(b[at])<<24 | uint32(b[at+1])<<16 |
		uint32(b[at+2])<<8 | uint32(b[at+3])
}

func put16(b []byte, at int, v uint16) {
	b[at] = byte(v >> 8)
	b[at+1] = byte(v)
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

	dir := filepath.Join(repo, "test", "woff")
	names, err := filepath.Glob(filepath.Join(dir, "*.woff"))
	if err != nil || len(names) == 0 {
		fmt.Printf("  FAIL no WOFF corpus in %s\n", dir)
		os.Exit(1)
	}
	sort.Strings(names)

	inBytes, outBytes := 0, 0
	for _, path := range names {
		short := strings.TrimSuffix(filepath.Base(path), ".woff")
		src, err := os.ReadFile(path)
		if err != nil {
			note(fmt.Sprintf("%s: %v", short, err))
			continue
		}
		want, err := os.ReadFile(filepath.Join(dir, short+".sfnt"))
		if err != nil {
			note(fmt.Sprintf("%s: %v", short, err))
			continue
		}
		inBytes += len(src)
		outBytes += len(want)

		// BITWISE IDENTICAL, which is the specification's own word
		got, code := unwrap(src)
		if code == wentOutside {
			note(fmt.Sprintf("%s: unwrapping read outside an arena", short))
			continue
		}
		if code != woff.WoOk() {
			note(fmt.Sprintf("%s: error %d", short, code))
			continue
		}
		if len(got) != len(want) {
			note(fmt.Sprintf("%s: %d bytes out and the sfnt is %d",
				short, len(got), len(want)))
			continue
		}
		bad := -1
		for i := range got {
			if got[i] != want[i] {
				bad = i
				break
			}
		}
		if bad >= 0 {
			note(fmt.Sprintf("%s: byte %d is %02x and should be %02x",
				short, bad, got[bad], want[bad]))
			continue
		}
		pass++

		n := int(uint16(src[12])<<8 | uint16(src[13]))

		// EVERY MUST-REJECT, ONE DAMAGED BYTE AT A TIME
		type wrecker struct {
			what string
			code int32
			do   func(b []byte) []byte
		}
		wrecks := []wrecker{
			{"the magic number", woff.WoBadSignature(), func(b []byte) []byte {
				b[0] = 'x'
				return b
			}},
			{"the reserved field", woff.WoBadReserved(), func(b []byte) []byte {
				put16(b, 14, 1)
				return b
			}},
			{"the length field", woff.WoBadLength(), func(b []byte) []byte {
				put32(b, 8, get32(b, 8)+4)
				return b
			}},
			{"totalSfntSize", woff.WoBadTotal(), func(b []byte) []byte {
				put32(b, 16, get32(b, 16)+4)
				return b
			}},
			{"totalSfntSize off a longword", woff.WoBadTotal(),
				func(b []byte) []byte {
					put32(b, 16, get32(b, 16)+1)
					return b
				}},
			{"the directory order", woff.WoBadOrder(), func(b []byte) []byte {
				// swap the first two tags, which are four bytes each and
				// the only part of an entry the order rule reads
				for k := 0; k < 4; k++ {
					b[44+k], b[64+k] = b[64+k], b[44+k]
				}
				return b
			}},
			{"compLength above origLength", woff.WoBadTable(),
				func(b []byte) []byte {
					// find a compressed table and swell its compLength
					for i := 0; i < n; i++ {
						e := 44 + i*20
						if get32(b, e+8) < get32(b, e+12) {
							put32(b, e+8, get32(b, e+12)+1)
							return b
						}
					}
					return nil
				}},
			{"a length field below the file size", woff.WoBadLength(),
				func(b []byte) []byte {
					put32(b, 8, uint32(len(b)-4))
					return b
				}},
			{"a repeated tag", woff.WoBadOrder(), func(b []byte) []byte {
				// equal is not ascending, and an sfnt cannot hold the
				// same table twice
				for k := 0; k < 4; k++ {
					b[64+k] = b[44+k]
				}
				return b
			}},
			{"a table running past the end of the file", woff.WoOverlap(),
				func(b []byte) []byte {
					// the LAST table by offset, so nothing else moves
					last, at := -1, uint32(0)
					for i := 0; i < n; i++ {
						if o := get32(b, 44+i*20+4); o >= at {
							at, last = o, i
						}
					}
					e := 44 + last*20
					put32(b, e+8, get32(b, e+8)+64)
					put32(b, e+12, get32(b, e+12)+64)
					put32(b, 16, get32(b, 16)+64)
					return b
				}},
			{"eight bytes of junk after the last table", woff.WoOverlap(),
				func(b []byte) []byte {
					b = append(b, 1, 2, 3, 4, 5, 6, 7, 8)
					put32(b, 8, uint32(len(b)))
					return b
				}},
			{"stream exceeds shorter origLength", woff.WoDecompress(), func(b []byte) []byte {
				for i := 0; i < n; i++ {
					entry := 44 + i*20
					orig := get32(b, entry+12)
					comp := get32(b, entry+8)
					if orig > 1 && comp < orig-1 && (orig+3)/4 == (orig+2)/4 {
						put32(b, entry+12, orig-1)
						return b
					}
				}
				return nil
			}},
			{"an origLength the stream does not reach", woff.WoDecompress(),
				func(b []byte) []byte {
					// one more byte than the table really holds, chosen so
					// the padded length -- and therefore totalSfntSize --
					// does not move
					for i := 0; i < n; i++ {
						e := 44 + i*20
						o := get32(b, e+12)
						if get32(b, e+8) < o && (o+3)/4 == (o+4)/4 {
							put32(b, e+12, o+1)
							return b
						}
					}
					return nil
				}},
			{"a table overlapping the next", woff.WoOverlap(),
				func(b []byte) []byte {
					put32(b, 44+4, get32(b, 44+4)+4)
					return b
				}},
			{"a metadata block with one field zeroed", woff.WoBadZero(),
				func(b []byte) []byte {
					// a length with no offset in a file that has neither,
					// and an offset with no length in one that has both --
					// the rule is that the pair agree, either way round
					if get32(b, 28) == 0 {
						put32(b, 28, 8)
					} else {
						put32(b, 24, 0)
					}
					return b
				}},
			{"a private block with one field zeroed", woff.WoBadZero(),
				func(b []byte) []byte {
					if get32(b, 40) == 0 {
						put32(b, 36, 8)
					} else {
						put32(b, 40, 0)
					}
					return b
				}},
			{"a gap before the first table", woff.WoOverlap(),
				func(b []byte) []byte {
					// every offset moved along by four, which leaves four
					// bytes belonging to nothing -- extraneous data, which
					// the specification rejects as firmly as an overlap
					for i := 0; i < n; i++ {
						e := 44 + i*20
						put32(b, e+4, get32(b, e+4)+4)
					}
					if get32(b, 28) != 0 {
						put32(b, 24, get32(b, 24)+4)
					}
					if get32(b, 40) != 0 {
						put32(b, 36, get32(b, 36)+4)
					}
					b = append(b, 0, 0, 0, 0)
					put32(b, 8, uint32(len(b)))
					return b
				}},
			{"a table that will not decompress", woff.WoDecompress(),
				func(b []byte) []byte {
					for i := 0; i < n; i++ {
						e := 44 + i*20
						if get32(b, e+8) < get32(b, e+12) {
							// the low half of the Adler-32, which is the
							// last byte of the zlib stream
							at := int(get32(b, e+4)) + int(get32(b, e+8)) - 1
							b[at] = b[at] ^ 1
							return b
						}
					}
					return nil
				}},
			{"a length above two gigabytes", woff.WoTooLarge(),
				func(b []byte) []byte {
					put32(b, 44+12, 0x80000000)
					return b
				}},
		}
		for _, w := range wrecks {
			bad := w.do(append([]byte(nil), src...))
			if bad == nil {
				note(fmt.Sprintf("%s: nothing to damage for %q",
					short, w.what))
				continue
			}
			_, code := unwrap(bad)
			if code != w.code {
				note(fmt.Sprintf("%s: damaging %s gave error %d and should "+
					"give %d", short, w.what, code, w.code))
				continue
			}
			if w.what == "stream exceeds shorter origLength" {
				for i := 0; i < n; i++ {
					entry := 44 + i*20
					if get32(bad, entry+12) != get32(src, entry+12) && lastPlainLen > int32(get32(bad, entry+12)) {
						note(fmt.Sprintf("%s: inflater allocated %d bytes beyond declared origLength %d", short, lastPlainLen, get32(bad, entry+12)))
					}
				}
			}
			pass++
		}

		// AND TRUNCATION AT EVERY INTERESTING LENGTH, with the code
		// checked EXACTLY. A file too short for its header is truncated
		// and not, say, badly signed: reading a byte that is not there as
		// a zero and then complaining about the zero names the wrong
		// fault and lets the length check be deleted without anyone
		// noticing.
		for _, cut := range []int{0, 1, 43, 44, 45, 44 + 20*n - 1} {
			if cut < 0 || cut >= len(src) {
				continue
			}
			if _, code := unwrap(src[:cut]); code != woff.WoTruncated() {
				note(fmt.Sprintf("%s: %d bytes gave error %d and should "+
					"give %d", short, cut, code, woff.WoTruncated()))
				break
			}
		}
		pass++
	}

	// AND NOTHING MAY BE READ OUT OF AN ARENA AT ANY LENGTH. The module's
	// own probe sample is 180 bytes, which is short enough to cut at every
	// one of them; a header that claims more than the file holds is the
	// ordinary shape of a hostile font.
	sample := port.NewCells()
	woff.WoSample(sample)
	full := bin(sample)
	if _, code := unwrap(full); code != woff.WoOk() {
		note(fmt.Sprintf("the probe's own sample gives error %d", code))
	} else {
		pass++
	}
	cuts := 0
	for k := 0; k < len(full); k++ {
		if _, code := unwrap(full[:k]); code == wentOutside {
			note(fmt.Sprintf("%d bytes of the sample read outside an arena",
				k))
			break
		} else if code == woff.WoOk() {
			note(fmt.Sprintf("%d bytes of the sample were accepted", k))
			break
		}
		cuts++
	}
	if cuts == len(full) {
		pass++
	}

	// AND EVERY SINGLE-BYTE CORRUPTION IS EITHER REFUSED OR HARMLESS, and
	// never a crash. This is the one sweep that is not aimed at a rule:
	// it asks only that a hostile file cannot make the reader step outside
	// an arena, whatever it says about itself.
	rough := 0
	for k := 0; k < len(full); k++ {
		b := append([]byte(nil), full...)
		b[k] = b[k] ^ 0xff
		if _, code := unwrap(b); code == wentOutside {
			note(fmt.Sprintf("flipping byte %d read outside an arena", k))
			break
		}
		rough++
	}
	if rough == len(full) {
		pass++
	}

	// AND THE THREE SEARCH FIELDS, against the OpenType definitions rather
	// than against whatever the corpus happens to hold.
	for n := int32(1); n <= 300; n++ {
		p := int32(1)
		for p*2 <= n {
			p *= 2
		}
		e := int32(0)
		for v := int32(1); v*2 <= n; v *= 2 {
			e++
		}
		if woff.WoSearchRange(n) != p*16 || woff.WoEntrySelector(n) != e ||
			woff.WoRangeShift(n) != n*16-p*16 {
			note(fmt.Sprintf("%d tables: searchRange %d, entrySelector %d, "+
				"rangeShift %d", n, woff.WoSearchRange(n),
				woff.WoEntrySelector(n), woff.WoRangeShift(n)))
			break
		}
	}
	pass++

	fmt.Printf("  %d fonts, %d WOFF bytes in, %d sfnt bytes out (%.1f%%)\n",
		len(names), inBytes, outBytes,
		100*float64(inBytes)/float64(outBytes))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  woff: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
	_ = bytes.Equal
}
