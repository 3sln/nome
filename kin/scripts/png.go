// Is the file nome writes a PNG?
//
// PNG (Third Edition) is vendored at test/png/png-3.html, and almost none of
// it is a decision -- which changes what a gate for it looks like. There is
// no corpus of expected files, for the same reason nome.deflate has none: the
// compressed part of a PNG is nome's own bytes and a file of them would be
// nome agreeing with itself. What there is instead is other people's
// programs.
//
//   - Go's image/png DECODES THE FILE and hands back pixels. That is the
//     whole claim in one line: a decoder that has never heard of nome gets
//     the image back.
//   - Go's hash/crc32 answers every chunk's CRC, and Python's zlib.crc32
//     wrote the table in test/png/crcs.txt. Two programs, neither of them
//     this one.
//   - Go's compress/zlib inflates the IDAT, and a SECOND FILTER READER in
//     this file reconstructs the scanlines from it -- §9.2's reconstruction
//     functions, which are not the filter functions and cannot be got right
//     by copying them.
//
// AND THE CONTAINER IS EXACT WHERE THE SPECIFICATION IS EXACT: the eight
// signature bytes, the twenty-five bytes of an IHDR for a given size, and the
// twelve bytes of an IEND, whose CRC is the one number every PNG in the world
// ends with.
package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	imgpng "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"nome/glyphpath"
	"nome/outline"
	"nome/png"
	"nome/port"
	"nome/raster"
	"nome/surface"
)

const bpp = 4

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

// THE SECOND READER. Not the filter functions again -- §9.2's RECONSTRUCTION
// functions, which run the other way and use the bytes already rebuilt.
func secPaeth(a, b, c int) int {
	p := a + b - c
	pa, pb, pc := p-a, p-b, p-c
	if pa < 0 {
		pa = -pa
	}
	if pb < 0 {
		pb = -pb
	}
	if pc < 0 {
		pc = -pc
	}
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func secAt(row []byte, i int) int {
	if i < 0 || i >= len(row) {
		return 0
	}
	return int(row[i])
}

// Recon(x), per Table 11: the filtered byte plus the predictor taken from
// bytes that have already been reconstructed.
func secRecon(t byte, filtered, prev []byte) []byte {
	out := make([]byte, len(filtered))
	for i := range filtered {
		a := secAt(out, i-bpp)
		b := secAt(prev, i)
		c := secAt(prev, i-bpp)
		var pr int
		switch t {
		case 0:
			pr = 0
		case 1:
			pr = a
		case 2:
			pr = b
		case 3:
			pr = (a + b) / 2
		case 4:
			pr = secPaeth(a, b, c)
		}
		out[i] = byte((int(filtered[i]) + pr) % 256)
	}
	return out
}

// §12.7's heuristic, run here on the rows the image actually has -- which
// is a different question from the corpus's. The corpus asks whether the
// heuristic is the one the specification suggests; this asks whether the
// encoder ran it against THE PREVIOUS SCANLINE and not against something
// else. An encoder that forgot the previous row would still write a valid
// file, because the type it then picks is one that does not use it.
func secFilt(t byte, cur, prev []byte) []byte {
	out := make([]byte, len(cur))
	for i := range cur {
		a := secAt(cur, i-bpp)
		b := secAt(prev, i)
		c := secAt(prev, i-bpp)
		var pr int
		switch t {
		case 1:
			pr = a
		case 2:
			pr = b
		case 3:
			pr = (a + b) / 2
		case 4:
			pr = secPaeth(a, b, c)
		}
		out[i] = byte(((secAt(cur, i)-pr)%256 + 256) % 256)
	}
	return out
}

func secChoose(cur, prev []byte) byte {
	best, low := byte(0), -1
	for t := byte(0); t < 5; t++ {
		sum := 0
		for _, v := range secFilt(t, cur, prev) {
			if v < 128 {
				sum += int(v)
			} else {
				sum += 256 - int(v)
			}
		}
		if low < 0 || sum < low {
			best, low = t, sum
		}
	}
	return best
}

// Un-premultiplying as §6.2 needs it, rounded half away from zero -- the
// harness's own arithmetic, so that a channel written the wrong way round
// cannot agree with itself.
func secUnpremul(c, a int) int {
	if a <= 0 {
		return 0
	}
	v := (c*255*2 + a) / (a * 2)
	if v > 255 {
		v = 255
	}
	return v
}

type chunk struct {
	typ  string
	body []byte
	at   int
}

// Every chunk of the file, with its length and its CRC checked against
// Go's -- which is what says the framing is right before anything looks at
// what is inside it.
func walk(file []byte) ([]chunk, error) {
	sig := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	if len(file) < 8 || !bytes.Equal(file[:8], sig) {
		return nil, fmt.Errorf("signature is % x", file[:min(8, len(file))])
	}
	var out []chunk
	i := 8
	for i < len(file) {
		if i+12 > len(file) {
			return nil, fmt.Errorf("chunk at %d has no room for its fields", i)
		}
		n := int(file[i])<<24 | int(file[i+1])<<16 | int(file[i+2])<<8 |
			int(file[i+3])
		if n < 0 || i+12+n > len(file) {
			return nil, fmt.Errorf("chunk at %d claims %d bytes", i, n)
		}
		typ := string(file[i+4 : i+8])
		body := file[i+8 : i+8+n]
		want := crc32.ChecksumIEEE(file[i+4 : i+8+n])
		got := uint32(file[i+8+n])<<24 | uint32(file[i+9+n])<<16 |
			uint32(file[i+10+n])<<8 | uint32(file[i+11+n])
		if want != got {
			return nil, fmt.Errorf("%s CRC is %08x and should be %08x",
				typ, got, want)
		}
		out = append(out, chunk{typ, body, i})
		i += 12 + n
	}
	return out, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// One painted image: what was put in, so that what comes out is compared
// against the caller's intent and not against the buffer's own memory.
type pix struct{ r, g, b, a int }

type image8 struct {
	w, h int
	px   []pix // premultiplied, as the buffer holds them
}

func (im *image8) at(x, y int) pix { return im.px[y*im.w+x] }

func paint(w, h int, f func(x, y int) pix) *image8 {
	im := &image8{w: w, h: h, px: make([]pix, w*h)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.px[y*w+x] = f(x, y)
		}
	}
	return im
}

func (im *image8) buffer() *port.Cells {
	buf := port.NewCells()
	surface.SuNew(buf, int32(im.w), int32(im.h))
	for y := 0; y < im.h; y++ {
		for x := 0; x < im.w; x++ {
			p := im.at(x, y)
			surface.SuSet(buf, int32(x), int32(y), int32(p.r), int32(p.g),
				int32(p.b), int32(p.a))
		}
	}
	return buf
}

type scratch struct {
	out, raw, cur, prev, body            *port.Cells
	zout, ztmp, zst, zhead, zprev, zbest *port.Cells
	ztoks                                *port.Cells
}

func newScratch() *scratch {
	n := func() *port.Cells { return port.NewCells() }
	return &scratch{n(), n(), n(), n(), n(), n(), n(), n(), n(), n(), n(), n()}
}

// THE RESOLUTION EVERY FILE HERE IS WRITTEN AT. A gate needs one number
// rather than a spread, and 96 is the one CSS counts in: a CSS pixel is
// 1/96 inch, so a page rastered at one device pixel to the CSS pixel is a
// 96 dpi picture. It is also the resolution whose metric conversion is not
// whole -- 3779.53 pixels a metre -- which is what makes it worth writing
// down rather than assuming.
const dpi = 96

func (s *scratch) encodeAt(buf *port.Cells, at int) (int32, []byte) {
	st := png.PnEncode(buf, int32(at), s.out, s.raw, s.cur, s.prev, s.body,
		s.zout, s.ztmp, s.zst, s.zhead, s.zprev, s.zbest, s.ztoks)
	return st, bytesOf(s.out)
}

func (s *scratch) encode(buf *port.Cells) (int32, []byte) {
	return s.encodeAt(buf, dpi)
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

	// ------------------------------------------------- §5.5, the CRC
	crcs := 0
	forEachRow(repo, "crcs.txt", func(n int, f []string) {
		if f[0] != "crc" {
			note(fmt.Sprintf("crcs.txt:%d is a %q row", n, f[0]))
			return
		}
		var raw []byte
		if f[1] != "-" {
			b, err := hex.DecodeString(f[1])
			if err != nil {
				note(fmt.Sprintf("crcs.txt:%d %v", n, err))
				return
			}
			raw = b
		}
		want, err := strconv.ParseUint(f[2], 16, 64)
		if err != nil {
			note(fmt.Sprintf("crcs.txt:%d %v", n, err))
			return
		}
		crcs++
		cells := cellsOf(raw)
		got := png.PnCrc(cells, 0, port.CellsLen(cells))
		ok(uint64(got) == want,
			fmt.Sprintf("crcs.txt:%d is %08x and Python says %08x", n,
				uint64(got), want))
		// And Go's, which is a third program and the one a decoder
		// would use.
		ok(uint32(got) == crc32.ChecksumIEEE(raw),
			fmt.Sprintf("crcs.txt:%d disagrees with hash/crc32", n))
	}, note)
	// A CRC OVER PART OF AN ARENA, which is the only way this is ever
	// called for real -- the chunk's type and body, with a length field
	// in front of it that the CRC does not cover.
	{
		mixed := cellsOf([]byte("\x00\x00\x00\x00IEND"))
		ok(uint32(png.PnCrc(mixed, 4, 8)) == crc32.ChecksumIEEE([]byte("IEND")),
			"a CRC over a slice of an arena read the wrong bytes")
	}

	// --------------------------------------- Table 11, Figure 20, §12.7
	filters := 0
	forEachRow(repo, "filters.txt", func(n int, f []string) {
		switch f[0] {
		case "paeth":
			a, b, c, want := num(f[1]), num(f[2]), num(f[3]), num(f[4])
			ok(png.PnPaeth(int32(a), int32(b), int32(c)) == int32(want),
				fmt.Sprintf("filters.txt:%d PaethPredictor(%d,%d,%d) is %d",
					n, a, b, c, png.PnPaeth(int32(a), int32(b), int32(c))))
		case "filter":
			cur, prev := unhex(f[1]), unhex(f[2])
			t, want := num(f[3]), unhex(f[4])
			filters++
			got := make([]byte, len(cur))
			for i := range cur {
				got[i] = byte(png.PnFilt(int32(t), int32(secAt(cur, i)),
					int32(secAt(cur, i-bpp)), int32(secAt(prev, i)),
					int32(secAt(prev, i-bpp))))
			}
			ok(bytes.Equal(got, want),
				fmt.Sprintf("filters.txt:%d type %d gives %x, wanted %x",
					n, t, got, want))
			// AND THE SAME ROW THROUGH `pn-row`, which is where the
			// neighbours are the module's own business -- the loop above
			// tells it where to look and this one does not.
			if t == 0 {
				raw := port.NewCells()
				png.PnRow(cellsOf(cur), cellsOf(prev), raw)
				out := bytesOf(raw)
				ok(len(out) == len(cur)+1,
					fmt.Sprintf("filters.txt:%d pn-row wrote %d of %d bytes",
						n, len(out), len(cur)+1))
			}
		case "choose":
			cur, prev, want := unhex(f[1]), unhex(f[2]), num(f[3])
			got := png.PnChoose(cellsOf(cur), cellsOf(prev))
			ok(got == int32(want),
				fmt.Sprintf("filters.txt:%d chose %d and 12.7 says %d",
					n, got, want))
			// The whole row, filter byte and all, as the encoder writes
			// it: the chosen type in front of the bytes that type gives.
			raw := port.NewCells()
			png.PnRow(cellsOf(cur), cellsOf(prev), raw)
			out := bytesOf(raw)
			good := len(out) == len(cur)+1 && out[0] == byte(want) &&
				bytes.Equal(secRecon(out[0], out[1:], prev), cur)
			ok(good, fmt.Sprintf("filters.txt:%d pn-row does not rebuild", n))
		default:
			note(fmt.Sprintf("filters.txt:%d is a %q row", n, f[0]))
		}
	}, note)

	// ------------------------------------------------- whole files
	//
	// A GRADIENT IN EVERY CHANNEL, a flat field, a single pixel, a row,
	// a column, and a NON-SQUARE image whose every pixel is different --
	// which is the shape that catches a width used where a height
	// belongs, because no two pixels of it hold the same thing.
	cases := []struct {
		name string
		im   *image8
	}{
		{"one pixel", paint(1, 1, func(x, y int) pix {
			return pix{200, 100, 50, 255}
		})},
		{"a flat opaque field", paint(8, 8, func(x, y int) pix {
			return pix{17, 34, 51, 255}
		})},
		{"a gradient", paint(16, 9, func(x, y int) pix {
			a := 255 - y*8
			return pix{x * a / 20, y * a / 20, (x + y) * a / 40, a}
		})},
		{"a transparent field", paint(5, 4, func(x, y int) pix {
			return pix{0, 0, 0, 0}
		})},
		{"one row", paint(13, 1, func(x, y int) pix {
			return pix{x * 19, 255 - x*19, 7, 255}
		})},
		{"one column", paint(1, 13, func(x, y int) pix {
			return pix{y * 19, 3, 255 - y*19, 255}
		})},
		{"a non-square image, every pixel different",
			paint(7, 3, func(x, y int) pix {
				v := 1 + x + y*7
				return pix{v, v * 2, v * 3, 255}
			})},
		{"half-transparent, where premultiplying bites",
			paint(6, 6, func(x, y int) pix {
				a := 128
				return pix{x * 20 * a / 255, y * 20 * a / 255, 60 * a / 255, a}
			})},
	}

	sc := newScratch()
	for _, c := range cases {
		buf := c.im.buffer()
		st, file := sc.encode(buf)
		if st != 0 {
			note(fmt.Sprintf("%s was refused (%d)", c.name, st))
			continue
		}
		pass++

		cs, err := walk(file)
		if err != nil {
			note(fmt.Sprintf("%s: %v", c.name, err))
			continue
		}
		pass++

		// §5.1: a signature, an IHDR, IDATs, an IEND -- and here exactly
		// one IDAT, which is this encoder's decision and not §12.8's
		// freedom.
		//
		// AND THE FOUR ANCILLARY CHUNKS IN ONE ORDER. §5.6 puts sRGB,
		// gAMA and cHRM `before PLTE and IDAT` and pHYs `before IDAT`
		// and puts no order on them relative to each other, which is a
		// freedom SPEC §7 cannot have: two targets that chose
		// differently would write two files for one page. So the
		// SEQUENCE is asserted and not the set.
		kinds := make([]string, len(cs))
		for i, ch := range cs {
			kinds[i] = ch.typ
		}
		ok(strings.Join(kinds, ",") ==
			"IHDR,sRGB,gAMA,cHRM,pHYs,IDAT,IEND",
			fmt.Sprintf("%s has chunks %v", c.name, kinds))

		// §11.3.2.5's Table 16 value 1, `relative colorimetric`, and
		// Table 17's `only the following values shall be used` for the
		// two chunks beside it -- every number here is the
		// specification's own.
		ok(bytes.Equal(cs[1].body, []byte{1}),
			fmt.Sprintf("%s sRGB is % x", c.name, cs[1].body))
		ok(bytes.Equal(cs[2].body, []byte{0, 0, 0xB1, 0x8F}),
			fmt.Sprintf("%s gAMA is % x", c.name, cs[2].body))
		wantChrm := []byte{}
		for _, v := range []uint32{31270, 32900, 64000, 33000, 30000,
			60000, 15000, 6000} {
			wantChrm = append(wantChrm, byte(v>>24), byte(v>>16),
				byte(v>>8), byte(v))
		}
		ok(bytes.Equal(cs[3].body, wantChrm),
			fmt.Sprintf("%s cHRM is % x", c.name, cs[3].body))

		// §11.3.4.3: pixels per unit on each axis, then `1: unit is
		// the metre`. THE NUMBER IS COMPUTED A SECOND WAY -- the
		// conversion is 10000/254 and the rounding is to nearest, so
		// the answer at 96 dpi is 3780 and not the 3779 a truncation
		// gives.
		ppm := uint32((dpi*10000 + 127) / 254)
		ok(bytes.Equal(cs[4].body, []byte{
			byte(ppm >> 24), byte(ppm >> 16), byte(ppm >> 8), byte(ppm),
			byte(ppm >> 24), byte(ppm >> 16), byte(ppm >> 8), byte(ppm),
			1}),
			fmt.Sprintf("%s pHYs is % x and %d dpi is %d a metre",
				c.name, cs[4].body, dpi, ppm))
		ok(png.PnPpm(int32(dpi)) == int32(ppm),
			fmt.Sprintf("%d dpi came out %d a metre and not %d", dpi,
				png.PnPpm(int32(dpi)), ppm))

		// §11.2.1's thirteen bytes, exactly.
		wantIHDR := []byte{
			byte(c.im.w >> 24), byte(c.im.w >> 16), byte(c.im.w >> 8),
			byte(c.im.w),
			byte(c.im.h >> 24), byte(c.im.h >> 16), byte(c.im.h >> 8),
			byte(c.im.h),
			8, 6, 0, 0, 0,
		}
		ok(bytes.Equal(cs[0].body, wantIHDR),
			fmt.Sprintf("%s IHDR is % x", c.name, cs[0].body))

		// §11.2.4: `the chunk's data field is empty`, and the twelve
		// bytes that come to.
		ok(bytes.Equal(file[len(file)-12:],
			[]byte{0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82}),
			fmt.Sprintf("%s does not end IEND", c.name))

		// §10.2: the IDAT is a zlib datastream of the filtered
		// scanlines. Inflated by Go, rebuilt here.
		zr, err := zlib.NewReader(bytes.NewReader(cs[5].body))
		if err != nil {
			note(fmt.Sprintf("%s IDAT is not zlib: %v", c.name, err))
			continue
		}
		flat, err := io.ReadAll(zr)
		if err != nil {
			note(fmt.Sprintf("%s IDAT will not inflate: %v", c.name, err))
			continue
		}
		pass++
		stride := c.im.w*bpp + 1
		if len(flat) != stride*c.im.h {
			note(fmt.Sprintf("%s inflates to %d bytes, wanted %d", c.name,
				len(flat), stride*c.im.h))
			continue
		}
		pass++
		bad := ""
		var prev []byte
		for y := 0; y < c.im.h; y++ {
			line := flat[y*stride : (y+1)*stride]
			if line[0] > 4 {
				bad = fmt.Sprintf("row %d has filter type %d", y, line[0])
				break
			}
			cur := secRecon(line[0], line[1:], prev)
			if want := secChoose(cur, prev); line[0] != want {
				bad = fmt.Sprintf("row %d is filtered %d and 12.7 says %d",
					y, line[0], want)
				break
			}
			for x := 0; x < c.im.w && bad == ""; x++ {
				p := c.im.at(x, y)
				want := []byte{
					byte(secUnpremul(p.r, p.a)), byte(secUnpremul(p.g, p.a)),
					byte(secUnpremul(p.b, p.a)), byte(p.a)}
				got := cur[x*bpp : x*bpp+bpp]
				if !bytes.Equal(got, want) {
					bad = fmt.Sprintf("pixel %d,%d is % x and should be % x",
						x, y, got, want)
				}
			}
			if bad != "" {
				break
			}
			prev = cur
		}
		ok(bad == "", fmt.Sprintf("%s: %s", c.name, bad))

		// AND THE WHOLE POINT: a decoder that never heard of nome.
		img, err := imgpng.Decode(bytes.NewReader(file))
		if err != nil {
			note(fmt.Sprintf("%s will not decode: %v", c.name, err))
			continue
		}
		pass++
		nr, isNRGBA := img.(*image.NRGBA)
		ok(isNRGBA, fmt.Sprintf("%s decoded as %T", c.name, img))
		if !isNRGBA {
			continue
		}
		ok(nr.Bounds().Dx() == c.im.w && nr.Bounds().Dy() == c.im.h,
			fmt.Sprintf("%s decoded %v", c.name, nr.Bounds()))
		wrong := 0
		for y := 0; y < c.im.h; y++ {
			for x := 0; x < c.im.w; x++ {
				p := c.im.at(x, y)
				o := nr.PixOffset(x, y)
				if int(nr.Pix[o]) != secUnpremul(p.r, p.a) ||
					int(nr.Pix[o+1]) != secUnpremul(p.g, p.a) ||
					int(nr.Pix[o+2]) != secUnpremul(p.b, p.a) ||
					int(nr.Pix[o+3]) != p.a {
					wrong++
				}
			}
		}
		ok(wrong == 0,
			fmt.Sprintf("%s: %d of %d pixels came back wrong", c.name, wrong,
				c.im.w*c.im.h))

		// ONE INPUT, ONE FILE. SPEC §7 wants the same bytes every time,
		// and an encoder that kept anything between calls would not.
		_, again := sc.encode(buf)
		ok(bytes.Equal(file, again),
			fmt.Sprintf("%s encodes differently the second time", c.name))
	}

	// ------------------------------- and a caller that has no medium
	//
	// SPEC §2.2 gives the medium `page geometry, resolution, colour
	// space and the available font set`, and a buffer that is not a page
	// has none of it. Nought leaves the chunk OUT -- which is not the
	// same as writing §11.3.4.3's unit specifier 0, because that is a
	// claim about the aspect ratio and §13.6 says a decoder may act on
	// it.
	//
	// AND THE FILE IS THE OTHER ONE WITH THE CHUNK REMOVED, byte for
	// byte, which says the resolution reaches nothing else: not the
	// IHDR, not the filtering, not the compressed stream.
	{
		buf := cases[2].im.buffer()
		_, with := sc.encode(buf)
		_, without := sc.encodeAt(buf, 0)
		cs, err := walk(without)
		if err != nil {
			note(fmt.Sprintf("the file without a resolution: %v", err))
		} else {
			pass++
			kinds := make([]string, len(cs))
			for i, ch := range cs {
				kinds[i] = ch.typ
			}
			ok(strings.Join(kinds, ",") == "IHDR,sRGB,gAMA,cHRM,IDAT,IEND",
				fmt.Sprintf("without a resolution the chunks are %v",
					kinds))
			cut, err := walk(with)
			if err == nil {
				var want []byte
				at := 8
				for _, ch := range cut {
					n := 12 + len(ch.body)
					if ch.typ != "pHYs" {
						want = append(want, with[at:at+n]...)
					}
					at += n
				}
				ok(bytes.Equal(without[8:], want),
					fmt.Sprintf("the file without a resolution is %d bytes"+
						" and the other one less its pHYs is %d",
						len(without)-8, len(want)))
			}
		}
	}

	// -------------------------------------- and a decoder that reads them
	//
	// Go's image/png ignores every chunk above except IHDR and IDAT, so
	// the four ancillary ones are asserted byte for byte and by nothing
	// else. ImageMagick reads all four and says what it found, which is
	// the difference between `nome wrote the bytes it meant to` and `a
	// decoder gets the picture nome meant`. It is a SKIP and not a
	// failure when magick is not installed: the byte assertions above do
	// not depend on it.
	if magick, err := exec.LookPath("magick"); err == nil {
		work, err := os.MkdirTemp("", "nome-png")
		if err == nil {
			defer os.RemoveAll(work)
			buf := cases[2].im.buffer()
			_, file := sc.encode(buf)
			path := filepath.Join(work, "gradient.png")
			os.WriteFile(path, file, 0644)
			out, err := exec.Command(magick, "identify", "-verbose",
				path).Output()
			if err != nil {
				note(fmt.Sprintf("magick will not read it: %v", err))
			} else {
				pass++
				got := string(out)
				// §11.3.2.5's Table 16 value 1 by name, not by number:
				// what a reader DOES with the chunk is the claim, and
				// `Relative Intent` is ImageMagick's word for it.
				ok(strings.Contains(got, "png:sRGB: intent=1"),
					"magick did not read a relative-colorimetric sRGB")
				ok(strings.Contains(got, "gamma=0.45455"),
					"magick did not read Table 17's gamma")
				ok(strings.Contains(got, "png:cHRM: chunk was found"),
					"magick did not read the chromaticities")
				ok(strings.Contains(got,
					"red primary: (0.64,0.33,0.03)"),
					"magick read different primaries")
				// AND THE RESOLUTION COMES BACK IN ANOTHER UNIT, which
				// is the strongest thing this block says: 3780 pixels a
				// metre is 37.8 a centimetre, and a reader that divided
				// by something else would not land on it.
				ok(strings.Contains(got, "Resolution: 37.8x37.8") &&
					strings.Contains(got, "Units: PixelsPerCentimeter"),
					"magick read a different physical size")
			}
		}
	}

	// ------------------------------------------- §11.2.1: zero is invalid
	for _, wh := range [][2]int32{{0, 4}, {4, 0}, {0, 0}, {-1, 4}, {4, -1}} {
		buf := port.NewCells()
		surface.SuNew(buf, wh[0], wh[1])
		st, file := sc.encode(buf)
		ok(st != 0 && len(file) == 0,
			fmt.Sprintf("%dx%d gave status %d and %d bytes", wh[0], wh[1],
				st, len(file)))
	}

	// -------------------------------------------- and the whole stack
	//
	// A GLYPH through the rasteriser, blitted, encoded, decoded. What is
	// being asked is not whether the letter is right -- bb raster and bb
	// glyphpath ask that -- but whether the pixels that came out of the
	// buffer are the pixels that went into the file. IN A
	// HALF-TRANSPARENT COLOUR, because un-premultiplying is the identity
	// on an opaque pixel and a step that did nothing would look right.
	{
		fb, err := os.ReadFile(filepath.Join(repo, "test", "fonts",
			"SubsetLatin.ttf"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		pts, ends := port.NewCells(), port.NewCells()
		flags, xs, ys := port.NewCells(), port.NewCells(), port.NewCells()
		edges, acc, hits := port.NewCells(), port.NewCells(), port.NewCells()
		page := port.NewCells()
		drawn, inked := 0, 0
		for gid := int32(1); gid < 40 && drawn == 0; gid++ {
			if outline.OgOutline(fb, gid, pts, ends, flags, xs,
				ys) != outline.OgOk() {
				continue
			}
			if port.CellsLen(ends) == 0 {
				continue
			}
			drawn++
			glyphpath.GyTruetype(pts, ends, 3072, 2048, 0, 40*256, edges)
			surface.SuNew(page, 48, 44)
			for py := int32(0); py < 44; py++ {
				raster.RaRow(edges, raster.RaNonzero(), py, 0, 48, acc, hits)
				surface.SuRow(page, py, 0, acc, 210, 60, 30, 137)
				for i := int32(0); i < port.CellsLen(acc); i++ {
					if port.CellsAt(acc, i) > 0 {
						inked++
					}
				}
			}
		}
		ok(drawn == 1 && inked > 50,
			fmt.Sprintf("the glyph inked %d pixels", inked))
		st, file := sc.encode(page)
		ok(st == 0, fmt.Sprintf("the page was refused (%d)", st))
		img, err := imgpng.Decode(bytes.NewReader(file))
		if err != nil {
			note(fmt.Sprintf("the page will not decode: %v", err))
		} else {
			pass++
			nr := img.(*image.NRGBA)
			wrong, lit := 0, 0
			for y := 0; y < 44; y++ {
				for x := 0; x < 48; x++ {
					o := nr.PixOffset(x, y)
					a := int(surface.SuGet(page, int32(x), int32(y), 3))
					if a > 0 {
						lit++
					}
					for ch := 0; ch < 3; ch++ {
						want := secUnpremul(
							int(surface.SuGet(page, int32(x), int32(y),
								int32(ch))), a)
						if int(nr.Pix[o+ch]) != want {
							wrong++
						}
					}
					if int(nr.Pix[o+3]) != a {
						wrong++
					}
				}
			}
			ok(wrong == 0, fmt.Sprintf("%d channels differ on the page",
				wrong))
			ok(lit > 50, fmt.Sprintf("only %d pixels of the page were lit",
				lit))
		}
	}

	fmt.Printf("  %d CRCs and %d filtered scanlines\n", crcs, filters)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  png: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func num(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return v
}

func unhex(s string) []byte {
	if s == "-" {
		return nil
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func forEachRow(repo, name string, f func(n int, fields []string),
	note func(string)) {
	path := filepath.Join(repo, "test", "png", name)
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	defer fh.Close()
	seen := 0
	s := bufio.NewScanner(fh)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; s.Scan(); n++ {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		seen++
		f(n, strings.Fields(line))
	}
	if seen == 0 {
		note(name + " is empty")
	}
}
