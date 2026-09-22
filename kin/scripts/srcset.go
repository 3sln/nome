package main

// Does nome read a `srcset` the way HTML says, and choose the way browsers
// do?
//
// A case is an attribute value and the candidates it should become, written
// as `url 2000000x` or `url 600w` so a row reads close to what was typed. An
// empty `want` is an attribute that names nothing, which is a DIFFERENT
// answer from one that names something unusable -- the second drops one
// candidate and keeps the rest, and several rows are about exactly that.
//
// A case with a `dpr` also asks WHICH ONE, and that half is not the spec's:
// HTML says to choose "in an implementation-defined manner". See D375.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/port"
	"nome/srcset"
)

type corpus struct {
	Cases []struct {
		Name  string   `json:"name"`
		Value string   `json:"value"`
		Want  []string `json:"want"`
		Dpr   int32    `json:"dpr"`
		Size  int32    `json:"size"`
		Pick  int32    `json:"pick"`
	} `json:"cases"`
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "srcset.json"))
	if err != nil {
		fmt.Println("  SKIP srcset.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP srcset.json unreadable")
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
		out, work := port.NewCells(), port.NewCells()
		n := srcset.SsParse(out, work, b, 0, int32(len(b)))
		var got []string
		for i := int32(0); i < n; i++ {
			at := srcset.SsAt(out, i, srcset.SfUrlAt())
			span := srcset.SsAt(out, i, srcset.SfUrlSpan())
			unit := "x"
			if srcset.SsAt(out, i, srcset.SfKind()) == srcset.SsWidth() {
				unit = "w"
			}
			got = append(got, fmt.Sprintf("%s %d%s", string(b[at:at+span]),
				srcset.SsAt(out, i, srcset.SfValue()), unit))
		}
		if strings.Join(got, " | ") != strings.Join(cs.Want, " | ") {
			note(cs.Name, strings.Join(cs.Want, " | "), strings.Join(got, " | "))
			continue
		}
		if cs.Dpr != 0 {
			p := srcset.SsPick(out, cs.Dpr, cs.Size)
			if p != cs.Pick {
				note(cs.Name, fmt.Sprintf("picks %d", cs.Pick),
					fmt.Sprintf("picks %d", p))
				continue
			}
		}
		pass++
	}
	total := pass + fail
	fmt.Printf("  srcset: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
