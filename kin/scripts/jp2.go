// Is the JPEG 2000 nome passes through the picture in the file?
//
// ISO 32000-1 §7.4.9 and ISO/IEC 15444-1 Annex I. A JPEG 2000 goes into a
// PDF WITHOUT BEING DECODED, so there are two claims and neither of them is
// about a pixel:
//
//   - The PACKAGING says what the picture is, and a box walker in this file
//     reads it again -- the signature box, the `jp2h` superbox, `ihdr`'s
//     height-before-width, and `cdef`'s channel types. It shares no code
//     with nome and ImageMagick is asked the same three numbers.
//   - And the DICTIONARY nome writes is shorter than every other image's on
//     purpose: no ColorSpace, no BitsPerComponent, and `SMaskInData` exactly
//     when the picture has an opacity channel.
//
// The stream is the file, byte for byte, which is what a pass-through means.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"nome/jp2"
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

// ------------------------------------------------------- a second reader
//
// Annex I's boxes: a length that COUNTS THE HEADER, a four-byte type, and
// the content. Written here without looking at nome's, because the whole
// claim is that two readers agree.

type box struct {
	typ  string
	body int
	end  int
}

func boxes(d []byte, from, to int) []box {
	var out []box
	for p := from; p+8 <= to; {
		n := int(binary.BigEndian.Uint32(d[p:]))
		typ := string(d[p+4 : p+8])
		body, end := p+8, 0
		switch {
		case n == 0:
			end = to
		case n == 1:
			body = p + 16
			if p+16 > to {
				return out
			}
			end = p + int(binary.BigEndian.Uint64(d[p+8:]))
		default:
			end = p + n
		}
		if end <= p || end > to {
			return out
		}
		out = append(out, box{typ, body, end})
		p = end
	}
	return out
}

func sub(d []byte, top []box, outer, inner string) *box {
	for _, b := range top {
		if b.typ != outer {
			continue
		}
		for _, c := range boxes(d, b.body, b.end) {
			if c.typ == inner {
				got := c
				return &got
			}
		}
	}
	return nil
}

// The PDF reader from the other image gates, in the two lines this one
// needs: an object's dictionary and its stream.
var objStart = regexp.MustCompile(`(?m)^(\d+) 0 obj\n`)

func objectOf(file []byte, num int) (string, []byte) {
	locs := objStart.FindAllSubmatchIndex(file, -1)
	for i, loc := range locs {
		n, _ := strconv.Atoi(string(file[loc[2]:loc[3]]))
		if n != num {
			continue
		}
		end := len(file)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		chunk := file[loc[1]:end]
		body := chunk
		var data []byte
		if at := bytes.Index(chunk, []byte("stream\n")); at >= 0 {
			body = chunk[:at]
			rest := chunk[at+len("stream\n"):]
			if to := bytes.Index(rest, []byte("\nendstream")); to >= 0 {
				data = rest[:to]
			}
		}
		return string(body), data
	}
	return "", nil
}

func entry(body, key string) string {
	at := strings.Index(body, "/"+key+" ")
	if at < 0 {
		return ""
	}
	f := strings.Fields(body[at+len(key)+2:])
	if len(f) == 0 {
		return ""
	}
	return f[0]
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
	gs, _ := exec.LookPath("gs")
	dir := filepath.Join(repo, "test", "jp2")
	ents, err := os.ReadDir(dir)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	work, err := os.MkdirTemp("", "nome-jp2")
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(work)

	drawn, opaque, masked := 0, 0, 0
	for _, e := range ents {
		name := e.Name()
		if !strings.HasSuffix(name, ".jp2") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		ok(jp2.JxStatus(src) == jp2.JxOk(),
			fmt.Sprintf("%s was refused (%d)", name, jp2.JxStatus(src)))

		// ------------------------------------- the packaging, twice
		top := boxes(src, 0, len(src))
		ihdr := sub(src, top, "jp2h", "ihdr")
		if ihdr == nil {
			note(fmt.Sprintf("%s: this reader found no ihdr", name))
			continue
		}
		pass++
		h := int(binary.BigEndian.Uint32(src[ihdr.body:]))
		w := int(binary.BigEndian.Uint32(src[ihdr.body+4:]))
		nc := int(binary.BigEndian.Uint16(src[ihdr.body+8:]))
		bpc := int(src[ihdr.body+10])
		ok(int(jp2.JxWidth(src)) == w && int(jp2.JxHeight(src)) == h,
			fmt.Sprintf("%s: nome says %dx%d and the ihdr says %dx%d", name,
				jp2.JxWidth(src), jp2.JxHeight(src), w, h))
		ok(int(jp2.JxChannels(src)) == nc,
			fmt.Sprintf("%s: nome counts %d channels and the ihdr says %d",
				name, jp2.JxChannels(src), nc))
		// `BPC` HOLDS THE DEPTH MINUS ONE, which is the field a reader
		// is most likely to hand back unchanged.
		ok(int(jp2.JxDepth(src)) == (bpc&127)+1,
			fmt.Sprintf("%s: nome says %d bits and BPC says %d", name,
				jp2.JxDepth(src), (bpc&127)+1))
		ok(int(jp2.JxSigned(src)) == bpc>>7,
			fmt.Sprintf("%s: nome says signed is %d and BPC says %d", name,
				jp2.JxSigned(src), bpc>>7))
		// AND THE OPACITY CHANNEL, from `cdef`'s channel TYPES -- which
		// is the one number the dictionary depends on.
		cdef := sub(src, top, "jp2h", "cdef")
		want := int32(0)
		if cdef != nil {
			n := int(binary.BigEndian.Uint16(src[cdef.body:]))
			for k := 0; k < n; k++ {
				typ := binary.BigEndian.Uint16(src[cdef.body+2+k*6+2:])
				if typ == 1 || typ == 2 {
					want = 1
				}
			}
		}
		ok(jp2.JxOpacity(src) == want,
			fmt.Sprintf("%s: nome says opacity is %d and cdef says %d",
				name, jp2.JxOpacity(src), want))
		if want == 1 {
			masked++
		} else {
			opaque++
		}

		// And ImageMagick, which knows nothing about boxes.
		if magick != "" {
			out, err := exec.Command(magick, "identify", "-format",
				"%wx%h %[channels]", filepath.Join(dir, name)).Output()
			if err == nil {
				pass++
				got := string(out)
				ok(strings.HasPrefix(got, fmt.Sprintf("%dx%d ", w, h)),
					fmt.Sprintf("%s: magick says %q and the ihdr says"+
						" %dx%d", name, got, w, h))
			}
		}

		// ------------------------------------------- the dictionary
		out, xref := port.NewCells(), port.NewCells()
		pdfwrite.PwBegin(out, xref)
		body := cellsOf(src)
		xo := pdfimage.PiJpx(body, jp2.JxWidth(src), jp2.JxHeight(src),
			jp2.JxOpacity(src), out, xref)
		if xo < 0 {
			note(fmt.Sprintf("%s: no XObject", name))
			continue
		}
		pass++
		dict, data := objectOf(bytesOf(out), int(xo))
		ok(entry(dict, "Filter") == "/JPXDecode",
			fmt.Sprintf("%s: the filter is %q", name,
				entry(dict, "Filter")))
		ok(entry(dict, "Width") == fmt.Sprint(w) &&
			entry(dict, "Height") == fmt.Sprint(h),
			fmt.Sprintf("%s: the XObject is %sx%s", name,
				entry(dict, "Width"), entry(dict, "Height")))
		// §7.4.9's two ABSENCES, which are the whole point of this
		// dictionary: a ColorSpace would override the file's own and a
		// BitsPerComponent would repeat what the packaging already
		// said.
		ok(entry(dict, "ColorSpace") == "",
			fmt.Sprintf("%s: a JPX image names the colour space %q", name,
				entry(dict, "ColorSpace")))
		ok(entry(dict, "BitsPerComponent") == "",
			fmt.Sprintf("%s: a JPX image says BitsPerComponent %q", name,
				entry(dict, "BitsPerComponent")))
		if want == 1 {
			ok(entry(dict, "SMaskInData") == "1",
				fmt.Sprintf("%s has an opacity channel and SMaskInData"+
					" %q", name, entry(dict, "SMaskInData")))
		} else {
			ok(entry(dict, "SMaskInData") == "",
				fmt.Sprintf("%s has no opacity channel and SMaskInData"+
					" %q", name, entry(dict, "SMaskInData")))
		}
		// THE STREAM IS THE FILE, byte for byte, which is what a
		// pass-through means and the only claim here a renderer cannot
		// make.
		ok(bytes.Equal(data, src),
			fmt.Sprintf("%s: the stream is %d bytes and the file is %d",
				name, len(data), len(src)))

		// ------------------------------------------- and a renderer
		//
		// A whole page, drawn by Ghostscript against ImageMagick's
		// decode of the same file. For a THREE-CHANNEL picture the two
		// agree exactly -- ImageMagick's JP2 encoding here is lossless
		// and both decoders reconstruct the samples -- so the
		// comparison is RMSE zero and nothing is allowed for.
		//
		// A ONE-CHANNEL PICTURE IS A DIFFERENT CLAIM, and §7.4.9 says
		// whose it is: conforming readers `shall also be responsible
		// for dealing with the interaction between the colour spaces
		// and the bit depth of samples`. Ghostscript reads a
		// greyscale JP2's samples through one transfer and ImageMagick
		// through another -- 66 against 51 for the same pixel -- and
		// neither is nome's to settle.
		//
		// SO WHAT IS ASSERTED THERE IS THAT IT IS THE SAME PICTURE
		// THROUGH A TRANSFER: every grey ImageMagick reads maps to ONE
		// grey Ghostscript drew, and the map does not go down. A
		// pass-through of the wrong bytes is not a monotone function
		// of the right ones, and a bound would have admitted it.
		if gs == "" || magick == "" {
			continue
		}
		file := onePage(src, jp2.JxWidth(src), jp2.JxHeight(src),
			jp2.JxOpacity(src))
		pdf := filepath.Join(work, name+".pdf")
		os.WriteFile(pdf, file, 0644)
		grey := jp2.JxChannels(src) == 1
		device, suffix := "png16m", ".drawn.png"
		if grey {
			device = "pnggray"
		}
		got := filepath.Join(work, name+suffix)
		if err := exec.Command(gs, "-q", "-dNOPAUSE", "-dBATCH",
			"-sDEVICE="+device, "-r72", "-sOutputFile="+got, pdf).Run();
			err != nil {
			note(fmt.Sprintf("%s: gs will not render it: %v", name, err))
			continue
		}
		pass++
		drawn++
		if grey {
			from, e1 := exec.Command(magick, filepath.Join(dir, name),
				"-depth", "8", "gray:-").Output()
			to, e2 := exec.Command(magick, got, "-depth", "8",
				"gray:-").Output()
			if e1 != nil || e2 != nil || len(from) != len(to) {
				note(fmt.Sprintf("%s: %d greys against %d (%v %v)", name,
					len(from), len(to), e1, e2))
				continue
			}
			pass++
			seen := map[byte]byte{}
			ambiguous := 0
			for i := range from {
				if v, there := seen[from[i]]; there && v != to[i] {
					ambiguous++
					continue
				}
				seen[from[i]] = to[i]
			}
			ok(ambiguous == 0,
				fmt.Sprintf("%s: %d greys came out two different ways",
					name, ambiguous))
			var keys []int
			for k := range seen {
				keys = append(keys, int(k))
			}
			sort.Ints(keys)
			down := 0
			for i := 1; i < len(keys); i++ {
				if seen[byte(keys[i])] < seen[byte(keys[i-1])] {
					down++
				}
			}
			ok(down == 0,
				fmt.Sprintf("%s: the transfer goes down at %d of %d greys",
					name, down, len(keys)))
			ok(len(keys) > 2,
				fmt.Sprintf("%s: only %d distinct greys, so the map says"+
					" little", name, len(keys)))
			continue
		}
		wantPng := filepath.Join(work, name+".want.png")
		if err := exec.Command(magick, filepath.Join(dir, name),
			"-background", "white", "-alpha", "remove", "-alpha", "off",
			"-depth", "8", "-colorspace", "sRGB", wantPng).Run(); err !=
			nil {
			note(fmt.Sprintf("%s: magick will not decode it: %v", name,
				err))
			continue
		}
		pass++
		cmp := exec.Command(magick, "compare", "-metric", "RMSE", got,
			wantPng, "null:")
		var sb bytes.Buffer
		cmp.Stderr = &sb
		cmp.Run()
		ok(strings.HasPrefix(sb.String(), "0 (0"),
			fmt.Sprintf("%s: the page differs from the picture by %s",
				name, sb.String()))
	}

	ok(drawn > 3, fmt.Sprintf("only %d pages were drawn", drawn))
	ok(opaque > 0 && masked > 0,
		fmt.Sprintf("%d pictures had an opacity channel and %d had none",
			masked, opaque))

	// ------------------------------------------------- and the refusals
	//
	// A raw codestream is the one §7.4.9 rules out by name, and it is not
	// a corrupt file: the status says which kind of no.
	{
		bare, err := os.ReadFile(filepath.Join(dir, "bare.j2k"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		ok(jp2.JxRawCodestream(bare) == 1,
			"a raw codestream was not recognised as one")
		ok(jp2.JxStatus(bare) == jp2.JxCodestream(),
			fmt.Sprintf("a raw codestream answered %d", jp2.JxStatus(bare)))
		ok(jp2.JxSignedHeader(bare) == 0,
			"a raw codestream has a signature box")
		ok(jp2.JxWidth(bare) == 0 && jp2.JxHeight(bare) == 0,
			"a raw codestream answered a size")

		png, err := os.ReadFile(filepath.Join(repo, "test", "pngread",
			"rgb8.png"))
		if err == nil {
			ok(jp2.JxStatus(png) == jp2.JxNotJp2(),
				fmt.Sprintf("a PNG answered %d", jp2.JxStatus(png)))
		}
		// AND A SIGNATURE WITH NOTHING BEHIND IT, which is the shape
		// between the two: the file says it is a JP2 and then stops.
		head := []byte{0, 0, 0, 12, 'j', 'P', ' ', ' ', 0x0D, 0x0A, 0x87,
			0x0A}
		ok(jp2.JxSignedHeader(head) == 1,
			"the signature box alone was not recognised")
		ok(jp2.JxStatus(head) == jp2.JxUnsupported(),
			fmt.Sprintf("a JP2 with no header box answered %d",
				jp2.JxStatus(head)))
	}

	total := pass + fail
	fmt.Printf("  %d pages drawn\n", drawn)
	fmt.Printf("  jp2: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}

// A one-page PDF with the picture drawn at its own size.
func onePage(img []byte, w, h, opacity int32) []byte {
	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	xo := pdfimage.PiJpx(cellsOf(img), w, h, opacity, out, xref)
	content := port.NewCells()
	raw := fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q\n", w, h)
	for _, v := range []byte(raw) {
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
	return bytesOf(out)
}

func rawStr(out *port.Cells, s string) {
	for _, v := range []byte(s) {
		port.CellsPush(out, int32(v))
	}
}
