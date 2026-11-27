// B15: is a dictionary registered at run time the built-in one, unit for unit?
//
//	kin/scripts/hyphen-registered (run by bb hyphen)
//
// Each of the eleven built-in dictionaries is registered through
// `nome.hyphenreg` from the vendored source kin/scripts/hyphen.py generated it
// from, and its trie must be the built-in units exactly, with the same minima,
// non-standard flag and Turkish case folding.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"nome/hyphenreg"
	"nome/hyphtable"
	"nome/port"
)

func main() {
	root := os.Args[1]
	cases := []struct{ tag, format, file string }{
		{"en", "dic", "hyph_en_US.dic"},
		{"de", "tex", "tex/hyph-de-1996.tex"},
		{"fr", "tex", "tex/hyph-fr.tex"},
		{"es", "tex", "tex/hyph-es.tex"},
		{"it", "tex", "tex/hyph-it.tex"},
		{"nl", "tex", "tex/hyph-nl.tex"},
		{"pt", "tex", "tex/hyph-pt.tex"},
		{"da", "tex", "tex/hyph-da.tex"},
		{"sv", "tex", "tex/hyph-sv.tex"},
		{"hu", "dic", "libreoffice/hyph_hu_HU.dic"},
		{"tr", "tex", "tex/hyph-tr.tex"},
	}
	n := int32(len(hyphtable.HyphDictionaries) / 4)
	if n != int32(len(cases)) {
		fmt.Printf("  FAIL %d built-in dictionaries, %d sources listed\n", n, len(cases))
		os.Exit(1)
	}
	bad := 0
	for d, c := range cases {
		b, err := os.ReadFile(filepath.Join(root, c.file))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		list, msg := port.NewCells(), port.NewBytes()
		if hyphenreg.HrRegister(list, []byte(c.tag), []byte(c.format), b, msg) != 1 {
			fmt.Printf("  FAIL %s refused: %s\n", c.tag, msg.V)
			bad++
			continue
		}
		units := port.NewCells()
		hyphenreg.HrUnits(list, []byte(c.tag), units)
		row := func(k, f int) int32 { return hyphtable.HyphDictionaries[k*4+f] }
		from, to := row(d, 0), hyphtable.HyStaticUnits()
		if int32(d+1) < n {
			to = row(d+1, 0)
		}
		same := int32(len(units.V)) == to-from
		for i := int32(0); same && i < to-from; i++ {
			same = units.V[i] == hyphtable.HyUnit(from+i)
		}
		m := 2 + list.V[1]
		meta := fmt.Sprint(list.V[m], list.V[m+1], list.V[m+2], list.V[m+3])
		want := fmt.Sprint(row(d, 1), row(d, 2), row(d, 3), hyphtable.HyphTurkic[d])
		if !same || meta != want {
			fmt.Printf("  FAIL %s registered from %s: %d units (built-in %d), same %v, minima/alts/turkic %s (built-in %s)\n",
				c.tag, c.file, len(units.V), to-from, same, meta, want)
			bad++
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
	fmt.Printf("  ok   %d of %d built-in dictionaries registered from their sources are their units exactly\n", n, n)
}
