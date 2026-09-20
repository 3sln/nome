// Does a soft mask made of a group mean what a reader thinks it means?
//
// ISO 32000-1 §11.5 defines two ways to derive a mask from a transparency
// group -- from its ALPHA (§11.5.2) and from its LUMINOSITY (§11.5.3) -- and
// §11.6.5.2 says which one a `/SMask` entry in an ExtGState is asking for.
// Every one of those sentences is about a picture a renderer can draw, so
// the gate writes the PDF and asks Ghostscript.
//
// ONE PIXEL A CELL AND NO SCALING, as in `bb blend`: the group's colour and
// alpha vary by COLUMN and the backdrop and source vary by ROW, so device
// pixel (i, j) is one mask value against one composite and nothing else.
// Colours go in as image samples because a PDF real is a decimal and 128/255
// is not one; the backdrop colours in `/BC` are chosen from the fifths,
// which are.
//
// AND THE GROUP'S BOUNDING BOX IS THE POINT OF HALF THE PAGES. §11.5.2 and
// §11.5.3 each end with a sentence about what the mask is OUTSIDE the
// group -- zero for an alpha mask, the backdrop's own luminosity for a
// luminosity one -- and a form XObject whose `/BBox` covers only the left
// columns is how a renderer is asked about it.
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
	"nome/surface"
)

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

// One column: what the group holds there.
type col struct {
	c rgb
	a int32
}

// One row: what is under the masked object and what the object is.
type band struct{ back, src rgb }

// The page. `kind` is §11.6.5.2's subtype, `bbox` how many columns the
// group's bounding box covers, and `bc` the backdrop the luminosity
// derivation composites onto.
func page(kind string, cols []col, bands []band, bc rgb, bbox int) []byte {
	w, h := len(cols), len(bands)
	grpColour, grpAlpha := port.NewCells(), port.NewCells()
	for range bands {
		for i := 0; i < bbox; i++ {
			port.CellsPush(grpColour, cols[i].c.r)
			port.CellsPush(grpColour, cols[i].c.g)
			port.CellsPush(grpColour, cols[i].c.b)
			port.CellsPush(grpAlpha, cols[i].a)
		}
	}
	backBytes, srcBytes := port.NewCells(), port.NewCells()
	for _, b := range bands {
		for range cols {
			port.CellsPush(backBytes, b.back.r)
			port.CellsPush(backBytes, b.back.g)
			port.CellsPush(backBytes, b.back.b)
			port.CellsPush(srcBytes, b.src.r)
			port.CellsPush(srcBytes, b.src.g)
			port.CellsPush(srcBytes, b.src.b)
		}
	}

	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	alpha := pdfimage.PiSamples(deflate(grpAlpha), int32(bbox), int32(h), 1,
		8, pdfimage.PiNone(), -1, -1, port.NewCells(), out, xref)
	inner := pdfimage.PiSamples(deflate(grpColour), int32(bbox), int32(h), 3,
		8, pdfimage.PiNone(), alpha, -1, port.NewCells(), out, xref)

	// The group itself: a form XObject with a transparency group
	// dictionary, which is what §11.6.5.2's `G` entry has to be.
	inside := port.NewCells()
	raw(inside, fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im3 Do Q\n", bbox, h))
	form := pdfwrite.PwOpen(out, xref)
	raw(out, fmt.Sprintf("<< /Type /XObject /Subtype /Form /FormType 1"+
		" /BBox [ 0 0 %d %d ]"+
		" /Group << /S /Transparency /CS /DeviceRGB /I true >>"+
		" /Resources << /XObject << /Im3 %d 0 R >> >> /Length %d >>\n",
		bbox, h, inner, port.CellsLen(inside)))
	pdfwrite.PwStream(out, inside)
	pdfwrite.PwClose(out)

	bcArray := ""
	if kind == "Luminosity" {
		bcArray = fmt.Sprintf(" /BC [ %s %s %s ]", fifth(bc.r), fifth(bc.g),
			fifth(bc.b))
	}
	gs := pdfwrite.PwOpen(out, xref)
	raw(out, fmt.Sprintf("<< /Type /ExtGState /CA 1 /ca 1 /BM /Normal"+
		" /AIS false /SMask << /Type /Mask /S /%s /G %d 0 R%s >> >>",
		kind, form, bcArray))
	pdfwrite.PwClose(out)

	one := pdfimage.PiSamples(deflate(backBytes), int32(w), int32(h), 3, 8,
		pdfimage.PiNone(), -1, -1, port.NewCells(), out, xref)
	two := pdfimage.PiSamples(deflate(srcBytes), int32(w), int32(h), 3, 8,
		pdfimage.PiNone(), -1, -1, port.NewCells(), out, xref)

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

// A byte as an EXACT decimal, which is what keeps the file from saying
// something other than what the buffer holds. Multiples of 51 are the
// fifths and every one of them is two digits or fewer.
func fifth(v int32) string {
	if v%51 != 0 {
		panic(fmt.Sprintf("%d is not a fifth of 255", v))
	}
	return []string{"0", "0.2", "0.4", "0.6", "0.8", "1"}[v/51]
}

// nome's answer for one page, as w*h*3 bytes in the renderer's order.
func mine(kind int32, cols []col, bands []band, bc rgb, bbox int) []byte {
	w, h := len(cols), len(bands)
	group := port.NewCells()
	surface.SuNew(group, int32(bbox), int32(h))
	for y := 0; y < h; y++ {
		for x := 0; x < bbox; x++ {
			c := cols[x]
			surface.SuSet(group, int32(x), int32(y),
				surface.SuMul(c.c.r, c.a), surface.SuMul(c.c.g, c.a),
				surface.SuMul(c.c.b, c.a), c.a)
		}
	}
	// §11.5.3 composites the group onto a backdrop that is `fully opaque`
	// and covers everything; §11.5.2's is transparent black, which is
	// what `TR applied to the input value 0.0` comes to with the identity
	// transfer function. Either way the surface is filled BEFORE the
	// group lands on it, and the sentence about what happens outside the
	// bounding box needs no code of its own.
	mask := port.NewCells()
	surface.SuNew(mask, int32(w), int32(h))
	if kind == surface.SuLuminosityMask() {
		surface.SuFill(mask, bc.r, bc.g, bc.b, 255)
	}
	surface.SuGroup(mask, group, 0, 0, 255, blend.BlNormal(),
		surface.SuSourceOver())

	dst, src := port.NewCells(), port.NewCells()
	surface.SuNew(dst, int32(w), int32(h))
	surface.SuNew(src, int32(w), int32(h))
	for y, b := range bands {
		for x := 0; x < w; x++ {
			surface.SuSet(dst, int32(x), int32(y), b.back.r, b.back.g,
				b.back.b, 255)
			surface.SuSet(src, int32(x), int32(y), b.src.r, b.src.g,
				b.src.b, 255)
		}
	}
	surface.SuThrough(dst, src, mask, 0, 0, 255, kind, blend.BlNormal(),
		surface.SuSourceOver())

	out := make([]byte, 0, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			for ch := int32(0); ch < 3; ch++ {
				out = append(out,
					byte(surface.SuGet(dst, int32(x), int32(y), ch)))
			}
		}
	}
	return out
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	_ = repo
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		note(what)
	}

	cols := []col{{rgb{255, 0, 0}, 255}, {rgb{0, 255, 0}, 128},
		{rgb{0, 0, 255}, 64}, {rgb{255, 255, 255}, 255},
		{rgb{0, 0, 0}, 255}, {rgb{128, 200, 60}, 200},
		{rgb{255, 255, 0}, 0}, {rgb{20, 20, 20}, 96},
		{rgb{90, 90, 90}, 32}, {rgb{200, 180, 40}, 224},
		{rgb{10, 240, 230}, 160}, {rgb{170, 30, 210}, 255}}
	bands := []band{{rgb{255, 255, 255}, rgb{0, 0, 0}},
		{rgb{0, 0, 0}, rgb{255, 255, 255}},
		{rgb{200, 40, 10}, rgb{10, 90, 240}},
		{rgb{60, 120, 180}, rgb{240, 200, 30}},
		{rgb{0, 128, 255}, rgb{255, 0, 128}}}

	// ------------------------------------- what Ghostscript says
	gsPath, _ := exec.LookPath("gs")
	if gsPath == "" {
		fmt.Println("  SKIP gs is not on PATH")
	} else {
		work, err := os.MkdirTemp("", "nome-softmask")
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(work)
		type shot struct {
			kind string
			bc   rgb
			bbox int
		}
		var shots []shot
		for _, bbox := range []int{len(cols), 8} {
			for _, bc := range []rgb{{0, 0, 0}, {255, 255, 255},
				{51, 102, 204}} {
				shots = append(shots, shot{"Luminosity", bc, bbox})
			}
			shots = append(shots, shot{"Alpha", rgb{0, 0, 0}, bbox})
		}
		cells, worst := 0, 0
		for _, s := range shots {
			name := fmt.Sprintf("%s-%d-%d-%d-%d", s.kind, s.bc.r, s.bc.g,
				s.bc.b, s.bbox)
			pdf := filepath.Join(work, name+".pdf")
			os.WriteFile(pdf, page(s.kind, cols, bands, s.bc, s.bbox), 0644)
			drawn := filepath.Join(work, name+".ppm")
			// `-dUseFastColor` IS WHAT MAKES THIS A FAIR QUESTION.
			// §11.5.3 says device colours are converted to DeviceGray
			// `by implementation-defined means`, and the formula this
			// module implements is in a NOTE. Ghostscript's default is
			// to colour-manage DeviceRGB through ICC profiles, which is
			// a different and equally conforming answer -- pure red
			// comes out 79 rather than 77, and a mixed colour by as
			// much as seven levels. The flag turns the management off,
			// and Ghostscript then computes the note's formula to the
			// byte. A renderer asked the wrong question cannot settle
			// anything, and this is the flag that asks the right one.
			cmd := exec.Command(gsPath, "-q", "-dNOPAUSE", "-dBATCH",
				"-dUseFastColor=true", "-sDEVICE=ppmraw", "-r72",
				"-sOutputFile="+drawn, pdf)
			var sb bytes.Buffer
			cmd.Stderr = &sb
			if err := cmd.Run(); err != nil {
				note(fmt.Sprintf("%s: gs will not render it: %v %s", name,
					err, sb.String()))
				continue
			}
			pass++
			pix, err := readPPM(drawn)
			if err != nil || len(pix) != len(cols)*len(bands)*3 {
				note(fmt.Sprintf("%s: %d bytes for %d cells: %v", name,
					len(pix), len(cols)*len(bands), err))
				continue
			}
			pass++
			kind := surface.SuLuminosityMask()
			if s.kind == "Alpha" {
				kind = surface.SuAlphaMask()
			}
			ours := mine(kind, cols, bands, s.bc, s.bbox)
			bad := ""
			for k := 0; k < len(pix); k++ {
				d := int(ours[k]) - int(pix[k])
				if d < 0 {
					d = -d
				}
				cells++
				if d > worst {
					worst = d
				}
				// TWO LEVELS. Ghostscript carries the mask as a real
				// and multiplies it into a real alpha; this carries it
				// as a byte and multiplies bytes. A mask value and an
				// alpha are two roundings before the composite starts,
				// and the composite is a third.
				if d > 2 && bad == "" {
					i, j := (k/3)%len(cols), (k/3)/len(cols)
					bad = fmt.Sprintf("column %d row %d channel %d:"+
						" nome says %d and gs says %d", i, j, k%3,
						ours[k], pix[k])
				}
			}
			ok(bad == "", fmt.Sprintf("%s: %s", name, bad))
		}
		fmt.Printf("  %d masked cells against Ghostscript, worst"+
			" difference %d\n", cells, worst)
	}

	// --------------------------- and what a renderer cannot be asked
	//
	// §11.5.3's formula is `Y = 0.30 x R + 0.59 x G + 0.11 x B`, and the
	// three coefficients add to one. That is not decoration: it is what
	// makes a grey its own luminosity, and it holds for every level.
	{
		greys, mono := 0, 0
		for v := int32(0); v <= 255; v++ {
			if surface.SuLuminosity(v, v, v) != v {
				greys++
			}
		}
		ok(greys == 0, fmt.Sprintf("a grey is not its own luminosity at"+
			" %d levels", greys))
		// AND IT RISES WITH EVERY CHANNEL. A coefficient with the wrong
		// sign, or one channel read for another, still gets the greys
		// right -- monotonicity in each channel separately does not.
		for v := int32(1); v <= 255; v++ {
			// NOT STRICTLY, and that is the arithmetic and not a
			// concession: a coefficient of 0.30 moves the answer by
			// less than a level for most single steps of red. What
			// must hold at every step is that it never goes DOWN, and
			// what must hold over the range is that it goes up.
			if surface.SuLuminosity(v, 40, 80) <
				surface.SuLuminosity(v-1, 40, 80) {
				mono++
			}
			if surface.SuLuminosity(40, v, 80) <
				surface.SuLuminosity(40, v-1, 80) {
				mono++
			}
			if surface.SuLuminosity(40, 80, v) <
				surface.SuLuminosity(40, 80, v-1) {
				mono++
			}
		}
		ok(mono == 0, fmt.Sprintf("luminosity does not rise with every"+
			" channel, in %d steps", mono))
		ok(surface.SuLuminosity(255, 40, 80) >
			surface.SuLuminosity(0, 40, 80) &&
			surface.SuLuminosity(40, 255, 80) >
				surface.SuLuminosity(40, 0, 80) &&
			surface.SuLuminosity(40, 80, 255) >
				surface.SuLuminosity(40, 80, 0),
			"a channel swept end to end did not change the luminosity")
		// AND GREEN WEIGHS MORE THAN RED AND RED MORE THAN BLUE, which
		// is the whole content of 30/59/11 and is what a table of equal
		// thirds would fail.
		ok(surface.SuLuminosity(255, 0, 0) == 77 &&
			surface.SuLuminosity(0, 255, 0) == 150 &&
			surface.SuLuminosity(0, 0, 255) == 28,
			fmt.Sprintf("the primaries are %d %d %d and not 77 150 28",
				surface.SuLuminosity(255, 0, 0),
				surface.SuLuminosity(0, 255, 0),
				surface.SuLuminosity(0, 0, 255)))
	}

	// §11.5.2: `the colours of the constituent objects shall be IGNORED
	// and the colour compositing computations shall not be performed`.
	// So an alpha mask does not change when the group is repainted.
	{
		other := make([]col, len(cols))
		for i, c := range cols {
			other[i] = col{rgb{255 - c.c.r, 255 - c.c.g, 255 - c.c.b}, c.a}
		}
		one := mine(surface.SuAlphaMask(), cols, bands, rgb{0, 0, 0},
			len(cols))
		two := mine(surface.SuAlphaMask(), other, bands, rgb{0, 0, 0},
			len(cols))
		same := true
		for k := range one {
			if one[k] != two[k] {
				same = false
			}
		}
		ok(same, "an alpha mask changed when the group's colours did")

		// And the luminosity derivation is the opposite claim: it is
		// exactly what a repaint DOES change, or the two subtypes would
		// be one subtype.
		three := mine(surface.SuLuminosityMask(), cols, bands, rgb{0, 0, 0},
			len(cols))
		four := mine(surface.SuLuminosityMask(), other, bands, rgb{0, 0, 0},
			len(cols))
		moved := false
		for k := range three {
			if three[k] != four[k] {
				moved = true
			}
		}
		ok(moved, "a luminosity mask did not change when the group's"+
			" colours did")
	}

	// §11.5.3's backdrop is `fully opaque`, so the mask surface it hands
	// over is opaque everywhere and its colours need no un-premultiplying.
	// A surface that was never filled is the one case where the two
	// readings differ -- and there the premultiplied contribution IS the
	// colour over BLACK, which is what NOTE 4 calls the backdrop `most
	// likely to be useful` and what `/BC` defaults to. So the two agree,
	// and a mask built without a backdrop is a black-backdrop mask.
	{
		one := mine(surface.SuLuminosityMask(), cols, bands, rgb{0, 0, 0},
			len(cols))
		w, h := int32(len(cols)), int32(len(bands))
		group, bare := port.NewCells(), port.NewCells()
		surface.SuNew(group, w, h)
		for y := int32(0); y < h; y++ {
			for x, c := range cols {
				surface.SuSet(group, int32(x), y, surface.SuMul(c.c.r, c.a),
					surface.SuMul(c.c.g, c.a), surface.SuMul(c.c.b, c.a),
					c.a)
			}
		}
		surface.SuNew(bare, w, h)
		surface.SuGroup(bare, group, 0, 0, 255, blend.BlNormal(),
			surface.SuSourceOver())
		dst, src := port.NewCells(), port.NewCells()
		surface.SuNew(dst, w, h)
		surface.SuNew(src, w, h)
		for y, b := range bands {
			for x := int32(0); x < w; x++ {
				surface.SuSet(dst, x, int32(y), b.back.r, b.back.g,
					b.back.b, 255)
				surface.SuSet(src, x, int32(y), b.src.r, b.src.g, b.src.b,
					255)
			}
		}
		surface.SuThrough(dst, src, bare, 0, 0, 255,
			surface.SuLuminosityMask(), blend.BlNormal(),
			surface.SuSourceOver())
		off := 0
		for y := int32(0); y < h; y++ {
			for x := int32(0); x < w; x++ {
				for ch := int32(0); ch < 3; ch++ {
					if int(surface.SuGet(dst, x, y, ch)) !=
						int(one[(int(y)*len(cols)+int(x))*3+int(ch)]) {
						off++
					}
				}
			}
		}
		ok(off == 0, fmt.Sprintf("a mask with no backdrop is not a"+
			" black-backdrop mask, in %d channels", off))
	}

	// §11.6.4.3's mask is an OPACITY that multiplies in, so a mask that
	// is 1 everywhere is no mask at all -- `su-through` and `su-group`
	// have to be the same picture, exactly and not nearly.
	{
		w, h := int32(5), int32(4)
		full, group, one, two := port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells()
		surface.SuNew(full, w, h)
		surface.SuFill(full, 255, 255, 255, 255)
		surface.SuNew(group, 3, 2)
		for y := int32(0); y < 2; y++ {
			for x := int32(0); x < 3; x++ {
				surface.SuComposite(group, x, y, 10+60*x, 200-70*y, 90,
					40+100*y, blend.BlNormal(), surface.SuSourceOver())
			}
		}
		surface.SuNew(one, w, h)
		surface.SuFill(one, 30, 60, 90, 200)
		surface.SuNew(two, w, h)
		surface.SuFill(two, 30, 60, 90, 200)
		surface.SuGroup(one, group, 1, 1, 200, blend.BlNormal(),
			surface.SuSourceOver())
		surface.SuThrough(two, group, full, 1, 1, 200,
			surface.SuAlphaMask(), blend.BlNormal(),
			surface.SuSourceOver())
		off := 0
		for y := int32(0); y < h; y++ {
			for x := int32(0); x < w; x++ {
				for ch := int32(0); ch < 4; ch++ {
					if surface.SuGet(one, x, y, ch) !=
						surface.SuGet(two, x, y, ch) {
						off++
					}
				}
			}
		}
		ok(off == 0, fmt.Sprintf("a mask of 1 everywhere changed the"+
			" picture in %d channels", off))

		// AND A MASK OF 0 EVERYWHERE LEAVES THE BACKDROP ALONE, which is
		// §11.5.2's rule for everything outside the group stated as a
		// whole page.
		empty, three := port.NewCells(), port.NewCells()
		surface.SuNew(empty, w, h)
		surface.SuNew(three, w, h)
		surface.SuFill(three, 30, 60, 90, 200)
		surface.SuThrough(three, group, empty, 1, 1, 255,
			surface.SuAlphaMask(), blend.BlNormal(),
			surface.SuSourceOver())
		want := [4]int32{surface.SuMul(30, 200), surface.SuMul(60, 200),
			surface.SuMul(90, 200), 200}
		held := 0
		for y := int32(0); y < h; y++ {
			for x := int32(0); x < w; x++ {
				for ch := int32(0); ch < 4; ch++ {
					if surface.SuGet(three, x, y, ch) != want[ch] {
						held++
					}
				}
			}
		}
		ok(held == 0, fmt.Sprintf("a mask of 0 everywhere let %d"+
			" channels through", held))
	}

	// §11.6.5.2: the mask's coordinate system is the one in force WHEN
	// THE MASK WAS ESTABLISHED, not the object's. So moving the object
	// moves it through a mask that stays where it is -- and the pixel
	// that lands at a point takes that point's mask value.
	{
		w, h := int32(6), int32(1)
		mask, a, b := port.NewCells(), port.NewCells(), port.NewCells()
		surface.SuNew(mask, w, h)
		for x := int32(0); x < w; x++ {
			surface.SuSet(mask, x, 0, 0, 0, 0, x*51)
		}
		group := port.NewCells()
		surface.SuNew(group, 2, 1)
		surface.SuComposite(group, 0, 0, 255, 0, 0, 255, blend.BlNormal(),
			surface.SuSourceOver())
		surface.SuComposite(group, 1, 0, 255, 0, 0, 255, blend.BlNormal(),
			surface.SuSourceOver())
		surface.SuNew(a, w, h)
		surface.SuNew(b, w, h)
		surface.SuThrough(a, group, mask, 1, 0, 255, surface.SuAlphaMask(),
			blend.BlNormal(), surface.SuSourceOver())
		surface.SuThrough(b, group, mask, 3, 0, 255, surface.SuAlphaMask(),
			blend.BlNormal(), surface.SuSourceOver())
		travelled := 0
		for x := int32(0); x < w; x++ {
			// The alpha at a point is that point's mask value, whichever
			// of the two placements put a pixel there.
			if surface.SuGet(a, x, 0, 3) != 0 &&
				surface.SuGet(a, x, 0, 3) != x*51 {
				travelled++
			}
			if surface.SuGet(b, x, 0, 3) != 0 &&
				surface.SuGet(b, x, 0, 3) != x*51 {
				travelled++
			}
		}
		ok(travelled == 0, fmt.Sprintf("the mask travelled with the"+
			" object at %d points", travelled))
	}

	// `su-fill` is every pixel and it is PREMULTIPLIED, which is what
	// the surface holds and what §11.5.3's opaque backdrop needs.
	{
		buf := port.NewCells()
		surface.SuNew(buf, 3, 2)
		surface.SuFill(buf, 200, 100, 50, 128)
		off := 0
		for y := int32(0); y < 2; y++ {
			for x := int32(0); x < 3; x++ {
				want := [4]int32{surface.SuMul(200, 128),
					surface.SuMul(100, 128), surface.SuMul(50, 128), 128}
				for ch := int32(0); ch < 4; ch++ {
					if surface.SuGet(buf, x, y, ch) != want[ch] {
						off++
					}
				}
			}
		}
		ok(off == 0, fmt.Sprintf("a fill left %d channels unlike the"+
			" colour it was given", off))
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  softmask: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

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
