package main

// Does nome take an `@font-face` `src` descriptor apart correctly?
//
// A case is a `src` value and the list of sources it should become, written as
// `kind at format tech ok` per source so that a row reads as what the parser
// answered and not as a prose summary.
//
// THE DESCRIPTOR IS PARSED THROUGH THE REAL SHEET BUILDER, not handed to
// `ff-src` as a bare token range, because a descriptor that the validity pass
// drops never reaches this parser at all -- which is what used to happen to
// every one of them, and is the bug that had to be fixed before this gate
// could exist.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/csstokens"
	"nome/fontface"
	"nome/port"
	"nome/sheet"
	"nome/values"
)

type corpus struct {
	Cases []struct {
		Name string   `json:"name"`
		CSS  string   `json:"css"`
		Want []string `json:"want"`
	} `json:"cases"`
}

func kindName(k int32) string {
	switch k {
	case fontface.SkLocal():
		return "local"
	case fontface.SkUrl():
		return "url"
	}
	return "none"
}

func fmtName(f int32) string {
	switch f {
	case fontface.FmtNone():
		return "-"
	case fontface.FmtTruetype():
		return "truetype"
	case fontface.FmtOpentype():
		return "opentype"
	case fontface.FmtWoff():
		return "woff"
	case fontface.FmtWoff2():
		return "woff2"
	case fontface.FmtCollection():
		return "collection"
	case fontface.FmtEmbedded():
		return "embedded"
	case fontface.FmtSvg():
		return "svg"
	}
	return "unknown"
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "fontface.json"))
	if err != nil {
		fmt.Println("  SKIP fontface.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP fontface.json unreadable")
		return
	}
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		css := "@font-face { " + cs.CSS + " }"
		b := []byte(css)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, b)
		rules, decls, sels := port.NewCells(), port.NewCells(), port.NewCells()
		sheet.Build(rules, decls, sels, port.NewCells(), port.NewCells(),
			port.NewCells(), b, toks)
		values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(),
			rules, decls, b, toks)

		var got []string
		// The `@font-face` is rule 1; rule 0 is the sheet.
		d := sheet.RuleAt(rules, 1, sheet.RfFirstDecl())
		if d < 0 {
			got = []string{"?the descriptor was dropped"}
		} else {
			src := port.NewCells()
			n := fontface.FfSrc(src, b, toks,
				sheet.DeclAt(decls, d, sheet.DfValue()),
				sheet.DeclAt(decls, d, sheet.DfValueEnd()))
			for i := int32(0); i < n; i++ {
				at := fontface.SrcAt(src, i, fontface.SfAt())
				text := "-"
				if at >= 0 {
					// STRIPPED, the way a caller that means to fetch it
					// would: a `ct-url` token's span includes `url(` and
					// `)`, and a string's includes its quotes.
					s := fontface.TextAt(toks, at)
					text = css[s : s+fontface.TextSpan(toks, at)]
				}
				got = append(got, fmt.Sprintf("%s %s %s %d %d",
					kindName(fontface.SrcAt(src, i, fontface.SfKind())),
					text,
					fmtName(fontface.SrcAt(src, i, fontface.SfFormat())),
					fontface.SrcAt(src, i, fontface.SfTech()),
					fontface.SrcAt(src, i, fontface.SfOk())))
			}
		}
		if strings.Join(got, " | ") == strings.Join(cs.Want, " | ") {
			pass++
			continue
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %v\n      got  %v\n",
				cs.Name, cs.Want, got)
		}
	}
	total := pass + fail
	fmt.Printf("  fontface: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
