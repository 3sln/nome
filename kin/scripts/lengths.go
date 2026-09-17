package main

// Does nome read a CSS length the way the CSS Values tests say?
//
// Two assertions, from two vendored WPT files -- see `test/css-lengths/`.
//
//   computed  a value and what it computes to in a 200x100 viewport. The
//             EXPECTED side is parsed by Go's own `strconv`, deliberately:
//             scoring nome's parse against nome's parse would let a bug in it
//             cancel itself out.
//
//   equal     two lengths the corpus says are the same, without saying what
//             either one is. This is the only oracle that pins `cm`, `mm`,
//             `Q`, `in`, `pt` and `pc` to the pixel, and it pins them as a
//             chain rather than one at a time.

import (
	"encoding/json"
	"fmt"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/port"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type corpus struct {
	Viewport struct {
		Width  int32 `json:"width"`
		Height int32 `json:"height"`
	} `json:"viewport"`
	Computed [][]string `json:"computed"`
	Equal    [][]string `json:"equal"`
}

// parse answers the kind and the one value nome pushes for it.
func parse(src string) (int32, int32) {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	out := port.NewCells()
	k := cssvalues.ParseLength(out, b, toks)
	if k == cssvalues.LkNone() || port.CellsLen(out) == 0 {
		return k, 0
	}
	return k, port.CellsAt(out, 0)
}

// resolve answers a length in 1/64 px, or false for one this harness cannot
// resolve -- a font-relative unit has no font here.
func resolve(src string, vw, vh int32) (int32, bool) {
	k, v := parse(src)
	switch k {
	case cssvalues.LkNone():
		return 0, false
	case cssvalues.LkPx():
		return v, true
	case cssvalues.LkVw(), cssvalues.LkVh(), cssvalues.LkVi(),
		cssvalues.LkVb(), cssvalues.LkVmin(), cssvalues.LkVmax():
		return cssvalues.ResolveViewport(k, v, vw, vh, 0), true
	}
	return 0, false
}

// wantPx reads the corpus's expected `<n>px` with Go's own arithmetic.
func wantPx(s string) (int32, bool) {
	if !strings.HasSuffix(s, "px") {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	if err != nil {
		return 0, false
	}
	return int32(f*64 + 0.5), true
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

func show(v int32) string {
	return fmt.Sprintf("%d/64px (%.4f)", v, float64(v)/64)
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "lengths.json"))
	if err != nil {
		fmt.Println("  SKIP lengths.json missing -- run test/css-lengths/extract.py")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP lengths.json unreadable")
		return
	}
	vw, vh := c.Viewport.Width*64, c.Viewport.Height*64
	if strings.HasPrefix(filter, "=") {
		src := filter[1:]
		k, v := parse(src)
		got, ok := resolve(src, vw, vh)
		fmt.Printf("  %q -> kind %d, value %d; resolved %v %s\n",
			src, k, v, ok, show(got))
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, excluded := 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	note := func(kind, what, want, got string) {
		fail++
		buckets[kind]++
		if verbose == "-v" && shown < 12 {
			shown++
			fmt.Printf("    %s: %s\n      want %s, got %s\n", kind, what, want, got)
		}
	}
	for _, row := range c.Computed {
		if filter != "" && !strings.Contains(row[0], filter) {
			continue
		}
		if skip[row[0]] {
			excluded++
			continue
		}
		want, ok := wantPx(row[1])
		if !ok {
			note("unreadable-expectation", row[0], row[1], "")
			continue
		}
		got, ok := resolve(row[0], vw, vh)
		if !ok {
			note("refused-a-length", row[0], show(want), "refused")
			continue
		}
		if got != want {
			note("wrong-length", row[0], show(want), show(got))
			continue
		}
		pass++
	}
	for _, row := range c.Equal {
		what := row[0] + " == " + row[1]
		if filter != "" && !strings.Contains(what, filter) {
			continue
		}
		if skip[what] {
			excluded++
			continue
		}
		a, aok := resolve(row[0], vw, vh)
		b, bok := resolve(row[1], vw, vh)
		if !aok || !bok {
			note("refused-a-length", what, "two lengths", "refused")
			continue
		}
		if a != b {
			note("not-equal", what, show(a), show(b))
			continue
		}
		pass++
	}
	total := pass + fail
	fmt.Printf("  lengths: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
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
		fmt.Printf("    %-26s %d\n", r.k, r.v)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
