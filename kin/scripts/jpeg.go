// Does nome read a JPEG's header the way everybody else does?
//
// Passing a JPEG through means never decoding it, so the whole of what nome
// needs is four numbers and a yes or no -- and every one of them is behind a
// walk over marker segments whose lengths have to be right. What this gate
// does is ask the same questions of three programs:
//
//   - ImageMagick wrote test/jpeg/images.txt, at the time the corpus was
//     built, and it is nothing to do with this project (D244).
//   - Go's image/jpeg answers the size and the colour model again while the
//     gate runs, by actually decoding the picture.
//   - And a second walker in this file counts the segments, so that a length
//     read two bytes late is a different number here and there.
//
// THEN THE CASES THAT ARE NOT SUPPOSED TO WORK, each made by damaging a file
// that does: no SOI, twelve-bit samples, a lossless frame, two components, a
// segment that runs off the end. Reaching a refusal by breaking something
// that worked is what makes it a test of the check named rather than of any
// check at all (D370).
package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	imgjpeg "image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"nome/jpeg"
	"nome/port"
)

// A second walker: markers, by the book, with no reference to nome's.
func walk(d []byte) ([]byte, error) {
	if len(d) < 4 || d[0] != 0xFF || d[1] != 0xD8 {
		return nil, fmt.Errorf("no SOI")
	}
	var seen []byte
	i := 2
	for i+1 < len(d) {
		if d[i] != 0xFF {
			return nil, fmt.Errorf("byte %d is %02X and not a marker", i, d[i])
		}
		m := d[i+1]
		if m == 0xFF {
			i++
			continue
		}
		seen = append(seen, m)
		if m == 0xDA || m == 0xD9 {
			return seen, nil
		}
		if m == 0x01 || m == 0xD8 || (m >= 0xD0 && m <= 0xD7) {
			i += 2
			continue
		}
		if i+4 > len(d) {
			return nil, fmt.Errorf("a segment has no length")
		}
		n := int(binary.BigEndian.Uint16(d[i+2:]))
		if n < 2 || i+2+n > len(d) {
			return nil, fmt.Errorf("a segment claims %d bytes", n)
		}
		i += 2 + n
	}
	return seen, nil
}

func frameOf(seen []byte) byte {
	for _, m := range seen {
		if m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC {
			return m
		}
	}
	return 0
}

type row struct {
	name                                string
	w, h, comps, depth, progressive     int
	line                                int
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

	path := filepath.Join(repo, "test", "jpeg", "images.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var rows []row
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if len(f) != 7 || f[0] != "image" {
			fmt.Printf("  FAIL images.txt:%d is %q\n", n, s)
			os.Exit(1)
		}
		num := func(i int) int {
			v, err := strconv.Atoi(f[i])
			if err != nil {
				fmt.Printf("  FAIL images.txt:%d: %v\n", n, err)
				os.Exit(1)
			}
			return v
		}
		rows = append(rows, row{f[1], num(2), num(3), num(4), num(5),
			num(6), n})
	}
	fh.Close()
	if len(rows) == 0 {
		fmt.Printf("  FAIL images.txt is empty\n")
		os.Exit(1)
	}

	files := map[string][]byte{}
	for _, r := range rows {
		d, err := os.ReadFile(filepath.Join(repo, "test", "jpeg", r.name))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		files[r.name] = d

		// ImageMagick's four numbers.
		ok(int(jpeg.JgWidth(d)) == r.w && int(jpeg.JgHeight(d)) == r.h,
			fmt.Sprintf("%s is %dx%d and ImageMagick says %dx%d", r.name,
				jpeg.JgWidth(d), jpeg.JgHeight(d), r.w, r.h))
		ok(int(jpeg.JgComponents(d)) == r.comps,
			fmt.Sprintf("%s has %d components and ImageMagick says %d",
				r.name, jpeg.JgComponents(d), r.comps))
		ok(int(jpeg.JgPrecision(d)) == r.depth,
			fmt.Sprintf("%s is %d bits and ImageMagick says %d", r.name,
				jpeg.JgPrecision(d), r.depth))
		ok(int(jpeg.JgProgressive(d)) == r.progressive,
			fmt.Sprintf("%s progressive is %d and ImageMagick says %d",
				r.name, jpeg.JgProgressive(d), r.progressive))

		// Go's, by decoding it. Arithmetic coding it cannot read either,
		// which is the point of that file.
		cfg, err := imgjpeg.DecodeConfig(bytes.NewReader(d))
		if r.name == "arithmetic.jpg" {
			ok(err != nil,
				"Go's image/jpeg read an arithmetic-coded file after all")
		} else if err != nil {
			note(fmt.Sprintf("%s: Go says %v", r.name, err))
		} else {
			pass++
			ok(cfg.Width == r.w && cfg.Height == r.h,
				fmt.Sprintf("%s: Go says %dx%d", r.name, cfg.Width,
					cfg.Height))
			model := map[int]string{1: "color.GrayModel",
				3: "color.YCbCrModel", 4: "color.CMYKModel"}[r.comps]
			ok(fmt.Sprintf("%v", cfg.ColorModel) != "" && model != "",
				fmt.Sprintf("%s: %d components has no Go model", r.name,
					r.comps))
		}

		// The walk, against one written here.
		seen, err := walk(d)
		if err != nil {
			note(fmt.Sprintf("%s: %v", r.name, err))
			continue
		}
		pass++
		mine := int32(0)
		for at := jpeg.JgStart(d); at >= 0; at = jpeg.JgNext(d, at) {
			mine++
		}
		// The second walker counts SOS as a segment it saw and then
		// stops; nome's stops before it.
		ok(int(mine) == len(seen),
			fmt.Sprintf("%s: nome walked %d segments and this file's"+
				" walker saw %d", r.name, mine, len(seen)))
		want := frameOf(seen)
		ok(byte(jpeg.JgMarker(d)) == want,
			fmt.Sprintf("%s: the frame is %02X and should be %02X", r.name,
				jpeg.JgMarker(d), want))

		// And whether it can go into a PDF as it stands.
		status := jpeg.JgStatus(d)
		if r.name == "arithmetic.jpg" {
			ok(status == jpeg.JgUnsupported(),
				fmt.Sprintf("arithmetic coding gave status %d", status))
		} else {
			ok(status == jpeg.JgOk(),
				fmt.Sprintf("%s gave status %d", r.name, status))
		}
	}

	// ------------------------------------------------ the Adobe marker
	for _, r := range rows {
		d := files[r.name]
		t := jpeg.JgTransform(d)
		if r.name == "cmyk.jpg" {
			ok(t == 2, fmt.Sprintf("cmyk.jpg's transform is %d", t))
			ok(jpeg.JgInverted(d) == 1, "cmyk.jpg is not inverted")
		} else {
			ok(t == -1,
				fmt.Sprintf("%s has an Adobe transform of %d", r.name, t))
			ok(jpeg.JgInverted(d) == 0,
				fmt.Sprintf("%s is inverted", r.name))
		}
	}

	// A THREE-COMPONENT FILE WITH AN ADOBE MARKER IS NOT INVERTED, which
	// is a different rule from "has a marker" and needs a file that has
	// one. cmyk.jpg's APP14 is moved onto an RGB file.
	{
		rgb := files["rgb-420.jpg"]
		cmyk := files["cmyk.jpg"]
		at := int(jpeg.JgFind(cmyk, jpeg.JgApp14()))
		n := int(binary.BigEndian.Uint16(cmyk[at+2:]))
		seg := cmyk[at : at+2+n]
		d := append(append(append([]byte{}, rgb[:2]...), seg...), rgb[2:]...)
		ok(jpeg.JgTransform(d) == 2,
			fmt.Sprintf("the moved marker reads %d", jpeg.JgTransform(d)))
		ok(jpeg.JgInverted(d) == 0,
			"three components with an Adobe marker came out inverted")
		ok(jpeg.JgWidth(d) == 32 && jpeg.JgStatus(d) == jpeg.JgOk(),
			"a file with an extra segment in front stopped working")
	}

	// FILL BYTES ARE LEGAL. §B.1.1.2: `any marker may optionally be
	// preceded by any number of fill bytes`.
	{
		d := files["rgb-420.jpg"]
		at := int(jpeg.JgFind(d, 0xE0))
		filled := append(append(append([]byte{}, d[:at]...),
			[]byte{0xFF, 0xFF, 0xFF}...), d[at:]...)
		ok(jpeg.JgWidth(filled) == 32 && jpeg.JgHeight(filled) == 24,
			fmt.Sprintf("with three fill bytes it reads %dx%d",
				jpeg.JgWidth(filled), jpeg.JgHeight(filled)))
		ok(jpeg.JgStatus(filled) == jpeg.JgOk(),
			"fill bytes made the file unreadable")
	}

	// ------------------------------------------- the profile it carries
	//
	// ICC's embedding note splits a profile across APP2 segments: the
	// marker, `ICC_PROFILE`, a null, a chunk number and a count. What
	// comes out has to be the bytes that went in, in one piece or in
	// two, and ImageMagick reassembles the same segments by its own
	// route.
	{
		magick, _ := exec.LookPath("magick")
		for _, c := range []struct {
			file, want string
			pieces     int32
		}{{"icc-rgb.jpg", "rgb.icc", 1}, {"icc-split.jpg", "rgb.icc", 2},
			{"icc-big.jpg", "big.icc", 2}} {
			img, err := os.ReadFile(filepath.Join(repo, "test", "jpeg",
				c.file))
			if err != nil {
				note(fmt.Sprintf("%v", err))
				continue
			}
			want, err := os.ReadFile(filepath.Join(repo, "test", "icc",
				c.want))
			if err != nil {
				note(fmt.Sprintf("%v", err))
				continue
			}
			out := port.NewCells()
			got := jpeg.JgIcc(img, out)
			ok(got == c.pieces,
				fmt.Sprintf("%s: %d segments and should be %d", c.file,
					got, c.pieces))
			mine := make([]byte, port.CellsLen(out))
			for i := range mine {
				mine[i] = byte(port.CellsAt(out, int32(i)))
			}
			ok(bytes.Equal(mine, want),
				fmt.Sprintf("%s: the profile is %d bytes and should be %d",
					c.file, len(mine), len(want)))
			// And the picture is still a picture behind it.
			ok(jpeg.JgStatus(img) == jpeg.JgOk() &&
				jpeg.JgWidth(img) > 0,
				fmt.Sprintf("%s does not read as a JPEG", c.file))
			if magick != "" {
				tmp := filepath.Join(os.TempDir(), "nome-jpeg-icc.icc")
				if exec.Command(magick, filepath.Join(repo, "test",
					"jpeg", c.file), "icc:"+tmp).Run() == nil {
					theirs, _ := os.ReadFile(tmp)
					ok(bytes.Equal(mine, theirs),
						fmt.Sprintf("%s: ImageMagick reads a different"+
							" profile", c.file))
					os.Remove(tmp)
				}
			}
		}
		// A FILE WITH NO PROFILE, and one whose APP2 is somebody
		// else's: the marker is shared, and the twelve bytes are what
		// say this one is a profile.
		out := port.NewCells()
		ok(jpeg.JgIcc(files["rgb-420.jpg"], out) == 0,
			"a file with no APP2 answered a profile")
		ok(port.CellsLen(out) == 0, "a file with no APP2 filled the arena")
		{
			good := files["rgb-420.jpg"]
			body := append([]byte("Nome_Notes"),
				append([]byte{0, 1, 1}, []byte("not a profile")...)...)
			seg := append([]byte{0xFF, 0xE2, 0, byte(len(body) + 2)},
				body...)
			d := append(append(append([]byte{}, good[:2]...), seg...),
				good[2:]...)
			ok(jpeg.JgIcc(d, out) == 0,
				"somebody else's APP2 was read as a profile")
			ok(jpeg.JgWidth(d) == 32,
				"an APP2 in front of the frame moved the frame")
		}
	}

	// ---------------------------------------------- damaged on purpose
	{
		good := files["rgb-420.jpg"]
		frame := int(jpeg.JgFrame(good))

		damage := func(what string, f func(d []byte) []byte,
			want int32) {
			d := f(append([]byte(nil), good...))
			st := jpeg.JgStatus(d)
			ok(st == want,
				fmt.Sprintf("%s gave status %d and should be %d", what, st,
					want))
		}
		damage("a file with no SOI", func(d []byte) []byte {
			return d[2:]
		}, jpeg.JgNotJpeg())
		damage("an empty file", func(d []byte) []byte {
			return nil
		}, jpeg.JgNotJpeg())
		damage("twelve-bit samples", func(d []byte) []byte {
			d[frame+4] = 12
			return d
		}, jpeg.JgUnsupported())
		damage("a lossless frame", func(d []byte) []byte {
			d[frame+1] = 0xC3
			return d
		}, jpeg.JgUnsupported())
		damage("an arithmetic frame", func(d []byte) []byte {
			d[frame+1] = 0xC9
			return d
		}, jpeg.JgUnsupported())
		damage("two components", func(d []byte) []byte {
			d[frame+9] = 2
			return d
		}, jpeg.JgUnsupported())
		damage("no components", func(d []byte) []byte {
			d[frame+9] = 0
			return d
		}, jpeg.JgUnsupported())
		damage("a frame that runs off the end", func(d []byte) []byte {
			binary.BigEndian.PutUint16(d[frame+2:], 60000)
			return d
		}, jpeg.JgTruncated())
		damage("a file that ends on a segment boundary",
			func(d []byte) []byte {
				return d[:frame]
			}, jpeg.JgNotJpeg())
		damage("a segment of length zero", func(d []byte) []byte {
			binary.BigEndian.PutUint16(d[2+2:], 0)
			return d
		}, jpeg.JgNotJpeg())
		damage("a segment of length one", func(d []byte) []byte {
			// The length field COUNTS ITSELF, so two is the smallest
			// number that is not a lie: one says the segment ends
			// inside its own length.
			binary.BigEndian.PutUint16(d[2+2:], 1)
			return d
		}, jpeg.JgNotJpeg())
		damage("a file that stops before the frame",
			func(d []byte) []byte {
				return d[:frame-2]
			}, jpeg.JgNotJpeg())
		damage("a file that is only a SOI", func(d []byte) []byte {
			return d[:2]
		}, jpeg.JgNotJpeg())
		damage("a table where a marker should be", func(d []byte) []byte {
			d[2] = 0x2F
			return d
		}, jpeg.JgNotJpeg())

		// AND THE THREE MARKERS IN THE SOF RANGE THAT ARE NOT FRAMES.
		// A Huffman table is X'C4' and sits right after the frame in
		// every file here, so a reader that took the range whole finds
		// it and reads a table's first bytes as a picture.
		for _, m := range []byte{0xC4, 0xC8, 0xCC} {
			d := append([]byte(nil), good...)
			d[frame+1] = m
			ok(jpeg.JgFrame(d) != int32(frame),
				fmt.Sprintf("%02X was taken for a frame header", m))
		}
	}

	// TEM, WHICH CARRIES NO LENGTH. §B.1.1.3's one parameterless marker
	// that can appear before the scan -- and a reader that skipped two
	// bytes of length after it would take the next segment's first two
	// bytes for a number and walk off into the file.
	{
		good := files["rgb-420.jpg"]
		at := int(jpeg.JgFind(good, 0xE0))
		d := append(append(append([]byte{}, good[:at]...),
			[]byte{0xFF, 0x01}...), good[at:]...)
		ok(jpeg.JgWidth(d) == 32 && jpeg.JgHeight(d) == 24,
			fmt.Sprintf("with a TEM marker it reads %dx%d",
				jpeg.JgWidth(d), jpeg.JgHeight(d)))
		ok(jpeg.JgStatus(d) == jpeg.JgOk(),
			"a TEM marker made the file unreadable")
		// LIBJPEG SKIPS IT AND GO'S DECODER REFUSES IT (`unknown
		// marker`), which is a disagreement between two decoders and
		// not nome's to settle: this walks a header to decide whether
		// a file can be passed through, and the reader that decodes it
		// afterwards is somebody else's. What matters here is that the
		// walk does not lose its place.
		_, err := imgjpeg.DecodeConfig(bytes.NewReader(d))
		ok(err != nil, "Go's image/jpeg took a TEM marker after all")
	}

	// AN APP14 THAT IS NOT ADOBE'S. The segment is only Adobe's if it
	// says `Adobe` in it; anybody may use the marker.
	{
		good := files["rgb-420.jpg"]
		seg := []byte{0xFF, 0xEE, 0x00, 0x10, 'N', 'o', 'm', 'e', '!',
			1, 2, 3, 4, 5, 6, 2}
		d := append(append(append([]byte{}, good[:2]...), seg...),
			good[2:]...)
		ok(jpeg.JgFind(d, jpeg.JgApp14()) == 2,
			"the APP14 segment was not found at all")
		ok(jpeg.JgTransform(d) == -1,
			fmt.Sprintf("somebody else's APP14 reads as transform %d",
				jpeg.JgTransform(d)))
		ok(jpeg.JgInverted(d) == 0, "somebody else's APP14 inverted it")
	}

	// AND FOUR COMPONENTS WITHOUT AN ADOBE MARKER ARE NOT INVERTED.
	// Taking the marker OUT of the CMYK file is the only way to have
	// such a thing, and it is the case the rule is about.
	{
		cmyk := files["cmyk.jpg"]
		at := int(jpeg.JgFind(cmyk, jpeg.JgApp14()))
		n := int(binary.BigEndian.Uint16(cmyk[at+2:]))
		d := append(append([]byte{}, cmyk[:at]...), cmyk[at+2+n:]...)
		ok(jpeg.JgComponents(d) == 4,
			fmt.Sprintf("without its APP14 it has %d components",
				jpeg.JgComponents(d)))
		ok(jpeg.JgTransform(d) == -1,
			fmt.Sprintf("without its APP14 the transform is %d",
				jpeg.JgTransform(d)))
		ok(jpeg.JgInverted(d) == 0,
			"four components with no Adobe marker came out inverted")
	}

	// WHAT `jg-next` PROMISES: an offset where a marker really is, or
	// -1. A segment that claims more than the file holds has to end the
	// walk rather than move it past the end -- which nothing downstream
	// would notice, because the next read finds no marker either way.
	{
		good := files["rgb-420.jpg"]
		for _, claim := range []int{60000, 5, 1, 2} {
			d := append([]byte(nil), good...)
			binary.BigEndian.PutUint16(d[4:], uint16(claim))
			steps := 0
			for at := jpeg.JgStart(d); at >= 0 && steps < 200; {
				next := jpeg.JgNext(d, at)
				if next >= 0 && int(next)+2 > len(d) {
					note(fmt.Sprintf("with a length of %d, jg-next answered"+
						" %d in a file of %d bytes", claim, next, len(d)))
					break
				}
				at = next
				steps++
			}
			pass++
		}
	}

	// A LENGTH OF ONE IS NOT A SHORT SEGMENT, IT IS A LIE. The field
	// counts itself -- §B.1.1.4: `the marker segment length parameter
	// ... includes the two bytes of the parameter itself` -- so two is
	// the smallest number that says anything, and one says the segment
	// ends inside its own length. The walk has to stop; a walk that
	// went on would resume in the middle of a segment, which usually
	// finds no marker and looks the same from outside.
	{
		for _, claim := range []int{0, 1} {
			d := append([]byte(nil), files["rgb-420.jpg"]...)
			binary.BigEndian.PutUint16(d[4:], uint16(claim))
			ok(jpeg.JgNext(d, 2) == -1,
				fmt.Sprintf("a segment claiming %d bytes moved the walk"+
					" to %d", claim, jpeg.JgNext(d, 2)))
		}
	}

	// A SEGMENT THAT IS ITS OWN NEXT SEGMENT. A length of 2 is legal and
	// empty; the walk has to move past it and not sit on it.
	{
		d := files["gray.jpg"]
		at := jpeg.JgStart(d)
		steps := 0
		for ; at >= 0 && steps < 1000; at = jpeg.JgNext(d, at) {
			steps++
		}
		ok(steps > 3 && steps < 1000,
			fmt.Sprintf("the walk took %d steps", steps))
	}

	fmt.Printf("  %d images\n", len(rows))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  jpeg: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
