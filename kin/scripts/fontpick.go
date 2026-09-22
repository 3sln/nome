package main

// Which face does an ELEMENT get?
//
// `bb fontmatch` asks which of a set of candidates answers a request;
// this asks the question in front of that one -- which candidates there
// ARE, given what the element's `font-family` names and what the document
// declared. The answer is an index into the face list, because the
// algorithm's whole subject is a choice.
//
// BOTH SIDES ARE REAL TOKENS. The element's list goes through the real
// sheet builder, so the token range `fp-pick` walks is the one a stylesheet
// actually produces; a face's name is tokenised and canonicalised by the
// same `fp-canon` the host would call when it builds the font set. A gate
// that hand-built either side would be a gate that agreed with itself.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/csstokens"
	"nome/fontmatch"
	"nome/fontpick"
	"nome/port"
	"nome/sheet"
	"nome/urange"
)

type face struct {
	Family  string  `json:"family"`
	Stretch []int32 `json:"stretch"`
	Style   string  `json:"style"`
	Angle   []int32 `json:"angle"`
	Weight  []int32 `json:"weight"`
	Cover   string  `json:"cover"`
}

type request struct {
	Stretch *int32  `json:"stretch"`
	Style   *string `json:"style"`
	Angle   *int32  `json:"angle"`
	Weight  *int32  `json:"weight"`
}

type corpus struct {
	Cases []struct {
		Name   string  `json:"name"`
		Faces  []face  `json:"faces"`
		Family string  `json:"family"`
		CP     *int32  `json:"cp"`
		Want   request `json:"want"`
		Pick   int32   `json:"pick"`
	} `json:"cases"`
}

const one int32 = 1000000

// pct is a percentage written the way CSS writes it, at `one` -- a stretch
// arrives with its hundred already divided out and the other axes do not.
func pct(v int32) int32 { return v * one / 100 }

func styleCode(s string) int32 {
	switch s {
	case "italic":
		return fontmatch.FsItalic()
	case "oblique":
		return fontmatch.FsOblique()
	}
	return fontmatch.FsNormal()
}

// declValue tokenises `p { <prop>: <value> }` and answers the value's token
// range -- the range a real stylesheet hands the cascade.
func declValue(prop, value string) ([]byte, *port.Cells, int32, int32) {
	b := []byte("p { " + prop + ": " + value + " }")
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	rules, decls := port.NewCells(), port.NewCells()
	sheet.Build(rules, decls, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), b, toks)
	d := sheet.RuleAt(rules, 1, sheet.RfFirstDecl())
	if d < 0 {
		return b, toks, 0, 0
	}
	return b, toks, sheet.DeclAt(decls, d, sheet.DfValue()),
		sheet.DeclAt(decls, d, sheet.DfValueEnd())
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "fontpick.json"))
	if err != nil {
		fmt.Println("  SKIP fontpick.json missing")
		return
	}
	var c corpus
	if err := json.Unmarshal(raw, &c); err != nil {
		fmt.Println("  FAIL fontpick.json:", err)
		os.Exit(1)
	}
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		faces := port.NewCells()
		cover, ranges := port.NewCells(), port.NewCells()
		names, text := port.NewCells(), port.NewCells()
		for _, f := range cs.Faces {
			stretch := []int32{100, 100}
			if len(f.Stretch) == 2 {
				stretch = f.Stretch
			}
			angle := []int32{0, 0}
			if len(f.Angle) == 2 {
				angle = f.Angle
			}
			weight := []int32{400, 400}
			if len(f.Weight) == 2 {
				weight = f.Weight
			}
			fontmatch.FcAdd(faces,
				pct(stretch[0]), pct(stretch[1]), styleCode(f.Style),
				angle[0]*one, angle[1]*one, weight[0]*one, weight[1]*one)

			// THE FACE'S NAME IS CANONICALISED ONCE, which is what the
			// host does when it builds the font set: a shared arena of
			// code points and two integers per face.
			nb := []byte(f.Family)
			nt := port.NewCells()
			csstokens.CssTokenize(nt, nb)
			at := port.CellsLen(text)
			n := fontpick.FpCanon(text, nb, nt, 0, port.CellsLen(nt))
			if n < 0 {
				n = 0
			}
			fontpick.FnAdd(names, at, n)

			cvAt, cvN := urange.UrCount(ranges), int32(0)
			if f.Cover != "" {
				own := port.NewCells()
				cb := []byte(f.Cover)
				if urange.UrParse(own, cb, 0, int32(len(cb))) >= 0 {
					cvN = urange.UrCount(own)
					for i := int32(0); i < cvN; i++ {
						port.CellsPush(ranges,
							urange.UrAt(own, i, urange.UfFirst()))
						port.CellsPush(ranges,
							urange.UrAt(own, i, urange.UfLast()))
					}
				}
			}
			fontmatch.CvAdd(cover, cvAt, cvN)
		}

		b, toks, from, to := declValue("font-family", cs.Family)
		cp := int32('A')
		if cs.CP != nil {
			cp = *cs.CP
		}
		stretch, style, angle, weight := one, fontmatch.FsNormal(),
			int32(0), one*400
		if cs.Want.Stretch != nil {
			stretch = pct(*cs.Want.Stretch)
		}
		if cs.Want.Style != nil {
			style = styleCode(*cs.Want.Style)
		}
		if cs.Want.Angle != nil {
			angle = *cs.Want.Angle * one
		}
		if cs.Want.Weight != nil {
			weight = *cs.Want.Weight * one
		}
		got := fontpick.FpPick(b, toks, from, to, names, text,
			faces, cover, ranges, cp, stretch, style, angle, weight,
			port.NewCells(), port.NewCells(), port.NewCells())
		if got == cs.Pick {
			pass++
			continue
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want face %d\n      got  face %d\n",
				cs.Name, cs.Pick, got)
		}
	}
	total := pass + fail
	if total == 0 {
		fmt.Println("  fontpick: no cases")
		return
	}
	fmt.Printf("  fontpick: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
