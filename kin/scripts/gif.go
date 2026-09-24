// Is the picture nome reads out of a GIF the picture in it?
//
// The Graphics Interchange Format 89a. TWO ORACLES, BOTH SOMEBODY ELSE'S:
//
//   - Go's `image/gif` decodes every file and hands back a PALETTED image,
//     which is the same shape `nome.gif` answers -- one index per pixel and
//     a table of colours. So the comparison is index for index and not
//     through a rendering, which is the strongest form it can take: two
//     decoders agreeing about every byte of the LZW stream's output.
//   - And ImageMagick's `-depth 8 RGBA:` is asked the same question again,
//     through the colour table, for the one file Go refuses.
//
// THEY DISAGREE ABOUT ONE FILE and that is the interesting part. §27 requires
// a trailer and `notrailer.gif` has none: Go calls it `unexpected EOF` and
// ImageMagick decodes it. nome follows ImageMagick, because the picture
// arrived and a page that refused it would lose what came through -- so that
// file is checked against ImageMagick alone, and the fact that Go refuses it
// is asserted rather than worked around.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	nomegif "nome/gif"
	"nome/port"
)

func bytesOf(c *port.Cells) []byte {
	n := port.CellsLen(c)
	out := make([]byte, n)
	for i := int32(0); i < n; i++ {
		out[i] = byte(port.CellsAt(c, i))
	}
	return out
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

	magick, _ := exec.LookPath("magick")
	dir := filepath.Join(repo, "test", "gif")
	ents, err := os.ReadDir(dir)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".gif") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		fmt.Printf("  FAIL there are no pictures in test/gif\n")
		os.Exit(1)
	}

	pixels, refused := 0, 0
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}

		// §17 and §18, which are the same three numbers Go's Config
		// answers -- and the version, which Go does not expose at all.
		cfg, cfgErr := gif.DecodeConfig(bytes.NewReader(src))
		v := nomegif.GfVersion(src)
		ok(v == 87 || v == 89,
			fmt.Sprintf("%s: the version is %d", name, v))
		if cfgErr == nil {
			pass++
			ok(int(nomegif.GfWidth(src)) == cfg.Width &&
				int(nomegif.GfHeight(src)) == cfg.Height,
				fmt.Sprintf("%s: nome says the canvas is %dx%d and Go says"+
					" %dx%d", name, nomegif.GfWidth(src),
					nomegif.GfHeight(src), cfg.Width, cfg.Height))
		}

		at := nomegif.GfFirstImage(src)
		if at < 0 {
			note(fmt.Sprintf("%s: nome found no image", name))
			continue
		}
		pass++
		w := int(nomegif.GfImageWidth(src, at))
		h := int(nomegif.GfImageHeight(src, at))

		out, raw := port.NewCells(), port.NewCells()
		dict, stack := port.NewCells(), port.NewCells()
		if st := nomegif.GfDecode(src, at, out, raw, dict, stack); st !=
			nomegif.GfOk() {
			note(fmt.Sprintf("%s was refused (%d)", name, st))
			continue
		}
		pass++
		got := bytesOf(out)
		ok(len(got) == w*h,
			fmt.Sprintf("%s: %d indices for a %dx%d picture", name,
				len(got), w, h))

		// --------------------------------------- Go, index for index
		all, allErr := gif.DecodeAll(bytes.NewReader(src))
		if allErr != nil {
			// THE ONE FILE GO WILL NOT READ. Asserted rather than
			// skipped: if Go starts accepting a missing trailer, this
			// is the line that says the corpus case stopped being one.
			refused++
			ok(name == "notrailer.gif",
				fmt.Sprintf("%s: Go refused it (%v)", name, allErr))
			if magick == "" {
				continue
			}
			pass++
		} else {
			pass++
			ok(int(nomegif.GfImages(src)) == len(all.Image),
				fmt.Sprintf("%s: nome counts %d pictures and Go %d", name,
					nomegif.GfImages(src), len(all.Image)))
			im := all.Image[0]
			ok(im.Rect.Dx() == w && im.Rect.Dy() == h,
				fmt.Sprintf("%s: nome says the picture is %dx%d and Go"+
					" %dx%d", name, w, h, im.Rect.Dx(), im.Rect.Dy()))
			if im.Rect.Dx() == w && im.Rect.Dy() == h {
				wrong := 0
				for y := 0; y < h; y++ {
					for x := 0; x < w; x++ {
						if got[y*w+x] != im.Pix[y*im.Stride+x] {
							wrong++
						}
					}
				}
				ok(wrong == 0,
					fmt.Sprintf("%s: %d of %d indices differ from Go's",
						name, wrong, w*h))
				pixels += w * h
			}
			// THE COLOUR TABLE, entry for entry -- local beating
			// global, which is §20's rule and which Go applies for us
			// by handing back the palette the picture uses.
			n := int(nomegif.GfEntries(src, at))
			bad := 0
			for i := 0; i < n && i < len(im.Palette); i++ {
				r, g, b, _ := im.Palette[i].RGBA()
				if int(nomegif.GfColour(src, at, int32(i), 0)) !=
					int(r>>8) ||
					int(nomegif.GfColour(src, at, int32(i), 1)) !=
						int(g>>8) ||
					int(nomegif.GfColour(src, at, int32(i), 2)) !=
						int(b>>8) {
					bad++
				}
			}
			ok(bad == 0,
				fmt.Sprintf("%s: %d of %d colours are not Go's", name, bad,
					n))
			// AND THE TRANSPARENT INDEX, derived from Go's palette
			// rather than read out of the file a second time: §23's
			// index is the entry Go gives an alpha of nought.
			want := int32(-1)
			for i, c := range im.Palette {
				if _, _, _, a := c.RGBA(); a == 0 {
					want = int32(i)
				}
			}
			ok(nomegif.GfTransparent(src, at) == want,
				fmt.Sprintf("%s: nome says the transparent index is %d and"+
					" Go's palette says %d", name,
					nomegif.GfTransparent(src, at), want))
		}

		// ------------------------------- and ImageMagick, as colours
		//
		// The same picture through the colour table, which is the only
		// form the two programs can be compared in -- and the one
		// place a wrong palette and a wrong index cancel out is
		// exactly where the index comparison above does not.
		if magick == "" {
			continue
		}
		rgba, err := exec.Command(magick, filepath.Join(dir, name),
			"-depth", "8", "RGBA:-").Output()
		if err != nil || len(rgba) != w*h*4 {
			note(fmt.Sprintf("%s: magick gave %d bytes for %dx%d (%v)",
				name, len(rgba), w, h, err))
			continue
		}
		pass++
		trans := nomegif.GfTransparent(src, at)
		wrong := 0
		for i := 0; i < w*h; i++ {
			idx := int32(got[i])
			if idx == trans {
				// A FULLY TRANSPARENT PIXEL HAS NO COLOUR TO COMPARE:
				// what it holds under the transparency is not defined
				// by anything, so only the alpha is asserted.
				if rgba[i*4+3] != 0 {
					wrong++
				}
				continue
			}
			if rgba[i*4] != byte(nomegif.GfColour(src, at, idx, 0)) ||
				rgba[i*4+1] != byte(nomegif.GfColour(src, at, idx, 1)) ||
				rgba[i*4+2] != byte(nomegif.GfColour(src, at, idx, 2)) ||
				rgba[i*4+3] != 255 {
				wrong++
			}
		}
		ok(wrong == 0,
			fmt.Sprintf("%s: %d of %d pixels are not ImageMagick's", name,
				wrong, w*h))
	}

	ok(refused == 1,
		fmt.Sprintf("Go refused %d of the pictures and one of them is the"+
			" corpus case", refused))

	// ------------------------------------------------- and the refusals
	//
	// A status rather than a picture, for a file that is not a GIF at all
	// and for one whose header says so and stops.
	{
		out, raw := port.NewCells(), port.NewCells()
		dict, stack := port.NewCells(), port.NewCells()
		png, err := os.ReadFile(filepath.Join(repo, "test", "pngread",
			"rgb8.png"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		ok(nomegif.GfVersion(png) == -1, "a PNG passed for a GIF")
		ok(nomegif.GfFirstImage(png) == -1, "a PNG has a first image")
		ok(nomegif.GfDecode(png, 0, out, raw, dict, stack) ==
			nomegif.GfNotGif(), "a PNG was decoded as a GIF")
		ok(port.CellsLen(out) == 0, "the refused file left indices behind")

		head := []byte("GIF89a")
		ok(nomegif.GfVersion(head) == -1,
			"a signature with no screen descriptor was accepted")

		// §17's version is three bytes and both values are known: a
		// file that says `GIF90a` is not a version this reads, and the
		// answer is the same -1 a file with no signature gets.
		odd := append([]byte("GIF90a"), make([]byte, 20)...)
		ok(nomegif.GfVersion(odd) == -1, "GIF90a was accepted")
	}

	// AND THE ONE PIECE OF ARITHMETIC THAT IS NOT A READING. §18's packed
	// table size is three bits meaning 2^(n+1), so the eight values are
	// the powers of two from 2 to 256 -- computed here from the
	// specification's own sentence rather than from nome's answer.
	{
		for k := int32(0); k < 8; k++ {
			want := int32(2)
			for i := int32(0); i < k; i++ {
				want *= 2
			}
			ok(nomegif.GfTableEntries(k) == want,
				fmt.Sprintf("a packed size of %d is %d entries and not %d",
					k, nomegif.GfTableEntries(k), want))
		}
		// AND THE HIGH BITS ARE NOT PART OF IT: §18 packs the flag and
		// the colour resolution above the size, so a byte of 0xF7 is
		// still a table of 256.
		ok(nomegif.GfTableEntries(0xF7) == 256,
			fmt.Sprintf("a packed byte of F7 gave %d entries",
				nomegif.GfTableEntries(0xF7)))
	}

	total := pass + fail
	fmt.Printf("  %d pictures, %d pixels\n", len(names), pixels)
	fmt.Printf("  gif: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
	_ = image.Rect
}
