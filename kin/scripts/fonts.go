package main

import (
	"bytes"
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
		return nome.New(c).Render(`<html lang="en"><title>Aliases</title><style>p{font:16px `+family+`;line-height:24px}</style><p>AV To fi 0123456789 <b>Bold</b> <i>Italic <b>Both</b></i></p></html>`, medium)
	}
	for _, pair := range [][2]string{{"serif", "Tinos"}, {"sans-serif", "Arimo"}, {"monospace", "Cousine"}, {"system-ui", "Arimo"}, {"ui-monospace", "Cousine"}, {"cursive", "Arimo"}, {"fantasy", "Arimo"}, {"math", "'STIX Two Math'"}, {"Arial", "Arimo"}, {"Helvetica", "Arimo"}, {"Times", "Tinos"}, {"'Times New Roman'", "Tinos"}, {"Courier", "Cousine"}, {"'Courier New'", "Cousine"}} {
		need(bytes.Equal(render(pair[0]), render(pair[1])), "generic/alias PDF "+pair[0])
	}
    // Empty override isolates system modes from the machine running the gate.
    old,had:=os.LookupEnv("NOME_FONT_PATH");os.Setenv("NOME_FONT_PATH","")
    defer func(){if had{os.Setenv("NOME_FONT_PATH",old)}else{os.Unsetenv("NOME_FONT_PATH")}}()
    for _,mode:=range []string{"bundled+system","system+bundled"}{c:=nome.NewConfig();c.Setting("font-sources",mode);g:=nome.New(c);p:=g.Render("<p>Empty system inventory</p>",medium);need(len(p)>100,"B2 mode accepted: "+mode)}

	fmt.Println("  ok   14 runtime identities, 28 integrity refusals, 1,140 kin metrics, 14 generic/alias PDFs and B2 empty-inventory modes")
}
