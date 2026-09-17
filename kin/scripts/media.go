package main

// Does nome read a media query the way Media Queries 4 says?
//
// The corpus is WPT's `test_media_queries.html`, vendored verbatim -- see
// `test/media/`. It asserts four different things and this scores all four.
//
// THE MEDIUM IS THE HARNESS'S, and it has to be: the file runs in a browser
// on a screen, and nome's own medium is a page box. What is under test is the
// GRAMMAR and the EVALUATION, not which medium nome describes, so the harness
// describes the one the corpus was written against -- a screen of the size
// the file sets, with ordinary values for everything else -- and says so.

import (
	"encoding/json"
	"fmt"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/media"
	"nome/mediafeatures"
	"nome/port"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type row struct {
	Kind string `json:"kind"`
	Q    string `json:"q"`
	Vw   int32  `json:"vw"`
	Vh   int32  `json:"vh"`
}

type corpus struct {
	Rows         []row `json:"rows"`
	NotExtracted int   `json:"notExtracted"`
}

// featureByName finds a feature's row the same way nome does, so the harness
// and the engine agree about what a name means without a table of its own.
func featureByName(name string) int32 {
	b := []byte(name)
	return media.FeatureRow(b, 0, int32(len(b)))
}

// medium builds the description the corpus was written against.
func medium(vw, vh int32) *port.Cells {
	c := port.NewCells()
	for i := int32(0); i < media.MediaSize(); i++ {
		port.CellsPush(c, 0)
	}
	set := func(name string, a, b int32) {
		r := featureByName(name)
		if r < 0 {
			panic("no feature " + name)
		}
		port.CellsSet(c, r*media.McStride(), a)
		port.CellsSet(c, r*media.McStride()+1, b)
	}
	// Lengths are in 1/64 of a pixel, the same unit the value layer answers.
	set("width", vw*64, 0)
	set("height", vh*64, 0)
	set("device-width", vw*64, 0)
	set("device-height", vh*64, 0)
	// A ratio is one quotient at `one`, which is how the value layer reads
	// `59/80` too -- see `ratio-at`.
	ar := int32(0)
	if vh != 0 {
		ar = cssvalues.DivOne(vw*1000, vh*1000)
	}
	set("aspect-ratio", ar, 0)
	set("device-aspect-ratio", ar, 0)
	set("color", 8, 0)
	set("color-index", 0, 0)
	set("monochrome", 0, 0)
	set("resolution", 1024, 0) // 1dppx, at 1024ths
	set("grid", 0, 0)
	// Keyword features name a value by its index in the spec's own list.
	kw := func(name, want string) {
		r := featureByName(name)
		if r < 0 {
			panic("no feature " + name)
		}
		from := mediafeatures.FeatureRows[r*7+4]
		n := mediafeatures.FeatureRows[r*7+5]
		for k := int32(0); k < n; k++ {
			at := mediafeatures.KeywordRows[(from+k)*2+0]
			span := mediafeatures.KeywordRows[(from+k)*2+1]
			var sb strings.Builder
			for i := int32(0); i < span; i++ {
				sb.WriteByte(byte(mediafeatures.KeywordBytes[at+i]))
			}
			if sb.String() == want {
				port.CellsSet(c, r*media.McStride(), k)
				return
			}
		}
		panic("no keyword " + want + " for " + name)
	}
	if vw >= vh {
		kw("orientation", "landscape")
	} else {
		kw("orientation", "portrait")
	}
	// A SCREEN IS NOT SCANNED, and -1 is how a medium says a feature does
	// not apply to it. The corpus asks exactly this: `scan` is a feature it
	// knows, and `(scan)` on a screen is false.
	port.CellsSet(c, featureByName("scan")*media.McStride(), -1)
	kw("update", "fast")
	kw("overflow-block", "scroll")
	kw("overflow-inline", "scroll")
	kw("pointer", "fine")
	kw("hover", "hover")
	kw("any-pointer", "fine")
	kw("any-hover", "hover")
	kw("color-gamut", "srgb")
	kw("dynamic-range", "standard")
	kw("scripting", "enabled")
	kw("prefers-color-scheme", "light")
	kw("prefers-contrast", "no-preference")
	kw("prefers-reduced-motion", "no-preference")
	kw("forced-colors", "none")
	kw("display-mode", "browser")
	port.CellsSet(c, media.MediaTypeSlot(), media.McScreen())
	return c
}

// lengthContext is what a relative length in a query resolves against: the
// INITIAL font size, because a media query is asked before there is an
// element to take one from.
func lengthContext() *port.Cells {
	c := port.NewCells()
	for i := int32(0); i < cssvalues.CtxSize(); i++ {
		port.CellsPush(c, 0)
	}
	port.CellsSet(c, cssvalues.CxFontSize(), 16*64)
	port.CellsSet(c, cssvalues.CxRootFontSize(), 16*64)
	return c
}

func compile(src string) (*port.Cells, int32) {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	prog := port.NewCells()
	levels, tmp := port.NewCells(), port.NewCells()
	ok := media.ParseQuery(prog, levels, tmp, b, toks, 0, int32(len(toks.V)))
	return prog, ok
}

// compileList is what a `media` attribute holds: a LIST, where a query that
// does not parse becomes `not all` and the rest still count.
func compileList(src string) *port.Cells {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	prog := port.NewCells()
	levels, tmp := port.NewCells(), port.NewCells()
	media.ParseMedia(prog, levels, tmp, b, toks, 0, int32(len(toks.V)))
	return prog
}

func evalQuery(src string, vw, vh int32) int32 {
	return media.EvalMedia(port.NewCells(), compileList(src),
		medium(vw, vh), lengthContext())
}

func exclusions(path string) map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var in string
		if json.Unmarshal([]byte(line), &in) == nil {
			out[in] = true
		}
	}
	return out
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "queries.json"))
	if err != nil {
		fmt.Println("  SKIP queries.json missing -- run test/media/extract.py")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP queries.json unreadable")
		return
	}
	if strings.HasPrefix(filter, "=") {
		src := filter[1:]
		prog, ok := compile(src)
		fmt.Printf("  %q -> parse %d, program %v, eval %d\n", src, ok,
			prog.V, evalQuery(src, 117, 76))
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, excluded := 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	note := func(r row, want, got string) {
		fail++
		buckets[r.Kind]++
		if verbose == "-v" && shown < 14 {
			shown++
			fmt.Printf("    %-30s %q\n      want %s, got %s\n",
				r.Kind, r.Q, want, got)
		}
	}
	for _, r := range c.Rows {
		if filter != "" && !strings.Contains(r.Q, filter) {
			continue
		}
		if skip[r.Q] {
			excluded++
			continue
		}
		switch r.Kind {
		case "query_should_be_parseable", "query_should_not_be_parseable":
			_, ok := compile(r.Q)
			want := int32(1)
			if r.Kind == "query_should_not_be_parseable" {
				want = 0
			}
			if ok == want {
				pass++
			} else {
				note(r, fmt.Sprint(want), fmt.Sprint(ok))
			}
		case "expression_should_be_known", "expression_should_be_unknown":
			// The corpus's own test: `(e), not all and (e)` matches if and
			// only if the expression is known. Asked exactly that way here.
			a := evalQuery("("+r.Q+")", r.Vw, r.Vh)
			b := evalQuery("not all and ("+r.Q+")", r.Vw, r.Vh)
			known := a == media.TvTrue() || b == media.TvTrue()
			want := r.Kind == "expression_should_be_known"
			if known == want {
				pass++
			} else {
				note(r, fmt.Sprint(want), fmt.Sprint(known))
			}
		case "should_apply", "should_not_apply":
			got := evalQuery(r.Q, r.Vw, r.Vh) == media.TvTrue()
			want := r.Kind == "should_apply"
			if got == want {
				pass++
			} else {
				note(r, fmt.Sprint(want), fmt.Sprint(got))
			}
		}
	}
	total := pass + fail
	fmt.Printf("  media queries: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
	}
	if c.NotExtracted > 0 {
		fmt.Printf("    %d assertions are built by a JavaScript loop and are not extracted\n",
			c.NotExtracted)
	}
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range buckets {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for _, r := range rs {
		fmt.Printf("    %-32s %d\n", r.k, r.v)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
