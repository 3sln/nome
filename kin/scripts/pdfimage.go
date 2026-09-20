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
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/jpeg"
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
		if end := strings.Index(rest, "]"); end >= 0 {
			return rest[:end+1]
		}
	}
	f := strings.Fields(rest)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// A whole one-page PDF with the image drawn at its own size, which is what
// something else can be asked to render.
func page(img []byte, invert int32) []byte {
	body := cellsOf(img)
	w, h := jpeg.JgWidth(img), jpeg.JgHeight(img)
	out, xref := port.NewCells(), port.NewCells()
	pdfwrite.PwBegin(out, xref)
	xo := pdfimage.PiJpeg(body, w, h, jpeg.JgComponents(img), invert, out,
		xref)
	content := port.NewCells()
	raw(content, fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q\n", w, h))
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
		" [ 0 0 %d %d ] /Resources << /XObject << /Im1 %d 0 R >> >>"+
		" /Contents %d 0 R >>", pages, w, h, xo, cs))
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
		file := page(img, jpeg.JgInverted(img))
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
		ok(entry(xo.body, "ColorSpace") ==
			spaces[jpeg.JgComponents(img)],
			fmt.Sprintf("%s: %d components went into %q", name,
				jpeg.JgComponents(img), entry(xo.body, "ColorSpace")))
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
		ok(bytes.Equal(file, page(img, jpeg.JgInverted(img))),
			fmt.Sprintf("%s: two pages differ", name))
	}

	// ------------------------------------------- what it will not write
	{
		body := cellsOf([]byte{1, 2, 3})
		out, xref := port.NewCells(), port.NewCells()
		pdfwrite.PwBegin(out, xref)
		before := port.CellsLen(out)
		for _, n := range []int32{0, 2, 5, -1, 256} {
			ok(pdfimage.PiJpeg(body, 4, 4, n, 0, out, xref) == -1,
				fmt.Sprintf("%d components was written anyway", n))
		}
		ok(port.CellsLen(out) == before,
			"a refused image wrote bytes into the file")
		ok(pdfimage.PiSpace(3) >= 0 && pdfimage.PiSpace(2) == -1,
			"pi-space disagrees with itself")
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
			os.WriteFile(pdf, page(img, jpeg.JgInverted(img)), 0644)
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
			ok(strings.HasPrefix(sb.String(), "0 (0"),
				fmt.Sprintf("%s: the page differs from the picture: %s",
					name, sb.String()))
		}

		// AND THE NEGATIVE. The same CMYK file written without the
		// Decode array does NOT match, which is what says the array is
		// doing something rather than being decoration.
		img, err := os.ReadFile(filepath.Join(dir, "cmyk.jpg"))
		if err == nil {
			pdf := filepath.Join(work, "plain.pdf")
			os.WriteFile(pdf, page(img, 0), 0644)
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

	// The four-byte header nothing else reads: a page that says nothing
	// about the image still has to be a PDF.
	{
		img, _ := os.ReadFile(filepath.Join(dir, "gray.jpg"))
		file := page(img, 0)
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
