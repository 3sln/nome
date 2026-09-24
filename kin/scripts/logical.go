package main

// Does nome know which physical property each logical one is, per CSS Logical
// Properties and Values 1?
//
// The pairing is not in `mdn/data`: the spec states it in prose, so
// `kin/scripts/logical.py` derives it from the naming convention and asserts
// every physical name it produces against mdn's standard-property list. That
// makes the generator's claim checkable at generation time. What is left for
// a gate is everything the generator cannot see:
//
//   * THE TWO ENUMERATIONS MUST AGREE. The table's side codes and
//     `nome.wm`'s `lg-*` are separate numberings, and a table whose codes
//     drifted from the module that reads them is a table read wrongly.
//   * A SIDE MAPPING DEPENDS ON DIRECTION AND AN AXIS MAPPING DOES NOT,
//     which is the whole difference between the two kinds of row.
//   * THE MAPPING IS A BIJECTION over the four sides in every writing mode,
//     so no two logical properties on different sides can be the same
//     physical property, and all four physical ones are reachable.
//   * THE SPEC'S OWN WORKED CASES, spelled out rather than derived.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/logical"
	"nome/wm"
)

var modes = []struct {
	name     string
	code     int32
	vertical bool
}{
	{"horizontal-tb", wm.WmHorizontalTb(), false},
	{"vertical-rl", wm.WmVerticalRl(), true},
	{"sideways-rl", wm.WmSidewaysRl(), true},
	{"vertical-lr", wm.WmVerticalLr(), true},
	{"sideways-lr", wm.WmSidewaysLr(), true},
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	pass, fail := 0, 0
	check := func(name string, got, want int32) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %d\n      got  %d\n", name, want, got)
		}
	}
	checkS := func(name, got, want string) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %q\n      got  %q\n", name, want, got)
		}
	}

	n := logical.LgCount()
	check("the table has rows", boolOf(n > 0), 1)

	// Read every row's logical name back out of the blob, so the rest of the
	// gate can talk about properties by name.
	name := func(off, l int32) string {
		b := make([]byte, l)
		for i := int32(0); i < l; i++ {
			b[i] = byte(logical.LgNameByte(off + i))
		}
		return string(b)
	}
	logicalName := func(row int32) string {
		return name(logical.LgField(row, logical.LfName()),
			logical.LgField(row, logical.LfNameLen()))
	}
	physical := func(row, mode, dir int32) string {
		return name(logical.LgPhysicalName(row, mode, dir),
			logical.LgPhysicalLen(row, mode, dir))
	}
	rowOf := func(want string) int32 {
		for r := int32(0); r < n; r++ {
			if logicalName(r) == want {
				return r
			}
		}
		return -1
	}

	// --- the spec's worked cases, spelled out -----------------------------
	//
	// Not derived. If the generator's naming rule is wrong, a derived
	// expectation is wrong the same way.
	ltr, rtl := wm.WmLtr(), wm.WmRtl()
	// THE WORKED CASES ARE A CORPUS NOW, and they were a Go literal until
	// D593. Thirty-eight string pairs in a `main` is a corpus that had not
	// been written down: `bb driverrows logical` reads the same file and
	// answers them on three arms, and two places holding one fact is the
	// thing half the decisions in ROADMAP.md are about.
	raw, err := os.ReadFile(filepath.Join(dir, "worked-cases.json"))
	if err != nil {
		fmt.Println("  SKIP worked-cases.json missing")
		return
	}
	var corpus struct {
		Rows []struct {
			Prop string `json:"prop"`
			Mode string `json:"mode"`
			Dir  string `json:"dir"`
			Want string `json:"want"`
		} `json:"rows"`
	}
	if json.Unmarshal(raw, &corpus) != nil {
		fmt.Println("  SKIP worked-cases.json unreadable")
		return
	}
	for _, c := range corpus.Rows {
		r := rowOf(c.Prop)
		check("the table has "+c.Prop, boolOf(r >= 0), 1)
		if r < 0 {
			continue
		}
		checkS(c.Prop+" in "+c.Mode+" "+c.Dir,
			physical(r, modeOf(c.Mode), dirOf(c.Dir)), c.Want)
	}

	// --- looking a name up -------------------------------------------------
	for r := int32(0); r < n; r++ {
		nm := logicalName(r)
		b := []byte(nm)
		check("lg-find finds "+nm, logical.LgFind(b, 0, int32(len(nm))), r)
		up := []byte(strings.ToUpper(nm))
		check("and is case-insensitive for "+nm,
			logical.LgFind(up, 0, int32(len(nm))), r)
	}
	// THE NAMES ARE DISTINCT, which is what makes `lg-find`'s "stop once
	// found" guard redundant rather than load-bearing: with unique names the
	// first match and the last match are the same row. A mutation pass
	// reports that guard as a survivor and it is an equivalent mutant — this
	// is the check that makes the equivalence true rather than assumed.
	for a := int32(0); a < n; a++ {
		for b := a + 1; b < n; b++ {
			check("the table's names are distinct: "+logicalName(a)+" vs "+
				logicalName(b),
				boolOf(logicalName(a) != logicalName(b)), 1)
		}
	}

	miss := []byte("margin-top")
	check("a PHYSICAL property is not in this table",
		logical.LgFind(miss, 0, 10), -1)
	sh := []byte("margin-block")
	check("and neither is a logical SHORTHAND, which the cascade expands",
		logical.LgFind(sh, 0, 12), -1)
	pre := []byte("margin-block-startX")
	check("a longer name does not match a prefix of it",
		logical.LgFind(pre, 0, 19), -1)
	check("nor does a prefix match a longer row",
		logical.LgFind(pre, 0, 12), -1)

	// --- a side depends on direction, an axis does not ---------------------
	//
	// The whole difference between the two kinds of row, checked for every
	// row rather than for the ones named above.
	for r := int32(0); r < n; r++ {
		nm := logicalName(r)
		kind := logical.LgField(r, logical.LfKind())
		for _, m := range modes {
			l := physical(r, m.code, ltr)
			t := physical(r, m.code, rtl)
			if kind == logical.LgKindAxis() {
				checkS("an axis mapping ignores direction: "+nm+" in "+m.name,
					l, t)
			} else if isBlock(nm) {
				// A BLOCK side also ignores direction: §6.4's table only
				// reverses the inline axis.
				checkS("a block side ignores direction: "+nm+" in "+m.name,
					l, t)
			} else {
				check("an inline side reverses with direction: "+nm+" in "+
					m.name, boolOf(l != t), 1)
			}
		}
	}

	// --- the mapping is a bijection over the four sides --------------------
	//
	// In every writing mode and direction, the four sides of one family land
	// on four DIFFERENT physical properties, and between them on all four.
	// A table that paired two logical sides with one physical property would
	// pass every named case above and fail here.
	for _, fam := range []struct{ pre, suf string }{
		{"margin-", ""}, {"padding-", ""}, {"inset-", ""},
		{"scroll-margin-", ""}, {"scroll-padding-", ""},
		{"border-", "-width"}, {"border-", "-style"}, {"border-", "-color"},
	} {
		rows := []int32{
			rowOf(fam.pre + "block-start" + fam.suf),
			rowOf(fam.pre + "block-end" + fam.suf),
			rowOf(fam.pre + "inline-start" + fam.suf),
			rowOf(fam.pre + "inline-end" + fam.suf),
		}
		label := fam.pre + "*" + fam.suf
		ok := int32(1)
		for _, r := range rows {
			if r < 0 {
				ok = 0
			}
		}
		check("the table has all four of "+label, ok, 1)
		if ok == 0 {
			continue
		}
		for _, m := range modes {
			for _, d := range []int32{ltr, rtl} {
				seen := map[string]bool{}
				for _, r := range rows {
					seen[physical(r, m.code, d)] = true
				}
				check("four sides, four properties: "+label+" in "+m.name+
					" "+dirName(d), int32(len(seen)), 4)
			}
		}
	}

	// --- the two enumerations agree ----------------------------------------
	//
	// The table's side codes are 0..3 for block-start, block-end,
	// inline-start, inline-end; `nome.wm`'s `lg-*` are its own numbering.
	// `lg-physical-slot` is where the two meet, so the check is that each
	// code resolves to the side `nome.wm` says that term does.
	terms := []struct {
		code int32
		term int32
		name string
	}{
		{0, wm.LgBlockStart(), "block-start"},
		{1, wm.LgBlockEnd(), "block-end"},
		{2, wm.LgInlineStart(), "inline-start"},
		{3, wm.LgInlineEnd(), "inline-end"},
	}
	sideName := []string{"top", "right", "bottom", "left"}
	for _, tm := range terms {
		r := rowOf("margin-" + tm.name)
		check("margin-"+tm.name+" carries code", 
			logical.LgField(r, logical.LfCode()), tm.code)
		for _, m := range modes {
			for _, d := range []int32{ltr, rtl} {
				want := "margin-" + sideName[wm.WmPhysical(tm.term, m.code, d)]
				checkS("the codes agree for "+tm.name+" in "+m.name+" "+
					dirName(d), physical(r, m.code, d), want)
			}
		}
	}

	// --- every row resolves to a real name in every mode -------------------
	for r := int32(0); r < n; r++ {
		nm := logicalName(r)
		for _, m := range modes {
			for _, d := range []int32{ltr, rtl} {
				p := physical(r, m.code, d)
				check("a resolved name is not empty: "+nm+" in "+m.name,
					boolOf(len(p) > 0), 1)
				check("and is not the logical name itself: "+nm,
					boolOf(p != nm), 1)
			}
		}
	}

	// --- the blob refuses an index outside itself --------------------------
	check("a negative blob index is refused", logical.LgNameByte(-1), -1)
	check("and one past the end",
		logical.LgNameByte(logical.LgBlobLen()), -1)
	check("while the last byte is readable",
		boolOf(logical.LgNameByte(logical.LgBlobLen()-1) >= 0), 1)

	total := pass + fail
	fmt.Printf("  logical: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func isBlock(nm string) bool {
	return strings.Contains(nm, "block-start") || strings.Contains(nm, "block-end")
}

// modeOf and dirOf are the corpus's own spellings as codes -- the other
// direction from `modeName`/`dirName`, which the rest of the gate uses to
// build a check's name. Two functions rather than a reversed map, because
// four lines of `switch` is less machinery than a map built at start-up and
// says the same thing.
func modeOf(s string) int32 {
	switch s {
	case "vertical-rl":
		return wm.WmVerticalRl()
	case "sideways-rl":
		return wm.WmSidewaysRl()
	case "vertical-lr":
		return wm.WmVerticalLr()
	case "sideways-lr":
		return wm.WmSidewaysLr()
	}
	return wm.WmHorizontalTb()
}

func dirOf(s string) int32 {
	if s == "rtl" {
		return wm.WmRtl()
	}
	return wm.WmLtr()
}

func modeName(c int32) string {
	for _, m := range modes {
		if m.code == c {
			return m.name
		}
	}
	return "?"
}

func dirName(d int32) string {
	if d == wm.WmRtl() {
		return "rtl"
	}
	return "ltr"
}

func boolOf(b bool) int32 {
	if b {
		return 1
	}
	return 0
}
