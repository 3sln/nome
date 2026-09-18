package main

// Does nome read a `unicode-range` the way CSS Fonts says?
//
// A case is a descriptor value and the ranges it should become, written as
// `first-last` in hexadecimal so a row reads as the thing an author wrote.
// `"want": null` is a value that does not parse — which drops the WHOLE
// descriptor, not one range, and the corpus distinguishes that from an empty
// list because the two mean opposite things about coverage.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/port"
	"nome/urange"
)

type corpus struct {
	Cases []struct {
		Name   string   `json:"name"`
		Value  string   `json:"value"`
		Want   []string `json:"want"`
		Bad    bool     `json:"bad"`
		Covers []int32  `json:"covers"`
		Misses []int32  `json:"misses"`
	} `json:"cases"`
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "urange.json"))
	if err != nil {
		fmt.Println("  SKIP urange.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP urange.json unreadable")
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
		out := port.NewCells()
		n := urange.UrParse(out, b, 0, int32(len(b)))
		if cs.Bad {
			if n < 0 {
				pass++
			} else {
				note(cs.Name, "invalid", fmt.Sprint(n, " ranges"))
			}
			continue
		}
		if n < 0 {
			note(cs.Name, strings.Join(cs.Want, " "), "invalid")
			continue
		}
		var got []string
		for i := int32(0); i < n; i++ {
			got = append(got, fmt.Sprintf("%X-%X",
				urange.UrAt(out, i, urange.UfFirst()),
				urange.UrAt(out, i, urange.UfLast())))
		}
		if strings.Join(got, " ") != strings.Join(cs.Want, " ") {
			note(cs.Name, strings.Join(cs.Want, " "), strings.Join(got, " "))
			continue
		}
		ok := true
		for _, cp := range cs.Covers {
			if urange.UrCovers(out, cp) != 1 {
				note(cs.Name, fmt.Sprintf("covers U+%X", cp), "it does not")
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for _, cp := range cs.Misses {
			if urange.UrCovers(out, cp) != 0 {
				note(cs.Name, fmt.Sprintf("does not cover U+%X", cp), "it does")
				ok = false
				break
			}
		}
		if ok {
			pass++
		}
	}
	total := pass + fail
	fmt.Printf("  urange: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
