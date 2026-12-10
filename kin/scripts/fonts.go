package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"nome/bundledfonts"
	"nome/cmap"
	"nome/metrics"
	"nome/nome"
	"nome/resources"
	"os"
)

func need(ok bool, name string) {
	if !ok {
		panic("fonts: " + name)
	}
}

func main() {
	root := os.Args[1]
	var oracle struct {
		Rows []struct {
			File     string
			Advances []string
		}
	}
	raw, err := os.ReadFile(root + "/test/fonts/bundled/original-metrics.json")
	need(err == nil, "oracle")
	need(json.Unmarshal(raw, &oracle) == nil, "oracle JSON")
	registry := resources.New("")
	for id := int32(0); id < bundledfonts.BfCount(); id++ {
		// The manifest order is checked independently by font-catalog.
		files := []string{"Tinos-Regular.ttf", "Tinos-Bold.ttf", "Tinos-Italic.ttf", "Tinos-BoldItalic.ttf", "Arimo-Regular.ttf", "Arimo-Bold.ttf", "Arimo-Italic.ttf", "Arimo-BoldItalic.ttf", "Cousine-Regular.ttf", "Cousine-Bold.ttf", "Cousine-Italic.ttf", "Cousine-BoldItalic.ttf", "STIXTwoMath-Regular.ttf", "NotoSansSymbols2-Regular.ttf"}
		url := "nome-font:" + files[id]
		out := registry.Get(url)
		need(out.Kind == resources.Found && bundledfonts.BfId([]byte(url)) == id, "embedded identity "+url)
		need(bundledfonts.BfCheck(id, out.Bytes) == 1, "runtime integrity "+url)
		bad := append([]byte(nil), out.Bytes...)
		bad[len(bad)/2] ^= 1
		need(bundledfonts.BfCheck(id, bad) == 0, "CRC rejects equal-length corruption "+url)
		need(bundledfonts.BfCheck(id, out.Bytes[:len(out.Bytes)-1]) == 0, "length refuses "+url)
		if id < 12 {
			row := oracle.Rows[id]
			need(row.File == files[id], "metric oracle order")
			em := metrics.UnitsPerEm(out.Bytes)
			for cp := int32(32); cp < 127; cp++ {
				advance := metrics.Advance(out.Bytes, cmap.GlyphFor(out.Bytes, cp))
				ratio := big.NewRat(int64(advance), int64(em)).RatString()
				need(ratio == row.Advances[cp-32], fmt.Sprintf("original metric %s U+%04X", row.File, cp))
			}
		}
	}
	need(registry.Calls == 0, "bundled bytes use no external fetches")
	need(registry.Get("nome-font:../Tinos-Regular.ttf").Kind == resources.Absent, "unknown URL")
	medium := nome.Medium{Inline: 38400, FirstRoom: 51200, NextRoom: 51200}
	render := func(family string) []byte {
		c := nome.NewConfig()
		c.Setting("font-sources", "bundled")
		return mustNome(mustNome(nome.New(c)).Render(`<html lang="en"><title>Aliases</title><style>p{font:16px `+family+`;line-height:24px}</style><p>AV To fi 0123456789 <b>Bold</b> <i>Italic <b>Both</b></i></p></html>`, medium))
	}
	for _, pair := range [][2]string{{"serif", "Tinos"}, {"sans-serif", "Arimo"}, {"monospace", "Cousine"}, {"system-ui", "Arimo"}, {"ui-monospace", "Cousine"}, {"cursive", "Arimo"}, {"fantasy", "Arimo"}, {"math", "'STIX Two Math'"}, {"Arial", "Arimo"}, {"Helvetica", "Arimo"}, {"Times", "Tinos"}, {"'Times New Roman'", "Tinos"}, {"Courier", "Cousine"}, {"'Courier New'", "Cousine"}} {
		need(bytes.Equal(render(pair[0]), render(pair[1])), "generic/alias PDF "+pair[0])
	}
	// R1 (D1286): A DOCUMENT FETCHES THE BUNDLED FACES ITS FAMILY LISTS REACH,
	// and a fallback face only for a character the reached faces lack. D1195
	// fetched and checked all fourteen for every document, and no wall-clock
	// gate saw it (D1285); these are operation counts, so they do not drift
	// with load. Face nought is fetched too: it is every element's face when
	// nothing it names matches.
	size := func(files ...string) int64 {
		n := int64(0)
		for _, f := range files {
			st, err := os.Stat(root + "/host/go/resources/fonts/" + f)
			need(err == nil, "font size "+f)
			n += st.Size()
		}
		return n
	}
	// And the PDF is the one every face filled before layout makes (`FaceAt`
	// fills them), which is D1195's document.
	staged := func(body string) (pending, fetched, after int, charged int64) {
		source := `<html lang="en"><title>Faces</title>` + body + `</html>`
		e := mustNome(nome.New(nome.NewConfig()))
		d := mustNome(e.Expand(source))
		mustNome(d.Resolve(e))
		pending, fetched = d.PendingFaces(), d.FaceCount()-d.PendingFaces()
		pdf := mustNome(e.Emit(mustNome(e.Project(d, medium)), d))
		after, charged = d.PendingFaces(), d.ResourceBytes()
		e = mustNome(nome.New(nome.NewConfig()))
		full := mustNome(e.Expand(source))
		mustNome(full.Resolve(e))
		full.FaceAt(0)
		need(full.PendingFaces() == 0 && bytes.Equal(pdf, mustNome(e.Emit(mustNome(e.Project(full, medium)), full))), "faces on demand change no byte: "+body)
		return
	}
	arimo := size("Arimo-Regular.ttf", "Arimo-Bold.ttf", "Arimo-Italic.ttf", "Arimo-BoldItalic.ttf")
	tinos0 := size("Tinos-Regular.ttf")
	pending, fetched, after, charged := staged(`<p style="font-family:sans-serif">One family <b>bold</b> <i>italic</i></p>`)
	need(fetched == 5 && pending == 9, fmt.Sprintf("one family resolves its four faces and face nought: %d fetched, %d pending", fetched, pending))
	need(after == 9 && charged == arimo+tinos0, fmt.Sprintf("one family lays out without a fallback face: %d pending, %d bytes", after, charged))
	pending, fetched, after, charged = staged(`<p style="font-family:monospace">Mono</p><p style="font-family:Courier">Courier</p>`)
	need(fetched == 5 && after == 9 && charged == size("Cousine-Regular.ttf", "Cousine-Bold.ttf", "Cousine-Italic.ttf", "Cousine-BoldItalic.ttf")+tinos0,
		fmt.Sprintf("a generic and its alias reach one family: %d fetched, %d pending after, %d bytes", fetched, after, charged))
	// D1579: a list that can match nothing is drawn in the default font,
	// `serif`, at its own weight and style, so it asks for Tinos's four faces
	// (face nought, Tinos Regular, among them) and lays out in them alone.
	tinos := size("Tinos-Regular.ttf", "Tinos-Bold.ttf", "Tinos-Italic.ttf", "Tinos-BoldItalic.ttf")
	pending, fetched, after, charged = staged(`<p style="font-family:'Nobody Has This'">Unknown family, <b>default font</b></p>`)
	need(fetched == 4 && after == 10 && charged == tinos, fmt.Sprintf("an unknown family uses the default font's four faces: %d fetched, %d pending after, %d bytes", fetched, after, charged))
	// And the default font's regular face is fetched beside a document's own
	// face and the generic its list ends in (A, Arimo's four), as face nought
	// was: a page-margin box names no family, so its text is in Tinos Regular,
	// which left pending would cost the R1 round.
	liberation, err := os.ReadFile(root + "/test/fonts/LiberationSansBold.ttf")
	need(err == nil, "Liberation Sans Bold")
	authored := `<style>@font-face{font-family:A;src:url(data:font/ttf;base64,` + base64.StdEncoding.EncodeToString(liberation) +
		`)}@page{@top-center{content:"Running head"}}</style><p style="font-family:A, sans-serif">Own face</p>`
	pending, fetched, after, _ = staged(authored)
	need(fetched == 6 && after == 9, fmt.Sprintf("an authored face, its generic and a margin box fetch the default regular beside them, and no round: %d fetched, %d pending after", fetched, after))
	pending, _, after, charged = staged(`<p style="font-family:sans-serif">Uncovered: 🂡</p>`)
	need(pending == 9 && after == 0 && charged > arimo+tinos0+size("NotoSansSymbols2-Regular.ttf"),
		fmt.Sprintf("an uncovered character fills the pending faces: %d pending before, %d after, %d bytes", pending, after, charged))
	// B21: A WANT FILLS THE BUNDLED FACES AND ONLY THE PACK FACES ASKED FOR.
	// With the Devanagari and Bengali packs registered, Devanagari text asks
	// for the Devanagari pack's face; the bundled faces are filled with it
	// (linked bytes, verified once a process: cheaper than another run of the
	// stage), and the Bengali pack's stays pending, its bytes uncharged. Until
	// B21 one want filled every pending face, every registered pack's too.
	dev, err := os.ReadFile(root + "/test/fonts/NotoSansDevanagari-Regular.ttf")
	need(err == nil, "Devanagari pack face")
	ben, err := os.ReadFile(root + "/test/fonts/NotoSansBengali-Regular.ttf")
	need(err == nil, "Bengali pack face")
	packed := func() *nome.Config {
		c := nome.NewConfig()
		c.FontPack("devanagari", dev)
		c.FontPack("bengali", ben)
		return c
	}
	packSource := `<html lang="en"><title>Packs</title><p>नमस्ते दुनिया</p></html>`
	e := mustNome(nome.New(packed()))
	d := mustNome(e.Expand(packSource))
	mustNome(d.Resolve(e))
	pending = d.PendingFaces()
	pdf := mustNome(e.Emit(mustNome(e.Project(d, medium)), d))
	after, charged = d.PendingFaces(), d.ResourceBytes()
	e = mustNome(nome.New(packed()))
	full := mustNome(e.Expand(packSource))
	mustNome(full.Resolve(e))
	full.FaceAt(0)
	need(bytes.Equal(pdf, mustNome(e.Emit(mustNome(e.Project(full, medium)), full))), "a pack face left pending changes no byte")
	// D1579: the unstyled text asks for the default font's four faces, not face nought alone.
	need(pending == 12 && after == 1 && charged == full.ResourceBytes()-int64(len(ben)),
		fmt.Sprintf("a want fills only the pack faces asked for: %d pending before, %d after, %d of %d bytes", pending, after, charged, full.ResourceBytes()))
    // Empty override isolates system modes from the machine running the gate.
    old,had:=os.LookupEnv("NOME_FONT_PATH");os.Setenv("NOME_FONT_PATH","")
    defer func(){if had{os.Setenv("NOME_FONT_PATH",old)}else{os.Unsetenv("NOME_FONT_PATH")}}()
    for _,mode:=range []string{"bundled+system","system+bundled"}{c:=nome.NewConfig();c.Setting("font-sources",mode);g:=mustNome(nome.New(c));p:=mustNome(g.Render("<p>Empty system inventory</p>",medium));need(len(p)>100,"B2 mode accepted: "+mode)}

	fmt.Println("  ok   14 runtime identities, 28 integrity refusals, 1,140 kin metrics, 14 generic/alias PDFs and B2 empty-inventory modes")
	fmt.Println("  ok   R1 faces on demand: one family fetches 5 of 14 and lays out with 9 pending; an alias reaches its family; an unknown family fetches the default font's four faces, an authored face the default regular; an uncovered character fills the rest; a want fills only the pack faces asked for")
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
