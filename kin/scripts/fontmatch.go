package main

// Does nome choose the face CSS Fonts 4 §5.2 says?
//
// A case is a set of candidate faces and a request, and the answer is WHICH
// face -- an index, not a description, because the algorithm's whole subject
// is a choice between faces that all nearly fit.
//
// THE NUMBERS ARE WRITTEN AS CSS WRITES THEM and scaled here: a corpus row
// says `weight: 450` and `stretch: 75`, because a row that said 450000000
// would be a row nobody could check against the spec.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/csstokens"
	"nome/fontmatch"
	"nome/port"
	"nome/sheet"
	"nome/urange"
	"nome/values"
)

type face struct {
	Stretch []int32 `json:"stretch"`
	Style   string  `json:"style"`
	Angle   []int32 `json:"angle"`
	Weight  []int32 `json:"weight"`
	// THE COVERAGE IS WRITTEN AS CSS WRITES IT and parsed by the real
	// `unicode-range` reader, so the wiring under test is the whole of
	// it and not a hand-built arena that agrees with itself. An absent
	// one is a face that declared no `unicode-range`, which covers
	// every character.
	Cover string `json:"cover"`
}

type request struct {
	Stretch *int32  `json:"stretch"`
	Style   *string `json:"style"`
	Angle   *int32  `json:"angle"`
	Weight  *int32  `json:"weight"`
}

type corpus struct {
	Cases []struct {
		Name  string  `json:"name"`
		Faces []face  `json:"faces"`
		Want  request `json:"want"`
		Pick  int32   `json:"pick"`
		// A case with a `css` is about READING a descriptor rather than
		// choosing between faces: the two halves of the file, and the
		// second one is what gave the first its callers.
		// A case with a `cp` asks which face can DRAW a character, which
		// is the coverage question in front of the three sorts.
		CP   *int32  `json:"cp"`
		CSS  string  `json:"css"`
		Desc string  `json:"desc"`
		Out  []int32 `json:"out"`
		Bad  bool    `json:"bad"`
	} `json:"cases"`
}

// descriptor reads one `@font-face` descriptor out of real CSS.
func descriptor(css, which string) ([]int32, bool) {
	b := []byte("@font-face { " + css + " }")
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	rules, decls := port.NewCells(), port.NewCells()
	sheet.Build(rules, decls, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), b, toks)
	values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		rules, decls, b, toks)
	// The `@font-face` is rule 1; rule 0 is the sheet.
	d := sheet.RuleAt(rules, 1, sheet.RfFirstDecl())
	if d < 0 {
		return nil, false
	}
	from := sheet.DeclAt(decls, d, sheet.DfValue())
	to := sheet.DeclAt(decls, d, sheet.DfValueEnd())
	out, work := port.NewCells(), port.NewCells()
	var ok int32
	switch which {
	case "weight":
		ok = fontmatch.FmWeight(out, work, b, toks, from, to)
	case "stretch":
		ok = fontmatch.FmStretch(out, work, b, toks, from, to)
	default:
		ok = fontmatch.FmStyle(out, work, b, toks, from, to)
	}
	if ok != 1 {
		return nil, false
	}
	n := port.CellsLen(out)
	got := make([]int32, 0, n)
	for i := int32(0); i < n; i++ {
		got = append(got, port.CellsAt(out, i))
	}
	return got, true
}

// pct is a percentage written the way CSS writes it, at `one`.
func pct(v, one int32) int32 { return v * one / 100 }

func styleCode(s string) int32 {
	switch s {
	case "italic":
		return fontmatch.FsItalic()
	case "oblique":
		return fontmatch.FsOblique()
	}
	return fontmatch.FsNormal()
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "fontmatch.json"))
	if err != nil {
		fmt.Println("  SKIP fontmatch.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP fontmatch.json unreadable")
		return
	}
	one := fontmatch.FmOne()
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		if cs.CSS != "" {
			// THROUGH THE REAL SHEET BUILDER, for `bb fontface`'s reason:
			// a descriptor the validity pass drops never reaches this
			// parser at all, and that is the bug D220 was.
			got, ok := descriptor(cs.CSS, cs.Desc)
			want := "invalid"
			if !cs.Bad {
				want = fmt.Sprint(cs.Out)
			}
			have := "invalid"
			if ok {
				have = fmt.Sprint(got)
			}
			if have == want {
				pass++
				continue
			}
			fail++
			if verbose == "-v" {
				fmt.Printf("    %s\n      want %s\n      got  %s\n",
					cs.Name, want, have)
			}
			continue
		}
		faces := port.NewCells()
		cover, ranges := port.NewCells(), port.NewCells()
		for _, f := range cs.Faces {
			// A STRETCH IS A PERCENTAGE AND THE OTHER TWO ARE NUMBERS,
			// which is `cssvalues`' convention and not this gate's: a
			// percentage arrives with its hundred already divided out.
			fontmatch.FcAdd(faces,
				pct(f.Stretch[0], one), pct(f.Stretch[1], one),
				styleCode(f.Style),
				f.Angle[0]*one, f.Angle[1]*one,
				f.Weight[0]*one, f.Weight[1]*one)
			// EVERY FACE'S RANGES GO IN ONE ARENA and the face names its
			// own by two integers, which is what lets the sort see
			// coverage without an arena per face.
			at, n := urange.UrCount(ranges), int32(0)
			if f.Cover != "" {
				own := port.NewCells()
				b := []byte(f.Cover)
				if urange.UrParse(own, b, 0, int32(len(b))) >= 0 {
					n = urange.UrCount(own)
					for i := int32(0); i < n; i++ {
						port.CellsPush(ranges,
							urange.UrAt(own, i, urange.UfFirst()))
						port.CellsPush(ranges,
							urange.UrAt(own, i, urange.UfLast()))
					}
				}
			}
			fontmatch.CvAdd(cover, at, n)
		}
		// THE DEFAULTS ARE CSS's OWN INITIAL VALUES, so a case names only
		// the axis it is about and the other two stay out of the way.
		stretch, style, angle, weight := one, fontmatch.FsNormal(),
			int32(0), one*400
		if cs.Want.Stretch != nil {
			stretch = pct(*cs.Want.Stretch, one)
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
		got := fontmatch.FmPick(faces, stretch, style, angle, weight,
			port.NewCells(), port.NewCells())
		if cs.CP != nil {
			got = fontmatch.FmPickCp(faces, cover, ranges, *cs.CP,
				stretch, style, angle, weight,
				port.NewCells(), port.NewCells())
		}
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
	fmt.Printf("  fontmatch: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
