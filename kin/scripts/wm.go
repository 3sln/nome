package main

// Does nome map abstract box terms onto physical ones the way CSS Writing
// Modes 4 §6.4 does?
//
// The corpus is §6.4's table, extracted from the vendored spec by
// `kin/scripts/wm.py` — so the gate and the generated table read the same
// cells through two different programs, which is the only way a generated
// table can be checked against anything but itself. A transcription checked
// against a transcription proves the transcriber consistent.
//
// BOTH DIRECTIONS. The forward map answers a physical side for an abstract
// term; the inverse answers which abstract term names a physical side, and
// the two families — flow-relative and line-relative — disagree, because in
// `vertical-lr` the physical right side is both `block-end` and `over`.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/port"
	"nome/wm"
)

type corpus struct {
	Rows []struct {
		Term string   `json:"term"`
		Mode string   `json:"mode"`
		Dir  string   `json:"dir"`
		Want string   `json:"want"`
	} `json:"rows"`
}

var modes = map[string]int32{
	"horizontal-tb": wm.WmHorizontalTb(),
	"vertical-rl":   wm.WmVerticalRl(),
	"sideways-rl":   wm.WmSidewaysRl(),
	"vertical-lr":   wm.WmVerticalLr(),
	"sideways-lr":   wm.WmSidewaysLr(),
}

var dirs = map[string]int32{"ltr": wm.WmLtr(), "rtl": wm.WmRtl()}

var terms = map[string]int32{
	"block-size":   wm.LgBlockSize(),
	"inline-size":  wm.LgInlineSize(),
	"block-start":  wm.LgBlockStart(),
	"block-end":    wm.LgBlockEnd(),
	"inline-start": wm.LgInlineStart(),
	"inline-end":   wm.LgInlineEnd(),
	"over":         wm.LgOver(),
	"under":        wm.LgUnder(),
	"line-left":    wm.LgLineLeft(),
	"line-right":   wm.LgLineRight(),
}

var sideName = []string{"top", "right", "bottom", "left"}
var dimName = []string{"width", "height"}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "mapping.json"))
	if err != nil {
		fmt.Println("  SKIP mapping.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP mapping.json unreadable")
		return
	}

	pass, fail := 0, 0
	note := func(name, want, got string) {
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %s\n      got  %s\n", name, want, got)
		}
	}

	// --- the forward map, every cell of §6.4 -------------------------------
	for _, r := range c.Rows {
		name := r.Term + " of " + r.Mode + " " + r.Dir
		if filter != "" && !strings.Contains(name, filter) {
			continue
		}
		got := wm.WmPhysical(terms[r.Term], modes[r.Mode], dirs[r.Dir])
		var as string
		if strings.HasSuffix(r.Term, "size") {
			as = dimName[got]
		} else {
			as = sideName[got]
		}
		if as == r.Want {
			pass++
		} else {
			note(name, r.Want, as)
		}
	}

	// --- the inverse, from the same rows ----------------------------------
	//
	// A side's abstract name is whatever term the forward map sent there, so
	// the corpus answers this too: for each of the eight side terms, the
	// inverse asked about its physical answer must give the term back.
	for _, r := range c.Rows {
		if strings.HasSuffix(r.Term, "size") {
			continue
		}
		name := "inverse of " + r.Term + " in " + r.Mode + " " + r.Dir
		if filter != "" && !strings.Contains(name, filter) {
			continue
		}
		lines := int32(0)
		if terms[r.Term] >= wm.LgOver() {
			lines = 1
		}
		side := wm.WmPhysical(terms[r.Term], modes[r.Mode], dirs[r.Dir])
		back := wm.WmLogical(side, modes[r.Mode], dirs[r.Dir], lines)
		if back == terms[r.Term] {
			pass++
		} else {
			note(name, r.Term, nameOfTerm(back))
		}
	}

	// --- the rules that are not in the table ------------------------------
	check := func(name string, got, want int32) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		note(name, fmt.Sprint(want), fmt.Sprint(got))
	}
	check("horizontal-tb is not a vertical writing mode",
		wm.WmVertical(wm.WmHorizontalTb()), 0)
	for _, m := range []string{"vertical-rl", "vertical-lr", "sideways-rl",
		"sideways-lr"} {
		check(m+" is a vertical writing mode", wm.WmVertical(modes[m]), 1)
	}
	// 6.4's note: in a vertical writing mode, `text-orientation: upright`
	// forces the used direction to `ltr`.
	check("upright forces ltr in a vertical mode",
		wm.WmUsedDir(wm.WmVerticalRl(), wm.WmRtl(), wm.WmUpright()), wm.WmLtr())
	check("and leaves ltr alone",
		wm.WmUsedDir(wm.WmVerticalRl(), wm.WmLtr(), wm.WmUpright()), wm.WmLtr())
	check("mixed does not force it",
		wm.WmUsedDir(wm.WmVerticalRl(), wm.WmRtl(), wm.WmMixed()), wm.WmRtl())
	check("sideways does not force it either",
		wm.WmUsedDir(wm.WmVerticalRl(), wm.WmRtl(), wm.WmSideways()), wm.WmRtl())
	check("and it does nothing in a horizontal mode",
		wm.WmUsedDir(wm.WmHorizontalTb(), wm.WmRtl(), wm.WmUpright()),
		wm.WmRtl())

	// --- the keywords -----------------------------------------------------
	kw := func(name string, got, want int32) { check(name, got, want) }
	kw("writing-mode: horizontal-tb", modeOf("horizontal-tb"),
		wm.WmHorizontalTb())
	kw("writing-mode: vertical-rl", modeOf("vertical-rl"), wm.WmVerticalRl())
	kw("writing-mode: vertical-lr", modeOf("vertical-lr"), wm.WmVerticalLr())
	kw("writing-mode: sideways-rl", modeOf("sideways-rl"), wm.WmSidewaysRl())
	kw("writing-mode: sideways-lr", modeOf("sideways-lr"), wm.WmSidewaysLr())
	kw("writing-mode: nonsense is refused", modeOf("upright"), -1)
	kw("writing-mode: a prefix is refused", modeOf("vertical"), -1)
	kw("direction: ltr", dirOf("ltr"), wm.WmLtr())
	kw("direction: rtl", dirOf("rtl"), wm.WmRtl())
	kw("direction: nonsense is refused", dirOf("ltrx"), -1)
	kw("text-orientation: mixed", orientOf("mixed"), wm.WmMixed())
	kw("text-orientation: upright", orientOf("upright"), wm.WmUpright())
	kw("text-orientation: sideways", orientOf("sideways"), wm.WmSideways())
	kw("text-orientation: nonsense is refused", orientOf("mixedup"), -1)

	total := pass + fail
	fmt.Printf("  wm: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func nameOfTerm(t int32) string {
	for k, v := range terms {
		if v == t {
			return k
		}
	}
	return fmt.Sprint(t)
}

func runOf(s string) (*port.Cells, int32) {
	c := port.NewCells()
	for _, ch := range []byte(s) {
		port.CellsPush(c, int32(ch))
	}
	return c, int32(len(s))
}

func modeOf(s string) int32 {
	c, n := runOf(s)
	return wm.WmModeOf(c, 0, n)
}

func dirOf(s string) int32 {
	c, n := runOf(s)
	return wm.WmDirOf(c, 0, n)
}

func orientOf(s string) int32 {
	c, n := runOf(s)
	return wm.WmOrientOf(c, 0, n)
}
