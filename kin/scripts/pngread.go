// Does nome read a PNG the way ImageMagick does?
//
// PNG is five colour types at five bit depths and the alpha is a channel, a
// chunk, or absent -- fifteen legal combinations, each a different
// arithmetic on the same reconstructed bytes. So the corpus is one small
// picture written every way ImageMagick will write it, and the expected
// pixels are ImageMagick's own `-depth 8 RGBA:` output (D244): four bytes a
// pixel, which is the one form every colour type can be compared in.
//
// WHAT THE GATE ASKS, beyond every pixel:
//
//   - the reconstructed scanlines are the right SIZE, which is a claim
//     about filtering and bit packing rather than about colour;
//   - Go's own image/png decodes the same files, so a second decoder
//     agrees about the pixels too;
//   - and the refusals are reached by damaging a file that works -- a CRC
//     changed, a chunk truncated, an interlace byte set, a colour type and
//     bit depth Table 12 does not pair.
package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	imgpng "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"nome/inflate"
	"nome/png"
	"nome/pngread"
	"nome/port"
)

type shot struct {
	name                           string
	w, h, depth, colour, interlace int
	rows                           [][]byte
	line                           int
}

type reader struct {
	raw, z, st, a, b, c, d, e *port.Cells
}

func newReader() *reader {
	n := func() *port.Cells { return port.NewCells() }
	return &reader{n(), n(), n(), n(), n(), n(), n(), n()}
}

func (r *reader) read(img []byte) int32 {
	return pngread.PrRead(img, r.raw, r.z, r.st, r.a, r.b, r.c, r.d, r.e)
}

// Where a chunk of a kind lives in the file, found without asking nome.
func chunkAt(d []byte, tag string) int {
	i := 8
	for i+12 <= len(d) {
		n := int(binary.BigEndian.Uint32(d[i:]))
		if string(d[i+4:i+8]) == tag {
			return i
		}
		i += 12 + n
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
	ok := func(cond bool, what string) {
		if cond {
			pass++
		} else {
			note(what)
		}
	}

	path := filepath.Join(repo, "test", "pngread", "pixels.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var shots []shot
	byName := map[string]int{}
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		num := func(i int) int {
			v, err := strconv.Atoi(f[i])
			if err != nil {
				fmt.Printf("  FAIL pixels.txt:%d: %v\n", n, err)
				os.Exit(1)
			}
			return v
		}
		switch f[0] {
		case "image":
			byName[f[1]] = len(shots)
			shots = append(shots, shot{name: f[1], w: num(2), h: num(3),
				depth: num(4), colour: num(5), interlace: num(6), line: n})
		case "row":
			at, there := byName[f[1]]
			if !there {
				fmt.Printf("  FAIL pixels.txt:%d names %s first\n", n, f[1])
				os.Exit(1)
			}
			b, err := hex.DecodeString(f[3])
			if err != nil {
				fmt.Printf("  FAIL pixels.txt:%d: %v\n", n, err)
				os.Exit(1)
			}
			shots[at].rows = append(shots[at].rows, b)
		default:
			fmt.Printf("  FAIL pixels.txt:%d is a %q row\n", n, f[0])
			os.Exit(1)
		}
	}
	fh.Close()
	if len(shots) == 0 {
		fmt.Printf("  FAIL pixels.txt is empty\n")
		os.Exit(1)
	}

	r := newReader()
	files := map[string][]byte{}
	pixels := 0
	for _, s := range shots {
		img, err := os.ReadFile(filepath.Join(repo, "test", "pngread",
			s.name))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		files[s.name] = img

		// The header, which the corpus repeats and nome reads.
		ok(int(pngread.PrWidth(img)) == s.w &&
			int(pngread.PrHeight(img)) == s.h,
			fmt.Sprintf("%s is %dx%d and the file says %dx%d", s.name,
				pngread.PrWidth(img), pngread.PrHeight(img), s.w, s.h))
		ok(int(pngread.PrDepth(img)) == s.depth &&
			int(pngread.PrColour(img)) == s.colour,
			fmt.Sprintf("%s is depth %d colour %d and the file says %d %d",
				s.name, pngread.PrDepth(img), pngread.PrColour(img),
				s.depth, s.colour))
		ok(int(pngread.PrInterlace(img)) == s.interlace,
			fmt.Sprintf("%s interlace is %d", s.name,
				pngread.PrInterlace(img)))

		status := r.read(img)
		if status != pngread.PrOk() {
			note(fmt.Sprintf("%s gave status %d", s.name, status))
			continue
		}
		pass++

		// THE SIZE OF WHAT CAME BACK, which is filtering and bit packing
		// and nothing to do with colour.
		want := int(pngread.PrRowbytes(img)) * s.h
		ok(int(port.CellsLen(r.raw)) == want,
			fmt.Sprintf("%s reconstructed %d bytes and should be %d",
				s.name, port.CellsLen(r.raw), want))

		// AND EVERY PIXEL, against ImageMagick.
		bad, seen := "", 0
		for y := 0; y < s.h && bad == ""; y++ {
			for x := 0; x < s.w && bad == ""; x++ {
				for ch := 0; ch < 4; ch++ {
					got := int(pngread.PrSample(img, r.raw, int32(x),
						int32(y), int32(ch)))
					wanted := int(s.rows[y][x*4+ch])
					seen++
					if got != wanted {
						bad = fmt.Sprintf("pixel %d,%d channel %d is %d"+
							" and ImageMagick says %d", x, y, ch, got,
							wanted)
						break
					}
				}
			}
		}
		pixels += seen
		ok(bad == "", fmt.Sprintf("%s: %s", s.name, bad))

		// And Go's image/png, which is a third opinion about the same
		// file and reads it by a different route.
		decoded, err := imgpng.Decode(bytes.NewReader(img))
		if err != nil {
			note(fmt.Sprintf("%s: Go says %v", s.name, err))
			continue
		}
		pass++
		// GO ANSWERS PREMULTIPLIED, EXCEPT WHERE IT DOES NOT. An image
		// with an alpha channel decodes to an NRGBA, whose bytes are
		// the file's own; everything else comes back through
		// `At().RGBA()`, which premultiplies -- and for a partly
		// transparent pixel that is a lossy trip there and back, so
		// the unpremultiplied form is read directly where it exists.
		nrgba, isNRGBA := decoded.(*image.NRGBA)
		nrgba64, isNRGBA64 := decoded.(*image.NRGBA64)
		off := 0
		for y := 0; y < s.h && off == 0; y++ {
			for x := 0; x < s.w; x++ {
				if isNRGBA || isNRGBA64 {
					var theirs [4]uint32
					if isNRGBA {
						o := nrgba.PixOffset(x, y)
						for ch := 0; ch < 4; ch++ {
							theirs[ch] = uint32(nrgba.Pix[o+ch])
						}
					} else {
						o := nrgba64.PixOffset(x, y)
						for ch := 0; ch < 4; ch++ {
							v := uint32(nrgba64.Pix[o+2*ch])<<8 |
								uint32(nrgba64.Pix[o+2*ch+1])
							theirs[ch] = (v*255*2 + 65535) / (65535 * 2)
						}
					}
					for ch := 0; ch < 4; ch++ {
						if uint32(pngread.PrSample(img, r.raw, int32(x),
							int32(y), int32(ch))) != theirs[ch] {
							off++
						}
					}
					continue
				}
				gr, gg, gb, ga := decoded.At(x, y).RGBA()
				mine := [4]uint32{
					uint32(pngread.PrSample(img, r.raw, int32(x), int32(y), 0)),
					uint32(pngread.PrSample(img, r.raw, int32(x), int32(y), 1)),
					uint32(pngread.PrSample(img, r.raw, int32(x), int32(y), 2)),
					uint32(pngread.PrSample(img, r.raw, int32(x), int32(y), 3))}
				// Go answers premultiplied 16-bit; the comparison is on
				// the colour, so it is unpremultiplied back.
				if ga == 0 {
					if mine[3] != 0 {
						off++
					}
					continue
				}
				// §13.12 AGAIN, not a shift: `output = floor((input *
				// MAXOUTSAMPLE / MAXINSAMPLE) + 0.5)`. Truncating the
				// low byte disagrees with it for one value in every
				// 257, which is exactly the kind of difference a
				// gradient has plenty of.
				down := func(v uint32) uint32 {
					return (v*255*2 + 65535) / (65535 * 2)
				}
				theirs := [4]uint32{down(gr * 65535 / ga),
					down(gg * 65535 / ga), down(gb * 65535 / ga),
					down(ga)}
				for ch := 0; ch < 4; ch++ {
					if mine[ch] != theirs[ch] {
						off++
					}
				}
			}
		}
		ok(off == 0,
			fmt.Sprintf("%s: %d channels differ from Go's image/png",
				s.name, off))
	}

	// ------------------------------------------- the profile it carries
	//
	// §11.3.2.3's iCCP: a name, a null, a compression method and the
	// profile deflated. What comes out has to be the bytes that went
	// in -- test/icc holds them -- and ImageMagick, which reassembles
	// the same chunk by its own route, is asked for them too.
	{
		n := func() *port.Cells { return port.NewCells() }
		magick, _ := exec.LookPath("magick")
		for _, pair := range [][2]string{{"icc-rgb.png", "rgb.icc"},
			{"icc-gray.png", "gray.icc"}, {"icc-rgba.png", "rgb.icc"}} {
			img, err := os.ReadFile(filepath.Join(repo, "test", "pngread",
				pair[0]))
			if err != nil {
				note(fmt.Sprintf("%v", err))
				continue
			}
			want, err := os.ReadFile(filepath.Join(repo, "test", "icc",
				pair[1]))
			if err != nil {
				note(fmt.Sprintf("%v", err))
				continue
			}
			p := port.NewCells()
			got := pngread.PrIccp(img, p, n(), n(), n(), n(), n(), n(),
				n())
			ok(int(got) == len(want),
				fmt.Sprintf("%s: the profile is %d bytes and should be %d",
					pair[0], got, len(want)))
			mine := make([]byte, port.CellsLen(p))
			for i := range mine {
				mine[i] = byte(port.CellsAt(p, int32(i)))
			}
			ok(bytes.Equal(mine, want),
				fmt.Sprintf("%s: the profile is not the one embedded",
					pair[0]))
			// And the picture still reads, which is what says a chunk
			// in front of the image data did not move the image data.
			ok(r.read(img) == pngread.PrOk(),
				fmt.Sprintf("%s does not decode", pair[0]))
			if magick != "" {
				tmp := filepath.Join(os.TempDir(), "nome-icc-out.icc")
				if exec.Command(magick, filepath.Join(repo, "test",
					"pngread", pair[0]), "icc:"+tmp).Run() == nil {
					theirs, _ := os.ReadFile(tmp)
					ok(bytes.Equal(mine, theirs),
						fmt.Sprintf("%s: ImageMagick reads a different"+
							" profile", pair[0]))
					os.Remove(tmp)
				}
			}
		}
		// AND A CHUNK THAT IS NOT ONE. §11.3.2.3's name `shall be` one
		// to seventy-nine characters and a null; a chunk with no null
		// in it has no compression byte either, and a chunk whose name
		// is empty is not a name. Both are reached by damaging the one
		// that works.
		{
			good, err := os.ReadFile(filepath.Join(repo, "test",
				"pngread", "icc-rgb.png"))
			if err == nil {
				at := chunkAt(good, "iCCP")
				for _, c := range []struct {
					what string
					f    func(d []byte) []byte
				}{
					{"a name with no terminator", func(d []byte) []byte {
						n := int(binary.BigEndian.Uint32(d[at:]))
						for i := 0; i < n; i++ {
							if d[at+8+i] == 0 {
								d[at+8+i] = 'x'
							}
						}
						return fixCrcAt(d, at)
					}},
					{"a name that is empty", func(d []byte) []byte {
						d[at+8] = 0
						return fixCrcAt(d, at)
					}},
					{"a name that is empty and a method that is not",
						func(d []byte) []byte {
							// THE ONE SHAPE THAT TELLS THE CHECK FROM
							// EVERYTHING AFTER IT: an empty name
							// followed by a valid compression method
							// and a stream that really does inflate.
							// Every other damaged chunk is refused
							// further down for another reason.
							n := 0
							for d[at+8+n] != 0 {
								n++
							}
							body := append([]byte{0, 0},
								d[at+8+n+2:at+8+int(binary.BigEndian.
									Uint32(d[at:]))]...)
							out := append([]byte(nil), d[:at]...)
							head := make([]byte, 4)
							binary.BigEndian.PutUint32(head,
								uint32(len(body)))
							out = append(out, head...)
							out = append(out, []byte("iCCP")...)
							out = append(out, body...)
							sum := make([]byte, 4)
							binary.BigEndian.PutUint32(sum,
								crc32.ChecksumIEEE(append(
									[]byte("iCCP"), body...)))
							out = append(out, sum...)
							return append(out, d[at+12+int(binary.
								BigEndian.Uint32(d[at:])):]...)
						}},
					{"a compression method nobody defined",
						func(d []byte) []byte {
							n := 0
							for d[at+8+n] != 0 {
								n++
							}
							d[at+8+n+1] = 7
							return fixCrcAt(d, at)
						}},
				} {
					d := c.f(append([]byte(nil), good...))
					p := port.NewCells()
					ok(pngread.PrIccp(d, p, n(), n(), n(), n(), n(), n(),
						n()) == 0,
						fmt.Sprintf("%s was read as a profile", c.what))
					ok(port.CellsLen(p) == 0,
						fmt.Sprintf("%s filled the arena", c.what))
				}
			}
		}

		// AND A FILE WITH NO PROFILE ANSWERS NOTHING, rather than
		// answering something empty that a caller would embed.
		plain := files["rgb8.png"]
		p := port.NewCells()
		ok(pngread.PrIccp(plain, p, n(), n(), n(), n(), n(), n(), n()) == 0,
			"a file with no iCCP answered a profile")
		ok(port.CellsLen(p) == 0, "a file with no iCCP filled the arena")
	}

	// ------------------------------------------------- the CRC is ours
	{
		img := files["rgb8.png"]
		at := chunkAt(img, "IHDR")
		n := int(binary.BigEndian.Uint32(img[at:]))
		ok(uint32(pngread.PrCrc(img, int32(at+4), int32(at+8+n))) ==
			crc32.ChecksumIEEE(img[at+4:at+8+n]),
			"nome's CRC over a chunk disagrees with hash/crc32")
		ok(pngread.PrCrcOk(img, int32(at)) == 1, "IHDR's CRC is refused")
		// And the same eight steps nome.png uses when it writes one.
		ok(uint32(png.PnCrcByte(png.PnCrcMask(), 0)) ==
			uint32(pngread.PrCrc([]byte{0}, 0, 1)^^0),
			"the reader and the writer do not share a CRC step")
	}

	// ---------------------------------------------- damaged on purpose
	{
		good := files["rgb8.png"]
		damage := func(what string, f func(d []byte) []byte, want int32) {
			d := f(append([]byte(nil), good...))
			st := r.read(d)
			ok(st == want,
				fmt.Sprintf("%s gave status %d and should be %d", what, st,
					want))
		}
		{
			// A valid compressed RGB stream behind a valid but smaller IHDR.
			overrun := append([]byte(nil), good...)
			binary.BigEndian.PutUint32(overrun[16:20], 1)
			binary.BigEndian.PutUint32(overrun[20:24], 1)
			overrun = fixCrc(overrun, "IHDR")
			status := r.read(overrun)
			ok(status == pngread.PrBadData() && inflate.IzError(r.st) == inflate.IzBadLength(), "non-interlaced IDAT stops at the IHDR output bound")
		}
		{
			// Keep only critical chunks so the changed RGBA16 IHDR has no
			// unrelated ancillary constraints. Its 50Mpx row needs 400MB.
			wide := append([]byte(nil), good[:33]...)
			binary.BigEndian.PutUint32(wide[16:20], 50000000)
			binary.BigEndian.PutUint32(wide[20:24], 1)
			wide[24] = 16
			wide[25] = 6
			for at := 33; at < len(good); {
				n := int(binary.BigEndian.Uint32(good[at : at+4]))
				tag := string(good[at+4 : at+8])
				if tag == "IDAT" || tag == "IEND" {
					wide = append(wide, good[at:at+12+n]...)
				}
				at += 12 + n
			}
			wide = fixCrc(wide, "IHDR")
			status := r.read(wide)
			ok(pngread.PrRowbytes(wide) == 400000000, "wide RGBA16 scanline arithmetic remains positive")
			ok(status == pngread.PrBadData() && port.CellsLen(r.st) >= 5 && port.CellsAt(r.st, 4) == 400000001, "wide RGBA16 keeps an explicit positive inflate bound")
		}
		damage("a file with no signature", func(d []byte) []byte {
			d[1] = 'Q'
			return d
		}, pngread.PrNotPng())
		damage("a chunk whose CRC is wrong", func(d []byte) []byte {
			at := chunkAt(d, "IDAT")
			n := int(binary.BigEndian.Uint32(d[at:]))
			d[at+8+n] ^= 0xFF
			return d
		}, pngread.PrBadCrc())
		damage("an ancillary chunk whose CRC is wrong",
			func(d []byte) []byte {
				at := chunkAt(d, "cHRM")
				n := int(binary.BigEndian.Uint32(d[at:]))
				d[at+8+n] ^= 0x01
				return d
			}, pngread.PrBadCrc())
		// §8.1: `two interlace methods are defined ... other values
		// are reserved`. A file that claims a third one is refused,
		// and a file that claims the SECOND is read -- the corpus has
		// six of those.
		damage("a third interlace method", func(d []byte) []byte {
			d[8+8+12] = 2
			return fixCrc(d, "IHDR")
		}, pngread.PrUnsupported())
		// A STREAM LONGER THAN ITS PASSES NEED, which is the one
		// disagreement between the picture and the stream that nothing
		// else can see: the pass sizes are worked out from the image's
		// and the stream says nothing about them.
		{
			long, err := os.ReadFile(filepath.Join(repo, "test",
				"pngread", "adam7-long.bin"))
			if err != nil {
				note(fmt.Sprintf("%v", err))
			} else {
				st := r.read(long)
				ok(inflate.IzError(r.st) == inflate.IzBadLength(), "Adam7 overrun stops in the bounded inflater before materializing excess output")
				ok(st == pngread.PrBadData(),
					fmt.Sprintf("a stream with nine bytes too many gave"+
						" status %d", st))
			}
		}
		damage("an interlaced file that is not", func(d []byte) []byte {
			// The flag set on a file whose data is NOT interlaced:
			// the passes then do not add up to the stream's length,
			// which is the only thing that can say so.
			d[8+8+12] = 1
			return fixCrc(d, "IHDR")
		}, pngread.PrBadData())
		damage("sixteen-bit palette entries", func(d []byte) []byte {
			d[8+8+9] = 3
			d[8+8+8] = 16
			return fixCrc(d, "IHDR")
		}, pngread.PrUnsupported())
		damage("a colour type of five", func(d []byte) []byte {
			d[8+8+9] = 5
			return fixCrc(d, "IHDR")
		}, pngread.PrUnsupported())
		damage("a bit depth of three", func(d []byte) []byte {
			d[8+8+8] = 3
			return fixCrc(d, "IHDR")
		}, pngread.PrUnsupported())
		// AND THREE BITS OF GREY, which is the branch that takes five
		// depths and therefore the one that can be made to take any.
		damage("three bits of grey", func(d []byte) []byte {
			d[8+8+8] = 3
			d[8+8+9] = 0
			return fixCrc(d, "IHDR")
		}, pngread.PrUnsupported())
		damage("a width of zero", func(d []byte) []byte {
			binary.BigEndian.PutUint32(d[8+8:], 0)
			return fixCrc(d, "IHDR")
		}, pngread.PrNotPng())
		damage("a file that stops inside a chunk", func(d []byte) []byte {
			return d[:len(d)-6]
		}, pngread.PrNotPng())
		damage("a file with no IEND", func(d []byte) []byte {
			return d[:chunkAt(d, "IEND")]
		}, pngread.PrNotPng())
		// A ZLIB STREAM CUT SHORT, in a file that is otherwise
		// perfect: every chunk framed, every CRC right, and the
		// compressed data twenty bytes less than it was. The fault is
		// in the stream and nowhere else, which is the only way to
		// reach the code that says so.
		{
			at := chunkAt(good, "IDAT")
			n := int(binary.BigEndian.Uint32(good[at:]))
			short := append([]byte(nil), good[:at]...)
			body := good[at+8 : at+8+n-20]
			short = append(short, 0, 0, 0, 0)
			binary.BigEndian.PutUint32(short[len(short)-4:],
				uint32(len(body)))
			short = append(short, []byte("IDAT")...)
			short = append(short, body...)
			sum := make([]byte, 4)
			binary.BigEndian.PutUint32(sum,
				crc32.ChecksumIEEE(append([]byte("IDAT"), body...)))
			short = append(short, sum...)
			short = append(short, good[at+12+n:]...)
			st := r.read(short)
			ok(st == pngread.PrBadData(),
				fmt.Sprintf("a truncated zlib stream gave status %d", st))
		}
		damage("a chunk in front of IHDR", func(d []byte) []byte {
			// §11.2.1: `the IHDR chunk shall be the first chunk`. A
			// file with something before it is a file something else
			// has been at.
			body := []byte{0, 0, 0, 0}
			seg := append(append([]byte{0, 0, 0, 4}, []byte("gAMA")...),
				body...)
			sum := make([]byte, 4)
			binary.BigEndian.PutUint32(sum,
				crc32.ChecksumIEEE(append([]byte("gAMA"), body...)))
			return append(append(append([]byte{}, d[:8]...),
				append(seg, sum...)...), d[8:]...)
		}, pngread.PrNotPng())

		// AND A PALETTE IMAGE WITH NO PALETTE.
		pal := append([]byte(nil), files["palette8.png"]...)
		at := chunkAt(pal, "PLTE")
		n := int(binary.BigEndian.Uint32(pal[at:]))
		without := append(append([]byte(nil), pal[:at]...),
			pal[at+12+n:]...)
		ok(r.read(without) == pngread.PrNotPng(),
			fmt.Sprintf("a palette image with no PLTE gave %d",
				r.read(without)))
	}

	// ------------------------------- two IDATs are one zlib stream
	{
		one := files["rgb8.png"]
		two := files["twoidats.png"]
		if one == nil || two == nil {
			note("rgb8.png or twoidats.png is missing")
		} else {
			r.read(one)
			first := make([]int32, port.CellsLen(r.raw))
			for i := range first {
				first[i] = port.CellsAt(r.raw, int32(i))
			}
			r.read(two)
			same := int(port.CellsLen(r.raw)) == len(first)
			for i := range first {
				if same && port.CellsAt(r.raw, int32(i)) != first[i] {
					same = false
				}
			}
			ok(same, "the same picture in two IDATs came out different")
		}
	}

	fmt.Printf("  %d images, %d samples\n", len(shots), pixels)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pngread: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// A chunk edited by hand needs its CRC put back, or every test after it
// fails for the wrong reason.
func fixCrc(d []byte, tag string) []byte {
	return fixCrcAt(d, chunkAt(d, tag))
}

func fixCrcAt(d []byte, at int) []byte {
	n := int(binary.BigEndian.Uint32(d[at:]))
	binary.BigEndian.PutUint32(d[at+8+n:],
		crc32.ChecksumIEEE(d[at+4:at+8+n]))
	return d
}
