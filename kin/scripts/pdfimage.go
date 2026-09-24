// Is the picture in the PDF the picture in the file?
//
// ISO 32000-1 §8.9.5 and Table 89. An image XObject is a stream whose
// dictionary says how to read the bytes as a picture, and for a JPEG the
// bytes are the file's own -- SPEC §2.3's `JPEG and JPEG 2000 pass through
// WITHOUT re-encoding`. So there are two claims and they are checked
// differently.
//
// THE DICTIONARY is taken apart by a reader in this file that shares no code
// with nome, and every number in it is compared against nome.jpeg's reading
// of the same file -- which bb jpeg has already compared against ImageMagick
// and Go.
//
// AND THE PICTURE IS RENDERED. Ghostscript draws the page nome wrote;
// ImageMagick decodes the original JPEG; the two are compared pixel for
// pixel. That is the only check that can tell a pass-through from a
// plausible-looking one, and it is what settles the CMYK question: a
// four-component JPEG with an Adobe marker holds complemented samples, and
// the difference between writing `/Decode [1 0 1 0 1 0 1 0]` and not is the
// difference between an exact match and a photographic negative.
package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	nomedeflate "nome/deflate"
	nomegif "nome/gif"
	"nome/icc"
	"nome/jpeg"
	"nome/pdfimage"
	"nome/pdfwrite"
	"nome/pngread"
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

type object struct {
	num  int
	body string
	data []byte
}

var objStart = regexp.MustCompile(`(?m)^(\d+) 0 obj\n`)

func objects(file []byte) (map[int]object, error) {
	out := map[int]object{}
	locs := objStart.FindAllSubmatchIndex(file, -1)
	for i, loc := range locs {
		num, _ := strconv.Atoi(string(file[loc[2]:loc[3]]))
		end := len(file)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		chunk := file[loc[1]:end]
		stop := bytes.Index(chunk, []byte("\nendobj\n"))
		if stop < 0 {
			return nil, fmt.Errorf("object %d has no endobj", num)
		}
		chunk = chunk[:stop]
		o := object{num: num}
		if at := bytes.Index(chunk, []byte("stream\n")); at >= 0 {
			o.body = string(chunk[:at])
			rest := chunk[at+len("stream\n"):]
			fin := bytes.LastIndex(rest, []byte("\nendstream"))
			if fin < 0 {
				return nil, fmt.Errorf("object %d has no endstream", num)
			}
			o.data = rest[:fin]
		} else {
			o.body = string(chunk)
		}
		out[num] = o
	}
	return out, nil
}

func entry(body, key string) string {
	at := strings.Index(body, "/"+key+" ")
	if at < 0 {
		return ""
	}
	rest := body[at+len(key)+2:]
	if strings.HasPrefix(rest, "[") {
		// BALANCED, because an array can hold an array: an indexed
		// colour space whose base is a profile is `[ /Indexed [
		// /ICCBased 2 0 R ] 3 <...> ]`, and stopping at the first `]`
		// would read half of it and call it the value.
		depth := 0
		for i, c := range rest {
			if c == '[' {
				depth++
			} else if c == ']' {
				depth--
				if depth == 0 {
					return rest[:i+1]
				}
			}
		}
	}
	if strings.HasPrefix(rest, "<<") {
		if end := strings.Index(rest, ">>"); end >= 0 {
			return rest[:end+2]
		}
	}
	f := strings.Fields(rest)
	if len(f) >= 3 && f[2] == "R" {
		return strings.Join(f[:3], " ")
	}
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// §7.2.6's data colour space, as a component count, read out of the
// profile's own header rather than asked of `nome.icc`. `GRAY`, `RGB ` and
// `CMYK` are the three §8.6.5.5 has a colour space for.
func componentsOf(profile []byte) int {
	if len(profile) < 20 {
		return 0
	}
	switch string(profile[16:20]) {
	case "GRAY":
		return 1
	case "RGB ", "Lab ":
		return 3
	case "CMYK":
		return 4
	}
	return 0
}

// The profile a JPEG carries, read by a walk over the markers that shares
// nothing with `nome.jpeg` -- which is what makes the expectation below a
// second derivation rather than a restatement. ICC's `Embedding ICC
// profiles in JPEG` puts `ICC_PROFILE\0` and a two-byte count at the front
// of every APP2 that belongs to it, and the pieces go back together IN
// SEQUENCE ORDER.
//
// It exists because a truncated profile and no profile at all are
// different answers and `nome.icc` gives the same one for both: asking
// nome whether the file has a profile would let a reader that lost half of
// it look exactly like a file that never had one.
func app2Profile(img []byte) []byte {
	pieces := map[int][]byte{}
	last := 0
	for i := 2; i+4 <= len(img); {
		if img[i] != 0xFF {
			break
		}
		m := img[i+1]
		if m == 0xD8 || m == 0xD9 {
			i += 2
			continue
		}
		n := int(binary.BigEndian.Uint16(img[i+2:]))
		if m == 0xDA {
			break
		}
		if m == 0xE2 && i+18 <= len(img) &&
			string(img[i+4:i+16]) == "ICC_PROFILE\x00" {
			seq := int(img[i+16])
			pieces[seq] = img[i+18 : i+2+n]
			if int(img[i+17]) > last {
				last = int(img[i+17])
			}
		}
		i += 2 + n
	}
	var out []byte
	for k := 1; k <= last; k++ {
		out = append(out, pieces[k]...)
	}
	// §7.2.1: the first four bytes are the size the profile claims, and
	// a profile that arrived in pieces is whole exactly when they agree.
	if len(out) < 4 || int(binary.BigEndian.Uint32(out)) != len(out) {
		return nil
	}
	return out
}

// A JPEG's profile, written as its own stream and answered as an object
// number -- or -1 for a file that brought none.
//
// A PROFILE THAT DOES NOT FIT THE PICTURE IS NOT THE PICTURE'S COLOUR
// SPACE. §8.9.5.1 gives an image's colour space as the one its samples are
// in, so a three-component profile on a one-component JPEG describes
// something else the file happened to carry -- `icc-big.jpg` is exactly
// that, and the picture goes in with a device space rather than with a
// dictionary that contradicts itself.
func jpegProfile(img []byte, out, xref *port.Cells) int32 {
	p := port.NewCells()
	if jpeg.JgIcc(img, p) <= 0 || icc.IcStatus(p) != icc.IcOk() {
		return -1
	}
	if icc.IcComponents(p) != jpeg.JgComponents(img) {
		return -1
	}
	z := port.NewCells()
	nomedeflate.DzZlib(p, z, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells())
	return pdfimage.PiIcc(z, icc.IcComponents(p), 1, out, xref)
}

// A whole one-page PDF with the image drawn at its own size, which is what
// something else can be asked to render.
func page(img []byte, invert int32, withProfile bool) []byte {
	body := cellsOf(img)
	w, h := jpeg.JgWidth(img), jpeg.JgHeight(img)
	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	profile := int32(-1)
	if withProfile {
		profile = jpegProfile(img, out, xref)
	}
	xo := pdfimage.PiJpeg(body, w, h, jpeg.JgComponents(img), invert,
		profile, out, xref)
	content := port.NewCells()
	rawStr(content, fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q\n", w, h))
	cs := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Length %d >>\n", port.CellsLen(content)))
	pdfwrite.PwStream(out, content)
	pdfwrite.PwClose(out)
	at := pdfwrite.PwObjects(xref) + 1
	pages := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Pages /Kids [ %d 0 R ] /Count 1 >>", at))
	pdfwrite.PwClose(out)
	pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox"+
		" [ 0 0 %d %d ] /Resources << /XObject << /Im1 %d 0 R >> >>"+
		" /Contents %d 0 R >>", pages, w, h, xo, cs))
	pdfwrite.PwClose(out)
	cat := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))
	pdfwrite.PwClose(out)
	end := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, cat, end)
	return bytesOf(out)
}

// A GIF into a page, which is one route and not five: §2.3 decodes
// everything that is not a JPEG and re-encodes it, and a GIF is INDEXED --
// so what goes in is `nome.gif`'s indices, `FlateDecode`d, with the colour
// table as §8.6.6.3's lookup and the transparent index as an `/SMask`.
//
// NOTHING IN `nome.pdfimage` KNEW ABOUT GIF AND NOTHING HAD TO. The palette
// path D659 built for a PNG takes a table of RGB triples and a stream of
// indices, and that is what a GIF is; the only new code is the arithmetic
// that turns one transparent INDEX into a plane of 0 and 255.
func gifPage(img []byte) ([]byte, bool) {
	at := nomegif.GfFirstImage(img)
	if at < 0 {
		return nil, false
	}
	indices, raw := port.NewCells(), port.NewCells()
	dict, stack := port.NewCells(), port.NewCells()
	if nomegif.GfDecode(img, at, indices, raw, dict, stack) !=
		nomegif.GfOk() {
		return nil, false
	}
	w, h := nomegif.GfImageWidth(img, at), nomegif.GfImageHeight(img, at)
	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	deflate := func(src *port.Cells) *port.Cells {
		o := port.NewCells()
		nomedeflate.DzZlib(src, o, port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells())
		return o
	}
	// §23's transparent index is a RULE and not a channel, so the mask is
	// built from WHERE the index is used -- which is what `pr-alpha-plane`
	// does for a `tRNS` chunk, one level of indirection away.
	trans := nomegif.GfTransparent(img, at)
	mask := int32(-1)
	if trans >= 0 {
		alpha := port.NewCells()
		for i := int32(0); i < port.CellsLen(indices); i++ {
			if port.CellsAt(indices, i) == trans {
				port.CellsPush(alpha, 0)
			} else {
				port.CellsPush(alpha, 255)
			}
		}
		mask = pdfimage.PiSamples(deflate(alpha), w, h, 1, 8,
			pdfimage.PiNone(), -1, -1, port.NewCells(), out, xref)
	}
	palette := port.NewCells()
	for i := int32(0); i < nomegif.GfEntries(img, at); i++ {
		for ch := int32(0); ch < 3; ch++ {
			port.CellsPush(palette, nomegif.GfColour(img, at, i, ch))
		}
	}
	xo := pdfimage.PiSamples(deflate(indices), w, h, 1, 8,
		pdfimage.PiNone(), mask, -1, palette, out, xref)
	if xo < 0 {
		return nil, false
	}
	content := port.NewCells()
	rawStr(content, fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q\n", w, h))
	cs := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Length %d >>\n", port.CellsLen(content)))
	pdfwrite.PwStream(out, content)
	pdfwrite.PwClose(out)
	first := pdfwrite.PwObjects(xref) + 1
	pages := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Pages /Kids [ %d 0 R ] /Count 1 >>",
		first))
	pdfwrite.PwClose(out)
	pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox"+
		" [ 0 0 %d %d ] /Resources << /XObject << /Im1 %d 0 R >> >>"+
		" /Contents %d 0 R >>", pages, w, h, xo, cs))
	pdfwrite.PwClose(out)
	cat := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))
	pdfwrite.PwClose(out)
	end := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, cat, end)
	return bytesOf(out), true
}

// A PNG into a page, by whichever route the file needs -- and THE ROUTE IS
// NAMED BY ITS CAUSE, because there are two unrelated reasons a picture
// cannot pass through and a corpus that called them both `split` could not
// tell whether either had been reached. `/Predictor 15` describes one
// picture of a stated width, so an INTERLACED file has to be laid out
// first; and PDF keeps the alpha in a separate object, so an interleaved
// alpha CHANNEL has to be unwoven. A file can need both.
func pngPage(img []byte, withProfile bool) ([]byte, string) {
	raw, z := port.NewCells(), port.NewCells()
	st := port.NewCells()
	sa, sb, sc, sd, se := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	if pngread.PrRead(img, raw, z, st, sa, sb, sc, sd, se) !=
		pngread.PrOk() {
		return nil, "unreadable"
	}
	w, h := pngread.PrWidth(img), pngread.PrHeight(img)
	depth := pngread.PrDepth(img)
	colour := pngread.PrColour(img)
	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)

	deflate := func(src *port.Cells) *port.Cells {
		o := port.NewCells()
		nomedeflate.DzZlib(src, o, port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells())
		return o
	}

	// A PROFILE IF THE FILE BROUGHT ONE, written before anything can
	// name it. §8.6.5.5's /N comes from the profile rather than from
	// the caller, because a file whose two halves disagree about how
	// many components a colour has is a file no reader can rescue.
	profile := int32(-1)
	{
		p, z := port.NewCells(), port.NewCells()
		m := func() *port.Cells { return port.NewCells() }
		want := pngread.PrColourChannels(img)
		if pngread.PrColour(img) == 3 {
			want = 3
		}
		if withProfile &&
			pngread.PrIccp(img, p, z, m(), m(), m(), m(), m(), m()) > 0 &&
			icc.IcStatus(p) == icc.IcOk() &&
			icc.IcComponents(p) == want {
			profile = pdfimage.PiIcc(deflate(p), icc.IcComponents(p), 1,
				out, xref)
		}
	}

	// The alpha, if there is any, is always its own eight-bit image.
	mask := int32(-1)
	if pngread.PrHasAlpha(img) == 1 {
		alpha := port.NewCells()
		pngread.PrAlphaPlane(img, raw, alpha)
		mask = pdfimage.PiSamples(deflate(alpha), w, h, 1,
			pngread.PrAlphaDepth(img), pdfimage.PiNone(), -1, -1,
			port.NewCells(), out, xref)
	}

	palette := port.NewCells()
	if colour == 3 {
		at := chunkAt(img, "PLTE")
		n := int(binary.BigEndian.Uint32(img[at:]))
		for _, v := range img[at+8 : at+8+n] {
			port.CellsPush(palette, int32(v))
		}
	}
	components := pngread.PrColourChannels(img)

	route := ""
	var xo int32
	if pngread.PrPassable(img) == 1 {
		// THE BYTES AS THEY ARE. /Predictor 15 is PNG's filtering, so
		// the IDAT is already the stream a reader reconstructs.
		idat := port.NewCells()
		pngread.PrIdat(img, idat)
		route = "through"
		xo = pdfimage.PiSamples(idat, w, h, components, depth,
			pdfimage.PiPngPredictor(), mask, profile, palette, out, xref)
	} else {
		// Either the picture arrived in seven pieces, or an alpha
		// CHANNEL has to come out of the middle of the pixels, or both
		// -- and what is left in every case is re-encoded. The
		// de-interlacing is `pr-read`'s and has already happened; what
		// is named here is why the bytes cannot be the file's.
		plane := port.NewCells()
		pngread.PrColourPlane(img, raw, plane)
		if pngread.PrInterlace(img) == 1 {
			route = "deinterlace"
		}
		if pngread.PrOpaqueType(img) == 0 {
			if route != "" {
				route += "+"
			}
			route += "unweave"
		}
		xo = pdfimage.PiSamples(deflate(plane), w, h, components, depth,
			pdfimage.PiNone(), mask, profile, palette, out, xref)
	}
	if mask >= 0 {
		route += "+mask"
	}
	if xo < 0 {
		return nil, route + " (refused)"
	}

	content := port.NewCells()
	raw2 := fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q\n", w, h)
	for _, v := range []byte(raw2) {
		port.CellsPush(content, int32(v))
	}
	cs := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Length %d >>\n", port.CellsLen(content)))
	pdfwrite.PwStream(out, content)
	pdfwrite.PwClose(out)
	at := pdfwrite.PwObjects(xref) + 1
	pages := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Pages /Kids [ %d 0 R ] /Count 1 >>",
		at))
	pdfwrite.PwClose(out)
	pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox"+
		" [ 0 0 %d %d ] /Resources << /XObject << /Im1 %d 0 R >> >>"+
		" /Contents %d 0 R >>", pages, w, h, xo, cs))
	pdfwrite.PwClose(out)
	cat := pdfwrite.PwOpen(out, xref)
	rawStr(out, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))
	pdfwrite.PwClose(out)
	end := pdfwrite.PwXref(out, xref)
	pdfwrite.PwTrailer(out, xref, cat, end)
	return bytesOf(out), route
}

func rawStr(out *port.Cells, s string) {
	for _, v := range []byte(s) {
		port.CellsPush(out, int32(v))
	}
}

func inflate(b []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

func refOf(v string) int {
	f := strings.Fields(v)
	if len(f) != 3 || f[2] != "R" {
		return -1
	}
	n, _ := strconv.Atoi(f[0])
	return n
}

// ImageMagick's reading of a file, as the plane a PDF would hold: the
// colour channels packed at the picture's own depth, or the alpha alone.
// Nothing of nome's is involved in producing it.
func planeOf(magick, path string, img []byte, alphaOnly bool) []byte {
	depth := int(pngread.PrDepth(img))
	if alphaOnly {
		depth = int(pngread.PrAlphaDepth(img))
	}
	// `-endian MSB`, because ImageMagick writes a raw sixteen-bit dump
	// least significant byte first and PNG and PDF both write it the
	// other way. The bytes are the comparison, so the order is part of
	// it.
	out, err := exec.Command(magick, path, "-depth", fmt.Sprint(depth),
		"-endian", "MSB", "RGBA:-").Output()
	if err != nil {
		return nil
	}
	wide := 1
	if depth == 16 {
		wide = 2
	}
	// RGBA: is four channels whatever the file had; which of them are
	// the picture's is what the colour type says.
	keep := int(pngread.PrColourChannels(img))
	var plane []byte
	n := int(pngread.PrWidth(img)) * int(pngread.PrHeight(img))
	for i := 0; i < n; i++ {
		px := out[i*4*wide : (i+1)*4*wide]
		if alphaOnly {
			plane = append(plane, px[3*wide:4*wide]...)
			continue
		}
		plane = append(plane, px[0:keep*wide]...)
	}
	return plane
}

// Whether a PNG brought a colour profile with it.
// The profile a PNG carries, inflated by a reader that shares nothing with
// `nome.pngread` -- §11.3.2.3's `iCCP` is a name, a null, a compression
// method and a zlib stream. Asking nome whether the file has a profile
// would let a reader that lost it look like a file that never had one,
// which is the hole D658 found on the JPEG side of this gate.
func pngProfile(img []byte) []byte {
	at := chunkAt(img, "iCCP")
	if at < 0 {
		return nil
	}
	n := int(binary.BigEndian.Uint32(img[at:]))
	d := img[at+8 : at+8+n]
	k := bytes.IndexByte(d, 0)
	if k < 0 || k+2 > len(d) {
		return nil
	}
	out, err := inflate(d[k+2:])
	if err != nil || len(out) < 20 ||
		int(binary.BigEndian.Uint32(out)) != len(out) {
		return nil
	}
	return out
}

// And whether it can be the picture's colour space at all, which is a
// question about how many components it describes. AN INDEXED IMAGE ASKS
// FOR THREE whatever its samples are: the profile belongs to the BASE
// space, and a `PLTE` entry is red, green and blue.
func profileFits(img []byte) bool {
	p := pngProfile(img)
	if len(p) == 0 {
		return false
	}
	want := int(pngread.PrColourChannels(img))
	if pngread.PrColour(img) == 3 {
		want = 3
	}
	return componentsOf(p) == want
}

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

	dir := filepath.Join(repo, "test", "jpeg")
	ents, err := os.ReadDir(dir)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".jpg") &&
			e.Name() != "arithmetic.jpg" {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		fmt.Printf("  FAIL there are no images in test/jpeg\n")
		os.Exit(1)
	}

	spaces := map[int32]string{1: "/DeviceGray", 3: "/DeviceRGB",
		4: "/DeviceCMYK"}

	for _, name := range names {
		img, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		file := page(img, jpeg.JgInverted(img), true)
		objs, err := objects(file)
		if err != nil {
			note(fmt.Sprintf("%s: %v", name, err))
			continue
		}
		pass++
		var xo object
		for _, o := range objs {
			if entry(o.body, "Subtype") == "/Image" {
				xo = o
			}
		}
		if xo.num == 0 {
			note(fmt.Sprintf("%s: there is no image XObject", name))
			continue
		}
		pass++

		// Table 89.
		ok(entry(xo.body, "Type") == "/XObject",
			fmt.Sprintf("%s: Type is %q", name, entry(xo.body, "Type")))
		ok(entry(xo.body, "Width") == fmt.Sprint(jpeg.JgWidth(img)) &&
			entry(xo.body, "Height") == fmt.Sprint(jpeg.JgHeight(img)),
			fmt.Sprintf("%s: the XObject is %sx%s and the file is %dx%d",
				name, entry(xo.body, "Width"), entry(xo.body, "Height"),
				jpeg.JgWidth(img), jpeg.JgHeight(img)))
		// §8.6.5.5 IF THE FILE BROUGHT A PROFILE THAT FITS IT, and
		// §8.6.4's device name otherwise. The two are told apart by
		// the profile rather than by the picture: `icc-big.jpg` has a
		// three-component profile on a one-component image, which is
		// something the file carries and not the colour its samples
		// are in.
		own := app2Profile(img)
		fits := len(own) > 0 &&
			componentsOf(own) == int(jpeg.JgComponents(img))
		space := entry(xo.body, "ColorSpace")
		if fits {
			ok(strings.HasPrefix(space, "[ /ICCBased"),
				fmt.Sprintf("%s: a profiled image is in %q", name, space))
			p := objs[refOf(strings.TrimSuffix(strings.TrimPrefix(space,
				"[ /ICCBased "), " ]"))]
			flat, err := inflate(p.data)
			if err != nil {
				note(fmt.Sprintf("%s: the profile is not zlib: %v", name,
					err))
			} else {
				pass++
				// THE PROFILE IS PUT BACK TOGETHER FIRST. A JPEG
				// segment holds 65533 bytes at most, so `icc-big.jpg`
				// arrives in two pieces and `icc-split.jpg` in two
				// small ones -- what goes into the PDF is one stream
				// either way, and the bytes are the file's.
				ok(bytes.Equal(flat, own),
					fmt.Sprintf("%s: the embedded profile is %d bytes and"+
						" the file's is %d", name, len(flat), len(own)))
				ok(entry(p.body, "N") == fmt.Sprint(componentsOf(own)),
					fmt.Sprintf("%s: /N is %q and the profile has %d"+
						" components", name, entry(p.body, "N"),
						componentsOf(own)))
			}
		} else {
			ok(space == spaces[jpeg.JgComponents(img)],
				fmt.Sprintf("%s: %d components went into %q", name,
					jpeg.JgComponents(img), space))
		}
		ok(entry(xo.body, "BitsPerComponent") == "8",
			fmt.Sprintf("%s: BitsPerComponent is %q", name,
				entry(xo.body, "BitsPerComponent")))
		ok(entry(xo.body, "Filter") == "/DCTDecode",
			fmt.Sprintf("%s: Filter is %q", name,
				entry(xo.body, "Filter")))
		ok(entry(xo.body, "Length") == fmt.Sprint(len(img)),
			fmt.Sprintf("%s: Length is %q and the file is %d bytes", name,
				entry(xo.body, "Length"), len(img)))

		// THE BYTES ARE THE FILE'S. This is what `without re-encoding`
		// means and it is one comparison.
		ok(bytes.Equal(xo.data, img),
			fmt.Sprintf("%s: the stream is %d bytes and the file is %d",
				name, len(xo.data), len(img)))

		// /Decode, and only where it belongs.
		if jpeg.JgInverted(img) == 1 {
			ok(entry(xo.body, "Decode") == "[ 1 0 1 0 1 0 1 0 ]",
				fmt.Sprintf("%s: Decode is %q", name,
					entry(xo.body, "Decode")))
		} else {
			ok(entry(xo.body, "Decode") == "",
				fmt.Sprintf("%s: Decode is %q and should be absent", name,
					entry(xo.body, "Decode")))
		}

		// One input, one file.
		ok(bytes.Equal(file, page(img, jpeg.JgInverted(img), true)),
			fmt.Sprintf("%s: two pages differ", name))
	}

	// ------------------------------------------- what it will not write
	{
		body := cellsOf([]byte{1, 2, 3})
		out, xref := port.NewCells(), port.NewCells()
		pdfwrite.PwBegin(out, xref)
		before := port.CellsLen(out)
		for _, n := range []int32{0, 2, 5, -1, 256} {
			ok(pdfimage.PiJpeg(body, 4, 4, n, 0, -1, out, xref) == -1,
				fmt.Sprintf("%d components was written anyway", n))
		}
		ok(port.CellsLen(out) == before,
			"a refused image wrote bytes into the file")
		ok(pdfimage.PiSpace(3) >= 0 && pdfimage.PiSpace(2) == -1,
			"pi-space disagrees with itself")

		// §8.6.5.5's /N `shall be 1, 3 or 4`, which is a list and not a
		// range: a two-component profile is a profile PDF has no image
		// colour space for. `pi-icc` is public and this is the only way
		// to ask it, because no profile nome can read answers two.
		for _, n := range []int32{-1, 0, 2, 5, 100} {
			before := port.CellsLen(out)
			ok(pdfimage.PiIcc(body, n, 0, out, xref) == -1,
				fmt.Sprintf("a profile of %d components was embedded", n))
			ok(port.CellsLen(out) == before,
				fmt.Sprintf("a refused profile of %d components wrote"+
					" bytes", n))
		}
		for _, n := range []int32{1, 3, 4} {
			ok(pdfimage.PiIcc(body, n, 0, out, xref) >= 0,
				fmt.Sprintf("a profile of %d components was refused", n))
		}
	}

	// ---------------------------------------------------- and rendered
	//
	// Ghostscript draws the page; ImageMagick decodes the JPEG; the two
	// are compared. A pass-through that is really a pass-through is
	// EXACT -- not close -- because both programs are running the same
	// decoder over the same bytes.
	gs, _ := exec.LookPath("gs")
	magick, _ := exec.LookPath("magick")
	rendered := 0
	if gs == "" || magick == "" {
		fmt.Println("  SKIP gs or magick is not on PATH, so nothing was" +
			" rendered")
	} else {
		work, err := os.MkdirTemp("", "nome-pdfimage")
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(work)
		device := map[int32]string{1: "pnggray", 3: "png16m",
			4: "tiff32nc"}
		suffix := map[int32]string{1: "png", 3: "png", 4: "tif"}
		for _, name := range names {
			img, _ := os.ReadFile(filepath.Join(dir, name))
			comps := jpeg.JgComponents(img)
			pdf := filepath.Join(work, name+".pdf")
			os.WriteFile(pdf, page(img, jpeg.JgInverted(img), true), 0644)
			drawn := filepath.Join(work, name+".drawn."+suffix[comps])
			cmd := exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
				"-sDEVICE="+device[comps], "-r72",
				"-sOutputFile="+drawn, pdf)
			if err := cmd.Run(); err != nil {
				note(fmt.Sprintf("%s: gs will not render it: %v", name,
					err))
				continue
			}
			pass++
			want := filepath.Join(work, name+".want."+suffix[comps])
			args := []string{filepath.Join(dir, name), "-depth", "8"}
			if comps == 3 {
				args = append(args, "-colorspace", "sRGB")
			}
			if err := exec.Command(magick,
				append(args, want)...).Run(); err != nil {
				note(fmt.Sprintf("%s: magick will not decode it: %v", name,
					err))
				continue
			}
			pass++
			cmp := exec.Command(magick, "compare", "-metric", "RMSE",
				drawn, want, "null:")
			var sb bytes.Buffer
			cmp.Stderr = &sb
			cmp.Run()
			rendered++
			// A PROFILED PICTURE IS NOT EXPECTED TO MATCH, which is
			// the whole point of one: Ghostscript colour-manages
			// through it and ImageMagick's decode does not, so the two
			// legitimately differ. What can be said exactly is said
			// twice instead -- the same page written WITHOUT the
			// profile matches, and the profiled one does not -- which
			// is the shape the PNG half of this gate already uses.
			pr := app2Profile(img)
			managed := len(pr) > 0 && componentsOf(pr) == int(comps)
			if !managed {
				ok(strings.HasPrefix(sb.String(), "0 (0"),
					fmt.Sprintf("%s: the page differs from the picture:"+
						" %s", name, sb.String()))
				continue
			}
			bare := filepath.Join(work, name+".bare.pdf")
			os.WriteFile(bare, page(img, jpeg.JgInverted(img), false),
				0644)
			barePng := filepath.Join(work, name+".bare."+suffix[comps])
			if err := exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
				"-sDEVICE="+device[comps], "-r72",
				"-sOutputFile="+barePng, bare).Run(); err != nil {
				note(fmt.Sprintf("%s: gs will not render it without the"+
					" profile: %v", name, err))
				continue
			}
			pass++
			var same bytes.Buffer
			c2 := exec.Command(magick, "compare", "-metric", "RMSE",
				barePng, want, "null:")
			c2.Stderr = &same
			c2.Run()
			ok(strings.HasPrefix(same.String(), "0 (0"),
				fmt.Sprintf("%s without its profile still differs: %s",
					name, same.String()))
			ok(!strings.HasPrefix(sb.String(), "0 (0"),
				fmt.Sprintf("%s renders the same with and without a"+
					" profile, so the profile is doing nothing", name))
		}

		// AND THE NEGATIVE. The same CMYK file written without the
		// Decode array does NOT match, which is what says the array is
		// doing something rather than being decoration.
		img, err := os.ReadFile(filepath.Join(dir, "cmyk.jpg"))
		if err == nil {
			pdf := filepath.Join(work, "plain.pdf")
			os.WriteFile(pdf, page(img, 0, true), 0644)
			drawn := filepath.Join(work, "plain.tif")
			exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
				"-sDEVICE=tiff32nc", "-r72", "-sOutputFile="+drawn,
				pdf).Run()
			want := filepath.Join(work, "cmyk.jpg.want.tif")
			cmp := exec.Command(magick, "compare", "-metric", "RMSE",
				drawn, want, "null:")
			var sb bytes.Buffer
			cmp.Stderr = &sb
			cmp.Run()
			ok(!strings.HasPrefix(sb.String(), "0 (0"),
				"a CMYK image without /Decode came out right anyway")
		}
	}

	// ------------------------------------------- and the other format
	//
	// A PNG, by whichever of the three routes it needs. The comparison
	// is the same one the JPEGs get -- Ghostscript draws nome's page,
	// ImageMagick decodes the original -- and for a picture with an
	// alpha channel both are flattened onto white first, because a PDF
	// page has a colour behind it and a PNG does not.
	if gs != "" && magick != "" {
		work, err := os.MkdirTemp("", "nome-pdfpng")
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(work)
		dir := filepath.Join(repo, "test", "pngread")
		ents, err := os.ReadDir(dir)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		routes := map[string]int{}
		for _, e := range ents {
			name := e.Name()
			if !strings.HasSuffix(name, ".png") {
				continue
			}
			img, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			// §7.4.4.4's predictor describes ONE picture of a stated
			// width, so an interlaced file cannot offer itself for
			// pass-through whatever its colour type. That branch of
			// `pr-passable` is asserted HERE and not in `bb pngread`,
			// because the reader has no opinion about PDF and said so.
			if pngread.PrInterlace(img) == 1 {
				ok(pngread.PrPassable(img) == 0,
					fmt.Sprintf("%s is interlaced and offered itself for"+
						" pass-through", name))
			}
			file, route := pngPage(img, true)
			if file == nil {
				note(fmt.Sprintf("%s: %s", name, route))
				continue
			}
			pass++
			routes[route]++
			pdf := filepath.Join(work, name+".pdf")
			os.WriteFile(pdf, file, 0644)
			drawn := filepath.Join(work, name+".drawn.png")
			if err := exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
				"-sDEVICE=png16m", "-r72", "-sOutputFile="+drawn,
				pdf).Run(); err != nil {
				note(fmt.Sprintf("%s: gs will not render it: %v", name,
					err))
				continue
			}
			pass++
			want := filepath.Join(work, name+".want.png")
			if err := exec.Command(magick, filepath.Join(dir, name),
				"-background", "white", "-alpha", "remove", "-alpha",
				"off", "-depth", "8", "-colorspace", "sRGB",
				want).Run(); err != nil {
				note(fmt.Sprintf("%s: magick will not decode it: %v",
					name, err))
				continue
			}
			pass++
			cmp := exec.Command(magick, "compare", "-metric", "RMSE",
				drawn, want, "null:")
			var sb bytes.Buffer
			cmp.Stderr = &sb
			cmp.Run()
			// EXACT, EXCEPT WHERE THE ALPHA IS SIXTEEN BITS. Flattening
			// a picture onto white is arithmetic the renderer does, and
			// Ghostscript's sixteen-bit mask compositing is not
			// ImageMagick's to within a third of an eight-bit level.
			// What the two agree on exactly is every opaque picture and
			// every eight-bit mask; what settles the rest is the stream
			// comparison below, which no renderer is involved in.
			sixteen := pngread.PrAlphaDepth(img) == 16 &&
				pngread.PrHasAlpha(img) == 1
			if sixteen {
				var got float64
				fmt.Sscanf(sb.String(), "%g", &got)
				ok(got < 256,
					fmt.Sprintf("%s (%s): the page differs by %s", name,
						route, sb.String()))
			} else if profileFits(img) {
				// A PROFILE CHANGES WHAT THE NUMBERS MEAN, which is
				// the whole point of one: Ghostscript colour-manages
				// through it and ImageMagick's raw decode does not, so
				// the two legitimately differ. What can be said
				// exactly is said twice instead -- the same page
				// written WITHOUT the profile matches, and the
				// profiled one does not, which together say the
				// profile arrived and is doing something.
				bare, _ := pngPage(img, false)
				plainPdf := filepath.Join(work, name+".plain.pdf")
				os.WriteFile(plainPdf, bare, 0644)
				barePng := filepath.Join(work, name+".bare.png")
				if err := exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
					"-sDEVICE=png16m", "-r72", "-sOutputFile="+barePng,
					plainPdf).Run(); err != nil {
					note(fmt.Sprintf("%s: gs will not render it without"+
						" the profile: %v", name, err))
				} else {
					pass++
					var same bytes.Buffer
					c2 := exec.Command(magick, "compare", "-metric",
						"RMSE", barePng, want, "null:")
					c2.Stderr = &same
					c2.Run()
					ok(strings.HasPrefix(same.String(), "0 (0"),
						fmt.Sprintf("%s without its profile still"+
							" differs: %s", name, same.String()))
					ok(!strings.HasPrefix(sb.String(), "0 (0"),
						fmt.Sprintf("%s renders the same with and"+
							" without a profile, so the profile is"+
							" doing nothing", name))
				}
			} else {
				ok(strings.HasPrefix(sb.String(), "0 (0"),
					fmt.Sprintf("%s (%s): the page differs from the"+
						" picture: %s", name, route, sb.String()))
			}

			// AND THE DICTIONARY SAYS WHICH ROUTE IT TOOK. Two streams
			// can decode to the same samples and be different files:
			// §7.4.4.4's parameters belong to a stream that HAS a
			// predictor and to no other, and the value is 15 -- the
			// one that means `the filter type is in the row`, which is
			// the only thing a PNG's own data can be read as.
			objs, err := objects(file)
			if err != nil {
				note(fmt.Sprintf("%s: %v", name, err))
				continue
			}
			pass++
			// The picture is the image object written LAST: its mask,
			// if it has one, had to exist before it could be named.
			var xo object
			for _, o := range objs {
				if entry(o.body, "Subtype") == "/Image" && o.num > xo.num {
					xo = o
				}
			}
			parms := entry(xo.body, "DecodeParms")
			if strings.HasPrefix(route, "through") {
				ok(strings.Contains(parms, "/Predictor 15"),
					fmt.Sprintf("%s passed through with parms %q", name,
						parms))
				ok(strings.Contains(parms, fmt.Sprintf("/Columns %d",
					pngread.PrWidth(img))),
					fmt.Sprintf("%s says %q", name, parms))
			} else {
				ok(parms == "",
					fmt.Sprintf("%s was re-encoded and still says %q",
						name, parms))
			}
			ok(entry(xo.body, "Filter") == "/FlateDecode",
				fmt.Sprintf("%s: Filter is %q", name,
					entry(xo.body, "Filter")))
			ok((entry(xo.body, "SMask") != "") ==
				(pngread.PrHasAlpha(img) == 1),
				fmt.Sprintf("%s: SMask is %q and alpha is %d", name,
					entry(xo.body, "SMask"), pngread.PrHasAlpha(img)))

			// §8.6.5.5: a picture that brought a profile names it as
			// its colour space, and the stream holds the profile. AN
			// INDEXED IMAGE NAMES IT ONE LEVEL IN -- its samples are
			// indices, which no profile describes, and what the
			// palette's entries are in is §8.6.6.3's base space.
			space := entry(xo.body, "ColorSpace")
			own := pngProfile(img)

			// §8.6.6.3's own three numbers, whatever the base is:
			// `hival` is the LARGEST INDEX and not the count, and the
			// lookup is `PLTE` end to end. Read out of the file here,
			// so the space is compared against the chunk rather than
			// against whatever nome put in it.
			if pngread.PrColour(img) == 3 {
				at := chunkAt(img, "PLTE")
				n := int(binary.BigEndian.Uint32(img[at:]))
				plte := img[at+8 : at+8+n]
				var hex strings.Builder
				for _, v := range plte {
					fmt.Fprintf(&hex, "%02X", v)
				}
				f := strings.Fields(space)
				ok(len(f) >= 2 && f[len(f)-3] == fmt.Sprint(n/3-1),
					fmt.Sprintf("%s: %d entries came out as hival %q",
						name, n/3, space))
				ok(strings.Contains(space, "<"+hex.String()+">"),
					fmt.Sprintf("%s: the lookup table is not the PLTE:"+
						" %q", name, space))
			}
			if profileFits(img) {
				ref := ""
				if pngread.PrColour(img) == 3 {
					ok(strings.HasPrefix(space, "[ /Indexed [ /ICCBased"),
						fmt.Sprintf("%s: a profiled palette is in %q",
							name, space))
					if at := strings.Index(space, "/ICCBased "); at >= 0 {
						if end := strings.Index(space[at:], " ]"); end >= 0 {
							ref = space[at+len("/ICCBased ") : at+end]
						}
					}
				} else {
					ok(strings.HasPrefix(space, "[ /ICCBased"),
						fmt.Sprintf("%s: a profiled image is in %q", name,
							space))
					ref = strings.TrimSuffix(strings.TrimPrefix(space,
						"[ /ICCBased "), " ]")
				}
				prof := objs[refOf(ref)]
				flat, err := inflate(prof.data)
				if err != nil {
					note(fmt.Sprintf("%s: the profile is not zlib: %v",
						name, err))
				} else {
					pass++
					ok(bytes.Equal(flat, own),
						fmt.Sprintf("%s: the embedded profile is %d bytes"+
							" and the file's is %d", name, len(flat),
							len(own)))
					ok(entry(prof.body, "N") == fmt.Sprint(componentsOf(own)),
						fmt.Sprintf("%s: /N is %q and the profile has %d"+
							" components", name, entry(prof.body, "N"),
							componentsOf(own)))
				}
			} else {
				// NOT ANYWHERE IN IT, base included. A profile whose
				// component count is not the picture's is a profile
				// that describes something else the file carries --
				// `icc-palette-gray.png` has a one-component profile
				// on a palette whose entries are three -- and putting
				// it in as the base would be a colour space that
				// contradicts its own lookup table.
				ok(!strings.Contains(space, "ICCBased"),
					fmt.Sprintf("%s: an unprofiled image is in %q", name,
						space))
			}

			// AND THE BYTES THEMSELVES, which is the claim a renderer
			// cannot quite make. A picture that passed through has the
			// file's own IDAT in it, byte for byte. One that was taken
			// apart has its samples inflated and compared against
			// ImageMagick's reading of the same file -- the colour
			// channels of it, and then the alpha.
			if strings.HasPrefix(route, "through") {
				idat := port.NewCells()
				pngread.PrIdat(img, idat)
				ok(bytes.Equal(xo.data, bytesOf(idat)),
					fmt.Sprintf("%s: the stream is %d bytes and the IDAT"+
						" is %d", name, len(xo.data),
						port.CellsLen(idat)))
			} else if pngread.PrDepth(img) >= 8 {
				flat, err := inflate(xo.data)
				if err != nil {
					note(fmt.Sprintf("%s: the stream is not zlib: %v",
						name, err))
					continue
				}
				pass++
				ok(bytes.Equal(flat, planeOf(magick, filepath.Join(dir,
					name), img, false)),
					fmt.Sprintf("%s: the colour samples are not the"+
						" picture's", name))
			}
			// BELOW EIGHT BITS THE SAMPLES ARE PACKED and ImageMagick's
			// dump is one byte each, so there is nothing to compare
			// byte for byte -- and for a palette image its dump is the
			// COLOUR where the stream holds an index, which is not a
			// mapping that inverts. Those are the pictures the render
			// above compares, exactly, which is the same claim reached
			// the other way round.
			if pngread.PrHasAlpha(img) == 1 {
				mask := objs[refOf(entry(xo.body, "SMask"))]
				flat, err := inflate(mask.data)
				if err != nil {
					note(fmt.Sprintf("%s: the mask is not zlib: %v", name,
						err))
					continue
				}
				pass++
				ok(bytes.Equal(flat, planeOf(magick, filepath.Join(dir,
					name), img, true)),
					fmt.Sprintf("%s: the mask is not the picture's alpha",
						name))
			}
		}
		// EVERY ROUTE IS TAKEN, AND EACH CAUSE IS REACHED ALONE. A
		// corpus that only ever went one way would leave the others
		// saying whatever they liked -- and one that only ever met the
		// two causes together would not show that either of them is
		// enough on its own.
		ok(routes["through"] > 0 && routes["through+mask"] > 0 &&
			routes["unweave+mask"] > 0 && routes["deinterlace"] > 0 &&
			routes["deinterlace+unweave+mask"] > 0,
			fmt.Sprintf("the routes taken were %v", routes))
		fmt.Printf("  %d PNGs: %v\n", len(routes), routes)
	}

	// ------------------------------------------------- and a third format
	//
	// §2.3's `everything else is decoded and re-encoded`, for the first
	// format that is neither a JPEG nor a PNG. A GIF is INDEXED, so the
	// palette path D659 built takes it unchanged -- and the claim is the
	// one the PNGs get: Ghostscript draws nome's page, ImageMagick decodes
	// the original, and the difference is exactly zero.
	//
	// THERE IS NO SECOND CLAIM TO MAKE HERE. Whether the indices are right
	// is `bb gif`'s question and it asks Go's image/gif index for index;
	// whether an indexed XObject is right is `bb pdfimage`'s and the PNGs
	// ask it. What is new is only that the two compose, which is what a
	// rendered page says.
	if gs != "" && magick != "" {
		work, err := os.MkdirTemp("", "nome-pdfgif")
		if err == nil {
			defer os.RemoveAll(work)
			dir := filepath.Join(repo, "test", "gif")
			ents, err := os.ReadDir(dir)
			if err != nil {
				fmt.Printf("  FAIL %v\n", err)
				os.Exit(1)
			}
			drawn := 0
			for _, e := range ents {
				name := e.Name()
				if !strings.HasSuffix(name, ".gif") {
					continue
				}
				img, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					continue
				}
				file, made := gifPage(img)
				if !made {
					note(fmt.Sprintf("%s was not embedded", name))
					continue
				}
				pass++
				pdf := filepath.Join(work, name+".pdf")
				os.WriteFile(pdf, file, 0644)
				got := filepath.Join(work, name+".drawn.png")
				if err := exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
					"-sDEVICE=png16m", "-r72", "-sOutputFile="+got,
					pdf).Run(); err != nil {
					note(fmt.Sprintf("%s: gs will not render it: %v", name,
						err))
					continue
				}
				pass++
				want := filepath.Join(work, name+".want.png")
				if err := exec.Command(magick,
					filepath.Join(dir, name), "-background", "white",
					"-alpha", "remove", "-alpha", "off", "-depth", "8",
					"-colorspace", "sRGB", want).Run(); err != nil {
					note(fmt.Sprintf("%s: magick will not decode it: %v",
						name, err))
					continue
				}
				pass++
				cmp := exec.Command(magick, "compare", "-metric", "RMSE",
					got, want, "null:")
				var sb bytes.Buffer
				cmp.Stderr = &sb
				cmp.Run()
				drawn++
				ok(strings.HasPrefix(sb.String(), "0 (0"),
					fmt.Sprintf("%s: the page differs from the picture: %s",
						name, sb.String()))
			}
			ok(drawn > 10,
				fmt.Sprintf("only %d GIFs were drawn", drawn))
			fmt.Printf("  %d GIFs drawn\n", drawn)
		}
	}

	// The four-byte header nothing else reads: a page that says nothing
	// about the image still has to be a PDF.
	{
		img, _ := os.ReadFile(filepath.Join(dir, "gray.jpg"))
		file := page(img, 0, true)
		ok(bytes.HasPrefix(file, []byte("%PDF-1.7")),
			"the file does not begin with a header")
		ok(bytes.Contains(file, []byte("startxref")),
			"the file has no cross-reference pointer")
		ok(binary.BigEndian.Uint16(img[:2]) == 0xFFD8,
			"the source is not a JPEG to begin with")
	}

	fmt.Printf("  %d images, %d of them rendered\n", len(names), rendered)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pdfimage: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
