// Do nome's sixteen blend modes agree with a renderer's?
//
// CSS Compositing and Blending 1 §10 and ISO 32000-1 §11.3.5 define the same
// sixteen mixing functions, so there is a second implementation of this
// specification on every machine that can open a PDF. The gate writes one
// page per mode -- a backdrop image, and a source image drawn over it with
// `/BM` set in an ExtGState -- and asks Ghostscript what colour came out.
//
// ONE PIXEL A CELL AND NO SCALING. The two images are grids: row j of the
// backdrop is one colour, column i of the source is another, both drawn at
// exactly their own size, so device pixel (i, j) is B(Bj, Si) and nothing
// else. Colours go in as IMAGE SAMPLES rather than as `rg` operands because
// a PDF real is a decimal and 128/255 is not one.
//
// AND THE SOURCE IS FULLY OPAQUE, which is what isolates the mixing function
// from the compositing around it: with αs and αb both 1, §6's general
// formula collapses to Co = B(Cb, Cs).
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"nome/blend"
	nomedeflate "nome/deflate"
	"nome/pdfimage"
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

func raw(out *port.Cells, s string) {
	for _, v := range []byte(s) {
		port.CellsPush(out, int32(v))
	}
}

func deflate(src *port.Cells) *port.Cells {
	n := func() *port.Cells { return port.NewCells() }
	o := port.NewCells()
	nomedeflate.DzZlib(src, o, n(), n(), n(), n(), n(), n())
	return o
}

type rgb struct{ r, g, b int32 }

// The name PDF knows each mode by. ISO 32000-1 Table 136.
var names = []string{"Normal", "Multiply", "Screen", "Overlay", "Darken",
	"Lighten", "ColorDodge", "ColorBurn", "HardLight", "SoftLight",
	"Difference", "Exclusion", "Hue", "Saturation", "Color", "Luminosity"}

func page(mode string, back, src []rgb) []byte {
	w, h := len(src), len(back)
	backBytes := port.NewCells()
	for _, b := range back {
		for range src {
			port.CellsPush(backBytes, b.r)
			port.CellsPush(backBytes, b.g)
			port.CellsPush(backBytes, b.b)
		}
	}
	srcBytes := port.NewCells()
	for range back {
		for _, s := range src {
			port.CellsPush(srcBytes, s.r)
			port.CellsPush(srcBytes, s.g)
			port.CellsPush(srcBytes, s.b)
		}
	}
	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	one := pdfimage.PiSamples(deflate(backBytes), int32(w), int32(h), 3, 8,
		pdfimage.PiNone(), -1, -1, port.NewCells(), out, xref)
	two := pdfimage.PiSamples(deflate(srcBytes), int32(w), int32(h), 3, 8,
		pdfimage.PiNone(), -1, -1, port.NewCells(), out, xref)
	gs := pdfwrite.PwOpen(out, xref)
	raw(out, fmt.Sprintf("<< /Type /ExtGState /BM /%s /CA 1 /ca 1 >>", mode))
	pdfwrite.PwClose(out)

	content := port.NewCells()
	raw(content, fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q\n", w, h))
	raw(content, fmt.Sprintf("q /GS gs %d 0 0 %d 0 0 cm /Im2 Do Q\n", w, h))
	cs := pdfwrite.PwOpen(out, xref)
	raw(out, fmt.Sprintf("<< /Length %d >>\n", port.CellsLen(content)))
	pdfwrite.PwStream(out, content)
	pdfwrite.PwClose(out)
	at := pdfwrite.PwObjects(xref) + 1
	pages := pdfwrite.PwOpen(out, xref)
	raw(out, fmt.Sprintf("<< /Type /Pages /Kids [ %d 0 R ] /Count 1 >>", at))
	pdfwrite.PwClose(out)
	pdfwrite.PwOpen(out, xref)
	raw(out, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox"+
		" [ 0 0 %d %d ] /Group << /S /Transparency /CS /DeviceRGB >>"+
		" /Resources << /XObject << /Im1 %d 0 R /Im2 %d 0 R >>"+
		" /ExtGState << /GS %d 0 R >> >> /Contents %d 0 R >>",
		pages, w, h, one, two, gs, cs))
	pdfwrite.PwClose(out)
	cat := pdfwrite.PwOpen(out, xref)
	raw(out, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))
	pdfwrite.PwClose(out)
	end := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, cat, end)
	return bytesOf(out)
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
	_ = repo

	// Colours chosen to reach the corners of every formula: black and
	// white (where color-dodge and color-burn have their exceptions), a
	// grey (where the non-separable modes have no saturation to move),
	// the primaries, and a spread in between.
	back := []rgb{{0, 0, 0}, {255, 255, 255}, {128, 128, 128},
		{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {64, 32, 200},
		{200, 180, 40}, {17, 200, 90}, {250, 8, 130}, {91, 91, 30},
		{33, 66, 99}}
	src := []rgb{{0, 0, 0}, {255, 255, 255}, {128, 128, 128},
		{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {31, 220, 77},
		{240, 120, 60}, {128, 255, 0}, {7, 7, 250}, {170, 170, 170},
		{99, 66, 33}}

	gsPath, _ := exec.LookPath("gs")
	if gsPath == "" {
		fmt.Println("  SKIP gs is not on PATH")
		fmt.Println("  blend: 0 of 0")
		return
	}
	work, err := os.MkdirTemp("", "nome-blend")
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(work)

	cells, worst := 0, 0
	byMode := map[string]int{}
	for mode := 0; mode < int(blend.BlModes()); mode++ {
		name := names[mode]
		pdf := filepath.Join(work, name+".pdf")
		os.WriteFile(pdf, page(name, back, src), 0644)
		drawn := filepath.Join(work, name+".ppm")
		cmd := exec.Command(gsPath, "-q", "-dNOPAUSE", "-dBATCH",
			"-sDEVICE=ppmraw", "-r72", "-sOutputFile="+drawn, pdf)
		var sb bytes.Buffer
		cmd.Stderr = &sb
		if err := cmd.Run(); err != nil {
			note(fmt.Sprintf("%s: gs will not render it: %v %s", name, err,
				sb.String()))
			continue
		}
		pass++
		pix, err := readPPM(drawn)
		if err != nil {
			note(fmt.Sprintf("%s: %v", name, err))
			continue
		}
		pass++
		if len(pix) != len(back)*len(src)*3 {
			note(fmt.Sprintf("%s: %d bytes for %d cells", name, len(pix),
				len(back)*len(src)))
			continue
		}
		pass++
		bad := ""
		for j, b := range back {
			for i, s := range src {
				for ch := 0; ch < 3; ch++ {
					mine := int(blend.BlBlend(int32(mode), b.r, b.g, b.b,
						s.r, s.g, s.b, int32(ch)))
					theirs := int(pix[(j*len(src)+i)*3+ch])
					cells++
					d := mine - theirs
					if d < 0 {
						d = -d
					}
					if d > worst {
						worst = d
					}
					if d > byMode[name] {
						byMode[name] = d
					}
					// THE TOLERANCE IS ONE LEVEL, and it is not a
					// shrug: Ghostscript blends in floating point and
					// quantises at the end, this blends in bytes the
					// whole way, and two roundings of the same real
					// number can land either side of a boundary. What
					// it is NOT is room for a different formula --
					// every mode below is exact or one away, and the
					// one that is allowed more says so by name.
					limit := 1
					if mode >= int(blend.BlHue()) {
						// The non-separable four are three roundings
						// deep before they start: a luminosity, a
						// difference applied to every channel, and a
						// clip against a luminosity computed again.
						// Two levels is what that costs and it is
						// measured, not allowed for.
						limit = 2
					}
					if d > limit && bad == "" {
						bad = fmt.Sprintf("backdrop %v source %v channel"+
							" %d: nome says %d and gs says %d", b, s, ch,
							mine, theirs)
					}
				}
			}
		}
		ok(bad == "", fmt.Sprintf("%s: %s", name, bad))
	}

	// AND THE THINGS A RENDERER CANNOT BE ASKED. The specification's own
	// sentences about what a mode does, which are claims about every
	// colour rather than about the ones drawn above.
	{
		// §10.1.2: `multiplying any color with black results in black`
		// and `with white preserves the original color`.
		blackens, keeps := true, true
		for v := int32(0); v <= 255; v++ {
			if blend.BlMix(blend.BlMultiply(), v, 0) != 0 {
				blackens = false
			}
			if blend.BlMix(blend.BlMultiply(), v, 255) != v {
				keeps = false
			}
		}
		ok(blackens, "multiplying by black is not black")
		ok(keeps, "multiplying by white does not keep the colour")

		// §10.1.3: `screening any color with white produces white;
		// screening with black leaves the original color unchanged`.
		whitens, same := true, true
		for v := int32(0); v <= 255; v++ {
			if blend.BlMix(blend.BlScreen(), v, 255) != 255 {
				whitens = false
			}
			if blend.BlMix(blend.BlScreen(), v, 0) != v {
				same = false
			}
		}
		ok(whitens, "screening with white is not white")
		ok(same, "screening with black changes the colour")

		// §10.1.4: `overlay is the inverse of the hard-light blend
		// mode` -- which is a statement about two functions and holds
		// for every pair of colours.
		inverse := true
		for b := int32(0); b <= 255; b += 3 {
			for s := int32(0); s <= 255; s += 3 {
				if blend.BlMix(blend.BlOverlay(), b, s) !=
					blend.BlMix(blend.BlHardLight(), s, b) {
					inverse = false
				}
			}
		}
		ok(inverse, "overlay is not hard-light with its arguments swapped")

		// §10.1.7: `painting with black produces no changes` (dodge),
		// and §10.1.8: `painting with white produces no change` (burn).
		dodge, burn := true, true
		for v := int32(0); v <= 255; v++ {
			if blend.BlMix(blend.BlColorDodge(), v, 0) != v {
				dodge = false
			}
			if blend.BlMix(blend.BlColorBurn(), v, 255) != v {
				burn = false
			}
		}
		ok(dodge, "dodging with black changes the colour")
		ok(burn, "burning with white changes the colour")

		// §10.1.11: `painting with white inverts the backdrop color;
		// painting with black produces no change`.
		inverts, nothing := true, true
		for v := int32(0); v <= 255; v++ {
			if blend.BlMix(blend.BlDifference(), v, 255) != 255-v {
				inverts = false
			}
			if blend.BlMix(blend.BlDifference(), v, 0) != v {
				nothing = false
			}
		}
		ok(inverts, "difference with white does not invert")
		ok(nothing, "difference with black changes the colour")

		// §10.2.2: `painting with this mode in an area of the backdrop
		// that is a pure gray (no saturation) produces no change`.
		grey := true
		for v := int32(0); v <= 255; v += 5 {
			for ch := int32(0); ch < 3; ch++ {
				if blend.BlNonseparable(blend.BlSaturation(), v, v, v,
					200, 30, 90, ch) != v {
					grey = false
				}
			}
		}
		ok(grey, "saturating a grey backdrop changed it")

		// EVERY MODE ANSWERS IN RANGE, for every pair of colours it
		// can be handed -- which is the one claim that is about the
		// arithmetic rather than about the picture.
		out := 0
		for mode := int32(0); mode < blend.BlModes(); mode++ {
			for i := int32(0); i <= 255; i += 5 {
				for j := int32(0); j <= 255; j += 7 {
					for ch := int32(0); ch < 3; ch++ {
						v := blend.BlBlend(mode, i, j, 255-i, j, 255-j, i,
							ch)
						if v < 0 || v > 255 {
							out++
						}
					}
				}
			}
		}
		ok(out == 0, fmt.Sprintf("%d answers fell outside 0..255", out))

		// AND THE SQUARE ROOT IS A FLOOR, which is what makes it one
		// answer in four languages.
		roots := true
		for v := int32(0); v <= 255; v++ {
			r := blend.BlIsqrt(v)
			if r*r > v*255 || (r+1)*(r+1) <= v*255 {
				roots = false
			}
		}
		ok(roots, "the integer square root is not the largest one that fits")
	}

	var loud []string
	for _, n := range names {
		if byMode[n] > 0 {
			loud = append(loud, fmt.Sprintf("%s %d", n, byMode[n]))
		}
	}
	fmt.Printf("  %d cells over %d modes, worst difference %d (%s)\n",
		cells, len(names), worst, strings.Join(loud, ", "))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  blend: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// A raw PPM, which is the one image format that is a header and then the
// bytes.
func readPPM(path string) ([]byte, error) {
	d, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fields, at := 0, 0
	for fields < 4 && at < len(d) {
		for at < len(d) && (d[at] == ' ' || d[at] == '\n' || d[at] == '\t') {
			at++
		}
		if at < len(d) && d[at] == '#' {
			for at < len(d) && d[at] != '\n' {
				at++
			}
			continue
		}
		start := at
		for at < len(d) && d[at] != ' ' && d[at] != '\n' && d[at] != '\t' {
			at++
		}
		word := string(d[start:at])
		if fields == 0 && word != "P6" {
			return nil, fmt.Errorf("%s is a %q and not a P6", path, word)
		}
		if fields > 0 {
			if _, err := strconv.Atoi(strings.TrimSpace(word)); err != nil {
				return nil, fmt.Errorf("%s: %q is not a number", path, word)
			}
		}
		fields++
	}
	return d[at+1:], nil
}
