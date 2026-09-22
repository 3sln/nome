package main

// Where does a run of text change FACE?
//
// `bb fontpick` asks which face ONE character gets. This asks where the
// answer changes along a string, which is the other half of itemization --
// `bb script` ends a run where the script changes, and a shaper needs both.
//
// A CASE IS A STRING AND THE ANSWER IS A LIST OF RUNS, written as
// `end:face` pairs so that a wrong boundary and a wrong face read
// differently. -1 is a stretch no face covers, which is a run like any
// other because a caller has to put something there.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/csstokens"
	"nome/fontmatch"
	"nome/fontpick"
	"nome/fontrun"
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
		Text   string  `json:"text"`
		Want   request `json:"want"`
		Runs   string  `json:"runs"`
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
	raw, err := os.ReadFile(filepath.Join(dir, "fontrun.json"))
	if err != nil {
		fmt.Println("  SKIP fontrun.json missing")
		return
	}
	var c corpus
	if err := json.Unmarshal(raw, &c); err != nil {
		fmt.Println("  FAIL fontrun.json:", err)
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
		// THE TEXT IS CODE POINTS, which is what an itemizer takes --
		// a Go string ranges as runes, so a `\u0301` in the corpus is
		// one cell and not two bytes.
		cps := port.NewCells()
		for _, r := range cs.Text {
			port.CellsPush(cps, int32(r))
		}
		runs := port.NewCells()
		fontrun.FrRuns(cps, b, toks, from, to, names, text,
			faces, cover, ranges, stretch, style, angle, weight,
			port.NewCells(), port.NewCells(), port.NewCells(), runs)
		var parts []string
		for i := int32(0); i < fontrun.FrCount(runs); i++ {
			parts = append(parts, fmt.Sprintf("%d:%d",
				fontrun.FrAt(runs, i, fontrun.RfEnd()),
				fontrun.FrAt(runs, i, fontrun.RfFace())))
		}
		got := strings.Join(parts, " ")
		if got == cs.Runs {
			pass++
			continue
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %s\n      got  %s\n",
				cs.Name, cs.Runs, got)
		}
	}
	total := pass + fail
	if total == 0 {
		fmt.Println("  fontrun: no cases")
		return
	}
	fmt.Printf("  fontrun: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
