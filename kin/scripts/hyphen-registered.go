// B15: is a dictionary registered at run time the built-in or bundled one,
// byte for byte?
//
//	kin/scripts/hyphen-registered (run by bb hyphen)
//
// English, the one built-in dictionary, registered through `nome.hyphenreg`
// from the vendored source kin/scripts/hyphen.py generated it from, must be
// the built-in units exactly. The ten bundled dictionaries, registered from
// their sources in the bundled order, must pack (`hr-pack`) to the bundled
// registry blob `nome.hyphdefaults` writes, byte for byte -- the same tries,
// minima, non-standard flags, Turkish case folding and tags -- so a slim
// build that registers a pack of those sources hyphenates as a default build.
// And a registry merged with the bundled one (`hr-merge`) keeps both.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"nome/hyphdefaults"
	"nome/hyphen"
	"nome/hyphenreg"
	"nome/hyphtable"
	"nome/port"
)

func main() {
	root := os.Args[1]
	bad := 0
	read := func(file string) []byte {
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		return b
	}

	list, msg := port.NewCells(), port.NewBytes()
	if hyphenreg.HrRegister(list, []byte("en"), []byte("dic"), read("hyph_en_US.dic"), msg) != 1 {
		fmt.Printf("  FAIL en refused: %s\n", msg.V)
		os.Exit(1)
	}
	units := port.NewCells()
	hyphenreg.HrUnits(list, []byte("en"), units)
	same := int32(len(units.V)) == hyphtable.HyStaticUnits()
	for i := int32(0); same && i < hyphtable.HyStaticUnits(); i++ {
		same = units.V[i] == hyphtable.HyUnitIn(nil, i)
	}
	if !same || len(hyphtable.HyphDictionaries) != 4 {
		fmt.Printf("  FAIL English registered from its source: %d units, built-in %d, same %v\n",
			len(units.V), hyphtable.HyStaticUnits(), same)
		bad++
	} else {
		fmt.Println("  ok   English, the one built-in dictionary, registered from its source is its units exactly")
	}

	cases := []struct{ tag, format, file string }{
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
	bundled := port.NewBytes()
	hyphdefaults.HdPack(bundled)
	if int32(len(bundled.V)) != hyphtable.HyBundledBytes() {
		fmt.Printf("  FAIL the bundled blob is %d bytes, the pin says %d\n", len(bundled.V), hyphtable.HyBundledBytes())
		bad++
	}
	if hyphen.HyRegisteredCount(bundled.V) != int32(len(cases)) {
		fmt.Printf("  FAIL %d bundled dictionaries, %d sources listed\n", hyphen.HyRegisteredCount(bundled.V), len(cases))
		os.Exit(1)
	}
	reg := port.NewCells()
	for _, c := range cases {
		msg := port.NewBytes()
		if hyphenreg.HrRegister(reg, []byte(c.tag), []byte(c.format), read(c.file), msg) != 1 {
			fmt.Printf("  FAIL %s refused: %s\n", c.tag, msg.V)
			os.Exit(1)
		}
	}
	packed := port.NewBytes()
	hyphenreg.HrPack(reg, packed)
	if !bytes.Equal(packed.V, bundled.V) {
		at := 0
		for at < len(packed.V) && at < len(bundled.V) && packed.V[at] == bundled.V[at] {
			at++
		}
		fmt.Printf("  FAIL the ten registered from their sources pack to %d bytes, the bundled blob is %d; first difference at %d\n",
			len(packed.V), len(bundled.V), at)
		bad++
	} else {
		fmt.Printf("  ok   %d of %d bundled dictionaries registered from their sources are the bundled registry byte for byte (%d bytes)\n",
			len(cases), len(cases), len(bundled.V))
	}

	// A merge keeps the earlier registry's dictionaries first, so its tag
	// wins a tie, and every trie still reads as it did.
	user := port.NewCells()
	hyphenreg.HrRegister(user, []byte("pl"), []byte("pat"), []byte("a1 e1"), port.NewBytes())
	hyphenreg.HrRegister(user, []byte("de"), []byte("pat"), []byte("a1 e1"), port.NewBytes())
	up := port.NewBytes()
	hyphenreg.HrPack(user, up)
	merged := port.NewBytes()
	hyphenreg.HrMerge(up.V, bundled.V, merged)
	word := func(reg []byte, lang, w string) string {
		text := port.NewCells()
		for _, r := range lang {
			port.CellsPush(text, int32(r))
		}
		d := hyphen.HyRegisteredFind(reg, text, 0, port.CellsLen(text))
		cells, dotted, out, alt := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
		for _, r := range w {
			port.CellsPush(cells, int32(r))
		}
		hyphen.HyBreaksIn(reg, cells, dotted, out, alt, 2, 2, d)
		return fmt.Sprint(d, out.V)
	}
	shift := func(w string) string {
		// Bundled dictionary k is merged dictionary k + 2: two registered first.
		var d int
		fmt.Sscanf(w, "%d", &d)
		return fmt.Sprint(d+2) + w[len(fmt.Sprint(d)):]
	}
	checks := [][3]string{
		{"pl", "bababa", "1 [2 4]"},
		{"de", "bababa", "2 [2 4]"},
		{"de-AT", "bababa", "2 [2 4]"},
		{"hu", "asszony", shift(word(bundled.V, "hu", "asszony"))},
		{"tr", "geliştirilemedi", shift(word(bundled.V, "tr", "geliştirilemedi"))},
		{"fr", "constitution", shift(word(bundled.V, "fr", "constitution"))},
	}
	for _, c := range checks {
		if got := word(merged.V, c[0], c[1]); got != c[2] {
			fmt.Printf("  FAIL merged registry: %s %s is %s, want %s\n", c[0], c[1], got, c[2])
			bad++
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
	fmt.Println("  ok   a registry merged with the bundled one: its own dictionaries first, the bundled tries unchanged")
}
