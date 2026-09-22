package main

// Does nome read an `image-set()` the way css-images says, and choose the
// way `srcset` does?
//
// A case is a CSS value and the options the function in it should become,
// written as `url density` (and the `type()` after it when there is one) so
// a row reads close to what was typed. An empty `want` is a value that names
// no `image-set()` at all, which is a DIFFERENT answer from one whose
// options are all unusable.
//
// The rows come out in `nome.srcset`'s shape on purpose: `ss-pick` is what
// chooses among them, so a case with a `dpr` is measuring the same rule
// `bb srcset` measures, reached through different syntax.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/csstokens"
	"nome/imageset"
	"nome/port"
	"nome/srcset"
)

type corpus struct {
	Cases []struct {
		Name  string   `json:"name"`
		Value string   `json:"value"`
		Want  []string `json:"want"`
		Dpr   int32    `json:"dpr"`
		Pick  int32    `json:"pick"`
	} `json:"cases"`
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "imageset.json"))
	if err != nil {
		fmt.Println("  SKIP imageset.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP imageset.json unreadable")
		return
	}
	pass, fail := 0, 0
	note := func(name, want, got string) {
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %s\n      got  %s\n", name, want, got)
		}
	}
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		b := []byte(cs.Value)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, b)
		n := port.CellsLen(toks)
		out, types := port.NewCells(), port.NewCells()
		var got []string
		at := imageset.IsFind(b, toks, 0, n)
		var m int32
		if at >= 0 {
			m = imageset.IsParse(out, types, b, toks, at, n)
		}
		for k := int32(0); k < m; k++ {
			u := srcset.SsAt(out, k, srcset.SfUrlAt())
			span := srcset.SsAt(out, k, srcset.SfUrlSpan())
			row := fmt.Sprintf("%s %d", string(b[u:u+span]),
				srcset.SsAt(out, k, srcset.SfValue()))
			ta := port.CellsAt(types, k*imageset.IsStride()+imageset.IfTypeAt())
			if ta >= 0 {
				ts := port.CellsAt(types,
					k*imageset.IsStride()+imageset.IfTypeSpan())
				row += " " + string(b[ta:ta+ts])
			}
			got = append(got, row)
		}
		if strings.Join(got, " | ") != strings.Join(cs.Want, " | ") {
			note(cs.Name, strings.Join(cs.Want, " | "), strings.Join(got, " | "))
			continue
		}
		if cs.Dpr != 0 {
			// THE SOURCE SIZE IS ZERO AND MEANS NOTHING HERE: an
			// `image-set()` has no width descriptors, so nothing in it
			// needs one.
			if p := srcset.SsPick(out, cs.Dpr, 0); p != cs.Pick {
				note(cs.Name, fmt.Sprintf("picks %d", cs.Pick),
					fmt.Sprintf("picks %d", p))
				continue
			}
		}
		pass++
	}
	total := pass + fail
	fmt.Printf("  imageset: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
